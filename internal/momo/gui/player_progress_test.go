package gui

import (
	"context"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
)

// progressView exposes native callbacks so a test can deliver a tick after reloading.
type progressView struct {
	lifecyclePlayer
	tick func(androidhost.PlaybackUpdate)
}

// WatchPlayback installs a controllable subscription.
func (v *progressView) WatchPlayback(fn func(androidhost.PlaybackUpdate)) io.Closer {
	v.tick = fn
	return io.NopCloser(nil)
}

// TestMobileProgressOldTick rejects obsolete callbacks even on a reused native view.
func TestMobileProgressOldTick(t *testing.T) {
	a, node := newTestApp(t, false)
	ms := a.ensureMobile()
	v := &progressView{}
	ms.exo, ms.playing, ms.background = v, true, true
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	a.watchMobilePlayback()
	old := v.tick
	ms.loadGen++
	a.watchMobilePlayback()
	v.tick(androidhost.PlaybackUpdate{PositionMs: 20000, DurationMs: 100000})
	old(androidhost.PlaybackUpdate{PositionMs: 99000, DurationMs: 100000})
	a.closeMobileExo()
	got, err := node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || got.PositionMs != 20000 || got.Completed {
		t.Fatalf("position %d, completed %v, err %v", got.PositionMs, got.Completed, err)
	}
}

// TestProgressSerialSeek checks coalescing behind a blocked write and a deliberate backward seek.
func TestProgressSerialSeek(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var q progressQueue
		gate := make(chan struct{})
		var writes []int64
		w := progressWriter{q: &q, async: func(f func()) { go f() }, write: func(p progressSnapshot) error {
			writes = append(writes, p.pos)
			if p.pos == 80 {
				<-gate
				return context.DeadlineExceeded
			}
			return nil
		}}
		p := progressSnapshot{mid: "m", ed: "e", gen: 1, pos: 80}
		w.submit(p)
		synctest.Wait()
		p.pos = 90
		w.submit(p)
		p.gen, p.pos = 2, 20
		w.submit(p)
		p.gen, p.pos = 1, 99
		w.submit(p)
		if got := q.resume(resolver.Candidate{MediaID: p.mid, EditionID: p.ed}, -1); got != 20 {
			t.Fatalf("reopen would resume at %d", got)
		}
		if w.flush(time.Second) {
			t.Fatal("blocked write reported success")
		}
		close(gate)
		if !w.flush(time.Second) || !slices.Equal(writes, []int64{80, 20}) {
			t.Fatalf("writes %v", writes)
		}
	})
}

// TestMobileProgressAsyncClose holds the real database writer until the player
// has closed, then checks the final position through the storage API.
func TestMobileProgressAsyncClose(t *testing.T) {
	a, node := newTestApp(t, false)
	a.unsub()
	a.unsub = nil
	ms := a.ensureMobile()
	ms.background = true
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	ms.playState.PositionMs, ms.playState.DurationMs = 80000, 100000
	gate := make(chan struct{})
	a.async = func(fn func()) { go func() { <-gate; fn() }() }
	a.mobileSaveProgressNow()
	ms.playState.PositionMs = 20000
	a.closeMobileExo()
	close(gate)
	if !a.flushPlayerProgress(2 * time.Second) {
		t.Fatal("local commit not acknowledged")
	}
	got, err := node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || got.PositionMs != 20000 {
		t.Fatalf("position %d, err %v", got.PositionMs, err)
	}
	ms.playState.PositionMs = 0
}

// TestProgressReceipts checks retrying a failed commit and a failed push independently.
func TestProgressReceipts(t *testing.T) {
	var q progressQueue
	writes, pushes := 0, 0
	w := progressWriter{q: &q, async: func(f func()) { f() }, write: func(progressSnapshot) error {
		writes++
		if writes == 1 {
			return context.DeadlineExceeded
		}
		return nil
	}, push: func() bool { pushes++; return pushes > 1 }}
	p := progressSnapshot{mid: "m", ed: "e", pos: 42, push: true}
	w.submit(p)
	if pushes != 0 {
		t.Fatal("pushed uncommitted progress")
	}
	w.submit(p)
	w.submit(p)
	w.submit(p)
	if writes != 2 || pushes != 2 {
		t.Fatalf("writes %d pushes %d", writes, pushes)
	}
}

// TestProgressExitRetriesOtherEdition checks shutdown retries and independence from network latency.
func TestProgressExitRetriesOtherEdition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var q progressQueue
		gate := make(chan struct{})
		var writes []identity.EditionID
		w := progressWriter{q: &q, async: func(f func()) { go f() }, write: func(p progressSnapshot) error {
			writes = append(writes, p.ed)
			if len(writes) == 1 {
				return context.DeadlineExceeded
			}
			return nil
		}, push: func() bool { <-gate; return true }}
		defer close(gate)
		w.submit(progressSnapshot{mid: "m", ed: "a", pos: 10, gen: 1})
		synctest.Wait()
		w.submit(progressSnapshot{mid: "m", ed: "b", pos: 15, gen: 2, push: true})
		synctest.Wait()
		if !w.flush(time.Second) || !slices.Equal(writes, []identity.EditionID{"a", "b", "a"}) {
			t.Fatalf("writes %v", writes)
		}
	})
}
