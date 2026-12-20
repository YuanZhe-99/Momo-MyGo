# Peach, Jellyfin, and Local Unified Migration

Momo MyGo's migration engine (`internal/momo/migrate`) performs strictly read-only, idempotent imports
that merge a single **`Peach Data`** folder, Jellyfin user state, and locally indexed media files
without modifying any source system.

## Single `Peach Data` folder connector (`#15`, `#16`)

- **Discovery (`DiscoverPeach`):** Accepts a `Peach Data` root directory, its `database/` folder, or
  a direct `ledger.db` path (preserving the legacy `PeachDBPath` JSON alias alongside
  `PeachDataPath`). Returns counts of assets, excluded rows, covers, front covers, posters,
  snapshots, avatars, playlists, watch-later items, folder categories, profiles, libraries,
  suggested mappings, and warnings.
- **Allowlisted zero-dependency `config.toml` parser:** Reads only `[directories]` (rejecting `..`
  or paths escaping the selected root), `[media.library_catalog.*]`, `[media.storage_roots.*]`, and
  legacy `[media.locations]`, `[media.mounts]`, and `[media.libraries]` to map Peach's Windows-style
  stored paths to host paths. **`[tunnel].token` is never read or logged.** Strictly ignores
  `secrets/`, `ledger.pre-*.db*`, `config.previous.toml`, `logs/`, `tools/`, `review/`,
  `generated/covers/.user-cover-originals/`, and `*.rule`/`*.lock`/`*.tmp*`.
- **WAL-safe temporary snapshot & schema reading:** Copies `database/ledger.db` (plus `-wal` /
  `-journal` when present) into a temporary snapshot opened strictly read-only (`mode=ro` +
  `PRAGMA query_only = ON`; structured `ErrPeachDBBusy` / `ErrPeachDBNotFound`). Filters active
  videos (`medium = 'video' AND disposal IS NULL AND location != 'online'`) and remains compatible
  with Peach `0060` and legacy schemas.
- **Rating & playback progress fidelity:**
  - **Rating scale (`0–100` → `1–5`):** Peach stores `0–100` (`NULL` = unrated; 1★=20 … 5★=100).
    Values `> 5` normalize via `clamp(round(min(r, 100) / 20), 1, 5)`; values `0 < r <= 5` preserve
    legacy 1–5 fixtures.
  - **Progress precedence:** Reads `activity_event` (latest `ORDER BY occurred_at DESC, id DESC`),
    falling back to `leave_ratio * duration`, then `watch_ratio * duration`, preserving timestamps
    via `ImportEditionProgressAt`.
- **Entities, categories & lists:** Imports performers (with aliases via `AddEntityAliasByName`),
  tags, folder categories, collections/playlists, favorites/notes, and watch-later items
  (`WatchLaterListName`, default `"Watch Later"`), using `EnsureCustomListByName` and
  `AddCustomListItemIfAbsent` (no `userdata_oplog` churn when already present).
- **Full `generated/` artwork & `.img` avatars:** Copies JPEG/PNG/WebP/GIF assets verbatim from
  `generated/covers/<key>.jpg`, `generated/covers/front/<key>.jpg`, `generated/cover-thumbs/*.webp`,
  and `generated/posters/<asset_id>_4.jpg` (`_0`..`_8`). Skips JavDB covers when
  `<key>.scraping.json` lacks `watermarked: true`. When falling back to `generated/snapshots/...`
  3×3 tiled contact sheets, crops the center cell `(w/3, h/3, 2w/3, 2h/3)` in pure Go
  (JPEG/PNG/GIF). Imports performer avatars from `generated/avatars/performer-<id>.img` (literal
  `.img` extension; MIME detected from magic bytes with `.img.ct` sidecar fallback, or
  `avatar-thumbs/*.webp`; never confused with `<asset_id>.jpg` 160×160 video-frame crops). Imports
  studio logos from `generated/logos/` (matching Peach's Unicode `logo_key` rule, selecting the
  largest bitmap variant across `<key>.logo.img`, `<key>.img`, `<key>.icon.img`, or
  `.png`/`.jpg`/`.webp`/`.gif`, with `generated/avatars/studio-<id>.img` fallback) into
  `studios.logo_asset` — the repository never bundles third-party studio logo assets. Supports
  optional secondary synopsis fallback from `sources/library-metadata/<code>-<source>.json`.

## Jellyfin REST connector

- **Connection test (`TestJellyfin` / `POST /api/v1/migrate/jellyfin/test`):** Verifies server
  reachability (best-effort `GET /System/Info/Public`), resolves the session/user, and checks
  read-only item access (`Limit=0&EnableTotalRecordCount=true`) returning `ServerName`,
  `ItemCount`, and `FavoritesCount` (or structured `ErrJellyfinInvalidCredentials` /
  `ErrJellyfinAccessDenied` / `ErrJellyfinUserLookupDenied` / `ErrJellyfinUserNotFound` /
  `ErrInvalidJellyfinURL`) without persisting credentials or serializing `AccessToken` in JSON.
