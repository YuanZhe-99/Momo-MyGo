package momo

import (
	"context"
	"encoding/json"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestStageAndApplyPendingDBRestoreAndDiagnosticsJSON(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	n, err := Open(ctx, dir, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	lib, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "BeforeLib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	snapDir := t.TempDir()
	if err := n.ExportLocalDBSnapshot(ctx, snapDir); err != nil {
		t.Fatalf("ExportLocalDBSnapshot: %v", err)
	}
	// Mutate live DB after snapshot.
	_, _, _, err = n.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "RST-999", Title: "After Snapshot"})
	if err != nil {
		t.Fatal(err)
	}

	// Corrupt snapshot must be rejected.
	badSnap := t.TempDir()
	_ = os.WriteFile(filepath.Join(badSnap, "catalog.db"), []byte("not-sqlite"), 0o600)
	_ = os.WriteFile(filepath.Join(badSnap, "media.db"), []byte("not-sqlite"), 0o600)
	_ = os.WriteFile(filepath.Join(badSnap, "userdata.db"), []byte("not-sqlite"), 0o600)
	if err := n.StageLocalDBRestore(ctx, badSnap); err == nil {
		t.Fatal("expected corrupt snapshot to be rejected")
	}

	// WriteDiagnosticsJSON writes valid redacted JSON.
	diagPath := filepath.Join(t.TempDir(), "diag.json")
	if _, err := n.WriteDiagnosticsJSON(ctx, diagPath); err != nil {
		t.Fatalf("WriteDiagnosticsJSON: %v", err)
	}
	raw, err := os.ReadFile(diagPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed DiagnosticsBundle
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Telemetry != "permanently_off" {
		t.Fatalf("invalid diagnostics JSON: %s err=%v", string(raw), err)
	}

	// Stage valid snapshot and reopen node -> post-snapshot work is gone, pre-restore safety backup exists.
	if err := n.StageLocalDBRestore(ctx, snapDir); err != nil {
		t.Fatalf("StageLocalDBRestore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "upgrade-backup-pre-restore")); err != nil {
		t.Fatalf("expected upgrade-backup-pre-restore safety backup: %v", err)
	}
	_ = n.Close()

	n2, err := Open(ctx, dir, func() time.Time { return now.Add(time.Minute) })
	if err != nil {
		t.Fatalf("reopen after staged restore: %v", err)
	}
	defer n2.Close()
	st, _ := n2.Status(ctx)
	if st.LocalWorks != 0 {
		t.Fatalf("expected 0 local works after restoring pre-mutation snapshot, got %d", st.LocalWorks)
	}
	if _, err := os.Stat(filepath.Join(dir, ".pending-db-restore")); !os.IsNotExist(err) {
		t.Fatal("expected .pending-db-restore to be cleaned up after apply")
	}
}

func TestAutoOrganizeHighConfidenceAndExportLibraryNFOs(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "ORG-101.mp4"), []byte("video-a"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "homeclip.mp4"), []byte("video-b"), 0o600)
	lib, err := n.CreateLibrary(ctx, CreateLibraryInput{
		Name:         "AutoOrg",
		Roots:        []string{root},
		Mode:         storage.ModeOrganize,
		PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = n.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "ORG-101", Title: "Verified Work",
		RootPath: root, RelPath: "ORG-101.mp4", SizeBytes: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = n.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "", Title: "Unmatched Local",
		RootPath: root, RelPath: "homeclip.mp4", SizeBytes: 7,
	})
	if err != nil {
		t.Fatal(err)
	}

	batch, err := n.AutoOrganizeHighConfidence(ctx, lib.LibraryID)
	if err != nil || batch.MovedCount != 1 {
		t.Fatalf("AutoOrganizeHighConfidence = %+v err=%v, want 1 moved", batch, err)
	}
	if _, err := os.Stat(filepath.Join(root, "ORG-101", "ORG-101.mp4")); err != nil {
		t.Fatalf("verified file not moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "homeclip.mp4")); err != nil {
		t.Fatalf("local unmatched file should NOT be auto-moved: %v", err)
	}

	exp, skip, failed, err := n.ExportLibraryNFOs(ctx, lib.LibraryID, false)
	if err != nil || exp != 2 || skip != 0 || failed != 0 {
		t.Fatalf("ExportLibraryNFOs(1st) = (%d,%d,%d,%v), want (2,0,0,nil)", exp, skip, failed, err)
	}
	exp2, skip2, _, err := n.ExportLibraryNFOs(ctx, lib.LibraryID, false)
	if err != nil || exp2 != 0 || skip2 != 2 {
		t.Fatalf("ExportLibraryNFOs(2nd) = (%d,%d,%v), want (0,2,nil)", exp2, skip2, err)
	}
	_ = identity.NamespaceStandard
}

func TestCustomFetchProviderAndDeleteBackupRule(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	rec, err := n.UpsertCustomFetchProvider(ctx, "", "My Studio API", "https://example.invalid/api", "tok-secret")
	if err != nil || rec.ProviderID != "custom_my_studio_api" {
		t.Fatalf("UpsertCustomFetchProvider = %+v err=%v", rec, err)
	}
	if !n.HasFetchCredential(rec.ProviderID) {
		t.Fatal("expected custom credential loaded in memory")
	}
	if err := n.DeleteCustomFetchProvider(ctx, "official"); err == nil {
		t.Fatal("refuse deleting built-in provider")
	}
	if err := n.DeleteCustomFetchProvider(ctx, rec.ProviderID); err != nil {
		t.Fatalf("DeleteCustomFetchProvider: %v", err)
	}

	if err := n.SetFetchFieldPriority(ctx, "title", []string{"official", "general"}); err != nil {
		t.Fatal(err)
	}
	prios, err := n.ListFetchFieldPriorities(ctx)
	if err != nil || len(prios["title"]) != 2 || prios["title"][0] != "official" {
		t.Fatalf("unexpected field priorities: %+v err=%v", prios, err)
	}

	lib, _ := n.CreateLibrary(ctx, CreateLibraryInput{Name: "BkLib", Roots: []string{t.TempDir()}})
	rule, err := n.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID: lib.LibraryID, TargetNodeID: identity.NewNodeID(),
		Mode: storage.BackupFavorites, ScheduleHours: 24, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.DeleteBackupRule(ctx, rule.RuleID); err != nil {
		t.Fatalf("DeleteBackupRule: %v", err)
	}
	rules, _ := n.ListBackupRules(ctx)
	if len(rules) != 0 {
		t.Fatalf("expected 0 backup rules after delete, got %d", len(rules))
	}
}
