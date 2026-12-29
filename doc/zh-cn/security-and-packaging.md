# 安全、隐私、自动更新与打包发行

Momo MyGo 默认坚持隐私优先：零遥测上报、本机应用锁、一键模糊封面、请求头与路径全面脱敏、无特权用户态登录自启动、经严格校验的 Android 统一包构建，以及带完整性校验数据库回退保护的 Ed25519 签名桌面更新。

## 隐私保护与应用锁

- **零遥测**：Momo MyGo 从不采集或上报任何使用统计、崩溃记录、影片标题或媒体库内容。
- **PIN 与生物识别应用锁（`MyGo-MediaCore/privacy`）**：`LockState.SetPIN` 采用 100,000 轮加盐 HMAC-SHA256 派生摘要，从不明文存储 PIN。`VerifyPIN` 使用常量时间比较（`subtle.ConstantTimeCompare`），连续 5 次输入错误强制触发 30 秒冷却锁定，并将 `FailedAttempts` 与 `CooldownUntil` 持久化落盘，防止通过重启应用绕过冷却期。Android 端同时集成系统 `BiometricPrompt` 生物识别 / 设备凭据解锁，并在切入后台（`OnHide`）时自动上锁；桌面端支持空闲超时与系统锁屏自动上锁。
- **屏幕隐私（模糊封面）**：按 `Ctrl+Shift+B`（macOS 为 `⌘⇧B`）或点击导航栏底部的隐私图标即可立即模糊全部封面、遮蔽标题并隐藏敏感信息；`HideHistoryHome` 可隐藏首页的**继续观看**，触发应用锁时也会立即清空未提交的下载草稿。
- **日志、通知与诊断包脱敏**：任务日志、界面错误提示、系统桌面通知（固定映射为 `scan`、`backup`、`optimizer`、`sync`、`task` 五类泛化事件）与 `GET /api/v1/diagnostics`（含 FFmpeg/FFprobe 状态、AV1 编码器探测结果与失败原因、近期任务及优化任务摘要）统一经过 `storage.RedactLog` 与 `ProbeReport.Redacted()` 过滤，完整剥离 `Authorization`、`Proxy-Authorization`、`Cookie`、`Set-Cookie` 与 `X-Momo-Token` 请求头的全部值（含认证方案前缀与多段凭据），并脱敏 API 密钥、影片标题以及本机用户目录、挂载点与 UNC 网络路径（`/Users`、`/home`、`/Volumes`、`/mnt`、`/media` 及 Windows 盘符路径）。

## 访问边界

- **本地回环 Bearer 接口**：`/api/v1/*` 默认严格绑定 `127.0.0.1`，所有请求必须携带当前进程生成的 256 位 Bearer 令牌（否则返回 `HTTP 401`）。托管 `aria2` 进程每次启动均生成全新的随机回环 RPC 密钥；敏感下载链接与磁力 URI 在 `media.db` 中静态加密存储，绝不进入共享 `catalog.db` 或单库导出归档包。
- **固定指纹双向 TLS 1.3 与仅凭 `FileID` 传输**：远程访问在手动开启前保持关闭。已配对设备通过固定指纹的 Ed25519 X.509 终端证书（协议 v2）与按 `(节点, 媒体库)` 划分的默认拒绝权限完成双向认证。远端串流与同步下载严格仅凭 128 位 `FileID` 或 `SidecarPathHash` 定位文件，并经已注册媒体库根目录边界检查（`safefs.PathWithinRoot`）拦截 `..`、URL 编码穿越及符号链接越界。任何 `/peer/v1` 接口均不暴露 `root_path`；处于异常保护状态的同步库仅向已授权或曾绑定节点返回 `HTTP 423 Locked`（对其他请求一律返回 `HTTP 403`）。

## 登录自启动、签名更新与数据库回退

