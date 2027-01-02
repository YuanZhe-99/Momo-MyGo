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
	v := &verificationWindow{challenge: n.ListFetchChallenges()[0]}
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

// TestVerificationRetry keeps the current private view available after a failed
// load and resumes the same request only after the user tries again.
func TestVerificationRetry(t *testing.T) {
	a, n := newTestApp(t, true)
	spec, _ := fetch.SiteSpecByID("dmm")
	n.FetchEngine().RecordChallenge(spec.ID, spec.ProbeURL)
	ch := n.ListFetchChallenges()[0]
	v := &verificationWindow{challenge: ch}
	a.getManageState().verification = v
	calls := 0
	a.recheckInWindow(v, ch, func(ctx context.Context, target string, limit int64) (string, int, error) {
		calls++
		if target != spec.ProbeURL {
			t.Fatal("unexpected destination")
		}
		switch calls {
		case 1:
			return "", 0, webmedia.ErrNetwork
		case 2:
			return "", 0, webmedia.ErrVerification
		case 3:
			return "<title>年齢認証 - FANZA</title>", 200, nil
		default:
			return "<h1>Fixture</h1>", 200, nil
		}
	})
	for want := 1; want <= 3; want++ {
		if calls != want || a.getManageState().verification != v || v.recheck == nil || len(n.ListFetchChallenges()) != 1 {
			t.Fatal("interrupted check lost its session or retried without user action", want)
		}
		v.recheck()
	}
	if calls != 4 || len(n.ListFetchChallenges()) != 0 || a.getManageState().verification != nil || n.ListFetchSiteStatuses()[spec.ID].LastLookup == "matched" {
		t.Fatal("connection check reported an item match or remained pending")
	}
}

// TestVerificationActions exercises the native toolbar across a second check,
// dismissal, reopening and release of the waiting lookup on desktop and phone.
func TestVerificationActions(t *testing.T) {
	for _, size := range []struct {
		width  float32
		lang   string
		mobile bool
	}{{840, "zh-Hans", false}, {390, "en", true}, {360, "ja", true}, {320, "zh-Hant", true}} {
		t.Run(size.lang, func(t *testing.T) {
			a, n := newTestApp(t, true)
			if size.mobile {
				a.ensureMobile()
			}
			p := &providers.StructuredHTMLProvider{ProviderID: "dmm", URLTemplate: "https://www.dmm.co.jp/items/%s", Client: &http.Client{Transport: &blockedCatalog{}}}
			n.FetchEngine().Register(&fetch.ChainProvider{ProviderID: "general", Ver: "fixture", Members: []fetch.Provider{p}})
			work, err := n.Store().UpsertWork(t.Context(), storage.WorkMetadataUpdate{MediaID: identity.NewLocalMediaID(), Namespace: identity.NamespaceStandard, Code: "TEST-903"})
			if err != nil {
				t.Fatal(err)
			}
			ready := make(chan *fetch.Continuation, 1)
			res, err := n.FetchEngine().StartWork(t.Context(), work.MediaID, fetch.FetchOptions{OnlyProviderID: "general"}, "job", ready)
			if err != nil || res.Waiting == nil {
				t.Fatal("no waiting task", err)
			}
			defer res.Waiting.Cancel()
			text := L.In(size.lang)
			calls := 0
			for pass := range 2 {
				ch := n.ListFetchChallenges()[0]
				v := &verificationWindow{label: "DMM / FANZA", challenge: ch}
				v.status.Set(text.VerifyFlowAccount())
				v.recheck = func() {
					a.recheckInWindow(v, ch, func(ctx context.Context, target string, limit int64) (string, int, error) {
						calls++
						if target != "https://www.dmm.co.jp/items/TEST-903" {
							t.Fatal("wrong request")
						}
						return "", 0, webmedia.ErrVerification
					})
				}
				a.getManageState().verification = v
				w := ui.NewTester(func() { a.verificationBar(v) }, size.width, 600)
				w.SetLocale(size.lang)
				w.Frame()
				w.Frame()
				if pass == 0 {
					shoot(t, w, "verification-actions-"+size.lang)
					confirm := text.VerifyFlowReturn()
					if size.mobile {
						confirm = text.SourcesVerifyResume()
					}
					mustClick(t, w, confirm)
					w.Frame()
					w.Frame()
					if calls != 1 || len(ready) != 0 {
						t.Fatal("repeated verification consumed the task")
					}
					mustClick(t, w, text.VerifyFlowDismiss())
					if len(n.ListFetchChallenges()) != 1 || len(ready) != 0 {
						t.Fatal("dismissal consumed the task")
					}
				} else {
					mustClick(t, w, text.VerifyFlowSkipContinue())
					if len(ready) != 1 || calls != 1 || len(n.ListFetchChallenges()) != 0 {
						t.Fatal("skip did not release the waiting task")
					}
				}
				w.Frame()
				w.Frame()
				w.SetLocale("")
				w.Close()
			}
		})
	}
}

