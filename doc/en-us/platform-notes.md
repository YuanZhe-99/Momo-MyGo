# Platform notes

Momo MyGo supports **Windows**, **macOS**, **Linux**, **headless Linux / NAS / Docker**, and **Android**. This document summarizes how each platform integrates file safety, credential storage, native playback, hardware media acceleration, background lifecycle, and packaging, along with verification coverage and current platform-specific limitations.

## Platform overview

| Platform | Architectures | Atomic File Safety & Locking | Credentials & Autostart | Video Playback & Acceleration | Packaging |
|---|---|---|---|---|---|
| **Windows** | x64, ARM64 | Win32 `MoveFileExW` (no replace), `LockFileEx` instance lock, NTFS case/UNC root guard | Windows Credential Manager; `HKCU\...\Run` (`CREATE_NO_WINDOW`) | MyGo `ui/video` (`Media Foundation`), Win32 display power request, optional `ffmpeg` (`NVENC`/`QSV`/`AMF`/`SVT-AV1`) | Per-user NSIS `.exe` installer & portable `.zip` |
| **macOS** | Apple silicon (`arm64`), Intel (`x64`) | `renameatx_np(..., RENAME_EXCL)`, `flock` instance lock, APFS NFC/NFD & symlink-prefix root guard | macOS Keychain; `~/Library/LaunchAgents/io.momomygo.momo.plist` | MyGo `ui/video` (`AVFoundation`), VideoToolbox H.264/HEVC live transcoding, optional `ffmpeg` (`SVT-AV1`, `libvmaf`) | Signed `.app` bundle & `.dmg` disk image (macOS 14+) |
| **Linux** | x64, ARM64 | `renameat2(..., RENAME_NOREPLACE)`, `flock` instance lock, mountpoint & `.momo-root-id` guard | Secret Service keychain (fallback to memory-only); `~/.config/autostart/momo-mygo.desktop` | MyGo `ui/video` (`GStreamer`), optional `ffmpeg` (`NVENC`/`QSV`/`AMF`/`SVT-AV1`, `libvmaf`) | `.deb` package & rootless `.tar.gz` (`install.sh`) |
| **Headless / Docker** | x64, ARM64 | `renameat2(..., RENAME_NOREPLACE)`, `flock` data-dir lock | `MOMO_API_TOKEN` in-memory bearer auth; memory-only provider secrets unless keyring present | Source-node HTTP `206` Range, `ffmpeg` Direct Stream & Live Transcode, local/worker AV1 | `momo --headless` (`CGO_ENABLED=0`) & unprivileged `Dockerfile` (`debian:bookworm-slim` + `ffmpeg`) |
| **Android** | ARM64 (Android 8.0+) | App-sandbox atomic writes, SAF verified **Save a copy** archive export | Android Keystore (`AES/GCM/NoPadding`) + `BiometricPrompt` | AndroidX Media3 / ExoPlayer (`1.5.1`), `MediaCodec` AV1/HEVC/H.264 probes, `FLAG_KEEP_SCREEN_ON` | 16 KB page-aligned `.apk` & `.aab` (**Full** with `libaria2c.so` & **Store** `-store`) |

## Windows

