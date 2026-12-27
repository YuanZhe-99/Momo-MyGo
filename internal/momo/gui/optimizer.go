package gui

import (
	"context"
	"errors"
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/ffmpegbin"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/forms"
)

const ffmpegOfficialDownloadsURL = "https://ffmpeg.org/download.html"

func ffmpegInstallCommand() string {
	switch runtime.GOOS {
	case "windows":
		return "winget install Gyan.FFmpeg"
	case "darwin":
		return "brew install ffmpeg"
	default:
		return "sudo apt install ffmpeg"
	}
}

func ffmpegSourceLabel(src string) string {
	switch src {
	case ffmpegbin.SourceManaged:
		return L.OptFFmpegSourceManaged()
	case ffmpegbin.SourceCustom:
		return L.OptFFmpegSourceCustom()
	default:
		return L.OptFFmpegSourceSystem()
	}
}

func isFFmpegMissing(rep *optimizer.ProbeReport) bool {
	return rep != nil && !rep.FFmpegFound && rep.Preferred == ""
}

// optStageMeta maps an OptimizerJob.Stage token to a semantic statusPill tone
// and localized label without calling humanizeToken or exposing metric names.
func optStageMeta(stage string) (tone, label string) {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "analyzing":
		return "sync", L.OptStageAnalyze()
	case "trial", "trial_encode":
		return "sync", L.OptStageTrial()
	case "quality_eval":
		return "sync", L.OptStageQuality()
	case "encoding", "full_encode", "running":
		return "sync", L.OptStageEncode()
	case "verifying", "committing":
		return "sync", L.OptStageVerify()
	case "completed":
		return "ok", L.TaskStatusCompleted()
	case "failed":
		return "danger", L.TaskStatusFailed()
	case "skipped":
		return "warn", L.ImportReasonSkipNoLocalFile()
	case "cancelled", "canceled":
		return "muted", L.TaskStatusCancelled()
	default:
		return "muted", L.TaskStatusCompleted()
	}
}

// pairedDesktopPeers returns paired peers that are desktop nodes (excluding
// phones/tablets which cannot run AV1 encoding jobs).
func (a *App) pairedDesktopPeers() []storage.PairedPeer {
	var out []storage.PairedPeer
	for _, pr := range a.peerOverview.Paired {
		if strings.EqualFold(pr.DeviceKind, storage.DeviceKindMobile) || strings.EqualFold(pr.Platform, "android") {
			continue
		}
		out = append(out, pr)
	}
	return out
}

