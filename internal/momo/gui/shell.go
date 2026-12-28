package gui

import (
	"fmt"
	"hash/fnv"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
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
	peerSig      uint64
	deviceName   string
	libNodeID    identity.NodeID
	pending      int
	dupExtra     int
	runningTasks int
	runningOpt   int
	syncRequests int
	syncActive   bool
	syncPct      int
	syncDet      bool
	scanning     bool
	globalWorks  int
	localWorks   int
	favCount     int
	blur         bool
	playerFS     bool
}

// peerNavFingerprint hashes per-peer sidebar fields so changes to online state,
// display name, or synced work counts rebuild the sidebar even when the paired
// count stays unchanged.
func peerNavFingerprint(peers []storage.PairedPeer) uint64 {
	h := fnv.New64a()
	for _, pr := range peers {
		_, _ = h.Write([]byte(pr.NodeID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(pr.DisplayName))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(pr.DeviceKind))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(pr.Platform))
		_, _ = h.Write([]byte{0})
		if pr.Online {
			_, _ = h.Write([]byte{1})
		} else {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(strconv.Itoa(pr.SyncedWorks)))
		_, _ = h.Write([]byte{0xff})
	}
	return h.Sum64()
}

func (a *App) runningCounts() (tasks, opt int) {
	for _, tk := range a.tasks {
		if tk.Status == "running" {
			tasks++
		}
	}
	for _, j := range a.optJobs {
		switch j.Stage {
		case "running", "analyzing", "trial", "trial_encode", "quality_eval", "encoding", "full_encode", "verifying", "committing":
			opt++
		}
	}
	return tasks, opt
}

func (a *App) hasOverlayOpen() bool {
	return (a.page == pageBackup && a.syncInitModalOpen) || a.settingsOpen || a.pairOpen || a.paletteOpen || a.removePeerOpen() || a.downgradeConfirmOpen()
}

