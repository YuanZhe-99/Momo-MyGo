package gui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

type navShape struct {
	layout       string
	rail         bool
	accent       string
	theme        string
	lang         string
	pg           page
	remoteOn     bool
	onlinePeers  int
	totalPeers   int
	pending      int
	globalWorks  int
	favCount     int
	blur         bool
	settingsOpen bool
}

type paneHead struct {
	lead    func()
	title   string
	sub     string
	badge   func()
	actions func()
}

// view builds the root MyGo 1.0 window tree: either first-run setup or the
// navigation chrome + floating rounded pane, with Settings sheet layered above.
func (a *App) view() {
	c := ui.Current()
	c.Root().Style(
		s.Background(func() s.Color {
			if c.Vibrancy().Get() {
				return s.Transparent
			}
			return a.pal().base
		}),
		s.TextColor(a.pal().text),
		s.FontSize(fontBody),
	)

	// Global Ctrl+K / Cmd+K opens the Command Palette overlay (design/Search.html).
	ui.Shortcut(ui.Cmd, ui.KeyK, a.act(func() {
		a.paletteOpen = !a.paletteOpen
		if a.paletteOpen {
			a.runPaletteSearch()
		}
	}))
	// Global Ctrl+Shift+B / Cmd+Shift+B toggles privacy blur instantly.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyB, func() {
		a.togglePrivacy()
	})
	// Global Ctrl+Shift+L / Cmd+Shift+L locks the app immediately when enabled.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() {
		a.LockNow()
	})
	// Standard Cmd+, / Ctrl+, opens Settings; Escape closes active overlay.
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.act(func() {
		a.settingsOpen = !a.settingsOpen
	}))
	ui.Shortcut(0, ui.KeyEscape, a.act(func() {
		if a.paletteOpen {
			a.paletteOpen = false
		} else if a.pairOpen {
			a.pairOpen = false
		} else if a.settingsOpen {
			a.settingsOpen = false
		}
	}))

	a.region(func() any { return a.locked }, func() {
		if a.locked {
			a.lockWall()
			return
		}
		a.region(func() any { return a.showSetup() }, func() {
			if a.showSetup() {
				a.setupView()
				return
			}
			show(a, func() navShape {
				return navShape{
					layout:       a.prefs.NavLayout,
					rail:         a.prefs.SidebarRail,
					accent:       a.prefs.Accent,
					theme:        a.prefs.Theme,
					lang:         a.prefs.Language,
					pg:           a.page,
					remoteOn:     a.peerOverview.RemoteAccessEnabled,
					onlinePeers:  a.status.OnlinePeers,
					totalPeers:   len(a.peerOverview.Paired),
					pending:      a.status.ReviewPending,
					globalWorks:  a.status.GlobalWorks,
					favCount:     len(a.favorites),
					blur:         a.prefs.PrivacyBlur,
					settingsOpen: a.settingsOpen,
				}
			}, func(n navShape) {
				if n.layout == navTabs {
					ui.Column().Key("shell-top").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
						a.topBar()
						ui.Column().Key("main").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, paneMargin, paneMargin, paneMargin)).Children(a.pane)
					})
					return
				}
				ui.Row().Key("shell").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
					if n.rail {
						a.rail()
					} else {
						a.sidebar()
					}
					ui.Column().Key("main").Style(
						s.Grow(1), s.MinWidth(0), s.MinHeight(0),
						s.Padding(paneMargin, paneMargin, paneMargin, 0),
						s.PaddingTop(func() float32 { return paneTop(titleRoom()) }),
					).Children(a.pane)
				})
			})
		})

		a.settingsSheet()
		a.pairModalOverlay()
		a.commandPaletteOverlay()
	})
}

func (a *App) showSetup() bool {
	return a.addingLibrary || (len(a.libraries) == 0 && !a.prefs.SkippedSetup)
}

func (a *App) paneIsTitleBar() bool { return a.prefs.NavLayout != navTabs }

