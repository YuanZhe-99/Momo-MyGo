# Android 移动客户端

[下载中心](downloads.md)提供独立本机库、Wi-Fi 限制、按需前台服务及向指定 Android 文档目录复制并校验的功能。清理离线缓存会保留该库。

Kotlin 命名空间为 `com.github.yuanzhe_99.mygo_mediacore.androidhost`。宿主保留原应用包名并提供 `momo-mygo-master`、`momo-master.bin` 及本地化扫码提示。窗口隐藏时保存进度并暂停，退出播放时发送一次暂停并复原方向。关闭时释放订阅和原生播放器。

播放器可见且 Media3 报告正在播放时，MyGo 通过 Android 的 `FLAG_KEEP_SCREEN_ON` 保持屏幕常亮。暂停、播完、出错、应用锁生效、切到后台或退出播放器时取消常亮。返回仍暂停的视频时，系统继续按原定时间自动息屏。仅隐藏或锁定播放控件不影响常亮。无需额外权限，也不修改系统设置。

Momo MyGo 的 Android 客户端运行同一套 Go + MyGo 核心，并作为轻量客户端复用 PC 双向 TLS 1.3 对等协议（v2），无需独立服务端产品。

## 自适应 Material 3 Expressive 界面

通过媒体库工具栏切换视图、调整卡片大小、排序和筛选。可以选择本机媒体库或已配对电脑上允许浏览的媒体库。选定设备后，可从该设备选择片商、演员、系列和多个标签，并叠加搜索、可播放和 AV1 条件。清除筛选后恢复显示全部设备。

在海报上上下滑动可滚动媒体库，轻点进入作品详情，横滑筛选栏可查看更多设备。在顶部下拉可刷新。启动、回到前台和网络恢复时，客户端并发检查已配对的电脑，每台响应后即可更新目录。应用保持可见时，连接失败的电脑会提前重试一次。常规维护周期和既有媒体库授权不变。

在**设置 → 播放手势**中，左右滑动调节进度默认开启。在画面上拖动可预览目标时间，松手后跳转一次。上下滑动默认关闭，开启后在左侧上下滑动调节窗口亮度，在右侧调节播放器音量。亮度和音量可分别记忆，默认均关闭。退出播放恢复系统亮度，下一次播放从正常音量开始，已记忆的值会在播放时应用。关闭记忆会清除已保存的值。这些偏好仅保存在本机。锁定播放控件时禁用滑动手势。

- **手机布局**采用全面屏安全区、Material 3 Expressive 悬浮底栏（`Library`、`Favorites`、`Downloads`、`Devices`、`Settings`）、预测性返回（`KeyBack` / `KeyEscape`）、横屏响应式 3–4 列海报网格，以及顶栏一键隐私模糊和应用锁控制。用户可见标签与桌面 v0.2 一致（`Nodes` → `Devices`、`Backup` → `Sync`）。
- **折叠屏与平板布局：** 当 `width >= 600 dp`、`height >= 480 dp` 且 `width / height >= 0.82`（或 Jetpack Window 报告竖向半开 `FoldingFeature`）时，自动切换为左侧导航栏与双栏主从分屏。折叠屏导航栏使用响应式 `SafeArea().Get()`（在输入法弹出时钳制底部留白）与适配窄折叠屏的左栏宽度。
- **动态取色与自适应图标：** 在 Android 12+ 上优先使用 Material You 色调角色（`DynamicPalette`），回退至 Momo Peach Material 3 令牌（浅色 `#FCF8F8`/`#A2385A`，深色 `#161213`/`#FFB0C5`）。`packaging/android/foreground.png`（432×432）将双叶渐变桃子居中置于 `#161213` 背景的 66/108 自适应安全区内。
- **响应式、禁用态与消除 `"LOCAL"`（`#10`、`#14`）：** `m3Switch` 与 `m3Segmented` 采用带 `ui.Untrack` 保护的 `syncedSignal`，确保外部状态刷新时同步而不触发误回调。`m3FilterChip` 与 `m3ActionTile` 接入真实 `.Disabled(...)`（未配对或未授权时禁用远端/离线操作，缓存为空时禁用清理按钮）。无番号卡片与详情顶栏使用 `displayTitle` 与 `posterToneKey` 替代 `"LOCAL"`。媒体库与设备页展示 `#21` `m3SyncWarningBanner` 与活动 `m3ScanBar` 进度。作品详情优先选择首个可用本地版本，其次远端版本，最后 `Editions[0]`。空闲锁定档位采用本地化 `1 min / 5 min / 15 min / Never`。移动端设置与设备页均提供内联本机设备名称编辑（`Node.SetDisplayName`），设备页亦支持已配对设备多地址编辑（`Node.SetPeerAddresses`）。移动端设置严格保持仅移动项（无侧边栏布局、独立窗口或开机自启）。

