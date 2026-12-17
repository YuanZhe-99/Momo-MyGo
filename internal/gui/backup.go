package gui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// backupPage renders the selective multi-node backup, restore drill, and user
// data sync view matching design/Backup.html.
func (a *App) backupPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icArchive).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.BackupTitle(),
		sub:   L.BackupSubtitle(),
		actions: func() {
			ui.Button(L.BackupSyncUserdata()).Key("bk-sync-ud").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.runUserdataSync() })
			ui.Button(L.BackupRunDrill()).Key("bk-drill").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.runRestoreDrill() })
			ui.Button(L.BackupAddRule()).Key("bk-add").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
			).OnClick(a.act(func() {
				if !a.backupFormOpen {
					a.bkEditRuleID = ""
					a.bkScheduleHours = 0
					a.bkMirrorDelete = false
				}
				a.backupFormOpen = !a.backupFormOpen
			}))
		},
	})

	ui.ScrollView().Key("backup-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// Banner: Backup is not mirroring.
			ui.Row().Key("bk-banner").Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center),
				s.Radius(radiusCard), s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.accent),
			).Children(func() {
				ui.Icon(icArchive).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(L.BackupBannerTitle()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(L.BackupBannerDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			})

			if a.backupNotice != "" {
				ui.Row().Key("bk-notice").Style(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
				).Children(func() {
					ui.Text(a.backupNotice).Style(s.FontSize(fontSmall), s.TextColor(p.text))
				})
			}

			// 4 summary tiles matching design/Backup.html (including verified bytes and drill recency).
			verifiedFiles := 0
			var verifiedBytes int64
			for _, r := range a.backupRules {
				verifiedFiles += r.VerifiedFiles
				verifiedBytes += r.VerifiedBytes
			}
			drillLabel := L.BackupDrillPending()
			drillColor := p.muted
			if a.latestDrill != nil {
				switch a.latestDrill.Status {
				case "passed":
					drillLabel = L.BackupDrillPassed()
					if !a.latestDrill.CreatedAt.IsZero() {
						drillLabel += " · " + relativeTimeLabel(a.latestDrill.CreatedAt)
					}
					drillColor = p.success
				case "incomplete":
					drillLabel = strings.ReplaceAll(a.latestDrill.Summary, "Snapshot ok=true", "Snapshot verified")
					drillColor = p.warn
				default:
					drillLabel = strings.ReplaceAll(a.latestDrill.Summary, "Snapshot ok=true", "Snapshot verified")
					drillColor = p.danger
				}
			}
			copiesVal := fmt.Sprintf("%d", verifiedFiles)
			if verifiedBytes > 0 {
				copiesVal += " · " + fmtBytes(verifiedBytes)
			}
			ui.Row().Key("bk-stats").Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
				a.backupStatCard("st-idx", L.BackupStatIndex(), fmt.Sprintf("%d", len(a.peerOverview.Paired)), p.accentText)
				a.backupStatCard("st-ud", L.BackupStatUserdata(), fmt.Sprintf("%d", len(a.favorites)), p.success)
				a.backupStatCard("st-cp", L.BackupStatCopies(), copiesVal, p.text)
				a.backupStatCard("st-dr", L.BackupStatDrill(), drillLabel, drillColor)
			})

			// Per-library backup rules.
			if a.backupFormOpen {
				a.backupRuleForm()
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(L.BackupRulesTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Textf("%d", len(a.backupRules)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			if len(a.backupRules) == 0 {
				ui.Column().Key("bk-empty").Style(
					s.Width(s.Fill), s.Padding(20, 16), s.Radius(radiusCard),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
				).Children(func() {
					ui.Text(L.BackupNoRules()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
				})
			} else {
				ui.Column().Key("bk-rules").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, rule := range a.backupRules {
						r := rule
						libName := string(r.LibraryID)
						for _, lib := range a.libraries {
							if lib.LibraryID == r.LibraryID {
								libName = lib.Name
								break
							}
						}
						peerName := string(r.TargetNodeID)
						targetOnline := false
						for _, pr := range a.peerOverview.Paired {
							if pr.NodeID == r.TargetNodeID {
								peerName = pr.DisplayName
								targetOnline = pr.Online
								break
							}
						}
						ui.Row().Key("bk-rule-"+r.RuleID).Style(
							s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center), s.Wrap(true),
							s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							ui.Icon(icArchive).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText), s.NoShrink(true))
							ui.Column().Style(s.Grow(1), s.MinWidth(240), s.Gap(4)).Children(func() {
								ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
									ui.Text(libName+" → "+peerName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
									a.pill(backupModeLabel(r.Mode), p.accentText, p.tint)
									a.pill(L.BackupVerifiedCount(strconv.Itoa(r.VerifiedFiles)), p.success, p.successBg)
									if r.ScheduleHours > 0 {
										a.pill(L.BackupScheduleHours(strconv.Itoa(r.ScheduleHours)), p.muted, p.pane)
									}
									if !targetOnline {
										a.pill(L.BackupTargetOffline(), p.warn, p.warnBg)
									}
								})
								if r.QuotaBytes > 0 {
									pct := float32(r.VerifiedBytes) / float32(r.QuotaBytes)
									if pct > 1 {
										pct = 1
									}
									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										ui.Box().Style(s.Width(140), s.Height(5), s.Radius(3), s.Background(p.border), s.Overflow(s.Clip)).Children(func() {
											ui.Box().Style(s.Width(140*pct), s.Height(5), s.Background(p.accent))
										})
										ui.Text(fmtBytes(r.VerifiedBytes)+" / "+fmtBytes(r.QuotaBytes)).Style(s.FontSize(11), s.TextColor(p.muted))
									})
								}
								if !r.LastRunAt.IsZero() {
									ui.Text(L.BackupLastRun(r.LastRunAt.Format("2006-01-02 15:04"))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
								}
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
								a.privacyToggleBtn("bk-en-"+r.RuleID, r.Enabled, func() {
									next := r
									next.Enabled = !r.Enabled
									a.async(func() { _, _ = a.node.UpsertBackupRule(a.ctx, next) })
								})
								if r.MirrorDelete && targetOnline {
									ui.Button(L.BackupMirrorPreview()).Key("bk-mp-"+r.RuleID).Style(
										s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 9),
										s.BorderWidth(1), s.BorderColor(p.border),
									).OnClick(func() { a.previewMirrorDelete(r.RuleID) })
								}
								ui.Button(L.BackupEditRule()).Key("bk-edit-"+r.RuleID).Style(
									s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 9),
									s.BorderWidth(1), s.BorderColor(p.border),
								).OnClick(a.act(func() { a.editBackupRule(r) }))
								ui.Button(L.BackupDeleteRule()).Key("bk-del-"+r.RuleID).Style(
									s.Background(p.pane), s.TextColor(p.danger), s.Radius(radiusCtl), s.Padding(5, 9),
									s.BorderWidth(1), s.BorderColor(p.border),
								).OnClick(func() { a.deleteBackupRule(r.RuleID) })
								if targetOnline && r.Enabled {
									ui.Button(L.BackupRunNow()).Key("bk-run-"+r.RuleID).Style(
										s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
										s.BorderWidth(1), s.BorderColor(p.border),
									).OnClick(func() { a.runBackupRule(r.RuleID) })
								}
							})
						})
					}
				})
			}

			// Mirror delete preview confirmation panel (never hard-deletes).
			if a.bkMirrorPreviewID != "" {
				rid := a.bkMirrorPreviewID
				ui.Column().Key("bk-mirror-box").Style(
					s.Width(s.Fill), s.Padding(14, 16), s.Gap(8),
					s.Radius(radiusCard), s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warn),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(L.BackupMirrorPreview()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						if len(a.bkMirrorCandidates) > 0 {
							var ids []string
							for _, c := range a.bkMirrorCandidates {
								ids = append(ids, c.CopyID)
							}
							ui.Button(L.BackupMirrorApply(strconv.Itoa(len(ids)))).Key("bk-mirror-apply").Style(
								s.Background(p.danger), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 10),
							).OnClick(func() { a.applyMirrorDelete(rid, ids) })
						}
						ui.Button(L.ActionCancel()).Key("bk-mirror-close").Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
						).OnClick(a.act(func() {
							a.bkMirrorPreviewID = ""
							a.bkMirrorCandidates = nil
						}))
					})
					if len(a.bkMirrorCandidates) == 0 {
						ui.Text(L.BackupMirrorEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					} else {
						for i, c := range a.bkMirrorCandidates {
							ui.Text(a.lookupTitle(c.MediaID)+" · "+fmtBytes(c.SizeBytes)).Key("bk-mc-"+strconv.Itoa(i)).Style(s.FontSize(fontSmall), s.TextColor(p.text))
						}
					}
				})
			}

			// Local library database archive export / import (plain .tar.gz or MOMOENC1 encrypted).
			ui.Column().Key("bk-local-archive").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Gap(10),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Text(L.BackupLocalArchiveTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.BackupLocalArchiveDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				if len(a.libraries) > 1 {
					var libOpts []choiceOpt
					for _, lib := range a.libraries {
						l := lib
						libOpts = append(libOpts, choiceOpt{
							key: "bkal-" + string(l.LibraryID), label: l.Name, active: a.bkLibID == l.LibraryID,
							onClick: a.act(func() { a.bkLibID = l.LibraryID }),
						})
					}
					a.choiceRow(L.BackupSelectLib(), libOpts)
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.privacyToggleBtn("bk-arc-ud", a.bkIncUD, a.act(func() { a.bkIncUD = !a.bkIncUD }))
					ui.Text(L.BackupIncludeUserdata()).Style(s.FontSize(12), s.TextColor(p.muted))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.TextInput(a.bkPassphrase).Placeholder(L.BackupPassphrasePlaceholder()).Password(true).Key("bk-passphrase").Style(s.Grow(1), s.MinWidth(220))
					ui.Button(L.BackupExportDB()).Key("bk-export-db").Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 12),
					).OnClick(func() { a.exportMetadataArchive() })
					ui.Button(L.BackupImportDB()).Key("bk-import-db").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
						s.BorderWidth(1), s.BorderColor(p.border),
					).OnClick(func() { a.importMetadataArchive() })
				})
			})

			// Received metadata_only snapshots with one-click Restore.
			if len(a.metaSnapshots) > 0 {
				ui.Text(L.BackupMetaSnapshotsTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Column().Key("bk-meta-snaps").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for i, sn := range a.metaSnapshots {
						snap := sn
						ui.Row().Key("bk-ms-"+strconv.Itoa(i)).Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Text(snap.CreatedAt.Format("2006-01-02 15:04")+" · "+fmtBytes(snap.SizeBytes)).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
							ui.Button(L.BackupRestoreMetaBundle()).Key("bk-ms-rst-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
								s.BorderWidth(1), s.BorderColor(p.border),
							).OnClick(func() { a.restoreMetadataSnapshot(snap) })
						})
					}
				})
			}

			// Verified backup copies with one-click Restore.
			if len(a.backupCopies) > 0 {
				ui.Text(L.BackupCopiesTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Column().Key("bk-copies").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for i, cp := range a.backupCopies {
						c := cp
						ui.Row().Key(fmt.Sprintf("bk-cp-%d", i)).Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Text(a.lookupTitle(c.MediaID)).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
							ui.Text(fmtBytes(c.SizeBytes)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							ui.Button(L.BackupRestore()).Key(fmt.Sprintf("bk-rst-%d", i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
								s.BorderWidth(1), s.BorderColor(p.border),
							).OnClick(func() { a.restoreBackupCopy(c) })
						})
					}
				})
			}

			// Policy card.
			ui.Column().Key("bk-policy").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Gap(6),
				s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Text(L.BackupPolicyTitle()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.BackupPolicyDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
		})
	})
}

