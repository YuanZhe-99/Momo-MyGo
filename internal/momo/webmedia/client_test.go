package webmedia

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/online"
)

// siteFixture routes only this client's validated addresses to a local TLS
// server. No public DNS query, tracker or external browser session is involved.
type siteFixture struct{ server *httptest.Server }

// RoundTrip keeps the original request URL for cookie, base and redirect checks.
func (f siteFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(f.server.URL)
	req := r.Clone(r.Context())
	req.URL.Host = u.Host
	req.Host = r.URL.Host
	resp, err := f.server.Client().Transport.RoundTrip(req)
	if resp != nil {
		resp.Request = r
	}
	return resp, err
}

// fixture sets a deterministic clock and an isolated network boundary.
func fixture(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	c := New()
	c.Transport = siteFixture{s}
	c.Now = func() time.Time { return time.Date(2026, 1, 12, 12, 0, 0, 0, time.UTC) }
	return c
}

// TestOnlineLanguageFallback exercises mislabeled pages, canonical redirects, unprefixed links and pagination.
func TestOnlineLanguageFallback(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cn/new":
			http.Redirect(w, r, "/new", 302)
		case "/new":
			io.WriteString(w, `<html lang="zh-TW"><article><a href="/cn/test-502">Example</a></article><a href="/cn/new?page=2">More</a>`)
		case "/cn/genres":
			io.WriteString(w, `<html lang="en"><main><a lang="ja" href="/genres/valley">Valley</a></main>`)
		case "/latest-updates/":
			io.WriteString(w, `<html lang="en-US"><article><a href="/videos/test-502/">Example</a></article><a href="/latest-updates/2/">More</a>`)
		case "/videos/test-502/", "/cn/test-502":
			io.WriteString(w, `<html lang="en"><h1>Example</h1><video src="/main.mp4"></video>`)
		default:
			http.NotFound(w, r)
		}
	})
	for _, id := range []string{Jable, MissAV} {
		c.SetEnabled(id, true)
		q := Query{Source: id, Locale: "zh-Hans", Channel: "added"}
		p, err := c.Browse(t.Context(), q)
		if err != nil || len(p.Items) != 1 || p.NextCursor == "" {
			t.Errorf("%s unusable listing: %+v %v", id, p, err)
			continue
		}
		if _, err := c.Detail(t.Context(), p.Items[0].Ref, q.Locale); err != nil {
			t.Error(id, err)
		}
		if _, err := c.ResolvePlayback(t.Context(), online.PlaybackRequest{Item: p.Items[0].Ref, Locale: q.Locale}); err != nil {
			t.Error(id, err)
		}
	}
	terms, err := c.Categories(t.Context(), Query{Source: MissAV, Locale: "zh-Hans", Term: Term{Kind: "genre"}})
	if err != nil || len(terms.Items) != 1 {
		t.Error("lost unprefixed category", err)
	}
}

// TestOnlineLanguageBoundary checks alternate links, mixed cards, redirects and mislabeled pages.
func TestOnlineLanguageBoundary(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest-updates/":
			io.WriteString(w, `<html lang="zh-CN"><link rel="alternate" hreflang="ko" href="/ko/videos/test-201/"><article><a href="/ko/videos/test-201/">Foreign</a></article><article><a href="/videos/test-201/">Selected</a></article>`)
		case "/videos/test-201/":
			io.WriteString(w, `<html lang="zh-CN"><h1>Selected</h1><section class="related"><article><a href="/ko/videos/test-202/">Foreign</a></article><article><a href="/videos/test-203/">Related</a></article></section><video src="/main.mp4"></video>`)
		case "/cn/new", "/cn/test-202":
			http.Redirect(w, r, "/ko/"+strings.TrimPrefix(r.URL.Path, "/cn/"), 302)
		case "/cn/test-203":
			io.WriteString(w, `<html lang="ko-KR"><h1>Wrong</h1><video src="/other.mp4"></video>`)
		default:
			io.WriteString(w, `<html lang="ko"><article><a href="/ko/test-202">Wrong</a></article><video src="/other.mp4"></video>`)
		}
	})
	ctx := t.Context()
	c.SetEnabled(Jable, true)
	c.SetEnabled(MissAV, true)
	q := Query{Source: Jable, Channel: "added", Locale: "zh-Hans"}
	p, err := c.Browse(ctx, q)
	if err != nil || len(p.Items) != 1 || p.Items[0].Title != "Selected" {
		t.Errorf("wrong listing: %+v %v", p, err)
	}
	ref := online.Ref{AdapterID: Jable, ItemID: "test-201"}
	if c.PageURL(ref, q.Locale) != "https://jable.tv/videos/test-201/" {
		t.Error("alternate changed language")
	}
	d, err := c.Detail(ctx, ref, q.Locale)
	if err != nil || len(d.Related) != 1 || d.Related[0].Ref.ItemID != "test-203" {
		t.Error("wrong recommendation", err)
	}
	q.Source = MissAV
	if got, err := c.Browse(ctx, q); err != nil || len(got.Items) != 1 || got.Items[0].Ref.ItemID != "test-202" {
		t.Error("default rejected a redirected listing", err)
	}
	if target := c.PageURL(online.Ref{AdapterID: MissAV, ItemID: "test-202"}, q.Locale); target != Website(MissAV)+"cn/test-202" {
		t.Error("redirect changed the preferred language")
	}
	if _, err := c.Detail(ctx, online.Ref{AdapterID: MissAV, ItemID: "test-203"}, q.Locale); err != nil {
		t.Error("a declaration blocked the default mode", err)
	}
	c.SetStrictLanguage(MissAV, true)
	if got, err := c.Browse(ctx, q); err == nil || len(got.Items) != 0 {
		t.Error("accepted foreign redirect")
	}
	for _, id := range []string{"test-202", "test-203"} {
		ref = online.Ref{AdapterID: MissAV, ItemID: id}
		if _, err := c.Detail(ctx, ref, q.Locale); err == nil {
			t.Error("wrong detail language")
		}
		if _, err := c.ResolvePlayback(ctx, online.PlaybackRequest{Item: ref, Locale: q.Locale}); err == nil {
			t.Error("wrong playback language")
		}
	}
}

