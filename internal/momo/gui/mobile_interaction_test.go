package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestMobileLibraryTouch checks that real finger drags over clickable content reach the two scrollers.
func TestMobileLibraryTouch(t *testing.T) {
	for _, size := range [][2]float32{{360, 740}, {900, 720}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			for i := range 16 {
				a.catalogPage.Items = append(a.catalogPage.Items, core.CatalogSummary{MediaID: identity.NewLocalMediaID(), Code: fmt.Sprintf("SYN-%03d", i+1), LocalAvailable: true})
			}
			for i := range 5 {
				a.peerOverview.Paired = append(a.peerOverview.Paired, storage.PairedPeer{NodeID: identity.NodeID(fmt.Sprint(i)), DisplayName: fmt.Sprintf("Synthetic PC %d", i)})
			}
			tt := ui.NewTester(a.MobileView, size[0], size[1])
			tt.Frame()
			scrolls := a.getManageState().scrolls
			drag := func(label string, dx, dy float32) {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing touch target %s", label)
				}
				p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
				tt.FingerDown(p)
				for i := 0; i < 4 && (dx != 0 || dy != 0); i++ {
					p.X += dx / 4
					p.Y += dy / 4
					tt.FingerMove(p)
				}
				tt.Advance(120 * time.Millisecond)
				tt.FingerUp(p)
				tt.Frame()
			}
			drag("Synthetic PC 0", -100, 0)
			if x := scrolls["mob-chips"].X(); x < 50 || a.libraryNodeID != "" {
				t.Errorf("filter drag moved %v, selected %q", x, a.libraryNodeID)
			}
			drag("SYN-003", 0, -180)
			if y := scrolls["mob-lib-scroll"].Y(); y < 100 || a.selectedWork != "" {
				t.Fatalf("poster drag moved %v, selected %q", y, a.selectedWork)
			}
			mid := a.catalogPage.Items[2].MediaID
			drag("SYN-003", 0, 0)
			if a.selectedWork != mid {
				t.Fatal("tap after scrolling did not open the work")
			}
		})
	}
}

func mustClick(t *testing.T, tt *ui.Tester, k string) {
	t.Helper()
	if err := tt.Click(k); err != nil {
		t.Fatalf("Click(%q): %v (texts=%v)", k, err, tt.Texts())
	}
}

