# Platform notes

What is implemented and verified on each platform, with the machine and the evidence.

| Platform | Architecture | Workflow scope | Verification evidence |
|---|---|---|---|
| Windows 11 | x64 | 01–10 | Earlier `CGO_ENABLED=0` cross-build. Native x64 execution pending hardware |
| Windows 11 | ARM64 | 01–10 | Native Go and MyGo checks, screenshots, live two-node mTLS with WSL2 ARM64, Peach/Jellyfin/FFmpeg probes |
| macOS | x64 | 01–10 | Earlier `CGO_ENABLED=0` cross-build. Native execution pending Mac hardware |
| macOS | ARM64 | 01–10 | Earlier `CGO_ENABLED=0` cross-build. Native execution pending Mac hardware |
| Linux | x64 | 01–10 | Earlier `CGO_ENABLED=0` cross-build. Native x64 execution pending hardware |
| Linux | ARM64 | 01–10 | Debian WSL2 paired with Windows 11 ARM64 over mTLS 1.3: passed cross-500-hidden-row sync, HTTP 206 Range + measured RTT (148–175 ms), title rename refresh, library backfill, browse-only play block, revoke purge, and 501-op userdata push. Physical LAN pending |
| Android | ARM64 | 11–16 | Android 16 ARM64 emulator (`Pixel_9a_API_36`) paired with Windows via ADB reverse: cold launch ~1.1 s, M3 Expressive UI + IME dock hide, Enter-submit pairing, 3-work sync & covers, AV1 filter, live Media3 1.5.1 remote H.264 playback (`CLEARTEXT_HITS=0`, `PlaybackException=0`, decoded frame rendered), `.mkv` offline save with SHA-256 verification, favorites, mobile-only settings, and `2208x1840` foldable split. Physical phone/foldable/tablet & camera QR pending |

## Records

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
