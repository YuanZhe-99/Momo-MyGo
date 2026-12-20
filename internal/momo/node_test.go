package momo

import (
	"context"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestNodeLifecycleAndStreamBoundary(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	n, err := Open(context.Background(), t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = n.Close() })

	ctx := context.Background()
	root := t.TempDir()
	lib, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "Synthetic", Roots: []string{root}})
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if lib.Mode != storage.ModeIndexOnly {
		t.Fatalf("mode = %q, want %q", lib.Mode, storage.ModeIndexOnly)
	}

	mediaPath := filepath.Join(root, "MOMO-104.mp4")
	if err := os.WriteFile(mediaPath, []byte("synthetic-mp4-bytes-0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}

	w, ed, mf, err := n.RegisterWork(ctx, RegisterWorkInput{
		LibraryID:    lib.LibraryID,
		RawCode:      "MOMO-104.mp4",
		Title:        "Summer Harbor Walk",
		EditionLabel: "Original",
		CutKind:      identity.CutStandard,
		DurationMs:   7080_000,
		RootPath:     root,
		RelPath:      "MOMO-104.mp4",
		VideoCodec:   "av1",
		Container:    "mp4",
		SizeBytes:    30,
	})
	if err != nil {
		t.Fatalf("RegisterWork: %v", err)
	}

	resolved, _, err := n.ResolveLocalStreamFile(ctx, mf.FileID)
	if err != nil {
		t.Fatalf("ResolveLocalStreamFile valid file: %v", err)
	}
	if filepath.Base(resolved) != "MOMO-104.mp4" {
		t.Fatalf("resolved = %q, want MOMO-104.mp4", resolved)
	}

	// Hostile FileID must be rejected.
	if _, _, err := n.ResolveLocalStreamFile(ctx, "../../etc/passwd"); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("expected ErrAccessDenied for traversal FileID, got %v", err)
	}

	// Register a traversal RelPath and confirm boundary blocks it.
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	relEscape, err := filepath.Rel(root, outside)
	if err == nil {
		badFile, err := n.Store().AddMediaFile(ctx, identity.MediaFile{
			MediaID: w.MediaID, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
			RootPath: root, RelPath: relEscape, Available: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := n.ResolveLocalStreamFile(ctx, badFile.FileID); !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("expected ErrAccessDenied for escaped RelPath, got %v", err)
		}
	}

	st, err := n.Status(ctx)
	if err != nil || st.LibraryCount != 1 || st.GlobalWorks != 1 || st.LocalWorks != 1 || st.RemoteAccessEnabled {
		t.Fatalf("unexpected status: %+v err=%v", st, err)
	}
}
