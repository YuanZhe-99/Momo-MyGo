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
- **Redacted notifications, UI notices & diagnostics**: `FormatRedactedNotification` (delivered via
  `mygo.NewNotification` when enabled on desktop, including tray-minimized startup), `uiErr` notice
  formatting across desktop and mobile views, and `Node.WriteDiagnosticsJSON` /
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
  `~/Library/LaunchAgents/io.momomygo.momo.plist` on macOS (validated with `plutil -lint`) passing
  `--mygo-opened-at-login` so login launches start quietly in the system tray / menu bar while
  owning the desktop single-instance lock — zero admin privilege escalation.
  `internal/platform/secrets.go` wraps MyGo OS credential storage (Keychain / Credential Manager /
  Secret Service) and is injected by `cmd/momo` into `core.Node` (scoped by `--profile` or
  `--data-dir`) to persist optional Fetch API keys/cookies; Settings honestly displays `Encrypted`
  only when an OS store is attached (`Memory only` otherwise).
- **Single-instance & data-dir locks, signed updates & rollback** (`cmd/momo`, `internal/platform`,
  `internal/gui/update.go`, `internal/updater`): GUI launches call
  `mygo.App.RequestSingleInstanceLock()` (forwarding `momo://` deep-link arguments on Windows and
  Linux to the running instance), and both GUI and `--headless` launches acquire an OS-kernel
  exclusive lock on `<dataDir>/momo.instance.lock` (`platform.LockDataDir`) **before** `core.Open`
  so concurrent processes never touch live SQLite files or collide on peer ports. On startup,
  `mygo.Updater.RolledBack()` automatically restores the matching `upgrade-backup-<version>`
  snapshot before opening databases, and `WhenReady` calls `mygo.Updater.ConfirmStart()`.
  `internal/updater` verifies Ed25519 release manifests and artifact SHA-256 checksums, creates a
  consistent `VACUUM INTO` pre-upgrade snapshot of `catalog.db`, `media.db`, and `userdata.db`
  (`PrepareSafeUpgrade`) before `mygo.Update.Install`, and restores all three databases cleanly
  (`RollbackUpgrade` / `StageLocalDBRestore`) if a migration or startup health check fails.

## Packaging and headless deployment

Every PC binary (`cmd/momo`) builds across all six desktop targets (`windows/{arm64,amd64}` and
`linux/{arm64,amd64}` with `CGO_ENABLED=0`, plus native `darwin/{arm64,amd64}` and pure-Go
`CGO_ENABLED=0` core packages) and runs identically in desktop GUI mode or `--headless` mode
(including Linux servers, NAS units, and unprivileged multi-stage Docker containers via
`Dockerfile`). On macOS, `go tool mygo build -platform darwin/arm64` packages `Momo MyGo.app` with
`packaging/icon.png` (`AppIcon.icns`), `Info.plist`, all four `.lproj` localizations, and valid
`codesign -vv --deep --strict` signatures.

## CI and release signing

`.github/workflows/ci.yml` runs formatting, multi-OS `go vet`, four-locale ARB parity,
`tools/checkdocs`, `govulncheck`, `gitleaks`, Linux/macOS/Windows tests (`default`, `CGO_ENABLED=0`,
`-race`, and `mygo vet`), and 16 KB page-aligned Android `arm64-v8a` APK verification on pushes and
pull requests. `.github/workflows/release.yml` mirrors Kyokai's release signing conventions without
requiring a privileged helper-bundle key (Momo MyGo ships a single user-space binary):

- **Updates (Ed25519):** `mygo.json` carries the public key (`updates.publicKey`) for the MyGo
  updater. Release builds sign update archives, deltas, and `update-<target>.json` when the
  `MYGO_UPDATER_PRIVATE_KEY` GitHub secret is configured.
- **macOS code signing:** release builds import the maintainer's shared Apple Development
  certificate via `MOMO_MYGO_MACOS_CERT_P12` and `MOMO_MYGO_MACOS_CERT_PASSWORD` into an ephemeral
  keychain so privacy and Keychain grants persist across updates (not notarized; falls back to ad
  hoc signing when unset).
- **Android release signing:** release builds sign `momo-mygo-<version>.apk` and `.aab` (`arm64-v8a`,
  verified 16 KB page-aligned via `zipalign -c -P 16 4`) using a dedicated PKCS12 RSA-4096 keystore
  supplied via `MOMO_MYGO_ANDROID_KEYSTORE`, `MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`,
  `MOMO_MYGO_ANDROID_KEY_ALIAS` (`momomygo`), and `MOMO_MYGO_ANDROID_KEY_PASSWORD` (falls back to
  debug signing when unset).
- **Windows:** installers are not Authenticode-signed; SmartScreen warns on first launch.
- **Key custody:** private keys, certificates, and passwords are never committed to this repository;
  they live only in GitHub secrets and the maintainer's offline copy.
