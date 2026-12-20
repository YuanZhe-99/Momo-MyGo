# Local Media Library and Playback

Local and remote live streams share `peer.ServeLiveStream`. A failed response write cancels the encoder and closes its output pipe before waiting for it to exit. Live playback never replaces an original.

Momo MyGo indexes local disks and mounted NAS directories in place without moving, renaming, or
overwriting source files unless the user explicitly runs an organize plan.

## Two-pass incremental scanning and root guards

`MyGo-MediaCore/scanner` (`ScanLibraryWithOptions`; legacy `ScanLibrary` remains compatible with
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
- **Missing-file vs. library-offline distinction & explicit cleanup:** `Store.ListUnavailableMediaFiles`
  and `Node.OfflineFilesSummary` separate unavailable non-`offline_cache` files into `missing`
  (file absent on an online `library_roots.available = 1` folder), `library_offline` (folder marked
  offline/unmounted, never pruned), and `peer_offline` (remote peer offline), surfaced via
  `CatalogSummary.OfflineReason`, `WorkDetail.FileStatuses`, `Node.ListMissingWorksPage`, and local
  API routes `GET /api/v1/libraries/offline-summary` and `POST /api/v1/libraries/prune-missing`.
  `Node.PruneMissingFiles` runs per-library under `libraryScanLock`, re-checks `library_roots.available`
  plus live `safefs.CheckRootHealth` and `os.Stat` per file (never deleting files on disk; restoring
  `available = 1` if a file reappeared, skipping offline/unhealthy roots), deletes confirmed-absent
  `media_files` rows (marking emptied local `catalog_entries` deleted and soft-deleting emptied
  `editions` while keeping `works` metadata, locks, and `userdata.db`), emits a `sync_file_tombstone`
  for synced files so peers move copies to recovery instead of re-downloading them, and notifies
  subscribers. `WorkFilter.HasFilesOnly` hides pruned fileless works from desktop search/facet
  results. The desktop **Library** view, **Work Detail** source rows, and **Settings → Libraries**
  surface distinct `Missing` / `Library offline` / `Offline` badges and two-step cleanup controls
  (single-row **Remove** for missing files in **Work Detail**).
- **NFC/case reconciliation, relinking & matching:** Matches root and relative paths using NFC plus
  case-folding (probing root case sensitivity and `os.SameFile`). Unchanged fast-path entries repair
  missing/stale `catalog.db` rows without sequence churn. Relinking uses `probe.FastHash` (`fh1:`
  64 KiB head/tail + little-endian size, verified with full SHA-256 when a candidate is already
  hashed). Recognizes extended video extensions (`.flv`, `.rmvb`, `.vob`, `.mpg`, `.mpeg`, `.3gp`,
  `.iso`), falls back to the parent folder name for code parsing (stopping at `cleanRoot`), caps
  `hashOrCacheAsset` at 20 MiB (skipping `<dataDir>/assets/` writes when `lib.SidecarsInLibrary()` is true), merges missing `CutProfile` and `ReleaseTraits` hints from the immediate
  parent folder (labeling `uncensored` + `UncensoredLeak` editions as `Uncensored Leak`), sets
  `LibraryID` on `edition_unknown` review items, performs an O(1) fast-path check on unchanged
  files (as well as immediately after relinking a renamed file) so uncoded works without a `"code"`
  lock automatically re-identify via `Store.ReassignWorkIdentity` (preserving metadata, covers,
  locks, user data, `FileID`, and `EditionID`, even when a companion NFO without a conflicting code
  exists or the work is already `reviewed`), also healing non-canonical coded `MediaID` rows and
  missing `part_number` values without ever stamping a canonical code onto a non-canonical `MediaID`
  when reassignment is skipped or fails, deleting emptied local catalog rows on multi-file splits,
  and calling `Store.ConsolidateMultiPartEditions` for touched multi-part works; unifies alternate
  encodes via `CutKindForProfile` and `SameReencode`
  (keeping multi-part `PartNumber` slots and `-UC`/`-DC`/`-VR`/distinct durations separate), and
  preserves AV1 lineage across metadata/mtime rescans (clearing it on external in-place byte
  replacement).

## Container probing, sidecar NFO, organize, and watcher

- **`MyGo-MediaCore/probe`:** Parses ISO BMFF (`mp4`/`mov`/`m4v`, bounded to 4,096 boxes and context
  timeout) and Matroska/WebM (`mkv`/`webm`) headers in pure Go (`CGO_ENABLED=0`), computes
  `FastHash` and streaming SHA-256, and optionally enriches specs with `ffprobe` under
  `DefaultFFprobeTimeout` (`10 s`, `WaitDelay = 2 s`, `-analyzeduration 5000000 -probesize 5000000`).
- **`MyGo-MediaCore/nfo`:** Parses Kodi, Jellyfin, and Peach-compatible `<movie>` XML sidecars (UTF-8
  BOM, nested/flat `<set>`, deduplicated `<genre>` + `<tag>`, deterministic multi-ID resolution:
  explicit `<num>`, then a single unambiguous `<uniqueid default="true">`, else `""` while still
  recording `ConflictingCodes`), and discovers companion posters (including `.webp`) inside the
  library root.
- **`MyGo-MediaCore/organize` multi-part & safety (`#19`, `#24`):** Reuses `identity.ParseCode` and
  `FormatPart` (per-library `PartFormat`: `cd` default `cd1`/`cd2`, `num` `1`/`2`, `num2` `01`/`02`,
  `part` `part1`/`part2`) plus per-library `UnknownYearLabel` (default `"Unknown Year"`), synced
  via `LibraryPolicyPayload` and `organize_template_rev`. Automatically strips empty optional tags
  (`{Edition}` for generic `Original`/`Standard`/`Default`, `{Resolution}`, `{Subtitle}`, `{Part}`)
  together with enclosing empty brackets and adjacent dangling separators (`-`, `_`, `.`, spaces),
  preserves Chinese-subtitle markers (`-C` via `identity.ExtractReleaseTraits`, either at an
  explicit `{Subtitle}` token or auto-inserted before `{Part}`/extension), and sorts
  deterministically by `(sync_file_id, rel_path, root_path, file_id)`, keeps files in their own root,
  and disambiguates same-`MediaID` collisions (contiguous `-A`/`-B` sibling set, else distinct
  `Edition`/`Subtitle`/`Resolution`/`VideoCodec`, else `FormatPart`), while marking `skipped_conflict` for unrelated/untracked files or duplicate unnamed
  drops onto an already-organized `noop` file. When a path template includes `{Code}` and a work
  has an empty catalog code, `PlanLibrary` routes it into the library's optional sanitized
  `MissingCodeFolder` (`missing_code_folder`, e.g. `0000/Unknown` or `{Year}/Unknown` reusing
  `UnknownYearLabel`, keeping the original filename and moving companions/supporting Undo and peer
  sync via `organize_template_rev`), or marks it `skipped_conflict` with `ReasonMissingCode` when
  blank so the original filename is never renamed away or truncated before the code is known. Binds per-part sidecars (including language-tagged
  `.zh.srt` as well as `.sub`/`.sup`/`.idx`) strictly to their own part, supports case-only renames via two-hop
  `safefs.LinkOrMoveNoOverwrite`, replaces the `"LOCAL"` fallback with sanitized `Title`/stem/
  `"Untitled"`, honors `MoveSidecars` and `SanitizeFilenames`, and bumps `path_rev` + `sync_seq`
  (`SaveTemplate` bumps `organize_template_rev` via Lamport clock). On the first explicit successful
  `ApplyLibraryOrganizePlan` for a `ModeOrganize` library (not merely toggling the mode to preview,
  and cleared again if switched back to `ModeIndexOnly`), `libraries.organize_confirmed` is set to
  `1` and `Node.SyncLibrarySidecars` / `Node.SyncWorkSidecars` write `<stem>.nfo` and SHA-256-verified
  `<stem>-poster.<ext>` sidecars beside each work's primary video file, remove stale
  `<stem>-poster.<otherExt>` siblings on cover replacement, suppress watcher feedback via
  `RecordKnown`, and delete `<dataDir>/assets/` cover copies once verified across all referencing
  works and unreferenced by entities or index-only/unconfirmed libraries; subsequent edits, review
  resolutions, Fetch updates, imports, and organize moves auto-write sidecars, and the watcher gates
  `autoOrganizeHighConfidence` behind `lib.SidecarsInLibrary()`.
- **Recoverable duplicate video cleanup (`MyGo-MediaCore/core`, `internal/momo/gui`):**
  `Node.ScanDuplicatesWithPreference` scans one library or all user libraries (excluding the managed
  offline cache library and unavailable files), grouping same-work files by `(CutProfile, PartNumber)`
  so multi-part slots (`#1`, `#2`, …) never collide, lazily checking candidate directories once for
  companion subtitles (`.srt`/`.ass`/`.ssa`/`.vtt`/`.sub`/`.sup`), and classifying groups into
  `exact` (including cross-work byte-identical copies preferring coded works, and exact sub-clusters
  pulled out of mixed multi-part slots), `quality` (same cut with different resolution, codec,
  subtitle, or size), `suspected_parts` (non-identical files in the same slot whose durations differ
  by more than `max(3%, 90 s)` or unparted same-folder siblings with distinct `>= 6`-digit numeric
  stems and identical resolution/codec/container; kept by default with `RecommendedKeep = true` and
  `ReclaimableBytes = 0`, sorted naturally), and `different_cuts` (distinct cuts kept by default
  with `RecommendedKeep = true` and `ReclaimableBytes = 0`). `Node.SetFilePartNumbers` (backed by
  `Store.SetMediaFilePartNumbers` + `ConsolidateMultiPartEditions`) persists manual `1..99` part
  assignments from **Duplicates** (inline **Mark as parts** reorder flow) or **Work Detail**
  (`↑`/`↓` adjacent swap), and `scanner` preserves manual `part_number > 0` across slow-path rescans
  when the filename carries no part marker and file bytes are unchanged. `ApplyDuplicatePreference`
  re-scores groups in memory across `subtitle`, `quality`, `size`, and `keep_all` presets.
  `Node.CleanDuplicates` refuses to delete the last remaining file of a work unless a surviving
  byte-identical copy exists elsewhere, delegates removal to `peersync.DeleteLocalFileWithReason`
  using `RecoveryReasonDuplicateCleanup` (`<root>/.momo-recovery/sync/` and `sync_recovery`, or
  verified deletion when `SyncDeleteRecoveryDays == 0`), soft-deletes emptied editions, and leaves
  companion sidecars untouched. The desktop **Duplicates** view (`pageDuplicates`) pairs a summary
  KPI strip, library/category filters, and preset controls with a master-detail per-code comparison
  panel (inline preview, keep/remove toggles, two-click confirmation) and a filtered **Recovery**
  tab for one-click restoration plus two-step permanent **Delete** and scoped **Delete all**.
- **Cross-library file moves (`MyGo-MediaCore/core/move.go`, `Store.MoveMediaFileToLibrary`):**
  `Node.MoveWorkFilesToLibrary` (exposed via `POST /api/v1/works/{mediaID}/move` with
  `{targetLibraryId, editionId?, fileIds?}`) moves an entire work, a single edition, or explicit
  local files into another healthy online user library without overwriting existing files
  (`skippedConflictCount`). Same-volume moves use atomic no-overwrite `safefs.LinkOrMoveNoOverwrite`;
  cross-volume moves stage a SHA-256-verified copy via `safefs.StageCopyNoOverwrite`, commit
  `media.db` atomically under `orgOpMu` plus sorted per-library `libraryScanLock`s (assigning a
  fresh `FileID` and `sync_file_id`, preserving AV1 `derived_from_sha256`, and recording a
  `sync_file_tombstone` for the vacated source library), reconcile `catalog.db`, and only then
  remove the source file. It refuses offline roots (`ErrMoveLibraryOffline` / `409`) and libraries
  holding an active `sync_library_guards` pause (`ErrMoveLibraryGuarded` / `409`), caches the work's
  cover back into `<dataDir>/assets/` before leaving a confirmed organized library for an index-only
  library, relocates companion `.nfo`/subtitles/posters via `organize.FindCompanionMoves` (copying
  shared folder-level `poster.*` when another video remains in the source directory), prunes empty
  source directories, writes sidecars into confirmed organized target libraries, notifies peers, and
  triggers `triggerAutoOrganize` on the target library.
- **`MyGo-MediaCore/watcher`:** Releases `w.mu` before filesystem walks and `onReady` callbacks (using
  generation counters to stay race-free), aborts promptly on `ctx.Err()`, exposes `RecordKnown` and
  `Forget` to suppress sync/organize feedback loops, skips `.`/`@`/`$RECYCLE.BIN`/
  `System Volume Information`, includes `.wmv`, checks `safefs.CheckRootHealth` before reporting
  vanishing files (skipping errored subtrees), and triggers `onReady` on healthy roots after
  `quietPolls` consecutive absences.

## Entities, search, and playback

- `media.db` indexes works, studios, series, performers, and tags in `works_fts` and tracks
  `entity_aliases`. Duplicate entities merge safely in **Explore**, retaining merged names as
  aliases. `Store.QueryWorksFiltered` combines `LibraryIDs`, `VideoCodec` (matching both `av1` and
  `av01`), `AvailableOnly`, and `HasFilesOnly` within a single `media_files` `EXISTS` subquery and
  supports combinable `StudioID`, `PerformerID`, `SeriesID`, and multi-tag `TagIDs` (AND semantics;
  `GET /api/v1/catalog` accepts repeated or comma-separated `tagId`). `Node.ListMissingWorksPageForLibrary`
  scopes the missing-files view to an optional library.
- The built-in player uses MyGo's native `ui/video` backend (Media Foundation on Windows,
  AVFoundation on macOS, GStreamer on Linux) in either the main pane or a popped-out window, with a
  compact icon-only HUD, true edge-to-edge video fullscreen (hiding navigation chrome, pane header,
  and borders with auto-hiding floating HUD, `F` / `Esc` / double-click toggles, and OS
  `OnLeaveFullScreen` sync), unified source/quality/edition popover, part-aware `FileID`-deduplicated
  Work Detail source rows (including `PartNumber` and `SizeBytes` on `resolver.Candidate` and
  `peer.RemoteFileSpec`), keyboard shortcuts, external player launch (`mygo.Shell.OpenPath`), and
  coalesced per-edition progress resume/completion.
