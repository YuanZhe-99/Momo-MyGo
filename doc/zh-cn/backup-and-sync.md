# 备份与用户数据同步

Momo MyGo 在相互信任的 PC 节点之间提供跨节点选择性备份（`internal/backup`）与基于逻辑操作日志的用户数据同步。

## 选择性备份模式

每条 `backup_rules` 规则将一个本地媒体库（`library_id`）绑定到一个已配对目标节点（`target_node_id`），支持五种模式：

| 模式 | 范围 |
|---|---|
| `index_only` | 仅同步轻量目录索引（不传输媒体文件） |
| `metadata_only` | 仅同步一致性 SQLite 快照与元数据（不传输视频） |
| `favorites` | 仅备份该媒体库中已收藏的作品 |
| `full` | 备份该媒体库中全部可用媒体文件 |
| `rule` | 按厂商/标签过滤条件、配额与限速执行选择性备份 |

## 非镜像安全与校验传输

备份严格**不是镜像同步**：

- 删除源端文件绝不会删除目标节点上的备份副本。
- 文件传输通过受 `peer_library_permissions.can_backup = 1` 保护的双向 TLS 1.3 可断点续传暂存接口（`HEAD` / `PUT /peer/v1/backup/upload/{copyID}`）完成。
- 只有当接收端通过 `POST /peer/v1/backup/commit/{copyID}` 完成整文件 SHA-256 校验并在 `backup_copies` 中写入 `verified = 1` 后，该副本才算备份完成。
- 每个备份副本均记录 `origin_file_id`，防止节点间循环互备。

## 恢复演练

`POST /api/v1/backup/drill`（`Node.RunRestoreDrill`）执行非破坏性恢复校验：

1. 通过 `VACUUM INTO` 将 `catalog.db`、`media.db` 与 `userdata.db` 导出到隔离临时目录并校验 `PRAGMA integrity_check`。
2. 通过 `GET /peer/v1/backup/verify/{copyID}` 对已备份副本抽样执行远端实时 SHA-256 校验。
3. 将结果写入 `restore_drills`，全程不修改活动数据库。

## 用户数据操作日志同步

用户私有状态（`userdata.db`）通过增量逻辑操作日志（`userdata_oplog`）同步，并按对端节点在 `userdata_peer_cursors` 中记录游标：

- **收藏**：显式取消收藏会写入墓碑记录（`value = "0"`），防止旧状态节点将已取消收藏的作品静默复活。
- **播放进度**：严格按 `EditionID` 与 `rewatch_epoch` 记录，避免重看时盲目取最大进度，且不依赖多端设备时钟一致。
- **评分与片单**：按逻辑序号与节点确定性合并，无冲突丢失。
