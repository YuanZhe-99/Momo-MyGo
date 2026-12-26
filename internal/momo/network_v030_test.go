package momo

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

type mockAndroidBridgeHost struct {
	nodeID      string
	onConverged func(string)
	linksJSON   string
}

type noopBridgeCloser struct{}

func (noopBridgeCloser) Close() error { return nil }

func (m *mockAndroidBridgeHost) Info() (androidhost.DeviceInfo, error) {
	return androidhost.DeviceInfo{SDK: 35}, nil
}
func (m *mockAndroidBridgeHost) DynamicPalette() androidhost.MaterialPalette {
	return androidhost.MaterialPalette{}
}
func (m *mockAndroidBridgeHost) Decoders() []androidhost.DecoderCap               { return nil }
func (m *mockAndroidBridgeHost) WatchPosture(func(androidhost.Posture)) io.Closer { return nil }
func (m *mockAndroidBridgeHost) MasterKey(string, string) string                  { return "" }
func (m *mockAndroidBridgeHost) AuthenticateDevice(context.Context, string, string) (bool, error) {
	return true, nil
}
func (m *mockAndroidBridgeHost) ScanQRCode(context.Context, string) (string, error) { return "", nil }
func (m *mockAndroidBridgeHost) SetOrientation(string)                              {}
func (m *mockAndroidBridgeHost) SetImmersive(bool)                                  {}
func (m *mockAndroidBridgeHost) SystemBrightness() int                              { return 50 }
func (m *mockAndroidBridgeHost) SetWindowBrightness(int)                            {}
func (m *mockAndroidBridgeHost) ResolveNodeID() (string, error)                     { return m.nodeID, nil }
func (m *mockAndroidBridgeHost) WatchNodeID(fn func(string)) io.Closer {
	m.onConverged = fn
	return noopBridgeCloser{}
}
func (m *mockAndroidBridgeHost) OpenBridgeFD(int) (int, error) { return -1, io.EOF }
func (m *mockAndroidBridgeHost) CloseBridge()                  {}
func (m *mockAndroidBridgeHost) LinkSnapshotsJSON() string     { return m.linksJSON }

