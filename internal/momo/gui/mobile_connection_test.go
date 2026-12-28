package gui

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-Network/bridge"
	"github.com/egoist/mygo/ui"
)

// TestStartedMobileCatalog exercises the subscriber path after a real pairing,
// cold start and resume. A second computer holds its manifest until cancellation.
func TestStartedMobileCatalog(t *testing.T) {
	ctx := t.Context()
	pc, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if err := pc.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	if err := pc.SetDisplayName(ctx, "Library PC"); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	lib, err := pc.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Shared", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	add := func(code string) {
		t.Helper()
		if _, _, _, err := pc.RegisterWork(ctx, core.RegisterWorkInput{LibraryID: lib.LibraryID, RootPath: root, RelPath: code + ".mp4", RawCode: code, Title: code}); err != nil {
			t.Fatal(err)
		}
	}
	add("TEST-101")
	dir := t.TempDir()
	slowID := identity.NewNodeID()
	entered := make(chan struct{}, 4)
	blocked := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/peer/v1/catalog/manifest" {
			select {
			case entered <- struct{}{}:
			case <-r.Context().Done():
				return
			}
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	blocked.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert}
	blocked.StartTLS()
	defer blocked.Close()
	launch := func(cold bool) {
		n, err := core.OpenWithForeground(ctx, dir, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		defer n.Close()
		if cold {
			add("TEST-102")
			if err := n.Store().UpsertPairedPeer(ctx, storage.PairedPeer{NodeID: slowID, DisplayName: "Slow PC", Address: blocked.Listener.Addr().String(), CertSHA256: peer.CertFingerprintHex(blocked.Certificate().Raw)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := n.StartNetwork(core.NetworkOptions{MobileClient: true, BackgroundPolicy: bridge.BackgroundSuspend}); err != nil {
			t.Fatal(err)
		}
		a := New(n, "", dir)
		defer a.Stop()
		posts := make(chan func(), 256)
		a.later = func(fn func()) {
			select {
			case posts <- fn:
			case <-a.ctx.Done():
			}
		}
		a.async = func(fn func()) { fn() }
		a.ensureMobile()
		a.Start()
		started := time.Now()
		a.onMobileForeground()
		if !cold {
			if n.CatalogRecovery() != (core.CatalogRecovery{}) {
				t.Fatal("unpaired phone started a connection")
			}
			invite, err := pc.CreatePairingInvite(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := n.PairWithPeer(ctx, invite.URI, "", ""); err != nil {
				t.Fatal(err)
			}
		}
		waitPage := func(total int, inbound bool) {
			t.Helper()
			deadline := time.NewTimer(6 * time.Second)
			defer deadline.Stop()
			for a.catalogPage.Total != total || len(a.catalogPage.Items) == 0 || a.catalogPage.Items[0].OnlinePeerCount != 1 {
				select {
				case fn := <-posts:
					a.runOnMain(fn)
				case <-deadline.C:
					t.Fatalf("wanted %d works before manual refresh, got %d with %+v", total, a.catalogPage.Total, n.CatalogRecovery())
				}
			}
			t.Logf("%d works visible in %s before manual refresh", total, time.Since(started))
			if _, listening := n.PeerServer().ListenerTCP(); listening != inbound || n.Config().RemoteAccessEnabled != inbound {
				t.Fatal("foreground recovery changed the inbound policy")
			}
		}
		if !cold {
			waitPage(1, false)
			return
		}
		waitPage(2, false)
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("other computer was not contacted")
		}
		if n.CatalogRecovery().Connecting != 1 {
			t.Fatal("slow request ended before page was available")
		}
		for name, size := range map[string][2]float32{"connection-phone": {390, 844}, "connection-fold": {900, 720}} {
			func() {
				tt := ui.NewTester(a.MobileView, size[0], size[1])
				defer tt.Close()
				tt.SetLocale("en")
				tt.Frame()
				shoot(t, tt, name)
			}()
		}
		a.onMobileBackground()
		add("TEST-103")
		started = time.Now()
		a.onMobileForeground()
		waitPage(3, false)
		if err := n.RevokePeer(ctx, slowID); err != nil {
			t.Fatal(err)
		}
		a.onMobileBackground()
		if err := n.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		add("TEST-104")
		started = time.Now()
		a.onMobileForeground()
		waitPage(4, true)
		a.syncMobileLibrary()
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		for a.mobile.mobSyncBusy {
			select {
			case fn := <-posts:
				a.runOnMain(fn)
			case <-deadline.C:
				t.Fatal("manual refresh did not finish")
			}
		}
		if a.catalogPage.Total != 4 || n.CatalogRecovery() != (core.CatalogRecovery{Ready: 1}) {
			t.Fatalf("pull-to-refresh changed availability or retried a removed computer: %+v", n.CatalogRecovery())
		}
		a.onMobileBackground()
	}
	launch(false)
	launch(true)
}
