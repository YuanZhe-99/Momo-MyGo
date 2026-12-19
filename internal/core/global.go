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
	localName := strings.TrimSpace(n.Config().DisplayName)
	manifest, err := peer.FetchCatalogManifestWithName(ctx, n.peerID, localName, rec)
	if err != nil && len(rec.EffectiveAddresses()) > 1 {
		if info, perr := peer.PingPeerInfoWithName(ctx, n.peerID, localName, rec); perr == nil {
			if n.applyPeerDisplayName(ctx, peerNodeID, rec.DisplayName, info.DisplayName) {
				rec.DisplayName = strings.TrimSpace(info.DisplayName)
			}
			if localName != "" && info.NameHeaderSeen {
				n.markDisplayNameAnnounced(peerNodeID, localName)
			}
			if info.MatchedAddr != "" && info.MatchedAddr != rec.Address {
				_ = n.store.TouchPeerSeen(ctx, peerNodeID, info.MatchedAddr)
				rec.Address = info.MatchedAddr
				manifest, err = peer.FetchCatalogManifestWithName(ctx, n.peerID, localName, rec)
			}
		}
	}
	if err != nil {
		_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
		n.notify()
		return 0, err
	}
	if n.applyPeerDisplayName(ctx, peerNodeID, rec.DisplayName, manifest.DisplayName) {
		rec.DisplayName = strings.TrimSpace(manifest.DisplayName)
	}
	if localName != "" {
		if manifest.NameHeaderSeen {
			n.markDisplayNameAnnounced(peerNodeID, localName)
		} else if n.displayNameAnnounced(peerNodeID) != localName {
			pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			_ = n.syncPeerDisplayName(pctx, rec)
			cancel()
		}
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
				PartNumber: rf.PartNumber,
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
	if q == "" || len(f.LibraryIDs) > 0 || f.StudioID != "" || f.PerformerID != "" || f.SeriesID != "" || f.TagID != "" || len(f.TagIDs) > 0 {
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

	// Fetch enough deterministic prefix items (window = pageNum * pageSize) from
	// local and every online peer so cross-node pagination never overflows pageSize,
	// drops boundary items, or duplicates items across pages.
	window := pageNum * pageSize
	const maxChunk = 48
	fetchLocalWindow := func() ([]CatalogSummary, int, error) {
		var collected []CatalogSummary
		total := 0
		chunk := pageSize
		if window > chunk {
			chunk = window
		}
		if chunk > maxChunk {
			chunk = maxChunk
		}
		for p := 1; len(collected) < window; p++ {
			lf := f
			lf.Page = p
			lf.PageSize = chunk
			lp, err := n.SearchWorks(ctx, lf)
			if err != nil {
				return nil, 0, err
			}
			total = lp.Total
			collected = append(collected, lp.Items...)
			if len(lp.Items) < chunk || len(collected) >= total {
				break
			}
		}
		return collected, total, nil
	}

	localItems, localTotal, err := fetchLocalWindow()
	if err != nil {
		return CatalogSummaryPage{}, err
	}
	merged := make([]CatalogSummary, 0, len(localItems)+pageSize)
	seen := make(map[identity.MediaID]int, len(localItems)+pageSize)
	for _, it := range localItems {
		if _, exists := seen[it.MediaID]; exists {
			continue
		}
		seen[it.MediaID] = len(merged)
		merged = append(merged, it)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var remoteTotalExtra int
	for _, pr := range onlinePeers {
		wg.Add(1)
		go func(p storage.PairedPeer) {
			defer wg.Done()
			chunk := window
			if chunk > maxChunk {
				chunk = maxChunk
			}
			var peerItems []peer.RemoteSummary
			peerTotal := 0
			for rp := 1; len(peerItems) < window; rp++ {
				sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				resp, err := peer.SearchRemotePeer(sctx, n.peerID, p, q, rp, chunk)
				cancel()
				if err != nil {
					break
				}
				peerTotal = resp.Total
				peerItems = append(peerItems, resp.Summaries...)
				if len(resp.Summaries) < chunk || len(peerItems) >= peerTotal {
					break
				}
			}
			if len(peerItems) == 0 && peerTotal == 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			dups := 0
			for _, rs := range peerItems {
				if idx, exists := seen[rs.MediaID]; exists {
					merged[idx].OnlinePeerCount++
					if rs.HasAV1 {
						merged[idx].HasAV1 = true
					}
					dups++
					continue
				}
				seen[rs.MediaID] = len(merged)
				merged = append(merged, CatalogSummary{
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
			addedTotal := peerTotal - dups
			if addedTotal < 0 {
				addedTotal = 0
			}
			remoteTotalExtra += addedTotal
		}(pr)
	}
	wg.Wait()
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].LocalAvailable != merged[j].LocalAvailable {
			return merged[i].LocalAvailable
		}
		if merged[i].Code != merged[j].Code {
			return merged[i].Code < merged[j].Code
		}
		return merged[i].MediaID < merged[j].MediaID
	})
	total := localTotal + remoteTotalExtra
	if len(merged) > total {
		total = len(merged)
	}
	start := (pageNum - 1) * pageSize
	var pageItems []CatalogSummary
	if start < len(merged) {
		end := start + pageSize
		if end > len(merged) {
			end = len(merged)
		}
		pageItems = merged[start:end]
	}
	return CatalogSummaryPage{
		Items: pageItems,
		Total: total,
		Page:  pageNum,
		Size:  pageSize,
	}, nil
}
