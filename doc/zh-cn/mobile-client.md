# Android 移动客户端

Momo MyGo 的 Android 客户端（`com.yuanzhe.momomygo`，ARM64，支持 Android 8.0+ / API 26+）内嵌与桌面端一致的 Go + MyGo 节点核心，既可通过双向 TLS 1.3（协议 v2）直接与多台电脑配对互联，也支持本机下载、离线播放缓存与本机媒体库浏览，无需任何中心服务器。

## 自适应 Material 3 Expressive 界面

- **手机、折叠屏与平板自适应布局**：
  - **手机端**：采用全面屏安全区布局与悬浮式 Material 3 Expressive 底部导航岛（**媒体库**、**收藏**、**下载中心**、**设备**、**设置**），支持系统预测式返回（`KeyBack` / `KeyEscape`）、横屏 3–4 列自适应海报网格，以及顶栏一键模糊封面与应用锁按钮。
  - **折叠屏与平板端**：当窗口满足 `width >= 600 dp`、`height >= 480 dp` 且 `width / height >= 0.82`（或 Jetpack Window 报告竖向半开铰链 `FoldingFeature`）时，自动切换为左侧导航栏（Navigation Rail）加双栏主从分栏布局，并在软键盘弹出时平滑收敛底部留白。
- **媒体库浏览、多维筛选与触控交互**：
  - 媒体库工具栏支持切换**网格**与**列表**视图、调整海报**卡片大小**（**小 / 中 / 大**）、按**更新时间 / 名称 / 年份**升序或降序排列（以及跨翻页保持稳定的**随机**排序与**重新打乱**），并可将所选本机或配对电脑媒体库的**厂家**、**人物**、**系列**及多选**标签**筛选器与搜索词、**可播放**、**AV1** 自由组合。
  - 直接在海报上纵向拖动即可顺畅滚动，横向滑动筛选栏可展开更多配对设备，轻点打开**作品详情**，在列表顶部下拉即可触发刷新。
- **动态取色、文案规范与设备管理**：在 Android 12+ 上自动采纳系统 Material You 动态色阶（`DynamicPalette`），低版本自动回退至 Momo Peach Material 3 主题色（浅色 `#FCF8F8`/`#A2385A`、深色 `#161213`/`#FFB0C5`）与自适应桌面图标（`packaging/android/foreground.png`）。无番号作品自然展示标题而绝不渲染硬编码 `"LOCAL"`。**设备**与**设置**页面均支持内联修改本机显示名称（`Node.SetDisplayName`）及配对电脑的多地址列表（`Node.SetPeerAddresses`），实时展示扫描进度条与同步暂停警告横幅，并提供本地化的空闲自动上锁档位（`1 分钟 / 5 分钟 / 15 分钟 / 从不`）。

## Kotlin 原生桥接层（`MyGo-MediaCore/androidhost`）

Android 运行时通过 MyGo 的 Kotlin 原生模块机制（`com.github.yuanzhe_99.mygo_mediacore.androidhost`）与 `MyGo-MediaCore/download/transferhost` 将系统能力桥接至 Go：

- **屏幕、铰链姿态与硬件解码探测**：`Info()` 与 `DynamicPalette()` 读取屏幕参数与 Material You 色板；`WatchPosture()` 监听 Jetpack Window `FoldingFeature` 铰链开合状态；`Decoders()` 枚举 `MediaCodecList` 中的 `AV1`（`video/av01`）、`HEVC` 与 `H.264` 软硬解能力及 10-bit 配置档，供播放选源器参考。
- **系统硬件密钥库与生物识别安全**：使用 Android Keystore（`AES/GCM/NoPadding`）封装本机 32 字节主密钥（`momo-mygo-master` / `momo-master.bin`），集成 `BiometricPrompt` 生物识别与锁屏凭据验证（`AuthenticateDevice()`），并在窗口退入后台（`OnHide`）时自动落盘播放进度、暂停视频并按策略上锁。
- **相机扫码配对与 SAF 归档导出**：内置无需 Google Play 服务的离线 ZXing 扫码界面（`QrScanActivity`，`exported=false`）用于扫描 `momo://pair` 配对二维码；通过 `transferhost` 监听 Wi-Fi 状态、维护下载前台通知，并向用户授权的 Android Storage Access Framework 公共目录写出经 SHA-256 校验的**归档副本**。

