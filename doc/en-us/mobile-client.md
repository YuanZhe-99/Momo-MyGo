# Android mobile client

Momo MyGo's Android application (`com.yuanzhe.momomygo`, ARM64, Android 8.0+ / API 26+) embeds the same Go + MyGo node core as desktop, pairing directly with computers over mutual TLS 1.3 (protocol v2) while also supporting on-device downloads, offline playback caches, and local libraries without any central server.

## Adaptive Material 3 Expressive UI

- **Phone, foldable & tablet layouts**:
  - **Phones**: Edge-to-edge safe-area layout with a floating Material 3 Expressive bottom dock (**Library**, **Favorites**, **Downloads**, **Devices**, **Settings**), predictive system back (`KeyBack` / `KeyEscape`), responsive 3–4 column landscape grids, and top-bar Privacy Blur and App Lock actions.
  - **Foldables & tablets**: Switches automatically to a left Navigation Rail and two-pane master-detail split whenever `width >= 600 dp`, `height >= 480 dp`, and `width / height >= 0.82` (or when Jetpack Window reports a vertical half-opened `FoldingFeature`), clamping bottom insets cleanly while the software keyboard is open.
- **Library browsing, filters & gestures**:
  - The Library toolbar switches between **Grid** and **List** views, adjusts poster card size (**Small**, **Medium**, **Large**), orders items ascending or descending by **Updated**, **Name**, or **Year** (or a stable **Random** shuffle with **Shuffle again**), and scopes searchable **Studio**, **Performer**, **Series**, and multi-select **Tags** filters to the selected local or paired computer library alongside search, **Playable**, and **AV1** chips.
  - Drag vertically anywhere over posters to scroll, swipe horizontally across filter bars to reveal additional devices, tap to open **Work Detail**, or pull down at the top to refresh.
- **Theme, copy & device management**: Uses Android 12+ Material You dynamic tonal palettes (`DynamicPalette`) when available, falling back to Momo Peach Material 3 tokens (`#FCF8F8`/`#A2385A` light, `#161213`/`#FFB0C5` dark) and an adaptive icon (`packaging/android/foreground.png`). Codeless works display natural titles rather than `"LOCAL"`. **Devices** and **Settings** provide inline editing for this device's display name (`Node.SetDisplayName`) and paired computers' multi-address lists (`Node.SetPeerAddresses`), active scan and sync-warning banners, and localized idle auto-lock timers (`1 min / 5 min / 15 min / Never`).

## Kotlin native bridge (`MyGo-MediaCore/androidhost`)

The Android runtime bridges platform APIs to Go through MyGo's native Kotlin module (`com.github.yuanzhe_99.mygo_mediacore.androidhost`) and `MyGo-MediaCore/download/transferhost`:

- **Display, posture & codecs**: `Info()` and `DynamicPalette()` query device metrics and Material You colors; `WatchPosture()` observes Jetpack Window `FoldingFeature` hinge posture; `Decoders()` inspects `MediaCodecList` for hardware and software `AV1` (`video/av01`), `HEVC`, and `H.264` capabilities (including 10-bit profiles) to guide source ranking.
- **Keystore & biometric security**: Wraps the profile's 32-byte master key (`momo-mygo-master` / `momo-master.bin`) in Android Keystore (`AES/GCM/NoPadding`), integrates `BiometricPrompt` / device-credential unlock (`AuthenticateDevice()`), and flushes playback progress, pauses video, and engages App Lock automatically when the window moves to the background (`OnHide`).
- **QR camera pairing & SAF archiving**: Launches an embedded ZXing camera scanner (`QrScanActivity`, `exported=false`, zero Google Play Services dependency) for `momo://pair` QR invites, monitors Wi-Fi connectivity and foreground transfer notifications (`transferhost`), and writes SHA-256-verified archive copies to user-granted Android Storage Access Framework folders (**Save a copy**).

## Playback, gestures, and display power

- **Embedded Media3 / ExoPlayer (`ExoPlayerView`)**: Plays local downloads, offline cache files, and loopback mTLS 1.3 Range or Live Transcode stream tickets (`/stream/{ticketID}`, with `cleartextLocalhost: true` restricted strictly to `localhost` / `127.0.0.1` / `::1`). Provides in-app audio and subtitle track pickers, source/quality switching, timeline-checked failover (`resolver.ResolveFailoverWithCaps`), 20-second active playback progress saves, and 60-second throttled peer userdata pushes (plus immediate flush on pause, exit, or completion).
- **Aspect-ratio auto-rotation, cutout bleed & HUD**: `SetOrientation` (`"auto"`, `"landscape"`, `"portrait"`) and `SetImmersive` rotate playback automatically to match the video's aspect ratio (lockable per session), hide system bars (`BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE`), extend video across display cutouts while keeping HUD buttons clear of cutout insets, and auto-hide controls after 3 seconds of idle active playback via an always-mounted tap layer (`mob-pl-tap`), restoring normal orientation and bars on exit.
- **Touch gestures (`Settings → Playback gestures`)**:
  - **Horizontal swipe seek** (enabled by default): Drag across the stage to preview target timestamps and release to seek once.
  - **Vertical brightness & volume swipes** (opt-in): Swipe vertically on the left half to adjust activity window brightness (`1–100%`, leaving system settings untouched and restoring on exit) or on the right half to adjust player gain (`0–100%`). Independent per-device memory switches (off by default) optionally remember each level across videos; locking player controls disables swipe gestures.
- **Screen wake lock**: While Media3 reports active playback in a visible player, MyGo holds Android's `FLAG_KEEP_SCREEN_ON` (even when HUD controls are hidden or locked) and clears it automatically on pause, end of stream, playback error, App Lock, backgrounding, or leaving the player — requiring zero extra Android permissions.

## Thin-client sync, downloads, and offline cache

- **Automatic foreground reconnection**: On cold launch, returning to the foreground, and network recovery, the client probes paired computers concurrently (with an automatic early retry on transient failure while visible) and refreshes catalog availability incrementally.
- **Sharing, downloads & remote triggers**: Paired phones automatically stream all regular libraries on connected computers, allow delegated downloads, and sync personal data without per-library switches (full two-way folder `Sync` is reserved for computer-to-computer links; removing the device revokes access immediately). Users can queue direct HTTP(S) downloads locally on both **Full** and **Store** builds, run on-device BitTorrent/magnet downloads on **Full** builds (defaulting to **Wi-Fi only**), delegate downloads to paired computers ([downloads.md](downloads.md)), cache remote works via **Save offline** (`Node.SaveWorkOffline`), clear cover and offline playback caches (`Node.ClearMobileCache`, preserving **On-device downloads**), and trigger authorized remote computer tasks (`Scan`, `Fetch`, `Sync`, `AV1`).
