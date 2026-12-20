# 函数索引

每个 Go 包占一行，列出职责与优先阅读的声明。各声明均在文档注释中包含函数说明层（首句说明用途；非平凡声明补充输入、返回、副作用与注意事项）。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 统一 PC 节点入口（桌面图形界面与 `--headless` 无窗口模式）、启动时 `SecretStore.IsAvailable()` 门控、`OnLocaleChanged` 与脱敏回滚错误日志 | `main` |
| `internal/momo` | 注册宿主并将导入处理器接入共享服务的鉴权路由 | `NewServer`, `ApplyMigration` |
| `internal/momo/avidentity` | 注册历史 ID 前缀并解析番号、分段、发行特征和时间轴标记 | `init`, `ParseCode`, `ExtractCutProfile` |
| `internal/momo/providers` | 注册八类来源、站点策略、凭据别名和探测器 | `defaultProviders`, `register`, `probeSite` |
| `internal/momo/gui` | 原生 MyGo 1.0 桌面外壳（v0.2 令牌、对齐 Kyokai 的 3D `tourart.go`、WebP/GIF 解码、纯图标播放器 HUD、Retina 托盘模板）与 Material 3 Expressive Android 客户端（基于 `MyGo-UI/mobile` 适配手机/折叠屏/平板）、首次引导、媒体库、探索、详情、历史、命令面板、二维码配对、前台同步、播放手势与屏幕常亮、管理视图、设置与应用锁 | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `App.syncMobileLibrary`, `App.mobilePlayerPointer`, `App.setPlaybackAwake`, `App.watchPlaybackDisplay`, `ApplyTheme`, `App.NewTray`, `drawSetupArt` |
| `internal/momo/migrate` | 只读单 `Peach Data` 文件夹导入器（`DiscoverPeach`、白名单 `config.toml`、WAL 安全快照、`0–100`→`1–5` 评分、`leave_ratio` 进度、实体/分类/片单、`generated/` 图片与 `.img` 头像、3×3 缩略图中心裁切）与 Jellyfin REST 连接器（用户名→UUID、分页、主封面），严格限定 `TargetLibraryID` 磁盘在线匹配、结构化 `ReasonCode` 与进度回调 | `DiscoverPeach`, `ReadPeachSQLite`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/version` | 产品版本号 | `Version`, `Older` |
| `locales` | 四语 ARB 目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与生成访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 文档镜像检查工具 | `main` |

`avidentity/testnfo`、`avidentity/testorganize` 和 `avidentity/testscanner` 在安装宿主解析器后验证通用公开接口。

## 共享依赖

媒体库从 `App.mobileLibraryToolbar`、`App.mobileLibraryFilters`、`App.libraryOrderMenu` 和 `Node.QueryLibrary` 开始阅读。两种视图共用同一套排序偏好。Android 使用 `Node.LibraryFacets` 加载当前设备和媒体库范围内的筛选项。

[下载中心](../downloads.md)从 `App.StartDownloads`、`App.downloadsPage`、`App.mobileDownloads`、`App.downloadPanel`、`App.changeDownloadGrant` 和 `App.openDownload` 开始阅读。宿主用 `mediagui.DownloadPanel.Transfers` 显示队列，用 `DownloadPanel.Preferences` 显示设备设置。`forms.CenteredColumn` 在桌面各窗格中限制内容宽度并居中。

[Android 打包](../development.md)由 `packaging/android/build.sh` 选择渠道，`sources.sh` 收集引擎对应源码，`verify.py` 按渠道和构建输入检查原生文件。`test_verify.py` 覆盖输入过期和两种渠道错配。

节点、存储、媒体与 Android 接口位于 `github.com/YuanZhe-99/MyGo-MediaCore`，参见[公开包索引](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/zh-cn/functions/INDEX.md)。`github.com/YuanZhe-99/MyGo-UI` 提供 `chrome`、`reactive`、`theme` 和 `mobile`。
