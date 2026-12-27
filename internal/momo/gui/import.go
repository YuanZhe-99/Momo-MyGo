package gui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/forms"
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
// without reading the raw English JellyfinSummary string, joining all active
// flags and playback state with " · ".
func localizedJellyfinCell(row migrate.PreviewRow) string {
	var parts []string
	dur := formatImportDuration(row.JellyfinDurationMs)
	switch {
	case row.JellyfinPct > 0:
		parts = append(parts, L.ImportWatchedPct(row.JellyfinPct))
	case row.JellyfinPlayed:
		parts = append(parts, L.ImportPlayed())
	}
	if row.JellyfinFavored {
		parts = append(parts, L.ImportFlagFavorite())
	}
	seen := map[string]bool{}
	for _, f := range row.JellyfinFlags {
		if lbl := importFlagLabel(f); lbl != "" && !seen[lbl] {
			seen[lbl] = true
			parts = append(parts, lbl)
		}
	}
	if dur != "" && (row.JellyfinPct > 0 || row.JellyfinPlayed) {
		parts = append(parts, dur)
	}
	if len(parts) == 0 {
		if dur != "" {
			return dur
		}
		return "—"
	}
	return strings.Join(parts, " · ")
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

// formatMigrateErrCode converts a structured migration error code into
// localized, redacted UI copy without exposing raw backend text or URLs.
func formatMigrateErrCode(code string) string {
	switch strings.TrimSpace(code) {
	case migrate.ErrJellyfinInvalidCredentials.Code:
		return L.ImportErrJellyfinInvalidCredentials()
	case migrate.ErrJellyfinUserLookupDenied.Code:
		return L.ImportErrJellyfinUserLookupDenied()
	case migrate.ErrJellyfinAccessDenied.Code:
		return L.ImportErrJellyfinAccessDenied()
	case migrate.ErrJellyfinUserNotFound.Code:
		return L.ImportErrJellyfinUserNotFound()
	case migrate.ErrInvalidJellyfinURL.Code:
		return L.ImportErrInvalidJellyfinURL()
	default:
		return L.ImportErrJellyfinUnavailable()
	}
}

// formatMigrateErr converts a migration error into localized, redacted UI copy.
func formatMigrateErr(err error) string {
	if err == nil {
		return ""
	}
	var me *migrate.Error
	if errors.As(err, &me) && me != nil {
		switch me.Code {
		case migrate.ErrJellyfinInvalidCredentials.Code,
			migrate.ErrJellyfinUserLookupDenied.Code,
			migrate.ErrJellyfinAccessDenied.Code,
			migrate.ErrJellyfinUserNotFound.Code,
			migrate.ErrInvalidJellyfinURL.Code:
			return formatMigrateErrCode(me.Code)
		}
	}
	return uiErr(err)
}

func jellyfinAuthMode(st *manageOpsState) string {
	if st != nil && st.importJFAuthMode == "apikey" {
		return "apikey"
	}
	return "password"
}

func (a *App) jellyfinSecretPeek(st *manageOpsState) string {
	if jellyfinAuthMode(st) == "apikey" {
		return strings.TrimSpace(a.importJFToken.Peek())
	}
	return st.importJFPass.Peek()
}

func (a *App) jellyfinSecretGet(st *manageOpsState) string {
	if jellyfinAuthMode(st) == "apikey" {
		return strings.TrimSpace(a.importJFToken.Get())
	}
	return st.importJFPass.Get()
}

// jellyfinInputKey returns a non-secret fingerprint of the current Jellyfin
// auth mode and form inputs so stale connection test badges clear immediately
// on any edit or mode switch.
func jellyfinInputKey(mode, rawURL, rawUser, rawSecret string) string {
	sum := sha256.Sum256([]byte(mode + "\x00" + strings.TrimSpace(rawURL) + "\x00" + strings.TrimSpace(rawUser) + "\x00" + rawSecret))
	return hex.EncodeToString(sum[:12])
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
				canApply := k.hasLib && k.hasRep && k.match > 0 && !k.busy && st.importDoneNotice == ""

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					segControl(p, "imp-step-seg", []segOpt{
						{
							key: "imp-step-0", label: L.ImportStep1Title(), active: k.step == 0, disabled: k.busy,
							onClick: a.act(func() { a.importStep = 0; a.importPreview = nil }),
						},
						{
							key: "imp-step-1", label: L.ImportStep2Title(), active: k.step == 1, disabled: k.busy || (!k.hasRep && !canPreview),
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

	a.scrollViewScoped("imp-scroll", strconv.Itoa(step)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("import-content", 1040).Style(s.Padding(20), s.Gap(18)).Children(func() {
			// Active scanBar while PreviewMigration or ApplyMigration is executing.
			if activeTask != nil || st.importApplying || st.importBusy {
				title := L.ImportTitle()
				detail := L.ImportOnlyExistingHint()
				pct := float64(-1)
				countText := ""
				var cancelFn func()
				var viewFn func()
				if activeTask != nil || st.importApplying {
					viewFn = func() { a.navigateTo(pageTasks) }
				} else {
					title = L.ImportPreviewBtn()
				}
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
				scanBar(p, "imp-scan-bar", title, detail, countText, pct, viewFn, cancelFn)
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
					st.importWarn = ""
					st.importJFSkipped = false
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
			if st.importWarn != "" {
				ui.Row().Key("imp-warn").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
					s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Icon(icAlertTriangle).Style(s.Width(15), s.Height(15), s.TextColor(p.warn), s.NoShrink(true))
					ui.Text(st.importWarn).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Grow(1))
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
				ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Disabled(busy).Children(func() { a.importStepSources(p, st, busy) })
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
					if d.LogoCount > 0 {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success))
							ui.Text(L.ImportDetectedLogos(d.LogoCount)).Style(s.FontSize(fontSmall), s.TextColor(p.success))
						})
					}
					if d.CategoryCount > 0 {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success))
							ui.Text(L.ImportDetectedCategories(d.CategoryCount)).Style(s.FontSize(fontSmall), s.TextColor(p.success))
						})
					} else {
						ui.Text(L.ImportDetectedCategories(0)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					}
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
			ui.Show(func() bool { return strings.TrimSpace(a.importPeachPath.Get()) != "" || a.importPeachDir != "" }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline), s.MarginTop(4))
				ui.Text(L.ImportPeachWhatToImport()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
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
								ui.Text(L.ImportWatchLaterList()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							})
							ui.TextInput(st.importWatchLater).Placeholder(L.FavListPlaceholder()).Key("imp-watch-later").Style(s.Width(220))
						})
					},
				)
			})
		})
	})

	// Optional collapsible Jellyfin section (collapses freely even after a URL is entered).
	jfOpen := st.importJellyfinOpen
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
						type jfHdrKey struct {
							rev     uint64
							url     string
							fp      string
							testing bool
							ok      bool
							err     string
							open    bool
						}
						ui.DynamicOn(func() jfHdrKey {
							mode := jellyfinAuthMode(st)
							u := strings.TrimSpace(a.importJFURL.Get())
							usr := a.importJFUser.Get()
							sec := a.jellyfinSecretGet(st)
							fp := jellyfinInputKey(mode, u, usr, sec)
							return jfHdrKey{
								rev:     a.rev.Get(),
								url:     u,
								fp:      fp,
								testing: st.importJFTesting,
								ok:      st.importJFStatus != nil && st.importJFTestedKey != "" && st.importJFTestedKey == fp,
								err:     st.importJFTestErr,
								open:    jfOpen,
							}
						}, func(k jfHdrKey) {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								switch {
								case k.testing:
									ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
								case k.ok:
									statusPill(p, "ok", L.ImportJellyfinConnected())
								case k.err != "" && (st.importJFTestedKey == "" || st.importJFTestedKey == k.fp):
									statusPill(p, "warn", L.ImportJellyfinFailed())
								case k.url != "":
									statusPill(p, "muted", L.ImportJellyfinUntested())
								default:
									scopeTag(p, L.SetupOptional())
								}
								ui.Icon(chev).Style(s.Width(15), s.Height(15), s.TextColor(p.muted))
							})
						})
					},
					a.act(func() { st.importJellyfinOpen = !st.importJellyfinOpen }),
				)
			},
		}
		if jfOpen {
			jfMode := jellyfinAuthMode(st)
			isAPIKey := jfMode == "apikey"
			switchAuthMode := func(next string) {
				if jellyfinAuthMode(st) == next {
					return
				}
				st.importJFAuthMode = next
				st.importJFTestSeq++
				st.importJFTesting = false
				st.importJFStatus = nil
				st.importJFTestErr = ""
				st.importJFTestedKey = ""
				st.importJFSessionToken = ""
				st.importJFSessionUserID = ""
				st.importJFSkipped = false
				st.importWarn = ""
				a.importErr = ""
				a.changed()
			}
			rows = append(rows, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), s.Background(p.pane)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
						ui.Text(L.ImportJellyfinAuthMode()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
						ui.Box().Style(s.Grow(1))
						segControl(p, "imp-jf-mode-seg", []segOpt{
							{key: "imp-jf-mode-pw", label: L.ImportJellyfinAuthPassword(), active: !isAPIKey, disabled: busy || st.importJFTesting, onClick: func() { switchAuthMode("password") }},
							{key: "imp-jf-mode-key", label: L.ImportJellyfinAuthAPIKey(), active: isAPIKey, disabled: busy || st.importJFTesting, onClick: func() { switchAuthMode("apikey") }},
						})
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(L.ImportJellyfinURL()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
						ui.TextInput(a.importJFURL).Placeholder("http://192.168.1.20:8096").OnSubmit(func() { a.testJellyfinConnection() }).Key("imp-jf-url").Style(s.Width(s.Fill))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						userLbl := L.ImportJellyfinUserNameOnly()
						if isAPIKey {
							userLbl = L.ImportJellyfinUsername()
						}
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(userLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
							ui.TextInput(a.importJFUser).Placeholder(userLbl).OnSubmit(func() { a.testJellyfinConnection() }).Key("imp-jf-user").Style(s.Width(s.Fill))
						})
						if isAPIKey {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(L.ImportJellyfinToken()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
								ui.TextInput(a.importJFToken).Placeholder(L.ImportJellyfinKeyHint()).Password(true).OnSubmit(func() { a.testJellyfinConnection() }).Key("imp-jf-tok").Style(s.Width(s.Fill))
							})
						} else {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(L.ImportJellyfinPassword()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
								ui.TextInput(st.importJFPass).Placeholder(L.ImportJellyfinKeyHint()).Password(true).OnSubmit(func() { a.testJellyfinConnection() }).Key("imp-jf-pass").Style(s.Width(s.Fill))
							})
						}
					})

					// Connection action row: Sign in / Test connection, Clear, Done (collapse).
					type jfActKey struct {
						rev     uint64
						mode    string
						hasAny  bool
						hasURL  bool
						testing bool
						busy    bool
					}
					ui.DynamicOn(func() jfActKey {
						u := strings.TrimSpace(a.importJFURL.Get())
						usr := strings.TrimSpace(a.importJFUser.Get())
						tok := strings.TrimSpace(a.importJFToken.Get())
						pw := st.importJFPass.Get()
						return jfActKey{
							rev:     a.rev.Get(),
							mode:    jfMode,
							hasAny:  u != "" || usr != "" || tok != "" || pw != "" || st.importJFStatus != nil || st.importJFTestErr != "",
							hasURL:  u != "",
							testing: st.importJFTesting,
							busy:    busy,
						}
					}, func(k jfActKey) {
						testLbl := L.ImportJellyfinSignInBtn()
						if k.mode == "apikey" {
							testLbl = L.ImportJellyfinTestBtn()
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							btn(p, btnOpts{
								key:      "imp-jf-test",
								icon:     icWifi,
								label:    testLbl,
								variant:  btnPrimary,
								small:    true,
								disabled: k.busy || k.testing || !k.hasURL,
								onClick:  func() { a.testJellyfinConnection() },
							})
							if k.hasAny {
								btn(p, btnOpts{
									key:      "imp-jf-clear",
									label:    L.ActionClear(),
									variant:  btnGhost,
									small:    true,
									disabled: k.busy || k.testing,
									onClick: a.act(func() {
										a.importJFURL.Set("")
										a.importJFUser.Set("")
										a.importJFToken.Set("")
										st.importJFPass.Set("")
										st.importJFTestSeq++
										st.importJFStatus = nil
										st.importJFTestErr = ""
										st.importJFTestedKey = ""
										st.importJFSessionToken = ""
										st.importJFSessionUserID = ""
										st.importJFSkipped = false
										st.importWarn = ""
										a.importErr = ""
										a.importPreview = nil
									}),
								})
							}
							ui.Box().Style(s.Grow(1))
							btn(p, btnOpts{
								key:     "imp-jf-done",
								icon:    icCheck,
								label:   L.PairDone(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { st.importJellyfinOpen = false }),
							})
						})
					})

					// Inline Jellyfin test feedback.
					curFP := jellyfinInputKey(jfMode, a.importJFURL.Peek(), a.importJFUser.Peek(), a.jellyfinSecretPeek(st))
					switch {
					case st.importJFTesting:
						ui.Row().Key("imp-jf-testing").Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
							ui.Text(L.ImportJellyfinTesting()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						})
					case st.importJFTestErr != "" && (st.importJFTestedKey == "" || st.importJFTestedKey == curFP):
						ui.Row().Key("imp-jf-err").Style(
							s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
							s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
							s.Align(s.Center), s.Gap(6),
						).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(14), s.Height(14), s.TextColor(p.warn), s.NoShrink(true))
							ui.Text(st.importJFTestErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Grow(1))
						})
					case st.importJFStatus != nil && st.importJFTestedKey == curFP:
						js := st.importJFStatus
						detail := L.ImportJellyfinConnectedDetail(js.ItemCount, js.FavoritesCount)
						msg := L.ImportJellyfinConnected() + " · " + detail
						if js.ServerName != "" {
							msg = L.ImportJellyfinConnected() + " · " + js.ServerName + " · " + detail
						}
						ui.Row().Key("imp-jf-ok").Style(
							s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
							s.Background(p.successBg), s.Align(s.Center), s.Gap(6),
						).Children(func() {
							ui.Icon(icCircleCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success), s.NoShrink(true))
							ui.Text(msg).Style(s.FontSize(fontSmall), s.TextColor(p.success), s.Grow(1))
						})
					}

					// Per-source Jellyfin import toggles (independent from Peach).
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline), s.MarginTop(4))
					ui.Text(L.ImportJellyfinWhatToImport()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
					insetList(p, false,
						func() {
							insetRow(p, nil, L.ImportFlagFavorite(), "", func() {
								toggleSwitch("imp-jf-sw-favs", st.importJFFavs.Peek(), busy, func(v bool) {
									st.importJFFavs.Set(v)
									a.changed()
								}).Label(L.ImportFlagFavorite())
							})
						},
						func() {
							insetRow(p, nil, L.ImportFieldProgress(), L.ImportFieldProgressDesc(), func() {
								toggleSwitch("imp-jf-sw-prog", st.importJFProg.Peek(), busy, func(v bool) {
									st.importJFProg.Set(v)
									a.changed()
								}).Label(L.ImportFieldProgress())
							})
						},
						func() {
							insetRow(p, nil, L.ImportFieldMetadata(), "", func() {
								toggleSwitch("imp-jf-sw-meta", st.importJFMeta.Peek(), busy, func(v bool) {
									st.importJFMeta.Set(v)
									a.changed()
								}).Label(L.ImportFieldMetadata())
							})
						},
						func() {
							insetRow(p, nil, L.ImportFieldJellyfinCovers(), "", func() {
								toggleSwitch("imp-jf-sw-covers", st.importJFCovers.Peek(), busy, func(v bool) {
									st.importJFCovers.Set(v)
									a.changed()
								}).Label(L.ImportFieldJellyfinCovers())
							})
						},
						func() {
							insetRow(p, nil, L.ImportFieldJellyfinEntities(), "", func() {
								toggleSwitch("imp-jf-sw-entities", st.importJFEntities.Peek(), busy, func(v bool) {
									st.importJFEntities.Set(v)
									a.changed()
								}).Label(L.ImportFieldJellyfinEntities())
							})
						},
					)
				})
			})
		}
		insetList(p, false, rows...)
	})

	// Optional collapsible folder mapping (collapses freely even after adding rows).
	mapOpen := st.importMappingsOpen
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
			ui.Text(L.ImportColJellyfin()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Width(176), s.NoShrink(true))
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
				ui.Text(jfText).Style(s.FontSize(12), s.TextColor(jfCol), s.Width(176), s.NoShrink(true))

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
// migrate.DiscoverPeach off the UI thread and updates manageOpsState,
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
		disc, err := migrate.DiscoverPeach(a.ctx, clean)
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

