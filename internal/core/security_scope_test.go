package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/fetch"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

type recordingProvider struct {
	seen []identity.MediaID
}

func (p *recordingProvider) ID() string                    { return "local" }
func (p *recordingProvider) Version() string               { return "test-1" }
func (p *recordingProvider) SupportsNamespace(string) bool { return true }
func (p *recordingProvider) Lookup(_ context.Context, q fetch.LookupQuery) (fetch.Candidate, error) {
	p.seen = append(p.seen, q.MediaID)
	return fetch.Candidate{
		ProviderID: p.ID(),
		Confidence: 0.99,
		Title:      "Fetched " + q.Code,
	}, nil
}

func TestRemoteManageScopeFetchScopeAndCoverRevocation(t *testing.T) {
	ctx := context.Background()
	pc, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	mob, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mob.Close()

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := pc.CreateLibrary(ctx, CreateLibraryInput{Name: "LibA", Roots: []string{rootA}})
	libB, _ := pc.CreateLibrary(ctx, CreateLibraryInput{Name: "LibB", Roots: []string{rootB}})
	_ = os.WriteFile(filepath.Join(rootA, "AAA-001.mp4"), []byte("video-a"), 0o600)
	_ = os.WriteFile(filepath.Join(rootB, "BBB-002.mp4"), []byte("video-b"), 0o600)
	wA, _, _, _ := pc.RegisterWork(ctx, RegisterWorkInput{LibraryID: libA.LibraryID, RawCode: "AAA-001", Title: "", RootPath: rootA, RelPath: "AAA-001.mp4", Container: "mp4", SizeBytes: 7})
	wB, _, _, _ := pc.RegisterWork(ctx, RegisterWorkInput{LibraryID: libB.LibraryID, RawCode: "BBB-002", Title: "", RootPath: rootB, RelPath: "BBB-002.mp4", Container: "mp4", SizeBytes: 7})

	// Attach a real cover file to wA.
	coverPath := filepath.Join(pc.Store().AssetsDir(), "cov-a.png")
	_ = os.WriteFile(coverPath, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0o600)
	_, _ = pc.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: wA.MediaID, Namespace: wA.Namespace, Code: wA.Code, CoverAsset: "cov-a.png", Source: storage.SourceUser})

	// 1. RunFetchMissing scoped to libA must NOT touch wB!
	rec := &recordingProvider{}
	pc.FetchEngine().Register(rec)
	if _, err := pc.RunFetchMissing(ctx, libA.LibraryID, fetch.ModeFillMissing); err != nil {
		t.Fatal(err)
	}
	for _, seen := range rec.seen {
		if seen == wB.MediaID {
			t.Fatalf("RunFetchMissing(libA) leaked into libB work %s", wB.MediaID)
		}
	}
	if len(rec.seen) != 1 || rec.seen[0] != wA.MediaID {
		t.Fatalf("expected only wA fetched, got %+v", rec.seen)
	}

	// 2. Pair and grant CanEdit + CanBrowse + CanPlay ONLY on libA.
	_ = pc.SetRemoteAccess(ctx, true, "127.0.0.1:0")
	inv, _ := pc.CreatePairingInvite(ctx)
	if _, err := mob.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mob.Config().NodeID, LibraryID: libA.LibraryID, CanBrowse: true, CanPlay: true, CanEdit: true,
	})
	_, _ = mob.SyncAllPeers(ctx)

	// Empty target must be rejected.
	if _, err := mob.TriggerRemoteManage(ctx, pc.Config().NodeID, peer.ManageTriggerRequest{Action: "organize"}); err == nil {
		t.Fatal("expected error for remote manage with empty target")
	}
	// Cross-library trigger on libB must be forbidden.
	if _, err := mob.TriggerRemoteManage(ctx, pc.Config().NodeID, peer.ManageTriggerRequest{Action: "organize", LibraryID: libB.LibraryID}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for libB, got %v", err)
	}
	// Work in libB must be forbidden even without LibraryID or with spoofed LibraryID=libA.
	if _, err := mob.TriggerRemoteManage(ctx, pc.Config().NodeID, peer.ManageTriggerRequest{Action: "fetch", MediaID: wB.MediaID}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for wB without lib, got %v", err)
	}
	if _, err := mob.TriggerRemoteManage(ctx, pc.Config().NodeID, peer.ManageTriggerRequest{Action: "fetch", LibraryID: libA.LibraryID, MediaID: wB.MediaID}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for wB with spoofed libA, got %v", err)
	}
	// Backup trigger on libA without CanBackup must be forbidden.
	if _, err := mob.TriggerRemoteManage(ctx, pc.Config().NodeID, peer.ManageTriggerRequest{Action: "backup", LibraryID: libA.LibraryID}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for backup without CanBackup, got %v", err)
	}

	// 3. Cached remote cover must be purged on RevokePeer.
	cached, err := mob.CoverOrRemoteCachePath(ctx, wA.MediaID, "")
	if err != nil {
		t.Fatalf("CoverOrRemoteCachePath: %v", err)
	}
	if _, err := os.Stat(cached); err != nil {
		t.Fatalf("expected cached cover on disk: %v", err)
	}
	if err := mob.RevokePeer(ctx, pc.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cached); !os.IsNotExist(err) {
		t.Fatalf("cached cover survived RevokePeer: %s (err=%v)", cached, err)
	}
}