// TestDirectoryContent preserves localized names in source order and ignores duplicate count links.
func TestDirectoryContent(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<nav><a href="/ko/genres/a">Menu</a></nav><template><a href="/cn/genres/b">Hidden</a></template><a href="/cn/genres/side">Side</a>
		<main><div hidden><a href="/cn/genres/hidden">Hidden</a></div><div class="advertisement"><a href="/cn/genres/ad">Ad</a></div>
		<a href="/cn/genres/a">2,130</a><a class="text-nord13" href="/dm42/cn/genres/a">Group A</a><a href="/cn/genres/a">Again</a>
		<a href="/dm43/cn/genres/b"><span>Group B</span><span class="count">(20)</span></a><a href="/cn/genres/b?sort=views">20 videos</a>
		<article class="thumbnail"><a href="/cn/genres/card">Card</a></article><a href="/cn/genres?page=2">Next</a></main>`)
	})
	c.SetEnabled(MissAV, true)
	p, err := c.Categories(t.Context(), Query{Source: MissAV, Locale: "zh-Hans", Term: Term{Kind: "genre"}})
	if err != nil || len(p.Items) != 2 || p.Items[0].Name != "Group A" || p.Items[1].Name != "Group B" || p.NextCursor == "" {
		t.Fatalf("unexpected directory: %+v %v", p, err)
	}
}

// TestJableDirectoryCards accepts the site's illustrated category tiles and ignores badges and unrelated film cards.
func TestJableDirectoryCards(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html lang="en"><nav><a href="/categories/menu/">Navigation</a></nav><div class="site-content"><section>
		<div class="video-img-box mb-e-20"><div class="img-box"><a href="/categories/test-a/"><div class="overlay"></div><img><div class="absolute-center"><h4>海边</h4><span class="label">123 videos</span></div></a></div></div>
		<div class="video-img-box"><a href="/videos/test-101/">Film</a><a href="/categories/card/">Card metadata</a></div>
		<div class="video-img-box"><div class="img-box"><a href="/categories/test-b/"><div class="absolute-center"><h4>Mountain</h4><span class="label">615</span></div></a></div></div>
		</section></div></html>`)
	})
	c.SetEnabled(Jable, true)
	p, err := c.Categories(t.Context(), Query{Source: Jable, Locale: "zh-Hans", Term: Term{Kind: "genre"}})
	if err != nil || len(p.Items) != 2 || p.Items[0].Name != "海边" || p.Items[1].Name != "Mountain" || p.Items[0].Ref.ItemID != "test-a" {
		t.Fatalf("lost directory cards: %+v %v", p, err)
	}
}

// TestJableModelDirectory excludes the pagination controls from the list of people.
func TestJableModelDirectory(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<div class="site-content"><a href="/models/abc/"><div class="media"><div class="text-avatar">A</div><div class="detail"><h6 class="title">Sample</h6><span>10 videos</span></div></div></a>
		<ul class="pagination"><li class="page-item"><a class="page-link" href="/models/2/">Next</a></li></ul></div>`)
	})
	c.SetEnabled(Jable, true)
	p, err := c.Categories(t.Context(), Query{Source: Jable, Term: Term{Kind: "actor"}})
	if err != nil || len(p.Items) != 1 || p.Items[0].Name != "Sample" || p.NextCursor == "" {
		t.Fatalf("model directory: %+v %v", p, err)
	}
}

// TestSitePopularity follows only the advertised sort, preserving site order across filters and pages.
func TestSitePopularity(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cn/genres/a" || r.URL.Query().Get("sort") != "weekly_views" {
			t.Errorf("wrong category sort %s", r.URL.RequestURI())
		}
		if r.URL.Query().Get("page") == "2" {
			io.WriteString(w, `<article><a href="/cn/test-103">Second page</a></article>`)
			return
		}
		io.WriteString(w, `<article data-rank="1"><a href="/cn/test-101">First</a><span>00:15</span></article>
		<article data-rank="2"><a href="/cn/test-102">Zulu</a><span>01:50</span></article>
		<article><a href="/cn/test-104">Alpha</a><span>01:30</span></article>
		<a href="?sort=weekly_views&amp;page=2">Next</a>`)
	})
	c.SetEnabled(MissAV, true)
	q := Query{Source: MissAV, Locale: "zh-Hans", Channel: "categories", Term: Term{Kind: "genre", Ref: online.Ref{AdapterID: MissAV, ItemID: "a"}}, Sort: "weekly_views", MinDuration: time.Minute}
	first, err := c.Browse(t.Context(), q)
	if err != nil || len(first.Items) != 2 || first.Items[0].Title != "Zulu" || first.NextCursor == "" {
		t.Fatal("no ordered continuation", err)
	}
	if first.Items[0].Rank != 2 || first.Items[1].Rank != 0 {
		t.Fatal("invented or renumbered a site rank")
	}
	q.Cursor = first.NextCursor
	if _, err := c.Browse(t.Context(), q); err != nil {
		t.Fatal("invalid continuation", err)
	}
	q.Sort = "monthly_views"
	if _, err := c.Browse(t.Context(), q); !errors.Is(err, online.ErrInvalid) {
		t.Fatal("reused another order's cursor")
	}
	q.Source = Jable
	q.Term.Ref.AdapterID = Jable
	q.Cursor = ""
	c.SetEnabled(Jable, true)
	if _, err := c.Browse(t.Context(), q); !errors.Is(err, online.ErrUnsupported) {
		t.Fatal("unconfirmed site sort sent")
	}
}

// TestChartPagination checks the site's equivalent period parameter and rejects hidden or unsafe continuations.
func TestChartPagination(t *testing.T) {
	for _, tc := range []struct {
		name, link string
		next       bool
	}{
		{"advertised period", `<a href="?sort=monthly_views&amp;page=2">Next</a>`, true},
		{"different period", `<a href="?sort=weekly_views&amp;page=2">Other</a>`, false},
		{"hidden", `<template><a href="?page=2">Next</a></template>`, false},
		{"hidden by style", `<div style="display: none"><a href="?page=2">Next</a></div>`, false},
		{"pagination nav", `<nav><a href="?page=2">Next</a></nav>`, true},
		{"extra query", `<a href="?page=2&amp;redirect=other">Next</a>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/ja/monthly-hot" {
					t.Error("wrong monthly route")
				}
				io.WriteString(w, `<article><a href="/ja/test-111">Fixture</a></article>`+tc.link)
			})
			c.SetEnabled(MissAV, true)
			p, err := c.Browse(t.Context(), Query{Source: MissAV, Locale: "ja", Channel: "popular", Range: "30d"})
			if err != nil || (p.NextCursor != "") != tc.next || len(p.Items) != 1 {
				t.Fatalf("chart continuation %q: %v", p.NextCursor, err)
			}
		})
	}
}

