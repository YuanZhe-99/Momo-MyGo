package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// FavoriteRecord holds a user's favorite flag (with explicit tombstone), star
// rating, and note for a Work in userdata.db.
type FavoriteRecord struct {
	MediaID    identity.MediaID
	Favored    bool
	Rating     int
	Note       string
	LogicalRev int64
	DeviceID   identity.NodeID
	UpdatedAt  time.Time
}

// EditionProgress holds playback progress strictly scoped to one EditionID.
// Notes: RewatchEpoch and LogicalRev allow deterministic sync without blindly
// taking max(position_ms) across rewatches or different cuts.
type EditionProgress struct {
	EditionID    identity.EditionID
	MediaID      identity.MediaID
	PositionMs   int64
	DurationMs   int64
	Completed    bool
	PlayCount    int
	RewatchEpoch int
	LogicalRev   int64
	DeviceID     identity.NodeID
	LastPlayedAt time.Time
}

// WatchHistoryEntry is one timestamped playback event in userdata.db.
type WatchHistoryEntry struct {
	EventID    string
	MediaID    identity.MediaID
	EditionID  identity.EditionID
	PositionMs int64
	PlayedAt   time.Time
	DeviceID   identity.NodeID
}

var userdataMigrations = []migration{
	{
		version: 1,
		sql: `
CREATE TABLE favorites (
	media_id    TEXT PRIMARY KEY,
	favored     INTEGER NOT NULL DEFAULT 0,
	rating      INTEGER NOT NULL DEFAULT 0,
	note        TEXT NOT NULL DEFAULT '',
	logical_rev INTEGER NOT NULL DEFAULT 1,
	device_id   TEXT NOT NULL,
	updated_at  INTEGER NOT NULL
);

CREATE TABLE edition_progress (
	edition_id     TEXT PRIMARY KEY,
	media_id       TEXT NOT NULL,
	position_ms    INTEGER NOT NULL DEFAULT 0,
	duration_ms    INTEGER NOT NULL DEFAULT 0,
	completed      INTEGER NOT NULL DEFAULT 0,
	play_count     INTEGER NOT NULL DEFAULT 0,
	rewatch_epoch  INTEGER NOT NULL DEFAULT 0,
	logical_rev    INTEGER NOT NULL DEFAULT 1,
	device_id      TEXT NOT NULL,
	last_played_at INTEGER NOT NULL
);

CREATE INDEX idx_edition_progress_media ON edition_progress (media_id);
CREATE INDEX idx_edition_progress_last ON edition_progress (last_played_at DESC);

CREATE TABLE watch_history (
	event_id    TEXT PRIMARY KEY,
	media_id    TEXT NOT NULL,
	edition_id  TEXT NOT NULL,
	position_ms INTEGER NOT NULL,
	played_at   INTEGER NOT NULL,
	device_id   TEXT NOT NULL
);

CREATE INDEX idx_watch_history_played ON watch_history (played_at DESC);

CREATE TABLE custom_lists (
	list_id    TEXT PRIMARY KEY,
	name       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE custom_list_items (
	list_id  TEXT NOT NULL REFERENCES custom_lists(list_id) ON DELETE CASCADE,
	media_id TEXT NOT NULL,
	added_at INTEGER NOT NULL,
	PRIMARY KEY (list_id, media_id)
);

CREATE TABLE userdata_oplog (
	seq         INTEGER PRIMARY KEY AUTOINCREMENT,
	entity_kind TEXT NOT NULL,
	entity_id   TEXT NOT NULL,
	op_json     TEXT NOT NULL,
	device_id   TEXT NOT NULL,
	logical_rev INTEGER NOT NULL,
	created_at  INTEGER NOT NULL
);
`,
	},
	{
		version: 2,
		sql: `
CREATE TABLE userdata_peer_cursors (
	node_id      TEXT PRIMARY KEY,
	last_seq     INTEGER NOT NULL DEFAULT 0,
	last_sync_at INTEGER NOT NULL DEFAULT 0
);
`,
	},
}

