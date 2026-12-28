package gui

import (
	"strings"
	"testing"
	"time"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// TestDownloadGrantSwitch verifies that paired devices automatically receive
// streaming, download, personal-data sync, and desktop AV1 access without extra
// per-library toggle switches, and that revoking a device removes access.
func TestDownloadGrantSwitch(t *testing.T) {
	a, n := newTestApp(t, false)
	ctx := t.Context()
	lib, e := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Video", Roots: []string{t.TempDir()}})
	if e != nil {
		t.Fatal(e)
	}
	phone, desktop := identity.NewNodeID(), identity.NewNodeID()
	if e = n.Store().UpsertPairedPeer(ctx, storage.PairedPeer{NodeID: phone, DisplayName: "Phone", CertSHA256: string(phone), Platform: "android/arm64", DeviceKind: storage.DeviceKindMobile, Online: true}); e != nil {
		t.Fatal(e)
	}
	if e = n.Store().UpsertPairedPeer(ctx, storage.PairedPeer{NodeID: desktop, DisplayName: "Desktop", CertSHA256: string(desktop), Platform: "windows/amd64", DeviceKind: storage.DeviceKindDesktop, Online: true}); e != nil {
		t.Fatal(e)
	}
	a.Refresh()

	for _, id := range []identity.NodeID{phone, desktop} {
		p, err := n.Store().GetPeerLibraryPermission(ctx, id, lib.LibraryID)
		if err != nil || !p.CanBrowse || !p.CanPlay || !p.CanDownload || !p.CanAV1 || p.SyncMode != storage.SyncModeStream || p.CanSync {
			t.Fatalf("expected paired default stream+download+av1 grant for %s, got %+v err=%v", id, p, err)
		}
		peerRec, err := n.Store().GetPairedPeer(ctx, id)
		if err != nil || !peerRec.CanSyncUserdata {
			t.Fatalf("expected CanSyncUserdata=true on pair for %s, got %+v err=%v", id, peerRec, err)
		}
	}

	// Desktop matrix shows Stream | Sync only (no Off, Allow downloads, AV1 helper, or Sync personal data toggles).
	w := ui.NewTester(func() { a.peerPermissionsTable(desktop) }, 900, 650)
	w.Frame()
	for _, hidden := range []string{L.DlGrant(), L.OptHelperLabel(), L.NodesPermUserdata(), L.SyncModeOff()} {
		if w.HasText(hidden) {
			t.Fatalf("expected removed toggle/option %q hidden on desktop Devices matrix", hidden)
		}
	}
	for _, want := range []string{L.SyncModeStream(), L.SyncModeSync(), L.DevicesAutoAccessSummary()} {
		if !w.HasText(want) {
			t.Fatalf("expected %q visible on desktop Devices matrix", want)
		}
	}
	w.Close()

	// Revoking phone removes its permissions immediately (zero-value denied permission).
	if err := n.RevokePeer(ctx, phone); err != nil {
		t.Fatal(err)
	}
	if p, err := n.Store().GetPeerLibraryPermission(ctx, phone, lib.LibraryID); err != nil || p.CanBrowse || p.CanPlay || p.CanDownload || p.CanAV1 || p.CanSync {
		t.Fatalf("expected revoked peer denied all access, got %+v err=%v", p, err)
	}
}

// TestCenteredDesktopPages checks the extra width goes to both margins of a capped column.
func TestCenteredDesktopPages(t *testing.T) {
	a, _ := newTestApp(t, true)
	for _, tc := range []struct {
		name   string
		view   func()
		anchor string
	}{
		{"downloads", a.downloadsPage, L.DlLink()},
		{"tasks", a.tasksPage, L.TasksEmpty()},
		{"organize", a.organizePage, strings.ToUpper(L.ScopeLibrary())},
		{"sources", a.sourcesPage, L.VerifyFlowSettings()},
		{"optimizer", a.optimizerPage, strings.ToUpper(L.ScopeLibrary())},
		{"import", a.importPage, L.ImportOnlyExistingHint()},
		{"devices", a.nodesPage, L.DevicesAllowConn()},
		{"sync", a.backupPage, L.BackupBannerTitle()},
		{"library", a.libraryPage, L.LibSearchPlaceholder()},
		{"settings", func() {
			a.settingsOpen = true
			a.settingsTab = settingsTabDownloads
			a.settingsSheet()
		}, L.DlLimits()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := ui.NewTester(tc.view, 1280, 800)
			defer w.Close()
			w.Frame()
			before, found := w.Find(tc.anchor)
			w.Resize(1920, 800)
			w.Frame()
			shoot(t, w, "centered-"+tc.name)
			after, ok := w.Find(tc.anchor)
			if !found || !ok || after.X-before.X != 320 || after.W != before.W {
				t.Errorf("anchor %q at 1280 %+v, 1920 %+v", tc.anchor, before, after)
			}
		})
	}
}

