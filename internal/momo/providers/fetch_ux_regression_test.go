package providers

import (
	"context"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestFetchErrorClassificationChainIsolationAndTimeout(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	// Seed legacy v0.1.1 bogus waiting_auth on a public group ("general") and
	// "western", plus a real waiting_auth on "custom". NewEngine must clear the
	// first two while leaving "custom" intact.
	if err := st.SeedFetchProviders(ctx, DefaultProviders()); err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "waiting_auth", 0, "fetch: authorization required or rejected")
	_ = st.UpdateFetchProvider(ctx, "western", true, 60, "waiting_auth", 0, "fetch: authorization required or rejected")
	_ = st.UpdateFetchProvider(ctx, "custom", true, 80, "waiting_auth", 0, "401")

	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	provs, _ := st.ListFetchProviders(ctx)
	statusByID := map[string]string{}
	for _, p := range provs {
		statusByID[p.ProviderID] = p.HealthStatus
	}
	if statusByID["general"] != "unverified" || statusByID["western"] != "unverified" {
		t.Fatalf("expected stale waiting_auth cleared, got general=%q western=%q", statusByID["general"], statusByID["western"])
	}
	if statusByID["custom"] != "waiting_auth" {
		t.Fatalf("expected custom waiting_auth preserved, got %q", statusByID["custom"])
	}

	// HTTP 403/451 map to ErrAccessBlocked (never ErrUnauthorized); 401 maps to ErrUnauthorized.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/403":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/451":
			http.Error(w, "geo", http.StatusUnavailableForLegalReasons)
		case "/401":
			http.Error(w, "unauth", http.StatusUnauthorized)
		case "/jsonld":
			_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">{"name":"Logo Demo","brand":{"name":"Kaze","logo":{"url":"https://example.invalid/kaze.png"}}}</script></head></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if _, err := DoMetadataGET(ctx, srv.Client(), nil, srv.URL+"/403", nil); !errors.Is(err, ErrAccessBlocked) || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("403 err = %v, want ErrAccessBlocked (not ErrUnauthorized)", err)
	}
	if _, err := DoMetadataGET(ctx, srv.Client(), nil, srv.URL+"/451", nil); !errors.Is(err, ErrAccessBlocked) || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("451 err = %v, want ErrAccessBlocked (not ErrUnauthorized)", err)
	}
	if _, err := DoMetadataGET(ctx, srv.Client(), nil, srv.URL+"/401", nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("401 err = %v, want ErrUnauthorized", err)
	}

	// JSON-LD brand.logo extracts StudioLogoURL.
	sp := &StructuredHTMLProvider{ProviderID: "official", URLTemplate: srv.URL + "/%s", Client: srv.Client()}
	cand, err := sp.Lookup(ctx, LookupQuery{Code: "jsonld"})
	if err != nil || cand.StudioLogoURL != "https://example.invalid/kaze.png" {
		t.Fatalf("StudioLogoURL = %q err=%v", cand.StudioLogoURL, err)
	}

	// ChainProvider: a single blocked or unconfigured sibling does not poison a
	// group when another sibling cleanly returned ErrNotFound.
	chMixed := &ChainProvider{
		ProviderID: "general",
		OnMember:   eng.RecordSiteOutcome,
		Members: []Provider{
			&countingProvider{id: "r18dev", err: ErrNotFound},
			&countingProvider{id: "dmm", err: ErrAccessBlocked},
			&countingProvider{id: "instagram", err: ErrMissingCredential},
		},
	}
	if _, err := chMixed.Lookup(ctx, LookupQuery{Code: "MISS-1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chMixed err = %v, want ErrNotFound", err)
	}
	sites := eng.SiteStatuses()
	if sites["r18dev"].Status != "ready" || sites["dmm"].Status != "blocked" || sites["instagram"].Status != "not_configured" {
		t.Fatalf("unexpected site statuses: %+v", sites)
	}

	// When all members are blocked, group HealthStatus becomes "blocked" (not "waiting_auth").
	eng.Register(&ChainProvider{
		ProviderID: "official",
		Members: []Provider{
			&countingProvider{id: "prestige", err: ErrAccessBlocked},
			&countingProvider{id: "faleno", err: ErrAccessBlocked},
		},
	})
	_ = st.UpdateFetchProvider(ctx, "official", true, 10, "unverified", 0, "")
	// Per-request timeout on provider 1 must NOT abort provider 2 when caller ctx is alive.
	eng.Register(&countingProvider{id: "general", err: context.DeadlineExceeded})
	pAfter := &countingProvider{id: "category", cand: Candidate{ProviderID: "category", Title: "After Timeout"}}
	eng.Register(pAfter)
	_ = st.UpdateFetchProvider(ctx, "category", true, 30, "unverified", 0, "")
	_ = st.UpdateFetchProvider(ctx, "western", false, 60, "disabled", 0, "")
	_ = st.UpdateFetchProvider(ctx, "custom", false, 80, "disabled", 0, "")

	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ISO-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "ISO-001", Source: storage.SourceFetch})
	upd, _, _, err := eng.FetchWorkWithOptions(ctx, mid, FetchOptions{Mode: ModeFillMissing})
	if err != nil || !upd || pAfter.calls != 1 {
		t.Fatalf("FetchWorkWithOptions after timeout = upd=%v calls=%d err=%v", upd, pAfter.calls, err)
	}
	provs, _ = st.ListFetchProviders(ctx)
	for _, p := range provs {
		if p.ProviderID == "official" && p.HealthStatus != "blocked" {
			t.Fatalf("official HealthStatus = %q, want blocked", p.HealthStatus)
		}
	}
}

