package momo

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/MyGo-MediaCore/backup"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/platform"
	"github.com/YuanZhe-99/MyGo-MediaCore/probe"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-Network/landisc"
	"github.com/YuanZhe-99/MyGo-Network/netaddr"
)

func genSyntheticMedia(t *testing.T, dst, vcodec, size string, durationSec int) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available on PATH; skipping real media streaming/transcode portion")
	}
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%s:rate=24:duration=%d", size, durationSec),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=440:sample_rate=48000:duration=%d", durationSec),
		"-c:v", vcodec, "-pix_fmt", "yuv420p",
	}
	if vcodec == "libx264" || vcodec == "libx265" {
		args = append(args, "-preset", "ultrafast")
	}
	args = append(args, "-c:a", "aac", "-b:a", "96k")
	if strings.HasSuffix(strings.ToLower(dst), ".mp4") {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, dst)
	out, err := exec.Command(ffmpeg, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg generate %s (%s): %v\n%s", dst, vcodec, err, string(out))
	}
}

func probeVideoHeight(t *testing.T, mediaPath string) (string, int) {
	t.Helper()
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Fatalf("ffprobe not found: %v", err)
	}
	out, err := exec.Command(ffprobe,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=codec_name,height",
		"-of", "csv=p=0",
		mediaPath,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe %s: %v\n%s", mediaPath, err, string(out))
	}
	line := strings.TrimSpace(string(out))
	parts := strings.Split(line, ",")
	if len(parts) < 2 {
		t.Fatalf("unexpected ffprobe output %q", line)
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		t.Fatalf("parse ffprobe height %q: %v", parts[1], err)
	}
	return strings.TrimSpace(parts[0]), h
}

func extractTarGzToDir(t *testing.T, archivePath, dstDir string) map[string]string {
	t.Helper()
	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("open archive %s: %v", archivePath, err)
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	out := map[string]string{}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		clean := filepath.Clean(hdr.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			t.Fatalf("unsafe tar entry %q", hdr.Name)
		}
		target := filepath.Join(dstDir, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		w, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(w, tr); err != nil {
			_ = w.Close()
			t.Fatal(err)
		}
		_ = w.Close()
		out[filepath.ToSlash(clean)] = target
	}
	return out
}

func freeLoopbackUDPPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := c.LocalAddr().(*net.UDPAddr).Port
	_ = c.Close()
	return port
}

func freeLoopbackTCPAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func assertLoopbackMDNSDiscovery(t *testing.T, ctx context.Context, nodeA, nodeB *Node) {
	t.Helper()
	mcastAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeLoopbackUDPPort(t)))
	loopSnaps := func() ([]netaddr.InterfaceSnapshot, error) {
		return []netaddr.InterfaceSnapshot{{
			Name:  "lo",
			Flags: net.FlagUp | net.FlagLoopback | net.FlagMulticast,
			Addrs: []net.IPNet{{IP: net.IPv4(127, 0, 0, 1).To4(), Mask: net.CIDRMask(8, 32)}},
		}}, nil
	}
	discIDA := nodeA.PeerIdentity()
	discIDA.MyGoNodeID = "1111aaaa2222bbbb"
	discIDB := nodeB.PeerIdentity()
	discIDB.MyGoNodeID = "3333cccc4444dddd"

	discA := peer.NewDiscoveryWithConfig(discIDA, "Node-A", "momo", "com.yuanzhe.momomygo", nodeA.PeerListenAddr, &landisc.Config{
		MulticastAddr:      mcastAddr,
		AllowLoopback:      true,
		InterfaceSnapshots: loopSnaps,
		QueryWindow:        150 * time.Millisecond,
	})
	defer discA.Close()
	if err := discA.Start(ctx); err != nil {
		t.Fatalf("discA.Start: %v", err)
	}
	discB := peer.NewDiscoveryWithConfig(discIDB, "Node-B", "momo", "com.yuanzhe.momomygo", func() string { return "" }, &landisc.Config{
		MulticastAddr:      mcastAddr,
		AllowLoopback:      true,
		InterfaceSnapshots: loopSnaps,
		QueryWindow:        200 * time.Millisecond,
	})
	defer discB.Close()
	discovered, err := discB.Query(ctx)
	if err != nil {
		t.Fatalf("discB.Query: %v", err)
	}
	if len(discovered) != 1 || discovered[0].NodeID != nodeA.Config().NodeID ||
		discovered[0].MyGoNodeID != discIDA.MyGoNodeID ||
		discovered[0].PeerAddr != nodeA.PeerListenAddr() ||
		discovered[0].CertSHA256 != nodeA.PeerIdentity().CertSHA256 {
		t.Fatalf("LAN mDNS discovery expected only nodeA (%s @ %s), got %+v", nodeA.Config().NodeID, nodeA.PeerListenAddr(), discovered)
	}
	cached := discB.List()
	if len(cached) != 1 || cached[0].NodeID != nodeA.Config().NodeID || cached[0].PeerAddr != nodeA.PeerListenAddr() {
		t.Fatalf("LAN mDNS discovery cache expected only nodeA, got %+v", cached)
	}
	// Self-exclusion: a querier sharing Node A's identity MUST ignore its own advertisement.
	discSelf := peer.NewDiscoveryWithConfig(discIDA, "Node-A", "momo", "com.yuanzhe.momomygo", func() string { return "" }, &landisc.Config{
		MulticastAddr:      mcastAddr,
		AllowLoopback:      true,
		InterfaceSnapshots: loopSnaps,
		QueryWindow:        120 * time.Millisecond,
	})
	defer discSelf.Close()
	selfDiscovered, err := discSelf.Query(ctx)
	if err != nil {
		t.Fatalf("discSelf.Query: %v", err)
	}
	if len(selfDiscovered) != 0 {
		t.Fatalf("LAN mDNS discovery must ignore self advertisement, got %+v", selfDiscovered)
	}
}

// TestLANDiscoveryMDNSLoopbackAndSelfExclusion verifies _mygo._tcp.local. mDNS
// discovery of a node's dynamic port and self-exclusion without requiring ffmpeg.
func TestLANDiscoveryMDNSLoopbackAndSelfExclusion(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	nodeA, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatalf("Open nodeA: %v", err)
	}
	t.Cleanup(func() { _ = nodeA.Close() })
	nodeB, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatalf("Open nodeB: %v", err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("nodeA SetRemoteAccess: %v", err)
	}
	assertLoopbackMDNSDiscovery(t, ctx, nodeA, nodeB)
}