// testJellyfinConnection runs a read-only TestJellyfin probe (or username +
// password sign-in) off the UI thread for the current Jellyfin form fields and
// caches the resolved in-memory session token/UUID against the input
// fingerprint, discarding stale responses if the user edits or re-tests.
func (a *App) testJellyfinConnection() {
	st := a.getManageState()
	mode := jellyfinAuthMode(st)
	rawURL := strings.TrimSpace(a.importJFURL.Peek())
	rawUser := strings.TrimSpace(a.importJFUser.Peek())
	rawSecret := a.jellyfinSecretPeek(st)
	if rawURL == "" || rawUser == "" {
		st.importJFStatus = nil
		st.importJFSessionToken = ""
		st.importJFSessionUserID = ""
		st.importJFTestedKey = jellyfinInputKey(mode, rawURL, rawUser, rawSecret)
		if mode == "password" {
			st.importJFTestErr = L.ImportJellyfinNeedUser()
		} else {
			st.importJFTestErr = L.ImportJellyfinNeedFields()
		}
		a.changed()
		return
	}
	if a.node == nil {
		return
	}
	st.importJFTestSeq++
	seq := st.importJFTestSeq
	fp := jellyfinInputKey(mode, rawURL, rawUser, rawSecret)
	st.importJFTesting = true
	st.importJFStatus = nil
	st.importJFTestErr = ""
	st.importJFSessionToken = ""
	st.importJFSessionUserID = ""
	st.importJFTestedKey = fp
	a.changed()
	opts := migrate.JellyfinOptions{
		ServerURL: rawURL,
		UserID:    rawUser,
	}
	if mode == "password" {
		opts.Password = rawSecret
		opts.UsePassword = true
	} else {
		opts.Token = strings.TrimSpace(rawSecret)
	}
	a.async(func() {
		status, err := migrate.TestJellyfin(a.ctx, opts)
		a.later(func() {
			if st.importJFTestSeq != seq {
				return
			}
			st.importJFTesting = false
			if err != nil {
				st.importJFStatus = nil
				st.importJFSessionToken = ""
				st.importJFSessionUserID = ""
				st.importJFTestErr = formatMigrateErr(err)
				return
			}
			sCopy := status
			st.importJFStatus = &sCopy
			st.importJFSessionToken = status.AccessToken
			st.importJFSessionUserID = status.UserID
			st.importJFTestErr = ""
			st.importJFSkipped = false
			st.importWarn = ""
			a.importErr = ""
		})
	})
}

