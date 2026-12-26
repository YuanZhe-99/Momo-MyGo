package gui

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// commandPaletteOverlay renders the Ctrl+K / Cmd+K global search & quick-action
// palette matching design/Search.html.
func (a *App) commandPaletteOverlay() {
	c := ui.Current()
	a.region(func() any {
		type key struct {
			open   bool
			q      string
			worksN int
			entsN  int
			accent string
			theme  string
			lang   string
			rev    uint64
		}
		if !a.paletteOpen {
			return key{open: false}
		}
		return key{
			open: true, q: strings.TrimSpace(a.paletteQuery.Get()),
			worksN: len(a.paletteWorks), entsN: len(a.paletteEntities),
			accent: a.prefs.Accent, theme: a.prefs.Theme,
			lang: a.effectiveLanguage(c), rev: a.rev.Get(),
		}
	}, func() {
		if !a.paletteOpen {
			return
		}
		p := a.pal()
		q := strings.TrimSpace(a.paletteQuery.Peek())
		ui.Box().Key("pal-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Padding(72, 24, 32, 24),
			s.Align(s.Center), s.Justify(s.Start),
		).Children(func() {
			ui.Column().Key("pal-card").Style(
				s.Width(640), s.MaxWidth(680), s.MaxHeight(540), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Search header bar.
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Grow(1), s.Height(36)).Children(func() {
						a.deskSearchBar("pal-input", a.paletteQuery, L.PalettePlaceholder(), func() {
							a.runPaletteSearch()
						})
					})
					scopeBadge := L.ScopeLocal()
					if a.status.OnlinePeers > 0 {
						scopeBadge = fmt.Sprintf("%s + %d", L.ScopeLocal(), a.status.OnlinePeers)
					}
					a.pill(scopeBadge, p.accentText, p.tint)
					a.iconBtn("pal-close", icClose, L.WindowClose(), false, a.act(func() { a.paletteOpen = false }))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

				// Scrollable results & quick actions.
				a.scrollViewScoped("pal-scroll", strings.TrimSpace(a.paletteQuery.Peek())).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(12)).Children(func() {
						// Works results.
						if len(a.paletteWorks) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Text(L.PaletteWorks()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted), s.PaddingLeft(6))
								for i, w := range a.paletteWorks {
									item := w
									code := strings.TrimSpace(item.Code)
									wKey := string(item.MediaID)
									if wKey == "" {
										wKey = strconv.Itoa(i)
									}
									btnLabel := code
									if btnLabel == "" {
										btnLabel = a.displayTitle(displayTitle(item.Title, "", L.NavLibrary()))
									}
									ui.ButtonBase().Key("pal-w-"+wKey).Label(btnLabel).Style(
										s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
										s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Gap(10),
									).Children(func() {
										ui.Icon(icFilm).Style(s.Width(15), s.Height(15), s.TextColor(p.accentText), s.NoShrink(true))
										if code != "" {
											ui.Text(code).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.accentText), s.NoShrink(true))
											ui.Text(a.displayTitle(item.Title)).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
										} else {
											primary := a.displayTitle(displayTitle(item.Title, "", L.NavLibrary()))
											ui.Text(primary).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
										}
										if item.StudioName != "" && !a.prefs.PrivacyBlur {
											ui.Text(item.StudioName).Style(s.FontSize(11.5), s.TextColor(p.muted), s.NoShrink(true))
										}
									}).OnClick(func() {
										a.paletteOpen = false
										a.openWork(item.MediaID)
									})
								}
							})
						}

						// Entity results.
						if len(a.paletteEntities) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Text(L.PaletteEntities()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted), s.PaddingLeft(6))
								for i, ent := range a.paletteEntities {
									e := ent
									eKey := e.Kind + "-" + e.ID
									if e.ID == "" {
										eKey = strconv.Itoa(i)
									}
									ui.ButtonBase().Key("pal-e-"+eKey).Label(e.Name).Style(
										s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
										s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Gap(10),
									).Children(func() {
										ui.Icon(icCompass).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
										ui.Text(e.Name).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.Grow(1))
										ui.Text(L.ExploreWorksCount(e.WorkCount)).Style(s.FontSize(11.5), s.TextColor(p.muted))
									}).OnClick(func() {
										a.paletteOpen = false
										a.filterLibraryByEntity(e.Kind, e.ID, e.Name)
									})
								}
							})
						}

						// Quick actions matching design/Search.html.
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.Text(L.PaletteQuickActions()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted), s.PaddingLeft(6))
							a.paletteActionRow("pal-act-scan", icRefresh, L.ActionScanNow(), "", func() {
								a.paletteOpen = false
								a.triggerScanAll()
							})
							a.paletteActionRow("pal-act-downloads", icDownload, L.DlTitle(), "", func() {
								a.paletteOpen = false
								a.navigateTo(pageDownloads)
							})
							a.paletteActionRow("pal-act-org", icFolderTree, L.NavOrganize(), "", func() {
								a.paletteOpen = false
								a.navigateTo(pageOrganize)
							})
							a.paletteActionRow("pal-act-dup", icCopy, L.NavDuplicates(), "", func() {
								a.paletteOpen = false
								a.navigateTo(pageDuplicates)
							})
							a.paletteActionRow("pal-act-pair", icQrCode, L.NodesPairDevice(), "", func() {
								a.paletteOpen = false
								a.pairOpen = true
								a.navigateTo(pageNodes)
							})
							a.paletteActionRow("pal-act-blur", icEyeOff, L.NavPrivacyBlur(), cmdShortcutForOS(runtime.GOOS, true, "B"), func() {
								a.paletteOpen = false
								a.togglePrivacy()
							})
							if a.prefs.Lock.Enabled {
								a.paletteActionRow("pal-act-lock", icLock, L.SettingsLockNow(), cmdShortcutForOS(runtime.GOOS, true, "L"), func() {
									a.paletteOpen = false
									a.LockNow()
								})
							}
							a.paletteActionRow("pal-act-set", icGear, L.NavSettings(), cmdShortcutForOS(runtime.GOOS, false, ","), a.act(func() {
								a.paletteOpen = false
								a.openSettingsSheet()
							}))
							if q != "" {
								a.paletteActionRow("pal-act-lib", icSearch, L.NavLibrary()+": "+q, "↵", func() {
									a.paletteOpen = false
									a.searchInput.Set(q)
									a.libraryPageNum = 1
									a.navigateTo(pageLibrary)
									a.Refresh()
								})
							}
						})
					})
				})
			})
		})
	})
}

