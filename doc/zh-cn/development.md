# 开发指南

Momo MyGo 支持在 **Windows**、**macOS** 与 **Linux**（`x64` 与 `ARM64`）开发机上原生编译运行，支持在 Linux 服务器 / NAS / Docker 上无界面构建部署（`CGO_ENABLED=0`），并支持交叉编译 **Android（`arm64-v8a`）** 客户端。

## 环境要求

- **Go 1.27.5+**（见 `go.mod`）。MyGo CLI（`v1.0.0-beta.20`）已声明为 Go tool 依赖，直接通过 `go tool mygo …` 调用，无需单独全局安装。
- **桌面图形界面构建依赖**：
  - **Windows**（`x64` / `ARM64`）：标准 `CGO_ENABLED=0` 编译与单测无需 C 编译器；仅在打包独立 `.exe` 安装程序时需安装 NSIS（`makensis`）。
  - **macOS**（Apple silicon / Intel，macOS 14+）：Xcode Command Line Tools（`xcode-select --install`）。
  - **Linux**（`x64` / `ARM64`）：GTK 4.14 或更高版本开发包。运行时按需加载 WebKitGTK 6.0（`libwebkitgtk-6.0-4`）以支持内嵌浏览和网站播放（`mygo.json` 保持 `linux.webview: false` 以避免引入强制软件包依赖；传入 `-tags mygo_nowebview` 构建标签可完全移除网页视图支持）。
- **Android 构建依赖**（`arm64-v8a`）：JDK 17、Android SDK（Platform 36、Build Tools `36.0.0`）、Android NDK `29.0.14206865`（配置 `ANDROID_HOME` 与 `ANDROID_NDK_HOME`）、Rust（`stable` 与 `aarch64-linux-android` 目标）、`protobuf-compiler`、`libclang`、Bash 与 Python 3。
- **可选运行时媒体工具**：在 `PATH` 中安装 `ffmpeg` 与 `ffprobe`，用于运行实时转码、无损重封装与永久 AV1 编码实测用例。
- **无界面节点访问网站**需要可正常启用沙箱的 Chromium、Chrome 或 Edge。Linux 上的可执行文件须位于 `PATH` 中。Docker 镜像已安装 Chromium 及其沙箱。设置 `MEDIACORE_TEST_BROWSER=1` 后运行 `go test -count=1 -run TestHeadless github.com/YuanZhe-99/MyGo-MediaCore/mediagui`，可实测已安装的浏览器。

## 验证命令

日常增量开发时请保持 Go 编译与测试缓存温热，优先运行受影响包的最小测试集（例如 `GOWORK=off go test -p 1 ./internal/momo/gui`），仅在确需全量冷跑时使用 `-count=1`。提交改动前，请在仓库根目录设置 `GOWORK=off` 并完整执行以下本地验证门禁：

```bash
export GOWORK=off
gofmt -l cmd internal tools locales
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo generate
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs
python3 -B -m unittest discover -s packaging/android
python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'
```

在 PowerShell（`pwsh` 或 Windows PowerShell）环境下，还应校验当前解析的 `MyGo-Network` 与 `MyGo-MediaCore` Android Kotlin 桥接契约一致：

```powershell
$env:GOWORK = 'off'
./tools/check-androidbridge.ps1 `
  -NetworkRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-Network) `
  -MediaRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-MediaCore)
```

当本机已安装 `ffmpeg` 与 `ffprobe` 时，还可直接运行已解析 `MyGo-MediaCore` 模块中的真实 FFmpeg 串流与 AV1 测试套件：

```bash
go test -mod=readonly -count=1 -v -run '^TestRealFFmpeg' \
  github.com/YuanZhe-99/MyGo-MediaCore/optimizer \
  github.com/YuanZhe-99/MyGo-MediaCore/streaming
```

## 共享模块协作与校验

Dependabot 每周检查 GitHub Actions 与 Go 模块更新。升级 MyGo 时，先使用 `go tool mygo migrate-ui .` 预览迁移建议，并在合并前核验受影响视图的实际交互行为。

Momo MyGo 在 `go.mod` 中消费已正式发布的 `MyGo-MediaCore`、`MyGo-Network` 与 `MyGo-UI` 版本。跨仓联调时请在父级工作区目录使用外部 `go.work`（例如执行 `go work init ./Momo-MyGo ./MyGo-MediaCore`）——切勿在 `go.mod` 中提交 `replace` 指令，并始终以 `GOWORK=off` 独立校验发行构建：

```bash
export GOWORK=off GOFLAGS=-mod=readonly
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' \
  github.com/YuanZhe-99/MyGo-MediaCore \
  github.com/YuanZhe-99/MyGo-Network \
  github.com/YuanZhe-99/MyGo-UI
GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -deps ./cmd/momo
```

提交 `go.mod` 与 `go.sum` 前，所有共享模块的 `Replace` 字段输出均必须为 `<nil>`。

可用 `go version -m` 检查可执行文件实际使用的 `MyGo-MediaCore`。播放器通过 `Manager.PlaybackProgress` 识别传输中断，Fetch 通过 `Node.RecheckFetchInBrowser` 在用户授权的原会话内读取元数据，使用 `mediagui.VerificationSessions` 清理过期的闲置会话。`Client.SetPageGuard` 在导航时执行站点语言规则。直放超时、输出画质评分和转码分片时长限制由共享模块实现。运行 `TestVerifiedBrowserContinuation` 可核对搜索页和详情页先后要求验证时的续接行为，`TestVerifiedSiteAcrossWorks` 覆盖跨作品独立请求、再次验证和应用锁。

