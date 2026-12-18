# 版本历史

## 0.1.3 · 2026-12-18

2026-12-18 发布 `v0.1.3` — 修复 macOS 标题栏按钮错位、新增 Jellyfin 用户名密码登录与不阻塞 Peach 的降级导入、全 App 持久滚动位置以及任务日志默认收起与限高滚动（`internal/version` 与 `mygo.json` 升级至 `0.1.3`）：
- **macOS 标题栏与导航对齐：** 当 `titleRoom().Bottom > 0` 时移除 `sidebar` 多余的 `8 pt` 顶部内边距，并在 `sb-top`、`pane-head`（额外扣除浮动窗格 `1 pt` 顶边框）与 `topbar` 上应用 `titleBarMetrics` / `paneHeadMetrics` 返回的 `topPad`/`bottomPad` 与 `tb.Left + 8` 左侧留白，拖动占位块改为 `s.Height(s.Fill)` 并补充 `.DragWindow()`，与 Kyokai 及 Nextcloud MyGo 对齐；同步将折叠窄栏（`rail`）顶部留白收紧至 `tb.Bottom + 6`。
- **Jellyfin 用户名密码登录与 API 密钥解析修复：** 所有 Jellyfin 请求均附带标准 `Authorization: MediaBrowser` 请求头（固定 `DeviceId="momo-mygo-import"`，已鉴权时附加 `Token` 与 `X-Emby-Token`）。导入页默认提供**用户名密码**登录（`POST /Users/AuthenticateByName`，支持管理员、普通用户、隐藏用户与无密码账号；新增 `ErrJellyfinInvalidCredentials`），并保留**API 密钥**分段切换。密码与会话令牌仅驻留内存（`JellyfinStatus.AccessToken` 标记 `json:"-"`），在输入指纹未变时跨 `Preview`/`Apply` 复用。在 API 密钥模式下，`/Users` 返回 `401`/`403` 时依次回退 `/Users/Me` 与 `/Users/Public`，`/Users` 与 `/Users/Me` 均返回 `401` 时返回 `ErrJellyfinAccessDenied`（不再误报无法查询用户名）。
- **Jellyfin 失败时不阻塞 Peach 导入：** 当同时配置了已成功读取的 `Peach Data` 与 Jellyfin 时，`Preview` 或 `Apply` 中的非取消类 Jellyfin 错误会写入 `PreviewReport.JellyfinSkipped`、`JellyfinErrorCode` 及脱敏 `JellyfinError`/警告并继续处理 Peach（仅配置 Jellyfin 时仍直接返回错误）。向导仍可进入第 2 步并显示警告横幅，若预览阶段已跳过 Jellyfin 则应用阶段同步跳过；点击**清除**时同时清理旧错误与警告状态。
- **全 App 持久滚动位置：** 将全部 27 处桌面端与移动端 `ui.ScrollView()`（含此前 6 处无 `.Key` 的容器）及任务日志滚动框统一改为 `App.scrollView` / `App.scrollViewScoped`（通过 `TrackScroll(*ui.ScrollState)`），使 `DynamicOn` 重建（展开/收起折叠卡、切换开关或后台 `navShape` 刷新）保持滚动偏移，仅在逻辑作用域变化（作品 ID、设置标签页、导入步骤、媒体库页码、筛选标签）时重置回 `(0, 0)`。
- **任务日志默认收起与限高滚动：** 已完成与已取消任务的日志默认收起，行尾展示带行数的展开/收起按钮（如 `Show details (120)`）；需关注/失败任务保持默认展开；两者均放入带边框的限高可滚动容器（`MaxHeight(240)` / `MaxHeight(220)`）并保持滚动状态。
- **本地化、文档与验证：** 四语言 ARB 新增 11 条（共 1,138 条/语言），同步更新镜像 `doc/{en-us,zh-cn}/{migration,interface,version-history}.md`，补充永久回归测试（`TestJellyfinPasswordAuthHeadersAndPublicFallback`、`TestJellyfinFailureDoesNotBlockPeachImport`、`TestMacOSTitleBarButtonAlignment`、`TestScrollPositionPreservedAcrossCollapsibleCardsAndRebuilds`、`TestTasksFinishedLogCollapsedByDefaultAndScrollable`），并在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、三平台 `go vet`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）与无头 `ui.NewTester` 截图复核。
Go 1.27.5（最新稳定版，已于 2026-12-18 稍早检查）与 MyGo v1.0.0-beta.14（最新标签，已于 2026-12-18 检查），版本不变。

## 0.1.2 · 2026-12-18

