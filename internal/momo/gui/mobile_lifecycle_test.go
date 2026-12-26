package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

// lifecyclePlayer counts native bridge requests without requiring Android in a desktop test.
type lifecyclePlayer struct {
	androidhost.ExoPlayerView
	pauses  int
	closes  int
	seeks   []int64
	volumes []int
}

// NativeView leaves the native surface empty in the headless tester.
func (p *lifecyclePlayer) NativeView() uintptr { return 0 }

// SeekTo records native seek targets for gesture tests.
func (p *lifecyclePlayer) SeekTo(pos int64) { p.seeks = append(p.seeks, pos) }

// SetVolume records per-player gain changes for gesture tests.
func (p *lifecyclePlayer) SetVolume(level int) { p.volumes = append(p.volumes, level) }

// TestMobilePlayerSwipes checks real touch dispatch and native command boundaries including cancellation.
func TestMobilePlayerSwipes(t *testing.T) {
	a, _ := newTestApp(t, false)
	ms := a.ensureMobile()
	h := &fakeAndroidHost{}
	ms.host = &mobileHost{Host: h}
	ms.playing, ms.hudHidden = true, true
	ms.playState = androidhost.PlaybackUpdate{PositionMs: 40_000, DurationMs: 100_000}
	p := &lifecyclePlayer{}
	ms.exo = p
	tt := ui.NewTester(a.MobileView, 400, 800)
	tt.Frame()
	drag := func(from, to ui.Point, cancel bool) {
		t.Helper()
		tt.FingerDown(from)
		tt.FingerMove(to)
		if len(p.seeks) > 0 {
			t.Fatal("seek before release")
		}
		if cancel {
			tt.FingerCancel()
		} else {
			tt.FingerUp(to)
		}
		tt.Frame()
	}
	left, right := ui.Point{X: 80, Y: 300}, ui.Point{X: 280, Y: 310}
	tt.FingerDown(left)
	tt.FingerMove(right)
	if !tt.HasText("01:30 / 01:40") {
		t.Fatalf("missing time preview %v", tt.Texts())
	}
	ms.playState.PositionMs += 5000
	tt.FingerUp(right)
	if len(p.seeks) != 1 || p.seeks[0] != 90000 || !ms.hudHidden {
		t.Fatalf("release seeks %v, hidden %v", p.seeks, ms.hudHidden)
	}
	p.seeks = nil
	drag(left, right, true)
	up := ui.Point{X: 80, Y: 100}
	drag(left, up, false)
	if len(h.brightness) > 0 {
		t.Fatal("vertical gestures enabled by default")
	}
	a.prefs.Gestures.Vertical = true
	drag(left, up, true)
	if len(h.brightness) < 2 || h.brightness[len(h.brightness)-1] != -1 {
		t.Fatalf("cancelled light %v", h.brightness)
	}
	drag(left, up, false)
	if h.brightness[len(h.brightness)-1] != 75 {
		t.Fatal(h.brightness)
	}
	a.beginPlaybackLevels()
	if ms.brightness != 0 {
		t.Fatal("remembered brightness by default")
	}
	a.prefs.Gestures.RememberLight = true
	drag(left, up, false)
	swipe := func(x, y, toX, toY float32) {
		tt.FingerDown(ui.Point{X: x, Y: y})
		tt.FingerMove(ui.Point{X: toX, Y: toY})
		tt.FingerUp(ui.Point{X: toX, Y: toY})
	}
	swipe(300, 180, 300, 580)
	if len(p.volumes) != 1 || p.volumes[0] != 50 || loadPrefs(a.dir).Gestures.Volume != nil {
		t.Fatal("volume", p.volumes)
	}
	a.prefs.Gestures.RememberVolume = true
	swipe(300, 180, 300, 780)
	a.prefs = loadPrefs(a.dir)
	a.beginPlaybackLevels()
	if ms.volume != 0 || ms.brightness != 75 {
		t.Fatalf("memory after reload: %d %d", ms.volume, ms.brightness)
	}
	swipe(380, 200, 5, 200)
	swipe(5, 200, 380, 200)
	// A second drag starts at the committed zero position, even before a playback tick.
	swipe(5, 200, 80, 200)
	if len(p.seeks) != 3 || p.seeks[0] != 0 || p.seeks[1] != 93750 || p.seeks[2] != 100000 {
		t.Fatalf("bounds %v", p.seeks)
	}
	ms.lockControl = true
	swipe(80, 200, 320, 200)
	ms.lockControl = false
	a.prefs.Gestures.DisableSeek = true
	swipe(80, 200, 320, 200)
	if len(p.seeks) != 3 {
		t.Fatal("seek despite lock or disabled gesture")
	}
	a.mobileBack()
	if h.brightness[len(h.brightness)-1] != -1 {
		t.Fatal("brightness not restored")
	}
}

// Pause records each request sent to the native player.
func (p *lifecyclePlayer) Pause() { p.pauses++ }

// Close records release of the native view.
func (p *lifecyclePlayer) Close() error {
	p.closes++
	return nil
}

