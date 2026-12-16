package gui

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func (a *App) homePage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { brandMark(18) },
		title: L.NavHome(),
		sub:   L.HomeSubtitle(a.status.GlobalWorks, a.status.LibraryCount),
		badge: func() { a.pill(L.StatusIndexReady(), p.success, p.successBg) },
		actions: func() {
			ui.Button(L.ActionOpenSettings()).Key("home-set").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(a.act(func() { a.settingsOpen = true }))
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(20)).Children(func() {
			// 4 stat tiles matching design/Home.html.
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				a.statTile(L.StatGlobalCatalog(), strconv.Itoa(a.status.GlobalWorks), L.StatLocalWorks(a.status.LocalWorks))
				peerSub := L.StatusRemoteOff()
				if a.status.RemoteAccessEnabled {
					peerSub = L.StatusRemoteOn()
				}
				a.statTile(L.StatPeerNodes(), L.StatPeersSummary(a.status.OnlinePeers, a.status.TotalPeers), peerSub)
				a.statTile(L.StatLibraries(), strconv.Itoa(a.status.LibraryCount), L.StatLibrariesSub())
				a.statTile(L.StatReviewQueue(), strconv.Itoa(a.status.ReviewPending), L.StatReviewPending(a.status.ReviewPending))
			})

			if len(a.catalogPage.Items) == 0 {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(28), s.Radius(radiusCard),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
				).Children(func() {
					ui.Text(L.HomeEmptyTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(L.HomeEmptyBody()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
				})
				return
			}

			ui.Text(L.HomeRecentlyAdded()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
				for i, item := range a.catalogPage.Items {
					if i >= 6 {
						break
					}
					a.workCard("home-w-"+strconv.Itoa(i), item, i)
				}
			})
		})
	})
}

func (a *App) statTile(label, value, sub string) {
	p := a.pal()
	ui.Column().Style(
		s.Grow(1), s.MinWidth(0), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(4),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		ui.Text(value).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(p.text))
		ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
	})
}

func (a *App) pill(text string, fg, bg s.Color) {
	ui.Row().Style(s.Padding(3, 8), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Gap(5)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(fg))
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
	})
}

func (a *App) libraryPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavLibrary(),
		sub:   strconv.Itoa(a.catalogPage.Total),
		actions: func() {
			a.scopePill("sc-all", "all", L.ScopeAll())
			a.scopePill("sc-loc", "local", L.ScopeLocal())
			a.scopePill("sc-rem", "remote", L.ScopeRemote())
			modeLbl := L.ViewList()
			if !a.libraryGrid {
				modeLbl = L.ViewGrid()
			}
			ui.Button(modeLbl).Key("lib-view-toggle").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(a.act(func() { a.libraryGrid = !a.libraryGrid }))
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.searchInput).Placeholder(L.SearchPlaceholder()).OnSubmit(func() {
				a.Refresh()
			}).Key("lib-search").Style(s.Grow(1))
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			if len(a.catalogPage.Items) == 0 {
				ui.Text(L.LibraryEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted), s.Padding(12))
				return
			}
			if a.libraryGrid {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
					for i, it := range a.catalogPage.Items {
						a.workCard("lib-card-"+strconv.Itoa(i), it, i)
					}
				})
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for i, it := range a.catalogPage.Items {
					a.workListRow("lib-row-"+strconv.Itoa(i), it)
				}
			})
		})
	})
}

func (a *App) scopePill(key, scope, label string) {
	p := a.pal()
	bg, fg := p.subtle, p.text
	if a.libraryScope == scope {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(4, 10), s.Radius(999), s.Background(bg), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
	}).OnClick(func() {
		a.libraryScope = scope
		a.changed()
		a.Refresh()
	})
}

func (a *App) displayTitle(raw string) string {
	if a.prefs.PrivacyBlur {
		return L.PrivacyHiddenTitle()
	}
	return raw
}

