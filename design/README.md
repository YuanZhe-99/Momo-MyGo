# Interface design (v0.2 draft)

Static HTML/CSS reference screens for **Momo MyGo** (desktop: Windows, macOS, Linux; mobile: Android
phone, foldable, tablet), following the shell of **Kyokai**, **EasyTier MyGo**, and **Nextcloud
MyGo** with media-library patterns from **MyAnime**. Open [index.html](index.html) or
[Home.html](Home.html) directly in a browser (`file://` works).

A reviewer bar at the bottom (hidden with `?shot`) switches **screen**, **Win / Mac**,
**Light / Dark**, **Sidebar / Rail / Tabs**, **Blue / Peach** accent, and **Normal / Blur**.
Choices stay in the URL query string across links. All codes, titles, people, machine names, and
paths are synthetic placeholders.

## What changed in the v0.2 redesign

The native application places [Downloads](Downloads.html) in the desktop sidebar, rail, top bar and command palette and in the Android dock and rail. Its new download form sits above a filterable queue. The settings shortcut opens [Download settings](SettingsDownloads.html) in the device settings list. The mobile settings list opens the same preferences independently of the queue. The pause-all and clear-finished commands in `Tasks.html` apply to ordinary jobs only. `Nodes.html` retains a separate download switch beside each library's mode. Bounded desktop pages center inside the available pane, excluding navigation. The reference page filters synthetic records. Transfer and configuration actions run only in the native app. See [the workflow](../doc/en-us/downloads.md).