func (a *App) backupStatCard(key, label, value string, valColor s.Color) {
	p := a.pal()
	fs := float32(18)
	if len(value) > 16 {
		fs = fontSmall
	}
	ui.Column().Key(key).Style(
		s.Grow(1), s.MinWidth(0), s.Padding(12, 14), s.Gap(4),
		s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		ui.Text(value).Style(s.FontSize(fs), s.FontWeight(700), s.TextColor(valColor))
	})
}

func (a *App) backupRuleForm() {
	p := a.pal()
	ui.Column().Key("bk-form").Style(
		s.Width(s.Fill), s.Padding(16), s.Gap(10),
		s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.tintBorder),
	).Children(func() {
		formTitle := L.BackupAddRule()
		if a.bkEditRuleID != "" {
			formTitle = L.BackupEditRule()
		}
		ui.Text(formTitle).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))

		// Source library selector.
		var libOpts []choiceOpt
		for _, lib := range a.libraries {
			l := lib
			libOpts = append(libOpts, choiceOpt{
				key: "bkl-" + string(l.LibraryID), label: l.Name, active: a.bkLibID == l.LibraryID,
				onClick: a.act(func() { a.bkLibID = l.LibraryID }),
			})
		}
		a.choiceRow(L.BackupSelectLib(), libOpts)

		// Target PC selector.
		var peerOpts []choiceOpt
		for _, pr := range a.peerOverview.Paired {
			pp := pr
			peerOpts = append(peerOpts, choiceOpt{
				key: "bkp-" + string(pp.NodeID), label: pp.DisplayName, active: a.bkPeerID == pp.NodeID,
				onClick: a.act(func() { a.bkPeerID = pp.NodeID }),
			})
		}
		a.choiceRow(L.BackupSelectPeer(), peerOpts)

		// Backup mode selector (all 5 modes with localized labels).
		var modeOpts []choiceOpt
		for _, m := range []string{storage.BackupIndexOnly, storage.BackupMetadataOnly, storage.BackupFavorites, storage.BackupRuleBased, storage.BackupFull} {
			mm := m
			modeOpts = append(modeOpts, choiceOpt{
				key: "bkm-" + mm, label: backupModeLabel(mm), active: a.bkMode == mm,
				onClick: a.act(func() { a.bkMode = mm }),
			})
		}
		a.choiceRow(L.BackupSelectMode(), modeOpts)

		if a.bkMode == storage.BackupRuleBased {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.TextInput(a.bkStudio).Placeholder(L.BackupFilterStudio()).Key("bk-f-studio").Style(s.Grow(1), s.MinWidth(140))
				ui.TextInput(a.bkTag).Placeholder(L.BackupFilterTag()).Key("bk-f-tag").Style(s.Grow(1), s.MinWidth(140))
				ui.TextInput(a.bkCategory).Placeholder(L.BackupFilterCategory()).Key("bk-f-cat").Style(s.Grow(1), s.MinWidth(140))
				ui.TextInput(a.bkEdition).Placeholder(L.BackupFilterEdition()).Key("bk-f-ed").Style(s.Grow(1), s.MinWidth(140))
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.TextInput(a.bkRateKB).Placeholder(L.BackupRateLimit()).Key("bk-rate").Style(s.Width(200))
			ui.TextInput(a.bkQuotaGB).Placeholder(L.BackupQuotaGB()).Key("bk-quota").Style(s.Width(200))
			a.privacyToggleBtn("bk-inc-ud", a.bkIncUD, a.act(func() { a.bkIncUD = !a.bkIncUD }))
			ui.Text(L.BackupIncludeUserdata()).Style(s.FontSize(12), s.TextColor(p.muted))
		})
		a.choiceRow(L.BackupScheduleLabel(), []choiceOpt{
			{key: "bks-0", label: L.BackupScheduleManual(), active: a.bkScheduleHours == 0, onClick: a.act(func() { a.bkScheduleHours = 0 })},
			{key: "bks-6", label: L.BackupScheduleHours("6"), active: a.bkScheduleHours == 6, onClick: a.act(func() { a.bkScheduleHours = 6 })},
			{key: "bks-12", label: L.BackupScheduleHours("12"), active: a.bkScheduleHours == 12, onClick: a.act(func() { a.bkScheduleHours = 12 })},
			{key: "bks-24", label: L.BackupScheduleHours("24"), active: a.bkScheduleHours == 24, onClick: a.act(func() { a.bkScheduleHours = 24 })},
			{key: "bks-168", label: L.BackupScheduleHours("168"), active: a.bkScheduleHours == 168, onClick: a.act(func() { a.bkScheduleHours = 168 })},
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			a.privacyToggleBtn("bk-mirror-tog", a.bkMirrorDelete, a.act(func() { a.bkMirrorDelete = !a.bkMirrorDelete }))
			ui.Text(L.BackupMirrorDelete()).Style(s.FontSize(12), s.TextColor(p.muted))
		})
		if len(a.bkManualIDs) > 0 {
			a.pill(L.BackupManualCount(strconv.Itoa(len(a.bkManualIDs))), p.accentText, p.tint)
		}

		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(L.BackupSaveRule()).Key("bk-save").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(func() { a.saveBackupRule() })
			ui.Button(L.ActionCancel()).Key("bk-cancel").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(a.act(func() { a.backupFormOpen = false }))
		})
	})
}

