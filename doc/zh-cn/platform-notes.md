# 平台实现说明

Momo MyGo 支持 **Windows**、**macOS**、**Linux**、**无界面 Linux / NAS / Docker** 与 **Android**。本文档客观说明各平台在文件原子安全、凭据存储、原生视频播放、硬件媒体加速、后台生命周期与安装打包上的系统集成机制，并汇总自动化验证覆盖范围与当前已知限制。

## 各平台机制概览

| 平台 | 支持架构 | 原子文件安全与实例锁 | 凭据存储与登录自启 | 视频播放与硬件加速 | 发行安装包 |
|---|---|---|---|---|---|
| **Windows** | x64、ARM64 | Win32 `MoveFileExW`（禁止覆盖）、`LockFileEx` 实例锁、NTFS 大小写 / UNC 根目录保护 | Windows 凭据管理器；`HKCU\...\Run`（`CREATE_NO_WINDOW`） | MyGo `ui/video`（`Media Foundation`）、Win32 屏幕常亮请求、可选 `ffmpeg`（`NVENC`/`QSV`/`AMF`/`SVT-AV1`） | 当前用户 NSIS `.exe` 安装包与便携 `.zip` |
| **macOS** | Apple silicon (`arm64`)、Intel (`x64`) | `renameatx_np(..., RENAME_EXCL)`、`flock` 实例锁、APFS NFC/NFD 与符号链接前缀保护 | macOS 钥匙串；`~/Library/LaunchAgents/io.momomygo.momo.plist` | MyGo `ui/video`（`AVFoundation`）、VideoToolbox H.264/HEVC 实时转码、可选 `ffmpeg`（`SVT-AV1`、`libvmaf`） | 签名 `.app` 应用包与 `.dmg` 磁盘映像（macOS 14+） |
| **Linux** | x64、ARM64 | `renameat2(..., RENAME_NOREPLACE)`、`flock` 实例锁、挂载点与 `.momo-root-id` 保护 | Secret Service 钥匙串（缺失时回退仅内存）；`~/.config/autostart/momo-mygo.desktop` | MyGo `ui/video`（`GStreamer`）、可选 `ffmpeg`（`NVENC`/`QSV`/`AMF`/`SVT-AV1`、`libvmaf`） | `.deb` 软件包与免 root `.tar.gz`（`install.sh`） |
| **无界面 / Docker** | x64、ARM64 | `renameat2(..., RENAME_NOREPLACE)`、`flock` 数据目录锁 | `MOMO_API_TOKEN` 内存态 Bearer 鉴权，无钥匙串时站点凭据仅驻留内存 | 源节点 HTTP `206` Range、`ffmpeg` 直接串流与实时转码、本机 / 协同节点 AV1 | `momo --headless`（`CGO_ENABLED=0`）与非特权 `Dockerfile`（`debian:bookworm-slim`、FFmpeg、Chromium 及其沙箱） |
| **Android** | ARM64（Android 8.0+） | 应用沙盒原子写入、SAF 校验导出**归档副本** | Android Keystore（`AES/GCM/NoPadding`）+ `BiometricPrompt` | AndroidX Media3 / ExoPlayer（`1.11.2`）、`MediaCodec` AV1/HEVC/H.264 探测、`FLAG_KEEP_SCREEN_ON` | 统一 16 KB 页对齐 `.apk` 与 `.aab`（含 `libmygoapp.so`、`libaria2c.so` 与 `libeasytier_ffi.so`） |

## Windows

- **桌面窗口与生命周期**：全程以普通用户态运行，无需管理员权限；采用无边框 Windows 11 Mica 材质外壳（`VibrancyMica`）、自绘窗口控制按钮、系统托盘驻留、单实例深链接转发（`momo://pair`）以及无控制台弹窗的注册表登录自启动（`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`）。
- **NTFS 与网络共享安全**：`safefs.LinkOrMoveNoOverwrite` 直接调用不带覆盖标志的 `MoveFileExW`，任何目标已存在的情况均原子失败而绝不静默覆盖；NTFS 仅大小写改名通过同目录两跳临时名完成，`PathWithinRoot` 统一兼容盘符大小写、正反斜杠与 UNC / SMB 共享路径，并严格拦截重解析点逃逸与 Windows 保留设备名。
- **播放与可选组件**。内置播放器基于 `Media Foundation`，仅在可见视频处于活跃播放状态时请求 Windows 屏幕常亮锁。桌面端托管 `aria2`（`1.37.0-motrix.30`）与 FFmpeg `9.1` 均可按需下载并校验至 `<dataDir>/bin`，无需管理员权限。`ffmpegbin` 还会实时读取最新 `HKCU`/`HKLM` 注册表 `Path` 与 WinGet/Scoop/Chocolatey 目录，手动安装 FFmpeg 后点击**重新检测**即可立即识别。AV1 编码器探测在 Windows 下隐藏 FFmpeg 子进程窗口（`CREATE_NO_WINDOW`），并发执行 `256x256` 合成帧测试编码、硬件原生 `nv12` 8-bit 回退，并显式传入 `av1_nvenc`（`-rc vbr -cq`）与 `av1_amf`（`-rc cqp -qp_i -qp_p`）参数。

