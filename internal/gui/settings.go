package gui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/platform"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	"github.com/YuanZhe-99/Momo-MyGo/internal/updater"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

const (
	settingsTabGeneral       = 0
	settingsTabPrivacy       = 1
	settingsTabLibraries     = 2
	settingsTabPlayback      = 3
	settingsTabNotifications = 4
	settingsTabUpdates       = 5
)

// settingsSheet renders Settings as a floating sheet overlay matching
// design/Settings.html and design/SettingsPrivacy.html (64 pt sides, 48 pt top,
// 32 pt bottom), with grouped navigation, live settings search, and wired
// preferences across Appearance, Background/Tray, Libraries, Playback,
// Notifications, Privacy/Security, and Updates/Diagnostics.
func (a *App) settingsSheet() {
	a.region(func() any {
		type key struct {
			open       bool
			tab        int
			search     string
			accent     string
			theme      string
			lang       string
			nav        string
			rail       bool
			det        bool
			extPl      bool
			srcPol     string
			startMin   bool
			cq         bool
			hideDock   bool
			notifOff   bool
			notifRed   bool
			blur       bool
			lockOn     bool
			lockMode   string
			lockErr    string
			blurStart  bool
			idleMin    int
			hideHist   bool
			autostart  bool
			diag       string
			updNotice  string
			hasDiag    bool
			libCount   int
			scanning   bool
			settingsRv uint64
		}
		return key{
			open: a.settingsOpen, tab: a.settingsTab,
			search: strings.TrimSpace(a.settingsSearch.Get()),
			accent: a.prefs.Accent, theme: a.prefs.Theme, lang: a.prefs.Language,
			nav: a.prefs.NavLayout, rail: a.prefs.SidebarRail,
			det: a.prefs.PlayerDetached, extPl: a.prefs.ExternalPlayerDefault, srcPol: a.prefs.effectiveSourcePolicy(),
			startMin: a.prefs.StartMinimized, cq: a.prefs.CloseQuits, hideDock: a.prefs.HideDockWhenClosed,
			notifOff: a.prefs.NotificationsDisabled, notifRed: a.prefs.notificationsRedacted(),
			blur:   a.prefs.PrivacyBlur,
			lockOn: a.prefs.Lock.Enabled, lockMode: a.lockSetupMode, lockErr: a.lockSetupErr,
			blurStart: a.prefs.Lock.BlurOnStart, idleMin: a.prefs.Lock.IdleMinutes,
			hideHist: a.prefs.Lock.HideHistoryHome, autostart: a.prefs.Autostart,
			diag: a.diagNotice, updNotice: a.updateNotice, hasDiag: a.diagBundle != nil,
			libCount: len(a.libraries), scanning: a.scanning,
			settingsRv: a.rev.Get(),
		}
	}, func() {
		if !a.settingsOpen {
			return
		}
		if a.diagBundle == nil && a.node != nil {
			a.loadDiagnostics()
		}
		p := a.pal()
		query := strings.ToLower(strings.TrimSpace(a.settingsSearch.Peek()))

		ui.Box().Key("settings-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim),
		).Children(func() {
			if ownWindowButtons {
				topOff := paneMargin + 1
				rightOff := paneMargin + 1 + 12
				barH := paneHeaderH
				if a.prefs.NavLayout == navTabs {
					topOff = 0
					rightOff = 12
					barH = topBarH
				}
				ui.Row().Key("set-win-bar").Style(
					s.Position(s.Absolute), s.Top(topOff), s.Left(0), s.Right(0),
					s.Height(barH), s.Padding(0, rightOff, 0, 0), s.Align(s.Center),
				).Children(func() {
					ui.Box().Style(s.Grow(1), s.Height(barH)).DragWindow()
					a.windowButtons("set-win", true)
				})
			}
			ui.Box().Key("settings-frame").Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Padding(sheetTop, sheetX, sheetBottom, sheetX),
			).Children(func() {
				ui.Row().Key("settings-sheet").Style(
					s.Width(s.Fill), s.Height(s.Fill), s.Radius(radiusDlg), s.Overflow(s.Clip),
					s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
				).Children(func() {
					// Left Settings navigation rail matching design/Settings.html.
					ui.Column().Style(
						s.Width(232), s.NoShrink(true), s.Height(s.Fill),
						s.Background(p.subtle), s.Padding(14, 12), s.Gap(4),
					).Children(func() {
						ui.Text(L.NavSettings()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text), s.Padding(2, 8, 6, 8))
						ui.Row().Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true)).Children(func() {
							a.deskSearchBar("st-search", a.settingsSearch, L.SettingsSearchPlaceholder(), nil)
						})

						ui.ScrollView().Key("st-nav-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.PaddingTop(6)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								a.settingsNavGroup(L.SettingsGroupPrefs())
								a.settingsTabBtn("st-gen", settingsTabGeneral, icGear, L.SettingsGeneral())
								a.settingsTabBtn("st-libs", settingsTabLibraries, icFolder, L.SettingsNavLibraries())
								a.settingsTabBtn("st-play", settingsTabPlayback, icPlay, L.SettingsNavPlayback())
								a.settingsTabBtn("st-notif", settingsTabNotifications, icBell, L.SettingsNavNotifications())

								a.settingsNavGroup(a.machineName())
								a.settingsTabBtn("st-priv", settingsTabPrivacy, icShield, L.SettingsPrivacy())
								a.settingsPageLink("st-node", icServer, L.SettingsNavNodeNetwork(), pageNodes)
								a.settingsPageLink("st-av1", icZap, L.SettingsNavAV1Hardware(), pageOptimizer)

								a.settingsNavGroup(L.AppTitle())
								a.settingsTabBtn("st-upd", settingsTabUpdates, icInfo, L.SettingsNavUpdatesDiag())
							})
						})
					})
					ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.border))

					// Right single-column content area.
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill), s.Height(48), s.Padding(0, 18), s.Align(s.Center),
						).Children(func() {
							ui.Text(a.settingsTabTitle(query)).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							a.iconBtn("st-close", icClose, L.WindowClose(), false, a.act(func() { a.settingsOpen = false }))
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

						ui.ScrollView().Key("set-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Padding(20, 24), s.Gap(18)).Children(func() {
								if query != "" {
									a.settingsSearchResults(query)
									return
								}
								switch a.settingsTab {
								case settingsTabLibraries:
									a.settingsLibrariesBody()
								case settingsTabPlayback:
									a.settingsPlaybackBody()
								case settingsTabNotifications:
									a.settingsNotificationsBody()
								case settingsTabPrivacy:
									a.settingsPrivacyBody()
								case settingsTabUpdates:
									a.settingsUpdatesBody()
								default:
									a.settingsGeneralBody()
								}
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) settingsTabTitle(query string) string {
	if query != "" {
		return L.SettingsSearchPlaceholder()
	}
	switch a.settingsTab {
	case settingsTabLibraries:
		return L.SettingsNavLibraries()
	case settingsTabPlayback:
		return L.SettingsNavPlayback()
	case settingsTabNotifications:
		return L.SettingsNavNotifications()
	case settingsTabPrivacy:
		return L.SettingsPrivacy()
	case settingsTabUpdates:
		return L.SettingsNavUpdatesDiag()
	default:
		return L.SettingsGeneral()
	}
}

func (a *App) settingsNavGroup(label string) {
	p := a.pal()
	ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted), s.Padding(10, 8, 4, 8))
}

