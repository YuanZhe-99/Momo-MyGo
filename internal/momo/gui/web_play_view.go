package gui

import (
	"errors"
	"fmt"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const webControlIcon = 20

var (
	webPlayerText  = s.Hex("#FFFFFF")
	webPlayerHover = s.RGBA(255, 255, 255, 0.16)
)

// webPlayerPage mounts one native surface per decoder. Only the controls react
// to loading, pause and menu changes. Clock ticks update their own signals.
func (a *App) webPlayerPage(mobile bool) bool {
	if !a.webPlayerActive() {
		return false
	}
	show(a, func() *webPlayerState { return a.webPlayer }, func(p *webPlayerState) {
		if p == nil {
			return
		}
		c := ui.Current()
		iconButton := func(key string, icon *ui.SVG, label string, click func()) {
			control := playerHudIconBtn(key, icon, label, webControlIcon, webPlayerText, webPlayerHover, click)
			if mobile {
				control.Style(s.Size(onlineTouchH))
			}
		}
		if !mobile {
			ui.Watch(c.WindowHidden().Get, func(hidden, _ bool) {
				if hidden {
					a.pauseWebPlayer()
				}
			})
			ui.Shortcut(0, ui.KeyF, func() { a.webFullscreen(p, !p.fullscreen) })
			ui.Shortcut(0, ui.KeySpace, func() { a.toggleWebPlayback(p) })
			ui.Shortcut(0, ui.KeyLeft, func() { a.seekWeb(p, p.position-10*time.Second) })
			ui.Shortcut(0, ui.KeyRight, func() { a.seekWeb(p, p.position+10*time.Second) })
		}
		ui.Column().Key("web-player").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(mobilePlayerBg), s.TextColor(webPlayerText), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(onlineSmallGap, onlineGap), s.Align(s.Center), s.Gap(onlineGap), s.NoShrink(true)).Children(func() {
				iconButton("web-play-back", icArrowLeft, L.ActionBack(), func() { a.webPlayerBack() })
				ui.Text(func() string {
					a.rev.Get()
					if a.prefs.PrivacyBlur {
						return L.PrivacyHiddenTitle()
					}
					return p.title
				}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontWeight(600))
				ui.Text(siteLabel(p.ref.AdapterID)).Style(s.FontSize(fontSmall), s.NoShrink(true))
			})
			ui.Box().Key("web-stage").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				show(a, func() any {
					if p.vp != nil {
						return p.vp
					}
					return p.exo
				}, func(_ any) {
					if p.exo != nil {
						ui.NativeView(p.exo).Key("web-exo").Style(s.Width(s.Fill), s.Height(s.Fill))
						return
					}
					vp := p.vp
					if vp == nil {
						return
					}
					ui.Video(vp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					post := c.Post
					ui.Effect(func() {
						ready, failed := vp.Ready(), vp.Err() != nil
						playing, buffering, ended := vp.IsPlaying(), vp.Buffering(), vp.Ended()
						pos, dur := vp.Position(), vp.Duration()
						post(func() {
							if a.webPlayer != p || p.vp != vp {
								return
							}
							if failed {
								a.webFailure(p, webmedia.ErrNetwork)
								return
							}
							if ready {
								a.observeWebPosition(p, pos, dur, playing, buffering, ended, time.Now())
							}
						})
					})
				})
				show(a, func() uint64 { return a.rev.Get() }, func(uint64) {
					switch {
					case p.website.View() != nil:
						ui.WebView(p.website.View()).Key("website-player").Style(s.Width(s.Fill), s.Height(s.Fill))
					case p.menu:
						ui.ScrollView().Key("web-play-options").Style(s.Position(s.Absolute), s.Right(onlineGap), s.Bottom(onlineGap), s.MaxHeight(onlineSheetW), s.Top(onlineGap), s.Padding(onlineGap), s.Background(mobilePlayerBg), s.Gap(onlineSmallGap)).Children(func() {
							ui.Text(L.PlayerQualityAndSource()).Style(s.FontWeight(600))
							for i, choice := range p.choices {
								label := fmt.Sprintf("%s %d", L.WebPlayChoice(), i+1)
								if choice.Label != "" {
									label += " · " + choice.Label
								}
								opt := btnOpts{key: fmt.Sprint("web-play-choice-", i), label: label, wide: true}
								if i == p.selected {
									opt.icon, opt.variant = icCheck, btnPrimary
								}
								opt.onClick = func() {
									if i == p.selected && p.problem == nil && (p.vp != nil || p.exo != nil) {
										p.menu = false
										a.changed()
										return
									}
									p.retried = false
									a.openWebStream(p, p.choices, i)
								}
								btn(a.pal(), opt).AccessSelected(i == p.selected).Style(s.Height(onlineTouchH))
							}
						})
					case p.problem != nil:
						label := onlineError(p.problem)
						if errors.Is(p.problem, webmedia.ErrWebsite) {
							label = L.WebPlayFailed()
						} else if errors.Is(p.problem, online.ErrExpired) {
							label = L.WebPlayExpired()
						}
						ui.Column().Style(s.MaxWidth(onlineSheetW), s.Padding(onlinePad), s.Align(s.Center), s.Gap(onlineGap)).Children(func() {
							ui.Text(label).Style(s.Width(s.Fill))
							ui.Row().Style(s.Wrap(true), s.Gap(onlineGap), s.Justify(s.Center)).Children(func() {
								retry := func() { p.retried = false; a.openWebStream(p, nil, 0) }
								a.siteVerification(p.ref.AdapterID, p.problem, &p.cancel, retry)
								site := btnOpts{key: "web-play-site", label: L.WebPlaySite(), onClick: func() { a.openExternalHTTP(a.siteClient().PageURL(p.ref)) }}
								again := btnOpts{key: "web-play-retry", label: L.ActionRetry(), onClick: retry}
								if errors.Is(p.problem, webmedia.ErrWebsite) {
									site.variant = btnPrimary
								} else {
									again.variant = btnPrimary
								}
								btn(a.pal(), again).Style(s.Height(onlineTouchH))
								btn(a.pal(), site).Style(s.Height(onlineTouchH))
							})
						})
					case p.suspended:
						btn(a.pal(), btnOpts{key: "web-play-resume", label: L.PlayerPlay(), icon: icPlayFilled, variant: btnPrimary, onClick: func() { a.toggleWebPlayback(p) }}).Style(s.Height(onlineTouchH))
					case p.vp == nil && p.exo == nil:
						if p.retried {
							ui.Text(L.WebPlayRefresh())
						} else {
							ui.Text(L.WebLoading())
						}
					case p.buffering && !p.paused:
						ui.Text(L.WebPlayBuffer()).Style(s.Position(s.Absolute), s.Background(mobilePlayerBg), s.Padding(onlineGap))
					}
				})
			})
			show(a, func() uint64 { return a.rev.Get() }, func(uint64) {
				loaded := p.vp != nil || p.exo != nil
				if !loaded && len(p.choices) == 0 {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(onlineGap), s.NoShrink(true)).Children(func() {
					if loaded {
						ui.Slider(p.seek, 0, 1).Key("web-play-seek").Label(L.PlayerTitle()).Style(s.Width(s.Fill)).OnChange(func() { a.seekWeb(p, time.Duration(p.seek.Peek()*float64(p.duration))) })
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
						if loaded {
							icon, label := icPause, L.PlayerPause()
							if p.paused || p.ended {
								icon, label = icPlayFilled, L.PlayerPlay()
							}
							iconButton("web-play-toggle", icon, label, func() { a.toggleWebPlayback(p) })
							if !mobile && p.vp != nil {
								icon, label := icVolume, L.PlayerMute()
								if p.vp.Muted() {
									icon, label = icVolumeX, L.PlayerUnmute()
								}
								iconButton("web-play-volume", icon, label, func() {
									p.vp.SetMuted(!p.vp.Muted())
									a.persistDesktopPlayerVolume(p.vp.Volume(), p.vp.Muted(), true)
									a.changed()
								})
							}
						}
						ui.Text(p.clock.Get).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontSmall))
						if i := p.selected; i < len(p.choices) {
							ui.Text(p.choices[i].Label).Style(s.FontSize(fontSmall))
						}
						iconButton("web-play-menu", icSliders, L.PlayerQualityAndSource(), a.act(func() { p.menu = !p.menu }))
						icon, label := icMaximize, L.PlayerFullscreen()
						if p.fullscreen {
							icon, label = icMinimize, L.PlayerExitFullscreen()
						}
						iconButton("web-play-full", icon, label, func() { a.webFullscreen(p, !p.fullscreen) })
					})
				})
			})
		})
	})
	return true
}
