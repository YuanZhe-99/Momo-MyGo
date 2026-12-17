# Momo MyGo Roadmap

> 来源：开发规划 Rev 4（2026-12-14）第 18–19 页。按用户 2026-12-16 决策：取消单独的 v0.2.0 阶段，
> 将 Android 移动端（工作流 11–16）并入 v0.1.0 统一交付；阶段内从 `0.0.10` 起继续递增小版本号
> （`0.0.11`+），PC 与 Android 全部完成并验收后再正式发布 `v0.1.0`。需求与架构见 [PLAN.md](PLAN.md)。

## 当前状态

`0.0.15`（2026-12-17；含 post-`0.0.15` 剩余能力补齐 `ba1ffd8` 与 MyGo `v1.0.0-beta.14` 界面/文档细化，当前版本保持 `0.0.15`）已完成 [实现审查](doc/zh-cn/implementation-review.md) 与二次审查三项 P0 缺陷修复及审查清单中全部代码可解剩余事项，并分别在真实 Apple M1（`macOS 27.2.1` `arm64`）、Windows 11 ARM64（含临时便携 `jellyfin-ffmpeg 8.1.3-2`、原生实时窗口与 645 条 ARB / `ui.NewTester` 截图复核）、WSL2 Debian ARM64（10 个核心/后端包 `-race`）及 `Pixel_9a_API_36` Android 16 ARM64 模拟器（16 KB 页对齐 APK/AAB；`0.0.14` 正式签名 APK/AAB 已通过 `zipalign` 与 `apksigner` 校验）上完成复验（详见 [platform-notes.md](doc/zh-cn/platform-notes.md)）；因双实体 PC 局域网、`x64` 真机、实体 Android 相机扫码与生物识别、独显硬编（`NVENC`/`QSV`/`AMF`）、Windows 高 DPI 与 `libvmaf`、macOS 正式公证、GitHub 远端 Actions 实跑及外部线上 Fetch 上游尚待真实验证，**v0.1.0 仍未标记为最终通过验收**。下表保留各阶段历史核验，当前结论以工作流 01–16 表为准。

| 项目 | 开发阶段记录（复核前） |
|---|---|
| 工程初始化（AGENTS、PLAN、ROADMAP、双语文档、Go 模块、版本、文档镜像检查） | 已完成 |
| 界面设计稿（`design/`，PC 与移动端静态 HTML） | 已完成，3 项界面决策已确认（见 `design/README.md`） |
| 开工核验（见下节） | 当前环境可完成项已全部完成，详见 [核验记录](doc/zh-cn/upstream.md) 与 [许可](doc/zh-cn/third-party.md) |
| v0.1.0 工作流 01（工程与数据基线） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过；x64 与 macOS 已验证 `CGO_ENABLED=0` 交叉编译，待真机实测） |
| v0.1.0 工作流 02（本地媒体库） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过；x64 与 macOS 已验证 `CGO_ENABLED=0` 交叉编译，待真机实测） |
| v0.1.0 工作流 03（自动化管理） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过；x64 与 macOS 已验证 `CGO_ENABLED=0` 交叉编译，待真机实测） |
| v0.1.0 工作流 04（数据迁移） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过；x64 与 macOS 已验证 `CGO_ENABLED=0` 交叉编译，待真机实测） |
| v0.1.0 工作流 05（PC 节点互联） | 已完成（Windows 11 ARM64 <-> WSL2 Debian ARM64 双节点实测通过；x64、macOS 与双实体 PC 局域网待测） |
| v0.1.0 工作流 06（全局媒体库） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 双节点去重、权限隔离、离线恢复与撤销清理实测通过；x64/macOS 交叉编译通过待真机实测） |
| v0.1.0 工作流 07（播放及路由） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 多来源优选、远程 mTLS Range 串流、权限撤销拦截与时间轴安全故障切换实测通过；x64/macOS 交叉编译通过待真机实测） |
| v0.1.0 工作流 08（备份及同步） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 选择性备份、SHA-256 校验提交、非镜像删除保护、恢复演练与双端用户数据 op-log 同步实测通过；x64/macOS 交叉编译通过待真机实测） |
| v0.1.0 工作流 09（AV1 自动优化） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 五阶段校验流水线、画质/20% 节省率门槛、恢复区 SHA-256 一键还原、文件级锁与 `can_av1` 权限门控实测通过；独显硬编 NVENC/QSV/AMF 与 libvmaf 留待对应真机实测） |
| v0.1.0 工作流 10（PC 产品化） | 已完成（Windows 11 ARM64 与 WSL2 Debian ARM64 应用锁、隐私保护、自启动、Ed25519 签名校验与升级前 SQLite 备份/回滚、5 万条目录规模基准及安全审计实测通过；x64/macOS 真机打包签名待真机实测） |
| v0.1.0 工作流 11–16（Android 客户端与系统集成） | `0.0.11`–`0.0.13` 已提交移动端实现、MyGo 视图测试与模拟器空库截图，详见[版本历史](doc/zh-cn/version-history.md) |

