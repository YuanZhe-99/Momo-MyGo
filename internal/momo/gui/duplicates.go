package gui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func (a *App) scanDuplicates() {
	a.scanDuplicatesWithOpts(true)
}

func (a *App) scanDuplicatesWithOpts(clearNotice bool) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.dupScanSeq++
	seq := st.dupScanSeq
	libID := st.dupLibID
	pref := core.NormalizeDuplicatePreference(st.dupPref)
	st.dupScanning = true
	st.dupConfirmTarget = ""
	st.dupPartEditGroup = ""
	st.dupPartOrder = nil
	if clearNotice {
		st.dupNotice = ""
	}
	a.changed()
	a.async(func() {
		rep, err := a.node.ScanDuplicatesWithPreference(a.ctx, libID, pref)
		a.later(func() {
			cur := a.getManageState()
			if cur.dupScanSeq != seq {
				return
			}
			cur.dupScanning = false
			cur.dupLoaded = true
			if err != nil {
				cur.dupNotice = uiErr(err)
				cur.dupNoticeTone = "danger"
				return
			}
			cur.dupReport = rep
			cur.dupPref = rep.Preference
			cur.dupRemove = defaultDuplicateRemoveMap(rep)
			if !hasDuplicateGroup(rep.Groups, cur.dupSelectedGroup) {
				cur.dupSelectedGroup = ""
			}
		})
	})
}

func defaultDuplicateRemoveMap(rep core.DuplicateScanReport) map[identity.FileID]bool {
	out := map[identity.FileID]bool{}
	for _, g := range rep.Groups {
		if g.Kind == core.DupKindDifferentCuts || g.Kind == core.DupKindSuspectedParts {
			continue
		}
		for _, f := range g.Files {
			if !f.RecommendedKeep && f.File.FileID != "" {
				out[f.File.FileID] = true
			}
		}
	}
	return out
}

func hasDuplicateGroup(groups []core.DuplicateGroup, id string) bool {
	if id == "" {
		return false
	}
	for _, g := range groups {
		if g.GroupID == id {
			return true
		}
	}
	return false
}

func (a *App) applyDuplicatePrefChoice(pref string) {
	st := a.getManageState()
	norm := core.NormalizeDuplicatePreference(pref)
	st.dupPref = norm
	st.dupConfirmTarget = ""
	st.dupPartEditGroup = ""
	st.dupPartOrder = nil
	st.dupNotice = ""
	core.ApplyDuplicatePreference(&st.dupReport, norm)
	st.dupRemove = defaultDuplicateRemoveMap(st.dupReport)
	a.changed()
}

func (a *App) duplicateRecoveryItems(libID identity.LibraryID) ([]storage.SyncRecoveryRecord, int) {
	sst := a.getSyncState()
	sst.mu.Lock()
	recs := append([]storage.SyncRecoveryRecord(nil), sst.recoveries...)
	sst.mu.Unlock()
	var out []storage.SyncRecoveryRecord
	active := 0
	for _, r := range recs {
		if r.Reason != peersync.RecoveryReasonDuplicateCleanup {
			continue
		}
		if r.State != "committed" && r.State != "needs_attention" {
			continue
		}
		if libID != "" && r.LibraryID != libID {
			continue
		}
		out = append(out, r)
		if r.State == "committed" || r.State == "needs_attention" {
			active++
		}
	}
	return out, active
}

func (a *App) countDuplicateExtra() int {
	st := a.getManageState()
	if !st.dupLoaded {
		return 0
	}
	return st.dupReport.ExtraFiles
}

func (a *App) runDuplicateCleanup(fileIDs []identity.FileID, nextGroupID string) {
	if a.node == nil || len(fileIDs) == 0 {
		return
	}
	st := a.getManageState()
	if st.dupCleaning {
		return
	}
	ids := append([]identity.FileID(nil), fileIDs...)
	st.dupCleaning = true
	st.dupConfirmTarget = ""
	st.dupPartEditGroup = ""
	st.dupPartOrder = nil
	st.dupNotice = ""
	a.changed()
	a.async(func() {
		res, err := a.node.CleanDuplicates(a.ctx, core.DuplicateCleanupRequest{RemoveFileIDs: ids})
		a.later(func() {
			cur := a.getManageState()
			cur.dupCleaning = false
			if err != nil {
				cur.dupNotice = uiErr(err)
				cur.dupNoticeTone = "danger"
				return
			}
			if res.RemovedCount > 0 {
				a.organizePlan = nil
				if cur.dupReport.RecoveryDays > 0 {
					cur.dupNotice = L.DupCleanedMoved(strconv.Itoa(res.RemovedCount), fmtBytes(res.FreedBytes))
				} else {
					cur.dupNotice = L.DupCleanedDeleted(strconv.Itoa(res.RemovedCount), fmtBytes(res.FreedBytes))
				}
				cur.dupNoticeTone = "ok"
				if res.SkippedCount > 0 {
					cur.dupNotice += " · " + L.DupCleanSkipped(strconv.Itoa(res.SkippedCount))
					cur.dupNoticeTone = "warn"
				}
				if nextGroupID != "" {
					cur.dupSelectedGroup = nextGroupID
				}
			} else if len(res.Errors) > 0 {
				cur.dupNotice = L.DupCleanSkipped(strconv.Itoa(res.SkippedCount))
				cur.dupNoticeTone = "warn"
			}
			a.Refresh()
			a.scanDuplicatesWithOpts(false)
		})
	})
}

