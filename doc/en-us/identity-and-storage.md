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

## Snapshots, reconciliation, and revocation

- `Store.SnapshotAll` creates consistent backups of all three databases with `VACUUM INTO` and
  checks `PRAGMA integrity_check` on each output file; live `.db` files are never copied directly.
- On startup (`core.Open`), `Store.ReconcileCatalog` repairs any `media.db` <-> `catalog.db` drift
  via a single bulk scan and O(N) in-memory diff (50,000-row reconcile in ~416 ms), while
  `Store.PurgeExpiredCaches` reclaims expired `peer_metadata_cache` and `fetch_cache` rows on
  startup and during periodic `SyncCycle`.
- `Store.RevokePeer` purges a revoked node's entries and cursor from `catalog.db`, its cached
  summaries from `media.db`, and its offline cache records cleanly.
