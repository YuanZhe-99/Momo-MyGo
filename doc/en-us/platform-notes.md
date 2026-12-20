# Platform notes

## Display power during playback

With the plugged-in override disabled and the screen timeout set to 10 seconds, an Android 16 ARM64 emulator went to sleep during playback on the previous build. The updated store debug APK kept the screen on through 17 seconds without input while playing a 120-second synthetic AVC/AAC stream. Android reported the activity as the window holding the display. Pausing cleared the request and allowed the display to sleep. Resume, Home, foreground return, end of playback and Back were checked separately. The full debug APK also acquired the request on play and cleared it on Back. Both emulator settings were restored.

On Windows 11 ARM64 the native player played the same clip. A temporary diagnostic copy of MyGo logged successful Windows system and display power requests on play and resume and successful releases on pause and navigation away. The native UI tester also covered window visibility, detaching and App Lock. No physical phone, macOS or Linux display timeout was tested.

## Android reconnection, library controls and playback gestures

The Windows ARM64 app displayed 7, 5 and 4 columns at small, medium and large sizes in a 1,224-point client area. List view kept the selected year order. The published MediaCore v0.1.2 and UI v0.1.1 modules resolved without replacements. Windows passed the default and CGO-disabled suites. Debian ARM64 passed the CGO-disabled and race suites, plus the two-process playback and restart tests with FFmpeg 7.1.6. The legacy three-database upgrade, interrupted upgrade, rollback and paired download grant checks passed.

Both Android debug channels installed over the test profile. APK signature and 16 KB ZIP checks passed, as did APK and AAB native entry and ELF checks. Local full-channel validation reused the verified engine from v0.2.1 with an identical build script. The release workflow builds the engine from source.

On Windows ARM64 the native tester reproduced zero movement when dragging across a poster or device chip in the previous UI. The repaired phone and split views scrolled on both axes and a subsequent tap opened the work. The desktop and phone tests selected three card widths, switched views and reversed title order. Two paired nodes tested permission-scoped library and studio selection, legacy cached summaries and sorting before pagination.

An Android 16 API 36 ARM64 emulator connected to a Windows ARM64 node over an ADB reverse tunnel using the application's pairing and mTLS. Two granted libraries contained 30 synthetic entries. Cold launch showed entry 31 and returning from Home showed entry 32 without manual sync. With the tunnel disconnected at startup the posters showed offline badges. Restoring it before the early retry cleared the badges automatically. The emulator exercised grid and list scrolling, three card sizes, library and studio filters, year sorting, shuffle, pull-to-refresh and reshuffle.

The 150-second AVC/AAC clip advanced from about 01:06 to 01:58 with a right swipe and returned to 00:41 with a left swipe. With vertical swipes and both memory switches enabled, restarting and opening another video restored a window brightness of 0.82 and 56% player volume (−5 dB in both audio channels). Leaving playback restored the system value of 0.398. Disabling memory cleared both stored levels. A new playback began at system brightness and 0 dB. With seeking disabled a horizontal swipe left playback running normally. These emulator checks do not cover physical phones or roaming between real networks.

## Downloads and centered pages

The Windows ARM64 native tester exercised the sidebar, rail, top bar, phone dock and tablet rail. English, Japanese, Simplified and Traditional Chinese each covered 320, 360, 375 and 412 point phone navigation and a 920 point desktop. A 640 point increase in available width moved content by 320 points in ten views, including the settings body. Each locale on desktop, phone and tablet rejected an invalid source, retained an edit across a settings visit and queued one synthetic task in its intended library with transfer workers stopped. Other tests covered locking, editing a rate during refresh and returning to the mobile settings list.

In an isolated Debian ARM64 network, two authenticated nodes using MediaCore v0.1.1 transferred and indexed 4,372,373 bytes with aria2. A remote read returned 403 without playback permission. After granting playback, while seeding, and after clearing the task, each read returned 206 with the expected 4,096 bytes. These checks used a disposable source server and temporary libraries on one machine.

The public v0.1.1 modules passed both Windows ARM64 test runs and Debian ARM64 race and CGO-disabled runs. Two Linux processes exercised streaming, transcoding and restart with FFmpeg 7.1.6. Desktop builds covered ARM64 and x64 for Windows, Linux and macOS. Both Android channels produced debug APKs and AABs with the unchanged version stamp. ZIP alignment, ELF segments and the negative channel checks passed. The full APK reused the verified aria2 binary from the previous release. These checks did not exercise installation on a physical phone or production signing.

## Read-only module cache · 2026-12-19

After publication the host resolved MyGo-MediaCore and MyGo-UI v0.1.0 without replacements. Both module directories had mode `0555` and zero writable entries on Debian ARM64. With downloads disabled, the host build and 11 host, upgrade, rollback and permission tests passed. Its binary recorded both public checksums. Both Android dependency graphs included the three native bridges and selected the expected channel. Windows ARM64 passed the application tests with the same modules. The next paragraphs describe the earlier rehearsal.

On WSL Debian ARM64, Go 1.27.5 unpacked local snapshots of MyGo-MediaCore and MyGo-UI from a file proxy into an isolated module cache. Both directories were `0555` with zero writable entries. After download, `go mod verify`, `go build ./cmd/momo` and focused tests passed with `GOWORK=off`, `-mod=readonly` and `GOPROXY=off`. `go version -m` showed both module checksums and no replacements in the Linux ARM64 binary. Coverage included host ID vectors, duplicate JSON, multipart links, locked metadata, the synthetic 3/16/5 upgrade, interruption, rollback and independent download grants. The four-language desktop, phone and tablet tests also passed on Windows ARM64 with local replacements.

A separate fixture used the actual SQL migrations from Momo `1134e80` with synthetic rows. Two opens through the current host registration and `storage.Open` retained work, edition, file and sync IDs, catalog sequence, field lock, rating and resume position. The old peer retained browse and play access with downloads disabled. SQLite integrity checks passed for the live 3/18/5 databases and their 3/16/5 backup.