- The visible desktop player keeps the display awake during playback in the main pane, fullscreen or a detached window. `App.watchPlaybackDisplay` follows MyGo's player state and window visibility. Pause, end, errors, App Lock, hiding the player or closing it release the request. External players manage their own display policy. The remote access service's `KeepRunning` request remains independent.

## Multi-source routing, remote Direct Play, and live streaming

- **`MyGo-MediaCore/resolver`:** Ranks local and online authorized remote sources by `PolicyBestOverall`,
  `PolicyFastestStart`, or `PolicyHighestQuality` (excluding offline peers and peers lacking
  `can_play = 1`), preferring higher-priority `Candidate.FileRole` on ties. `ResolveFailoverWithCaps`
  (and `NativeMKVClientCaps` for native Matroska players) resumes at the current timestamp only when
  the fallback matches the same `EditionID` or passes `identity.SameTimeline`.
- **`GET /peer/v1/files/{fileID}/stream`:** Serves root-bounded, symlink-safe HTTP `200`/`206` Range
  streams over mutual TLS 1.3 strictly by `FileID` (never accepting remote paths).
- **`MyGo-MediaCore/streaming`:** Issues ephemeral 128-bit loopback tickets (`GET /stream/{ticketID}`) for
  remote mTLS Direct Play Range proxying, lossless FFmpeg remux (`direct_stream`), and temporary
  on-demand FFmpeg live transcoding (`live_transcode`) — never modifying originals. Tracks per-peer
  active stream contexts so `RevokePeer` cancels in-flight streams immediately, and sets
  `http.Client.Timeout = 0` with `TLSHandshakeTimeout` and `ResponseHeaderTimeout` so long streams
  are never aborted mid-body.