- **无特权用户态登录自启动与钥匙串探测（`MyGo-MediaCore/platform`）**：桌面登录自启动完全在当前用户态下配置，无需管理员提权——Windows 写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`（附加 `CREATE_NO_WINDOW`，无黑框闪现），macOS 写入 `~/Library/LaunchAgents/io.momomygo.momo.plist`，Linux 写入 `~/.config/autostart/momo-mygo.desktop`，并传入 `--mygo-opened-at-login` 以静默启动至系统托盘 / 菜单栏。启动时，`SecretStore.IsAvailable()` 先执行一次只读探测后再挂载系统钥匙串；在无图形钥匙串的无界面环境中如实显示**仅驻留内存（Memory only）**，绝不虚标加密持久化。
- **实例互斥锁、Ed25519 签名更新与打开前回退（`cmd/momo`、`MyGo-MediaCore/updater`）**：桌面模式启动时先获取 `mygo.App.RequestSingleInstanceLock()`（将 `momo://` 配对深链接转发给运行中的主窗口），随后图形模式与 `--headless` 模式均在打开 SQLite 前获取 `<dataDir>/momo.instance.lock` 系统内核独占锁。桌面自动更新校验 Ed25519 清单签名（`mygo.json` `updates.publicKey`）与软件包 SHA-256，在替换前通过 `VACUUM INTO` 生成三库快照（`PrepareSafeUpgrade`），并自动保留最多 **7** 份本地 `upgrade-backup-*` 快照（`updater.DefaultMaxBackups`），自动清理更早的旧快照；若 `mygo.Updater.RolledBack()` 检测到新版本启动失败回退，`RollbackUpgrade` 会先将匹配的 `upgrade-backup-<version>` 快照暂存至 `db/.rollback.tmp` 并对全部三个数据库通过 `PRAGMA integrity_check` 校验后，才原子替换正式数据库。

## 多平台打包、品牌图标与无界面部署

- **桌面与无界面统一二进制**：`cmd/momo` 支持构建 `windows/{amd64,arm64}`、`darwin/{arm64,amd64}` 与 `linux/{amd64,arm64}` 六大桌面目标，同一二进制既可运行原生图形界面，也可传入 `--headless` 部署于 Linux 服务器、NAS 或基于 `debian:bookworm-slim`（内置 `ffmpeg`、以非特权 `UID/GID 10001` 运行）的多阶段 `Dockerfile` 容器。
- **Android 统一包构建与校验（`packaging/android/`）**：
  - 输出单一 ARM64 发行包（`Momo-MyGo-<version>-android-arm64.{apk,aab}`），统一内置 `libmygoapp.so`、`libaria2c.so`（`aria2 1.37.0` + OpenSSL `3.5.10` + zlib `1.3.1`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`），并由 `sources.sh` 同步生成对应的 `-sources.tar` 开源源码归档包。
  - `verify.py` 直接读取 APK 与 AAB：逐一检查全部三个 ARM64 `.so` 的 ELF `PT_LOAD` 段是否满足 16 KB 页对齐，逐字节比对打包的 `libaria2c.so` 与 `libeasytier_ffi.so` 与 `MEDIA_JNI_LIBS` 输入一致，通过 `aapt2 dump xmltree` 校验合并后的 `AndroidManifest.xml`（`MyGoIdentityProvider` 与 `<queries>`），并串联执行 `zipalign -c -P 16 4` 与 `apksigner verify`。
- **统一品牌图标与高清托盘模板**：`packaging/icon.png`（`1024×1024`）、`packaging/android/foreground.png`（`432×432`，严格置于 `#161213` 背景的 `66/108` 自适应图标安全区内）与应用内徽标共用双叶桃纹标识；桌面托盘图标（`tray-darwin.png` `36×36`、`tray.png` `48×48`）采用纯黑 Alpha 通道模板（`IconIsTemplate: true`），自动适配深浅色系统栏。

## CI 与发布签名

- **持续集成（`.github/workflows/ci.yml`）**：`main` 代码推送与 PR 执行 `gofmt`、跨系统 `go vet`（`windows`、`darwin`、`linux`）、四语种 ARB 校验（`mygo i18n check -generated`）、`tools/checkdocs`、`govulncheck`、`gitleaks`、覆盖 Linux / macOS / Windows（`x64` 与 `ARM64`）的测试套件（默认、`CGO_ENABLED=0`、`-race` 与 `mygo vet`）、在 Linux 与 macOS 上调用真实 FFmpeg 运行 `MyGo-MediaCore` 串流与 AV1 测试、macOS `.dmg`/`.app` 挂载签名与架构检查，以及 Android 统一包的 16 KB 对齐与清单校验。
- **发布构建签名（`.github/workflows/release.yml`）**：
  - **桌面更新签名（Ed25519）**：配置 `MYGO_UPDATER_PRIVATE_KEY` 时自动签名更新包、差分包与 `update-<target>.json` 清单。
  - **macOS 代码签名**：通过 `MOMO_MYGO_MACOS_CERT_P12` 与 `MOMO_MYGO_MACOS_CERT_PASSWORD` 导入 Apple Development 证书签名 `.app` 与 `.dmg`（未走 Apple 公证；未配置密钥时回退至 ad-hoc 签名）。
  - **Android 发布签名**：使用 `MOMO_MYGO_ANDROID_KEYSTORE`、`MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`、`MOMO_MYGO_ANDROID_KEY_ALIAS` 与 `MOMO_MYGO_ANDROID_KEY_PASSWORD` 签名统一 APK / AAB，并随附对应引擎源码包（`-sources.tar`）与 `SHA256SUMS.txt`。
  - **Windows 安装包**：发布当前用户态 NSIS `.exe` 安装程序与便携 `.zip` 压缩包（未附加 Authenticode 签名）。
  - **密钥保管**：所有私钥、证书与口令均绝不提交入库，仅存放于 GitHub Secrets 与维护者离线备份中。

