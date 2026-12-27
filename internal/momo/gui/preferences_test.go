package gui

import (
	"testing"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/egoist/mygo/ui"
)

// TestSetupSubmissionInFlight checks the create button while completion waits for the window.
func TestSetupSubmissionInFlight(t *testing.T) {
	a, node, drain := testAppWithDispatch(t, false, true)
	a.setupRoot.Set(t.TempDir())
	a.submitSetup()
	a.setupRoot.Set(t.TempDir())
	a.submitSetup()
	drain()
	libs, err := node.ListLibraries(t.Context())
	if err != nil || len(libs) != 1 {
		t.Fatalf("expected one library from simultaneous submissions, got %d, %v", len(libs), err)
	}
}

// TestPreferenceCaptionOwnership compares real button positions across all three shell layouts.
func TestPreferenceCaptionOwnership(t *testing.T) {
	if !ownWindowButtons {
		t.Skip("native window controls")
	}
	a, _ := newTestApp(t, true)
	w := ui.NewTester(a.view, 1200, 760)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	en := L.In("en")
	caption := func() map[string]ui.Rect {
		t.Helper()
		positions := map[string]ui.Rect{}
		for _, node := range w.AccessAll() {
			if node.Role != ui.RoleButton || node.Offscreen {
				continue
			}
			switch node.Name {
			case en.WindowMinimize(), en.WindowMaximize(), en.WindowClose():
				if _, duplicate := positions[node.Name]; duplicate {
					t.Fatalf("duplicate caption control %q", node.Name)
				}
				positions[node.Name] = node.Bounds
			}
		}
		if len(positions) != 3 {
			t.Fatalf("incomplete caption controls: %v", positions)
		}
		return positions
	}
	for _, mode := range []struct {
		layout string
		rail   bool
	}{{navSidebar, false}, {navSidebar, true}, {navTabs, false}} {
		a.setNav(mode.layout, mode.rail)
		w.Frame()
		before := caption()
		mustClick(t, w, en.NavSettings())
		w.Frame()
		for label, after := range caption() {
			if after != before[label] {
				t.Fatalf("%s moved: %v to %v", label, before[label], after)
			}
		}
		w.Drag(ui.Point{X: 600, Y: 20}, ui.Point{X: 635, Y: 28})
		w.Frame()
		if _, ok := w.AccessByRole(ui.RoleDialog, en.NavSettings()); !ok {
			t.Fatal("drag closed the sheet")
		}
		mustClick(t, w, en.CloseSettings())
		w.Frame()
		if r := w.MaximizeButton(); r != before[en.WindowMaximize()] {
			t.Fatalf("restored maximize target %v, want %v", r, before[en.WindowMaximize()])
		}
	}
}

// TestCompactSettingsSearch opens the directory in a narrow window and follows a result.
func TestCompactSettingsSearch(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.settingsOpen = true
	w := ui.NewTester(a.settingsSheet, 520, 560)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	en := L.In("en")
	menu, ok := w.AccessByRole(ui.RoleButton, en.NavSettings())
	if !ok {
		t.Fatal("directory has no compact entry")
	}
	w.ClickAt(menu.Bounds.Center())
	w.Frame()
	if err := w.Focus(en.SettingsSearchPlaceholder()); err != nil {
		t.Fatal(err)
	}
	w.Type("titles notifications")
	w.Frame()
	mustClick(t, w, en.SettingsNotifRedacted())
	w.Frame()
	if !w.HasText(en.SettingsNotifDesktop()) {
		t.Fatal("compact search left the directory in front of the editor")
	}
}

// TestHistoryCancellation protects entries outside the current filter as well as visible ones.
func TestHistoryCancellation(t *testing.T) {
	a, n := newTestApp(t, true)
	a.navigateTo(pageHistory)
	a.Refresh()
	w := ui.NewTester(a.view, 1280, 820)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	en := L.In("en")
	before, err := n.Store().ListAllWatchHistory(t.Context(), 10)
	if err != nil || len(before) == 0 {
		t.Fatal("missing synthetic history", err)
	}
	mustClick(t, w, en.HistClearAll())
	w.Frame()
	if !w.HasText(en.HistoryClearRisk()) {
		t.Fatal("missing confirmation of full history scope")
	}
	w.Key(0, ui.KeyEnter)
	w.Frame()
	after, err := n.Store().ListAllWatchHistory(t.Context(), 10)
	if err != nil || len(after) != len(before) {
		t.Fatal("default action cleared history", err)
	}
}

