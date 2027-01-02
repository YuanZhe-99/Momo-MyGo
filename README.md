# Momo MyGo

**Momo MyGo** is a local-first private media manager for **Windows, macOS, Linux, headless NAS / Docker, and Android**, built in Go with [MyGo](https://github.com/egoist/mygo).

It indexes media you own or are licensed to use across local disks, external drives, and mounted NAS paths without altering your existing folder layout, fetches structured metadata, organizes files safely with Dry Run and Undo, and connects paired computers and Android devices into one deduplicated global library for streaming, symmetric file synchronization, delegated downloads, and verified AV1 optimization — powered by a single unified node binary (`momo`) with zero central servers.

**[English Documentation](doc/en-us/README.md)** · **[中文文档](doc/zh-cn/README.md)** · **[User Guide](doc/en-us/user-guide.md)** · **[用户指南](doc/zh-cn/user-guide.md)** · **[Interface Design](doc/en-us/interface.md)** · **[Changelog](doc/en-us/version-history.md)**

---

## Overview & Use Cases

Every computer running Momo MyGo operates as a complete, self-contained node (client and server in one executable), while Android phones, foldables, and tablets run the same embedded Go + MyGo core as adaptive mobile clients and on-device downloaders:

- **In-place local and NAS library management**: Index movies and multi-part works across internal drives, removable USB disks, and SMB/NFS mounts in **Index-only** mode, or apply reversible cross-platform path templates in **Organize** mode.
- **Multi-device home & cross-network media mesh**: Pair desktops, laptops, headless NAS servers, and Android devices over LAN, [EasyTier MyGo](https://github.com/YuanZhe-99/Easytier-MyGo) shared EasyTier/Tailscale networks, or built-in userspace EasyTier (`--no-tun`) to browse, search, and play one global library with automatic personal-data sync.
- **Symmetric two-PC library mirroring & backup**: Link selected libraries between computers in mutually accepted **Sync** mode with 0-byte deduplication of pre-existing copies, 0-byte path-move propagation, outage/empty-mount guards, and a 14-day deletion recovery area.
- **Safe storage reclamation & migration**: Import metadata, artwork, ratings, and watch state read-only from **`Peach Data`** folders and **Jellyfin** servers, and compress libraries into verified **AV1** locally or across paired desktop workers without risking original files.

## Supported Platforms

| Platform | System Requirements | Architectures | Package Formats | Implementation Highlights |
|---|---|---|---|---|
| **Windows** | Windows 10 / 11 | `x64`, `ARM64` | Per-user NSIS `*-setup.exe`, `*-portable.zip` | Windows 11 Mica shell, Media Foundation player, WebView2 isolated web sessions, NTFS atomic no-overwrite moves, Windows Credential Manager |
| **macOS** | macOS 14.0+ | Apple silicon (`arm64`), Intel (`x64`) | `*-installer.dmg` (`Momo MyGo.app`) | Sidebar vibrancy, AVFoundation player, WKWebView isolated web sessions, VideoToolbox live transcoding, Keychain & `LaunchAgents` integration |
| **Linux** | GTK 4.14+ (glibc 2.39+ for `.deb`) | `x64`, `ARM64` | `.deb`, `.tar.gz` (`install.sh`) | GTK 4 native UI, optional WebKitGTK 6.0 for isolated website playback, GStreamer player, StatusNotifier tray, Secret Service keychain |
| **Headless / Docker** | Linux kernel (`CGO_ENABLED=0`) | `x64`, `ARM64` | `momo --headless`, multi-stage `Dockerfile` | Same node core, loopback bearer `/api/v1`, pinned mutual-TLS 1.3 `/peer/v1` service, downloads and FFmpeg streaming/AV1. Website Fetch uses a sandboxed Chromium-family browser. The Docker image includes Chromium. |
| **Android** | Android 8.0+ (API 26+) | `arm64-v8a` | Unified 16 KB `.apk`, `.aab` (+ `-sources.tar`) | Material 3 Expressive phone, foldable & tablet UI, AndroidX Media3 player, isolated AndroidX WebKit profiles, bundled `libaria2c.so` & `libeasytier_ffi.so`, camera QR pairing, biometric lock |

Android releases ship as one unified, 16 KB page-aligned ARM64 package bundling `libmygoapp.so`, `libaria2c.so` (`aria2 1.37.0` for on-device BitTorrent/magnet and HTTP(S) downloads), and `libeasytier_ffi.so` (`EasyTier v2.7.2` for in-process non-VPN built-in EasyTier networking alongside the `EasyTier MyGo` App Network Assistant), together with a matching `-sources.tar` open-source archive.

## Core Capabilities

### Local Libraries & Three-Tier Media Identity
- **Index-only by default**: Indexes folders on local disks, removable drives, and SMB/NFS mounts without renaming or moving files unless you explicitly apply an organization plan.
- **Work, Edition, and MediaFile separation**: Distinct cuts or timelines sharing a catalog code receive independent editions so playback progress never bleeds across different durations.
- **Resilient scanning & root health guards**: Incremental two-pass scans skip unchanged files, relink moved files by fast fingerprint and SHA-256 without losing bookmarks, distinguish missing files on mounted folders from unmounted offline drives, and halt deletions automatically on empty mountpoints or mass-delete anomalies.
- **Container probing, sidecars & duplicate cleanup**: Pure-Go MP4/MOV and MKV/WebM header probing (with optional `ffprobe` enrichment), Kodi/Jellyfin/Peach `<movie>` `.nfo` import and export, alias-aware performer/studio/series/tag merging, cross-library file moves, and recoverable duplicate video cleanup.

### Metadata Fetch, Opt-In Online Browsing & Safe Organization
- **Structured metadata Fetch**: Eight built-in catalog and performer source categories plus user-configurable HTTP(S) JSON catalog APIs. Network providers start disabled by default, respect per-host rate limits and site terms, support per-field priorities and single-work or single-field refreshes, and pause cleanly for user-assisted browser verification when a site requests a check.
- **Online browsing and website playback**. Browse enabled sources by page, return to cached results and sync online favorites across paired devices. Play supported streams natively or use the site's player in an isolated web view. Review search terms separately before sending a query to a download resource site.
- **User locks & side-by-side Review**: Manually edited or locked fields and reviewed works always take precedence over Fetch, imports, and sync; conflicting candidates route to the **Review** queue for side-by-side field comparison and one-click undo.
- **Reversible file organization**: Cross-platform path templates (`{Studio}/{Code}/{Code}.{Ext}`, `{Year}`, `{Series}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Subtitle}`, `{Part}`) preview every video and companion sidecar move via **Dry Run**, journal moves before touching disk, verify SHA-256 across volumes, never overwrite existing files, and support one-click **Undo**.

### Peer-to-Peer Global Library, Sync & Playback
- **Unified multi-channel pairing**: Connect devices over shared EasyTier or Tailscale networks via the `EasyTier MyGo` App Network Assistant, built-in userspace EasyTier, or direct addresses and `_mygo._tcp.local.` LAN discovery using the unified `4×4` MyGo `NodeID`, QR invitations, or single-use 6-digit codes. When pairing from a discovery card, [review the network, address, and certificate fingerprint](doc/en-us/user-guide.md#4-pairing-devices-global-library-and-sync) before confirming the pairing code.
- **Decentralized global catalog**: Paired nodes exchange only a lightweight identity and availability index (`catalog.db` — zero titles, covers, synopses, download links, or filesystem paths) over pinned mutual TLS 1.3, hydrating visible page metadata, facet filters, covers, and full-text searches on demand.
- **Per-library × per-device sharing (`Stream | Sync`)**: Paired devices automatically stream regular libraries, synchronize personal data (favorites, ratings, lists, watch history, per-edition resume positions via `userdata_oplog`), allow delegated downloads, and assist with desktop AV1 optimization until removed. Computers can additionally establish mutually accepted **Sync** links per library with 0-byte local deduplication and a default 14-day deletion recovery area.
- **Multi-source playback**: Ranks local and authorized remote files by availability, codec support, measured latency, and resolution — choosing **Direct Play** (HTTP `206` Range), lossless **Direct Stream** remuxing, or temporary on-demand **Live Transcode** (`720p` / `480p`, never modifying originals) with timeline-checked failover.

### Downloads, Read-Only Migration & AV1 Optimization
- **Integrated Downloads center**: Queue direct HTTP(S) links, `magnet:` URIs, or `.torrent` files into a local library or dispatch them to any paired computer, backed by native HTTP(S) transfers and an optional managed `aria2` binary or external JSON-RPC server (plus bundled `aria2` and Storage Access Framework **Save a copy** archiving on Android).
- **Read-only Peach & Jellyfin migration**: Idempotent **Import** wizard reads a **`Peach Data`** folder (WAL-safe read-only SQLite snapshot, artwork, `.img` avatars, studio logos, ratings, playlists, and progress) and/or a **Jellyfin** server via REST without modifying either source system.
- **Verified permanent AV1 optimization**: Opt-in five-stage pipeline (**Analyze & Lock → Trial Encode → Quality & Savings Gate → Full Encode → Verify & Safe Commit**) probes hardware and software encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`, `libaom-av1`) with live synthetic encodes, enforces VMAF/SSIM quality and space-savings thresholds (default `20%`), verifies full decode integrity, preserves audio/subtitles/chapters, retains originals in a SHA-256-verified recovery area, and supports distributed encoding across paired desktop workers.

### Native Desktop & Adaptive Android Experience
- **Desktop shell**: Frameless native interface with Sidebar, compact Rail, or Top tabs navigation, Grid and List views with three card sizes, stable random shuffle, `Ctrl+K` / `⌘K` Command Palette, searchable modal Settings, docked or detached video player with edge-to-edge fullscreen (keeping the display awake during active playback), external MPV/VLC handoff, and system tray background operation.
- **Android client**: Adaptive Material 3 Expressive layout (floating bottom navigation island on phones, side Navigation Rail + two-pane master-detail on foldables and tablets) with Android 12+ dynamic colors, embedded Media3 / ExoPlayer playback with horizontal seek preview and optional brightness/volume swipe gestures, camera QR pairing, remote PC task triggers, and offline playback cache.
- **Four languages**: English, Simplified Chinese (简体中文), Traditional Chinese (繁體中文), and Japanese (日本語).

## Download, Installation & Quick Start

Download the latest release for your platform (and verify checksums against `SHA256SUMS.txt`) from [GitHub Releases](https://github.com/YuanZhe-99/Momo-MyGo/releases):

- **Windows (`x64`, `arm64`)**: Run `momo-mygo-<version>-windows-<arch>-setup.exe` (per-user install, no administrator rights required), or extract `momo-mygo-<version>-windows-<arch>-portable.zip`.
- **macOS (`arm64`, `amd64`)**: Open `momo-mygo-<version>-darwin-<arch>-installer.dmg` and drag **Momo MyGo** to `Applications`. Because builds are signed with an Apple Development certificate rather than Apple-notarized, clear the quarantine attribute once if Gatekeeper blocks first launch:
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"
  ```
- **Linux (`amd64`, `arm64`)**: Install the Debian/Ubuntu package (`sudo apt install ./momo-mygo_<version>_<arch>.deb`), or extract `momo-mygo-<version>-linux-<arch>.tar.gz` and run `./install.sh` for a rootless per-user install under `~/.local` (`libayatana-appindicator3-1` is recommended for StatusNotifier tray icons, and `libwebkitgtk-6.0-4` enables embedded online views).
- **Android (`arm64`)**: Install `Momo-MyGo-<version>-android-arm64.apk` on an ARM64 device running Android 8.0 or newer.

On first launch, add a media folder in **Index-only** mode to scan your collection without moving any files. For live playback transcoding or AV1 optimization on desktop, open **AV1 Optimize** to install the checksum-verified managed FFmpeg `9.1` runtime in one click, choose an existing `ffmpeg` executable, or install `ffmpeg` and `ffprobe` via your system package manager. For step-by-step walkthroughs, see the **[User Guide](doc/en-us/user-guide.md)** ([中文用户指南](doc/zh-cn/user-guide.md)).

## Headless CLI & Shortcut Quick Reference (`momo`)

Every desktop binary supports `--headless` to run the exact same node core, loopback `/api/v1` service, download queue, and mutual-TLS `/peer/v1` peer listener on a Linux server, NAS, or container:

```bash
# Run a headless node with a fixed loopback API port, data folder, and mTLS peer listener
MOMO_API_TOKEN="<at-least-32-char-random-token>" \
  momo --headless --data-dir /srv/momo-data --listen 127.0.0.1:18080 --remote-access

# Docker deployment with an explicit preferred peer port matching the published container port
docker run -d --name momo \
  -p 45443:45443/tcp \
  -e MOMO_API_TOKEN="<at-least-32-char-random-token>" \
  -v /srv/momo-data:/data \
  -v /mnt/nas/media:/media:ro \
  momo-mygo:local --listen 127.0.0.1:18080 --remote-access --peer-listen 0.0.0.0:45443

# Query node status over the authenticated loopback API
curl -sH "Authorization: Bearer $MOMO_API_TOKEN" http://127.0.0.1:18080/api/v1/status
```

Common desktop keyboard shortcuts:
- `Ctrl+K` / `⌘K` — Open the Command Palette to jump to pages, libraries, or actions.
- `Ctrl+,` / `⌘,` — Open searchable Settings (`Alt+Left` clears search first, then closes Settings).
- `Ctrl+Shift+B` / `⌘⇧B` — Toggle **Privacy Blur** immediately across covers and titles.
- `F` / double-click / `Esc` — Toggle or exit edge-to-edge video fullscreen (`Space` play/pause, `M` mute).

## Build from Source

### Prerequisites

- **Go 1.27.5+** (`mygo` runs automatically via `go tool mygo`; desktop and headless builds compile with `CGO_ENABLED=0`).
- **macOS**: Xcode Command Line Tools (`xcode-select --install`).
- **Linux GUI**: GTK 4.14 or newer development headers; optional WebKitGTK 6.0 at runtime for embedded web views (`-tags mygo_nowebview` omits browser views entirely).
- **Android (`arm64-v8a`)**: JDK 17, Android SDK (Platform 36, Build Tools `36.0.0`), Android NDK `29.0.14206865` (`ANDROID_HOME` and `ANDROID_NDK_HOME`), Rust (`stable` with `aarch64-linux-android` target), `protobuf-compiler`, and `libclang`.
- **Optional runtime media tools**: `ffmpeg` and `ffprobe` on `PATH` for extended stream probing, live playback transcoding, and permanent AV1 encoding tests.

### Build Commands

```bash
# Launch in development against an isolated data profile (MOMO_MYGO_PROFILE=dev)
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Package for the current desktop OS and architecture
go tool mygo build .

# Build and verify the unified 16 KB Android ARM64 package (append -debug for local debug signing)
bash packaging/android/build.sh

# Build the headless Linux / NAS Docker image
docker build -t momo-mygo:local .
```

Desktop build outputs are written under `build/`, and verified Android artifacts (`.apk`, `.aab`, and `-sources.tar`) are written to `build/channels/`. For full verification gates and shared-module workflows, see [doc/en-us/development.md](doc/en-us/development.md).

## Network Access, Permissions, Data Storage & Privacy

Momo MyGo runs unprivileged in user space and is offline-capable by default, initiating network connections only for features you explicitly turn on:

- **Zero telemetry**: Collects no analytics, usage metrics, crash reports, or media titles.
- **Loopback API & opt-in peer networking**: `/api/v1/*` binds strictly to `127.0.0.1` with a per-process 256-bit bearer token. Remote access stays off until enabled, opening a pinned Ed25519 mutual-TLS 1.3 `/peer/v1` listener (persisting the OS-assigned TCP port in `node.json` and falling back cleanly if busy) plus `_mygo._tcp.local.` LAN discovery (`5353/udp`). Pairing QR URIs carry a single-use 5-minute code and certificate fingerprint — keep invitations private and issue a new one if expired or replaced.
- **Opt-in metadata, online browsing & resource review**: Metadata providers in **Sources** start disabled; the OS credential store protects API keys and the encryption key for saved website cookies. Without secure storage, sign-ins last only until you quit. Credentials stay out of SQLite, logs and peer sync. Opening **Online** contacts only the enabled site and its artwork/stream hosts in isolated web sessions; resource searches send queries only after you review the terms and press **Search**, and downloads always require explicit destination confirmation.
- **Signed updates and on-demand engines**. Desktop builds contact GitHub to check for Ed25519-signed updates, install managed `aria2` (`1.37.0-motrix.30`) on request or download checksum-verified `easytier-core v2.7.2` when you join a standalone EasyTier network. The optional FFmpeg `9.1` installer downloads from `github.com/FFmpeg-Builds/FFmpeg-Builds` on Windows and Linux or `ffmpeg.martin-riedl.de` on macOS.
- **Local storage & redaction**: Node state lives in three pure-Go SQLite databases (`catalog.db`, `media.db`, `userdata.db`) under `%AppData%\Momo-MyGo`, `~/Library/Application Support/Momo-MyGo`, `~/.config/Momo-MyGo`, or the Android app sandbox. Salted 100,000-round HMAC-SHA256 PIN App Lock (plus Android biometrics), instant Privacy Blur, and `storage.RedactLog` scrub tokens, cookies, file paths, and titles from logs, notifications, and diagnostic bundles.

## Documentation

- **User Guides & Workflows**: [Documentation Home](doc/en-us/README.md) · [User Guide](doc/en-us/user-guide.md) · [Online Sources & Playback](doc/en-us/webmedia.md) · [Downloads](doc/en-us/downloads.md) · [Migration (Peach & Jellyfin)](doc/en-us/migration.md) · [Peer Sync & Backup](doc/en-us/backup-and-sync.md) · [AV1 Optimizer](doc/en-us/optimizer.md) · [Android Client](doc/en-us/mobile-client.md)
- **Architecture & Engineering**: [Architecture](doc/en-us/architecture.md) · [Package & Function Index](doc/en-us/functions/INDEX.md) · [Identity & Storage](doc/en-us/identity-and-storage.md) · [Library & Playback](doc/en-us/library-and-playback.md) · [Automation & Fetch](doc/en-us/automation-and-fetch.md) · [Peer Network](doc/en-us/peer-network.md) · [Global Catalog](doc/en-us/global-catalog.md) · [Interface Design](doc/en-us/interface.md) · [Security & Packaging](doc/en-us/security-and-packaging.md) · [Platform Notes](doc/en-us/platform-notes.md) · [Development](doc/en-us/development.md)
- **Reference & History**: [Upstream & Reference Contracts](doc/en-us/upstream.md) · [Third-Party Dependencies](doc/en-us/third-party.md) · [Translation Guide](doc/en-us/translation-guide.md) · [Version History](doc/en-us/version-history.md)
- **简体中文文档**: [文档首页](doc/zh-cn/README.md) · [用户指南](doc/zh-cn/user-guide.md) · [在线来源与播放](doc/zh-cn/webmedia.md) · [下载中心](doc/zh-cn/downloads.md) · [对等同步与备份](doc/zh-cn/backup-and-sync.md) · [架构设计](doc/zh-cn/architecture.md) · [安全与打包](doc/zh-cn/security-and-packaging.md) · [平台说明](doc/zh-cn/platform-notes.md) · [开发指南](doc/zh-cn/development.md) · [版本历史](doc/zh-cn/version-history.md)

## Acknowledgements

- **[MyGo](https://github.com/egoist/mygo)**, **[MyGo-MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore)**, **[MyGo-Network](https://github.com/YuanZhe-99/MyGo-Network)**, and **[MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI)** — Native cross-platform UI framework, shared media node engine, unified `4×4` `NodeID` & three-channel overlay networking layer, reactive desktop/mobile primitives, and packaging toolchain.
- **[Kyokai](https://github.com/YuanZhe-99/Kyokai)**, **[Easytier-MyGo](https://github.com/YuanZhe-99/Easytier-MyGo)**, and **[MyAnime](https://github.com/YuanZhe-99/MyAnime)** — Window chrome, setup tour geometry helpers, App Network Assistant mesh integration, release signing conventions, metadata merge semantics, and foldable layout patterns.
- **[amane](https://github.com/sqzw-x/amane)** — Reference for metadata routing by content type, per-field source priorities, site login, caching and NFO export.
- **[Peach](https://github.com/peach-mitao/peach)** and **[Jellyfin](https://github.com/jellyfin/jellyfin)** — Metadata normalization, review workflows, `<movie>` NFO conventions and read-only migration compatibility.
- **[EasyTier](https://github.com/EasyTier/EasyTier)**, **[aria2](https://github.com/aria2/aria2)**, **[FFmpeg](https://ffmpeg.org)**, **[modernc.org/sqlite](https://gitlab.com/cznic/sqlite)**, **[Lucide](https://lucide.dev)**, **[AndroidX Media3](https://developer.android.com/media/media3)**, **[AndroidX WebKit](https://developer.android.com/jetpack/androidx/releases/webkit)**, **[AndroidX Window](https://developer.android.com/jetpack/androidx/releases/window)**, and **[ZXing](https://github.com/zxing/zxing)** / **[zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded)**.

## License

Momo MyGo is licensed under [AGPL-3.0-only](LICENSE). Third-party components, bundled Android native engine sources (`aria2 1.37.0`, OpenSSL `3.5.10`, zlib `1.3.1`, and EasyTier `v2.7.2`), and open-source distribution obligations are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [doc/en-us/third-party.md](doc/en-us/third-party.md).
