package gui

import (
	"testing"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"

	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
)

// TestEasyTierProfileBadgeTransition checks the shared desktop and mobile badge during handoff.
func TestEasyTierProfileBadgeTransition(t *testing.T) {
	delegated := peer.EasyTierProfileStatus{Enabled: true, State: "delegated", DelegatedToAssistant: true}
	waiting := delegated
	waiting.DebouncePending = true
	running := peer.EasyTierProfileStatus{Enabled: true, State: "running"}
	for _, step := range []struct {
		name        string
		status      peer.EasyTierProfileStatus
		tone, label string
	}{
		{"connected", delegated, "accent", L.NetEasyTierDelegatedBadge()},
		{"disconnected", waiting, "warn", L.NetEasyTierStateStandingBy()},
		{"recovered", delegated, "accent", L.NetEasyTierDelegatedBadge()},
		{"expired", running, "ok", L.NetEasyTierStateRunning()},
	} {
		tone, label := easyTierProfileBadge(step.status)
		if tone != step.tone || label != step.label {
			t.Errorf("%s: unexpected badge with tone %q", step.name, tone)
		}
	}
}
