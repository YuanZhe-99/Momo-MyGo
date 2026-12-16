// Package privacy implements Momo MyGo's local App Lock PIN hashing,
// brute-force cooldown, idle lock evaluation, and redacted desktop
// notification formatting. Zero telemetry is ever collected.
package privacy

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

const (
	pinHashIterations = 100_000
	maxFailedAttempts = 5
	cooldownDuration  = 30 * time.Second
)

// ErrInvalidPINFormat reports a PIN shorter than 4 or longer than 12 digits.
var ErrInvalidPINFormat = errors.New("privacy: PIN must be 4 to 12 digits")

// ErrLockCooldown reports that too many failed PIN attempts triggered a cooldown.
var ErrLockCooldown = errors.New("privacy: too many failed attempts; wait before retrying")

// LockState holds the persisted non-plaintext App Lock settings and verifier.
// Notes: PINHash is derived via 100,000-round salted HMAC-SHA256; plaintext PINs
// are never stored on disk or logged.
type LockState struct {
	Enabled         bool   `json:"enabled"`
	SaltHex         string `json:"saltHex,omitempty"`
	PINHashHex      string `json:"pinHashHex,omitempty"`
	IdleMinutes     int    `json:"idleMinutes"`
	BlurOnStart     bool   `json:"blurOnStart"`
	HideHistoryHome bool   `json:"hideHistoryHome"`

	failedAttempts int
	cooldownUntil  time.Time
}

// SetPIN validates a numeric 4–12 digit PIN, generates a 16-byte random salt,
// and stores only the iterated HMAC-SHA256 digest.
func (l *LockState) SetPIN(pin string) error {
	if len(pin) < 4 || len(pin) > 12 {
		return ErrInvalidPINFormat
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return ErrInvalidPINFormat
		}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	l.SaltHex = hex.EncodeToString(salt)
	l.PINHashHex = hex.EncodeToString(derivePINHash(pin, salt))
	l.Enabled = true
	if l.IdleMinutes <= 0 {
		l.IdleMinutes = 5
	}
	l.failedAttempts = 0
	l.cooldownUntil = time.Time{}
	return nil
}

// ClearPIN disables App Lock and erases the stored salt and hash.
func (l *LockState) ClearPIN() {
	l.Enabled = false
	l.SaltHex = ""
	l.PINHashHex = ""
	l.failedAttempts = 0
	l.cooldownUntil = time.Time{}
}

// VerifyPIN checks pin in constant time against the stored digest, enforcing a
// cooldown after 5 consecutive failures.
func (l *LockState) VerifyPIN(pin string, now time.Time) (bool, error) {
	if !l.Enabled || l.PINHashHex == "" {
		return true, nil
	}
	if !l.cooldownUntil.IsZero() && now.Before(l.cooldownUntil) {
		return false, ErrLockCooldown
	}
	salt, err := hex.DecodeString(l.SaltHex)
	if err != nil {
		return false, err
	}
	want, err := hex.DecodeString(l.PINHashHex)
	if err != nil {
		return false, err
	}
	got := derivePINHash(pin, salt)
	if subtle.ConstantTimeCompare(got, want) == 1 {
		l.failedAttempts = 0
		l.cooldownUntil = time.Time{}
		return true, nil
	}
	l.failedAttempts++
	if l.failedAttempts >= maxFailedAttempts {
		l.cooldownUntil = now.Add(cooldownDuration)
		return false, ErrLockCooldown
	}
	return false, nil
}

// ShouldIdleLock reports whether the elapsed idle time exceeds IdleMinutes.
func (l *LockState) ShouldIdleLock(lastActivity, now time.Time) bool {
	if !l.Enabled || l.IdleMinutes <= 0 || lastActivity.IsZero() {
		return false
	}
	return now.Sub(lastActivity) >= time.Duration(l.IdleMinutes)*time.Minute
}

func derivePINHash(pin string, salt []byte) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(pin))
	cur := mac.Sum(nil)
	for i := 1; i < pinHashIterations; i++ {
		h := hmac.New(sha256.New, salt)
		h.Write(cur)
		cur = h.Sum(nil)
	}
	return cur
}

// FormatRedactedNotification formats a privacy-safe desktop notification that
// never includes media titles, codes, covers, tokens, or filesystem paths.
func FormatRedactedNotification(kind string, count int) string {
	k := strings.TrimSpace(strings.ToLower(kind))
	switch k {
	case "scan":
		return "Momo MyGo: library scan completed"
	case "backup":
		return "Momo MyGo: scheduled backup verified"
	case "optimizer":
		return "Momo MyGo: AV1 optimization task updated"
	case "sync":
		return "Momo MyGo: peer catalog sync completed"
	default:
		return storage.RedactLog("Momo MyGo: background task completed")
	}
}
