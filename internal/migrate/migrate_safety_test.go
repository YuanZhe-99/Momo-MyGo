package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func openMigrateTestStore(t *testing.T) (*storage.Store, storage.Library, string) {
	t.Helper()
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Date(2026, 12, 16, 16, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root := t.TempDir()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	return st, lib, root
}

func TestMigrateSafetyUnknownDurationProgressNoRegressRootMappingAndMultiCut(t *testing.T) {
	ctx := context.Background()
	st, lib, root := openMigrateTestStore(t)
	touchLocal := func(rel string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("dummy-video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		"cutA/SORA-042.mkv", "cutB/SORA-042.mkv",
		"u1/UNK-001.mkv", "u2/UNK-001.mkv",
		"folderA/video.mkv", "folderB/video.mkv",
		"REG-001.mkv",
	} {
		touchLocal(rel)
	}

	// 1. Work with 2 local cuts for SORA-042 (7200s and 8040s).
	midSora, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SORA-042")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midSora, Namespace: identity.NamespaceStandard, Code: "SORA-042", Title: "SORA-042", Source: storage.SourceUser,
	})
	edStd, _ := st.AddEdition(ctx, identity.Edition{MediaID: midSora, Label: "Standard", DurationMs: 7200_000})
	edDC, _ := st.AddEdition(ctx, identity.Edition{MediaID: midSora, Label: "DC", DurationMs: 8040_000})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midSora, EditionID: edStd.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "cutA/SORA-042.mkv", DurationMs: 7200_000, Available: true,
	})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midSora, EditionID: edDC.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "cutB/SORA-042.mkv", DurationMs: 8040_000, Available: true,
	})

	// 2. Work with 2 cuts for UNK-001 (unknown duration in Jellyfin -> must hold progress).
	midUnk, _ := identity.MediaIDForCode(identity.NamespaceStandard, "UNK-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midUnk, Namespace: identity.NamespaceStandard, Code: "UNK-001", Title: "UNK-001", Source: storage.SourceUser,
	})
	edU1, _ := st.AddEdition(ctx, identity.Edition{MediaID: midUnk, Label: "Cut 1", DurationMs: 3600_000})
	edU2, _ := st.AddEdition(ctx, identity.Edition{MediaID: midUnk, Label: "Cut 2", DurationMs: 4200_000})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midUnk, EditionID: edU1.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "u1/UNK-001.mkv", DurationMs: 3600_000, Available: true,
	})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midUnk, EditionID: edU2.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "u2/UNK-001.mkv", DurationMs: 4200_000, Available: true,
	})

	// 3. Work with no standard code and duplicate basename across two folders -> matched strictly via RootMappings.
	midMap := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midMap, Namespace: "local", Code: "", Title: "Special Clip", Source: storage.SourceUser,
	})
	edM1, _ := st.AddEdition(ctx, identity.Edition{MediaID: midMap, Label: "A", DurationMs: 1000_000})
	edM2, _ := st.AddEdition(ctx, identity.Edition{MediaID: midMap, Label: "B", DurationMs: 1200_000})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midMap, EditionID: edM1.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "folderA/video.mkv", DurationMs: 1000_000, Available: true,
	})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midMap, EditionID: edM2.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "folderB/video.mkv", DurationMs: 1200_000, Available: true,
	})

	// 4. Work for progress-regression test (import 45s, advance local to 75s, re-import 45s -> stays 75s, 0 extra history/oplog).
	midReg, _ := identity.MediaIDForCode(identity.NamespaceStandard, "REG-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midReg, Namespace: identity.NamespaceStandard, Code: "REG-001", Title: "REG-001", Source: storage.SourceUser,
	})
	edReg, _ := st.AddEdition(ctx, identity.Edition{MediaID: midReg, Label: "Std", DurationMs: 600_000})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: midReg, EditionID: edReg.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "REG-001.mkv", DurationMs: 600_000, Available: true,
	})

	// Build Peach DB with TWO distinct rows sharing SORA-042 (must NOT overwrite each other!).
	peachPath := filepath.Join(t.TempDir(), "peach.db")
	pdb, err := sql.Open("sqlite", peachPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pdb.Exec(`
		CREATE TABLE asset (
			id TEXT PRIMARY KEY, code TEXT, catalog_title TEXT, maker TEXT, series TEXT,
			release_date TEXT, description TEXT, path TEXT, duration REAL, rating REAL,
			play_count INTEGER, watch_ratio REAL
		);
		CREATE TABLE asset_preference (profile_id TEXT, asset_id TEXT, liked INTEGER);
		CREATE TABLE activity_event (profile_id TEXT, asset_id TEXT, position_seconds REAL, duration_seconds REAL);
		INSERT INTO asset VALUES
			('p-sora-std', 'SORA-042', 'Winter Observatory', 'Sora', '', '', '', '/nas/cutA/SORA-042.mkv', 7200, 4, 1, 0),
			('p-sora-dc',  'SORA-042', 'Winter Observatory', 'Sora', '', '', '', '/nas/cutB/SORA-042.mkv', 8040, 5, 1, 0),
			('p-reg',      'REG-001',  'Regress Guard',      'Sora', '', '', '', '/nas/REG-001.mkv', 600, 0, 1, 0);
		INSERT INTO activity_event VALUES
			('def', 'p-sora-std', 1200, 7200),
			('def', 'p-sora-dc',  5400, 8040),
			('def', 'p-reg',      45,   600);
	`)
	_ = pdb.Close()
	if err != nil {
		t.Fatal(err)
	}

	// Build Jellyfin server with unknown-duration UNK-001 and RootMappings target folderB/video.mkv.
	jfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"TotalRecordCount": 2,
			"Items": []map[string]any{
				{
					"Id":           "jf-unk",
					"Name":         "UNK-001",
					"Path":         "/other/unknown-path/UNK-001.mkv",
					"RunTimeTicks": int64(0),
					"UserData": map[string]any{
						"IsFavorite":            false,
						"Played":                false,
						"PlayCount":             1,
						"PlaybackPositionTicks": int64(900_000) * 10_000,
					},
				},
				{
					"Id":           "jf-map-b",
					"Name":         "video",
					"Path":         "/nas/folderB/video.mkv",
					"RunTimeTicks": int64(1200_000) * 10_000,
					"UserData": map[string]any{
						"IsFavorite":            false,
						"Played":                false,
						"PlayCount":             1,
						"PlaybackPositionTicks": int64(300_000) * 10_000,
					},
				},
			},
		})
	}))
	defer jfSrv.Close()

	req := Request{
		TargetLibraryID: lib.LibraryID,
		PeachDBPath:     peachPath,
		PeachProfileID:  "def",
		JellyfinURL:     jfSrv.URL,
		JellyfinUserID:  "00000000000000000000000000000002",
		JellyfinToken:   "tok",
		RootMappings:    map[string]string{"/nas": root},
		ImportMetadata:  true,
		ImportFavorites: true,
		ImportProgress:  true,
	}

	if _, _, err := Apply(ctx, st, req); err != nil {
		t.Fatalf("first Apply: %v", err)
	}

	// Both SORA-042 Peach records must have preserved their independent cuts & progress!
	pStd, _ := st.GetEditionProgress(ctx, edStd.EditionID)
	pDC, _ := st.GetEditionProgress(ctx, edDC.EditionID)
	if pStd.PositionMs != 1200_000 || pDC.PositionMs != 5400_000 {
		t.Fatalf("SORA-042 multi-cut progress mismatch: std=%d dc=%d", pStd.PositionMs, pDC.PositionMs)
	}

	// UNK-001 unknown duration with 2 cuts must hold progress on both cuts.
	pU1, _ := st.GetEditionProgress(ctx, edU1.EditionID)
	pU2, _ := st.GetEditionProgress(ctx, edU2.EditionID)
	if pU1.PositionMs != 0 || pU2.PositionMs != 0 {
		t.Fatalf("unknown-duration Jellyfin item blindly assigned progress: u1=%d u2=%d", pU1.PositionMs, pU2.PositionMs)
	}

	// RootMappings matched folderB/video.mkv specifically (not folderA/video.mkv).
	pM1, _ := st.GetEditionProgress(ctx, edM1.EditionID)
	pM2, _ := st.GetEditionProgress(ctx, edM2.EditionID)
	if pM1.PositionMs != 0 || pM2.PositionMs != 300_000 {
		t.Fatalf("RootMappings mismatch: m1=%d m2=%d", pM1.PositionMs, pM2.PositionMs)
	}

	// REG-001 initial import = 45s. Advance locally to 75s, then replay Apply.
	pReg1, _ := st.GetEditionProgress(ctx, edReg.EditionID)
	if pReg1.PositionMs != 45_000 {
		t.Fatalf("REG-001 initial = %d, want 45000", pReg1.PositionMs)
	}
	if _, err := st.RecordEditionProgress(ctx, midReg, edReg.EditionID, 75_000, 600_000, false); err != nil {
		t.Fatal(err)
	}
	histBefore, _ := st.ListWatchHistory(ctx, 100, 0)
	opsBefore, _ := st.UserdataOpsSince(ctx, 0, 1000)

	if _, _, err := Apply(ctx, st, req); err != nil {
		t.Fatalf("second Apply: %v", err)
	}
	pReg2, _ := st.GetEditionProgress(ctx, edReg.EditionID)
	if pReg2.PositionMs != 75_000 {
		t.Fatalf("repeat Apply regressed local progress from 75000 to %d", pReg2.PositionMs)
	}
	histAfter, _ := st.ListWatchHistory(ctx, 100, 0)
	opsAfter, _ := st.UserdataOpsSince(ctx, 0, 1000)
	if len(histAfter) != len(histBefore) {
		t.Fatalf("repeat Apply added duplicate watch history: before=%d after=%d", len(histBefore), len(histAfter))
	}
	if len(opsAfter) != len(opsBefore) {
		t.Fatalf("repeat Apply added duplicate userdata oplog entries: before=%d after=%d", len(opsBefore), len(opsAfter))
	}
}

