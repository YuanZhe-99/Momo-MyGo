package gui

import (
	"errors"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/privacy"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// lockWall renders the full-window App Lock PIN overlay matching
// design/AppLock.html while keeping background sync and scheduled backups active.
func (a *App) lockWall() {
	p := a.pal()
	ui.Column().Key("lock-wall").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center),
		s.Background(p.base),
	).Children(func() {
		ui.Column().Key("lock-card").Style(
			s.Width(360), s.Padding(28, 26), s.Gap(14), s.Align(s.Center),
			s.Radius(radiusCard), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
		).Children(func() {
			ui.Box().Style(s.Width(42), s.Height(42), s.Radius(12), s.Background(p.accent))
			ui.Text(L.LockTitle()).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(p.text))
			ui.Text(L.LockSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))

			// 6-dot PIN indicator.
			ui.Row().Key("lock-dots").Style(s.Gap(10), s.Padding(6, 0)).Children(func() {
				for i := 0; i < 6; i++ {
					col := p.border
					if i < len(a.lockPINBuf) {
						col = p.accent
					}
					ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(col))
				}
			})

			if a.lockErr != "" {
				ui.Text(a.lockErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
			}

			// 3x4 keypad matching design/AppLock.html.
			rows := [][]string{
				{"1", "2", "3"},
				{"4", "5", "6"},
				{"7", "8", "9"},
				{"C", "0", "<-"},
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
						a.later(func() {
							if ok {
								a.locked = false
								a.lockPINBuf = ""
								a.lockErr = ""
							}
						})
					})
				})
			}
		})
	})
}

func (a *App) pressLockKey(key string) {
	switch key {
	case "C":
		a.lockPINBuf = ""
		a.lockErr = ""
	case "<-":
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
	ok, err := a.prefs.Lock.VerifyPIN(a.lockPINBuf, time.Now().UTC())
	if errors.Is(err, privacy.ErrLockCooldown) {
		a.lockErr = L.LockCooldown()
		a.lockPINBuf = ""
		a.changed()
		return
	}
	if !ok {
		a.lockErr = L.LockWrongPIN()
		a.lockPINBuf = ""
		a.changed()
		return
	}
	a.locked = false
	a.lockPINBuf = ""
	a.lockErr = ""
	a.changed()
}
