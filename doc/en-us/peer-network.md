# PC Peer Networking, Pairing, and Authorization

Every Momo MyGo computer node can act as an authenticated, encrypted peer for other computers and Android clients while keeping local-only operation as the default.

## Remote access off by default

- Every new installation starts with `RemoteAccessEnabled = false`. While disabled, no `/peer/v1` network socket is opened and `_mygo._tcp.local.` mDNS LAN discovery stays silent.
- `Node.SetRemoteAccess` reserves TCP before publishing a listener. Port `0` requests OS allocation. The node saves the bound port in `node.json` and prefers it on restart, with fallback if busy. A bind or save failure leaves an existing listener in place. If LAN discovery fails, the new listener remains available by address. `RemoteAccessError` identifies the failed stage. Disabling withdraws the invitation, stops discovery and allows a bounded shutdown.

### Three discovery channels and endpoint priority

1. **Assistant** (`assistant`) uses EasyTier MyGo's shared EasyTier and Tailscale networks. The service registers the actual listener port. Where the caller has no direct route, the assistant can proxy connections and forward incoming sockets for the same TLS checks.
2. **Built-in EasyTier** (`easytier`) uses a userspace profile via `easytier-core` on computers or `libeasytier_ffi.so` on Android. A matching active assistant network can take over the profile. A configured profile alone does not establish reachability.
3. **Direct and LAN** use manual addresses, eligible interface addresses and `_mygo._tcp.local.` DNS-SD (UDP 5353). LAN cards use `lan`. Filtering excludes proxy TUNs, VM and container bridges, cellular interfaces, synthetic addresses, DNS sentinels and bare zones. A hostname or advertisement is only a candidate.

Dial order is independent of channel numbering. `PeerCandidates` tries local overrides, then manual addresses shared by the peer, then automatic paths. `PUT /api/v1/peers/{nodeID}/addresses` with `manualAddresses` edits only local overrides. An empty list clears them. Preserve the case-sensitive public `networkId` with each normalized address. Identical sockets on different networks can lead to different devices. `WithPeerEndpoint` keeps proxy choice, DNS and connection reuse scoped to the route. A shared MyGo ID alone cannot combine application identities or move a fingerprint between paths.

### Passive snapshots and active resolution

`NetworkStatus`, discovery cards and local advertisements read existing observations without refreshing their timestamps or initiating DNS enrichment. `RefreshLocalEndpoints` rebuilds local advertisements. `RefreshDiscovery` actively probes candidates with a deadline. `ResolvePeerEndpoints(nil, …)` reads passively. A connection can resolve a name on its selected network and `ResolveAfterFailure` can seek untried paths. Route changes invalidate pending lookups. Routine discovery, advertisement and dialing omit reverse DNS. `EnrichPeerEndpointsByLocalPTR` is an explicit diagnostic that accepts a reverse name only after forward confirmation.

## Protocol v2, mutual TLS 1.3, and pinning

The pairing dialog clears its code and QR image on expiry, use, replacement or listener changes. Reopen it for a current invitation. A saved automatic `.local` address requires a matching live LAN service record. Manually entered hostnames retain their normal resolution. When a device changes ports, the client can recover its address from the selected network and verify the original certificate before saving the new path.

Each installation has a persistent self-signed Ed25519 certificate and private key outside SQLite. The application `nodeId`, shared `4×4` device `mygoNodeId` and SHA-256 fingerprint of the DER certificate serve different purposes. Names and platform labels are display hints. Paired requests verify the pinned certificate and operation grants. `/pair` and `/ping` negotiate the protocol and device kind. Long streams use bounded handshakes and response-header waits without a whole-body timeout.

`CreatePairingInvite` issues one six-digit code for up to five minutes. The QR URI includes ranked addresses, application ID, fingerprint and code, with an optional `mg` device ID within the 340-byte budget. Use, five incorrect attempts, replacement, expiry or listener withdrawal invalidates it. The desktop checks `InviteActive` before display or copy and uses `OnInvalidated` to discard the QR bitmap and copyable content. Previously copied text remains sensitive.

For a discovery card, use the authenticated loopback `POST /api/v1/peers/pair` twice.

