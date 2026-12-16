package privacy

import (
	"strings"
	"testing"
	"time"
)

func TestAppLockPINHashVerifyCooldownAndIdle(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	var ls LockState

	if err := ls.SetPIN("12"); err == nil {
		t.Fatal("expected error for 2-digit PIN")
	}
	if err := ls.SetPIN("12ab"); err == nil {
		t.Fatal("expected error for non-digit PIN")
	}
	if err := ls.SetPIN("246810"); err != nil {
		t.Fatalf("SetPIN: %v", err)
	}
	if strings.Contains(ls.PINHashHex, "246810") || len(ls.PINHashHex) != 64 {
		t.Fatalf("invalid PIN hash storage: %q", ls.PINHashHex)
	}

	ok, err := ls.VerifyPIN("246810", now)
	if err != nil || !ok {
		t.Fatalf("expected valid PIN to unlock, got ok=%v err=%v", ok, err)
	}

	// 5 wrong attempts trigger cooldown.
	for i := 0; i < 4; i++ {
		if ok, err := ls.VerifyPIN("000000", now); ok || err != nil {
			t.Fatalf("attempt %d: expected false, nil; got %v, %v", i, ok, err)
		}
	}
	if ok, err := ls.VerifyPIN("000000", now); ok || err != ErrLockCooldown {
		t.Fatalf("5th wrong attempt: expected ErrLockCooldown, got %v, %v", ok, err)
	}
	// Even correct PIN is blocked during cooldown.
	if ok, err := ls.VerifyPIN("246810", now.Add(5*time.Second)); ok || err != ErrLockCooldown {
		t.Fatalf("expected cooldown to remain active, got %v, %v", ok, err)
	}
	// Unlocks cleanly after cooldown expires.
	if ok, err := ls.VerifyPIN("246810", now.Add(31*time.Second)); !ok || err != nil {
		t.Fatalf("expected unlock after cooldown, got %v, %v", ok, err)
	}

	// Idle auto-lock triggers after IdleMinutes.
	if ls.ShouldIdleLock(now, now.Add(4*time.Minute)) {
		t.Fatal("should not lock before idle timeout")
	}
	if !ls.ShouldIdleLock(now, now.Add(5*time.Minute)) {
		t.Fatal("expected idle lock at 5 minutes")
	}

	// Redacted notification never contains private titles or paths.
	msg := FormatRedactedNotification("backup", 3)
	if strings.Contains(msg, "C:\\") || strings.Contains(msg, "MOMO-") {
		t.Fatalf("notification leaked private info: %q", msg)
	}
}
