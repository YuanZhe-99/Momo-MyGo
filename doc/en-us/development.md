# Development

Momo MyGo builds and runs natively on **Windows**, **macOS**, and **Linux** (`x64` and `ARM64`), deploys headless on Linux servers / NAS / Docker (`CGO_ENABLED=0`), and cross-builds for **Android (`arm64-v8a`)**.

## Requirements

- **Go 1.27.5+** (`go.mod`). The MyGo CLI (`v1.0.0-beta.14`) is declared as a Go tool dependency and invoked via `go tool mygo …` with no separate global installation.
- **Desktop GUI prerequisites**:
  - **Windows** (`x64` / `ARM64`): No C compiler required for `CGO_ENABLED=0` builds and unit tests; install NSIS (`makensis`) only when packaging the standalone `.exe` setup installer.
  - **macOS** (Apple silicon / Intel, macOS 14+): Xcode Command Line Tools (`xcode-select --install`).
  - **Linux** (`x64` / `ARM64`): GTK 3 development headers and `libayatana-appindicator3-1` for system tray support (no WebKitGTK dependency).
- **Android prerequisites** (`arm64-v8a`): JDK 17, Android SDK (Platform 36, Build Tools `36.0.0`), Android NDK `29.0.14206865` (`ANDROID_HOME` and `ANDROID_NDK_HOME`), Bash, and Python 3.
- **Optional runtime media tools**: `ffmpeg` and `ffprobe` on `PATH` to exercise live transcoding, lossless remuxing, and permanent AV1 encoder tests.

## Verification commands

Run the full local verification gate from the repository root before submitting changes:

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

When `ffmpeg` and `ffprobe` are installed locally, you can also run the live FFmpeg streaming and AV1 suites in the resolved `MyGo-MediaCore` module:

```bash
go test -mod=readonly -count=1 -v -run '^TestRealFFmpeg' \
  github.com/YuanZhe-99/MyGo-MediaCore/optimizer \
  github.com/YuanZhe-99/MyGo-MediaCore/streaming
```

## Working with shared modules

Momo MyGo consumes [`github.com/YuanZhe-99/MyGo-MediaCore`](https://github.com/YuanZhe-99/MyGo-MediaCore) (`v0.1.3`) and [`github.com/YuanZhe-99/MyGo-UI`](https://github.com/YuanZhe-99/MyGo-UI) (`v0.1.1`) as standard versioned Go modules. A fresh clone needs no sibling checkouts or `replace` directives. For joint multi-repo development, use an external `go.work` file outside the repository and disable it (`GOWORK=off`) before running final verification:

```bash
export GOWORK=off GOFLAGS=-mod=readonly
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' \
  github.com/YuanZhe-99/MyGo-MediaCore \
  github.com/YuanZhe-99/MyGo-UI
GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -deps ./cmd/momo
GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -tags=store -deps ./cmd/momo
```

Both module replacements must print `<nil>` before committing `go.mod` and `go.sum`.

## Running and packaging

```bash
# Desktop GUI against an isolated development profile (Momo-MyGo-dev)
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Headless daemon on an ephemeral loopback API port
MOMO_MYGO_PROFILE=dev go run ./cmd/momo --headless --listen 127.0.0.1:0

# Package for the current desktop OS and architecture
go tool mygo build .

# Build and verify Android ARM64 packages (append -debug for local debug signing)
bash packaging/android/build.sh full
bash packaging/android/build.sh store

# Build the headless Linux / NAS Docker image
docker build -t momo-mygo:local .
```

`packaging/android/build.sh` builds and validates both Android distribution channels:
- **`full`**: Resolves `MyGo-MediaCore/download` via `go list`, builds `libaria2c.so` into writable `build/full/jniLibs` (`MEDIA_ARIA_JNI`), packages the matching GPL/Apache/zlib source archive via `packaging/android/sources.sh`, runs `go tool mygo build -platform android/arm64`, and verifies byte-for-byte `libaria2c.so` inclusion, 16 KB ELF alignment, `zipalign -c -P 16 4`, and `apksigner verify` via `packaging/android/verify.py`.
- **`store`**: Builds with `-tags=store`, ensuring `libaria2c.so` is omitted even if a prior `full` build directory is present, and verifies 16 KB alignment and signatures before writing `-store.{apk,aab}` to `build/channels/`.

## Interface drafts and testing principles

- **HTML interface reference (`design/`)**: Open `design/index.html` in any browser (`file://` works directly). Standalone HTML drafts share `design/momo.css` and `design/frame.js` with a bottom preview switcher for screen, OS chrome, light/dark theme, Sidebar/Rail/Top tabs layout, accent color, and Privacy Blur.
- **Testing principles**:
  - Write table-driven tests covering product contracts, security boundaries, code normalization, timeline/edition matching, path templates, catalog/file/userdata sync convergence, outage guards, and database migrations/rollbacks.
  - Include a regression test with every bug fix, use controllable clocks for time-dependent logic, and use strictly synthetic or licensed sample data (never real media titles, covers, or personal paths).
  - Do not write brittle tests coupled to exact UI prose or private internal fields (`go tool mygo i18n check -generated` validates all four ARB catalogs).