- **Username + password sign-in & API-key lookup:** All requests send the standard
  `Authorization: MediaBrowser Client="Momo MyGo", Device="Momo MyGo", DeviceId="momo-mygo-import", Version="..."`
  header (with `Token` and `X-Emby-Token` when authenticated) so Jellyfin reuses one device entry.
  By default in the UI (and when `UsePassword` is true or `Password` is supplied without `Token`),
  Momo MyGo signs in via `POST /Users/AuthenticateByName`, which works for both admin and non-admin
  accounts (including hidden users) and returns `AccessToken` plus `User.Id` directly. In API-key
  mode, if `JellyfinOptions.UserID` is not a 32-hex UUID (ignoring `-`), it resolves via
  `GET /Users`, falling back to `GET /Users/Me` and `GET /Users/Public` on `401`/`403` (returning
  `ErrJellyfinAccessDenied` when both `/Users` and `/Users/Me` return `401`, or
  `ErrJellyfinUserLookupDenied` on `403`). Passwords and tokens stay in memory only; URLs must use
  `http`/`https` and strip userinfo before logging.
- **Non-blocking fallback alongside Peach:** When both a `Peach Data` source (loaded cleanly) and a
  Jellyfin server are configured, a non-cancellation Jellyfin failure during `Preview` or `Apply`
  no longer blocks Peach: `PreviewReport` sets `JellyfinSkipped`, `JellyfinErrorCode`, and a
  redacted `JellyfinError` / warning while continuing with Peach (the Import wizard skips Jellyfin
  during `Apply` when it was skipped in the previewed step). Jellyfin-only runs still return the
  error directly.
- **Deterministic parsing, pagination & primary covers:** Sorts `ProviderIds` keys before parsing
  codes (skipping pure-numeric `Tmdb`/`Tvdb`/`Imdb` IDs), paginates with
  `SortOrder=Ascending&EnableUserData=true` and per-ID deduplication, parses RFC 3339
  `UserData.LastPlayedDate` into `ImportEditionProgressAt`, and when `ImportCovers` is enabled and
  no local/Peach cover exists, downloads `ImageTags["Primary"]` (`maxWidth=1200`, 10 MiB cap,
  magic-byte MIME check).

## Strict online matching, preview codes, and Task Center (`#3`, `#17`)

- **Target library & online-on-disk-only matching:** When `TargetLibraryID` is supplied, validates
  it (`ErrUnknownTargetLibrary`) and loads strictly `store.ListLibraryAvailableFiles` verified with
  `os.Stat` (non-directory). Stage 1 `external_identities` lookup is gated on the same live set so
  offline or deleted-from-disk entries never leak into an import. Matching runs across
  `external_id`, `content_hash`, `root_mapping`, `namespace_code`, and `unique_basename`.
- **Per-source import options (`SourceImportOptions`):** `Request.PeachOptions` and
  `Request.JellyfinOptions` let callers toggle `Metadata`, `Covers`, `Entities`, `Favorites`, and
  `Progress` independently per source (for example, importing metadata/covers from Peach while
  importing only favorites from Jellyfin). When Jellyfin imports only favorites, pagination passes
  `IsFavorite=true` and disables timeline-mismatch holds for Jellyfin rows. Legacy top-level
  `Import*` booleans remain supported when both per-source structs are omitted.
- **Structured preview rows & timeline protection:** `PreviewRow` keeps `Code` empty for codeless
  items (never leaking internal `UNM:...` keys) and populates `Title`, `MatchedBy`, `PeachFlags`
  (`metadata`, `cover`, `performers`, `tags`, `categories`, `favorite`, `rating`, `progress`), and a
  localized `ReasonCode`:
  - `merge_auto`
  - `hold_no_edition`, `hold_duration_mismatch`, `hold_ambiguous_editions`, `hold_unknown_duration`
  - `skip_no_local_file`, `skip_ambiguous_code`
- **Field locks & idempotency:** Imports write with `Source = storage.SourceImport` so user-locked
  fields win; mismatched cuts hold playback progress in `review_items` instead of inheriting the
  wrong timestamp; re-running `Apply` is idempotent and logs batches in `import_batches`.
- **Task Center progress & cancellation:** Emits monotonic `ProgressUpdate{Phase, Current, Total,
  Percent}` (`read_peach`, `read_jellyfin`, `index_local`, `match`, `apply`, `lists`, `done`) and
  checks `ctx.Err()` on every loop, page, and file copy. `Apply` does not emit a duplicate post-hoc
  task row; `core.Node.ApplyMigration` owns the `import` `TaskRecord`, cancellation registration,
  and throttled progress updates.
