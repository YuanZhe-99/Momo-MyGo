package gui

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// importReasonMeta maps a structured migrate.Reason* code (or legacy Decision
// fallback when ReasonCode is empty) to a statusPill tone and localized label.
// Notes: Never returns raw English PreviewRow.Reason strings.
func importReasonMeta(reasonCode, decision string) (tone, label string) {
	switch strings.TrimSpace(reasonCode) {
	case migrate.ReasonMergeAuto:
		return "ok", L.ImportReasonMergeAuto()
	case migrate.ReasonHoldNoEdition:
		return "warn", L.ImportReasonHoldNoEdition()
	case migrate.ReasonHoldDurationMismatch:
		return "warn", L.ImportReasonHoldDurationMismatch()
	case migrate.ReasonHoldAmbiguousEditions:
		return "warn", L.ImportReasonHoldAmbiguousEditions()
	case migrate.ReasonHoldUnknownDuration:
		return "warn", L.ImportReasonHoldUnknownDuration()
	case migrate.ReasonSkipNoLocalFile:
		return "muted", L.ImportReasonSkipNoLocalFile()
	case migrate.ReasonSkipAmbiguousCode:
		return "muted", L.ImportReasonSkipAmbiguousCode()
	}
	switch strings.TrimSpace(decision) {
	case "merge":
		return "ok", L.ImportReasonMergeAuto()
	case "hold_edition":
		return "warn", L.ImportReasonHoldDurationMismatch()
	default:
		return "muted", L.ImportReasonSkipNoLocalFile()
	}
}

// importFlagLabel returns the localized label for one structured PeachFlags
// token, returning "" for unrecognized internal tokens.
func importFlagLabel(flag string) string {
	switch strings.ToLower(strings.TrimSpace(flag)) {
	case "metadata":
		return L.ImportFlagMetadata()
	case "cover":
		return L.ImportFlagCover()
	case "performers":
		return L.ImportFlagPerformers()
	case "tags":
		return L.ImportFlagTags()
	case "categories":
		return L.ImportFlagCategories()
	case "favorite":
		return L.ImportFlagFavorite()
	case "rating":
		return L.ImportFlagRating()
	case "progress":
		return L.ImportFlagProgress()
	default:
		return ""
	}
}

// localizedPeachFlags renders a PreviewRow's structured PeachFlags into
// localized badge labels joined by " · ", or "—" when none apply.
func localizedPeachFlags(flags []string) string {
	if len(flags) == 0 {
		return "—"
	}
	out := make([]string, 0, len(flags))
	seen := make(map[string]bool, len(flags))
	for _, f := range flags {
		lbl := importFlagLabel(f)
		if lbl != "" && !seen[lbl] {
			seen[lbl] = true
			out = append(out, lbl)
		}
	}
	if len(out) == 0 {
		return "—"
	}
	return strings.Join(out, " · ")
}

