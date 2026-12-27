package gui

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/chrome"
)

type recoveryExoMock struct {
	androidhost.ExoPlayerView
	loadURLs  []string
	loadPosMs []int64
	seeks     []int64
	volumes   []int
	plays     int
	pauses    int
}

func (m *recoveryExoMock) NativeView() uintptr { return 0 }
func (m *recoveryExoMock) Close() error        { return nil }
func (m *recoveryExoMock) Load(u string, startMs int64) {
	m.loadURLs = append(m.loadURLs, u)
	m.loadPosMs = append(m.loadPosMs, startMs)
}
func (m *recoveryExoMock) Play()               { m.plays++ }
func (m *recoveryExoMock) Pause()              { m.pauses++ }
func (m *recoveryExoMock) SeekTo(pos int64)    { m.seeks = append(m.seeks, pos) }
func (m *recoveryExoMock) SetVolume(level int) { m.volumes = append(m.volumes, level) }

// TestPlayerHeaderNeverClipsWindowButtonsWhenCrowded verifies that neither
// long codeless titles + edition badges + source chips on the player pane
// header nor narrow top-tabs navigation ever push window caption buttons
// ([—] [□] [×]) past the right edge of the window.
func TestPlayerHeaderNeverClipsWindowButtonsWhenCrowded(t *testing.T) {
	prevOwn := ownWindowButtons
	ownWindowButtons = true
	defer func() { ownWindowButtons = prevOwn }()

	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "zh-Hans"
	a.prefs.SkippedSetup = true

	root := t.TempDir()
	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "主媒体库", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}

	// Register a codeless work with an extra-long title so playerHeaderMeta puts
	// the entire title into h.title (sub == "") alongside an edition + part badge.
	longTitle := "Ultra-Long Uncoded Home Cinema Recording 2026-12-24 4K HDR10 AV1 Surround Remaster Collection Episode Special"
	wk, ed, mf, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID:    lib.LibraryID,
		Title:        longTitle,
		EditionLabel: "Director's Cut",
		CutKind:      identity.CutDirectorsCut,
		DurationMs:   180_000,
		RootPath:     root,
		RelPath:      "sample.mp4",
		VideoCodec:   "av1",
		AudioCodec:   "aac",
		Container:    "mp4",
		Width:        1920,
		Height:       1080,
		SizeBytes:    1024,
		Source:       storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}

	det, err := node.GetWorkDetail(ctx, wk.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	a.workDetail = &det
	a.playerMediaID = wk.MediaID
	a.playerEdID = ed.EditionID
	cand := resolver.Candidate{
		SourceID:       "local-1",
		MediaID:        wk.MediaID,
		EditionID:      ed.EditionID,
		FileID:         mf.FileID,
		PartNumber:     1,
		IsLocal:        true,
		Online:         true,
		AuthorizedPlay: true,
		Mode:           resolver.ModeDirectPlay,
		VideoCodec:     "av1",
		Width:          1920,
		Height:         1080,
		DurationMs:     180_000,
	}
	a.playerActive = &cand
	a.playerSources = []resolver.Candidate{cand}
	a.playerFilePath = "sample.mp4"
	a.page = pagePlayer

	const winW, winH = 900, 620
	tt := ui.NewTester(a.view, winW, winH)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	shoot(t, tt, "player-header-crowded-900")

	zh := L.In("zh-Hans")
	extRect, ok := tt.Find(zh.PlayerExternal())
	if !ok {
		t.Fatal("expected External player button to be rendered in paneHeader")
	}
	if extRect.W <= 0 || extRect.X < 0 || extRect.X+extRect.W > float32(winW) {
		t.Fatalf("paneHeader External button clipped/overflowed at width %d: bounds=%+v (right=%.1f > %d)",
			winW, extRect, extRect.X+extRect.W, winW)
	}
	if chrome.OwnWindowButtons {
		closeRect, ok := tt.Find(zh.WindowClose())
		if !ok {
			t.Fatal("expected Close window button to be rendered in paneHeader")
		}
		if closeRect.W <= 0 || closeRect.X < 0 || closeRect.X+closeRect.W > float32(winW) {
			t.Fatalf("paneHeader Close button clipped/overflowed at width %d: bounds=%+v (right=%.1f > %d)",
				winW, closeRect, closeRect.X+closeRect.W, winW)
		}
	}

	// Switch to top-tabs layout at minimum 900px width in English (longest labels)
	// and verify topbar right-hand controls stay strictly inside the window.
	a.prefs.NavLayout = navTabs
	a.prefs.Language = "en"
	tt.SetLocale("en")
	i18n.SetLocaleFunc(func() string { return "en" })
	a.changed()
	tt.Frame()

	en := L.In("en")
	setRect, ok := tt.Find(en.NavSettings())
	if !ok {
		t.Fatal("expected Settings button in top-tabs layout")
	}
	if setRect.W <= 0 || setRect.X < 0 || setRect.X+setRect.W > float32(winW) {
		t.Fatalf("topBar Settings button clipped/overflowed at width %d: bounds=%+v (right=%.1f > %d)",
			winW, setRect, setRect.X+setRect.W, winW)
	}
	if chrome.OwnWindowButtons {
		tbClose, ok := tt.Find(en.WindowClose())
		if !ok {
			t.Fatal("expected Close window button in top-tabs layout")
		}
		if tbClose.W <= 0 || tbClose.X < 0 || tbClose.X+tbClose.W > float32(winW) {
			t.Fatalf("topBar Close button clipped/overflowed at width %d: bounds=%+v (right=%.1f > %d)",
				winW, tbClose, tbClose.X+tbClose.W, winW)
		}
	}
}

