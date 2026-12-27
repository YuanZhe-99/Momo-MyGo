package gui

import (
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
)

// TestInviteViewLifetime verifies expiration, port replacement and a late withdrawal after reissue.
func TestInviteViewLifetime(t *testing.T) {
	a, n := newTestApp(t, false)
	if err := n.PeerServer().Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 16)
	a.later = func(fn func()) { posted <- fn }
	defer a.clearInvite()
	issue := func(ttl time.Duration) *peer.PairingInvite {
		t.Helper()
		inv, err := n.PeerServer().IssuePairingInvite(ttl)
		if err != nil {
			t.Fatal(err)
		}
		a.pairInvite = &inv
		a.ensurePairQR()
		a.watchInvite(&inv)
		if a.pairQRBmp == nil || a.pairQRURI == "" {
			t.Fatal("missing invite bitmap")
		}
		return &inv
	}
	next := func() func() {
		t.Helper()
		select {
		case fn := <-posted:
			return fn
		case <-time.After(2 * time.Second):
			t.Fatal("missing withdrawal")
			return nil
		}
	}
	issue(time.Millisecond)
	next()()
	if a.currentInvite() || a.pairQRURI != "" || a.pairQRBmp != nil {
		t.Fatal("expired invitation retained")
	}
	issue(time.Minute)
	n.PeerServer().InvalidateInvite()
	late := next()
	fresh := issue(time.Minute)
	late()
	if !a.currentInvite() || a.pairQRURI != fresh.URI {
		t.Fatal("late withdrawal removed new invitation")
	}
	if err := n.PeerServer().Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := n.PeerServer().Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	next()()
	if a.currentInvite() || a.pairQRURI != "" || a.pairQRBmp != nil {
		t.Fatal("old listener invitation retained")
	}
}

// TestSelectedPairTarget keeps network and certificate evidence together across both forms.
func TestSelectedPairTarget(t *testing.T) {
	a, _ := newTestApp(t, true)
	card := peer.DiscoveredPeer{NodeID: identity.NewNodeID(), MyGoNodeID: "1122334455667788", NetworkID: "home", PeerAddr: "10.1.2.3:5678", CertSHA256: strings.Repeat("a", 64), Source: peer.DiscoverySourceAssistant}
	for _, mobile := range []bool{false, true} {
		a.pairFromDiscoveredPeer(card, mobile)
		sel := a.getSettingsState().target
		if sel == nil || sel.intent.NetworkID != card.NetworkID || sel.intent.NodeID != card.NodeID || sel.intent.CertSHA256 != card.CertSHA256 || sel.intent.Addresses[0] != card.PeerAddr {
			t.Fatal("lost card evidence")
		}
		a.pairJoinAddr.Set("other.example:1234")
		a.pairTargetEdited()
		if a.getSettingsState().target != nil {
			t.Fatal("stale constraints after edit")
		}
	}
}

// TestPairPreviewRequiresConfirmation exercises the real pinned handshake without spending the code on preview.
func TestPairPreviewRequiresConfirmation(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		a, _, drain := testAppWithDispatch(t, false, true)
		remote, err := core.Open(t.Context(), t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = remote.Close() })
		if err = remote.SetRemoteAccess(t.Context(), true, "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		inv, err := remote.CreatePairingInvite(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		card := peer.DiscoveredPeer{NodeID: remote.Config().NodeID, MyGoNodeID: inv.MyGoNodeID, PeerAddr: remote.PeerListenAddr(), CertSHA256: inv.CertSHA256, Source: peer.DiscoverySourceLAN}
		a.pairFromDiscoveredPeer(card, mobile)
		a.pairJoinCode.Set(inv.Code)
		a.submitPair(mobile)
		a.submitPair(mobile)
		drain()
		target := a.getSettingsState().target
		if target == nil || !target.verified || !remote.PeerServer().InviteActive(inv) || !strings.Contains(a.pairEvidence(), string(card.NodeID)) {
			t.Fatalf("preview failed: %s", a.pairErr)
		}
		a.submitPair(mobile)
		drain()
		if remote.PeerServer().InviteActive(inv) || a.getSettingsState().target != nil || a.pairErr != "" {
			t.Fatalf("confirmation failed: %s", a.pairErr)
		}
		if !mobile {
			w := ui.NewTester(a.pairModalOverlay, 900, 680)
			w.Frame()
			if !w.HasExactText(L.PairDone()) || w.HasExactText(L.PairJoinBtn()) {
				w.Close()
				t.Fatal("successful pair did not transition to Done")
			}
			w.Close()
		}
	}
}