2026-12-18 发布 `v0.1.2` — 修复导入（Jellyfin 连接测试/收起/按来源独立开关）、来源（诚实状态/真实探测/按站点独立凭据）与零内置厂牌 Logo 支持（`internal/version` 与 `mygo.json` 升级至 `0.1.2`）：
- **导入与 Jellyfin 交互：** 新增只读 `TestJellyfin`（`POST /api/v1/migrate/jellyfin/test`），补齐**测试连接**、**清除**、**完成**按钮、内联状态提示、折叠后状态徽章及基于 SHA-256 指纹的过期失效；修复填写 Jellyfin URL（或添加文件夹映射）后无法收起的缺陷。新增按来源独立的 `SourceImportOptions`（`Request.PeachOptions` / `Request.JellyfinOptions`，兼容旧版顶层 `Import*` 字段）；Jellyfin 默认仅开启收藏与观看进度，仅开启收藏时自动附带 `IsFavorite=true` 且不触发时长不匹配挂起。
- **来源与 Fetch 修复：** 将 `ErrAccessBlocked`（HTTP `403`/`451` 与反爬/CAPTCHA 页 → `blocked`）与 `ErrUnauthorized`（`401` 或被拒绝的 API 密钥）及 `ErrMissingCredential` 分离，并将 `SourceStatusWaitingAuth` 改为「需要凭据」。修复 `ChainProvider` 中单个受阻/未配置成员污染整组及单次 HTTP 超时中止其余来源的问题；启动时自动清理 `v0.1.0`/`v0.1.1` 遗留在公开分组与 `western` 上的旧 `waiting_auth`。移除跨库共享密钥提示与 `western` 统一密钥输入框；所有多站点分组支持展开查看各站点状态并按站点独立配置密钥/Cookie（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram`、`custom*`）。以受限并发 `CheckProviders`（`POST /api/v1/sources/check`）替换「检查连接」空实现，为「补齐缺失」补齐实时进度条、运行中禁用、结果/异常提示条与行内本地化原因说明。
- **厂牌 Logo（零内置资源）：** 新增增量零清空 `media.db` v11 迁移（`studios.logo_asset`），接入 `GetWorkRelations`、`ListEntities(studio)`、作品详情页及单库元数据快照导出/导入（修复 SQLite `ON CONFLICT` 前缺少 `WHERE true` 的语法问题）。支持从 `Peach Data/generated/logos/`（Unicode `logo_key`、选取最大像素面积位图）与 `generated/avatars/studio-<id>.img` 导入，并在 Fetch 时下载 JSON-LD `brand.logo` / `publisher.logo`。
- **本地化、设计稿、文档与验证：** 四语言 ARB 更新至 1,127 条，同步更新 `design/Fetch.html`、`design/Import.html` 与镜像 `doc/{en-us,zh-cn}/` 文档；已在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、三平台 `go vet`（`windows`/`darwin`/`linux`）、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）、无头 `ui.NewTester` 截图复核与隐私审计。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.1 · 2026-12-18

2026-12-18 发布 `v0.1.1` — `v0.1.0` 发布后全面重构与重设计（`#1–#24`，基于 `v0.1.0` 共 19 个提交；`internal/version` 与 `mygo.json` 升级至 `0.1.1`）：
- **已合入基础与引擎提交（`6fe7c50`..`19eb6e0`，已在 Windows 11 ARM64 通过 `go1.27.5` `CGO_ENABLED=0` 单元测试）：** v0.2 静态界面设计稿（`design/`）、对齐 Kyokai 的 3D 首次引导插图（`internal/gui/tourart.go`）、统一双叶弧形桃纹应用图标与 Retina 单色托盘模板（`IconIsTemplate: true`）、平台/隐私/更新/路由/串流加固（Windows `CREATE_NO_WINDOW`、`SecretStore.IsAvailable()`、持久化 `LockState` 锁定计数、`RollbackUpgrade` `PRAGMA integrity_check`、`ResolveFailoverWithCaps`、`Candidate.FileRole`、`RevokePeer` 活动串流取消、`ResponseHeaderTimeout`）、1,092 条四语言 ARB 消息、基础原语（`config` 本机 `AV1*`/`Sync*`、`probe.FastHash`、`safefs` 根目录保护与两步纯大小写重命名、`identity` `#23` `SameReencode` 与 `#24` 多段 `ParseCode`）、增量零清空存储迁移（`catalog.db` v3、`media.db` v10、`userdata.db` v5、修复 `backupExistingBeforeMigrate` `VACUUM INTO`、30 分钟观看历史合并、3-PC 传递重放）、`fetch`/`optimizer`/`backup` S3 修复、`scanner`/`organize`/`watcher` S3 加固、重写级单 `Peach Data` 文件夹与 Jellyfin 只读导入器、`internal/peer` 协议 v2 + `internal/peersync` 对称同步引擎（`#12`、`#19`–`#23`、13 条 `/peer/v1/sync/*` 路由）、桌面 v0.2 外壳/媒体页/纯图标播放器 HUD 以及 Android Material 3 Expressive 界面打磨。
- **文档与 `design/Sync.html`：** 同步更新 `AGENTS.md`、`PLAN.md`、`ROADMAP.md` 与全部镜像 `doc/{en-us,zh-cn}/` 文档（含 `third-party.md` `tourart.go` 归属与 `golang.org/x/image v0.46.0` 直接依赖提升）；按零 `root_path` 规则移除 `design/Sync.html` 中的远端 `D:\Media\Main` 示例路径并新增暂停/首次同步预览标签。
- **已合入核心/服务端 S4 集成与桌面管理页（`5e519b2`、`fc16ac7`、`09a8a16` 及合并后验证打磨）：** 将 `internal/peersync` 完整接入 `internal/core` 与 `internal/server`（`/api/v1/sync/*`、媒体库增删改查、任务中心扫描/导入进度与僵尸任务清理、`NodeStatus.SyncWarnings`、本机 AV1/同步设置、按库 Fetch 来源覆盖、SSE 心跳、错误响应脱敏及回环双向 TLS 多节点集成测试）。以 `internal/gui/sync.go` 替代 `internal/gui/backup.go`（按库 × 按设备 `Off | Stream | Sync` 矩阵、`#21` 暂停警告横幅、`#22`/`#23` 首次同步策略弹窗、恢复区、本机同步选项与本地快照导入导出）；更新 `Devices`（`nodes.go`）与 `Settings`（`settings.go`，修复实时搜索键冲突、新增媒体库 CRUD、空闲锁 `1/5/15/Never` 与默认折叠诊断面板）；将 `Review`、`Organize`、`Sources`、`Tasks`、`Import`（两步向导）与 `AV1 Optimize`（库规则/本机设置双栏与友好编码器名称）对齐 v0.2 设计稿。同步修复 `internal/gui/remaining_ui_test.go:104` 合并后断言（`"av1_nvenc"` → `"NVENC AV1"`）。
- **已验证与仍待验证：** 已在 Windows 11 ARM64（`go1.27.5`，宿主默认 `CGO_ENABLED=0`）通过全部 24/24 含测试包（默认与显式 `CGO_ENABLED=0`）、全 6 目标 `CGO_ENABLED=0` `cmd/momo` 桌面交叉编译、`gofmt`、`git diff --check`、`go vet`、`mygo vet`、`mygo i18n check -generated`（1,092 条消息）、`checkdocs`、脱敏/隐私审计与无头 `ui.NewTester` 截图复核，并在 WSL2 Debian ARM64 通过 `internal/peersync`、`internal/safefs`、`internal/streaming` 的 `-race` 检测（0 竞争）。Windows/macOS/Linux 原生实时 GUI 与托盘、macOS/Linux/`x64` 真机与其余包 `-race`、双实体 PC / 跨 OS Windows↔WSL2 实时同步、新版 Android APK/真机测试、真实 `ffmpeg`/独显硬编、外部线上 Fetch 与新一轮 CI 仍待验证，详见 [platform-notes.md](platform-notes.md) 与 `ROADMAP.md`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.0 · 2026-12-17

