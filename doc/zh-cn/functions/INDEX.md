# 函数索引

每个 Go 包占一行，列出职责与优先阅读的声明。各声明均在文档注释中包含函数说明层（首句说明用途；非平凡声明补充输入、返回、副作用与注意事项）。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 统一 PC 节点入口（桌面图形界面与 `--headless` 无窗口模式） | `main` |
| `internal/androidhost` | Android Kotlin 原生模块：Material You 调色板、MediaCodec AV1/HEVC 探测、Jetpack Window 折叠态、Keystore、生物识别与 Media3 ExoPlayer 原生视图 | `NewHost`, `NewExoPlayerView` |
| `internal/backup` | 跨节点选择性备份、可续传 SHA-256 校验传输、恢复演练与双向 `userdata_oplog` 同步 | `RunRule`, `RunRestoreDrill`, `SyncUserdataFromPeer`, `MountRoutes` |
| `internal/config` | 节点数据目录与 `node.json` 原子读写 | `DefaultDataDir`, `LoadOrCreate`, `Save` |
| `internal/core` | 单节点核心、扫描/Fetch/审核/整理/任务编排与 `FileID` 串流路径边界校验 | `Open`, `Node.Status`, `Node.ScanAllLibraries`, `Node.RunFetchMissing`, `Node.PlanLibraryOrganize`, `Node.ResolveLocalStreamFile` |
| `internal/fetch` | 兼容 Peach 的 8 类 Fetch 引擎、TTL 缓存、尊重字段锁定的合并器、冲突审核与可撤销溯源 | `NewEngine`, `DefaultProviders`, `Engine.FetchWork`, `Engine.UndoBatch` |
| `internal/gui` | 原生 MyGo 1.0 桌面外壳、首次引导、媒体库、探索、详情、`ui/video` 播放器、审核、整理、来源、任务中心、设置页与托盘 | `New`, `App.Focus`, `App.Start`, `ApplyTheme`, `App.NewTray` |
| `internal/identity` | 128 位十六进制标识、番号标准化与作品/版本/文件分离类型 | `ValidID`, `ParseCode`, `MediaIDForCode`, `SameTimeline` |
| `internal/migrate` | 只读 Peach SQLite 与 Jellyfin REST 连接器、根路径映射、时间轴保护合并与幂等导入 | `ReadPeachSQLite`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/nfo` | 兼容 Kodi/Jellyfin/Peach 的 `<movie>` XML 读写、防静默覆盖原子写入与伴随封面发现 | `Parse`, `WriteFileAtomic`, `FindCompanionNFO`, `FindCompanionCover` |
| `internal/optimizer` | 运行时 AV1 编码器探测、五阶段校验优化流水线、恢复区一键还原与双向 TLS `can_av1` 工作节点路由 | `ProbeEncoders`, `OptimizeFile`, `RestoreOriginal`, `MountWorkerRoutes` |
| `internal/organize` | 跨平台安全路径模板、Dry Run 预览、同名冲突保护、日志化移动与一键撤销 | `RenderTemplate`, `PlanLibrary`, `ApplyPlan`, `UndoBatch` |
| `internal/peer` | Ed25519 双向 TLS 1.3 节点身份、一次性 6 位配对码、证书指纹固定传输与可选局域网发现 | `LoadOrCreateIdentity`, `NewServer`, `PairWithPeer`, `PingPeer`, `NewDiscovery` |
| `internal/platform` | Windows、Linux XDG 与 macOS LaunchAgents 纯用户态登录自启动描述与应用 | `BuildAutostartSpec`, `ApplyFileAutostart` |
| `internal/privacy` | 加盐 HMAC-SHA256 PIN 应用锁、冷却保护、空闲锁定与脱敏通知格式化 | `LockState.SetPIN`, `LockState.VerifyPIN`, `FormatRedactedNotification` |
| `internal/probe` | 纯 Go ISO BMFF/MKV 容器头解析、流式 SHA-256 与可选 `ffprobe` 补充 | `File`, `HashFile` |
| `internal/resolver` | 多来源播放评分（`best`/`fastest`/`quality`）与时间轴安全故障切换 | `ResolveCandidates`, `ResolveFailover` |
| `internal/scanner` | 增量媒体库遍历、移动文件重关联、同番号多版本拆分与离线卷保留 | `ScanLibrary`, `ScanReport` |
| `internal/server` | 版本化回环 HTTP + SSE API（`/api/v1/...`）与会话令牌鉴权 | `New`, `Server.Start`, `Server.Shutdown`, `Server.Token` |
| `internal/storage` | 三库隔离 SQLite 存储（`catalog.db`、`media.db`、`userdata.db`）、FTS5、实体管理、自动化表与 `VACUUM INTO` 快照 | `Open`, `Store.QueryGlobalCatalog`, `Store.QueryWorksFiltered`, `Store.MergeEntities`, `Store.CreateOrganizeBatch`, `Store.RedactLog`, `Store.SnapshotAll` |
| `internal/streaming` | 临时 128 位回环串流票据（远程双向 TLS Range 代理与临时 FFmpeg 换封装/实时转码） | `NewManager`, `CanLiveTranscode`, `Manager.Issue`, `Manager.ServeHTTP` |
| `internal/updater` | Ed25519 签名发布清单校验与升级前 `VACUUM INTO` 三库快照及自动回滚 | `VerifyManifest`, `VerifyArtifactSHA256`, `PrepareSafeUpgrade`, `RollbackUpgrade` |
| `internal/version` | 产品版本号 | `Version`, `Older` |
| `internal/watcher` | 面向本地与 NAS 根目录的防抖文件稳定监听器 | `New`, `Watcher.Run`, `Watcher.Poll` |
| `locales` | 四语言 ARB 目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与生成访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 文档镜像检查工具 | `main` |