// TestDownloadSettingsList checks both paths to preferences, search, draft stability and Back.
func TestDownloadSettingsList(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		a, n := newTestApp(t, true)
		view, width, height := a.view, float32(1200), float32(760)
		if mobile {
			n.Downloads.Engine.Mobile = true
			view, width, height = a.MobileView, 390, 844
		}
		w := ui.NewTester(view, width, height)
		defer w.Close()
		w.Frame()
		if mobile {
			mustClick(t, w, L.NavFlowMe())
		} else {
			mustClick(t, w, L.NavSettings())
		}
		w.Frame()
		if mobile {
			shoot(t, w, "mobile-settings-list")
		} else {
			if err := w.Focus(L.SettingsSearchPlaceholder()); err != nil {
				t.Fatal(err)
			}
			w.Type("aria2")
			w.Frame()
			if w.HasExactText(L.LibraryEmpty()) {
				t.Fatal("download settings missing from settings search")
			}
		}
		mustClick(t, w, L.DlSettings())
		w.Frame()
		if !w.HasText(L.DlLimits()) || !w.HasText(L.DlSave()) {
			t.Fatal("preferences unavailable from settings")
		}
		if mobile {
			w.Key(0, ui.KeyBack)
			w.Frame()
			if !w.HasText(L.SettingsGeneral()) || w.HasText(L.DlLimits()) {
				t.Fatal("Back did not restore the settings list")
			}
			continue
		}
		limit, found := w.AccessByRole(ui.RoleTextField, L.DlDownloadLimit())
		if !found || limit.Offscreen {
			t.Fatal("download rate control is not visible")
		}
		w.ClickAt(limit.Bounds.Center())
		w.Key(ui.Cmd, ui.KeyA)
		w.Type("1024")
		a.Refresh()
		a.changed()
		w.Frame()
		if !w.Focused(L.DlDownloadLimit()) {
			t.Fatal("device refresh replaced the settings editor")
		}
		// Exercise the page scroll itself at a regular desktop height. The
		// fixed search field and the rate editor should survive the scroll.
		w.Scroll(ui.Point{X: width * .7, Y: height * .6}, 0, height*2)
		w.Frame()
		if save, ok := w.AccessByRole(ui.RoleButton, L.DlSave()); !ok || save.Offscreen || save.Bounds.Y+save.Bounds.H > height {
			t.Fatal("the download settings cannot scroll to Save")
		}
		mustClick(t, w, L.DlSave())
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && !w.HasText(L.DlDone()); {
			w.Frame()
			time.Sleep(4 * time.Millisecond)
		}
		if n.Downloads.Center.Settings().DownloadBPS != 1024 {
			t.Fatal("download limit edit was lost")
		}
	}
}

