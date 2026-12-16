package gui

import (
	"fmt"
	"io"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
			if upd.PositionMs > 0 && time.Since(ms.lastSaveAt) >= 5*time.Second && a.playerMediaID != "" && a.playerEdID != "" {
				ms.lastSaveAt = time.Now()
				mid, edID := a.playerMediaID, a.playerEdID
				pos, dur := upd.PositionMs, upd.DurationMs
				a.async(func() {
					if a.node != nil {
						_, _ = a.node.Store().RecordEditionProgress(a.ctx, mid, edID, pos, dur, false)
						_, _ = a.node.PushUserdataAllPeers(a.ctx)
					}
				})
			}
		})
	})
	return ms.exo
}

func (a *App) closeMobileExo() {
	if a.mobile == nil {
		return
	}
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
	if a.node == nil {
		return
	}
	a.playerMediaID = cand.MediaID
	a.playerEdID = cand.EditionID
	ms.activeCand = &cand
	ms.playing = true
	ms.playErr = ""
	a.changed()

	a.async(func() {
		sess, err := a.node.OpenPlaybackSession(a.ctx, cand, a.apiAddr)
		var resumeMs int64
		if prog, pErr := a.node.Store().GetEditionProgress(a.ctx, cand.EditionID); pErr == nil && !prog.Completed {
			resumeMs = prog.PositionMs
		}
		a.later(func() {
			if err != nil {
				ms.playErr = err.Error()
				return
			}
			url := sess.StreamURL
			if url == "" && sess.LocalPath != "" {
				url = "file://" + sess.LocalPath
			}
			ms.activeURL = url
			if exo := a.ensureMobileExo(); exo != nil && url != "" {
				exo.Load(url, resumeMs)
			}
		})
	})
}

