package gui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// importPage renders the read-only, idempotent Peach + Jellyfin + Local
// migration view matching design/Import.html.
func (a *App) importPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icDownload).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.ImportTitle(),
		sub:   L.ImportSubtitle(),
		badge: func() { a.pill(L.ImportReadOnlyPill(), p.success, p.successBg) },
		actions: func() {
			ui.Button(L.ImportPreviewBtn()).Key("imp-preview").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.runImportPreview() })
			if a.importPreview != nil && a.importPreview.MatchedCount > 0 {
				ui.Button(L.ImportApplyBtn()).Key("imp-apply").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(func() { a.runImportApply() })
			}
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// Source connection & field options card.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.importPeachPath).Placeholder(L.ImportPeachPath()).Key("imp-peach").Style(s.Grow(1))
					ui.Button(L.ActionChooseFile()).Key("imp-peach-browse").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(7, 12),
						s.BorderWidth(1), s.BorderColor(p.border), s.NoShrink(true),
					).OnClick(func() {
						if a.window == nil {
							return
						}
						win := a.window
						cur := strings.TrimSpace(a.importPeachPath.Peek())
						a.async(func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Parent:      win,
								Title:       L.ActionChooseFile(),
								DefaultPath: cur,
								Filters:     []mygo.FileFilter{{Name: "SQLite", Extensions: []string{"db", "sqlite", "sqlite3"}}},
							})
							if err != nil || len(paths) == 0 {
								return
							}
							chosen := paths[0]
							a.later(func() { a.importPeachPath.Set(chosen) })
						})
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(a.importJFURL).Placeholder(L.ImportJellyfinURL()).Key("imp-jf-url").Style(s.Grow(2), s.MinWidth(0))
					ui.TextInput(a.importJFUser).Placeholder(L.ImportJellyfinUser()).Key("imp-jf-user").Style(s.Width(140))
					ui.TextInput(a.importJFToken).Placeholder(L.ImportJellyfinToken()).Key("imp-jf-tok").Style(s.Width(240))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true)).Children(func() {
					ui.Checkbox(a.importMeta, L.ImportFieldMetadata()).Key("imp-cb-meta")
					ui.Checkbox(a.importFavs, L.ImportFieldFavorites()).Key("imp-cb-favs")
					ui.Checkbox(a.importProg, L.ImportFieldProgress()).Key("imp-cb-prog")
				})

				// Root path mapping editor matching design/Import.html (wired into migrate.Request.RootMappings).
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(4)).Children(func() {
					ui.Text(L.ImportRootMappings()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
					for i, mp := range a.importMappings {
						idx := i
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(6, 10), s.Radius(radiusCtl),
							s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(8),
						).Children(func() {
							ui.Text(mp[0]+" → "+mp[1]).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1))
							a.iconBtn("imp-map-rm-"+strconv.Itoa(idx), icClose, L.HistRemove(), false, a.act(func() {
								a.importMappings = append(a.importMappings[:idx], a.importMappings[idx+1:]...)
							}))
						})
					}
					if a.importPreview != nil && len(a.importPreview.InferredMappings) > 0 {
						for src, dst := range a.importPreview.InferredMappings {
							ui.Text(L.ImpInferredPrefix()+src+" → "+dst).Style(s.FontSize(11.5), s.TextColor(p.accentText))
						}
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.importMapSrc).Placeholder(L.ImportSourceRoot()).Key("imp-map-src").Style(s.Grow(1))
						ui.TextInput(a.importMapDst).Placeholder(L.ImportLocalRoot()).Key("imp-map-dst").Style(s.Grow(1))
						ui.Button(L.ImportAddMapping()).Key("imp-map-add").Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 10),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(a.act(func() {
							src := strings.TrimSpace(a.importMapSrc.Peek())
							dst := strings.TrimSpace(a.importMapDst.Peek())
							if src != "" && dst != "" {
								a.importMappings = append(a.importMappings, [2]string{src, dst})
								a.importMapSrc.Set("")
								a.importMapDst.Set("")
							}
						}))
					})
				})

				ui.Text(L.ImportTimelineGuard()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				if a.importErr != "" {
					ui.Text(a.importErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
				}
			})

			// Preview stats & decision table.
			if rep := a.importPreview; rep != nil {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.statTile(L.ImportStatMatched(), strconv.Itoa(rep.MatchedCount), fmt.Sprintf("Peach %d · Jellyfin %d", rep.PeachCount, rep.JellyfinCount))
					a.statTile(L.ImportStatConflicts(), strconv.Itoa(rep.ConflictCount), L.ReviewTitle())
					a.statTile(L.ImportStatUnmatched(), strconv.Itoa(rep.UnmatchedCount), "—")
					a.statTile(L.ImportStatDuplicates(), strconv.Itoa(rep.DuplicateCount), L.ImportReadOnlyPill())
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, row := range rep.Rows {
						bg, border := p.subtle, p.border
						pillFg, pillBg := p.success, p.successBg
						if row.Decision == "hold_edition" {
							bg, border = p.warnBg, p.warn
							pillFg, pillBg = p.warn, p.warnBg
						} else if row.Decision == "unmapped_skip" {
							pillFg, pillBg = p.muted, p.pane
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Text(row.Code).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.accentText), s.Width(96))
							ui.Text(row.PeachSummary).Style(s.FontSize(12), s.TextColor(p.text), s.Width(130))
							ui.Text(row.JellyfinSummary).Style(s.FontSize(12), s.TextColor(p.text), s.Width(140))
							ui.Text(row.LocalSummary).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1))
							a.pill(row.Reason, pillFg, pillBg)
						})
					}
				})
			}

			// Recent batches.
			if len(a.importBatches) > 0 {
				ui.Text(L.ImportRecentBatches()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, b := range a.importBatches {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(12),
						).Children(func() {
							ui.Text(b.SourcesSummary).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							ui.Text(L.ImpBatchSummary(strconv.Itoa(b.MatchedCount), strconv.Itoa(b.ConflictCount), strconv.Itoa(b.UnmatchedCount))).Style(
								s.FontSize(12), s.TextColor(p.muted),
							)
						})
					}
				})
			}
		})
	})
}