func (a *App) settingsTabBtn(key string, tab int, ic *ui.SVG, label string) {
	p := a.pal()
	bg, fg := s.Transparent, p.text
	if a.settingsTab == tab && strings.TrimSpace(a.settingsSearch.Peek()) == "" {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Radius(radiusCtl),
		s.Background(bg), s.Hover(s.Background(p.hover)),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
	).Children(func() {
		if ic != nil {
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true))
	}).OnClick(a.act(func() {
		a.settingsTab = tab
		a.settingsSearch.Set("")
	}))
}

func (a *App) settingsPageLink(key string, ic *ui.SVG, label string, target page) {
	p := a.pal()
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Radius(radiusCtl),
		s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
	).Children(func() {
		if ic != nil {
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.SingleLine(true), s.Grow(1))
		ui.Icon(icChevronR).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.NoShrink(true))
	}).OnClick(a.act(func() {
		a.settingsOpen = false
		a.navigateTo(target)
	}))
}

// settingsGroup renders a labeled settings group card matching design/Settings.html.
func (a *App) settingsGroup(title string, body func()) {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.PaddingLeft(2))
		ui.Column().Style(
			s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
			s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
		).Children(body)
	})
}

func (a *App) settingsDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal().border))
}

// settingsRow renders a single icon-tile + title/subtitle + right-control row
// matching the .srow layout in design/Settings.html and SettingsPrivacy.html.
func (a *App) settingsRow(ic *ui.SVG, tileTint string, title, desc string, control func()) {
	p := a.pal()
	tileBg, tileFg := p.subtle, p.text
	switch tileTint {
	case "accent":
		tileBg, tileFg = p.tint, p.accentText
	case "ok":
		tileBg, tileFg = p.successBg, p.success
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center), s.Wrap(true),
	).Children(func() {
		if ic != nil {
			ui.Box().Style(
				s.Width(32), s.Height(32), s.Radius(8), s.NoShrink(true),
				s.Background(tileBg), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(tileFg))
			})
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			}
		})
		if control != nil {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(control)
		}
	})
}

