# Android mobile client

Momo MyGo's Android client runs the same Go + MyGo core and reuses the PC mutual-TLS 1.3 peer
protocol without a separate server product.

## Adaptive Material 3 Expressive UI

- **Phone layout**: edge-to-edge safe-area layout with a floating Material 3 Expressive bottom dock
  (`Library`, `Favorites`, `Nodes`, `Settings`), predictive system back (`KeyBack` / `KeyEscape`),
  a responsive 3–4 column poster grid in phone landscape, and one-tap Privacy Blur / App Lock
  controls in the top bar.
- **Foldable & tablet layout**: automatically switches to a left Navigation Rail and 2-pane
  master-detail split when `width >= 600 dp`, `height >= 480 dp`, and `width / height >= 0.82`
  (or when Jetpack Window reports a vertical half-opened `FoldingFeature`).
- **Dynamic color**: uses Android 12+ Material You tonal roles (`DynamicPalette`) when available,
  falling back to Momo Peach Material 3 tokens (`#FCF8F8`/`#A2385A` light, `#161213`/`#FFB0C5`
  dark).

## Kotlin native bridge (`internal/androidhost`)

`internal/androidhost` bridges Android platform APIs to Go via MyGo's Kotlin native module system:

- `Info()` and `DynamicPalette()` for device metadata and Android 12+ Material You colors.
- `Decoders()` enumerating `MediaCodecList` for `video/av01` (AV1), `video/hevc`, and `video/avc`
  hardware/software capabilities and 10-bit profiles.
- `WatchPosture()` observing Jetpack Window `FoldingFeature` hinge state.
- `MasterKey()` wrapping a 32-byte key in Android Keystore (`AES/GCM/NoPadding`).
- `AuthenticateDevice()` integrating Android `BiometricPrompt` / device-credential unlock with
  automatic lock-on-background (`OnHide`).
- `ExoPlayerView` (`native.View`) embedding AndroidX Media3 ExoPlayer (`PlayerView`) directly in
  `ui.NativeView`, streaming over loopback mTLS 1.3 Range/Transcode tickets (`/stream/{ticketID}`)
  or local offline downloads.

## Multi-node sync, remote PC triggers, and offline cache

- Connects to multiple PC nodes via `momo://pair` QR URI, manual `host:port` + 6-digit code
  (LAN, EasyTier, Tailscale), or LAN UDP discovery.
- Fetches remote covers on demand (`Node.CoverOrRemoteCachePath`), requires an explicit per-peer
  `Sync user data` opt-in switch on both the PC and Android Nodes screens before pulling or pushing
  favorites/ratings and per-edition watch progress (`POST /peer/v1/userdata/push`), scopes Work
  Detail playback sources strictly to the active edition, flushes and pauses playback on Android
  background (`OnHide`), and triggers authorized remote PC tasks (`POST /peer/v1/manage/trigger`,
  strictly gated by `can_edit`, `can_backup`, and `can_av1`).
- Supports optional SHA-256 verified offline downloads (`Node.SaveWorkOffline`) and one-tap cover
  and offline media cache cleanup (`Node.ClearMobileCache`).
