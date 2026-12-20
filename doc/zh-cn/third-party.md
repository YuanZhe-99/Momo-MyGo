# 第三方代码与依赖

Android full 包含独立的 aria2 1.37.0 可执行程序（GPL-2.0-or-later，OpenSSL 例外见各源文件），使用 OpenSSL 3.5.10（Apache-2.0）和 zlib 1.3.1（zlib）构建。分发此版本时随附匹配的源码包、脚本和声明。商店渠道排除该程序。桌面安装器按需下载 Motrix 构建 `1.37.0-motrix.28`。[许可声明](../../THIRD_PARTY_NOTICES.md)列出上游链接。

Momo MyGo 采用 AGPL-3.0-only 许可，与沿用其平台与界面模式的 Kyokai 一致。每个引入的组件均在引入它的同一次变更中记录于本文件及其义务表，并在 `THIRD_PARTY_NOTICES.md` 中同步列出。

## 已使用

| 组件 | 许可证 | 用途 | 义务 |
|---|---|---|---|
| MyGo-MediaCore | AGPL-3.0-only | 节点服务、存储、媒体视图及 Android 绑定 | 保留声明，按许可证提供对应源代码 |
| MyGo-UI | MIT | 桌面与移动控件、信号和主题 | 保留版权与许可声明 |
| MyGo（`v1.0.0-beta.14`） | MIT | 应用框架、原生 UI、多语言与构建工具 | 保留版权与许可声明 |
| `modernc.org/sqlite`（`v1.64.0`） | BSD-3-Clause | 纯 Go SQLite + FTS5 存储（`CGO_ENABLED=0`） | 保留版权、条款与免责声明，不得背书宣传 |
| `golang.org/x/image`（`v0.46.0`，提升为直接依赖） | BSD-3-Clause | `internal/momo/gui/app.go` 中的 WebP 图像解码（`golang.org/x/image/webp`） | 保留版权声明、条件与免责声明 |
| Lucide icons（含 `smartphone` / `icArtPhone`） | ISC | `design/` 与 `internal/momo/gui`（含 `internal/momo/gui/tourart.go`）中的线性图标 | 保留版权与许可声明 |
| Kyokai 与 Nextcloud MyGo 引导插图辅助代码 | AGPL-3.0-only | 从 Kyokai（`internal/gui/tourart.go`）与 Nextcloud MyGo（`internal/gui/setupart.go`）移植至 `internal/momo/gui/tourart.go` 的 3D 电脑模型与辅助函数（`boxModel`、`computerModel`、`projectedBox`、`affineParts`、`scaleColor`、`poly`、`draw`、`flow`、`peer`、`chip`、`bob`，同作者） | 按 AGPL-3.0-only 保留许可与声明 |
| Simple Icons — Apple 标识（`icons/apple.svg`） | CC0 1.0 | `internal/momo/gui/tourart.go` 中的 `appleLogo` | Apple 商标；仅作指称性使用（不属于 AGPL-3.0 源码；权利人要求时移除） |
| Simple Icons — Linux Tux 标识（`icons/linux.svg`，`16.36.0`） | CC0 1.0 | `internal/momo/gui/tourart.go` 中的 `linuxLogo` | Linus Torvalds 商标；仅作指称性使用（不属于 AGPL-3.0 源码；权利人要求时移除） |
| Wikimedia Commons — Windows 四格标识（`Windows logo - 2021.svg`） | 公有领域（Public domain） | `internal/momo/gui/tourart.go` 中的 `windowsLogo`（简单几何图形标识） | Microsoft 商标；仅作指称性使用 |
| `androidx.media3`（`1.5.1`） | Apache-2.0 | Android Media3 / ExoPlayer 原生视频播放与音字幕轨切换（`MyGo-MediaCore/androidhost`） | 保留许可、版权与 NOTICE 声明 |
| `androidx.window`（`1.4.0`） | Apache-2.0 | Android 折叠屏铰链姿态检测（`MyGo-MediaCore/androidhost`） | 保留许可、版权与 NOTICE 声明 |
| `com.journeyapps:zxing-android-embedded`（`4.3.0`） | Apache-2.0 | 无 Google Play 服务依赖的 Android 相机二维码扫码配对界面 | 保留许可、版权与 NOTICE 声明 |
| `com.google.zxing:core`（`3.5.3`） | Apache-2.0 | `zxing-android-embedded` 使用的二维码解码核心库 | 保留许可、版权与 NOTICE 声明 |

注：`internal/momo/gui/tourart.go` 中的 `artPeachMark`（及配套应用/托盘图标）使用来自 `design/frame.js` 的项目自有双叶弧形桃纹标识。

## 参考项目与后续工作流边界

| 项目 | 可复用范围 | 许可证 |
|---|---|---|
| Kyokai | Go/MyGo 外壳模式、托盘、自动更新、权限、移动适配与引导插图辅助代码 | AGPL-3.0-only（同作者）；排除 Rust `kyokai-core` 与提权辅助程序 |
| Nextcloud MyGo | Go/MyGo 外壳与引导插图辅助代码 | AGPL-3.0-only（同作者） |
| MyAnime | 仅参考 Dart 行为逻辑 | GPL v3 许可文本 |
| MyVidComp（计划写作 `MyVideoComp`） | 仅参考行为逻辑（原生 Go 净室实现，不复制 Rust 源码） | 归档 README 声明打包产物为 GPL，未发现独立 LICENSE 文件 |
| Peach | 仅参考来源路由与数据格式 | AGPL-3.0-or-later |
| amane | 仅参考厂商路由表 | GPL v3 许可文本 |
| Jellyfin | 仅参考公开 API | GPL v2 许可文本 |
| FFmpeg、编码器与 VMAF | 媒体分析、转码与质量评估（工作流 02、07、09） | 取决于最终选用的构建 |
