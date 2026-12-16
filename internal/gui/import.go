package gui

import (
	"fmt"
	"strconv"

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
				ui.TextInput(a.importPeachPath).Placeholder(L.ImportPeachPath()).Key("imp-peach").Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(a.importJFURL).Placeholder(L.ImportJellyfinURL()).Key("imp-jf-url").Style(s.Grow(1))
					ui.TextInput(a.importJFUser).Placeholder(L.ImportJellyfinUser()).Key("imp-jf-user").Style(s.Width(160))
					ui.TextInput(a.importJFToken).Placeholder(L.ImportJellyfinToken()).Key("imp-jf-tok").Style(s.Width(200))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true)).Children(func() {
					ui.Checkbox(a.importMeta, L.ImportFieldMetadata()).Key("imp-cb-meta")
					ui.Checkbox(a.importFavs, L.ImportFieldFavorites()).Key("imp-cb-favs")
					ui.Checkbox(a.importProg, L.ImportFieldProgress()).Key("imp-cb-prog")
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
					a.statTile(L.ImportStatConflicts(), strconv.Itoa(rep.ConflictCount), "Review")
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
							ui.Text(fmt.Sprintf("%d matched · %d conflicts · %d unmatched", b.MatchedCount, b.ConflictCount, b.UnmatchedCount)).Style(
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
	return migrate.Request{
		PeachDBPath:     a.importPeachPath.Peek(),
		JellyfinURL:     a.importJFURL.Peek(),
		JellyfinUserID:  a.importJFUser.Peek(),
		JellyfinToken:   a.importJFToken.Peek(),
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
