package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// Availability states stored in catalog.db.
const (
	AvailabilityUnavailable = 0
	AvailabilityAvailable   = 1
)

// CatalogEntry is the minimal per-node availability record exchanged between
// paired peers.
// Notes: titles, covers, synopses, and file paths are strictly excluded.
type CatalogEntry struct {
	MediaID          identity.MediaID
	NodeID           identity.NodeID
	LibraryID        identity.LibraryID
	Namespace        string
	Code             string
	Availability     int
	MetadataRevision int64
	Seq              int64
	Deleted          bool
	UpdatedAt        time.Time
}

// GlobalCatalogItem is one deduplicated work row returned by paginated global
// catalog queries.
type GlobalCatalogItem struct {
	MediaID          identity.MediaID
	Namespace        string
	Code             string
	LocalAvailable   bool
	OnlinePeerCount  int
	OfflinePeerCount int
	MetadataRevision int64
	UpdatedAt        time.Time
}

// CatalogQuery configures a paginated global catalog lookup.
type CatalogQuery struct {
	Scope    string // "", "all", "local", "remote"
	Query    string // normalized code or prefix filter
	Page     int    // 1-based
	PageSize int    // capped at 100
}

// CatalogPage holds one page of deduplicated works and the total matching count.
type CatalogPage struct {
	Items []GlobalCatalogItem
	Total int
	Page  int
	Size  int
}

// PeerStats summarizes known peer nodes recorded in catalog.db.
type PeerStats struct {
	TotalPeers  int
	OnlinePeers int
}

var catalogMigrations = []migration{
	{
		version: 1,
		sql: `
CREATE TABLE catalog_entries (
	media_id          TEXT NOT NULL,
	node_id           TEXT NOT NULL,
	library_id        TEXT NOT NULL DEFAULT '',
	namespace         TEXT NOT NULL,
	code              TEXT NOT NULL DEFAULT '',
	availability      INTEGER NOT NULL DEFAULT 1,
	metadata_revision INTEGER NOT NULL DEFAULT 1,
	seq               INTEGER NOT NULL DEFAULT 0,
	deleted           INTEGER NOT NULL DEFAULT 0,
	updated_at        INTEGER NOT NULL,
	PRIMARY KEY (media_id, node_id, library_id)
) WITHOUT ROWID;

CREATE INDEX idx_catalog_node_seq ON catalog_entries (node_id, seq);
CREATE INDEX idx_catalog_code ON catalog_entries (namespace, code);

CREATE TABLE peer_cursors (
	node_id      TEXT PRIMARY KEY,
	last_seq     INTEGER NOT NULL DEFAULT 0,
	last_sync_at INTEGER NOT NULL DEFAULT 0,
	online       INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE node_seq (
	node_id TEXT PRIMARY KEY,
	seq     INTEGER NOT NULL DEFAULT 0
);

CREATE VIRTUAL TABLE catalog_fts USING fts5(
	media_id UNINDEXED,
	namespace,
	code,
	tokenize = 'unicode61 remove_diacritics 0'
);
`,
	},
}

