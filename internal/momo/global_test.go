package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestGlobalCatalogSyncDedupPermissionsOfflineAndRevoke(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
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

	// Populate Node A: MOMO-104 + HARU-309.
	rootA := t.TempDir()
	libA, err := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "A-Main", Roots: []string{rootA}})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libA.LibraryID, RawCode: "MOMO-104.mp4", Title: "Summer Harbor Walk",
		RootPath: rootA, RelPath: "MOMO-104.mp4", VideoCodec: "av1", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libA.LibraryID, RawCode: "HARU-309.mp4", Title: "Rain Over Kyoto",
		RootPath: rootA, RelPath: "HARU-309.mp4", VideoCodec: "hevc", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Populate Node B: Main shared lib (MOMO-104 duplicate + SORA-042) AND Private unshared vault (PRIV-999).
	rootBMain := t.TempDir()
	rootBPriv := t.TempDir()
	libBMain, err := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "B-Main", Roots: []string{rootBMain}})
	if err != nil {
		t.Fatal(err)
	}
	libBPriv, err := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "B-Private", Roots: []string{rootBPriv}})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBMain.LibraryID, RawCode: "MOMO-104.mp4", Title: "Summer Harbor Walk",
		RootPath: rootBMain, RelPath: "MOMO-104.mp4", VideoCodec: "av1", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	wSora, _, _, err := nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBMain.LibraryID, RawCode: "SORA-042.mp4", Title: "Winter Observatory",
		RootPath: rootBMain, RelPath: "SORA-042.mp4", VideoCodec: "hevc", Container: "mkv", Width: 1920, Height: 1080,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBPriv.LibraryID, RawCode: "PRIV-999.mp4", Title: "Private Vault Item",
		RootPath: rootBPriv, RelPath: "PRIV-999.mp4", VideoCodec: "h264", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Enable remote access on Node B and pair Node A -> Node B over mTLS 1.3.
	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := nodeB.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}

	// Before granting Browse permission on B-Main, sync must yield 0 entries (deny-by-default!).
	sum0, err := nodeA.SyncAllPeers(ctx)
	if err != nil || sum0.EntriesAdded != 0 {
		t.Fatalf("expected 0 entries before permission granted, got %+v err=%v", sum0, err)
	}

	// Grant Browse on B-Main ONLY (keep B-Private unshared!).
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libBMain.LibraryID, CanBrowse: true, CanPlay: true,
	}); err != nil {
		t.Fatal(err)
	}

	// Sync Node A from Node B: MOMO-104 deduplicates -> GlobalWorks = 3 (MOMO-104, HARU-309, SORA-042), NOT 4, and PRIV-999 never leaks!
	sum1, err := nodeA.SyncAllPeers(ctx)
	if err != nil || sum1.PeersSynced != 1 || sum1.EntriesAdded != 2 {
		t.Fatalf("SyncAllPeers = %+v err=%v, want synced=1 entries=2", sum1, err)
	}
	stA, _ := nodeA.Status(ctx)
	if stA.GlobalWorks != 3 || stA.LocalWorks != 2 {
		t.Fatalf("Node A counts = global:%d local:%d, want global:3 local:2", stA.GlobalWorks, stA.LocalWorks)
	}

	// On-demand page hydration fetches SORA-042's title ("Winter Observatory") from Node B and caches it in media.db!
	page, err := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "all", Page: 1, PageSize: 24})
	if err != nil || page.Total != 3 {
		t.Fatalf("ListCatalogPage = %d err=%v, want 3", page.Total, err)
	}
	foundSora := false
	for _, it := range page.Items {
		if it.Code == "PRIV-999" {
			t.Fatal("unshared Private Vault work PRIV-999 leaked across peers!")
		}
		if it.MediaID == wSora.MediaID {
			foundSora = true
			if it.Title != "Winter Observatory" || it.OnlinePeerCount != 1 || it.LocalAvailable {
				t.Fatalf("SORA-042 hydrated summary unexpected: %+v", it)
			}
		}
	}
	if !foundSora {
		t.Fatal("SORA-042 missing from Node A global catalog")
	}

	// On-demand GetWorkDetail for remote SORA-042 returns FileID specs with ZERO remote disk paths!
	detail, err := nodeA.GetWorkDetail(ctx, wSora.MediaID)
	if err != nil || detail.Work.Title != "Winter Observatory" || len(detail.Files) != 1 {
		t.Fatalf("remote GetWorkDetail = %+v err=%v", detail, err)
	}
	if detail.Files[0].RootPath != "" || detail.Files[0].RelPath != "" || !identity.ValidID(string(detail.Files[0].FileID)) {
		t.Fatalf("remote file leaked disk path or invalid FileID: %+v", detail.Files[0])
	}

	// Distributed full-text search from Node A finds "Winter Observatory" on Node B!
	searchPage, err := nodeA.SearchGlobalWorks(ctx, storage.WorkFilter{Query: "Winter Observatory", Page: 1, PageSize: 24})
	if err != nil || searchPage.Total != 1 || searchPage.Items[0].Code != "SORA-042" {
		t.Fatalf("SearchGlobalWorks = %+v err=%v", searchPage, err)
	}

	// Disconnect Node B -> Node A marks SORA-042 offline while retaining its catalog entry.
	if err := nodeB.SetRemoteAccess(ctx, false, ""); err != nil {
		t.Fatal(err)
	}
	sumOff, _ := nodeA.SyncAllPeers(ctx)
	if sumOff.PeersOffline != 1 {
		t.Fatalf("expected 1 offline peer after stopping Node B, got %+v", sumOff)
	}
	pageOff, _ := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 24})
	if pageOff.Total != 1 || pageOff.Items[0].OnlinePeerCount != 0 || pageOff.Items[0].OfflinePeerCount != 1 {
		t.Fatalf("expected offline remote item retained, got %+v", pageOff)
	}

	// Reconnect Node B on same port + add YUKI-117 -> incremental afterSeq catch-up brings GlobalWorks = 4!
	if err := nodeB.SetRemoteAccess(ctx, true, nodeB.Config().PeerListenAddr); err != nil {
		t.Fatal(err)
	}
	// Update Node A's stored peer address since ephemeral port changed on restart.
	_ = nodeA.Store().TouchPeerSeen(ctx, nodeB.Config().NodeID, nodeB.PeerListenAddr())
	if err := os.WriteFile(filepath.Join(rootBMain, "YUKI-117.mp4"), []byte("yuki"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, _, err = nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBMain.LibraryID, RawCode: "YUKI-117.mp4", Title: "Morning Bakery",
		RootPath: rootBMain, RelPath: "YUKI-117.mp4", VideoCodec: "av1", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	sumCatchup, err := nodeA.SyncAllPeers(ctx)
	if err != nil || sumCatchup.EntriesAdded != 1 {
		t.Fatalf("incremental catch-up = %+v err=%v, want entries=1", sumCatchup, err)
	}
	stA2, _ := nodeA.Status(ctx)
	if stA2.GlobalWorks != 4 {
		t.Fatalf("GlobalWorks after incremental catch-up = %d, want 4", stA2.GlobalWorks)
	}

	// Revoke Node B on Node A -> SORA-042 and YUKI-117 and cached metadata purged immediately!
	if err := nodeA.RevokePeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	stA3, _ := nodeA.Status(ctx)
	if stA3.GlobalWorks != 2 || stA3.TotalPeers != 0 {
		t.Fatalf("after RevokePeer: global=%d peers=%d, want 2, 0", stA3.GlobalWorks, stA3.TotalPeers)
	}
}