// optimizerPage renders the v0.2 AV1 Optimize view matching
// design/Optimizer.html: explicit library scopeBar, active scanBar for running
// jobs, 2-column Library rules vs This device split, friendly encoder display,
// recovery area with Restore and disabled Clean expired when empty, and
// localized recent jobs (no 5-stage VMAF/SSIM card or raw job details).
func (a *App) optimizerPage() {
	p := a.pal()
	st := a.getManageState()
	curLib := a.resolveManagedLibrary(a.selectedOptLib)
	var curLibID identity.LibraryID
	libName := L.ScopeNoLibraries()
	if curLib != nil {
		curLibID = curLib.LibraryID
		libName = curLib.Name
	}

	pol := a.optPolicy
	if curLibID != "" && pol.LibraryID != curLibID {
		pol = storage.DefaultOptimizerPolicy(curLibID)
	}

	var activeJob *storage.OptimizerJob
	runningCount := 0
	savedCount := 0
	var savedBytes int64
	for i := range a.optJobs {
		j := &a.optJobs[i]
		if mediagui.OptimizerActive(j.Stage) {
			runningCount++
			if activeJob == nil {
				activeJob = j
			}
		}
		if j.Stage == "completed" && (curLibID == "" || j.LibraryID == "" || j.LibraryID == curLibID) {
			savedCount++
			if j.OrigBytes > 0 && j.OutBytes > 0 && j.OrigBytes > j.OutBytes {
				savedBytes += j.OrigBytes - j.OutBytes
			} else if j.OrigBytes > 0 && j.ActualSavingsPct > 0 {
				savedBytes += int64(float64(j.OrigBytes) * j.ActualSavingsPct / 100.0)
			}
		}
	}

	var activeTask *storage.TaskRecord
	for i := range a.tasks {
		k := strings.ToLower(strings.TrimSpace(a.tasks[i].Kind))
		if (k == "optimize" || k == "optimizer" || k == "av1") && strings.EqualFold(a.tasks[i].Status, "running") {
			activeTask = &a.tasks[i]
			break
		}
	}
	if activeTask != nil && runningCount == 0 {
		runningCount = 1
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icZap).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.OptTitle(),
		sub:   L.OptSubtitle(),
		badge: func() {
			if runningCount > 0 {
				statusPill(p, "sync", L.OptRunningCount(runningCount))
			}
		},
		actions: func() {
			btn(p, btnOpts{
				key:      "opt-scan",
				icon:     icSearch,
				label:    L.OptFindVideos(),
				variant:  btnPrimary,
				small:    true,
				disabled: curLib == nil || st.optScanning || a.node == nil,
				onClick:  func() { a.runOptimizerEligible() },
			})
		},
	})

	a.scrollView("opt-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("optimizer-content", 1160).Style(s.Padding(20), s.Gap(18)).Children(func() {
			// Library scope bar.
			scopeBar(p, L.ScopeLibrary(), func() {
				a.libraryScopePicker(p, "opt-lib-sel", false, curLibID, func() identity.LibraryID {
					if l := a.resolveManagedLibrary(a.selectedOptLib); l != nil {
						return l.LibraryID
					}
					return ""
				}, func(lid identity.LibraryID) {
					a.selectedOptLib = lid
					a.selectedLibraryID = lid
					a.optPolicy = storage.DefaultOptimizerPolicy(lid)
					a.loadOptimizerPolicy(lid)
					a.changed()
				})
				if savedCount > 0 && savedBytes > 0 {
					ui.Text(L.OptSavedSummary(savedCount, fmtBytes(savedBytes))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
				ui.Box().Style(s.Grow(1))
			})

			// Active scanBar when an optimization job is running.
			if activeJob != nil || activeTask != nil {
				workTitle := L.OptTitle()
				detail := ""
				pct := float64(-1)
				countText := ""
				if activeJob != nil {
					workTitle = a.optJobWorkLabel(*activeJob)
					_, stageLbl := optStageMeta(activeJob.Stage)
					if activeJob.OrigBytes > 0 && activeJob.OutBytes > 0 {
						detail = L.OptActiveDetail(fmtBytes(activeJob.OrigBytes), fmtBytes(activeJob.OutBytes))
					} else {
						detail = stageLbl
					}
				}
				var cancelFn func()
				if activeTask != nil {
					if activeTask.ProgressPct >= 0 {
						pct = float64(activeTask.ProgressPct)
						countText = fmt.Sprintf("%d%%", activeTask.ProgressPct)
					}
					if detail == "" && activeTask.Detail != "" {
						detail = storage.RedactLog(activeTask.Detail)
					}
					tid := activeTask.TaskID
					if a.node != nil && tid != "" {
						cancelFn = func() {
							a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
						}
					}
				}
				scanBar(p, "opt-scan-bar", L.OptActiveLabel(workTitle), detail, countText, pct, func() {
					a.navigateTo(pageTasks)
				}, cancelFn)
			}

			if a.optNotice != "" {
				ui.Row().Key("opt-notice").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.tintBorder),
				).Children(func() {
					ui.Text(a.optNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
				})
			}

			// 2-column split: Library rules (left) vs This device + Recovery (right).
			ui.Row().Style(s.Width(s.Fill), s.Gap(18), s.Align(s.Start), s.Wrap(true)).Children(func() {
				// Left column: Library rules.
				ui.Column().Style(s.Grow(1), s.Basis(340), s.MinWidth(0), s.Gap(18)).Children(func() {
					a.optimizerLibraryColumn(p, curLib, libName, pol)
				})

				// Right column: This device hardware settings + remote workers + recovery.
				ui.Column().Style(s.Grow(1), s.Basis(340), s.MinWidth(0), s.Gap(18)).Children(func() {
					a.optimizerDeviceColumn(p, st)
					a.optimizerRecoverySection(p)
				})
			})

			// Recent jobs section (localized stages, friendly encoder name, no raw VMAF/SSIM/Detail).
			ui.Column().Key("opt-jobs").Style(s.Width(s.Fill)).Children(func() {
				sectionGroupHeader(p, L.OptRecentJobs(), "", "", nil)
				if len(a.optJobs) == 0 {
					insetList(p, false, func() {
						insetRow(p, nil, L.OptNoJobs(), "", nil)
					})
					return
				}
				rows := make([]func(), 0, len(a.optJobs))
				for _, job := range a.optJobs {
					j := job
					rows = append(rows, func() {
						stTone, stLbl := optStageMeta(j.Stage)
						workLbl := a.optJobWorkLabel(j)
						var meta []string
						if enc := mediagui.EncoderName(j.Encoder, nil); enc != "" {
							meta = append(meta, enc)
						}
						savings := j.ActualSavingsPct
						if savings <= 0 {
							savings = j.EstSavingsPct
						}
						if savings > 0 {
							meta = append(meta, fmt.Sprintf("-%.0f%%", savings))
						}
						if j.OrigBytes > 0 && j.OutBytes > 0 {
							meta = append(meta, fmtBytes(j.OrigBytes)+" → "+fmtBytes(j.OutBytes))
						}
						sub := strings.Join(meta, " · ")
						ui.Box().Key("job-" + j.JobID).Style(s.Width(s.Fill)).Children(func() {
							insetRow(p, nil, workLbl, sub, func() {
								statusPill(p, stTone, stLbl)
							})
						})
					})
				}
				insetList(p, false, rows...)
			})
		})
	})
}

