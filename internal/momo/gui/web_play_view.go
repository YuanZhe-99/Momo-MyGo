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

const (
	webControlIcon      = 20
	webRelatedWidth     = 360
	webRelatedCover     = 144
	webRelatedMinHeight = 420
	webRelatedLandscape = 680
	webVolumeWidth      = 80
	webToolbarHeight    = 60
	webPhoneToolbar     = 52
	webControlsHeight   = 80
	webChoiceWidth      = 88
	webFullControlsMin  = 560
)

var (
	webPlayerText  = s.Hex("#FFFFFF")
	webPlayerHover = s.RGBA(255, 255, 255, 0.16)
	webPlayerPanel = s.Hex("#191A21")
	webPlayerMuted = s.Hex("#B6B6C2")
)

// webPlayerPalette keeps the toolbar and recommendations legible when the
// surrounding library uses a light theme.
func (a *App) webPlayerPalette() *palette {
	p := *a.pal()
	p.pane, p.surface2, p.hover = webPlayerPanel, webPlayerHover, webPlayerHover
	p.text, p.muted = webPlayerText, webPlayerMuted
	return &p
}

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
		// Change the arrangement without rebuilding the native surface during resize.
		axis := func() s.Axis {
			size := c.Size().Get()
			if size.Width >= onlineWide || size.Width >= webRelatedLandscape && size.Width > size.Height {
				return s.Horizontal
			}
			return s.Vertical
		}
		// Keep temporary visibility restrictions separate from the viewer's choice.
		relatedDetail := func() *onlineRoute {
			if p.fullscreen || p.suspended || a.prefs.PrivacyBlur || a.online == nil || axis() == s.Vertical && c.Size().Get().Height < webRelatedMinHeight {
				return nil
			}
			r := a.online.top()
			if r == nil || r.film.Ref != p.ref || r.sections["related"] == nil || len(r.sections["related"].films) == 0 {
				return nil
			}
			return r
		}
		toolbarH := float32(webToolbarHeight)
		if mobile {
			toolbarH = webPhoneToolbar
		}
		ui.Column().Key("web-player").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(mobilePlayerBg), s.TextColor(webPlayerText), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(toolbarH), s.Background(webPlayerPanel), s.Padding(0, onlineSmallGap), s.Align(s.Center), s.Gap(onlineSmallGap), s.NoShrink(true)).Children(func() {
				iconButton("web-play-back", icArrowLeft, L.ActionBack(), func() { a.webPlayerBack() })
				ui.Text(func() string {
					a.rev.Get()
					if a.prefs.PrivacyBlur {
						return L.PrivacyHiddenTitle()
					}
					return p.title
				}).Style(s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(fontSection), s.FontWeight(600))
				ui.Text(siteLabel(p.ref.AdapterID)).Style(s.FontSize(fontSmall), s.TextColor(webPlayerMuted), s.NoShrink(true))
				ui.Box().Style(s.Grow(1))
				show(a, func() uint64 { return a.rev.Get() }, func(uint64) {
					if a.online == nil || p.fullscreen {
						return
					}
					r := a.online.top()
					if r == nil || r.film.Ref != p.ref {
						return
					}
					a.loadOnlineFavorites()
					v := onlineView{App: a, o: a.online, p: a.webPlayerPalette(), mobile: mobile}
					v.filmHeart(r.film, "web-play-favorite", "", !mobile).Style(s.Height(onlineTouchH), s.MinWidth(onlineTouchH), s.Padding(0, onlineGap))
				})
				show(a, func() *ui.SVG {
					if relatedDetail() == nil {
						return nil
					}
					hide, expand := icHideRight, icShowRight
					if axis() == s.Vertical {
						hide, expand = icHideBottom, icShowBottom
					}
					if p.relatedHidden {
						return expand
					}
					return hide
				}, func(icon *ui.SVG) {
					if icon == nil {
						return
					}
					label := L.WebHideRelated()
					if p.relatedHidden {
						label = L.WebShowRelated()
					}
					toggle := a.act(func() { p.relatedHidden = !p.relatedHidden })
					if mobile {
						iconButton("web-toggle-related", icon, label, toggle)
					} else {
						btn(a.webPlayerPalette(), btnOpts{key: "web-toggle-related", label: label, icon: icon, variant: btnGhost, onClick: toggle})
					}
				})
				show(a, func() [2]bool { return [2]bool{p.embedded(), p.fullscreen} }, func(_ [2]bool) {
					if !p.embedded() {
						return
					}
					icon, label := icMaximize, L.PlayerFullscreen()
					if p.fullscreen {
						icon, label = icMinimize, L.PlayerExitFullscreen()
					}
					iconButton("web-site-full", icon, label, func() { a.webFullscreen(p, !p.fullscreen) })
				})
			})
			stage := func() {
				ui.Box().Key("web-stage").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					show(a, func() any {
						if v := p.website.View(); v != nil {
							return v
						}
						if v := p.website.AndroidView(); v != nil {
							return v
						}
						if p.vp != nil {
							return p.vp
						}
						return p.exo
					}, func(_ any) {
						if v := p.website.View(); v != nil {
							ui.WebView(v).Key("website-player").Style(s.Width(s.Fill), s.Height(s.Fill))
							return
						}
						if v := p.website.AndroidView(); v != nil {
							ui.NativeView(v).Key("website-android").Style(s.Width(s.Fill), s.Height(s.Fill))
							return
						}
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
						case p.embedded():
							return
						case p.menu:
							height := min(onlineSheetW, onlineTouchH+len(p.choices)*(onlineTouchH+onlineSmallGap))
							ui.ScrollView().Key("web-play-options").Style(s.Position(s.Absolute), s.Right(onlineGap), s.Bottom(onlineGap), s.MaxHeight(height), s.Top(onlineGap), s.Padding(onlineGap), s.Background(webPlayerPanel), s.Radius(radiusCard), s.Gap(onlineSmallGap)).Children(func() {
								ui.Text(L.PlayerQualityAndSource()).Style(s.FontWeight(600))
								for i, choice := range p.choices {
									label := fmt.Sprintf("%s %d", L.WebPlayChoice(), i+1)
									if choice.Label != "" {
										label += " · " + choice.Label
									}
									opt := btnOpts{key: fmt.Sprint("web-play-choice-", i), label: label, wide: true, variant: btnGhost}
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
									btn(a.webPlayerPalette(), opt).AccessSelected(i == p.selected).Style(s.Height(onlineTouchH))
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
									again := btnOpts{key: "web-play-retry", label: L.ActionRetry(), onClick: retry}
									if !errors.Is(p.problem, webmedia.ErrWebsite) {
										again.variant = btnPrimary
									}
									btn(a.pal(), again).Style(s.Height(onlineTouchH))
									if errors.Is(p.problem, webmedia.ErrWebsite) {
										btn(a.pal(), btnOpts{key: "web-play-site", label: L.WebPlaySite(), variant: btnPrimary, onClick: func() { a.openExternalHTTP(a.siteClient().PageURL(p.ref, p.locale)) }}).Style(s.Height(onlineTouchH))
									}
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
					ui.Column().Style(s.Width(s.Fill), s.Padding(onlineSmallGap, onlineGap), s.NoShrink(true)).Children(func() {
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
									vp := p.vp
									roomy := func() bool {
										w := c.Size().Get().Width
										if !p.relatedHidden && axis() == s.Horizontal && relatedDetail() != nil {
											w -= webRelatedWidth
										}
										return w >= webFullControlsMin
									}
									ui.Show(roomy, func() {
										iconButton("web-play-rewind", icRewind10, L.PlayerRewind10(), func() { a.seekWeb(p, p.position-10*time.Second) })
										iconButton("web-play-forward", icForward10, L.PlayerForward10(), func() { a.seekWeb(p, p.position+10*time.Second) })
									})
									icon, label := icVolume, L.PlayerMute()
									if vp.Muted() {
										icon, label = icVolumeX, L.PlayerUnmute()
									}
									iconButton("web-play-volume", icon, label, func() {
										vp.SetMuted(!vp.Muted())
										a.persistDesktopPlayerVolume(a.playerVolSig.Peek(), vp.Muted(), true)
										a.changed()
									})
									ui.Show(roomy, func() {
										ui.Slider(a.playerVolSig, 0, 1).Key("web-play-level").Label(L.PlayerVolume()).Style(s.Width(webVolumeWidth), s.NoShrink(true)).OnChange(func() {
											vol := a.playerVolSig.Peek()
											vp.SetVolume(vol)
											if vol > 0 && vp.Muted() {
												vp.SetMuted(false)
												a.changed()
											}
											a.persistDesktopPlayerVolume(vol, vp.Muted(), false)
										})
									})
								}
							}
							ui.Text(p.clock.Get).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontSmall), s.FontFeatures("tnum"))
							if loaded {
								ui.ButtonBase().Key("web-play-speed").Label(L.PlayerSpeed()).Tooltip(L.PlayerSpeed()).Style(s.Height(onlineTouchH), s.MinWidth(onlineTouchH), s.NoShrink(true), s.Radius(radiusCtl), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(webPlayerHover))).OnClick(func() { a.cycleWebSpeed(p) }).Children(func() {
									ui.Textf("%g×", p.rate).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(webPlayerText))
								})
							}
							menu := a.act(func() { p.menu = !p.menu })
							if i := p.selected; i < len(p.choices) && p.choices[i].Label != "" {
								ui.ButtonBase().Key("web-play-menu").Label(L.PlayerQualityAndSource()).Tooltip(L.PlayerQualityAndSource()).Style(s.Height(onlineTouchH), s.MinWidth(onlineTouchH), s.MaxWidth(webChoiceWidth), s.Radius(radiusCtl), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(webPlayerHover))).OnClick(menu).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
										ui.Text(p.choices[i].Label).Style(s.MaxWidth(webChoiceWidth-onlineSmallGap-fontSmall), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(fontSmall))
										ui.Icon(icChevronDown).Style(s.Size(fontSmall), s.TextColor(webPlayerText))
									})
								})
							} else {
								iconButton("web-play-menu", icSliders, L.PlayerQualityAndSource(), menu)
							}
							icon, label := icMaximize, L.PlayerFullscreen()
							if p.fullscreen {
								icon, label = icMinimize, L.PlayerExitFullscreen()
							}
							iconButton("web-play-full", icon, label, func() { a.webFullscreen(p, !p.fullscreen) })
						})
					})
				})
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(axis), s.Align(s.Stretch)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0)).Children(stage)
				show(a, func() *onlineRoute {
					if p.relatedHidden {
						return nil
					}
					return relatedDetail()
				}, func(r *onlineRoute) {
					if r != nil {
						a.webRecommendations(p, r, mobile, axis)
					}
				})
			})
		})
	})
	return true
}

