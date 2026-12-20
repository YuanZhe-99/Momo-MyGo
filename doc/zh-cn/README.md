# Momo MyGo 文档

**本目录文档是对代码行为的权威说明。** `doc/en-us/` 是权威源，`doc/zh-cn/` 逐文件镜像它。开发计划与未完成工作不写入本目录；在计划生效期间，它们仅保存在仓库根目录的 `PLAN.md` 与 `ROADMAP.md`。

Momo MyGo 是本地优先的私有媒体管理器。每台 PC 运行同一个完整节点，在单个 Go + MyGo 应用中兼具客户端与服务端。已配对节点交换轻量索引，共同组成统一的全局媒体库。v0.1.0 统一交付 Windows、macOS、Linux 和 Android。各平台当前实测证据见 [platform-notes.md](platform-notes.md)，剩余真机与外部环境待验项见 `ROADMAP.md`；[implementation-review.md](implementation-review.md) 保留了 0.0.13 / 0.0.14 审查记录及其永久回归测试覆盖。

| 文档 | 内容 |
|---|---|
| [architecture.md](architecture.md) | 单节点架构、无窗口一致性与本地 API |
| [identity-and-storage.md](identity-and-storage.md) | 身份模型、番号标准化与三库存储隔离 |
| [library-and-playback.md](library-and-playback.md) | 本地库扫描、NFO、容器探测、实体与本地播放 |
| [automation-and-fetch.md](automation-and-fetch.md) | 兼容 Peach 的 Fetch、待审核队列、Dry Run / 撤销整理、监听与任务中心 |
| [downloads.md](downloads.md) | 本机与节点下载、授权、恢复和 Android 归档 |
| [migration.md](migration.md) | 只读、幂等的 Peach、Jellyfin 与本地文件联合迁移 |
| [peer-network.md](peer-network.md) | PC 节点互联、双向 TLS 1.3 配对与按库权限 |
| [global-catalog.md](global-catalog.md) | 分布式全局媒体库、增量索引同步、按需元数据与搜索 |
| [backup-and-sync.md](backup-and-sync.md) | 对称对等同步、旧版选择性备份、本地快照、恢复演练与操作日志用户数据同步 |
| [optimizer.md](optimizer.md) | 永久 AV1 自动优化、编码器探测、质量门槛与恢复区安全替换 |
| [security-and-packaging.md](security-and-packaging.md) | 安全、应用锁、自启动、安全更新与打包发行 |
| [mobile-client.md](mobile-client.md) | Android 移动客户端、折叠屏布局、Kotlin Media3 桥接与离线缓存 |
| [interface.md](interface.md) | 原生 MyGo 1.0 外壳、设计令牌、隐私模糊与多语言 |
| [upstream.md](upstream.md) | 参考项目及其已核验契约 |
| [third-party.md](third-party.md) | 复用代码与第三方依赖、许可证及义务 |
| [platform-notes.md](platform-notes.md) | 各平台已实现与已实测记录 |
| [implementation-review.md](implementation-review.md) | 0.0.13 / 0.0.14 审查记录与修复回归覆盖 |
| [development.md](development.md) | 开发环境、常用命令与开发循环 |
| [translation-guide.md](translation-guide.md) | 文档镜像规则与术语表 |
| [version-history.md](version-history.md) | 版本历史与上游版本记录 |
| [functions/INDEX.md](functions/INDEX.md) | 各包职责与入口声明 |

## 上游版本

Go 与 MyGo 不固定旧版本，始终跟进最新稳定发布。下表记录最近一次检查时的最新版本（2026-12-18）。

| 组件 | 策略 | 最近检查版本 |
|---|---|---|
| Go | 最新稳定版 | 1.27.5 |
| MyGo | 最新标签 | v1.0.0-beta.14 |
| Peach | 固定参考提交，按决策推进 | `945ae9bbcc3f6fb3a98271d8ac22a6a347497041`（amane `0.30.0`） |
| SQLite 驱动 | 在工作流 01 选定 | `modernc.org/sqlite v1.64.0` |
| 内置播放器 | 在工作流 02 选定 | MyGo `ui/video`（`Media Foundation` / `AVFoundation` / `GStreamer`）+ `mygo.Shell.OpenPath` |
| FFmpeg、编码器 | 运行时检测 | 本地程序与编码器探测结果见 [upstream.md](upstream.md) |
