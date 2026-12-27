package gui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestDesktopUnifiedNetworking3WayUI(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	now := time.Date(2026, 12, 25, 14, 30, 0, 0, time.UTC)
	app, node := newTestApp(t, true)
	if err := node.SetRemoteAccess(t.Context(), true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	app.prefs.Language = "zh-Hans"
	app.page = pageNodes

	if !node.UpdateMyGoNodeID("e4a9 1c08 7b3d 2f10") {
		t.Fatal("expected UpdateMyGoNodeID to succeed")
	}

	pid := identity.NewNodeID()
	app.peerOverview = core.PeerOverview{
		MyGoNodeID:          "e4a91c087b3d2f10",
		MyGoNodeIDFormatted: "e4a9 1c08 7b3d 2f10",
		RemoteAccessEnabled: true,
		PeerListenAddr:      "[::]:42891",
		LocalEndpoints: []peer.AdvertisedEndpoint{
			{Addr: "192.168.1.24:42891", Kind: storage.EndpointKindLAN},
			{Addr: "studio.local:42891", Kind: storage.EndpointKindMDNS},
			{Addr: "studio.tail12345.ts.net:42891", Kind: storage.EndpointKindTailscale},
			{Addr: "studio.et.net:42891", Kind: storage.EndpointKindEasyTier},
			{Addr: "100.88.12.5:42891", Kind: storage.EndpointKindTailscale},
		},
		Paired: []storage.PairedPeer{
			{
				NodeID:          pid,
				MyGoNodeID:      "a1b23c4d5e6f7081",
				DisplayName:     "Mac mini (2024)",
				Address:         "10.144.0.22:42891",
				ManualAddresses: []string{"mac-mini.local:42891"},
				RemoteEndpoints: []storage.PeerEndpoint{
					{Addr: "10.144.0.22:42891", Kind: storage.EndpointKindEasyTier, Source: storage.EndpointSourceBridge, Reachable: true, RTTMs: 12, LastVerifiedAt: now.Unix()},
					{Addr: "mac-mini.tail12345.ts.net:42891", Kind: storage.EndpointKindTailscale, Source: storage.EndpointSourcePeerAuto, Reachable: true, RTTMs: 24, LastVerifiedAt: now.Unix()},
				},
				Platform:    "darwin/arm64",
				DeviceKind:  storage.DeviceKindDesktop,
				Online:      true,
				LastRTTMs:   12,
				SyncedWorks: 420,
			},
		},
	}
	app.networkStatus = peer.NetworkStatus{
		MyGoNodeID:          "e4a91c087b3d2f10",
		MyGoNodeIDFormatted: "e4a9 1c08 7b3d 2f10",
		Assistant: peer.AssistantStatus{
			Enabled:            true,
			Connected:          true,
			ServiceRegistered:  true,
			SharedNetworkCount: 2,
			Networks: []peer.AssistantNetworkInfo{
				{ID: "net-1", Kind: "easytier", Name: "studio-mesh", Connected: true, SelfIPv4: "10.144.0.12", MagicDNSDomain: "studio.et.net", PeerCount: 4},
				{ID: "net-2", Kind: "tailscale", Name: "home-tailnet", Connected: true, SelfIPv4: "100.88.12.5", MagicDNSDomain: "studio.tail12345.ts.net", PeerCount: 6},
			},
		},
		EasyTierCore: peer.EasyTierCoreStatus{
			Supported: true,
			Installed: true,
			Version:   "v2.7.2",
		},
		EasyTierProfiles: []peer.EasyTierProfileStatus{
			{
				ID:                   "et-1",
				Name:                 "studio-mesh",
				HasSecret:            true,
				Enabled:              true,
				State:                "delegated",
				DelegatedToAssistant: true,
			},
			{
				ID:            "et-2",
				Name:          "nas-backup",
				HasSecret:     true,
				Enabled:       true,
				State:         "running",
				VirtualIPv4:   "10.156.0.4",
				VirtualDomain: "studio.et.net",
				PeerCount:     2,
			},
		},
	}
	app.changed()

	tt := ui.NewTester(app.view, 1280, 1200)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	// Must never leak raw 32-hex internal SQLite NodeID.
	if tt.HasText(string(node.Config().NodeID)) {
		t.Fatalf("Devices view leaked internal 32-hex NodeID %q", node.Config().NodeID)
	}

	// Verify 1) 4x4 NodeID + Copy, 2) Assistant card + shared EasyTier & Tailscale networks,
	// 3) Built-in EasyTier card + "已由 EasyTier MyGo 接管" delegation badge, 4) Peer 4x4 NodeID + Assistant badge.
	for _, want := range []string{
		"e4a9 1c08 7b3d 2f10",
		zh.NetCopyNodeID(),
		zh.NetAssistantTitle(),
		zh.NetAssistantStatusConnected(2),
		"studio-mesh",
		"home-tailnet",
		zh.NetEasyTierTitle(),
		zh.NetEasyTierCoreReady("v2.7.2"),
		zh.NetEasyTierDelegatedBadge(),
		"nas-backup",
		"a1b2 3c4d 5e6f 7081",
		zh.AddrKindAssistant(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Desktop Devices missing %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "devices-v030-desktop-zh")

	// Clicking Copy ID switches label to Copied.
	mustClick(t, tt, zh.NetCopyNodeID())
	tt.Frame()
	if !tt.HasText(zh.NetNodeIDCopied()) {
		t.Fatalf("expected Copy ID feedback %q after click; texts=%v", zh.NetNodeIDCopied(), tt.Texts())
	}
	if tt.Clipboard() != "e4a9 1c08 7b3d 2f10" {
		t.Fatal("copied ID differed from the visible device ID")
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if tt.HasText(zh.NetNodeIDCopied()) {
		t.Fatal("copy feedback did not expire")
	}

	// Channel 1 + Channel 3 coexistence (#165): expanding This device's addresses must still display
	// LAN, mDNS, Tailscale, and EasyTier direct endpoints even while EasyTier MyGo Assistant is connected.
	mustClick(t, tt, zh.NodesLocalAddrsBtn())
	tt.Frame()
	for _, want := range []string{
		zh.NetDirectTitle(),
		"192.168.1.24:42891",
		"studio.local:42891",
		"studio.tail12345.ts.net:42891",
		"studio.et.net:42891",
		"100.88.12.5:42891",
	} {
		if !tt.HasText(want) {
			t.Fatalf("Channel 3 local address panel missing %q while Assistant connected; texts=%v", want, tt.Texts())
		}
	}

	// Open Add EasyTier network form and create a real profile on core.Node (disabled so no core download runs in unit test).
	mustClick(t, tt, zh.NetEasyTierAddBtn())
	tt.Frame()
	sst := app.getSettingsState()
	sst.etNameSig.Set("custom-lan-mesh")
	sst.etSecretSig.Set("write-only-secret-xyz")
	sst.etPeersSig.Set("tcp://public.easytier.top:11010")
	sst.etJoinEnabled = false
	app.saveEasyTierProfile()
	tt.Frame()
	if sst.etSecretSig.Peek() != "" {
		t.Fatal("expected write-only EasyTier secret signal scrubbed immediately after save")
	}
	profs := node.ListEasyTierProfiles()
	if len(profs) != 1 || profs[0].Name != "custom-lan-mesh" || !profs[0].HasSecret {
		t.Fatalf("expected persisted standalone EasyTier profile, got %+v", profs)
	}
	// Delete the profile cleanly via App action.
	app.deleteEasyTierProfile(profs[0].ID, profs[0].Name)
	tt.Frame()
	if got := node.ListEasyTierProfiles(); len(got) != 0 {
		t.Fatalf("expected profile removed, got %+v", got)
	}
}

func TestMobileUnifiedNetworkingCoexistenceAndLiveNodeIDConvergence(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	fakeHost := &fakeAndroidHost{nodeID: "1111222233334444"}
	var activeNode *core.Node
	bridgeCloser := androidhost.RegisterNetworkBridge(fakeHost, func(id string) {
		if activeNode != nil {
			activeNode.UpdateMyGoNodeID(id)
		}
	})
	defer func() { _ = bridgeCloser.Close() }()

	app, node := newTestApp(t, false)
	activeNode = node
	if !node.UpdateMyGoNodeID("1111 2222 3333 4444") {
		t.Fatal("expected initial UpdateMyGoNodeID to succeed")
	}
	app.prefs.Language = "zh-Hans"
	app.prefs.SkippedSetup = true

	// Seed a paired computer with 4x4 NodeID + bridge & direct endpoints.
	pr := seedPairedPeerForUI(t, node, "Studio-PC", "10.144.0.9:42891", "windows/amd64", storage.DeviceKindDesktop)
	pr.MyGoNodeID = "a1b23c4d5e6f7081"
	pr.RemoteEndpoints = []storage.PeerEndpoint{
		{Addr: "10.144.0.9:42891", Kind: storage.EndpointKindEasyTier, Source: storage.EndpointSourceBridge, Reachable: true, RTTMs: 9, LastVerifiedAt: time.Now().Unix()},
		{Addr: "studio.tail12345.ts.net:42891", Kind: storage.EndpointKindTailscale, Source: storage.EndpointSourcePeerAuto, Reachable: true, RTTMs: 18, LastVerifiedAt: time.Now().Unix()},
	}
	if err := node.Store().UpsertPairedPeer(context.Background(), pr); err != nil {
		t.Fatal(err)
	}

	ms := app.ensureMobile()
	ms.host = &mobileHost{Host: fakeHost}
	ms.tab = mobTabNodes
	app.Refresh()

	// Inject Android Mode B non-VPN coexistence + shared EasyTier & Tailscale networks,
	// bundled libeasytier_ffi.so v2.7.2 status, and both a delegated + standalone profile.
	app.networkStatus.Assistant = peer.AssistantStatus{
		Enabled:              true,
		Connected:            true,
		Dataplane:            "android_userspace",
		AndroidUserspaceMode: true,
		SharedNetworkCount:   2,
		Networks: []peer.AssistantNetworkInfo{
			{ID: "n1", Kind: "easytier", Name: "studio-mesh", Connected: true, SelfIPv4: "10.144.0.18", PeerCount: 3},
			{ID: "n2", Kind: "tailscale", Name: "home-tailnet", Connected: true, SelfIPv4: "100.88.12.9", PeerCount: 5},
		},
	}
	app.networkStatus.EasyTierCore = peer.EasyTierCoreStatus{
		Supported: true,
		Bundled:   true,
		Installed: true,
		Version:   "v2.7.2",
	}
	app.networkStatus.DiscoveredByNetwork = map[string][]peer.DiscoveredPeer{
		"studio-mesh": {
			{
				MyGoNodeID:  "b2c3d4e5f6071829",
				DisplayName: "Edit-Workstation",
				PeerAddr:    "10.144.0.44:51234",
				Platform:    "linux/amd64",
				Source:      "assistant",
				NetworkName: "studio-mesh",
			},
		},
	}
	app.networkStatus.EasyTierProfiles = []peer.EasyTierProfileStatus{
		{
			ID:                   "mob-et-1",
			Name:                 "studio-mesh",
			HasSecret:            true,
			Enabled:              true,
			State:                "delegated",
			DelegatedToAssistant: true,
		},
		{
			ID:            "mob-et-2",
			Name:          "nas-backup",
			HasSecret:     true,
			Enabled:       true,
			State:         "running",
			VirtualIPv4:   "10.156.0.18",
			VirtualDomain: "pixel.et.net",
			PeerCount:     2,
		},
	}
	app.peerOverview.LocalEndpoints = []peer.AdvertisedEndpoint{
		{Addr: "192.168.1.88:42891", Kind: storage.EndpointKindLAN},
	}
	app.changed()

	tt := ui.NewTester(app.MobileView, 412, 1900)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	for _, want := range []string{
		"1111 2222 3333 4444",
		zh.NetAssistantTitle(),
		zh.NetAssistantStatusConnected(2),
		zh.NetAssistantCoexistBadge(),
		"studio-mesh",
		"home-tailnet",
		zh.NetEasyTierTitle(),
		zh.NetEasyTierCoreBundledReady("v2.7.2"),
		zh.NetEasyTierAddBtn(),
		zh.NetEasyTierDelegatedBadge(),
		"nas-backup",
		"10.156.0.18",
		"Edit-Workstation",
		"b2c3 d4e5 f607 1829",
		"a1b2 3c4d 5e6f 7081",
		zh.AddrKindAssistant(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Mobile Devices missing %q; texts=%v", want, tt.Texts())
		}
	}
	shoot(t, tt, "devices-v031-mobile-zh")

	// Live Android NodeID consensus convergence updates UI without restart!
	if fakeHost.onConverged == nil {
		t.Fatal("expected Android WatchNodeID callback wired")
	}
	fakeHost.nodeID = "e4a91c087b3d2f10"
	fakeHost.onConverged("e4a91c087b3d2f10")
	tt.Frame()
	if !tt.HasText("e4a9 1c08 7b3d 2f10") {
		t.Fatalf("expected live converged 4x4 NodeID in Mobile Devices without restart; texts=%v", tt.Texts())
	}

	// Open mobile peer address panel and verify live RTT/status labels appear.
	mustClick(t, tt, zh.NodesAddressesBtn())
	tt.Frame()
	if !tt.HasText(zh.AddrStatusActive()+" · 9 ms") || !tt.HasText(zh.AddrStatusReachable()+" · 18 ms") {
		t.Fatalf("mobile peer address editor missing live status/RTT labels; texts=%v", tt.Texts())
	}
}

func TestMobileBuiltInEasyTierFullCRUDAndIMESafety(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	app, node := newTestApp(t, false)
	app.prefs.Language = "zh-Hans"
	app.prefs.SkippedSetup = true
	ms := app.ensureMobile()
	ms.tab = mobTabNodes
	app.Refresh()

	tt := ui.NewTester(app.MobileView, 412, 2200)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	// 1. Open Add EasyTier network form via mobile button.
	mustClick(t, tt, zh.NetEasyTierAddBtn())
	tt.Frame()
	if !tt.HasText(zh.NetEasyTierFormAddTitle()) {
		t.Fatalf("expected mobile Add EasyTier form title %q; texts=%v", zh.NetEasyTierFormAddTitle(), tt.Texts())
	}

	// Background Refresh() while the form is open must keep the form open and preserve typed inputs.
	sst := app.getSettingsState()
	sst.etNameSig.Set("mobile-mesh")
	sst.etSecretSig.Set("top-secret-mobile-key")
	sst.etPeersSig.Set("tcp://public.easytier.top:11010")
	sst.etJoinEnabled = false // keep disabled so unit test does not spawn external downloads
	app.Refresh()
	tt.Frame()
	if !sst.etFormOpen || sst.etNameSig.Peek() != "mobile-mesh" {
		t.Fatalf("expected mobile EasyTier form to stay open with typed state across Refresh(); open=%v name=%q", sst.etFormOpen, sst.etNameSig.Peek())
	}

	// 2. Save profile via UI Save button and verify persistence + immediate secret scrub.
	mustClick(t, tt, zh.ActionSave())
	tt.Frame()
	if sst.etSecretSig.Peek() != "" {
		t.Fatal("expected mobile write-only secret signal scrubbed immediately after save")
	}
	profs := node.ListEasyTierProfiles()
	if len(profs) != 1 || profs[0].Name != "mobile-mesh" || !profs[0].HasSecret || profs[0].Enabled {
		t.Fatalf("expected created mobile EasyTier profile, got %+v", profs)
	}
	if !tt.HasText("mobile-mesh") || !tt.HasText(zh.NetEasyTierSecretSaved()) {
		t.Fatalf("expected created mobile profile rendered on Devices; texts=%v", tt.Texts())
	}

	// 3. Edit the profile keeping the existing write-only secret intact via Keep existing secret toggle.
	app.openEditEasyTierForm(app.networkStatus.EasyTierProfiles[0])
	tt.Frame()
	if !tt.HasText(zh.NetEasyTierFormEditTitle()) || !tt.HasText(zh.NetEasyTierKeepSecretToggle()) {
		t.Fatalf("expected Edit form with Keep existing secret toggle; texts=%v", tt.Texts())
	}
	sst.etNameSig.Set("mobile-mesh-renamed")
	sst.etPeersSig.Set("tcp://public.easytier.top:11010, wss://relay.example.net:11012")
	mustClick(t, tt, zh.ActionSave())
	tt.Frame()
	profs = node.ListEasyTierProfiles()
	if len(profs) != 1 || profs[0].Name != "mobile-mesh-renamed" || !profs[0].HasSecret || len(profs[0].Peers) != 2 {
		t.Fatalf("expected edited profile preserving saved secret, got %+v", profs)
	}

	// 4. Toggle disabled -> enabled -> disabled via App helper (matches m3Switch callback).
	app.toggleEasyTierProfile(profs[0].ID, false)
	tt.Frame()
	if got := node.ListEasyTierProfiles(); len(got) != 1 || got[0].Enabled {
		t.Fatalf("expected profile disabled after toggle, got %+v", got)
	}

	// 5. Delete profile and verify clean removal from UI and store.
	app.deleteEasyTierProfile(profs[0].ID, profs[0].Name)
	tt.Frame()
	if got := node.ListEasyTierProfiles(); len(got) != 0 {
		t.Fatalf("expected mobile EasyTier profile removed, got %+v", got)
	}
	if !tt.HasText(zh.NetEasyTierEmpty()) {
		t.Fatalf("expected empty EasyTier notice after delete; texts=%v", tt.Texts())
	}
}
