# Development

## Requirements

- The latest Go release, named in `go.mod` (an older Go downloads it automatically). MyGo is a Go
  tool dependency (`go tool mygo …`) at its latest tag.
- A browser for the interface drafts in `design/` (`file://` works).

## Commands

```bash
gofmt -l cmd internal tools
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs           # doc/en-us and doc/zh-cn mirror each other
```

`go tool mygo vet .` and `go tool mygo i18n check` apply once the interface and its catalogs
exist. Build, run and packaging commands join this page with the first application code.

## Interface drafts

Open `design/index.html` in a browser. Each screen is standalone HTML sharing `design/momo.css`
and `design/frame.js`; the reviewer's bar at the bottom switches the screen, system, theme,
navigation, accent and privacy blur. The drafts are a reference for layout, wording and states,
not code.
