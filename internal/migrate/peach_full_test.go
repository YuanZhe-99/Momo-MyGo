package migrate

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func makeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func make3x3ContactSheetJPEG(t *testing.T, cell int, outer, center color.RGBA) []byte {
	t.Helper()
	size := cell * 3
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if x >= cell && x < cell*2 && y >= cell && y < cell*2 {
				img.SetRGBA(x, y, center)
			} else {
				img.SetRGBA(x, y, outer)
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeMinimalWebP(payloadTag string) []byte {
	// Valid RIFF....WEBPVP8 header recognized by net/http.DetectContentType.
	body := append([]byte("WEBPVP8 \x04\x00\x00\x00"), []byte(payloadTag)...)
	out := make([]byte, 8+len(body))
	copy(out[0:4], "RIFF")
	n := uint32(len(body))
	out[4] = byte(n)
	out[5] = byte(n >> 8)
	out[6] = byte(n >> 16)
	out[7] = byte(n >> 24)
	copy(out[8:], body)
	return out
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPeachFullDataFolderWALDiscoveryAndApply(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	rootMain := t.TempDir()
	rootOther := t.TempDir()
	libMain, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{rootMain}})
	if err != nil {
		t.Fatal(err)
	}
	libOther, err := st.CreateLibrary(ctx, storage.Library{Name: "Other", Roots: []string{rootOther}})
	if err != nil {
		t.Fatal(err)
	}

	seedWork := func(lib identity.LibraryID, root, code, rel string, durMs int64, avail, createDisk bool) (identity.MediaID, identity.EditionID) {
		if createDisk {
			writeTestFile(t, filepath.Join(root, filepath.FromSlash(rel)), []byte("video-bytes-"+code))
		}
		mid, err := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if err != nil {
			t.Fatal(err)
		}
		_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: code, Source: storage.SourceUser,
		})
		if err != nil {
			t.Fatal(err)
		}
		ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Standard", DurationMs: durMs})
		if err != nil {
			t.Fatal(err)
		}
		_, err = st.AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: lib,
			RootPath: root, RelPath: rel, DurationMs: durMs, Available: avail,
		})
		if err != nil {
			t.Fatal(err)
		}
		return mid, ed.EditionID
	}

	m101, ed101 := seedWork(libMain.LibraryID, rootMain, "MOMO-101", "FavoritesFolder/MOMO-101.mkv", 3600_000, true, true)
	m102, ed102 := seedWork(libMain.LibraryID, rootMain, "MOMO-102", "MOMO-102.mkv", 4000_000, true, true)
	m103, ed103 := seedWork(libMain.LibraryID, rootMain, "MOMO-103", "FavoritesFolder/sub/MOMO-103.mp4", 1800_000, true, true)
	m104, _ := seedWork(libMain.LibraryID, rootMain, "MOMO-104", "MOMO-104.mkv", 2400_000, true, true)
	m105Off, _ := seedWork(libMain.LibraryID, rootMain, "MOMO-105", "MOMO-105.mkv", 3600_000, false, true)
	m106Miss, _ := seedWork(libMain.LibraryID, rootMain, "MOMO-106", "MOMO-106.mkv", 3600_000, true, false)
	m107Other, _ := seedWork(libOther.LibraryID, rootOther, "MOMO-107", "MOMO-107.mkv", 3600_000, true, true)
	// Also test legacy asset_tag fallback on MOMO-104.

	// Build synthetic Peach Data folder.
	peachRoot := filepath.Join(t.TempDir(), "Peach Data")
	const secretTunnelToken = "SYNTH_SECRET_TUNNEL_TOKEN_999"
	const secretFileToken = "SYNTH_SECRET_FILE_888"

	cfgTOML := fmt.Sprintf(`
# Synthetic Peach config
[tunnel]
enabled = true
token = %q

[directories]
database = "database"
generated = "generated"
sources = "sources"
secrets = "secrets"
logs = "logs"

[media.library_catalog."lib-main"]
name = "Main Catalog"
icon = "film"
color = "#f0627e"
policy = "manage"
stages = ["inbox", "library"]

[media.storage_roots."sr-1"]
library_id = "lib-main"
location = "nas"
root = 'R:\media'
mount = '%s'
cost = 1
transport = "smb"

[media.locations]
legacy = 'D:\Legacy'

[media.mounts]
legacy = '/mnt/legacy'

[media.libraries]
legacy = "Legacy Lib"
`, secretTunnelToken, filepath.ToSlash(rootMain))
	writeTestFile(t, filepath.Join(peachRoot, "config.toml"), []byte(cfgTOML))
	writeTestFile(t, filepath.Join(peachRoot, "secrets", "tunnel.key"), []byte(secretFileToken))
	writeTestFile(t, filepath.Join(peachRoot, "config.previous.toml"), []byte("invalid [toml"))
	writeTestFile(t, filepath.Join(peachRoot, "config.pre-media-identity.toml"), []byte("ignored"))
	writeTestFile(t, filepath.Join(peachRoot, "database", "ledger.pre-0059.db"), []byte("not-a-db"))
	writeTestFile(t, filepath.Join(peachRoot, "logs", "peach.log"), []byte("log"))
	writeTestFile(t, filepath.Join(peachRoot, "tools", "ffmpeg.bin"), []byte("bin"))
	writeTestFile(t, filepath.Join(peachRoot, "review", "item.json"), []byte("{}"))

	// Artwork fixtures.
	blueFront := makeSolidJPEG(t, 20, 30, color.RGBA{0, 0, 255, 255})
	redFull := makeSolidJPEG(t, 40, 30, color.RGBA{255, 0, 0, 255})
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-101.jpg"), redFull)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "front", "MOMO-101.jpg"), blueFront)
	// Ignored cover sidecars & backup dir.
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", ".user-cover-originals", "MOMO-101.jpg"), redFull)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-101.rule"), []byte("rule"))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-101.lock"), []byte("lock"))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-101.jpg.tmp"), redFull)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-101.provenance.json"), []byte("{}"))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "organize-backups", "junk.jpg"), redFull)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "logos", "studio.png"), makeSolidPNG(t, 8, 8, color.RGBA{1, 2, 3, 255}))

	// MOMO-102: JavDB watermarked cover must be skipped -> falls back to posters/102_4.jpg.
	yellowPoster := makeSolidJPEG(t, 16, 16, color.RGBA{255, 255, 0, 255})
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-102.jpg"), redFull)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "covers", "MOMO-102.scraping.json"), []byte(`{"source":"javdb","source_url":"https://javdb.com/v/abc"}`))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "cover-thumbs", "MOMO-102.1600.85.fit.webp"), makeMinimalWebP("skip-me"))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "posters", "102_4.jpg"), yellowPoster)

	// MOMO-103: 3x3 snapshot sheet with red border and green center cell.
	asset103Path := `R:\media\FavoritesFolder\sub\MOMO-103.mp4`
	sum103 := sha1.Sum([]byte(asset103Path))
	h103 := hex.EncodeToString(sum103[:])
	sheet103 := make3x3ContactSheetJPEG(t, 30, color.RGBA{240, 10, 10, 255}, color.RGBA{10, 240, 10, 255})
	writeTestFile(t, filepath.Join(peachRoot, "generated", "snapshots", "nas", h103[:2], h103[:16]+".jpg"), sheet103)

	// MOMO-104: WebP cover-thumb fallback (1600 beats 800).
	webp1600 := makeMinimalWebP("edge1600")
	webp800 := makeMinimalWebP("edge0800")
	writeTestFile(t, filepath.Join(peachRoot, "generated", "cover-thumbs", "MOMO-104.800.80.fit.webp"), webp800)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "cover-thumbs", "MOMO-104.1600.85.fit.webp"), webp1600)

	// Source library-metadata fallback for MOMO-104 synopsis.
	writeTestFile(t, filepath.Join(peachRoot, "sources", "library-metadata", "MOMO-104-dmm.json"), []byte(`{"summary":"Fallback synopsis from library-metadata JSON."}`))
	writeTestFile(t, filepath.Join(peachRoot, "sources", "library-metadata", "seesaa-pages", "MOMO-104-seesaa.json"), []byte(`{"summary":"Must be ignored"}`))
	writeTestFile(t, filepath.Join(peachRoot, "sources", "library-metadata", "MOMO-104.nfo"), []byte(`<movie/>`))

	// Performer & creator avatars (.img + .img.ct + ignored <asset_id>.jpg + avatar-thumbs).
	avatarP1PNG := makeSolidPNG(t, 12, 12, color.RGBA{20, 180, 200, 255})
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "performer-p1.img"), avatarP1PNG)
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "101.jpg"), redFull) // video-frame crop, must be ignored!
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "creator-c1.img"), []byte{0x01, 0x02, 0x03, 0x04, 0x05})
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "creator-c1.img.ct"), []byte("image/jpeg"))
	// Unmatched performer avatar must NOT be copied.
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "performer-unmatched.img"), makeSolidPNG(t, 10, 10, color.RGBA{9, 9, 9, 255}))
	// HTML disguised with .ct must be rejected.
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "performer-evil.img"), []byte("<html><body>nope</body></html>"))
	writeTestFile(t, filepath.Join(peachRoot, "generated", "avatars", "performer-evil.img.ct"), []byte("image/png"))

	// Create WAL-mode ledger.db with uncheckpointed rows (keep writer open during import!).
	dbPath := filepath.Join(peachRoot, "database", "ledger.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	pdb, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pdb.Close() })

	_, err = pdb.Exec(`
		PRAGMA journal_mode = WAL;
		PRAGMA wal_autocheckpoint = 0;

		CREATE TABLE profile (
			id TEXT PRIMARY KEY, kind TEXT, name TEXT, is_default INTEGER, settings_json TEXT
		);
		CREATE TABLE asset (
			id TEXT PRIMARY KEY,
			medium TEXT,
			disposal TEXT,
			location TEXT,
			path TEXT,
			code TEXT,
			catalog_title TEXT,
			original_title TEXT,
			name TEXT,
			studio TEXT,
			label TEXT,
			series TEXT,
			release_date TEXT,
			duration REAL,
			rating REAL,
			play_count INTEGER,
			leave_ratio REAL,
			max_reached REAL,
			watch_ratio REAL,
			feedback TEXT,
			last_played TEXT,
			snapshot_path TEXT,
			hash_kind TEXT,
			content_hash TEXT,
			male_performer_ids TEXT
		);
		CREATE TABLE asset_preference (profile_id TEXT, asset_id TEXT, liked INTEGER, reason TEXT);
		CREATE TABLE activity_event (id INTEGER PRIMARY KEY, profile_id TEXT, asset_id TEXT, position_seconds REAL, occurred_at TEXT);
		CREATE TABLE asset_content_translation (asset_id TEXT, language TEXT, title TEXT, summary TEXT, quality TEXT);
		CREATE TABLE entity (id TEXT PRIMARY KEY, kind TEXT, name TEXT, metadata_json TEXT);
		CREATE TABLE entity_redirect (old_id TEXT PRIMARY KEY, target_id TEXT);
		CREATE TABLE entity_alias (entity_id TEXT, alias TEXT);
		CREATE TABLE performer_profile (entity_id TEXT PRIMARY KEY, kana TEXT, romaji TEXT);
		CREATE TABLE asset_entity (asset_id TEXT, entity_id TEXT, position INTEGER);
		CREATE TABLE asset_tag_preference (profile_id TEXT, asset_id TEXT, normalized_tag TEXT, hidden INTEGER);
		CREATE TABLE asset_tag (asset_id TEXT, tag TEXT);
		CREATE TABLE label_maker (label TEXT PRIMARY KEY, maker TEXT);
		CREATE TABLE playlist (id TEXT PRIMARY KEY, profile_id TEXT, name TEXT, source_kind TEXT);
		CREATE TABLE playlist_item (playlist_id TEXT, asset_id TEXT, position INTEGER, added_at TEXT);
		CREATE TABLE watch_queue (profile_id TEXT, asset_id TEXT, added_at TEXT);
		CREATE TABLE asset_quality_goal (profile_id TEXT, asset_id TEXT);
		CREATE TABLE want_item (profile_id TEXT, code TEXT);
	`)
	if err != nil {
		t.Fatal(err)
	}
	// Checkpoint schema once, then insert rows strictly into the uncheckpointed WAL!
	if _, err := pdb.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}

	settingsJSON := `{
		"folderRules": {
			"rules": [
				{"location": "nas", "path": "R:\\media\\FavoritesFolder", "purpose": "category", "recursive": true}
			]
		},
		"libraryShortcuts": {
			"filters": [{"id": "f1"}],
			"favorites": [{"id": "e1"}, {"id": "e2"}]
		}
	}`
	_, err = pdb.Exec(`INSERT INTO profile VALUES ('local-default', 'local', 'Default', 1, ?)`, settingsJSON)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pdb.Exec(`INSERT INTO profile VALUES ('other', 'local', 'Other', 0, '{}')`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = pdb.Exec(`
		INSERT INTO asset VALUES
			('101', 'video', NULL, 'nas', 'R:\media\FavoritesFolder\MOMO-101.mkv', 'MOMO-101', '', 'Original Harbor 101', 'fallback', '', 'HarborLabel', '', '2026-05-01T00:00:00Z', 3600, 100, 2, 0.1, 0.4, 0.05, '', '2026-10-01T00:00:00Z', '', '', '', '[]'),
			('102', 'video', NULL, 'nas', 'R:\media\MOMO-102.mkv', 'MOMO-102', 'Title 102', '', '', 'Studio Two', '', 'Series Two', '2026-05-02', 4000, 60, 1, 0.25, 0.5, 0.10, '', '2026-11-12T10:00:00Z', '', '', '', '[]'),
			('103', 'video', NULL, 'nas', 'R:\media\FavoritesFolder\sub\MOMO-103.mp4', 'MOMO-103', 'Title 103', '', '', '', '', '', '2026-05-03', 1800, 80, 1, 0.5, 0.5, 0.5, 'seen', '2026-11-13T10:00:00Z', '', '', '', '[]'),
			('104', 'video', NULL, 'nas', 'R:\media\MOMO-104.mkv', 'MOMO-104', 'Title 104', '', '', '', '', '', '2026-05-04', 2400, 20, 0, 0, 0, 0, '', '', '', '', '', '[]'),
			('105', 'video', NULL, 'nas', 'R:\media\MOMO-105.mkv', 'MOMO-105', 'Offline DB 105', '', '', '', '', '', '', 3600, 80, 1, 0.5, 0.5, 0.5, '', '', '', '', '', '[]'),
			('106', 'video', NULL, 'nas', 'R:\media\MOMO-106.mkv', 'MOMO-106', 'Missing Disk 106', '', '', '', '', '', '', 3600, 80, 1, 0.5, 0.5, 0.5, '', '', '', '', '', '[]'),
			('107', 'video', NULL, 'nas', 'R:\media\MOMO-107.mkv', 'MOMO-107', 'Other Lib 107', '', '', '', '', '', '', 3600, 80, 1, 0.5, 0.5, 0.5, '', '', '', '', '', '[]'),
			('108', 'video', NULL, 'nas', 'R:\media\private_clip.mp4', '', 'Private Clip', '', '', '', '', '', '', 900, 0, 0, 0, 0, 0, '', '', '', '', '', '[]'),
			('901', 'photo', NULL, 'nas', 'R:\media\photo.jpg', '', 'Photo', '', '', '', '', '', '', 0, 0, 0, 0, 0, 0, '', '', '', '', '', '[]'),
			('902', 'video', 'trash', 'nas', 'R:\media\MOMO-101-trash.mkv', 'MOMO-902', 'Trashed', '', '', '', '', '', '', 3600, 0, 0, 0, 0, 0, '', '', '', '', '', '[]'),
			('903', 'video', 'vanished', 'nas', 'R:\media\vanished.mkv', 'MOMO-903', 'Vanished', '', '', '', '', '', '', 3600, 0, 0, 0, 0, 0, '', '', '', '', '', '[]'),
			('904', 'video', NULL, 'online', 'https://example.invalid/v', 'MOMO-904', 'Online', '', '', '', '', '', '', 3600, 0, 0, 0, 0, 0, '', '', '', '', '', '[]');

		INSERT INTO asset_preference VALUES
			('local-default', '101', 1, 'Great cinematography'),
			('other', '102', 1, 'Other profile secret note');

		INSERT INTO activity_event VALUES
			(1, 'local-default', '101', 900, '2026-11-10T08:30:00Z'),
			(2, 'local-default', '101', 200, '2026-11-01T08:30:00Z'),
			(3, 'other', '102', 3500, '2026-12-01T00:00:00Z');

		INSERT INTO asset_content_translation VALUES
			('101', 'en', 'English 101', 'English summary', 'human'),
			('101', 'zh-Hans', '中文机器101', 'Machine summary', 'machine'),
			('101', 'zh-CN', '中文人工101', 'Human Chinese summary', 'human');

		INSERT INTO entity VALUES
			('p1', 'performer', 'Alice Sample', '{"actor_gender":"female"}'),
			('p-male', 'performer', 'Bob Male', '{"actor_gender":"male"}'),
			('p-evil', 'performer', 'Evil Avatar', '{}'),
			('p-unm', 'performer', 'Unmatched Star', '{}'),
			('c1', 'creator', 'Indie Creator', '{}'),
			('t-good', 'tag', 'Scenic', '{}'),
			('t-dup', 'tag', 'alice sample', '{}'),
			('t-hidden-meta', 'tag', 'HiddenMeta', '{"user_tag_hidden":1}'),
			('t-hidden-pref', 'tag', 'HiddenPref', '{}'),
			('s1', 'studio', 'Entity Studio', '{}'),
			('ser1', 'series', 'Entity Series', '{}');

		INSERT INTO entity_redirect VALUES ('old-p1', 'p1');
		INSERT INTO entity_alias VALUES ('old-p1', 'A. Sample'), ('s1', 'ES Alias');
		INSERT INTO performer_profile VALUES ('p1', 'アリス', 'Alice Romaji');

		INSERT INTO asset_entity VALUES
			('101', 'old-p1', 1),
			('101', 'p-male', 2),
			('101', 'p-evil', 3),
			('101', 'c1', 4),
			('101', 't-good', 5),
			('101', 't-dup', 6),
			('101', 't-hidden-meta', 7),
			('101', 't-hidden-pref', 8),
			('101', 's1', 9),
			('101', 'ser1', 10),
			('102', 'c1', 1),
			('108', 'p-unm', 1);

		INSERT INTO asset_tag_preference VALUES ('local-default', '101', 'hiddenpref', 1);
		INSERT INTO asset_tag VALUES ('104', 'performer:Legacy Star'), ('104', '演员:Legacy CJK'), ('104', 'Retro');
		INSERT INTO label_maker VALUES ('HarborLabel', 'Harbor Maker');

		INSERT INTO playlist VALUES
			('pl-1', 'local-default', 'Weekend Picks', 'manual'),
			('pl-empty', 'local-default', 'Only Missing Items', 'manual'),
			('pl-other', 'other', 'Other Profile Playlist', 'manual');
		INSERT INTO playlist_item VALUES
			('pl-1', '102', 1, '2026-10-01'),
			('pl-1', '101', 2, '2026-10-02'),
			('pl-1', '105', 3, '2026-10-03'),
			('pl-empty', '105', 1, '2026-10-01'),
			('pl-empty', '106', 2, '2026-10-02'),
			('pl-other', '101', 1, '2026-10-01');
		INSERT INTO watch_queue VALUES ('local-default', '103', '2026-10-05');
		INSERT INTO asset_quality_goal VALUES ('local-default', '101');
		INSERT INTO want_item VALUES ('local-default', 'WANT-001'), ('local-default', 'WANT-002');
	`)
	if err != nil {
		t.Fatal(err)
	}

	walPath := dbPath + "-wal"
	walBefore, err := os.Stat(walPath)
	if err != nil || walBefore.Size() == 0 {
		t.Fatalf("expected non-empty uncheckpointed WAL file, got stat=%v err=%v", walBefore, err)
	}
	dbBefore, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// 1. DiscoverPeach against root, database/, and database/ledger.db.
	disc, err := DiscoverPeach(ctx, peachRoot)
	if err != nil {
		t.Fatalf("DiscoverPeach: %v", err)
	}
	if !disc.HasConfig || !disc.HasCovers {
		t.Fatalf("expected HasConfig & HasCovers, got %+v", disc)
	}
	if disc.AssetCount != 8 || disc.ExcludedCount != 4 {
		t.Fatalf("AssetCount=%d ExcludedCount=%d, want 8 and 4", disc.AssetCount, disc.ExcludedCount)
	}
	if disc.CoverCount != 2 || disc.FrontCoverCount != 1 || disc.PosterCount != 1 || disc.SnapshotCount != 1 || disc.AvatarCount != 4 {
		t.Fatalf("unexpected artwork counts: cover=%d front=%d poster=%d snap=%d avatar=%d",
			disc.CoverCount, disc.FrontCoverCount, disc.PosterCount, disc.SnapshotCount, disc.AvatarCount)
	}
	if disc.PlaylistCount != 2 || disc.WatchLaterCount != 1 || disc.FolderCategoryCount != 1 || disc.CategoryCount != 3 || disc.FavoritesCount != 1 {
		t.Fatalf("unexpected list/fav counts: %+v", disc)
	}
	if disc.SavedFilterCount != 1 || disc.EntityFavoriteCount != 2 || disc.QualityGoalCount != 1 || disc.WantItemCount != 2 {
		t.Fatalf("unexpected unmapped discovery counts: %+v", disc)
	}
	if disc.DefaultProfileID != "local-default" || len(disc.Profiles) != 2 || len(disc.Libraries) != 2 {
		t.Fatalf("unexpected profiles/libraries: def=%q profiles=%d libs=%d", disc.DefaultProfileID, len(disc.Profiles), len(disc.Libraries))
	}
	if disc.SuggestedMappings[`R:\media`] == "" || disc.SuggestedMappings[`D:\Legacy`] != "/mnt/legacy" {
		t.Fatalf("unexpected SuggestedMappings: %+v", disc.SuggestedMappings)
	}

	discSub, err := DiscoverPeach(ctx, filepath.Join(peachRoot, "database"))
	if err != nil || discSub.RootPath != peachRoot {
		t.Fatalf("DiscoverPeach(database/) root=%q err=%v", discSub.RootPath, err)
	}
	discFile, err := DiscoverPeach(ctx, dbPath)
	if err != nil || discFile.RootPath != peachRoot {
		t.Fatalf("DiscoverPeach(ledger.db) root=%q err=%v", discFile.RootPath, err)
	}

	// 2. Preview (all 5 Import* toggles left false -> default all true).
	var progress []ProgressUpdate
	req := Request{
		TargetLibraryID:    libMain.LibraryID,
		PeachDataPath:      peachRoot,
		PreferredLanguage:  "zh-Hans",
		WatchLaterListName: "Queue Later",
		OnProgress: func(u ProgressUpdate) {
			progress = append(progress, u)
		},
	}
	prev, err := Preview(ctx, st, req)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if prev.PeachCount != 8 || prev.MatchedCount != 4 || prev.UnmatchedCount != 4 || prev.ConflictCount != 0 {
		t.Fatalf("unexpected preview counts: %+v", prev)
	}
	// Verify no UNM: leak on codeless row 108 and structured PeachFlags on 101.
	var found101, found108 bool
	for _, row := range prev.Rows {
		if strings.HasPrefix(row.Code, "UNM:") || strings.HasPrefix(row.Title, "UNM:") {
			t.Fatalf("leaked synthetic key in preview row: %+v", row)
		}
		if row.Code == "MOMO-101" {
			found101 = true
			if row.ReasonCode != ReasonMergeAuto || row.MatchedBy != "root_mapping" || row.LocalFileName != "MOMO-101.mkv" {
				t.Fatalf("unexpected MOMO-101 row: %+v", row)
			}
			flagStr := strings.Join(row.PeachFlags, ",")
			for _, want := range []string{"metadata", "cover", "performers", "tags", "categories", "favorite", "rating", "progress"} {
				if !strings.Contains(flagStr, want) {
					t.Fatalf("MOMO-101 missing PeachFlag %q in %v", want, row.PeachFlags)
				}
			}
		}
		if row.Title == "Private Clip" {
			found108 = true
			if row.Code != "" || row.ReasonCode != ReasonSkipNoLocalFile || row.Decision != "unmapped_skip" {
				t.Fatalf("unexpected codeless row 108: %+v", row)
			}
		}
	}
	if !found101 || !found108 {
		t.Fatalf("missing expected preview rows: found101=%v found108=%v", found101, found108)
	}

	// Verify secrets never leaked into discovery or preview JSON.
	assertNoSecret := func(label string, v any) {
		b, _ := json.Marshal(v)
		s := string(b)
		if strings.Contains(s, secretTunnelToken) || strings.Contains(s, secretFileToken) {
			t.Fatalf("secret leaked in %s", label)
		}
	}
	assertNoSecret("PeachDiscovery", disc)
	assertNoSecret("PreviewReport", prev)

	// 3. Apply once.
	progress = nil
	rep, batch, err := Apply(ctx, st, req)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	assertNoSecret("ApplyReport", rep)
	assertNoSecret("ImportBatch", batch)
	if rep.MatchedCount != 4 || rep.UnmatchedCount != 4 {
		t.Fatalf("unexpected Apply counts: %+v", rep)
	}
	if rep.CoversCopied != 4 {
		t.Fatalf("CoversCopied = %d, want 4", rep.CoversCopied)
	}
	if rep.AvatarsCopied != 2 {
		t.Fatalf("AvatarsCopied = %d, want 2 (p1 PNG + c1 JPEG; evil HTML & unmatched skipped)", rep.AvatarsCopied)
	}
	if rep.ListsSynced != 3 {
		t.Fatalf("ListsSynced = %d, want 3 (Weekend Picks, Queue Later, FavoritesFolder)", rep.ListsSynced)
	}
	if len(progress) == 0 || progress[len(progress)-1].Phase != "done" || progress[len(progress)-1].Percent != 100 {
		t.Fatalf("expected progress ending at done/100, got %+v", progress)
	}
	for i := 1; i < len(progress); i++ {
		if progress[i].Percent < progress[i-1].Percent {
			t.Fatalf("progress percent regressed: %+v -> %+v", progress[i-1], progress[i])
		}
	}

	// Verify NO duplicate TaskRecord was created by Apply.
	tasks, err := st.ListTasks(ctx, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("Apply must not create duplicate TaskRecord, got %d", len(tasks))
	}

	// Verify MOMO-101 metadata, translation, publisher, studio/series fallback, front cover, performers/aliases, tags, favorite, rating, progress.
	w101, _ := st.GetWork(ctx, m101)
	if w101.Title != "Original Harbor 101" || w101.TranslatedTitle != "中文人工101" || w101.Synopsis != "Human Chinese summary" {
		t.Fatalf("MOMO-101 text mismatch: %+v", w101)
	}
	if w101.PublisherID != "HarborLabel" || w101.ReleaseDate != "2026-05-01" {
		t.Fatalf("MOMO-101 publisher/date mismatch: %+v", w101)
	}
	cov101Bytes, err := os.ReadFile(filepath.Join(st.AssetsDir(), w101.CoverAsset))
	if err != nil || !bytes.Equal(cov101Bytes, blueFront) {
		t.Fatalf("MOMO-101 cover did not pick front/: asset=%q err=%v", w101.CoverAsset, err)
	}
	rel101, _ := st.GetWorkRelations(ctx, m101)
	if rel101.StudioName != "Entity Studio" || rel101.SeriesName != "Entity Series" {
		t.Fatalf("MOMO-101 studio/series mismatch: %+v", rel101)
	}
	if len(rel101.Performers) != 2 { // Alice Sample + Evil Avatar (male Bob skipped, creator c1 not mixed since performers exist)
		t.Fatalf("MOMO-101 performers = %+v, want 2", rel101.Performers)
	}
	if len(rel101.Tags) != 1 || rel101.Tags[0].Name != "Scenic" {
		t.Fatalf("MOMO-101 tags = %+v, want [Scenic]", rel101.Tags)
	}
	// Check Alice Sample aliases (entity_alias via redirect + kana + romaji) and PNG avatar.
	perfs, _, _ := st.ListEntities(ctx, storage.EntityPerformer, "Alice Sample", 10, 0)
	if len(perfs) != 1 || !strings.HasSuffix(perfs[0].AvatarAsset, ".png") {
		t.Fatalf("Alice Sample entity mismatch: %+v", perfs)
	}
	aliasJoined := strings.Join(perfs[0].Aliases, "|")
	for _, want := range []string{"A. Sample", "アリス", "Alice Romaji"} {
		if !strings.Contains(aliasJoined, want) {
			t.Fatalf("Alice Sample missing alias %q in %v", want, perfs[0].Aliases)
		}
	}
	evilPerfs, _, _ := st.ListEntities(ctx, storage.EntityPerformer, "Evil Avatar", 10, 0)
	if len(evilPerfs) != 1 || evilPerfs[0].AvatarAsset != "" {
		t.Fatalf("Evil Avatar HTML disguised as image must be rejected: %+v", evilPerfs)
	}

	fav101, _ := st.GetFavorite(ctx, m101)
	if !fav101.Favored || fav101.Rating != 5 || fav101.Note != "Great cinematography" {
		t.Fatalf("MOMO-101 favorite mismatch: %+v", fav101)
	}
	prog101, _ := st.GetEditionProgress(ctx, ed101)
	if prog101.PositionMs != 900_000 || prog101.LastPlayedAt.UTC() != time.Date(2026, 11, 10, 8, 30, 0, 0, time.UTC) {
		t.Fatalf("MOMO-101 progress mismatch (expected latest occurred_at 900s): %+v", prog101)
	}

	// Verify MOMO-102: JavDB skipped -> poster used, creator fallback + .img.ct JPEG avatar, rating 60->3, leave_ratio 0.25->1000s, NOT favored by other profile.
	w102, _ := st.GetWork(ctx, m102)
	cov102Bytes, err := os.ReadFile(filepath.Join(st.AssetsDir(), w102.CoverAsset))
	if err != nil || !bytes.Equal(cov102Bytes, yellowPoster) {
		t.Fatalf("MOMO-102 should fall back to poster after skipping JavDB cover: asset=%q err=%v", w102.CoverAsset, err)
	}
	rel102, _ := st.GetWorkRelations(ctx, m102)
	if len(rel102.Performers) != 1 || rel102.Performers[0].Name != "Indie Creator" || !strings.HasSuffix(rel102.Performers[0].AvatarAsset, ".jpg") {
		t.Fatalf("MOMO-102 creator/avatar mismatch: %+v", rel102.Performers)
	}
	fav102, _ := st.GetFavorite(ctx, m102)
	if fav102.Favored || fav102.Rating != 3 || fav102.Note != "" {
		t.Fatalf("MOMO-102 favorite/rating mismatch (must not leak other profile): %+v", fav102)
	}
	prog102, _ := st.GetEditionProgress(ctx, ed102)
	if prog102.PositionMs != 1000_000 || prog102.LastPlayedAt.UTC() != time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC) {
		t.Fatalf("MOMO-102 progress mismatch (expected leave_ratio 0.25 of 4000s = 1000s): %+v", prog102)
	}

	// Verify MOMO-103: 3x3 snapshot cropped to 30x30 green center cell, rating 80->4, feedback='seen' -> completed.
	w103, _ := st.GetWork(ctx, m103)
	cov103Bytes, err := os.ReadFile(filepath.Join(st.AssetsDir(), w103.CoverAsset))
	if err != nil {
		t.Fatalf("MOMO-103 cover missing: %v", err)
	}
	decoded103, _, err := image.Decode(bytes.NewReader(cov103Bytes))
	if err != nil || decoded103.Bounds().Dx() != 30 || decoded103.Bounds().Dy() != 30 {
		t.Fatalf("MOMO-103 cropped snapshot bounds=%v err=%v, want 30x30", decoded103.Bounds(), err)
	}
	r103, g103, b103, _ := decoded103.At(15, 15).RGBA()
	if g103 <= r103 || g103 <= b103 {
		t.Fatalf("MOMO-103 cropped center pixel not green: r=%d g=%d b=%d", r103, g103, b103)
	}
	fav103, _ := st.GetFavorite(ctx, m103)
	if fav103.Rating != 4 {
		t.Fatalf("MOMO-103 rating = %d, want 4", fav103.Rating)
	}
	prog103, _ := st.GetEditionProgress(ctx, ed103)
	if !prog103.Completed {
		t.Fatalf("MOMO-103 expected completed=true from feedback='seen', got %+v", prog103)
	}

	// Verify MOMO-104: 1600 WebP thumb chosen, library-metadata fallback synopsis, legacy asset_tag routing, rating 20->1.
	w104, _ := st.GetWork(ctx, m104)
	if !strings.HasSuffix(w104.CoverAsset, ".webp") {
		t.Fatalf("MOMO-104 cover = %q, want .webp", w104.CoverAsset)
	}
	cov104Bytes, _ := os.ReadFile(filepath.Join(st.AssetsDir(), w104.CoverAsset))
	if !bytes.Equal(cov104Bytes, webp1600) {
		t.Fatalf("MOMO-104 cover thumb did not pick highest edge 1600")
	}
	if w104.Synopsis != "Fallback synopsis from library-metadata JSON." {
		t.Fatalf("MOMO-104 synopsis = %q", w104.Synopsis)
	}
	rel104, _ := st.GetWorkRelations(ctx, m104)
	if len(rel104.Performers) != 2 || len(rel104.Tags) != 1 || rel104.Tags[0].Name != "Retro" {
		t.Fatalf("MOMO-104 legacy asset_tag routing mismatch: %+v", rel104)
	}
	fav104, _ := st.GetFavorite(ctx, m104)
	if fav104.Rating != 1 {
		t.Fatalf("MOMO-104 rating = %d, want 1", fav104.Rating)
	}

	// Verify offline (105), missing-disk (106), and other-library (107) were strictly NOT updated.
	for _, tc := range []struct {
		code string
		mid  identity.MediaID
	}{
		{"MOMO-105", m105Off},
		{"MOMO-106", m106Miss},
		{"MOMO-107", m107Other},
	} {
		w, _ := st.GetWork(ctx, tc.mid)
		if w.Title != tc.code {
			t.Fatalf("%s should have been skipped, title changed to %q", tc.code, w.Title)
		}
		f, _ := st.GetFavorite(ctx, tc.mid)
		if f.Rating != 0 || f.Favored {
			t.Fatalf("%s should have been skipped, favorite changed: %+v", tc.code, f)
		}
	}

	// Verify custom lists (Weekend Picks = [101, 102], Queue Later = [103], FavoritesFolder = [101, 103]; NO empty or other-profile list).
	lists, err := st.ListCustomLists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 3 {
		t.Fatalf("expected 3 custom lists, got %+v", lists)
	}
	listByName := map[string]storage.CustomList{}
	for _, l := range lists {
		listByName[l.Name] = l
	}
	if listByName["Weekend Picks"].ItemCount != 2 || listByName["Queue Later"].ItemCount != 1 || listByName["FavoritesFolder"].ItemCount != 2 {
		t.Fatalf("unexpected custom list counts: %+v", listByName)
	}
	if _, exists := listByName["Only Missing Items"]; exists {
		t.Fatal("empty playlist 'Only Missing Items' must not be created")
	}
	if _, exists := listByName["Other Profile Playlist"]; exists {
		t.Fatal("other profile playlist must not be imported")
	}

	// 4. Verify strict idempotency on repeat Apply: 0 new oplog rows, 0 duplicate list items, 0 copied assets.
	opsBefore, _ := st.UserdataOpsSince(ctx, 0, 1000)
	histBefore, _ := st.ListWatchHistory(ctx, 100, 0)
	rep2, _, err := Apply(ctx, st, req)
	if err != nil {
		t.Fatalf("repeat Apply: %v", err)
	}
	if rep2.CoversCopied != 0 || rep2.AvatarsCopied != 0 || rep2.ListsSynced != 0 {
		t.Fatalf("repeat Apply was not idempotent: %+v", rep2)
	}
	opsAfter, _ := st.UserdataOpsSince(ctx, 0, 1000)
	histAfter, _ := st.ListWatchHistory(ctx, 100, 0)
	if len(opsAfter) != len(opsBefore) {
		t.Fatalf("repeat Apply emitted %d extra userdata_oplog rows", len(opsAfter)-len(opsBefore))
	}
	if len(histAfter) != len(histBefore) {
		t.Fatalf("repeat Apply emitted %d extra watch_history rows", len(histAfter)-len(histBefore))
	}

	// 5. Verify Stage 1 (external_identities) leak fix: deleting 101 from disk drops it to unmapped_skip.
	if err := os.Remove(filepath.Join(rootMain, "FavoritesFolder", "MOMO-101.mkv")); err != nil {
		t.Fatal(err)
	}
	prevAfterDel, err := Preview(ctx, st, req)
	if err != nil {
		t.Fatal(err)
	}
	if prevAfterDel.MatchedCount != 3 || prevAfterDel.UnmatchedCount != 5 {
		t.Fatalf("deleted-from-disk MOMO-101 must not match via external_identities: %+v", prevAfterDel)
	}

	// 6. Verify source ledger.db and uncheckpointed WAL were NEVER modified.
	dbAfter, err := os.ReadFile(dbPath)
	if err != nil || !bytes.Equal(dbBefore, dbAfter) {
		t.Fatal("Peach source ledger.db was modified or checkpointed!")
	}
	walAfter, err := os.Stat(walPath)
	if err != nil || walAfter.Size() != walBefore.Size() {
		t.Fatalf("Peach source WAL changed: before=%d after=%v err=%v", walBefore.Size(), walAfter, err)
	}
}

