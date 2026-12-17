# Architecture

Momo MyGo runs every PC as one complete node: client and server in a single Go + MyGo binary
(`cmd/momo`). There is no separate server product and no central coordinator.

## Single-node layers

```text
cmd/momo (desktop GUI or --headless)
  ├── internal/gui       Native MyGo 1.0 interface and tray
  ├── internal/server    Versioned HTTP + SSE API (/api/v1/...)
  └── internal/core      Single-node business logic and FileID stream guard
        ├── internal/config    Node identity and local-only settings (node.json)
        ├── internal/identity  128-bit hex IDs, code normalization, timeline rules
        └── internal/storage   catalog.db, media.db, userdata.db + assets/
```

## Headless parity

Passing `--headless` to `momo` runs the exact same `internal/core`, `internal/storage`, and
`internal/server` without creating a GUI window. A Linux server, NAS, or Docker run (`Dockerfile`)
is the same product: `--data-dir` (or `MOMO_DATA_DIR`) selects a mounted data directory,
`--remote-access` and `--peer-listen` configure the mutual-TLS 1.3 `/peer/v1` listener on startup,
`MOMO_AUTOPAIR_URI` pairs automatically on first boot, and an optional in-memory `MOMO_API_TOKEN`
(`>= 32` printable non-whitespace ASCII characters, never written to disk or logs) lets local
operator scripts authenticate to `/api/v1/...`.

## Local API boundaries

| Endpoint | Purpose | Security rule |
|---|---|---|
| `GET /api/v1/status` | Node status, protocol version, and counts | Bearer token required |
| `GET / POST /api/v1/libraries` | List or register local libraries | Defaults to `index_only` |
| `GET /api/v1/catalog` | Paginated deduplicated global catalog | Loads only requested page |
| `GET /api/v1/works/{mediaID}` | Work detail with separate editions and files | Validated 32-hex `MediaID` |
| `POST /api/v1/works/{mediaID}/locks` | Lock or unlock metadata fields | Protected from Fetch/Import |
| `POST /api/v1/works/{mediaID}/favorite` | Update favorite, rating, and note | Stored in `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | Save playback progress for one edition | Scoped to `EditionID` |
| `GET /api/v1/files/{fileID}/stream` | HTTP Range stream of a local file | `FileID` only; symlink/root guard |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | Batch-export companion `.nfo` sidecars | Non-overwriting by default |
| `/api/v1/sources/*` & `/api/v1/fetch/*` | Provider matrix, credentials, endpoints, custom CRUD (`POST /sources/custom`, `DELETE /sources/{providerID}`), field priorities (`/fetch/field-priorities[/{field}]`), and batch/single-work Fetch (`/fetch/work`) | Credentials stay out of SQLite/logs/sync; built-in rows cannot be deleted |
| `/api/v1/review/*`, `/organize/*`, `/tasks/*`, `/import/*` | Conflict review, Dry Run / Apply / Undo organize, task pause/resume/cancel, and read-only Peach/Jellyfin import | No overwrite by default; redacted logs |
| `/api/v1/peers/*` & `/api/v1/userdata/sync` | Remote access toggle, pairing invite/join, per-library and userdata permissions, sync, probe, revoke | Remote access off by default; pinned mTLS 1.3 |
| `/api/v1/backup/*` | Rules CRUD, run, mirror-delete preview/apply, received metadata snapshots, local archive export/import, 3-DB snapshot list/export/staged restore, drill, copy restore | Non-overwriting; `.momo-trash/` for confirmed mirror-delete |
| `/api/v1/optimizer/*` | Local encoder probe, online remote workers, per-library policy, jobs, recoveries, run, restore, purge-expired | SHA-256 verified restore & safe commit |
| `GET /api/v1/diagnostics` & `GET /api/v1/events` | Redacted diagnostics JSON bundle & SSE live change stream | Bearer token required |

When `RemoteAccessEnabled` is `false` (the default), `internal/server` refuses to bind any
non-loopback address and authenticates every route with a per-process 256-bit bearer token using
constant-time comparison.
