package momo

import (
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	"github.com/YuanZhe-99/MyGo-MediaCore/backup"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestPairedOnlineFavorites exchanges private selections over real paired listeners without a library.
func TestPairedOnlineFavorites(t *testing.T) {
	for _, kind := range []string{storage.DeviceKindDesktop, storage.DeviceKindMobile} {
		t.Run(kind, func(t *testing.T) {
			ctx, clock := t.Context(), newSyncTestClock()
			pc := openSyncNode(t, t.TempDir(), clock, true)
			other := openSyncNode(t, t.TempDir(), clock, false)
			// Pair with routine recovery paused. An automatic pull can otherwise
			// commit before the explicit push, then notify only after its own reply.
			// Keep both real listeners active to test the inbound push in isolation.
			pc.SetForeground(false)
			other.SetForeground(false)
			other.PeerServer().SetDeviceKind(kind)
			if err := other.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
				t.Fatal(err)
			}
			pairCoreNodes(t, pc, other)
			remote, err := pc.Store().GetPairedPeer(ctx, other.Config().NodeID)
			if err != nil || remote.DeviceKind != kind || !remote.CanSyncUserdata {
				t.Fatalf("pairing kind=%q granted=%v err=%v", remote.DeviceKind, remote.CanSyncUserdata, err)
			}
			check := func(n *core.Node, want ...storage.OnlineFavorite) {
				t.Helper()
				got, err := n.Store().ListOnlineFavorites(ctx)
				if err != nil || !slices.Equal(got, want) {
					t.Fatalf("got %v, want %v, err=%v", got, want, err)
				}
			}
			// The receiving view already holds an empty snapshot and never imports a legacy file.
			check(other)
			openedAt := other.Store().OnlineFavoritesRevision()
			var local, inbound atomic.Int32
			defer pc.SubscribeChanges(func(c core.Change) {
				if c.Kind&core.DataChanged != 0 && pc.Store().OnlineFavoritesRevision() > 0 {
					local.Add(1)
				}
			})()
			defer other.SubscribeChanges(func(c core.Change) {
				if c.Kind&core.DataChanged != 0 && other.Store().OnlineFavoritesRevision() > openedAt {
					inbound.Add(1)
				}
			})()
			f := storage.OnlineFavorite{Ref: online.Ref{AdapterID: webmedia.Jable, ItemID: "demo-01"}, Title: "Late shift / Part 2", Code: "DEMO-01", Duration: 5 * time.Minute}
			g := f
			g.Ref.AdapterID, g.Title = webmedia.MissAV, "Story = Part 1"
			if kind == storage.DeviceKindMobile {
				for _, row := range []storage.OnlineFavorite{g, f} {
					if err := pc.SetOnlineFavorite(ctx, row, true); err != nil {
						t.Fatal(err)
					}
				}
			} else if err := pc.ImportOnlineFavorites(ctx, []storage.OnlineFavorite{f, g}); err != nil {
				t.Fatal(err)
			}
			if local.Load() == 0 {
				t.Fatal("missing local change notification")
			}
			if sent, err := backup.PushUserdataToPeer(ctx, pc.Store(), pc.PeerIdentity(), remote); err != nil || sent != 2 {
				t.Fatalf("explicit push applied %d of 2 favorites: %v", sent, err)
			}
			check(other, f, g)
			if pending, err := pc.Store().OnlineFavoritesPending(ctx, remote.NodeID); err != nil || pending {
				t.Fatalf("acknowledged push still pending: %v, %v", pending, err)
			}
			if inbound.Load() == 0 {
				t.Fatal("missing inbound change notification")
			}
			// With the PC disconnected, a mobile selection and removal survive until the next pull.
			if err := pc.SetRemoteAccess(ctx, false, ""); err != nil {
				t.Fatal(err)
			}
			if err := other.SetOnlineFavorite(ctx, f, false); err != nil {
				t.Fatal(err)
			}
			h := f
			h.Ref.ItemID = "demo-02"
			if err := other.SetOnlineFavorite(ctx, h, true); err != nil {
				t.Fatal(err)
			}
			check(other, h, g)
			if err := pc.SetRemoteAccess(ctx, true, ""); err != nil {
				t.Fatal(err)
			}
			pc.SetForeground(true)
			if _, err := pc.SyncAllPeers(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := pc.SyncUserdataAllPeers(ctx); err != nil {
				t.Fatal(err)
			}
			if err := pc.ImportOnlineFavorites(ctx, []storage.OnlineFavorite{f, g}); err != nil {
				t.Fatal(err)
			}
			check(pc, h, g)
			if err := pc.RevokePeer(ctx, remote.NodeID); err != nil {
				t.Fatal(err)
			}
			if err := pc.SetOnlineFavorite(ctx, h, false); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.PushUserdataToPeer(ctx, pc.Store(), pc.PeerIdentity(), remote); !errors.Is(err, backup.ErrUserdataForbidden) {
				t.Fatalf("stale pairing push: %v", err)
			}
			check(other, h, g)
		})
	}
}

// TestOnlineFavoriteSourcePolicy rejects unsupported adapters and category slugs before any write.
func TestOnlineFavoriteSourcePolicy(t *testing.T) {
	n := openSyncNode(t, t.TempDir(), newSyncTestClock(), false)
	for _, ref := range []online.Ref{{AdapterID: "unknown", ItemID: "demo-02"}, {AdapterID: webmedia.MissAV, ItemID: "category"}, {AdapterID: webmedia.Jable, ItemID: "a"}} {
		if err := n.SetOnlineFavorite(t.Context(), storage.OnlineFavorite{Ref: ref, Title: "Example"}, true); !errors.Is(err, online.ErrInvalid) {
			t.Fatalf("unsupported reference %v: %v", ref, err)
		}
	}
}
