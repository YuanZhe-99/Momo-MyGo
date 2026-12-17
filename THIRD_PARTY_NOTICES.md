# Third-party notices

Momo MyGo is licensed under AGPL-3.0-only. It uses the following third-party software. Details and
obligations: [doc/en-us/third-party.md](doc/en-us/third-party.md).

| Component | License | Use |
|---|---|---|
| [MyGo](https://github.com/egoist/mygo) | MIT | Application framework, UI, i18n, and build tool (`go tool mygo`) |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) v1.64.0 | BSD-3-Clause | Pure-Go SQLite + FTS5 storage (`CGO_ENABLED=0`) |
| [Lucide](https://lucide.dev) icons | ISC | Line icons drawn in `design/` and `internal/gui` |
| [AndroidX Media3](https://developer.android.com/media/media3) 1.5.1 | Apache-2.0 | Android ExoPlayer video playback and track selection (`internal/androidhost`) |
| [AndroidX Window](https://developer.android.com/jetpack/androidx/releases/window) 1.4.0 | Apache-2.0 | Android foldable hinge posture detection (`internal/androidhost`) |
| [zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded) 4.3.0 | Apache-2.0 | Android camera QR-code pairing without Google Play Services |
| [ZXing Core](https://github.com/zxing/zxing) 3.5.3 | Apache-2.0 | QR-code decoding engine |

Optional external tools (`ffmpeg` and `ffprobe`) are discovered from the user's `PATH` at runtime
for optional container enrichment, live playback transcoding, and permanent AV1 optimization; Momo
MyGo does not bundle FFmpeg binaries.
