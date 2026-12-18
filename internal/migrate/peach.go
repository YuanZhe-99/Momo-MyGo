// Package migrate implements Momo MyGo's read-only, idempotent unified
// migration engine joining Peach, Jellyfin, and local media libraries.
package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
)

const (
	maxSourceMetadataBytes = 2 << 20
	defaultWatchLaterName  = "Watch Later"
	maxEntityRedirectDepth = 8
)

// PeachEntityRef identifies one resolved Peach entity (performer, creator,
// studio, series, or tag) along with its aliases collected from entity_alias
// and performer_profile.
type PeachEntityRef struct {
	ID      string
	Kind    string // "performer", "creator", "studio", "series", "tag"
	Name    string
	Aliases []string
}

// PeachRecord holds one read-only active video work record extracted from a
// Peach SQLite database (supporting both 0060 and legacy asset schemas).
type PeachRecord struct {
	ExternalID      string
	Code            string
	RawCode         string
	Namespace       string
	Title           string
	TranslatedTitle string
	Studio          string
	Publisher       string
	Series          string
	ReleaseDate     string
	Synopsis        string
	FilePath        string
	NormalizedPath  string
	Location        string
	LibraryID       string
	SnapshotPath    string
	ContentHash     string // lowercase 64-hex SHA-256 when hash_kind == 'sha256'
	DurationMs      int64
	PositionMs      int64
	Completed       bool
	LastPlayedAt    time.Time
	Favored         bool
	FavoriteNote    string
	Rating          int // normalized 0..5 (0 = unrated)
	PlayCount       int
	Performers      []string
	PerformerIDs    []PeachEntityRef
	EntityAliases   []PeachEntityRef // studio/series/tag alias refs
	Tags            []string
	Categories      []string
}

type peachCollection struct {
	Name     string
	Kind     string // "playlist", "watch_later", "folder_category"
	AssetIDs []string
}

type peachDataset struct {
	records     []PeachRecord
	collections []peachCollection
	profileID   string
}

type peachReadOptions struct {
	profileID          string
	libraryIDs         []string
	watchLaterListName string
	preferredLanguage  string
	onProgress         func(current, total int)
}

type peachDiscoveryStats struct {
	profiles            []PeachProfile
	defaultProfileID    string
	activeAssets        int
	excludedAssets      int
	playlistCount       int
	watchLaterCount     int
	folderCategoryCount int
	favoritesCount      int
	savedFilterCount    int
	entityFavoriteCount int
	qualityGoalCount    int
	wantItemCount       int
	assetsByLibrary     map[string]int
}

// ReadPeachSQLite opens a Peach SQLite database (or Peach Data folder) via a
// WAL-safe private temp snapshot and extracts active video metadata, entities,
// preferences, localized translations, and playback positions without modifying
// or locking the source folder.
// Inputs: ctx, path to Peach SQLite DB (or Peach Data folder), optional profileID
// filter (empty selects the default profile when a profile table exists).
// Returns: slice of PeachRecord or an error.
func ReadPeachSQLite(ctx context.Context, dbPath, profileID string) ([]PeachRecord, error) {
	layout, err := resolvePeachLayout(dbPath)
	if err != nil {
		return nil, err
	}
	db, cleanup, err := openPeachSnapshot(ctx, layout.dbPath)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	ds, err := readPeachDataset(ctx, db, &layout, peachReadOptions{profileID: profileID})
	if err != nil {
		return nil, err
	}
	return ds.records, nil
}