func (a *App) segButtons(opts []choiceOpt) {
	p := a.pal()
	ui.Row().Style(
		s.Gap(3), s.Padding(3), s.Radius(radiusCtl+2),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
		s.Align(s.Center), s.Wrap(true),
	).Children(func() {
		for _, o := range opts {
			bg, fg := s.Transparent, p.muted
			if o.active {
				bg, fg = p.pane, p.accentText
			}
			ui.ButtonBase().Key(o.key).Label(o.label).Style(
				s.Padding(5, 10), s.Radius(radiusCtl-1), s.Background(bg),
			).Children(func() {
				ui.Text(o.label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
			}).OnClick(o.onClick)
		}
	})
}

func (a *App) settingsGeneralBody() {
	p := a.pal()
	ui.Text(L.SettingsGeneralLead()).Style(s.FontSize(13), s.TextColor(p.muted))

	// Group 1: Language & appearance (matching design/Settings.html)
	a.settingsGroup(L.SettingsSecAppearance(), func() {
		a.settingsRow(icGlobe, "", L.SettingsLanguage(), L.SettingsLangDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "lang-sys", label: L.SettingsLangSystem(), active: a.prefs.Language == "", onClick: func() { a.setLanguage("") }},
				{key: "lang-en", label: "English", active: a.prefs.Language == "en", onClick: func() { a.setLanguage("en") }},
				{key: "lang-zh", label: "简体中文", active: a.prefs.Language == "zh-Hans", onClick: func() { a.setLanguage("zh-Hans") }},
				{key: "lang-tw", label: "繁體中文", active: a.prefs.Language == "zh-Hant", onClick: func() { a.setLanguage("zh-Hant") }},
				{key: "lang-ja", label: "日本語", active: a.prefs.Language == "ja", onClick: func() { a.setLanguage("ja") }},
			})
		})
		a.settingsDivider()
		a.settingsRow(icSun, "", L.SettingsTheme(), L.SettingsThemeDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "th-sys", label: L.SettingsThemeSystem(), active: a.prefs.Theme == "system", onClick: func() { a.setTheme("system") }},
				{key: "th-lt", label: L.SettingsThemeLight(), active: a.prefs.Theme == "light", onClick: func() { a.setTheme("light") }},
				{key: "th-dk", label: L.SettingsThemeDark(), active: a.prefs.Theme == "dark", onClick: func() { a.setTheme("dark") }},
			})
		})
		a.settingsDivider()
		a.settingsRow(icSidebar, "", L.SettingsNavLayout(), L.SettingsNavLayoutDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "nv-sb", label: L.SettingsNavSidebar(), active: a.prefs.NavLayout == navSidebar && !a.prefs.SidebarRail, onClick: func() { a.setNav(navSidebar, false) }},
				{key: "nv-rl", label: L.SettingsNavRail(), active: a.prefs.NavLayout == navSidebar && a.prefs.SidebarRail, onClick: func() { a.setNav(navSidebar, true) }},
				{key: "nv-tb", label: L.SettingsNavTabs(), active: a.prefs.NavLayout == navTabs, onClick: func() { a.setNav(navTabs, false) }},
			})
		})
		a.settingsDivider()
		a.settingsRow(icSparkles, "accent", L.SettingsAccent(), L.SettingsAccentDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "ac-sys", label: L.SettingsAccentSystem(), active: a.prefs.Accent == accentSystem, onClick: func() { a.setAccent(accentSystem) }},
				{key: "ac-peach", label: L.SettingsAccentPeach(), active: a.prefs.Accent == accentPeach, onClick: func() { a.setAccent(accentPeach) }},
			})
		})
	})

	// Group 2: Start, tray & background node (matching design/Settings.html)
	a.settingsGroup(L.SettingsSecBackground(), func() {
		autoDesc := L.SettingsAutostartDescPC()
		startTrayTitle := L.SettingsStartTrayPC()
		keepLabel := L.SettingsKeepTray()
		if runtime.GOOS == "darwin" {
			autoDesc = L.SettingsAutostartDescMac()
			startTrayTitle = L.SettingsStartTrayMac()
			keepLabel = L.SettingsKeepMenuBar()
		}
		a.settingsRow(icPower, "", L.SettingsAutostart(), autoDesc, func() {
			a.privacyToggleBtn("st-autostart", a.prefs.Autostart, func() { a.toggleAutostart() })
		})
		a.settingsDivider()
		a.settingsRow(icMonitor, "", startTrayTitle, L.SettingsStartTrayDesc(), func() {
			a.privacyToggleBtn("st-start-min", a.prefs.StartMinimized, func() {
				pr := a.prefs
				pr.StartMinimized = !pr.StartMinimized
				a.savePrefs(pr)
			})
		})
		a.settingsDivider()
		a.settingsRow(icClose, "", L.SettingsCloseWindow(), L.SettingsCloseWindowDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "st-close-tray", label: keepLabel, active: !a.prefs.CloseQuits, onClick: func() {
					pr := a.prefs
					pr.CloseQuits = false
					a.savePrefs(pr)
				}},
				{key: "st-close-quit", label: L.SettingsQuitNode(), active: a.prefs.CloseQuits, onClick: func() {
					pr := a.prefs
					pr.CloseQuits = true
					a.savePrefs(pr)
				}},
			})
		})
		if runtime.GOOS == "darwin" {
			a.settingsDivider()
			a.settingsRow(icMonitor, "", L.SettingsHideDock(), L.SettingsHideDockDesc(), func() {
				a.privacyToggleBtn("st-hide-dock", a.prefs.HideDockWhenClosed, func() {
					pr := a.prefs
					pr.HideDockWhenClosed = !pr.HideDockWhenClosed
					a.savePrefs(pr)
				})
			})
		}
	})

	// Group 3: Playback defaults (matching design/Settings.html)
	a.settingsPlaybackGroup()
}