## macOS

- **无人值守启动**。`--headless` 节点访问钥匙串前，`momo.PrepareHeadlessSecrets` 通过 `SecKeychainSetUserInteractionAllowed` 关闭当前进程的钥匙串提示。如果系统不再提供这一旧版 Security 框架接口或调用失败，进程不会连接系统凭据库。需要人工确认的条目须先在交互会话中授权才能使用。图形界面启动时仍可正常显示钥匙串提示。
- **窗口集成与系统体验**：支持运行 macOS 14.0+ 的 Apple silicon（`arm64`）与 Intel（`x64`）机型，具备原生侧边栏毛玻璃（`VibrancySidebar`）、与红绿灯按钮中线对齐的顶栏及对称 `8 pt` 浮动面板边距、Retina 纯黑模板菜单栏图标（`36×36`）、关闭窗口留驻菜单栏时可选隐藏程序坞图标（`ActivationPolicyAccessory`），以及经 `plutil` 校验的 `LaunchAgents` 登录自启动。
- **APFS 与符号链接边界保护**：使用 `renameatx_np(..., RENAME_EXCL)` 实现内核级零覆盖原子重命名，无抖动对齐 APFS 的 Unicode NFC/NFD 编码与大小写不敏感路径，并在根目录与目标路径两侧同步解析已存在的父级符号链接前缀（如 `/var` → `/private/var` 与 `/Volumes/*`）。
- **代码签名与媒体硬件**：发行版 `.app` 与 `.dmg` 使用 Apple Development 证书签名（通过 `codesign --verify --deep --strict`），确保升级后保留钥匙串与局域网访问授权；由于未提交 Apple 公证，通过浏览器下载首次打开时需执行一次 `xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"`。FFmpeg 硬件探测将用于实时转码的 VideoToolbox H.264/HEVC 编码与用于永久压缩的 AV1 编码器（`libsvtav1`）严格区分，并按芯片代际如实报告 AV1 硬解能力。

## Linux 与无界面部署

- **桌面依赖**：Linux 桌面安装包需要 GTK 4.14 或更高版本。托盘通过 D-Bus 使用 StatusNotifier，原生播放器使用 GStreamer。打包设置 `linux.webview: false` 让 WebKitGTK 6.0 保持按需可选。
- **文件系统与无界面同构性**：使用 `renameat2(..., RENAME_NOREPLACE)` 实现无竞态原子移动，并在每次扫描与同步前通过 `.momo-root-id` 标记与 `CheckRootHealth` 识别未挂载或空挂载的 SMB/NFS 目录。运行 `momo --headless`（无论直接部署在服务器 / NAS 上还是通过 `UID 10001` 非特权 `Dockerfile` 容器运行）均执行同一套纯 Go（`CGO_ENABLED=0`）核心、三库存储、下载服务与固定指纹双向 TLS 1.3 `/peer/v1` 服务；在缺少桌面 Secret Service 钥匙串的服务器上，`SecretStore.IsAvailable()` 自动回退为内存态凭据并在设置中如实提示。

## Android

