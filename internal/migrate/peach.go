// Package migrate implements Momo MyGo's read-only, idempotent unified
// migration engine joining Peach, Jellyfin, and local media libraries.
package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// PeachRecord holds one read-only work record extracted from a Peach SQLite
// database (supporting both 0060 and legacy asset schemas).
type PeachRecord struct {
	ExternalID  string
	Code        string
	Namespace   string
	Title       string
	Studio      string
	Series      string
	ReleaseDate string
	Synopsis    string
	FilePath    string
	DurationMs  int64
	PositionMs  int64
	Favored     bool
	Rating      int
	PlayCount   int
	Performers  []string
	Tags        []string
}

// ReadPeachSQLite opens a Peach SQLite database strictly read-only and extracts
// asset metadata, per-profile likes (asset_preference), and playback positions
// (activity_event) without modifying a single byte of the source file.
// Inputs: ctx, path to Peach SQLite DB, optional profileID filter (empty = any).
// Returns: slice of PeachRecord or an error.
func ReadPeachSQLite(ctx context.Context, dbPath, profileID string) ([]PeachRecord, error) {
	abs, err := filepath.Abs(strings.TrimSpace(dbPath))
	if err != nil {
		return nil, err
	}
	uri := "file:" + filepath.ToSlash(abs) + "?mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(3000)"
	if strings.HasPrefix(abs, `/`) {
		uri = "file://" + url.PathEscape(abs) + "?mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(3000)"
		uri = strings.ReplaceAll(uri, "%2F", "/")
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, fmt.Errorf("migrate: open peach db read-only: %w", err)
	}
	defer db.Close()

	_, _ = db.ExecContext(ctx, `PRAGMA query_only = ON`)

	cols, err := tableColumns(ctx, db, "asset")
	if err != nil || len(cols) == 0 {
		return nil, fmt.Errorf("migrate: peach asset table not found: %w", err)
	}

	pickCol := func(candidates ...string) string {
		for _, c := range candidates {
			if cols[c] {
				return "COALESCE(CAST(" + c + " AS TEXT), '')"
			}
		}
		return "''"
	}
	pickNum := func(candidates ...string) string {
		for _, c := range candidates {
			if cols[c] {
				return "COALESCE(" + c + ", 0)"
			}
		}
		return "0"
	}

	query := fmt.Sprintf(`
		SELECT
			%s AS ext_id,
			%s AS raw_code,
			%s AS title,
			%s AS studio,
			%s AS series,
			%s AS release_date,
			%s AS synopsis,
			%s AS file_path,
			%s AS duration_sec,
			%s AS rating,
			%s AS play_count,
			%s AS watch_ratio
		FROM asset`,
		pickCol("id", "asset_id", "rowid"),
		pickCol("code", "number", "catalog_number", "dvd_id"),
		pickCol("catalog_title", "title", "original_title", "name"),
		pickCol("maker", "studio", "studio_name"),
		pickCol("series", "series_name"),
		pickCol("release_date", "premiered"),
		pickCol("description", "plot", "synopsis", "overview"),
		pickCol("path", "file_path", "rel_path"),
		pickNum("duration", "duration_seconds", "runtime_seconds"),
		pickNum("rating"),
		pickNum("play_count"),
		pickNum("watch_ratio"),
	)

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("migrate: query peach asset: %w", err)
	}
	defer rows.Close()

	likes := readPeachPreferences(ctx, db, profileID)
	positions := readPeachActivityPositions(ctx, db, profileID)

	var out []PeachRecord
	for rows.Next() {
		var r PeachRecord
		var rawCode string
		var durSec, ratingF, watchRatio float64
		if err := rows.Scan(&r.ExternalID, &rawCode, &r.Title, &r.Studio, &r.Series,
			&r.ReleaseDate, &r.Synopsis, &r.FilePath, &durSec, &ratingF, &r.PlayCount, &watchRatio); err != nil {
			return nil, err
		}
		if r.ExternalID == "" {
			continue
		}
		parsed := identity.ParseCode(rawCode)
		if !parsed.Matched && r.FilePath != "" {
			parsed = identity.ParseCode(filepath.Base(r.FilePath))
		}
		if parsed.Matched {
			r.Namespace = parsed.Namespace
			r.Code = parsed.Code
		} else {
			r.Code = strings.TrimSpace(rawCode)
		}
		if durSec > 0 {
			r.DurationMs = int64(durSec * 1000)
		}
		r.Rating = int(ratingF + 0.5)
		if likes[r.ExternalID] {
			r.Favored = true
		}
		if posSec, ok := positions[r.ExternalID]; ok && posSec > 0 {
			r.PositionMs = int64(posSec * 1000)
		} else if watchRatio > 0 && r.DurationMs > 0 {
			r.PositionMs = int64(watchRatio * float64(r.DurationMs))
		}
		out = append(out, r)
	}
	return out, rows.Err()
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

func readPeachPreferences(ctx context.Context, db *sql.DB, profileID string) map[string]bool {
	out := map[string]bool{}
	cols, err := tableColumns(ctx, db, "asset_preference")
	if err != nil || !cols["asset_id"] {
		return out
	}
	likeCol := "liked"
	if !cols["liked"] && cols["is_favorite"] {
		likeCol = "is_favorite"
	} else if !cols["liked"] {
		return out
	}
	q := `SELECT CAST(asset_id AS TEXT) FROM asset_preference WHERE ` + likeCol + ` != 0`
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` AND profile_id = ?`
		args = append(args, profileID)
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

func readPeachActivityPositions(ctx context.Context, db *sql.DB, profileID string) map[string]float64 {
	out := map[string]float64{}
	cols, err := tableColumns(ctx, db, "activity_event")
	if err != nil || !cols["asset_id"] || !cols["position_seconds"] {
		return out
	}
	q := `SELECT CAST(asset_id AS TEXT), COALESCE(position_seconds, 0) FROM activity_event`
	var args []any
	if profileID != "" && cols["profile_id"] {
		q += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	q += ` ORDER BY rowid ASC`
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var pos float64
		if rows.Scan(&id, &pos) == nil && pos > 0 {
			out[id] = pos
		}
	}
	return out
}
