# AV1 Auto-Optimizer

Momo MyGo's permanent AV1 optimizer (`MyGo-MediaCore/optimizer`) is strictly separate from temporary live playback transcoding (`MyGo-MediaCore/streaming`). Live transcoding never modifies files on disk; permanent AV1 optimization starts disabled per library and commits nothing until runtime quality, space-savings, and full decode integrity checks all pass.

## Runtime encoder probing

`ProbeEncoders` verifies candidate hardware and software encoders (`av1_nvenc`, `av1_qsv`, `av1_amf`, `libsvtav1`, `libaom-av1`) concurrently by executing a real synthetic FFmpeg test encode (`testsrc2=size=256x256:rate=10`, meeting NVIDIA NVENC and AMD AMF minimum hardware dimensions) at 10-bit (`p010le` / `yuv420p10le`) with automatic hardware-native 8-bit (`nv12` for HW, `yuv420p` for SW) fallback and explicit rate-control arguments (`av1_nvenc`: `-rc vbr -cq`; `av1_amf`: `-rc cqp -qp_i -qp_p`), alongside live synthetic runs of `libvmaf` and `ssim` quality filters (hiding console windows on Windows). Pre-checking `ffmpeg -encoders` only fast-skips uncompiled codecs — merely appearing in `ffmpeg -encoders` never counts as available, encoders missing driver libraries or hardware support are excluded with redacted dual-depth failure reasons before any job runs, and 10-bit pixel formats are emitted only when verified by `ProbeReport.EncoderBitDepth10`.

## Five-stage verified pipeline

1. **Analyze & Lock**: Acquires a file-level job lock in `optimizer_jobs`, skips files already encoded in AV1 (`av1` or `av01`, case-insensitive), and respects per-work `optimizer_keep_original` locks in `field_locks`.
2. **Trial Encode**: Encodes representative sample segments using the library's quality preset (`visual_first`, `balanced`, or `archival`).
3. **Quality & Savings Gate**: Evaluates perceptual quality (`libvmaf` when available, otherwise recording `ssim` explicitly) against the preset's minimum score and enforces the library's minimum space-savings threshold (default `20%`). Files that do not meet both thresholds are skipped cleanly with originals untouched.
4. **Full Encode**: Encodes into a sibling temporary file (`.momo-av1-tmp-*.mkv`), copying audio streams, subtitles, chapters, and container metadata losslessly (`-c:a copy -c:s copy`).
5. **Verify & Safe Commit**: Runs a full FFmpeg null-decode pass (`-v error -xerror -f null -`), checks stream counts, duration, A/V sync, multi-segment VMAF/SSIM, and final byte savings, computes the output SHA-256, and records AV1 derivation lineage `(origSHA, origSyncFileID)` (`SetMediaFileDerivedLineage`) so `MyGo-MediaCore/peersync` recognizes superseding AV1 encodes across synced computers:
   - `replace`: Moves the original into `<libraryRoot>/.momo-recovery/` first and records `orig_sha256` in `optimizer_recovery` before moving the verified AV1 output into place.
   - `keep_both`: Registers the verified AV1 file alongside the untouched original.
   - `archive`: Moves the original into `<libraryRoot>/.momo-archive/` (or, when `archive_node_id` is configured, uploads and SHA-256-verifies the original on the authorized backup peer via `backup.ArchiveFileToPeer` before removing local staging).

## Restore, crash recovery, scope split, and distributed workers

- **Bidirectional verified restore (`RestoreOriginal`)**: Verifies both the recovery file's size/SHA-256 against `orig_sha256` and the current library file against `replaced_sha256` before restoring atomically, refusing to overwrite unrelated files and clearing AV1 lineage fields on restore.
- **Crash recovery (`RecoverInterrupted`)**: Reconciles interrupted `staging` and `orig_moved` journals on startup by checking content SHA-256 digests against `media.db` — forward-completing committed replacements, rolling back uncommitted outputs, preserving ambiguous states under `needs_attention` without deleting unique files, marking orphaned in-flight jobs `failed`, and cleaning up stray `.momo-av1-tmp-*` files on mounted roots.
- **Retention & manual recovery cleanup**: `PurgeExpiredRecoveries` deletes expired `committed` originals only when the library root is mounted and the verified AV1 replacement is present (never auto-deleting offline roots or `needs_attention` rows). `DeleteRecovery` (`DELETE /api/v1/optimizer/recoveries/{recoveryID}`) allows two-step confirmed permanent deletion of an active recovery copy inside `.momo-recovery/`.
- **Library policy vs. device hardware scope**:
  - **Per-library (`optimizer_policies` in `media.db`, synced across `Sync` peers)**: `enabled`, quality profile, `replace_mode`, `min_savings_pct`, `encode_locally`, and `worker_node_ids_json`.
  - **Per-device (`node.json`, never synced)**: `AV1MaxThreads`, `AV1OnlyOnAC`, `AV1OnlyWhenIdle` (`>= 5 min`), and `AV1MinFreeGB` (default `2 GB`). Background encoding also defers automatically whenever local video playback is active (`Node.IsPlaybackActive`).
- **Distributed AV1 peer workers**: Paired computers automatically allow remote AV1 worker assistance (`can_av1 = 1` on pairing, revoked immediately when a device is removed) and execute remote trial and full AV1 jobs over pinned mutual TLS 1.3 (`/peer/v1/av1/{capabilities,jobs}`), using renewable worker leases, local thread limits, trial quality/savings gates, and end-to-end SHA-256 verification before the requesting node commits the returned output.
