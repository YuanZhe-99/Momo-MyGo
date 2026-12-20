package testorganize

import (
	"context"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestApplyPlanWithProgressReportsIncrementalUpdates(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	in := filepath.Join(root, "in")
	_ = os.MkdirAll(in, 0o755)
	_ = os.WriteFile(filepath.Join(in, "MOMO-501.mp4"), []byte("one"), 0o600)
	_ = os.WriteFile(filepath.Join(in, "MOMO-502.mp4"), []byte("two"), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "Prog", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil || plan.ReadyCount != 2 {
		t.Fatalf("PlanLibrary = %+v err=%v", plan, err)
	}

	var updates []ApplyProgress
	batch, err := ApplyPlanWithProgress(ctx, st, plan, false, func(pr ApplyProgress) {
		updates = append(updates, pr)
	})
	if err != nil || batch.MovedCount != 2 || batch.FailedCount != 0 {
		t.Fatalf("ApplyPlanWithProgress = %+v err=%v", batch, err)
	}
	if len(updates) < 3 {
		t.Fatalf("expected >= 3 progress updates, got %+v", updates)
	}
	if updates[0].Done != 0 || updates[0].Total != 2 || updates[0].Percent != 0 {
		t.Fatalf("unexpected initial progress: %+v", updates[0])
	}
	last := updates[len(updates)-1]
	if last.Done != 2 || last.Total != 2 || last.Moved != 2 || last.Percent != 100 {
		t.Fatalf("unexpected final progress: %+v", last)
	}
	sawMid := false
	sawName := false
	for _, u := range updates {
		if u.Done == 1 && u.Percent == 50 {
			sawMid = true
		}
		if u.CurrentName == "MOMO-501.mp4" || u.CurrentName == "MOMO-502.mp4" {
			sawName = true
		}
	}
	if !sawMid || !sawName {
		t.Fatalf("expected 50%% midpoint and current filename in updates: %+v", updates)
	}
}

func TestPlanAndApplyExcludeRecoveryAreaAndRemovedFiles(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	in := filepath.Join(root, "in")
	recDir := filepath.Join(root, ".momo-recovery", "sync")
	trashDir := filepath.Join(root, ".momo-trash")
	_ = os.MkdirAll(in, 0o755)
	_ = os.MkdirAll(recDir, 0o755)
	_ = os.MkdirAll(trashDir, 0o755)

	keepAbs := filepath.Join(in, "MOMO-601.mp4")
	staleAbs := filepath.Join(in, "MOMO-602.mp4")
	recAbs := filepath.Join(recDir, "MOMO-603-deadbeef.mp4")
	trashAbs := filepath.Join(trashDir, "MOMO-604.mp4")
	_ = os.WriteFile(keepAbs, []byte("keep-bytes"), 0o600)
	_ = os.WriteFile(staleAbs, []byte("stale-bytes"), 0o600)
	_ = os.WriteFile(recAbs, []byte("rec-bytes"), 0o600)
	_ = os.WriteFile(trashAbs, []byte("trash-bytes"), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "SafeOrg", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}

	addWorkFile := func(code, rel, syncID string) (identity.MediaID, identity.MediaFile) {
		mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, code)
		_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: code, Source: storage.SourceUser,
		})
		ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
		mf, err := st.AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
			RootPath: root, RelPath: rel, SizeBytes: 10, Available: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if syncID != "" {
			_, _ = st.UpdateMediaFileSyncMeta(ctx, mf.FileID, syncID, "", 1, st.LocalNode(), 1, st.LocalNode(), true)
		}
		return mid, mf
	}

	addWorkFile("MOMO-601", "in/MOMO-601.mp4", "")
	midStale, mfStale := addWorkFile("MOMO-602", "in/MOMO-602.mp4", "")
	midRec, mfRec := addWorkFile("MOMO-603", ".momo-recovery/sync/MOMO-603-deadbeef.mp4", "")
	addWorkFile("MOMO-604", ".momo-trash/MOMO-604.mp4", "")

	// Stale DB row whose original file was moved into recovery (sync_file_id matches active recovery).
	midGhost, _ := addWorkFile("MOMO-605", "in/MOMO-605.mp4", "00000000000000000000000000000605")
	_, _ = st.RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID:    lib.LibraryID,
		SyncFileID:   "00000000000000000000000000000605",
		MediaID:      midGhost,
		Reason:       "duplicate_cleanup",
		OrigRootPath: root,
		OrigRelPath:  "in/MOMO-605.mp4",
		RecoveryPath: filepath.Join(recDir, "MOMO-605.mp4"),
		State:        "committed",
		ExpiresAt:    time.Now().UTC().Add(14 * 24 * time.Hour),
	})

	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ReadyCount != 2 {
		t.Fatalf("expected only MOMO-601 and MOMO-602 planned (recovery/trash/ghost excluded), got ready=%d items=%+v", plan.ReadyCount, plan.Items)
	}

	// Simulate duplicate cleanup moving MOMO-602 into recovery AFTER preview was built.
	movedToRec := filepath.Join(recDir, "MOMO-602-cleaned.mp4")
	if err := os.Rename(staleAbs, movedToRec); err != nil {
		t.Fatal(err)
	}
	_ = st.DeleteMediaFile(ctx, mfStale.FileID)
	_, _ = st.RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID:    lib.LibraryID,
		MediaID:      midStale,
		Reason:       "duplicate_cleanup",
		OrigRootPath: root,
		OrigRelPath:  "in/MOMO-602.mp4",
		RecoveryPath: movedToRec,
		State:        "committed",
		ExpiresAt:    time.Now().UTC().Add(14 * 24 * time.Hour),
	})

	// Also inject a stale plan item pointing directly inside .momo-recovery/.
	plan.Items = append(plan.Items, PlanItem{
		OpID:    string(identity.NewFileID()),
		FileID:  mfRec.FileID,
		MediaID: midRec,
		Code:    "MOMO-603",
		SrcRoot: root,
		SrcRel:  ".momo-recovery/sync/MOMO-603-deadbeef.mp4",
		DstRoot: root,
		DstRel:  "MOMO-603/MOMO-603.mp4",
		Status:  "ready",
	})
	plan.ReadyCount++

	batch, err := ApplyPlanWithProgress(ctx, st, plan, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if batch.MovedCount != 1 || batch.FailedCount != 0 || batch.Status != "committed" {
		t.Fatalf("expected moved=1 failed=0 committed (recovered files skipped), got %+v", batch)
	}
	if _, err := os.Stat(filepath.Join(root, "MOMO-601", "MOMO-601.mp4")); err != nil {
		t.Fatalf("expected MOMO-601 moved: %v", err)
	}
	if _, err := os.Stat(recAbs); err != nil {
		t.Fatalf("expected MOMO-603 to remain untouched in .momo-recovery: %v", err)
	}
	if _, err := os.Stat(movedToRec); err != nil {
		t.Fatalf("expected MOMO-602 to remain untouched in .momo-recovery: %v", err)
	}
	if _, err := os.Stat(trashAbs); err != nil {
		t.Fatalf("expected MOMO-604 to remain untouched in .momo-trash: %v", err)
	}
}

