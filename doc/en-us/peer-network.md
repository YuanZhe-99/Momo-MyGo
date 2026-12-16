# PC Peer Networking, Pairing, and Authorization

Workflow 05 turns every Momo MyGo PC node into an authenticated, encrypted peer that can pair with
other PCs while preserving the local-first default.

## Remote access off by default

- Every new node boots with `RemoteAccessEnabled = false`. While off, no peer listener binds any
  network interface and UDP LAN discovery stays completely silent.
- Enabling remote access starts the node's mutual-TLS 1.3 `/peer/v1` HTTPS server (`internal/peer`)
  and opt-in UDP LAN discovery (`DefaultDiscoveryPort = 42890`). Toggling remote access off closes
  both immediately.

## Mutual TLS 1.3 and Ed25519 certificate pinning

- Each node generates a persistent Ed25519 keypair and self-signed X.509 v3 certificate
  (`peer_key.pem` at `0600` + `peer_cert.pem`) outside SQLite so database snapshots never carry
  private keys.
- **Zero plaintext peer bearer tokens:** `paired_peers` (`media.db` migration `5`) stores only the
  remote peer's public SHA-256 certificate fingerprint (`cert_sha256`).
- **Single-use pairing:** `CreatePairingInvite` issues a 6-digit single-use code (5-minute TTL)
  and `momo://pair?addr=...&node=...&fp=...&code=...` URI. Five failed pairing attempts invalidate
  the active code automatically. `POST /peer/v1/pair` binds the code to both nodes' TLS leaf
  certificates via HMAC-SHA256 (`clientCertDER || serverCertDER`), rejecting MITM fingerprint
  mismatches.
- **Revocation:** `RevokePeer` deletes `paired_peers` and `peer_library_permissions`, purges all
  `catalog_entries`, `peer_cursors`, `peer_metadata_cache`, and cached `peer-<nodeID>-*` cover
  assets, and immediately rejects subsequent mTLS handshakes with `HTTP 403`.

## Per-library, per-operation authorization

- `peer_library_permissions` enforces deny-by-default permissions per `(node_id, library_id)`
  across six operations: `Browse`, `Play`, `Edit`, `Backup`, `AV1`, and `Files`.
- Unshared libraries never expose catalog entries, metadata, or `FileID` streams to peers.