// TestRememberedVolumeAppliesImmediatelyAndPersists verifies that desktop
// player volume persists in gui.json across restarts and applies immediately to
// new VideoPlayer sessions before any slider interaction, and that toggling
// Android RememberVolume ON captures the current player volume immediately.
func TestRememberedVolumeAppliesImmediatelyAndPersists(t *testing.T) {
	a, node := newTestApp(t, false)

	a.playerVolSig.Set(0.28)
	a.persistDesktopPlayerVolume(0.28, false, true)

	// Reopen a fresh App on the same gui.json directory to confirm cross-restart persistence.
	a2 := New(node, "", a.dir)
	defer a2.Stop()
	if got := a2.playerVolSig.Peek(); math.Abs(got-0.28) > 1e-6 {
		t.Fatalf("reloaded playerVolSig = %.4f, want 0.28", got)
	}

	// A newly created VideoPlayer starts at 1.0 (100%); applyDesktopPlayerVolume
	// must bring it to 0.28 immediately without touching the slider.
	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 60 * time.Second})
	if err != nil {
		t.Fatalf("NewVideoPlayer: %v", err)
	}
	defer vp.Close()
	if vp.Volume() != 1.0 {
		t.Fatalf("precondition: expected fresh VideoPlayer at 1.0, got %.2f", vp.Volume())
	}
	a2.applyDesktopPlayerVolume(vp)
	if got := vp.Volume(); math.Abs(got-0.28) > 1e-6 {
		t.Fatalf("vp.Volume() after applyDesktopPlayerVolume = %.4f, want 0.28", got)
	}

	// Android: adjusting volume to 35% and then toggling RememberVolume ON must
	// persist 35% immediately instead of leaving Volume nil (which fell back to 100%).
	ms := a.ensureMobile()
	ms.volume = 35
	ms.tab = mobTabSettings
	tt := ui.NewTester(a.MobileView, 412, 892)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()

	mustClick(t, tt, L.In("zh-Hans").MobGestures())
	// Let the category finish sliding in before tapping the switch.
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	volume, ok := tt.AccessByRole(ui.RoleSwitch, L.In("zh-Hans").MobRememberVolume())
	if !ok || volume.Offscreen || volume.Disabled || volume.Checked {
		t.Fatal("remember volume is not available in gesture settings")
	}
	tt.ClickAt(volume.Bounds.Center())
	tt.Frame()
	if !a.prefs.Gestures.RememberVolume || a.prefs.Gestures.Volume == nil || *a.prefs.Gestures.Volume != 35 {
		t.Fatalf("expected RememberVolume to capture current volume 35 immediately, got %+v", a.prefs.Gestures)
	}
	ms.volume = 100
	a.beginPlaybackLevels()
	if ms.volume != 35 {
		t.Fatalf("beginPlaybackLevels volume = %d, want 35", ms.volume)
	}
}

