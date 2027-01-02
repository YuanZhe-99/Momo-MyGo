package gui

import (
	"context"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestMobileAdaptiveShellPhoneFoldableTabletAndLocales(t *testing.T) {
	if isMobileSplitLayout(390, 844, androidhost.Posture{}) {
		t.Fatal("phone 390x844 must not use 2-pane split")
	}
	if !isMobileSplitLayout(860, 760, androidhost.Posture{}) {
		t.Fatal("unfolded foldable 860x760 must use 2-pane split")
	}
	if !isMobileSplitLayout(1280, 800, androidhost.Posture{}) {
		t.Fatal("tablet 1280x800 must use 2-pane split")
	}

	sizes := []struct {
		name string
		w, h float32
	}{
		{"phone", 390, 844},
		{"foldable", 860, 760},
		{"tablet", 1280, 800},
	}
	locales := []string{"en", "zh-Hans", "zh-Hant", "ja"}
	defer i18n.SetLocaleFunc(nil)

	for _, loc := range locales {
		i18n.SetLocaleFunc(func() string { return loc })
		for _, sz := range sizes {
			t.Run(loc+"/"+sz.name, func(t *testing.T) {
				a, _ := newTestApp(t, true)
				a.Refresh()
				ms := a.ensureMobile()
				tt := ui.NewTester(a.MobileView, sz.w, sz.h)
				tt.SetLocale(loc)
				tt.Frame()

				if loc == "en" && sz.name == "foldable" {
					if len(a.catalogPage.Items) > 0 {
						a.selectedWork = a.catalogPage.Items[0].MediaID
						a.Refresh()
						a.changed()
						tt.Frame()
					}
					shoot(t, tt, "m01-foldable-split-en")
				}

				// Switch to Devices tab and verify pairing controls.
				ms.tab = mobTabNodes
				a.changed()
				tt.Frame()
				if !tt.HasText(L.In(loc).MobConnectedNodes()) {
					t.Fatalf("locale=%s size=%s: Devices tab missing %q", loc, sz.name, L.In(loc).MobConnectedNodes())
				}
				if loc == "en" && sz.name == "phone" {
					shoot(t, tt, "m01-phone-nodes-en")
					ms.tab = mobTabSettings
					a.changed()
					tt.Frame()
					shoot(t, tt, "m03-phone-settings-en")
				}
			})
		}
	}
}

func TestMobileLibraryDetailPlayerAndRemoteActions(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.Refresh()
	ms := a.ensureMobile()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.Frame()

	if len(a.catalogPage.Items) == 0 {
		t.Fatal("expected seeded catalog items")
	}
	shoot(t, tt, "m00-phone-library-en")
	// Open work detail on Phone.
	a.openMobileWork(a.catalogPage.Items[0].MediaID)
	tt.Frame()
	if !tt.HasText(L.In("en").MobPlaybackSources()) || !tt.HasText(L.In("en").MobRemoteActions()) {
		t.Fatal("Mobile detail missing Playback sources or Remote PC actions")
	}
	shoot(t, tt, "m02-phone-detail-en")

	// Launch full-screen Mobile Player and verify clean localized icon HUD.
	ms.decoders = []androidhost.DecoderCap{{Codec: "av1", Hardware: true}}
	ms.activeCand = &resolver.Candidate{SourceCanTranscode: true, Mode: resolver.ModeDirectPlay}
	ms.playing = true
	a.changed()
	tt.Frame()
	if tt.HasText("MEDIA3 / EXOPLAYER") {
		t.Fatal("Mobile player leaked hardcoded MEDIA3 / EXOPLAYER branding")
	}
	if tt.HasText("· AV1 HW") {
		t.Fatal("Mobile player leaked hardcoded AV1 HW suffix in delivery badge")
	}
	if !tt.HasText(L.In("en").MobDirectPlay()) {
		t.Fatal("Mobile player missing Direct Play delivery badge")
	}
	if !tt.HasText("1×") || tt.HasExactText("1x") {
		t.Fatalf("Mobile player speed button should use × glyph, texts=%v", tt.Texts())
	}
	for _, lbl := range []string{
		L.In("en").PlayerRewind10(),
		L.In("en").PlayerPlay(),
		L.In("en").PlayerForward10(),
		L.In("en").PlayerQualityAndSource(),
	} {
		if _, ok := tt.Find(lbl); !ok {
			t.Fatalf("Mobile player missing accessible icon control %q (texts=%v)", lbl, tt.Texts())
		}
	}
	// Open compact quality/source menu on demand.
	if tt.HasText(L.In("en").MobLive720p()) {
		t.Fatal("compact quality menu should start collapsed")
	}
	mustClick(t, tt, L.In("en").PlayerQualityAndSource())
	tt.Frame()
	if !tt.HasText(L.In("en").PlayerQuality()) || !tt.HasText(L.In("en").MobLive720p()) {
		t.Fatalf("clicking quality/source button did not open compact menu; texts=%v", tt.Texts())
	}
	shoot(t, tt, "m02-phone-player-en")
}

func TestMobileCodelessCardsNoLocalAndVariedTones(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, false)
	a.catalogPage = core.CatalogSummaryPage{
		Total: 2,
		Size:  24,
		Items: []core.CatalogSummary{
			{MediaID: "m-codeless-1", Code: "", Title: "Harbor Dawn Clip", LocalAvailable: true, EditionCount: 2},
			{MediaID: "m-codeless-2", Code: "", Title: "Mountain Mist Study", LocalAvailable: true, EditionCount: 1},
		},
	}
	a.changed()

	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.Frame()

	if tt.HasText("LOCAL") {
		t.Fatalf("codeless mobile cards must never render LOCAL fallback; texts=%v", tt.Texts())
	}
	if !tt.HasText("Harbor Dawn Clip") || !tt.HasText("Mountain Mist Study") {
		t.Fatalf("codeless mobile cards must display real titles; texts=%v", tt.Texts())
	}
	if tt.HasText("2 ED") {
		t.Fatalf("edition badge must use localized EditionsCount, not 2 ED; texts=%v", tt.Texts())
	}
	if !tt.HasText(L.In("en").EditionsCount(2)) {
		t.Fatalf("missing localized edition badge %q; texts=%v", L.In("en").EditionsCount(2), tt.Texts())
	}

	// Verify poster tones vary across distinct codeless works.
	tones := map[s.Color]bool{}
	for _, id := range []string{"m-a", "m-b", "m-c", "m-d", "m-e", "m-f"} {
		k := posterToneKey(id, "Title "+id, "")
		if strings.EqualFold(k, "LOCAL") {
			t.Fatalf("posterToneKey returned LOCAL for %q", id)
		}
		tones[m3PosterTone(k)] = true
	}
	if len(tones) < 2 {
		t.Fatalf("expected varied poster tones for codeless works, got %d unique tone(s)", len(tones))
	}

	// Privacy blur uses localized PrivacyHiddenTitle, never hardcoded bullets.
	a.prefs.PrivacyBlur = true
	a.changed()
	tt.Frame()
	if tt.HasText("••••••") {
		t.Fatal("privacy blur leaked hardcoded bullet string")
	}
	if !tt.HasText(L.In("en").PrivacyHiddenTitle()) {
		t.Fatalf("privacy blur missing localized hidden title %q", L.In("en").PrivacyHiddenTitle())
	}

	// Codeless WorkDetail top bar displays title (never blank or LOCAL).
	a.prefs.PrivacyBlur = false
	a.selectedWork = "m-codeless-1"
	a.workDetail = &core.WorkDetail{
		Work: identity.Work{MediaID: "m-codeless-1", Code: "", Title: "Harbor Dawn Clip"},
	}
	a.ensureMobile().detailOpen = true
	a.changed()
	tt.Frame()
	if tt.HasText("LOCAL") || !tt.HasText("Harbor Dawn Clip") {
		t.Fatalf("codeless detail view failed to display title cleanly; texts=%v", tt.Texts())
	}
}

