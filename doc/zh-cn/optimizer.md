# AV1 自动优化

Momo MyGo 的永久 AV1 优化器（`MyGo-MediaCore/optimizer`）与临时实时播放转码（`MyGo-MediaCore/streaming`）严格分离。实时转码绝不修改原文件；永久 AV1 优化按媒体库默认关闭，且在画质、体积节省率与解码完整性全部校验通过前绝不提交。

## 运行时编码器探测

`ProbeEncoders` 通过真实合成测试编码（`testsrc2=size=64x64:rate=10`）验证候选编码器（`av1_nvenc`、`av1_qsv`、`av1_amf`、`libsvtav1`、`libaom-av1`），包含 10-bit（`p010le` / `yuv420p10le`）与 8-bit 回退，并合成执行 `libvmaf` 与 `ssim` 滤镜。`ProbeReport.EncoderBitDepth10(name)` 记录 10-bit 是否可用；`encoderQualityArgs` **仅在** `FFmpegRunner.BitDepth10` 为 `true` 时输出 `-pix_fmt p010le` / `yuv420p10le`（默认使用安全的 8-bit `nv12` / `yuv420p`）。仅出现在 `ffmpeg -encoders` 列表中绝不视为可用。

## 五阶段校验流水线

1. **分析与加锁：** 在 `optimizer_jobs` 获取文件级活动任务锁，跳过已是 AV1 的文件（通过 `isAV1Codec` 大小写不敏感地识别 `av1` 与 `av01`），并尊重 `field_locks` 中的 `optimizer_keep_original` 锁定。
2. **试编码：** 按所选档位（`visual_first`、`balanced`、`archival`）对代表性片段试编码。
3. **画质与收益门槛：** `checkTrialGate` 强制校验实测 `MinScore`（`lowMargin` 为 2.0 VMAF / 0.02 SSIM，与 `VerifyFullOutput` 一致）——`libvmaf` 可用时测 VMAF，否则如实记录 `ssim`——并校验最低节省率（默认 `20%`）。未达标文件直接跳过，不触碰原文件。
4. **正式编码：** 输出至同目录临时文件（`.momo-av1-tmp-*.mkv`），无损保留音轨与字幕轨（`-c:a copy -c:s copy`）。
5. **校验与安全提交：** 执行完整 FFmpeg 空解码完整性校验（`-v error -f null -`）并计算 SHA-256，按库级 `replace_mode` 提交，同时经 `store.SetMediaFileDerivedLineage` 持久化 AV1 衍生谱系 `(origSHA, origSyncFileID)`（在 `replace`/`archive` 下不再写入自引用的 `DerivedFromFileID = file.FileID`），供 `MyGo-MediaCore/peersync` 识别替代关系（`#23`）：
   - `replace`：先将原文件移入 `<libraryRoot>/.momo-recovery/` 并在 `optimizer_recovery` 记录 `orig_sha256`，再移入已校验 AV1 文件。
   - `keep_both`：在保留原文件的同时注册已校验 AV1 输出。
   - `archive`：先将原文件移入 `<libraryRoot>/.momo-archive/` 再提交 AV1。若配置 `archive_node_id`，先经 `backup.ArchiveFileToPeer` 上传并在目标节点独立校验实时 SHA-256；仅在 `media.db` 提交后清理本地临时 `.momo-archive/` 副本。

## 还原、崩溃恢复、作用域拆分与分布式工作节点

- **`RestoreOriginal`：** 校验恢复文件与 `orig_sha256` 及替换文件与 `replaced_sha256`，拒绝覆盖无关文件，原子还原，并清除 `derived_from_sha256` 与 `derived_from_sync_file_id`（覆盖同扩展名与不同扩展名路径）。
- **`RecoverInterrupted`：** 严格按内容 SHA-256 与数据库状态对账中断的 `staging` 与 `orig_moved` 日志（前推已提交更新、回滚未提交输出并清除谱系、将冲突保留为 `needs_attention`）。同时将遗留在 `analyzing`、`trial_encode`、`quality_eval`、`full_encode` 或恢复前 `verifying`（且无待处理恢复项）的孤立 `optimizer_jobs` 标为 `failed`（`interrupted:`），并删除已挂载根目录内游离的普通 `.momo-av1-tmp-*` 文件（跳过 `.momo-recovery`、`.momo-archive`、`.momo-trash`、`.momo-staging`、真实媒体文件与符号链接）。
- **`PurgeExpiredRecoveries` 与 `DeleteRecovery`：** `PurgeExpiredRecoveries` 仅在确认根目录已挂载、替换文件存在且 `orig_sha256` 匹配后删除过期的 `committed` 恢复文件；离线根目录与 `needs_attention` 冲突绝不自动删除。`DeleteRecovery`（`DELETE /api/v1/optimizer/recoveries/{recoveryID}`）允许用户在界面二次确认后显式永久删除严格位于 `.momo-recovery/` 内的活跃条目（`committed` 或 `needs_attention`），拒绝 `staging`/`orig_moved`/`restored` 条目、离线根目录、缺失 AV1 替换文件以及内容被篡改的 `committed` 副本。
- **本机设备与库级作用域拆分（`#13`）：**
  - **库级（`optimizer_policies`，经 `policy_rev` / `policy_node` 同步）：** `enabled`、画质档位、`replace_mode`、`min_savings_pct`、`encode_locally`（默认 `1`）与 `worker_node_ids_json`（取代单一全局 `allow_remote_workers` 开关）。
  - **本机设备（`node.json`，绝不同步；经 `AV1DeviceMigrated` 一次性回填）：** `AV1MaxThreads`、`AV1OnlyOnAC`、`AV1OnlyWhenIdle`（`>= 5 min`）与 `AV1MinFreeGB`（默认 `2`）。旧数据库列保持原样以保障回退安全。交互播放期间（`Node.IsPlaybackActive`）自动延后后台优化。
- **分布式 AV1 工作节点：** `MountWorkerRoutesWithOptions`（接收 `WorkerOptions{MaxThreads, LeaseDuration}`）与 `RemoteRunner`（传递 `MinSavingsPct`）经固定证书双向 TLS 1.3 分发试编码与正式编码（`GET /peer/v1/av1/capabilities`、`POST /peer/v1/av1/jobs`、`PUT .../input`、`GET .../jobs/{jobID}`、`GET .../output` 附带 `X-Momo-SHA256`、`DELETE ...`），严格受 `peer_library_permissions.can_av1 = 1` 门控。工作节点以**可续租约**取代固定 30 分钟超时（在 `handleGetJob` 与去重命中时续期），在 `FullEncode` 前执行 `checkTrialGate`，启动时清理 `workDir` 陈旧临时子目录，并遵守 `MaxThreads` 配置。
