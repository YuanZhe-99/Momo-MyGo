package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"

	"github.com/egoist/mygo"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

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
		IconIsTemplate: runtime.GOOS == "darwin",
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

func trayIconPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	c := color.NRGBA{R: 240, G: 98, B: 126, A: 255}
	for y := 3; y < 13; y++ {
		for x := 3; x < 13; x++ {
			dx, dy := x-8, y-8
			if dx*dx+dy*dy <= 22 {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