// TestTwoNodeMTLSFullMatrix exercises the full Phase 4 two-node mTLS 1.3
// matrix between two independent Node instances with real Ed25519 TLS 1.3
// pinning, real SQLite stores, and real FFmpeg synthetic media:
// LAN discovery + spoof rejection, QR/code single-use pairing, Ed25519 identity
// persistence, cert-pinning MITM rejection, granular per-library/per-op auth,
// initial & >500-hidden-interleaved incremental catalog sync, permission
// expansion backfill, metadata revision propagation & stale cover invalidation,
// >500-op bidirectional userdata sync + per-edition progress isolation + LWW
// conflict resolution, global dedup + live RTT source selection, remote HTTP
// Range Direct Play + source-node 480p/720p live FFmpeg transcoding, selective
// backup + interrupted chunk resume + scoped metadata_only backup + restore
// drill + loop prevention, cross-platform path portability + FileID-only
// security, node restart/port-change reconnect, and revocation cleanup.
func TestTwoNodeMTLSFullMatrix(t *testing.T) {
	ctx := context.Background()
	// Watchers and task reconciliation read the same clock while this test
	// advances the timestamps of synchronized operations.
	clk := &syncTestClock{now: time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)}
	clock := clk.Now

	dirA := t.TempDir()
	dirB := t.TempDir()
	nodeA, err := Open(ctx, dirA, clock)
	if err != nil {
		t.Fatalf("Open nodeA: %v", err)
	}
	defer func() {
		if nodeA != nil {
			_ = nodeA.Close()
		}
	}()

	nodeB, err := Open(ctx, dirB, clock)
	if err != nil {
		t.Fatalf("Open nodeB: %v", err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	// 1. Remote access is OFF by default.
	if nodeA.Config().RemoteAccessEnabled || nodeA.PeerListenAddr() != "" {
		t.Fatalf("expected remote access disabled by default on nodeA")
	}

	// 2. Verify Ed25519 identity persistence across restart & 0600 key permissions.
	origNodeIDA := nodeA.Config().NodeID
	origCertFPA := nodeA.PeerIdentity().CertSHA256
	if st, err := os.Stat(filepath.Join(dirA, "peer_key.pem")); err != nil {
		t.Fatalf("stat peer_key.pem: %v", err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("peer_key.pem mode=%o, want 0600", st.Mode().Perm())
	}
	if err := nodeA.Close(); err != nil {
		t.Fatal(err)
	}
	nodeA, err = Open(ctx, dirA, clock)
	if err != nil {
		t.Fatalf("reopen nodeA: %v", err)
	}
	if nodeA.Config().NodeID != origNodeIDA || nodeA.PeerIdentity().CertSHA256 != origCertFPA {
		t.Fatalf("Ed25519 identity changed across restart: id %s!=%s fp %s!=%s",
			nodeA.Config().NodeID, origNodeIDA, nodeA.PeerIdentity().CertSHA256, origCertFPA)
	}

	// 3. Create isolated libraries + real FFmpeg synthetic media on Node A and Node B.
	rootAShared1 := t.TempDir()
	rootAShared2 := t.TempDir()
	rootAHidden := filepath.Join(nodeA.Store().Dir(), "cache", "offline")
	if err := os.MkdirAll(rootAHidden, 0o700); err != nil {
		t.Fatal(err)
	}
	rootBMain := t.TempDir()
	rootBBackup := t.TempDir()

	libAShared1, err := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "A-Shared1", Roots: []string{rootAShared1}})
	if err != nil {
		t.Fatal(err)
	}
	libAShared2, err := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "A-Shared2", Roots: []string{rootAShared2}})
	if err != nil {
		t.Fatal(err)
	}
	libAHidden, err := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "A-Hidden", Roots: []string{rootAHidden}})
	if err != nil {
		t.Fatal(err)
	}
	libBMain, err := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "B-Main", Roots: []string{rootBMain}})
	if err != nil {
		t.Fatal(err)
	}
	libBBackup, err := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "B-Backup", Roots: []string{rootBBackup}})
	if err != nil {
		t.Fatal(err)
	}

	// Real synthetic FFmpeg media (720p H.264 MP4 + 1080p HEVC MKV in nested Unicode folder).
	sharedMP4Rel := "Sub Folder/日本語 作品/MOMO-401.mp4"
	sharedMP4Abs := filepath.Join(rootAShared1, filepath.FromSlash(sharedMP4Rel))
	if err := os.MkdirAll(filepath.Dir(sharedMP4Abs), 0o700); err != nil {
		t.Fatal(err)
	}
	genSyntheticMedia(t, sharedMP4Abs, "libx264", "1280x720", 2)
	sharedMP4Hash, err := probe.HashFile(ctx, sharedMP4Abs)
	if err != nil {
		t.Fatal(err)
	}
	sharedMP4Info, _ := os.Stat(sharedMP4Abs)

	sharedMKVRel := "MOMO-401-DC-1080p.mkv"
	sharedMKVAbs := filepath.Join(rootAShared1, sharedMKVRel)
	genSyntheticMedia(t, sharedMKVAbs, "libx265", "1920x1080", 2)
	sharedMKVHashBefore, err := probe.HashFile(ctx, sharedMKVAbs)
	if err != nil {
		t.Fatal(err)
	}
	sharedMKVInfo, _ := os.Stat(sharedMKVAbs)

	// Distinct copy of MOMO-401 on Node B to verify global catalog deduplication.
	bSharedMP4Abs := filepath.Join(rootBMain, "MOMO-401.mp4")
	if bData, err := os.ReadFile(sharedMP4Abs); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(bSharedMP4Abs, bData, 0o600); err != nil {
		t.Fatal(err)
	}

	// Synthetic cover PNG in Node A's assets dir.
	coverName := "momo-401-cover.png"
	if err := os.WriteFile(filepath.Join(nodeA.Store().AssetsDir(), coverName),
		[]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 9, 8, 7, 6}, 0o600); err != nil {
		t.Fatal(err)
	}

	// Register works on Node A (MOMO-401 with 2 distinct editions, BACK-001 in Shared2, HID-999 in Hidden).
	wShared1, edStd, mfShared1, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAShared1.LibraryID, RawCode: "MOMO-401.mp4", Title: "Harbor Light Original",
		EditionLabel: "Standard Cut", CutKind: identity.CutStandard, DurationMs: 7200_000,
		RootPath: rootAShared1, RelPath: sharedMP4Rel, VideoCodec: "h264", AudioCodec: "aac",
		Container: "mp4", Width: 1280, Height: 720, SizeBytes: sharedMP4Info.Size(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = nodeA.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wShared1.MediaID, StudioName: "Kaze Studio", Tags: []string{"Summer", "4K"},
		CoverAsset: coverName, Source: storage.SourceUser,
	})
	edDC, err := nodeA.Store().AddEdition(ctx, identity.Edition{
		MediaID: wShared1.MediaID, Label: "Director's Cut", CutKind: identity.CutDirectorsCut, DurationMs: 8040_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.Store().AddMediaFile(ctx, identity.MediaFile{
		MediaID: wShared1.MediaID, EditionID: edDC.EditionID, LibraryID: libAShared1.LibraryID,
		RootPath: rootAShared1, RelPath: sharedMKVRel, VideoCodec: "hevc", AudioCodec: "aac",
		Container: "mkv", Width: 1920, Height: 1080, DurationMs: 8040_000,
		SizeBytes: sharedMKVInfo.Size(), ContentHash: sharedMKVHashBefore, Available: true,
	}); err != nil {
		t.Fatal(err)
	}

	wShared2, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAShared2.LibraryID, RawCode: "BACK-001.mp4", Title: "Historical Backfill Work",
		RootPath: rootAShared2, RelPath: "BACK-001.mp4", VideoCodec: "h264", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	wHidden, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAHidden.LibraryID, RawCode: "HID-999.mp4", Title: "Private Vault Title",
		RootPath: rootAHidden, RelPath: "HID-999.mp4", VideoCodec: "h264", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = nodeA.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wHidden.MediaID, StudioName: "PrivateVaultStudio", Tags: []string{"TopSecret"},
		Source: storage.SourceUser,
	})
	if _, err := nodeA.SetFavorite(ctx, wHidden.MediaID, true, 5, "TOP_SECRET_NOTE_DO_NOT_LEAK"); err != nil {
		t.Fatal(err)
	}

	// Register duplicate normalized code MOMO-401 on Node B to verify global deduplication.
	_, _, _, err = nodeB.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libBMain.LibraryID, RawCode: "MOMO-401.mp4", Title: "Harbor Light Original",
		EditionLabel: "Standard Cut", CutKind: identity.CutStandard, DurationMs: 7200_000,
		RootPath: rootBMain, RelPath: "MOMO-401.mp4", VideoCodec: "h264", AudioCodec: "aac",
		Container: "mp4", Width: 1280, Height: 720, SizeBytes: sharedMP4Info.Size(),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 4. Enable Remote Access on both nodes on loopback ephemeral ports.
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("nodeA SetRemoteAccess: %v", err)
	}
	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("nodeB SetRemoteAccess: %v", err)
	}

	// 5. QR URI & single-use pairing + wrong cert fingerprint rejection + TLS 1.3 verification + MITM rejection.
	inv, err := nodeA.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatalf("CreatePairingInvite: %v", err)
	}
	if !strings.HasPrefix(inv.URI, "momo://pair?") || len(inv.Code) != 6 {
		t.Fatalf("unexpected pairing invite: %+v", inv)
	}
	// Wrong pinned fingerprint MUST fail!
	if _, err := nodeB.PairWithPeer(ctx, nodeA.PeerListenAddr(), inv.Code, strings.Repeat("0", 64)); err == nil {
		t.Fatal("pairing succeeded despite wrong pinned certificate fingerprint")
	}
	// Valid QR URI pairs cleanly.
	pairedAOnB, err := nodeB.PairWithPeer(ctx, inv.URI, "", "")
	if err != nil {
		t.Fatalf("PairWithPeer via QR URI: %v", err)
	}
	// Replaying the same single-use 6-digit code MUST fail!
	if _, err := nodeB.PairWithPeer(ctx, inv.URI, "", ""); err == nil {
		t.Fatal("reused single-use pairing code was accepted")
	}
	// Record B's reachable peer address on A as well.
	_ = nodeA.Store().TouchPeerSeen(ctx, nodeB.Config().NodeID, nodeB.PeerListenAddr())

	// Verify actual negotiated TLS version == TLS 1.3 and unpinned/unpaired client cert is rejected.
	rawConn, err := tls.Dial("tcp", nodeA.PeerListenAddr(), &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatalf("raw TLS 1.3 dial: %v", err)
	}
	if rawConn.ConnectionState().Version != tls.VersionTLS13 {
		_ = rawConn.Close()
		t.Fatalf("negotiated TLS version %x, want TLS 1.3 (%x)", rawConn.ConnectionState().Version, tls.VersionTLS13)
	}
	_ = rawConn.Close()

	rogueID, err := peer.LoadOrCreateIdentity(t.TempDir(), identity.NewNodeID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.PingPeer(ctx, rogueID, pairedAOnB); err == nil {
		t.Fatal("unpaired rogue client certificate was allowed to ping nodeA")
	}
	mitmPeer := pairedAOnB
	mitmPeer.CertSHA256 = strings.Repeat("f", 64)
	if _, err := peer.PingPeer(ctx, nodeB.PeerIdentity(), mitmPeer); err == nil {
		t.Fatal("MITM mismatched certificate pin was accepted")
	}

	// 6. Isolated _mygo._tcp.local. mDNS LAN Discovery (dynamic port + self-exclusion).
	assertLoopbackMDNSDiscovery(t, ctx, nodeA, nodeB)

	// 7. Paired default authorization: regular libraries automatically grant
	// Stream (Browse + Play), Download, desktop AV1 assist, and personal-data
	// sync, while Edit/Backup/Sync stay opt-in and the internal offline cache
	// library (A-Hidden) remains completely excluded.
	permShared1, err := nodeA.Store().GetPeerLibraryPermission(ctx, nodeB.Config().NodeID, libAShared1.LibraryID)
	if err != nil || !permShared1.CanBrowse || !permShared1.CanPlay || !permShared1.CanDownload || !permShared1.CanAV1 ||
		permShared1.CanEdit || permShared1.CanBackup || permShared1.CanSync || permShared1.SyncMode != storage.SyncModeStream {
		t.Fatalf("unexpected default paired permission on A-Shared1: %+v err=%v", permShared1, err)
	}
	permHidden, err := nodeA.Store().GetPeerLibraryPermission(ctx, nodeB.Config().NodeID, libAHidden.LibraryID)
	if err != nil || permHidden.CanBrowse || permHidden.CanPlay || permHidden.CanDownload || permHidden.CanAV1 ||
		permHidden.CanEdit || permHidden.CanBackup || permHidden.CanSync || permHidden.SyncMode != storage.SyncModeOff {
		t.Fatalf("offline-cache library A-Hidden must remain unshared: %+v err=%v", permHidden, err)
	}
	if pairedBOnA, err := nodeA.Store().GetPairedPeer(ctx, nodeB.Config().NodeID); err != nil || !pairedBOnA.CanSyncUserdata {
		t.Fatalf("expected CanSyncUserdata=true automatically on pair, got %+v err=%v", pairedBOnA, err)
	}
	if _, err := nodeB.SyncPeer(ctx, nodeA.Config().NodeID); err != nil {
		t.Fatalf("initial SyncPeer: %v", err)
	}
	// Pairing immediately makes regular libraries playable remotely (AuthorizedPlay=true).
	candsDefault, err := nodeB.ResolvePlaybackSources(ctx, wShared1.MediaID, "", resolver.PolicyBestOverall)
	if err != nil {
		t.Fatal(err)
	}
	hasRemoteDefault := false
	for _, c := range candsDefault {
		if !c.IsLocal && c.AuthorizedPlay {
			hasRemoteDefault = true
			break
		}
	}
	if !hasRemoteDefault {
		t.Fatalf("paired default Stream grant did not return remote playable candidate: %+v", candsDefault)
	}
	// CanEdit=false => remote fetch forbidden; CanBackup=false => remote backup forbidden;
	// offline-cache library A-Hidden => remote AV1 forbidden.
	if _, err := nodeB.TriggerRemoteManage(ctx, nodeA.Config().NodeID, peer.ManageTriggerRequest{
		Action: "fetch", MediaID: wShared1.MediaID,
	}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for remote fetch without CanEdit, got %v", err)
	}
	if _, err := nodeB.TriggerRemoteManage(ctx, nodeA.Config().NodeID, peer.ManageTriggerRequest{
		Action: "backup", LibraryID: libAShared1.LibraryID,
	}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for remote backup without CanBackup, got %v", err)
	}
	if _, err := nodeB.TriggerRemoteManage(ctx, nodeA.Config().NodeID, peer.ManageTriggerRequest{
		Action: "av1", LibraryID: libAHidden.LibraryID, MediaID: wHidden.MediaID,
	}); !errors.Is(err, peer.ErrManageForbidden) {
		t.Fatalf("expected ErrManageForbidden for remote av1 on excluded offline cache library, got %v", err)
	}
	// Unpaired rogue node MUST be rejected from userdata pull.
	if _, err := backup.SyncUserdataFromPeer(ctx, nodeB.Store(), rogueID, pairedAOnB); err == nil {
		t.Fatal("userdata sync succeeded for unpaired rogue client certificate")
	}

	// 8. >500 unshared hidden catalog rows interleaved between shared works + incremental cursor pagination.
	for i := 1; i <= 520; i++ {
		code := fmt.Sprintf("HBLK-%04d", i)
		mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if _, err := nodeA.Store().UpsertLocalCatalogEntry(ctx, mid, libAHidden.LibraryID, identity.NamespaceStandard, code, storage.AvailabilityAvailable, 1); err != nil {
			t.Fatalf("seed hidden catalog %d: %v", i, err)
		}
	}
	wAfterHidden, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAShared1.LibraryID, RawCode: "MOMO-403.mp4", Title: "After 520 Hidden Entries",
		RootPath: rootAShared1, RelPath: "MOMO-403.mp4", VideoCodec: "av1", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.SyncPeer(ctx, nodeA.Config().NodeID); err != nil {
		t.Fatalf("incremental SyncPeer over >500 hidden rows: %v", err)
	}
	remotePage, err := nodeB.ListCatalogPage(ctx, storage.CatalogQuery{NodeID: nodeA.Config().NodeID, Page: 1, PageSize: 20})
	if err != nil || remotePage.Total != 3 {
		t.Fatalf("expected exactly 3 remote regular-library works from Node A (MOMO-401, BACK-001, MOMO-403), got total=%d err=%v", remotePage.Total, err)
	}

	// 9. Newly added regular library automatically becomes visible to paired peers with zero manual toggles.
	rootAShared3 := t.TempDir()
	libAShared3, err := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "A-Shared3", Roots: []string{rootAShared3}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAShared3.LibraryID, RawCode: "BACK-002.mp4", Title: "Post-Pair Regular Library Work",
		RootPath: rootAShared3, RelPath: "BACK-002.mp4", VideoCodec: "h264", Container: "mp4",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.SyncPeer(ctx, nodeA.Config().NodeID); err != nil {
		t.Fatalf("post-pair library SyncPeer: %v", err)
	}
	remotePage2, _ := nodeB.ListCatalogPage(ctx, storage.CatalogQuery{NodeID: nodeA.Config().NodeID, Page: 1, PageSize: 20})
	if remotePage2.Total != 4 {
		t.Fatalf("newly created regular library did not auto-sync BACK-002; Node A total=%d, want 4", remotePage2.Total)
	}

	// 10. Manual metadata edit revision propagation + stale cached cover invalidation.
	cachedCover, err := nodeB.CoverOrRemoteCachePath(ctx, wShared1.MediaID, "")
	if err != nil {
		t.Fatalf("CoverOrRemoteCachePath: %v", err)
	}
	clk.Advance(time.Minute)
	if _, err := nodeA.EditWorkMetadata(ctx, wShared1.MediaID, EditWorkInput{
		Title: "Harbor Light Remastered", LockEdited: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.SyncPeer(ctx, nodeA.Config().NodeID); err != nil {
		t.Fatal(err)
	}
	// Verify remote work detail & remote summary reflect Node A's updated title, and stale cover cache was purged.
	remSummary, err := peer.FetchMetadataSummaries(ctx, nodeB.PeerIdentity(), pairedAOnB, []identity.MediaID{wShared1.MediaID})
	if err != nil || len(remSummary) != 1 || remSummary[0].Title != "Harbor Light Remastered" {
		t.Fatalf("manual edit revision did not propagate from nodeA: %+v err=%v", remSummary, err)
	}
	if _, err := os.Stat(cachedCover); !os.IsNotExist(err) {
		t.Fatalf("stale cached cover %s was not invalidated after metadata revision bump", cachedCover)
	}

	// 11. Global catalog deduplication: MOMO-401 exists on BOTH Node A & Node B -> 1 deduplicated item!
	globalPage, err := nodeB.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "all", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	dedupCount := 0
	for _, it := range globalPage.Items {
		if it.MediaID == wShared1.MediaID {
			dedupCount++
			if !it.LocalAvailable || it.OnlinePeerCount != 1 {
				t.Fatalf("global dedup MOMO-401 expected local=true peers=1, got %+v", it)
			}
		}
	}
	if dedupCount != 1 {
		t.Fatalf("expected MOMO-401 deduplicated into 1 global entry, got %d (items=%+v)", dedupCount, globalPage.Items)
	}

	// 12. Grant optional Edit/Backup permissions on A-Shared1 and B-Backup (keeping A-Hidden excluded).
	if err := nodeA.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeB.Config().NodeID, LibraryID: libAShared1.LibraryID,
		CanBrowse: true, CanPlay: true, CanEdit: true, CanBackup: true, CanAV1: false,
	}); err != nil {
		t.Fatal(err)
	}
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libBMain.LibraryID,
		CanBrowse: true, CanPlay: true, CanBackup: false,
	}); err != nil {
		t.Fatal(err)
	}
	if err := nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libBBackup.LibraryID,
		CanBrowse: true, CanPlay: true, CanBackup: true,
	}); err != nil {
		t.Fatal(err)
	}
	_ = nodeA.SetPeerUserdataPermission(ctx, nodeB.Config().NodeID, true)
	_ = nodeB.SetPeerUserdataPermission(ctx, nodeA.Config().NodeID, true)
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatalf("nodeA SyncPeer nodeB: %v", err)
	}

	// 13. >500 Userdata Ops Multi-Page Bidirectional Sync + Edition Progress Isolation + LWW Conflict Resolution + Zero Hidden Leakage.
	// Insert 520 hidden-work ops on Node A BEFORE authorized ops so pagination MUST cross >500 filtered ops!
	for i := 1; i <= 520; i++ {
		clk.Advance(time.Second)
		if _, err := nodeA.SetFavorite(ctx, wHidden.MediaID, true, (i%5)+1, fmt.Sprintf("HIDDEN-SECRET-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	clk.Advance(time.Minute)
	if _, err := nodeA.SetFavorite(ctx, wShared1.MediaID, true, 4, "NodeA-Earlier-Note"); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.UpdateEditionProgress(ctx, wShared1.MediaID, edStd.EditionID, 1800_000, 7200_000, false); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.UpdateEditionProgress(ctx, wShared1.MediaID, edDC.EditionID, 4200_000, 8040_000, false); err != nil {
		t.Fatal(err)
	}
	cl, err := nodeA.Store().CreateCustomList(ctx, "Weekend Picks")
	if err != nil {
		t.Fatal(err)
	}
	if err := nodeA.Store().SetCustomListItem(ctx, cl.ListID, wShared1.MediaID, true); err != nil {
		t.Fatal(err)
	}
	// Concurrent equal-rev (rev=1) edit on Node B -> both nodes must converge to the exact same deterministic winner (max DeviceID).
	clk.Advance(2 * time.Minute)
	if _, err := nodeB.SetFavorite(ctx, wShared1.MediaID, true, 5, "NodeB-Concurrent-Rev1"); err != nil {
		t.Fatal(err)
	}

	// Bidirectional sync (Node B pulls from A, Node A pushes to B, Node A pulls from B).
	nodeB.SyncCycle(ctx)
	nodeA.SyncCycle(ctx)

	// Verify ZERO hidden favorite/note leaked to Node B!
	if favHid, err := nodeB.Store().GetFavorite(ctx, wHidden.MediaID); err == nil && (favHid.Favored || favHid.Note != "") {
		t.Fatalf("P0-1 regression: hidden library favorite leaked to nodeB: %+v", favHid)
	}
	// Verify concurrent equal-rev conflict converged identically on BOTH nodes (no split-brain).
	favOnA, _ := nodeA.Store().GetFavorite(ctx, wShared1.MediaID)
	favOnB, _ := nodeB.Store().GetFavorite(ctx, wShared1.MediaID)
	if favOnA.Rating != favOnB.Rating || favOnA.Note != favOnB.Note || favOnA.DeviceID != favOnB.DeviceID || favOnA.LogicalRev != favOnB.LogicalRev {
		t.Fatalf("concurrent conflict split-brain: A=%+v B=%+v", favOnA, favOnB)
	}
	// Now perform a causal follow-up edit on Node B (rev=2 > rev=1) -> must deterministically win on BOTH nodes!
	clk.Advance(time.Minute)
	if _, err := nodeB.SetFavorite(ctx, wShared1.MediaID, true, 5, "NodeB-Causal-Rev2-Wins"); err != nil {
		t.Fatal(err)
	}
	nodeB.SyncCycle(ctx)
	nodeA.SyncCycle(ctx)
	favOnA, _ = nodeA.Store().GetFavorite(ctx, wShared1.MediaID)
	favOnB, _ = nodeB.Store().GetFavorite(ctx, wShared1.MediaID)
	if favOnA.Rating != 5 || favOnA.Note != "NodeB-Causal-Rev2-Wins" || favOnB.Rating != 5 || favOnB.Note != "NodeB-Causal-Rev2-Wins" {
		t.Fatalf("causal rev=2 edit did not converge cleanly: A=%+v B=%+v", favOnA, favOnB)
	}
	// Verify per-edition progress isolation on Node B (Standard=1800s, DC=4200s, NEVER mixed!).
	progStdB, err := nodeB.Store().GetEditionProgress(ctx, edStd.EditionID)
	if err != nil || progStdB.PositionMs != 1800_000 {
		t.Fatalf("Standard edition progress on B unexpected: %+v err=%v", progStdB, err)
	}
	progDCB, err := nodeB.Store().GetEditionProgress(ctx, edDC.EditionID)
	if err != nil || progDCB.PositionMs != 4200_000 {
		t.Fatalf("Director's Cut edition progress on B unexpected: %+v err=%v", progDCB, err)
	}
	// Verify watch history & custom list synced to Node B!
	histB, _ := nodeB.Store().ListWatchHistory(ctx, 20, 0)
	if len(histB) == 0 {
		t.Fatal("watch history did not sync to nodeB")
	}
	listsB, _ := nodeB.Store().ListCustomLists(ctx)
	if len(listsB) == 0 {
		t.Fatal("custom list did not sync to nodeB")
	}

	// 14. Live RTT Probe + Source Resolution + Remote HTTP Range Direct Play + Source-Node Live 480p/720p FFmpeg Transcode.
	rttMs, err := nodeB.ProbePeer(ctx, nodeA.Config().NodeID)
	if err != nil || rttMs < 0 {
		t.Fatalf("ProbePeer over mTLS 1.3 failed: rtt=%d err=%v", rttMs, err)
	}
	cands, err := nodeB.ResolvePlaybackSources(ctx, wShared1.MediaID, "", resolver.PolicyBestOverall)
	if err != nil || len(cands) < 2 {
		t.Fatalf("expected both local and remote candidates for E2E-001, got %+v err=%v", cands, err)
	}
	var remoteMP4Cand, remoteMKVCand *resolver.Candidate
	for i := range cands {
		if !cands[i].IsLocal && cands[i].Container == "mp4" && remoteMP4Cand == nil {
			c := cands[i]
			remoteMP4Cand = &c
		}
		if !cands[i].IsLocal && cands[i].Container == "mkv" && remoteMKVCand == nil {
			c := cands[i]
			remoteMKVCand = &c
		}
	}
	if remoteMP4Cand == nil || remoteMKVCand == nil {
		t.Fatalf("missing remote mp4/mkv candidates: %+v", cands)
	}

	// 14a. Remote Direct Play HTTP 206 Range request verified byte-for-byte against Node A's original MP4.
	dpCand := *remoteMP4Cand
	dpCand.Mode = resolver.ModeDirectPlay
	dpSess, err := nodeB.OpenPlaybackSession(ctx, dpCand, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("OpenPlaybackSession DirectPlay: %v", err)
	}
	rangeRec := httptest.NewRecorder()
	rangeReq := httptest.NewRequest(http.MethodGet, "/stream/"+dpSess.TicketID, nil)
	rangeReq.SetPathValue("ticketID", dpSess.TicketID)
	rangeReq.Header.Set("Range", "bytes=0-4095")
	nodeB.StreamManager().ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || rangeRec.Body.Len() != 4096 {
		t.Fatalf("remote Direct Play Range expected 206 (4096 bytes), got HTTP %d (%d bytes)", rangeRec.Code, rangeRec.Body.Len())
	}
	origBytes, _ := os.ReadFile(sharedMP4Abs)
	if !bytes.Equal(rangeRec.Body.Bytes(), origBytes[:4096]) {
		t.Fatal("remote HTTP Range Direct Play bytes did not match original file on Node A")
	}

	// 14b. Remote Source-Node Live 480p and 720p FFmpeg Transcode verified with ffprobe + original SHA-256 untouched!
	for _, tcH := range []int{480, 720} {
		tcCand := *remoteMKVCand
		tcCand.Mode = resolver.ModeLiveTranscode
		tcCand.MaxHeight = tcH
		tcSess, err := nodeB.OpenPlaybackSession(ctx, tcCand, "127.0.0.1:0")
		if err != nil {
			t.Fatalf("OpenPlaybackSession live %dp: %v", tcH, err)
		}
		tcRec := httptest.NewRecorder()
		tcReq := httptest.NewRequest(http.MethodGet, "/stream/"+tcSess.TicketID, nil)
		tcReq.SetPathValue("ticketID", tcSess.TicketID)
		nodeB.StreamManager().ServeHTTP(tcRec, tcReq)
		if tcRec.Code != http.StatusOK || tcRec.Body.Len() < 4096 {
			t.Fatalf("remote live %dp transcode failed: HTTP %d len=%d body=%s", tcH, tcRec.Code, tcRec.Body.Len(), tcRec.Body.String())
		}
		outClip := filepath.Join(t.TempDir(), fmt.Sprintf("live_%dp.mp4", tcH))
		if err := os.WriteFile(outClip, tcRec.Body.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		codec, h := probeVideoHeight(t, outClip)
		if codec != "h264" || h > tcH || h < tcH-16 {
			t.Fatalf("remote live %dp transcode probe unexpected: codec=%s height=%d", tcH, codec, h)
		}
	}
	sharedMKVHashAfter, _ := probe.HashFile(ctx, sharedMKVAbs)
	if sharedMKVHashAfter != sharedMKVHashBefore {
		t.Fatalf("live transcode mutated original file on source node!")
	}

	// 15. Interrupted Backup Chunk Resume + Selective Backup + Non-Mirror Delete + Repeat Dedup + Loop Prevention + Restore Drill.
	peerBOnA, err := nodeA.Store().GetPairedPeer(ctx, nodeB.Config().NodeID)
	if err != nil {
		t.Fatal(err)
	}
	cliAtoB := peer.NewPinnedHTTPClient(nodeA.PeerIdentity(), peerBOnA.CertSHA256, 15*time.Second)

	// Simulate interrupted upload by staging ONLY the first half of E2E-001.mp4 directly to Node B!
	rawSum := sha256.Sum256([]byte(string(mfShared1.FileID) + ":" + strings.ToLower(sharedMP4Hash)))
	transferID := hex.EncodeToString(rawSum[:16])
	half := len(origBytes) / 2
	stageURL := fmt.Sprintf("https://%s/peer/v1/backup/upload/%s?targetLibraryId=%s", peerBOnA.Address, transferID, libBBackup.LibraryID)
	putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, stageURL, bytes.NewReader(origBytes[:half]))
	putReq.Header.Set("X-Momo-Offset", "0")
	putResp, err := cliAtoB.Do(putReq)
	if err != nil || putResp.StatusCode != http.StatusOK {
		t.Fatalf("pre-stage half chunk failed: err=%v resp=%v", err, putResp)
	}
	putResp.Body.Close()

	headReq, _ := http.NewRequestWithContext(ctx, http.MethodHead, stageURL, nil)
	headResp, err := cliAtoB.Do(headReq)
	if err != nil || headResp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD resumable offset failed: err=%v resp=%v", err, headResp)
	}
	headResp.Body.Close()
	if gotOff := headResp.Header.Get("X-Momo-Offset"); gotOff != strconv.Itoa(half) {
		t.Fatalf("resumable offset mismatch: got %q, want %d", gotOff, half)
	}

	// Run selective rule-based backup matching Studio="Kaze Studio", Tag="Summer" -> resumes from `half` and commits E2E-001!
	ruleSel, err := nodeA.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: libAShared1.LibraryID, TargetNodeID: nodeB.Config().NodeID, TargetLibraryID: libBBackup.LibraryID,
		Mode: storage.BackupRuleBased, FilterStudio: "Kaze Studio", FilterTag: "Summer", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	backed, err := nodeA.RunBackupRule(ctx, ruleSel.RuleID)
	if err != nil || backed != 2 { // Standard MP4 (resumed) + DC MKV (same work E2E-001 matches Kaze Studio/Summer)
		t.Fatalf("selective backup with resume expected 2 files (both editions of E2E-001), got %d err=%v", backed, err)
	}
	// Repeat backup sends 0 duplicates (incremental skip).
	if again, err := nodeA.RunBackupRule(ctx, ruleSel.RuleID); err != nil || again != 0 {
		t.Fatalf("repeat backup expected 0 files, got %d err=%v", again, err)
	}
	// Mutual backup rule from Node B's B-Backup back to Node A MUST send 0 files (loop prevention!).
	ruleLoop, err := nodeB.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: libBBackup.LibraryID, TargetNodeID: nodeA.Config().NodeID, TargetLibraryID: libAShared1.LibraryID,
		Mode: storage.BackupFull, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if loopSent, err := nodeB.RunBackupRule(ctx, ruleLoop.RuleID); err != nil || loopSent != 0 {
		t.Fatalf("loop prevention failed: nodeB re-backed up %d backup copies back to nodeA (err=%v)", loopSent, err)
	}

	// Restore drill + real restore copy over mTLS 1.3 + non-mirror source delete safety!
	drill, err := nodeA.RunRestoreDrill(ctx)
	if err != nil || !drill.SnapshotOK || drill.Status != "passed" || drill.PassedFiles < 2 || drill.PassedFiles != drill.CheckedFiles {
		t.Fatalf("RunRestoreDrill unexpected: %+v err=%v", drill, err)
	}
	// Delete source MP4 on Node A (backup is NOT mirroring: copy on Node B must remain intact and restorable!).
	if err := os.Remove(sharedMP4Abs); err != nil {
		t.Fatal(err)
	}
	copies, err := nodeA.ListVerifiedBackupCopies(ctx, ruleSel.RuleID)
	if err != nil || len(copies) == 0 {
		t.Fatalf("ListVerifiedBackupCopies: %+v err=%v", copies, err)
	}
	var mp4CopyID string
	for _, c := range copies {
		if c.SrcFileID == mfShared1.FileID {
			mp4CopyID = c.CopyID
			break
		}
	}
	if mp4CopyID == "" {
		t.Fatalf("missing backup copy for mfShared1 (%s)", mfShared1.FileID)
	}
	restoredPath := filepath.Join(t.TempDir(), "restored-E2E-001.mp4")
	if err := nodeA.RestoreBackupCopy(ctx, mp4CopyID, restoredPath); err != nil {
		t.Fatalf("RestoreBackupCopy after source delete: %v", err)
	}
	restoredHash, _ := probe.HashFile(ctx, restoredPath)
	if restoredHash != sharedMP4Hash {
		t.Fatalf("restored backup SHA-256 mismatch: got %s want %s", restoredHash, sharedMP4Hash)
	}

	// 16. Scoped Metadata-Only Backup Isolation & Real SQLite + Restore Verification!
	ruleMeta, err := nodeA.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: libAShared1.LibraryID, TargetNodeID: nodeB.Config().NodeID, TargetLibraryID: libBBackup.LibraryID,
		Mode: storage.BackupMetadataOnly, IncludeUserdata: true, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if nMeta, err := nodeA.RunBackupRule(ctx, ruleMeta.RuleID); err != nil || nMeta != 1 {
		t.Fatalf("metadata_only backup failed: n=%d err=%v", nMeta, err)
	}
	var bundlePath string
	_ = filepath.Walk(filepath.Join(rootBBackup, ".momo-metadata-backups"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".tar.gz") {
			bundlePath = p
		}
		return nil
	})
	if bundlePath == "" {
		t.Fatal("metadata_only backup did not land a .tar.gz bundle on Node B")
	}
	extractDir := t.TempDir()
	extracted := extractTarGzToDir(t, bundlePath, extractDir)
	mediaDBPath, ok := extracted["db/media.db"]
	if !ok {
		t.Fatalf("metadata bundle missing db/media.db: %+v", extracted)
	}
	// Verify real SQLite contents: ZERO A-Hidden library/work/secret notes!
	mdb, err := sql.Open("sqlite", mediaDBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer mdb.Close()
	var hiddenCount int
	_ = mdb.QueryRow(`SELECT COUNT(*) FROM libraries WHERE name = 'A-Hidden'`).Scan(&hiddenCount)
	if hiddenCount != 0 {
		t.Fatalf("P0-2 regression: metadata_only media.db leaked A-Hidden library")
	}
	var hidWorkCount int
	_ = mdb.QueryRow(`SELECT COUNT(*) FROM works WHERE code = 'HID-999'`).Scan(&hidWorkCount)
	if hidWorkCount != 0 {
		t.Fatalf("P0-2 regression: metadata_only media.db leaked HID-999 work")
	}
	// Verify portable root://0 path in exported media_files (no machine-local temp path!).
	var exportedRoot string
	if err := mdb.QueryRow(`SELECT root_path FROM media_files WHERE rel_path = ?`, sharedMP4Rel).Scan(&exportedRoot); err != nil {
		t.Fatalf("query exported media_files root_path: %v", err)
	}
	if exportedRoot != "root://0" {
		t.Fatalf("expected portable root://0 in metadata bundle, got %q", exportedRoot)
	}
	// Restore metadata bundle into a brand-new SQLite Store!
	restoreStore, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restoreStore.Close() })
	rep, err := backup.RestoreMetadataBundle(ctx, bundlePath, restoreStore, t.TempDir(), true)
	if err != nil || rep.WorksRestored < 2 {
		t.Fatalf("RestoreMetadataBundle failed: %+v err=%v", rep, err)
	}

	// 17. Security: Path Traversal & FileID-only enforcement over mTLS peer protocol.
	for _, bad := range []string{"../node.json", "..\\node.json", "%2e%2e%2fnode.json"} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+peerBOnA.Address+"/peer/v1/files/"+bad+"/stream", nil)
		resp, err := cliAtoB.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
				t.Fatalf("stream endpoint accepted path traversal %q (HTTP %d)", bad, resp.StatusCode)
			}
		}
	}

	// 18. Node Restart, New Port & Reconnect Recovery without Re-Pairing!
	oldAddrA := nodeA.PeerListenAddr()
	if err := nodeA.Close(); err != nil {
		t.Fatal(err)
	}
	nodeA = nil
	if _, err := nodeB.ProbePeer(ctx, origNodeIDA); err == nil {
		t.Fatal("ProbePeer unexpectedly succeeded while nodeA was stopped")
	}
	nodeA, err = Open(ctx, dirA, clock)
	if err != nil {
		t.Fatalf("reopen nodeA after downtime: %v", err)
	}
	// Force a brand-new loopback port (simulating IP/port change after sleep/DHCP!).
	newPortAddr := freeLoopbackTCPAddr(t)
	if err := nodeA.SetRemoteAccess(ctx, true, newPortAddr); err != nil {
		t.Fatalf("nodeA restart on new port %s: %v", newPortAddr, err)
	}
	if nodeA.PeerListenAddr() == oldAddrA {
		t.Logf("note: OS reused port %s", oldAddrA)
	}
	_ = nodeB.Store().TouchPeerSeen(ctx, origNodeIDA, nodeA.PeerListenAddr())
	if _, err := nodeB.ProbePeer(ctx, origNodeIDA); err != nil {
		t.Fatalf("reconnect after nodeA restart + port change failed: %v", err)
	}

	// 19. Revocation Cleanup: revoking Node A on Node B purges catalog, remote cache, covers, and active stream tickets!
	// Cache a fresh cover & issue a fresh playback ticket right before revoking.
	revCover, err := nodeB.CoverOrRemoteCachePath(ctx, wShared1.MediaID, "")
	if err != nil {
		t.Fatalf("cache cover before revoke: %v", err)
	}
	dpSess2, err := nodeB.OpenPlaybackSession(ctx, dpCand, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("issue stream ticket before revoke: %v", err)
	}
	if err := nodeB.RevokePeer(ctx, origNodeIDA); err != nil {
		t.Fatalf("RevokePeer: %v", err)
	}
	// Remote catalog entries from Node A must be completely purged.
	afterRevPage, _ := nodeB.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "remote", Page: 1, PageSize: 20})
	if afterRevPage.Total != 0 {
		t.Fatalf("RevokePeer left %d remote catalog entries", afterRevPage.Total)
	}
	// Cached cover from Node A must be removed from disk.
	if _, err := os.Stat(revCover); !os.IsNotExist(err) {
		t.Fatalf("RevokePeer did not purge cached peer cover %s", revCover)
	}
	// Active stream ticket for Node A must be invalidated immediately!
	revRec := httptest.NewRecorder()
	revReq := httptest.NewRequest(http.MethodGet, "/stream/"+dpSess2.TicketID, nil)
	revReq.SetPathValue("ticketID", dpSess2.TicketID)
	nodeB.StreamManager().ServeHTTP(revRec, revReq)
	if revRec.Code == http.StatusOK || revRec.Code == http.StatusPartialContent {
		t.Fatalf("RevokePeer did not invalidate active stream ticket (HTTP %d)", revRec.Code)
	}
	_ = wShared2
	_ = wAfterHidden
}

