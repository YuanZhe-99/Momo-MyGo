# Upstream and reference projects

This document records the reference projects, external APIs, database schemas, and runtime media engine contracts that Momo MyGo integrates with or maintains compatibility against.

## Reference projects

| Project | Role in Momo MyGo | Contract & License Boundary |
|---|---|---|
| **MyGo** (`egoist/mygo`) | Native cross-platform UI toolkit, window chrome, video player, i18n, updater, and packager | Direct dependency (`MIT`, latest tag in `go.mod`) |
| **MyGo-MediaCore** (`YuanZhe-99/MyGo-MediaCore`) | Shared node core, three-database SQLite storage, mTLS peers, sync, downloads, website sessions & playback relay, streaming, optimizer, and Android host bridge | Direct module (`AGPL-3.0-only`, published tag in `go.mod`) |
| **MyGo-Network** (`YuanZhe-99/MyGo-Network`) | Shared `4×4` `NodeID` consensus, lifecycle-aware `bridge.Manager`, three-channel `peerdisc` & `_mygo._tcp.local.` `landisc` discovery, persisted dynamic TCP ports, duplicate-mesh arbitration, `netaddr` filtering, and on-demand `easytier-core` downloader | Direct module (`MIT`, published tag in `go.mod`) |
| **MyGo-UI** (`YuanZhe-99/MyGo-UI`) | Shared frameless desktop shell, reactive signals, forms, centered columns, setup tour primitives, tray helpers, and mobile navigation | Direct module (`MIT`, published tag in `go.mod`) |
| **Peach** (`peach-mitao/peach`) & **amane** | Metadata source capability matrix, `<movie>` NFO fields, and read-only `Peach Data` migration schema | Reference baseline `945ae9bbcc3f6fb3a98271d8ac22a6a347497041` (amane `0.30.0` `b8cd4ff27a7a56c6c2ac88358a091d57b2f684d3`); format and route reference only (zero source copied) |
| **Jellyfin** (`jellyfin/jellyfin`) | Read-only REST user-state and primary cover migration | REST API contract verified against Jellyfin `12.4.0`; protocol reference only (zero source copied) |
| **Kyokai** & **Nextcloud MyGo** (`YuanZhe-99/Kyokai`) | Desktop window chrome, 3D setup tour geometry helpers (`tourart.go`), Retina tray templates, and release signing patterns | Same-author `AGPL-3.0-only` Go/UI patterns only (excludes Rust mesh core and privileged OS helper) |
| **MyAnime** (`YuanZhe-99/MyAnime`) | Multi-source field merge rules, progress watermark merging, and foldable two-pane breakpoint behavior | Behavior reference only (`GPL-3.0`, Dart; zero source copied) |
| **MyVidComp** | Multi-segment perceptual quality evaluation and trial-encode workflow | Clean-room Go implementation in `MyGo-MediaCore/optimizer` (zero Rust source copied) |

## Peach schema and metadata source matrix

### `Peach Data` storage contract (`0000`–`0060`)
- **SQLite ledger (`database/ledger.db`)**: Across migrations `0000_legacy_schema.sql` through `0060_asset_content_translation.sql` (58 tables), active local videos satisfy `medium = 'video' AND disposal IS NULL AND location != 'online'`. Multiple cuts sharing a catalog code can coexist as distinct `asset` rows with separate `duration` values (`catalog_title`, `original_title`, `name`, `play_count`, `watch_ratio`, `leave_ratio`, `rating` on a `0–100` scale, `field_owners`, `mutation_revision`). Profile favorites reside in `asset_preference` (default profile `local-default`), and timestamped playback positions reside in `activity_event` (`position_seconds`, `duration_seconds`, `occurred_at`).
- **Configuration & generated assets**: `config.toml` defines library roots under `[directories]`, `[media.library_catalog.*]`, `[media.storage_roots.*]`, and legacy `[media.locations]` / `[media.mounts]` / `[media.libraries]` (while `[tunnel].token` and `secrets/` hold private credentials that Momo MyGo never reads). Generated artwork resides under `generated/covers/`, `generated/covers/front/`, `generated/cover-thumbs/`, `generated/posters/`, `generated/snapshots/` (3×3 tiled contact sheets), `generated/avatars/performer-<id>.img` (magic-byte bitmap payloads), and `generated/logos/`.

### Metadata route matrix
`internal/momo/providers` implements eight built-in route categories aligned with Peach and amane `0.30.0` (plus user-defined `custom` JSON catalog APIs):

| Route | Sources | Contract notes |
|---|---|---|
| **Local (`local`)** | Companion `<movie>` `.nfo` & local posters | Offline XML and root-bounded poster parsing |
| **Official (`official`)** | 29 amane official studio domains, Prestige, FALENO, DAHLIA | Prefix routing, embedded-digit prefix normalization, 5-digit CID padding |
| **General (`general`)** | r18.dev, DMM/FANZA, AVBase, JavBus, JavDB | JSON/`__NEXT_DATA__`/JSON-LD/HTML extraction; optional per-site cookies; `VerifyCodeMatch` on JavDB |
| **Category (`category`)** | MGStage, 1pondo, AVSOX | Namespace-routed amateur and uncensored catalogs |
| **FC2 (`fc2`)** | FC2 product page, FC2CMADB, FC2PPV-DB, JAVten, JavArchive | Numeric `FC2-PPV-*` routing (FC2PPV-DB provides text metadata without covers) |
| **Additional (`amane_opt`)** | FC2Club, FreeJavBT, AIRAV | Disabled by default |
| **Regional (`western`)** | Vixen Media Group, StashDB, ThePornDB | Disabled by default; StashDB and ThePornDB require per-site API keys |
| **People (`people`)** | Seesaa Wiki, av_neme, minnano-av, AVWikiDB, Instagram, Gfriends | Performer aliases (EUC-JP on Seesaa Wiki) and `Filetree.json` avatar resolution on Gfriends |

