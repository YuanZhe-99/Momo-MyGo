package gui

import (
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

func TestDevicesLocalAndPeerTieredAddressPanels(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	defer i18n.SetLocaleFunc(nil)
	zh := L.In("zh-Hans")

	now := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	app, node := newTestApp(t, true)
	if err := node.SetRemoteAccess(t.Context(), true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	app.prefs.Language = "zh-Hans"
	app.page = pageNodes

	pid := identity.NewNodeID()
	app.peerOverview = core.PeerOverview{
		RemoteAccessEnabled: true,
		PeerListenAddr:      "[::]:42891",
		PeerAdvertiseAddrs:  []string{"win-devkit.ddns.example.com:42891"},
		LocalEndpoints: []peer.AdvertisedEndpoint{
			{Addr: "win-devkit.ddns.example.com:42891", Kind: storage.EndpointKindManual, Manual: true},
			{Addr: "192.168.1.24:42891", Kind: storage.EndpointKindLAN},
			{Addr: "windows-devkit.local:42891", Kind: storage.EndpointKindMDNS},
			{Addr: "windows-devkit.tail1234.ts.net:42891", Kind: storage.EndpointKindTailscale},
			{Addr: "windows-devkit.et.net:42891", Kind: storage.EndpointKindEasyTier},
		},
		Paired: []storage.PairedPeer{
			{
				NodeID:          pid,
				DisplayName:     "Mac mini (2024)",
				Address:         "mac-mini.et.net:42891",
				ManualAddresses: []string{"mac-mini.local:42891"},
				RemoteEndpoints: []storage.PeerEndpoint{
					{Addr: "home.ddns.example.com:42891", Kind: storage.EndpointKindManual, Source: storage.EndpointSourcePeerManual, Reachable: false, LastVerifiedAt: now.Unix()},
					{Addr: "mac-mini.et.net:42891", Kind: storage.EndpointKindEasyTier, Source: storage.EndpointSourcePeerAuto, Reachable: true, RTTMs: 28, LastVerifiedAt: now.Unix()},
					{Addr: "192.168.156.62:42891", Kind: storage.EndpointKindEasyTier, Source: storage.EndpointSourcePeerAuto, Reachable: true, RTTMs: 30, LastVerifiedAt: now.Unix()},
					{Addr: "192.168.1.50:42891", Kind: storage.EndpointKindLAN, Source: storage.EndpointSourcePeerAuto, Reachable: false, LastVerifiedAt: now.Unix()},
				},
				Platform:    "darwin/arm64",
				DeviceKind:  storage.DeviceKindDesktop,
				Online:      true,
				LastRTTMs:   28,
				SyncedWorks: 916,
			},
		},
	}
	app.changed()

	tt := ui.NewTester(app.view, 1280, 920)
	tt.SetLocale("zh-Hans")
	tt.SetDark(true)
	tt.Frame()

	// 1. This device card shows primary valid advertised address (not raw [::]:42891) and Local Addresses button.
	if tt.HasText("[::]:42891") {
		t.Fatalf("expected raw [::]:42891 hidden when LocalEndpoints exist; texts=%v", tt.Texts())
	}
	for _, want := range []string{zh.NodesLocalAddrsBtn(), "mac-mini.et.net:42891 (+4)", zh.AddrKindEasyTier()} {
		if !tt.HasText(want) {
			t.Fatalf("missing expected Devices text %q; texts=%v", want, tt.Texts())
		}
	}

	// 2. Open "本机地址" panel -> shows auto-detected endpoints + host-shared manual input.
	if err := tt.Click(zh.NodesLocalAddrsBtn()); err != nil {
		t.Fatalf("click local addresses: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		zh.NodesLocalAutoTitle(),
		zh.NodesLocalManualTitle(),
		"192.168.1.24:42891",
		"windows-devkit.local:42891",
		"windows-devkit.tail1234.ts.net:42891",
		"windows-devkit.et.net:42891",
	} {
		if !tt.HasText(want) {
			t.Fatalf("local address panel missing %q; texts=%v", want, tt.Texts())
		}
	}

	// 3. Open paired peer "地址" panel -> shows Tier 2 (对方手动) + Tier 3 auto list separately from Tier 1 manual input.
	if err := tt.Click(zh.NodesAddressesBtn()); err != nil {
		t.Fatalf("click peer addresses: %v", err)
	}
	tt.Frame()
	sst := app.getSettingsState()
	if got := sst.editPeerAddrSig.Peek(); got != "mac-mini.local:42891" {
		t.Fatalf("Tier 1 manual input must contain only ManualAddresses, got %q", got)
	}
	for _, want := range []string{
		zh.NodesPeerSyncedTitle(),
		zh.NodesPeerManualTitle(),
		zh.AddrKindPeerManual(),
		"home.ddns.example.com:42891",
		"mac-mini.et.net:42891",
		"192.168.156.62:42891",
		"192.168.1.50:42891",
		zh.AddrStatusActive() + " · 28 ms",
		zh.AddrStatusReachable() + " · 30 ms",
		zh.AddrStatusUnreachable(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("peer address panel missing %q; texts=%v", want, tt.Texts())
		}
	}

	// 4. Verify validation rejects malformed input.
	app.savePeerAddresses(pid, ":::invalid:::")
	tt.Frame()
	if sst.editPeerAddrErr != zh.NodesAddressesInvalid() {
		t.Fatalf("expected invalid address error for malformed input, got %q", sst.editPeerAddrErr)
	}
}
