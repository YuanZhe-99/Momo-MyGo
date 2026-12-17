# 备份与用户数据同步

Momo MyGo 在相互信任的 PC 节点之间提供跨节点选择性备份（`internal/backup`）与基于逻辑操作日志的用户数据同步。

## 选择性备份模式

每条 `backup_rules` 规则将一个本地媒体库（`library_id`）绑定到一个已配对目标节点（`target_node_id`），支持五种模式：

| 模式 | 范围 |
|---|---|
| `index_only` | 仅同步轻量目录索引（不传输媒体文件） |
| `metadata_only` | 严格按单库裁剪的一致性 SQLite 元数据快照（仅含该库作品、版本、实体、锁定、审核、引用封面及可选授权用户数据；不含视频、其他未选中库、主机绝对路径或对端凭据） |
| `favorites` | 仅备份该媒体库中已收藏的作品 |
| `full` | 备份该媒体库中全部可用媒体文件 |
| `rule` | 按厂商/标签过滤条件、可选手动 `ManualMediaIDs` 列表、配额与限速执行选择性备份 |

## 非镜像安全与校验传输

备份严格**不是镜像同步**：

- 删除源端文件绝不会删除目标节点上的备份副本；仅当用户在该规则显式开启 `mirror_delete`、先通过 `PreviewMirrorDelete` 预览（源库根目录离线/未挂载时绝不返回候选）并手动确认 `ApplyMirrorDelete` 后，才会通过 `POST /peer/v1/backup/trash/{fileID}` 将副本移入目标节点 `<targetRoot>/.momo-trash/`（绝不直接硬删除）。
- 规则支持可选定时计划（`schedule_hours`，在 `SyncCycle` 中由 `RunScheduledBackups` 触发）、编辑、删除（保留远端备份文件）以及任务中心取消。
- `ArchiveFileToPeer` 通过证书固定双向 TLS 1.3 上传原文件并在目标节点独立校验实时 SHA-256，供 AV1 `OptModeArchive` 在清理本地暂存副本前确认远端归档完整。
- 文件传输通过受 `peer_library_permissions.can_backup = 1` 保护的双向 TLS 1.3 可断点续传暂存接口（`HEAD` / `PUT /peer/v1/backup/upload/{copyID}`）完成。
- 只有当接收端通过 `POST /peer/v1/backup/commit/{copyID}` 完成整文件 SHA-256 校验并在 `backup_copies` 中写入 `verified = 1` 后，该副本才算备份完成。
- 每个备份副本均记录 `origin_file_id`，防止节点间循环互备。

- **校验恢复**：`RestoreBackupCopy` 在不覆盖既有文件的前提下恢复已校验媒体副本；`RestoreMetadataBundle` 执行 `integrity_check`、`foreign_key_check` 与 v2 单库清单校验后恢复元数据备份（兼容旧版 v1 归档及不含 v9 列的旧版 v8 表结构），并将逻辑根槽位 `root://N` 重新绑定到目标库根目录。
- **本地归档导入导出与 `MOMOENC1` 加密**：`ExportMetadataBundle` 与 `ImportMetadataBundle`（`/api/v1/backup/metadata/{export,import}`）可将单个媒体库的脱敏 SQLite 元数据及引用资源（含演员头像）导出或恢复为 `.tar.gz`，默认绝不覆盖已有文件。提供口令时使用分块流式 AES-256-GCM 封装（`MOMOENC1`、16 字节盐值、PBKDF2-HMAC-SHA256 210,000 次迭代、1 MiB 帧、AAD 序号与尾帧绑定并拒绝尾部多余字节）。

## 恢复演练

`POST /api/v1/backup/drill`（`Node.RunRestoreDrill`）执行非破坏性恢复校验：

1. 通过 `VACUUM INTO` 将 `catalog.db`、`media.db` 与 `userdata.db` 导出到隔离临时目录并校验 `PRAGMA integrity_check`。
2. 通过 `GET /peer/v1/backup/verify/{copyID}` 对已备份副本抽样执行远端实时 SHA-256 校验。
3. 将结果写入 `restore_drills`，全程不修改活动数据库。

## 用户数据操作日志同步

用户私有状态（`userdata.db`）通过增量逻辑操作日志（`userdata_oplog`）同步，并按对端节点在 `userdata_peer_cursors` 中记录游标（`userdata.db` v4 同步记录 `pull_perm_version`、`pull_scope_hash` 与 `push_scope_hash`）：

- **双端对称授权作用域**：发送端（`PushUserdataToPeer`、`GET /peer/v1/userdata/ops`）在序列化发送前与接收端（`POST /peer/v1/userdata/push`、`SyncUserdataFromPeer`）在写入前均独立过滤每条操作。仅当作品位于已向该对端授予 `CanBrowse` 的非缓存本地库，或该对端在 `catalog_entries` 中处于活动共享状态时才允许同步——绝不因作品不存在而默认放行，且移动端 `offline_cache` 不会误判为未共享本地库。
- **跨页过滤与权限变化补发**：拉取与推送均可无停滞跨越 500 条以上全过滤记录；权限扩展或重新授权会触发作用域指纹 / `permVersion` 变化并执行幂等重放补发，避免历史记录永久遗漏。撤销节点时同步清理游标、离线缓存文件、封面缓存、元数据缓存及孤立的对端用户数据。
- **收藏**：显式取消收藏会写入墓碑记录（`value = "0"`），防止旧状态节点将已取消收藏的作品静默复活。
- **播放进度与观看历史**：严格按 `EditionID` 与 `rewatch_epoch` 记录，避免重看时盲目取最大进度，且不依赖多端设备时钟一致，同时幂等同步去重后的 `watch_history` 事件。
- **评分与自定义分类**：按逻辑序号与节点确定性合并，无冲突丢失；仅包含未共享作品的自定义分类不会泄露名称，直到包含授权作品后再同步。