func TestMobileDisabledControlsAndSyncedSignals(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	mc := resolveMobileColors(false, androidhost.MaterialPalette{})
	extSwitch := ui.NewSignal(false)
	extSeg := ui.NewSignal(0)
	var chipClicks, tileClicks, switchCalls, segCalls int

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(360), s.Gap(8), s.Padding(8)).Children(func() {
			m3FilterChip(mc, "chip-dis", nil, "Chip Off", false, true).OnClick(func() { chipClicks++ })
			m3FilterChip(mc, "chip-en", nil, "Chip On", false, false).OnClick(func() { chipClicks++ })
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				m3ActionTile(mc, "tile-dis", icRefresh, "Tile Off", false, true).OnClick(func() { tileClicks++ })
				m3ActionTile(mc, "tile-en", icRefresh, "Tile On", false, false).OnClick(func() { tileClicks++ })
			})
			m3Switch("sw-sync", extSwitch.Get, "Sync Toggle", func(bool) { switchCalls++ })
			m3Segmented(mc, "seg-sync", extSeg.Get, func(int) { segCalls++ }, "Alpha", "Beta", "Gamma")
		})
	}, 390, 400)
	tt.Frame()

	for _, name := range []string{"Chip Off", "Tile Off"} {
		info, ok := tt.AccessNamed(name)
		if !ok || !info.Disabled {
			t.Fatalf("%q expected Disabled=true in access tree, got ok=%v disabled=%v", name, ok, info.Disabled)
		}
		_ = tt.Click(name)
	}
	if chipClicks != 0 || tileClicks != 0 {
		t.Fatalf("disabled chip/tile invoked OnClick (chip=%d tile=%d)", chipClicks, tileClicks)
	}
	mustClick(t, tt, "Chip On")
	mustClick(t, tt, "Tile On")
	tt.Frame()
	if chipClicks != 1 || tileClicks != 1 {
		t.Fatalf("enabled chip/tile failed to invoke OnClick (chip=%d tile=%d)", chipClicks, tileClicks)
	}

	// External signal changes update m3Switch & m3Segmented without firing onChange.
	extSwitch.Set(true)
	extSeg.Set(2)
	tt.Frame()
	if !tt.Checked("Sync Toggle") {
		t.Fatal("m3Switch did not reflect external syncedSignal update")
	}
	if info, ok := tt.AccessByRole(ui.RoleRadio, "Gamma"); !ok || !info.Checked {
		t.Fatalf("m3Segmented did not reflect external syncedSignal update: ok=%v checked=%v", ok, info.Checked)
	}
	if switchCalls != 0 || segCalls != 0 {
		t.Fatalf("external syncedSignal updates fired spurious onChange (switch=%d seg=%d)", switchCalls, segCalls)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("unexpected static effects in syncedSignal controls: %v", se)
	}

	// Verify app-level disabled states for 0 peers, 0 cached bytes, and empty list input.
	a, _ := newTestApp(t, true)
	ms := a.ensureMobile()
	ms.cacheBytes = 0
	ms.tab = mobTabNodes
	a.changed()
	tta := ui.NewTester(a.MobileView, 390, 844)
	tta.SetLocale("en")
	tta.Frame()

	for _, name := range []string{L.In("en").SyncNowBtn(), L.In("en").MobTapToClear()} {
		info, ok := tta.AccessNamed(name)
		if !ok || !info.Disabled {
			t.Fatalf("Devices tab %q should be disabled when 0 peers/cache, got ok=%v disabled=%v", name, ok, info.Disabled)
		}
	}

	ms.tab = mobTabSettings
	ms.settingsSection = mobOffline
	a.changed()
	tta.Frame()
	if info, ok := tta.AccessNamed(L.In("en").MobTapToClear()); !ok || !info.Disabled {
		t.Fatalf("Settings clear cache should be disabled when cacheBytes==0, got ok=%v disabled=%v", ok, info.Disabled)
	}
	ms.settingsSection = mobPrivacy
	a.changed()
	tta.Frame()
	for _, want := range []string{L.In("en").IdleLock1Min(), L.In("en").IdleLock5Min(), L.In("en").IdleLock15Min(), L.In("en").IdleLockNever()} {
		if !tta.HasText(want) {
			t.Fatalf("Settings idle lock missing localized option %q; texts=%v", want, tta.Texts())
		}
	}
	if tta.HasExactText("5m") || tta.HasExactText("30m") {
		t.Fatalf("Settings idle lock leaked hardcoded 5m/30m labels; texts=%v", tta.Texts())
	}

	ms.tab = mobTabFavorites
	ms.favSubTab = mobFavSubLists
	a.newListName.Set("")
	a.changed()
	tta.Frame()
	if info, ok := tta.AccessNamed(L.In("en").MobCreateList()); !ok || !info.Disabled {
		t.Fatalf("Create list should be disabled when input is empty, got ok=%v disabled=%v", ok, info.Disabled)
	}
	a.newListName.Set("Weekend")
	tta.Frame()
	if info, ok := tta.AccessNamed(L.In("en").MobCreateList()); !ok || info.Disabled {
		t.Fatalf("Create list should enable when input is non-empty, got ok=%v disabled=%v", ok, info.Disabled)
	}

	// WorkDetail remote action tiles are disabled with 0 paired devices.
	a.openMobileWork(a.catalogPage.Items[0].MediaID)
	tta.Frame()
	if info, ok := tta.AccessNamed(L.In("en").NavSync()); !ok || !info.Disabled {
		t.Fatalf("remote Sync tile should be disabled with 0 paired devices, got ok=%v disabled=%v", ok, info.Disabled)
	}
	if info, ok := tta.AccessNamed(L.In("en").MobTriggerFetch()); !ok || !info.Disabled {
		t.Fatalf("remote Fetch tile should be disabled with 0 paired devices, got ok=%v disabled=%v", ok, info.Disabled)
	}
}