// TestChartOrder prevents applying a different period's ordering to a named chart.
func TestChartOrder(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<article><a href="/ja/test-101">First</a></article>`)
	})
	c.SetEnabled(MissAV, true)
	_, err := c.Browse(t.Context(), Query{Source: MissAV, Locale: "ja", Channel: "popular", Range: "30d", Sort: "weekly_views"})
	if !errors.Is(err, online.ErrUnsupported) {
		t.Fatal("sent a conflicting chart order", err)
	}
}

// TestFilmCardIdentity separates numbered channels and navigation from actual film cards.
func TestFilmCardIdentity(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<a href="/route/en/123channel">Category</a><a href="/en/genre-01">Directory</a>
		<nav><div class="thumbnail"><a href="/en/nav-001">Menu</a></div></nav>
		<template><div class="thumbnail"><a href="/en/sample-001">Unbound</a></div></template>
		<div class="thumbnail group"><div class="relative"><a href="/one/en/sample-001"><img data-src="https://d.surrit.com/fixture/cover.jpg" alt="Artwork"><video class="preview"></video></a>
		<a href="/one/en/sample-001"><span>01:12:01</span></a></div><a href="/two/en/sample-001">Sample 1</a></div>
		<article><a href="/en/sample-002"><img data-src="https://other.invalid/x.jpg" src="/actual.webp">Sample 2</a></article>
		<article><a href="/en/sample-003"><img data-src="https://other.surrit.com/x.jpg">Sample 3</a></article>`)
	})
	c.SetEnabled(MissAV, true)
	p, err := c.Browse(t.Context(), Query{Source: MissAV, Channel: "added"})
	if err != nil || len(p.Items) != 3 {
		t.Fatalf("got %d films, want three cards: %v", len(p.Items), err)
	}
	f := p.Items[0]
	if f.Ref.ItemID != "sample-001" || f.Title != "Sample 1" || f.Duration != 4321*time.Second || f.Cover.Raw() != "https://d.surrit.com/fixture/cover.jpg" {
		t.Fatal("selected a menu item, preview or template instead of the film")
	}
	if p.Items[1].Cover.Raw() != Website(MissAV)+"actual.webp" || p.Items[2].Cover.Raw() != "" || c.AllowedStream(MissAV, "https://d.surrit.com/fixture/video.mp4") {
		t.Fatal("incorrect artwork fallback or asset permission")
	}
}

// TestMissAVLocalizedPages follows one reference across localized lists, filters and playback.
func TestMissAVLocalizedPages(t *testing.T) {
	for _, tc := range []struct{ locale, prefix string }{{"zh-Hans", "/cn/"}, {"zh-Hant", "/"}, {"ja", "/ja/"}, {"en", "/en/"}} {
		t.Run(tc.locale, func(t *testing.T) {
			ctx := t.Context()
			prefix := tc.prefix
			ref := online.Ref{AdapterID: MissAV, ItemID: "test-123"}
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.RequestURI() {
				case prefix + "new":
					fmt.Fprintf(w, `<article><a href="/dm987%[1]stest-123">TEST-123 Film</a><a href="/dm222%[1]sgenres/group">Group</a></article><a href="/dm77%[1]snew?page=2">Next</a>`, prefix)
				case "/dm77" + prefix + "new?page=2":
					io.WriteString(w, `<p class="no-results"></p>`)
				case prefix + "genres":
					fmt.Fprintf(w, `<a href="/dm222%sgenres/group">Group</a>`, prefix)
				case "/dm222" + prefix + "genres/group", prefix + "search/test%20123":
					fmt.Fprintf(w, `<article><a href="%stest-123">TEST-123 Film</a></article>`, prefix)
				case "/dm987" + prefix + "test-123":
					fmt.Fprintf(w, `<link rel="canonical" href="/en/test-123"><h1>TEST-123 Film</h1><video src="/main.mp4"></video><div class="thumbnail"><a href="/dm42%stest-124">TEST-124 Other</a></div>`, prefix)
				default:
					t.Errorf("unexpected localized route %s", r.URL.RequestURI())
					http.NotFound(w, r)
				}
			})
			c.SetEnabled(MissAV, true)
			q := Query{Source: MissAV, Channel: "added", Locale: tc.locale}
			page, err := c.Browse(ctx, q)
			if err != nil || len(page.Items) != 1 || page.Items[0].Ref != ref || len(page.Items[0].Terms) != 1 || page.NextCursor == "" {
				t.Fatalf("localized page lost identity, category or continuation: %v", err)
			}
			q.Cursor = page.NextCursor
			wrong := q
			wrong.Locale = "ja"
			if tc.locale == "ja" {
				wrong.Locale = "en"
			}
			if _, err := c.Browse(ctx, wrong); !errors.Is(err, online.ErrInvalid) {
				t.Fatal("accepted continuation after a language change", err)
			}
			if _, err := c.Browse(ctx, q); err != nil {
				t.Fatal("localized continuation", err)
			}
			dir, err := c.Categories(ctx, Query{Source: MissAV, Locale: tc.locale, Term: Term{Kind: "genre"}})
			if err != nil || len(dir.Items) != 1 || dir.Items[0].Ref != page.Items[0].Terms[0].Ref {
				t.Fatal("localized category directory", err)
			}
			for _, query := range []Query{{Source: MissAV, Locale: tc.locale, Text: "test 123"}, {Source: MissAV, Locale: tc.locale, Channel: "categories", Term: dir.Items[0]}} {
				if res, err := c.Browse(ctx, query); err != nil || len(res.Items) != 1 || res.Items[0].Ref != ref {
					t.Fatal("localized search or category", err)
				}
			}
			film, err := c.Detail(ctx, ref, tc.locale)
			if err != nil || len(film.Related) != 1 || film.Related[0].Ref.ItemID != "test-124" || film.PageURL.Raw() != "https://missav.live/dm987"+prefix+ref.ItemID {
				t.Fatal("localized detail or recommendations", err)
			}
			if streams, err := c.ResolvePlayback(ctx, online.PlaybackRequest{Item: ref, Locale: tc.locale}); err != nil || len(streams) != 1 {
				t.Fatal("localized playback", err)
			}
			if c.PageURL(ref, wrong.Locale) == film.PageURL.Raw() {
				t.Fatal("a learned routing prefix overrode the new language")
			}
		})
	}
}

