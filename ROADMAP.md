# Momo MyGo Roadmap

> 来源：开发规划 Rev 4（2026-12-14）第 18–19 页。按用户 2026-12-16 决策：取消单独的 v0.2.0 阶段，
> 将 Android 移动端（工作流 11–16）并入 v0.1.0 统一交付；阶段内从 `0.0.10` 起继续递增小版本号
> （`0.0.11`+），PC 与 Android 全部完成并验收后再正式发布 `v0.1.0`。需求与架构见 [PLAN.md](PLAN.md)。

## 当前状态

`v0.1.0` 标签于 2026-12-17 落在 `e8406d4`（汇总 `ba1ffd8`、`8f15b53`、`1fd011e`、`71557a6`，并通过 GitHub Actions CI 运行 `50192729125` 全部 8/8 任务）。**诚实复盘（`#18`）：** 2026-12-17 随后开展的逐项源码核查与用户实测确认，`v0.1.0` 标签打得过早——在 `Peach Data` 完整导入（封面/头像/分类/评分/进度）、扫描进度与任务中心联动、观看历史去重、无番号 `LOCAL` 显示、同步模型（`#12`）与边界安全（`#19`–`#24`）以及整体界面话术上均存在真实缺口。当前版本号**保持 `0.1.0`（未发布新标签、未推送）**，`#1–#24` 系统性重写与加固（`e8406d4..09a8a16`，18 个提交，含 S4 核心/服务端集成与全部桌面管理页）均已合并并在 Windows 11 ARM64 与 WSL2 Linux ARM64 完成全仓静态检查、24/24 包测试、6 目标桌面交叉编译、关键包 `-race` 及无头截图复核；因下方实体设备/跨平台/硬件/外部环境与新一轮 CI 仍待实测，保留 `PLAN.md` 与 `ROADMAP.md` 继续跟踪（详细证据见 [platform-notes.md](doc/zh-cn/platform-notes.md)）。

### 2026-12-17 修订项验收状态（`#1–#24`，未发布变更，版本仍为 `0.1.0`）

| 范围 | 状态（区分已验证与待验证） | 证据与待办 |
|---|---|---|
| v0.2 设计稿（`design/`，含 `Sync.html` 零 `root_path` 修正） | 已落地（静态稿 + 无头截图复核） | `6fe7c50`、`0478374`；桌面管理页已完成无头 `ui.NewTester` 截图复核，待真机窗口/高 DPI 对照 |
| 3D 首次引导插图（`tourart.go`）与统一双叶桃子图标/托盘模板 | 已通过 Windows ARM64 单测与交叉编译 | `f22144d`、`5cfb1d3`；macOS/Linux/Windows 实机托盘菜单栏渲染与 `mygo build` 打包待测 |
| 四语言 ARB 文案（1,092 条消息） | 已通过 `mygo i18n check -generated` | `4fbd197`（`en`/`ja`/`zh-Hans`/`zh-Hant` 各 1,092 条，+2 `mygo.*`）；待真机多语言截断/换行复核 |
| 基础原语与平台/安全加固（`config`/`probe`/`safefs`/`identity`/`nfo`/`platform`/`privacy`/`updater`/`resolver`/`streaming`） | 已通过 Windows ARM64 `CGO_ENABLED=0` 单测与交叉编译 | `6ca1b3f`、`e20a2c5`（含 `#23` 重编码匹配与 `#24` 多段番号解析、`rootguard`、锁定计数持久化、`SecretStore.IsAvailable`、`PRAGMA integrity_check` 回滚） |
| 存储层 S1（`catalog.db` v3、`media.db` v10、`userdata.db` v5） | 已通过 Windows ARM64 默认与 `CGO_ENABLED=0` 单测 | `ee3b9a7`（含迁移前 `VACUUM INTO` 修复、30 分钟观看历史合并、3-PC 传递重放、5 万条基准与 `TestCatalogSchemaBoundary`）；待真实 macOS/Linux `-race` 复跑 |
| 后端引擎 S2/S3（`peer` v2 + `peersync`、`migrate` 重写、`scanner`/`organize`/`watcher`、`fetch`/`optimizer`/`backup`） | 已通过 Windows ARM64 `CGO_ENABLED=0` 单测与交叉编译 | `ab939aa`、`aa1b1ed`、`232c0bc`、`e7a001b`；待跨 OS（Windows↔WSL2）及双实体 PC 真机联测，与真实 `ffmpeg`/外网 Fetch 验证 |
| 桌面外壳/媒体页/播放器与 Android M3 界面 | 已通过 Windows ARM64 `CGO_ENABLED=0` 单测与 `mygo vet` | `d991883`、`8aedfad`、`19eb6e0`；待桌面真机（Windows/macOS/Linux）截图与 Android 真机/模拟器 APK 实测 |
| `internal/core` + `internal/server` S4 集成（含双节点同步集成测试） | 已合入并通过 Windows ARM64 全量测试 | `5e519b2`；Windows ARM64 24/24 包默认与 `CGO_ENABLED=0` 通过（含回环双向 TLS 多节点同步测试）及全 6 目标交叉编译；WSL2 ARM64 `-race` 已通过 `peersync`/`safefs`/`streaming`；待 `core`/`server` `-race` 与跨 OS/实体双 PC 联测 |
| 桌面管理页（`Sync`/`Devices`/`Import`/`Sources`/`Organize`/`AV1 Optimize`/`Review`/`Tasks`/`Settings`） | 已合入并通过 Windows ARM64 单测与无头截图复核 | `fc16ac7`、`09a8a16`（含 `remaining_ui_test.go:104` `"NVENC AV1"` 修复）；`internal/gui`、`mygo vet` 与 `ui.NewTester` `1240×800` 截图通过；待 Windows/macOS/Linux 实机窗口与高 DPI/多语言复核 |

