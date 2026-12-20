package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestPlaybackAuthEditionFilterRTTAndDistinctTranscodeProfiles(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 19, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	clientNode, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientNode.Close() })

	srcNode, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srcNode.Close() })

	rootBrowseOnly := t.TempDir()
	rootPlayable := t.TempDir()
	libBrowse, _ := srcNode.CreateLibrary(ctx, CreateLibraryInput{Name: "BrowseOnly", Roots: []string{rootBrowseOnly}})
	libPlay, _ := srcNode.CreateLibrary(ctx, CreateLibraryInput{Name: "Playable", Roots: []string{rootPlayable}})

	_ = os.WriteFile(filepath.Join(rootBrowseOnly, "PB-001.mp4"), []byte("browse-only-bytes"), 0o600)
	_ = os.WriteFile(filepath.Join(rootPlayable, "PB-002-std.mp4"), []byte("std-cut-bytes"), 0o600)
	_ = os.WriteFile(filepath.Join(rootPlayable, "PB-002-dc.mp4"), []byte("dc-cut-bytes"), 0o600)

	wBrowse, _, _, err := srcNode.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBrowse.LibraryID, RawCode: "PB-001.mp4", Title: "Browse Only Title",
		RootPath: rootBrowseOnly, RelPath: "PB-001.mp4", VideoCodec: "h264", Container: "mp4", DurationMs: 3600_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	wMulti, edStd, _, err := srcNode.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libPlay.LibraryID, RawCode: "PB-002.mp4", Title: "Two Cuts",
		EditionLabel: "Standard", CutKind: identity.CutStandard, DurationMs: 7200_000,
		RootPath: rootPlayable, RelPath: "PB-002-std.mp4", VideoCodec: "h264", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	edDC, err := srcNode.Store().AddEdition(ctx, identity.Edition{
		MediaID: wMulti.MediaID, Label: "DC", CutKind: identity.CutDirectorsCut, DurationMs: 8040_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srcNode.Store().AddMediaFile(ctx, identity.MediaFile{
		MediaID: wMulti.MediaID, EditionID: edDC.EditionID, LibraryID: libPlay.LibraryID,
		RootPath: rootPlayable, RelPath: "PB-002-dc.mp4", VideoCodec: "hevc", Container: "mp4", DurationMs: 8040_000, Available: true,
	}); err != nil {
		t.Fatal(err)
	}

	if err := srcNode.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, _ := srcNode.CreatePairingInvite(ctx)
	if _, err := clientNode.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	// Grant CanBrowse=true, CanPlay=false on BrowseOnly; CanBrowse=true, CanPlay=true on Playable.
	_ = srcNode.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: clientNode.Config().NodeID, LibraryID: libBrowse.LibraryID, CanBrowse: true, CanPlay: false,
	})
	_ = srcNode.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: clientNode.Config().NodeID, LibraryID: libPlay.LibraryID, CanBrowse: true, CanPlay: true,
	})
	if _, err := clientNode.SyncPeer(ctx, srcNode.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	// 1. Browse-only work must NOT produce any playable candidate!
	browseCands, err := clientNode.ResolvePlaybackSources(ctx, wBrowse.MediaID, "", resolver.PolicyBestOverall)
	if err != nil {
		t.Fatal(err)
	}
	if len(browseCands) != 0 {
		t.Fatalf("browse-only work returned playable candidates: %+v", browseCands)
	}

	// 2. Specifying edStd must NOT return edDC!
	stdCands, err := clientNode.ResolvePlaybackSources(ctx, wMulti.MediaID, edStd.EditionID, resolver.PolicyBestOverall)
	if err != nil {
		t.Fatal(err)
	}
	if len(stdCands) != 1 || stdCands[0].EditionID != edStd.EditionID {
		t.Fatalf("edition filter leaked wrong cut: got %+v, want only %s", stdCands, edStd.EditionID)
	}

	// 3. Stored real RTT must be honored (not hardcoded 10).
	_ = clientNode.Store().SetPeerRTT(ctx, srcNode.Config().NodeID, 87)
	rttCands, _ := clientNode.ResolvePlaybackSources(ctx, wMulti.MediaID, edStd.EditionID, resolver.PolicyBestOverall)
	if len(rttCands) != 1 || rttCands[0].RTTMs != 87 {
		t.Fatalf("expected persisted RTT 87ms, got %+v", rttCands)
	}

	// 4. Remote live transcode request must NOT return HTTP 400 "requires local input path";
	// it proxies to source node with mode & height query params (returns 503 when ffmpeg absent on source).
	tcCand := stdCands[0]
	tcCand.Mode = resolver.ModeLiveTranscode
	tcCand.MaxHeight = 480
	sess, err := clientNode.OpenPlaybackSession(ctx, tcCand, "127.0.0.1:9999")
	if err != nil {
		t.Fatalf("OpenPlaybackSession remote transcode: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stream/"+sess.TicketID, nil)
	req.SetPathValue("ticketID", sess.TicketID)
	clientNode.StreamManager().ServeHTTP(rec, req)
	if rec.Code == http.StatusBadRequest {
		t.Fatalf("remote live transcode returned legacy 400 error: %s", rec.Body.String())
	}

	// 5. 480p and 720p must generate distinct FFmpeg scale & bitrate profiles.
	args480 := strings.Join(peer.BuildFFmpegLiveArgs("in.mkv", resolver.ModeLiveTranscode, 480, 0), " ")
	args720 := strings.Join(peer.BuildFFmpegLiveArgs("in.mkv", resolver.ModeLiveTranscode, 720, 0), " ")
	if args480 == args720 {
		t.Fatalf("480p and 720p produced identical FFmpeg args: %s", args480)
	}
	if !strings.Contains(args480, "480") || !strings.Contains(args720, "720") {
		t.Fatalf("expected distinct heights in args: 480=%s 720=%s", args480, args720)
	}
	if !strings.Contains(args480, "1200k") || !strings.Contains(args720, "2800k") {
		t.Fatalf("expected distinct bitrates in args: 480=%s 720=%s", args480, args720)
	}
}
