package gui

import (
	"fmt"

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
			).OnClick(func() { a.addDefaultBackupRule() })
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

			// 4 summary tiles.
			verifiedFiles := 0
			for _, r := range a.backupRules {
				verifiedFiles += r.VerifiedFiles
			}
			drillLabel := L.BackupDrillPending()
			drillColor := p.muted
			if a.latestDrill != nil {
				if a.latestDrill.Status == "passed" {
					drillLabel = L.BackupDrillPassed()
					drillColor = p.success
				} else {
					drillLabel = a.latestDrill.Summary
					drillColor = p.danger
				}
			}
			ui.Row().Key("bk-stats").Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				a.backupStatCard("st-idx", L.BackupStatIndex(), fmt.Sprintf("%d", len(a.peerOverview.Paired)), p.accentText)
				a.backupStatCard("st-ud", L.BackupStatUserdata(), fmt.Sprintf("%d", len(a.favorites)), p.success)
				a.backupStatCard("st-cp", L.BackupStatCopies(), fmt.Sprintf("%d", verifiedFiles), p.text)
				a.backupStatCard("st-dr", L.BackupStatDrill(), drillLabel, drillColor)
			})

			// Per-library backup rules.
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
						for _, pr := range a.peerOverview.Paired {
							if pr.NodeID == r.TargetNodeID {
								peerName = pr.DisplayName
								break
							}
						}
						ui.Row().Key("bk-rule-"+r.RuleID).Style(
							s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center),
							s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							ui.Icon(icArchive).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
							ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
								ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Text(libName+" -> "+peerName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
									a.pill(r.Mode, p.accentText, p.tint)
									a.pill(fmt.Sprintf("%d verified", r.VerifiedFiles), p.success, p.successBg)
								})
								if !r.LastRunAt.IsZero() {
									ui.Text("Last run: "+r.LastRunAt.Format("2006-01-02 15:04")).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
								}
							})
							ui.Button(L.BackupRunNow()).Key("bk-run-"+r.RuleID).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
								s.BorderWidth(1), s.BorderColor(p.border),
							).OnClick(func() { a.runBackupRule(r.RuleID) })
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
	ui.Column().Key(key).Style(
		s.Grow(1), s.Padding(12, 14), s.Gap(4),
		s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		ui.Text(value).Style(s.FontSize(18), s.FontWeight(700), s.TextColor(valColor))
	})
}

func (a *App) addDefaultBackupRule() {
	if a.node == nil || len(a.libraries) == 0 || len(a.peerOverview.Paired) == 0 {
		a.backupNotice = L.BackupNoRules()
		a.changed()
		return
	}
	libID := a.libraries[0].LibraryID
	targetID := a.peerOverview.Paired[0].NodeID
	a.async(func() {
		_, err := a.node.UpsertBackupRule(a.ctx, storage.BackupRule{
			LibraryID:    libID,
			TargetNodeID: targetID,
			Mode:         storage.BackupFavorites,
			Enabled:      true,
		})
		a.later(func() {
			if err != nil {
				a.backupNotice = err.Error()
			} else {
				a.backupNotice = L.BackupAddRule()
			}
			a.Refresh()
		})
	})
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
