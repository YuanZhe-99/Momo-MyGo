package momo

import (
	"bytes"
	"context"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestMobileRemoteCoverCacheUserdataPushAndAuthorizedTriggers(t *testing.T) {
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

	// Seed a PC library, synthetic media file, and real PNG cover asset.
	root := t.TempDir()
	lib, err := pcNode.CreateLibrary(ctx, CreateLibraryInput{Name: "PC-Main", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "MOB-101.mp4"), []byte("synthetic-mp4-stream"), 0o600); err != nil {
		t.Fatal(err)
	}
	wk, ed, _, err := pcNode.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "MOB-101", Title: "Harbor Sunset",
		RootPath: root, RelPath: "MOB-101.mp4", VideoCodec: "av1", Container: "mp4", SizeBytes: 20, DurationMs: 600_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Write a tiny valid PNG cover into pcNode's assets directory and attach it to wk.
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 226, G: 70, B: 109, A: 255})
	_ = png.Encode(&pngBuf, img)
	assetDir := filepath.Join(pcNode.DataDir(), "assets")
	_ = os.MkdirAll(assetDir, 0o700)
	coverName := string(wk.MediaID) + ".png"
	if err := os.WriteFile(filepath.Join(assetDir, coverName), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _ = pcNode.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wk.MediaID, Namespace: wk.Namespace, Code: wk.Code, Title: wk.Title,
		CoverAsset: coverName, Source: storage.SourceUser,
	})

	// Enable remote access on PC and pair mobile -> PC over mTLS 1.3.
	if err := pcNode.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := pcNode.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mobNode.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}

	// Grant Browse + Play initially (NOT Edit / Backup / AV1).
	if err := pcNode.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mobNode.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mobNode.SyncAllPeers(ctx); err != nil {
		t.Fatal(err)
	}

	// 1. Mobile fetches and caches cover on demand over mTLS 1.3.
	cachedCover, err := mobNode.CoverOrRemoteCachePath(ctx, wk.MediaID, "")
	if err != nil {
		t.Fatalf("CoverOrRemoteCachePath: %v", err)
	}
	if st, err := os.Stat(cachedCover); err != nil || st.Size() == 0 {
		t.Fatalf("expected non-empty cached cover file, err=%v", err)
	}

	// 2. Mobile favorites work + records edition progress; denied until CanSyncUserdata is granted on both sides.
	if _, err := mobNode.Store().SetFavorite(ctx, wk.MediaID, true, 5, "Loved on phone"); err != nil {
		t.Fatal(err)
	}
	if _, err := mobNode.Store().RecordEditionProgress(ctx, wk.MediaID, ed.EditionID, 123_000, 600_000, false); err != nil {
		t.Fatal(err)
	}
	if pushed0, _ := mobNode.PushUserdataAllPeers(ctx); pushed0 != 0 {
		t.Fatalf("expected 0 pushed ops before CanSyncUserdata grant, got %d", pushed0)
	}
	if err := pcNode.SetPeerUserdataPermission(ctx, mobNode.Config().NodeID, true); err != nil {
		t.Fatal(err)
	}
	if err := mobNode.SetPeerUserdataPermission(ctx, pcNode.Config().NodeID, true); err != nil {
		t.Fatal(err)
	}
	pushed, err := mobNode.PushUserdataAllPeers(ctx)
	if err != nil || pushed == 0 {
		t.Fatalf("PushUserdataAllPeers: pushed=%d err=%v", pushed, err)
	}
	pcFav, err := pcNode.Store().GetFavorite(ctx, wk.MediaID)
	if err != nil || !pcFav.Favored || pcFav.Rating != 5 {
		t.Fatalf("expected PC to receive mobile favorite+rating=5, got %+v err=%v", pcFav, err)
	}

	// 3. Remote management trigger is denied (403) without CanEdit, then accepted (200) once granted.
	_, err = mobNode.TriggerRemoteManage(ctx, pcNode.Config().NodeID, peer.ManageTriggerRequest{
		Action: "organize", LibraryID: lib.LibraryID,
	})
	if !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden without CanEdit, got %v", err)
	}
	if err := pcNode.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mobNode.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true, CanEdit: true,
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := mobNode.TriggerRemoteManage(ctx, pcNode.Config().NodeID, peer.ManageTriggerRequest{
		Action: "organize", LibraryID: lib.LibraryID,
	})
	if err != nil || !resp.Accepted {
		t.Fatalf("expected accepted organize trigger after CanEdit grant, got %+v err=%v", resp, err)
	}
}