### v0.1.0 剩余待真机与外部环境验收清单

| 类别 | 待验收事项 | 当前状态与阻塞条件 |
|---|---|---|
| 实体多机网络 | 两台以上实体 PC 真实局域网（mDNS/UDP 广播发现）、EasyTier/Tailscale 跨节点联测及对等同步 `#19`–`#23` 全场景（含 Windows↔WSL2 真实空挂载点） | `v0.1.0` 曾通过 Windows 11 ARM64 ↔ WSL2 Debian ARM64 双向 TLS 1.3；`#19`–`#23` 已通过回环双向 TLS 集成测试与 WSL2 `peersync` `-race`，待执行跨 OS Windows↔WSL2 与第二台实体 PC 实测 |
| `x64` 桌面真机 | Windows `x64`、macOS Intel `x64` 与 Linux `x64` 交互式 GUI 运行及 Windows 高 DPI（>100%）/输入法交互 | GitHub Actions 已在原生 `windows-latest`（`x64`）与 `ubuntu-24.04`（`x64`，含 `-race`）通过全量测试与编译；macOS Intel `x64` 仅交叉编译；待对应 `x64` 实体桌面 |
| Android 实体设备 | 手机、折叠屏与平板真机运行、实体摄像头 ZXing 扫码配对、真机生物识别解锁与长期后台漫游恢复 | `Pixel_9a_API_36` Android 16 模拟器端到端联测与 16 KB 正式签名 APK/AAB 已通过；待 Android 真机 |
| 独显硬编与 Windows VMAF | NVIDIA `av1_nvenc`、Intel `av1_qsv`、AMD `av1_amf` 独显硬编及含 `libvmaf` 的 Windows FFmpeg 构建 | Apple M1 `libsvtav1` + `libvmaf` 99.09 与 Windows ARM64 `libsvtav1` + SSIM 已通过；待对应独显硬件 |
| 外部 Fetch 线上源 | 用户授权凭据与真实网络下对各在线元数据来源的端到端请求核验 | 全部适配器及确定性 `httptest` 契约测试已通过，默认关闭并如实标注 `unverified`/`waiting_auth`；待授权实网环境 |
| 发行渠道与公证 | macOS Apple 公证、可选 Windows 代码签名，以及 `#1–#24` 全部合并后的新一轮 CI 全量 8/8 验证 | `v0.1.0` 已通过 GitHub Actions `ci.yml`（8/8）；`#1–#24` 已合入，待推送后复跑 CI，及 Apple Developer ID 公证与 Windows 代码签名凭据 |
| 上游播放器轨道 API | 桌面内置播放器应用内多音轨/字幕轨切换菜单 | 待上游 `mygo/ui/video` 开放桌面轨道枚举/切换接口（当前桌面通过外部播放器交接，Android Media3 已支持应用内切换） |

## 开工核验（工作流 01 之前）