func TestReadPeachSQLiteSpecialCharsInPath(t *testing.T) {
	ctx := context.Background()
	seedPath := filepath.Join(t.TempDir(), "seed.db")
	pdb, err := sql.Open("sqlite", seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pdb.Exec(`
		CREATE TABLE asset (id TEXT PRIMARY KEY, code TEXT, catalog_title TEXT, duration REAL);
		INSERT INTO asset VALUES ('a1', 'SPEC-001', 'Special Path Title', 3600);
	`); err != nil {
		_ = pdb.Close()
		t.Fatal(err)
	}
	_ = pdb.Close()

	specialDir := filepath.Join(t.TempDir(), "Peach #1 & %20 'Backup'")
	if err := os.MkdirAll(specialDir, 0o700); err != nil {
		t.Fatal(err)
	}
	peachPath := filepath.Join(specialDir, "peach #data.db")
	if err := os.Rename(seedPath, peachPath); err != nil {
		t.Fatal(err)
	}
	beforeBytes, err := os.ReadFile(peachPath)
	if err != nil {
		t.Fatal(err)
	}

	recs, err := ReadPeachSQLite(ctx, peachPath, "")
	if err != nil {
		t.Fatalf("ReadPeachSQLite on path with '#'/spaces/'%%20' failed: %v", err)
	}
	if len(recs) != 1 || recs[0].Code != "SPEC-001" {
		t.Fatalf("unexpected records: %+v", recs)
	}
	afterBytes, err := os.ReadFile(peachPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatal("ReadPeachSQLite modified source database bytes")
	}
}