// TestMissAVCardTitles reproduces the repeated slug in anchor attributes on real card layouts.
func TestMissAVCardTitles(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `<div class="thumbnail group"><div class="relative">
		<a href="/cn/test-101" alt="test-101"><img alt="封面说明" data-src="/cover.jpg"></a>
		<a href="/cn/test-101" alt="test-101"><span>01:25</span></a></div>
		<div class="truncate"><a href="/cn/test-101" alt="test-101">test-101 小桥 &amp; Blue Sky</a></div></div>
		<article><a href="/cn/test-102" alt="test-102"><img alt="封面上的片名"></a><a href="/cn/test-102">test-102</a></article>
		<article><a href="/cn/test-103" alt="test-103"><span>02:22</span></a></article>
		<article><a href="/cn/test-104" title="TEST-104 Mixed Case" alt="test-104">test-104</a></article>`)
	})
	c.SetEnabled(MissAV, true)
	p, err := c.Browse(t.Context(), Query{Source: MissAV, Locale: "zh-Hans", Channel: "added"})
	if err != nil || len(p.Items) != 4 || calls.Load() != 1 {
		t.Fatalf("got %d cards in %d requests: %v", len(p.Items), calls.Load(), err)
	}
	for i, want := range []string{"TEST-101 小桥 & Blue Sky", "封面上的片名", "TEST-103", "TEST-104 Mixed Case"} {
		f := p.Items[i]
		if f.Title != want || f.Code != fmt.Sprintf("TEST-%d", 101+i) || f.Ref.ItemID != fmt.Sprintf("test-%d", 101+i) {
			t.Errorf("card %d has title %q, code %q, ID %q", i, f.Title, f.Code, f.Ref.ItemID)
		}
	}
}

// TestRenderedRecommendations checks sibling grids and sidebars outside explicitly named related sections.
func TestRenderedRecommendations(t *testing.T) {
	for _, tc := range []struct{ source, prefix, card string }{{MissAV, "/dynamic/en/", "thumbnail group"}, {Jable, "/videos/", "video-img-box"}} {
		t.Run(tc.source, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				card := func(id string) string {
					return `<div class="` + tc.card + `"><a href="` + tc.prefix + id + `#side" alt="Another film"><img data-src="/related.jpg"></a><video src="/preview.mp4"></video><span>01:12</span></div>`
				}
				io.WriteString(w, `<h1>Film</h1><meta property="og:image" content="/main.jpg"><video class="player" id="player" src="/main.mp4"></video>`+
					`<template>`+card("fake-10")+`</template><div class="right-sidebar">`+card("sample-1")+card("sample-2")+`</div><section>`+card("sample-2")+card("sample-3")+`</section><footer>`+card("fake-12")+`</footer>`)
			})
			c.SetEnabled(tc.source, true)
			ref := online.Ref{AdapterID: tc.source, ItemID: "sample-1"}
			f, err := c.Detail(t.Context(), ref, "en")
			if err != nil || f.Duration != 0 || f.Cover.Raw() != Website(tc.source)+"main.jpg" || len(f.Related) != 2 || f.Related[0].Ref.ItemID != "sample-2" || f.Related[1].Ref.ItemID != "sample-3" || strings.Contains(f.Related[0].PageURL.Raw(), "#") {
				t.Fatalf("bad detail or related cards (%d): %v", len(f.Related), err)
			}
			streams, err := c.ResolvePlayback(t.Context(), online.PlaybackRequest{Item: ref})
			if err != nil || len(streams) != 1 || streams[0].URL.Raw() != Website(tc.source)+"main.mp4" {
				t.Fatal("preview affected selected stream", err)
			}
		})
	}
}

