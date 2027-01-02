package providers

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
)

// fc2Transport serves synthetic catalog responses without leaving the test.
type fc2Transport func(*http.Request) (*http.Response, error)

// RoundTrip serves the requested fixture.
func (f fc2Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestFC2Supplement stops once the requested identifying fields have credible evidence.
func TestFC2Supplement(t *testing.T) {
	first := &countingProvider{id: "fc2_product", cand: Candidate{Title: "Original", ReleaseDate: "2026-01-01", Tags: []string{"Sample"}}}
	second := &countingProvider{id: "fc2ppvdb", cand: Candidate{Title: "Later", Performers: []string{"Synthetic A"}}}
	last := &countingProvider{id: "javten", cand: Candidate{Title: "Extra"}}
	chain := ChainProvider{ProviderID: "fc2", Members: []Provider{first, second, last}, MergeMember: mergeFC2Member}
	c, err := chain.Lookup(t.Context(), LookupQuery{Namespace: avidentity.NamespaceFC2, Code: "FC2-PPV-7654321"})
	if err != nil || c.Title != "Original" || len(c.Performers) != 1 || last.calls != 0 {
		t.Fatalf("supplement=%+v, calls=%d err=%v", c, last.calls, err)
	}
	c.Performers = nil
	if !needsMoreMetadata(FetchOptions{}, nil, nil, []Candidate{c}) || needsMoreMetadata(FetchOptions{}, nil, map[string]bool{"performers": true}, []Candidate{c}) {
		t.Fatal("challenge did not account for cast lock")
	}
}

// TestFC2General requires a matching code and discards unverified person names on JavDB.
func TestFC2General(t *testing.T) {
	get := fc2Transport(func(r *http.Request) (*http.Response, error) {
		body := `<a href="/v/plain">1</a><a href="/v/wrong">2</a><a href="/v/correct">3</a>`
		switch r.URL.Path {
		case "/v/plain":
			body = `<h1>Wrong</h1>`
		case "/v/wrong":
			body = `<h1>FC2-PPV-76543210 Wrong</h1>`
		case "/v/correct":
			body = `<script type="application/ld+json">{"name":"FC2-PPV-7654321 Sample","actor":["Unconfirmed"]}</script>`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	p := &StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", SearchLinkPattern: javDBLink, VerifyCodeMatch: true, Client: &http.Client{Transport: get}}
	c, err := p.Lookup(t.Context(), LookupQuery{Namespace: avidentity.NamespaceFC2, Code: "FC2-PPV-7654321"})
	if err != nil || c.Title != "FC2-PPV-7654321 Sample" || len(c.Performers) > 0 {
		t.Fatalf("unexpected general metadata %+v err=%v", c, err)
	}
}

// TestVerifiedDetailLookup checks identity on the approved document before any new search.
func TestVerifiedDetailLookup(t *testing.T) {
	for _, tc := range []struct {
		site, target, title string
		wrong               bool
	}{
		{"javdb", "https://javdb.com/v/item", "FC2-PPV-7654321 Sample", false},
		{"javdb", "https://javdb.com/v/item", "FC2-PPV-7654322 Other", true},
		{"javten", "https://javten.com/video/76/id7654321/sample", "[FC2-PPV-7654321] Sample", false},
		{"javten", "https://javten.com/video/76/id7654321/sample", "[FC2-PPV-7654322] Other", true},
	} {
		t.Run(tc.site, func(t *testing.T) {
			reads := 0
			cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
				reads++
				if reads == 1 && r.URL.String() != tc.target {
					t.Fatal("verified detail was discarded")
				}
				body := `<h1>` + tc.title + `</h1>`
				if tc.site == "javten" {
					body = `<meta property="og:title" content="` + tc.title + `"><h1 class="fc2-id">FC2-PPV-7654321</h1>`
				}
				if reads > 1 {
					body = `<a href="/v/item">Only result</a>`
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}
			var p VerifiedProvider = fc2Source("javten", cli, nil, nil)
			if tc.site == "javdb" {
				p = &StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", SearchLinkPattern: javDBLink, VerifyCodeMatch: true, Client: cli}
			}
			cand, err := p.LookupVerified(t.Context(), LookupQuery{Code: "FC2-PPV-7654321", Namespace: avidentity.NamespaceFC2}, tc.target)
			if tc.wrong {
				if !errors.Is(err, ErrNotFound) {
					t.Fatal("mismatched detail accepted", err)
				}
				return
			}
			if err != nil || reads != 1 || !strings.HasSuffix(cand.Title, "Sample") {
				t.Fatal("lost approved detail", err, reads)
			}
		})
	}
}

// TestFC2Article reads only the requested article and its explicit cast, ignoring sellers and comments.
func TestFC2Article(t *testing.T) {
	for _, id := range []string{"7654321", "7654322"} {
		cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://fc2cmadb.com/articles/7654321" {
				t.Errorf("wrong article route")
			}
			body := `<script type="application/json">{"component":"Articles/Show","props":{"article":{"video_id":"` + id + `","title":"Fixture","release_date":"2025-07-01","tags":[{"name":"Topic"}],"writer":{"name":"Seller"}},"actresses":[{"name":"Fixture A","alias_name":"Alias"}]}}</script>`
			return &http.Response{StatusCode: 200, Request: r, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		c, err := fc2Source("fc2cmadb", cli, nil, nil).Lookup(t.Context(), LookupQuery{Code: "FC2-PPV-7654321"})
		if id == "7654322" {
			if !errors.Is(err, ErrNotFound) {
				t.Fatal("accepted different ID")
			}
			continue
		}
		if err != nil || c.Title != "Fixture" || c.ReleaseDate != "2025-07-01" || c.Studio != "" || !slices.Equal(c.Tags, []string{"Topic"}) || !slices.Equal(c.Performers, []string{"Fixture A"}) {
			t.Fatalf("wrong fields %+v %v", c, err)
		}
	}
}

// TestFC2WorkRoutes rejects unrelated listings, redirects embedded in results and soft misses.
func TestFC2WorkRoutes(t *testing.T) {
	const direct = "https://fc2ppv-db.com/ja/videos/7654321"
	const search = "https://javten.com/search?kw=7654321"
	const detail = "https://javten.com/video/76/id7654321/sample"
	const links = `<a href="https://other.invalid/video/76/id7654321/sample"></a>
	<a href="/video/76/id76543210/sample"></a><a href="/video/76/id7654321/sample"></a>`
	for _, tc := range []struct {
		name, site string
		pages      map[string]string
		wantErr    error
	}{
		{"scoped fields", "fc2ppvdb", map[string]string{direct: `<main><h1>FC2-PPV-7654321 Sample</h1><p>販売日</p><p>2025年8月1日</p><div><div><p>出演女優</p></div><div><a href="/ja/actresses/1"><img alt="Synthetic A"></a></div></div><a href="/ja/actresses/2">Related</a></main>`}, nil},
		{"soft miss", "fc2ppvdb", map[string]string{direct: `<h1>404</h1><meta property="og:title" content="Wrong">`}, ErrNotFound},
		{"longer number", "fc2ppvdb", map[string]string{direct: `<h1>FC2-PPV-76543210 Wrong</h1>`}, ErrNotFound},
		{"exact search result", "javten", map[string]string{search: links, detail: `<meta property="og:title" content="[FC2-PPV-7654321] Sample"><h1 class="fc2-id">FC2-PPV-7654321</h1>`}, nil},
		{"wrong result", "javten", map[string]string{search: links, detail: `<meta property="og:title" content="[FC2-PPV-7654322] Wrong"><h1 class="fc2-id">FC2-PPV-7654322</h1>`}, ErrNotFound},
		{"gate", "javten", map[string]string{search: links, detail: `<title>Just a moment...</title><form id="challenge-form"></form>`}, ErrAccessBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cli := &http.Client{Transport: fc2Transport(func(r *http.Request) (*http.Response, error) {
				body, ok := tc.pages[r.URL.String()]
				if !ok {
					t.Fatalf("unexpected URL %s", r.URL)
				}
				delete(tc.pages, r.URL.String())
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}
			p := fc2Source(tc.site, cli, nil, nil)
			c, err := p.Lookup(t.Context(), LookupQuery{Code: "FC2-PPV-7654321", Namespace: avidentity.NamespaceFC2})
			if !errors.Is(err, tc.wantErr) || len(tc.pages) != 0 {
				t.Fatalf("err=%v, missing %d requests", err, len(tc.pages))
			}
			if err == nil && (c.Title != "Sample" || c.Studio != "") {
				t.Fatalf("wrong candidate %+v", c)
			}
			if err == nil && tc.site == "fc2ppvdb" && (!slices.Equal(c.Performers, []string{"Synthetic A"}) || c.ReleaseDate != "2025-08-01") {
				t.Fatalf("wrong fields %+v", c)
			}
		})
	}
}