func TestCheckProvidersSkipsDisabledAndProbesEnabled(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	eng.SetHTTPClient(srv.Client())
	// Enable only custom pointing at httptest (all other network groups remain disabled).
	_ = st.SetFetchProviderEndpoint(ctx, "custom", srv.URL+"/ok")
	eng.SetEndpoint("custom", srv.URL+"/ok")
	_ = st.UpdateFetchProvider(ctx, "custom", true, 80, "unverified", 0, "")

	results, err := eng.CheckProviders(ctx, "")
	if err != nil {
		t.Fatalf("CheckProviders: %v", err)
	}
	byID := map[string]ProviderCheckResult{}
	for _, r := range results {
		byID[r.ProviderID] = r
	}
	if byID["local"].Status != "ready" || byID["custom"].Status != "ready" {
		t.Fatalf("unexpected probe results: local=%+v custom=%+v", byID["local"], byID["custom"])
	}
	if byID["official"].Enabled || byID["official"].Status != "disabled" {
		t.Fatalf("disabled official should stay disabled, got %+v", byID["official"])
	}
	if hits.Load() != 1 {
		t.Fatalf("expected exactly 1 probe hit for custom, got %d", hits.Load())
	}

	// Verify aggregation prefers ready when at least one site responds.
	if s, _ := AggregateSiteStatuses([]SiteStatus{{Status: "blocked"}, {Status: "ready", LatencyMs: 42}}); s != "ready" {
		t.Fatalf("AggregateSiteStatuses = %q, want ready", s)
	}
	if s, _ := AggregateSiteStatuses([]SiteStatus{{Status: "blocked"}, {Status: "not_configured"}}); s != "blocked" {
		t.Fatalf("AggregateSiteStatuses = %q, want blocked", s)
	}
	if s, _ := AggregateSiteStatuses([]SiteStatus{{Status: "not_configured"}}); s != "waiting_auth" {
		t.Fatalf("AggregateSiteStatuses = %q, want waiting_auth", s)
	}
}

// TestWebsiteProbeGate distinguishes a blocked HEAD request from an interactive HTML response.
func TestWebsiteProbeGate(t *testing.T) {
	ctx := t.Context()
	store, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	eng, err := NewEngine(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable, http.StatusOK} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(status)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`<form id="challenge-form"></form>`))
			}
		}))
		sp := SiteSpec{ID: "avbase", AuthMode: SiteAuthNone, ProbeURL: srv.URL}
		st := probeSite(eng, ctx, srv.Client(), sp)
		srv.Close()
		if !st.NeedsVerify || st.Status != "blocked" {
			t.Errorf("%d failed to detect HTML verification: %#v", status, st)
		}
	}
	// A successful HTTP response can still be a confirmation page. It must
	// never be accepted as a product title or cached as a missing item.
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/en/age_check/=/" {
			http.Redirect(w, r, "/en/age_check/=/", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`<html><title>年齢認証 - FANZA</title><body><div>Age verification</div></body></html>`))
	}))
	defer gate.Close()
	sp := SiteSpec{ID: "dmm", AuthMode: SiteAuthOptionalCookie, ProbeURL: gate.URL + "/top/"}
	if st := probeSite(eng, ctx, gate.Client(), sp); !st.NeedsVerify || st.ChallengeURL != sp.ProbeURL {
		t.Error("confirmation page looked healthy")
	}
	p := StructuredHTMLProvider{ProviderID: "dmm", URLTemplate: gate.URL + "/items/%s", Client: gate.Client()}
	_, err = p.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "TEST-811"})
	var challenge *ChallengeError
	if !errors.As(err, &challenge) || !challenge.IsChallenge || challenge.URL != gate.URL+"/items/TEST-811" {
		t.Fatal("confirmation lost original detail target", err)
	}
}