// runSetDuplicateParts persists 1-based multi-part indices in order for mediaID,
// consolidating split editions into a single segmented edition and rescanning.
func (a *App) runSetDuplicateParts(mediaID identity.MediaID, order []identity.FileID, nextGroupID string) {
	if a.node == nil || mediaID == "" || len(order) < 2 {
		return
	}
	st := a.getManageState()
	if st.dupPartSaving || st.dupCleaning {
		return
	}
	assign := make(map[identity.FileID]int, len(order))
	for i, fid := range order {
		if fid != "" {
			assign[fid] = i + 1
		}
	}
	if len(assign) < 2 {
		return
	}
	count := len(assign)
	st.dupPartSaving = true
	st.dupConfirmTarget = ""
	st.dupNotice = ""
	a.changed()
	a.async(func() {
		err := a.node.SetFilePartNumbers(a.ctx, mediaID, assign)
		a.later(func() {
			cur := a.getManageState()
			cur.dupPartSaving = false
			if err != nil {
				cur.dupNotice = uiErr(err)
				cur.dupNoticeTone = "danger"
				return
			}
			cur.dupPartEditGroup = ""
			cur.dupPartOrder = nil
			a.organizePlan = nil
			cur.dupNotice = L.DupMarkedAsParts(strconv.Itoa(count))
			cur.dupNoticeTone = "ok"
			if nextGroupID != "" {
				cur.dupSelectedGroup = nextGroupID
			}
			a.Refresh()
			a.scanDuplicatesWithOpts(false)
		})
	})
}

