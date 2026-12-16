# Backup and user data sync

Momo MyGo provides selective multi-node backup (`internal/backup`) and logical op-log user-data
synchronization across mutually trusted PC nodes.

## Selective backup modes

Each `backup_rules` row binds one local library (`library_id`) to one paired target node
(`target_node_id`) using one of five modes:

| Mode | Scope |
|---|---|
| `index_only` | Lightweight catalog index only (no media files transferred) |
| `metadata_only` | Consistent SQLite snapshot and metadata only (no video transfer) |
| `favorites` | Favorited works in the library |
| `full` | All available media files in the library |
| `rule` | Works matching studio/tag filters, quota, and rate limits |

## Non-mirror safety and verified transfer

Backup is strictly **not mirroring**:

- Deleting a file on the source node never deletes its backup copy on the target node.
- Transfers use resumable mutual-TLS 1.3 staging (`HEAD` / `PUT /peer/v1/backup/upload/{copyID}`),
  gated by `can_backup = 1` on `peer_library_permissions`.
- A copy never counts as backed up until `POST /peer/v1/backup/commit/{copyID}` verifies its full
  SHA-256 digest on the receiving node and records `verified = 1` in `backup_copies`.
- Each backup copy records `origin_file_id` to prevent ping-pong backup loops.

## Restore drill

`POST /api/v1/backup/drill` (`Node.RunRestoreDrill`) runs a non-destructive verification:

1. Exports a consistent `VACUUM INTO` snapshot of `catalog.db`, `media.db`, and `userdata.db` into
   an isolated temporary directory and verifies `PRAGMA integrity_check`.
2. Verifies live remote SHA-256 digests of sampled `backup_copies` via
   `GET /peer/v1/backup/verify/{copyID}`.
3. Records the outcome in `restore_drills` without modifying active databases.

## User data op-log sync

User state (`userdata.db`) syncs via incremental logical operations (`userdata_oplog`) tracked per
peer in `userdata_peer_cursors`:

- **Favorites**: explicit removals record a tombstone (`value = "0"`) so an unfavorited work is not
  silently resurrected by a stale peer.
- **Playback progress**: keyed per `EditionID` and `rewatch_epoch`, avoiding blind `max(position)`
  overwrites during rewatches and never assuming device clocks agree.
- **Ratings & lists**: merged deterministically by logical sequence and node tie-breaker.
