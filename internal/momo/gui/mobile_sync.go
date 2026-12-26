package gui

import (
	"context"
	"strings"
	"sync"
	"time"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

// onMobileForeground reconnects even when Android reports no change to the current network,
// restores active bridge/overlay lifecycle, and refreshes Android sibling NodeID consensus
// plus on-demand peer discovery so live updates take effect immediately.
func (a *App) onMobileForeground() {
	ms := a.ensureMobile()
	ms.background = false
	if ms.playing && ms.host != nil && ms.brightness > 0 && !a.locked {
		ms.host.SetWindowBrightness(ms.brightness)
	}
	if a.node != nil {
		a.node.SetForeground(true)
		a.async(func() {
			a.node.RefreshMyGoNodeID()
		})
		a.refreshDiscoveryAsync()
	}
	a.syncMobileLibrary()
}

// syncMobileLibrary coalesces launch, network, resume and manual requests. Node events
// publish each computer's catalog as it arrives, independently of unreachable peers.
func (a *App) syncMobileLibrary() {
	a.syncMobileLibraryWithFeedback(false)
}

// syncMobileLibraryWithFeedback runs the coalesced mobile peer catalog and
// userdata sync, reflecting live busy state on Devices and posting a concise
// result notice when initiated manually by the user.
func (a *App) syncMobileLibraryWithFeedback(manual bool) {
	ms := a.ensureMobile()
	if a.node == nil || ms.background {
		ms.refreshing.Set(false)
		return
	}
	if ms.syncCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	ms.syncCancel = cancel
	ms.mobSyncBusy = true
	ms.syncGen++
	gen := ms.syncGen
	if manual {
		a.changed()
	}
	a.async(func() {
		defer cancel()
		a.node.RefreshPeerAddresses(ctx)
		paired, _ := a.node.Store().ListPairedPeers(ctx)
		var ids []identity.NodeID
		for _, p := range paired {
			if len(p.EffectiveAddresses()) != 0 {
				ids = append(ids, p.NodeID)
			}
		}
		totalPeers := len(ids)
		syncedCount := 0
		for round := 0; round < 2 && len(ids) > 0; round++ {
			if round > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
				}
				a.node.RefreshPeerAddresses(ctx)
			}
			failed := make(chan identity.NodeID, len(ids))
			var wg sync.WaitGroup
			slots := make(chan struct{}, 4)
			for _, id := range ids {
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					wg.Wait()
					return
				}
				wg.Go(func() {
					defer func() { <-slots }()
					pctx, stop := context.WithTimeout(ctx, 15*time.Second)
					defer stop()
					if _, err := a.node.SyncPeer(pctx, id); err != nil {
						failed <- id
					}
				})
			}
			wg.Wait()
			close(failed)
			if ctx.Err() != nil {
				return
			}
			roundFailed := len(failed)
			roundSynced := len(ids) - roundFailed
			syncedCount += roundSynced
			if roundSynced > 0 {
				a.laterQuiet(func() {
					if ms.syncGen == gen {
						a.clearMissingCovers()
						a.mobileRefreshPeerPerms()
					}
				})
				uctx, stop := context.WithTimeout(ctx, 12*time.Second)
				_, _ = a.node.SyncUserdataAllPeers(uctx)
				_, _ = a.node.PushUserdataAllPeers(uctx)
				stop()
			}
			ids = nil
			for id := range failed {
				ids = append(ids, id)
			}
		}
		offlineCount := max(0, totalPeers-syncedCount)
		a.laterQuiet(func() {
			if ms.syncGen != gen || a.ctx.Err() != nil {
				return
			}
			ms.syncCancel = nil
			ms.mobSyncBusy = false
			ms.refreshing.Set(false)
			if manual && totalPeers > 0 {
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
			a.Refresh()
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
	ms.probingPeer[peerID] = true
	a.changed()
	a.async(func() {
		rtt, err := a.node.ProbePeer(a.ctx, peerID)
		var addr string
		if err == nil {
			if rec, gerr := a.node.Store().GetPairedPeer(a.ctx, peerID); gerr == nil {
				addr = rec.Address
				if strings.TrimSpace(rec.DisplayName) != "" {
					peerName = rec.DisplayName
				}
			}
		}
		a.later(func() {
			delete(ms.probingPeer, peerID)
			if err != nil {
				ms.nodesNotice = L.NodesProbeOfflineNotice(peerName, uiErr(err))
				ms.nodesNoticeTone = "danger"
			} else {
				ms.nodesNotice = L.NodesProbeOnlineNotice(peerName, rtt, addr)
				ms.nodesNoticeTone = "ok"
			}
			a.Refresh()
		})
	})
}
