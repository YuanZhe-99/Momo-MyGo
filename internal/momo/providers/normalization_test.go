package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestWebsiteJSONRenderer checks browser-only lookups and continuation on an approved JSON detail.
func TestWebsiteJSONRenderer(t *testing.T) {
	ctx := t.Context()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	cli := &http.Client{Transport: fc2Transport(func(*http.Request) (*http.Response, error) {
		t.Error("browser request fell back to HTTP")
		return nil, web.ErrNetwork
	})}
	for _, tc := range []struct {
		provider            Provider
		code, ns, raw, body string
	}{
		{&R18DevProvider{Client: cli}, "TEST-901", identity.NamespaceStandard, "https://r18.dev/videos/vod/movies/detail/-/dvd_id=test-901/json", `{"dvd_id":"TEST-901","title_ja":"Fixture"}`},
		{&OnePondoProvider{Client: cli}, "010126-001", avidentity.NamespaceUncensored, "https://www.1pondo.tv/dyn/phpauto/movie_details/movie_id/010126_001.json", `{"MovieID":"010126_001","Title":"Fixture"}`},
	} {
		t.Run(tc.provider.ID(), func(t *testing.T) {
			work, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: identity.NewLocalMediaID(), Namespace: tc.ns, Code: tc.code})
			if err != nil {
				t.Fatal(err)
			}
			reads := 0
			e.SetPageRenderer(func(ctx context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
				reads++
				if raw != tc.raw || len(cookies) > 0 || !web.IsMetadataPage(ctx) {
					t.Error("incorrect document request")
				}
				return "", raw, 403, web.ErrVerification
			})
			e.Register(&ChainProvider{ProviderID: "general", Members: []Provider{fixtureWebsite{tc.provider}}})
			ready := make(chan *Continuation, 1)
			result, err := e.StartWork(ctx, work.MediaID, FetchOptions{OnlyProviderID: "general"}, "fixture", ready)
			if err != nil || result.Waiting == nil || reads != 1 {
				t.Fatalf("expected one browser challenge, reads=%d err=%v", reads, err)
			}
			defer result.Waiting.Cancel()
			ch := e.PendingChallenges()[0]
			_, _, err = e.RecheckInBrowser(ctx, ch.SiteID, ch.Generation, func(_ context.Context, target string, _ int64) (string, int, error) {
				if target != tc.raw {
					t.Error("unexpected retry target")
				}
				return tc.body, 200, nil
			}, nil)
			if err != nil || len(ready) != 1 || reads != 1 {
				t.Fatalf("failed to continue approved document, reads=%d err=%v", reads, err)
			}
			if done, err := (<-ready).Resume(); err != nil || !done.Updated {
				t.Fatalf("missing JSON update: %v", err)
			}
		})
	}
}

// fixtureWebsite supplies the local publisher evidence normally obtained during scanning.
type fixtureWebsite struct{ Provider }

// Lookup supplies a synthetic local path to the original adapter.
func (f fixtureWebsite) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	q.FilePath = "1pondo/" + q.Code + ".mp4"
	return f.Provider.Lookup(ctx, q)
}

// TestCatalogFields checks fallback dates and preserves the first spelling of each distinct credit.
func TestCatalogFields(t *testing.T) {
	c := parseStructuredHTML(`<script type="application/ld+json">{"name":"Sample","datePublished":"2025-02-29","actor":[{"name":" Alpha　One "},"alpha one", "Beta, Two"],"keywords":[" Coast，Hill、coast", " Hill "]}</script><table><tr><th>発売日</th><td>2024年2月29日</td></tr></table>`)
	if c.ReleaseDate != "2024-02-29" || !slices.Equal(c.Performers, []string{"Alpha One", "Beta, Two"}) || !slices.Equal(c.Tags, []string{"Coast", "Hill"}) {
		t.Fatalf("normalized fields = %+v", c)
	}
	c = parseStructuredHTML(`<script type="application/ld+json">{"datePublished":"2026-03-04T21:00:00+01:00","actor":{"name":"Example"},"genre":"One,Two"}</script>`)
	if c.ReleaseDate != "2026-03-04" || !slices.Equal(c.Performers, []string{"Example"}) || !slices.Equal(c.Tags, []string{"One", "Two"}) {
		t.Fatalf("single credit = %+v", c)
	}
	c, _ = parseStructuredHTMLWithStatus(`<script type="application/ld+json">{"datePublished":"2026-03-04T21:00:00Z"}</script>`, "dmm")
	if c.ReleaseDate != "2026-03-05" {
		t.Fatalf("DMM date in Japan = %q", c.ReleaseDate)
	}
}

