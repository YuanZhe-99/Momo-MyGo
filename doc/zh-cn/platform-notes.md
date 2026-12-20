# 平台说明

## 播放时保持屏幕常亮

Android 16 ARM64 模拟器关闭插电常亮、设置 10 秒自动息屏后，旧版在播放中进入睡眠。新版 store 调试 APK 播放 120 秒的合成 AVC/AAC 视频流时，无操作等待 17 秒后仍亮屏，Android 显示当前活动窗口持有常亮请求。暂停后请求消失，屏幕可正常休眠。另测了继续播放、回到系统桌面、返回应用、播完和返回上一页。full 调试 APK 也在播放时申请常亮、返回时释放。测试后已恢复模拟器的两项系统设置。

Windows 11 ARM64 原生播放器播放同一段视频。MyGo 临时诊断副本记录了 Windows 接口的返回值，播放与继续播放时成功申请系统和显示器常亮，暂停与离开播放页时均成功释放。原生界面测试还覆盖窗口可见性、独立播放窗口和应用锁。未测试实体手机、macOS 或 Linux 的实际息屏超时。

## Android 重连、媒体库控制和播放手势

Windows ARM64 应用在 1,224 点宽的客户区内，小、中、大三档分别显示 7、5、4 列，切到列表后保留年份排序。公开发布的 MediaCore v0.1.2 和 UI v0.1.1 均无替换。Windows 通过默认和关闭 CGO 的全量测试。Debian ARM64 通过关闭 CGO 和竞态检测的全量测试，以及 FFmpeg 7.1.6 双进程播放与重启测试。旧版三库升级、中断升级、回滚和已配对设备下载授权检查均通过。

Android 两个调试渠道均在测试配置上覆盖安装成功。APK 签名、16 KB ZIP 对齐和 APK、AAB 原生条目及 ELF 校验均通过。本地 full 渠道验证复用 v0.2.1 已校验的引擎，构建脚本相同。正式发布流程从源码构建引擎。

Windows ARM64 原生界面测试复现了旧版在海报或设备筛选按钮上拖动时位移为零的问题。修复后，手机和分屏均可纵向滚动、横向滑动，之后轻点可打开作品。桌面与手机测试覆盖三档卡片宽度、视图切换和名称升降序。两个已配对节点验证了受浏览授权限制的媒体库与厂商选择、旧版缓存摘要和分页前排序。

Android 16 API 36 ARM64 模拟器经 ADB 反向转发连接 Windows ARM64 节点，使用应用内配对和双向 TLS。两个已授权库初始共有 30 条合成数据。冷启动显示第 31 条，从系统桌面回到前台显示第 32 条，均无需手动同步。启动时断开转发，海报显示离线标记，在提前重试前恢复连接，标记自动消失。模拟器还测试了卡片与列表滚动、三档卡片大小、媒体库与厂商筛选、年份排序、随机排列、下拉刷新和重新打乱。

播放 150 秒的 AVC/AAC 测试片时，右滑从约 01:06 快进到 01:58，左滑回到 00:41。开启上下滑动和两项记忆后，重启并打开另一个视频，窗口亮度恢复到 0.82，播放器音量恢复到 56%（左右声道均为 −5 dB）。退出播放后亮度回到系统值 0.398。关闭记忆后两个保存值均被清除，新播放使用系统亮度与 0 dB 增益。关闭进度手势后横滑不再跳转。模拟器检查未覆盖实体手机或真实网络漫游。

## 下载中心与页面居中

Windows ARM64 原生界面测试覆盖完整侧栏、折叠栏、顶部导航、手机底栏和平板侧栏。英、日、简中、繁中均测试 320、360、375、412 点宽的手机导航及 920 点宽的桌面。包含设置正文的十个视图在可用宽度增加 640 点时，内容均向右移动 320 点。四种语言在桌面、手机、平板上均拒绝无效来源，进入设置再返回仍保留编辑内容，提交后目标库各有一条合成任务。队列工作线程保持停止。另测了锁屏清除草稿、刷新期间编辑限速，以及返回移动端设置列表。

在 Debian ARM64 的隔离网络里，使用 MediaCore v0.1.1 的两个认证节点通过 aria2 传输并入库 4,372,373 字节。未授权播放时远程读取返回 403。授权后、做种期间和清除任务后分别返回 206，读出的 4,096 字节均与样片一致。测试使用同机临时来源服务和独立媒体库。

使用两个公开的 v0.1.1 模块，通过 Windows ARM64 两轮测试及 Debian ARM64 的竞态和禁用 CGO 测试。两个 Linux 进程使用 FFmpeg 7.1.6 验证串流、转码和重启。桌面构建覆盖 Windows、Linux、macOS 的 ARM64 和 x64。两种 Android 渠道均以原版本戳生成调试 APK 和 AAB，通过 ZIP、ELF 对齐及反向渠道检查。full APK 复用上一正式版本中已核验的 aria2 程序。本轮未测实体手机安装及生产签名。

## 只读模块缓存 · 2026-12-19

正式发布后宿主解析到 MyGo-MediaCore 和 MyGo-UI v0.1.0，无替换。Debian ARM64 上两个模块目录权限均为 `0555`，可写条目均为 0。关闭下载后宿主构建及 11 项宿主、升级、回滚与权限测试通过，二进制记录了两个公开校验和。两个 Android 依赖图都包含三个原生桥并选中对应渠道。Windows ARM64 也使用相同模块通过应用测试。以下各段为早期演练。

在 WSL Debian ARM64 上，Go 1.27.5 通过本地文件代理将 MyGo-MediaCore 和 MyGo-UI 的工作区快照解包到独立模块缓存。两个目录权限均为 `0555`，可写条目为零。下载后设置 `GOWORK=off`、`-mod=readonly` 和 `GOPROXY=off`，`go mod verify`、`go build ./cmd/momo` 和定向测试通过。`go version -m` 确认 Linux ARM64 二进制记录两库校验和，均无模块替换。覆盖宿主 ID 向量、重复文件 JSON、分段关联、元数据锁、合成 3/16/5 三库升级、中断恢复、回滚和独立下载授权。四语桌面、手机和平板测试也在使用本地替换的 Windows ARM64 上通过。

