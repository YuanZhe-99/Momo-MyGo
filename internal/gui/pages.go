package gui

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/fetch"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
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
			// 4 clickable stat tiles matching design/Home.html.
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				a.statTileBtn("home-st-cat", L.StatGlobalCatalog(), strconv.Itoa(a.status.GlobalWorks), L.StatLocalWorks(a.status.LocalWorks), a.act(func() { a.page = pageLibrary }))
				peerSub := L.StatusRemoteOff()
				if a.status.RemoteAccessEnabled {
					peerSub = L.StatusRemoteOn()
				}
				a.statTileBtn("home-st-nodes", L.StatPeerNodes(), L.StatPeersSummary(a.status.OnlinePeers, a.status.TotalPeers), peerSub, a.act(func() { a.page = pageNodes }))
				a.statTileBtn("home-st-libs", L.StatLibraries(), strconv.Itoa(a.status.LibraryCount), L.StatLibrariesSub(), a.act(func() { a.settingsOpen = true; a.settingsTab = settingsTabLibraries }))
				a.statTileBtn("home-st-rev", L.StatReviewQueue(), strconv.Itoa(a.status.ReviewPending), L.StatReviewPending(a.status.ReviewPending), a.act(func() { a.page = pageReview }))
			})

			// Actionable notice banners (Review pending / offline peers) matching design/Home.html.
			if a.status.ReviewPending > 0 {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(icInbox).Style(s.Width(16), s.Height(16), s.TextColor(p.warn), s.NoShrink(true))
					ui.Text(L.TrayReviewPending(strconv.Itoa(a.status.ReviewPending))).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					ui.Button(L.NavReview()).Key("home-go-review").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(a.act(func() { a.page = pageReview }))
				})
			}
			for i, pr := range a.peerOverview.Paired {
				if pr.Online {
					continue
				}
				peerName := pr.DisplayName
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(icServer).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
					ui.Text(peerName+" · "+L.BadgeOffline()).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
					ui.Button(L.NavNodes()).Key("home-off-peer-"+strconv.Itoa(i)).Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(a.act(func() { a.page = pageNodes }))
				})
				break
			}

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

			if len(a.continueW) > 0 && !a.prefs.Lock.HideHistoryHome {
				ui.Text(L.HomeContinueWatching()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
					for i, cw := range a.continueW {
						mid := cw.MediaID
						edID := cw.EditionID
						lbl := a.workLabels[mid]
						title := a.lookupTitle(mid)
						ui.ButtonBase().Key("home-cw-"+strconv.Itoa(i)).Label(title).Style(
							s.Width(260), s.Padding(8, 12), s.Radius(radiusCard),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Hover(s.Background(p.hover)),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
								a.deskMiniThumb(mid, lbl.Code, lbl.CoverAsset, 38, 52)
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
									sub := fmtDurationMs(cw.PositionMs)
									if lbl.Code != "" {
										sub = lbl.Code + " · " + sub
									}
									ui.Text(sub).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.accentText), s.SingleLine(true))
								})
								ui.Box().Style(
									s.Width(26), s.Height(26), s.Radius(13), s.NoShrink(true),
									s.Background(p.tint), s.Align(s.Center), s.Justify(s.Center),
								).Children(func() {
									ui.Icon(icPlayFilled).Style(s.Width(11), s.Height(11), s.TextColor(p.accentText))
								})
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

			// Libraries on this PC section matching design/Home.html.
			if len(a.libraries) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(L.StatLibraries()+" · "+a.machineName()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						ui.Button(L.NavOrganize()).Key("home-go-org").Style(
							s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
						).OnClick(a.act(func() { a.page = pageOrganize }))
					})
					for i, lib := range a.libraries {
						l := lib
						modeLbl := L.SetupModeIndex()
						if l.Mode == storage.ModeOrganize {
							modeLbl = L.NavOrganize()
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Icon(icFolder).Style(s.Width(16), s.Height(16), s.TextColor(p.accentText), s.NoShrink(true))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(l.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
								ui.Text(strings.Join(l.Roots, " · ")).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
							})
							a.pill(modeLbl, p.accentText, p.tint)
							if l.AutoFetch {
								a.pill(L.SettingsLibsAutoFetch(), p.success, p.successBg)
							}
							ui.Button(L.ActionScanNow()).Key("home-lib-scan-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
							).OnClick(func() { a.triggerScanAll() })
						})
					}
				})
			}
		})
	})
}

func (a *App) statTileBtn(key, label, value, sub string, onClick func()) {
	p := a.pal()
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Grow(1), s.MinWidth(0), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
		s.Hover(s.Background(p.hover)),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			ui.Text(value).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(p.text))
			ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})
	}).OnClick(onClick)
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
	ui.Row().Style(s.Padding(3, 8), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(fg), s.NoShrink(true))
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
}

func (a *App) libraryPage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavLibrary(),
		sub:   strconv.Itoa(a.catalogPage.Total),
		actions: func() {
			a.scopePill("sc-all", "all", "", L.ScopeAll())
			a.scopePill("sc-loc", "local", "", L.ScopeLocal())
			a.scopePill("sc-rem", "remote", "", L.ScopeRemote())
			for i, pr := range a.peerOverview.Paired {
				lbl := pr.DisplayName
				if pr.SyncedWorks > 0 {
					lbl = fmt.Sprintf("%s (%d)", pr.DisplayName, pr.SyncedWorks)
				}
				a.scopePill("sc-peer-"+strconv.Itoa(i), "all", pr.NodeID, lbl)
			}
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

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			a.deskSearchBar("lib-search", a.searchInput, L.SearchPlaceholder(), func() {
				a.libraryPageNum = 1
				a.Refresh()
			})
			a.facetChip("lib-flt-play", L.LibFilterPlayable(), a.libraryPlayableOnly, func() {
				a.libraryPlayableOnly = !a.libraryPlayableOnly
				a.libraryPageNum = 1
				a.changed()
				a.Refresh()
			})
			a.facetChip("lib-flt-av1", L.LibFilterAV1(), a.libraryAV1Only, func() {
				a.libraryAV1Only = !a.libraryAV1Only
				a.libraryPageNum = 1
				a.changed()
				a.Refresh()
			})
			if !a.libraryGrid && len(a.catalogPage.Items) > 0 {
				ui.Button(L.LibSelectAll()).Key("lib-sel-all").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
				).OnClick(a.act(func() {
					if a.librarySelected == nil {
						a.librarySelected = map[identity.MediaID]bool{}
					}
					for _, it := range a.catalogPage.Items {
						a.librarySelected[it.MediaID] = true
					}
				}))
			}
			if a.activeFilterLabel != "" {
				a.pill(a.activeFilterLabel, p.accentText, p.tint)
				ui.Button(L.ActionClearFilter()).Key("lib-clear-filter").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
				).OnClick(func() { a.clearLibraryFilter() })
			}
		})

		if a.libraryBulkNotice != "" {
			ui.Text(a.libraryBulkNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
		}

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

		// Multi-select bulk action bar matching design/LibraryList.html.
		if len(a.librarySelected) > 0 {
			ui.Row().Key("lib-bulkbar").Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.tintBorder),
				s.Align(s.Center), s.Gap(10), s.Wrap(true),
			).Children(func() {
				ui.Text(L.LibBulkSelected(strconv.Itoa(len(a.librarySelected)))).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.accentText), s.Grow(1))
				ui.Button(L.LibBulkFetch()).Key("lib-bulk-fetch").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(func() { a.runBulkFetch() })
				ui.Button(L.LibBulkBackup()).Key("lib-bulk-backup").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(a.act(func() {
					ids := make([]identity.MediaID, 0, len(a.librarySelected))
					for id := range a.librarySelected {
						ids = append(ids, id)
					}
					a.librarySelected = map[identity.MediaID]bool{}
					a.bkEditRuleID = ""
					a.bkMode = storage.BackupRuleBased
					a.bkManualIDs = ids
					a.backupFormOpen = true
					a.navigateTo(pageBackup)
				}))
				ui.Button(L.LibBulkClear()).Key("lib-bulk-clear").Style(
					s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
				).OnClick(a.act(func() { a.librarySelected = map[identity.MediaID]bool{} }))
			})
		}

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