// webRecommendations reuses the current detail's cards and keeps the decoder out of the scroll view.
func (a *App) webRecommendations(p *webPlayerState, r *onlineRoute, mobile bool, axis func() s.Axis) {
	o := a.online
	section := r.sections["related"]
	v := onlineView{App: a, o: o, p: a.webPlayerPalette(), mobile: mobile}
	c := ui.Current()
	ui.DynamicOn(axis, func(direction s.Axis) {
		panel := ui.Column().Key("web-related").Style(s.NoShrink(true), s.Padding(onlinePad), s.Gap(onlinePad), s.Background(v.p.pane), s.TextColor(v.p.text))
		if direction == s.Horizontal {
			panel.Style(s.Width(webRelatedWidth), s.Height(s.Fill))
		} else {
			panel.Style(s.Width(s.Fill), s.Height(func() float32 {
				size := c.Size().Get()
				header := float32(webToolbarHeight)
				if mobile {
					header = webPhoneToolbar
				}
				return max(size.Height/3, size.Height-size.Width/onlinePosterRatio-header-webControlsHeight)
			}))
		}
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(onlineGap)).Children(func() {
				v.heading(L.WebRelated())
				v.note(fmt.Sprint(len(section.films)))
			})
			ui.ScrollView().Key("web-related-list").TrackScroll(section.scroll).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(filmSmallGap)).Children(func() {
				for _, f := range section.films {
					label := filmCardTitle(f)
					ui.ButtonBase().Key("web-related-"+f.Ref.ItemID).Label(label).Style(s.Width(s.Fill), s.NoShrink(true), s.Radius(radiusCard), s.Hover(s.Background(v.p.hover))).OnClick(a.act(func() {
						if a.webPlayer != p || a.online != o || o.top() != r || f.Ref.AdapterID != p.ref.AdapterID || a.locked {
							return
						}
						a.closeWebPlayer()
						r.selectedSection = "related"
						o.detail(r, f)
					})).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineGap)).Children(func() {
							ui.Box().Style(s.Width(s.Percent(44)), s.MaxWidth(webRelatedCover), s.NoShrink(true)).Children(func() { v.cover(f, f.Rank, false) })
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(onlineSmallGap)).Children(func() {
								title, code := filmCaption(f)
								ui.Text(title).Style(s.Width(s.Fill), s.FontSize(fontBody), s.FontWeight(600), s.MaxLines(2), s.Ellipsis("…"))
								if code != "" {
									ui.Text(code).Style(s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(fontSmall), s.TextColor(v.p.muted))
								}
								if !f.Added.IsZero() || !f.Released.IsZero() {
									v.note(filmDate(f, false))
								}
							})
						})
					})
				}
			})
		})
	})
}