// TestCatalogJSON checks formatting of the returned article ID, date and lists before merging.
func TestCatalogJSON(t *testing.T) {
	p := OnePondoProvider{Client: &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
		body := `{"MovieID":" 010126-001 ","Title":"Sample","ActressesJa":[" "],"Actor":" Sample One, sample  one ","UCNAME":[" One ","one"],"Release":"2026/1/1"}`
		return &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	c, err := p.Lookup(t.Context(), LookupQuery{Code: "010126-001", FilePath: "1pondo/010126_001.mp4"})
	if err != nil || c.ExternalID != "010126_001" || c.ReleaseDate != "2026-01-01" || !slices.Equal(c.Performers, []string{"Sample One"}) || !slices.Equal(c.Tags, []string{"One"}) {
		t.Fatalf("JSON candidate = %+v err=%v", c, err)
	}
}

// TestRenderedMetadata drives the normal engine with synthetic WebView responses and an isolated login.
func TestRenderedMetadata(t *testing.T) {
	ctx := t.Context()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	var logins web.Logins
	e.SetLogins(&logins)
	if err := logins.Save(ctx, "fetch:instagram", "www.instagram.com", []http.Cookie{{Name: "session", Value: "fixture", Path: "/", Domain: "www.instagram.com"}}, 0); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		provider           StructuredHTMLProvider
		final, body, title string
	}{
		{StructuredHTMLProvider{ProviderID: "seesaa", URLTemplate: "https://seesaawiki.jp/w/sougouwiki/d/%s", DecodeEUCJP: true}, "", `<meta charset="EUC-JP"><h1>合成データ</h1>`, "合成データ"},
		{StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", SearchLinkPattern: javDBLink, VerifyCodeMatch: true}, "https://javdb.com/v/fixture", `<h1>TEST-901 Example</h1><a href="/v/other">Related</a>`, "TEST-901 Example"},
		{StructuredHTMLProvider{ProviderID: "instagram", URLTemplate: "https://www.instagram.com/%s/", QueryPerformer: true, RequireHeader: true}, "", `<h1>Fixture</h1>`, ""},
	} {
		t.Run(tc.provider.ID(), func(t *testing.T) {
			mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "TEST-901")
			if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "TEST-901", Performers: []string{"Fixture"}, Source: storage.SourceFetch}); err != nil {
				t.Fatal(err)
			}
			reads := 0
			e.SetPageRenderer(func(_ context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
				reads++
				if tc.provider.RequireHeader && (len(cookies) != 1 || cookies[0].Value != "fixture") || !tc.provider.RequireHeader && len(cookies) != 0 {
					t.Error("unexpected login scope")
				}
				return tc.body, firstNonEmpty(tc.final, raw), 200, nil
			})
			e.Register(&ChainProvider{ProviderID: "general", Members: []Provider{&tc.provider}})
			_, _, _, err := e.FetchWorkWithOptions(ctx, mid, FetchOptions{Mode: ModeFullRefresh, OnlyProviderID: "general"})
			w, getErr := st.GetWork(ctx, mid)
			if err != nil || getErr != nil || reads != 1 || tc.title != "" && w.Title != tc.title {
				t.Fatalf("reads=%d title=%q err=%v get=%v", reads, w.Title, err, getErr)
			}
		})
	}
	for group := range SiteSpecsByGroup() {
		if err := st.UpdateFetchProvider(ctx, group, true, 70, "unverified", 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	e.SetCredential("stashdb", "fixture-key")
	e.SetCredential("theporndb", "fixture-key")
	var feeds, profiles, apis, pages atomic.Int32
	e.SetHTTPClient(&http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" {
			t.Error("browser login reached a data request")
		}
		switch {
		case r.URL.Host == "cdn.jsdelivr.net" && r.Method == http.MethodHead:
			feeds.Add(1)
		case r.URL.Host == "stashdb.org" && r.Header.Get("ApiKey") == "fixture-key",
			r.URL.Host == "api.theporndb.net" && r.Header.Get("Authorization") == "Bearer fixture-key":
			apis.Add(1)
		default:
			t.Error("unexpected HTTP probe")
		}
		return &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: http.NoBody}, nil
	})})
	e.SetPageRenderer(func(_ context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
		pages.Add(1)
		if raw == "https://www.instagram.com/" {
			profiles.Add(1)
			if len(cookies) != 1 || cookies[0].Value != "fixture" {
				t.Error("missing approved profile login")
			}
		} else if len(cookies) != 0 {
			t.Error("login crossed site boundary")
		}
		if raw == "https://r18.dev/" {
			return "", "", 0, web.ErrNoRenderer
		}
		return `<main>Sample</main>`, raw, 200, nil
	})
	if _, err := e.CheckProviders(ctx, ""); err != nil || profiles.Load() != 1 || feeds.Load() != 1 || apis.Load() != 2 || int(pages.Load()) != len(builtinSiteSpecs)-3 || e.SiteStatuses()["instagram"].Status != "ready" || e.SiteStatuses()["r18dev"].Status != "error" {
		t.Fatalf("probe profiles=%d feeds=%d APIs=%d pages=%d err=%v", profiles.Load(), feeds.Load(), apis.Load(), pages.Load(), err)
	}
}

