package gui

import (
	"github.com/YuanZhe-99/MyGo-UI/chrome"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// ownWindowButtons follows the platform's native caption policy.
var ownWindowButtons = chrome.OwnWindowButtons

// titleBarOptions preserves the application window dimensions and native backdrop.
func titleBarOptions(o mygo.WindowOptions) mygo.WindowOptions { return chrome.WindowOptions(o) }

// windowMaterial returns the platform backdrop for auxiliary surfaces.
func windowMaterial() mygo.Vibrancy { return chrome.WindowMaterial(runtime.GOOS) }

// titleRoom reserves space for native traffic lights.
func titleRoom() ui.TitleBar {
	if ownWindowButtons {
		return ui.TitleBar{}
	}
	return ui.Current().TitleBar().Get()
}

// titleBarMetrics aligns controls with native window buttons.
func titleBarMetrics(tb ui.TitleBar, baseH, controlH float32) (float32, float32, float32) {
	return chrome.TitleBarMetrics(tb, baseH, controlH)
}

// railWidth keeps the application rail clear of system controls.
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

// windowButtons draws Windows/Linux caption controls on the pane header or
// light-on-scrim above Settings.
func (a *App) windowButtons(key string, onScrim bool) {

	if !ownWindowButtons {
		return
	}
	ui.Row().Key(key+"-buttons").Style(s.Gap(winButtonGap), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		chrome.WindowButtons(key, a.window, onScrim,
			chrome.Caption[string]{Minimize: L.WindowMinimize(), Maximize: L.WindowMaximize(), Restore: L.WindowRestore(), Close: L.WindowClose()},
			chrome.Caption[*ui.SVG]{Minimize: winMin, Maximize: winMax, Restore: winRest, Close: winClose})
	})
}
