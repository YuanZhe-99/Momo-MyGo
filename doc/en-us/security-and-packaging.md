# Security, privacy, updates, and packaging

The [Android build scripts](development.md) check both channels. The full APK and bundle retain their original names and ship alongside corresponding engine sources and license texts. Store artifacts have a `-store` suffix. Their native entries contain only the application library. `verify.py` reads the APK and AAB directly and checks every ARM64 load segment for 16 KB page compatibility. During a full build it also rejects a packaged `libaria2c.so` that differs from the file under `MEDIA_ARIA_JNI`. A standalone check without that directory covers structure and alignment only. The transfer engine uses a separate private RPC credential on each launch. Sensitive download links stay encrypted in the queue and out of the shared catalog.

Task and diagnostic logs remove the entire value of authorization, proxy authorization and cookie headers, including schemes and multi-part credentials.

Momo MyGo is private by default with zero telemetry, local App Lock, redacted notifications and
diagnostics, user-space login autostart, and safe pre-update SQLite snapshots with integrity-checked
rollback.

## Privacy and App Lock (`MyGo-MediaCore/privacy`)

- **Zero telemetry:** Momo MyGo never collects usage metrics, crash media names, or library
  contents.
- **PIN App Lock & persisted lockout:** `LockState.SetPIN` derives a 100,000-round salted
  HMAC-SHA256 digest and never stores plaintext PINs. `VerifyPIN` compares digests in constant time
  (`subtle.ConstantTimeCompare`) and enforces a 30-second cooldown after 5 consecutive failed
  attempts. `FailedAttempts` and `CooldownUntil` are JSON-serialized on `LockState` and persisted
  after `VerifyPIN` (on both unlock and disable flows in `internal/momo/gui/lock.go`) so restarting the
  application cannot bypass the lockout.
- **Screen privacy:** `Ctrl+Shift+B` / `Cmd+Shift+B` (or the footer eye button) instantly blurs
  covers and hides titles; `HideHistoryHome` keeps Continue Watching hidden on Home.
- **Redacted notifications, UI notices & diagnostics:** `NormalizeNotificationKind` maps arbitrary
  kinds to fixed privacy-safe categories (`scan`, `backup`, `optimizer`, `sync`, `task`) paired with
  `FormatRedactedNotificationWithLabel` (delivered via `mygo.NewNotification` on desktop, including
  `sync_warning` and tray-minimized startup). `uiErr` notice formatting, `storage.RedactLog` (also
  scrubbing `/Volumes`, `/mnt`, `/media`, UNC paths, `X-Momo-Token`, and full `Cookie`/`Set-Cookie`),
  and `GET /api/v1/diagnostics` scrub tokens, user paths, titles, and covers.

## Access boundaries and security audit

- Local HTTP API (`/api/v1/...`) binds strictly to loopback (`127.0.0.1`) while remote access is
  disabled and requires an in-memory session bearer token (`401 Unauthorized` otherwise).
- Peer access uses pinned Ed25519 mutual TLS 1.3 (`MyGo-MediaCore/peer`, protocol v2) and strictly
  `FileID`-addressed streams validated against registered library roots (`ResolveLocalStreamFile`),
  blocking `..`, URL-encoded traversal, and symlink escapes. No `/peer/v1` route exposes `root_path`;
  paused sync guards return `423 Locked` only to authorized/snapshotted peers (`403` to strangers).

## Autostart, signed updates, and rollback

