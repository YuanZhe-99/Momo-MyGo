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

	node, err := core.Open(ctx, dir, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer node.Close()
	activeNode.Store(node)
	if converged, ok := pendingNodeID.Load().(string); ok && converged != "" {
		node.UpdateMyGoNodeID(converged)
	}
	if runtime.GOOS == "android" && androidBridgeCloser != nil {
		node.RefreshMyGoNodeID()
	}

	if *remoteAccess || strings.TrimSpace(*peerListen) != "" {
		wantRemote := node.Config().RemoteAccessEnabled || *remoteAccess
		if err := node.SetRemoteAccess(ctx, wantRemote, *peerListen); err != nil {
			log.Fatal(err)
		}
	}

	// Wire OS credential storage (scoped by profile or custom data dir) only for
	// real app launches so unit tests never touch host keychains.
	svc := platform.SecretServiceName()
	if *profile != "" || strings.TrimSpace(*dataDir) != "" {
		svc += "." + filepath.Base(dir)
	}
	ss := platform.NewSecretStore(svc)
	if ss.IsAvailable() {
		node.SetSecretStore(&ss)
		node.LoadSavedFetchCredentials(ctx)
	}

	netOpts := core.NetworkOptions{
		AppID:       "com.yuanzhe.momomygo",
		AppName:     "Momo MyGo",
		ServiceName: "momo",
	}
	if err := node.StartNetwork(netOpts); err != nil {
		log.Printf("momo: network manager startup warning: %s", storage.RedactLog(err.Error()))
	}
	if runtime.GOOS == "android" && !*headless {
		node.SetForeground(true)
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
			go func() {
				if _, err := node.PairWithPeer(ctx, uri, "", ""); err == nil {
					_, _ = node.SyncAllPeers(ctx)
					_, _ = node.SyncUserdataAllPeers(ctx)
				}
			}()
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
			node.SetForeground(true)
			if androidBridgeCloser == nil && registerAndroidBridge() {
				go func() {
					node.RefreshMyGoNodeID()
					if err := node.StartNetwork(netOpts); err != nil {
						log.Printf("momo: network manager restart warning: %s", storage.RedactLog(err.Error()))
					}
				}()
			} else {
				go node.RefreshMyGoNodeID()
			}
		}
		app.OnLocaleChanged()
		app.StartDownloads()
		if runtime.GOOS != "android" {
			mygo.Updater.ConfirmStart()
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{Role: mygo.RoleAppMenu},
				{Role: mygo.RoleEditMenu},
				{Role: mygo.RoleWindowMenu},
			}))
			app.NewTray()
		}
		startAutoPair()
		if runtime.GOOS != "android" {
			mygo.Power.OnResume(func() { go node.SyncCycle(ctx) })
			mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
				if st.Online {
					go node.SyncCycle(ctx)
				}
			})
		}
		mygo.Power.OnLockScreen(func() {
			app.LockNow()
		})
		startHidden := runtime.GOOS != "android" && (app.Prefs().StartMinimized || mygo.App.WasOpenedAtLogin())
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
