# Version history

## 0.4.6 — 2027-01-02

- The desktop verification window now appears on the same display as Momo and allows remote desktop capture. People who can view your shared desktop can see the sign-in page.
- In **Sources**, sign in once and keep approved cookies across restarts when secure storage is available. Clear one site or all sites at any time. Sites can still expire a session or require verification. Sign-in and checks stay inside Momo.
- [Fetch](automation-and-fetch.md) pauses batch lookups and their verification prompts while you fetch a single film. Requests to each site are spaced farther apart. Improved work matching, Japanese release dates and duplicate handling for people and tags.
- Website pages, site JSON, resource searches and artwork use a browser engine. Headless nodes need Chromium, Chrome or Edge for website access. The Docker image includes Chromium. On macOS, headless nodes use only Keychain entries available without a prompt.
- [Online](webmedia.md) adds equal-width categories, horizontal wheel scrolling and page numbers. Returning to a cached page restores your position. Open a film to see its details and recommendations, then start playback from the cover.
- Save or remove online favorites from cards, details or the player. Paired devices sync changes after reconnecting, even without a shared library. Both devices need this update for online favorites. Website sign-ins and playback links stay on the device.
- Updated MyGo-MediaCore to `v0.7.2`. Go `1.27.5`, MyGo `v1.0.0-beta.20`, MyGo-UI `v0.3.1`, MyGo-Network `v0.4.0` and MyGo-Helper `v0.1.2` checked, unchanged. Compared Peach `v0.65.0` (prerelease) and `master` at `945ae9b`, both using amane `0.30.0`. Independently checked the amane service `v0.33.3` and `main` at `42d734b`.

## 0.4.5 — 2027-01-02

- [Fetch](automation-and-fetch.md) can reuse a verified session for other works on the same site. Each work has its own request. Sessions expire after 15 idle minutes and the window reopens if the site requires another check.
- Manual lookups open a private verification view on supported devices. DMM can visit its account pages. Choose **Return and recheck** on desktop or **Recheck** on Android to retry the original request. You can skip the source or put the request aside. The window distinguishes a connection check from works waiting for metadata.
- Identical field proposals no longer create repeated review requests. Automatic Fetch skips works under review and works already reviewed. Manual lookups can still fill gaps.
- [Online browsing](webmedia.md) allows same-site language fallback by default. Website language settings are available in Online, Sources and General settings. Improved category detection, paging and loading of dynamic pages.
- Updated MyGo-MediaCore to `v0.7.1`. Go `1.27.5`, MyGo `v1.0.0-beta.20`, MyGo-UI `v0.3.1`, MyGo-Network `v0.4.0` and MyGo-Helper `v0.1.2` checked, unchanged. Compared Peach `v0.65.0` (prerelease) and its default branch, both using amane `0.30.0`.

## 0.4.4 — 2027-01-01

- The built-in player detects stalled remote playback even when the decoder reports no error. It retries the selected source and can continue on another source for the same part and cut. Seeking while paused keeps playback paused.
- Direct Play switches away from unresponsive paths sooner. Live transcoding delivers shorter fragments for faster startup. Automatic source selection considers the quality sent to the player and the capabilities of the source computer.
- After you complete a site check, [Fetch](automation-and-fetch.md) can continue the original task in the same private window. A second check on a detail page keeps the session open. Matching respects field locks, reviewed data and batch undo. Improved publisher, work and performer matching and filling missing fields from additional sources.
- [Online](webmedia.md) rejects unexpected language changes, refreshes category names when you change language and preserves selected filters. MissAV offers daily, weekly and monthly charts and site ordering on additions and category results. Cards show a rank only when the site provides one.
- Updated MyGo-MediaCore to `v0.7.0` and MyGo to `v1.0.0-beta.20`. Go `1.27.5`, MyGo-UI `v0.3.1`, MyGo-Network `v0.4.0` and MyGo-Helper `v0.1.2` checked, unchanged. Compared Peach `v0.65.0` (prerelease) and its default branch, both using amane `0.30.0`.

## 0.4.3 — 2026-12-29

- MissAV follows the app language for browsing, search, film details and playback. Cards show the available title with the catalog code in uppercase, without opening each film.
- The player toolbar can hide and restore related films during MissAV and Jable playback.
- Opening the desktop app manually brings up the window. The option to start in the tray or menu bar applies only at login.
- Updated MyGo to `v1.0.0-beta.19`. Go `1.27.5`, MyGo-UI `v0.3.1`, MyGo-Network `v0.4.0`, MyGo-MediaCore `v0.6.0` and MyGo-Helper `v0.1.2` checked, unchanged.

## 0.4.2 — 2026-12-28

- Fixed MissAV listings that included numbered channels as films and missed cover images. MissAV and Jable now show recommendations from the selected film in a native list beside or below the player. Full screen hides the list.
- The embedded view expands the site's own player and controls when uniquely identified. Linux supports optional WebKitGTK 6.0. Android supports separate WebView profiles, in-app verification and cleanup on close or backgrounding. See [platform requirements](platform-notes.md) and [online playback](webmedia.md).
- Updated MyGo-MediaCore to `v0.6.0`. Go `1.27.5`, MyGo `v1.0.0-beta.17`, MyGo-UI `v0.3.1`, MyGo-Network `v0.4.0` and MyGo-Helper `v0.1.2` checked, unchanged.

## 0.4.1 — 2026-12-28

- Online browsing and magnet search open directly with persistent source switches. MissAV and Jable support editable domains, same-host redirects and variable path prefixes. Windows and macOS use WebView2 and WKWebView respectively for film pages when available. Play hands off to the website automatically when its own player is required.
- Go `1.27.5`, MyGo `v1.0.0-beta.17`, MyGo-UI `v0.3.1` and MyGo-Network `v0.4.0` checked, unchanged. Updated MyGo-MediaCore to `v0.5.1` for shared browser sessions and playback relay.

## 0.4.0 · 2026-12-27

- Back now restores the actual entry, edition, filters, page and reading position across desktop, phone and foldable views. Playing directly from History returns there in one step.
- Added opt-in [online browsing](webmedia.md), on-device online favorites, playback of supported video choices and a separate resource review flow. A confirmed download stays visible in the results with a shortcut to the new queue entry. Actual site access and playback depend on authorization and site capabilities.
- Grouped source checks by purpose and site. Verification retries affected works with the original batch and field choices. Updated FC2 lookup routes and partial metadata handling.
- Android recovers paired catalogs immediately on first display and resume. Playback uses bounded concurrent source lookups and preserves explicit seeks during compatible source changes and recovery.
- Checked Go `1.27.5`, MyGo `v1.0.0-beta.17` and MyGo-UI `v0.3.1` (unchanged). Updated MyGo-MediaCore to `v0.5.0` and MyGo-Network to `v0.4.0`.

## 0.3.5 · 2026-12-27

- Fixed an issue where hovering over Maximize after closing Settings could stop showing Windows Snap Layouts.
- Updated MyGo-UI to `v0.3.1`. Checked Go `1.27.5`, MyGo `v1.0.0-beta.17`, MyGo-Helper `v0.1.2`, MyGo-Network `v0.3.2` and MyGo-MediaCore `v0.4.0`.

## 0.3.4 · 2026-12-27

- Search settings by option, including playback, downloads and privacy. Clicking outside keeps the panel open. Window shortcuts stay in the active panel.
- Pairing separates connecting from finishing setup. Media browsing, synchronization, task review, player controls and mobile navigation now give the current action more space. Existing downloads take priority and the new transfer form retains its draft in memory.
- Reserved separate interfaces for online search, playback resolution and magnet search. No external source is configured. Downloads still require a user action.
- Updated MyGo-MediaCore to `v0.4.0`, MyGo-UI to `v0.3.0` and MyGo-Network to `v0.3.2`. Checked Go `1.27.5`, MyGo `v1.0.0-beta.17` and MyGo-Helper `v0.1.2`.

## 0.3.3 · 2026-12-26

- Keep verified addresses entered by hand after pairing, including `.local` names. A delayed announcement from a previous pairing cannot overwrite the new device address. Stopping remote access withdraws advertised routes while keeping independent local choices.
- Prefer working IPs before looking up backup names during automatic checks. Keep alternative networks when address lists fill up. Hidden desktop windows suspend unnecessary standalone CLI polling while passive listeners remain available.
- Keep offline library sync requests available for retry and cancellation after the last address disappears. Skip unchanged network latency and preference writes.
- Updated MyGo-MediaCore to `v0.3.2`, MyGo-Network to `v0.3.1` and MyGo to `v1.0.0-beta.17`. Checked Go `1.27.5`, MyGo-UI `v0.2.0` and MyGo-Helper `v0.1.2`, unchanged.

## 0.3.2 · 2026-12-26

- Reduced background DNS and network work. Hidden device views stop enumerating interfaces. Automatically saved `.local` names use live LAN service records, and a recently verified IP gets priority during routine checks. Manually entered names remain available.
- Pairing now previews the selected device and its certificate before submitting the code. A reverse request during the pairing commit cannot remove the new pairing. Changing the listener or device identity retires old invitations.
- Connections keep their selected network even when multiple networks share an address. Delayed routes refresh affected devices. Overlapping folder notifications wait for separate quiet intervals before triggering a scan.
- Updated MyGo-MediaCore to `v0.3.1`, MyGo-Network to `v0.3.0`, MyGo-UI to `v0.2.0` and MyGo-Helper to `v0.1.2`. Go `1.27.5` and MyGo `v1.0.0-beta.16` were checked and remain unchanged.

## 0.3.1 · 2026-12-25

The unified 16 KB page-aligned Android build bundled `libeasytier_ffi.so` (`EasyTier v2.7.2`) and `libaria2c.so`. It added Material 3 controls for built-in EasyTier and the `BackgroundSuspend` policy. Peer networking adopted persisted OS-assigned TCP ports, shared `_mygo._tcp.local.` LAN mDNS and three-channel `NodeID` discovery (`MyGo-MediaCore v0.2.2`, `MyGo-Network v0.2.1`, `MyGo-UI v0.1.3`). No database schema migration was required.

- **Unified Android package & bundled `libeasytier_ffi.so` (`EasyTier v2.7.2`)**: Removed the legacy `-store` Android channel split across `packaging/android/{build.sh,verify.py,test_verify.py,sources.sh}`, `.github/workflows/{ci,release}.yml`, and documentation. Android now ships one unified 16 KB page-aligned ARM64 APK/AAB bundling `libmygoapp.so`, `libaria2c.so` (`aria2 1.37.0`), and `libeasytier_ffi.so` (`EasyTier v2.7.2`), verified byte-for-byte with 16 KB ELF `PT_LOAD` checks, merged `AndroidManifest.xml` (`MyGoIdentityProvider` + `<queries>`) inspection, `zipalign`, and `apksigner`, accompanied by a matching `-sources.tar` archive containing both `aria2` and EasyTier `v2.7.2` sources and licenses.
- **Android EasyTier and background suspension.** The Material 3 card added profile creation, editing, deletion, enable switches and a **Keep existing secret** option. It displays engine readiness, virtual IP, domain, peer count and assistant delegation. Android visibility events were connected to `Node.SetForeground` so idle clients could suspend network observation, pause built-in EasyTier and mDNS, and release the assistant binding.
- **Zero fixed ports & unified 3-channel `NodeID` discovery**: Adopted `MyGo-MediaCore v0.2.2` and `MyGo-Network v0.2.1` persisted OS-assigned dynamic TCP ports (`0.0.0.0:0` persisted into `node.json`, automatically migrating legacy `:42891` defaults) and shared `_mygo._tcp.local.` mDNS (`224.0.0.251:5353`, retiring custom `42890/udp`), with on-demand `Node.RefreshDiscovery` across Channel 1 (`EasyTier MyGo`), Channel 2 (Built-in EasyTier), and Channel 3 (`LAN` mDNS). Surfaced per-network discovered devices (`Name`, `4×4` `NodeID`, **Copy ID**, **Connect**) directly underneath each `EasyTier MyGo` and Built-in EasyTier network on both Desktop and Android, and upgraded `MyGo-UI` to `v0.1.3` (fixing narrow-pane Settings row wrapping). Updated all four ARB catalogs (`1,641` messages/locale) and `design/Mobile.html`.

Upgraded `MyGo-MediaCore` to `v0.2.2`, `MyGo-Network` to `v0.2.1`, and `MyGo-UI` to `v0.1.3`. Go `1.27.5` and MyGo `v1.0.0-beta.16` were checked and remain unchanged.

## 0.3.0 · 2026-12-25

Introduced the unified MyGo 3-way networking experience (`EasyTier MyGo` App Network Assistant, desktop standalone `--no-tun` Built-in EasyTier with on-demand core download, and coexisting Direct/LAN discovery), unified `4×4` MyGo `NodeID` identity with live Android sibling consensus, and merged Android channel manifest verification (`MyGo-MediaCore v0.2.1`, `MyGo-Network v0.1.4`; additive zero-wipe `media.db` migration 22).

- **Unified `4×4` MyGo `NodeID` & Android live consensus**: Wired `androidhost.RegisterNetworkBridge` at startup (`cmd/momo/main.go`) and foreground resume (`mobile_sync.go`) so Android uses `MyGoIdentityProvider` (`${applicationId}.mygo.netid`), `BridgeService` `Os.socketpair` FDs, and `ConnectivityManager` link snapshots, hot-updating the displayed `4×4` `NodeID` (`e4a9 1c08 7b3d 2f10`) and peer status live without restart whenever sibling consensus converges. Configured `Node.StartNetwork` with `AppID: "com.yuanzhe.momomygo"`, `AppName: "Momo MyGo"`, `ServiceName: "momo"`, and `UseAppAssistant: true` by default; surfaced the `4×4` `NodeID` with one-click copy on Desktop and Android **Devices** / **Pairing** / peer cards, `--headless` startup output, and `/api/v1/{status,network/status}` while keeping all existing SQLite `identity.NodeID` primary keys and Ed25519 TLS 1.3 `CertSHA256` pins 100% intact and auto-populating peers' `4×4` `NodeID` on connection (`media.db` migration 22 also purges legacy cached Fusion sentinels, Fake-IPs, link-local IPs, and bare DNS zones).
- **Desktop & Android Material 3 3-way networking UI**: Added the **Connect via EasyTier MyGo App Network Assistant** card (master toggle, `Connected · X shared networks` / `Not detected` / `Off` status badge, Android non-VPN coexistence badge alongside Clash/third-party VPNs, and shared EasyTier & Tailscale networks list), the **Built-in EasyTier Networks** card (desktop standalone `--no-tun` add/edit/join/remove profiles with write-only secrets, automatic on-demand `easytier-core` `v2.7.2` download status, and automatic **Managed by EasyTier MyGo** delegation badge via `arbitrator`; clear zero-duplicate overlay guidance on Android), and **Direct addresses & LAN discovery** (always coexisting with Channel 1 so standalone Tailscale/EasyTier peers still receive clean `LAN`, `.local`, `*.ts.net`, `*.et.net`, and `SelfIPv4` endpoints, plus per-peer live endpoint status & RTT on both desktop and Android, and `4×4` `NodeID` / `http(s)://` URL pairing input). Added 55 localized messages across all four ARB catalogs (`1,639` messages/locale) and updated `design/{Nodes,NodesPair,Mobile}.html`.
- **Android dual-channel manifest verification**: Extended `packaging/android/verify.py`, `test_verify.py`, and `build.sh` to verify via `aapt2 dump xmltree` on both **Full** and **Store** channels that `MyGo-MediaCore/androidhost`'s exported `MyGoIdentityProvider` (`com.yuanzhe.momomygo.mygo.netid`) and `<queries>` (`com.yuanzhe.easytiermygo`, `MAIN`/`LAUNCHER`, `IDENTITY_PROVIDER`, `MYGO_NETBRIDGE`) merge cleanly.