func (a *App) workCard(key string, it core.CatalogSummary, idx int) {
	p := a.pal()
	tone := posterPalettes[idx%len(posterPalettes)]
	if a.prefs.PrivacyBlur {
		tone = p.subtle
	}
	code := it.Code
	if code == "" {
		code = "LOCAL"
	}
	ui.ButtonBase().Key(key).Label(code).Style(
		s.Width(176), s.Padding(10), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill), s.Height(104), s.Radius(8),
				s.Background(tone), s.Padding(8), s.Align(s.End), s.Justify(s.End),
			).Children(func() {
				if !a.prefs.PrivacyBlur {
					ui.Text(code).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")))
				}
			})
			ui.Text(code).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accentText))
			ui.Text(a.displayTitle(it.Title)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text))
			ui.Text(L.EditionsCount(it.EditionCount)).Style(s.FontSize(11), s.TextColor(p.muted))
		})
	}).OnClick(func() { a.openWork(it.MediaID) })
}

func (a *App) workListRow(key string, it core.CatalogSummary) {
	p := a.pal()
	ui.ButtonBase().Key(key).Label(it.Code).Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(it.Code).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.accentText), s.Width(110))
			ui.Text(a.displayTitle(it.Title)).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
			ui.Text(L.EditionsCount(it.EditionCount)).Style(s.FontSize(12), s.TextColor(p.muted))
		})
	}).OnClick(func() { a.openWork(it.MediaID) })
}

func (a *App) workDetailPage() {
	p := a.pal()
	d := a.workDetail
	title := L.NavLibrary()
	if d != nil {
		title = d.Work.Code
		if title == "" {
			title = a.displayTitle(d.Work.Title)
		}
	}
	a.paneHeader(paneHead{
		title: title,
		actions: func() {
			ui.Button(L.ActionBack()).Key("wd-back").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(a.act(func() { a.page = pageLibrary }))
		},
	})
	if d == nil {
		return
	}

	titleLocked := false
	for _, f := range d.LockedFields {
		if f == "title" {
			titleLocked = true
		}
	}

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(18)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
					ui.Text(a.displayTitle(d.Work.Title)).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
					if titleLocked {
						a.pill(L.WorkDetailLocked(), p.warn, p.warnBg)
					}
				})
				lockLbl := L.ActionLockTitle()
				if titleLocked {
					lockLbl = L.ActionUnlockTitle()
				}
				ui.Button(lockLbl).Key("wd-lock").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(func() {
					mid := d.Work.MediaID
					next := !titleLocked
					a.async(func() { _ = a.node.SetFieldLock(a.ctx, mid, "title", next) })
				})
				favLbl := L.ActionFavorite()
				if d.Favorite.Favored {
					favLbl = L.ActionUnfavorite()
				}
				ui.Button(favLbl).Key("wd-fav").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(func() {
					mid := d.Work.MediaID
					next := !d.Favorite.Favored
					a.async(func() { _, _ = a.node.SetFavorite(a.ctx, mid, next, d.Favorite.Rating, d.Favorite.Note) })
				})
				ui.Button(L.ActionPlay()).Key("wd-play").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
				).OnClick(func() {
					ed := a.selectedEd
					if ed == "" && len(d.Editions) > 0 {
						ed = d.Editions[0].Edition.EditionID
					}
					a.openPlayer(d.Work.MediaID, ed)
				})
			})

			// Separate Editions section (never merging timelines blindly).
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(L.WorkDetailEditions()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.WorkDetailEditionHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				for i, ed := range d.Editions {
					edID := ed.Edition.EditionID
					selected := edID == a.selectedEd
					bg, border := p.subtle, p.border
					if selected {
						bg, border = p.tint, p.tintBorder
					}
					progText := L.WorkDetailNoProgress()
					if ed.Progress.PositionMs > 0 {
						progText = fmt.Sprintf("%d min / %d min", ed.Progress.PositionMs/60000, max(ed.Edition.DurationMs/60000, 1))
					}
					ui.ButtonBase().Key("wd-ed-"+strconv.Itoa(i)).Label(ed.Edition.Label).Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(ed.Edition.Label).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							ui.Text(fmt.Sprintf("%d min", ed.Edition.DurationMs/60000)).Style(s.FontSize(12), s.TextColor(p.muted))
							ui.Text(progText).Style(s.FontSize(12), s.TextColor(p.accentText))
						})
					}).OnClick(a.act(func() { a.selectedEd = edID }))
				}
			})

			// Media Files section (human-friendly specs only, zero raw FileIDs).
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(L.WorkDetailFiles()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				for _, f := range d.Files {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
					).Children(func() {
						ui.Text(f.VideoCodec).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Width(64))
						ui.Text(f.Container).Style(s.FontSize(13), s.TextColor(p.muted), s.Width(64))
						ui.Text(fmt.Sprintf("%dx%d", f.Width, f.Height)).Style(s.FontSize(13), s.TextColor(p.muted))
					})
				}
			})
		})
	})
}

