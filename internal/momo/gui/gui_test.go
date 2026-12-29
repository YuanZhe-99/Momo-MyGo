package gui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func newTestApp(t *testing.T, withData bool) (*App, *core.Node) {
	t.Helper()
	a, node, _ := testAppWithDispatch(t, withData, false)
	return a, node
}

// Pairing callbacks arrive on node and invitation goroutines. Queue them before
// Start subscribes and let only the test goroutine touch the reactive UI.
func testAppWithDispatch(t *testing.T, withData, queued bool) (*App, *core.Node, func()) {
	t.Helper()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	node, err := core.Open(context.Background(), t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })

	if withData {
		root := t.TempDir()
		lib, err := node.CreateLibrary(context.Background(), core.CreateLibraryInput{
			Name:  "Synthetic Local",
			Roots: []string{root},
		})
		if err != nil {
			t.Fatal(err)
		}
		w1, ed1, _, err := node.RegisterWork(context.Background(), core.RegisterWorkInput{
			LibraryID: lib.LibraryID, RawCode: "MOMO-104.mp4", Title: "Summer Harbor Walk",
			EditionLabel: "Original", CutKind: identity.CutStandard, DurationMs: 7080_000,
			RootPath: root, RelPath: "MOMO-104.mp4", VideoCodec: "av1", Container: "mp4", Width: 3840, Height: 2160,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, err = node.RegisterWork(context.Background(), core.RegisterWorkInput{
			LibraryID: lib.LibraryID, RawCode: "SORA-042.mp4", Title: "Winter Observatory",
			EditionLabel: "Director's Cut", CutKind: identity.CutDirectorsCut, DurationMs: 8040_000,
			RootPath: root, RelPath: "SORA-042.mp4", VideoCodec: "hevc", Container: "mkv", Width: 1920, Height: 1080,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = node.UpdateEditionProgress(context.Background(), w1.MediaID, ed1.EditionID, 1800_000, 7080_000, false)
	}

	a := New(node, "127.0.0.1:41234", t.TempDir())
	a.later = func(fn func()) {
		fn()
		a.changed()
	}
	a.async = func(fn func()) { fn() }
	var mu sync.Mutex
	var pending []func()
	if queued {
		a.later = func(fn func()) {
			mu.Lock()
			pending = append(pending, fn)
			mu.Unlock()
		}
	}
	drain := func() {
		for {
			mu.Lock()
			batch := pending
			pending = nil
			mu.Unlock()
			if len(batch) == 0 {
				return
			}
			for _, fn := range batch {
				a.runOnMain(fn)
			}
		}
	}
	a.Start()
	t.Cleanup(func() { a.Stop() })
	drain()
	return a, node, drain
}

func shoot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestStartInTray checks manual and login launches with and without a usable tray.
func TestStartInTray(t *testing.T) {
	p := loadPrefs(t.TempDir())
	if p.StartInTray(false, true) || !p.StartInTray(true, true) || p.StartInTray(true, false) {
		t.Fatal("only a login launch with a usable tray should start hidden by default")
	}
	for _, enabled := range []bool{true, false} {
		dir := t.TempDir()
		if err := persistPrefs(dir, fmt.Appendf(nil, `{"autostart":true,"startMinimized":%t}`, enabled)); err != nil {
			t.Fatal(err)
		}
		p := loadPrefs(dir)
		if p.StartInTray(false, true) || p.StartInTray(true, true) != enabled || p.StartInTray(true, false) {
			t.Fatalf("wrong launch behavior with startMinimized=%t", enabled)
		}
	}
}

func TestFirstRunSetupAndLibraryCreation(t *testing.T) {
	a, node := newTestApp(t, false)
	tt := ui.NewTester(a.view, 1240, 800)
	tt.Frame()
	if !tt.HasText(L.SetupTitle()) {
		t.Fatalf("expected first-run setup title %q", L.SetupTitle())
	}
	shoot(t, tt, "setup-welcome")

	a.setupRoot.Set(t.TempDir())
	a.submitSetup()
	tt.Frame()

	libs, err := node.ListLibraries(context.Background())
	if err != nil || len(libs) != 1 {
		t.Fatalf("expected 1 library after setup submit, got %d err=%v", len(libs), err)
	}
	if !tt.HasText(L.NavHome()) {
		t.Fatal("expected transition to Home after creating library")
	}
}

func TestPagesRenderLocalesThemesAccentsAndPrivacy(t *testing.T) {
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		t.Run("locale-"+lang, func(t *testing.T) {
			a, node := newTestApp(t, true)
			tt := ui.NewTester(a.view, 1240, 800)
			i18n.SetLocaleFunc(func() string { return lang })
			defer i18n.SetLocaleFunc(nil)
			tt.SetLocale(lang)
			a.changed()
			tt.Frame()

			want := L.In(lang).NavHome()
			if !tt.HasText(want) {
				t.Fatalf("locale %s missing %q", lang, want)
			}
			// Main views must never surface raw 32-hex NodeID.
			if tt.HasText(string(node.Config().NodeID)) {
				t.Fatalf("main view leaked raw NodeID %q", node.Config().NodeID)
			}
			if lang == "en" {
				shoot(t, tt, "home-en-light")
				tt.SetDark(true)
				a.setAccent(accentPeach)
				tt.Frame()
				shoot(t, tt, "home-en-dark-peach")

				a.settingsOpen = true
				a.changed()
				tt.Frame()
				if !tt.HasText(L.In(lang).SettingsAccentPeach()) {
					t.Fatal("settings sheet missing Momo Peach accent option")
				}
				shoot(t, tt, "settings-en-dark-peach")
				a.settingsOpen = false
			}
		})
	}

	t.Run("nav-layouts-and-privacy-blur", func(t *testing.T) {
		a, _ := newTestApp(t, true)
		tt := ui.NewTester(a.view, 1240, 800)
		a.page = pageLibrary
		a.changed()
		tt.Frame()
		if !tt.HasText("Summer Harbor Walk") {
			t.Fatal("expected work title before privacy blur")
		}

		// Enable Privacy blur: raw title must be hidden immediately.
		a.togglePrivacy()
		tt.Frame()
		if tt.HasText("Summer Harbor Walk") {
			t.Fatal("work title leaked while privacy blur is enabled")
		}
		if !tt.HasText(L.PrivacyHiddenTitle()) {
			t.Fatal("expected privacy hidden label")
		}

		// Exercise Rail and Top tabs layouts across frames without panic.
		a.setNav(navSidebar, true)
		tt.Frame()
		a.setNav(navTabs, false)
		tt.Frame()
	})
}

func TestWorkflow02ScanExploreEditNFOAndOfflinePlayGuard(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	root := t.TempDir()
	workDir := filepath.Join(root, "MOMO-301")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "MOMO-301.mp4"), []byte("synthetic-mp4-301-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	nfoXML := `<?xml version="1.0" encoding="utf-8"?>
<movie>
  <num>MOMO-301</num>
  <title>Harbor Morning</title>
  <studio>Harbor Films</studio>
  <set><name>Coastal Collection</name></set>
  <premiered>2026-09-12</premiered>
  <plot>Calm coastal sunrise documentary.</plot>
  <actor><name>Hana Sato</name></actor>
  <actor><name>Hana S.</name></actor>
  <tag>Scenic</tag>
  <tag>HDR</tag>
</movie>`
	if err := os.WriteFile(filepath.Join(workDir, "MOMO-301.nfo"), []byte(nfoXML), 0o600); err != nil {
		t.Fatal(err)
	}
	// Generate a valid 160x96 PNG cover poster.
	img := image.NewNRGBA(image.Rect(0, 0, 160, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 160; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(180 + x/3), G: uint8(70 + y), B: 120, A: 255})
		}
	}
	pf, err := os.Create(filepath.Join(workDir, "poster.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(pf, img); err != nil {
		t.Fatal(err)
	}
	_ = pf.Close()

	if _, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Workflow 02 Lib", Roots: []string{root}}); err != nil {
		t.Fatal(err)
	}

	a := New(node, "127.0.0.1:41235", t.TempDir())
	a.later = func(fn func()) {
		fn()
		a.changed()
	}
	a.async = func(fn func()) { fn() }
	a.Start()
	t.Cleanup(func() { a.Stop() })

	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()

	// Trigger incremental scan from GUI state.
	a.triggerScanAll()
	a.page = pageLibrary
	a.changed()
	tt.Frame()
	// Second frame renders the decoded cover bitmap cached on first frame.
	tt.Frame()

	if !tt.HasText("Harbor Morning") || !tt.HasText("MOMO-301") {
		t.Fatal("Library page missing scanned work Harbor Morning / MOMO-301")
	}
	if len(a.coverBitmaps) == 0 {
		t.Fatal("expected companion PNG cover to be decoded and cached in coverBitmaps")
	}
	shoot(t, tt, "w02-library-en-light")

	// Explore page: browse performers and merge duplicate.
	a.page = pageExplore
	a.exploreKind = storage.EntityPerformer
	a.Refresh()
	tt.Frame()
	if !tt.HasText("Hana Sato") || !tt.HasText("Hana S.") {
		t.Fatalf("Explore missing scanned performers: %+v", a.exploreItems)
	}
	shoot(t, tt, "w02-explore-en-light")

	if err := node.MergeEntities(ctx, storage.EntityPerformer, a.exploreItems[0].ID, a.exploreItems[1].ID); err != nil {
		t.Fatalf("MergeEntities: %v", err)
	}
	a.Refresh()
	tt.Frame()
	if a.exploreTotal != 1 {
		t.Fatalf("exploreTotal after merge = %d, want 1", a.exploreTotal)
	}

	// Open WorkDetail, verify metadata, NFO export conflict guard, and screenshot.
	mid := a.catalogPage.Items[0].MediaID
	a.openWork(mid)
	tt.Frame()
	if !tt.HasText("Harbor Films") || !tt.HasText("Coastal Collection") || !tt.HasText("Scenic") {
		t.Fatal("WorkDetail missing studio, series, or tag")
	}
	a.triggerExportNFO(mid, false)
	tt.Frame()
	if !a.nfoConflict {
		t.Fatal("expected NFO export without overwrite to flag nfoConflict when MOMO-301.nfo exists")
	}
	shoot(t, tt, "w02-workdetail-en-light")

	// Offline guard: mark root offline and confirm WorkDetail shows Offline instead of Play.
	if err := node.Store().SetLibraryRootAvailable(ctx, a.libraries[0].LibraryID, root, false); err != nil {
		t.Fatal(err)
	}
	a.Refresh()
	tt.Frame()
	if !tt.HasText(L.In("en").BadgeOffline()) {
		t.Fatal("expected Offline badge on WorkDetail when media file is unavailable")
	}

	// Player page renders cleanly with empty/unavailable state.
	a.page = pagePlayer
	a.changed()
	tt.Frame()
	shoot(t, tt, "w02-player-en-light")
}

func TestWorkflow03ReviewOrganizeSourcesAndTasks(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	root := t.TempDir()
	incoming := filepath.Join(root, "incoming")
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "HARU-309.mp4"), []byte("synthetic-mp4-309"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "HARU-309.nfo"), []byte(`<movie><num>HARU-309</num><title>Rain Over Kyoto Station</title><studio>Haru Film</studio><premiered>2025-11-18</premiered></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}

	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Main Library", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := node.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	cat, _ := node.ListCatalogPage(ctx, storage.CatalogQuery{Page: 1, PageSize: 10})
	mid := cat.Items[0].MediaID

	// Seed a pending Review conflict item & a Task Center record.
	_, err = node.Store().UpsertReviewItem(ctx, storage.ReviewItem{
		MediaID: mid,
		Kind:    "fetch_conflict",
		Summary: "Providers disagree on release_date, performers",
		Candidates: []storage.ReviewCandidate{
			{Source: "Current", Confidence: 1.0, Fields: map[string]string{"title": "Rain Over Kyoto Station", "studio": "Haru Film"}},
			{Source: "official", Confidence: 0.98, Fields: map[string]string{"release_date": "2025-11-18", "performers": "Hana Suzuki, Yuki Mori"}},
			{Source: "general", Confidence: 0.91, Fields: map[string]string{"release_date": "2025-11-21", "performers": "Hana Suzuki"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = node.Store().CreateTask(ctx, storage.TaskRecord{
		Kind:        "fetch",
		Title:       "Fetch missing metadata · Main Library",
		Detail:      "Processed 1 · Updated 1 · Conflicts 1",
		Status:      "needs_attention",
		ProgressPct: 100,
		RedactedLog: "14:18:04 [fetch] HARU-309 token=supersecret C:\\Users\\alice\\secret.mp4",
	})

	a := New(node, "127.0.0.1:41236", t.TempDir())
	a.later = func(fn func()) {
		fn()
		a.changed()
	}
	a.async = func(fn func()) { fn() }
	a.Start()
	t.Cleanup(func() { a.Stop() })

	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. Review page
	a.page = pageReview
	a.changed()
	tt.Frame()
	if !tt.HasText("HARU-309") || !tt.HasText("Official") {
		t.Fatal("Review page missing pending conflict HARU-309 or candidate source")
	}
	shoot(t, tt, "w03-review-en-light")

	// 2. Organize page with Dry Run preview
	a.page = pageOrganize
	a.runOrganizeDryRun()
	a.changed()
	tt.Frame()
	if a.organizePlan == nil || a.organizePlan.ReadyCount != 1 {
		t.Fatalf("expected Dry Run ReadyCount=1, got %+v", a.organizePlan)
	}
	shoot(t, tt, "w03-organize-en-light")

	// 3. Sources page (8-category Peach matrix)
	a.page = pageSources
	a.changed()
	tt.Frame()
	mustClick(t, tt, L.In("en").VerifyFlowSettings())
	tt.Frame()
	if !tt.HasText(L.In("en").SourceNameOfficial()) || !tt.HasText(L.In("en").SourceNameFC2()) {
		t.Fatal("Sources page missing localized source categories")
	}
	shoot(t, tt, "w03-sources-en-light")

	// 4. Tasks page (confirm secrets/paths are redacted!)
	a.page = pageTasks
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").TaskNeedsAttention()) || tt.HasText("token=") || tt.HasText(`C:\Users\alice`) {
		t.Fatal("task log should start collapsed while the warning remains visible")
	}
	mustClick(t, tt, L.In("en").ActionShowDetails())
	tt.Frame()
	if tt.HasText("supersecret") || tt.HasText(`C:\Users\alice`) {
		t.Fatal("Tasks page leaked unredacted token or user path!")
	}
	if !tt.HasText("token=[redacted]") {
		t.Fatal("Tasks page missing redacted token marker")
	}
	shoot(t, tt, "w03-tasks-en-light")
}

func TestWorkflow04UnifiedMigrationPreviewApplyAndTimelineGuard(t *testing.T) {
	a, _ := newTestApp(t, true)
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	a.page = pageImport
	a.importStep = 1
	a.importPreview = &migrate.PreviewReport{
		PeachCount:     3,
		JellyfinCount:  2,
		MatchedCount:   2,
		ConflictCount:  1,
		UnmatchedCount: 1,
		DuplicateCount: 0,
		Rows: []migrate.PreviewRow{
			{Code: "MOMO-104", PeachFlags: []string{"metadata", "favorite"}, JellyfinPct: 68, JellyfinDurationMs: 118 * 60_000, LocalFileName: "MOMO-104.mkv", LocalDurationMs: 118 * 60_000, Decision: "merge", ReasonCode: migrate.ReasonMergeAuto, Reason: "Merge automatically"},
			{Code: "SORA-042", PeachFlags: []string{"metadata", "favorite"}, JellyfinPct: 50, JellyfinDurationMs: 120 * 60_000, LocalFileName: "SORA-042_DC.mkv", LocalDurationMs: 134 * 60_000, Decision: "hold_edition", ReasonCode: migrate.ReasonHoldDurationMismatch, Reason: "Hold progress · different edition duration"},
			{Code: "KIRI-091", PeachFlags: []string{"metadata"}, Decision: "unmapped_skip", ReasonCode: migrate.ReasonSkipNoLocalFile, Reason: "No matching local media file found"},
		},
	}
	a.changed()
	tt.Frame()

	if !tt.HasText("MOMO-104") || !tt.HasText("SORA-042") || !tt.HasText(L.In("en").ImportReasonHoldDurationMismatch()) {
		t.Fatal("Import page missing preview rows or localized timeline guard decision")
	}
	shoot(t, tt, "w04-import-en-light")
}

func TestWorkflow05NodesPairingAndPermissions(t *testing.T) {
	ctx := context.Background()
	a, nodeA := newTestApp(t, true)
	nodeB, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	// Unsubscribe background node notifications before real two-node pairing so
	// syncNewPeerAsync does not mutate MyGo's single-threaded reactive graph
	// concurrently with ui.NewTester (this test calls a.Refresh explicitly).
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	if a.unsubSyncProg != nil {
		a.unsubSyncProg()
		a.unsubSyncProg = nil
	}

	// Enable remote access on Node A, issue pairing code, and pair Node B -> Node A over mTLS 1.3.
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := nodeA.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}
	// Grant Browse + Play on Node A's library to Node B.
	libs, _ := nodeA.ListLibraries(ctx)
	if err := nodeA.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeB.Config().NodeID, LibraryID: libs[0].LibraryID, CanBrowse: true, CanPlay: true,
	}); err != nil {
		t.Fatal(err)
	}

	a.Refresh()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	a.page = pageNodes
	a.changed()
	tt.Frame()

	if !tt.HasText("Synthetic Local") || !tt.HasText(L.In("en").NodesPermissionsTitle()) {
		t.Fatal("Nodes page missing paired device or library permission matrix")
	}
	shoot(t, tt, "w05-nodes-en-light")

	// Open Pair dialog and issue a fresh 6-digit code.
	a.pairOpen = true
	a.issuePairingCode()
	a.changed()
	tt.Frame()
	if a.pairInvite == nil || len(a.pairInvite.Code) != 6 {
		t.Fatal("expected 6-digit pairing invite in Pair dialog")
	}
	shoot(t, tt, "w05-pair-en-light")
}

func TestWorkflow08BackupPageAndRestoreDrill(t *testing.T) {
	ctx := context.Background()
	a, nodeA := newTestApp(t, true)
	libs, _ := nodeA.ListLibraries(ctx)
	if len(libs) == 0 {
		t.Fatal("expected seeded library")
	}
	if _, err := nodeA.UpsertBackupRule(ctx, storage.BackupRule{
		LibraryID:     libs[0].LibraryID,
		TargetNodeID:  "node_backup_peer",
		Mode:          storage.BackupFavorites,
		Enabled:       true,
		VerifiedFiles: 12,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.RunRestoreDrill(ctx); err != nil {
		t.Fatal(err)
	}

	a.Refresh()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	a.page = pageBackup
	a.changed()
	tt.Frame()

	if !tt.HasText(L.In("en").BackupBannerTitle()) || !tt.HasText("Favorites") {
		t.Fatal("Backup page missing non-mirror banner or configured favorites rule")
	}
	shoot(t, tt, "w08-backup-en-light")
}

func TestWorkflow09OptimizerPageAndRecovery(t *testing.T) {
	ctx := context.Background()
	a, nodeA := newTestApp(t, true)
	libs, _ := nodeA.ListLibraries(ctx)
	pol := storage.DefaultOptimizerPolicy(libs[0].LibraryID)
	pol.Enabled = true
	if _, err := nodeA.UpsertOptimizerPolicy(ctx, pol); err != nil {
		t.Fatal(err)
	}
	cat, _ := nodeA.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "all", Page: 1, PageSize: 10})
	momoID := identity.MediaID("0123456789abcdef0123456789abcdef")
	for _, it := range cat.Items {
		if it.Code == "MOMO-104" {
			momoID = it.MediaID
			break
		}
	}
	_, _ = nodeA.Store().CreateOptimizerJob(ctx, storage.OptimizerJob{
		LibraryID:     libs[0].LibraryID,
		MediaID:       momoID,
		SrcEditionID:  identity.NewEditionID(),
		SrcFileID:     identity.NewFileID(),
		Encoder:       "libsvtav1",
		Stage:         "completed",
		QualityMetric: "vmaf",
		QualityScore:  97.4,
		EstSavingsPct: 46.0,
		Detail:        "Verified AV1 committed; original kept in recovery area for 14 days",
	})
	_, _ = nodeA.Store().RecordOptimizerRecovery(ctx, storage.OptimizerRecovery{
		JobID:        "job1",
		LibraryID:    libs[0].LibraryID,
		MediaID:      momoID,
		OrigFileID:   identity.NewFileID(),
		OrigRootPath: libs[0].Roots[0],
		OrigRelPath:  "MOMO-104.mkv",
		RecoveryPath: filepath.Join(libs[0].Roots[0], ".momo-recovery", "MOMO-104.mkv"),
		OrigSHA256:   "0123456789abcdef",
		OrigBytes:    7900000000,
		OrigCodec:    "hevc",
	})

	a.Refresh()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	a.page = pageOptimizer
	a.changed()
	tt.Frame()

	if !tt.HasText(L.In("en").OptDeviceSectionTitle()) || !tt.HasText("MOMO-104 · Summer Harbor Walk") || !tt.HasText(L.In("en").OptRestore()) {
		t.Fatal("Optimizer page missing device section or recovery-area original entry")
	}
	if tt.HasText(".momo-recovery") {
		t.Fatal("Optimizer page leaked internal recovery path")
	}
	shoot(t, tt, "w09-optimizer-en-light")
}

func TestWorkflow10AppLockAndPrivacySettings(t *testing.T) {
	a, _ := newTestApp(t, true)
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. Settings -> Privacy & Security view.
	if err := a.prefs.Lock.SetPIN("135790"); err != nil {
		t.Fatal(err)
	}
	a.settingsOpen = true
	a.settingsTab = 1
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsAppLock()) || tt.HasText(L.In("en").SettingsSafeUpgrade()) {
		t.Fatal("privacy must expose locking without duplicating updates")
	}
	shoot(t, tt, "w10-settings-privacy-en-light")

	// 2. Lock wall overlay blocks library and unlocks only on correct PIN.
	a.settingsOpen = false
	a.locked = true
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").LockTitle()) {
		t.Fatal("Lock wall missing LockTitle")
	}
	shoot(t, tt, "w10-applock-en-light")

	a.lockPINBuf = "999999"
	a.attemptUnlock()
	if !a.locked {
		t.Fatal("expected wrong PIN to keep app locked")
	}
	a.lockPINBuf = "135790"
	a.attemptUnlock()
	if a.locked {
		t.Fatal("expected correct PIN to unlock app")
	}
}

