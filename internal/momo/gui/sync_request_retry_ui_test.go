package gui

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestSyncRequestFailedRetryAndCancelUI(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, nodeA := newTestApp(t, false)
	// Unsubscribe background node events before real two-node pairing so
	// syncNewPeerAsync's goroutine never mutates MyGo's single-threaded
	// reactive graph concurrently with ui.NewTester.
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	if a.unsubSyncProg != nil {
		a.unsubSyncProg()
		a.unsubSyncProg = nil
	}
	nodeB, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatalf("core.Open(B): %v", err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	libA, err := nodeA.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Cinema A", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Cinema B", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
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
	peerBID := nodeB.Config().NodeID

	// Bring B offline so first-attempt sync initiation from Devices fails.
	if err := nodeB.SetRemoteAccess(ctx, false, ""); err != nil {
		t.Fatal(err)
	}

	a.selectedDeviceID = peerBID
	a.page = pageNodes
	a.Refresh()

	tt := ui.NewTester(func() {
		a.region(func() any { return a.rev.Get() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.pal().pane)).Children(func() {
				if a.page == pageBackup {
					a.backupPage()
				} else {
					a.nodesPage()
				}
			})
		})
	}, 1280, 900)
	defer tt.Close()
	tt.SetLocale("en")
	tt.Frame()

	// Initiate Sync from Devices page while peer B is offline using exact accessibility match
	// (distinct from "Sync now" in the header).
	syncBtn, ok := tt.AccessNamed(L.In("en").SyncModeSync())
	if !ok || syncBtn.Bounds.W == 0 {
		t.Fatalf("could not find exact Sync mode button on Devices page; info=%+v texts=%v", syncBtn, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: syncBtn.Bounds.X + syncBtn.Bounds.W/2, Y: syncBtn.Bounds.Y + syncBtn.Bounds.H/2})
	tt.Frame() // dispatches OnClick
	tt.Frame() // paints updated state after RequestPeerLibrarySync + Refresh

	// Failed outgoing request card with Retry and Cancel must appear on Devices.
	for _, want := range []string{
		L.In("en").SyncRequestDeliveryFailed(nodeB.Config().DisplayName),
		L.In("en").SyncRequestDeliveryFailedBadge(),
		L.In("en").SyncRequestRetryBtn(),
		L.In("en").SyncRequestCancelBtn(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Devices page missing failed sync request element %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "devices-failed-sync-request")

	// Also verify Sync page displays the same failed request card with Retry and Cancel.
	a.page = pageBackup
	a.syncSelectedLibID = string(libA.LibraryID)
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncRequestRetryBtn()) || !tt.HasText(L.In("en").SyncRequestCancelBtn()) {
		t.Fatalf("Sync page missing Retry/Cancel for failed request; texts=%v", tt.Texts())
	}
	shoot(t, tt, "sync-failed-sync-request")

	// Bring B back online on a fresh address and update A's stored peer address directly
	// (without triggering ProbePeer's auto-retry) so we exercise the manual Retry button.
	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	bOv, err := nodeB.ListPeers(ctx)
	if err != nil || bOv.PeerListenAddr == "" {
		t.Fatalf("nodeB listen addr: %+v err=%v", bOv, err)
	}
	if _, err := nodeA.Store().SetPeerAddresses(ctx, peerBID, []string{bOv.PeerListenAddr}); err != nil {
		t.Fatal(err)
	}
	a.Refresh()
	tt.Frame()

	// Click Retry -> clears LastError and delivers request to B.
	mustClick(t, tt, L.In("en").SyncRequestRetryBtn())
	tt.Frame()
	tt.Frame()
	if tt.HasText(L.In("en").SyncRequestDeliveryFailedBadge()) {
		t.Fatal("expected Delivery failed badge cleared after clicking Retry")
	}
	if !tt.HasText(L.In("en").SyncRequestWaitingForChoice()) || !tt.HasText(L.In("en").SyncRequestResendBtn()) {
		t.Fatalf("expected Waiting for choice + Resend after Retry; texts=%v", tt.Texts())
	}
	shoot(t, tt, "sync-waiting-sync-request")
	pendingB, err := nodeB.ListSyncLibraryRequests(ctx, storage.SyncRequestStatusPending)
	if err != nil || len(pendingB) != 1 || pendingB[0].SourceLibraryID != libA.LibraryID {
		t.Fatalf("expected delivered pending request on B, got %+v err=%v", pendingB, err)
	}

	// Click Cancel request -> removes card on A and cancels on B.
	mustClick(t, tt, L.In("en").SyncRequestCancelBtn())
	tt.Frame()
	tt.Frame()
	if tt.HasText(L.In("en").SyncRequestWaitingForChoice()) {
		t.Fatal("expected outgoing request card removed after Cancel request")
	}
	pendingB2, err := nodeB.ListSyncLibraryRequests(ctx, storage.SyncRequestStatusPending)
	if err != nil || len(pendingB2) != 0 {
		t.Fatalf("expected 0 pending requests on B after cancel, got %+v err=%v", pendingB2, err)
	}
	_ = filepath.Base(libA.Roots[0])
}
