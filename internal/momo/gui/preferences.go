package gui

import (
	"runtime"
	"strconv"
	"strings"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/chrome"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingFocus identifies the current row and allows repeated searches for the same target.
type settingFocus struct {
	title    string
	sequence uint64
}

// settingsPage describes one page in both the directory and search index.
type settingsPage struct {
	tab          int
	group, title string
	icon         *ui.SVG
	body         func()
}

// settingsPages lists only features available on this device.
func (a *App) settingsPages() []settingsPage {
	pages := []settingsPage{
		{settingsTabGeneral, L.SettingsAppGroup(), L.SettingsGeneral(), prefGeneral, a.settingsGeneralBody},
		{settingsTabNotifications, L.SettingsAppGroup(), L.SettingsNavNotifications(), icBell, a.settingsNotificationsBody},
		{settingsTabLibraries, L.SettingsMediaGroup(), L.SettingsNavLibraries(), icFolder, a.settingsLibrariesBody},
		{settingsTabPlayback, L.SettingsMediaGroup(), L.SettingsNavPlayback(), icPlay, a.settingsPlaybackBody},
		{settingsTabOptimizer, L.SettingsMediaGroup(), L.SettingsNavAV1Hardware(), icZap, a.settingsOptimizerBody},
		{settingsTabNetwork, L.SettingsNetworkGroup(), L.SettingsNavNodeNetwork(), icServer, a.settingsNetworkBody},
		{settingsTabPrivacy, L.SettingsNetworkGroup(), L.SettingsPrivacy(), icShieldCheck, a.settingsPrivacyBody},
	}
	if a.node != nil && a.node.Downloads != nil {
		pages = append(pages, settingsPage{settingsTabDownloads, L.SettingsNetworkGroup(), L.DlSettings(), icDownload, func() { a.downloadPanel(false, true) }})
	}
	return append(pages, settingsPage{settingsTabUpdates, L.AppTitle(), L.SettingsNavUpdatesDiag(), icInfo, a.settingsUpdatesBody}, settingsPage{settingsTabDiagnostics, L.AppTitle(), L.SettingsDiagnostics(), icLog, a.settingsDiagnosticsBody})
}

// settingsSheet keeps the modal and search input mounted through page changes and refreshes.
func (a *App) settingsSheet() {
	a.region(func() any { return [2]any{a.settingsOpen, a.effectiveLanguage()} }, func() {
		if !a.settingsOpen {
			return
		}
		pages := a.settingsPages()
		forms.Preferences(forms.Panel{
			Title: L.NavSettings(), CloseLabel: L.CloseSettings(), CloseIcon: prefClose, MenuIcon: prefLayout,
			Caption: func() {
				// The caption stays in the modal's layer even in the compact layout.
				ui.Box().Key("settings-back").OverlayShortcut(ui.Alt, ui.KeyLeft, func() { a.back() })
				chrome.PanelButtons("set-win", a.captionPosition, a.windowButtons)
			},
			Dismiss: a.act(func() { a.settingsOpen = false }),
			Search: func() {
				ui.SearchField(a.settingsSearch).Key("st-search").Placeholder(L.SettingsSearchPlaceholder()).Label(L.SettingsSearchPlaceholder()).Style(s.Width(s.Fill), s.Height(34))
			},
			Navigation: func(done func()) {
				ui.DynamicOn(a.settingsSearch.Get, func(q string) {
					if strings.TrimSpace(q) != "" {
						a.settingsResults(q, pages, done)
						return
					}
					group := ""
					for _, p := range pages {
						if group != p.group {
							group = p.group
							forms.NavGroup(group)
						}
						forms.NavItem("st-"+strconv.Itoa(p.tab), p.title, p.icon, func() bool { a.rev.Get(); return a.settingsTab == p.tab }, func() { done(); a.selectSetting(p.tab, "") })
					}
				})
			},
			Page: func() {
				show(a, func() int { return a.settingsTab }, func(tab int) {
					current := pages[0]
					for _, p := range pages {
						if p.tab == tab {
							current = p
							break
						}
					}
					a.scrollViewScoped("set-scroll", strconv.Itoa(current.tab)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(4, 24, 24, 24)).Children(func() {
						forms.CenteredColumn("settings-content", 720).Children(func() {
							about := ""
							if current.group == L.SettingsNetworkGroup() || current.tab == settingsTabDiagnostics {
								about = a.machineName()
							}
							if current.tab == settingsTabLibraries {
								about = L.ScopeLibrary() + " · " + a.machineName()
							}
							heading := ui.Column().Style(s.Width(s.Fill))
							if current.tab == settingsTabDownloads || current.tab == settingsTabLibraries {
								forms.BindFocus(heading, a.getSettingsState().focus, func(v settingFocus) bool { return v.title == current.title }, true)
							}
							heading.Children(func() { forms.PageHeading(current.title, about) })
							ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(8)).Children(func() {
								switch current.tab {
								case settingsTabDownloads:
									current.body()
								case settingsTabNetwork:
									a.region(func() any {
										st := a.getSettingsState()
										as := a.networkStatus.Assistant
										return [10]any{st.editingDeviceName, st.deviceNameBusy, st.deviceNameNotice, st.deviceNameErr, a.machineName(), as.Enabled, as.Connected, as.SharedNetworkCount, st.assistantToggleBusy, a.remoteAccessEnabled()}
									}, current.body)
								case settingsTabGeneral, settingsTabPlayback, settingsTabNotifications:
									a.region(func() any { return a.prefs }, current.body)
								default:
									ui.DynamicOn(a.rev.Get, func(uint64) { current.body() })
								}
							})
						})
					})
				})
			},
		})
	})
}

