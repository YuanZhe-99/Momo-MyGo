# 第三方代码与依赖

Momo MyGo 采用 AGPL-3.0-only 许可，与沿用其平台与界面模式的 Kyokai 一致。每个引入的组件均在引入它的同一次变更中记录于本文件及其义务表，并在 `THIRD_PARTY_NOTICES.md` 中同步列出。

## 已使用

| 组件 | 许可证 | 用途 | 义务 |
|---|---|---|---|
| MyGo（`v1.0.0-beta.14`） | MIT | 应用框架、原生 UI、多语言与构建工具 | 保留版权与许可声明 |
| `modernc.org/sqlite`（`v1.64.0`） | BSD-3-Clause | 纯 Go SQLite + FTS5 存储（`CGO_ENABLED=0`） | 保留版权、条款与免责声明，不得背书宣传 |
| Lucide icons | ISC | `design/` 与 `internal/gui` 中的线性图标 | 保留版权与许可声明 |
| `androidx.media3`（`1.5.1`） | Apache-2.0 | Android Media3 / ExoPlayer 原生视频播放与音字幕轨切换（`internal/androidhost`） | 保留许可、版权与 NOTICE 声明 |
| `androidx.window`（`1.4.0`） | Apache-2.0 | Android 折叠屏铰链姿态检测（`internal/androidhost`） | 保留许可、版权与 NOTICE 声明 |
| `com.journeyapps:zxing-android-embedded`（`4.3.0`） | Apache-2.0 | 无 Google Play 服务依赖的 Android 相机二维码扫码配对界面 | 保留许可、版权与 NOTICE 声明 |
| `com.google.zxing:core`（`3.5.3`） | Apache-2.0 | `zxing-android-embedded` 使用的二维码解码核心库 | 保留许可、版权与 NOTICE 声明 |

## 参考项目与后续工作流边界

| 项目 | 可复用范围 | 许可证 |
|---|---|---|
| Kyokai | Go/MyGo 外壳模式、托盘、自动更新、权限与移动适配 | AGPL-3.0-only（同作者）；排除 Rust `kyokai-core` 与提权辅助程序 |
| MyAnime | 仅参考 Dart 行为逻辑 | GPL v3 许可文本 |
| MyVidComp（计划写作 `MyVideoComp`） | 仅参考行为逻辑（原生 Go 净室实现，不复制 Rust 源码） | 归档 README 声明打包产物为 GPL，未发现独立 LICENSE 文件 |
| Peach | 仅参考来源路由与数据格式 | AGPL-3.0-or-later |
| amane | 仅参考厂商路由表 | GPL v3 许可文本 |
| Jellyfin | 仅参考公开 API | GPL v2 许可文本 |
| FFmpeg、编码器与 VMAF | 媒体分析、转码与质量评估（工作流 02、07、09） | 取决于最终选用的构建 |