func TestFetchSpeedProfilesAndChallengeLifecycle(t *testing.T) {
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

	// Speed profile normalization & limiter gap updates.
	for _, tc := range []struct {
		in      string
		want    string
		wantGap time.Duration
		wantCon int
	}{
		{"gentle", SpeedGentle, 1500 * time.Millisecond, 1},
		{"balanced", SpeedBalanced, 750 * time.Millisecond, 2},
		{"fast", SpeedFast, 350 * time.Millisecond, 4},
		{"unknown", SpeedBalanced, 750 * time.Millisecond, 2},
	} {
		eng.SetSpeedProfile(tc.in)
		if eng.SpeedProfile() != tc.want || eng.Concurrency() != tc.wantCon || eng.MinGap() != tc.wantGap {
			t.Fatalf("SetSpeedProfile(%q): profile=%q con=%d gap=%v", tc.in, eng.SpeedProfile(), eng.Concurrency(), eng.MinGap())
		}
	}

	// HTTP 403 Cf-Mitigated and 200 CAPTCHA pages emit *ChallengeError{IsChallenge: true}.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cf":
			w.Header().Set("Cf-Mitigated", "challenge")
			http.Error(w, "Just a moment...", http.StatusForbidden)
		case "/captcha":
			_, _ = w.Write([]byte(`<html><body>Please verify you are a human <div class="cf-turnstile"></div></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	_, err = DoMetadataGET(ctx, srv.Client(), nil, srv.URL+"/cf", nil)
	var ce *ChallengeError
	if !errors.Is(err, ErrAccessBlocked) || !errors.As(err, &ce) || !ce.IsChallenge {
		t.Fatalf("cf challenge err = %v, want *ChallengeError{IsChallenge:true}", err)
	}
	sp := &StructuredHTMLProvider{ProviderID: "javdb", URLTemplate: srv.URL + "/%s", Client: srv.Client()}
	_, err = sp.Lookup(ctx, LookupQuery{Code: "captcha"})
	if !errors.As(err, &ce) || !ce.IsChallenge || ce.SiteID != "javdb" {
		t.Fatalf("captcha html err = %v, want javdb ChallengeError", err)
	}

	// ChainProvider records challenge and skips the challenged member on the next call.
	chalProv := &countingProvider{id: "javbus", err: &ChallengeError{SiteID: "javbus", URL: srv.URL + "/cf", Status: 403, IsChallenge: true}}
	okProv := &countingProvider{id: "r18dev", cand: Candidate{ProviderID: "r18dev", Title: "Healthy Sibling"}}
	chain := &ChainProvider{
		ProviderID: "general",
		OnMember:   eng.RecordSiteOutcome,
		ShouldSkip: eng.ShouldSkipSite,
		Members:    []Provider{chalProv, okProv},
	}
	if cand, err := chain.Lookup(ctx, LookupQuery{Code: "ABC-001"}); err != nil || cand.Title != "Healthy Sibling" {
		t.Fatalf("first lookup = %+v err=%v", cand, err)
	}
	if len(eng.PendingChallenges()) != 1 || eng.PendingChallenges()[0].SiteID != "javbus" {
		t.Fatalf("expected javbus pending challenge, got %+v", eng.PendingChallenges())
	}
	if _, err := chain.Lookup(ctx, LookupQuery{Code: "ABC-002"}); err != nil {
		t.Fatalf("second lookup err = %v", err)
	}
	if chalProv.calls != 1 {
		t.Fatalf("challenged provider should be skipped on second lookup, calls=%d", chalProv.calls)
	}

	// SkipChallenge dismisses prompt while keeping site skipped; ClearSkippedSites clears it.
	eng.SkipChallenge("javbus")
	if len(eng.PendingChallenges()) != 0 || !eng.ShouldSkipSite("javbus") {
		t.Fatalf("expected javbus dismissed and still skipped")
	}
	eng.ClearSkippedSites()
	if eng.ShouldSkipSite("javbus") {
		t.Fatal("ClearSkippedSites should lift skip flag")
	}

	// ResolveChallenge clears pending challenge and resets blocked parent group to unverified.
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "blocked", 0, "blocked")
	eng.RecordChallenge("javbus", srv.URL+"/cf")
	eng.ResolveChallenge(ctx, "javbus")
	if len(eng.PendingChallenges()) != 0 || eng.ShouldSkipSite("javbus") {
		t.Fatal("ResolveChallenge should clear challenge and skip")
	}
	provs, _ := st.ListFetchProviders(ctx)
	for _, p := range provs {
		if p.ProviderID == "general" && p.HealthStatus != "unverified" {
			t.Fatalf("general HealthStatus = %q, want unverified", p.HealthStatus)
		}
	}

	// Optional-cookie site returning 401 without a credential maps to blocked (not waiting_auth).
	eng.RecordSiteOutcome("dmm", 12, ErrUnauthorized)
	if eng.SiteStatuses()["dmm"].Status != "blocked" {
		t.Fatalf("dmm 401 without cookie = %q, want blocked", eng.SiteStatuses()["dmm"].Status)
	}

	// CurrentFieldMap includes translated_title and tags.
	cfm := CurrentFieldMap(
		identity.Work{Title: "T", TranslatedTitle: "TT"},
		storage.WorkRelations{Tags: []storage.EntitySummary{{Name: "TagA"}, {Name: "TagB"}}},
	)
	if cfm["translated_title"] != "TT" || cfm["tags"] != "TagA, TagB" {
		t.Fatalf("CurrentFieldMap missing fields: %+v", cfm)
	}
}
