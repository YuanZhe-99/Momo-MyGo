package gui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// openPlayer resolves the best local or authorized remote playback source for
// (mid, edID), opens it in the built-in native MyGo video player (video.Open
// for local Direct Play, video.OpenURL for remote mTLS Direct Play / remux /
// live transcode), and resumes per-edition playback progress.
func (a *App) openPlayer(mid identity.MediaID, edID identity.EditionID) {
	a.savePlayerProgress()
	a.closeVideoPlayer()

	a.playerMediaID = mid
	a.playerEdID = edID
	a.playerFilePath = ""
	a.playerStream = ""
	a.playerSources = nil
	a.playerActive = nil
	a.playerFailedNodes = map[identity.NodeID]bool{}
	a.playerErr = ""
	a.playerRateIdx = 1

	if a.prefs.PlayerDetached {
		a.popOutPlayer()
	} else {
		a.playerPopped = false
		a.page = pagePlayer
		a.changed()
	}

	if a.node == nil || mid == "" {
		return
	}
	policy := a.prefs.effectiveSourcePolicy()
	a.async(func() {
		sources, err := a.node.ResolvePlaybackSources(a.ctx, mid, edID, policy)
		if err != nil || len(sources) == 0 {
			a.later(func() { a.playerErr = L.PlayerNoMedia() })
			return
		}
		a.later(func() { a.playerSources = sources })
		a.startCandidateSession(sources[0])
	})
}

func (a *App) startCandidateSession(cand resolver.Candidate) {
	a.startCandidateSessionAt(cand, -1)
}

func (a *App) startCandidateSessionAt(cand resolver.Candidate, overrideResumeMs int64) {
	a.async(func() {
		sess, err := a.node.OpenPlaybackSession(a.ctx, cand, a.apiAddr)
		if err != nil {
			a.later(func() {
				if !a.tryDesktopFailover(cand, 0) {
					a.playerErr = L.PlayerLoadError()
				}
			})
			return
		}
		resumeMs := overrideResumeMs
		if resumeMs < 0 {
			resumeMs = 0
			if prog, err := a.node.Store().GetEditionProgress(a.ctx, cand.EditionID); err == nil && !prog.Completed && prog.PositionMs > 0 {
				resumeMs = prog.PositionMs
			}
		}
		a.later(func() {
			a.closeVideoPlayer()
			cp := cand
			a.playerActive = &cp
			a.playerEdID = cand.EditionID
			a.playerFilePath = sess.LocalPath
			a.playerStream = sess.StreamURL
			a.playerErr = ""

			if a.prefs.ExternalPlayerDefault {
				if sess.LocalPath != "" {
					_ = mygo.Shell.OpenPath(sess.LocalPath)
					return
				}
				if sess.StreamURL != "" {
					_ = mygo.Shell.OpenExternal(sess.StreamURL)
					return
				}
			}

			var vp *ui.VideoPlayer
			var openErr error
			if sess.StreamURL != "" {
				vp, openErr = video.OpenURL(sess.StreamURL)
			} else {
				vp, openErr = video.Open(sess.LocalPath)
			}
			if openErr != nil {
				if !a.tryDesktopFailover(cand, resumeMs) {
					a.playerErr = L.PlayerLoadError()
				}
				return
			}
			a.videoPlayer = vp
			if resumeMs > 0 {
				vp.Seek(time.Duration(resumeMs) * time.Millisecond)
			}
			vp.Play()
			if a.node != nil {
				a.node.SetPlaybackActive(true)
			}
		})
	})
}

func (a *App) tryDesktopFailover(failed resolver.Candidate, posMs int64) bool {
	if a.playerFailedNodes == nil {
		a.playerFailedNodes = map[identity.NodeID]bool{}
	}
	if a.playerFailedNodes[failed.NodeID] {
		return false
	}
	a.playerFailedNodes[failed.NodeID] = true
	var remaining []resolver.Candidate
	for _, c := range a.playerSources {
		if !a.playerFailedNodes[c.NodeID] {
			remaining = append(remaining, c)
		}
	}
	activeEd := identity.Edition{
		MediaID:    failed.MediaID,
		EditionID:  failed.EditionID,
		CutKind:    failed.CutKind,
		DurationMs: failed.DurationMs,
	}
	dec := resolver.ResolveFailover(remaining, failed.NodeID, activeEd, a.prefs.effectiveSourcePolicy(), false)
	if dec.Candidate == nil {
		return false
	}
	nextResume := int64(-1)
	if dec.ResumeAllowed && posMs > 0 {
		nextResume = posMs
	}
	a.startCandidateSessionAt(*dec.Candidate, nextResume)
	return true
}