- **Window shell & lifecycle**: Runs entirely unprivileged in user space with a frameless Windows 11 Mica shell (`VibrancyMica`), custom caption buttons, system tray background operation, single-instance deep-link forwarding (`momo://pair`), and console-free login autostart (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`).
- **NTFS & network-share safety**: `safefs.LinkOrMoveNoOverwrite` uses `MoveFileExW` without `MOVEFILE_REPLACE_EXISTING` so moves and renames fail atomically rather than overwriting existing files; case-only renames on NTFS execute via a two-hop sibling rename, and `PathWithinRoot` handles mixed drive-letter casing, slash styles, and UNC/SMB mounts while rejecting reparse-point escapes and reserved Windows device names.
- **Playback & media tools**: Built-in playback uses `Media Foundation` and acquires Windows display/system power requests exclusively while a visible video is actively playing. Optional `aria2` installs as a checksum-verified user-space binary (`1.37.0-motrix.28`) managed over a private loopback port.

## macOS

- **Window shell & macOS integration**: Targets macOS 14.0+ on both Apple silicon (`arm64`) and Intel (`x64`), featuring native sidebar vibrancy (`VibrancySidebar`), traffic-light-aligned sidebar and top-bar controls with symmetric `8 pt` floating pane margins, `Template` Retina menu-bar icons (`36×36`), optional Dock hiding when closed to the menu bar (`ActivationPolicyAccessory`), and `plutil`-validated `LaunchAgents` login autostart.
- **APFS & symlink-aware containment**: Uses `renameatx_np` with `RENAME_EXCL` for atomic non-overwriting moves, reconciles APFS Unicode NFC/NFD normalization and case-insensitivity without catalog churn, and resolves existing parent prefixes (`resolveExistingPrefix`, such as `/var` → `/private/var` and `/Volumes/*`) on both roots and candidate paths.
- **Code signing & media hardware**: Release `.app` bundles and `.dmg` images are signed with an Apple Development certificate (`codesign --verify --deep --strict`) so Keychain and local-network permissions persist across updates; because builds are not Apple-notarized, browser downloads require clearing quarantine once (`xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"`). Runtime FFmpeg probes separate VideoToolbox H.264/HEVC live transcoding from permanent AV1 encoders (`libsvtav1`), accurately reporting AV1 hardware decode capability per Apple silicon generation.

## Linux and headless deployments

- **Lightweight desktop dependencies**: Desktop `.deb` and `.tar.gz` packages set `linux.webview: false` in `mygo.json`, requiring only GTK 3 and `libayatana-appindicator3-1` (falling back gracefully when no tray host is present) with zero WebKitGTK dependency, paired with GStreamer (`ui/video`) for built-in playback.
- **Filesystem & headless parity**: Uses `renameat2` with `RENAME_NOREPLACE` for race-free atomic moves and detects unmounted or empty SMB/NFS mountpoints via `.momo-root-id` markers and `CheckRootHealth` before any scan or sync pass. Running `momo --headless` (directly on a server/NAS or via the unprivileged `UID 10001` `Dockerfile`) executes the exact same pure-Go (`CGO_ENABLED=0`) core, SQLite databases, download queue, and pinned mTLS 1.3 `/peer/v1` service; when no desktop Secret Service daemon is available, `SecretStore.IsAvailable()` automatically falls back to in-memory credential handling and labels Settings accordingly.

## Android

- **Adaptive UI & lifecycle**: Runs on ARM64 devices with Android 8.0+ (API 26+), providing a floating bottom dock on phones, automatic left Navigation Rail + two-pane master-detail split on unfolded foldables and tablets (`androidx.window` `FoldingFeature`), Android 12+ Material You dynamic colors, concurrent foreground peer reconnection with pull-to-refresh, and automatic progress flush, playback pause, and App Lock engagement on `OnHide`.
- **Media3 playback, gestures & wake lock**: Embeds AndroidX Media3 / ExoPlayer (`1.5.1`) over localhost-only Range/Live Transcode tickets (`mygo_network_security.xml` permits cleartext strictly on `localhost` / `127.0.0.1` / `::1` while PC traffic uses pinned mTLS 1.3), supporting in-app audio/subtitle track selection, automatic aspect-ratio orientation and display-cutout bleed, horizontal seek preview, optional vertical window-brightness and player-volume swipes, and `FLAG_KEEP_SCREEN_ON` during active visible playback.
- **Two 16 KB page-aligned channels**: `packaging/android/build.sh` and `verify.py` produce and validate both the **Full** channel (bundling `libaria2c.so` `1.37.0` + corresponding open-source archive for on-device HTTP(S)/torrent/magnet downloads) and the **Store** (`-store`) channel (pure application `.so` only, supporting local HTTP(S) downloads plus delegated paired-PC torrent/magnet downloads), enforcing 16 KB ELF segment and `zipalign -P 16` compatibility for Android 15+ devices.

## Verification coverage

Continuous integration (`.github/workflows/ci.yml`) executes on every push and pull request across Linux (`x64`, `ARM64`), macOS (`arm64`, plus universal `arm64` + `amd64` `.dmg`/`.app` packaging checks), Windows (`x64`, `ARM64`), and Android (`arm64-v8a` Full and Store channels):

- Static and structural gates: `gofmt`, cross-OS `go vet`, `go tool mygo vet .`, four-locale ARB checks (`go tool mygo i18n check -generated`), `go run ./tools/checkdocs`, `govulncheck`, and `gitleaks`.
- Core, sync, and UI suites: `default`, `CGO_ENABLED=0`, and `-race` test suites covering multi-node pinned mTLS 1.3 pairing, catalog and symmetric file sync, outage guards, legacy three-database schema upgrades and interrupted-migration rollbacks, download grants and `aria2` staging, Peach/Jellyfin read-only migration, and multi-locale desktop/phone/foldable/tablet UI layouts via `ui.NewTester`.
- Live media and packaging suites: Real `ffmpeg`/`ffprobe` Direct Play, Direct Stream, Live Transcode, and permanent `libsvtav1` + VMAF/SSIM verification in `MyGo-MediaCore`, macOS `.dmg` mount + `codesign --strict` + `lipo` architecture checks, and `packaging/android/verify.py` + `zipalign` + `apksigner` checks on both Android channels.

## Known limitations

- **Desktop in-app audio/subtitle track switching**: Upstream MyGo `ui/video` (`v1.0.0-beta.14`) does not yet expose multi-track audio or subtitle enumeration/selection APIs on desktop. Desktop users can switch editions and transcode quality in-app and hand off multi-track playback to external players (such as MPV or VLC) in one click; Android supports in-app audio and subtitle track selection natively via Media3.
- **Windows frame-zero thumbnail reader offset**: On Windows Media Foundation (`IMFSourceReader`), `ui/video.NewReader` can return an early reordered frame on H.264 streams with MPEG-4 edit lists; Momo MyGo does not rely on `ui/video.NewReader` for frame-accurate verification.
- **External `ffmpeg` / `ffprobe` requirement on desktop & headless**: Momo MyGo does not bundle FFmpeg inside desktop installers (the `Dockerfile` includes `ffmpeg` from Debian). Live playback transcoding, lossless remuxing, and permanent AV1 optimization activate automatically when `ffmpeg` and `ffprobe` are present on `PATH`, and hardware AV1 encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`) require matching GPU drivers verified by the live synthetic encoder probe.
- **Android Store channel BitTorrent delegation**: By design, the `-store` Android APK/AAB omits the standalone `libaria2c.so` executable; `.torrent` and `magnet:` jobs submitted on a Store build execute on an authorized paired computer rather than locally on the phone.
- **Desktop OS notarization / Authenticode**: macOS builds use an Apple Development signature without Apple notarization (requiring a one-time `xattr -dr com.apple.quarantine` after browser download), and Windows installers are not Authenticode-signed (triggering a standard SmartScreen prompt on first launch).