// formatImportDuration formats a millisecond duration as H:MM or M:SS for
// compact import preview columns, returning "" when ms <= 0.
func formatImportDuration(ms int64) string {
	if ms <= 0 {
		return ""
	}
	totalMin := (ms + 30_000) / 60_000
	if totalMin <= 0 {
		sec := (ms + 500) / 1000
		return fmt.Sprintf("0:%02d", sec)
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// localizedJellyfinCell formats structured Jellyfin fields from a PreviewRow
// without reading the raw English JellyfinSummary string.
func localizedJellyfinCell(row migrate.PreviewRow) string {
	dur := formatImportDuration(row.JellyfinDurationMs)
	switch {
	case row.JellyfinPct > 0:
		if dur != "" {
			return L.ImportWatchedPct(row.JellyfinPct) + " · " + dur
		}
		return L.ImportWatchedPct(row.JellyfinPct)
	case row.JellyfinPlayed:
		if dur != "" {
			return L.ImportPlayed() + " · " + dur
		}
		return L.ImportPlayed()
	case row.JellyfinFavored:
		return L.ImportFlagFavorite()
	case dur != "":
		return dur
	default:
		return "—"
	}
}

// localizedLocalFileCell formats the local match column of a PreviewRow from
// LocalFileName and LocalDurationMs without reading raw LocalSummary.
func localizedLocalFileCell(row migrate.PreviewRow) (text string, faint bool) {
	if name := strings.TrimSpace(row.LocalFileName); name != "" {
		if dur := formatImportDuration(row.LocalDurationMs); dur != "" {
			return name + " · " + dur, false
		}
		return name, false
	}
	if row.ReasonCode == migrate.ReasonSkipNoLocalFile || row.Decision == "unmapped_skip" {
		return L.ImportNotFound(), true
	}
	return L.ImportIndexed(), false
}

// formatMigrateErr converts a migration error into localized, redacted UI copy.
func formatMigrateErr(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, migrate.ErrJellyfinUserLookupDenied) {
		return L.ImportErrJellyfinUserLookupDenied()
	}
	return uiErr(err)
}

// peachFolderDialogOptions builds the OS folder-picker options for selecting a
// Peach Data root folder (Directory: true, no SQLite file filter).
func peachFolderDialogOptions(win *mygo.Window, defaultPath string) mygo.OpenDialogOptions {
	return mygo.OpenDialogOptions{
		Parent:      win,
		Title:       L.ActionChooseFolder(),
		DefaultPath: defaultPath,
		Directory:   true,
	}
}

// activeImportTask returns the first currently running import TaskRecord, if any.
func (a *App) activeImportTask() *storage.TaskRecord {
	for i := range a.tasks {
		if strings.EqualFold(a.tasks[i].Kind, "import") && strings.EqualFold(a.tasks[i].Status, "running") {
			return &a.tasks[i]
		}
	}
	return nil
}

// importPage renders the 2-step read-only Peach Data + Jellyfin import wizard
// matching design/Import.html.
func (a *App) importPage() {
	p := a.pal()
	st := a.getManageState()

	step := a.importStep
	if step < 0 || step > 1 {
		step = 0
	}

	// Effective Peach path falls back to importPeachDir when set externally
	// without mutating importPeachPath inside the view body.
	extPeachDir := strings.TrimSpace(a.importPeachDir)

	targetLib := a.resolveManagedLibrary(identity.LibraryID(a.importTargetLibID))
	targetLibName := ""
	var targetLibID identity.LibraryID
	if targetLib != nil {
		targetLibID = targetLib.LibraryID
		targetLibName = targetLib.Name
	}

	activeTask := a.activeImportTask()
	busy := st.importBusy || st.importApplying || activeTask != nil

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icDownload).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.ImportTitle(),
		sub:   L.ImportSubtitle(),
		badge: func() { stepsDots(p, step, 2) },
		actions: func() {
			type impActKey struct {
				rev    uint64
				peach  string
				jf     string
				step   int
				hasRep bool
				match  int
				busy   bool
				hasLib bool
			}
			ui.DynamicOn(func() impActKey {
				r := a.rev.Get()
				matched := 0
				hasRep := a.importPreview != nil
				if hasRep {
					matched = a.importPreview.MatchedCount
				}
				return impActKey{
					rev:    r,
					peach:  displayTitle(a.importPeachPath.Get(), extPeachDir, ""),
					jf:     strings.TrimSpace(a.importJFURL.Get()),
					step:   step,
					hasRep: hasRep,
					match:  matched,
					busy:   busy,
					hasLib: targetLib != nil,
				}
			}, func(k impActKey) {
				hasSource := k.peach != "" || k.jf != ""
				canPreview := k.hasLib && hasSource && !k.busy
				canApply := k.hasLib && k.hasRep && k.match > 0 && !k.busy

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					segControl(p, "imp-step-seg", []segOpt{
						{
							key: "imp-step-0", label: L.ImportStep1Title(), active: k.step == 0, disabled: k.busy,
							onClick: a.act(func() { a.importStep = 0 }),
						},
						{
							key: "imp-step-1", label: L.ImportStep2Title(), active: k.step == 1, disabled: !k.hasRep && !canPreview,
							onClick: a.act(func() {
								if a.importPreview != nil {
									a.importStep = 1
								} else if canPreview {
									a.runImportPreview()
								}
							}),
						},
					})
					if k.step == 0 {
						btn(p, btnOpts{
							key:      "imp-preview",
							label:    L.ImportPreviewBtn(),
							variant:  btnPrimary,
							small:    true,
							disabled: !canPreview,
							onClick:  func() { a.runImportPreview() },
						})
					} else {
						btn(p, btnOpts{
							key:      "imp-preview",
							label:    L.ImportPreviewBtn(),
							variant:  btnDefault,
							small:    true,
							disabled: !canPreview,
							onClick:  func() { a.runImportPreview() },
						})
						applyLbl := L.ImportApplyBtn()
						if k.match > 0 {
							applyLbl = L.ImportApplyCount(k.match)
						}
						btn(p, btnOpts{
							key:      "imp-apply",
							icon:     icCheck,
							label:    applyLbl,
							variant:  btnPrimary,
							small:    true,
							disabled: !canApply,
							onClick:  func() { a.runImportApply() },
						})
					}
				})
			})
		},
	})

	ui.ScrollView().Key("imp-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1040), s.Padding(20), s.Gap(18)).Children(func() {
			// Active scanBar while ApplyMigration is executing.
			if activeTask != nil || st.importApplying {
				title := L.ImportTitle()
				detail := L.ImportOnlyExistingHint()
				pct := float64(-1)
				countText := ""
				var cancelFn func()
				if activeTask != nil {
					if activeTask.Title != "" {
						title = activeTask.Title
					}
					if activeTask.Detail != "" {
						detail = storage.RedactLog(activeTask.Detail)
					}
					pct = float64(activeTask.ProgressPct)
					countText = fmt.Sprintf("%d%%", activeTask.ProgressPct)
					tid := activeTask.TaskID
					if a.node != nil && tid != "" {
						cancelFn = func() {
							a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
						}
					}
				}
				scanBar(p, "imp-scan-bar", title, detail, countText, pct, func() {
					a.navigateTo(pageTasks)
				}, cancelFn)
			}

			// Target library scope bar.
			scopeBar(p, L.ImportTargetLibrary(), func() {
				a.libraryScopePicker(p, "imp-lib-sel", false, targetLibID, func() identity.LibraryID {
					if l := a.resolveManagedLibrary(identity.LibraryID(a.importTargetLibID)); l != nil {
						return l.LibraryID
					}
					return ""
				}, func(lid identity.LibraryID) {
					a.importTargetLibID = string(lid)
					a.selectedLibraryID = lid
					a.importPreview = nil
					st.importDoneNotice = ""
					a.changed()
				})
				ui.Box().Style(s.Grow(1))
				ui.Text(L.ImportOnlyExistingHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			if a.importErr != "" {
				ui.Row().Key("imp-err").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
					s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Icon(icAlertTriangle).Style(s.Width(15), s.Height(15), s.TextColor(p.warn), s.NoShrink(true))
					ui.Text(a.importErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Grow(1))
				})
			}
			if st.importDoneNotice != "" {
				ui.Row().Key("imp-done").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.successBg), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Icon(icCircleCheck).Style(s.Width(15), s.Height(15), s.TextColor(p.success), s.NoShrink(true))
					ui.Text(st.importDoneNotice).Style(s.FontSize(fontSmall), s.TextColor(p.success), s.Grow(1))
				})
			}

			if step == 0 {
				a.importStepSources(p, st, busy)
			} else {
				a.importStepPreview(p, targetLibName)
			}

			// Recent import batches (no raw SourcesSummary).
			if len(a.importBatches) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.ImportRecentBatches(), "", "", nil)
					rows := make([]func(), 0, len(a.importBatches))
					for _, b := range a.importBatches {
						batch := b
						rows = append(rows, func() {
							when := L.ImportTitle()
							if !batch.CreatedAt.IsZero() {
								when = batch.CreatedAt.Local().Format("2006-01-02 15:04")
							}
							summary := L.ImpBatchSummary(
								strconv.Itoa(batch.MatchedCount),
								strconv.Itoa(batch.ConflictCount),
								strconv.Itoa(batch.UnmatchedCount),
							)
							insetRow(p, func() { iconTile(p, icDownload, 30, "") }, when, summary, nil)
						})
					}
					insetList(p, false, rows...)
				})
			}
		})
	})
}