The 29 amane official studio keys are `ATTACKERS`, `BEFREE`, `BI`, `BIBIAN`, `DAS`, `EBODY`, `FITCH`, `HAJIME_KIKAKU`, `HONNAKA`, `HUNTER`, `IDEA_POCKET`, `KAWAII`, `KIRAKIRA`, `MADONNA`, `MIMAN`, `MKO_LABO`, `MOODYZ`, `MUKU`, `MVG`, `NANPA_JAPAN`, `OPPAI`, `OPERA`, `PREMIUM_BEAUTY`, `ROOKIE`, `S1`, `TAMEIKEGORO`, `TOSATSU`, `V`, and `WANZ_FACTORY`.

## Jellyfin REST contract

- **Authentication**: Requests present `Authorization: MediaBrowser Client="Momo MyGo", Device="Momo MyGo", DeviceId="momo-mygo-import", Version="..."` (plus `Token` / `X-Emby-Token`). Standard accounts authenticate via `POST /Users/AuthenticateByName` (returning `AccessToken` and `User.Id` without requiring administrator privileges); API-key authentication resolves usernames via `GET /Users` with `GET /Users/Me` and `GET /Users/Public` fallbacks.
- **Paginated item & user-data queries**: `GET /Users/{userId}/Items` with `Recursive=true`, `IncludeItemTypes=Movie,Video`, `Fields=Path,MediaSources,ProviderIds,Overview,Genres,Tags,People,Studios,ProductionYear,PremiereDate`, `EnableUserData=true`, `SortBy=SortName`, `SortOrder=Ascending`, `StartIndex`, and `Limit` returns deterministic pages with `Path` / `MediaSources[].Path`, `UserData` (`IsFavorite`, `Played`, `PlayCount`, `PlaybackPositionTicks` in 100-nanosecond ticks, `LastPlayedDate`), and `ImageTags["Primary"]` (`GET /Items/{id}/Images/Primary`). Cross-user reads without admin privileges return `HTTP 403`.

## Media engines and runtime contracts

- **Pure-Go SQLite (`modernc.org/sqlite v1.64.0`)**: Runs with `CGO_ENABLED=0`, WAL journaling, `NORMAL` synchronous mode, `foreign_keys = ON`, `busy_timeout = 5000`, `_txlock = immediate`, and FTS5 full-text indexes across `catalog.db`, `media.db`, and `userdata.db`. Online backups and scoped exports use `VACUUM INTO` followed by `PRAGMA integrity_check` so live WAL writers never corrupt snapshots.
- **FFmpeg & AV1 encoder probing**: `MyGo-MediaCore/ffmpegbin` resolves custom, private managed (`<dataDir>/bin`, optionally downloaded on desktop user request as checksum-verified GPL-3.0 FFmpeg `9.1` builds from `BtbN/FFmpeg-Builds` on Windows/Linux and Martin Riedl on macOS), bundled, `PATH`, and OS package-manager `ffmpeg`/`ffprobe` binaries. Hardware encoders listed in `ffmpeg -encoders` (`av1_nvenc`, `av1_qsv`, `av1_amf`) frequently fail at runtime when driver libraries or GPU blocks are absent, and FFmpeg distributions vary in `libvmaf` support (falling back to `ssim`) and 10-bit pixel format support. `MyGo-MediaCore/optimizer` therefore validates every candidate encoder and quality filter with a live synthetic encode before offering it, while keeping hardware H.264/HEVC live-transcoding encoders (such as macOS VideoToolbox) strictly separate from permanent AV1 encoders.
- **Desktop `ui/video` & Android Media3**: MyGo `ui/video` (`v1.0.0-beta.19`) provides native hardware-accelerated playback (`Media Foundation`, `AVFoundation`, `GStreamer`) and window-level display wake integration, without desktop multi-track audio/subtitle switching APIs or frame-zero `IMFSourceReader` guarantees on H.264 edit-list MP4s. On Android, `MyGo-MediaCore/androidhost` embeds AndroidX Media3 / ExoPlayer (`1.5.1`) for full in-app audio/subtitle track selection, `MediaCodec` capability discovery, window-brightness and player-gain controls, and `FLAG_KEEP_SCREEN_ON` management.
- **Transfer & overlay engines (`aria2` & `EasyTier`)**: `aria2` is controlled exclusively over loopback JSON-RPC with a random per-launch secret, isolated `.momo-staging/downloads` directories, and SHA-256/hard-link publication into libraries. The unified Android package bundles both `aria2 1.37.0` (`libaria2c.so`) and `EasyTier v2.7.2` (`libeasytier_ffi.so`, loaded in-process via `dlopen` in `no_tun` userspace mode without touching Android's VPN slot), while desktop users can optionally install Motrix's `1.37.0-motrix.28` `aria2` build, connect an external RPC server, or download `easytier-core v2.7.2` on demand.

## Interface family

`internal/momo/gui` follows the MyApps native design language used across Kyokai, EasyTier MyGo, and Nextcloud MyGo. The frameless window supports Sidebar, Rail, or Top tabs navigation. The floating content pane has an `8 pt` inset and a `44 pt` header for the title and actions. Settings opens as a modal sheet. Zinc neutrals pair with the OS accent or **Momo Peach** and Lucide vector icons. Android uses adaptive Material 3 Expressive layouts for phones, foldables and tablets.