Coding Agent 开工要求：核对参考仓库实际结构、许可证、Peach 来源及数据格式、Jellyfin API、MyGo
视频渲染、MyVideoComp（实际仓库名 MyVidComp）和 FFmpeg 跨架构能力；结果写入
`doc/en-us/upstream.md`、`doc/en-us/third-party.md` 并更新本文件。不得未经验证锁定性能阈值、
协议细节或复用方案。

| 核验项 | 内容 | 结果 |
|---|---|---|
| Peach | 固定参考 commit；SOURCES.md 与实际源码（含 amane 厂商适配器）的来源能力矩阵；Schema、API、用户状态字段、NFO 格式；许可证 | 固定 `945ae9b`（amane `0.30.0` `b8cd4ff`）。已实测完整 `0000`–`0060` 61 份 SQLite 迁移（58 张表）与多资产/用户偏好/观看事件查询，确认来源矩阵、Gfriends 与许可；逐来源 Go 适配器与导入在工作流 03/04 验收 |
| Jellyfin | API 权限、用户数据字段（IsFavorite、Played、PlayCount、PlaybackPositionTicks）、路径可见性；许可证 | 已在隔离临时 Jellyfin 12.4.0 实例实测通过（管理员/非管理员权限、跨用户 `403`、分页、用户观看状态、路径可见性与幂等重查），临时环境已清理 |
| Kyokai | 可复用的平台工程、托盘、自动更新、权限、移动适配与网络连接代码及其边界 | 已确认边界：采用 Go/MyGo 1.0 外壳、托盘与平台工程模式（AGPL-3.0-only）；不引入 Rust `kyokai-core` 与提权辅助程序，保持纯用户态 Go |
| MyAnime | 多来源匹配、元数据合并、增量扫描、整理模板与播放进度的可复用部分；许可证 | 已源码确认（Dart，GPL-3.0，仅参考行为）：匹配、合并、进度与折叠屏断点可参考；无通用磁盘增量扫描与路径模板引擎 |
| MyVidComp（计划写作 MyVideoComp） | 编码器能力检测、参数管理、任务调度的实际代码与可复用模块；许可证 | 已源码核对归档版 `0.5.0`（`98bfc37`）；决定采用纯 Go 独立净室实现，不复制 Rust 源码 |
| MyGo | 视频渲染（libmpv 嵌入或纹理输出）、硬件解码、全屏/画中画在三平台的可行性 | 已实测 Windows ARM64 播放与跳转通过，定位 `TestReaderFrames` 失败根因（`reader_windows.go` B 帧重排与编辑列表偏移）；libmpv、硬解与三平台全屏/画中画留待工作流 02/07 |
| FFmpeg / 编码器 | SVT-AV1、libaom、NVENC、QSV、AMF 及 VMAF 在 Windows/macOS/Linux × x64/ARM64 的可用性与分发方式 | 已实测 Windows 11 ARM64（FFmpeg 7.1.4：`libsvtav1` 通过、`av1_amf` 缺 DLL 失败、无 `libvmaf`）与 WSL2 Debian ARM64（FFmpeg 7.1.6：`libaom-av1`/`libsvtav1` 通过、`av1_nvenc` 缺 CUDA 失败）；x64、macOS、独显硬编与 VMAF 分发留待工作流 09 |
| SQLite | modernc.org/sqlite 的 FTS5、性能与一致性快照；索引记录体积基准 | 已实测并选定 `modernc.org/sqlite v1.64.0`（`CGO_ENABLED=0`、WAL、FTS5、并发 `VACUUM INTO` 快照与 5 万条基准），已在工作流 01 落地三库隔离 |

## v0.1.0 · 完整 PC 端

PC 节点提供 Android 客户端复用的协议与核心功能。

