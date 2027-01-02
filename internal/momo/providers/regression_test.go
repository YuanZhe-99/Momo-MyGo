package providers

import (
	"context"
	"encoding/json"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestAmaneResolveMakerAndFiveDigitCID(t *testing.T) {
	p := &AmaneOfficialProvider{}
	cases := []struct {
		code       string
		wantMaker  string
		wantDomain string
	}{
		{"T28-612", "TOSATSU", "tosatsu.jp"},
		{"T28612", "TOSATSU", "tosatsu.jp"},
		{"t28-042", "TOSATSU", "tosatsu.jp"},
		{"MEYD2-001", "TAMEIKEGORO", "tameikegoro.jp"},
		{"MEYD2001", "TAMEIKEGORO", "tameikegoro.jp"},
		{"MEYD-123", "TAMEIKEGORO", "tameikegoro.jp"},
		{"PPPD-001", "OPPAI", "oppai-av.com"},
		{"SSIS-001", "S1", "s1s1s1.com"},
		{"SSIS001", "S1", "s1s1s1.com"},
		{"UNKNOWN-001", "", ""},
		{"T2-001", "", ""},
	}
	for _, tc := range cases {
		maker, dom := p.ResolveMaker(tc.code)
		if maker != tc.wantMaker || dom != tc.wantDomain {
			t.Errorf("ResolveMaker(%q) = (%q, %q), want (%q, %q)", tc.code, maker, dom, tc.wantMaker, tc.wantDomain)
		}
	}

	cidCases := []struct {
		code        string
		knownPrefix string
		want        string
	}{
		{"SSIS-1", "", "ssis00001"},
		{"SSIS-001", "", "ssis00001"},
		{"SSIS-12345", "", "ssis12345"},
		{"SSIS-123456", "", "ssis123456"},
		{"T28-612", "T28", "t2800612"},
		{"T28-612", "", "t2800612"},
		{"T28612", "T28", "t2800612"},
		{"T28612", "", "t2800612"},
		{"MEYD2-001", "MEYD2", "meyd200001"},
		{"MEYD-200", "MEYD", "meyd00200"},
		{"ssis001", "", "ssis00001"},
	}
	for _, tc := range cidCases {
		if got := formatDMMCID(tc.code, tc.knownPrefix); got != tc.want {
			t.Errorf("formatDMMCID(%q, %q) = %q, want %q", tc.code, tc.knownPrefix, got, tc.want)
		}
	}

	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte(`<html><body><h1>Synthetic Amane</h1></body></html>`))
	}))
	defer srv.Close()
	amane := &AmaneOfficialProvider{BaseURLOverride: srv.URL, Client: srv.Client()}
	for _, code := range []string{"SSIS-001", "T28-612", "MEYD2-001"} {
		if _, err := amane.Lookup(context.Background(), LookupQuery{Namespace: identity.NamespaceStandard, Code: code}); err != nil {
			t.Fatalf("amane.Lookup(%s): %v", code, err)
		}
	}
	wantPaths := []string{"/works/detail/ssis00001/", "/works/detail/t2800612/", "/works/detail/meyd200001/"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("amane requested paths = %v, want %v", paths, wantPaths)
	}
}