## 视频播放、触控手势与屏幕常亮

- **内嵌 Media3 / ExoPlayer（`ExoPlayerView`）**：直接播放本机下载、离线缓存文件以及本地回环 mTLS 1.3 Range / 实时转码票据（`/stream/{ticketID}`，`cleartextLocalhost: true` 严格限制在 `localhost` / `127.0.0.1` / `::1` 回环地址，跨机流量全程走固定指纹双向 TLS 1.3）。支持应用内多音轨与字幕轨选择、来源与画质切换、带时间轴校验的故障切换（`resolver.ResolveFailoverWithCaps`）、播放期间每 20 秒去重保存进度及每 60 秒节流推送用户数据（暂停、退出或播完时立即刷新）。
- **按比例自动旋转、挖孔屏延展与控制栏**：`SetOrientation`（`"auto"`、`"landscape"`、`"portrait"`）与 `SetImmersive` 根据视频宽高比自动横竖屏切换（支持单次播放内手动锁定方向）、沉浸式隐藏系统状态栏与导航栏，并将视频画面铺满包括摄像头挖孔在内的物理全屏（同时保持顶栏和底栏按钮避开挖孔安全区）；活跃播放无操作 3 秒后自动隐藏 HUD，通过常驻透明触控层（`mob-pl-tap`）轻点即可随时唤出或收起控制栏，退出播放时自动恢复系统方向与状态栏。
- **播放手势（`设置 → 播放手势`）**：
  - **横向滑动跳转**（默认开启）：在视频画面上左右滑动可实时预览目标时间点，松手完成一次精准跳转。
  - **纵向亮度与音量手势**（默认关闭，可按需开启）：在画面左半侧上下滑动调节当前窗口亮度（`1–100%`，不改动系统全局亮度设置，退出播放即恢复），在右半侧上下滑动调节播放器增益音量（`0–100%`）；两项均提供默认关闭的本机记忆开关，锁定播放控制栏时自动屏蔽滑动手势。
- **播放期间保持屏幕常亮**：当 Media3 处于可见活跃播放状态时（包括隐藏或锁定控制栏观看期间），应用自动设置 Android `FLAG_KEEP_SCREEN_ON` 防止自动息屏；暂停、播完、播放报错、触发应用锁、切入后台或退出播放器时立即释放，恢复系统正常息屏超时且无需额外系统权限。

## 轻量同步、下载中心与离线缓存

- **前台自动重连**：冷启动、从后台返回前台及网络恢复时，客户端自动并发探测所有已配对电脑（若首次连接失败且界面仍在前台，会自动执行一次快速重试），随各节点响应即时增量刷新全局目录。
- **共享、下载与远端任务触发**：在共享矩阵中，移动端提供 **`关闭 | 开启`** 开关（`开启` 对应 `Stream` 串流模式；完整文件夹双向 `Sync` 仅面向电脑间同步）。**Full** 与 **Store** 两个版本均支持本机 HTTP(S) 直链下载及向已授权配对电脑投递委托下载，**Full** 版还支持本机直接运行种子与磁力下载（默认**仅限 Wi-Fi**，详见 [downloads.md](downloads.md)）；此外支持在**作品详情**中将远端影片**离线保存**（`Node.SaveWorkOffline`）、一键清理封面与离线播放缓存（`Node.ClearMobileCache`，不影响**本机下载**媒体库），以及在拥有对应库权限时远程触发配对电脑执行扫描、Fetch、同步或 AV1 任务。
