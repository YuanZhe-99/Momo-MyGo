package gui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestSyncLiveProgressUIAndModalAutoClose(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	ctx := context.Background()
	a, node := newTestApp(t, true)
	libs, err := node.ListLibraries(ctx)
	if err != nil || len(libs) == 0 {
		t.Fatalf("ListLibraries: %+v err=%v", libs, err)
	}
	lib := libs[0]
	a.libraries = libs

	pcID := identity.NewNodeID()
	phoneID := identity.NewNodeID()
	a.peerOverview = core.PeerOverview{
		RemoteAccessEnabled: true,
		Paired: []storage.PairedPeer{
			{NodeID: pcID, DisplayName: "Studio-PC", Platform: "windows/amd64", DeviceKind: storage.DeviceKindDesktop, Online: true, SyncedWorks: 120},
			{NodeID: phoneID, DisplayName: "Galaxy Z Fold8", Platform: "android/arm64", DeviceKind: storage.DeviceKindMobile, Online: true},
		},
		Permissions: map[identity.NodeID][]storage.PeerLibraryPermission{
			pcID: {{NodeID: pcID, LibraryID: lib.LibraryID, SyncMode: storage.SyncModeSync, CanSync: true}},
		},
	}
	a.applySyncSnapshot(nil, []storage.SyncPeerLibraryState{
		{NodeID: pcID, LibraryID: lib.LibraryID, State: storage.SyncStateSyncing, InitialDedupDone: true},
	}, nil, nil)
	a.syncSelectedLibID = string(lib.LibraryID)
	a.page = pageBackup

	// Simulate an open initial-sync modal that is starting; once transfer
	// progress begins for that pair, the modal must close automatically so the
	// user immediately sees live progress bars instead of a frozen modal.
	st := a.getSyncState()
	st.mu.Lock()
	st.initLibID = lib.LibraryID
	st.initStarting = true
	st.initPlan = &peersync.InitialSyncPlan{PlanID: "plan-live", LibraryID: lib.LibraryID, PeerNodeID: pcID}
	st.mu.Unlock()
	a.syncInitPeerID = string(pcID)
	a.syncInitModalOpen = true

	tt := ui.NewTester(a.view, 1280, 900)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()

	recv := peersync.TransferProgress{
		LibraryID:             lib.LibraryID,
		PeerNodeID:            pcID,
		Direction:             peersync.TransferDirectionReceive,
		Phase:                 peersync.TransferPhaseTransferring,
		TotalFiles:            6,
		CompletedFiles:        3,
		PendingFiles:          3,
		TotalBytes:            2800 << 20,
		CompletedBytes:        1400 << 20,
		PendingBytes:          1400 << 20,
		ResumedBytes:          64 << 20,
		CurrentFile:           "DEMO-001.mp4",
		CurrentFileBytes:      200 << 20,
		CurrentFileTotalBytes: 400 << 20,
		SpeedBps:              45 << 20,
		Percent:               50,
		StartedAt:             time.Now().UTC().Add(-10 * time.Second),
		UpdatedAt:             time.Now().UTC(),
	}
	a.applySyncTransfers([]peersync.TransferProgress{recv})
	tt.Frame()

	if a.syncInitModalOpen {
		t.Fatal("expected initial-sync strategy modal to close once live transfer progress begins")
	}

	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{
		L.In("en").SyncActiveTransfersTitle(),
		L.In("en").SyncStateSyncingPct(50),
		L.In("en").SyncDirReceiving(),
		L.In("en").SyncFilesLeft(3),
		L.In("en").SyncResumedNote(),
		"DEMO-001.mp4",
		L.In("en").SyncStopBtn(),
		"50%",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("Sync page missing %q during active receiving transfer;\nrendered:\n%s", want, texts)
		}
	}
	shoot(t, tt, "sync-live-progress")

	// Privacy blur must hide the active filename while keeping progress metrics visible.
	a.prefs.PrivacyBlur = true
	a.changed()
	tt.Frame()
	blurTexts := strings.Join(tt.Texts(), "\n")
	if strings.Contains(blurTexts, "DEMO-001.mp4") {
		t.Fatalf("PrivacyBlur leaked current transfer filename:\n%s", blurTexts)
	}
	if !strings.Contains(blurTexts, L.In("en").SyncStateSyncingPct(50)) {
		t.Fatal("Sync progress percentage disappeared under PrivacyBlur")
	}
	a.prefs.PrivacyBlur = false

	// Home page must reflect active sync progress instead of showing "Up to date".
	a.page = pageHome
	a.changed()
	tt.Frame()
	homeTexts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(homeTexts, L.In("en").SyncStateSyncingPct(50)) {
		t.Fatalf("Home page missing live sync percentage;\nrendered:\n%s", homeTexts)
	}
	if !strings.Contains(homeTexts, L.In("en").SyncActiveTransfersTitle()) {
		t.Fatalf("Home page missing inline active sync bar;\nrendered:\n%s", homeTexts)
	}
	shoot(t, tt, "home-live-sync")

	// Sending direction (peer pulling from this computer) must show Sending
	// progress without rendering a local Stop button for the remote pull.
	a.page = pageBackup
	send := peersync.TransferProgress{
		LibraryID:      lib.LibraryID,
		PeerNodeID:     pcID,
		Direction:      peersync.TransferDirectionSend,
		Phase:          peersync.TransferPhaseTransferring,
		TotalFiles:     4,
		CompletedFiles: 2,
		PendingFiles:   2,
		TotalBytes:     1000 << 20,
		CompletedBytes: 720 << 20,
		PendingBytes:   280 << 20,
		CurrentFile:    "SEND-002.mp4",
		SpeedBps:       30 << 20,
		Percent:        72,
	}
	a.applySyncTransfers([]peersync.TransferProgress{send})
	tt.Frame()
	sendTexts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{
		L.In("en").SyncStateSyncingPct(72),
		L.In("en").SyncDirSending(),
		"SEND-002.mp4",
		"→ Studio-PC",
	} {
		if !strings.Contains(sendTexts, want) {
			t.Fatalf("Sync page missing %q during active sending transfer;\nrendered:\n%s", want, sendTexts)
		}
	}
	if strings.Contains(sendTexts, L.In("en").SyncStopBtn()) {
		t.Fatal("sending-only transfer should not show local Stop button")
	}

	// Clearing transfers restores idle Home status and hides the active banner.
	a.applySyncTransfers(nil)
	a.page = pageHome
	a.changed()
	tt.Frame()
	idleHome := strings.Join(tt.Texts(), "\n")
	if strings.Contains(idleHome, L.In("en").SyncActiveTransfersTitle()) {
		t.Fatal("expected Home active sync bar to clear when transfers finish")
	}
	if !strings.Contains(idleHome, L.In("en").SyncUpToDate()) {
		t.Fatalf("expected Home Sync tile to return to Up to date;\nrendered:\n%s", idleHome)
	}
}

