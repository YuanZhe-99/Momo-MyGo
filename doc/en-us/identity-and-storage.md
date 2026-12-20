# Identity and storage

`media.db` migration 18 appends an independent download grant and [local transfer tables](downloads.md). It leaves existing identity, edition and file associations intact.

The host supplies `momo:work:v1:` and `momo:root:v1:`. The v1 duplicate API still uses `cutProfile` and `Censor`. An upgrade from schemas 3/16/5 preserves random IDs, relationships, progress, field locks and root markers. The v17 media migration adds `works.domain_meta_json` (default `{}`) and `unit_kind` / `unit_index` (defaults `feature` / `0`) for editions and files. `WorkFilter.HasFilesOnly` remains opt-in. Existing installations require an integrity-checked `VACUUM INTO` snapshot before pending migrations. A failed upgrade restores the previous set. An interrupted one restores it at next open using `db/.schema-upgrading`.

Momo MyGo separates **Work** (`MediaID`), **Edition** (`EditionID`), and **MediaFile** (`FileID`),
and isolates data across three physical SQLite databases (`modernc.org/sqlite`, pure Go,
`CGO_ENABLED=0`) plus a local `assets/` directory.

## Identifiers, code normalization, and re-encode matching

- Every ID (`MediaID`, `EditionID`, `FileID`, `NodeID`, `LibraryID`, `SyncFileID`) is a 32-character
  lowercase hexadecimal string validated at API and peer boundaries (`identity.ValidID`).
- **`avidentity.ParseCode` (`#24`):** Folds full-width ASCII characters, uses ASCII non-alphanumeric
  boundaries (not `\b`, so `_` separates tokens cleanly), prioritizes separated codes before compact
  codes, masks brackets with fallback to the full folded string, and classifies codes into canonical
  namespaces (`std`, `fc2`, `uncensored`, `local`). Separated standard codes accept **2–8 digits**
  (for example `XX-1234565`, plus uncensored/multi-segment forms such as `XXX-AV-12345`, `MKBD-S123`,
  `H4610-KI1234` (up to 10 letters), `SKY-HD-123` (`SKYHD-123`), `HEYZO_HD_1234`, `S-CUTE-123`,
  and `KIN8TENGOKU-1234`); Unicode dash variants (`‐`, `‑`, `‒`, `―`, `−`) fold to `-`; compact codes stay 3–6 digits (skipping
  `VR180`/`VR360`/`MKX200`). `WWW`/`HTTP`/`HTTPS` are denied unconditionally, and dot-preceded
  domain TLD labels (`COM`, `NET`, `ORG`, `XYZ`, `TOP`, `VIP`, `INFO`, `CC`, `CN`, `JP`, `ME`,
  `IO`, `GG`, `LA`, `CO`, such as `site.com-01` or `site.org-01`) are skipped so site prefixes
  never hijack parsing while standalone studio prefixes such as `ORG-101` remain valid.
  Multi-letter attached trailing suffixes directly after digits (such as `UC`, `CU`, `CH`, `RM`,
  `VR`, `FHD`, `UHD`, `SUB`, `ENG`, `JPN`, `HEVC`, `AVC`, `RAW`, `CD1..9`, `PT1..9`, `PART1..9`,
  `Uncensored`, `UncensoredLeak`, `Leak`, `Leaked`, `Decensored`, `Uncut`) are
  recognized alongside single-letter suffixes, `ParseCodeFromRelPath` walks ancestor folders up to
  the library root when the basename has no code, and `isMediaExt` covers `.flv`, `.rmvb`, `.vob`,
  `.mpg`, `.mpeg`, and `.3gp`. After matching a canonical code, `ParseCode` extracts trailing multi-part numbers across repeated
  separators (`-`, `--`, `_`, `__`, `_-`, `.`, whitespace): explicit `(?:cd|disc|part|pt)` and bare
  numeric suffixes `1..99` or `(2)` (including around trailing tags such as `_C`/`-C`/`_UC`/`_4K`),
  without misreading date-code second segments (`010123-001`), years (`-2024`), resolutions, frame
  rates, codecs, or subtitle/censor tags. `FormatPartTag` emits canonical `cd1`, `cd2`, … tags.