- **User-space autostart & OS credential storage (`MyGo-MediaCore/platform`):** Builds
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` entries on Windows (spawning `reg.exe` with
  `CREATE_NO_WINDOW` `0x08000000` and `HideWindow = true` so no console flashes),
  `~/.config/autostart/momo-mygo.desktop` on Linux, and
  `~/Library/LaunchAgents/io.momomygo.momo.plist` on macOS (validated with `plutil -lint`) passing
  `--mygo-opened-at-login` — zero admin privilege escalation. `SecretStore.IsAvailable()` performs a
  read-only probe (`__momo_probe__`, returning `true` on `ErrSecretNotFound` and `false` when the OS
  backend is unreachable such as headless Linux/Docker without Secret Service). `cmd/momo` calls it
  once at startup before attaching `SecretStore` and loading saved Fetch credentials; Settings
  honestly displays `Encrypted` only when attached (`Memory only` otherwise).
- **Single-instance & data-dir locks, signed updates & rollback (`cmd/momo`, `MyGo-MediaCore/platform`,
  `internal/momo/gui/update.go`, `MyGo-MediaCore/updater`):** GUI launches call
  `mygo.App.RequestSingleInstanceLock()` (forwarding `momo://` deep links on Windows/Linux), and
  both GUI and `--headless` acquire an OS-kernel exclusive lock on `<dataDir>/momo.instance.lock`
  (`platform.LockDataDir`) before `core.Open`. On startup, `mygo.Updater.RolledBack()` restores the
  matching `upgrade-backup-<version>` snapshot before opening databases (logging any error redacted),
  and `WhenReady` calls `mygo.Updater.ConfirmStart()`. `MyGo-MediaCore/updater` verifies Ed25519 manifests
  and artifact SHA-256 checksums and takes `VACUUM INTO` snapshots (`PrepareSafeUpgrade`).
  `RollbackUpgrade` stages all three databases into `<dataDir>/db/.rollback.tmp` and runs read-only
  `PRAGMA integrity_check` on every staged file (closing handles before renaming for Windows)
  **before** moving or removing any live database file or WAL/SHM sidecar.

## Packaging, brand icons, and headless deployment

Every PC binary (`cmd/momo`) builds across all six desktop targets (`windows/{arm64,amd64}` and
`linux/{arm64,amd64}` with `CGO_ENABLED=0`, plus native `darwin/{arm64,amd64}` and pure-Go
`CGO_ENABLED=0` core packages) and runs identically in desktop GUI or `--headless` mode (including
Linux servers, NAS units, and unprivileged multi-stage Docker containers via `Dockerfile`).

- **Unified app icon & Retina tray templates:** `packaging/icon.png` (1024×1024 macOS squircle
  margin, `#FFB38A → #F0627E` gradient, white twin-leaf curved-crease peach) and
  `packaging/android/foreground.png` (432×432 transparent, centered inside the 66/108 adaptive safe
  zone for `mygo.json` `#161213`) match the in-app mark. Desktop tray assets
  (`internal/momo/gui/assets/tray-darwin.png` 36×36, `internal/momo/gui/assets/tray.png` 48×48) are pure-black
  `#000000` + alpha templates loaded with `IconIsTemplate: true`. On macOS,
  `go tool mygo build -platform darwin/arm64` packages `Momo MyGo.app` with `AppIcon.icns`,
  `Info.plist`, all four `.lproj` localizations, and valid `codesign -vv --deep --strict` signatures.

## CI and release signing

`.github/workflows/ci.yml` runs formatting, multi-OS `go vet`, four-locale ARB parity,
`tools/checkdocs`, `govulncheck`, `gitleaks`, Linux/macOS/Windows tests (`default`, `CGO_ENABLED=0`,
`-race`, and `mygo vet`), and 16 KB alignment and engine checks for both Android channels. On Linux
amd64 and macOS it also selects the real FFmpeg tests in the resolved MediaCore module. The live
transcode must run. Record any skipped AV1 jobs separately. The macOS runner builds both disk images,
mounts them read-only and verifies the ad hoc signature and executable architecture in each. This
does not validate a developer certificate, notarization or an upgrade on a user's Mac.

`.github/workflows/release.yml` mirrors Kyokai's release signing conventions without
requiring a privileged helper-bundle key (Momo MyGo ships a single user-space binary):

- **Updates (Ed25519):** `mygo.json` carries `updates.publicKey`; release builds sign update
  archives, deltas, and `update-<target>.json` when `MYGO_UPDATER_PRIVATE_KEY` is configured.
- **macOS code signing:** release builds import the Apple Development certificate via
  `MOMO_MYGO_MACOS_CERT_P12` and `MOMO_MYGO_MACOS_CERT_PASSWORD` (not notarized; falls back to ad
  hoc signing when unset).
- **Android release signing:** release builds sign `momo-mygo-<version>.apk` and `.aab` (`arm64-v8a`,
  verified 16 KB page-aligned via `zipalign -c -P 16 4`) using `MOMO_MYGO_ANDROID_KEYSTORE`,
  `MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`, `MOMO_MYGO_ANDROID_KEY_ALIAS` (`momomygo`), and
  `MOMO_MYGO_ANDROID_KEY_PASSWORD` (falls back to debug signing when unset).
- **Windows:** installers are not Authenticode-signed; SmartScreen warns on first launch.
- **Key custody:** private keys, certificates, and passwords are never committed to this repository;
  they live only in GitHub secrets and the maintainer's offline copy.
