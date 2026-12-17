# 平台说明

记录每个平台上已实现与已实测的内容，以及对应的机器与证据。

| 平台 | 架构 | 工作流范围 | 验证证据 |
|---|---|---|---|
| Windows 11 | x64 | 01–10 | 此前已验证 `CGO_ENABLED=0` 交叉编译，x64 真机待测 |
| Windows 11 | ARM64 | 01–10 | 原生 Go 和 MyGo 检查、截图、与 WSL2 ARM64 双节点双向 TLS 实测及 Peach/Jellyfin/FFmpeg 探针 |
| macOS | x64 | 01–10 | 此前已验证 `CGO_ENABLED=0` 交叉编译，Mac 真机待测 |
| macOS | ARM64 | 01–10 | 此前已验证 `CGO_ENABLED=0` 交叉编译，Mac 真机待测 |
| Linux | x64 | 01–10 | 此前已验证 `CGO_ENABLED=0` 交叉编译，x64 真机待测 |
| Linux | ARM64 | 01–10 | Debian WSL2 与 Windows 11 ARM64 双向 TLS 1.3 真实双进程联测通过：跨 500 条未共享条目同步、HTTP 206 Range 与真实 RTT（148–175 ms）、改名刷新、新增库回填、仅浏览禁止播放、撤权清理及 501 条用户操作推送；实体局域网待测 |
| Android | ARM64 | 11–16 | Android 16 ARM64 模拟器（`Pixel_9a_API_36`）通过 ADB 反向端口转发与 Windows 联测：冷启动约 1.1 s、Material 3 Expressive 界面与软键盘 Dock 隐藏、回车配对、3 部样片与封面同步、AV1 筛选、Media3 1.5.1 远程 H.264 直播放（`CLEARTEXT_HITS=0`、`PlaybackException=0`、实帧渲染）、`.mkv` 离线保存与 SHA-256 校验、收藏、移动端专属设置及 `2208x1840` 折叠屏双栏；实体手机/折叠屏/平板与真机扫码待测 |

## 记录

2026-12-17 实现审查后全面修复（第一至七阶段，`0.0.13` 工作区，Go `1.27.5`、MyGo
`v1.0.0-beta.13`）在 Windows 11 ARM64、WSL2 Debian ARM64 与 Android 16 ARM64 模拟器
（`Pixel_9a_API_36`）上完成验证：
- 全量 Go/MyGo 检查：`gofmt`、`go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...`
  （22 个含测试包，新增 `safefs`、AV1 优化恢复、跨卷整理提交顺序、备份 5 模式/限速/去重/恢复演练、
  按库与按作品作用域授权、SQLite 连接池外键/`busy_timeout` 与复合外键、扫描原位换片及无 NFO 重扫
  保元数据、迁移幂等、全部 9 项同步一致性缺陷、播放/转码能力档位、Fetch 适配器、文件监听与任务取消、
  应用锁以及移动端交互与软键盘 Dock 回归测试）、`go tool mygo vet .`、
  `go tool mygo i18n check -generated`（`en`、`zh-Hans`、`zh-Hant`、`ja` 共 373 条消息）、
  `go run ./tools/checkdocs`，以及 6 目标桌面端 `CGO_ENABLED=0` 交叉编译（`windows`/`linux`/
  `darwin` × `amd64`/`arm64`）。
- 真实双内核双向 TLS 1.3 联测（Windows 11 ARM64 <-> WSL2 Debian ARM64）：配对、授权前 0 条、
  跨 500 条未共享隐藏条目同步（`WSL-001`、`WSL-002`）、HTTP 206 字节范围串流与实测 RTT
  （148–175 ms）、标题修改增量刷新、新增共享库回填、仅浏览库禁止播放、撤权清理及 501 条分页用户数据
  推送（`wsl-op-501`）。
