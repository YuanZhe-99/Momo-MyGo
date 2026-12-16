package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

func TestServerAuthLoopbackRangeAndSecurity(t *testing.T) {
	ctx := context.Background()
	node, err := core.Open(ctx, t.TempDir(), func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = node.Close() })

	srv := New(node)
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
