package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func TestWatcherWaitsForFileStabilityBeforeTriggering(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := t.TempDir()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Watch Lib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}

	var calls []identity.LibraryID
	w := New(st, time.Second, 2, func(_ context.Context, lid identity.LibraryID) {
		calls = append(calls, lid)
	})

	// Initial baseline poll.
	if _, err := w.Poll(ctx); err != nil {
		t.Fatal(err)
	}

	// New file appears while still being written (size grows between polls).
	target := filepath.Join(root, "MOMO-505.mp4")
	if err := os.WriteFile(target, []byte("chunk1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ready, _ := w.Poll(ctx); len(ready) != 0 {
		t.Fatalf("expected 0 ready on first observation, got %v", ready)
	}
	// File grows -> stability counter must reset!
	if err := os.WriteFile(target, []byte("chunk1-chunk2-final"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ready, _ := w.Poll(ctx); len(ready) != 0 {
		t.Fatalf("expected 0 ready while file is still growing, got %v", ready)
	}
	// Next poll with unchanged size/mtime reaches quietPolls=2 and triggers!
	ready, err := w.Poll(ctx)
	if err != nil || len(ready) != 1 || ready[0] != lib.LibraryID || len(calls) != 1 {
		t.Fatalf("expected stabilized trigger for %s, got ready=%v calls=%v err=%v", lib.LibraryID, ready, calls, err)
	}

	// Aborted/deleted file during pending phase must be pruned without triggering or leaking memory.
	tempDrop := filepath.Join(root, "MOMO-999.mp4")
	if err := os.WriteFile(tempDrop, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.pending[tempDrop]; !ok {
		t.Fatal("expected tempDrop in pending after first observation")
	}
	_ = os.Remove(tempDrop)
	if ready, err := w.Poll(ctx); err != nil || len(ready) != 0 {
		t.Fatalf("removed pending file should not trigger ready=%v err=%v", ready, err)
	}
	if _, ok := w.pending[tempDrop]; ok {
		t.Fatal("expected vanished pending entry to be pruned")
	}
}