// isolatedConfigDir reserves a unique profile for each real process and removes
// its test-only website key after the final restart, before deleting the data.
func isolatedConfigDir(t *testing.T, home, profile string) string {
	t.Helper()
	var base string
	switch runtime.GOOS {
	case "darwin":
		base = filepath.Join(home, "Library", "Application Support")
	case "linux":
		base = filepath.Join(home, ".config")
	default:
		base = filepath.Join(home, "AppData", "Roaming")
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "Momo-MyGo-"+profile)
	t.Cleanup(func() {
		data, err := os.ReadFile(filepath.Join(dir, "node.json"))
		var cfg config.NodeConfig
		if err != nil || json.Unmarshal(data, &cfg) != nil || !identity.ValidID(string(cfg.NodeID)) {
			return
		}
		store := platform.NewSecretStore(platform.SecretServiceName() + "." + filepath.Base(dir))
		if PrepareHeadlessSecrets() && store.IsAvailable() && store.Delete("website-key:"+string(cfg.NodeID)) != nil {
			t.Error("could not remove the temporary profile's website key")
		}
	})
	return dir
}

// headlessProc tracks one real node from startup through shutdown.
type headlessProc struct {
	cmd     *exec.Cmd
	apiAddr string
	waitCh  chan error
}

// startHeadlessMomo keeps the test off the user's data directory, keychain
// namespace and pairing settings, even with a configured shell environment.
func startHeadlessMomo(t *testing.T, bin, home, profile string) *headlessProc {
	t.Helper()
	cmd := exec.Command(bin, "--headless", "--profile", profile, "--listen", "127.0.0.1:0")
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		key = strings.ToUpper(key)
		if key == "HOME" || key == "XDG_CONFIG_HOME" || key == "APPDATA" || strings.HasPrefix(key, "MOMO_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"APPDATA="+filepath.Join(home, "AppData", "Roaming"),
	)
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start momo --headless: %v", err)
	}

	readyCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, "headless ready addr=") {
				readyCh <- line
				return
			}
		}
	}()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var apiAddr string
	select {
	case line := <-readyCh:
		for _, tok := range strings.Fields(line) {
			if strings.HasPrefix(tok, "addr=") {
				apiAddr = strings.TrimPrefix(tok, "addr=")
			}
		}
	case err := <-waitCh:
		t.Fatalf("momo --headless exited prematurely: %v\nstderr:\n%s", err, stderr.String())
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		// Wait joins the stderr copier before the failure report reads the buffer.
		<-waitCh
		t.Fatalf("timed out waiting for momo --headless ready\nstderr:\n%s", stderr.String())
	}
	if apiAddr == "" {
		_ = cmd.Process.Kill()
		<-waitCh
		t.Fatalf("momo --headless did not report listen addr")
	}
	return &headlessProc{cmd: cmd, apiAddr: apiAddr, waitCh: waitCh}
}

