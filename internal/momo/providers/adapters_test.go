package providers

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestFetchAdaptersContractsHonestStatusAndChallengeRefusal(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	// All 9 default categories (8 Peach categories + custom JSON catalog API)
	// must have real registered adapters, and NO unverified network provider
	// may claim "ready" or run unsolicited outbound traffic by default.
	provs, err := st.ListFetchProviders(ctx)
	if err != nil || len(provs) != 9 {
		t.Fatalf("expected 9 providers, got %d err=%v", len(provs), err)
	}
	for _, p := range provs {
		if !eng.IsRegistered(p.ProviderID) {
			t.Fatalf("provider %q has no registered adapter", p.ProviderID)
		}
		if p.ProviderID == "local" {
			if !p.Enabled || p.HealthStatus != "ready" {
				t.Fatalf("local provider should be enabled+ready, got %+v", p)
			}
			continue
		}
		if p.Enabled || p.HealthStatus == "ready" {
			t.Fatalf("network provider %q must not start enabled or falsely ready: %+v", p.ProviderID, p)
		}
	}
	if len(AmaneMakerDomains) != 29 {
		t.Fatalf("AmaneMakerDomains = %d, want 29", len(AmaneMakerDomains))
	}

	// 1. R18DevProvider contract.
	r18Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content_id":      "momo00104",
			"dvd_id":          "MOMO-104",
			"title_en":        "Harbor Walk",
			"maker_name_en":   "Kaze Studio",
			"series_name_en":  "Seasonal",
			"release_date":    "2026-06-01",
			"jacket_full_url": "https://example.invalid/cover.jpg",
			"actresses":       []map[string]string{{"name_romaji": "Aoi Sato"}},
			"categories":      []map[string]string{{"name_en": "Coastal"}},
		})
	}))
	defer r18Srv.Close()
	r18 := &R18DevProvider{BaseURL: r18Srv.URL, Client: NewSafeHTTPClient(5 * time.Second)}
	c1, err := r18.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "MOMO-104"})
	if err != nil || c1.Title != "Harbor Walk" || c1.Studio != "Kaze Studio" || len(c1.Performers) != 1 {
		t.Fatalf("R18DevProvider = %+v err=%v", c1, err)
	}

	// 2. OnePondoProvider contract (uncensored only).
	opSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"MovieID": "010126_001",
			"TitleEn": "Synthetic Uncensored",
			"Release": "2026-01-01",
			"Actor":   "Hana Mori",
			"UCNAME":  []string{"Demo"},
		})
	}))
	defer opSrv.Close()
	op := &OnePondoProvider{BaseURL: opSrv.URL, Client: NewSafeHTTPClient(5 * time.Second)}
	if _, err := op.Lookup(ctx, LookupQuery{Namespace: avidentity.NamespaceUncensored, Code: "NOT-VALID"}); !errors.Is(err, ErrNamespaceSkip) {
		t.Fatalf("expected ErrNamespaceSkip for invalid 1pondo code, got %v", err)
	}
	c2, err := op.Lookup(ctx, LookupQuery{Namespace: avidentity.NamespaceUncensored, Code: "010126-001", FilePath: "1pondo/010126-001.mp4"})
	if err != nil || c2.Studio != "1pondo" || c2.Title != "Synthetic Uncensored" {
		t.Fatalf("OnePondoProvider = %+v err=%v", c2, err)
	}

	// 3. ThePornDBProvider requires Bearer API key.
	tpdbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-key" {
			http.Error(w, "unauth", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{
				"id":    "tp-1",
				"title": "West Demo",
				"date":  "2026-05-01",
				"site":  map[string]string{"name": "DemoSite"},
			}},
		})
	}))
	defer tpdbSrv.Close()
	tpdb := &ThePornDBProvider{BaseURL: tpdbSrv.URL, APIKeyFn: func() string { return eng.Credential("theporndb") }, Client: NewSafeHTTPClient(5 * time.Second)}
	if _, err := tpdb.Lookup(ctx, LookupQuery{Namespace: "western", Code: "WEST-1"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized without API key, got %v", err)
	}
	eng.SetCredential("theporndb", "synthetic-key")
	c3, err := tpdb.Lookup(ctx, LookupQuery{Namespace: "western", Code: "WEST-1"})
	if err != nil || c3.Title != "West Demo" || c3.Studio != "DemoSite" {
		t.Fatalf("ThePornDBProvider = %+v err=%v", c3, err)
	}

	// 4. StructuredHTMLProvider parses JSON-LD and refuses Cloudflare/CAPTCHA pages without bypass.
	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/goods/CHAL-1" {
			_, _ = w.Write([]byte(`<html><title>Just a moment...</title><div class="cf-browser-verification"></div></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">{"name":"Official Release","datePublished":"2026-07-01","brand":{"name":"Prestige"}}</script></head></html>`))
	}))
	defer htmlSrv.Close()
	sp := &StructuredHTMLProvider{ProviderID: "official", Ver: "1", URLTemplate: htmlSrv.URL + "/goods/%s", Client: NewSafeHTTPClient(5 * time.Second)}
	c4, err := sp.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "OFF-1"})
	if err != nil || c4.Title != "Official Release" || c4.Studio != "Prestige" {
		t.Fatalf("StructuredHTMLProvider = %+v err=%v", c4, err)
	}
	if _, err := sp.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "CHAL-1"}); !errors.Is(err, ErrAccessBlocked) {
		t.Fatalf("expected ErrAccessBlocked on CAPTCHA/challenge page, got %v", err)
	}

	// 5. GfriendsProvider resolves performer avatar URL from Filetree.json.
	gfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Content": map[string]map[string]string{
				"1-Folder": {"Aoi Sato.jpg": "Aoi%20Sato.jpg?t=1"},
			},
		})
	}))
	defer gfSrv.Close()
	gf := &GfriendsProvider{IndexURL: gfSrv.URL + "/Filetree.json", BaseURL: gfSrv.URL, Client: NewSafeHTTPClient(5 * time.Second)}
	c5, err := gf.Lookup(ctx, LookupQuery{Performers: []string{"Aoi Sato"}})
	if err != nil || c5.CoverURL == "" {
		t.Fatalf("GfriendsProvider = %+v err=%v", c5, err)
	}

	// 6. Redirect loop capped at 3 redirects.
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer redirSrv.Close()
	if _, err := DoMetadataGET(ctx, NewSafeHTTPClient(5*time.Second), nil, redirSrv.URL+"/loop", nil); err == nil {
		t.Fatal("expected redirect limit error")
	}

	// 7. Canonical field lock ("studio") prevents FetchWork from overwriting studio.
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LOCK-009")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "LOCK-009", Title: "Locked", StudioName: "User Studio", Source: storage.SourceUser,
	})
	_ = st.SetFieldLock(ctx, mid, "studio", true)
	eng.Register(&R18DevProvider{BaseURL: r18Srv.URL, Client: NewSafeHTTPClient(5 * time.Second)})
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "unverified", 0, "")
	eng.Register(&ChainProvider{ProviderID: "general", Ver: "1", Members: []Provider{r18}})
	_, _, _, _ = eng.FetchWork(ctx, mid, ModeFullRefresh, "")
	rel, _ := st.GetWorkRelations(ctx, mid)
	if rel.StudioName != "User Studio" {
		t.Fatalf("canonical studio lock was overwritten: %q", rel.StudioName)
	}
}

