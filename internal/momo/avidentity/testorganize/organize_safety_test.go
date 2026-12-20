package testorganize

import (
	"context"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/probe"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestCrossVolumeKeepsSourceOnDBCommitFailureAndReportsPartial(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	incoming := filepath.Join(root, "in")
	_ = os.MkdirAll(incoming, 0o755)
	f1 := filepath.Join(incoming, "MOMO-101.mp4")
	f2 := filepath.Join(incoming, "MOMO-102.mp4")
	_ = os.WriteFile(f1, []byte("file-one-bytes"), 0o600)
	_ = os.WriteFile(f2, []byte("file-two-bytes"), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "Org", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil || plan.ReadyCount != 2 {
		t.Fatalf("PlanLibrary ready=%d err=%v", plan.ReadyCount, err)
	}

	// Remove the second file's DB row right before ApplyPlan so UpdateMediaFileLocation fails.
	for _, it := range plan.Items {
		if it.Code == "MOMO-102" {
			_ = st.DeleteMediaFile(ctx, it.FileID)
		}
	}

	batch, err := ApplyPlan(ctx, st, plan, true)
	if err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	if batch.Status != "partial_failure" || batch.MovedCount != 1 || batch.FailedCount != 1 {
		t.Fatalf("expected partial_failure (moved=1 failed=1), got %+v", batch)
	}
	// Failed cross-volume file MUST still exist at its original path, and dst must be cleaned up.
	if got, err := os.ReadFile(f2); err != nil || string(got) != "file-two-bytes" {
		t.Fatalf("source for failed cross-volume op was lost or altered: %q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "MOMO-102", "MOMO-102.mp4")); !os.IsNotExist(err) {
		t.Fatalf("expected staged dst for failed op cleaned up, err=%v", err)
	}

	// UndoBatch recovers the 1 successfully moved file.
	if err := UndoBatch(ctx, st, batch.BatchID); err != nil {
		t.Fatalf("UndoBatch: %v", err)
	}
	if _, err := os.Stat(f1); err != nil {
		t.Fatalf("expected f1 restored after undo: %v", err)
	}
}

func TestApplyRejectsModifiedSourceAndUndoRecoversPartialMove(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	src := filepath.Join(root, "MOMO-201.mp4")
	_ = os.WriteFile(src, []byte("original-content"), 0o600)
	lib, _ := st.CreateLibrary(ctx, storage.Library{Name: "Org", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}"})
	_, _ = scanner.ScanLibrary(ctx, st, lib)

	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil || plan.ReadyCount != 1 {
		t.Fatalf("PlanLibrary: %+v err=%v", plan, err)
	}
	// Mutate source after planning.
	_ = os.WriteFile(src, []byte("mutated-content"), 0o600)
	batch, err := ApplyPlan(ctx, st, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if batch.Status != "failed" || batch.FailedCount != 1 {
		t.Fatalf("expected failed batch for mutated source, got %+v", batch)
	}
	if got, _ := os.ReadFile(src); string(got) != "mutated-content" {
		t.Fatalf("mutated source should remain in place: %q", got)
	}

	// Simulate an interrupted same-volume move recorded with status="failed", stage="moved".
	dst := filepath.Join(root, "MOMO-201", "MOMO-201.mp4")
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	_ = os.Rename(src, dst)
	h, _ := probe.HashFile(ctx, dst)
	b2, err := st.CreateOrganizeBatch(ctx, storage.OrganizeBatch{
		LibraryID: string(lib.LibraryID), LibraryName: "Org", Template: "{Code}/{Code}.{Ext}", Status: "failed",
	}, []storage.OrganizeOp{{
		FileID: identity.NewFileID(), SrcRoot: root, SrcRel: "MOMO-201.mp4",
		DstRoot: root, DstRel: "MOMO-201/MOMO-201.mp4", ContentHash: h,
		Status: "failed", Stage: "moved",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := UndoBatch(ctx, st, b2.BatchID); err != nil {
		t.Fatalf("UndoBatch partial move: %v", err)
	}
	if got, _ := os.ReadFile(src); string(got) != "mutated-content" {
		t.Fatalf("expected UndoBatch to restore partially moved file, got %q", got)
	}
}
