package gui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/fetch"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// reviewPage renders the Review Queue for resolving Fetch conflicts, ambiguous
// codes, and edition mismatches while keeping user-locked fields protected.
func (a *App) reviewPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icInbox).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.ReviewTitle(),
		sub:   L.ReviewSubtitle(),
		badge: func() {
			if len(a.reviewItems) > 0 {
				a.pill(strconv.Itoa(len(a.reviewItems)), p.warn, p.warnBg)
			}
		},
	})

	if len(a.reviewItems) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(28)).Children(func() {
			ui.Text(L.ReviewEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
		})
		return
	}

	var active *storage.ReviewItem
	for i := range a.reviewItems {
		if a.reviewItems[i].ReviewID == a.selectedReview {
			active = &a.reviewItems[i]
			break
		}
	}
	if active == nil {
		active = &a.reviewItems[0]
	}

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(16)).Children(func() {
		// Left queue list.
		ui.ScrollView().Style(s.Width(260), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for i, item := range a.reviewItems {
					id := item.ReviewID
					bg, border := p.subtle, p.border
					if id == active.ReviewID {
						bg, border = p.tint, p.tintBorder
					}
					code := item.WorkCode
					if code == "" {
						code = a.displayTitle(item.WorkTitle)
					}
					ui.ButtonBase().Key("rev-it-"+strconv.Itoa(i)).Label(code).Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
							ui.Text(code).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							ui.Text(item.Summary).Style(s.FontSize(11), s.TextColor(p.muted))
						})
					}).OnClick(a.act(func() { a.selectedReview = id }))
				}
			})
		})

		// Right side-by-side candidate comparison.
		ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
						ui.Text(active.WorkCode+" · "+a.displayTitle(active.WorkTitle)).Style(
							s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text),
						)
						ui.Text(active.Summary).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					rid := active.ReviewID
					ui.Button(L.ReviewDismiss()).Key("rev-dismiss").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
					).OnClick(func() {
						a.async(func() { _ = a.node.DismissReviewItem(a.ctx, rid) })
					})
				})

				for i, cand := range active.Candidates {
					cFields := cand.Fields
					rid := active.ReviewID
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(humanizeToken(cand.Source)).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							a.pill(fmt.Sprintf("%d%%", int(cand.Confidence*100)), p.success, p.successBg)
							ui.Button(L.ReviewApply()).Key("rev-apply-"+strconv.Itoa(i)).Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
							).OnClick(func() {
								a.async(func() { _ = a.node.ResolveReviewItem(a.ctx, rid, cFields, true) })
							})
						})
						for _, field := range []string{"title", "studio", "series", "release_date", "performers", "tags"} {
							if v := strings.TrimSpace(cand.Fields[field]); v != "" {
								fieldLbl := humanizeToken(field)
								switch field {
								case "studio":
									fieldLbl = L.WorkStudio()
								case "series":
									fieldLbl = L.WorkSeries()
								case "release_date":
									fieldLbl = L.WorkReleaseDate()
								case "performers":
									fieldLbl = L.WorkPerformers()
								case "tags":
									fieldLbl = L.WorkTags()
								}
								ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.Text(fieldLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Width(100))
									ui.Text(v).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
								})
							}
						}
					})
				}
			})
		})
	})
}

