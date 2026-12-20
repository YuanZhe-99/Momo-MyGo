package momo

import (
	"context"
	"fmt"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/backup"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestSyncConsistencyAllNineReviewBugs(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	nodeA, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeA.Close() })

	nodeB, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	rootShared1 := t.TempDir()
	rootHidden := t.TempDir()
	rootShared2 := t.TempDir()
	libShared1, _ := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "Shared1", Roots: []string{rootShared1}})
	libHidden, _ := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "Hidden", Roots: []string{rootHidden}})
	libShared2, _ := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "Shared2", Roots: []string{rootShared2}})

	// Seed 1 work in Shared2 BEFORE pairing (tests backfill when newly granted later).
	wLater, _, _, err := nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libShared2.LibraryID, RawCode: "BACK-001.mp4", Title: "Backfill Target",
		RootPath: rootShared2, RelPath: "BACK-001.mp4", VideoCodec: "h264", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Seed 1 work in Shared1 with a synthetic cover image.
	coverFile := filepath.Join(nodeB.Store().AssetsDir(), "first-cover.png")
	if err := os.WriteFile(coverFile, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4}, 0o600); err != nil {
		t.Fatal(err)
	}
	wFirst, _, _, err := nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libShared1.LibraryID, RawCode: "SYNC-001.mp4", Title: "Original Title One",
		RootPath: rootShared1, RelPath: "SYNC-001.mp4", VideoCodec: "av1", Container: "mkv",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = nodeB.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wFirst.MediaID, CoverAsset: "first-cover.png", Source: storage.SourceUser,
	})

	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := nodeB.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libShared1.LibraryID, CanBrowse: true, CanPlay: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	// Hydrate page & cache cover for SYNC-001 on Node A.
	p1, err := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if err != nil || p1.Total != 1 || p1.Items[0].Title != "Original Title One" || !p1.Items[0].HasAV1 {
		t.Fatalf("initial hydrated page unexpected: %+v err=%v", p1, err)
	}
	cachedCover, err := nodeA.CoverOrRemoteCachePath(ctx, wFirst.MediaID, "")
	if err != nil {
		t.Fatalf("CoverOrRemoteCachePath: %v", err)
	}

	// Bug 1: Insert 500 unshared entries in Hidden between SYNC-001 and SYNC-002 -> SYNC-002 must still sync!
	for i := 1; i <= 500; i++ {
		code := fmt.Sprintf("HID-%04d", i)
		mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if _, err := nodeB.Store().UpsertLocalCatalogEntry(ctx, mid, libHidden.LibraryID, identity.NamespaceStandard, code, storage.AvailabilityAvailable, 1); err != nil {
			t.Fatalf("insert hidden %d: %v", i, err)
		}
	}
	wSecond, _, _, err := nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libShared1.LibraryID, RawCode: "SYNC-002.mp4", Title: "After Five Hundred Hidden",
		RootPath: rootShared1, RelPath: "SYNC-002.mp4", VideoCodec: "hevc", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	p2, err := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if err != nil || p2.Total != 2 {
		t.Fatalf("Bug 1: expected 2 shared works after 500 hidden rows, got %d err=%v", p2.Total, err)
	}

	// Bug 5: Manual title edit on Node B updates Node A's list title & refreshes cached cover.
	now = now.Add(time.Minute)
	if _, err := nodeB.EditWorkMetadata(ctx, wFirst.MediaID, EditWorkInput{Title: "Renamed Title One", LockEdited: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	p3, err := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	var gotTitle string
	for _, it := range p3.Items {
		if it.MediaID == wFirst.MediaID {
			gotTitle = it.Title
		}
	}
	if gotTitle != "Renamed Title One" {
		t.Fatalf("Bug 5: peer list still shows stale title %q, want %q", gotTitle, "Renamed Title One")
	}
	if _, err := os.Stat(cachedCover); !os.IsNotExist(err) {
		t.Fatalf("Bug 5: expected stale cached cover to be invalidated after metadata revision bump")
	}

	// Bug 6: Replaying an older catalog seq must NOT regress catalog_fts.
	if _, err := nodeA.Store().ApplyPeerCatalogBatch(ctx, nodeB.Config().NodeID, []storage.CatalogEntry{
		{MediaID: wSecond.MediaID, NodeID: nodeB.Config().NodeID, LibraryID: libShared1.LibraryID, Namespace: identity.NamespaceStandard, Code: "OLD-STALE", Availability: storage.AvailabilityAvailable, MetadataRevision: 1, Seq: 1},
	}, true); err != nil {
		t.Fatal(err)
	}
	ftsHit, _ := nodeA.Store().QueryGlobalCatalog(ctx, storage.CatalogQuery{Scope: "remote", Query: "SYNC-002"})
	ftsStale, _ := nodeA.Store().QueryGlobalCatalog(ctx, storage.CatalogQuery{Scope: "remote", Query: "OLD-STALE"})
	if ftsHit.Total != 1 || ftsStale.Total != 0 {
		t.Fatalf("Bug 6: FTS regressed on stale replay: sync002=%d stale=%d", ftsHit.Total, ftsStale.Total)
	}

	// Bug 2: Grant Browse on Shared2 (whose BACK-001 predates pairing) -> must backfill!
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libShared2.LibraryID, CanBrowse: true, CanPlay: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	p4, _ := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if p4.Total != 3 {
		t.Fatalf("Bug 2: granting Shared2 did not backfill BACK-001; total=%d", p4.Total)
	}

	// Re-cache cover for SYNC-001, then Bug 3 & 4: Revoke Shared1 -> index, cached metadata, and cover purged!
	cachedCover2, err := nodeA.CoverOrRemoteCachePath(ctx, wFirst.MediaID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libShared1.LibraryID, CanBrowse: false, CanPlay: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	p5, _ := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if p5.Total != 1 || p5.Items[0].MediaID != wLater.MediaID {
		t.Fatalf("Bug 3: revoking Shared1 left stale entries: %+v", p5.Items)
	}
	if _, ok, _ := nodeA.Store().GetCachedPeerMetadata(ctx, nodeB.Config().NodeID, wFirst.MediaID, 1); ok {
		t.Fatal("Bug 3: peer_metadata_cache still retains revoked work")
	}
	if _, err := os.Stat(cachedCover2); !os.IsNotExist(err) {
		t.Fatal("Bug 4: cached cover for revoked library work survived")
	}

	// Snapshot drift recovery: drop BACK-001 from Node A's catalog without moving cursor -> SyncPeer restores it.
	if _, err := nodeA.Store().PrunePeerCatalogLibraries(ctx, nodeB.Config().NodeID, map[identity.LibraryID]bool{}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	p6, _ := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if p6.Total != 1 || p6.Items[0].MediaID != wLater.MediaID {
		t.Fatalf("snapshot hash drift recovery failed: %+v", p6)
	}

	// Bug 8: Remote search page 2 + pre-limit library filter.
	for i := 1; i <= 5; i++ {
		_, _, _, _ = nodeB.RegisterWork(ctx, RegisterWorkInput{
			LibraryID: libHidden.LibraryID, RawCode: fmt.Sprintf("SHH-%03d.mp4", i), Title: fmt.Sprintf("Harbor Secret %d", i),
			RootPath: rootHidden, RelPath: fmt.Sprintf("SHH-%03d.mp4", i), VideoCodec: "h264", Container: "mp4",
		})
	}
	for i := 1; i <= 5; i++ {
		_, _, _, _ = nodeB.RegisterWork(ctx, RegisterWorkInput{
			LibraryID: libShared2.LibraryID, RawCode: fmt.Sprintf("HBR-%03d.mp4", i), Title: fmt.Sprintf("Harbor Breeze %d", i),
			RootPath: rootShared2, RelPath: fmt.Sprintf("HBR-%03d.mp4", i), VideoCodec: "h264", Container: "mp4",
		})
	}
	sp1, err := nodeA.SearchGlobalWorks(ctx, storage.WorkFilter{Query: "Harbor", Page: 1, PageSize: 2})
	sp2, err2 := nodeA.SearchGlobalWorks(ctx, storage.WorkFilter{Query: "Harbor", Page: 2, PageSize: 2})
	if err != nil || err2 != nil || len(sp1.Items) != 2 || len(sp2.Items) != 2 || sp1.Total != 5 {
		t.Fatalf("Bug 8: remote search paging failed: p1=%d/%d (%v) p2=%d (%v)", len(sp1.Items), sp1.Total, err, len(sp2.Items), err2)
	}
	if sp1.Items[0].MediaID == sp2.Items[0].MediaID || sp1.Items[1].MediaID == sp2.Items[1].MediaID {
		t.Fatalf("Bug 8: page 2 repeated page 1 items: p1=%+v p2=%+v", sp1.Items, sp2.Items)
	}
	for _, it := range append(sp1.Items, sp2.Items...) {
		if it.Title[:13] == "Harbor Secret" {
			t.Fatalf("Bug 8: hidden library leaked into remote search: %+v", it)
		}
	}

	// Bug 7: 501 userdata ops delivered across paginated push/pull when authorized.
	_ = nodeB.SetPeerUserdataPermission(ctx, nodeA.Config().NodeID, true)
	_ = nodeA.SetPeerUserdataPermission(ctx, nodeB.Config().NodeID, true)
	for i := 1; i <= 500; i++ {
		_, _ = nodeA.SetFavorite(ctx, wLater.MediaID, i%2 == 1, 1+(i%5), fmt.Sprintf("note-%d", i))
	}
	_, _ = nodeA.SetFavorite(ctx, wLater.MediaID, true, 5, "op-501-final")
	peerRec, _ := nodeA.Store().GetPairedPeer(ctx, nodeB.Config().NodeID)
	pushed, err := backup.PushUserdataToPeer(ctx, nodeA.Store(), nodeA.PeerIdentity(), peerRec)
	if err != nil {
		t.Fatalf("Bug 7 push: %v", err)
	}
	if pushed == 0 {
		t.Fatal("Bug 7: expected pushed ops > 0")
	}
	favB, _ := nodeB.Store().GetFavorite(ctx, wLater.MediaID)
	if favB.Note != "op-501-final" || !favB.Favored || favB.Rating != 5 {
		t.Fatalf("Bug 7: 501st userdata op did not arrive: %+v", favB)
	}
}