Upgraded `MyGo-MediaCore` to `v0.2.1` and added direct dependency `MyGo-Network v0.1.4`. Go `1.27.5`, MyGo `v1.0.0-beta.16`, and `MyGo-UI v0.1.2` were checked and remain unchanged.

## 0.2.10 · 2026-12-25

Fixed desktop and cross-device playback progress persistence and resume (including pure `Stream`-mode paired devices with no synced libraries) and removed the redundant personal-data snapshot switch so personal data always syncs and backs up automatically (`MyGo-MediaCore v0.1.12`, `MyGo-UI v0.1.2`; zero database schema migrations).

- **Reliable desktop post-readiness resume seek & progress saving**: Stopped issuing `vp.Seek` before the native media engine reaches `vp.Ready()` (preventing Windows Media Foundation from dropping pre-metadata seeks while optimistically reporting the requested position), holding startup audio at zero volume (`SetVolume(0)` rather than `SetMuted(true)`) until the post-ready seek lands and retrying if playback resets near `00:00`. Added a 20-second periodic desktop progress auto-save (`desktopAutoSaveInterval`) with a 60-second peer push throttle, switched player navigation, docked flush, window close, and quit hooks to synchronous SQLite commits (`savePlayerProgressSync`), triggered immediate async peer pushes on desktop pause/seek/exit/favorites/custom-list/watch-history actions (and Android seeks), and launched an initial async `SyncCycle` on desktop startup.
- **Automatic cross-device progress sync in Stream & Sync modes**: Updated `MyGo-MediaCore` so explicit `UpdateEditionProgress` calls always force-flush `userdata_oplog` (even for `< 15s` / `< 30s` deltas), `PushUserdataToPeer` and `SyncUserdataFromPeer` fail over across ranked `Tier 1 > Tier 2 > Tier 3` addresses, inbound `/peer/v1/userdata/push` immediately triggers `Node.notify()`, `GetWorkDetail` and `OpenPlaybackSession` run bounded on-demand peer userdata pulls before `ResolveEditionProgress` (with single-part `Edition.DurationMs` backfill), `ModeDirectPlay` forwards HTTP `HEAD` range probes cleanly with deterministic container MIME fallbacks, and watch-history tombstones replicate across authorized peers.
- **Always-on personal-data sync & snapshot simplification**: Removed the **"Include personal data"** toggle (`sync-snap-ud`) from **Sync → Local snapshot** and `design/Sync.html` so local snapshots always include and restore favorites, ratings, custom lists, watch history, and playback progress unconditionally. Clarified **Sync** Stream-mode rows to note automatic personal-data sync, displayed the **Stream only** header state and enabled top-bar **Sync now** whenever paired peers exist, removed the conditional permission gate around Android's personal-data badge, and prevented short `paneHeader` titles from collapsing to `"…"` beside long subtitles. Updated all four ARB catalogs (`1,584` messages/locale) and added two-node Stream-mode resume regression coverage.

Upgraded `MyGo-UI` to `v0.1.2` and moved `MyGo-MediaCore` to `v0.1.12`. Go `1.27.5` and MyGo `v1.0.0-beta.16` were checked and remain unchanged.

## 0.2.9 · 2026-12-24

Added tiered device removal and `Sync → Stream` downgrade protection, comprehensive button busy/feedback states and localized sync/peer error messages, auto-healing plus manual clearing for stuck sync errors and Task Center alerts, symmetric unpair/unlink with clean re-pair session resets, remote playback disconnect recovery, reliable local/remote progress resume and persisted volume application, and non-clipping desktop header layouts (`MyGo-MediaCore v0.1.10`; zero database schema migrations).

- **Tiered device removal & downgrade safety**: Replaced single-click removal on desktop **Devices** with a tiered confirmation modal (`removePeerModalOverlay`). Stream-only and mobile devices show a clear confirmation dialog; computers with active two-way `Sync` libraries or in-progress transfers list every affected library, offer a non-destructive **"Switch all to Stream only (keep paired)"** action (`Node.DowngradePeerAllSyncToStream`), and require checking an explicit acknowledgement box before enabling permanent removal. Switching a synced library from `Sync` back to `Stream` now confirms via a lightweight modal (`downgradeConfirmModalOverlay`), and Android **Devices** replaces single-tap removal with an inline two-step confirmation panel noting cleared offline cached videos. Local media files on disk are always preserved. Also widened the active desktop peer card cleanly while editing addresses and added an empty-library guidance row when a device has no local libraries yet.
- **Button feedback & error localization**: Added busy spinners and double-click guards across desktop and Android controls plus semantic dismissible feedback banners (`ok` / `info` / `warn` / `danger`) and full `peer`/`peersync` error localization in `uiErr`. **Devices → Sync now** now executes a full `Node.SyncAllNow` pass (catalog + symmetric library sync + personal data) with clear online/offline summaries; **Test connection / Reconnect** (desktop and Android), **Allow connections**, local/peer address refresh and save, device rename, manual pairing **Connect** and **New code**, **Sync → Sync now** (reporting "Up to date — checked just now" when idle), sync request cards, guard actions, validated rate-limit saves (rejecting non-numeric inputs instead of resetting to Unlimited), recovery cleanup, and snapshot export/import all display immediate busy and completion feedback.
- **Clearing persistent sync errors & Task Center alerts**: Added inline **Retry** and **Clear error** (`ClearSyncPeerLibraryError`) buttons on `SyncStateError` rows, **Dismiss warning** (`DismissOrphanedLibraryGuard`) on orphaned local guards, automatic dismissal of stale top-level sync error banners upon recovery, and per-card **Dismiss** (`DismissTask`) plus header **Clear alerts** (`ClearAttentionTasks`) in **Tasks**. Underlying sync engine improvements automatically reconcile resolved path-conflict `sync_deferred_ops` on pull cycles and Review dismissal, auto-resolve stale sync tasks upon recovery/unlink/revocation, prune revoked peers from `sync_library_guards`, and reconcile remote-originated `paused_warning` mirrors on reconnect while keeping local storage guards strictly manual-resume only.
- **Symmetric unpair/unlink & clean re-pair lifecycle**: `RevokePeer` now notifies online peers over pinned mTLS (`POST /peer/v1/unpair`) so both sides unpair symmetrically, and offline peers converge automatically upon receiving certificate-pinned `HTTP 403 {"error":"peer_revoked"}` with a calm notice. Downgrading `Sync → Stream` notifies the peer bilaterally (`GuardActionUnlinked`) and converges offline peers via `GET /peer/v1/sync/libraries`. Re-pairing runs `ResetPeerSessionOnPair` on both sides so both computers start cleanly in `Stream` mode with fresh sync/catalog/userdata cursors while preserving Tier 1 manual override addresses. Added 71 localized messages across all four ARB catalogs (`1,585` messages/locale) and updated `design/{Nodes,Sync,Tasks,Player}.html`.
- **Playback disconnect recovery, resume accuracy, remembered volume & header overflow fixes**: Loopback remote streaming now dynamically refreshes peer endpoints, fails over across ranked `Tier 1 > Tier 2 > Tier 3` addresses, aborts stalled half-open TCP sockets via a per-read idle watchdog, and supports `?startMs=` fast `-ss` live-transcode seeking; desktop and Android players automatically retry transient single-source disconnects in place, render an explicit **Retry** action at the last valid timestamp, and re-`prepare()` ExoPlayer when recovering from `STATE_IDLE`. Desktop playback now guards initial resume seeks until the asynchronous media engine reaches metadata/frame readiness (preventing dropped pre-metadata seeks and `00:00` progress overwrites), `Node.ResolveEditionProgress` matches synced `userdata_oplog` progress across Stream-mode devices with distinct random `EditionID`s via `identity.SameTimeline`, desktop player volume and mute state persist in `gui.json` and apply immediately upon opening each video (and Android **Remember volume / brightness** captures the active level immediately when toggled on), and desktop `paneHeader`, detached/fullscreen player bars, and `topBar` now truncate long/codeless titles and badges cleanly so right-hand window caption buttons (`—`, `□`, `×`) are never clipped.

Moved `MyGo-MediaCore` to `v0.1.10`. Go `1.27.5`, MyGo `v1.0.0-beta.16`, and `MyGo-UI v0.1.1` were checked and remain unchanged.

## 0.2.8 · 2026-12-24

Upgraded peer address recognition, invalid TUN filtering, MagicDNS/mDNS domain auto-discovery, and three-tier manual-plus-auto endpoint synchronization (`MyGo-MediaCore v0.1.7`; `media.db` additive migration 21).

Local interface enumeration now directly excludes proxy TUN adapters (`Meta`, `Mihomo`, `Clash`, `sing-box`, `Surge`, tiny `/30`–`/32` point-to-point proxy links), RFC 2544 Fake-IP ranges (`198.18.0.0/15`), overlay DNS service IPs (`100.100.100.100` / `100.100.100.101`), and container/VM bridges (`docker0`, `br-<hex>`, `veth*`, `WSL`, `Default Switch`, `VMnet*`, `bridge100`, `vmenet*`) while preserving physical LAN adapters and valid overlay mesh subnets (including macOS `utun` Tailscale and EasyTier subnets). Nodes now automatically detect verified mDNS (`<hostname>.local`), Tailscale MagicDNS (`*.ts.net` via local `100.100.100.100:53` PTR + CLI fallback), and EasyTier MagicDNS (`*.et.net` / custom TLD via local `100.100.100.101:53` PTR, `easytier-cli` fallback, and receiver-side PTR enrichment), with Fake-IP-bypassing pinned mTLS dialing so `.ts.net` and `.et.net` connect cleanly even when a local proxy intercepts DNS with `198.18.0.0/15`.

Separated manual and automatic endpoints in `media.db` migration 21 (automatically dropping legacy Fake-IP/reserved IPs while preserving legacy user hostnames as manual overrides) and implemented strict three-tier priority with full cross-tier failover: **Tier 1** device-local manual overrides (`manual_addresses_json`), **Tier 2** host-shared manual addresses (`node.json` `PeerAdvertiseAddrs`, actively pushed to online peers via `POST /peer/v1/device/endpoints`), and **Tier 3** auto-detected endpoints (`remote_endpoints_json`). Pairing QR URIs are budgeted to `<= 340` bytes while `/pair`, `/ping`, `/catalog/manifest`, and `/device/endpoints` sync full endpoint lists, refresh retired IPs automatically, and directly purge self-IP collisions and certificate-mismatched auto endpoints.

Updated the desktop and Android **Devices** views with a **This device's addresses** panel (filtered auto-detected endpoints, refresh action, and editable host-shared manual addresses), network/tier badges on paired device cards, and a two-section peer address editor separating read-only shared/auto endpoints (with per-endpoint status and latency) from device-local manual overrides. Added 21 localized messages across all four ARB catalogs (`1,514` messages/locale) and updated `design/Nodes.html`.

Upgraded MyGo from `v1.0.0-beta.15` to `v1.0.0-beta.16` and moved `MyGo-MediaCore` to `v0.1.7`. Go `1.27.5` and `MyGo-UI v0.1.1` were checked and remain unchanged.

## 0.2.7 · 2026-12-24

Added one-click managed desktop FFmpeg installation, smart cross-platform FFmpeg discovery, in-app missing-FFmpeg guidance, and rich redacted diagnostics exports (`MyGo-MediaCore v0.1.6`; zero database schema migrations).

Desktop **AV1 Optimize** now probes FFmpeg and encoders automatically on open. When FFmpeg is not installed, it displays a clear **FFmpeg not installed** setup card (instead of listing all five encoders as unavailable) with a one-click **Install FFmpeg** button that downloads and SHA-256-verifies pinned GPL-3.0 FFmpeg `9.1` binaries (`BtbN/FFmpeg-Builds` on Windows/Linux, Martin Riedl on macOS) into `<dataDir>/bin` with live download progress and PE/ELF/Mach-O validation, a **Choose ffmpeg…** file picker for portable or custom installations (`node.json` `ffmpegPath`, resettable back to automatic detection), copyable OS-specific install commands, and an official download-page link. When FFmpeg is present, **AV1 Optimize** shows its active source (`App-managed` / `Custom path` / `System`), allows removing the managed runtime without touching system installs, and adds a collapsed-by-default **Probe details** disclosure showing the redacted FFmpeg version and per-encoder failure reasons.

Unified FFmpeg and FFprobe discovery (`MyGo-MediaCore/ffmpegbin`) across `optimizer`, `streaming`, `peer`, and `probe` now checks custom paths, `<dataDir>/bin`, bundled directories, inherited `PATH`, fresh Windows `HKCU`/`HKLM` registry `Path` entries plus WinGet/Scoop/Chocolatey directories (detecting newly installed FFmpeg on **Re-check** without restarting), and macOS/Linux Homebrew and standard package prefixes, while hiding Windows subprocess console windows everywhere.