func (a *App) mobilePlayerScreen(mc mobileColors, safe ui.Insets) {
	ms := a.ensureMobile()
	ui.Column().Key("mob-player").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#090A0F")),
		s.PaddingTop(safe.Top+8), s.PaddingBottom(safe.Bottom+12), s.PaddingLeft(16), s.PaddingRight(16),
		s.Gap(12),
	).Children(func() {
		// Top overlay bar.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Button("<-").Key("mob-pl-back").Style(
				s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#FFFFFF")),
				s.Radius(mobilePillRadius), s.Padding(6, 12),
			).OnClick(func() {
				if ms.exo != nil {
					ms.exo.Pause()
				}
				a.mobileBack()
			})
			code := "Media3 / ExoPlayer"
			sub := ""
			if a.workDetail != nil {
				code = a.workDetail.Work.Code
				if !a.prefs.PrivacyBlur {
					sub = a.workDetail.Work.Title
				}
			}
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(code).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")))
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.72)))
				}
			})
			badge := L.MobDirectPlay()
			if ms.hasAV1Hardware() {
				badge = "Direct · AV1 HW"
			}
			ui.Text(badge).Style(
				s.FontSize(11), s.FontWeight(600), s.TextColor(s.Hex("#4ADE80")),
				s.Padding(4, 10), s.Radius(mobilePillRadius), s.Background(s.RGBA(34, 197, 94, 0.22)),
			)
		})

		// Embedded AndroidX Media3 ExoPlayer native view (or test preview stage).
		ui.Column().Key("mob-video-stage").Style(
			s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center),
			s.Radius(14), s.Background(s.RGBA(255, 255, 255, 0.05)),
		).Children(func() {
			if ms.exo != nil {
				ui.NativeView(ms.exo).Key("mob-exo-native").Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(14))
			} else {
				ui.Text("MEDIA3 / EXOPLAYER").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")))
				info := L.MobAV1SWFallback()
				if ms.hasAV1Hardware() {
					info = L.MobAV1HWReady()
				}
				if ms.activeCand != nil {
					info = ms.activeCand.NodeName + " · " + ms.activeCand.VideoCodec + " · " + info
				}
				ui.Text(info).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.65)))
			}
		})

		if ms.playErr != "" || ms.playState.Error != "" {
			errMsg := ms.playErr
			if errMsg == "" {
				errMsg = ms.playState.Error
			}
			ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(mc.Error))
		}

		// Transport controls (-10s, Play/Pause, +10s, Speed, Lock).
		if !ms.lockControl {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(14)).Children(func() {
				ui.Button("-10s").Key("mpl-rew").Style(
					s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#FFFFFF")),
					s.Radius(mobilePillRadius), s.Padding(8, 14),
				).OnClick(func() {
					if ms.exo != nil {
						next := ms.playState.PositionMs - 10_000
						if next < 0 {
							next = 0
						}
						ms.exo.SeekTo(next)
					}
				})
				ppLbl := L.ActionPlay()
				if ms.playState.Playing {
					ppLbl = L.PlayerPause()
				}
				ui.Button(ppLbl).Key("mpl-pp").Style(
					s.Background(mc.Primary), s.TextColor(mc.OnPrimary),
					s.Radius(mobilePillRadius), s.Padding(10, 22),
				).OnClick(func() {
					if ms.exo != nil {
						if ms.playState.Playing {
							ms.exo.Pause()
						} else {
							ms.exo.Play()
						}
					}
				})
				ui.Button("+10s").Key("mpl-fwd").Style(
					s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#FFFFFF")),
					s.Radius(mobilePillRadius), s.Padding(8, 14),
				).OnClick(func() {
					if ms.exo != nil {
						ms.exo.SeekTo(ms.playState.PositionMs + 10_000)
					}
				})
				ui.Button(fmt.Sprintf("%.2gx", a.playerRates[a.playerRateIdx])).Key("mpl-spd").Style(
					s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#FFFFFF")),
					s.Radius(mobilePillRadius), s.Padding(8, 12),
				).OnClick(a.act(func() {
					a.playerRateIdx = (a.playerRateIdx + 1) % len(a.playerRates)
					if ms.exo != nil {
						ms.exo.SetSpeed(a.playerRates[a.playerRateIdx])
					}
				}))
			})

			// Stream mode switcher (never edits original).
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Gap(6),
				s.Radius(14), s.Background(s.RGBA(255, 255, 255, 0.10)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					ui.Text(L.MobStreamMode()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Hex("#FFFFFF")), s.Grow(1))
					ui.Text(L.MobNeverEditsOrig()).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.7)))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					for _, m := range []struct{ id, lbl, mode string }{
						{"direct", L.MobDirectPlay(), resolver.ModeDirectPlay},
						{"720p", L.MobLive720p(), resolver.ModeLiveTranscode},
						{"480p", L.MobCellular480p(), resolver.ModeLiveTranscode},
					} {
						opt := m
						bg := s.RGBA(255, 255, 255, 0.12)
						if ms.streamMode == opt.id {
							bg = mc.Primary
						}
						ui.Button(opt.lbl).Key("msm-"+opt.id).Style(
							s.Background(bg), s.TextColor(s.Hex("#FFFFFF")),
							s.Radius(mobilePillRadius), s.Padding(5, 12),
						).OnClick(func() {
							ms.streamMode = opt.id
							if ms.activeCand != nil {
								c := *ms.activeCand
								c.Mode = opt.mode
								a.startMobilePlayback(c)
							} else {
								a.changed()
							}
						})
					}
				})
			})
		}

		// Time footer + screen lock toggle.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(fmtDurationMs(ms.playState.PositionMs)).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.8)))
			ui.Box().Style(s.Grow(1))
			lockLbl := "Lock"
			if ms.lockControl {
				lockLbl = "Unlock controls"
			}
			ui.Button(lockLbl).Key("mpl-lock").Style(
				s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#FFFFFF")),
				s.Radius(mobilePillRadius), s.Padding(4, 10),
			).OnClick(a.act(func() { ms.lockControl = !ms.lockControl }))
			ui.Box().Style(s.Grow(1))
			ui.Text(fmtDurationMs(ms.playState.DurationMs)).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.8)))
		})
	})
}

func fmtDurationMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := ms / 1000
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *App) mobileLoadSources(mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.node == nil || mid == "" {
		return
	}
	a.async(func() {
		cands, err := a.node.ResolvePlaybackSources(a.ctx, mid, a.selectedEd, "best")
		a.later(func() {
			if err == nil {
				ms.sources = cands
			}
		})
	})
}

// Keep io import used cleanly on all build tags.
var _ io.Closer