func TestSettingsMatchesDesignSectionsAndSearch(t *testing.T) {
	a, _ := newTestApp(t, true)
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	a.settingsOpen = true

	// 1. General tab: appearance, background/tray, playback defaults.
	a.settingsTab = settingsTabGeneral
	a.changed()
	tt.Frame()
	for _, want := range []string{
		L.In("en").SettingsSecAppearance(),
		L.In("en").SettingsSecBackground(),
		L.In("en").SettingsCloseWindow(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Settings General missing %q", want)
		}
	}
	shoot(t, tt, "settings-general-en")
	if tt.HasText(L.SettingsDefaultPlayer()) {
		t.Fatal("duplicate player editor on General")
	}
	a.selectSetting(settingsTabPlayback, "")
	tt.Frame()
	if !tt.HasText(L.SettingsSourcePolicy()) || !tt.HasText(L.SettingsDefaultPlayer()) {
		t.Fatal("missing playback defaults")
	}
	// 2. Libraries & scan tab.
	a.settingsTab = settingsTabLibraries
	a.changed()
	tt.Frame()
	if !tt.HasText("Synthetic Local") {
		t.Fatal("Settings Libraries tab did not list configured library")
	}
	shoot(t, tt, "settings-libraries-en")

	// 3. Notifications tab.
	a.settingsTab = settingsTabNotifications
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsNotifRedacted()) {
		t.Fatal("Settings Notifications tab missing redacted toggle")
	}

	// 4. Privacy & security tab: without an attached OS SecretStore, status must
	// honestly report "Memory only" rather than "Encrypted".
	a.settingsTab = settingsTabPrivacy
	a.changed()
	tt.Frame()
	for _, want := range []string{
		L.In("en").SettingsTelemetryOff(),
		L.In("en").SettingsCredMemoryOnly(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Settings Privacy missing %q", want)
		}
	}
	shoot(t, tt, "settings-privacy-en")

	// 5. Updates & diagnostics tab (live DB sizes + snapshot button).
	a.settingsTab = settingsTabUpdates
	a.changed()
	tt.Frame()
	if !tt.HasText(L.SettingsCheckUpdates()) || tt.HasText(L.SettingsExportDiag()) {
		t.Fatal("updates and diagnostics should be separate")
	}
	a.settingsTab = settingsTabDiagnostics
	a.changed()
	tt.Frame()
	if !tt.HasText(L.SettingsExportDiag()) || tt.HasText(L.SettingsCheckUpdates()) {
		t.Fatal("missing separate diagnostics")
	}

	shoot(t, tt, "settings-updates-en")

	// 6. Live search inside Settings filters across sections.
	a.settingsSearch.Set("hide titles")
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsNotifRedacted()) {
		t.Fatal("Settings search for 'hide titles' did not surface Notifications section")
	}
	mustClick(t, tt, L.SettingsNotifRedacted())
	tt.Frame()
	if !tt.HasText(L.SettingsNotifDesktop()) || a.settingsSearch.Peek() != "" {
		t.Fatal("search did not open the notification editor")
	}
}

