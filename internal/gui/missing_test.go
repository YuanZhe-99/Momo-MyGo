package gui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestMissingVsLibraryOfflineDesktopUI(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	en := L.In("en")
	libOn := identity.NewLibraryID()
	libOff := identity.NewLibraryID()
	a.libraries = []storage.Library{
		{LibraryID: libOn, Name: "Online Lib", Roots: []string{"/online"}, Mode: storage.ModeIndexOnly},
		{LibraryID: libOff, Name: "External Lib", Roots: []string{"/external"}, Mode: storage.ModeIndexOnly},
	}

	mMiss := identity.NewLocalMediaID()
	mOff := identity.NewLocalMediaID()
	a.catalogPage = core.CatalogSummaryPage{
		Total: 2,
		Page:  1,
		Size:  24,
		Items: []core.CatalogSummary{
			{MediaID: mMiss, Code: "MOMO-501", Title: "Deleted Movie", OfflineReason: core.UnavailableReasonMissing},
			{MediaID: mOff, Code: "MOMO-502", Title: "Unplugged Movie", OfflineReason: core.UnavailableReasonLibraryOffline},
		},
	}
	a.offlineSummary = core.OfflineFilesSummary{
		MissingFileCount:     1,
		OfflineRootFileCount: 1,
		MissingByLibrary:     map[identity.LibraryID]int{libOn: 1},
		OfflineRootByLibrary: map[identity.LibraryID]int{libOff: 1},
		MissingMediaIDs:      []identity.MediaID{mMiss},
	}
	a.page = pageLibrary
	a.changed()

	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetLocale("en")
	tt.Frame()

	// 1. Library distinguishes Missing vs Library offline and offers two-step cleanup confirmation.
	for _, want := range []string{
		en.BadgeMissing(),
		en.BadgeLibraryOffline(),
		en.LibFilterMissing(1),
		en.LibPruneMissingBtn(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Library page missing %q; texts=%v", want, tt.Texts())
		}
	}
	mustClick(t, tt, en.LibPruneMissingBtn())
	tt.Frame()
	if !tt.HasText(en.LibPruneMissingConfirmBtn(1)) {
		t.Fatalf("expected inline cleanup confirmation button %q", en.LibPruneMissingConfirmBtn(1))
	}

	// 2. When only offline-root files exist, show the calm banner without a cleanup button.
	a.libraryPruneConfirm = false
	a.offlineSummary = core.OfflineFilesSummary{
		OfflineRootFileCount: 2,
		OfflineRootByLibrary: map[identity.LibraryID]int{libOff: 2},
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(en.LibOfflineRootBanner(2)) {
		t.Fatalf("expected offline-root banner %q", en.LibOfflineRootBanner(2))
	}
	if tt.HasText(en.LibPruneMissingBtn()) {
		t.Fatal("cleanup button must not appear when only offline-root files exist")
	}

	// 3. Work Detail shows Remove on a missing file, never on a library-offline file.
	edID := identity.NewEditionID()
	fMiss := identity.NewFileID()
	fOff := identity.NewFileID()
	a.page = pageWorkDetail
	a.selectedWork = mMiss
	a.workDetail = &core.WorkDetail{
		Work:     identity.Work{MediaID: mMiss, Code: "MOMO-501", Title: "Deleted Movie"},
		Editions: []core.EditionDetail{{Edition: identity.Edition{EditionID: edID, MediaID: mMiss, Label: "Original"}}},
		Files:    []identity.MediaFile{{FileID: fMiss, MediaID: mMiss, EditionID: edID, LibraryID: libOn, Available: false}},
		FileStatuses: map[identity.FileID]string{
			fMiss: core.UnavailableReasonMissing,
		},
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(en.BadgeMissing()) || !tt.HasText(en.ActionRemove()) {
		t.Fatalf("expected Missing badge and Remove button on missing file WorkDetail; texts=%v", tt.Texts())
	}

	a.selectedWork = mOff
	a.workDetail = &core.WorkDetail{
		Work:     identity.Work{MediaID: mOff, Code: "MOMO-502", Title: "Unplugged Movie"},
		Editions: []core.EditionDetail{{Edition: identity.Edition{EditionID: edID, MediaID: mOff, Label: "Original"}}},
		Files:    []identity.MediaFile{{FileID: fOff, MediaID: mOff, EditionID: edID, LibraryID: libOff, Available: false}},
		FileStatuses: map[identity.FileID]string{
			fOff: core.UnavailableReasonLibraryOffline,
		},
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(en.BadgeLibraryOffline()) {
		t.Fatalf("expected Library offline badge on WorkDetail; texts=%v", tt.Texts())
	}
	if tt.HasText(en.ActionRemove()) {
		t.Fatal("Remove button must not appear on a library-offline file")
	}

	// 4. Settings -> Libraries shows per-library cleanup control only for the library with missing files.
	a.offlineSummary = core.OfflineFilesSummary{
		MissingFileCount:     1,
		OfflineRootFileCount: 1,
		MissingByLibrary:     map[identity.LibraryID]int{libOn: 1},
		OfflineRootByLibrary: map[identity.LibraryID]int{libOff: 1},
	}
	a.settingsOpen = true
	a.settingsTab = settingsTabLibraries
	a.changed()
	tt.Frame()
	if !tt.HasText(en.LibFilterMissing(1)) || !tt.HasText(en.LibPruneMissingBtn()) || !tt.HasText(en.BadgeLibraryOffline()) {
		t.Fatalf("Settings -> Libraries missing expected status pills or cleanup button; texts=%v", tt.Texts())
	}
}
