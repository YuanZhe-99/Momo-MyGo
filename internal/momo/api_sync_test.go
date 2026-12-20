package momo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"github.com/YuanZhe-99/MyGo-MediaCore/server"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/safefs"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func startTestServer(t *testing.T, n *core.Node) (*server.Server, func(method, path string, body any) *http.Response) {
	t.Helper()
	srv := newTestAPI(t, n)
	srv.SSEKeepalive = 40 * time.Millisecond
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	base := "http://" + srv.Addr()
	do := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(context.Background(), method, base+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+srv.Token())
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	return srv, do
}

func TestServerSyncRoutesAndErrorMapping(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clk := func() time.Time { return now }

	nodeA, err := core.Open(ctx, t.TempDir(), clk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeA.Close() })
	nodeB, err := core.Open(ctx, t.TempDir(), clk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	_ = nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0")
	_ = nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0")
	inv, _ := nodeB.CreatePairingInvite(ctx)
	if _, err := nodeA.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	_ = nodeB.Store().TouchPeerSeen(ctx, nodeA.Config().NodeID, nodeA.PeerListenAddr())

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := nodeA.CreateLibrary(ctx, core.CreateLibraryInput{Name: "MainA", Roots: []string{rootA}})
	libB, _ := nodeB.CreateLibrary(ctx, core.CreateLibraryInput{Name: "MainB", Roots: []string{rootB}})

	_, doA := startTestServer(t, nodeA)

	// Invalid mode -> 400.
	res := doA(http.MethodPut, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID), map[string]any{"mode": "bogus"})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid mode status = %d, want 400", res.StatusCode)
	}

	// Valid mode on A while B is off -> PlanInitialSync returns 403.
	res = doA(http.MethodPut, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID), map[string]any{"mode": "sync", "remoteLibraryId": libB.LibraryID})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("set sync mode status = %d, want 200", res.StatusCode)
	}
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID)+"/plan", map[string]any{"mode": "merge", "remoteLibraryId": libB.LibraryID})
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("plan while B off status = %d, want 403", res.StatusCode)
	}

	// Start with unknown planId -> 404.
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID)+"/start", map[string]any{"planId": "nonexistent"})
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown planId status = %d, want 404", res.StatusCode)
	}

	// Enable B -> remote-libraries returns libB without root_path.
	if _, err := nodeB.SetPeerLibrarySyncMode(ctx, libB.LibraryID, nodeA.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false); err != nil {
		t.Fatal(err)
	}
	res = doA(http.MethodGet, "/api/v1/peers/"+string(nodeB.Config().NodeID)+"/remote-libraries", nil)
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(raw), string(libB.LibraryID)) || strings.Contains(string(raw), rootB) {
		t.Fatalf("remote-libraries = %d body=%s", res.StatusCode, string(raw))
	}

	// Seed files on both, plan, mutate B, start -> 409 plan_stale.
	_ = os.WriteFile(filepath.Join(rootA, "SRV-001.mp4"), []byte("payload-a"), 0o600)
	_ = os.WriteFile(filepath.Join(rootB, "SRV-002.mp4"), []byte("payload-b"), 0o600)
	_, _ = nodeA.ScanLibrary(ctx, libA.LibraryID)
	_, _ = nodeB.ScanLibrary(ctx, libB.LibraryID)
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID)+"/plan", map[string]any{"mode": "merge", "remoteLibraryId": libB.LibraryID})
	var plan peersync.InitialSyncPlan
	_ = json.NewDecoder(res.Body).Decode(&plan)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || plan.PlanID == "" {
		t.Fatalf("plan status = %d plan=%+v", res.StatusCode, plan)
	}
	_ = os.WriteFile(filepath.Join(rootB, "SRV-003.mp4"), []byte("payload-c"), 0o600)
	_, _ = nodeB.ScanLibrary(ctx, libB.LibraryID)
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID)+"/start", map[string]any{"planId": plan.PlanID})
	raw, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "plan_stale") {
		t.Fatalf("stale plan = %d body=%s, want 409 plan_stale", res.StatusCode, string(raw))
	}

	// Trip guard on A -> /sync/now returns 423 Locked with guard payload.
	_, err = nodeA.PeerSync().TripLibraryGuard(ctx, libA.LibraryID, safefs.ReasonRootMissing, "", "", "deadbeef", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/peers/"+string(nodeB.Config().NodeID)+"/sync", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusLocked {
		t.Fatalf("guarded sync status = %d, want 423", res.StatusCode)
	}
	res = doA(http.MethodPost, "/api/v1/sync/libraries/"+string(libA.LibraryID)+"/resume", map[string]any{})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("resume healthy root status = %d, want 200", res.StatusCode)
	}

	// Device sync settings & overview.
	res = doA(http.MethodPut, "/api/v1/sync/settings", map[string]any{"deleteRecoveryDays": 30, "pauseWhilePlaying": false})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT /sync/settings = %d", res.StatusCode)
	}
	res = doA(http.MethodGet, "/api/v1/sync/overview", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /sync/overview = %d", res.StatusCode)
	}
}

