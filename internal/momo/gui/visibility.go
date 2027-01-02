package gui

import (
	"context"
	"runtime"

	"github.com/egoist/mygo"
)

// OnFirstForeground defers launch actions until the first visible window.
// Register before Focus, including when a login launch may stay in the tray.
func (a *App) OnFirstForeground(fn func()) { a.firstForeground = fn }

// observeWindow keeps player demand independent from main-page data demand.
func (a *App) observeWindow(w *mygo.Window, main bool) {
	set, release := a.demand.Attach(a.ctx, false)
	visible := func(on bool) {
		if !main {
			a.playerVisible = on
		}
		if !on && main != a.playerPopped {
			a.setPlaybackAwake(false)
		}
		if main && on != a.mainVisible {
			a.mainVisible = on
			if !on {
				a.cancelRefresh()
			} else if a.foreground && a.started {
				a.Refresh()
			}
		}
		set(on)
	}
	w.OnHide(func() { visible(false) })
	w.OnMinimize(func() { visible(false) })
	w.OnShow(func() { visible(!w.IsMinimized()) })
	w.OnRestore(func() { visible(w.IsVisible()) })
	w.OnClosed(func() { visible(false); release() })
	visible(w.IsVisible() && !w.IsMinimized())
}

// observePower keeps overlapping sleep and screen lock transitions independent.
func (a *App) observePower() {
	a.removePower = []func(){
		mygo.Power.OnSuspend(func() { a.suspended = true; a.syncForeground() }),
		mygo.Power.OnResume(func() { a.suspended = false; a.syncForeground() }),
		mygo.Power.OnLockScreen(func() { a.screenLocked = true; a.LockNow(); a.syncForeground() }),
		mygo.Power.OnUnlockScreen(func() { a.screenLocked = false; a.syncForeground() }),
	}
}

// syncForeground delegates discovery and catalog recovery to the node's resume loop.
func (a *App) syncForeground() {
	if a.node == nil || a.ctx.Err() != nil {
		return
	}
	on := a.foreground && !a.suspended && !a.screenLocked && !a.quitting
	a.syncKeepRunning()
	if !on {
		if a.suspended || a.screenLocked {
			if a.stopRenderer != nil {
				a.bindPageRenderer(nil)
				a.pauseWebPlayer()
			}
			a.clearVerifications()
		}
		a.cancelRefresh()
		a.setPlaybackAwake(false)
	}
	if on {
		a.resumeBrowser()
	}
	if a.node.BackgroundWorkAllowed() == on {
		return
	}
	if runtime.GOOS == "android" {
		if on {
			a.onMobileForeground()
		} else {
			a.onMobileBackground()
		}
	} else {
		a.node.SetForeground(on)
	}
	if on && a.firstForeground != nil {
		fn := a.firstForeground
		a.firstForeground = nil
		fn()
	}
	if on && a.started && a.mainVisible {
		a.Refresh()
	}
}

// canReadPage excludes tray-only, detached-only and suspended windows.
func (a *App) canReadPage() bool {
	if a.node == nil || a.ctx.Err() != nil || a.quitting || a.suspended || a.screenLocked {
		return false
	}
	if (a.liveDesktop || runtime.GOOS == "android") && (!a.mainVisible || a.locked) {
		return false
	}
	return a.node.BackgroundWorkAllowed()
}

// pageContext expires on navigation or main-window hide even if a player remains.
func (a *App) pageContext() (context.Context, context.CancelFunc, bool) {
	if a.pageCtx == nil {
		a.pageCtx, a.pageCancel = context.WithCancel(a.ctx)
	}
	return a.node.BackgroundWorkContext(a.pageCtx)
}

// runRead tracks foreground loaders through node shutdown without tracking relaunch itself.
func (a *App) runRead(fn func()) {
	if a.liveDesktop || runtime.GOOS == "android" {
		a.node.RunNodeTask(func(context.Context) { fn() })
		return
	}
	a.async(fn)
}
