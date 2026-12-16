package gui

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func (a *App) homePage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { brandMark(18) },
		title: L.NavHome(),
		sub:   L.HomeSubtitle(a.status.GlobalWorks, a.status.LibraryCount),
		badge: func() {
			if a.lastScan != nil {
				a.pill(L.ScanSummary(a.lastScan.ScannedFiles, a.lastScan.AddedWorks, a.lastScan.UpdatedWorks), p.success, p.successBg)
			} else {
				a.pill(L.StatusIndexReady(), p.success, p.successBg)
			}
		},
		actions: func() {
			scanLbl := L.ActionScanNow()
			if a.scanning {
				scanLbl = L.ActionScanning()
			}
			ui.Button(scanLbl).Key("home-scan").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() { a.triggerScanAll() })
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

			if len(a.continueW) > 0 {
				ui.Text(L.HomeContinueWatching()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
					for i, cw := range a.continueW {
						mid := cw.MediaID
						edID := cw.EditionID
						ui.ButtonBase().Key("home-cw-"+strconv.Itoa(i)).Label(a.lookupTitle(mid)).Style(
							s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(a.lookupTitle(mid)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
								ui.Text(fmt.Sprintf("%d min", cw.PositionMs/60000)).Style(s.FontSize(11), s.TextColor(p.accentText))
							})
						}).OnClick(func() { a.openWorkEdition(mid, edID) })
					}
				})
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
			scanLbl := L.ActionScanNow()
			if a.scanning {
				scanLbl = L.ActionScanning()
			}
			ui.Button(scanLbl).Key("lib-scan").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() { a.triggerScanAll() })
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
				a.libraryPageNum = 1
				a.Refresh()
			}).Key("lib-search").Style(s.Grow(1))
			if a.activeFilterLabel != "" {
				a.pill(a.activeFilterLabel, p.accentText, p.tint)
				ui.Button(L.ActionClearFilter()).Key("lib-clear-filter").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
				).OnClick(func() { a.clearLibraryFilter() })
			}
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

		if a.catalogPage.Size > 0 && a.catalogPage.Total > a.catalogPage.Size {
			totalPages := (a.catalogPage.Total + a.catalogPage.Size - 1) / a.catalogPage.Size
			cur := a.libraryPageNum
			if cur < 1 {
				cur = 1
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
				if cur > 1 {
					ui.Button(L.ActionPrevPage()).Key("lib-prev").Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(func() {
						a.libraryPageNum = cur - 1
						a.changed()
						a.Refresh()
					})
				}
				ui.Text(L.PageIndicator(cur, totalPages)).Style(s.FontSize(12), s.TextColor(p.muted))
				if cur < totalPages {
					ui.Button(L.ActionNextPage()).Key("lib-next").Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(func() {
						a.libraryPageNum = cur + 1
						a.changed()
						a.Refresh()
					})
				}
			})
		}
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
			if bmp := a.coverBitmapFor(it.CoverAsset); bmp != nil && !a.prefs.PrivacyBlur {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(104), s.Radius(8))
			} else {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(104), s.Radius(8),
					s.Background(tone), s.Padding(8), s.Align(s.End), s.Justify(s.End),
				).Children(func() {
					if !a.prefs.PrivacyBlur {
						ui.Text(code).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")))
					}
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(code).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accentText), s.Grow(1))
				if !it.LocalAvailable && it.OnlinePeerCount == 0 {
					a.pill(L.BadgeOffline(), p.warn, p.warnBg)
				}
			})
			ui.Text(a.displayTitle(it.Title)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text))
			sub := L.EditionsCount(it.EditionCount)
			if it.StudioName != "" && !a.prefs.PrivacyBlur {
				sub = it.StudioName + " · " + sub
			}
			ui.Text(sub).Style(s.FontSize(11), s.TextColor(p.muted))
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
			if !it.LocalAvailable && it.OnlinePeerCount == 0 {
				a.pill(L.BadgeOffline(), p.warn, p.warnBg)
			}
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

	selectedEd := a.selectedEd
	if selectedEd == "" && len(d.Editions) > 0 {
		selectedEd = d.Editions[0].Edition.EditionID
	}
	playable := false
	for _, f := range d.Files {
		if f.Available && (selectedEd == "" || f.EditionID == selectedEd) {
			playable = true
			break
		}
	}

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(18)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
					ui.Text(a.displayTitle(d.Work.Title)).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if titleLocked {
							a.pill(L.WorkDetailLocked(), p.warn, p.warnBg)
						}
						if !playable {
							a.pill(L.BadgeOffline(), p.warn, p.warnBg)
						}
						if d.Relations.StudioName != "" {
							ui.Text(L.WorkStudio()+": "+d.Relations.StudioName).Style(s.FontSize(12), s.TextColor(p.muted))
						}
						if d.Relations.SeriesName != "" {
							ui.Text(L.WorkSeries()+": "+d.Relations.SeriesName).Style(s.FontSize(12), s.TextColor(p.muted))
						}
						if d.Work.ReleaseDate != "" {
							ui.Text(d.Work.ReleaseDate).Style(s.FontSize(12), s.TextColor(p.muted))
						}
					})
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
				ui.Button(L.ActionEditMetadata()).Key("wd-edit-toggle").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(a.act(func() {
					if !a.editingWork {
						a.populateEditForm(d)
					}
					a.editingWork = !a.editingWork
				}))
				ui.Button(L.ActionExportNFO()).Key("wd-export-nfo").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(func() { a.triggerExportNFO(d.Work.MediaID, false) })

				if playable {
					ui.Button(L.ActionPlay()).Key("wd-play").Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
					).OnClick(func() {
						a.openPlayer(d.Work.MediaID, selectedEd)
					})
				} else {
					ui.Box().Key("wd-play-disabled").Style(
						s.Background(p.subtle), s.Radius(radiusCtl), s.Padding(6, 14),
						s.BorderWidth(1), s.BorderColor(p.border),
					).Children(func() {
						ui.Text(L.BadgeOffline()).Style(s.FontSize(13), s.TextColor(p.muted))
					})
				}
			})

			if a.nfoNotice != "" || a.nfoConflict {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					msg := a.nfoNotice
					if a.nfoConflict {
						msg = L.NFOExistsHint()
					}
					ui.Text(msg).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
					if a.nfoConflict {
						ui.Button(L.ActionOverwriteNFO()).Key("wd-overwrite-nfo").Style(
							s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(4, 10),
						).OnClick(func() { a.triggerExportNFO(d.Work.MediaID, true) })
					}
				})
			}

			// 1-5 star rating controls.
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(L.WorkRating()).Style(s.FontSize(12), s.TextColor(p.muted))
				for star := 1; star <= 5; star++ {
					val := star
					bg, fg := p.subtle, p.muted
					if d.Favorite.Rating >= val {
						bg, fg = p.tint, p.accentText
					}
					ui.ButtonBase().Key("wd-rate-"+strconv.Itoa(val)).Label(strconv.Itoa(val)).Style(
						s.Padding(3, 8), s.Radius(radiusCtl), s.Background(bg),
					).Children(func() {
						ui.Text("★"+strconv.Itoa(val)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(fg))
					}).OnClick(func() {
						mid := d.Work.MediaID
						favored := d.Favorite.Favored
						note := d.Favorite.Note
						a.async(func() { _, _ = a.node.SetFavorite(a.ctx, mid, favored, val, note) })
					})
				}
			})

			// Inline metadata editor.
			if a.editingWork {
				a.workEditForm(d.Work.MediaID)
			}

			// Performers & Tags clickable facet chips + Synopsis.
			if len(d.Relations.Performers) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(L.WorkPerformers()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
					for i, perf := range d.Relations.Performers {
						id, name := perf.ID, perf.Name
						ui.ButtonBase().Key("wd-perf-"+strconv.Itoa(i)).Label(name).Style(
							s.Padding(3, 9), s.Radius(999), s.Background(p.tint),
						).Children(func() {
							ui.Text(name).Style(s.FontSize(12), s.TextColor(p.accentText))
						}).OnClick(func() { a.filterLibraryByEntity(storage.EntityPerformer, id, name) })
					}
				})
			}
			if len(d.Relations.Tags) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(L.WorkTags()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
					for i, tg := range d.Relations.Tags {
						id, name := tg.ID, tg.Name
						ui.ButtonBase().Key("wd-tag-"+strconv.Itoa(i)).Label(name).Style(
							s.Padding(3, 9), s.Radius(999), s.Background(p.subtle),
							s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							ui.Text(name).Style(s.FontSize(12), s.TextColor(p.text))
						}).OnClick(func() { a.filterLibraryByEntity(storage.EntityTag, id, name) })
					}
				})
			}
			if d.Work.Synopsis != "" && !a.prefs.PrivacyBlur {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(L.WorkSynopsis()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(d.Work.Synopsis).Style(s.FontSize(fontBody), s.TextColor(p.muted))
				})
			}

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
						ui.Text(fmt.Sprintf("%dx%d", f.Width, f.Height)).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
						if !f.Available {
							a.pill(L.BadgeOffline(), p.warn, p.warnBg)
						}
					})
				}
			})
		})
	})
}

