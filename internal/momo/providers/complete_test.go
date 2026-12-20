package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 220, G: 80, B: 120, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAll29AmaneMakersHavePrefixAndDomain(t *testing.T) {
	if len(AmaneOfficialMakers) != 29 {
		t.Fatalf("AmaneOfficialMakers = %d, want 29", len(AmaneOfficialMakers))
	}
	mapped := map[string]bool{}
	for _, maker := range AmanePrefixToMaker {
		mapped[maker] = true
	}
	for _, maker := range AmaneOfficialMakers {
		if !mapped[maker] {
			t.Errorf("amane maker %q has no prefix entry in AmanePrefixToMaker", maker)
		}
		if dom := AmaneMakerDomains[maker]; dom == "" {
			t.Errorf("amane maker %q has no domain entry in AmaneMakerDomains", maker)
		}
	}
}

func TestStructuredHTMLSearchToDetailEUCJPAndRequireHeader(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><a href="/v/abc123">Result</a></body></html>`))
		case "/v/abc123":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>Ignored</title></head><body>
				<h1>Synthetic Detail Title</h1>
				<table>
					<tr><th>発売日</th><td>2025-10-01</td></tr>
					<tr><th>メーカー</th><td>Studio Harbor</td></tr>
				</table>
			</body></html>`))
		case "/eucjp":
			enc, _, _ := transform.String(japanese.EUCJP.NewEncoder(), `<html><body><h1>東京駅の朝</h1></body></html>`)
			w.Header().Set("Content-Type", "text/html; charset=euc-jp")
			_, _ = w.Write([]byte(enc))
		case "/auth":
			if r.Header.Get("Cookie") == "" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`<html><body><h1>Authorized Profile</h1></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Multi-step search-to-detail + DOM table parsing.
	pSearch := &StructuredHTMLProvider{
		ProviderID:        "test_search",
		Ver:               "1",
		URLTemplate:       srv.URL + "/search?q=%s",
		SearchLinkPattern: regexp.MustCompile(`href=["'](/v/[A-Za-z0-9]+)["']`),
		Client:            srv.Client(),
	}
	cand, err := pSearch.Lookup(ctx, LookupQuery{Code: "TST-001"})
	if err != nil {
		t.Fatalf("search-to-detail Lookup: %v", err)
	}
	if cand.Title != "Synthetic Detail Title" || cand.ReleaseDate != "2025-10-01" || cand.Studio != "Studio Harbor" {
		t.Fatalf("unexpected candidate: %+v", cand)
	}

	// EUC-JP decoding.
	pEUC := &StructuredHTMLProvider{
		ProviderID:  "test_euc",
		Ver:         "1",
		URLTemplate: srv.URL + "/eucjp?%s",
		DecodeEUCJP: true,
		Client:      srv.Client(),
	}
	cEUC, err := pEUC.Lookup(ctx, LookupQuery{Code: "TST-001"})
	if err != nil || cEUC.Title != "東京駅の朝" {
		t.Fatalf("EUC-JP candidate = %+v err=%v", cEUC, err)
	}

	// RequireHeader refuses without cookie without bypassing access controls.
	pAuth := &StructuredHTMLProvider{
		ProviderID:    "test_auth",
		Ver:           "1",
		URLTemplate:   srv.URL + "/auth?%s",
		RequireHeader: true,
		Client:        srv.Client(),
	}
	if _, err := pAuth.Lookup(ctx, LookupQuery{Code: "TST-001"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized without header, got %v", err)
	}
}

