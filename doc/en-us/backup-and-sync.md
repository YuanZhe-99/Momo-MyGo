# Peer sync, backup, and user data sync

Momo MyGo provides symmetric per-library × per-computer synchronization (`MyGo-MediaCore/peersync`), logical operation-log user-data synchronization (`userdata_oplog`), integrity-checked three-database local snapshots, and portable single-library `.tar.gz` metadata archives alongside non-mirror selective backup rules (`backup_*`).

## Symmetric peer sync

Sharing is configured independently for each `(library, device)` pair in `peer_library_permissions`:

| Mode | Supported devices | Behavior |
|---|---|---|
| `off` | Computers & Android | Private to this device; unshared libraries return `HTTP 403` and expose zero index rows, metadata, or files |
| `stream` | Computers & Android (`On` on mobile maps to `stream`) | Exchanges lightweight availability (`catalog.db`), on-demand metadata/covers/facets, HTTP Range playback, and authorized user data; video files stay on the host |
| `sync` | Computers only (rejected on mobile with `HTTP 400`) | Requires **mutual opt-in** (both computers select `sync`; otherwise `awaiting_peer`). Pull-based synchronization with `POST /peer/v1/sync/notify` wake-ups covering media files, sidecars, metadata, covers/avatars/logos, field locks, editions, shared review items, library organize/Fetch/AV1 policies, and user data |

### Sync requests and library selection

Selecting `Sync` for a library that has no remote library binding creates a durable sync request on the paired recipient. The request is delivered over the authenticated mTLS peer channel and remains visible after either application is restarted. The recipient receives an in-app and desktop notification, opens the request card in **Sync**, and chooses one of its own local libraries from the picker. A matching name is shown as a suggestion only. The recipient must click **Accept and sync** or **Decline**.

Acceptance records the recipient's selected library, writes a `sync` permission on both nodes with the actual `remote_library_id` values, and starts the existing initial-sync flow. When both libraries contain files, the requester sees the read-only merge or baseline preview before any file transfer or recovery action.

Until acceptance, neither side exposes the library through the sync catalog and no files are copied. Creating two libraries with the same name is unnecessary. The name is display text and the explicit recipient choice establishes the binding.

- **Logical sync identity vs. local primary keys**: Local `library_id` and `file_id` never change. Linked libraries pair through `sync_group_id` and `remote_library_id`, and synchronized files pair through `media_files.sync_file_id` (`FileRoleOriginal` or `FileRoleAV1Derivative`). Newly pulled and recovery-restored files commit `media_files`, `sync_file_id`, revisions, and `sync_seq` atomically in one SQLite transaction (`AddMediaFileWithSyncMeta`).
- **Resumable pull transfers & device-local controls**: Each node writes exclusively to its own disk and databases, pulling missing files in **8 MiB chunked `Range` requests** (`60 s` per-chunk deadline) into `<libraryRoot>/.momo-staging/` (`.part` + `.meta`) and verifying full SHA-256 before atomic publication. When a file starts with an empty hash from a fast-hash-first scan, `.meta` records the sender's verified SHA-256 digest on the first chunk so interruptions resume cleanly across restarts (and `HTTP 416` range mismatches reset and retry safely); initial sync also persists `initial_dedup_done` before pulling files so interrupted first-time passes resume directly without re-running the preview. Device-local settings in `node.json` (never synced) control `SyncDeleteRecoveryDays` (`0`, `7`, `14` default, or `30`), `SyncPauseWhilePlaying` (default `true`, pausing between chunks during active local playback), and `SyncRateLimitBps` (`0` = unlimited).
- **Live bidirectional progress & cancellation**: Both receiving (pulling) and sending (uploading) computers track live file counts, byte progress, rolling throughput, resume indicators, and privacy-safe basenames (`Node.SyncProgress` / `SubscribeSyncProgress`, `GET /api/v1/sync/progress`, and `transfers` in `GET /api/v1/sync/overview`). Receiving passes reconcile Task Center `sync` jobs and can be stopped cleanly via `CancelPeerLibrarySync` (`POST /api/v1/sync/libraries/{libraryID}/peers/{nodeID}/cancel`) or Task Center cancellation while preserving `.part` files on disk for later resume.
- **Downgrade & revocation safety**: Switching `sync → stream` or `off`, or revoking a peer, leaves all previously synchronized local library files intact while clearing remote caches, cursors, and temporary offline copies.

## Zero re-transfer organize and initial dedup

- **Zero-byte organize propagation**: Because synchronized files track `sync_file_id` and SHA-256 rather than path strings, applying or undoing an organize batch bumps `(path_rev, path_node)` via a Lamport clock (tie-broken deterministically by `(rev, nodeID)`) and notifies peers to perform **0-byte local atomic renames** (`MyGo-MediaCore/safefs`). Multi-file swap cycles (`a.mkv ↔ b.mkv`) journal through `sync_move_journal` (`RecoverMoveJournal` on startup), case-only renames use two-hop atomic moves, and OS-incompatible filenames or distinct-file path collisions route safely to device-local `review_items` (`sync_path_conflict`) without overwriting anything.
- **Zero-byte pre-existing copy deduplication**: When two computers already hold identical files, they exchange `(size, fast_hash)` manifests first (`POST .../fingerprint-index`) and query full SHA-256 digests lazily only for matching candidates (`POST .../hashes`, `<= 50` per batch). Verified byte-identical copies unify under a commutative `min()` ID lattice and align relative paths locally with **0 bytes** transferred over the network.

## Library-delete and root-error guard

