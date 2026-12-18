package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestWorkDetailDeduplicatesMultiPartRowsAndShowsParts(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	libID := identity.NewLibraryID()
	a.libraries = []storage.Library{{LibraryID: libID, Name: "Films"}}

	mid := identity.NewLocalMediaID()
	edID := identity.NewEditionID()
	f1 := identity.NewFileID()
	f2 := identity.NewFileID()
	nid := identity.NewNodeID()

	a.selectedWork = mid
	a.selectedEd = edID
	a.page = pageWorkDetail
	a.workDetail = &core.WorkDetail{
		Work: identity.Work{MediaID: mid, Code: "MOMO-888", Title: "Two Part Sample"},
		Editions: []core.EditionDetail{
			{Edition: identity.Edition{EditionID: edID, MediaID: mid, Label: "Multi-part", CutKind: identity.CutSegmented, PartCount: 2, DurationMs: 3_599_000}},
		},
		Files: []identity.MediaFile{
			{FileID: f1, MediaID: mid, EditionID: edID, LibraryID: libID, NodeID: nid, RelPath: "MOMO-888-1.mp4", Container: "mp4", VideoCodec: "av1", AudioCodec: "aac", Width: 3840, Height: 2160, DurationMs: 3_599_000, SizeBytes: 5 << 30, PartNumber: 1, Available: true},
		},
	}
	// Exact reproduction of duplicate row: same local #1 FileID in both Files and Sources.
	a.workDetailSources = []resolver.Candidate{
		{SourceID: string(nid) + ":" + string(f1) + ":direct_play", MediaID: mid, EditionID: edID, FileID: f1, PartNumber: 1, NodeID: nid, NodeName: "Desk", IsLocal: true, Online: true, AuthorizedPlay: true, Mode: resolver.ModeDirectPlay, VideoCodec: "av1", AudioCodec: "aac", Container: "mp4", Width: 3840, Height: 2160, DurationMs: 3_599_000, SizeBytes: 5 << 30},
	}
	a.changed()

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	tt.Frame()

	playRows := 0
	for _, info := range tt.AccessAll() {
		if info.Name == L.In("en").ActionPlay() {
			playRows++
		}
	}
	if playRows != 1 {
		t.Fatalf("expected exactly 1 Play button for single #1 file (no duplicate row), got %d", playRows)
	}
	if !tt.HasText("#1") || !tt.HasText(fmtBytes(5<<30)) {
		t.Fatalf("expected #1 label and size on unified row; texts=%v", tt.Texts())
	}

	// Add #2 and verify both #1 and #2 appear once each with no duplicate rows and no misleading Recommended pill.
	a.workDetail.Files = append(a.workDetail.Files, identity.MediaFile{
		FileID: f2, MediaID: mid, EditionID: edID, LibraryID: libID, NodeID: nid, RelPath: "MOMO-888-2.mp4", Container: "mp4", VideoCodec: "av1", AudioCodec: "aac", Width: 3840, Height: 2160, DurationMs: 3_400_000, SizeBytes: 4 << 30, PartNumber: 2, Available: true,
	})
	a.workDetailSources = []resolver.Candidate{
		// Deliberately reverse input order to confirm ascending #1 then #2 sort.
		{SourceID: string(nid) + ":" + string(f2) + ":direct_play", MediaID: mid, EditionID: edID, FileID: f2, PartNumber: 2, NodeID: nid, NodeName: "Desk", IsLocal: true, Online: true, AuthorizedPlay: true, Mode: resolver.ModeDirectPlay, VideoCodec: "av1", AudioCodec: "aac", Container: "mp4", DurationMs: 3_400_000, SizeBytes: 4 << 30},
		a.workDetailSources[0],
	}
	a.changed()
	tt.Frame()

	playRows = 0
	for _, info := range tt.AccessAll() {
		if info.Name == L.In("en").ActionPlay() {
			playRows++
		}
	}
	if playRows != 2 {
		t.Fatalf("expected exactly 2 Play buttons for 2 parts, got %d", playRows)
	}
	if tt.HasText(L.In("en").WorkRecommended()) {
		t.Fatalf("unexpected Recommended badge when each part has only 1 source")
	}
}

func TestPlayerTrueFullscreenHidesChromeAndRestores(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 120 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer vp.Close()

	a.page = pagePlayer
	a.playerMediaID = identity.NewLocalMediaID()
	a.playerEdID = identity.NewEditionID()
	a.videoPlayer = vp
	a.changed()

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	tt.Frame()

	if _, ok := tt.AccessNamed(L.In("en").NavLibrary()); !ok {
		t.Fatal("expected sidebar Library nav visible before fullscreen")
	}
	if _, ok := tt.AccessNamed(L.In("en").PlayerPopOut()); !ok {
		t.Fatal("expected player pane header PopOut visible before fullscreen")
	}

	// Click fullscreen button: sidebar and pane header must disappear, Exit fullscreen must appear.
	if err := tt.Click(L.In("en").PlayerFullscreen()); err != nil {
		t.Fatalf("Click PlayerFullscreen: %v", err)
	}
	tt.Frame()
	if !a.isPlayerFullscreen() {
		t.Fatal("expected isPlayerFullscreen() == true after clicking Fullscreen")
	}
	if _, ok := tt.AccessNamed(L.In("en").NavLibrary()); ok {
		t.Fatal("sidebar navigation remained visible in video fullscreen")
	}
	if _, ok := tt.AccessNamed(L.In("en").PlayerPopOut()); ok {
		t.Fatal("player pane header remained visible in video fullscreen")
	}
	if _, ok := tt.AccessNamed(L.In("en").PlayerExitFullscreen()); !ok {
		t.Fatal("expected Exit fullscreen control in fullscreen HUD")
	}

	// Exit fullscreen via shortcut/handler: sidebar and header return.
	a.setPlayerFullscreen(false, false)
	tt.Frame()
	if a.isPlayerFullscreen() {
		t.Fatal("expected isPlayerFullscreen() == false after exit")
	}
	if _, ok := tt.AccessNamed(L.In("en").NavLibrary()); !ok {
		t.Fatal("sidebar did not restore after exiting fullscreen")
	}

	// Navigating away while in fullscreen must exit fullscreen cleanly.
	a.setPlayerFullscreen(true, false)
	tt.Frame()
	a.navigateTo(pageLibrary)
	tt.Frame()
	if a.isPlayerFullscreen() {
		t.Fatal("expected navigateTo to exit fullscreen")
	}

	// Detached player fullscreen hides detached top bar and restores on exit.
	a.page = pagePlayer
	a.playerPopped = true
	a.videoPlayer = vp
	dt := ui.NewTester(a.detachedPlayerView, 960, 600)
	dt.SetLocale("en")
	dt.Frame()
	if _, ok := dt.AccessNamed(L.In("en").ActionDockPlayer()); !ok {
		t.Fatal("expected detached header Dock button before fullscreen")
	}
	a.setPlayerFullscreen(true, true)
	dt.Frame()
	if _, ok := dt.AccessNamed(L.In("en").ActionDockPlayer()); ok {
		t.Fatal("detached header remained visible in detached video fullscreen")
	}
	a.onWindowLeaveFullScreen(true)
	dt.Frame()
	if _, ok := dt.AccessNamed(L.In("en").ActionDockPlayer()); !ok {
		t.Fatal("detached header did not restore after OS leave-fullscreen callback")
	}
}