Enriched **Settings → Updates & diagnostics** and `momo-diagnostics.json` (`GET /api/v1/diagnostics`) with strictly path-redacted FFmpeg/FFprobe availability, active source, version, VMAF/SSIM support, probed AV1 encoder capabilities and redacted failure reasons, recent tasks, and recent optimizer jobs. Added 24 localized messages across all four ARB catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`; 1,493 messages/locale) and updated `design/Optimizer.html`.

Moved `MyGo-MediaCore` to `v0.1.6`. Go `1.27.5`, MyGo `v1.0.0-beta.15`, and `MyGo-UI v0.1.1` were checked and remain unchanged.

## 0.2.6 · 2026-12-23

Simplified paired-device permissions to lower everyday setup friction (`media.db` additive migration 20). Pairing two devices now automatically enables streaming (`Stream`), delegated paired-device downloads, bilateral personal-data sync, and desktop AV1 optimization assistance across all regular local libraries (excluding internal `<dataDir>/cache/offline` caches) until the device is removed. Removed the library `Off` mode and redundant **Sync personal data**, **Allow downloads**, and **AV1 helper** toggles from the desktop **Devices**, **Sync**, and mobile **Devices** views; desktop peers switch cleanly between **`Stream | Sync`**, while paired phones automatically stream and download without per-library switches.

Fixed outgoing sync-library requests getting stuck after an initial delivery failure. Failed outgoing requests now display clear error badges and **Retry** / **Cancel request** buttons (and waiting requests offer **Resend** / **Cancel request**) on both **Sync** and **Devices**, retry automatically when the peer reconnects or on subsequent sync cycles, and fail over across all saved peer addresses in `peer.SyncClient`.

Fixed Windows NVIDIA (`av1_nvenc`) and AMD (`av1_amf`) AV1 encoder recognition and pipeline arguments by upgrading the synthetic probe frame from `64x64` to `256x256`, switching hardware 8-bit fallback to `nv12`, adding explicit `-rc vbr -cq` (`av1_nvenc`) and `-rc cqp -qp_i -qp_p` (`av1_amf`) arguments, probing candidate encoders concurrently with a 20-second node probe window, hiding Windows FFmpeg subprocess windows, and surfacing redacted dual-depth probe errors (verified with simulated-FFmpeg unit tests; live physical NVIDIA/AMD GPU verification pending hardware).

Local update snapshots (`upgrade-backup-*`) now automatically prune older copies to keep at most the **7** most recent snapshots (`updater.DefaultMaxBackups`) during snapshot creation and safe node startup, with an explanatory note in **Settings → Updates**.

Upgraded MyGo from `v1.0.0-beta.14` to `v1.0.0-beta.15` and moved `MyGo-MediaCore` to `v0.1.5`. Go `1.27.5` and `MyGo-UI v0.1.1` were checked and remain unchanged.

## 0.2.5 · 2026-12-20

Peer sync now shows live bidirectional transfer progress across the desktop interface and fixes two resumable-transfer bugs. Both receiving and sending computers display an **Active transfers** banner and inline per-peer progress bars on **Sync** (with direction, remaining file counts, byte totals, live throughput, resume indicators, privacy-blur-safe filenames, and a **Stop** control for receiving passes), automatically dismiss the initial-sync strategy modal once transfer begins, and reflect live progress on **Home**, the navigation bar, **Tasks**, and the system tray. Resumable transfers now record the sender's verified SHA-256 into `.meta` on the first chunk for fast-hash-first scanned files, handle `HTTP 416` range resets, and persist `initial_dedup_done` before downloading files so interrupted sync passes resume cleanly without re-downloading or deadlocking.

Mobile devices with zero synced works are now hidden by default from catalog device filters (**Library**, **Favorites**, **History**, mobile filter chips, and the desktop sidebar device shortcuts) unless they hold synced works or are currently selected, while remaining always visible in **Devices** and **Sync**. Added four-locale copy and UI/two-node regression coverage. MyGo-MediaCore moves to v0.1.4. Go 1.27.5, MyGo v1.0.0-beta.14, and MyGo-UI v0.1.1 were checked and remain unchanged. No database migration is required.

## 0.2.4 · 2026-12-20

Computer-to-computer sync now starts with a durable request. The initiating computer offers a source library, the recipient receives an in-app and desktop notification, chooses one of its own local libraries, and explicitly accepts or declines. Matching names are suggestions only. Acceptance binds the two actual libraries, enables sync permissions on both nodes, and continues into the initial-sync preview when both sides contain files. Added persistent `media.db` v19 request records, the recipient library picker, request cards, navigation count, desktop notification, local API routes, peer mTLS routes, four-locale copy, and regression coverage. MyGo-MediaCore moves to v0.1.3. Go 1.27.5, MyGo v1.0.0-beta.14, and MyGo-UI v0.1.1 were checked and remain unchanged.

## 0.2.3 · 2026-12-20

Visible video playback keeps the display awake on Android and desktop. Pausing, reaching the end, encountering a playback error or hiding the player restores normal display timeout behavior. Checked Go 1.27.5, MyGo v1.0.0-beta.14, MyGo-UI v0.1.1 and MyGo-MediaCore v0.1.2. All remain unchanged.

## 0.2.2 · 2026-12-20

Android now reconnects to paired computers on launch and return to the foreground. Scroll directly over posters and swipe across device filters. Pull down to refresh the Library. Switch between a grid and list, choose a shared library and combine search with availability, codec, studio, performer, series and tag filters.

Desktop and Android offer three card sizes, ascending or descending order by name, year or update time, and a random order that stays stable while paging. Update the sharing computer as well for remote metadata sorting and filters.

Swipe horizontally on the video to preview a time and release to seek. In Settings → Playback gestures, optional vertical swipes adjust brightness on the left and player volume on the right. Both memory switches start off. The system settings stay unchanged.

MyGo-MediaCore moves to v0.1.2. MyGo-UI v0.1.1, Go 1.27.5 and MyGo v1.0.0-beta.14 were checked and remain unchanged. No database migration is required.

## 0.2.1 · 2026-12-20

Open [Downloads](downloads.md) directly from the desktop sidebar, rail, top bar or command palette, or from the Android dock or tablet rail. Add a transfer above the queue and filter it by state. A failed refresh shows an error and hides stale actions. Ordinary tasks keep their own bulk controls.

Download settings are now part of Settings. Visiting them preserves the link and destination you were editing. Locking the app clears the draft. On wide windows, bounded desktop pages center within the available pane.

MyGo-UI and MyGo-MediaCore both move to v0.1.1. Existing queue records, library grants, credentials and data formats stay in place. Go 1.27.5 and MyGo v1.0.0-beta.14 were checked and remain unchanged.

## 0.2.0 · 2026-12-19

Added the [download center](downloads.md), per-device library grants, encrypted offline delivery and full/store Android packaging. Existing identities and original files survive migration and cache cleanup. Legacy sharing controls preserve the independent download grant.

The full Android channel includes the separate aria2 executable and a corresponding source archive. The store channel omits that executable. Both support direct HTTP and delegated transfers. Choose the channel that matches your installation.

Go 1.27.5 and MyGo v1.0.0-beta.14 checked, unchanged. The application now consumes MyGo-MediaCore and MyGo-UI v0.1.0 from the module cache.

## 0.1.13 · 2026-12-19

2026-12-19 Release `v0.1.13` — Fix macOS floating pane top/bottom gap asymmetry and bring Library-style Grid, List, and multi-facet filtering to desktop Favorites and History (`internal/version` and `mygo.json` updated to `0.1.13`; zero database schema migrations):
- **Symmetric floating pane margins & header centering:** Removed the macOS `paneTop` top-margin collapse (which shrank the floating pane's top gap to `0–2 pt` against `8 pt` right and bottom margins) and `paneHeadMetrics` vertical skew in `internal/gui/{titlebar,shell,setup}.go`. Both the main floating pane and first-run setup pane now keep symmetric `paneMargin` (`8 pt`) top, right, and bottom gaps with `pane-head` vertically centered inside `paneHeaderH` (`48 pt`) matching `design/momo.css`, while `sb-top` and `topbar` continue aligning to macOS traffic lights. Updated `TestMacOSTitleBarButtonAlignment` to assert pixel-exact top/right/bottom pane symmetry on `macOS-26-27` and `macOS-15` and verified live on macOS 27.2.1 (`darwin/arm64`).
- **Favorites & History Grid, List, and Library-style filters:** Added `Store.FilterMediaIDs`, `Store.QueryGlobalCatalogByIDs`, `Store.ListAllFavorites`, `Store.ListAllWatchHistory`, and `Store.ListEditionProgressByIDs`, plus `Node.HydrateCatalogSummaries`, `Node.QueryFavoritesPage`, and `Node.QueryHistoryPage` (removing the prior 48-item Favorites cap and 8-item Continue Watching progress limit on History). Updated desktop **Favorites** (default Grid, toggleable to Library-style List table) and **History** (default List, toggleable to day-grouped poster Grid) with a header **Grid / List** toggle, pinned Library-style search + `All / Local / Remote` + paired-device + `Playable` + `AV1` toolbar, independent searchable facet popovers (**Library**, **Studio**, **Performers**, **Series**, multi-select **Tags**, and **Clear filter**), flush responsive CSS poster grids, and pagination while preserving custom list chips, star ratings, day buckets, Watched badges, and Resume/Watch again/Remove actions. Updated `design/{Favorites,History}.html` and mirrored `doc/{en-us,zh-cn}/{interface,functions/INDEX,version-history}.md`; added `TestQueryFavoritesAndHistoryFilteringAndPagination` and `TestFavoritesAndHistoryGridListFiltersAndPaneSymmetry`.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-19, unchanged.

## 0.1.12 · 2026-12-18

2026-12-18 Release `v0.1.12` — Add Library and multi-facet filtering, cross-library file/edition/work moves, flush responsive poster-grid alignment, and timely bidirectional device display name sync (`internal/version` and `mygo.json` updated to `0.1.12`; zero database schema migrations):
- **Library & multi-facet filters:** Added a secondary local filter row (`lib-filters`) to the desktop **Library** view with searchable `ui.PopoverBase` pickers for **Library** (`All libraries` or a single local library), **Studio**, **Performers**, **Series**, and multi-select **Tags**, plus a **Clear filter** action (automatically hidden when viewing `Remote` or a specific remote device). Added `WorkFilter.TagIDs` (AND semantics) and combined `LibraryIDs`, `VideoCodec` (matching both `av1` and `av01`), `AvailableOnly`, and `HasFilesOnly` into a single `media_files` `EXISTS` subquery in `Store.QueryWorksFiltered`. Updated `SearchGlobalWorks` to keep `LibraryIDs`/`TagIDs` queries local, added `Node.ListMissingWorksPageForLibrary`, accepted repeated or comma-separated `tagId` query parameters in `GET /api/v1/catalog`, and preserved exact pagination totals for strictly local `SearchWorks` queries while keeping `scope == "all"` + `AV1` inclusive of remote-only works (including on mobile). Added `TestMultiTagAndMissingLibraryFilter`.
- **Cross-library work, edition & file moves:** Added `Store.MoveMediaFileToLibrary` (reusing extracted `upsertSyncFileTombstoneTx`), `Node.MoveWorkFilesToLibrary`, and `POST /api/v1/works/{mediaID}/move` (`{targetLibraryId, editionId?, fileIds?}`), plus an inline **Move to library** drawer (with work/edition/file scope switching) and per-local-file move buttons on the desktop **Work Detail** view when two or more libraries exist. Same-volume moves use atomic no-overwrite `safefs.LinkOrMoveNoOverwrite`; cross-volume moves stage and verify SHA-256 via `safefs.StageCopyNoOverwrite`, commit `media.db` atomically (assigning a fresh `FileID` and `sync_file_id`, preserving AV1 `derived_from_sha256`, and emitting a `sync_file_tombstone` for the vacated source library), reconcile `catalog.db`, and only then remove the source file. Existing destination files are never overwritten (`skippedConflictCount`), offline roots and paused `sync_library_guards` libraries are refused (`HTTP 409`), covers are cached back into `<dataDir>/assets/` before leaving a confirmed organized library for an index-only library, companion sidecars relocate via exported `organize.FindCompanionMoves` (copying shared folder-level `poster.*` when another video remains), empty source directories are pruned via `organize.PruneEmptyParentDirs`, sidecars are written into confirmed organized targets, peers are notified, and `triggerAutoOrganize` runs on the target library. Added `TestMoveWorkFilesToLibraryAndEditionScope`.
- **Flush responsive poster-grid alignment:** Switched the desktop **Library** poster grid and **Home** Continue Watching / Recently Added grids from fixed-width wrapping rows to MyGo CSS grid (`s.Columns(s.RepeatAutoFill(s.Fr(1).Min(...)))`) with fluid `s.AspectRatio` posters so rows align flush with the toolbar and section headers across window widths without stretching partial trailing rows. Added `TestLibraryGridFlushAlignmentAndFilters`.
- **Bidirectional device display name sync:** Added shared `peer.ValidateDisplayName` (1–64 runes, no control characters), URL-query-escaped UTF-8 `X-Momo-Display-Name` header handling in `requirePeer` (with `Server.SetOnPeerUpdated(n.notify)`), and `POST /peer/v1/device/name` (`peer.AnnounceDisplayName`, returning `ErrEndpointUnsupported` on HTTP 404 from older peers) so renaming any device — including listener-less thin mobile clients — pushes immediately to reachable paired peers and receives their latest name in the same response. Wired tracked background announcements on `Node.SetDisplayName` and `Node.Open`, bidirectional exchange via `CatalogManifestResponse` (`FetchCatalogManifestWithName`) and `PingPeerInfoWithName` (`ProbePeer`, `SyncPeer`, playback failover) for offline rename convergence, and authenticated mTLS `ProbePeer` scheduling from `RefreshPeerAddresses` when a matching pinned LAN beacon advertises a new name. Added `TestPeerDisplayNamePropagation`.
- **Localization & icons:** Added `icUser` and `icFolderInput` plus 18 localized keys across all 4 catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`; 1,334 messages/locale) and regenerated `locales/catalog_gen.go`.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.11 · 2026-12-18