func TestOfflineCacheExtensionDigestAndClear(t *testing.T) {
	ctx := context.Background()
	pc, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	mob, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mob.Close()

	root := t.TempDir()
	lib, _ := pc.CreateLibrary(ctx, CreateLibraryInput{Name: "PC", Roots: []string{root}})
	payload := []byte("MATROSKA-SYNTHETIC-STREAM-DATA")
	_ = os.WriteFile(filepath.Join(root, "MKV-001.mkv"), payload, 0o600)
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	wk, _, mf, err := pc.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "MKV-001", Title: "Matroska Sample",
		RootPath: root, RelPath: "MKV-001.mkv", Container: "mkv", VideoCodec: "h264", SizeBytes: int64(len(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}
	// First set a deliberately WRONG hash on PC to confirm client rejects digest mismatch!
	mf.ContentHash = strings.Repeat("0", 64)
	_, _ = pc.Store().AddMediaFile(ctx, mf)

	_ = pc.SetRemoteAccess(ctx, true, "127.0.0.1:0")
	inv, _ := pc.CreatePairingInvite(ctx)
	_, _ = mob.PairWithPeer(ctx, inv.URI, "", "")
	_ = pc.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mob.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true,
	})
	_, _ = mob.SyncAllPeers(ctx)

	if _, err := mob.SaveWorkOffline(ctx, wk.MediaID); err == nil {
		t.Fatal("expected SaveWorkOffline to reject mismatched source SHA-256")
	}

	// Now set the true SHA-256 and confirm .mkv extension is preserved.
	mf.ContentHash = sumHex
	_, _ = pc.Store().AddMediaFile(ctx, mf)
	saved, err := mob.SaveWorkOffline(ctx, wk.MediaID)
	if err != nil {
		t.Fatalf("SaveWorkOffline: %v", err)
	}
	if !strings.HasSuffix(saved, ".mkv") {
		t.Fatalf("expected .mkv extension preserved, got %s", saved)
	}

	// Clearing offline cache removes file AND DB availability (no longer ranked local).
	if err := mob.ClearMobileCache(ctx, true); err != nil {
		t.Fatal(err)
	}
	page, err := mob.ListCatalogPage(ctx, storage.CatalogQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range page.Items {
		if it.MediaID == wk.MediaID && it.LocalAvailable {
			t.Fatal("work still reported LocalAvailable after ClearMobileCache(true)")
		}
	}
	cands, _ := mob.ResolvePlaybackSources(ctx, wk.MediaID, "", "best")
	for _, c := range cands {
		if c.IsLocal {
			t.Fatal("cleared offline file still returned as local playback candidate")
		}
	}
}

func TestEditWorkMetadataLocksStudioSeriesPerformersTags(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	lib, _ := n.CreateLibrary(ctx, CreateLibraryInput{Name: "L", Roots: []string{t.TempDir()}})
	wk, _, _, err := n.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "LCK-001", Title: "Init"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.EditWorkMetadata(ctx, wk.MediaID, EditWorkInput{
		Title: "Manual Title", StudioName: "Manual Studio", SeriesName: "Manual Series",
		Performers: []string{"Alice"}, ReplacePerfs: true,
		Tags: []string{"Curated"}, ReplaceTags: true,
		LockEdited: true,
	}); err != nil {
		t.Fatal(err)
	}
	// Automated import must NOT overwrite any of the locked fields.
	if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wk.MediaID, Namespace: wk.Namespace, Code: wk.Code,
		Title: "Imported Title", StudioName: "Imported Studio", SeriesName: "Imported Series",
		Performers: []string{"Bob"}, ReplacePerfs: true,
		Tags: []string{"Spam"}, ReplaceTags: true,
		Source: storage.SourceImport,
	}); err != nil {
		t.Fatal(err)
	}
	det, err := n.GetWorkDetail(ctx, wk.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	if det.Work.Title != "Manual Title" || det.Relations.StudioName != "Manual Studio" || det.Relations.SeriesName != "Manual Series" {
		t.Fatalf("locked scalar fields overwritten: title=%q studio=%q series=%q", det.Work.Title, det.Relations.StudioName, det.Relations.SeriesName)
	}
	if len(det.Relations.Performers) != 1 || det.Relations.Performers[0].Name != "Alice" {
		t.Fatalf("locked performers overwritten: %+v", det.Relations.Performers)
	}
	if len(det.Relations.Tags) != 1 || det.Relations.Tags[0].Name != "Curated" {
		t.Fatalf("locked tags overwritten: %+v", det.Relations.Tags)
	}
}