func (a *App) playerPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icPlay).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.PlayerTitle(),
		sub:   L.PlayerSubtitle(),
		actions: func() {
			ui.Button(L.ActionPopOutPlayer()).Key("pl-popout").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() { a.popOutPlayer() })
		},
	})
	a.playerSurface(false)
}

func (a *App) detachedPlayerView() {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Align(s.Center),
		).Children(func() {
			ui.Text(L.PlayerTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			ui.Button(L.ActionDockPlayer()).Key("pl-dock").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() { a.dockPlayer() })
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
		a.playerSurface(true)
	})
}

func (a *App) playerSurface(detached bool) {
	p := a.pal()
	ui.Column().Style(
		s.Grow(1), s.Width(s.Fill), s.Padding(24),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
	).Children(func() {
		ui.Icon(icPlay).Style(s.Width(40), s.Height(40), s.TextColor(p.accentText))
		ui.Text(L.PlayerSubtitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
		if a.playerMediaID == "" {
			ui.Text(L.PlayerNoMedia()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
		}
		_ = detached
	})
}

func (a *App) favoritesPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHeart).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavFavorites(),
		sub:   strconv.Itoa(len(a.favorites)),
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
		if len(a.favorites) == 0 {
			ui.Text(L.FavoritesEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
			return
		}
		for i, fav := range a.favorites {
			mid := fav.MediaID
			ui.ButtonBase().Key("fav-"+strconv.Itoa(i)).Label(L.NavFavorites()).Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			).Children(func() {
				ui.Text(a.lookupTitle(mid)).Style(s.FontSize(14), s.TextColor(p.text))
			}).OnClick(func() { a.openWork(mid) })
		}
	})
}

func (a *App) historyPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHistory).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavHistory(),
		sub:   strconv.Itoa(len(a.history)),
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
		if len(a.history) == 0 {
			ui.Text(L.HistoryEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
			return
		}
		for _, h := range a.history {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
			).Children(func() {
				ui.Text(a.lookupTitle(h.MediaID)).Style(s.FontSize(14), s.TextColor(p.text), s.Grow(1))
				ui.Text(fmt.Sprintf("%d min", h.PositionMs/60000)).Style(s.FontSize(12), s.TextColor(p.muted))
			})
		}
	})
}

func (a *App) nodesPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icServer).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavNodes(),
		badge: func() { a.pill(L.StatusRemoteOff(), p.muted, p.subtle) },
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
			s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.success))
				ui.Text(a.machineName()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.StatusOnline()).Style(s.FontSize(fontSmall), s.TextColor(p.success))
			})
			ui.Text(L.NodesLocalCard()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
		})
	})
}

func (a *App) upcomingPage(ic *ui.SVG, title string) {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(ic).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: title,
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(28), s.Gap(10)).Children(func() {
		ui.Text(L.SectionUpcoming()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
		ui.Text(L.UpcomingDesc()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
	})
}

func (a *App) lookupTitle(mid identity.MediaID) string {
	for _, it := range a.catalogPage.Items {
		if it.MediaID == mid {
			return a.displayTitle(it.Title)
		}
	}
	return L.NavLibrary()
}
