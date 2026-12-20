# Momo MyGo

**A local-first private media manager whose PCs share one deduplicated library.**

Momo MyGo manages media you own or are licensed to use across local disks, external drives, and
mounted NAS paths: titles, catalog codes, studios, performers, tags, series, favorites, ratings,
watch history, companion NFOs, automatic metadata (**Fetch**), and safe file organization. Every PC
runs the same complete node — client and server in one pure-Go + [MyGo](https://github.com/egoist/mygo)
application (`momo`) — so paired computers browse and play each other's libraries as one global
library, back up selected libraries to each other, and optionally optimize storage with verified AV1
encoding. There is no central coordinator and no separate server product; a headless Linux, NAS, or
Docker run is the exact same core, and the Android client connects directly to your paired PCs.

[Documentation](doc/en-us/README.md) · [中文文档](doc/zh-cn/README.md) ·
[Interface design](design/README.md) · [Platform notes](doc/en-us/platform-notes.md) ·
[Roadmap](ROADMAP.md)

**0.2.1** puts [Downloads](doc/en-us/downloads.md) in the main navigation on desktop and Android.
Use **Settings → Download settings** for this device's preferences. Each paired device needs its own
download grant for each library. Existing browse and play permissions stay in place. Upgrades keep
library IDs, field locks and progress, with a verified three-database snapshot before migration.

[Download](https://github.com/YuanZhe-99/Momo-MyGo/releases/latest) for Windows x64 or ARM64,
macOS 14+ on Apple silicon or Intel, Linux x64 or ARM64, and Android 8.0+ ARM64. Android packages
without a suffix include the aria2 engine. The `-store` packages support direct and delegated
downloads without the bundled executable. Use an APK to install on a device. The release also
provides AABs, corresponding engine sources and `SHA256SUMS.txt`.

## What it does

### Local libraries and three-tier identity

- Libraries index folders across local disks, removable drives, and mounted SMB/NFS paths in
  **Index-only** mode by default (never moving or renaming files) or opt-in **Organizing** mode.
- **Work** (`MediaID`), **Edition** (`EditionID`), and **MediaFile** (`FileID`) stay strictly
  separate: files sharing a normalized catalog code whose durations or cuts diverge get independent
  editions so playback progress never bleeds across timelines.
- Fast incremental scans skip unchanged `(size, mtime_ns)` files, relink moved files by streaming
  SHA-256 hash without losing `FileID` or bookmarks, and retain unmounted external drives or NAS
  volumes as browsable offline entries instead of deleting them.
- Pure-Go ISO BMFF (`mp4`/`mov`/`m4v`) and Matroska/WebM (`mkv`/`webm`) container probing with
  optional `ffprobe` enrichment, non-overwriting Kodi/Jellyfin/Peach `<movie>` `.nfo` sidecar
  import/export, and alias-preserving performer, studio, series, and tag merging in **Explore**.

### Peach-compatible Fetch and safe file organization

- Implements the 8-category Peach (`945ae9b` / amane `0.30.0`) metadata source capability matrix
  plus user-configurable `custom` HTTP(S) JSON catalog APIs, including all 29 amane official studio
  domains and prefixes, FC2 numeric routing, Next.js/JSON-LD/DOM extraction, EUC-JP decoding,
  Gfriends avatar indexing, and cover/headshot persistence.
- Network sources start disabled by default, respect per-host rate limits and terms (never bypassing
  access controls or CAPTCHAs), keep API keys and cookies in the OS credential store (or memory
  only), support targeted single-field / single-provider refreshes and per-field provider priorities,
  honor user-locked fields and reviewed works, route disagreements to the **Review** queue, and
  record undoable provenance snapshots.
- Path-template organizer (`{Studio}/{Code}/{Code}.{Ext}`, `{Year}`, `{Series}`, `{Title}`,
  `{Edition}`, `{Resolution}`, `{Part}`) previews every video and companion sidecar move via **Dry
  Run**, journals operations before moving bytes, verifies streaming SHA-256 before deleting
  cross-volume sources, refuses to overwrite existing files, and offers one-click **Undo**, paired
  with a debounced filesystem stability watcher for active NAS copies.

### Read-only Peach and Jellyfin migration

- Unified, idempotent migration wizard joins read-only Peach SQLite databases (`0000`–`0060` and
  legacy schemas opened with `mode=ro` and `query_only=1`), paginated read-only Jellyfin REST user
  data (`IsFavorite`, `Played`, `PlayCount`, `PlaybackPositionTicks`), and indexed local files.
- Four-stage matching (`external_identities` -> normalized code -> longest-prefix `RootMappings`
  path match -> review) preserves locked fields, guards local playback progress with monotonic
  watermarks, and holds back mismatched edition durations for user review instead of applying wrong
  timestamps.

### Peer-to-peer global library and multi-source playback

- Paired PCs form one deduplicated global catalog without a central server: `catalog.db` exchanges
  only lightweight identity and availability (`MediaID`, namespace, code, node, availability,
  revision), hydrating visible page summaries, covers, and full details on demand over mutual TLS 1.3
  and fanning out deterministic paginated FTS5 searches across online authorized nodes.
- **Source Resolver** ranks local and authorized (`can_play`) online remote files by availability,
  codec/container compatibility, measured RTT, resolution, and user policy (`Automatic`, `Best
  quality`, `Fastest start`), preferring **Direct Play** (HTTP `206` Range), then lossless **Direct
  Stream** remuxing, and finally on-demand source-node **Live Transcode** (`720p` / `480p`) —
  strictly temporary, never modifying original media — with timeline-checked automatic failover.

### Selective backup and bilateral user-data sync

- Five per-library backup modes to paired nodes: `Index Only`, allow-listed single-library
  `Metadata Only` (portable `root://N` paths and referenced assets, zero unselected-library leak),
  `Favorites`, `Full`, and `Rule-based / Manual`, with optional periodic schedules, bandwidth caps,
  quotas, resumable mTLS staging, mandatory receiver SHA-256 verification, origin tracking against
  backup loops, and non-destructive **Restore Drills**.
- **Backup is not mirroring:** source deletions never remove backup copies unless `mirror_delete` is
  explicitly enabled on a rule, previewed while the source volume is mounted, and confirmed — moving
  target copies into recoverable `.momo-trash/` rather than hard-deleting.
- Local `.tar.gz` library metadata archive export/import with optional chunked streaming AES-256-GCM
  passphrase encryption (`MOMOENC1`, PBKDF2-HMAC-SHA256 210,000 iterations), plus lock-safe
  three-database `VACUUM INTO` snapshot export and staged pre-open restore.
- Symmetric, library-scoped `userdata_oplog` synchronization replicates favorites (with explicit
  unfavorite tombstones), star ratings, custom lists, watch history, and rewatch-epoch-aware
  per-edition playback progress across PCs and Android only when both peers authorize user-data sync.

### Permanent AV1 optimization

- Disabled by default per library and strictly isolated from live playback transcoding; probes
  candidate encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`, `libaom-av1`) and `libvmaf` /
  `ssim` filters by running actual synthetic test encodes at runtime.
- Five-stage verified pipeline (**Analyze & Lock -> Trial Encode -> Quality & Savings Gate -> Full
  Encode -> Verify & Safe Commit**) preserves audio, subtitles, chapters, and metadata losslessly,
  runs a full `-xerror` null-decode check plus stream/duration/A/V-sync and multi-segment VMAF/SSIM
  verification, enforces the minimum space-savings gate (default `20%`), and commits via durable
  recovery journals (`Replace` with recovery area and bidirectional SHA-256 one-click restore,
  `Keep Both`, or verified local/cross-node `Archive Original`).
- Defers background runs during active playback, battery use, user activity, or low disk space, and
  supports optional distributed encoding across online `can_av1`-authorized peer workers with
  lease reaping and end-to-end SHA-256 verification.

### Desktop shell and Android client

- **Desktop (Windows, macOS, Linux):** native MyGo 1.0 frameless interface with Windows 11 Mica and
  macOS sidebar vibrancy, switchable **Sidebar** / **Rail** / **Top tabs**, system accent or **Momo
  Peach**, `Ctrl+K` / `⌘K` Command Palette, pure-Go ISO/IEC 18004 QR pairing modal, docked or
  pop-out native `ui/video` player (`Media Foundation`, `AVFoundation`, `GStreamer`) with external
  MPV/VLC handoff, system tray / menu bar background mode, user-space login autostart, Ed25519
  signed updates with automatic pre-upgrade database rollback, and English, Simplified Chinese,
  Traditional Chinese, and Japanese catalogs (645 messages).
- **Android (`com.yuanzhe.momomygo`, Android 8.0+, `arm64-v8a`):** adaptive Material 3 Expressive
  client with Android 12+ Material You dynamic colors, floating phone bottom dock, automatic
  left-rail + two-pane master-detail split on unfolded foldables and tablets, embedded AndroidX
  Media3 / ExoPlayer view with in-app audio/subtitle track selection and live transcode switching,
  ZXing camera QR pairing, permission-gated remote PC task triggers, biometric unlock, and SHA-256
  verified container-preserving offline downloads.

## Security and privacy

- **Remote access is off until turned on.** New nodes bind `/api/v1` strictly to loopback
  (`127.0.0.1`) behind a constant-time 256-bit bearer token, open zero peer sockets, and send zero
  LAN discovery packets until remote access is enabled.
- **Pinned mutual TLS 1.3 and scoped grants.** Devices pair via single-use 6-digit codes (5-minute
  TTL, 5-attempt invalidation, leaf-certificate HMAC binding). Permissions (`Browse`, `Play`,
  `Edit`, `Backup`, `AV1`, `Files`) are deny-by-default per `(node, library)`, and revoking a peer
  immediately rejects its certificate and purges its catalog entries, cached metadata, stream
  tickets, covers, and offline files.
- **No path exposure and zero silent overwrites.** Peers address remote media strictly by 128-bit
  `FileID` (never filesystem paths), checked against registered library roots and symlinks. File
  commits use atomic non-overwriting OS primitives (`RENAME_EXCL`, `RENAME_NOREPLACE`,
  `MoveFileExW`, or `O_CREATE|O_EXCL`).
- **Private by default.** Zero telemetry; 100,000-round salted HMAC-SHA256 PIN App Lock with
  cooldown and idle/screen-lock auto-lock; instant `Ctrl+Shift+B` / `Cmd+Shift+B` Privacy Blur; OS
  keychain credential storage; and automatic token/path/title redaction across logs, UI notices,
  desktop notifications, and exported diagnostics.

## Packages and deployment

Release artifacts are built by [`.github/workflows/release.yml`](.github/workflows/release.yml) with
`SHA256SUMS.txt` checksums:

| Platform | Packages |
|---|---|
| Windows (`x64`, `ARM64`) | Per-user NSIS installer (`momo-mygo-setup-<version>-<arch>.exe`, no admin rights) and portable `.zip` (`Momo-MyGo-<version>-windows-<arch>.zip`) |
| macOS 14+ (`arm64`, `amd64`) | Signed `.dmg` disk image (`momo-mygo-<version>-<arch>.dmg`) containing `Momo MyGo.app` |
| Linux (`x64`, `ARM64`) | `.deb` package, `.tar.gz` archive with user-space `~/.local` `install.sh`, and signed update bundles |
| Headless Linux / NAS / Docker | Same `momo --headless` binary (`CGO_ENABLED=0`) or unprivileged multi-stage [`Dockerfile`](Dockerfile) (`debian:bookworm-slim` + `ffmpeg`, `VOLUME /data`, port `42891/tcp`) |
| Android 8.0+ (`arm64-v8a`) | 16 KB page-size aligned `Momo-MyGo-<version>-android-arm64.apk` and `.aab` (`com.yuanzhe.momomygo`) |

Running a headless node on a Linux server, NAS, or Docker container:

```bash
# Direct headless binary with persistent data directory and mTLS peer listener
MOMO_API_TOKEN="<at-least-32-char-random-token>" \
  momo --headless --data-dir /srv/momo-data --remote-access --peer-listen 0.0.0.0:42891

# Multi-stage Docker container (mounts /data and media volumes read-only or read-write)
docker build -t momo-mygo:local .
docker run -d --name momo \
  -p 42891:42891/tcp \
  -v /srv/momo-data:/data \
  -v /mnt/nas/media:/media:ro \
  momo-mygo:local --remote-access --peer-listen 0.0.0.0:42891
```

## Build from source

Requires the latest Go release named in [`go.mod`](go.mod) (`1.27.5`); the MyGo CLI (`v1.0.0-beta.14`)
runs directly via `go tool mygo`. Desktop and core builds require zero `cgo` (`CGO_ENABLED=0`);
Android builds require Java 17, Android SDK (Platform 36), and Android NDK 29. Optional runtime
`ffmpeg` / `ffprobe` on `PATH` enables live transcoding and permanent AV1 optimization.

```bash
# Run in development with an isolated data profile
MOMO_MYGO_PROFILE=dev go run ./cmd/momo

# Package for the current desktop OS or Android arm64-v8a
go tool mygo build .
go tool mygo build -platform android/arm64 .

# Verification gate
gofmt -l cmd internal tools locales
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs
```

## Architecture

[`cmd/momo`](cmd/momo/main.go) uses [MyGo-MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore)
for the node, authenticated local API, mutual TLS peers and three isolated SQLite databases.
`internal/momo` supplies identity rules, metadata sources, import routes and the desktop and Android
interface built with [MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI). While these modules are
unreleased, use the [local development setup](doc/en-us/development.md).

| Storage | Role | Isolation rule |
|---|---|---|
| `catalog.db` | Global lightweight index and sync cursors | Identity and availability only; never stores titles, covers, synopses, or paths |
| `media.db` | Local libraries, works, editions, files, entities, locks, tasks, backup & AV1 state | Full metadata and local file bindings; locked and reviewed fields win over automation |
| `userdata.db` | Favorites, ratings, notes, per-edition progress, watch history, custom lists, op-log | Private user state; synced separately only with explicit bilateral authorization |
| `assets/` & media roots | Cached covers/avatars and actual video files on local disks or NAS | Referenced by content hash and `FileID`; never embedded in SQLite |

Full architectural and per-package documentation: [architecture.md](doc/en-us/architecture.md),
[identity-and-storage.md](doc/en-us/identity-and-storage.md), and
[functions/INDEX.md](doc/en-us/functions/INDEX.md).

## Acknowledgements

- **[MyGo](https://github.com/egoist/mygo)** — cross-platform native desktop and mobile application
  framework, UI toolkit, localization generator, updater, and packaging toolchain.
- **[Kyokai](https://github.com/YuanZhe-99/Kyokai)** and **[MyAnime](https://github.com/YuanZhe-99/MyAnime)**
  — window chrome, platform integration, release signing patterns, multi-source metadata merging,
  and adaptive foldable layout conventions within the MyApps family.
- **[Peach](https://github.com/peach-mitao/peach)** (and **amane**) and
  **[Jellyfin](https://github.com/jellyfin/jellyfin)** — reference for metadata source compatibility,
  NFO conventions, and read-only library/user-state migration.
- **[modernc.org/sqlite](https://gitlab.com/cznic/sqlite)**, **[Lucide](https://lucide.dev)**,
  **[AndroidX Media3](https://developer.android.com/media/media3)**,
  **[AndroidX Window](https://developer.android.com/jetpack/androidx/releases/window)**, and
  **[ZXing](https://github.com/zxing/zxing)** /
  **[zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded)**.

## License

Momo MyGo is licensed under [AGPL-3.0-only](LICENSE). Third-party components and their license
obligations are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[doc/en-us/third-party.md](doc/en-us/third-party.md).