// buildMigrateRequest constructs a migrate.Request from the current wizard
// inputs, target library, independent per-source toggles, watch-later list
// name, and root mappings.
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
	peachOpts := migrate.SourceImportOptions{
		Metadata:  a.importMeta.Peek(),
		Covers:    st.importCovers.Peek(),
		Entities:  st.importEntities.Peek(),
		Favorites: a.importFavs.Peek(),
		Progress:  a.importProg.Peek(),
	}
	jfOpts := migrate.SourceImportOptions{
		Metadata:  st.importJFMeta.Peek(),
		Covers:    st.importJFCovers.Peek(),
		Entities:  st.importJFEntities.Peek(),
		Favorites: st.importJFFavs.Peek(),
		Progress:  st.importJFProg.Peek(),
	}
	jfMode := jellyfinAuthMode(st)
	jfURL := strings.TrimSpace(a.importJFURL.Peek())
	jfUser := strings.TrimSpace(a.importJFUser.Peek())
	jfSecret := a.jellyfinSecretPeek(st)
	req := migrate.Request{
		TargetLibraryID:    targetID,
		PeachDataPath:      peachDir,
		PeachDBPath:        peachDir,
		PeachProfileID:     st.importProfileID,
		WatchLaterListName: wl,
		JellyfinURL:        jfURL,
		JellyfinUserID:     jfUser,
		RootMappings:       mappings,
		ImportMetadata:     peachOpts.Metadata || jfOpts.Metadata,
		ImportCovers:       peachOpts.Covers || jfOpts.Covers,
		ImportEntities:     peachOpts.Entities || jfOpts.Entities,
		ImportFavorites:    peachOpts.Favorites || jfOpts.Favorites,
		ImportProgress:     peachOpts.Progress || jfOpts.Progress,
		PeachOptions:       &peachOpts,
		JellyfinOptions:    &jfOpts,
	}
	if jfURL != "" {
		curFP := jellyfinInputKey(jfMode, jfURL, jfUser, jfSecret)
		if curFP == st.importJFTestedKey && st.importJFStatus != nil && st.importJFSessionUserID != "" {
			req.JellyfinUserID = st.importJFSessionUserID
			if st.importJFSessionToken != "" {
				req.JellyfinToken = st.importJFSessionToken
			} else if jfMode == "apikey" {
				req.JellyfinToken = strings.TrimSpace(jfSecret)
			}
		} else if jfMode == "password" {
			req.JellyfinPassword = jfSecret
			req.JellyfinUsePassword = true
		} else {
			req.JellyfinToken = strings.TrimSpace(jfSecret)
		}
	}
	return req
}

