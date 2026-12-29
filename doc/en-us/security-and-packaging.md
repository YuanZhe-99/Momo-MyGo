# Security, privacy, updates, and packaging

Momo MyGo is private by default: zero telemetry, local App Lock, instant Privacy Blur, header- and path-redacted logs and diagnostics, unprivileged login autostart, verified unified Android builds, and Ed25519-signed desktop updates with integrity-checked SQLite rollback.

## Privacy and App Lock

- **Zero telemetry**: Momo MyGo never collects usage metrics, crash reports, media titles, or library contents.
- **PIN & biometric App Lock (`MyGo-MediaCore/privacy`)**: `LockState.SetPIN` derives a 100,000-round salted HMAC-SHA256 digest and never stores plaintext PINs. `VerifyPIN` compares digests in constant time (`subtle.ConstantTimeCompare`), enforces a 30-second cooldown after 5 consecutive failed attempts, and persists `FailedAttempts` and `CooldownUntil` to disk so restarting the app cannot bypass an active cooldown. Android additionally integrates `BiometricPrompt` / device-credential unlock and locks automatically on app backgrounding (`OnHide`); desktop locks automatically on idle timeout or OS screen lock.
- **Screen privacy (`Privacy Blur`)**: Pressing `Ctrl+Shift+B` (`⌘⇧B` on macOS) or clicking the footer privacy icon immediately blurs covers, masks titles, and hides sensitive metadata; `HideHistoryHome` hides **Continue Watching** on Home, and locking the app discards unsaved download drafts.
- **Redacted logs, notifications & diagnostics**: Task logs, UI error notices, desktop notifications (`scan`, `backup`, `optimizer`, `sync`, `task`), and `GET /api/v1/diagnostics` (including FFmpeg/FFprobe status, probed AV1 encoder capabilities and failure reasons, recent tasks, and recent optimizer jobs) pass through `storage.RedactLog` and `ProbeReport.Redacted()`, removing the entire value of `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, and `X-Momo-Token` headers (including schemes and multi-part credentials) as well as API keys, media titles, and user/UNC/mount filesystem paths (`/Users`, `/home`, `/Volumes`, `/mnt`, `/media`, Windows drive paths).

## Access boundaries

- **Loopback bearer API**: `/api/v1/*` binds strictly to `127.0.0.1` by default and requires a per-process 256-bit bearer token on every request (`HTTP 401` otherwise). Managed `aria2` processes use a fresh ephemeral loopback RPC credential on each launch, and sensitive download URLs/magnets are encrypted at rest in `media.db` and excluded from `catalog.db` and scoped exports.
- **Pinned mutual TLS 1.3 & `FileID`-only media access**: Remote access stays disabled until turned on. Paired devices authenticate via pinned Ed25519 X.509 leaf certificates (protocol v2) and per-`(node, library)` grants. Remote streams and sync transfers address media strictly by 128-bit `FileID` or `SidecarPathHash`, verified against registered library roots (`safefs.PathWithinRoot`) to block `..`, URL-encoded traversal, and symlink escapes. No `/peer/v1` endpoint exposes `root_path`, and paused sync guards return `HTTP 423 Locked` only to authorized or previously bound peers (`HTTP 403` to others).

## Autostart, signed updates, and rollback

- **User-space login autostart & keychain probing (`MyGo-MediaCore/platform`)**: Desktop login autostart runs entirely in user space without administrator elevation — writing `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` on Windows (`CREATE_NO_WINDOW`, zero console flash), `~/Library/LaunchAgents/io.momomygo.momo.plist` on macOS, and `~/.config/autostart/momo-mygo.desktop` on Linux with `--mygo-opened-at-login` (starting quietly in the system tray / menu bar). At startup, `SecretStore.IsAvailable()` runs a read-only probe before attaching the OS credential store; headless environments without a keychain report **`Memory only`** rather than claiming encrypted persistence.
- **Instance locks, Ed25519 updates & pre-open DB rollback (`cmd/momo`, `MyGo-MediaCore/updater`)**: Desktop launches claim `mygo.App.RequestSingleInstanceLock()` (forwarding `momo://` deep links to the active window), and both GUI and `--headless` modes acquire an OS kernel lock on `<dataDir>/momo.instance.lock` before opening SQLite. Desktop self-updates verify Ed25519 manifests (`mygo.json` `updates.publicKey`) and SHA-256 digests, capture a three-database `VACUUM INTO` snapshot (`PrepareSafeUpgrade`) before applying an update, and automatically retain at most **7** local `upgrade-backup-*` snapshots (`updater.DefaultMaxBackups`), cleaning up older snapshots automatically. If `mygo.Updater.RolledBack()` reports a failed launch, `RollbackUpgrade` stages the matching `upgrade-backup-<version>` databases into `db/.rollback.tmp` and verifies `PRAGMA integrity_check` on all three files before replacing live databases.

## Packaging, brand icons, and headless deployment

- **Unified desktop & headless binary**: `cmd/momo` builds cleanly across `windows/{amd64,arm64}`, `darwin/{arm64,amd64}`, and `linux/{amd64,arm64}`, running either the native desktop GUI or `--headless` daemon (including inside the unprivileged multi-stage `Dockerfile` on `debian:bookworm-slim` with `ffmpeg` and `UID/GID 10001`).
- **Unified verified Android build (`packaging/android/`)**:
  - Produces a single ARM64 package (`Momo-MyGo-<version>-android-arm64.{apk,aab}`) bundling `libmygoapp.so`, `libaria2c.so` (`aria2 1.37.0` + OpenSSL `3.5.10` + zlib `1.3.1`), and `libeasytier_ffi.so` (`EasyTier v2.7.2`), together with a matching `-sources.tar` open-source bundle (`sources.sh`).
  - `verify.py` inspects both the APK and AAB directly: verifying 16 KB ELF `PT_LOAD` segment alignment across all three ARM64 `.so` entries, confirming `libaria2c.so` and `libeasytier_ffi.so` match `MEDIA_JNI_LIBS` byte-for-byte, checking the merged `AndroidManifest.xml` (`MyGoIdentityProvider` + `<queries>`) via `aapt2 dump xmltree`, and running `zipalign -c -P 16 4` plus `apksigner verify`.
- **Brand icons & tray templates**: `packaging/icon.png` (`1024×1024`), `packaging/android/foreground.png` (`432×432`, centered inside the `66/108` adaptive safe zone over `#161213`), and in-app brand marks share the twin-leaf peach emblem; desktop tray icons (`tray-darwin.png` `36×36`, `tray.png` `48×48`) use pure-black alpha templates (`IconIsTemplate: true`) for automatic light/dark menu-bar tinting.

## CI and release signing

- **Continuous integration (`.github/workflows/ci.yml`)**: Runs `gofmt`, cross-OS `go vet` (`windows`, `darwin`, `linux`), four-locale ARB verification (`mygo i18n check -generated`), `tools/checkdocs`, `govulncheck`, `gitleaks`, unit tests (`default`, `CGO_ENABLED=0`, `-race`, and `mygo vet`) across Linux, macOS, and Windows (`x64` and `ARM64`), real FFmpeg `MyGo-MediaCore` streaming/optimizer suites on Linux and macOS, ad-hoc macOS `.dmg`/`.app` architecture and `codesign --strict` checks, and 16 KB + manifest verification of the unified Android package.
- **Release signing (`.github/workflows/release.yml`)**:
  - **Desktop updates (Ed25519)**: Signs update archives, binary deltas, and `update-<target>.json` manifests when `MYGO_UPDATER_PRIVATE_KEY` is configured.
  - **macOS**: Signs `.app` bundles and `.dmg` images with an Apple Development certificate (`MOMO_MYGO_MACOS_CERT_P12` and `MOMO_MYGO_MACOS_CERT_PASSWORD`; not Apple-notarized, falling back to ad-hoc signing when unset).
  - **Android**: Signs the unified APK and AAB with `MOMO_MYGO_ANDROID_KEYSTORE`, `MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`, `MOMO_MYGO_ANDROID_KEY_ALIAS`, and `MOMO_MYGO_ANDROID_KEY_PASSWORD`, publishing corresponding engine sources (`-sources.tar`) and `SHA256SUMS.txt`.
  - **Windows**: Ships per-user NSIS `.exe` installers and portable `.zip` archives (not Authenticode-signed).
  - **Key custody**: Private keys, certificates, and passwords are never stored in the repository; they reside exclusively in GitHub Secrets and offline maintainer backups.

## CI and release verification

`CI` runs on pull requests, pushes to `main` and manual dispatch. The `Result` job checks the expected jobs against the change classification. Ordinary documentation edits can omit platform jobs. An unknown base, a change to the version history or a manual check runs the full matrix. `GOWORK=off` isolates the module. CI runs `python3 -B -m unittest discover -s .github/scripts` and validates the workflow syntax with a checksum-pinned actionlint binary.

Run `Release` manually for a preview without production signing keys or publication. Pull requests that change delivery scripts also get a preview. Only a pushed annotated `vX.Y.Z` tag can publish. Push the commit first, let the full `main` CI pass, then push the tag. Preflight checks the exact commit, the version and both histories. Publication verifies the remote draft and the published files. A conflicting draft or a public release is never overwritten. The `release-preview` artifact contains the bilingual page.

`.github/distribution.json` lists the platform targets and the mapping from build outputs to manual downloads. Only the public names of standalone installers, disk images and portable ZIPs change during staging. Older releases keep their original names. The application continues to read the existing `update-<os>-<arch>.json` feed. Every signed update must have a matching target, URL, byte count and signature. The release publishes the platform download table, signing status, checksums and links to the tagged sources.

Separate Linux and macOS race jobs run alongside ordinary tests. Android builds prepare aria2 and EasyTier in separate temporary directories before combining the libraries and checking the APK, AAB and corresponding sources.

### Runner selection

Hosted runners are the default. `MYGO_MACOS_ARM64_RUNNER`, `MYGO_MACOS_X64_RUNNER` and `MYGO_LINUX_ARM64_RUNNER` select `github` or `self-hosted` for existing targets. `MYGO_MACOS_RELEASE_RUNNER` selects a separate signing Mac where applicable. Provide a read-only `MYGO_RUNNER_READ_TOKEN` for the repository runner inventory. Before dispatch, `MYGO_RUNNER_FALLBACK=github` chooses the matching hosted platform if no eligible runner is available. Set `stop` to fail instead. After dispatch, GitHub queues the selected job. Cancel and rerun it if the machine goes offline.

Use isolated ephemeral workers restricted to trusted workflows. Standard self-hosted labels must include OS, architecture and `mygo-native` for tests, `mygo-release` for signing or `mygo-apple-lab` for the isolated Linux ARM64 job. Labels alone cannot restrict access. Keep untrusted pull requests on hosted runners. Configure access controls before registering a worker.

`MYGO_MACOS_UNDER_LINUX` defaults to `off`. `manual` accepts a manual experiment on `main`, and `shadow` also runs alongside pushes to `main`. The experiment cross-compiles for Darwin without an Apple SDK. Only an authorized, separately provisioned Linux worker with `MYGO_APPLE_LAB_APPROVED=true` can run the optional `/opt/mygo-lab/bin/macos-under-linux` adapter. It receives `--source`, `--output` and `--commit`. No release consumes these outputs. Native checks remain required.
