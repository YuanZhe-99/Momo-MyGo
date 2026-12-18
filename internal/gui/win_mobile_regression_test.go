package gui

import (
	"context"
	"runtime"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestWindowsAndMobileCrossPlatformRegressions(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	// 1. Platform-aware shortcut labels in Command Palette.
	if got := cmdShortcutForOS("darwin", true, "B"); got != "⌘⇧B" {
		t.Fatalf("darwin shift shortcut = %q, want ⌘⇧B", got)
	}
	if got := cmdShortcutForOS("windows", true, "B"); got != "Ctrl+Shift+B" {
		t.Fatalf("windows shift shortcut = %q, want Ctrl+Shift+B", got)
	}
	if got := cmdShortcutForOS("linux", false, ","); got != "Ctrl+," {
		t.Fatalf("linux shortcut = %q, want Ctrl+,", got)
	}

	// 2. Command Palette overlay renders platform-appropriate hints and closes via Escape.
	a, _ := newTestApp(t, true)
	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	a.paletteOpen = true
	a.paletteQuery.Set("MOMO")
	a.runPaletteSearch()
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").PaletteQuickActions()) {
		t.Fatal("Command Palette missing quick actions header")
	}
	if runtime.GOOS != "darwin" && !tt.HasText("Ctrl+Shift+B") {
		t.Fatal("Command Palette should render Ctrl+Shift+B on non-darwin platforms")
	}
	if runtime.GOOS != "darwin" && tt.HasText("⌘⇧B") {
		t.Fatal("Command Palette leaked macOS ⌘ glyph on non-darwin platform")
	}
	shoot(t, tt, "palette-en-light")

	// 3. Library list mode & bulk action bar render cleanly on desktop.
	a.paletteOpen = false
	a.page = pageLibrary
	a.libraryGrid = false
	if len(a.catalogPage.Items) > 0 {
		a.librarySelected = map[identity.MediaID]bool{a.catalogPage.Items[0].MediaID: true}
	}
	a.changed()
	tt.Frame()
	shoot(t, tt, "library-list-bulk-en-light")

	// 4. Desktop frameless Settings scrim and App Lock expose caption controls on Windows/Linux.
	if ownWindowButtons {
		a.settingsOpen = true
		a.changed()
		tt.Frame()
		if _, ok := tt.Find(L.In("en").WindowMinimize()); !ok {
			t.Fatal("Settings overlay missing WindowMinimize caption control on Windows/Linux")
		}
		a.settingsOpen = false
		a.locked = true
		a.changed()
		tt.Frame()
		if _, ok := tt.Find(L.In("en").WindowMinimize()); !ok {
			t.Fatal("App Lock overlay missing WindowMinimize caption control on Windows/Linux")
		}
		shoot(t, tt, "w10-applock-win-chrome-en")
		a.locked = false
	}

	// 5. routeDeepLink opens Manual/URI tab on desktop and mobile pair form on mobile.
	uri := "momo://pair?addr=127.0.0.1:44444&code=123456&fp=abc"
	a.routeDeepLink(uri)
	if a.page != pageNodes || !a.pairOpen || a.pairTab != 2 || a.pairJoinAddr.Peek() != uri {
		t.Fatalf("desktop routeDeepLink state mismatch: page=%v open=%v tab=%d addr=%q", a.page, a.pairOpen, a.pairTab, a.pairJoinAddr.Peek())
	}

	// 6. Mobile deep link routing & stale peerPerms pruning + background lock guard.
	am, _ := newTestApp(t, false)
	ms := am.ensureMobile()
	ms.peerPerms["stale-node"] = peer.PeerSelfPermissions{CanSyncUserdata: true}
	ms.playing = true
	ms.detailOpen = true
	am.routeDeepLink(uri)
	if ms.tab != mobTabNodes || !ms.pairOpen || ms.detailOpen || ms.playing || am.pairJoinAddr.Peek() != uri {
		t.Fatalf("mobile routeDeepLink state mismatch: tab=%d pairOpen=%v detail=%v playing=%v addr=%q", ms.tab, ms.pairOpen, ms.detailOpen, ms.playing, am.pairJoinAddr.Peek())
	}
	am.mobileRefreshPeerPerms()
	if _, exists := ms.peerPerms["stale-node"]; exists {
		t.Fatal("mobileRefreshPeerPerms did not prune unpaired stale-node entry")
	}
	if err := am.prefs.Lock.SetPIN("246810"); err != nil {
		t.Fatal(err)
	}
	am.prefs.Lock.Enabled = true
	am.onMobileBackground()
	if !am.locked {
		t.Fatal("onMobileBackground did not engage configured App Lock")
	}

	// 7. Mobile Nodes renders an explicit Sync user data toggle per paired peer (P0-1 symmetric opt-in)
	// and mobile detail filters playback sources strictly to the active edition.
	am2, mobNode := newTestApp(t, true)
	am2.ensureMobile()
	am2.mobile.tab = mobTabNodes
	if err := mobNode.Store().UpsertPairedPeer(context.Background(), storage.PairedPeer{
		NodeID: "peer-win-1", DisplayName: "Studio-PC", Platform: "windows/arm64", Online: true,
	}); err != nil {
		t.Fatal(err)
	}
	am2.Refresh()
	ttm := ui.NewTester(am2.MobileView, 390, 844)
	ttm.SetLocale("en")
	ttm.Frame()
	if !ttm.HasText(L.In("en").NodesPermUserdata()) {
		t.Fatal("mobile Devices card missing Sync personal data opt-in switch")
	}
	if ttm.HasText("windows/arm64") || !ttm.HasText(L.In("en").PlatformWindows()) {
		t.Fatalf("mobile Devices card should display localized Windows platform label; texts=%v", ttm.Texts())
	}
	mustClick(t, ttm, L.In("en").NodesPermUserdata())
	ttm.Frame()
	ov, err := mobNode.ListPeers(context.Background())
	if err != nil || len(ov.Paired) != 1 || !ov.Paired[0].CanSyncUserdata {
		t.Fatalf("toggling mobile Sync user data did not persist CanSyncUserdata=true: err=%v paired=%+v", err, ov.Paired)
	}

	// Landscape phone width renders multi-column grid cleanly.
	am2.selectMobileTab(mobTabLibrary)
	ttLand := ui.NewTester(am2.MobileView, 844, 390)
	ttLand.SetLocale("en")
	ttLand.Frame()
	if !ttLand.HasText("MOMO-104") || !ttLand.HasText("SORA-042") {
		t.Fatal("landscape mobile library missing expected works")
	}

	// Multi-edition detail filters ms.sources strictly to activeEdID.
	if len(am2.catalogPage.Items) > 0 {
		wID := am2.catalogPage.Items[0].MediaID
		am2.openMobileWork(wID)
		ttm.Frame()
		edA := am2.selectedEd
		am2.mobile.sources = []resolver.Candidate{
			{NodeID: "n1", NodeName: "Node-A", MediaID: wID, EditionID: edA, FileID: "fa", Mode: resolver.ModeDirectPlay, VideoCodec: "h264"},
			{NodeID: "n2", NodeName: "Node-OtherCut", MediaID: wID, EditionID: "ed-other-cut", FileID: "fb", Mode: resolver.ModeDirectPlay, VideoCodec: "hevc"},
		}
		am2.changed()
		ttm.Frame()
		if !ttm.HasText("Node-A") {
			t.Fatal("mobile detail missing source matching active edition")
		}
		if ttm.HasText("Node-OtherCut") {
			t.Fatal("mobile detail leaked playback source from a different edition")
		}
	}
}
