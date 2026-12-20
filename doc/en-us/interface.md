# Interface

Library on Android and desktop offers grid and list views. Grid cards have small, medium (default) and large sizes. Each device remembers its view, card size, sort field and direction. Choose update time, name, year or random order. A shuffle keeps its order through refreshes and pagination until the matching set changes or you shuffle again. Unknown years appear last in both directions. Changing a filter or sort starts at the first page.

MyGo-UI handles window buttons, geometry, per-window reactive state, scroll retention, base colors, split layout and press effects. MediaCore supplies task grouping, progress, redacted log views, sync warnings and encoder names. The application retains its brand, catalog cards, exploration, import and provider screens and four ARB catalogs.

**Downloads** is a primary destination with a download arrow. Import uses the folder icon. The queue has a new download form, counts, state filters, refresh and per-item controls. The settings shortcut opens **Download settings** in the same list as the other device settings. The Android dock and tablet rail include Downloads. On a narrow phone the dock keeps all five icons and their accessibility labels. Back from download settings returns to the page that opened them.

`forms.CenteredColumn` divides surplus space equally inside the current pane, after navigation. Download, Task, Organize and Sources pages keep their 880 point limit, Sync 920, Import and Devices 1040, AV1 1160 and the settings body 760. The catalog pages retain their centered 1080 point grid. Headers, split views and video surfaces keep their own sizing. [Download workflow](downloads.md).

Momo MyGo's desktop interface (`internal/momo/gui`) is built directly with native MyGo 1.0
(`github.com/egoist/mygo/ui`) following the confirmed v0.2 visual drafts in `design/` and the shell
shared by Kyokai and Nextcloud MyGo.

## Shell, tokens, and four-tier scope model

- **v0.2 tokens & frameless chrome:** `mygo.TitleBarHiddenInset` with `VibrancyMica` on Windows 11,
  `VibrancySidebar` on macOS, custom drawn window buttons on Windows/Linux (hidden on all overlays:
  Settings, Pair, Command Palette; backed by `syncedSignal`), and 4 pt (Windows/Linux) vs 14 pt
  (macOS) floating pane corners. `style.go` uses `design/momo.css` v0.2 tokens (dark `accentText`
  `#93C5FD` system / `#FBCFE0` peach, translucent `border`/`borderStrong`/`hairline`, separate
  `*Dot` vs text tones, macOS `base` `#ECECEF`/`#1B1B1F`, 10 `posterPalettes`, `sidebarW = 244`,
  `railWMac = 82`, `sbTopH = 50`, `paneHeaderH = 48`, `topBarH = 44`/`48`). On macOS, `sidebar`,
  `sb-top`, and `topbar` drop redundant top container padding and apply the vertical offsets
  returned by `titleBarMetrics` so sidebar and top-bar controls share the traffic lights'
  centerline, while the floating pane keeps symmetric `paneMargin` (`8 pt`) top, right, and bottom
  gaps and vertically centers `pane-head` inside `paneHeaderH` (`48 pt`) matching
  `design/momo.css`. Follows the desktop accent by default, with **Momo Peach** selectable in
  Settings.
- **Persistent scroll positions:** Every desktop and mobile `ui.ScrollView` binds a persistent
  `*ui.ScrollState` via `TrackScroll` (`App.scrollView` / `App.scrollViewScoped`) so `DynamicOn`
  rebuilds (expanding/collapsing cards, toggles, or background refreshes) preserve the current
  scroll offset while resetting to `(0, 0)` on logical scope changes (such as switching work ID,
  Settings tab, Import step, library page, or filter tab).
- **Four-tier scope model (`#13`):** Management views and Settings surface explicit scope bars and
  tags (**App** / **Library** / **Device** / **Library × Device**) matching the backend split in
  [architecture.md](architecture.md), rather than mixing hardware limits into library rules or
  implicitly selecting index `[0]`.
- **Navigation terminology & layouts:** Supports full Sidebar (Primary destinations, all 6 `Manage`
  entries directly visible: `Review`, `Organize`, `Sources`, `Import`, `Sync`, `AV1 Optimize`, plus
  `Devices` and the footer), collapsed Rail, and Top tabs. User-visible labels rename `Backup` →
  **`Sync`** and `Nodes` → **`Devices`** (keeping legacy Go i18n identifiers for compatibility).