// readPeachDataset reads the full active video dataset, entity relations,
// aliases, translations, preferences, playback state, and collections from an
// already-snapshotted Peach SQLite database.
func readPeachDataset(ctx context.Context, db *sql.DB, layout *peachLayout, opts peachReadOptions) (*peachDataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cols, err := tableColumns(ctx, db, "asset")
	if err != nil || len(cols) == 0 {
		return nil, fmt.Errorf("migrate: peach asset table not found: %w", err)
	}

	profiles, defaultProf := readPeachProfiles(ctx, db)
	effectiveProfile := resolvePeachProfileID(opts.profileID, profiles, defaultProf)

	whereSQL := activePeachAssetWhere(cols)
	query := fmt.Sprintf(`
		SELECT
			%s AS ext_id,
			%s AS raw_code,
			%s AS title,
			%s AS studio,
			%s AS publisher,
			%s AS series,
			%s AS release_date,
			%s AS synopsis,
			%s AS file_path,
			%s AS location,
			%s AS library_id,
			%s AS snapshot_path,
			%s AS hash_kind,
			%s AS content_hash,
			%s AS duration_sec,
			%s AS rating,
			%s AS play_count,
			%s AS leave_ratio,
			%s AS max_reached,
			%s AS watch_ratio,
			%s AS feedback,
			%s AS last_played,
			%s AS male_performer_ids
		FROM asset%s
		ORDER BY ext_id ASC`,
		pickFirstNonEmptyText(cols, "id", "asset_id", "rowid"),
		pickFirstNonEmptyText(cols, "code", "number", "catalog_number", "dvd_id"),
		pickFirstNonEmptyText(cols, "catalog_title", "original_title", "title", "name"),
		pickFirstNonEmptyText(cols, "studio", "maker", "studio_name"),
		pickFirstNonEmptyText(cols, "label", "publisher", "publisher_name"),
		pickFirstNonEmptyText(cols, "series", "series_name"),
		pickFirstNonEmptyText(cols, "release_date", "premiered"),
		pickFirstNonEmptyText(cols, "synopsis", "description", "plot", "overview"),
		pickFirstNonEmptyText(cols, "path", "file_path", "rel_path"),
		pickFirstNonEmptyText(cols, "location"),
		pickFirstNonEmptyText(cols, "library_id"),
		pickFirstNonEmptyText(cols, "snapshot_path"),
		pickFirstNonEmptyText(cols, "hash_kind"),
		pickFirstNonEmptyText(cols, "content_hash", "file_hash", "sha256"),
		pickNum(cols, "duration", "duration_seconds", "runtime_seconds"),
		pickNum(cols, "rating"),
		pickNum(cols, "play_count"),
		pickNum(cols, "leave_ratio"),
		pickNum(cols, "max_reached"),
		pickNum(cols, "watch_ratio"),
		pickFirstNonEmptyText(cols, "feedback"),
		pickFirstNonEmptyText(cols, "last_played", "last_played_at"),
		pickFirstNonEmptyText(cols, "male_performer_ids"),
		whereSQL,
	)

	prefs := readPeachPreferences(ctx, db, effectiveProfile)
	events := readPeachActivityEvents(ctx, db, effectiveProfile)
	translations := readPeachTranslations(ctx, db, opts.preferredLanguage)
	entities := readPeachEntityData(ctx, db, effectiveProfile)
	labelMakers := readPeachLabelMakers(ctx, db)

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("migrate: query peach asset: %w", err)
	}
	defer rows.Close()

	var metaIdx map[string][]string
	if layout != nil && layout.sourcesDir != "" {
		metaIdx = buildSourceMetadataIndex(layout.rootPath, layout.sourcesDir)
	}

	var libFilter map[string]bool
	if len(opts.libraryIDs) > 0 {
		libFilter = map[string]bool{}
		for _, id := range opts.libraryIDs {
			if t := strings.ToLower(strings.TrimSpace(id)); t != "" {
				libFilter[t] = true
			}
		}
	}

	var records []PeachRecord
	hasSHA256Col := !cols["hash_kind"] && !cols["content_hash"] && !cols["file_hash"] && cols["sha256"]
	rowIdx := 0
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var r PeachRecord
		var rawCode, hashKind, rawHash, feedback, lastPlayedRaw, maleIDsJSON string
		var durSec, ratingF, leaveRatio, maxReached, watchRatio float64
		if err := rows.Scan(
			&r.ExternalID, &rawCode, &r.Title, &r.Studio, &r.Publisher, &r.Series,
			&r.ReleaseDate, &r.Synopsis, &r.FilePath, &r.Location, &r.LibraryID,
			&r.SnapshotPath, &hashKind, &rawHash, &durSec, &ratingF, &r.PlayCount,
			&leaveRatio, &maxReached, &watchRatio, &feedback, &lastPlayedRaw, &maleIDsJSON,
		); err != nil {
			return nil, err
		}
		rowIdx++
		if r.ExternalID == "" {
			continue
		}

		if layout != nil {
			if r.LibraryID == "" {
				r.LibraryID = layout.config.resolveLibraryID(r.Location, r.FilePath)
			}
			r.NormalizedPath = layout.config.normalizeAssetPath(r.Location, r.FilePath)
		} else {
			r.NormalizedPath = r.FilePath
		}

		if len(libFilter) > 0 {
			if !matchesPeachLibraryFilter(libFilter, r.LibraryID, layout) {
				continue
			}
		}

		r.RawCode = strings.TrimSpace(rawCode)
		parsed := identity.ParseCode(r.RawCode)
		if !parsed.Matched && r.FilePath != "" {
			parsed = identity.ParseCode(baseNameAnySlash(r.FilePath))
		}
		if parsed.Matched {
			r.Namespace = parsed.Namespace
			r.Code = parsed.Code
		} else {
			r.Code = r.RawCode
		}

		if strings.EqualFold(strings.TrimSpace(hashKind), "sha256") || hasSHA256Col {
			h := strings.ToLower(strings.TrimSpace(rawHash))
			if isHex64(h) {
				r.ContentHash = h
			}
		}

		if durSec > 0 {
			r.DurationMs = int64(math.Round(durSec * 1000))
		}
		r.Rating = normalizePeachRating(ratingF)
		if pref, ok := prefs[r.ExternalID]; ok {
			r.Favored = pref.liked
			r.FavoriteNote = pref.reason
		}

		// Playback progress precedence: activity_event (latest occurred_at DESC, id DESC)
		// -> leave_ratio * duration -> watch_ratio * duration.
		if ev, ok := events[r.ExternalID]; ok && ev.positionSec > 0 {
			r.PositionMs = int64(math.Round(ev.positionSec * 1000))
			r.LastPlayedAt = ev.occurredAt
		} else if leaveRatio > 0 && r.DurationMs > 0 {
			r.PositionMs = int64(math.Round(clamp01(leaveRatio) * float64(r.DurationMs)))
		} else if watchRatio > 0 && r.DurationMs > 0 {
			r.PositionMs = int64(math.Round(clamp01(watchRatio) * float64(r.DurationMs)))
		}
		if r.LastPlayedAt.IsZero() && lastPlayedRaw != "" {
			r.LastPlayedAt = parsePeachTimestamp(lastPlayedRaw)
		}
		r.Completed = strings.EqualFold(strings.TrimSpace(feedback), "seen") ||
			leaveRatio >= 0.95 ||
			maxReached >= 0.95 ||
			(r.PlayCount > 0 && r.PositionMs == 0)

		// Apply localized translations.
		if tr, ok := translations[r.ExternalID]; ok {
			if tr.title != "" && tr.title != r.Title {
				r.TranslatedTitle = tr.title
			}
			if r.Synopsis == "" && tr.summary != "" {
				r.Synopsis = tr.summary
			}
		}
		// Optional fallback to sources/library-metadata/<code>-<source>.json when summary is empty.
		if r.Synopsis == "" && len(metaIdx) > 0 && layout != nil {
			r.Synopsis = lookupSourceMetadataSummary(ctx, layout.rootPath, metaIdx, r.ExternalID, r.RawCode, r.Code)
		}

		// Populate performers, creators, tags, studio/series fallbacks, and aliases.
		maleSet := parseMaleIDsJSON(maleIDsJSON)
		entities.applyToRecord(&r, maleSet)

		// Fill Studio from label_maker chain if publisher/label is known and studio is empty.
		if r.Studio == "" && r.Publisher != "" {
			if maker, ok := labelMakers[strings.ToLower(strings.TrimSpace(r.Publisher))]; ok {
				r.Studio = maker
			}
		}

		if len(r.ReleaseDate) > 10 && r.ReleaseDate[4] == '-' && r.ReleaseDate[7] == '-' {
			r.ReleaseDate = r.ReleaseDate[:10]
		}

		records = append(records, r)
		if opts.onProgress != nil && (rowIdx%50 == 0) {
			opts.onProgress(rowIdx, 0)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Release the single snapshot connection before querying playlists/watch_queue.
	_ = rows.Close()
	if opts.onProgress != nil {
		opts.onProgress(len(records), len(records))
	}

	// Read playlists, watch_queue, and profile folderRules categories.
	watchLaterName := strings.TrimSpace(opts.watchLaterListName)
	if watchLaterName == "" {
		watchLaterName = defaultWatchLaterName
	}
	collections := readPeachCollections(ctx, db, effectiveProfile, watchLaterName, records)

	// Annotate each record's Categories for preview flags.
	byAssetIdx := make(map[string]int, len(records))
	for i := range records {
		byAssetIdx[records[i].ExternalID] = i
	}
	catSeen := make(map[string]map[string]bool, len(records))
	for _, col := range collections {
		lowName := strings.ToLower(col.Name)
		for _, aid := range col.AssetIDs {
			idx, ok := byAssetIdx[aid]
			if !ok {
				continue
			}
			m := catSeen[aid]
			if m == nil {
				m = map[string]bool{}
				catSeen[aid] = m
			}
			if !m[lowName] {
				m[lowName] = true
				records[idx].Categories = append(records[idx].Categories, col.Name)
			}
		}
	}

	return &peachDataset{
		records:     records,
		collections: collections,
		profileID:   effectiveProfile,
	}, nil
}

