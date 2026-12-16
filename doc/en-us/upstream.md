# Upstream and reference projects

What Momo MyGo takes from each reference project, and what has been verified. The development
plan asks for every item below to be checked before the work that depends on it; until then the
plan's statements about them are assumptions.

## Reference projects

| Project | Role | Verified |
|---|---|---|
| Peach (`peach-mitao/peach`) | Metadata sources, scanning, Fetch, NFO, organizing, tasks, data formats | not yet; the reference commit is not chosen |
| Jellyfin (`jellyfin/jellyfin`) | Read-only import of media, favorites, watch history, progress, metadata | not yet |
| Kyokai (`YuanZhe-99/Kyokai`) | MyGo interface, platform engineering, tray, updates, permissions, mobile, networking | design language read for `design/` (2026-12-16) |
| MyAnime (`YuanZhe-99/MyAnime`) | Multi-source matching, metadata merge, index, incremental scan, templates, progress | adaptive layout rules read (2026-12-16) |
| MyVideoComp (`YuanZhe-99/MyVideoComp`) | Transcoding, encoder detection, parameters, scheduling | not yet |

## MyGo

Latest tag at the last check: v1.0.0-beta.13 (2026-12-16), the version Kyokai uses. Video
rendering inside a MyGo window (libmpv or texture output), hardware decoding, fullscreen and
picture-in-picture on each platform are to be verified before the player workflow.

## Interface family

`design/` follows the shell Kyokai, EasyTier MyGo and Nextcloud MyGo share: no system title bar,
navigation on the window's material (sidebar, rail or top tabs), panes floating 8 points from the
edges whose 44-point header is the title bar, Settings as a sheet over the window, MyGo's zinc
neutrals and the desktop's accent color, Lucide line icons.