## Kotlin 原生桥接（`MyGo-MediaCore/androidhost`）

`MyGo-MediaCore/androidhost` 通过 MyGo 的 Kotlin 原生模块机制将 Android 平台 API 桥接至 Go：

- `Info()` 与 `DynamicPalette()` 提供设备元数据与 Android 12+ Material You 配色。
- `Decoders()` 枚举 `MediaCodecList` 中的 `video/av01`（AV1）、`video/hevc` 与 `video/avc` 软硬解能力及 10-bit 配置。
- `WatchPosture()` 监听 Jetpack Window `FoldingFeature` 铰链姿态。
- `mobileHost.MasterKey()` 在 Android Keystore 中封装 32 字节密钥（`AES/GCM/NoPadding`）。
- `AuthenticateDevice()` 集成 Android `BiometricPrompt` / 设备凭据解锁，并支持切后台自动锁定（`OnHide`）。
- `SetOrientation(mode)`（`"landscape"`、`"portrait"`、`"auto"`）与 `SetImmersive(enabled)` 根据视频宽高比自动切换横竖屏（先用候选源元数据立即旋转，再随 ExoPlayer `onVideoSizeChanged` 与 `pixelWidthHeightRatio` 修正，用户手动点击 `mpl-rot` 后锁定当前视频方向直至退出），开启沉浸式隐藏系统栏（`BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE`）并允许画面延伸至挖孔区域（API 30+ 使用 `LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS`，API 28–29 使用 `SHORT_EDGES`），在退出播放、锁屏或处理配对 URI 时恢复系统默认方向与状态栏。`mob-player-bleed` 将 `mob-video-stage`、`mob-pl-tap` 与控制栏渐变遮罩向外突破 MyGo 根节点的 `SafeArea()` 内边距，铺满包含挖孔在内的整块物理屏幕，同时保持顶/底控制栏按钮避让挖孔并在播放期间冻结 `mobShellMode.split` 以免旋转销毁重建 ExoPlayer。
- `ExoPlayerView`（`native.View`）在 `ui.NativeView` 中直接嵌入 AndroidX Media3 ExoPlayer（`PlayerView`），通过回环双向 TLS 1.3 Range/转码票据（`/stream/{ticketID}`）或本地离线下载播放。移动端播放器 HUD 移除内部引擎标签（如 `"MEDIA3 / EXOPLAYER"` 与 `"AV1 HW"`），采用 `icRewind10`/`icForward10` 图标与紧凑可折叠模式/来源菜单，在 `mob-video-stage` 上方常驻全屏透明点击捕获层（`mob-pl-tap`），确保 HUD 隐藏时 Android `SurfaceWindow` 仍将整个播放区域保留在 `NativeView` `covers` 中（避免 `PlayerView` 吞掉触摸事件导致无法再次呼出控制栏），并在持续播放空闲 3 秒后自动隐藏 HUD（暂停、报错或展开画质/音轨面板时取消自动隐藏），挂载 ExoPlayer 后锁定 `stageKey` 避免销毁重建原生视图，经 `resolver.ResolveFailoverWithCaps` 执行故障切换，仅在播放中自动保存进度（20 秒间隔、去重），并将对端用户数据推送节流至 60 秒（外加暂停/关闭/完播时立即刷新）。

## 轻量客户端同步、远端 PC 触发与离线缓存

- 支持通过 `momo://pair` 二维码 URI、手动 `host:port` + 6 位配对码或局域网 UDP 发现连接多台 PC。在同步矩阵中，手机仅切换 **`Off | On`**（`On` 映射为 `stream`；拒绝完整 PC `sync`，返回 `400` / `ErrMobileSyncUnsupported`）。
- 按需拉取远端封面（`Node.CoverOrRemoteCachePath`），与已配对 PC 同步收藏/评分与逐版本观看进度（`POST /peer/v1/userdata/push`），在 `OnHide` 时落盘并暂停播放，并触发已授权的远端 PC 任务（`POST /peer/v1/manage/trigger`，受 `can_edit`、`can_backup` 与 `can_av1` 门控）。
- 支持可选的 SHA-256 校验离线下载（`Node.SaveWorkOffline`）与一键清理封面和离线媒体缓存（`Node.ClearMobileCache`）。