func TestDownloadImageAssetAndFetchCoverAvatarFieldsAndRetry(t *testing.T) {
	ctx := context.Background()
	pngBytes := tinyPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cover.png", "/avatar.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/bad.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		case "/custom/CUS-009.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"title":        "Custom API Title",
				"studio":       "Custom Studio",
				"synopsis":     "Custom Synopsis",
				"cover_url":    "http://" + r.Host + "/cover.png",
				"performers":   []string{"New Actress"},
				"release_date": "2026-01-05",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	assetsDir := t.TempDir()
	saved, err := DownloadImageAsset(ctx, srv.Client(), nil, assetsDir, srv.URL+"/cover.png", "cover")
	if err != nil || saved == "" {
		t.Fatalf("DownloadImageAsset(png) = %q, %v", saved, err)
	}
	if _, err := os.Stat(filepath.Join(assetsDir, saved)); err != nil {
		t.Fatalf("saved asset missing: %v", err)
	}
	if _, err := DownloadImageAsset(ctx, srv.Client(), nil, assetsDir, srv.URL+"/bad.html", "cover"); err == nil {
		t.Fatal("expected error for HTML disguised as image")
	}
	if _, err := DownloadImageAsset(ctx, srv.Client(), nil, assetsDir, "file:///etc/passwd", "cover"); err == nil {
		t.Fatal("expected error for file:// scheme")
	}

	// Engine persistence of CoverAsset + PerformerAvatars + ModeFields + OnlyProviderID + custom endpoint.
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	eng.SetHTTPClient(srv.Client())
	_ = st.SetFetchProviderEndpoint(ctx, "custom", srv.URL+"/custom")
	_ = st.UpdateFetchProvider(ctx, "custom", true, 50, "unverified", 0, "")
	eng.Register(&JSONCatalogProvider{
		ProviderID: "custom",
		Ver:        "1",
		BaseURLFn:  func() string { return eng.Endpoint("custom") },
		Client:     srv.Client(),
	})
	_ = eng.SyncCustomEndpoints(ctx)

	// Register a stub people provider supplying an avatar for "New Actress".
	eng.Register(&stubAvatarProvider{url: srv.URL + "/avatar.png"})
	_ = st.UpdateFetchProvider(ctx, "people", true, 80, "unverified", 0, "")

	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "CUS-009")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "CUS-009", Title: "", Source: storage.SourceFetch,
	})
	// ModeFields updating only title must leave synopsis empty.
	upd, _, _, err := eng.FetchWorkWithOptions(ctx, mid, FetchOptions{
		Mode:   ModeFields,
		Fields: []string{"title"},
	})
	if err != nil || !upd {
		t.Fatalf("FetchWorkWithOptions(ModeFields) = %v err=%v", upd, err)
	}
	w, _ := st.GetWork(ctx, mid)
	if w.Title != "Custom API Title" || w.Synopsis != "" {
		t.Fatalf("ModeFields mismatch: title=%q synopsis=%q", w.Title, w.Synopsis)
	}

	// Single-provider retry on "custom" with DownloadMedia fills synopsis, cover, and performer.
	upd, _, _, err = eng.FetchWorkWithOptions(ctx, mid, FetchOptions{
		Mode:           ModeFillMissing,
		OnlyProviderID: "custom",
		DownloadMedia:  true,
	})
	if err != nil || !upd {
		t.Fatalf("FetchWorkWithOptions(retry custom) = %v err=%v", upd, err)
	}
	w, _ = st.GetWork(ctx, mid)
	if w.Synopsis != "Custom Synopsis" || w.CoverAsset == "" {
		t.Fatalf("expected synopsis and CoverAsset after custom retry: %+v", w)
	}

	// Full fill triggers people avatar persistence onto newly created performer.
	_, _, _, _ = eng.FetchWorkWithOptions(ctx, mid, FetchOptions{
		Mode:          ModeFillMissing,
		DownloadMedia: true,
	})
	rel, _ := st.GetWorkRelations(ctx, mid)
	if len(rel.Performers) == 0 || rel.Performers[0].AvatarAsset == "" {
		t.Fatalf("expected performer avatar persisted, got %+v", rel.Performers)
	}
}

type stubAvatarProvider struct{ url string }

func (s *stubAvatarProvider) ID() string                    { return "people" }
func (s *stubAvatarProvider) Version() string               { return "1" }
func (s *stubAvatarProvider) SupportsNamespace(string) bool { return true }
func (s *stubAvatarProvider) Lookup(_ context.Context, _ LookupQuery) (Candidate, error) {
	return Candidate{
		ProviderID:       "people",
		Confidence:       0.9,
		PerformerAvatars: map[string]string{"New Actress": s.url},
	}, nil
}
