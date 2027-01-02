package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestReviewDecisionRefresh checks the live, unfiltered queue after an individual decision.
func TestReviewDecisionRefresh(t *testing.T) {
	for _, accept := range []bool{false, true} {
		t.Run(fmt.Sprint(accept), func(t *testing.T) {
			a, node := newTestApp(t, true)
			mid := a.catalogPage.Items[0].MediaID
			item, err := node.Store().UpsertReviewItem(t.Context(), storage.ReviewItem{MediaID: mid, LibraryID: a.libraries[0].LibraryID, Kind: "fetch_conflict", Summary: "Providers disagree on studio", Candidates: []storage.ReviewCandidate{
				{Source: "Current", Fields: map[string]string{}},
				{Source: "official", Confidence: 0.9, Fields: map[string]string{"studio": "Fixture A"}},
				{Source: "general", Confidence: 0.8, Fields: map[string]string{"studio": "Fixture B"}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			a.page = pageReview
			a.Refresh()
			w := ui.NewTester(a.view, 1300, 900)
			defer w.Close()
			w.Frame()
			w.Frame()
			if accept {
				mustClick(t, w, L.ReviewUseSource())
				w.Frame()
				mustClick(t, w, L.ReviewApplyNext())
			} else {
				mustClick(t, w, L.ReviewKeepCurrent())
			}
			w.Frame()
			w.Frame()
			if saved, err := node.Store().GetReviewItem(t.Context(), item.ReviewID); err != nil || saved.Status == "pending" {
				t.Fatal("decision missing", err)
			}
			if _, ok := w.AccessNamed(L.ReviewApplyNext()); ok {
				t.Fatal("completed item is still actionable without a page change")
			}
		})
	}
}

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
	for _, label := range []string{en.OrganizePreviewBtn(), en.OrganizeApplyBtn(), en.OrganizeUndoBtn()} {
		if _, ok := tt.AccessNamed(label); ok {
			t.Fatalf("index-only mode offered %q", label)
		}
	}

	// 2. Organize library: shows template editor, live synthetic example, and
	// MoveSidecars/SanitizeFilenames switches; preview never leaks "SHA-256".
	a.selectedOrgLib = libOrg.LibraryID
	a.syncOrganizeInputs(&libOrg)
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
	// omits actions with no target and shows ScopeNoLibraries.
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
	for _, label := range []string{en.OrganizePreviewBtn(), en.OrganizeApplyBtn(), en.OrganizeUndoBtn()} {
		if _, ok := tt.AccessNamed(label); ok {
			t.Fatalf("an action without a library was offered: %q", label)
		}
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
	mustClick(t, tt, en.VerifyFlowSettings())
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
		en.OptProfile(), en.OptRetentionDays(), en.OptMinFreeGB(),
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
	if _, ok := tt.AccessNamed(zh.ReviewApplyNext()); ok {
		t.Fatal("empty review queue offers apply")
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
	for _, label := range []string{zh.TasksPauseAll(), zh.TasksClearFinished(), zh.TasksFilterAll()} {
		if _, ok := tt.AccessNamed(label); ok {
			t.Fatalf("empty task queue offers %q", label)
		}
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
		case "/Users/AuthenticateByName":
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Username == "Alex" && body.Pw == "secret-pw" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"AccessToken": "jf-session-tok",
					"User":        map[string]string{"Id": "0123456789abcdef0123456789abcdef", "Name": "Alex"},
				})
				return
			}
			http.Error(w, "denied", http.StatusUnauthorized)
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

	// Defaults to Password mode: Sign in & Done buttons appear, missing username shows inline reminder.
	if !tt.HasText(en.ImportJellyfinSignInBtn()) || !tt.HasText(en.PairDone()) || !tt.HasText(en.ImportJellyfinAuthAPIKey()) {
		t.Fatal("expanded Jellyfin card missing Sign in, API key toggle, or Done button")
	}
	a.testJellyfinConnection()
	tt.Frame()
	if !tt.HasText(en.ImportJellyfinNeedUser()) {
		t.Fatalf("expected missing username error %q", en.ImportJellyfinNeedUser())
	}

	// Collapsing via Done MUST stay collapsed even when importJFURL is non-empty.
	st.importJellyfinOpen = false
	a.changed()
	tt.Frame()
	if tt.HasText(en.ImportJellyfinSignInBtn()) {
		t.Fatal("Jellyfin section failed to collapse when URL is non-empty")
	}
	if !tt.HasText(en.ImportJellyfinFailed()) {
		t.Fatal("collapsed Jellyfin header should display status badge")
	}

	// Password sign-in succeeds, caches session token for buildMigrateRequest, and displays server details.
	a.importJFUser.Set("Alex")
	st.importJFPass.Set("secret-pw")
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
	// Per-source toggles are independent (Jellyfin defaults to favorites+progress only; turn off progress -> favorites only).
	a.importMeta.Set(true)
	st.importJFFavs.Set(true)
	st.importJFProg.Set(false)
	st.importJFMeta.Set(false)
	st.importJFCovers.Set(false)
	st.importJFEntities.Set(false)
	req := a.buildMigrateRequest()
	if req.JellyfinToken != "jf-session-tok" || req.JellyfinUserID != "0123456789abcdef0123456789abcdef" || req.JellyfinPassword != "" {
		t.Fatalf("expected cached session token reused without raw password, got user=%q tok=%q pw=%q", req.JellyfinUserID, req.JellyfinToken, req.JellyfinPassword)
	}
	if req.PeachOptions == nil || !req.PeachOptions.Metadata || req.JellyfinOptions == nil || req.JellyfinOptions.Metadata || req.JellyfinOptions.Progress || !req.JellyfinOptions.Favorites {
		t.Fatalf("unexpected per-source options: peach=%+v jf=%+v", req.PeachOptions, req.JellyfinOptions)
	}
	shoot(t, tt, "import-jellyfin-expanded")

	// Switching to API key mode displays Test connection and clears cached password session.
	if err := tt.Click(en.ImportJellyfinAuthAPIKey()); err != nil {
		t.Fatalf("click API key mode: %v", err)
	}
	tt.Frame()
	if !tt.HasText(en.ImportJellyfinTestBtn()) || st.importJFSessionToken != "" {
		t.Fatalf("expected API key mode with cleared session token, tok=%q", st.importJFSessionToken)
	}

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

func TestMacOSTitleBarButtonAlignment(t *testing.T) {
	prevOwn := ownWindowButtons
	ownWindowButtons = false
	t.Cleanup(func() { ownWindowButtons = prevOwn })

	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	for _, tc := range []struct {
		name string
		tb   ui.TitleBar
	}{
		{"macOS-26-27", ui.TitleBar{Height: 67, Left: 80, Bottom: 33}},
		{"macOS-15", ui.TitleBar{Height: 38, Left: 70, Bottom: 26}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newTestApp(t, true)
			a.page = pageImport
			a.changed()
			tt := ui.NewTester(a.view, 1280, 800)
			tt.SetLocale("en")
			tt.SetTitleBar(tc.tb)
			tt.Frame()

			wantCenter := tc.tb.Bottom - trafficLightDia/2
			collapseR, ok := tt.Find(en.NavCollapseSidebar())
			if !ok {
				t.Fatal("missing sidebar collapse button")
			}
			addR, ok := tt.Find(en.NavAddLibrary())
			if !ok {
				t.Fatal("missing sidebar add library button")
			}
			previewR, ok := tt.Find(en.ImportPreviewBtn())
			if !ok {
				t.Fatal("missing pane header Preview button")
			}
			if collapseR.X < tc.tb.Left+4 {
				t.Fatalf("sb-collapse X=%.1f overlaps traffic lights (Left=%.1f)", collapseR.X, tc.tb.Left)
			}
			for _, item := range []struct {
				name string
				r    ui.Rect
			}{
				{"sb-collapse", collapseR},
				{"sb-add", addR},
			} {
				cy := item.r.Y + item.r.H/2
				if math.Abs(float64(cy-wantCenter)) > 1.0 {
					t.Fatalf("%s centerY=%.1f, want %.1f (rect=%+v)", item.name, cy, wantCenter, item.r)
				}
			}

			// Floating pane must keep symmetric top, right, and bottom gaps (paneMargin)
			// and center pane-head controls inside paneHeaderH.
			// Sample each edge's interior fill (6 pt inside the pane border) so inner
			// cards or tinted footers never obscure the measurement, skipping BoxShadow.
			img := tt.Image()
			sampleX := int(sidebarW) + 32 // strictly clear of 14 pt corner radius
			sampleY := img.Bounds().Dy() / 2
			topEdgeFill := img.RGBAAt(sampleX, int(paneMargin)+6)
			botEdgeFill := img.RGBAAt(sampleX, img.Bounds().Dy()-1-int(paneMargin)-6)
			rightEdgeFill := img.RGBAAt(img.Bounds().Dx()-1-int(paneMargin)-6, sampleY)
			topFill := 0
			for y := 0; y < 40; y++ {
				if img.RGBAAt(sampleX, y) == topEdgeFill {
					topFill = y
					break
				}
			}
			bottomFill := 0
			for y := 0; y < 40; y++ {
				if img.RGBAAt(sampleX, img.Bounds().Dy()-1-y) == botEdgeFill {
					bottomFill = y
					break
				}
			}
			rightFill := 0
			for x := 0; x < 40; x++ {
				if img.RGBAAt(img.Bounds().Dx()-1-x, sampleY) == rightEdgeFill {
					rightFill = x
					break
				}
			}
			wantInset := int(paneMargin) + 1 // paneMargin outer gap + 1 pt pane border
			if topFill != wantInset || bottomFill != wantInset || rightFill != wantInset {
				t.Fatalf("floating pane inset asymmetric: top=%d bottom=%d right=%d, want %d on all three edges",
					topFill, bottomFill, rightFill, wantInset)
			}
			wantPaneHeadCenter := paneMargin + 1 + paneHeaderH/2
			if cy := previewR.Y + previewR.H/2; math.Abs(float64(cy-wantPaneHeadCenter)) > 1.0 {
				t.Fatalf("pane-head-preview centerY=%.1f, want %.1f (rect=%+v)", cy, wantPaneHeadCenter, previewR)
			}
			if tc.name == "macOS-26-27" {
				shoot(t, tt, "macos-titlebar-align")
			}

			// Rail mode clears traffic lights cleanly without overlap.
			a.prefs.SidebarRail = true
			a.changed()
			tt.Frame()
			expandR, ok := tt.Find(en.NavExpandSidebar())
			if !ok {
				t.Fatal("missing rail expand button")
			}
			if expandR.Y < tc.tb.Bottom || expandR.Y > tc.tb.Bottom+16 {
				t.Fatalf("rl-expand Y=%.1f outside [%.1f, %.1f]", expandR.Y, tc.tb.Bottom, tc.tb.Bottom+16)
			}

			// Top bar mode aligns tabs to the traffic lights' centerline and clears tb.Left.
			a.prefs.SidebarRail = false
			a.prefs.NavLayout = navTabs
			a.changed()
			tt.Frame()
			homeR, ok := tt.Find(en.NavHome())
			if !ok {
				t.Fatal("missing top bar Home tab")
			}
			if homeR.X < tc.tb.Left+4 {
				t.Fatalf("topbar Home X=%.1f overlaps traffic lights (Left=%.1f)", homeR.X, tc.tb.Left)
			}
			if cy := homeR.Y + homeR.H/2; math.Abs(float64(cy-wantCenter)) > 1.0 {
				t.Fatalf("topbar Home centerY=%.1f, want %.1f", cy, wantCenter)
			}
		})
	}
}

func TestScrollPositionPreservedAcrossCollapsibleCardsAndRebuilds(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	st := a.getManageState()
	a.page = pageImport
	a.importStep = 0
	a.importPeachPath.Set("sample")
	a.changed()

	tt := ui.NewTester(a.view, 1280, 620)
	tt.SetLocale("en")
	tt.Frame()

	impSS := a.scrollState("imp-scroll")
	if impSS.MaxY() < 120 {
		t.Fatalf("expected imp-scroll to overflow vertically, MaxY=%.1f", impSS.MaxY())
	}
	targetY := min(float32(220), impSS.MaxY())
	impSS.ScrollTo(0, targetY)
	tt.Frame()
	beforeY := impSS.Y()
	if beforeY < 100 {
		t.Fatalf("failed to scroll imp-scroll, Y=%.1f", beforeY)
	}

	// Expanding the collapsible Jellyfin card must NOT jump back to the top.
	if err := tt.Click(en.ImportJellyfinCardTitle()); err != nil {
		t.Fatalf("click Jellyfin collapsible header: %v", err)
	}
	tt.Frame()
	if !st.importJellyfinOpen {
		t.Fatal("expected Jellyfin card to expand")
	}
	if got := a.scrollState("imp-scroll").Y(); math.Abs(float64(got-beforeY)) > 1.0 {
		t.Fatalf("expanding Jellyfin card jumped scroll from %.1f to %.1f", beforeY, got)
	}

	// Background navShape rebuild must preserve scroll position too.
	a.status.GlobalWorks += 5
	a.changed()
	tt.Frame()
	if got := a.scrollState("imp-scroll").Y(); math.Abs(float64(got-beforeY)) > 1.0 {
		t.Fatalf("navShape rebuild jumped scroll from %.1f to %.1f", beforeY, got)
	}

	// Collapsing keeps scroll clamped (not reset to 0).
	if err := tt.Click(en.ImportJellyfinCardTitle()); err != nil {
		t.Fatalf("collapse Jellyfin card: %v", err)
	}
	tt.Frame()
	if st.importJellyfinOpen {
		t.Fatal("expected Jellyfin card to collapse")
	}
	if got := a.scrollState("imp-scroll").Y(); got < 80 {
		t.Fatalf("collapsing Jellyfin card unexpectedly jumped scroll to %.1f", got)
	}

	// Switching importStep (logical scope change) resets scroll back to 0.
	a.importStep = 1
	a.changed()
	tt.Frame()
	if got := a.scrollState("imp-scroll").Y(); got != 0 {
		t.Fatalf("switching importStep did not reset scroll, got %.1f", got)
	}

	// Settings scroll stays put across toggling a disclosure, and resets on tab switch.
	a.settingsOpen = true
	a.settingsTab = settingsTabGeneral
	a.changed()
	tt.Frame()
	setSS := a.scrollState("set-scroll")
	if setSS.MaxY() > 80 {
		setSS.ScrollTo(0, 80)
		tt.Frame()
		prevSetY := setSS.Y()
		a.changed()
		tt.Frame()
		if got := a.scrollState("set-scroll").Y(); math.Abs(float64(got-prevSetY)) > 1.0 {
			t.Fatalf("settings rebuild jumped scroll from %.1f to %.1f", prevSetY, got)
		}
		a.settingsTab = settingsTabUpdates
		a.changed()
		tt.Frame()
		if got := a.scrollState("set-scroll").Y(); got != 0 {
			t.Fatalf("switching settings tab did not reset scroll, got %.1f", got)
		}
	}
}

func TestTasksFinishedLogCollapsedByDefaultAndScrollable(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	var finLines, attLines []string
	for i := 1; i <= 120; i++ {
		finLines = append(finLines, fmt.Sprintf("fin-line-%03d [fetch] DEMO-%03d no match", i, i))
		attLines = append(attLines, fmt.Sprintf("att-line-%03d [fetch] WARN-%03d token=secret%d", i, i, i))
	}
	now := time.Now().UTC()

	a, _ := newTestApp(t, true)
	a.tasks = []storage.TaskRecord{
		{TaskID: "att-1", Kind: "fetch", Title: "Attention Fetch", Status: "needs_attention", RedactedLog: strings.Join(attLines, "\n"), CreatedAt: now},
		{TaskID: "fin-1", Kind: "fetch", Title: "Finished Fetch", Status: "completed", ProgressPct: 100, RedactedLog: strings.Join(finLines, "\n"), CreatedAt: now, UpdatedAt: now.Add(14 * time.Second)},
	}
	a.page = pageTasks
	a.changed()

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	tt.Frame()

	if tt.HasText("att-line-001") {
		t.Fatal("attention log visible before disclosure")
	}
	mustClick(t, tt, fmt.Sprintf("%s (120)", en.ActionShowDetails()))
	tt.Frame()
	if !tt.HasText("att-line-001") {
		t.Fatal("attention log did not expand")
	}
	if tt.HasText("secret1") {
		t.Fatal("attention task log leaked unredacted token")
	}
	if attSS := a.scrollState("task-log-scroll-att-1"); attSS.MaxY() <= 0 {
		t.Fatalf("expected attention task log to be height-capped and scrollable, MaxY=%.1f", attSS.MaxY())
	}

	// Finished log is collapsed by default with line-count toggle.
	if tt.HasText("fin-line-001") {
		t.Fatal("expected finished task log collapsed by default")
	}
	showLbl := fmt.Sprintf("%s (120)", en.ActionShowDetails())
	if !tt.HasText(showLbl) {
		t.Fatalf("expected finished task toggle %q", showLbl)
	}
	shoot(t, tt, "tasks-log-collapsed")

	// Expanding finished log reveals redacted text inside a bounded scrollable container.
	if err := tt.Click(showLbl); err != nil {
		t.Fatalf("click finished log toggle: %v", err)
	}
	tt.Frame()
	if !tt.HasText("fin-line-001") {
		t.Fatal("expected finished task log visible after expanding")
	}
	if finSS := a.scrollState("task-log-scroll-fin-1"); finSS.MaxY() <= 0 {
		t.Fatalf("expected finished task log to be height-capped and scrollable, MaxY=%.1f", finSS.MaxY())
	}
	shoot(t, tt, "tasks-log-expanded")
}

func TestReviewSideBySideSelectAllLocalizationAndCombine(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	a, node := newTestApp(t, true)
	w, _, _, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: a.libraries[0].LibraryID, RawCode: "HARU-501.mp4",
		RelPath: "HARU-501.mp4", RootPath: a.libraries[0].Roots[0], Title: "旧标题",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = node.EditWorkMetadata(ctx, w.MediaID, core.EditWorkInput{
		Title: "旧标题", Tags: []string{"标签A"}, ReplaceTags: true,
	})
	_ = node.SetFieldLock(ctx, w.MediaID, "title", true)

	det, _ := node.GetWorkDetail(ctx, w.MediaID)
	st := a.getManageState()
	st.reviewDetailID = w.MediaID
	st.reviewDetail = &det

	a.reviewItems = []storage.ReviewItem{
		{
			ReviewID:  "rv-1",
			MediaID:   w.MediaID,
			LibraryID: a.libraries[0].LibraryID,
			WorkCode:  "HARU-501",
			WorkTitle: "旧标题",
			Kind:      "fetch_conflict",
			Summary:   "Providers disagree on title, studio, tags",
			Candidates: []storage.ReviewCandidate{
				{Source: "Current", Confidence: 1.0, Fields: map[string]string{"title": "旧标题", "tags": "标签A"}},
				{Source: "official", Confidence: 0.96, Fields: map[string]string{"title": "官方标题", "studio": "风之影业", "tags": "标签A, 标签B"}},
				{Source: "general", Confidence: 0.88, Fields: map[string]string{"title": "综合标题", "studio": "综合影业", "tags": "标签C"}},
			},
		},
		{
			ReviewID:  "rv-2",
			MediaID:   identity.NewLocalMediaID(),
			LibraryID: a.libraries[0].LibraryID,
			WorkCode:  "SORA-502",
			Kind:      "edition_unknown",
			Summary:   "File raw.mp4 has unknown or distinct timeline duration; assigned a separate edition",
		},
	}
	a.selectedReview = "rv-1"
	a.page = pageReview
	a.changed()

	tt := ui.NewTester(a.view, 1280, 860)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	for _, want := range []string{
		zh.ReviewColField(),
		zh.ReviewColCurrent(),
		zh.ReviewSelectAllFields(),
		zh.ReviewSelectAll(),
		zh.ReviewLockedBadge(),
		zh.ReviewSummaryEditionUnknown(),
		zh.ReviewCombineBoth(),
		"旧标题", "官方标题", "风之影业", "标签A, 标签B",
	} {
		if !tt.HasText(want) {
			t.Fatalf("Review page missing %q", want)
		}
	}
	for _, forbidden := range []string{"Providers disagree on", "has unknown or distinct timeline duration"} {
		if tt.HasText(forbidden) {
			t.Fatalf("Review page leaked untranslated English summary %q", forbidden)
		}
	}
	shoot(t, tt, "review-compare-zh")

	// Select all fields selects unlocked fields (studio, tags) and skips locked title.
	if err := tt.Click(zh.ReviewSelectAllFields()); err != nil {
		t.Fatalf("click SelectAllFields: %v", err)
	}
	tt.Frame()
	if _, lockedPicked := a.reviewPicks["title"]; lockedPicked {
		t.Fatal("Select all fields must not select locked title")
	}
	if a.reviewPicks["studio"] != "风之影业" || a.reviewPicks["tags"] != "标签A, 标签B" {
		t.Fatalf("unexpected reviewPicks after select all: %+v", a.reviewPicks)
	}
	shoot(t, tt, "review-selected-zh")

	// Combine both merges tags deduplicated.
	if err := tt.Click(zh.ReviewCombineBoth()); err != nil {
		t.Fatalf("click Combine: %v", err)
	}
	tt.Frame()
	if got := a.reviewPicks["tags"]; got != "标签A, 标签B" && got != "标签A, 标签C" {
		t.Fatalf("unexpected combined tags: %q", got)
	}

	// Queue-level Select all enables batch actions.
	if err := tt.Click(zh.ReviewSelectAll()); err != nil {
		t.Fatalf("click queue SelectAll: %v", err)
	}
	tt.Frame()
	if !tt.HasText(zh.ReviewBatchKeepCurrent(2)) || !tt.HasText(zh.ReviewBatchAcceptBest(1)) {
		t.Fatalf("expected batch action buttons after queue SelectAll")
	}
}

func TestSourcesDeviceSettingsVerifyBannerAndSingleWorkFetch(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	a, node := newTestApp(t, true)
	st := a.getManageState()
	var opened []string
	st.openExternalFn = func(u string) error {
		opened = append(opened, u)
		return nil
	}

	// Open external rejects non-http(s) URLs.
	a.openExternalHTTP("javascript:alert(1)")
	if len(opened) != 0 {
		t.Fatalf("openExternalHTTP must reject javascript: URLs, got %v", opened)
	}

	// Record a pending challenge and render Sources.
	node.FetchEngine().RecordChallenge("javbus", "https://www.javbus.com/check")
	a.fetchProviders = fetch.DefaultProviders()
	a.page = pageSources
	a.changed()

	tt := ui.NewTester(a.view, 1280, 960)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	mustClick(t, tt, zh.VerifyFlowSettings())
	tt.Frame()

	for _, want := range []string{
		zh.SourcesDeviceTitle(),
		zh.SourcesBgFetchTitle(),
		zh.SourcesSpeedTitle(),
		zh.SourcesSpeedGentle(),
		zh.SourcesSpeedBalanced(),
		zh.SourcesSpeedFast(),
		zh.SourcesVerifyBannerTitle(),
		zh.SourcesVerifyOpenBrowser(),
		zh.SourcesVerifySkip(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Sources page missing %q", want)
		}
	}
	shoot(t, tt, "sources-verify-zh")

	// Switching speed to Fast persists to node.Config().
	if err := tt.Click(zh.SourcesSpeedFast()); err != nil {
		t.Fatalf("click Fast speed: %v", err)
	}
	tt.Frame()
	if node.Config().EffectiveFetchSpeed() != config.FetchSpeedFast {
		t.Fatalf("expected Fast speed persisted, got %q", node.Config().EffectiveFetchSpeed())
	}

	// Clicking Open in browser invokes openExternalFn with validated URL.
	if err := tt.Click(zh.SourcesVerifyOpenBrowser()); err != nil {
		t.Fatalf("click Open in browser: %v", err)
	}
	if len(opened) != 1 || opened[0] != "https://www.javbus.com/check" || len(node.ListFetchChallenges()) != 1 {
		t.Fatalf("unexpected opened URLs: %v", opened)
	}

	// Challenge banner also appears on Tasks page with localized paused detail.
	a.tasks = []storage.TaskRecord{{TaskID: "tv1", Kind: "fetch", Title: "Fetch metadata", Status: "paused", Detail: "verification_required"}}
	a.page = pageTasks
	a.changed()
	tt.Frame()
	if !tt.HasText(zh.SourcesVerifyBannerTitle()) || !tt.HasText(zh.TaskDetailVerifyRequired()) {
		t.Fatalf("Tasks page missing verification banner or localized paused detail")
	}

	// WorkDetail shows localized Uncensored Leak + Chinese sub badges and single-work Fetch button.
	w, _, _, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: a.libraries[0].LibraryID, RawCode: "ABC-777-Uncensored Leak-C.mp4",
		RelPath: "ABC-777-Uncensored Leak-C.mp4", RootPath: a.libraries[0].Roots[0],
		Title: "Synthetic Demo", EditionLabel: "Uncensored Leak", CutKind: identity.CutUncut,
	})
	if err != nil {
		t.Fatal(err)
	}
	det, _ := node.GetWorkDetail(ctx, w.MediaID)
	a.selectedWork = w.MediaID
	a.workDetail = &det
	a.page = pageWorkDetail
	a.changed()
	tt.Frame()
	for _, want := range []string{zh.EditionUncensoredLeak(), zh.TraitChineseSub(), zh.WorkFetchSingle()} {
		if !tt.HasText(want) {
			t.Fatalf("WorkDetail missing %q", want)
		}
	}
	shoot(t, tt, "workdetail-badges-zh")

	// Library list and grid both expose per-item Fetch button.
	a.catalogPage = core.CatalogSummaryPage{
		Items: []core.CatalogSummary{{MediaID: w.MediaID, Code: "ABC-777", Title: "Synthetic Demo", LocalAvailable: true, EditionCount: 1}},
		Total: 1, Page: 1, Size: 48,
	}
	a.libraryGrid = false
	a.page = pageLibrary
	a.changed()
	tt.Frame()
	if _, ok := tt.AccessNamed(zh.WorkFetchSingle()); !ok {
		t.Fatal("Library list row missing per-item Fetch info button")
	}
	a.libraryGrid = true
	a.changed()
	tt.Frame()
	if _, ok := tt.AccessNamed(zh.WorkFetchSingle()); !ok {
		t.Fatal("Library grid card missing per-item Fetch info button")
	}
}
