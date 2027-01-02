# Development

Momo MyGo builds and runs natively on **Windows**, **macOS**, and **Linux** (`x64` and `ARM64`), deploys headless on Linux servers / NAS / Docker (`CGO_ENABLED=0`), and cross-builds for **Android (`arm64-v8a`)**.

## Requirements

- **Go 1.27.5+** (`go.mod`). The MyGo CLI (`v1.0.0-beta.20`) is declared as a Go tool dependency and invoked via `go tool mygo …` with no separate global installation.
- **Desktop GUI prerequisites**:
  - **Windows** (`x64` / `ARM64`): No C compiler required for `CGO_ENABLED=0` builds and unit tests; install NSIS (`makensis`) only when packaging the standalone `.exe` setup installer.
  - **macOS** (Apple silicon / Intel, macOS 14+): Xcode Command Line Tools (`xcode-select --install`).
  - **Linux** (`x64` / `ARM64`): GTK 4.14 or newer development packages. WebKitGTK 6.0 (`libwebkitgtk-6.0-4`) is loaded on demand at runtime for embedded browsing and website playback (`mygo.json` keeps `linux.webview: false` to avoid a mandatory package dependency, and building with `-tags mygo_nowebview` omits browser views entirely).
- **Android prerequisites** (`arm64-v8a`): JDK 17, Android SDK (Platform 36, Build Tools `36.0.0`), Android NDK `29.0.14206865` (`ANDROID_HOME` and `ANDROID_NDK_HOME`), Rust (`stable` with `aarch64-linux-android` target), `protobuf-compiler`, `libclang`, Bash, and Python 3.
- **Optional runtime media tools**: `ffmpeg` and `ffprobe` on `PATH` to exercise live transcoding, lossless remuxing, and permanent AV1 encoder tests.
- **Headless website access** requires Chromium, Chrome or Edge with a working sandbox. On Linux the executable must be on `PATH`. The Docker image installs Chromium and its sandbox. Set `MEDIACORE_TEST_BROWSER=1` when running `go test -count=1 -run TestHeadless github.com/YuanZhe-99/MyGo-MediaCore/mediagui` to exercise an installed browser.

## Verification commands

For fast daily iteration, keep Go build and test caches warm and start with the affected package (for example `GOWORK=off go test -p 1 ./internal/momo/gui`), reserving `-count=1` for deliberate fresh runs. Before submitting changes, run the full local verification gate from the repository root with `GOWORK=off`:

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

On PowerShell (`pwsh` or Windows PowerShell), also verify that the resolved `MyGo-Network` and `MyGo-MediaCore` Android Kotlin bridges match:

```powershell
$env:GOWORK = 'off'
./tools/check-androidbridge.ps1 `
  -NetworkRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-Network) `
  -MediaRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-MediaCore)
```

When `ffmpeg` and `ffprobe` are installed locally, you can also run the live FFmpeg streaming and AV1 suites in the resolved `MyGo-MediaCore` module:

```bash
go test -mod=readonly -count=1 -v -run '^TestRealFFmpeg' \
  github.com/YuanZhe-99/MyGo-MediaCore/optimizer \
  github.com/YuanZhe-99/MyGo-MediaCore/streaming
```

## Working with shared modules

Dependabot checks GitHub Actions and Go modules weekly. For MyGo updates, preview migrations with `go tool mygo migrate-ui .` and verify the affected UI views before merging.

Momo MyGo consumes published `MyGo-MediaCore`, `MyGo-Network`, and `MyGo-UI` versions in `go.mod`. For coordinated multi-repo development, create an external `go.work` in the parent workspace directory (for example `go work init ./Momo-MyGo ./MyGo-MediaCore`) — never commit `replace` directives in `go.mod`, and always validate standalone release builds with `GOWORK=off`:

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

All shared module replacements must print `<nil>` before committing `go.mod` and `go.sum`.

