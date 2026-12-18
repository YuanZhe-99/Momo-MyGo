# Local Media Library and Playback

Momo MyGo indexes local disks and mounted NAS directories in place without moving, renaming, or
overwriting source files unless the user explicitly runs an organize plan.

## Two-pass incremental scanning and root guards

`internal/scanner` (`ScanLibraryWithOptions`; legacy `ScanLibrary` remains compatible with
`ComputeFullHash: true`) walks each registered root directory, commits changes in `media.db` first,
and then updates availability in `catalog.db`:

- **Two-pass progress & Task Center (`#4`, `#7`):** Runs four phases (`discover`, `scan`,
  `reconcile`, `done`) with a `dirHasSidecar` hint that skips redundant `os.Stat` calls in
  video-only directories, throttled `ScanProgress` callbacks (default `250 ms`), immediate
  `ctx.Err()` cancellation checks, and optional fast-hash-first initial scanning
  (`ComputeFullHash: false`). `core.Node` wraps scans in a cancellable `scan` `TaskRecord` with
  per-library deduplication and throttled UI refreshes.
- **Root health, empty-mount & mass-delete guard (`#21`):** Before walking a root, the scanner calls
  `safefs.CheckRootHealth` (O(1) `os.Stat`, `ReadDir(16)`, `.momo-root-id` marker verification, and
  empty-mount check ignoring OS junk such as `.DS_Store`, `Thumbs.db`, `desktop.ini`,
  `$RECYCLE.BIN`, `System Volume Information`). Healthy writable roots get an `.momo-root-id` marker
  via `safefs.EnsureRootMarker` (skipped cleanly on read-only mounts). Unhealthy roots emit **zero**
  tombstones and invoke `OnRootGuard`. After walking and relinking (with 0 skipped subdir errors),
  `safefs.ShouldTripMassDeleteGuard` trips `mass_delete_guard` when
  `(prior >= 10 && vanished*2 >= prior) || (prior >= 3 && vanished == prior)`, again emitting zero
  tombstones.
- **Error isolation & `missing_streak >= 2`:** Per-file `FastHash`/`Analyze` and `WalkDir` errors
  are collected (capped at 200 redacted `ScanError` entries) without aborting the scan; errored
  paths and subtrees never increment `missing_streak` or flip `available = 0`. A missing file on a
  healthy root emits a `sync_file_tombstone` only after `missing_streak >= 2` consecutive absences;
  reappearing resets `missing_streak`, clears the tombstone, and bumps `content_rev`.
- **NFC/case reconciliation, relinking & matching:** Matches root and relative paths using NFC plus
  case-folding (probing root case sensitivity and `os.SameFile`). Unchanged fast-path entries repair
  missing/stale `catalog.db` rows without sequence churn. Relinking uses `probe.FastHash` (`fh1:`
  64 KiB head/tail + little-endian size, verified with full SHA-256 when a candidate is already
  hashed). Recognizes extended video extensions (`.flv`, `.rmvb`, `.vob`, `.mpg`, `.mpeg`, `.3gp`,
  `.iso`), falls back to the parent folder name for code parsing (stopping at `cleanRoot`), caps
  `cacheAsset` at 20 MiB, merges missing `CutProfile` and `ReleaseTraits` hints from the immediate
  parent folder (labeling `uncensored` + `UncensoredLeak` editions as `Uncensored Leak`), sets
  `LibraryID` on `edition_unknown` review items, performs an O(1) fast-path check on unchanged
  files (as well as immediately after relinking a renamed file) so uncoded works without a `"code"`
  lock automatically re-identify via `Store.ReassignWorkIdentity` (preserving metadata, covers,
  locks, user data, `FileID`, and `EditionID`, even when a companion NFO without a conflicting code
  exists or the work is already `reviewed`), unifies alternate
  encodes via `CutKindForProfile` and `SameReencode`
  (keeping multi-part `PartNumber` slots and `-UC`/`-DC`/`-VR`/distinct durations separate), and
  preserves AV1 lineage across metadata/mtime rescans (clearing it on external in-place byte
  replacement).

## Container probing, sidecar NFO, organize, and watcher

- **`internal/probe`:** Parses ISO BMFF (`mp4`/`mov`/`m4v`, bounded to 4,096 boxes and context
  timeout) and Matroska/WebM (`mkv`/`webm`) headers in pure Go (`CGO_ENABLED=0`), computes
  `FastHash` and streaming SHA-256, and optionally enriches specs with `ffprobe` under
  `DefaultFFprobeTimeout` (`10 s`, `WaitDelay = 2 s`, `-analyzeduration 5000000 -probesize 5000000`).
