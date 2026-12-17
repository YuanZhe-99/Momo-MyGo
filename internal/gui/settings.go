package gui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/platform"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// settingsSheet renders Settings as a sheet overlay matching design/Settings.html
// (64 pt sides, 48 pt top, 32 pt bottom).
func (a *App) settingsSheet() {
	a.region(func() any {
		type key struct {
			open      bool
			tab       int
			accent    string
			theme     string
			lang      string
			nav       string
			rail      bool
			det       bool
			blur      bool
			cq        bool
			lockOn    bool
			lockMode  string
			lockErr   string
			blurStart bool
			idleMin   int
			hideHist  bool
			autostart bool
			diag      string
		}
		return key{
			open: a.settingsOpen, tab: a.settingsTab,
			accent: a.prefs.Accent, theme: a.prefs.Theme, lang: a.prefs.Language,
			nav: a.prefs.NavLayout, rail: a.prefs.SidebarRail, det: a.prefs.PlayerDetached,
			blur: a.prefs.PrivacyBlur, cq: a.prefs.CloseQuits,
			lockOn: a.prefs.Lock.Enabled, lockMode: a.lockSetupMode, lockErr: a.lockSetupErr,
			blurStart: a.prefs.Lock.BlurOnStart, idleMin: a.prefs.Lock.IdleMinutes,
			hideHist: a.prefs.Lock.HideHistoryHome, autostart: a.prefs.Autostart, diag: a.diagNotice,
		}
	}, func() {
		if !a.settingsOpen {
			return
		}
		p := a.pal()
		ui.Box().Key("settings-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Padding(sheetTop, sheetX, sheetBottom, sheetX),
		).Children(func() {
			ui.Row().Key("settings-sheet").Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Left Settings section rail.
				ui.Column().Style(
					s.Width(220), s.NoShrink(true), s.Height(s.Fill),
					s.Background(p.subtle), s.Padding(16, 12), s.Gap(4),
				).Children(func() {
					ui.Text(L.NavSettings()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text), s.Padding(4, 8, 12, 8))
					a.settingsTabBtn("st-gen", 0, icSliders, L.SettingsGeneral())
					a.settingsTabBtn("st-priv", 1, icShield, L.SettingsPrivacy())
				})
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.border))

				// Right single-column content.
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Height(48), s.Padding(0, 16), s.Align(s.Center),
					).Children(func() {
						title := L.SettingsGeneral()
						if a.settingsTab == 1 {
							title = L.SettingsPrivacy()
						}
						ui.Text(title).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						a.iconBtn("st-close", icClose, L.WindowClose(), false, a.act(func() { a.settingsOpen = false }))
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

					ui.ScrollView().Key("set-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Padding(20), s.Gap(16)).Children(func() {
							if a.settingsTab == 0 {
								a.settingsGeneralBody()
							} else {
								a.settingsPrivacyBody()
							}
						})
					})
				})
			})
		})
	})
}

func (a *App) settingsTabBtn(key string, tab int, ic *ui.SVG, label string) {
	p := a.pal()
	bg, fg := s.Transparent, p.text
	if a.settingsTab == tab {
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
	}).OnClick(a.act(func() { a.settingsTab = tab }))
}