// optimizerLibraryColumn renders the per-library AV1 rules column.
func (a *App) optimizerLibraryColumn(p *palette, curLib *storage.Library, libName string, pol storage.OptimizerPolicy) {
	ui.Column().Key("opt-policy").Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.OptLibraryRulesTitle(libName), L.ScopeLibrary(), "", nil)
		if curLib == nil {
			emptyBox(p, icZap, L.ScopeNoLibraries(), L.OptSubtitle(), nil)
			return
		}

		desktopPeers := a.pairedDesktopPeers()
		rows := []func(){
			// Enabled switch.
			func() {
				insetRow(p, nil, L.OptAutoEnable(), L.OptAutoEnableDesc(), func() {
					toggleSwitch("opt-toggle-en", pol.Enabled, a.node == nil, func(nextVal bool) {
						next := pol
						next.Enabled = nextVal
						a.saveOptimizerPolicy(next)
					}).Label(L.OptAutoEnable())
				})
			},
			// Quality preset.
			func() {
				(&forms.Rows{}).Field("opt-qual", nil, L.OptProfile(), L.OptQualityDesc(), func() {
					preferenceChoices("opt-qual-seg", L.OptProfile(), []segOpt{
						{
							key: "prof-bal", label: L.OptQualityBalanced(), active: pol.Profile == storage.OptProfileBalanced,
							onClick: func() {
								next := pol
								next.Profile = storage.OptProfileBalanced
								a.saveOptimizerPolicy(next)
							},
						},
						{
							key: "prof-vis", label: L.OptQualityHigh(), active: pol.Profile == storage.OptProfileVisualFirst,
							onClick: func() {
								next := pol
								next.Profile = storage.OptProfileVisualFirst
								a.saveOptimizerPolicy(next)
							},
						},
						{
							key: "prof-arc", label: L.OptQualityArchival(), active: pol.Profile == storage.OptProfileArchival,
							onClick: func() {
								next := pol
								next.Profile = storage.OptProfileArchival
								a.saveOptimizerPolicy(next)
							},
						},
					})
				})
			},
			// Replace mode.
			func() {
				(&forms.Rows{}).Field("opt-mode", nil, L.OptReplaceMode(), L.OptReplaceModeDesc(), func() {
					preferenceChoices("opt-mode-seg", L.OptReplaceMode(), []segOpt{
						{
							key: "mode-rep", label: L.OptModeReplace(), active: pol.ReplaceMode == storage.OptModeReplace,
							onClick: func() {
								next := pol
								next.ReplaceMode = storage.OptModeReplace
								a.saveOptimizerPolicy(next)
							},
						},
						{
							key: "mode-keep", label: L.OptModeKeepBoth(), active: pol.ReplaceMode == storage.OptModeKeepBoth,
							onClick: func() {
								next := pol
								next.ReplaceMode = storage.OptModeKeepBoth
								a.saveOptimizerPolicy(next)
							},
						},
						{
							key: "mode-arc", label: L.OptModeArchive(), active: pol.ReplaceMode == storage.OptModeArchive,
							onClick: func() {
								next := pol
								next.ReplaceMode = storage.OptModeArchive
								a.saveOptimizerPolicy(next)
							},
						},
					})
				})
			},
		}

		// Optional archive destination when ReplaceMode == archive.
		if pol.ReplaceMode == storage.OptModeArchive {
			rows = append(rows, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8)).Children(func() {
					ui.Text(L.OptArchiveNode()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
					opts := []segOpt{{
						key: "arc-local", label: L.OptArchiveLocal(), active: pol.ArchiveNodeID == "",
						onClick: func() {
							next := pol
							next.ArchiveNodeID = ""
							a.saveOptimizerPolicy(next)
						},
					}}
					for _, pr := range desktopPeers {
						pp := pr
						opts = append(opts, segOpt{
							key: "arc-" + string(pp.NodeID), label: pp.DisplayName, active: pol.ArchiveNodeID == pp.NodeID,
							onClick: func() {
								next := pol
								next.ArchiveNodeID = pp.NodeID
								a.saveOptimizerPolicy(next)
							},
						})
					}
					optimizerSelect("opt-arc-seg", L.OptArchiveNode(), opts)
				})
			})
		}

		rows = append(rows,
			// Minimum space saved %.
			func() {
				(&forms.Rows{}).Field("opt-sav", nil, L.OptMinSavings(), L.OptMinSavingsDesc(), func() {
					opts := make([]segOpt, 0, 3)
					for _, pct := range []int{15, 20, 30} {
						v := pct
						opts = append(opts, segOpt{
							key: fmt.Sprintf("sav-%d", v), label: fmt.Sprintf("%d%%", v), active: pol.MinSavingsPct == v,
							onClick: func() {
								next := pol
								next.MinSavingsPct = v
								a.saveOptimizerPolicy(next)
							},
						})
					}
					optimizerSelect("opt-sav-seg", L.OptMinSavings(), opts)
				})
			},
			// Recovery retention days (localized via L.DaysCount, never "%dd").
			func() {
				(&forms.Rows{}).Field("opt-ret", nil, L.OptRetentionDays(), "", func() {
					opts := make([]segOpt, 0, 3)
					for _, days := range []int{7, 14, 30} {
						d := days
						opts = append(opts, segOpt{
							key: fmt.Sprintf("ret-%d", d), label: L.DaysCount(d), active: pol.RetentionDays == d,
							onClick: func() {
								next := pol
								next.RetentionDays = d
								a.saveOptimizerPolicy(next)
							},
						})
					}
					optimizerSelect("opt-ret-seg", L.OptRetentionDays(), opts)
				})
			},
			// Encode locally switch.
			func() {
				insetRow(p, nil, L.OptEncodeLocally(), L.OptEncodeOnDesc(), func() {
					toggleSwitch("opt-enc-local", pol.EncodeLocally, a.node == nil, func(nextVal bool) {
						next := pol
						next.EncodeLocally = nextVal
						a.saveOptimizerPolicy(next)
					}).Label(L.OptEncodeLocally())
				})
			},
			// WorkerNodeIDs multi-select from paired desktop devices (disabled if 0 peers).
			func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(L.OptWorkerDevices()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						if len(desktopPeers) == 0 {
							btn(p, btnOpts{
								key:      "opt-wk-none",
								label:    L.DevicesNoDevices(),
								variant:  btnDefault,
								small:    true,
								disabled: true,
							})
						}
					})
					if len(desktopPeers) > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							for _, pr := range desktopPeers {
								pp := pr
								selected := slices.Contains(pol.WorkerNodeIDs, pp.NodeID)
								variant := btnDefault
								var ic *ui.SVG
								if selected {
									variant = btnPrimary
									ic = icCheck
								}
								btn(p, btnOpts{
									key:      "opt-wk-" + string(pp.NodeID),
									icon:     ic,
									label:    pp.DisplayName,
									variant:  variant,
									small:    true,
									disabled: a.node == nil,
									onClick: func() {
										next := pol
										ids := make([]identity.NodeID, 0, len(pol.WorkerNodeIDs)+1)
										for _, id := range pol.WorkerNodeIDs {
											if id != pp.NodeID {
												ids = append(ids, id)
											}
										}
										if !selected {
											ids = append(ids, pp.NodeID)
										}
										next.WorkerNodeIDs = ids
										next.AllowRemoteWorkers = len(ids) > 0
										a.saveOptimizerPolicy(next)
									},
								})
							}
						})
					}
				})
			},
		)

		insetList(p, false, rows...)
	})
}

