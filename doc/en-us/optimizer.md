# AV1 Auto-Optimizer

Momo MyGo's permanent AV1 optimizer (`internal/optimizer`) is strictly separate from temporary
live playback transcoding (`internal/streaming`). Live transcoding never alters original files;
permanent AV1 optimization is disabled by default per library and commits nothing until quality,
savings, and decode integrity are verified.

## Runtime encoder probing

`ProbeEncoders` verifies candidate encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`,
`libaom-av1`) by running an actual synthetic test encode (`testsrc2=size=64x64:rate=10`) with
10-bit (`p010le` / `yuv420p10le`) and 8-bit fallback, plus synthetic execution of `libvmaf` and
`ssim` filters. Listing an encoder in `ffmpeg -encoders` never counts as available.

## Five-stage verified pipeline

1. **Analyze & Lock**: acquires a file-level active-job lock in `optimizer_jobs`, skips already-AV1
   files, and honors per-work `optimizer_keep_original` locks in `field_locks`.
2. **Trial Encode**: encodes a short representative sample using the selected profile
   (`visual_first`, `balanced`, `archival`).
3. **Quality & Savings Gate**: evaluates VMAF when `libvmaf` is available, or honestly records
   `ssim` when `libvmaf` is absent. Files failing the quality threshold or falling below the
   minimum savings threshold (default `20%`) are skipped cleanly without touching originals.
4. **Full Encode**: writes to a sibling temporary file (`.momo-av1-tmp-*.mkv`), preserving audio
   and subtitle streams losslessly (`-c:a copy -c:s copy`).
5. **Verify & Safe Commit**: runs a full FFmpeg null-decode integrity check (`-v error -f null -`)
   and computes SHA-256 before committing according to the library's `replace_mode`:
   - `replace`: moves the original into `<libraryRoot>/.momo-recovery/` first, records its
     `orig_sha256` in `optimizer_recovery`, then moves the verified AV1 file into place.
   - `keep_both`: registers the verified AV1 output alongside the untouched original.
   - `archive`: moves the original into `<libraryRoot>/.momo-archive/` before committing AV1. When
     `archive_node_id` is configured, `backup.ArchiveFileToPeer` uploads and independently verifies
     the live SHA-256 on the target peer first; only after `media.db` commits does the source node
     clean up the temporary local `.momo-archive/` staging copy.

## One-click restore, crash recovery, and distributed workers

- `RestoreOriginal` verifies the recovery file's size and SHA-256 against `orig_sha256`, verifies
  the replacement file (when present) against `replaced_sha256`, and refuses to overwrite any
  unrelated file before atomically restoring the original file and database metadata (supporting
  both `committed` entries and resolved `needs_attention` conflict entries).
- `RecoverInterrupted` reconciles interrupted `staging` and `orig_moved` journals strictly by
  content SHA-256 and database state (never by path existence): it forward-completes already
  committed database updates, safely rolls back uncommitted AV1 outputs, preserves every file under
  `needs_attention` when an unrelated or modified file conflicts, skips offline volumes and
  read-only permission errors for automatic retry, and never deletes the sole verified original.
- All file commits use `internal/safefs` atomic no-overwrite primitives (`renameatx_np RENAME_EXCL`
  on macOS, `renameat2 RENAME_NOREPLACE` on Linux, `MoveFileExW` without replace on Windows,
  `os.Link`, or `O_CREATE|O_EXCL` verified copy-and-remove on exFAT/SMB).
- `PurgeExpiredRecoveries` (`POST /api/v1/optimizer/purge-expired`, also run on startup and inside
  `SyncCycle`) removes only expired `committed` recovery files after confirming the library root is
  mounted, the replacement file is present, and the recovery file matches `orig_sha256`. Offline
  roots and `needs_attention` conflicts are never deleted automatically.
- **Resource guards & Task Center:** `optimizer_policies` (v9) adds `max_threads` (passed to
  FFmpeg `-threads` for trial and full encodes), `only_on_ac`, `only_when_idle` (>= 5 min via
  `mygo.Power`), and `min_free_gb` (`FreeDiskBytes`). Background auto-optimization also defers while
  interactive playback is active (`Node.IsPlaybackActive`). Manual runs (`maxFiles <= 0` processes
  all eligible files) and background runs register `av1` jobs in Task Center with pause/resume/cancel
  and redacted completion notifications.
- **Distributed AV1 workers:** `MountWorkerRoutesWithRunner` and `RemoteRunner` offload trial and
  full AV1 encoding to authorized online paired peers over pinned mutual TLS 1.3 (`GET /peer/v1/av1/capabilities`,
  `POST /peer/v1/av1/jobs` with dedup and 30-minute lease reaping, `PUT /peer/v1/av1/jobs/{jobID}/input`,
  `GET /peer/v1/av1/jobs/{jobID}`, `GET /peer/v1/av1/jobs/{jobID}/output` with `X-Momo-SHA256`, and
  `DELETE /peer/v1/av1/jobs/{jobID}`), strictly gated by `can_av1 = 1` on `peer_library_permissions`.
