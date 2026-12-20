package momo

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/YuanZhe-99/MyGo-MediaCore/server"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

func TestServerAuthLoopbackRangeAndSecurity(t *testing.T) {
	ctx := context.Background()
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	srv := newTestAPI(t, node)
	if err := srv.Start("0.0.0.0:0"); err == nil {
		t.Fatal("expected non-loopback bind to be refused while remote access is disabled")
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start loopback: %v", err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	base := "http://" + srv.Addr()

	// Unauthenticated request must return 401.
	resp, err := http.Get(base + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", resp.StatusCode)
	}

	doReq := func(method, path string, body any, extraHdr map[string]string) *http.Response {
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
		for k, v := range extraHdr {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// Create library & register work with real synthetic file.
	root := t.TempDir()
	res := doReq(http.MethodPost, "/api/v1/libraries", core.CreateLibraryInput{Name: "API Lib", Roots: []string{root}}, nil)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("POST /libraries = %d, want 201", res.StatusCode)
	}
	var libResp struct {
		LibraryID identity.LibraryID `json:"LibraryID"`
	}
	_ = json.NewDecoder(res.Body).Decode(&libResp)
	res.Body.Close()

	sample := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.WriteFile(filepath.Join(root, "MOMO-104.mp4"), sample, 0o600); err != nil {
		t.Fatal(err)
	}
	w, ed, mf, err := node.RegisterWork(ctx, core.RegisterWorkInput{
		LibraryID: libResp.LibraryID, RawCode: "MOMO-104.mp4", Title: "Summer Harbor Walk",
		EditionLabel: "Original", CutKind: identity.CutStandard, DurationMs: 6000_000,
		RootPath: root, RelPath: "MOMO-104.mp4", VideoCodec: "av1", Container: "mp4", SizeBytes: int64(len(sample)),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Lock field and update progress via API.
	res = doReq(http.MethodPost, "/api/v1/works/"+string(w.MediaID)+"/locks", map[string]any{"field": "title", "locked": true}, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST locks = %d, want 200", res.StatusCode)
	}
	res = doReq(http.MethodPost, "/api/v1/editions/"+string(ed.EditionID)+"/progress", map[string]any{
		"mediaId": w.MediaID, "positionMs": 120000, "durationMs": 6000000, "completed": false,
	}, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST progress = %d, want 200", res.StatusCode)
	}

	// Paginated catalog check.
	res = doReq(http.MethodGet, "/api/v1/catalog?page=1&pageSize=10&q=MOMO-104", nil, nil)
	var cat core.CatalogSummaryPage
	_ = json.NewDecoder(res.Body).Decode(&cat)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || cat.Total != 1 || len(cat.Items) != 1 {
		t.Fatalf("GET catalog = %d %+v", res.StatusCode, cat)
	}

	// HTTP Range streaming by FileID -> 206 Partial Content.
	res = doReq(http.MethodGet, "/api/v1/files/"+string(mf.FileID)+"/stream", nil, map[string]string{"Range": "bytes=0-9"})
	chunk, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || string(chunk) != "0123456789" {
		t.Fatalf("Range stream = %d %q, want 206 '0123456789'", res.StatusCode, string(chunk))
	}

	// Hostile FileIDs must be rejected.
	for _, bad := range []string{"..%2f..%2fetc%2fpasswd", "not-a-hex-id", string(identity.NewFileID())} {
		res = doReq(http.MethodGet, "/api/v1/files/"+bad+"/stream", nil, nil)
		res.Body.Close()
		if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusPartialContent {
			t.Fatalf("hostile FileID %q unexpectedly succeeded with %d", bad, res.StatusCode)
		}
	}
}

func TestServerWorkflow02ScanEntitiesEditNFOAndAssets(t *testing.T) {
	ctx := context.Background()
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	srv := newTestAPI(t, node)
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	base := "http://" + srv.Addr()
	doReq := func(method, path string, body any) *http.Response {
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
		return res
	}

	// Build a synthetic library with video, NFO, and companion cover.
	root := t.TempDir()
	workDir := filepath.Join(root, "MOMO-202")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "MOMO-202.mp4"), []byte("synthetic-mp4-payload-202"), 0o600); err != nil {
		t.Fatal(err)
	}
	nfoXML := `<?xml version="1.0" encoding="utf-8"?>
<movie>
  <num>MOMO-202</num>
  <title>Harbor Lanterns</title>
  <studio>North Studio</studio>
  <set><name>Harbor Series</name></set>
  <premiered>2026-08-01</premiered>
  <plot>Original synthetic plot.</plot>
  <actor><name>Alice A</name></actor>
  <actor><name>Alice Alias</name></actor>
  <tag>Calm</tag>
</movie>`
	if err := os.WriteFile(filepath.Join(workDir, "MOMO-202.nfo"), []byte(nfoXML), 0o600); err != nil {
		t.Fatal(err)
	}
	// Minimal PNG header bytes as synthetic companion poster.
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	if err := os.WriteFile(filepath.Join(workDir, "poster.png"), pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Scan API Lib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}

	// Trigger scan via POST /api/v1/libraries/{id}/scan.
	res := doReq(http.MethodPost, "/api/v1/libraries/"+string(lib.LibraryID)+"/scan", nil)
	var scanRep struct {
		ScannedFiles int `json:"scannedFiles"`
		AddedWorks   int `json:"addedWorks"`
	}
	_ = json.NewDecoder(res.Body).Decode(&scanRep)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || scanRep.ScannedFiles != 1 || scanRep.AddedWorks != 1 {
		t.Fatalf("scan = %d %+v, want 200 scanned=1 added=1", res.StatusCode, scanRep)
	}

	// List performers and merge duplicate performer via API.
	res = doReq(http.MethodGet, "/api/v1/entities?kind=performer", nil)
	var entResp struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
		Total int `json:"total"`
	}
	_ = json.NewDecoder(res.Body).Decode(&entResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || entResp.Total != 2 {
		t.Fatalf("GET entities = %d total=%d, want 2", res.StatusCode, entResp.Total)
	}
	res = doReq(http.MethodPost, "/api/v1/entities/merge", map[string]any{
		"kind": "performer", "targetId": entResp.Items[0].ID, "sourceId": entResp.Items[1].ID,
	})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST merge = %d, want 200", res.StatusCode)
	}

	// Facet query by performerId.
	res = doReq(http.MethodGet, "/api/v1/catalog?performerId="+entResp.Items[0].ID, nil)
	var cat core.CatalogSummaryPage
	_ = json.NewDecoder(res.Body).Decode(&cat)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || cat.Total != 1 || cat.Items[0].CoverAsset == "" {
		t.Fatalf("facet catalog = %d %+v", res.StatusCode, cat)
	}
	mid := cat.Items[0].MediaID
	cover := cat.Items[0].CoverAsset

	// Serve cached cover asset, and reject traversal attempts.
	res = doReq(http.MethodGet, "/api/v1/assets/"+cover, nil)
	gotAsset, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(gotAsset, pngBytes) {
		t.Fatalf("GET asset = %d len=%d", res.StatusCode, len(gotAsset))
	}
	res = doReq(http.MethodGet, "/api/v1/assets/..%2fnode.json", nil)
	res.Body.Close()
	if res.StatusCode == http.StatusOK {
		t.Fatalf("path traversal asset request unexpectedly succeeded")
	}

	// Edit metadata with LockEdited=true.
	res = doReq(http.MethodPatch, "/api/v1/works/"+string(mid), core.EditWorkInput{
		Title:      "Harbor Lanterns (Director Cut)",
		Synopsis:   "Edited synopsis.",
		LockEdited: true,
	})
	var detail core.WorkDetail
	_ = json.NewDecoder(res.Body).Decode(&detail)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || detail.Work.Title != "Harbor Lanterns (Director Cut)" || len(detail.LockedFields) < 2 {
		t.Fatalf("PATCH work = %d title=%q locks=%v", res.StatusCode, detail.Work.Title, detail.LockedFields)
	}

	// Export NFO: first call without overwrite must return 409 Conflict because MOMO-202.nfo exists.
	res = doReq(http.MethodPost, "/api/v1/works/"+string(mid)+"/nfo", map[string]any{"overwrite": false})
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("POST nfo no-overwrite = %d, want 409", res.StatusCode)
	}
	// With overwrite=true it succeeds and writes the updated title.
	res = doReq(http.MethodPost, "/api/v1/works/"+string(mid)+"/nfo", map[string]any{"overwrite": true})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST nfo overwrite = %d, want 200", res.StatusCode)
	}
	rawNFO, err := os.ReadFile(filepath.Join(workDir, "MOMO-202.nfo"))
	if err != nil || !bytes.Contains(rawNFO, []byte("Harbor Lanterns (Director Cut)")) {
		t.Fatalf("exported NFO missing edited title: %v %s", err, string(rawNFO))
	}
}

