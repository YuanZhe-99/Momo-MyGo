package gui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/platform"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestRemainingViewsAndHonestCredentialStatus(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, true)
	if _, err := node.CreateLibrary(ctx, core.CreateLibraryInput{
		Name:  "Archive Lib",
		Roots: []string{t.TempDir()},
		Mode:  "index_only",
	}); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if libs, err := node.ListLibraries(ctx); err == nil {
		a.libraries = libs
		a.bkLibID = libs[0].LibraryID
	}
	if provs, err := node.ListFetchProviders(ctx); err == nil {
		a.fetchProviders = provs
	}
	// Set a memory-only credential before attaching SecretStore so OS keychain is untouched.
	if err := node.SetFetchCredential(ctx, "western", "test-token"); err != nil {
		t.Fatalf("SetFetchCredential: %v", err)
	}

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")

	// Attaching a SecretStore transitions Privacy badge to Encrypted without touching OS keychain.
	ss := platform.NewSecretStore("com.yuanzhe.momomygo.test")
	node.SetSecretStore(&ss)
	a.settingsOpen = true
	a.settingsTab = settingsTabPrivacy
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsCredEncrypted()) {
		t.Fatal("expected Encrypted badge when OS SecretStore is attached")
	}

	// Updates tab renders 3-DB snapshot export/import & list header.
	a.settingsTab = settingsTabUpdates
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsSnapListTitle()) || !tt.HasText(L.In("en").SettingsSnapExport()) {
		t.Fatal("Settings Updates tab missing local snapshot export/list controls")
	}
	shoot(t, tt, "refined-settings-updates")

	// Settings search matches snapshot controls.
	a.settingsSearch.Set("snapshot")
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsSnapListTitle()) {
		t.Fatal("Settings search for 'snapshot' did not return Updates snapshot section")
	}
	a.settingsSearch.Set("")

	// Backup page renders local library archive card with library picker (2 libs) & userdata toggle.
	a.settingsOpen = false
	a.page = pageBackup
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").BackupLocalArchiveTitle()) || !tt.HasText(L.In("en").BackupExportDB()) {
		t.Fatal("Backup page missing local library archive export/import card")
	}
	if !tt.HasText("Archive Lib") || !tt.HasText(L.In("en").BackupIncludeUserdata()) {
		t.Fatal("Backup local archive card missing library selector or include-userdata toggle")
	}
	shoot(t, tt, "refined-backup")

	// Optimizer page renders resource guards, purge expired button, and probed remote workers.
	a.optWorkersProbed = true
	a.optRemoteWorkers = []core.RemoteWorkerCap{{
		Peer:   storage.PairedPeer{NodeID: identity.NewNodeID(), DisplayName: "Studio-GPU"},
		Report: optimizer.ProbeReport{Preferred: "av1_nvenc"},
	}}
	a.page = pageOptimizer
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").OptOnlyOnAC()) || !tt.HasText(L.In("en").OptPurgeExpired()) {
		t.Fatal("Optimizer page missing resource guards or purge expired button")
	}
	if !tt.HasText(L.In("en").OptRemoteWorkersTitle()) || !tt.HasText("Studio-GPU") || !tt.HasText("av1_nvenc") {
		t.Fatal("Optimizer page missing online remote AV1 worker entry")
	}
	shoot(t, tt, "refined-optimizer")

	// Sources page renders credential badge, custom JSON catalog API form & field priority card.
	a.page = pageSources
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").FetchCustomAddTitle()) || !tt.HasText(L.In("en").FetchFieldPriority()) {
		t.Fatal("Sources page missing custom API or field priority card")
	}
	if !tt.HasText(L.In("en").FetchKeyBadge()) {
		t.Fatal("Sources page missing saved credential badge for configured provider")
	}
	shoot(t, tt, "refined-sources")
}

