package momo

import (
	"context"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func openTestNode(t *testing.T, displayName string) *Node {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	cfg.DisplayName = displayName
	cfg.RemoteAccessEnabled = false
	if err := config.Save(dir, cfg); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	n, err := Open(context.Background(), dir, nil)
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	t.Cleanup(func() { _ = n.Close() })
	return n
}

func TestMoveWorkFilesToLibraryAndEditionScope(t *testing.T) {
	ctx := context.Background()
	n := openTestNode(t, "Test-PC")

	rootA := filepath.Join(t.TempDir(), "libA")
	rootB := filepath.Join(t.TempDir(), "libB")
	if err := os.MkdirAll(filepath.Join(rootA, "2026", "MOMO-201"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootB, 0o755); err != nil {
		t.Fatal(err)
	}

	libA, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Mode: storage.ModeOrganize, Roots: []string{rootA}})
	if err != nil {
		t.Fatalf("CreateLibrary A: %v", err)
	}
	if err := n.Store().SetLibraryOrganizeConfirmed(ctx, libA.LibraryID, true); err != nil {
		t.Fatalf("confirm libA: %v", err)
	}
	libB, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "Archive", Mode: storage.ModeIndexOnly, Roots: []string{rootB}})
	if err != nil {
		t.Fatalf("CreateLibrary B: %v", err)
	}

	writeBytes := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rel1 := "2026/MOMO-201/MOMO-201.mp4"
	rel2 := "2026/MOMO-201/MOMO-201-UC.mp4"
	writeBytes(filepath.Join(rootA, filepath.FromSlash(rel1)), "orig-video-bytes-12345")
	writeBytes(filepath.Join(rootA, "2026", "MOMO-201", "MOMO-201.srt"), "sub-1")
	writeBytes(filepath.Join(rootA, filepath.FromSlash(rel2)), "uc-video-bytes-67890")
	writeBytes(filepath.Join(rootA, "2026", "MOMO-201", "MOMO-201-UC.srt"), "sub-2")
	writeBytes(filepath.Join(rootA, "2026", "MOMO-201", "poster.jpg"), "fake-jpeg-cover")
	writeBytes(filepath.Join(rootA, "2026", "MOMO-201", "MOMO-201-poster.jpg"), "fake-jpeg-cover")

	mid, err := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-201")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID:    mid,
		Namespace:  identity.NamespaceStandard,
		Code:       "MOMO-201",
		Title:      "Synthetic Work",
		CoverAsset: "momo201-cover.jpg",
	}); err != nil {
		t.Fatalf("UpsertWork: %v", err)
	}
	ed1, err := n.Store().AddEdition(ctx, identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original"})
	if err != nil {
		t.Fatalf("AddEdition 1: %v", err)
	}
	ed2, err := n.Store().AddEdition(ctx, identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Uncensored"})
	if err != nil {
		t.Fatalf("AddEdition 2: %v", err)
	}
	f1, _, err := n.Store().AddMediaFileWithSyncMeta(ctx, identity.MediaFile{
		MediaID: mid, EditionID: ed1.EditionID, LibraryID: libA.LibraryID,
		RootPath: rootA, RelPath: rel1, SizeBytes: 22, VideoCodec: "h264", Available: true,
	}, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "fh1:a", 1, n.Config().NodeID, 1, n.Config().NodeID, true)
	if err != nil {
		t.Fatalf("AddMediaFile 1: %v", err)
	}
	f2, _, err := n.Store().AddMediaFileWithSyncMeta(ctx, identity.MediaFile{
		MediaID: mid, EditionID: ed2.EditionID, LibraryID: libA.LibraryID,
		RootPath: rootA, RelPath: rel2, SizeBytes: 20, VideoCodec: "av01", Available: true,
	}, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "fh1:b", 1, n.Config().NodeID, 1, n.Config().NodeID, true)
	if err != nil {
		t.Fatalf("AddMediaFile 2: %v", err)
	}
	if _, err := n.Store().UpsertLocalCatalogEntry(ctx, mid, libA.LibraryID, identity.NamespaceStandard, "MOMO-201", storage.AvailabilityAvailable, 1); err != nil {
		t.Fatal(err)
	}

	// 1. Move only edition 2 to Lib B.
	res, err := n.MoveWorkFilesToLibrary(ctx, MoveWorkFilesInput{
		MediaID:         mid,
		TargetLibraryID: libB.LibraryID,
		EditionID:       ed2.EditionID,
	})
	if err != nil {
		t.Fatalf("Move edition 2: %v", err)
	}
	if res.MovedCount != 1 || res.SkippedConflictCount != 0 || res.SkippedSameLibraryCount != 0 {
		t.Fatalf("unexpected move result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(rootB, filepath.FromSlash(rel2))); err != nil {
		t.Fatalf("expected ed2 video in libB: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "2026", "MOMO-201", "MOMO-201-UC.srt")); err != nil {
		t.Fatalf("expected ed2 subtitle in libB: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootA, filepath.FromSlash(rel2))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected ed2 removed from libA, got %v", err)
	}
	// Shared poster.jpg must stay in libA because ed1 remains, and be copied to libB.
	if _, err := os.Stat(filepath.Join(rootA, "2026", "MOMO-201", "poster.jpg")); err != nil {
		t.Fatalf("expected shared poster preserved in libA: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "2026", "MOMO-201", "poster.jpg")); err != nil {
		t.Fatalf("expected shared poster copied to libB: %v", err)
	}
	// Cover asset should have been materialized into assets/ when targeting index-only libB.
	if _, err := os.Stat(filepath.Join(n.Store().AssetsDir(), "momo201-cover.jpg")); err != nil {
		t.Fatalf("expected cover cached in assets/: %v", err)
	}
	// Tombstone emitted for vacated sync_file_id in libA.
	if _, hasTomb, err := n.Store().GetSyncFileTombstone(ctx, libA.LibraryID, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"); err != nil || !hasTomb {
		t.Fatalf("expected sync tombstone in libA, hasTomb=%v err=%v", hasTomb, err)
	}
	// Single-EXISTS filter: libA + av1 must NOT match (libA only has h264; libB has av01).
	ids, _, err := n.Store().QueryWorksFiltered(ctx, storage.WorkFilter{
		LibraryIDs: []identity.LibraryID{libA.LibraryID},
		VideoCodec: "av1",
	})
	if err != nil || len(ids) != 0 {
		t.Fatalf("expected libA+av1=0, got %v err=%v", ids, err)
	}
	// libB + av1 MUST match av01.
	ids, _, err = n.Store().QueryWorksFiltered(ctx, storage.WorkFilter{
		LibraryIDs: []identity.LibraryID{libB.LibraryID},
		VideoCodec: "av1",
	})
	if err != nil || len(ids) != 1 || ids[0] != mid {
		t.Fatalf("expected libB+av1=[%s], got %v err=%v", mid, ids, err)
	}

	// 2. Conflict protection: pre-create a file at dst for ed1; must not overwrite.
	conflictPath := filepath.Join(rootB, filepath.FromSlash(rel1))
	writeBytes(conflictPath, "keep-me")
	res, err = n.MoveWorkFilesToLibrary(ctx, MoveWorkFilesInput{
		MediaID:         mid,
		TargetLibraryID: libB.LibraryID,
		FileIDs:         []identity.FileID{f1.FileID},
	})
	if err != nil {
		t.Fatalf("Move with conflict: %v", err)
	}
	if res.MovedCount != 0 || res.SkippedConflictCount != 1 {
		t.Fatalf("expected 1 conflict skip, got %+v", res)
	}
	got, _ := os.ReadFile(conflictPath)
	if string(got) != "keep-me" {
		t.Fatalf("conflict file overwritten: %q", string(got))
	}
	if _, err := os.Stat(filepath.Join(rootA, filepath.FromSlash(rel1))); err != nil {
		t.Fatalf("source file should remain after conflict: %v", err)
	}

	// 3. Remove conflict and move entire work; f2 is already in libB (skipped), f1 moves.
	_ = f2
	if err := os.Remove(conflictPath); err != nil {
		t.Fatal(err)
	}
	res, err = n.MoveWorkFilesToLibrary(ctx, MoveWorkFilesInput{
		MediaID:         mid,
		TargetLibraryID: libB.LibraryID,
	})
	if err != nil {
		t.Fatalf("Move entire work: %v", err)
	}
	if res.MovedCount != 1 || res.SkippedSameLibraryCount != 1 {
		t.Fatalf("expected moved=1 skippedSame=1, got %+v", res)
	}
	// Catalog for libA should now be empty; libB should contain MOMO-201.
	pageA, err := n.Store().QueryGlobalCatalog(ctx, storage.CatalogQuery{LibraryID: libA.LibraryID})
	if err != nil || pageA.Total != 0 {
		t.Fatalf("expected libA catalog empty, got total=%d err=%v", pageA.Total, err)
	}
	pageB, err := n.Store().QueryGlobalCatalog(ctx, storage.CatalogQuery{LibraryID: libB.LibraryID})
	if err != nil || pageB.Total != 1 {
		t.Fatalf("expected libB catalog=1, got total=%d err=%v", pageB.Total, err)
	}
}

func TestMultiTagAndMissingLibraryFilter(t *testing.T) {
	ctx := context.Background()
	n := openTestNode(t, "Filter-PC")
	rootA := filepath.Join(t.TempDir(), "a")
	rootB := filepath.Join(t.TempDir(), "b")
	_ = os.MkdirAll(rootA, 0o755)
	_ = os.MkdirAll(rootB, 0o755)
	libA, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "A", Mode: storage.ModeIndexOnly, Roots: []string{rootA}})
	if err != nil {
		t.Fatal(err)
	}
	libB, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "B", Mode: storage.ModeIndexOnly, Roots: []string{rootB}})
	if err != nil {
		t.Fatal(err)
	}

	addWork := func(code string, libID identity.LibraryID, root string, tags []string, avail bool) identity.MediaID {
		mid, err := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: code}); err != nil {
			t.Fatal(err)
		}
		if _, err := n.EditWorkMetadata(ctx, mid, EditWorkInput{
			StudioName: "StudioX", Performers: []string{"PerfOne"}, SeriesName: "SeriesOne",
			Tags: tags, ReplaceTags: true, ReplacePerfs: true,
		}); err != nil {
			t.Fatal(err)
		}
		ed, err := n.Store().AddEdition(ctx, identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: libID,
			RootPath: root, RelPath: code + ".mp4", Available: avail,
		}); err != nil {
			t.Fatal(err)
		}
		return mid
	}
	m1 := addWork("FLT-101", libA.LibraryID, rootA, []string{"Alpha", "Beta"}, true)
	m2 := addWork("FLT-102", libA.LibraryID, rootA, []string{"Alpha"}, false)
	_ = addWork("FLT-103", libB.LibraryID, rootB, []string{"Alpha", "Beta"}, false)

	tagItems, _, err := n.ListEntities(ctx, storage.EntityTag, "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	tagID := map[string]string{}
	for _, it := range tagItems {
		tagID[it.Name] = it.ID
	}
	ids, total, err := n.Store().QueryWorksFiltered(ctx, storage.WorkFilter{
		LibraryIDs: []identity.LibraryID{libA.LibraryID},
		TagIDs:     []string{tagID["Alpha"], tagID["Beta"]},
	})
	if err != nil || total != 1 || len(ids) != 1 || ids[0] != m1 {
		t.Fatalf("expected [FLT-101] for libA + Alpha&Beta, got ids=%v total=%d err=%v", ids, total, err)
	}

	missA, err := n.ListMissingWorksPageForLibrary(ctx, libA.LibraryID, 1, 24)
	if err != nil || missA.Total != 1 || missA.Items[0].MediaID != m2 {
		t.Fatalf("expected 1 missing work in libA (%s), got %+v err=%v", m2, missA, err)
	}
}