// TestMovingSite checks origin changes, independent route prefixes and session isolation.
func TestMovingSite(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "films.example.com" {
			t.Errorf("unexpected host %s", r.Host)
			return
		}
		switch r.URL.RequestURI() {
		case "/en/":
			http.Redirect(w, r, "/route/one/en", 301)
		case "/route/one/en":
			http.SetCookie(w, &http.Cookie{Name: "test", Value: "one", Path: "/"})
			io.WriteString(w, `<article><a href="/other/en/test-001?private=ignored">Fixture</a><a href="/another/en/genres/a">Term</a></article><a href="/variant/en/new">Latest</a><a href="https://other.example.com/en/test-002">Other</a>`)
		case "/other/en/test-001":
			io.WriteString(w, `<h1>Fixture</h1><link rel="canonical" href="/new-path/en/test-001">`)
		case "/variant/en/new":
			io.WriteString(w, `<article><a href="/en/test-003">Fixture</a></article><a href="/second/en/new?page=2">Next</a>`)
		case "/second/en/new?page=2":
			io.WriteString(w, `<p>No results</p>`)
		case "/en/search/out":
			http.Redirect(w, r, "https://external.example.com/en/", 302)
		default:
			t.Errorf("unexpected route %s", r.URL.RequestURI())
			http.NotFound(w, r)
		}
	})
	for _, bad := range []string{"localhost", "127.0.0.1", "https://example.com:8000", "http://example.com", "example.com/a", "me@example.com", "example.com?query", "-bad.example.com", "example.com#x", "https://"} {
		if c.SetDomain(MissAV, bad) {
			t.Fatal("accepted invalid domain", bad)
		}
	}
	if !c.SetDomain(MissAV, "https://FILMS.example.com/") {
		t.Fatal("valid origin rejected")
	}
	c.SetEnabled(MissAV, true)
	ctx := t.Context()
	home, err := c.Browse(ctx, Query{Source: MissAV, Channel: "discover"})
	if err != nil || len(home.Items) != 1 || len(home.Items[0].Terms) != 1 {
		t.Fatal("discovery", err, len(home.Items))
	}
	ref := home.Items[0].Ref
	if _, err = c.Detail(ctx, ref, "en"); err != nil {
		t.Fatal("detail", err)
	}
	q := Query{Source: MissAV, Channel: "added"}
	one, err := c.Browse(ctx, q)
	if err != nil || one.NextCursor == "" {
		t.Fatal("next", err)
	}
	q.Cursor = one.NextCursor
	if _, err = c.Browse(ctx, q); err != nil {
		t.Fatal("continuation", err)
	}
	if _, err = c.Browse(ctx, Query{Source: MissAV, Text: "out"}); !errors.Is(err, ErrRestricted) {
		t.Fatal("cross-site redirect", err)
	}
	if !c.SetDomain(MissAV, "next.example.com") || c.Enabled(MissAV) || c.PageURL(ref, "en") != "https://next.example.com/en/test-001" {
		t.Fatal("stale session or favorite")
	}
	c.SetEnabled(MissAV, true)
	if _, err = c.Browse(ctx, q); !errors.Is(err, online.ErrInvalid) {
		t.Fatal("stale cursor", err)
	}
	if !c.SetDomain(Jable, "watch.example.com") || !c.AllowedStream(Jable, "https://cdn.watch.example.com/video.mp4") || c.AllowedStream(Jable, "https://cdn.jable.tv/video.mp4") || !c.SetDomain(Jable, "") || c.Name(Jable) != Name(Jable) {
		t.Fatal("relay origin or reset")
	}
}

// TestBrowseContracts covers permission, source routes, term traversal, paging,
// date semantics and invalidation on changes to the session or local filters.
func TestBrowseContracts(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.RequestURI() {
		case "/en/genres":
			io.WriteString(w, `<a href="/en/genres/a">A</a><a href="https://other.invalid/en/genres/other">wrong site</a><a href="/en/genres/a">duplicate</a>`)
		case "/en/genres/a":
			io.WriteString(w, `<article><a href="/en/test-001">Fixture 1</a><a href="/en/series/s">Series</a></article>`)
		case "/en/release":
			io.WriteString(w, `<div class="thumbnail group relative"><a href="/en/test-001"><img data-src="https://fourhoi.com/a.jpg" alt="Thumbnail"><span>01:02:00</span></a><a href="/en/test-001">TEST-001 Fixture</a><time class="release-date" datetime="2026-01-06"></time><time datetime="2025-11-02"></time><a href="/en/genres/a">A</a></div>
			<article><a href="/en/test-002">Unknown release</a><time datetime="2026-01-12"></time></article>
			<article><a href="/en/test-003">Old release</a><time class="release-date" datetime="2026-01-05"></time></article>
			<a href="?page=2">Next</a>`)
		case "/en/release?page=2":
			io.WriteString(w, `<p>No results</p><a href="?page=2">Repeat</a><a href="https://other.invalid/en/release?page=3">Other</a>`)
		case "/search/test%20query/":
			io.WriteString(w, `<div class="video-img-box"><a href="/videos/test-001/"><img data-src="https://fourhoi.com/cross.jpg"></a><h6><a href="/videos/test-001/">Fixture</a></h6><span class="label">11:05</span><time datetime="2026-01-12"></time></div><a href="/search/test%20query/2/">Next</a>`)
		default:
			t.Error("unexpected listing route")
			http.NotFound(w, r)
		}
	})
	ctx := t.Context()
	q := Query{Source: MissAV, Channel: "released", Range: "7d", MinDuration: time.Hour, Filters: []Term{{Kind: "genre", Ref: online.Ref{AdapterID: MissAV, ItemID: "a"}}}}
	if _, err := c.Browse(ctx, q); err != ErrDisabled || calls.Load() != 0 {
		t.Fatal("opt-in bypass")
	}
	c.SetEnabled(MissAV, true)
	if _, err := c.Categories(ctx, Query{Source: MissAV, Term: Term{Kind: "series"}}); !errors.Is(err, online.ErrUnsupported) || calls.Load() != 0 {
		t.Fatal("requested a standalone series directory")
	}
	dir, err := c.Categories(ctx, Query{Source: MissAV, Term: Term{Kind: "genre"}})
	if err != nil || len(dir.Items) != 1 || dir.Items[0].Ref != (online.Ref{AdapterID: MissAV, ItemID: "a"}) {
		t.Fatal("directory", err)
	}
	list, err := c.Browse(ctx, Query{Source: MissAV, Channel: "categories", Term: dir.Items[0]})
	if err != nil || len(list.Items) != 1 || len(list.Items[0].Terms) != 2 {
		t.Fatal("term navigation", err)
	}
	first, err := c.Browse(ctx, q)
	if err != nil || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal("filtered page", err)
	}
	f := first.Items[0]
	if f.Ref.AdapterID != MissAV || f.Ref.ItemID != "test-001" || f.Code != "TEST-001" || f.Duration != 62*time.Minute || f.Item.Released.Day() != 6 || f.Item.Added.Month() != 11 || f.Cover.Raw() == "" {
		t.Fatal("lost distinct page fields")
	}
	q.Cursor = first.NextCursor
	other := fixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("cursor from another client made a request") })
	other.SetEnabled(MissAV, true)
	if _, err := other.Browse(ctx, q); err != online.ErrInvalid {
		t.Fatal("cross-profile cursor")
	}
	last, err := c.Browse(ctx, q)
	if err != nil || len(last.Items) != 0 || last.NextCursor != "" {
		t.Fatal("bad terminal page", err)
	}
	q.Range = "day"
	if _, err := c.Browse(ctx, q); err != online.ErrInvalid {
		t.Fatal("cross-filter cursor")
	}
	q.Range = "7d"
	c.SetEnabled(MissAV, false)
	c.SetEnabled(MissAV, true)
	if _, err := c.Browse(ctx, q); err != online.ErrInvalid || calls.Load() != 4 {
		t.Fatal("cross-session cursor")
	}
	c.SetEnabled(Jable, true)
	search, err := c.Browse(ctx, Query{Source: Jable, Text: "test query", Range: "month", Month: "2026-01"})
	if err != nil || len(search.Items) != 1 || search.NextCursor == "" || !search.Items[0].Released.IsZero() || search.Items[0].Cover.Raw() != "" {
		t.Fatal("independent second source", err)
	}
	if _, err := c.Browse(ctx, Query{Source: Jable, Channel: "released"}); err != online.ErrUnsupported {
		t.Fatal("advertised unverified release dates")
	}
}

