# Function index

One row per Go package in this repository: its responsibility and the primary types and functions to read first. Every exported and non-trivial declaration carries a Function Explanation Layer doc comment in source (purpose sentence first, followed by `Inputs:`, `Returns:`, `Side effects:`, and `Notes:` where applicable). Shared node, storage, peer, download, and Android bridge packages live in [`github.com/YuanZhe-99/MyGo-MediaCore`](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/en-us/functions/INDEX.md), and shared window chrome, reactive signals, forms, tour, tray, and mobile layout primitives live in [`github.com/YuanZhe-99/MyGo-UI`](https://github.com/YuanZhe-99/MyGo-UI/blob/main/doc/en-us/functions/INDEX.md).

| Package | Role | Start with |
|---|---|---|
| `cmd/momo` | Unified desktop, Android, and `--headless` node entry point, instance/data-dir locking, rollback check, keychain wiring, and lifecycle hooks | `main` |
| `internal/momo` | Host initialization and authenticated local HTTP route extensions for Peach discovery, Jellyfin testing, and unified import jobs | `NewServer`, `ApplyMigration` |
| `internal/momo/avidentity` | Process domain registration (`domain.Install`), catalog code normalization, multi-part parsing, cut-profile extraction, and codeless stem matching | `ParseCode`, `ParseCodeFromRelPath`, `ExtractCutProfile`, `ExtractReleaseTraits`, `CutKindForProfile`, `NormalizeLocalStem` |
| `internal/momo/avidentity/testnfo` | Companion `<movie>` NFO read/write contract tests exercising `MyGo-MediaCore/nfo` with the host parser installed | `TestNFORoundTripAndConflictGuard` |
| `internal/momo/avidentity/testorganize` | Path-template organizer, Dry Run, sidecar binding, and Undo contract tests with the host parser installed | `TestOrganizePlanApplyAndUndo` |
| `internal/momo/avidentity/testscanner` | Incremental scanner, root health guard, and identity reassignment contract tests with the host parser installed | `TestScannerIncrementalAndRootGuards` |
| `internal/momo/providers` | Eight built-in metadata source categories, site policies, independent credential aliases, challenge detection, and health probes | `defaultProviders`, `register`, `probeSite`, `AmaneOfficialProvider`, `StructuredHTMLProvider`, `GfriendsProvider` |
| `internal/momo/migrate` | Read-only `Peach Data` folder snapshot reader, allowlisted `config.toml` parser, artwork/avatar extractor, Jellyfin REST client, and preview/apply matcher | `DiscoverPeach`, `ReadPeachSQLite`, `TestJellyfin`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/momo/gui` | Native MyGo desktop shell and Material 3 Expressive Android views: setup tour, Library/Favorites/History controls, Downloads, Explore, WorkDetail, player & display wake lock, mobile gestures, QR pairing, sync-request notifications and recipient library selection, management views, Settings, and App Lock | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `App.StartDownloads`, `App.requestPeerLibrarySync`, `App.acceptSyncLibraryRequest`, `App.watchPlaybackDisplay`, `App.mobilePlayerPointer`, `ApplyTheme`, `App.NewTray`, `drawSetupArt` |
| `internal/version` | Single product version constant (verified against `mygo.json`) and SemVer comparison | `Version`, `Older` |
| `locales` | ARB localization catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`) and generated type-safe message accessors | `In`, `AppTitle` |
| `tools/checkdocs` | Structural parity checker across `doc/en-us` and `doc/zh-cn` (file lists, heading counts, table rows, and code blocks) | `main` |