另用 Momo `1134e80` 中实际的 SQL 迁移脚本和合成行构造旧库。按当前宿主配置连续两次调用 `storage.Open`，作品、版本、文件和同步 ID、目录序列号、字段锁、评分与续播位置均保留。旧配对仍有浏览和播放权限，下载默认关闭。升级后的 3/18/5 三库和 3/16/5 备份均通过 SQLite 完整性检查。

Android ARM64 两渠道依赖图分别选中 `full_android.go` 和 `store_android.go`。在 MyGo v1.0.0-beta.14 副本中使用临时测试，验证两渠道的发布绑定检查、调试生成和 `androidhost`、`transferhost`、`androidstyle` 三个 Kotlin 工程的 Gradle 可写副本。Bash 可读取权限为 `0444` 的缓存构建脚本。源码包包含许可说明，三个源码归档的摘要均与脚本一致。[包校验程序](security-and-packaging.md)最初会接受另一份结构有效的 ARM64 引擎。回归用例现已验证 APK 和 AAB 都能拒绝字节错配。已有 Momo 0.1.13 调试包与原构建输入核对通过，两个 APK 的签名和 16 KB ZIP 对齐也已复核。

仅有回环接口的隔离网络中，两个真实 aria2 进程通过磁力传输 4,372,373 字节样片。做种期间配对节点经 mTLS 读取 4,096 字节，HTTP 206 且内容匹配。直链入库、引擎中断后重试、私有安装及独立外部 RPC 通过。`TestLivePairedDownloads` 最初因手工预置的种子暂存缺失归属记录而报 `storage`。改由调度器准备目录后，从只读缓存复测通过，用时 18.42 秒。播放授权前 Range 返回 403，授权后、做种中和停止做种并清除记录后三次均返回 206，内容匹配。Windows ARM64 的 `TestUnownedStage` 也已通过。

本轮使用本地模块归档和已有调试包，未验证公网拉取、基于已发布依赖的完整 NDK 与 Gradle 重建、正式签名和实体设备。下方模拟器结果来自此前的联调。

## 模块联调 · 2026-12-19

下载中心通过四语和桌面、手机、平板三种尺寸的表单保留与校验测试。桌面授权开关仅改变指定设备和库。同一主机上的两个配对节点验证了直链传输、离线补发和种子做种时的远程读取。独立外部 RPC 测试保留了其他暂停任务和服务端全局限速。

Android API 36 ARM64 模拟器中，full 版下载 4,372,373 字节样片时启动了原生引擎和前台服务，完成后两者退出。从媒体库进入 Media3 播放 AVC/AAC，切到后台后可恢复播放。清理离线缓存后私有下载和经校验的 SAF 副本均保留。用 store APK 覆盖安装后原任务、文件和文档目录授权仍在。再次下载同名直链并归档，另存文件和归档的 SHA-256 与首份一致。两个调试 APK 均通过签名和 16 KB ZIP 对齐校验。两渠道 APK 和 AAB 通过原生条目及 ELF 对齐检查。手机网络变化和服务超时在调度层模拟。

Windows ARM64 通过宿主构建、合成历史三库升级及回滚和四语桌面、手机、折叠屏、平板离屏渲染。WSL Debian ARM64 通过两个真实无头进程的固定证书双向 TLS、重启、范围请求与备份测试。FFmpeg 7.1.6 通过实时转码和两次 `libsvtav1` CPU 编码，SSIM 为 0.9945 / 0.99。已查原生绑定并模拟播放器调用。本轮尚未验证 Android 真机生命周期、Keystore、硬件编码、VMAF 和 macOS。

记录每个平台上已实现与已实测的内容，以及对应的机器与证据。

