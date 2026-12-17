# Security, privacy, updates, and packaging

Momo MyGo is private by default with zero telemetry, local App Lock, redacted notifications and
diagnostics, user-space login autostart, and safe pre-update SQLite snapshots with automatic
rollback.

## Privacy and App Lock (`internal/privacy`)

- **Zero telemetry**: Momo MyGo never collects usage metrics, crash media names, or library
  contents.
- **PIN App Lock**: `LockState.SetPIN` derives a 100,000-round salted HMAC-SHA256 digest and never
  stores plaintext PINs. `VerifyPIN` compares digests in constant time (`subtle.ConstantTimeCompare`)
  and enforces a 30-second cooldown after 5 consecutive failed attempts.
- **Screen privacy**: `Ctrl+Shift+B` / `Cmd+Shift+B` (or the footer eye button) instantly blurs
  covers and hides titles; `HideHistoryHome` keeps Continue Watching hidden on Home.
- **Redacted notifications & diagnostics**: `FormatRedactedNotification` and
  `Node.ExportDiagnosticsBundle` (`GET /api/v1/diagnostics`) scrub tokens, user paths, titles, and
  covers.

## Access boundaries and security audit

- Local HTTP API (`/api/v1/...`) binds strictly to loopback (`127.0.0.1`) while remote access is
  disabled and requires an in-memory session bearer token (`401 Unauthorized` otherwise).
- Peer access uses pinned Ed25519 mutual TLS 1.3 (`internal/peer`) and strictly `FileID`-addressed
  streams validated against registered library roots (`ResolveLocalStreamFile`), blocking `..`,
  URL-encoded traversal, and symlink escapes outside library roots.

## Autostart, signed updates, and rollback

- **User-space autostart & OS credential storage** (`internal/platform`): builds
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` entries on Windows,
  `~/.config/autostart/momo-mygo.desktop` on Linux, and
  `~/Library/LaunchAgents/io.momomygo.momo.plist` on macOS (validated with `plutil -lint`) — zero
  admin privilege escalation. `internal/platform/secrets.go` wraps MyGo OS credential storage
  (Keychain / Credential Manager / Secret Service) for opt-in secret storage.
- **Signed updates & rollback** (`internal/updater`): verifies Ed25519 release manifests and
  artifact SHA-256 checksums, creates a consistent `VACUUM INTO` pre-upgrade snapshot of
  `catalog.db`, `media.db`, and `userdata.db` (`PrepareSafeUpgrade`), and restores all three
  databases cleanly (`RollbackUpgrade`) if a migration or startup health check fails.

## Packaging and headless deployment

Every PC binary (`cmd/momo`) builds across all six desktop targets (`windows/{arm64,amd64}` and
`linux/{arm64,amd64}` with `CGO_ENABLED=0`, plus native `darwin/{arm64,amd64}` and pure-Go
`CGO_ENABLED=0` core packages) and runs identically in desktop GUI mode or `--headless` mode
(including Linux servers and Docker containers). On macOS, `go tool mygo build -platform
darwin/arm64` packages `Momo MyGo.app` with `packaging/icon.png` (`AppIcon.icns`), `Info.plist`,
all four `.lproj` localizations, and valid `codesign -vv --deep --strict` signatures.