1. **Four explicit scopes (`App` · `Library` · `Device` · `Library × Device`):**
   - **App** ([Settings.html](Settings.html), [SettingsPrivacy.html](SettingsPrivacy.html)): language,
     appearance, navigation, startup, privacy/lock, and playback defaults.
   - **Library** ([Organize.html](Organize.html), [Fetch.html](Fetch.html), [Import.html](Import.html),
     [Optimizer.html](Optimizer.html)): always starts with an explicit **Library scope bar** showing
     the active library name (even when only one library exists).
   - **Device** ([Nodes.html](Nodes.html), right column of [Optimizer.html](Optimizer.html)): remote
     connections, local hardware encoders, idle/plugged-in schedule, CPU threads, and free-space guard.
   - **Library × Device** ([Sync.html](Sync.html) ↔ [Nodes.html](Nodes.html), [Library.html](Library.html)):
     choose which devices sync each library (and inspect the same matrix from each device's side).
2. **Symmetric peer sync replaces one-way backup ([Sync.html](Sync.html)):**
   - Renamed sidebar entry from `Backup` to `Sync` (removed obsolete `Backup.html`).
   - Within a synced library, selected PCs stay identical: video files (add, update, move/rename,
     delete), organization rules and paths, full info & covers, and user data.
   - Each library × computer pair selects `Off | Stream | Sync` (phones use a single switch: info &
     history sync, videos stream or download on demand).
   - Remote deletions default to moving into recovery (7 / 14 / 30 days); disconnected drives never
     trigger deletions.
   - Includes a clean **No devices** empty state with a direct **Connect a device** button, and a
     library-scoped **Export & import library snapshot** section with a standard switch and optional
     password.
3. **Calm, user-centered wording everywhere:**
   - Removed all developer-spec/architecture banners and jargon (no "Backup is not mirroring",
     "tombstones", "op-log", "idempotent", "Dry Run", "metadata-only — within each source's terms",
     "strictly separate from live playback transcoding", "never alters original files", "FileID",
     "SQLite", "AES-256-GCM", "amane", etc.).
   - `Peach` appears **only** in the dedicated [Import.html](Import.html) flow (and the single
     optional import row in [SetupMore.html](SetupMore.html)) — never in [Fetch.html](Fetch.html)
     or [WorkDetail.html](WorkDetail.html).
   - Works without a catalog code display their title/filename — never a hardcoded `LOCAL`.
4. **Simplified `Peach Data` import ([Import.html](Import.html)):**
   - Picks the single **`Peach Data` folder** (not `database/ledger.db`), automatically discovering
     the database, covers, thumbnails, performer photos, and categories.
   - Clearly states it **only imports items matching videos already in the target library** (never
     creating offline ghost entries).
   - Non-wrapping code column (`min-width: 132px`) and fully localized status pills.
5. **Live scan progress & refresh ([Library.html](Library.html), [Tasks.html](Tasks.html)):**
   - Inline progress strip in Library (plus first-scan empty state that never says "no items match")
     and matching entry in Tasks with count, percentage, and Cancel.
6. **Universal player icons ([Player.html](Player.html), [Mobile.html](Mobile.html)):**
   - Icon-only transport controls (`↺10`, play/pause, `↻10`, volume, subtitles, settings, rotate,
     fullscreen, pop-out, PiP, external player) with tooltips, plus one compact source/quality menu.
7. **Redesigned status-bar / tray icon ([Tray.html](Tray.html)):**
   - Replaces the un-antialiased 16×16 circle with a symmetrical monochrome peach silhouette with a
     separated leaf, exported as an antialiased Retina template icon on macOS and crisp high-DPI icon
     on Windows/Linux.
8. **First-run language switcher & 3D computer modeling ([SetupWelcome.html](SetupWelcome.html), [SetupMore.html](SetupMore.html)):**
   - Resolves the active locale when `Language` is empty (Follow system) and highlights the matching
     segment; clicking any segment updates both the catalog and active highlight immediately.
   - Left tour illustration matches **Kyokai / EasyTier MyGo / Nextcloud MyGo**'s exact `boxModel`
     axonometric projection (`viewX=[0.906,-0.423]`, `viewY=[-0.211,-0.453]`, rounded Mac mini on
     macOS, rounded Windows Dev Kit on Windows, directional front-left lighting gradient,
     affine-projected OS logo, green LED, `3/7` dashed flow lines, and `5 s` gentle bob; in Go Phase
     2 we will reuse `Kyokai`'s `tourart.go` projection directly).
9. **Higher dark-mode contrast & softer layering ([momo.css](momo.css)):**
   - Replaced harsh heavy borders with subtle hairline borders and inset grouped lists.
   - Upgraded dark-mode accent text to `#93C5FD` (blue) and `#FBCFE0` (peach) for WCAG AA legibility.
   - Replaced boxy `"Enabled" / "Disabled"` buttons with real toggle switches (`.switch`).

## Tokens

| Token | Light | Dark |
|---|---|---|
| Window material | `#F3F3F5` (macOS `#ECECEF`) | `#111113` (macOS `#1B1B1F`) |
| Pane | `#FFFFFF` | `#18181B` |
| Surface (cards, inset lists) | `#F7F7F8` | `#202024` |
| Surface 2 (segmented track, table head) | `#EFEFF2` | `#2A2A30` |
| Border / hairline | `rgba(24,24,27,0.11)` / `0.075` | `rgba(255,255,255,0.095)` / `0.065` |
| Text / muted | `#18181B` / `#52525B` | `#FAFAFA` / `#A1A1AA` |
| Accent — System (fill / text) | `#2563EB` / `#1D4ED8` | `#3B82F6` / `#93C5FD` |
| Accent — Momo Peach (fill / text) | `#E2466D` / `#B8264F` | `#F0627E` / `#FBCFE0` |
| Success (dot / text) | `#16A34A` / `#15803D` | `#22C55E` / `#6EE7A0` |
| Warning (dot / text) | `#D97706` / `#B45309` | `#F59E0B` / `#FCD34D` |
| Danger (dot / text) | `#DC2626` / `#B91C1C` | `#EF4444` / `#FCA5A5` |

## Confirmed product decisions

1. **Accent color:** follows the desktop accent by default, with **Momo Peach** selectable in Settings.
2. **Sidebar structure:** keep all 6 `Manage` entries directly visible (`Review`, `Organize`,
   `Sources`, `Import`, `Sync`, `AV1 Optimize`).
3. **Player window:** opens in the main window by default, can pop out into its own window anytime,
   and has a default-behavior setting in Settings › General.
4. **Symmetric peer sync (2026-12-17):** `Sync` replaces one-way non-mirroring backup; selected PCs
   per library mirror files (including moves/renames and deletions, with optional recovery retention),
   organization rules, full metadata/covers, and user data. Sync identifies files by logical identity
   and content hash (`SHA-256`), never by relative path alone — so organizing on one node triggers a
   0-byte local rename/move on the peer (never ping-ponging or reciprocal downloads), and pre-existing
   duplicate copies indexed independently on two computers match by content fingerprint on initial
   sync without re-transferring over the network.
