# Platform notes

What is implemented and verified on each platform, with the machine and the evidence.

| Platform | Architecture | Implemented | Verified |
|---|---|---|---|
| Windows 11 | x64 | Workflows 01–02 | `CGO_ENABLED=0` cross-build verified; native x64 execution pending hardware |
| Windows 11 | ARM64 | Workflows 01–02 | Native `go test`, `CGO_ENABLED=0 go test`, `mygo vet`, `mygo i18n check`, GUI screenshot review, Peach/Jellyfin/FFmpeg probes |
| macOS | x64 | Workflows 01–02 | `CGO_ENABLED=0` cross-build verified; native macOS execution pending Mac hardware |
| macOS | ARM64 | Workflows 01–02 | `CGO_ENABLED=0` cross-build verified; native macOS execution pending Mac hardware |
| Linux | x64 | Workflows 01–02 | `CGO_ENABLED=0` cross-build verified; native x64 execution pending hardware |
| Linux | ARM64 | Workflows 01–02 | WSL2 Debian ARM64 live `momo --headless` startup, scan, entity, NFO, and `/api/v1/status` verified (virtualized WSL2, not bare-metal LAN) |
| Android | ARM64 | Pending v0.2.0 | — |

## Records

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