func TestServerMissingRoutesHardeningFiltersRedactionAndSSEKeepalive(t *testing.T) {
	ctx := context.Background()
	n, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close() })
	srv, do := startTestServer(t, n)

	root1 := t.TempDir()
	root2 := t.TempDir()
	lib1, _ := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Lib1", Roots: []string{root1}})
	lib2, _ := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Lib2", Roots: []string{root2}})

	// Seed works in lib1 (h264) and lib2 (av1).
	_ = os.WriteFile(filepath.Join(root1, "CAT-001.mp4"), []byte("a"), 0o600)
	_ = os.WriteFile(filepath.Join(root2, "CAT-002.mkv"), []byte("b"), 0o600)
	w1, ed1, _, _ := n.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: lib1.LibraryID, RawCode: "CAT-001", Title: "One",
		RootPath: root1, RelPath: "CAT-001.mp4", VideoCodec: "h264", Container: "mp4", SizeBytes: 1,
	})
	_, _, _, _ = n.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: lib2.LibraryID, RawCode: "CAT-002", Title: "Two",
		RootPath: root2, RelPath: "CAT-002.mkv", VideoCodec: "av1", Container: "mkv", SizeBytes: 1,
	})

	// Catalog filters: libraryId, videoCodec, availableOnly, nodeId.
	res := do(http.MethodGet, "/api/v1/catalog?libraryId="+string(lib1.LibraryID), nil)
	var cat core.CatalogSummaryPage
	_ = json.NewDecoder(res.Body).Decode(&cat)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(cat.Items) != 1 || cat.Items[0].Code != "CAT-001" {
		t.Fatalf("catalog libraryId filter = %d %+v", res.StatusCode, cat.Items)
	}
	res = do(http.MethodGet, "/api/v1/catalog?videoCodec=av1&availableOnly=1", nil)
	_ = json.NewDecoder(res.Body).Decode(&cat)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(cat.Items) != 1 || cat.Items[0].Code != "CAT-002" {
		t.Fatalf("catalog videoCodec=av1 filter = %d %+v", res.StatusCode, cat.Items)
	}
	res = do(http.MethodGet, "/api/v1/catalog?nodeId=not-a-valid-id", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid nodeId status = %d, want 400", res.StatusCode)
	}

	// Library CRUD: PATCH, PUT template, POST/DELETE roots, fetch-providers, DELETE library.
	res = do(http.MethodPatch, "/api/v1/libraries/"+string(lib1.LibraryID), map[string]any{"name": "Lib1Renamed"})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH library = %d", res.StatusCode)
	}
	res = do(http.MethodPut, "/api/v1/libraries/"+string(lib1.LibraryID)+"/template", map[string]any{"template": "{Code}/{Code}.{Ext}"})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT template = %d", res.StatusCode)
	}
	extraRoot := t.TempDir()
	res = do(http.MethodPost, "/api/v1/libraries/"+string(lib1.LibraryID)+"/roots", map[string]any{"rootPath": extraRoot})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST roots = %d", res.StatusCode)
	}
	res = do(http.MethodDelete, "/api/v1/libraries/"+string(lib1.LibraryID)+"/roots", map[string]any{"rootPath": extraRoot})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DELETE roots = %d", res.StatusCode)
	}
	res = do(http.MethodPut, "/api/v1/libraries/"+string(lib1.LibraryID)+"/fetch-providers", map[string]any{"providers": []map[string]any{}})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT fetch-providers = %d", res.StatusCode)
	}
	res = do(http.MethodGet, "/api/v1/libraries/"+string(lib1.LibraryID)+"/fetch-providers", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET fetch-providers = %d", res.StatusCode)
	}

	// History, favorites, custom lists, items, and entity aliases.
	_, _ = n.UpdateEditionProgress(ctx, w1.MediaID, ed1.EditionID, 12000, 60000, false)
	_, _ = n.SetFavorite(ctx, w1.MediaID, true, 5, "great")
	res = do(http.MethodGet, "/api/v1/history", nil)
	var histResp struct {
		Items []storage.WatchHistoryEntry `json:"items"`
	}
	_ = json.NewDecoder(res.Body).Decode(&histResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(histResp.Items) != 1 {
		t.Fatalf("GET /history = %d len=%d", res.StatusCode, len(histResp.Items))
	}
	res = do(http.MethodDelete, "/api/v1/history", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /history = %d", res.StatusCode)
	}
	res = do(http.MethodGet, "/api/v1/favorites", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /favorites = %d", res.StatusCode)
	}
	res = do(http.MethodPost, "/api/v1/lists", map[string]any{"name": "Weekend"})
	var created storage.CustomList
	_ = json.NewDecoder(res.Body).Decode(&created)
	res.Body.Close()
	if res.StatusCode != http.StatusCreated || created.ListID == "" {
		t.Fatalf("POST /lists = %d %+v", res.StatusCode, created)
	}
	res = do(http.MethodPost, "/api/v1/lists/"+created.ListID+"/items", map[string]any{"mediaId": w1.MediaID})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST /lists/{id}/items = %d", res.StatusCode)
	}
	res = do(http.MethodDelete, "/api/v1/lists/"+created.ListID+"/items/"+string(w1.MediaID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /lists/{id}/items/{mid} = %d", res.StatusCode)
	}
	res = do(http.MethodDelete, "/api/v1/lists/"+created.ListID, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /lists/{id} = %d", res.StatusCode)
	}
	_, _ = n.EditWorkMetadata(ctx, w1.MediaID, core.EditWorkInput{StudioName: "Kaze"})
	res = do(http.MethodPost, "/api/v1/entities/aliases", map[string]any{"kind": storage.EntityStudio, "name": "Kaze", "alias": "Kaze Pictures"})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST /entities/aliases = %d", res.StatusCode)
	}

	// Peach discover missing -> 404; fetch batch undo endpoint mounted.
	res = do(http.MethodPost, "/api/v1/migrate/peach/discover", map[string]any{"path": filepath.Join(t.TempDir(), "nope")})
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("peach discover missing = %d, want 404", res.StatusCode)
	}
	res = do(http.MethodPost, "/api/v1/fetch/batches/missing-batch/undo", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusBadRequest {
		t.Fatalf("fetch batch undo = %d", res.StatusCode)
	}

	// Optimizer hardening & device-settings.
	res = do(http.MethodGet, "/api/v1/optimizer/policies/not-valid", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid optimizer libraryId = %d, want 400", res.StatusCode)
	}
	res = do(http.MethodPost, "/api/v1/optimizer/run", map[string]any{"libraryId": "bad-id"})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid optimizer run libraryId = %d, want 400", res.StatusCode)
	}
	oversized := `{"profile":"` + strings.Repeat("a", 70<<10) + `"}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+srv.Addr()+"/api/v1/optimizer/policies/"+string(lib1.LibraryID), strings.NewReader(oversized))
	req.Header.Set("Authorization", "Bearer "+srv.Token())
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("oversized optimizer policy = %d, want 400", res.StatusCode)
	}
	res = do(http.MethodPut, "/api/v1/optimizer/device-settings", map[string]any{"maxThreads": 3, "onlyOnAc": true})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT /optimizer/device-settings = %d", res.StatusCode)
	}

	// Error redaction strips raw host paths.
	res = do(http.MethodPost, "/api/v1/libraries", map[string]any{"name": "Bad", "roots": []string{`C:\Users\secretuser\missing`}})
	errBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if strings.Contains(string(errBody), "secretuser") {
		t.Fatalf("error response leaked raw path: %s", string(errBody))
	}

	// DELETE library returns 200 and preserves files on disk.
	res = do(http.MethodDelete, "/api/v1/libraries/"+string(lib2.LibraryID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DELETE library = %d", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root2, "CAT-002.mkv")); err != nil {
		t.Fatalf("DELETE library removed video file: %v", err)
	}

	// SSE keepalive comment tick arrives within 500ms.
	sseCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	sreq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, "http://"+srv.Addr()+"/api/v1/events", nil)
	sreq.Header.Set("Authorization", "Bearer "+srv.Token())
	sresp, err := http.DefaultClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	defer sresp.Body.Close()
	sc := bufio.NewScanner(sresp.Body)
	sawKeepalive := false
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == ": keepalive" {
			sawKeepalive = true
			break
		}
	}
	if !sawKeepalive {
		t.Fatalf("expected SSE : keepalive tick, err=%v", sc.Err())
	}
}