// TestMobileBackgroundAndBackFlushOnce checks progress persistence and native playback transitions.
func TestMobileBackgroundAndBackFlushOnce(t *testing.T) {
	a, node := newTestApp(t, false)
	ms := a.ensureMobile()
	player := &lifecyclePlayer{}
	ms.exo, ms.playing = player, true
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	ms.playState = androidhost.PlaybackUpdate{Playing: true, PositionMs: 32000, DurationMs: 96000}
	a.onMobileBackground()
	progress, err := node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || progress.PositionMs != 32000 || player.pauses != 1 || !ms.playing {
		t.Fatalf("background progress %+v, pauses %d, screen open %t: %v", progress, player.pauses, ms.playing, err)
	}
	ms.playState.PositionMs = 51000
	a.mobileBack()
	progress, err = node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || progress.PositionMs != 51000 || player.pauses != 2 || ms.playing {
		t.Fatalf("exit progress %+v, pauses %d, screen open %t: %v", progress, player.pauses, ms.playing, err)
	}
	a.closeMobileExo()
	a.closeMobileExo()
	if player.closes != 1 {
		t.Fatalf("released the native view %d times", player.closes)
	}
}

// TestPlaybackStateAwakeTransitions checks the display request across Media3 events and app lifecycle changes.
func TestPlaybackStateAwakeTransitions(t *testing.T) {
	a, _ := newTestApp(t, false)
	awake, releases := 0, 0
	a.keepAwakeFn = func(reason string, display bool) func() {
		if reason == "" || !display {
			t.Fatalf("invalid display request reason=%q display=%t", reason, display)
		}
		awake++
		return func() { releases++ }
	}
	ms := a.ensureMobile()
	ms.playing, ms.hudHidden = true, true
	ms.exo = &lifecyclePlayer{}
	play := androidhost.PlaybackUpdate{Playing: true, PositionMs: 1000, DurationMs: 10000}
	a.handleMobilePlaybackUpdate(play)
	a.handleMobilePlaybackUpdate(play)
	if awake != 1 || releases != 0 {
		t.Fatalf("play acquired awake=%d releases=%d", awake, releases)
	}
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 2000, DurationMs: 10000})
	if releases != 1 {
		t.Fatalf("pause releases=%d", releases)
	}
	a.handleMobilePlaybackUpdate(play)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: false, PositionMs: 10000, DurationMs: 10000})
	if awake != 2 || releases != 2 {
		t.Fatalf("completion awake=%d releases=%d", awake, releases)
	}
	a.handleMobilePlaybackUpdate(play)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, Error: "decoder failed"})
	if awake != 3 || releases != 3 {
		t.Fatalf("error awake=%d releases=%d", awake, releases)
	}
	ms.hudHidden = true
	a.handleMobilePlaybackUpdate(play)
	a.onMobileBackground()
	a.handleMobilePlaybackUpdate(play)
	if awake != 4 || releases != 4 {
		t.Fatalf("late background tick awake=%d releases=%d", awake, releases)
	}
	ms.background = false
	a.handleMobilePlaybackUpdate(play)
	a.mobileBack()
	a.handleMobilePlaybackUpdate(play)
	if awake != 5 || releases != 5 {
		t.Fatalf("late tick after Back awake=%d releases=%d", awake, releases)
	}
}

// TestDesktopPlaybackAwakeFollowsVisiblePlayer checks the desktop player and window visibility path.
func TestDesktopPlaybackAwakeFollowsVisiblePlayer(t *testing.T) {
	a, _ := newTestApp(t, false)
	a.prefs.SkippedSetup = true
	awake, releases := 0, 0
	a.keepAwakeFn = func(string, bool) func() { awake++; return func() { releases++ } }
	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 120 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer vp.Close()
	a.page = pagePlayer
	a.playerMediaID = identity.NewLocalMediaID()
	a.playerEdID = identity.NewEditionID()
	a.videoPlayer = vp
	tt := ui.NewTester(a.view, 1000, 700)
	defer tt.Close()
	tt.Frame()
	vp.Play()
	tt.Frame()
	if awake != 1 || releases != 0 {
		t.Fatalf("desktop play awake=%d releases=%d", awake, releases)
	}
	vp.Pause()
	tt.Frame()
	if releases != 1 {
		t.Fatalf("desktop pause releases=%d", releases)
	}
	vp.Play()
	tt.Frame()
	tt.SetWindowHidden(true)
	tt.Frame()
	if releases != 2 {
		t.Fatalf("hidden desktop window releases=%d", releases)
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	if awake != 3 {
		t.Fatalf("visible desktop window reacquire awake=%d", awake)
	}
	a.playerPopped = true
	a.changed()
	pop := ui.NewTester(a.detachedPlayerView, 960, 600)
	defer pop.Close()
	pop.Frame()
	tt.SetWindowHidden(true)
	if awake != 3 || releases != 2 {
		t.Fatalf("main window affected detached playback: %d/%d", awake, releases)
	}
	pop.SetWindowHidden(true)
	if releases != 3 {
		t.Fatalf("hidden detached window releases=%d", releases)
	}
	pop.SetWindowHidden(false)
	a.locked = true
	a.changed()
	if awake != 4 || releases != 4 {
		t.Fatalf("App Lock awake=%d releases=%d", awake, releases)
	}
	a.locked = false
	a.changed()
	vp.Seek(vp.Duration())
	if !vp.Ended() || awake != 5 || releases != 5 {
		t.Fatalf("end of video awake=%d releases=%d", awake, releases)
	}
	vp.Play()
	pop.Frame()
	a.closeVideoPlayer()
	if awake != 6 || releases != 6 {
		t.Fatalf("desktop close awake=%d releases=%d", awake, releases)
	}
}