func (a *App) remoteAccessEnabled() bool {
	if a.node != nil {
		return a.node.PeerListenAddr() != ""
	}
	return a.peerOverview.RemoteAccessEnabled || a.status.RemoteAccessEnabled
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
	a.watchPlaybackDisplay(false)
	ui.Watch(func() string {
		a.rev.Get()
		return a.prefs.Accent
	}, func(acc, _ string) {
		applyDesktopThemes(acc)
	})
	c.Root().Style(
		s.Background(func() s.Color {
			a.rev.Get()
			if a.isPlayerFullscreen() || a.webPlayerFullscreen() {
				return s.Hex("#09090B")
			}
			if c.Vibrancy().Get() {
				return s.Transparent
			}
			return a.pal().base
		}),
		s.TextColor(func() s.Color {
			a.rev.Get()
			return a.pal().text
		}),
		s.FontSize(fontBody),
	)

	// Global Ctrl+K / Cmd+K opens the Command Palette overlay.
	ui.Shortcut(ui.Cmd, ui.KeyK, a.act(func() {
		if a.locked || a.hasOverlayOpen() || a.showSetup() {
			return
		}
		if a.webPlayerActive() || a.resourceActive() || a.page == pagePlayer {
			return
		}
		if a.page == pageOnline && a.openOnlineSearch() {
			return
		}
		a.nav.paletteKey = ""
		a.paletteOpen = true
		a.runPaletteSearch()
	}))
	// Global Ctrl+Shift+B / Cmd+Shift+B toggles privacy blur instantly.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyB, func() {
		if !a.locked && !a.hasOverlayOpen() {
			a.togglePrivacy()
		}
	})
	// Global Ctrl+Shift+L / Cmd+Shift+L locks the app immediately when enabled.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() {
		a.LockNow()
	})
	// Standard Cmd+, / Ctrl+, opens Settings; Escape closes active overlay.
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.act(func() {
		if !a.locked && !a.hasOverlayOpen() {
			a.openSettingsSheet()
		}
	}))
	ui.Shortcut(0, ui.KeyEscape, func() { a.back() })
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() { a.back() })

	a.region(func() any { return a.locked }, func() {
		if a.locked {
			a.lockWall()
			return
		}
		type setupKey struct {
			show          bool
			lang          string
			setupStep     int
			setupOrganize bool
			setupBusy     bool
			addingLibrary bool
			theme         string
			accent        string
		}
		a.region(func() any {
			if !a.showSetup() {
				return setupKey{show: false}
			}
			return setupKey{
				show:          true,
				lang:          a.effectiveLanguage(),
				setupStep:     a.setupStep,
				setupOrganize: a.setupOrganize,
				setupBusy:     a.setupBusy,
				addingLibrary: a.addingLibrary,
				theme:         a.prefs.Theme,
				accent:        a.prefs.Accent,
			}
		}, func() {
			if a.showSetup() {
				a.setupView()
				return
			}
			show(a, func() navShape {
				runningTasks, runningOpt := a.runningCounts()
				syncActive, syncPct, syncDet, _ := a.syncAggregateProgress()
				return navShape{
					layout:       a.prefs.NavLayout,
					rail:         a.prefs.SidebarRail,
					accent:       a.prefs.Accent,
					theme:        a.prefs.Theme,
					lang:         a.effectiveLanguage(),
					pg:           a.entryPage(),
					remoteOn:     a.remoteAccessEnabled(),
					onlinePeers:  a.status.OnlinePeers,
					totalPeers:   len(a.peerOverview.Paired),
					peerSig:      peerNavFingerprint(a.peerOverview.Paired),
					deviceName:   a.machineName(),
					libNodeID:    a.libraryNodeID,
					pending:      a.status.ReviewPending,
					dupExtra:     a.countDuplicateExtra(),
					runningTasks: runningTasks,
					runningOpt:   runningOpt,
					syncRequests: a.pendingSyncRequestCount(),
					syncActive:   syncActive,
					syncPct:      syncPct,
					syncDet:      syncDet,
					scanning:     a.scanning,
					globalWorks:  a.status.GlobalWorks,
					localWorks:   a.status.LocalWorks,
					favCount:     a.favoriteCount(),
					blur:         a.prefs.PrivacyBlur,
					playerFS:     a.isPlayerFullscreen() || a.webPlayerFullscreen(),
				}
			}, func(n navShape) {
				if n.playerFS {
					ui.Column().Key("shell-player-fs").Style(
						s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#09090B")),
					).Children(func() {
						if a.webPlayerPage(false) {
							return
						}
						ui.DynamicOn(func() uint64 { return a.rev.Get() }, func(uint64) {
							a.playerSurface(false)
						})
					})
					return
				}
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
					).Children(a.pane)
				})
			})
		})

		a.settingsSheet()
		a.pairModalOverlay()
		a.removePeerModalOverlay()
		a.downgradeConfirmModalOverlay()
		a.commandPaletteOverlay()
		// Modal layers block window shortcuts. Mount the alternate Back command
		// above them while leaving Escape to each modal's own menu and search.
		ui.Show(a.overlayActive, func() {
			ui.Overlay(func() { ui.Box().Key("modal-back").OverlayShortcut(ui.Alt, ui.KeyLeft, func() { a.back() }) })
		})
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
			covered bool
			rev     uint64
		}
		ui.DynamicOn(func() viewKey {
			r := a.rev.Get()
			covered := a.webPlayerActive() || !a.nav.resourceCovered && a.resourceActive()
			if a.page == pageDownloads || covered {
				// These surfaces have their own bindings. Scans must not remount a player or an edit.
				r = 0
			}
			return viewKey{
				pg:      a.page,
				accent:  a.prefs.Accent,
				privacy: a.prefs.PrivacyBlur,
				work:    string(a.selectedWork),
				ed:      string(a.selectedEd),
				scope:   a.libraryScope,
				grid:    a.libraryGrid,
				covered: covered,
				rev:     r,
			}
		}, func(k viewKey) {
			if a.webPlayerPage(false) || !a.nav.resourceCovered && a.resourcePage(false, false) {
				return
			}
			switch k.pg {
			case pageOnline:
				a.onlinePage(false, false)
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
			case pageDuplicates:
				a.duplicatesPage()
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
			case pageDownloads:
				a.downloadsPage()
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
		s.Height(paneHeaderH),
		s.NoShrink(true),
		s.Padding(0, 12, 0, 14),
		s.Gap(8), s.Align(s.Center),
	).DragWindow().Children(func() {
		// Left flexible cluster: lead + title + subtitle + badge + drag spacer.
		// Subtitle shrinks first (Shrink(4)), followed by badge (Shrink(2)) and
		// title (Shrink(1), SingleLine + Ellipsis) so long or codeless titles
		// never push right-hand actions or window caption controls off screen.
		ui.Row().Style(
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill),
			s.Gap(8), s.Align(s.Center), s.Overflow(s.Clip),
		).DragWindow().Children(func() {
			if len(a.nav.path) != 0 && a.page != pageWorkDetail && a.page != pagePlayer && !a.resourceActive() && !a.webPlayerActive() {
				if a.nav.path[len(a.nav.path)-1].settings {
					a.iconBtn("back-settings", icArrowLeft, L.BackToSettings(), false, func() { a.back() })
				} else {
					a.iconBtn("back-route", icArrowLeft, L.ActionBack(), false, func() { a.back() })
				}
			}
			if h.lead != nil {
				ui.Box().Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(h.lead)
			}
			if utf8.RuneCountInString(h.title) <= 18 {
				ui.Text(h.title).Style(
					s.FontSize(15), s.FontWeight(600), s.TextColor(p.text),
					s.NoWrap(true), s.NoShrink(true),
				).DragWindow()
			} else {
				ui.Text(h.title).Style(
					s.FontSize(15), s.FontWeight(600), s.TextColor(p.text),
					s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1),
				).DragWindow()
			}
			if h.sub != "" {
				ui.Text(h.sub).Style(
					s.FontSize(fontSmall), s.TextColor(p.muted),
					s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(4),
				).DragWindow()
			}
			if h.badge != nil {
				ui.Box().Style(s.MinWidth(0), s.Shrink(2), s.Overflow(s.Clip)).Children(h.badge)
			}
			ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(4), s.Height(s.Fill)).DragWindow()
		})
		if h.actions != nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Shrink(1), s.Overflow(s.Clip)).Children(h.actions)
		}
		if isTB {
			ui.Row().AccessHidden(a.overlayActive).IgnoreInput(a.overlayActive).Style(s.Align(s.Center), s.NoShrink(true), s.Opacity(func() float32 {
				a.rev.Get()
				if a.hasOverlayOpen() {
					return 0
				}
				return 1
			})).Children(func() {
				a.windowButtons("ph", false)
			})
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.hairline))
}