func readPeachDiscoveryStats(ctx context.Context, db *sql.DB, cfg *peachConfig) (peachDiscoveryStats, error) {
	stats := peachDiscoveryStats{
		profiles:        []PeachProfile{},
		assetsByLibrary: map[string]int{},
	}
	cols, err := tableColumns(ctx, db, "asset")
	if err != nil || len(cols) == 0 {
		return stats, fmt.Errorf("migrate: peach asset table not found: %w", err)
	}

	profiles, defaultProf := readPeachProfiles(ctx, db)
	stats.profiles = profiles
	stats.defaultProfileID = defaultProf
	effectiveProfile := resolvePeachProfileID("", profiles, defaultProf)

	var total int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM asset`).Scan(&total)

	whereSQL := activePeachAssetWhere(cols)
	q := fmt.Sprintf(`SELECT %s, %s, %s FROM asset%s`,
		pickFirstNonEmptyText(cols, "location"),
		pickFirstNonEmptyText(cols, "path", "file_path", "rel_path"),
		pickFirstNonEmptyText(cols, "library_id"),
		whereSQL,
	)
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return stats, fmt.Errorf("migrate: query peach assets: %w", err)
	}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			_ = rows.Close()
			return stats, err
		}
		var loc, path, libID string
		if rows.Scan(&loc, &path, &libID) == nil {
			stats.activeAssets++
			if libID == "" && cfg != nil {
				libID = cfg.resolveLibraryID(loc, path)
			}
			if libID != "" {
				stats.assetsByLibrary[libID]++
			}
		}
	}
	_ = rows.Close()
	if total >= stats.activeAssets {
		stats.excludedAssets = total - stats.activeAssets
	}

	prefs := readPeachPreferences(ctx, db, effectiveProfile)
	for _, p := range prefs {
		if p.liked {
			stats.favoritesCount++
		}
	}

	// Count playlists, watch_queue items, folderRules categories, and unmapped constructs.
	stats.playlistCount = countPeachPlaylists(ctx, db, effectiveProfile)
	stats.watchLaterCount = countTableRowsForProfile(ctx, db, "watch_queue", effectiveProfile)
	settings := readPeachProfileSettings(ctx, db, effectiveProfile)
	for _, rule := range settings.FolderRules.Rules {
		if strings.EqualFold(strings.TrimSpace(rule.Purpose), "category") && strings.TrimSpace(rule.Path) != "" {
			stats.folderCategoryCount++
		}
	}
	stats.savedFilterCount = len(settings.LibraryShortcuts.Filters)
	stats.entityFavoriteCount = len(settings.LibraryShortcuts.Favorites)
	stats.qualityGoalCount = countTableRowsForProfile(ctx, db, "asset_quality_goal", effectiveProfile)
	stats.wantItemCount = countTableRowsForProfile(ctx, db, "want_item", effectiveProfile)

	return stats, nil
}

// normalizePeachRating converts Peach's 0-100 rating scale (20=1*..100=5*) to
// Momo's 0-5 scale while preserving legacy/synthetic 1-5 ratings.
func normalizePeachRating(r float64) int {
	if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) {
		return 0
	}
	var stars int
	if r > 5 {
		if r > 100 {
			r = 100
		}
		stars = int(math.Round(r / 20.0))
	} else {
		stars = int(math.Round(r))
	}
	if stars < 1 {
		return 1
	}
	if stars > 5 {
		return 5
	}
	return stars
}

func activePeachAssetWhere(cols map[string]bool) string {
	var conds []string
	if cols["medium"] {
		conds = append(conds, `LOWER(COALESCE(medium, 'video')) = 'video'`)
	}
	if cols["disposal"] {
		conds = append(conds, `(disposal IS NULL OR TRIM(CAST(disposal AS TEXT)) = '')`)
	}
	if cols["location"] {
		conds = append(conds, `LOWER(COALESCE(location, '')) != 'online'`)
	}
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

func pickFirstNonEmptyText(cols map[string]bool, candidates ...string) string {
	var exprs []string
	for _, c := range candidates {
		if cols[c] {
			exprs = append(exprs, "NULLIF(TRIM(CAST("+c+" AS TEXT)), '')")
		}
	}
	if len(exprs) == 0 {
		return "''"
	}
	return "COALESCE(" + strings.Join(exprs, ", ") + ", '')"
}

func pickNum(cols map[string]bool, candidates ...string) string {
	for _, c := range candidates {
		if cols[c] {
			return "COALESCE(" + c + ", 0)"
		}
	}
	return "0"
}

func tableColumns(ctx context.Context, db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
			cols[strings.ToLower(name)] = true
		}
	}
	return cols, rows.Err()
}

func readPeachProfiles(ctx context.Context, db *sql.DB) ([]PeachProfile, string) {
	cols, err := tableColumns(ctx, db, "profile")
	if err != nil || !cols["id"] {
		return []PeachProfile{}, ""
	}
	q := fmt.Sprintf(`SELECT %s, %s, %s, %s FROM profile ORDER BY %s DESC, id ASC`,
		pickFirstNonEmptyText(cols, "id"),
		pickFirstNonEmptyText(cols, "kind"),
		pickFirstNonEmptyText(cols, "name", "display_name", "id"),
		pickNum(cols, "is_default"),
		pickNum(cols, "is_default"),
	)
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return []PeachProfile{}, ""
	}
	defer rows.Close()
	out := []PeachProfile{}
	var defID string
	for rows.Next() {
		var p PeachProfile
		var isDef int
		if rows.Scan(&p.ID, &p.Kind, &p.Name, &isDef) == nil && p.ID != "" {
			p.IsDefault = isDef != 0
			if p.IsDefault && defID == "" {
				defID = p.ID
			}
			out = append(out, p)
		}
	}
	if defID == "" {
		for _, p := range out {
			if p.ID == "local-default" {
				defID = p.ID
				break
			}
		}
	}
	return out, defID
}

func resolvePeachProfileID(requested string, profiles []PeachProfile, defaultProf string) string {
	if t := strings.TrimSpace(requested); t != "" {
		return t
	}
	if len(profiles) == 0 {
		// Legacy schema without profile table.
		return ""
	}
	if defaultProf != "" {
		return defaultProf
	}
	return "local-default"
}

type peachPref struct {
	liked  bool
	reason string
}

func readPeachPreferences(ctx context.Context, db *sql.DB, profileID string) map[string]peachPref {
	out := map[string]peachPref{}
	cols, err := tableColumns(ctx, db, "asset_preference")
	if err != nil || !cols["asset_id"] {
		return out
	}
	likeCol := ""
	if cols["liked"] {
		likeCol = "liked"
	} else if cols["is_favorite"] {
		likeCol = "is_favorite"
	} else {
		return out
	}
	reasonExpr := pickFirstNonEmptyText(cols, "reason", "note")
	q := fmt.Sprintf(`SELECT CAST(asset_id AS TEXT), COALESCE(%s, 0), %s FROM asset_preference`, likeCol, reasonExpr)
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, reason string
		var liked int
		if rows.Scan(&id, &liked, &reason) == nil && id != "" {
			if liked != 0 || reason != "" {
				out[id] = peachPref{liked: liked != 0, reason: strings.TrimSpace(reason)}
			}
		}
	}
	return out
}

type peachActivityEvent struct {
	positionSec float64
	occurredAt  time.Time
}

func readPeachActivityEvents(ctx context.Context, db *sql.DB, profileID string) map[string]peachActivityEvent {
	out := map[string]peachActivityEvent{}
	cols, err := tableColumns(ctx, db, "activity_event")
	if err != nil || !cols["asset_id"] || !cols["position_seconds"] {
		return out
	}
	timeCol := ""
	if cols["occurred_at"] {
		timeCol = "occurred_at"
	} else if cols["created_at"] {
		timeCol = "created_at"
	}
	timeExpr := "''"
	if timeCol != "" {
		timeExpr = "COALESCE(CAST(" + timeCol + " AS TEXT), '')"
	}
	q := fmt.Sprintf(`SELECT CAST(asset_id AS TEXT), COALESCE(position_seconds, 0), %s FROM activity_event`, timeExpr)
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	var orderParts []string
	if timeCol != "" {
		orderParts = append(orderParts, timeCol+" DESC")
	}
	if cols["id"] {
		orderParts = append(orderParts, "id DESC")
	} else {
		orderParts = append(orderParts, "rowid DESC")
	}
	q += ` ORDER BY ` + strings.Join(orderParts, ", ")
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, tsRaw string
		var pos float64
		if rows.Scan(&id, &pos, &tsRaw) == nil && id != "" && pos > 0 {
			if _, exists := out[id]; !exists {
				out[id] = peachActivityEvent{positionSec: pos, occurredAt: parsePeachTimestamp(tsRaw)}
			}
		}
	}
	return out
}

type peachTranslation struct {
	title   string
	summary string
}

func readPeachTranslations(ctx context.Context, db *sql.DB, preferredLang string) map[string]peachTranslation {
	out := map[string]peachTranslation{}
	cols, err := tableColumns(ctx, db, "asset_content_translation")
	if err != nil || !cols["asset_id"] || !cols["language"] {
		return out
	}
	q := fmt.Sprintf(`SELECT CAST(asset_id AS TEXT), %s, %s, %s, %s FROM asset_content_translation ORDER BY asset_id ASC, language ASC`,
		pickFirstNonEmptyText(cols, "language"),
		pickFirstNonEmptyText(cols, "title"),
		pickFirstNonEmptyText(cols, "summary", "synopsis", "description"),
		pickFirstNonEmptyText(cols, "quality"),
	)
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return out
	}
	defer rows.Close()

	bestTitleScore := map[string]int{}
	bestSummaryScore := map[string]int{}
	for rows.Next() {
		var aid, lang, title, summary, quality string
		if rows.Scan(&aid, &lang, &title, &summary, &quality) != nil || aid == "" {
			continue
		}
		score := matchLanguageScore(lang, preferredLang, quality)
		cur := out[aid]
		if title != "" && (cur.title == "" || score > bestTitleScore[aid]) {
			cur.title = title
			bestTitleScore[aid] = score
		}
		if summary != "" && (cur.summary == "" || score > bestSummaryScore[aid]) {
			cur.summary = summary
			bestSummaryScore[aid] = score
		}
		out[aid] = cur
	}
	return out
}

func matchLanguageScore(lang, preferred, quality string) int {
	nl := normalizeLangTag(lang)
	np := normalizeLangTag(preferred)
	score := 10
	if np == "" {
		score = 50
	} else if nl == np {
		score = 100
	} else if langScriptGroup(nl) != "" && langScriptGroup(nl) == langScriptGroup(np) {
		score = 90
	} else if langPrimary(nl) != "" && langPrimary(nl) == langPrimary(np) {
		score = 60
	}
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "human":
		score += 20
	case "machine":
		score += 5
	}
	return score
}

func normalizeLangTag(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "-"))
}

func langPrimary(norm string) string {
	if i := strings.IndexByte(norm, '-'); i >= 0 {
		return norm[:i]
	}
	return norm
}

func langScriptGroup(norm string) string {
	switch norm {
	case "zh-hans", "zh-cn", "zh-sg":
		return "zh-hans"
	case "zh-hant", "zh-tw", "zh-hk", "zh-mo":
		return "zh-hant"
	default:
		return ""
	}
}

type peachEntityRow struct {
	id         string
	kind       string
	name       string
	tagHidden  bool
	isMale     bool
	aliasOrder []string
}

type peachEntityData struct {
	entities   map[string]*peachEntityRow
	redirects  map[string]string
	assetLinks map[string][]string // asset_id -> ordered resolved entity IDs
	legacyTags map[string][]string // asset_id -> raw legacy tags
	hiddenTags map[string]map[string]bool
}

func (d *peachEntityData) resolveID(id string) string {
	cur := id
	seen := map[string]bool{}
	for step := 0; step < maxEntityRedirectDepth; step++ {
		if seen[cur] {
			break
		}
		seen[cur] = true
		next, ok := d.redirects[cur]
		if !ok || next == "" || next == cur {
			break
		}
		cur = next
	}
	return cur
}

func readPeachEntityData(ctx context.Context, db *sql.DB, profileID string) *peachEntityData {
	d := &peachEntityData{
		entities:   map[string]*peachEntityRow{},
		redirects:  map[string]string{},
		assetLinks: map[string][]string{},
		legacyTags: map[string][]string{},
		hiddenTags: map[string]map[string]bool{},
	}

	// 1. Redirects (old_id -> target_id).
	if rcols, err := tableColumns(ctx, db, "entity_redirect"); err == nil && rcols["old_id"] && rcols["target_id"] {
		if rows, err := db.QueryContext(ctx, `SELECT CAST(old_id AS TEXT), CAST(target_id AS TEXT) FROM entity_redirect`); err == nil {
			for rows.Next() {
				var oldID, targetID string
				if rows.Scan(&oldID, &targetID) == nil && oldID != "" && targetID != "" {
					d.redirects[oldID] = targetID
				}
			}
			_ = rows.Close()
		}
	}

	// 2. Entities.
	if ecols, err := tableColumns(ctx, db, "entity"); err == nil && (ecols["id"] || ecols["entity_id"]) && ecols["kind"] {
		q := fmt.Sprintf(`SELECT %s, %s, %s, %s FROM entity`,
			pickFirstNonEmptyText(ecols, "id", "entity_id"),
			pickFirstNonEmptyText(ecols, "kind"),
			pickFirstNonEmptyText(ecols, "name", "display_name", "canonical_name"),
			pickFirstNonEmptyText(ecols, "metadata_json"),
		)
		if rows, err := db.QueryContext(ctx, q); err == nil {
			for rows.Next() {
				var id, kind, name, metaJSON string
				if rows.Scan(&id, &kind, &name, &metaJSON) != nil || id == "" || name == "" {
					continue
				}
				hidden, isMale := parseEntityMetadata(metaJSON)
				d.entities[id] = &peachEntityRow{
					id:        id,
					kind:      strings.ToLower(strings.TrimSpace(kind)),
					name:      strings.TrimSpace(name),
					tagHidden: hidden,
					isMale:    isMale,
				}
			}
			_ = rows.Close()
		}
	}

	aliasSeen := map[string]map[string]bool{}
	addAlias := func(rawID, alias string) {
		alias = strings.TrimSpace(alias)
		if rawID == "" || alias == "" {
			return
		}
		tid := d.resolveID(rawID)
		ent, ok := d.entities[tid]
		if !ok || strings.EqualFold(ent.name, alias) {
			return
		}
		m := aliasSeen[tid]
		if m == nil {
			m = map[string]bool{}
			aliasSeen[tid] = m
		}
		low := strings.ToLower(alias)
		if !m[low] {
			m[low] = true
			ent.aliasOrder = append(ent.aliasOrder, alias)
		}
	}

	// 3. Aliases (entity_alias + performer_profile kana/romaji).
	if acols, err := tableColumns(ctx, db, "entity_alias"); err == nil && acols["entity_id"] && acols["alias"] {
		if rows, err := db.QueryContext(ctx, `SELECT CAST(entity_id AS TEXT), COALESCE(CAST(alias AS TEXT), '') FROM entity_alias ORDER BY alias ASC`); err == nil {
			for rows.Next() {
				var eid, al string
				if rows.Scan(&eid, &al) == nil {
					addAlias(eid, al)
				}
			}
			_ = rows.Close()
		}
	}
	if pcols, err := tableColumns(ctx, db, "performer_profile"); err == nil && (pcols["entity_id"] || pcols["performer_id"]) {
		q := fmt.Sprintf(`SELECT %s, %s, %s FROM performer_profile`,
			pickFirstNonEmptyText(pcols, "entity_id", "performer_id"),
			pickFirstNonEmptyText(pcols, "kana"),
			pickFirstNonEmptyText(pcols, "romaji"),
		)
		if rows, err := db.QueryContext(ctx, q); err == nil {
			for rows.Next() {
				var eid, kana, romaji string
				if rows.Scan(&eid, &kana, &romaji) == nil {
					addAlias(eid, kana)
					addAlias(eid, romaji)
				}
			}
			_ = rows.Close()
		}
	}

	// 4. Per-asset hidden tag preferences.
	if hcols, err := tableColumns(ctx, db, "asset_tag_preference"); err == nil && hcols["asset_id"] && hcols["hidden"] {
		tagExpr := pickFirstNonEmptyText(hcols, "normalized_tag", "tag")
		q := fmt.Sprintf(`SELECT CAST(asset_id AS TEXT), %s FROM asset_tag_preference WHERE hidden != 0`, tagExpr)
		var args []any
		if profileID != "" && hcols["profile_id"] {
			q += ` AND profile_id = ?`
			args = append(args, profileID)
		}
		if rows, err := db.QueryContext(ctx, q, args...); err == nil {
			for rows.Next() {
				var aid, tag string
				if rows.Scan(&aid, &tag) == nil && aid != "" && tag != "" {
					m := d.hiddenTags[aid]
					if m == nil {
						m = map[string]bool{}
						d.hiddenTags[aid] = m
					}
					m[strings.ToLower(strings.TrimSpace(tag))] = true
				}
			}
			_ = rows.Close()
		}
	}

	// 5. asset_entity links.
	if lcols, err := tableColumns(ctx, db, "asset_entity"); err == nil && lcols["asset_id"] && lcols["entity_id"] {
		orderCol := "entity_id ASC"
		if lcols["position"] {
			orderCol = "COALESCE(position, 0) ASC, entity_id ASC"
		} else if lcols["sort_order"] {
			orderCol = "COALESCE(sort_order, 0) ASC, entity_id ASC"
		}
		q := `SELECT CAST(asset_id AS TEXT), CAST(entity_id AS TEXT) FROM asset_entity ORDER BY asset_id ASC, ` + orderCol
		if rows, err := db.QueryContext(ctx, q); err == nil {
			for rows.Next() {
				var aid, eid string
				if rows.Scan(&aid, &eid) == nil && aid != "" && eid != "" {
					d.assetLinks[aid] = append(d.assetLinks[aid], d.resolveID(eid))
				}
			}
			_ = rows.Close()
		}
	}

	// 6. Legacy asset_tag fallback.
	if tcols, err := tableColumns(ctx, db, "asset_tag"); err == nil && tcols["asset_id"] {
		tagExpr := pickFirstNonEmptyText(tcols, "tag", "name", "tag_name")
		if tagExpr != "''" {
			q := fmt.Sprintf(`SELECT CAST(asset_id AS TEXT), %s FROM asset_tag ORDER BY asset_id ASC`, tagExpr)
			if rows, err := db.QueryContext(ctx, q); err == nil {
				for rows.Next() {
					var aid, tag string
					if rows.Scan(&aid, &tag) == nil && aid != "" && tag != "" {
						d.legacyTags[aid] = append(d.legacyTags[aid], strings.TrimSpace(tag))
					}
				}
				_ = rows.Close()
			}
		}
	}

	return d
}

func parseEntityMetadata(metaJSON string) (tagHidden, isMale bool) {
	if strings.TrimSpace(metaJSON) == "" {
		return false, false
	}
	var meta struct {
		UserTagHidden any    `json:"user_tag_hidden"`
		ActorGender   string `json:"actor_gender"`
		Gender        string `json:"gender"`
	}
	if json.Unmarshal([]byte(metaJSON), &meta) != nil {
		return false, false
	}
	switch v := meta.UserTagHidden.(type) {
	case bool:
		tagHidden = v
	case float64:
		tagHidden = v != 0
	case string:
		tagHidden = v == "1" || strings.EqualFold(v, "true")
	}
	g := strings.ToLower(strings.TrimSpace(meta.ActorGender))
	if g == "" {
		g = strings.ToLower(strings.TrimSpace(meta.Gender))
	}
	isMale = g == "male"
	return tagHidden, isMale
}

func parseMaleIDsJSON(raw string) map[string]bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var list []any
	if json.Unmarshal([]byte(raw), &list) != nil || len(list) == 0 {
		return nil
	}
	out := make(map[string]bool, len(list))
	for _, v := range list {
		switch x := v.(type) {
		case string:
			if t := strings.TrimSpace(x); t != "" {
				out[t] = true
			}
		case float64:
			out[strconv.FormatInt(int64(x), 10)] = true
		}
	}
	return out
}

func (d *peachEntityData) applyToRecord(r *PeachRecord, maleIDs map[string]bool) {
	hidden := d.hiddenTags[r.ExternalID]
	var perfRefs []PeachEntityRef
	var creatorRefs []PeachEntityRef
	var rawTags []string
	seenPerf := map[string]bool{}
	seenCreator := map[string]bool{}
	seenAliasRef := map[string]bool{}

	addAliasRef := func(ent *peachEntityRow) {
		if len(ent.aliasOrder) == 0 {
			return
		}
		k := ent.kind + ":" + strings.ToLower(ent.name)
		if seenAliasRef[k] {
			return
		}
		seenAliasRef[k] = true
		r.EntityAliases = append(r.EntityAliases, PeachEntityRef{
			ID:      ent.id,
			Kind:    ent.kind,
			Name:    ent.name,
			Aliases: append([]string(nil), ent.aliasOrder...),
		})
	}

	links := d.assetLinks[r.ExternalID]
	for _, eid := range links {
		ent, ok := d.entities[eid]
		if !ok {
			continue
		}
		switch ent.kind {
		case "performer":
			if ent.isMale || maleIDs[eid] {
				continue
			}
			low := strings.ToLower(ent.name)
			if !seenPerf[low] {
				seenPerf[low] = true
				perfRefs = append(perfRefs, PeachEntityRef{
					ID:      ent.id,
					Kind:    "performer",
					Name:    ent.name,
					Aliases: append([]string(nil), ent.aliasOrder...),
				})
			}
		case "creator":
			low := strings.ToLower(ent.name)
			if !seenCreator[low] {
				seenCreator[low] = true
				creatorRefs = append(creatorRefs, PeachEntityRef{
					ID:      ent.id,
					Kind:    "creator",
					Name:    ent.name,
					Aliases: append([]string(nil), ent.aliasOrder...),
				})
			}
		case "tag":
			if ent.tagHidden || hidden[strings.ToLower(ent.name)] {
				continue
			}
			rawTags = append(rawTags, ent.name)
			addAliasRef(ent)
		case "studio":
			if r.Studio == "" {
				r.Studio = ent.name
			}
			addAliasRef(ent)
		case "series":
			if r.Series == "" {
				r.Series = ent.name
			}
			addAliasRef(ent)
		}
	}

	// If an asset has no performer, include kind='creator' from asset_entity.
	if len(perfRefs) == 0 && len(creatorRefs) > 0 {
		perfRefs = creatorRefs
		seenPerf = seenCreator
	}

	// Fallback to legacy asset_tag when asset_entity provided neither performers nor tags.
	if len(perfRefs) == 0 && len(rawTags) == 0 {
		for _, lt := range d.legacyTags[r.ExternalID] {
			low := strings.ToLower(lt)
			if strings.HasPrefix(low, "performer:") {
				name := strings.TrimSpace(lt[len("performer:"):])
				if name != "" && !seenPerf[strings.ToLower(name)] {
					seenPerf[strings.ToLower(name)] = true
					perfRefs = append(perfRefs, PeachEntityRef{Kind: "performer", Name: name})
				}
				continue
			}
			if strings.HasPrefix(lt, "演员:") {
				name := strings.TrimSpace(lt[len("演员:"):])
				if name != "" && !seenPerf[strings.ToLower(name)] {
					seenPerf[strings.ToLower(name)] = true
					perfRefs = append(perfRefs, PeachEntityRef{Kind: "performer", Name: name})
				}
				continue
			}
			if hidden[low] {
				continue
			}
			rawTags = append(rawTags, lt)
		}
	}

	if len(perfRefs) > 0 {
		r.PerformerIDs = perfRefs
		r.Performers = make([]string, 0, len(perfRefs))
		for _, pr := range perfRefs {
			r.Performers = append(r.Performers, pr.Name)
		}
	}

	// Deduplicate tags case-insensitively and exclude any tag matching a performer name.
	seenTag := map[string]bool{}
	for _, t := range rawTags {
		t = strings.TrimSpace(t)
		low := strings.ToLower(t)
		if t == "" || seenTag[low] || seenPerf[low] {
			continue
		}
		seenTag[low] = true
		r.Tags = append(r.Tags, t)
	}
}

func readPeachLabelMakers(ctx context.Context, db *sql.DB) map[string]string {
	out := map[string]string{}
	cols, err := tableColumns(ctx, db, "label_maker")
	if err != nil || !cols["label"] || !cols["maker"] {
		return out
	}
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(CAST(label AS TEXT), ''), COALESCE(CAST(maker AS TEXT), '') FROM label_maker`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var label, maker string
		if rows.Scan(&label, &maker) == nil {
			l := strings.ToLower(strings.TrimSpace(label))
			m := strings.TrimSpace(maker)
			if l != "" && m != "" {
				out[l] = m
			}
		}
	}
	return out
}