// duplicatesPage renders the Peach-inspired duplicate video cleanup view:
// a top summary strip with category KPI cards, per-library scoping, filter and
// recommendation-strategy controls, a master-detail per-code comparison screen
// (exact copies, quality/subtitle variants, and different cuts kept by default),
// and a Recovery tab to restore relocated copies.
func (a *App) duplicatesPage() {
	p := a.pal()
	st := a.getManageState()
	if st.dupRemove == nil {
		st.dupRemove = map[identity.FileID]bool{}
	}
	if st.dupLibID != "" && a.findLibrary(st.dupLibID) == nil {
		st.dupLibID = ""
		st.dupLoaded = false
		st.dupReport = core.DuplicateScanReport{}
		st.dupRemove = map[identity.FileID]bool{}
	}

	rep := st.dupReport
	pref := core.NormalizeDuplicatePreference(st.dupPref)
	recItems, recActiveCount := a.duplicateRecoveryItems(st.dupLibID)

	// Compute live summary of currently marked-for-removal files (deduplicated by FileID).
	markedIDs := make([]identity.FileID, 0, len(st.dupRemove))
	markedSeen := map[identity.FileID]bool{}
	var markedBytes int64
	var exactBytes, qualityBytes int64
	for _, g := range rep.Groups {
		if g.Kind == core.DupKindExact {
			exactBytes += g.ReclaimableBytes
		} else if g.Kind == core.DupKindQuality {
			qualityBytes += g.ReclaimableBytes
		}
		for _, f := range g.Files {
			if st.dupRemove[f.File.FileID] && !markedSeen[f.File.FileID] {
				markedSeen[f.File.FileID] = true
				markedIDs = append(markedIDs, f.File.FileID)
				markedBytes += f.File.SizeBytes
			}
		}
	}
	sort.Slice(markedIDs, func(i, j int) bool { return markedIDs[i] < markedIDs[j] })

	cleanAllLabel := L.DupCleanSelected(strconv.Itoa(len(markedIDs)), fmtBytes(markedBytes))
	cleanAllVar := btnDefault
	if len(markedIDs) > 0 {
		cleanAllVar = btnDanger
	}
	if st.dupConfirmTarget == "all" {
		if rep.RecoveryDays > 0 {
			cleanAllLabel = L.DupConfirmMove(strconv.Itoa(len(markedIDs)))
		} else {
			cleanAllLabel = L.DupConfirmDelete(strconv.Itoa(len(markedIDs)))
		}
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icCopy).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.DupTitle(),
		sub:   L.DupSubtitle(),
		badge: func() {
			if rep.TotalGroups > 0 {
				lbl := L.DupGroupsCount(rep.TotalGroups)
				if rep.ReclaimableBytes > 0 {
					lbl += " · " + fmtBytes(rep.ReclaimableBytes)
				}
				statusPill(p, "warn", lbl)
			}
		},
		actions: func() {
			scanLbl := L.DupRescan()
			if !st.dupLoaded {
				scanLbl = L.ActionScanNow()
			}
			if st.dupScanning {
				scanLbl = L.ActionScanning()
			}
			btn(p, btnOpts{
				key:      "dup-scan",
				icon:     icRefresh,
				label:    scanLbl,
				variant:  btnDefault,
				small:    true,
				disabled: st.dupScanning || st.dupCleaning || a.node == nil,
				onClick:  func() { a.scanDuplicates() },
			})
			if st.dupFilter != "recovery" && len(markedIDs) > 0 {
				btn(p, btnOpts{
					key:      "dup-clean-all",
					icon:     icTrash,
					label:    cleanAllLabel,
					variant:  cleanAllVar,
					small:    true,
					disabled: len(markedIDs) == 0 || st.dupScanning || st.dupCleaning || a.node == nil,
					onClick: func() {
						if st.dupConfirmTarget != "all" {
							st.dupConfirmTarget = "all"
							a.changed()
							return
						}
						a.runDuplicateCleanup(markedIDs, "")
					},
				})
			}
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(16, 20), s.Gap(12)).Children(func() {
		// Summary KPI strip.
		if len(rep.Groups) > 0 && st.dupFilter != "recovery" {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
				a.dupSummaryCard(p, "dup-kpi-exact", L.DupKindExact(), strconv.Itoa(rep.ExactGroups),
					fmtBytes(exactBytes), st.dupFilter == core.DupKindExact, func() {
						st.dupFilter = core.DupKindExact
						st.dupConfirmTarget = ""
						st.dupPartEditGroup = ""
						st.dupPartOrder = nil
						a.changed()
					})
				a.dupSummaryCard(p, "dup-kpi-quality", L.DupKindQuality(), strconv.Itoa(rep.QualityGroups),
					fmtBytes(qualityBytes), st.dupFilter == core.DupKindQuality, func() {
						st.dupFilter = core.DupKindQuality
						st.dupConfirmTarget = ""
						st.dupPartEditGroup = ""
						st.dupPartOrder = nil
						a.changed()
					})
				a.dupSummaryCard(p, "dup-kpi-parts", L.DupKindSuspectedParts(), strconv.Itoa(rep.SuspectedPartGroups),
					L.DupKeptByDefault(), st.dupFilter == core.DupKindSuspectedParts, func() {
						st.dupFilter = core.DupKindSuspectedParts
						st.dupConfirmTarget = ""
						st.dupPartEditGroup = ""
						st.dupPartOrder = nil
						a.changed()
					})
				a.dupSummaryCard(p, "dup-kpi-cuts", L.DupKindDifferentCuts(), strconv.Itoa(rep.DifferentCutGroups),
					L.DupKeptByDefault(), st.dupFilter == core.DupKindDifferentCuts, func() {
						st.dupFilter = core.DupKindDifferentCuts
						st.dupConfirmTarget = ""
						st.dupPartEditGroup = ""
						st.dupPartOrder = nil
						a.changed()
					})
				a.dupSummaryCard(p, "dup-kpi-reclaim", L.DupSelectedToClean(), fmtBytes(markedBytes),
					L.DupFilesCount(len(markedIDs)), false, nil)
			})
		}
		// Scope bar: library picker, category filter, recommendation preset.
		scopeBar(p, L.ScopeLibrary(), func() {
			a.libraryScopePicker(p, "dup-lib-sel", true, st.dupLibID, func() identity.LibraryID {
				return st.dupLibID
			}, func(lid identity.LibraryID) {
				st.dupLibID = lid
				st.dupSelectedGroup = ""
				st.dupConfirmTarget = ""
				a.scanDuplicates()
			})
			if len(rep.Groups) == 0 && st.dupFilter != "recovery" {
				ui.Button(L.DupRecoveryTab()).OnClick(a.act(func() { st.dupFilter = "recovery" }))
				return
			}
			segControl(p, "dup-filter", []segOpt{
				{key: "dup-f-all", label: L.ReviewFilterAll(), count: strconv.Itoa(rep.TotalGroups), active: st.dupFilter == "", onClick: a.act(func() { st.dupFilter = ""; st.dupConfirmTarget = ""; st.dupPartEditGroup = ""; st.dupPartOrder = nil })},
				{key: "dup-f-exact", label: L.DupKindExactShort(), count: strconv.Itoa(rep.ExactGroups), active: st.dupFilter == core.DupKindExact, onClick: a.act(func() {
					st.dupFilter = core.DupKindExact
					st.dupConfirmTarget = ""
					st.dupPartEditGroup = ""
					st.dupPartOrder = nil
				})},
				{key: "dup-f-qual", label: L.DupKindQualityShort(), count: strconv.Itoa(rep.QualityGroups), active: st.dupFilter == core.DupKindQuality, onClick: a.act(func() {
					st.dupFilter = core.DupKindQuality
					st.dupConfirmTarget = ""
					st.dupPartEditGroup = ""
					st.dupPartOrder = nil
				})},
				{key: "dup-f-parts", label: L.DupKindPartsShort(), count: strconv.Itoa(rep.SuspectedPartGroups), active: st.dupFilter == core.DupKindSuspectedParts, onClick: a.act(func() {
					st.dupFilter = core.DupKindSuspectedParts
					st.dupConfirmTarget = ""
					st.dupPartEditGroup = ""
					st.dupPartOrder = nil
				})},
				{key: "dup-f-cuts", label: L.DupKindCutsShort(), count: strconv.Itoa(rep.DifferentCutGroups), active: st.dupFilter == core.DupKindDifferentCuts, onClick: a.act(func() {
					st.dupFilter = core.DupKindDifferentCuts
					st.dupConfirmTarget = ""
					st.dupPartEditGroup = ""
					st.dupPartOrder = nil
				})},
				{key: "dup-f-rec", label: L.DupRecoveryTab(), count: strconv.Itoa(recActiveCount), active: st.dupFilter == "recovery", onClick: a.act(func() {
					st.dupFilter = "recovery"
					st.dupConfirmTarget = ""
					st.dupPartEditGroup = ""
					st.dupPartOrder = nil
				})},
			})
			ui.Box().Style(s.Grow(1))
			if st.dupFilter != "recovery" {
				segControl(p, "dup-pref", []segOpt{
					{key: "dup-p-sub", label: L.DupPrefSubtitle(), active: pref == core.DupPrefSubtitle, onClick: func() { a.applyDuplicatePrefChoice(core.DupPrefSubtitle) }},
					{key: "dup-p-qual", label: L.DupPrefQuality(), active: pref == core.DupPrefQuality, onClick: func() { a.applyDuplicatePrefChoice(core.DupPrefQuality) }},
					{key: "dup-p-size", label: L.DupPrefSize(), active: pref == core.DupPrefSize, onClick: func() { a.applyDuplicatePrefChoice(core.DupPrefSize) }},
					{key: "dup-p-keep", label: L.DupKeepAll(), active: pref == core.DupPrefKeepAll, onClick: func() { a.applyDuplicatePrefChoice(core.DupPrefKeepAll) }},
				})
			}
		})

		// Recovery retention safety banner.
		if st.dupFilter != "recovery" && st.dupLoaded && len(rep.Groups) > 0 {
			bg, brd, fg := p.surface, p.border, p.muted
			msg := L.DupSafetyRecovery(strconv.Itoa(rep.RecoveryDays))
			if rep.RecoveryDays == 0 {
				bg, brd, fg = p.dangerBg, p.dangerBorder, p.danger
				msg = L.DupSafetyPermanent()
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Icon(icShieldCheck).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
				ui.Text(msg).Style(s.FontSize(fontSmall), s.TextColor(fg), s.Grow(1))
			})
		}

		if st.dupNotice != "" {
			bg, brd, fg := p.tint, p.tintBorder, p.accentText
			switch st.dupNoticeTone {
			case "warn":
				bg, brd, fg = p.warnBg, p.warnBorder, p.warn
			case "danger":
				bg, brd, fg = p.dangerBg, p.dangerBorder, p.danger
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Text(st.dupNotice).Style(s.FontSize(fontSmall), s.TextColor(fg), s.Grow(1))
			})
		}

		if st.dupFilter == "recovery" {
			a.scrollView("dup-rec-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				a.renderSyncRecoverySectionWithReason(p, st.dupLibID, peersync.RecoveryReasonDuplicateCleanup, recItems)
			})
			return
		}

		if st.dupScanning && !st.dupLoaded {
			ui.Column().Style(
				s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10),
			).Children(func() {
				ui.Spinner().Style(s.Width(22), s.Height(22), s.TextColor(p.accent))
				ui.Text(L.ActionScanning()).Style(s.FontSize(13), s.TextColor(p.muted))
			})
			return
		}

		if !st.dupLoaded {
			emptyBox(p, icSearch, L.ScanDuplicatesHint(), "", nil)
			return
		}
		var filtered []core.DuplicateGroup
		for _, g := range rep.Groups {
			if st.dupFilter != "" && g.Kind != st.dupFilter {
				continue
			}
			filtered = append(filtered, g)
		}

		if len(filtered) == 0 {
			if len(rep.Groups) > 0 {
				emptyBox(p, icSearch, L.NoSearchResults(), "", func() { ui.Button(L.ActionClearFilter()).OnClick(a.act(func() { st.dupFilter = "" })) })
			} else {
				emptyBox(p, icCircleCheck, L.DupEmptyTitle(), L.DupEmptyBody(), nil)
			}
			return
		}

		activeIdx := -1
		for i := range filtered {
			if filtered[i].GroupID == st.dupSelectedGroup {
				activeIdx = i
				break
			}
		}
		if activeIdx < 0 {
			activeIdx = 0
		}
		active := filtered[activeIdx]
		nextGroupID := ""
		if activeIdx+1 < len(filtered) {
			nextGroupID = filtered[activeIdx+1].GroupID
		} else if activeIdx > 0 {
			nextGroupID = filtered[activeIdx-1].GroupID
		}

		// Master-detail split view: group summary list on left, per-code comparison on right.
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Width(312), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
				a.scrollViewScoped("dup-list-scroll", st.dupFilter+":"+string(st.dupLibID)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for _, grp := range filtered {
							g := grp
							isSel := g.GroupID == active.GroupID
							rmCount := 0
							var rmBytes int64
							for _, f := range g.Files {
								if st.dupRemove[f.File.FileID] {
									rmCount++
									rmBytes += f.File.SizeBytes
								}
							}
							primary := strings.TrimSpace(g.Code)
							if primary == "" {
								primary = a.displayTitle(displayTitle(g.Title, "", L.WorkTitle()))
							}
							bg, brd := p.surface, p.border
							if isSel {
								bg, brd = p.tint, p.tintBorder
							}
							ui.ButtonBase().Key("dup-grp-"+g.GroupID).Label(primary).Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCard),
								s.Background(bg), s.BorderWidth(1), s.BorderColor(brd),
								s.Hover(s.BorderColor(p.borderStrong)),
							).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
									a.deskMiniThumbWithTitle(g.MediaID, g.Code, g.Title, g.CoverAsset, 30, 44)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Text(primary).Style(s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
											if g.PartNumber > 0 {
												specChip(p, fmt.Sprintf("#%d", g.PartNumber))
											}
										})
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Text(L.DupCopiesCount(len(g.Files))+" · "+dupKindShortLabel(g.Kind)).Style(
												s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
											)
											if rmCount > 0 {
												statusPill(p, "warn", fmt.Sprintf("-%d · %s", rmCount, fmtBytes(rmBytes)))
											} else {
												statusPill(p, "muted", L.DupKeepAll())
											}
										})
									})
								})
							}).OnClick(a.act(func() {
								st.dupSelectedGroup = g.GroupID
								st.dupConfirmTarget = ""
								if st.dupPartEditGroup != g.GroupID {
									st.dupPartEditGroup = ""
									st.dupPartOrder = nil
								}
							}))
						}
					})
				})
			})

			// Right per-code decision panel.
			a.scrollViewScoped("dup-detail-scroll", active.GroupID).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
				a.renderDuplicateGroupDetail(p, st, active, rep.RecoveryDays, nextGroupID)
			})
		})
	})
}

