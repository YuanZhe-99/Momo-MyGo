package gui

import (
	"context"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"image"
	"image/color"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

type stubVideoDecoder struct {
	sent bool
	dur  time.Duration
}

func (d *stubVideoDecoder) Next() (ui.VideoFrame, error) {
	if d.sent {
		return ui.VideoFrame{}, io.EOF
	}
	d.sent = true
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.SetRGBA(0, 0, color.RGBA{R: 20, G: 40, B: 80, A: 255})
	return ui.VideoFrame{Image: img, Duration: d.dur}, nil
}

func (d *stubVideoDecoder) Rewind() error {
	d.sent = false
	return nil
}

func (d *stubVideoDecoder) Duration() time.Duration {
	return d.dur
}

func TestLibraryCardsDisplayTitleNeverLOCALAndDistinctTones(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	m1 := identity.NewLocalMediaID()
	m2 := identity.NewLocalMediaID()
	m3 := identity.NewLocalMediaID()
	a.catalogPage = core.CatalogSummaryPage{
		Total: 3,
		Page:  1,
		Size:  24,
		Items: []core.CatalogSummary{
			{MediaID: m1, Code: "", Title: "Harbor Sunset Reel", LocalAvailable: true, EditionCount: 1},
			{MediaID: m2, Code: "", Title: "Morning Ferry Clip", LocalAvailable: true, EditionCount: 1},
			{MediaID: m3, Code: "MOMO-104", Title: "Summer Harbor Walk", LocalAvailable: true, EditionCount: 2, HasAV1: true},
		},
	}

	// Distinct codeless works should get varied poster tone seeds (never "LOCAL").
	tones := map[string]bool{}
	for _, it := range a.catalogPage.Items {
		k := posterToneKey(string(it.MediaID), it.Title, it.Code)
		if k == "LOCAL" || k == "" {
			t.Fatalf("posterToneKey returned invalid key %q for %+v", k, it)
		}
		tones[k] = true
	}
	if len(tones) != 3 {
		t.Fatalf("expected 3 distinct poster tone keys, got %d", len(tones))
	}

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	a.page = pageLibrary
	a.libraryGrid = true
	a.changed()
	tt.Frame()

	if tt.HasText("LOCAL") {
		t.Fatalf("library grid leaked legacy LOCAL placeholder: %v", tt.Texts())
	}
	if !tt.HasText("Harbor Sunset Reel") || !tt.HasText("Morning Ferry Clip") || !tt.HasText("MOMO-104") {
		t.Fatalf("library grid missing expected titles: %v", tt.Texts())
	}

	// Switch to list view: codeless row must render its real title, never blank/LOCAL,
	// and checkbox must carry the localized ActionSelectItem label.
	a.libraryGrid = false
	a.librarySelected = map[identity.MediaID]bool{m1: true}
	a.changed()
	tt.Frame()

	if tt.HasText("LOCAL") {
		t.Fatalf("library list leaked legacy LOCAL placeholder: %v", tt.Texts())
	}
	if _, ok := tt.AccessNamed(L.In("en").ActionSelectItem("Harbor Sunset Reel")); !ok {
		t.Fatalf("library list checkbox missing localized label %q", L.In("en").ActionSelectItem("Harbor Sunset Reel"))
	}
	// Bulk sync button must be disabled when 0 paired devices exist.
	syncInfo, ok := tt.AccessNamed(L.In("en").LibBulkBackup())
	if !ok {
		t.Fatalf("bulk bar missing %q button", L.In("en").LibBulkBackup())
	}
	if !syncInfo.Disabled {
		t.Fatal("expected bulk Sync button to be disabled with 0 paired devices")
	}
}

func TestWorkDetailSelectsAvailableEditionOverStaleEmptyAndHidesTechnicalDetails(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	mid := identity.NewLocalMediaID()
	edEmpty := identity.NewEditionID()
	edRemote := identity.NewEditionID()
	edLocal := identity.NewEditionID()

	// Unit tests for selectDefaultWorkEdition priority: local > remote > first.
	dBoth := &core.WorkDetail{
		Work: identity.Work{MediaID: mid, Code: "SORA-077", Title: "Coastal Lanterns"},
		Editions: []core.EditionDetail{
			{Edition: identity.Edition{EditionID: edEmpty, MediaID: mid, Label: "Stale Cut"}},
			{Edition: identity.Edition{EditionID: edRemote, MediaID: mid, Label: "Remote Cut"}},
			{Edition: identity.Edition{EditionID: edLocal, MediaID: mid, Label: "Local Cut"}},
		},
		Files: []identity.MediaFile{
			{FileID: identity.NewFileID(), EditionID: edLocal, Available: true, VideoCodec: "av1", RelPath: "secret/SORA-077_pt1.mkv", ContentHash: "deadbeef12345678", PartNumber: 1},
			{FileID: identity.NewFileID(), EditionID: edLocal, Available: true, VideoCodec: "av1", RelPath: "secret/SORA-077_pt2.mkv", ContentHash: "cafebabe87654321", PartNumber: 2, FileRole: identity.FileRoleAV1Derivative},
		},
	}
	sources := []resolver.Candidate{
		{SourceID: "rem-1", NodeID: identity.NewNodeID(), NodeName: "Studio-PC", EditionID: edRemote, IsLocal: false, Mode: resolver.ModeDirectPlay},
	}
	if got := selectDefaultWorkEdition(dBoth, sources); got != edLocal {
		t.Fatalf("selectDefaultWorkEdition = %q, want local %q", got, edLocal)
	}
	dRemoteOnly := *dBoth
	dRemoteOnly.Files = nil
	if got := selectDefaultWorkEdition(&dRemoteOnly, sources); got != edRemote {
		t.Fatalf("selectDefaultWorkEdition(remote only) = %q, want remote %q", got, edRemote)
	}
	if got := selectDefaultWorkEdition(&dRemoteOnly, nil); got != edEmpty {
		t.Fatalf("selectDefaultWorkEdition(all empty) = %q, want fallback %q", got, edEmpty)
	}

	// Render WorkDetail when Refresh() left a.selectedEd pointing at the stale empty Editions[0].
	a, _ := newTestApp(t, true)
	a.selectedWork = mid
	a.selectedEd = edEmpty
	a.workDetail = dBoth
	a.workDetailSources = sources
	a.page = pageWorkDetail

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	tt.Frame()

	// Should pick Local Cut automatically, so Play is enabled and Offline is not shown.
	if tt.HasText(L.In("en").BadgeOffline()) {
		t.Fatalf("expected WorkDetail to choose available Local Cut instead of stale empty edition: %v", tt.Texts())
	}
	// Multi-part markers (#1, #2) and alternate encode label should appear.
	if !tt.HasText("#1") || !tt.HasText("#2") {
		t.Fatalf("expected multi-part file indicators #1 and #2 in WorkDetail: %v", tt.Texts())
	}
	if !tt.HasText(L.In("en").SyncInitAltEncode()) {
		t.Fatalf("expected alternate encode badge %q in WorkDetail", L.In("en").SyncInitAltEncode())
	}
	// File hash and raw rel path must stay hidden until disclosure is expanded.
	if tt.HasText("deadbeef12345678") || tt.HasText("SORA-077_pt1.mkv") {
		t.Fatal("WorkDetail leaked raw content hash or filename outside disclosure")
	}

	// Expand File & technical details disclosure.
	if err := tt.Click(L.In("en").WorkFileDetails()); err != nil {
		t.Fatalf("Click WorkFileDetails: %v", err)
	}
	tt.Frame()
	if !tt.HasText("deadbeef12345678") || !tt.HasText("SORA-077_pt1.mkv") {
		t.Fatal("WorkDetail disclosure did not reveal file path and hash when expanded")
	}

	// Verify create-list button starts disabled when input is empty and enables on text.
	a.workDetailListPicker = true
	a.newListName.Set("")
	a.changed()
	tt.Frame()
	createInfo, ok := tt.AccessNamed(L.In("en").FavCreateList())
	if !ok || !createInfo.Disabled {
		t.Fatalf("expected WorkDetail create-list button disabled when empty, got ok=%v disabled=%v", ok, createInfo.Disabled)
	}
	a.newListName.Set("Weekend")
	tt.Frame()
	createInfo, ok = tt.AccessNamed(L.In("en").FavCreateList())
	if !ok || createInfo.Disabled {
		t.Fatalf("expected WorkDetail create-list button enabled when non-empty, got ok=%v disabled=%v", ok, createInfo.Disabled)
	}

	// Verify edit form title input placeholder uses WorkTitle, not NavLibrary.
	a.editingWork = true
	a.populateEditForm(dBoth)
	a.changed()
	tt.Frame()
	foundTitlePlaceholder := false
	for _, info := range tt.AccessAll() {
		if info.Placeholder == L.In("en").WorkTitle() {
			foundTitlePlaceholder = true
			break
		}
		if info.Placeholder == L.In("en").NavLibrary() {
			t.Fatalf("editTitle still uses wrong NavLibrary placeholder %q", info.Placeholder)
		}
	}
	if !foundTitlePlaceholder {
		t.Fatalf("expected edit form placeholder %q", L.In("en").WorkTitle())
	}

	// lookupTitle fallback must never return NavLibrary.
	if got := a.lookupTitle(identity.NewLocalMediaID()); got == L.In("en").NavLibrary() || got == "" {
		t.Fatalf("lookupTitle unknown fallback = %q, must not be NavLibrary or empty", got)
	}
}

func TestPlayerSaveProgressAtDeduplicatesAndDebounces(t *testing.T) {
	ctx := context.Background()
	a, node := newTestApp(t, true)

	// Register a work with two editions.
	lib := a.libraries[0]
	w, ed1, _, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "KAZE-218.mp4", Title: "Evening Train",
		EditionLabel: "Original", CutKind: identity.CutStandard, DurationMs: 200_000,
		RootPath: lib.Roots[0], RelPath: "KAZE-218.mp4", VideoCodec: "hevc", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, ed2, _, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: lib.LibraryID, RawCode: "KAZE-218.mp4", Title: "Evening Train",
		EditionLabel: "Director Cut", CutKind: identity.CutDirectorsCut, DurationMs: 200_000,
		RootPath: lib.Roots[0], RelPath: "KAZE-218-dc.mp4", VideoCodec: "hevc", Container: "mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.playerMediaID = w.MediaID
	a.playerEdID = ed1.EditionID
	a.playerActive = &resolver.Candidate{EditionID: ed1.EditionID, DurationMs: 200_000}

	var notifies atomic.Int32
	unsub := node.Subscribe(func() { notifies.Add(1) })
	defer unsub()

	startRefreshSeq := a.refreshSeq

	// First save persists and triggers exactly one notify/refresh (no duplicate Refresh).
	a.savePlayerProgressAt(50_000, true)
	if got := notifies.Load(); got != 1 {
		t.Fatalf("after first save: notifies=%d, want 1", got)
	}
	if a.refreshSeq-startRefreshSeq != 1 {
		t.Fatalf("expected exactly 1 Refresh via node.notify, got %d", a.refreshSeq-startRefreshSeq)
	}

	// Identical (edID, posMs, completed) must be skipped completely.
	a.savePlayerProgressAt(50_000, true)
	a.savePlayerProgressAt(50_000, true)
	if got := notifies.Load(); got != 1 {
		t.Fatalf("after duplicate saves: notifies=%d, want 1", got)
	}

	// New position saves.
	a.savePlayerProgressAt(100_000, true)
	if got := notifies.Load(); got != 2 {
		t.Fatalf("after new pos save: notifies=%d, want 2", got)
	}

	// Transition to completed (>= 95%) at same posMs (via shorter duration) saves.
	a.playerActive.DurationMs = 102_000
	a.savePlayerProgressAt(100_000, true)
	if got := notifies.Load(); got != 3 {
		t.Fatalf("after completed transition: notifies=%d, want 3", got)
	}
	prog, err := node.Store().GetEditionProgress(ctx, ed1.EditionID)
	if err != nil || !prog.Completed || prog.PositionMs != 100_000 {
		t.Fatalf("unexpected progress: %+v err=%v", prog, err)
	}

	// Different edition at same posMs saves independently.
	a.playerEdID = ed2.EditionID
	a.playerActive.DurationMs = 200_000
	a.savePlayerProgressAt(100_000, true)
	if got := notifies.Load(); got != 4 {
		t.Fatalf("after second edition save: notifies=%d, want 4", got)
	}

	// Debounced slider drag (force=false) collapses rapid calls into the latest value.
	origDebounce := playerSaveDebounce
	playerSaveDebounce = 25 * time.Millisecond
	defer func() { playerSaveDebounce = origDebounce }()

	a.savePlayerProgressAt(120_000, false)
	a.savePlayerProgressAt(130_000, false)
	a.savePlayerProgressAt(140_000, false)
	if got := notifies.Load(); got != 4 {
		t.Fatalf("debounced saves fired synchronously: notifies=%d, want 4", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if notifies.Load() == 5 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := notifies.Load(); got != 5 {
		t.Fatalf("expected debounced drag to emit exactly 1 save (total 5), got %d", got)
	}
	prog2, err := node.Store().GetEditionProgress(ctx, ed2.EditionID)
	if err != nil || prog2.PositionMs != 140_000 {
		t.Fatalf("debounced progress = %+v err=%v, want pos=140000", prog2, err)
	}
}

func TestHomeLibraryFavoritesHistoryExploreAndPlayerRender(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	lib := a.libraries[0]
	a.syncWarnings = []mediagui.SyncWarning{
		{ID: "w1", LibraryID: string(lib.LibraryID), Kind: "root_missing", Message: L.In("en").SyncReasonRootMissing()},
	}
	a.tasks = []storage.TaskRecord{
		{TaskID: "tk-scan-1", Kind: "scan", Status: "running", LibraryID: string(lib.LibraryID), ProgressPct: 42},
	}

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")

	// 1. Home: sync warning banner + active scan bar, navigate to Sync on click.
	a.page = pageHome
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncPauseWarnTitle(lib.Name)) {
		t.Fatalf("Home missing sync pause warning title for %q", lib.Name)
	}
	if !tt.HasText("42%") {
		t.Fatal("Home missing active scan bar progress")
	}
	if err := tt.Click(L.In("en").SyncManageBtn()); err != nil {
		t.Fatalf("Click SyncManageBtn on Home: %v", err)
	}
	tt.Frame()
	if a.page != pageBackup {
		t.Fatalf("expected Sync button to navigate to pageBackup, got %v", a.page)
	}

	// 2. Library: active scan bar + calm first-scan empty state (no "No works match") + inline scanErr.
	a.page = pageLibrary
	a.catalogPage = core.CatalogSummaryPage{Total: 0, Page: 1, Size: 24}
	a.scanErr = "Permission denied"
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").ScanFirstRunTitle(lib.Name)) {
		t.Fatalf("Library missing calm first-scan title during active scan: %v", tt.Texts())
	}
	if tt.HasText(L.In("en").LibraryEmpty()) {
		t.Fatal("Library showed 'No works match' while first scan is active")
	}
	if !tt.HasText(L.In("en").ScanFailed()) || !tt.HasText("Permission denied") {
		t.Fatal("Library missing inline scan error banner")
	}

	// 3. Favorites: sync banner button disabled with 0 paired devices; create-list disabled when empty.
	a.page = pageFavorites
	a.backupRules = []storage.BackupRule{{RuleID: "r1", Enabled: true, Mode: storage.BackupFavorites}}
	a.peerOverview.Paired = nil
	a.changed()
	tt.Frame()
	foundDisabledFavSync := false
	for _, info := range tt.AccessAll() {
		if info.Name == L.In("en").NavSync() && info.Disabled {
			foundDisabledFavSync = true
			break
		}
	}
	if !foundDisabledFavSync {
		t.Fatal("Favorites sync banner button should be disabled when 0 paired devices exist")
	}
	a.favTab = 2
	a.newListName.Set("")
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").FavoritesEmpty()) {
		t.Fatal("Favorites Lists tab missing empty state")
	}
	foundDisabledFavCreate := false
	for _, info := range tt.AccessAll() {
		if info.Name == L.In("en").FavNewList() && info.Disabled {
			foundDisabledFavCreate = true
			break
		}
	}
	if !foundDisabledFavCreate {
		t.Fatal("Favorites create-list button should be disabled when input is empty")
	}

	// 4. History: date header, watched badge, resume/privacy buttons, zero raw IDs.
	a.page = pageHistory
	now := time.Now()
	edDone := identity.NewEditionID()
	mDone := identity.NewLocalMediaID()
	evID := "evt-raw-secret-999"
	a.workLabels[mDone] = core.WorkLabel{Code: "YUKI-117", Title: "Morning Bakery"}
	a.continueW = append(a.continueW, storage.EditionProgress{
		EditionID: edDone, MediaID: mDone, PositionMs: 600_000, DurationMs: 600_000, Completed: true,
	})
	a.history = []storage.WatchHistoryEntry{
		{EventID: evID, MediaID: mDone, EditionID: edDone, PositionMs: 600_000, PlayedAt: now, DeviceID: identity.NewNodeID()},
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").HistToday()) || !tt.HasText(L.In("en").HistoryWatchedBadge()) {
		t.Fatalf("History missing Today header or Watched badge: %v", tt.Texts())
	}
	if tt.HasText(evID) || tt.HasText(string(mDone)) || tt.HasText(string(edDone)) {
		t.Fatal("History leaked raw EventID/MediaID/EditionID")
	}

	// 5. Explore: v0.2 layout, merge disabled when only 1 item exists.
	a.page = pageExplore
	a.exploreItems = []storage.EntityItem{
		{Kind: storage.EntityPerformer, ID: "p-only", Name: "Aoi Tanaka", WorkCount: 3},
	}
	a.exploreTotal = 1
	a.changed()
	tt.Frame()
	mergeInfo, ok := tt.AccessNamed(L.In("en").ExploreMerge())
	if !ok || !mergeInfo.Disabled {
		t.Fatalf("Explore merge button should be disabled with 1 item, got ok=%v disabled=%v", ok, mergeInfo.Disabled)
	}

	// 6. Player: empty state disables PopOut; active VideoPlayer shows icon-only HUD & opens popover;
	// detachedPlayerView reacts to playerErr updates.
	a.page = pagePlayer
	a.playerMediaID = ""
	a.changed()
	tt.Frame()
	popInfo, ok := tt.AccessNamed(L.In("en").PlayerPopOut())
	if !ok || !popInfo.Disabled {
		t.Fatalf("expected PlayerPopOut disabled with no media, got ok=%v disabled=%v", ok, popInfo.Disabled)
	}

	vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: 120 * time.Second})
	if err != nil {
		t.Fatalf("NewVideoPlayer: %v", err)
	}
	defer vp.Close()
	a.videoPlayer = vp
	a.playerMediaID = mDone
	a.playerEdID = edDone
	a.playerSources = []resolver.Candidate{
		{SourceID: "loc-1", NodeID: identity.NewNodeID(), NodeName: "This PC", EditionID: edDone, IsLocal: true, SourceCanTranscode: true, Mode: resolver.ModeDirectPlay, VideoCodec: "av1", Width: 3840, Height: 2160},
	}
	cp := a.playerSources[0]
	a.playerActive = &cp
	a.changed()
	tt.Frame()

	for _, wantName := range []string{
		L.In("en").PlayerRewind10(),
		L.In("en").PlayerForward10(),
		L.In("en").PlayerMute(),
		L.In("en").PlayerPip(),
		L.In("en").PlayerFullscreen(),
	} {
		info, ok := tt.AccessNamed(wantName)
		if !ok {
			t.Fatalf("Player HUD missing accessible control %q", wantName)
		}
		if info.Bounds.W > 40 || info.Bounds.H > 40 {
			t.Fatalf("Player HUD control %q should be compact icon-only (<=40px), got %.0fx%.0f", wantName, info.Bounds.W, info.Bounds.H)
		}
	}
	if tt.HasExactText("-10s") || tt.HasExactText("+10s") || tt.HasExactText(L.In("en").PlayerSeekBack()) || tt.HasExactText(L.In("en").PlayerSeekForward()) || tt.HasExactText("PiP") {
		t.Fatalf("Player HUD still renders legacy text transport buttons: %v", tt.Texts())
	}

	if err := tt.Click(L.In("en").PlayerQualityAndSource()); err != nil {
		t.Fatalf("Click PlayerQualityAndSource: %v", err)
	}
	tt.Frame()
	if !tt.HasText(L.In("en").PlayerOriginalQuality()) || !tt.HasText(L.In("en").PlayerLive720p()) {
		t.Fatalf("Player quality popover missing options: %v", tt.Texts())
	}

	// PopOut becomes disabled when already popped.
	a.playerPopped = true
	a.changed()
	tt.Frame()
	popInfo, ok = tt.AccessNamed(L.In("en").PlayerPopOut())
	if !ok || !popInfo.Disabled {
		t.Fatalf("expected PlayerPopOut disabled while already popped, got ok=%v disabled=%v", ok, popInfo.Disabled)
	}

	// detachedPlayerView reacts to a.rev changes (e.g., playerErr).
	dt := ui.NewTester(a.detachedPlayerView, 960, 600)
	dt.SetLocale("en")
	dt.Frame()
	a.videoPlayer = nil
	a.playerErr = "Synthetic stream error"
	a.changed()
	dt.Frame()
	if !dt.HasText("Synthetic stream error") {
		t.Fatalf("detachedPlayerView did not react to playerErr update: %v", dt.Texts())
	}
}
