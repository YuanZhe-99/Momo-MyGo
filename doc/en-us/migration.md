# Peach, Jellyfin, and Local Unified Migration

Workflow 04 adds a read-only, idempotent migration engine (`internal/migrate`) that merges Peach
metadata, Jellyfin user state, and local indexed media files into Momo MyGo without modifying any
source system.

## Read-only connectors

- **Peach SQLite (`ReadPeachSQLite`):** Opens the source database strictly read-only
  (`mode=ro` + `PRAGMA query_only = ON`) and inspects `PRAGMA table_info(asset)` to support both
  Peach `0060` (`catalog_title`/`original_title`/`name`, `maker`/`studio`, `duration`, `rating`,
  `play_count`, `watch_ratio`) and legacy `asset` schemas, joining `asset_preference` (likes) and
  `activity_event` (playback position) when present. Source database bytes are never modified.
- **Jellyfin REST API (`ReadJellyfinItems`):** Issues strictly read-only `GET` requests with
  deterministic pagination (`StartIndex`/`Limit=100`, `SortBy=SortName,Id`) against
  `/Users/{UserId}/Items` using `X-Emby-Token` in memory only (tokens are never persisted to
  `media.db`, `catalog.db`, or `gui.json`).

## Identity matching, timeline protection, and idempotency

- **Four-stage resolution:** Prior `external_identities` lookup -> canonical catalog code match ->
  mapped file basename/path match (with auto-inferred root path mappings) -> unmatched skip.
- **Field lock protection:** Imports run with `Source = storage.SourceImport`; user-locked fields
  are never overwritten.
- **Timeline protection (`identity.SameTimeline`):** Playback progress from Jellyfin or Peach is
  applied to a local `Edition` **only** when the source duration matches that local edition. When
  durations diverge (such as a Theatrical cut vs. a Director's Cut), progress is held back and
  queued in `review_items` (`edition_mismatch`) instead of inheriting the wrong timestamp.
- **Idempotency:** Recording `external_identities` and deterministic review keys guarantees that
  re-running `Apply` produces zero duplicate works, editions, or review items, and logs each batch
  in `import_batches` (`media.db` migration `4`).