func TestServerWorkflow03SourcesFetchReviewOrganizeUndoAndTasks(t *testing.T) {
	ctx := context.Background()
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	srv := newTestAPI(t, node)
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	base := "http://" + srv.Addr()
	doReq := func(method, path string, body any) *http.Response {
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
		return res
	}

	root := t.TempDir()
	incoming := filepath.Join(root, "incoming")
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "MOMO-404.mp4"), []byte("synthetic-mp4-404"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "MOMO-404.nfo"), []byte(`<movie><num>MOMO-404</num><title>Autumn Pier</title><studio>Harbor Studio</studio><premiered>2026-10-01</premiered></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}

	lib, err := node.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Auto Lib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := node.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}

	// 1. Sources endpoint returns 8-category Peach matrix; toggling amane_opt persists.
	res := doReq(http.MethodGet, "/api/v1/sources", nil)
	var srcResp struct {
		Sources []struct {
			ProviderID string `json:"providerId"`
			Enabled    bool   `json:"enabled"`
		} `json:"sources"`
	}
	_ = json.NewDecoder(res.Body).Decode(&srcResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(srcResp.Sources) != 9 {
		t.Fatalf("GET /sources = %d len=%d, want 9", res.StatusCode, len(srcResp.Sources))
	}
	res = doReq(http.MethodPatch, "/api/v1/sources/amane_opt", map[string]any{"enabled": true, "priority": 50})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /sources/amane_opt = %d, want 200", res.StatusCode)
	}

	// 2. Dry Run plan -> Apply -> Undo via HTTP API.
	res = doReq(http.MethodPost, "/api/v1/organize/plan", map[string]any{
		"libraryId": lib.LibraryID,
		"template":  "{Year}/{Studio}/{Code} - {Title}/{Code}.{Ext}",
	})
	var planResp struct {
		ReadyCount int `json:"readyCount"`
	}
	_ = json.NewDecoder(res.Body).Decode(&planResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || planResp.ReadyCount != 1 {
		t.Fatalf("POST /organize/plan = %d ready=%d, want 1", res.StatusCode, planResp.ReadyCount)
	}

	res = doReq(http.MethodPost, "/api/v1/organize/apply", map[string]any{
		"libraryId": lib.LibraryID,
		"template":  "{Year}/{Studio}/{Code} - {Title}/{Code}.{Ext}",
	})
	var batchResp struct {
		BatchID    string `json:"batchId"`
		MovedCount int    `json:"movedCount"`
	}
	_ = json.NewDecoder(res.Body).Decode(&batchResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || batchResp.MovedCount != 1 || batchResp.BatchID == "" {
		t.Fatalf("POST /organize/apply = %d %+v", res.StatusCode, batchResp)
	}

	// Undo restores the original file location.
	res = doReq(http.MethodPost, "/api/v1/organize/batches/"+batchResp.BatchID+"/undo", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST /organize/undo = %d, want 200", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(incoming, "MOMO-404.mp4")); err != nil {
		t.Fatalf("Undo did not restore original video: %v", err)
	}

	// 3. Tasks endpoint lists the completed organize task and Clear removes it.
	res = doReq(http.MethodGet, "/api/v1/tasks", nil)
	var taskResp struct {
		Tasks []struct {
			TaskID string `json:"taskId"`
			Status string `json:"status"`
		} `json:"tasks"`
	}
	_ = json.NewDecoder(res.Body).Decode(&taskResp)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(taskResp.Tasks) == 0 {
		t.Fatalf("GET /tasks = %d len=%d", res.StatusCode, len(taskResp.Tasks))
	}
	res = doReq(http.MethodPost, "/api/v1/tasks/clear", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST /tasks/clear = %d, want 200", res.StatusCode)
	}
}

// newTestAPI mounts the same authenticated host routes as the application.
func newTestAPI(t *testing.T, n *core.Node) *server.Server {
	t.Helper()
	srv, err := NewServer(n, "")
	if err != nil {
		t.Fatal(err)
	}
	return srv
}