// importStepSources renders Step 1 of the import wizard: Peach Data folder
// picker with live async discovery counts, optional collapsible Jellyfin
// section, toggle switches for imported categories, and optional folder mapping.
func (a *App) importStepSources(p *palette, st *manageOpsState, busy bool) {
	// Peach Data folder card.
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.ImportColPeach(), "", "", nil)
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				iconTile(p, icFolderOpen, 34, "accent")
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(L.ImportChoosePeachFolder()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(L.ImportChoosePeachFolderDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.importPeachPath).
					Placeholder(L.ImportChoosePeachFolder()).
					OnSubmit(func() {
						dir := strings.TrimSpace(a.importPeachPath.Peek())
						a.importPeachDir = dir
						a.discoverPeachFolder(dir)
					}).
					Key("imp-peach").
					Style(s.Grow(1), s.MinWidth(0))
				btn(p, btnOpts{
					key:      "imp-peach-browse",
					icon:     icFolderOpen,
					label:    L.ActionChooseFolder(),
					variant:  btnDefault,
					disabled: busy,
					onClick:  func() { a.pickPeachDataFolder() },
				})
			})

			// Discovery feedback & counts.
			if st.importDiscoverBusy {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
					ui.Text(L.ScanFindingFiles()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			} else if st.importDiscoverErr != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(icAlertTriangle).Style(s.Width(14), s.Height(14), s.TextColor(p.warn))
					ui.Text(st.importDiscoverErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
				})
			} else if d := st.importDiscovery; d != nil {
				ui.Row().Key("imp-discover-counts").Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success))
						ui.Text(L.ImportDetectedDB(d.AssetCount)).Style(s.FontSize(fontSmall), s.TextColor(p.success))
					})
					if d.HasCovers || d.CoverCount > 0 {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success))
							lbl := L.ImportDetectedCovers()
							if d.CoverCount > 0 {
								lbl = fmt.Sprintf("%s (%d)", lbl, d.CoverCount)
							}
							ui.Text(lbl).Style(s.FontSize(fontSmall), s.TextColor(p.success))
						})
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success))
						ui.Text(L.ImportDetectedCategories(d.CategoryCount)).Style(s.FontSize(fontSmall), s.TextColor(p.success))
					})
					ui.Text(L.ImportDetectedFavorites(d.FavoritesCount)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					if d.WatchLaterCount > 0 {
						wlName := strings.TrimSpace(st.importWatchLater.Peek())
						if wlName == "" {
							wlName = "Watch Later"
						}
						scopeTag(p, fmt.Sprintf("%s · %d", wlName, d.WatchLaterCount))
					}
				})
				if len(d.Profiles) > 0 {
					activeProf := st.importProfileID
					if activeProf == "" {
						activeProf = d.DefaultProfileID
					}
					if activeProf == "" {
						activeProf = d.Profiles[0].ID
					}
					opts := make([]segOpt, 0, len(d.Profiles))
					for _, pr := range d.Profiles {
						prof := pr
						label := strings.TrimSpace(prof.Name)
						if label == "" {
							label = prof.ID
						}
						opts = append(opts, segOpt{
							key:    "imp-prof-" + prof.ID,
							label:  label,
							active: prof.ID == activeProf,
							onClick: a.act(func() {
								st.importProfileID = prof.ID
							}),
						})
					}
					if len(opts) == 1 {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							scopeTag(p, opts[0].label)
						})
					} else {
						segControl(p, "imp-prof-seg", opts)
					}
				}
			}
		})
	})

	// Optional collapsible Jellyfin section.
	jfOpen := st.importJellyfinOpen || strings.TrimSpace(a.importJFURL.Peek()) != ""
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.ImportJellyfinOptional(), "", "", nil)
		rows := []func(){
			func() {
				chev := icChevronR
				if jfOpen {
					chev = icChevronDown
				}
				insetRowBtn(p, "imp-jf-toggle",
					func() { iconTile(p, icServer, 34, "") },
					L.ImportJellyfinCardTitle(),
					L.ImportJellyfinCardDesc(),
					func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							scopeTag(p, L.SetupOptional())
							ui.Icon(chev).Style(s.Width(15), s.Height(15), s.TextColor(p.muted))
						})
					},
					a.act(func() { st.importJellyfinOpen = !jfOpen }),
				)
			},
		}
		if jfOpen {
			rows = append(rows, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), s.Background(p.pane)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(L.ImportJellyfinURL()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
						ui.TextInput(a.importJFURL).Placeholder("http://192.168.1.20:8096").Key("imp-jf-url").Style(s.Width(s.Fill))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(L.ImportJellyfinUsername()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
							ui.TextInput(a.importJFUser).Placeholder(L.ImportJellyfinUsername()).Key("imp-jf-user").Style(s.Width(s.Fill))
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(L.ImportJellyfinToken()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
							ui.TextInput(a.importJFToken).Placeholder(L.ImportJellyfinKeyHint()).Password(true).Key("imp-jf-tok").Style(s.Width(s.Fill))
						})
					})
				})
			})
		}
		insetList(p, false, rows...)
	})

	// What to import (toggleSwitches + watch-later list name).
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		sectionGroupHeader(p, L.ImportWhatToImport(), "", "", nil)
		insetList(p, false,
			func() {
				insetRow(p, nil, L.ImportFieldMetadata(), "", func() {
					toggleSwitch("imp-sw-meta", a.importMeta.Peek(), busy, func(v bool) {
						a.importMeta.Set(v)
						a.changed()
					}).Label(L.ImportFieldMetadata())
				})
			},
			func() {
				insetRow(p, nil, L.ImportFieldCovers(), "", func() {
					toggleSwitch("imp-sw-covers", st.importCovers.Peek(), busy, func(v bool) {
						st.importCovers.Set(v)
						a.changed()
					}).Label(L.ImportFieldCovers())
				})
			},
			func() {
				insetRow(p, nil, L.ImportFieldCategories(), "", func() {
					toggleSwitch("imp-sw-entities", st.importEntities.Peek(), busy, func(v bool) {
						st.importEntities.Set(v)
						a.changed()
					}).Label(L.ImportFieldCategories())
				})
			},
			func() {
				insetRow(p, nil, L.ImportFieldFavorites(), "", func() {
					toggleSwitch("imp-sw-favs", a.importFavs.Peek(), busy, func(v bool) {
						a.importFavs.Set(v)
						a.changed()
					}).Label(L.ImportFieldFavorites())
				})
			},
			func() {
				insetRow(p, nil, L.ImportFieldProgress(), L.ImportFieldProgressDesc(), func() {
					toggleSwitch("imp-sw-prog", a.importProg.Peek(), busy, func(v bool) {
						a.importProg.Set(v)
						a.changed()
					}).Label(L.ImportFieldProgress())
				})
			},
			func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(L.FavNewList()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
					})
					ui.TextInput(st.importWatchLater).Placeholder(L.FavListPlaceholder()).Key("imp-watch-later").Style(s.Width(220))
				})
			},
		)
	})

	// Optional collapsible folder mapping.
	mapOpen := st.importMappingsOpen || len(a.importMappings) > 0
	mapRows := []func(){
		func() {
			chev := icChevronR
			if mapOpen {
				chev = icChevronDown
			}
			insetRowBtn(p, "imp-map-toggle",
				func() { ui.Icon(chev).Style(s.Width(15), s.Height(15), s.TextColor(p.muted)) },
				L.ImportRootMappings(),
				L.ImportFolderMappingDesc(),
				func() { scopeTag(p, L.SetupOptional()) },
				a.act(func() { st.importMappingsOpen = !mapOpen }),
			)
		},
	}
	if mapOpen {
		mapRows = append(mapRows, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8), s.Background(p.pane)).Children(func() {
				for i, mp := range a.importMappings {
					idx := i
					pair := mp
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(6, 10), s.Radius(radiusCtl),
						s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Text(pair[0]+" → "+pair[1]).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
						a.iconBtn("imp-map-rm-"+strconv.Itoa(idx), icClose, L.ActionRemove(), false, a.act(func() {
							a.importMappings = append(a.importMappings[:idx], a.importMappings[idx+1:]...)
						}))
					})
				}
				if st.importDiscovery != nil && len(st.importDiscovery.SuggestedMappings) > 0 {
					keys := make([]string, 0, len(st.importDiscovery.SuggestedMappings))
					for k := range st.importDiscovery.SuggestedMappings {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, src := range keys {
						dst := st.importDiscovery.SuggestedMappings[src]
						sVal, dVal := src, dst
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(L.ImpInferredPrefix()+sVal+" → "+dVal).Style(s.FontSize(11.5), s.TextColor(p.accentText), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							if dVal != "" {
								btn(p, btnOpts{
									key: "imp-map-sug-" + sVal, label: L.ActionAdd(), variant: btnGhost, small: true,
									onClick: a.act(func() {
										a.importMappings = append(a.importMappings, [2]string{sVal, dVal})
									}),
								})
							}
						})
					}
				}
				if a.importPreview != nil && len(a.importPreview.InferredMappings) > 0 {
					keys := make([]string, 0, len(a.importPreview.InferredMappings))
					for k := range a.importPreview.InferredMappings {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, src := range keys {
						ui.Text(L.ImpInferredPrefix()+src+" → "+a.importPreview.InferredMappings[src]).Style(s.FontSize(11.5), s.TextColor(p.accentText))
					}
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.importMapSrc).Placeholder(L.ImportSourceRoot()).Key("imp-map-src").Style(s.Grow(1), s.MinWidth(0))
					ui.TextInput(a.importMapDst).Placeholder(L.ImportLocalRoot()).Key("imp-map-dst").Style(s.Grow(1), s.MinWidth(0))
					btn(p, btnOpts{
						key:      "imp-map-add",
						label:    L.ImportAddMapping(),
						variant:  btnDefault,
						disabled: busy,
						onClick: a.act(func() {
							src := strings.TrimSpace(a.importMapSrc.Peek())
							dst := strings.TrimSpace(a.importMapDst.Peek())
							if src != "" && dst != "" {
								a.importMappings = append(a.importMappings, [2]string{src, dst})
								a.importMapSrc.Set("")
								a.importMapDst.Set("")
							}
						}),
					})
				})
			})
		})
	}
	insetList(p, false, mapRows...)
}