func TestMissingCodeFolderNormalizeRenderAndPlan(t *testing.T) {
	normCases := []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"0000/Unknown", "0000/Unknown"},
		{`\0000\Unknown\`, "0000/Unknown"},
		{"{Year}/Unknown", "{Year}/Unknown"},
		{"../.momo-recovery/Unknown", "Unknown"},
		{"../../", ""},
		{".hidden/.secret", ""},
	}
	for _, tc := range normCases {
		if got := NormalizeMissingCodeFolder(tc.in); got != tc.want {
			t.Errorf("NormalizeMissingCodeFolder(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := RenderMissingCodeFolder("{Year}/Unknown", "2024-05-01", "0000"); got != "2024/Unknown" {
		t.Fatalf("RenderMissingCodeFolder dated = %q, want 2024/Unknown", got)
	}
	if got := RenderMissingCodeFolder("{Year}/Unknown", "", "0000"); got != "0000/Unknown" {
		t.Fatalf("RenderMissingCodeFolder undated custom = %q, want 0000/Unknown", got)
	}
	if got := RenderMissingCodeFolder("{Year}/Unknown", "", ""); got != "Unknown Year/Unknown" {
		t.Fatalf("RenderMissingCodeFolder undated default = %q, want Unknown Year/Unknown", got)
	}

	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "in"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "other"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "0000", "Unknown"), 0o755)

	writeF := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeF("in/raw-clip.mp4", "raw-1")
	writeF("in/raw-clip.srt", "sub-1")
	writeF("in/dated-clip.mp4", "dated-1")
	writeF("other/raw-clip.mp4", "raw-dup-name")
	writeF("0000/Unknown/already.mp4", "already-1")
	writeF("in/MOMO-777.mp4", "coded-1")

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name:              "Uncoded",
		Roots:             []string{root},
		Mode:              storage.ModeOrganize,
		PathTemplate:      "{Year}/{Code}/{Code}.{Ext}",
		UnknownYearLabel:  "0000",
		MissingCodeFolder: "{Year}/Unknown",
		MoveSidecars:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	addItem := func(code, year, rel, syncID string) {
		mid := identity.NewLocalMediaID()
		ns := identity.NamespaceLocal
		if code != "" {
			mid, _ = identity.MediaIDForCode(identity.NamespaceStandard, code)
			ns = identity.NamespaceStandard
		}
		_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID: mid, Namespace: ns, Code: code, Title: filepath.Base(rel), ReleaseDate: year, Source: storage.SourceUser,
		})
		ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
		mf, err := st.AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
			RootPath: root, RelPath: rel, SizeBytes: 8, Available: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if syncID != "" {
			_, _ = st.UpdateMediaFileSyncMeta(ctx, mf.FileID, syncID, "", 1, st.LocalNode(), 1, st.LocalNode(), true)
		}
	}
	addItem("", "", "in/raw-clip.mp4", "00000000000000000000000000000001")
	addItem("", "2025-01-10", "in/dated-clip.mp4", "00000000000000000000000000000003")
	addItem("", "", "other/raw-clip.mp4", "00000000000000000000000000000002")
	addItem("", "", "0000/Unknown/already.mp4", "00000000000000000000000000000004")
	addItem("MOMO-777", "2026-01-01", "in/MOMO-777.mp4", "00000000000000000000000000000005")

	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ReadyCount != 3 || plan.NoopCount != 1 || plan.ConflictCount != 1 {
		t.Fatalf("plan counts = ready:%d noop:%d conflict:%d want 3/1/1 (%+v)", plan.ReadyCount, plan.NoopCount, plan.ConflictCount, plan.Items)
	}
	bySrc := map[string]PlanItem{}
	for _, it := range plan.Items {
		bySrc[it.SrcRel] = it
	}
	if bySrc["in/raw-clip.mp4"].DstRel != "0000/Unknown/raw-clip.mp4" || len(bySrc["in/raw-clip.mp4"].Companions) != 1 {
		t.Fatalf("unexpected raw-clip item: %+v", bySrc["in/raw-clip.mp4"])
	}
	if bySrc["in/dated-clip.mp4"].DstRel != "2025/Unknown/dated-clip.mp4" {
		t.Fatalf("unexpected dated-clip item: %+v", bySrc["in/dated-clip.mp4"])
	}
	if bySrc["other/raw-clip.mp4"].Status != "skipped_conflict" {
		t.Fatalf("expected same-name uncoded file skipped_conflict, got %+v", bySrc["other/raw-clip.mp4"])
	}
	if bySrc["0000/Unknown/already.mp4"].Status != "noop" {
		t.Fatalf("expected already-placed file noop, got %+v", bySrc["0000/Unknown/already.mp4"])
	}
	if bySrc["in/MOMO-777.mp4"].DstRel != "2026/MOMO-777/MOMO-777.mp4" {
		t.Fatalf("unexpected coded item: %+v", bySrc["in/MOMO-777.mp4"])
	}

	batch, err := ApplyPlan(ctx, st, plan, false)
	if err != nil || batch.MovedCount != 3 || batch.FailedCount != 0 {
		t.Fatalf("ApplyPlan = %+v err=%v", batch, err)
	}
	if _, err := os.Stat(filepath.Join(root, "0000", "Unknown", "raw-clip.srt")); err != nil {
		t.Fatalf("expected companion subtitle moved: %v", err)
	}
	if err := UndoBatch(ctx, st, batch.BatchID); err != nil {
		t.Fatalf("UndoBatch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "in", "raw-clip.mp4")); err != nil {
		t.Fatalf("expected raw-clip restored on undo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "in", "raw-clip.srt")); err != nil {
		t.Fatalf("expected raw-clip.srt restored on undo: %v", err)
	}
}