func (a *App) settingsPlaybackGroup() {
	a.settingsGroup(L.SettingsSecPlayback(), func() {
		a.settingsRow(icPlay, "accent", L.SettingsDefaultPlayer(), L.SettingsDefaultPlayerDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "pl-def-builtin", label: L.SettingsPlayerBuiltin(), active: !a.prefs.ExternalPlayerDefault, onClick: func() {
					pr := a.prefs
					pr.ExternalPlayerDefault = false
					a.savePrefs(pr)
				}},
				{key: "pl-def-ext", label: L.SettingsPlayerExternal(), active: a.prefs.ExternalPlayerDefault, onClick: func() {
					pr := a.prefs
					pr.ExternalPlayerDefault = true
					a.savePrefs(pr)
				}},
			})
		})
		a.settingsDivider()
		a.settingsRow(icMonitor, "", L.SettingsPlayerMode(), L.SettingsPlayerWindowDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "pl-pane", label: L.SettingsPlayerPane(), active: !a.prefs.PlayerDetached, onClick: func() {
					pr := a.prefs
					pr.PlayerDetached = false
					a.savePrefs(pr)
				}},
				{key: "pl-win", label: L.SettingsPlayerWindow(), active: a.prefs.PlayerDetached, onClick: func() {
					pr := a.prefs
					pr.PlayerDetached = true
					a.savePrefs(pr)
				}},
			})
		})
		a.settingsDivider()
		pol := a.prefs.effectiveSourcePolicy()
		a.settingsRow(icSliders, "", L.SettingsSourcePolicy(), L.SettingsSourcePolicyDesc(), func() {
			a.segButtons([]choiceOpt{
				{key: "pl-pol-auto", label: L.SettingsSourceAuto(), active: pol == resolver.PolicyBestOverall, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyBestOverall
					a.savePrefs(pr)
				}},
				{key: "pl-pol-qual", label: L.SettingsSourceQuality(), active: pol == resolver.PolicyHighestQuality, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyHighestQuality
					a.savePrefs(pr)
				}},
				{key: "pl-pol-fast", label: L.SettingsSourceFastest(), active: pol == resolver.PolicyFastestStart, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyFastestStart
					a.savePrefs(pr)
				}},
			})
		})
	})
}

func (a *App) settingsLibrariesBody() {
	p := a.pal()
	ui.Text(L.SettingsLibsLead()).Style(s.FontSize(13), s.TextColor(p.muted))

	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button(L.NavAddLibrary()).Key("st-lib-add").Style(
			s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(7, 14),
		).OnClick(a.act(func() {
			a.settingsOpen = false
			a.addingLibrary = true
			a.setupErr = ""
		}))
		scanLbl := L.ActionScanNow()
		if a.scanning {
			scanLbl = L.ActionScanning()
		}
		ui.Button(scanLbl).Key("st-lib-scan-all").Style(
			s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(7, 14),
			s.BorderWidth(1), s.BorderColor(p.border),
		).OnClick(func() { a.triggerScanAll() })
	})

	a.settingsGroup(L.StatLibraries(), func() {
		if len(a.libraries) == 0 {
			a.settingsRow(icFolder, "", L.HomeEmptyTitle(), L.HomeEmptyBody(), nil)
			return
		}
		for i, lib := range a.libraries {
			if i > 0 {
				a.settingsDivider()
			}
			l := lib
			roots := strings.Join(l.Roots, " · ")
			a.settingsRow(icFolder, "accent", l.Name, roots, func() {
				isOrg := l.Mode == storage.ModeOrganize
				a.segButtons([]choiceOpt{
					{key: fmt.Sprintf("st-lib-idx-%d", i), label: L.SetupModeIndex(), active: !isOrg, onClick: func() {
						a.updateLibrarySettings(l.LibraryID, storage.ModeIndexOnly, l.PathTemplate, l.AutoFetch)
					}},
					{key: fmt.Sprintf("st-lib-org-%d", i), label: L.NavOrganize(), active: isOrg, onClick: func() {
						a.updateLibrarySettings(l.LibraryID, storage.ModeOrganize, l.PathTemplate, l.AutoFetch)
					}},
				})
				afBg, afFg, afBorder := p.subtle, p.text, p.border
				if l.AutoFetch {
					afBg, afFg, afBorder = p.tint, p.accentText, p.tintBorder
				}
				ui.Button(L.SettingsLibsAutoFetch()).Key(fmt.Sprintf("st-lib-af-%d", i)).Style(
					s.Background(afBg), s.TextColor(afFg), s.Radius(radiusCtl), s.Padding(6, 10),
					s.BorderWidth(1), s.BorderColor(afBorder),
				).OnClick(func() {
					a.updateLibrarySettings(l.LibraryID, l.Mode, l.PathTemplate, !l.AutoFetch)
				})
			})
		}
	})
}

