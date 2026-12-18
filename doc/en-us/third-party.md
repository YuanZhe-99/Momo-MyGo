# Third-party code and dependencies

Momo MyGo is licensed under AGPL-3.0-only, matching Kyokai, whose platform and interface patterns
it follows. Every component is recorded here, with its license and obligations, in the change that
adds it; `THIRD_PARTY_NOTICES.md` lists the same components for packages.

## In use

| Component | License | Use | Obligations |
|---|---|---|---|
| MyGo (`v1.0.0-beta.14`) | MIT | Application framework, native UI, i18n, and build tool | Keep the copyright and license notice |
| `modernc.org/sqlite` (`v1.64.0`) | BSD-3-Clause | Pure-Go SQLite + FTS5 storage (`CGO_ENABLED=0`) | Retain notices, terms, and disclaimer; avoid endorsement |
| `golang.org/x/image` (`v0.46.0`, direct dependency) | BSD-3-Clause | WebP image decoding (`golang.org/x/image/webp`) in `internal/gui/app.go` | Retain copyright notice, conditions, and disclaimer |
| Lucide icons (incl. `smartphone` / `icArtPhone`) | ISC | Line icons in `design/` and `internal/gui` (incl. `internal/gui/tourart.go`) | Keep the copyright and license notice |
| Kyokai & Nextcloud MyGo setup tour helpers | AGPL-3.0-only | 3D computer model & helpers (`boxModel`, `computerModel`, `projectedBox`, `affineParts`, `scaleColor`, `poly`, `draw`, `flow`, `peer`, `chip`, `bob`) ported from Kyokai (`internal/gui/tourart.go`) and Nextcloud MyGo (`internal/gui/setupart.go`) into `internal/gui/tourart.go` (same author) | Retain license and notices under AGPL-3.0-only |
| Simple Icons — Apple mark (`icons/apple.svg`) | CC0 1.0 | `appleLogo` in `internal/gui/tourart.go` | Trademark of Apple; nominative use only (not part of AGPL-3.0 source; remove on owner request) |
| Simple Icons — Linux Tux mark (`icons/linux.svg`, `16.36.0`) | CC0 1.0 | `linuxLogo` in `internal/gui/tourart.go` | Trademark of Linus Torvalds; nominative use only (not part of AGPL-3.0 source; remove on owner request) |
| Wikimedia Commons — Windows 4-pane logo (`Windows logo - 2021.svg`) | Public domain | `windowsLogo` in `internal/gui/tourart.go` (simple-geometry logo) | Trademark of Microsoft; nominative use only |
| `androidx.media3` (`1.5.1`) | Apache-2.0 | Android Media3 / ExoPlayer native video playback and track selection (`internal/androidhost`) | Retain license, copyright, and NOTICE |
| `androidx.window` (`1.4.0`) | Apache-2.0 | Android foldable hinge posture detection (`internal/androidhost`) | Retain license, copyright, and NOTICE |
| `com.journeyapps:zxing-android-embedded` (`4.3.0`) | Apache-2.0 | Android camera QR-code pairing activity with zero Google Play Services dependency | Retain license, copyright, and NOTICE |
| `com.google.zxing:core` (`3.5.3`) | Apache-2.0 | QR-code decoding engine used by `zxing-android-embedded` | Retain license, copyright, and NOTICE |

Note: `artPeachMark` in `internal/gui/tourart.go` (and the matching app/tray assets) uses the
project-owned twin-leaf curved-crease peach mark from `design/frame.js`.

## Reference and future workflow boundaries

| Project | What may be reused | License |
|---|---|---|
| Kyokai | Go/MyGo shell patterns, tray, updates, permissions, mobile adaptation, setup tour helpers | AGPL-3.0-only (same author); Rust `kyokai-core` and privileged helper excluded |
| Nextcloud MyGo | Go/MyGo shell and setup tour helpers | AGPL-3.0-only (same author) |
| MyAnime | Dart behavior reference only | GPL v3 license text |
| MyVidComp (plan label: `MyVideoComp`) | Behavior reference only (clean-room Go implementation; no Rust source copied) | Archived README states GPL for bundled packages; no standalone LICENSE file |
| Peach | Source and format reference only | AGPL-3.0-or-later |
| amane | Manufacturer routing reference only | GPL v3 license text |
| Jellyfin | API reference only | GPL v2 license text |
| FFmpeg, encoders, VMAF | Media analysis, transcoding, quality measurement (Workflows 02, 07, 09) | Depends on the build chosen |
