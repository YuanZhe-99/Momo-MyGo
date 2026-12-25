package gui

import (
	"fmt"
	"math"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gesturePrefs keeps old profiles on the defaults and distinguishes a saved mute from no saved volume.
type gesturePrefs struct {
	DisableSeek    bool `json:"disableSeek,omitempty"`
	Vertical       bool `json:"vertical,omitempty"`
	RememberLight  bool `json:"rememberLight,omitempty"`
	RememberVolume bool `json:"rememberVolume,omitempty"`
	Brightness     int  `json:"brightness,omitempty"`
	Volume         *int `json:"volume,omitempty"`
}

// mobileGestureSettings keeps the axis and memory choices independent.
func (a *App) mobileGestureSettings(mc mobileColors) {
	m3SectionLabel(mc, L.MobGestures())
	m3Card(mc, "mob-gestures").Children(func() {
		row := func(key string, icon *ui.SVG, label string, get func(gesturePrefs) bool, set func(*gesturePrefs, bool)) {
			a.mobSwitchRow(mc, key, icon, label, func() bool { a.rev.Get(); return get(a.prefs.Gestures) }, func(v bool) {
				p := a.prefs
				set(&p.Gestures, v)
				a.savePrefs(p)
			})
		}
		row("mst-swipe-seek", icForward10, L.MobSwipeSeek(), func(g gesturePrefs) bool { return !g.DisableSeek }, func(g *gesturePrefs, v bool) { g.DisableSeek = !v })
		row("mst-swipe-levels", icSliders, L.MobSwipeLevels(), func(g gesturePrefs) bool { return g.Vertical }, func(g *gesturePrefs, v bool) { g.Vertical = v })
		row("mst-save-light", icSun, L.MobRememberLight(), func(g gesturePrefs) bool { return g.RememberLight }, func(g *gesturePrefs, v bool) {
			g.RememberLight = v
			if !v {
				g.Brightness = 0
			} else if g.Brightness <= 0 && a.mobile != nil && a.mobile.brightness > 0 {
				g.Brightness = min(a.mobile.brightness, 100)
			}
		})
		row("mst-save-volume", icVolume, L.MobRememberVolume(), func(g gesturePrefs) bool { return g.RememberVolume }, func(g *gesturePrefs, v bool) {
			g.RememberVolume = v
			if !v {
				g.Volume = nil
			} else if g.Volume == nil {
				cur := 100
				if a.mobile != nil {
					cur = min(100, max(0, a.mobile.volume))
				}
				g.Volume = &cur
			}
		})
	})
}

// beginPlaybackLevels applies saved values once per video, preserving changes through source switches.
func (a *App) beginPlaybackLevels() {
	ms := a.mobile
	g := a.prefs.Gestures
	ms.volume, ms.brightness = 100, 0
	if g.RememberLight && g.Brightness > 0 {
		ms.brightness = min(g.Brightness, 100)
	}
	if g.RememberVolume && g.Volume != nil {
		ms.volume = min(100, max(0, *g.Volume))
	}
}

// restoreWindowBrightness removes the activity override without changing the device's brightness setting.
func (a *App) restoreWindowBrightness() {
	if ms := a.mobile; ms != nil && ms.host != nil && ms.brightness > 0 {
		ms.host.SetWindowBrightness(-1)
	}
}

const (
	swipeThreshold  = 10
	swipeSeekSpanMs = 120_000
	swipeLight      = "light"
	swipeVolume     = "volume"
	swipeSeek       = "seek"
)

// playerSwipe holds the origin and locked direction of a single captured pointer.
type playerSwipe struct {
	down, moved                 bool
	x, y                        float32
	kind                        string
	startMs, targetMs, duration int64
	initial, base               int
	feedback                    string
}

// cancelPlayerSwipe rolls back live level previews and drops pending seeks.
func (a *App) cancelPlayerSwipe() {
	ms := a.mobile
	if ms == nil || !ms.swipe.down {
		return
	}
	g := ms.swipe
	switch g.kind {
	case swipeLight:
		ms.brightness = g.initial
		if ms.host != nil {
			if g.initial == 0 {
				ms.host.SetWindowBrightness(-1)
			} else {
				ms.host.SetWindowBrightness(g.initial)
			}
		}
	case swipeVolume:
		ms.volume = g.initial
		if ms.exo != nil {
			ms.exo.SetVolume(ms.volume)
		}
	}
	ms.swipe = playerSwipe{}
}

// mobilePlayerPointer chooses one axis after touch slop. Playback ticks never move the origin.
// A horizontal drag previews only, so a remote stream receives one seek on release.
func (a *App) mobilePlayerPointer(ev ui.PointerEvent, width, height float32) {
	ms := a.mobile
	g := &ms.swipe
	if ev.Kind == ui.PointerPress {
		a.cancelPlayerSwipe()
		*g = playerSwipe{down: true, x: ev.X, y: ev.Y, startMs: ms.playState.PositionMs, duration: ms.playState.DurationMs}
		a.cancelMobileHUDTimer()
		a.touchActivity()
		return
	}
	if !g.down {
		return
	}
	if ev.Kind == ui.PointerCancel || width <= 0 || height <= 0 || ms.background || !ms.playing {
		a.cancelPlayerSwipe()
		a.scheduleMobileHUDHide()
		a.changed()
		return
	}
	dx, dy := float64(ev.X-g.x), float64(g.y-ev.Y)
	if !g.moved && max(math.Abs(dx), math.Abs(dy)) >= swipeThreshold {
		g.moved = true
		if !ms.lockControl && !ms.modeOpen && !ms.tracksOpen && ms.playErr == "" && ms.playState.Error == "" && !a.locked {
			if math.Abs(dx) >= math.Abs(dy) {
				if !a.prefs.Gestures.DisableSeek && g.duration > 0 {
					g.kind = swipeSeek
				}
			} else if a.prefs.Gestures.Vertical {
				if g.x < width/2 {
					g.kind, g.initial, g.base = swipeLight, ms.brightness, ms.brightness
					if g.base == 0 && ms.host != nil {
						g.base = ms.host.SystemBrightness()
					}
				} else {
					g.kind, g.initial, g.base = swipeVolume, ms.volume, ms.volume
				}
			}
		}
	}
	end := ev.Kind == ui.PointerRelease
	old := g.feedback
	switch g.kind {
	case swipeSeek:
		delta := int64(math.Round(dx / float64(width) * float64(min(g.duration, swipeSeekSpanMs))))
		g.targetMs = min(g.duration, max(0, g.startMs+delta))
		g.feedback = fmtDurationMs(g.targetMs) + " / " + fmtDurationMs(g.duration)
		if end && ms.exo != nil {
			a.mobileSeekTo(g.targetMs)
		}
	case swipeLight, swipeVolume:
		level := min(100, max(0, g.base+int(math.Round(dy*100/float64(height)))))
		p := a.prefs
		if g.kind == swipeLight {
			level = max(1, level)
			if ms.brightness != level && ms.host != nil {
				ms.host.SetWindowBrightness(level)
			}
			ms.brightness = level
			g.feedback = fmt.Sprintf("%s  %d%%", L.MobBrightness(), level)
			if end && p.Gestures.RememberLight {
				p.Gestures.Brightness = level
				a.savePrefs(p)
			}
		} else {
			if ms.volume != level && ms.exo != nil {
				ms.exo.SetVolume(level)
			}
			ms.volume = level
			g.feedback = fmt.Sprintf("%s  %d%%", L.PlayerVolume(), level)
			if end && p.Gestures.RememberVolume {
				p.Gestures.Volume = &level
				a.savePrefs(p)
			}
		}
	}
	if end {
		*g = playerSwipe{moved: g.moved}
		a.scheduleMobileHUDHide()
	}
	if g.feedback != old {
		a.changed()
	}
}

// mobileSwipeFeedback overlays the preview while leaving the video surface mounted.
func (a *App) mobileSwipeFeedback(fg, bg s.Color) {
	show(a, func() string { return a.mobile.swipe.feedback }, func(text string) {
		if text == "" {
			return
		}
		ui.Box().Key("mob-swipe-feedback").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(text).Style(s.Padding(12, 20), s.Radius(mobilePillRadius), s.Background(bg), s.TextColor(fg), s.FontSize(16), s.FontWeight(600), s.FontFeatures("tnum"))
		})
	})
}
