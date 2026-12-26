package gui

import (
	"context"
	"runtime"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/egoist/mygo/ui"
)

// TestCoverViewDemand keeps a shared load until the last mounted row leaves.
func TestCoverViewDemand(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	job := &coverLoad{ctx: ctx, cancel: cancel}
	first, second := ui.NewSignal(true), ui.NewSignal(true)
	tt := ui.NewTester(func() {
		row := func() { job.observe(); ui.Text("row") }
		ui.Show(first.Get, row)
		ui.Show(second.Get, row)
	}, 300, 200)
	defer tt.Close()
	tt.Frame()
	first.Set(false)
	tt.Frame()
	tt.Frame()
	if ctx.Err() != nil {
		t.Fatal("shared request canceled too early")
	}
	second.Set(false)
	tt.Frame()
	tt.Frame()
	if ctx.Err() == nil {
		t.Fatal("unmounted request still running")
	}
}

// TestCoverPageCancellation limits work and allows an immediate same-key remount.
func TestCoverPageCancellation(t *testing.T) {
	a, _ := newTestApp(t, false)
	var work []func()
	a.async = func(fn func()) { work = append(work, fn) }
	for i := range 15 {
		a.coverBitmapForWork(identity.NewLocalMediaID(), string(rune('a'+i)))
	}
	if len(work) != 4 {
		t.Fatalf("started %d workers", len(work))
	}
	a.cancelRefresh()
	a.coverBitmapForWork(identity.NewLocalMediaID(), "a")
	for len(work) > 0 {
		fn := work[0]
		work = work[1:]
		fn()
	}
	if _, ok := a.coverBitmaps["a"]; !ok || len(a.coverBitmaps) != 1 {
		t.Fatal("canceled page published or blocked the replacement")
	}
}

// TestDownloadReadyDefersInitialization coalesces readiness and retry before dispatch.
func TestDownloadReadyDefersInitialization(t *testing.T) {
	a, _ := newTestApp(t, false)
	var work []func()
	a.async = func(fn func()) { work = append(work, fn) }
	a.StartDownloads()
	a.StartDownloads()
	if len(work) != 1 {
		t.Fatalf("queued %d starts", len(work))
	}
	work[0]()
	if a.downloadStartFailed {
		t.Fatal("start failed")
	}
}

// TestDownloadFailureAllowsRetry uses the desktop rejection of a mobile binding.
func TestDownloadFailureAllowsRetry(t *testing.T) {
	if runtime.GOOS == "android" {
		t.Skip("requires the desktop device stub")
	}
	a, n := newTestApp(t, false)
	n.Downloads.Engine.Mobile = true
	a.StartDownloads()
	if !a.downloadStartFailed {
		t.Fatal("device failure was not reported")
	}
	n.Downloads.Engine.Mobile = false
	a.StartDownloads()
	if a.downloadStartFailed {
		t.Fatal("retry failed")
	}
}
