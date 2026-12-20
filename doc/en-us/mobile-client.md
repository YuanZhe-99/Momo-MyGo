# Android mobile client

[Downloads](downloads.md) gives Android a separate device library, a Wi-Fi gate, an on-demand foreground service and a verified copy to the chosen Android document tree. The offline cache controls leave this library intact.

The Kotlin namespace is `com.github.yuanzhe_99.mygo_mediacore.androidhost`. The app keeps the original package and supplies `momo-mygo-master`, `momo-master.bin` and the localized QR prompt. Hiding the window flushes progress and pauses playback. Leaving playback sends one pause and restores orientation. Shutdown closes the subscription and native player.

While Media3 reports active playback in the visible player, MyGo sets Android's `FLAG_KEEP_SCREEN_ON`. Pausing, reaching the end, a playback error, App Lock, backgrounding or leaving the player releases it. Returning to a paused video leaves the usual screen timeout in effect. Hiding or locking the playback controls alone keeps the video visible. No extra permission or change to system settings is required.

Momo MyGo's Android client runs the same Go + MyGo core and reuses the PC mutual-TLS 1.3 peer
protocol (v2) as a thin client without a separate server product.

## Adaptive Material 3 Expressive UI

Use the Library toolbar to switch views, adjust card size, sort and filter. Select a local library or a browsable library on a paired computer. Device selection scopes the studio, performer, series and multi-tag pickers to that device. Combine them with search, Playable and AV1. Clear filters restores all devices.

Drag vertically on posters to scroll the Library, tap to open a work or swipe across filters to reveal more devices. Pull down at the top to refresh. On launch, returning to the foreground and network recovery, the client checks paired computers concurrently and updates the catalog as each responds. A failed connection gets one early retry while the app stays visible. The normal maintenance schedule and existing library permissions still apply.

In **Settings → Playback gestures**, horizontal seeking starts enabled. Drag on the video to preview a position and release to seek once. Vertical swipes start disabled. When enabled, swipe up or down on the left to adjust window brightness or on the right to adjust player volume. Each level has its own memory switch, off by default. Leaving playback restores system brightness and the next video starts at normal gain unless a saved value applies. Turning memory off clears the saved level. These preferences stay on the device. Locking the controls blocks swipes.

- **Phone layout:** Edge-to-edge safe-area layout with a floating Material 3 Expressive bottom dock
  (`Library`, `Favorites`, `Downloads`, `Devices`, `Settings`), predictive system back (`KeyBack` / `KeyEscape`),
  a responsive 3–4 column poster grid in phone landscape, and one-tap Privacy Blur / App Lock
  controls in the top bar. User-visible labels align with desktop v0.2 (`Nodes` → `Devices`,
  `Backup` → `Sync`).
- **Foldable & tablet layout:** Automatically switches to a left Navigation Rail and 2-pane
  master-detail split when `width >= 600 dp`, `height >= 480 dp`, and `width / height >= 0.82`
  (or when Jetpack Window reports a vertical half-opened `FoldingFeature`). The foldable rail uses
  reactive `SafeArea().Get()` (clamping bottom inset during IME) and responsive narrow-foldable
  left-pane width.
- **Dynamic color & adaptive icon:** Uses Android 12+ Material You tonal roles (`DynamicPalette`)
  when available, falling back to Momo Peach Material 3 tokens (`#FCF8F8`/`#A2385A` light,
  `#161213`/`#FFB0C5` dark). `packaging/android/foreground.png` (432×432) centers the twin-leaf
  gradient peach strictly inside the 66/108 adaptive safe zone over `#161213`.
- **Reactivity, disabled states & no `"LOCAL"` (`#10`, `#14`):** `m3Switch` and `m3Segmented` use
  `syncedSignal` guarded with `ui.Untrack` so external state refreshes without spurious callbacks.
  `m3FilterChip` and `m3ActionTile` wire real `.Disabled(...)` states (disabling remote/offline
  actions when zero devices are paired or unauthorized, and disabling clear-cache when empty).
  Codeless cards and detail bars use `displayTitle` and `posterToneKey` instead of `"LOCAL"`.
  Library and Devices surface `#21` `m3SyncWarningBanner` and active `m3ScanBar` progress. Work
  Detail picks the first available local edition, then remote, then `Editions[0]`. Idle lock
  intervals use localized `1 min / 5 min / 15 min / Never`. Mobile Settings and Devices both expose
  inline local device-name editing (`Node.SetDisplayName`) alongside a paired-device multi-address
  editor (`Node.SetPeerAddresses`). Mobile Settings stays mobile-only (no
  sidebar layout, detached window, or login autostart).

