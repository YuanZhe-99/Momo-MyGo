# 函数索引

本表按本仓库的 Go 代码包逐包列出唯一一行：说明该包职责以及阅读代码时应先查看的核心类型与入口函数。所有导出声明及关键内部实现均在源码注释中附带函数说明层（首句概括用途，必要时补充 `Inputs:`、`Returns:`、`Side effects:` 与 `Notes:`）。共享节点核心、三库存储、对等网络、下载引擎与 Android 原生桥接包位于 [`github.com/YuanZhe-99/MyGo-MediaCore`](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/en-us/functions/INDEX.md)，共享窗口外观、响应式信号、表单布局、引导页、托盘与移动端导航原语位于 [`github.com/YuanZhe-99/MyGo-UI`](https://github.com/YuanZhe-99/MyGo-UI/blob/main/doc/en-us/functions/INDEX.md)。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 桌面、Android 与无界面节点启动、实例锁、凭据、网络桥接、通过 `core.OpenWithForeground` 设置初始可见性、延后自动配对及退出清理 | `main` |
| `internal/momo` | 宿主初始化及挂载在共享本地 Bearer 鉴权下的 Peach 发现、Jellyfin 连通性测试与联合导入 HTTP 路由 | `NewServer`, `ApplyMigration` |
| `internal/momo/avidentity` | 进程域策略注册（`domain.Install`）、番号标准化、多分段解析、剪辑特征提取与无番号主干名归一化 | `ParseCode`, `ParseCodeFromRelPath`, `ExtractCutProfile`, `ExtractReleaseTraits`, `CutKindForProfile`, `NormalizeLocalStem` |
| `internal/momo/avidentity/testnfo` | 安装宿主解析规则后对 `MyGo-MediaCore/nfo` 伴随 `<movie>` NFO 读写与冲突保护的契约测试 | `TestNFORoundTripAndConflictGuard` |
| `internal/momo/avidentity/testorganize` | 安装宿主解析规则后对路径模板整理、预演（Dry Run）、伴随文件绑定与撤销的契约测试 | `TestOrganizePlanApplyAndUndo` |
| `internal/momo/avidentity/testscanner` | 安装宿主解析规则后对增量扫描、根目录健康保护与作品身份无损重识别的契约测试 | `TestScannerIncrementalAndRootGuards` |
| `internal/momo/providers` | 八大类内置元数据来源适配器、站点策略、独立凭据别名、人机验证挑战识别与健康探测 | `defaultProviders`, `register`, `probeSite`, `AmaneOfficialProvider`, `StructuredHTMLProvider`, `GfriendsProvider`, `fc2Source`, `mergeFC2Member`, `needsMoreMetadata` |
| `internal/momo/webmedia` | 可配置站点域名和跳转、隔离验证、在线浏览、分类、影片卡片和推荐解析、播放解析、封面加载与资源检索 | `New`, `CapabilitiesFor`, `PlayerSelector`, `Client.Browse`, `Client.Categories`, `Client.Detail`, `Client.ResolvePlayback`, `Client.Magnets` |
| `internal/momo/migrate` | 只读 `Peach Data` 目录快照读取器、白名单 `config.toml` 解析器、封面 / 头像提取器、Jellyfin REST 连接器及预览与执行匹配引擎 | `DiscoverPeach`, `ReadPeachSQLite`, `TestJellyfin`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/momo/gui` | 站点偏好设置、桌面与 Android 导航、弹窗快捷键及返回恢复、可见页面和封面加载、在线发现、收藏和内嵌播放、资源复核、下载、配对、同步、播放与进度、优化、设置和应用锁 | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `App.OnFirstForeground`, `App.observeWindow`, `App.syncForeground`, `App.visibleDomains`, `App.requestNodeChange`, `App.runRefresh`, `App.cancelRefresh`, `App.back`, `App.pushRoute`, `App.popRoute`, `App.onlinePage`, `App.onlineFavorites`, `App.playWeb`, `App.webRecommendations`, `App.mobileSiteCheck`, `App.findResources`, `App.resourceBack`, `App.coverBitmapForWork`, `App.startCoverLoads`, `App.syncCoverPeers`, `App.StartDownloads`, `App.settingsSheet`, `App.downloadPanel`, `App.refreshDiscoveryAsync`, `App.refreshLocalEndpoints`, `App.pairFromDiscoveredPeer`, `App.pairEvidence`, `App.submitPair`, `App.pairTargetEdited`, `App.currentInvite`, `App.watchInvite`, `App.clearInvite`, `App.savePeerAddresses`, `App.saveEasyTierProfile`, `App.requestPeerLibrarySync`, `App.applySyncTransfers`, `App.retryDesktopPlayback`, `App.retryMobilePlayback`, `App.watchPlaybackDisplay`, `progressWriter.submit`, `progressWriter.drain`, `progressWriter.pushPending`, `App.flushPlayerProgress`, `App.installManagedFFmpeg`, `ApplyTheme`, `App.NewTray`, `App.Stop`, `Tray.refresh`, `App.enterLock`, `App.windowButtons`, `persistPrefs`, `App.mobileConnectionBar`, `App.openPlaybackSession`, `App.sourceContent`, `App.verifyPanel`, `App.openPrivateSite`, `App.siteVerification` |
| `internal/version` | 与 `mygo.json` 同步校验的单一产品版本常量及语义化版本比较工具 | `Version`, `Older` |
| `locales` | 四语种 ARB 本地化目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与自动生成的类型安全文案访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 校验 `doc/en-us` 与 `doc/zh-cn` 结构一致性的工具（文件列表、标题数、表格行数与代码块） | `main` |