### 本轮复核后的修复顺序建议

1. 优先保护原文件、备份范围和授权边界。验证目标冲突、恢复时文件已变化、撤销授权、跨库操作与用户数据隔离。
2. 修复数据库连接约束、作品与版本关联、迁移重放、目录和用户数据同步。用跨页、跨权限和多剪辑样本复测。
3. 打通移动端配对、刷新、播放与离线清理，按设计稿复核有数据时的手机与折叠屏体验。各端共同验证剩余工作流。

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
| 01 工程与数据基线 | Kyokai/MyGo 工程、Go Core、SQLite、身份模型、双层数据库、API、构建矩阵。 | 已在 Windows ARM64 / WSL2 / macOS Apple M1 实测（连接池 URI 统一启用外键与 `busy_timeout`、三库 v1→最新完整升级链、启动批量 O(N) `ReconcileCatalog`、`safefs` 原子防覆盖重命名、5 万条业务基准、6 目标交叉编译）；x64 真机待测 |
| 02 本地媒体库 | 扫描、完整元数据、搜索、标签、厂家、人物、收藏、NFO、本地播放。 | 已在 Windows ARM64 / WSL2 / macOS Apple M1 实测（APFS/NFC-NFD/离线卷、原生 AVPlayer 实播与切页自动落盘、原位换片隔离旧进度、多剪辑与多分段、手工审核与字段锁优先、无 NFO 重扫保留标题与探测字段） |
| 03 自动化管理 | Peach 全来源 Fetch 兼容、文件监听、模板重命名、批量整理、任务中心、安全撤销。 | 已修复并在 Windows ARM64 / WSL2 `-race` / macOS 实测契约单测与 Dry Run（9 默认来源含自定义 JSON 目录 API、29/29 amane 厂商域与前缀、同源搜索跳详情、EUC-JP 解码、封面/演员头像下载、`ModeFields` 与 `OnlyProviderID` 单来源重试及桌面详情定向获取面板、字段级优先级、批量 NFO 导出、`watcher` 高置信度自动整理、任务暂停/继续/取消、跨卷先提交后删与部分失败撤销）；外部线上 Fetch 上游实测待外部授权/网络环境 |
| 04 数据迁移 | Peach / Jellyfin / 本地文件联合导入、自动番号匹配、路径映射、字段合并、幂等。 | 已在 Windows ARM64 / WSL2 / macOS 实测（逐条独立解析、最长前缀 `RootMappings`、时长未知多版本暂缓进度、`ImportEditionProgress` 水位防回退与重复历史） |
| 05 PC 节点互联 | Client/Server 合一、发现、配对、安全连接、权限、后台运行。 | 已在 Windows↔WSL2 及 macOS 双独立进程实测（纯 Go QR 配对、Ed25519 双向 TLS 1.3、按库与按作品作用域、独立 `CanSyncUserdata`、周期同步、撤权清理票据与封面）；双实体 PC 局域网待测 |
| 06 全局媒体库 | 轻量索引增量交换、按需完整信息、缓存、跨节点去重、分布式查询。 | 已在 Windows↔WSL2 及 macOS 双独立进程实测（跨 500 隐藏条目、增权回填、撤权清理、改名刷新、FTS 重放保护、确定性跨节点分页搜索与过期缓存回收） |
| 07 播放及路由 | 本地/远程多来源选择、直播放、换封装、按需转码、兼容版本故障恢复。 | 已在 macOS 真实 FFmpeg 9.1 实测（`can_play` 校验、实测 RTT、故障切换、Direct Play HTTP 206 Range、Direct Stream 与 480p/720p 实时转码且原文件零改动、按对端复用连接池实现 `delta=+0` goroutines） |
| 08 备份及同步 | 多节点选择性备份、增量传输、恢复、收藏、标签、观看进度和冲突处理。 | 已在 Windows↔WSL2（含 `-race`）及 macOS 双独立进程实测（P0-1 双向对称授权与 `userdata.db` v4 游标、P0-2 单库白名单 `metadata_only` 导出/恢复、5 种模式、本地归档导入导出与 `MOMOENC1` AES-256-GCM 加密、定时备份、规则编辑/删除、手动选片、可选镜像删除预览与 `.momo-trash/`、跨节点 `ArchiveFileToPeer`、三库快照导出与重启前暂存恢复、断点续传、SHA-256 校验、防循环备份与恢复演练） |
| 09 AV1 自动优化 | 库级策略、编码器检测、质量验证、安全替换、可选分布式任务及备份联动。 | 已在 Windows ARM64 / WSL2 `-race` 及 macOS Apple M1 真实 FFmpeg 9.1 实测（P0-3 哈希校验崩溃恢复与 `needs_attention` 冲突保护、分布式 `can_av1` 工作节点与 `RemoteRunner`、跨节点归档联动、资源保护与过期恢复自动清理、诚实区分 VideoToolbox H.264/HEVC 与 AV1、`libsvtav1` 10-bit + 三点 `libvmaf` 99.09 / -78.5%、4 轨道保留与双向 SHA-256 还原）；独显硬编（`NVENC`/`QSV`/`AMF`）待对应硬件 |
| 10 PC 产品化 | 托盘、自启动、更新、隐私保护、跨平台测试、性能基准、安全审计、发行文档。 | 已在 Windows ARM64 / WSL2 / macOS Apple M1 实测（MyGo `v1.0.0-beta.14`、26 份设计稿逐屏核对、645 条四语言 ARB、`⌘K`/`Ctrl+K` 命令面板、前置单实例锁、OS 凭据库注入与如实徽章、应用内签名更新与 `RolledBack()` 自动回滚、托盘隐藏与脱敏通知、诊断报告原子保存、`Momo MyGo.app` 打包与 `codesign --strict`、LaunchAgent `plutil -lint`、5 万条基准与零泄漏验证）；x64 真机、正式公证与 GitHub 远端 Actions 实跑待测 |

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
| 11 Android MyGo | Kyokai 移动架构；手机、折叠屏、平板、自适应导航及主题。 | 已重做并经 `0.0.14` Android 16 模拟器实测（16 KB 页对齐 APK/AAB、`ui/mobile` 悬浮岛、软键盘 Dock 隐藏/恢复、`2208×1840` 折叠屏双栏、`2424×1080` 横屏 3–4 列网格、移动端专属设置）；实体设备待测 |
| 12 多节点连接 | 扫码配对、发现、手动地址、LAN/虚拟网络、恢复与撤销授权。 | 已修复并经 ADB 反向转发实测（即时表单、`momo://pair` 深链接直达配对表单、大小写不敏感回车配对、权限标签、失效 `peerPerms` 清理、ZXing 扫码集成）；真机相机扫码与真实局域网待测 |
| 13 移动全局媒体库 | 轻量索引缓存、按需元数据、查询、筛选及离线状态。 | 已修复并实测（3 部样片与远端封面同步、隐藏库零泄露、AV1 与节点筛选、>24 分页单测、切作品重置状态、多版本详情严格按当前版本过滤来源、本地/远端双状态点） |
| 14 移动播放 | Media3/ExoPlayer 原生视图；AV1 检测、直播放、转码、最佳来源及进度。 | 已修复并经模拟器实测（`cleartextLocalhost` 仅放行回环、`CLEARTEXT=0`、`PlaybackException=0`、Media3 1.5.1 直连与 Windows FFmpeg 480p 实时转码实帧渲染、沉浸式 HUD 与进度条、音字幕轨与旋转接口、切后台自动落盘暂停） |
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
