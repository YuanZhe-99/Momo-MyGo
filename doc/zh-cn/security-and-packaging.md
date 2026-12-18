# 安全、隐私、更新与打包

Momo MyGo 默认注重隐私，零遥测，提供本地应用锁、脱敏通知与诊断、纯用户态登录自启动，以及带完整性校验回滚的升级前 SQLite 快照。

## 隐私与应用锁（`internal/privacy`）

- **零遥测：** Momo MyGo 绝不收集使用指标、崩溃媒体名称或媒体库内容。
- **PIN 应用锁与持久化锁定计数：** `LockState.SetPIN` 使用 100,000 轮加盐 HMAC-SHA256 派生摘要，绝不保存明文 PIN。`VerifyPIN` 使用常量时间比对（`subtle.ConstantTimeCompare`），连续失败 5 次后触发 30 秒冷却。`FailedAttempts` 与 `CooldownUntil` 在 `LockState` 中 JSON 序列化，并在 `VerifyPIN` 后持久化（覆盖 `internal/gui/lock.go` 中的解锁与关闭流程），防止重启应用绕过冷却锁定。
- **屏幕隐私：** `Ctrl+Shift+B` / `Cmd+Shift+B`（或页脚眼睛按钮）立即模糊封面并隐藏标题；`HideHistoryHome` 在首页隐藏「继续观看」。
- **脱敏通知、界面提示与诊断：** `NormalizeNotificationKind` 将任意类型映射至固定隐私安全类别（`scan`、`backup`、`optimizer`、`sync`、`task`），配合 `FormatRedactedNotificationWithLabel`（在桌面经 `mygo.NewNotification` 发送，含 `sync_warning` 与最小化托盘启动）。`uiErr` 提示格式化、`storage.RedactLog`（同时脱敏 `/Volumes`、`/mnt`、`/media`、UNC 路径、`X-Momo-Token` 与完整 `Cookie`/`Set-Cookie`）以及 `GET /api/v1/diagnostics` 均会清除令牌、用户路径、标题与封面。

## 访问边界与安全审计

- 远程访问关闭时，本地 HTTP API（`/api/v1/...`）严格绑定回环地址（`127.0.0.1`），并要求纯内存会话 Bearer 令牌（否则返回 `401 Unauthorized`）。
- 节点访问采用固定证书 Ed25519 双向 TLS 1.3（`internal/peer`，协议 v2），串流严格按 `FileID` 寻址并校验已注册库根目录（`ResolveLocalStreamFile`），阻止 `..`、URL 编码穿越与符号链接逃逸。任何 `/peer/v1` 路由均不暴露 `root_path`；暂停保护仅向已授权/快照对端返回 `423 Locked`（陌生节点返回 `403`）。

## 自启动、签名更新与回滚

- **纯用户态自启动与系统凭据存储（`internal/platform`）：** 在 Windows 写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`（调用 `reg.exe` 时设置 `CREATE_NO_WINDOW` `0x08000000` 与 `HideWindow = true`，不闪烁控制台窗口），在 Linux 写入 `~/.config/autostart/momo-mygo.desktop`，在 macOS 写入 `~/Library/LaunchAgents/io.momomygo.momo.plist`（经 `plutil -lint` 校验），均传入 `--mygo-opened-at-login`——零管理员提权。`SecretStore.IsAvailable()` 执行只读探测（`__momo_probe__`，遇到 `ErrSecretNotFound` 返回 `true`，系统后端不可达如无 Secret Service 的无头 Linux/Docker 返回 `false`）。`cmd/momo` 在启动时调用一次，仅在可用时挂载 `SecretStore` 并加载已存 Fetch 凭据；设置页仅在挂载后如实显示「已加密」（否则显示「仅内存」）。
- **单实例与数据目录锁、签名更新与回滚（`cmd/momo`、`internal/platform`、`internal/gui/update.go`、`internal/updater`）：** GUI 启动调用 `mygo.App.RequestSingleInstanceLock()`（在 Windows/Linux 转发 `momo://` 深链接），GUI 与 `--headless` 均在 `core.Open` 前获取 `<dataDir>/momo.instance.lock` 内核排他锁（`platform.LockDataDir`）。启动时 `mygo.Updater.RolledBack()` 在打开数据库前恢复对应 `upgrade-backup-<version>` 快照（错误经脱敏记录），`WhenReady` 调用 `mygo.Updater.ConfirmStart()`。`internal/updater` 校验 Ed25519 清单与产物 SHA-256 并通过 `VACUUM INTO` 创建快照（`PrepareSafeUpgrade`）。`RollbackUpgrade` 将全部三个数据库暂存至 `<dataDir>/db/.rollback.tmp`，并对每个暂存文件执行只读 `PRAGMA integrity_check`（在 Windows 上先关闭句柄再重命名），**全部通过后**才移动或移除任何运行中的数据库文件及 WAL/SHM 伴随文件。