// TestVerifiedSiteAcrossWorks covers separate manual tasks, a renewed gate,
// App Lock, credential changes, source revocation and leaving the mobile app.
func TestVerifiedSiteAcrossWorks(t *testing.T) {
	a, n := newTestApp(t, true)
	spec, _ := fetch.SiteSpecByID("avbase")
	p := &providers.StructuredHTMLProvider{ProviderID: spec.ID, URLTemplate: spec.ProbeURL + "works/%s", Client: &http.Client{Transport: &blockedCatalog{}}}
	n.FetchEngine().Register(&fetch.ChainProvider{ProviderID: "general", Ver: "fixture", Members: []fetch.Provider{p}})
	st := a.getManageState()
	var current string
	var prompts, reads int
	var renewed bool
	st.openCheck = func(ch fetch.PendingChallenge, sp fetch.SiteSpec) {
		prompts++
		_, rev := n.WebsiteLogins().Load("fetch:"+sp.ID, "www.avbase.net")
		v := &verificationWindow{challenge: ch, site: "fetch:" + sp.ID, revision: rev, host: "www.avbase.net", domains: verificationDomains(sp), readCookies: func() ([]mygo.Cookie, error) {
			return []mygo.Cookie{{Name: "session", Value: "synthetic", Domain: ".avbase.net", HTTPOnly: true}}, nil
		}}
		v.recheck = func() {
			a.recheckInWindow(v, v.challenge, func(_ context.Context, target string, _ int64) (string, int, error) {
				reads++
				if target != spec.ProbeURL+"works/"+current {
					t.Fatal("session reused another work's request")
				}
				if renewed {
					return "", 0, webmedia.ErrVerification
				}
				return "<h1>" + current + " Fixture</h1>", 200, nil
			})
		}
		st.verification = v
	}
	for i := range 7 {
		current = fmt.Sprintf("TEST-%d", 911+i)
		item, err := n.Store().UpsertWork(t.Context(), storage.WorkMetadataUpdate{MediaID: identity.NewLocalMediaID(), Namespace: identity.NamespaceStandard, Code: current})
		if err != nil {
			t.Fatal(err)
		}
		ready := make(chan *fetch.Continuation, 1)
		res, err := n.FetchEngine().StartWork(t.Context(), item.MediaID, fetch.FetchOptions{OnlyProviderID: "general"}, current, ready)
		if err != nil || res.Waiting == nil {
			t.Fatal("missing wait", err)
		}
		defer res.Waiting.Cancel()
		renewed = i == 2
		a.openVerification(n.ListFetchChallenges()[0], spec)
		switch i {
		case 0, 3, 4, 5, 6:
			if st.verification == nil || len(ready) != 0 {
				t.Fatal("new or retired session was authorized", i)
			}
			st.verification.recheck()
		case 1:
			if prompts != 1 || len(ready) != 1 {
				t.Fatal("second work requested redundant manual verification")
			}
		case 2:
			if prompts != 1 || st.verification == nil || len(ready) != 0 || reads != 3 {
				t.Fatal("renewed gate was skipped or retried repeatedly")
			}
			renewed = false
			st.verification.recheck()
		}
		if len(ready) != 1 {
			t.Fatal("no result for work", i)
		}
		if cookies, _ := n.WebsiteLogins().Load("fetch:"+spec.ID, "www.avbase.net"); len(cookies) != 1 || cookies[0].Domain != "www.avbase.net" || !cookies[0].HttpOnly {
			t.Fatal("successful browser lookup did not retain a host-only session")
		}
		if result, err := (<-ready).Resume(); err != nil || !result.Updated {
			t.Fatal("no update", err)
		}
		if saved, err := n.Store().GetWork(t.Context(), item.MediaID); err != nil || !strings.Contains(saved.Title, current) {
			t.Fatal("wrong item matched")
		}
		switch i {
		case 2:
			a.enterLock()
			a.locked = false
		case 3:
			a.forgetVerification(spec.ID)
		case 4:
			a.forgetVerification(spec.GroupID)
		case 5:
			a.ensureMobile()
			a.onMobileBackground()
			a.onMobileForeground()
		}
	}
	if prompts != 5 || reads != 8 {
		t.Fatal("unexpected prompts or reads", prompts, reads)
	}
}