2026-12-18 Release `v0.1.11` — Fix concurrent peer-sync `sync_file_id` split-brain races, enable automatic organization on all library changes with a per-library confirmation toggle and Apply-button fix, and add mobile aspect-ratio auto-rotation with display-cutout extension (`internal/version` and `mygo.json` at `0.1.11`; additive zero-wipe `media.db` **v16**; tag refreshed before publication after the initial Android build failed on a transient Maven Central HTTP `429`):
- **Atomic synced-file and recovery-restore commit:** Extracted `upsertMediaFileTx` and `updateMediaFileSyncMetaTx` and added `Store.AddMediaFileWithSyncMeta` so `commitSyncedFileRecord` and `RestoreSyncRecovery` compute `fast_hash` up front and persist `media_files` together with `sync_file_id`, revisions, nodes, and `sync_seq` in a single SQLite transaction. Concurrent change-feed readers (`ensureFileSyncSeqs`) can no longer observe and publish a transient `file_id`-derived `sync_file_id` or zero `sync_seq`.
- **Commutative `min()` tie-break for incremental same-path matches:** Updated `downloadSyncFile`'s byte-identical destination branch to apply the same `orderedPair` (`min()`) `sync_file_id` lattice as initial deduplication when a differently keyed `media_files` row already exists at the destination path, preventing peers from swapping `sync_file_id` values and re-downloading files on subsequent organize moves (backfilling a missing/stale local `content_hash` with a single `sync_seq` bump when the local ID wins).
- **Avoid clobbering sync state when enabling `sync`:** Updated `Engine.SetPeerLibraryMode` to initialize `awaiting_peer` (preserving `paused_warning`) before flipping `peer_library_permissions` to `sync`, and to avoid resetting already-active `sync_peer_library_state` rows when `sync` is already enabled. Added regression coverage in `TestAddMediaFileWithSyncMetaAtomicVisibilityAndSamePathMinTieBreak` and richer delta diagnostics in `TestTwoNodeSyncOrganizeZeroByteMoveAndUndo`.
- **Automatic organization & confirmation toggle (`media.db` v16):** Added additive `libraries.organize_confirm_changes` (default `false` = auto-organize; exposed via `PATCH /api/v1/libraries/{libraryID}`) and coalesced `Node.triggerAutoOrganize` / `triggerAutoOrganizeForMedia` serialized against manual Apply/Undo via `orgOpMu` (drained on `Node.Close`). Once a library is formally confirmed (`organize_confirmed == 1`) and `OrganizeConfirmChanges` is off, auto-organize runs after watcher settles, `ScanLibrary` additions/updates, Fetch (including single-work Fetch), unified import, `EditWorkMetadata`, `ResolveReviewItem`, and organize rule saves (plus toggling `OrganizeConfirmChanges` `true → false`), automatically moving uncoded/`local` files when `MissingCodeFolder` is configured and relocating previously synced files after local metadata/rule edits (`path_rev` 0-byte peer moves). `UndoOrganizeBatch` never triggers auto-organize. Added `TestAutoOrganizeTriggersOnChangesAndRespectsConfirmToggle`.
- **Organize Apply button & unsaved preview fix:** Extracted `organize.ValidateTemplate` and added `Node.PlanLibraryOrganizePreview` so previews honor unsaved `UnknownYearLabel` and `MissingCodeFolder` inputs immediately. On the desktop **Organize** view, `org-apply` stays enabled whenever no preview is loaded or inputs have unsaved edits (saving edited inputs in one update and either previewing or applying via `orgPreviewSig`); previews auto-refresh on navigation, library switch, enabling Organize, and saving rules while awaiting confirmation. Added the `org-sw-confirm-changes` toggle and clearer `OrganizeMissingCodePlaceholder` (3 new keys across all 4 locales; 1,316 messages/locale).
- **Mobile auto-orientation & display-cutout extension:** Replaced `androidhost.Host.SetLandscape` with `SetOrientation(mode)` (`"landscape"`, `"portrait"`, `"auto"`) and added `SetImmersive(enabled)` (`LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS` on API 30+, `SHORT_EDGES` on API 28–29, immersive bars with restore-on-exit, and ExoPlayer `onVideoSizeChanged` + `pixelWidthHeightRatio`; regenerated `androidhost` native bindings). Playback rotates automatically from candidate dimensions and live video size, locks when the user taps `mpl-rot` for the current video, freezes `mobShellMode.split` while playing, restores system orientation/bars on exit/lock/pair URI, and bleeds `mob-player-bleed` across the full physical screen including display cutouts while keeping top/bottom HUD buttons padded clear. Added `TestMobilePlayerAutoOrientationAndCutoutBleed`.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.10 · 2026-12-18

2026-12-18 Release `v0.1.10` — Live organize progress bar, recovery-area exclusion & stale-plan invalidation, manual permanent recovery deletion, and per-library optional uncoded-files folder (`internal/version` and `mygo.json` updated to `0.1.10`; additive zero-wipe `media.db` **v15**):
- **Live organize progress & cancellation:** Added `organize.ApplyProgress` and `ApplyPlanWithProgress` (with `ApplyPlan` delegating) reporting per-operation counts, percentage, and basename before and after each pending move. Updated `Node.applyLibraryOrganizePlan` to notify subscribers immediately on task creation, emit throttled progress updates (`0–99%` during moves and sidecar syncing, `100%` on completion) with pause/resume support, and mark `context.Canceled` as `cancelled`. Added `activeOrganizeTask`, an inline `scanBar` progress meter (with percentage, detail, Tasks link, and Cancel), unified `orgRunning` button locking, and a completion summary notice to the desktop **Organize** view.
- **Recovery-area exclusion & stale-plan invalidation:** Updated `organize.PlanLibrary` and `ApplyPlanWithProgress` to skip files inside internal managed directories (`.momo-recovery`, `.momo-trash`, `.momo-archive`, `.momo-staging`), active `sync_recovery` / `optimizer_recovery` paths, and stale planned entries already moved to recovery, removed, or marked unavailable since preview (`skipped_recovery` / `skipped_removed`, zero failure count) while preserving rollback-on-failure when a file remains on disk without a DB row. Desktop handlers clear stale `organizePlan` after duplicate cleanup, part reassignment, recovery restore, and missing-file pruning, and **Organize** ignores plans belonging to another library.
- **Manual permanent recovery deletion:** Added `state = "active"` filtering in `Store.ListSyncRecoveries` (matching `committed` and `needs_attention`; desktop refresh loads up to 500 active rows). Added `DeleteSyncRecovery` (`DELETE /api/v1/sync/recoveries/{recoveryID}`) and scoped `DeleteAllSyncRecoveries` (`POST /api/v1/sync/recoveries/delete-all`, optional `libraryId` and `reason`) strictly confined inside `<root>/.momo-recovery/`, skipping offline roots (`ErrRootOffline` / HTTP `409`), marking rows `deleted`, and retaining `sync_file_tombstones`. Added `optimizer.DeleteRecovery` (`DELETE /api/v1/optimizer/recoveries/{recoveryID}`) refusing `staging`/`orig_moved`/`restored` rows, offline roots, missing AV1 replacements, altered `committed` copies, and escaping paths. Added two-step **Delete** and scoped **Delete all** controls to **Sync** and **Duplicates → Recovery** (also fixing already-purged `expired` rows keeping **Clean expired** enabled) and two-step **Delete** to **AV1 Optimize** recovery rows.
- **Per-library optional uncoded-files folder (`media.db` v15):** Added additive `media.db` **v15** migration (`libraries.missing_code_folder`), `NormalizeMissingCodeFolder` / `RenderMissingCodeFolder` (supporting static paths like `0000/Unknown` and `{Year}/Unknown` reusing `UnknownYearLabel`, dropping traversal and dot-prefixed segments), `LibraryPolicyPayload` sync via `organize_template_rev`, `PATCH /api/v1/libraries/{libraryID}` support, and an **Uncoded files folder** row in the **Organize** view. When set, works without a catalog code are moved into the configured folder with their original filename preserved (moving companions and supporting Dry Run, Undo, and 0-byte peer sync); leaving it blank retains the existing skip-in-place `ReasonMissingCode` guard. Added 11 localized keys across all 4 catalogs (1,313 messages/locale).
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.9 · 2026-12-18

2026-12-18 Release `v0.1.9` — Distinguish missing/deleted files from offline library folders, add explicit missing-record cleanup, and fix the mobile HUD auto-hide timer data race in CI (`internal/version` and `mygo.json` updated to `0.1.9`; zero database schema migrations):
- **Missing-file vs. library-offline classification & cleanup:** Added `Store.ListUnavailableMediaFiles`, `WorkFilter.HasFilesOnly`, `Node.OfflineFilesSummary`, `Node.ListMissingWorksPage`, `Node.PruneMissingFiles`, `CatalogSummary.OfflineReason`, `WorkDetail.FileStatuses`, and local API routes `GET /api/v1/libraries/offline-summary` and `POST /api/v1/libraries/prune-missing`. Separates unavailable files into `missing` (online folder, absent file), `library_offline` (offline/unmounted folder, never pruned), and `peer_offline` (remote peer offline). `PruneMissingFiles` re-checks `library_roots.available`, live `safefs.CheckRootHealth`, and `os.Stat` per file under `libraryScanLock` (never deleting files on disk; restoring files that reappeared; skipping offline roots), removes confirmed-absent `media_files` rows (marking emptied local catalog entries deleted and soft-deleting emptied editions while preserving `works` metadata, locks, and `userdata.db`), and emits `sync_file_tombstone` for synced files so peers move copies to recovery instead of re-downloading them. Updated desktop **Library**, **Work Detail**, and **Settings → Libraries** with distinct badges, a **Missing (N)** filter chip, two-step cleanup confirmation, and per-file **Remove** on missing source rows. Added 12 localized keys across all 4 catalogs (1,302 messages/locale).
- **CI race-detector fix (mobile player HUD timer):** Fixed `scheduleMobileHUDHide` racing with `newTestApp`'s synchronous `a.later` and MyGo's reactive scheduler on `ubuntu-24.04` and `macos-latest` (`v0.1.8` CI run). Guarded timer firing with a per-timer `atomic.Bool` cancellation flag plus `a.ctx.Err()`, switched dispatch to `a.laterQuiet` (calling `a.changed()` only when `hudHidden` actually flips), and replaced `hudHideDelay` + `time.Sleep` with a deterministic `hudHideAfter` scheduler hook in `TestMobilePlayerHUDTapToggleAutoHideDeviceNameAndPeerAddrs`.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.8 · 2026-12-18

2026-12-18 Release `v0.1.8` — Multi-address peer pairing & failover (all platforms), mobile player HUD tap-toggle & auto-hide, and mobile device name editing (`internal/version` and `mygo.json` updated to `0.1.8`; additive zero-wipe `media.db` **v14**):
- **Multi-address peer pairing, editing & failover:** Added additive `media.db` **v14** migration (`paired_peers.addresses_json`), `NodeConfig.PeerAdvertiseAddrs`, address normalization/parsing/merging helpers (`DefaultPeerPort`, `NormalizePeerAddress`, `ParsePeerAddresses`, `MergePeerAddresses`, `PairedPeer.EffectiveAddresses`, `SetPeerAddresses`, and preserving/promoting `addresses_json` in `UpsertPairedPeer`/`TouchPeerSeen`). Updated `peer.Server` (`SetAdvertiseAddrs`, `AdvertisedAddrs` ordering custom → RFC1918 LAN → CGNAT `100.64.0.0/10` → public when bound to `0.0.0.0`/`::`), pairing URI (`addrs` query parameter, `ParsePairingURIAll`), handshake address exchange, parallel TLS 1.3 pairing (`PairWithPeerAddrs`), and parallel health-check failover (`PingPeerInfo` with `MatchedAddr` and `ErrPeerRevoked` fast abort). Wired `Node.SetPeerAdvertiseAddrs`, `Node.PairWithPeerAddrs`, `Node.SetPeerAddresses`, automatic fallback promotion in `ProbePeer`, `SyncPeer`, and `ResolvePlaybackSourcesWithCaps`, and local API routes `PUT /api/v1/peers/{nodeID}/addresses` and `PUT /api/v1/peers/advertise-addrs` (plus optional `addresses` on `POST /api/v1/peers/pair`). Updated desktop and mobile **Devices** / pairing views to configure advertised addresses in QR codes, accept/unpack multiple or edited addresses, and edit saved peer addresses inline (desktop and mobile).
- **Mobile player HUD tap-toggle & auto-hide:** Replaced the parent-stage click handler with an always-mounted transparent sibling (`mob-pl-tap`) above `mob-video-stage` and outside the `hudHidden` branch so Android `NativeView` (`PlayerView`) does not swallow taps when controls are hidden, and added a 3-second idle auto-hide timer during active playback (reset on control interaction; paused/error states keep controls visible).
- **Mobile device name editing & localization:** Added `mobileDeviceNameCard` (reusing `Node.SetDisplayName` / `saveDeviceName`) to the mobile **Devices** and **Settings** tabs, and added 8 localized keys across all 4 catalogs (1,290 messages/locale).
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.7 · 2026-12-18

2026-12-18 Release `v0.1.7` — Per-library unknown-year folder and part numbering style, subtitle-version (`-C`) organize support, empty optional-tag separator cleanup, suspected-parts duplicate guard, and manual part assignment (`internal/version` and `mygo.json` updated to `0.1.7`; additive zero-wipe `media.db` **v13**):
- **Organize template & subtitle-version polish:** Added per-library `unknown_year_label` (default `"Unknown Year"`) and `part_format` (`cd` / `num` / `num2` / `part`, default `cd`), synced via `LibraryPolicyPayload` (`organize_template_rev`) and exposed in `PATCH /api/v1/libraries/{libraryID}` and the **Organize** view. Added the `{Subtitle}` token (with automatic `-C` preservation when omitted, matching `{Part}`), expanded `isSubtitleExt` to `.sub`/`.sup`/`.idx`, stripped empty optional tags (`{Edition}` for generic `Original`/`Standard`/`Default`, `{Resolution}`, `{Subtitle}`, `{Part}`) along with enclosing empty brackets and adjacent dangling separators (`-`, `_`, `.`, spaces), stripped trailing ` (Multi-part)` from `{Edition}`, and upgraded the **Organize** live preview to show both single-part and multi-part examples.
- **Suspected-parts duplicate guard & manual part assignment:** Added `DupKindSuspectedParts` (`suspected_parts`, kept by default with `ReclaimableBytes = 0`, sorted naturally) for same-slot non-identical files differing in duration by `> max(3%, 90 s)` or unparted same-folder siblings with distinct `>= 6`-digit numeric stems and identical resolution/codec/container (while still pulling out byte-identical `exact` sub-clusters). Added `Store.SetMediaFilePartNumbers` and `Node.SetFilePartNumbers` (consolidating editions automatically), preserved manual `part_number > 0` across slow-path `scanner` rescans when file bytes are unchanged, added the **Suspected parts** KPI/filter and inline **Mark as parts** reorder flow in **Duplicates**, and added adjacent `↑`/`↓` local part swap controls in **Work Detail**. Added 17 localized keys across all 4 catalogs (1,282 messages/locale).
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.6 · 2026-12-18