1. Send `preview=true` and `intent` without a code. Copy `source`, `nodeId`, `mygoNodeId`, `certSha256` and `networkId` from one observation and place only its `peerAddr` in `addresses`. LAN omits the network ID. Assistant and built-in paths require it. `PreviewPairing` allows a missing fingerprint or a 16-hex prefix and returns the actual identities and full fingerprint from TLS.
2. Compare with the trusted invitation. Submit the returned `intent` and `code` with preview off. Keep legacy top-level address and fingerprint fields separate from `intent`. `PairWithIntent` requires the application ID and full 64-hex pin for discovered targets. Only read-only probes may race. One selected TLS connection carries one submission with proofs bound to both certificates. Resolution, probes and submission share an 18-second budget. After a mismatch, select again. After an uncertain submission, check the paired list before retrying.

`PairWithPeer` handles complete invitation URIs, manual addresses, URLs and MyGo IDs separately. Keep the full invitation to preserve identity constraints. A manual address alone supplies no expected certificate.

Android contacts paired computers when the app first appears, returns to the foreground, finishes pairing or learns about a usable route. Outbound contact leaves incoming access and LAN advertising off when disabled. Up to four catalog requests run at once. The library shows local media and cached entries while it connects, then refreshes as each authorized catalog arrives. A status bar distinguishes connecting, updating and unavailable computers. Pull down to join a running refresh or advance a pending retry. The phone honors a computer’s `Retry-After` and returns to normal maintenance after at most two short retries. Hiding the app cancels routine recovery. Active transfers keep their own network leases.

`RevokePeer` attempts an authenticated `/peer/v1/unpair`, removes trust and clears protected caches and pending offers while preserving local library media. An indirect `403 peer_revoked` prompts an independent pinned ping. Only explicit confirmation for the current pairing permits removal. Re-pairing resets sync state to `stream` and invalidates late results from the old session, even with the same certificate.

- **Bidirectional display-name propagation**: Authenticated `/peer/v1` requests exchange validated UTF-8 display names (1–64 runes, no control characters) via `X-Momo-Display-Name`, `/ping`, catalog manifests, and `POST /peer/v1/device/name` (allowing even listener-less Android clients to push renames immediately). Unauthenticated LAN UDP beacons never overwrite display names directly; a changed beacon triggers an authenticated mTLS `ProbePeer` verification first.

## Per-library authorization and `/peer/v1` routes

- **Paired default grants & explicit two-way sync**: Once paired, devices automatically receive streaming (`stream`), delegated downloads (`can_download`), personal-data sync (`can_sync_userdata`), and desktop AV1 worker assistance (`can_av1`) across all regular local libraries (excluding internal `<dataDir>/cache/offline` caches) until the device is revoked (`RevokePeer`). `peer_library_permissions.sync_mode` switches between `stream | sync` on computers (mobile peers remain in `stream` and reject `sync`). Delegated downloads use `/peer/v1/downloads/*` without ever exposing an `aria2` RPC port to peers.
- **Zero `root_path` exposure**: No `/peer/v1` endpoint ever returns a host's filesystem `root_path`. `Stream` endpoints (`catalog/changes`, `metadata/browse`, `metadata/summaries`, `works/{mediaID}`, `search`, `files/{fileID}/stream`) expose neither `root_path` nor `rel_path`; `Sync` endpoints exchange only normalized NFC forward-slash paths relative to the linked library root and transfer bytes strictly by `FileID` or `SidecarPathHash`.
- **Paused-guard signaling**: When a synced library holds an active outage or removal guard, `/peer/v1/sync/*` routes return `HTTP 423 Locked` with a redacted `GuardPayload` to authorized or previously bound peers (`HTTP 403` to unauthorized callers).
- **Personal data**. `backup.RegisterPeerRoutesWithNotify` mounts the [user data routes](backup-and-sync.md#user-data-op-log-sync) on the pinned mutual TLS listener. Both routes require the current pairing and `can_sync_userdata`. Missing permission returns HTTP 403. A response from a revoked or replaced pairing cannot commit a replay or advance that pairing's cursor. Online favorites can sync without any library binding.
- **Compatibility**. A push response with `onlineFavorites: true` advertises support for `online_favorite`. An older peer can still process other operations. Without that flag the sender retains the first online favorite for retry, even if the peer acknowledged the page.

| Route | Auth gate | Purpose |
|---|---|---|
| `POST /peer/v1/unpair` | paired | Notify an online peer to symmetrically remove pairing and clear caches while preserving local media files |
| `GET /peer/v1/userdata/ops` | `can_sync_userdata` | Pull authorized operations using `afterSeq`, `permVersion` and `limit` (default 500, maximum 1,000) |
| `POST /peer/v1/userdata/push` | `can_sync_userdata` | Apply authorized operations and return `applied`, `rejected` and `onlineFavorites` |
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