type peachFolderRule struct {
	Location  string `json:"location"`
	Path      string `json:"path"`
	Purpose   string `json:"purpose"`
	Recursive bool   `json:"recursive"`
	Name      string `json:"name"`
	Label     string `json:"label"`
}

type peachProfileSettings struct {
	FolderRules struct {
		Rules []peachFolderRule `json:"rules"`
	} `json:"folderRules"`
	LibraryShortcuts struct {
		Filters   []json.RawMessage `json:"filters"`
		Favorites []json.RawMessage `json:"favorites"`
	} `json:"libraryShortcuts"`
}

func readPeachProfileSettings(ctx context.Context, db *sql.DB, profileID string) peachProfileSettings {
	var out peachProfileSettings
	cols, err := tableColumns(ctx, db, "profile")
	if err != nil || !cols["id"] || !cols["settings_json"] {
		return out
	}
	q := `SELECT COALESCE(CAST(settings_json AS TEXT), '') FROM profile`
	var args []any
	if profileID != "" {
		q += ` WHERE id = ?`
		args = append(args, profileID)
	} else if cols["is_default"] {
		q += ` ORDER BY is_default DESC, id ASC`
	}
	q += ` LIMIT 1`
	var raw string
	if err := db.QueryRowContext(ctx, q, args...).Scan(&raw); err != nil || strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func countPeachPlaylists(ctx context.Context, db *sql.DB, profileID string) int {
	cols, err := tableColumns(ctx, db, "playlist")
	if err != nil || !cols["id"] {
		return 0
	}
	q := `SELECT COUNT(*) FROM playlist WHERE 1=1`
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` AND profile_id = ?`
		args = append(args, profileID)
	}
	if cols["source_kind"] {
		q += ` AND (source_kind IS NULL OR source_kind IN ('', 'manual', 'mix'))`
	}
	var n int
	_ = db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n
}

