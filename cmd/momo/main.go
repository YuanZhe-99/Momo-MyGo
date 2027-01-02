// Command momo is Momo MyGo's unified PC node binary (client + server in one
// Go + MyGo application). Pass --headless to run the exact same core and local
// API server without opening a desktop window (including Linux servers, NAS,
// and Docker containers).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/gui"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	_ "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/platform"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
)

// main launches Momo MyGo as either a headless single-node daemon (--headless)
// or a native desktop/mobile application with decoupled tray and background API.
func main() {
	headless := flag.Bool("headless", false, "run without GUI window (same PC node core and API)")
	dataDir := flag.String("data-dir", os.Getenv("MOMO_DATA_DIR"), "override node data directory (e.g. /data in Docker)")
	profile := flag.String("profile", os.Getenv("MOMO_MYGO_PROFILE"), "isolated config/data profile name")
	listen := flag.String("listen", "", "override local API listen address (e.g. 127.0.0.1:0)")
	remoteAccess := flag.Bool("remote-access", false, "enable mTLS 1.3 peer listener and LAN mDNS discovery on startup")
	peerListen := flag.String("peer-listen", "", "override mTLS 1.3 peer listen address (default dynamic free port :0; e.g. 0.0.0.0:42891)")
	flag.Parse()

	var (
		dir string
		err error
	)
	if strings.TrimSpace(*dataDir) != "" {
		dir, err = filepath.Abs(strings.TrimSpace(*dataDir))
	} else {
		dir, err = config.DefaultDataDir(*profile)
	}
	if err != nil {
		log.Fatal(err)
	}

	// Acquire the desktop single-instance lock BEFORE opening SQLite or running
	// crash recovery so a second GUI launch (such as clicking a momo://pair deep
	// link) forwards its arguments to the running instance and exits cleanly.
	if !*headless {
		name := "Momo MyGo"
		if *profile != "" {
			name += " (" + *profile + ")"
		}
		mygo.App.SetName(name)
		mygo.App.SetVersion(version.Version)
		if runtime.GOOS != "android" && !mygo.App.RequestSingleInstanceLock() {
			return
		}
	}

	// Also acquire an OS-kernel-managed data-directory lock across both GUI and
	// --headless modes so a --headless daemon and a desktop window can never open
	// the same SQLite databases or peer listener concurrently.
	unlockDir, err := platform.LockDataDir(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = unlockDir() }()

	if !*headless {
		// If the updater rolled back to this binary after a failed upgrade,
		// restore the matching pre-upgrade SQLite snapshot before opening DBs.
		if mygo.Updater.RolledBack() != "" {
			snapDir := filepath.Join(dir, "upgrade-backup-"+version.Version)
			if st, serr := os.Stat(snapDir); serr == nil && st.IsDir() {
				if rerr := updater.RollbackUpgrade(snapDir, dir); rerr != nil {
					log.Printf("momo: upgrade rollback failed: %s", storage.RedactLog(rerr.Error()))
				}
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Wire the Android native network bridge BEFORE core.Open so MyGo-Network
	// uses MyGoIdentityProvider consensus, BridgeService Os.socketpair FDs, and
	// ConnectivityManager link snapshots from initial startup, and hot-updates
	// the node live whenever sibling NodeID consensus converges.
	var activeNode atomic.Pointer[core.Node]
	var pendingNodeID atomic.Value
	var androidBridgeCloser io.Closer
	registerAndroidBridge := func() bool {
		if androidBridgeCloser != nil {
			return true
		}
		h, herr := androidhost.NewHost()
		if herr != nil || h == nil {
			return false
		}
		androidBridgeCloser = androidhost.RegisterNetworkBridge(h, func(convergedID string) {
			if n := activeNode.Load(); n != nil {
				n.UpdateMyGoNodeID(convergedID)
			} else {
				pendingNodeID.Store(convergedID)
			}
		})
		return true
	}
	registerAndroidBridge()
	defer func() {
		if androidBridgeCloser != nil {
			_ = androidBridgeCloser.Close()
		}
	}()

	// Hold automatic lookups until the browser policy and credentials are in
	// place. A graphical launch may remain in the tray without a window.
	node, err := core.OpenWithForeground(ctx, dir, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	defer node.Close()
	if *headless {
		node.FetchEngine().SetPageRenderer(mediagui.NewHeadlessPageRenderer())
	} else {
		// A tray-only launch has no browser window yet. Keep website requests
		// on the browser path even before the first foreground activation.
		node.FetchEngine().SetPageRenderer(gui.UnavailablePage)
	}
	activeNode.Store(node)
	if converged, ok := pendingNodeID.Load().(string); ok && converged != "" {
		node.UpdateMyGoNodeID(converged)
	}

	if *remoteAccess || strings.TrimSpace(*peerListen) != "" {
		wantRemote := node.Config().RemoteAccessEnabled || *remoteAccess
		if err := node.SetRemoteAccess(ctx, wantRemote, *peerListen); err != nil {
			log.Fatal(err)
		}
	}

	// The daemon cannot answer a Keychain prompt. Set its process policy before
	// even probing the store, leaving graphical launches interactive.
	svc := platform.SecretServiceName()
	if *profile != "" || strings.TrimSpace(*dataDir) != "" {
		svc += "." + filepath.Base(dir)
	}
	ss := platform.NewSecretStore(svc)
	if (!*headless || momo.PrepareHeadlessSecrets()) && ss.IsAvailable() {
		node.SetSecretStore(&ss)
		node.LoadSavedFetchCredentials(ctx)
	}
	if err := gui.ImportOnlineFavorites(ctx, node); err != nil {
		log.Print("momo: could not import previous online favorites, original list retained")
	}
	if *headless {
		node.SetForeground(true)
	}

	netOpts := core.NetworkOptions{
		AppID:       "com.yuanzhe.momomygo",
		AppName:     "Momo MyGo",
		ServiceName: "momo",
	}
	if err := node.StartNetwork(netOpts); err != nil {
		log.Printf("momo: network manager startup warning: %s", storage.RedactLog(err.Error()))
	}

	addr := node.Config().ListenAddr
	if *listen != "" {
		addr = *listen
	}
	srv, err := momo.NewServer(node, os.Getenv("MOMO_API_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	if err := srv.Start(addr); err != nil {
		log.Fatal(err)
	}
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
	}()

	startAutoPair := func() {
		if uri := strings.TrimSpace(os.Getenv("MOMO_AUTOPAIR_URI")); uri != "" {
			node.RunBackgroundWork(func(ctx context.Context) {
				// PairWithPeer owns the initial catalog and userdata exchange.
				_, _ = node.PairWithPeer(ctx, uri, "", "")
			})
		}
	}

	if *headless {
		if err := node.Downloads.Start(ctx, "", nil); err != nil {
			log.Fatal("momo: download service unavailable")
		}
		startAutoPair()
		fmt.Printf("momo %s headless ready addr=%s remoteAccess=%v peerAddr=%s nodeId=%q\n",
			version.Version, srv.Addr(), node.Config().RemoteAccessEnabled, node.PeerListenAddr(), node.MyGoNodeIDFormatted())
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		return
	}

	app := gui.New(node, srv.Addr(), dir)
	app.OnFirstForeground(startAutoPair)
	app.SetDesktopRuntime(runtime.GOOS != "android")
	app.SetShutdownHook(func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
		if androidBridgeCloser != nil {
			_ = androidBridgeCloser.Close()
		}
		_ = node.Close()
		_ = unlockDir()
	})
	node.SetResourceProbe(func() core.ResourceSnapshot {
		return core.ResourceSnapshot{
			OnBattery: mygo.Power.IsOnBattery(),
			IdleTime:  mygo.Power.IdleTime(),
		}
	})
	gui.ApplyTheme(app.Prefs().Theme)
	if lang := app.Prefs().Language; lang != "" {
		mygo.App.SetLocale(lang)
	}
	app.OnLocaleChanged()
	forwardDeepLinkArgs := func(args []string) bool {
		for _, raw := range args {
			a := strings.TrimSpace(raw)
			if strings.HasPrefix(strings.ToLower(a), "momo://") {
				app.OpenDeepLink(a)
				return true
			}
		}
		return false
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if !forwardDeepLinkArgs(args) {
			app.Focus()
		}
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			app.Focus()
		}
	})
	mygo.App.OnOpenURL(func(uri string) {
		app.OpenDeepLink(uri)
	})
	mygo.App.WhenReady(func() {
		if runtime.GOOS == "android" {
			if androidBridgeCloser == nil && registerAndroidBridge() {
				node.RunNodeTask(func(ctx context.Context) {
					if ctx.Err() != nil {
						return
					}
					if err := node.StartNetwork(netOpts); err != nil {
						log.Printf("momo: network manager restart warning: %s", storage.RedactLog(err.Error()))
					}
				})
			}
		}
		app.OnLocaleChanged()
		// Queue initialization is asynchronous. Register it before a window can
		// mount the transfer panel and read platform callbacks.
		app.StartDownloads()
		startHidden := false
		if runtime.GOOS != "android" {
			mygo.Updater.ConfirmStart()
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{Role: mygo.RoleAppMenu},
				{Role: mygo.RoleEditMenu},
				{Role: mygo.RoleWindowMenu},
			}))
			tray := app.NewTray()
			startHidden = app.Prefs().StartInTray(mygo.App.WasOpenedAtLogin(), tray != nil)
		}
		if !forwardDeepLinkArgs(flag.Args()) {
			if !startHidden {
				app.Focus()
			} else if runtime.GOOS == "darwin" && app.Prefs().HideDockWhenClosed {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
		}
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { app.BeforeQuit() })
		mygo.App.OnLocaleChanged(func(string) { app.OnLocaleChanged() })
		app.Start()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	app.Stop()
}