## Kotlin native bridge (`MyGo-MediaCore/androidhost`)

`MyGo-MediaCore/androidhost` bridges Android platform APIs to Go via MyGo's Kotlin native module system:

- `Info()` and `DynamicPalette()` for device metadata and Android 12+ Material You colors.
- `Decoders()` enumerating `MediaCodecList` for `video/av01` (AV1), `video/hevc`, and `video/avc`
  hardware/software capabilities and 10-bit profiles.
- `WatchPosture()` observing Jetpack Window `FoldingFeature` hinge state.
- `mobileHost.MasterKey()` wrapping a 32-byte key in Android Keystore (`AES/GCM/NoPadding`).
- `AuthenticateDevice()` integrating Android `BiometricPrompt` / device-credential unlock with
  automatic lock-on-background (`OnHide`).
- `SetOrientation(mode)` (`"landscape"`, `"portrait"`, `"auto"`) and `SetImmersive(enabled)`
  auto-rotate playback to match the video's aspect ratio (using candidate dimensions immediately,
  then ExoPlayer `onVideoSizeChanged` with `pixelWidthHeightRatio` until the user manually toggles
  `mpl-rot`), enable immersive hidden system bars (`BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE`) and
  display-cutout extension (`LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS` on API 30+, `SHORT_EDGES` on API
  28–29), and restore normal orientation/bars when exiting playback, locking the app, or handling a
  pairing URI. `mob-player-bleed` extends `mob-video-stage`, `mob-pl-tap`, and HUD scrims past
  MyGo's root `SafeArea()` padding across the full physical screen including the cutout while
  keeping top/bottom HUD button padding clear of the cutout and keeping `mobShellMode.split`
  stable while playing so rotations do not tear down ExoPlayer.
- `ExoPlayerView` (`native.View`) embedding AndroidX Media3 ExoPlayer (`PlayerView`) directly in
  `ui.NativeView`, streaming over loopback mTLS 1.3 Range/Transcode tickets (`/stream/{ticketID}`)
  or local offline downloads. The mobile player HUD removes internal engine badges (such as
  `"MEDIA3 / EXOPLAYER"` and `"AV1 HW"`), uses `icRewind10`/`icForward10` icons and a compact
  toggleable stream-mode/source menu, keeps an always-mounted transparent tap-catcher sibling
  (`mob-pl-tap`) painted above `mob-video-stage` so Android `SurfaceWindow` retains the full stage
  in `NativeView` `covers` even while the HUD is hidden (allowing taps to reliably toggle controls
  off and back on), auto-hides the HUD after 3 s of idle active playback (cancelled while paused,
  errored, or while quality/track drawers are open), locks the ExoPlayer `stageKey` once attached to avoid native
  view teardown, fails over via `resolver.ResolveFailoverWithCaps`, auto-saves progress only while
  playing (20 s interval, deduplicated), and throttles peer userdata pushes to 60 s (plus
  pause/close/complete).

## Thin-client sync, remote PC triggers, and offline cache

- Connects to multiple PCs via `momo://pair` QR URI, manual `host:port` + 6-digit code, or LAN UDP
  discovery. On the `Sync` matrix, phones toggle **`Off | On`** only (`On` maps to `stream`; full
  PC `sync` is rejected with `400` / `ErrMobileSyncUnsupported`).
- Fetches remote covers on demand (`Node.CoverOrRemoteCachePath`), syncs favorites/ratings and
  per-edition watch progress with paired PCs (`POST /peer/v1/userdata/push`), flushes and pauses on
  `OnHide`, and triggers authorized remote PC tasks (`POST /peer/v1/manage/trigger`, gated by
  `can_edit`, `can_backup`, and `can_av1`).
- Supports optional SHA-256 verified offline downloads (`Node.SaveWorkOffline`) and one-tap cover
  and offline media cache cleanup (`Node.ClearMobileCache`).
