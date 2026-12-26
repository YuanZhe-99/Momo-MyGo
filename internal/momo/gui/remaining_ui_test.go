package gui

import (
	"context"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/platform"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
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
	if err := node.SetFetchCredential(ctx, "stashdb", "test-token"); err != nil {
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

	// Sync page renders local library snapshot card with library picker (2 libs) and no personal-data toggle.
	a.settingsOpen = false
	a.page = pageBackup
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncLocalSnapshotTitle()) || !tt.HasText(L.In("en").SyncLocalSnapshotExport()) {
		t.Fatal("Sync page missing local library snapshot export/import card")
	}
	if !tt.HasText("Archive Lib") {
		t.Fatal("Sync local snapshot card missing library selector")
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
	if !tt.HasText(L.In("en").OptRemoteWorkersTitle()) || !tt.HasText("Studio-GPU") || !tt.HasText("NVENC AV1") {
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

func TestSyncEmptyStateAndPausedWarningsAndRefresh(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, true)
	libs, err := node.ListLibraries(ctx)
	if err != nil || len(libs) == 0 {
		t.Fatalf("ListLibraries: %v (len=%d)", err, len(libs))
	}
	lib := libs[0]

	tt := ui.NewTester(a.view, 1280, 840)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. Calm empty state with 0 paired devices disables Sync now and keeps snapshot card.
	a.page = pageBackup
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncEmptyTitle()) || !tt.HasText(L.In("en").SyncEmptyBtn()) {
		t.Fatal("Sync empty state missing title or connect button")
	}
	if info, ok := tt.AccessNamed(L.In("en").SyncNowBtn()); !ok || !info.Disabled {
		t.Fatalf("Sync now must be disabled with 0 peers, got ok=%v disabled=%v", ok, info.Disabled)
	}
	if !tt.HasText(L.In("en").SyncLocalSnapshotTitle()) {
		t.Fatal("Sync empty state must keep local library snapshot card below it")
	}
	for _, banned := range []string{"Backup is not mirroring", "SHA-256", "AES-256", "op-log", ".momo-archive"} {
		if tt.HasText(banned) {
			t.Fatalf("Sync page leaked banned jargon %q", banned)
		}
	}

	// 2. Refresh() populates a.syncWarnings from a persisted paused guard without raw paths.
	secretRoot := `C:\Users\private\secret-drive`
	if err := node.Store().UpsertSyncLibraryGuard(ctx, storage.SyncLibraryGuard{
		LibraryID:   lib.LibraryID,
		LibraryName: lib.Name,
		Paused:      true,
		Reason:      storage.GuardReasonRootMissing,
		Detail:      secretRoot,
		TrippedAt:   time.Now().UTC(),
		GuardRev:    1,
	}); err != nil {
		t.Fatalf("UpsertSyncLibraryGuard: %v", err)
	}
	a.Refresh()
	if len(a.syncWarnings) != 1 {
		t.Fatalf("expected 1 syncWarning after Refresh(), got %d (%+v)", len(a.syncWarnings), a.syncWarnings)
	}
	w := a.syncWarnings[0]
	if w.Kind != storage.GuardReasonRootMissing || w.LibraryID != string(lib.LibraryID) {
		t.Fatalf("unexpected syncWarning: %+v", w)
	}
	if w.Message == secretRoot || w.Message != L.In("en").SyncReasonRootMissing() {
		t.Fatalf("syncWarning message leaked or mismatched: %q", w.Message)
	}
	tt.Frame()
	if !tt.HasText(L.In("en").SyncPauseWarnTitle(lib.Name)) || !tt.HasText(L.In("en").SyncReasonRootMissing()) || !tt.HasText(L.In("en").SyncResumeBtn()) {
		t.Fatal("Sync page missing root_missing paused-warning banner or Resume button")
	}
	if tt.HasText(secretRoot) {
		t.Fatal("Sync warning leaked raw detail path")
	}

	// 3. mass_delete_guard shows expected/missing counts and explicit confirm button.
	if err := node.Store().UpsertSyncLibraryGuard(ctx, storage.SyncLibraryGuard{
		LibraryID:       lib.LibraryID,
		LibraryName:     lib.Name,
		Paused:          true,
		Reason:          storage.GuardReasonMassDeleteGuard,
		ExpectedFiles:   10,
		ObservedMissing: 6,
		TrippedAt:       time.Now().UTC(),
		GuardRev:        2,
	}); err != nil {
		t.Fatalf("UpsertSyncLibraryGuard mass_delete: %v", err)
	}
	a.Refresh()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncReasonMassDeleteGuard(10, 6)) || !tt.HasText(L.In("en").SyncConfirmMassDelete()) {
		t.Fatal("Sync page missing mass_delete_guard count message or confirm button")
	}

	// 4. library_removed surviving guard renders Rebind & Keep unlinked even for a removed library ID.
	remID := identity.NewLibraryID()
	if err := node.Store().UpsertSyncLibraryGuard(ctx, storage.SyncLibraryGuard{
		LibraryID:   remID,
		LibraryName: "Removed Archive",
		Paused:      true,
		Reason:      storage.GuardReasonLibraryRemoved,
		TrippedAt:   time.Now().UTC(),
		GuardRev:    1,
	}); err != nil {
		t.Fatalf("UpsertSyncLibraryGuard library_removed: %v", err)
	}
	a.Refresh()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncPauseWarnTitle("Removed Archive")) ||
		!tt.HasText(L.In("en").SyncRebindResumeBtn()) ||
		!tt.HasText(L.In("en").SyncKeepUnlinkedBtn()) {
		t.Fatal("Sync page missing library_removed warning actions")
	}
}