The Android ARM64 dependency graphs selected `full_android.go` and `store_android.go` respectively. A temporary test in a copy of MyGo v1.0.0-beta.14 exercised release binding checks, debug generation and writable Gradle staging of `androidhost`, `transferhost` and `androidstyle` for both channels. Bash read the cached build script with mode `0444`. The source archive contained the notices and all three archives matched the script's digests. The [package checker](security-and-packaging.md) initially accepted another valid ARM64 engine. Regression tests now reject mismatched engine bytes in both APK and AAB. The existing Momo 0.1.13 debug packages passed against their original input, and both APKs passed signature and 16 KB ZIP checks.

Two real aria2 processes in a loopback-only namespace transferred a 4,372,373-byte clip by magnet. A paired node read 4,096 matching bytes via mTLS HTTP 206 during seeding. Direct HTTP import, recovery after engine termination, private installation and independent external RPC also passed. `TestLivePairedDownloads` initially failed with `storage` because its manually staged torrent lacked the required ownership record. After the fixture let the scheduler prepare the directory, the cached test passed in 18.42 s. Range returned 403 before playback permission, then 206 with matching data after permission, during seeding and after stopping and clearing the task. `TestUnownedStage` passed on Windows ARM64.

This rehearsal used local module archives and existing debug packages. Public module retrieval, a complete NDK and Gradle rebuild from the published dependencies, release signing and physical devices remain outside this run. The emulator observations below come from the earlier integration run.

## Module integration · 2026-12-19

The download center passed four languages at desktop, phone and tablet sizes, including form retention and validation. The desktop grant switch changed only the selected device and library. Two paired nodes on one host verified a direct transfer, offline redelivery and remote reads during torrent seeding. The independent external RPC test preserved an unrelated paused job and the server's global limits.

On an Android API 36 ARM64 emulator, the full build launched the native engine and foreground service for a 4,372,373-byte clip. Both stopped after transfer. The library entry opened in Media3, played AVC/AAC and resumed after backgrounding. Clearing the offline cache left the private download and its verified SAF copy intact. Installing the store APK over full retained the task, file and document folder grant. A direct download under a second name and its archive copy matched the first SHA-256. Both debug APKs passed signature and 16 KB ZIP checks. The APK and AAB for each channel passed native entry and ELF alignment checks. Phone radio changes and duty timeouts were simulated in the scheduler.

Windows ARM64 passed the host build, synthetic legacy database upgrade and rollback, and four-language desktop, phone, foldable and tablet renders. WSL Debian ARM64 passed two real headless processes with pinned mutual TLS, restart, Range and backups. FFmpeg 7.1.6 passed live transcoding and two CPU AV1 jobs with `libsvtav1` and SSIM 0.9945 / 0.99. Binding checks and a simulated player covered Go calls. Physical Android lifecycle, Keystore, hardware encoding, VMAF and macOS remain unverified in this pass.

What is implemented and verified on each platform, with the machine and the evidence.

| Platform | Architecture | Workflow scope | Verification evidence |
|---|---|---|---|
| Windows 11 | x64 | 01–10 | GitHub Actions `windows-latest` (`x64`, run `50192729125`): full `default` & `CGO_ENABLED=0` tests, `mygo vet`, and `cmd/momo` compile passed (`MyGo v1.0.0-beta.14`). Interactive desktop GUI / high-DPI (>100%) on physical x64 pending |
| Windows 11 | ARM64 | 01–10 | **2026-12-18 post-`v0.1.0` overhaul (`e8406d4..HEAD`, version `0.1.0`):** native Go/MyGo checks (`gofmt`, `git diff --check`, `go vet`, `mygo vet`, `i18n check -generated` 1,092 messages, `checkdocs`), 24/24 test-bearing packages (`default` and `CGO_ENABLED=0`; host `go env CGO_ENABLED=0`, no `gcc`), all 6 `CGO_ENABLED=0` `cmd/momo` cross-builds, masking/privacy audit (0 leaks), and `ui.NewTester` `1240×800` PNG visual review (`SetupWelcome`, `Sync` empty & `#21` paused warning, `Import` preview, `AV1 Optimize`, `Sources`, `Library`, `WorkDetail`, `Player`). `ffmpeg`/`ffprobe` not on PATH and no live native window/APK run in this pass. **`v0.1.0` baseline:** 23/23 packages, real NTFS `MoveFileExW` & isolated registry/secret tests, live native `momo.exe` window (Mica, system accent, `Ctrl+K`, `Ctrl+,`, `Ctrl+Shift+B`, 1240×800 96 DPI), temporary portable `jellyfin-ffmpeg 8.1.3-2` (`libsvtav1` 4.3.0, SSIM 0.9935 / -82.8% and multi-point SSIM 0.99 / -78.4%, Direct Play/Stream/480p/720p live transcode), full dual-OS-process mTLS 1.3 E2E, and 50k-row scale (`load=5.487s`, `reconcile50k=1.48s`, `heapAlloc=24MiB`, `delta=+0` goroutines) |
| macOS | x64 | 01–10 | Native cross-build (`darwin/amd64`) verified on Apple Silicon macOS. Native Intel x64 execution pending Intel Mac hardware |
| macOS | ARM64 | 01–10 | Verified on real Apple M1 (`macOS 27.2.1` `arm64`, Metal 4, Retina): full `-race` and `CGO_ENABLED=0` suites (23 packages), live native GUI & AVPlayer playback across all 26 design screens, `Momo MyGo.app` bundle + `codesign --strict`, APFS/NFC-NFD/offline mounts, LaunchAgent `plutil -lint`, real FFmpeg 9.1 (VideoToolbox H.264/HEVC, `libsvtav1`, `libvmaf` 99.09 / -78.5%, 480p/720p live transcode), dual-OS-process mTLS 1.3 E2E, and 50k-row stability (`delta=+0` goroutines) |
| Linux | x64 | 01–10 | GitHub Actions `ubuntu-24.04` (`x64`, run `50192729125`): full `default`, `CGO_ENABLED=0`, and `-race` tests with FFmpeg, `mygo vet`, and `cmd/momo` compile passed (`MyGo v1.0.0-beta.14`). Interactive desktop GUI on physical x64 pending |
| Linux | ARM64 | 01–10 | **2026-12-18 post-`v0.1.0` overhaul (`go1.27.5 linux/arm64`, Debian WSL2, `gcc 14.2.0`):** `go test -race -count=1` passed on `internal/peersync` (`91.443s`), `internal/safefs` (`1.055s`), and `internal/streaming` (`1.904s`). **`v0.1.0` baseline:** 10/10 core/backend packages verified `-race`-clean including Linux `RENAME_NOREPLACE`; earlier cross-kernel mTLS 1.3 run paired with Windows 11 ARM64 passed cross-500-hidden-row sync, HTTP 206 Range + RTT (148–175 ms), rename refresh, library backfill, browse-only play block, revoke purge, and 501-op userdata push. Full post-overhaul `-race`, cross-OS Windows↔WSL2 live sync, and physical LAN pending |
| Android | ARM64 | 11–16 | Android 16 ARM64 emulator (`Pixel_9a_API_36`, `arm64-v8a`, `1080×2424`) paired with Windows 11 ARM64 over ADB reverse using 16 KB page-aligned `momo-mygo-0.0.14.apk` (`zipalign -c -P 16 -v 4` OK, localhost-only `mygo_network_security.xml`, 553-message ARB, `QrScanActivity` `exported=false`): cold launch 1047–2494 ms, Gboard IME dock hide & restore, live `momo://pair` deep link, pre-grant 0 works, post-grant 3 works + remote covers (`LEAK_IN_LIBRARY=0`), AV1 filter, symmetric P0-1 per-peer `Sync user data` opt-in switch + bidirectional PC↔Android favorite/rating sync (`LEAK_IN_FAVORITES=0`), single-edition source scoping, Media3 1.5.1 Direct Play & live Windows FFmpeg 480p transcode (`CLEARTEXT=0`, `PlaybackException=0`, decoded frames rendered), `.mkv` offline save preserving extension, App Lock PIN setup, `2208×1840` foldable split, `2424×1080` 4-column landscape grid, and `Revoke` purging all cached covers and offline files (`REMAINING_CACHE_FILES=0`); release-signed `0.0.14` APK/AAB verified with `zipalign -c -P 16 4` and `apksigner verify --print-certs`; post-`0.0.15` debug `momo-mygo-0.0.15.apk` (`28.16 MB`, `zipalign -c -P 16 4` OK) and `.aab` (`14.34 MB`) built with MyGo `v1.0.0-beta.14` and 645-message ARB. Physical phone/foldable/tablet, camera QR, and biometric prompt pending |

