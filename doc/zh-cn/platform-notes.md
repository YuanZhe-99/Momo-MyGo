# 平台说明

记录每个平台上已实现与已实测的内容，以及对应的机器与证据。

| 平台 | 架构 | 已实现 | 已验证 |
|---|---|---|---|
| Windows 11 | x64 | 工作流 01–06 | 已验证 `CGO_ENABLED=0` 交叉编译；x64 真机运行待测 |
| Windows 11 | ARM64 | 工作流 01–06 | 已实测 `go test`、`CGO_ENABLED=0 go test`、`mygo vet`、`mygo i18n check`、GUI 截图核对、与 WSL2 ARM64 双节点双向 TLS 实测及 Peach/Jellyfin/FFmpeg 探针 |
| macOS | x64 | 工作流 01–06 | 已验证 `CGO_ENABLED=0` 交叉编译；macOS 真机运行待测 |
| macOS | ARM64 | 工作流 01–06 | 已验证 `CGO_ENABLED=0` 交叉编译；macOS 真机运行待测 |
| Linux | x64 | 工作流 01–06 | 已验证 `CGO_ENABLED=0` 交叉编译；x64 真机运行待测 |
| Linux | ARM64 | 工作流 01–06 | 已在 WSL2 Debian ARM64 与 Windows 11 ARM64 宿主完成真实双节点双向 TLS 配对/探活/撤销与全局媒体库去重/搜索实测（虚拟化 WSL2 环境，非双实体机局域网） |
| Android | ARM64 | 待 v0.2.0 | — |

## 记录

2026-12-16 工作流 06（分布式全局媒体库）在 Windows 11 ARM64 与 WSL2 Debian ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`，以及覆盖跨节点去重、私有库隔离、按需元数据缓存、零路径远程详情、分布式全文搜索、离线保留、增量 `afterSeq` 追赶与撤销清理的 `TestGlobalCatalogSyncDedupPermissionsOfflineAndRevoke`）及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 05（PC 节点互联）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及节点管理、配对弹窗与按库权限矩阵 PNG 渲染核对），并完成了 **Windows 11 ARM64 原生进程与 WSL2 Debian ARM64 原生进程的真实双节点双向 TLS 1.3 实测**（一次性 6 位配对码、证书指纹固定、认证探活与撤销后立即 `403`；属 WSL2 虚拟化网络，双实体 PC 局域网仍待第二台真机）以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 04（联合数据迁移）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带时间轴保护预览的数据迁移 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.4`）与 `migrate.test`，完成 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 03（自动化管理）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及待审核、文件整理、元数据来源与脱敏任务中心 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.3`）、`organize.test`、`fetch.test`、`watcher.test`、`server.test` 以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 02（本地媒体库）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带真实封面渲染的媒体库、探索、带 NFO 冲突保护的详情页与播放器 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless` 扫描、实体与 NFO 接口以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 01（工程与数据基线）在 Windows 11 ARM64 上完成验证（`go vet`、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及首次引导、深浅色首页、Momo 桃红强调色与设置页 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`。

2026-12-16 [上游核验](upstream.md)在 Windows 11 ARM64（SQLite `v1.64.0`、MyGo 视频与 `reader_windows.go` 根因分析、FFmpeg `7.1.4` `libsvtav1`/`av1_amf` 与隔离的 Jellyfin `12.4.0` 实测服务）和 Debian WSL2 ARM64（Peach `0000`–`0060` 全部 61 份迁移与 FFmpeg `7.1.6`）上完成。尚未进行 macOS 真机或双实体 PC 局域网测试。

2026-12-16 在 Windows 11 ARM64 的 Chromium 中核查了 `design/` 全部 26 份界面稿：所有页面无控制台报错与未渲染图标，在 Windows/macOS、浅色/深色、侧栏/窄栏/顶栏、系统蓝/桃红及隐私模糊模式下均无溢出，并完成了桌面、托盘、播放器、首次引导、应用锁与 Android 手机/折叠屏视图的截图检查。
