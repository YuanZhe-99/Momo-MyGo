# AV1 自动优化器

Momo MyGo 的永久 AV1 优化器（`internal/optimizer`）与播放期的临时实时转码（`internal/streaming`）严格分离。实时转码绝不触碰原文件；永久 AV1 优化在每个媒体库默认关闭，且在画质、体积节省率与完整解码完整性通过校验前绝不提交替换。

## 运行时编码器实测探测

`ProbeEncoders` 通过对合成测试画面（`testsrc2=size=64x64:rate=10`）执行真实的 10-bit（`p010le` / `yuv420p10le`）及 8-bit 回退试编来逐一核验候选编码器（`av1_nvenc`、`av1_qsv`、`av1_amf`、`libsvtav1`、`libaom-av1`），并实测 `libvmaf` 与 `ssim` 滤镜是否可执行。仅出现在 `ffmpeg -encoders` 列表中绝不被视为可用。

## 五阶段校验流程

1. **分析与加锁**：在 `optimizer_jobs` 中获取文件级活动任务锁，跳过已是 AV1 的文件，并尊重 `field_locks` 中的单作品 `optimizer_keep_original` 锁。
2. **样本试编**：按所选画质档位（`visual_first`、`balanced`、`archival`）对代表性片段执行试编。
3. **画质与节省率门槛**：当 `libvmaf` 可用时计算 VMAF，缺失时如实记录 `ssim` 分数；未达画质门槛或预估体积节省率低于最低阈值（默认 `20%`）的文件直接跳过，原文件保持不变。
4. **全片编码**：写入同目录临时文件（`.momo-av1-tmp-*.mkv`），音轨与字幕流无损直通（`-c:a copy -c:s copy`）。
5. **解码校验与安全提交**：执行完整 FFmpeg 空解码校验（`-v error -f null -`）并计算 SHA-256，随后按媒体库的 `replace_mode` 提交：
   - `replace`：先将原文件移入 `<libraryRoot>/.momo-recovery/` 并在 `optimizer_recovery` 记录 `orig_sha256`，再将校验通过的 AV1 文件就位。
   - `keep_both`：保留原文件不动，并将校验通过的 AV1 文件注册为新版本。
   - `archive`：将原文件移入 `<libraryRoot>/.momo-archive/` 后再提交 AV1 文件。

## 一键恢复、崩溃恢复与分布式工作节点

- `RestoreOriginal` 在恢复前双向校验恢复区文件的体积与 `orig_sha256`、既有替换文件的 `replaced_sha256`，并拒绝覆盖原路径上的任何无关文件，随后原子恢复原文件与数据库元数据（同时支持 `committed` 与解除冲突后的 `needs_attention` 记录）。
- `RecoverInterrupted` 严格依据文件 SHA-256 与数据库状态（而非路径是否存在）协调中断在 `staging` / `orig_moved` 的日志：对数据库已提交的记录前向完成，对未提交 AV1 输出安全回滚，遇到无关/已修改文件冲突时保留双方文件并转入 `needs_attention` 供人工处理，遇到离线卷或只读权限错误时保留原状以便后续重试，在任何情况下绝不删除唯一一份已校验原件。
- 所有文件提交均采用 `internal/safefs` 原子不覆盖原语（macOS `renameatx_np RENAME_EXCL`、Linux `renameat2 RENAME_NOREPLACE`、Windows 无覆盖 `MoveFileExW`、`os.Link`，以及面向 exFAT/SMB 的 `O_CREATE|O_EXCL` 校验复制后删源）。
- 可选的跨节点 AV1 能力查询（`GET /peer/v1/av1/capabilities`）通过证书固定的双向 TLS 1.3 运行，并严格受 `peer_library_permissions.can_av1 = 1` 权限门控。