## Records

2026-12-18 Post-`v0.1.0` overhaul (`#1–#24`, `e8406d4..09a8a16`, 18 commits + post-merge
verification polish; version held at `0.1.0`, no tag/push; Go `1.27.5` and MyGo `v1.0.0-beta.14`
checked 2026-12-18, unchanged):
- **Post-merge test fix:** Updated `internal/gui/remaining_ui_test.go:104` to assert the friendly
  encoder label `"NVENC AV1"` rendered by `optimizer.go` instead of raw `"av1_nvenc"` (following
  the v0.2 `AV1 Optimize` merge in `09a8a16`).
- **Windows 11 ARM64 (`windows/arm64`, OS build `10.0.26300.0`, `go1.27.5`, host default
  `go env CGO_ENABLED=0`, no `gcc`):**
  - `gofmt -l cmd internal tools locales` → clean (exit `0`, `0.44s`)
  - `git diff --check e8406d4..HEAD` → clean (exit `0`, `0.15s`)
  - `go vet ./...` → clean (exit `0`, `8.20s`)
  - `go tool mygo vet .` → clean (exit `0`, `4.27s`)
  - `go tool mygo i18n check -generated` → `1092 messages in en, ja, zh-Hans, zh-Hant` (exit `0`,
    `0.62s`)
  - `go run ./tools/checkdocs` → `docs mirror: ok` (exit `0`, `0.99s`; re-run after editing docs)
  - `go test -count=1 ./...` (default `CGO_ENABLED=0` on host) → **24/24** test-bearing packages
    passed (4 `[no test files]`: `cmd/momo`, `internal/androidhost`, `locales`, `tools/checkdocs`),
    exit `0`, `52.61s` (incl. `internal/core` `47.412s` and `internal/peersync` `23.544s` loopback
    mTLS multi-node sync suites)
  - `CGO_ENABLED=0 go test -count=1 ./...` → **24/24** test-bearing packages passed, exit `0`,
    `66.24s`
  - **6-target `CGO_ENABLED=0` `./cmd/momo` cross-builds:** all 6 passed — `windows/amd64`
    (`39.53 MB`, `15.64s`), `windows/arm64` (`36.04 MB`, `5.18s`), `darwin/amd64` (`39.25 MB`,
    `15.69s`), `darwin/arm64` (`36.51 MB`, `11.82s`), `linux/amd64` (`39.00 MB`, `13.53s`), and
    `linux/arm64` (`35.98 MB`, `8.41s`).
- **WSL2 Debian ARM64 (`go1.27.5 linux/arm64`, `gcc (Debian 14.2.0-19) 14.2.0`):**
  - `go test -race -count=1 ./internal/peersync/... ./internal/safefs/... ./internal/streaming/...` →
    passed (`internal/peersync` `91.443s`, `internal/safefs` `1.055s`, `internal/streaming`
    `1.904s`; exit `0`, `104.65s`, zero data races).
- **Privacy, masking & hygiene audit (`e8406d4..HEAD`):** `origin` host/port checked against both
  the diff and tracked files with `0` hits; `0` forbidden extensions (`.db`, `.pem`, `.key`, `.jks`,
  `.env`, `.dev/`, `build/`); `0` private user paths or key headers; `0` `amane` in rendered UI or
  `locales/`; `Peach` restricted to `Import*`, `SetupMoreImport*`, `HistoryImportedFrom("Peach")`,
  and the `Momo Peach` accent; verified `internal/storage/sync.go` `SyncMediaFile` vs embedded
  `identity.MediaFile` `DerivedFromSHA256`/`DerivedFromSyncFileID` shadowing has zero callers
  reading the empty embedded fields; counted `179` unused `L.*` message functions in production Go
  code (`175` unused including tests, out of `1,091` generated message functions in
  `locales/catalog_gen.go`), plus one case-only key pair (`PlayerPiP`/`PlayerPip`) in
  `locales/en.json` (left untouched to avoid unnecessary locale churn).