func TestPeachConfigDirectoryEscapeRejected(t *testing.T) {
	peachRoot := t.TempDir()
	writeTestFile(t, filepath.Join(peachRoot, "config.toml"), []byte(`
[directories]
database = "../outside"
generated = "/absolute/evil"
sources = "secrets"
`))
	dbPath := filepath.Join(peachRoot, "database", "ledger.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	pdb, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = pdb.Exec(`CREATE TABLE asset (id TEXT PRIMARY KEY, code TEXT);`)
	_ = pdb.Close()

	disc, err := DiscoverPeach(context.Background(), peachRoot)
	if err != nil {
		t.Fatalf("DiscoverPeach: %v", err)
	}
	if disc.DBPath != dbPath {
		t.Fatalf("DBPath escaped: got %q want %q", disc.DBPath, dbPath)
	}
	joined := strings.Join(disc.Warnings, ",")
	for _, want := range []string{"config_directory_rejected:database", "config_directory_rejected:generated", "config_directory_rejected:sources"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing warning %q in %v", want, disc.Warnings)
		}
	}
}

func TestPeachRatingAndCodeKeyNormalization(t *testing.T) {
	ratingCases := []struct {
		in   float64
		want int
	}{
		{-5, 0}, {0, 0}, {0.4, 1}, {1, 1}, {3, 3}, {5, 5},
		{6, 1}, {10, 1}, {20, 1}, {40, 2}, {60, 3}, {80, 4}, {100, 5}, {150, 5},
	}
	for _, tc := range ratingCases {
		if got := normalizePeachRating(tc.in); got != tc.want {
			t.Errorf("normalizePeachRating(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}

	keyCases := []struct {
		in   string
		want string
	}{
		{"092415_001", "092415_001"},
		{"092415-001", "092415-001"},
		{"N1234", "n1234"},
		{"k0421", "k0421"},
		{"MCDV-24", "MCDV-24"},
		{"HEYZO-42", "HEYZO-0042"},
		{"S2MCR-5", "S2MCR-05"},
		{"momo-7", "MOMO-007"},
	}
	for _, tc := range keyCases {
		if got := normalisePeachCodeKey(tc.in); got != tc.want {
			t.Errorf("normalisePeachCodeKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestJellyfinUsernameLookupPaginationProviderIdsAndCover(t *testing.T) {
	ctx := context.Background()
	const userUUID = "11112222333344445555666677778888"
	coverPNG := makeSolidPNG(t, 10, 10, color.RGBA{100, 50, 200, 255})

	// 1. /Users lookup + pagination with TotalRecordCount == 0 + dedup + ProviderIds + Primary cover.
	var pageCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Users":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"Id": "other-id", "Name": "Bob"},
				{"Id": userUUID, "Name": "Alex"},
			})
		case "/Users/" + userUUID + "/Items":
			pageCalls++
			if r.URL.Query().Get("SortOrder") != "Ascending" || r.URL.Query().Get("EnableUserData") != "true" {
				t.Errorf("missing SortOrder/EnableUserData: %s", r.URL.RawQuery)
			}
			start := r.URL.Query().Get("StartIndex")
			var items []map[string]any
			if start == "0" {
				for i := 0; i < jellyfinPageSize; i++ {
					items = append(items, map[string]any{
						"Id":           fmt.Sprintf("item-%03d", i),
						"Name":         fmt.Sprintf("Item %03d", i),
						"Path":         fmt.Sprintf("/jf/MOMO-%03d.mkv", i),
						"RunTimeTicks": int64(3600_000) * 10_000,
						"ProviderIds": map[string]string{
							"Tmdb":   "999999",
							"Tvdb":   "888888",
							"Imdb":   "tt1234567",
							"Custom": fmt.Sprintf("MOMO-%03d", i),
						},
						"ImageTags": map[string]string{"Primary": "tag-p"},
						"UserData": map[string]any{
							"IsFavorite":            i == 1,
							"Played":                false,
							"PlayCount":             1,
							"PlaybackPositionTicks": int64(600_000) * 10_000,
							"LastPlayedDate":        "2026-12-01T15:04:05Z",
						},
					})
				}
			} else {
				// Include one duplicate from page 1 and one new item.
				items = append(items,
					map[string]any{"Id": "item-099", "Name": "Dup"},
					map[string]any{"Id": "item-100", "Name": "MOMO-100"},
				)
			}
			// Intentionally omit TotalRecordCount (0) to verify full-page continuation.
			_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 0, "Items": items})
		case "/Items/item-001/Images/Primary":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(coverPNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var progEvents int
	recs, err := ReadJellyfinItems(ctx, JellyfinOptions{
		ServerURL: srv.URL,
		UserID:    "alex", // case-insensitive username
		Token:     "tok",
		OnProgress: func(ProgressUpdate) {
			progEvents++
		},
	})
	if err != nil {
		t.Fatalf("ReadJellyfinItems: %v", err)
	}
	if pageCalls != 2 || len(recs) != 101 || progEvents != 2 {
		t.Fatalf("pageCalls=%d len=%d progEvents=%d, want 2/101/2", pageCalls, len(recs), progEvents)
	}
	if recs[1].Code != "MOMO-001" || recs[1].PrimaryImageTag != "tag-p" || recs[1].LastPlayedAt.UTC() != time.Date(2026, 12, 1, 15, 4, 5, 0, time.UTC) {
		t.Fatalf("unexpected recs[1]: %+v", recs[1])
	}

	// Verify Jellyfin primary cover download & LastPlayedAt during Apply.
	st, lib, root := openMigrateTestStore(t)
	writeTestFile(t, filepath.Join(root, "MOMO-001.mkv"), []byte("v"))
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "MOMO-001", Title: "MOMO-001", Source: storage.SourceUser})
	ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Std", DurationMs: 3600_000})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: root, RelPath: "MOMO-001.mkv", DurationMs: 3600_000, Available: true})

	rep, _, err := Apply(ctx, st, Request{
		TargetLibraryID: lib.LibraryID,
		JellyfinURL:     srv.URL,
		JellyfinUserID:  "alex",
		JellyfinToken:   "tok",
	})
	if err != nil {
		t.Fatalf("Jellyfin Apply: %v", err)
	}
	if rep.CoversCopied != 1 {
		t.Fatalf("expected 1 Jellyfin cover copied, got %d", rep.CoversCopied)
	}
	w, _ := st.GetWork(ctx, mid)
	if !strings.HasSuffix(w.CoverAsset, ".png") {
		t.Fatalf("expected PNG cover from Jellyfin, got %q", w.CoverAsset)
	}
	prog, _ := st.GetEditionProgress(ctx, ed.EditionID)
	if prog.LastPlayedAt.UTC() != time.Date(2026, 12, 1, 15, 4, 5, 0, time.UTC) {
		t.Fatalf("LastPlayedAt = %v, want 2026-12-01T15:04:05Z", prog.LastPlayedAt)
	}

	// 2. /Users returns 403 -> /Users/Me fallback succeeds for matching user.
	srvMe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Users":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/Users/Me":
			_ = json.NewEncoder(w).Encode(map[string]any{"Id": userUUID, "Name": "Alex"})
		case "/Users/" + userUUID + "/Items":
			_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 0, "Items": []any{}})
		}
	}))
	defer srvMe.Close()
	if _, err := ReadJellyfinItems(ctx, JellyfinOptions{ServerURL: srvMe.URL, UserID: "Alex", Token: "tok"}); err != nil {
		t.Fatalf("/Users/Me fallback failed: %v", err)
	}

	// 3. Both /Users and /Users/Me return 403 -> ErrJellyfinUserLookupDenied.
	srvDenied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srvDenied.Close()
	if _, err := ReadJellyfinItems(ctx, JellyfinOptions{ServerURL: srvDenied.URL, UserID: "Alex", Token: "tok"}); !errors.Is(err, ErrJellyfinUserLookupDenied) {
		t.Fatalf("expected ErrJellyfinUserLookupDenied, got %v", err)
	}

	// 4. Scheme validation & userinfo stripping in errors.
	if _, err := ReadJellyfinItems(ctx, JellyfinOptions{ServerURL: "ftp://example.invalid", UserID: userUUID}); !errors.Is(err, ErrInvalidJellyfinURL) {
		t.Fatalf("expected ErrInvalidJellyfinURL, got %v", err)
	}
	if _, err := ReadJellyfinItems(ctx, JellyfinOptions{ServerURL: "http://alice:hunter2@127.0.0.1:1", UserID: userUUID}); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("expected connection error without userinfo, got %v", err)
	}
}

