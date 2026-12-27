package gui

import (
	"time"
)

// defaultRefreshCoalesceInterval bounds trailing-edge bursts of background
// node notifications in live desktop/Android runtimes so a noisy hub or rapid
// event stream never piles up concurrent SQLite or network-endpoint refreshes.
const defaultRefreshCoalesceInterval = 80 * time.Millisecond

// openSettingsSheet starts a fresh search on the general page.
func (a *App) openSettingsSheet() {
	if a.locked || a.hasOverlayOpen() {
		return
	}
	a.getSettingsState().returning = false
	a.selectSetting(settingsTabGeneral, "")
	a.refreshNow(loadSnapshots | loadLibraries | loadSync | loadFetch | loadPeers)
}

// refreshResults confines filter, search and pagination changes to the active list.
func (a *App) refreshResults() {
	switch a.page {
	case pageHistory:
		a.refreshNow(loadHistory | loadContinue)
	case pageFavorites:
		a.refreshNow(loadFavorites | loadLists)
	default:
		a.refreshNow(loadCatalog)
	}
}

// Refresh reloads the current route. Embedded views can switch pages directly
// without window navigation, so their explicit refresh seeds all local panels.
func (a *App) Refresh() {
	d := a.visibleDomains()
	if !a.liveDesktop && a.window == nil {
		d = loadAll
		if a.visibleDomains()&loadDetail == 0 {
			d &^= loadDetail
		}
	}
	a.refreshNow(d)
}

// cancelRefresh invalidates queued results even if a new surface opens immediately.
func (a *App) cancelRefresh() {
	if a.pageCancel != nil {
		a.pageCancel()
		a.pageCtx = nil
		a.pageCancel = nil
	}
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
	a.discoveryPending = false
	a.refreshActive = 0
	if a.refreshCancel != nil {
		a.refreshCancel()
		a.refreshCancel = nil
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	a.refreshTimerGen++
	if a.refreshTimer != nil {
		a.refreshTimer.Stop()
		a.refreshTimer = nil
	}
	a.refreshDomains = 0
	a.refreshPending = false
	a.refreshPendingImmediate = false
}

// refreshNow supersedes obsolete route reads and keeps one trailing request.
func (a *App) refreshNow(d dataDomains) {
	if !a.canReadPage() {
		return
	}
	if a.refreshCancel != nil {
		a.refreshCancel()
	}
	a.refreshMu.Lock()
	a.refreshDomains |= d | a.refreshActive
	if a.refreshInFlight {
		a.refreshPending = true
		a.refreshPendingImmediate = true
		a.refreshMu.Unlock()
		return
	}
	a.refreshInFlight = true
	a.refreshPending = false
	a.refreshPendingImmediate = false
	oldTimer := a.refreshTimer
	a.refreshTimer = nil
	a.refreshTimerGen++
	a.refreshMu.Unlock()
	if oldTimer != nil {
		oldTimer.Stop()
	}
	a.runRefresh()
}

// requestSubscriberRefresh coalesces background node.Subscribe notifications
// onto the single-flight Refresh pipeline, applying trailing-edge debouncing
// during bursts while keeping the first idle notification immediate.
func (a *App) requestSubscriberRefresh() {
	a.requestDomains(loadChanges)
}

// requestDomains merges typed task events with pending notification reads.
func (a *App) requestDomains(domains dataDomains) {
	if !a.canReadPage() {
		return
	}
	a.refreshMu.Lock()
	a.refreshDomains |= domains
	if a.refreshInFlight {
		a.refreshPending = true
		a.refreshMu.Unlock()
		return
	}
	if a.refreshMinInterval > 0 && !a.lastRefreshDone.IsZero() {
		if elapsed := time.Since(a.lastRefreshDone); elapsed < a.refreshMinInterval {
			a.refreshPending = true
			if a.refreshTimer == nil {
				a.armRefreshTimerLocked(a.refreshMinInterval - elapsed)
			}
			a.refreshMu.Unlock()
			return
		}
	}
	a.refreshInFlight = true
	a.refreshPending = false
	a.refreshPendingImmediate = false
	oldTimer := a.refreshTimer
	a.refreshTimer = nil
	a.refreshTimerGen++
	a.refreshMu.Unlock()
	if oldTimer != nil {
		oldTimer.Stop()
	}
	a.runRefresh()
}

// armRefreshTimerLocked schedules one trailing notification under refreshMu.
func (a *App) armRefreshTimerLocked(delay time.Duration) {
	if delay < time.Millisecond {
		delay = time.Millisecond
	}
	if a.refreshTimer != nil {
		a.refreshTimer.Stop()
	}
	a.refreshTimerGen++
	gen := a.refreshTimerGen
	later := a.later
	a.refreshTimer = time.AfterFunc(delay, func() {
		if a.ctx.Err() != nil {
			return
		}
		if later != nil {
			later(func() {
				a.skipAutoChange = true
				a.fireCoalescedRefresh(gen)
			})
			return
		}
		a.fireCoalescedRefresh(gen)
	})
}

// fireCoalescedRefresh ignores timers invalidated by navigation or explicit reads.
func (a *App) fireCoalescedRefresh(gen uint64) {
	if a.node == nil || a.ctx.Err() != nil {
		return
	}
	a.refreshMu.Lock()
	if gen != a.refreshTimerGen {
		a.refreshMu.Unlock()
		return
	}
	a.refreshTimer = nil
	if a.refreshInFlight || !a.refreshPending {
		a.refreshMu.Unlock()
		return
	}
	a.refreshPending = false
	a.refreshPendingImmediate = false
	a.refreshInFlight = true
	a.refreshMu.Unlock()
	a.runRefresh()
}

// finishRefresh releases the worker slot and drains outstanding domain requests.
func (a *App) finishRefresh(completed bool) {
	a.refreshActive = 0
	a.refreshMu.Lock()
	a.refreshInFlight = false
	if completed {
		a.lastRefreshDone = time.Now()
	}
	if !a.refreshPending || a.node == nil || a.ctx.Err() != nil {
		a.refreshPending = false
		a.refreshPendingImmediate = false
		a.refreshMu.Unlock()
		return
	}
	if a.refreshPendingImmediate || a.refreshMinInterval <= 0 {
		a.refreshPending = false
		a.refreshPendingImmediate = false
		a.refreshInFlight = true
		oldTimer := a.refreshTimer
		a.refreshTimer = nil
		a.refreshTimerGen++
		a.refreshMu.Unlock()
		if oldTimer != nil {
			oldTimer.Stop()
		}
		a.runRefresh()
		return
	}
	a.armRefreshTimerLocked(a.refreshMinInterval)
	a.refreshMu.Unlock()
}