// TestProgressPendingSeekGuardLiveOffsetAndDisconnectRetry verifies:
// 1. Desktop pending initial seek never lets early 0s positions overwrite saved progress;
// 2. Live transcode URLs carry ?startMs= and offset player clock/seeks accurately;
// 3. Single-source remote disconnects offer in-place Retry on both Desktop and Android.
func TestProgressPendingSeekGuardLiveOffsetAndDisconnectRetry(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "zh-Hans"
	a.prefs.SkippedSetup = true

	root := t.TempDir()
	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "主媒体库", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	wk, ed, mf, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID:    lib.LibraryID,
		RawCode:      "RSM-901",
		Title:        "Resume & Retry Verification",
		EditionLabel: "Standard",
		CutKind:      identity.CutStandard,
		DurationMs:   120_000,
		RootPath:     root,
		RelPath:      "RSM-901.mp4",
		VideoCodec:   "h264",
		AudioCodec:   "aac",
		Container:    "mp4",
		SizeBytes:    1024,
		Source:       storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := node.UpdateEditionProgress(ctx, wk.MediaID, ed.EditionID, 48_000, 120_000, false); err != nil {
		t.Fatal(err)
	}

	// 1. Desktop pending initial seek guard: while vp is still at 0ms waiting for
	// async stream readiness, desktopEffectivePosition must report 48s and
	// savePlayerProgress must NOT clobber 48s with 0ms.
	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 120 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer vp.Close()
	vp.Pause()

	a.playerMediaID = wk.MediaID
	a.playerEdID = ed.EditionID
	a.videoPlayer = vp
	cand := resolver.Candidate{
		MediaID:        wk.MediaID,
		EditionID:      ed.EditionID,
		FileID:         mf.FileID,
		IsLocal:        true,
		Online:         true,
		AuthorizedPlay: true,
		Mode:           resolver.ModeDirectPlay,
		DurationMs:     120_000,
	}
	a.playerActive = &cand
	st := a.getPlayerState()
	st.mu.Lock()
	st.pendingSeekTarget = vp
	st.pendingSeekMs = 48_000
	st.lastGoodPosMs = 48_000
	st.mu.Unlock()

	if got := a.desktopEffectivePosition(vp); got != 48*time.Second {
		t.Fatalf("desktopEffectivePosition while pending = %v, want 48s", got)
	}
	a.savePlayerProgress()
	prog, err := node.Store().GetEditionProgress(ctx, ed.EditionID)
	if err != nil || prog.PositionMs != 48_000 {
		t.Fatalf("saved progress after early savePlayerProgress = %d (err=%v), want 48000 preserved", prog.PositionMs, err)
	}

	// 2. Live transcode URL startMs helper.
	gotURL := withStreamStartMs("http://127.0.0.1:42900/stream/tkt123", 65_400)
	if gotURL != "http://127.0.0.1:42900/stream/tkt123?startMs=65400" {
		t.Fatalf("withStreamStartMs = %q, want ?startMs=65400", gotURL)
	}
	if cleared := withStreamStartMs(gotURL, 0); cleared != "http://127.0.0.1:42900/stream/tkt123" {
		t.Fatalf("withStreamStartMs(0) = %q, want query cleared", cleared)
	}

	// 3. Desktop error stage renders in-place Retry button.
	a.closeVideoPlayer()
	a.playerActive = &cand
	a.playerErr = zh.PlayerLoadError()
	a.page = pagePlayer

	ttDesk := ui.NewTester(a.view, 1024, 680)
	defer ttDesk.Close()
	ttDesk.SetLocale("zh-Hans")
	ttDesk.SetDark(true)
	ttDesk.Frame()
	if !ttDesk.HasText(zh.ActionRetry()) {
		t.Fatalf("expected desktop player error stage to render Retry button (%q); texts=%v", zh.ActionRetry(), ttDesk.Texts())
	}
	shoot(t, ttDesk, "player-error-retry-desktop")

	// 4. Mobile single-source remote stream disconnect recovery + live-transcode offset.
	remotePeer := seedPairedPeerForUI(t, node, "Mac mini (2024)", "127.0.0.1:42891", "darwin/arm64", storage.DeviceKindDesktop)
	ms := a.ensureMobile()
	exo := &recoveryExoMock{}
	ms.exo = exo
	ms.volume = 40
	ms.playing = true
	ms.hudHidden = false
	remoteCand := resolver.Candidate{
		MediaID:        wk.MediaID,
		EditionID:      ed.EditionID,
		FileID:         identity.NewFileID(),
		NodeID:         remotePeer.NodeID,
		NodeName:       remotePeer.DisplayName,
		IsLocal:        false,
		Online:         true,
		AuthorizedPlay: true,
		Mode:           resolver.ModeLiveTranscode,
		MaxHeight:      720,
		DurationMs:     120_000,
	}
	ms.activeCand = &remoteCand
	ms.sources = []resolver.Candidate{remoteCand}
	ms.baseStreamURL = "http://127.0.0.1:42900/stream/rem1"
	ms.streamOffsetMs = 30_000
	a.playerMediaID = wk.MediaID
	a.playerEdID = ed.EditionID

	// Healthy tick at ExoPlayer relative 12s -> effective 42s with 120s duration fallback.
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{
		Playing:    true,
		PositionMs: 12_000,
		DurationMs: 0,
	})
	if ms.playState.PositionMs != 42_000 || ms.playState.DurationMs != 120_000 || ms.lastGoodPosMs != 42_000 {
		t.Fatalf("mobile live-transcode effective state = %+v (lastGood=%d), want pos=42000 dur=120000", ms.playState, ms.lastGoodPosMs)
	}

	// Simulate transient remote disconnect: auto-retry fires once at 42s, and if
	// an error remains visible, the Retry pill appears and tapping it reloads at 42s!
	ms.autoRetriedCurrent = true // simulate post-auto-retry error banner state
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{
		Playing:    false,
		PositionMs: 0,
		Error:      "remote stream interrupted",
	})
	ttMob := ui.NewTester(a.MobileView, 412, 892)
	defer ttMob.Close()
	ttMob.SetLocale("zh-Hans")
	ttMob.Frame()

	if !ttMob.HasText(zh.ActionRetry()) {
		t.Fatalf("expected mobile error banner to show Retry button; texts=%v", ttMob.Texts())
	}
	prevLoads := len(exo.loadURLs)
	mustClick(t, ttMob, zh.ActionRetry())
	ttMob.Frame()
	if len(exo.loadURLs) <= prevLoads {
		t.Fatal("expected tapping mobile Retry to reload stream session")
	}
	lastURL := exo.loadURLs[len(exo.loadURLs)-1]
	if !strings.Contains(lastURL, "startMs=42000") {
		t.Fatalf("expected mobile live-transcode Retry to resume at startMs=42000, got %q", lastURL)
	}
	if len(exo.volumes) == 0 || exo.volumes[len(exo.volumes)-1] != 40 {
		t.Fatalf("expected mobile Retry to preserve volume=40, got %v", exo.volumes)
	}
}

