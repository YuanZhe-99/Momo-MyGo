package gui

import (
	"context"
	"math"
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

	mustClick(t, tt, L.In("zh-Hans").MobRememberVolume())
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
