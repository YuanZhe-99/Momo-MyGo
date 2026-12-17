package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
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
	// All 8 categories must have real registered adapters, and NO unverified network
	// provider may claim "ready" or run unsolicited outbound traffic by default.
	provs, err := st.ListFetchProviders(ctx)
	if err != nil || len(provs) != 8 {
		t.Fatalf("expected 8 providers, got %d err=%v", len(provs), err)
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
	if _, err := op.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceUncensored, Code: "NOT-VALID"}); !errors.Is(err, ErrNamespaceSkip) {
		t.Fatalf("expected ErrNamespaceSkip for invalid 1pondo code, got %v", err)
	}
	c2, err := op.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceUncensored, Code: "010126-001"})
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
	if _, err := sp.Lookup(ctx, LookupQuery{Namespace: identity.NamespaceStandard, Code: "CHAL-1"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on CAPTCHA/challenge page, got %v", err)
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
	if _, err := doMetadataGET(ctx, NewSafeHTTPClient(5*time.Second), nil, redirSrv.URL+"/loop", nil); err == nil {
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
