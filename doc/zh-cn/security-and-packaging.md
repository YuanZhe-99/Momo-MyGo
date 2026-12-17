# 安全、隐私、更新与打包发行

Momo MyGo 默认坚持零遥测、本地应用锁、脱敏通知与诊断、纯用户态登录自启动，以及升级前 SQLite 一致性快照与自动回滚保护。

## 隐私保护与应用锁（`internal/privacy`）

- **零遥测**：Momo MyGo 绝不采集使用统计、崩溃影片名或媒体库内容。
- **PIN 应用锁**：`LockState.SetPIN` 使用 100,000 轮加盐 HMAC-SHA256 派生摘要，绝不存储明文 PIN；`VerifyPIN` 使用恒定时间比较（`subtle.ConstantTimeCompare`），连续输错 5 次自动触发 30 秒冷却。
- **屏幕隐私**：`Ctrl+Shift+B` / `Cmd+Shift+B`（或底栏眼睛图标）可一键模糊封面并隐藏标题；`HideHistoryHome` 可在首页隐藏继续观看记录。
- **脱敏通知与诊断**：`FormatRedactedNotification` 与 `Node.ExportDiagnosticsBundle`（`GET /api/v1/diagnostics`）自动清洗令牌、用户路径、标题与封面信息。

## 访问边界与安全审计

- 未开启远程访问时，本地 HTTP API（`/api/v1/...`）严格仅监听回环地址（`127.0.0.1`），并强制要求内存会话 Bearer 令牌（否则返回 `401 Unauthorized`）。
- 跨节点访问使用证书指纹固定的 Ed25519 双向 TLS 1.3（`internal/peer`），所有远端文件读取均仅按 `FileID` 寻址并经 `ResolveLocalStreamFile` 校验根目录边界，阻断 `..`、URL 编码穿越及符号链接越界访问。

## 自启动、签名更新与安全回滚

- **用户态自启动与系统凭据存储**（`internal/platform`）：在 Windows 生成 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 项、在 Linux 写入 `~/.config/autostart/momo-mygo.desktop`、在 macOS 写入 `~/Library/LaunchAgents/io.momomygo.momo.plist`（已通过 `plutil -lint` 校验），全程零提权；`internal/platform/secrets.go` 封装 MyGo 原生系统凭据存储（Keychain / 凭据管理器 / Secret Service）按需保管敏感凭据。
- **签名更新与回滚**（`internal/updater`）：校验 Ed25519 发布清单签名与安装包 SHA-256；升级前通过 `PrepareSafeUpgrade` 对 `catalog.db`、`media.db` 与 `userdata.db` 执行 `VACUUM INTO` 一致性快照备份；若迁移或启动自检失败，可通过 `RollbackUpgrade` 完整回滚三库。

## 跨平台打包与无窗口部署

单一 PC 二进制（`cmd/momo`）支持全 6 桌面目标构建（`windows/{arm64,amd64}` 与 `linux/{arm64,amd64}` 均支持 `CGO_ENABLED=0`，`darwin/{arm64,amd64}` 支持原生构建且全部核心包通过 `CGO_ENABLED=0` 验证），并以完全相同的核心运行在桌面 GUI 模式或 `--headless` 无窗口模式（适用于 Linux 服务器与 Docker 容器）。在 macOS 上可通过 `go tool mygo build -platform darwin/arm64` 打包 `Momo MyGo.app`，包含 `packaging/icon.png`（`AppIcon.icns`）、`Info.plist`、四种 `.lproj` 语言包并通过 `codesign -vv --deep --strict` 校验。