func TestPhase6MacOSDesktopPolishRegressions(t *testing.T) {
	// 1. displayCodeAliases filters canonical code and raw filenames.
	got := displayCodeAliases("MOMO-101", []string{"MOMO-101.mp4", "momo-101", "MOMO00101", "MOMO-101-4K.mkv", "MOMO00101"})
	if len(got) != 1 || got[0] != "MOMO00101" {
		t.Fatalf("displayCodeAliases got %v, want [MOMO00101]", got)
	}

	// 2. Optimizer probe display must never leak raw FFmpeg stderr pointer addresses.
	a, _ := newTestApp(t, true)
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a.optProbe = &optimizer.ProbeReport{
		Preferred: "libsvtav1",
		Encoders: []optimizer.EncoderCapability{
			{Name: "av1_qsv", DisplayName: "Intel QSV AV1", Available: false, Reason: "[vost#0:0 @ 0x7c92c34000] Unknown encoder 'av1_qsv'"},
			{Name: "libsvtav1", DisplayName: "SVT-AV1 (CPU)", Available: true},
		},
	}
	a.page = pageOptimizer
	tt := ui.NewTester(a.view, 1200, 760)
	tt.SetLocale("en")
	tt.Frame()
	if tt.HasText("0x7c92c34000") || tt.HasText("Unknown encoder") {
		t.Fatal("Optimizer main UI leaked raw FFmpeg stderr into Detected AV1 encoders")
	}
	if !tt.HasText(L.In("en").OptEncoderUnavailable()) || !tt.HasText("SVT-AV1 (CPU)") {
		t.Fatal("Optimizer probe card missing clean friendly encoder or Unavailable status")
	}

	// 3. Work Detail hides raw "std" namespace and ".mp4" aliases, and labels title lock as "Title".
	if len(a.catalogPage.Items) == 0 {
		t.Fatal("expected populated catalog item")
	}
	a.openWork(a.catalogPage.Items[0].MediaID)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.workDetail != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if tt.HasText("MOMO-104.mp4") {
		t.Fatal("Work Detail surfaced raw video filename in Also known as")
	}
	if !tt.HasText(L.In("en").WorkTitle()) {
		t.Fatal("Work Detail missing Title field lock label")
	}
}

