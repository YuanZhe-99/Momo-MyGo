package gui

import (
	"context"
	"sync"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

// onMobileForeground reconnects even when Android reports no change to the current network.
func (a *App) onMobileForeground() {
	ms := a.ensureMobile()
	ms.background = false
	if ms.playing && ms.host != nil && ms.brightness > 0 && !a.locked {
		ms.host.SetWindowBrightness(ms.brightness)
	}
	a.syncMobileLibrary()
}

// syncMobileLibrary coalesces launch, network, resume and manual requests. Node events
// publish each computer's catalog as it arrives, independently of unreachable peers.
func (a *App) syncMobileLibrary() {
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
	ms.syncGen++
	gen := ms.syncGen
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
			if len(failed) < len(ids) {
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
		a.laterQuiet(func() {
			if ms.syncGen != gen || a.ctx.Err() != nil {
				return
			}
			ms.syncCancel = nil
			ms.refreshing.Set(false)
			a.Refresh()
		})
	})
}