// organizePage renders the File Organizer matching design/Organize.html with
// path template editor, Dry Run preview, conflict protection, Apply, and Undo.
func (a *App) organizePage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icFolderTree).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.OrganizeTitle(),
		sub:   L.OrganizeSubtitle(),
		actions: func() {
			ui.Button(L.OrganizeRunDryRun()).Key("org-dryrun").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.runOrganizeDryRun() })
			if a.organizePlan != nil && a.organizePlan.ReadyCount > 0 {
				ui.Button(L.OrganizeApplyMoves()).Key("org-apply").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(func() { a.applyOrganizePlan() })
			}
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			if len(a.libraries) > 1 {
				var opts []choiceOpt
				for _, lib := range a.libraries {
					l := lib
					opts = append(opts, choiceOpt{
						key: "orgl-" + string(l.LibraryID), label: l.Name, active: a.selectedOrgLib == l.LibraryID,
						onClick: a.act(func() { a.selectedOrgLib = l.LibraryID; a.organizePlan = nil }),
					})
				}
				a.choiceRow(L.ActionSelectLibrary(), opts)
			}
			// Template card.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(L.OrganizeTemplateLabel()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					a.pill(L.OrganizeNoFilesYet(), p.success, p.successBg)
				})
				ui.TextInput(a.organizeTpl).Key("org-tpl").Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					for i, tok := range []string{"{Year}", "{Studio}", "{Code}", "{Title}", "{Series}", "{Edition}", "{Resolution}", "{Part}"} {
						t := tok
						ui.ButtonBase().Key("org-tok-"+strconv.Itoa(i)).Label(t).Style(
							s.Padding(3, 8), s.Radius(radiusCtl), s.Background(p.tint),
						).Children(func() {
							ui.Text(t).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.accentText))
						}).OnClick(func() {
							a.organizeTpl.Set(a.organizeTpl.Peek() + t)
						})
					}
				})
				ui.Text(L.OrganizeConflictProtected()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			// Dry Run summary & preview list.
			if pl := a.organizePlan; pl != nil {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.statTile(L.OrganizeReadyCount(), strconv.Itoa(pl.ReadyCount), pl.LibraryName)
					a.statTile(L.OrganizeCrossVolCount(), strconv.Itoa(pl.CrossVolCount), "SHA-256")
					a.statTile(L.OrganizeConflictCount(), strconv.Itoa(pl.ConflictCount), L.OrganizeConflictProtected())
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, it := range pl.Items {
						if it.Status == "noop" {
							continue
						}
						bg, border := p.subtle, p.border
						if it.Status == "skipped_conflict" {
							bg, border = p.warnBg, p.warn
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Text(it.Code).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accentText), s.Width(96))
							ui.Text(it.SrcRel+" → "+it.DstRel).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
							if it.Status == "skipped_conflict" {
								a.pill(L.OrganizeConflictCount(), p.warn, p.warnBg)
							}
						})
					}
				})
			}

			// Recent batches with one-click Undo.
			if len(a.organizeBatches) > 0 {
				ui.Text(L.OrganizeRecentBatches()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for i, b := range a.organizeBatches {
						bid := b.BatchID
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(12),
						).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text(fmt.Sprintf("%s · %d moved · %d skipped", b.LibraryName, b.MovedCount, b.ConflictCount)).Style(
									s.FontSize(13), s.FontWeight(600), s.TextColor(p.text),
								)
								ui.Text(b.Template).Style(s.FontSize(11), s.TextColor(p.muted))
							})
							if b.Status == "undone" {
								a.pill(L.OrganizeBatchUndone(), p.muted, p.pane)
							} else {
								ui.Button(L.OrganizeUndoBatch()).Key("org-undo-"+strconv.Itoa(i)).Style(
									s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
								).OnClick(func() {
									a.async(func() { _ = a.node.UndoOrganizeBatch(a.ctx, bid) })
								})
							}
						})
					}
				})
			}
		})
	})
}

func (a *App) runOrganizeDryRun() {
	if a.node == nil || len(a.libraries) == 0 {
		return
	}
	lid := a.selectedOrgLib
	if lid == "" {
		lid = a.libraries[0].LibraryID
	}
	tpl := a.organizeTpl.Peek()
	a.async(func() {
		pl, err := a.node.PlanLibraryOrganize(a.ctx, lid, tpl)
		if err == nil {
			p := pl
			a.later(func() { a.organizePlan = &p })
		}
	})
}

func (a *App) applyOrganizePlan() {
	if a.node == nil || a.organizePlan == nil {
		return
	}
	plan := *a.organizePlan
	a.async(func() {
		_, err := a.node.ApplyLibraryOrganizePlan(a.ctx, plan)
		if err == nil {
			a.later(func() { a.organizePlan = nil })
		}
	})
}

