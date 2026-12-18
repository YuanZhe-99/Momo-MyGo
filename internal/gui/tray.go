package gui

import (
	_ "embed"
	"fmt"
	"runtime"

	"github.com/egoist/mygo"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// trayIconDarwinPNG and trayIconDesktopPNG hold supersampled black-and-transparent
// monochrome peach template PNGs matching design/frame.js and design/Tray.html.
// MyGo sizes macOS menu bar items to 18 pt (36x36 is exact 2x Retina) and adapts
// template PNGs to dark/light bars on macOS, Windows, and Linux automatically.
//
//go:embed assets/tray-darwin.png
var trayIconDarwinPNG []byte

//go:embed assets/tray.png
var trayIconDesktopPNG []byte

// Tray owns the system tray / menu bar status icon and dynamic status menu
// matching design/Tray.html.
type Tray struct {
	app  *App
	tray *mygo.Tray
	last string
}

// NewTray initializes the desktop status icon on the main thread.
// Returns: nil when the host desktop does not support a system tray.
func (a *App) NewTray() *Tray {
	t, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIconPNG(),
		IconIsTemplate: true,
		ToolTip:        L.AppTitle(),
	})
	if err != nil {
		return nil
	}
	tr := &Tray{app: a, tray: t}
	t.OnClick(func() { a.Focus() })
	a.tray = tr
	tr.refresh()
	return tr
}

func (t *Tray) refresh() {
	if t == nil {
		return
	}
	a := t.app
	runningTasks := 0
	for _, tk := range a.tasks {
		if tk.Status == "running" {
			runningTasks++
		}
	}
	netLabel := L.StatusLocalOnly()
	if a.peerOverview.RemoteAccessEnabled {
		netLabel = L.StatPeersSummary(a.status.OnlinePeers, len(a.peerOverview.Paired))
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%v|%v|%d|%d",
		L.TrayOpen(), L.TrayPrivacy(), L.TrayQuit(), netLabel,
		a.prefs.PrivacyBlur, a.prefs.Lock.Enabled, a.status.ReviewPending, runningTasks)
	if key == t.last {
		return
	}
	t.last = key
	t.tray.SetToolTip(L.AppTitle() + " · " + netLabel)

	items := []*mygo.MenuItem{
		{Label: L.AppTitle() + " · " + netLabel, Disabled: true},
		mygo.Separator(),
		{Label: L.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Focus() }},
	}
	if a.status.ReviewPending > 0 {
		items = append(items, &mygo.MenuItem{
			Label: L.TrayReviewPending(fmt.Sprintf("%d", a.status.ReviewPending)),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageReview)
				a.Focus()
			},
		})
	}
	if runningTasks > 0 {
		items = append(items, &mygo.MenuItem{
			Label: fmt.Sprintf("%s (%d)", L.NavTasks(), runningTasks),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageTasks)
				a.Focus()
			},
		})
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label:   L.TrayPrivacy(),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.prefs.PrivacyBlur,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.togglePrivacy() },
		},
	)
	if a.prefs.Lock.Enabled {
		items = append(items, &mygo.MenuItem{
			Label: L.TrayLockApp(),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.LockNow() },
		})
	}
	items = append(items,
		&mygo.MenuItem{
			Label: L.NavSettings(),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.settingsOpen = true
				a.Focus()
				a.changed()
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{Label: L.TrayQuit(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Quit() }},
	)
	t.tray.SetMenu(mygo.NewMenu(items))
}

// trayIconPNG returns the embedded monochrome peach template PNG for the
// current desktop platform's system tray or menu bar.
// Returns: 36x36 PNG bytes on darwin (2x Retina for MyGo's 18 pt status item)
// and 48x48 PNG bytes on Windows/Linux.
func trayIconPNG() []byte {
	return trayIconPNGForOS(runtime.GOOS)
}

// trayIconPNGForOS selects the embedded black-and-transparent template PNG for
// the given runtime.GOOS value so tests can inspect every desktop asset.
// Inputs: goos is a Go OS name such as "darwin", "windows", or "linux".
// Returns: encoded RGBA PNG bytes with black ink (#000000) and smooth alpha.
func trayIconPNGForOS(goos string) []byte {
	if goos == "darwin" {
		return trayIconDarwinPNG
	}
	return trayIconDesktopPNG
}