func (a *App) sidebar() {
	p := a.pal()
	ui.Column().Key("sidebar").Style(
		s.Width(sidebarW), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(func() s.Edges {
			top := float32(8)
			if titleRoom().Bottom > 0 {
				top = 0
			}
			return s.Edges{Top: top, Right: 10, Bottom: 10, Left: 10}
		}),
		s.Gap(4),
	).Children(func() {
		// Top row: collapse to rail, add library, search (aligned to macOS traffic lights).
		ui.Row().Key("sb-top").Style(
			s.Width(s.Fill),
			s.Height(func() float32 {
				h, _, _ := titleBarMetrics(titleRoom(), sbTopH, paneButton)
				return h
			}),
			s.NoShrink(true),
			s.Padding(func() s.Edges {
				tb := titleRoom()
				_, top, bottom := titleBarMetrics(tb, sbTopH, paneButton)
				left := float32(0)
				if tb.Left > 0 {
					left = max(tb.Left+8-10, 0)
				}
				return s.Edges{Top: top, Bottom: bottom, Left: left}
			}),
			s.Align(s.Center), s.Gap(4),
		).DragWindow().Children(func() {
			a.iconBtn("sb-collapse", icSidebar, L.NavCollapseSidebar(), false, a.act(func() {
				pr := a.prefs
				pr.SidebarRail = true
				a.savePrefs(pr)
			}))
			a.iconBtn("sb-add", icPlus, L.NavAddLibrary(), false, a.act(func() {
				a.addingLibrary = true
				a.setupErr = ""
			}))
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
			a.iconBtn("sb-search", icSearch, L.NavLibrary(), a.page == pageLibrary, func() {
				a.navigateTo(pageLibrary)
			})
		})

		runningTasks, runningOpt := a.runningCounts()
		a.scrollView("sb-list").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				a.sbItem("nav-home", pageHome, nil, true, L.NavHome(), "")
				a.sbItem("nav-lib", pageLibrary, icFilm, false, L.NavLibrary(), countBadge(a.status.GlobalWorks))
				a.sbItem("nav-fav", pageFavorites, icHeart, false, L.NavFavorites(), countBadge(a.favoriteCount()))
				a.sbItem("nav-hist", pageHistory, icHistory, false, L.NavHistory(), "")
				a.sbItem("nav-explore", pageExplore, icCompass, false, L.NavExplore(), "")
				a.sbItem("nav-online", pageOnline, icGlobe, false, L.NavFlowOnline(), "")
				a.sbItem("nav-downloads", pageDownloads, icDownload, false, L.DlTitle(), "")

				a.sbSection(L.NavSectionManage(), "")
				// Manage entries shown directly in the sidebar.
				a.sbItem("nav-review", pageReview, icInbox, false, L.NavReview(), countBadge(a.status.ReviewPending))
				a.sbItem("nav-organize", pageOrganize, icFolderTree, false, L.NavOrganize(), "")
				a.sbItem("nav-dup", pageDuplicates, icCopy, false, L.NavDuplicates(), countBadge(a.countDuplicateExtra()))
				a.sbItem("nav-sources", pageSources, icGlobe, false, L.NavSources(), "")
				a.sbItem("nav-import", pageImport, icFolderInput, false, L.NavImport(), "")
				syncBadge := countBadge(a.pendingSyncRequestCount())
				if syncBadge == "" {
					if syncActive, syncPct, syncDet, _ := a.syncAggregateProgress(); syncActive {
						if syncDet {
							syncBadge = strconv.Itoa(syncPct) + "%"
						} else {
							syncBadge = "…"
						}
					}
				}
				a.sbItem("nav-backup", pageBackup, icRefresh, false, L.NavSync(), syncBadge)
				a.sbItem("nav-opt", pageOptimizer, icZap, false, L.NavOptimizer(), countBadge(runningOpt))

				netLabel, _ := a.networkStatusSummary(p)
				a.sbSection(L.NavSectionDevices(), netLabel)
				localIcon := icMonitor
				if runtime.GOOS == "darwin" {
					localIcon = icLaptop
				}
				a.sbItem("nav-nodes", pageNodes, localIcon, false, a.machineName(), countBadge(a.status.LocalWorks))
				for i, pr := range a.peerOverview.Paired {
					peerRec := pr
					if !showPeerInCatalogFilter(peerRec, a.libraryNodeID) {
						continue
					}
					dotCol := p.faint
					if peerRec.Online {
						dotCol = p.successDot
					}
					activePeer := a.page == pageLibrary && a.libraryNodeID == peerRec.NodeID
					bg, fg := s.Transparent, p.text
					if activePeer {
						bg, fg = p.selected, p.text
					}
					peerKey := string(peerRec.NodeID)
					if peerKey == "" {
						peerKey = strconv.Itoa(i)
					}
					ui.ButtonBase().Key("nav-peer-"+peerKey).Label(peerRec.DisplayName).Style(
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

		// Footer: Tasks, Privacy blur, Appearance, Settings, and remote/sync status chip.
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
		ui.Row().Key("sb-foot").Style(
			s.Width(s.Fill), s.PaddingTop(8), s.Gap(4), s.Align(s.Center),
		).Children(func() {
			tasksTip := L.NavTasks()
			if runningTasks > 0 {
				tasksTip = L.TasksRunningCount(runningTasks)
			}
			a.iconBtn("ft-tasks", icActivity, tasksTip, a.page == pageTasks || runningTasks > 0, func() { a.navigateTo(pageTasks) })
			privIcon, privTip := icEye, L.NavPrivacyBlur()
			if a.prefs.PrivacyBlur {
				privIcon, privTip = icEyeOff, L.NavPrivacyShow()
			}
			a.iconBtn("ft-privacy", privIcon, privTip, a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
			a.appearanceButton("ft-theme")
			a.iconBtn("ft-settings", icGear, L.NavSettings(), a.settingsOpen, a.act(a.openSettingsSheet))
			ui.Box().Style(s.Grow(1))
			netLabel, netCol := a.networkStatusSummary(p)
			ui.ButtonBase().Key("ft-status").Label(netLabel).Style(
				s.Padding(4, 6), s.Radius(6), s.Hover(s.Background(p.hover)),
				s.Align(s.Center), s.MinWidth(0), s.Shrink(1),
			).Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).Children(func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(netCol), s.NoShrink(true))
					ui.Text(netLabel).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
				})
			}).OnClick(func() { a.navigateTo(pageNodes) })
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
	return a.entryPage() == target
}

func (a *App) sbItem(key string, target page, ic *ui.SVG, isMark bool, label, badge string) {
	p := a.pal()
	active := a.isNavActive(target)
	bg := s.Transparent
	fg := p.text
	iconCol := p.muted
	weight := s.Weight(400)
	if active {
		bg = p.tint
		fg = p.accentText
		iconCol = p.accentText
		weight = 600
	}
	el := ui.ButtonBase().Key(key).Label(label).AccessSelected(active).Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Radius(radiusCtl),
		s.Background(bg), s.Hover(s.Background(p.hover)),
		s.Align(s.Center), s.Gap(9),
	)
	if active {
		el.Style(s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.06)}))
	}
	el.Children(func() {
		if isMark {
			brandMark(18)
		} else if ic != nil {
			ui.Icon(ic).Style(s.Width(navIcon), s.Height(navIcon), s.TextColor(iconCol), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(weight), s.TextColor(fg), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		if badge != "" {
			if target == pageReview {
				ui.Box().Style(
					s.Height(18), s.MinWidth(18), s.Padding(0, 6), s.Radius(9),
					s.Background(p.warnDot), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				).Children(func() {
					ui.Text(badge).Style(s.FontSize(11), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(s.LightDark(s.Hex("#FFFFFF"), s.Hex("#18181B"))))
				})
			} else if target == pageBackup && (strings.HasSuffix(badge, "%") || badge == "…") {
				ui.Text(badge).Style(s.FontSize(fontSmall), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.accentText), s.NoShrink(true))
			} else {
				ui.Text(badge).Style(s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoShrink(true))
			}
		}
	}).OnClick(func() { a.navigateTo(target) })
}

