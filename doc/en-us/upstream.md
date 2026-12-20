# Upstream and reference projects

What Momo MyGo takes from each reference project, and what has been verified. Pre-work findings
are grouped into **actually verified**, **source-confirmed**, **pending real device or later
workflow**, and **open user decisions**.

## Reference projects

| Project | Role | Verified |
|---|---|---|
| Peach (`peach-mitao/peach`) | Metadata and import reference | Fixed at `945ae9bbcc3f6fb3a98271d8ac22a6a347497041` (amane `0.30.0` `b8cd4ff27a7a56c6c2ac88358a091d57b2f684d3`). All 61 migrations (`0000`–`0060`) executed on synthetic data; full source matrix confirmed |
| Jellyfin (`jellyfin/jellyfin`) | Read-only import | Live isolated `12.4.0` loopback server verified: admin vs non-admin auth, `403` cross-user denial, pagination, `Path`/`MediaSources`, `UserData`, and idempotent ID lookup |
| Kyokai (`YuanZhe-99/Kyokai`) | MyGo interface, platform engineering, tray, updates, permissions, mobile | Boundary confirmed (`385088d`): adopt Go/MyGo 1.0 shell & tray patterns (`AGPL-3.0-only`); exclude Rust `kyokai-core`/EasyTier FFI and privileged OS helper |
| MyAnime (`YuanZhe-99/MyAnime`) | Matching, metadata merge, progress merge, foldable breakpoint | Source-confirmed (`1faf478`, Dart, `GPL-3.0`, behavior only); no general disk scanner or organizing template engine |
| MyVidComp (plan label: `MyVideoComp`) | Transcoding, encoder detection, parameters, VMAF workflow | Archived Rust `0.5.0` (`98bfc37`) source-reviewed; clean-room native Go implementation chosen (zero Rust source copied) |

## Verification status · 2026-12-16

### Actually verified

- **SQLite (`modernc.org/sqlite v1.64.0`):** Windows 11 ARM64, `CGO_ENABLED=0`, WAL mode, FTS5,
  50,000-row synthetic insert (918 ms, 4,886,528 B snapshot vs 5,488,894 B JSON payload), and
  concurrent `VACUUM INTO` snapshot during uncommitted deletes passing `integrity_check`. Adopted in
  Workflow 01 across three isolated databases (`catalog.db`, `media.db`, `userdata.db`).
- **Peach full schema migrations (`0000`–`0060`):** All 61 SQL files (`0000_legacy_schema.sql`
  through `0060_asset_content_translation.sql`, 58 tables) executed cleanly with `foreign_keys = ON`
  and `integrity_check = ok`. Confirmed seeded default profile `('local-default', 'local', 'Default', 1)`,
  two distinct `asset` rows sharing code `SORA-042` (`duration` 7200 s and 8040 s, columns
  `catalog_title`, `original_title`, `name`, `play_count`, `watch_ratio`, `rating`, `field_owners`,
  `mutation_revision`), per-profile likes in `asset_preference`, and playback events in
  `activity_event` (`position_seconds`, `duration_seconds`).
- **Jellyfin `12.4.0` isolated live server:** Temporary Windows ARM64 portable instance bound
  strictly to `127.0.0.1` indexed 3 synthetic videos + NFOs (`Summer Harbor Walk`, two `SORA-042`
  cuts). Verified deterministic paging (`StartIndex=0&Limit=2` -> 2, `StartIndex=2&Limit=2` -> 1,
  `TotalRecordCount=3`), non-admin (`IsAdministrator=false`) reading own items with `Path` and
  `MediaSources[0].Path` present and `UserData` (`IsFavorite=true`, `Played=true`, `PlayCount=2`,
  `PlaybackPositionTicks=12500000`), cross-user query returning `HTTP 403`, and idempotent lookup
  by stable Jellyfin `Id`. Temporary instance and files removed after verification.
- **FFmpeg / AV1 runtime probes:**
  - Windows 11 ARM64 (`jellyfin-ffmpeg 7.1.4-3`, temporary probe): `libsvtav1` (SVT-AV1 v3.1.2,
    ARM64 NEON) passed synthetic `128×128` encode (`exit=0`); `av1_amf` listed in `-encoders` but
    failed at runtime (`DLL amfrt32.dll failed to open`); no `libvmaf` (only `vmafmotion`).
  - Debian WSL2 ARM64 (`FFmpeg 7.1.6`): `libaom-av1` and `libsvtav1` passed synthetic `128×128`
    encode; `av1_nvenc` failed without `libcuda.so.1`; no QSV, AMF, or `libvmaf`.
  - macOS Apple M1 ARM64 (2026-12-17, Homebrew `ffmpeg 9.1_1`): `libsvtav1` (`4.3.0`, 10-bit)
    passed real multi-track encode + 3-point `libvmaf` (`3.2.1`, score 99.09, -78.5% size) and
    `ssim`; VideoToolbox H.264/HEVC hardware decode/encode verified for live transcoding only
    (`HasH264HWEncode=true`, `HasHEVCHWEncode=true`); Apple M1 has no AV1 hardware decode or
    encode (`HasAV1HWDecode=false`, no `av1_videotoolbox`), strictly separated from AV1 encoders.
  - Conclusion: encoder availability MUST always be verified by an actual synthetic encode probe.