| 平台 | 架构 | 工作流范围 | 验证证据 |
|---|---|---|---|
| Windows 11 | x64 | 01–10 | GitHub Actions `windows-latest`（`x64`，运行 `50192729125`）：全量默认与 `CGO_ENABLED=0` 测试、`mygo vet` 及 `cmd/momo` 编译通过（`MyGo v1.0.0-beta.14`）；实体 x64 交互式 GUI 与高 DPI（>100%）待测 |
| Windows 11 | ARM64 | 01–10 | **2026-12-18 `v0.1.0` 之后全面重设计（`e8406d4..HEAD`，版本 `0.1.0`）：** 原生 Go/MyGo 检查（`gofmt`、`git diff --check`、`go vet`、`mygo vet`、`i18n check -generated` 1,092 条、`checkdocs`）、24/24 含测试包（默认与 `CGO_ENABLED=0`；宿主默认 `go env CGO_ENABLED=0`，无 `gcc`）、全 6 目标 `CGO_ENABLED=0` `cmd/momo` 交叉编译、脱敏/隐私审计（0 泄漏），以及 `ui.NewTester` `1240×800` PNG 视觉复核（首次引导、同步空态与 `#21` 暂停警告、导入预览、AV1 优化、来源、媒体库、作品详情、播放器）。本轮宿主 `PATH` 无 `ffmpeg`/`ffprobe`，未启动原生实时窗口或构建 APK。**`v0.1.0` 基线：** 23/23 含测试包、真实 NTFS `MoveFileExW` 与隔离注册表/凭据边界测试、原生 `momo.exe` 实时窗口（Mica、系统强调色、`Ctrl+K`、`Ctrl+,`、`Ctrl+Shift+B`、`1240×800` 96 DPI）、临时便携 `jellyfin-ffmpeg 8.1.3-2`（`libsvtav1` 4.3.0、SSIM 0.9935 / -82.8% 与多点 SSIM 0.99 / -78.4%、Direct Play/Stream/480p/720p 实时转码）、双独立 OS 进程双向 TLS 1.3 全量联测及 5 万条规模基准（`load=5.487s`、`reconcile50k=1.48s`、`heapAlloc=24MiB`、`delta=+0` goroutines） |
| macOS | x64 | 01–10 | 已在 Apple Silicon macOS 上验证 `darwin/amd64` 交叉编译；Intel x64 真机待测 |
| macOS | ARM64 | 01–10 | 已在真实 Apple M1（`macOS 27.2.1` `arm64`、Metal 4、Retina）实测通过：全量 `-race` 与 `CGO_ENABLED=0` 测试（23 个测试包）、原生 GUI 与 AVPlayer 实播并逐屏核对全部 26 份设计稿、`Momo MyGo.app` 打包与 `codesign --strict`、APFS/NFC-NFD/离线卷测试、LaunchAgent `plutil -lint`、真实 FFmpeg 9.1（VideoToolbox H.264/HEVC、`libsvtav1`、`libvmaf` 99.09 / -78.5%、480p/720p 实时转码）、双独立 OS 进程双向 TLS 1.3 联测与 5 万条稳定性验证（`delta=+0` goroutines） |
| Linux | x64 | 01–10 | GitHub Actions `ubuntu-24.04`（`x64`，运行 `50192729125`）：含 FFmpeg 的全量默认、`CGO_ENABLED=0` 与 `-race` 测试、`mygo vet` 及 `cmd/momo` 编译通过（`MyGo v1.0.0-beta.14`）；实体 x64 交互式 GUI 待测 |
| Linux | ARM64 | 01–10 | **2026-12-18 `v0.1.0` 之后全面重设计（`go1.27.5 linux/arm64`，Debian WSL2，`gcc 14.2.0`）：** `go test -race -count=1` 通过 `internal/peersync`（`91.443s`）、`internal/safefs`（`1.055s`）与 `internal/streaming`（`1.904s`）。**`v0.1.0` 基线：** 10/10 核心/后端包通过 `-race` 检测，覆盖 Linux `RENAME_NOREPLACE`；此前与 Windows 11 ARM64 跨内核双向 TLS 1.3 联测通过跨 500 条未共享条目同步、HTTP 206 Range 与 RTT（148–175 ms）、改名刷新、新增库回填、仅浏览禁止播放、撤权清理及 501 条用户操作推送。重设计后的全包 `-race`、跨 OS Windows↔WSL2 实时同步与实体局域网待测 |
| Android | ARM64 | 11–16 | Android 16 ARM64 模拟器（`Pixel_9a_API_36`、`arm64-v8a`、`1080×2424`）安装 16 KB 页对齐 `momo-mygo-0.0.14.apk`（`zipalign -c -P 16 -v 4` 通过、仅放行回环的 `mygo_network_security.xml`、553 条 ARB、`QrScanActivity` `exported=false`）并通过 ADB reverse 与 Windows 11 ARM64 实机联测：冷启动 1047–2494 ms、Gboard 软键盘 Dock 隐藏与恢复、`momo://pair` 深链接直达配对表单、授权前 0 条、授权后 3 部样片与远端封面（`LEAK_IN_LIBRARY=0`）、AV1 筛选、对称 P0-1 节点级「同步用户数据」开关与 PC↔Android 双向收藏/评分同步（`LEAK_IN_FAVORITES=0`）、单版本来源严格隔离、Media3 1.5.1 直连与 Windows FFmpeg 480p 实时转码（`CLEARTEXT=0`、`PlaybackException=0`、实帧渲染）、保留后缀的 `.mkv` 离线保存、应用锁 PIN 设置表单、`2208×1840` 折叠屏双栏、`2424×1080` 横屏 4 列网格，以及撤销授权彻底清理全部缓存封面与离线文件（`REMAINING_CACHE_FILES=0`）；`0.0.14` 正式签名 APK/AAB 已通过 `zipalign -c -P 16 4` 与 `apksigner verify --print-certs`；`0.0.15` 之后基于 MyGo `v1.0.0-beta.14` 与 645 条 ARB 的调试 `momo-mygo-0.0.15.apk`（`28.16 MB`，`zipalign -c -P 16 4` 通过）与 `.aab`（`14.34 MB`）构建成功；实体手机/折叠屏/平板、真机扫码与生物识别待测 |

## 记录

2026-12-18 `v0.1.0` 之后全面重设计（`#1–#24`，`e8406d4..09a8a16`，18 个提交及合并后验证打磨；版本保持 `0.1.0`，未打标、未推送；Go `1.27.5` 与 MyGo `v1.0.0-beta.14` 已于 2026-12-18 检查，版本不变）：
- **合并后测试修复：** 更新 `internal/gui/remaining_ui_test.go:104`，将断言从原始标识符 `"av1_nvenc"` 改为 `optimizer.go` 渲染的友好名称 `"NVENC AV1"`（对应 `09a8a16` 合入的 v0.2「AV1 优化」页面）。
- **Windows 11 ARM64（`windows/arm64`，系统版本 `10.0.26300.0`，`go1.27.5`，宿主默认 `go env CGO_ENABLED=0`，无 `gcc`）：**
  - `gofmt -l cmd internal tools locales` → 无输出（退出码 `0`，`0.44s`）
  - `git diff --check e8406d4..HEAD` → 无输出（退出码 `0`，`0.15s`）
  - `go vet ./...` → 无输出（退出码 `0`，`8.20s`）
  - `go tool mygo vet .` → 无输出（退出码 `0`，`4.27s`）
  - `go tool mygo i18n check -generated` → `1092 messages in en, ja, zh-Hans, zh-Hant`（退出码 `0`，`0.62s`）
  - `go run ./tools/checkdocs` → `docs mirror: ok`（退出码 `0`，`0.99s`；文档更新后已复跑）
  - `go test -count=1 ./...`（宿主默认 `CGO_ENABLED=0`）→ **24/24** 含测试包全部通过（4 个无测试文件包：`cmd/momo`、`internal/androidhost`、`locales`、`tools/checkdocs`），退出码 `0`，`52.61s`（含 `internal/core` `47.412s` 与 `internal/peersync` `23.544s` 回环双向 TLS 多节点同步套件）
  - `CGO_ENABLED=0 go test -count=1 ./...` → **24/24** 含测试包全部通过，退出码 `0`，`66.24s`
  - **6 目标 `CGO_ENABLED=0` `./cmd/momo` 交叉编译：** 6/6 全部通过——`windows/amd64`（`39.53 MB`，`15.64s`）、`windows/arm64`（`36.04 MB`，`5.18s`）、`darwin/amd64`（`39.25 MB`，`15.69s`）、`darwin/arm64`（`36.51 MB`，`11.82s`）、`linux/amd64`（`39.00 MB`，`13.53s`）、`linux/arm64`（`35.98 MB`，`8.41s`）。
