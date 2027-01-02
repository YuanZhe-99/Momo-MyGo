package gui

import (
	"context"
	"strings"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// onMobileForeground restores brightness and delegates automatic recovery to the node.
func (a *App) onMobileForeground() {
	ms := a.ensureMobile()
	ms.background = false
	a.resumeBrowser()
	if ms.playing && ms.host != nil && ms.brightness > 0 && !a.locked {
		ms.host.SetWindowBrightness(ms.brightness)
	}
	if a.node != nil {
		a.node.SetForeground(true)
		a.node.RunBackgroundWork(func(context.Context) { a.node.RefreshMyGoNodeID() })
	}
	// Embedded mobile views without a running application own their initial sync.
	if !a.started && a.window == nil {
		a.syncMobileLibrary()
	}
}

// mobileConnectionBar reports live activity without blocking local browsing or search.
func (a *App) mobileConnectionBar(mc mobileColors) {
	show(a, func() core.CatalogRecovery {
		if a.node == nil || a.locked || a.mobile.background {
			return core.CatalogRecovery{}
		}
		return a.node.CatalogRecovery()
	}, func(state core.CatalogRecovery) {
		var text string
		switch {
		case state.Updating > 0:
			text = L.PhoneConnUpdating()
		case state.Connecting > 0:
			text = L.PhoneConnConnecting()
		case state.Unavailable > 0 && state.Ready > 0:
			text = L.PhoneConnPartial()
		case state.Unavailable > 0:
			text = L.PhoneConnUnavailable()
		default:
			return
		}
		const inset, gap, label, spinner = 16, 8, 13, 14
		ui.Row().Key("mobile-connection").Style(s.Width(s.Fill), s.Padding(gap, inset), s.Gap(gap), s.NoShrink(true), s.Align(s.Center), s.Background(mc.SecondaryContainer)).Children(func() {
			if state.Connecting+state.Updating > 0 {
				ui.Spinner().Style(s.Width(spinner), s.Height(spinner), s.NoShrink(true), s.TextColor(mc.OnSecondaryContainer))
			}
			ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.FontSize(label), s.TextColor(mc.OnSecondaryContainer))
		})
	})
}

// syncMobileLibrary lets pull-to-refresh join the node's current catalog work.
func (a *App) syncMobileLibrary() {
	a.syncMobileLibraryWithFeedback(false)
}

// syncMobileLibraryWithFeedback waits for catalog results only. Devices shows
// a summary while the library uses the connection bar and pull indicator.
func (a *App) syncMobileLibraryWithFeedback(manual bool) {
	ms := a.ensureMobile()
	if a.node == nil || ms.background || a.locked {
		ms.refreshing.Set(false)
		return
	}
	if ms.syncCancel != nil {
		return
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		ms.refreshing.Set(false)
		return
	}
	ms.syncCancel = cancel
	ms.mobSyncBusy = true
	ms.syncGen++
	gen := ms.syncGen
	if manual {
		a.changed()
	}
	a.runRead(func() {
		summary, err := a.node.RefreshPairedCatalogs(ctx)
		a.laterQuiet(func() {
			defer cancel()
			if ms.syncGen != gen || a.ctx.Err() != nil {
				return
			}
			ms.syncCancel = nil
			ms.mobSyncBusy = false
			ms.refreshing.Set(false)
			if ctx.Err() != nil || ms.background || a.locked || err != nil {
				a.changed()
				return
			}
			syncedCount, offlineCount := summary.PeersSynced, summary.PeersOffline
			if manual && syncedCount+offlineCount > 0 {
				switch {
				case syncedCount == 0 && offlineCount > 0:
					ms.nodesNotice = L.NodesSyncAllOfflineNotice()
					ms.nodesNoticeTone = "warn"
				case offlineCount > 0:
					ms.nodesNotice = L.NodesSyncPartialNotice(syncedCount, offlineCount)
					ms.nodesNoticeTone = "warn"
				default:
					ms.nodesNotice = L.NodesSyncCompleteNotice(syncedCount)
					ms.nodesNoticeTone = "ok"
				}
			}
			if !a.started || syncedCount+offlineCount == 0 {
				a.Refresh()
			} else {
				a.changed()
			}
		})
	})
}

// mobileProbePeer probes peerID from the Android Devices tab with busy state
// and explicit latency/reachability feedback.
func (a *App) mobileProbePeer(peerID identity.NodeID) {
	ms := a.ensureMobile()
	if a.node == nil || peerID == "" || ms.probingPeer[peerID] {
		return
	}
	peerName := a.peerNameByID(peerID)
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	ms.probingPeer[peerID] = true
	a.changed()
	a.runRead(func() {
		rtt, err := a.node.ProbePeer(ctx, peerID)
		var addr string
		if err == nil {
			if rec, gerr := a.node.Store().GetPairedPeer(ctx, peerID); gerr == nil {
				addr = rec.Address
				if strings.TrimSpace(rec.DisplayName) != "" {
					peerName = rec.DisplayName
				}
			}
		}
		a.later(func() {
			delete(ms.probingPeer, peerID)
			defer cancel()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				ms.nodesNotice = L.NodesProbeOfflineNotice(peerName, uiErr(err))
				ms.nodesNoticeTone = "danger"
			} else {
				ms.nodesNotice = L.NodesProbeOnlineNotice(peerName, rtt, addr)
				ms.nodesNoticeTone = "ok"
			}
			a.refreshNow(loadPeers)
		})
	})
}
