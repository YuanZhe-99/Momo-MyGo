package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
			).OnClick(a.act(func() { a.backupFormOpen = !a.backupFormOpen }))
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
				ui.Text(fmt.Sprintf("%d", len(a.backupRules))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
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
							s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center),
							s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							ui.Icon(icArchive).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
									ui.Text(libName+" → "+peerName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
									a.pill(backupModeLabel(r.Mode), p.accentText, p.tint)
									a.pill(fmt.Sprintf("%d verified", r.VerifiedFiles), p.success, p.successBg)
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
									ui.Text("Last run: "+r.LastRunAt.Format("2006-01-02 15:04")).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
								}
							})
							a.privacyToggleBtn("bk-en-"+r.RuleID, r.Enabled, func() {
								next := r
								next.Enabled = !r.Enabled
								a.async(func() { _, _ = a.node.UpsertBackupRule(a.ctx, next) })
							})
							if targetOnline && r.Enabled {
								ui.Button(L.BackupRunNow()).Key("bk-run-"+r.RuleID).Style(
									s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
									s.BorderWidth(1), s.BorderColor(p.border),
								).OnClick(func() { a.runBackupRule(r.RuleID) })
							}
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
		ui.Text(L.BackupAddRule()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))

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
				a.backupNotice = fmt.Sprintf("Verified %d backup copies", n)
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
				a.backupNotice = fmt.Sprintf("Applied %d synced user-data operations", n)
			}
			a.Refresh()
		})
	})
}