// TestCategoryScopeAndCalendar protects category ownership even for two sites
// with the same directory kind and preserves a date window across midnight.
func TestCategoryScopeAndCalendar(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.RequestURI() {
		case "/en/genres":
			io.WriteString(w, `<a href="/en/genres/common">Fixture</a>`)
		case "/en/release":
			io.WriteString(w, `<article><a href="/en/test-001">First</a><time class="release-date" datetime="2026-01-12"></time></article><a href="?page=2">Next</a>`)
		case "/en/release?page=2":
			io.WriteString(w, `<article><a href="/en/test-002">Second</a><time class="release-date" datetime="2026-01-12"></time></article><article><a href="/en/test-003">Future</a><time class="release-date" datetime="2026-01-13"></time></article>`)
		default:
			http.NotFound(w, r)
		}
	})
	ctx := t.Context()
	c.SetEnabled(MissAV, true)
	c.SetEnabled(Jable, true)
	dir, err := c.Categories(ctx, Query{Source: MissAV, Term: Term{Kind: "genre"}})
	if err != nil || len(dir.Items) != 1 {
		t.Fatal("directory", err)
	}
	for _, q := range []Query{
		{Source: Jable, Channel: "categories", Term: dir.Items[0]},
		{Source: Jable, Channel: "added", Filters: dir.Items},
		{Source: Jable, Text: "sample", Filters: dir.Items},
		{Source: Jable, Text: "   "},
		{Source: MissAV, Channel: "released", Text: "unexpected"},
	} {
		if _, err := c.Browse(ctx, q); !errors.Is(err, online.ErrInvalid) || calls.Load() != 1 {
			t.Errorf("invalid source, scope or operation reached the network or returned %v", err)
		}
	}
	q := Query{Source: MissAV, Channel: "released", Range: "day"}
	first, err := c.Browse(ctx, q)
	if err != nil || first.NextCursor == "" || len(first.Items) != 1 {
		t.Fatal("first day", err)
	}
	q.Cursor = first.NextCursor
	c.Now = func() time.Time { return time.Date(2026, 1, 13, 1, 0, 0, 0, time.UTC) }
	second, err := c.Browse(ctx, q)
	if err != nil || len(second.Items) != 1 || second.Items[0].Ref.ItemID != "test-002" {
		t.Fatal("second page changed its date window", err)
	}
}