func TestGfriendsLargeIndexExtensionsAndEscaping(t *testing.T) {
	ctx := context.Background()
	entries := map[string]string{
		"Alpha One.jpg":     "Alpha One.jpg?t=100",
		"Beta Two.JPG":      "Beta Two.JPG",
		"Gamma Three.jpeg":  "Gamma#Three.jpeg?t=2",
		"Delta Four.png":    "sub/Delta Four.png?t=3",
		"Epsilon Five.webp": "Epsilon%20Five.webp?t=4",
	}
	// Pad beyond the 2 MiB defaultMetadataMaxBytes cap to ensure 32 MiB limit is active.
	padVal := strings.Repeat("x", 1024) + ".jpg"
	for i := 0; i < 2400; i++ {
		entries["pad-"+strings.Repeat("a", 16)+string(rune('0'+i%10))+string(rune('a'+(i/10)%26))+string(rune('A'+(i/260)%26))+".jpg"] = padVal
	}
	payload, err := json.Marshal(map[string]any{
		"Content": map[string]map[string]string{"1-Main": entries},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) <= 2<<20 {
		t.Fatalf("expected test Filetree.json > 2 MiB, got %d bytes", len(payload))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	gf := &GfriendsProvider{IndexURL: srv.URL + "/Filetree.json", BaseURL: srv.URL, Client: srv.Client()}
	cand, err := gf.Lookup(ctx, LookupQuery{
		Performers: []string{"Alpha One", "Beta Two", "Gamma Three", "Delta Four", "Epsilon Five"},
	})
	if err != nil {
		t.Fatalf("GfriendsProvider.Lookup (>2 MiB): %v", err)
	}
	want := map[string]string{
		"Alpha One":    srv.URL + "/Content/1-Main/Alpha%20One.jpg?t=100",
		"Beta Two":     srv.URL + "/Content/1-Main/Beta%20Two.JPG",
		"Gamma Three":  srv.URL + "/Content/1-Main/Gamma%23Three.jpeg?t=2",
		"Delta Four":   srv.URL + "/Content/1-Main/sub/Delta%20Four.png?t=3",
		"Epsilon Five": srv.URL + "/Content/1-Main/Epsilon%20Five.webp?t=4",
	}
	for k, wURL := range want {
		if got := cand.PerformerAvatars[k]; got != wURL {
			t.Errorf("avatar[%q] = %q, want %q", k, got, wURL)
		}
	}
}

func TestStructuredHTMLSoft404QueryEscapeMultiPerformerAndCodeVerify(t *testing.T) {
	ctx := context.Background()
	var seenQueries []string
	var seenPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.RawPath)
		seenQueries = append(seenQueries, r.URL.RawQuery)
		switch r.URL.Path {
		case "/soft404":
			_, _ = w.Write([]byte(`<html><body><p>Item no longer available</p></body></html>`))
		case "/broken-jsonld":
			_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">{broken json</script></head><body></body></html>`))
		case "/perf":
			name := r.URL.Query().Get("search_word")
			switch name {
			case "First Missing":
				http.NotFound(w, r)
			case "Second Found":
				_, _ = w.Write([]byte(`<html><head><meta property="og:image" content="https://example.invalid/p2.jpg"></head></html>`))
			case "Third & Fourth":
				_, _ = w.Write([]byte(`<html><head><meta property="og:image" content="https://example.invalid/p3.jpg"></head></html>`))
			default:
				http.NotFound(w, r)
			}
		case "/javdb/search":
			q := r.URL.Query().Get("q")
			if q == "MISS-001" {
				_, _ = w.Write([]byte(`<a href="/v/wrong">1</a>`))
				return
			}
			if q == "NOPARSE-001" {
				_, _ = w.Write([]byte(`<a href="/v/plain">1</a>`))
				return
			}
			_, _ = w.Write([]byte(`<a href="/v/wrong">1</a><a href="/v/right">2</a>`))
		case "/v/wrong":
			_, _ = w.Write([]byte(`<html><body><h1>SSIS-002 Wrong Release</h1><strong>番號:</strong><span class="value">SSIS-002</span></body></html>`))
		case "/v/right":
			_, _ = w.Write([]byte(`<html><body><h1>SSIS-001 Right Release</h1><strong>番號:</strong><span class="value">SSIS-001</span></body></html>`))
		case "/v/plain":
			_, _ = w.Write([]byte(`<html><body><h1>Untitled Catalog Entry</h1></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 200-OK without structured title -> ErrNotFound (not ErrLayoutChanged).
	pSoft := &StructuredHTMLProvider{ProviderID: "soft", URLTemplate: srv.URL + "/soft404?id=%s", Client: srv.Client()}
	if _, err := pSoft.Lookup(ctx, LookupQuery{Code: "TST-1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("soft-404 err = %v, want ErrNotFound", err)
	}

	// Malformed JSON-LD with no title -> ErrLayoutChanged.
	pBroken := &StructuredHTMLProvider{ProviderID: "broken", URLTemplate: srv.URL + "/broken-jsonld?id=%s", Client: srv.Client()}
	if _, err := pBroken.Lookup(ctx, LookupQuery{Code: "TST-1"}); !errors.Is(err, ErrLayoutChanged) {
		t.Fatalf("broken JSON-LD err = %v, want ErrLayoutChanged", err)
	}

	// QueryPerformer iterates all performers + QueryEscape protects '&' and spaces.
	seenQueries = nil
	pPerf := &StructuredHTMLProvider{
		ProviderID:     "minnano_av",
		URLTemplate:    srv.URL + "/perf?search_scope=actress&search_word=%s",
		QueryPerformer: true,
		Client:         srv.Client(),
	}
	cand, err := pPerf.Lookup(ctx, LookupQuery{Performers: []string{"First Missing", "Second Found", "Third & Fourth", "second found"}})
	if err != nil {
		t.Fatalf("QueryPerformer Lookup: %v", err)
	}
	if len(cand.PerformerAvatars) != 2 || cand.PerformerAvatars["Second Found"] == "" || cand.PerformerAvatars["Third & Fourth"] == "" {
		t.Fatalf("unexpected PerformerAvatars: %+v", cand.PerformerAvatars)
	}
	joinedQ := strings.Join(seenQueries, "|")
	if !strings.Contains(joinedQ, "search_word=Third+%26+Fourth") {
		t.Fatalf("expected url.QueryEscape in query string, got %q", joinedQ)
	}

	// VerifyCodeMatch skips /v/wrong (SSIS-002) and picks /v/right (SSIS-001).
	pJDB := &StructuredHTMLProvider{
		ProviderID:        "javdb",
		URLTemplate:       srv.URL + "/javdb/search?q=%s&f=all",
		SearchLinkPattern: regexp.MustCompile(`href=["'](/v/[A-Za-z0-9]+)["']`),
		VerifyCodeMatch:   true,
		Client:            srv.Client(),
	}
	jc, err := pJDB.Lookup(ctx, LookupQuery{Code: "SSIS-001"})
	if err != nil || jc.Title != "SSIS-001 Right Release" {
		t.Fatalf("JavDB VerifyCodeMatch = %+v err=%v", jc, err)
	}
	if _, err := pJDB.Lookup(ctx, LookupQuery{Code: "MISS-001"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("JavDB all-mismatch err = %v, want ErrNotFound", err)
	}
	// A search result without any item identity must never become a positive hit.
	pc, err := pJDB.Lookup(ctx, LookupQuery{Code: "NOPARSE-001"})
	if !errors.Is(err, ErrLayoutChanged) || pc.Title != "" {
		t.Fatalf("JavDB unparseable detail = %+v err=%v", pc, err)
	}
}

// TestPartialGeneralMetadata continues for missing fields and stops before contacting unnecessary members.
func TestPartialGeneralMetadata(t *testing.T) {
	first := &countingProvider{id: "r18dev", cand: Candidate{Title: "Fixture", Studio: "Studio A", ReleaseDate: "2025-03-04"}}
	second := &countingProvider{id: "avbase", cand: Candidate{Title: "Other", Studio: "Other", StudioLogoURL: "https://example.invalid/logo.png", Performers: []string{"Fixture B"}}}
	last := &countingProvider{id: "javdb"}
	chain := ChainProvider{ProviderID: "general", MergeMember: mergeGeneralMember, Members: []Provider{first, second, last}}
	c, err := chain.Lookup(t.Context(), LookupQuery{Code: "TEST-104"})
	if err != nil || c.Title != "Fixture" || c.Studio != "Studio A" || c.StudioLogoURL != "" || !reflect.DeepEqual(c.Performers, []string{"Fixture B"}) || last.calls != 0 {
		t.Fatal("lost source precedence or kept querying", err)
	}
	c.Performers = nil
	if !needsMoreMetadata(FetchOptions{}, nil, nil, []Candidate{c}) || needsMoreMetadata(FetchOptions{}, nil, map[string]bool{"performers": true}, []Candidate{c}) {
		t.Fatal("ignored missing or locked credit")
	}
}

// TestCatalogRouting requires local evidence before contacting a manufacturer or date-based catalog.
func TestCatalogRouting(t *testing.T) {
	for _, tc := range []struct {
		site, code, path string
		want             bool
	}{
		{"onepondo", "010126-001", "010126-001.mp4", false},
		{"onepondo", "010126-001", "1pondo/010126-001.mp4", true},
		{"prestige", "ABP-123", "", true}, {"dahlia", "ABP-123", "", false},
		{"faleno", "FSDSS-123", "", true}, {"prestige", "FSDSS-123", "", false},
		{"faleno", "SSIS-123", "", false}, {"dahlia", "TST-123", "", false},
		{"mgstage", "SIRO-123", "", true}, {"mgstage", "300TEST-123", "", true}, {"mgstage", "SSIS-123", "", false},
	} {
		called := false
		cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) { called = true; return nil, ErrNotFound })}
		var p Provider = &StructuredHTMLProvider{ProviderID: tc.site, Client: cli, URLTemplate: "https://example.invalid/%s"}
		if tc.site == "onepondo" {
			p = &OnePondoProvider{Client: cli}
		}
		_, _ = p.Lookup(t.Context(), LookupQuery{Code: tc.code, FilePath: tc.path})
		if called != tc.want {
			t.Errorf("%s/%s sent=%v", tc.site, tc.code, called)
		}
	}
}

// TestSourceIdentity guards explicit article, catalog and performer evidence before merging fields.
func TestSourceIdentity(t *testing.T) {
	for _, tc := range []struct {
		site, body string
		want       error
	}{
		{"r18dev", `{"dvd_id":"TEST-902","title_ja":"Unrelated"}`, ErrNotFound},
		{"r18dev", `{"content_id":"test00902","title_ja":"Unrelated"}`, ErrNotFound},
		{"r18dev", `{"content_id":"test00901","title_ja":"Fixture"}`, nil},
		{"r18dev", `{"title_ja":"Unknown"}`, ErrLayoutChanged},
		{"dmm", `<script type="application/ld+json">{"name":"Unrelated","sku":"test00902"}</script>`, ErrNotFound},
		{"dmm", `<script type="application/ld+json">{"name":"Fixture","sku":"test00901"}</script>`, nil},
		{"dmm", `<script type="application/ld+json">{"name":"Fixture","sku":"test00901","productID":"test00902"}</script>`, ErrNotFound},
		{"javbus", `<h1>TEST-902 Unrelated</h1>`, ErrNotFound},
		{"minnano_av", `<a href="/actress1.html">Unrelated</a><h1>Another Person</h1><meta property="og:image" content="https://example.invalid/a.jpg">`, ErrNotFound},
	} {
		t.Run(tc.site, func(t *testing.T) {
			cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			p := &StructuredHTMLProvider{ProviderID: tc.site, Client: cli, URLTemplate: "https://example.invalid/%s"}
			if tc.site == "dmm" {
				p.CodeTransform = func(c string) string { return formatDMMCID(c, "") }
			}
			if tc.site == "minnano_av" {
				p.QueryPerformer = true
				p.SearchLinkPattern = regexp.MustCompile(`href="(/actress\d+\.html)"`)
			}
			var provider Provider = p
			if tc.site == "r18dev" {
				provider = &R18DevProvider{Client: cli}
			}
			_, err := provider.Lookup(t.Context(), LookupQuery{Code: "TEST-901", Performers: []string{"Fixture Person"}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("unexpected identity decision: %v", err)
			}
		})
	}
}

// TestMetadataResponseClassification keeps a challenge, a login and an unknown template out of the work title.
func TestMetadataResponseClassification(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"login", `<h1>Sign in</h1><form action="/login"><input type="password"></form>`, ErrUnauthorized},
		{"unknown", `<main><div id="content"></div></main>`, ErrLayoutChanged},
		{"miss", `<main><h1>No results found</h1></main>`, ErrNotFound},
		{"passive", `<script src="/challenge-platform/fixture.js"></script><h1>TEST-901 Fixture</h1>`, nil},
		{"gate", `<title>Just a moment...</title><h1>TEST-901 Fixture</h1><form id="challenge-form"></form>`, ErrAccessBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer s.Close()
			p := StructuredHTMLProvider{ProviderID: "javbus", URLTemplate: s.URL + "/%s", Client: s.Client()}
			c, err := p.Lookup(t.Context(), LookupQuery{Code: "TEST-901"})
			if !errors.Is(err, tc.want) || tc.want == nil && c.Title != "TEST-901 Fixture" {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

type countingProvider struct {
	id    string
	calls int
	cand  Candidate
	err   error
}

func (c *countingProvider) ID() string                    { return c.id }
func (c *countingProvider) Version() string               { return "1" }
func (c *countingProvider) SupportsNamespace(string) bool { return true }
func (c *countingProvider) Lookup(ctx context.Context, _ LookupQuery) (Candidate, error) {
	c.calls++
	if ctx.Err() != nil {
		return Candidate{}, ctx.Err()
	}
	return c.cand, c.err
}

func TestFetchSkipsUnhealthyProvidersAndHonorsContext(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	pPaused := &countingProvider{id: "official", cand: Candidate{ProviderID: "official", Title: "From Paused"}}
	pRate := &countingProvider{id: "general", cand: Candidate{ProviderID: "general", Title: "From Rate"}}
	pAuth := &countingProvider{id: "category", cand: Candidate{ProviderID: "category", Title: "From Auth"}}
	pReady := &countingProvider{id: "custom", cand: Candidate{ProviderID: "custom", Title: "From Ready"}}
	eng.Register(pPaused)
	eng.Register(pRate)
	eng.Register(pAuth)
	eng.Register(pReady)
	_ = st.UpdateFetchProvider(ctx, "official", true, 10, "paused", 0, "err")
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "rate_limited", 0, "429")
	_ = st.UpdateFetchProvider(ctx, "category", true, 30, "waiting_auth", 0, "401")
	_ = st.UpdateFetchProvider(ctx, "custom", true, 40, "ready", 0, "")

	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SKIP-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "SKIP-001", Source: storage.SourceFetch})

	upd, _, _, err := eng.FetchWorkWithOptions(ctx, mid, FetchOptions{Mode: ModeFillMissing})
	if err != nil || !upd {
		t.Fatalf("FetchWorkWithOptions = %v err=%v", upd, err)
	}
	if pPaused.calls != 0 || pRate.calls != 0 || pAuth.calls != 0 {
		t.Fatalf("unhealthy providers were invoked: paused=%d rate=%d auth=%d", pPaused.calls, pRate.calls, pAuth.calls)
	}
	if pReady.calls != 1 {
		t.Fatalf("ready provider calls = %d, want 1", pReady.calls)
	}

	// Explicit single-provider retry must still invoke a paused provider.
	if _, _, _, err := eng.FetchWorkWithOptions(ctx, mid, FetchOptions{OnlyProviderID: "official", Mode: ModeFullRefresh}); err != nil {
		t.Fatalf("explicit retry error: %v", err)
	}
	if pPaused.calls != 1 {
		t.Fatalf("explicit retry paused provider calls = %d, want 1", pPaused.calls)
	}

	// Cancelled context returns immediately without invoking providers.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	before := pReady.calls
	if _, _, _, err := eng.FetchWorkWithOptions(cctx, mid, FetchOptions{Mode: ModeFullRefresh}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ctx err = %v, want context.Canceled", err)
	}
	if pReady.calls != before {
		t.Fatalf("provider invoked after ctx cancel: %d -> %d", before, pReady.calls)
	}
}

func TestUndoBatchClearsOriginallyEmptyFieldsAndExtendedSnapshot(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	pngBytes := tinyPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()
	eng.SetHTTPClient(srv.Client())

	eng.Register(&countingProvider{
		id: "official",
		cand: Candidate{
			ProviderID: "official",
			Title:      "Fetched Title",
			Studio:     "Fetched Studio",
			Series:     "Fetched Series",
			Synopsis:   "Fetched Synopsis",
			CoverURL:   srv.URL + "/cover.png",
		},
	})
	_ = st.UpdateFetchProvider(ctx, "official", true, 10, "ready", 0, "")

	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "UNDO-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "UNDO-001",
		ReleaseDate: "2025-01-01", Source: storage.SourceUser,
	})
	_ = st.SetFieldLock(ctx, mid, "release_date", true)

	batchID := string(identity.NewFileID())
	upd, _, _, err := eng.FetchWorkWithOptions(ctx, mid, FetchOptions{
		Mode:          ModeFillMissing,
		BatchID:       batchID,
		DownloadMedia: true,
	})
	if err != nil || !upd {
		t.Fatalf("FetchWorkWithOptions = %v err=%v", upd, err)
	}
	wMid, _ := st.GetWork(ctx, mid)
	if wMid.Title != "Fetched Title" || wMid.CoverAsset == "" {
		t.Fatalf("expected title and cover populated before undo: %+v", wMid)
	}

	// Simulate extended fields populated after batch and verified via provenance snapshot undo.
	if err := eng.UndoBatch(ctx, batchID); err != nil {
		t.Fatalf("UndoBatch: %v", err)
	}
	wAfter, _ := st.GetWork(ctx, mid)
	relAfter, _ := st.GetWorkRelations(ctx, mid)
	if wAfter.Title != "" || wAfter.CoverAsset != "" || wAfter.Synopsis != "" || relAfter.StudioName != "" || relAfter.SeriesName != "" {
		t.Fatalf("originally empty fields not cleared on undo: work=%+v rel=%+v", wAfter, relAfter)
	}
	if wAfter.ReleaseDate != "2025-01-01" {
		t.Fatalf("locked release_date changed: %q", wAfter.ReleaseDate)
	}

	// Verify TranslatedTitle and PublisherID are captured and restored/cleared by SnapshotWork + UndoBatch.
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "UNDO-001",
		TranslatedTitle: "Orig Trans", PublisherID: "pub-orig", Source: storage.SourceUser,
	})
	wOrig, _ := st.GetWork(ctx, mid)
	rOrig, _ := st.GetWorkRelations(ctx, mid)
	snap := SnapshotWork(wOrig, rOrig)
	if snap.TranslatedTitle != "Orig Trans" || snap.PublisherID != "pub-orig" || !snap.HasExtended {
		t.Fatalf("SnapshotWork missing extended fields: %+v", snap)
	}
	_, _ = st.UpdateWorkFields(ctx, mid, map[string]string{"translated_title": "New Trans", "publisher": "pub-new"}, storage.SourceFetch)
	rawSnap, _ := json.Marshal(snap)
	b2 := string(identity.NewFileID())
	_ = st.RecordFetchProvenance(ctx, storage.FetchProvenance{
		BatchID: b2, MediaID: mid, ProviderID: "official",
		PrevSnapshotJSON: string(rawSnap), AppliedFields: []string{"translated_title", "publisher"},
	})
	if err := eng.UndoBatch(ctx, b2); err != nil {
		t.Fatalf("UndoBatch b2: %v", err)
	}
	wRestored, _ := st.GetWork(ctx, mid)
	if wRestored.TranslatedTitle != "Orig Trans" || wRestored.PublisherID != "pub-orig" {
		t.Fatalf("extended fields not restored: %+v", wRestored)
	}
}