// runImportPreview executes a read-only migration preview asynchronously and
// advances the wizard to Step 2 on success.
func (a *App) runImportPreview() {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	if st.importBusy || st.importApplying {
		return
	}
	req := a.buildMigrateRequest()
	if req.TargetLibraryID == "" || (req.PeachDataPath == "" && req.JellyfinURL == "") {
		return
	}
	hasEnabledField := (req.PeachDataPath != "" && (req.PeachOptions.Metadata || req.PeachOptions.Covers || req.PeachOptions.Entities || req.PeachOptions.Favorites || req.PeachOptions.Progress)) ||
		(req.JellyfinURL != "" && (req.JellyfinOptions.Metadata || req.JellyfinOptions.Covers || req.JellyfinOptions.Entities || req.JellyfinOptions.Favorites || req.JellyfinOptions.Progress))
	if !hasEnabledField {
		a.importErr = L.ImportNothingSelected()
		a.changed()
		return
	}
	st.importBusy = true
	st.importDoneNotice = ""
	st.importWarn = ""
	st.importJFSkipped = false
	a.importErr = ""
	a.changed()
	a.async(func() {
		rep, err := migrate.Preview(a.ctx, a.node.Store(), req)
		a.later(func() {
			st.importBusy = false
			if !reflect.DeepEqual(req, a.buildMigrateRequest()) {
				return
			}
			if err != nil {
				a.importErr = formatMigrateErr(err)
				return
			}
			a.importErr = ""
			r := rep
			a.importPreview = &r
			if rep.JellyfinSkipped {
				reason := formatMigrateErrCode(rep.JellyfinErrorCode)
				st.importJFSkipped = true
				st.importWarn = L.ImportJellyfinSkippedBanner(reason)
				st.importJFStatus = nil
				st.importJFSessionToken = ""
				st.importJFSessionUserID = ""
				st.importJFTestErr = reason
				st.importJFTestedKey = jellyfinInputKey(jellyfinAuthMode(st), a.importJFURL.Peek(), a.importJFUser.Peek(), a.jellyfinSecretPeek(st))
			}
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
	if st.importBusy || st.importApplying || a.importPreview == nil || a.importPreview.MatchedCount == 0 || a.importStep != 1 || st.importDoneNotice != "" {
		return
	}
	req := a.buildMigrateRequest()
	if req.TargetLibraryID == "" || (req.PeachDataPath == "" && req.JellyfinURL == "") {
		return
	}
	hasEnabledField := (req.PeachDataPath != "" && (req.PeachOptions.Metadata || req.PeachOptions.Covers || req.PeachOptions.Entities || req.PeachOptions.Favorites || req.PeachOptions.Progress)) ||
		(req.JellyfinURL != "" && (req.JellyfinOptions.Metadata || req.JellyfinOptions.Covers || req.JellyfinOptions.Entities || req.JellyfinOptions.Favorites || req.JellyfinOptions.Progress))
	if !hasEnabledField {
		a.importErr = L.ImportNothingSelected()
		a.changed()
		return
	}
	priorSkipped := st.importJFSkipped && req.PeachDataPath != ""
	priorWarn := st.importWarn
	if priorSkipped {
		// Apply strictly what Step 2 previewed without stalling on an
		// unreachable Jellyfin server or pulling unpreviewed Jellyfin items.
		req.JellyfinURL = ""
		req.JellyfinUserID = ""
		req.JellyfinToken = ""
		req.JellyfinPassword = ""
		req.JellyfinUsePassword = false
	}
	st.importBusy = true
	st.importApplying = true
	st.importDoneNotice = ""
	st.importWarn = ""
	a.importErr = ""
	a.changed()
	a.async(func() {
		rep, _, err := momo.ApplyMigration(a.node, a.ctx, req)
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
			if rep.JellyfinSkipped {
				st.importJFSkipped = true
				st.importWarn = L.ImportJellyfinSkippedApplyBanner(formatMigrateErrCode(rep.JellyfinErrorCode))
			} else if priorSkipped {
				st.importWarn = priorWarn
			}
			st.importDoneNotice = L.ImpBatchSummary(
				strconv.Itoa(rep.MatchedCount),
				strconv.Itoa(rep.ConflictCount),
				strconv.Itoa(rep.UnmatchedCount),
			)
			a.Refresh()
		})
	})
}
