// Command momo is Momo MyGo's unified PC node binary (client + server in one
// Go + MyGo application). Pass --headless to run the exact same core and local
// API server without opening a desktop window.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"github.com/YuanZhe-99/Momo-MyGo/internal/config"
	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/gui"
	"github.com/YuanZhe-99/Momo-MyGo/internal/platform"
	"github.com/YuanZhe-99/Momo-MyGo/internal/server"
	"github.com/YuanZhe-99/Momo-MyGo/internal/updater"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	_ "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// main launches Momo MyGo as either a headless single-node daemon (--headless)
// or a native desktop application with decoupled tray and background API.
func main() {
	headless := flag.Bool("headless", false, "run without GUI window (same PC node core and API)")
	profile := flag.String("profile", os.Getenv("MOMO_MYGO_PROFILE"), "isolated config/data profile name")
	listen := flag.String("listen", "", "override loopback API listen address (e.g. 127.0.0.1:0)")
	flag.Parse()

	dir, err := config.DefaultDataDir(*profile)
	if err != nil {
		log.Fatal(err)
	}

	// Acquire the desktop single-instance lock BEFORE opening SQLite or running
	// crash recovery so a second launch (e.g. clicking a momo://pair deep link)
	// never touches live databases or steals the peer listener port.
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
		// If the updater rolled back to this binary after a failed upgrade,
		// restore the matching pre-upgrade SQLite snapshot before opening DBs.
		if mygo.Updater.RolledBack() != "" {
			snapDir := filepath.Join(dir, "upgrade-backup-"+version.Version)
			if st, serr := os.Stat(snapDir); serr == nil && st.IsDir() {
				_ = updater.RollbackUpgrade(snapDir, dir)
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node, err := core.Open(ctx, dir, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer node.Close()

	// Wire OS credential storage (scoped by profile when isolated) and power
	// status hooks only for real app launches so unit tests never touch host
	// keychains.
	svc := platform.SecretServiceName
	if *profile != "" {
		svc += "." + filepath.Base(dir)
	}
	ss := platform.NewSecretStore(svc)
	node.SetSecretStore(&ss)
	node.LoadSavedFetchCredentials(ctx)

	addr := node.Config().ListenAddr
	if *listen != "" {
		addr = *listen
	}
	srv := server.New(node)
	if err := srv.Start(addr); err != nil {
		log.Fatal(err)
	}
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
	}()

	if *headless {
		fmt.Printf("momo %s headless ready addr=%s remoteAccess=%v\n",
			version.Version, srv.Addr(), node.Config().RemoteAccessEnabled)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		return
	}

	app := gui.New(node, srv.Addr(), dir)
	app.SetShutdownHook(func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
		_ = node.Close()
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
	mygo.App.OnSecondInstance(func([]string, string) { app.Focus() })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			if runtime.GOOS == "android" || !app.Prefs().StartMinimized {
				app.Focus()
			} else if runtime.GOOS == "darwin" && app.Prefs().HideDockWhenClosed {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
		}
	})
	mygo.App.OnOpenURL(func(uri string) {
		app.OpenDeepLink(uri)
	})
	mygo.App.WhenReady(func() {
		if runtime.GOOS != "android" {
			mygo.Updater.ConfirmStart()
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{Role: mygo.RoleAppMenu},
				{Role: mygo.RoleEditMenu},
				{Role: mygo.RoleWindowMenu},
			}))
			app.NewTray()
		}
		if uri := os.Getenv("MOMO_AUTOPAIR_URI"); uri != "" {
			go func() {
				if _, err := node.PairWithPeer(ctx, uri, "", ""); err == nil {
					_, _ = node.SyncAllPeers(ctx)
					_, _ = node.SyncUserdataAllPeers(ctx)
				}
			}()
		}
		mygo.Power.OnResume(func() {
			go node.SyncCycle(ctx)
		})
		mygo.Power.OnLockScreen(func() {
			app.LockNow()
		})
		mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
			if st.Online {
				go node.SyncCycle(ctx)
			}
		})
		if runtime.GOOS == "android" || !app.Prefs().StartMinimized {
			app.Focus()
		} else if runtime.GOOS == "darwin" && app.Prefs().HideDockWhenClosed {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		}
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { app.BeforeQuit() })
		mygo.App.OnLocaleChanged(func(string) { app.RefreshTray() })
		app.Start()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	app.Stop()
}