func TestPeerDisplayNamePropagation(t *testing.T) {
	ctx := context.Background()
	pc := openTestNode(t, "PC-Initial")
	phone := openTestNode(t, "Phone-Initial")

	if err := pc.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("pc.SetRemoteAccess: %v", err)
	}
	pcAddr := pc.PeerListenAddr()
	if pcAddr == "" {
		t.Fatal("expected non-empty pc listen address")
	}

	inv, err := pc.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatalf("CreatePairingInvite: %v", err)
	}
	if _, err := phone.PairWithPeer(ctx, pcAddr, inv.Code, pc.PeerIdentity().CertSHA256); err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}

	var pcNotified atomic.Int32
	unsub := pc.Subscribe(func() { pcNotified.Add(1) })
	defer unsub()

	waitPeerName := func(n *Node, peerID identity.NodeID, want string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			pr, err := n.Store().GetPairedPeer(ctx, peerID)
			if err == nil && pr.DisplayName == want {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		pr, _ := n.Store().GetPairedPeer(ctx, peerID)
		t.Fatalf("timed out waiting for peer %s name %q, got %q", peerID, want, pr.DisplayName)
	}

	pcID := pc.Config().NodeID
	phoneID := phone.Config().NodeID

	// 1. Phone (no listener) renames -> PC must update immediately and notify subscribers.
	if err := phone.SetDisplayName(ctx, "我的手机 2026"); err != nil {
		t.Fatalf("phone.SetDisplayName: %v", err)
	}
	waitPeerName(pc, phoneID, "我的手机 2026")
	if pcNotified.Load() == 0 {
		t.Fatal("expected PC subscriber notification when phone renamed")
	}

	// 2. PC renames -> Phone updates on SyncPeer.
	if err := pc.SetDisplayName(ctx, "工作室电脑"); err != nil {
		t.Fatalf("pc.SetDisplayName: %v", err)
	}
	if _, err := phone.SyncPeer(ctx, pcID); err != nil {
		t.Fatalf("phone.SyncPeer: %v", err)
	}
	waitPeerName(phone, pcID, "工作室电脑")

	// 3. Phone renames while PC is offline -> PC updates on next SyncPeer after reconnect.
	if err := pc.SetRemoteAccess(ctx, false, pcAddr); err != nil {
		t.Fatalf("pc offline: %v", err)
	}
	if err := phone.SetDisplayName(ctx, "Phone-After-Offline"); err != nil {
		t.Fatalf("phone rename offline: %v", err)
	}
	if err := pc.SetRemoteAccess(ctx, true, pcAddr); err != nil {
		t.Fatalf("pc online: %v", err)
	}
	if _, err := phone.SyncPeer(ctx, pcID); err != nil {
		t.Fatalf("phone.SyncPeer reconnect: %v", err)
	}
	waitPeerName(pc, phoneID, "Phone-After-Offline")
}
