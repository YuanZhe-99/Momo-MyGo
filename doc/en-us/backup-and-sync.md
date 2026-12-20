# Peer sync, backup, and user data sync

Scoped exports stage and validate all selected databases before publication. Replacing an export without user data removes the old private database only on success. Restore honors local field locks and reviewed nonempty values. History and resume use independent revisions, so an older session received after a rewatch is recorded once without rewinding the current position.

Momo MyGo provides symmetric per-library × per-computer peer synchronization (`MyGo-MediaCore/peersync`),
logical op-log user-data synchronization (`MyGo-MediaCore/storage` / `MyGo-MediaCore/backup`), and single-library
local `.tar.gz` metadata snapshot export/import alongside legacy selective backup tables
(`backup_*`).

## Symmetric peer sync (`Off | Stream | Sync`)

Per the confirmed 2026-12-17 decision (`#12`), sharing is configured per `(library, device)` pair in
`peer_library_permissions`:

| Mode | Device type | Behavior |
|---|---|---|
| `off` | PC / mobile | Private; unshared libraries return `403` and expose no index, metadata, or files |
| `stream` | PC / mobile (`On` on phones maps to `stream`) | Lightweight index (`catalog.db`), on-demand metadata/covers, HTTP Range playback, and user data sync; no video files copied |
| `sync` | PC only (rejected on mobile with `400` / `ErrMobileSyncUnsupported`) | Requires **mutual consent** (both PCs set `sync`, otherwise `awaiting_peer`); pull-based with `POST /peer/v1/sync/notify` wake-ups; synchronizes media files, sidecars, metadata, covers/avatars, field locks, editions, non-local review items, library policy/organize templates, and user data |

- **Logical identity vs. local primary keys:** Local `library_id` and `file_id` stay intact. Synced
  libraries link via `sync_group_id` and `remote_library_id`; files link via `media_files.sync_file_id`
  (32-hex). Synced copies are stored as first-class `FileRoleOriginal` or `FileRoleAV1Derivative`
  (never `FileRoleBackupCopy`). Synced and recovery-restored rows commit `media_files` together with
  `sync_file_id`, revisions, and `sync_seq` in a single transaction (`AddMediaFileWithSyncMeta`) so
  concurrent change-feed readers never observe a transient `file_id`-derived `sync_file_id`.
- **Pull-based transfers & device-local limits:** Each node is the sole writer to its own disk and
  database. Downloads run in **8 MiB chunked `Range` pulls** (60 s per-chunk timeout, resuming into
  `.momo-staging/` and verifying full SHA-256 before commit). Device-local options live in
  `node.json` (never synced): `SyncDeleteRecoveryDays` (`0`, `7`, `14` default, `30`),
  `SyncPauseWhilePlaying` (default `true`, checking `Node.IsPlaybackActive()` between chunks), and
  `SyncRateLimitBps` (`0` = unlimited).
- **Downgrade & revocation safety:** Switching `sync → stream/off` or revoking a peer keeps already
  synced local video files intact while clearing protected caches, cursors, and `offline_cache`
  copies, and immediately rejecting further peer requests with `403`. Protocol v1 peers are capped
  to `stream` (`EffectiveSyncModeForProtocol`).

## Zero re-transfer organize (`#19`) and initial dedup (`#20`)

- **Organize propagation (`#19`):** Files are tracked by `sync_file_id` and content hash rather than
  relative path. Organize moves and undos bump `(path_rev, path_node)` via Lamport clock (tie-break
  strictly `(rev, nodeID)` descending) and broadcast `files` wake-ups; peers holding the file perform
  **0-byte local atomic moves** via `MyGo-MediaCore/safefs`.
- **Swap cycles, case-only renames & cross-OS paths:** Multi-file swap cycles (such as `a.mkv ↔ b.mkv`)
  execute through `sync_move_journal` and recover automatically on startup (`RecoverMoveJournal`).
  Case-only renames on case-insensitive filesystems use a two-hop sibling-temp rename in
  `safefs.LinkOrMoveNoOverwrite`. Incoming NFC forward-slash `relPath` values are validated with
  `safefs.ValidateRelPathForOS`; OS-illegal names (for example Windows reserved characters/names) and
  same-path collisions between distinct files are never overwritten — they route to device-local
  `review_items` (`sync_path_conflict`) without blocking sibling files.