// UpsertLocalCatalogEntry writes or updates a local work's lightweight catalog
// record and assigns the next monotonic local sequence number.
// Inputs: ctx, mediaID, libraryID, namespace, normalized code, availability,
// and metadataRevision already committed in media.db.
// Returns: the assigned monotonic sequence number or an error.
func (s *Store) UpsertLocalCatalogEntry(ctx context.Context, mediaID identity.MediaID, libraryID identity.LibraryID, namespace, code string, availability int, metadataRevision int64) (int64, error) {
	if !identity.ValidID(string(mediaID)) {
		return 0, fmt.Errorf("storage: invalid mediaID %q", mediaID)
	}
	tx, err := s.catalogDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	seq, err := nextNodeSeqTx(ctx, tx, s.localNode)
	if err != nil {
		return 0, err
	}
	now := s.nowUnix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO catalog_entries (media_id, node_id, library_id, namespace, code, availability, metadata_revision, seq, deleted, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)
		ON CONFLICT (media_id, node_id, library_id) DO UPDATE SET
			namespace         = excluded.namespace,
			code              = excluded.code,
			availability      = excluded.availability,
			metadata_revision = excluded.metadata_revision,
			seq               = excluded.seq,
			deleted           = 0,
			updated_at        = excluded.updated_at`,
		string(mediaID), string(s.localNode), string(libraryID), namespace, code, availability, metadataRevision, seq, now,
	); err != nil {
		return 0, err
	}
	if err := syncCatalogFTSTx(ctx, tx, string(mediaID), namespace, code); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

// MarkLocalCatalogDeleted records a deletion tombstone in catalog.db with a new
// monotonic sequence number so peers observe the removal on incremental sync.
func (s *Store) MarkLocalCatalogDeleted(ctx context.Context, mediaID identity.MediaID, libraryID identity.LibraryID) (int64, error) {
	tx, err := s.catalogDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	seq, err := nextNodeSeqTx(ctx, tx, s.localNode)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE catalog_entries
		SET deleted = 1, availability = 0, seq = ?, updated_at = ?
		WHERE media_id = ? AND node_id = ? AND library_id = ?`,
		seq, s.nowUnix(), string(mediaID), string(s.localNode), string(libraryID),
	); err != nil {
		return 0, err
	}
	if err := pruneCatalogFTSTx(ctx, tx, string(mediaID)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

// ApplyPeerCatalogBatch applies a batch of incremental catalog entries from a
// remote peer idempotently and replay-safely.
// Inputs: ctx, remote peerNode ID, slice of entries, and peer online flag.
// Returns: the updated cursor sequence for peerNode or an error.
// Notes: older sequences for the same (media_id, node_id, library_id) are
// ignored so out-of-order or replayed batches never regress state.
func (s *Store) ApplyPeerCatalogBatch(ctx context.Context, peerNode identity.NodeID, entries []CatalogEntry, online bool) (int64, error) {
	if !identity.ValidID(string(peerNode)) || peerNode == s.localNode {
		return 0, fmt.Errorf("storage: invalid remote peerNode %q", peerNode)
	}
	tx, err := s.catalogDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var maxSeq int64
	_ = tx.QueryRowContext(ctx, `SELECT last_seq FROM peer_cursors WHERE node_id = ?`, string(peerNode)).Scan(&maxSeq)
	now := s.nowUnix()

	for _, e := range entries {
		if !identity.ValidID(string(e.MediaID)) {
			return 0, fmt.Errorf("storage: invalid peer entry mediaID %q", e.MediaID)
		}
		delInt := 0
		avail := e.Availability
		if e.Deleted {
			delInt = 1
			avail = AvailabilityUnavailable
		}
		upd := e.UpdatedAt.UTC().Unix()
		if e.UpdatedAt.IsZero() {
			upd = now
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO catalog_entries (media_id, node_id, library_id, namespace, code, availability, metadata_revision, seq, deleted, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (media_id, node_id, library_id) DO UPDATE SET
				namespace         = excluded.namespace,
				code              = excluded.code,
				availability      = excluded.availability,
				metadata_revision = excluded.metadata_revision,
				seq               = excluded.seq,
				deleted           = excluded.deleted,
				updated_at        = excluded.updated_at
			WHERE excluded.seq >= catalog_entries.seq`,
			string(e.MediaID), string(peerNode), string(e.LibraryID), e.Namespace, e.Code, avail, e.MetadataRevision, e.Seq, delInt, upd,
		); err != nil {
			return 0, err
		}
		if e.Deleted {
			if err := pruneCatalogFTSTx(ctx, tx, string(e.MediaID)); err != nil {
				return 0, err
			}
		} else {
			if err := syncCatalogFTSTx(ctx, tx, string(e.MediaID), e.Namespace, e.Code); err != nil {
				return 0, err
			}
		}
		if e.Seq > maxSeq {
			maxSeq = e.Seq
		}
	}

	onlineInt := 0
	if online {
		onlineInt = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO peer_cursors (node_id, last_seq, last_sync_at, online)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (node_id) DO UPDATE SET
			last_seq     = MAX(peer_cursors.last_seq, excluded.last_seq),
			last_sync_at = excluded.last_sync_at,
			online       = excluded.online`,
		string(peerNode), maxSeq, now, onlineInt,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return maxSeq, nil
}

// SetPeerOnline updates a peer node's live online flag without deleting its
// cached catalog entries (offline nodes remain browsable but marked offline).
func (s *Store) SetPeerOnline(ctx context.Context, peerNode identity.NodeID, online bool) error {
	onlineInt := 0
	if online {
		onlineInt = 1
	}
	_, err := s.catalogDB.ExecContext(ctx, `
		INSERT INTO peer_cursors (node_id, last_seq, last_sync_at, online)
		VALUES (?, 0, ?, ?)
		ON CONFLICT (node_id) DO UPDATE SET online = excluded.online`,
		string(peerNode), s.nowUnix(), onlineInt,
	)
	return err
}

// RevokePeer removes all catalog entries, cursors, and cached remote metadata
// belonging to a revoked peer node.
// Side effects: purges rows for peerNode from both catalog.db and media.db.
func (s *Store) RevokePeer(ctx context.Context, peerNode identity.NodeID) error {
	tx, err := s.catalogDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT media_id FROM catalog_entries WHERE node_id = ?`, string(peerNode))
	if err != nil {
		return err
	}
	var affected []string
	for rows.Next() {
		var mid string
		if err := rows.Scan(&mid); err != nil {
			_ = rows.Close()
			return err
		}
		affected = append(affected, mid)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_entries WHERE node_id = ?`, string(peerNode)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM peer_cursors WHERE node_id = ?`, string(peerNode)); err != nil {
		return err
	}
	for _, mid := range affected {
		if err := pruneCatalogFTSTx(ctx, tx, mid); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.PurgePeerMetadataCache(ctx, peerNode)
}

// ChangesSince returns incremental catalog entries for nodeID with seq > afterSeq
// ordered by seq ascending, capped by limit.
func (s *Store) ChangesSince(ctx context.Context, nodeID identity.NodeID, afterSeq int64, limit int) ([]CatalogEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.catalogDB.QueryContext(ctx, `
		SELECT media_id, node_id, library_id, namespace, code, availability, metadata_revision, seq, deleted, updated_at
		FROM catalog_entries
		WHERE node_id = ? AND seq > ?
		ORDER BY seq ASC
		LIMIT ?`,
		string(nodeID), afterSeq, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CatalogEntry
	for rows.Next() {
		var e CatalogEntry
		var delInt int
		var upd int64
		if err := rows.Scan(&e.MediaID, &e.NodeID, &e.LibraryID, &e.Namespace, &e.Code, &e.Availability, &e.MetadataRevision, &e.Seq, &delInt, &upd); err != nil {
			return nil, err
		}
		e.Deleted = delInt != 0
		e.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// QueryGlobalCatalog returns one deduplicated page of works from catalog.db,
// loading only the requested page slice.
func (s *Store) QueryGlobalCatalog(ctx context.Context, q CatalogQuery) (CatalogPage, error) {
	page := q.Page
	if page < 1 {
		page = 1
	}
	size := q.PageSize
	if size <= 0 {
		size = 48
	}
	if size > 100 {
		size = 100
	}
	offset := (page - 1) * size

	where := []string{"ce.deleted = 0"}
	var args []any

	if trimmed := strings.TrimSpace(q.Query); trimmed != "" {
		like := "%" + strings.ToUpper(trimmed) + "%"
		where = append(where, `(UPPER(ce.code) LIKE ? OR ce.media_id IN (SELECT media_id FROM catalog_fts WHERE catalog_fts MATCH ?))`)
		args = append(args, like, ftsQuote(trimmed))
	}

	having := ""
	switch q.Scope {
	case "local":
		having = "HAVING local_avail > 0"
	case "remote":
		having = "HAVING local_avail = 0 AND (online_peers > 0 OR offline_peers > 0)"
	}

	baseCTE := fmt.Sprintf(`
		WITH agg AS (
			SELECT
				ce.media_id,
				MAX(ce.namespace) AS namespace,
				MAX(ce.code) AS code,
				MAX(CASE WHEN ce.node_id = ? AND ce.availability = 1 THEN 1 ELSE 0 END) AS local_avail,
				COUNT(DISTINCT CASE WHEN ce.node_id != ? AND ce.availability = 1 AND COALESCE(pc.online, 0) = 1 THEN ce.node_id END) AS online_peers,
				COUNT(DISTINCT CASE WHEN ce.node_id != ? AND COALESCE(pc.online, 0) = 0 THEN ce.node_id END) AS offline_peers,
				MAX(ce.metadata_revision) AS metadata_revision,
				MAX(ce.updated_at) AS updated_at
			FROM catalog_entries ce
			LEFT JOIN peer_cursors pc ON pc.node_id = ce.node_id
			WHERE %s
			GROUP BY ce.media_id
			%s
		)`, strings.Join(where, " AND "), having)

	fullArgs := append([]any{string(s.localNode), string(s.localNode), string(s.localNode)}, args...)

	var total int
	if err := s.catalogDB.QueryRowContext(ctx, baseCTE+` SELECT COUNT(*) FROM agg`, fullArgs...).Scan(&total); err != nil {
		return CatalogPage{}, err
	}

	pageArgs := append(append([]any{}, fullArgs...), size, offset)
	rows, err := s.catalogDB.QueryContext(ctx, baseCTE+`
		SELECT media_id, namespace, code, local_avail, online_peers, offline_peers, metadata_revision, updated_at
		FROM agg
		ORDER BY updated_at DESC, code ASC, media_id ASC
		LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return CatalogPage{}, err
	}
	defer rows.Close()

	items := make([]GlobalCatalogItem, 0, size)
	for rows.Next() {
		var it GlobalCatalogItem
		var localAvail int
		var upd int64
		if err := rows.Scan(&it.MediaID, &it.Namespace, &it.Code, &localAvail, &it.OnlinePeerCount, &it.OfflinePeerCount, &it.MetadataRevision, &upd); err != nil {
			return CatalogPage{}, err
		}
		it.LocalAvailable = localAvail != 0
		it.UpdatedAt = time.Unix(upd, 0).UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return CatalogPage{}, err
	}
	return CatalogPage{Items: items, Total: total, Page: page, Size: size}, nil
}

// PeerStats returns total and online remote peer counts from catalog.db.
func (s *Store) PeerStats(ctx context.Context) (PeerStats, error) {
	var st PeerStats
	err := s.catalogDB.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN online = 1 THEN 1 ELSE 0 END), 0)
		FROM peer_cursors`).Scan(&st.TotalPeers, &st.OnlinePeers)
	return st, err
}

// CatalogCounts returns deduplicated global work count and local work count.
func (s *Store) CatalogCounts(ctx context.Context) (globalWorks, localWorks int, err error) {
	if err = s.catalogDB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT media_id) FROM catalog_entries WHERE deleted = 0`).Scan(&globalWorks); err != nil {
		return 0, 0, err
	}
	if err = s.catalogDB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT media_id) FROM catalog_entries WHERE deleted = 0 AND node_id = ?`, string(s.localNode)).Scan(&localWorks); err != nil {
		return 0, 0, err
	}
	return globalWorks, localWorks, nil
}

func nextNodeSeqTx(ctx context.Context, tx *sql.Tx, nodeID identity.NodeID) (int64, error) {
	var seq int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO node_seq (node_id, seq) VALUES (?, 1)
		ON CONFLICT (node_id) DO UPDATE SET seq = node_seq.seq + 1
		RETURNING seq`, string(nodeID)).Scan(&seq)
	return seq, err
}

func syncCatalogFTSTx(ctx context.Context, tx *sql.Tx, mediaID, namespace, code string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_fts WHERE media_id = ?`, mediaID); err != nil {
		return err
	}
	if code == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO catalog_fts (media_id, namespace, code) VALUES (?, ?, ?)`, mediaID, namespace, code)
	return err
}

func pruneCatalogFTSTx(ctx context.Context, tx *sql.Tx, mediaID string) error {
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_entries WHERE media_id = ? AND deleted = 0`, mediaID).Scan(&active); err != nil {
		return err
	}
	if active == 0 {
		_, err := tx.ExecContext(ctx, `DELETE FROM catalog_fts WHERE media_id = ?`, mediaID)
		return err
	}
	return nil
}

func ftsQuote(s string) string {
	return `"` + strings.ReplaceAll(strings.TrimSpace(s), `"`, `""`) + `"`
}