func (a *App) dupSummaryCard(p *palette, key, label, value, sub string, active bool, onClick func()) {
	bg, brd := p.surface, p.border
	if active {
		bg, brd = p.tint, p.tintBorder
	}
	content := func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true))
			ui.Text(value).Style(s.FontSize(20), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true))
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.SingleLine(true))
			}
		})
	}
	if onClick == nil {
		ui.Box().Key(key).Style(
			s.Grow(1), s.MinWidth(132), s.Padding(12, 14), s.Radius(radiusCard),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(brd),
		).Children(content)
		return
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Grow(1), s.MinWidth(132), s.Padding(12, 14), s.Radius(radiusCard),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(brd),
		s.Hover(s.BorderColor(p.borderStrong)),
	).Children(content).OnClick(onClick)
}

func (a *App) renderDuplicateGroupDetail(p *palette, st *manageOpsState, g core.DuplicateGroup, recoveryDays int, nextGroupID string) {
	var grpRemoveIDs []identity.FileID
	var grpRemoveBytes int64
	keptCount := 0
	for _, f := range g.Files {
		if st.dupRemove[f.File.FileID] {
			grpRemoveIDs = append(grpRemoveIDs, f.File.FileID)
			grpRemoveBytes += f.File.SizeBytes
		} else {
			keptCount++
		}
	}
	title := strings.TrimSpace(g.Code)
	sub := ""
	if title == "" {
		title = a.displayTitle(displayTitle(g.Title, "", L.WorkTitle()))
	} else {
		sub = a.displayTitle(g.Title)
	}

	cleanLbl := L.DupCleanGroup()
	if len(grpRemoveIDs) > 0 {
		cleanLbl = L.DupCleanSelected(strconv.Itoa(len(grpRemoveIDs)), fmtBytes(grpRemoveBytes))
	}
	if st.dupConfirmTarget == g.GroupID {
		if recoveryDays > 0 {
			cleanLbl = L.DupConfirmMove(strconv.Itoa(len(grpRemoveIDs)))
		} else {
			cleanLbl = L.DupConfirmDelete(strconv.Itoa(len(grpRemoveIDs)))
		}
	}

	canMarkParts := g.Kind != core.DupKindExact && g.MediaID != "" && len(g.Files) >= 2 && a.node != nil
	if canMarkParts {
		for _, f := range g.Files {
			if f.File.MediaID != g.MediaID || f.File.FileID == "" {
				canMarkParts = false
				break
			}
		}
	}
	editingParts := canMarkParts && st.dupPartEditGroup == g.GroupID && len(st.dupPartOrder) == len(g.Files)

	ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.PaddingBottom(16)).Children(func() {
		// Group header card.
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(14),
		).Children(func() {
			a.deskMiniThumbWithTitle(g.MediaID, g.Code, g.Title, g.CoverAsset, 44, 64)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(title).Style(s.FontSize(17), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.text))
					statusPill(p, dupKindTone(g.Kind), dupKindShortLabel(g.Kind))
					if g.PartNumber > 0 {
						specChip(p, fmt.Sprintf("#%d", g.PartNumber))
					}
					if g.CutLabel != "" {
						specChip(p, localizedEditionLabel(g.CutLabel))
					}
				})
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
				}
				ui.Text(L.DupCopiesCount(len(g.Files))+" · "+fmtBytes(g.TotalBytes)).Style(
					s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.faint),
				)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
				if editingParts {
					btn(p, btnOpts{
						key:      "dup-grp-parts-cancel",
						label:    L.ActionCancel(),
						variant:  btnDefault,
						small:    true,
						disabled: st.dupPartSaving,
						onClick: a.act(func() {
							st.dupPartEditGroup = ""
							st.dupPartOrder = nil
						}),
					})
					btn(p, btnOpts{
						key:      "dup-grp-parts-save",
						icon:     icLayers,
						label:    L.DupConfirmParts(strconv.Itoa(len(st.dupPartOrder))),
						variant:  btnPrimary,
						small:    true,
						disabled: st.dupPartSaving,
						onClick: func() {
							a.runSetDuplicateParts(g.MediaID, st.dupPartOrder, nextGroupID)
						},
					})
					return
				}
				if g.MediaID != "" {
					mid := g.MediaID
					btn(p, btnOpts{
						key:     "dup-open-work",
						label:   L.DupOpenWork(),
						variant: btnGhost,
						small:   true,
						onClick: func() { a.openWork(mid) },
					})
				}
				if canMarkParts {
					partVar := btnDefault
					if g.Kind == core.DupKindSuspectedParts {
						partVar = btnPrimary
					}
					btn(p, btnOpts{
						key:      "dup-grp-parts",
						icon:     icLayers,
						label:    L.DupMarkAsParts(),
						variant:  partVar,
						small:    true,
						disabled: st.dupCleaning || st.dupPartSaving,
						onClick: a.act(func() {
							st.dupConfirmTarget = ""
							st.dupPartEditGroup = g.GroupID
							st.dupPartOrder = core.OrderDuplicateFilesForParts(g.Files)
						}),
					})
				}
				btn(p, btnOpts{
					key:     "dup-grp-rec",
					label:   L.DupUseRecommended(),
					variant: btnDefault,
					small:   true,
					onClick: a.act(func() {
						st.dupConfirmTarget = ""
						for _, f := range g.Files {
							if f.RecommendedKeep {
								delete(st.dupRemove, f.File.FileID)
							} else {
								st.dupRemove[f.File.FileID] = true
							}
						}
					}),
				})
				btn(p, btnOpts{
					key:     "dup-grp-keepall",
					label:   L.DupKeepAll(),
					variant: btnDefault,
					small:   true,
					onClick: a.act(func() {
						st.dupConfirmTarget = ""
						for _, f := range g.Files {
							delete(st.dupRemove, f.File.FileID)
						}
					}),
				})
				btn(p, btnOpts{
					key:      "dup-grp-clean",
					icon:     icTrash,
					label:    cleanLbl,
					variant:  btnDanger,
					small:    true,
					disabled: len(grpRemoveIDs) == 0 || st.dupCleaning || a.node == nil,
					onClick: func() {
						if st.dupConfirmTarget != g.GroupID {
							st.dupConfirmTarget = g.GroupID
							a.changed()
							return
						}
						a.runDuplicateCleanup(grpRemoveIDs, nextGroupID)
					},
				})
			})
		})

		if editingParts {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.tintBorder),
				s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Icon(icLayers).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText), s.NoShrink(true))
				ui.Text(L.DupPartsOrderHint()).Style(s.FontSize(fontSmall), s.TextColor(p.accentText), s.Grow(1))
			})
		} else if g.Kind == core.DupKindSuspectedParts {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
				s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Icon(icLayers).Style(s.Width(14), s.Height(14), s.TextColor(p.warn), s.NoShrink(true))
				ui.Text(L.DupSuspectedPartsHint()).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Grow(1))
			})
		} else if g.Kind == core.DupKindDifferentCuts {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
				s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Icon(icAlertTriangle).Style(s.Width(14), s.Height(14), s.TextColor(p.warn), s.NoShrink(true))
				ui.Text(L.DupDifferentCutsHint()).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Grow(1))
			})
		}

		// Per-file comparison cards (ordered by pending #1, #2, ... sequence when assigning parts).
		orderedFiles := g.Files
		if editingParts {
			byID := make(map[identity.FileID]core.DuplicateFile, len(g.Files))
			for _, f := range g.Files {
				byID[f.File.FileID] = f
			}
			orderedFiles = make([]core.DuplicateFile, 0, len(st.dupPartOrder))
			for _, fid := range st.dupPartOrder {
				if f, ok := byID[fid]; ok {
					orderedFiles = append(orderedFiles, f)
				}
			}
		}
		for idx, df := range orderedFiles {
			f := df
			partIdx := idx
			fid := f.File.FileID
			removing := !editingParts && st.dupRemove[fid]
			isLastKept := !removing && keptCount <= 1

			bg, brd := p.surface, p.border
			if editingParts {
				bg, brd = p.surface, p.tintBorder
			} else if removing {
				bg, brd = p.warnBg, p.warnBorder
				if recoveryDays == 0 {
					bg, brd = p.dangerBg, p.dangerBorder
				}
			} else if f.RecommendedKeep {
				bg, brd = p.surface, p.tintBorder
			}

			displayName := f.FileName
			if displayName == "" {
				displayName = filepath.Base(f.File.RelPath)
			}
			if a.prefs.PrivacyBlur {
				displayName = L.PrivacyHiddenTitle()
			}
			var locParts []string
			if f.LibraryName != "" {
				locParts = append(locParts, f.LibraryName)
			}
			if f.ParentDir != "" && !a.prefs.PrivacyBlur {
				locParts = append(locParts, f.ParentDir)
			}
			if f.WorkCode != "" && !strings.EqualFold(f.WorkCode, g.Code) {
				locParts = append(locParts, f.WorkCode)
			}

			ui.Column().Key("dup-file-"+string(fid)).Style(
				s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCard),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(brd), s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					if editingParts {
						statusPill(p, "accent", fmt.Sprintf("#%d", partIdx+1))
					} else if removing {
						if recoveryDays > 0 {
							statusPill(p, "warn", L.DupActionMoveRecovery())
						} else {
							statusPill(p, "danger", L.DupActionDelete())
						}
					} else if f.RecommendedKeep {
						statusPill(p, "ok", L.WorkRecommended())
					} else {
						statusPill(p, "muted", L.DupActionKeep())
					}

					ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
						ui.Text(displayName).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
						if len(locParts) > 0 {
							ui.Text(strings.Join(locParts, " · ")).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
						}
					})

					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
						btn(p, btnOpts{
							key:      "dup-play-" + string(fid),
							icon:     icPlay,
							variant:  btnGhost,
							small:    true,
							disabled: a.node == nil,
							onClick: func() {
								a.openPlayerWithSource(f.File.MediaID, resolver.Candidate{
									MediaID:        f.File.MediaID,
									EditionID:      f.File.EditionID,
									FileID:         f.File.FileID,
									FileRole:       f.File.FileRole,
									PartNumber:     f.File.PartNumber,
									NodeID:         f.File.NodeID,
									NodeName:       a.machineName(),
									IsLocal:        true,
									Online:         true,
									AuthorizedPlay: true,
									Mode:           resolver.ModeDirectPlay,
									VideoCodec:     f.File.VideoCodec,
									AudioCodec:     f.File.AudioCodec,
									Container:      f.File.Container,
									Width:          f.File.Width,
									Height:         f.File.Height,
									DurationMs:     f.File.DurationMs,
									SizeBytes:      f.File.SizeBytes,
								})
							},
						}).Label(L.ActionPlay()).Tooltip(L.ActionPlay())
						if editingParts {
							btn(p, btnOpts{
								key:      "dup-part-up-" + string(fid),
								icon:     icArrowUp,
								variant:  btnDefault,
								small:    true,
								disabled: partIdx == 0 || st.dupPartSaving,
								onClick: a.act(func() {
									if partIdx > 0 && partIdx < len(st.dupPartOrder) {
										st.dupPartOrder[partIdx-1], st.dupPartOrder[partIdx] = st.dupPartOrder[partIdx], st.dupPartOrder[partIdx-1]
									}
								}),
							}).Label(L.DupMovePartUp()).Tooltip(L.DupMovePartUp())
							btn(p, btnOpts{
								key:      "dup-part-dn-" + string(fid),
								icon:     icArrowDown,
								variant:  btnDefault,
								small:    true,
								disabled: partIdx >= len(orderedFiles)-1 || st.dupPartSaving,
								onClick: a.act(func() {
									if partIdx >= 0 && partIdx+1 < len(st.dupPartOrder) {
										st.dupPartOrder[partIdx+1], st.dupPartOrder[partIdx] = st.dupPartOrder[partIdx], st.dupPartOrder[partIdx+1]
									}
								}),
							}).Label(L.DupMovePartDown()).Tooltip(L.DupMovePartDown())
							return
						}
						if len(g.Files) > 1 {
							btn(p, btnOpts{
								key:      "dup-only-" + string(fid),
								label:    L.DupKeepOnlyThis(),
								variant:  btnGhost,
								small:    true,
								disabled: !removing && keptCount == 1,
								onClick: a.act(func() {
									st.dupConfirmTarget = ""
									for _, other := range g.Files {
										if other.File.FileID == fid {
											delete(st.dupRemove, other.File.FileID)
										} else {
											st.dupRemove[other.File.FileID] = true
										}
									}
								}),
							})
						}
						togLbl := L.DupMarkRemove()
						togVar := btnDefault
						if removing {
							togLbl = L.DupActionKeep()
							togVar = btnPrimary
						}
						togBtn := btn(p, btnOpts{
							key:      "dup-tog-" + string(fid),
							label:    togLbl,
							variant:  togVar,
							small:    true,
							disabled: isLastKept,
							onClick: a.act(func() {
								st.dupConfirmTarget = ""
								if st.dupRemove[fid] {
									delete(st.dupRemove, fid)
								} else if keptCount > 1 {
									st.dupRemove[fid] = true
								}
							}),
						})
						if isLastKept {
							togBtn.Tooltip(L.DupCannotRemoveLast())
						}
					})
				})

				// Attribute comparison chips.
				ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if res := formatResolutionTag(f.File.Width, f.File.Height); res != "" {
						specChip(p, res)
					}
					if vc := m3CodecLabel(f.File.VideoCodec); vc != "" {
						specChip(p, vc)
					}
					if f.File.AudioCodec != "" {
						specChip(p, strings.ToUpper(f.File.AudioCodec))
					}
					if f.File.Container != "" {
						specChip(p, strings.ToUpper(f.File.Container))
					}
					if f.File.DurationMs > 0 {
						specChip(p, fmtDurationMs(f.File.DurationMs))
					}
					if f.File.SizeBytes > 0 {
						specChip(p, fmtBytes(f.File.SizeBytes))
					}
					if f.File.PartNumber > 0 {
						specChip(p, fmt.Sprintf("#%d", f.File.PartNumber))
					}
					if f.CutLabel != "" {
						statusPill(p, "accent", localizedEditionLabel(f.CutLabel))
					}
					if len(f.ExternalSubs) > 0 {
						statusPill(p, "ok", L.DupBadgeExternalSub())
					}
					if f.ChineseSub {
						statusPill(p, "ok", L.TraitChineseSub())
					}
					if f.Completed {
						statusPill(p, "muted", L.HistoryWatchedBadge())
					} else if f.HasProgress && f.PositionMs > 0 {
						statusPill(p, "muted", L.HistResume()+" · "+fmtDurationMs(f.PositionMs))
					}
				})

				if f.RecommendedKeep && len(f.RecommendReasons) > 0 {
					var labels []string
					for _, code := range f.RecommendReasons {
						if lbl := dupReasonLabel(code); lbl != "" {
							labels = append(labels, lbl)
						}
					}
					if len(labels) > 0 {
						ui.Text(L.DupReasonPrefix()+" "+strings.Join(labels, " · ")).Style(
							s.FontSize(11.5), s.TextColor(p.muted),
						)
					}
				}
			})
		}
	})
}

