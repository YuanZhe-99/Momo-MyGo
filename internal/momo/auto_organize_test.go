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

func waitForPath(t *testing.T, p string, wantExist bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, err := os.Stat(p)
		if (err == nil) == wantExist {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	_, err := os.Stat(p)
	t.Fatalf("timed out waiting for path %s exist=%v (last err=%v)", p, wantExist, err)
}

func TestAutoOrganizeTriggersOnChangesAndRespectsConfirmToggle(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	root := t.TempDir()
	seed := filepath.Join(root, "AUTO-101.mp4")
	if err := os.WriteFile(seed, []byte("seed-video"), 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := n.CreateLibrary(ctx, CreateLibraryInput{
		Name:         "Auto",
		Roots:        []string{root},
		Mode:         storage.ModeOrganize,
		PathTemplate: "{Year}/{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	w1, _, _, err := n.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "AUTO-101", Title: "Seed",
		RootPath: root, RelPath: "AUTO-101.mp4", SizeBytes: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	// First explicit Apply confirms Organize mode and places AUTO-101 under Unknown Year.
	if batch, err := n.ApplyLibraryOrganize(ctx, lib.LibraryID, ""); err != nil || batch.MovedCount != 1 {
		t.Fatalf("initial ApplyLibraryOrganize = %+v err=%v", batch, err)
	}
	unknownDst := filepath.Join(root, "Unknown Year", "AUTO-101", "AUTO-101.mp4")
	if _, err := os.Stat(unknownDst); err != nil {
		t.Fatalf("expected %s: %v", unknownDst, err)
	}

	// 1. Editing metadata to add a release year triggers auto-organize out of Unknown Year
	// (even when the library has an active sync peer and the file already has PathRev > 0).
	peerID := identity.NewNodeID()
	if err := n.Store().UpsertPairedPeer(ctx, storage.PairedPeer{
		NodeID:      peerID,
		DisplayName: "PeerB",
		CertSHA256:  "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		DeviceKind:  storage.DeviceKindDesktop,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Store().SetPeerLibrarySyncMode(ctx, peerID, lib.LibraryID, storage.SyncModeSync, "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := n.EditWorkMetadata(ctx, w1.MediaID, EditWorkInput{ReleaseDate: "2025-06-15"}); err != nil {
		t.Fatalf("EditWorkMetadata: %v", err)
	}
	waitForPath(t, filepath.Join(root, "2025", "AUTO-101", "AUTO-101.mp4"), true)

	// 2. Setting MissingCodeFolder on a confirmed library auto-moves existing uncoded files,
	// and copying + scanning a new uncoded file also auto-moves it.
	if err := os.WriteFile(filepath.Join(root, "raw-one.mp4"), []byte("raw-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := n.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "", Title: "Raw One",
		RootPath: root, RelPath: "raw-one.mp4", SizeBytes: 5,
	}); err != nil {
		t.Fatal(err)
	}
	cur, err := n.Store().GetLibrary(ctx, lib.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	cur.MissingCodeFolder = "0000/Unknown"
	if _, err := n.UpdateLibrarySettings(ctx, cur); err != nil {
		t.Fatalf("UpdateLibrarySettings: %v", err)
	}
	waitForPath(t, filepath.Join(root, "0000", "Unknown", "raw-one.mp4"), true)

	if err := os.WriteFile(filepath.Join(root, "raw-two.mp4"), []byte("raw-2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	waitForPath(t, filepath.Join(root, "0000", "Unknown", "raw-two.mp4"), true)

	// 3. Enabling OrganizeConfirmChanges stops automatic moves; toggling it off catches up.
	cur, _ = n.Store().GetLibrary(ctx, lib.LibraryID)
	cur.OrganizeConfirmChanges = true
	if _, err := n.UpdateLibrarySettings(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "raw-three.mp4"), []byte("raw-3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(root, "raw-three.mp4")); err != nil {
		t.Fatalf("expected raw-three.mp4 untouched while OrganizeConfirmChanges=true: %v", err)
	}

	cur, _ = n.Store().GetLibrary(ctx, lib.LibraryID)
	cur.OrganizeConfirmChanges = false
	if _, err := n.UpdateLibrarySettings(ctx, cur); err != nil {
		t.Fatal(err)
	}
	waitForPath(t, filepath.Join(root, "0000", "Unknown", "raw-three.mp4"), true)
}
