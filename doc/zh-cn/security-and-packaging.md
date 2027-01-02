# 安全、隐私、自动更新与打包发行

Momo MyGo 默认坚持隐私优先：零遥测上报、本机应用锁、一键模糊封面、请求头与路径全面脱敏、无特权用户态登录自启动、经严格校验的 16 KB Android 统一包构建、带完整性校验数据库回退保护的 Ed25519 签名桌面更新，以及经过主干 CI 认证的多平台发布验证体系。

## 隐私保护与应用锁

- **零遥测**：Momo MyGo 从不采集或上报任何使用统计、崩溃记录、影片标题或媒体库内容。
- **PIN 与生物识别应用锁（`MyGo-MediaCore/privacy`）**：`LockState.SetPIN` 采用 100,000 轮加盐 HMAC-SHA256 派生摘要，从不明文存储 PIN。`VerifyPIN` 使用常量时间比较（`subtle.ConstantTimeCompare`），连续 5 次输入错误强制触发 30 秒冷却锁定，并将 `FailedAttempts` 与 `CooldownUntil` 持久化落盘，防止通过重启应用绕过冷却期。Android 端同时集成系统 `BiometricPrompt` 生物识别 / 设备凭据解锁，并在切入后台（`OnHide`）时自动上锁；桌面端支持空闲超时与系统锁屏自动上锁。
- **屏幕隐私（模糊封面）**。按 `Ctrl+Shift+B`（macOS 为 `⌘⇧B`）或点击导航栏底部的隐私图标即可模糊封面、遮蔽标题并隐藏敏感信息。`HideHistoryHome` 可隐藏首页的**继续观看**。独立验证窗口会隔离浏览器数据。共享桌面或录屏时，观看者也能看到验证页面及网站显示的账号信息。应用锁会关闭验证窗口，结束当前网站会话，清除命令面板查询和未保存的下载草稿。
- **网站登录状态**。应用使用操作系统保护的密钥，以 AES-GCM 加密在本机保存经确认的 Cookie。安全存储不可用时仅保留在内存中。各条记录按用途、站点和原 HTTPS 主机隔离，请求遵守 Cookie 的路径和有效期限制。站点可续期或删除已获准使用的 Cookie。延迟返回的响应无法恢复已清除的登录状态。锁定应用会保留已保存的登录状态，可在**来源**中[清除](user-guide.md)。
- **日志、通知与诊断包脱敏**：任务日志、界面错误提示、系统桌面通知（固定映射为 `scan`、`backup`、`optimizer`、`sync`、`task` 五类泛化事件）与 `GET /api/v1/diagnostics`（含 FFmpeg/FFprobe 状态、AV1 编码器探测结果与失败原因、近期任务及优化任务摘要）统一经过 `storage.RedactLog` 与 `ProbeReport.Redacted()` 过滤，完整剥离 `Authorization`、`Proxy-Authorization`、`Cookie`、`Set-Cookie` 与 `X-Momo-Token` 请求头的全部值（含认证方案前缀与多段凭据），并脱敏 API 密钥、影片标题以及本机用户目录、挂载点与 UNC 网络路径（`/Users`、`/home`、`/Volumes`、`/mnt`、`/media` 及 Windows 盘符路径）。

## 访问边界

