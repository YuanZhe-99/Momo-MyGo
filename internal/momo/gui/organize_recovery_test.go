package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/probe"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestOrganizeProgressBarAndManualRecoveryDeleteUI(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, _ := newTestApp(t, true)
	en := L.In("en")

	root := t.TempDir()
	lib, err := a.node.Store().CreateLibrary(ctx, storage.Library{
		Name: "Films", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.libraries = []storage.Library{lib}
	a.selectedOrgLib = lib.LibraryID
	a.syncOrganizeInputs(&lib)

	// 1. Organize page displays live scanBar progress for a running organize task and disables Preview/Apply.
	a.organizePlan = &organize.Plan{
		LibraryID:  lib.LibraryID,
		ReadyCount: 2,
	}
	a.tasks = []storage.TaskRecord{
		{
			TaskID:      "tk-org-1",
			Kind:        "organize",
			Title:       "Organize · Films",
			Detail:      "1 / 2 · MOMO-104.mp4",
			Status:      "running",
			LibraryID:   string(lib.LibraryID),
			ProgressPct: 50,
		},
	}
	a.page = pageOrganize
	a.changed()

	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetLocale("en")
	tt.Frame()

	for _, want := range []string{"Organize · Films", "1 / 2 · MOMO-104.mp4", "50%"} {
		if !tt.HasText(want) {
			t.Fatalf("Organize page missing progress text %q; texts=%v", want, tt.Texts())
		}
	}
	if info, ok := tt.AccessNamed(en.OrganizePreviewBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Preview disabled while organizing, ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed(en.OrgApplyCount("2")); !ok || !info.Disabled {
		t.Fatalf("expected Apply disabled while organizing, ok=%v info=%+v", ok, info)
	}

	// Clearing task while st.orgBusy && orgAction == "apply" still renders fallback applying bar.
	a.tasks = nil
	mst := a.getManageState()
	mst.orgBusy = true
	mst.orgAction = "apply"
	a.changed()
	tt.Frame()
	if !tt.HasText(en.OrganizeApplyingTitle()) {
		t.Fatalf("expected fallback applying title %q; texts=%v", en.OrganizeApplyingTitle(), tt.Texts())
	}
	mst.orgBusy = false
	mst.orgAction = ""

	// 2. Duplicates cleanup clears stale a.organizePlan.
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-910")
	_, _ = a.node.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "MOMO-910", Title: "Dup", Source: storage.SourceUser,
	})
	ed, _ := a.node.Store().AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
	pA := filepath.Join(root, "MOMO-910-a.mp4")
	pB := filepath.Join(root, "MOMO-910-b.mp4")
	_ = os.WriteFile(pA, []byte("aaaa"), 0o600)
	_ = os.WriteFile(pB, []byte("bbbbbb"), 0o600)
	_, _ = a.node.Store().AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: root, RelPath: "MOMO-910-a.mp4", SizeBytes: 4, Available: true})
	fB, _ := a.node.Store().AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: root, RelPath: "MOMO-910-b.mp4", SizeBytes: 6, Available: true})
	a.runDuplicateCleanup([]identity.FileID{fB.FileID}, "")
	if a.organizePlan != nil {
		t.Fatal("expected runDuplicateCleanup to clear stale a.organizePlan")
	}

	// 3. Duplicates -> Recovery tab supports two-step manual Delete and Delete all.
	mst.dupLoaded = true
	mst.dupFilter = "recovery"
	a.page = pageDuplicates
	a.changed()
	tt.Frame()

	if !tt.HasText("MOMO-910-b.mp4") {
		t.Fatalf("expected MOMO-910-b.mp4 in recovery tab; texts=%v", tt.Texts())
	}
	if _, ok := tt.AccessNamed(en.RecoveryDeleteAll()); !ok {
		t.Fatalf("expected %q button in recovery tab", en.RecoveryDeleteAll())
	}
	// First click on Delete opens confirmation without deleting file yet.
	if err := tt.Click(en.DupActionDelete()); err != nil {
		t.Fatalf("Click %q: %v", en.DupActionDelete(), err)
	}
	tt.Frame()
	if !tt.HasText(en.RecoveryConfirmDelete()) {
		t.Fatalf("expected %q confirmation button; texts=%v", en.RecoveryConfirmDelete(), tt.Texts())
	}
	// Confirm permanent deletion removes recovery entry.
	if err := tt.Click(en.RecoveryConfirmDelete()); err != nil {
		t.Fatalf("Click %q: %v", en.RecoveryConfirmDelete(), err)
	}
	tt.Frame()
	if recs, _ := a.node.ListSyncRecoveries(ctx, lib.LibraryID, "active", 20); len(recs) != 0 {
		t.Fatalf("expected 0 active sync recoveries after delete, got %+v", recs)
	}

	// 3b. Delete all inside Duplicates -> Recovery scopes to duplicate_cleanup and leaves remote_delete intact.
	recSyncDir := filepath.Join(root, ".momo-recovery", "sync")
	_ = os.MkdirAll(recSyncDir, 0o755)
	dupExtra := filepath.Join(recSyncDir, "dup-extra.mp4")
	remExtra := filepath.Join(recSyncDir, "rem-extra.mp4")
	_ = os.WriteFile(dupExtra, []byte("dup"), 0o600)
	_ = os.WriteFile(remExtra, []byte("rem"), 0o600)
	_, _ = a.node.Store().RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID: lib.LibraryID, MediaID: mid, Reason: peersync.RecoveryReasonDuplicateCleanup,
		OrigRootPath: root, OrigRelPath: "dup-extra.mp4", RecoveryPath: dupExtra, OrigBytes: 3,
		State: "committed", ExpiresAt: time.Now().UTC().Add(10 * 24 * time.Hour),
	})
	_, _ = a.node.Store().RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID: lib.LibraryID, MediaID: mid, Reason: peersync.RecoveryReasonRemoteDelete,
		OrigRootPath: root, OrigRelPath: "rem-extra.mp4", RecoveryPath: remExtra, OrigBytes: 3,
		State: "committed", ExpiresAt: time.Now().UTC().Add(10 * 24 * time.Hour),
	})
	a.Refresh()
	tt.Frame()
	if err := tt.Click(en.RecoveryDeleteAll()); err != nil {
		t.Fatalf("Click %q: %v", en.RecoveryDeleteAll(), err)
	}
	tt.Frame()
	if err := tt.Click(en.RecoveryConfirmDeleteAll("1")); err != nil {
		t.Fatalf("Click %q: %v (texts=%v)", en.RecoveryConfirmDeleteAll("1"), err, tt.Texts())
	}
	tt.Frame()
	if _, err := os.Stat(dupExtra); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected dup-extra.mp4 deleted by Delete all, err=%v", err)
	}
	if _, err := os.Stat(remExtra); err != nil {
		t.Fatalf("expected remote_delete rem-extra.mp4 preserved, err=%v", err)
	}

	// 4. Optimizer recovery section supports two-step manual Delete.
	optRecDir := filepath.Join(root, ".momo-recovery")
	_ = os.MkdirAll(optRecDir, 0o755)
	optOrig := filepath.Join(optRecDir, "opt-orig.mp4")
	_ = os.WriteFile(optOrig, []byte("opt-orig-bytes"), 0o600)
	optSHA, _ := probe.HashFile(ctx, optOrig)
	_ = os.WriteFile(filepath.Join(root, "opt-rep.mkv"), []byte("opt-rep"), 0o600)
	oRec, _ := a.node.Store().RecordOptimizerRecovery(ctx, storage.OptimizerRecovery{
		JobID: "oj1", LibraryID: lib.LibraryID, MediaID: mid, OrigFileID: "of1",
		OrigRootPath: root, OrigRelPath: "opt-orig.mp4", ReplacedRelPath: "opt-rep.mkv",
		RecoveryPath: optOrig, OrigSHA256: optSHA, OrigBytes: 14,
		State: "committed", ExpiresAt: time.Now().UTC().Add(14 * 24 * time.Hour),
	})
	a.optRecoveries = []storage.OptimizerRecovery{oRec}
	a.selectedOptLib = lib.LibraryID
	a.page = pageOptimizer
	a.changed()
	tt.Frame()

	if err := tt.Click(en.DupActionDelete()); err != nil {
		t.Fatalf("Click optimizer %q: %v", en.DupActionDelete(), err)
	}
	tt.Frame()
	if !tt.HasText(en.RecoveryConfirmDelete()) {
		t.Fatalf("expected optimizer %q confirmation button", en.RecoveryConfirmDelete())
	}
	if err := tt.Click(en.RecoveryConfirmDelete()); err != nil {
		t.Fatalf("Click optimizer %q: %v", en.RecoveryConfirmDelete(), err)
	}
	tt.Frame()
	if _, err := os.Stat(optOrig); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected optimizer recovery file deleted, err=%v", err)
	}

	// 5. Organize missing-code folder row renders, saves normalized pattern,
	// and replaces stale ReadyCount=1 preview with a fresh preview when unconfirmed.
	a.organizePlan = &organize.Plan{LibraryID: lib.LibraryID, ReadyCount: 1}
	a.page = pageOrganize
	a.changed()
	tt.Frame()
	if !tt.HasText(en.OrganizeMissingCodeFolder()) {
		t.Fatalf("expected %q row on Organize page", en.OrganizeMissingCodeFolder())
	}
	if !tt.HasText(en.OrganizeConfirmChangesTitle()) {
		t.Fatalf("expected %q toggle on Organize page", en.OrganizeConfirmChangesTitle())
	}
	a.organizeMissingCode.Set("../{Year}/Unknown")
	prevRev := lib.OrganizeTemplateRev
	a.saveOrganizeMissingCodeFolder(lib)
	if a.organizePlan == nil || len(a.organizePlan.Items) != 1 || a.organizePlan.LibraryName != "Films" {
		t.Fatalf("expected stale placeholder plan replaced with fresh preview, got %+v", a.organizePlan)
	}
	updatedLib, err := a.node.Store().GetLibrary(ctx, lib.LibraryID)
	if err != nil || updatedLib.MissingCodeFolder != "{Year}/Unknown" || updatedLib.OrganizeTemplateRev <= prevRev {
		t.Fatalf("updated library = %+v (prevRev=%d) err=%v", updatedLib, prevRev, err)
	}

	// 6. Unsaved missing-code folder is honored immediately by runOrganizeDryRun
	// and org-apply stays enabled to apply the freshly previewed move.
	rawPath := filepath.Join(root, "uncoded-clip.mp4")
	if err := os.WriteFile(rawPath, []byte("uncoded-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := a.node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "", Title: "Uncoded", RootPath: root, RelPath: "uncoded-clip.mp4", SizeBytes: 13,
	}); err != nil {
		t.Fatal(err)
	}
	a.organizeMissingCode.Set("0000/Unknown")
	a.runOrganizeDryRun()
	if a.organizePlan == nil || a.organizePlan.ReadyCount != 2 {
		t.Fatalf("expected unsaved missing-code folder preview ReadyCount=2, got %+v", a.organizePlan)
	}
	a.organizeMissingCode.Set("Another folder")
	a.applyOrRunOrganize()
	if _, err := os.Stat(rawPath); err != nil {
		t.Fatal("changed inputs applied a stale preview", err)
	}
	a.organizeMissingCode.Set("0000/Unknown")
	a.applyOrRunOrganize()
	if _, err := os.Stat(filepath.Join(root, "0000", "Unknown", "uncoded-clip.mp4")); err != nil {
		t.Fatalf("expected uncoded-clip.mp4 moved to 0000/Unknown: %v", err)
	}
	finalLib, err := a.node.Store().GetLibrary(ctx, lib.LibraryID)
	if err != nil || finalLib.MissingCodeFolder != "0000/Unknown" || !finalLib.OrganizeConfirmed {
		t.Fatalf("finalLib = %+v err=%v, want MissingCodeFolder=0000/Unknown OrganizeConfirmed=true", finalLib, err)
	}
}
