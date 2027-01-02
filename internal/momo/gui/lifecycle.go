package gui

import (
	"runtime"
	"strings"
	"time"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/egoist/mygo/ui"
)

// Start subscribes to node changes and loads initial data for visible surfaces.
func (a *App) Start() {
	if a.node == nil || a.started {
		return
	}
	a.started = true
	if a.hasDesktopRuntime() || runtime.GOOS == "android" {
		a.observePower()
	}
	a.unsub = a.node.SubscribeChanges(func(change core.Change) {
		if a.ctx.Err() != nil || !a.node.BackgroundWorkAllowed() {
			return
		}
		if a.later != nil {
			a.pendingChangeKinds.Or(uint32(change.Kind))
			if !a.subNotifyQueued.CompareAndSwap(false, true) {
				return
			}
			a.laterQuiet(func() {
				a.subNotifyQueued.Store(false)
				a.requestNodeChange(core.ChangeKind(a.pendingChangeKinds.Swap(0)))
			})
			return
		}
		a.requestNodeChange(change.Kind)
	})
	a.unsubSyncProg = a.node.SubscribeSyncProgress(func(transfers []peersync.TransferProgress) {
		cp := append([]peersync.TransferProgress(nil), transfers...)
		if a.later != nil {
			a.laterQuiet(func() {
				if a.started {
					a.applySyncTransfers(cp)
				}
			})
			return
		}
		a.applySyncTransfers(cp)
	})
	a.node.SetTaskNotifier(func(kind, title, status string, count int) {
		a.sendTaskNotification(kind, title, status, count)
		if a.node.BackgroundWorkAllowed() {
			a.laterQuiet(func() {
				if !a.started {
					return
				}
				d := loadTasks | loadStatus
				switch kind {
				case "scan", "fetch", "organize", "import":
					d |= loadLibraries | loadCatalog | loadReview | loadImport | loadOrganize | loadDetail
				case "sync":
					d |= loadSync | loadCatalog | loadPeers
				case "backup":
					d |= loadBackup | loadSnapshots
				case "optimizer", "optimize", "av1":
					d |= loadOptimizer
				}
				a.requestDomains(d & a.visibleDomains())
			})
		}
	})
	a.node.SetPeerRevokedNotifier(func(nodeID identity.NodeID, displayName string) {
		handle := func() {
			a.stopPeerPlayback(nodeID)
			name := strings.TrimSpace(displayName)
			if name == "" {
				name = L.ScopeAnotherDevice()
			}
			msg := L.NodesPeerUnpairedNotice(name)
			a.setSyncNotice("info", msg)
			a.coverBitmaps = map[string]*ui.Bitmap{}
			sst := a.getSettingsState()
			if sst.removePeerID == nodeID {
				sst.removePeerID = ""
				sst.removePeerConfirmed = false
				sst.removePeerBusy = false
				sst.removePeerDowngradeBusy = false
			}
			if sst.downgradePeerID == nodeID {
				sst.downgradePeerID = ""
				sst.downgradeLibID = ""
				sst.downgradeBusy = false
			}
			if sst.editPeerAddrID == nodeID {
				sst.editPeerAddrID = ""
				sst.editPeerAddrName = ""
				sst.editPeerAddrErr = ""
			}
			if a.mobile != nil {
				delete(a.mobile.peerPerms, nodeID)
				if a.mobile.confirmRemovePeerID == nodeID {
					a.mobile.confirmRemovePeerID = ""
				}
				a.mobile.nodesNotice = msg
				a.mobile.nodesNoticeTone = "info"
				a.mobileRefreshCacheStats()
			}
			a.Refresh()
		}
		if a.later != nil {
			a.later(handle)
			return
		}
		handle()
	})
	a.applySyncTransfersQuiet(a.node.SyncProgress())
	a.armIdleLock()
	if a.hasDesktopRuntime() {
		go a.appUpdateLoop()
	}
	a.Refresh()
}