// SetFavorite updates a work's favorite flag (preserving explicit unfavorite
// tombstones), star rating (0–5), and note in userdata.db and appends to the
// operation log.
func (s *Store) SetFavorite(ctx context.Context, mediaID identity.MediaID, favored bool, rating int, note string) (FavoriteRecord, error) {
	if !identity.ValidID(string(mediaID)) {
		return FavoriteRecord{}, fmt.Errorf("storage: invalid mediaID %q", mediaID)
	}
	if rating < 0 {
		rating = 0
	}
	if rating > 5 {
		rating = 5
	}
	tx, err := s.userdataDB.BeginTx(ctx, nil)
	if err != nil {
		return FavoriteRecord{}, err
	}
	defer tx.Rollback()

	var rev int64
	_ = tx.QueryRowContext(ctx, `SELECT logical_rev FROM favorites WHERE media_id = ?`, string(mediaID)).Scan(&rev)
	rev++
	now := s.nowUnix()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO favorites (media_id, favored, rating, note, logical_rev, device_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (media_id) DO UPDATE SET
			favored     = excluded.favored,
			rating      = excluded.rating,
			note        = excluded.note,
			logical_rev = excluded.logical_rev,
			device_id   = excluded.device_id,
			updated_at  = excluded.updated_at`,
		string(mediaID), boolInt(favored), rating, note, rev, string(s.localNode), now,
	); err != nil {
		return FavoriteRecord{}, err
	}

	op, _ := json.Marshal(map[string]any{
		"favored": favored,
		"rating":  rating,
		"note":    note,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO userdata_oplog (entity_kind, entity_id, op_json, device_id, logical_rev, created_at)
		VALUES ('favorite', ?, ?, ?, ?, ?)`,
		string(mediaID), string(op), string(s.localNode), rev, now,
	); err != nil {
		return FavoriteRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return FavoriteRecord{}, err
	}
	return FavoriteRecord{
		MediaID:    mediaID,
		Favored:    favored,
		Rating:     rating,
		Note:       note,
		LogicalRev: rev,
		DeviceID:   s.localNode,
		UpdatedAt:  time.Unix(now, 0).UTC(),
	}, nil
}

// GetFavorite returns the favorite record for mediaID, or a zero record with
// Favored=false if not yet recorded.
func (s *Store) GetFavorite(ctx context.Context, mediaID identity.MediaID) (FavoriteRecord, error) {
	var r FavoriteRecord
	var fav int
	var upd int64
	err := s.userdataDB.QueryRowContext(ctx, `
		SELECT media_id, favored, rating, note, logical_rev, device_id, updated_at
		FROM favorites WHERE media_id = ?`, string(mediaID)).Scan(
		&r.MediaID, &fav, &r.Rating, &r.Note, &r.LogicalRev, &r.DeviceID, &upd,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return FavoriteRecord{MediaID: mediaID}, nil
	}
	if err != nil {
		return FavoriteRecord{}, err
	}
	r.Favored = fav != 0
	r.UpdatedAt = time.Unix(upd, 0).UTC()
	return r, nil
}