Check the resolved `MyGo-MediaCore` with `go version -m` on the executable. The player uses `Manager.PlaybackProgress` to detect transport interruptions. Fetch uses `Node.RecheckFetchInBrowser` to read metadata in the approved session and `mediagui.VerificationSessions` to expire idle profiles. `Client.SetPageGuard` applies the site's language rules during navigation. Direct playback timeouts, output quality scoring and transcode fragment limits live in the shared module. Run `TestVerifiedBrowserContinuation` for a second check on a detail page and `TestVerifiedSiteAcrossWorks` for independent requests, renewed checks and App Lock.

Android builds use the resolved module's `androidhost/kotlin/build.gradle.kts`, which declares Media3 `1.11.2`, WebKit `1.18.0` and Window `1.5.1`. Check native bindings and compile the Kotlin library with Gradle before testing `PlaybackUpdate.WaitingForMedia` and `SiteView.ReadVerification` on a device.

- **Online browsing and playback**. Shared origin checks, saved sign-ins, isolated sessions and playback relay belong in `MyGo-MediaCore/online/web`. Native browser and website player lifetimes belong in `MyGo-MediaCore/mediagui` (see the upstream [`online-adapters.md`](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/v0.7.2/doc/en-us/online-adapters.md) contract). `internal/momo/webmedia` owns site domains, routes and selectors. `internal/momo/gui` owns preferences and localized views. Item references stay scoped to their source and temporary stream URLs stay in memory.
- **Metadata vs. online & resource boundaries**: Keep online browsing and resource search separate from metadata enrichment in `internal/momo/providers`. Browse channels work without keywords, whereas keyword search requires non-empty input; changing sources or closing a view cancels obsolete requests. Validate authorization, expiry, redirects, and player support before playback; require independent user review and destination library confirmation for magnet candidates before running normal download permission checks; and never persist search queries, full temporary URLs, or credentials in `catalog.db`, sync records, or diagnostic bundles.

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
- For CI pipeline structure, self-hosted runner routing, Linux-hosted Darwin binary verification (`macos-under-linux.yml`), and `.github/distribution.json` release staging, see [security-and-packaging.md](security-and-packaging.md).

## Interface drafts and testing principles

- **Interface verification**: Use synthetic sample data for interface previews, and verify navigation, light and dark themes, Privacy Blur, and [adaptive Android layouts](mobile-client.md) against [interface.md](interface.md).
- **Contract & concurrency regression discipline**:
  - Run `go test -count=1 -run '^(TestPairedOnlineFavorites|TestOnlineFavoriteSourcePolicy)$' ./internal/momo` against the matching shared module. Two nodes use real loopback listeners and pinned mutual TLS with desktop and mobile peer identities. The tests cover import without a library, change notifications, offline edits, reconnect, removal, stale pairing rejection and source validation. Mobile peer identity exercises protocol behavior. Check the Android interface and lifecycle separately on a device.
  - In `MyGo-MediaCore`, run `GOWORK=off go test -count=1 -run OnlineFavorite ./storage ./backup` to check the private schema upgrade, concurrent edits, duplicate and stale operations, permission filtering, legacy peers and delayed replies after revocation.
  - Write table-driven tests covering product contracts, security boundaries, code normalization, timeline/edition matching, path templates, catalog/file/userdata sync convergence, outage guards, and database migrations/rollbacks.
  - Refresh coalescing tests separate background worker admission from UI delivery (a burst of 100 overlapping refresh requests must execute at most one initial read and one trailing read). Two-node resumable transfer tests cancel mid-read after observing partial bytes, verify retained `.momo-staging` files, resume transfer, and compare final bytes against the fixture.
  - Include a regression test with every bug fix, use controllable clocks (`syncTestClock.Now` passed to `Open` and advanced via `Advance` so watchers and background loops share a race-free clock), run `go test -race -run '^TestTwoNode' ./internal/momo` on race-detector platforms when modifying multi-node flows, and use strictly synthetic or licensed sample fixtures (never real commercial media titles, covers, or personal paths).
  - Do not write brittle tests coupled to exact UI prose or private internal fields (`go tool mygo i18n check -generated` validates all four ARB catalogs).
