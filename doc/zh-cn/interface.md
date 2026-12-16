# 界面实现

Momo MyGo 桌面界面（`internal/gui`）使用原生 MyGo 1.0（`github.com/egoist/mygo/ui`）实现，遵循 `design/` 已确认的设计稿以及 Kyokai、Nextcloud MyGo 共享的窗口外壳规范。

## 外壳与已确认决策

- **无系统标题栏：** 使用 `mygo.TitleBarHiddenInset`，Windows 11 采用 `VibrancyMica`，macOS 采用 `VibrancySidebar`，Windows/Linux 自绘窗口按钮，悬浮主窗格圆角在 Windows/Linux 为 4 pt、macOS 为 14 pt。
- **强调色：** 默认跟随系统强调色，并在设置中提供 **Momo 桃红**（浅色 `#E2466D` / 深色 `#F0627E`）选项。
- **三种导航布局：** 完整侧边栏（直接展示主导航与全部 6 个 `管理` 入口：待审核、整理、来源、导入、备份、AV1 优化，以及节点与底栏）、窄图标栏和顶部标签栏。
- **播放器位置：** 默认在主窗格内打开，支持一键弹出为独立窗口，并可在设置 › 通用中修改默认位置。
- **隐私与措辞：** 一键隐私模糊立即隐藏片名与封面；主界面不暴露原始 `MediaID`、`FileID`、`NodeID`、哈希或内部数据库路径（技术信息收纳于设置 › 隐私与诊断）。

## 多语言

全部界面字符串保存在 `locales/` 的 ARB 目录中（`en`、`zh-Hans`、`zh-Hant`、`ja`）。通过 `go tool mygo generate` 生成 `locales/catalog_gen.go`，并由 `go tool mygo i18n check -generated` 校验四种语言完全齐平。