func TestMobileScanBarSyncWarningAndDefaultEdition(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	// Default edition picks first available local edition over older empty Editions[0].
	det := &core.WorkDetail{
		Work: identity.Work{MediaID: "w1", Code: "MOMO-200", Title: "Editions"},
		Editions: []core.EditionDetail{
			{Edition: identity.Edition{EditionID: "ed-empty", Label: "Old"}},
			{Edition: identity.Edition{EditionID: "ed-remote", Label: "Remote"}},
			{Edition: identity.Edition{EditionID: "ed-local", Label: "Local"}},
		},
		Files: []identity.MediaFile{
			{FileID: "f-old", EditionID: "ed-empty", NodeID: "self", Available: false},
			{FileID: "f-rem", EditionID: "ed-remote", NodeID: "peer-1", Available: true},
			{FileID: "f-loc", EditionID: "ed-local", NodeID: "self", Available: true},
		},
	}
	if got := pickDefaultMobileEdition(det, nil, "self"); got != "ed-local" {
		t.Fatalf("pickDefaultMobileEdition = %q, want ed-local", got)
	}
	det.Files = det.Files[:2]
	if got := pickDefaultMobileEdition(det, nil, "self"); got != "ed-remote" {
		t.Fatalf("pickDefaultMobileEdition (remote only) = %q, want ed-remote", got)
	}
	// Remote source discovered via resolver candidates when Files has none.
	det.Files = nil
	cands := []resolver.Candidate{{EditionID: "ed-remote", Online: true, NodeID: "peer-1"}}
	if got := pickDefaultMobileEdition(det, cands, "self"); got != "ed-remote" {
		t.Fatalf("pickDefaultMobileEdition (sources fallback) = %q, want ed-remote", got)
	}

	// Localized platform & remote action notices (never raw resp.Summary).
	if got := mobPlatformLabel("windows/arm64"); got != L.In("en").PlatformWindows() {
		t.Fatalf("mobPlatformLabel(windows/arm64) = %q, want %q", got, L.In("en").PlatformWindows())
	}
	if got := mobPlatformLabel("darwin/arm64"); got != L.In("en").PlatformMacOS() {
		t.Fatalf("mobPlatformLabel(darwin/arm64) = %q, want %q", got, L.In("en").PlatformMacOS())
	}
	rawSummary := "Backup verified 3 item(s) at /secret/path"
	notice := mobRemoteActionNotice("backup", peer.ManageTriggerResponse{Accepted: true, Action: "backup", Summary: rawSummary})
	if strings.Contains(notice, "Backup") || strings.Contains(notice, "/secret/path") {
		t.Fatalf("mobRemoteActionNotice leaked raw summary: %q", notice)
	}

	// Scan bar + #21 sync warning banner render on Library and foldable reacts to SafeArea changes.
	a, _ := newTestApp(t, false)
	a.scanning = true
	a.syncWarnings = []mediagui.SyncWarning{{ID: "sw1", Kind: "root_missing", Message: "raw-ignored"}}
	a.changed()
	tt := ui.NewTester(a.MobileView, 860, 760)
	tt.SetLocale("en")
	tt.SetInsets(24, 0, 16, 12)
	tt.Frame()
	if !tt.HasText(L.In("en").SyncStatePausedWarning()) || !tt.HasText(L.In("en").SyncReasonRootMissing()) {
		t.Fatalf("Library missing #21 paused-sync warning banner; texts=%v", tt.Texts())
	}
	if !tt.HasText(L.In("en").ScanFindingFiles()) || !tt.HasText(L.In("en").ScanFirstRunBody()) {
		t.Fatalf("Library missing active scan bar or first-scan empty state; texts=%v", tt.Texts())
	}
	// Updating safe-area insets on foldable shell must reflow reactively via SafeArea().Get().
	rBefore, ok := tt.Find(L.In("en").NavFlowOnline())
	if !ok {
		t.Fatal("foldable rail missing Online tab")
	}
	tt.SetInsets(48, 0, 16, 44)
	tt.Frame()
	rShifted, ok := tt.Find(L.In("en").NavFlowOnline())
	if !ok {
		t.Fatal("foldable rail missing Online tab after inset change")
	}
	if rShifted.X <= rBefore.X || rShifted.Y <= rBefore.Y {
		t.Fatalf("foldable rail did not react to SafeArea().Get() left/top inset change (before=%+v after=%+v)", rBefore, rShifted)
	}
	// Opening a 320dp IME keyboard keeps the foldable rail above the keyboard without overflowing.
	tt.SetInsets(48, 0, 320, 44)
	tt.Frame()
	rIME, ok := tt.Find(L.In("en").NavFlowOnline())
	if !ok || rIME.Y+rIME.H > 760-320 {
		t.Fatalf("foldable rail overflowed under 320dp IME keyboard: ok=%v rect=%+v", ok, rIME)
	}
}

