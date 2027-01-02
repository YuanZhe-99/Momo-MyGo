package gui

import (
	"errors"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/privacy"
)

// enterLock discards window-only links and search results before the lock
// screen replaces the current view. Callers notify the window after the transition.
func (a *App) enterLock() {
	a.locked = true
	if a.stopRenderer != nil {
		a.bindPageRenderer(nil)
	}
	a.suspendPlayerLoads()
	if a.videoPlayer != nil {
		a.videoPlayer.Pause()
	}
	if ms := a.mobile; ms != nil && ms.playing && !ms.background && ms.exo != nil {
		ms.exo.Pause()
	}
	a.clearVerifications()
	a.cancelRefresh()
	a.leaveWebRoutes(true)
	a.nav.clearSearch()
	a.lockPINBuf = ""
	a.lockErr = ""
	a.downloadDraft = nil
	a.paletteOpen = false
	a.paletteWorks = nil
	a.paletteEntities = nil
	if a.paletteQuery != nil && a.paletteQuery.Peek() != "" {
		a.paletteQuery.Set("")
	}
}

// lockWall renders the full-window App Lock PIN overlay while keeping background sync and scheduled backups active.
func (a *App) lockWall() {
	a.region(func() any {
		type lk struct {
			buf   string
			err   string
			lang  string
			acc   string
			theme string
		}
		return lk{a.lockPINBuf, a.lockErr, a.effectiveLanguage(), a.prefs.Accent, a.prefs.Theme}
	}, func() {
		a.lockWallBody()
	})
}

func (a *App) lockWallBody() {
	p := a.pal()
	// Allow typing the PIN directly on desktop keyboards (0-9, Backspace, Enter).
	digits := []struct {
		k ui.Key
		d string
	}{
		{ui.Key0, "0"}, {ui.Key1, "1"}, {ui.Key2, "2"}, {ui.Key3, "3"}, {ui.Key4, "4"},
		{ui.Key5, "5"}, {ui.Key6, "6"}, {ui.Key7, "7"}, {ui.Key8, "8"}, {ui.Key9, "9"},
	}
	for _, kd := range digits {
		d := kd.d
		ui.Shortcut(0, kd.k, func() { a.pressLockKey(d) })
	}
	ui.Shortcut(0, ui.KeyBackspace, func() { a.pressLockKey("⌫") })
	ui.Shortcut(0, ui.KeyEnter, func() { a.attemptUnlock() })

	ui.Box().Key("lock-root").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(p.base),
	).Children(func() {
		ui.Column().Key("lock-wall").Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center),
			s.Padding(20),
		).Children(func() {
			ui.Column().Key("lock-card").Style(
				s.Width(s.Fill), s.MaxWidth(360), s.Padding(28, 26), s.Gap(14), s.Align(s.Center),
				s.Radius(radiusCard), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
				s.Shadow(paneShadow),
			).Children(func() {
				brandMark(44)
				ui.Text(L.LockTitle()).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(p.text), s.TextAlign(s.Center))
				ui.Text(L.LockSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.TextAlign(s.Center))

				// Dynamic PIN indicator dots (minimum 6, expands up to 12 when longer PIN typed).
				dotCount := 6
				if len(a.lockPINBuf) > dotCount {
					dotCount = len(a.lockPINBuf)
				}
				ui.Row().Key("lock-dots").Style(s.Gap(10), s.Padding(6, 0)).Children(func() {
					for i := 0; i < dotCount; i++ {
						col := p.border
						if i < len(a.lockPINBuf) {
							col = p.accent
						}
						ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(col))
					}
				})

				if a.lockErr != "" {
					ui.Text(a.lockErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger), s.TextAlign(s.Center))
				}

				// 3x4 keypad
				rows := [][]string{
					{"1", "2", "3"},
					{"4", "5", "6"},
					{"7", "8", "9"},
					{"C", "0", "⌫"},
				}
				ui.Column().Key("lock-pad").Style(s.Gap(8)).Children(func() {
					for ri, r := range rows {
						ui.Row().Key("pad-r-" + string(rune('0'+ri))).Style(s.Gap(10)).Children(func() {
							for _, d := range r {
								digit := d
								ui.Button(digit).Key("pad-"+digit).Style(
									s.Width(72), s.Height(44), s.Radius(10),
									s.Background(p.subtle), s.TextColor(p.text),
									s.BorderWidth(1), s.BorderColor(p.border),
								).OnClick(func() { a.pressLockKey(digit) })
							}
						})
					}
				})

				ui.Button(L.LockUnlock()).Key("lock-unlock-btn").Style(
					s.Width(s.Fill), s.Padding(8, 14), s.Radius(radiusCtl),
					s.Background(p.accent), s.TextColor(p.onAccent),
				).OnClick(func() { a.attemptUnlock() })

				if a.mobile != nil && a.mobile.host != nil {
					ui.Button(L.MobBiometricUnlock()).Key("lock-bio-btn").Style(
						s.Width(s.Fill), s.Padding(8, 14), s.Radius(radiusCtl),
						s.Background(p.subtle), s.TextColor(p.text),
						s.BorderWidth(1), s.BorderColor(p.border),
					).OnClick(func() {
						host := a.mobile.host
						a.async(func() {
							ok, _ := host.AuthenticateDevice(a.ctx, L.LockTitle(), L.LockSubtitle())
							a.laterQuiet(func() {
								if ok {
									a.locked = false
									a.resumeBrowser()
									a.Refresh()
									a.lockPINBuf = ""
									a.lockErr = ""
									a.touchActivity()
									a.changed()
									a.tray.refresh()
								}
							})
						})
					})
				}
				ui.Text(L.LockBackgroundSafe()).Style(s.FontSize(11), s.TextColor(p.muted), s.TextAlign(s.Center), s.PaddingTop(4))
			})
		})
		if ownWindowButtons && a.mobile == nil {
			ui.Row().Key("lock-win-bar").Style(
				s.Position(s.Absolute), s.Top(paneMargin+1), s.Left(0), s.Right(0),
				s.Height(paneHeaderH), s.Padding(0, paneMargin+1+12, 0, 0),
				s.Align(s.Center),
			).Children(func() {
				ui.Box().Style(s.Grow(1), s.Height(paneHeaderH)).DragWindow()
				a.windowButtons("lock-win", false)
			})
		}
	})
}

