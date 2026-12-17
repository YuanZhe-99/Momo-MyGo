# 函数索引

每个 Go 包占一行，列出职责与优先阅读的声明。各声明均在文档注释中包含函数说明层（首句说明用途；非平凡声明补充输入、返回、副作用与注意事项）。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 统一 PC 节点入口（桌面图形界面与 `--headless` 无窗口模式） | `main` |
| `internal/androidhost` | Android Kotlin 原生模块：Material You 调色板、MediaCodec AV1/HEVC 探测、Jetpack Window 折叠态、Keystore、生物识别、ZXing 二维码扫描、横竖屏锁定与支持音字幕轨切换的 Media3 ExoPlayer 原生视图 | `NewHost`, `NewExoPlayerView` |
| `internal/backup` | 跨节点选择性备份（全部 5 种模式、单库作用域 `metadata_only` 导出/恢复、本地归档导入导出及可选 `MOMOENC1` AES-256-GCM 加密、定时计划、可选镜像删除预览与 `.momo-trash/`、手动选择、限速、SHA-256 去重、跨节点 `ArchiveFileToPeer`）、可续传传输、校验恢复与恢复演练，以及双端鉴权分页双向 `userdata_oplog` 同步 | `RunRule`, `ExportMetadataBundle`, `ImportMetadataBundle`, `PreviewMirrorDelete`, `ApplyMirrorDelete`, `ArchiveFileToPeer`, `RunRestoreDrill`, `RestoreBackupCopy`, `RestoreMetadataBundle`, `PushUserdataToPeer`, `SyncUserdataFromPeer`, `RegisterPeerRoutes` |
| `internal/config` | 节点数据目录与 `node.json` 原子读写 | `DefaultDataDir`, `LoadOrCreate`, `Save` |
| `internal/core` | 单节点核心、扫描/Fetch/审核/整理/文件监听/任务编排、任务取消、目录重协调与 `FileID` 串流路径边界校验 | `Open`, `Node.Status`, `Node.ScanAllLibraries`, `Node.RunFetchMissing`, `Node.PlanLibraryOrganize`, `Node.ResolveLocalStreamFile`, `Node.CancelTask` |
| `internal/fetch` | 兼容 Peach 的 8 类 Fetch 引擎及 `custom` 自定义 JSON 目录 API（9 条默认行、29/29 amane 前缀）、限速真实适配器（搜索跳详情、EUC-JP、默认关闭、系统凭据库/内存凭据、拒绝绕过验证）、封面/头像下载、`ModeFields`、字段优先级、TTL 缓存、规范字段锁合并器、冲突审核与可撤销溯源 | `NewEngine`, `DefaultProviders`, `Engine.FetchWork`, `Engine.FetchWorkWithOptions`, `DownloadImageAsset`, `Engine.UndoBatch` |
| `internal/gui` | 原生 MyGo 1.0 桌面外壳与 Material 3 Expressive Android 客户端（基于 `ui/mobile` 适配手机/折叠屏/平板）、首次引导、媒体库、探索、详情、`⌘K` 命令面板、纯 Go 二维码配对弹窗、`ui/video` 与 Media3 播放器、审核、整理、来源、任务中心、设置页、应用锁与托盘 | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `ApplyTheme`, `App.NewTray` |
| `internal/identity` | 128 位十六进制标识、番号标准化与作品/版本/文件分离类型 | `ValidID`, `ParseCode`, `MediaIDForCode`, `SameTimeline` |
| `internal/migrate` | 只读 Peach SQLite 与 Jellyfin REST 连接器、根路径映射、时间轴保护合并与幂等导入 | `ReadPeachSQLite`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/nfo` | 兼容 Kodi/Jellyfin/Peach 的 `<movie>` XML 读写、防静默覆盖原子写入与伴随封面发现 | `Parse`, `WriteFileAtomic`, `FindCompanionNFO`, `FindCompanionCover` |
| `internal/optimizer` | 运行时 AV1 编码器探测、五阶段校验优化流水线、资源保护、基于哈希校验的崩溃恢复、`PurgeExpiredRecoveries`、恢复区一键还原、跨节点归档钩子与分布式双向 TLS `can_av1` 工作节点 / `RemoteRunner` | `ProbeEncoders`, `OptimizeFile`, `OptimizeFileWithOptions`, `RestoreOriginal`, `RecoverInterrupted`, `PurgeExpiredRecoveries`, `MountWorkerRoutesWithRunner`, `RemoteRunner` |
| `internal/organize` | 跨平台安全路径模板、Dry Run 预览、同名冲突保护、日志化移动与一键撤销 | `RenderTemplate`, `PlanLibrary`, `ApplyPlan`, `UndoBatch` |
| `internal/peer` | Ed25519 双向 TLS 1.3 节点身份、一次性 6 位配对码、证书指纹固定传输、清单/快照目录同步、源节点 FFmpeg 实时转码、作用域远程管理与可选局域网发现 | `LoadOrCreateIdentity`, `NewServer`, `PairWithPeer`, `PingPeer`, `NewDiscovery` |
| `internal/platform` | 纯用户态登录自启动描述（`reg.exe`、XDG `.desktop`、带 `--mygo-opened-at-login` 的 LaunchAgent `.plist`）、内核托管数据目录单实例锁与按需系统凭据存储封装（`secrets.go`） | `LockDataDir`, `BuildAutostartSpec`, `ApplyAutostart`, `ApplyFileAutostart`, `SaveSecret`, `LoadSecret` |
| `internal/privacy` | 加盐 HMAC-SHA256 PIN 应用锁、冷却保护、空闲锁定与脱敏通知格式化 | `LockState.SetPIN`, `LockState.VerifyPIN`, `FormatRedactedNotification` |
| `internal/probe` | 纯 Go ISO BMFF/MKV 容器头解析、流式 SHA-256 与可选 `ffprobe` 补充 | `File`, `HashFile` |
| `internal/resolver` | 多来源播放评分（`best`/`fastest`/`quality`）、客户端解码能力匹配与时间轴安全故障切换 | `ResolveCandidates`, `ResolveCandidatesWithCaps`, `ResolveFailover` |
| `internal/safefs` | 防静默覆盖文件系统原语：原子不覆盖重命名（`RENAME_EXCL`/`RENAME_NOREPLACE`/`MoveFileExW`）与面向 exFAT/SMB 的 `O_CREATE\|O_EXCL` 回退、排他临时文件、符号链接根目录校验、SHA-256 暂存复制与防冲突唯一命名移动 | `PathWithinRoot`, `LinkOrMoveNoOverwrite`, `MoveNoOverwrite`, `MoveToUniqueNoOverwrite`, `StageCopyNoOverwrite`, `CreateTempExclusive` |
| `internal/scanner` | 增量媒体库遍历、移动文件重关联、同番号多版本拆分与离线卷保留 | `ScanLibrary`, `ScanReport` |
| `internal/server` | 版本化回环 HTTP + SSE API（`/api/v1/...`）与会话或内存运维令牌鉴权 | `New`, `NewWithToken`, `Server.Start`, `Server.Shutdown`, `Server.Token` |
| `internal/storage` | 三库隔离 SQLite 存储（`catalog.db`、`media.db`、`userdata.db`）、RFC 3986 只读 DSN 构造、FTS5、实体管理、自动化表、`VACUUM INTO` 快照与单库作用域元数据导出/导入 | `Open`, `ReadOnlySQLiteDSN`, `Store.QueryGlobalCatalog`, `Store.QueryWorksFiltered`, `Store.MergeEntities`, `Store.CreateOrganizeBatch`, `Store.RedactLog`, `Store.SnapshotAll`, `Store.ExportLibraryMetadataSnapshot`, `Store.ImportLibraryMetadataSnapshot` |
| `internal/streaming` | 临时 128 位回环串流票据（按对端复用固定证书双向 TLS 连接池的远程 Range 代理与临时 FFmpeg 换封装/实时转码） | `NewManager`, `CanLiveTranscode`, `Manager.Issue`, `Manager.ServeHTTP`, `Manager.Close` |
| `internal/updater` | Ed25519 签名发布清单校验与升级前 `VACUUM INTO` 三库快照及自动回滚 | `VerifyManifest`, `VerifyArtifactSHA256`, `PrepareSafeUpgrade`, `RollbackUpgrade` |
| `internal/version` | 产品版本号 | `Version`, `Older` |
| `internal/watcher` | 面向本地与 NAS 根目录的防抖文件稳定监听器 | `New`, `Watcher.Run`, `Watcher.Poll` |
| `locales` | 四语言 ARB 目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与生成访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 文档镜像检查工具 | `main` |
