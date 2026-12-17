package gui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// optimizerPage renders the permanent AV1 auto-optimizer view matching
// design/Optimizer.html: 5-stage pipeline card, per-library policy, probed
// encoders, recent jobs, and recovery area with one-click Restore.
func (a *App) optimizerPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icZap).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.OptTitle(),
		sub:   L.OptSubtitle(),
		actions: func() {
			ui.Button(L.OptProbeEncoders()).Key("opt-probe").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.probeAV1Encoders() })
			ui.Button(L.OptScanEligible()).Key("opt-scan").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
			).OnClick(func() { a.runOptimizerEligible() })
		},
	})

	ui.ScrollView().Key("opt-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// 5-stage verified pipeline visual stepper matching design/Optimizer.html.
			ui.Column().Key("opt-pipe").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(10),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icZap).Style(s.Width(16), s.Height(16), s.TextColor(p.accentText))
					ui.Text(L.OptPipelineTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					if a.optProbe != nil && a.optProbe.Preferred != "" {
						a.pill(a.optProbe.Preferred, p.success, p.successBg)
					}
				})
				ui.Text(L.OptPipelineDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				stages := []string{L.OptStageAnalyze(), L.OptStageTrial(), L.OptStageQuality(), L.OptStageEncode(), L.OptStageVerify()}
				activeStageIdx := -1
				if len(a.optJobs) > 0 {
					switch a.optJobs[0].Stage {
					case "analyzing":
						activeStageIdx = 0
					case "trial", "trial_encode":
						activeStageIdx = 1
					case "quality_eval":
						activeStageIdx = 2
					case "encoding", "full_encode":
						activeStageIdx = 3
					case "verifying", "committing":
						activeStageIdx = 4
					case "completed":
						activeStageIdx = 5
					}
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					for i, stg := range stages {
						bg, fg := p.pane, p.muted
						if activeStageIdx > i {
							bg, fg = p.successBg, p.success
						} else if activeStageIdx == i {
							bg, fg = p.tint, p.accentText
						}
						ui.Text(stg).Style(
							s.Padding(4, 10), s.Radius(999), s.Background(bg),
							s.FontSize(11), s.FontWeight(600), s.TextColor(fg),
						)
					}
				})
			})

			if a.optNotice != "" {
				ui.Row().Key("opt-notice").Style(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
				).Children(func() {
					ui.Text(a.optNotice).Style(s.FontSize(fontSmall), s.TextColor(p.text))
				})
			}

			// Per-library policy card.
			if len(a.libraries) > 1 {
				var opts []choiceOpt
				for _, lib := range a.libraries {
					l := lib
					opts = append(opts, choiceOpt{
						key: "optl-" + string(l.LibraryID), label: l.Name, active: a.selectedOptLib == l.LibraryID,
						onClick: func() {
							a.selectedOptLib = l.LibraryID
							a.optPolicy = storage.DefaultOptimizerPolicy(l.LibraryID)
							a.Refresh()
						},
					})
				}
				a.choiceRow(L.ActionSelectLibrary(), opts)
			}
			pol := a.optPolicy
			if pol.LibraryID == "" && len(a.libraries) > 0 {
				lid := a.selectedOptLib
				if lid == "" {
					lid = a.libraries[0].LibraryID
				}
				pol = storage.DefaultOptimizerPolicy(lid)
			}
			ui.Column().Key("opt-policy").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(12),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(L.OptPolicyTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					enLbl := L.SourcesDisabled()
					enBg, enFg := p.pane, p.text
					if pol.Enabled {
						enLbl = L.SourcesEnabled()
						enBg, enFg = p.tint, p.accentText
					}
					ui.Button(enLbl).Key("opt-toggle-en").Style(
						s.Background(enBg), s.TextColor(enFg), s.Radius(radiusCtl), s.Padding(5, 12),
					).OnClick(func() {
						next := pol
						next.Enabled = !pol.Enabled
						a.saveOptimizerPolicy(next)
					})
				})
				ui.Text(L.OptAutoEnableDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))

				// Profile selector.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptProfile()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					a.optSegBtn("prof-vis", L.OptProfileVisual(), pol.Profile == storage.OptProfileVisualFirst, func() {
						next := pol
						next.Profile = storage.OptProfileVisualFirst
						a.saveOptimizerPolicy(next)
					})
					a.optSegBtn("prof-bal", L.OptProfileBalanced(), pol.Profile == storage.OptProfileBalanced, func() {
						next := pol
						next.Profile = storage.OptProfileBalanced
						a.saveOptimizerPolicy(next)
					})
					a.optSegBtn("prof-arc", L.OptProfileArchival(), pol.Profile == storage.OptProfileArchival, func() {
						next := pol
						next.Profile = storage.OptProfileArchival
						a.saveOptimizerPolicy(next)
					})
				})

				// Replace mode selector.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptReplaceMode()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					a.optSegBtn("mode-rep", L.OptModeReplace(), pol.ReplaceMode == storage.OptModeReplace, func() {
						next := pol
						next.ReplaceMode = storage.OptModeReplace
						a.saveOptimizerPolicy(next)
					})
					a.optSegBtn("mode-keep", L.OptModeKeepBoth(), pol.ReplaceMode == storage.OptModeKeepBoth, func() {
						next := pol
						next.ReplaceMode = storage.OptModeKeepBoth
						a.saveOptimizerPolicy(next)
					})
					a.optSegBtn("mode-arc", L.OptModeArchive(), pol.ReplaceMode == storage.OptModeArchive, func() {
						next := pol
						next.ReplaceMode = storage.OptModeArchive
						a.saveOptimizerPolicy(next)
					})
				})

				// Savings gate, retention days & remote workers policy matching design/Optimizer.html.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.OptMinSavings()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					for _, pct := range []int{15, 20, 30} {
						v := pct
						a.optSegBtn(fmt.Sprintf("sav-%d", v), fmt.Sprintf("%d%%", v), pol.MinSavingsPct == v, func() {
							next := pol
							next.MinSavingsPct = v
							a.saveOptimizerPolicy(next)
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.OptRetentionDays()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					for _, days := range []int{7, 14, 30} {
						d := days
						a.optSegBtn(fmt.Sprintf("ret-%d", d), fmt.Sprintf("%dd", d), pol.RetentionDays == d, func() {
							next := pol
							next.RetentionDays = d
							a.saveOptimizerPolicy(next)
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptAllowRemote()).Style(s.FontSize(fontBody), s.TextColor(p.text), s.Grow(1))
					a.privacyToggleBtn("opt-remote-wk", pol.AllowRemoteWorkers, func() {
						next := pol
						next.AllowRemoteWorkers = !pol.AllowRemoteWorkers
						a.saveOptimizerPolicy(next)
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.OptMaxThreads()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					for _, th := range []int{0, 2, 4, 8} {
						v := th
						lbl := strconv.Itoa(v)
						if v == 0 {
							lbl = L.OptThreadsAuto()
						}
						a.optSegBtn(fmt.Sprintf("thr-%d", v), lbl, pol.MaxThreads == v, func() {
							next := pol
							next.MaxThreads = v
							a.saveOptimizerPolicy(next)
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.OptMinFreeGB()).Style(s.FontSize(fontBody), s.TextColor(p.text))
					ui.Box().Style(s.Grow(1))
					for _, gb := range []int{1, 2, 5, 10} {
						v := gb
						a.optSegBtn(fmt.Sprintf("free-%d", v), fmt.Sprintf("%d GB", v), pol.MinFreeGB == v, func() {
							next := pol
							next.MinFreeGB = v
							a.saveOptimizerPolicy(next)
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptOnlyOnAC()).Style(s.FontSize(fontBody), s.TextColor(p.text), s.Grow(1))
					a.privacyToggleBtn("opt-ac", pol.OnlyOnAC, func() {
						next := pol
						next.OnlyOnAC = !pol.OnlyOnAC
						a.saveOptimizerPolicy(next)
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptOnlyWhenIdle()).Style(s.FontSize(fontBody), s.TextColor(p.text), s.Grow(1))
					a.privacyToggleBtn("opt-idle", pol.OnlyWhenIdle, func() {
						next := pol
						next.OnlyWhenIdle = !pol.OnlyWhenIdle
						a.saveOptimizerPolicy(next)
					})
				})
				if pol.ReplaceMode == storage.OptModeArchive {
					opts := []choiceOpt{{
						key: "arc-local", label: L.OptArchiveLocal(), active: pol.ArchiveNodeID == "",
						onClick: func() {
							next := pol
							next.ArchiveNodeID = ""
							a.saveOptimizerPolicy(next)
						},
					}}
					for _, pr := range a.peerOverview.Paired {
						pp := pr
						opts = append(opts, choiceOpt{
							key: "arc-" + string(pp.NodeID), label: pp.DisplayName, active: pol.ArchiveNodeID == pp.NodeID,
							onClick: func() {
								next := pol
								next.ArchiveNodeID = pp.NodeID
								a.saveOptimizerPolicy(next)
							},
						})
					}
					a.choiceRow(L.OptArchiveNode(), opts)
				}
			})

			// Detected encoders & honest Apple Silicon / hardware capability card.
			ui.Column().Key("opt-encoders").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(8),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Text(L.OptEncodersTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				if a.optProbe == nil {
					ui.Text(L.OptProbeEncoders()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				} else {
					for _, enc := range a.optProbe.Encoders {
						e := enc
						ui.Row().Key("enc-"+e.Name).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							dotCol := p.muted
							if e.Available {
								dotCol = p.success
							}
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
							ui.Text(e.DisplayName).Style(s.FontSize(fontBody), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							if e.Available {
								a.pill(e.Name, p.success, p.successBg)
							} else {
								a.pill(L.OptEncoderUnavailable(), p.muted, p.pane)
							}
						})
					}
					if runtime.GOOS == "darwin" && (a.optProbe.HasAV1HWDecode || a.optProbe.HasH264HWEncode || a.optProbe.HasHEVCHWEncode) {
						ui.Row().Style(s.Width(s.Fill), s.PaddingTop(6), s.Gap(8), s.Wrap(true)).Children(func() {
							if a.optProbe.HasAV1HWDecode {
								a.pill(L.OptHWDecodeAV1(), p.success, p.successBg)
							}
							if a.optProbe.HasH264HWEncode || a.optProbe.HasHEVCHWEncode {
								a.pill(L.OptHWEncodeVT(), p.accentText, p.tint)
							}
						})
					}
				}
				if a.optWorkersProbed || len(a.optRemoteWorkers) > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border), s.Margin(4, 0))
					ui.Text(L.OptRemoteWorkersTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
					if len(a.optRemoteWorkers) == 0 {
						ui.Text(L.OptRemoteWorkersNone()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					} else {
						for _, rw := range a.optRemoteWorkers {
							enc := rw.Report.Preferred
							if enc == "" {
								enc = L.OptEncoderUnavailable()
							}
							ui.Row().Key("rwk-"+string(rw.Peer.NodeID)).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.accent), s.NoShrink(true))
								ui.Text(rw.Peer.DisplayName).Style(s.FontSize(fontBody), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
								a.pill(enc, p.accentText, p.tint)
							})
						}
					}
				}
			})

			// Recovery area card (human-friendly work titles + total bytes + days left, NEVER raw paths).
			var totalRecBytes int64
			for _, rec := range a.optRecoveries {
				totalRecBytes += rec.OrigBytes
			}
			ui.Column().Key("opt-recovery").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(8),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.OptRecoveryTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					if totalRecBytes > 0 {
						a.pill(fmtBytes(totalRecBytes), p.muted, p.pane)
					}
					ui.Button(L.OptPurgeExpired()).Key("opt-purge-exp").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
						s.BorderWidth(1), s.BorderColor(p.border),
					).OnClick(func() { a.purgeExpiredRecoveries() })
				})
				if len(a.optRecoveries) == 0 {
					ui.Text(L.OptRecoveryEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				} else {
					for _, rec := range a.optRecoveries {
						r := rec
						workLabel := a.lookupTitle(r.MediaID)
						if lbl, ok := a.workLabels[r.MediaID]; ok && lbl.Code != "" {
							workLabel = lbl.Code + " · " + workLabel
						} else if _, ok := a.workLabels[r.MediaID]; !ok && r.OrigRelPath != "" {
							base := filepath.Base(r.OrigRelPath)
							workLabel = strings.TrimSuffix(base, filepath.Ext(base))
						}
						sub := fmtBytes(r.OrigBytes)
						if c := m3CodecLabel(r.OrigCodec); c != "" {
							sub = c + " · " + sub
						}
						if !r.ExpiresAt.IsZero() {
							days := int(time.Until(r.ExpiresAt).Hours() / 24)
							if days < 0 {
								days = 0
							}
							sub += " · " + L.OptDaysLeft(strconv.Itoa(days))
						}
						ui.Row().Key("rec-"+r.RecoveryID).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(workLabel).Style(s.FontSize(fontBody), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							})
							if r.State == "needs_attention" {
								a.pill(L.TasksFilterAttention(), p.warn, p.warnBg)
							}
							ui.Button(L.OptRestore()).Key("rec-rst-"+r.RecoveryID).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
								s.BorderWidth(1), s.BorderColor(p.border),
							).OnClick(func() { a.restoreOptimized(r.RecoveryID) })
						})
					}
				}
			})

			// Recent jobs card (including Work Code/Title).
			ui.Column().Key("opt-jobs").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(8),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Text(L.OptRecentJobs()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				if len(a.optJobs) == 0 {
					ui.Text(L.OptNoJobs()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				} else {
					for _, job := range a.optJobs {
						j := job
						jobWork := a.lookupTitle(j.MediaID)
						if lbl, ok := a.workLabels[j.MediaID]; ok && lbl.Code != "" {
							jobWork = lbl.Code
						}
						ui.Row().Key("job-"+j.JobID).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							stFg, stBg := p.accentText, p.tint
							switch j.Stage {
							case "completed":
								stFg, stBg = p.success, p.successBg
							case "failed":
								stFg, stBg = p.danger, p.dangerBg
							case "skipped":
								stFg, stBg = p.warn, p.warnBg
							}
							a.pill(humanizeToken(j.Stage), stFg, stBg)
							ui.Text(jobWork).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.text))
							if j.Encoder != "" {
								ui.Text(j.Encoder).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							}
							if j.QualityMetric != "" {
								ui.Textf("%s %.2f · -%.1f%%", strings.ToUpper(j.QualityMetric), j.QualityScore, j.EstSavingsPct).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							}
							ui.Box().Style(s.Grow(1))
							ui.Text(j.Detail).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						})
					}
				}
			})
		})
	})
}

