package gui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func newTestApp(t *testing.T, withData bool) (*App, *core.Node) {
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
	a.Start()
	t.Cleanup(func() { a.Stop() })
	return a, node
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
	if !tt.HasText("Official studio catalogs") || !tt.HasText("FC2 catalogs") {
		t.Fatal("Sources page missing Peach source categories")
	}
	shoot(t, tt, "w03-sources-en-light")

	// 4. Tasks page (confirm secrets/paths are redacted!)
	a.page = pageTasks
	a.changed()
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
	tt.SetLocale("en")

	a.page = pageImport
	a.importPreview = &migrate.PreviewReport{
		PeachCount:     3,
		JellyfinCount:  2,
		MatchedCount:   2,
		ConflictCount:  1,
		UnmatchedCount: 1,
		DuplicateCount: 0,
		Rows: []migrate.PreviewRow{
			{Code: "MOMO-104", PeachSummary: "Metadata + Favorite", JellyfinSummary: "Watched 68% · 118m", LocalSummary: "MOMO-104.mkv (118m)", Decision: "merge", Reason: "Merge automatically"},
			{Code: "SORA-042", PeachSummary: "Metadata + Favorite", JellyfinSummary: "Watched 50% · 120m", LocalSummary: "SORA-042_DC.mkv (134m)", Decision: "hold_edition", Reason: "Hold progress · different edition duration"},
			{Code: "KIRI-091", PeachSummary: "Metadata", JellyfinSummary: "—", LocalSummary: "Root not mapped yet", Decision: "unmapped_skip", Reason: "No matching local media file found"},
		},
	}
	a.changed()
	tt.Frame()

	if !tt.HasText("MOMO-104") || !tt.HasText("SORA-042") || !tt.HasText("Hold progress · different edition duration") {
		t.Fatal("Import page missing preview rows or timeline guard decision")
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
	tt.SetLocale("en")
	a.page = pageOptimizer
	a.changed()
	tt.Frame()

	if !tt.HasText(L.In("en").OptPipelineTitle()) || !tt.HasText("MOMO-104 · Summer Harbor Walk") || !tt.HasText(L.In("en").OptRestore()) {
		t.Fatal("Optimizer page missing pipeline card or recovery-area original entry")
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
	tt.SetLocale("en")

	// 1. Settings -> Privacy & Security view.
	if err := a.prefs.Lock.SetPIN("135790"); err != nil {
		t.Fatal(err)
	}
	a.settingsOpen = true
	a.settingsTab = 1
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsAppLock()) || !tt.HasText(L.In("en").SettingsSafeUpgrade()) {
		t.Fatal("Settings Privacy view missing App Lock or Safe Upgrade badge")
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
	tt.SetLocale("en")
	a.settingsOpen = true

	// 1. General tab: appearance, background/tray, playback defaults.
	a.settingsTab = settingsTabGeneral
	a.changed()
	tt.Frame()
	for _, want := range []string{
		L.In("en").SettingsSecAppearance(),
		L.In("en").SettingsSecBackground(),
		L.In("en").SettingsSecPlayback(),
		L.In("en").SettingsCloseWindow(),
		L.In("en").SettingsDefaultPlayer(),
		L.In("en").SettingsSourcePolicy(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Settings General missing %q", want)
		}
	}
	shoot(t, tt, "settings-general-en")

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
		L.In("en").SettingsSafeUpgrade(),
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
	if !tt.HasText(L.In("en").SettingsCheckUpdates()) || !tt.HasText(L.In("en").SettingsExportDiag()) {
		t.Fatal("Settings Updates tab missing update or diagnostics controls")
	}
	shoot(t, tt, "settings-updates-en")

	// 6. Live search inside Settings filters across sections.
	a.settingsSearch.Set("redacted")
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsNotifRedacted()) {
		t.Fatal("Settings search for 'redacted' did not surface Notifications section")
	}
	a.settingsSearch.Set("")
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
	if !tt.HasText(L.In("en").OptEncoderUnavailable()) || !tt.HasText("libsvtav1") {
		t.Fatal("Optimizer probe card missing clean Available/Unavailable status")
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