func (a *App) scopePill(key, scope string, nodeID identity.NodeID, label string) {
	p := a.pal()
	active := a.libraryScope == scope && a.libraryNodeID == nodeID
	bg, fg := p.subtle, p.text
	if active {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(4, 10), s.Radius(999), s.Background(bg), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
	}).OnClick(func() {
		a.libraryScope = scope
		a.libraryNodeID = nodeID
		a.libraryPageNum = 1
		a.changed()
		a.Refresh()
	})
}

func (a *App) facetChip(key, label string, active bool, onClick func()) {
	p := a.pal()
	bg, fg, border := p.subtle, p.text, p.border
	if active {
		bg, fg, border = p.tint, p.accentText, p.tintBorder
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(5, 10), s.Radius(999), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
	}).OnClick(onClick)
}

func (a *App) runBulkFetch() {
	if a.node == nil || len(a.librarySelected) == 0 {
		return
	}
	var ids []identity.MediaID
	for id := range a.librarySelected {
		ids = append(ids, id)
	}
	var libID identity.LibraryID
	if len(a.libraries) > 0 {
		libID = a.libraries[0].LibraryID
	}
	a.librarySelected = map[identity.MediaID]bool{}
	a.libraryBulkNotice = L.LibFetchingCount(strconv.Itoa(len(ids)))
	a.changed()
	a.async(func() {
		updated := 0
		for _, mid := range ids {
			if rep, err := a.node.RunFetchWork(a.ctx, libID, mid, fetch.ModeFillMissing); err == nil && rep.UpdatedWorks > 0 {
				updated++
			}
		}
		a.later(func() {
			a.libraryBulkNotice = L.LibFetchedCount(strconv.Itoa(len(ids)), strconv.Itoa(updated))
			a.Refresh()
		})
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
	code := it.Code
	if code == "" {
		code = "LOCAL"
	}
	tone := m3PosterTone(code)
	ui.ButtonBase().Key(key).Label(code).Style(
		s.Width(178), s.Padding(8), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
		s.Hover(s.Background(p.hover)),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
			bmp := a.coverBitmapForWork(it.MediaID, it.CoverAsset)
			ui.Box().Style(
				s.Width(s.Fill), s.Height(112), s.Radius(8), s.Overflow(s.Clip),
				s.Background(tone.Alpha(0.24)), s.Justify(s.Center), s.Align(s.Center),
			).Children(func() {
				if bmp != nil && !a.prefs.PrivacyBlur {
					ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else if a.prefs.PrivacyBlur {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(icEyeOff).Style(s.Width(20), s.Height(20), s.TextColor(p.muted))
					})
				} else {
					ui.Box().Style(s.Position(s.Absolute), s.Top(-20), s.Right(-18), s.Width(72), s.Height(72), s.Radius(36), s.Background(tone.Alpha(0.28)))
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(-22), s.Left(-16), s.Width(64), s.Height(64), s.Radius(32), s.Background(tone.Alpha(0.20)))
					ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(tone))
						ui.Text(code).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(p.text), s.SingleLine(true))
					})
				}
				if it.HasAV1 {
					ui.Text("AV1").Style(
						s.Position(s.Absolute), s.Top(6), s.Left(6),
						s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")),
						s.Background(s.RGBA(12, 14, 20, 0.72)), s.Padding(1, 5), s.Radius(5),
					)
				}
				if it.Favored {
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(6), s.Right(6),
						s.Width(20), s.Height(20), s.Radius(10),
						s.Background(s.RGBA(12, 14, 20, 0.56)), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Icon(icHeartFilled).Style(s.Width(11), s.Height(11), s.TextColor(mobileFavRed))
					})
				}
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(code).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.accentText), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
					if it.LocalAvailable {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.success), s.NoShrink(true))
					}
					if it.OnlinePeerCount > 0 {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent), s.NoShrink(true))
					}
					if !it.LocalAvailable && it.OnlinePeerCount == 0 {
						a.pill(L.BadgeOffline(), p.warn, p.warnBg)
					}
				})
				ui.Text(a.displayTitle(it.Title)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
				sub := L.EditionsCount(it.EditionCount)
				if it.StudioName != "" && !a.prefs.PrivacyBlur {
					sub = it.StudioName + " · " + sub
				}
				ui.Text(sub).Style(s.FontSize(11), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
	}).OnClick(func() { a.openWork(it.MediaID) })
}