func (a *App) saveBackupRule() {
	if a.node == nil || a.bkLibID == "" || a.bkPeerID == "" {
		a.backupNotice = L.BackupNoRules()
		a.changed()
		return
	}
	mode := a.bkMode
	if mode == "" {
		mode = storage.BackupFavorites
	}
	var rateKB int64
	_, _ = fmt.Sscanf(strings.TrimSpace(a.bkRateKB.Peek()), "%d", &rateKB)
	var quotaGB int64
	_, _ = fmt.Sscanf(strings.TrimSpace(a.bkQuotaGB.Peek()), "%d", &quotaGB)
	rule := storage.BackupRule{
		RuleID:          a.bkEditRuleID,
		LibraryID:       a.bkLibID,
		TargetNodeID:    a.bkPeerID,
		Mode:            mode,
		FilterStudio:    strings.TrimSpace(a.bkStudio.Peek()),
		FilterTag:       strings.TrimSpace(a.bkTag.Peek()),
		FilterCategory:  strings.TrimSpace(a.bkCategory.Peek()),
		FilterEdition:   strings.TrimSpace(a.bkEdition.Peek()),
		RateLimitBps:    rateKB * 1024,
		QuotaBytes:      quotaGB * 1024 * 1024 * 1024,
		IncludeUserdata: a.bkIncUD,
		ScheduleHours:   a.bkScheduleHours,
		MirrorDelete:    a.bkMirrorDelete,
		ManualMediaIDs:  append([]identity.MediaID(nil), a.bkManualIDs...),
		Enabled:         true,
	}
	a.async(func() {
		_, err := a.node.UpsertBackupRule(a.ctx, rule)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupSaveRule()
				a.backupFormOpen = false
				a.bkEditRuleID = ""
				a.bkManualIDs = nil
			}
			a.Refresh()
		})
	})
}