| 工作流 | 交付内容 | 状态 |
|---|---|---|
| 01 工程与数据基线 | Kyokai/MyGo 工程、Go Core、SQLite、身份模型、双层数据库、API、构建矩阵。 | `v0.1.0` 已在 Windows ARM64 / WSL2 / macOS 实测；2026-12-17 已在 Windows ARM64 单测通过 v3/v10/v5 增量迁移与迁移前 `VACUUM INTO` 修复；macOS/Linux `-race` 与 `x64` 真机待复测 |
| 02 本地媒体库 | 扫描、完整元数据、搜索、标签、厂家、人物、收藏、NFO、本地播放。 | `v0.1.0` 已实测；2026-12-17/18 已重写两阶段扫描进度、根健康/空挂载/批量删除保护、`missing_streak >= 2`、多段番号（`#24`）、重编码匹配（`#23`）并完成 S4 任务中心接线，通过 Windows ARM64 全量测试与 WSL2 `safefs` `-race`；待 macOS/Linux 真机复测 |
| 03 自动化管理 | Peach 全来源 Fetch 兼容、文件监听、模板重命名、批量整理、任务中心、安全撤销。 | 2026-12-17/18 已修复 `AmaneOfficialProvider`（`T28`/`MEYD2`、5 位 CID）、Gfriends 32 MiB、跳过暂停/限流源、`UndoBatch` 清空原空字段、按库来源覆盖、多段整理（`#24`）与无锁监听，完成 S4 接线与桌面 `Review`/`Organize`/`Sources`/`Tasks` 对齐并通过 Windows ARM64 全量测试；待外网授权 Fetch 实测 |
| 04 数据迁移 | Peach / Jellyfin / 本地文件联合导入、自动番号匹配、路径映射、字段合并、幂等。 | 2026-12-17/18 已完成重写级 `Peach Data` 单文件夹只读导入（`DiscoverPeach`、封面/头像/分类/评分/进度）与 Jellyfin 用户名解析/主封面/分页，完成 S4 任务中心接线与两步桌面导入页并通过 Windows ARM64 全量测试及无头截图复核；待真实脱敏样本复测 |
| 05 PC 节点互联 | Client/Server 合一、发现、配对、安全连接、权限、后台运行。 | 2026-12-17/18 已落地 `PeerProtocolVersion = 2`（`deviceKind`/`preferredAv1Encoder` 协商）、13 条 `/peer/v1/sync/*` 路由、`NewPinnedStreamingHTTPClient`、S4 接线与桌面 `Devices` 页并通过 Windows ARM64 全量测试；待双实体 PC/WSL2 实测 |
| 06 全局媒体库 | 轻量索引增量交换、按需完整信息、缓存、跨节点去重、分布式查询。 | `v0.1.0` 已实测；2026-12-17/18 已增加 `catalog_entries.sync_group_id`（v3，零禁用列）并保持轻量边界，完成 S4 合并与 Windows ARM64 全量测试 |
| 07 播放及路由 | 本地/远程多来源选择、直播放、换封装、按需转码、兼容版本故障恢复。 | `v0.1.0` 已在 macOS FFmpeg 9.1 实测；2026-12-17/18 已补齐 `ResolveFailoverWithCaps`、`FileRole`、`RevokePeer` 活动流取消、`ResponseHeaderTimeout` 与紧凑图标 HUD，通过 Windows ARM64 全量测试与 WSL2 `streaming` `-race`；待 macOS/Windows/Android 真机实播复测 |
| 08 备份及同步 | 多节点对等同步、选择性备份、增量传输、恢复、收藏、标签、观看进度和冲突处理。 | 2026-12-17/18 按 `#12`/`#19`–`#23` 新增 `internal/peersync` 对称同步引擎、恢复区（`Off/7/14/30d`）、暂停保护（`#21`）、首次同步策略（`#22`）、异编码 4 层匹配（`#23`）与 3-PC 用户数据传递重放（保留旧版 `backup_*` 表与本地 `.tar.gz` 快照），完成 S4 集成与桌面 `Sync` 页并通过 Windows ARM64 回环双向 TLS 测试、WSL2 `peersync` `-race` 与无头截图复核；待 Windows↔WSL2 跨 OS 与双实体 PC 联测 |
| 09 AV1 自动优化 | 库级策略、编码器检测、质量验证、安全替换、可选分布式任务及备份联动。 | `v0.1.0` 曾实测；2026-12-17/18 已修复 `av01` 跳过、`BitDepth10`、试编码 `MinScore`、AV1 衍生谱系、`RecoverInterrupted` 清理、工作节点可续租约、本机/库级作用域拆分、S4 接线与桌面 `AV1 Optimize` 页（友好编码器名）并通过 Windows ARM64 全量测试；待真实 `ffmpeg` 与独显硬编（`NVENC`/`QSV`/`AMF`）实测 |
| 10 PC 产品化 | 托盘、自启动、更新、隐私保护、跨平台测试、性能基准、安全审计、发行文档。 | `v0.1.0` 曾通过 CI 8/8；2026-12-17/18 已落地 v0.2 外壳令牌、3D 引导插图、统一双叶桃子图标/托盘模板、1,092 条四语言 ARB、`LockState` 锁定持久化、`SecretStore.IsAvailable`、`RollbackUpgrade` 完整性校验、Windows `CREATE_NO_WINDOW` 及全部桌面管理页/设置 CRUD，通过 Windows ARM64 24/24 包测试与 6 目标交叉编译；待新 CI 全量复跑、macOS/Linux/`x64` 真机与正式公证 |

