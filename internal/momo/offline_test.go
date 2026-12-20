package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestSaveWorkOfflineAndCacheCleanup(t *testing.T) {
	ctx := context.Background()
	pcNode, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pcNode.Close()
	mobNode, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mobNode.Close()

	root := t.TempDir()
	lib, _ := pcNode.CreateLibrary(ctx, CreateLibraryInput{Name: "PC", Roots: []string{root}})
	payload := []byte("OFFLINE-VERIFIED-MP4-BYTES-0123456789")
	_ = os.WriteFile(filepath.Join(root, "OFF-001.mp4"), payload, 0o600)
	wk, _, _, err := pcNode.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "OFF-001", Title: "Offline Movie",
		RootPath: root, RelPath: "OFF-001.mp4", VideoCodec: "av1", Container: "mp4", SizeBytes: int64(len(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pcNode.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, _ := pcNode.CreatePairingInvite(ctx)
	if _, err := mobNode.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	_ = pcNode.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mobNode.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true,
	})
	_, _ = mobNode.SyncAllPeers(ctx)

	dst, err := mobNode.SaveWorkOffline(ctx, wk.MediaID)
	if err != nil {
		t.Fatalf("SaveWorkOffline: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("offline file mismatch: got %q err=%v", string(got), err)
	}
	usage := mobNode.MobileCacheUsage()
	if usage.OfflineFiles != 1 || usage.OfflineBytes != int64(len(payload)) {
		t.Fatalf("unexpected cache usage: %+v", usage)
	}
	if err := mobNode.ClearMobileCache(ctx, true); err != nil {
		t.Fatal(err)
	}
	if after := mobNode.MobileCacheUsage(); after.TotalBytes != 0 {
		t.Fatalf("expected 0 cache bytes after ClearMobileCache, got %+v", after)
	}
}
