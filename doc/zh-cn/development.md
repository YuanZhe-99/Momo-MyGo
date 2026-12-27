# 开发指南

Momo MyGo 支持在 **Windows**、**macOS** 与 **Linux**（`x64` 与 `ARM64`）开发机上原生编译运行，支持在 Linux 服务器 / NAS / Docker 上无界面构建部署（`CGO_ENABLED=0`），并支持交叉编译 **Android（`arm64-v8a`）** 客户端。

## 环境要求

- **Go 1.27.5+**（见 `go.mod`）。MyGo CLI（`v1.0.0-beta.17`）已声明为 Go tool 依赖，直接通过 `go tool mygo …` 调用，无需单独全局安装。
- **桌面图形界面构建依赖**：
  - **Windows**（`x64` / `ARM64`）：标准 `CGO_ENABLED=0` 编译与单测无需 C 编译器；仅在打包独立 `.exe` 安装程序时需安装 NSIS（`makensis`）。
  - **macOS**（Apple silicon / Intel，macOS 14+）：Xcode Command Line Tools（`xcode-select --install`）。
  - **Linux**（`x64` / `ARM64`）：GTK 3 开发头文件与用于系统托盘的 `libayatana-appindicator3-1`（无需 WebKitGTK）。
- **Android 构建依赖**（`arm64-v8a`）：JDK 17、Android SDK（Platform 36、Build Tools `36.0.0`）、Android NDK `29.0.14206865`（配置 `ANDROID_HOME` 与 `ANDROID_NDK_HOME`）、Rust（`stable` 与 `aarch64-linux-android` 目标）、`protobuf-compiler`、`libclang`、Bash 与 Python 3。
- **可选运行时媒体工具**：在 `PATH` 中安装 `ffmpeg` 与 `ffprobe`，用于运行实时转码、无损重封装与永久 AV1 编码实测用例。

## 验证命令

提交改动前，请在仓库根目录完整执行以下本地验证门禁：

```bash
gofmt -l cmd internal tools locales
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo generate
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs
python3 -B -m unittest discover -s packaging/android
```

刷新回归测试将后台读取与界面接收结果分开验证。首次读取期间连续请求刷新 100 次，只允许在本次读取结束后追加一次读取。双节点续传测试在确认文件已部分传输时取消任务，检查暂存文件，恢复传输后逐字节对比最终文件和原始样本。

如果测试需要在节点运行期间推进时间，请将 `syncTestClock.Now` 传给 `Open`，并调用 `Advance` 推进时钟。测试写入元数据或更新播放记录时，文件监视器和后台任务也可能读取时钟。在支持 Go 竞态检测的平台上，可运行 `go test -race -run '^TestTwoNode' ./internal/momo` 检查双节点用例。

当本机已安装 `ffmpeg` 与 `ffprobe` 时，还可直接运行已解析 `MyGo-MediaCore` 模块中的真实 FFmpeg 串流与 AV1 测试套件：

```bash
go test -mod=readonly -count=1 -v -run '^TestRealFFmpeg' \
  github.com/YuanZhe-99/MyGo-MediaCore/optimizer \
  github.com/YuanZhe-99/MyGo-MediaCore/streaming
```

## 共享模块协作与校验

Momo MyGo 以标准版本化 Go 模块方式依赖 [`github.com/YuanZhe-99/MyGo-MediaCore`](https://github.com/YuanZhe-99/MyGo-MediaCore)（`v0.4.0`）、[`github.com/YuanZhe-99/MyGo-Network`](https://github.com/YuanZhe-99/MyGo-Network)（`v0.3.2`）与 [`github.com/YuanZhe-99/MyGo-UI`](https://github.com/YuanZhe-99/MyGo-UI)（`v0.3.1`）。全新克隆仓库直接通过模块缓存即可构建，无需同级目录或本地 `replace`。多仓联调时请在仓库外部使用独立的 `go.work`，并在最终验证前关闭工作区（`GOWORK=off`）：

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

[在线服务适配器指南](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/v0.4.0/doc/zh-cn/online-adapters.md)说明了预留的 `online` 接口。宿主可按需实现 `Searcher`、`PlaybackResolver` 和 `MagnetSearcher`，分别用于查找内容、解析用户选定的播放源和单独检索磁力链接。当前应用没有注册来源，也没有对应的网络请求、界面入口或自动下载。检索使用来源内标识，临时地址只保存在内存中。锁定、退出或切换账号时取消请求并清除临时结果。

后续实现应与 `internal/momo/providers` 的元数据补全分开。授权检查由宿主按来源执行。播放前检查有效期、重定向和播放器支持。磁力候选需要单独预览并由用户确认目标媒体库，再走原有下载权限与来源校验。不得将检索词、完整地址或凭据写入目录、同步记录或诊断包。

提交 `go.mod` 与 `go.sum` 前，所有共享模块的 `Replace` 字段输出均必须为 `<nil>`。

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
- 通过 `go list` 定位只读缓存中的 `MyGo-MediaCore/download`，将 `libaria2c.so`（`aria2 1.37.0`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`）编译至可写的 `build/full/jniLibs`（`MEDIA_JNI_LIBS` / `MEDIA_ARIA_JNI`），通过 `packaging/android/sources.sh` 打包对应的 GPL / LGPL / Apache / zlib 开源源码归档，调用 `go tool mygo build -platform android/arm64`，再由 `packaging/android/verify.py` 逐字节核对 `libaria2c.so` 与 `libeasytier_ffi.so`、检查全部三个 ARM64 `.so`（`libmygoapp.so`、`libaria2c.so`、`libeasytier_ffi.so`）的 16 KB ELF `PT_LOAD` 段对齐，并通过 `aapt2 dump xmltree` 校验合并后的 `AndroidManifest.xml`（`MyGoIdentityProvider` 与 `<queries>`），最后执行 `zipalign -c -P 16 4` 与 `apksigner verify`。

## 界面设计稿与测试原则

- **HTML 界面参考稿（`design/`）**：直接在任意浏览器打开 `design/index.html`（支持 `file://` 本地协议）。各页面为共享 `design/momo.css` 与 `design/frame.js` 的独立 HTML，底部预览栏可实时切换页面、操作系统外壳、深浅色主题、侧边栏 / 图标栏 / 顶部选项卡布局、强调色与模糊封面状态。
- **测试编写原则**：
  - 优先采用表驱动测试覆盖产品核心契约、安全边界、番号标准化、时间轴与版本匹配、路径模板渲染、目录 / 文件 / 用户数据多机同步收敛、异常熔断保护以及数据库迁移与回退。
  - 每个缺陷修复均须附带复现该问题的回归测试；涉及时间的逻辑使用可控时钟；测试夹具仅允许使用合成或拥有合法许可的样本（绝不包含真实商业影片标题、封面或个人路径）。
  - 不编写耦合具体界面文案或私有内部字段的脆弱测试（四语种文案完整性由 `go tool mygo i18n check -generated` 统一把关）。
