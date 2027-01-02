# 第三方代码与开源依赖

Momo MyGo 采用 **AGPL-3.0-only** 许可证（`LICENSE`）。本文件记录所有直接依赖、内置传输引擎以及内嵌图标与插图资源的许可证和分发合规义务；随各平台发行包分发的开源声明汇总在仓库根目录的 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md) 中。

## 直接依赖与内置组件

| 组件 | 许可证 | 用途 | 合规义务 |
|---|---|---|---|
| `github.com/YuanZhe-99/MyGo-MediaCore` (`v0.7.2`) | AGPL-3.0-only | 共享节点核心、三库存储、统一三通道双向 TLS 节点网络（含 Android 进程内 `libeasytier_ffi.so` 驱动）、同步、网站会话、下载引擎、串流、FFmpeg 管理、AV1 优化器与 Android 原生桥接层 | 保留版权与许可证声明，并按 AGPL-3.0-only 提供对应源码 |
| `github.com/YuanZhe-99/MyGo-Network` (`v0.4.0`) | MIT | 共享 4×4 `NodeID` 共识、生命周期感知 `bridge.Manager`、统一三通道 `peerdisc` 与 `_mygo._tcp.local.` `landisc` 发现、动态 TCP 端口分配、防重复组网仲裁、`netaddr` 网卡/域名过滤与按需 `easytier-core` 下载器 | 保留版权声明与 MIT 许可文本 |
| `github.com/YuanZhe-99/MyGo-UI` (`v0.3.1`) | MIT | 共享无边框桌面外壳、响应式信号、居中表单、首次引导原语、托盘辅助与移动端导航组件 | 保留版权声明与 MIT 许可文本 |
| `EasyTier`（`v2.7.2`：Android `libeasytier_ffi.so` / 桌面 `easytier-core`） | LGPL-3.0-only | Android 统一发行包内置 `libeasytier_ffi.so` 实现进程内非 VPN 组网；桌面端加入内置 EasyTier 网络时按需下载校验独立 `--no-tun` 核心 | 随 Android `-sources.tar` 一并分发对应的 EasyTier `v2.7.2` 源码包、构建脚本与 LGPL-3.0-only 许可声明；保留 LGPL-3.0-only 声明 |
| `github.com/egoist/mygo` (`v1.0.0-beta.20`) | MIT | 跨平台原生应用框架、UI 组件库、视频播放器、多语言生成器、自动更新器与构建工具 | 保留版权声明与 MIT 许可文本 |
| `github.com/ebitengine/purego` (`v0.11.3`) | Apache-2.0 | 允许 macOS 无界面进程调用 Security 框架，构建时无需 C 编译器 | 随附 Apache 许可证并保留相关版权声明 |
| `modernc.org/sqlite` (`v1.64.0`) | BSD-3-Clause | 纯 Go SQLite + FTS5 数据库引擎（`CGO_ENABLED=0`） | 保留版权声明、许可条款与免责声明 |
| `golang.org/x/net` (`v0.65.0`) | BSD-3-Clause | HTML 解析和独立站点 Cookie 存储的公共后缀检查 | 保留版权声明、许可条款与免责声明 |
| `golang.org/x/image` (`v0.49.0`)、`golang.org/x/text` (`v0.45.0`)、`golang.org/x/sys` (`v0.51.0`)、`github.com/ulikunitz/xz` (`v0.5.18`) | BSD-3-Clause | WebP 图像解码（`internal/momo/gui/app.go`）、Unicode 文本归一化、系统底层调用及 Linux 托管 FFmpeg `.tar.xz` 解压 | 保留版权声明、许可条款与免责声明 |
| `aria2` (`1.37.0` / `1.37.0-motrix.30`) | GPL-2.0-or-later（含 OpenSSL 例外条款） | Android 统一发行包内置 `libaria2c.so`，桌面端按用户请求下载 Motrix 构建版本 | 随 Android 发行版一并分发对应的引擎源码包（`-sources.tar`）、构建脚本及 GPL / OpenSSL 例外声明 |
| OpenSSL (`3.5.10`) 与 zlib (`1.3.1`) | Apache-2.0 / zlib | 链接至 Android 统一发行包内置 `libaria2c.so` 可执行文件中 | 在 Android `-sources.tar` 源码包中包含其许可证声明与对应源码 |
| `androidx.media3` (`1.11.2`) 与 `androidx.window` (`1.5.1` / `1.4.0`) | Apache-2.0 | Android Media3 / ExoPlayer 视频播放、轨道切换、折叠屏铰链姿态检测（`MyGo-MediaCore/androidhost` 中的 `1.5.1`）与窗口度量（`MyGo-UI/mobile/androidstyle` 中的 `1.4.0`） | 保留版权声明、Apache-2.0 许可证与 NOTICE |
| `androidx.webkit:webkit` (`1.18.0`) | Apache-2.0 | 独立 WebView 配置、文档渲染和网站播放（`MyGo-MediaCore/androidhost`） | 保留版权声明、Apache-2.0 许可证及适用的声明文件 |
| [Chromium](https://chromium.googlesource.com/chromium/src/+/main/LICENSE) | BSD-3-Clause 及各组件的许可证 | 无界面节点以独立浏览器进程访问网站。Docker 镜像安装 Debian 的 `chromium` 和 `chromium-sandbox` 软件包。 | 保留软件包版权文件与组件声明，按要求提供对应源码。另行安装的 Chrome 和 Edge 遵循各自厂商的许可条款。 |
| `com.journeyapps:zxing-android-embedded` (`4.3.0`) 与 `com.google.zxing:core` (`3.6.0`) | Apache-2.0 | 不依赖 Google Play 服务的 Android 离线相机二维码配对扫描 | 保留版权声明、Apache-2.0 许可证与 NOTICE |
| Lucide 图标集 | ISC | `internal/momo/gui` 中使用的矢量线性图标 | 保留版权声明与 ISC 许可文本 |
| Kyokai 与 Nextcloud MyGo 首次引导几何辅助 | AGPL-3.0-only | `internal/momo/gui/tourart.go` 中的 3D 电脑与设备投影几何辅助代码（同作者） | 按 AGPL-3.0-only 保留许可证与版权声明 |
| Simple Icons（Apple、Linux Tux）与 Wikimedia Commons（Windows 四窗格标志） | CC0 1.0 / 公有领域 | 首次启动引导插图中的操作系统标识（`internal/momo/gui/tourart.go`） | 各商标归原权利人所有，仅作平台指称性标识；如权利人提出要求将及时移除 |

补充说明：双叶弧线桃纹品牌图标（`packaging/icon.png`、`packaging/android/foreground.png`、托盘模板与 `artPeachMark`）为本项目原创美术资源。桌面与无界面节点在运行时按优先级从自定义路径、`<dataDir>/bin`、`PATH` 与系统包管理器目录自动发现 `ffmpeg` 与 `ffprobe`（可选 `Dockerfile` 通过 Debian 官方源安装）；在桌面端 **AV1 优化**页中用户明确点击安装时，可从 `BtbN/FFmpeg-Builds`（Windows/Linux）或 Martin Riedl（macOS）下载经 SHA-256 校验的 GPL-3.0 FFmpeg `9.1` 归档至 `<dataDir>/bin`。桌面与 Android 应用安装包本身不捆绑 FFmpeg 二进制文件。

## 仅作参考的外部项目边界

| 项目 | 参考范围 | 上游许可证 |
|---|---|---|
| Kyokai 与 Nextcloud MyGo | Go/MyGo 窗口外壳模式、托盘模板、发布签名流程及 `tourart.go` 几何辅助 | AGPL-3.0-only（同作者；不含 Rust `kyokai-core` 与系统特权助手） |
| MyAnime | 多源字段合并、播放进度水位规则与折叠屏分栏断点行为参考（未复制任何 Dart 代码） | GPL-3.0 |
| MyVidComp | 感知画质门槛与试编码流程参考（以纯 Go 洁净室重写，未复制任何 Rust 代码） | GPL（已归档仓库） |
| Peach | 元数据规范化、审核、NFO 标签与只读 SQLite / TOML 迁移参考 | AGPL-3.0-or-later |
| [amane](https://github.com/sqzw-x/amane) | 单独参考类型路由、字段优先级、站点访问、缓存与 NFO 规则，未打包其代码或运行环境 | GPL-3.0 |
| Jellyfin | 只读 REST 接口协议契约参考（未复制任何 C# 代码） | GPL-2.0 |