func (a *App) workListRow(key string, it core.CatalogSummary) {
	p := a.pal()
	checked := a.librarySelected[it.MediaID]
	bg, border := p.subtle, p.border
	if checked {
		bg, border = p.tint, p.tintBorder
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Gap(10),
	).Children(func() {
		// Selection checkbox for bulk bar matching design/LibraryList.html.
		cbBg, cbFg := p.pane, p.muted
		if checked {
			cbBg, cbFg = p.accent, p.onAccent
		}
		ui.ButtonBase().Key(key+"-chk").Label("Select "+it.Code).Style(
			s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
			s.Background(cbBg), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if checked {
				ui.Icon(icCheck).Style(s.Width(12), s.Height(12), s.TextColor(cbFg))
			}
		}).OnClick(a.act(func() {
			if a.librarySelected == nil {
				a.librarySelected = map[identity.MediaID]bool{}
			}
			if a.librarySelected[it.MediaID] {
				delete(a.librarySelected, it.MediaID)
			} else {
				a.librarySelected[it.MediaID] = true
			}
		}))

		ui.ButtonBase().Key(key).Label(it.Code).Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				a.deskMiniThumb(it.MediaID, it.Code, it.CoverAsset, 32, 44)
				ui.Text(it.Code).Style(s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.accentText), s.Width(104), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(a.displayTitle(it.Title)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
					if it.StudioName != "" && !a.prefs.PrivacyBlur {
						ui.Text(it.StudioName).Style(s.FontSize(11), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
				// Source dots + codec pill.
				ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
					if it.LocalAvailable {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(p.success))
					}
					if it.OnlinePeerCount > 0 {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(p.accent))
					}
					if !it.LocalAvailable && it.OnlinePeerCount == 0 {
						a.pill(L.BadgeOffline(), p.warn, p.warnBg)
					}
					if it.VideoCodec != "" {
						a.pill(strings.ToUpper(it.VideoCodec), p.muted, p.pane)
					}
				})
				if it.Rating > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
						ui.Icon(icStarFilled).Style(s.Width(12), s.Height(12), s.TextColor(mobileStarGold))
						ui.Text(strconv.Itoa(it.Rating)).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.text))
					})
				}
				ui.Text(L.EditionsCount(it.EditionCount)).Style(s.FontSize(12), s.TextColor(p.muted), s.NoShrink(true))
			})
		}).OnClick(func() { a.openWork(it.MediaID) })
	})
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
		lead:  func() { ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: title,
		badge: func() {
			if d != nil {
				ns := strings.ToLower(strings.TrimSpace(d.Work.Namespace))
				if ns != "" && ns != "std" && ns != "unknown" {
					a.pill(strings.ToUpper(ns), p.muted, p.subtle)
				}
			}
		},
		actions: func() {
			if d != nil {
				deskLabelBtn("wd-refresh-meta", icRefresh, L.WorkRefreshMeta(), p.subtle, p.text, p.border, func() {
					a.runWorkFetch(d, L.WorkRefreshMeta(), fetch.FetchOptions{
						Mode:          fetch.ModeFillMissing,
						DownloadMedia: true,
					})
				})
				fBg, fFg, fBrd := p.subtle, p.text, p.border
				if a.workDetailFetchOpen {
					fBg, fFg, fBrd = p.tint, p.accentText, p.tintBorder
				}
				deskLabelBtn("wd-fetch-opts", icSliders, L.WorkFetchOptions(), fBg, fFg, fBrd, a.act(func() {
					a.workDetailFetchOpen = !a.workDetailFetchOpen
				}))
			}
			deskLabelBtn("wd-back", icArrowLeft, L.ActionBack(), p.subtle, p.text, p.border, a.act(func() { a.page = pageLibrary }))
		},
	})
	if d == nil {
		return
	}

	lockedSet := map[string]bool{}
	for _, f := range d.LockedFields {
		lockedSet[f] = true
	}
	titleLocked := lockedSet["title"]
	keepOriginalLocked := lockedSet["optimizer_keep_original"]

	selectedEd := a.selectedEd
	var selectedEdDetail *core.EditionDetail
	if selectedEd == "" && len(d.Editions) > 0 {
		selectedEd = d.Editions[0].Edition.EditionID
	}
	for i := range d.Editions {
		if d.Editions[i].Edition.EditionID == selectedEd {
			selectedEdDetail = &d.Editions[i]
			break
		}
	}
	var edSources []resolver.Candidate
	for _, src := range a.workDetailSources {
		if selectedEd == "" || src.EditionID == "" || src.EditionID == selectedEd {
			edSources = append(edSources, src)
		}
	}
	playable := len(edSources) > 0
	var localPath string
	for _, f := range d.Files {
		if f.Available && (selectedEd == "" || f.EditionID == selectedEd) {
			playable = true
			if localPath == "" {
				localPath = f.RootPath + string(os.PathSeparator) + f.RelPath
			}
		}
	}

	playLabel := L.ActionPlay()
	if selectedEdDetail != nil {
		if selectedEdDetail.Progress.PositionMs > 0 && !selectedEdDetail.Progress.Completed {
			playLabel = fmt.Sprintf("%s %s · %s", L.HistResume(), selectedEdDetail.Edition.Label, fmtDurationMs(selectedEdDetail.Progress.PositionMs))
		} else if selectedEdDetail.Edition.Label != "" {
			playLabel = fmt.Sprintf("%s %s", L.ActionPlay(), selectedEdDetail.Edition.Label)
		}
	}

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(18)).Children(func() {
			// Hero section: cover poster + title, translated title, aliases, metadata, rating stars, and action toolbar.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(18)).Children(func() {
				a.deskMiniThumb(d.Work.MediaID, d.Work.Code, d.Work.CoverAsset, 128, 176)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
					ui.Text(a.displayTitle(d.Work.Title)).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
					if d.Work.TranslatedTitle != "" && d.Work.TranslatedTitle != d.Work.Title && !a.prefs.PrivacyBlur {
						ui.Text(d.Work.TranslatedTitle).Style(s.FontSize(14), s.TextColor(p.muted))
					}
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if titleLocked {
							a.pill(L.WorkDetailLocked(), p.warn, p.warnBg)
						}
						if keepOriginalLocked {
							a.pill(L.WorkKeepOriginalLocked(), p.success, p.successBg)
						}
						if !playable {
							a.pill(L.BadgeOffline(), p.warn, p.warnBg)
						}
						if d.Relations.StudioName != "" && !a.prefs.PrivacyBlur {
							ui.Text(L.WorkStudio()+": "+d.Relations.StudioName).Style(s.FontSize(12), s.TextColor(p.muted))
						}
						if d.Relations.SeriesName != "" && !a.prefs.PrivacyBlur {
							ui.Text(L.WorkSeries()+": "+d.Relations.SeriesName).Style(s.FontSize(12), s.TextColor(p.muted))
						}
						if d.Work.ReleaseDate != "" {
							ui.Text(d.Work.ReleaseDate).Style(s.FontSize(12), s.TextColor(p.muted))
						}
					})
					if aliases := displayCodeAliases(d.Work.Code, d.Work.RawCodes); len(aliases) > 0 && !a.prefs.PrivacyBlur {
						ui.Text(L.WorkAlsoKnownAs()+": "+strings.Join(aliases, ", ")).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}

					// 1-5 interactive SVG star rating controls.
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(L.WorkRating()).Style(s.FontSize(12), s.TextColor(p.muted), s.PaddingRight(4))
						for star := 1; star <= 5; star++ {
							val := star
							ic, fg := icStar, p.muted
							if d.Favorite.Rating >= val {
								ic, fg = icStarFilled, mobileStarGold
							}
							ui.ButtonBase().Key("wd-rate-"+strconv.Itoa(val)).Label(strconv.Itoa(val)).Style(
								s.Width(26), s.Height(26), s.Radius(6),
								s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)),
							).Children(func() {
								ui.Icon(ic).Style(s.Width(17), s.Height(17), s.TextColor(fg))
							}).OnClick(func() {
								mid := d.Work.MediaID
								favored := d.Favorite.Favored
								note := d.Favorite.Note
								a.async(func() { _, _ = a.node.SetFavorite(a.ctx, mid, favored, val, note) })
							})
						}
					})

					// Primary and secondary actions matching design/WorkDetail.html.
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.PaddingTop(4)).Children(func() {
						if playable {
							deskLabelBtn("wd-play", icPlayFilled, playLabel, p.accent, p.onAccent, s.Transparent, func() {
								a.openPlayer(d.Work.MediaID, selectedEd)
							})
						} else {
							ui.Box().Key("wd-play-disabled").Style(
								s.Height(30), s.Background(p.subtle), s.Radius(radiusCtl), s.Padding(0, 12),
								s.BorderWidth(1), s.BorderColor(p.border), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text(L.BadgeOffline()).Style(s.FontSize(13), s.TextColor(p.muted))
							})
						}
						if localPath != "" {
							lp := localPath
							deskLabelBtn("wd-ext-play", icExternal, L.PlayerExternal(), p.subtle, p.text, p.border, func() {
								_ = mygo.Shell.OpenPath(lp)
							})
						}
						favLbl, favIcon, favBg, favFg, favBorder := L.ActionFavorite(), icHeart, p.subtle, p.text, p.border
						if d.Favorite.Favored {
							favLbl, favIcon, favBg, favFg, favBorder = L.ActionUnfavorite(), icHeartFilled, mobileFavRed.Alpha(0.12), mobileFavRed, mobileFavRed.Alpha(0.35)
						}
						deskLabelBtn("wd-fav", favIcon, favLbl, favBg, favFg, favBorder, func() {
							mid := d.Work.MediaID
							next := !d.Favorite.Favored
							a.async(func() { _, _ = a.node.SetFavorite(a.ctx, mid, next, d.Favorite.Rating, d.Favorite.Note) })
						})
						deskLabelBtn("wd-add-list", icPlus, L.WorkAddToList(), p.subtle, p.text, p.border, a.act(func() {
							a.workDetailListPicker = !a.workDetailListPicker
						}))
						keepLbl, keepBg, keepFg, keepBorder := L.WorkKeepOriginal(), p.subtle, p.text, p.border
						if keepOriginalLocked {
							keepLbl, keepBg, keepFg, keepBorder = L.WorkKeepOriginalLocked(), p.successBg, p.success, p.border
						}
						deskLabelBtn("wd-keep-orig", icShield, keepLbl, keepBg, keepFg, keepBorder, func() {
							mid := d.Work.MediaID
							next := !keepOriginalLocked
							a.async(func() { _ = a.node.SetFieldLock(a.ctx, mid, "optimizer_keep_original", next) })
						})
						lockLbl, lockIcon := L.ActionLockTitle(), icLock
						if titleLocked {
							lockLbl, lockIcon = L.ActionUnlockTitle(), icUnlock
						}
						deskLabelBtn("wd-lock", lockIcon, lockLbl, p.subtle, p.text, p.border, func() {
							mid := d.Work.MediaID
							next := !titleLocked
							a.async(func() { _ = a.node.SetFieldLock(a.ctx, mid, "title", next) })
						})
						deskLabelBtn("wd-edit-toggle", icSliders, L.ActionEditMetadata(), p.subtle, p.text, p.border, a.act(func() {
							if !a.editingWork {
								a.populateEditForm(d)
							}
							a.editingWork = !a.editingWork
						}))
						deskLabelBtn("wd-export-nfo", icDownload, L.ActionExportNFO(), p.subtle, p.text, p.border, func() {
							a.triggerExportNFO(d.Work.MediaID, false)
						})
					})
				})
			})

			if a.workDetailNotice != "" {
				ui.Text(a.workDetailNotice).Style(s.FontSize(12.5), s.TextColor(p.accentText))
			}

			// Targeted metadata Fetch & single-provider retry drawer.
			if a.workDetailFetchOpen {
				ui.Column().Key("wd-fetch-drawer").Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Gap(10),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(L.WorkFetchOptions()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						ui.Button(L.SourcesFetchMissing()).Key("wd-ft-missing").Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(func() {
							a.runWorkFetch(d, L.SourcesFetchMissing(), fetch.FetchOptions{
								Mode:          fetch.ModeFillMissing,
								DownloadMedia: true,
							})
						})
						ui.Button(L.SourcesFullRefresh()).Key("wd-ft-full").Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
							s.BorderWidth(1), s.BorderColor(p.border),
						).OnClick(func() {
							a.runWorkFetch(d, L.SourcesFullRefresh(), fetch.FetchOptions{
								Mode:          fetch.ModeFullRefresh,
								DownloadMedia: true,
							})
						})
					})
					ui.Text(L.WorkFetchByField()).Style(s.FontSize(11.5), s.TextColor(p.muted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
						for _, field := range []string{"title", "studio", "series", "release_date", "performers", "tags", "synopsis", "cover"} {
							fName := field
							fLbl := workFieldLabel(fName)
							isLocked := lockedSet[fName]
							bg, fg, brd := p.pane, p.text, p.border
							if isLocked {
								bg, fg = p.subtle, p.muted
							}
							btn := ui.ButtonBase().Key("wd-ftf-"+fName).Label(fLbl).Style(
								s.Padding(3, 9), s.Radius(999), s.Background(bg),
								s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.Gap(4),
							).Children(func() {
								if isLocked {
									ui.Icon(icLock).Style(s.Width(10), s.Height(10), s.TextColor(fg), s.NoShrink(true))
								} else {
									ui.Icon(icRefresh).Style(s.Width(10), s.Height(10), s.TextColor(p.accentText), s.NoShrink(true))
								}
								ui.Text(fLbl).Style(s.FontSize(11.5), s.TextColor(fg))
							})
							if isLocked {
								btn.Disabled(true)
							} else {
								btn.OnClick(func() {
									a.runWorkFetch(d, fLbl, fetch.FetchOptions{
										Mode:          fetch.ModeFields,
										Fields:        []string{fName},
										DownloadMedia: true,
									})
								})
							}
						}
					})
					ui.Text(L.WorkRetryProvider()).Style(s.FontSize(11.5), s.TextColor(p.muted))
					enabledCount := 0
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
						for i, prov := range a.fetchProviders {
							if !prov.Enabled {
								continue
							}
							enabledCount++
							pid, pname := prov.ProviderID, prov.Name
							ui.Button(pname).Key("wd-ftp-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 9),
								s.BorderWidth(1), s.BorderColor(p.border), s.FontSize(11.5),
							).OnClick(func() {
								a.runWorkFetch(d, pname, fetch.FetchOptions{
									Mode:           fetch.ModeFillMissing,
									OnlyProviderID: pid,
									DownloadMedia:  true,
								})
							})
						}
					})
					if enabledCount == 0 {
						ui.Text(L.WorkNoEnabledSources()).Style(s.FontSize(11.5), s.TextColor(p.muted))
					}
				})
			}

			// Custom list assignment drawer when Add to list is toggled.
			if a.workDetailListPicker {
				ui.Column().Key("wd-list-picker").Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
				).Children(func() {
					ui.Text(L.FavTabLists()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
						for i, cl := range a.customLists {
							lid := cl.ListID
							member := a.workDetailCustomLists[lid]
							bg, fg, brd := p.pane, p.text, p.border
							if member {
								bg, fg, brd = p.tint, p.accentText, p.tintBorder
							}
							ui.ButtonBase().Key("wd-cl-"+strconv.Itoa(i)).Label(cl.Name).Style(
								s.Padding(4, 10), s.Radius(999), s.Background(bg),
								s.BorderWidth(1), s.BorderColor(brd),
							).Children(func() {
								ui.Text(cl.Name).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
							}).OnClick(func() {
								mid := d.Work.MediaID
								next := !member
								a.async(func() {
									_ = a.node.Store().SetCustomListItem(a.ctx, lid, mid, next)
									a.later(func() { a.Refresh() })
								})
							})
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.newListName).Placeholder(L.FavListPlaceholder()).Key("wd-new-list").Style(s.Grow(1))
						ui.Button(L.FavCreateList()).Key("wd-create-list").Style(
							s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
						).OnClick(func() {
							nm := strings.TrimSpace(a.newListName.Peek())
							if nm == "" {
								return
							}
							mid := d.Work.MediaID
							a.newListName.Set("")
							a.async(func() {
								if cl, err := a.node.Store().CreateCustomList(a.ctx, nm); err == nil {
									_ = a.node.Store().SetCustomListItem(a.ctx, cl.ListID, mid, true)
								}
								a.later(func() { a.Refresh() })
							})
						})
					})
				})
			}

			if a.nfoNotice != "" || a.nfoConflict {
				bannerBg, bannerBorder := p.subtle, p.border
				if a.nfoConflict {
					bannerBg, bannerBorder = p.warnBg, p.warnBorder
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(bannerBg), s.BorderWidth(1), s.BorderColor(bannerBorder),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					msg := a.nfoNotice
					if a.nfoConflict {
						msg = L.NFOExistsHint()
					}
					ui.Text(msg).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
					if a.nfoConflict {
						ui.Button(L.ActionOverwriteNFO()).Key("wd-overwrite-nfo").Style(
							s.Background(p.warn), s.TextColor(s.Hex("#FFFFFF")), s.Radius(radiusCtl), s.Padding(4, 10),
						).OnClick(func() { a.triggerExportNFO(d.Work.MediaID, true) })
					}
				})
			}

			// Inline metadata editor.
			if a.editingWork {
				a.workEditForm(d.Work.MediaID)
			}

			// Performers & Tags clickable facet chips + Synopsis.
			if len(d.Relations.Performers) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(L.WorkPerformers()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
					for i, perf := range d.Relations.Performers {
						id, name, av := perf.ID, perf.Name, perf.AvatarAsset
						ui.ButtonBase().Key("wd-perf-"+strconv.Itoa(i)).Label(name).Style(
							s.Padding(2, 9, 2, 3), s.Radius(999), s.Background(p.tint),
							s.Align(s.Center), s.Gap(5),
						).Children(func() {
							a.deskAvatarCircle(name, av, 20)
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
						if ed.Edition.DurationMs > 0 {
							progText = fmtDurationMs(ed.Progress.PositionMs) + " / " + fmtDurationMs(ed.Edition.DurationMs)
						} else {
							progText = fmtDurationMs(ed.Progress.PositionMs)
						}
					}
					ui.ButtonBase().Key("wd-ed-"+strconv.Itoa(i)).Label(ed.Edition.Label).Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(ed.Edition.Label).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							if ed.Edition.DurationMs > 0 {
								ui.Text(fmtDurationMs(ed.Edition.DurationMs)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted))
							}
							ui.Text(progText).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.accentText))
						})
					}).OnClick(a.act(func() { a.selectedEd = edID }))
				}
			})

			// Per-field lock toggles matching design/WorkDetail.html.
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(L.WorkFieldLocks()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					type lockField struct{ field, label string }
					lockFields := []lockField{
						{"title", L.WorkTitle()},
						{"studio", L.WorkStudio()},
						{"series", L.WorkSeries()},
						{"release_date", L.WorkReleaseDate()},
						{"performers", L.WorkPerformers()},
						{"tags", L.WorkTags()},
						{"synopsis", L.WorkSynopsis()},
						{"cover", L.WorkCover()},
					}
					for _, lf := range lockFields {
						fName := lf.field
						isLocked := lockedSet[fName]
						bg, fg, brd := p.subtle, p.muted, p.border
						ic := icUnlock
						if isLocked {
							bg, fg, brd = p.warnBg, p.warn, p.warnBorder
							ic = icLock
						}
						ui.ButtonBase().Key("wd-flock-"+fName).Label(lf.label).Style(
							s.Padding(3, 9), s.Radius(999), s.Background(bg),
							s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.Gap(5),
						).Children(func() {
							ui.Icon(ic).Style(s.Width(11), s.Height(11), s.TextColor(fg), s.NoShrink(true))
							ui.Text(lf.label).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(fg))
						}).OnClick(func() {
							mid := d.Work.MediaID
							next := !isLocked
							a.async(func() { _ = a.node.SetFieldLock(a.ctx, mid, fName, next) })
						})
					}
				})
			})

			// Unified Playback Sources & Copies section matching design/WorkDetail.html
			// (local + online peers + offline peers + verified backups + recovery originals).
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(L.WorkAllSources()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				for i, src := range edSources {
					cand := src
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10), s.Wrap(true),
					).Children(func() {
						dotCol := p.accent
						if cand.IsLocal {
							dotCol = p.success
						}
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
						ui.Text(formatSourceCandidateLabel(cand)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
						if i == 0 {
							a.pill(L.WorkBestSource(), p.success, p.successBg)
						}
						var specParts []string
						if cand.Width > 0 && cand.Height > 0 {
							specParts = append(specParts, fmt.Sprintf("%d×%d", cand.Width, cand.Height))
						}
						if cand.AudioCodec != "" {
							specParts = append(specParts, strings.ToUpper(cand.AudioCodec))
						}
						if !cand.IsLocal && cand.RTTMs > 0 {
							specParts = append(specParts, fmt.Sprintf("%d ms", cand.RTTMs))
						}
						if len(specParts) > 0 {
							ui.Text(strings.Join(specParts, " · ")).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1))
						} else {
							ui.Box().Style(s.Grow(1))
						}
						ui.Button(L.ActionPlay()).Key("wd-src-play-"+strconv.Itoa(i)).Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
						).OnClick(func() {
							a.openPlayer(d.Work.MediaID, cand.EditionID)
						})
					})
				}
				for _, offP := range a.workDetailOfflinePeers {
					meta := L.BadgeOffline()
					if !offP.LastSeenAt.IsZero() {
						meta += " · " + L.NodesLastSeen(relativeTimeLabel(offP.LastSeenAt))
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.muted), s.NoShrink(true))
						ui.Text(offP.DisplayName).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
						a.pill(meta, p.muted, p.pane)
					})
				}
				for _, bc := range a.backupCopies {
					if bc.MediaID != d.Work.MediaID {
						continue
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Icon(icArchive).Style(s.Width(15), s.Height(15), s.TextColor(p.success), s.NoShrink(true))
						ui.Text(L.WorkBackupCopy()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						if bc.SizeBytes > 0 {
							ui.Text(fmtBytes(bc.SizeBytes)).Style(s.FontSize(12), s.TextColor(p.muted))
						}
					})
				}
				for i, rec := range a.optRecoveries {
					if rec.MediaID != d.Work.MediaID {
						continue
					}
					recID := rec.RecoveryID
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Icon(icShield).Style(s.Width(15), s.Height(15), s.TextColor(p.warn), s.NoShrink(true))
						ui.Text(L.WorkRecoveryOriginal()+" · "+fmtBytes(rec.OrigBytes)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						ui.Button(L.OptRestore()).Key("wd-rec-restore-"+strconv.Itoa(i)).Style(
							s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
						).OnClick(func() {
							a.async(func() {
								if err := a.node.RestoreOptimizedOriginal(a.ctx, recID); err != nil {
									a.later(func() { a.workDetailNotice = err.Error() })
								} else {
									a.later(func() { a.workDetailNotice = L.OptRestoredNotice() })
								}
							})
						})
					})
				}
			})

			// Media Files section (human-friendly specs only, zero raw FileIDs).
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(L.WorkDetailFiles()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
				for _, f := range d.Files {
					codec := m3CodecLabel(f.VideoCodec)
					cont := strings.ToUpper(strings.TrimSpace(f.Container))
					if codec == "" {
						codec = cont
						cont = ""
					}
					var specs []string
					if cont != "" {
						specs = append(specs, cont)
					}
					if f.Width > 0 && f.Height > 0 {
						specs = append(specs, fmt.Sprintf("%d×%d", f.Width, f.Height))
					}
					if f.DurationMs > 0 {
						specs = append(specs, fmtDurationMs(f.DurationMs))
					}
					if f.SizeBytes > 0 {
						specs = append(specs, fmtBytes(f.SizeBytes))
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Icon(icFilm).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
						if codec != "" {
							ui.Text(codec).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.NoShrink(true))
						}
						if len(specs) > 0 {
							ui.Text(strings.Join(specs, " · ")).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Grow(1))
						} else {
							ui.Box().Style(s.Grow(1))
						}
						if !f.Available {
							a.pill(L.BadgeOffline(), p.warn, p.warnBg)
						}
					})
				}
			})
		})
	})
}