func (p *headlessProc) stop(t *testing.T) {
	t.Helper()
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.waitCh:
	case <-time.After(5 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.waitCh
	}
}

func waitForTLSListener(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 300 * time.Millisecond}, "tcp", addr, &tls.Config{
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true,
		})
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("mTLS listener at %s did not become ready within 10s", addr)
}

// TestTwoNodeRealHeadlessOSProcessesMTLS compiles the real cmd/momo binary and
// launches TWO completely separate macOS/OS child processes (`momo --headless`)
// with isolated temp HOME directories, verifying real cross-process mTLS 1.3
// communication, auth scoping, Range streaming, live FFmpeg transcoding,
// selective file & metadata backup landing on the second process's disk, and
// real SIGTERM restart with persisted Ed25519 identity.
func TestTwoNodeRealHeadlessOSProcessesMTLS(t *testing.T) {
	ctx := context.Background()

	// Build real cmd/momo binary into a temporary directory (auto-cleaned by t.TempDir).
	binDir := t.TempDir()
	momoBin := filepath.Join(binDir, "momo")
	if runtime.GOOS == "windows" {
		momoBin += ".exe"
	}
	buildCmd := exec.Command("go", "build", "-o", momoBin, "../../cmd/momo")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/momo: %v\n%s", err, string(out))
	}

	homeA := t.TempDir()
	homeB := t.TempDir()
	profileA, profileB := "e2e-"+string(identity.NewNodeID()), "e2e-"+string(identity.NewNodeID())
	dataDirA := isolatedConfigDir(t, homeA, profileA)
	dataDirB := isolatedConfigDir(t, homeB, profileB)

	// 1. Cold-boot BOTH real OS processes once to verify first-boot initialization & local API auth wall.
	pA := startHeadlessMomo(t, momoBin, homeA, profileA)
	respA, err := http.Get("http://" + pA.apiAddr + "/api/v1/status")
	if err != nil {
		pA.stop(t)
		t.Fatalf("GET nodeA local API: %v", err)
	}
	respA.Body.Close()
	if respA.StatusCode != http.StatusUnauthorized {
		pA.stop(t)
		t.Fatalf("unauthenticated local API returned HTTP %d, want 401", respA.StatusCode)
	}
	pA.stop(t)

	pB := startHeadlessMomo(t, momoBin, homeB, profileB)
	respB, err := http.Get("http://" + pB.apiAddr + "/api/v1/status")
	if err != nil {
		pB.stop(t)
		t.Fatalf("GET nodeB local API: %v", err)
	}
	respB.Body.Close()
	if respB.StatusCode != http.StatusUnauthorized {
		pB.stop(t)
		t.Fatalf("unauthenticated local API on B returned HTTP %d, want 401", respB.StatusCode)
	}
	pB.stop(t)

	// Verify both real OS processes created node.json, 0600 peer_key.pem, peer_cert.pem, and all 3 DBs under db/.
	for label, dir := range map[string]string{"A": dataDirA, "B": dataDirB} {
		for _, fn := range []string{"node.json", "peer_key.pem", "peer_cert.pem", "db/catalog.db", "db/media.db", "db/userdata.db"} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(fn))); err != nil {
				t.Fatalf("process %s missing %s after first boot: %v", label, fn, err)
			}
		}
	}

	// 2. Seed libraries, real FFmpeg video, remote access ports, and paired trust between Process A and Process B.
	portA := freeLoopbackTCPAddr(t)
	portB := freeLoopbackTCPAddr(t)
	rootAShared := t.TempDir()
	rootAHidden := filepath.Join(dataDirA, "cache", "offline")
	if err := os.MkdirAll(rootAHidden, 0o700); err != nil {
		t.Fatal(err)
	}
	rootBBackup := t.TempDir()

	videoPath := filepath.Join(rootAShared, "PROC-001.mp4")
	genSyntheticMedia(t, videoPath, "libx264", "1280x720", 2)
	videoHash, err := probe.HashFile(ctx, videoPath)
	if err != nil {
		t.Fatal(err)
	}
	videoBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}

	// Open both data dirs briefly while processes are stopped to configure libraries, peer pins, and permissions.
	nodeAInit, err := Open(ctx, dataDirA, nil)
	if err != nil {
		t.Fatalf("Open dataDirA: %v", err)
	}
	nodeBInit, err := Open(ctx, dataDirB, nil)
	if err != nil {
		_ = nodeAInit.Close()
		t.Fatalf("Open dataDirB: %v", err)
	}
	idA := nodeAInit.PeerIdentity()
	idB := nodeBInit.PeerIdentity()

	libAShared, err := nodeAInit.CreateLibrary(ctx, CreateLibraryInput{Name: "ProcA-Shared", Roots: []string{rootAShared}})
	if err != nil {
		t.Fatal(err)
	}
	libAHidden, err := nodeAInit.CreateLibrary(ctx, CreateLibraryInput{Name: "ProcA-Hidden", Roots: []string{rootAHidden}})
	if err != nil {
		t.Fatal(err)
	}
	libBBackup, err := nodeBInit.CreateLibrary(ctx, CreateLibraryInput{Name: "ProcB-Backup", Roots: []string{rootBBackup}})
	if err != nil {
		t.Fatal(err)
	}

	wShared, _, mfShared, err := nodeAInit.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAShared.LibraryID, RawCode: "PROC-001.mp4", Title: "Two OS Process Test Video",
		EditionLabel: "Original", CutKind: identity.CutStandard, DurationMs: 2000,
		RootPath: rootAShared, RelPath: "PROC-001.mp4", VideoCodec: "h264", AudioCodec: "aac",
		Container: "mp4", Width: 1280, Height: 720, SizeBytes: int64(len(videoBytes)),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = nodeAInit.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wShared.MediaID, StudioName: "ProcessStudio", Tags: []string{"RealProc"}, Source: storage.SourceUser,
	})
	if _, _, _, err := nodeAInit.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libAHidden.LibraryID, RawCode: "PROC-SECRET.mp4", Title: "Unshared Process Work",
		RootPath: rootAHidden, RelPath: "PROC-SECRET.mp4", VideoCodec: "h264", Container: "mp4",
	}); err != nil {
		t.Fatal(err)
	}

	// Pair pinned Ed25519 certs and set explicit library grants.
	peerBRec := storage.PairedPeer{
		NodeID: idB.NodeID, DisplayName: "Proc-B", Address: portB, CertSHA256: idB.CertSHA256, Online: true,
	}
	peerARec := storage.PairedPeer{
		NodeID: idA.NodeID, DisplayName: "Proc-A", Address: portA, CertSHA256: idA.CertSHA256, Online: true,
	}
	_ = nodeAInit.Store().UpsertPairedPeer(ctx, peerBRec)
	_ = nodeBInit.Store().UpsertPairedPeer(ctx, peerARec)
	_ = nodeAInit.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: idB.NodeID, LibraryID: libAShared.LibraryID, CanBrowse: true, CanPlay: true, CanBackup: true,
	})
	_ = nodeBInit.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: idA.NodeID, LibraryID: libBBackup.LibraryID, CanBrowse: true, CanPlay: true, CanBackup: true,
	})
	// Persist RemoteAccessEnabled=true with fixed loopback ports for both child processes.
	cfgA := nodeAInit.Config()
	cfgA.RemoteAccessEnabled = true
	cfgA.PeerListenAddr = portA
	if err := config.Save(dataDirA, cfgA); err != nil {
		t.Fatal(err)
	}
	cfgB := nodeBInit.Config()
	cfgB.RemoteAccessEnabled = true
	cfgB.PeerListenAddr = portB
	if err := config.Save(dataDirB, cfgB); err != nil {
		t.Fatal(err)
	}
	// Add a backup rule on Process A targeting Process B (will be triggered remotely over mTLS!).
	ruleAtoB, err := nodeAInit.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: libAShared.LibraryID, TargetNodeID: idB.NodeID, TargetLibraryID: libBBackup.LibraryID,
		Mode: storage.BackupFull, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ruleMetaAtoB, err := nodeAInit.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: libAShared.LibraryID, TargetNodeID: idB.NodeID, TargetLibraryID: libBBackup.LibraryID,
		Mode: storage.BackupMetadataOnly, IncludeUserdata: true, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = nodeAInit.Close()
	_ = nodeBInit.Close()

	// 3. Launch BOTH independent real OS processes simultaneously!
	procA := startHeadlessMomo(t, momoBin, homeA, profileA)
	t.Cleanup(func() { procA.stop(t) })
	procB := startHeadlessMomo(t, momoBin, homeB, profileB)
	t.Cleanup(func() { procB.stop(t) })

	waitForTLSListener(t, portA)
	waitForTLSListener(t, portB)

	// 4. Verify live mTLS 1.3 communication against BOTH real running OS processes!
	if _, err := peer.PingPeer(ctx, idB, peerARec); err != nil {
		t.Fatalf("mTLS ping to live Process A failed: %v", err)
	}
	if _, err := peer.PingPeer(ctx, idA, peerBRec); err != nil {
		t.Fatalf("mTLS ping to live Process B failed: %v", err)
	}
	// Rogue cert MUST be rejected by live Process A!
	rogueID, _ := peer.LoadOrCreateIdentity(t.TempDir(), identity.NewNodeID())
	if _, err := peer.PingPeer(ctx, rogueID, peerARec); err == nil {
		t.Fatal("live Process A accepted unpinned rogue client certificate")
	}

	// 5. Fetch catalog snapshot from live Process A: ONLY ProcA-Shared (PROC-001) visible, ZERO ProcA-Hidden!
	snap, err := peer.FetchCatalogSnapshot(ctx, idB, peerARec, 0, 50)
	if err != nil {
		t.Fatalf("FetchCatalogSnapshot from live Process A: %v", err)
	}
	if len(snap.Entries) != 1 || snap.Entries[0].Code != "PROC-001" {
		t.Fatalf("live Process A catalog leaked or missed works: %+v", snap.Entries)
	}

	// 6. Stream real HTTP 206 Range bytes & live 480p FFmpeg transcode directly from live Process A over mTLS 1.3!
	cliBtoA := peer.NewPinnedHTTPClient(idB, peerARec.CertSHA256, 30*time.Second)
	rangeReq, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://%s/peer/v1/files/%s/stream", portA, mfShared.FileID), nil)
	rangeReq.Header.Set("Range", "bytes=0-2047")
	rangeResp, err := cliBtoA.Do(rangeReq)
	if err != nil {
		t.Fatalf("mTLS Range stream from live Process A: %v", err)
	}
	gotRange, _ := io.ReadAll(rangeResp.Body)
	rangeResp.Body.Close()
	if rangeResp.StatusCode != http.StatusPartialContent || !bytes.Equal(gotRange, videoBytes[:2048]) {
		t.Fatalf("live Process A Range mismatch: HTTP %d len=%d", rangeResp.StatusCode, len(gotRange))
	}

	tcReq, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://%s/peer/v1/files/%s/stream?mode=live_transcode&height=480", portA, mfShared.FileID), nil)
	tcResp, err := cliBtoA.Do(tcReq)
	if err != nil {
		t.Fatalf("mTLS live 480p transcode from live Process A: %v", err)
	}
	gotTC, _ := io.ReadAll(tcResp.Body)
	tcResp.Body.Close()
	if tcResp.StatusCode != http.StatusOK || len(gotTC) < 4096 {
		t.Fatalf("live Process A 480p transcode failed: HTTP %d len=%d", tcResp.StatusCode, len(gotTC))
	}
	tcClip := filepath.Join(t.TempDir(), "procA_live_480p.mp4")
	if err := os.WriteFile(tcClip, gotTC, 0o600); err != nil {
		t.Fatal(err)
	}
	if codec, h := probeVideoHeight(t, tcClip); codec != "h264" || h > 480 {
		t.Fatalf("live Process A 480p transcode probe unexpected: codec=%s h=%d", codec, h)
	}

	// 7. Trigger live Process A -> live Process B REAL inter-process file backup AND metadata_only backup over mTLS 1.3!
	if _, err := peer.TriggerRemoteManage(ctx, idB, peerARec, peer.ManageTriggerRequest{
		Action: "backup", RuleID: ruleAtoB.RuleID,
	}); err != nil {
		t.Fatalf("Process A -> Process B live file backup trigger failed: %v", err)
	}
	if _, err := peer.TriggerRemoteManage(ctx, idB, peerARec, peer.ManageTriggerRequest{
		Action: "backup", RuleID: ruleMetaAtoB.RuleID,
	}); err != nil {
		t.Fatalf("Process A -> Process B live metadata_only backup trigger failed: %v", err)
	}

	// Verify BOTH the real backed-up MP4 (matching SHA-256) and the real metadata_only .tar.gz landed on Process B's disk!
	var foundVideoOnB, foundMetaTarOnB string
	_ = filepath.Walk(rootBBackup, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, ".mp4") {
			foundVideoOnB = p
		}
		if strings.HasSuffix(p, ".tar.gz") {
			foundMetaTarOnB = p
		}
		return nil
	})
	if foundVideoOnB == "" {
		t.Fatalf("live Process A -> Process B file backup did not create MP4 under %s", rootBBackup)
	}
	if gotHash, err := probe.HashFile(ctx, foundVideoOnB); err != nil || gotHash != videoHash {
		t.Fatalf("Process B backed-up MP4 SHA-256 mismatch: got %s want %s (err=%v)", gotHash, videoHash, err)
	}
	if foundMetaTarOnB == "" {
		t.Fatalf("live Process A -> Process B metadata_only backup did not create .tar.gz under %s", rootBBackup)
	}
	// Confirm metadata bundle sent by live Process A to live Process B contains ZERO ProcA-Hidden records!
	extB := extractTarGzToDir(t, foundMetaTarOnB, t.TempDir())
	mdbB, err := sql.Open("sqlite", extB["db/media.db"])
	if err != nil {
		t.Fatal(err)
	}
	defer mdbB.Close()
	var leaked int
	_ = mdbB.QueryRow(`SELECT COUNT(*) FROM libraries WHERE name = 'ProcA-Hidden'`).Scan(&leaked)
	if leaked != 0 {
		t.Fatalf("live Process A -> Process B metadata bundle leaked ProcA-Hidden library")
	}

	// 8. Real SIGTERM kill & restart of Process A on a NEW port -> persisted Ed25519 identity & seamless mTLS reconnect!
	procA.stop(t)
	newPortA := freeLoopbackTCPAddr(t)
	cfgA.PeerListenAddr = newPortA
	if err := config.Save(dataDirA, cfgA); err != nil {
		t.Fatal(err)
	}
	procA = startHeadlessMomo(t, momoBin, homeA, profileA)
	waitForTLSListener(t, newPortA)

	peerARecMoved := peerARec
	peerARecMoved.Address = newPortA
	if _, err := peer.PingPeer(ctx, idB, peerARecMoved); err != nil {
		t.Fatalf("mTLS reconnect to restarted Process A on new port %s failed: %v", newPortA, err)
	}
	_ = wShared
}