func (a *App) settingsPlaybackBody() {
	p := a.pal()
	ui.Text(L.PlayerSubtitle()).Style(s.FontSize(13), s.TextColor(p.muted))
	a.settingsPlaybackGroup()
}

func (a *App) settingsNotificationsBody() {
	p := a.pal()
	ui.Text(L.SettingsNotifLead()).Style(s.FontSize(13), s.TextColor(p.muted))
	a.settingsGroup(L.SettingsNavNotifications(), func() {
		a.settingsRow(icBell, "", L.SettingsNotifDesktop(), L.SettingsNotifDesktopDesc(), func() {
			a.privacyToggleBtn("st-notif-on", !a.prefs.NotificationsDisabled, func() {
				pr := a.prefs
				pr.NotificationsDisabled = !pr.NotificationsDisabled
				a.savePrefs(pr)
			})
		})
		a.settingsDivider()
		a.settingsRow(icShield, "ok", L.SettingsNotifRedacted(), L.SettingsNotifRedactedDesc(), func() {
			a.privacyToggleBtn("st-notif-redact", a.prefs.notificationsRedacted(), func() {
				pr := a.prefs
				next := !pr.notificationsRedacted()
				pr.RedactedNotifications = &next
				a.savePrefs(pr)
			})
		})
	})
}

func (a *App) settingsAppearanceBody() {
	a.choiceRow(L.SettingsLanguage(), []choiceOpt{
		{key: "lang-sys", label: L.SettingsLangSystem(), active: a.prefs.Language == "", onClick: func() { a.setLanguage("") }},
		{key: "lang-en", label: "English", active: a.prefs.Language == "en", onClick: func() { a.setLanguage("en") }},
		{key: "lang-zh", label: "简体中文", active: a.prefs.Language == "zh-Hans", onClick: func() { a.setLanguage("zh-Hans") }},
		{key: "lang-tw", label: "繁體中文", active: a.prefs.Language == "zh-Hant", onClick: func() { a.setLanguage("zh-Hant") }},
		{key: "lang-ja", label: "日本語", active: a.prefs.Language == "ja", onClick: func() { a.setLanguage("ja") }},
	})

	a.choiceRow(L.SettingsTheme(), []choiceOpt{
		{key: "th-sys", label: L.SettingsThemeSystem(), active: a.prefs.Theme == "system", onClick: func() { a.setTheme("system") }},
		{key: "th-lt", label: L.SettingsThemeLight(), active: a.prefs.Theme == "light", onClick: func() { a.setTheme("light") }},
		{key: "th-dk", label: L.SettingsThemeDark(), active: a.prefs.Theme == "dark", onClick: func() { a.setTheme("dark") }},
	})

	a.choiceRow(L.SettingsAccent(), []choiceOpt{
		{key: "ac-sys", label: L.SettingsAccentSystem(), active: a.prefs.Accent == accentSystem, onClick: func() { a.setAccent(accentSystem) }},
		{key: "ac-peach", label: L.SettingsAccentPeach(), active: a.prefs.Accent == accentPeach, onClick: func() { a.setAccent(accentPeach) }},
	})
}

func (a *App) settingsPrivacyBody() {
	a.settingsPrivacyBodyFor(false)
}

