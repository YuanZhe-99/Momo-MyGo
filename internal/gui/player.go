package gui

import (
	"fmt"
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
	a.async(func() {
		sources, err := a.node.ResolvePlaybackSources(a.ctx, mid, edID, resolver.PolicyBestOverall)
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
	dec := resolver.ResolveFailover(remaining, failed.NodeID, activeEd, resolver.PolicyBestOverall, false)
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
		_, _ = a.node.UpdateEditionProgress(a.ctx, mid, edID, posMs, durMs, completed)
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

func (a *App) playerPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icPlay).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.PlayerTitle(),
		sub:   L.PlayerSubtitle(),
		actions: func() {
			deskLabelBtn("pl-popout", icExternal, L.ActionPopOutPlayer(), p.subtle, p.text, p.border, func() { a.popOutPlayer() })
		},
	})
	a.playerSurface(false)
}

func (a *App) detachedPlayerView() {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Align(s.Center),
		).Children(func() {
			ui.Text(L.PlayerTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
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
					} else {
						vp.Play()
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

		// Active source pill & multi-source switcher matching design/Player.html.
		if len(a.playerSources) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				for i, src := range a.playerSources {
					cand := src
					active := a.playerActive != nil && a.playerActive.SourceID == cand.SourceID
					bg, fg := p.subtle, p.text
					if active {
						bg, fg = p.tint, p.accentText
					}
					lbl := fmt.Sprintf("%s · %s · %s", cand.NodeName, cand.Mode, cand.VideoCodec)
					ui.ButtonBase().Key(fmt.Sprintf("pl-src-%d", i)).Label(lbl).Style(
						s.Padding(4, 10), s.Radius(999), s.Background(bg),
					).Children(func() {
						ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
					}).OnClick(func() {
						a.savePlayerProgress()
						a.startCandidateSession(cand)
					})
				}
			})
		}
	})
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
