# Third-party code and dependencies

Momo MyGo is licensed under AGPL-3.0-only, matching Kyokai, whose platform and interface patterns
it follows. Every component is recorded here, with its license and obligations, in the change that
adds it; `THIRD_PARTY_NOTICES.md` lists the same components for packages.

## In use

| Component | License | Use | Obligations |
|---|---|---|---|
| MyGo (`v1.0.0-beta.13`) | MIT | Application framework, native UI, i18n, and build tool | Keep the copyright and license notice |
| `modernc.org/sqlite` (`v1.64.0`) | BSD-3-Clause | Pure-Go SQLite + FTS5 storage (`CGO_ENABLED=0`) | Retain notices, terms, and disclaimer; avoid endorsement |
| Lucide icons | ISC | Line icons in `design/` and `internal/gui` | Keep the copyright and license notice |

## Reference and future workflow boundaries

| Project | What may be reused | License |
|---|---|---|
| Kyokai | Go/MyGo shell patterns, tray, updates, permissions, mobile adaptation | AGPL-3.0-only (same author); Rust `kyokai-core` and privileged helper excluded |
| MyAnime | Dart behavior reference only | GPL v3 license text |
| MyVidComp (plan label: `MyVideoComp`) | Behavior reference only (clean-room Go implementation; no Rust source copied) | Archived README states GPL for bundled packages; no standalone LICENSE file |
| Peach | Source and format reference only | AGPL-3.0-or-later |
| amane | Manufacturer routing reference only | GPL v3 license text |
| Jellyfin | API reference only | GPL v2 license text |
| FFmpeg, encoders, VMAF | Media analysis, transcoding, quality measurement (Workflows 02, 07, 09) | Depends on the build chosen |