- **WSL2 Debian ARM64（`go1.27.5 linux/arm64`，`gcc (Debian 14.2.0-19) 14.2.0`）：**
  - `go test -race -count=1 ./internal/peersync/... ./internal/safefs/... ./internal/streaming/...` → 全部通过（`internal/peersync` `91.443s`、`internal/safefs` `1.055s`、`internal/streaming` `1.904s`；退出码 `0`，`104.65s`，零数据竞争）。
- **隐私、脱敏与代码卫生审计（`e8406d4..HEAD`）：** `origin` 主机/端口在差异与已跟踪文件中均 `0` 命中；`0` 个禁止提交扩展名（`.db`、`.pem`、`.key`、`.jks`、`.env`、`.dev/`、`build/`）；`0` 处私有用户路径或私钥头；渲染界面与 `locales/` 中 `0` 处 `amane`；`Peach` 严格限定于 `Import*`、`SetupMoreImport*`、`HistoryImportedFrom("Peach")` 与 `Momo Peach` 强调色；核查 `internal/storage/sync.go` 中 `SyncMediaFile` 对内嵌 `identity.MediaFile` 字段 `DerivedFromSHA256`/`DerivedFromSyncFileID` 的遮蔽，确认零调用方读取空内嵌字段；统计 `locales/catalog_gen.go` 的 `1,091` 个生成消息函数中有 `179` 个在生产 Go 代码中未使用（计入测试后 `175` 个未使用），并记录 `locales/en.json` 中存在一对仅大小写不同的键（`PlayerPiP`/`PlayerPip`），未做不必要的多语言目录改写。
- **无头视觉冒烟检查（`ui.NewTester`，`1240×800`，PNG 保存于仓库外）：** 逐张复核 `setup-welcome.png`、`w08-backup-en-light.png`（`Sync` 空态）、`sync-paused-warning.png`（`#21` 暂停警告横幅，路径已脱敏并含目录恢复可读提示）、`w04-import-en-light.png`（导入第 2 步预览）、`w02-player-en-light.png`（播放器）、`refined-optimizer.png`（AV1 优化页展示友好 `NVENC AV1` 徽章）、`refined-sources.png`（来源页展示 `Additional catalogs`）、`w02-library-en-light.png` 与 `w02-workdetail-en-light.png`，无空白区域、重叠或原始内部术语。
- **环境说明与本轮未验证项：** Windows 宿主 `PATH` **未安装** `ffmpeg`/`ffprobe`（真实 FFmpeg 转码与 AV1 测试已跳过）。已安装 Android SDK（`android-34`..`android-37.2`）、NDK（`28.2.13676358`、`30.0.16248370`）、`adb` 与 JDK 21，但本轮**未执行** Android APK/AAB 构建。针对本次重设计仍待验证：Windows/macOS/Linux 原生实时桌面 GUI 与托盘渲染、原生 `x64` 硬件、其余 21 个包及完整 macOS/Linux `-race` 套件、双实体 PC 局域网与跨 OS Windows↔WSL2 实时同步、新版 Android APK 构建及实体手机/折叠屏/平板（含模拟器）测试、真实 `ffmpeg`/`ffprobe` 与独显硬编（`NVENC`/`QSV`/`AMF`）及 Windows `libvmaf`、外部线上 Fetch 上游实网测试，以及新一轮 GitHub Actions CI 运行。

2026-12-17 GitHub Actions CI 与 `v0.1.0` 发布（提交 `1fd011e`、`71557a6` 与 `v0.1.0`；Go `1.27.5` 与 MyGo `v1.0.0-beta.14` 已检查，版本不变）：
- **发布前审计与签名配置：** 通过全 6 目标 `CGO_ENABLED=0` `cmd/momo` 交叉编译、`gitleaks` 全历史扫描（21 个提交，0 泄漏）、`govulncheck`（`windows`/`darwin`/`linux`，0 可达漏洞）与全历史文件名/脱敏审计（0 命中）。添加公开 `github` 远端（`git@github.com:YuanZhe-99/Momo-MyGo.git`），在本地核验 Ed25519 更新密钥对与 `mygo.json` 匹配并通过 `keytool` 验证 Android PKCS12 keystore 与 macOS Apple Development `.p12` 密码后，配置全部 7 项 GitHub Actions 签名 Secret。
- **CI 修复（`71557a6`）与全量通过（运行 `50192729125`）：** 首次 CI 运行 `50190760493` 通过 6/8 任务并暴露三项 `internal/gui` 问题（无头 `-race` 测试中的空闲锁定时器竞争、macOS runner 长主机名将移动端 `AV1` 筛选芯片挤出 390 dp 视口、macOS VM 标准错误混入 CoreImage 二维码测试 `CombinedOutput()`）。在 `71557a6` 全部修复并于 WSL2 Debian ARM64 验证 `internal/gui` `-race` 零竞争通过（`49.8s`）后，CI 运行 `50192729125` **8/8** 全部通过（`Changes`、`Checks`、`Android (arm64-v8a)` 16 KB 页对齐 APK、`Test (ubuntu-24.04)` 含 `-race` 与 FFmpeg、`Test (ubuntu-24.04-arm)`、`Test (macos-latest)` 含 `-race` 与 FFmpeg 与 CoreImage 解码、`Test (windows-latest)`、`Test (windows-11-arm)`）。

