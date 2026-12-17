# Identity and storage

Momo MyGo separates **Work** (`MediaID`), **Edition** (`EditionID`), and **MediaFile** (`FileID`),
and isolates data across three physical SQLite databases (`modernc.org/sqlite`, pure Go,
`CGO_ENABLED=0`) plus a local `assets/` directory.

## Identifiers and code normalization

- Every ID (`MediaID`, `EditionID`, `FileID`, `NodeID`, `LibraryID`) is a 32-character lowercase
  hexadecimal string validated at API and peer boundaries (`identity.ValidID`).
- `identity.ParseCode` folds full-width ASCII characters, strips bracketed tags and multi-part
  suffixes (`-CD1`, `_pt2`), and classifies codes into canonical namespaces (`std`, `fc2`,
  `uncensored`, `local`).
- Works with a recognized `(namespace, normalizedCode)` derive a deterministic `MediaID`
  (`identity.MediaIDForCode`) so independent nodes deduplicate the same work without a central
  server. Unmatched local files receive random `MediaID`s (`identity.NewLocalMediaID`).
- Same `MediaID` never implies the same timeline: `identity.SameTimeline` checks edition identity,
  cut kind, part count, and duration compatibility.

## Three-database isolation

| Database | Contents | Boundary contract |
|---|---|---|
| `catalog.db` | `catalog_entries`, `peer_cursors`, `node_seq`, `catalog_fts` | Identity and availability only; zero title, cover, synopsis, or file path columns |
| `media.db` | `libraries`, `library_roots`, `works`, `field_locks`, `editions`, `media_files`, entities, `external_identities`, `peer_metadata_cache`, `works_fts` | Full local metadata; user-locked fields win over automated Fetch/Import updates |
| `userdata.db` | `favorites`, `edition_progress`, `watch_history`, `custom_lists`, `userdata_oplog` | Private user state; progress keyed strictly by `EditionID`; explicit unfavorite tombstones |

## Default storage locations

`config.DefaultDataDir(profile)` resolves the node data directory via `os.UserConfigDir()`
(with `--profile <name>` or `MOMO_MYGO_PROFILE=<name>`, the folder becomes `Momo-MyGo-<profile>`):

| Platform | Default `<dataDir>/db/` path |
|---|---|
| Windows | `%AppData%\Momo-MyGo\db\{catalog.db,media.db,userdata.db}` |
| macOS | `~/Library/Application Support/Momo-MyGo/db/{catalog.db,media.db,userdata.db}` |
| Linux | `$XDG_CONFIG_HOME/Momo-MyGo/db/` (default `~/.config/Momo-MyGo/db/`) |
| Android | `/data/user/0/com.yuanzhe.momomygo/files/.config/Momo-MyGo/db/` |

## Snapshots, reconciliation, and revocation

- `Store.SnapshotAll` creates consistent backups of all three databases with `VACUUM INTO` and
  checks `PRAGMA integrity_check` on each output file; live `.db` files are never copied directly.
  Before running pending schema migrations (currently `catalog.db` v2, `media.db` v9, `userdata.db`
  v4), `storage.Open` snapshots all three existing databases into
  `<dataDir>/upgrade-backup-pre-migrate/`.
- **Local export & staged restore:** `Node.ExportLocalDBSnapshot` (`POST /api/v1/backup/snapshots/export`)
  exports all three databases via `VACUUM INTO`. `Node.StageLocalDBRestore`
  (`POST /api/v1/backup/snapshots/restore`) validates the snapshot directory with
  `storage.ValidateSnapshotDir`, saves a safety backup to `<dataDir>/upgrade-backup-pre-restore/`,
  and stages files into `<dataDir>/.pending-db-restore/` so `core.Open` applies them via
  `ApplyPendingDBRestore` before opening SQLite handles (avoiding active WAL file locks on Windows).
- On startup (`core.Open`), `Store.ReconcileCatalog` repairs any `media.db` <-> `catalog.db` drift
  via a single bulk scan and O(N) in-memory diff (50,000-row reconcile in ~416 ms), while
  `Store.PurgeExpiredCaches` reclaims expired `peer_metadata_cache` and `fetch_cache` rows on
  startup and during periodic `SyncCycle`.
- `Store.RevokePeer` purges a revoked node's entries and cursor from `catalog.db`, its cached
  summaries from `media.db`, and its offline cache records cleanly.