// TestSettingsOwnKeyboardAndSearch exercises real shortcuts, the backdrop, and search navigation.
func TestSettingsOwnKeyboardAndSearch(t *testing.T) {
	a, _ := newTestApp(t, true)
	w := ui.NewTester(a.view, 1200, 760)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	en := L.In("en")
	w.Key(ui.Cmd, ui.KeyComma)
	w.Frame()
	if err := w.Focus(en.SettingsSearchPlaceholder()); err != nil {
		t.Fatal(err)
	}
	w.Type("zzqunmatched")
	w.Frame()
	if !w.HasText(en.SettingsSearchNone()) || !w.Focused(en.SettingsSearchPlaceholder()) {
		t.Fatal("settings search lost focus or supplied the wrong empty state")
	}
	w.Key(ui.Cmd, ui.KeyK)
	w.Frame()
	if w.HasText(en.PaletteQuickActions()) {
		t.Fatal("command palette stole the settings keyboard")
	}
	w.ClickAt(ui.Point{X: 26, Y: 360})
	w.Frame()
	if !w.HasText(en.SettingsSearchNone()) {
		t.Fatal("backdrop discarded the search")
	}
	if err := w.Focus(en.SettingsSearchPlaceholder()); err != nil {
		t.Fatal(err)
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if !w.HasText(en.SettingsLanguage()) || w.HasText(en.SettingsSearchNone()) {
		t.Fatal("Escape did not clear the search first")
	}
	w.Type("深色 appearance")
	w.Frame()
	mustClick(t, w, en.SettingsTheme())
	w.Frame()
	if !w.HasText(en.SettingsLanguage()) {
		t.Fatal("mixed-language result lost its target")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if _, ok := w.AccessByRole(ui.RoleDialog, en.NavSettings()); ok {
		t.Fatal("Escape did not dismiss settings")
	}
}

// TestManualPairNeedsSuccess keeps cancellation separate from the final action.
func TestManualPairNeedsSuccess(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.pairOpen = true
	a.pairTab = 2
	w := ui.NewTester(a.view, 1100, 720)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	en := L.In("en")
	if w.HasExactText(en.PairDone()) || !w.HasExactText(en.PairJoinBtn()) {
		t.Fatal("unexpected initial pairing actions")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if w.HasExactText(en.PairJoinBtn()) {
		t.Fatal("pairing remained open after Escape")
	}
}

// TestLockOwnsGlobalShortcuts checks that unlocking cannot reveal a queued overlay.
func TestLockOwnsGlobalShortcuts(t *testing.T) {
	a, _ := newTestApp(t, true)
	w := ui.NewTester(a.view, 1100, 720)
	defer w.Close()
	w.Frame()
	w.Key(ui.Cmd, ui.KeyK)
	w.Frame()
	w.Type("sample search")
	w.Frame()
	if a.paletteQuery.Peek() != "sample search" {
		t.Fatal("search was not entered")
	}
	a.enterLock()
	a.changed()
	w.Frame()
	w.Key(ui.Cmd, ui.KeyK)
	w.Key(ui.Cmd, ui.KeyComma)
	w.Frame()
	a.locked = false
	a.changed()
	w.Frame()
	if w.HasText(L.PaletteQuickActions()) || w.HasText(L.SettingsLanguage()) {
		t.Fatal("shortcut escaped lock screen")
	}
	w.Key(ui.Cmd, ui.KeyK)
	w.Frame()
	if !w.HasText(L.PaletteQuickActions()) || a.paletteQuery.Peek() != "" {
		t.Fatal("the previous query remained visible after locking")
	}
}
