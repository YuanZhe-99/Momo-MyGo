# Interface design

The Momo MyGo interface drawn in the design language of **Kyokai**, **EasyTier MyGo** and
**Nextcloud MyGo**, with media-library layout patterns from **MyAnime**. Every screen is a
standalone HTML file sharing [momo.css](momo.css) and [frame.js](frame.js): open
[index.html](index.html) or [Home.html](Home.html) in a browser (`file://` works).

A reviewer bar at the bottom of each page (hidden with `?shot`, not part of the product) switches
the **screen**, **Windows / macOS**, **Light / Dark**, **Sidebar / Rail / Top tabs**, **Blue /
Momo Peach** accent, and **Normal / Privacy blur**. Choices stay in the query string
(`?os=mac&theme=dark&nav=rail&accent=peach&privacy=1`) across every link.

These files are the visual, structural and copy reference for the native MyGo views
(`internal/gui`); they are not production code. All sample codes, titles, studios, people,
machine names and paths are synthetic placeholders — no real covers, titles or personal data
appear anywhere.

## Screens

| Group | Screen | File |
|---|---|---|
| Overview | Index & screen gallery | [index.html](index.html) |
| Core library (v0.1.0) | Home: notices, Continue Watching, Recently Added, library status | [Home.html](Home.html) |
| Core library (v0.1.0) | Global library (Grid view): node scope, facets, source dots, offline state | [Library.html](Library.html) |
| Core library (v0.1.0) | Global library (List view & floating bulk action bar) | [LibraryList.html](LibraryList.html) |
| Core library (v0.1.0) | Work detail: separate Editions, Source Resolver, field locks, provenance | [WorkDetail.html](WorkDetail.html) |
| Core library (v0.1.0) | Explore: Performers, Studios, Series & Tags with aliases and safe merge | [Catalog.html](Catalog.html) |
| Core library (v0.1.0) | Favorites, star ratings, custom lists & Favorites Backup notice | [Favorites.html](Favorites.html) |
| Core library (v0.1.0) | Watch history grouped by day with per-edition progress | [History.html](History.html) |
| Core library (v0.1.0) | Global search / Command palette (`Ctrl+K` / `⌘K`) | [Search.html](Search.html) |
| Playback (v0.1.0) | Built-in player with Direct Play / Direct Stream / Live Transcode switcher | [Player.html](Player.html) |
| Metadata & organizing | Review queue: side-by-side candidate comparison & locked-field shield | [Review.html](Review.html) |
| Metadata & organizing | Fetch & sources: library policy & full Peach compatibility matrix (`PLAN.md` §6.1) | [Fetch.html](Fetch.html) |
| Metadata & organizing | Organizer: path template tokens, Dry Run tree, conflict protection & undo log | [Organize.html](Organize.html) |
| Migration (v0.1.0) | Unified Peach & Jellyfin read-only migration wizard (path map, fields, conflicts) | [Import.html](Import.html) |
| Multi-node (v0.1.0) | Nodes: remote access switch, peer index freshness, per-library 6-action permissions | [Nodes.html](Nodes.html) |
| Multi-node (v0.1.0) | Pair a node dialog: QR code, 6-digit one-time code, LAN & EasyTier/Tailscale | [NodesPair.html](NodesPair.html) |
| Backup & AV1 (v0.1.0) | Backup & sync: 5 per-library modes, non-mirroring safety, quotas & restore drill | [Backup.html](Backup.html) |
| Backup & AV1 (v0.1.0) | AV1 optimizer: per-library policy, encoders, 5-stage VMAF pipeline, recovery area | [Optimizer.html](Optimizer.html) |
| Tasks (v0.1.0) | Unified task center: Scan, Fetch, Organize, Import, Sync, Backup, AV1 & redacted logs | [Tasks.html](Tasks.html) |
| Settings & system | Settings · General (sheet overlay: language, look, nav, tray, playback) | [Settings.html](Settings.html) |
| Settings & system | Settings · Privacy, security, zero telemetry, updates & Diagnostics | [SettingsPrivacy.html](SettingsPrivacy.html) |
| Settings & system | App lock screen (blurred window, PIN & Windows Hello / Touch ID) | [AppLock.html](AppLock.html) |
| First run | Setup 1: local-first library picker & Index-only vs Organizing mode | [SetupWelcome.html](SetupWelcome.html) |
| First run | Setup 2: optional Peach/Jellyfin import, Fetch setup & PC pairing | [SetupMore.html](SetupMore.html) |
| System presence | Desktop tray flyout (Windows 11) & menu bar popover (macOS) | [Tray.html](Tray.html) |
| Mobile (v0.1.0) | Android client (Material 3 Expressive): 4 phone views + unfolded foldable 2-pane | [Mobile.html](Mobile.html) |

## What the family shares

Inherited from **Kyokai** and **Nextcloud MyGo** (`doc/en-us/upstream.md`):

- **No system title bar.** Navigation sits directly on the window material (Mica on Windows 11,
  sidebar material on macOS); beside it floats one **pane** 8 points from the edges. The pane's
  44-point **header** is the title bar.
- **Three navigation layouts.** Full **Sidebar** (248 points), collapsed **Rail** (56 points on
  Windows, 82 on macOS), and **Top tabs** (switchable in Settings › General › Navigation layout).