func countTableRowsForProfile(ctx context.Context, db *sql.DB, table, profileID string) int {
	cols, err := tableColumns(ctx, db, table)
	if err != nil || len(cols) == 0 {
		return 0
	}
	q := `SELECT COUNT(*) FROM ` + table
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	var n int
	_ = db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n
}

func readPeachCollections(ctx context.Context, db *sql.DB, profileID, watchLaterName string, records []PeachRecord) []peachCollection {
	var out []peachCollection
	mergedByName := map[string]int{}
	addCollection := func(name, kind string, ids []string) {
		name = strings.TrimSpace(name)
		if name == "" || len(ids) == 0 {
			return
		}
		low := strings.ToLower(name)
		if idx, exists := mergedByName[low]; exists {
			seen := map[string]bool{}
			for _, id := range out[idx].AssetIDs {
				seen[id] = true
			}
			for _, id := range ids {
				if !seen[id] {
					seen[id] = true
					out[idx].AssetIDs = append(out[idx].AssetIDs, id)
				}
			}
			return
		}
		mergedByName[low] = len(out)
		out = append(out, peachCollection{Name: name, Kind: kind, AssetIDs: ids})
	}

	// 1. Playlists (manual / mix).
	if pcols, err := tableColumns(ctx, db, "playlist"); err == nil && pcols["id"] && pcols["name"] {
		if icols, ierr := tableColumns(ctx, db, "playlist_item"); ierr == nil && icols["playlist_id"] && icols["asset_id"] {
			q := `SELECT CAST(id AS TEXT), COALESCE(CAST(name AS TEXT), '') FROM playlist WHERE 1=1`
			var args []any
			if profileID != "" && pcols["profile_id"] {
				q += ` AND profile_id = ?`
				args = append(args, profileID)
			}
			if pcols["source_kind"] {
				q += ` AND (source_kind IS NULL OR source_kind IN ('', 'manual', 'mix'))`
			}
			q += ` ORDER BY name ASC, id ASC`
			type pl struct{ id, name string }
			var pls []pl
			if rows, rerr := db.QueryContext(ctx, q, args...); rerr == nil {
				for rows.Next() {
					var p pl
					if rows.Scan(&p.id, &p.name) == nil && p.id != "" && strings.TrimSpace(p.name) != "" {
						pls = append(pls, p)
					}
				}
				_ = rows.Close()
			}
			orderExpr := "asset_id ASC"
			if icols["position"] {
				orderExpr = "COALESCE(position, 0) ASC, asset_id ASC"
				if icols["added_at"] {
					orderExpr = "COALESCE(position, 0) ASC, COALESCE(added_at, '') ASC, asset_id ASC"
				}
			} else if icols["added_at"] {
				orderExpr = "COALESCE(added_at, '') ASC, asset_id ASC"
			}
			for _, p := range pls {
				if ctx.Err() != nil {
					break
				}
				iq := `SELECT CAST(asset_id AS TEXT) FROM playlist_item WHERE playlist_id = ? ORDER BY ` + orderExpr
				var ids []string
				if irows, rerr := db.QueryContext(ctx, iq, p.id); rerr == nil {
					for irows.Next() {
						var aid string
						if irows.Scan(&aid) == nil && aid != "" {
							ids = append(ids, aid)
						}
					}
					_ = irows.Close()
				}
				addCollection(p.name, "playlist", ids)
			}
		}
	}

	// 2. watch_queue -> watchLaterName (default "Watch Later").
	if wcols, err := tableColumns(ctx, db, "watch_queue"); err == nil && wcols["asset_id"] {
		q := `SELECT CAST(asset_id AS TEXT) FROM watch_queue`
		var args []any
		if profileID != "" && wcols["profile_id"] {
			q += ` WHERE profile_id = ?`
			args = append(args, profileID)
		}
		if wcols["added_at"] {
			q += ` ORDER BY COALESCE(added_at, '') ASC, asset_id ASC`
		} else {
			q += ` ORDER BY asset_id ASC`
		}
		var ids []string
		if rows, rerr := db.QueryContext(ctx, q, args...); rerr == nil {
			for rows.Next() {
				var aid string
				if rows.Scan(&aid) == nil && aid != "" {
					ids = append(ids, aid)
				}
			}
			_ = rows.Close()
		}
		addCollection(watchLaterName, "watch_later", ids)
	}

	// 3. profile.settings_json -> folderRules.rules where purpose == "category".
	settings := readPeachProfileSettings(ctx, db, profileID)
	for _, rule := range settings.FolderRules.Rules {
		if !strings.EqualFold(strings.TrimSpace(rule.Purpose), "category") {
			continue
		}
		rulePath := strings.TrimSpace(rule.Path)
		if rulePath == "" {
			continue
		}
		ruleNorm := normSlashPath(rulePath)
		if ruleNorm == "" {
			continue
		}
		name := strings.TrimSpace(rule.Name)
		if name == "" {
			name = strings.TrimSpace(rule.Label)
		}
		if name == "" {
			name = baseNameAnySlash(strings.TrimRight(rulePath, `/\`))
		}
		if name == "" {
			continue
		}
		var ids []string
		for i := range records {
			rec := &records[i]
			if rule.Location != "" && !strings.EqualFold(rule.Location, rec.Location) {
				continue
			}
			dir := parentSlashPath(normSlashPath(rec.FilePath))
			if dir == "" {
				continue
			}
			if rule.Recursive {
				if dir == ruleNorm || strings.HasPrefix(dir, ruleNorm+"/") {
					ids = append(ids, rec.ExternalID)
				}
			} else if dir == ruleNorm {
				ids = append(ids, rec.ExternalID)
			}
		}
		addCollection(name, "folder_category", ids)
	}

	return out
}

func buildSourceMetadataIndex(rootPath, sourcesDir string) map[string][]string {
	dir := filepath.Join(sourcesDir, "library-metadata")
	if !dirExists(dir) {
		return nil
	}
	if rootPath != "" {
		safe, err := safefs.PathWithinRoot(rootPath, dir)
		if err != nil {
			return nil
		}
		dir = safe
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := map[string][]string{}
	for _, e := range entries {
		name := e.Name()
		// Non-recursive: automatically ignores seesaa-pages/ and other subdirs.
		if e.IsDir() || strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name) {
			continue
		}
		low := strings.ToLower(name)
		if !strings.HasSuffix(low, ".json") {
			continue
		}
		stem := strings.TrimSuffix(low, ".json")
		full := filepath.Join(dir, name)
		if dash := strings.LastIndexByte(stem, '-'); dash > 0 {
			codeKey := stem[:dash]
			out[codeKey] = append(out[codeKey], full)
		}
		out[stem] = append(out[stem], full)
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

func lookupSourceMetadataSummary(ctx context.Context, rootPath string, idx map[string][]string, assetID, rawCode, parsedCode string) string {
	for _, k := range peachArtworkProbeKeys(assetID, rawCode, parsedCode) {
		paths := idx[k]
		for _, p := range paths {
			if ctx.Err() != nil {
				return ""
			}
			if rootPath != "" {
				if _, err := safefs.PathWithinRoot(rootPath, p); err != nil {
					continue
				}
			}
			data, err := readFileCapped(ctx, p, maxSourceMetadataBytes)
			if err != nil || len(data) == 0 {
				continue
			}
			var doc struct {
				Summary     string `json:"summary"`
				Synopsis    string `json:"synopsis"`
				Description string `json:"description"`
				Plot        string `json:"plot"`
				Overview    string `json:"overview"`
			}
			if json.Unmarshal(data, &doc) != nil {
				continue
			}
			for _, s := range []string{doc.Summary, doc.Synopsis, doc.Description, doc.Plot, doc.Overview} {
				if t := strings.TrimSpace(s); t != "" {
					return t
				}
			}
		}
	}
	return ""
}

func matchesPeachLibraryFilter(filter map[string]bool, libID string, layout *peachLayout) bool {
	if filter[strings.ToLower(strings.TrimSpace(libID))] {
		return true
	}
	if layout != nil {
		if lib, ok := layout.config.libraries[libID]; ok {
			if filter[strings.ToLower(strings.TrimSpace(lib.Name))] {
				return true
			}
		}
	}
	return false
}

func parsePeachTimestamp(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0) {
		if f > 1e12 {
			return time.UnixMilli(int64(f)).UTC()
		}
		return time.Unix(int64(f), 0).UTC()
	}
	return time.Time{}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func baseNameAnySlash(p string) string {
	s := strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	s = strings.TrimRight(s, "/")
	if s == "" {
		return ""
	}
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		return s[i+1:]
	}
	return s
}

func parentSlashPath(norm string) string {
	s := strings.TrimRight(norm, "/")
	if i := strings.LastIndexByte(s, '/'); i > 0 {
		return s[:i]
	}
	return ""
}
