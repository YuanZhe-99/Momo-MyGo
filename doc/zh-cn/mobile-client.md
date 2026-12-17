# Android 移动客户端

Momo MyGo 的 Android 客户端运行同一套 Go + MyGo 核心，并直接复用 PC 端双向 TLS 1.3 节点协议，无需独立服务端产品。

## 自适应 Material 3 Expressive 界面

- **手机布局**：边到边安全区适配、悬浮 Material 3 Expressive 底部导航栏（`媒体库`、`收藏`、`节点`、`设置`）、预测性系统返回键（`KeyBack` / `KeyEscape`）、手机横屏自适应 3–4 列海报网格以及顶栏一键隐私模糊与应用锁入口。
- **折叠屏与平板布局**：当满足 `width >= 600 dp`、`height >= 480 dp` 且 `width / height >= 0.82`（或 Jetpack Window 报告垂直半展开 `FoldingFeature`）时，自动切换为左侧导航栏 + 左右双栏主从视图。
- **动态取色**：在 Android 12+ 自动采用系统 Material You 动态调色板（`DynamicPalette`），低版本回退至 Momo 桃红 Material 3 令牌（浅色 `#FCF8F8`/`#A2385A`，深色 `#161213`/`#FFB0C5`）。

## Kotlin 原生桥接模块（`internal/androidhost`）

`internal/androidhost` 通过 MyGo Kotlin 原生模块将 Android 平台能力桥接至 Go：

- `Info()` 与 `DynamicPalette()`：设备信息与 Android 12+ Material You 动态色彩。
- `Decoders()`：通过 `MediaCodecList` 枚举 `video/av01`（AV1）、`video/hevc` 与 `video/avc` 的硬解/软解及 10-bit 能力。
- `WatchPosture()`：监听 Jetpack Window `FoldingFeature` 折叠铰链状态。
- `MasterKey()`：通过 Android Keystore（`AES/GCM/NoPadding`）封装 32 字节主密钥。
- `AuthenticateDevice()`：集成 Android `BiometricPrompt` / 系统凭据解锁，并支持应用切入后台自动锁定（`OnHide`）。
- `ExoPlayerView`（`native.View`）：将 AndroidX Media3 ExoPlayer（`PlayerView`）直接嵌入 `ui.NativeView`，通过本地回环双向 TLS 1.3 Range/转码票据（`/stream/{ticketID}`）或本地离线文件播放。

## 多节点同步、远程 PC 操作与离线缓存

- 支持通过 `momo://pair` 二维码链接、手动 `host:port` + 6 位配对码（局域网、EasyTier、Tailscale）或局域网 UDP 发现连接多台 PC。
- 支持按需拉取并缓存远程封面（`Node.CoverOrRemoteCachePath`）；遵循对称 P0-1 授权，需在 PC 与 Android 节点卡片上均显式开启「同步用户数据」开关后才拉取或即时回推收藏/评分与分版本观看进度（`POST /peer/v1/userdata/push`）；作品详情的播放来源严格按当前选中版本过滤；Android 切入后台（`OnHide`）时自动落盘进度并暂停播放；并支持受 `can_edit`/`can_backup`/`can_av1` 严格门控的远程 PC 任务触发（`POST /peer/v1/manage/trigger`）。
- 支持可选的 SHA-256 校验离线下载（`Node.SaveWorkOffline`）以及一键清理封面与离线媒体缓存（`Node.ClearMobileCache`）。
