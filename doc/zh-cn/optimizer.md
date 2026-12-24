# AV1 自动优化器

Momo MyGo 的永久 AV1 优化器（`MyGo-MediaCore/optimizer`）与临时播放实时转码（`MyGo-MediaCore/streaming`）严格隔离：播放实时转码绝不改动磁盘原文件；永久 AV1 优化按媒体库默认关闭，且必须同时通过画质评估、空间节省门槛与完整解码校验后才会提交结果。

## 运行时合成编码探测与 FFmpeg 发现

`MyGo-MediaCore/ffmpegbin` 按优先级依次查找用户自定义路径（`node.json` 的 `ffmpegPath`）、私有托管目录 `<dataDir>/bin`（桌面端由用户主动触发一键安装经 SHA-256 与 PE/ELF/Mach-O 校验的 GPL-3.0 FFmpeg `9.1` 归档，对应 `POST /api/v1/optimizer/ffmpeg/install` 与 `DELETE /api/v1/optimizer/ffmpeg`）、随 `momo` 同级目录、继承 `PATH` 以及各系统包管理器目录（在 Windows 下实时读取最新 HKCU/HKLM 注册表 `Path` 与 WinGet/Scoop/Chocolatey 目录，在 macOS/Linux 下自动检查 Homebrew 与标准安装目录）。

`ProbeEncoders` 通过并发运行真实的合成测试编码（`testsrc2=size=256x256:rate=10`，满足 NVIDIA NVENC 与 AMD AMF 的最低硬件分辨率要求；优先测试 10-bit `p010le` / `yuv420p10le`，自动回退硬件原生 8-bit `nv12` 或软件 `yuv420p`，并为 `av1_nvenc` 指定 `-rc vbr -cq`、为 `av1_amf` 指定 `-rc cqp -qp_i -qp_p`）以及 `libvmaf`、`ssim` 滤镜实跑（Windows 下隐藏子进程控制台窗口），核验候选硬件与软件编码器（`av1_nvenc`、`av1_qsv`、`av1_amf`、`libsvtav1`、`libaom-av1`）。预先查询 `ffmpeg -encoders` 仅用于快速跳过未编译的编码器——仅出现在列表中绝不视为可用，缺少驱动或硬件单元的编码器会在任务启动前被准确排除并保留脱敏后的双位深错误原因，且仅在 `ProbeReport.EncoderBitDepth10` 实测通过时才输出 10-bit 像素格式参数。在通过 `/peer/v1/av1/capabilities` 上报节点能力或导出 `GET /api/v1/diagnostics` 前，`ProbeReport.Redacted()` 会彻底剥离本机路径。

## 五阶段校验流水线

1. **分析与加锁（Analyze & Lock）**：在 `optimizer_jobs` 中获取文件级任务锁，自动跳过已是 AV1 编码的文件（不区分大小写匹配 `av1` 与 `av01`），并尊重 `field_locks` 中的单作品 `optimizer_keep_original` 保留原片锁。
2. **试编码（Trial Encode）**：按媒体库选定的画质档位（`visual_first`、`balanced` 或 `archival`）抽取代表性片段执行试编码。
3. **画质与体积节省门槛（Quality & Savings Gate）**：计算感知画质得分（具备 `libvmaf` 时测量 VMAF，否则如实采用并记录 `ssim`）并核对媒体库最低空间节省比例（默认 `20%`）。任一指标未达标即安全跳过，原文件分毫不动。
4. **完整编码（Full Encode）**：在同目录输出临时文件（`.momo-av1-tmp-*.mkv`），无损直拷全部音轨、字幕轨、章节与容器元数据（`-c:a copy -c:s copy`）。
5. **完整性校验与安全提交（Verify & Safe Commit）**：执行全片 FFmpeg 空解码完整性检查（`-v error -xerror -f null -`），复核轨道数量、时长、音画同步、多段 VMAF/SSIM 与最终节省率，计算输出文件 SHA-256，并记录 AV1 衍生谱系 `(origSHA, origSyncFileID)`（`SetMediaFileDerivedLineage`）以便 `MyGo-MediaCore/peersync` 在多机同步时识别替代关系：
   - `replace`（替换原文件）：先将原文件移入 `<媒体库根目录>/.momo-recovery/` 并在 `optimizer_recovery` 中记录 `orig_sha256`，随后才将校验无误的 AV1 文件原子移入原位。
   - `keep_both`（保留两个版本）：在原文件完全不动的前提下将新 AV1 文件一并注册入库。
   - `archive`（归档原文件）：提交前先将原文件移入 `<媒体库根目录>/.momo-archive/`（若配置了远端备份节点 `archive_node_id`，则先通过 `backup.ArchiveFileToPeer` 上传并在目标节点完成独立 SHA-256 校验与数据库提交后，才清理本机临时归档副本）。

## 原文件还原、崩溃自愈、作用域拆分与分布式工作节点

- **双向校验无损还原（`RestoreOriginal`）**：同时核对恢复区原文件的大小 / SHA-256（匹配 `orig_sha256`）与当前库中文件的哈希（匹配 `replaced_sha256`），拒绝覆盖任何无关文件，原子恢复原文件并清空 AV1 衍生谱系字段。
- **中断任务启动自愈（`RecoverInterrupted`）**：节点启动时结合磁盘文件 SHA-256 与 `media.db` 状态对账 `staging` 和 `orig_moved` 恢复日志——自动向前补完已提交的替换、安全回滚未提交的半成品、将存在路径冲突的记录保留为 `needs_attention` 供人工确认（绝不删除唯一原件），同时将意外中断的运行态任务标为 `failed` 并清理已挂载根目录下的残留 `.momo-av1-tmp-*` 临时文件。
- **保留期清理与手动永久删除**：`PurgeExpiredRecoveries` 仅在媒体库根目录已挂载且校验通过的 AV1 替换文件仍存在时清理过期的 `committed` 恢复原片（离线目录与 `needs_attention` 冲突项绝不自动清理）；`DeleteRecovery`（`DELETE /api/v1/optimizer/recoveries/{recoveryID}`）支持经界面两步确认后手动提前删除 `.momo-recovery/` 内的活跃恢复副本。
- **媒体库策略与本机资源限制分离**：
  - **媒体库层（`media.db` 中的 `optimizer_policies`，随 `Sync` 同步）**：启用开关、画质档位、`replace_mode`、`min_savings_pct`、`encode_locally` 以及允许协作的远端工作节点 ID 列表 `worker_node_ids_json`。
  - **本机设备层（`node.json`，永不同步）**：`AV1MaxThreads`、`AV1OnlyOnAC`、`AV1OnlyWhenIdle`（空闲不少于 5 分钟）与 `AV1MinFreeGB`（默认 `2 GB`）。本机正在播放视频时（`Node.IsPlaybackActive`），后台编码也会自动暂停让路。
- **分布式 AV1 协同工作节点**：已配对的在线电脑自动开放远端 AV1 算力协助（配对即启用 `can_av1 = 1`，移除设备后立即撤销），通过固定指纹双向 TLS 1.3（`/peer/v1/av1/{capabilities,jobs}`）承接远端试编码与完整编码任务，采用可续期租约、遵守工作节点本机线程限制与试编码门槛，并在回传后由发起节点执行端到端 SHA-256 与完整性复核后才正式入库。
