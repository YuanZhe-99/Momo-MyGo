# Automated Management, Fetch, and Safe Organization

The shared `fetchcore` engine manages limits, challenge pauses, field merging and undo. The application supplies authorized adapters and per-site credential aliases. A return to a known file signature resets the stability counter. A newer `RecordKnown` or `Forget` wins over an in-progress walk.

Momo MyGo provides Peach-compatible metadata Fetch, a Review Queue for conflicts, a Dry Run / Undo
file organizer, a debounced filesystem stability watcher, and the Task Center — keeping `catalog.db`
strictly lightweight and credentials out of SQLite, logs, exports, and sync.

## Peach-compatible Fetch and source matrix

`internal/momo/providers` registers the 8-category Peach (`945ae9b` / amane `0.30.0`) source capability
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

Rules and recent hardening enforced by `internal/momo/providers`:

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
- **Background auto-fetch & speed profiles:** Device-local settings persisted in `node.json`
  (`FetchBackgroundEnabled`, default `true`; `FetchSpeed`, normalized to `gentle` / `balanced` /
  `fast`, default `balanced`) are managed via `Node.UpdateDeviceFetchSettings` and
  `GET`/`PUT /api/v1/sources/device-settings`. `FetchSpeedSpec` maps `gentle` to `1500 ms` per host
  (concurrency `1`), `balanced` to `750 ms` (concurrency `2`), and `fast` to `350 ms` (concurrency
  `4`), updating the shared `HostRateLimiter` immediately and sizing the bounded worker pool in
  `runFetchIDsWithOptions`. For non-offline libraries opted into `AutoFetch`, background fetch runs
  periodically (`runBackgroundFetchLoop`, 15 min interval with 10 min per-library cooldown after a
  5 s startup delay), after `ScanLibrary` adds new works, when `watcher` detects new files, and when
  `AutoFetch` transitions `false → true`. Each batch queries only
  `Store.ListLibraryMissingMetadataMediaIDs` (capped at 100 works) filtered by
  `Engine.FilterUncachedMediaIDs`, skipping libraries with no enabled healthy online provider or an
  already-active fetch task so zero empty tasks or unsolicited requests are created.
- **User-assisted human verification (no bypass):** `doMetadataGETWithLimit`,
  `StructuredHTMLProvider`, and `probeSite` classify `Cf-Mitigated: challenge` and interactive
  CAPTCHA/verification pages as `*ChallengeError` (wrapping `ErrAccessBlocked` with
  `IsChallenge: true` and the target URL), recording an in-memory `PendingChallenge` per site and
  skipping challenged sites in `ChainProvider` (`ShouldSkipSite`) so healthy siblings keep running.
  When a batch encounters a new challenge and no other enabled online provider can make progress,
  the task auto-pauses with detail `verification_required`. Users can open the validated `http(s)`
  URL in their own browser (`mygo.Shell.OpenExternal`), complete verification themselves, optionally
  paste a session cookie stored strictly in the OS keychain (`fetch:<siteID>`, loaded for all
  built-in sites on startup), and call `Node.ResolveFetchChallenge` (or `Node.SkipFetchChallenge`)
  via the UI or `GET /api/v1/sources/challenges`, `POST /api/v1/sources/challenges/{siteID}/resolve`,
  and `POST /api/v1/sources/challenges/{siteID}/skip`. Optional-cookie or public sites returning
  HTTP `401` without a configured credential map to `blocked` rather than `waiting_auth`.
- **Locks, conflict detection & `UndoBatch`:** User-locked fields (`field_locks`) and reviewed works
  (`ReviewState == "reviewed"`) always win. `detectConflicts` includes `title` and `series` and skips
  locked fields (canonicalizing aliases); `currentFieldMap` includes `translated_title` and `tags`
  alongside core fields, and `Node.ResolveReviewItem` also applies `translated_title`. `UndoBatch` stores `CoverAsset`, `TranslatedTitle`, and
  `PublisherID` in `workSnapshot` and passes `WorkMetadataUpdate.ClearFields` to `UpsertWork` so
  originally empty unlocked fields are cleared on undo while respecting `field_locks` and
  `AppliedFields`.