func (a *App) optSegBtn(key, label string, active bool, fn func()) {
	p := a.pal()
	bg, fg := p.pane, p.text
	if active {
		bg, fg = p.tint, p.accentText
	}
	ui.Button(label).Key(key).Style(
		s.Background(bg), s.TextColor(fg), s.Radius(radiusCtl), s.Padding(4, 10),
		s.BorderWidth(1), s.BorderColor(p.border),
	).OnClick(fn)
}

func (a *App) probeAV1Encoders() {
	if a.node == nil {
		return
	}
	hasOnlinePeer := false
	for _, pr := range a.peerOverview.Paired {
		if pr.Online {
			hasOnlinePeer = true
			break
		}
	}
	a.async(func() {
		rep := a.node.ProbeAV1Encoders(a.ctx)
		var workers []core.RemoteWorkerCap
		if hasOnlinePeer {
			workers, _ = a.node.ListRemoteAV1Workers(a.ctx)
		}
		a.later(func() {
			a.optProbe = &rep
			a.optRemoteWorkers = workers
			a.optWorkersProbed = hasOnlinePeer || len(workers) > 0
			if rep.Preferred != "" {
				a.optNotice = L.OptPreferredEncoder(rep.Preferred)
			} else {
				a.optNotice = L.OptNoEncoder()
			}
			a.changed()
		})
	})
}

