# Distributed Global Catalog and On-Demand Metadata

Paired Momo MyGo PC nodes form one deduplicated global media library while strictly keeping
`catalog.db` lightweight — even when two PCs enable full symmetric `Sync` mode for a library
(`MyGo-MediaCore/peersync` transfers files, full metadata, assets, and normalized relative paths directly
over `/peer/v1/sync/*`, never through `catalog.db`).

## Lightweight incremental index exchange

- `GET /peer/v1/catalog/changes?afterSeq={seq}&limit={n}` (mutual TLS 1.3) returns only
  lightweight `CatalogEntry` rows (`media_id`, `node_id`, `library_id`, `sync_group_id`,
  `namespace`, `code`, `availability`, `metadata_revision`, `seq`, `deleted`, `updated_at`) for
  libraries where the calling peer holds `can_browse = 1` (`stream` or `sync`).
- Unshared private libraries (`off`) never appear in `changes`, `summaries`, `works`, or `search`.
- Clients apply batches idempotently via `Store.ApplyPeerCatalogBatch` and advance `peer_cursors`,
  so duplicate or replayed batches never regress state. Same-work items held by multiple nodes
  deduplicate cleanly by `MediaID` in `QueryGlobalCatalog`.
- Deleting a library with `DeleteLibraryWithGuard` (`#21`) marks only the deleting node's own
  `catalog_entries` deleted; peers keep their own files and `catalog_entries`.

## On-demand full metadata, TTL cache, and distributed search

- **Page-scoped hydration:** `ListCatalogPage` hydrates only the visible page (`<= 24` items) by
  checking `peer_metadata_cache` (`media.db`) against TTL and `metadata_revision`, then batching
  misses to online peers via `POST /peer/v1/metadata/summaries` (capped at 100 IDs).
- **Remote WorkDetail without disk paths:** `GET /peer/v1/works/{mediaID}` returns full metadata,
  editions, and sanitized remote file specs (`FileID`, codec, container, resolution, duration,
  size) with empty `RootPath` and `RelPath`.
- **Distributed full-text search:** `SearchGlobalWorks` combines local FTS5 results with bounded
  concurrent `GET /peer/v1/search` fan-out across online authorized peers, deduplicated by
  `MediaID` and deterministically window-sliced (`pageNum * pageSize`) across pages with zero
  cross-page duplicates or dropped boundary items.

## Offline retention and revocation purge

- When a peer goes offline, `SetPeerOnline(ctx, peerID, false)` retains its cached catalog entries
  so users can still see what exists, marked offline and non-playable. Reconnecting resumes
  incrementally from `peer_cursors.last_seq`.
- Revoking a peer removes its trust record and purges all its `catalog_entries`, `peer_cursors`,
  `peer_metadata_cache`, and cached `peer-<nodeID>-*` cover files immediately (already-synced local
  files from prior `Sync` remain untouched in the user's own library).
