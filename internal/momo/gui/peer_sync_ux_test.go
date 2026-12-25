package gui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func seedPairedPeerForUI(t *testing.T, node *core.Node, name, addr, platform, kind string) storage.PairedPeer {
	t.Helper()
	ctx := context.Background()
	nid := identity.NewNodeID()
	sum := sha256.Sum256([]byte(string(nid)))
	rec := storage.PairedPeer{
		NodeID:      nid,
		DisplayName: name,
		Address:     addr,
		Addresses:   []string{addr},
		CertSHA256:  hex.EncodeToString(sum[:]),
		Platform:    platform,
		DeviceKind:  kind,
		Online:      true,
		LastRTTMs:   18,
	}
	if err := node.Store().UpsertPairedPeer(ctx, rec); err != nil {
		t.Fatalf("UpsertPairedPeer(%s): %v", name, err)
	}
	return rec
}

func TestRemovePeerTieredModalAndDowngradeFlow(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "zh-Hans"
	a.prefs.SkippedSetup = true

	lib1, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "主媒体库", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	lib2, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "纪录片归档", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}

	syncedPeer := seedPairedPeerForUI(t, node, "Mac mini (2024)", "192.168.156.62:42891", "darwin/arm64", storage.DeviceKindDesktop)
	streamPeer := seedPairedPeerForUI(t, node, "Pixel Fold", "192.168.1.99:42891", "android/arm64", storage.DeviceKindMobile)

	if _, err := node.Store().SetPeerLibrarySyncMode(ctx, syncedPeer.NodeID, lib1.LibraryID, storage.SyncModeSync, identity.NewLibraryID(), "grp-1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := node.Store().SetPeerLibrarySyncMode(ctx, syncedPeer.NodeID, lib2.LibraryID, storage.SyncModeSync, identity.NewLibraryID(), "grp-2", true); err != nil {
		t.Fatal(err)
	}

	a.page = pageNodes
	a.selectedDeviceID = syncedPeer.NodeID
	a.Refresh()

	tt := ui.NewTester(a.view, 1280, 900)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	// 1. Open Remove modal for synced desktop peer -> must NOT remove immediately;
	// must list both synced libraries, offer "Switch all to Stream only", and keep
	// the danger confirm button disabled until checked.
	a.openRemovePeerModal(syncedPeer.NodeID)
	tt.Frame()
	for _, want := range []string{
		zh.NodesRemoveTitle("Mac mini (2024)"),
		zh.NodesRemoveAffectedTitle(2),
		"主媒体库",
		"纪录片归档",
		zh.NodesRemoveDowngradeBtn(),
		zh.NodesRemoveConfirmBtnDanger(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("synced remove modal missing %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "remove-synced-peer-modal")

	// Clicking confirm while unchecked must be ignored (disabled).
	_ = tt.Click(zh.NodesRemoveConfirmBtnDanger())
	tt.Frame()
	if _, err := node.Store().GetPairedPeer(ctx, syncedPeer.NodeID); err != nil {
		t.Fatalf("peer must NOT be removed before checkbox confirmation: %v", err)
	}

	// 2. Click "Switch all to Stream only (keep paired)" -> downgrades both
	// libraries, keeps device paired, closes modal, shows notice.
	mustClick(t, tt, zh.NodesRemoveDowngradeBtn())
	tt.Frame()
	tt.Frame()
	if a.removePeerOpen() {
		t.Fatal("expected remove modal closed after switching all to Stream")
	}
	if _, err := node.Store().GetPairedPeer(ctx, syncedPeer.NodeID); err != nil {
		t.Fatalf("expected peer still paired after Stream downgrade: %v", err)
	}
	for _, lid := range []identity.LibraryID{lib1.LibraryID, lib2.LibraryID} {
		perm, err := node.Store().GetPeerLibraryPermission(ctx, syncedPeer.NodeID, lid)
		if err != nil || perm.SyncMode != storage.SyncModeStream {
			t.Fatalf("expected library %s downgraded to Stream, got %+v err=%v", lid, perm, err)
		}
	}
	if !strings.Contains(a.backupNotice, zh.NodesRemoveDowngradeDone(2, "Mac mini (2024)")) {
		t.Fatalf("expected downgrade success notice, got %q", a.backupNotice)
	}

	// 3. Re-enable Sync on one library, reopen modal, check acknowledgement box,
	// and confirm permanent removal.
	if _, err := node.Store().SetPeerLibrarySyncMode(ctx, syncedPeer.NodeID, lib1.LibraryID, storage.SyncModeSync, identity.NewLibraryID(), "grp-1", true); err != nil {
		t.Fatal(err)
	}
	a.Refresh()
	a.openRemovePeerModal(syncedPeer.NodeID)
	tt.Frame()

	mustClick(t, tt, zh.NodesRemoveConfirmCheck(1, "Mac mini (2024)"))
	tt.Frame()
	mustClick(t, tt, zh.NodesRemoveConfirmBtnDanger())
	tt.Frame()
	tt.Frame()
	if _, err := node.Store().GetPairedPeer(ctx, syncedPeer.NodeID); err == nil {
		t.Fatal("expected synced peer removed after explicit checkbox + confirm")
	}
	if a.backupNotice != zh.NodesRemovedNotice("Mac mini (2024)") {
		t.Fatalf("expected removed notice, got %q", a.backupNotice)
	}

	// 4. Stream-only mobile peer opens simple confirmation modal (no checkbox).
	a.openRemovePeerModal(streamPeer.NodeID)
	tt.Frame()
	if !tt.HasText(zh.NodesRemoveSubtitleSimple("Pixel Fold")) {
		t.Fatalf("expected simple confirmation subtitle for mobile peer; texts=%v", tt.Texts())
	}
	mustClick(t, tt, zh.NodesRemoveConfirmBtn())
	tt.Frame()
	tt.Frame()
	if _, err := node.Store().GetPairedPeer(ctx, streamPeer.NodeID); err == nil {
		t.Fatal("expected mobile peer removed after modal confirm")
	}
}

func TestSyncDowngradeConfirmErrorClearOrphanGuardAndRateValidation(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "en"
	a.prefs.SkippedSetup = true

	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Studio Vault", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	pr := seedPairedPeerForUI(t, node, "Studio-PC", "192.168.1.50:42891", "windows/amd64", storage.DeviceKindDesktop)
	remoteLibID := identity.NewLibraryID()
	if _, err := node.Store().SetPeerLibrarySyncMode(ctx, pr.NodeID, lib.LibraryID, storage.SyncModeSync, remoteLibID, "grp-err", true); err != nil {
		t.Fatal(err)
	}
	if err := node.Store().UpsertSyncPeerLibraryState(ctx, storage.SyncPeerLibraryState{
		NodeID:           pr.NodeID,
		LibraryID:        lib.LibraryID,
		RemoteLibraryID:  remoteLibID,
		State:            storage.SyncStateError,
		InitialDedupDone: true,
		LastError:        "connection reset by peer",
		LastSyncAt:       time.Now().UTC().Add(-5 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	a.page = pageBackup
	a.syncSelectedLibID = string(lib.LibraryID)
	a.Refresh()

	tt := ui.NewTester(a.view, 1280, 920)
	defer tt.Close()
	tt.SetLocale("en")
	tt.SetDark(true)
	tt.Frame()

	// 1. Error row shows inline Retry and Clear error actions.
	for _, want := range []string{"connection reset by peer", en.ActionRetry(), en.SyncErrorClearBtn()} {
		if !tt.HasText(want) {
			t.Fatalf("Sync error row missing %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "sync-error-clear-row")

	// Click Clear error -> resets state to Idle and shows cleared notice.
	mustClick(t, tt, en.SyncErrorClearBtn())
	tt.Frame()
	tt.Frame()
	st, _, err := node.Store().GetSyncPeerLibraryState(ctx, pr.NodeID, lib.LibraryID)
	if err != nil || st.State != storage.SyncStateIdle || st.LastError != "" {
		t.Fatalf("expected SyncStateIdle with empty LastError after Clear error, got %+v err=%v", st, err)
	}
	if a.backupNotice != en.SyncErrorClearedNotice("Studio-PC") {
		t.Fatalf("expected error cleared notice, got %q", a.backupNotice)
	}

	// 2. Clicking Stream on a synced row opens downgrade confirmation modal.
	mustClick(t, tt, en.SyncModeStream())
	tt.Frame()
	if !tt.HasText(en.SyncDowngradeConfirmTitle("Studio Vault")) {
		t.Fatalf("expected downgrade confirmation modal; texts=%v", tt.Texts())
	}
	mustClick(t, tt, en.SyncDowngradeConfirmBtn())
	tt.Frame()
	tt.Frame()
	perm, err := node.Store().GetPeerLibraryPermission(ctx, pr.NodeID, lib.LibraryID)
	if err != nil || perm.SyncMode != storage.SyncModeStream {
		t.Fatalf("expected library downgraded to Stream after confirm, got %+v err=%v", perm, err)
	}
	if a.backupNotice != en.SyncDowngradedNotice("Studio Vault", "Studio-PC") {
		t.Fatalf("expected downgraded notice, got %q", a.backupNotice)
	}

	// 3. Orphaned local guard (0 peer bindings) shows Dismiss warning button and clears cleanly.
	if err := node.Store().UpsertSyncLibraryGuard(ctx, storage.SyncLibraryGuard{
		LibraryID:   lib.LibraryID,
		LibraryName: lib.Name,
		Paused:      true,
		Reason:      storage.GuardReasonRootMissing,
		TrippedAt:   time.Now().UTC(),
		GuardRev:    1,
	}); err != nil {
		t.Fatal(err)
	}
	a.Refresh()
	tt.Frame()
	if !tt.HasText(en.SyncGuardDismissBtn()) {
		t.Fatalf("expected Dismiss warning button on orphaned guard; texts=%v", tt.Texts())
	}
	mustClick(t, tt, en.SyncGuardDismissBtn())
	tt.Frame()
	tt.Frame()
	if _, found, _ := node.Store().GetSyncLibraryGuard(ctx, lib.LibraryID); found {
		t.Fatal("expected orphaned guard deleted after Dismiss warning")
	}

	// 4. Invalid rate limit input shows validation warning instead of silently resetting to Unlimited.
	syncSt := a.getSyncState()
	syncSt.rateMBInput.Set("abc")
	tt.Frame()
	mustClick(t, tt, en.ActionSave())
	tt.Frame()
	if a.backupNotice != en.SyncRateInvalidNotice() {
		t.Fatalf("expected invalid rate limit warning, got %q", a.backupNotice)
	}

	// 5. Verify uiErr localizes peer and peersync sentinel errors.
	if got := uiErr(peer.ErrPeerRevoked); got != en.ErrPeerRevoked() {
		t.Fatalf("uiErr(ErrPeerRevoked) = %q, want %q", got, en.ErrPeerRevoked())
	}
}

func TestTasksAttentionDismissAndClearAlertsUI(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "en"
	a.prefs.SkippedSetup = true

	if _, err := node.Store().CreateTask(ctx, storage.TaskRecord{
		TaskID: "sync-att-1",
		Kind:   "sync",
		Title:  "Sync failed: Main Library",
		Status: "failed",
		Detail: "Temporary disconnect",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := node.Store().CreateTask(ctx, storage.TaskRecord{
		TaskID: "sync-att-2",
		Kind:   "sync",
		Title:  "Sync paused: Documentary",
		Status: "needs_attention",
		Detail: "Drive unplugged",
	}); err != nil {
		t.Fatal(err)
	}

	a.page = pageTasks
	a.Refresh()

	tt := ui.NewTester(a.view, 1280, 860)
	defer tt.Close()
	tt.SetLocale("en")
	tt.SetDark(true)
	tt.Frame()

	for _, want := range []string{en.TasksClearAttentionBtn(), en.ActionDismiss(), "Sync failed: Main Library", "Sync paused: Documentary"} {
		if !tt.HasText(want) {
			t.Fatalf("Tasks page missing %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "tasks-attention-dismiss")

	// Dismiss one alert individually.
	mustClick(t, tt, en.ActionDismiss())
	tt.Frame()
	tt.Frame()
	remaining, err := node.Store().ListTasks(ctx, 20)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining task after single Dismiss, got %d err=%v", len(remaining), err)
	}

	// Clear remaining alerts via header Clear alerts.
	mustClick(t, tt, en.TasksClearAttentionBtn())
	tt.Frame()
	tt.Frame()
	remaining2, err := node.Store().ListTasks(ctx, 20)
	if err != nil || len(remaining2) != 0 {
		t.Fatalf("expected 0 remaining tasks after Clear alerts, got %d err=%v", len(remaining2), err)
	}
}

func TestMobileTwoStepRemoveAndProbeFeedback(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	ctx := context.Background()
	a, node := newTestApp(t, false)
	a.prefs.Language = "zh-Hans"
	a.prefs.SkippedSetup = true

	pr := seedPairedPeerForUI(t, node, "Studio-PC", "192.168.1.24:42891", "windows/amd64", storage.DeviceKindDesktop)
	ms := a.ensureMobile()
	ms.tab = mobTabNodes
	a.Refresh()

	tt := ui.NewTester(a.MobileView, 412, 892)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	// Mobile peer card shows Test connection and Remove.
	if !tt.HasText(zh.NodesTestConn()) || !tt.HasText(zh.ActionRemove()) {
		t.Fatalf("mobile peer card missing Test connection or Remove; texts=%v", tt.Texts())
	}

	// First tap on Remove opens inline confirmation without revoking peer.
	mustClick(t, tt, zh.ActionRemove())
	tt.Frame()
	if _, err := node.Store().GetPairedPeer(ctx, pr.NodeID); err != nil {
		t.Fatalf("first tap on mobile Remove must NOT revoke peer: %v", err)
	}
	if !tt.HasText(zh.MobRemoveConfirmBtn()) {
		t.Fatalf("expected mobile inline Confirm remove button; texts=%v", tt.Texts())
	}
	shoot(t, tt, "mobile-remove-confirm")

	// Confirm remove revokes peer and renders feedback banner.
	mustClick(t, tt, zh.MobRemoveConfirmBtn())
	tt.Frame()
	tt.Frame()
	if _, err := node.Store().GetPairedPeer(ctx, pr.NodeID); err == nil {
		t.Fatal("expected peer revoked after Confirm remove")
	}
	if ms.nodesNotice != zh.NodesRemovedNotice("Studio-PC") {
		t.Fatalf("expected mobile removed notice, got %q", ms.nodesNotice)
	}
}