func TestSyncMatrixAndInitialSyncStrategyModal(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, true)
	libs, _ := node.ListLibraries(ctx)
	lib := libs[0]

	pcID := identity.NewNodeID()
	phoneID := identity.NewNodeID()
	a.peerOverview = core.PeerOverview{
		RemoteAccessEnabled: true,
		Paired: []storage.PairedPeer{
			{NodeID: pcID, DisplayName: "Studio-PC", Platform: "windows/amd64", DeviceKind: storage.DeviceKindDesktop, Online: true},
			{NodeID: phoneID, DisplayName: "Pixel Fold", Platform: "android/arm64", DeviceKind: storage.DeviceKindMobile, Online: true},
		},
		Permissions: map[identity.NodeID][]storage.PeerLibraryPermission{
			pcID: {{NodeID: pcID, LibraryID: lib.LibraryID, SyncMode: storage.SyncModeSync, CanSync: true}},
		},
	}
	a.applySyncSnapshot(nil, []storage.SyncPeerLibraryState{
		{NodeID: pcID, LibraryID: lib.LibraryID, State: storage.SyncStateAwaitingInitialPlan},
	}, nil, nil)
	a.syncSelectedLibID = string(lib.LibraryID)
	a.page = pageBackup

	tt := ui.NewTester(a.view, 1280, 900)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()

	for _, want := range []string{
		"Studio-PC", "Pixel Fold",
		L.In("en").PlatformWindows(), L.In("en").PlatformAndroid(),
		L.In("en").SyncModeStream(), L.In("en").SyncModeSync(),
		L.In("en").SyncPhoneHint(),
		L.In("en").SyncInitReviewPlanBtn(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Sync matrix missing %q", want)
		}
	}
	// The only "Off" control on Sync is the recovery-retention selector (never in the library sync matrix).
	offButtons := 0
	for _, info := range tt.AccessAll() {
		if info.Name == L.In("en").SyncModeOff() && info.Bounds.W > 0 {
			offButtons++
		}
	}
	if offButtons != 1 {
		t.Fatalf("expected only 1 'Off' button (recovery retention) on Sync page, got %d", offButtons)
	}

	// A newly delivered request is visible on the recipient and requires a
	// local library choice before the accept action can run.
	st := a.getSyncState()
	st.mu.Lock()
	st.requests = []storage.SyncLibraryRequest{{
		RequestID:         "request-1",
		PeerNodeID:        pcID,
		SourceNodeID:      pcID,
		SourceLibraryID:   identity.NewLibraryID(),
		SourceLibraryName: "Remote Movies",
		Direction:         storage.SyncRequestDirectionIncoming,
		Status:            storage.SyncRequestStatusPending,
	}}
	st.mu.Unlock()
	a.changed()
	tt.Frame()
	for _, want := range []string{
		L.In("en").SyncRequestSectionTitle(),
		L.In("en").SyncRequestIncomingTitle("Studio-PC"),
		L.In("en").SyncRequestChooseLibrary(),
		L.In("en").SyncRequestAccept(),
		L.In("en").SyncRequestDecline(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Sync request card missing %q", want)
		}
	}

	// Open #22/#23 initial-sync strategy modal with a computed plan preview.
	st.mu.Lock()
	st.initLibID = lib.LibraryID
	st.initPlan = &peersync.InitialSyncPlan{
		PlanID:                      "plan-1",
		LibraryID:                   lib.LibraryID,
		PeerNodeID:                  pcID,
		Mode:                        initialModeMerge,
		EncodeDiffPolicy:            storage.EncodeDiffRetainLocal,
		IdenticalCount:              12,
		LocalRenameCount:            2,
		RemoteRenameCount:           1,
		SendCount:                   3,
		SendBytes:                   3 << 30,
		RecvCount:                   4,
		RecvBytes:                   2 << 30,
		AlternateEncodeCount:        5,
		RecoveryLocalCount:          1,
		RecoveryLocalBytes:          512 << 20,
		RecoveryRemoteCount:         2,
		RecoveryRemoteBytes:         1 << 30,
		RecoveryLocalRetentionDays:  14,
		RecoveryRemoteRetentionDays: 14,
		ConflictCount:               1,
	}
	st.mu.Unlock()
	a.syncInitPeerID = string(pcID)
	a.syncInitMode = initialModeMerge
	a.syncInitEncodePolicy = storage.EncodeDiffRetainLocal
	a.syncInitModalOpen = true
	a.changed()
	tt.Frame()

	localName := a.machineName()
	for _, want := range []string{
		L.In("en").SyncInitTitle(),
		L.In("en").SyncInitMergeTitle(),
		L.In("en").SyncInitBaselineLocalTitle(localName),
		L.In("en").SyncInitBaselineRemoteTitle("Studio-PC"),
		L.In("en").SyncEncodeKeepEach(),
		L.In("en").SyncEncodePreferAV1(),
		L.In("en").SyncEncodePreferLocal(),
		L.In("en").SyncEncodePreferRemote(),
		L.In("en").SyncEncodeKeepBoth(),
		L.In("en").SyncInitAltEncode(),
		L.In("en").SyncInitCountSize(12, fmtBytes(0)),
		L.In("en").SyncInitCountSize(3, fmtBytes(3<<30)),
		L.In("en").SyncInitCountSize(4, fmtBytes(2<<30)),
		L.In("en").SyncInitRecoveryNote(14),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Initial-sync modal missing %q", want)
		}
	}
	if info, ok := tt.AccessNamed(L.In("en").SyncInitStartBtn()); !ok || info.Disabled {
		t.Fatalf("Start sync button should be enabled with valid plan, got ok=%v disabled=%v", ok, info.Disabled)
	}

	// Stale plan displays warning banner and disables Start sync.
	st.mu.Lock()
	st.initStale = true
	st.mu.Unlock()
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SyncInitPlanStale()) || !tt.HasText(L.In("en").SyncInitRefreshPlanBtn()) {
		t.Fatal("Stale initial-sync plan missing stale warning or refresh button")
	}
	if info, ok := tt.AccessNamed(L.In("en").SyncInitStartBtn()); !ok || !info.Disabled {
		t.Fatalf("Start sync button must be disabled when plan is stale, got ok=%v disabled=%v", ok, info.Disabled)
	}
}

