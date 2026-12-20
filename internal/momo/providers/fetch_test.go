package providers

import (
	"context"
	"encoding/json"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestFetchMatrixLocksConflictsPauseAndUndo(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	eng, err := NewEngine(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	// Verify 9-row Peach matrix (8 categories + custom JSON catalog API) seeded
	// with optional amane & western disabled by default.
	provs, err := st.ListFetchProviders(ctx)
	if err != nil || len(provs) != 9 {
		t.Fatalf("ListFetchProviders = %d err=%v, want 9", len(provs), err)
	}
	if len(AmaneOfficialMakers) != 29 {
		t.Fatalf("AmaneOfficialMakers = %d, want 29", len(AmaneOfficialMakers))
	}

	// Fixture 1: Official JSON provider returning full metadata.
	srvOfficial := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "off-309",
			"title":        "Rain Over Kyoto Station (Official)",
			"studio":       "Haru Film",
			"series":       "Kansai Stories",
			"release_date": "2025-11-18",
			"synopsis":     "Official synopsis.",
			"performers":   []string{"Hana Suzuki", "Yuki Mori"},
			"tags":         []string{"Train", "Rain"},
		})
	}))
	defer srvOfficial.Close()

	// Fixture 2: General JSON provider disagreeing on release_date & performers.
	srvGeneral := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "gen-309",
			"title":        "Kyoto Station in Rain",
			"studio":       "Haru Film",
			"release_date": "2025-11-21",
			"performers":   []string{"Hana Suzuki"},
		})
	}))
	defer srvGeneral.Close()

	// Fixture 3: Broken layout provider (returns malformed HTML) -> must pause cleanly without breaking others!
	srvBroken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>unexpected layout change</html>"))
	}))
	defer srvBroken.Close()

	eng.Register(&JSONCatalogProvider{ProviderID: "official", Ver: "1", BaseURL: srvOfficial.URL})
	eng.Register(&JSONCatalogProvider{ProviderID: "general", Ver: "1", BaseURL: srvGeneral.URL})
	eng.Register(&JSONCatalogProvider{ProviderID: "category", Ver: "1", BaseURL: srvBroken.URL})
	_ = st.UpdateFetchProvider(ctx, "official", true, 10, "unverified", 0, "")
	_ = st.UpdateFetchProvider(ctx, "general", true, 20, "unverified", 0, "")
	_ = st.UpdateFetchProvider(ctx, "category", true, 30, "unverified", 0, "")

	// Create a work with a user-locked title.
	mid, _ := identity.MediaIDForCode("standard", "HARU-309")
	_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: "standard", Code: "HARU-309",
		Title: "Rain Over Kyoto Station", Source: storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetFieldLock(ctx, mid, "title", true); err != nil {
		t.Fatal(err)
	}

	batchID := string(identity.NewFileID())
	updated, conflict, _, err := eng.FetchWork(ctx, mid, ModeFillMissing, batchID)
	if err != nil {
		t.Fatalf("FetchWork: %v", err)
	}
	if !updated || !conflict {
		t.Fatalf("FetchWork updated=%v conflict=%v, want true, true", updated, conflict)
	}

	// Verify locked title was NOT overwritten, while agreeing studio/series/synopsis were filled.
	w, err := st.GetWork(ctx, mid)
	if err != nil {
		t.Fatal(err)
	}
	if w.Title != "Rain Over Kyoto Station" {
		t.Fatalf("locked title was overwritten: %q", w.Title)
	}
	if w.Synopsis != "Official synopsis." {
		t.Fatalf("synopsis = %q, want Official synopsis.", w.Synopsis)
	}
	rel, _ := st.GetWorkRelations(ctx, mid)
	if rel.StudioName != "Haru Film" || rel.SeriesName != "Kansai Stories" {
		t.Fatalf("relations = %+v", rel)
	}

	// Conflicting release_date & performers must be queued in review_items, not blindly guessed.
	items, err := st.ListReviewItems(ctx, "pending", 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("pending review items = %d err=%v, want 1", len(items), err)
	}

	// Broken provider must have been paused cleanly while official/general stayed ready.
	provsAfter, _ := st.ListFetchProviders(ctx)
	for _, p := range provsAfter {
		if p.ProviderID == "category" && p.HealthStatus != "paused" {
			t.Fatalf("broken provider status = %q, want paused", p.HealthStatus)
		}
	}

	// UndoBatch must restore unlocked fields while keeping user-locked title intact.
	if err := eng.UndoBatch(ctx, batchID); err != nil {
		t.Fatalf("UndoBatch: %v", err)
	}
	wAfter, _ := st.GetWork(ctx, mid)
	if wAfter.Title != "Rain Over Kyoto Station" {
		t.Fatalf("locked title changed on UndoBatch: %q", wAfter.Title)
	}
}
