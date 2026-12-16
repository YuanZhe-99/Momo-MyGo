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
`internal/server` without creating a GUI window. A Linux or NAS headless run is the same product.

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
| `GET /api/v1/events` | SSE live change stream | Bearer token required |

When `RemoteAccessEnabled` is `false` (the default), `internal/server` refuses to bind any
non-loopback address and authenticates every route with a per-process 256-bit bearer token using
constant-time comparison.