- **Unified brand icons & tray templates (`#6`):** `packaging/icon.png` (1024×1024),
  `packaging/android/foreground.png` (432×432), and in-app `brandMark` / `icMark` share the
  twin-leaf curved-crease peach mark (`#FFB38A → #F0627E`). `internal/momo/gui/tray.go` embeds
  8×-supersampled pure-black alpha templates (`tray-darwin.png` 36×36 = 2× Retina at 18 pt;
  `tray.png` 48×48) with `IconIsTemplate: true` so MyGo `v1.0.0-beta.14` adapts dark/light ink
  automatically across macOS, Windows, and Linux (where `org.freedesktop.portal.Settings` is
  available).
- **First-run setup illustration & language switcher (`#1`):** `internal/momo/gui/tourart.go` renders a
  Kyokai-aligned 3D axonometric illustration (`boxModel`/`computerModel`, platform-specific Apple,
  Windows, and Linux marks, 5 s `bob` animation gated by `ReduceMotion()`, localized `setupArtLabels`).
  The language segmented control resolves the active pill via `effectiveLanguage(c)` and switches
  immediately (`chooseLanguage` + `OnLocaleChanged`).

## Views, player HUD, and copy boundaries

- **No `"LOCAL"` fallback (`#14`):** Codeless works never render `"LOCAL"`. Cards, thumbnails,
  list rows, and Command Palette display `displayTitle` (title or filename) and deterministic
  `posterToneKey(mediaID, title, code)` colors.
- **Scan progress, filters, fluid grids, `#21` warnings & Work Detail:** Home and Library display
  live `scanBar` progress with view-in-Tasks and cancel controls, plus a calm first-scan empty state
  (never `LibraryEmpty` while scanning) and `#21` paused-sync warning banners. Library adds a
  secondary local filter row (`lib-filters`) with searchable `ui.PopoverBase` pickers for
  **Library** (`All libraries` or a single local library), **Studio**, **Performers**, **Series**,
  and multi-select **Tags** alongside a **Clear filter** action (combinable with search, `Playable`,
  and `AV1`; hidden while browsing `Remote` or a specific remote device). Library's poster grid and
  Home's Continue Watching / Recently Added grids use MyGo CSS grid
  (`s.Columns(s.RepeatAutoFill(s.Fr(1).Min(...)))`) with fluid aspect-ratio posters so rows align
  flush with the toolbar and section headers across window widths without stretching partial last
  rows. Work Detail prefers the first available local edition over remote or stale empty
  `Editions[0]`, lists `#23` alternate encodes and `#24` multi-part files cleanly, adds an inline
  **Move to library** drawer (plus per-local-file move buttons) to relocate an entire work, the
  selected edition, or a single file to another library when two or more libraries exist, keeps
  paths/hashes/`FileID`s inside a collapsed details disclosure, and includes the collapsible
  **Targeted fetch** drawer plus a direct **Fetch info** button in the hero action bar (with busy
  state and verification jump), localized edition/namespace labels (`localizedEditionLabel` /
  `localizedNamespaceLabel`), and edition-type / Chinese-subtitle chips. Library grid cards and list
  rows also provide a compact per-item **Fetch info** icon button for single-work refreshes.
  **Favorites** and **History** share the same pinned Library-style search/scope/quick-filter
  toolbar (`All`/`Local`/`Remote`, paired peer pills, `Playable`, `AV1`), searchable facet filter
  row (**Library**, **Studio**, **Performers**, **Series**, multi-select **Tags**, and **Clear
  filter**), **Grid / List** header view toggle, flush responsive CSS poster grid, and pagination
  (backed by `Node.QueryFavoritesPage` and `Node.QueryHistoryPage`); Favorites keeps custom list
  quick-filter chips and star ratings, and History groups single-session coalesced entries under
  Today / Yesterday / Earlier this week / Earlier in both Grid and List views.
