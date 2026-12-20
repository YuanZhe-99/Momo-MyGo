# 对等同步、备份与用户数据同步

定向导出在发布前暂存并校验选定数据库。重导时如未选择用户数据，仅在成功后移除原隐私库。恢复保留本地字段锁和已审核的非空值。历史与续播分别比较版本，因此重看后迟到的旧会话仅记录一次，不回退当前进度。

Momo MyGo 提供「媒体库 × 电脑」对称对等同步（`MyGo-MediaCore/peersync`）、基于逻辑操作日志的用户数据同步（`MyGo-MediaCore/storage` / `MyGo-MediaCore/backup`）以及单库本地 `.tar.gz` 元数据快照导入导出，同时保留旧版选择性备份表（`backup_*`）。

## 对称对等同步（`Off | Stream | Sync`）

按 2026-12-17 确认的架构决策（`#12`），共享在 `peer_library_permissions` 中按 `(library, device)` 配置：

| 模式 | 设备类型 | 行为 |
|---|---|---|
| `off` | PC / 移动端 | 私有不共享；返回 `403`，不暴露索引、元数据或文件 |
| `stream` | PC / 移动端（手机端 `On` 映射为 `stream`） | 交换轻量索引（`catalog.db`）、按需元数据/封面、HTTP Range 播放与用户数据同步；不复制视频文件 |
| `sync` | 仅 PC（移动端拒绝，返回 `400` / `ErrMobileSyncUnsupported`） | 需**双方同意**（双方均设为 `sync`，否则停留 `awaiting_peer`）；基于拉取并配合 `POST /peer/v1/sync/notify` 唤醒；同步媒体文件、伴随文件、元数据、封面/头像、字段锁、版本、非本机待审核项、库策略/整理模板与用户数据 |

- **逻辑身份与本地主键：** 本地 `library_id` 与 `file_id` 保持不变。同步媒体库通过 `sync_group_id` 与 `remote_library_id` 关联；文件通过 `media_files.sync_file_id`（32 位十六进制）关联。同步副本以一等 `FileRoleOriginal` 或 `FileRoleAV1Derivative` 入库（绝非 `FileRoleBackupCopy`）。同步下载与恢复区还原的记录通过单事务（`AddMediaFileWithSyncMeta`）原子提交 `media_files` 与 `sync_file_id`、版本号及 `sync_seq`，避免并发拉取变更流读到临时的 `file_id` 派生 `sync_file_id`。
- **拉取传输与本机限制：** 每个节点是自身磁盘与数据库的唯一写入者。下载采用 **8 MiB 分块 `Range` 拉取**（每块 60 秒超时，暂存至 `.momo-staging/` 并校验全量 SHA-256 后提交）。本机选项保存在 `node.json`（绝不同步）：`SyncDeleteRecoveryDays`（`0`、`7`、默认 `14`、`30`）、`SyncPauseWhilePlaying`（默认 `true`，分块间检查 `Node.IsPlaybackActive()`）与 `SyncRateLimitBps`（`0` = 不限速）。
- **降级与撤权安全：** 从 `sync → stream/off` 或撤销节点授权时，已同步到本地的视频文件完整保留，同时清理受保护缓存、游标与 `offline_cache` 副本，并立即对后续请求返回 `403`。协议 v1 对端自动降级为 `stream`（`EffectiveSyncModeForProtocol`）。

## 整理零重复下载（`#19`）与已有副本去重（`#20`）

- **整理传播（`#19`）：** 文件按 `sync_file_id` 与内容哈希追踪而非相对路径。整理移动与撤销通过 Lamport 时钟递增 `(path_rev, path_node)`（严格按 `(rev, nodeID)` 降序决胜）并发送 `files` 唤醒；已持有该文件的对端通过 `MyGo-MediaCore/safefs` 执行 **0 字节本地原子移动**。
- **交换环、大小写重命名与跨 OS 路径：** 多文件交换环（如 `a.mkv ↔ b.mkv`）经 `sync_move_journal` 执行并在启动时自动恢复（`RecoverMoveJournal`）。大小写不敏感文件系统上的纯大小写重命名在 `safefs.LinkOrMoveNoOverwrite` 中通过同目录临时文件两步完成。传入的 NFC 正斜杠 `relPath` 经 `safefs.ValidateRelPathForOS` 校验；系统非法路径（如 Windows 保留字符/设备名）及不同文件的同路径撞名绝不覆盖，而是写入本机 `review_items`（`sync_path_conflict`），不阻塞同批其余文件。
- **已有独立副本去重（`#20`）：** 两台已各自索引相同文件的 PC 先交换 `(size, fast_hash)`（`POST .../fingerprint-index`），仅对候选文件按需请求全量 SHA-256（`POST .../hashes`，每批 `<= 50`）。校验一致的副本按可交换 `min()` 格点统一（`NamespaceLocal` 取 `min((media_id, edition_id))`）并本地重命名，**传输 0 字节**。大小与首尾相同但中间不同的文件会因 SHA-256 不匹配而保持独立。增量拉取若在目标路径遇到已索引且字节完全相同但 `sync_file_id` 不同的文件，同样沿用可交换 `min()` 决胜规则，确保并发同步收敛而非互换 ID。

