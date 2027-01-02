# Architecture

Momo MyGo runs every computer as one complete node: client and server in a single Go + MyGo executable (`cmd/momo`), with no separate server product and no central coordinator. Before opening the node, `internal/momo` installs the immutable application domain (`domain.Install` via `internal/momo/avidentity`) and metadata source catalog (`fetchcore.InstallCatalog` via `internal/momo/providers`) once per process, and mounts host-specific migration routes behind the same loopback bearer authenticator as the shared `MyGo-MediaCore` server.

## Single-node layers

```text
cmd/momo (desktop / Android / --headless)
  ├── internal/momo          host route extensions and import task wiring
  │   ├── avidentity         domain identifiers, catalog codes, parts, and cut profiles
  │   ├── providers          authorized metadata adapters, site policies, and probes
  │   ├── webmedia           online browsing, playback resolution, and resource search
  │   └── migrate            read-only Peach Data and Jellyfin connectors
  ├── internal/momo/gui      desktop and Android views (MyGo-UI + MediaCore/mediagui)
  └── MyGo-MediaCore/core    node lifecycle, library queries, and task orchestration
      ├── server, peer       loopback bearer API and pinned Ed25519 mutual-TLS 1.3 peers
      ├── download           local HTTP(S)/aria2 queue and paired-device download outbox
      ├── peersync, backup   symmetric library sync, snapshots, and private op-log sync
      ├── scanner, organize  incremental scanning, root guards, Dry Run / Undo moves
      ├── resolver, streaming, optimizer  source ranking, Range/transcode tickets, AV1 pipeline
      └── storage            catalog.db, media.db, userdata.db, and assets/
```

- **Catalog vs. sync boundary**: `catalog.db` always remains a lightweight index of identity and availability (zero titles, covers, synopses, download links, or filesystem paths). In `Stream` mode (including Android thin clients), full metadata, facet choices, and sort keys are queried on demand and video files remain on their host computer. In mutually enabled `Sync` mode, `MyGo-MediaCore/peersync` exchanges files, metadata, assets, and normalized relative organize paths directly over `/peer/v1/sync/*` without copying them into `catalog.db` or exposing any peer `root_path`.
- **Startup locking and safe upgrades**: Desktop launches acquire `mygo.App.RequestSingleInstanceLock()` first (forwarding `momo://` deep links to an already-running window), and both GUI and `--headless` launches acquire an OS kernel lock on `<dataDir>/momo.instance.lock` (`platform.LockDataDir`) before touching SQLite. Pending schema upgrades require an integrity-checked `VACUUM INTO` pre-migration snapshot, local `upgrade-backup-*` snapshots auto-prune to keep at most 7 (`updater.DefaultMaxBackups`), and updater rollbacks restore the matching `upgrade-backup-<version>` snapshot before opening databases.
- **Online browsing vs. metadata and download boundaries**: Online browsing (`internal/momo/webmedia` + `MyGo-MediaCore/online/web`) stays independent of metadata enrichment (`internal/momo/providers`). Users explicitly pick an enabled website, browse its categories or submit a search, and select an item before playback resolution; sending reviewed search terms to a download resource site requires a separate user action, and confirmed transfers enter the download service only after re-verifying destination library grants. Website sessions and temporary stream URLs never enter `catalog.db`, peer sync, or diagnostics.

## Four-tier scope model

Configuration is separated strictly into four scopes so hardware limits, private paths, and shared library rules never collide:

- **App (`gui.json`)**: Window theme, language, accent color, navigation layout, view mode, card size, sort order, player placement, playback gesture preferences, Privacy Blur, login autostart, and App Lock state. Saving identical settings leaves the file untouched. Changes are written to a separate file and renamed into place after close.
- **Library (`media.db`)**: Organize mode (`index_only` vs. `organize`), path template, part-numbering style, unknown-year and missing-code folder labels, confirmation switch, per-library Fetch source overrides, and AV1 quality/replacement rules plus allowed worker IDs.
- **Device (`node.json`, `downloads.json`, and OS keychain — never synced)**: `NodeID`, `DisplayName`, remote-access state and listen/advertised addresses, `library_roots` host paths, Fetch background toggle and speed profile, AV1 thread/power/idle/disk limits, sync deletion recovery retention (`SyncDeleteRecoveryDays`), playback pause and bandwidth limits, local download preferences and `aria2` settings, and keychain-stored provider credentials.
- **Library × Device (`peer_library_permissions` in `media.db`)**: Per-peer, per-library sharing mode (`stream | sync`), `remote_library_id`, `sync_group_id`, and paired action grants (`can_browse`, `can_play`, `can_av1`, `can_download`, automatically active for paired peers across regular local libraries until the device is revoked).

## Headless parity

Passing `--headless` to `momo` runs the exact same `MyGo-MediaCore/core`, `storage`, `download`, `peer`, and `server` stack without opening a window. A Linux server, NAS, or Docker container (`Dockerfile`) runs the identical node binary:

