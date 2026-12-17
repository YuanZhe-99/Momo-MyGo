# Automated Management, Fetch, and Safe Organization

Workflow 03 adds Peach-compatible metadata Fetch, a Review Queue for conflicts, a Dry Run / Undo
file organizer, a debounced filesystem stability watcher, and the Task Center — all backed by
`media.db` migration `3` while keeping `catalog.db` strictly lightweight.

## Peach-compatible Fetch and source matrix

`internal/fetch` registers the 8-category Peach (`945ae9b` / amane `0.30.0`) source capability
matrix plus a configurable `custom` JSON catalog API category (9 default rows) in `media.db`
(`fetch_providers`):

1. **Local NFO & sidecar (`local`):** Offline-ready companion `.nfo` enrichment.
2. **Official studio catalogs (`official`):** 29 amane official manufacturer keys plus Prestige, FALENO, and DAHLIA.
3. **General metadata (`general`):** r18.dev, DMM/FANZA, AVBase, JavBus, and JavDB (rate-capped).
4. **Category-specific catalogs (`category`):** MGStage, 1pondo, and AVSOX (namespace-matched).
5. **FC2 catalogs (`fc2`):** FC2 product page, FC2CMADB, FC2PPV-DB, JAVten, and JavArchive.
6. **Optional amane sources (`amane_opt`):** FC2Club, FreeJavBT, and AIRAV (disabled by default, matching Peach).
7. **Regional catalogs (`western`):** Vixen Media Group, StashDB, and ThePornDB (disabled by default; API-key gated).
8. **Performers & identities (`people`):** Seesaa Wiki (with EUC-JP decoding), av_neme, minnano-av, AVWikiDB, Instagram (strictly requires user-supplied header/cookie; `RequireHeader`), and Gfriends.
9. **Custom JSON catalog API (`custom`):** User-configurable HTTP(S) `JSONCatalogProvider` endpoints and optional API keys (plus user-added `custom_*` rows).

Rules enforced by `internal/fetch`:

- **Terms and honesty:** No CAPTCHA or access-control bypass; no media/resource downloads. Providers
  returning HTTP `401`/`403`, `429`, or unexpected response structure pause cleanly without breaking
  other sources. Network providers start disabled (`unverified` or `waiting_auth`), apply per-host
  rate limiting, extract pure numeric FC2 article IDs (`FC2NumericID`), parse Next.js
  `__NEXT_DATA__` / JSON-LD / OpenGraph, route the 29 verified amane studio domains
  (`AmaneOfficialProvider`), share `western` API credentials with StashDB and ThePornDB, cache
  Gfriends `Filetree.json` in memory with TTL, and propagate work performers to `people` adapters.
  All 29 amane makers have prefix mappings (`AmanePrefixToMaker`) and domains (`AmaneMakerDomains`).
  `StructuredHTMLProvider` also supports same-host search-to-detail link following (`SearchLinkPattern`,
  used by JavDB, AVSOX, `minnano_av`, `av_neme`), site DOM table/panel extraction, and EUC-JP decoding.
- **Cover/avatar persistence, targeted refresh & field priority:** When `DownloadMedia` is enabled,
  `FetchWorkWithOptions` downloads covers (`CoverAsset`, skipping `people` headshots) and performer
  avatars (`PerformerAvatars` -> `SetPerformerAvatarByName`, run after `UpsertWork` so newly created
  performers receive avatars) via `DownloadImageAsset` (http/https, 10 MiB ceiling, content-type
  check, SHA-256 filename, atomic write). Supports `ModeFillMissing`, `ModeFields` (targeted field
  subset), `ModeFullRefresh`, `OnlyProviderID` single-provider retry (bypassing cache), and
  per-field provider priority overrides (`fetch_field_priorities`).
- **Locks, manual review priority, and Review Queue:** User-locked fields (`field_locks`) and
  manually reviewed works (`ReviewState == "reviewed"`) always win over automated Fetch/Import
  updates (only empty unlocked fields may be filled on reviewed works). When enabled providers
  disagree on fields such as release date, studio, or performers, the work is routed to
  `review_items` instead of guessing.
- **Undoable provenance:** Every automated Fetch update records a pre-update snapshot in
  `fetch_provenance` (`UndoBatch`, republishing multi-library catalog revisions via
  `PublishWorkCatalogRevision`) and caches lookups in `fetch_cache` with TTL.

## Safe file organization, Dry Run, and Undo

`internal/organize` renders cross-platform path templates (`{Year}`, `{Studio}`, `{Series}`,
`{Performer}`, `{Namespace}`, `{Code}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Part}`, `{Ext}`)
with strict sanitization of illegal characters, trailing dots, Windows reserved device names, and
length limits:

- **Dry Run first:** `PlanLibrary` previews every move, companion sidecar (`.nfo`, cover, subtitles),
  and same-name conflict without touching disk. Existing destination files are **never** overwritten.
- **Journal before move:** `ApplyPlan` writes `organize_batches` and `organize_ops` before moving a
  single byte. Same-volume moves rename atomically; cross-volume moves copy to `.momo-part`, verify
  streaming SHA-256, rename atomically, commit `media.db`, and only then delete the source.
- **One-click Undo:** `UndoBatch` restores moved videos, companions, and `media.db` paths in reverse
  order without overwriting newly created files.

## Stability watcher and Task Center

- `internal/watcher` polls registered library roots and waits until `(size, mtime_ns)` stabilize
  across consecutive quiet ticks so partially copied NAS files are never scanned mid-write;
  vanished mid-copy files are pruned from `pending` on mounted roots while offline roots keep their
  state intact. After scanning, `core.Node` optionally triggers `AutoFetch`, high-confidence
  auto-organize (`autoOrganizeHighConfidence`, skipping `local` and `pending`-review works and all
  conflicts) when `mode == organize`, and deduplicated background AV1 optimization when enabled.
- `Node.ExportLibraryNFOs` (`POST /api/v1/libraries/{libraryID}/nfo/export`) batch-exports sidecar
  `.nfo` files without overwriting existing files by default.
- `tasks` in `media.db` tracks Scan, Fetch, Organize, Backup, and AV1 jobs with pause/resume/cancel;
  `storage.RedactLog` scrubs tokens, cookies, API keys, and absolute user paths before persisting or
  displaying logs.
