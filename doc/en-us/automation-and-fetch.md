# Automated Management, Fetch, and Safe Organization

Momo MyGo provides Peach-compatible metadata Fetch, a Review Queue for conflicts, a Dry Run / Undo
file organizer, a debounced filesystem stability watcher, and the Task Center — keeping `catalog.db`
strictly lightweight and credentials out of SQLite, logs, exports, and sync.

## Peach-compatible Fetch and source matrix

`internal/fetch` registers the 8-category Peach (`945ae9b` / amane `0.30.0`) source capability
matrix plus a configurable `custom` JSON catalog API category (9 default rows) in `media.db`
(`fetch_providers`):

1. **Local NFO & sidecar (`local`):** Offline-ready companion `.nfo` enrichment.
2. **Official studio catalogs (`official`):** 29 amane official manufacturer keys plus Prestige, FALENO, and DAHLIA.
3. **General metadata (`general`):** r18.dev, DMM/FANZA, AVBase, JavBus, and JavDB (rate-capped).
4. **Category-specific catalogs (`category`):** MGStage, 1pondo, and AVSOX (namespace-matched).
5. **FC2 catalogs (`fc2`):** FC2 product page, FC2CMADB, FC2PPV-DB, JAVten, and JavArchive.
6. **Optional catalogs (`amane_opt`):** FC2Club, FreeJavBT, and AIRAV (disabled by default; displayed in the UI as **Additional**).
7. **Regional catalogs (`western`):** Vixen Media Group, StashDB, and ThePornDB (disabled by default; API-key gated).
8. **Performers & identities (`people`):** Seesaa Wiki (EUC-JP decoding), av_neme, minnano-av, AVWikiDB, Instagram (`RequireHeader`), and Gfriends.
9. **Custom JSON catalog API (`custom`):** User-configurable HTTP(S) `JSONCatalogProvider` endpoints and optional API keys (plus user-added `custom_*` rows).

Rules and recent hardening enforced by `internal/fetch`:

- **Terms, honest error classification & per-site credentials:** No CAPTCHA or access-control
  bypass; no media/resource downloads. Network providers start disabled (`unverified` or
  `disabled`). HTTP `403`/`451` and bot-challenge/CAPTCHA pages map to `ErrAccessBlocked`
  (`blocked` status), separate from `ErrUnauthorized` (`401` or rejected API key) and
  `ErrMissingCredential` (unconfigured optional credential). Inside a `ChainProvider`, a single
  geo-blocked or unconfigured member does not poison the whole group when another member answers
  cleanly with `ErrNotFound`, and per-request HTTP timeouts no longer abort remaining providers
  when the caller's `context.Context` is still active. Every credential-bearing site reads strictly
  its own independent credential key (`stashdb`, `theporndb`, `dmm`, `javbus`, `javdb`, `mgstage`,
  `instagram`, `custom*`) — API keys and cookies are never shared across sites. `CheckProviders`
  (`POST /api/v1/sources/check`) runs bounded-concurrency lightweight probes against enabled
  sources (zero traffic to disabled groups or unconfigured keyed sites), records per-site status
  and latency, and persists aggregated group health. `FetchWorkWithOptions` skips enabled providers
  whose `HealthStatus` is `paused`, `rate_limited`, or `waiting_auth` (unless explicitly retried
  via `OnlyProviderID`), and `NewEngine` clears legacy `v0.1.0`/`v0.1.1` `waiting_auth` rows left
  on public groups or `western`.
- **Adapter fixes:**
  - `AmaneOfficialProvider` resolves embedded-digit prefixes via `resolveAmanePrefix`
    (`T28` → `TOSATSU`, `MEYD2` → `TAMEIKEGORO`), maps `MEYD` to `TAMEIKEGORO` (keeping
    `PPPD`/`PPPE` on `OPPAI`), and applies 5-digit CID zero-padding (`formatDMMCID`, shared with
    `dmm`).
  - `GfriendsProvider` allows up to **32 MiB** for `Filetree.json` (`doMetadataGETWithLimit`),
    strips `.jpg`/`.jpeg`/`.png`/`.webp` case-insensitively, and escapes path segments with
    `url.PathEscape` (preserving `?query` without double-escaping `%20`).
  - `StructuredHTMLProvider` returns `ErrNotFound` for 200-OK pages missing a structured title
    (reserving `ErrLayoutChanged` for malformed JSON-LD/`__NEXT_DATA__`), iterates all distinct
    performers when `QueryPerformer` is true, uses `url.QueryEscape` after `?`, and enforces
    `VerifyCodeMatch` (enabled on `javdb`, checking up to 5 `/v/...` links against the requested
    code).