- **Pre-existing copy dedup (`#20`):** Two PCs with independently indexed identical files exchange
  `(size, fast_hash)` first (`POST .../fingerprint-index`), then lazily request full SHA-256 only for
  candidates (`POST .../hashes`, batch `<= 50`). Verified matches unify with the commutative `min()`
  lattice (`min((media_id, edition_id))` for `NamespaceLocal`) and rename locally with **0 bytes**
  transferred. Same-size/same-head-tail files whose middle differs fail SHA-256 and stay distinct.
  Incremental pulls that encounter an already-indexed, byte-identical file at the same destination
  path with a different `sync_file_id` reuse the same commutative `min()` tie-break so concurrent
  peers converge instead of swapping IDs.

## Library-delete and root-error guard (`#21`)

- **Zero tombstones on outage:** Deleting a synced library or encountering a missing root, non-directory,
  permission error, I/O error, `.momo-root-id` marker mismatch, empty mountpoint (zero non-junk
  entries when `priorAvailable >= 1`), or mass-deletion threshold (`prior >= 10 && vanished*2 >= prior`,
  or `prior >= 3 && vanished == prior`, with 0 subdir walk errors) emits **zero** `sync_file_tombstones`
  and never deletes video files on disk.
- **Persistent `paused_warning` & `423 Locked`:** Guards persist in `sync_library_guards` (no
  `ON DELETE CASCADE` foreign key to `libraries`, storing `peer_bindings_json` so offline peers still
  receive `library_removed` on reconnect). The affected node halts both outbound and inbound sync for
  that library, returning `HTTP 423 Locked` with `GuardPayload` to authorized/snapshotted peers (`403`
  to strangers) and pushing `POST /peer/v1/sync/guard`. Healthy links between other peers (for example
  `B ↔ C`) continue unaffected.
- **Manual resume only:** Sync **never** auto-resumes on restart, reconnect, or drive remount. Users
  explicitly invoke `ResumeLibrarySync` (re-checking `CheckRootHealth`; supports `NewRootPath`,
  `AcceptEmptyRoot`, `AcceptMassDelete`; returns `409` if still unhealthy or unconfirmed),
  `ResolveRemovedLibrary` (`unlink` or `rebind`, both keeping remote files), or unilateral
  `UnlinkPeerLibrary`.

## Initial sync strategy (`#22`) and alternate encodes (`#23`)

- **Explicit initial plan (`#22`):** When a new `sync` link (or post-`rebind` link) has live files on
  both sides (`initial_dedup_done == 0`), it holds in `awaiting_initial_plan` (if either side is
  empty, `merge` auto-starts). `PlanInitialSync` runs read-only (30-minute TTL, basename-only samples
  capped at 50, retention days included) and shares the exact 1-to-1 matcher used by execution:
  - `merge` *(default)*: 0-byte link identical files, resolve differing paths by winning
    `(path_rev, path_node)`, transfer missing files both ways, merge metadata/user data, delete zero
    unique files.
  - `baseline_local` / `baseline_remote`: align matching paths, templates, policy, and shared-work
    metadata to the chosen baseline; move extra files on the non-baseline side into its local
    `.momo-recovery/sync/` (`reason = 'baseline_prune'`, honoring `SyncDeleteRecoveryDays`) and
    record tombstones; still merge user data via `userdata_oplog`. Over `/peer/v1`, wire payloads use
    canonical `{initialMode: "merge"|"baseline", baselineNodeId}`.
  - `StartInitialSync` re-checks expiry and `planHash` on both sides (returning **`409 plan_stale`**
    if live manifests drifted after preview; `ComputeManifestHash` excludes lazily populated
    `content_hash` to avoid false drift). After completion, `initial_dedup_done = 1` and the link
    enters normal symmetric sync.
- **Four-tier matcher & AV1 lineage (`#23`):** `peersync/dedup.go` matches files deterministically:
  1. **Tier 1 — Exact SHA-256 (`#20`):** 0-byte link.
  2. **Tier 2 — Known AV1 derivation lineage:** matches `derived_from_sha256` (primary) or
     `derived_from_sync_file_id` (secondary) when the original hash is no longer live on the AV1
     side (preserving `OptModeKeepBoth` pairs). Supersedes the peer's original into
     `.momo-recovery/sync/` (`reason = 'superseded_by_encode'`).
  3. **Tier 3 — Independent alternate encodes:** pairs unmatched files passing `identity.SameReencode`
     under one `Work` + `Edition` (sorted by duration diff, size diff, IDs) and applies one of five
     `encodeDiffPolicy` values (wire-canonicalized via `encodeDiffPolicy: "prefer_node"` +
     `encodeWinnerNodeId` for `prefer_local`/`prefer_remote`):
     - `keep_each_local` *(default in `merge`, 0 B)*: skips peer download via `sync_deferred_ops`
       (`reason = 'encode_diff_keep_local'`), excluded from `conflict_count` and due retries until
       policy changes.
     - `prefer_av1`: transfers the AV1 copy if exactly one side is `av1`/`av01`, moving the loser to
       recovery (`reason = 'encode_diff_prune'`); otherwise falls back to `keep_each_local` and emits
       `review_items` (`kind = 'encode_diff'`).
     - `prefer_local` / `prefer_remote`: transfers the chosen side and moves the loser to recovery
       (`reason = 'encode_diff_prune'`).
     - `keep_both`: transfers both under the same `Edition` (same-path collisions still route to
       `sync_path_conflict`).
  4. **Tier 4 — Unique unmatched files:** handled per the chosen initial-sync mode.
