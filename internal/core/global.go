package core

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// PeerSyncSummary summarizes one incremental catalog sync pass across peers.
type PeerSyncSummary struct {
	PeersSynced  int `json:"peersSynced"`
	PeersOffline int `json:"peersOffline"`
	EntriesAdded int `json:"entriesAdded"`
}

// SyncPeer reconciles lightweight catalog state against one paired peer over
// pinned mTLS 1.3. It inspects the peer's authorized manifest first so revoked
// libraries (and their cached metadata/covers) are pruned immediately, newly
// granted libraries trigger a full backfill snapshot, incremental pagination
// follows HasMore across arbitrarily many unshared rows, and any final snapshot
// hash mismatch triggers an automatic full-snapshot recovery.
func (n *Node) SyncPeer(ctx context.Context, peerNodeID identity.NodeID) (int, error) {
	rec, err := n.store.GetPairedPeer(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}
	manifest, err := peer.FetchCatalogManifest(ctx, n.peerID, rec)
	if err != nil {
		_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
		n.notify()
		return 0, err
	}
	saved, err := n.store.GetPeerSyncCursor(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}

	allowedSet := make(map[identity.LibraryID]bool, len(manifest.AllowedLibraries))
	for _, lid := range manifest.AllowedLibraries {
		allowedSet[lid] = true
	}
	savedSet := make(map[identity.LibraryID]bool, len(saved.AllowedLibraries))
	for _, lid := range saved.AllowedLibraries {
		savedSet[lid] = true
	}

	var libRemoved, libAdded bool
	for lid := range savedSet {
		if !allowedSet[lid] {
			libRemoved = true
		}
	}
	for lid := range allowedSet {
		if !savedSet[lid] {
			libAdded = true
		}
	}
	if libRemoved {
		if removed, perr := n.store.PrunePeerCatalogLibraries(ctx, peerNodeID, allowedSet); perr == nil && len(removed) > 0 {
			n.purgePeerCoverCache(peerNodeID, removed)
		}
	}

	// Newly shared libraries, permission-version bumps (with remaining libraries),
	// or explicit cursor resets pull a deterministic full snapshot.
	if libAdded || (saved.PermVersion != 0 && saved.PermVersion != manifest.PermVersion && len(manifest.AllowedLibraries) > 0) || (saved.LastSeq == 0 && manifest.Count > 0) {
		cnt, serr := n.syncPeerFullSnapshot(ctx, rec, manifest)
		if serr != nil {
			_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
			n.notify()
			return cnt, serr
		}
		_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
		n.notify()
		return cnt, nil
	}

	totalApplied := 0
	afterSeq := saved.LastSeq
	if afterSeq < manifest.HeadSeq {
		for {
			resp, err := peer.FetchCatalogChanges(ctx, n.peerID, rec, afterSeq, 500)
			if err != nil {
				_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
				n.notify()
				return totalApplied, err
			}
			// Invalidate cached covers for deleted works or works whose metadata revision bumped.
			var staleCovers []identity.MediaID
			for _, e := range resp.Entries {
				if e.Deleted {
					staleCovers = append(staleCovers, e.MediaID)
					continue
				}
				if _, fresh, _ := n.store.GetCachedPeerMetadata(ctx, peerNodeID, e.MediaID, e.MetadataRevision); !fresh {
					staleCovers = append(staleCovers, e.MediaID)
				}
			}
			if _, err := n.store.ApplyPeerCatalogBatchWithCursor(
				ctx, peerNodeID, resp.Entries, resp.MaxSeq, resp.PermVersion, resp.AllowedLibraries, resp.SnapshotHash, true,
			); err != nil {
				return totalApplied, err
			}
			if len(staleCovers) > 0 {
				n.purgePeerCoverCache(peerNodeID, staleCovers)
			}
			_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
			totalApplied += len(resp.Entries)
			if resp.MaxSeq > afterSeq {
				afterSeq = resp.MaxSeq
			}
			if !resp.HasMore {
				break
			}
		}
	} else {
		// Record online state, perm_version, and allowed library list even when no new seqs arrived.
		if _, err := n.store.ApplyPeerCatalogBatchWithCursor(
			ctx, peerNodeID, nil, manifest.HeadSeq, manifest.PermVersion, manifest.AllowedLibraries, manifest.SnapshotHash, true,
		); err != nil {
			return 0, err
		}
		_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
	}

	// Verify final snapshot hash against the peer's manifest; recover automatically on drift.
	if localHash, _, herr := n.store.LocalCatalogHashForPeer(ctx, peerNodeID, manifest.AllowedLibraries); herr == nil && manifest.SnapshotHash != "" && localHash != manifest.SnapshotHash {
		cnt, serr := n.syncPeerFullSnapshot(ctx, rec, manifest)
		if serr != nil {
			return totalApplied, serr
		}
		totalApplied += cnt
	}
	n.notify()
	return totalApplied, nil
}

