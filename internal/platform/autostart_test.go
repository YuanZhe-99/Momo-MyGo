package platform

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestBuildAndApplyAutostartSpecs(t *testing.T) {
	home := t.TempDir()

	win := BuildAutostartSpec("windows", home, `C:\Program Files\Momo\momo.exe`)
	if win.RegKey != `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` || !strings.Contains(win.RegValue, LoginLaunchArg) {
		t.Fatalf("unexpected Windows autostart spec: %+v", win)
	}

	lin := BuildAutostartSpec("linux", home, "/usr/local/bin/momo")
	if err := ApplyFileAutostart(lin, true); err != nil {
		t.Fatalf("ApplyFileAutostart linux enable: %v", err)
	}
	raw, err := os.ReadFile(lin.FilePath)
	if err != nil || !strings.Contains(string(raw), "Name=Momo MyGo") {
		t.Fatalf("linux desktop file missing content: %v", err)
	}
	if err := ApplyFileAutostart(lin, false); err != nil {
		t.Fatalf("ApplyFileAutostart linux disable: %v", err)
	}
	if _, err := os.Stat(lin.FilePath); !os.IsNotExist(err) {
		t.Fatal("expected linux desktop file to be removed")
	}

	mac := BuildAutostartSpec("darwin", home, "/Applications/Momo MyGo.app/Contents/MacOS/Momo MyGo")
	if err := ApplyFileAutostart(mac, true); err != nil {
		t.Fatalf("ApplyFileAutostart darwin enable: %v", err)
	}
	plist, err := os.ReadFile(mac.FilePath)
	if err != nil || !strings.Contains(string(plist), "io.momomygo.momo") {
		t.Fatalf("darwin plist missing label: %v", err)
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("plutil", "-lint", mac.FilePath).CombinedOutput(); err != nil {
			t.Fatalf("plutil -lint failed on generated LaunchAgent plist: %v (%s)", err, string(out))
		}
	}
	if err := ApplyFileAutostart(mac, false); err != nil {
		t.Fatalf("ApplyFileAutostart darwin disable: %v", err)
	}
	if _, err := os.Stat(mac.FilePath); !os.IsNotExist(err) {
		t.Fatal("expected darwin LaunchAgent plist to be removed")
	}
}