- **Recovery area retention & manual deletion:** Remote deletes and pruned copies move into
  `<libraryRoot>/.momo-recovery/sync/` tracked in `sync_recovery` (`Off / 7 / 14 / 30d`).
  `RestoreSyncRecovery` resurrects with `content_rev = deleted_rev + 1`. `PurgeExpiredRecoveries`
  skips unmounted roots; `DeleteSyncRecovery` (`DELETE /api/v1/sync/recoveries/{recoveryID}`) and
  `DeleteAllSyncRecoveries` (`POST /api/v1/sync/recoveries/delete-all`, optionally scoped by
  `libraryId` and `reason`) let users permanently delete active (`state = "active"` in
  `ListSyncRecoveries`) entries strictly inside `.momo-recovery/` before expiry after two-step
  UI confirmation, skipping offline roots (`ErrRootOffline` / `409`), marking rows `deleted`, and
  keeping `sync_file_tombstones` intact so peers never re-download removed files. Retention `0`
  deletes only when `(size, fast_hash)` is still unchanged. Deletes are tracked in
  `sync_file_tombstones` (separate from `media_files` so paths can be reused).

## Local snapshot export/import and legacy selective backup

- **Single-library `.tar.gz` snapshot & encryption (`MOMOENC1`):** `ExportMetadataBundle` and
  `ImportMetadataBundle` (`/api/v1/backup/metadata/{export,import}`) export and restore one library's
  sanitized SQLite metadata and referenced assets (including performer avatars) without overwriting
  existing files by default. An optional passphrase wraps the archive in chunked streaming
  AES-256-GCM (`MOMOENC1`, 16-byte salt, PBKDF2-HMAC-SHA256 210,000 iterations, 1 MiB frames).
- **Legacy selective backup (`backup_*`):** Existing `backup_rules`, `backup_copies`,
  `backup_metadata_snapshots`, and `restore_drills` tables are preserved intact across `media.db`
  v10 with zero wipe (`index_only`, `metadata_only`, `favorites`, `full`, `rule`). Legacy backup
  retains non-mirror delete protection (opt-in `PreviewMirrorDelete` / `ApplyMirrorDelete` into
  `.momo-trash/`), resumable `HEAD`/`PUT`/`POST /commit` SHA-256 verification (`can_backup = 1`),
  `ArchiveFileToPeer` for `OptModeArchive`, `RestoreBackupCopy` / `RestoreMetadataBundle`, and
  `RunRestoreDrill` (`VACUUM INTO` + `PRAGMA integrity_check` + remote SHA-256 sampling).

## User data op-log sync

User state (`userdata.db`) syncs via incremental logical operations (`userdata_oplog`) tracked per
peer in `userdata_peer_cursors` (`pull_perm_version`, `pull_scope_hash`, `push_scope_hash`):

- **Symmetric authorization scope:** Both sender and receiver filter every operation before
  serialization and apply. An operation is authorized only when its work belongs to a local
  non-cache library granted access (`stream`/`sync`) or is actively advertised by that peer in
  `catalog_entries`.
- **3-PC transitive replay & echo suppression:** `ApplyPeerUserdataOps` guards
  `ON CONFLICT(event_id) DO UPDATE` by `(logical_rev, device_id)` (preserving `watch_history.deleted`
  so deletes are never resurrected) and re-appends every winning remote op to `userdata_oplog` with
  its original `device_id`, `logical_rev`, and `created_at` so `A ↔ B ↔ C` converges without loops.
  Outbound paging (`handleUserdataOps` and `PushUserdataToPeer`) uses `UserdataOpsSinceExcluding` to
  suppress echoing a peer's own operations while advancing cursors cleanly past `>500` filtered rows.
- **Favorites, progress, watch history & lists:** Unfavorites write explicit tombstones
  (`value = "0"`). Progress keys per `EditionID` and `rewatch_epoch`. Watch history coalesces per
  device within 30 minutes and syncs delete tombstones (`watch_history` ops). Ratings and custom
  lists merge deterministically by logical sequence and node tie-breaker; unshared-only lists stay
  withheld until an authorized item is added.
