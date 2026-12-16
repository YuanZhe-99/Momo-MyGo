package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/egoist/mygo"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// Tray owns the system tray / menu bar status icon and menu.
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
	key := L.TrayOpen() + L.TrayPrivacy() + L.TrayQuit()
	if key == t.last {
		return
	}
	t.last = key
	t.tray.SetToolTip(L.AppTitle())
	t.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: L.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Focus() }},
		{Label: L.TrayPrivacy(), Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePrivacy() }},
		mygo.Separator(),
		{Label: L.TrayQuit(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Quit() }},
	}))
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