// closeVideoPlayer releases the active native VideoPlayer on the main thread.
func (a *App) closeVideoPlayer() {
	if a.videoPlayer != nil {
		a.videoPlayer.Close()
		a.videoPlayer = nil
	}
	if a.node != nil {
		a.node.SetPlaybackActive(false)
	}
}

// savePlayerProgress persists the active edition's playback position to
// userdata.db, marking the edition completed at >= 95%.
func (a *App) savePlayerProgress() {
	if a.node == nil || a.videoPlayer == nil || a.playerMediaID == "" || a.playerEdID == "" {
		return
	}
	posMs := a.videoPlayer.Position().Milliseconds()
	durMs := a.videoPlayer.Duration().Milliseconds()
	if posMs <= 0 {
		return
	}
	completed := durMs > 0 && float64(posMs)/float64(durMs) >= 0.95
	mid := a.playerMediaID
	edID := a.playerEdID
	a.async(func() {
		if _, err := a.node.UpdateEditionProgress(a.ctx, mid, edID, posMs, durMs, completed); err == nil {
			a.later(func() { a.Refresh() })
		}
	})
}

func (a *App) popOutPlayer() {
	a.playerPopped = true
	if a.window != nil {
		if a.playerW == nil {
			a.playerW = mygo.NewWindow(mygo.WindowOptions{
				Title:     L.PlayerTitle(),
				Width:     960,
				Height:    600,
				MinWidth:  640,
				MinHeight: 400,
				Content:   ui.View(a.detachedPlayerView),
			})
			a.playerW.OnClose(func(e *mygo.CloseEvent) {
				a.savePlayerProgress()
				a.closeVideoPlayer()
				a.playerW = nil
				a.playerPopped = false
				a.changed()
			})
		}
		a.playerW.Show()
		a.playerW.Focus()
	}
	a.changed()
}

func (a *App) dockPlayer() {
	if a.playerW != nil {
		a.playerW.Close()
		a.playerW = nil
	}
	a.playerPopped = false
	a.page = pagePlayer
	a.changed()
}

func (a *App) playerHeaderMeta() (title, sub, edition string) {
	title = L.PlayerTitle()
	sub = L.PlayerSubtitle()
	if a.workDetail != nil && a.workDetail.Work.MediaID == a.playerMediaID {
		w := a.workDetail.Work
		if w.Code != "" {
			title = w.Code
			if !a.prefs.PrivacyBlur && w.Title != "" {
				title += " · " + w.Title
			}
		} else if !a.prefs.PrivacyBlur && w.Title != "" {
			title = w.Title
		}
		for _, ed := range a.workDetail.Editions {
			if ed.Edition.EditionID == a.playerEdID {
				edition = ed.Edition.Label
				break
			}
		}
	} else if lbl, ok := a.workLabels[a.playerMediaID]; ok {
		if lbl.Code != "" {
			title = lbl.Code
			if !a.prefs.PrivacyBlur && lbl.Title != "" {
				title += " · " + lbl.Title
			}
		}
	}
	return title, sub, edition
}

func (a *App) playerPage() {
	p := a.pal()
	title, sub, edLabel := a.playerHeaderMeta()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icPlay).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: title,
		sub:   sub,
		badge: func() {
			if edLabel != "" {
				a.pill(edLabel, p.accentText, p.tint)
			}
		},
		actions: func() {
			if a.playerMediaID != "" {
				deskLabelBtn("pl-back-detail", icArrowLeft, L.ActionBack(), p.subtle, p.text, p.border, func() {
					a.openWork(a.playerMediaID)
				})
			}
			deskLabelBtn("pl-popout", icExternal, L.ActionPopOutPlayer(), p.subtle, p.text, p.border, func() { a.popOutPlayer() })
		},
	})
	a.playerSurface(false)
}

func (a *App) detachedPlayerView() {
	p := a.pal()
	title, _, edLabel := a.playerHeaderMeta()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
			if edLabel != "" {
				a.pill(edLabel, p.accentText, p.tint)
			}
			ui.Button(L.ActionDockPlayer()).Key("pl-dock").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() { a.dockPlayer() })
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
		a.playerSurface(true)
	})
}