// importStepPreview renders Step 2 of the import wizard: 3 summary tiles and
// the structured preview table with a wide non-wrapping code column (>=132px),
// localized PeachFlags badges, localized Jellyfin summary, LocalFileName, and
// localized ReasonCode statusPill.
func (a *App) importStepPreview(p *palette, targetLibName string) {
	rep := a.importPreview
	if rep == nil {
		emptyBox(p, icDownload, L.ImportEmptyPreview(), L.ImportOnlyExistingHint(), func() {
			btn(p, btnOpts{
				key:     "imp-back-1",
				icon:    icArrowLeft,
				label:   L.ImportStep1Title(),
				variant: btnDefault,
				onClick: a.act(func() { a.importStep = 0 }),
			})
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.statTile(L.ImportStatMatched(), strconv.Itoa(rep.MatchedCount), L.ImportStatReadySub(targetLibName))
		a.statTile(L.ImportStatConflicts(), strconv.Itoa(rep.ConflictCount), L.ImportStatReviewSub())
		a.statTile(L.ImportStatUnmatched(), strconv.Itoa(rep.UnmatchedCount), L.ImportStatSkippedSub())
	})

	if len(rep.Rows) == 0 {
		emptyBox(p, icDownload, L.ImportEmptyPreview(), L.ImportOnlyExistingHint(), nil)
		return
	}

	rows := make([]func(), 0, len(rep.Rows)+1)
	// Table header.
	rows = append(rows, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(9, 14), s.Background(p.surface2), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(L.ImportColCode()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Width(148), s.MinWidth(132), s.NoShrink(true), s.NoWrap(true))
			ui.Text(L.ImportColPeach()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Grow(2), s.MinWidth(0))
			ui.Text(L.ImportColJellyfin()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Width(144), s.NoShrink(true))
			ui.Text(L.ImportColLocalFile()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Grow(2), s.MinWidth(0))
			ui.Text(L.ImportColStatus()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Width(216), s.NoShrink(true))
		})
	})

	for i, r := range rep.Rows {
		row := r
		idx := i
		rows = append(rows, func() {
			rTone, rLbl := importReasonMeta(row.ReasonCode, row.Decision)
			peachText := localizedPeachFlags(row.PeachFlags)
			jfText := localizedJellyfinCell(row)
			localText, localFaint := localizedLocalFileCell(row)

			ui.Row().Key("imp-row-"+strconv.Itoa(idx)).Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(12),
			).Children(func() {
				// Wide non-wrapping code column (>=132px) with optional real Title.
				ui.Column().Style(s.Width(148), s.MinWidth(132), s.NoShrink(true), s.Gap(2)).Children(func() {
					code := strings.TrimSpace(row.Code)
					title := strings.TrimSpace(row.Title)
					if code != "" {
						ui.Text(code).Style(
							s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"),
							s.TextColor(p.accentText), s.NoWrap(true), s.SingleLine(true),
						)
						if title != "" && title != code {
							ui.Text(a.displayTitle(title)).Style(
								s.FontSize(11), s.TextColor(p.muted),
								s.SingleLine(true), s.Ellipsis("…"),
							)
						}
					} else {
						primary := displayTitle(a.displayTitle(title), row.LocalFileName, L.WorkTitle())
						ui.Text(primary).Style(
							s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text),
							s.SingleLine(true), s.Ellipsis("…"),
						)
					}
				})

				// Peach flags column.
				peachCol := p.text
				if peachText == "—" {
					peachCol = p.faint
				}
				ui.Text(peachText).Style(s.FontSize(12), s.TextColor(peachCol), s.Grow(2), s.MinWidth(0))

				// Jellyfin summary column.
				jfCol := p.text
				if jfText == "—" {
					jfCol = p.faint
				}
				ui.Text(jfText).Style(s.FontSize(12), s.TextColor(jfCol), s.Width(144), s.NoShrink(true), s.NoWrap(true))

				// Local file column.
				locCol := p.muted
				if localFaint {
					locCol = p.faint
				}
				ui.Text(localText).Style(s.FontSize(12), s.TextColor(locCol), s.Grow(2), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))

				// Structured ReasonCode pill.
				ui.Box().Style(s.Width(216), s.NoShrink(true), s.Align(s.Start)).Children(func() {
					statusPill(p, rTone, rLbl)
				})
			})
		})
	}
	insetList(p, false, rows...)
}

