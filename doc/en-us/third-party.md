# Third-party code and dependencies

Momo MyGo is licensed under **AGPL-3.0-only** (`LICENSE`). Every direct dependency, bundled engine, and embedded icon or artwork asset is recorded here with its license and distribution obligations; [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md) carries the packaged license notices shipped with release builds.

## Direct dependencies and bundled components

| Component | License | Role | Obligations |
|---|---|---|---|
| `github.com/YuanZhe-99/MyGo-MediaCore` (`v0.7.2`) | AGPL-3.0-only | Shared node core, three-database storage, unified 3-way mTLS peer networking (including Android in-process `libeasytier_ffi.so` driver), sync, website sessions, downloads, streaming, FFmpeg manager, AV1 optimizer, and Android host bridge | Retain license/notices and provide corresponding source under AGPL-3.0-only |
| `github.com/YuanZhe-99/MyGo-Network` (`v0.4.0`) | MIT | Shared 4×4 `NodeID` consensus, lifecycle-aware `bridge.Manager`, unified Channel 1/2/3 `peerdisc` & `_mygo._tcp.local.` `landisc` discovery, dynamic TCP port allocation, duplicate-mesh arbitration, `netaddr` interface/DNS filtering, and on-demand `easytier-core` downloader | Retain copyright and MIT permission notice |
| `github.com/YuanZhe-99/MyGo-UI` (`v0.3.1`) | MIT | Shared frameless desktop shell, reactive signals, centered forms, setup tour primitives, tray helpers, and mobile navigation | Retain copyright and MIT permission notice |
| `EasyTier` (`v2.7.2`: Android `libeasytier_ffi.so` / desktop `easytier-core`) | LGPL-3.0-only | Bundled `libeasytier_ffi.so` in the unified Android package for in-process non-VPN networking; optional on-demand desktop standalone `--no-tun` binary downloaded when a user joins a built-in EasyTier network | Distribute matching EasyTier `v2.7.2` source archive, build script, and LGPL-3.0-only license in Android `-sources.tar`; retain LGPL-3.0-only notice |
| `github.com/egoist/mygo` (`v1.0.0-beta.20`) | MIT | Native cross-platform application framework, UI toolkit, video player, localization generator, updater, and build tool | Retain copyright and MIT permission notice |
| `github.com/ebitengine/purego` (`v0.11.3`) | Apache-2.0 | Call the macOS Security framework from a headless process without a C compiler | Include the Apache License and retain applicable copyright notices |
| `modernc.org/sqlite` (`v1.64.0`) | BSD-3-Clause | Pure-Go SQLite + FTS5 database engine (`CGO_ENABLED=0`) | Retain copyright notice, conditions, and disclaimer |
| `golang.org/x/net` (`v0.65.0`) | BSD-3-Clause | HTML parsing and public suffix checks for source-specific cookie jars | Retain copyright notice, conditions and disclaimer |
| `golang.org/x/image` (`v0.49.0`), `golang.org/x/text` (`v0.45.0`), `golang.org/x/sys` (`v0.51.0`), `github.com/ulikunitz/xz` (`v0.5.18`) | BSD-3-Clause | WebP image decoding (`internal/momo/gui/app.go`), Unicode/text normalization, OS integration, and `.tar.xz` decompression for Linux managed FFmpeg installs | Retain copyright notice, conditions, and disclaimer |
| `aria2` (`1.37.0` / `1.37.0-motrix.30`) | GPL-2.0-or-later with OpenSSL exception | Bundled `libaria2c.so` in the unified Android package and optional on-demand Motrix desktop binary download | Distribute matching engine source archive (`-sources.tar`), build scripts, and GPL/exception notices alongside Android releases |
| OpenSSL (`3.5.10`) & zlib (`1.3.1`) | Apache-2.0 / zlib | Linked into the bundled `libaria2c.so` executable in the unified Android package | Include license notices and corresponding sources in the Android `-sources.tar` archive |
| `androidx.media3` (`1.11.2`) & `androidx.window` (`1.5.1` / `1.4.0`) | Apache-2.0 | Android Media3 / ExoPlayer video playback, track selection, foldable hinge posture (`1.5.1` in `MyGo-MediaCore/androidhost`), and window metrics (`1.4.0` via `MyGo-UI/mobile/androidstyle`) | Retain copyright, Apache-2.0 license, and NOTICE |
| `androidx.webkit:webkit` (`1.18.0`) | Apache-2.0 | Separate WebView profiles, document rendering and website playback (`MyGo-MediaCore/androidhost`) | Retain copyright, Apache-2.0 license and applicable notices |
| [Chromium](https://chromium.googlesource.com/chromium/src/+/main/LICENSE) | BSD-3-Clause and component-specific licenses | Separate browser for headless website requests. The Docker image installs Debian's `chromium` and `chromium-sandbox` packages. | Preserve package copyright files, component notices and any required corresponding source. Separately installed Chrome and Edge are subject to their vendors' terms. |
| `com.journeyapps:zxing-android-embedded` (`4.3.0`) & `com.google.zxing:core` (`3.6.0`) | Apache-2.0 | Offline Android camera QR-code pairing without Google Play Services | Retain copyright, Apache-2.0 license, and NOTICE |
| Lucide icons | ISC | Vector interface icons in `internal/momo/gui` | Retain copyright and ISC permission notice |
| Kyokai & Nextcloud MyGo setup tour helpers | AGPL-3.0-only | 3D projected computer/device geometry helpers in `internal/momo/gui/tourart.go` (same author) | Retain license and notices under AGPL-3.0-only |
| Simple Icons (Apple, Linux Tux) & Wikimedia Commons (Windows 4-pane mark) | CC0 1.0 / Public domain | Platform emblems in the first-run setup illustration (`internal/momo/gui/tourart.go`) | Trademarks of their respective owners; nominative platform identification only (removed promptly on owner request) |

Note: The twin-leaf peach emblem (`packaging/icon.png`, `packaging/android/foreground.png`, tray templates, and `artPeachMark`) is original project artwork. `ffmpeg` and `ffprobe` are discovered at runtime from custom paths, `<dataDir>/bin`, `PATH`, and OS package-manager directories (and installed via Debian packages in the optional `Dockerfile`); on explicit desktop user request in **AV1 Optimize**, Momo MyGo can download checksum-verified GPL-3.0 FFmpeg `9.1` archives from `BtbN/FFmpeg-Builds` (Windows/Linux) or Martin Riedl (macOS) into `<dataDir>/bin`. Desktop and Android application installers do not bundle FFmpeg binaries.

## Reference-only boundaries

| Project | Scope of use | Upstream license |
|---|---|---|
| Kyokai & Nextcloud MyGo | Go/MyGo UI shell conventions, tray templates, release signing patterns, and `tourart.go` helpers | AGPL-3.0-only (same author; Rust `kyokai-core` and privileged helper excluded) |
| MyAnime | Field/progress merge behavior and foldable layout breakpoint reference only (zero Dart code copied) | GPL-3.0 |
| MyVidComp | Perceptual quality gate workflow reference only (clean-room Go implementation; zero Rust code copied) | GPL (archived repository) |
| Peach | Metadata normalization, review, NFO tags and read-only SQLite/TOML migration reference | AGPL-3.0-or-later |
| [amane](https://github.com/sqzw-x/amane) | Independent reference for content routes, per-field priorities, site access, caching and NFO conventions. No code or runtime bundled. | GPL-3.0 |
| Jellyfin | Read-only REST API contract reference only (zero C# code copied) | GPL-2.0 |