func (a *App) editBackupRule(r storage.BackupRule) {
	a.bkEditRuleID = r.RuleID
	a.bkLibID = r.LibraryID
	a.bkPeerID = r.TargetNodeID
	a.bkMode = r.Mode
	a.bkStudio.Set(r.FilterStudio)
	a.bkTag.Set(r.FilterTag)
	a.bkCategory.Set(r.FilterCategory)
	a.bkEdition.Set(r.FilterEdition)
	a.bkRateKB.Set(strconv.FormatInt(r.RateLimitBps/1024, 10))
	a.bkQuotaGB.Set(strconv.FormatInt(r.QuotaBytes/(1024*1024*1024), 10))
	a.bkIncUD = r.IncludeUserdata
	a.bkScheduleHours = r.ScheduleHours
	a.bkMirrorDelete = r.MirrorDelete
	a.bkManualIDs = append([]identity.MediaID(nil), r.ManualMediaIDs...)
	a.backupFormOpen = true
}

func (a *App) deleteBackupRule(ruleID string) {
	if a.node == nil {
		return
	}
	a.async(func() {
		err := a.node.DeleteBackupRule(a.ctx, ruleID)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupRuleDeleted()
			}
			a.Refresh()
		})
	})
}

func (a *App) previewMirrorDelete(ruleID string) {
	if a.node == nil {
		return
	}
	a.async(func() {
		cands, err := a.node.PreviewMirrorDelete(a.ctx, ruleID)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
				return
			}
			a.bkMirrorPreviewID = ruleID
			a.bkMirrorCandidates = cands
		})
	})
}