// TestVerificationArrival exercises a manual Fetch notification on an already mounted page.
// A probe alone and an unrelated background lookup must leave the private viewer closed.
func TestVerificationArrival(t *testing.T) {
	for _, width := range []float32{1220, 390} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, n, drain := testAppWithDispatch(t, true, true)
			lib := a.libraries[0]
			item := a.catalogPage.Items[0]
			p := &providers.StructuredHTMLProvider{ProviderID: "avbase", URLTemplate: "https://www.avbase.net/works/%s", Client: &http.Client{Transport: &blockedCatalog{}}}
			n.FetchEngine().Register(&fetch.ChainProvider{ProviderID: "general", Ver: "fixture", Members: []fetch.Provider{p}})
			if err := n.Store().UpdateFetchProvider(t.Context(), "general", true, 20, "ready", 0, ""); err != nil {
				t.Fatal(err)
			}
			d, err := n.GetWorkDetail(t.Context(), item.MediaID)
			if err != nil {
				t.Fatal(err)
			}
			a.workDetail = &d
			a.selectedWork = item.MediaID
			a.page = pageWorkDetail
			view := a.view
			if width == 390 {
				ms := a.ensureMobile()
				ms.tab = mobTabLibrary
				ms.detailOpen = true
				view = a.MobileView
			}
			w := ui.NewTester(view, width, 844)
			defer w.Close()
			frame := func() { drain(); w.Frame(); w.Frame() }
			frame()
			var opened []string
			st := a.getManageState()
			st.openCheck = func(ch fetch.PendingChallenge, sp fetch.SiteSpec) { opened = append(opened, ch.URL) }
			n.FetchEngine().RecordChallenge("javten", "https://javten.com/")
			a.requestNodeChange(core.DataChanged)
			frame()
			if len(opened) != 0 {
				t.Fatal("a connectivity check interrupted the view")
			}
			probe := n.ListFetchChallenges()[0]
			sp, _ := fetch.SiteSpecByID(probe.SiteID)
			a.openVerification(probe, sp)
			if len(opened) != 1 || opened[0] != probe.URL {
				t.Fatal("cannot open a standalone check")
			}
			opened = nil
			// A batch prompt on the same site can be replaced between UI frames.
			st.verifyPending = []fetch.PendingChallenge{{SiteID: "avbase", Generation: "suspended", TaskIDs: []string{"batch"}, AffectedWorks: 1}}
			st.verifyOffered = map[string]bool{"avbase": true}
			st.verifyFailure["avbase"] = L.VerifyFlowFailed()
			var worker func()
			async := a.async
			a.async = func(fn func()) { worker = fn }
			a.runWorkFetch(&d, L.WorkFetchSingle(), fetch.FetchOptions{LibraryID: lib.LibraryID, Mode: fetch.ModeFillMissing, OnlyProviderID: "general"})
			a.async = async
			done := make(chan struct{})
			go func() { defer close(done); worker() }()
			deadline := time.After(6 * time.Second)
			for len(opened) == 0 {
				select {
				case <-deadline:
					t.Fatal("no private window on manual Fetch")
				case <-done:
					t.Fatal("manual request ended before verification")
				case <-time.After(10 * time.Millisecond):
					frame()
				}
			}
			a.requestNodeChange(core.DataChanged)
			frame()
			if len(opened) != 1 || opened[0] != "https://www.avbase.net/works/"+item.Code {
				t.Fatalf("wrong verification scope: %v", opened)
			}
			if !w.HasText(L.SourcesVerifySkip()) {
				t.Fatal("waiting task did not refresh the current view")
			}
			mustClick(t, w, L.VerifyFlowPrivate())
			frame()
			if len(opened) != 2 || opened[1] != opened[0] {
				t.Fatal("failed to reopen the waiting check explicitly")
			}
			shoot(t, w, fmt.Sprint("check-arrival-", width))
			if err := n.SkipFetchChallenge(t.Context(), "avbase"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
			case <-deadline:
				t.Fatal("did not finish after skip")
			}
			frame()
			if w.HasText(L.SourcesVerifySkip()) {
				t.Fatal("stale verification after skip")
			}
		})
	}
}