2026-12-17 首个统一交付 PC（工作流 01–10）与 Android（工作流 11–16）的里程碑版本 `v0.1.0`（在 `v0.0.15` 基础上发布 `ba1ffd8`、`8f15b53`、`1fd011e` 与 `71557a6`；遵循 2026-12-16 取消单独 `v0.2.0` 的决策）。已配置公开 GitHub 远端（`YuanZhe-99/Momo-MyGo`）及全部 7 项仓库签名 Secret（`MYGO_UPDATER_PRIVATE_KEY`、macOS Apple Development `.p12` 与 Android PKCS12 keystore），通过 GitHub Actions CI 运行 `50192729125` 全部 8/8 任务（`Checks`、`Android arm64-v8a`、`windows-latest`、`windows-11-arm`、`ubuntu-24.04` 含 `-race` 与 FFmpeg、`ubuntu-24.04-arm`、`macos-latest` 含 `-race` 与 FFmpeg），并修复首次 CI 暴露的三项跨平台 GUI 问题（`71557a6`）：
- 仅在挂载实时 UI 运行时（`hasDesktopRuntime() || runtime.GOOS == "android"`）启动 `App.runIdleLockLoop`，并在 `TestMobileAdaptiveShellPhoneFoldableTabletAndLocales` 中按 `t.Run` 及时回收每个测试实例，消除 `-race` 下无头测试对 MyGo 单 UI 线程响应式状态的数据竞争。
- 为 `m3FilterChip` 增加单行省略支持并将移动端节点筛选芯片上限设为 `148` dp，避免长主机名在 390 dp 手机宽度下将 `AV1` 芯片挤出视口（已在 `TestMobileRealInteractivePairSyncFilterPagingAndSettings` 补充固定长主机名回归测试）。
- 在 `TestQRCodeEncoderAndMacOSVisionDecode` 中由 Swift 将 CoreImage 解码结果写入临时文件再做精确比对，避免虚拟化 macOS VM 的 `IOServiceMatchingfailed` 诊断日志污染输出；同步在 `.github/workflows/release.yml` 补充 `security find-identity` 与 `apksigner verify`。
- 剩余实体硬件、Apple 公证、Windows Authenticode 与实网授权 Fetch 核验继续记录于 `platform-notes.md` 与 `ROADMAP.md`。
Go 1.27.5 与 MyGo v1.0.0-beta.14 已检查，版本不变。

2026-12-17 计划终审排查、自启动/无头与容器部署/CI 补齐及文档与 README 重写（基于 `8f15b53`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **桌面生命周期与跨模式互斥锁：** 将 `platform.BuildAutostartSpec` 从 `--headless` 更新为 `--mygo-opened-at-login`，使登录自启动静默驻留系统托盘/菜单栏并持有桌面单实例锁；新增跨 GUI 与 `--headless` 模式的内核托管 `<dataDir>/momo.instance.lock` 排他锁（`platform.LockDataDir`，基于 `LockFileEx` / `flock`）；补齐 Windows/Linux 首次及第二实例 `momo://` 深链接参数转发；修复 `StartMinimized` 下 macOS 点击程序坞图标恢复窗口；并保持最小化至托盘启动时的常驻/更新/通知能力（`SetDesktopRuntime`）。
- **无头 / Docker / CI 与安全细节加固：** 新增 `--data-dir`（`MOMO_DATA_DIR`）、`--remote-access`、`--peer-listen`、无头模式 `MOMO_AUTOPAIR_URI`、`PeerListenAddr` 实时重绑与可选的 `>= 32` 字符纯内存 `MOMO_API_TOKEN`（`server.NewWithToken`，绝不落盘或入日志）；在 Peach 迁移与元数据归档校验中统一采用 RFC 3986 只读 SQLite URI 转义（`storage.ReadOnlySQLiteDSN`）；将界面错误提示统一接入 `uiErr` 路径/令牌脱敏；新增 `.github/workflows/ci.yml`、多阶段 `Dockerfile` 与 `.dockerignore`；整理同步双语文档与 `ROADMAP.md` 并重写根目录 `README.md`。
Go 1.27.5 与 MyGo v1.0.0-beta.14 已检查，版本不变。