func TestDevicesMirrorMatrixLocalizedPlatformAndNoBuildQRMutation(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node, drain := testAppWithDispatch(t, true, true)
	libs, _ := node.ListLibraries(ctx)
	lib := libs[0]

	tt := ui.NewTester(a.view, 1280, 840)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. 0 peers disables Sync now on Devices page.
	a.page = pageNodes
	a.changed()
	tt.Frame()
	if info, ok := tt.AccessNamed(L.In("en").SyncNowBtn()); !ok || !info.Disabled {
		t.Fatalf("Devices Sync now must be disabled with 0 peers, got ok=%v disabled=%v", ok, info.Disabled)
	}

	// 2. Pair modal MUST NOT mutate a.pairQRBmp or a.pairQRURI during Build.
	a.peerOverview.RemoteAccessEnabled = true
	if err := node.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, err := node.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a.pairInvite = &inv
	a.pairQRBmp = nil
	a.pairQRURI = ""
	a.pairTab = 0
	a.pairOpen = true
	a.changed()
	tt.Frame()
	if a.pairQRBmp != nil || a.pairQRURI != "" {
		t.Fatalf("pairShowQRTab mutated QR state during Build: bmp=%v uri=%q", a.pairQRBmp != nil, a.pairQRURI)
	}
	// Precomputing via openPairDialog populates QR outside Build.
	a.openPairDialog()
	drain()
	if a.pairQRBmp == nil || a.pairQRURI != a.pairInvite.URI {
		t.Fatal("openPairDialog did not precompute pairQRBmp")
	}
	node.PeerServer().InvalidateInvite()
	a.openPairDialog()
	drain()
	if !a.currentInvite() || a.pairInvite.ExpiresAt.Equal(inv.ExpiresAt) || a.pairQRURI != a.pairInvite.URI {
		t.Fatal("reopened an obsolete QR code")
	}
	a.pairOpen = false

	// 3. Mirror matrix, localized platforms, and #21 paused warning pill.
	pcID := identity.NewNodeID()
	a.peerOverview.Paired = []storage.PairedPeer{
		{NodeID: pcID, DisplayName: "Workstation", Platform: "linux/amd64", DeviceKind: storage.DeviceKindDesktop, Online: true, LastRTTMs: 4},
	}
	a.peerOverview.Permissions = map[identity.NodeID][]storage.PeerLibraryPermission{
		pcID: {{NodeID: pcID, LibraryID: lib.LibraryID, SyncMode: storage.SyncModeSync, CanSync: true, CanAV1: true}},
	}
	a.selectedDeviceID = pcID
	a.syncWarnings = []mediagui.SyncWarning{{ID: "peer:1", LibraryID: string(lib.LibraryID), PeerID: string(pcID), Kind: storage.GuardReasonRootMissing}}
	a.applySyncSnapshot(nil, []storage.SyncPeerLibraryState{
		{NodeID: pcID, LibraryID: lib.LibraryID, State: storage.SyncStatePausedWarning},
	}, nil, nil)
	a.changed()
	tt.Frame()
	for _, want := range []string{
		"Workstation",
		L.In("en").PlatformLinux(),
		L.In("en").ActionRemove(),
		L.In("en").DevicesAutoAccessSummary(),
		L.In("en").SyncStatePausedWarning(),
		L.In("en").SyncModeStream(), L.In("en").SyncModeSync(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Devices page missing %q", want)
		}
	}
	for _, hidden := range []string{
		L.In("en").SyncModeOff(),
		L.In("en").OptHelperLabel(),
		L.In("en").DlGrant(),
		L.In("en").NodesPermUserdata(),
	} {
		if tt.HasText(hidden) {
			t.Fatalf("Devices page should not render removed toggle/option %q", hidden)
		}
	}
	if tt.HasText("linux/amd64") {
		t.Fatal("Devices page leaked raw platform linux/amd64")
	}
}

