# AV1 Auto-Optimizer

Momo MyGo's permanent AV1 optimizer (`MyGo-MediaCore/optimizer`) is strictly separate from temporary
live playback transcoding (`MyGo-MediaCore/streaming`). Live transcoding never alters original files;
permanent AV1 optimization is disabled by default per library and commits nothing until quality,
savings, and decode integrity are verified.

## Runtime encoder probing

`ProbeEncoders` verifies candidate encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`,
`libaom-av1`) by running an actual synthetic test encode (`testsrc2=size=64x64:rate=10`) with
10-bit (`p010le` / `yuv420p10le`) and 8-bit fallback, plus synthetic execution of `libvmaf` and
`ssim` filters. `ProbeReport.EncoderBitDepth10(name)` records whether 10-bit succeeded;
`encoderQualityArgs` emits `-pix_fmt p010le` / `yuv420p10le` **only** when `FFmpegRunner.BitDepth10`
is `true` (defaulting to safe 8-bit `nv12` / `yuv420p`). Listing an encoder in `ffmpeg -encoders`
never counts as available.

## Five-stage verified pipeline

1. **Analyze & Lock**: acquires a file-level active-job lock in `optimizer_jobs`, skips already-AV1
   files (both `av1` and `av01`, case-insensitive via `isAV1Codec`), and honors per-work
   `optimizer_keep_original` locks in `field_locks`.
2. **Trial Encode**: encodes a short representative sample using the selected profile
   (`visual_first`, `balanced`, `archival`).
3. **Quality & Savings Gate**: `checkTrialGate` enforces measured `MinScore` (`lowMargin` 2.0 VMAF /
   0.02 SSIM, matching `VerifyFullOutput`) — evaluating VMAF when `libvmaf` is available or honestly
   recording `ssim` when absent — plus the minimum savings threshold (default `20%`). Files failing
   either gate are skipped cleanly without touching originals.
4. **Full Encode**: writes to a sibling temporary file (`.momo-av1-tmp-*.mkv`), preserving audio
   and subtitle streams losslessly (`-c:a copy -c:s copy`).
5. **Verify & Safe Commit**: runs a full FFmpeg null-decode integrity check (`-v error -f null -`)
   and computes SHA-256 before committing according to the library's `replace_mode`, persisting AV1
   derivation lineage `(origSHA, origSyncFileID)` via `store.SetMediaFileDerivedLineage` (never
   writing a self-referencing `DerivedFromFileID = file.FileID` on `replace`/`archive`) so
   `MyGo-MediaCore/peersync` recognizes superseding AV1 outputs (`#23`):
   - `replace`: moves the original into `<libraryRoot>/.momo-recovery/` first, records its
     `orig_sha256` in `optimizer_recovery`, then moves the verified AV1 file into place.
   - `keep_both`: registers the verified AV1 output alongside the untouched original.
   - `archive`: moves the original into `<libraryRoot>/.momo-archive/` before committing AV1. When
     `archive_node_id` is configured, `backup.ArchiveFileToPeer` uploads and independently verifies
     the live SHA-256 on the target peer first; only after `media.db` commits does the source node
     clean up the temporary local `.momo-archive/` staging copy.

## Restore, crash recovery, scope split, and distributed workers

- **`RestoreOriginal`:** Verifies recovery file size/SHA-256 against `orig_sha256` and replacement
  against `replaced_sha256`, refuses to overwrite unrelated files, restores atomically, and clears
  `derived_from_sha256` and `derived_from_sync_file_id` (both same-ext and distinct-ext paths).
- **`RecoverInterrupted`:** Reconciles interrupted `staging` and `orig_moved` journals strictly by
  content SHA-256 and database state (forward-completing committed updates, rolling back uncommitted
  outputs and clearing lineage, preserving conflicts under `needs_attention`). Also marks orphaned
  `optimizer_jobs` left in `analyzing`, `trial_encode`, `quality_eval`, `full_encode`, or
  pre-recovery `verifying` (without pending recoveries) as `failed` (`interrupted:`), and removes
  stray regular `.momo-av1-tmp-*` files inside mounted library roots (skipping `.momo-recovery`,
  `.momo-archive`, `.momo-trash`, `.momo-staging`, real media files, and symlinks).
- **`PurgeExpiredRecoveries` & `DeleteRecovery`:** `PurgeExpiredRecoveries` removes only expired
  `committed` recovery files after confirming the root is mounted, the replacement exists, and
  `orig_sha256` matches; offline roots and `needs_attention` conflicts are never deleted
  automatically. `DeleteRecovery` (`DELETE /api/v1/optimizer/recoveries/{recoveryID}`) allows
  explicit permanent deletion of an active (`committed` or `needs_attention`) entry strictly inside
  `.momo-recovery/` with two-step UI confirmation, refusing `staging`/`orig_moved`/`restored`
  entries, offline roots, missing AV1 replacements, and altered `committed` copies.
- **Device-local vs. per-library scope split (`#13`):**
  - **Per-library (`optimizer_policies`, synced via `policy_rev` / `policy_node`):** `enabled`,
    quality profile, `replace_mode`, `min_savings_pct`, `encode_locally` (default `1`), and
    `worker_node_ids_json` (replacing the single global `allow_remote_workers` flag).
  - **Device-local (`node.json`, never synced; one-time backfilled via `AV1DeviceMigrated`):**
    `AV1MaxThreads`, `AV1OnlyOnAC`, `AV1OnlyWhenIdle` (`>= 5 min`), and `AV1MinFreeGB` (default `2`).
    Legacy DB columns stay intact for rollback safety. Background auto-optimization defers during
    active playback (`Node.IsPlaybackActive`).
- **Distributed AV1 workers:** `MountWorkerRoutesWithOptions` (taking `WorkerOptions{MaxThreads,
  LeaseDuration}`) and `RemoteRunner` (passing `MinSavingsPct`) offload trial and full AV1 encoding
  over pinned mTLS 1.3 (`GET /peer/v1/av1/capabilities`, `POST /peer/v1/av1/jobs`,
  `PUT .../input`, `GET .../jobs/{jobID}`, `GET .../output` with `X-Momo-SHA256`, `DELETE ...`),
  strictly gated by `can_av1 = 1` on `peer_library_permissions`. Workers replace fixed 30-minute
  timeouts with a **renewable lease** extended on `handleGetJob` and dedup hits, enforce
  `checkTrialGate` before `FullEncode`, clean stale temp subdirs in `workDir` on startup, and honor
  configured `MaxThreads`.