// workFieldLabel returns the localized display label for a canonical metadata
// field identifier used by field locks, targeted Fetch, and priority rules.
func workFieldLabel(field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "title":
		return L.WorkTitle()
	case "studio":
		return L.WorkStudio()
	case "series":
		return L.WorkSeries()
	case "release_date":
		return L.WorkReleaseDate()
	case "performers":
		return L.WorkPerformers()
	case "tags":
		return L.WorkTags()
	case "synopsis":
		return L.WorkSynopsis()
	case "cover":
		return L.WorkCover()
	default:
		return humanizeToken(field)
	}
}

// runWorkFetch runs a single-work metadata Fetch (fill missing, full refresh,
// targeted field subset, or single-provider retry) and reports the localized
// outcome in workDetailNotice.
func (a *App) runWorkFetch(d *core.WorkDetail, label string, opts fetch.FetchOptions) {
	if a.node == nil || d == nil {
		return
	}
	mid := d.Work.MediaID
	var libID identity.LibraryID
	if len(d.Files) > 0 {
		libID = d.Files[0].LibraryID
	} else if len(a.libraries) > 0 {
		libID = a.libraries[0].LibraryID
	}
	a.workDetailNotice = label + "…"
	a.changed()
	a.async(func() {
		rep, err := a.node.RunFetchWorkWithOptions(a.ctx, libID, mid, opts)
		a.later(func() {
			if err != nil {
				a.workDetailNotice = err.Error()
			} else {
				a.workDetailNotice = L.WorkRefreshDone(label, strconv.Itoa(rep.UpdatedWorks), strconv.Itoa(rep.ConflictsFound))
			}
			a.Refresh()
		})
	})
}