func (a *App) settingsGeneralBody() {
	a.settingsAppearanceBody()

	a.choiceRow(L.SettingsNavLayout(), []choiceOpt{
		{key: "nv-sb", label: L.SettingsNavSidebar(), active: a.prefs.NavLayout == navSidebar && !a.prefs.SidebarRail, onClick: func() { a.setNav(navSidebar, false) }},
		{key: "nv-rl", label: L.SettingsNavRail(), active: a.prefs.NavLayout == navSidebar && a.prefs.SidebarRail, onClick: func() { a.setNav(navSidebar, true) }},
		{key: "nv-tb", label: L.SettingsNavTabs(), active: a.prefs.NavLayout == navTabs, onClick: func() { a.setNav(navTabs, false) }},
	})

	a.choiceRow(L.SettingsPlayerMode(), []choiceOpt{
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
	// App Lock (PIN) row.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(L.SettingsAppLock()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
			ui.Text(L.SettingsAppLockDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})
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
	a.lockSetupForm("st")

	// Blur covers row.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(L.SettingsPrivacyBlur()).Style(s.FontSize(14), s.TextColor(p.text), s.Grow(1))
		a.privacyToggleBtn("st-blur-btn", a.prefs.PrivacyBlur, func() { a.togglePrivacy() })
	})

	// Hide watch history on Home row.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(L.SettingsHideHistory()).Style(s.FontSize(14), s.TextColor(p.text), s.Grow(1))
		a.privacyToggleBtn("st-hide-hist", a.prefs.Lock.HideHistoryHome, func() {
			pr := a.prefs
			pr.Lock.HideHistoryHome = !pr.Lock.HideHistoryHome
			a.savePrefs(pr)
		})
	})

	// Blur covers on launch row.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(L.LockBlurOnStart()).Style(s.FontSize(14), s.TextColor(p.text), s.Grow(1))
		a.privacyToggleBtn("st-blur-start", a.prefs.Lock.BlurOnStart, func() {
			pr := a.prefs
			pr.Lock.BlurOnStart = !pr.Lock.BlurOnStart
			a.savePrefs(pr)
		})
	})

	// Idle auto-lock timeout choice.
	idleOpts := []choiceOpt{
		{key: "idle-0", label: L.LockIdleOff(), active: a.prefs.Lock.IdleMinutes <= 0, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 0; a.savePrefs(pr) }},
		{key: "idle-5", label: "5m", active: a.prefs.Lock.IdleMinutes == 5, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 5; a.savePrefs(pr) }},
		{key: "idle-15", label: "15m", active: a.prefs.Lock.IdleMinutes == 15, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 15; a.savePrefs(pr) }},
		{key: "idle-30", label: "30m", active: a.prefs.Lock.IdleMinutes == 30, onClick: func() { pr := a.prefs; pr.Lock.IdleMinutes = 30; a.savePrefs(pr) }},
	}
	a.choiceRow(L.LockIdleMinutes(), idleOpts)

	// Login autostart row (desktop only).
	if !isMobile {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(L.SettingsAutostart()).Style(s.FontSize(14), s.TextColor(p.text), s.Grow(1))
			a.privacyToggleBtn("st-autostart", a.prefs.Autostart, func() {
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
			})
		})
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(L.SettingsZeroTelemetry()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
		a.pill(L.SettingsSafeUpgrade(), p.success, p.successBg)
	})

	// Technical Diagnostics disclosure (only place internal info is shown).
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(14), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(L.SettingsDiagnostics()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			ui.Button(L.SettingsExportDiag()).Key("st-export-diag").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
				s.BorderWidth(1), s.BorderColor(p.border),
			).OnClick(func() {
				if a.node == nil {
					return
				}
				a.async(func() {
					b, err := a.node.ExportDiagnosticsBundle(a.ctx)
					a.later(func() {
						if err != nil {
							a.diagNotice = err.Error()
						} else {
							a.diagNotice = "Exported redacted diagnostics (" + b.ProductVersion + " · " + b.Platform + ")"
						}
					})
				})
			})
		})
		ui.Text(L.SettingsDiagVersion(version.Version, core.ProtocolVersion)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		addr := a.apiAddr
		if addr == "" {
			addr = "127.0.0.1"
		}
		ui.Text(L.SettingsDiagAPI(addr)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		ui.Text(L.SettingsDiagDB()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		if a.diagNotice != "" {
			ui.Text(a.diagNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
		}
	})
}

// privacyToggleBtn renders a consistent Enabled/Disabled pill toggle button
// for boolean rows in Privacy and Diagnostics settings.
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
	if lang != "" {
		mygo.App.SetLocale(lang)
	}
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
