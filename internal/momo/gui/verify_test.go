package gui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/providers"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// blockedCatalog simulates a cookie-bound search without contacting any external website.
type blockedCatalog struct{ calls int }

// RoundTrip blocks the separate HTTP client even after the user has verified in the browser.
func (b *blockedCatalog) RoundTrip(r *http.Request) (*http.Response, error) {
	b.calls++
	return &http.Response{StatusCode: 403, Header: http.Header{"Cf-Mitigated": {"challenge"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

// TestVerifiedBrowserContinuation exercises the host, site adapter and original task with a second gate on detail.
func TestVerifiedBrowserContinuation(t *testing.T) {
	a, n := newTestApp(t, true)
	transport := &blockedCatalog{}
	p := &providers.StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", Client: &http.Client{Transport: transport}, SearchLinkPattern: regexp.MustCompile(`href="(/v/[a-z]+)"`), VerifyCodeMatch: true}
	engine := n.FetchEngine()
	engine.Register(&fetch.ChainProvider{ProviderID: "general", Ver: "fixture", Members: []fetch.Provider{p}})
	work, err := n.Store().UpsertWork(t.Context(), storage.WorkMetadataUpdate{MediaID: identity.NewLocalMediaID(), Namespace: identity.NamespaceStandard, Code: "TEST-901"})
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan *fetch.Continuation, 1)
	result, err := engine.StartWork(t.Context(), work.MediaID, fetch.FetchOptions{OnlyProviderID: "general", BatchID: "batch"}, "fixture", ready)
	if err != nil || result.Waiting == nil {
		t.Fatal("expected initial gate", err)
	}
	defer result.Waiting.Cancel()
	v := &verificationWindow{generation: n.ListFetchChallenges()[0].Generation}
	a.getManageState().verification = v
	attempt := 0
	read := func(ctx context.Context, target string, limit int64) (string, int, error) {
		switch target {
		case "https://javdb.com/search?q=TEST-901":
			if attempt > 0 {
				t.Fatal("navigated away from the verified detail before reading it")
			}
			return `<a href="/v/item">Fixture</a>`, 200, nil
		case "https://javdb.com/v/item":
			if attempt == 0 {
				return `<form id="challenge-form"></form>`, 200, nil
			}
			return `<h1>TEST-901 Fixture</h1><script src="/challenge-platform/test.js"></script>`, 200, nil
		}
		t.Fatal("unexpected target")
		return "", 0, nil
	}
	for attempt = range 2 {
		ch := n.ListFetchChallenges()[0]
		if attempt == 1 && ch.URL != "https://javdb.com/v/item" {
			t.Fatal("stale search verification target")
		}
		if attempt == 0 {
			a.recheckInWindow(v, ch, read)
		} else {
			if a.getManageState().verification != v || v.recheck == nil {
				t.Fatal("second verification lost the approved browser profile")
			}
			v.recheck()
		}
		if transport.calls != 1 || len(ready) != attempt {
			t.Fatal("new client contacted or wrong task state")
		}
	}
	if len(n.ListFetchChallenges()) != 0 {
		t.Fatal("verified search still pending")
	}
	if done, err := (<-ready).Resume(); err != nil || !done.Updated {
		t.Fatal("missing update", err)
	}
	if err := n.UndoFetchBatch(t.Context(), "batch"); err != nil {
		t.Fatal(err)
	}
	if item, err := n.Store().GetWork(t.Context(), work.MediaID); err != nil || item.Title != "" {
		t.Fatal("lost original batch", err)
	}
}

// TestMobileSiteCheck closes the private surface first and never retries on Back, background or lock.
func TestMobileSiteCheck(t *testing.T) {
	for _, action := range []string{"back", "background", "lock"} {
		t.Run(action, func(t *testing.T) {
			a := New(nil, "", t.TempDir())
			defer a.Stop()
			ms := a.ensureMobile()
			ms.tab = mobTabOnline
			st := a.getManageState()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			v := &verificationWindow{mobile: &mediagui.SiteVerification{}, cancel: cancel, done: func([]mygo.Cookie, error) { t.Fatal("cancelled verification retried") }}
			st.verification = v
			switch action {
			case "back":
				if !a.back() || ms.tab != mobTabOnline {
					t.Fatal("Back changed the interrupted route")
				}
			case "background":
				a.onMobileBackground()
			case "lock":
				a.enterLock()
			}
			a.finishMobileCheck(v, nil)
			if ctx.Err() == nil || st.verification != nil {
				t.Fatal("pending site authorization survived cancellation")
			}
		})
	}
}

// verifyProvider simulates an original request, one failed retry and a final usable response.
type verifyProvider struct {
	fetch.LocalSidecarProvider
	calls atomic.Int32
}

// ID selects the synthetic JSON provider slot on the test node.
func (*verifyProvider) ID() string { return "custom" }

// Lookup returns a bounded challenge without contacting the test host.
func (p *verifyProvider) Lookup(_ context.Context, q fetch.LookupQuery) (fetch.Candidate, error) {
	if p.calls.Add(1) < 3 {
		return fetch.Candidate{}, &fetch.ChallengeError{SiteID: "custom", URL: "https://catalog.invalid/work", Status: 403, IsChallenge: true}
	}
	return fetch.Candidate{ProviderID: "custom", ExternalID: q.Code, Studio: "Test fixture"}, nil
}

// TestVerifyOriginalWork retries an outstanding task from the native UI, retaining it on failure.
func TestVerifyOriginalWork(t *testing.T) {
	for _, width := range []float32{1024, 390} {
		t.Run(fmt.Sprint(width), func(t *testing.T) { verifyOriginalWork(t, width) })
	}
}

// verifyOriginalWork moves from a blocked Sources panel back to the affected work.
func verifyOriginalWork(t *testing.T, width float32) {
	a, n, drain := testAppWithDispatch(t, true, true)
	lib := a.libraries[0]
	work, _, _, err := n.RegisterWork(t.Context(), core.RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "SYN-801", RelPath: "SYN-801.mp4", RootPath: lib.Roots[0]})
	if err != nil {
		t.Fatal(err)
	}
	p := &verifyProvider{}
	n.FetchEngine().Register(p)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := n.RunFetchWorkWithOptions(ctx, lib.LibraryID, work.MediaID, fetch.FetchOptions{OnlyProviderID: p.ID(), Mode: fetch.ModeFillMissing})
		done <- err
	}()
	deadline := time.After(5 * time.Second)
	for len(n.ListWorkFetchChallenges(work.MediaID)) == 0 {
		select {
		case err := <-done:
			t.Fatalf("unexpected completion %v", err)
		case <-deadline:
			t.Fatal("no challenge")
		case <-time.After(time.Millisecond * 10):
		}
	}
	a.page = pageSources
	drain()
	view := a.view
	if width == 390 {
		a.ensureMobile().tab = mobTabSources
		view = a.MobileView
	}
	w := ui.NewTester(view, width, 844)
	defer w.Close()
	w.Frame()
	mustClick(t, w, L.SourcesVerifyResume())
	drain()
	w.Frame()
	if p.calls.Load() != 2 || len(n.ListWorkFetchChallenges(work.MediaID)) != 1 {
		t.Fatal("lost retry after second challenge")
	}
	detail, err := n.GetWorkDetail(ctx, work.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	a.workDetail = &detail
	a.selectedWork = work.MediaID
	a.page = pageWorkDetail
	if width == 390 {
		a.ensureMobile().tab = mobTabLibrary
		a.ensureMobile().detailOpen = true
	}
	a.changed()
	w.Frame()
	w.Frame()
	shoot(t, w, fmt.Sprint("verify-work-", width))
	mustClick(t, w, L.SourcesVerifyResume())
	drain()
	w.Frame()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline:
		t.Fatal("retry did not finish")
	}
	drain()
	w.Frame()
	detail, err = n.GetWorkDetail(ctx, work.MediaID)
	if err != nil || detail.Relations.StudioName != "Test fixture" || p.calls.Load() != 3 || len(n.ListFetchChallenges()) != 0 {
		t.Fatalf("recheck lost data: %v", err)
	}
}

// TestVerifyBatchSelection ensures a same-library selection retains one task and one retry queue.
func TestVerifyBatchSelection(t *testing.T) {
	a, n, drain := testAppWithDispatch(t, true, true)
	if len(a.catalogPage.Items) < 2 {
		t.Fatal("missing fixture works")
	}
	p := &verifyProvider{}
	n.FetchEngine().Register(p)
	if err := n.Store().UpdateFetchProvider(t.Context(), p.ID(), true, 50, "ready", 0, ""); err != nil {
		t.Fatal(err)
	}
	a.page = pageLibrary
	a.librarySelected = map[identity.MediaID]bool{a.catalogPage.Items[0].MediaID: true, a.catalogPage.Items[1].MediaID: true}
	var worker func()
	async := a.async
	a.async = func(fn func()) { worker = fn }
	a.runBulkFetch()
	a.async = async
	done := make(chan struct{})
	go func() { defer close(done); worker() }()
	deadline := time.After(5 * time.Second)
	for {
		ch := n.ListFetchChallenges()
		if len(ch) == 1 && ch[0].AffectedWorks == 2 && len(ch[0].TaskIDs) == 1 {
			break
		}
		select {
		case <-done:
			t.Fatal("selection did not wait")
		case <-deadline:
			t.Fatalf("selection was split: %d prompts", len(ch))
		case <-time.After(10 * time.Millisecond):
		}
	}
	drain()
	w := ui.NewTester(a.view, 1440, 900)
	defer w.Close()
	w.Frame()
	mustClick(t, w, L.SourcesVerifyBtn())
	w.Frame()
	w.Frame()
	mustClick(t, w, L.SourcesVerifySkip())
	drain()
	w.Frame()
	select {
	case <-done:
	case <-deadline:
		t.Fatal("batch did not finish after skip")
	}
	drain()
	w.Frame()
}

// TestVerifyOriginAndCookieScope guards manual authorization against credential disclosure.
func TestVerifyOriginAndCookieScope(t *testing.T) {
	sp, ok := fetch.SiteSpecByID("javten")
	if !ok {
		t.Fatal("missing site")
	}
	for _, raw := range []string{"https://user@javten.com/", "https://javten.com:444/", "http://javten.com/", "https://other.javten.com/", "https://javten.com.invalid/"} {
		if verificationURL(sp, raw) != "" {
			t.Errorf("accepted %s", raw)
		}
	}
	now := time.Unix(300, 0)
	got := retryCookies([]mygo.Cookie{
		{Name: "a", Value: "one", Domain: ".javten.com", Path: "/"},
		{Name: "b", Value: "two", Domain: "example.invalid", Path: "/"},
		{Name: "c", Value: "three", Domain: "javten.com", Path: "/account"},
		{Name: "d", Value: "four", Domain: "javten.com", Expires: now},
		{Name: "e", Value: "five\r\n", Domain: "javten.com"},
	}, "javten.com", now)
	if got != "a=one" {
		t.Fatal("cookie filtering failed")
	}
}

// TestVerifyLibraryScope retains the user's independent source selection across scope changes.
func TestVerifyLibraryScope(t *testing.T) {
	a, n := newTestApp(t, true)
	lid := a.libraries[0].LibraryID
	if err := n.ReplaceLibraryFetchProviders(t.Context(), lid, []storage.LibraryFetchProvider{{LibraryID: lid, ProviderID: "general", Enabled: true, Priority: 15}}); err != nil {
		t.Fatal(err)
	}
	a.page = pageSources
	w := ui.NewTester(a.view, 1280, 900)
	defer w.Close()
	w.Frame()
	mustClick(t, w, L.VerifyFlowSettings())
	w.Frame()
	mustClick(t, w, L.SourcesScopeCustom())
	w.Frame()
	w.Frame()
	rows, err := n.ListLibraryFetchProviders(t.Context(), lid)
	if err != nil || len(rows) != 1 || rows[0].ProviderID != "general" || !rows[0].Enabled || rows[0].Priority != 15 {
		t.Fatal("switching scope overwrote the saved library selection")
	}
}

// TestSitePreferences checks restart, domain reset and explicit disabling without network requests.
func TestSitePreferences(t *testing.T) {
	dir := t.TempDir()
	a := New(nil, "", dir)
	a.saveSite(webmedia.MissAV, "films.example.com", true)
	a.setSiteEnabled(webmedia.Mag18, false)
	a.Stop()
	b := New(nil, "", dir)
	defer b.Stop()
	c := b.siteClient()
	if c.Name(webmedia.MissAV) != "films.example.com" || !c.Enabled(webmedia.MissAV) || c.Enabled(webmedia.Mag18) || !c.Enabled(webmedia.Jable) {
		t.Fatal("source choices lost on restart")
	}
	b.saveSite(webmedia.MissAV, webmedia.Name(webmedia.MissAV), true)
	b.leaveOnline(true)
	if b.siteClient().Name(webmedia.MissAV) != webmedia.Name(webmedia.MissAV) || b.siteClient().Enabled(webmedia.Mag18) {
		t.Fatal("reset changed another source")
	}
}

// TestVerifySourcePurposes exercises persistent independent switches through both native shells.
func TestVerifySourcePurposes(t *testing.T) {
	for _, size := range [][2]float32{{1440, 900}, {1024, 768}, {390, 844}, {900, 720}} {
		t.Run(fmt.Sprint(size[0]), func(t *testing.T) {
			a, node := newTestApp(t, true)
			a.page = pageSources
			node.FetchEngine().RecordChallenge("javten", "https://javten.com/search?kw=7654321")
			node.FetchEngine().RecordChallenge("javten", "https://javten.com/search?kw=7654322")
			view := a.view
			if size[0] <= 900 {
				a.ensureMobile().tab = mobTabSources
				view = a.MobileView
			}
			w := ui.NewTester(view, size[0], size[1])
			defer w.Close()
			w.Frame()
			w.Frame()
			shoot(t, w, fmt.Sprint("verify-", size[0]))
			click := func(label string) { t.Helper(); mustClick(t, w, label); w.Frame(); w.Frame() }
			click(L.VerifyFlowOnline())
			shoot(t, w, fmt.Sprint("domains-", size[0]))
			click(siteLabel(webmedia.Jable))
			if a.siteClient().Enabled(webmedia.Jable) || !a.siteClient().Enabled(webmedia.Mag18) {
				t.Fatal("wrong browsing permission")
			}
			click(L.VerifyFlowDownloads())
			click(siteLabel(webmedia.Mag18))
			if a.siteClient().Enabled(webmedia.Mag18) || !a.siteClient().Enabled(webmedia.MissAV) {
				t.Fatal("wrong resource permission")
			}
			click(L.VerifyFlowMetadata())
			if len(node.ListFetchChallenges()) != 1 {
				t.Fatal("changing purposes changed the challenge")
			}
			click(L.SourcesVerifySkip())
			if len(node.ListFetchChallenges()) != 0 {
				t.Fatal("skip did not clear pending site")
			}
			click(L.VerifyFlowSettings())
			shoot(t, w, fmt.Sprint("verify-settings-", size[0]))
		})
	}
}