Android 构建以实际解析到的 `androidhost/kotlin/build.gradle.kts` 为准，该文件声明 Media3 `1.11.2`、WebKit `1.18.0` 和 Window `1.5.1`。在设备上测试 `PlaybackUpdate.WaitingForMedia` 和 `SiteView.ReadVerification` 前，请核对原生绑定并用 Gradle 编译 Kotlin 库。

- **在线浏览与网站播放**。通用的源站策略校验、登录状态保存、隔离会话管理与播放流中继位于 `MyGo-MediaCore/online/web`，原生浏览器视图与内嵌网站播放器的生命周期位于 `MyGo-MediaCore/mediagui`（详见上游 [`online-adapters.md`](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/v0.7.2/doc/zh-cn/online-adapters.md) 契约）。`internal/momo/webmedia` 负责站点域名、路由与选择器，`internal/momo/gui` 负责偏好设置与本地化视图。条目标识仅用于原站点，临时串流地址仅保存在内存中。
- **元数据补全与在线浏览 / 资源检索隔离**：在线功能与 `internal/momo/providers` 元数据补全严格分开。浏览栏目无需输入关键词，提交搜索则要求输入非空；切换来源或关闭页面时立即取消过时请求。播放前须核验来源授权、有效期、重定向与播放器支持能力；磁力候选需经独立复核并由用户确认目标媒体库后，再进入常规下载权限与来源校验；检索词、完整临时地址与凭据绝不写入 `catalog.db`、同步记录或诊断包。

## 本地运行与打包

```bash
# Desktop GUI against an isolated development profile (Momo-MyGo-dev)
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Headless daemon on an ephemeral loopback API port
MOMO_MYGO_PROFILE=dev go run ./cmd/momo --headless --listen 127.0.0.1:0

# Package for the current desktop OS and architecture
go tool mygo build .

# Build and verify the unified Android ARM64 package (append -debug for local debug signing)
bash packaging/android/build.sh

# Build the headless Linux / NAS Docker image
docker build -t momo-mygo:local .
```

`packaging/android/build.sh` 负责构建并校验统一的 Android ARM64 发行包（`Momo-MyGo-<version>-android-arm64.{apk,aab}` 与 `-sources.tar`）：
- 通过 `go list` 定位只读模块缓存中的 `MyGo-MediaCore/download`，将 `libaria2c.so`（`aria2 1.37.0`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`）编译至可写的 `build/full/jniLibs`（`MEDIA_JNI_LIBS` / `MEDIA_ARIA_JNI`），通过 `packaging/android/sources.sh` 打包对应的 GPL / LGPL / Apache / zlib 开源源码归档，调用 `go tool mygo build -platform android/arm64`，再由 `packaging/android/verify.py` 逐字节核对 `libaria2c.so` 与 `libeasytier_ffi.so`、检查全部三个 ARM64 `.so`（`libmygoapp.so`、`libaria2c.so`、`libeasytier_ffi.so`）的 16 KB ELF `PT_LOAD` 段对齐，并通过 `aapt2 dump xmltree` 校验合并后的 `AndroidManifest.xml`（`MyGoIdentityProvider` 与 `<queries>`），最后执行 `zipalign -c -P 16 4` 与 `apksigner verify`。
- 关于 CI 流水线任务划分、自建运行器路由、Linux 宿主 Darwin 二进制辅助验证（`macos-under-linux.yml`）以及 `.github/distribution.json` 发布产物分拣规范，详见 [security-and-packaging.md](security-and-packaging.md)。

## 界面设计稿与测试原则

- **界面视觉核验**：界面预览统一使用虚构合成数据，对照 [interface.md](interface.md) 检查导航栏切换、浅色与深色主题、模糊封面以及 [Android 自适应布局](mobile-client.md)。
- **契约与并发回归准则**：
  - 使用匹配的共享模块运行 `go test -count=1 -run '^(TestPairedOnlineFavorites|TestOnlineFavoriteSourcePolicy)$' ./internal/momo`。两个节点通过真实回环监听器和固定指纹的双向 TLS 通信，分别测试桌面与移动设备身份。用例覆盖无媒体库导入、变更通知、离线操作、重连、取消收藏、旧配对拒绝及来源校验。移动设备身份用于验证协议行为。Android 界面和生命周期需另行在设备上检查。
  - 在 `MyGo-MediaCore` 中运行 `GOWORK=off go test -count=1 -run OnlineFavorite ./storage ./backup`，检查个人数据库升级、并发操作、重复和过期操作、权限过滤、旧设备兼容性以及撤销配对后迟到的响应。
  - 优先采用表驱动测试覆盖产品核心契约、安全边界、番号标准化、时间轴与版本匹配、路径模板渲染、目录 / 文件 / 用户数据多机同步收敛、异常熔断保护以及数据库迁移与回退。
  - 刷新合并回归测试将后台工作线程准入与界面接收结果解耦（首次读取期间连续发起 100 次重叠刷新请求，最多只允许执行一次初始读取加一次尾随补读）。双节点断点续传测试在观测到部分字节落盘后取消任务、核验 `.momo-staging` 保留的分块文件、恢复传输后逐字节比对完成文件与原始样本。
  - 每个缺陷修复均须附带回归测试；涉及推进时间的运行态节点测试将可控时钟 `syncTestClock.Now` 传入 `Open` 并通过 `Advance` 推进（确保文件监听器与后台任务共享无竞态时钟）；修改多节点协议与同步逻辑时在支持竞态检测的平台上执行 `go test -race -run '^TestTwoNode' ./internal/momo`；测试夹具严格仅使用合成或拥有合法许可的样本（绝不包含真实商业影片标题、封面或个人路径）。
  - 不编写耦合具体界面文案或私有内部字段的脆弱测试（四语种文案完整性由 `go tool mygo i18n check -generated` 统一把关）。
