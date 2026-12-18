# 界面

Momo MyGo 的桌面界面（`internal/gui`）基于原生 MyGo 1.0（`github.com/egoist/mygo/ui`）直接构建，遵循 `design/` 中确认的 v0.2 视觉设计稿以及与 Kyokai、Nextcloud MyGo 共享的外壳模式。

## 外壳、设计令牌与四层作用域模型

- **v0.2 令牌与无边框窗口：** 采用 `mygo.TitleBarHiddenInset`（Windows 11 `VibrancyMica`、macOS `VibrancySidebar`）、Windows/Linux 自绘窗口按钮（在设置、配对、命令面板等所有遮罩层隐藏，状态由 `syncedSignal` 驱动），浮动窗格圆角为 4 pt（Windows/Linux）与 14 pt（macOS）。`style.go` 对齐 `design/momo.css` v0.2 令牌（暗色 `accentText` 系统蓝 `#93C5FD` / 桃粉 `#FBCFE0`、半透明 `border`/`borderStrong`/`hairline`、独立的 `*Dot` 与文字色调、macOS `base` `#ECECEF`/`#1B1B1F`、10 套 `posterPalettes`、`sidebarW = 244`、`railWMac = 82`、`sbTopH = 50`、`paneHeaderH = 48`、`topBarH = 44`/`48`）。在 macOS 上，`sidebar`、`sb-top`、`pane-head` 与 `topbar` 会去掉多余的顶部容器内边距并应用 `titleBarMetrics` / `paneHeadMetrics` 返回的垂直偏移（计入窗格 1 pt 顶边框），使导航按钮与红黄绿交通灯中心线精确对齐。默认跟随系统强调色，可在设置中选择 **Momo Peach**。
- **持久滚动位置：** 桌面端与移动端的每一处 `ui.ScrollView` 均通过 `TrackScroll` 绑定持久 `*ui.ScrollState`（`App.scrollView` / `App.scrollViewScoped`），因此 `DynamicOn` 重建（展开/收起折叠卡、切换开关或后台刷新）会保持当前滚动偏移，仅在逻辑作用域变化（如切换作品 ID、设置标签页、导入步骤、媒体库页码或筛选标签）时重置回 `(0, 0)`。
- **四层作用域模型（`#13`）：** 管理页与设置页展示显式作用域栏与标签（**App** / **Library** / **Device** / **Library × Device**），与 [architecture.md](architecture.md) 中的后端拆分保持一致，不再把硬件限制混入库规则或隐式选中 `[0]`。
- **导航术语与布局：** 支持完整侧边栏（主导航、直接展开全部 6 项 `Manage` 入口：`Review`、`Organize`、`Sources`、`Import`、`Sync`、`AV1 Optimize`，以及 `Devices` 与页脚）、折叠窄栏与顶部标签页。用户可见标签将 `Backup` 改为 **`Sync`**（同步），`Nodes` 改为 **`Devices`**（设备）（保留旧 Go i18n 标识符以兼容）。
- **统一品牌图标与托盘模板（`#6`）：** `packaging/icon.png`（1024×1024）、`packaging/android/foreground.png`（432×432）与应用内 `brandMark` / `icMark` 共用双叶弧形桃纹标记（`#FFB38A → #F0627E`）。`internal/gui/tray.go` 嵌入 8 倍超采样纯黑透明通道模板（`tray-darwin.png` 36×36 = 18 pt 下精确 2× Retina；`tray.png` 48×48）并设置 `IconIsTemplate: true`，由 MyGo `v1.0.0-beta.14` 在 macOS、Windows 与 Linux（存在 `org.freedesktop.portal.Settings` 时）自动适配浅/深色前景。
- **首次引导 3D 插图与语言切换（`#1`）：** `internal/gui/tourart.go` 绘制对齐 Kyokai 的 3D 轴测插图（`boxModel`/`computerModel`、分平台 Apple/Windows/Linux 标识、受 `ReduceMotion()` 控制的 5 秒 `bob` 动效与本地化 `setupArtLabels`）。语言分段控件经 `effectiveLanguage(c)` 解析当前高亮项并实时切换（`chooseLanguage` + `OnLocaleChanged`）。

## 视图、播放器 HUD 与文案边界

