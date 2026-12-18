package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peersync"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestDuplicatesPageEmptyState(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	en := L.In("en")
	st := a.getManageState()
	st.dupLoaded = true
	st.dupReport = core.DuplicateScanReport{Preference: core.DupPrefSubtitle, RecoveryDays: 14}
	a.page = pageDuplicates
	a.changed()

	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetLocale("en")
	tt.Frame()

	if !tt.HasText(en.DupEmptyTitle()) {
		t.Fatalf("expected empty title %q; texts=%v", en.DupEmptyTitle(), tt.Texts())
	}
	if _, ok := tt.AccessNamed(en.NavDuplicates()); !ok {
		t.Fatal("expected Duplicates nav item in sidebar")
	}
}

func TestDuplicatesPageSummaryPresetsConfirmationAndRecovery(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	en := L.In("en")
	libID := identity.NewLibraryID()
	a.libraries = []storage.Library{{LibraryID: libID, Name: "Films"}}

	fExact1 := identity.NewFileID()
	fExact2 := identity.NewFileID()
	fQual4k := identity.NewFileID()
	fQualSub := identity.NewFileID()
	fCut1 := identity.NewFileID()
	fCut2 := identity.NewFileID()

	rep := core.DuplicateScanReport{
		Preference:   core.DupPrefSubtitle,
		RecoveryDays: 14,
		Groups: []core.DuplicateGroup{
			{
				GroupID: "work:m1::::0",
				Kind:    core.DupKindExact,
				MediaID: identity.NewLocalMediaID(),
				Code:    "MOMO-111",
				Title:   "Exact Pair",
				Files: []core.DuplicateFile{
					{File: identity.MediaFile{FileID: fExact1, LibraryID: libID, RelPath: "a/MOMO-111.mp4", Container: "mp4", VideoCodec: "hevc", Width: 1920, Height: 1080, SizeBytes: 2 << 30}, LibraryName: "Films", FileName: "MOMO-111.mp4", ParentDir: "a"},
					{File: identity.MediaFile{FileID: fExact2, LibraryID: libID, RelPath: "b/MOMO-111.mp4", Container: "mp4", VideoCodec: "hevc", Width: 1920, Height: 1080, SizeBytes: 2 << 30}, LibraryName: "Films", FileName: "MOMO-111.mp4", ParentDir: "b"},
				},
			},
			{
				GroupID: "work:m2::::0",
				Kind:    core.DupKindQuality,
				MediaID: identity.NewLocalMediaID(),
				Code:    "MOMO-222",
				Title:   "Quality Pair",
				Files: []core.DuplicateFile{
					{File: identity.MediaFile{FileID: fQual4k, LibraryID: libID, RelPath: "MOMO-222-4k.mp4", Container: "mp4", VideoCodec: "av1", Width: 3840, Height: 2160, SizeBytes: 5 << 30}, LibraryName: "Films", FileName: "MOMO-222-4k.mp4"},
					{File: identity.MediaFile{FileID: fQualSub, LibraryID: libID, RelPath: "MOMO-222-sub.mp4", Container: "mp4", VideoCodec: "h264", Width: 1920, Height: 1080, SizeBytes: 1 << 30}, LibraryName: "Films", FileName: "MOMO-222-sub.mp4", ExternalSubs: []string{"MOMO-222-sub.srt"}},
				},
			},
			{
				GroupID: "cuts:m3",
				Kind:    core.DupKindDifferentCuts,
				MediaID: identity.NewLocalMediaID(),
				Code:    "MOMO-333",
				Title:   "Cuts Pair",
				Files: []core.DuplicateFile{
					{File: identity.MediaFile{FileID: fCut1, LibraryID: libID, RelPath: "MOMO-333.mp4", SizeBytes: 3 << 30}, LibraryName: "Films", FileName: "MOMO-333.mp4"},
					{File: identity.MediaFile{FileID: fCut2, LibraryID: libID, RelPath: "MOMO-333-UC.mp4", SizeBytes: 3 << 30}, LibraryName: "Films", FileName: "MOMO-333-UC.mp4", CutLabel: "Uncensored"},
				},
			},
		},
	}
	core.ApplyDuplicatePreference(&rep, core.DupPrefSubtitle)

	st := a.getManageState()
	st.dupLoaded = true
	st.dupReport = rep
	st.dupRemove = defaultDuplicateRemoveMap(rep)
	st.dupSelectedGroup = "work:m2::::0"
	a.applySyncSnapshot(nil, nil, []storage.SyncRecoveryRecord{
		{
			RecoveryID:  "rec-dup-1",
			LibraryID:   libID,
			OrigRelPath: "old/MOMO-999.mp4",
			OrigBytes:   1 << 30,
			Reason:      peersync.RecoveryReasonDuplicateCleanup,
			State:       "committed",
			ExpiresAt:   time.Now().UTC().Add(10 * 24 * time.Hour),
		},
	}, nil)
	a.page = pageDuplicates
	a.changed()

	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetLocale("en")
	tt.Frame()

	// Verify KPI labels and selected group chips appear.
	for _, want := range []string{en.DupKindExact(), en.DupKindQuality(), en.DupKindDifferentCuts(), "MOMO-222-sub.mp4", en.DupBadgeExternalSub(), "4K", "AV1"} {
		if !tt.HasText(want) {
			t.Fatalf("expected text %q in duplicates view; texts=%v", want, tt.Texts())
		}
	}

	// Under subtitle preset, 4K copy is marked for removal (1 kept -> Remove toggle on kept file is disabled).
	if !st.dupRemove[fQual4k] || st.dupRemove[fQualSub] {
		t.Fatalf("expected 4K marked for removal and sub copy kept, dupRemove=%v", st.dupRemove)
	}
	if info, ok := tt.AccessNamed(en.DupMarkRemove()); !ok || !info.Disabled {
		t.Fatalf("expected Remove button on last kept file to be disabled, got ok=%v disabled=%v", ok, info.Disabled)
	}

	// Two-click confirmation: first click on group clean button flips label to confirm without removing.
	wantGrpLbl := en.DupCleanSelected("1", fmtBytes(5<<30))
	if err := tt.Click(wantGrpLbl); err != nil {
		t.Fatalf("Click %q: %v (names=%v)", wantGrpLbl, err, tt.Texts())
	}
	tt.Frame()
	if st.dupConfirmTarget != "work:m2::::0" {
		t.Fatalf("expected dupConfirmTarget=work:m2::::0 after first click, got %q", st.dupConfirmTarget)
	}
	if !tt.HasText(en.DupConfirmMove("1")) {
		t.Fatalf("expected confirm label %q after first click", en.DupConfirmMove("1"))
	}

	// Switching preset to Quality first keeps 4K and marks sub copy for removal.
	a.applyDuplicatePrefChoice(core.DupPrefQuality)
	tt.Frame()
	if st.dupRemove[fQual4k] || !st.dupRemove[fQualSub] {
		t.Fatalf("expected quality preset to keep 4K and remove sub copy, dupRemove=%v", st.dupRemove)
	}

	// Keep all clears every removal flag.
	a.applyDuplicatePrefChoice(core.DupPrefKeepAll)
	tt.Frame()
	if len(st.dupRemove) != 0 {
		t.Fatalf("expected keep_all to clear dupRemove, got %v", st.dupRemove)
	}

	// Switching to Recovery tab shows the duplicate_cleanup recovery entry with Restore button.
	st.dupFilter = "recovery"
	a.changed()
	tt.Frame()
	if !tt.HasText("MOMO-999.mp4") || !tt.HasText(en.DupRecoveryReason()) {
		t.Fatalf("expected recovery entry MOMO-999.mp4 with reason %q; texts=%v", en.DupRecoveryReason(), tt.Texts())
	}
	if _, ok := tt.AccessNamed(en.SyncRecoveryRestore()); !ok {
		t.Fatal("expected Restore button in Duplicates Recovery tab")
	}
}
