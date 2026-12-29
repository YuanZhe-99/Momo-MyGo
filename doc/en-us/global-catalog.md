# Distributed Global Catalog and On-Demand Metadata

Paired Momo MyGo nodes present all authorized libraries as one deduplicated global library while keeping `catalog.db` strictly lightweight — even when two computers enable full symmetric `Sync` mode for a library (`MyGo-MediaCore/peersync` exchanges files, full metadata, assets, and relative paths directly over `/peer/v1/sync/*`, never through `catalog.db`).

## Lightweight incremental index exchange

- `GET /peer/v1/catalog/changes?afterSeq={seq}&limit={n}` (over pinned mutual TLS 1.3) returns only compact `CatalogEntry` rows (`media_id`, `node_id`, `library_id`, `sync_group_id`, `namespace`, `code`, `availability`, `metadata_revision`, `seq`, `deleted`, `updated_at`) for libraries where the caller holds browse permission (`stream` or `sync`).
- Libraries without browse authorization (`can_browse = 0`, such as internal `<dataDir>/cache/offline` caches or ungranted rows) are filtered out in SQL and never appear in `changes`, `browse`, `summaries`, `works`, or `search`.
- Receivers apply change batches idempotently via `Store.ApplyPeerCatalogBatch` and advance `peer_cursors.last_seq`, ensuring replayed pages never regress state and works held on multiple devices deduplicate cleanly by `MediaID` in `QueryGlobalCatalog`.
- Deleting a local library marks only the deleting node's own `catalog_entries` deleted; paired peers retain their own files and catalog rows untouched.

## On-demand full metadata, TTL cache, and distributed search

- **Filtered browsing, facet discovery & sorting (`Node.QueryLibrary`)**: Applies device, library, text query, availability, video codec, studio, performer, series, and multi-tag filters before ordering the deduplicated result set by update time, name, release year (unknown years last), or a stable shuffle seed and slicing the requested page. When remote metadata keys or facet lists are needed, `POST /peer/v1/metadata/browse` returns bounded batches (up to `1,000` matching IDs with their sort key per batch, or up to `100` entity choices per facet query), intersecting every call against live browse grants while keeping sort keys in memory rather than `catalog.db`. Offline entries without cached metadata fall back gracefully to catalog codes and unknown years.
- **Page-scoped summary hydration**: `ListCatalogPage` hydrates full card summaries only for the visible page, consulting `peer_metadata_cache` (`media.db`) against TTL and `metadata_revision` and batching cache misses to online peers via `POST /peer/v1/metadata/summaries` (`<= 100` IDs per request).
- **Path-free remote `WorkDetail`**: `GET /peer/v1/works/{mediaID}` returns full work metadata, editions, and sanitized `RemoteFileSpec` records (`FileID`, part number, codec, container, resolution, duration, byte size) with `RootPath` and `RelPath` stripped.
- **Distributed full-text search**: `SearchGlobalWorks` merges local SQLite FTS5 results with bounded concurrent `GET /peer/v1/search` queries across online authorized peers, deduplicating by `MediaID` and slicing pages deterministically without cross-page duplicates or dropped boundary items.

## Offline retention and revocation purge

- When a paired computer goes offline, `SetPeerOnline(ctx, peerID, false)` retains its last known `catalog_entries` so users can still browse what exists in the global library (marked offline and excluded from active playback candidates), resuming incrementally from `peer_cursors.last_seq` as soon as the peer reconnects.
- `RevokePeer` removes trust first. Cleanup covers `catalog_entries`, `peer_cursors`, `peer_metadata_cache` and cached peer covers. Incomplete cleanup can retry while the peer remains unpaired. Results from a prior pairing cannot repopulate the new session. [Decoded covers](interface.md) have a separate UI lifetime. Local library files previously synchronized via `Sync` remain intact.
