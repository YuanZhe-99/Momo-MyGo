package gui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/fetch"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/organize"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestOrganizeModeIndexOnlyVsOrganizeAndLibraryScoping(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	ctx := context.Background()
	a, node := newTestApp(t, true)
	libOrg, err := node.CreateLibrary(ctx, core.CreateLibraryInput{
		Name: "Studio Archive",
		Roots: []string{
			t.TempDir(),
		},
		Mode: storage.ModeOrganize,
	})
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	a.Refresh()
	if len(a.libraries) < 2 {
		t.Fatalf("expected 2 libraries, got %d", len(a.libraries))
	}

	var libIdx storage.Library
	for _, l := range a.libraries {
		if l.LibraryID != libOrg.LibraryID {
			libIdx = l
			break
		}
	}

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")

	// 1. Index-only library: scopeBar explicitly shows its name, shows calm
	// placeholder, hides template editor, and disables Preview/Apply/Undo.
	a.page = pageOrganize
	a.selectedOrgLib = libIdx.LibraryID
	a.changed()
	tt.Frame()

	if !tt.HasText(libIdx.Name) {
		t.Fatalf("Organize scopeBar missing selected library name %q", libIdx.Name)
	}
	if !tt.HasText(en.OrganizeIndexPlaceholder(libIdx.Name)) {
		t.Fatalf("Organize index-only missing placeholder %q", en.OrganizeIndexPlaceholder(libIdx.Name))
	}
	if tt.HasText(en.OrganizeExampleLabel()) {
		t.Fatal("Organize index-only should hide the template editor and live example")
	}
	if info, ok := tt.AccessNamed(en.OrganizePreviewBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Preview disabled in index-only mode, ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed(en.OrganizeApplyBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Apply disabled in index-only mode, ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed(en.OrganizeUndoBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Undo disabled when no batches exist, ok=%v info=%+v", ok, info)
	}

	// 2. Organize library: shows template editor, live synthetic example, and
	// MoveSidecars/SanitizeFilenames switches; preview never leaks "SHA-256".
	a.selectedOrgLib = libOrg.LibraryID
	a.organizePlan = &organize.Plan{
		LibraryID:     libOrg.LibraryID,
		LibraryName:   libOrg.Name,
		ReadyCount:    1,
		CrossVolCount: 1,
		ConflictCount: 1,
		NoopCount:     3,
		Items: []organize.PlanItem{
			{Code: "MOMO-104", SrcRel: "in/a.mkv", DstRel: "2026/Kaze/MOMO-104.mkv", Status: "ready", CrossVolume: true},
			{Code: "SORA-042", SrcRel: "in/b.mkv", DstRel: "2026/Kaze/SORA-042.mkv", Status: "skipped_conflict", Reason: "raw internal reason"},
		},
	}
	a.changed()
	tt.Frame()

	if !tt.HasText(libOrg.Name) {
		t.Fatalf("Organize scopeBar missing switched library %q", libOrg.Name)
	}
	if !tt.HasText(en.OrganizeExampleLabel()) || !tt.HasText("MOMO-104-cd1.mkv") {
		t.Fatalf("Organize missing live multi-part-aware synthetic example: %v", tt.Texts())
	}
	if !tt.HasText(en.OrganizeMoveSidecars()) || !tt.HasText(en.OrganizeSanitizeNames()) {
		t.Fatal("Organize missing MoveSidecars or SanitizeFilenames switches")
	}
	if tt.HasText("SHA-256") || tt.HasText("raw internal reason") {
		t.Fatal("Organize leaked raw SHA-256 or unlocalized conflict reason")
	}
	if info, ok := tt.AccessNamed(en.OrganizePreviewBtn()); !ok || info.Disabled {
		t.Fatalf("expected Preview enabled in organize mode, ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed(en.OrgApplyCount("1")); !ok || info.Disabled {
		t.Fatalf("expected Apply enabled when ReadyCount=1, ok=%v info=%+v", ok, info)
	}

	// 3. Zero libraries (with SkippedSetup so shell stays on the main pane):
	// disables organize actions and shows ScopeNoLibraries.
	a.prefs.SkippedSetup = true
	a.libraries = nil
	a.selectedOrgLib = ""
	a.selectedLibraryID = ""
	a.organizePlan = nil
	a.changed()
	tt.Frame()

	if !tt.HasText(en.ScopeNoLibraries()) {
		t.Fatalf("expected ScopeNoLibraries when 0 libraries exist")
	}
	if info, ok := tt.AccessNamed(en.OrganizePreviewBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Preview disabled with 0 libraries, ok=%v info=%+v", ok, info)
	}
}

func TestSourcesContainsZeroPeachOrAmaneAndLocalizedLabels(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	a.fetchProviders = append(fetch.DefaultProviders(), storage.FetchProviderRecord{
		ProviderID:   "custom_extra",
		Category:     "custom",
		Name:         "My Private Catalog",
		SourcesDesc:  "raw Peach amane desc that must not show",
		Capabilities: []string{"Work", "Cover"},
		AccessMode:   "api_key",
		Enabled:      true,
		Priority:     90,
		HealthStatus: "error",
		LastError:    "http 503 amane Peach raw failure",
	})
	a.page = pageSources
	a.changed()

	tt := ui.NewTester(a.view, 1240, 1400)
	tt.SetLocale("en")
	tt.Frame()

	for _, txt := range tt.Texts() {
		low := strings.ToLower(txt)
		if strings.Contains(low, "peach") {
			t.Fatalf("Sources page leaked forbidden 'peach' text: %q", txt)
		}
		if strings.Contains(low, "amane") {
			t.Fatalf("Sources page leaked forbidden 'amane' text: %q", txt)
		}
		if strings.Contains(low, "raw failure") || strings.Contains(low, "503") {
			t.Fatalf("Sources page leaked raw LastError: %q", txt)
		}
	}

	// Verify localized built-in names and custom remove action (not BackupDeleteRule).
	for _, want := range []string{
		en.SourcesGroupLocal(),
		en.SourcesGroupOnline(),
		en.SourcesGroupPeople(),
		en.SourcesGroupCustom(),
		en.SourceNameLocal(),
		en.SourceNameOfficial(),
		en.SourceNameFC2(),
		en.SourceNameAdditional(),
		en.SourcesScopeDefault(),
		en.SourcesScopeCustom(),
		en.SourcesModeMissing(),
		en.SourcesModeAll(),
		en.SourcesSetApiKey(),
		en.ActionRemove(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Sources page missing expected localized text %q", want)
		}
	}
	if tt.HasText(en.SourcesTermsTitle()) {
		t.Fatal("Sources page should not show legacy compliance/terms banner")
	}
}

func TestImportFolderPickerDiscoveryAndAllSevenReasonCodes(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	// Folder picker options must select a directory with no SQLite file filter.
	opts := peachFolderDialogOptions(nil, "")
	if !opts.Directory {
		t.Fatal("peachFolderDialogOptions must set Directory=true")
	}
	if len(opts.Filters) != 0 {
		t.Fatalf("peachFolderDialogOptions must not set SQLite file filters, got %+v", opts.Filters)
	}

	a, _ := newTestApp(t, true)
	st := a.getManageState()
	st.importDiscovery = &migrate.PeachDiscovery{
		RootPath:         "D:/Synthetic/Peach Data",
		AssetCount:       42,
		HasCovers:        true,
		CoverCount:       38,
		CategoryCount:    5,
		FavoritesCount:   12,
		WatchLaterCount:  7,
		DefaultProfileID: "p1",
		Profiles: []migrate.PeachProfile{
			{ID: "p1", Name: "Default", IsDefault: true},
			{ID: "p2", Name: "Guest"},
		},
	}

	tt := ui.NewTester(a.view, 1280, 960)
	tt.SetLocale("en")

	// Step 1: no source path disables Preview; discovery counts display cleanly.
	a.page = pageImport
	a.importStep = 0
	a.importPeachPath.Set("")
	a.importJFURL.Set("")
	a.changed()
	tt.Frame()

	if info, ok := tt.AccessNamed(en.ImportPreviewBtn()); !ok || !info.Disabled {
		t.Fatalf("expected Import Preview disabled when no source is set, ok=%v info=%+v", ok, info)
	}
	if !tt.HasText(en.ActionChooseFolder()) {
		t.Fatalf("Import step 1 missing %q button", en.ActionChooseFolder())
	}
	for _, want := range []string{
		en.ImportDetectedDB(42),
		en.ImportDetectedCovers(),
		en.ImportDetectedCategories(5),
		en.ImportDetectedFavorites(12),
		"Guest",
	} {
		if !tt.HasText(want) {
			t.Fatalf("Import step 1 discovery missing %q", want)
		}
	}

	// Step 2: all 7 structured ReasonCode constants render localized labels and
	// zero raw PeachSummary/JellyfinSummary/LocalSummary/Reason strings appear.
	allReasons := []struct {
		code string
		want string
	}{
		{migrate.ReasonMergeAuto, en.ImportReasonMergeAuto()},
		{migrate.ReasonHoldNoEdition, en.ImportReasonHoldNoEdition()},
		{migrate.ReasonHoldDurationMismatch, en.ImportReasonHoldDurationMismatch()},
		{migrate.ReasonHoldAmbiguousEditions, en.ImportReasonHoldAmbiguousEditions()},
		{migrate.ReasonHoldUnknownDuration, en.ImportReasonHoldUnknownDuration()},
		{migrate.ReasonSkipNoLocalFile, en.ImportReasonSkipNoLocalFile()},
		{migrate.ReasonSkipAmbiguousCode, en.ImportReasonSkipAmbiguousCode()},
	}
	rows := make([]migrate.PreviewRow, 0, len(allReasons))
	for i, tc := range allReasons {
		if _, got := importReasonMeta(tc.code, ""); got != tc.want {
			t.Fatalf("importReasonMeta(%q) = %q, want %q", tc.code, got, tc.want)
		}
		rows = append(rows, migrate.PreviewRow{
			Code:            "STUDIOX-107" + string(rune('0'+i)),
			Title:           "Synthetic Harbor Title",
			PeachFlags:      []string{"metadata", "cover", "favorite"},
			PeachSummary:    "RAW_PEACH_SUMMARY",
			JellyfinPct:     55,
			JellyfinSummary: "RAW_JELLYFIN_SUMMARY",
			LocalFileName:   "sample.mkv",
			LocalDurationMs: 90 * 60_000,
			LocalSummary:    "RAW_LOCAL_SUMMARY",
			ReasonCode:      tc.code,
			Reason:          "RAW_REASON_STRING",
		})
	}
	a.importStep = 1
	a.importPreview = &migrate.PreviewReport{
		MatchedCount:   1,
		ConflictCount:  4,
		UnmatchedCount: 2,
		Rows:           rows,
	}
	a.tasks = append(a.tasks, storage.TaskRecord{
		TaskID:      "imp-live-1",
		Kind:        "import",
		Title:       "Importing Peach Data",
		Detail:      "Matching items",
		Status:      "running",
		ProgressPct: 45,
	})
	a.changed()
	tt.Frame()

	for _, tc := range allReasons {
		if !tt.HasText(tc.want) {
			t.Fatalf("Import step 2 missing localized reason %q for %s", tc.want, tc.code)
		}
	}
	for _, forbidden := range []string{"RAW_PEACH_SUMMARY", "RAW_JELLYFIN_SUMMARY", "RAW_LOCAL_SUMMARY", "RAW_REASON_STRING"} {
		if tt.HasText(forbidden) {
			t.Fatalf("Import step 2 leaked raw backend string %q", forbidden)
		}
	}
	// Active scanBar rendered for running import task, disabling Apply while busy.
	if !tt.HasText("45%") {
		t.Fatal("Import page missing active scanBar progress for running import task")
	}
	if info, ok := tt.AccessNamed(en.ImportApplyCount(1)); !ok || !info.Disabled {
		t.Fatalf("expected Import Apply disabled while import task is running, ok=%v info=%+v", ok, info)
	}
	if rect, ok := tt.Find(en.ImportColCode()); ok && rect.W > 0 && rect.W < 132 {
		t.Fatalf("expected Import code column width >= 132, got %.1f", rect.W)
	}
}

func TestOptimizerLibraryVsDeviceSplitAndDisabledPurgeWhenEmpty(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	a.optRecoveries = nil
	a.optProbe = &optimizer.ProbeReport{
		Preferred: "libsvtav1",
		Encoders: []optimizer.EncoderCapability{
			{Name: "av1_nvenc", DisplayName: "NVENC AV1", Available: false, Reason: "no gpu"},
			{Name: "libsvtav1", DisplayName: "SVT-AV1 (CPU)", Available: true},
		},
	}
	a.optJobs = []storage.OptimizerJob{
		{
			JobID:         "j-run",
			LibraryID:     a.libraries[0].LibraryID,
			MediaID:       identity.NewLocalMediaID(),
			Encoder:       "libsvtav1",
			Stage:         "encoding",
			QualityMetric: "vmaf",
			QualityScore:  96.5,
			OrigBytes:     8 << 30,
			OutBytes:      4 << 30,
			Detail:        "RAW_OPT_DETAIL_LEAK",
		},
		{
			JobID:         "j-done",
			LibraryID:     a.libraries[0].LibraryID,
			MediaID:       identity.NewLocalMediaID(),
			Encoder:       "av1_nvenc",
			Stage:         "completed",
			QualityMetric: "ssim",
			QualityScore:  0.99,
			OrigBytes:     10 << 30,
			OutBytes:      5 << 30,
		},
	}
	a.page = pageOptimizer
	a.changed()

	tt := ui.NewTester(a.view, 1280, 1100)
	tt.SetLocale("en")
	tt.Frame()

	libName := a.libraries[0].Name
	for _, want := range []string{
		en.OptLibraryRulesTitle(libName),
		en.OptDeviceSectionTitle(),
		en.OptQualityBalanced(),
		en.OptQualityHigh(),
		en.OptQualityArchival(),
		en.DaysCount(14),
		en.GBUnit(2),
		en.OptEncodeLocally(),
		en.OptWorkerDevices(),
		en.DevicesNoDevices(),
		"SVT-AV1 (CPU)",
		en.OptStageEncode(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Optimizer page missing %q", want)
		}
	}
	for _, forbidden := range []string{
		en.OptPipelineTitle(),
		"libsvtav1",
		"av1_nvenc",
		"VMAF",
		"SSIM",
		"RAW_OPT_DETAIL_LEAK",
		"14d",
		"no gpu",
	} {
		if tt.HasText(forbidden) {
			t.Fatalf("Optimizer page leaked forbidden text %q", forbidden)
		}
	}
	// Purge expired must be disabled when 0 recoveries exist.
	if info, ok := tt.AccessNamed(en.OptPurgeExpired()); !ok || !info.Disabled {
		t.Fatalf("expected opt-purge-exp disabled with 0 recoveries, ok=%v info=%+v", ok, info)
	}
	// Worker devices disabled button when 0 paired desktop peers exist.
	if info, ok := tt.AccessNamed(en.DevicesNoDevices()); !ok || !info.Disabled {
		t.Fatalf("expected worker devices disabled with 0 peers, ok=%v info=%+v", ok, info)
	}

	// Updating device AV1 settings persists to node.Config().
	threads := 4
	minFree := 10
	onlyAC := true
	a.updateDeviceAV1Settings(core.DeviceAV1Settings{MaxThreads: &threads, MinFreeGB: &minFree, OnlyOnAC: &onlyAC})
	cfg := a.node.Config()
	if cfg.AV1MaxThreads != 4 || cfg.AV1MinFreeGB != 10 || !cfg.AV1OnlyOnAC {
		t.Fatalf("UpdateDeviceAV1Settings did not persist: %+v", cfg)
	}
}

func TestReviewAndTasksRenderWithoutPanicsAndLocalizeTokens(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	a, _ := newTestApp(t, true)
	tt := ui.NewTester(a.view, 1280, 960)
	tt.SetLocale("zh-Hans")

	// Empty Review disables actions.
	a.page = pageReview
	a.reviewItems = nil
	a.changed()
	tt.Frame()
	if !tt.HasText(zh.ReviewEmpty()) {
		t.Fatalf("Review empty state missing %q", zh.ReviewEmpty())
	}
	if info, ok := tt.AccessNamed(zh.ReviewApplyNext()); !ok || !info.Disabled {
		t.Fatalf("expected Review Apply & next disabled when empty, ok=%v info=%+v", ok, info)
	}

	// Review with match (including "title"), encode_diff, and sync_path_conflict.
	a.reviewItems = []storage.ReviewItem{
		{
			ReviewID:  "r1",
			MediaID:   identity.NewLocalMediaID(),
			LibraryID: a.libraries[0].LibraryID,
			WorkCode:  "HARU-309",
			WorkTitle: "Rain Over Kyoto Station",
			Kind:      "fetch_conflict",
			Summary:   "field diff",
			Candidates: []storage.ReviewCandidate{
				{Source: "official", Confidence: 0.95, Fields: map[string]string{"title": "Updated Synthetic Title"}},
			},
		},
		{
			ReviewID:  "r2",
			MediaID:   identity.NewLocalMediaID(),
			LibraryID: a.libraries[0].LibraryID,
			WorkCode:  "YUKI-117",
			Kind:      "encode_diff",
		},
		{
			ReviewID:  "r3",
			MediaID:   identity.NewLocalMediaID(),
			LibraryID: a.libraries[0].LibraryID,
			WorkCode:  "KIRI-091",
			Kind:      "sync_path_conflict",
			Summary:   "Sync collision for KIRI-091.mkv",
		},
	}
	a.selectedReview = "r1"
	a.changed()
	tt.Frame()

	if !tt.HasText(zh.WorkTitle()) || !tt.HasText(zh.ReviewFilterSync()) || !tt.HasText(zh.ReviewKindMatch()) {
		t.Fatal("Review page missing localized zh-Hans Title/Sync filter/Match pill")
	}
	if tt.HasText("Fetch conflict") || tt.HasText("Encode diff") || tt.HasText("Sync path conflict") {
		t.Fatal("Review page leaked raw English humanizeToken kind label")
	}

	// Select encode_diff and sync_path_conflict items without panicking.
	for _, rid := range []string{"r2", "r3"} {
		a.selectedReview = rid
		a.changed()
		tt.Frame()
	}

	// Empty Tasks shows emptyBox and disables Pause all / Clear finished.
	a.page = pageTasks
	a.tasks = nil
	a.changed()
	tt.Frame()
	if !tt.HasText(zh.TasksEmpty()) {
		t.Fatalf("Tasks empty state missing %q", zh.TasksEmpty())
	}
	if info, ok := tt.AccessNamed(zh.TasksPauseAll()); !ok || !info.Disabled {
		t.Fatalf("expected Tasks Pause all disabled when empty, ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed(zh.TasksClearFinished()); !ok || !info.Disabled {
		t.Fatalf("expected Tasks Clear finished disabled when empty, ok=%v info=%+v", ok, info)
	}

	// Tasks across all 6 kinds and statuses localize cleanly.
	now := time.Now().UTC()
	a.tasks = []storage.TaskRecord{
		{TaskID: "t1", Kind: "scan", Title: "Scan Lib", Status: "running", ProgressPct: 40, CreatedAt: now},
		{TaskID: "t2", Kind: "import", Title: "Import Lib", Status: "paused", ProgressPct: 20, CreatedAt: now},
		{TaskID: "t3", Kind: "sync", Title: "Sync Guard", Status: "needs_attention", Detail: "Guard paused", CreatedAt: now},
		{TaskID: "t4", Kind: "fetch", Title: "Fetch Meta", Status: "failed", CreatedAt: now},
		{TaskID: "t5", Kind: "organize", Title: "Organize Lib", Status: "completed", ProgressPct: 100, CreatedAt: now, UpdatedAt: now.Add(2 * time.Second)},
		{TaskID: "t6", Kind: "optimize", Title: "AV1 Job", Status: "cancelled", CreatedAt: now},
	}
	a.changed()
	tt.Frame()

	for _, want := range []string{
		zh.TaskStatusPaused(),
		zh.TaskStatusNeedsAttention(),
		zh.TaskStatusFailed(),
		zh.TaskStatusCompleted(),
		zh.TaskStatusCancelled(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Tasks page missing localized zh-Hans status %q", want)
		}
	}
	for _, forbidden := range []string{"Paused", "Failed", "Cancelled", "Needs attention"} {
		if tt.HasText(forbidden) {
			t.Fatalf("Tasks page leaked raw English status %q in zh-Hans locale", forbidden)
		}
	}
}

func TestImportJellyfinCollapseTestAndPerSourceToggles(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info/Public":
			_ = json.NewEncoder(w).Encode(map[string]string{"ServerName": "Studio JF", "Version": "12.4"})
		case "/Users/0123456789abcdef0123456789abcdef/Items":
			if r.URL.Query().Get("IsFavorite") == "true" {
				_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 4})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 12})
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a, _ := newTestApp(t, true)
	st := a.getManageState()
	a.page = pageImport
	a.importStep = 0
	a.importJFURL.Set(srv.URL)
	st.importJellyfinOpen = true
	a.changed()

	tt := ui.NewTester(a.view, 1280, 1400)
	tt.SetLocale("en")
	tt.Frame()

	// Expanded with URL: Test connection & Done buttons appear, and missing username shows inline reminder.
	if !tt.HasText(en.ImportJellyfinTestBtn()) || !tt.HasText(en.PairDone()) {
		t.Fatal("expanded Jellyfin card missing Test connection or Done button")
	}
	a.testJellyfinConnection()
	tt.Frame()
	if !tt.HasText(en.ImportJellyfinNeedFields()) {
		t.Fatalf("expected missing username error %q", en.ImportJellyfinNeedFields())
	}

	// Collapsing via Done MUST stay collapsed even when importJFURL is non-empty.
	st.importJellyfinOpen = false
	a.changed()
	tt.Frame()
	if tt.HasText(en.ImportJellyfinTestBtn()) {
		t.Fatal("Jellyfin section failed to collapse when URL is non-empty")
	}
	if !tt.HasText(en.ImportJellyfinFailed()) {
		t.Fatal("collapsed Jellyfin header should display status badge")
	}

	// Per-source toggles are independent (Jellyfin defaults to favorites+progress only; turn off progress -> favorites only).
	a.importMeta.Set(true)
	st.importJFFavs.Set(true)
	st.importJFProg.Set(false)
	st.importJFMeta.Set(false)
	st.importJFCovers.Set(false)
	st.importJFEntities.Set(false)
	req := a.buildMigrateRequest()
	if req.PeachOptions == nil || !req.PeachOptions.Metadata || req.JellyfinOptions == nil || req.JellyfinOptions.Metadata || req.JellyfinOptions.Progress || !req.JellyfinOptions.Favorites {
		t.Fatalf("unexpected per-source options: peach=%+v jf=%+v", req.PeachOptions, req.JellyfinOptions)
	}

	// Clearing URL resets Jellyfin status cleanly, and testing valid server succeeds.
	a.importJFUser.Set("0123456789abcdef0123456789abcdef")
	st.importJellyfinOpen = true
	a.testJellyfinConnection()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && st.importJFTesting {
		time.Sleep(15 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if !tt.HasText("Studio JF") || !tt.HasText(en.ImportJellyfinConnectedDetail(12, 4)) {
		t.Fatalf("expected connected Jellyfin detail in UI, err=%q status=%+v", st.importJFTestErr, st.importJFStatus)
	}
	shoot(t, tt, "import-jellyfin-expanded")
	st.importJellyfinOpen = false
	a.changed()
	tt.Frame()
	shoot(t, tt, "import-jellyfin-collapsed")
}

func TestSourcesNoSharedKeyHintPerSiteExpandAndBlockedStatus(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	st := a.getManageState()
	provs := fetch.DefaultProviders()
	for i := range provs {
		if provs[i].ProviderID == "general" {
			provs[i].Enabled = true
			provs[i].HealthStatus = "blocked"
			provs[i].LastError = "raw 403 block detail"
		}
		if provs[i].ProviderID == "western" {
			provs[i].Enabled = true
			provs[i].HealthStatus = "unverified"
		}
	}
	a.fetchProviders = provs
	st.srcExpanded["western"] = true
	a.page = pageSources
	a.changed()

	tt := ui.NewTester(a.view, 1280, 1800)
	tt.SetLocale("en")
	tt.Frame()

	if tt.HasText(en.SourcesKeysSharedHint()) {
		t.Fatal("Sources page must not display misleading shared API key hint")
	}
	if !tt.HasText(en.SourceStatusBlocked()) || !tt.HasText(en.SourceHintBlocked()) {
		t.Fatal("blocked source missing honest blocked pill or localized hint")
	}
	if tt.HasText("raw 403 block detail") {
		t.Fatal("Sources page leaked raw LastError")
	}
	// Expanding western displays each site with its own auth requirement (no single shared key).
	for _, want := range []string{"Vixen Media Group", en.SourceAuthNone(), "StashDB", "ThePornDB"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded western missing %q", want)
		}
	}

	// Active fetch task shows live progress bar and disables Fill missing.
	a.tasks = append(a.tasks, storage.TaskRecord{
		TaskID:      "fetch-1",
		Kind:        "fetch",
		Title:       "Fetch metadata",
		Detail:      "3 / 10 works",
		Status:      "running",
		ProgressPct: 30,
	})
	a.changed()
	tt.Frame()
	if !tt.HasText(en.SourcesFetchBarTitle()) || !tt.HasText("30%") {
		t.Fatal("Sources page missing live fetch scanBar")
	}
	if info, ok := tt.AccessNamed(en.SourcesFetchMissing()); !ok || !info.Disabled {
		t.Fatalf("expected Fill missing disabled while fetch is running, ok=%v info=%+v", ok, info)
	}
	shoot(t, tt, "sources-blocked-and-expanded")
}