- **`internal/nfo`:** Parses Kodi, Jellyfin, and Peach-compatible `<movie>` XML sidecars (UTF-8
  BOM, nested/flat `<set>`, deduplicated `<genre>` + `<tag>`, deterministic multi-ID resolution:
  explicit `<num>`, then a single unambiguous `<uniqueid default="true">`, else `""` while still
  recording `ConflictingCodes`), and discovers companion posters (including `.webp`) inside the
  library root.
- **`internal/organize` multi-part & safety (`#19`, `#24`):** Reuses `identity.ParseCode` and
  `FormatPartTag` (`cd1`, `cd2`, …), sorts deterministically by `(sync_file_id, rel_path,
  root_path, file_id)`, keeps files in their own root, and disambiguates same-`MediaID` collisions
  (contiguous `-A`/`-B` sibling set, else distinct `Edition`/`Resolution`/`VideoCodec`, else
  `-cd1`/`-cd2`) while marking `skipped_conflict` for unrelated/untracked files or duplicate unnamed
  drops onto an already-organized `noop` file. When a path template includes `{Code}` and a work
  has an empty catalog code, `PlanLibrary` marks it `skipped_conflict` with `ReasonMissingCode` so
  the original filename is never renamed away or truncated before the code is known. Binds per-part sidecars (including language-tagged
  `.zh.srt`) strictly to their own part, supports case-only renames via two-hop
  `safefs.LinkOrMoveNoOverwrite`, replaces the `"LOCAL"` fallback with sanitized `Title`/stem/
  `"Untitled"`, honors `MoveSidecars` and `SanitizeFilenames`, and bumps `path_rev` + `sync_seq`
  (`SaveTemplate` bumps `organize_template_rev` via Lamport clock).
- **`internal/watcher`:** Releases `w.mu` before filesystem walks and `onReady` callbacks (using
  generation counters to stay race-free), aborts promptly on `ctx.Err()`, exposes `RecordKnown` and
  `Forget` to suppress sync/organize feedback loops, skips `.`/`@`/`$RECYCLE.BIN`/
  `System Volume Information`, includes `.wmv`, checks `safefs.CheckRootHealth` before reporting
  vanishing files (skipping errored subtrees), and triggers `onReady` on healthy roots after
  `quietPolls` consecutive absences.

## Entities, search, and playback

- `media.db` indexes works, studios, series, performers, and tags in `works_fts` and tracks
  `entity_aliases`. Duplicate entities merge safely in **Explore**, retaining merged names as
  aliases.
- The built-in player uses MyGo's native `ui/video` backend (Media Foundation on Windows,
  AVFoundation on macOS, GStreamer on Linux) in either the main pane or a popped-out window, with a
  compact icon-only HUD, unified source/quality/edition popover, keyboard shortcuts, external player
  launch (`mygo.Shell.OpenPath`), and coalesced per-edition progress resume/completion.

## Multi-source routing, remote Direct Play, and live streaming

- **`internal/resolver`:** Ranks local and online authorized remote sources by `PolicyBestOverall`,
  `PolicyFastestStart`, or `PolicyHighestQuality` (excluding offline peers and peers lacking
  `can_play = 1`), preferring higher-priority `Candidate.FileRole` on ties. `ResolveFailoverWithCaps`
  (and `NativeMKVClientCaps` for native Matroska players) resumes at the current timestamp only when
  the fallback matches the same `EditionID` or passes `identity.SameTimeline`.
- **`GET /peer/v1/files/{fileID}/stream`:** Serves root-bounded, symlink-safe HTTP `200`/`206` Range
  streams over mutual TLS 1.3 strictly by `FileID` (never accepting remote paths).
- **`internal/streaming`:** Issues ephemeral 128-bit loopback tickets (`GET /stream/{ticketID}`) for
  remote mTLS Direct Play Range proxying, lossless FFmpeg remux (`direct_stream`), and temporary
  on-demand FFmpeg live transcoding (`live_transcode`) — never modifying originals. Tracks per-peer
  active stream contexts so `RevokePeer` cancels in-flight streams immediately, and sets
  `http.Client.Timeout = 0` with `TLSHandshakeTimeout` and `ResponseHeaderTimeout` so long streams
  are never aborted mid-body.