func (a *App) saveOptimizerPolicy(pol storage.OptimizerPolicy) {
	if a.node == nil || pol.LibraryID == "" {
		return
	}
	a.async(func() {
		out, err := a.node.UpsertOptimizerPolicy(a.ctx, pol)
		a.later(func() {
			if err != nil {
				a.optNotice = err.Error()
			} else {
				a.optPolicy = out
			}
			a.Refresh()
		})
	})
}

func (a *App) runOptimizerEligible() {
	if a.node == nil || len(a.libraries) == 0 {
		return
	}
	libID := a.selectedOptLib
	if libID == "" {
		libID = a.libraries[0].LibraryID
	}
	a.async(func() {
		jobs, err := a.node.OptimizeLibraryEligible(a.ctx, libID, 0)
		a.later(func() {
			if err != nil {
				a.optNotice = err.Error()
			} else {
				a.optNotice = L.OptProcessedJobs(strconv.Itoa(len(jobs)))
			}
			a.Refresh()
		})
	})
}

func (a *App) restoreOptimized(recoveryID string) {
	if a.node == nil {
		return
	}
	a.async(func() {
		err := a.node.RestoreOptimizedOriginal(a.ctx, recoveryID)
		a.later(func() {
			if err != nil {
				a.optNotice = err.Error()
			} else {
				a.optNotice = L.OptRestoredNotice()
			}
			a.Refresh()
		})
	})
}

func (a *App) purgeExpiredRecoveries() {
	if a.node == nil {
		return
	}
	a.async(func() {
		cnt, _, err := a.node.PurgeExpiredOptimizerRecoveries(a.ctx)
		a.later(func() {
			if err != nil {
				a.optNotice = err.Error()
			} else {
				a.optNotice = L.OptPurgedNotice(strconv.Itoa(cnt))
			}
			a.Refresh()
		})
	})
}
