package core

import (
	"context"
	"encoding/json"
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

// SyncPeer pulls incremental lightweight catalog changes from one paired peer
// starting at its saved cursor, updates catalog.db idempotently, and marks the
// peer offline (retaining cached entries) if unreachable.
func (n *Node) SyncPeer(ctx context.Context, peerNodeID identity.NodeID) (int, error) {
	rec, err := n.store.GetPairedPeer(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}
	afterSeq, err := n.store.PeerCursor(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}
	totalApplied := 0
	for {
		resp, err := peer.FetchCatalogChanges(ctx, n.peerID, rec, afterSeq, 500)
		if err != nil {
			_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
			n.notify()
			return totalApplied, err
		}
		if _, err := n.store.ApplyPeerCatalogBatch(ctx, peerNodeID, resp.Entries, true); err != nil {
			return totalApplied, err
		}
		_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
		totalApplied += len(resp.Entries)
		if resp.MaxSeq <= afterSeq || len(resp.Entries) < 500 {
			break
		}
		afterSeq = resp.MaxSeq
	}
	n.notify()
	return totalApplied, nil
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
			raw, _ := json.Marshal(rs)
			_ = n.store.CachePeerMetadata(ctx, p.NodeID, rs.MediaID, rs.MetadataRevision, string(raw), 24*time.Hour)
			if idx, ok := byID[rs.MediaID]; ok {
				if out[idx].Title == "" || out[idx].Title == out[idx].Code {
					out[idx].Title = rs.Title
				}
				if out[idx].StudioName == "" {
					out[idx].StudioName = rs.StudioName
				}
				if out[idx].EditionCount == 0 {
					out[idx].EditionCount = rs.EditionCount
				}
			}
		}
	}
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
// peers, deduplicating by MediaID.
func (n *Node) SearchGlobalWorks(ctx context.Context, f storage.WorkFilter) (CatalogSummaryPage, error) {
	page, err := n.SearchWorks(ctx, f)
	if err != nil {
		return page, err
	}
	q := strings.TrimSpace(f.Query)
	if q == "" || f.StudioID != "" || f.PerformerID != "" || f.SeriesID != "" || f.TagID != "" {
		return page, nil
	}
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil || len(peers) == 0 {
		return page, nil
	}

	seen := make(map[identity.MediaID]int, len(page.Items))
	for i, it := range page.Items {
		seen[it.MediaID] = i
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, pr := range peers {
		if !pr.Online || pr.Address == "" {
			continue
		}
		wg.Add(1)
		go func(p storage.PairedPeer) {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			hits, err := peer.SearchRemotePeer(sctx, n.peerID, p, q, 24)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, rs := range hits {
				if idx, exists := seen[rs.MediaID]; exists {
					page.Items[idx].OnlinePeerCount++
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
				})
				page.Total++
			}
		}(pr)
	}
	wg.Wait()
	return page, nil
}