func (n *Node) syncPeerFullSnapshot(ctx context.Context, rec storage.PairedPeer, manifest peer.CatalogManifestResponse) (int, error) {
	all := make([]storage.CatalogEntry, 0, manifest.Count)
	offset := 0
	headSeq := manifest.HeadSeq
	snapHash := manifest.SnapshotHash
	permVer := manifest.PermVersion
	allowed := manifest.AllowedLibraries
	for {
		page, err := peer.FetchCatalogSnapshot(ctx, n.peerID, rec, offset, 1000)
		if err != nil {
			return 0, err
		}
		all = append(all, page.Entries...)
		headSeq = page.HeadSeq
		snapHash = page.SnapshotHash
		permVer = page.PermVersion
		allowed = page.AllowedLibraries
		if !page.HasMore || len(page.Entries) == 0 {
			break
		}
		offset += len(page.Entries)
	}
	removed, err := n.store.ReplacePeerCatalogFromSnapshot(ctx, rec.NodeID, all, headSeq, permVer, allowed, snapHash)
	if err != nil {
		return 0, err
	}
	if len(removed) > 0 {
		n.purgePeerCoverCache(rec.NodeID, removed)
	}
	// Purge stale covers for any retained work whose metadata revision advanced past cached metadata.
	var staleCovers []identity.MediaID
	for _, e := range all {
		if _, fresh, _ := n.store.GetCachedPeerMetadata(ctx, rec.NodeID, e.MediaID, e.MetadataRevision); !fresh {
			staleCovers = append(staleCovers, e.MediaID)
		}
	}
	if len(staleCovers) > 0 {
		n.purgePeerCoverCache(rec.NodeID, staleCovers)
	}
	return len(all), nil
}

// SyncAllPeers runs incremental catalog sync against every paired peer.
func (n *Node) SyncAllPeers(ctx context.Context) (PeerSyncSummary, error) {
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return PeerSyncSummary{}, err
	}
	var sum PeerSyncSummary
	for _, p := range peers {
		cnt, err := n.SyncPeer(ctx, p.NodeID)
		if err != nil {
			sum.PeersOffline++
			continue
		}
		sum.PeersSynced++
		sum.EntriesAdded += cnt
	}
	return sum, nil
}

func (n *Node) lookupCachedRemoteSummary(ctx context.Context, mediaID identity.MediaID, minRev int64) (peer.RemoteSummary, bool) {
	nodeIDs, err := n.store.ListPeerNodesForMedia(ctx, mediaID)
	if err != nil {
		return peer.RemoteSummary{}, false
	}
	for _, nid := range nodeIDs {
		raw, ok, err := n.store.GetCachedPeerMetadata(ctx, nid, mediaID, minRev)
		if err != nil || !ok {
			continue
		}
		var rs peer.RemoteSummary
		if json.Unmarshal([]byte(raw), &rs) == nil && rs.Title != "" {
			return rs, true
		}
	}
	return peer.RemoteSummary{}, false
}