// sourcesPage renders the 8-category Peach-compatible Fetch & Sources matrix
// matching design/Fetch.html.
func (a *App) sourcesPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icGlobe).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.SourcesTitle(),
		sub:   L.SourcesSubtitle(),
		actions: func() {
			ui.Button(L.SourcesFetchMissing()).Key("src-fetch-missing").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
			).OnClick(func() {
				lid := a.selectedFetchLib
				a.async(func() { _, _ = a.node.RunFetchMissing(a.ctx, lid, fetch.ModeFillMissing) })
			})
			ui.Button(L.SourcesFullRefresh()).Key("src-fetch-full").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() {
				lid := a.selectedFetchLib
				a.async(func() { _, _ = a.node.RunFetchMissing(a.ctx, lid, fetch.ModeFullRefresh) })
			})
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
			if len(a.libraries) > 1 {
				opts := []choiceOpt{{key: "srcl-all", label: L.ScopeAll(), active: a.selectedFetchLib == "", onClick: a.act(func() { a.selectedFetchLib = "" })}}
				for _, lib := range a.libraries {
					l := lib
					opts = append(opts, choiceOpt{
						key: "srcl-" + string(l.LibraryID), label: l.Name, active: a.selectedFetchLib == l.LibraryID,
						onClick: a.act(func() { a.selectedFetchLib = l.LibraryID }),
					})
				}
				a.choiceRow(L.ActionSelectLibrary(), opts)
			}
			// Compliance notice matching design/Fetch.html.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(4),
			).Children(func() {
				ui.Text(L.SourcesTermsTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.SourcesTermsBody()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			for i, prov := range a.fetchProviders {
				pr := prov
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(12),
				).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
						ui.Text(pr.Name).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
						ui.Text(pr.SourcesDesc).Style(s.FontSize(11), s.TextColor(p.muted))
					})
					ui.Text(strings.Join(pr.Capabilities, " · ")).Style(s.FontSize(11), s.TextColor(p.muted))

					statusColor, statusBg := p.success, p.successBg
					if pr.HealthStatus == "paused" || pr.HealthStatus == "waiting_auth" || pr.HealthStatus == "rate_limited" || pr.HealthStatus == "unverified" {
						statusColor, statusBg = p.warn, p.warnBg
					} else if pr.HealthStatus == "disabled" {
						statusColor, statusBg = p.muted, p.pane
					}
					a.pill(humanizeToken(pr.HealthStatus), statusColor, statusBg)

					toggleLbl := L.SourcesDisabled()
					btnBg, btnFg := p.pane, p.text
					if pr.Enabled {
						toggleLbl = L.SourcesEnabled()
						btnBg, btnFg = p.tint, p.accentText
					}
					ui.Button(toggleLbl).Key("src-tog-"+strconv.Itoa(i)).Style(
						s.Background(btnBg), s.TextColor(btnFg), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(func() {
						next := !pr.Enabled
						a.async(func() { _ = a.node.UpdateFetchProvider(a.ctx, pr.ProviderID, next, pr.Priority) })
					})
				})
			}
		})
	})
}

// tasksPage renders the Task Center matching design/Tasks.html with status
// filters, redacted logs, and Clear finished.
func (a *App) tasksPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icActivity).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.TasksTitle(),
		sub:   L.TasksSubtitle(),
		actions: func() {
			a.taskFilterPill("tf-all", "", L.TasksFilterAll())
			a.taskFilterPill("tf-run", "running", L.TasksFilterRunning())
			a.taskFilterPill("tf-att", "needs_attention", L.TasksFilterAttention())
			a.taskFilterPill("tf-done", "completed", L.TasksFilterDone())
			ui.Button(L.TasksClearFinished()).Key("tasks-clear").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() {
				a.async(func() { _ = a.node.ClearFinishedTasks(a.ctx) })
			})
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(12)).Children(func() {
			ui.Text(L.TasksRedactedHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			shown := 0
			for i, t := range a.tasks {
				if a.taskFilter != "" && t.Status != a.taskFilter {
					continue
				}
				shown++
				fg, bg := p.success, p.successBg
				statusLbl := humanizeToken(t.Status)
				switch t.Status {
				case "needs_attention":
					fg, bg = p.warn, p.warnBg
					statusLbl = L.TasksFilterAttention()
				case "failed":
					fg, bg = p.danger, p.dangerBg
				case "running":
					fg, bg = p.accentText, p.tint
					statusLbl = L.TasksFilterRunning()
				case "completed":
					statusLbl = L.TasksFilterDone()
				}
				tid := t.TaskID
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCard),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(6),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text(t.Title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						ui.Text(fmt.Sprintf("%d%%", t.ProgressPct)).Style(s.FontSize(12), s.TextColor(p.muted))
						a.pill(statusLbl, fg, bg)
						if t.Status == "running" {
							ui.Button(L.ActionCancel()).Key("task-cancel-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
							})
						}
					})
					if t.Detail != "" {
						ui.Text(t.Detail).Style(s.FontSize(12), s.TextColor(p.muted))
					}
					if t.RedactedLog != "" {
						ui.Text(t.RedactedLog).Style(
							s.FontSize(11), s.TextColor(p.muted),
							s.Padding(8, 10), s.Radius(radiusCtl), s.Background(p.pane),
						)
					}
				})
			}
			if shown == 0 {
				ui.Text(L.TasksEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
			}
		})
	})
}

func (a *App) taskFilterPill(key, filter, label string) {
	p := a.pal()
	bg, fg := p.subtle, p.text
	if a.taskFilter == filter {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(4, 10), s.Radius(999), s.Background(bg), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
	}).OnClick(a.act(func() { a.taskFilter = filter }))
}
