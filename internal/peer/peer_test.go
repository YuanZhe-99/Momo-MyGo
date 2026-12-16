package peer

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func TestMutualTLS13PairingPinningBruteForceAndRevocation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	// Node A (server) and Node B (client), each with its own Ed25519 identity and DBs.
	nodeAID := identity.NewNodeID()
	nodeBID := identity.NewNodeID()
	dirA, dirB := t.TempDir(), t.TempDir()

	idA, err := LoadOrCreateIdentity(dirA, nodeAID)
	if err != nil {
		t.Fatal(err)
	}
	idB, err := LoadOrCreateIdentity(dirB, nodeBID)
	if err != nil {
		t.Fatal(err)
	}
	// Reloading must return the exact same pinned SHA-256 fingerprint.
	idAReload, err := LoadOrCreateIdentity(dirA, nodeAID)
	if err != nil || idAReload.CertSHA256 != idA.CertSHA256 {
		t.Fatalf("identity reload mismatch: %v", err)
	}

	stA, err := storage.Open(ctx, dirA, nodeAID, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stA.Close() })
	stB, err := storage.Open(ctx, dirB, nodeBID, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stB.Close() })

	srvA := NewServer(idA, "Node-A", stA, nil)

	// While stopped (remote access off), issuing a pairing code must fail.
	if _, err := srvA.IssuePairingInvite(5 * time.Minute); err == nil {
		t.Fatal("expected IssuePairingInvite to fail while server is stopped")
	}

	if err := srvA.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srvA.Stop(context.Background()) })

	// 1. Unpaired Node B cannot ping Node A (403).
	if _, err := PingPeer(ctx, idB, storage.PairedPeer{
		NodeID: nodeAID, Address: srvA.Addr(), CertSHA256: idA.CertSHA256,
	}); err == nil {
		t.Fatal("unpaired peer unexpectedly passed PingPeer")
	}

	// 2. Wrong fingerprint pin must be rejected (MITM protection).
	inv, err := srvA.IssuePairingInvite(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	pAddr, pFP, pCode, ok := ParsePairingURI(inv.URI)
	if !ok || pAddr != srvA.Addr() || pFP != idA.CertSHA256 || pCode != inv.Code {
		t.Fatalf("ParsePairingURI failed: %q -> %q %q %q ok=%v", inv.URI, pAddr, pFP, pCode, ok)
	}
	if _, err := PairWithPeer(ctx, idB, "Node-B", "", srvA.Addr(), inv.Code, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected MITM fingerprint mismatch to be rejected")
	}

	// 3. Brute-force protection: 5 wrong codes invalidate the active invite.
	for i := 0; i < maxPairingFailures; i++ {
		if _, err := PairWithPeer(ctx, idB, "Node-B", "", srvA.Addr(), "000000", idA.CertSHA256); err == nil {
			if inv.Code != "000000" {
				t.Fatal("wrong pairing code unexpectedly accepted")
			}
		}
	}
	if _, err := PairWithPeer(ctx, idB, "Node-B", "", srvA.Addr(), inv.Code, idA.CertSHA256); err == nil {
		t.Fatal("invite should have been invalidated after max failures")
	}

	// 4. Fresh invite pairs mutually over TLS 1.3 and persists in both stores.
	inv2, err := srvA.IssuePairingInvite(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	peerAOnB, err := PairWithPeer(ctx, idB, "Node-B", "", srvA.Addr(), inv2.Code, idA.CertSHA256)
	if err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}
	if err := stB.UpsertPairedPeer(ctx, peerAOnB); err != nil {
		t.Fatal(err)
	}

	// Reusing the single-use code must fail immediately.
	if _, err := PairWithPeer(ctx, idB, "Node-B", "", srvA.Addr(), inv2.Code, idA.CertSHA256); err == nil {
		t.Fatal("single-use pairing code was accepted twice")
	}

	// 5. Authenticated mTLS Ping succeeds.
	if _, err := PingPeer(ctx, idB, peerAOnB); err != nil {
		t.Fatalf("PingPeer after pairing: %v", err)
	}

	// 6. Revoking Node B on Node A immediately blocks subsequent mTLS requests with 403!
	if err := stA.RemovePairedPeer(ctx, nodeBID); err != nil {
		t.Fatal(err)
	}
	if _, err := PingPeer(ctx, idB, peerAOnB); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected 403 after revocation, got err=%v", err)
	}
}

// TestCrossOSTwoNodeMTLS is an opt-in live two-process harness (invoked only
// when MOMO_CROSS_OS_ROLE=server|client is set) used to verify real mTLS 1.3
// pairing, ping, and revocation between Windows 11 ARM64 and WSL2 Debian ARM64.
func TestCrossOSTwoNodeMTLS(t *testing.T) {
	role := os.Getenv("MOMO_CROSS_OS_ROLE")
	if role == "" {
		t.Skip("set MOMO_CROSS_OS_ROLE=server|client for live cross-OS two-node run")
	}
	ctx := context.Background()
	nid := identity.NewNodeID()
	dir := t.TempDir()
	id, err := LoadOrCreateIdentity(dir, nid)
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.Open(ctx, dir, nid, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if role == "server" {
		srv := NewServer(id, "WSL2-Node", st, nil)
		if err := srv.Start("0.0.0.0:0"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = srv.Stop(context.Background()) })
		inv, err := srv.IssuePairingInvite(2 * time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("READY %s %s %s\n", srv.Addr(), inv.Code, inv.CertSHA256)
		deadline := time.Now().Add(15 * time.Second)
		var peerID identity.NodeID
		for time.Now().Before(deadline) {
			list, _ := st.ListPairedPeers(ctx)
			if len(list) > 0 {
				peerID = list[0].NodeID
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if peerID == "" {
			t.Fatal("server timed out waiting for cross-OS peer")
		}
		time.Sleep(1500 * time.Millisecond)
		if err := st.RemovePairedPeer(ctx, peerID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		return
	}

	addr := os.Getenv("MOMO_CROSS_OS_ADDR")
	code := os.Getenv("MOMO_CROSS_OS_CODE")
	fp := os.Getenv("MOMO_CROSS_OS_FP")
	rec, err := PairWithPeer(ctx, id, "Win11-Node", "", addr, code, fp)
	if err != nil {
		t.Fatalf("cross-OS PairWithPeer: %v", err)
	}
	rtt, err := PingPeer(ctx, id, rec)
	if err != nil {
		t.Fatalf("cross-OS PingPeer: %v", err)
	}
	t.Logf("CROSS_OS_PAIRED_AND_PINGED rtt=%dms remotePlatform=%s", rtt, rec.Platform)
	time.Sleep(2 * time.Second)
	if _, err := PingPeer(ctx, id, rec); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected 403 after cross-OS revocation, got %v", err)
	}
	t.Log("CROSS_OS_403_AFTER_REVOKE_OK")
}
