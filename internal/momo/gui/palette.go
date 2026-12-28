package gui

import (
	"fmt"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// paletteAction keeps each keyboard selection bound to the same visible destination.
type paletteAction struct {
	key, group, label, hint string
	icon                    *ui.SVG
	invoke                  func()
}

// paletteActions groups media, commands and pages. Privacy hides search previews entirely.
func (a *App) paletteActions(q string) []paletteAction {
	var out []paletteAction
	add := func(key, group, label, hint string, icon *ui.SVG, do func()) {
		out = append(out, paletteAction{key, group, label, hint, icon, do})
	}
	if !a.prefs.PrivacyBlur {
		for _, item := range a.paletteWorks {
			label := strings.TrimSpace(item.Code + "  " + item.Title)
			add("work-"+string(item.MediaID), L.PaletteWorks(), displayTitle(label, "", L.NavLibrary()), "", icFilm, func() { a.openWork(item.MediaID) })
		}
		for _, item := range a.paletteEntities {
			add("entity-"+item.Kind+"-"+item.ID, L.PaletteEntities(), item.Name, L.ExploreWorksCount(item.WorkCount), icCompass, func() { a.filterLibraryByEntity(item.Kind, item.ID, item.Name) })
		}
	}
	if q != "" {
		add("search", L.PaletteQuickActions(), L.NavLibrary()+" · "+q, "↵", icSearch, func() {
			a.pushRoute()
			a.searchInput.Set(q)
			a.libraryPageNum = 1
			a.showPage(pageLibrary)
			a.Refresh()
		})
	}
	if len(a.libraries) > 0 && !a.scanning {
		add("scan", L.PaletteQuickActions(), L.ActionScanNow(), "", icRefresh, a.triggerScanAll)
	}
	add("pair", L.PaletteQuickActions(), L.NodesPairDevice(), "", icQrCode, func() { a.navigateTo(pageNodes); a.openPairDialog() })
	label := L.NavPrivacyBlur()
	if a.prefs.PrivacyBlur {
		label = L.NavPrivacyShow()
	}
	add("blur", L.PaletteQuickActions(), label, cmdShortcutForOS(runtime.GOOS, true, "B"), icEyeOff, a.togglePrivacy)
	if a.prefs.Lock.Enabled {
		add("lock", L.PaletteQuickActions(), L.SettingsLockNow(), cmdShortcutForOS(runtime.GOOS, true, "L"), icLock, a.LockNow)
	}
	add("settings", L.PalettePages(), L.NavSettings(), cmdShortcutForOS(runtime.GOOS, false, ","), icGear, a.openSettingsSheet)
	add("downloads", L.PalettePages(), L.DlTitle(), "", icDownload, func() { a.navigateTo(pageDownloads) })
	add("organize", L.PalettePages(), L.NavOrganize(), "", icFolderTree, func() { a.navigateTo(pageOrganize) })
	add("duplicates", L.PalettePages(), L.NavDuplicates(), "", icCopy, func() { a.navigateTo(pageDuplicates) })
	return out
}

// commandPaletteOverlay keeps one focused input while results change below it.
func (a *App) commandPaletteOverlay() {
	a.region(func() any { return [2]any{a.paletteOpen, a.effectiveLanguage()} }, func() {
		if !a.paletteOpen {
			return
		}
		p := a.pal()
		close := a.act(func() { a.paletteOpen = false; a.nav.paletteKey = "" })
		selected := ui.NewSignal(0)
		var entries []paletteAction
		choose := func(i int) {
			if !a.paletteOpen || a.locked || i < 0 || i >= len(entries) {
				return
			}
			entry := entries[i]
			a.nav.paletteKey = entry.key
			a.paletteOpen = entry.key == "search" || strings.HasPrefix(entry.key, "work-") || strings.HasPrefix(entry.key, "entity-")
			entry.invoke()
			a.paletteOpen = false
			a.changed()
		}
		ui.Overlay(func() {
			ui.Box().Key("pal-scrim").Modal().OverlayShortcut(0, ui.KeyEscape, close).OverlayShortcut(ui.Alt, ui.KeyLeft, close).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Background(p.scrim), s.Padding(72, 24, 32, 24), s.Align(s.Center)).Children(func() {
				ui.Column().Key("pal-card").Role(ui.RoleDialog).Label(L.PalettePlaceholder()).Style(s.Width(s.Fill), s.MaxWidth(640), s.MaxHeight(540), s.Radius(radiusDlg), s.Overflow(s.Clip), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.TextInput(a.paletteQuery).Placeholder(L.PalettePlaceholder()).OnTextKey(func(k ui.TextKey) bool {
							if k.Mods != 0 || len(entries) == 0 {
								return false
							}
							switch k.Key {
							case ui.KeyUp:
								selected.Set((selected.Peek() + len(entries) - 1) % len(entries))
							case ui.KeyDown:
								selected.Set((selected.Peek() + 1) % len(entries))
							default:
								return false
							}
							return true
						}).OnSubmit(func() { choose(selected.Peek()) }).Key("pal-input").Label(L.PalettePlaceholder()).AutoFocus().Style(s.Grow(1), s.MinWidth(0)).OnChange(func() {
							selected.Set(0)
							a.paletteSearch++
							a.nav.paletteKey = ""
							a.paletteWorks = nil
							a.paletteEntities = nil
							a.changed()
						})
						forms.TextSlot(a.paletteQuery, 150*time.Millisecond, func(string) { a.runPaletteSearch() })
						scope := L.ScopeLocal()
						if a.status.OnlinePeers > 0 {
							scope = fmt.Sprintf("%s + %d", scope, a.status.OnlinePeers)
						}
						a.pill(scope, p.accentText, p.tint)
						a.iconBtn("pal-close", icClose, L.ActionCancel(), false, close)
					})
					ui.Divider()
					ui.Dynamic(func() {
						a.rev.Get()
						q := strings.TrimSpace(a.paletteQuery.Get())
						entries = a.paletteActions(q)
						a.scrollViewScoped("pal-scroll", q).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, 14), s.Gap(4)).Children(func() {
							group := ""
							for i, item := range entries {
								if item.key == a.nav.paletteKey {
									ui.AfterFrame(func() {
										if a.nav.paletteKey == item.key {
											selected.Set(i)
											a.nav.paletteKey = ""
										}
									})
								}
								if group != item.group {
									group = item.group
									forms.NavGroup(group)
								}
								active := func() bool { return selected.Get() == i }
								b := ui.ButtonBase().Key("pal-"+item.key).Label(item.label).Selected(active).Style(
									s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl), s.Hover(s.Background(p.hover)),
									s.Checked(s.Background(p.tint), s.TextColor(p.text)), s.When(active, s.Background(p.tint)),
									s.Align(s.Center), s.Gap(10),
								).OnClick(func() { choose(i) })
								b.Children(func() {
									ui.Icon(item.icon).Style(s.Size(15), s.TextColor(p.muted))
									ui.Text(item.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
									if item.hint != "" {
										ui.Text(item.hint).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
									}
								})
								ui.Watch(active, func(on, _ bool) {
									if on {
										b.ScrollIntoView(ui.ScrollIntoViewOptions{})
									}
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

// runPaletteSearch publishes only current, unlocked results.
func (a *App) runPaletteSearch() {
	a.paletteSearch++
	seq := a.paletteSearch
	if !a.canReadPage() || a.locked || a.prefs.PrivacyBlur || !a.paletteOpen {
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
			if err != nil || ctx.Err() != nil || seq != a.paletteSearch || a.locked || a.prefs.PrivacyBlur || !a.paletteOpen || strings.TrimSpace(a.paletteQuery.Peek()) != q {
				return
			}
			a.paletteWorks = page.Items
			a.paletteEntities = ents
			a.changed()
		})
	})
}
