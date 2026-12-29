# Development

Momo MyGo builds and runs natively on **Windows**, **macOS**, and **Linux** (`x64` and `ARM64`), deploys headless on Linux servers / NAS / Docker (`CGO_ENABLED=0`), and cross-builds for **Android (`arm64-v8a`)**.

## Requirements

- **Go 1.27.5+** (`go.mod`). The MyGo CLI (`v1.0.0-beta.18`) is declared as a Go tool dependency and invoked via `go tool mygo …` with no separate global installation.
- **Desktop GUI prerequisites**:
  - **Windows** (`x64` / `ARM64`): No C compiler required for `CGO_ENABLED=0` builds and unit tests; install NSIS (`makensis`) only when packaging the standalone `.exe` setup installer.
  - **macOS** (Apple silicon / Intel, macOS 14+): Xcode Command Line Tools (`xcode-select --install`).
  - **Linux** (`x64` / `ARM64`) uses GTK 4.14 or newer. WebKitGTK 6.0 is optional for embedded browsing and website playback. Keep `linux.webview` false to avoid a mandatory package dependency. Building with the `mygo_nowebview` tag removes browser support entirely.
- **Android prerequisites** (`arm64-v8a`): JDK 17, Android SDK (Platform 36, Build Tools `36.0.0`), Android NDK `29.0.14206865` (`ANDROID_HOME` and `ANDROID_NDK_HOME`), Rust (`stable` with `aarch64-linux-android` target), `protobuf-compiler`, `libclang`, Bash, and Python 3.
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

The refresh regression separates worker admission from UI delivery. A burst of 100 overlapping requests must produce one initial read and one trailing read. The two-node resume test cancels during an observed partial read, checks the retained staging file, resumes the transfer and compares the completed file with the original fixture.

When a test advances time while a node is running, pass `syncTestClock.Now` to `Open` and use `Advance` to move the clock forward. File watchers and background tasks can read the clock while the test writes metadata or updates playback history. Run the two-node tests with `go test -race -run '^TestTwoNode' ./internal/momo` on a platform that supports the Go race detector.

When `ffmpeg` and `ffprobe` are installed locally, you can also run the live FFmpeg streaming and AV1 suites in the resolved `MyGo-MediaCore` module:

```bash
go test -mod=readonly -count=1 -v -run '^TestRealFFmpeg' \
  github.com/YuanZhe-99/MyGo-MediaCore/optimizer \
  github.com/YuanZhe-99/MyGo-MediaCore/streaming
```

## Working with shared modules

Dependabot checks GitHub Actions and Go modules weekly. For MyGo updates, preview the migration with `go tool mygo migrate-ui .` and test the affected UI behavior before merging.

Momo MyGo uses the published MediaCore, Network and UI versions in `go.mod`. For coordinated development, use an external `go.work` in the parent directory. A new workspace can be created there with `go work init ./Momo-MyGo ./MyGo-MediaCore`. Keep local overrides outside `go.mod` and verify release builds independently with `GOWORK=off`.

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

The [online adapter guide](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/v0.6.0/doc/en-us/online-adapters.md) describes the common `online` contracts. `internal/momo/webmedia` owns the site adapters. Keep references scoped to their original source and temporary links in memory. A channel can be browsed without a keyword. A keyword search requires nonempty input. Cancel obsolete requests when changing the source or closing the view.

Shared origin checks, sessions and playback relay belong in `online/web`. Native browser and website player lifetimes belong in `mediagui`. The application owns concrete domains, routes, selectors, preferences and views.

Keep online activity separate from metadata enrichment in `internal/momo/providers`. Check authorization for the chosen source. Validate expiry, redirects and player support before playback. Magnet results require independent review and user confirmation of the destination library before normal download permission and source checks. Exclude queries, full addresses and credentials from the catalog, sync records and diagnostic bundles.

All shared module replacements must print `<nil>` before committing `go.mod` and `go.sum`.

## Running and packaging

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

`packaging/android/build.sh` builds and validates the single unified Android ARM64 package (`Momo-MyGo-<version>-android-arm64.{apk,aab}` + `-sources.tar`):
- Resolves `MyGo-MediaCore/download` via `go list`, compiles `libaria2c.so` (`aria2 1.37.0`) and `libeasytier_ffi.so` (`EasyTier v2.7.2`) into writable `build/full/jniLibs` (`MEDIA_JNI_LIBS` / `MEDIA_ARIA_JNI`), packages the matching GPL/LGPL/Apache/zlib source archive via `packaging/android/sources.sh`, runs `go tool mygo build -platform android/arm64`, verifies byte-for-byte `libaria2c.so` and `libeasytier_ffi.so` inclusion and 16 KB ELF `PT_LOAD` alignment across all three `.so` entries (`libmygoapp.so`, `libaria2c.so`, `libeasytier_ffi.so`) via `packaging/android/verify.py`, checks the merged `AndroidManifest.xml` (`MyGoIdentityProvider` + `<queries>`) via `aapt2 dump xmltree`, and validates `zipalign -c -P 16 4` and `apksigner verify`.

## Interface drafts and testing principles

- Use synthetic data for interface previews. Check navigation, light and dark themes, Privacy Blur, and [adaptive layouts](mobile-client.md) against the [native interface](interface.md).
- **Testing principles**:
  - Write table-driven tests covering product contracts, security boundaries, code normalization, timeline/edition matching, path templates, catalog/file/userdata sync convergence, outage guards, and database migrations/rollbacks.
  - Include a regression test with every bug fix, use controllable clocks for time-dependent logic, and use strictly synthetic or licensed sample data (never real media titles, covers, or personal paths).
  - Do not write brittle tests coupled to exact UI prose or private internal fields (`go tool mygo i18n check -generated` validates all four ARB catalogs).