- **Headless visual smoke check (`ui.NewTester`, `1240×800`, PNGs saved outside repo):** Inspected
  `setup-welcome.png`, `w08-backup-en-light.png` (`Sync` empty state), `sync-paused-warning.png`
  (`#21` paused warning banner with redacted path & readable-again hint), `w04-import-en-light.png`
  (`Import` step 2 preview), `w02-player-en-light.png` (`Player`), `refined-optimizer.png`
  (`AV1 Optimize` showing friendly `NVENC AV1` pill), `refined-sources.png` (`Sources` showing
  `Additional catalogs`), `w02-library-en-light.png`, and `w02-workdetail-en-light.png` — zero
  blank areas, overlap, or raw jargon.
- **Environment & unverified items for the post-`v0.1.0` overhaul:** `ffmpeg` and `ffprobe` are
  **not** on the Windows host `PATH` (real FFmpeg transcode/AV1 tests were skipped). Android SDK
  (`android-34`..`android-37.2`), NDK (`28.2.13676358`, `30.0.16248370`), `adb`, and JDK 21 are
  installed, but an Android APK/AAB build was **not** run in this pass. Still unverified on this
  overhaul: live native Windows/macOS/Linux desktop GUI & tray rendering, native `x64` hardware,
  full macOS/Linux suites and `-race` on the remaining 21 packages, live dual-PC LAN and cross-OS
  Windows↔WSL2 sync execution, fresh Android APK build and real Android phone/foldable/tablet (plus
  emulator) testing, real `ffmpeg`/`ffprobe` and discrete GPU AV1 encoders (`NVENC`/`QSV`/`AMF`)
  plus Windows `libvmaf`, live external Fetch upstreams, and a fresh GitHub Actions CI run.

2026-12-17 GitHub Actions CI & `v0.1.0` release (commits `1fd011e`, `71557a6`, and `v0.1.0`; Go
`1.27.5` and MyGo `v1.0.0-beta.14` checked, unchanged):
- **Pre-publish audit & signing setup:** Verified all 6 `CGO_ENABLED=0` `cmd/momo` cross-builds,
  `gitleaks` full-history scan (21 commits, 0 leaks), `govulncheck` across `windows`/`darwin`/
  `linux` (0 reachable vulnerabilities), and full-history filename/masking audit (0 hits). Added
  public `github` remote (`git@github.com:YuanZhe-99/Momo-MyGo.git`) and configured all 7 GitHub
  Actions signing secrets after verifying the Ed25519 updater keypair against `mygo.json` and
  opening both the Android PKCS12 keystore and macOS Apple Development `.p12` with `keytool`.
- **CI remediation (`71557a6`) & full pass (run `50192729125`):** Initial CI run `50190760493`
  passed 6/8 jobs and surfaced three `internal/gui` issues (idle-lock ticker racing headless
  `-race` tests, long macOS runner hostnames pushing the mobile `AV1` filter chip past 390 dp, and
  macOS VM stderr polluting `CombinedOutput()` in the CoreImage QR decode test). Fixed all three in
  `71557a6`, verified `internal/gui` `-race` clean on WSL2 Debian ARM64 (`49.8s`), and confirmed CI
  run `50192729125` passed **8/8** jobs (`Changes`, `Checks`, `Android (arm64-v8a)` 16 KB
  page-aligned APK, `Test (ubuntu-24.04)` incl. `-race` + FFmpeg, `Test (ubuntu-24.04-arm)`,
  `Test (macos-latest)` incl. `-race` + FFmpeg + CoreImage QR decode, `Test (windows-latest)`, and
  `Test (windows-11-arm)`).

2026-12-17 Final plan audit, autostart/headless/Docker/CI completion & documentation/README polish
(on top of `8f15b53`, version held at `0.0.15`; Go `1.27.5` and MyGo `v1.0.0-beta.14` checked,
unchanged):
- **Final audit fixes & regression tests:** Switched desktop login autostart (`internal/platform`)
  from `--headless` to `--mygo-opened-at-login` so login launches start quietly in the system tray /
  menu bar while retaining the single-instance lock; added OS-kernel-managed data-directory locking
  (`platform.LockDataDir` via Windows `LockFileEx` / Unix `flock` on `<dataDir>/momo.instance.lock`,
  `TestLockDataDirPreventsConcurrentInstanceAndReleasesCleanly`) across both GUI and `--headless`
  modes; forwarded `momo://` deep-link arguments on Windows/Linux initial and second-instance
  launches and fixed macOS `OnActivate` window restore when `StartMinimized` is set; enabled
  background power/update/notification hooks when started minimized to tray (`SetDesktopRuntime`);
  added `--data-dir` / `MOMO_DATA_DIR`, `--remote-access`, `--peer-listen`, headless
  `MOMO_AUTOPAIR_URI`, live peer port rebind on `SetRemoteAccess`, and optional `>= 32`-char
  in-memory `MOMO_API_TOKEN` (`server.NewWithToken`,
  `TestNewWithTokenRejectsWeakAndHonorsStrongOperatorToken`); unified read-only SQLite RFC 3986 URI
  escaping (`storage.ReadOnlySQLiteDSN`) across Peach migration and metadata bundle verification
  (`TestReadPeachSQLiteSpecialCharsInPath`); routed UI error notices through `uiErr` path/token
  redaction (`TestUIErrRedactionAndLocalizedPINErrors`); and added `.github/workflows/ci.yml`,
  `Dockerfile`, and `.dockerignore`.
- **Verification:** Verified `gofmt`, `git diff --check`, `go vet ./...`, `go tool mygo vet .`,
  `go tool mygo i18n check -generated` (645 messages), `go run ./tools/checkdocs` (`docs mirror: ok`),
  23/23 packages on Windows 11 ARM64 (`default` and `CGO_ENABLED=0`), 11/11 core/backend/platform
  packages with `-race` on WSL2 Debian ARM64, and live `momo --headless` CLI verification (data-dir
  lock contention rejection + in-memory `MOMO_API_TOKEN` `/api/v1/status` `HTTP 200`), then cleaned
  all temporary artifacts.