- Works with a recognized `(namespace, normalizedCode)` derive a deterministic `MediaID`
  (`identity.MediaIDForCode`) so independent nodes deduplicate without a central server. Unmatched
  local files receive random `MediaID`s (`identity.NewLocalMediaID`).
- **Timeline & same-cut alternate-encode matching (`#23`):**
  - `TimelineToleranceMs(aMs, bMs)` returns `clamp(min(aMs, bMs)/200, 5000, 30000)` (0.5% of the
    shorter duration, bounded to `[5 s, 30 s]`).
  - `ExtractCutProfile` inspects `CutProfile{Variant, Cut, Projection}` (stripping the matched code
    first while honoring attached suffixes such as `UC`/`UncensoredLeak`/`RM`/`VR` so `VR-001`/
    `DC-001`/`SP-042` never false-trigger; leaving Chinese-subtitle markers like `-C`/`-CH`/`-SUB`
    blank while recognizing compound and CJK markers such as `UncensoredLeak`, `無碼`, `流出`,
    `無修`, `破壞`, `破壊`, `去碼`, `歩兵`, and keeping `uncensored`/
    `decensored`/`reduced_mosaic`/`directors_cut`/`vr`/`3d` strict). `ExtractReleaseTraits` extracts
    supplementary non-timeline flags (`ReleaseTraits{Special, ChineseSub}`) for edition
    labeling (`Uncensored Leak`) and UI chips without altering `CutProfile` timeline equality.
    `CutKindForProfile` maps profiles to `CutDirectorsCut`, `CutUncut`, `CutOther`, or `CutStandard`.
  - `NormalizeLocalStem` normalizes codeless `NamespaceLocal` filenames by stripping bracketed tags
    and delimited codec/resolution/audio/subtitle/container tokens, rejecting stems shorter than 3
    runes or generic names (`video`, `movie`, `clip`, `sample`, etc.).
  - `SameReencode(a, b FileIdentity)` requires both durations `> 0`, matching `PartNumber` and
    normalized `PartCount`, compatible `CutKind`, strict `ExtractCutProfile` equality, matching work
    (`MediaID` or non-empty `NormalizeLocalStem`), and duration delta within `TimelineToleranceMs`.
  - `SameTimeline(a, b Edition)` uses `TimelineToleranceMs` and compares `ExtractCutProfile` when
    both edition labels are non-empty.
- **AV1 derivation lineage:** `identity.MediaFile` and `media_files` record `derived_from_sha256`
  and `derived_from_sync_file_id` (plus partial index `idx_media_files_derived_sha`) across
  `replace`/`archive`/`keep_both`, cleared on `RestoreOriginal` and rollback.

## Three-database isolation

All schema migrations are **additive and zero-wipe** (current versions: `catalog.db` **v3**,
`media.db` **v18**, `userdata.db` **v5**):

