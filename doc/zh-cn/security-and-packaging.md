# 安全、隐私、更新与打包发行

Momo MyGo 默认坚持零遥测、本地应用锁、脱敏通知与诊断、纯用户态登录自启动，以及升级前 SQLite 一致性快照与自动回滚保护。

## 隐私保护与应用锁（`internal/privacy`）

- **零遥测**：Momo MyGo 绝不采集使用统计、崩溃影片名或媒体库内容。
- **PIN 应用锁**：`LockState.SetPIN` 使用 100,000 轮加盐 HMAC-SHA256 派生摘要，绝不存储明文 PIN；`VerifyPIN` 使用恒定时间比较（`subtle.ConstantTimeCompare`），连续输错 5 次自动触发 30 秒冷却。
- **屏幕隐私**：`Ctrl+Shift+B` / `Cmd+Shift+B`（或底栏眼睛图标）可一键模糊封面并隐藏标题；`HideHistoryHome` 可在首页隐藏继续观看记录。
- **脱敏通知、界面提示与诊断**：`FormatRedactedNotification`（桌面端开启后通过 `mygo.NewNotification` 发送，含最小化至托盘启动态）、桌面与移动端统一错误格式化 `uiErr` 以及 `Node.WriteDiagnosticsJSON` / `Node.ExportDiagnosticsBundle`（`GET /api/v1/diagnostics`）自动清洗令牌、用户路径、标题与封面信息。

## 访问边界与安全审计

- 未开启远程访问时，本地 HTTP API（`/api/v1/...`）严格仅监听回环地址（`127.0.0.1`），并强制要求内存会话 Bearer 令牌（否则返回 `401 Unauthorized`）。
- 跨节点访问使用证书指纹固定的 Ed25519 双向 TLS 1.3（`internal/peer`），所有远端文件读取均仅按 `FileID` 寻址并经 `ResolveLocalStreamFile` 校验根目录边界，阻断 `..`、URL 编码穿越及符号链接越界访问。

## 自启动、签名更新与安全回滚

- **用户态自启动与系统凭据存储**（`internal/platform`）：在 Windows 生成 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 项、在 Linux 写入 `~/.config/autostart/momo-mygo.desktop`、在 macOS 写入 `~/Library/LaunchAgents/io.momomygo.momo.plist`（已通过 `plutil -lint` 校验），统一携带 `--mygo-opened-at-login` 以单实例静默驻留托盘/菜单栏，全程零提权；`internal/platform/secrets.go` 封装 MyGo 原生系统凭据存储（Keychain / 凭据管理器 / Secret Service），由 `cmd/momo` 注入 `core.Node`（指定 `--profile` 或 `--data-dir` 时独立隔离）以持久化可选 Fetch API Key/Cookie；设置页仅在已挂载系统凭据库时如实显示「已加密」，否则显示「仅内存」。
- **单实例与数据目录锁、签名更新及安全回滚**（`cmd/momo`、`internal/platform`、`internal/gui/update.go`、`internal/updater`）：GUI 启动时先调用 `mygo.App.RequestSingleInstanceLock()`（在 Windows 与 Linux 上将 `momo://` 深链接参数转发至已运行实例），且 GUI 与 `--headless` 模式均在 `core.Open` **之前**获取由操作系统内核托管的 `<dataDir>/momo.instance.lock` 排他锁（`platform.LockDataDir`），彻底杜绝跨模式并发读写同一组 SQLite 数据库或抢占节点端口。启动时若 `mygo.Updater.RolledBack()` 非空，则在打开数据库前自动恢复对应 `upgrade-backup-<version>` 快照，并在 `WhenReady` 调用 `mygo.Updater.ConfirmStart()`。`internal/updater` 校验 Ed25519 发布清单签名与安装包 SHA-256；调用 `mygo.Update.Install` 前先通过 `PrepareSafeUpgrade` 对 `catalog.db`、`media.db` 与 `userdata.db` 执行 `VACUUM INTO` 一致性快照备份；若迁移或启动自检失败，可通过 `RollbackUpgrade` / `StageLocalDBRestore` 完整回滚三库。

## 跨平台打包与无窗口部署

单一 PC 二进制（`cmd/momo`）支持全 6 桌面目标构建（`windows/{arm64,amd64}` 与 `linux/{arm64,amd64}` 均支持 `CGO_ENABLED=0`，`darwin/{arm64,amd64}` 支持原生构建且全部核心包通过 `CGO_ENABLED=0` 验证），并以完全相同的核心运行在桌面 GUI 模式或 `--headless` 无窗口模式（适用于 Linux 服务器、NAS 与基于根目录 `Dockerfile` 的非特权多阶段容器）。在 macOS 上可通过 `go tool mygo build -platform darwin/arm64` 打包 `Momo MyGo.app`，包含 `packaging/icon.png`（`AppIcon.icns`）、`Info.plist`、四种 `.lproj` 语言包并通过 `codesign -vv --deep --strict` 校验。

## 持续集成与签名发布

`.github/workflows/ci.yml` 在每次推送与 Pull Request 时执行格式检查、跨系统 `go vet`、四语言 ARB 对齐检查、`tools/checkdocs`、`govulncheck`、`gitleaks`、Linux/macOS/Windows 测试矩阵（默认、`CGO_ENABLED=0`、`-race` 与 `mygo vet`）及 16 KB 页对齐 Android `arm64-v8a` APK 校验。`.github/workflows/release.yml` 参照 Kyokai 的发布签名约定，且无需额外的提权辅助程序签名密钥（Momo MyGo 为单一用户态二进制）：

- **应用更新（Ed25519）：** `mygo.json` 仅保存 MyGo 更新器公钥（`updates.publicKey`）。配置 GitHub 密钥 `MYGO_UPDATER_PRIVATE_KEY` 后，发布构建会为更新归档、增量包与 `update-<target>.json` 签名。
- **macOS 代码签名：** 发布构建通过 `MOMO_MYGO_MACOS_CERT_P12` 与 `MOMO_MYGO_MACOS_CERT_PASSWORD` 将维护者共享的 Apple Development 证书导入临时钥匙串，使隐私与钥匙串授权在更新后保持有效（未经过 Apple 公证；未配置密钥时回退为 ad hoc 签名）。
- **Android 正式签名：** 发布构建使用独立的 PKCS12 RSA-4096 密钥库对 `momo-mygo-<version>.apk` 与 `.aab`（`arm64-v8a`，经 `zipalign -c -P 16 4` 校验 16 KB 页对齐）签名，由 `MOMO_MYGO_ANDROID_KEYSTORE`、`MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`、`MOMO_MYGO_ANDROID_KEY_ALIAS`（`momomygo`）与 `MOMO_MYGO_ANDROID_KEY_PASSWORD` 提供（未配置时回退为调试签名）。
- **Windows：** 安装包未进行 Authenticode 代码签名，首次运行可能触发 SmartScreen 提示。
- **密钥保管：** 私钥、证书与密码绝不提交至本仓库，仅保存在 GitHub 密钥与维护者的离线副本中。