// optimizerDeviceColumn renders the device-local AV1 hardware controls and
// probed encoder list, persisted via core.Node.UpdateDeviceAV1Settings.
func (a *App) optimizerDeviceColumn(p *palette, st *manageOpsState) {
	var cfg config.NodeConfig
	if a.node != nil {
		cfg = a.node.Config()
	} else {
		cfg.AV1MinFreeGB = config.DefaultAV1MinFreeGB
	}
	maxThreads := cfg.EffectiveAV1MaxThreads()
	minFreeGB := cfg.EffectiveAV1MinFreeGB()

	ui.Column().Key("opt-encoders").Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.OptDeviceSectionTitle(), L.ScopeDevice(), "", func() {
			btn(p, btnOpts{
				key:      "opt-probe",
				icon:     icRefresh,
				label:    L.OptReCheck(),
				variant:  btnGhost,
				small:    true,
				disabled: st.optProbing || st.optFFmpegInstalling || a.node == nil,
				onClick:  func() { a.probeAV1Encoders() },
			})
		})

		ffmpegMissing := isFFmpegMissing(a.optProbe)
		hasDetails := false
		if a.optProbe != nil && !ffmpegMissing {
			if a.optProbe.FFmpegVersion != "" {
				hasDetails = true
			}
			for _, e := range a.optProbe.Encoders {
				if !e.Available && strings.TrimSpace(e.Reason) != "" {
					hasDetails = true
					break
				}
			}
		}

		rows := []func(){
			// FFmpeg runtime & encoder availability row.
			func() {
				if st.optFFmpegInstalling {
					prog := st.optFFmpegProgress
					detail := L.OptFFmpegInstalling()
					switch prog.Phase {
					case "downloading":
						if prog.TotalBytes > 0 {
							detail = L.OptFFmpegDownloading(fmtBytes(prog.DownloadedBytes), fmtBytes(prog.TotalBytes))
						}
					case "extracting", "verifying":
						detail = L.OptFFmpegExtracting()
					}
					pct := float64(prog.Percent)
					pctText := ""
					if prog.Percent > 0 {
						pctText = fmt.Sprintf("%d%%", prog.Percent)
					} else {
						pct = -1
					}
					ui.Box().Key("opt-ffmpeg-prog").Style(s.Width(s.Fill), s.Padding(12, 14)).Children(func() {
						scanBar(p, "opt-ffmpeg-bar", L.OptFFmpegInstalling(), detail, pctText, pct, func() {
							a.navigateTo(pageTasks)
						}, func() {
							if st.optFFmpegCancel != nil {
								st.optFFmpegCancel()
							}
						})
					})
					return
				}

				if ffmpegMissing {
					cmdHint := ffmpegInstallCommand()
					ui.Column().Key("opt-ffmpeg-missing").Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(p.warn), s.NoShrink(true))
							ui.Text(L.OptFFmpegMissing()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							statusPill(p, "warn", L.OptEncoderUnavailable())
						})
						ui.Text(L.OptFFmpegMissingDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							if ffmpegbin.SupportedPlatform() {
								btn(p, btnOpts{
									key:      "opt-ffmpeg-install",
									icon:     icDownload,
									label:    L.OptFFmpegInstallBtn(),
									variant:  btnPrimary,
									small:    true,
									disabled: a.node == nil || st.optProbing,
									onClick:  func() { a.installManagedFFmpeg() },
								})
							}
							btn(p, btnOpts{
								key:      "opt-ffmpeg-choose",
								icon:     icFolderOpen,
								label:    L.OptFFmpegChooseBtn(),
								variant:  btnDefault,
								small:    true,
								disabled: a.node == nil || st.optProbing,
								onClick:  func() { a.pickCustomFFmpegPath() },
							})
						})
						ui.Column().Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
						).Children(func() {
							ui.Text(L.OptFFmpegManualHint(cmdHint)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
								btn(p, btnOpts{
									key:     "opt-ffmpeg-copy",
									icon:    icCopy,
									label:   L.OptFFmpegCopyCmd(),
									variant: btnGhost,
									small:   true,
									onClick: func() { a.copyFFmpegInstallCmd(cmdHint) },
								})
								btn(p, btnOpts{
									key:     "opt-ffmpeg-open-web",
									icon:    icExternal,
									label:   L.OptFFmpegOpenDownloads(),
									variant: btnGhost,
									small:   true,
									onClick: func() { a.openFFmpegDownloadPage() },
								})
							})
						})
					})
					return
				}

				encSub := L.OptReCheck()
				encTone, encPill := "muted", L.SourceStatusUnverified()
				if st.optProbing && a.optProbe == nil {
					encSub = L.OptFFmpegChecking()
				}
				if a.optProbe != nil {
					if a.optProbe.Preferred != "" {
						encSub = mediagui.EncoderName(a.optProbe.Preferred, a.optProbe.Encoders)
						encTone, encPill = "ok", L.SourceStatusReady()
					} else {
						encSub = L.OptNoEncoder()
						encTone, encPill = "muted", L.OptEncoderUnavailable()
					}
				}
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					if a.optProbe != nil {
						srcLbl := ffmpegSourceLabel(a.optProbe.FFmpegSource)
						insetRow(p, nil, L.OptFFmpegTitle(), srcLbl, func() {
							statusPill(p, "ok", L.SourceStatusReady())
						})
						ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16, 10, 16), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							btn(p, btnOpts{
								key:      "opt-ffmpeg-choose",
								icon:     icFolderOpen,
								label:    L.OptFFmpegChooseBtn(),
								variant:  btnDefault,
								small:    true,
								disabled: a.node == nil || st.optProbing,
								onClick:  func() { a.pickCustomFFmpegPath() },
							})
							if cfg.FFmpegPath != "" {
								btn(p, btnOpts{
									key:      "opt-ffmpeg-reset",
									label:    L.OptFFmpegResetBtn(),
									variant:  btnGhost,
									small:    true,
									disabled: a.node == nil || st.optProbing,
									onClick:  func() { a.resetCustomFFmpegPath() },
								})
							}
							if a.optProbe.ManagedInstalled {
								btn(p, btnOpts{
									key:      "opt-ffmpeg-remove",
									icon:     icTrash,
									label:    L.OptFFmpegRemoveBtn(),
									variant:  btnGhost,
									small:    true,
									disabled: a.node == nil || st.optProbing,
									onClick:  func() { a.removeManagedFFmpeg() },
								})
							} else if ffmpegbin.SupportedPlatform() && a.optProbe.Preferred == "" {
								btn(p, btnOpts{
									key:      "opt-ffmpeg-install",
									icon:     icDownload,
									label:    L.OptFFmpegInstallBtn(),
									variant:  btnPrimary,
									small:    true,
									disabled: a.node == nil || st.optProbing,
									onClick:  func() { a.installManagedFFmpeg() },
								})
							}
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
					}
					insetRow(p, nil, L.OptAvailableEncoder(), encSub, func() {
						statusPill(p, encTone, encPill)
					})
					if a.optProbe != nil && len(a.optProbe.Encoders) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Padding(0, 16), s.PaddingBottom(10), s.Gap(6)).Children(func() {
							for _, enc := range a.optProbe.Encoders {
								e := enc
								dotCol := p.faint
								if e.Available {
									dotCol = p.successDot
								}
								ui.Row().Key("enc-"+e.Name).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
									ui.Text(mediagui.EncoderDisplay(e)).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
									if e.Available {
										statusPill(p, "ok", L.SourceStatusReady())
									} else {
										statusPill(p, "muted", L.OptEncoderUnavailable())
									}
								})
							}
							if runtime.GOOS == "darwin" && (a.optProbe.HasAV1HWDecode || a.optProbe.HasH264HWEncode || a.optProbe.HasHEVCHWEncode) {
								ui.Row().Style(s.Width(s.Fill), s.PaddingTop(4), s.Gap(6), s.Wrap(true)).Children(func() {
									if a.optProbe.HasAV1HWDecode {
										statusPill(p, "ok", L.OptHWDecodeAV1())
									}
									if a.optProbe.HasH264HWEncode || a.optProbe.HasHEVCHWEncode {
										statusPill(p, "accent", L.OptHWEncodeVT())
									}
								})
							}
							if hasDetails {
								toggleLbl := L.OptProbeDetailsToggle()
								if st.optProbeDetailsOpen {
									toggleLbl = L.ActionHideDetails()
								}
								ui.Row().Style(s.Width(s.Fill), s.PaddingTop(4)).Children(func() {
									btn(p, btnOpts{
										key:     "opt-probe-details-toggle",
										label:   toggleLbl,
										variant: btnGhost,
										small:   true,
										onClick: a.act(func() { st.optProbeDetailsOpen = !st.optProbeDetailsOpen }),
									})
								})
								if st.optProbeDetailsOpen {
									ui.Column().Key("opt-probe-details").Style(
										s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
										s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(4),
									).Children(func() {
										if v := storage.RedactLog(a.optProbe.FFmpegVersion); v != "" {
											ui.Text(v).Style(s.FontSize(11.5), s.TextColor(p.muted))
										}
										for _, enc := range a.optProbe.Encoders {
											if enc.Available || strings.TrimSpace(enc.Reason) == "" {
												continue
											}
											ui.Text(mediagui.EncoderDisplay(enc)+": "+storage.RedactLog(enc.Reason)).Style(s.FontSize(11.5), s.TextColor(p.muted))
										}
									})
								}
							}
						})
					}
				})
			},
			// Only on AC.
			func() {
				insetRow(p, nil, L.OptOnlyOnAC(), "", func() {
					toggleSwitch("opt-ac", cfg.AV1OnlyOnAC, a.node == nil, func(nextVal bool) {
						v := nextVal
						a.updateDeviceAV1Settings(core.DeviceAV1Settings{OnlyOnAC: &v})
					}).Label(L.OptOnlyOnAC())
				})
			},
			// Only when idle.
			func() {
				insetRow(p, nil, L.OptOnlyWhenIdle(), "", func() {
					toggleSwitch("opt-idle", cfg.AV1OnlyWhenIdle, a.node == nil, func(nextVal bool) {
						v := nextVal
						a.updateDeviceAV1Settings(core.DeviceAV1Settings{OnlyWhenIdle: &v})
					}).Label(L.OptOnlyWhenIdle())
				})
			},
			// CPU threads.
			func() {
				(&forms.Rows{}).Field("opt-thr", nil, L.OptMaxThreads(), "", func() {
					opts := make([]segOpt, 0, 4)
					for _, th := range []int{0, 2, 4, 8} {
						v := th
						lbl := strconv.Itoa(v)
						if v == 0 {
							lbl = L.OptThreadsAuto()
						}
						opts = append(opts, segOpt{
							key: fmt.Sprintf("thr-%d", v), label: lbl, active: maxThreads == v, disabled: a.node == nil,
							onClick: func() {
								val := v
								a.updateDeviceAV1Settings(core.DeviceAV1Settings{MaxThreads: &val})
							},
						})
					}
					optimizerSelect("opt-thr-seg", L.OptMaxThreads(), opts)
				})
			},
			// Minimum free disk space (localized via L.GBUnit, never "%d GB").
			func() {
				(&forms.Rows{}).Field("opt-free", nil, L.OptMinFreeGB(), "", func() {
					opts := make([]segOpt, 0, 4)
					for _, gb := range []int{1, 2, 5, 10} {
						v := gb
						opts = append(opts, segOpt{
							key: fmt.Sprintf("free-%d", v), label: L.GBUnit(v), active: minFreeGB == v, disabled: a.node == nil,
							onClick: func() {
								val := v
								a.updateDeviceAV1Settings(core.DeviceAV1Settings{MinFreeGB: &val})
							},
						})
					}
					optimizerSelect("opt-free-seg", L.OptMinFreeGB(), opts)
				})
			},
		}

		insetList(p, false, rows...)
	})

	// Probed remote worker devices (friendly encoder names).
	if a.optWorkersProbed || len(a.optRemoteWorkers) > 0 {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			sectionGroupHeader(p, L.OptRemoteWorkersTitle(), "", "", nil)
			if len(a.optRemoteWorkers) == 0 {
				insetList(p, false, func() {
					insetRow(p, nil, L.OptRemoteWorkersNone(), "", nil)
				})
				return
			}
			rows := make([]func(), 0, len(a.optRemoteWorkers))
			for _, rw := range a.optRemoteWorkers {
				worker := rw
				rows = append(rows, func() {
					encLbl := mediagui.EncoderName(worker.Report.Preferred, worker.Report.Encoders)
					tone := "accent"
					if encLbl == "" {
						encLbl = L.OptEncoderUnavailable()
						tone = "muted"
					}
					ui.Box().Key("rwk-" + string(worker.Peer.NodeID)).Style(s.Width(s.Fill)).Children(func() {
						insetRow(p, nil, worker.Peer.DisplayName, "", func() {
							statusPill(p, tone, encLbl)
						})
					})
				})
			}
			insetList(p, false, rows...)
		})
	}
}

