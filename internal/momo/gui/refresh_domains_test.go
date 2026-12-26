package gui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestNetworkDisplayReplacesOverlay verifies that an empty overlay removes
// obsolete discoveries while retaining the independent LAN observation.
func TestNetworkDisplayReplacesOverlay(t *testing.T) {
	lan := peer.DiscoveredPeer{NodeID: identity.NewNodeID(), Source: peer.DiscoverySourceLAN}
	overlay := peer.DiscoveredPeer{NodeID: identity.NewNodeID(), Source: peer.DiscoverySourceAssistant}
	base := core.PeerOverview{Discovered: []peer.DiscoveredPeer{lan}}
	shown := networkDisplay(base, peer.NetworkStatus{DiscoveredByNetwork: map[string][]peer.DiscoveredPeer{"sample": {overlay}}}, "")
	if len(shown.Discovered) != 2 || len(shown.Network.DiscoveredByNetwork) != 1 {
		t.Fatal("network views disagree")
	}
	removed := networkDisplay(shown, peer.NetworkStatus{}, "")
	if len(removed.Discovered) != 1 || removed.Discovered[0].NodeID != lan.NodeID || len(shown.Discovered) != 2 {
		t.Fatal("overlay withdrawal changed unrelated observations")
	}
}

// TestThroughputRequestTracksTransfers verifies that a listener alone cannot
// acquire the request and repeated progress cannot leak a reference.
func TestThroughputRequestTracksTransfers(t *testing.T) {
	n, err := core.Open(t.Context(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	a := New(n, "", t.TempDir())
	defer a.Stop()
	a.SetDesktopRuntime(true)
	if !a.hasDesktopRuntime() {
		t.Skip("desktop throughput requests only")
	}
	acquires, releases := 0, 0
	a.keepRunningFn = func(string) func() { acquires++; return func() { releases++ } }
	a.peerOverview.RemoteAccessEnabled = true
	a.syncKeepRunning()
	if acquires != 0 {
		t.Fatal("listener acquired throughput request")
	}
	retained := []peersync.TransferProgress{{Direction: peersync.TransferDirectionSend, Phase: peersync.TransferPhaseTransferring, PendingBytes: 1}}
	a.applySyncTransfersQuiet(retained)
	if acquires != 0 {
		t.Fatal("retained progress acquired throughput request")
	}
	a.setTransferRunning(true)
	a.setTransferRunning(true)
	a.applySyncTransfersQuiet(retained)
	if acquires != 1 || releases != 1 {
		t.Fatal("request survived transfer cleanup until display expiry")
	}
	a.screenLocked = true
	a.setTransferRunning(true)
	a.screenLocked = false
	a.syncKeepRunning()
	a.applySyncTransfersQuiet(nil)
	a.applySyncTransfersQuiet(nil)
	if acquires != 1 || releases != 1 {
		t.Fatalf("requests %d releases %d", acquires, releases)
	}
}

// TestDisplayDemandCancelsLastSurface exercises tray, detached playback and resume.
func TestDisplayDemandCancelsLastSurface(t *testing.T) {
	n, err := core.OpenWithForeground(t.Context(), t.TempDir(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	a := New(n, "", t.TempDir())
	defer a.Stop()
	a.SetDesktopRuntime(true)
	main, closeMain := a.demand.Attach(a.ctx, false)
	player, closePlayer := a.demand.Attach(a.ctx, false)
	defer closeMain()
	if n.BackgroundWorkAllowed() {
		t.Fatal("tray-only startup started routine work")
	}
	main(true)
	ctx, cancel, ok := n.BackgroundWorkContext(context.Background())
	defer cancel()
	if !ok {
		t.Fatal("shown window denied")
	}
	player(true)
	main(false)
	if !n.BackgroundWorkAllowed() {
		t.Fatal("detached player lost its foreground lifetime")
	}
	closePlayer()
	if n.BackgroundWorkAllowed() {
		t.Fatal("last close left node active")
	}
	main(true)
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("old work survived resume")
	}
	if !n.BackgroundWorkAllowed() {
		t.Fatal("restore failed")
	}
}

// TestPeerSnapshotFailureIsNotRemoval protects the selection and its library scope.
func TestPeerSnapshotFailureIsNotRemoval(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.peerOverview.Paired = []storage.PairedPeer{{NodeID: "sample"}}
	a.selectedPeer, a.libraryNodeID = "sample", "sample"
	a.applyPeerOverview(core.PeerOverview{}, errors.New("unavailable"))
	if a.selectedPeer == "" || a.libraryNodeID == "" || len(a.peerOverview.Paired) != 1 {
		t.Fatal("read failure treated as removal")
	}
	a.applyPeerOverview(core.PeerOverview{}, nil)
	if a.selectedPeer != "" || a.libraryNodeID != "" {
		t.Fatal("authoritative removal ignored")
	}
}

// TestHiddenRefreshDoesNotStartWorkers covers explicit and subscriber entry points.
func TestHiddenRefreshDoesNotStartWorkers(t *testing.T) {
	n, err := core.OpenWithForeground(t.Context(), t.TempDir(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	a := New(n, "", t.TempDir())
	defer a.Stop()
	a.async = func(func()) { t.Fatal("hidden work admitted") }
	a.Refresh()
	a.requestSubscriberRefresh()
	a.refreshDiscoveryAsync()
}

// TestCanceledDisplayCannotClearSelection queues a successful but obsolete empty read.
func TestCanceledDisplayCannotClearSelection(t *testing.T) {
	n, err := core.Open(t.Context(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	a := New(n, "", t.TempDir())
	defer a.Stop()
	var queue []func()
	a.async = func(fn func()) { fn() }
	a.later = func(fn func()) { queue = append(queue, fn) }
	a.refreshNow(loadPeers)
	if len(queue) == 0 {
		t.Fatal("missing display result")
	}
	a.cancelRefresh()
	a.selectedPeer = "sample"
	for _, fn := range queue {
		fn()
	}
	if a.selectedPeer == "" {
		t.Fatal("old snapshot overwrote new selection")
	}
}

// TestIdleNotificationsPreservePage checks that a burst without catalog changes
// does not query or replace an unrelated list, catalog, or selected detail.
func TestIdleNotificationsPreservePage(t *testing.T) {
	n, err := core.Open(t.Context(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	a := New(n, "", t.TempDir())
	defer a.Stop()
	a.async = func(fn func()) { fn() }
	a.later = func(fn func()) { fn() }
	a.page = pageNodes
	a.catalogPage.Total = 9
	a.customLists = []storage.CustomList{{ItemCount: 4}}
	detail := &core.WorkDetail{}
	a.workDetail = detail
	a.requestSubscriberRefresh()
	if a.catalogPage.Total != 9 || len(a.customLists) != 1 || a.workDetail != detail {
		t.Fatal("unrelated data replaced")
	}
}

// TestVisibleDomains excludes hidden work details, history and backup from device updates.
func TestVisibleDomains(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.page = pageNodes
	a.selectedWork = "sample"
	if got := a.visibleDomains(); got&loadPeers == 0 || got&(loadCatalog|loadHistory|loadDetail|loadBackup) != 0 {
		t.Fatalf("device domains %b", got)
	}
	a.page = pageWorkDetail
	if a.visibleDomains()&loadDetail == 0 {
		t.Fatal("visible detail excluded")
	}
}
