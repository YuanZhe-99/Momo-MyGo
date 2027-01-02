package gui

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// webMark is a session-only position, scoped to one site, item and advertised duration.
type webMark struct{ position, duration time.Duration }

// webPlayerState owns one film's decoders and the currently authorized lookup.
// All fields are UI-thread owned. A replacement cancels the old context before
// closing native handles so even callbacks queued during Close are obsolete.
type webPlayerState struct {
	ref                                          online.Ref
	title, locale                                string
	advertised                                   time.Duration
	position, duration                           time.Duration
	seek                                         *ui.Signal[float64]
	clock                                        *ui.Signal[string]
	ctx                                          context.Context
	cancel                                       context.CancelFunc
	choices                                      []online.Stream
	selected                                     int
	rate                                         float64
	problem                                      error
	menu, fullscreen, wasFull, relatedHidden     bool
	paused, buffering, ended, retried, suspended bool
	pending                                      bool
	seekAt                                       time.Time
	seekTries                                    int
	vp                                           *ui.VideoPlayer
	website                                      mediagui.WebsitePlayer
	exo                                          androidhost.ExoPlayerView
	sub                                          io.Closer
}

// webPlayerActive reports whether web playback covers its originating page.
func (a *App) webPlayerActive() bool { return a.webPlayer != nil }

// embedded reports whether the site's own controls currently own input and playback.
func (p *webPlayerState) embedded() bool {
	return p.website.View() != nil || p.website.AndroidView() != nil
}

// webPlayerFullscreen requests the shell's edge-to-edge player surface.
func (a *App) webPlayerFullscreen() bool { return a.webPlayerActive() && a.webPlayer.fullscreen }

// webResume returns only an exact session match. Completed videos replay from the start.
func (a *App) webResume(item webmedia.Film) time.Duration {
	if a.online == nil || a.locked {
		return 0
	}
	mark := a.online.positions[item.Ref]
	if mark.duration != item.Duration {
		return 0
	}
	return mark.position
}

// playWeb starts resolution on request and keeps the detail page's language for retries and handoff.
func (a *App) playWeb(item webmedia.Film, locale string) {
	if a.locked || a.ctx.Err() != nil || !webmedia.ValidFilmRef(item.Ref) || !a.siteClient().Enabled(item.Ref.AdapterID) || a.mobile != nil && a.mobile.background {
		return
	}
	a.closeWebPlayer()
	if a.mobile != nil {
		a.beginPlaybackLevels()
	}
	if a.playerPopped && a.videoPlayer != nil {
		a.videoPlayer.Pause()
		a.savePlayerProgress()
	}
	title, _ := filmCaption(item)
	p := &webPlayerState{ref: item.Ref, title: title, locale: locale, advertised: item.Duration, position: a.webResume(item), duration: item.Duration, rate: 1, clock: ui.NewSignal(""), seek: ui.NewSignal(0.0)}
	a.webPlayer = p
	p.updateClock()
	a.openWebStream(p, nil, 0)
}

// release drops this decoder and its entire relay, including pending HTTP requests.
func (p *webPlayerState) release() {
	p.website.Close()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if p.sub != nil {
		_ = p.sub.Close()
		p.sub = nil
	}
	if p.exo != nil {
		p.exo.Pause()
		_ = p.exo.Close()
		p.exo = nil
	}
	if p.vp != nil {
		p.vp.Close()
		p.vp = nil
	}
	p.buffering = false
}

