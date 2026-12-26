package gui

import (
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"testing"
)

// TestPassiveNetworkNotice checks that a network-only burst requests no database domains.
func TestPassiveNetworkNotice(t *testing.T) {
	a, _ := newTestApp(t, false)
	a.page = pageNodes
	a.refreshMu.Lock()
	a.refreshInFlight = true
	a.refreshDomains = 0
	a.refreshMu.Unlock()
	defer func() { a.refreshMu.Lock(); a.refreshInFlight = false; a.refreshPending = false; a.refreshMu.Unlock() }()
	for range 1000 {
		a.requestNodeChange(core.NetworkChanged)
	}
	if a.refreshDomains != loadNetwork {
		t.Fatalf("network burst requested %x", a.refreshDomains)
	}
	a.requestNodeChange(core.DataChanged)
	if a.refreshDomains != loadNetwork|loadChanges {
		t.Fatal("coalescing lost data changes")
	}
}
