# PC Peer Networking, Pairing, and Authorization

Every Momo MyGo computer node can act as an authenticated, encrypted peer for other computers and Android clients while keeping local-only operation as the default.

## Remote access off by default

- Every new installation starts with `RemoteAccessEnabled = false`. While disabled, no `/peer/v1` network socket is opened and UDP LAN discovery (`42890/udp`) stays silent.
- Turning on **Remote access** starts the pinned mutual-TLS 1.3 `/peer/v1` server (`MyGo-MediaCore/peer`, default `:42891`) and opt-in UDP LAN discovery; turning it off closes both sockets immediately.

## Protocol v2, mutual TLS 1.3, and pinning

- **Ed25519 certificate pinning**: Each node generates a persistent Ed25519 private key (`peer_key.pem`, mode `0600`) and self-signed X.509 v3 leaf certificate (`peer_cert.pem`) outside SQLite so database snapshots never contain private keys. `paired_peers` stores only the peer certificate's SHA-256 fingerprint (`cert_sha256`), `device_kind` (`desktop` or `mobile`), and saved endpoint addresses.
- **Single-use multi-address pairing & automatic failover**: `CreatePairingInvite` generates a 6-digit single-use pairing code (5-minute TTL, invalidated automatically after 5 failed attempts) and a `momo://pair?addr=...&addrs=...&node=...&fp=...&code=...` URI carrying up to 6 advertised endpoints (custom `PeerAdvertiseAddrs` first, followed by active RFC 1918 LAN, virtual mesh/CGNAT `100.64.0.0/10`, and public IPv4 addresses when bound to `0.0.0.0`/`::`). `POST /peer/v1/pair` binds the code cryptographically to both TLS leaf certificates via HMAC-SHA256 (`clientCertDER || serverCertDER`) and exchanges `peerAddrs`. Pairing, health probes, catalog sync, and playback source resolution dial candidate addresses in parallel and promote working fallback addresses automatically (`paired_peers.addresses_json`, editable on desktop and Android via `PUT /api/v1/peers/{nodeID}/addresses`).
- **Protocol negotiation & streaming timeouts**: `/pair` and `/ping` exchange `PeerProtocolVersion = 2`, `deviceKind`, and `preferredAv1Encoder` (automatically capping older v1 peers to `stream` mode). Long-lived media streams and chunked sync pulls use `NewPinnedStreamingHTTPClient` (`http.Client.Timeout = 0` with bounded `TLSHandshakeTimeout` and `ResponseHeaderTimeout`, plus per-chunk context deadlines on range downloads) so large transfers never time out mid-stream.
- **Bidirectional display-name propagation**: Authenticated `/peer/v1` requests exchange validated UTF-8 display names (1–64 runes, no control characters) via `X-Momo-Display-Name`, `/ping`, catalog manifests, and `POST /peer/v1/device/name` (allowing even listener-less Android clients to push renames immediately). Unauthenticated LAN UDP beacons never overwrite display names directly; a changed beacon triggers an authenticated mTLS `ProbePeer` verification first.
- **Revocation**: `RevokePeer` removes the peer's trust and permission rows, aborts active streams and transfers, purges cached catalog rows, metadata, covers, pending download offers, and offline files, and rejects future TLS/HTTP requests with `HTTP 403`.

## Per-library authorization and `/peer/v1` routes

- **Paired default grants & explicit two-way sync**: Once paired, devices automatically receive streaming (`stream`), delegated downloads (`can_download`), personal-data sync (`can_sync_userdata`), and desktop AV1 worker assistance (`can_av1`) across all regular local libraries (excluding internal `<dataDir>/cache/offline` caches) until the device is revoked (`RevokePeer`). `peer_library_permissions.sync_mode` switches between `stream | sync` on computers (mobile peers remain in `stream` and reject `sync`). Delegated downloads use `/peer/v1/downloads/*` without ever exposing an `aria2` RPC port to peers.
- **Zero `root_path` exposure**: No `/peer/v1` endpoint ever returns a host's filesystem `root_path`. `Stream` endpoints (`catalog/changes`, `metadata/browse`, `metadata/summaries`, `works/{mediaID}`, `search`, `files/{fileID}/stream`) expose neither `root_path` nor `rel_path`; `Sync` endpoints exchange only normalized NFC forward-slash paths relative to the linked library root and transfer bytes strictly by `FileID` or `SidecarPathHash`.
- **Paused-guard signaling**: When a synced library holds an active outage or removal guard, `/peer/v1/sync/*` routes return `HTTP 423 Locked` with a redacted `GuardPayload` to authorized or previously bound peers (`HTTP 403` to unauthorized callers).
- **Symmetric sync endpoints (`peersync.Engine.RegisterPeerRoutes`)**:

| Route | Auth gate | Purpose |
|---|---|---|
| `GET /peer/v1/sync/libraries` | paired | List authorized libraries, `deleteRecoveryDays`, and `library_removed` guards for bound callers |
| `POST /peer/v1/sync/libraries/{libraryID}/bind` | `sync` | Bind `sync_group_id` and `remoteLibraryId` (supports empty-side auto-merge) |
| `GET /peer/v1/sync/libraries/{libraryID}/policy` | `sync` | Credential-free library Fetch overrides, organize template settings, and library AV1 rules |
| `POST /peer/v1/sync/libraries/{libraryID}/fingerprint-index` | `sync` | Paginated `(size, fast_hash)` and AV1 lineage manifest (`<= 1000`) with `manifestHash` |
| `POST /peer/v1/sync/libraries/{libraryID}/hashes` | `sync` | Lazy batch full-SHA-256 lookup (`<= 50`) for candidate matches |
| `GET /peer/v1/sync/libraries/{libraryID}/files/changes` | `sync` | Incremental file, tombstone, and sidecar feed (`<= 500`, NFC forward-slash `relPath`) |
| `GET /peer/v1/sync/files/{fileID}/download` | `sync` | Resumable `Range` download with `X-Momo-SHA256`, `X-Momo-Size`, and `X-Momo-Sync-File-ID` headers |
| `GET /peer/v1/sync/libraries/{libraryID}/sidecars/{sidecarHash}` | `sync` | Root-bounded companion sidecar download by `SidecarPathHash` |
| `GET /peer/v1/sync/libraries/{libraryID}/metadata/changes` | `sync` | Incremental works (`<= 200`), entities/aliases, field revisions, field locks, editions, and shared review items |
| `GET /peer/v1/sync/assets/{assetName}?libraryId={lid}` | `stream` or `sync` | Cover, avatar, and logo transfer (verifies reference within `libraryId` and rejects `peer-*` caches) |
| `POST /peer/v1/sync/notify` | paired | Lightweight wake-up notification prompting an incremental pull cycle |
| `POST /peer/v1/sync/guard` | paired | Push `paused`, `resumed`, or `unlinked` library guard transitions |
| `POST /peer/v1/sync/requests` & `/requests/{requestID}/{accept,decline,cancel}` | paired | Durable computer-to-computer library-link request handshake, recipient library selection, retryable delivery, and cancellation |
| `POST /peer/v1/sync/libraries/{libraryID}/initial-sync/apply` | `sync` | Validate `planHash` (`409 plan_stale` on drift, `423` if guarded) and commit the chosen initial-sync strategy |