// TestDetailAndPlayback ensures that media is not contacted by browse or resolve,
// addresses stay source-scoped and a new resolution observes expiry and gates.
func TestDetailAndPlayback(t *testing.T) {
	var streams atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/videos/test-001/":
			http.SetCookie(w, &http.Cookie{Name: "fixture", Value: "session", Path: "/", Secure: true})
			io.WriteString(w, `<aside><video src="/other.mp4"></video><a href="/tags/other/">Other</a></aside>`)
			io.WriteString(w, `<section class="related-videos"><article><a href="/videos/test-006/">TEST-006 Another film</a><video src="/preview.mp4"></video><span>04:15</span><a href="/tags/preview/">Preview tag</a></article><a href="/videos/test-001/">Self</a><a href="https://other.invalid/videos/test-007/">Foreign</a></section>`)
			io.WriteString(w, `<meta property="og:title" content="TEST-001 Fixture"><meta property="video:duration" content="3600"><meta property="og:image" content="/cover.png"><a href="/tags/fixture/">Fixture tag</a><video><source src="/one.mp4?expires=2000000000" label="1080p"><source src="https://cdn.jable.tv/two.m3u8"><source src="https://other.invalid/wrong.mp4"></video>`)
		case "/videos/test-002/":
			io.WriteString(w, `<iframe src="/embed/thing"></iframe><script>var source="/protected.mp4"</script><video data-drm="protected"><source src="/locked.mp4"></video>`)
		case "/videos/test-003/":
			io.WriteString(w, `<video src="/one.mp4?exp=1"></video>`)
		case "/videos/test-004/":
			io.WriteString(w, `<link rel="canonical" href="/videos/something-else/">`)
		case "/videos/test-005/":
			io.WriteString(w, `<video src="/one.mp4"></video><video src="/unrelated.mp4"></video>`)
		case "/one.mp4", "/cover.png":
			if r.Header.Get("Cookie") != "" || r.Referer() != "" || r.Header.Get("Authorization") != "" {
				t.Error("page credentials forwarded")
			}
			if r.URL.Path == "/cover.png" {
				png.Encode(w, image.NewRGBA(image.Rect(0, 0, 1, 1)))
				return
			}
			streams.Add(1)
			if r.Header.Get("Range") != "bytes=1-3" {
				t.Error("missing range")
			}
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "abc")
		default:
			t.Error("unexpected access to protected or unrelated item")
		}
	})
	c.SetEnabled(Jable, true)
	ctx := t.Context()
	ref := online.Ref{AdapterID: Jable, ItemID: "test-001"}
	f, err := c.Detail(ctx, ref, "en")
	if err != nil || f.Duration != time.Hour || len(f.Terms) != 1 || f.PageURL.Raw() != Website(Jable)+"videos/test-001/" {
		t.Fatal("detail", err)
	}
	if len(f.Related) != 1 || f.Related[0].Ref != (online.Ref{AdapterID: Jable, ItemID: "test-006"}) || f.Related[0].Duration != 255*time.Second {
		t.Fatal("related cards must be distinct from the selected film and restricted to its source")
	}
	if b, err := c.Cover(ctx, Jable, f.Cover); err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Fatal("cover", err)
	}
	choices, err := c.ResolvePlayback(ctx, online.PlaybackRequest{Item: ref})
	if err != nil || len(choices) != 2 || choices[0].Label != "1080p" || choices[1].Format != online.HLS || streams.Load() != 0 {
		t.Fatal("resolve", err)
	}
	resp, err := c.OpenStream(ctx, Jable, choices[0].URL.Raw(), "bytes=1-3")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 || streams.Load() != 1 {
		t.Fatal("range response")
	}
	for id, want := range map[string]error{"test-002": ErrWebsite, "test-003": online.ErrExpired, "test-004": online.ErrNotFound, "test-005": ErrWebsite, "../invalid": online.ErrInvalid} {
		ref.ItemID = id
		if _, err := c.ResolvePlayback(ctx, online.PlaybackRequest{Item: ref}); err != want {
			t.Errorf("resolution failure category = %v, want %v", err, want)
		}
	}
}

// TestResourceSelection verifies that listing never requests every result and
// that the explicit detail request cannot add trackers or replace a selection.
func TestResourceSelection(t *testing.T) {
	var details atomic.Int32
	const magnet = `magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567`
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/listing", "/search?q=TEST-001":
			io.WriteString(w, `<table class="table file-list"><tbody><tr><td><a href="/!abcd">TEST-001 Fixture 1080p</a><time datetime="2026-03-07"></time></td><td class="td-size">1.5 GB</td><td class="seeders">0</td></tr><tr><td><a href="/!efgh">Other</a></td><td class="td-size">unknown</td></tr></tbody></table><a href="/listing?page=2">Next</a>`)
		case "/!abcd", "/!efgh":
			details.Add(1)
			io.WriteString(w, `<h2 class="magnet-title">TEST-001 Fixture 1080p</h2><div class="input-group magnet-box"><input value="`+magnet+`&amp;tr=https://tracker.invalid/private&amp;ws=https://other.invalid"><a href="`+magnet+`">Link</a></div>`)
		case "/search?q=none":
			io.WriteString(w, `<table class="file-list"><tr><td>我们未能找到相关结果。</td></tr></table>`)
		default:
			t.Error("unexpected resource request")
		}
	})
	c.SetEnabled(Mag18, true)
	ctx := t.Context()
	latest, err := c.Magnets(ctx, Query{Source: Mag18, Channel: "latest"})
	if err != nil || len(latest.Items) != 2 || latest.NextCursor == "" {
		t.Fatal("resource listing", err)
	}
	results, err := c.Magnets(ctx, Query{Source: Mag18, Text: "TEST-001"})
	if err != nil || len(results.Items) != 2 || results.NextCursor != "" || details.Load() != 0 {
		t.Fatal("resource search", err)
	}
	r := results.Items[0]
	if r.Magnet.Published.Day() != 7 || !results.Items[1].Magnet.Published.IsZero() {
		t.Fatal("missing or incorrect resource publication date")
	}
	if r.Seeders == nil || *r.Seeders != 0 || r.SizeBytes == nil || *r.SizeBytes != 1536<<20 || r.URI.Raw() != "" || results.Items[1].SizeBytes != nil || results.Items[1].Seeders != nil {
		t.Fatal("missing or unknown fields conflated")
	}
	selected, err := c.Resource(ctx, r)
	if err != nil || selected.URI.Raw() != magnet || details.Load() != 1 || selected.Validate(Mag18) != nil {
		t.Fatal("unexpected validated magnet", err)
	}
	if _, err := c.Resource(ctx, results.Items[1]); err != online.ErrNotFound {
		t.Fatal("selection replaced")
	}
	empty, err := c.Magnets(ctx, Query{Source: Mag18, Text: "none"})
	if err != nil || len(empty.Items) != 0 {
		t.Fatal("legitimate empty page", err)
	}
}