func (a *App) playerSurface(detached bool) {
	p := a.pal()
	if a.playerMediaID == "" {
		ui.Column().Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(24),
			s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
		).Children(func() {
			ui.Box().Style(
				s.Width(68), s.Height(68), s.Radius(34),
				s.Background(p.tint), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icPlayFilled).Style(s.Width(28), s.Height(28), s.TextColor(p.accentText))
			})
			ui.Text(L.PlayerSubtitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
			ui.Text(L.PlayerNoMedia()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		if a.videoPlayer != nil && (detached || (!a.settingsOpen && !a.paletteOpen && !a.locked)) {
			vp := a.videoPlayer
			ui.Shortcut(0, ui.KeySpace, func() {
				if vp.IsPlaying() {
					vp.Pause()
					a.savePlayerProgress()
					if a.node != nil {
						a.node.SetPlaybackActive(false)
					}
				} else {
					vp.Play()
					if a.node != nil {
						a.node.SetPlaybackActive(true)
					}
				}
				a.changed()
			})
			ui.Shortcut(0, ui.KeyLeft, func() {
				next := vp.Position() - 10*time.Second
				if next < 0 {
					next = 0
				}
				vp.Seek(next)
				a.savePlayerProgress()
				a.changed()
			})
			ui.Shortcut(0, ui.KeyRight, func() {
				next := vp.Position() + 10*time.Second
				if dur := vp.Duration(); dur > 0 && next > dur {
					next = dur
				}
				vp.Seek(next)
				a.savePlayerProgress()
				a.changed()
			})
			ui.Shortcut(0, ui.KeyUp, func() {
				v := a.playerVolSig.Peek() + 0.1
				if v > 1 {
					v = 1
				}
				a.playerVolSig.Set(v)
				vp.SetVolume(v)
				if v > 0 && vp.Muted() {
					vp.SetMuted(false)
				}
				a.changed()
			})
			ui.Shortcut(0, ui.KeyDown, func() {
				v := a.playerVolSig.Peek() - 0.1
				if v < 0 {
					v = 0
				}
				a.playerVolSig.Set(v)
				vp.SetVolume(v)
				a.changed()
			})
			ui.Shortcut(0, ui.KeyM, func() {
				vp.SetMuted(!vp.Muted())
				a.changed()
			})
			ui.Shortcut(0, ui.KeyF, func() {
				w := a.window
				if detached && a.playerW != nil {
					w = a.playerW
				}
				if w != nil {
					w.ToggleFullScreen()
				}
			})
			ui.Shortcut(0, ui.KeyBracketLeft, func() {
				if a.playerRateIdx > 0 {
					a.playerRateIdx--
					vp.SetRate(a.playerRates[a.playerRateIdx])
					a.changed()
				}
			})
			ui.Shortcut(0, ui.KeyBracketRight, func() {
				if a.playerRateIdx+1 < len(a.playerRates) {
					a.playerRateIdx++
					vp.SetRate(a.playerRates[a.playerRateIdx])
					a.changed()
				}
			})
		}
		// Video stage or fallback error panel (reactive to VideoPlayer.Err).
		ui.DynamicOn(func() bool {
			return a.videoPlayer != nil && a.videoPlayer.Err() == nil
		}, func(ok bool) {
			if ok && a.videoPlayer != nil {
				ui.Video(a.videoPlayer).Fit(ui.Contain).Style(
					s.Width(s.Fill), s.Grow(1), s.Background(s.Hex("#09090B")), s.Radius(radiusCard),
				)
				return
			}
			msg := a.playerErr
			if msg == "" {
				msg = L.PlayerLoadError()
			}
			ui.Column().Style(
				s.Width(s.Fill), s.Grow(1), s.Background(s.Hex("#09090B")), s.Radius(radiusCard),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24),
			).Children(func() {
				ui.Icon(icPlay).Style(s.Width(36), s.Height(36), s.TextColor(p.accentText))
				ui.Text(msg).Style(s.FontSize(fontBody), s.TextColor(s.Hex("#E4E4E7")))
			})
		})

		// Interactive seek scrubber bar matching design/Player.html.
		if a.videoPlayer != nil {
			vp := a.videoPlayer
			ui.Watch(func() float64 {
				dur := vp.Duration()
				if dur <= 0 {
					return 0
				}
				frac := float64(vp.Position()) / float64(dur)
				if frac < 0 {
					return 0
				}
				if frac > 1 {
					return 1
				}
				return frac
			}, func(_, next float64) {
				a.playerSeekSig.Set(next)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(func() string { return formatClock(vp.Position()) }).Style(
					s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoShrink(true),
				)
				ui.Slider(a.playerSeekSig, 0, 1).Key("pl-seek").Label(L.PlayerTitle()).Style(
					s.Grow(1),
				).OnChange(func() {
					if dur := vp.Duration(); dur > 0 {
						target := time.Duration(a.playerSeekSig.Peek() * float64(dur))
						vp.Seek(target)
						a.savePlayerProgress()
					}
				})
				ui.Text(func() string { return formatClock(vp.Duration()) }).Style(
					s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoShrink(true),
				)
			})
		}

		// Transport and window controls bar.
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
			s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(8), s.Wrap(true),
		).Children(func() {
			if a.videoPlayer != nil {
				vp := a.videoPlayer
				ui.Button(func() string {
					if vp.IsPlaying() {
						return L.PlayerPause()
					}
					return L.PlayerPlay()
				}).Key("pl-toggle").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(func() {
					if vp.IsPlaying() {
						vp.Pause()
						a.savePlayerProgress()
						if a.node != nil {
							a.node.SetPlaybackActive(false)
						}
					} else {
						vp.Play()
						if a.node != nil {
							a.node.SetPlaybackActive(true)
						}
					}
					a.changed()
				})

				ui.Button(L.PlayerSeekBack()).Key("pl-back10").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					next := vp.Position() - 10*time.Second
					if next < 0 {
						next = 0
					}
					vp.Seek(next)
					a.savePlayerProgress()
					a.changed()
				})

				ui.Button(L.PlayerSeekForward()).Key("pl-fwd10").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					next := vp.Position() + 10*time.Second
					if dur := vp.Duration(); dur > 0 && next > dur {
						next = dur
					}
					vp.Seek(next)
					a.savePlayerProgress()
					a.changed()
				})

				ui.Text(func() string {
					return formatClock(vp.Position()) + " / " + formatClock(vp.Duration())
				}).Style(
					s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted),
				)

				rate := a.playerRates[a.playerRateIdx%len(a.playerRates)]
				ui.Button(fmt.Sprintf("%.2g×", rate)).Key("pl-speed").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					a.playerRateIdx = (a.playerRateIdx + 1) % len(a.playerRates)
					vp.SetRate(a.playerRates[a.playerRateIdx])
					a.changed()
				})

				muteLbl := L.PlayerMute()
				if vp.Muted() {
					muteLbl = L.PlayerUnmute()
				}
				ui.Button(muteLbl).Key("pl-mute").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					vp.SetMuted(!vp.Muted())
					a.changed()
				})
				ui.Slider(a.playerVolSig, 0, 1).Key("pl-vol").Label(L.PlayerVolume()).Style(
					s.Width(92),
				).OnChange(func() {
					v := a.playerVolSig.Peek()
					vp.SetVolume(v)
					if v > 0 && vp.Muted() {
						vp.SetMuted(false)
					}
				})

				ui.Button(L.PlayerPiP()).Key("pl-pip").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					vp.TogglePictureInPicture()
				})
			}

			ui.Box().Style(s.Grow(1))

			ui.Button(L.PlayerFullscreen()).Key("pl-fs").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() {
				w := a.window
				if detached && a.playerW != nil {
					w = a.playerW
				}
				if w != nil {
					w.ToggleFullScreen()
				}
			})

			if a.playerFilePath != "" || a.playerStream != "" {
				path := a.playerFilePath
				streamURL := a.playerStream
				ui.Button(L.PlayerExternal()).Key("pl-ext").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(func() {
					a.savePlayerProgress()
					if path != "" {
						_ = mygo.Shell.OpenPath(path)
					} else if streamURL != "" {
						_ = mygo.Shell.OpenExternal(streamURL)
					}
				})
			}
		})

		// Active source switcher + Live Transcode delivery mode + Other Editions matching design/Player.html.
		if len(a.playerSources) > 0 || (a.workDetail != nil && len(a.workDetail.Editions) > 1) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				if len(a.playerSources) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						for i, src := range a.playerSources {
							cand := src
							active := a.playerActive != nil && a.playerActive.SourceID == cand.SourceID
							bg, fg := p.subtle, p.text
							if active {
								bg, fg = p.tint, p.accentText
							}
							lbl := formatSourceCandidateLabel(cand)
							ui.ButtonBase().Key(fmt.Sprintf("pl-src-%d", i)).Label(lbl).Style(
								s.Padding(4, 10), s.Radius(999), s.Background(bg),
							).Children(func() {
								ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
							}).OnClick(func() {
								a.savePlayerProgress()
								a.startCandidateSession(cand)
							})
						}

						// Delivery mode switcher (Direct Play / Direct Stream / Live 720p / Live 480p).
						if a.playerActive != nil {
							type modeOpt struct {
								key    string
								label  string
								mode   string
								height int
							}
							opts := []modeOpt{
								{key: "pl-mode-dp", label: L.MobDirectPlay(), mode: resolver.ModeDirectPlay, height: 0},
								{key: "pl-mode-ds", label: L.MobDirectStream(), mode: resolver.ModeDirectStream, height: 0},
								{key: "pl-mode-720", label: L.PlayerLive720p(), mode: resolver.ModeLiveTranscode, height: 720},
								{key: "pl-mode-480", label: L.PlayerLive480p(), mode: resolver.ModeLiveTranscode, height: 480},
							}
							ui.Box().Style(s.Width(1), s.Height(16), s.Background(p.border))
							for _, mo := range opts {
								opt := mo
								isCur := a.playerActive.Mode == opt.mode && (opt.height == 0 || a.playerActive.MaxHeight == opt.height)
								bg, fg := p.subtle, p.muted
								if isCur {
									bg, fg = p.tint, p.accentText
								}
								ui.ButtonBase().Key(opt.key).Label(opt.label).Style(
									s.Padding(4, 9), s.Radius(999), s.Background(bg), s.BorderWidth(1), s.BorderColor(p.border),
								).Children(func() {
									ui.Text(opt.label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
								}).OnClick(func() {
									var curPos int64
									if a.videoPlayer != nil {
										curPos = a.videoPlayer.Position().Milliseconds()
									}
									a.savePlayerProgress()
									next := *a.playerActive
									next.Mode = opt.mode
									next.MaxHeight = opt.height
									next.MaxBitrateKbps = 0
									a.startCandidateSessionAt(next, curPos)
								})
							}
						}
					})
				}

				if a.workDetail != nil && a.workDetail.Work.MediaID == a.playerMediaID && len(a.workDetail.Editions) > 1 {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(L.PlayerOtherEditions()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted))
						for i, ed := range a.workDetail.Editions {
							edID := ed.Edition.EditionID
							active := edID == a.playerEdID
							bg, fg := p.subtle, p.text
							if active {
								bg, fg = p.tint, p.accentText
							}
							ui.ButtonBase().Key(fmt.Sprintf("pl-ed-%d", i)).Label(ed.Edition.Label).Style(
								s.Padding(3, 9), s.Radius(999), s.Background(bg),
							).Children(func() {
								ui.Text(ed.Edition.Label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
							}).OnClick(func() {
								if !active {
									a.openPlayer(a.playerMediaID, edID)
								}
							})
						}
						ui.Text(L.PlayerSeparateTimeline()).Style(s.FontSize(11), s.TextColor(p.muted))
					})
				}
			})
		}
		ui.Text(L.PlayerShortcutsHint()).Style(s.FontSize(11), s.TextColor(p.muted))
	})
}

func formatSourceCandidateLabel(cand resolver.Candidate) string {
	var mode string
	switch cand.Mode {
	case resolver.ModeDirectPlay:
		mode = L.MobDirectPlay()
	case resolver.ModeDirectStream:
		mode = L.MobDirectStream()
	case resolver.ModeLiveTranscode:
		mode = L.MobLiveTranscode()
	default:
		mode = string(cand.Mode)
	}
	parts := make([]string, 0, 3)
	if n := strings.TrimSpace(cand.NodeName); n != "" {
		parts = append(parts, n)
	}
	if mode != "" {
		parts = append(parts, mode)
	}
	if vc := strings.ToUpper(strings.TrimSpace(cand.VideoCodec)); vc != "" {
		parts = append(parts, vc)
	}
	return strings.Join(parts, " · ")
}

func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}