func (a *App) pane() {
	p := a.pal()
	ui.Column().Key("pane").Style(
		s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
		s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow),
	).Children(func() {
		type viewKey struct {
			pg      page
			accent  string
			privacy bool
			work    string
			ed      string
			scope   string
			grid    bool
			rev     uint64
		}
		ui.DynamicOn(func() viewKey {
			r := a.rev.Get()
			return viewKey{
				pg:      a.page,
				accent:  a.prefs.Accent,
				privacy: a.prefs.PrivacyBlur,
				work:    string(a.selectedWork),
				ed:      string(a.selectedEd),
				scope:   a.libraryScope,
				grid:    a.libraryGrid,
				rev:     r,
			}
		}, func(k viewKey) {
			switch k.pg {
			case pageLibrary:
				a.libraryPage()
			case pageWorkDetail:
				a.workDetailPage()
			case pageFavorites:
				a.favoritesPage()
			case pageHistory:
				a.historyPage()
			case pageNodes:
				a.nodesPage()
			case pagePlayer:
				a.playerPage()
			case pageExplore:
				a.explorePage()
			case pageReview:
				a.reviewPage()
			case pageOrganize:
				a.organizePage()
			case pageSources:
				a.sourcesPage()
			case pageImport:
				a.importPage()
			case pageBackup:
				a.backupPage()
			case pageOptimizer:
				a.optimizerPage()
			case pageTasks:
				a.tasksPage()
			default:
				a.homePage()
			}
		})
	})
}

func (a *App) paneHeader(h paneHead) {
	p := a.pal()
	isTB := a.paneIsTitleBar()
	ui.Row().Key("pane-head").Style(
		s.Width(s.Fill),
		s.Height(func() float32 {
			if !isTB {
				return paneHeaderH
			}
			h, _, _ := paneHeadMetrics(titleRoom())
			return h
		}),
		s.NoShrink(true),
		s.Padding(0, 12, 0, 14), s.Gap(8), s.Align(s.Center),
	).Children(func() {
		if h.lead != nil {
			ui.Box().Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(h.lead)
		}
		ui.Text(h.title).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(p.text), s.NoWrap(true), s.NoShrink(true)).DragWindow()
		if h.sub != "" {
			ui.Text(h.sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).DragWindow()
		}
		if h.badge != nil {
			ui.Box().Style(s.NoShrink(true)).Children(h.badge)
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(8), s.Height(paneHeaderH)).DragWindow()
		if h.actions != nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(h.actions)
		}
		if isTB {
			ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Opacity(func() float32 {
				a.rev.Get()
				if a.settingsOpen {
					return 0
				}
				return 1
			})).Children(func() {
				a.windowButtons("ph", false)
			})
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.border))
}