func TestZeroWorkMobilePeerHiddenInCatalogFiltersAndSidebar(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	desktopID := identity.NewNodeID()
	zeroPhoneID := identity.NewNodeID()
	worksTabletID := identity.NewNodeID()

	a.peerOverview = core.PeerOverview{
		RemoteAccessEnabled: true,
		Paired: []storage.PairedPeer{
			{NodeID: desktopID, DisplayName: "Razer Blade 14", Platform: "windows/amd64", DeviceKind: storage.DeviceKindDesktop, Online: true, SyncedWorks: 313},
			{NodeID: zeroPhoneID, DisplayName: "Galaxy Z Fold8", Platform: "android/arm64", DeviceKind: storage.DeviceKindMobile, Online: true, SyncedWorks: 0},
			{NodeID: worksTabletID, DisplayName: "Archive Tablet", Platform: "ios/arm64", DeviceKind: storage.DeviceKindMobile, Online: true, SyncedWorks: 4},
		},
	}

	tt := ui.NewTester(a.view, 1280, 900)
	defer tt.SetLocale("")
	tt.SetLocale("en")

	// 1. Library, Favorites, History toolbars and desktop Sidebar hide the
	// zero-work mobile device while keeping desktop peers and mobile devices
	// that actually hold synced works.
	for _, pg := range []page{pageLibrary, pageFavorites, pageHistory} {
		a.page = pg
		a.changed()
		tt.Frame()
		joined := strings.Join(tt.Texts(), "\n")
		if strings.Contains(joined, "Galaxy Z Fold8") {
			t.Fatalf("page %d should hide zero-work mobile peer Galaxy Z Fold8;\nrendered:\n%s", pg, joined)
		}
		if !strings.Contains(joined, "Razer Blade 14") || !strings.Contains(joined, "Archive Tablet") {
			t.Fatalf("page %d missing expected desktop or non-empty mobile peer;\nrendered:\n%s", pg, joined)
		}
		if pg == pageLibrary {
			shoot(t, tt, "library-mobile-hidden")
		}
	}

	// 2. If the zero-work mobile peer is explicitly active as a filter, show it
	// so the user can see and clear the selection.
	a.page = pageLibrary
	a.libraryNodeID = zeroPhoneID
	a.changed()
	tt.Frame()
	if !tt.HasText("Galaxy Z Fold8") {
		t.Fatal("explicitly selected zero-work mobile peer should remain visible in Library filter")
	}
	a.libraryNodeID = ""

	// 3. Sync and Devices pages must always display all paired devices including
	// zero-work mobile peers.
	for _, pg := range []page{pageBackup, pageNodes} {
		a.page = pg
		a.changed()
		tt.Frame()
		if !tt.HasText("Galaxy Z Fold8") {
			t.Fatalf("page %d must always show mobile peer Galaxy Z Fold8", pg)
		}
	}

	// 4. Mobile shell Library hides zero-work mobile peers from filter chips,
	// while Mobile Devices tab still lists them.
	ms := a.ensureMobile()
	ms.tab = mobTabLibrary
	mtt := ui.NewTester(a.MobileView, 412, 915)
	defer mtt.SetLocale("")
	mtt.SetLocale("en")
	mtt.Frame()
	mobLibTexts := strings.Join(mtt.Texts(), "\n")
	if strings.Contains(mobLibTexts, "Galaxy Z Fold8") {
		t.Fatalf("mobile Library should hide zero-work mobile peer;\nrendered:\n%s", mobLibTexts)
	}
	if !strings.Contains(mobLibTexts, "Razer Blade 14") || !strings.Contains(mobLibTexts, "Archive Tablet") {
		t.Fatalf("mobile Library missing desktop or non-empty mobile chip;\nrendered:\n%s", mobLibTexts)
	}
	ms.tab = mobTabNodes
	a.changed()
	mtt.Frame()
	if !mtt.HasText("Galaxy Z Fold8") {
		t.Fatal("mobile Devices tab must still show zero-work mobile peer")
	}

	// 5. When the only paired device is a zero-work mobile phone, Remote catalog
	// filter availability reports false.
	a.peerOverview.Paired = []storage.PairedPeer{
		{NodeID: zeroPhoneID, DisplayName: "Galaxy Z Fold8", Platform: "android/arm64", DeviceKind: storage.DeviceKindMobile, Online: true, SyncedWorks: 0},
	}
	if a.hasCatalogFilterPeers("") {
		t.Fatal("expected hasCatalogFilterPeers to be false when only a zero-work mobile peer is paired")
	}
}