// openWebStream either picks a checked option or refreshes the same item and
// matches its quality label. A rapid second choice supersedes the first one.
func (a *App) openWebStream(p *webPlayerState, choices []online.Stream, index int) {
	if a.webPlayer != p || a.locked || a.ctx.Err() != nil || a.mobile != nil && a.mobile.background {
		return
	}
	p.release()
	a.setPlaybackAwake(false)
	p.problem, p.menu, p.suspended = nil, false, false
	p.pending, p.seekAt, p.seekTries = p.position > 0, time.Time{}, 0
	ctx, cancel := context.WithCancel(a.ctx)
	p.ctx, p.cancel = ctx, cancel
	client, ref, locale := a.siteClient(), p.ref, p.locale
	var preferred online.Stream
	if choices != nil {
		p.selected = index
	}
	if p.selected < len(p.choices) {
		preferred = p.choices[p.selected]
	}
	a.changed()
	a.async(func() {
		if ctx.Err() != nil {
			return
		}
		var err error
		if len(choices) == 0 || choices[index].Validate(time.Now()) != nil {
			choices, err = client.ResolvePlayback(ctx, online.PlaybackRequest{Item: ref, Locale: locale})
			index = 0
			for i, s := range choices {
				if s.Label == preferred.Label && s.Format == preferred.Format {
					index = i
					break
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		var addr string
		if err == nil && len(choices) == 0 {
			err = webmedia.ErrWebsite
		}
		if err == nil {
			addr, err = client.ServeStream(ctx, ref.AdapterID, choices[index], func(cause error) {
				a.laterQuiet(func() {
					if ctx.Err() == nil && a.webPlayer == p {
						a.webFailure(p, cause)
					}
				})
			})
		}
		a.laterQuiet(func() {
			if ctx.Err() != nil || a.webPlayer != p || a.locked || !client.Enabled(ref.AdapterID) {
				cancel()
				return
			}
			if err != nil {
				a.webFailure(p, err)
				return
			}
			p.choices, p.selected = choices, index
			a.attachWebDecoder(p, addr)
		})
	})
}

// attachWebDecoder keeps library IDs, peer progress hooks and external players out
// of online playback. Media3 gets the initial position with the load command.
func (a *App) attachWebDecoder(p *webPlayerState, addr string) {
	p.buffering = true
	if ms := a.mobile; ms != nil {
		v, err := androidhost.NewExoPlayerView()
		if err != nil || v == nil {
			a.webFailure(p, webmedia.ErrWebsite)
			return
		}
		p.exo = v
		ctx := p.ctx
		v.SetVolume(ms.volume)
		v.Load(addr, p.position.Milliseconds())
		if p.rate != 1 {
			v.SetSpeed(p.rate)
		}
		if p.paused {
			v.Pause()
		}
		p.sub = v.WatchPlayback(func(upd androidhost.PlaybackUpdate) {
			a.laterQuiet(func() {
				if ctx.Err() != nil || a.webPlayer != p {
					return
				}
				if upd.Error != "" {
					a.webFailure(p, webmedia.ErrNetwork)
					return
				}
				ended := upd.DurationMs > 0 && upd.PositionMs >= upd.DurationMs
				a.observeWebPosition(p, time.Duration(upd.PositionMs)*time.Millisecond, time.Duration(upd.DurationMs)*time.Millisecond, upd.Playing, !upd.Playing && !p.paused && !ended, ended, ms.now())
			})
		})
	} else {
		vp, err := video.OpenURL(addr)
		if err != nil {
			a.webFailure(p, webmedia.ErrWebsite)
			return
		}
		p.vp = vp
		if p.rate != 1 {
			vp.SetRate(p.rate)
		}
		if p.pending {
			vp.SetVolume(0)
		} else {
			a.applyDesktopPlayerVolume(vp)
		}
		if p.paused {
			vp.Pause()
		} else {
			vp.Play()
		}
	}
	a.changed()
}

// webFailure retries transient failures once and hands website-only playback
// to the original film page. Login challenges stay in the verification flow
// so the app can retry with the approved session.
func (a *App) webFailure(p *webPlayerState, err error) {
	if a.webPlayer != p || p.suspended || p.embedded() || a.locked || a.ctx.Err() != nil || !a.siteClient().Enabled(p.ref.AdapterID) {
		return
	}
	if !p.retried && (errors.Is(err, online.ErrExpired) || errors.Is(err, webmedia.ErrNetwork)) {
		p.retried = true
		a.openWebStream(p, nil, 0)
		return
	}
	p.release()
	p.problem = err
	a.setPlaybackAwake(false)
	if errors.Is(err, webmedia.ErrWebsite) {
		p.choices, p.menu = nil, false
		a.websitePlayback(p)
	}
	a.changed()
}

// websitePlayback opens only the selected film, never an extracted stream or
// arbitrary redirect. The untrusted view has no app bridge, popups or shared cookies.
func (a *App) websitePlayback(p *webPlayerState) {
	if a.screenLocked || a.suspended || a.quitting || a.mobile != nil && a.mobile.background || a.window != nil && (!a.window.IsVisible() || a.window.IsMinimized()) {
		return
	}
	target := a.siteClient().PageURL(p.ref, p.locale)
	if target == "" {
		return
	}
	p.website.Selector = webmedia.PlayerSelector(p.ref.AdapterID)
	err := p.website.Open(a.window, a.siteClient().Client, p.ref.AdapterID, target, a.getManageState().openExternalFn, a.laterQuiet, func(reason error) {
		if a.webPlayer == p {
			p.problem = reason
			a.changed()
		}
	})
	if err == nil && a.webPlayer == p {
		if !p.embedded() {
			a.closeWebPlayer()
		} else {
			p.problem = nil
		}
	}
}

// updateClock changes just the timeline signals, leaving the native surface mounted.
func (p *webPlayerState) updateClock() {
	p.clock.Set(formatClock(p.position) + " / " + formatClock(p.duration))
	if p.duration > 0 {
		p.seek.Set(min(1, float64(p.position)/float64(p.duration)))
	}
}

// observeWebPosition ignores early zeroes and stale pre-seek ticks in either
// direction. Only an explicit seek or replay can rewind a running timeline.
func (a *App) observeWebPosition(p *webPlayerState, pos, dur time.Duration, playing, buffering, ended bool, now time.Time) {
	if a.webPlayer != p || p.ctx.Err() != nil {
		return
	}
	if dur > 0 {
		p.duration = dur
	}
	// A native backend may optimistically echo Seek before dropping to zero.
	// Reassert the last accepted position even after that early acknowledgement.
	if !p.pending && !ended && !buffering && pos < p.position-time.Second {
		p.pending = true
	}
	if p.pending {
		if p.duration > 0 && p.position > p.duration {
			p.position = max(0, p.duration-time.Second)
		}
		if p.vp != nil && p.seekAt.IsZero() || pos < p.position-time.Second || pos > p.position+3*time.Second {
			if p.seekAt.IsZero() || now.Sub(p.seekAt) > time.Second {
				if p.seekTries >= 5 {
					a.webFailure(p, webmedia.ErrWebsite)
					return
				}
				p.seekAt = now
				p.seekTries++
				if p.vp != nil {
					p.vp.Seek(p.position)
					a.applyDesktopPlayerVolume(p.vp)
				} else if p.exo != nil {
					p.exo.SeekTo(p.position.Milliseconds())
				}
			}
			return
		}
		p.pending, p.seekTries = false, 0
	}
	p.position = max(pos, p.position)
	if p.duration > 0 {
		p.position = min(p.duration, p.position)
	}
	p.updateClock()
	a.setPlaybackAwake(playing && !p.paused && !ended && !buffering)
	if p.ended != ended || p.buffering != buffering {
		p.ended, p.buffering = ended, buffering
		a.changed()
	}
}

// seekWeb submits the latest target immediately, including a deliberate seek to zero.
func (a *App) seekWeb(p *webPlayerState, pos time.Duration) {
	if a.webPlayer != p || p.embedded() || p.duration <= 0 {
		return
	}
	p.position = max(0, min(pos, p.duration))
	p.pending, p.ended, p.seekTries = true, false, 1
	p.seekAt = time.Now()
	p.updateClock()
	if p.vp != nil {
		if p.vp.Ready() {
			p.vp.Seek(p.position)
			a.applyDesktopPlayerVolume(p.vp)
		} else {
			p.seekAt = time.Time{}
			p.vp.SetVolume(0)
		}
	} else if p.exo != nil {
		p.exo.SeekTo(p.position.Milliseconds())
	}
}

// cycleWebSpeed uses the library player's speed choices, keeping the selection
// local to this film across quality changes and connection retries.
func (a *App) cycleWebSpeed(p *webPlayerState) {
	if a.webPlayer != p || p.vp == nil && p.exo == nil {
		return
	}
	for i, rate := range a.playerRates {
		if rate == p.rate {
			p.rate = a.playerRates[(i+1)%len(a.playerRates)]
			if p.vp != nil {
				p.vp.SetRate(p.rate)
			} else {
				p.exo.SetSpeed(p.rate)
			}
			a.changed()
			return
		}
	}
}

// toggleWebPlayback resumes a paused player or re-resolves after suspension.
func (a *App) toggleWebPlayback(p *webPlayerState) {
	if a.webPlayer != p || p.embedded() {
		return
	}
	if p.ended {
		a.seekWeb(p, 0)
		p.paused = true
	}
	p.paused = !p.paused
	if p.paused {
		if p.vp != nil {
			p.vp.Pause()
		} else if p.exo != nil {
			p.exo.Pause()
		}
		a.setPlaybackAwake(false)
	} else if p.suspended || p.selected < len(p.choices) && p.choices[p.selected].Validate(time.Now()) != nil {
		p.retried = false
		a.openWebStream(p, nil, 0)
	} else if p.vp != nil {
		p.vp.Play()
	} else if p.exo != nil {
		p.exo.Play()
	}
	a.changed()
}

// pauseWebPlayer cancels in-flight lookup and media reads in the background.
// A deliberate Play resolves a new address when the user returns.
func (a *App) pauseWebPlayer() {
	if p := a.webPlayer; p != nil && !p.suspended {
		p.release()
		p.choices, p.paused, p.suspended, p.menu = nil, true, true, false
		a.setPlaybackAwake(false)
		a.changed()
	}
}

// webFullscreen keeps the original desktop window state and mobile system bars.
func (a *App) webFullscreen(p *webPlayerState, on bool) {
	p.fullscreen = on
	if a.mobile != nil {
		a.setMobileImmersive(on)
	} else if w := a.window; w != nil {
		if on {
			p.wasFull = w.IsFullScreen()
		}
		if !p.wasFull {
			w.SetFullScreen(on)
		}
	}
	a.changed()
}

// closeWebPlayer retires this playback without changing its caller's navigation path.
func (a *App) closeWebPlayer() {
	p := a.webPlayer
	if p == nil {
		return
	}
	if p.fullscreen {
		a.webFullscreen(p, false)
	}
	p.release()
	a.webPlayer = nil
	a.setPlaybackAwake(false)
	if o := a.online; o != nil {
		if p.position > 0 && !p.ended && (p.duration <= 0 || float64(p.position)/float64(p.duration) < 0.95) {
			if o.positions == nil {
				o.positions = make(map[online.Ref]webMark)
			}
			o.positions[p.ref] = webMark{p.position, p.advertised}
		} else {
			delete(o.positions, p.ref)
		}
	}
}

// webPlayerBack dismisses one layer at a time, preserving the original film route.
func (a *App) webPlayerBack() bool {
	p := a.webPlayer
	if p == nil {
		return false
	}
	switch {
	case p.menu:
		p.menu = false
	case p.fullscreen:
		a.webFullscreen(p, false)
	default:
		a.closeWebPlayer()
	}
	a.changed()
	return true
}