func (a *App) sidebar() {
	p := a.pal()
	ui.Column().Key("sidebar").Style(
		s.Width(sidebarW), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(8, 10, 10, 10), s.Gap(4),
	).Children(func() {
		// Top row: collapse to rail, add library, search (clears macOS traffic lights).
		ui.Row().Key("sb-top").Style(
			s.Width(s.Fill),
			s.Height(func() float32 {
				h, _, _ := titleBarMetrics(titleRoom(), sbTopH, paneButton)
				return h
			}),
			s.PaddingLeft(func() float32 {
				if left := titleRoom().Left; left > 10 {
					return left - 10
				}
				return 0
			}),
			s.Align(s.Center), s.Gap(4),
		).Children(func() {
			a.iconBtn("sb-collapse", icSidebar, L.NavCollapseSidebar(), false, a.act(func() {
				pr := a.prefs
				pr.SidebarRail = true
				a.savePrefs(pr)
			}))
			a.iconBtn("sb-add", icPlus, L.NavAddLibrary(), false, a.act(func() {
				a.addingLibrary = true
				a.setupErr = ""
			}))
			ui.Box().Style(s.Grow(1), s.Height(sbTopH)).DragWindow()
			a.iconBtn("sb-search", icSearch, L.NavLibrary(), a.page == pageLibrary, func() {
				a.navigateTo(pageLibrary)
			})
		})

		ui.ScrollView().Key("sb-list").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				a.sbItem("nav-home", pageHome, nil, true, L.NavHome(), "")
				a.sbItem("nav-lib", pageLibrary, icFilm, false, L.NavLibrary(), countBadge(a.status.GlobalWorks))
				a.sbItem("nav-explore", pageExplore, icCompass, false, L.NavExplore(), "")
				a.sbItem("nav-fav", pageFavorites, icHeart, false, L.NavFavorites(), countBadge(len(a.favorites)))
				a.sbItem("nav-hist", pageHistory, icHistory, false, L.NavHistory(), "")

				a.sbSection(L.NavSectionManage(), "")
				// All 6 Manage entries shown directly in the sidebar per confirmed UI Decision 2.
				a.sbItem("nav-review", pageReview, icInbox, false, L.NavReview(), countBadge(a.status.ReviewPending))
				a.sbItem("nav-organize", pageOrganize, icFolderTree, false, L.NavOrganize(), "")
				a.sbItem("nav-sources", pageSources, icGlobe, false, L.NavSources(), "")
				a.sbItem("nav-import", pageImport, icDownload, false, L.NavImport(), "")
				a.sbItem("nav-backup", pageBackup, icArchive, false, L.NavBackup(), "")
				a.sbItem("nav-opt", pageOptimizer, icZap, false, L.NavOptimizer(), "")

				netLabel, _ := a.networkStatusSummary(p)
				a.sbSection(L.NavSectionNodes(), netLabel)
				a.sbItem("nav-nodes", pageNodes, icMonitor, false, a.machineName(), countBadge(a.status.LocalWorks))
				for i, pr := range a.peerOverview.Paired {
					peerRec := pr
					dotCol := p.muted
					if peerRec.Online {
						dotCol = p.success
					}
					activePeer := a.page == pageLibrary && a.libraryNodeID == peerRec.NodeID
					bg, fg := s.Transparent, p.text
					if activePeer {
						bg, fg = p.tint, p.accentText
					}
					ui.ButtonBase().Key("nav-peer-"+strconv.Itoa(i)).Label(peerRec.DisplayName).Style(
						s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(radiusCtl),
						s.Background(bg), s.Hover(s.Background(p.hover)),
						s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
						ui.Text(peerRec.DisplayName).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
						if peerRec.SyncedWorks > 0 {
							ui.Text(strconv.Itoa(peerRec.SyncedWorks)).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoShrink(true))
						}
					}).OnClick(func() {
						a.libraryScope = "all"
						a.libraryNodeID = peerRec.NodeID
						a.libraryPageNum = 1
						a.navigateTo(pageLibrary)
						a.Refresh()
					})
				}
			})
		})

		// Footer: Tasks, Privacy blur, Appearance, Settings.
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
		ui.Row().Key("sb-foot").Style(
			s.Width(s.Fill), s.PaddingTop(8), s.Gap(4), s.Align(s.Center),
		).Children(func() {
			a.iconBtn("ft-tasks", icActivity, L.NavTasks(), a.page == pageTasks, func() { a.navigateTo(pageTasks) })
			privIcon, privTip := icEye, L.NavPrivacyBlur()
			if a.prefs.PrivacyBlur {
				privIcon, privTip = icEyeOff, L.NavPrivacyShow()
			}
			a.iconBtn("ft-privacy", privIcon, privTip, a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
			themeIcon := icSun
			if a.prefs.Theme == "dark" {
				themeIcon = icMoon
			}
			a.iconBtn("ft-theme", themeIcon, L.NavAppearance(), false, func() { a.toggleTheme() })
			a.iconBtn("ft-settings", icGear, L.NavSettings(), a.settingsOpen, a.act(func() { a.settingsOpen = true }))
			ui.Box().Style(s.Grow(1))
			netLabel, netCol := a.networkStatusSummary(p)
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(netCol), s.NoShrink(true))
				ui.Text(netLabel).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
			})
		})
	})
}