func TestPhase7PeachFetchContractsCredentialsFC2GfriendsCacheAndNextData(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	// 1. FC2NumericID strips canonical prefixes and rejects invalid codes.
	for _, tc := range []struct{ in, want string }{
		{"FC2-PPV-1234567", "1234567"},
		{"fc2ppv-987654", "987654"},
		{"123456", "123456"},
		{"MOMO-101", ""},
		{"12", ""},
	} {
		if got := FC2NumericID(tc.in); got != tc.want {
			t.Fatalf("FC2NumericID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	var fc2GotPath string
	fc2Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fc2GotPath = r.URL.Path
		_, _ = w.Write([]byte(`<html><head><meta property="og:title" content="FC2 Sample"></head></html>`))
	}))
	defer fc2Srv.Close()
	fc2Prov := &StructuredHTMLProvider{
		ProviderID: "fc2_product", Ver: "1", URLTemplate: fc2Srv.URL + "/article/%s/",
		CodeTransform: FC2NumericID, StudioHint: "FC2", Client: NewSafeHTTPClient(5 * time.Second),
	}
	if cand, err := fc2Prov.Lookup(ctx, LookupQuery{Namespace: avidentity.NamespaceFC2, Code: "FC2-PPV-7654321"}); err != nil || fc2GotPath != "/article/7654321/" || cand.Title != "FC2 Sample" {
		t.Fatalf("FC2 lookup path=%q cand=%+v err=%v", fc2GotPath, cand, err)
	}

	// 2. Next.js __NEXT_DATA__ (AVBase-style) + JSON-LD actors/keywords parsing.
	nextHTML := `<html><head><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"work":{"title":"AVBase Title","min_date":"2025-05-01","note":"AVBase note","maker":{"name":"Studio A"},"series":{"name":"Series B"},"products":[{"image_url":"https://example.invalid/p.jpg"}],"casts":[{"actor":{"name":"Hana Sato"}}],"genres":[{"name":"Drama"}]}}}}</script></head></html>`
	nc := parseStructuredHTML(nextHTML)
	if nc.Title != "AVBase Title" || nc.Studio != "Studio A" || nc.Series != "Series B" || len(nc.Performers) != 1 || nc.Performers[0] != "Hana Sato" || len(nc.Tags) != 1 || nc.Tags[0] != "Drama" {
		t.Fatalf("parseStructuredHTML __NEXT_DATA__ = %+v", nc)
	}

	// 3. AmaneOfficialProvider prefix-to-domain routing across verified 29 amane makers.
	amaneSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">{"name":"S1 Sample","actor":[{"name":"Aoi Mori"}],"keywords":"4K,Studio"}</script></head></html>`))
	}))
	defer amaneSrv.Close()
	amane := &AmaneOfficialProvider{BaseURLOverride: amaneSrv.URL, Client: NewSafeHTTPClient(5 * time.Second)}
	if key, dom := amane.ResolveMaker("SSIS-001"); key != "S1" || dom != "s1s1s1.com" {
		t.Fatalf("ResolveMaker(SSIS-001) = (%q, %q)", key, dom)
	}
	if ac, err := amane.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "SSIS-001"}); err != nil || ac.Studio != "S1" || len(ac.Performers) != 1 || len(ac.Tags) != 2 {
		t.Fatalf("AmaneOfficialProvider = %+v err=%v", ac, err)
	}

	// 4. StashDB GraphQLProvider reads dynamic "western" fallback credential and nested performers/images.
	stashSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("ApiKey") != "west-secret-token" {
			http.Error(w, "unauth", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"findScene": map[string]any{
					"id":           "st-1",
					"title":        "Stash Scene",
					"details":      "Scene synopsis",
					"release_date": "2025-03-10",
					"images":       []map[string]string{{"url": "https://example.invalid/stash.jpg"}},
					"studio":       map[string]string{"name": "West Studio"},
					"performers":   []map[string]any{{"performer": map[string]string{"name": "Alex Doe"}}},
					"tags":         []map[string]string{{"name": "HDR"}},
				},
			},
		})
	}))
	defer stashSrv.Close()
	stash := &GraphQLProvider{
		ProviderID: "stashdb",
		Endpoint:   stashSrv.URL,
		APIKeyFn:   func() string { return firstNonEmpty(eng.Credential("stashdb"), eng.Credential("western")) },
		Client:     NewSafeHTTPClient(5 * time.Second),
	}
	if _, err := stash.Lookup(ctx, LookupQuery{Namespace: "western", Code: "WEST-10"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized without western credential, got %v", err)
	}
	eng.SetCredential("western", "west-secret-token")
	sc, err := stash.Lookup(ctx, LookupQuery{Namespace: "western", Code: "WEST-10"})
	if err != nil || sc.Title != "Stash Scene" || sc.Synopsis != "Scene synopsis" || sc.CoverURL == "" || len(sc.Performers) != 1 || sc.Performers[0] != "Alex Doe" {
		t.Fatalf("StashDB lookup = %+v err=%v", sc, err)
	}

	// 5. GfriendsProvider caches Filetree.json across lookups & FetchWork propagates rel.Performers to people provider.
	gfHits := 0
	gfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gfHits++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Content": map[string]map[string]string{
				"1-Folder": {"Hana Sato.jpg": "Hana%20Sato.jpg?t=1", "Yuki Mori.jpg": "Yuki%20Mori.jpg?t=1"},
			},
		})
	}))
	defer gfSrv.Close()
	gf := &GfriendsProvider{IndexURL: gfSrv.URL + "/Filetree.json", BaseURL: gfSrv.URL, Client: NewSafeHTTPClient(5 * time.Second)}
	if _, err := gf.Lookup(ctx, LookupQuery{Performers: []string{"Hana Sato"}}); err != nil {
		t.Fatalf("Gfriends first lookup: %v", err)
	}
	if _, err := gf.Lookup(ctx, LookupQuery{Performers: []string{"Yuki Mori"}}); err != nil {
		t.Fatalf("Gfriends second lookup: %v", err)
	}
	if gfHits != 1 {
		t.Fatalf("expected Gfriends Filetree.json cached (1 HTTP hit), got %d hits", gfHits)
	}

	// Verify FetchWork populates q.Performers from existing DB relations when calling "people".
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "PERF-777")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "PERF-777",
		Title: "Performer Propagation", Performers: []string{"Hana Sato"}, Source: storage.SourceUser,
	})
	var receivedPerfs []string
	eng.Register(&capturePerfsProvider{id: "people", onLookup: func(perfs []string) { receivedPerfs = append([]string(nil), perfs...) }})
	_ = st.UpdateFetchProvider(ctx, "people", true, 70, "unverified", 0, "")
	_, _, _, _ = eng.FetchWork(ctx, mid, ModeFillMissing, "")
	if len(receivedPerfs) != 1 || receivedPerfs[0] != "Hana Sato" {
		t.Fatalf("FetchWork did not pass existing Performers to people provider: got %v", receivedPerfs)
	}
}

type capturePerfsProvider struct {
	id       string
	onLookup func([]string)
}

func (c *capturePerfsProvider) ID() string                    { return c.id }
func (c *capturePerfsProvider) Version() string               { return "1" }
func (c *capturePerfsProvider) SupportsNamespace(string) bool { return true }
func (c *capturePerfsProvider) Lookup(_ context.Context, q LookupQuery) (Candidate, error) {
	if c.onLookup != nil {
		c.onLookup(q.Performers)
	}
	return Candidate{}, ErrNotFound
}