func (a *App) rail() {
	p := a.pal()
	ui.Column().Key("rail").Style(
		s.Width(func() float32 { return railWidth(titleRoom()) }), s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(func() s.Edges {
			top := float32(8)
			if tb := titleRoom(); tb.Bottom > 0 {
				top = tb.Bottom + 6
			} else if tb.Left > 0 {
				top = sbTopH
			}
			return s.Edges{Top: top, Right: 6, Bottom: 10, Left: 6}
		}),
		s.Align(s.Center), s.Gap(4),
	).DragWindow().Children(func() {
		a.iconBtn("rl-expand", icSidebar, L.NavExpandSidebar(), false, a.act(func() {
			pr := a.prefs
			pr.SidebarRail = false
			a.savePrefs(pr)
		}))
		a.scrollView("rail-pages").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			a.iconBtn("rl-home", icHome, L.NavHome(), a.isNavActive(pageHome), func() { a.navigateTo(pageHome) })
			a.iconBtn("rl-lib", icFilm, L.NavLibrary(), a.isNavActive(pageLibrary), func() { a.navigateTo(pageLibrary) })
			a.iconBtn("rl-fav", icHeart, L.NavFavorites(), a.isNavActive(pageFavorites), func() { a.navigateTo(pageFavorites) })
			a.iconBtn("rl-hist", icHistory, L.NavHistory(), a.isNavActive(pageHistory), func() { a.navigateTo(pageHistory) })
			a.iconBtn("rl-exp", icCompass, L.NavExplore(), a.isNavActive(pageExplore), func() { a.navigateTo(pageExplore) })
			a.iconBtn("rl-online", icGlobe, L.NavFlowOnline(), a.isNavActive(pageOnline), func() { a.navigateTo(pageOnline) })
			a.iconBtn("rl-downloads", icDownload, L.DlTitle(), a.isNavActive(pageDownloads), func() { a.navigateTo(pageDownloads) })
			ui.Box().Style(s.Width(24), s.Height(1), s.Margin(4, 0), s.Background(p.border))
			a.iconBtn("rl-rev", icInbox, L.NavReview(), a.isNavActive(pageReview), func() { a.navigateTo(pageReview) })
			a.iconBtn("rl-org", icFolderTree, L.NavOrganize(), a.page == pageOrganize, func() { a.navigateTo(pageOrganize) })
			a.iconBtn("rl-dup", icCopy, L.NavDuplicates(), a.isNavActive(pageDuplicates), func() { a.navigateTo(pageDuplicates) })
			a.iconBtn("rl-src", icGlobe, L.NavSources(), a.page == pageSources, func() { a.navigateTo(pageSources) })
			a.iconBtn("rl-imp", icFolderInput, L.NavImport(), a.page == pageImport, func() { a.navigateTo(pageImport) })
			syncActive, syncPct, syncDet, _ := a.syncAggregateProgress()
			syncTip := L.NavSync()
			if syncActive {
				if syncDet {
					syncTip = L.SyncStateSyncingPct(syncPct)
				} else {
					syncTip = L.SyncStateSyncing()
				}
			}
			a.iconBtn("rl-bak", icRefresh, syncTip, a.page == pageBackup || syncActive, func() { a.navigateTo(pageBackup) })
			a.iconBtn("rl-opt", icZap, L.NavOptimizer(), a.page == pageOptimizer, func() { a.navigateTo(pageOptimizer) })
			a.iconBtn("rl-nodes", icServer, L.NavDevices(), a.page == pageNodes, func() { a.navigateTo(pageNodes) })
		})
		privIcon := icEye
		if a.prefs.PrivacyBlur {
			privIcon = icEyeOff
		}
		a.iconBtn("rl-priv", privIcon, L.NavPrivacyBlur(), a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
		a.appearanceButton("rl-theme")
		a.iconBtn("rl-set", icGear, L.NavSettings(), a.settingsOpen, a.act(a.openSettingsSheet))
	})
}