- **自适应界面与生命周期**：Android 8.0+ ARM64 手机端采用底部导航岛，大屏采用侧边导航栏与双栏布局（`androidx.window` `FoldingFeature`），并在 Android 12+ 上支持动态取色。`androidhost.RegisterNetworkBridge` 接入 `MyGoIdentityProvider`、`EasyTier MyGo` App 组网助手的 `BridgeService` 与 `ConnectivityManager` 链路快照。退入后台时将播放进度加入本地写入队列、暂停播放，并按设置自动上锁；活跃传输通过传输租约独立持有网络资源，后台保活时长遵循 Android 系统限制。
- **Media3 播放、手势与防息屏**。内嵌 AndroidX Media3 / ExoPlayer（`1.11.2`），通过本机票据代理播放远端双向 TLS 1.3 Range 流与实时转码流。`mygo_network_security.xml` 仅允许回环地址（`localhost` / `127.0.0.1` / `::1`）使用明文。播放器支持应用内多音轨与字幕轨切换、按视频比例自动旋转与挖孔屏全屏延展、横向拖动预览跳转、可选左半屏窗口亮度与右半屏播放器音量上下滑动手势，以及活跃播放期间的 `FLAG_KEEP_SCREEN_ON` 屏幕常亮。
- **16 KB 页对齐统一发行包**：`packaging/android/build.sh` 与 `verify.py` 构建并严格校验单一统一的 ARM64 发行包，内置 `libmygoapp.so`、`libaria2c.so`（`aria2 1.37.0`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`，与 `EasyTier MyGo` App 组网助手协同提供免 VPN 槽位的进程内内置 EasyTier 组网）并附带对应 `-sources.tar` 开源源码包，全面满足 Android 15+ 的 16 KB ELF 段对齐与 `zipalign -P 16` 要求，并通过 `aapt2 dump xmltree` 校验合并后的 `AndroidManifest.xml` `<provider android:authorities="com.yuanzhe.momomygo.mygo.netid">` 与 `<queries>` 清单条目。

## 自动化验证覆盖范围

持续集成工作流（`.github/workflows/ci.yml`）在 `main` 代码推送、Pull Request 与手动触发时覆盖 Linux（`x64`、`ARM64`）、macOS（`arm64`，含 `arm64` + `amd64` 双架构 `.dmg`/`.app` 打包校验）、Windows（`x64`、`ARM64`）与 Android（`arm64-v8a` 统一发行包）：

- **静态、工作流与桥接门禁**：`.github/scripts` Python 单元测试、经 SHA-256 校验的 `actionlint 1.7.12`、`go mod tidy -diff`、`go mod verify`、`gofmt`、跨系统 `go vet`、`go tool mygo vet .`、四语种 ARB 目录完整性检查（`go tool mygo i18n check -generated`）、`go run ./tools/checkdocs`、`./tools/check-androidbridge.ps1`、跨系统 `govulncheck v1.11.0` 漏洞扫描与 `gitleaks` 密钥扫描。
- **核心业务、同步、在线与界面套件**：默认、`CGO_ENABLED=0` 与并行 Linux/macOS `-race` 竞态测试套件覆盖双节点固定指纹双向 TLS 1.3 配对、全局索引与对称文件同步、异常熔断保护、旧版三库结构平滑升级与中断回退、按库下载授权与 `aria2` 暂存入库、Peach / Jellyfin 只读迁移、合成站点响应下的在线来源隔离 / 取消 / 分页游标 / 目标校验，以及基于 `ui.NewTester` 的多语言桌面、窄窗、手机、折叠屏与平板导航测试（覆盖多层在线片单、从资源复核返回第二页原滚动位置、取消选中影片收藏以及从历史起播一步返回）。
- **真实媒体引擎、打包与 Darwin 辅助验证**：在 `MyGo-MediaCore` 中调用真实 `ffmpeg`/`ffprobe` 实测直接播放、直接串流、实时转码及 `libsvtav1` + VMAF/SSIM 永久编码流水线；在 macOS 上挂载验证 `.dmg`、`codesign --strict` 签名与 `lipo` 架构；在 Android 上通过 `packaging/android/verify.py`、`aapt2` 清单检查、`zipalign` 与 `apksigner` 校验统一包产物。此外，`.github/workflows/macos-under-linux.yml` 提供免 Apple SDK 的 Linux 宿主 `CGO_ENABLED=0` Darwin（`arm64` / `amd64`）`./cmd/momo` Mach-O 架构辅助校验，自动跟随 `owngoal-dev/xcodebuild-linux-action-arm64` 已发布的最高稳定版 `vX.Y.Z`（与原生 macOS 测试及发布签名严格隔离，详见 [security-and-packaging.md](security-and-packaging.md)）。

## 已知限制

- **在线来源**：Windows 使用 WebView2，macOS 使用 WKWebView，Linux 使用 WebKitGTK 6.0，Android 使用系统 WebView，各自保留原生用户代理。隔离视图支持渲染文档、人工验证和[网站播放](webmedia.md)。站点登录和验证需要隔离视图。若视图无法打开，应用会提示该功能不可用。
  - 无界面节点的 Fetch 使用已安装的 Chromium、Chrome 或 Edge，保留浏览器沙箱，通过专用管道控制浏览器，每次使用临时配置。Linux 上的可执行文件须位于 `PATH` 中。每个渲染器最多同时处理两个请求，25 秒的超时时间包含排队等待时间。浏览器连接到通过校验的公网 IP 地址，只允许同源 GET 请求，依赖跨站脚本或表单提交的页面可能显示不完整。无界面节点无法显示交互式登录窗口。
  - Windows ARM64 上的无界面 Chrome 实测覆盖 HTML、合成 JSON 和图片文档、取消操作及临时配置清理。Linux ARM64 竞态测试使用模拟数据，Linux 和 macOS 上的无界面浏览器仍待实测。
  - Windows ARM64 上的 WebView2 测试使用系统凭据存储，在三个独立进程中依次保存、恢复和清除登录状态。合成站点响应还覆盖 JSON 和 WebP 图片读取。
  - 桌面验证窗口允许正常截屏和录屏。Momo MyGo 沿用 Windows 的默认窗口捕获策略及 macOS 的默认窗口共享策略。Wayland 上的窗口位置由窗口管理器决定。仅共享单个窗口时，可能看不到独立的验证窗口。
  - Linux 按需加载 `libwebkitgtk-6.0.so.4`（Debian 与 Ubuntu 的包名为 `libwebkitgtk-6.0-4`）。请按媒体格式安装相应的 GStreamer 解码器。ARM64 已验证有无 WebKitGTK 两种环境下的启动、独立存储、实网列表和详情，以及合成 WebM 的播放。
  - Android 需要 AndroidX WebKit 的 `MULTI_PROFILE` 和 `DELETE_BROWSING_DATA` 能力，保存和更新站点 Cookie 还需支持 `GET_COOKIE_INFO` 且成功读取 Cookie。图片快照使用独立配置，不载入已保存的 Cookie，并阻止子资源加载。桥接支持在验证视图内读取元数据时，Fetch 可以沿用原会话，无需导出 Cookie。每个视图使用全新的配置。关闭、锁定和切到后台时销毁视图，异步清除 Cookie、缓存和站点存储。Chromium 可能将配置保留在磁盘上，直到下次进程初始化浏览器。Android 16 ARM64 模拟器验证覆盖 Cookie 与存储隔离、动态文档、控件布局和清理。设备解码能力、厂商 WebView 及折叠屏切换仍需真机验证。
  - ARM64 上的 WebView2、WebKitGTK 和 Android 桥接均已读取两个站点的列表并播放合成 WebM 短片。桌面端由宿主计时，限制隐藏网页等待动态元素的时间。Windows ARM64 验证覆盖两站实网分类目录、跳转到来源账号页，以及合成 Fetch 任务通过原生操作栏从另一主机返回并将结果写回原作品。真实登录和条目匹配仍取决于站点。第三方网站实际音视频和 WKWebView 运行情况需要另行验证。
- **桌面内置播放器的音轨与字幕**。MyGo `ui/video`（`v1.0.0-beta.20`）在桌面端尚未提供音轨与字幕轨切换接口。桌面端可在应用内切换版本与转码画质，也可将多轨道影片交给 MPV、VLC 等外部播放器播放。Android 端通过 Media3 支持应用内音轨与字幕轨切换。
- **Windows ARM64 播放停顿**。对端在 MP4 传输中停止发送数据时，Media Foundation 可能仍报告正在播放，位置却不再推进，也没有报错。可见播放器会独立于缓冲信号检查播放进度。使用合成视频和绑定证书的回环端点时，原生播放器在首帧前断流和播放中途断流后均能恢复。实体局域网表现还取决于实际路径和源设备。
- **Windows ARM64 串流结束状态**：在 Media Foundation 上，MyGo 的 `ui/video.TestStreamEnds` 使用分片 MP4 的 HLS 短片，定位或重播后可能因收不到播放结束状态而超时。[在线中继](webmedia.md)支持 MPEG-TS 格式的 HLS 分段。在传输不中断的本机测试中，合成 MP4 和经中继播放的 MPEG-TS 短片均能正常结束。
- **Windows 首帧缩略图读取偏移**：在 Windows Media Foundation（`IMFSourceReader`）下，带 MPEG-4 编辑列表的 H.264 视频通过 `ui/video.NewReader` 读取首帧时可能受 B 帧重排影响返回后续帧；Momo MyGo 不依赖该接口做精确首帧校验。
- **桌面与无界面主机的外部 `ffmpeg` / `ffprobe` 依赖**：桌面安装包不内置 FFmpeg 二进制（官方 `Dockerfile` 已包含 Debian `ffmpeg`）。桌面端在 **AV1 优化**页会自动检测缺失状态并提供一键下载校验安装至 `<dataDir>/bin`（GPL-3.0 FFmpeg `9.1`）、手动选择自定义路径，或自动探测 `PATH`、Windows 最新注册表 `Path` / WinGet / Scoop / Chocolatey 与 macOS/Linux Homebrew 目录；硬件 AV1 编码器（`av1_nvenc`、`av1_qsv`、`av1_amf`）仍需主机具备对应显卡驱动并通过实时合成编码探测后方可启用（Windows NVENC/AMF 探测参数与并发检测已通过模拟 FFmpeg 单元测试验证，实体 NVIDIA/AMD 独立显卡硬件有待对应设备实测）。
- **桌面系统公证与 Authenticode 签名**：macOS 发行包使用 Apple Development 证书签名而未经 Apple 公证（浏览器下载后需执行一次 `xattr -dr com.apple.quarantine`），Windows 安装包未附加 Authenticode 证书签名（首次运行会显示常规 SmartScreen 提示）。
