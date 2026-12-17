package gui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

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
		actions: func() {
			a.segButtons([]choiceOpt{
				{key: "rev-f-all", label: L.ReviewFilterAll(), active: a.reviewFilter == "", onClick: a.act(func() { a.reviewFilter = "" })},
				{key: "rev-f-conf", label: L.ReviewFilterConflict(), active: a.reviewFilter == "conflict", onClick: a.act(func() { a.reviewFilter = "conflict" })},
				{key: "rev-f-ed", label: L.ReviewFilterEdition(), active: a.reviewFilter == "edition", onClick: a.act(func() { a.reviewFilter = "edition" })},
			})
		},
	})

	var filtered []storage.ReviewItem
	for _, it := range a.reviewItems {
		if a.reviewFilter == "conflict" && !strings.Contains(it.Kind, "conflict") {
			continue
		}
		if a.reviewFilter == "edition" && !strings.Contains(it.Kind, "edition") {
			continue
		}
		filtered = append(filtered, it)
	}
	if len(filtered) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(28)).Children(func() {
			ui.Text(L.ReviewEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
		})
		return
	}

	var active *storage.ReviewItem
	for i := range filtered {
		if filtered[i].ReviewID == a.selectedReview {
			active = &filtered[i]
			break
		}
	}
	if active == nil {
		active = &filtered[0]
	}

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(16)).Children(func() {
		// Left queue list.
		ui.ScrollView().Style(s.Width(260), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for i, item := range filtered {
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
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(code).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
								if item.Kind != "" {
									a.pill(humanizeToken(item.Kind), p.warn, p.warnBg)
								}
							})
							ui.Text(item.Summary).Style(s.FontSize(11), s.TextColor(p.muted))
						})
					}).OnClick(a.act(func() {
						a.selectedReview = id
						a.reviewPicks = map[string]string{}
					}))
				}
			})
		})

		// Right side-by-side field cherry-pick comparison matching design/Review.html.
		ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				rid := active.ReviewID
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(8), s.Wrap(true),
				).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
						ui.Text(active.WorkCode+" · "+a.displayTitle(active.WorkTitle)).Style(
							s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text),
						)
						ui.Text(active.Summary).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					if len(a.reviewPicks) > 0 {
						picks := map[string]string{}
						for k, v := range a.reviewPicks {
							picks[k] = v
						}
						ui.Button(L.ReviewApplySelected()).Key("rev-apply-sel").Style(
							s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(func() {
							a.async(func() {
								_ = a.node.ResolveReviewItem(a.ctx, rid, picks, false)
								a.later(func() { a.reviewPicks = map[string]string{} })
							})
						})
						ui.Button(L.ReviewLockAndConfirm()).Key("rev-lock-confirm").Style(
							s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 12),
						).OnClick(func() {
							a.async(func() {
								_ = a.node.ResolveReviewItem(a.ctx, rid, picks, true)
								a.later(func() { a.reviewPicks = map[string]string{} })
							})
						})
					}
					ui.Button(L.ReviewDismiss()).Key("rev-dismiss").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
					).OnClick(func() {
						a.async(func() { _ = a.node.DismissReviewItem(a.ctx, rid) })
					})
				})

				// Current local value summary row.
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Text(L.ReviewCurrent()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Width(130))
					ui.Text(a.displayTitle(active.WorkTitle)).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
				})

				for i, cand := range active.Candidates {
					cFields := cand.Fields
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
								fName, fVal := field, v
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
								picked := a.reviewPicks[fName] == fVal
								rowBg, rowBorder := p.pane, p.border
								if picked {
									rowBg, rowBorder = p.tint, p.tintBorder
								}
								ui.ButtonBase().Key(fmt.Sprintf("rev-pick-%d-%s", i, fName)).Label(fieldLbl+": "+fVal).Style(
									s.Width(s.Fill), s.Padding(6, 10), s.Radius(radiusCtl),
									s.Background(rowBg), s.BorderWidth(1), s.BorderColor(rowBorder),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
										ui.Text(fieldLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Width(100))
										ui.Text(fVal).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
										if picked {
											ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText), s.NoShrink(true))
										}
									})
								}).OnClick(a.act(func() {
									if a.reviewPicks == nil {
										a.reviewPicks = map[string]string{}
									}
									if a.reviewPicks[fName] == fVal {
										delete(a.reviewPicks, fName)
									} else {
										a.reviewPicks[fName] = fVal
									}
								}))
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
			ui.Button(L.OrgExportNFOAll()).Key("org-export-nfos").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.exportAllLibraryNFOs() })
			ui.Button(L.OrganizeRunDryRun()).Key("org-dryrun").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.runOrganizeDryRun() })
			if a.organizePlan != nil && a.organizePlan.ReadyCount > 0 {
				ui.Button(L.OrgApplyCount(strconv.Itoa(a.organizePlan.ReadyCount))).Key("org-apply").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(func() { a.applyOrganizePlan() })
			}
		},
	})

	var curOrgLib *storage.Library
	for i := range a.libraries {
		if a.libraries[i].LibraryID == a.selectedOrgLib {
			curOrgLib = &a.libraries[i]
			break
		}
	}
	if curOrgLib == nil && len(a.libraries) > 0 {
		curOrgLib = &a.libraries[0]
	}

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			if len(a.libraries) > 1 {
				var opts []choiceOpt
				for _, lib := range a.libraries {
					l := lib
					opts = append(opts, choiceOpt{
						key: "orgl-" + string(l.LibraryID), label: l.Name, active: curOrgLib != nil && curOrgLib.LibraryID == l.LibraryID,
						onClick: a.act(func() {
							a.selectedOrgLib = l.LibraryID
							if l.PathTemplate != "" {
								a.organizeTpl.Set(l.PathTemplate)
							}
							a.organizePlan = nil
						}),
					})
				}
				a.choiceRow(L.ActionSelectLibrary(), opts)
			}
			if a.organizeNotice != "" {
				ui.Text(a.organizeNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			}
			// Library mode & template policy card matching design/Organize.html.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Text(L.OrganizeTemplateLabel()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					if curOrgLib != nil {
						l := *curOrgLib
						a.segButtons([]choiceOpt{
							{key: "org-mode-idx", label: L.SetupModeIndex(), active: l.Mode != storage.ModeOrganize, onClick: func() {
								a.updateLibrarySettings(l.LibraryID, storage.ModeIndexOnly, a.organizeTpl.Peek(), l.AutoFetch)
							}},
							{key: "org-mode-org", label: L.NavOrganize(), active: l.Mode == storage.ModeOrganize, onClick: func() {
								a.updateLibrarySettings(l.LibraryID, storage.ModeOrganize, a.organizeTpl.Peek(), l.AutoFetch)
							}},
						})
						ui.Button(L.OrgSavePolicy()).Key("org-save-pol").Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(func() {
							a.updateLibrarySettings(l.LibraryID, l.Mode, a.organizeTpl.Peek(), l.AutoFetch)
						})
					}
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
							s.Align(s.Center), s.Gap(10), s.Wrap(true),
						).Children(func() {
							ui.Text(it.Code).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accentText), s.Width(96))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(it.SrcRel+" → "+it.DstRel).Style(s.FontSize(12), s.TextColor(p.text))
								if it.Reason != "" {
									ui.Text(it.Reason).Style(s.FontSize(11), s.TextColor(p.warn))
								}
							})
							if len(it.Companions) > 0 {
								a.pill(L.OrgCompanionsCount(strconv.Itoa(len(it.Companions))), p.muted, p.pane)
							}
							if it.CrossVolume {
								a.pill(L.OrgCrossVolume(), p.accentText, p.tint)
							}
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
								ui.Text(L.OrgBatchSummary(b.LibraryName, strconv.Itoa(b.MovedCount), strconv.Itoa(b.ConflictCount))).Style(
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

func (a *App) exportAllLibraryNFOs() {
	if a.node == nil || len(a.libraries) == 0 {
		return
	}
	lid := a.selectedOrgLib
	if lid == "" {
		lid = a.libraries[0].LibraryID
	}
	a.async(func() {
		exp, skip, _, err := a.node.ExportLibraryNFOs(a.ctx, lid, false)
		a.later(func() {
			if err != nil {
				a.organizeNotice = err.Error()
			} else {
				a.organizeNotice = L.OrgExportNFONotice(strconv.Itoa(exp), strconv.Itoa(skip))
			}
		})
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
			// Per-library Auto-Fetch toggle matching design/Fetch.html.
			if len(a.libraries) > 0 {
				var targetLib *storage.Library
				for i := range a.libraries {
					if a.selectedFetchLib == "" || a.libraries[i].LibraryID == a.selectedFetchLib {
						targetLib = &a.libraries[i]
						break
					}
				}
				if targetLib != nil {
					tl := *targetLib
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCard),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Text(tl.Name+" · "+L.SettingsLibsAutoFetch()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						a.privacyToggleBtn("src-autofetch-tog", tl.AutoFetch, func() {
							a.updateLibrarySettings(tl.LibraryID, tl.Mode, tl.PathTemplate, !tl.AutoFetch)
						})
					})
				}
			}

			// Compliance notice matching design/Fetch.html.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(4),
			).Children(func() {
				ui.Text(L.SourcesTermsTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.SourcesTermsBody()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			if a.fetchCredNotice != "" {
				ui.Text(a.fetchCredNotice).Style(s.FontSize(fontSmall), s.TextColor(p.success))
			}

			for i, prov := range a.fetchProviders {
				pr := prov
				idx := i
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
								ui.Textf("#%d %s", pr.Priority, pr.Name).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
								if pr.AccessMode != "" {
									a.pill(humanizeToken(pr.AccessMode), p.muted, p.pane)
								}
								if pr.AccessMode != "local" && a.node != nil && a.node.HasFetchCredential(pr.ProviderID) {
									a.pill(L.FetchKeyBadge(), p.success, p.successBg)
								}
								if pr.LastLatencyMs > 0 {
									ui.Textf("%d ms", pr.LastLatencyMs).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted))
								}
							})
							ui.Text(pr.SourcesDesc).Style(s.FontSize(11), s.TextColor(p.muted))
							if pr.EndpointURL != "" {
								ui.Text(pr.EndpointURL).Style(s.FontSize(10.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
							}
							if pr.LastError != "" {
								ui.Text(pr.LastError).Style(s.FontSize(11), s.TextColor(p.warn))
							}
						})
						ui.Text(strings.Join(pr.Capabilities, " · ")).Style(s.FontSize(11), s.TextColor(p.muted))

						statusColor, statusBg := p.success, p.successBg
						if pr.HealthStatus == "paused" || pr.HealthStatus == "waiting_auth" || pr.HealthStatus == "rate_limited" || pr.HealthStatus == "unverified" {
							statusColor, statusBg = p.warn, p.warnBg
						} else if pr.HealthStatus == "disabled" {
							statusColor, statusBg = p.muted, p.pane
						}
						a.pill(humanizeToken(pr.HealthStatus), statusColor, statusBg)

						// Priority reorder controls (Up / Down) matching design/Fetch.html.
						if idx > 0 {
							prev := a.fetchProviders[idx-1]
							ui.Button(L.FetchMoveUp()).Key("src-up-"+strconv.Itoa(idx)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() {
									_ = a.node.UpdateFetchProvider(a.ctx, pr.ProviderID, pr.Enabled, prev.Priority)
									_ = a.node.UpdateFetchProvider(a.ctx, prev.ProviderID, prev.Enabled, pr.Priority)
								})
							})
						}
						if idx+1 < len(a.fetchProviders) {
							nextP := a.fetchProviders[idx+1]
							ui.Button(L.FetchMoveDown()).Key("src-dn-"+strconv.Itoa(idx)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() {
									_ = a.node.UpdateFetchProvider(a.ctx, pr.ProviderID, pr.Enabled, nextP.Priority)
									_ = a.node.UpdateFetchProvider(a.ctx, nextP.ProviderID, nextP.Enabled, pr.Priority)
								})
							})
						}

						if pr.AccessMode != "local" {
							ui.Button(L.FetchSaveKey()).Key("src-key-"+strconv.Itoa(idx)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 9),
							).OnClick(a.act(func() {
								if a.fetchCredProv == pr.ProviderID {
									a.fetchCredProv = ""
								} else {
									a.fetchCredProv = pr.ProviderID
									a.fetchEndpointPrv = ""
									a.fetchCredKey.Set("")
								}
							}))
						}
						if pr.Category == "custom" || pr.ProviderID == "custom" {
							ui.Button(L.FetchCustomEndpoint()).Key("src-ep-"+strconv.Itoa(idx)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 9),
							).OnClick(a.act(func() {
								if a.fetchEndpointPrv == pr.ProviderID {
									a.fetchEndpointPrv = ""
								} else {
									a.fetchEndpointPrv = pr.ProviderID
									a.fetchCredProv = ""
									a.fetchEndpointIn.Set(pr.EndpointURL)
								}
							}))
							if pr.ProviderID != "custom" {
								ui.Button(L.BackupDeleteRule()).Key("src-del-"+strconv.Itoa(idx)).Style(
									s.Background(p.pane), s.TextColor(p.danger), s.Radius(radiusCtl), s.Padding(4, 9),
								).OnClick(func() {
									pid := pr.ProviderID
									a.async(func() {
										if err := a.node.DeleteCustomFetchProvider(a.ctx, pid); err != nil {
											a.later(func() { a.fetchCredNotice = err.Error() })
										}
									})
								})
							}
						}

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

					if a.fetchCredProv == pr.ProviderID {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.fetchCredKey).Placeholder(L.FetchCredPlaceholder()).Password(true).Key("src-cred-in").Style(s.Grow(1))
							ui.Button(L.ActionSave()).Key("src-cred-save").Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
							).OnClick(func() {
								secret := strings.TrimSpace(a.fetchCredKey.Peek())
								pid := pr.ProviderID
								pname := pr.Name
								a.fetchCredKey.Set("")
								a.fetchCredProv = ""
								a.async(func() {
									if err := a.node.SetFetchCredential(a.ctx, pid, secret); err != nil {
										a.later(func() { a.fetchCredNotice = err.Error() })
										return
									}
									msg := L.FetchKeySaved()
									if a.node.SecretsBackedByOS() {
										msg = L.FetchKeySavedOS()
									}
									a.later(func() { a.fetchCredNotice = pname + ": " + msg })
								})
							})
							ui.Button(L.FetchClearKey()).Key("src-cred-clear").Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
							).OnClick(func() {
								pid := pr.ProviderID
								a.fetchCredKey.Set("")
								a.fetchCredProv = ""
								a.async(func() { _ = a.node.DeleteFetchCredential(a.ctx, pid) })
							})
						})
					}
					if a.fetchEndpointPrv == pr.ProviderID {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.fetchEndpointIn).Placeholder(L.FetchCustomEndpointPlaceholder()).Key("src-ep-in").Style(s.Grow(1))
							ui.Button(L.ActionSave()).Key("src-ep-save").Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
							).OnClick(func() {
								ep := strings.TrimSpace(a.fetchEndpointIn.Peek())
								pid := pr.ProviderID
								a.fetchEndpointPrv = ""
								a.async(func() {
									if err := a.node.SetFetchProviderEndpoint(a.ctx, pid, ep); err != nil {
										a.later(func() { a.fetchCredNotice = err.Error() })
									}
								})
							})
						})
					}
				})
			}

			// Add custom JSON catalog API card.
			ui.Column().Key("src-custom-add").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
			).Children(func() {
				ui.Text(L.FetchCustomAddTitle()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.TextInput(a.fetchCustomName).Placeholder(L.FetchCustomNamePlaceholder()).Key("src-cn").Style(s.Width(180))
					ui.TextInput(a.fetchCustomURL).Placeholder(L.FetchCustomEndpointPlaceholder()).Key("src-cu").Style(s.Grow(1), s.MinWidth(220))
					ui.Button(L.FetchCustomAdd()).Key("src-ca").Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
					).OnClick(func() {
						name := strings.TrimSpace(a.fetchCustomName.Peek())
						ep := strings.TrimSpace(a.fetchCustomURL.Peek())
						a.async(func() {
							if _, err := a.node.UpsertCustomFetchProvider(a.ctx, "", name, ep, ""); err != nil {
								a.later(func() { a.fetchCredNotice = err.Error() })
								return
							}
							a.later(func() {
								a.fetchCustomName.Set("")
								a.fetchCustomURL.Set("")
							})
						})
					})
				})
			})

			// Per-field provider priority overrides.
			ui.Column().Key("src-field-prios").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
			).Children(func() {
				ui.Text(L.FetchFieldPriority()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.FetchFieldPriorityHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				for _, field := range []string{"title", "cover", "performers", "tags", "synopsis"} {
					f := field
					if a.fetchPrioInputs == nil {
						a.fetchPrioInputs = map[string]*ui.Signal[string]{}
					}
					sig, ok := a.fetchPrioInputs[f]
					if !ok {
						sig = ui.NewSignal(strings.Join(a.fetchFieldPrios[f], ", "))
						a.fetchPrioInputs[f] = sig
					}
					fLbl := workFieldLabel(f)
					ui.Row().Key("src-fp-"+f).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(fLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.Width(100))
						ui.TextInput(sig).Key("src-fpi-" + f).Style(s.Grow(1))
						ui.Button(L.ActionSave()).Key("src-fps-"+f).Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(func() {
							raw := strings.TrimSpace(sig.Peek())
							var list []string
							if raw != "" {
								for _, part := range strings.Split(raw, ",") {
									if item := strings.TrimSpace(part); item != "" {
										list = append(list, item)
									}
								}
							}
							a.async(func() {
								if err := a.node.SetFetchFieldPriority(a.ctx, f, list); err != nil {
									a.later(func() { a.fetchCredNotice = err.Error() })
									return
								}
								a.later(func() { a.fetchCredNotice = L.FetchFieldPrioritySaved(fLbl) })
							})
						})
					})
				}
			})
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
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(t.Title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						if !t.CreatedAt.IsZero() && !t.UpdatedAt.IsZero() && t.UpdatedAt.After(t.CreatedAt) {
							ui.Text(t.UpdatedAt.Sub(t.CreatedAt).Truncate(100*time.Millisecond).String()).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted))
						}
						ui.Textf("%d%%", t.ProgressPct).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted))
						a.pill(statusLbl, fg, bg)
						if t.Status == "running" {
							ui.Button(L.TaskPause()).Key("task-pause-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() { _ = a.node.PauseTask(a.ctx, tid) })
							})
							ui.Button(L.ActionCancel()).Key("task-cancel-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
							})
						} else if t.Status == "paused" {
							ui.Button(L.TaskResume()).Key("task-resume-"+strconv.Itoa(i)).Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() { _ = a.node.ResumeTask(a.ctx, tid) })
							})
							ui.Button(L.ActionCancel()).Key("task-cancel-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
							).OnClick(func() {
								a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
							})
						}
					})
					// Visual progress bar matching design/Tasks.html.
					if t.Status == "running" || t.Status == "paused" || t.ProgressPct > 0 {
						pct := float32(t.ProgressPct) / 100.0
						if pct < 0 {
							pct = 0
						}
						if pct > 1 {
							pct = 1
						}
						barCol := p.accent
						if t.Status == "completed" {
							barCol = p.success
						} else if t.Status == "failed" {
							barCol = p.danger
						}
						ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(3), s.Background(p.border), s.Overflow(s.Clip)).Children(func() {
							ui.Box().Style(s.Width(s.Percent(pct*100)), s.Height(5), s.Background(barCol))
						})
					}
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