- **配对设备间的在线收藏**。配对后，对端可通过[个人数据同步](backup-and-sync.md#用户数据操作日志同步)接收在线收藏，包括站点和条目标识、片名、番号、时长、发行日、上架日、收藏时间和修订信息。`webmedia.ValidFilmRef` 校验来源与条目标识。存储层限制并校验展示字段，向其他设备同步时只序列化已识别的数据。记录不含网址、文件路径、已保存的登录状态、Cookie、搜索词、配图或观看历史。收藏不会授予网站访问权限。撤销配对后停止后续交换，双方已收到的收藏仍会保留。

- **本地回环 Bearer 接口**：`/api/v1/*` 默认严格绑定 `127.0.0.1`，所有请求必须携带当前进程生成的 256 位 Bearer 令牌（否则返回 `HTTP 401`）。托管 `aria2` 进程每次启动均生成全新的随机回环 RPC 密钥；敏感下载链接与磁力 URI 在 `media.db` 中静态加密存储，绝不进入共享 `catalog.db` 或单库导出归档包。
- **固定指纹双向 TLS 1.3 与仅凭 `FileID` 传输**：远程访问在手动开启前保持关闭。已配对设备通过固定指纹的 Ed25519 X.509 终端证书（协议 v2）与按 `(节点, 媒体库)` 划分的默认拒绝权限完成双向认证。远端串流与同步下载严格仅凭 128 位 `FileID` 或 `SidecarPathHash` 定位文件，并经已注册媒体库根目录边界检查（`safefs.PathWithinRoot`）拦截 `..`、URL 编码穿越及符号链接越界。任何 `/peer/v1` 接口均不暴露 `root_path`；处于异常保护状态的同步库仅向已授权或曾绑定节点返回 `HTTP 423 Locked`（对其他请求一律返回 `HTTP 403`）。

## 登录自启动、签名更新与数据库回退

- **登录自启动**由 `MyGo-MediaCore/platform` 在当前用户权限下配置。Windows 写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`（附加 `CREATE_NO_WINDOW`），macOS 写入 `~/Library/LaunchAgents/io.momomygo.momo.plist`，Linux 写入 `~/.config/autostart/momo-mygo.desktop`。自启动项传入 `--mygo-opened-at-login`。仅在登录自启、已启用托盘选项且托盘或菜单栏可用时隐藏窗口。手动启动及打开深链接都会将窗口带到前台。启动时，`SecretStore.IsAvailable()` 先执行只读探测再挂载系统钥匙串。无钥匙串的无界面环境会显示**仅驻留内存（Memory only）**。
- **实例互斥锁、Ed25519 签名更新与打开前回退（`cmd/momo`、`MyGo-MediaCore/updater`）**：桌面模式启动时先获取 `mygo.App.RequestSingleInstanceLock()`（将 `momo://` 配对深链接转发给运行中的主窗口），随后图形模式与 `--headless` 模式均在打开 SQLite 前获取 `<dataDir>/momo.instance.lock` 系统内核独占锁。桌面自动更新校验 Ed25519 清单签名（`mygo.json` `updates.publicKey`）与软件包 SHA-256，在替换前通过 `VACUUM INTO` 生成三库快照（`PrepareSafeUpgrade`），并自动保留最多 **7** 份本地 `upgrade-backup-*` 快照（`updater.DefaultMaxBackups`），自动清理更早的旧快照；若 `mygo.Updater.RolledBack()` 检测到新版本启动失败回退，`RollbackUpgrade` 会先将匹配的 `upgrade-backup-<version>` 快照暂存至 `db/.rollback.tmp` 并对全部三个数据库通过 `PRAGMA integrity_check` 校验后，才原子替换正式数据库。

## 多平台打包、品牌图标与无界面部署

- **桌面与无界面统一二进制**：`cmd/momo` 支持构建 `windows/{amd64,arm64}`、`darwin/{arm64,amd64}` 与 `linux/{amd64,arm64}` 六大桌面目标，同一二进制既可运行原生图形界面，也可传入 `--headless` 部署于 Linux 服务器、NAS 或基于 `debian:bookworm-slim`（内置 `ffmpeg`、以非特权 `UID/GID 10001` 运行）的多阶段 `Dockerfile` 容器。
- **Android 统一包构建与校验（`packaging/android/`）**：
  - 输出单一 ARM64 发行包（`Momo-MyGo-<version>-android-arm64.{apk,aab}`），统一内置 `libmygoapp.so`、`libaria2c.so`（`aria2 1.37.0` + OpenSSL `3.5.10` + zlib `1.3.1`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`），并由 `sources.sh` 同步生成对应的 `-sources.tar` 开源源码归档包。在 GitHub Actions 中，`build.sh` 先在各自独立的临时目录中并行构建 `aria2` 与 `EasyTier`，再合并原生库。
  - `verify.py` 直接读取 APK 与 AAB：逐一检查全部三个 ARM64 `.so` 的 ELF `PT_LOAD` 段是否满足 16 KB 页对齐，逐字节比对打包的 `libaria2c.so` 与 `libeasytier_ffi.so` 与 `MEDIA_JNI_LIBS` 输入一致，通过 `aapt2 dump xmltree` 校验合并后的 `AndroidManifest.xml`（`MyGoIdentityProvider` 与 `<queries>`），并串联执行 `zipalign -c -P 16 4` 与 `apksigner verify`。
- **统一品牌图标与高清托盘模板**：`packaging/icon.png`（`1024×1024`）、`packaging/android/foreground.png`（`432×432`，严格置于 `#161213` 背景的 `66/108` 自适应图标安全区内）与应用内徽标共用双叶桃纹标识；桌面托盘图标（`tray-darwin.png` `36×36`、`tray.png` `48×48`）采用纯黑 Alpha 通道模板（`IconIsTemplate: true`），自动适配深浅色系统栏。

## 持续集成、运行器路由与 Darwin 辅助验证

### CI 流水线与变更分类（`.github/workflows/ci.yml`）

竞态检测运行完整测试套件。每个包在 Linux 上限时 15 分钟，在 macOS 上限时 30 分钟，以容纳竞态检测下的界面绘制开销。

`CI` 在拉取请求、`main` 分支推送与手动 `workflow_dispatch` 时运行，全程设置 `GOWORK=off` 隔离当前模块：

- **`Changes`**：执行 `python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'`，使用经 SHA-256 校验的 `actionlint 1.7.12` 检查工作流语法，解析运行器路由标签，并对变更路径做精准分类（`.github/scripts/ci.py`）。仅修改 `README.md` 或 `doc/*.md`（不含 `doc/*/version-history.md`）的纯文档提交在完成静态与文档检查后跳过原生平台构建任务；对比基线未知、涉及 `version-history.md`、标签事件或手动触发均执行完整矩阵（仅涉及 `internal/gui/` 或 `locales/` 的拉取请求跳过 Rust 重编，仍完整运行 Go 与 ABI 测试）。
- **`Checks`（Linux）**：依次执行 `go mod tidy -diff`、`go mod verify`、`gofmt`、跨系统 `go vet`（`windows`、`darwin`、`linux`）、四语种 ARB 完整性检查（`go tool mygo i18n check -generated`）、`go run ./tools/checkdocs`、Android 原生桥接同步校验（`./tools/check-androidbridge.ps1`）、跨系统 `govulncheck v1.11.0` 漏洞扫描与 `gitleaks` 密钥扫描。
- **`Test` 与并行 `Race`**：`Test` 在 `ubuntu-24.04`、`ubuntu-24.04-arm`、`macos-latest`、`windows-latest` 与 `windows-11-arm` 上运行默认与 `CGO_ENABLED=0` 测试套件（由 `ci.py test` 强制要求实际通过用例数非零）、`go tool mygo vet .` 与 `./cmd/momo` 编译检查，在 Linux 与 macOS 上调用真实 FFmpeg 执行 `MyGo-MediaCore` 的 `optimizer` 和 `streaming`（`TestRealFFmpeg*`）实测套件，并在 macOS 上完成双架构（`arm64` + `amd64`）`.dmg` / `.app` 的 `hdiutil` 挂载、`codesign --verify --deep --strict` 与 `lipo` 校验。独立的 `Race` 任务在 `ubuntu-24.04` 与 `macos-latest` 上并行执行 `go test -race ./...`。
- **`Android (unified arm64-v8a)` 与 `Result`**：运行 `packaging/android` Python 单测、Android NDK `GOOS=android GOARCH=arm64 CGO_ENABLED=1 go vet ./cmd/momo` 与 `bash packaging/android/build.sh -debug`。最后由 `Result` 严格核对所有预定任务结果与 `Changes` 分类一一相符（`code == true` 时记录 `Full verification`）。

### 运行器选择与角色隔离

所有工作流默认使用 GitHub 托管运行器。对于受信任的 `main` 事件（或经核验的发布标签），`.github/scripts/ci.py` 支持可选的单一角色自建运行器路由：

- **路由变量**：`MYGO_MACOS_ARM64_RUNNER`、`MYGO_MACOS_X64_RUNNER` 与 `MYGO_LINUX_ARM64_RUNNER` 可为 CI 目标选择 `github` 或携带 `[self-hosted, <OS>, <ARCH>, mygo-native]` 标签的自建测试机；`MYGO_MACOS_RELEASE_RUNNER` 单独选择携带 `[self-hosted, macOS, ARM64, mygo-release]` 标签的发布签名 Mac；独立的 Linux ARM64 实验任务则要求 `[self-hosted, linux, ARM64, mygo-apple-lab]`。
- **空闲探测与回退策略**：配置只读 `MYGO_RUNNER_READ_TOKEN` 后，`ci.py` 会在派发前查询在线空闲运行器，并拒绝同时挂载多个角色标签（`mygo-native`、`mygo-release`、`mygo-apple-lab`）的机器，确保签名机与测试机严格隔离。若派发前无符合条件的空闲自建机，默认的 `MYGO_RUNNER_FALLBACK=github` 自动回退至同平台托管运行器，设为 `stop` 则立即报错停止。外部拉取请求始终固定运行在 GitHub 托管运行器上；注册自建机前应先配置仓库访问控制并采用一次性隔离环境。

### 原生 macOS 验证与 Linux 宿主 Darwin 辅助验证对比

Momo MyGo 将权威的原生 macOS 构建验证与 Linux 宿主 Darwin 辅助验证严格分离（`.github/workflows/macos-under-linux.yml` 与 `.github/scripts/owngoal.py`）：

- **原生 macOS 运行器（`ci.yml` 与 `release.yml`）**：提供完整 Apple SDK 与原生系统框架（`AVFoundation`、`WKWebView`、`VideoToolbox`、钥匙串、`LaunchAgents`），执行 macOS 原生 `go test` / `-race` 与真实 FFmpeg 测试，使用 Apple Development 证书签名 `.app` 与 `.dmg`，并产出正式 macOS 发行包。
- **Linux 宿主免 SDK Darwin 二进制验证（`hosted-arm64` / `hosted-x64`）**：即使实验环境处于关闭状态，也可随时在 `main` 上手动触发单次 GitHub 托管检查。每次运行自动跨大版本解析 [`owngoal-dev/xcodebuild-linux-action-arm64`](https://github.com/owngoal-dev/xcodebuild-linux-action-arm64/releases) 已发布的最高稳定版 `vX.Y.Z`（自动排除草稿、预发布预览版与工具链标签），在任务摘要中记录所解析的标签与提交哈希，以 `CGO_ENABLED=0` 交叉编译 `GOOS=darwin`（`arm64` 与 `amd64`）的 `./cmd/momo`，并调用 `owngoal` 验证器校验 Mach-O 架构。该路径不使用 Apple SDK、不启动客体系统、不接触任何签名密钥，也绝不上传发布产物。
- **可选的隔离 Linux ARM64 客体探针（`configured`）**：受 `MYGO_MACOS_UNDER_LINUX` 控制（默认 `off` 关闭；`manual` 允许手动触发；`shadow` 随 `main` 推送并行执行）。仅另行授权且显式设置 `MYGO_APPLE_LAB_APPROVED=true` 的一次性 `mygo-apple-lab` Linux ARM64 自建运行器才允许启动客体（运维方部署前须自行核实适用的 Apple 授权并在任务结束后销毁运行器）。默认 `adapter` 驱动调用 `/opt/mygo-lab/bin/macos-under-linux`（传入 `--source`、`--output`、`--commit`）；`MYGO_APPLE_LAB_DRIVER=idroid` 使用预置的 `/opt/mygo-lab/guest/root` 与 `/opt/mygo-lab/guest/build-ikernel/ikernel`，按同一次 `owngoal` 检出时记录的 SHA-256 摘要校验启动器，加锁独占客体并要求 `./internal/version` 的 `TestOlder` 实际运行通过。

## 发布产物分拣、代码签名与非破坏性公开

`.github/workflows/release.yml`、`.github/distribution.json` 与 `.github/scripts/{release,packages}.py` 共同执行“先推提交过 CI、再推附注标签发布”的认证流水线：

- **发布预览与附注标签正式发布**：在 `main` 上手动触发 `Release`（或提交修改交付脚本 / 工作流的拉取请求）会在不加载正式签名密钥、绝不公开版本的前提下构建各平台产物，并生成双语 `release-preview` 预览包。只有推送附注标签（annotated tag）`vX.Y.Z` 才能正式发布：先将发布提交推送到 `main`，等待 `main` 推送触发的完整 `CI`（`Full verification`）全部通过后，再推送标签。`Preflight` 会严格复核提交归属 `main`、`internal/version.Version` 与 `mygo.json` 一致（含 `android.versionCode == major*10000 + minor*100 + patch`）、中英双语 `version-history.md` 均存在对应版本章节，以及正式版语义化版本号严格递增。
- **公开手动下载命名与自动更新源兼容（`.github/distribution.json`）**：分拣阶段将独立手动下载文件统一重命名为规范公开名称（`momo-mygo-<version>-windows-<arch>-setup.exe`、`momo-mygo-<version>-windows-<arch>-portable.zip`、`momo-mygo-<version>-darwin-<arch>-installer.dmg`、`momo-mygo_<version>_<arch>.deb`、`momo-mygo-<version>-linux-<arch>.tar.gz`、`install.sh`、`Momo-MyGo-<version>-android-arm64.{apk,aab}`、`Momo-MyGo-<version>-android-arm64-sources.tar` 与 `SHA256SUMS.txt`），同时保持桌面应用内自动更新器读取的 `update-<os>-<arch>.json` 清单文件名不变，并逐一通过 OpenSSL 校验每个签名更新包的目标平台、下载地址、字节数与 Ed25519 签名。
- **各平台签名与密钥隔离**：
  - **桌面更新签名（Ed25519）**：使用 `MYGO_UPDATER_PRIVATE_KEY` 签名更新包、差分包与 `update-<os>-<arch>.json` 清单（对照 `mygo.json` 中的 `updates.publicKey` 验签）。
  - **macOS 代码签名**：通过 `MOMO_MYGO_MACOS_CERT_P12` 与 `MOMO_MYGO_MACOS_CERT_PASSWORD` 导入 Apple Development 证书签名 `.app` 与 `.dmg`（未走 Apple 公证；预览运行回退至 ad-hoc 签名）。
  - **Android 发布签名**：使用 `MOMO_MYGO_ANDROID_KEYSTORE`、`MOMO_MYGO_ANDROID_KEYSTORE_PASSWORD`、`MOMO_MYGO_ANDROID_KEY_ALIAS` 与 `MOMO_MYGO_ANDROID_KEY_PASSWORD` 签名 16 KB 统一 APK 与 AAB。
  - **Windows 安装包**：发布当前用户态 NSIS `*-setup.exe` 安装程序与 `*-portable.zip` 便携包（未附加 Authenticode 签名）。
  - **非破坏性公开与密钥保管**：所有私钥、证书与口令仅存放于 GitHub Secrets 与维护者离线备份中，绝不入库。`publish` 先上传至绑定当前提交标记的远端草稿，逐项核对 GitHub 侧存储字节数与 SHA-256 摘要无误后才切换为公开版本，绝不覆盖任何已公开版本或存在冲突的草稿。