func (n *Node) hydrateRemoteSummaries(ctx context.Context, mediaIDs []identity.MediaID, out []CatalogSummary) {
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil || len(peers) == 0 {
		return
	}
	byID := make(map[identity.MediaID]int, len(out))
	for i, it := range out {
		byID[it.MediaID] = i
	}
	for _, p := range peers {
		if !p.Online || p.Address == "" {
			continue
		}
		fetchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		sums, err := peer.FetchMetadataSummaries(fetchCtx, n.peerID, p, mediaIDs)
		cancel()
		if err != nil {
			continue
		}
		for _, rs := range sums {
			if _, fresh, _ := n.store.GetCachedPeerMetadata(ctx, p.NodeID, rs.MediaID, rs.MetadataRevision); !fresh {
				n.purgePeerCoverCache(p.NodeID, []identity.MediaID{rs.MediaID})
			}
			raw, _ := json.Marshal(rs)
			_ = n.store.CachePeerMetadata(ctx, p.NodeID, rs.MediaID, rs.MetadataRevision, string(raw), 24*time.Hour)
			if idx, ok := byID[rs.MediaID]; ok {
				if !out[idx].LocalAvailable || out[idx].Title == "" || out[idx].Title == out[idx].Code {
					out[idx].Title = rs.Title
				}
				if !out[idx].LocalAvailable || out[idx].StudioName == "" {
					out[idx].StudioName = rs.StudioName
				}
				if !out[idx].LocalAvailable || out[idx].EditionCount == 0 {
					out[idx].EditionCount = rs.EditionCount
				}
				if rs.HasAV1 {
					out[idx].HasAV1 = true
				}
				if out[idx].VideoCodec == "" {
					out[idx].VideoCodec = rs.VideoCodec
				}
			}
		}
	}
}

// WorkLabel holds a minimal display code, title, and cover asset resolved from
// local media.db or cached peer metadata (used to label favorites/history rows).
type WorkLabel struct {
	Code       string
	Title      string
	CoverAsset string
}

// ResolveWorkLabels resolves display labels for ids from local media.db first,
// falling back to cached peer_metadata_cache summaries so remote favorites and
// watch history entries always display readable titles and codes.
func (n *Node) ResolveWorkLabels(ctx context.Context, ids []identity.MediaID) map[identity.MediaID]WorkLabel {
	out := make(map[identity.MediaID]WorkLabel, len(ids))
	if len(ids) == 0 {
		return out
	}
	if works, err := n.store.ListWorksByIDs(ctx, ids); err == nil {
		for mid, w := range works {
			out[mid] = WorkLabel{Code: w.Code, Title: w.Title, CoverAsset: w.CoverAsset}
		}
	}
	var needRemote []identity.MediaID
	for _, mid := range ids {
		if lbl, ok := out[mid]; ok && lbl.Title != "" {
			continue
		}
		if rs, ok := n.lookupCachedRemoteSummary(ctx, mid, 0); ok {
			out[mid] = WorkLabel{Code: rs.Code, Title: rs.Title}
			continue
		}
		needRemote = append(needRemote, mid)
	}
	if len(needRemote) > 0 {
		if peers, err := n.store.ListPairedPeers(ctx); err == nil {
			for _, p := range peers {
				if !p.Online || p.Address == "" || len(needRemote) == 0 {
					continue
				}
				fctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				sums, err := peer.FetchMetadataSummaries(fctx, n.peerID, p, needRemote)
				cancel()
				if err != nil {
					continue
				}
				for _, rs := range sums {
					raw, _ := json.Marshal(rs)
					_ = n.store.CachePeerMetadata(ctx, p.NodeID, rs.MediaID, rs.MetadataRevision, string(raw), 24*time.Hour)
					if lbl, ok := out[rs.MediaID]; !ok || lbl.Title == "" {
						out[rs.MediaID] = WorkLabel{Code: rs.Code, Title: rs.Title}
					}
				}
			}
		}
	}
	return out
}

func (n *Node) fetchRemoteWorkDetail(ctx context.Context, mediaID identity.MediaID) (WorkDetail, error) {
	nodeIDs, err := n.store.ListPeerNodesForMedia(ctx, mediaID)
	if err != nil || len(nodeIDs) == 0 {
		return WorkDetail{}, context.Canceled
	}
	for _, nid := range nodeIDs {
		p, err := n.store.GetPairedPeer(ctx, nid)
		if err != nil || !p.Online || p.Address == "" {
			continue
		}
		remote, err := peer.FetchRemoteWorkDetail(ctx, n.peerID, p, mediaID)
		if err != nil {
			continue
		}
		eds := make([]EditionDetail, 0, len(remote.Editions))
		for _, ed := range remote.Editions {
			prog, _ := n.store.GetEditionProgress(ctx, ed.EditionID)
			eds = append(eds, EditionDetail{Edition: ed, Progress: prog})
		}
		files := make([]identity.MediaFile, 0, len(remote.Files))
		for _, rf := range remote.Files {
			// Remote files carry FileID and technical specs ONLY — zero disk paths!
			files = append(files, identity.MediaFile{
				FileID:     rf.FileID,
				MediaID:    mediaID,
				EditionID:  rf.EditionID,
				LibraryID:  rf.LibraryID,
				NodeID:     rf.NodeID,
				DurationMs: rf.DurationMs,
				VideoCodec: rf.VideoCodec,
				AudioCodec: rf.AudioCodec,
				Container:  rf.Container,
				Width:      rf.Width,
				Height:     rf.Height,
				SizeBytes:  rf.SizeBytes,
				Available:  rf.Available,
			})
		}
		fav, _ := n.store.GetFavorite(ctx, mediaID)
		return WorkDetail{
			Work:      remote.Work,
			Relations: remote.Relations,
			Editions:  eds,
			Files:     files,
			Favorite:  fav,
		}, nil
	}
	return WorkDetail{}, context.DeadlineExceeded
}