- **Data directory & profile isolation**: `--data-dir` (or `MOMO_DATA_DIR`) selects a persistent data directory, and `--profile` (or `MOMO_MYGO_PROFILE`) isolates named profiles.
- **Remote access & preferred peer port**: `--remote-access` enables the [peer listener](peer-network.md), while `--peer-listen` sets its preferred bind address without altering the persisted enable switch (check `peerAddr` in headless startup output for the actual bound port).
- **Initial foreground readiness and auto-pair**. `core.OpenWithForeground` holds routine work until the host installs its browser policy and restores credentials. Headless nodes then become active. Graphical nodes wait for a visible window. `MOMO_AUTOPAIR_URI` schedules an invitation attempt after headless download startup or on first GUI foreground entry, initiating catalog and personal-data exchange while leaving two-way file sync to explicit acceptance.
- **Visibility-bound reads vs. tracked node/network tasks**: `Node.BackgroundWorkContext` cancels routine UI reads when visibility drops, `Node.RunNodeTask` tracks node-owned jobs (including the download scheduler) through clean shutdown, and active transfers hold independent `BeginNetworkTask` leases decoupled from page visibility (see [page refresh and covers](interface.md), [download ownership](downloads.md), and [progress commits](library-and-playback.md)).
- **In-memory API bearer token**: `MOMO_API_TOKEN` (`>= 32` printable non-whitespace ASCII characters, kept strictly in memory and never written to disk or logs) allows local scripts to authenticate to `/api/v1/*`.

## Local API boundaries

| Endpoint | Purpose | Security rule |
|---|---|---|
| `GET /api/v1/status` | Node status, protocol version, active sync warnings, and summary counts | Bearer token required |
| `PUT /api/v1/device/name` | Update this device's `DisplayName` and announce to reachable paired peers | 1–64 visible runes; authenticated mTLS verification |
| `GET / POST / PATCH / DELETE /api/v1/libraries/*` | Manage local libraries, roots, fetch overrides, offline summary, and missing-file pruning | Defaults to `index_only`; deleting a library emits zero sync tombstones |
| `GET /api/v1/catalog` | Paginated deduplicated global catalog with device, library, codec, text,facet, and sort controls | Loads full summaries only for the requested page |
| `GET / PATCH /api/v1/works/{mediaID}` & `/move` | Work detail with editions/files, manual metadata/code edits, and cross-library moves | Validated 32-hex `MediaID`; non-overwriting atomic/verified moves |
| `POST /api/v1/works/{mediaID}/locks` | Lock or unlock individual metadata fields | Locked fields win over Fetch, import, and sync |
| `POST /api/v1/works/{mediaID}/favorite` | Update favorite status, star rating, and personal note | Stored in `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | Record per-edition playback position and completion | Scoped strictly to `EditionID`; coalesced per device |
| `GET /api/v1/files/{fileID}/stream` | HTTP Range stream of a local media file | `FileID` only; root containment and symlink checks |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | Batch-export companion `<movie>` `.nfo` sidecars | Non-overwriting by default |
| `/api/v1/sources/*` & `/api/v1/fetch/*` | Provider health, credentials, custom JSON APIs, speed profiles, challenges, Fetch runs, and undo | Credentials remain in OS keychain or memory only |
| `/api/v1/downloads/*` | Local HTTP(S)/torrent/magnet queue, delegated peer requests, device download settings, and engine status | Bearer token required; links stay out of `catalog.db` |
| `/api/v1/review/*`, `/organize/*`, `/tasks/*`, `/import/*`, `/migrate/*` | Conflict review, Dry Run / Apply / Undo organize, Task Center control, and read-only Peach/Jellyfin import | No silent overwrites; logs redacted before storage |
| `/api/v1/peers/*`, `/api/v1/network/*`, `/api/v1/sync/*`, `/api/v1/userdata/sync` | Remote access, pairing (QR / 6-digit / `4×4` NodeID / URL), EasyTier MyGo App Network Assistant toggle & status, desktop built-in EasyTier profiles (write-only secrets), explicit sync requests (with retry and cancel), recipient library selection, `stream\|sync` matrix, initial-sync plans, outage guards, and recovery | Remote access off by default; pinned mTLS 1.3; write-only EasyTier secrets never returned in API/diagnostics; pairing enables streaming, downloads, personal-data sync, and AV1 assist; `sync` requires recipient acceptance; manual resume on guard |
| `/api/v1/backup/*` | Selective backup rules, `.tar.gz` encrypted library metadata archives, 3-DB snapshots, and restore drills | Non-overwriting; strict `upgrade-backup-*` containment |
| `/api/v1/optimizer/*` | Live encoder probe, remote workers, library rules, device limits, jobs, and SHA-256-verified original recovery | Verified decode + quality/savings gate before commit |
| `GET /api/v1/diagnostics` & `GET /api/v1/events` | Redacted diagnostics JSON bundle and Server-Sent Events live change stream | Bearer token required; tokens, paths, and titles scrubbed |

The local HTTP server binds strictly to loopback (`127.0.0.1:0` by default unless overridden via `--listen`) and authenticates every `/api/v1/*` request against a per-process 256-bit bearer token using constant-time comparison.