- **Universal icon-only player HUD (`#8`, `#9`, `#10`):** Opens in-pane by default with pop-out
  anytime (reactive `detachedPlayerView`). Uses compact outlined vector icons (`↺10`, play/pause,
  `↻10`, volume/mute, subtitles hint, PiP, fullscreen, pop-out, external player) with localized
  tooltips, and collapses source, quality, and edition switching into a single `ui.PopoverBase`.
  `savePlayerProgressAt` debounces slider seeks (350 ms) and skips redundant writes; failover uses
  `resolver.ResolveFailoverWithCaps`. Because `mygo/ui/video` (`v1.0.0-beta.14`) does not expose
  desktop audio/subtitle track-selection APIs, multi-track switching on desktop uses the external
  player handoff.
- **Desktop management views (`Sync`, `Devices`, `Import`, `Sources`, `Organize`, `AV1 Optimize`,
  `Review`, `Tasks`):** `internal/momo/gui/sync.go` replaces `backup.go` with a calm 0-peer empty state,
  `#21` paused-warning banners (with redacted reasons and explicit manual resume/rebind/unlink),
  per-library × per-device `Off | Stream | Sync` matrix (mobile `Off | On`), `#22`/`#23`
  initial-sync strategy modal, device-local sync options, recovery area, and local snapshot
  export/import. `Devices` (`nodes.go`) mirrors per-device access controls with precomputed QR
  bitmaps; `Import` (`import.go`) presents a 2-step `Peach Data` folder & Jellyfin wizard
  (defaulting Jellyfin to username + password sign-in with an API-key toggle, per-source toggles,
  and non-blocking Peach continuation when Jellyfin fails) with structured `ReasonCode` pills;
  `Review` (`automation.go`) presents a queue-level Select all / Deselect all toolbar with batch
  **Keep current** and **Accept best** actions alongside a side-by-side before/after comparison
  table backed by live `WorkDetail` values and lock flags, per-field checkboxes and **Select all
  fields** / **Deselect all**, per-source **Use all**, **Combine** chips for `performers`/`tags`,
  and localized review summaries (loading up to 200 pending items); `Sources` adds the **This
  device** card (**Background auto-fetch** toggle and **Gentle / Balanced / Fast** speed control),
  user-assisted verification banners (also surfaced in `Tasks`), and per-site **Verify** buttons on
  blocked sites;
  `Tasks` (`automation.go`) displays redacted logs inside height-capped scrollable disclosures
  (collapsed by default with line counts on finished/cancelled tasks, expanded and scrollable on
  attention tasks); `AV1 Optimize` (`optimizer.go`) splits library rules from device
  settings and displays friendly encoder names (e.g. `NVENC AV1`, `SVT-AV1 (CPU)`); `Settings`
  (`settings.go`) adds library CRUD and keeps internal DB filenames inside a collapsed Diagnostics
  disclosure.
- **Command Palette, QR Pairing & Settings:** `⌘K`/`Ctrl+K` opens the Command Palette; pairing
  renders a pure-Go ISO/IEC 18004 QR code alongside the 6-digit code; Settings provides live search.
  `internal/momo/gui/app.go` registers `golang.org/x/image/webp` and `image/gif` decoders alongside PNG
  and JPEG.
- **Privacy & `Peach` copy boundary:** Main views use calm user-facing copy and never surface raw
  `MediaID`, `FileID`, `NodeID`, hashes, raw FFmpeg stderr, internal namespaces, or `amane` (the
  `amane_opt` row displays as **Additional catalogs**). **`Peach`** is strictly limited to
  `Import*`, `SetupMoreImport*`, `HistoryImportedFrom("Peach")`, and the **Momo Peach** accent
  (`SettingsAccentPeach`/`SettingsAccentDesc`).

## Localization

All user-facing copy lives in ARB-formatted catalogs under `locales/` (`en`, `zh-Hans`, `zh-Hant`,
`ja`; currently **1,334** messages per locale).
`go tool mygo generate` writes `locales/catalog_gen.go` and `go tool mygo i18n check -generated`
enforces complete parity across all four languages.