// TestDesktopPostReadyResumeSeekTwoNodeStreamProgressAndNoPersonalToggle verifies:
//  1. Desktop resume waits strictly for vp.Ready() (even if Position() optimistically
//     reports the target before Ready(), as Windows mfEngine does when seekSince is set),
//     restores saved volume on seek, and re-applies seek if playback resets near 00:00;
//  2. Navigating back from Player to WorkDetail flushes progress synchronously and pushes
//     immediately to paired Stream-mode peers without requiring two-way library Sync;
//  3. The Sync page never renders an "Include personal data" switch and clearly states
//     that info and progress sync automatically on desktop Stream rows.
func TestDesktopPostReadyResumeSeekTwoNodeStreamProgressAndNoPersonalToggle(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	clk := func() time.Time { return now }

	// Set up two real Stream-mode nodes: hostNode owns the media library; clientNode has 0 local libraries.
	hostNode, err := core.Open(ctx, t.TempDir(), clk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hostNode.Close() })
	clientNode, err := core.Open(ctx, t.TempDir(), clk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientNode.Close() })

	if err := hostNode.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	if err := clientNode.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}

	hostRoot := t.TempDir()
	hostLib, err := hostNode.CreateLibrary(ctx, core.CreateLibraryInput{Name: "MacMini库", Roots: []string{hostRoot}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRoot, "RSM-902.mp4"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	wk, ed, _, err := hostNode.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID:    hostLib.LibraryID,
		RawCode:      "RSM-902",
		Title:        "Cross-Device Stream Resume",
		EditionLabel: "Standard",
		CutKind:      identity.CutStandard,
		DurationMs:   180_000,
		RootPath:     hostRoot,
		RelPath:      "RSM-902.mp4",
		VideoCodec:   "h264",
		AudioCodec:   "aac",
		Container:    "mp4",
		SizeBytes:    9,
		Source:       storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := clientNode.Store().UpsertPairedPeer(ctx, storage.PairedPeer{
		NodeID:          hostNode.Config().NodeID,
		DisplayName:     "Mac mini (2024)",
		Address:         hostNode.PeerServer().Addr(),
		Addresses:       []string{hostNode.PeerServer().Addr()},
		CertSHA256:      hostNode.PeerIdentity().CertSHA256,
		Platform:        "darwin/arm64",
		DeviceKind:      storage.DeviceKindDesktop,
		CanSyncUserdata: true,
		Online:          true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := hostNode.Store().UpsertPairedPeer(ctx, storage.PairedPeer{
		NodeID:          clientNode.Config().NodeID,
		DisplayName:     "Windows Dev Kit 2023",
		Address:         clientNode.PeerServer().Addr(),
		Addresses:       []string{clientNode.PeerServer().Addr()},
		CertSHA256:      clientNode.PeerIdentity().CertSHA256,
		Platform:        "windows/arm64",
		DeviceKind:      storage.DeviceKindDesktop,
		CanSyncUserdata: true,
		Online:          true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := clientNode.SyncPeer(ctx, hostNode.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	clientApp := New(clientNode, "", t.TempDir())
	clientApp.later = func(fn func()) {
		fn()
		clientApp.changed()
	}
	clientApp.async = func(fn func()) { fn() }
	clientApp.prefs.Language = "zh-Hans"
	clientApp.prefs.SkippedSetup = true
	savedVol := 0.42
	clientApp.prefs.PlayerVolume = &savedVol
	clientApp.playerVolSig.Set(savedVol)
	clientApp.Start()
	t.Cleanup(func() { clientApp.Stop() })

	// 1. Verify post-Ready() seek guard & post-start 00:00 reset recovery.
	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 180 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer vp.Close()
	vp.Pause()
	vp.SetVolume(0)

	isReady := false
	fakePos := 48 * time.Second // simulates pre-ready optimistic seekTo reading
	var issuedSeeks []time.Duration

	clientApp.videoPlayer = vp
	clientApp.playerMediaID = wk.MediaID
	clientApp.playerEdID = ed.EditionID
	clientApp.playerActive = &resolver.Candidate{
		MediaID:        wk.MediaID,
		EditionID:      ed.EditionID,
		NodeID:         hostNode.Config().NodeID,
		NodeName:       "Mac mini (2024)",
		IsLocal:        false,
		Online:         true,
		AuthorizedPlay: true,
		Mode:           resolver.ModeDirectPlay,
		DurationMs:     180_000,
	}

	st := clientApp.getPlayerState()
	st.mu.Lock()
	st.pendingSeekTarget = vp
	st.pendingSeekMs = 48_000
	st.pendingSeekOpenedAt = time.Now()
	st.pendingSeekIssued = false
	st.pendingSeekTries = 0
	st.lastGoodPosMs = 48_000
	st.pendingSeekReadyFn = func() bool { return isReady }
	st.pendingSeekPosFn = func() time.Duration { return fakePos }
	st.pendingSeekHook = func(d time.Duration) { issuedSeeks = append(issuedSeeks, d) }
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.pendingSeekReadyFn = nil
		st.pendingSeekPosFn = nil
		st.pendingSeekHook = nil
		st.mu.Unlock()
	}()

	// Before Ready(): must NOT seek and must NOT clear pendingSeekMs despite fakePos == 48s!
	if done := clientApp.tryApplyDesktopPendingSeek(vp); done {
		t.Fatal("tryApplyDesktopPendingSeek must not complete before Ready()")
	}
	if len(issuedSeeks) != 0 {
		t.Fatalf("expected 0 seeks before Ready(), got %v", issuedSeeks)
	}
	if vp.Volume() != 0 {
		t.Fatalf("expected pre-Ready volume held at 0, got %v", vp.Volume())
	}

	// Engine reaches Ready(): issues first seek(48s) and restores remembered volume (0.42).
	isReady = true
	if done := clientApp.tryApplyDesktopPendingSeek(vp); done {
		t.Fatal("first post-Ready seek must wait for settle confirmation before completing")
	}
	if len(issuedSeeks) != 1 || issuedSeeks[0] != 48*time.Second {
		t.Fatalf("expected 1 post-Ready seek to 48s, got %v", issuedSeeks)
	}
	if math.Abs(vp.Volume()-savedVol) > 0.001 {
		t.Fatalf("expected remembered volume %.2f restored on post-Ready seek, got %.2f", savedVol, vp.Volume())
	}

	// Simulate Media Foundation 1-in-10 post-start reset back to 00:00 after settle window -> must re-seek!
	fakePos = 250 * time.Millisecond
	st.mu.Lock()
	st.pendingSeekIssuedAt = time.Now().Add(-300 * time.Millisecond)
	st.mu.Unlock()
	if done := clientApp.tryApplyDesktopPendingSeek(vp); done {
		t.Fatal("expected reset-to-zero after Ready() to trigger re-seek rather than finishing")
	}
	if len(issuedSeeks) != 2 || issuedSeeks[1] != 48*time.Second {
		t.Fatalf("expected second corrective seek to 48s after reset, got %v", issuedSeeks)
	}

	// Engine settles at 48.4s -> pending seek completes cleanly.
	fakePos = 48400 * time.Millisecond
	st.mu.Lock()
	st.pendingSeekIssuedAt = time.Now().Add(-400 * time.Millisecond)
	st.mu.Unlock()
	if done := clientApp.tryApplyDesktopPendingSeek(vp); !done {
		t.Fatal("expected pending seek to complete once position settled at 48.4s")
	}

	// 2. Advance playback by +16s (48s + 16s = 64s) on clientApp and click Back (openWork) ->
	// WorkDetail immediately displays "继续播放 · 01:04" AND hostNode receives 64s automatically in Stream mode!
	clientApp.page = pagePlayer
	st.mu.Lock()
	st.streamOffsetMs = 16_000
	st.mu.Unlock()
	clientApp.openWork(wk.MediaID)

	tt := ui.NewTester(clientApp.view, 1120, 720)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	wantResumeBtn := zh.HistResume() + " · " + fmtDurationMs(64_000)
	if !tt.HasText(wantResumeBtn) {
		t.Fatalf("WorkDetail after Back from Player missing %q; texts=%v", wantResumeBtn, tt.Texts())
	}
	hostProg, err := hostNode.ResolveEditionProgress(ctx, wk.MediaID, ed, ed.EditionID)
	if err != nil || hostProg.PositionMs != 64_000 {
		t.Fatalf("expected hostNode in Stream mode to receive 64000ms immediately on player exit, got %+v err=%v", hostProg, err)
	}

	// 3. Render Sync page with a local library + paired desktop peer in Stream mode:
	// must NOT render any "包含个人数据" switch, and must show automatic progress sync caption.
	hostApp := New(hostNode, "", t.TempDir())
	hostApp.later = func(fn func()) {
		fn()
		hostApp.changed()
	}
	hostApp.async = func(fn func()) { fn() }
	hostApp.prefs.Language = "zh-Hans"
	hostApp.prefs.SkippedSetup = true
	hostApp.Start()
	t.Cleanup(func() { hostApp.Stop() })
	hostApp.page = pageBackup

	ttSync := ui.NewTester(hostApp.view, 1120, 760)
	defer ttSync.Close()
	ttSync.SetLocale("zh-Hans")
	ttSync.SetDark(true)
	ttSync.Frame()

	if _, hasOldSwitch := ttSync.Find("sync-snap-ud"); hasOldSwitch {
		t.Fatal("Sync page still rendered removed sync-snap-ud personal-data toggle")
	}
	if !ttSync.HasText(zh.SyncDesktopStreamHint()) {
		t.Fatalf("Sync page desktop Stream row missing %q; texts=%v", zh.SyncDesktopStreamHint(), ttSync.Texts())
	}
	shoot(t, ttSync, "sync-no-personal-toggle")
}