// captionPosition aligns the active caption group with the actual title bar.
func (a *App) captionPosition() (float32, float32) {
	a.rev.Get()
	if a.prefs.NavLayout == navTabs {
		return (topBarH - winButtonH) / 2, 10
	}
	return paneMargin + 1 + (paneHeaderH-winButtonH)/2, paneMargin + 1 + 12
}

// selectSetting opens the existing editor and requests a one-shot row highlight.
func (a *App) selectSetting(tab int, title string) {
	a.touchActivity()
	a.settingsSearch.Set("")
	a.settingsTab = tab
	a.settingsOpen = true
	st := a.getSettingsState()
	st.focus.Set(settingFocus{title, st.focus.Peek().sequence + 1})
	if tab == settingsTabDiagnostics && a.diagBundle == nil && a.node != nil {
		a.loadDiagnostics()
	}
	if tab == settingsTabOptimizer {
		a.loadOptimizerPolicy(a.selectedOptLib)
	}
	a.changed()
}

// settingsResults links to canonical editors, including old names and visible choices.
func (a *App) settingsResults(q string, pages []settingsPage, done func()) {
	type entry struct {
		page         settingsPage
		title, words string
	}
	var all []entry
	for _, p := range pages {
		add := func(title string, words ...string) {
			all = append(all, entry{p, title, strings.Join(append([]string{p.group, p.title}, words...), " ")})
		}
		switch p.tab {
		case settingsTabGeneral:
			add(L.SettingsLanguage(), L.PrefSystemLanguage(), "English 简体中文 繁體中文 日本語 language 通用")
			add(L.WebLanguage(), L.WebLanguageStrict(), L.WebLanguageFollow(), L.WebMissAV(), L.WebJable(), L.VerifyFlowOnline())
			add(L.SettingsTheme(), L.SettingsThemeSystem(), L.SettingsThemeLight(), L.SettingsThemeDark(), "appearance dark light 深色 浅色 淺色 ダーク ライト")
			add(L.SettingsNavLayout(), L.SettingsNavSidebar(), L.SettingsNavTabs(), L.SettingsNavRail())
			add(L.SettingsAccent(), L.SettingsAccentSystem(), L.SettingsAccentPeach())
			add(L.SettingsAutostart(), L.SettingsSecBackground())
			if runtime.GOOS == "darwin" {
				add(L.SettingsHideDock())
				add(L.SettingsStartTrayMac())
			} else {
				add(L.SettingsStartTrayPC())
			}
			add(L.SettingsCloseWindow(), L.SettingsKeepTray(), L.SettingsQuitNode())
		case settingsTabPlayback:
			add(L.SettingsDefaultPlayer(), L.SettingsPlayerBuiltin(), L.SettingsPlayerExternal(), L.SettingsSecPlayback())
			add(L.SettingsPlayerMode(), L.SettingsPlayerPane(), L.SettingsPlayerWindow())
			add(L.SettingsSourcePolicy(), L.SettingsSourceAuto(), L.SettingsSourceQuality(), L.SettingsSourceFastest())
		case settingsTabPrivacy:
			add(L.SettingsAppLock(), L.SettingsSetPIN(), "privacy & lock 隐私与锁屏 隱私與鎖定")
			add(L.LockIdleMinutes(), L.IdleLockNever())
			add(L.SettingsPrivacyBlur())
			add(L.LockBlurOnStart())
			add(L.SettingsHideHistory())
			add(L.SettingsTelemetryTitle())
			add(L.SettingsCredTitle())
		case settingsTabNotifications:
			add(L.SettingsNotifDesktop())
			add(L.SettingsNotifRedacted(), L.SettingsPrivacy())
		case settingsTabNetwork:
			add(L.SettingsDeviceName(), L.ScopeThisDevice())
			add(L.NetAssistantTitle(), "组网助手 網路助理 network assistant")
			add(L.DevicesAllowConn(), L.NetEasyTierTitle(), L.OpenDeviceManager())
		case settingsTabOptimizer:
			add(L.OptAutoEnable(), L.OptProfile(), L.OptMinSavings(), L.OptRetentionDays())
			add(L.OptDeviceSectionTitle(), L.OptMaxThreads(), L.OptOnlyOnAC(), L.OptMinFreeGB(), L.OptOnlyWhenIdle(), L.OpenOptimization())
		case settingsTabDiagnostics:
			add(L.SettingsDiagnostics(), L.SettingsExportDiag(), L.SettingsSecUpdates(), "FFmpeg 更新与诊断 更新與診斷")
			add(L.SettingsSnapListTitle(), L.SettingsCreateSnapshot(), L.SettingsSnapExport(), L.SettingsSnapImport(), L.SettingsSnapDelete(), L.SettingsSnapPrune(), L.SettingsSnapRestore())
		case settingsTabDownloads:
			add(p.title, "aria2 magnet torrent", L.DlLimits(), L.DlConcurrency(), L.DlRpcSettings(), L.DlDownloadLimit(), L.DlUploadLimit(), L.DlPeerSettings())
		case settingsTabUpdates:
			add(p.title, L.SettingsCheckUpdates(), L.SettingsUpdateInstall(), L.SettingsSecUpdates())
		case settingsTabLibraries:
			add(p.title, L.StatLibraries(), L.ActionScanNow(), L.SettingsLibsAutoFetch(), L.NavAddLibrary())
		}
	}
	hits := forms.Search(all, q, func(h entry) (string, string) { return h.title, h.words })
	if len(hits) == 0 {
		ui.Text(L.SettingsSearchNone()).Style(s.TextColor(s.Palette.TextMuted))
		ui.Button(L.ActionClear()).OnClick(func() { a.settingsSearch.Set("") })
		return
	}
	for i, h := range hits {
		forms.NavItem("hit-"+strconv.Itoa(i), h.title, h.page.icon, func() bool { return false }, func() { done(); a.selectSetting(h.page.tab, h.title) })
		ui.Text(h.page.group+" › "+h.page.title).Style(s.FontSize(fontSmall), s.TextColor(s.Palette.TextMuted), s.Padding(0, 10, 6, 10))
	}
}

