# Local Media Library and Playback

Momo MyGo indexes local disks and mounted NAS directories in place without moving, renaming, or
overwriting source files.

## Incremental scanning and offline volumes

`internal/scanner` walks each registered root directory of a library and commits changes in
`media.db` first, then updates availability in `catalog.db`:

- **Fast incremental check:** Files whose size and modification timestamp (`mtime_ns`) are
  unchanged and whose companion `.nfo` is not newer are skipped without rehashing.
- **Moved-file relinking:** When a previously indexed file moves within a library root, its
  streaming SHA-256 `ContentHash` and byte size match the existing record, preserving `FileID`,
  `EditionID`, and per-edition playback progress in `userdata.db`.
- **Same-code multi-edition splitting:** Files sharing a canonical catalog code whose durations
  diverge beyond the timeline tolerance (`identity.SameTimeline`) receive separate `Edition`
  records so playback progress never bleeds across cuts.
- **Offline drive and NAS retention:** When an entire root folder is unmounted or unreachable,
  existing works remain browsable and are marked offline (`available = 0`) instead of being
  deleted. Reconnecting the root restores availability on the next scan.

## Container probing and sidecar NFO

- `internal/probe` parses ISO BMFF (`mp4`/`mov`/`m4v`) and Matroska/WebM (`mkv`/`webm`) headers
  in pure Go (`CGO_ENABLED=0`) to extract duration, dimensions, and codecs, computes streaming
  SHA-256 hashes, and optionally enriches specs with `ffprobe` when installed.
- `internal/nfo` parses Kodi, Jellyfin, and Peach-compatible `<movie>` XML sidecars (including
  UTF-8 BOM, nested `<set><name>` and flat `<set>`, deduplicated `<genre>` + `<tag>`, and
  conflicting code detection) and discovers companion poster images strictly inside the library
  root, caching covers in `assets/`.
- Exporting an NFO writes atomically via a temporary file and refuses to overwrite an existing
  sidecar unless the user explicitly confirms overwrite (`overwrite = true`).

## Entities, search, and playback

- `media.db` migration `2` indexes works, studios, series, performers, and tags in `works_fts`
  and tracks `entity_aliases`. Duplicate performers, studios, series, or tags can be merged safely
  in **Explore**, retaining merged names as aliases and re-indexing affected works.
- The local HTTP API exposes `POST /api/v1/scan`, `POST /api/v1/libraries/{libraryID}/scan`,
  `GET /api/v1/entities`, `POST /api/v1/entities/merge`, `PATCH /api/v1/works/{mediaID}`,
  `POST /api/v1/works/{mediaID}/nfo`, `GET /api/v1/assets/{name}`, and facet filters on
  `GET /api/v1/catalog`.
- The built-in player uses MyGo's native `ui/video` backend (Media Foundation on Windows,
  AVFoundation on macOS, GStreamer on Linux) in either the main pane or a popped-out window, with
  play/pause, ±10s seek, playback speed (`0.75×`–`2.0×`), mute, Picture-in-Picture, fullscreen,
  external player launch (`mygo.Shell.OpenPath`), and per-edition progress resume/completion.
  Offline editions disable Play and show an **Offline** badge.

## Multi-source routing, remote Direct Play, and live streaming

- `internal/resolver` ranks local and online authorized remote sources by `PolicyBestOverall`,
  `PolicyFastestStart`, or `PolicyHighestQuality`, excluding offline peers and peers lacking
  `can_play = 1`.
- `GET /peer/v1/files/{fileID}/stream` serves root-bounded, symlink-safe HTTP `200`/`206` Range
  streams over mutual TLS 1.3 strictly by `FileID` (never accepting remote paths).
- `internal/streaming` issues ephemeral 128-bit loopback stream tickets (`GET /stream/{ticketID}`)
  for remote mTLS Direct Play Range proxying, lossless FFmpeg remux (`direct_stream`), and
  temporary on-demand FFmpeg live transcoding (`live_transcode`) — never modifying original files.
- `ResolveFailover` automatically resumes at the current timestamp only when the fallback source
  belongs to the same edition or passes `identity.SameTimeline`.

