package gui

import (
	"fmt"
	"io"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func (a *App) ensureMobileExo() androidhost.ExoPlayerView {
	ms := a.ensureMobile()
	if ms.exo != nil {
		return ms.exo
	}
	v, err := androidhost.NewExoPlayerView()
	if err != nil || v == nil {
		return nil
	}
	ms.exo = v
	ms.exoSub = v.WatchPlayback(func(upd androidhost.PlaybackUpdate) {
		a.later(func() {
			ms.playState = upd
			if ms.seekSig != nil && upd.DurationMs > 0 {
				frac := float64(upd.PositionMs) / float64(upd.DurationMs)
				if frac < 0 {
					frac = 0
				} else if frac > 1 {
					frac = 1
				}
				ms.seekSig.Set(frac)
			}
			if upd.Error != "" && upd.Error != ms.lastFailErr && ms.activeCand != nil {
				ms.lastFailErr = upd.Error
				if a.tryMobileFailover(*ms.activeCand, upd.PositionMs) {
					return
				}
			}
			if upd.PositionMs > 0 && time.Since(ms.lastSaveAt) >= 5*time.Second && a.playerMediaID != "" && a.playerEdID != "" {
				ms.lastSaveAt = time.Now()
				a.mobileSaveProgress(a.playerMediaID, a.playerEdID, upd.PositionMs, upd.DurationMs)
			}
		})
	})
	return ms.exo
}

func (a *App) mobileSaveProgressNow() {
	if a.mobile == nil || a.playerMediaID == "" || a.playerEdID == "" {
		return
	}
	st := a.mobile.playState
	if st.PositionMs <= 0 {
		return
	}
	a.mobileSaveProgress(a.playerMediaID, a.playerEdID, st.PositionMs, st.DurationMs)
}

func (a *App) mobileSaveProgress(mid identity.MediaID, edID identity.EditionID, posMs, durMs int64) {
	if a.node == nil || posMs <= 0 {
		return
	}
	completed := durMs > 0 && float64(posMs)/float64(durMs) >= 0.95
	a.async(func() {
		_, _ = a.node.Store().RecordEditionProgress(a.ctx, mid, edID, posMs, durMs, completed)
		_, _ = a.node.PushUserdataAllPeers(a.ctx)
	})
}

func (a *App) closeMobileExo() {
	if a.mobile == nil {
		return
	}
	a.mobileSaveProgressNow()
	if a.mobile.exoSub != nil {
		_ = a.mobile.exoSub.Close()
		a.mobile.exoSub = nil
	}
	if a.mobile.exo != nil {
		_ = a.mobile.exo.Close()
		a.mobile.exo = nil
	}
}

func (a *App) startMobilePlayback(cand resolver.Candidate) {
	ms := a.ensureMobile()
	ms.failedNodes = map[identity.NodeID]bool{}
	ms.lastFailErr = ""
	ms.tracksOpen = false
	ms.modeOpen = false
	ms.hudHidden = false
	ms.tracks = nil
	a.startMobilePlaybackAt(cand, -1)
}

func (a *App) startMobilePlaybackAt(cand resolver.Candidate, overrideResumeMs int64) {
	ms := a.ensureMobile()
	if a.node == nil {
		return
	}
	a.playerMediaID = cand.MediaID
	a.playerEdID = cand.EditionID
	cp := cand
	ms.activeCand = &cp
	ms.playing = true
	ms.playErr = ""
	ms.hudHidden = false
	a.changed()

	a.async(func() {
		sess, err := a.node.OpenPlaybackSession(a.ctx, cand, a.apiAddr)
		resumeMs := overrideResumeMs
		if resumeMs < 0 {
			resumeMs = 0
			if prog, pErr := a.node.Store().GetEditionProgress(a.ctx, cand.EditionID); pErr == nil && !prog.Completed {
				resumeMs = prog.PositionMs
			}
		}
		a.later(func() {
			if err != nil {
				if !a.tryMobileFailover(cand, resumeMs) {
					ms.playErr = err.Error()
				}
				return
			}
			u := sess.StreamURL
			if u == "" && sess.LocalPath != "" {
				u = "file://" + sess.LocalPath
			}
			ms.activeURL = u
			if exo := a.ensureMobileExo(); exo != nil && u != "" {
				exo.Load(u, resumeMs)
			}
		})
	})
}

func (a *App) tryMobileFailover(failed resolver.Candidate, posMs int64) bool {
	ms := a.ensureMobile()
	if ms.failedNodes == nil {
		ms.failedNodes = map[identity.NodeID]bool{}
	}
	if ms.failedNodes[failed.NodeID] {
		return false
	}
	ms.failedNodes[failed.NodeID] = true
	var remaining []resolver.Candidate
	for _, c := range ms.sources {
		if !ms.failedNodes[c.NodeID] {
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
	a.startMobilePlaybackAt(*dec.Candidate, nextResume)
	return true
}

func (a *App) mobilePlayerScreen(mc mobileColors) {
	ms := a.ensureMobile()
	if ms.seekSig == nil {
		ms.seekSig = ui.NewSignal(0.0)
	}
	white := s.Hex("#FFFFFF")
	frost := s.RGBA(255, 255, 255, 0.14)
	scrimTop := s.RGBA(9, 10, 15, 0.72)
	scrimBot := s.RGBA(9, 10, 15, 0.84)

	// Full-bleed dark player stack: video fills the entire window while
	// translucent HUD overlays float above without tearing down the surface.
	ui.Box().Key("mob-player").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mobilePlayerBg),
	).Children(func() {
		// Layer 1: Media3 ExoPlayer native surface. Keyed strictly on whether
		// ms.exo has been initialized (false -> true once) so it swaps from the
		// loading placeholder without ever tearing down the surface on ticks.
		ui.Box().Key("mob-video-stage").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Justify(s.Center), s.Align(s.Center), s.Background(mobilePlayerBg),
		).OnClick(a.act(func() {
			ms.hudHidden = !ms.hudHidden
		})).Children(func() {
			a.region(func() any { return ms.exo != nil }, func() {
				if ms.exo != nil {
					ui.NativeView(ms.exo).Key("mob-exo-native").Style(s.Width(s.Fill), s.Height(s.Fill))
					return
				}
				// Subtle dark theatrical stage before ExoPlayer attaches or in headless tests.
				ui.Column().Style(
					s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
					s.MarginTop(110), s.Padding(12, 20), s.Radius(14),
					s.Background(s.RGBA(255, 255, 255, 0.05)),
					s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
				).Children(func() {
					ui.Text("MEDIA3 / EXOPLAYER").Style(s.FontSize(12), s.FontWeight(700), s.TextColor(s.RGBA(255, 255, 255, 0.84)))
					info := L.MobAV1SWFallback()
					if ms.hasAV1Hardware() {
						info = L.MobAV1HWReady()
					}
					if ms.activeCand != nil {
						info = ms.activeCand.NodeName + " · " + m3CodecLabel(ms.activeCand.VideoCodec) + " · " + info
					}
					ui.Text(info).Style(s.FontSize(11.5), s.TextColor(s.RGBA(255, 255, 255, 0.56)), s.TextAlign(s.Center))
				})
			})
		})

		// Layer 2: Reactive translucent HUD overlays.
		type hudKey struct {
			hidden     bool
			playing    bool
			posSec     int64
			durSec     int64
			err        string
			streamMode string
			modeOpen   bool
			locked     bool
			tracksOpen bool
			trackCount int
			landscape  bool
			rateIdx    int
		}
		a.region(func() any {
			errMsg := ms.playErr
			if errMsg == "" {
				errMsg = ms.playState.Error
			}
			return hudKey{
				hidden:     ms.hudHidden,
				playing:    ms.playState.Playing,
				posSec:     ms.playState.PositionMs / 500,
				durSec:     ms.playState.DurationMs / 1000,
				err:        errMsg,
				streamMode: ms.streamMode,
				modeOpen:   ms.modeOpen,
				locked:     ms.lockControl,
				tracksOpen: ms.tracksOpen,
				trackCount: len(ms.tracks),
				landscape:  ms.landscape,
				rateIdx:    a.playerRateIdx,
			}
		}, func() {
			if ms.hudHidden && ms.playErr == "" && ms.playState.Error == "" {
				return
			}

			// Top bar: back button, work title/edition, and live delivery badge.
			if !ms.lockControl {
				ui.Row().Key("mob-pl-top").Style(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
					s.Padding(12, 16), s.Align(s.Center), s.Gap(10),
					s.Background(scrimTop),
				).Children(func() {
					m3IconBtn("mob-pl-back", icArrowLeft, L.ActionBack(), white, frost).OnClick(a.mobileBack)
					code := ""
					sub := ""
					if a.workDetail != nil {
						code = a.workDetail.Work.Code
						if !a.prefs.PrivacyBlur && a.workDetail.Work.Title != code {
							sub = a.workDetail.Work.Title
						}
					}
					if code == "" {
						code = L.PlayerTitle()
					}
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(code).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(white), s.SingleLine(true))
						if sub != "" {
							ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.SingleLine(true), s.Ellipsis("…"))
						}
					})
					badge := L.MobDirectPlay()
					dotCol := s.Hex("#4ADE80")
					switch ms.streamMode {
					case "720p":
						badge = L.MobLive720p()
						dotCol = s.Hex("#FBBF24")
					case "480p":
						badge = L.MobCellular480p()
						dotCol = s.Hex("#FBBF24")
					default:
						if ms.hasAV1Hardware() {
							badge = L.MobDirectPlay() + " · AV1 HW"
						}
					}
					ui.Row().Style(
						s.Height(28), s.Padding(0, 10), s.Gap(6), s.Align(s.Center),
						s.Radius(mobilePillRadius), s.Background(s.RGBA(255, 255, 255, 0.14)),
					).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(dotCol))
						ui.Text(badge).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(white), s.NoWrap(true))
					})
				})

				// Center transport controls (-10s, Play/Pause, +10s), positioned between
				// top and bottom HUD bars so neither overlay's hit-testing is shadowed.
				ui.Row().Key("mob-pl-center").Style(
					s.Position(s.Absolute), s.Top(68), s.Right(0), s.Bottom(188), s.Left(0),
					s.Justify(s.Center), s.Align(s.Center), s.Gap(28),
				).OnClick(a.act(func() {
					ms.hudHidden = !ms.hudHidden
				})).Children(func() {
					rew := ui.ButtonBase().Key("mpl-rew").Label(L.PlayerSeekBack()).Tooltip(L.PlayerSeekBack()).Style(
						s.Width(50), s.Height(50), s.Background(s.RGBA(9, 10, 15, 0.56)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
						s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), m3Morph(25),
					).OnClick(func() {
						if ms.exo != nil {
							next := ms.playState.PositionMs - 10_000
							if next < 0 {
								next = 0
							}
							ms.exo.SeekTo(next)
						}
					})
					mobile.Ink(rew)
					rew.Children(func() {
						ui.Icon(icSkipBack).Style(s.Width(22), s.Height(22), s.TextColor(white))
					})

					ppIcon := icPlayFilled
					ppLbl := L.ActionPlay()
					if ms.playState.Playing {
						ppIcon = icPause
						ppLbl = L.PlayerPause()
					}
					pp := ui.ButtonBase().Key("mpl-pp").Label(ppLbl).Tooltip(ppLbl).Style(
						s.Width(68), s.Height(68), s.Background(mc.Primary),
						s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
						s.Shadow(mobileDockShadow), m3Morph(34),
					).OnClick(func() {
						if ms.exo != nil {
							if ms.playState.Playing {
								ms.exo.Pause()
								a.mobileSaveProgressNow()
							} else {
								ms.exo.Play()
							}
						}
					})
					mobile.Ink(pp)
					pp.Children(func() {
						ui.Icon(ppIcon).Style(s.Width(28), s.Height(28), s.TextColor(mc.OnPrimary))
					})

					fwd := ui.ButtonBase().Key("mpl-fwd").Label(L.PlayerSeekForward()).Tooltip(L.PlayerSeekForward()).Style(
						s.Width(50), s.Height(50), s.Background(s.RGBA(9, 10, 15, 0.56)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
						s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), m3Morph(25),
					).OnClick(func() {
						if ms.exo != nil {
							ms.exo.SeekTo(ms.playState.PositionMs + 10_000)
						}
					})
					mobile.Ink(fwd)
					fwd.Children(func() {
						ui.Icon(icSkipForward).Style(s.Width(22), s.Height(22), s.TextColor(white))
					})
				})
			}

			// Bottom HUD overlay: drawers, interactive seek slider, timecodes, and utility buttons.
			ui.Column().Key("mob-pl-bot").Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Padding(12, 16, 14, 16), s.Gap(10), s.Background(scrimBot),
			).Children(func() {
				if errMsg := ms.playErr; errMsg != "" || ms.playState.Error != "" {
					if errMsg == "" {
						errMsg = ms.playState.Error
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(8, 12), s.Radius(12),
						s.Background(s.RGBA(220, 38, 38, 0.28)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(248, 113, 113, 0.45)),
					).Children(func() {
						ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(s.Hex("#FECACA")))
					})
				}

				if !ms.lockControl {
					// Audio/Subtitle track picker drawer.
					if ms.tracksOpen {
						ui.Column().Key("mpl-tracks").Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
							s.Radius(16), s.Background(s.RGBA(255, 255, 255, 0.12)),
						).Children(func() {
							ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
								playerPill("mtrk-sub-off", L.MobSubtitles()+": "+L.MobTrackOff(), false, mc, func() {
									if ms.exo != nil {
										ms.exo.SelectTrack("subtitle", -1)
									}
									ms.tracksOpen = false
									a.changed()
								})
								for i, tr := range ms.tracks {
									t := tr
									prefix := L.MobAudioTrack()
									if t.Kind == "subtitle" {
										prefix = L.MobSubtitles()
									}
									playerPill(fmt.Sprintf("mtrk-%d", i), prefix+": "+t.Label, t.Selected, mc, func() {
										if ms.exo != nil {
											ms.exo.SelectTrack(t.Kind, t.Index)
										}
										ms.tracksOpen = false
										a.changed()
									})
								}
							})
						})
					}

					// Stream mode switcher strip (never edits original).
					ui.Column().Key("mpl-modes").Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
						s.Radius(16), s.Background(s.RGBA(255, 255, 255, 0.10)),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(L.MobStreamMode()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(white), s.Grow(1))
							ui.Text(L.MobNeverEditsOrig()).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.65)))
						})
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, m := range []struct {
								id, lbl, mode string
								height        int
							}{
								{"direct", L.MobDirectPlay(), resolver.ModeDirectPlay, 0},
								{"720p", L.MobLive720p(), resolver.ModeLiveTranscode, 720},
								{"480p", L.MobCellular480p(), resolver.ModeLiveTranscode, 480},
							} {
								opt := m
								playerPill("msm-"+opt.id, opt.lbl, ms.streamMode == opt.id, mc, func() {
									ms.streamMode = opt.id
									if ms.activeCand != nil {
										c := *ms.activeCand
										c.Mode = opt.mode
										c.MaxHeight = opt.height
										c.MaxBitrateKbps = 0
										a.startMobilePlaybackAt(c, ms.playState.PositionMs)
									} else {
										a.changed()
									}
								})
							}
						})
					})

					// Interactive seek slider.
					ui.Slider(ms.seekSig, 0, 1).Key("mpl-seek").Label(L.PlayerTitle()).Style(
						s.Width(s.Fill),
					).OnChange(func() {
						if ms.exo != nil && ms.playState.DurationMs > 0 {
							ms.exo.SeekTo(int64(ms.seekSig.Peek() * float64(ms.playState.DurationMs)))
						}
					})
				}

				// Timecodes & utility icon bar (speed, subtitles/audio, rotate, lock).
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(fmtDurationMs(ms.playState.PositionMs)).Style(
						s.FontSize(12), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.RGBA(255, 255, 255, 0.85)),
					)
					ui.Box().Style(s.Grow(1))
					if !ms.lockControl {
						playerPill("mpl-spd", fmt.Sprintf("%.2gx", a.playerRates[a.playerRateIdx]), false, mc, a.act(func() {
							a.playerRateIdx = (a.playerRateIdx + 1) % len(a.playerRates)
							if ms.exo != nil {
								ms.exo.SetSpeed(a.playerRates[a.playerRateIdx])
							}
						}))
						if ms.exo != nil {
							playerIconBtn("mpl-trk", icSubtitles, L.MobSubtitles(), ms.tracksOpen, mc, func() {
								exo := ms.exo
								ms.tracksOpen = !ms.tracksOpen
								a.changed()
								if ms.tracksOpen && exo != nil {
									a.async(func() {
										ts := exo.Tracks()
										a.later(func() { ms.tracks = ts })
									})
								}
							})
						}
						if ms.host != nil {
							playerIconBtn("mpl-rot", icRotateCw, L.MobRotate(), ms.landscape, mc, a.act(func() {
								ms.landscape = !ms.landscape
								ms.host.SetLandscape(ms.landscape)
							}))
						}
					}
					lockIcon, lockLbl := icLock, L.MobLockControls()
					if ms.lockControl {
						lockIcon, lockLbl = icUnlock, L.MobUnlockControls()
					}
					playerIconBtn("mpl-lock", lockIcon, lockLbl, ms.lockControl, mc, a.act(func() {
						ms.lockControl = !ms.lockControl
					}))
					ui.Box().Style(s.Grow(1))
					ui.Text(fmtDurationMs(ms.playState.DurationMs)).Style(
						s.FontSize(12), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.RGBA(255, 255, 255, 0.85)),
					)
				})
			})
		})
	})
}