2026-12-17 MyGo `v1.0.0-beta.14` upgrade & UI/documentation polish (on top of `ba1ffd8`, version
held at `0.0.15`; Go `1.27.5` checked, unchanged; MyGo upgraded `v1.0.0-beta.13` → `v1.0.0-beta.14`):
- **Windows 11 ARM64 checks, tests & screenshot review:** Ran `go tool mygo migrate-ui -write .`
  (6 files, 0 TODOs), `gofmt -l cmd internal tools locales` clean, `git diff --check` clean,
  `go vet ./...`, `go tool mygo vet .`, `go tool mygo i18n check -generated` (**645** messages
  across `en`, `ja`, `zh-Hans`, `zh-Hant`), `go run ./tools/checkdocs` (`docs mirror: ok`), and
  both default and `CGO_ENABLED=0` `go test -count=1 ./...` across all 23/23 test-bearing packages
  (4 `[no test files]`: `cmd/momo`, `internal/androidhost`, `locales`, `tools/checkdocs`), including
  `TestWorkDetailTargetedFetchEditionScopingAndReset` and updated
  `TestRemainingViewsAndHonestCredentialStatus`. Visually inspected 5 `ui.NewTester` `1240×800` PNG
  renders (`WorkDetail` targeted fetch drawer + `Library` sidebar highlight + performer avatar
  badge + tabular durations, `Settings › Updates & diagnostics` after removing the duplicate
  subtitle, `Backup` local library archive card with library picker & userdata toggle, `Optimizer`
  resource guards, and `Sources` credential badge). Smoke-launched the built native
  `momo-windows-arm64.exe --profile dev-win-beta14` binary (`gui_alive=True`, `stderr_len=0`), then
  terminated it and removed the isolated profile directory.
- **6-target `CGO_ENABLED=0` desktop cross-builds & Android ARM64 build:** `./cmd/momo` built
  cleanly across all 6 targets — `windows/amd64` (`35.66 MB`), `windows/arm64` (`32.62 MB`),
  `linux/amd64` (`35.17 MB`), `linux/arm64` (`32.57 MB`), `darwin/amd64` (`35.33 MB`), and
  `darwin/arm64` (`32.97 MB`); `go tool mygo build -debug -platform android/arm64` produced
  `momo-mygo-0.0.15.apk` (`28.16 MB`, `zipalign -c -P 16 4` exit `0`) and `momo-mygo-0.0.15.aab`
  (`14.34 MB`). All temporary binaries, screenshots, isolated profile, `build/`, and `.mygo/` were
  removed after verification.

2026-12-17 Post-`0.0.15` remaining-items completion (commit `ba1ffd8` on top of `6291611`, version
held at `0.0.15`; Go `1.27.5` and MyGo `v1.0.0-beta.13` checked, unchanged):
- **Windows 11 ARM64 checks & tests:** `gofmt -l cmd internal tools locales` clean, `git diff --check`
  clean, `go vet ./...`, `go tool mygo vet .`, `go tool mygo i18n check -generated` (**631** messages
  across `en`, `ja`, `zh-Hans`, `zh-Hant`), `go run ./tools/checkdocs` (`docs mirror: ok`), and both
  default and `CGO_ENABLED=0` `go test -count=1 ./...` passed across all 23/23 test-bearing packages
  (4 `[no test files]`: `cmd/momo`, `internal/androidhost`, `locales`, `tools/checkdocs`), including
  new permanent regression suites `internal/backup/bundle_test.go`, `internal/fetch/complete_test.go`,
  `internal/optimizer/worker_test.go`, `internal/core/remaining_test.go`, and
  `internal/gui/remaining_ui_test.go`.
- **WSL2 Debian ARM64 `-race`:** `go1.27.5 linux/arm64` `go test -race -count=1` passed across all
  10/10 core/backend packages (`safefs`, `backup`, `optimizer`, `storage`, `peer`, `server`,
  `watcher`, `fetch`, `scanner`, `core`) with zero data races (including `media.db` v1→v9 migration,
  `MOMOENC1` streaming encryption, mirror-delete `.momo-trash/`, `ArchiveFileToPeer`, distributed
  `RemoteRunner` worker, and `PurgeExpiredRecoveries`).
- **6-target `CGO_ENABLED=0` desktop cross-builds & Android ARM64 build:** `windows/amd64`
  (`35.67 MB`), `windows/arm64` (`32.68 MB`), `linux/amd64` (`35.19 MB`), `linux/arm64` (`32.61 MB`),
  `darwin/amd64` (`35.33 MB`), and `darwin/arm64` (`33.04 MB`) all built cleanly from `./cmd/momo`;
  `go tool mygo build -debug -platform android/arm64` produced `momo-mygo-0.0.15.apk` (`28.07 MB`,
  `zipalign -c -P 16 4` exit `0`) and `momo-mygo-0.0.15.aab` (`14.26 MB`). All temporary binaries,
  `build/`, `.mygo/`, and helper scripts were removed after verification.