| Database | Current version & contents | Boundary contract |
|---|---|---|
| `catalog.db` | **v3:** `catalog_entries` (+`sync_group_id`), `idx_catalog_node_lib`, `idx_catalog_sync_group`, `peer_cursors`, `node_seq`, `catalog_fts` | Identity and availability only; zero title, cover, synopsis, or file path columns (`TestCatalogSchemaBoundary`) |
| `media.db` | **v18** · `libraries` (+sync/template/fetch/policy cols, `organize_confirmed`, `organize_confirm_changes`, `unknown_year_label`, `missing_code_folder`, `part_format`), `library_roots` (+marker cols), `works` (+`metadata_node`, `sync_seq`, `idx_works_cover_asset`, `domain_meta_json`), `work_field_revs`, `field_locks`, `editions`, `review_items`, `studios` (+`logo_asset`), `performers` (+`avatar_rev`, `avatar_node`), `media_files` (+sync cols, `fast_hash`, `missing_streak`, `derived_from_sha256`, `derived_from_sync_file_id`), `sync_file_tombstones`, `media_sidecars`, `sync_seq_counters`, `paired_peers` (+`device_kind`, `addresses_json`), `peer_library_permissions` (+sync cols, `can_download`), `download_tasks`, `download_outbox`, `download_targets`, `download_files`, `sync_peer_library_state`, `sync_deferred_ops`, `sync_recovery`, `sync_move_journal`, `sync_library_guards` (no FK to `libraries`), `library_fetch_providers`, `library_fetch_field_priorities`, `optimizer_policies` (+`encode_locally`, `worker_node_ids_json`, `policy_rev`, `policy_node`), preserved legacy `backup_*` / `restore_drills`, `works_fts` | User-locked fields take priority over Fetch, import and sync. Scoped metadata exports omit device-local transfers, grants, sync state, recovery records, journals and guards. |
| `userdata.db` | **v5:** `favorites`, `edition_progress`, `watch_history` (+`deleted`, `logical_rev`, `updated_at`, `idx_watch_history_dev_played`), `custom_lists`, `userdata_oplog`, `userdata_peer_cursors` | Private user state; progress keyed strictly by `EditionID`; explicit unfavorite and watch-history delete tombstones |

## Watch history coalescing and 3-PC replay

- The `userdata.db` v5 migration collapses consecutive pre-existing `watch_history` rows within 30
  minutes per device (excluding `imp:%` imports) via `LEAD` and adds `deleted`, `logical_rev`, and
  `updated_at`.
- `RecordEditionProgress` delegates to `RecordEditionProgressWithOpts`: skips unchanged writes
  unless `ForceFlush`, coalesces into the latest active `watch_history` row for the same
  `(device_id, media_id, edition_id)` within 1,800 s (excluding `imp:%`, bumping `logical_rev`),
  guards `rewatch_epoch`/`play_count` against rapid same-session scrubbing, and throttles
  `userdata_oplog` emission to first record, completion/rewatch/`play_count` change, new session,
  `ForceFlush`, `|delta| >= 15 s`, or `dt >= 30 s`.
- `ListWatchHistory` filters `deleted = 0`; `DeleteWatchHistoryEntry` and `ClearWatchHistory` write
  tombstones and `watch_history` oplog entries. `ApplyPeerUserdataOps` guards updates with
  `(logical_rev, device_id)` (never resurrecting `deleted = 1` rows on `edition_progress` ticks) and
  re-appends winning remote ops with original `device_id`/`logical_rev`/`created_at` for 3-PC
  transitive replay; `UserdataOpsSinceExcluding` suppresses outbound echoes.

## Default storage locations

`config.DefaultDataDir(profile)` resolves the node data directory via `os.UserConfigDir()`
(with `--profile <name>` or `MOMO_MYGO_PROFILE=<name>`, the folder becomes `Momo-MyGo-<profile>`):

| Platform | Default `<dataDir>/db/` path |
|---|---|
| Windows | `%AppData%\Momo-MyGo\db\{catalog.db,media.db,userdata.db}` |
| macOS | `~/Library/Application Support/Momo-MyGo/db/{catalog.db,media.db,userdata.db}` |
| Linux | `$XDG_CONFIG_HOME/Momo-MyGo/db/` (default `~/.config/Momo-MyGo/db/`) |
| Android | `<filesDir>/Momo-MyGo/db/` under `com.yuanzhe.momomygo`. MyGo sets `XDG_CONFIG_HOME` to the app's `filesDir`. |

