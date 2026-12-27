package gui

import (
	_ "embed"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// trayIconDarwinPNG and trayIconDesktopPNG hold supersampled black-and-transparent
// monochrome peach template PNGs matching design/frame.js and design/Tray.html.
// MyGo sizes macOS menu bar items to 18 pt (36x36 is exact 2x Retina) and adapts
// template PNGs to dark/light bars on macOS, Windows, and Linux automatically.
//
//go:embed assets/tray-darwin.png
var trayIconDarwinPNG []byte

//go:embed assets/tray.png
var trayIconDesktopPNG []byte

// Tray owns the system tray / menu bar status icon and dynamic status menu
// matching design/Tray.html.
type Tray struct {
	app  *App
	tray *mygo.Tray
	menu *mygo.Menu
	last string
}

// NewTray initializes the desktop status icon on the main thread.
// Returns: nil when the host desktop does not support a system tray.
func (a *App) NewTray() *Tray {
	t, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIconPNG(),
		IconIsTemplate: true,
		ToolTip:        L.AppTitle(),
	})
	if err != nil {
		return nil
	}
	tr := &Tray{app: a, tray: t}
	t.OnClick(func() { a.Focus() })
	if runtime.GOOS != "linux" {
		t.OnRightClick(func() {
			tr.refresh()
			t.SetMenu(tr.menu)
			defer t.SetMenu(nil)
			t.PopUpMenu()
		})
	}
	a.tray = tr
	tr.refresh()
	return tr
}

// refresh rebuilds changed status items. Linux needs an exported menu even
// when closed. Other platforms attach it on demand to preserve primary clicks.
func (t *Tray) refresh() {
	if t == nil {
		return
	}
	a := t.app
	var activeTasks []storage.TaskRecord
	syncTaskRunning := false
	for _, tk := range a.tasks {
		if tk.Status == "running" {
			activeTasks = append(activeTasks, tk)
			if tk.Kind == "sync" || tk.Kind == "backup" {
				syncTaskRunning = true
			}
		}
	}
	syncTransfers := a.syncTransfersSnapshot()
	syncActive, syncPct, syncDet, _, _, _, _ := aggregateSyncTransfers(syncTransfers)
	syncRunning := syncTaskRunning || syncActive
	remoteOn := a.remoteAccessEnabled() || len(a.peerOverview.Paired) > 0
	statusLabel := L.TrayStatusLocalOnly()
	switch {
	case len(a.syncWarnings) > 0:
		statusLabel = L.TrayStatusPausedWarning()
	case syncActive && syncDet:
		statusLabel = L.SyncStateSyncingPct(syncPct)
	case syncRunning:
		statusLabel = L.TrayStatusSyncing()
	case remoteOn:
		statusLabel = L.TrayStatusSynced()
	}
	devicesLabel := ""
	if remoteOn {
		devicesLabel = L.TrayDevicesOnline(a.status.OnlinePeers)
	}

	var keyBuf strings.Builder
	fmt.Fprintf(&keyBuf, "%s|%s|%s|%s|%s|%s|%s|%v|%v|%v|%d|%d",
		L.TrayOpen(), L.TrayPrivacy(), L.TraySettings(), L.ActionLock(), L.ActionQuit(),
		statusLabel, devicesLabel, a.prefs.PrivacyBlur, a.prefs.Lock.Enabled, a.scanning,
		a.status.ReviewPending, len(a.syncWarnings))
	for i := 0; i < len(activeTasks) && i < 3; i++ {
		fmt.Fprintf(&keyBuf, "|%s:%s:%d", activeTasks[i].TaskID, activeTasks[i].Kind, activeTasks[i].ProgressPct)
	}
	for i := 0; i < len(syncTransfers) && i < 3; i++ {
		tr := syncTransfers[i]
		fmt.Fprintf(&keyBuf, "|x:%s:%s:%s:%d", tr.LibraryID, tr.PeerNodeID, tr.Direction, tr.Percent)
	}
	key := keyBuf.String()
	if key == t.last {
		return
	}
	t.last = key
	t.tray.SetToolTip(L.AppTitle() + " · " + statusLabel)

	items := []*mygo.MenuItem{
		{Label: L.AppTitle() + " · " + statusLabel, Disabled: true},
	}
	if devicesLabel != "" {
		items = append(items, &mygo.MenuItem{
			Label: L.NavDevices() + " · " + devicesLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageNodes)
				a.Focus()
			},
		})
	}
	if a.status.ReviewPending > 0 {
		items = append(items, mygo.Separator(), &mygo.MenuItem{
			Label: L.TrayReviewPending(strconv.Itoa(a.status.ReviewPending)),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageReview)
				a.Focus()
			},
		})
	}
	if len(activeTasks) > 0 || len(syncTransfers) > 0 || a.scanning {
		items = append(items, mygo.Separator(), &mygo.MenuItem{
			Label:    L.TrayActiveSection(),
			Disabled: true,
		})
		shown := 0
		for _, tk := range activeTasks {
			if shown >= 3 {
				break
			}
			lbl, target := trayTaskLabel(tk)
			items = append(items, &mygo.MenuItem{
				Label: lbl,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.navigateTo(target)
					a.Focus()
				},
			})
			shown++
		}
		for _, tr := range syncTransfers {
			if shown >= 3 {
				break
			}
			// Avoid duplicating a receive transfer already shown via Task Center.
			if syncTaskRunning && tr.Direction == peersync.TransferDirectionReceive {
				continue
			}
			dirLabel := L.SyncDirReceiving()
			if tr.Direction == peersync.TransferDirectionSend {
				dirLabel = L.SyncDirSending()
			}
			lbl := L.NavSync() + " · " + dirLabel
			if _, pctText := transferDeterminatePct(tr); pctText != "" {
				lbl += " · " + pctText
			}
			items = append(items, &mygo.MenuItem{
				Label: lbl,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.navigateTo(pageBackup)
					a.Focus()
				},
			})
			shown++
		}
		if shown == 0 && a.scanning {
			items = append(items, &mygo.MenuItem{
				Label: L.ActionScanning(),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.navigateTo(pageTasks)
					a.Focus()
				},
			})
		}
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: L.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Focus() }},
		&mygo.MenuItem{
			Label: L.NavSync(),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageBackup)
				a.Focus()
			},
		},
		&mygo.MenuItem{
			Label: L.NavDevices(),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.navigateTo(pageNodes)
				a.Focus()
			},
		},
	)
	if a.prefs.Lock.Enabled {
		items = append(items, &mygo.MenuItem{
			Label: L.ActionLock(),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.LockNow() },
		})
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: L.TraySettings(),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.openSettingsSheet()
				a.Focus()
				a.changed()
			},
		},
		&mygo.MenuItem{
			Label:   L.TrayPrivacy(),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.prefs.PrivacyBlur,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.togglePrivacy() },
		},
		mygo.Separator(),
		&mygo.MenuItem{Label: L.ActionQuit(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Quit() }},
	)
	t.menu = mygo.NewMenu(items)
	if runtime.GOOS == "linux" {
		t.tray.SetMenu(t.menu)
	}
}

