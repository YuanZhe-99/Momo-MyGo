# Momo MyGo 文档

Momo MyGo 是面向 **Windows、macOS、Linux、无界面 NAS / Docker 与 Android** 的本地优先私有媒体管理器，基于 Go、[MyGo](https://github.com/egoist/mygo)、[MyGo-MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore) 与 [MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI) 构建。每台电脑运行同一个完整节点（单一 `momo` 可执行文件兼具客户端与服务端），已配对设备无需中心服务器即可组成去重的全局媒体库。

`doc/en-us/` 为权威英文规范，`doc/zh-cn/` 为结构完整对应的简体中文镜像。

## 使用指南与开发参考

| 文档 | 面向读者 | 内容概览 |
|---|---|---|
| [user-guide.md](user-guide.md) | 一般用户 | 下载安装、添加媒体库、Fetch 与待审核、预演（Dry Run）/ 撤销整理、设备配对与同步、下载中心、数据迁移、播放、AV1 优化、无界面 CLI |
| [downloads.md](downloads.md) | 用户与开发者 | 本机 HTTP(S) 与 BitTorrent / 磁力下载、跨设备按库允许下载授权、内置与外部 `aria2`、Android 统一包内置引擎及归档副本 |
| [webmedia.md](webmedia.md) | 用户与开发者 | 在线来源的启用、新片与分类浏览、播放选项、站点验证和资源复核 |
| [migration.md](migration.md) | 用户与开发者 | 只读且幂等的 `Peach Data` 目录与 Jellyfin REST 导入器、目标库在线文件匹配、时间轴保护与预览决策说明 |
| [backup-and-sync.md](backup-and-sync.md) | 用户与开发者 | 按库 × 按设备 `Stream \| Sync`、同步请求重试/取消、零重传去重、存储异常保护、首次同步策略、恢复区、本地快照与 `userdata_oplog` 用户数据同步 |
| [optimizer.md](optimizer.md) | 用户与开发者 | 永久 AV1 优化器：实时合成编码探测、五阶段校验流水线、VMAF/SSIM 与空间节省门槛、恢复区还原与跨节点算力协作 |
| [mobile-client.md](mobile-client.md) | 用户与开发者 | Android Material 3 Expressive 手机 / 折叠屏 / 平板界面、Media3 播放与手势、保持屏幕常亮、扫码配对、生物识别解锁与离线缓存 |
| [architecture.md](architecture.md) | 开发者 | 单节点模块分层、四层配置作用域、`--headless` 无界面一致性与受保护的本地 `/api/v1` 接口边界 |
| [identity-and-storage.md](identity-and-storage.md) | 开发者 | 三层媒体身份（`Work` / `Edition` / `MediaFile`）、番号标准化与时间轴匹配、三库 SQLite 隔离、观看历史合并与安全快照 |
| [library-and-playback.md](library-and-playback.md) | 开发者 | 两阶段增量扫描、根目录健康保护、纯 Go 容器探测、NFO 伴随文件、重复视频清理、跨库移动与多来源播放路由 |
| [automation-and-fetch.md](automation-and-fetch.md) | 开发者 | 八大类元数据 Fetch 矩阵、自定义 JSON API、人工辅助浏览器验证、字段锁定与待审核队列、路径模板整理器及文件稳定性监听器 |
| [peer-network.md](peer-network.md) | 开发者 | 固定指纹 Ed25519 双向 TLS 1.3 协议 v2、多地址配对与自动故障切换、设备名称双向同步与按库 `/peer/v1` 授权 |
| [global-catalog.md](global-catalog.md) | 开发者 | 轻量增量索引同步、远端筛选 / 排序 / 分面查询、按页元数据水合与 TTL 缓存、分布式 FTS5 全文搜索及撤销清理 |
| [interface.md](interface.md) | 开发者 | 原生无边框 MyGo 桌面外壳、设计令牌、宽窗页面居中、网格 / 列表 / 随机打乱控件、纯图标播放 HUD 与四语种 ARB 目录 |
| [security-and-packaging.md](security-and-packaging.md) | 开发者 | 应用锁、模糊封面、日志与请求头脱敏、系统凭据库与登录自启、Ed25519 签名更新与数据库回退、Android 统一包校验及 CI/CD 签名 |
| [platform-notes.md](platform-notes.md) | 用户与开发者 | Windows、macOS、Linux、无界面 / Docker 与 Android 各平台系统集成机制、自动化验证覆盖范围与已知限制 |
| [upstream.md](upstream.md) | 开发者 | 参考项目契约（Peach、amane、Jellyfin、Kyokai、MyAnime、MyVidComp）与运行时媒体引擎 / 数据库行为规范 |
| [third-party.md](third-party.md) | 用户与开发者 | 直接依赖、内置引擎许可证、商标声明与开源分发合规要求 |
| [development.md](development.md) | 开发者 | 构建环境要求、本地验证门禁、`MyGo-MediaCore` / `MyGo-UI` 共享模块协作、Android 统一打包与测试原则 |
| [translation-guide.md](translation-guide.md) | 贡献者 | `doc/en-us/` 与 `doc/zh-cn/` 的结构镜像规范、行文风格与中英术语对照表 |
| [version-history.md](version-history.md) | 用户与开发者 | 版本发布记录与历次核验的上游依赖版本 |
| [functions/INDEX.md](functions/INDEX.md) | 开发者 | 按包组织的职责说明与核心入口声明索引 |

## 上游版本

Go 与 MyGo 始终跟随最新稳定版本与最新标签，不做历史锁死；共享模块与参考基线以当前 `go.mod` 和已核验契约为准：

| 组件 | 当前版本 / 基线 | 权威定义位置 |
|---|---|---|
| Go | `1.27.5` | `go.mod` |
| MyGo | `v1.0.0-beta.17` | `go.mod` |
| MyGo-MediaCore | `v0.5.1` | `go.mod` |
| MyGo-Network | `v0.4.0` | `go.mod` |
| MyGo-UI | `v0.3.1` | `go.mod` |
| SQLite (`modernc.org/sqlite`) | `v1.64.0` | `go.mod` |
| 内置视频播放器 | MyGo `ui/video`（`Media Foundation` / `AVFoundation` / `GStreamer`）与 AndroidX Media3 `1.5.1` | `go.mod` / `MyGo-MediaCore/androidhost` |
| 覆盖组网引擎（`EasyTier`） | `v2.7.2`（Android 内置 `libeasytier_ffi.so` / 桌面按需 `easytier-core`） | `MyGo-MediaCore/peer` 与 `MyGo-Network/etcores` |
| 传输引擎（`aria2`） | `1.37.0`（Android 内置 `libaria2c.so`）/ `1.37.0-motrix.28`（桌面按需托管安装） | `MyGo-MediaCore/download` |
| FFmpeg 与 AV1 编码器 | 外部 / 自定义 / 系统路径自动发现或桌面端可选一键托管安装 FFmpeg `9.1` + 实时合成编码探针 | [optimizer.md](optimizer.md)、[upstream.md](upstream.md) |
| Peach 参考基线 | `945ae9bbcc3f6fb3a98271d8ac22a6a347497041`（amane `0.30.0`） | [upstream.md](upstream.md) |
