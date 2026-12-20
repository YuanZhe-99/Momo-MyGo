# PC Peer Networking, Pairing, and Authorization

The [download grant](downloads.md) starts disabled for each peer and library. The authenticated node manages its own requests over `/peer/v1/downloads/`. No aria2 control port is advertised to peers.

Every Momo MyGo PC node acts as an authenticated, encrypted peer that can pair with other PCs and
Android clients while preserving the local-first default.

## Remote access off by default

- Every new node boots with `RemoteAccessEnabled = false`. While off, no peer listener binds any
  network interface and UDP LAN discovery stays completely silent.
- Enabling remote access starts the node's mutual-TLS 1.3 `/peer/v1` HTTPS server (`MyGo-MediaCore/peer`)
  and opt-in UDP LAN discovery (`DefaultDiscoveryPort = 42890`). Toggling remote access off closes
  both immediately.

## Protocol v2, mutual TLS 1.3, and pinning

- **Ed25519 certificate pinning:** Each node generates a persistent Ed25519 keypair and self-signed
  X.509 v3 certificate (`peer_key.pem` at `0600` + `peer_cert.pem`) outside SQLite so database
  snapshots never carry private keys. `paired_peers` stores only the peer's SHA-256 fingerprint
  (`cert_sha256`) and `device_kind` (`desktop` / `mobile`, backfilled from `platform` for
  `android%`/`ios%`).
- **Protocol version 2 (`PeerProtocolVersion = 2`):** `/pair` and `/ping` (`PingPeerInfo`) negotiate
  `deviceKind` and `preferredAv1Encoder`. `EffectiveSyncModeForProtocol` automatically caps `sync`
  to `stream` when communicating with a v1 peer. `PeerSelfPermissions` returns `protocolVersion` and
  `libraryNames` without exposing any `root_path`.
- **Single-use multi-address pairing & failover:** `CreatePairingInvite` issues a 6-digit single-use
  code (5-minute TTL) and `momo://pair?addr=...&addrs=...&node=...&fp=...&code=...` URI embedding
  up to 6 advertised endpoints (`NodeConfig.PeerAdvertiseAddrs` first, editable via
  `Node.SetPeerAdvertiseAddrs` / `PUT /api/v1/peers/advertise-addrs`, followed by auto-detected
  up IPv4 interfaces covering RFC 1918 LAN, EasyTier, Tailscale `100.64.0.0/10`, and public IPs
  when bound to `0.0.0.0`/`::`). Five failed pairing attempts invalidate the active code
  automatically. `POST /peer/v1/pair` binds the code to both nodes' TLS leaf certificates via
  HMAC-SHA256 (`clientCertDER || serverCertDER`) and exchanges `peerAddrs`. `PairWithPeer` /
  `PairWithPeerAddrs` and `PingPeerInfo` probe candidate addresses in parallel (defaulting omitted
  ports to `42891`), persisting the winning `address` plus all merged addresses in
  `paired_peers.addresses_json` (`media.db` **v14**; editable on desktop and mobile via
  `Node.SetPeerAddresses` / `PUT /api/v1/peers/{nodeID}/addresses`). `TouchPeerSeen` merges rather
  than overwrites saved addresses, and `ProbePeer`, `SyncPeer`, and `ResolvePlaybackSourcesWithCaps`
  automatically promote a reachable fallback address when the primary endpoint fails.
- **Streaming HTTP client timeouts:** `NewPinnedStreamingHTTPClient` creates a pinned mTLS client
  with `http.Client.Timeout = 0` (avoiding `NewPinnedHTTPClient`'s 10 s whole-request default that
  would abort long media streams or multi-GB downloads), bounding only `TLSHandshakeTimeout` (10 s)
  and `ResponseHeaderTimeout` (default 30 s). `SyncClient.DownloadSyncFileRange` layers a 60 s
  per-chunk `context.WithTimeout` with cancellation on body close.
- **Bidirectional device display name sync:** Authenticated `/peer/v1` middleware (`requirePeer`)
  reads and writes the URL-query-escaped UTF-8 `X-Momo-Display-Name` header (validated via
  `peer.ValidateDisplayName`: 1–64 runes, no control characters), and `POST /peer/v1/device/name`
  (`peer.AnnounceDisplayName`, returning `ErrEndpointUnsupported` on HTTP 404 from older peers)
  lets a node push a rename immediately to every reachable paired peer — including thin mobile
  clients that do not run a peer listener — while receiving the peer's current name in the same
  response. `Node.SetDisplayName` and `Node.Open` trigger tracked background announcements;
  `CatalogManifestResponse` (`FetchCatalogManifestWithName`) and `PingPeerInfoWithName`
  (`ProbePeer`, `SyncPeer`, playback failover) exchange names in both directions so renames made
  while a peer is offline converge on the next connection; and `RefreshPeerAddresses` schedules an
  authenticated mTLS `ProbePeer` whenever a matching pinned LAN beacon advertises a changed name
  (never trusting raw unauthenticated UDP payloads).
