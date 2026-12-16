# Third-party code and dependencies

Momo MyGo is licensed under AGPL-3.0-only, matching Kyokai, whose platform and interface code it
plans to reuse. Every component is recorded here, with its license and obligations, in the change
that adds it; `THIRD_PARTY_NOTICES.md` lists the same components for packages.

## In use

| Component | License | Use | Obligations |
|---|---|---|---|
| MyGo | MIT | Application framework and build tool | Keep the copyright and license notice |
| Lucide icons | ISC | Icons in `design/` | Keep the copyright and license notice |

## To verify before reuse

| Project | What may be reused | License |
|---|---|---|
| Kyokai | Platform engineering, tray, updates, permissions, mobile adaptation, networking | AGPL-3.0-only (same author) |
| MyAnime | Matching, metadata merge, incremental scan, templates, progress | not checked yet |
| MyVideoComp | Encoder detection, parameters, scheduling | not checked yet |
| Peach | Reference only (sources, data formats); no Python code is reused | not checked yet |
| Jellyfin | Reference only; its API is read for imports | not checked yet |
| FFmpeg, encoders, VMAF | Media analysis, transcoding, quality measurement | depends on the build chosen |