### v0.1.0 PC 端退出条件

- 单台 PC 完整独立运行；两台以上 PC 可互相访问，无需独立 Server、中心节点或手机。
- Peach 来源按 PLAN §6 逐项验收；联合迁移自动匹配、重复导入无重复条目，歧义可追溯。
- 多节点目录、按需元数据、最佳来源、备份恢复及 AV1 验证/回滚完成端到端测试。
- 目标平台构建、播放及系统行为达到交付标准；不支持的硬件编码有安全回退。

**统一发布条件：** PC 端满足上述条件，Android 端通过工作流 11–16 验收，并完成跨端联测后发布 v0.1.0。

## v0.1.0 · Android 移动端

移动客户端与多节点连接；复用 PC 端协议，不重新发明媒体系统。

| 工作流 | 交付内容 | 状态 |
|---|---|---|
| 11 Android MyGo | Kyokai 移动架构；手机、折叠屏、平板、自适应导航及主题。 | `v0.1.0` 曾通过模拟器实测；2026-12-17 已修复 `m3Switch`/`m3Segmented` `syncedSignal`、折叠屏响应式安全区与 `Nodes`→`Devices`/`Backup`→`Sync` 文案并通过 Windows ARM64 单测；待新 APK 模拟器与实体设备实测 |
| 12 多节点连接 | 扫码配对、发现、手动地址、LAN/虚拟网络、恢复与撤销授权。 | 已修复并经 ADB 反向转发实测（即时表单、`momo://pair` 深链接直达配对表单、大小写不敏感回车配对、权限标签、失效 `peerPerms` 清理、ZXing 扫码集成）；真机相机扫码与真实局域网待测 |
| 13 移动全局媒体库 | 轻量索引缓存、按需元数据、查询、筛选及离线状态。 | 已修复并实测（3 部样片与远端封面同步、隐藏库零泄露、AV1 与节点筛选、>24 分页单测、切作品重置状态、多版本详情严格按当前版本过滤来源、本地/远端双状态点） |
| 14 移动播放 | Media3/ExoPlayer 原生视图；AV1 检测、直播放、转码、最佳来源及进度。 | `v0.1.0` 曾通过模拟器实测；2026-12-17 已清理 HUD 内部标签、接入 `ResolveFailoverWithCaps` 与播放态节流落盘（20 s 保存 / 60 s 推送）并通过单测；待新 APK 模拟器与真机实播复测 |
| 15 远程管理 | 收藏、标签、评分、观看状态双向同步；授权调用 Fetch、整理、备份、优化任务。 | 已修复并实测（收藏/历史/列表三子页、节点级对称 P0-1「同步用户数据」开关与 PC↔Android 双向收藏/评分同步且隐藏库零泄露、目标 PC 选择、按库权限门控与灰态提示） |
| 16 移动系统集成 | 可选离线媒体、缓存清理、连接恢复、应用锁、生物识别、隐私保护与真模拟器验收。 | 已修复并实测（`.mkv` 后缀保留与 `X-Momo-SHA256` 校验、撤销授权彻底清理全部缓存封面与离线文件、应用锁 PIN 显式设置表单、冷启动约 1.0–2.5 s、Android 正式签名 APK/AAB 校验通过）；真机生物识别与长期后台恢复待测 |

## 最终验收测试矩阵

| 场景 | 必须验证 |
|---|---|
| 身份与迁移 | 番号标准化、同番号不同剪辑、缺失番号、路径变换、重复导入、手动锁定。 |
| Fetch | 逐来源能力矩阵、字段合并、缓存及任务恢复、授权与隐私。 |
| 分布式目录 | 断网/恢复、增量重放、授权撤销、节点离线、快照校验。 |
| 文件及优化 | 重命名冲突、磁盘断开、转码中止、质量失败、跨盘移动、备份恢复及崩溃回滚。 |
| 播放与用户状态 | 本地/远程、远程/远程优选、解码回退、版本时间轴、多端并发编辑。 |
| 发布与安全 | 平台依赖、访问控制、路径穿越、日志脱敏、升级备份及回退。 |