// TestSourceBatchVerification opens the waiting task once, even if a connection check came first.
func TestSourceBatchVerification(t *testing.T) {
	a, n, drain := testAppWithDispatch(t, true, true)
	a.page = pageSources
	lib := a.libraries[0]
	p := &providers.StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: "https://javdb.com/search?q=%s", Client: &http.Client{Transport: &blockedCatalog{}}}
	n.FetchEngine().Register(&fetch.ChainProvider{ProviderID: "general", Ver: "fixture", Members: []fetch.Provider{p}})
	if err := n.Store().UpdateFetchProvider(t.Context(), "general", true, 20, "ready", 0, ""); err != nil {
		t.Fatal(err)
	}
	n.FetchEngine().RecordChallenge("javdb", "https://javdb.com/")
	var opened []string
	st := a.getManageState()
	st.openCheck = func(ch fetch.PendingChallenge, sp fetch.SiteSpec) { opened = append(opened, ch.SiteID) }
	w := ui.NewTester(a.view, 1220, 850)
	defer w.Close()
	w.Frame()
	mustClick(t, w, L.VerifyFlowPrivate())
	if len(opened) != 1 {
		t.Fatal("missing private action for a probe")
	}
	var worker func()
	async := a.async
	a.async = func(fn func()) { worker = fn }
	a.runSourcesFetch(lib.LibraryID, fetch.ModeFillMissing)
	a.async = async
	done := make(chan struct{})
	go func() { defer close(done); worker() }()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("no private window on library request")
		case <-done:
			t.Fatal("library request ended before verification")
		case <-time.After(10 * time.Millisecond):
			drain()
			w.Frame()
		}
		if ch := n.ListFetchChallenges(); len(opened) > 1 && len(ch) == 1 && ch[0].AffectedWorks == 2 {
			break
		}
	}
	drain()
	w.Frame()
	if len(opened) != 2 {
		t.Fatal("more than one window per site")
	}
	if err := n.SkipFetchChallenge(t.Context(), "javdb"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-deadline:
		t.Fatal("library remained paused")
	}
	drain()
	w.Frame()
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

// TestVerificationWindowSharing guards the OS capture and window ownership
// contract for both metadata and online verification on shared desktops.
func TestVerificationWindowSharing(t *testing.T) {
	main := new(mygo.Window)
	a := &App{window: main}
	options := a.verificationWindowOptions(&verificationWindow{})
	if options.ContentProtection {
		t.Error("verification is excluded from desktop capture")
	}
	if options.Parent != main || options.Modal || options.AlwaysOnTop {
		t.Error("verification must stay above its own main window without blocking it or floating over other apps")
	}
}