func playerPill(key, label string, active bool, mc mobileColors, fn func()) {
	bg, fg := s.RGBA(255, 255, 255, 0.14), s.Hex("#FFFFFF")
	if active {
		bg, fg = mc.Primary, mc.OnPrimary
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(30), s.Padding(0, 12), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		m3Morph(15),
	).OnClick(fn)
	mobile.Ink(b)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
}

func playerIconBtn(key string, icon *ui.SVG, label string, active bool, mc mobileColors, fn func()) {
	bg, fg := s.RGBA(255, 255, 255, 0.14), s.Hex("#FFFFFF")
	if active {
		bg, fg = mc.Primary, mc.OnPrimary
	}
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		s.Width(36), s.Height(36), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		m3Morph(18),
	).OnClick(fn)
	mobile.Ink(b)
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(fg))
	})
}

func fmtDurationMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := ms / 1000
	h := sec / 3600
	m := (sec % 3600) / 60
	secRem := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, secRem)
	}
	return fmt.Sprintf("%02d:%02d", m, secRem)
}

func (a *App) mobileLoadSources(mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.node == nil || mid == "" {
		return
	}
	caps := ms.clientCaps()
	edID := a.selectedEd
	a.async(func() {
		cands, err := a.node.ResolvePlaybackSourcesWithCaps(a.ctx, mid, edID, "best", caps)
		a.later(func() {
			if err == nil && a.selectedWork == mid && (edID == "" || edID == a.selectedEd) {
				ms.sources = cands
			}
		})
	})
}

// Keep io import used cleanly on all build tags.
var _ io.Closer