2026-12-17 MyGo 升级与界面/文档细化（基于 `ba1ffd8`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **MyGo `v1.0.0-beta.14` 升级：** 将 `github.com/egoist/mygo` 从 `v1.0.0-beta.13` 升级至 `v1.0.0-beta.14` 并执行 `go tool mygo migrate-ui -write .`（迁移 6 个文件、0 处 TODO，`mygo vet` 通过）。源码核查确认 `mygo/ui/video` 仍未提供桌面端音轨或字幕轨切换接口。
- **桌面界面细化与缺陷修复：** 为桌面端 `WorkDetail` 新增可折叠的**定向获取**面板（补全缺失、全量刷新、含 `cover` 在内的单字段未锁定刷新与跳过缓存的单来源重试），在字段锁列表中加入 `cover`，严格按当前选中版本过滤桌面端可播状态与播放来源列表，在 `WorkDetail` 与 `Explore` 渲染圆形演员头像或首字母徽章，使用等宽 `fmtDurationMs` 格式化版本时长，在 `WorkDetail` 下保持侧边栏/窄栏/顶栏「媒体库」高亮，将 `RestoreOptimizedOriginal` 错误提示至 `workDetailNotice`，并在切换作品时重置临时面板与提示状态（`openWork`/`openWorkEdition`）。在备份页本地归档卡片内直接提供源媒体库选择与「包含已授权用户数据」开关，为窄宽度的备份规则行与 `settingsRow` 补齐换行布局，编辑规则时显示编辑标题；来源页展示「已存凭据」徽章与自定义接口地址，字段优先级标签全面本地化并增加保存反馈与不覆盖未保存输入的刷新同步；AV1 优化页在探测后展示在线远程 AV1 工作节点；移除设置 › 更新标签页重复副标题并将快照关键词纳入设置搜索；本地化 `relativeTimeLabel`；`relaunch()` 在关闭 SQLite 前于 UI 线程同步落盘播放进度；四语言 ARB 目录由 631 条扩展至 **645** 条（新增 `TestWorkDetailTargetedFetchEditionScopingAndReset` 并扩充 `TestRemainingViewsAndHonestCredentialStatus`）。
- **文档同步：** 同步更新镜像双语文档 `README.md`、`development.md`、`third-party.md`、`upstream.md`、`interface.md`、`architecture.md`（补全 `/api/v1` 路由分组，含 `DELETE /api/v1/sources/{providerID}` 与 `/api/v1/fetch/field-priorities[/{field}]`）、`platform-notes.md` 以及 `ROADMAP.md`。
Go 1.27.5 已检查，版本不变；MyGo 已从 v1.0.0-beta.13 升级至 v1.0.0-beta.14。

2026-12-17 完成 `0.0.15` 审查后全部可通过代码解决的剩余事项（提交 `ba1ffd8`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **存储与启动安全：** 新增 `media.db` 迁移 v9（`performers.avatar_asset`、`fetch_providers.endpoint_url`、`backup_rules.{schedule_hours,mirror_delete,manual_media_ids_json}`、`optimizer_policies.{archive_node_id,max_threads,only_on_ac,only_when_idle,min_free_gb}`、`fetch_field_priorities`）、迁移前自动三库快照（`upgrade-backup-pre-migrate/`）、`storage.ValidateSnapshotDir`、`Node.ExportLocalDBSnapshot` 与规避活动 WAL 文件锁的暂存恢复（`StageLocalDBRestore` + 在 `storage.Open` 前执行 `ApplyPendingDBRestore`）。将 GUI `RequestSingleInstanceLock()` 提前至 `core.Open` 之前，接入 `mygo.Updater.RolledBack()` 自动回滚、`ConfirmStart()`、`internal/gui/update.go`（每日检查 + 升级前快照 + `Install` + `Relaunch`）、托盘常驻 `OnClose` `PreventDefault()` + `Hide()`、按 profile 隔离的 `platform.SecretStore` 注入（设置页如实区分「已加密」与「仅内存」）、脱敏桌面通知（`mygo.NewNotification`）以及桌面/Android 诊断报告原子落盘保存（`WriteDiagnosticsJSON`）。
- **备份与本地数据库导入导出：** 新增 `internal/backup/bundle.go`，实现分块流式 AES-256-GCM 加密（`MOMOENC1`、PBKDF2-HMAC-SHA256 210,000 次迭代）、独立 `ExportMetadataBundle` / `ImportMetadataBundle`（默认不覆盖、包含演员头像、兼容旧版 v8 结构）、定时备份（`RunScheduledBackups`）、规则编辑/删除、手动选择作品（`ManualMediaIDs` + 媒体库批量「加入备份」）、可选镜像删除预览与可恢复 `.momo-trash/` 接口（`POST /peer/v1/backup/trash/{fileID}`）以及跨节点 AV1 归档 `ArchiveFileToPeer`。
- **Fetch 与自动化：** 新增第 9 个默认来源 `custom` 与用户自定义 `custom_*` 增删改查和接口编辑，补齐全部 29/29 家 `AmanePrefixToMaker` 前缀映射，新增同源 `SearchLinkPattern` 搜索跳详情、EUC-JP 解码（`seesaa`）、站点 DOM 解析、`RequireHeader`（`instagram`）、封面与新建演员头像下载落盘（`DownloadImageAsset`，探索页直接展示）、`ModeFields`、`OnlyProviderID` 单来源重试、字段级来源优先级、批量 `ExportLibraryNFOs` 与监听回调触发的高置信度自动整理（`autoOrganizeHighConfidence`）。
- **AV1 优化器与桌面界面：** 实现分布式双向 TLS 1.3 AV1 工作节点接口（`MountWorkerRoutesWithRunner`）与 `RemoteRunner`（支持去重、租约回收、SHA-256 校验与清理）；接入跨节点 `OptModeArchive`（仅在数据库提交后清理本地临时归档副本）、资源保护（`MaxThreads`、`OnlyOnAC`、`OnlyWhenIdle`、`MinFreeGB` 与播放期延后）、`maxFiles <= 0` 全量批处理、备份与 AV1 任务中心暂停/继续/取消以及 `PurgeExpiredRecoveries`。新增桌面播放器快捷键（`Space`、方向键、`M`、`F`、`[`/`]`）、修复五阶段步进器阶段名映射、四语言 ARB 目录由 553 条扩展至 631 条（消除硬编码英文界面文案），并在 `backup`、`fetch`、`optimizer`、`core`、`server`、`storage` 与 `gui` 中补充永久回归测试。
Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.15 · 2026-12-17

