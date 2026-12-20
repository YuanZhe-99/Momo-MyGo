# Architecture

`internal/momo` loads `avidentity` and `providers` before the first node opens. `domain.Install` and `fetchcore.InstallCatalog` bind immutable conventions once per process. `momo.NewServer` places discovery, connection testing, import preview and import execution under the same bearer guard as the shared API. `core.Node.RunImport` handles cancellation and task progress.

Momo MyGo runs every PC as one complete node: client and server in a single Go + MyGo binary
(`cmd/momo`). There is no separate server product and no central coordinator.

## Single-node layers

```text
cmd/momo (desktop / Android / --headless)
  ├── internal/momo          host routes, import jobs and registration
  │   ├── avidentity         catalog keys, parts and timeline markers
  │   ├── providers          authorized adapters and site policies
  │   └── migrate            read-only connectors and previews
  ├── internal/momo/gui      branded views, MyGo-UI and MediaCore/mediagui
  └── MyGo-MediaCore/core    node lifecycle and task orchestration
      ├── server, peer       loopback bearer API and pinned mutual TLS
      ├── peersync, backup   file and private operation exchange
      └── storage            catalog.db, media.db, userdata.db and assets/
```

- **Catalog vs. sync boundary:** `catalog.db` always stays a lightweight index of identity and
  availability (zero titles, covers, synopses, or disk paths). In `Stream` mode (including thin
  Android clients), full metadata is fetched on demand and videos stay on their host. In mutually
  enabled `Sync` mode, `MyGo-MediaCore/peersync` exchanges files, metadata, assets, and normalized
  organize paths directly over `/peer/v1/sync/*` without copying them into `catalog.db` or exposing
  peer `root_path`.

## Four-tier scope model

Settings follow four explicit scopes (`#13`): **App** (`gui.json`: theme, language, accent, layout,
player placement, privacy, autostart, App Lock), **Library** (`media.db`: organize template/mode,
per-library fetch scope/overrides, AV1 library rules & outbound worker list), **Device** (`node.json`
— never synced: `NodeID`, `DisplayName`, remote access/listen addresses, `AV1MaxThreads`,
`AV1OnlyOnAC`, `AV1OnlyWhenIdle`, `AV1MinFreeGB`, `SyncDeleteRecoveryDays`, `SyncPauseWhilePlaying`,
`SyncRateLimitBps`, plus OS-keychain credentials and `library_roots`), and **Library × Device**
(`peer_library_permissions`: `off | stream | sync`, `remote_library_id`, `sync_group_id`, `can_av1`).

## Headless parity

Passing `--headless` to `momo` runs the exact same `MyGo-MediaCore/core`, `MyGo-MediaCore/storage`, and
`MyGo-MediaCore/server` without creating a GUI window. A Linux server, NAS, or Docker run (`Dockerfile`)
is the same product: `--data-dir` (or `MOMO_DATA_DIR`) selects a mounted data directory,
`--remote-access` and `--peer-listen` configure the mutual-TLS 1.3 `/peer/v1` listener on startup,
`MOMO_AUTOPAIR_URI` pairs automatically on first boot, and an optional in-memory `MOMO_API_TOKEN`
(`>= 32` printable non-whitespace ASCII characters, never written to disk or logs) lets local
operator scripts authenticate to `/api/v1/...`.

## Local API boundaries

| Endpoint | Purpose | Security rule |
|---|---|---|
| `GET /api/v1/status` | Node status, protocol version, sync warnings, and counts | Bearer token required |
| `PUT /api/v1/device/name` | Rename this device (`DisplayName` in `node.json`, peer server & discovery) | 1–64 visible runes; authenticated mTLS peers refresh on ping |
| `GET / POST /api/v1/libraries` | List or register local libraries (and `DELETE`/`PATCH`, roots, fetch-provider overrides) | Defaults to `index_only`; delete emits zero sync tombstones |
| `GET /api/v1/catalog` | Paginated deduplicated global catalog | Loads only requested page |
| `GET / PATCH /api/v1/works/{mediaID}` | Work detail with separate editions/files and manual metadata/code edits | Validated 32-hex `MediaID`; code edits reassign `MediaID` losslessly |
| `POST /api/v1/works/{mediaID}/locks` | Lock or unlock metadata fields | Protected from Fetch/Import/Sync |
| `POST /api/v1/works/{mediaID}/favorite` | Update favorite, rating, and note | Stored in `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | Save playback progress for one edition | Scoped to `EditionID`; coalesced per device |
| `GET /api/v1/files/{fileID}/stream` | HTTP Range stream of a local file | `FileID` only; symlink/root guard |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | Batch-export companion `.nfo` sidecars | Non-overwriting by default |
| `/api/v1/sources/*` & `/api/v1/fetch/*` | Provider matrix, credentials, endpoints, custom CRUD, field priorities, batch/single-work Fetch, undo | Credentials stay out of SQLite/logs/sync; built-in rows cannot be deleted |
| `/api/v1/review/*`, `/organize/*`, `/tasks/*`, `/import/*`, `/migrate/*` | Conflict review, Dry Run / Apply / Undo organize, task pause/resume/cancel, `Peach Data` discovery & read-only import | No overwrite by default; redacted logs |
| `/api/v1/peers/*`, `/api/v1/sync/*`, `/api/v1/userdata/sync` | Remote access toggle, pairing, per-library `off\|stream\|sync`, initial-sync plan/start (`409 plan_stale`), guard resume/resolve (`423`), recovery restore, revoke | Remote access off by default; pinned mTLS 1.3; manual resume on guard |
| `/api/v1/backup/*` | Legacy selective backup rules, single-library `.tar.gz` metadata archive export/import, 3-DB snapshot list/export/staged restore/delete/prune, drill, copy restore | Non-overwriting; `.momo-trash/` for confirmed mirror-delete; strict `upgrade-backup-*` containment |
| `/api/v1/optimizer/*` | Local encoder probe, online remote workers, per-library policy, device-local settings, jobs, recoveries, run, restore, purge-expired | SHA-256 verified restore & safe commit |
| `GET /api/v1/diagnostics` & `GET /api/v1/events` | Redacted diagnostics JSON bundle & SSE live change stream | Bearer token required |

When `RemoteAccessEnabled` is `false` (the default), `MyGo-MediaCore/server` refuses to bind any
non-loopback address and authenticates every route with a per-process 256-bit bearer token using
constant-time comparison.