2026-12-17 Windows 11 ARM64, WSL2 Linux ARM64, and Android 16 emulator re-verification &
cross-platform defect fixes (`0.0.14` working tree at/after `e9e7d7b`, Go `1.27.5`, MyGo
`v1.0.0-beta.13`, temporary portable `jellyfin-ffmpeg 8.1.3-2` `winarm64-clang-gpl` with
`SVT-AV1 4.3.0`, removed after testing):
- **Windows 11 ARM64 native checks & FFmpeg/mTLS suites:** `gofmt`, `git diff --check`,
  `go vet ./...`, `go tool mygo vet .`, `go tool mygo i18n check -generated` (553 messages across
  `en`, `ja`, `zh-Hans`, `zh-Hant`), `go run ./tools/checkdocs`, and both default and
  `CGO_ENABLED=0` `go test -count=1 ./...` passed across all 23 test-bearing packages (4 packages
  have `[no test files]`: `cmd/momo`, `internal/androidhost`, `locales`, `tools/checkdocs`). With
  temporary portable `jellyfin-ffmpeg 8.1.3-2` on `PATH` (`vmaf=false`, `ssim=true`,
  `av1HwDec=false`, `h264HwEnc=false`, `hevcHwEnc=false` on Windows ARM64, selecting `libsvtav1`),
  all 5 real FFmpeg and two-node E2E tests passed with zero skips:
  `TestRealFFmpegMediaMatrixDirectPlayStreamAndLiveTranscode`, `TestRealFFmpegAV1Pipeline`
  (SSIM `0.9935`, savings `82.8%`), `TestRealFFmpegMultiPointAV1AndStreamPreservation` (SSIM `0.99`,
  savings `78.4%`), `TestTwoNodeMTLSFullMatrix`, and `TestTwoNodeRealHeadlessOSProcessesMTLS`
  (two real headless `momo.exe` processes). 50k operational benchmark: `load=5.487s`,
  `page1+500=593ms`, `fts=86ms`, `delta500=5ms`, `reconcile50k=1.48s`, `heapAlloc=24MiB`;
  goroutine leak check `delta=+0`.
- **Windows-specific NTFS, registry & live native GUI:** Added and verified
  `TestWindowsRenameNoReplaceAndPathSemantics` (real NTFS `MoveFileExW` atomic move, case-colliding
  `os.ErrExist` rejection, mixed-case drive/slash `SamePath` and `PathWithinRoot`, SHA-256
  `StageCopyNoOverwrite`) and `TestWindowsAutostartRegistryRoundTripIsolatedAndSecretBounds`
  (disposable `HKCU\Software\MomoMyGoTest-*` key round-trip, never touching `CurrentVersion\Run`,
  plus `SecretStore` blank-key validation). Launched isolated `momo.exe --profile dev-win-gui`
  (`1240×800`, 96 DPI) and visually verified Mica sidebar, Windows system accent color, frameless
  4 pt pane, decoded synthetic covers, `Ctrl+K` Command Palette, `Ctrl+,` Settings sheet, and
  `Ctrl+Shift+B` Privacy blur, plus `ui.NewTester` screenshots across desktop views.
- **WSL2 Debian ARM64 `-race` & data-race fix:** Ran `go test -race` on `go 1.27.5 linux/arm64`
  (`gcc`) across 10 core/backend packages (`safefs`, `backup`, `optimizer`, `storage`, `peer`,
  `server`, `watcher`, `fetch`, `scanner`, `core`). Caught and fixed a real data race in
  `internal/peer/transport.go` where `go func() { _ = s.srv.Serve(tlsLn) }()` read `s.srv`
  without holding `s.mu` concurrently with `Stop()` setting `s.srv = nil` (also captured `srv`
  locally in `internal/server/server.go`). Added `TestServerImmediateStartStopNoRace`; re-running
  `-race` passed `internal/peer`, `internal/backup`, and `internal/server`.
- **Android 16 ARM64 build, live emulator E2E & cross-platform UI/P0-1 fixes:** Built 16 KB
  page-aligned `momo-mygo-0.0.14.apk` and `momo-mygo-0.0.14.aab` (`zipalign -c -P 16 -v 4` OK,
  `res/xml/mygo_network_security.xml` allows cleartext strictly for `localhost`/`127.0.0.1`/`::1`,
  `QrScanActivity` `exported=false`). Live `Pixel_9a_API_36` (`1080×2424`) run paired over ADB
  reverse with an isolated Windows host node caught and fixed a critical P0-1 UX gap (no Android
  toggle for symmetric `CanSyncUserdata` opt-in; added per-peer `Sync user data` switch on the
  mobile Nodes card) and an edition-mixing display bug (mobile Work Detail now filters playback
  sources strictly to the active edition and reloads on default edition selection), plus added a
  responsive 3–4 column phone landscape grid, `fmtBytes` cache formatting, stale `peerPerms`
  pruning, Android/desktop `momo://pair` deep-link routing (`routeDeepLink`), background playback
  flush/pause on Android `OnHide`, desktop `Ctrl+` shortcut labels in Command Palette, Windows
  caption controls on Settings scrim (with zero-shift hidden underlying controls) and App Lock,
  and `navigateTo`/window-close docked-player flush. Re-verified live on emulator: `momo://pair`
  deep link, Gboard IME dock hide/restore, bidirectional PC↔Android favorite/rating sync with
  zero leak from unshared `Hidden-Vault` (`LEAK_IN_LIBRARY=0`, `LEAK_IN_FAVORITES=0`), single-edition
  source scoping (`DEMO101_SOURCE_ROW_COUNT=1`), Media3 1.5.1 Direct Play and live Windows FFmpeg
  480p transcode (`CLEARTEXT=0`, `PlaybackException=0`, decoded frames), `.mkv` offline save,
  `2208×1840` foldable split, `2424×1080` 4-column landscape grid, App Lock PIN setup, and
  `Revoke` purging all cached covers and offline files (`REMAINING_CACHE_FILES=0`).
- **Still pending / hardware-limited:** Native `x64` Windows/macOS/Linux hardware, physical
  two-PC LAN, Windows `CGO_ENABLED=1` `-race` (no `gcc` on Windows host), Windows high-DPI (>100%)
  & interactive CJK IME check, discrete GPU AV1 encoders (`NVENC`/`QSV`/`AMF`) & Windows `libvmaf`,
  physical Android phone/foldable/tablet (camera QR, biometric prompt, keystore release signing),
  macOS notarization, and live external Fetch upstreams.