- **Revocation:** `RevokePeer` deletes `paired_peers` and `peer_library_permissions`, cancels active
  streams/transfers, purges `catalog_entries`, `peer_cursors`, `peer_metadata_cache`, sync cursors,
  and cached `peer-<nodeID>-*` covers, and rejects subsequent handshakes with `HTTP 403`.

## Per-library authorization and `/peer/v1/sync/*` routes

- `peer_library_permissions` enforces deny-by-default permissions per `(node_id, library_id)` across
  `Browse`, `Play`, `Edit`, `Backup`, `AV1`, `Files`, plus `sync_mode` (`off | stream | sync`),
  `remote_library_id`, `sync_group_id`, and `can_sync`. `media.db` v10 backfills `stream` only where
  `can_browse = 1 OR can_play = 1` — never `sync`.
- **Zero `root_path` exposure:** No `/peer/v1` route returns a peer's `root_path`. `Stream` endpoints
  expose neither `root_path` nor `rel_path`; `Sync` endpoints carry only normalized NFC forward-slash
  `relPath` relative to the linked library root and always transfer file bytes by `FileID` or
  `SidecarPathHash`.
- **`423 Locked` paused guard:** When a library holds an active `sync_library_guards` pause (`#21`),
  every `/peer/v1/sync/*` library and download route returns `HTTP 423 Locked` with `GuardPayload` to
  authorized or snapshotted peers (`403` to strangers).
- **`peersync.Engine.RegisterPeerRoutes` mounts 13 mTLS routes:**

| Route | Auth gate | Purpose |
|---|---|---|
| `GET /peer/v1/sync/libraries` | paired | List authorized libraries, `deleteRecoveryDays`, and `library_removed` guards for callers in `peer_bindings_json` |
| `POST /peer/v1/sync/libraries/{libraryID}/bind` | `sync` | Bind `sync_group_id` / `remoteLibraryId` (accepts `callerEmpty` for empty-side auto-merge) |
| `GET /peer/v1/sync/libraries/{libraryID}/policy` | `sync` | Credential-free fetch overrides and library-only optimizer policy |
| `POST /peer/v1/sync/libraries/{libraryID}/fingerprint-index` | `sync` | Paginated `(size, fast_hash)` + AV1 lineage manifest (`<= 1000`) and `manifestHash` |
| `POST /peer/v1/sync/libraries/{libraryID}/hashes` | `sync` | Batch lazy full SHA-256 lookup (`<= 50`) |
| `GET /peer/v1/sync/libraries/{libraryID}/files/changes` | `sync` | Merged files, tombstones, and sidecars (`<= 500`, NFC forward-slash `relPath`) |
| `GET /peer/v1/sync/files/{fileID}/download` | `sync` | `Range` / `http.ServeContent` with `X-Momo-SHA256`, `X-Momo-Size`, `X-Momo-Sync-File-ID` |
| `GET /peer/v1/sync/libraries/{libraryID}/sidecars/{sidecarHash}` | `sync` | Sidecar download by `SidecarPathHash` with `PathWithinRoot` guard |
| `GET /peer/v1/sync/libraries/{libraryID}/metadata/changes` | `sync` | Works (`<= 200`), entities by name/aliases, `fieldRevs`, `fieldLocks`, `editions`, and `reviewItems` (excluding `sync_path_conflict`) |
| `GET /peer/v1/sync/assets/{assetName}?libraryId={lid}` | `stream` or `sync` | Cover/avatar download (rejects `peer-*`; requires reference in `libraryId`) |
| `POST /peer/v1/sync/notify` | paired | Wake-up hint triggering a pull cycle |
| `POST /peer/v1/sync/guard` | paired | Push `paused` / `resumed` / `unlinked` guard state (`#21`) |
| `POST /peer/v1/sync/libraries/{libraryID}/initial-sync/apply` | `sync` | Apply canonical `{initialMode, baselineNodeId, encodeDiffPolicy, encodeWinnerNodeId}` plan (`409 plan_stale` on drift, `423` if paused) |