// optimizerRecoverySection renders the optimizer recovery insetList with
// Restore buttons and Purge expired disabled when 0 recoveries exist.
func (a *App) optimizerRecoverySection(p *palette) {
	var totalRecBytes int64
	for _, rec := range a.optRecoveries {
		totalRecBytes += rec.OrigBytes
	}
	rightMeta := ""
	if totalRecBytes > 0 {
		rightMeta = fmtBytes(totalRecBytes)
	}

	st := a.getManageState()
	ui.Column().Key("opt-recovery").Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.OptRecoveryTitle(), "", rightMeta, func() {
			btn(p, btnOpts{
				key:      "opt-purge-exp",
				label:    L.OptPurgeExpired(),
				variant:  btnGhost,
				small:    true,
				disabled: len(a.optRecoveries) == 0 || a.node == nil,
				onClick:  func() { a.purgeExpiredRecoveries() },
			})
		})
		if len(a.optRecoveries) == 0 {
			insetList(p, false, func() {
				insetRow(p, nil, L.OptRecoveryEmpty(), "", nil)
			})
			return
		}
		rows := make([]func(), 0, len(a.optRecoveries))
		for _, rec := range a.optRecoveries {
			r := rec
			rows = append(rows, func() {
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
				ui.Box().Key("rec-" + r.RecoveryID).Style(s.Width(s.Fill)).Children(func() {
					insetRow(p, nil, workLabel, sub, func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							if r.State == "needs_attention" {
								statusPill(p, "warn", L.TasksFilterAttention())
							}
							if st.optConfirmDelRecID == r.RecoveryID {
								btn(p, btnOpts{
									key:      "rec-del-cancel-" + r.RecoveryID,
									label:    L.ActionCancel(),
									variant:  btnGhost,
									small:    true,
									disabled: st.optRecBusy,
									onClick:  a.act(func() { st.optConfirmDelRecID = "" }),
								})
								btn(p, btnOpts{
									key:      "rec-del-ok-" + r.RecoveryID,
									icon:     icTrash,
									label:    L.RecoveryConfirmDelete(),
									variant:  btnDanger,
									small:    true,
									disabled: a.node == nil || st.optRecBusy,
									onClick:  func() { a.deleteOptimizerRecovery(r.RecoveryID) },
								})
								return
							}
							btn(p, btnOpts{
								key:      "rec-rst-" + r.RecoveryID,
								icon:     icUndo,
								label:    L.OptRestore(),
								variant:  btnDefault,
								small:    true,
								disabled: a.node == nil || st.optRecBusy,
								onClick:  func() { a.restoreOptimized(r.RecoveryID) },
							})
							btn(p, btnOpts{
								key:      "rec-del-" + r.RecoveryID,
								icon:     icTrash,
								label:    L.DupActionDelete(),
								variant:  btnGhost,
								small:    true,
								disabled: a.node == nil || st.optRecBusy,
								onClick:  a.act(func() { st.optConfirmDelRecID = r.RecoveryID }),
							})
						})
					})
				})
			})
		}
		insetList(p, false, rows...)
	})
}

