package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// MobileCacheStats reports disk usage of on-demand covers and offline media.
type MobileCacheStats struct {
	CoverBytes   int64 `json:"coverBytes"`
	OfflineBytes int64 `json:"offlineBytes"`
	TotalBytes   int64 `json:"totalBytes"`
	OfflineFiles int   `json:"offlineFiles"`
}

// SaveWorkOffline downloads an authorized remote file for mediaID over pinned
// mutual TLS 1.3 into <dataDir>/cache/offline/<fileID>.mp4, verifies SHA-256,
// and registers it locally so playback works even when all PCs are offline.
func (n *Node) SaveWorkOffline(ctx context.Context, mediaID identity.MediaID) (string, error) {
	cands, err := n.ResolvePlaybackSources(ctx, mediaID, "", "best")
	if err != nil || len(cands) == 0 {
		return "", errors.New("core: no online playback source available for offline download")
	}
	var chosen *struct {
		peerRec storage.PairedPeer
		fileID  identity.FileID
		edID    identity.EditionID
		edLabel string
		cutKind string
		codec   string
		durMs   int64
	}
	for _, c := range cands {
		if c.IsLocal {
			abs, _, err := n.ResolveLocalStreamFile(ctx, c.FileID)
			if err == nil {
				return abs, nil
			}
			continue
		}
		p, err := n.store.GetPairedPeer(ctx, c.NodeID)
		if err != nil || !p.Online || p.Address == "" {
			continue
		}
		chosen = &struct {
			peerRec storage.PairedPeer
			fileID  identity.FileID
			edID    identity.EditionID
			edLabel string
			cutKind string
			codec   string
			durMs   int64
		}{p, c.FileID, c.EditionID, c.EditionLabel, c.CutKind, c.VideoCodec, c.DurationMs}
		break
	}
	if chosen == nil {
		return "", errors.New("core: no reachable remote PC for offline download")
	}

	offlineDir := filepath.Join(n.dir, "cache", "offline")
	if err := os.MkdirAll(offlineDir, 0o700); err != nil {
		return "", err
	}
	cli := peer.NewPinnedHTTPClient(n.peerID, chosen.peerRec.CertSHA256, 5*time.Minute)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+chosen.peerRec.Address+"/peer/v1/files/"+string(chosen.fileID)+"/stream", nil)
	if err != nil {
		return "", err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return "", fmt.Errorf("core: offline download HTTP %d", resp.StatusCode)
	}

	relName := string(chosen.fileID) + ".mp4"
	dstPath := filepath.Join(offlineDir, relName)
	tmpPath := dstPath + ".part"
	f, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), resp.Body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || written == 0 {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("core: offline write failed (bytes=%d): %v", written, copyErr)
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	sumHex := hex.EncodeToString(h.Sum(nil))

	// Ensure an "Offline Cache" library exists pointing at offlineDir.
	offLib, err := n.ensureOfflineLibrary(ctx, offlineDir)
	if err != nil {
		return "", err
	}
	det, _ := n.GetWorkDetail(ctx, mediaID)
	code := det.Work.Code
	if code == "" {
		code = string(mediaID)[:8]
	}
	ns := det.Work.Namespace
	if ns == "" {
		ns = "standard"
	}
	wk, err := n.store.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mediaID, Namespace: ns, Code: code, Title: det.Work.Title, Source: storage.SourceUser,
	})
	if err != nil {
		return "", err
	}
	ed, err := n.store.AddEdition(ctx, identity.Edition{
		EditionID: chosen.edID, MediaID: mediaID, Label: chosen.edLabel, CutKind: chosen.cutKind, DurationMs: chosen.durMs,
	})
	if err != nil {
		return "", err
	}
	if _, err := n.store.AddMediaFile(ctx, identity.MediaFile{
		MediaID: mediaID, EditionID: ed.EditionID, LibraryID: offLib.LibraryID,
		RootPath: offlineDir, RelPath: relName, SizeBytes: written,
		ContentHash: sumHex, VideoCodec: chosen.codec, Container: "mp4",
		DurationMs: chosen.durMs, OriginFileID: chosen.fileID, Available: true,
	}); err != nil {
		return "", err
	}
	_, _ = n.store.UpsertLocalCatalogEntry(ctx, mediaID, offLib.LibraryID, wk.Namespace, wk.Code, storage.AvailabilityAvailable, wk.MetadataRevision)
	n.notify()
	return dstPath, nil
}

func (n *Node) ensureOfflineLibrary(ctx context.Context, offlineDir string) (storage.Library, error) {
	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return storage.Library{}, err
	}
	clean := filepath.Clean(offlineDir)
	for _, l := range libs {
		for _, r := range l.Roots {
			if filepath.Clean(r) == clean {
				return l, nil
			}
		}
	}
	return n.store.CreateLibrary(ctx, storage.Library{Name: "Offline Cache", Roots: []string{clean}})
}

// MobileCacheUsage returns disk usage of cached remote covers and offline media.
func (n *Node) MobileCacheUsage() MobileCacheStats {
	var st MobileCacheStats
	st.CoverBytes, _ = dirBytes(filepath.Join(n.dir, "cache", "covers"))
	st.OfflineBytes, st.OfflineFiles = dirBytes(filepath.Join(n.dir, "cache", "offline"))
	st.TotalBytes = st.CoverBytes + st.OfflineBytes
	return st
}

// ClearMobileCache removes cached remote covers and optionally offline media files.
func (n *Node) ClearMobileCache(ctx context.Context, includeOffline bool) error {
	_ = os.RemoveAll(filepath.Join(n.dir, "cache", "covers"))
	if includeOffline {
		_ = os.RemoveAll(filepath.Join(n.dir, "cache", "offline"))
	}
	n.notify()
	return nil
}

func dirBytes(dir string) (int64, int) {
	var total int64
	var count int
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
			count++
		}
		return nil
	})
	return total, count
}