// pickPeachDataFolder opens the native OS directory picker for the Peach Data
// folder and kicks off asynchronous discovery on selection.
func (a *App) pickPeachDataFolder() {
	if a.window == nil {
		return
	}
	win := a.window
	cur := strings.TrimSpace(a.importPeachPath.Peek())
	a.async(func() {
		paths, err := mygo.Dialog.Open(peachFolderDialogOptions(win, cur))
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.later(func() {
			a.importPeachDir = chosen
			a.importPeachPath.Set(chosen)
			a.discoverPeachFolder(chosen)
		})
	})
}

// discoverPeachFolder inspects a selected Peach Data folder via
// core.Node.DiscoverPeach off the UI thread and updates manageOpsState,
// discarding stale responses when the user picks another folder.
func (a *App) discoverPeachFolder(dir string) {
	st := a.getManageState()
	clean := strings.TrimSpace(dir)
	st.importDiscoverSeq++
	seq := st.importDiscoverSeq
	st.importDiscoverDir = clean
	if clean == "" || a.node == nil {
		st.importDiscovery = nil
		st.importDiscoverErr = ""
		st.importDiscoverBusy = false
		a.changed()
		return
	}
	st.importDiscoverBusy = true
	st.importDiscoverErr = ""
	a.changed()
	a.async(func() {
		disc, err := a.node.DiscoverPeach(a.ctx, clean)
		a.later(func() {
			if st.importDiscoverSeq != seq {
				return
			}
			st.importDiscoverBusy = false
			if err != nil {
				st.importDiscovery = nil
				st.importDiscoverErr = formatMigrateErr(err)
				return
			}
			d := disc
			st.importDiscovery = &d
			st.importDiscoverErr = ""
			if st.importProfileID == "" {
				if d.DefaultProfileID != "" {
					st.importProfileID = d.DefaultProfileID
				} else if len(d.Profiles) > 0 {
					st.importProfileID = d.Profiles[0].ID
				}
			}
		})
	})
}