// TestVerificationBounds covers secondary displays, clipped owners and small
// remote desktops with reserved space for the taskbar or menu bar.
func TestVerificationBounds(t *testing.T) {
	for _, tc := range []struct {
		name             string
		main, area, want mygo.Rectangle
	}{
		{"left display", mygo.Rectangle{X: -1500, Y: 60, Width: 1200, Height: 900}, mygo.Rectangle{X: -1600, Y: 24, Width: 1600, Height: 1020}, mygo.Rectangle{X: -1320, Y: 130, Width: 840, Height: 760}},
		{"clipped owner", mygo.Rectangle{X: 2520, Y: -120, Width: 1000, Height: 800}, mygo.Rectangle{X: 1920, Y: 32, Width: 1280, Height: 900}, mygo.Rectangle{X: 2360, Y: 32, Width: 840, Height: 760}},
		{"small desktop", mygo.Rectangle{Width: 1024, Height: 768}, mygo.Rectangle{Y: 24, Width: 800, Height: 536}, mygo.Rectangle{Y: 24, Width: 800, Height: 536}},
	} {
		if got := verificationBounds(tc.main, tc.area); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestVerificationNavigation separates an interactive account redirect from permission
// to import cookies or read a document as the result of the original query.
func TestVerificationNavigation(t *testing.T) {
	sp, ok := fetch.SiteSpecByID("dmm")
	if !ok {
		t.Fatal("missing site")
	}
	const account = "https://accounts.dmm.co.jp/"
	if verificationURL(sp, account) != "" {
		t.Fatal("account origin became a metadata target")
	}
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{sp.ProbeURL, true},
		{"https://www.dmm.co.jp/en/age_check/=/", true},
		{account, true},
		{account + "return?state=fixture", true},
		{"https://accounts.dmm.co.jp.invalid/", false},
		{"https://accounts.dmm.co.jp:444/", false},
		{"https://www.dmm.co.jp@accounts.dmm.co.jp/", false},
		{"https://accounts.dmm.co.jp@other.invalid/", false},
		{"http://accounts.dmm.co.jp/", false},
		{"https://accounts.dmm.com/", true},
		{"https://video.dmm.co.jp/", true},
		{"https://dmm.com/", true},
		{"https://WWW.DMM.COM:443/", true},
		{"https://notdmm.co.jp/", false},
		{"https://dmm.com.other.invalid/", false},
		{"https://.dmm.com/", false},
		{"https://unrelated.invalid/", false},
		{"javascript:alert(1)", false},
	} {
		if verificationNavigation("www.dmm.co.jp", verificationDomains(sp), tc.raw) != tc.want {
			t.Errorf("unexpected navigation decision for %s", tc.raw)
		}
	}
	for _, site := range []fetch.SiteSpec{{ID: "dmm", ProbeURL: "https://other.invalid/"}, {ID: "another", ProbeURL: sp.ProbeURL}, {}} {
		if len(verificationDomains(site)) != 0 || verificationNavigation("www.dmm.co.jp", verificationDomains(site), account) {
			t.Error("account permission leaked to another operation")
		}
	}
	other, _ := fetch.SiteSpecByID("javdb")
	if !verificationNavigation("javdb.com", verificationDomains(other), "https://account.javdb.com/continue") || verificationNavigation("javdb.com", verificationDomains(other), account) || verificationNavigation("www.dmm.co.jp", nil, account) {
		t.Fatal("interactive domain permissions crossed source boundaries")
	}
	if retryCookies([]mygo.Cookie{{Name: "a", Value: "1", Domain: "accounts.dmm.co.jp", Path: "/"}}, "www.dmm.co.jp", time.Now()) != "" {
		t.Fatal("account cookie reached metadata transport")
	}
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

// TestVerificationWithoutWebView keeps the user inside Momo when the native
// surface cannot start. A connection probe can still be skipped locally.
func TestVerificationWithoutWebView(t *testing.T) {
	if privateSiteAvailable() {
		t.Skip("requires a tester without a native web view")
	}
	for _, width := range []float32{1240, 390} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, n := newTestApp(t, true)
			mobile := width == 390
			if mobile {
				a.ensureMobile()
			}
			st := a.getManageState()
			st.openExternalFn = func(string) error { t.Fatal("verification opened an external browser"); return nil }
			sp, _ := fetch.SiteSpecByID("javdb")
			n.FetchEngine().RecordChallenge(sp.ID, sp.ProbeURL)
			ch := n.ListFetchChallenges()[0]
			a.openVerification(ch, sp)
			o := a.onlineModel()
			o.channel(webmedia.MissAV, "added", false)
			r := o.top()
			r.err = webmedia.ErrVerification
			w := ui.NewTester(func() {
				ui.Column().Children(func() {
					a.verifyPanel(a.pal(), st, "test", n.ListFetchChallenges())
					a.fetchLoginControls(a.pal(), sp, true, mobile)
					v := onlineView{App: a, o: o, p: a.pal(), mobile: mobile, width: width}
					v.pageFailure(r, r)
				})
			}, width, 844)
			defer w.Close()
			w.Frame()
			for _, item := range w.AccessAll() {
				if item.Role != ui.RoleButton {
					continue
				}
				switch item.Name {
				case L.SourcesVerifySkip(), L.SiteLogin(), L.SiteLoginClear(), L.ActionRetry():
				default:
					t.Fatalf("unexpected action without native verification: %q", item.Name)
				}
			}
			mustClick(t, w, L.SiteLogin())
			w.Frame()
			if len(n.ListFetchChallenges()) != 1 {
				t.Fatal("failed login consumed challenge")
			}
			mustClick(t, w, L.SourcesVerifySkip())
			if len(n.ListFetchChallenges()) != 0 {
				t.Fatal("local skip failed")
			}
		})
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