func TestMobileRealInteractivePairSyncFilterPagingAndSettings(t *testing.T) {
	ctx := context.Background()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	clock := func() time.Time { return time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC) }
	pcDir := t.TempDir()
	pcCfg, err := config.LoadOrCreate(pcDir)
	if err != nil {
		t.Fatal(err)
	}
	// Use a long deterministic hostname to guard against overflowing the 390dp
	// phone filter chip row and pushing the AV1 filter chip off-screen.
	pcCfg.DisplayName = "Mac-1765998765432-LongRunner.local"
	if err := config.Save(pcDir, pcCfg); err != nil {
		t.Fatal(err)
	}
	pc, err := core.Open(ctx, pcDir, clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	root := t.TempDir()
	lib, err := pc.CreateLibrary(ctx, core.CreateLibraryInput{Name: "PC-Main", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	// Seed 26 works (1 AV1, 25 H.264) to exercise >24 pagination + AV1 filter + real titles.
	for i := 1; i <= 26; i++ {
		code := fmt.Sprintf("MOB-%03d", i)
		codec := "h264"
		if i == 1 {
			codec = "av1"
		}
		fn := code + ".mp4"
		_ = os.WriteFile(filepath.Join(root, fn), []byte("synthetic-"+code), 0o600)
		_, _, _, err := pc.RegisterWork(ctx, core.RegisterWorkInput{
			LibraryID: lib.LibraryID, RawCode: fn, Title: fmt.Sprintf("Mobile Title %02d", i),
			RootPath: root, RelPath: fn, VideoCodec: codec, Container: "mp4", DurationMs: int64(i) * 60_000,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := pc.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := pc.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Open empty Android app node (0 libraries, 0 peers).
	mobNode, err := core.Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mobNode.Close() })
	a := New(mobNode, "", t.TempDir())
	a.async = func(fn func()) { fn() }
	a.later = func(fn func()) { fn(); a.changed() }
	t.Cleanup(func() { a.Stop() })

	tt := ui.NewTester(a.MobileView, 390, 844)
	defer tt.Close()
	tt.SetLocale("en")
	tt.Frame()

	// 1. Empty state shows first-run welcome card.
	if !tt.HasText(L.In("en").MobPairWelcome()) {
		t.Fatal("expected first-run welcome prompt on unpaired mobile client")
	}
	shoot(t, tt, "m00-phone-welcome-en")

	// 2. Open Devices from Me and check the unpaired state and pairing form.
	mustClick(t, tt, L.In("en").NavFlowMe())
	tt.Frame()
	mustClick(t, tt, L.In("en").NavDevices())
	tt.Frame()
	if info, ok := tt.AccessNamed(L.In("en").SyncNowBtn()); !ok || !info.Disabled {
		t.Fatalf("Sync now should be disabled with 0 paired devices: ok=%v disabled=%v", ok, info.Disabled)
	}
	if tt.HasExactText(L.In("en").PairJoinBtn()) {
		t.Fatal("pair form should be closed initially")
	}
	mustClick(t, tt, L.In("en").MobScanQRPair())
	tt.Frame()
	if !tt.HasExactText(L.In("en").PairJoinBtn()) {
		t.Fatalf("clicking Pair did not open form immediately without switching tabs (pairOpen=%v texts=%v)", a.mobile.pairOpen, tt.Texts())
	}
	shoot(t, tt, "m01-phone-nodes-pair-en")

	// 3. Submit real pairing URI and grant Browse+Play (NOT Edit) on PC.
	a.pairJoinAddr.Set(inv.URI)
	mustClick(t, tt, L.In("en").PairJoinBtn())
	tt.Frame()
	if tt.HasExactText(L.In("en").PairJoinBtn()) {
		t.Fatalf("pair form stayed open after join; err=%q", a.pairErr)
	}
	if len(a.peerOverview.Paired) != 1 || tt.HasText(L.In("en").NodesNoPeers()) {
		t.Fatalf("paired PC did not appear after pairing: %+v", a.peerOverview.Paired)
	}

	if err := pc.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: mobNode.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true, CanEdit: false,
	}); err != nil {
		t.Fatal(err)
	}
	mustClick(t, tt, L.In("en").SyncNowBtn())
	tt.Frame()

	// 4. Switch to Library -> must render 24 items (NOT empty state!) + Load more button for 26 total.
	mustClick(t, tt, L.In("en").NavLibrary())
	tt.Frame()
	if tt.HasText(L.In("en").LibraryEmpty()) || len(a.catalogPage.Items) != 24 || a.catalogPage.Total != 26 {
		t.Fatalf("expected 24/26 synced items, got %d/%d with recovery %+v", len(a.catalogPage.Items), a.catalogPage.Total, mobNode.CatalogRecovery())
	}
	if !tt.HasText(L.In("en").MobLoadMore()) {
		t.Fatal("expected pagination next/Load more button for 26 items")
	}

	// 5. Advance to page 2 -> remaining 2 items.
	a.libraryPageNum = 2
	a.changed()
	a.Refresh()
	tt.Frame()
	if a.libraryPageNum != 2 || len(a.catalogPage.Items) != 2 {
		t.Fatalf("page 2 expected 2 items, got page=%d len=%d", a.libraryPageNum, len(a.catalogPage.Items))
	}

	// 6. Back to page 1, switch to AV1 filter -> must narrow to MOB-001 (1 item).
	a.libraryPageNum = 1
	a.changed()
	a.Refresh()
	tt.Frame()
	mustClick(t, tt, L.In("en").MobAV1Filter())
	tt.Frame()
	if len(a.catalogPage.Items) != 1 || a.catalogPage.Items[0].Code != "MOB-001" {
		t.Fatalf("AV1 filter expected only MOB-001, got %+v", a.catalogPage.Items)
	}
	// Reset filter to All nodes.
	mustClick(t, tt, L.In("en").MobAllNodes())
	tt.Frame()

	// 7. Open work 1, favorite it, check switching to work 2 resets selectedEd, and verify remote Fetch shows Not granted.
	w1 := a.catalogPage.Items[0].MediaID
	w2 := a.catalogPage.Items[1].MediaID
	a.openMobileWork(w1)
	tt.Frame()
	if tt.HasText("direct_play") {
		t.Fatal("work detail leaked internal delivery mode enum direct_play")
	}
	ed1 := a.selectedEd
	mustClick(t, tt, L.In("en").MobToggleFavorite())
	tt.Frame()
	// Remote Fetch must be genuinely disabled (CanEdit=false) and ignore clicks.
	if r, ok := tt.Find(L.In("en").MobTriggerAV1()); ok && r.X+r.W > 390 {
		t.Fatalf("remote action button overflowed 390dp phone width: %+v", r)
	}
	if info, ok := tt.AccessNamed(L.In("en").MobTriggerFetch()); !ok || !info.Disabled {
		t.Fatalf("expected unauthorized Fetch tile to be Disabled=true, got ok=%v disabled=%v", ok, info.Disabled)
	}
	if info, ok := tt.AccessNamed(L.In("en").NavSync()); !ok || !info.Disabled {
		t.Fatalf("expected unauthorized Sync tile to be Disabled=true, got ok=%v disabled=%v", ok, info.Disabled)
	}
	_ = tt.Click(L.In("en").MobTriggerFetch())
	tt.Frame()
	if a.mobile.notice != "" {
		t.Fatalf("disabled Fetch tile should not fire a remote trigger or notice, got %q", a.mobile.notice)
	}
	a.openMobileWork(w2)
	tt.Frame()
	if a.selectedEd == ed1 && ed1 != "" {
		t.Fatal("switching works did not reset selectedEd")
	}

	// 8. Favorites tab shows real work title (NOT empty/star-only).
	mustClick(t, tt, L.In("en").ActionBack())
	tt.Frame()
	mustClick(t, tt, L.In("en").NavFavorites())
	tt.Frame()
	wantTitle := a.lookupTitle(w1)
	if !tt.HasText(wantTitle) {
		t.Fatalf("favorites tab missing real title %q", wantTitle)
	}

	// 9. Mobile Settings MUST NOT expose desktop-only sidebar layout or login autostart.
	mustClick(t, tt, L.In("en").NavFlowMe())
	tt.Frame()
	if tt.HasText(L.In("en").SettingsNavLayout()) || tt.HasText(L.In("en").SettingsPlayerWindow()) || tt.HasText(L.In("en").SettingsAutostart()) {
		t.Fatal("mobile settings leaked desktop-only controls (sidebar, detached window, or autostart)")
	}
	mustClick(t, tt, L.SettingsPrivacy())
	tt.Frame()
	if !tt.HasText(L.SettingsAppLock()) {
		t.Fatal("missing App Lock")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	mustClick(t, tt, L.MobOfflineDownloads())
	tt.Frame()
	if !tt.HasText(L.MobTapToClear()) {
		t.Fatal("missing offline controls")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	mustClick(t, tt, L.SettingsDiagnostics())
	tt.Frame()
	if !tt.HasText(L.SettingsExportDiag()) {
		t.Fatal("missing diagnostics export")
	}

}

func TestMobileDockHidesOnKeyboardAndStaysAtBottom(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	a.Refresh()
	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.SetInsets(48, 0, 24, 0)
	tt.Frame()

	// Dock must stay anchored near the bottom (above 24dp gesture bar), never double-padded near top/middle.
	rNodes, ok := tt.Find(L.In("en").NavFlowMe())
	if !ok {
		t.Fatalf("expected floating dock when keyboard is hidden; texts=%v", tt.Texts())
	}
	if rNodes.Y < 700 || rNodes.Y+rNodes.H > 820 {
		t.Fatalf("floating dock misplaced with 24dp bottom inset on 844dp screen: %+v", rNodes)
	}

	// Open Devices and the pair form, then simulate a 350dp Android IME keyboard.
	mustClick(t, tt, L.In("en").NavFlowMe())
	tt.Frame()
	mustClick(t, tt, L.In("en").NavDevices())
	tt.Frame()
	mustClick(t, tt, L.In("en").MobScanQRPair())
	tt.Frame()
	for _, bottom := range []float32{119, 120, 121} {
		tt.SetInsets(48, 0, bottom, 0)
		tt.Frame()
		_, shown := tt.Find(L.In("en").NavFlowMe())
		if shown != (bottom < 120) {
			t.Fatalf("dock visibility at %v = %v", bottom, shown)
		}
	}
	tt.SetInsets(48, 0, 350, 0)
	tt.Frame()

	// Floating dock must hide completely when IME inset exceeds mobileKeyboardThreshold,
	// and the pair form must remain visible without being crushed to a sliver.
	if _, stillShown := tt.Find(L.In("en").NavFlowMe()); stillShown {
		t.Fatal("floating dock remained visible while software keyboard (350dp) was open")
	}
	rJoin, ok := tt.Find(L.In("en").PairJoinBtn())
	if !ok || rJoin.H < 30 {
		t.Fatalf("pair submit button missing or crushed when keyboard is open: ok=%v rect=%+v", ok, rJoin)
	}
	shoot(t, tt, "m01-phone-nodes-ime-en")

	// Dismiss keyboard -> dock returns to the bottom.
	tt.SetInsets(48, 0, 24, 0)
	tt.Frame()
	rBack, ok := tt.Find(L.In("en").NavFlowMe())
	if !ok || rBack.Y < 700 {
		t.Fatalf("floating dock did not return to bottom after keyboard closed: ok=%v rect=%+v", ok, rBack)
	}
}