func TestSetupLanguageResolutionAndSwitch(t *testing.T) {
	cases := []struct {
		pref, live, want string
	}{
		{"", "en-US", "en"},
		{"", "zh-CN", "zh-Hans"},
		{"", "zh-Hans-SG", "zh-Hans"},
		{"", "zh-TW", "zh-Hant"},
		{"", "zh-HK", "zh-Hant"},
		{"", "ja-JP", "ja"},
		{"", "fr-FR", "en"},
		{"", "", "en"},
		{"ja", "zh-CN", "ja"},
		{"zh-Hant", "en", "zh-Hant"},
	}
	for _, tc := range cases {
		if got := resolveAppLanguage(tc.pref, tc.live); got != tc.want {
			t.Errorf("resolveAppLanguage(%q, %q) = %q, want %q", tc.pref, tc.live, got, tc.want)
		}
	}

	dir := t.TempDir()
	a := New(nil, "", dir)
	a.later = a.runOnMain
	a.async = func(fn func()) { fn() }
	defer a.Stop()

	var language string
	tt := ui.NewTester(func() {
		a.view()
		ui.Effect(func() { language = a.effectiveLanguage() })
	}, 1240, 800)
	defer tt.Close()
	defer tt.SetLocale("")
	tt.SetLocale("ja")
	a.OnLocaleChanged()
	tt.Frame()

	if got := language; got != "ja" {
		t.Fatalf("effectiveLanguage with prefs.Language=\"\" and locale ja = %q, want ja", got)
	}
	if got, want := a.setupName.Peek(), L.In("ja").SetupLibNameDefault(); got != want {
		t.Fatalf("unedited setupName = %q, want %q", got, want)
	}
	if !tt.HasText(L.In("ja").SetupTitle()) {
		t.Fatalf("setup view missing Japanese title %q", L.In("ja").SetupTitle())
	}
	if tt.HasText(`D:\Media`) || tt.HasText("/Users/you") {
		t.Fatal("setup view must not display synthetic path placeholders")
	}

	// Switching language persists prefs, bumps rev, and redraws setup copy.
	revBefore := a.rev.Peek()
	tt.SetLocale("zh-Hans")
	a.chooseLanguage("zh-Hans")
	tt.Frame()
	if a.prefs.Language != "zh-Hans" {
		t.Fatalf("prefs.Language = %q, want zh-Hans", a.prefs.Language)
	}
	if a.rev.Peek() <= revBefore {
		t.Fatal("chooseLanguage did not bump rev to trigger view update")
	}
	if got, want := a.setupName.Peek(), L.In("zh-Hans").SetupLibNameDefault(); got != want {
		t.Fatalf("setupName after switch = %q, want %q", got, want)
	}
	if !tt.HasText(L.In("zh-Hans").SetupTitle()) {
		t.Fatalf("setup view did not redraw to zh-Hans title %q", L.In("zh-Hans").SetupTitle())
	}
	if reloaded := loadPrefs(dir); reloaded.Language != "zh-Hans" {
		t.Fatalf("reloaded prefs.Language = %q, want zh-Hans", reloaded.Language)
	}

	// User-customized setup library name must not be overwritten on locale change.
	a.setupName.Set("Custom Vault")
	tt.SetLocale("en")
	a.chooseLanguage("en")
	tt.Frame()
	if got := a.setupName.Peek(); got != "Custom Vault" {
		t.Fatalf("custom setupName overwritten: got %q, want Custom Vault", got)
	}

	// Step 2 (SetupMore) rebuilds inside setup region and renders the single Import row.
	a.setupStep = 1
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SetupMoreImport()) || !tt.HasText(L.In("en").SetupMoreImportBtn()) {
		t.Fatal("SetupMore missing expected Import row after advancing setupStep")
	}

	// machineNameForOS covers darwin, linux, and windows/default.
	if machineNameForOS("darwin") != L.In("en").ThisMac() ||
		machineNameForOS("linux") != L.In("en").ThisLinux() ||
		machineNameForOS("windows") != L.In("en").ThisPC() {
		t.Fatal("machineNameForOS returned unexpected platform caption")
	}
}