// buildMigrateRequest constructs a migrate.Request from the current wizard
// inputs, target library, toggles, watch-later list name, and root mappings.
func (a *App) buildMigrateRequest() migrate.Request {
	st := a.getManageState()
	mappings := map[string]string{}
	for _, mp := range a.importMappings {
		if mp[0] != "" && mp[1] != "" {
			mappings[mp[0]] = mp[1]
		}
	}
	peachDir := strings.TrimSpace(a.importPeachPath.Peek())
	if peachDir == "" {
		peachDir = strings.TrimSpace(a.importPeachDir)
	}
	var targetID identity.LibraryID
	if lib := a.resolveManagedLibrary(identity.LibraryID(a.importTargetLibID)); lib != nil {
		targetID = lib.LibraryID
	}
	wl := strings.TrimSpace(st.importWatchLater.Peek())
	return migrate.Request{
		TargetLibraryID:    targetID,
		PeachDataPath:      peachDir,
		PeachDBPath:        peachDir,
		PeachProfileID:     st.importProfileID,
		WatchLaterListName: wl,
		JellyfinURL:        strings.TrimSpace(a.importJFURL.Peek()),
		JellyfinUserID:     strings.TrimSpace(a.importJFUser.Peek()),
		JellyfinToken:      strings.TrimSpace(a.importJFToken.Peek()),
		RootMappings:       mappings,
		ImportMetadata:     a.importMeta.Peek(),
		ImportCovers:       st.importCovers.Peek(),
		ImportEntities:     st.importEntities.Peek(),
		ImportFavorites:    a.importFavs.Peek(),
		ImportProgress:     a.importProg.Peek(),
	}
}

