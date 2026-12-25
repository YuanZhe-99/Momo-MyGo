# 函数索引

本表按本仓库的 Go 代码包逐包列出唯一一行：说明该包职责以及阅读代码时应先查看的核心类型与入口函数。所有导出声明及关键内部实现均在源码注释中附带函数说明层（首句概括用途，必要时补充 `Inputs:`、`Returns:`、`Side effects:` 与 `Notes:`）。共享节点核心、三库存储、对等网络、下载引擎与 Android 原生桥接包位于 [`github.com/YuanZhe-99/MyGo-MediaCore`](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/en-us/functions/INDEX.md)，共享窗口外观、响应式信号、表单布局、引导页、托盘与移动端导航原语位于 [`github.com/YuanZhe-99/MyGo-UI`](https://github.com/YuanZhe-99/MyGo-UI/blob/main/doc/en-us/functions/INDEX.md)。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 桌面、Android 与 `--headless` 统一节点入口，负责单实例锁与数据目录锁、更新回退恢复、系统钥匙串挂载及生命周期挂钩 | `main` |
| `internal/momo` | 宿主初始化及挂载在共享本地 Bearer 鉴权下的 Peach 发现、Jellyfin 连通性测试与联合导入 HTTP 路由 | `NewServer`, `ApplyMigration` |
| `internal/momo/avidentity` | 进程域策略注册（`domain.Install`）、番号标准化、多分段解析、剪辑特征提取与无番号主干名归一化 | `ParseCode`, `ParseCodeFromRelPath`, `ExtractCutProfile`, `ExtractReleaseTraits`, `CutKindForProfile`, `NormalizeLocalStem` |
| `internal/momo/avidentity/testnfo` | 安装宿主解析规则后对 `MyGo-MediaCore/nfo` 伴随 `<movie>` NFO 读写与冲突保护的契约测试 | `TestNFORoundTripAndConflictGuard` |
| `internal/momo/avidentity/testorganize` | 安装宿主解析规则后对路径模板整理、预演（Dry Run）、伴随文件绑定与撤销的契约测试 | `TestOrganizePlanApplyAndUndo` |
| `internal/momo/avidentity/testscanner` | 安装宿主解析规则后对增量扫描、根目录健康保护与作品身份无损重识别的契约测试 | `TestScannerIncrementalAndRootGuards` |
| `internal/momo/providers` | 八大类内置元数据来源适配器、站点策略、独立凭据别名、人机验证挑战识别与健康探测 | `defaultProviders`, `register`, `probeSite`, `AmaneOfficialProvider`, `StructuredHTMLProvider`, `GfriendsProvider` |
| `internal/momo/migrate` | 只读 `Peach Data` 目录快照读取器、白名单 `config.toml` 解析器、封面 / 头像提取器、Jellyfin REST 连接器及预览与执行匹配引擎 | `DiscoverPeach`, `ReadPeachSQLite`, `TestJellyfin`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/momo/gui` | 原生 MyGo 桌面外壳与 Material 3 Expressive Android 界面：首次引导、防挤压面板顶栏与顶部标签栏、媒体库 / 收藏 / 历史筛选排序控件（含零作品移动设备默认隐藏过滤）、下载中心、探索、作品详情、播放器（跨重启音量记忆、`Ready()` 就绪续播定位、周期 / 同步落盘与即时对端进度推送、实时转码偏移跳转、断流原地重连及屏幕常亮管理）、移动端播放手势、扫码配对、分级设备移除与降级确认弹窗、全页面按钮忙碌态与结果反馈、收发双向同步实时进度 / 错误清除与可重试请求管理、带托管 FFmpeg 安装与自定义路径指引的 AV1 优化页、任务中心告警清除、设置与应用锁 | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `App.StartDownloads`, `App.applySyncTransfers`, `showPeerInCatalogFilter`, `App.requestPeerLibrarySync`, `App.retrySyncLibraryRequest`, `App.cancelSyncLibraryRequest`, `App.acceptSyncLibraryRequest`, `App.refreshLocalEndpoints`, `App.savePeerAddresses`, `App.savePeerAdvertiseAddrs`, `App.runNodesSyncAll`, `App.probePeerWithFeedback`, `App.removePeerModalOverlay`, `App.downgradeConfirmModalOverlay`, `App.clearPeerLibraryError`, `App.dismissOrphanedGuard`, `App.mobileProbePeer`, `App.retryDesktopPlayback`, `App.retryMobilePlayback`, `App.applyDesktopPlayerVolume`, `App.savePlayerProgressSync`, `App.pushUserdataToPeersAsync`, `App.installManagedFFmpeg`, `App.removeManagedFFmpeg`, `App.pickCustomFFmpegPath`, `App.diagFFmpegLine`, `App.watchPlaybackDisplay`, `App.mobilePlayerPointer`, `ApplyTheme`, `App.NewTray`, `drawSetupArt` |
| `internal/version` | 与 `mygo.json` 同步校验的单一产品版本常量及语义化版本比较工具 | `Version`, `Older` |
| `locales` | 四语种 ARB 本地化目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与自动生成的类型安全文案访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 校验 `doc/en-us` 与 `doc/zh-cn` 结构一致性的工具（文件列表、标题数、表格行数与代码块） | `main` |