2026-12-18 Release `v0.1.6` — Multi-part merging & Work Detail deduplication, true edge-to-edge video fullscreen, recoverable duplicate video cleanup, and verified organize-mode sidecar migration (`internal/version` and `mygo.json` updated to `0.1.6`; additive zero-wipe `media.db` **v12**):
- **Multi-part merging & Work Detail deduplication:** Extended `identity` part parsing for attached `CD`/`DISC`/`DISK`/`PART`/`PT` suffixes, tight parenthesized `(1)`/`(02)`, and bare numeric stems inside code-matched parent folders (`ParseCodeFromRelPath`). Fixed `Store.ReassignWorkIdentity` (refactored onto `reassignWorkToID`) to update `editions` and `media_files` before `external_identities` so `trg_ext_id_edition_upd` succeeds on Peach/Jellyfin-imported rows with `edition_id != ''`, also migrating `sync_file_tombstones` and `sync_recovery`, honoring `"code"` locks in `UpsertWork`, and computing post-merge `sync_group_id` availability across all files on the target work. Added `Store.CanonicalizeCodedWorks`, `Store.MergeWorks` (`Node.MergeWorks`), `Store.ConsolidateMultiPartEditions`, and `Store.ConsolidateAllMultiPartWorks` (run on `core.Open` before `ReconcileCatalog`). Updated `scanner` to heal non-canonical coded `MediaID` rows and missing `part_number` values without ever stamping canonical codes onto non-canonical IDs when reassignment fails/skips, mark emptied local catalog rows deleted on splits, and consolidate touched multi-part works. Added `CatalogSummary.PartCount`, `resolver.Candidate.{PartNumber,SizeBytes}`, and `peer.RemoteFileSpec.PartNumber`; deduplicated desktop Work Detail source rows strictly by `FileID` (sorted `#1, #2, …`, without misleading `Recommended` badges on single-source parts), added `PartsCount` labels, `#N · ` mobile source prefixes, part-aware player startup/switching (resetting position to `0` across parts), and lossless bulk **Merge** in Library.
- **True edge-to-edge video fullscreen:** Upgraded docked and detached desktop player fullscreen (`icMinimize`, `shell-player-fs` wrapped in `ui.DynamicOn(a.rev.Get())`) to hide sidebar/rail/topBar, pane header, borders, and padding over `#09090B` with an auto-hiding floating HUD (`2500 ms`), `F` / `Esc` / double-click (`ui.PointerPress`, `Clicks == 2`) toggles, OS `OnLeaveFullScreen` callback sync, and clean auto-exit on navigation, lock, pop-out/dock, and window close.
- **Recoverable duplicate video cleanup:** Added `peersync.RecoveryReasonDuplicateCleanup` and `Engine.DeleteLocalFileWithReason` (reusing `<root>/.momo-recovery/sync/`, `sync_recovery`, and `sync_file_tombstone` with default 14-day retention, or verified deletion when retention is `0`). Added `Node.ScanDuplicates`, `Node.ScanDuplicatesWithPreference`, `ApplyDuplicatePreference`, and `Node.CleanDuplicates` grouping same-work files by `(CutProfile, PartNumber)` (never flagging distinct `#1`/`#2` parts as duplicates), lazily scanning candidate directories once for companion subtitles (`.srt`/`.ass`/`.ssa`/`.vtt`/`.sub`/`.sup`), classifying `exact` (including cross-work byte-identical copies preferring coded works), `quality`, and `different_cuts` (kept by default), switching `subtitle`/`quality`/`size`/`keep_all` presets in memory, refusing to remove the last remaining copy of a work unless a surviving byte-identical copy exists elsewhere, soft-deleting emptied editions, and leaving sidecars untouched. Added the desktop **Duplicates** view (`pageDuplicates`, `icCopy`, wired into sidebar, rail, top bar, and command palette) with summary KPI cards, library/category/preset controls, a master-detail per-code comparison panel (inline preview, attribute chips, keep/remove toggles with last-copy guard, two-click confirmation), and a filtered **Recovery** tab with one-click restore.
- **Organize-mode NFO & cover migration (verified delete + auto-writeback):** Added additive `media.db` **v12** migration (`libraries.organize_confirmed` default `0` and `idx_works_cover_asset`), `Library.SidecarsInLibrary()`, `SetLibraryOrganizeConfirmed`, `AssetNeedsLocalCache`, `ListWorkIDsByCoverAsset`, and `Store.ResolveAssetPath` (checking `<dataDir>/assets/` first, then falling back to root-bounded companion covers while excluding `peer-*`, shared by `Node.CoverAssetPath` and single-library metadata bundle export). Updated `scanner` (`hashOrCacheAsset`) to skip writing covers back to `<dataDir>/assets/` for formally-organized libraries. Only the first explicit successful `ApplyLibraryOrganizePlan` (`FailedCount == 0`) confirms Organize mode (toggling to preview does not; switching back to `index_only` resets `organize_confirmed = 0`, and watcher `autoOrganizeHighConfidence` is gated behind `SidecarsInLibrary()` and never self-confirms). Added `Node.SyncWorkSidecars` and `Node.SyncLibrarySidecars` to atomically write `<stem>.nfo` and `<stem>-poster.<ext>` (removing stale `<stem>-poster.<otherExt>` siblings on extension changes and calling `watcher.RecordKnown`), verify committed covers by size + SHA-256, and delete `<dataDir>/assets/` copies only once verified across all referencing works and unreferenced by performers/studios or index-only/unconfirmed libraries; subsequent edits, review merges, Fetch updates, imports, and organize moves auto-write sidecars.
- **Locales, docs & verification:** Added 52 keys across all 4 ARB catalogs (1,265 messages/locale), updated mirrored `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,version-history}.md` and `functions/INDEX.md`, added permanent regression tests (`multipart_merge_test.go`, `multipart_fullscreen_test.go`, `internal/core/duplicates_test.go`, `internal/gui/duplicates_test.go`, `internal/core/sidecars_test.go`), and verified `gofmt`, `git diff --check`, `checkdocs`, `mygo vet`, `mygo i18n check -generated`, 3-OS `CGO_ENABLED=0 go vet ./...`, and `CGO_ENABLED=0 go test -count=1 ./...` (24/24 test-bearing packages) on Windows 11 ARM64.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.5 · 2026-12-18

2026-12-18 Release `v0.1.5` — Lossless existing-file code re-identification, organize missing-code guard, manual catalog code editing, editable local device name, local snapshot cleanup, and revoked-stream CI fix (`internal/version` and `mygo.json` updated to `0.1.5`; zero database schema migrations):
- **Lossless code re-identification & organize safety guard:** Added `Store.ReassignWorkIdentity` (preserving `edition_id` and `file_id` via `PRAGMA defer_foreign_keys = ON`, migrating/merging `works`, `field_locks`, `work_field_revs`, relations, `external_identities`, `review_items`, `fetch_provenance`, `backup_copies`, `optimizer_*`, refreshing `works_fts`/`catalog.db`, and remapping `userdata.db` via `RemapUserdataIDs`) and `code`/`num` lock canonicalization. Added startup DB-only `Store.ReidentifyUncodedWorks` in `core.Open` (skipping `pending` and `"code"`-locked works). Updated `scanner` so uncoded works without a `"code"` lock re-identify even when a non-conflicting companion `.nfo` exists or `review_state == "reviewed"`, immediately after relinking a renamed file (`tryRelinkMovedFile`), and via ancestor-folder walking (`identity.ParseCodeFromRelPath`); upgraded `"Original"` edition labels on re-identification when cut/trait hints are present. Extended `identity` parsing for Unicode dashes (`‐`, `‑`, `‒`, `―`, `−`), attached suffixes (`SUBS`/`SUB`/`ENG`/`JPN`/`JP`/`HEVC`/`AVC`/`RAW`/`HQ`/`SD`/`CD1..9`/`PART1..9`/`PT1..9`), `SKY-HD-123` (`SKYHD-123`), `HEYZO_HD_1234`, and wider `C0930-`/`H0930-`/`H4610-` codes. Added `organize.ReasonMissingCode` so `PlanLibrary` marks uncoded works `skipped_conflict` whenever the template includes `{Code}`, preserving original filenames with a dedicated localized preview message.
- **Manual catalog code editing:** Added `Code`, `ClearCode`, and `ErrInvalidCode` (HTTP `400`) to `EditWorkInput` / `EditWorkMetadata` (normalizing via `ParseCode` and allowing custom uppercase codes when unmatched, locking `"code"` when `LockEdited` is enabled, and reassigning `MediaID` losslessly). Added the `ed-code` input in `workEditForm` (switching `selectedWork` seamlessly on `MediaID` change and surfacing errors) plus the `code` row and field-lock chip in `renderWorkDetailsCard`.
- **Editable local device name:** Added mutex-safe `SetDisplayName` / `DisplayName` on `peer.Server` and `peer.Discovery`, `Store.UpdatePeerDisplayName`, `Node.SetDisplayName` (1–64 visible runes, persisted to `node.json`), and `PUT /api/v1/device/name`. Updated `ProbePeer` to use `PingPeerInfo` and refresh `paired_peers.display_name` strictly over authenticated mTLS 1.3 (never from unauthenticated UDP beacons). Updated `App.machineName()` and `navShape.deviceName`, and added inline rename controls in **Settings → General** (searchable) and the **Devices** local card.
- **Local snapshot cleanup:** Added strictly contained `updater.DeleteBackup` and `updater.PruneBackups` (single-segment `upgrade-backup-*` under `<dataDir>`, `safefs.PathWithinRoot`, rejecting symlinks/traversal), `Node.DeleteLocalDBSnapshot` / `PruneLocalDBSnapshots`, `DELETE /api/v1/backup/snapshots/{name}`, `POST /api/v1/backup/snapshots/prune`, and 2-click confirmed **Delete** / **Clean up old** controls in **Settings → Updates**.
- **Revoked-stream header-race fix (CI):** Fixed `proxyRemoteRange` in `internal/streaming/streamer.go` to re-check `ctx.Err()` after `cli.Do(req)` returns `(resp, nil)` before writing response headers, preventing `200 OK` responses on concurrently revoked peers (`TestRevokePeerDuringHeaderWaitCancelsImmediately`).
- **Locales, docs & verification:** Added 15 keys across all 4 ARB catalogs (1,213 messages/locale), updated mirrored `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,architecture,version-history}.md`, added permanent regression tests (`TestPlanLibrarySkipsMissingCodeWhenTemplateUsesCode`, `TestReidentifyExistingFilesPreservesDataAndManualCodeEdit`, `TestSetDisplayNameAndSnapshotCleanup`, `TestCodeEditDeviceRenameOrganizeGuardAndSnapshotCleanupUI`, and extended `TestParseCodeUncensoredLeakAndAttachedSuffixes`), and verified `gofmt`, `git diff --check`, `checkdocs`, `mygo vet`, `mygo i18n check -generated`, 3-OS `CGO_ENABLED=0 go vet ./...`, `CGO_ENABLED=0 go test -count=1 ./...` (24/24 test-bearing packages), `internal/streaming` (`-count=5`), and `internal/version` on Windows 11 ARM64.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.4 · 2026-12-18

2026-12-18 Release `v0.1.4` — Review queue side-by-side comparison & select-all, background auto-Fetch with speed profiles, human-in-the-loop verification pause/resume, single-work Fetch, and improved catalog code/type recognition (`internal/version` and `mygo.json` updated to `0.1.4`; zero database schema migrations):
- **Review queue overhaul:** Fully localized review summaries (`fetch_conflict`, `edition_mismatch`, `edition_unknown`, `sync_path_conflict`, `encode_diff`), sub-site source labels, and read-only `edition_mismatch` duration/position cards; raised `ListReviewItems` limit from `50` to `200`. Replaced the flat review view with a side-by-side before/after comparison table (`rev-cmp-table`) featuring aligned field-status chips, stacked candidate headers (`Use all`), lock indicators protecting locked fields, clickable current/candidate cells, per-field checkboxes, `Combine` for `performers`/`tags`, and `translated_title` support in `ResolveReviewItem`. Added both queue-level (`Select all` / `Deselect all`, batch `Keep current` / `Accept best`) and field-level (`Select all fields` / `Deselect all` with selection counter) bulk controls.
- **Background auto-Fetch, speed profiles & verification UX:** Added device-local `fetch_background_enabled` and `fetch_speed` (`gentle` 1500 ms / 1 worker, `balanced` 750 ms / 2 workers, `fast` 350 ms / 4 workers) in `node.json` with a **This device** card on `Sources` and `GET/PUT /api/v1/sources/device-settings`. Added `Store.ListLibraryMissingMetadataMediaIDs` and a background auto-Fetch loop (5 s startup delay, 15 m interval, 10 m per-library cooldown) triggered by the watcher, scans adding works, and enabling per-library `AutoFetch`, backed by a bounded concurrency worker pool. Added strict human-in-the-loop verification pause/resume (zero CAPTCHA bypass): detects `Cf-Mitigated: challenge` and challenge `403` pages via `ChallengeError`, auto-pauses when no online provider remains enabled (`verification_required`), and exposes **Open in browser** (validated `http`/`https` via `mygo.Shell.OpenExternal`), optional per-site session cookie storage in the OS keychain, **Resume**, and **Skip** (`GET /api/v1/sources/challenges`, `POST .../resolve`, `POST .../skip`) across `Sources`, `Tasks`, and `WorkDetail`. Mapped unauthenticated `401` on optional-cookie/public sites to `blocked` instead of `waiting_auth`. Added quick single-work Fetch triggers to the `WorkDetail` hero bar, `Library` list rows, and `Library` grid cards.
- **Code & type recognition:** Added multi-letter attached/separated suffixes (`Uncensored Leak`, `UncensoredLeak`, `UC`, `CU`, `CH`, `RM`, `VR`, `FHD`, `UHD`, `Decensored`, `Uncut`, etc.), explicit patterns for `XXX-AV-`, `MKBD-S`/`CWPBD-S`/`LAFBD-S`/`SMBD-S`/`MCBD-S`/`DRGBD-S`/`CW3D2BD-S`/`S2MBD-S`, `H4610`/`H0930`/`C0930`, `S-CUTE-`, and `KIN8TENGOKU-`, and expanded `isMediaExt` (`.flv`, `.rmvb`, `.vob`, `.mpg`, `.mpeg`, `.3gp`). Added `ReleaseTraits{UncensoredLeak, ChineseSub}` and `ExtractReleaseTraits` without altering `CutProfile` timeline equality; extended `ExtractCutProfile` with CJK markers including `無碼`, `流出`, `無修`, `破壞`, Japanese shinjitai `破壊`, `去碼`, and `歩兵`; updated `scanner` to inherit missing parent-folder cut/trait markers, populate `LibraryID` on `edition_unknown` review items, and re-identify previously `local` works via an O(1) fast-path bypass. Denied `WWW`/`HTTP`/`HTTPS` unconditionally while skipping domain TLDs (`COM`, `NET`, `ORG`, `XYZ`, `TOP`, `VIP`, `INFO`, `CC`, `CN`, `JP`, `ME`, `IO`, `GG`, `LA`, `CO`) only when immediately preceded by `.` so standalone studio prefixes such as `ORG-101` remain valid. Surfaced localized edition labels (`Uncensored Leak`) and Chinese-subtitle badges in `WorkDetail` and the desktop player.
- **Locales, docs & verification:** Added 60 keys across all 4 ARB catalogs (1,198 messages/locale), updated mirrored `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,automation-and-fetch,interface,version-history}.md` and `functions/INDEX.md`, added permanent regression tests (`TestParseCodeUncensoredLeakAndAttachedSuffixes`, `TestScannerUncensoredLeakParentFolderAndReidentify`, `TestFetchSpeedProfilesAndChallengeLifecycle`, `TestBackgroundAutoFetchSpeedAndChallengePauseResume`, `TestReviewSideBySideSelectAllLocalizationAndCombine`, `TestSourcesDeviceSettingsVerifyBannerAndSingleWorkFetch`), and verified `gofmt`, `git diff --check`, 3-OS `CGO_ENABLED=0 go vet`, `mygo vet`, `mygo i18n check -generated`, `checkdocs`, `CGO_ENABLED=0 go test -count=1 ./...` (24/24 test-bearing packages), and headless `ui.NewTester` screenshots on Windows 11 ARM64.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.3 · 2026-12-18

