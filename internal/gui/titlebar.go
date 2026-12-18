package gui

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

var ownWindowButtons = runtime.GOOS == "windows" || runtime.GOOS == "linux"

// titleBarOptions configures the frameless window chrome shared by Kyokai,
// Nextcloud MyGo, and Momo MyGo.
func titleBarOptions(o mygo.WindowOptions) mygo.WindowOptions {
	o.TitleBarStyle = mygo.TitleBarHiddenInset
	o.HideWindowButtons = ownWindowButtons
	o.Vibrancy = windowMaterial()
	return o
}

func windowMaterial() mygo.Vibrancy {
	switch runtime.GOOS {
	case "windows":
		return mygo.VibrancyMica
	case "darwin":
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}

func titleRoom() ui.TitleBar {
	if ownWindowButtons {
		return ui.TitleBar{}
	}
	return ui.Current().TitleBar().Get()
}

func titleBarMetrics(tb ui.TitleBar, baseH, controlH float32) (height, topPad, bottomPad float32) {
	if tb.Bottom <= 0 {
		pad := max((baseH-controlH)/2, 0)
		return baseH, pad, pad
	}
	centre := tb.Bottom - trafficLightDia/2
	topPad = max(centre-controlH/2, 4)
	height = max(baseH, topPad+controlH+4)
	return height, topPad, height - topPad - controlH
}

func railWidth(tb ui.TitleBar) float32 {
	if tb.Left > 0 {
		return max(railWMac, tb.Left+4)
	}
	return railW
}

func topBarHeight() float32 {
	if runtime.GOOS == "darwin" {
		return topBarHMac
	}
	return topBarH
}

func paneTop(tb ui.TitleBar) float32 {
	if tb.Bottom <= 0 {
		return paneMargin
	}
	return min(max(tb.Bottom-trafficLightDia/2-paneHeaderH/2, 0), paneMargin)
}

// paneHeadMetrics sizes the pane's header when it shares the macOS traffic
// lights' row, subtracting paneTop and the floating pane's 1 pt top border.
func paneHeadMetrics(tb ui.TitleBar) (height, topPad, bottomPad float32) {
	if tb.Bottom > 0 {
		tb.Bottom -= paneTop(tb) + 1
	}
	return titleBarMetrics(tb, paneHeaderH, paneButton)
}

// windowButtons draws Windows/Linux caption controls on the pane header or
// light-on-scrim above Settings.
func (a *App) windowButtons(key string, onScrim bool) {
	if !ownWindowButtons {
		return
	}
	p := a.pal()
	win := a.window
	var maximized *ui.Signal[bool]
	if win != nil {
		maximized = syncedSignal(func() bool {
			ui.Current().Size().Get()
			return win.IsMaximized()
		})
	} else {
		maximized = ui.NewSignal(false)
	}
	btn := func(name string, glyph *ui.SVG, label string, onClick func()) ui.Element {
		fg, hover, hoverFg := p.text, p.hover, p.text
		if onScrim {
			fg, hover, hoverFg = s.Hex("#F4F4F5"), s.RGBA(255, 255, 255, 0.14), s.Hex("#F4F4F5")
		}
		if name == "close" {
			hover, hoverFg = s.Hex("#C42B1C"), s.Hex("#FFFFFF")
		}
		return ui.ButtonBase().Key(key+"-"+name).Group().Label(label).Tooltip(label).
			Style(s.Width(winButtonW), s.Height(winButtonH), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(hover))).
			Children(func() {
				ui.Icon(glyph).Style(s.Width(winGlyph), s.Height(winGlyph), s.TextColor(fg), s.GroupHover(s.TextColor(hoverFg)))
			}).OnClick(onClick)
	}
	if !onScrim && key != "lock-win" {
		ui.Box().Style(s.Width(1), s.Height(18), s.NoShrink(true), s.Margin(0, 6), s.Background(p.border))
	}
	ui.Row().Key(key+"-buttons").Style(s.Gap(winButtonGap), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		btn("min", winMin, L.WindowMinimize(), func() {
			if win != nil {
				win.Minimize()
			}
		})
		ui.Show(func() bool { return !maximized.Get() }, func() {
			btn("max", winMax, L.WindowMaximize(), func() {
				if win != nil {
					win.Maximize()
					maximized.Set(true)
				}
			})
		})
		ui.Show(func() bool { return maximized.Get() }, func() {
			btn("restore", winRest, L.WindowRestore(), func() {
				if win != nil {
					win.Unmaximize()
					maximized.Set(false)
				}
			})
		})
		btn("close", winClose, L.WindowClose(), func() {
			a.handleClose()
		})
	})
}