## 持续集成与发布验证

`CI` 检查拉取请求、推送到 `main` 的提交和手动运行。`Result` 按变更分类检查各任务的结果。普通文档改动可跳过平台任务。基准不明、修改版本历史或手动检查时运行完整矩阵。`GOWORK=off` 隔离当前模块。CI 执行 `python3 -B -m unittest discover -s .github/scripts`，并使用经过摘要校验的 actionlint 检查工作流语法。

手动运行 `Release` 可预览发布结果，无需正式签名密钥，也不会公开版本。修改交付脚本的拉取请求同样会生成预览。仅推送附注标签 `vX.Y.Z` 才能发布。先推送提交，等待 `main` 的完整 CI 通过，再推送标签。预检核对同一提交、版本号和两种语言的版本历史。发布时检查远端草稿和公开后的文件，不覆盖有冲突的草稿或已公开版本。可在 `release-preview` 产物中查看双语页面。

`.github/distribution.json` 定义平台目标和手动下载文件名。分发阶段仅调整独立安装程序、磁盘映像与便携 ZIP 的公开名称。历史版本仍沿用原名。应用继续读取原有的 `update-<os>-<arch>.json` 清单。每个签名更新包均须通过目标、地址、字节数和签名检查。发布页包含平台下载表、签名状态、校验清单及对应标签的源码链接。

Linux 和 macOS 的竞态检测任务与普通测试并行。Android 在独立临时目录中准备 aria2 和 EasyTier，再合并原生库，并检查 APK、AAB 和对应源码。

### 运行器选择

默认使用 GitHub 托管运行器。`MYGO_MACOS_ARM64_RUNNER`、`MYGO_MACOS_X64_RUNNER` 和 `MYGO_LINUX_ARM64_RUNNER` 可为已有目标选择 `github` 或 `self-hosted`。有签名需求时，`MYGO_MACOS_RELEASE_RUNNER` 单独选择发布用 Mac。自建机清单查询需要只读的 `MYGO_RUNNER_READ_TOKEN`。派发前若找不到符合条件的空闲主机，默认的 `MYGO_RUNNER_FALLBACK=github` 会选择同平台托管机。设为 `stop` 则停止。任务派发后由 GitHub 排队，主机中途离线时需要取消并重跑。

自建机应使用隔离的一次性环境，仅对受信任的工作流开放。在系统、架构及 `self-hosted` 标签外，测试机使用 `mygo-native`，签名机使用 `mygo-release`，独立的 Linux ARM64 实验任务使用 `mygo-apple-lab`。仅靠标签无法限制访问。注册前需配置访问控制，来自外部的拉取请求继续使用托管环境。

在 `main` 手动运行 **macOS under Linux** 时，选择 `hosted-arm64` 或 `hosted-x64` 即可在 GitHub 托管机器上检查一次，无需开启常驻实验。工作流使用 `CGO_ENABLED=0` 交叉编译 Darwin ARM64 / x86_64，链接 `./cmd/momo`，再用固定版本的 [owngoal 验证器](https://github.com/owngoal-dev/xcodebuild-linux-action-arm64/tree/v1.3.0/actions/verify) 核对 Mach-O 架构。编译用时见任务摘要，环境准备和验证用时见对应步骤。该路径不使用 Apple SDK、客体系统或签名密钥，也不上传发布文件。

`configured` 遵循 `MYGO_MACOS_UNDER_LINUX`。默认 `off` 关闭这条路径，`manual` 允许手动运行，`shadow` 还会随 `main` 推送并行运行。只有另行授权的独立一次性 Linux ARM64 运行器设置 `MYGO_APPLE_LAB_APPROVED=true` 后才可启动客体。默认的 `adapter` 驱动向 `/opt/mygo-lab/bin/macos-under-linux` 传入 `--source`、`--output` 和 `--commit`。使用 `MYGO_APPLE_LAB_DRIVER=idroid` 时，将 v1.3.0 启动脚本置于 `/opt/mygo-lab/bin/run-xcodebuild-linux.sh`，并预置隔离的 `/opt/mygo-lab/guest/root` 和配套的 `/opt/mygo-lab/guest/build-ikernel/ikernel`。脚本校验启动文件摘要，独占客体，并要求 `TestOlder` 实际通过。部署前须核实适用的 Apple 授权，任务结束后销毁运行器。原生 macOS 检查和发布签名保持独立。