func TestUnifiedNodeIDLiveConvergenceAndNetworkAPI(t *testing.T) {
	ctx := context.Background()
	now := func() time.Time { return time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC) }

	// 1. Register Android network bridge before core.Open and confirm live convergence updates NodeID.
	mh := &mockAndroidBridgeHost{nodeID: "1122334455667788"}
	var activeNode *core.Node
	closer := androidhost.RegisterNetworkBridge(mh, func(id string) {
		if activeNode != nil {
			activeNode.UpdateMyGoNodeID(id)
		}
	})
	defer func() { _ = closer.Close() }()

	node, err := core.Open(ctx, t.TempDir(), now)
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })
	activeNode = node

	if err := node.StartNetwork(core.NetworkOptions{
		AppID:       "com.yuanzhe.momomygo",
		AppName:     "Momo MyGo",
		ServiceName: "momo",
	}); err != nil {
		t.Fatalf("StartNetwork: %v", err)
	}

	if !identity.ValidMyGoNodeID(node.MyGoNodeID()) {
		t.Fatalf("expected valid initial MyGoNodeID, got %q", node.MyGoNodeID())
	}

	// Simulate post-startup MyGoIdentityConsensus convergence without restarting node.
	if mh.onConverged == nil {
		t.Fatal("expected WatchNodeID callback registered")
	}
	mh.nodeID = "e4a91c087b3d2f10"
	mh.onConverged("e4a91c087b3d2f10")

	if got := node.MyGoNodeIDFormatted(); got != "e4a9 1c08 7b3d 2f10" {
		t.Fatalf("converged MyGoNodeID = %q, want %q", got, "e4a9 1c08 7b3d 2f10")
	}

	// 2. Verify authenticated loopback /api/v1/status and /api/v1/network/* endpoints.
	srv := newTestAPI(t, node)
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	base := "http://" + srv.Addr()
	doReq := func(method, path string, body any) (int, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, base+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+srv.Token())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}

	code, raw := doReq(http.MethodGet, "/api/v1/status", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /status = %d %s", code, raw)
	}
	var statusResp core.NodeStatus
	if err := json.Unmarshal(raw, &statusResp); err != nil {
		t.Fatal(err)
	}
	if !identity.ValidID(string(statusResp.NodeID)) || statusResp.MyGoNodeID != "e4a91c087b3d2f10" || statusResp.MyGoNodeIDFormatted != "e4a9 1c08 7b3d 2f10" {
		t.Fatalf("unexpected /status IDs: %+v", statusResp)
	}

	// Assistant defaults to enabled=true and can be toggled cleanly via API.
	code, raw = doReq(http.MethodGet, "/api/v1/network/status", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /network/status = %d %s", code, raw)
	}
	var netSt peer.NetworkStatus
	if err := json.Unmarshal(raw, &netSt); err != nil {
		t.Fatal(err)
	}
	if !netSt.Assistant.Enabled || netSt.MyGoNodeIDFormatted != "e4a9 1c08 7b3d 2f10" {
		t.Fatalf("unexpected initial network status: %+v", netSt)
	}

	code, raw = doReq(http.MethodPut, "/api/v1/network/assistant", map[string]any{"enabled": false})
	if code != http.StatusOK {
		t.Fatalf("PUT /network/assistant = %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &netSt); err != nil || netSt.Assistant.Enabled {
		t.Fatalf("expected assistant disabled after PUT, got %+v err=%v", netSt, err)
	}

	// Standalone EasyTier profile CRUD: write-only secret never echoed in responses.
	const testSecret = "super-write-only-mesh-secret"
	code, raw = doReq(http.MethodPost, "/api/v1/network/easytier/profiles", core.EasyTierProfileInput{
		Name:    "studio-mesh",
		Secret:  testSecret,
		Peers:   []string{"tcp://public.easytier.top:11010"},
		Enabled: false,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /network/easytier/profiles = %d %s", code, raw)
	}
	if strings.Contains(string(raw), testSecret) {
		t.Fatalf("write-only EasyTier secret leaked in POST response: %s", raw)
	}
	var prof peer.EasyTierProfileStatus
	if err := json.Unmarshal(raw, &prof); err != nil || prof.ID == "" || !prof.HasSecret || prof.Name != "studio-mesh" {
		t.Fatalf("unexpected created profile: %+v err=%v", prof, err)
	}

	// Diagnostics must never leak write-only secret.
	code, diagRaw := doReq(http.MethodGet, "/api/v1/diagnostics", nil)
	if code != http.StatusOK || strings.Contains(string(diagRaw), testSecret) {
		t.Fatalf("GET /diagnostics leaked secret or failed: code=%d", code)
	}

	// Delete profile cleanly.
	code, raw = doReq(http.MethodDelete, "/api/v1/network/easytier/profiles/"+prof.ID, nil)
	if code != http.StatusOK {
		t.Fatalf("DELETE /network/easytier/profiles = %d %s", code, raw)
	}
}

func TestTwoNodePairingAutoPopulatesMyGoNodeIDAndFiltersInvalidEndpoints(t *testing.T) {
	ctx := context.Background()
	now := func() time.Time { return time.Date(2026, 12, 25, 14, 15, 0, 0, time.UTC) }

	// Node A (host with remote access) and Node B (standalone peer without EasyTier MyGo).
	nodeA, err := core.Open(ctx, t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeA.Close() })
	nodeB, err := core.Open(ctx, t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	if !nodeA.UpdateMyGoNodeID("e4a9 1c08 7b3d 2f10") || !nodeB.UpdateMyGoNodeID("a1b2 3c4d 5e6f 7081") {
		t.Fatal("expected UpdateMyGoNodeID to succeed for both nodes")
	}
	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("nodeA SetRemoteAccess: %v", err)
	}
	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatalf("nodeB SetRemoteAccess: %v", err)
	}

	invA, err := nodeA.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if invA.MyGoNodeIDFormatted != "e4a9 1c08 7b3d 2f10" {
		t.Fatalf("invite missing 4x4 MyGoNodeIDFormatted: %+v", invA)
	}

	// Pair B -> A using an https:// URL format to verify URL normalization works seamlessly.
	pairedOnB, err := nodeB.PairWithPeer(ctx, "https://"+nodeA.PeerListenAddr()+"/pair", invA.Code, invA.CertSHA256)
	if err != nil {
		t.Fatalf("PairWithPeer via https:// URL: %v", err)
	}
	if pairedOnB.NodeID != nodeA.Config().NodeID || pairedOnB.CertSHA256 != invA.CertSHA256 {
		t.Fatalf("legacy NodeID/CertSHA256 pinning changed: %+v", pairedOnB)
	}
	if pairedOnB.MyGoNodeID != "e4a91c087b3d2f10" || pairedOnB.MyGoNodeIDFormatted() != "e4a9 1c08 7b3d 2f10" {
		t.Fatalf("expected paired peer MyGoNodeID auto-populated on pair, got %q", pairedOnB.MyGoNodeID)
	}

	// Simulate an already-paired legacy SQLite peer missing mygo_node_id; ProbePeer must backfill it
	// while keeping legacy NodeID/CertSHA256 100% intact.
	legacyRec, err := nodeA.Store().GetPairedPeer(ctx, nodeB.Config().NodeID)
	if err != nil {
		t.Fatalf("nodeA GetPairedPeer(B): %v", err)
	}
	legacyRec.MyGoNodeID = ""
	if err := nodeA.Store().UpsertPairedPeer(ctx, legacyRec); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.ProbePeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatalf("ProbePeer(B): %v", err)
	}
	backfilled, err := nodeA.Store().GetPairedPeer(ctx, nodeB.Config().NodeID)
	if err != nil {
		t.Fatal(err)
	}
	if backfilled.NodeID != nodeB.Config().NodeID || backfilled.CertSHA256 != legacyRec.CertSHA256 {
		t.Fatal("legacy NodeID/CertSHA256 mutated during MyGoNodeID backfill")
	}
	if backfilled.MyGoNodeID != "a1b23c4d5e6f7081" {
		t.Fatalf("expected peer MyGoNodeID auto-populated on connect, got %q", backfilled.MyGoNodeID)
	}

	// Verify Fusion sentinels, Fake-IP, link-local, and bare overlay DNS zones are strictly rejected,
	// while valid Channel 3 overlay host FQDNs and IPs remain accepted (#165).
	inEps := []storage.PeerEndpoint{
		{Addr: "100.100.100.1:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "100.100.100.2:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "100.100.100.53:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "198.18.0.10:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "169.254.53.53:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "[fd4d:7947:6f00::1]:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "et.net:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "tail12345.ts.net:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "mygo.internal:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "192.168.1.24:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "workstation.local:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "workstation.tail12345.ts.net:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "workstation.et.net:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "100.88.12.5:42891", Source: storage.EndpointSourcePeerAuto},
		{Addr: "10.144.0.12:42891", Source: storage.EndpointSourcePeerAuto},
	}
	normEps := storage.NormalizePeerEndpoints(inEps)
	gotSet := map[string]bool{}
	for _, ep := range normEps {
		gotSet[ep.Addr] = true
	}
	for _, bad := range []string{
		"100.100.100.1:42891",
		"100.100.100.2:42891",
		"100.100.100.53:42891",
		"198.18.0.10:42891",
		"169.254.53.53:42891",
		"[fd4d:7947:6f00::1]:42891",
		"et.net:42891",
		"tail12345.ts.net:42891",
		"mygo.internal:42891",
	} {
		if gotSet[bad] {
			t.Fatalf("invalid sentinel or bare zone %q was not purged by NormalizePeerEndpoints: %+v", bad, normEps)
		}
	}
	for _, good := range []string{
		"192.168.1.24:42891",
		"workstation.local:42891",
		"workstation.tail12345.ts.net:42891",
		"workstation.et.net:42891",
		"100.88.12.5:42891",
		"10.144.0.12:42891",
	} {
		if !gotSet[good] {
			t.Fatalf("valid Channel 3 endpoint %q was unexpectedly dropped by NormalizePeerEndpoints: %+v", good, normEps)
		}
	}
}