func TestDisplayTitleAndPosterToneKey(t *testing.T) {
	titleCases := []struct {
		title, code, fallback, want string
	}{
		{"Summer Walk", "MOMO-104", "Fallback", "Summer Walk"},
		{"  ", "MOMO-104", "Fallback", "MOMO-104"},
		{"", "", "Fallback", "Fallback"},
		{"", "", "", ""},
	}
	for _, tc := range titleCases {
		if got := displayTitle(tc.title, tc.code, tc.fallback); got != tc.want {
			t.Errorf("displayTitle(%q, %q, %q) = %q, want %q", tc.title, tc.code, tc.fallback, got, tc.want)
		}
	}

	toneCases := []struct {
		mediaID, title, code, want string
	}{
		{"mid-1", "Summer", "MOMO-104", "mid-1"},
		{"", "Summer", "", "Summer"},
		{"", "", "MOMO-104", "MOMO-104"},
		{"", "", "LOCAL", "momo-work"},
		{"LOCAL", "local", "LOCAL", "momo-work"},
		{"", "", "", "momo-work"},
		{"LOCAL", "Distinct", "LOCAL", "Distinct"},
	}
	for _, tc := range toneCases {
		got := posterToneKey(tc.mediaID, tc.title, tc.code)
		if got == "" || got == "LOCAL" || got == "local" {
			t.Errorf("posterToneKey(%q, %q, %q) returned forbidden key %q", tc.mediaID, tc.title, tc.code, got)
		}
		if got != tc.want {
			t.Errorf("posterToneKey(%q, %q, %q) = %q, want %q", tc.mediaID, tc.title, tc.code, got, tc.want)
		}
	}
}