## 打包、品牌图标与无窗口部署

每个 PC 二进制文件（`cmd/momo`）均支持全部六个桌面目标构建（`windows/{arm64,amd64}` 与 `linux/{arm64,amd64}` `CGO_ENABLED=0`，以及原生 `darwin/{arm64,amd64}` 与纯 Go `CGO_ENABLED=0` 核心包），并在桌面 GUI 与 `--headless` 模式（含 Linux 服务器、NAS 与基于 `Dockerfile` 的非特权多阶段 Docker 容器）下保持完全一致。

- **统一应用图标与 Retina 托盘模板：** `packaging/icon.png`（1024×1024 macOS 圆角矩形留白、`#FFB38A → #F0627E` 渐变、白色双叶弧形桃纹）与 `packaging/android/foreground.png`（432×432 透明底，居中置于 `mygo.json` `#161213` 背景的 66/108 自适应安全区内）与应用内标识保持一致。桌面托盘资产（`internal/gui/assets/tray-darwin.png` 36×36、`internal/gui/assets/tray.png` 48×48）为纯黑 `#000000` + Alpha 模板，以 `IconIsTemplate: true` 加载。在 macOS 上 `go tool mygo build -platform darwin/arm64` 打包 `Momo MyGo.app`，包含 `AppIcon.icns`、`Info.plist`、四套 `.lproj` 本地化与有效的 `codesign -vv --deep --strict` 签名。

## CI 与发布签名

`.github/workflows/ci.yml` 在推送与拉取请求时运行格式检查、多系统 `go vet`、四语言 ARB 一致性、`tools/checkdocs`、`govulncheck`、`gitleaks`、Linux/macOS/Windows 测试（默认、`CGO_ENABLED=0`、`-race` 与 `mygo vet`）及 16 KB 页对齐 Android `arm64-v8a` APK 校验。`.github/workflows/release.yml` 沿用 Kyokai 的发布签名约定，且无需提权辅助包密钥（Momo MyGo 仅分发单个用户态二进制文件）：

- **更新（Ed25519）：** `mygo.json` 携带 `updates.publicKey`；配置 `MYGO_UPDATER_PRIVATE_KEY` 时，发布构建为更新归档、增量包与 `update-<target>.json` 签名。
- **macOS 代码签名：** 发布构建经 `MOMO_MYGO_MACOS_CERT_P12` 与 `MOMO_MYGO_MACOS_CERT_PASSWORD` 导入 Apple Development 证书（未公证；未配置时回退临时签名）。
- **Android 发布签名：** 发布构建使用 `MOMO_MYGO_ANDROID_KEYSTORE`、`MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`、`MOMO_MYGO_ANDROID_KEY_ALIAS`（`momomygo`）与 `MOMO_MYGO_ANDROID_KEY_PASSWORD` 签名 `momo-mygo-<version>.apk` 与 `.aab`（`arm64-v8a`，经 `zipalign -c -P 16 4` 校验 16 KB 页对齐；未配置时回退调试签名）。
- **Windows：** 安装包未进行 Authenticode 签名；首次启动时 SmartScreen 会提示。
- **密钥保管：** 私钥、证书与密码绝不提交至本仓库，仅保存于 GitHub Secrets 与维护者离线副本中。