2026-12-17 macOS native migration, 0.0.14 second-review P0 remediation, and Phases 1–7 verification
(`0.0.14` working tree, Go `1.27.5`, MyGo `v1.0.0-beta.13`) on real Apple M1 (`macOS 27.2.1`
`arm64`, Metal 4, 2560×1600 Retina, Homebrew `ffmpeg 9.1_1` with `libsvtav1 4.3.0`, `libdav1d 1.5.5`,
`libvmaf 3.2.1`, and VideoToolbox):
- **0.0.14 second-review P0 fixes (reproduced then permanently guarded with `-race`):**
  - P0-1 (`userdata_p0_test.go`): symmetric sender/receiver per-library authorization across all 4
    userdata sync paths, `userdata.db` v4 scope/permission-version cursor tracking, and
    `OwnedMediaLibraryIDs` excluding `offline_cache`.
  - P0-2 (`metadata_backup_p0_test.go`): allow-listed single-library `metadata_only` export/import
    (`ExportLibraryMetadataSnapshot` / `ImportLibraryMetadataSnapshot`) with `VACUUM INTO`,
    portable `root://N` paths, exact referenced assets, FTS5 rebuild, and `RestoreMetadataBundle`.
  - P0-3 (`recovery_p0_test.go`, `safefs_p0_test.go`): SHA-256/size/DB-verified AV1 crash recovery
    (`needs_attention` conflict preservation) and atomic no-overwrite renames (`RENAME_EXCL` on
    macOS, `RENAME_NOREPLACE` on Linux, `MoveFileExW` on Windows, `O_CREATE|O_EXCL` fallback).
- **Real macOS native runtime, desktop UI & packaging:** live Retina GUI verification across all 26
  `design/*.html` screens (Setup, Home, Library Grid/List/Bulk, Work Detail, live AVPlayer playback
  with sidebar-navigation progress flush & decoder release, `⌘K` Command Palette, Nodes + ISO/IEC
  18004 QR Pairing modal decoded with Apple CoreImage, Explore, Favorites, History, Review,
  Organize Dry Run, Sources, Import with RootMappings, Backup, Optimizer real probe, Tasks,
  Settings with live search, Dark/Light & Privacy blur); 553 four-locale ARB messages (`mygo i18n
  check -generated`); `Momo MyGo.app` (20.6 MB arm64) built with `packaging/icon.png` and verified
  by `codesign -vv --deep --strict`; LaunchAgent `.plist` verified with `plutil -lint`; APFS
  case-insensitivity, NFC/NFD, CJK/spaces, symlink escape, and offline volume retention verified
  (`internal/scanner/macos_fs_test.go`).
- **Real FFmpeg 9.1, playback & permanent AV1 (`real_av1_matrix_test.go`, `media_matrix_test.go`):**
  honest Apple M1 probe separates VideoToolbox H.264/HEVC (`HasH264HWEncode=true`,
  `HasHEVCHWEncode=true`) from unsupported AV1 HW decode/encode (`HasAV1HWDecode=false`), selecting
  `libsvtav1` 10-bit; 3-point VMAF 99.09 / -78.5% savings preserving video+2 audio+SRT tracks and
  byte-for-byte `RestoreOriginal`; Direct Play Range, Direct Stream, and 480p/720p live transcode
  verified with untouched source SHA-256.
- **Two-node mTLS 1.3 & Phase 5 stability (`two_node_e2e_test.go`, `phase5_db_scale_test.go`,
  `phase5_stability_test.go`):** full single-process and dual-OS-process (`momo --headless`) mTLS
  1.3 matrix; v1→latest migration chain across all 3 DBs; 50,000-row operational benchmark
  (`load=2.305s`, `reconcile50k=416ms`, `heapAlloc=20MiB`); pooled mTLS client in `streaming.Manager`
  and `Node.Close()` task cancellation verified at `delta=+0` goroutines; Peach-referenced Fetch
  adapters (29 amane studios, FC2 numeric IDs, AVBase `__NEXT_DATA__`, StashDB/ThePornDB
  credential fallback, cached Gfriends `Filetree.json`, performer propagation) verified via
  `httptest` contracts; all 6 desktop cross-builds verified.
- **Deferred to Windows/Android machine or hardware-limited:** Windows/Android re-verification
  (no Android SDK on this Mac), physical two-PC LAN, Intel `x64` native macOS/Windows/Linux,
  discrete GPU AV1 encoders (`NVENC`/`QSV`/`AMF`), and live external Fetch upstreams.

2026-12-17 Post-review remediation (Phases 1–7, `0.0.13` working tree, Go `1.27.5`, MyGo
`v1.0.0-beta.13`) verified on Windows 11 ARM64, WSL2 Debian ARM64, and Android 16 ARM64 emulator
(`Pixel_9a_API_36`):
- Full Go/MyGo verification: `gofmt`, `go vet ./...`, `CGO_ENABLED=0 go test -count=1 ./...`
  (22 test-bearing packages including new regression suites for `safefs`, optimizer recovery,
  organize cross-volume ordering, backup 5-mode/rate-limit/dedup/restore-drill, per-library/media
  scoping, SQLite pooled connection FK/`busy_timeout` + composite FKs, scanner in-place
  replacement & NFO-less rescan preservation, migration idempotency, all 9 sync consistency bugs,
  playback/transcode capability profiles, fetch adapters, watcher/task cancellation, App Lock, and
  mobile interactive/IME dock regression), `go tool mygo vet .`,
  `go tool mygo i18n check -generated` (373 messages across `en`, `zh-Hans`, `zh-Hant`, `ja`),
  `go run ./tools/checkdocs`, and 6-target desktop `CGO_ENABLED=0` cross-builds (`windows`/`linux`/
  `darwin` × `amd64`/`arm64`).
- Real two-OS-kernel mTLS 1.3 test (Windows 11 ARM64 <-> WSL2 Debian ARM64): pairing, pre-grant 0
  entries, sync across 500 unshared hidden entries (`WSL-001`, `WSL-002`), HTTP 206 byte-range
  stream with measured RTT (148–175 ms), title rename incremental refresh, newly granted library
  backfill, browse-only stream block, library revoke purge, and 501-op paginated userdata push
  (`wsl-op-501`).