func TestV02IconsTokensAndWidgets(t *testing.T) {
	icons := map[string]*ui.SVG{
		"icMark": icMark, "icRewind10": icRewind10, "icForward10": icForward10,
		"icRefreshCw": icRefreshCw, "icSync": icSync, "icLaptop": icLaptop,
		"icSmartphone": icSmartphone, "icAlertTriangle": icAlertTriangle,
		"icShieldAlert": icShieldAlert, "icShieldCheck": icShieldCheck,
		"icArrowRight": icArrowRight, "icArrowUp": icArrowUp, "icArrowDown": icArrowDown,
		"icChevronDown": icChevronDown, "icCircleCheck": icCircleCheck, "icClock": icClock,
		"icFolderOpen": icFolderOpen, "icGrid": icGrid, "icGrip": icGrip,
		"icLayers": icLayers, "icLayout": icLayout, "icFileText": icFileText,
		"icLog": icLog, "icLanguage": icLanguage, "icMaximize": icMaximize, "icMinimize": icMinimize,
		"icPip": icPip, "icMore": icMore, "icPencil": icPencil, "icTag": icTag,
		"icUndo": icUndo, "icUpload": icUpload, "icVolume": icVolume, "icVolumeX": icVolumeX,
		"icWifi": icWifi, "icBookmark": icBookmark, "icBuilding": icBuilding,
		"icContrast": icContrast, "icDatabase": icDatabase, "icDock": icDock,
		"icMerge": icMerge, "icCopy": icCopy, "icSwitch": icSwitch, "icWindow": icWindow,
	}
	for name, ic := range icons {
		if ic == nil {
			t.Fatalf("%s is nil", name)
		}
		if bad := ic.Unsupported(); len(bad) > 0 {
			t.Errorf("%s has unsupported SVG elements: %v", name, bad)
		}
	}

	// Check the high-contrast dark-mode accent text colors.
	darkTh := ui.DarkTheme()
	if got := darkTh.Resolve(systemPal.accentText); got.R != 0x93 || got.G != 0xC5 || got.B != 0xFD {
		t.Fatalf("systemPal dark accentText = #%02X%02X%02X, want #93C5FD", got.R, got.G, got.B)
	}
	if got := darkTh.Resolve(peachPal.accentText); got.R != 0xFB || got.G != 0xCF || got.B != 0xE0 {
		t.Fatalf("peachPal dark accentText = #%02X%02X%02X, want #FBCFE0", got.R, got.G, got.B)
	}
	if len(posterPalettes) != 10 {
		t.Fatalf("posterPalettes len = %d, want 10", len(posterPalettes))
	}

	if lightPeach := desktopUITheme(ui.LightTheme(), false, accentPeach).Accent; lightPeach.R != 0xE2 || lightPeach.G != 0x46 || lightPeach.B != 0x6D {
		t.Fatalf("light desktop theme peach accent = #%02X%02X%02X, want #E2466D", lightPeach.R, lightPeach.G, lightPeach.B)
	}
	if darkPeach := desktopUITheme(ui.DarkTheme(), true, accentPeach).Accent; darkPeach.R != 0xF0 || darkPeach.G != 0x62 || darkPeach.B != 0x7E {
		t.Fatalf("dark desktop theme peach accent = #%02X%02X%02X, want #F0627E", darkPeach.R, darkPeach.G, darkPeach.B)
	}

	// Render shared v0.2 widgets and verify applyDesktopThemes updates context theme.
	var gotAccentDark uint32
	tt := ui.NewTester(func() {
		c := ui.Current()
		applyDesktopThemes(accentPeach)
		p := palFor(accentPeach)
		th := c.Theme()
		if th.Dark {
			gotAccentDark = uint32(th.Accent.R)<<16 | uint32(th.Accent.G)<<8 | uint32(th.Accent.B)
		}
		ui.Column().Children(func() {
			brandMark(48)
			statusPill(p, "ok", "Synced")
			statusPill(p, "warn", "Paused")
			scopeBar(p, "Library", func() {
				segControl(p, "w-seg", []segOpt{
					{key: "w-s1", label: "Off", active: true},
					{key: "w-s2", label: "Sync", count: "2"},
				})
			})
			scanBar(p, "w-scan", "Scanning Main", "Reading info", "12 / 40", 30, func() {}, func() {})
			insetList(p, false,
				func() {
					insetRow(p, func() { iconTile(p, icFolder, 28, "accent") }, "Auto-fetch", "On scan", func() {
						toggleSwitch("w-sw", true, false, func(bool) {})
					})
				},
				func() {
					insetRowBtn(p, "w-rowbtn", nil, "Import", "Peach Data", nil, func() {})
				},
			)
			modeOptionCard(p, "w-opt", true, false, "Index only", "No moves", func() {})
			emptyBox(p, icInbox, "Nothing here", "All caught up", func() {
				btn(p, btnOpts{key: "w-btn", label: "Scan", variant: btnPrimary, disabled: true})
				btnDis("w-btndis", icRefresh, "Retry", p.surface, p.text, p.border, true, nil)
			})
			stepsDots(p, 0, 2)
		})
	}, 900, 700)
	tt.SetDark(true)
	tt.Frame()
	if !tt.HasText("Scanning Main") || !tt.HasText("Auto-fetch") || !tt.HasText("Nothing here") {
		t.Fatal("shared v0.2 widgets did not render expected text")
	}
	if gotAccentDark != 0 && gotAccentDark != 0xF0627E {
		t.Fatalf("dark desktop theme peach accent = #%06X, want #F0627E", gotAccentDark)
	}
}