// deskAvatarCircle renders a circular performer avatar image (respecting
// PrivacyBlur) or a tinted initials badge matching design/WorkDetail.html.
func (a *App) deskAvatarCircle(name, avatarAsset string, size float32) {
	p := a.pal()
	tone := m3PosterTone(name)
	var bmp *ui.Bitmap
	if avatarAsset != "" && !a.prefs.PrivacyBlur {
		bmp = a.coverBitmapForWork("", avatarAsset)
	}
	ui.Box().Style(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Overflow(s.Clip),
		s.Background(tone), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		if bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			return
		}
		if a.prefs.PrivacyBlur {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.subtle))
			return
		}
		init := avatarInitials(name)
		fs := max(size*0.44, 9)
		ui.Text(init).Style(s.FontSize(fs), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")), s.SingleLine(true))
	})
}

func avatarInitials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "?"
	}
	r0 := []rune(parts[0])
	if len(parts) >= 2 {
		r1 := []rune(parts[1])
		return strings.ToUpper(string(r0[0]) + string(r1[0]))
	}
	if len(r0) >= 2 && r0[0] < 128 && r0[1] < 128 {
		return strings.ToUpper(string(r0[:2]))
	}
	return strings.ToUpper(string(r0[0]))
}

func (a *App) populateEditForm(d *core.WorkDetail) {
	a.editTitle.Set(d.Work.Title)
	a.editTranslatedTitle.Set(d.Work.TranslatedTitle)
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
		ui.TextInput(a.editTranslatedTitle).Placeholder(L.WorkTranslatedTitle()).Key("ed-tr-title").Style(s.Width(s.Fill))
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
					Title:           a.editTitle.Peek(),
					TranslatedTitle: a.editTranslatedTitle.Peek(),
					StudioName:      a.editStudio.Peek(),
					SeriesName:      a.editSeries.Peek(),
					ReleaseDate:     a.editDate.Peek(),
					Synopsis:        a.editSynopsis.Peek(),
					Performers:      splitCSV(a.editPerformers.Peek()),
					ReplacePerfs:    true,
					Tags:            splitCSV(a.editTags.Peek()),
					ReplaceTags:     true,
					LockEdited:      a.editLockFields.Peek(),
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
	hasFavBackup := false
	for _, r := range a.backupRules {
		if r.Enabled && r.Mode == storage.BackupFavorites {
			hasFavBackup = true
			break
		}
	}
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHeart).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavFavorites(),
		sub:   strconv.Itoa(len(a.favorites)),
		actions: func() {
			a.segButtons([]choiceOpt{
				{key: "fav-tab-all", label: L.FavTabAll(), active: a.favTab == 0, onClick: a.act(func() { a.favTab = 0 })},
				{key: "fav-tab-5", label: L.FavTabFiveStar(), active: a.favTab == 1, onClick: a.act(func() { a.favTab = 1 })},
				{key: "fav-tab-lists", label: L.FavTabLists(), active: a.favTab == 2, onClick: a.act(func() { a.favTab = 2 })},
			})
		},
	})
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(12)).Children(func() {
			if hasFavBackup {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.successBg), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(icArchive).Style(s.Width(15), s.Height(15), s.TextColor(p.success), s.NoShrink(true))
					ui.Text(L.FavBackupBanner()).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
					ui.Button(L.NavBackup()).Key("fav-go-backup").Style(
						s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(a.act(func() { a.page = pageBackup }))
				})
			}

			// Custom Lists tab matching design/Favorites.html.
			if a.favTab == 2 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.newListName).Placeholder(L.FavListPlaceholder()).Key("fav-new-list-in").Style(s.Grow(1))
					ui.Button(L.FavNewList()).Key("fav-new-list-btn").Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
					).OnClick(func() {
						nm := strings.TrimSpace(a.newListName.Peek())
						if nm == "" {
							return
						}
						a.newListName.Set("")
						a.async(func() {
							_, _ = a.node.Store().CreateCustomList(a.ctx, nm)
							a.later(func() { a.Refresh() })
						})
					})
				})
				if len(a.customLists) == 0 {
					ui.Text(L.FavoritesEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
					return
				}
				for i, cl := range a.customLists {
					lid := cl.ListID
					mids := a.favListMembers[lid]
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
						s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(cl.Name).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
							a.pill(L.ExploreWorksCount(len(mids)), p.accentText, p.tint)
						})
						if len(mids) > 0 {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								for j, mid := range mids {
									m := mid
									ui.Button(a.lookupTitle(m)).Key(fmt.Sprintf("fav-cl-%d-%d", i, j)).Style(
										s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
										s.BorderWidth(1), s.BorderColor(p.border),
									).OnClick(func() { a.openWork(m) })
								}
							})
						}
					})
				}
				return
			}

			var items []storage.FavoriteRecord
			for _, f := range a.favorites {
				if a.favTab == 1 && f.Rating < 5 {
					continue
				}
				items = append(items, f)
			}
			if len(items) == 0 {
				ui.Text(L.FavoritesEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
				return
			}
			for i, fav := range items {
				mid := fav.MediaID
				rating := fav.Rating
				note := fav.Note
				lbl := a.workLabels[mid]
				title := a.lookupTitle(mid)
				ui.ButtonBase().Key("fav-"+strconv.Itoa(i)).Label(title).Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Hover(s.Background(p.hover)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						a.deskMiniThumb(mid, lbl.Code, lbl.CoverAsset, 40, 54)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
							if lbl.Code != "" {
								ui.Text(lbl.Code).Style(s.FontSize(11), s.TextColor(p.muted), s.SingleLine(true))
							}
							if note != "" && !a.prefs.PrivacyBlur {
								ui.Text(note).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
							}
						})
						if rating > 0 {
							ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
								for st := 1; st <= 5; st++ {
									ic, fg := icStar, p.border
									if st <= rating {
										ic, fg = icStarFilled, mobileStarGold
									}
									ui.Icon(ic).Style(s.Width(13), s.Height(13), s.TextColor(fg))
								}
							})
						}
					})
				}).OnClick(func() { a.openWork(mid) })
			}
		})
	})
}

