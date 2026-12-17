# 开发指南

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
go tool mygo build -platform android/arm64 .

# Headless Linux / NAS Docker image (same PC Core, CGO_ENABLED=0)
docker build -t momo-mygo:local .
```

## 界面设计稿

在浏览器中打开 `design/index.html`。每个页面均为共享 `design/momo.css` 与 `design/frame.js` 的独立 HTML，底部预览栏可切换页面、系统样式、深浅色、导航布局、强调色与隐私模糊。设计稿仅作视觉、布局、措辞与状态参考，而非正式代码。
