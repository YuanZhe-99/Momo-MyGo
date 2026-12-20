# Function index

One row per Go package: its role and the declarations to read first. Declarations carry the
Function Explanation Layer in their doc comments (first sentence: purpose; then inputs, returns,
side effects and notes where non-trivial).

| Package | Role | Start with |
|---|---|---|
| `cmd/momo` | Unified PC node entry point (desktop GUI and `--headless`), startup `SecretStore.IsAvailable()` gating, `OnLocaleChanged`, and redacted rollback error logging | `main` |
| `internal/momo` | Register the host and attach authenticated import handlers to the shared server | `NewServer`, `ApplyMigration` |
| `internal/momo/avidentity` | Install legacy ID prefixes and parse codes, parts, traits and timeline markers | `init`, `ParseCode`, `ExtractCutProfile` |
| `internal/momo/providers` | Register eight source groups, site policies, credential aliases and probes | `defaultProviders`, `register`, `probeSite` |
| `internal/momo/gui` | Native MyGo 1.0 desktop shell (v0.2 tokens, Kyokai-aligned 3D `tourart.go`, WebP/GIF decoding, icon-only player HUD, Retina tray templates) and Material 3 Expressive Android client (phone/foldable/tablet via `MyGo-UI/mobile`), setup tour, Library, Explore, WorkDetail, History, Command Palette, QR Pairing, foreground sync, playback gestures and display power management, management views, Settings, and App Lock | `New`, `App.Focus`, `App.MobileView`, `App.Start`, `App.syncMobileLibrary`, `App.mobilePlayerPointer`, `App.setPlaybackAwake`, `App.watchPlaybackDisplay`, `ApplyTheme`, `App.NewTray`, `drawSetupArt` |
| `internal/momo/migrate` | Read-only single `Peach Data` folder importer (`DiscoverPeach`, allowlisted `config.toml`, WAL-safe snapshot, `0–100`→`1–5` ratings, `leave_ratio` progress, entities/categories/lists, `generated/` artwork & `.img` avatars, 3×3 snapshot center crop) and Jellyfin REST connector (username→UUID, pagination, primary covers) with strict `TargetLibraryID` online-on-disk matching, structured `ReasonCode`s, and progress updates | `DiscoverPeach`, `ReadPeachSQLite`, `ReadJellyfinItems`, `Preview`, `Apply` |
| `internal/version` | Product version | `Version`, `Older` |
| `locales` | Four ARB catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`) and generated accessors | `In`, `AppTitle` |
| `tools/checkdocs` | Documentation mirror check | `main` |

The `avidentity/testnfo`, `avidentity/testorganize` and `avidentity/testscanner` suites exercise public APIs with the application parser installed.

## Shared dependencies

For Library, start with `App.mobileLibraryToolbar`, `App.mobileLibraryFilters`, `App.libraryOrderMenu` and `Node.QueryLibrary`. Both views use one set of ordering preferences. Android uses `Node.LibraryFacets` to load choices for the current device and library scope.

For [downloads](../downloads.md), start with `App.StartDownloads`, `App.downloadsPage`, `App.mobileDownloads`, `App.downloadPanel`, `App.changeDownloadGrant` and `App.openDownload`. The host uses `mediagui.DownloadPanel.Transfers` for the queue and `DownloadPanel.Preferences` for device settings. `forms.CenteredColumn` bounds content inside each desktop pane.

For [Android packaging](../development.md), `packaging/android/build.sh` selects the channel, `sources.sh` gathers the corresponding engine sources and `verify.py` checks native files against the channel and build input. `test_verify.py` covers stale input and both channel directions.

Use `github.com/YuanZhe-99/MyGo-MediaCore` for node, storage, media and Android packages. See the [public package index](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/en-us/functions/INDEX.md). `github.com/YuanZhe-99/MyGo-UI` supplies `chrome`, `reactive`, `theme` and `mobile`.
