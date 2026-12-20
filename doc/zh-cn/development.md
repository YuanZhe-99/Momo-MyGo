# 开发指南

Momo 使用 `github.com/YuanZhe-99/MyGo-UI` 的 `v0.1.1` 和 `github.com/YuanZhe-99/MyGo-MediaCore` 的 `v0.1.2`。新克隆只需下载 Go 模块。跨仓开发可用仓外工作区，验证应用前应将其关闭。早期缓存演练范围见[平台说明](platform-notes.md)。

## 校验已发布模块

在 Linux 的干净检出目录执行下列命令。两个模块的路径都应位于 `GOMODCACHE` 下，且均无替换。`go mod verify` 检查已下载的文件。最后三条命令关闭模块下载，验证缓存中的包。

```bash
export GOWORK=off GOFLAGS=-mod=readonly
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' github.com/YuanZhe-99/MyGo-MediaCore github.com/YuanZhe-99/MyGo-UI
GOPROXY=off go test -count=1 ./internal/momo ./internal/momo/gui -run '^Test(LegacyIdentityVectors|LegacyDuplicateJSON|Download.*|CenteredDesktopPages|MobileBackgroundAndBackFlushOnce)$'
GOPROXY=off GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -deps ./cmd/momo
GOPROXY=off GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -tags=store -deps ./cmd/momo
```

## 环境要求

- `go.mod` 中指定的最新 Go 稳定版（`1.27.5`）。MyGo 以 Go tool 依赖形式管理（`go tool mygo …`），保持最新标签（`v1.0.0-beta.14`）。
- 任意现代浏览器，用于查看 `design/` 静态界面稿（支持 `file://` 直接打开）。

## 常用命令

```bash
gofmt -l cmd internal tools locales
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo generate
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs           # doc/en-us and doc/zh-cn mirror each other
```

## 运行与打包节点

```bash
# Desktop GUI (isolated development profile)
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Headless single-node daemon (same Go Core and loopback /api/v1 server)
MOMO_MYGO_PROFILE=dev go run ./cmd/momo --headless --listen 127.0.0.1:0

# Production package for the host platform or Android ARM64
go tool mygo build .
bash packaging/android/build.sh full
bash packaging/android/build.sh store

# Headless Linux / NAS Docker image (same PC Core, CGO_ENABLED=0)
docker build -t momo-mygo:local .
```

在 Linux 上设置 `ANDROID_HOME` 和 `ANDROID_NDK_HOME`。CI 安装 SDK 36、Build Tools 36.0.0 和 NDK 29.0.14206865。开发构建在命令末尾追加 `-debug`。MyGo 从 Android 依赖图发现 `androidhost`、`download/transferhost` 和 `mobile/androidstyle`。发布的模块必须带有与接口一致的 Go 和 Kotlin 生成绑定。MyGo 将缓存中的 Kotlin 工程复制到可写的 Gradle 目录。

默认 `full` 渠道通过 `go list` 定位 MediaCore，再用 Bash 调用其只读构建脚本。应用提供可写的 `build/aria-sources` 和 `build/full/jniLibs` 目录。`MEDIA_ARIA_JNI` 让 Gradle 和包校验程序使用同一个原生程序输入。设置此变量后，校验程序逐字节比对两个包中的 `libaria2c.so`。`store` 设置 `-tags=store`，即使已有 full 构建也会排除该程序。两渠道均检查原生条目、ELF 对齐、APK ZIP 对齐和 APK 签名，再将包复制到 `build/channels`。full 还生成对应的源码包。无需 SDK 即可运行 `python3 -B -m unittest discover -s packaging/android` 测试包校验程序。

## 界面设计稿

在浏览器中打开 `design/index.html`。每个页面均为共享 `design/momo.css` 与 `design/frame.js` 的独立 HTML，底部预览栏可切换页面、系统样式、深浅色、导航布局、强调色与隐私模糊。设计稿仅作视觉、布局、措辞与状态参考，而非正式代码。