// runImportPreview executes a read-only migration preview asynchronously and
// advances the wizard to Step 2 on success.
func (a *App) runImportPreview() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	req := a.buildMigrateRequest()
	if req.TargetLibraryID == "" || (req.PeachDataPath == "" && req.JellyfinURL == "") {
		return
	}
	st.importBusy = true
	st.importDoneNotice = ""
	a.importErr = ""
	a.changed()
	a.async(func() {
		rep, err := a.node.PreviewMigration(a.ctx, req)
		a.later(func() {
			st.importBusy = false
			if err != nil {
				a.importErr = formatMigrateErr(err)
				return
			}
			a.importErr = ""
			r := rep
			a.importPreview = &r
			a.importStep = 1
		})
	})
}

// runImportApply commits the previewed read-only migration asynchronously while
// core tracks the live import TaskRecord shown in the view's scanBar.
func (a *App) runImportApply() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	req := a.buildMigrateRequest()
	if req.TargetLibraryID == "" || (req.PeachDataPath == "" && req.JellyfinURL == "") {
		return
	}
	st.importBusy = true
	st.importApplying = true
	st.importDoneNotice = ""
	a.importErr = ""
	a.changed()
	a.async(func() {
		rep, _, err := a.node.ApplyMigration(a.ctx, req)
		a.later(func() {
			st.importBusy = false
			st.importApplying = false
			if err != nil {
				a.importErr = formatMigrateErr(err)
				return
			}
			a.importErr = ""
			r := rep
			a.importPreview = &r
			st.importDoneNotice = L.ImpBatchSummary(
				strconv.Itoa(rep.MatchedCount),
				strconv.Itoa(rep.ConflictCount),
				strconv.Itoa(rep.UnmatchedCount),
			)
			a.Refresh()
		})
	})
}