2026-12-17 计划终审排查、自启动/无头与容器部署/CI 补齐及文档与 README 重写（基于 `8f15b53`，版本保持 `0.0.15`；Go `1.27.5` 与 MyGo `v1.0.0-beta.14` 已检查，版本不变）：
- **终审修复与回归测试：** 将桌面登录自启动（`internal/platform`）从 `--headless` 切换为 `--mygo-opened-at-login`，使登录启动静默驻留系统托盘/菜单栏并持有单实例锁；新增跨 GUI 与 `--headless` 模式的内核托管数据目录排他锁（`platform.LockDataDir`，Windows `LockFileEx` / Unix `flock` 锁定 `<dataDir>/momo.instance.lock`，含 `TestLockDataDirPreventsConcurrentInstanceAndReleasesCleanly`）；补齐 Windows/Linux 首次及第二实例 `momo://` 深链接参数转发并修复 `StartMinimized` 下 macOS `OnActivate` 点击程序坞恢复窗口；修复最小化至托盘启动时的后台常驻/更新/通知生命周期（`SetDesktopRuntime`）；为 `cmd/momo` 补齐 `--data-dir` / `MOMO_DATA_DIR`、`--remote-access`、`--peer-listen`、无头模式 `MOMO_AUTOPAIR_URI`、`SetRemoteAccess` 端口实时重绑及可选的 `>= 32` 字符纯内存 `MOMO_API_TOKEN`（`server.NewWithToken`，含 `TestNewWithTokenRejectsWeakAndHonorsStrongOperatorToken`）；在 Peach 迁移与元数据归档校验中统一采用 RFC 3986 只读 SQLite URI 转义（`storage.ReadOnlySQLiteDSN`，含 `TestReadPeachSQLiteSpecialCharsInPath`）；将全部界面错误提示统一接入 `uiErr` 路径/令牌脱敏（`TestUIErrRedactionAndLocalizedPINErrors`）；并新增 `.github/workflows/ci.yml`、`Dockerfile` 与 `.dockerignore`。
- **实测验证：** 通过 `gofmt`、`git diff --check`、`go vet ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`（645 条消息）、`go run ./tools/checkdocs`（`docs mirror: ok`）、Windows 11 ARM64 下全部 23/23 个含测试包（默认与 `CGO_ENABLED=0`）、WSL2 Debian ARM64 下 11/11 个核心/后端/平台包 `-race` 检测，以及真实 `momo --headless` 进程验证（同目录双进程互斥拒绝 + 内存 `MOMO_API_TOKEN` 请求 `/api/v1/status` 返回 `HTTP 200`），测试后已清理全部临时产物。

2026-12-17 MyGo `v1.0.0-beta.14` 升级与界面/文档细化（基于 `ba1ffd8`，版本保持 `0.0.15`；Go `1.27.5` 已检查不变；MyGo 已从 `v1.0.0-beta.13` 升级至 `v1.0.0-beta.14`）：
- **Windows 11 ARM64 检查、测试与截图复核：** 执行 `go tool mygo migrate-ui -write .`（6 个文件、0 处 TODO），`gofmt -l cmd internal tools locales`、`git diff --check`、`go vet ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`（`en`、`ja`、`zh-Hans`、`zh-Hant` 共 **645** 条消息）、`go run ./tools/checkdocs`（`docs mirror: ok`），以及默认与 `CGO_ENABLED=0` 下的 `go test -count=1 ./...` 均在全部 23/23 个含测试包通过（4 个无测试文件包：`cmd/momo`、`internal/androidhost`、`locales`、`tools/checkdocs`），覆盖 `TestWorkDetailTargetedFetchEditionScopingAndReset` 与扩充后的 `TestRemainingViewsAndHonestCredentialStatus`。人工视觉复核了 5 张 `ui.NewTester` `1240×800` PNG 渲染图（`WorkDetail` 定向获取面板 + 侧栏「媒体库」高亮 + 演员头像徽章 + 等宽时长、移除重复副标题后的设置 › 更新与诊断、带源媒体库选择与用户数据开关的备份本地归档卡片、AV1 优化器资源保护及来源页凭据徽章）。对编译产出的原生 `momo-windows-arm64.exe --profile dev-win-beta14` 进行了实时冒烟启动（`gui_alive=True`、`stderr_len=0`），随后结束进程并清理隔离配置目录。
- **6 目标 `CGO_ENABLED=0` 桌面交叉编译与 Android ARM64 构建：** `./cmd/momo` 全 6 目标编译通过——`windows/amd64`（`35.66 MB`）、`windows/arm64`（`32.62 MB`）、`linux/amd64`（`35.17 MB`）、`linux/arm64`（`32.57 MB`）、`darwin/amd64`（`35.33 MB`）、`darwin/arm64`（`32.97 MB`）；`go tool mygo build -debug -platform android/arm64` 生成 `momo-mygo-0.0.15.apk`（`28.16 MB`，`zipalign -c -P 16 4` 退出码 `0`）与 `momo-mygo-0.0.15.aab`（`14.34 MB`）。所有临时二进制、截图、隔离配置、`build/` 与 `.mygo/` 均在校验后清理。

2026-12-17 `0.0.15` 之后剩余事项补齐与验证（提交 `ba1ffd8`，基于 `6291611`，版本保持 `0.0.15`；Go `1.27.5` 与 MyGo `v1.0.0-beta.13` 已检查，版本不变）：
- **Windows 11 ARM64 检查与测试：** `gofmt -l cmd internal tools locales`、`git diff --check`、`go vet ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`（`en`、`ja`、`zh-Hans`、`zh-Hant` 共 **631** 条消息）、`go run ./tools/checkdocs`（`docs mirror: ok`），以及默认与 `CGO_ENABLED=0` 下的 `go test -count=1 ./...` 均在全部 23/23 个含测试包通过（4 个无测试文件包：`cmd/momo`、`internal/androidhost`、`locales`、`tools/checkdocs`），覆盖新增永久回归套件 `internal/backup/bundle_test.go`、`internal/fetch/complete_test.go`、`internal/optimizer/worker_test.go`、`internal/core/remaining_test.go` 与 `internal/gui/remaining_ui_test.go`。
- **WSL2 Debian ARM64 `-race`：** `go1.27.5 linux/arm64` 下 `go test -race -count=1` 在全部 10/10 个核心/后端包（`safefs`、`backup`、`optimizer`、`storage`、`peer`、`server`、`watcher`、`fetch`、`scanner`、`core`）零数据竞争通过（含 `media.db` v1→v9 迁移、`MOMOENC1` 流式加密、镜像删除 `.momo-trash/`、`ArchiveFileToPeer`、分布式 `RemoteRunner` 工作节点与 `PurgeExpiredRecoveries`）。
- **6 目标 `CGO_ENABLED=0` 桌面交叉编译与 Android ARM64 构建：** `./cmd/momo` 全 6 目标编译通过——`windows/amd64`（`35.67 MB`）、`windows/arm64`（`32.68 MB`）、`linux/amd64`（`35.19 MB`）、`linux/arm64`（`32.61 MB`）、`darwin/amd64`（`35.33 MB`）、`darwin/arm64`（`33.04 MB`）；`go tool mygo build -debug -platform android/arm64` 生成 `momo-mygo-0.0.15.apk`（`28.07 MB`，`zipalign -c -P 16 4` 退出码 `0`）与 `momo-mygo-0.0.15.aab`（`14.26 MB`）。所有临时二进制、`build/`、`.mygo/` 与辅助脚本均在校验后清理。