// trayTaskLabel returns a localized, privacy-safe label (never raw media titles
// or paths) and destination page for a running background task in the tray.
func trayTaskLabel(tk storage.TaskRecord) (string, page) {
	label, target := L.NavTasks(), pageTasks
	switch tk.Kind {
	case "scan":
		label, target = L.ActionScanning(), pageTasks
	case "sync", "backup":
		label, target = L.NavSync(), pageBackup
	case "optimizer", "av1":
		label, target = L.NavOptimizer(), pageOptimizer
	}
	if tk.ProgressPct > 0 && tk.ProgressPct <= 100 {
		return fmt.Sprintf("%s · %d%%", label, tk.ProgressPct), target
	}
	return label, target
}

// trayIconPNG returns the embedded monochrome peach template PNG for the
// current desktop platform's system tray or menu bar.
// Returns: 36x36 PNG bytes on darwin (2x Retina for MyGo's 18 pt status item)
// and 48x48 PNG bytes on Windows/Linux.
func trayIconPNG() []byte {
	return trayIconPNGForOS(runtime.GOOS)
}

// trayIconPNGForOS selects the embedded black-and-transparent template PNG for
// the given runtime.GOOS value so tests can inspect every desktop asset.
// Inputs: goos is a Go OS name such as "darwin", "windows", or "linux".
// Returns: encoded RGBA PNG bytes with black ink (#000000) and smooth alpha.
func trayIconPNGForOS(goos string) []byte {
	if goos == "darwin" {
		return trayIconDarwinPNG
	}
	return trayIconDesktopPNG
}