// ListFavorites returns active favored records paginated by limit and offset.
func (s *Store) ListFavorites(ctx context.Context, limit, offset int) ([]FavoriteRecord, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 48
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.userdataDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM favorites WHERE favored = 1`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.userdataDB.QueryContext(ctx, `
		SELECT media_id, favored, rating, note, logical_rev, device_id, updated_at
		FROM favorites WHERE favored = 1
		ORDER BY updated_at DESC, media_id ASC
		LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []FavoriteRecord
	for rows.Next() {
		var r FavoriteRecord
		var fav int
		var upd int64
		if err := rows.Scan(&r.MediaID, &fav, &r.Rating, &r.Note, &r.LogicalRev, &r.DeviceID, &upd); err != nil {
			return nil, 0, err
		}
		r.Favored = fav != 0
		r.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// RecordEditionProgress saves playback progress for one specific EditionID
// without affecting any other edition of the same work.
func (s *Store) RecordEditionProgress(ctx context.Context, mediaID identity.MediaID, editionID identity.EditionID, positionMs, durationMs int64, completed bool) (EditionProgress, error) {
	if !identity.ValidID(string(mediaID)) || !identity.ValidID(string(editionID)) {
		return EditionProgress{}, errors.New("storage: invalid mediaID or editionID")
	}
	if positionMs < 0 {
		positionMs = 0
	}
	tx, err := s.userdataDB.BeginTx(ctx, nil)
	if err != nil {
		return EditionProgress{}, err
	}
	defer tx.Rollback()

	var curRev int64
	var playCount, rewatchEpoch int
	var prevCompleted int
	err = tx.QueryRowContext(ctx, `
		SELECT logical_rev, play_count, rewatch_epoch, completed
		FROM edition_progress WHERE edition_id = ?`, string(editionID)).Scan(&curRev, &playCount, &rewatchEpoch, &prevCompleted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return EditionProgress{}, err
	}
	curRev++
	if completed && prevCompleted == 0 {
		playCount++
	} else if !completed && prevCompleted == 1 && positionMs < durationMs/4 {
		rewatchEpoch++
	}
	now := s.nowUnix()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO edition_progress (edition_id, media_id, position_ms, duration_ms, completed, play_count, rewatch_epoch, logical_rev, device_id, last_played_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (edition_id) DO UPDATE SET
			position_ms    = excluded.position_ms,
			duration_ms    = excluded.duration_ms,
			completed      = excluded.completed,
			play_count     = excluded.play_count,
			rewatch_epoch  = excluded.rewatch_epoch,
			logical_rev    = excluded.logical_rev,
			device_id      = excluded.device_id,
			last_played_at = excluded.last_played_at`,
		string(editionID), string(mediaID), positionMs, durationMs, boolInt(completed), playCount, rewatchEpoch, curRev, string(s.localNode), now,
	); err != nil {
		return EditionProgress{}, err
	}

	evID := string(identity.NewFileID())
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO watch_history (event_id, media_id, edition_id, position_ms, played_at, device_id)
		VALUES (?, ?, ?, ?, ?, ?)`,
		evID, string(mediaID), string(editionID), positionMs, now, string(s.localNode),
	); err != nil {
		return EditionProgress{}, err
	}

	op, _ := json.Marshal(map[string]any{
		"mediaId":      string(mediaID),
		"positionMs":   positionMs,
		"durationMs":   durationMs,
		"completed":    completed,
		"playCount":    playCount,
		"rewatchEpoch": rewatchEpoch,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO userdata_oplog (entity_kind, entity_id, op_json, device_id, logical_rev, created_at)
		VALUES ('edition_progress', ?, ?, ?, ?, ?)`,
		string(editionID), string(op), string(s.localNode), curRev, now,
	); err != nil {
		return EditionProgress{}, err
	}

	if err := tx.Commit(); err != nil {
		return EditionProgress{}, err
	}
	return EditionProgress{
		EditionID:    editionID,
		MediaID:      mediaID,
		PositionMs:   positionMs,
		DurationMs:   durationMs,
		Completed:    completed,
		PlayCount:    playCount,
		RewatchEpoch: rewatchEpoch,
		LogicalRev:   curRev,
		DeviceID:     s.localNode,
		LastPlayedAt: time.Unix(now, 0).UTC(),
	}, nil
}

// GetEditionProgress returns playback progress for one EditionID, or a zero
// record if that edition has never been played.
func (s *Store) GetEditionProgress(ctx context.Context, editionID identity.EditionID) (EditionProgress, error) {
	var p EditionProgress
	var comp int
	var last int64
	err := s.userdataDB.QueryRowContext(ctx, `
		SELECT edition_id, media_id, position_ms, duration_ms, completed, play_count, rewatch_epoch, logical_rev, device_id, last_played_at
		FROM edition_progress WHERE edition_id = ?`, string(editionID)).Scan(
		&p.EditionID, &p.MediaID, &p.PositionMs, &p.DurationMs, &comp, &p.PlayCount, &p.RewatchEpoch, &p.LogicalRev, &p.DeviceID, &last,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return EditionProgress{EditionID: editionID}, nil
	}
	if err != nil {
		return EditionProgress{}, err
	}
	p.Completed = comp != 0
	p.LastPlayedAt = time.Unix(last, 0).UTC()
	return p, nil
}

// ListContinueWatching returns the most recently played incomplete editions.
func (s *Store) ListContinueWatching(ctx context.Context, limit int) ([]EditionProgress, error) {
	if limit <= 0 || limit > 50 {
		limit = 8
	}
	rows, err := s.userdataDB.QueryContext(ctx, `
		SELECT edition_id, media_id, position_ms, duration_ms, completed, play_count, rewatch_epoch, logical_rev, device_id, last_played_at
		FROM edition_progress
		WHERE completed = 0 AND position_ms > 0
		ORDER BY last_played_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EditionProgress
	for rows.Next() {
		var p EditionProgress
		var comp int
		var last int64
		if err := rows.Scan(&p.EditionID, &p.MediaID, &p.PositionMs, &p.DurationMs, &comp, &p.PlayCount, &p.RewatchEpoch, &p.LogicalRev, &p.DeviceID, &last); err != nil {
			return nil, err
		}
		p.Completed = comp != 0
		p.LastPlayedAt = time.Unix(last, 0).UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListWatchHistory returns paginated watch history events, newest first.
func (s *Store) ListWatchHistory(ctx context.Context, limit, offset int) ([]WatchHistoryEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.userdataDB.QueryContext(ctx, `
		SELECT event_id, media_id, edition_id, position_ms, played_at, device_id
		FROM watch_history
		ORDER BY played_at DESC, event_id ASC
		LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchHistoryEntry
	for rows.Next() {
		var e WatchHistoryEntry
		var ts int64
		if err := rows.Scan(&e.EventID, &e.MediaID, &e.EditionID, &e.PositionMs, &ts, &e.DeviceID); err != nil {
			return nil, err
		}
		e.PlayedAt = time.Unix(ts, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}