Cached covers, performer avatars, and studio logos live under `<dataDir>/assets/` while a library is
in `index_only` mode or before its first successful organize apply (`organize_confirmed = 0`). Once
the user formally enters Organize mode via `ApplyLibraryOrganizePlan` (`SidecarsInLibrary()`),
per-work `<stem>.nfo` and `<stem>-poster.<ext>` sidecars are written beside each work's primary
video file and the `<dataDir>/assets/` cover copy is deleted after SHA-256 verification (only when
no performer/studio, index-only/unconfirmed library, or unmigrated work still references it).
`Store.ResolveAssetPath` (used by `Node.CoverAssetPath` and metadata bundle export) transparently
falls back from `<dataDir>/assets/` to the root-bounded companion cover without storing host paths
in `works.cover_asset`.

## Snapshots, reconciliation, and revocation

- `Store.SnapshotAll` creates consistent backups of all three databases with `VACUUM INTO` and
  checks `PRAGMA integrity_check` on each output file; live `.db` files are never copied directly.
  Before running pending schema migrations, `storage.Open` runs `backupExistingBeforeMigrate` into
  `<dataDir>/upgrade-backup-pre-migrate/` opening source databases via a single non-`query_only`
  connection (`sqliteDSN(p, false)`, zero writes to source) so SQLite `VACUUM INTO` succeeds cleanly.
- **Local export & staged restore:** `Node.ExportLocalDBSnapshot` (`POST /api/v1/backup/snapshots/export`)
  exports all three databases via `VACUUM INTO`. `Node.StageLocalDBRestore`
  (`POST /api/v1/backup/snapshots/restore`) validates with `storage.ValidateSnapshotDir`, saves a
  safety backup to `<dataDir>/upgrade-backup-pre-restore/`, and stages files into
  `<dataDir>/.pending-db-restore/` so `core.Open` applies them via `ApplyPendingDBRestore` before
  opening SQLite handles. `Node.DeleteLocalDBSnapshot` (`DELETE /api/v1/backup/snapshots/{name}`)
  and `Node.PruneLocalDBSnapshots` (`POST /api/v1/backup/snapshots/prune`) remove strictly validated
  single-segment `upgrade-backup-*` directories under `<dataDir>` (rejecting symlinks and path
  traversal).
- On startup, `Store.ReidentifyUncodedWorks` performs a fast DB-only pass over uncoded works
  (excluding `pending` review items and works with `"code"` locked) and migrates works whose
  `media_files.rel_path` entries agree on a single canonical `(namespace, code)` via
  `Store.ReassignWorkIdentity` (updating `editions` and `media_files` before `external_identities`
  so `trg_ext_id_edition_upd` succeeds for Peach/Jellyfin-imported rows with non-empty `edition_id`,
  preserving metadata, covers, relations, locks, editions, `file_id`, sync tombstones/recoveries,
  and user data via `PRAGMA defer_foreign_keys = ON` and `RemapUserdataIDs`). `UpsertWork` honors
  the `"code"` field lock for non-user sources. `Store.CanonicalizeCodedWorks` merges any drifted
  coded works whose `media_id` differs from `identity.MediaIDForCode` (including legacy
  `namespace = "local"` rows and cross-namespace duplicates), `Store.ConsolidateAllMultiPartWorks`
  and `Store.ConsolidateMultiPartEditions` backfill missing `part_number` values and merge
  compatible single-profile multi-part editions into one `CutSegmented` edition, and
  `Store.MergeWorks` provides explicit lossless manual merging. `Store.ReconcileCatalog` then repairs `media.db` <-> `catalog.db` drift via an O(N) bulk
  diff (marking local catalog rows with 0 `media_files` deleted and syncing `sync_group_id`),
  `DeleteMediaFile` calls `MarkLocalCatalogDeleted` when the last file is removed,
  `CleanupStaleRunningTasks` clears orphaned running tasks, and `UpdateTask` preserves
  `progress_pct` when passed `< 0`. `Store.RevokePeer` purges a revoked node's catalog entries,
  cursors, metadata cache, and offline cache records cleanly.