// SearchGlobalWorks runs local full-text/facet search and, when a text query is
// present without local-only facets, fans out concurrently to online paired
// peers using the requested page and page size, deduplicating by MediaID.
func (n *Node) SearchGlobalWorks(ctx context.Context, f storage.WorkFilter) (CatalogSummaryPage, error) {
	pageNum := f.Page
	if pageNum < 1 {
		pageNum = 1
	}
	pageSize := f.PageSize
	if pageSize <= 0 || pageSize > 48 {
		pageSize = 24
	}
	f.Page = pageNum
	f.PageSize = pageSize

	q := strings.TrimSpace(f.Query)
	if q == "" || f.StudioID != "" || f.PerformerID != "" || f.SeriesID != "" || f.TagID != "" {
		return n.SearchWorks(ctx, f)
	}
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil || len(peers) == 0 {
		return n.SearchWorks(ctx, f)
	}
	var onlinePeers []storage.PairedPeer
	for _, pr := range peers {
		if pr.Online && pr.Address != "" {
			onlinePeers = append(onlinePeers, pr)
		}
	}
	if len(onlinePeers) == 0 {
		return n.SearchWorks(ctx, f)
	}

	// Fetch the requested page from local and every online peer, deduplicating
	// deterministically and tracking combined total without dropping page > 1.
	page, err := n.SearchWorks(ctx, f)
	if err != nil {
		return page, err
	}
	seen := make(map[identity.MediaID]int, len(page.Items))
	for i, it := range page.Items {
		seen[it.MediaID] = i
	}
	remotePage := pageNum

	var mu sync.Mutex
	var wg sync.WaitGroup
	var remoteTotalExtra int
	for _, pr := range onlinePeers {
		wg.Add(1)
		go func(p storage.PairedPeer) {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			resp, err := peer.SearchRemotePeer(sctx, n.peerID, p, q, remotePage, pageSize)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			dupsOnPage := 0
			for _, rs := range resp.Summaries {
				if idx, exists := seen[rs.MediaID]; exists {
					page.Items[idx].OnlinePeerCount++
					if rs.HasAV1 {
						page.Items[idx].HasAV1 = true
					}
					dupsOnPage++
					continue
				}
				seen[rs.MediaID] = len(page.Items)
				page.Items = append(page.Items, CatalogSummary{
					MediaID:          rs.MediaID,
					Namespace:        rs.Namespace,
					Code:             rs.Code,
					Title:            rs.Title,
					StudioName:       rs.StudioName,
					LocalAvailable:   false,
					OnlinePeerCount:  1,
					EditionCount:     rs.EditionCount,
					MetadataRevision: rs.MetadataRevision,
					VideoCodec:       rs.VideoCodec,
					HasAV1:           rs.HasAV1,
				})
			}
			addedTotal := resp.Total - dupsOnPage
			if addedTotal < 0 {
				addedTotal = 0
			}
			remoteTotalExtra += addedTotal
		}(pr)
	}
	wg.Wait()
	sort.SliceStable(page.Items, func(i, j int) bool {
		if page.Items[i].LocalAvailable != page.Items[j].LocalAvailable {
			return page.Items[i].LocalAvailable
		}
		if page.Items[i].Code != page.Items[j].Code {
			return page.Items[i].Code < page.Items[j].Code
		}
		return page.Items[i].MediaID < page.Items[j].MediaID
	})
	page.Total += remoteTotalExtra
	if len(page.Items) > page.Total {
		page.Total = len(page.Items)
	}
	return page, nil
}