// cmdShortcutForOS formats a primary-modifier shortcut label using macOS glyph
// notation on darwin and Ctrl+ notation on Windows and Linux.
func cmdShortcutForOS(goos string, shift bool, key string) string {
	if goos == "darwin" {
		if shift {
			return "⌘⇧" + key
		}
		return "⌘" + key
	}
	if shift {
		return "Ctrl+Shift+" + key
	}
	return "Ctrl+" + key
}

func (a *App) paletteActionRow(key string, ic *ui.SVG, label, shortcut string, onClick func()) {
	p := a.pal()
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
		s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Gap(10),
	).Children(func() {
		ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(s.FontSize(11), s.TextColor(p.muted))
		}
	}).OnClick(onClick)
}

func (a *App) runPaletteSearch() {
	if !a.canReadPage() {
		return
	}
	q := strings.TrimSpace(a.paletteQuery.Peek())
	if q == "" {
		a.paletteWorks = nil
		a.paletteEntities = nil
		a.changed()
		return
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	a.runRead(func() {
		page, err := a.node.SearchGlobalWorks(ctx, storage.WorkFilter{
			Query:    q,
			Page:     1,
			PageSize: 6,
		})
		var ents []storage.EntityItem
		for _, kind := range []string{storage.EntityPerformer, storage.EntityStudio, storage.EntityTag} {
			list, _, _ := a.node.ListEntities(ctx, kind, q, 3, 0)
			ents = append(ents, list...)
		}
		a.laterQuiet(func() {
			defer cancel()
			if err != nil || ctx.Err() != nil || strings.TrimSpace(a.paletteQuery.Peek()) != q {
				return
			}
			a.paletteWorks = page.Items
			a.paletteEntities = ents
			a.changed()
		})
	})
}