func (a *App) settingsPrivacyBodyFor(isMobile bool) {
	p := a.pal()
	ui.Text(L.SettingsPrivacyLead()).Style(s.FontSize(13), s.TextColor(p.muted))

	// Group 1: App lock & screen privacy (matching design/SettingsPrivacy.html)
	a.settingsGroup(L.SettingsSecAppLock(), func() {
		a.settingsRow(icLock, "accent", L.SettingsAppLock(), L.SettingsAppLockDesc(), func() {
			if a.prefs.Lock.Enabled {
				ui.Button(L.SettingsLockNow()).Key("st-lock-now").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(a.act(func() {
					a.settingsOpen = false
					a.locked = true
					a.lockPINBuf = ""
					a.lockErr = ""
				}))
			}
			a.privacyToggleBtn("st-lock-toggle", a.prefs.Lock.Enabled, a.act(func() {
				a.lockSetupFirst.Set("")
				a.lockSetupConfirm.Set("")
				a.lockSetupErr = ""
				if a.prefs.Lock.Enabled {
					a.lockSetupMode = "disable"
				} else {
					a.lockSetupMode = "enable"
				}
			}))
		})
		if a.lockSetupMode != "" {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 14)).Children(func() {
				a.lockSetupForm("st")
			})
		}
		a.settingsDivider()
		a.settingsRow(icHistory, "", L.LockIdleMinutes(), "", func() {
			a.segButtons([]choiceOpt{
				{key: "idle-0", label: L.LockIdleOff(), active: a.prefs.Lock.IdleMinutes <= 0, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 0; a.savePrefs(pr) }},
				{key: "idle-5", label: "5m", active: a.prefs.Lock.IdleMinutes == 5, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 5; a.savePrefs(pr) }},
				{key: "idle-15", label: "15m", active: a.prefs.Lock.IdleMinutes == 15, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 15; a.savePrefs(pr) }},
				{key: "idle-30", label: "30m", active: a.prefs.Lock.IdleMinutes == 30, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 30; a.savePrefs(pr) }},
			})
		})
		a.settingsDivider()
		blurHint := L.SettingsBlurShortcutPC()
		if runtime.GOOS == "darwin" {
			blurHint = L.SettingsBlurShortcutMac()
		}
		a.settingsRow(icEyeOff, "", L.SettingsPrivacyBlur(), blurHint, func() {
			a.privacyToggleBtn("st-blur-btn", a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
		})
		a.settingsDivider()
		a.settingsRow(icEyeOff, "", L.LockBlurOnStart(), "", func() {
			a.privacyToggleBtn("st-blur-start", a.prefs.Lock.BlurOnStart, func() {
				pr := a.prefs
				pr.Lock.BlurOnStart = !pr.Lock.BlurOnStart
				a.savePrefs(pr)
			})
		})
		a.settingsDivider()
		a.settingsRow(icHistory, "", L.SettingsHideHistory(), L.SettingsHideHistDesc(), func() {
			a.privacyToggleBtn("st-hide-hist", a.prefs.Lock.HideHistoryHome, func() {
				pr := a.prefs
				pr.Lock.HideHistoryHome = !pr.Lock.HideHistoryHome
				a.savePrefs(pr)
			})
		})
	})

	// Group 2: Data protection & remote boundary (matching design/SettingsPrivacy.html)
	a.settingsGroup(L.SettingsSecDataProtect(), func() {
		a.settingsRow(icShield, "ok", L.SettingsTelemetryTitle(), L.SettingsZeroTelemetry(), func() {
			a.pill(L.SettingsTelemetryOff(), p.success, p.successBg)
		})
		a.settingsDivider()
		credDesc := L.SettingsCredDescLinux()
		if runtime.GOOS == "darwin" {
			credDesc = L.SettingsCredDescMac()
		} else if runtime.GOOS == "windows" {
			credDesc = L.SettingsCredDescWin()
		}
		a.settingsRow(icKey, "", L.SettingsCredTitle(), credDesc, func() {
			if a.node != nil && a.node.SecretsBackedByOS() {
				a.pill(L.SettingsCredEncrypted(), p.success, p.successBg)
			} else {
				a.pill(L.SettingsCredMemoryOnly(), p.warn, p.warnBg)
			}
		})
		a.settingsDivider()
		a.settingsRow(icBell, "", L.SettingsNotifRedacted(), L.SettingsNotifRedactedDesc(), func() {
			a.privacyToggleBtn("st-priv-redact", a.prefs.notificationsRedacted(), func() {
				pr := a.prefs
				next := !pr.notificationsRedacted()
				pr.RedactedNotifications = &next
				a.savePrefs(pr)
			})
		})
	})

	// Group 3: Updates & diagnostics summary (also accessible directly on Updates tab)
	a.settingsUpdatesGroup(isMobile)
}

func (a *App) settingsUpdatesBody() {
	a.settingsUpdatesGroup(false)
}

