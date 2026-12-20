package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
)

type blockingProvider struct {
	started chan struct{}
}

func (b *blockingProvider) ID() string                    { return "local" }
func (b *blockingProvider) Version() string               { return "1" }
func (b *blockingProvider) SupportsNamespace(string) bool { return true }
func (b *blockingProvider) Lookup(ctx context.Context, _ fetch.LookupQuery) (fetch.Candidate, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return fetch.Candidate{}, ctx.Err()
}

func TestCancelTaskCancelsRunningContextAndDiagnosticsSizes(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close() })

	// 1. ExportDiagnosticsBundle must read from <dataDir>/db/*.db (all 3 non-zero!).
	diag, err := n.ExportDiagnosticsBundle(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"catalog.db", "media.db", "userdata.db"} {
		if diag.DatabaseBytes[name] <= 0 {
			t.Fatalf("diagnostics reported 0 bytes for %s: %+v", name, diag.DatabaseBytes)
		}
	}

	// 2. CancelTask actually cancels a running Fetch context.
	root := t.TempDir()
	lib, _ := n.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{root}})
	_ = os.WriteFile(filepath.Join(root, "CAN-001.mp4"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "CAN-002.mp4"), []byte("y"), 0o600)
	_, _, _, _ = n.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "CAN-001.mp4", Title: "One", RootPath: root, RelPath: "CAN-001.mp4"})
	_, _, _, _ = n.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "CAN-002.mp4", Title: "Two", RootPath: root, RelPath: "CAN-002.mp4"})

	bp := &blockingProvider{started: make(chan struct{}, 1)}
	n.FetchEngine().Register(bp)

	done := make(chan error, 1)
	go func() {
		_, err := n.RunFetchMissing(ctx, lib.LibraryID, fetch.ModeFillMissing)
		done <- err
	}()

	select {
	case <-bp.started:
	case <-time.After(3 * time.Second):
		t.Fatal("blocking provider never started")
	}

	tasks, _ := n.ListTasks(ctx, 10)
	var runningID string
	for _, tk := range tasks {
		if tk.Status == "running" {
			runningID = tk.TaskID
			break
		}
	}
	if runningID == "" {
		t.Fatalf("expected a running task, got %+v", tasks)
	}
	if err := n.CancelTask(ctx, runningID); err != nil {
		t.Fatal(err)
	}
	select {
	case runErr := <-done:
		if runErr == nil {
			t.Fatal("expected cancelled error from RunFetchMissing")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunFetchMissing did not stop promptly after CancelTask")
	}
}