func TestDetectConflictsIncludesTitleSeriesAndSkipsLocked(t *testing.T) {
	cands := []Candidate{
		{ProviderID: "a", Title: "Title One", Series: "Series One", Studio: "Studio A", ReleaseDate: "2025-01-01", Performers: []string{"Alice"}},
		{ProviderID: "b", Title: "Title Two", Series: "Series Two", Studio: "Studio B", ReleaseDate: "2025-01-02", Performers: []string{"Bob"}},
	}
	gotAll := DetectConflicts(cands, nil)
	wantAll := []string{"performers", "release_date", "series", "studio", "title"}
	if !reflect.DeepEqual(gotAll, wantAll) {
		t.Fatalf("DetectConflicts(all) = %v, want %v", gotAll, wantAll)
	}
	gotPartial := DetectConflicts(cands, map[string]bool{"title": true, "series": true, "studio_id": true})
	wantPartial := []string{"performers", "release_date"}
	if !reflect.DeepEqual(gotPartial, wantPartial) {
		t.Fatalf("DetectConflicts(partial) = %v, want %v", gotPartial, wantPartial)
	}
	gotNone := DetectConflicts(cands, map[string]bool{
		"title": true, "series": true, "studio": true, "release_date": true, "performers": true,
	})
	if len(gotNone) != 0 {
		t.Fatalf("DetectConflicts(all locked) = %v, want empty", gotNone)
	}
}