2026-12-17 Windows 11 ARM64、WSL2 Linux ARM64 与 Android 16 模拟器复验及跨平台缺陷修复（`0.0.14`
工作区，基于 `e9e7d7b`，Go `1.27.5`、MyGo `v1.0.0-beta.13`，临时使用便携 `jellyfin-ffmpeg 8.1.3-2`
`winarm64-clang-gpl`，含 `SVT-AV1 4.3.0`，测后已清理）：
- **Windows 11 ARM64 原生检查与 FFmpeg/mTLS 套件：** 通过 `gofmt`、`git diff --check`、
  `go vet ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`（`en`、`ja`、
  `zh-Hans`、`zh-Hant` 共 553 条消息）、`go run ./tools/checkdocs`，以及默认与 `CGO_ENABLED=0`
  下全部 23 个含测试包的 `go test -count=1 ./...`（4 个无测试文件包：`cmd/momo`、`internal/androidhost`、
  `locales`、`tools/checkdocs`）。将临时便携 `jellyfin-ffmpeg 8.1.3-2` 置于 `PATH` 后（Windows ARM64
  探测结果 `vmaf=false`、`ssim=true`、`av1HwDec=false`、`h264HwEnc=false`、`hevcHwEnc=false`，
  诚实优选 `libsvtav1`），全部 5 项真实 FFmpeg 与双节点端到端测试零跳过通过：
  `TestRealFFmpegMediaMatrixDirectPlayStreamAndLiveTranscode`、`TestRealFFmpegAV1Pipeline`
  （SSIM `0.9935`、节省 `82.8%`）、`TestRealFFmpegMultiPointAV1AndStreamPreservation`（SSIM `0.99`、
  节省 `78.4%`）、`TestTwoNodeMTLSFullMatrix` 与 `TestTwoNodeRealHeadlessOSProcessesMTLS`
  （双独立无头 `momo.exe` 进程）。5 万条业务基准：`load=5.487s`、`page1+500=593ms`、`fts=86ms`、
  `delta500=5ms`、`reconcile50k=1.48s`、`heapAlloc=24MiB`；goroutine 泄漏检查 `delta=+0`。
- **Windows 专属 NTFS、注册表与原生桌面实时窗口：** 新增并通过
  `TestWindowsRenameNoReplaceAndPathSemantics`（真实 NTFS `MoveFileExW` 原子移动、大小写冲突返回
  `os.ErrExist`、混合大小写盘符与斜杠的 `SamePath`/`PathWithinRoot` 及 SHA-256 校验
  `StageCopyNoOverwrite`）与 `TestWindowsAutostartRegistryRoundTripIsolatedAndSecretBounds`
  （仅在一次性测试键 `HKCU\Software\MomoMyGoTest-*` 往返验证，不触碰 `CurrentVersion\Run`，
  并校验 `SecretStore` 空键拒绝）。启动隔离配置 `momo.exe --profile dev-win-gui`（`1240×800`、
  96 DPI）并实拍确认 Mica 侧栏、Windows 系统强调色、无边框 4 pt 圆角主窗格、合成封面解码、
  `Ctrl+K` 命令面板、`Ctrl+,` 设置弹窗与 `Ctrl+Shift+B` 隐私模糊，同时完成 `ui.NewTester` 桌面截图核验。
- **WSL2 Debian ARM64 `-race` 检测与数据竞争修复：** 在 `go 1.27.5 linux/arm64`（`gcc`）下对 10 个
  核心/后端包（`safefs`、`backup`、`optimizer`、`storage`、`peer`、`server`、`watcher`、`fetch`、
  `scanner`、`core`）运行 `go test -race`。捕获并修复了 `internal/peer/transport.go` 中一处真实数据竞争：
  `go func() { _ = s.srv.Serve(tlsLn) }()` 在未持有 `s.mu` 时读取 `s.srv`，与 `Stop()` 将 `s.srv` 置空
  并发冲突（同时在 `internal/server/server.go` 中改为局部捕获 `srv`）。补充回归测试
  `TestServerImmediateStartStopNoRace`，复跑 `-race` 后 `internal/peer`、`internal/backup` 与
  `internal/server` 全部通过。
- **Android 16 ARM64 构建、模拟器实机联测与跨平台界面/P0-1 修复：** 构建出 16 KB 页对齐的
  `momo-mygo-0.0.14.apk` 与 `momo-mygo-0.0.14.aab`（`zipalign -c -P 16 -v 4` 通过，
  `res/xml/mygo_network_security.xml` 仅对 `localhost`/`127.0.0.1`/`::1` 放行明文，`QrScanActivity`
  为 `exported=false`）。在 `Pixel_9a_API_36`（`1080×2424`）通过 ADB reverse 连接隔离 Windows 节点时，
  捕获并修复了两项关键缺陷：P0-1 对称用户数据同步在 Android 端缺少本机 `CanSyncUserdata` 显式开关
  （已在移动端节点卡片补充按节点「同步用户数据」开关），以及多版本作品详情首次加载混合展示多个剪辑来源
  （已按当前选中版本严格过滤并在默认选中版本时重拉来源）；同步新增手机横屏 3–4 列网格、`fmtBytes`
  缓存体积展示、失效 `peerPerms` 清理、Android/桌面端 `momo://pair` 深链接路由（`routeDeepLink`）、
  Android `OnHide` 切后台自动落盘并暂停播放、命令面板 Windows/Linux `Ctrl+` 快捷键提示、设置遮罩
  （隐藏底层按钮避免重影与位移）及应用锁界面的 Windows 窗口控制按钮，以及托盘/设置跳转与关窗时的内嵌
  播放器进度落盘释放。重编并实机复验通过：`momo://pair` 深链接、Gboard 软键盘 Dock 隐藏/恢复、
  PC↔Android 双向收藏/评分同步且未共享库 `Hidden-Vault` 零泄露（`LEAK_IN_LIBRARY=0`、
  `LEAK_IN_FAVORITES=0`）、单版本来源隔离（`DEMO101_SOURCE_ROW_COUNT=1`）、Media3 1.5.1 直连与
  Windows FFmpeg 480p 实时转码（`CLEARTEXT=0`、`PlaybackException=0`、实帧渲染）、`.mkv` 离线保存、
  `2208×1840` 折叠屏双栏、`2424×1080` 横屏 4 列网格、应用锁 PIN 设置表单与撤销授权后缓存全清
  （`REMAINING_CACHE_FILES=0`）。