func (a *App) sbSection(title, right string) {
	p := a.pal()
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 8, 4, 8), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted))
		ui.Box().Style(s.Grow(1))
		if right != "" {
			ui.Text(right).Style(s.FontSize(11), s.TextColor(p.muted))
		}
	})
}

func (a *App) isNavActive(target page) bool {
	return a.page == target || (target == pageLibrary && a.page == pageWorkDetail)
}

func (a *App) sbItem(key string, target page, ic *ui.SVG, isMark bool, label, badge string) {
	p := a.pal()
	active := a.isNavActive(target)
	bg := s.Transparent
	fg := p.text
	if active {
		bg = p.tint
		fg = p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Radius(radiusCtl),
		s.Background(bg), s.Hover(s.Background(p.hover)),
		s.Align(s.Center), s.Gap(9),
	).Children(func() {
		if isMark {
			brandMark(18)
		} else if ic != nil {
			ui.Icon(ic).Style(s.Width(navIcon), s.Height(navIcon), s.TextColor(fg), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.Grow(1))
		if badge != "" {
			ui.Text(badge).Style(s.FontSize(11), s.TextColor(p.muted))
		}
	}).OnClick(func() { a.navigateTo(target) })
}

func (a *App) rail() {
	p := a.pal()
	ui.Column().Key("rail").Style(
		s.Width(func() float32 { return railWidth(titleRoom()) }), s.NoShrink(true),
		s.Height(s.Fill), s.Padding(8, 6, 10, 6), s.Align(s.Center), s.Gap(4),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(func() float32 {
				tb := titleRoom()
				if tb.Left > 0 {
					return max(sbTopH, tb.Bottom)
				}
				return 0
			}),
			s.NoShrink(true),
		).DragWindow()
		a.iconBtn("rl-expand", icSidebar, L.NavExpandSidebar(), false, a.act(func() {
			pr := a.prefs
			pr.SidebarRail = false
			a.savePrefs(pr)
		}))
		a.iconBtn("rl-home", icHome, L.NavHome(), a.page == pageHome, func() { a.navigateTo(pageHome) })
		a.iconBtn("rl-lib", icFilm, L.NavLibrary(), a.isNavActive(pageLibrary), func() { a.navigateTo(pageLibrary) })
		a.iconBtn("rl-exp", icCompass, L.NavExplore(), a.page == pageExplore, func() { a.navigateTo(pageExplore) })
		a.iconBtn("rl-fav", icHeart, L.NavFavorites(), a.page == pageFavorites, func() { a.navigateTo(pageFavorites) })
		a.iconBtn("rl-hist", icHistory, L.NavHistory(), a.page == pageHistory, func() { a.navigateTo(pageHistory) })
		ui.Box().Style(s.Width(24), s.Height(1), s.Margin(4, 0), s.Background(p.border))
		a.iconBtn("rl-rev", icInbox, L.NavReview(), a.page == pageReview, func() { a.navigateTo(pageReview) })
		a.iconBtn("rl-org", icFolderTree, L.NavOrganize(), a.page == pageOrganize, func() { a.navigateTo(pageOrganize) })
		a.iconBtn("rl-src", icGlobe, L.NavSources(), a.page == pageSources, func() { a.navigateTo(pageSources) })
		a.iconBtn("rl-imp", icDownload, L.NavImport(), a.page == pageImport, func() { a.navigateTo(pageImport) })
		a.iconBtn("rl-bak", icArchive, L.NavBackup(), a.page == pageBackup, func() { a.navigateTo(pageBackup) })
		a.iconBtn("rl-opt", icZap, L.NavOptimizer(), a.page == pageOptimizer, func() { a.navigateTo(pageOptimizer) })
		a.iconBtn("rl-nodes", icServer, L.NavNodes(), a.page == pageNodes, func() { a.navigateTo(pageNodes) })
		ui.Box().Style(s.Grow(1))
		privIcon := icEye
		if a.prefs.PrivacyBlur {
			privIcon = icEyeOff
		}
		a.iconBtn("rl-priv", privIcon, L.NavPrivacyBlur(), a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
		a.iconBtn("rl-set", icGear, L.NavSettings(), a.settingsOpen, a.act(func() { a.settingsOpen = true }))
	})
}

