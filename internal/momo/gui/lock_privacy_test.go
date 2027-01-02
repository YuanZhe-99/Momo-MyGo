package gui

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
)

// TestBrowserLifetime checks that a late document cannot escape App Lock and
// an existing client can use the fresh renderer after returning to the app.
func TestBrowserLifetime(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	entered := make(chan struct{})
	a.bindPageRenderer(func(ctx context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
		close(entered)
		<-ctx.Done()
		return "late", raw, 200, nil
	})
	client := a.siteClient()
	const page = "https://site.example.org/"
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan bool, 1)
	go func() {
		body, _, _, err := client.RenderPage(ctx, page, nil)
		done <- body == "" && errors.Is(err, context.Canceled)
	}()
	<-entered
	a.enterLock()
	if !<-done || !client.BrowserOnly {
		t.Fatal("late page or fallback after lock")
	}
	if _, _, _, err := client.RenderPage(ctx, page, nil); !errors.Is(err, web.ErrNoRenderer) {
		t.Fatal("locked renderer was reachable")
	}
	a.locked = false
	a.bindPageRenderer(func(_ context.Context, raw string, _ []*http.Cookie) (string, string, int, error) {
		return "new", raw, 200, nil
	})
	if body, _, _, err := a.siteClient().RenderPage(ctx, page, nil); err != nil || body != "new" {
		t.Fatal("fresh renderer missing")
	}
}

func TestPrefsWriteLifetime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gui.json")
	data := []byte(`{"theme":"light"}`)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if persistPrefs(dir, data) == nil {
		t.Fatal("rename unexpectedly succeeded")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("failed save left files: %v %v", files, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := persistPrefs(dir, data); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := persistPrefs(dir, data); err != nil {
		t.Fatal(err)
	}
	if second, err := os.Stat(path); err != nil || !os.SameFile(first, second) {
		t.Fatal("unchanged preferences replaced")
	}
}

func TestAppLockRequiresExplicitPINAndStartsLocked(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, "", dir)
	defer a.Stop()

	if a.locked {
		t.Fatal("new app without PIN should start unlocked")
	}
	if ok, _ := a.prefs.Lock.VerifyPIN("000000", time.Now().UTC()); !ok {
		t.Fatal("disabled lock should verify true")
	}

	// Opening enable flow must NOT silently install a PIN.
	a.lockSetupMode = "enable"
	a.lockSetupFirst.Set("135790")
	a.lockSetupConfirm.Set("999999")
	a.submitLockSetup()
	if a.prefs.Lock.Enabled {
		t.Fatal("mismatched PIN confirmation must not enable lock")
	}
	if a.lockSetupErr == "" {
		t.Fatal("expected error on mismatched PIN confirmation")
	}

	// Matching PIN enables lock and persists to gui.json.
	a.lockSetupConfirm.Set("135790")
	a.submitLockSetup()
	if !a.prefs.Lock.Enabled || a.prefs.Lock.PINHashHex == "" {
		t.Fatal("expected lock enabled with hashed PIN after matching confirmation")
	}

	// Default "000000" must be rejected!
	if ok, _ := a.prefs.Lock.VerifyPIN("000000", time.Now().UTC()); ok {
		t.Fatal("fixed PIN 000000 must be rejected when user set a custom PIN")
	}

	// Fresh App instance reading the same dir must start locked.
	a2 := New(nil, "", dir)
	defer a2.Stop()
	if !a2.locked {
		t.Fatal("app must start locked when Lock.Enabled is persisted")
	}

	// Unlock with user's custom PIN.
	for _, ch := range "135790" {
		a2.pressLockKey(string(ch))
	}
	a2.attemptUnlock()
	if a2.locked {
		t.Fatal("expected unlock to succeed with correct custom PIN")
	}

	// Disabling requires verifying the current PIN.
	a2.lockSetupMode = "disable"
	a2.lockSetupFirst.Set("000000")
	a2.submitLockSetup()
	if !a2.prefs.Lock.Enabled {
		t.Fatal("wrong PIN must not disable App Lock")
	}
	a2.lockSetupFirst.Set("135790")
	a2.submitLockSetup()
	if a2.prefs.Lock.Enabled {
		t.Fatal("correct PIN should disable App Lock")
	}
}

func TestUIErrRedactionAndLocalizedPINErrors(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, "", dir)
	defer a.Stop()

	// Invalid PIN format maps to localized copy rather than raw Go sentinel prefix.
	a.lockSetupMode = "enable"
	a.lockSetupFirst.Set("12")
	a.lockSetupConfirm.Set("12")
	a.submitLockSetup()
	if strings.Contains(a.lockSetupErr, "privacy:") || a.lockSetupErr == "" {
		t.Fatalf("expected localized PIN hint without raw package prefix, got %q", a.lockSetupErr)
	}

	// Filesystem paths and bearer tokens in unexpected errors are redacted.
	got := uiErr(errors.New(`open C:\Users\alice\Videos\secret.mkv with Bearer topsecret999 failed`))
	if strings.Contains(got, `C:\Users\alice`) || strings.Contains(got, "topsecret999") {
		t.Fatalf("uiErr leaked path or token: %q", got)
	}

	a.SetDesktopRuntime(true)
	if !a.liveDesktop {
		t.Fatal("expected SetDesktopRuntime(true) to mark desktop runtime active")
	}
}

func TestLockVerifyPINPersistsLockoutState(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, "", dir)
	defer a.Stop()

	a.lockSetupMode = "enable"
	a.lockSetupFirst.Set("246810")
	a.lockSetupConfirm.Set("246810")
	a.submitLockSetup()
	a.LockNow()

	for i := 1; i <= 5; i++ {
		a.lockPINBuf = "111111"
		a.attemptUnlock()
		reloaded := loadPrefs(dir)
		if reloaded.Lock.FailedAttempts != i {
			t.Fatalf("after attempt %d: persisted FailedAttempts = %d, want %d", i, reloaded.Lock.FailedAttempts, i)
		}
		if i == 5 && reloaded.Lock.CooldownUntil.IsZero() {
			t.Fatal("expected non-zero CooldownUntil persisted to gui.json after 5th failed attempt")
		}
	}

	// Clear cooldown and verify successful unlock persists reset lockout counters.
	pr := a.prefs
	pr.Lock.CooldownUntil = time.Time{}
	a.savePrefs(pr)
	a.lockPINBuf = "246810"
	a.attemptUnlock()
	if a.locked {
		t.Fatal("expected unlock with valid PIN after cooldown")
	}
	reloaded := loadPrefs(dir)
	if reloaded.Lock.FailedAttempts != 0 || !reloaded.Lock.CooldownUntil.IsZero() {
		t.Fatalf("expected lockout counters cleared on unlock, got %+v", reloaded.Lock)
	}

	// Failed VerifyPIN inside submitLockSetup("disable") also persists FailedAttempts.
	a.lockSetupMode = "disable"
	a.lockSetupFirst.Set("999999")
	a.submitLockSetup()
	if got := loadPrefs(dir).Lock.FailedAttempts; got != 1 {
		t.Fatalf("persisted FailedAttempts after failed disable PIN = %d, want 1", got)
	}
}
