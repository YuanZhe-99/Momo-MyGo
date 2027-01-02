# Momo MyGo Documentation

Momo MyGo is a local-first private media manager for **Windows, macOS, Linux, headless NAS / Docker, and Android**, built in Go with [MyGo](https://github.com/egoist/mygo), [MyGo-MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore), [MyGo-Network](https://github.com/YuanZhe-99/MyGo-Network), and [MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI). Every computer runs the same complete node (client and server in one `momo` binary), and paired devices form one deduplicated global library without a central server.

`doc/en-us/` is the authoritative English specification and `doc/zh-cn/` is its complete Simplified Chinese mirror.

## Guides and Reference

### Users and Operators

| Document | Audience | Covers |
|---|---|---|
| [user-guide.md](user-guide.md) | Users & Operators | Installation, adding libraries, Fetch & Review, Dry Run / Undo organization, online browsing, device pairing & Sync, downloads, migration, playback, AV1 optimization, headless CLI, local data, updates, uninstallation, and troubleshooting |
| [webmedia.md](webmedia.md) | Users & Developers | Opt-in online sources, channels and categories, isolated website verification, native vs. website playback, and separate resource review |
| [downloads.md](downloads.md) | Users & Developers | Local HTTP(S) and BitTorrent/magnet downloads, delegated paired-device download grants, managed & external `aria2`, unified Android bundling, and SAF archiving |
| [migration.md](migration.md) | Users & Developers | Read-only, idempotent `Peach Data` folder and Jellyfin REST connectors, target-library online matching, timeline guards, and preview decisions |
| [backup-and-sync.md](backup-and-sync.md) | Users & Developers | Per-library × per-device `Stream \| Sync`, durable sync requests, zero-retransfer deduplication, outage guards, initial-sync strategies, recovery area, local snapshots, and `userdata_oplog` sync |
| [optimizer.md](optimizer.md) | Users & Developers | Permanent AV1 optimizer: live synthetic encoder probing, five-stage verified pipeline, VMAF/SSIM & savings gates, recovery area, and distributed peer workers |
| [mobile-client.md](mobile-client.md) | Users & Developers | Android Material 3 Expressive phone/foldable/tablet UI, Media3 ExoPlayer & swipe gestures, display wake lock, camera QR pairing, biometric lock, and offline cache |

### Architecture, Storage, and Media Workflows

| Document | Audience | Covers |
|---|---|---|
| [architecture.md](architecture.md) | Developers | Single-node module layers, four-tier configuration scopes, `--headless` parity, foreground/background task lifetimes, and authenticated local `/api/v1` boundaries |
| [functions/INDEX.md](functions/INDEX.md) | Developers | Single-package-single-row directory of repository Go packages, responsibilities, and primary entry declarations |
| [identity-and-storage.md](identity-and-storage.md) | Developers | Three-tier identity (`Work` / `Edition` / `MediaFile`), catalog code & timeline matching, three-database SQLite isolation (`v3` / `v22` / `v5`), watch-history coalescing, and safe snapshots |
| [library-and-playback.md](library-and-playback.md) | Developers | Incremental two-pass scanning, root health guards, pure-Go container probing, NFO sidecars, duplicate cleanup, cross-library moves, and multi-source playback |
| [automation-and-fetch.md](automation-and-fetch.md) | Developers | Eight-category metadata Fetch matrix, custom JSON APIs, user-assisted browser verification, field locks & Review queue, path-template organizer, and stability watcher |

### Networking, Interface, and Platform Integration

| Document | Audience | Covers |
|---|---|---|
| [peer-network.md](peer-network.md) | Developers | Unified three-channel discovery, pinned Ed25519 mutual-TLS 1.3 protocol v2, pairing preview & multi-address failover, display-name propagation, and `/peer/v1` authorization |
| [global-catalog.md](global-catalog.md) | Developers | Lightweight incremental catalog sync, remote browse/sort/facet queries, TTL metadata hydration, distributed FTS5 search, and revocation purge |
| [interface.md](interface.md) | Developers | Native frameless MyGo desktop shell, design tokens, centered pane layouts, navigation & scroll restoration, Grid/List/shuffle controls, icon-only player HUD, and four-locale ARB catalogs |
| [platform-notes.md](platform-notes.md) | Users & Developers | OS-specific integration details for Windows, macOS, Linux, headless/Docker, and Android, automated & auxiliary Darwin verification coverage, and known limitations |

### Security, Packaging, Development, and Reference

| Document | Audience | Covers |
|---|---|---|
| [security-and-packaging.md](security-and-packaging.md) | Developers | App Lock, Privacy Blur, log/header redaction, OS keychain & autostart, Ed25519 signed updates with DB rollback, unified 16 KB Android verification, CI/CD runner routing, Linux-hosted Darwin checks, and release publishing |
| [development.md](development.md) | Developers | Build prerequisites, cache-warm & full verification gates, shared `MyGo-MediaCore` / `MyGo-Network` / `MyGo-UI` workflows, unified Android packaging, and testing principles |
| [upstream.md](upstream.md) | Developers | Reference project contracts (MyGo, MyGo-MediaCore, MyGo-Network, MyGo-UI, Peach, amane, Jellyfin, Kyokai, MyAnime, MyVidComp) and runtime media/database behaviors |
| [third-party.md](third-party.md) | Users & Developers | Direct dependencies, bundled engine licenses, trademark attributions, and open-source distribution obligations |
| [translation-guide.md](translation-guide.md) | Contributors | Structural mirror rules between `doc/en-us/` and `doc/zh-cn/`, prose style, and English–Chinese glossary |
| [version-history.md](version-history.md) | Users & Developers | Chronological SemVer release changelog and checked upstream dependency versions |

## Upstream versions

Go and MyGo follow their latest stable release and latest tag rather than fixed historical pins. Shared modules, native bridges, and reference baselines reflect the current `go.mod` and verified contracts:

| Component | Version / Baseline | Source of Truth |
|---|---|---|
| Go | `1.27.5` | `go.mod` |
| MyGo | `v1.0.0-beta.20` | `go.mod` |
| MyGo-MediaCore | `v0.7.2` | `go.mod` |
| MyGo-Network | `v0.4.0` | `go.mod` |
| MyGo-UI | `v0.3.1` | `go.mod` |
| SQLite (`modernc.org/sqlite`) | `v1.64.0` | `go.mod` |
| `golang.org/x/net` / `image` / `sys` / `text` | `v0.65.0` / `v0.49.0` / `v0.51.0` / `v0.45.0` | `go.mod` |
| Built-in video players | MyGo `ui/video` (`Media Foundation` / `AVFoundation` / `GStreamer`) & AndroidX Media3 `1.11.2` | `go.mod` / `MyGo-MediaCore/androidhost` |
| Android native libraries | AndroidX WebKit `1.18.0`, AndroidX Window `1.5.1` / `1.4.0`, `zxing-android-embedded` `4.3.0`, ZXing Core `3.6.0` | `MyGo-MediaCore/androidhost` & `MyGo-UI/mobile/androidstyle` |
| Overlay mesh engine (`EasyTier`) | `v2.7.2` (Android bundled `libeasytier_ffi.so` / desktop on-demand `easytier-core`) | `MyGo-MediaCore/peer` & `MyGo-Network/etcores` |
| Transfer engine (`aria2`) | `1.37.0` + OpenSSL `3.5.10` + zlib `1.3.1` (Android `libaria2c.so`) / `1.37.0-motrix.30` (optional desktop managed install) | `MyGo-MediaCore/download` |
| FFmpeg & AV1 encoders | External/custom/`PATH` discovery or optional desktop managed FFmpeg `9.1` install + live synthetic probes | [optimizer.md](optimizer.md), [upstream.md](upstream.md) |
| Peach reference | Latest public release (including prereleases), default branch and their respective amane versions | [upstream.md](upstream.md) |
| amane service reference | Latest service release and default branch, checked independently of Peach and Android client tags | [upstream.md](upstream.md) |