func (a *App) settingsUpdatesGroup(isMobile bool) {
	p := a.pal()
	a.settingsGroup(L.SettingsSecUpdates(), func() {
		a.settingsRow(icDownload, "accent", L.AppTitle()+" v"+version.Version, L.SettingsUpdateDesc(), func() {
			if !isMobile {
				ui.Button(L.SettingsCreateSnapshot()).Key("st-snap-db").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 10),
					s.BorderWidth(1), s.BorderColor(p.border),
				).OnClick(func() { a.createPreUpgradeSnapshot() })
			}
			if !isMobile && a.appUpdate != nil && !a.updateInstalling {
				ui.Button(L.SettingsUpdateInstall()).Key("st-install-upd").Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 12),
				).OnClick(func() { a.installAppUpdate() })
			}
			ui.Button(L.SettingsCheckUpdates()).Key("st-check-upd").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 10),
				s.BorderWidth(1), s.BorderColor(p.border),
			).OnClick(func() { a.checkForUpdates(true) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 14, 10, 58), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			a.pill(L.SettingsSafeUpgrade(), p.success, p.successBg)
			if a.updateNotice != "" {
				ui.Text(a.updateNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			}
		})
		if !isMobile {
			a.settingsDivider()
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.SettingsSnapListTitle()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					ui.Button(L.SettingsSnapExport()).Key("st-snap-export").Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
						s.BorderWidth(1), s.BorderColor(p.border),
					).OnClick(func() { a.exportLocalDBSnapshot() })
					ui.Button(L.SettingsSnapImport()).Key("st-snap-import").Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
						s.BorderWidth(1), s.BorderColor(p.border),
					).OnClick(func() { a.importLocalDBSnapshot() })
				})
				if len(a.localSnapshots) == 0 {
					ui.Text(L.SettingsSnapEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				} else {
					for i, sn := range a.localSnapshots {
						snap := sn
						ui.Row().Key("st-snap-row-"+strconv.Itoa(i)).Style(
							s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
							s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							ui.Text(snap.Name).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
							ui.Text(fmtBytes(snap.TotalBytes)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							if !snap.CreatedAt.IsZero() {
								ui.Text(snap.CreatedAt.Format("2006-01-02 15:04")).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							}
							ui.Button(L.SettingsSnapRestore()).Key("st-snap-rst-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
								s.BorderWidth(1), s.BorderColor(p.border),
							).OnClick(func() { a.restoreLocalDBSnapshotDir(snap.Dir) })
						})
					}
				}
			})
		}
		a.settingsDivider()

		// Technical Diagnostics disclosure (only place internal info is shown).
		ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(L.SettingsDiagnostics()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
				ui.Button(L.SettingsExportDiag()).Key("st-export-diag").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
					s.BorderWidth(1), s.BorderColor(p.border),
				).OnClick(func() { a.exportDiagnostics() })
			})
			ui.Text(L.SettingsDiagVersion(version.Version, core.ProtocolVersion)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			addr := a.apiAddr
			if addr == "" {
				addr = "127.0.0.1"
			}
			ui.Text(L.SettingsDiagAPI(addr)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			ui.Text(a.dbSizesLine()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			if a.dir != "" {
				ui.Text(L.SettingsDBPath(filepath.Join(a.dir, "db"))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			}
			if a.diagNotice != "" {
				ui.Text(a.diagNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			}
		})
	})
}

func (a *App) settingsSearchResults(query string) {
	p := a.pal()
	matched := false
	match := func(terms ...string) bool {
		for _, t := range terms {
			if strings.Contains(strings.ToLower(t), query) {
				matched = true
				return true
			}
		}
		return false
	}
	if match(L.SettingsGeneral(), L.SettingsLanguage(), L.SettingsTheme(), L.SettingsAccent(), L.SettingsNavLayout(), L.SettingsAutostart(), L.SettingsCloseWindow(), L.SettingsHideDock(), L.SettingsStartTrayMac(), L.SettingsStartTrayPC()) {
		a.settingsGeneralBody()
	}
	if match(L.SettingsNavLibraries(), L.StatLibraries(), L.ActionScanNow(), L.SettingsLibsAutoFetch()) {
		a.settingsLibrariesBody()
	}
	if match(L.SettingsNavPlayback(), L.SettingsDefaultPlayer(), L.SettingsPlayerMode(), L.SettingsSourcePolicy()) {
		a.settingsPlaybackBody()
	}
	if match(L.SettingsNavNotifications(), L.SettingsNotifDesktop(), L.SettingsNotifRedacted()) {
		a.settingsNotificationsBody()
	}
	if match(L.SettingsPrivacy(), L.SettingsAppLock(), L.SettingsPrivacyBlur(), L.SettingsHideHistory(), L.LockIdleMinutes(), L.SettingsTelemetryTitle(), L.SettingsCredTitle()) {
		a.settingsPrivacyBody()
	}
	if match(L.SettingsNavUpdatesDiag(), L.SettingsDiagnostics(), L.SettingsCheckUpdates(), L.SettingsCreateSnapshot(), L.SettingsExportDiag(), L.SettingsSnapListTitle(), L.SettingsSnapExport(), L.SettingsSnapImport()) {
		a.settingsUpdatesBody()
	}
	if !matched {
		ui.Text(L.LibraryEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
	}
}

func (a *App) dbSizesLine() string {
	if a.diagBundle == nil || len(a.diagBundle.DatabaseBytes) == 0 {
		return L.SettingsDiagDB()
	}
	return fmt.Sprintf("catalog.db (%s) · media.db (%s) · userdata.db (%s)",
		fmtBytes(a.diagBundle.DatabaseBytes["catalog.db"]),
		fmtBytes(a.diagBundle.DatabaseBytes["media.db"]),
		fmtBytes(a.diagBundle.DatabaseBytes["userdata.db"]),
	)
}

func (a *App) loadDiagnostics() {
	if a.node == nil {
		return
	}
	a.async(func() {
		b, err := a.node.ExportDiagnosticsBundle(a.ctx)
		if err != nil {
			return
		}
		a.later(func() {
			cp := b
			a.diagBundle = &cp
		})
	})
}

func (a *App) exportDiagnostics() {
	if a.node == nil {
		return
	}
	win := a.window
	defaultDest := filepath.Join(a.dir, "momo-diagnostics.json")
	a.async(func() {
		dest := defaultDest
		if win != nil {
			chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      win,
				Title:       L.SettingsExportDiag(),
				DefaultPath: "momo-diagnostics.json",
				Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			})
			if err != nil || strings.TrimSpace(chosen) == "" {
				return
			}
			dest = chosen
		}
		b, err := a.node.WriteDiagnosticsJSON(a.ctx, dest)
		a.later(func() {
			if err != nil {
				a.diagNotice = err.Error()
				return
			}
			cp := b
			a.diagBundle = &cp
			a.diagNotice = L.SettingsDiagSaved(filepath.Base(dest))
		})
	})
}