func TestWorkDetailTargetedFetchEditionScopingAndReset(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, node := newTestApp(t, true)
	if provs, err := node.ListFetchProviders(context.Background()); err == nil {
		a.fetchProviders = provs
	}

	mid := identity.NewLocalMediaID()
	ed1 := identity.NewEditionID()
	ed2 := identity.NewEditionID()
	a.selectedWork = mid
	a.selectedEd = ed1
	a.workDetail = &core.WorkDetail{
		Work: identity.Work{
			MediaID:     mid,
			Namespace:   "std",
			Code:        "MOMO-204",
			Title:       "Harbor Morning",
			ReleaseDate: "2026-05-01",
			Synopsis:    "Synthetic harbor documentary sample.",
		},
		Relations: storage.WorkRelations{
			StudioName: "Kaze Pictures",
			Performers: []storage.EntitySummary{{ID: "p1", Name: "Aoi Tanaka"}},
			Tags:       []storage.EntitySummary{{ID: "t1", Name: "Documentary"}},
		},
		LockedFields: []string{"title"},
		Editions: []core.EditionDetail{
			{
				Edition:  identity.Edition{EditionID: ed1, MediaID: mid, Label: "Original", DurationMs: 90_000},
				Progress: storage.EditionProgress{EditionID: ed1, PositionMs: 30_000},
			},
			{
				Edition: identity.Edition{EditionID: ed2, MediaID: mid, Label: "Bonus Clip", DurationMs: 45_000},
			},
		},
	}
	a.workDetailSources = []resolver.Candidate{
		{NodeID: identity.NewNodeID(), NodeName: "Node-A", EditionID: ed1, IsLocal: true, Mode: resolver.ModeDirectPlay, VideoCodec: "av1", Width: 1920, Height: 1080},
	}
	a.page = pageWorkDetail

	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")
	tt.Frame()

	// Edition 1 is playable and shows formatted sub-hour durations (1:30, 0:30 / 1:30) and performer initials (AT).
	if !tt.HasText("AT") {
		t.Fatal("WorkDetail missing performer avatar initials badge")
	}
	if !tt.HasText("01:30") && !tt.HasText("1:30") {
		t.Fatalf("WorkDetail expected formatted edition duration 1:30, got texts=%v", tt.Texts())
	}

	// Open targeted Fetch drawer and verify field refresh & single-provider retry controls.
	if err := tt.Click(L.In("en").WorkFetchOptions()); err != nil {
		t.Fatalf("Click WorkFetchOptions: %v", err)
	}
	tt.Frame()
	if !tt.HasText(L.In("en").WorkFetchByField()) || !tt.HasText(L.In("en").WorkRetryProvider()) || !tt.HasText(L.In("en").WorkCover()) {
		t.Fatal("WorkDetail targeted fetch drawer missing expected controls")
	}
	shoot(t, tt, "refined-workdetail-fetch")

	// Switching to Edition 2 (no sources) must mark it offline rather than reusing Edition 1's source.
	a.selectedEd = ed2
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").BadgeOffline()) {
		t.Fatal("expected Edition 2 without sources to show Offline badge")
	}
	if tt.HasText("Node-A") {
		t.Fatal("expected Edition 2 to hide Edition 1 playback source Node-A")
	}

	// Opening another work clears transient WorkDetail drawer & notice state.
	a.workDetailListPicker = true
	a.workDetailNotice = "stale"
	a.openWork(identity.NewLocalMediaID())
	if a.workDetailFetchOpen || a.workDetailListPicker || a.workDetailNotice != "" {
		t.Fatalf("openWork did not reset transient state: fetch=%v list=%v notice=%q", a.workDetailFetchOpen, a.workDetailListPicker, a.workDetailNotice)
	}

	// Verify relativeTimeLabel respects active locale.
	if got := relativeTimeLabel(time.Now().Add(-5 * time.Minute)); got != L.In("en").TimeMinutesAgo("5") {
		t.Fatalf("relativeTimeLabel(en) = %q, want %q", got, L.In("en").TimeMinutesAgo("5"))
	}
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	tt.SetLocale("zh-Hans")
	if got := relativeTimeLabel(time.Now().Add(-5 * time.Minute)); got != L.In("zh-Hans").TimeMinutesAgo("5") {
		t.Fatalf("relativeTimeLabel(zh-Hans) = %q, want %q", got, L.In("zh-Hans").TimeMinutesAgo("5"))
	}
}
