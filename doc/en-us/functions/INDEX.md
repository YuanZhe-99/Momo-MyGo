# Function index

One row per Go package: its role and the declarations to read first. Declarations carry the
Function Explanation Layer in their doc comments (first sentence: purpose; then inputs, returns,
side effects and notes where non-trivial).

| Package | Role | Start with |
|---|---|---|
| `cmd/momo` | Unified PC node entry point (desktop GUI and `--headless`) | `main` |
| `internal/androidhost` | MyGo Kotlin native module for Android: Material You palette, MediaCodec AV1/HEVC detection, Jetpack Window hinge posture, Keystore, biometrics, ZXing QR scanning, orientation lock, and Media3 ExoPlayer `native.View` with track selection | `NewHost`, `NewExoPlayerView` |
| `internal/backup` | Selective multi-node backup (all 5 modes, rate limiting, SHA-256 dedup), resumable transfer, verified restore & restore drill, and paginated bilateral `userdata_oplog` sync | `RunRule`, `RunRestoreDrill`, `RestoreBackupCopy`, `PushUserdataToPeer`, `SyncUserdataFromPeer`, `MountRoutes` |
| `internal/config` | Node data directory and atomic `node.json` configuration | `DefaultDataDir`, `LoadOrCreate`, `Save` |
| `internal/core` | Single-node engine, scan/fetch/review/organize/watcher/task orchestration, cancellation, catalog reconciliation, and `FileID` stream guard | `Open`, `Node.Status`, `Node.ScanAllLibraries`, `Node.RunFetchMissing`, `Node.PlanLibraryOrganize`, `Node.ResolveLocalStreamFile`, `Node.CancelTask` |
| `internal/fetch` | Peach-compatible 8-category Fetch engine, concrete rate-limited adapters (opt-in, in-memory credentials, CAPTCHA/Cloudflare refusal), TTL cache, canonical lock-respecting merger, conflict review, and undoable provenance | `NewEngine`, `DefaultProviders`, `Engine.FetchWork`, `Engine.UndoBatch` |
| `internal/gui` | Native MyGo 1.0 desktop shell and Material 3 Expressive Android client (phone/foldable/tablet via `ui/mobile`), setup tour, Library, Explore, WorkDetail, `ui/video` & Media3 players, Review, Organize, Sources, Tasks, Settings, App Lock, and tray | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `ApplyTheme`, `App.NewTray` |
| `internal/identity` | 128-bit hex IDs, code normalization, and Work/Edition/File types | `ValidID`, `ParseCode`, `MediaIDForCode`, `SameTimeline` |
| `internal/migrate` | Read-only Peach SQLite & Jellyfin REST connectors, root path mapping, timeline-safe merge, and idempotent import | `ReadPeachSQLite`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/nfo` | Kodi/Jellyfin/Peach `<movie>` XML sidecar parser, non-overwriting atomic writer, companion cover finder | `Parse`, `WriteFileAtomic`, `FindCompanionNFO`, `FindCompanionCover` |
| `internal/optimizer` | Runtime AV1 encoder prober, 5-stage verified pipeline, recovery-area restore, and mTLS `can_av1` worker routes | `ProbeEncoders`, `OptimizeFile`, `RestoreOriginal`, `MountWorkerRoutes` |
| `internal/organize` | Safe cross-platform path templates, Dry Run planner, conflict protection, journaled moves, and one-click Undo | `RenderTemplate`, `PlanLibrary`, `ApplyPlan`, `UndoBatch` |
| `internal/peer` | Ed25519 mutual TLS 1.3 peer identity, single-use 6-digit pairing, pinned HTTPS transport, manifest/snapshot catalog sync, source-node FFmpeg transcoding, scoped remote manage, and opt-in LAN discovery | `LoadOrCreateIdentity`, `NewServer`, `PairWithPeer`, `PingPeer`, `NewDiscovery` |
| `internal/platform` | User-space login autostart descriptors and platform application (`reg.exe`, XDG `.desktop`, LaunchAgent `.plist`) | `BuildAutostartSpec`, `ApplyAutostart`, `ApplyFileAutostart` |
| `internal/privacy` | Salted HMAC-SHA256 PIN App Lock, cooldown, idle timeout, and redacted desktop notifications | `LockState.SetPIN`, `LockState.VerifyPIN`, `FormatRedactedNotification` |
| `internal/probe` | Pure-Go ISO BMFF/MKV container analyzer, streaming SHA-256, and optional `ffprobe` enrichment | `File`, `HashFile` |
| `internal/resolver` | Multi-source playback scorer (`best`/`fastest`/`quality`), client capability matching, and timeline-safe failover | `ResolveCandidates`, `ResolveCandidatesWithCaps`, `ResolveFailover` |
| `internal/safefs` | Non-overwriting filesystem primitives: exclusive temp files, symlink-checked root containment, SHA-256 staged copy, and unique conflict-free moves | `PathWithinRoot`, `MoveNoOverwrite`, `MoveToUniqueNoOverwrite`, `StageCopyNoOverwrite`, `CreateExclusiveTemp` |
| `internal/scanner` | Incremental library walker, moved-file relinker, multi-edition splitter, and offline volume retention | `ScanLibrary`, `ScanReport` |
| `internal/server` | Versioned loopback HTTP + SSE API (`/api/v1/...`) with bearer auth | `New`, `Server.Start`, `Server.Shutdown`, `Server.Token` |
| `internal/storage` | Three isolated SQLite DBs (`catalog.db`, `media.db`, `userdata.db`), FTS5, entities, automation tables, and `VACUUM INTO` snapshots | `Open`, `Store.QueryGlobalCatalog`, `Store.QueryWorksFiltered`, `Store.MergeEntities`, `Store.CreateOrganizeBatch`, `Store.RedactLog`, `Store.SnapshotAll` |
| `internal/streaming` | Ephemeral 128-bit loopback tickets for remote mTLS Range proxy and temporary FFmpeg remux/transcode | `NewManager`, `CanLiveTranscode`, `Manager.Issue`, `Manager.ServeHTTP` |
| `internal/updater` | Ed25519 signed release manifest verifier and pre-upgrade `VACUUM INTO` snapshot/rollback | `VerifyManifest`, `VerifyArtifactSHA256`, `PrepareSafeUpgrade`, `RollbackUpgrade` |
| `internal/version` | Product version | `Version`, `Older` |
| `internal/watcher` | Debounced filesystem stability watcher for local and NAS library roots | `New`, `Watcher.Run`, `Watcher.Poll` |
| `locales` | Four-locale ARB catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`) and generated accessors | `In`, `AppTitle` |
| `tools/checkdocs` | Documentation mirror check | `main` |