2026-12-18 Release `v0.1.3` — macOS titlebar alignment, Jellyfin username/password sign-in & non-blocking Peach fallback, app-wide persistent scroll positions, and collapsible scrollable task logs (`internal/version` and `mygo.json` updated to `0.1.3`):
- **macOS titlebar & navigation alignment:** Dropped redundant `8 pt` top padding on `sidebar` when `titleRoom().Bottom > 0` and applied the vertical `topPad`/`bottomPad` and `tb.Left + 8` offsets returned by `titleBarMetrics` / `paneHeadMetrics` (accounting for the pane's `1 pt` top border) across `sb-top`, `pane-head`, and `topbar` with `s.Height(s.Fill)` drag spacers and `.DragWindow()`, matching Kyokai and Nextcloud MyGo. Tightened collapsed `rail` top clearance to `tb.Bottom + 6`.
- **Jellyfin username + password sign-in & API-key lookup fix:** All Jellyfin requests now send the standard `Authorization: MediaBrowser` header (stable `DeviceId="momo-mygo-import"`, plus `Token` and `X-Emby-Token` when authenticated). Defaulted the Import UI to **Password** sign-in via `POST /Users/AuthenticateByName` (supporting admin, non-admin, hidden, and passwordless accounts; added `ErrJellyfinInvalidCredentials`) while keeping an **API key** toggle. Passwords and session tokens remain strictly in memory (`JellyfinStatus.AccessToken` is `json:"-"`), reused across `Preview`/`Apply` while matching the input fingerprint. In API-key mode, `401`/`403` on `/Users` now falls back to `/Users/Me` and `/Users/Public`, returning `ErrJellyfinAccessDenied` on `401`/`401` instead of misreporting lookup-denied.
- **Non-blocking Peach fallback when Jellyfin fails:** When a valid `Peach Data` source is loaded alongside Jellyfin, non-cancellation Jellyfin errors during `Preview` or `Apply` set `PreviewReport.JellyfinSkipped`, `JellyfinErrorCode`, and redacted `JellyfinError`/warnings while continuing with Peach (Jellyfin-only runs still fail). The wizard advances to Step 2 with a warning banner and skips Jellyfin during `Apply` when it was skipped in preview; **Clear** also resets prior error/warning state.
- **App-wide persistent scroll positions:** Routed all 27 existing desktop and mobile `ui.ScrollView()` containers (including 6 previously keyless ones) plus task-log boxes through `App.scrollView` / `App.scrollViewScoped` using `TrackScroll(*ui.ScrollState)` so `DynamicOn` rebuilds (expanding/collapsing cards, toggles, or background `navShape` refreshes) preserve scroll offsets while resetting to `(0, 0)` on logical scope changes (work ID, Settings tab, Import step, library page, filter tab).
- **Collapsible, height-capped task logs:** Finished and cancelled task logs now start collapsed behind an inline toggle displaying the line count (e.g., `Show details (120)`), while attention/failed task logs remain expanded by default; both render inside bordered, height-capped scrollable boxes (`MaxHeight(240)` / `MaxHeight(220)`) with tracked scroll state.
- **Locales, docs & verification:** Added 11 keys across all 4 ARB catalogs (1,138 messages/locale), updated mirrored `doc/{en-us,zh-cn}/{migration,interface,version-history}.md`, added permanent regression tests (`TestJellyfinPasswordAuthHeadersAndPublicFallback`, `TestJellyfinFailureDoesNotBlockPeachImport`, `TestMacOSTitleBarButtonAlignment`, `TestScrollPositionPreservedAcrossCollapsibleCardsAndRebuilds`, `TestTasksFinishedLogCollapsedByDefaultAndScrollable`), and verified `gofmt`, `git diff --check`, 3-OS `go vet`, `mygo vet`, `mygo i18n check -generated`, `checkdocs`, `CGO_ENABLED=0 go test -count=1 ./...` (24/24 test-bearing packages), and headless `ui.NewTester` screenshots on Windows 11 ARM64.
Go 1.27.5 (latest stable, checked earlier on 2026-12-18) and MyGo v1.0.0-beta.14 (latest tag, checked on 2026-12-18), unchanged.

## 0.1.2 · 2026-12-18

2026-12-18 Release `v0.1.2` — Import (Jellyfin + per-source toggles), Sources (honest probes & per-site credentials), and zero-bundled studio logos (`internal/version` and `mygo.json` updated to `0.1.2`):
- **Import & Jellyfin UX:** Added read-only `TestJellyfin` (`POST /api/v1/migrate/jellyfin/test`) with **Test connection**, **Clear**, and **Done** buttons, inline status feedback, collapsed header badges, and SHA-256 input-fingerprint invalidation. Fixed the collapse bug where a non-empty Jellyfin URL (or folder mapping) prevented collapsing the section. Added independent per-source `SourceImportOptions` (`Request.PeachOptions` / `Request.JellyfinOptions`, keeping legacy top-level `Import*` fields compatible); Jellyfin defaults to Favorites + Progress only, sends `IsFavorite=true` when only Favorites is enabled, and skips duration-mismatch holds when Jellyfin progress is off.
- **Sources & Fetch fixes:** Separated `ErrAccessBlocked` (HTTP `403`/`451` and challenge/CAPTCHA pages → `blocked`) from `ErrUnauthorized` (`401` / rejected API key) and `ErrMissingCredential`; relabeled `SourceStatusWaitingAuth` to "Needs credentials". Prevented blocked or unconfigured siblings inside `ChainProvider` from poisoning groups when another member returns `ErrNotFound`, stopped per-request HTTP timeouts from aborting remaining providers, and cleared legacy `v0.1.0`/`v0.1.1` stale `waiting_auth` rows on public groups and `western` at startup. Removed the misleading shared-API-key hint and unified `western` key input; every multi-site group now expands to show per-site status and strictly isolated per-site credential keys (`stashdb`, `theporndb`, `dmm`, `javbus`, `javdb`, `mgstage`, `instagram`, `custom*`). Replaced the `Check connection` stub with real bounded-concurrency `CheckProviders` (`POST /api/v1/sources/check`), and wired `Fill missing` with a live progress bar, disabled busy state, localized result/issue banners, and inline status hints.
- **Studio logos (zero bundled assets):** Added additive zero-wipe `media.db` v11 migration (`studios.logo_asset`), surfaced in `GetWorkRelations`, `ListEntities(studio)`, WorkDetail, and metadata snapshot export/import (fixing SQLite `WHERE true` before `ON CONFLICT`). Imports logos from `Peach Data/generated/logos/` (Unicode `logo_key`, largest bitmap variant) and `generated/avatars/studio-<id>.img`, plus optional JSON-LD `brand.logo` / `publisher.logo` during Fetch.
- **Locales, design, docs & verification:** Updated all 4 ARB catalogs to 1,127 messages, updated `design/Fetch.html`, `design/Import.html`, and mirrored `doc/{en-us,zh-cn}/` docs, and verified `gofmt`, `git diff --check`, 3-OS `go vet` (`windows`/`darwin`/`linux`), `mygo vet`, `mygo i18n check -generated`, `checkdocs`, `CGO_ENABLED=0 go test -count=1 ./...` (24/24 test-bearing packages), headless `ui.NewTester` screenshots, and privacy audit on Windows 11 ARM64.
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.1 · 2026-12-18

2026-12-18 Release `v0.1.1` — post-`v0.1.0` overhaul & redesign (19 commits on top of
`v0.1.0`; `internal/version` and `mygo.json` updated to `0.1.1`):
- **Landed foundation & engine commits (`6fe7c50`..`19eb6e0`, unit-tested on Windows 11 ARM64 with
  `go1.27.5` `CGO_ENABLED=0`):** v0.2 static interface drafts (`design/`), Kyokai-aligned 3D setup
  illustration (`internal/gui/tourart.go`), unified twin-leaf curved-crease peach icons & Retina
  monochrome tray templates (`IconIsTemplate: true`), platform/privacy/updater/resolver/streaming
  hardening (Windows `CREATE_NO_WINDOW`, `SecretStore.IsAvailable()`, persisted `LockState`
  lockout counters, `RollbackUpgrade` `PRAGMA integrity_check`, `ResolveFailoverWithCaps`,
  `Candidate.FileRole`, `RevokePeer` active-stream cancellation, `ResponseHeaderTimeout`), 1,092
  four-locale ARB messages, primitives (`config` device-local `AV1*`/`Sync*`, `probe.FastHash`,
  `safefs` root guards & two-hop case-only rename, `identity` `SameReencode` &
  multi-part `ParseCode`), additive zero-wipe storage migrations (`catalog.db` v3, `media.db` v10,
  `userdata.db` v5, fixed `backupExistingBeforeMigrate` `VACUUM INTO`, 30-minute watch-history
  coalescing, 3-PC transitive oplog replay), `fetch`/`optimizer`/`backup` fixes,
  `scanner`/`organize`/`watcher` hardening, rewrite-grade single `Peach Data` folder & Jellyfin
  read-only importer, `internal/peer` protocol v2 + `internal/peersync` symmetric sync engine
  (13 `/peer/v1/sync/*` routes), desktop v0.2 chrome/media pages/icon-only
  player HUD, and Android Material 3 Expressive polish.
- **Documentation & `design/Sync.html`:** Updated `AGENTS.md` and all
  mirrored `doc/{en-us,zh-cn}/` docs (including `third-party.md` `tourart.go` attributions and
  `golang.org/x/image v0.46.0` direct promotion); removed sample remote host path from
  `design/Sync.html` per zero-`root_path` policy and added a paused/initial-sync preview tab.
- **Landed core/server integration & desktop management pages (`5e519b2`, `fc16ac7`, `09a8a16`, plus
  post-merge verification polish):** Wired `internal/peersync` into `internal/core` and
  `internal/server` (`/api/v1/sync/*`, library CRUD, Task Center scan/import progress & zombie
  cleanup, `NodeStatus.SyncWarnings`, device AV1/sync settings, per-library fetch overrides, SSE
  keepalive, redacted error responses, and multi-node loopback mTLS integration tests). Replaced
  `internal/gui/backup.go` with `internal/gui/sync.go` (per-library × per-device `Off | Stream |
  Sync` matrix, paused-warning banners, initial-sync strategy modal, recovery
  area, device-local sync options, local snapshot export/import), updated `Devices` (`nodes.go`) and
  `Settings` (`settings.go`, live search key fix, library CRUD, idle lock `1/5/15/Never`, collapsed
  Diagnostics disclosure), and aligned `Review`, `Organize`, `Sources`, `Tasks`, `Import` (2-step
  wizard), and `AV1 Optimize` (2-column library vs device split, friendly encoder display names)
  with the v0.2 design. Fixed the post-merge assertion in `internal/gui/remaining_ui_test.go:104`
  (`"av1_nvenc"` → `"NVENC AV1"`).
- **Verified vs pending:** Verified on Windows 11 ARM64 (`go1.27.5`, host default `CGO_ENABLED=0`)
  across all 24/24 test-bearing packages (default and explicit `CGO_ENABLED=0`), all 6
  `CGO_ENABLED=0` `cmd/momo` desktop cross-builds, `gofmt`, `git diff --check`, `go vet`,
  `mygo vet`, `mygo i18n check -generated` (1,092 messages), `checkdocs`, masking/privacy audit,
  and headless `ui.NewTester` screenshots, plus WSL2 Debian ARM64 `-race` on `internal/peersync`,
  `internal/safefs`, and `internal/streaming` (0 races). Live Windows/macOS/Linux native GUI &
  tray, real macOS/Linux/x64 hardware & remaining `-race` suites, live dual-PC / cross-OS
  Windows↔WSL2 sync, fresh Android APK/device testing, real `ffmpeg`/hardware AV1, live external
  Fetch upstreams, and a fresh CI run remain unverified and tracked in [platform-notes.md](platform-notes.md).
Go 1.27.5 (latest stable) and MyGo v1.0.0-beta.14 (latest tag) checked on 2026-12-18, unchanged.

## 0.1.0 · 2026-12-17

2026-12-17 First unified PC and Android release `v0.1.0`
(publishing `ba1ffd8`, `8f15b53`, `1fd011e`, and `71557a6` on top of `v0.0.15`; per the
2026-12-16 decision cancelling a separate `v0.2.0`). Configured the public GitHub remote
(`YuanZhe-99/Momo-MyGo`) and all 7 repository signing secrets (`MYGO_UPDATER_PRIVATE_KEY`, macOS
Apple Development `.p12`, and Android PKCS12 keystore), passed GitHub Actions CI run `50192729125`
across all 8/8 jobs (`Checks`, `Android arm64-v8a`, `windows-latest`, `windows-11-arm`,
`ubuntu-24.04` with `-race` and FFmpeg, `ubuntu-24.04-arm`, and `macos-latest` with `-race` and
FFmpeg), and fixed three cross-platform GUI issues surfaced on the first CI run (`71557a6`):
- Started `App.runIdleLockLoop` only when attached to a live UI runtime
  (`hasDesktopRuntime() || runtime.GOOS == "android"`) and scoped
  `TestMobileAdaptiveShellPhoneFoldableTabletAndLocales` iterations with `t.Run` so headless test
  apps never race MyGo's single-UI-thread reactive state under `-race`.
- Enabled single-line ellipsis in `m3FilterChip` and capped mobile peer filter chips to `148` dp so
  long hostnames do not push the `AV1` chip off a 390 dp phone viewport (regression-tested in
  `TestMobileRealInteractivePairSyncFilterPagingAndSettings`).
- Wrote macOS CoreImage QR decode output to a temporary file in
  `TestQRCodeEncoderAndMacOSVisionDecode` so paravirtualized macOS VM stderr diagnostics cannot
  pollute the exact-URI assertion, and added `security find-identity` plus `apksigner verify` to
  `.github/workflows/release.yml`.
- Remaining physical hardware, Apple notarization, Windows Authenticode, and live-network Fetch
  checks stay tracked in [platform-notes.md](platform-notes.md).
Go 1.27.5 and MyGo v1.0.0-beta.14 checked, unchanged.

2026-12-17 Final plan audit, autostart/headless/Docker/CI completion & documentation/README rewrite
(on top of `8f15b53`, version remains `0.0.15` pending user confirmation for release/tag):
- **Desktop lifecycle & cross-mode lock:** Updated `platform.BuildAutostartSpec` to pass
  `--mygo-opened-at-login` instead of `--headless` so login launches keep the system tray / menu bar
  and desktop single-instance lock; added OS-kernel-managed `<dataDir>/momo.instance.lock`
  (`platform.LockDataDir` via `LockFileEx` / `flock`) across GUI and `--headless` modes; forwarded
  Windows/Linux `momo://` deep-link arguments on initial and second-instance launches; restored
  macOS Dock-click window focus when `StartMinimized` is enabled; and kept power/update/notification
  hooks active during tray-minimized startup (`SetDesktopRuntime`).
- **Headless / Docker / CI & safety hardening:** Added `--data-dir` (`MOMO_DATA_DIR`),
  `--remote-access`, `--peer-listen`, headless `MOMO_AUTOPAIR_URI`, live `PeerListenAddr` rebinding,
  and optional `>= 32`-character in-memory `MOMO_API_TOKEN` (`server.NewWithToken`, never persisted
  or logged); unified read-only SQLite RFC 3986 URI escaping (`storage.ReadOnlySQLiteDSN`) across
  Peach migration and metadata archive verification; routed UI notices through `uiErr` redaction;
  added `.github/workflows/ci.yml`, multi-stage `Dockerfile`, and `.dockerignore`; cleaned up
  bilingual docs; and rewrote the root `README.md`.
Go 1.27.5 and MyGo v1.0.0-beta.14 checked, unchanged.

2026-12-17 MyGo upgrade & UI/documentation polish (on top of `ba1ffd8`, version remains `0.0.15`
pending user confirmation for release/tag):
- **MyGo `v1.0.0-beta.14` upgrade:** Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.13` to
  `v1.0.0-beta.14` and ran `go tool mygo migrate-ui -write .` (6 files migrated, 0 TODOs, clean
  `mygo vet`). Confirmed via source inspection that `mygo/ui/video` still exposes no desktop audio
  or subtitle track-selection APIs.
- **Desktop UI refinements & bug fixes:** Added a collapsible **Targeted fetch** drawer to desktop
  `WorkDetail` (`Fill missing`, `Full refresh`, single-field unlocked refresh including `cover`,
  and cache-bypassing single-provider retry), added `cover` to per-field locks, scoped desktop
  `WorkDetail` playability and playback source rows strictly to the selected edition, rendered
  circular performer avatars/initials across `WorkDetail` and `Explore`, formatted edition durations
  with tabular `fmtDurationMs`, kept `Library` highlighted across Sidebar/Rail/Top tabs on
  `WorkDetail`, surfaced `RestoreOptimizedOriginal` errors in `workDetailNotice`, and reset
  transient drawer/notice state when switching works (`openWork`/`openWorkEdition`). Added source
  library selection and the authorized user data toggle directly inside Backup's local archive card,
  wrapped narrow Backup rule rows and `settingsRow` action slots, showed `Edit` heading when editing
  a backup rule, added a `Key saved` badge and endpoint URL line in Sources, localized per-field
  priority labels with save feedback and edit-preserving refresh sync, listed probed online remote
  AV1 workers in Optimizer, removed the duplicate Updates tab subtitle and added snapshot keywords
  to Settings search, localized `relativeTimeLabel`, synchronized `relaunch()` player flush on the
  UI thread before closing SQLite, and expanded four-locale ARB catalogs from 631 to **645**
  messages (`TestWorkDetailTargetedFetchEditionScopingAndReset` + updated
  `TestRemainingViewsAndHonestCredentialStatus`).
- **Documentation sync:** Updated mirrored `en-us`/`zh-cn` `README.md`, `development.md`,
  `third-party.md`, `upstream.md`, `interface.md`, `architecture.md` (full `/api/v1` route groups
  including `DELETE /api/v1/sources/{providerID}` and `/api/v1/fetch/field-priorities[/{field}]`),
  and `platform-notes.md`.
Go 1.27.5 checked, unchanged; MyGo upgraded from v1.0.0-beta.13 to v1.0.0-beta.14.

2026-12-17 Completed remaining code-solvable items from the post-`0.0.15` audit (commit `ba1ffd8`,
version remains `0.0.15` pending user confirmation for release/tag):
- **Storage & startup safety:** Added `media.db` migration v9 (`performers.avatar_asset`,
  `fetch_providers.endpoint_url`, `backup_rules.{schedule_hours,mirror_delete,manual_media_ids_json}`,
  `optimizer_policies.{archive_node_id,max_threads,only_on_ac,only_when_idle,min_free_gb}`,
  `fetch_field_priorities`), automatic pre-migration 3-DB snapshot (`upgrade-backup-pre-migrate/`),
  `storage.ValidateSnapshotDir`, `Node.ExportLocalDBSnapshot`, and lock-safe staged restore
  (`StageLocalDBRestore` + `ApplyPendingDBRestore` before `storage.Open`). Moved GUI
  `RequestSingleInstanceLock()` ahead of `core.Open`, wired `mygo.Updater.RolledBack()` auto-restore,
  `ConfirmStart()`, `internal/gui/update.go` (daily check + pre-upgrade snapshot + `Install` +
  `Relaunch`), `OnClose` `PreventDefault()` + `Hide()` for tray persistence, profile-scoped
  `platform.SecretStore` injection (honest `Encrypted` vs `Memory only` badge), redacted desktop
  notifications (`mygo.NewNotification`), and atomic `WriteDiagnosticsJSON` save dialogs on desktop
  and Android.
- **Backup & local DB export/import:** Added `internal/backup/bundle.go` with chunked streaming
  AES-256-GCM encryption (`MOMOENC1`, PBKDF2-HMAC-SHA256 210,000 iterations), standalone
  `ExportMetadataBundle` / `ImportMetadataBundle` (no-overwrite default, performer avatars included,
  legacy v8 compatible), scheduled backups (`RunScheduledBackups`), rule edit/delete, manual work
  selection (`ManualMediaIDs` + Library bulk "Add to backup"), opt-in mirror-delete preview and
  recoverable `.momo-trash/` endpoint (`POST /peer/v1/backup/trash/{fileID}`), and
  `ArchiveFileToPeer` for cross-node AV1 archiving.
- **Fetch & automation:** Added 9th default provider `custom` plus custom `custom_*` CRUD and
  endpoint editing, filled all 29/29 `AmanePrefixToMaker` mappings, added same-host
  `SearchLinkPattern` search-to-detail, EUC-JP decoding (`seesaa`), site DOM parsing,
  `RequireHeader` (`instagram`), `DownloadImageAsset` persistence for covers and newly created
  performer avatars (rendered in Explore), `ModeFields`, `OnlyProviderID` retry, per-field provider
  priorities, batch `ExportLibraryNFOs`, and watcher-triggered `autoOrganizeHighConfidence`.
- **AV1 optimizer & desktop UI:** Implemented distributed mTLS 1.3 AV1 worker endpoints
  (`MountWorkerRoutesWithRunner`) and `RemoteRunner` with dedup, lease reaping, SHA-256 verification,
  and cleanup; wired cross-node `OptModeArchive` (removing temporary local staging only after DB
  commit), resource guards (`MaxThreads`, `OnlyOnAC`, `OnlyWhenIdle`, `MinFreeGB`, playback
  deferral), unlimited `maxFiles <= 0` batches, Task Center pause/resume/cancel for backup and AV1,
  and `PurgeExpiredRecoveries`. Added desktop player keyboard shortcuts (`Space`, arrows, `M`, `F`,
  `[`/`]`), fixed the 5-stage stepper stage names, expanded four-locale ARB catalogs from 553 to 631
  messages (removing hardcoded UI strings), and added permanent regression tests across `backup`,
  `fetch`, `optimizer`, `core`, `server`, `storage`, and `gui`.
Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.15 · 2026-12-17

2026-12-17 Milestone release `0.0.15` (leaving `v0.0.14` intact on `6964f1b`; `v0.1.0` stays pending
final acceptance). Releases the 2026-12-17 macOS, Windows, and Android remediation, verification,
and release signing updates below (`e9e7d7b` and `001248c`), including a release-signed Android
ARM64 `0.0.14` APK (`24.71 MB`) and AAB (`12.85 MB`) verified with `zipalign -c -P 16 4` and
`apksigner verify --print-certs` (private signing material lives strictly outside this repository).
Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

2026-12-17 Windows 11 ARM64, WSL2 Linux ARM64 `-race`, and Android 16 ARM64 emulator
re-verification and cross-platform fixes on top of `e9e7d7b`: fixed a `peer.Server` Start/Stop
data race on `s.srv` (`internal/peer/transport.go`, plus local capture in `internal/server/server.go`
and `TestServerImmediateStartStopNoRace`), added the Android per-peer `Sync user data` opt-in
switch required for symmetric bidirectional sync, scoped mobile Work Detail playback sources
strictly to the active edition, added `momo://pair` deep-link routing on both Android and desktop
Manual/URI tab, responsive 3–4 column phone landscape grid, `fmtBytes` cache labels, stale
`peerPerms` pruning, Android `OnHide` progress flush/pause, platform-aware `Ctrl+` shortcut hints
in Command Palette, Windows/Linux frameless caption controls on Settings scrim (without shifting
underlying buttons) and App Lock, and docked-player progress flush/release on tray/Settings
navigation and window close. Verified across all 23 test-bearing packages on Windows 11 ARM64
(including new NTFS `MoveFileExW` and isolated registry tests), all 5 real FFmpeg / dual-OS-process
mTLS 1.3 tests with temporary portable `jellyfin-ffmpeg 8.1.3-2`, live native Windows `momo.exe`
window (`1240×800`, 96 DPI), 10 core/backend packages with `-race` on WSL2 Debian ARM64, and live
Android 16 ARM64 emulator E2E using 16 KB page-aligned `momo-mygo-0.0.14.apk` / `.aab`
(including bidirectional userdata sync with zero hidden-library leak, Media3 Direct Play and live 480p
FFmpeg transcode, `.mkv` offline save, foldable split, landscape grid, and revoke purge). Also added
Kyokai-aligned release signing configuration (`updates.publicKey` in `mygo.json`,
`.github/workflows/release.yml`, and mirrored signing docs in `security-and-packaging.md`; private
keys live strictly outside this repository). Shipped in `0.0.15`. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

2026-12-17 Second-review critical fixes (symmetric userdata sync auth + `userdata.db` v4 cursors,
allow-listed single-library `metadata_only` export/restore, hash-verified AV1 crash
recovery + atomic `RENAME_EXCL`/`RENAME_NOREPLACE`/`MoveFileExW` no-overwrite moves), full
26-screen macOS desktop UI parity (`⌘K` Command Palette, pure-Go ISO/IEC 18004 QR modal, live
Settings search, player lifecycle progress flush & decoder release, clean human-readable badges,
553 four-locale ARB messages), Apple silicon (`macOS 27.2.1` `arm64`) verification across native
GUI + AVPlayer, `Momo MyGo.app` packaging + `codesign --strict`, APFS/NFC-NFD/offline mounts,
LaunchAgent `plutil -lint`, real FFmpeg 9.1 (VideoToolbox H.264/HEVC, `libsvtav1`, `libvmaf` 99.09,
480p/720p live transcode), dual-OS-process mTLS 1.3 E2E, stability fixes (bulk O(N)
`ReconcileCatalog`, `PurgeExpiredCaches`, pooled mTLS `streaming.Manager` with `delta=+0`
goroutines, `ReviewState == "reviewed"` protection, deterministic cross-node search pagination),
Peach-referenced Fetch hardening (29 amane studios, FC2 numeric IDs, AVBase `__NEXT_DATA__`,
StashDB/ThePornDB credential fallback, cached Gfriends index, performer propagation), and 6-target
desktop cross-builds. Shipped in `0.0.15` after Windows/Android re-verification. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.14 · 2026-12-16

2026-12-16 Comprehensive remediation of the 0.0.13 review plus full
Android and desktop visual/UX polish (aligned plan, interface drafts and platform matrix with the
combined PC and Android scope of `v0.1.0`; `v0.1.0` stays pending final acceptance). Hardened file
safety (`internal/safefs`, atomic zero-overwrite moves, sibling collision guard, durable recovery
journals, full-output AV1 quality/savings gate, bidirectional SHA-256 `RestoreOriginal`, cross-volume
organize commit-before-delete and partial-failure undo, and `RollbackUpgrade` DB path fix);
enforced strict per-node/library/media/rule authorization, `can_sync_userdata`, 500-op paginated
userdata sync, SQL-filtered incremental catalog sync with backfill/drift recovery and FTS replay
guard, 60 s `SyncCycle`, revocation purge of stream tickets and remote covers (including desktop
in-memory cover cache), and user-configured App Lock PIN without plaintext defaults; completed all
five backup modes with strict AND filtering, rate limiting, SHA-256 dedup, loop prevention,
`RestoreBackupCopy`, and accurate `RunRestoreDrill` status; hardened SQLite connection pooling via
URI pragmas (`foreign_keys`, `busy_timeout`, `WAL`, `NORMAL`, `_txlock=immediate`), `media.db` v8
composite FK `(edition_id, media_id)`, `catalog.db` v2, and `userdata.db` v3 `ImportEditionProgress`
watermark; fixed scanner in-place replacement timeline isolation, NFO-less rescan title/probe
preservation, migration idempotency and longest-prefix `RootMappings`, eight opt-in concrete Fetch
adapters, real user-space autostart, `can_play`/edition-safe multi-source playback with measured RTT,
`ResolveFailover`, and source-node FFmpeg transcode routes. Added Android `cleartextLocalhost`
loopback policy for Media3 1.5.1, ZXing QR scanning (`CAMERA`, optional hardware), landscape/track
controls, and container-preserving SHA-256 verified offline downloads; redesigned the Android UI in
Material 3 Expressive (`ui/mobile`) and fixed the floating bottom dock IME inset jump (regression
test `TestMobileDockHidesOnKeyboardAndStaysAtBottom`); polished all 19 desktop views (single-line
`paneHeader`, collapsed rail icons, `WorkDetail` cover hero and SVG stars, humanized status/size
labels, unified Privacy toggles, centered App Lock copy, `coverBitmapForWork` negative caching to
prevent reactive loops, and 373-message four-locale ARB catalogs). Verified with `gofmt`, `go vet`,
`CGO_ENABLED=0 go test -count=1 ./...`, `mygo vet`, `mygo i18n check -generated`, `checkdocs`,
Windows 11 ARM64 <-> WSL2 Debian ARM64 two-node mTLS E2E, Android 16 ARM64
emulator E2E (including live remote H.264 Media3 playback and `.mkv` offline save), all 6 desktop
`CGO_ENABLED=0` cross-builds, and Android ARM64 debug APK/AAB builds. Hardware/environment-bound
checks (macOS hardware, second physical PC, live `ffmpeg`/`ffprobe`, physical camera QR, and live
external Fetch upstreams) remain tracked in [platform-notes.md](platform-notes.md). Go 1.27.5 and
MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.13 · 2026-12-16

2026-12-16 Android system integration & Android 16 ARM64 emulator E2E
verification. Added SHA-256 verified
optional offline media downloads (`Node.SaveWorkOffline`) and one-tap cover/offline cache cleanup
(`Node.MobileCacheUsage`, `Node.ClearMobileCache`), Android biometric/device-credential unlock on
`lockWall` (`Host.AuthenticateDevice`) with automatic lock-on-background (`OnHide`), mirrored
`mobile-client.md`, and live verification on the Android 16 ARM64 emulator:
installed 16 KB page-aligned `momo-mygo-0.0.13.apk` (25.7 MB), verified zero `AndroidRuntime`/`Go`
errors on cold launch, confirmed live Android Material You dynamic palette, edge-to-edge safe
areas, and real-time Phone (`1080x2400`) -> Unfolded Foldable (`2208x1840`) 2-pane split transition
via `adb exec-out screencap -p`, then cleanly uninstalled and shut down the emulator. Go 1.27.5 and
MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.12 · 2026-12-16

2026-12-16 Mobile global library, Media3 / ExoPlayer playback, and
authorized remote PC management. Added on-demand mTLS 1.3 remote cover caching
(`Node.CoverOrRemoteCachePath`), bilateral `POST /peer/v1/userdata/push` (`PushUserdataToPeer`)
so mobile favorites/ratings/edition progress replicate immediately to paired PCs, permission-gated
`POST /peer/v1/manage/trigger` (`internal/peer/manage.go`, enforcing `can_edit`/`can_backup`/`can_av1`),
embedded Media3 / ExoPlayer mobile player (`internal/gui/mobile_player.go`) with loopback mTLS
Range/Transcode tickets, stream mode switcher (`Direct Play` / `720p Live` / `480p Cellular`), and
AV1 hardware decode indicators, plus upgraded Mobile Work Detail with separate edition pills and
authorized remote PC actions. Verified with two-node mTLS tests, `ui.NewTester` screenshots,
`CGO_ENABLED=0 go test -count=1 ./...`, and `mygo vet`. Go 1.27.5 and MyGo v1.0.0-beta.13 checked,
unchanged.

## 0.0.11 · 2026-12-16

2026-12-16 Android MyGo shell, Kotlin native bridge, adaptive foldable
split, and multi-node pairing (unifying PC and Android scope into `v0.1.0`). Added `internal/androidhost` Kotlin native module (Material You dynamic
palette, `MediaCodecList` AV1/HEVC/H.264 hardware decoder enumeration, Jetpack Window
`FoldingFeature` hinge posture, Android Keystore AES-256-GCM master key, `BiometricPrompt`, and
embedded AndroidX Media3 ExoPlayer `native.View`), `internal/gui/{mobile_theme.go,mobile_shell.go}`
(Material 3 Expressive floating bottom dock on phones, left Navigation Rail + 2-pane split on
unfolded foldables/tablets when `width >= 600 && height >= 480 && width/height >= 0.82`, predictive
back, and multi-node QR/manual/LAN pairing), 319-message four-locale ARB catalogs, Android adaptive
icon (`packaging/android/foreground.png`), and verified `mygo build -debug -platform android/arm64`
producing 16 KB page-aligned `momo-mygo-0.0.11.apk` (25.5 MB) and `.aab` (13.2 MB). Go 1.27.5 and
MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.10 · 2026-12-16

2026-12-16 PC productization. Added
`internal/privacy` (100k-round salted HMAC-SHA256 PIN App Lock with constant-time compare,
5-attempt cooldown, idle timeout, and redacted notifications), `internal/platform` (user-space
Windows/Linux/macOS login autostart specs), `internal/updater` (Ed25519 signed release manifest
verification, SHA-256 artifact check, and pre-upgrade `VACUUM INTO` snapshot + automatic
`RollbackUpgrade`), `GET /api/v1/diagnostics` redacted bundle (`internal/core/diagnostics.go`),
native MyGo 1.0 `lockWall()` overlay (`internal/gui/lock.go`), `Ctrl+Shift+B`/`Cmd+Shift+B`
instant privacy blur shortcut, upgraded Privacy & Security settings, security boundary audit tests
(`internal/server/security_test.go`), and 50,000-entry `catalog.db` scale & snapshot benchmark
(`internal/storage/benchmark_test.go`), plus 295-message four-locale ARB catalogs and mirrored
`security-and-packaging.md`. Verified on Windows 11 ARM64 and WSL2 Debian ARM64 plus 6-target
`CGO_ENABLED=0` cross-builds. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.9 · 2026-12-16

2026-12-16 AV1 auto-optimizer. Added `media.db` migration v7
(`optimizer_policies`, `optimizer_jobs`, `optimizer_recovery`), pure-Go clean-room
`internal/optimizer` (runtime synthetic-encode AV1 capability probing across NVENC/QSV/AMF/SVT-AV1/libaom,
5-stage verified pipeline with VMAF/SSIM quality gate and >=20% minimum savings gate, file-level
active-job lock, `replace` recovery area with SHA-256 verified `RestoreOriginal`, `keep_both`,
`archive`, and mTLS 1.3 `can_av1`-gated worker capability routes), `/api/v1/optimizer/*`,
283-message four-locale ARB catalogs, and native MyGo 1.0 `AV1 Optimizer` view
(`internal/gui/optimizer.go`). Verified on Windows 11 ARM64 and WSL2 Debian ARM64 plus 6-target
`CGO_ENABLED=0` cross-builds. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.8 · 2026-12-16

2026-12-16 Backup and user data sync. Added `media.db` migration v6
(`backup_rules`, `backup_copies`, `restore_drills`) and `userdata.db` migration v2
(`userdata_peer_cursors`), `internal/backup` (selective per-library backup modes, resumable mTLS 1.3
`HEAD`/`PUT` staging + mandatory SHA-256 `POST /commit` verification gated by `can_backup = 1`,
non-mirror delete protection, `VACUUM INTO` snapshot + live remote SHA-256 Restore Drill, and
deterministic bilateral `userdata_oplog` sync with unfavorite tombstones and rewatch-epoch safety),
`/api/v1/backup/*` and `/api/v1/userdata/sync`, 260-message four-locale ARB catalogs, and native
MyGo 1.0 `Backup & sync` view (`internal/gui/backup.go`). Verified on Windows 11 ARM64 and WSL2
Debian ARM64 plus 6-target `CGO_ENABLED=0` cross-builds. Go 1.27.5 and MyGo v1.0.0-beta.13 checked,
unchanged.

## 0.0.7 · 2026-12-16

2026-12-16 Playback and multi-source routing. Added mTLS 1.3
`GET /peer/v1/files/{fileID}/stream` (`internal/peer/stream.go`, strictly gated by `can_play = 1`
and root-bounded `FileID` resolution), `internal/resolver` (local/remote multi-source ranking by
`best`/`fastest`/`quality` and timeline-safe `ResolveFailover` via `identity.SameTimeline`),
`internal/streaming` (ephemeral 128-bit loopback stream tickets for remote mTLS HTTP `206` Range
Direct Play proxying and temporary FFmpeg live remux/transcode without altering originals),
`/api/v1/works/{mediaID}/sources`, `/api/v1/playback/sessions`, `/stream/{ticketID}`, and
multi-source switching in `internal/gui/player.go`. Verified on Windows 11 ARM64 and WSL2 Debian
ARM64 plus 6-target `CGO_ENABLED=0` cross-builds. Go 1.27.5 and MyGo v1.0.0-beta.13 checked,
unchanged.

## 0.0.6 · 2026-12-16

2026-12-16 Distributed global catalog. Added mTLS 1.3 `/peer/v1/catalog/changes`,
`/peer/v1/metadata/summaries`, `/peer/v1/works/{mediaID}` (strictly `FileID` specs, zero remote disk
paths), `/peer/v1/works/{mediaID}/cover`, and `/peer/v1/search` in `internal/peer/sync.go`,
strictly gated by `can_browse = 1` per library; added `SyncPeer`/`SyncAllPeers`, page-scoped
on-demand metadata hydration & `peer_metadata_cache` TTL caching, remote `GetWorkDetail` merging,
and concurrent distributed `SearchGlobalWorks` in `internal/core/global.go`; wired `POST /api/v1/peers/sync`
and `Sync index now` in the native UI. Verified two-node deduplication, private library isolation,
offline retention, incremental `afterSeq` catch-up, and revocation purge on Windows 11 ARM64 and
WSL2 Debian ARM64. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.5 · 2026-12-16

2026-12-16 PC peer networking. Added `media.db` migration v5 (`paired_peers`,
`peer_library_permissions`), `internal/peer` (Ed25519 TLS 1.3 identity outside SQLite, single-use
6-digit pairing codes + QR URI with 5-attempt brute-force invalidation and TLS cert-bound HMAC
proof, pinned mutual-TLS 1.3 peer server/client, opt-in UDP LAN discovery active only while remote
access is enabled, immediate `403` and cache purge on revocation), `/api/v1/peers/*` endpoints,
242-message four-locale ARB catalogs, native MyGo 1.0 Nodes + Pair Device + per-library permission
matrix views, and live two-node Windows 11 ARM64 <-> WSL2 Debian ARM64 mTLS verification. Go 1.27.5
and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.4 · 2026-12-16

2026-12-16 Unified data migration. Added `media.db` migration v4
(`import_batches` + `external_identities` helpers), `internal/migrate` (strictly read-only Peach
SQLite reader adaptive to `0060` & legacy schemas, read-only paginated Jellyfin REST client,
auto-inferred root path mapping, 4-stage identity matching, `identity.SameTimeline` playback
progress protection routing mismatched cuts to Review, `field_locks` preservation, and 100%
idempotent re-runs), `/api/v1/import/*` endpoints, 218-message four-locale ARB catalogs, and
native MyGo 1.0 Import & Migration view. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.3 · 2026-12-16

2026-12-16 Automated management. Added `media.db` migration v3 (`fetch_providers`,
`fetch_cache`, `fetch_provenance`, `review_items`, `organize_batches`, `organize_ops`, `tasks` with
`RedactLog`), `internal/organize` (safe cross-platform path template sanitizer, Dry Run planner,
same-name conflict protection, journaled same-volume & cross-volume SHA-256 verified moves, and
one-click Undo), `internal/fetch` (8-category Peach `945ae9b`/amane `0.30.0` source matrix, lock-respecting
field merger, conflict routing to Review Queue, graceful pause on auth/rate/layout errors, and
undoable provenance), `internal/watcher` (debounced stability watcher), automation `/api/v1/*`
endpoints, 200-message four-locale ARB catalogs, and native MyGo 1.0 Review, Organize, Fetch & Sources,
and Task Center views. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.2 · 2026-12-16

2026-12-16 Local media library. Added `internal/nfo` (Kodi/Jellyfin/Peach
`<movie>` parser, non-overwriting atomic writer, companion cover finder), `internal/probe`
(pure-Go MP4/MKV header probing, streaming SHA-256, optional `ffprobe`), `internal/scanner`
(incremental scan, moved-file relinking preserving `FileID`/`EditionID`/progress, multi-edition
splitting, offline volume retention), `media.db` migration v2 (`works_fts` + entity aliases and
safe merge), library `/api/v1/*` endpoints, 165-message four-locale ARB catalogs, and native
MyGo 1.0 Library cover rendering, Explore & merge, WorkDetail inline editor/rating/NFO export,
offline Play guard, `Ctrl+K`/`Cmd+K` search shortcut, and built-in `ui/video` + external player.
Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

## 0.0.1 · 2026-12-16

2026-12-16 Engineering and data baseline.
Added `internal/identity`, `internal/storage` (`catalog.db`, `media.db`, `userdata.db` on
`modernc.org/sqlite v1.64.0`), `internal/config`, `internal/core`, `internal/server` (`/api/v1`),
four-locale ARB catalogs (`locales/`), native MyGo 1.0 desktop shell (`internal/gui`), unified
`cmd/momo` entry point (desktop + `--headless`), and mirrored concept docs. Go 1.27.5 and MyGo
v1.0.0-beta.13 checked, unchanged; `modernc.org/sqlite v1.64.0` added.

2026-12-16 upstream review. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

2026-12-16 initialization. Established repository conventions (`AGENTS.md`), mirrored bilingual
documentation, the Go module with the version package and documentation mirror check, and the
interface drafts in `design/`. Go 1.27.5, MyGo v1.0.0-beta.13.