## 删库与路径异常暂停保护（`#21`）

- **故障零墓碑：** 删除已同步媒体库，或遇到根目录缺失、非目录、权限错误、I/O 错误、`.momo-root-id` 标记不匹配、空挂载点（`priorAvailable >= 1` 时无非系统垃圾条目）或批量删除阈值（`prior >= 10 && vanished*2 >= prior` 或 `prior >= 3 && vanished == prior`，且 0 个子目录遍历错误）时，**发射零条 `sync_file_tombstones`**，绝不删除磁盘视频文件。
- **持久化 `paused_warning` 与 `423 Locked`：** 保护状态写入 `sync_library_guards`（对 `libraries` 不设 `ON DELETE CASCADE` 外键，并快照 `peer_bindings_json`，使离线对端重连后仍能收到 `library_removed`）。受影响节点暂停该库的双向同步，对已授权/快照对端返回带 `GuardPayload` 的 `HTTP 423 Locked`（陌生节点返回 `403`），并推送 `POST /peer/v1/sync/guard`。其余健康链路（如 `B ↔ C`）不受影响。
- **仅允许手动恢复：** 同步**绝不**在重启、重连或磁盘重新挂载后自动恢复。用户须显式调用 `ResumeLibrarySync`（重新检查 `CheckRootHealth`；支持 `NewRootPath`、`AcceptEmptyRoot`、`AcceptMassDelete`；仍异常或未确认返回 `409`）、`ResolveRemovedLibrary`（`unlink` 或 `rebind`，均保留远端文件）或单方 `UnlinkPeerLibrary`。

## 首次同步策略（`#22`）与异编码匹配（`#23`）

- **显式首次计划（`#22`）：** 新建 `sync` 关联（或 `rebind` 后）若双方均有在线文件（`initial_dedup_done == 0`），状态停留在 `awaiting_initial_plan`（任一方为空则自动以 `merge` 启动）。`PlanInitialSync` 以只读方式运行（30 分钟 TTL、示例仅含 basename 且上限 50、附带恢复区保留天数），并与执行阶段共用同一套 1 对 1 匹配器：
  - `merge` *（默认）*：相同文件 0 字节关联，路径差异按 `(path_rev, path_node)` 胜出方本地重命名，双向补传缺失文件，合并元数据/用户数据，零删除独有文件。
  - `baseline_local` / `baseline_remote`：匹配文件的路径、模板、策略与共享作品元数据向基准方对齐；非基准方多余文件移入其本地 `.momo-recovery/sync/`（`reason = 'baseline_prune'`，遵守 `SyncDeleteRecoveryDays`）并记录墓碑；用户数据仍经 `userdata_oplog` 合并。`/peer/v1` 线缆协议使用规范化 `{initialMode: "merge"|"baseline", baselineNodeId}`。
  - `StartInitialSync` 在双端复核过期时间与 `planHash`（预览后清单漂移返回 **`409 plan_stale`**；`ComputeManifestHash` 排除懒计算的 `content_hash` 以免误报漂移）。完成后置 `initial_dedup_done = 1` 并转入常规对称同步。
- **四层匹配器与 AV1 谱系（`#23`）：** `peersync/dedup.go` 按以下顺序执行确定性匹配：
  1. **第一层 — 精确 SHA-256（`#20`）：** 0 字节关联。
  2. **第二层 — 已知 AV1 衍生谱系：** 通过 `derived_from_sha256`（主）或 `derived_from_sync_file_id`（次）匹配，且要求原片哈希在 AV1 一侧已不再在线（保留 `OptModeKeepBoth` 双版本独立性）。将对端原片移入 `.momo-recovery/sync/`（`reason = 'superseded_by_encode'`）。
  3. **第三层 — 独立替代编码：** 将通过 `identity.SameReencode` 的未匹配文件归入同一 `Work` + `Edition`（按时长差、体积差、ID 确定性排序），并执行 5 种 `encodeDiffPolicy` 之一（`prefer_local`/`prefer_remote` 在线缆上规范化为 `encodeDiffPolicy: "prefer_node"` + `encodeWinnerNodeId`）：
     - `keep_each_local` *（`merge` 默认，0 B）*：通过 `sync_deferred_ops`（`reason = 'encode_diff_keep_local'`）跳过下载，排除出 `conflict_count` 与到期重试，直至用户更改策略。
     - `prefer_av1`：仅当恰有一侧为 `av1`/`av01` 时传输 AV1 并将另一侧移入恢复区（`reason = 'encode_diff_prune'`）；否则回退 `keep_each_local` 并写入 `review_items`（`kind = 'encode_diff'`）。
     - `prefer_local` / `prefer_remote`：传输选定一侧，将另一侧移入恢复区（`reason = 'encode_diff_prune'`）。
     - `keep_both`：双端互传并保留在同一 `Edition` 下（同路径撞名仍进入 `sync_path_conflict`）。
  4. **第四层 — 独有未匹配文件：** 按选定的首次同步模式处理。