func (a *App) topBar() {
	p := a.pal()
	ui.Row().Key("topbar").Style(
		s.Width(s.Fill),
		s.Height(func() float32 {
			h, _, _ := titleBarMetrics(titleRoom(), topBarH, paneButton)
			return h
		}),
		s.NoShrink(true),
		s.Padding(0, 10),
		s.PaddingLeft(func() float32 {
			if left := titleRoom().Left; left > 0 {
				return left + 4
			}
			return 10
		}),
		s.Gap(4), s.Align(s.Center),
	).Children(func() {
		tab := func(key string, target page, label string) {
			active := a.isNavActive(target)
			bg, fg := s.Transparent, p.text
			if active {
				bg, fg = p.tint, p.accentText
			}
			ui.ButtonBase().Key(key).Label(label).Style(
				s.Height(28), s.Padding(0, 10), s.Radius(radiusCtl),
				s.Background(bg), s.Hover(s.Background(p.hover)), s.Align(s.Center),
			).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg))
			}).OnClick(func() { a.navigateTo(target) })
		}
		brandMark(18)
		tab("tb-home", pageHome, L.NavHome())
		tab("tb-lib", pageLibrary, L.NavLibrary())
		tab("tb-fav", pageFavorites, L.NavFavorites())
		tab("tb-rev", pageReview, L.NavReview())
		tab("tb-org", pageOrganize, L.NavOrganize())
		tab("tb-nodes", pageNodes, L.NavNodes())
		tab("tb-opt", pageOptimizer, L.NavOptimizer())
		ui.Box().Style(s.Grow(1), s.Height(topBarH)).DragWindow()
		privIcon := icEye
		if a.prefs.PrivacyBlur {
			privIcon = icEyeOff
		}
		a.iconBtn("tb-priv", privIcon, L.NavPrivacyBlur(), a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
		a.iconBtn("tb-set", icGear, L.NavSettings(), a.settingsOpen, a.act(func() { a.settingsOpen = true }))
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Opacity(func() float32 {
			a.rev.Get()
			if a.settingsOpen {
				return 0
			}
			return 1
		})).Children(func() {
			a.windowButtons("tb", false)
		})
	})
}

func (a *App) iconBtn(key string, ic *ui.SVG, tip string, active bool, onClick func()) {
	p := a.pal()
	bg, fg := s.Transparent, p.muted
	if active {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(tip).Tooltip(tip).Style(
		s.Width(paneButton), s.Height(paneButton), s.Radius(6),
		s.Background(bg), s.Hover(s.Background(p.hover)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Icon(ic).Style(s.Width(navIcon), s.Height(navIcon), s.TextColor(fg))
	}).OnClick(onClick)
}

func (a *App) networkStatusSummary(p *palette) (string, s.Color) {
	total := len(a.peerOverview.Paired)
	online := a.status.OnlinePeers
	if total > 0 {
		col := p.warn
		if online > 0 {
			col = p.success
		}
		return L.NodesPeersOnline(strconv.Itoa(online), strconv.Itoa(total)), col
	}
	if a.peerOverview.RemoteAccessEnabled {
		return L.StatusRemoteOn(), p.accent
	}
	return L.StatusLocalOnly(), p.success
}

func countBadge(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}
