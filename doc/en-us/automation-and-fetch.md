# Automated Management, Fetch, and Safe Organization

Workflow 03 adds Peach-compatible metadata Fetch, a Review Queue for conflicts, a Dry Run / Undo
file organizer, a debounced filesystem stability watcher, and the Task Center — all backed by
`media.db` migration `3` while keeping `catalog.db` strictly lightweight.

## Peach-compatible Fetch and source matrix

`internal/fetch` registers the 8-category Peach (`945ae9b` / amane `0.30.0`) source capability
matrix in `media.db` (`fetch_providers`):

1. **Local NFO & sidecar (`local`):** Offline-ready companion `.nfo` enrichment.
2. **Official studio catalogs (`official`):** 29 amane official manufacturer keys plus Prestige, FALENO, and DAHLIA.
3. **General metadata (`general`):** r18.dev, DMM/FANZA, AVBase, JavBus, and JavDB (rate-capped).
4. **Category-specific catalogs (`category`):** MGStage, 1pondo, and AVSOX (namespace-matched).
5. **FC2 catalogs (`fc2`):** FC2 product page, FC2CMADB, FC2PPV-DB, JAVten, and JavArchive.
6. **Optional amane sources (`amane_opt`):** FC2Club, FreeJavBT, and AIRAV (disabled by default, matching Peach).
7. **Regional catalogs (`western`):** Vixen Media Group, StashDB, and ThePornDB (disabled by default; API-key gated).
8. **Performers & identities (`people`):** Seesaa Wiki, av_neme, minnano-av, AVWikiDB, and Gfriends.

Rules enforced by `internal/fetch`:

- **Terms and honesty:** No CAPTCHA or access-control bypass; no media/resource downloads. Providers
  returning HTTP `401`/`403`, `429`, or unexpected response structure pause cleanly without breaking
  other sources. Network providers start disabled (`unverified` or `waiting_auth`), apply per-host
  rate limiting, extract pure numeric FC2 article IDs (`FC2NumericID`), parse Next.js
  `__NEXT_DATA__` / JSON-LD / OpenGraph, route the 29 verified amane studio domains
  (`AmaneOfficialProvider`), share `western` API credentials with StashDB and ThePornDB, cache
  Gfriends `Filetree.json` in memory with TTL, and propagate work performers to `people` adapters.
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
  state intact.
- `tasks` in `media.db` tracks Scan, Fetch, and Organize jobs; `storage.RedactLog` scrubs tokens,
  cookies, API keys, and absolute user paths before persisting or displaying logs.