- 真实 Android 16 ARM64 模拟器实测（`momo-mygo-0.0.13.apk`，已核实发布版 `mygo_network_security.xml`
  仅放行 `localhost`/`127.0.0.1`/`::1` 明文，且 `android.hardware.camera*` 均为 `required="false"`）：
  基于 `ui/mobile` 重做 Material 3 Expressive 外壳（修复双重叠加 `SafeArea` 内边距导致的 Dock 栏飞跑，
  IME `> 120 dp` 时自动隐藏）、冷启动 1088 ms、大小写不敏感 `momo://` 回车配对、索引与封面解码、
  `AV1` 筛选、经回环代理的 Media3 1.5.1 远程 H.264 播放（`CLEARTEXT_HITS=0`、`PlaybackException=0`，
  修复 `ms.exo != nil` 原生视图挂载后渲染出真实解码画面）、`.mkv` 离线保存保留容器后缀并通过
  SHA-256 校验、收藏、移动端专属设置页及 `2208x1840` 折叠屏双栏布局。
- 仍待验证 / 受环境限制项：macOS 原生真机（`amd64`/`arm64`）、Windows/Linux `x64` 原生真机、
  双实体 PC 局域网（脱离 WSL2 网络与 ADB 反向转发）、实体 Android 手机/折叠屏/平板与真机相机扫码、
  实时 FFmpeg 480p/720p 转码管道实跑（当前主机 PATH 未安装 `ffmpeg`/`ffprobe`；此前 7.1.4/7.1.6 探针
  仅验证编码器可用性）、独显硬件 AV1 编码器（`NVENC`/`QSV`/`AMF`）与 `libvmaf`，以及外部线上 Fetch
  元数据上游（适配器默认关闭且标记 `unverified`，当前仅通过本地模拟 HTTP 服务单测）。

2026-12-16 [0.0.13 实现审查](implementation-review.md) 记录了 Windows 11 ARM64、Debian WSL2 ARM64 和 Android 16 ARM64 模拟器联测，包括此前工作流检查遗漏的条件。早期记录描述各次实验，当前验收状态见 [ROADMAP.md](../../ROADMAP.md)。

2026-12-16 工作流 06（分布式全局媒体库）在 Windows 11 ARM64 与 WSL2 Debian ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`，以及覆盖跨节点去重、私有库隔离、按需元数据缓存、零路径远程详情、分布式全文搜索、离线保留、增量 `afterSeq` 追赶与撤销清理的 `TestGlobalCatalogSyncDedupPermissionsOfflineAndRevoke`）及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 05（PC 节点互联）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及节点管理、配对弹窗与按库权限矩阵 PNG 渲染核对），并完成了 **Windows 11 ARM64 原生进程与 WSL2 Debian ARM64 原生进程的真实双节点双向 TLS 1.3 实测**（一次性 6 位配对码、证书指纹固定、认证探活与撤销后立即 `403`；属 WSL2 虚拟化网络，双实体 PC 局域网仍待第二台真机）以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 04（联合数据迁移）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带时间轴保护预览的数据迁移 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.4`）与 `migrate.test`，完成 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 03（自动化管理）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及待审核、文件整理、元数据来源与脱敏任务中心 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.3`）、`organize.test`、`fetch.test`、`watcher.test`、`server.test` 以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 02（本地媒体库）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带真实封面渲染的媒体库、探索、带 NFO 冲突保护的详情页与播放器 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless` 扫描、实体与 NFO 接口以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 01（工程与数据基线）在 Windows 11 ARM64 上完成验证（`go vet`、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及首次引导、深浅色首页、Momo 桃红强调色与设置页 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`。

2026-12-16 [上游核验](upstream.md)在 Windows 11 ARM64（SQLite `v1.64.0`、MyGo 视频与 `reader_windows.go` 根因分析、FFmpeg `7.1.4` `libsvtav1`/`av1_amf` 与隔离的 Jellyfin `12.4.0` 实测服务）和 Debian WSL2 ARM64（Peach `0000`–`0060` 全部 61 份迁移与 FFmpeg `7.1.6`）上完成。尚未进行 macOS 真机或双实体 PC 局域网测试。

2026-12-16 在 Windows 11 ARM64 的 Chromium 中核查了 `design/` 全部 26 份界面稿：所有页面无控制台报错与未渲染图标，在 Windows/macOS、浅色/深色、侧栏/窄栏/顶栏、系统蓝/桃红及隐私模糊模式下均无溢出，并完成了桌面、托盘、播放器、首次引导、应用锁与 Android 手机/折叠屏视图的截图检查。