- **仍待验证 / 受硬件环境限制：** 原生 `x64` Windows/macOS/Linux 真机、物理双 PC 局域网、Windows 下
  `CGO_ENABLED=1` `-race`（当前 Windows 宿主未装 `gcc`）、Windows 高 DPI（>100%）与中文输入法交互实测、
  独显 AV1 硬编（`NVENC`/`QSV`/`AMF`）与 Windows `libvmaf`、实体 Android 手机/折叠屏/平板（相机扫码、
  生物识别弹窗、正式 keystore 签名）、macOS 正式公证，以及外部线上 Fetch 上游实网测试。

2026-12-17 macOS 原生迁移、0.0.14 二次审查 P0 修复与第一至七阶段验证（`0.0.14` 工作区，Go `1.27.5`、MyGo
`v1.0.0-beta.13`）在真实 Apple M1（`macOS 27.2.1` `arm64`、Metal 4、2560×1600 Retina、Homebrew
`ffmpeg 9.1_1`，含 `libsvtav1 4.3.0`、`libdav1d 1.5.5`、`libvmaf 3.2.1` 与 VideoToolbox）上完成：
- **0.0.14 二次审查三项 P0 修复（先复现后通过 `-race` 永久回归保护）：**
  - P0-1（`userdata_p0_test.go`）：4 条用户数据同步路径对称执行按库授权过滤，`userdata.db` 升级至 v4
    保存作用域与权限版本游标，`OwnedMediaLibraryIDs` 排除 `offline_cache`。
  - P0-2（`metadata_backup_p0_test.go`）：基于白名单实现单库 `metadata_only` 导出/导入
    （`ExportLibraryMetadataSnapshot` / `ImportLibraryMetadataSnapshot`），使用 `VACUUM INTO`、
    可移植 `root://N` 路径、精确关联资源、FTS5 重建与 `RestoreMetadataBundle`。
  - P0-3（`recovery_p0_test.go`、`safefs_p0_test.go`）：基于 SHA-256/文件大小/数据库校验的 AV1 崩溃恢复
    （冲突保留双方并标记 `needs_attention`）与跨平台原子防覆盖重命名（macOS `RENAME_EXCL`、Linux
    `RENAME_NOREPLACE`、Windows `MoveFileExW` 及 `O_CREATE|O_EXCL` 回退）。
- **macOS 原生运行、桌面界面与打包：** 实机运行 Retina 窗口逐屏核对全部 26 份 `design/*.html`（首次引导、
  首页、媒体库网格/列表/批量操作、作品详情、AVPlayer 实时解码及切页自动落盘并释放解码器、`⌘K` 命令面板、
  节点与经 Apple CoreImage 校验可扫的 ISO/IEC 18004 二维码配对弹窗、探索、收藏、历史、审核、整理 Dry Run、
  来源、带 RootMappings 的导入、备份、AV1 真实探针、任务中心、带实时搜索的设置页、深浅色与隐私模糊）；
  四语言 ARB 共 553 条消息（`mygo i18n check -generated`）；基于 `packaging/icon.png` 构建 `Momo MyGo.app`
  （20.6 MB arm64）并通过 `codesign -vv --deep --strict`；LaunchAgent `.plist` 通过 `plutil -lint`；
  验证 APFS 大小写不敏感、NFC/NFD、CJK/空格、符号链接越界阻断与离线卷保留（`internal/scanner/macos_fs_test.go`）。
- **真实 FFmpeg 9.1、播放与永久 AV1（`real_av1_matrix_test.go`、`media_matrix_test.go`）：** Apple M1 诚实探测
  严格区分 VideoToolbox H.264/HEVC（`HasH264HWEncode=true`、`HasHEVCHWEncode=true`）与不支持的 AV1 硬解/硬编
  （`HasAV1HWDecode=false`），优选 `libsvtav1` 10-bit；3 时间点 VMAF 99.09 / -78.5% 体积节省，完整保留
  视频+双音轨+SRT 字幕且按字节验证 `RestoreOriginal`；实测 Direct Play Range、Direct Stream 与 480p/720p
  实时转码并确认原文件 SHA-256 零改动。
- **双节点双向 TLS 1.3 与第五阶段稳定性（`two_node_e2e_test.go`、`phase5_db_scale_test.go`、
  `phase5_stability_test.go`）：** 完整双节点及双独立 OS 进程（`momo --headless`）双向 TLS 1.3 矩阵；
  三库 v1→最新完整升级链；5 万条业务基准（`load=2.305s`、`reconcile50k=416ms`、`heapAlloc=20MiB`）；
  `streaming.Manager` 按对端复用固定证书连接池与 `Node.Close()` 取消运行中任务后实测 `delta=+0` goroutines；
  参考 Peach 补全并契约单测 Fetch 适配器（amane 29 厂商域路由、FC2 纯数字 ID、AVBase `__NEXT_DATA__`、
  StashDB/ThePornDB 凭据回退、Gfriends `Filetree.json` TTL 缓存、演员向 `people` 传播）；完成全部 6 目标桌面交叉编译。
- **留待 Windows/Android 端或受硬件限制项：** Windows 与 Android 端复验（当前 Mac 未安装 Android SDK）、
  物理双 PC 局域网、Intel `x64` 原生 macOS/Windows/Linux、独显硬件 AV1 编码器（`NVENC`/`QSV`/`AMF`）以及外部线上 Fetch 上游实网测试。