func (a *App) populateEditForm(d *core.WorkDetail) {
	a.editTitle.Set(d.Work.Title)
	a.editStudio.Set(d.Relations.StudioName)
	a.editSeries.Set(d.Relations.SeriesName)
	a.editDate.Set(d.Work.ReleaseDate)
	a.editSynopsis.Set(d.Work.Synopsis)
	perfs := make([]string, 0, len(d.Relations.Performers))
	for _, pr := range d.Relations.Performers {
		perfs = append(perfs, pr.Name)
	}
	a.editPerformers.Set(strings.Join(perfs, ", "))
	tags := make([]string, 0, len(d.Relations.Tags))
	for _, tg := range d.Relations.Tags {
		tags = append(tags, tg.Name)
	}
	a.editTags.Set(strings.Join(tags, ", "))
}

func (a *App) workEditForm(mid identity.MediaID) {
	p := a.pal()
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
	).Children(func() {
		ui.Text(L.ActionEditMetadata()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
		ui.TextInput(a.editTitle).Placeholder(L.NavLibrary()).Key("ed-title").Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.editStudio).Placeholder(L.WorkStudio()).Key("ed-studio").Style(s.Grow(1))
			ui.TextInput(a.editSeries).Placeholder(L.WorkSeries()).Key("ed-series").Style(s.Grow(1))
			ui.TextInput(a.editDate).Placeholder(L.WorkReleaseDate()).Key("ed-date").Style(s.Width(130))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.editPerformers).Placeholder(L.WorkPerformers()).Key("ed-perfs").Style(s.Grow(1))
			ui.TextInput(a.editTags).Placeholder(L.WorkTags()).Key("ed-tags").Style(s.Grow(1))
		})
		ui.TextInput(a.editSynopsis).Placeholder(L.WorkSynopsis()).Key("ed-synopsis").Style(s.Width(s.Fill))
		ui.Checkbox(a.editLockFields, L.WorkLockEdited()).Key("ed-lock-cb")
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(L.ActionSave()).Key("ed-save").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(func() {
				in := core.EditWorkInput{
					Title:        a.editTitle.Peek(),
					StudioName:   a.editStudio.Peek(),
					SeriesName:   a.editSeries.Peek(),
					ReleaseDate:  a.editDate.Peek(),
					Synopsis:     a.editSynopsis.Peek(),
					Performers:   splitCSV(a.editPerformers.Peek()),
					ReplacePerfs: true,
					Tags:         splitCSV(a.editTags.Peek()),
					ReplaceTags:  true,
					LockEdited:   a.editLockFields.Peek(),
				}
				a.editingWork = false
				a.changed()
				a.async(func() { _, _ = a.node.EditWorkMetadata(a.ctx, mid, in) })
			})
			ui.Button(L.ActionCancel()).Key("ed-cancel").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(a.act(func() { a.editingWork = false }))
		})
	})
}

func (a *App) triggerExportNFO(mid identity.MediaID, overwrite bool) {
	if a.node == nil {
		return
	}
	a.async(func() {
		_, err := a.node.ExportWorkNFO(a.ctx, mid, overwrite)
		a.later(func() {
			if err == nil {
				a.nfoConflict = false
				a.nfoNotice = L.NFOExported()
				return
			}
			if errors.Is(err, os.ErrExist) {
				a.nfoConflict = true
				a.nfoNotice = ""
				return
			}
			a.nfoConflict = false
			a.nfoNotice = err.Error()
		})
	})
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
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