// TestAccessAndIsolation covers revocation, cookie jars, redirects and sanitized errors.
func TestAccessAndIsolation(t *testing.T) {
	started := make(chan struct{})
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/en/search/set":
			http.SetCookie(w, &http.Cookie{Name: "fixture", Value: "session", Secure: true, Path: "/"})
			io.WriteString(w, `<p>No results</p>`)
		case "/en/search/check":
			if r.Header.Get("Cookie") == "" {
				t.Error("missing scoped cookie")
			}
			io.WriteString(w, `<p>No results</p>`)
		case "/search/isolate/", "/en/search/isolate":
			if r.Header.Get("Cookie") != "" {
				t.Error("cookie leaked")
			}
			io.WriteString(w, `<p>No results</p>`)
		case "/en/search/private":
			http.Redirect(w, r, "https://127.0.0.1/private", 302)
		case "/en/search/cross":
			http.Redirect(w, r, Website(Jable), 302)
		case "/en/search/login":
			http.Redirect(w, r, "/login/", 302)
		case "/en/search/verify":
			w.WriteHeader(403)
			io.WriteString(w, `<title>Just a moment...</title>`)
		case "/en/search/deny":
			w.WriteHeader(403)
		case "/en/search/limit":
			w.WriteHeader(429)
		case "/en/search/layout":
			io.WriteString(w, `<div>Different page</div>`)
		case "/en/search/wait":
			close(started)
			<-r.Context().Done()
		default:
			t.Error("redirect escaped policy")
		}
	})
	ctx := t.Context()
	c.SetEnabled(MissAV, true)
	c.SetEnabled(Jable, true)
	for _, tc := range []struct {
		source, word string
		want         error
	}{
		{MissAV, "set", nil}, {MissAV, "check", nil}, {Jable, "isolate", nil}, {MissAV, "private", ErrRestricted}, {MissAV, "cross", ErrRestricted}, {MissAV, "login", online.ErrUnauthorized}, {MissAV, "verify", ErrVerification}, {MissAV, "deny", ErrRestricted}, {MissAV, "limit", online.ErrRateLimited}, {MissAV, "layout", ErrLayout},
	} {
		_, err := c.Browse(ctx, Query{Source: tc.source, Text: tc.word})
		if !errors.Is(err, tc.want) || c.Status(tc.source).Err != tc.want {
			t.Errorf("unexpected access category = %v, want %v", err, tc.want)
		}
	}
	done := make(chan error, 1)
	go func() { _, err := c.Browse(ctx, Query{Source: MissAV, Text: "wait"}); done <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	c.SetEnabled(MissAV, false)
	c.SetEnabled(MissAV, true)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("revocation", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("revocation left an active request")
	}
	if !c.Status(MissAV).Checked.IsZero() {
		t.Fatal("stale access result")
	}
	if _, err := c.Browse(ctx, Query{Source: MissAV, Text: "isolate"}); err != nil {
		t.Fatal(err)
	}
}

// TestPrivatePageRecheck requires the original page to succeed after a visible
// check. Other sites, paths, clients and subsequent permissions stay separate.
func TestPrivatePageRecheck(t *testing.T) {
	var checks atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/en/search/fixture":
			checks.Add(1)
			if r.Header.Get("Cookie") != "passed=one" {
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, "<title>Security verification</title>")
				return
			}
		case "/en/new", "/search/fixture/":
			if r.Header.Get("Cookie") != "" {
				t.Error("private cookies escaped their site or path")
			}
		default:
			t.Error("unexpected verification target")
		}
		io.WriteString(w, "<p>No results</p>")
	})
	ctx := t.Context()
	c.SetEnabled(MissAV, true)
	c.SetEnabled(Jable, true)
	q := Query{Source: MissAV, Text: "fixture"}
	_, err := c.Browse(ctx, q)
	if !errors.Is(err, ErrVerification) || strings.Contains(err.Error(), q.Text) {
		t.Fatal("missing or unredacted verification prompt")
	}
	target, resume := c.Verification(err)
	if target.Raw() != Website(MissAV)+"en/search/fixture" || resume == nil {
		t.Fatal("did not retain the blocked request")
	}
	values := []*http.Cookie{
		{Name: "passed", Value: "one", Domain: ".missav.live", Path: "/en/search", Secure: true},
		{Name: "other", Value: "two", Domain: Name(Jable), Path: "/"},
		{Name: "expired", Value: "three", Domain: Name(MissAV), Expires: c.Now()},
		{Name: "unknown", Value: "four"},
	}
	if !resume(values) || resume(values) || c.Status(MissAV).Err != ErrVerification || checks.Load() != 1 {
		t.Fatal("a browser handoff must be single-use and cannot establish successful access")
	}
	if result, err := c.Browse(ctx, q); err != nil || len(result.Items) != 0 || c.Status(MissAV).Err != nil || checks.Load() != 2 {
		t.Fatal("failed to recheck original operation", err)
	}
	for _, other := range []Query{{Source: MissAV, Channel: "added"}, {Source: Jable, Text: "fixture"}} {
		if _, err := c.Browse(ctx, other); err != nil {
			t.Fatal(err)
		}
	}
	c.SetEnabled(MissAV, false)
	c.SetEnabled(MissAV, true)
	_, err = c.Browse(ctx, q)
	_, stale := c.Verification(err)
	c.SetEnabled(MissAV, false)
	c.SetEnabled(MissAV, true)
	if stale == nil || stale(values) {
		t.Fatal("old browser handoff survived revocation")
	}
}

// TestImageAndStreamGuards checks each redirect, MIME confusion, size and Range.
func TestImageAndStreamGuards(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect.jpg", "/redirect.mp4":
			http.Redirect(w, r, "https://other.invalid"+r.URL.Path, 302)
		case "/wrong.jpg":
			w.Header().Set("Content-Type", "audio/mpeg")
		case "/oversized.png":
			w.Header().Set("Content-Length", "6000000")
		case "/invalid.png":
			io.WriteString(w, "not an image")
		default:
			t.Error("invalid request reached the transport")
		}
	})
	ctx := t.Context()
	c.SetEnabled(Jable, true)
	for name, want := range map[string]error{"redirect.jpg": ErrRestricted, "wrong.jpg": ErrRestricted, "oversized.png": ErrLayout, "invalid.png": ErrLayout, "logout": ErrRestricted} {
		if _, err := c.Cover(ctx, Jable, online.NewLink(Website(Jable)+name)); err != want {
			t.Errorf("cover category %v, want %v", err, want)
		}
	}
	if _, err := c.OpenStream(ctx, Jable, Website(Jable)+"redirect.mp4", ""); err != ErrRestricted {
		t.Fatal("stream redirect", err)
	}
	if _, err := c.OpenStream(ctx, Jable, Website(Jable)+"item.mp4", "bytes=0-3,20-30"); err != online.ErrInvalid {
		t.Fatal("multi-range request", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Browse(cancelled, Query{Source: Jable}); err != context.Canceled {
		t.Fatal("lost cancellation", err)
	}
}