func (a *App) historyPage() {
	p := a.pal()
	cwByEd := map[identity.EditionID]storage.EditionProgress{}
	for _, c := range a.continueW {
		cwByEd[c.EditionID] = c
	}
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHistory).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavHistory(),
		sub:   strconv.Itoa(len(a.history)),
		actions: func() {
			a.segButtons([]choiceOpt{
				{key: "hist-f-all", label: L.HistFilterAll(), active: a.histFilter == "", onClick: a.act(func() { a.histFilter = "" })},
				{key: "hist-f-prog", label: L.HistFilterInProgress(), active: a.histFilter == "in_progress", onClick: a.act(func() { a.histFilter = "in_progress" })},
				{key: "hist-f-done", label: L.HistFilterCompleted(), active: a.histFilter == "completed", onClick: a.act(func() { a.histFilter = "completed" })},
			})
			ui.Button(L.HistPrivacyRules()).Key("hist-priv").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(a.act(func() { a.settingsOpen = true; a.settingsTab = settingsTabPrivacy }))
			if len(a.history) > 0 {
				ui.Button(L.HistClearAll()).Key("hist-clear-all").Style(
					s.Background(p.warnBg), s.TextColor(p.warn), s.Radius(radiusCtl), s.Padding(4, 10),
				).OnClick(func() {
					a.async(func() {
						_ = a.node.Store().ClearWatchHistory(a.ctx)
						a.later(func() { a.Refresh() })
					})
				})
			}
		},
	})
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
			now := time.Now()
			todayY, todayM, todayD := now.Date()
			yestY, yestM, yestD := now.AddDate(0, 0, -1).Date()
			lastBucket := ""
			shown := 0
			for i, h := range a.history {
				prog, hasProg := cwByEd[h.EditionID]
				isCompleted := hasProg && prog.Completed
				if a.histFilter == "in_progress" && isCompleted {
					continue
				}
				if a.histFilter == "completed" && !isCompleted {
					continue
				}
				shown++
				hy, hm, hd := h.PlayedAt.Local().Date()
				bucket := L.HistEarlier()
				if hy == todayY && hm == todayM && hd == todayD {
					bucket = L.HistToday()
				} else if hy == yestY && hm == yestM && hd == yestD {
					bucket = L.HistYesterday()
				}
				if bucket != lastBucket {
					lastBucket = bucket
					ui.Text(bucket).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.PaddingTop(4))
				}

				evID, mid, edID, posMs := h.EventID, h.MediaID, h.EditionID, h.PositionMs
				lbl := a.workLabels[mid]
				title := a.lookupTitle(mid)
				btnLbl := L.HistResume()
				if isCompleted {
					btnLbl = L.HistWatchAgain()
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(12),
				).Children(func() {
					ui.ButtonBase().Key("hist-"+strconv.Itoa(i)).Label(title).Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
							a.deskMiniThumb(mid, lbl.Code, lbl.CoverAsset, 36, 48)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
								meta := fmtDurationMs(posMs)
								if hasProg && prog.DurationMs > 0 {
									meta = fmtDurationMs(posMs) + " / " + fmtDurationMs(prog.DurationMs)
								}
								if lbl.Code != "" {
									meta = lbl.Code + " · " + meta
								}
								ui.Text(meta).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.SingleLine(true))
								if hasProg && prog.DurationMs > 0 {
									pct := float32(posMs) / float32(prog.DurationMs)
									if pct > 1 {
										pct = 1
									}
									ui.Box().Style(s.Width(180), s.Height(4), s.Radius(2), s.Background(p.border), s.Overflow(s.Clip)).Children(func() {
										ui.Box().Style(s.Width(180*pct), s.Height(4), s.Background(p.accent))
									})
								}
							})
						})
					}).OnClick(func() { a.openWorkEdition(mid, edID) })

					ui.Button(btnLbl).Key("hist-play-"+strconv.Itoa(i)).Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(4, 10),
					).OnClick(func() { a.openPlayer(mid, edID) })
					a.iconBtn("hist-rm-"+strconv.Itoa(i), icClose, L.HistRemove(), false, func() {
						a.async(func() {
							_ = a.node.Store().DeleteWatchHistoryEntry(a.ctx, evID)
							a.later(func() { a.Refresh() })
						})
					})
				})
			}
			if shown == 0 {
				ui.Text(L.HistoryEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
			}
		})
	})
}