- Real Android 16 ARM64 emulator run (`momo-mygo-0.0.13.apk` with `cleartextLocalhost: true`
  confirmed in release `mygo_network_security.xml` for `localhost`/`127.0.0.1`/`::1` only, and
  `android.hardware.camera*` `required="false"`): redesigned Material 3 Expressive shell using
  `ui/mobile` (fixed floating dock lift caused by double-applying `SafeArea` padding; dock hides
  when IME inset > 120 dp), cold launch 1088 ms, case-insensitive `momo://` Enter-submit pairing,
  index sync & cover decoding, `AV1` filter, live remote Media3 1.5.1 H.264 playback over loopback
  proxy (`CLEARTEXT_HITS=0`, `PlaybackException=0`, real decoded frame rendered after fixing
  `ms.exo != nil` surface mount region), `.mkv` offline save preserving container extension with
  SHA-256 verification, favorites, mobile-only settings, and `2208x1840` foldable 2-pane split.
- Still unverified / environment-bound: native macOS (`amd64`/`arm64`), native Windows/Linux `x64`,
  physical two-PC LAN (outside WSL2 NAT/ADB reverse), physical Android phone/foldable/tablet &
  real camera QR scanning, live FFmpeg 480p/720p transcode pipe execution (no `ffmpeg`/`ffprobe`
  on current host PATH; prior 7.1.4/7.1.6 probes verified encoder capability only), discrete GPU
  AV1 encoders (`NVENC`/`QSV`/`AMF`) & `libvmaf`, and live external Fetch metadata upstreams
  (adapters are registered opt-in and unit-tested against mock HTTP servers, default `disabled`/
  `unverified`).

2026-12-16 [Review of 0.0.13](implementation-review.md) covers the Windows 11 ARM64, Debian WSL2
ARM64 and Android 16 ARM64 emulator runs, including conditions missed in earlier workflow checks.
Earlier records describe the individual runs. See [ROADMAP.md](../../ROADMAP.md) for current acceptance.

2026-12-16 Workflow 06 (distributed global catalog) verified on Windows 11 ARM64 and WSL2 Debian
ARM64 (`gofmt`, `go vet`, `go test ./...`, `CGO_ENABLED=0 go test -count=1 ./...`, `mygo vet`,
`mygo i18n check -generated`, `checkdocs`, `TestGlobalCatalogSyncDedupPermissionsOfflineAndRevoke`
covering cross-node deduplication, private library isolation, on-demand metadata cache, zero-path
remote WorkDetail, distributed full-text search, offline retention, incremental `afterSeq`
catch-up, and revocation purge) plus 6-target `CGO_ENABLED=0` cross-builds.

2026-12-16 Workflow 05 (PC peer networking) verified on Windows 11 ARM64 (`gofmt`, `go vet`,
`go test ./...`, `CGO_ENABLED=0 go test -count=1 ./...`, `go tool mygo vet .`,
`go tool mygo i18n check -generated`, `go run ./tools/checkdocs`, and PNG render review of Nodes,
Pair Device, and per-library permissions) plus **real two-node OS process mTLS 1.3 verification**
between a native Windows 11 ARM64 node and a native WSL2 Debian ARM64 node (single-use 6-digit
pairing, certificate fingerprint pinning, authenticated ping, and revocation `403`; virtualized
WSL2 network, physical two-PC LAN still pending second machine) and 6-target `CGO_ENABLED=0`
cross-builds.

2026-12-16 Workflow 04 (unified data migration) verified on Windows 11 ARM64 (`gofmt`, `go vet`,
`go test ./...`, `CGO_ENABLED=0 go test -count=1 ./...`, `go tool mygo vet .`,
`go tool mygo i18n check -generated`, `go run ./tools/checkdocs`, and PNG render review of Import &
Migration with timeline guard preview) plus live WSL2 Debian ARM64 execution (`momo --headless`
`0.0.4`, `migrate.test`) and 6-target `CGO_ENABLED=0` cross-builds.

2026-12-16 Workflow 03 (automated management) verified on Windows 11 ARM64 (`gofmt`, `go vet`,
`go test ./...`, `CGO_ENABLED=0 go test -count=1 ./...`, `go tool mygo vet .`,
`go tool mygo i18n check -generated`, `go run ./tools/checkdocs`, and PNG render review of Review,
Organize, Fetch & Sources, and Task Center with redacted logs) plus live WSL2 Debian ARM64
execution (`momo --headless` `0.0.3`, `organize.test`, `fetch.test`, `watcher.test`, `server.test`)
and 6-target `CGO_ENABLED=0` cross-builds.

2026-12-16 Workflow 02 (local media library) verified on Windows 11 ARM64 (`gofmt`, `go vet`,
`go test ./...`, `CGO_ENABLED=0 go test -count=1 ./...`, `go tool mygo vet .`,
`go tool mygo i18n check -generated`, `go run ./tools/checkdocs`, and PNG render review of
Library with decoded cover, Explore, WorkDetail with NFO conflict guard, and Player) plus live
`momo --headless` scan/entity/NFO verification on WSL2 Debian ARM64 and 6-target `CGO_ENABLED=0`
cross-builds.

2026-12-16 Workflow 01 (engineering and data baseline) verified on Windows 11 ARM64 (`go vet`,
`go test ./...`, `CGO_ENABLED=0 go test ./...`, `go tool mygo vet .`, `go tool mygo i18n check -generated`,
`go run ./tools/checkdocs`, and PNG render review of setup, light/dark Home, Momo Peach accent, and
Settings sheet) plus live `momo --headless` execution on WSL2 Debian ARM64.

2026-12-16 [Upstream probes](upstream.md) ran on Windows 11 ARM64 (SQLite `v1.64.0`, MyGo video
including `reader_windows.go` root cause, FFmpeg `7.1.4` `libsvtav1` / `av1_amf`, and isolated
Jellyfin `12.4.0` live server) and Debian WSL2 ARM64 (Peach `0000`–`0060` 61-migration probe and
FFmpeg `7.1.6`). No native macOS or bare-metal two-PC LAN test ran yet.

All 26 interface drafts in `design/` were verified in Chromium on Windows 11 ARM64 (2026-12-16):
zero console errors or unhydrated icons across all pages, zero sidebar/rail/top-tab/pane overflow
across Windows/macOS, Light/Dark, Sidebar/Rail/Tabs, Blue/Peach and Privacy blur modes, plus visual
screenshot review of desktop, tray, player, first-run, lock screen and Android phone/foldable views.
