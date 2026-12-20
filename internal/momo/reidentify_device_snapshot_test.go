package momo

import (
	"context"
	"errors"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
)

func TestReidentifyExistingFilesPreservesDataAndManualCodeEdit(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	root := t.TempDir()

	// Seed a file whose work is initially uncoded, already "reviewed", and has a
	// companion NFO without <num>, plus metadata, favorite, and watch progress.
	videoRel := "SKY-HD-123-Uncensored Leak.mp4"
	videoAbs := filepath.Join(root, videoRel)
	if err := os.WriteFile(videoAbs, []byte("synthetic-video-payload-123456"), 0o600); err != nil {
		t.Fatal(err)
	}
	nfoAbs := filepath.Join(root, "SKY-HD-123-Uncensored Leak.nfo")
	if err := os.WriteFile(nfoAbs, []byte(`<?xml version="1.0"?><movie><title>Keep Me</title></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(videoAbs)

	// Also seed a second file with a code lock (must NOT be auto-reidentified).
	lockedAbs := filepath.Join(root, "ABC-999.mp4")
	if err := os.WriteFile(lockedAbs, []byte("synthetic-locked-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	lfi, _ := os.Stat(lockedAbs)

	// Also seed a third file for startup DB-only re-identification (no Scan called).
	bootAbs := filepath.Join(root, "HEYZO_HD_4321.mp4")
	if err := os.WriteFile(bootAbs, []byte("synthetic-boot-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	bfi, _ := os.Stat(bootAbs)

	cfg, err := config.LoadOrCreate(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.Open(ctx, dataDir, cfg.NodeID, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{root}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// File 1: reviewed + NFO + metadata + favorite + progress.
	// Use review_state='pending' only so startup ReidentifyUncodedWorks leaves it
	// for the scanner test below; wait — instead test startup on bootAbs and test
	// scanner on a reviewed work inserted after Open.
	bootOldID := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: bootOldID, Namespace: identity.NamespaceLocal, Title: "Boot Title", Source: storage.SourceUser,
	})
	bootEd, _ := st.AddEdition(ctx, identity.Edition{MediaID: bootOldID, Label: "Original", CutKind: identity.CutStandard})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: bootOldID, EditionID: bootEd.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "HEYZO_HD_4321.mp4", SizeBytes: bfi.Size(), MtimeNs: bfi.ModTime().UnixNano(), Available: true,
	})
	_, _ = st.SetFavorite(ctx, bootOldID, true, 5, "great")
	_, _ = st.RecordEditionProgress(ctx, bootOldID, bootEd.EditionID, 42000, 120000, false)

	if _, err := st.UpsertLocalCatalogEntry(ctx, bootOldID, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1); err != nil {
		t.Fatal(err)
	}
	lockedID := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: lockedID, Namespace: identity.NamespaceLocal, Title: "Locked Local", Source: storage.SourceUser,
	})
	_ = st.SetFieldLock(ctx, lockedID, "code", true)
	lockedEd, _ := st.AddEdition(ctx, identity.Edition{MediaID: lockedID, Label: "Original", CutKind: identity.CutStandard})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: lockedID, EditionID: lockedEd.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "ABC-999.mp4", SizeBytes: lfi.Size(), MtimeNs: lfi.ModTime().UnixNano(), Available: true,
	})
	_ = st.Close()

	// Opening the node must automatically re-identify bootOldID without scanning,
	// preserving title, favorite, progress, and EditionID, while skipping lockedID.
	node, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer node.Close()

	wantBootID, _ := identity.MediaIDForCode(avidentity.NamespaceUncensored, "HEYZO-4321")
	bootDet, err := node.GetWorkDetail(ctx, wantBootID)
	if err != nil {
		t.Fatalf("startup re-identify failed for HEYZO-4321: %v", err)
	}
	if bootDet.Work.Code != "HEYZO-4321" || bootDet.Work.Title != "Boot Title" || !bootDet.Favorite.Favored || bootDet.Favorite.Rating != 5 {
		t.Fatalf("startup re-identify lost metadata/favorite: %+v", bootDet)
	}
	if len(bootDet.Editions) != 1 || bootDet.Editions[0].Edition.EditionID != bootEd.EditionID || bootDet.Editions[0].Progress.PositionMs != 42000 {
		t.Fatalf("startup re-identify lost edition/progress: %+v", bootDet.Editions)
	}
	if _, err := node.Store().GetWork(ctx, bootOldID); err == nil {
		t.Fatalf("expected old uncoded MediaID %s deleted after reassignment", bootOldID)
	}
	if lw, err := node.Store().GetWork(ctx, lockedID); err != nil || lw.Code != "" {
		t.Fatalf("code-locked work must stay uncoded, got %+v err=%v", lw, err)
	}

	// Now insert reviewed + NFO work (SKY-HD-123) and verify ScanLibrary re-identifies
	// it on the fast path, preserves favorite/studio/cover/edition, and updates label.
	skyOldID := identity.NewLocalMediaID()
	_, _ = node.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: skyOldID, Namespace: identity.NamespaceLocal, Title: "Keep Me",
		StudioName: "Sky Studio", CoverAsset: "cover-sky.jpg", ReviewState: "reviewed", Source: storage.SourceUser,
	})
	skyEd, _ := node.Store().AddEdition(ctx, identity.Edition{MediaID: skyOldID, Label: "Original", CutKind: identity.CutStandard})
	skyMF, _ := node.Store().AddMediaFile(ctx, identity.MediaFile{
		MediaID: skyOldID, EditionID: skyEd.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: videoRel, SizeBytes: fi.Size(), MtimeNs: fi.ModTime().UnixNano(), Available: true,
	})
	_, _ = node.Store().UpsertLocalCatalogEntry(ctx, skyOldID, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1)
	_, _ = node.Store().SetFavorite(ctx, skyOldID, true, 4, "")

	if _, err := node.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	wantSkyID, _ := identity.MediaIDForCode(avidentity.NamespaceUncensored, "SKYHD-123")
	skyDet, err := node.GetWorkDetail(ctx, wantSkyID)
	if err != nil {
		t.Fatalf("scanner re-identify failed for reviewed+NFO SKY-HD-123: %v", err)
	}
	if skyDet.Work.Code != "SKYHD-123" || skyDet.Work.CoverAsset != "cover-sky.jpg" || skyDet.Relations.StudioName != "Sky Studio" || !skyDet.Favorite.Favored {
		t.Fatalf("scanner re-identify lost data: %+v", skyDet)
	}
	if len(skyDet.Files) != 1 || skyDet.Files[0].FileID != skyMF.FileID {
		t.Fatalf("expected FileID preserved across re-identify, got %+v", skyDet.Files)
	}
	if len(skyDet.Editions) != 1 || skyDet.Editions[0].Edition.Label != "Uncensored Leak" {
		t.Fatalf("expected edition label upgraded to Uncensored Leak, got %+v", skyDet.Editions)
	}
	// Locked work still untouched after scan.
	if lw, err := node.Store().GetWork(ctx, lockedID); err != nil || lw.Code != "" {
		t.Fatalf("code-locked work changed after scan: %+v err=%v", lw, err)
	}

	// Rename an existing uncoded file on disk -> relink + immediate re-identify on single scan.
	clipAbs := filepath.Join(root, "plainclip.mp4")
	if err := os.WriteFile(clipAbs, []byte("unique-relink-content-9876543210"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := node.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	renamedAbs := filepath.Join(root, "ZETA-777.mp4")
	if err := os.Rename(clipAbs, renamedAbs); err != nil {
		t.Fatal(err)
	}
	if _, err := node.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	wantZetaID, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ZETA-777")
	if zd, err := node.GetWorkDetail(ctx, wantZetaID); err != nil || zd.Work.Code != "ZETA-777" {
		t.Fatalf("renamed relinked file not re-identified on same scan: %+v err=%v", zd, err)
	}

	// Manual code edit via EditWorkMetadata (including custom rare code + LockEdited).
	edited, err := node.EditWorkMetadata(ctx, wantZetaID, EditWorkInput{
		Code:       "mky-ns-001",
		Title:      "Custom Coded",
		LockEdited: true,
	})
	if err != nil {
		t.Fatalf("EditWorkMetadata code reassignment: %v", err)
	}
	if edited.Work.Code != "MKY-NS-001" && edited.Work.Code != "NS-001" {
		t.Fatalf("unexpected edited code %q", edited.Work.Code)
	}
	// Custom unparseable code (no standard pattern) must still succeed as uppercase.
	customEdited, err := node.EditWorkMetadata(ctx, edited.Work.MediaID, EditWorkInput{
		Code:       "rare_label_x1",
		Title:      "Rare Label",
		LockEdited: true,
	})
	if err != nil || customEdited.Work.Code != "RARE_LABEL_X1" {
		t.Fatalf("custom code edit failed: %+v err=%v", customEdited, err)
	}
	if _, err := node.EditWorkMetadata(ctx, customEdited.Work.MediaID, EditWorkInput{Code: "bad\ncode"}); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expected ErrInvalidCode for control char, got %v", err)
	}
	cleared, err := node.EditWorkMetadata(ctx, customEdited.Work.MediaID, EditWorkInput{ClearCode: true, LockEdited: true})
	if err != nil || cleared.Work.Code != "" || cleared.Work.Namespace != identity.NamespaceLocal {
		t.Fatalf("ClearCode failed: %+v err=%v", cleared, err)
	}
}

func TestSetDisplayNameAndSnapshotCleanup(t *testing.T) {
	ctx := context.Background()
	dirA := t.TempDir()
	nodeA, err := Open(ctx, dirA, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer nodeA.Close()

	if err := nodeA.SetDisplayName(ctx, "   "); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatalf("expected ErrInvalidDisplayName for empty name, got %v", err)
	}
	if err := nodeA.SetDisplayName(ctx, "bad\tname"); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatalf("expected ErrInvalidDisplayName for control char, got %v", err)
	}
	if err := nodeA.SetDisplayName(ctx, strings.Repeat("a", 65)); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatalf("expected ErrInvalidDisplayName for >64 runes, got %v", err)
	}
	if err := nodeA.SetDisplayName(ctx, "Studio Workstation"); err != nil {
		t.Fatalf("SetDisplayName: %v", err)
	}
	if st, err := nodeA.Status(ctx); err != nil || st.DisplayName != "Studio Workstation" {
		t.Fatalf("Status.DisplayName = %q err=%v", st.DisplayName, err)
	}
	cfg, err := config.LoadOrCreate(dirA)
	if err != nil || cfg.DisplayName != "Studio Workstation" {
		t.Fatalf("persisted DisplayName = %q err=%v", cfg.DisplayName, err)
	}

	// Authenticated mTLS ProbePeer updates paired_peers.display_name.
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("SetRemoteAccess: %v", err)
	}
	dirB := t.TempDir()
	nodeB, err := Open(ctx, dirB, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer nodeB.Close()
	_ = nodeA.Store().UpsertPairedPeer(ctx, storage.PairedPeer{
		NodeID: nodeB.PeerIdentity().NodeID, DisplayName: "NodeB", CertSHA256: nodeB.PeerIdentity().CertSHA256,
		Platform: "linux/amd64", DeviceKind: storage.DeviceKindDesktop,
	})
	_ = nodeB.Store().UpsertPairedPeer(ctx, storage.PairedPeer{
		NodeID: nodeA.PeerIdentity().NodeID, DisplayName: "OldName", Address: nodeA.PeerListenAddr(),
		CertSHA256: nodeA.PeerIdentity().CertSHA256, Platform: "linux/amd64", DeviceKind: storage.DeviceKindDesktop,
	})
	if info, err := peer.PingPeerInfo(ctx, nodeB.PeerIdentity(), storage.PairedPeer{
		NodeID: nodeA.PeerIdentity().NodeID, Address: nodeA.PeerListenAddr(), CertSHA256: nodeA.PeerIdentity().CertSHA256,
	}); err != nil || info.DisplayName != "Studio Workstation" {
		t.Fatalf("PingPeerInfo = %+v err=%v", info, err)
	}
	if _, err := nodeB.ProbePeer(ctx, nodeA.PeerIdentity().NodeID); err != nil {
		t.Fatalf("ProbePeer: %v", err)
	}
	if pr, err := nodeB.Store().GetPairedPeer(ctx, nodeA.PeerIdentity().NodeID); err != nil || pr.DisplayName != "Studio Workstation" {
		t.Fatalf("paired peer display name not refreshed: %+v err=%v", pr, err)
	}

	// Snapshot delete & prune with strict containment.
	for i, ver := range []string{"0.1.1", "0.1.2", "0.1.3"} {
		dir, err := updater.PrepareSafeUpgrade(ctx, nodeA.Store(), dirA, ver)
		if err != nil {
			t.Fatalf("PrepareSafeUpgrade(%s): %v", ver, err)
		}
		ts := time.Now().Add(time.Duration(i-3) * time.Hour)
		for _, fn := range []string{"catalog.db", "media.db", "userdata.db"} {
			_ = os.Chtimes(filepath.Join(dir, fn), ts, ts)
		}
	}
	for _, bad := range []string{"", "db", "assets", "../escape", "upgrade-backup-../x", "upgrade-backup-"} {
		if err := nodeA.DeleteLocalDBSnapshot(bad); err == nil {
			t.Fatalf("expected error deleting invalid snapshot name %q", bad)
		}
	}
	if err := nodeA.DeleteLocalDBSnapshot("upgrade-backup-0.1.1"); err != nil {
		t.Fatalf("DeleteLocalDBSnapshot: %v", err)
	}
	deleted, freed, err := nodeA.PruneLocalDBSnapshots(1)
	if err != nil || deleted != 1 || freed <= 0 {
		t.Fatalf("PruneLocalDBSnapshots(1) = (%d, %d, %v), want (1, >0, nil)", deleted, freed, err)
	}
	rem, err := nodeA.ListLocalDBSnapshots()
	if err != nil || len(rem) != 1 || rem[0].Name != "upgrade-backup-0.1.3" {
		t.Fatalf("remaining snapshots = %+v err=%v", rem, err)
	}
}