func (a *App) applyMirrorDelete(ruleID string, copyIDs []string) {
	if a.node == nil {
		return
	}
	a.async(func() {
		cnt, err := a.node.ApplyMirrorDelete(a.ctx, ruleID, copyIDs)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupMirrorTrashed(strconv.Itoa(cnt))
				a.bkMirrorPreviewID = ""
				a.bkMirrorCandidates = nil
			}
			a.Refresh()
		})
	})
}

func (a *App) exportMetadataArchive() {
	if a.node == nil || len(a.libraries) == 0 || a.window == nil {
		return
	}
	libID := a.bkLibID
	if libID == "" {
		libID = a.libraries[0].LibraryID
	}
	pass := strings.TrimSpace(a.bkPassphrase.Peek())
	incUD := a.bkIncUD
	defName := "momo-library-backup.tar.gz"
	if pass != "" {
		defName = "momo-library-backup.momo-enc"
	}
	win := a.window
	a.async(func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       L.BackupExportDB(),
			DefaultPath: defName,
		})
		if err != nil || strings.TrimSpace(dest) == "" {
			return
		}
		rep, err := a.node.ExportMetadataBundle(a.ctx, libID, dest, incUD, pass, false)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupExportedNotice(filepath.Base(rep.Path))
			}
		})
	})
}