// optJobWorkLabel resolves a concise display caption (code or title) for j.
func (a *App) optJobWorkLabel(j storage.OptimizerJob) string {
	if lbl, ok := a.workLabels[j.MediaID]; ok && lbl.Code != "" {
		return lbl.Code
	}
	return a.lookupTitle(j.MediaID)
}

// loadOptimizerPolicy fetches the saved OptimizerPolicy for libraryID
// asynchronously, discarding stale responses when the user switches libraries.
func (a *App) loadOptimizerPolicy(libraryID identity.LibraryID) {
	if a.node == nil || libraryID == "" {
		return
	}
	st := a.getManageState()
	st.optPolicySeq++
	seq := st.optPolicySeq
	a.async(func() {
		pol, err := a.node.GetOptimizerPolicy(a.ctx, libraryID)
		if err != nil {
			return
		}
		a.later(func() {
			if st.optPolicySeq != seq || a.selectedOptLib != libraryID {
				return
			}
			a.optPolicy = pol
		})
	})
}

// updateDeviceAV1Settings persists device-local AV1 scheduling and hardware
// limits via core.Node.UpdateDeviceAV1Settings.
func (a *App) updateDeviceAV1Settings(in core.DeviceAV1Settings) {
	if a.node == nil {
		return
	}
	a.async(func() {
		_, err := a.node.UpdateDeviceAV1Settings(in)
		a.later(func() {
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				a.optNotice = ""
			}
			a.changed()
		})
	})
}

