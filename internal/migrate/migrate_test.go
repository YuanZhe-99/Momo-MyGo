package migrate

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func buildSyntheticPeachDB(t *testing.T, dir string) string {
	t.Helper()
	dbPath := filepath.Join(dir, "peach-test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE asset (
			id TEXT PRIMARY KEY,
			code TEXT,
			catalog_title TEXT,
			maker TEXT,
			series TEXT,
			release_date TEXT,
			description TEXT,
			path TEXT,
			duration REAL,
			rating REAL,
			play_count INTEGER,
			watch_ratio REAL
		);
		CREATE TABLE asset_preference (
			profile_id TEXT,
			asset_id TEXT,
			liked INTEGER
		);
		CREATE TABLE activity_event (
			profile_id TEXT,
			asset_id TEXT,
			position_seconds REAL,
			duration_seconds REAL
		);
		INSERT INTO asset VALUES
			('p-104', 'MOMO-104', 'Summer Harbor Walk', 'Kaze Pictures', 'Harbor', '2026-06-01', 'Peach synopsis.', '/media/lib/MOMO-104.mkv', 7080, 5, 1, 0.5),
			('p-042', 'SORA-042', 'Winter Observatory', 'Sora Studio', '', '2026-01-15', 'Observatory cut.', '/media/lib/SORA-042.mkv', 7200, 4, 1, 0.4),
			('p-lock', 'LOCK-001', 'Peach Overwrite Attempt', 'Lock Studio', '', '2026-03-01', '', '/media/lib/LOCK-001.mp4', 3600, 0, 0, 0),
			('p-unmapped', 'KIRI-091', 'Unmapped Cold Storage', 'Kiri', '', '2025-12-01', '', '/mnt/cold/KIRI-091.mkv', 5400, 0, 0, 0);
		INSERT INTO asset_preference VALUES
			('local-default', 'p-104', 1),
			('local-default', 'p-042', 1);
	`)
	if err != nil {
		t.Fatal(err)
	}
	return dbPath
}

func TestUnifiedMigrationPreviewApplyTimelineGuardAndIdempotency(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := t.TempDir()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}

	// Seed 3 local works: MOMO-104 (118m matching), SORA-042 (134m Director's Cut -> timeline mismatch!), LOCK-001 (title locked).
	addLocal := func(code, title string, durMs int64, relPath string, lockTitle bool) (identity.MediaID, identity.EditionID) {
		full := filepath.Join(root, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("dummy-video"), 0o600); err != nil {
			t.Fatal(err)
		}
		mid, _ := identity.MediaIDForCode("standard", code)
		_, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID: mid, Namespace: "standard", Code: code, Title: title, Source: storage.SourceUser,
		})
		if err != nil {
			t.Fatal(err)
		}
		if lockTitle {
			_ = st.SetFieldLock(ctx, mid, "title", true)
		}
		ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", DurationMs: durMs})
		if err != nil {
			t.Fatal(err)
		}
		_, err = st.AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
			RootPath: root, RelPath: relPath, DurationMs: durMs, Available: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = st.UpsertLocalCatalogEntry(ctx, mid, lib.LibraryID, "standard", code, storage.AvailabilityAvailable, 1)
		return mid, ed.EditionID
	}

	m104, ed104 := addLocal("MOMO-104", "MOMO-104", 7080_000, "MOMO-104.mkv", false)
	m042, ed042 := addLocal("SORA-042", "SORA-042", 8040_000, "SORA-042_DC.mkv", false) // 134m vs Jellyfin 120m!
	mLock, _ := addLocal("LOCK-001", "My Locked Title", 3600_000, "LOCK-001.mp4", true)

	// Build read-only Peach SQLite DB and snapshot its exact bytes before import.
	peachPath := buildSyntheticPeachDB(t, t.TempDir())
	peachBytesBefore, err := os.ReadFile(peachPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build read-only Jellyfin 12.4 paginated server fixture.
	jfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Jellyfin connector must be read-only GET, got %s", r.Method)
		}
		if r.Header.Get("X-Emby-Token") != "secret-jf-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"TotalRecordCount": 2,
			"Items": []map[string]any{
				{
					"Id":           "jf-104",
					"Name":         "MOMO-104",
					"Path":         "/media/lib/MOMO-104.mkv",
					"RunTimeTicks": int64(7080_000) * 10_000, // 118m -> matches local edition!
					"UserData": map[string]any{
						"IsFavorite":            true,
						"Played":                false,
						"PlayCount":             1,
						"PlaybackPositionTicks": int64(4800_000) * 10_000, // 80m
					},
				},
				{
					"Id":           "jf-042",
					"Name":         "SORA-042",
					"Path":         "/media/lib/SORA-042.mkv",
					"RunTimeTicks": int64(7200_000) * 10_000, // 120m -> differs from local 134m DC!
					"UserData": map[string]any{
						"IsFavorite":            true,
						"Played":                false,
						"PlayCount":             1,
						"PlaybackPositionTicks": int64(3600_000) * 10_000, // 60m -> MUST BE HELD!
					},
				},
			},
		})
	}))
	defer jfSrv.Close()

	req := Request{
		TargetLibraryID: lib.LibraryID,
		PeachDBPath:     peachPath,
		PeachProfileID:  "local-default",
		JellyfinURL:     jfSrv.URL,
		JellyfinUserID:  "00000000-0000-0000-0000-000000000001",
		JellyfinToken:   "secret-jf-token",
		ImportMetadata:  true,
		ImportFavorites: true,
		ImportProgress:  true,
	}

	// 1. Preview (read-only Dry Run)
	prev, err := Preview(ctx, st, req)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if prev.PeachCount != 4 || prev.JellyfinCount != 2 || prev.MatchedCount != 3 || prev.ConflictCount != 1 || prev.UnmatchedCount != 1 {
		t.Fatalf("unexpected Preview counts: %+v", prev)
	}

	// 2. Apply once
	_, batch, err := Apply(ctx, st, req)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if batch.MatchedCount != 3 || batch.ConflictCount != 1 {
		t.Fatalf("unexpected batch: %+v", batch)
	}

	// Case A: MOMO-104 merged metadata, favorite, AND matching-edition progress!
	w104, _ := st.GetWork(ctx, m104)
	if w104.Title != "Summer Harbor Walk" {
		t.Fatalf("MOMO-104 title = %q, want Summer Harbor Walk", w104.Title)
	}
	fav104, _ := st.GetFavorite(ctx, m104)
	if !fav104.Favored || fav104.Rating != 5 {
		t.Fatalf("MOMO-104 favorite = %+v, want favored=true rating=5", fav104)
	}
	prog104, _ := st.GetEditionProgress(ctx, ed104)
	if prog104.PositionMs != 4800_000 {
		t.Fatalf("MOMO-104 progress = %d, want 4800000", prog104.PositionMs)
	}

	// Case B: SORA-042 merged metadata & favorite, but HELD progress due to 120m vs 134m mismatch!
	fav042, _ := st.GetFavorite(ctx, m042)
	if !fav042.Favored {
		t.Fatal("SORA-042 favorite should have been merged")
	}
	prog042, _ := st.GetEditionProgress(ctx, ed042)
	if prog042.PositionMs != 0 {
		t.Fatalf("SORA-042 mismatched edition inherited progress %d, want 0!", prog042.PositionMs)
	}
	revs, _ := st.ListReviewItems(ctx, "pending", 10)
	if len(revs) != 1 || revs[0].Kind != "edition_mismatch" {
		t.Fatalf("expected 1 edition_mismatch review item, got %+v", revs)
	}

	// Case C: LOCK-001 locked title was NEVER overwritten!
	wLock, _ := st.GetWork(ctx, mLock)
	if wLock.Title != "My Locked Title" {
		t.Fatalf("locked title was overwritten: %q", wLock.Title)
	}

	// Case D: Repeat Apply is 100% idempotent (zero duplicate works/reviews) & Peach DB untouched.
	if _, _, err := Apply(ctx, st, req); err != nil {
		t.Fatalf("repeat Apply: %v", err)
	}
	revsAfter, _ := st.ListReviewItems(ctx, "pending", 10)
	if len(revsAfter) != 1 {
		t.Fatalf("repeat Apply created duplicate review items: %d", len(revsAfter))
	}
	peachBytesAfter, err := os.ReadFile(peachPath)
	if err != nil || !bytes.Equal(peachBytesBefore, peachBytesAfter) {
		t.Fatal("Peach source SQLite DB was modified during read-only import!")
	}
}