func TestSettingsSearchNoDuplicateKeysIdleLockAndLibraryCRUD(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, true)
	libs, _ := node.ListLibraries(ctx)
	lib := libs[0]

	tt := ui.NewTester(a.view, 1280, 840)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. Broad search matching General+Playback and Privacy+Updates produces zero duplicate keys/panics.
	a.settingsOpen = true
	for _, q := range []string{"a", "e", "p", "update", "play", "hide"} {
		a.settingsSearch.Set(q)
		a.changed()
		tt.Frame()
	}
	a.settingsSearch.Set("")

	// 2. Idle lock options are 1 min / 5 min / 15 min / Never (not 5m/15m/30m).
	a.settingsTab = settingsTabPrivacy
	a.changed()
	tt.Frame()
	for _, want := range []string{
		L.In("en").IdleLock1Min(), L.In("en").IdleLock5Min(),
		L.In("en").IdleLock15Min(), L.In("en").IdleLockNever(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Settings Privacy missing idle lock option %q", want)
		}
	}
	for _, old := range []string{"5m", "15m", "30m"} {
		if tt.HasExactText(old) {
			t.Fatalf("Settings Privacy still renders legacy idle lock label %q", old)
		}
	}

	// 3. Updates button disabled when updateBusy; DB filenames hidden until Diagnostics is opened.
	a.diagBundle = &core.DiagnosticsBundle{
		DatabaseBytes: map[string]int64{"catalog.db": 1024, "media.db": 2048, "userdata.db": 512},
	}
	a.settingsTab = settingsTabUpdates
	a.updateBusy = true
	a.changed()
	tt.Frame()
	if info, ok := tt.AccessNamed(L.In("en").SettingsCheckUpdates()); !ok || !info.Disabled {
		t.Fatalf("st-check-upd must be disabled while updateBusy, got ok=%v disabled=%v", ok, info.Disabled)
	}
	if tt.HasText("catalog.db") {
		t.Fatal("DB filenames must stay hidden inside collapsed Diagnostics disclosure")
	}
	if err := tt.Click(L.In("en").ActionShowDetails()); err != nil {
		t.Fatalf("Click Diagnostics Show details: %v", err)
	}
	tt.Frame()
	if !tt.HasText("catalog.db") {
		t.Fatal("DB filenames missing after expanding Diagnostics disclosure")
	}

	// 4. Library CRUD: inline delete confirmation and rename.
	a.settingsTab = settingsTabLibraries
	a.changed()
	tt.Frame()
	if err := tt.Click(L.In("en").BackupDeleteRule()); err != nil {
		t.Fatalf("Click library Delete: %v", err)
	}
	tt.Frame()
	if !tt.HasText(L.In("en").SyncReasonLibraryRemoved()) {
		t.Fatal("Library delete confirmation warning missing")
	}
	a.renameLibrary(lib.LibraryID, "Renamed Local")
	updated, err := node.ListLibraries(ctx)
	if err != nil || len(updated) != 1 || updated[0].Name != "Renamed Local" {
		t.Fatalf("renameLibrary did not persist: libs=%+v err=%v", updated, err)
	}
}