- **Zero tombstones on storage faults**: Deleting a synced library, or hitting a missing root folder, permission/I/O failure, `.momo-root-id` marker mismatch, empty mountpoint, or mass-deletion threshold (`(prior >= 10 && vanished*2 >= prior) || (prior >= 3 && vanished == prior)` with zero subdirectory walk errors), emits **zero** `sync_file_tombstones` and never deletes files on disk.
- **Persistent `paused_warning` & `HTTP 423 Locked`**: Outages record a durable row in `sync_library_guards` (kept independent of `libraries` foreign keys so `library_removed` notices still reach offline peers when they reconnect), halting sync for that library, notifying bound peers via `POST /peer/v1/sync/guard`, and replying `HTTP 423 Locked` until manually resolved. Other healthy peer links (`B ↔ C`) continue uninterrupted.
- **Explicit manual resolution**: Sync never auto-resumes on process restart, peer reconnect, or drive remount. Users explicitly run `ResumeLibrarySync` (re-verifying `CheckRootHealth`, with optional `NewRootPath`, `AcceptEmptyRoot`, or `AcceptMassDelete`), `ResolveRemovedLibrary` (`unlink` or `rebind`, both preserving existing files), or `UnlinkPeerLibrary`.

## Initial sync strategy and alternate encodes

- **Previewed initial-sync plan**: When a newly linked (or rebound) `sync` pair has files on both computers (`initial_dedup_done == 0`), sync waits in `awaiting_initial_plan` (if either library is empty, `merge` starts automatically). `PlanInitialSync` builds a read-only preview (30-minute TTL) sharing the exact matcher used at execution:
  - `merge` *(default)*: Links byte-identical files with 0-byte transfer, aligns paths by winning `(path_rev, path_node)`, transfers unique files in both directions, merges metadata and user data, and removes zero unique files.
  - `baseline_local` / `baseline_remote`: Aligns paths, templates, policies, and shared-work metadata to the chosen baseline computer, moves extra files on the non-baseline computer into its local `.momo-recovery/sync/` (`reason = 'baseline_prune'`), and merges user data via `userdata_oplog`.
  - `StartInitialSync` verifies `planHash` on both sides and returns `HTTP 409 plan_stale` if either manifest changed after preview.
- **Four-tier file matcher & AV1 lineage**:
  1. **Exact SHA-256**: 0-byte link.
  2. **AV1 derivation lineage**: Matches `derived_from_sha256` or `derived_from_sync_file_id` when the original was replaced by verified AV1, moving the peer's superseded original into `.momo-recovery/sync/` (`superseded_by_encode`).
  3. **Same-cut alternate encodes**: Pairs unmatched files satisfying `identity.SameReencode` under one `Work` + `Edition` according to `encodeDiffPolicy`: `keep_each_local` (default in `merge`, 0 bytes transferred via `sync_deferred_ops`), `prefer_av1`, `prefer_local`, `prefer_remote` (moving the unselected encode to `.momo-recovery/sync/`), or `keep_both`.
  4. **Unique files**: Transferred or pruned per the chosen initial-sync mode.
- **Recovery area retention & cleanup**: Remote deletions and superseded files move into `<libraryRoot>/.momo-recovery/sync/` (`sync_recovery`, retained for `SyncDeleteRecoveryDays`: `Off / 7 / 14 / 30d`), restorable in one click via `RestoreSyncRecovery`. Expired items purge only while the root is mounted; users can also permanently remove active recovery files early after two-step confirmation (`DELETE /api/v1/sync/recoveries/{recoveryID}` or scoped `POST .../delete-all`) while retaining `sync_file_tombstones` so deleted files are not re-pulled.

## Local snapshot export/import and legacy selective backup

- **Single-library `.tar.gz` metadata archives (`MOMOENC1`)**: `ExportMetadataBundle` and `ImportMetadataBundle` (`/api/v1/backup/metadata/{export,import}`) stage and validate a scoped SQLite snapshot (`VACUUM INTO` + `foreign_key_check` + `integrity_check`) for a single library with portable `root://N` root slots and referenced covers/avatars/logos (omitting unselected libraries, peer credentials, and local transfer queues, and cleanly retiring any prior private userdata file when re-exporting without user data). Restores honor local `field_locks` and reviewed non-empty metadata without overwriting existing files, and optional passphrase protection encrypts the stream with chunked AES-256-GCM (`MOMOENC1`, 16-byte salt, PBKDF2-HMAC-SHA256 210,000 iterations, 1 MiB frames).
- **Selective backup rules (`backup_*`)**: Supports `index_only`, `metadata_only`, `favorites`, `full`, and `rule` backup jobs to `can_backup`-authorized peers with SHA-256 verification, loop-prevention origin tracking, non-mirror deletion semantics (optional confirmed `mirror_delete` moves target copies into recoverable `.momo-trash/`), peer archiving (`ArchiveFileToPeer`), and non-destructive `RunRestoreDrill` verification.

## User data op-log sync

Private user state (`userdata.db`) synchronizes across computers and Android devices via `userdata_oplog` and `userdata_peer_cursors`:

- **Symmetric per-library authorization**: Both sender and receiver filter every operation before sending and before applying; an operation is permitted only when its work belongs to a local non-cache library shared with that peer (`stream` or `sync`) or is actively advertised by that peer in `catalog_entries`.
- **Transitive multi-device convergence**: `ApplyPeerUserdataOps` reconciles operations by `(logical_rev, device_id)` and rewatch epoch (keeping independent session history events without rewinding newer resume positions, and never resurrecting deleted history tombstones), re-appending winning remote operations with their original provenance so `A ↔ B ↔ C` topologies converge while `UserdataOpsSinceExcluding` suppresses outbound echoes across arbitrarily large filtered pages.
