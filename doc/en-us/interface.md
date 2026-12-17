# Interface

Momo MyGo's desktop interface (`internal/gui`) is built directly with native MyGo 1.0
(`github.com/egoist/mygo/ui`) following the confirmed visual drafts in `design/` and the shell
shared by Kyokai and Nextcloud MyGo.

## Shell and design decisions

- **Frameless chrome:** `mygo.TitleBarHiddenInset` with `VibrancyMica` on Windows 11,
  `VibrancySidebar` on macOS, custom drawn window buttons on Windows/Linux, and 4 pt (Windows/Linux)
  vs 14 pt (macOS) floating pane corners.
- **Accent color:** follows the desktop accent by default, with **Momo Peach** (`#E2466D` light /
  `#F0627E` dark) selectable in Settings.
- **Navigation layouts:** full Sidebar (showing Primary destinations, all 6 `Manage` entries
  directly: `Review`, `Organize`, `Sources`, `Import`, `Backup`, `AV1 Optimize`, plus `Nodes` and
  the footer), collapsed Rail, and Top tabs.
- **Player placement & lifecycle:** opens inside the main pane by default, with a button to pop out
  into a separate window and a default setting in Settings › General. Navigating away from the
  docked player via sidebar, rail, top tabs, or Command Palette (`navigateTo`) automatically
  flushes edition playback progress and releases the native `VideoPlayer`. Desktop player keyboard
  shortcuts cover `Space` (play/pause), `Left`/`Right` (±10 s), `Up`/`Down` (volume ±10%), `M`
  (mute), `F` (fullscreen), and `[`/`]` (playback rate). Because `mygo/ui/video` (`v1.0.0-beta.14`)
  does not expose desktop audio/subtitle track-selection APIs, multi-track switching on desktop uses
  the external player handoff (while Android Media3 supports in-app track selection).
- **Work detail & management polish:** Desktop Work Detail keeps `Library` highlighted across
  Sidebar, Rail, and Top tabs, renders circular performer avatars/initials (matching Explore and
  respecting Privacy blur), formats edition durations with tabular `mm:ss` / `hh:mm:ss`, scopes
  playability and listed playback sources strictly to the selected edition, includes a collapsible
  **Targeted fetch** drawer (`Fill missing`, `Full refresh`, single-field unlocked refresh including
  `cover`, and single-provider cache-bypassing retry), and resets transient drawer/notice state when
  switching works. Backup's local archive card exposes library selection and the authorized user
  data toggle directly alongside the optional passphrase; Sources shows a `Key saved` badge (never
  the secret) and custom endpoint URLs; Optimizer displays probed online remote AV1 workers.
- **Command Palette, QR Pairing & Settings:** `⌘K`/`Ctrl+K` opens the global search & quick-action
  Command Palette (`internal/gui/palette.go`); the Nodes pairing modal renders a pure-Go ISO/IEC
  18004 QR code (`internal/gui/qr.go`) alongside the single-use 6-digit code; Settings offers live
  search across grouped tabs matching `design/Settings.html`.
- **Privacy and copy:** one-click Privacy blur immediately masks titles and posters; main views
  never display raw `MediaID`, `FileID`, `NodeID`, hashes, raw FFmpeg stderr, internal namespaces
  (`std`), raw video filenames as code aliases, or internal database paths (technical inspection
  lives under Settings › Privacy and Diagnostics).

## Localization

All user-facing copy lives in ARB-formatted catalogs under `locales/` (`en`, `zh-Hans`, `zh-Hant`,
`ja`; currently 645 messages). `go tool mygo generate` writes `locales/catalog_gen.go` and
`go tool mygo i18n check -generated` enforces complete parity across all four languages.