func (a *App) topBar() {
	p := a.pal()
	ui.Row().Key("topbar").Style(
		s.Width(s.Fill),
		s.Height(func() float32 {
			h, _, _ := titleBarMetrics(titleRoom(), topBarHeight(), paneButton)
			return h
		}),
		s.NoShrink(true),
		s.Padding(func() s.Edges {
			tb := titleRoom()
			_, top, bottom := titleBarMetrics(tb, topBarHeight(), paneButton)
			left := float32(10)
			if tb.Left > 0 {
				left = tb.Left + 8
			}
			return s.Edges{Top: top, Right: 10, Bottom: bottom, Left: left}
		}),
		s.Gap(4), s.Align(s.Center),
	).DragWindow().Children(func() {
		tab := func(key string, target page, label string) {
			active := a.isNavActive(target)
			bg, fg := s.Transparent, p.text
			if active {
				bg, fg = p.tint, p.accentText
			}
			item := ui.ButtonBase().Key(key).Label(label).AccessSelected(active).Style(
				s.NoShrink(true), s.Height(28), s.Padding(0, 10), s.Radius(radiusCtl),
				s.Checked(s.Background(bg), s.TextColor(fg)),
				s.Background(bg), s.Hover(s.Background(p.hover)), s.Align(s.Center),
			).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg))
			}).OnClick(func() { a.navigateTo(target) })
			if active {
				item.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		}
		a.scrollView("top-tabs").Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(4), s.Align(s.Center)).DragWindow().Children(func() {
			brandMark(18)
			tab("tb-home", pageHome, L.NavHome())
			tab("tb-lib", pageLibrary, L.NavLibrary())
			tab("tb-fav", pageFavorites, L.NavFavorites())
			tab("tb-history", pageHistory, L.NavHistory())
			tab("tb-explore", pageExplore, L.NavExplore())
			tab("tb-online", pageOnline, L.NavFlowOnline())
			tab("tb-rev", pageReview, L.NavReview())
			tab("tb-org", pageOrganize, L.NavOrganize())
			tab("tb-dup", pageDuplicates, L.NavDuplicates())
			syncTabLabel := L.NavSync()
			if syncActive, syncPct, syncDet, _ := a.syncAggregateProgress(); syncActive && syncDet {
				syncTabLabel = fmt.Sprintf("%s · %d%%", L.NavSync(), syncPct)
			}
			tab("tb-sync", pageBackup, syncTabLabel)
			tab("tb-nodes", pageNodes, L.NavDevices())
			tab("tb-opt", pageOptimizer, L.NavOptimizer())
			tab("tb-sources", pageSources, L.NavSources())
			tab("tb-import", pageImport, L.NavImport())
			tab("tb-tasks", pageTasks, L.NavTasks())
			ui.Box().Style(s.Grow(1), s.MinWidth(4), s.Height(s.Fill)).DragWindow()
		})
		a.iconBtn("tb-downloads", icDownload, L.DlTitle(), a.isNavActive(pageDownloads), func() { a.navigateTo(pageDownloads) })
		privIcon := icEye
		if a.prefs.PrivacyBlur {
			privIcon = icEyeOff
		}
		a.iconBtn("tb-priv", privIcon, L.NavPrivacyBlur(), a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
		a.appearanceButton("tb-theme")
		a.iconBtn("tb-set", icGear, L.NavSettings(), a.settingsOpen, a.act(a.openSettingsSheet))
		ui.Row().AccessHidden(a.overlayActive).IgnoreInput(a.overlayActive).Style(s.Align(s.Center), s.NoShrink(true), s.Opacity(func() float32 {
			a.rev.Get()
			if a.hasOverlayOpen() {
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
	ui.ButtonBase().Key(key).Label(tip).Tooltip(tip).AccessSelected(active).Style(
		s.Width(paneButton), s.Height(paneButton), s.Radius(7),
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
		col := p.warnDot
		if online > 0 {
			col = p.successDot
		}
		return L.NodesPeersOnline(strconv.Itoa(online), strconv.Itoa(total)), col
	}
	if a.remoteAccessEnabled() {
		return L.StatusRemoteOn(), p.successDot
	}
	return L.StatusLocalOnly(), p.faint
}

func countBadge(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// appearanceButton exposes the same selection cycle across navigation layouts.
func (a *App) appearanceButton(key string) {
	preferenceAppearance(key, func() string { a.rev.Get(); return a.prefs.Theme }, a.setTheme)
}

// overlayActive keeps concealed captions out of the accessible tree.
func (a *App) overlayActive() bool { a.rev.Get(); return a.hasOverlayOpen() }
