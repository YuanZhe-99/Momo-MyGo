# Backup and user data sync

Momo MyGo provides selective multi-node backup (`internal/backup`) and logical op-log user-data
synchronization across mutually trusted PC nodes.

## Selective backup modes

Each `backup_rules` row binds one local library (`library_id`) to one paired target node
(`target_node_id`) using one of five modes:

| Mode | Scope |
|---|---|
| `index_only` | Lightweight catalog index only (no media files transferred) |
| `metadata_only` | Scoped single-library SQLite snapshot (works, editions, entities, locks, reviews, referenced assets, and optional scoped user data; no video files, unselected libraries, host paths, or peer credentials) |
| `favorites` | Favorited works in the library |
| `full` | All available media files in the library |
| `rule` | Works matching studio/tag filters, optional manual `ManualMediaIDs` selection, quota, and rate limits |

## Non-mirror safety and verified transfer

Backup is strictly **not mirroring**:

- Deleting a file on the source node never deletes its backup copy on the target node unless the
  user explicitly opts into `mirror_delete` on that rule, inspects `PreviewMirrorDelete` (which
  returns zero candidates while the source root is offline/unmounted), and confirms
  `ApplyMirrorDelete` — which moves confirmed copies into `<targetRoot>/.momo-trash/` via
  `POST /peer/v1/backup/trash/{fileID}` rather than hard-deleting.
- Rules support optional periodic scheduling (`schedule_hours`, executed by `RunScheduledBackups`
  inside `SyncCycle`), in-place editing, deletion (preserving remote files), and Task Center
  cancellation.
- `ArchiveFileToPeer` uploads an original file over pinned mTLS 1.3 and independently verifies its
  live SHA-256 on the target node before `OptModeArchive` cleans up the local staging copy.
- Transfers use resumable mutual-TLS 1.3 staging (`HEAD` / `PUT /peer/v1/backup/upload/{copyID}`),
  gated by `can_backup = 1` on `peer_library_permissions`.
- A copy never counts as backed up until `POST /peer/v1/backup/commit/{copyID}` verifies its full
  SHA-256 digest on the receiving node and records `verified = 1` in `backup_copies`.
- Each backup copy records `origin_file_id` to prevent ping-pong backup loops.

- **Restore**: `RestoreBackupCopy` restores verified media copies without overwriting existing
  files; `RestoreMetadataBundle` verifies (`integrity_check`, `foreign_key_check`, and single-library
  v2 manifest scope) and restores scoped `metadata_only` archives (remaining compatible with legacy
  v1 bundles and legacy v8 schemas without v9 columns) while rebinding portable `root://N` slots to
  the target library root.
- **Local archive export/import & encryption (`MOMOENC1`):** `ExportMetadataBundle` and
  `ImportMetadataBundle` (`/api/v1/backup/metadata/{export,import}`) export and restore a single
  library's sanitized SQLite metadata and referenced assets (including performer avatars) as
  `.tar.gz` without overwriting existing files by default. Supplying a passphrase wraps the archive
  in chunked streaming AES-256-GCM (`MOMOENC1`, 16-byte salt, PBKDF2-HMAC-SHA256 210,000
  iterations, 1 MiB frames with AAD sequence/final binding and trailing-byte rejection).

## Restore drill

`POST /api/v1/backup/drill` (`Node.RunRestoreDrill`) runs a non-destructive verification:

1. Exports a consistent `VACUUM INTO` snapshot of `catalog.db`, `media.db`, and `userdata.db` into
   an isolated temporary directory and verifies `PRAGMA integrity_check`.
2. Verifies live remote SHA-256 digests of sampled `backup_copies` via
   `GET /peer/v1/backup/verify/{copyID}`.
3. Records the outcome in `restore_drills` without modifying active databases.

## User data op-log sync

User state (`userdata.db`) syncs via incremental logical operations (`userdata_oplog`) tracked per
peer in `userdata_peer_cursors` (`userdata.db` v4 also records `pull_perm_version`,
`pull_scope_hash`, and `push_scope_hash`):

- **Symmetric authorization scope**: both sender (`PushUserdataToPeer`, `GET /peer/v1/userdata/ops`)
  and receiver (`POST /peer/v1/userdata/push`, `SyncUserdataFromPeer`) filter every operation before
  serialization and before applying. An operation is authorized only when the work belongs to a
  local non-cache library granted `CanBrowse` to the peer or is actively advertised by that peer in
  `catalog_entries` — unknown works are never default-allowed, and mobile `offline_cache` copies
  never mask remote works as unshared local libraries.
- **Pagination & permission expansion**: push and pull both advance cleanly across `>500`
  filtered-out operations without stalling; expanding or re-granting library access changes the
  scope fingerprint / `permVersion` and triggers an idempotent backfill pass so previously filtered
  records are never permanently missed. Revoking a peer purges its cursors, offline cache files,
  covers, metadata cache, and orphaned peer-originated user data.
- **Favorites**: explicit removals record a tombstone (`value = "0"`) so an unfavorited work is not
  silently resurrected by a stale peer.
- **Playback progress & watch history**: keyed per `EditionID` and `rewatch_epoch`, avoiding blind
  `max(position)` overwrites during rewatches, never assuming device clocks agree, and syncing
  deduplicated `watch_history` events alongside progress.
- **Ratings & custom lists**: merged deterministically by logical sequence and node tie-breaker;
  custom lists whose items reside exclusively in unshared libraries are withheld until an authorized
  item is added.