- **MyGo `v1.0.0-beta.13` `ui/video`:** Windows 11 ARM64 upstream `TestPlays` and `TestSeek` passed.
  `TestReaderFrames` failed 4/4 times returning frame 4 at 233.3333 ms instead of frame 0; source
  inspection of `ui/video/reader_windows.go` confirmed Windows-on-Arm `IMFSourceReader` ignores
  MPEG-4 edit lists and incurs H.264 B-frame reorder latency. Do not rely on `ui/video.NewReader`
  alone for frame-zero accuracy. Source inspection of MyGo `v1.0.0-beta.14` (2026-12-17) confirmed
  `ui/video` still exposes no desktop audio or subtitle track-selection APIs.

### Source-confirmed

Peach `docs/guide/SOURCES.md`, `src/peach/sources/*.py`, `metadata_amane.py`, `gfriends.py`,
`minnano_av.py`, `avwikidb.py`, `western_catalog.py`, `western_tpdb.py`, and `library_nfo.py`
confirm these upstream routes (no live providers queried or accepted for Momo yet):

| Route | Sources | Source files / scope |
|---|---|---|
| Official | amane 29 makers, Prestige, FALENO, DAHLIA | `metadata_amane.py`, amane `official.py`; prefix, cast, label, artwork |
| General | r18.dev, DMM/FANZA, AVBase, JavBus, JavDB | `sources/{r18dev,dmm,avbase,javbus,javdb}.py`; JavBus cookie, JavDB optional login |
| Amateur | MGStage, Seesaa Wiki, av_neme | `sources/seesaa.py`, `metadata_routes.py`; release and alias resolution separate |
| Uncensored | 1pondo, AVBase, JavBus, JavDB, AVSOX | `sources/onepondo.py`, `metadata_amane.py`; 1pondo requires local clues |
| FC2 | JavDB, FC2, FC2CMADB, FC2PPV-DB, JAVten, JavArchive | `sources/{fc2,fc2cmadb,fc2ppvdb,javten,javarchive}.py`; FC2PPV-DB lacks covers |
| amane optional | FC2Club, FreeJavBT, AIRAV | Present in amane `0.30.0`; disabled in Peach default chain |
| Western | Vixen Media Group, StashDB, ThePornDB | `western_{catalog,artwork,profiles,tpdb}.py`; StashDB/TPDB require API keys |
| People & avatars | minnano-av, AVWikiDB, Instagram, Gfriends | `minnano_av.py`, `avwikidb.py`, `gfriends.py` (`Filetree.json` index); Instagram needs cookie |

The 29 amane official manufacturer keys are ATTACKERS, BEFREE, BI, BIBIAN, DAS, EBODY, FITCH,
HAJIME_KIKAKU, HONNAKA, HUNTER, IDEA_POCKET, KAWAII, KIRAKIRA, MADONNA, MIMAN, MKO_LABO, MOODYZ,
MUKU, MVG, NANPA_JAPAN, OPPAI, OPERA, PREMIUM_BEAUTY, ROOKIE, S1, TAMEIKEGORO, TOSATSU, V, and
WANZ_FACTORY.

### Pending real device or later workflow

- Native macOS `x64` (Intel) execution; native macOS `arm64` (Apple M1) GUI, AVFoundation
  playback, `.app` bundle, LaunchAgent, and FFmpeg 9.1/VideoToolbox verified on 2026-12-17
  (Touch ID / Keychain interactive prompt remains opt-in).
- Native `x64` Windows and Linux hardware execution (cross-builds verified; ARM64 Windows and WSL2
  Debian ARM64 executed live).
- Physical multi-machine LAN / virtual-NIC peer tests (WSL2 <-> Windows host node tests track
  virtualized network differences explicitly).
- Hardware GPU AV1 encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`) on equipped discrete GPUs, Windows
  `libvmaf` builds (`libvmaf` verified on macOS Apple M1 FFmpeg 9.1; SSIM fallback verified on
  Windows ARM64 FFmpeg 8.1.3), and optional external FFmpeg distribution policy.
- Desktop in-app multi-track audio/subtitle switching once upstream `mygo/ui/video` exposes track
  APIs (built-in `ui/video`, external player handoff via `mygo.Shell.OpenPath`, fullscreen, PiP,
  and Android Media3 1.5.1 in-app track selection are implemented).
- Live external Fetch upstream network runs under user-authorized credentials (per-provider Go
  adapters and deterministic `httptest` contract suites are implemented in `internal/momo/providers`,
  defaulting to disabled / `unverified` or `waiting_auth`).

### Open user decisions

- None blocking Workflows 01–09. All three UI decisions are confirmed (`design/README.md`),
  `MyVidComp` is handled via clean-room native Go implementation without copying Rust source, and
  synthetic Peach/Jellyfin probes resolved schema and API questions without touching personal data.

## Interface family

`design/` and `internal/momo/gui` follow the shell Kyokai, EasyTier MyGo, and Nextcloud MyGo share: no
system title bar, navigation on the window's material (Sidebar, Rail, or Top tabs), floating pane
8 points from the edges whose 44-point header is the title bar, Settings as a sheet over the
window, MyGo's zinc neutrals with desktop accent or Momo Peach, and Lucide line icons.