// TestSearchRedirectIdentity rejects authentication pages and another work's detail.
func TestSearchRedirectIdentity(t *testing.T) {
	for _, tc := range []struct {
		path, title string
		want        error
	}{
		{"/v/example", "TEST-902 Example", ErrNotFound},
		{"/v/example", "Example", ErrLayoutChanged},
		{"/login", "TEST-901 Example", ErrAccessBlocked},
	} {
		cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
			resp := &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("<h1>" + tc.title + "</h1>"))}
			if r.URL.Path == "/search" {
				resp.StatusCode = 302
				resp.Header.Set("Location", tc.path)
			}
			return resp, nil
		})}
		p := StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", SearchLinkPattern: javDBLink, VerifyCodeMatch: true, Client: cli}
		if _, err := p.Lookup(t.Context(), LookupQuery{Code: "TEST-901"}); !errors.Is(err, tc.want) {
			t.Errorf("%s %s: got %v want %v", tc.path, tc.title, err, tc.want)
		}
	}
}

// TestJavtenRedirect requires the requested article number in both route and document.
func TestJavtenRedirect(t *testing.T) {
	for _, tc := range []struct {
		route, heading string
		want           error
	}{
		{"7654321", "7654321", nil},
		{"7654322", "7654321", ErrAccessBlocked},
		{"7654321", "7654322", ErrNotFound},
	} {
		reads := 0
		cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
			reads++
			body := `<meta property="og:title" content="[FC2-PPV-` + tc.heading + `] Fixture">`
			resp := &http.Response{Request: r, StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
			if r.URL.Path == "/search" {
				resp.StatusCode = 302
				resp.Header.Set("Location", "/en/video/76/id"+tc.route+"/sample")
			}
			return resp, nil
		})}
		_, err := fc2Source("javten", cli, nil, nil).Lookup(t.Context(), LookupQuery{Code: "FC2-PPV-7654321"})
		if reads != 2 || !errors.Is(err, tc.want) {
			t.Errorf("reads=%d got %v want %v", reads, err, tc.want)
		}
	}
}