2026-12-17 发布里程碑版本 `0.0.15`（保留指向 `6964f1b` 的 `v0.0.14` 标签不变；`v0.1.0` 仍待最终验收）。汇总发布下方两项 2026-12-17 macOS、Windows 与 Android 端修复、复验与发布签名更新（`e9e7d7b` 与 `001248c`），并包含使用正式签名密钥构建的 Android ARM64 `0.0.14` APK（`24.71 MB`）与 AAB（`12.85 MB`）验证（通过 `zipalign -c -P 16 4` 与 `apksigner verify --print-certs`；私密签名材料严格保存在仓库外部）。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-17 在 `e9e7d7b` 基础上完成 Windows 11 ARM64、WSL2 Linux ARM64 `-race` 与 Android 16 ARM64 模拟器复验及跨平台缺陷修复：修复 `peer.Server` 启停期间对 `s.srv` 的数据竞争（`internal/peer/transport.go`，同步在 `internal/server/server.go` 局部捕获 `srv` 并补充 `TestServerImmediateStartStopNoRace`）；为对称 P0-1 双向用户数据同步在 Android 节点卡片补齐按节点「同步用户数据」显式开关；修复移动端作品详情多版本来源混排问题，严格按当前选中版本过滤；完善 Android 与桌面端（直达手动/URI 标签）`momo://pair` 深链接路由、手机横屏 3–4 列网格、`fmtBytes` 缓存体积展示、失效 `peerPerms` 清理、Android 切后台（`OnHide`）进度落盘与暂停、命令面板 Windows/Linux `Ctrl+` 快捷键提示、设置遮罩（无位移无重影）与应用锁界面的 Windows 无边框窗口按钮，以及托盘/设置跳转与关窗时的内嵌播放器进度落盘释放。已通过 Windows 11 ARM64 全部 23 个含测试包（含新增 NTFS `MoveFileExW` 与隔离注册表测试）、借助临时便携 `jellyfin-ffmpeg 8.1.3-2` 的全部 5 项真实 FFmpeg 与双独立 OS 进程双向 TLS 1.3 测试、原生 `momo.exe` 实时窗口（`1240×800`、96 DPI）、WSL2 Debian ARM64 上 10 个核心/后端包的 `-race` 检测，以及基于 16 KB 页对齐 `momo-mygo-0.0.14.apk`/`.aab` 的 `Pixel_9a_API_36` 模拟器实机联测（含 PC↔Android 双向 P0-1 同步与隐藏库零泄露、Media3 直连与 480p 实时 FFmpeg 转码、`.mkv` 离线保存、折叠屏双栏、横屏网格与撤销授权全量清理）。同步参照 Kyokai 补齐发布签名配置（`mygo.json` 写入 `updates.publicKey`、新增 `.github/workflows/release.yml` 及双语 `security-and-packaging.md` 签名说明，私钥仅保存在仓库外部）。随 `0.0.15` 发布。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-17 完成二次审查三项 P0 修复（P0-1 双向用户数据推送对称鉴权与 `userdata.db` v4 游标、P0-2 单库白名单 `metadata_only` 导出/恢复、P0-3 基于哈希校验的 AV1 崩溃恢复与跨平台 `RENAME_EXCL`/`RENAME_NOREPLACE`/`MoveFileExW` 原子防覆盖移动），对齐全部 26 份桌面设计稿（`⌘K` 命令面板、纯 Go ISO/IEC 18004 二维码配对弹窗、设置页实时搜索、切页自动落盘并释放原生播放器、清理内部标签与原始 FFmpeg 错误输出、553 条四语言 ARB 消息），并在真实 Apple M1（`macOS 27.2.1` `arm64`）上完成原生界面与 AVPlayer 实播、`Momo MyGo.app` 打包与 `codesign --strict`、APFS/NFC-NFD/离线卷、LaunchAgent `plutil -lint`、真实 FFmpeg 9.1（VideoToolbox H.264/HEVC、`libsvtav1`、`libvmaf` 99.09、480p/720p 实时转码）、双独立 OS 进程双向 TLS 1.3 联测、第五阶段稳定性修复（批量 O(N) `ReconcileCatalog`、`PurgeExpiredCaches`、`streaming.Manager` 复用固定证书连接池实现 `delta=+0` goroutines、`ReviewState == "reviewed"` 优先保护、确定性跨节点分页搜索）、参考 Peach 的 Fetch 适配器加固（amane 29 厂商域路由、FC2 纯数字 ID、AVBase `__NEXT_DATA__`、StashDB/ThePornDB 凭据回退、Gfriends 内存缓存与演员传播）及 6 目标桌面交叉编译。完成 Windows 与 Android 端复验后随 `0.0.15` 发布。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.14 · 2026-12-16

