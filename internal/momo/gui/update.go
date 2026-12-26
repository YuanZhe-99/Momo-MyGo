package gui

import (
	"context"
	"math"
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
)

const appUpdateCheckInterval = 24 * time.Hour

// appUpdateLoop runs a background daily signed-update check on desktop builds
// where mygo.Updater is enabled (never in headless/development runs).
func (a *App) appUpdateLoop() {
	if runtime.GOOS == "android" || !mygo.Updater.Enabled() {
		return
	}
	select {
	case <-a.ctx.Done():
		return
	case <-time.After(15 * time.Second):
	}
	for {
		a.later(func() {
			if a.canReadPage() && !a.updateBusy && !a.updateInstalling {
				a.checkForUpdates(false)
			}
		})
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(appUpdateCheckInterval):
		}
	}
}

// checkForUpdates queries mygo.Updater for a newer signed release. When
// manual is true, up-to-date and failure notices are surfaced in Settings.
func (a *App) checkForUpdates(manual bool) {
	if runtime.GOOS == "android" || !mygo.Updater.Enabled() {
		if manual {
			a.updateNotice = L.SettingsUpdateStatusLocal("v" + version.Version)
			a.changed()
		}
		return
	}
	if a.updateBusy || a.updateInstalling {
		return
	}
	parent := a.ctx
	release := func() {}
	if !manual {
		var ok bool
		parent, release, ok = a.node.BackgroundWorkContext(a.ctx)
		if !ok {
			release()
			return
		}
	}
	a.updateBusy = true
	if manual {
		a.updateNotice = L.SettingsUpdateChecking()
	}
	a.changed()
	a.async(func() {
		defer release()
		ctx, cancel := context.WithTimeout(parent, time.Minute)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		a.later(func() {
			a.updateBusy = false
			if err != nil {
				if manual {
					a.updateNotice = L.SettingsUpdateFailed(uiErr(err))
				}
				return
			}
			a.appUpdate = up
			if up == nil {
				if manual {
					a.updateNotice = L.SettingsUpdateUpToDate("v" + version.Version)
				}
				return
			}
			a.updateNotice = L.SettingsUpdateAvailable(up.Version)
		})
	})
}

// installAppUpdate snapshots all three SQLite databases before installing the
// discovered signed update, aborting safely if the snapshot fails, then
// relaunches into the new version.
func (a *App) installAppUpdate() {
	up := a.appUpdate
	if up == nil || a.updateInstalling || a.node == nil || runtime.GOOS == "android" {
		return
	}
	a.updateInstalling = true
	a.updateProgress = 0
	a.updateNotice = L.SettingsUpdateInstalling("0")
	a.changed()
	a.async(func() {
		if _, err := updater.PrepareSafeUpgrade(a.ctx, a.node.Store(), a.dir, version.Version); err != nil {
			a.later(func() {
				a.updateInstalling = false
				a.updateNotice = L.SettingsUpdateFailed(uiErr(err))
			})
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Minute)
		defer cancel()
		err := up.Install(ctx, func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			pct := float64(downloaded) / float64(total)
			a.later(func() {
				a.updateProgress = pct
				a.updateNotice = L.SettingsUpdateInstalling(strconv.Itoa(int(math.Round(pct * 100))))
			})
		})
		if err != nil {
			a.later(func() {
				a.updateInstalling = false
				a.updateNotice = L.SettingsUpdateFailed(uiErr(err))
			})
			return
		}
		a.relaunch()
	})
}

// relaunch cleanly closes playback on the UI thread, cancels background work,
// releases the node and SQLite handles via shutdownHook, and asks MyGo to
// restart the process.
func (a *App) relaunch() {
	if a.window != nil {
		done := make(chan struct{})
		a.later(func() {
			defer close(done)
			a.quitting = true
			a.savePlayerProgress()
			a.closeVideoPlayer()
		})
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
	a.flushPlayerProgress(2 * time.Second)
	a.cancel()
	if a.shutdownHook != nil {
		a.shutdownHook()
	}
	if a.window != nil {
		mygo.App.Relaunch()
	}
}