- **Settings as a sheet.** 64 points from the window sides, 48 from top, 32 from bottom; search and
  sections on the left, single-column content (`max-width: 720px`) on the right.
- **Form dialogs** (`NodesPair.html`) close only via ×, Cancel or Escape, never an accidental
  outside click.
- **First run** (`SetupWelcome.html`, `SetupMore.html`) uses the tour shell: drawn isometric
  illustration on the window material beside a step pane with step dots.

## Momo MyGo design rules

1. **Work, edition and file stay visibly distinct.** [WorkDetail.html](WorkDetail.html) and
   [History.html](History.html) switch editions explicitly; progress belongs to an edition, never
   inherited across different cuts.
2. **Never show stale or offline media as playable.** Offline peers and disconnected external drives
   stay browsable from the lightweight index (`catalog.db`) with desaturated posters, hollow status
   dots and disabled play actions.
3. **Human-centered wording.** Main views never expose MediaIDs, FileIDs, NodeIDs, content hashes,
   revisions, cursors, raw provider error codes or internal database paths. Technical inspection
   lives behind Settings › Diagnostics or a collapsed details row.
4. **Privacy is one click away.** Every main screen provides a Privacy blur toggle in the sidebar
   footer (`?privacy=1` in the drafts) that blurs covers and titles immediately, paired with App
   Lock ([AppLock.html](AppLock.html)) and redacted notifications/logs ([Tasks.html](Tasks.html)).
5. **Safety before irreversible actions.** Organizing defaults to Index-only and previews every
   change via Dry Run without overwriting same-named files ([Organize.html](Organize.html)); Backup
   never mirrors deletions ([Backup.html](Backup.html)); AV1 optimization is off by default, runs
   5 verified stages and keeps replaced originals in a recovery area ([Optimizer.html](Optimizer.html));
   live playback transcoding explicitly notes it never touches original files ([Player.html](Player.html)).
6. **Adaptive mobile split.** [Mobile.html](Mobile.html) follows Material 3 Expressive on phones
   and switches to a navigation rail + two-pane split on unfolded foldables and tablets once
   `width >= 600 dp`, `height >= 480 dp` and `width / height >= 0.82` (matching MyAnime).

## Windows, macOS and Android

| | Windows 11 | macOS | Android (v0.1.0) |
|---|---|---|---|
| Window / surface | Mica, 4 pt pane corners | Sidebar material (`TitleBarHiddenInset`), 14 pt pane corners | Material 3 Expressive surface roles |
| Window controls | Drawn in top-right pane header (light overlay above sheets) | System traffic lights; sidebar top row & rail clear them | System status & gesture bars |
| Navigation | Sidebar / Rail / Top tabs | Sidebar / Rail / Top tabs | Floating M3 Expressive dock (phone) / Rail + 2-pane split (foldable & tablet) |
| Background | System tray icon & flyout | Menu bar icon & popover; optional Hide Dock icon | Client connects to PC nodes on demand |
| Wording | This PC, File Explorer, Windows Hello, Credential Manager, `Ctrl+K` | This Mac, Finder, Touch ID, Keychain, `⌘K` | Biometric lock, Android Keystore |

## Tokens

MyGo zinc neutrals for light and dark themes, paired with the desktop accent color (MyGo blue by
default) and an optional **Momo Peach** accent (`?accent=peach` in the reviewer bar).

| Token | Light | Dark |
|---|---|---|
| Window material | `#F4F4F5` (macOS `#ECECEE`) | `#111113` (macOS `#1C1C1F`) |
| Pane | `#FFFFFF` | `#18181B` |
| Surface (cards, tiles, inputs) | `#F4F4F5` | `#27272A` |
| Border | `#E4E4E7` | `#3F3F46` |
| Text / muted | `#18181B` / `#52525B` | `#FAFAFA` / `#A1A1AA` |
| Accent — Desktop (fill / text) | `#2563EB` / `#1D4ED8` | `#3B82F6` / `#60A5FA` |
| Accent — Momo Peach (fill / text) | `#E2466D` / `#B8264F` | `#F0627E` / `#F79AB0` |
| Brand mark gradient | `#FFB38A` → `#F0627E` | `#FFB38A` → `#F0627E` |
| Success (dot / text) | `#16A34A` / `#15803D` | `#22C55E` / `#4ADE80` |
| Warning / Needs you (dot / text) | `#D97706` / `#B45309` | `#F59E0B` / `#FBBF24` |
| Danger (dot / text) | `#DC2626` / `#B91C1C` | `#EF4444` / `#F87171` |
| Android M3 surface / primary | `#FCF8F8` / `#A2385A` | `#161213` / `#FFB0C5` |

Icons are Lucide line icons (ISC). Type scale: body 14, small 12 (floor), section headings 16,
page titles 22–30; live numbers use `tabular-nums`.

## Decisions (2026-12-16)

1. **Accent color:** follows the desktop accent color by default (MyGo blue when none is set), with
   **Momo Peach** offered as an option in Settings › General › Accent color.
2. **Sidebar structure:** keep the 6 `Manage` entries (`Review`, `Organize`, `Sources`, `Import`,
   `Backup`, `AV1 Optimize`) directly in the sidebar alongside primary destinations and `Nodes`.
3. **Player window:** opens inside the main pane by default, with a button to pop out into a
   detached window of its own (and a default preference in Settings › General › Playback defaults).