func TestSameReencodeEditionMatchingAndCancellation(t *testing.T) {
	ctx := context.Background()
	st, lib, root := openMigrateTestStore(t)

	// Unknown TargetLibraryID returns ErrUnknownTargetLibrary.
	if _, err := Preview(ctx, st, Request{TargetLibraryID: "nonexistent"}); !errors.Is(err, ErrUnknownTargetLibrary) {
		t.Fatalf("expected ErrUnknownTargetLibrary, got %v", err)
	}

	// Request JSON backward compatibility for PeachDataPath and legacy PeachDBPath.
	var rLegacy, rNew Request
	if err := json.Unmarshal([]byte(`{"peachDbPath":"/a/ledger.db"}`), &rLegacy); err != nil || rLegacy.effectivePeachPath() != "/a/ledger.db" {
		t.Fatalf("legacy JSON alias failed: %+v err=%v", rLegacy, err)
	}
	if err := json.Unmarshal([]byte(`{"peachDataPath":"/b/peach","peachDbPath":"/a/ledger.db"}`), &rNew); err != nil || rNew.effectivePeachPath() != "/b/peach" {
		t.Fatalf("new JSON field failed: %+v err=%v", rNew, err)
	}

	// Pre-cancelled context returns context.Canceled immediately.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Preview(cctx, st, Request{TargetLibraryID: lib.LibraryID}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Seed 3 works: jitter+sub match, -UC cut split, ambiguous duplicate durations.
	add := func(code, rel string, durMs int64, label string) (identity.MediaID, identity.EditionID) {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(rel)), []byte("x"))
		mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, code)
		_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: code, Source: storage.SourceUser})
		ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: label, DurationMs: durMs})
		_, _ = st.AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: root, RelPath: rel, DurationMs: durMs, Available: true})
		return mid, ed.EditionID
	}
	_, edJit := add("JIT-001", "JIT-001-C.av1.mkv", 7208_000, "Std") // +8s vs 7200s + -C sub
	_, edUC := add("CUT-001", "CUT-001-UC.mkv", 7200_000, "UC")      // uncensored vs untagged
	add("AMB-001", "a/AMB-001.mkv", 7200_000, "Cut A")
	add("AMB-001", "b/AMB-001.mkv", 7200_000, "Cut B")

	const uid = "aaaa1111bbbb2222cccc3333dddd4444"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"TotalRecordCount": 3,
			"Items": []map[string]any{
				{"Id": "j1", "Name": "JIT-001", "Path": "/src/JIT-001.mp4", "RunTimeTicks": int64(7200_000) * 10_000,
					"UserData": map[string]any{"PlaybackPositionTicks": int64(500_000) * 10_000}},
				{"Id": "j2", "Name": "CUT-001", "Path": "/src/CUT-001.mp4", "RunTimeTicks": int64(7200_000) * 10_000,
					"UserData": map[string]any{"PlaybackPositionTicks": int64(500_000) * 10_000}},
				{"Id": "j3", "Name": "AMB-001", "Path": "/src/AMB-001.mp4", "RunTimeTicks": int64(7200_000) * 10_000,
					"UserData": map[string]any{"PlaybackPositionTicks": int64(500_000) * 10_000}},
			},
		})
	}))
	defer srv.Close()

	rep, _, err := Apply(ctx, st, Request{TargetLibraryID: lib.LibraryID, JellyfinURL: srv.URL, JellyfinUserID: uid, JellyfinToken: "t"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	reasons := map[string]string{}
	for _, r := range rep.Rows {
		reasons[r.Code] = r.ReasonCode
	}
	if reasons["JIT-001"] != ReasonMergeAuto {
		t.Fatalf("JIT-001 reason = %q, want merge_auto", reasons["JIT-001"])
	}
	if reasons["CUT-001"] != ReasonHoldDurationMismatch {
		t.Fatalf("CUT-001 reason = %q, want hold_duration_mismatch", reasons["CUT-001"])
	}
	if reasons["AMB-001"] != ReasonHoldAmbiguousEditions {
		t.Fatalf("AMB-001 reason = %q, want hold_ambiguous_editions", reasons["AMB-001"])
	}
	pJit, _ := st.GetEditionProgress(ctx, edJit)
	pUC, _ := st.GetEditionProgress(ctx, edUC)
	if pJit.PositionMs != 500_000 || pUC.PositionMs != 0 {
		t.Fatalf("progress mismatch: jit=%d uc=%d", pJit.PositionMs, pUC.PositionMs)
	}
}