// syncKeepRunning samples live activity when a queued progress update arrives.
// Display rows can outlive the request or arrive after cleanup.
func (a *App) syncKeepRunning() {
	if a.node == nil || !a.hasDesktopRuntime() {
		return
	}
	engine := a.node.PeerSync()
	a.setTransferRunning(engine != nil && engine.HasActiveTransfer())
}

// setTransferRunning balances one desktop throughput request across transfers.
func (a *App) setTransferRunning(active bool) {
	want := active && !a.suspended && !a.screenLocked && !a.quitting && a.ctx.Err() == nil
	if want && a.keepRun == nil {
		a.keepRun = a.keepRunningFn(L.AppTitle())
	} else if !want && a.keepRun != nil {
		a.keepRun()
		a.keepRun = nil
	}
}

// setPlaybackAwake balances one display request across playback ticks and UI rebuilds.
// Active sync transfers own a separate throughput request.
func (a *App) setPlaybackAwake(on bool) {
	on = on && !a.suspended && !a.screenLocked && !a.locked && !a.quitting && a.ctx.Err() == nil
	if a.liveDesktop {
		on = on && (a.playerPopped && a.playerVisible || !a.playerPopped && a.mainVisible)
	}
	if on && a.playAwake == nil && a.keepAwakeFn != nil {
		a.playAwake = a.keepAwakeFn(L.PlayerTitle(), true)
	} else if !on && a.playAwake != nil {
		a.playAwake()
		a.playAwake = nil
	}
}

// armIdleLock schedules the configured privacy deadline without polling the tray.
func (a *App) armIdleLock() {
	if a.idleTimer != nil {
		a.idleTimer.Stop()
		a.idleTimer = nil
	}
	lock := a.prefs.Lock
	if !a.started || a.locked || !lock.Enabled || lock.IdleMinutes <= 0 || lock.PINHashHex == "" || (!a.hasDesktopRuntime() && runtime.GOOS != "android") {
		return
	}
	delay := time.Until(a.lastActivity.Add(time.Duration(lock.IdleMinutes) * time.Minute))
	a.idleTimer = time.AfterFunc(delay, func() {
		a.laterQuiet(func() {
			if a.started && a.checkIdleLock(time.Now().UTC()) {
				a.cancelRefresh()
				a.changed()
				a.tray.refresh()
			}
		})
	})
}

// checkIdleLock transitions the app into the locked state when the idle
// threshold has elapsed and reports whether a.locked changed.
func (a *App) checkIdleLock(now time.Time) bool {
	if !a.locked && a.prefs.Lock.Enabled && a.prefs.Lock.PINHashHex != "" && a.prefs.Lock.ShouldIdleLock(a.lastActivity, now) {
		a.setPlaybackAwake(false)
		a.enterLock()
		return true
	}
	return false
}

// Stop unsubscribes from node events, flushes any active playback progress,
// closes video players, and cancels background work.
func (a *App) Stop() {
	if a.stopRenderer != nil {
		a.bindPageRenderer(nil)
	}
	a.clearVerifications()
	a.leaveWebRoutes(true)
	a.clearInvite()
	if st := a.getSettingsState(); st.stopCopyNotice != nil {
		st.stopCopyNotice()
		st.stopCopyNotice = nil
	}
	a.started = false
	if a.node != nil && a.unsub != nil {
		a.node.SetTaskNotifier(nil)
		a.node.SetPeerRevokedNotifier(nil)
	}
	a.armIdleLock()
	for _, off := range a.removePower {
		off()
	}
	a.removePower = nil
	a.cancelRefresh()
	a.savePlayerProgressSync()
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	if a.unsubSyncProg != nil {
		a.unsubSyncProg()
		a.unsubSyncProg = nil
	}
	if a.keepRun != nil {
		a.keepRun()
		a.keepRun = nil
	}
	a.closeVideoPlayer()
	a.closeMobileExo()
	a.flushPlayerProgress(2 * time.Second)
	a.cancel()
}