func (a *App) deskMiniThumb(mid identity.MediaID, code, coverAsset string, w, h float32) {
	p := a.pal()
	bmp := a.coverBitmapForWork(mid, coverAsset)
	tone := m3PosterTone(code)
	radius := float32(6)
	if w >= 100 {
		radius = 10
	}
	ui.Box().Style(
		s.Width(w), s.Height(h), s.NoShrink(true), s.Radius(radius), s.Overflow(s.Clip),
		s.Background(tone.Alpha(0.24)), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		if bmp != nil && !a.prefs.PrivacyBlur {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			return
		}
		if a.prefs.PrivacyBlur {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.subtle), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icEyeOff).Style(s.Width(min(w*0.42, 24)), s.Height(min(w*0.42, 24)), s.TextColor(p.muted))
			})
			return
		}
		if w >= 100 {
			ui.Box().Style(s.Position(s.Absolute), s.Top(-20), s.Right(-20), s.Width(76), s.Height(76), s.Radius(38), s.Background(tone.Alpha(0.26)))
			ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(8)).Children(func() {
				ui.Icon(icFilm).Style(s.Width(22), s.Height(22), s.TextColor(tone))
				if code != "" {
					ui.Text(code).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(p.text), s.SingleLine(true))
				}
			})
			return
		}
		ui.Icon(icFilm).Style(s.Width(16), s.Height(16), s.TextColor(tone))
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
	if lbl, ok := a.workLabels[mid]; ok {
		if strings.TrimSpace(lbl.Title) != "" {
			return a.displayTitle(lbl.Title)
		}
		if strings.TrimSpace(lbl.Code) != "" {
			return lbl.Code
		}
	}
	for _, it := range a.catalogPage.Items {
		if it.MediaID == mid {
			if strings.TrimSpace(it.Title) != "" {
				return a.displayTitle(it.Title)
			}
			if strings.TrimSpace(it.Code) != "" {
				return it.Code
			}
		}
	}
	return L.NavLibrary()
}

// displayCodeAliases returns human-readable alternate catalog codes for a work,
// excluding exact duplicates of the canonical code and raw video filenames.
// Inputs: canonical code and rawCodes persisted from scanners or providers.
// Returns: deduplicated alternate code strings suitable for Work Detail display.
func displayCodeAliases(canonical string, rawCodes []string) []string {
	canon := strings.ToUpper(strings.TrimSpace(canonical))
	seen := map[string]bool{}
	var out []string
	for _, raw := range rawCodes {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		if strings.HasSuffix(low, ".mp4") || strings.HasSuffix(low, ".mkv") ||
			strings.HasSuffix(low, ".avi") || strings.HasSuffix(low, ".mov") ||
			strings.HasSuffix(low, ".m4v") || strings.HasSuffix(low, ".wmv") ||
			strings.HasSuffix(low, ".webm") || strings.HasSuffix(low, ".ts") ||
			strings.HasSuffix(low, ".flv") || strings.HasSuffix(low, ".iso") {
			continue
		}
		up := strings.ToUpper(c)
		if up == canon || seen[up] {
			continue
		}
		seen[up] = true
		out = append(out, c)
	}
	return out
}