func TestFetchPerLibraryOverridesAndFetchMode(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	pOff := &countingProvider{id: "official", cand: Candidate{ProviderID: "official", Title: "Official Title", Synopsis: "Official Syn"}}
	pGen := &countingProvider{id: "general", cand: Candidate{ProviderID: "general", Title: "General Title", Synopsis: "General Syn"}}
	eng.Register(pOff)
	eng.Register(pGen)
	// Global: official disabled (10), general enabled (20).
	_ = st.UpdateFetchProvider(ctx, "official", false, 10, "ready", 0, "")
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "ready", 0, "")

	libDefault, err := st.CreateLibrary(ctx, storage.Library{Name: "Default", Roots: []string{t.TempDir()}, FetchSourceScope: "default", FetchMode: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	// Add a stray row on libDefault that must be ignored while FetchSourceScope == "default".
	_ = st.UpsertLibraryFetchProvider(ctx, storage.LibraryFetchProvider{LibraryID: libDefault.LibraryID, ProviderID: "official", Enabled: true, Priority: 1})

	libCustom, err := st.CreateLibrary(ctx, storage.Library{Name: "Custom", Roots: []string{t.TempDir()}, FetchSourceScope: "custom", FetchMode: "full"})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.ReplaceLibraryFetchProviders(ctx, libCustom.LibraryID, []storage.LibraryFetchProvider{
		{ProviderID: "official", Enabled: true, Priority: 5},
		{ProviderID: "general", Enabled: false, Priority: 20},
	})

	midDef, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LIB-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: midDef, Namespace: identity.NamespaceStandard, Code: "LIB-001", Source: storage.SourceFetch})
	if _, _, _, err := eng.FetchWorkWithOptions(ctx, midDef, FetchOptions{LibraryID: libDefault.LibraryID}); err != nil {
		t.Fatal(err)
	}
	if pOff.calls != 0 || pGen.calls != 1 {
		t.Fatalf("libDefault expected general only, got official=%d general=%d", pOff.calls, pGen.calls)
	}

	// Custom library with existing title & empty opts.Mode -> uses libCustom.FetchMode == "full" and official only.
	midCus, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LIB-002")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: midCus, Namespace: identity.NamespaceStandard, Code: "LIB-002", Title: "Old Title", Source: storage.SourceFetch})
	if _, _, _, err := eng.FetchWorkWithOptions(ctx, midCus, FetchOptions{LibraryID: libCustom.LibraryID}); err != nil {
		t.Fatal(err)
	}
	if pOff.calls != 1 || pGen.calls != 1 {
		t.Fatalf("libCustom expected official only, got official=%d general=%d", pOff.calls, pGen.calls)
	}
	wCus, _ := st.GetWork(ctx, midCus)
	if wCus.Title != "Official Title" {
		t.Fatalf("libCustom fetch_mode=full did not overwrite title: %q", wCus.Title)
	}
	// Verify global fetch_providers Enabled/Priority were NOT mutated by libCustom override.
	provs, _ := st.ListFetchProviders(ctx)
	for _, pr := range provs {
		if pr.ProviderID == "official" && (pr.Enabled || pr.Priority != 10) {
			t.Fatalf("global official provider mutated by library override: %+v", pr)
		}
	}

	// Per-library field priority override: enable both providers on libFP, put general before official for synopsis.
	libFP, _ := st.CreateLibrary(ctx, storage.Library{Name: "CustomFP", Roots: []string{t.TempDir()}, FetchSourceScope: "custom", FetchMode: "missing"})
	_ = st.ReplaceLibraryFetchProviders(ctx, libFP.LibraryID, []storage.LibraryFetchProvider{
		{ProviderID: "official", Enabled: true, Priority: 1},
		{ProviderID: "general", Enabled: true, Priority: 2},
	})
	_ = st.SetLibraryFetchFieldPriority(ctx, libFP.LibraryID, "synopsis", []string{"general", "official"})
	midFP, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LIB-003")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: midFP, Namespace: identity.NamespaceStandard, Code: "LIB-003", Source: storage.SourceFetch})
	if _, _, _, err := eng.FetchWorkWithOptions(ctx, midFP, FetchOptions{LibraryID: libFP.LibraryID}); err != nil {
		t.Fatal(err)
	}
	wFP, _ := st.GetWork(ctx, midFP)
	if wFP.Synopsis != "General Syn" {
		t.Fatalf("per-library field priority ignored: synopsis=%q, want General Syn", wFP.Synopsis)
	}
}