func (a *App) createPreUpgradeSnapshot() {
	if a.node == nil {
		return
	}
	a.async(func() {
		dir, err := updater.PrepareSafeUpgrade(a.ctx, a.node.Store(), a.dir, version.Version)
		a.later(func() {
			if err != nil {
				a.updateNotice = err.Error()
				return
			}
			a.updateNotice = L.SettingsSnapSaved(filepath.Base(dir))
			a.Refresh()
		})
	})
}

func (a *App) exportLocalDBSnapshot() {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.SettingsSnapExport(),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		err = a.node.ExportLocalDBSnapshot(a.ctx, paths[0])
		a.later(func() {
			if err != nil {
				a.updateNotice = err.Error()
			} else {
				a.updateNotice = L.SettingsSnapExported()
			}
		})
	})
}

func (a *App) importLocalDBSnapshot() {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     L.SettingsSnapImport(),
			Directory: true,
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		a.later(func() { a.restoreLocalDBSnapshotDir(paths[0]) })
	})
}

func (a *App) restoreLocalDBSnapshotDir(snapDir string) {
	if a.node == nil || strings.TrimSpace(snapDir) == "" {
		return
	}
	a.async(func() {
		if err := a.node.StageLocalDBRestore(a.ctx, snapDir); err != nil {
			a.later(func() { a.updateNotice = err.Error() })
			return
		}
		a.later(func() { a.updateNotice = L.SettingsSnapRestoring() })
		a.relaunch()
	})
}

func (a *App) toggleAutostart() {
	next := !a.prefs.Autostart
	a.async(func() {
		err := platform.ApplyAutostart(next)
		a.later(func() {
			if err != nil {
				a.diagNotice = err.Error()
				return
			}
			pr := a.prefs
			pr.Autostart = next
			a.diagNotice = ""
			a.savePrefs(pr)
		})
	})
}

func (a *App) updateLibrarySettings(libID identity.LibraryID, mode, tpl string, autoFetch bool) {
	if a.node == nil {
		return
	}
	a.async(func() {
		_, _ = a.node.UpdateLibraryPolicy(a.ctx, libID, mode, tpl, autoFetch)
		a.later(func() { a.Refresh() })
	})
}

// privacyToggleBtn renders a consistent Enabled/Disabled pill toggle button
// for boolean rows in Settings.
func (a *App) privacyToggleBtn(key string, enabled bool, onClick func()) {
	p := a.pal()
	lbl := L.SourcesDisabled()
	bg, fg, border := p.subtle, p.text, p.border
	if enabled {
		lbl = L.SourcesEnabled()
		bg, fg, border = p.tint, p.accentText, p.tintBorder
	}
	ui.Button(lbl).Key(key).Style(
		s.Background(bg), s.TextColor(fg), s.Radius(radiusCtl), s.Padding(6, 12),
		s.BorderWidth(1), s.BorderColor(border),
	).OnClick(onClick)
}

type choiceOpt struct {
	key     string
	label   string
	active  bool
	onClick func()
}

func (a *App) choiceRow(title string, opts []choiceOpt) {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, o := range opts {
				bg, fg, border := p.subtle, p.text, p.border
				if o.active {
					bg, fg, border = p.tint, p.accentText, p.tintBorder
				}
				ui.ButtonBase().Key(o.key).Label(o.label).Style(
					s.Padding(6, 12), s.Radius(radiusCtl),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				).Children(func() {
					ui.Text(o.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg))
				}).OnClick(o.onClick)
			}
		})
	})
}

func (a *App) setLanguage(lang string) {
	pr := a.prefs
	pr.Language = lang
	mygo.App.SetLocale(lang)
	a.savePrefs(pr)
}

func (a *App) setTheme(theme string) {
	pr := a.prefs
	pr.Theme = theme
	ApplyTheme(theme)
	a.savePrefs(pr)
}

func (a *App) setAccent(accent string) {
	pr := a.prefs
	pr.Accent = accent
	a.savePrefs(pr)
}

func (a *App) setNav(layout string, rail bool) {
	pr := a.prefs
	pr.NavLayout = layout
	pr.SidebarRail = rail
	a.savePrefs(pr)
}