func TestMobileSaveProgressSkipsPausedAndThrottlesPush(t *testing.T) {
	a, node := newTestApp(t, true)
	ctx := context.Background()
	a.Refresh()
	if len(a.catalogPage.Items) == 0 {
		t.Fatal("expected seeded catalog work")
	}
	mid := a.catalogPage.Items[0].MediaID
	det, err := node.GetWorkDetail(ctx, mid)
	if err != nil || len(det.Editions) == 0 {
		t.Fatalf("GetWorkDetail: %v", err)
	}
	edID := det.Editions[0].Edition.EditionID

	now := time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC)
	ms := a.ensureMobile()
	ms.nowFn = func() time.Time { return now }
	pushes := 0
	ms.pushUserdataFn = func(context.Context) { pushes++ }

	events := 0
	unsub := node.Subscribe(func() { events++ })
	defer unsub()
	drainEvents := func() int {
		n := events
		events = 0
		return n
	}
	drainEvents()

	a.playerMediaID = mid
	a.playerEdID = edID
	const durMs int64 = 3_600_000

	initProg, err := node.Store().GetEditionProgress(ctx, edID)
	if err != nil {
		t.Fatalf("GetEditionProgress: %v", err)
	}
	baseRev := initProg.LogicalRev

	// 1. Paused steady-state ticks never save or push, even after 60s.
	for i := 0; i < 6; i++ {
		now = now.Add(10 * time.Second)
		a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 120_000, DurationMs: durMs})
	}
	prog, _ := node.Store().GetEditionProgress(ctx, edID)
	if prog.LogicalRev != baseRev || pushes != 0 || !ms.lastSaveAt.IsZero() {
		t.Fatalf("paused ticks must not save or push: rev=%d (base=%d) pushes=%d lastSaveAt=%v", prog.LogicalRev, baseRev, pushes, ms.lastSaveAt)
	}

	// 2. Playing tick saves at t=0 (lastSaveAt zero) via UpdateEditionProgress (fires Subscribe) and pushes once.
	now = now.Add(time.Second)
	tStart := now
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 120_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.PositionMs != 120_000 || prog.LogicalRev <= baseRev || drainEvents() == 0 {
		t.Fatalf("expected UpdateEditionProgress write + notify on initial playing tick: prog=%+v", prog)
	}
	if pushes != 1 || !ms.lastSaveAt.Equal(tStart) {
		t.Fatalf("expected 1 push and updated lastSaveAt, got pushes=%d lastSaveAt=%v", pushes, ms.lastSaveAt)
	}
	rev1 := prog.LogicalRev

	// 3. Tick after 10s (< 20s) is skipped.
	now = now.Add(10 * time.Second)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 130_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.LogicalRev != rev1 || pushes != 1 {
		t.Fatalf("10s playing tick should be throttled: rev=%d (want %d) pushes=%d", prog.LogicalRev, rev1, pushes)
	}

	// 4. Tick at +20s saves locally without pushing (< 60s push throttle).
	now = now.Add(10 * time.Second)
	t20 := now
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 140_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.PositionMs != 140_000 || prog.LogicalRev <= rev1 || pushes != 1 || !ms.lastSaveAt.Equal(t20) {
		t.Fatalf("20s playing tick should save without pushing: prog=%+v pushes=%d", prog, pushes)
	}
	rev2 := prog.LogicalRev

	// 5. Identical (edID, posMs, completed) save is a no-op; mobileSaveProgressNow flushes pending dirty push without rewriting DB.
	now = now.Add(5 * time.Second)
	a.mobileSaveProgress(mid, edID, 140_000, durMs)
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.LogicalRev != rev2 || pushes != 1 {
		t.Fatalf("duplicate save must be a no-op: rev=%d pushes=%d", prog.LogicalRev, pushes)
	}
	tNowFlush := now
	a.mobileSaveProgressNow()
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.LogicalRev != rev2 || pushes != 2 || !ms.lastSaveAt.Equal(tNowFlush) {
		t.Fatalf("mobileSaveProgressNow should flush dirty push and update lastSaveAt without extra DB write: rev=%d pushes=%d lastSaveAt=%v", prog.LogicalRev, pushes, ms.lastSaveAt)
	}

	// 6. Advance 60s and play -> saves and pushes again; pausing at new position forces immediate save + push.
	now = now.Add(60 * time.Second)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 200_000, DurationMs: durMs})
	if pushes != 3 {
		t.Fatalf("expected push after 60s interval, got pushes=%d", pushes)
	}
	now = now.Add(3 * time.Second)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 203_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.PositionMs != 203_000 || pushes != 4 {
		t.Fatalf("pause transition should immediately save and push: pos=%d pushes=%d", prog.PositionMs, pushes)
	}
	revPause := prog.LogicalRev

	// 7. Subsequent paused ticks do not save or push again.
	now = now.Add(90 * time.Second)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 203_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if prog.LogicalRev != revPause || pushes != 4 {
		t.Fatalf("repeated paused tick after pause must be ignored: rev=%d pushes=%d", prog.LogicalRev, pushes)
	}

	// 8. Reaching >= 95% completion saves and pushes immediately even within 60s.
	now = now.Add(5 * time.Second)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 3_500_000, DurationMs: durMs})
	prog, _ = node.Store().GetEditionProgress(ctx, edID)
	if !prog.Completed || pushes != 5 {
		t.Fatalf("completion should immediately save and push: completed=%v pushes=%d", prog.Completed, pushes)
	}
}