func (a *App) importMetadataArchive() {
	if a.node == nil || a.window == nil {
		return
	}
	pass := strings.TrimSpace(a.bkPassphrase.Peek())
	incUD := a.bkIncUD
	win := a.window
	a.async(func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  L.BackupImportDB(),
		})
		if err != nil || len(files) == 0 || strings.TrimSpace(files[0]) == "" {
			return
		}
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.ImportLocalRoot(),
			Directory:         true,
			CreateDirectories: true,
		})
		targetRoot := ""
		if err == nil && len(roots) > 0 {
			targetRoot = roots[0]
		}
		rep, err := a.node.ImportMetadataBundle(a.ctx, files[0], targetRoot, incUD, pass)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupImportedNotice(strconv.Itoa(rep.WorksRestored), strconv.Itoa(rep.AssetsRestored))
			}
			a.Refresh()
		})
	})
}

func (a *App) restoreMetadataSnapshot(snap storage.BackupMetadataSnapshot) {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	incUD := a.bkIncUD
	a.async(func() {
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.ImportLocalRoot(),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(roots) == 0 || strings.TrimSpace(roots[0]) == "" {
			return
		}
		rep, err := a.node.RestoreBackupMetadataSnapshot(a.ctx, snap.SnapshotID, roots[0], incUD)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupImportedNotice(strconv.Itoa(rep.WorksRestored), strconv.Itoa(rep.AssetsRestored))
			}
			a.Refresh()
		})
	})
}

func (a *App) restoreBackupCopy(cp storage.BackupCopy) {
	if a.node == nil {
		return
	}
	var destRoot string
	for _, r := range a.backupRules {
		if r.RuleID == cp.RuleID {
			for _, l := range a.libraries {
				if l.LibraryID == r.LibraryID && len(l.Roots) > 0 {
					destRoot = l.Roots[0]
					break
				}
			}
		}
	}
	if destRoot == "" && len(a.libraries) > 0 && len(a.libraries[0].Roots) > 0 {
		destRoot = a.libraries[0].Roots[0]
	}
	if destRoot == "" {
		return
	}
	baseName := cp.CopyID + ".mkv"
	if mf, err := a.node.Store().GetMediaFile(a.ctx, cp.SrcFileID); err == nil && mf.RelPath != "" {
		baseName = filepath.Base(mf.RelPath)
	}
	destPath := filepath.Join(destRoot, "Restored", baseName)
	win := a.window
	a.async(func() {
		if win != nil {
			if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:            win,
				Title:             L.BackupRestore(),
				DefaultPath:       destRoot,
				Directory:         true,
				CreateDirectories: true,
			}); err == nil && len(paths) > 0 {
				destPath = filepath.Join(paths[0], baseName)
			}
		}
		err := a.node.RestoreBackupCopy(a.ctx, cp.CopyID, destPath)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupRestore() + ": " + filepath.Base(destPath)
			}
			a.Refresh()
		})
	})
}

func backupModeLabel(mode string) string {
	switch mode {
	case storage.BackupIndexOnly:
		return L.BackupModeIndexOnly()
	case storage.BackupMetadataOnly:
		return L.BackupModeMetadataOnly()
	case storage.BackupFavorites:
		return L.BackupModeFavorites()
	case storage.BackupRuleBased:
		return L.BackupModeRule()
	case storage.BackupFull:
		return L.BackupModeFull()
	default:
		return humanizeToken(mode)
	}
}

func (a *App) runBackupRule(ruleID string) {
	if a.node == nil {
		return
	}
	a.async(func() {
		n, err := a.node.RunBackupRule(a.ctx, ruleID)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupRunVerified(strconv.Itoa(n))
			}
			a.Refresh()
		})
	})
}

func (a *App) runRestoreDrill() {
	if a.node == nil {
		return
	}
	a.async(func() {
		rec, err := a.node.RunRestoreDrill(a.ctx)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = rec.Summary
			}
			a.Refresh()
		})
	})
}

func (a *App) runUserdataSync() {
	if a.node == nil {
		return
	}
	a.async(func() {
		n, err := a.node.SyncUserdataAllPeers(a.ctx)
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupUserdataSynced(strconv.Itoa(n))
			}
			a.Refresh()
		})
	})
}
