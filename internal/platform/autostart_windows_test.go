//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWindowsAutostartRegistryRoundTripIsolatedAndSecretBounds(t *testing.T) {
	// 1. Verify quoting and slash cleaning for Windows paths containing spaces.
	exe := `C:/Program Files/Momo MyGo/momo.exe`
	spec := BuildAutostartSpec("windows", t.TempDir(), exe)
	wantVal := `"C:\Program Files\Momo MyGo\momo.exe" ` + LoginLaunchArg
	if spec.RegValue != wantVal {
		t.Fatalf("RegValue = %q, want %q", spec.RegValue, wantVal)
	}

	// 2. Exercise applyWindowsAutostart against a disposable test-only subkey,
	// never touching HKCU\Software\Microsoft\Windows\CurrentVersion\Run.
	testKey := fmt.Sprintf(`HKCU\Software\MomoMyGoTest-%d`, time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = exec.Command("reg.exe", "delete", testKey, "/f").CombinedOutput()
	})
	spec.RegKey = testKey

	if err := applyWindowsAutostart(spec, true); err != nil {
		t.Fatalf("applyWindowsAutostart enable: %v", err)
	}
	out, err := exec.Command("reg.exe", "query", testKey, "/v", "MomoMyGo").CombinedOutput()
	if err != nil {
		t.Fatalf("reg query after enable: %v (%s)", err, string(out))
	}
	if !strings.Contains(string(out), wantVal) {
		t.Fatalf("reg query output %q missing %q", string(out), wantVal)
	}
	if err := applyWindowsAutostart(spec, false); err != nil {
		t.Fatalf("applyWindowsAutostart disable: %v", err)
	}
	// Disabling an already-absent entry must be a clean no-op.
	if err := applyWindowsAutostart(spec, false); err != nil {
		t.Fatalf("applyWindowsAutostart second disable: %v", err)
	}

	// 3. SecretStore rejects empty keys cleanly without touching Windows Credential Manager.
	ss := NewSecretStore("")
	if ss.service != SecretServiceName {
		t.Fatalf("default service = %q, want %q", ss.service, SecretServiceName)
	}
	if err := ss.Set("   ", []byte("x")); err == nil {
		t.Fatal("expected error for blank secret key on Set")
	}
	if _, err := ss.Get(""); err == nil {
		t.Fatal("expected error for empty secret key on Get")
	}
	if err := ss.Delete(""); err == nil {
		t.Fatal("expected error for empty secret key on Delete")
	}
}