- **Per-library overrides (`#13`):** `FetchOptions.LibraryID` overlays `library_fetch_providers` and
  `library_fetch_field_priorities` whenever a library sets `FetchSourceScope = "custom"` (without
  mutating global `fetch_providers` `Enabled`/`Priority`), defaults `Mode` from `lib.FetchMode`,
  prefers that library's file for local sidecars, and tags created `review_items` with `LibraryID`.
- **Cover/avatar/logo persistence & field priority:** When `DownloadMedia` is enabled,
  `DownloadImageAsset` saves covers (skipping `people` headshots), performer avatars (run after
  `UpsertWork`, 10 MiB ceiling, SHA-256 filename, atomic write), and optional studio logos when
  exposed via JSON-LD `brand.logo` / `publisher.logo` (`SetStudioLogoByName`). Supports
  `ModeFillMissing`, `ModeFields`, `ModeFullRefresh`, `OnlyProviderID`, and per-field priorities.
- **Locks, conflict detection & `UndoBatch`:** User-locked fields (`field_locks`) and reviewed works
  (`ReviewState == "reviewed"`) always win. `detectConflicts` includes `title` and `series` and skips
  locked fields (canonicalizing aliases). `UndoBatch` stores `CoverAsset`, `TranslatedTitle`, and
  `PublisherID` in `workSnapshot` and passes `WorkMetadataUpdate.ClearFields` to `UpsertWork` so
  originally empty unlocked fields are cleared on undo while respecting `field_locks` and
  `AppliedFields`.

## Safe file organization, Dry Run, and Undo

`internal/organize` renders cross-platform path templates (`{Year}`, `{Studio}`, `{Series}`,
`{Performer}`, `{Namespace}`, `{Code}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Part}`, `{Ext}`):

- **Dry Run & journal before move:** `PlanLibrary` previews every move, per-part companion sidecar,
  and same-name conflict without touching disk. `ApplyPlan` writes `organize_batches` and
  `organize_ops` first. Same-volume moves use atomic no-overwrite renames (`internal/safefs`);
  cross-volume moves copy to `.momo-part`, verify SHA-256, rename atomically, commit `media.db`, and
  only then delete the source.
- **Multi-part, case-only renames & sync propagation:** See
  [library-and-playback.md](library-and-playback.md) for deterministic multi-part (`#24`)
  disambiguation, per-part sidecars, and two-hop case-only renames. Every applied or undone move
  bumps `path_rev` + `sync_seq` (`SaveTemplate` bumps `organize_template_rev`) so paired PCs move
  locally with zero re-download (`#19`). `UndoBatch` restores videos, companions, and paths in
  reverse order without overwriting newly created files.

## Stability watcher and Task Center

- `internal/watcher` polls roots without holding `w.mu` across filesystem walks or `onReady`
  callbacks, waits for `(size, mtime_ns)` stability across quiet ticks, supports
  `RecordKnown`/`Forget` to ignore sync/organize writes, checks `safefs.CheckRootHealth` before
  reporting vanishing files after `quietPolls` absences, and skips `.`/`@`/`$RECYCLE.BIN`/
  `System Volume Information`.
- `Node.ExportLibraryNFOs` (`POST /api/v1/libraries/{libraryID}/nfo/export`) batch-exports sidecar
  `.nfo` files without overwriting by default.
- `tasks` in `media.db` tracks Scan, Import, Fetch, Organize, Sync/Backup, and AV1 jobs with
  pause/resume/cancel (`UpdateTask` preserves `progress_pct` when `< 0`; `CleanupStaleRunningTasks`
  reaps orphaned jobs on startup); `storage.RedactLog` scrubs tokens, cookies, API keys, and
  absolute/UNC user paths before persisting or displaying logs.