// TestDownloadDraftLock prevents a pasted link from reappearing after the lock screen.
func TestDownloadDraftLock(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.page = pageDownloads
	w := ui.NewTester(a.view, 1200, 780)
	defer w.Close()
	w.Frame()
	if err := w.Focus(L.DlLink()); err != nil {
		t.Fatal(err)
	}
	const link = "https://media.example/private.mp4"
	w.Type(link)
	if input, ok := w.AccessByRole(ui.RoleTextField, L.DlLink()); !ok || input.Value != link {
		t.Fatal("draft not entered")
	}
	a.enterLock()
	a.changed()
	w.Frame()
	a.locked = false
	a.changed()
	w.Frame()
	if input, ok := w.AccessByRole(ui.RoleTextField, L.DlLink()); !ok || input.Value != "" {
		t.Fatal("link remained visible after lock")
	}
}

// TestDownloadsNavigation verifies that Downloads opens without visiting Tasks or Settings.
func TestDownloadsNavigation(t *testing.T) {
	for _, nav := range []string{"sidebar", "rail", "tabs", "phone", "tablet"} {
		t.Run(nav, func(t *testing.T) {
			a, n := newTestApp(t, false)
			if _, err := n.CreateLibrary(t.Context(), core.CreateLibraryInput{Name: "Video", Roots: []string{t.TempDir()}}); err != nil {
				t.Fatal(err)
			}
			a.Refresh()
			view, width, height := a.view, float32(920), float32(620)
			switch nav {
			case "rail":
				a.prefs.SidebarRail = true
			case "tabs":
				a.prefs.NavLayout = navTabs
			case "phone", "tablet":
				n.Downloads.Engine.Mobile = true
				view, width, height = a.MobileView, 360, 800
				if nav == "tablet" {
					width = 1040
				}
			}
			w := ui.NewTester(view, width, height)
			defer w.Close()
			w.Frame()
			if err := w.Click(L.DlTitle()); err != nil {
				t.Fatal("no independent Downloads destination")
			}
			w.Frame()
			if _, ok := w.Find(L.DlLink()); !ok || w.HasText(L.TasksPauseAll()) || w.HasText(L.DlConcurrency()) {
				t.Fatal("Downloads must have its own form and queue")
			}
			shoot(t, w, "download-nav-"+nav)
		})
	}
}

// TestDownloadNavigationWidths checks the fifth destination remains reachable in each language.
func TestDownloadNavigationWidths(t *testing.T) {
	defer i18n.SetLocaleFunc(nil)
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		i18n.SetLocaleFunc(func() string { return lang })
		t.Run(lang, func(t *testing.T) {
			a, _ := newTestApp(t, true)
			a.prefs.NavLayout = navTabs
			w := ui.NewTester(a.view, 920, 620)
			defer w.Close()
			w.SetLocale(lang)
			w.Frame()
			mustClick(t, w, L.DlTitle())
			w.Frame()
			shoot(t, w, "tabs-minimum-"+lang)
			if _, ok := w.Find(L.DlLink()); !ok {
				t.Fatal("top bar downloads unavailable")
			}
			m, n := newTestApp(t, true)
			n.Downloads.Engine.Mobile = true
			phone := ui.NewTester(m.MobileView, 320, 660)
			defer phone.Close()
			phone.SetLocale(lang)
			for _, width := range []float32{320, 360, 375, 412} {
				phone.Resize(width, 740)
				phone.Frame()
				mustClick(t, phone, L.DlTitle())
				phone.Advance(250 * time.Millisecond)
				var right float32
				for _, dest := range mobileNavDests() {
					item, ok := phone.AccessByRole(ui.RoleTab, dest.label)
					if !ok || item.Offscreen || item.Bounds.X < right || item.Bounds.W < 42 || item.Bounds.X+item.Bounds.W > width {
						t.Errorf("width %g destination %q bounds %+v", width, dest.label, item.Bounds)
					}
					right = item.Bounds.X + item.Bounds.W
				}
			}
		})
	}
}