## Safe file organization, Dry Run, and Undo

`MyGo-MediaCore/organize` renders cross-platform path templates (`{Year}`, `{Studio}`, `{Series}`,
`{Performer}`, `{Namespace}`, `{Code}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Subtitle}`,
`{Part}`, `{Ext}`), omitting empty optional tags (`{Edition}` for generic `Original`/`Standard`/
`Default`, `{Resolution}`, `{Subtitle}`, `{Part}`) together with enclosing empty brackets and
adjacent dangling separators (`-`, `_`, `.`, spaces), while supporting per-library
`UnknownYearLabel` (default `"Unknown Year"`) and `PartFormat` (`cd`, `num`, `num2`, `part`):

- **Dry Run, recovery exclusions, journal & live progress:** `PlanLibrary` previews every move,
  per-part companion sidecar, and same-name conflict without touching disk, excluding files inside
  internal managed directories (`.momo-recovery`, `.momo-trash`, `.momo-archive`, `.momo-staging`)
  and stale rows pointing to absent files held in active `sync_recovery` / `optimizer_recovery`.
  `ApplyPlan` (delegating to `ApplyPlanWithProgress`) writes `organize_batches` and `organize_ops`
  first, re-checks internal/recovery paths and skips files already moved to recovery, removed, or
  marked unavailable since preview (`skipped_recovery` / `skipped_removed`) without counting them as
  failures. Same-volume moves use atomic no-overwrite renames (`MyGo-MediaCore/safefs`); cross-volume
  moves copy to `.momo-part`, verify SHA-256, rename atomically, commit `media.db`, and only then
  delete the source. `ApplyLibraryOrganizePlan` notifies subscribers immediately on task creation,
  emits throttled `ApplyProgress` updates (`0–99%` during moves/sidecar sync, `100%` on completion)
  with pause/cancel support (`cancelled` status on `context.Canceled`), and the desktop **Organize**
  view displays a live `scanBar` progress meter while clearing stale preview plans after duplicate
  cleanup, part reassignment, recovery restore, or missing-file pruning.
- **Automatic organization & confirmation toggle:** Once a library has formally entered Organize
  mode (`organize_confirmed == 1` after its first explicit Apply), `Node.triggerAutoOrganize`
  (coalesced per library, serialized against manual Apply/Undo via `orgOpMu`) runs automatically
  whenever the stability watcher settles new/changed files, `ScanLibrary` adds or updates files,
  Fetch/Import/manual metadata edits update a work, a pending review item is resolved, or organize
  template/folder settings are saved — including uncoded/`local` files whenever `MissingCodeFolder`
  is configured (leaving it blank still skips them) and relocating previously synced files after
  local metadata or rule edits so peers perform 0-byte moves via `path_rev`. Setting the per-library
  `OrganizeConfirmChanges` switch (`libraries.organize_confirm_changes`, default `false`, also on
  `PATCH /api/v1/libraries/{libraryID}`) suppresses automatic moves and instead waits for explicit
  Apply. On the desktop **Organize** view, opening the page, switching libraries, enabling Organize
  mode, or saving rules while awaiting confirmation automatically refreshes the preview using
  `Node.PlanLibraryOrganizePreview` (honoring unsaved `UnknownYearLabel` and `MissingCodeFolder`
  inputs), and `org-apply` stays enabled whenever no preview is loaded or inputs have unsaved edits
  (saving dirty inputs and either showing the preview for confirmation or applying immediately).
  `UndoOrganizeBatch` never triggers auto-organize.
- **Multi-part, case-only renames & sync propagation:** See
  [library-and-playback.md](library-and-playback.md) for deterministic multi-part (`#24`)
  disambiguation, per-part sidecars, and two-hop case-only renames. Every applied or undone move
  bumps `path_rev` + `sync_seq` (`SaveTemplate` bumps `organize_template_rev`) so paired PCs move
  locally with zero re-download (`#19`). `UndoBatch` restores videos, companions, and paths in
  reverse order without overwriting newly created files.

## Stability watcher and Task Center

- `MyGo-MediaCore/watcher` polls roots without holding `w.mu` across filesystem walks or `onReady`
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
