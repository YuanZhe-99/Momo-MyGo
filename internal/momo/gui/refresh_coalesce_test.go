package gui

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
)

func TestRefreshSingleFlightAndSubscriberBurstCoalescing(t *testing.T) {
	node, err := core.Open(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })

	a := New(node, "127.0.0.1:0", t.TempDir())

	mainQ := make(chan func(), 256)
	stopMain := make(chan struct{})
	mainDone := make(chan struct{})
	go func() {
		defer close(mainDone)
		for {
			select {
			case fn := <-mainQ:
				fn()
			case <-stopMain:
				return
			}
		}
	}()

	onMain := func(fn func()) {
		done := make(chan struct{})
		mainQ <- func() {
			defer close(done)
			fn()
		}
		<-done
	}

	var asyncWG sync.WaitGroup
	var inFlight atomic.Int32
	var maxConc atomic.Int32
	var totalRuns atomic.Int32
	var gateActive atomic.Bool
	gateActive.Store(true)
	entered1 := make(chan struct{})
	gate1 := make(chan struct{})
	var gateOnce sync.Once
	releaseGate1 := func() {
		gateActive.Store(false)
		gateOnce.Do(func() { close(gate1) })
	}

	a.later = func(fn func()) {
		select {
		case mainQ <- func() { a.runOnMain(fn) }:
		case <-stopMain:
		}
	}
	a.async = func(fn func()) {
		asyncWG.Add(1)
		go func() {
			defer asyncWG.Done()
			cur := inFlight.Add(1)
			for {
				prev := maxConc.Load()
				if cur <= prev || maxConc.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer inFlight.Add(-1)
			runIdx := totalRuns.Add(1)
			if runIdx == 1 && gateActive.Load() {
				close(entered1)
				<-gate1
			}
			fn()
		}()
	}

	defer func() {
		releaseGate1()
		onMain(func() { a.Stop() })
		asyncWG.Wait()
		close(stopMain)
		<-mainDone
	}()

	// 1. Single-flight: 100 Refresh() calls while 1 refresh is in flight collapse into at most 1 trailing pass.
	onMain(func() { a.Refresh() })
	select {
	case <-entered1:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first Refresh to start")
	}

	for i := 0; i < 100; i++ {
		onMain(func() { a.Refresh() })
	}
	if got := totalRuns.Load(); got != 1 {
		t.Fatalf("concurrent Refresh started %d workers while first was in flight, want 1", got)
	}
	if got := maxConc.Load(); got != 1 {
		t.Fatalf("max concurrent Refresh workers = %d, want 1", got)
	}

	releaseGate1()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if totalRuns.Load() >= 2 && inFlight.Load() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	onMain(func() {})
	time.Sleep(25 * time.Millisecond)
	onMain(func() {})

	if got := totalRuns.Load(); got != 2 {
		t.Fatalf("100 overlapping Refresh calls executed %d times, want exactly 2 (1 in-flight + 1 trailing)", got)
	}
	if got := maxConc.Load(); got != 1 {
		t.Fatalf("max concurrent Refresh workers = %d, want 1", got)
	}

	// 2. Trailing-edge coalescing: 50 rapid subscriber notifications collapse cleanly within the 80ms window.
	baseRuns := totalRuns.Load()
	onMain(func() {
		a.refreshMu.Lock()
		a.refreshMinInterval = defaultRefreshCoalesceInterval
		a.lastRefreshDone = time.Now()
		a.refreshMu.Unlock()
	})
	for i := 0; i < 50; i++ {
		onMain(func() { a.requestSubscriberRefresh() })
	}

	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if totalRuns.Load() > baseRuns && inFlight.Load() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)
	onMain(func() {})

	delta := totalRuns.Load() - baseRuns
	if delta < 1 || delta > 2 {
		t.Fatalf("50 rapid subscriber bursts executed %d refreshes, want 1..2", delta)
	}
	if got := maxConc.Load(); got != 1 {
		t.Fatalf("max concurrent Refresh workers after subscriber burst = %d, want 1", got)
	}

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