- **恢复区保留与手动删除：** 远端删除与裁剪副本移入 `<libraryRoot>/.momo-recovery/sync/` 并记入 `sync_recovery`（`Off / 7 / 14 / 30d`）。`RestoreSyncRecovery` 以 `content_rev = deleted_rev + 1` 复活文件。`PurgeExpiredRecoveries` 跳过未挂载根目录；`DeleteSyncRecovery`（`DELETE /api/v1/sync/recoveries/{recoveryID}`）与 `DeleteAllSyncRecoveries`（`POST /api/v1/sync/recoveries/delete-all`，可按 `libraryId` 与 `reason` 筛选）支持用户在界面二次确认后，于到期前永久删除严格位于 `.momo-recovery/` 内的活跃条目（`ListSyncRecoveries` 支持 `state = "active"`），跳过离线根目录（`ErrRootOffline` / `409`），将行状态标为 `deleted` 并保留 `sync_file_tombstones` 以防止对端重新下载。保留为 `0` 时仅在 `(size, fast_hash)` 未变化时直接删除。删除记录单独存放在 `sync_file_tombstones`（与 `media_files` 分离以便路径复用）。

## 本地快照导入导出与旧版选择性备份

- **单库 `.tar.gz` 快照与加密（`MOMOENC1`）：** `ExportMetadataBundle` 与 `ImportMetadataBundle`（`/api/v1/backup/metadata/{export,import}`）导出并恢复单个媒体库的脱敏 SQLite 元数据与引用资源（含演员头像），默认不覆盖已有文件。提供密码时使用分块流式 AES-256-GCM 封装（`MOMOENC1`、16 字节盐、PBKDF2-HMAC-SHA256 210,000 次迭代、1 MiB 帧）。
- **旧版选择性备份（`backup_*`）：** `media.db` v10 零清空保留现有 `backup_rules`、`backup_copies`、`backup_metadata_snapshots` 与 `restore_drills` 表（`index_only`、`metadata_only`、`favorites`、`full`、`rule`）。旧版备份维持非镜像删除保护（可选 `PreviewMirrorDelete` / `ApplyMirrorDelete` 移入 `.momo-trash/`）、可续传 `HEAD`/`PUT`/`POST /commit` SHA-256 校验（`can_backup = 1`）、面向 `OptModeArchive` 的 `ArchiveFileToPeer`、`RestoreBackupCopy` / `RestoreMetadataBundle` 与 `RunRestoreDrill`（`VACUUM INTO` + `PRAGMA integrity_check` + 远端 SHA-256 抽检）。

## 用户数据操作日志同步

用户状态（`userdata.db`）通过 `userdata_oplog` 增量逻辑操作同步，并在 `userdata_peer_cursors` 按节点追踪（`pull_perm_version`、`pull_scope_hash`、`push_scope_hash`）：

- **对称授权范围：** 发送端与接收端在序列化前与应用前均逐条过滤。仅当作品属于已向对端授权（`stream`/`sync`）的本地非缓存库，或正由该对端在 `catalog_entries` 中发布时才放行。
- **3-PC 传递重放与回声抑制：** `ApplyPeerUserdataOps` 以 `(logical_rev, device_id)` 保护 `ON CONFLICT(event_id) DO UPDATE`（同时保留 `watch_history.deleted` 防止删除被复活），并将每条胜出的远端操作按原始 `device_id`、`logical_rev` 与 `created_at` 重新追加至 `userdata_oplog`，确保 `A ↔ B ↔ C` 无环收敛。出站分页（`handleUserdataOps` 与 `PushUserdataToPeer`）通过 `UserdataOpsSinceExcluding` 抑制对端自身操作回声，并跨过 `>500` 条被过滤操作推进游标。
- **收藏、进度、观看历史与片单：** 取消收藏写入显式墓碑（`value = "0"`）。进度按 `EditionID` 与 `rewatch_epoch` 键控。观看历史按设备在 30 分钟窗口内合并并同步删除墓碑（`watch_history` 操作）。评分与自定义片单按逻辑序号与节点决胜规则合并；仅含未共享库条目的片单在加入已授权条目之前不予发送。