func (a *App) pressLockKey(key string) {
	switch key {
	case "C":
		a.lockPINBuf = ""
		a.lockErr = ""
	case "⌫", "<-":
		if len(a.lockPINBuf) > 0 {
			a.lockPINBuf = a.lockPINBuf[:len(a.lockPINBuf)-1]
		}
		a.lockErr = ""
	default:
		if len(a.lockPINBuf) < 12 {
			a.lockPINBuf += key
			a.lockErr = ""
		}
	}
	a.changed()
}

func (a *App) attemptUnlock() {
	pr := a.prefs
	ok, err := pr.Lock.VerifyPIN(a.lockPINBuf, time.Now().UTC())
	if errors.Is(err, privacy.ErrLockCooldown) {
		a.lockErr = L.LockCooldown()
		a.lockPINBuf = ""
		a.savePrefs(pr)
		return
	}
	if !ok {
		a.lockErr = L.LockWrongPIN()
		a.lockPINBuf = ""
		a.savePrefs(pr)
		return
	}
	a.locked = false
	a.resumeBrowser()
	a.Refresh()
	a.lockPINBuf = ""
	a.lockErr = ""
	a.touchActivity()
	a.savePrefs(pr)
}

// lockSetupForm renders the inline PIN creation (enable) or verification
// (disable) controls. Plaintext default PINs are never installed.
func (a *App) lockSetupForm(prefix string) {
	if a.lockSetupMode == "" {
		return
	}
	p := a.pal()
	ui.Column().Key(prefix+"-pin-form").Style(
		s.Width(s.Fill), s.Padding(12), s.Gap(8),
		s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		if a.lockSetupMode == "enable" {
			ui.Text(L.SettingsAppLock()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
			ui.TextInput(a.lockSetupFirst).Placeholder(L.LockPINPlaceholder()).Password(true).MaxLength(12).Key(prefix + "-pin-1").Style(s.Width(s.Fill))
			ui.TextInput(a.lockSetupConfirm).Placeholder(L.LockPINConfirm()).Password(true).MaxLength(12).Key(prefix + "-pin-2").Style(s.Width(s.Fill))
		} else {
			ui.Text(L.LockSubtitle()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
			ui.TextInput(a.lockSetupFirst).Placeholder(L.LockPINCurrent()).Password(true).MaxLength(12).Key(prefix + "-pin-cur").Style(s.Width(s.Fill))
		}
		if a.lockSetupErr != "" {
			ui.Text(a.lockSetupErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(L.ActionSave()).Key(prefix+"-pin-save").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
			).OnClick(func() { a.submitLockSetup() })
			ui.Button(L.ActionCancel()).Key(prefix+"-pin-cancel").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 12),
				s.BorderWidth(1), s.BorderColor(p.border),
			).OnClick(a.act(func() {
				a.lockSetupMode = ""
				a.lockSetupFirst.Set("")
				a.lockSetupConfirm.Set("")
				a.lockSetupErr = ""
			}))
			ui.Text(L.LockBackgroundSafe()).Style(s.FontSize(11), s.TextColor(p.muted), s.TextAlign(s.Center), s.PaddingTop(4))
		})
	})
}

func (a *App) submitLockSetup() {
	pr := a.prefs
	first := a.lockSetupFirst.Peek()
	confirm := a.lockSetupConfirm.Peek()
	if a.lockSetupMode == "enable" {
		if first != confirm {
			a.lockSetupErr = L.LockWrongPIN()
			a.changed()
			return
		}
		if err := pr.Lock.SetPIN(first); err != nil {
			a.lockSetupErr = uiErr(err)
			a.changed()
			return
		}
		a.lockSetupMode = ""
		a.lockSetupFirst.Set("")
		a.lockSetupConfirm.Set("")
		a.lockSetupErr = ""
		a.touchActivity()
		a.savePrefs(pr)
		return
	}
	if a.lockSetupMode == "disable" {
		ok, err := pr.Lock.VerifyPIN(first, time.Now().UTC())
		if errors.Is(err, privacy.ErrLockCooldown) {
			a.lockSetupErr = L.LockCooldown()
			a.savePrefs(pr)
			return
		}
		if !ok {
			a.lockSetupErr = L.LockWrongPIN()
			a.savePrefs(pr)
			return
		}
		pr.Lock.ClearPIN()
		a.locked = false
		a.lockSetupMode = ""
		a.lockSetupFirst.Set("")
		a.lockSetupConfirm.Set("")
		a.lockSetupErr = ""
		a.savePrefs(pr)
	}
}
