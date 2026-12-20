# Development

Momo uses `github.com/YuanZhe-99/MyGo-UI` at `v0.1.1` and `github.com/YuanZhe-99/MyGo-MediaCore` at `v0.1.2`. A fresh clone needs only the Go modules. For joint development use a workspace outside the repository and switch it off before verifying the application. See [platform notes](platform-notes.md) for the earlier cache rehearsal.

## Checking published modules

Run this in a clean checkout on Linux. Both module paths must resolve inside `GOMODCACHE` without a replacement. `go mod verify` checks the downloaded files. The final commands exercise the cached packages with module downloads disabled.

```bash
export GOWORK=off GOFLAGS=-mod=readonly
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' github.com/YuanZhe-99/MyGo-MediaCore github.com/YuanZhe-99/MyGo-UI
GOPROXY=off go test -count=1 ./internal/momo ./internal/momo/gui -run '^Test(LegacyIdentityVectors|LegacyDuplicateJSON|Download.*|CenteredDesktopPages|MobileBackgroundAndBackFlushOnce)$'
GOPROXY=off GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -deps ./cmd/momo
GOPROXY=off GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -tags=store -deps ./cmd/momo
```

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
bash packaging/android/build.sh full
bash packaging/android/build.sh store

# Headless Linux / NAS Docker image (same PC Core, CGO_ENABLED=0)
docker build -t momo-mygo:local .
```

On Linux, set `ANDROID_HOME` and `ANDROID_NDK_HOME`. CI installs SDK 36, Build Tools 36.0.0 and NDK 29.0.14206865. Append `-debug` for a development build. MyGo discovers `androidhost`, `download/transferhost` and `mobile/androidstyle` through the Android dependency graph. Their generated Go and Kotlin bindings must be current in the published modules. MyGo copies cached Kotlin projects to writable Gradle directories.

The default `full` channel locates MediaCore with `go list` and invokes its read-only build script through Bash. The application supplies writable `build/aria-sources` and `build/full/jniLibs` directories. `MEDIA_ARIA_JNI` points Gradle and the package checker to the same native input. The checker compares `libaria2c.so` byte for byte in both packages when this variable is set. `store` sets `-tags=store` and excludes the executable even if a full build is still present. Both channels check native entries, ELF alignment, APK ZIP alignment and the APK signature before copying packages to `build/channels`. Full also produces the corresponding source archive. Run `python3 -B -m unittest discover -s packaging/android` to test the package checker without an SDK.

## Interface drafts

Open `design/index.html` in a browser. Each screen is standalone HTML sharing `design/momo.css`
and `design/frame.js`; the reviewer's bar at the bottom switches the screen, system, theme,
navigation, accent and privacy blur. The drafts are a reference for layout, wording and states,
not code.