2026-12-17 实现审查后全面修复（第一至七阶段，`0.0.13` 工作区，Go `1.27.5`、MyGo
`v1.0.0-beta.13`）在 Windows 11 ARM64、WSL2 Debian ARM64 与 Android 16 ARM64 模拟器
（`Pixel_9a_API_36`）上完成验证：
- 全量 Go/MyGo 检查：`gofmt`、`go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...`
  （22 个含测试包，新增 `safefs`、AV1 优化恢复、跨卷整理提交顺序、备份 5 模式/限速/去重/恢复演练、
  按库与按作品作用域授权、SQLite 连接池外键/`busy_timeout` 与复合外键、扫描原位换片及无 NFO 重扫
  保元数据、迁移幂等、全部 9 项同步一致性缺陷、播放/转码能力档位、Fetch 适配器、文件监听与任务取消、
  应用锁以及移动端交互与软键盘 Dock 回归测试）、`go tool mygo vet .`、
  `go tool mygo i18n check -generated`（`en`、`zh-Hans`、`zh-Hant`、`ja` 共 373 条消息）、
  `go run ./tools/checkdocs`，以及 6 目标桌面端 `CGO_ENABLED=0` 交叉编译（`windows`/`linux`/
  `darwin` × `amd64`/`arm64`）。
- 真实双内核双向 TLS 1.3 联测（Windows 11 ARM64 <-> WSL2 Debian ARM64）：配对、授权前 0 条、
  跨 500 条未共享隐藏条目同步（`WSL-001`、`WSL-002`）、HTTP 206 字节范围串流与实测 RTT
  （148–175 ms）、标题修改增量刷新、新增共享库回填、仅浏览库禁止播放、撤权清理及 501 条分页用户数据
  推送（`wsl-op-501`）。
- 真实 Android 16 ARM64 模拟器实测（`momo-mygo-0.0.13.apk`，已核实发布版 `mygo_network_security.xml`
  仅放行 `localhost`/`127.0.0.1`/`::1` 明文，且 `android.hardware.camera*` 均为 `required="false"`）：
  基于 `ui/mobile` 重做 Material 3 Expressive 外壳（修复双重叠加 `SafeArea` 内边距导致的 Dock 栏飞跑，
  IME `> 120 dp` 时自动隐藏）、冷启动 1088 ms、大小写不敏感 `momo://` 回车配对、索引与封面解码、
  `AV1` 筛选、经回环代理的 Media3 1.5.1 远程 H.264 播放（`CLEARTEXT_HITS=0`、`PlaybackException=0`，
  修复 `ms.exo != nil` 原生视图挂载后渲染出真实解码画面）、`.mkv` 离线保存保留容器后缀并通过
  SHA-256 校验、收藏、移动端专属设置页及 `2208x1840` 折叠屏双栏布局。
- 仍待验证 / 受环境限制项：macOS 原生真机（`amd64`/`arm64`）、Windows/Linux `x64` 原生真机、
  双实体 PC 局域网（脱离 WSL2 网络与 ADB 反向转发）、实体 Android 手机/折叠屏/平板与真机相机扫码、
  实时 FFmpeg 480p/720p 转码管道实跑（当前主机 PATH 未安装 `ffmpeg`/`ffprobe`；此前 7.1.4/7.1.6 探针
  仅验证编码器可用性）、独显硬件 AV1 编码器（`NVENC`/`QSV`/`AMF`）与 `libvmaf`，以及外部线上 Fetch
  元数据上游（适配器默认关闭且标记 `unverified`，当前仅通过本地模拟 HTTP 服务单测）。

2026-12-16 [0.0.13 实现审查](implementation-review.md) 记录了 Windows 11 ARM64、Debian WSL2 ARM64 和 Android 16 ARM64 模拟器联测，包括此前工作流检查遗漏的条件。早期记录描述各次实验，当前验收状态见 [ROADMAP.md](../../ROADMAP.md)。

2026-12-16 工作流 06（分布式全局媒体库）在 Windows 11 ARM64 与 WSL2 Debian ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`，以及覆盖跨节点去重、私有库隔离、按需元数据缓存、零路径远程详情、分布式全文搜索、离线保留、增量 `afterSeq` 追赶与撤销清理的 `TestGlobalCatalogSyncDedupPermissionsOfflineAndRevoke`）及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 05（PC 节点互联）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及节点管理、配对弹窗与按库权限矩阵 PNG 渲染核对），并完成了 **Windows 11 ARM64 原生进程与 WSL2 Debian ARM64 原生进程的真实双节点双向 TLS 1.3 实测**（一次性 6 位配对码、证书指纹固定、认证探活与撤销后立即 `403`；属 WSL2 虚拟化网络，双实体 PC 局域网仍待第二台真机）以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 04（联合数据迁移）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带时间轴保护预览的数据迁移 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.4`）与 `migrate.test`，完成 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 03（自动化管理）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及待审核、文件整理、元数据来源与脱敏任务中心 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`（`0.0.3`）、`organize.test`、`fetch.test`、`watcher.test`、`server.test` 以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 02（本地媒体库）在 Windows 11 ARM64 上完成验证（`gofmt`、`go vet`、`go test ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及带真实封面渲染的媒体库、探索、带 NFO 冲突保护的详情页与播放器 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless` 扫描、实体与 NFO 接口以及 6 目标 `CGO_ENABLED=0` 交叉编译。

2026-12-16 工作流 01（工程与数据基线）在 Windows 11 ARM64 上完成验证（`go vet`、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`、`go tool mygo i18n check -generated`、`go run ./tools/checkdocs`，以及首次引导、深浅色首页、Momo 桃红强调色与设置页 PNG 渲染核对），并在 WSL2 Debian ARM64 上实测运行了 `momo --headless`。

2026-12-16 [上游核验](upstream.md)在 Windows 11 ARM64（SQLite `v1.64.0`、MyGo 视频与 `reader_windows.go` 根因分析、FFmpeg `7.1.4` `libsvtav1`/`av1_amf` 与隔离的 Jellyfin `12.4.0` 实测服务）和 Debian WSL2 ARM64（Peach `0000`–`0060` 全部 61 份迁移与 FFmpeg `7.1.6`）上完成。尚未进行 macOS 真机或双实体 PC 局域网测试。

2026-12-16 在 Windows 11 ARM64 的 Chromium 中核查了 `design/` 全部 26 份界面稿：所有页面无控制台报错与未渲染图标，在 Windows/macOS、浅色/深色、侧栏/窄栏/顶栏、系统蓝/桃红及隐私模糊模式下均无溢出，并完成了桌面、托盘、播放器、首次引导、应用锁与 Android 手机/折叠屏视图的截图检查。