// probeAV1Encoders forces a fresh local AV1 encoder capability probe via
// ProbeAV1EncodersForce and refreshes online remote worker capabilities.
func (a *App) probeAV1Encoders() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.optProbing = true
	a.changed()
	hasOnlinePeer := false
	for _, pr := range a.peerOverview.Paired {
		if pr.Online {
			hasOnlinePeer = true
			break
		}
	}
	a.async(func() {
		rep := a.node.ProbeAV1EncodersForce(a.ctx)
		var workers []core.RemoteWorkerCap
		if hasOnlinePeer {
			workers, _ = a.node.ListRemoteAV1Workers(a.ctx)
		}
		a.later(func() {
			st.optProbing = false
			a.optProbe = &rep
			a.optRemoteWorkers = workers
			a.optWorkersProbed = hasOnlinePeer || len(workers) > 0
			if rep.Preferred != "" {
				a.optNotice = L.OptPreferredEncoder(mediagui.EncoderName(rep.Preferred, rep.Encoders))
			} else if isFFmpegMissing(&rep) {
				a.optNotice = L.OptFFmpegMissing()
			} else {
				a.optNotice = L.OptNoEncoder()
			}
			a.changed()
		})
	})
}

// installManagedFFmpeg downloads and verifies the pinned desktop FFmpeg and
// FFprobe runtime into <dataDir>/bin with live progress updates and automatic
// encoder re-probing on completion.
func (a *App) installManagedFFmpeg() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	if st.optFFmpegInstalling {
		return
	}
	installCtx, cancel := context.WithCancel(a.ctx)
	st.optFFmpegInstalling = true
	st.optFFmpegProgress = ffmpegbin.InstallProgress{Phase: "downloading"}
	st.optFFmpegCancel = cancel
	a.optNotice = ""
	a.changed()

	a.async(func() {
		rep, err := a.node.InstallManagedFFmpeg(installCtx, func(p ffmpegbin.InstallProgress) {
			prog := p
			a.later(func() {
				if st.optFFmpegInstalling {
					st.optFFmpegProgress = prog
				}
			})
		})
		a.later(func() {
			cancel()
			st.optFFmpegInstalling = false
			st.optFFmpegCancel = nil
			st.optFFmpegProgress = ffmpegbin.InstallProgress{}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.optNotice = L.TaskStatusCancelled()
				} else {
					a.optNotice = uiErr(err)
				}
			} else {
				cp := rep
				a.optProbe = &cp
				a.optNotice = L.OptFFmpegInstalledNotice()
				a.diagBundle = nil
			}
			a.Refresh()
		})
	})
}

// removeManagedFFmpeg deletes only the app-managed FFmpeg/FFprobe binaries
// under <dataDir>/bin and re-probes encoders.
func (a *App) removeManagedFFmpeg() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	if st.optProbing || st.optFFmpegInstalling {
		return
	}
	st.optProbing = true
	a.changed()
	a.async(func() {
		rep, err := a.node.RemoveManagedFFmpeg(a.ctx)
		a.later(func() {
			st.optProbing = false
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				cp := rep
				a.optProbe = &cp
				a.optNotice = L.OptFFmpegRemovedNotice()
				a.diagBundle = nil
			}
			a.Refresh()
		})
	})
}

// pickCustomFFmpegPath opens a native file picker so the user can point Momo
// MyGo to a local portable or custom ffmpeg executable.
func (a *App) pickCustomFFmpegPath() {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	opts := mygo.OpenDialogOptions{
		Parent: win,
		Title:  L.OptFFmpegChooseBtn(),
	}
	if runtime.GOOS == "windows" {
		opts.Filters = []mygo.FileFilter{{Name: "FFmpeg (ffmpeg.exe)", Extensions: []string{"exe"}}}
	}
	a.async(func() {
		paths, err := mygo.Dialog.Open(opts)
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		a.applyCustomFFmpegPath(paths[0])
	})
}

