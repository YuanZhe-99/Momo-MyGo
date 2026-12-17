# 身份识别与三库存储

Momo MyGo 将**作品**（`MediaID`）、**版本**（`EditionID`）与**媒体文件**（`FileID`）严格分离，并通过三个物理独立的 SQLite 数据库（纯 Go `modernc.org/sqlite`，`CGO_ENABLED=0`）与本地 `assets/` 目录隔离数据。

## 标识与番号标准化

- 所有标识（`MediaID`、`EditionID`、`FileID`、`NodeID`、`LibraryID`）均为 32 位小写十六进制字符串，在 API 与节点边界通过 `identity.ValidID` 校验。
- `identity.ParseCode` 折叠全角 ASCII 字符、剥离括号标签与分段后缀（`-CD1`、`_pt2`），并将番号归入标准命名空间（`std`、`fc2`、`uncensored`、`local`）。
- 具备标准 `(namespace, normalizedCode)` 的作品通过 `identity.MediaIDForCode` 计算确定性 `MediaID`，使独立节点无需中心服务器即可去重合并；无番号文件分配随机 `MediaID`（`identity.NewLocalMediaID`）。
- 相同 `MediaID` 绝不代表相同时间轴：`identity.SameTimeline` 校验版本标识、剪辑类型、分段数与时长一致性。

## 三库隔离边界

| 数据库 | 存储内容 | 边界约束 |
|---|---|---|
| `catalog.db` | `catalog_entries`、`peer_cursors`、`node_seq`、`catalog_fts` | 仅保存身份与可用状态；不含片名、封面、简介或文件路径列 |
| `media.db` | `libraries`、`library_roots`、`works`、`field_locks`、`editions`、`media_files`、实体、`external_identities`、`peer_metadata_cache`、`works_fts` | 完整本地元数据；用户锁定字段优先于自动 Fetch/导入更新 |
| `userdata.db` | `favorites`、`edition_progress`、`watch_history`、`custom_lists`、`userdata_oplog` | 私有用户状态；进度严格按 `EditionID` 存储；取消收藏保留显式标记 |

## 默认存储位置

`config.DefaultDataDir(profile)` 通过 `os.UserConfigDir()` 解析节点数据目录（指定 `--profile <name>` 或 `MOMO_MYGO_PROFILE=<name>` 时目录名为 `Momo-MyGo-<profile>`）：

| 平台 | 默认 `<dataDir>/db/` 路径 |
|---|---|
| Windows | `%AppData%\Momo-MyGo\db\{catalog.db,media.db,userdata.db}` |
| macOS | `~/Library/Application Support/Momo-MyGo/db/{catalog.db,media.db,userdata.db}` |
| Linux | `$XDG_CONFIG_HOME/Momo-MyGo/db/`（默认 `~/.config/Momo-MyGo/db/`） |
| Android | `/data/user/0/com.yuanzhe.momomygo/files/.config/Momo-MyGo/db/` |

## 快照、目录重协调与撤销授权

- `Store.SnapshotAll` 使用 `VACUUM INTO` 生成三库一致性快照并对每个输出文件执行 `PRAGMA integrity_check`，绝不直接复制运行中的 `.db` 文件。执行待定表结构迁移（当前 `catalog.db` v2、`media.db` v9、`userdata.db` v4）前，`storage.Open` 会自动将现有三库快照备份至 `<dataDir>/upgrade-backup-pre-migrate/`。
- **本地导出与暂存恢复：** `Node.ExportLocalDBSnapshot`（`POST /api/v1/backup/snapshots/export`）通过 `VACUUM INTO` 导出完整三库；`Node.StageLocalDBRestore`（`POST /api/v1/backup/snapshots/restore`）先用 `storage.ValidateSnapshotDir` 校验快照完整性并向 `<dataDir>/upgrade-backup-pre-restore/` 写入安全备份，再暂存至 `<dataDir>/.pending-db-restore/`，由下次 `core.Open` 在打开 SQLite 句柄前经 `ApplyPendingDBRestore` 自动应用（避免 Windows 上活动 WAL 文件句柄占用）。
- 节点启动时（`core.Open`）调用 `Store.ReconcileCatalog`，通过一次批量扫描与 O(N) 内存比对自动修复 `media.db` 与 `catalog.db` 之间的漂移（5 万条记录耗时约 416 ms），并通过 `Store.PurgeExpiredCaches` 在启动与周期 `SyncCycle` 中回收过期的 `peer_metadata_cache` 与 `fetch_cache`。
- `Store.RevokePeer` 同时清理被撤销节点在 `catalog.db` 中的索引与游标、`media.db` 中的远程元数据缓存及离线缓存记录。
