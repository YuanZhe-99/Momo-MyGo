# Momo MyGo 文档

**本目录文档是对代码行为的权威说明。** `doc/en-us/` 是权威源，`doc/zh-cn/` 逐文件镜像它。开发计划与未完成工作不写入本目录；在计划生效期间，它们仅保存在仓库根目录的 `PLAN.md` 与 `ROADMAP.md`。

Momo MyGo 是本地优先的私有媒体管理器。每台 PC 运行同一个完整节点，在单个 Go + MyGo 应用中兼具客户端与服务端；已配对节点交换轻量索引，共同组成统一的全局媒体库。当前已完成工作流 01–06（工程基线、本地媒体库、自动化管理、联合数据迁移、PC 节点互联与全局媒体库）：单节点核心、身份模型与三库 SQLite 隔离、增量扫描、纯 Go 容器探测、NFO 读写、实体探索与合并、兼容 Peach 的 Fetch 矩阵与待审核冲突/可撤销溯源、带 Dry Run 与一键撤销的文件整理、文件稳定监听器、任务中心、只读幂等且带时间轴保护的 Peach + Jellyfin 联合迁移、双向 TLS 1.3 Ed25519 节点配对与按库权限及局域网发现、轻量索引增量交换与按需元数据缓存及分布式搜索、回环本地 API、四语言 ARB 目录、原生 MyGo 1.0 桌面外壳以及内置 `ui/video` 与外部播放器支持。

| 文档 | 内容 |
|---|---|
| [architecture.md](architecture.md) | 单节点架构、无窗口一致性与本地 API |
| [identity-and-storage.md](identity-and-storage.md) | 身份模型、番号标准化与三库存储隔离 |
| [library-and-playback.md](library-and-playback.md) | 本地库扫描、NFO、容器探测、实体与本地播放 |
| [automation-and-fetch.md](automation-and-fetch.md) | 兼容 Peach 的 Fetch、待审核队列、Dry Run / 撤销整理、监听与任务中心 |
| [migration.md](migration.md) | 只读、幂等的 Peach、Jellyfin 与本地文件联合迁移 |
| [peer-network.md](peer-network.md) | PC 节点互联、双向 TLS 1.3 配对与按库权限 |
| [global-catalog.md](global-catalog.md) | 分布式全局媒体库、增量索引同步、按需元数据与搜索 |
| [backup-and-sync.md](backup-and-sync.md) | 跨节点选择性备份、恢复演练与操作日志用户数据同步 |
| [optimizer.md](optimizer.md) | 永久 AV1 自动优化、编码器探测、质量门槛与恢复区安全替换 |
| [security-and-packaging.md](security-and-packaging.md) | 安全、应用锁、自启动、安全更新与打包发行 |
| [mobile-client.md](mobile-client.md) | Android 移动客户端、折叠屏布局、Kotlin Media3 桥接与离线缓存 |
| [interface.md](interface.md) | 原生 MyGo 1.0 外壳、设计令牌、隐私模糊与多语言 |
| [upstream.md](upstream.md) | 参考项目及其已核验契约 |
| [third-party.md](third-party.md) | 复用代码与第三方依赖、许可证及义务 |
| [platform-notes.md](platform-notes.md) | 各平台已实现与已实测记录 |
| [development.md](development.md) | 开发环境、常用命令与开发循环 |
| [translation-guide.md](translation-guide.md) | 文档镜像规则与术语表 |
| [version-history.md](version-history.md) | 版本历史与上游版本记录 |
| [functions/INDEX.md](functions/INDEX.md) | 各包职责与入口声明 |

## 上游版本

Go 与 MyGo 不固定旧版本，始终跟进最新稳定发布。下表记录最近一次检查时的最新版本（2026-12-16）。

| 组件 | 策略 | 最近检查版本 |
|---|---|---|
| Go | 最新稳定版 | 1.27.5 |
| MyGo | 最新标签 | v1.0.0-beta.13 |
| Peach | 固定参考提交，按决策推进 | `945ae9bbcc3f6fb3a98271d8ac22a6a347497041`（amane `0.30.0`） |
| SQLite 驱动 | 在工作流 01 选定 | `modernc.org/sqlite v1.64.0` |
| 内置播放器 | 在工作流 02 选定 | MyGo `ui/video`（`Media Foundation` / `AVFoundation` / `GStreamer`）+ `mygo.Shell.OpenPath` |
| FFmpeg、编码器 | 在各自工作流选定并记录 | 待工作流 07、09 选定 |