func dupKindShortLabel(kind string) string {
	switch kind {
	case core.DupKindExact:
		return L.DupKindExactShort()
	case core.DupKindQuality:
		return L.DupKindQualityShort()
	case core.DupKindSuspectedParts:
		return L.DupKindPartsShort()
	default:
		return L.DupKindCutsShort()
	}
}

func dupKindTone(kind string) string {
	switch kind {
	case core.DupKindExact:
		return "warn"
	case core.DupKindQuality:
		return "accent"
	case core.DupKindSuspectedParts:
		return "accent"
	default:
		return "muted"
	}
}

func dupReasonLabel(code string) string {
	switch code {
	case core.DupReasonExternalSub:
		return L.DupBadgeExternalSub()
	case core.DupReasonChineseSub:
		return L.TraitChineseSub()
	case core.DupReasonHigherRes:
		return L.DupReasonHigherRes()
	case core.DupReasonBetterCodec:
		return L.DupReasonBetterCodec()
	case core.DupReasonWatched:
		return L.DupReasonWatched()
	case core.DupReasonLargerFile:
		return L.DupReasonLargerFile()
	case core.DupReasonCodedWork:
		return L.DupReasonCodedWork()
	case core.DupReasonDifferentCut:
		return L.DupKeptByDefault()
	case core.DupReasonSuspectedPart:
		return L.DupReasonSuspectedPart()
	default:
		return ""
	}
}