- **消除 `"LOCAL"` 回退（`#14`）：** 无番号作品绝不显示 `"LOCAL"`。卡片、缩略图、列表行与命令面板统一使用 `displayTitle`（片名或文件名）与确定性 `posterToneKey(mediaID, title, code)` 配色。
- **扫描进度、`#21` 警告与作品详情：** 首页与媒体库展示实时 `scanBar` 进度（含跳转任务中心与取消），首次扫描期间展示柔和空态（扫描中不显示 `LibraryEmpty`），并展示 `#21` 暂停同步警告横幅。作品详情优先选择首个可用本地版本而非远端或陈旧空 `Editions[0]`，清晰列出 `#23` 替代编码与 `#24` 多分段文件，将路径/哈希/`FileID` 收纳在默认折叠的详情面板中，并保留可折叠**定向获取**面板，同时在顶部操作栏提供直接的**获取信息**按钮（含运行状态与验证跳转）、本地化版本/命名空间标签（`localizedEditionLabel` / `localizedNamespaceLabel`）以及版本类型与中文字幕徽章。媒体库网格卡片与列表行亦提供紧凑的单项**获取信息**图标按钮，支持单个作品直接获取。观看历史按「今天 / 昨天 / 本周早些时候 / 更早」分组展示单次合并会话行。
- **通用纯图标播放器 HUD（`#8`、`#9`、`#10`）：** 默认在主窗格打开，随时可弹出独立窗口（响应式 `detachedPlayerView`）。控制栏采用紧凑线性矢量图标（`↺10`、播放/暂停、`↻10`、音量/静音、字幕提示、画中画、全屏、弹出、外部播放器）配本地化提示，并将来源、画质与版本切换整合至单一 `ui.PopoverBase`。`savePlayerProgressAt` 对拖动进度防抖（350 ms）并跳过冗余写入；故障切换使用 `resolver.ResolveFailoverWithCaps`。由于 `mygo/ui/video`（`v1.0.0-beta.14`）尚未开放桌面端音字幕轨切换 API，桌面多轨切换通过外部播放器交接完成。
- **桌面管理页（`Sync`、`Devices`、`Import`、`Sources`、`Organize`、`AV1 Optimize`、`Review`、`Tasks`）：** `internal/gui/sync.go` 替代 `backup.go`，提供柔和零设备空态、`#21` 暂停警告横幅（原因脱敏并需手动恢复/重新绑定/取消关联）、按库 × 按设备 `Off | Stream | Sync` 矩阵（移动端 `Off | On`）、`#22`/`#23` 首次同步策略弹窗、本机同步选项、恢复区与本地快照导入导出；`Devices`（`nodes.go`）镜像展示按设备权限并预计算配对二维码；`Import`（`import.go`）提供两步 `Peach Data` 文件夹与 Jellyfin 向导（Jellyfin 默认使用用户名密码登录并提供 API 密钥切换、按来源独立开关，以及 Jellyfin 失败时不阻塞 Peach 的降级提示）及结构化 `ReasonCode` 状态徽章；`Review`（`automation.go`）在左侧队列提供全选/全不选工具栏及批量**保留当前**/**采纳推荐**操作，右侧提供结合实时 `WorkDetail` 与字段锁状态的前后并排对比表、逐字段勾选与**全选字段**/**取消全选**、按来源**全部使用**、`performers`/`tags` **合并两者**按钮及完全本地化的摘要（最多加载 200 条待审核项）；`Sources` 新增**本机设置**卡片（**后台自动获取**开关与**保守 / 均衡 / 快速**速度级别）、用户协助人机验证横幅（同步展示于 `Tasks`）及受阻站点的**去验证**按钮；`Tasks`（`automation.go`）将脱敏日志放在限高可滚动的折叠面板中（已完成/已取消任务默认收起并显示行数，需关注/失败任务默认展开且可滚动）；`AV1 Optimize`（`optimizer.go`）将库规则与本机设置分栏并显示友好编码器名称（如 `NVENC AV1`、`SVT-AV1 (CPU)`）；`Settings`（`settings.go`）补齐媒体库 CRUD 并将内部数据库文件名收纳于默认折叠的诊断面板中。
- **命令面板、二维码配对与设置：** `⌘K`/`Ctrl+K` 打开命令面板；配对弹窗渲染纯 Go ISO/IEC 18004 二维码与 6 位配对码；设置页支持实时搜索。`internal/gui/app.go` 除 PNG/JPEG 外还注册了 `golang.org/x/image/webp` 与 `image/gif` 解码器。
- **隐私与 `Peach` 文案边界：** 主界面采用自然平实的用户文案，绝不暴露原始 `MediaID`、`FileID`、`NodeID`、哈希、原始 FFmpeg stderr、内部命名空间或 `amane`（`amane_opt` 在界面显示为 **Additional catalogs / 额外目录**）。**`Peach`** 仅允许出现在 `Import*`、`SetupMoreImport*`、`HistoryImportedFrom("Peach")` 与 **Momo Peach** 强调色（`SettingsAccentPeach`/`SettingsAccentDesc`）中。

## 本地化

所有面向用户的文案均存放在 `locales/` 下的 ARB 目录中（`en`、`zh-Hans`、`zh-Hant`、`ja`；当前每种语言 **1,198** 条消息）。`go tool mygo generate` 生成 `locales/catalog_gen.go`，`go tool mygo i18n check -generated` 强制校验四种语言完全一致。
