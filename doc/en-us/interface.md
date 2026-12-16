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
- **Player placement:** opens inside the main pane by default, with a button to pop out into a
  separate window and a default setting in Settings › General.
- **Privacy and copy:** one-click Privacy blur immediately masks titles and posters; main views
  never display raw `MediaID`, `FileID`, `NodeID`, hashes, or internal database paths (technical
  inspection lives under Settings › Privacy and Diagnostics).

## Localization

All user-facing copy lives in ARB-formatted catalogs under `locales/` (`en`, `zh-Hans`, `zh-Hant`,
`ja`). `go tool mygo generate` writes `locales/catalog_gen.go` and
`go tool mygo i18n check -generated` enforces complete parity across all four languages.