// languagePicker edits the stored choice independently of the resolved locale.
func (a *App) languagePicker(key string) {
	forms.LanguageSelect(key, L.SettingsLanguage(), L.PrefSystemLanguage(), preferenceLanguages(), func() string { a.rev.Get(); return a.prefs.Language }, a.chooseLanguage)
}

// preferenceChoices adapts a group of short options to the available row width.
func preferenceChoices(key, title string, opts []segOpt) {
	labels := make([]string, len(opts))
	selected := 0
	for i, opt := range opts {
		labels[i] = opt.label
		if opt.active {
			selected = i
		}
	}
	forms.Choices(key, title, ui.NewSignal(selected), labels, func(i int) { opts[i].onClick() })
}

// preferenceRows binds search requests to the controls on the selected page.
func (a *App) preferenceRows() *forms.Rows {
	target := a.getSettingsState().focus
	return &forms.Rows{Focus: func(el ui.Element, title string, tint bool) {
		forms.BindFocus(el, target, func(v settingFocus) bool { return v.title != "" && v.title == title }, tint)
	}}
}

// settingsGroup uses a shared list and leaves compound editor details with their own rows.
func (a *App) settingsGroup(title string, body func()) {
	a.preferenceRows().Section("section-"+title, title, nil, func(*forms.Rows) { body() })
}