// TestDownloadEntrypoints checks actual navigation, actionable errors and edits across a host refresh.
func TestDownloadEntrypoints(t *testing.T) {
	defer i18n.SetLocaleFunc(nil)
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		i18n.SetLocaleFunc(func() string { return lang })
		for _, device := range []string{"desktop", "phone", "tablet"} {
			t.Run(device+"/"+lang, func(t *testing.T) {
				a, n := newTestApp(t, false)
				if err := n.SetDisplayName(t.Context(), "Momo"); err != nil {
					t.Fatal(err)
				}
				lib, e := n.CreateLibrary(t.Context(), core.CreateLibraryInput{Name: "Video", Roots: []string{t.TempDir()}})
				if e != nil {
					t.Fatal(e)
				}
				a.Refresh()
				var w *ui.Tester
				if device == "desktop" {
					w = ui.NewTester(a.view, 1200, 800)
				} else {
					n.Downloads.Engine.Mobile = true
					width, height := float32(390), float32(844)
					if device == "tablet" {
						width, height = 1000, 780
					}
					w = ui.NewTester(a.MobileView, width, height)
				}
				defer w.Close()
				w.SetLocale(lang)
				w.Frame()
				mustClick(t, w, L.DlTitle())
				w.Frame()
				wait := func(label string) {
					t.Helper()
					for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
						w.Frame()
						if _, ok := w.Find(label); ok {
							return
						}
						time.Sleep(4 * time.Millisecond)
					}
					t.Fatal("missing control", label, w.Texts())
				}
				wait(L.DlLocalDevice() + " · Video")
				shoot(t, w, "empty-"+device+"-"+lang)
				if e := w.Focus(L.DlLink()); e != nil {
					t.Fatal(e)
				}
				w.Type("file:///clip.mp4")
				a.Refresh()
				a.changed()
				w.Frame()
				mustClick(t, w, L.DlAdd())
				wait(L.DlInvalid())
				shoot(t, w, "download-"+device+"-"+lang)
				if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 0 {
					t.Fatal("invalid source queued", rows, e)
				}
				if err := w.Focus(L.DlLink()); err != nil {
					t.Fatal(err)
				}
				w.Key(ui.Cmd, ui.KeyA)
				w.Type("https://media.example/sample.mp4")
				mustClick(t, w, L.DlSettings())
				wait(L.DlConcurrency())
				shoot(t, w, "options-"+device+"-"+lang)
				if device == "desktop" {
					if !w.HasText(L.SettingsGeneral()) || !w.HasText(L.SettingsNavPlayback()) {
						t.Fatal("download preferences did not open in the settings sheet")
					}
					w.Key(0, ui.KeyEscape)
				} else {
					if _, exists := w.Find(L.DlLink()); exists || !w.HasText(L.DlWifiOnly()) {
						t.Fatal("download form leaked into mobile preferences")
					}
					w.Key(0, ui.KeyBack)
				}
				wait(L.DlLocalDevice() + " · Video")
				mustClick(t, w, L.DlAdd())
				wait(L.DlQueued())
				rows, err := n.Downloads.Queue.List(t.Context(), "")
				if err != nil || len(rows) != 1 || rows[0].LibraryID != string(lib.LibraryID) {
					t.Fatal("lost draft or destination on return", err)
				}
				shoot(t, w, "queued-"+device+"-"+lang)
				if device == "desktop" {
					w.Resize(1760, 900)
					w.Frame()
					shoot(t, w, "wide-"+lang)
					w.SetDark(true)
					w.Frame()
					shoot(t, w, "wide-dark-"+lang)
					mustClick(t, w, L.NavTasks())
					w.Frame()
					if _, hasQueue := w.Find(L.DlLink()); hasQueue || w.HasText(L.DlQueued()) || !w.HasText(L.TasksEmpty()) || w.HasText(L.TasksPauseAll()) {
						t.Fatal("ordinary tasks and downloads share controls")
					}
					mustClick(t, w, L.DlTitle())
					wait(L.DlQueued())
				}
				if len(w.Untracked()) > 0 || len(w.StaticEffects()) > 0 {
					t.Error(w.Untracked(), w.StaticEffects())
				}
			})
		}
	}
}
