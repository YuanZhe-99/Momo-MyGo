# Momo MyGo

**Momo MyGo** is a local-first private media manager for **Windows, macOS, Linux, headless NAS / Docker, and Android**, built in Go with [MyGo](https://github.com/egoist/mygo).

It indexes media you own or are licensed to use across local disks, external drives, and mounted NAS paths, fetches structured metadata, organizes files safely with Dry Run and Undo, and lets paired computers and phones browse, stream, synchronize, download, and optionally optimize libraries into verified AV1 — all with one unified node binary (`momo`) and zero central servers.

**[English Documentation](doc/en-us/README.md)** · **[中文文档](doc/zh-cn/README.md)** · **[User Guide](doc/en-us/user-guide.md)** · **[用户指南](doc/zh-cn/user-guide.md)** · **[Interface Design](design/README.md)** · **[Changelog](doc/en-us/version-history.md)**

---

## Supported Platforms

| Platform | Architectures | Package Formats | Notes |
|---|---|---|---|
| **Windows** | x64, ARM64 | Per-user NSIS installer (`.exe`), portable `.zip` | Windows 11 Mica shell, Media Foundation player, NTFS atomic no-overwrite moves, Windows Credential Manager |
| **macOS** | Apple silicon (`arm64`), Intel (`x64`) | `.dmg` (`Momo MyGo.app`, macOS 14+) | Sidebar vibrancy, AVFoundation player, VideoToolbox live transcoding, Keychain & LaunchAgent integration |
| **Linux** | x64, ARM64 | `.deb`, `.tar.gz` (`install.sh`) | GTK 3 native UI (no WebKitGTK dependency), GStreamer player, StatusNotifier tray, Secret Service keychain |
| **Headless / Docker** | x64, ARM64 | `momo --headless`, multi-stage `Dockerfile` | Exact same node core, local bearer API, mutual-TLS 1.3 peer listener, and download service without a GUI window |
| **Android** | ARM64 (Android 8.0+) | `.apk`, `.aab` (unified 16 KB build) | Material 3 Expressive phone, foldable & tablet UI, AndroidX Media3 player, bundled `libaria2c.so` & `libeasytier_ffi.so`, camera QR pairing, biometric lock |

Android releases ship as one unified, 16 KB page-aligned ARM64 package bundling `libmygoapp.so`, `libaria2c.so` (`aria2 1.37.0` for on-device BitTorrent/magnet and HTTP(S) downloads), and `libeasytier_ffi.so` (`EasyTier v2.7.2` for in-process non-VPN built-in EasyTier networking alongside the `EasyTier MyGo` App Network Assistant), together with a matching `-sources.tar` open-source archive.

## Key Features

### Local Libraries & Three-Tier Media Identity
- **Index-only by default**: Indexes folders on local disks, removable drives, and SMB/NFS mounts without renaming or moving files unless you explicitly apply an organization plan.
- **Work, Edition, and MediaFile separation**: Distinct cuts or timelines sharing a catalog code receive independent editions so playback progress never bleeds across different durations.
- **Resilient scanning**: Incremental two-pass scans skip unchanged files, relink moved files by fast fingerprint and SHA-256 without losing bookmarks, distinguish missing files on mounted folders from unmounted offline drives, and guard against empty mountpoints or accidental mass deletions.
- **Container probing, sidecars & duplicate cleanup**: Pure-Go MP4/MOV and MKV/WebM probing (with optional `ffprobe` enrichment), Kodi/Jellyfin/Peach `<movie>` `.nfo` import and export, alias-aware performer/studio/series/tag merging, cross-library file moves, and recoverable duplicate video cleanup.

### Automatic Metadata (Fetch) & Safe File Organization
- **Structured metadata Fetch**: Eight built-in catalog and performer source categories plus user-configurable HTTP(S) JSON catalog APIs. Network providers start disabled by default, respect per-host rate limits and site terms, support per-field priorities and single-work or single-field refreshes, and pause cleanly for user-assisted browser verification when a site presents a challenge.
- **User locks & side-by-side Review**: Manually edited or locked fields and reviewed works always win over Fetch, imports, and sync; conflicting metadata candidates route to the **Review** queue for side-by-side field comparison and one-click undo.
- **Reversible file organization**: Cross-platform path templates (`{Studio}/{Code}/{Code}.{Ext}`, `{Year}`, `{Series}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Subtitle}`, `{Part}`) preview every video and companion sidecar move via **Dry Run**, journal moves before touching disk, verify SHA-256 across volumes, never overwrite existing files, and support one-click **Undo**.

### Peer-to-Peer Global Library, Sync & Playback
- **Unified MyGo 3-way networking & `4×4` Node ID**: Every device displays a unified 64-bit `4×4` MyGo `NodeID` (`e4a9 1c08 7b3d 2f10`, synchronized across sibling MyGo Android apps via certificate-verified consensus) while preserving existing SQLite node keys and pinned Ed25519 mutual-TLS 1.3 certificates. Connects seamlessly across **EasyTier MyGo App Network Assistant** (reusing shared EasyTier and Tailscale networks with zero duplicate tunnels and Android non-VPN coexistence), **Built-in EasyTier Networks** on both desktop and Android (userspace `--no-tun` via on-demand `easytier-core` on desktop and bundled in-process `libeasytier_ffi.so` on Android with zero VPN slot conflict, automatically delegating with a **Managed by EasyTier MyGo** badge when the same network is active in EasyTier MyGo), and **Direct Addresses & LAN Discovery** (LAN, `.local`, `*.ts.net`, `*.et.net`, and manual DDNS/URLs).
- **Decentralized global catalog**: Paired computers exchange only a lightweight identity and availability index (`catalog.db` — zero titles, covers, synopses, or filesystem paths) over pinned mutual TLS 1.3, hydrating visible page metadata, facet filters, covers, and full-text searches on demand.
- **Per-library × per-device sharing (`Stream | Sync`)**: Paired devices automatically stream all regular libraries, sync personal data, allow delegated downloads, and assist with desktop AV1 optimization until removed; computers can optionally turn on mutually accepted **Sync** mode per library (pull-based synchronization of files, metadata, covers, sidecars, and path-template moves with 0-byte local deduplication and a default 14-day deletion recovery area).
- **Multi-source playback**: Ranks local and authorized remote files by availability, codec support, measured latency, and resolution — choosing **Direct Play** (HTTP `206` Range), lossless **Direct Stream** remuxing, or temporary on-demand **Live Transcode** (`720p` / `480p`, never modifying originals) with timeline-checked failover.
- **Bilateral user-data sync & snapshots**: Synchronizes favorites, ratings, custom lists, watch history, and per-edition resume positions across authorized devices via an incremental operation log (`userdata_oplog`), alongside encrypted `.tar.gz` library metadata archives and integrity-checked three-database SQLite snapshots.

### Downloads, Read-Only Migration & AV1 Optimization
- **Integrated Downloads center**: Queue direct HTTP(S) links, magnet URIs, or `.torrent` files into a local library or dispatch them to any paired computer (automatically enabled on pairing until the device is removed), using an optional managed `aria2` engine or external RPC server.
- **Read-only Peach & Jellyfin migration**: Idempotent import wizard reads a **`Peach Data`** folder (WAL-safe read-only snapshot, artwork, avatars, ratings, playlists, and progress) and/or a **Jellyfin** server via REST without altering either source system.
- **Verified permanent AV1 optimization**: Opt-in five-stage pipeline (**Analyze & Lock → Trial Encode → Quality & Savings Gate → Full Encode → Verify & Safe Commit**) probes hardware and software encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`, `libaom-av1`) with live synthetic encodes, enforces VMAF/SSIM quality and space-savings thresholds (default `20%`), verifies full decode integrity, preserves audio/subtitles/chapters, retains originals in a SHA-256-verified recovery area, and supports distributed encoding on authorized peer workers.

### Native Desktop & Mobile Experience
- **Desktop shell**: Frameless native interface with Sidebar, compact Rail, or Top tabs navigation, Grid and List views with three card sizes, stable random shuffle, `Ctrl+K` / `⌘K` Command Palette, docked or detached video player with edge-to-edge fullscreen (keeping the display awake during active playback), external MPV/VLC handoff, and system tray background operation.
- **Android client**: Adaptive Material 3 Expressive layout (floating bottom dock on phones, Navigation Rail + two-pane master-detail on foldables and tablets) with Android 12+ dynamic colors, embedded Media3 / ExoPlayer playback with horizontal seek preview and optional brightness/volume swipe gestures, camera QR pairing, remote PC task triggers, offline playback cache, and SAF **Save a copy** archiving.
- **Four languages**: English, Simplified Chinese (简体中文), Traditional Chinese (繁體中文), and Japanese (日本語).

## Installation & Quick Start

Download the latest release for your platform from [GitHub Releases](https://github.com/YuanZhe-99/Momo-MyGo/releases):

- **Windows**: Run `momo-mygo-setup-<version>-<arch>.exe` (per-user install, no administrator rights required), or extract `Momo-MyGo-<version>-windows-<arch>.zip`.
- **macOS**: Open `momo-mygo-<version>-<arch>.dmg` and drag **Momo MyGo** to `Applications`. Because builds are signed with an Apple Development certificate rather than Apple-notarized, clear the quarantine attribute on first download if Gatekeeper blocks launch:
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"
  ```
- **Linux**: Install the `.deb` package (`sudo apt install ./momo-mygo_<version>_<arch>.deb`), or extract the `.tar.gz` archive and run `./install.sh` for a rootless per-user install under `~/.local` (`libayatana-appindicator3-1` is recommended for the system tray icon).
- **Android**: Install `Momo-MyGo-<version>-android-arm64.apk` (unified ARM64 package bundling `libaria2c.so` for local torrents/magnets and `libeasytier_ffi.so` for built-in non-VPN EasyTier networking) on an ARM64 device running Android 8.0 or newer.

On first launch, add a media folder in **Index-only** mode to scan your collection without moving any files. For live playback transcoding or AV1 optimization on desktop, open **AV1 Optimize** to install the checksum-verified managed FFmpeg runtime in one click, choose a local `ffmpeg` executable, or install `ffmpeg` and `ffprobe` on `PATH`. For complete walkthroughs, see the **[User Guide](doc/en-us/user-guide.md)** ([中文用户指南](doc/zh-cn/user-guide.md)).

### Headless Server & CLI Quick Reference (`momo`)

Every desktop binary supports `--headless` to run the exact same node core, local API, download queue, and mutual-TLS peer service on a Linux server, NAS, or container:

```bash
# Run a headless node with a fixed loopback API port, data folder, and mTLS peer listener
MOMO_API_TOKEN="<at-least-32-char-random-token>" \
  momo --headless --data-dir /srv/momo-data --listen 127.0.0.1:18080 --remote-access --peer-listen 0.0.0.0:42891

# Run in Docker (mounts /data for state and /media read-only or read-write)
docker run -d --name momo \
  -p 42891:42891/tcp \
  -e MOMO_API_TOKEN="<at-least-32-char-random-token>" \
  -v /srv/momo-data:/data \
  -v /mnt/nas/media:/media:ro \
  momo-mygo:local --listen 127.0.0.1:18080 --remote-access --peer-listen 0.0.0.0:42891

# Query node status over the authenticated loopback API
curl -sH "Authorization: Bearer $MOMO_API_TOKEN" http://127.0.0.1:18080/api/v1/status
```

## Build from Source

### Prerequisites

- **Go 1.27.5+** (`mygo` runs automatically via `go tool mygo`; desktop and headless builds work with `CGO_ENABLED=0`).
- **macOS**: Xcode Command Line Tools (`xcode-select --install`).
- **Linux GUI**: GTK 3 development headers and `libayatana-appindicator3-1`.
- **Android**: JDK 17, Android SDK (Platform 36, Build Tools `36.0.0`), Android NDK `29.0.14206865` (`ANDROID_HOME` and `ANDROID_NDK_HOME`), Rust (`stable` with `aarch64-linux-android` target), `protobuf-compiler`, and `libclang` (for building bundled `libeasytier_ffi.so`).
- **Optional runtime media tools**: `ffmpeg` and `ffprobe` on `PATH` for extended stream probing, live playback transcoding, and permanent AV1 encoding.

### Build Commands

```bash
# Launch in development with an isolated data profile
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Package for the current desktop OS and architecture
go tool mygo build .

# Build and verify the unified Android ARM64 package (append -debug for local debug signing)
bash packaging/android/build.sh

# Build the headless Linux / NAS Docker image
docker build -t momo-mygo:local .
```

Desktop build outputs are written under `build/`, and verified Android artifacts (`.apk`, `.aab`, and `-sources.tar`) are written to `build/channels/`. For shared-module workflows and verification commands, see [doc/en-us/development.md](doc/en-us/development.md).

## Network Access & Privacy

Momo MyGo is private and offline-capable by default, making network connections only when you explicitly enable a feature:
- **Zero telemetry**: Never sends analytics, crash reports, library contents, or media titles anywhere.
- **Peer networking (off by default)**: New installations bind `/api/v1` strictly to `127.0.0.1` behind a 256-bit bearer token, open zero external ports, and stay completely silent on the LAN. Turning on **Remote access** binds a persisted OS-assigned dynamic mutual-TLS 1.3 peer TCP port (or a custom `--peer-listen` address), advertises `_mygo._tcp.local.` mDNS (`5353/udp`) with zero custom UDP port occupation, and accepts connections solely from devices you explicitly pair via single-use 6-digit codes.
- **Metadata sources (off by default)**: Built-in online metadata providers and custom JSON catalog endpoints remain disabled until enabled in **Sources**; API keys and session cookies are stored in the OS credential store (or memory only when no keychain is available) and never enter SQLite databases, logs, or peer sync.
- **Updates & optional tools**: Desktop builds contact **GitHub** (`api.github.com`, `github.com`) only when checking for Ed25519-signed app updates, when you explicitly install the managed desktop `aria2` binary in **Download settings**, when you join a standalone built-in EasyTier network (downloading checksum-verified `easytier-core` on demand), or when you explicitly install the managed desktop FFmpeg runtime in **AV1 Optimize** (which downloads from `github.com/FFmpeg-Builds/FFmpeg-Builds` on Windows/Linux and `ffmpeg.martin-riedl.de` on macOS).
- **Local privacy controls**: Includes salted 100,000-round HMAC-SHA256 PIN App Lock (plus Android biometric unlock), instant `Ctrl+Shift+B` / `⌘⇧B` Privacy Blur, and automatic redaction of tokens, cookies, file paths, and titles across logs, notifications, and diagnostic exports.

## Documentation

- **For Users**: [User Guide](doc/en-us/user-guide.md) · [Downloads](doc/en-us/downloads.md) · [Migration (Peach & Jellyfin)](doc/en-us/migration.md) · [Backup & Sync](doc/en-us/backup-and-sync.md) · [AV1 Optimizer](doc/en-us/optimizer.md) · [Android Client](doc/en-us/mobile-client.md)
- **For Developers**: [Architecture](doc/en-us/architecture.md) · [Package & Function Index](doc/en-us/functions/INDEX.md) · [Identity & Storage](doc/en-us/identity-and-storage.md) · [Library & Playback](doc/en-us/library-and-playback.md) · [Automation & Fetch](doc/en-us/automation-and-fetch.md) · [Peer Network](doc/en-us/peer-network.md) · [Global Catalog](doc/en-us/global-catalog.md) · [Interface Design](doc/en-us/interface.md) · [Security & Packaging](doc/en-us/security-and-packaging.md) · [Platform Notes](doc/en-us/platform-notes.md) · [Development](doc/en-us/development.md)
- **Reference & Licensing**: [Upstream & Reference Contracts](doc/en-us/upstream.md) · [Third-Party Notices](doc/en-us/third-party.md) · [Translation Guide](doc/en-us/translation-guide.md) · [Version History](doc/en-us/version-history.md)
- **中文文档**: [文档首页](doc/zh-cn/README.md) · [用户指南](doc/zh-cn/user-guide.md) · [架构设计](doc/zh-cn/architecture.md) · [开发指南](doc/zh-cn/development.md)

## Acknowledgements

- **[MyGo](https://github.com/egoist/mygo)**, **[MyGo-MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore)**, **[MyGo-Network](https://github.com/YuanZhe-99/MyGo-Network)**, and **[MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI)** — Native cross-platform UI framework, shared media node engine, unified 4×4 `NodeID` & overlay networking layer, reactive desktop/mobile components, and packaging toolchain.
- **[Kyokai](https://github.com/YuanZhe-99/Kyokai)** and **[MyAnime](https://github.com/YuanZhe-99/MyAnime)** — Window chrome, setup tour illustration helpers, release signing conventions, metadata merge semantics, and foldable layout patterns.
- **[Peach](https://github.com/peach-mitao/peach)** (and **amane**) and **[Jellyfin](https://github.com/jellyfin/jellyfin)** — Metadata source capability reference, `<movie>` NFO conventions, and read-only migration compatibility.
- **[aria2](https://github.com/aria2/aria2)**, **[FFmpeg](https://ffmpeg.org)**, **[modernc.org/sqlite](https://gitlab.com/cznic/sqlite)**, **[Lucide](https://lucide.dev)**, **[AndroidX Media3](https://developer.android.com/media/media3)**, **[AndroidX Window](https://developer.android.com/jetpack/androidx/releases/window)**, and **[ZXing](https://github.com/zxing/zxing)** / **[zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded)**.

## License

Momo MyGo is licensed under [AGPL-3.0-only](LICENSE). Third-party components, bundled Android native engine sources (`aria2`, OpenSSL, zlib, and EasyTier `v2.7.2`), and license obligations are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [doc/en-us/third-party.md](doc/en-us/third-party.md).