// settingsDivider separates adjacent editors and their inline notices.
func (a *App) settingsDivider() { ui.Divider() }

// settingsRow lays out toggles and compound actions.
func (a *App) settingsRow(ic *ui.SVG, _ string, title, desc string, control func()) {
	a.preferenceRows().Row("row-"+title, ic, title, desc, control)
}

// settingsField aligns short choices within the available column.
func (a *App) settingsField(ic *ui.SVG, title, desc string, control func()) {
	a.preferenceRows().Field("field-"+title, ic, title, desc, control)
}

// settingsLink points related pages at the single owner of a preference.
func (a *App) settingsLink(tab int, title string) {
	for _, p := range a.settingsPages() {
		if p.tab == tab {
			ui.Button(p.title + " ›").Key("link-" + strconv.Itoa(tab)).Style(s.AlignSelf(s.Start)).OnClick(func() { a.selectSetting(tab, title) })
			return
		}
	}
}

// settingsOptimizerBody identifies the library and device affected by optimization.
func (a *App) settingsOptimizerBody() {
	p := a.pal()
	if lib := a.resolveManagedLibrary(a.selectedOptLib); lib != nil {
		scopeBar(p, L.ScopeLibrary(), func() {
			a.libraryScopePicker(p, "settings-optimizer-library", false, lib.LibraryID, func() identity.LibraryID { return a.selectedOptLib }, func(id identity.LibraryID) {
				a.selectedOptLib = id
				a.loadOptimizerPolicy(id)
				a.changed()
			})
		})
		a.settingsGroup(L.OptLibraryRulesTitle(lib.Name), func() {
			a.settingsRow(icFolder, "", L.OptAutoEnable(), L.OptAutoEnableDesc(), func() {
				pol := a.optPolicy
				if pol.LibraryID != lib.LibraryID {
					return
				}
				if pol.Enabled {
					statusPill(p, "ok", L.SourcesEnabled())
				} else {
					statusPill(p, "muted", L.SourcesDisabled())
				}
			})
			if pol := a.optPolicy; pol.LibraryID == lib.LibraryID {
				modes := map[string]string{storage.OptModeArchive: L.OptModeArchive(), storage.OptModeKeepBoth: L.OptModeKeepBoth(), storage.OptModeReplace: L.OptModeReplace()}
				a.settingsDivider()
				a.settingsRow(icShield, "", L.OptReplaceMode(), L.OptReplaceModeDesc(), func() { ui.Text(modes[pol.ReplaceMode]) })
			}
		})
	} else {
		ui.Text(L.ScopeNoLibraries())
	}
	if a.node != nil {
		cfg := a.node.Config()
		threads := L.OptThreadsAuto()
		if n := cfg.EffectiveAV1MaxThreads(); n != 0 {
			threads = strconv.Itoa(n)
		}
		details := []string{L.OptMaxThreads() + " · " + threads, L.OptMinFreeGB() + " · " + L.GBUnit(cfg.EffectiveAV1MinFreeGB())}
		if cfg.AV1OnlyOnAC {
			details = append(details, L.OptOnlyOnAC())
		}
		if cfg.AV1OnlyWhenIdle {
			details = append(details, L.OptOnlyWhenIdle())
		}
		a.settingsGroup(a.machineName(), func() { a.settingsRow(icMonitor, "", L.OptDeviceSectionTitle(), strings.Join(details, "\n"), nil) })
	}
	a.settingsManagementLink(pageOptimizer, L.OpenOptimization())
}

// settingsManagementLink preserves the current sheet route for an explicit return.
func (a *App) settingsManagementLink(target page, label string) {
	ui.Button(label).OnClick(func() {
		st := a.getSettingsState()
		st.managementPage, st.previousPage, st.returning = target, a.page, true
		a.settingsOpen = false
		a.navigateTo(target)
	})
}

// backToSettings restores the calling route and its page scroll position.
func (a *App) backToSettings() {
	st := a.getSettingsState()
	st.returning = false
	a.navigateTo(st.previousPage)
	a.settingsOpen = true
	a.changed()
}
