package gui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/organize"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	"github.com/YuanZhe-99/Momo-MyGo/internal/updater"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestCodeEditDeviceRenameOrganizeGuardAndSnapshotCleanupUI(t *testing.T) {
	ctx := context.Background()

	a, node := newTestApp(t, true)
	if err := node.SetDisplayName(ctx, "Desk Alpha"); err != nil {
		t.Fatal(err)
	}
	lib, err := node.Store().CreateLibrary(ctx, storage.Library{
		Name: "OrgLib", Roots: []string{t.TempDir()}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.status = core.NodeStatus{DisplayName: "Desk Alpha"}
	a.libraries = []storage.Library{lib}
	a.selectedOrgLib = lib.LibraryID

	// 1. WorkDetail edit form exposes catalog code input.
	mid := identity.NewLocalMediaID()
	det := &core.WorkDetail{
		Work: identity.Work{MediaID: mid, Namespace: identity.NamespaceLocal, Code: "", Title: "Uncoded Clip"},
	}
	a.page = pageWorkDetail
	a.selectedWork = mid
	a.workDetail = det
	a.editingWork = true
	a.populateEditForm(det)

	tt := ui.NewTester(a.view, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	foundCodePlaceholder := false
	for _, info := range tt.AccessAll() {
		if info.Placeholder == L.In("en").WorkCodeHint() {
			foundCodePlaceholder = true
			break
		}
	}
	if !foundCodePlaceholder {
		t.Fatalf("expected catalog code placeholder %q in workEditForm", L.In("en").WorkCodeHint())
	}
	if !tt.HasText("Desk Alpha") {
		t.Fatalf("expected sidebar machineName to display custom DisplayName 'Desk Alpha'")
	}

	// 2. Organize dry-run shows dedicated ReasonMissingCode message.
	a.editingWork = false
	a.page = pageOrganize
	a.organizePlan = &organize.Plan{
		LibraryID: lib.LibraryID, Template: "{Code}/{Code}.{Ext}", ConflictCount: 1,
		Items: []organize.PlanItem{
			{OpID: "op1", SrcRel: "raw.mp4", DstRel: "raw.mp4", Status: "skipped_conflict", Reason: organize.ReasonMissingCode},
		},
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").OrganizeSkippedMissingCode()) {
		t.Fatalf("expected OrganizeSkippedMissingCode label in organize preview")
	}

	// 3. Settings Updates tab renders snapshot prune & per-row delete controls.
	now := time.Now().UTC()
	a.localSnapshots = []updater.BackupInfo{
		{Name: "upgrade-backup-0.1.3", Dir: "/tmp/a", TotalBytes: 2048, CreatedAt: now},
		{Name: "upgrade-backup-0.1.2", Dir: "/tmp/b", TotalBytes: 1024, CreatedAt: now.Add(-time.Hour)},
	}
	a.settingsOpen = true
	a.settingsTab = settingsTabUpdates
	a.changed()
	tt.Frame()
	if _, ok := tt.AccessNamed(L.In("en").SettingsSnapPrune()); !ok {
		t.Fatalf("expected %q button in Settings Updates tab", L.In("en").SettingsSnapPrune())
	}
	if _, ok := tt.AccessNamed(L.In("en").SettingsSnapDelete()); !ok {
		t.Fatalf("expected %q button in Settings Updates tab", L.In("en").SettingsSnapDelete())
	}

	// 4. Settings General tab renders device name edit control.
	a.settingsTab = settingsTabGeneral
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsDeviceName()) {
		t.Fatalf("expected %q row in Settings General tab", L.In("en").SettingsDeviceName())
	}
}