// resetCustomFFmpegPath clears any custom FFmpeg path override back to
// automatic discovery and re-probes encoders.
func (a *App) resetCustomFFmpegPath() {
	a.applyCustomFFmpegPath("")
}

func (a *App) applyCustomFFmpegPath(path string) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.optProbing = true
	a.changed()
	a.async(func() {
		_, rep, err := a.node.SetFFmpegPath(a.ctx, path)
		a.later(func() {
			st.optProbing = false
			if err != nil {
				if errors.Is(err, ffmpegbin.ErrInvalidBinary) {
					a.optNotice = L.OptFFmpegInvalidPath()
				} else {
					a.optNotice = uiErr(err)
				}
			} else {
				cp := rep
				a.optProbe = &cp
				a.diagBundle = nil
				if rep.Preferred != "" {
					a.optNotice = L.OptPreferredEncoder(mediagui.EncoderName(rep.Preferred, rep.Encoders))
				} else if isFFmpegMissing(&rep) {
					a.optNotice = L.OptFFmpegMissing()
				} else {
					a.optNotice = L.OptNoEncoder()
				}
			}
			a.Refresh()
		})
	})
}

func (a *App) copyFFmpegInstallCmd(cmd string) {
	mygo.Clipboard.WriteText(cmd)
	a.optNotice = L.OptFFmpegCopiedNotice()
	a.changed()
}

func (a *App) openFFmpegDownloadPage() {
	st := a.getManageState()
	fn := st.openExternalFn
	if fn == nil {
		fn = mygo.Shell.OpenExternal
	}
	if err := fn(ffmpegOfficialDownloadsURL); err != nil {
		a.optNotice = uiErr(err)
		a.changed()
	}
}

// saveOptimizerPolicy persists per-library AV1 optimizer rules via
// UpsertOptimizerPolicy and refreshes state.
func (a *App) saveOptimizerPolicy(pol storage.OptimizerPolicy) {
	if a.node == nil || pol.LibraryID == "" {
		return
	}
	a.async(func() {
		out, err := a.node.UpsertOptimizerPolicy(a.ctx, pol)
		a.later(func() {
			if err != nil {
				a.optNotice = uiErr(err)
			} else if a.selectedOptLib == out.LibraryID {
				a.optPolicy = out
				a.optNotice = ""
			}
			a.Refresh()
		})
	})
}

// runOptimizerEligible scans and queues eligible videos for AV1 optimization
// in the explicitly selected library.
func (a *App) runOptimizerEligible() {
	if a.node == nil {
		return
	}
	lib := a.resolveManagedLibrary(a.selectedOptLib)
	if lib == nil {
		return
	}
	st := a.getManageState()
	st.optScanning = true
	a.changed()
	libID := lib.LibraryID
	a.async(func() {
		jobs, err := a.node.OptimizeLibraryEligible(a.ctx, libID, 0)
		a.later(func() {
			st.optScanning = false
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				a.optNotice = L.OptProcessedJobs(strconv.Itoa(len(jobs)))
			}
			a.Refresh()
		})
	})
}

// restoreOptimized restores an original media file from the AV1 recovery area.
func (a *App) restoreOptimized(recoveryID string) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.optConfirmDelRecID = ""
	a.async(func() {
		err := a.node.RestoreOptimizedOriginal(a.ctx, recoveryID)
		a.later(func() {
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				a.organizePlan = nil
				a.optNotice = L.OptRestoredNotice()
			}
			a.Refresh()
		})
	})
}

// deleteOptimizerRecovery permanently removes one original from the AV1 recovery area.
func (a *App) deleteOptimizerRecovery(recoveryID string) {
	if a.node == nil || recoveryID == "" {
		return
	}
	st := a.getManageState()
	if st.optRecBusy {
		return
	}
	st.optRecBusy = true
	st.optConfirmDelRecID = ""
	a.changed()
	a.async(func() {
		freed, err := a.node.DeleteOptimizerRecovery(a.ctx, recoveryID)
		a.later(func() {
			st.optRecBusy = false
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				a.optNotice = L.RecoveryDeletedNotice(fmtBytes(freed))
			}
			a.Refresh()
		})
	})
}

// purgeExpiredRecoveries removes expired originals from the AV1 recovery area.
func (a *App) purgeExpiredRecoveries() {
	if a.node == nil {
		return
	}
	a.async(func() {
		cnt, _, err := a.node.PurgeExpiredOptimizerRecoveries(a.ctx)
		a.later(func() {
			if err != nil {
				a.optNotice = uiErr(err)
			} else {
				a.optNotice = L.OptPurgedNotice(strconv.Itoa(cnt))
			}
			a.Refresh()
		})
	})
}

// optimizerSelect preserves device identity even when multiple destinations share a name.
func optimizerSelect(key, title string, opts []segOpt) {
	keys := make([]string, 0, len(opts))
	selected := ""
	disabled := true
	for _, o := range opts {
		keys = append(keys, o.key)
		if o.active {
			selected = o.key
		}
		if !o.disabled {
			disabled = false
		}
	}
	value := ui.NewSignal(selected)
	ui.SelectNamed(value, keys, func(id string) string {
		for _, o := range opts {
			if id == o.key {
				return o.label
			}
		}
		return L.OptEncoderUnavailable()
	}).Key(key).Label(title).Disabled(disabled).Style(s.Width(s.Fill)).OnChange(func() {
		for _, o := range opts {
			if value.Peek() == o.key && !o.disabled {
				o.onClick()
				return
			}
		}
	})
}