func TestChromeStatusPaletteIdleChurnAndCleanup(t *testing.T) {
	a, node := newTestApp(t, true)
	a.later = a.runOnMain
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	// 1. laterQuiet + checkIdleLock must not bump rev when idle lock does not trigger.
	rev0 := a.rev.Peek()
	a.laterQuiet(func() {
		if a.checkIdleLock(time.Now().UTC()) {
			a.changed()
		}
	})
	if a.rev.Peek() != rev0 {
		t.Fatalf("no-op idle lock tick bumped rev from %d to %d", rev0, a.rev.Peek())
	}

	// 2. Sidebar uses v0.2 Sync/Devices labels and shows StatusRemoteOn when enabled.
	if err := node.SetRemoteAccess(context.Background(), true, "127.0.0.1:0"); err != nil {
		t.Fatalf("SetRemoteAccess: %v", err)
	}
	a.Refresh()
	tt := ui.NewTester(a.view, 1240, 800)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()
	if !tt.HasText(L.In("en").NavSync()) || !tt.HasText(L.In("en").NavSectionDevices()) {
		t.Fatal("sidebar missing v0.2 Sync or Devices label")
	}
	if !tt.HasText(L.In("en").StatusRemoteOn()) {
		t.Fatalf("sidebar missing %q when RemoteAccessEnabled=true", L.In("en").StatusRemoteOn())
	}

	// 3. Command palette renders displayTitle fallback when Code == "".
	a.paletteOpen = true
	a.paletteWorks = []core.CatalogSummary{{MediaID: "mid-nocode", Code: "", Title: "Uncoded Home Clip"}}
	a.changed()
	tt.Frame()
	if !tt.HasText("Uncoded Home Clip") {
		t.Fatal("command palette did not render title fallback when Code is empty")
	}
	a.paletteOpen = false

	// 4. Deleting a library clears stale selected*Lib IDs on Refresh.
	a.selectedLibraryID = "lib-deleted"
	a.importTargetLibID = "lib-deleted"
	a.syncSelectedLibID = "lib-deleted"
	a.selectedFetchLib = "lib-deleted"
	a.selectedDeviceID = "peer-deleted"
	a.syncInitPeerID = "peer-deleted"
	a.peerOverview.Paired = []storage.PairedPeer{{NodeID: "peer-deleted", DisplayName: "Old"}}
	a.coverBitmaps["cached"] = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	a.Refresh()
	if a.selectedLibraryID != "" || a.importTargetLibID != "" || a.syncSelectedLibID != "" || a.selectedFetchLib != "" {
		t.Fatal("Refresh did not clear stale library selection IDs")
	}
	if a.selectedDeviceID != "" || a.syncInitPeerID != "" {
		t.Fatal("Refresh did not clear stale peer selection IDs")
	}
	if len(a.coverBitmaps) != 0 {
		t.Fatal("Refresh did not clear coverBitmaps after peer revocation")
	}

	// 5. activeScanTask / scanProgress reflects running scan tasks.
	a.tasks = []storage.TaskRecord{{TaskID: "t1", Kind: "scan", Status: "running", LibraryID: "lib1", ProgressPct: 45}}
	sp := a.scanProgress()
	if !sp.Active || sp.TaskID != "t1" || sp.ProgressPct != 45 {
		t.Fatalf("unexpected scanProgress: %+v", sp)
	}
}