func (a *App) buildMigrateRequest() migrate.Request {
	mappings := map[string]string{}
	for _, mp := range a.importMappings {
		if mp[0] != "" && mp[1] != "" {
			mappings[mp[0]] = mp[1]
		}
	}
	return migrate.Request{
		PeachDBPath:     a.importPeachPath.Peek(),
		JellyfinURL:     a.importJFURL.Peek(),
		JellyfinUserID:  a.importJFUser.Peek(),
		JellyfinToken:   a.importJFToken.Peek(),
		RootMappings:    mappings,
		ImportMetadata:  a.importMeta.Peek(),
		ImportFavorites: a.importFavs.Peek(),
		ImportProgress:  a.importProg.Peek(),
	}
}

func (a *App) runImportPreview() {
	if a.node == nil {
		return
	}
	req := a.buildMigrateRequest()
	a.async(func() {
		rep, err := a.node.PreviewMigration(a.ctx, req)
		a.later(func() {
			if err != nil {
				a.importErr = storage.RedactLog(err.Error())
				return
			}
			a.importErr = ""
			r := rep
			a.importPreview = &r
		})
	})
}

func (a *App) runImportApply() {
	if a.node == nil {
		return
	}
	req := a.buildMigrateRequest()
	a.async(func() {
		rep, _, err := a.node.ApplyMigration(a.ctx, req)
		a.later(func() {
			if err != nil {
				a.importErr = storage.RedactLog(err.Error())
				return
			}
			a.importErr = ""
			r := rep
			a.importPreview = &r
		})
	})
}
