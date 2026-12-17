# Development

## Requirements

- The latest Go release, named in `go.mod` (`1.27.5`). MyGo is a Go tool dependency
  (`go tool mygo …`) at its latest tag (`v1.0.0-beta.14`).
- A browser for the interface drafts in `design/` (`file://` works).

## Commands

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

## Running and packaging the node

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

## Interface drafts

Open `design/index.html` in a browser. Each screen is standalone HTML sharing `design/momo.css`
and `design/frame.js`; the reviewer's bar at the bottom switches the screen, system, theme,
navigation, accent and privacy blur. The drafts are a reference for layout, wording and states,
not code.