func TestMobilePlayerHUDTapToggleAutoHideDeviceNameAndPeerAddrs(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	en := L.In("en")
	ms := a.ensureMobile()
	var scheduled []func()
	cancelledCount := 0
	ms.hudHideAfter = func(d time.Duration, fn func()) func() {
		if d != defaultMobileHUDHideDelay {
			t.Errorf("hudHideAfter delay = %v, want %v", d, defaultMobileHUDHideDelay)
		}
		scheduled = append(scheduled, fn)
		stopped := false
		return func() {
			if !stopped {
				stopped = true
				cancelledCount++
			}
		}
	}
	ms.playing = true
	a.changed()

	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.Frame()

	// 1. Tap catcher is present above video stage; tapping toggles HUD hidden -> visible again.
	if _, ok := tt.Find(en.PlayerPlay()); !ok {
		t.Fatal("expected center Play button visible initially")
	}
	// Tap an empty area of the video stage away from the centered Play button to hide HUD.
	if _, ok := tt.Find(en.MobPlayerToggleControls()); !ok {
		t.Fatal("expected tap catcher element present initially")
	}
	tt.ClickAt(ui.Point{X: 40, Y: 200})
	tt.Frame()
	if !ms.hudHidden {
		t.Fatal("expected HUD hidden after first tap")
	}
	if _, ok := tt.Find(en.PlayerPlay()); ok {
		t.Fatal("expected center Play button removed when HUD hidden")
	}
	// Tap catcher remains clickable (including at exact center) while HUD is hidden so controls can return.
	mustClick(t, tt, en.MobPlayerToggleControls())
	tt.Frame()
	if ms.hudHidden {
		t.Fatal("expected HUD visible again after second tap")
	}
	if _, ok := tt.Find(en.PlayerPlay()); !ok {
		t.Fatal("expected center Play button restored after second tap")
	}

	// 2. Starting playback schedules auto-hide; pausing cancels it (even if a stale callback fires).
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 1000, DurationMs: 60_000})
	if len(scheduled) != 1 {
		t.Fatalf("expected 1 scheduled HUD hide timer, got %d", len(scheduled))
	}
	scheduled[0]()
	tt.Frame()
	if !ms.hudHidden {
		t.Fatal("expected HUD to auto-hide after scheduled idle callback during active playback")
	}
	a.toggleMobilePlayerHUD()
	if len(scheduled) != 2 {
		t.Fatalf("expected 2nd scheduled HUD hide timer after showing HUD while playing, got %d", len(scheduled))
	}
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 1200, DurationMs: 60_000})
	if cancelledCount == 0 {
		t.Fatal("expected pausing playback to cancel the pending HUD hide timer")
	}
	scheduled[1]()
	tt.Frame()
	if ms.hudHidden {
		t.Fatal("expected HUD to stay visible while paused even if stale callback fires")
	}
	a.cancelMobileHUDTimer()
	ms.playing = false

	// 3. Mobile Settings & Devices tabs expose editable device name and paired peer address editor.
	pid := identity.NewNodeID()
	a.peerOverview.Paired = []storage.PairedPeer{
		{
			NodeID:      pid,
			DisplayName: "Studio-PC",
			Address:     "192.168.1.20:42891",
			Addresses:   []string{"192.168.1.20:42891", "100.64.0.5:42891"},
			Platform:    "darwin/arm64",
			Online:      true,
		},
	}
	ms.tab = mobTabNodes
	a.changed()
	tt.Frame()
	for _, want := range []string{en.SettingsDeviceName(), "192.168.1.20:42891 (+1)", en.NodesAddressesBtn()} {
		if !tt.HasText(want) {
			t.Fatalf("mobile Devices tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	mustClick(t, tt, en.NodesAddressesBtn())
	tt.Frame()
	if sst := a.getSettingsState(); sst.editPeerAddrID != pid {
		t.Fatalf("expected editPeerAddrID=%s, got %s", pid, sst.editPeerAddrID)
	}
	if !tt.HasText(en.NodesPeerManualHint()) {
		t.Fatal("expected manual-priority address hint inside mobile peer address editor")
	}

	ms.tab = mobTabSettings
	ms.settingsSection = mobGeneral
	a.changed()
	tt.Frame()
	if !tt.HasText(en.SettingsDeviceName()) {
		t.Fatal("mobile Settings tab missing device name card")
	}
	mustClick(t, tt, en.ActionEdit())
	tt.Frame()
	if !a.getSettingsState().editingDeviceName {
		t.Fatal("expected clicking Edit to enter mobile device name editing mode")
	}
}
