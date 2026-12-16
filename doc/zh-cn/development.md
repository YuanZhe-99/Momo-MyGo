# 开发

## 环境要求

- `go.mod` 中指定的最新 Go 版本（较旧的 Go 会自动下载）。MyGo 是 Go 工具依赖（`go tool mygo …`），
  使用其最新标签。
- 浏览器，用于查看 `design/` 中的界面稿（`file://` 即可）。

## 命令

```bash
gofmt -l cmd internal tools
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs           # doc/en-us and doc/zh-cn mirror each other
```

`go tool mygo vet .` 与 `go tool mygo i18n check` 在界面与其字符串目录存在后适用。构建、运行与
打包命令随第一批应用代码加入本页。

## 界面稿

在浏览器中打开 `design/index.html`。每个界面是独立的 HTML，共用 `design/momo.css` 与
`design/frame.js`；页面底部的评审栏可切换页面、系统、主题、导航方式、强调色与隐私模糊。界面稿是布
局、措辞与状态的参考，不是代码。
