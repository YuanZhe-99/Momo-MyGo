package gui

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
)

// TestRefreshSingleFlightAndSubscriberBurstCoalescing checks admission at
// dispatch and delivery, independently of goroutine teardown latency.
func TestRefreshSingleFlightAndSubscriberBurstCoalescing(t *testing.T) {
	node, err := core.Open(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })

	a := New(node, "127.0.0.1:0", t.TempDir())

	defer a.Stop()

	// Model the two executors separately. The UI may consume a posted result
	// before the dispatching goroutine returns. Count outstanding reads at
	// admission, not goroutines still unwinding after their final post.
	var pending func()
	runs := 0
	uiQueue := make(chan func(), 16)
	a.later = func(fn func()) {
		select {
		case uiQueue <- func() { a.runOnMain(fn) }:
		case <-a.ctx.Done():
		}
	}
	a.async = func(fn func()) {
		if pending != nil {
			t.Fatal("a second refresh was admitted with a read outstanding")
		}
		pending = fn
		runs++
	}
	complete := func() {
		t.Helper()
		if pending == nil {
			t.Fatal("expected a scheduled refresh")
		}
		// Read on a worker and hold the UI queue until its posted batches can be
		// inspected in order. No other read may start before the last delivery.
		done := make(chan struct{})
		go func(read func()) { defer close(done); read() }(pending)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("refresh did not finish reading")
		}
		if len(uiQueue) == 0 {
			t.Fatal("refresh did not post completion")
		}
		for len(uiQueue) > 0 {
			apply := <-uiQueue
			if len(uiQueue) == 0 {
				pending = nil
			}
			apply()
		}
	}

	// One hundred overlapping requests must produce exactly one trailing read.
	a.Refresh()
	for range 100 {
		a.Refresh()
	}
	if runs != 1 {
		t.Fatalf("started %d initial refreshes", runs)
	}
	complete()
	if runs != 2 {
		t.Fatalf("got %d refreshes, want the first and one trailing read", runs)
	}
	complete()
	if pending != nil || runs != 2 {
		t.Fatal("unexpected additional trailing read")
	}

	// Subscriber calls share the coalescing timer. Deliver the timer on the UI
	// queue just as the host does and check the entire burst, including a
	// possible immediate read if the interval elapsed during the burst.
	baseRuns := runs
	a.refreshMu.Lock()
	a.refreshMinInterval = defaultRefreshCoalesceInterval
	a.lastRefreshDone = time.Now()
	a.refreshMu.Unlock()
	for range 50 {
		a.requestSubscriberRefresh()
	}
	deadline := time.After(5 * time.Second)
	for {
		if pending != nil {
			complete()
		}
		if runs-baseRuns > 2 {
			t.Fatalf("50 notifications started %d reads", runs-baseRuns)
		}
		select {
		case apply := <-uiQueue:
			apply()
		case <-time.After(2 * defaultRefreshCoalesceInterval):
			if runs > baseRuns && pending == nil {
				goto settled
			}
		case <-deadline:
			t.Fatal("subscriber refresh did not settle")
		}
	}
settled:

	// 3. Live desktop runtime enables the 80ms trailing-edge coalesce window automatically.
	app2 := New(nil, "", t.TempDir())
	defer app2.Stop()
	app2.SetDesktopRuntime(true)
	if app2.refreshMinInterval != defaultRefreshCoalesceInterval {
		t.Fatalf("SetDesktopRuntime(true) refreshMinInterval = %v, want %v", app2.refreshMinInterval, defaultRefreshCoalesceInterval)
	}
	app2.SetDesktopRuntime(false)
	if runtime.GOOS != "android" && app2.refreshMinInterval != 0 {
		t.Fatalf("SetDesktopRuntime(false) refreshMinInterval = %v, want 0", app2.refreshMinInterval)
	}
}