2026-12-16 围绕 [0.0.13 实现审查](implementation-review.md) 完成全面修复，并完成 Android 与桌面端界面视觉与交互打磨（同步计划、界面设计稿与平台矩阵，v0.1.0 统一交付 PC 与 Android；`v0.1.0` 仍待最终验收）。加固文件安全（`internal/safefs`、零覆盖原子移动、同目录同名保护、持久化恢复日志、AV1 完整输出画质与节省率门槛、双向 SHA-256 校验 `RestoreOriginal`、跨卷整理先提交数据库再删源文件及部分失败回滚，以及 `RollbackUpgrade` 数据库路径修复）；落实严格的节点/库/作品/规则级授权、`can_sync_userdata`、500 条分页用户数据同步、SQL 过滤的增量目录同步与补发/漂移恢复及 FTS 重放保护、60 秒 `SyncCycle`、撤销授权后清理串流票据与远端封面（含桌面端内存封面缓存），以及移除明文默认 PIN 的用户自定义应用锁；补齐五种备份模式、严格 AND 规则筛选、限速、SHA-256 去重、防循环备份、`RestoreBackupCopy` 与准确的 `RunRestoreDrill` 状态；通过 SQLite URI 参数（`foreign_keys`、`busy_timeout`、`WAL`、`NORMAL`、`_txlock=immediate`）加固连接池，升级 `media.db` v8 复合外键 `(edition_id, media_id)`、`catalog.db` v2 与 `userdata.db` v3 `ImportEditionProgress` 水位；修复扫描器同路径替换时间轴隔离、无 NFO 重扫保留标题与探测元数据、迁移幂等与最长前缀 `RootMappings`、8 类显式启用 Fetch 适配器、真实用户态登录自启、受 `can_play` 与版本约束的多来源播放（实测 RTT、`ResolveFailover` 与源节点 FFmpeg 实时转码路由）。新增面向 Media3 1.5.1 的 Android `cleartextLocalhost` 回环策略、ZXing 扫码（`CAMERA`，硬件可选）、横屏与轨道切换及保留原封装的 SHA-256 校验离线下载；基于 Material 3 Expressive（`ui/mobile`）重构 Android 端界面并修复键盘弹出时悬浮底栏上浮问题（回归测试 `TestMobileDockHidesOnKeyboardAndStaysAtBottom`）；打磨全部 19 个桌面端视图（`paneHeader` 单行对齐、窄栏图标补全、详情页封面头图与 SVG 星级、状态与体积人性化文案、统一隐私切换按钮、锁屏居中排版、`coverBitmapForWork` 负缓存消除响应式循环，以及 373 条四语言 ARB 目录）。已通过 `gofmt`、`go vet`、`CGO_ENABLED=0 go test -count=1 ./...`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、Windows 11 ARM64 <-> WSL2 Debian ARM64 双节点双向 TLS 联测、`Pixel_9a_API_36` Android 16 ARM64 模拟器实机联测（含远端 H.264 Media3 实播与 `.mkv` 离线保存）、6 目标 `CGO_ENABLED=0` 桌面交叉编译及 Android ARM64 调试 APK/AAB 构建。受设备或环境限制的待验项（macOS 真机、第二台实体 PC、真实 `ffmpeg`/`ffprobe`、实体相机扫码及外部 Fetch 站点实网验证）继续记录于 [platform-notes.md](platform-notes.md)。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.13 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 16（Android 系统集成与 `Pixel_9a_API_36` 真模拟器实机验收——`v0.1.0` 全部 16 项 PC + Android 工作流开发完成）：新增带 SHA-256 校验的可选离线媒体下载（`Node.SaveWorkOffline`）与一键封面/离线缓存清理（`Node.MobileCacheUsage`、`Node.ClearMobileCache`）、`lockWall` 生物识别/系统凭据解锁（`Host.AuthenticateDevice`）与切后台自动锁屏（`OnHide`）、双语 `mobile-client.md`，并在真实 `Pixel_9a_API_36` Android 16 ARM64 模拟器完成实机验证：安装 16 KB 页对齐 `momo-mygo-0.0.13.apk`（25.7 MB），冷启动零 `AndroidRuntime`/`Go` 错误，实测确认 Material You 动态取色、边到边安全区以及手机竖屏（`1080x2400`）向折叠屏展开双栏（`2208x1840`）实时切换并完成实机截图核验，随后完整卸载并关闭模拟器。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.12 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 13–15（移动全局媒体库、Media3/ExoPlayer 播放与授权远程 PC 管理）：新增按需双向 TLS 1.3 封面拉取缓存（`Node.CoverOrRemoteCachePath`）、双向 `POST /peer/v1/userdata/push`（`PushUserdataToPeer`，手机端收藏/评分/分版本播放进度即时回推至已配对 PC）、严格受 `can_edit`/`can_backup`/`can_av1` 按库权限门控的 `POST /peer/v1/manage/trigger`（`internal/peer/manage.go`）、嵌入式 Media3/ExoPlayer 移动端播放器（`internal/gui/mobile_player.go`，通过回环双向 TLS Range/转码票据播放，支持直连/720p 实时转码/480p 蜂窝省流切换与 AV1 硬解状态展示），以及带分版本切换与授权远程操作按钮的移动端作品详情页。已通过双节点双向 TLS 测试、界面截图检查、`CGO_ENABLED=0` 全量测试与 `mygo vet`。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.11 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 11–12（Android MyGo 外壳、Kotlin 原生桥接、折叠屏/平板自适应分栏与多节点配对；按用户决策取消单独的 `v0.2.0`，Android 工作流 11–16 并入 `v0.1.0`）：新增 `internal/androidhost` Kotlin 原生模块（Material You 动态色、`MediaCodecList` AV1/HEVC/H.264 硬解探测、Jetpack Window 折叠铰链姿态、Android Keystore AES-256-GCM 主密钥、`BiometricPrompt` 与嵌入式 AndroidX Media3 ExoPlayer `native.View`）、`internal/gui/{mobile_theme.go,mobile_shell.go}`（手机端 Material 3 Expressive 悬浮底栏、折叠屏/平板满足 `width >= 600 && height >= 480 && width/height >= 0.82` 时自动切换左侧导航栏 + 双栏视图、预测性返回与多节点扫码/手动/局域网配对）、319 条四语言 ARB 目录、Android 自适应图标（`packaging/android/foreground.png`），并通过 `mygo build -debug -platform android/arm64` 实测构建出 16 KB 页对齐的 `momo-mygo-0.0.11.apk`（25.5 MB）与 `.aab`（13.2 MB）。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.10 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 10（PC 产品化——v0.1.0 全部 10 项工作流实现完成）：新增 `internal/privacy`（100,000 轮加盐 HMAC-SHA256 PIN 应用锁、恒定时间比对、5 次失败冷却、空闲锁定与脱敏通知）、`internal/platform`（Windows/Linux/macOS 用户态登录自启动）、`internal/updater`（Ed25519 发布清单验签、安装包 SHA-256 校验与升级前 `VACUUM INTO` 三库备份及 `RollbackUpgrade` 自动回滚）、脱敏诊断接口 `GET /api/v1/diagnostics`（`internal/core/diagnostics.go`）、原生 MyGo 1.0 `lockWall()` 锁屏层（`internal/gui/lock.go`）、`Ctrl+Shift+B`/`Cmd+Shift+B` 一键隐私模糊快捷键、升级版隐私与安全设置页、安全边界审计测试（`internal/server/security_test.go`）、5 万条 `catalog.db` 规模与快照基准测试（`internal/storage/benchmark_test.go`）、295 条四语言 ARB 目录及双语 `security-and-packaging.md`。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.9 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 09（AV1 自动优化）：新增 `media.db` 迁移 v7（`optimizer_policies`、`optimizer_jobs`、`optimizer_recovery`）、纯 Go 净室实现的 `internal/optimizer`（覆盖 NVENC/QSV/AMF/SVT-AV1/libaom 的真实合成试编探测、带 VMAF/SSIM 画质门槛与 >=20% 节省率门槛的五阶段校验流水线、文件级活动任务锁、带 SHA-256 校验一键还原的 `replace` 恢复区、`keep_both` 与 `archive` 模式，以及受 `can_av1 = 1` 门控的双向 TLS 1.3 工作节点能力路由）、`/api/v1/optimizer/*`、283 条四语言 ARB 目录及原生 MyGo 1.0「AV1 自动优化」界面（`internal/gui/optimizer.go`）。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.8 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 08（备份及用户数据同步）：新增 `media.db` 迁移 v6（`backup_rules`、`backup_copies`、`restore_drills`）与 `userdata.db` 迁移 v2（`userdata_peer_cursors`）、`internal/backup`（按库选择性备份模式、受 `can_backup = 1` 保护的双向 TLS 1.3 可续传 `HEAD`/`PUT` 暂存与强制 SHA-256 `POST /commit` 校验、非镜像删除保护、`VACUUM INTO` 一致性快照与远端实时 SHA-256 恢复演练，以及支持取消收藏墓碑与重看纪元保护的双向 `userdata_oplog` 确定性同步）、`/api/v1/backup/*` 与 `/api/v1/userdata/sync`、260 条四语言 ARB 目录及原生 MyGo 1.0「备份与同步」界面（`internal/gui/backup.go`）。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.7 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 07（播放及多来源路由）：新增受按库 `can_play = 1` 与根目录边界保护的双向 TLS 1.3 `GET /peer/v1/files/{fileID}/stream`（`internal/peer/stream.go`）、`internal/resolver`（按 `best`/`fastest`/`quality` 策略的本地与远程多来源排序及基于 `identity.SameTimeline` 的时间轴安全故障切换 `ResolveFailover`）、`internal/streaming`（临时 128 位回环串流票据，支持远程双向 TLS HTTP `206` Range 直播放代理及不触碰原文件的临时 FFmpeg 换封装/实时转码）、`/api/v1/works/{mediaID}/sources`、`/api/v1/playback/sessions`、`/stream/{ticketID}` 与原生播放器多来源切换。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.6 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 06（分布式全局媒体库）：在 `internal/peer/sync.go` 新增受按库 `can_browse = 1` 权限保护的双向 TLS 1.3 `/peer/v1/catalog/changes`、`/peer/v1/metadata/summaries`、`/peer/v1/works/{mediaID}`（仅返回 `FileID` 与技术规格，零远程路径）、`/peer/v1/works/{mediaID}/cover` 与 `/peer/v1/search`；在 `internal/core/global.go` 实现 `SyncPeer`/`SyncAllPeers`、按页按需元数据摘要与 `peer_metadata_cache` TTL 缓存、远程 `GetWorkDetail` 合并及并发分布式搜索 `SearchGlobalWorks`；接入 `POST /api/v1/peers/sync` 与原生界面「立即同步索引」。在 Windows 11 ARM64 与 WSL2 Debian ARM64 上完成跨节点去重、私有库隔离、离线保留、增量 `afterSeq` 追赶及撤销清理验证。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.5 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 05（PC 节点互联）：新增 `media.db` 迁移 v5（`paired_peers`、`peer_library_permissions`）、`internal/peer`（独立于 SQLite 的 Ed25519 TLS 1.3 节点身份、5 次输错自动作废且带证书绑定 HMAC 证明的一次性 6 位配对码与 QR URI、证书指纹固定的双向 TLS 1.3 服务端/客户端、仅在开启远程访问时激活的局域网 UDP 发现、撤销后立即返回 `403` 并清理缓存）、`/api/v1/peers/*` 接口、242 条四语言 ARB 目录、原生 MyGo 1.0 节点管理/配对/按库权限矩阵界面，并完成 Windows 11 ARM64 <-> WSL2 Debian ARM64 双节点双向 TLS 实测。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.4 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 04（联合数据迁移）：新增 `media.db` 迁移 v4（`import_batches` 与 `external_identities` 读写）、`internal/migrate`（自适应 `0060` 与旧结构的严格只读 Peach SQLite 读取器、只读分页 Jellyfin REST 客户端、根路径自动映射、四阶段身份匹配、`identity.SameTimeline` 进度时间轴保护与错版转入待审核、字段锁定保护及 100% 幂等重跑）、`/api/v1/import/*` 接口、218 条四语言 ARB 目录，以及原生 MyGo 1.0 数据迁移与导入视图。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.3 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 03（自动化管理）：新增 `media.db` 迁移 v3（`fetch_providers`、`fetch_cache`、`fetch_provenance`、`review_items`、`organize_batches`、`organize_ops` 与带 `RedactLog` 脱敏的 `tasks`）、`internal/organize`（跨平台安全路径模板清洗、Dry Run 预览、同名冲突保护、日志化同卷/跨卷 SHA-256 校验移动与一键撤销）、`internal/fetch`（兼容 Peach `945ae9b`/amane `0.30.0` 的 8 类来源矩阵、尊重字段锁定的合并器、冲突进入待审核队列、鉴权/限流/结构变化自动暂停与可撤销溯源）、`internal/watcher`（防抖文件稳定监听器）、工作流 03 `/api/v1/*` 接口、200 条四语言 ARB 目录，以及原生 MyGo 1.0 待审核、文件整理、元数据来源与任务中心视图。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.2 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 02（本地媒体库）：新增 `internal/nfo`（兼容 Kodi/Jellyfin/Peach 的 `<movie>` 解析、防静默覆盖原子写入与伴随封面发现）、`internal/probe`（纯 Go MP4/MKV 容器头解析、流式 SHA-256 与可选 `ffprobe`）、`internal/scanner`（增量扫描、移动文件重关联保留 `FileID`/`EditionID`/进度、同番号多版本拆分与离线卷保留）、`media.db` 迁移 v2（`works_fts` 与实体别名/安全合并）、工作流 02 `/api/v1/*` 接口、165 条四语言 ARB 目录，以及原生 MyGo 1.0 媒体库封面渲染、探索与重复实体合并、详情内联编辑/评分/NFO 导出、离线禁止播放、全局 `Ctrl+K`/`Cmd+K` 搜索快捷键及内置 `ui/video` 与外部播放器。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.1 · 2026-12-16

2026-12-16 完成剩余开工核验并落地 v0.1.0 工作流 01（工程与数据基线）：新增 `internal/identity`、`internal/storage`（基于 `modernc.org/sqlite v1.64.0` 的 `catalog.db`、`media.db`、`userdata.db` 三库隔离）、`internal/config`、`internal/core`、`internal/server`（`/api/v1`）、四语言 ARB 目录（`locales/`）、原生 MyGo 1.0 桌面外壳（`internal/gui`）、统一入口 `cmd/momo`（桌面与 `--headless`）以及双语概念文档。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变；引入 `modernc.org/sqlite v1.64.0`。

2026-12-16 开工核验。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-16 初始化。仓库的工程约定（AGENTS.md）、计划（PLAN.md、ROADMAP.md，来自开发规划 Rev 4）、镜像文档、包含版本包与文档镜像检查的 Go 模块，以及 `design/` 中的界面稿。Go 1.27.5、MyGo v1.0.0-beta.13。
