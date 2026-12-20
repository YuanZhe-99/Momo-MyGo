# 身份模型与存储

`media.db` 第 18 步迁移追加独立下载授权和[本机下载表](downloads.md)。原有身份、版本及文件关联保持不变。

宿主提供 `momo:work:v1:` 和 `momo:root:v1:` 前缀。重复文件 v1 接口沿用 `cutProfile` 与 `Censor`。从 3/16/5 三库升级时保留随机 ID、关联、进度、字段锁与根目录标记。媒体库 v17 迁移新增 `works.domain_meta_json`（默认 `{}`）及版本和文件的 `unit_kind` / `unit_index`（默认 `feature` / `0`）。`WorkFilter.HasFilesOnly` 仍须显式开启。已有安装执行待处理迁移前必须生成并校验 `VACUUM INTO` 快照。升级失败时回滚整套数据库，升级中断则在下次打开时凭 `db/.schema-upgrading` 恢复。

Momo MyGo 将**作品**（`MediaID`）、**版本**（`EditionID`）与**媒体文件**（`FileID`）分离，并将数据隔离在三个物理 SQLite 数据库（`modernc.org/sqlite`，纯 Go，`CGO_ENABLED=0`）以及本地 `assets/` 目录中。

## 标识符、番号标准化与重编码匹配

- 每个 ID（`MediaID`、`EditionID`、`FileID`、`NodeID`、`LibraryID`、`SyncFileID`）都是 32 位小写十六进制字符串，在 API 与对等边界经 `identity.ValidID` 校验。
- **`avidentity.ParseCode`（`#24`）：** 折叠全角 ASCII 字符，采用 ASCII 非字母数字边界（不使用 `\b`，使 `_` 正确分隔词元），优先匹配带分隔符番号再匹配紧凑番号，先屏蔽括号内容并在未命中时回退至完整折叠文本，并归入规范命名空间（`std`、`fc2`、`uncensored`、`local`）。带分隔符标准番号支持 **2–8 位数字**（如 `XX-1234565`，以及 `XXX-AV-12345`、`MKBD-S123`、`H4610-KI1234`（最多 10 位字母）、`SKY-HD-123`（`SKYHD-123`）、`HEYZO_HD_1234`、`S-CUTE-123`、`KIN8TENGOKU-1234` 等无码/多段形式）；Unicode 连字符变体（`‐`、`‑`、`‒`、`―`、`−`）均折叠为 `-`；紧凑番号保持 3–6 位（跳过 `VR180`/`VR360`/`MKX200`）。`WWW`/`HTTP`/`HTTPS` 无条件拒绝，且紧跟 `.` 之后的常见域名后缀（`COM`、`NET`、`ORG`、`XYZ`、`TOP`、`VIP`、`INFO`、`CC`、`CN`、`JP`、`ME`、`IO`、`GG`、`LA`、`CO`，如 `site.com-01`、`site.org-01`）会被跳过，既避免站点前缀误匹配，也保留 `ORG-101` 等独立厂牌前缀。紧跟数字的无分隔多字母后缀（如 `UC`、`CU`、`CH`、`RM`、`VR`、`FHD`、`UHD`、`SUB`、`ENG`、`JPN`、`HEVC`、`AVC`、`RAW`、`CD1..9`、`PT1..9`、`PART1..9`、`Uncensored`、`UncensoredLeak`、`Leak`、`Leaked`、`Decensored`、`Uncut`）与单字母后缀同样受支持，`ParseCodeFromRelPath` 在文件名无番号时向上遍历祖先目录直至库根目录，且 `isMediaExt` 同步覆盖 `.flv`、`.rmvb`、`.vob`、`.mpg`、`.mpeg`、`.3gp`。命中规范番号后，`ParseCode` 在重复分隔符（`-`、`--`、`_`、`__`、`_-`、`.`、空白）后提取尾部分段编号：包括显式 `(?:cd|disc|part|pt)` 与裸数字后缀 `1..99` 或 `(2)`（含紧邻 `_C`/`-C`/`_UC`/`_4K` 等尾部标签的情况），同时不误判日期番号第二段（`010123-001`）、年份（`-2024`）、分辨率、帧率、编码或字幕/有码标记。`FormatPartTag` 输出规范 `cd1`、`cd2` 等标签。
- 拥有可识别 `(namespace, normalizedCode)` 的作品生成确定性 `MediaID`（`identity.MediaIDForCode`），使独立节点无需中心服务器即可去重。未匹配本地文件获得随机 `MediaID`（`identity.NewLocalMediaID`）。
- **时间轴与同剪辑替代编码匹配（`#23`）：**
  - `TimelineToleranceMs(aMs, bMs)` 返回 `clamp(min(aMs, bMs)/200, 5000, 30000)`（较短时长的 0.5%，限定在 `[5 s, 30 s]`）。
  - `ExtractCutProfile` 提取 `CutProfile{Variant, Cut, Projection}`（先剥离已匹配番号并保留紧邻后缀如 `UC`/`UncensoredLeak`/`RM`/`VR`，避免 `VR-001`/`DC-001`/`SP-042` 误触发；`-C`/`-CH`/`-SUB` 等中文字幕标记留空，同时识别 `UncensoredLeak`、`無碼`、`流出`、`無修`、`破壞`、`破壊`、`去碼`、`歩兵` 等复合与简繁日文标记，严格区分 `uncensored`/`decensored`/`reduced_mosaic`/`directors_cut`/`vr`/`3d`）。`ExtractReleaseTraits` 提取不影响时间轴等价性的补充标记（`ReleaseTraits{Special, ChineseSub}`），用于版本标签（`Uncensored Leak`）与界面徽章。`CutKindForProfile` 映射至 `CutDirectorsCut`、`CutUncut`、`CutOther` 或 `CutStandard`。
  - `NormalizeLocalStem` 规范化无番号 `NamespaceLocal` 文件名，移除括号标签与分隔的编码/分辨率/音频/字幕/容器词元，拒绝少于 3 个字符或泛化名称（`video`、`movie`、`clip`、`sample` 等）。
  - `SameReencode(a, b FileIdentity)` 要求双方时长 `> 0`、`PartNumber` 与归一化 `PartCount` 相等、`CutKind` 兼容、`ExtractCutProfile` 严格相等、归属同一作品（`MediaID` 或非空 `NormalizeLocalStem`），且时长差在 `TimelineToleranceMs` 内。
  - `SameTimeline(a, b Edition)` 采用 `TimelineToleranceMs`，并在双方版本标签均非空时比对 `ExtractCutProfile`。
- **AV1 衍生谱系：** `identity.MediaFile` 与 `media_files` 在 `replace`/`archive`/`keep_both` 中记录 `derived_from_sha256` 与 `derived_from_sync_file_id`（附部分索引 `idx_media_files_derived_sha`），并在 `RestoreOriginal` 与回滚时清除。

## 三库隔离

所有架构迁移均为**增量、零清空**，当前版本为 `catalog.db` **v3**、`media.db` **v18**、`userdata.db` **v5**。

| 数据库 | 当前版本与内容 | 边界契约 |
|---|---|---|
| `catalog.db` | **v3：** `catalog_entries`（+`sync_group_id`）、`idx_catalog_node_lib`、`idx_catalog_sync_group`、`peer_cursors`、`node_seq`、`catalog_fts` | 仅存身份与可用性；零片名、封面、简介或文件路径列（`TestCatalogSchemaBoundary`） |
| `media.db` | **v18** · `libraries`（+同步/模板/Fetch/策略列、`organize_confirmed`、`organize_confirm_changes`、`unknown_year_label`、`missing_code_folder`、`part_format`）、`library_roots`（+标记列）、`works`（+`metadata_node`、`sync_seq`、`idx_works_cover_asset`、`domain_meta_json`）、`work_field_revs`、`field_locks`、`editions`、`review_items`、`studios`（+`logo_asset`）、`performers`（+`avatar_rev`、`avatar_node`）、`media_files`（+同步列、`fast_hash`、`missing_streak`、`derived_from_sha256`、`derived_from_sync_file_id`）、`sync_file_tombstones`、`media_sidecars`、`sync_seq_counters`、`paired_peers`（+`device_kind`、`addresses_json`）、`peer_library_permissions`（+同步列、`can_download`）、`download_tasks`、`download_outbox`、`download_targets`、`download_files`、`sync_peer_library_state`、`sync_deferred_ops`、`sync_recovery`、`sync_move_journal`、`sync_library_guards`（无指向 `libraries` 的外键）、`library_fetch_providers`、`library_fetch_field_priorities`、`optimizer_policies`（+`encode_locally`、`worker_node_ids_json`、`policy_rev`、`policy_node`）、完整保留的旧版 `backup_*` / `restore_drills`、`works_fts` | 用户锁定字段优先于自动 Fetch、导入和同步。定向元数据导出排除本机传输、授权、同步状态、恢复记录、日志和保护表。 |
| `userdata.db` | **v5：** `favorites`、`edition_progress`、`watch_history`（+`deleted`、`logical_rev`、`updated_at`、`idx_watch_history_dev_played`）、`custom_lists`、`userdata_oplog`、`userdata_peer_cursors` | 私有用户状态；进度严格按 `EditionID` 键控；显式取消收藏与观看历史删除墓碑 |

## 观看历史合并与 3-PC 传递重放

- `userdata.db` v5 迁移通过 `LEAD` 按设备合并 30 分钟内连续的历史观看行（排除 `imp:%` 导入行），并新增 `deleted`、`logical_rev` 与 `updated_at`。
- `RecordEditionProgress` 委托给 `RecordEditionProgressWithOpts`：未变更时提前跳过（除非 `ForceFlush`）；在 1,800 秒内合并至同一 `(device_id, media_id, edition_id)` 最新未删除 `watch_history` 行（排除 `imp:%` 并递增 `logical_rev`）；防止同次播放快速拖动误增 `rewatch_epoch`/`play_count`；将 `userdata_oplog` 写入节流至首次记录、完播/重看/`play_count` 变化、新会话、`ForceFlush`、`|delta| >= 15 s` 或 `dt >= 30 s`。
- `ListWatchHistory` 过滤 `deleted = 0`；`DeleteWatchHistoryEntry` 与 `ClearWatchHistory` 写入墓碑与 `watch_history` 操作日志。`ApplyPeerUserdataOps` 以 `(logical_rev, device_id)` 保护更新（绝不在 `edition_progress` 心跳中复活 `deleted = 1` 行），并按原始 `device_id`/`logical_rev`/`created_at` 重新追加胜出远端操作以实现 3-PC 传递重放；`UserdataOpsSinceExcluding` 抑制出站回声。

## 默认存储位置

`config.DefaultDataDir(profile)` 通过 `os.UserConfigDir()` 解析节点数据目录（指定 `--profile <name>` 或 `MOMO_MYGO_PROFILE=<name>` 时目录名为 `Momo-MyGo-<profile>`）：

| 平台 | 默认 `<dataDir>/db/` 路径 |
|---|---|
| Windows | `%AppData%\Momo-MyGo\db\{catalog.db,media.db,userdata.db}` |
| macOS | `~/Library/Application Support/Momo-MyGo/db/{catalog.db,media.db,userdata.db}` |
| Linux | `$XDG_CONFIG_HOME/Momo-MyGo/db/`（默认 `~/.config/Momo-MyGo/db/`） |
| Android | `com.yuanzhe.momomygo` 下的 `<filesDir>/Momo-MyGo/db/`。MyGo 将 `XDG_CONFIG_HOME` 设为应用的 `filesDir`。 |

在媒体库处于 `index_only` 模式或尚未完成首次成功应用整理计划（`organize_confirmed = 0`）期间，封面、人物头像与厂牌 Logo 均缓存在 `<dataDir>/assets/`。当用户通过 `ApplyLibraryOrganizePlan` 正式进入整理模式（`SidecarsInLibrary()`）后，每部作品的 `<stem>.nfo` 与 `<stem>-poster.<ext>` 会写入其主视频文件旁，并在完成 SHA-256 校验且确认不再被任何人物/厂牌、只读/未确认媒体库或未迁移作品引用后删除 `<dataDir>/assets/` 内的封面副本。`Store.ResolveAssetPath`（供 `Node.CoverAssetPath` 与元数据快照导出使用）会在 `<dataDir>/assets/` 缺失时透明回退至受根目录边界保护的伴随封面，不在 `works.cover_asset` 中存储宿主绝对路径。

## 快照、重协调与撤权

- `Store.SnapshotAll` 使用 `VACUUM INTO` 生成三库一致性备份并对每个输出文件执行 `PRAGMA integrity_check`；绝不直接复制运行中的 `.db` 文件。在执行待定架构迁移前，`storage.Open` 运行 `backupExistingBeforeMigrate` 写入 `<dataDir>/upgrade-backup-pre-migrate/`，采用单连接非 `query_only` 模式打开源库（`sqliteDSN(p, false)`，对源库零写入）以确保 SQLite `VACUUM INTO` 成功执行。
- **本地导出与暂存恢复：** `Node.ExportLocalDBSnapshot`（`POST /api/v1/backup/snapshots/export`）经 `VACUUM INTO` 导出全部三库。`Node.StageLocalDBRestore`（`POST /api/v1/backup/snapshots/restore`）通过 `storage.ValidateSnapshotDir` 校验，先在 `<dataDir>/upgrade-backup-pre-restore/` 保存安全备份，再暂存至 `<dataDir>/.pending-db-restore/`，由 `core.Open` 在打开 SQLite 句柄前通过 `ApplyPendingDBRestore` 应用。`Node.DeleteLocalDBSnapshot`（`DELETE /api/v1/backup/snapshots/{name}`）与 `Node.PruneLocalDBSnapshots`（`POST /api/v1/backup/snapshots/prune`）仅删除 `<dataDir>` 下经严格校验的单段 `upgrade-backup-*` 目录（拒绝符号链接与路径穿越）。
- 启动时 `Store.ReidentifyUncodedWorks` 对无番号作品（排除 `pending` 待审核项及已锁定 `"code"` 的作品）执行纯数据库快速扫描，若同一作品的 `media_files.rel_path` 一致命中单个规范 `(namespace, code)`，则经 `Store.ReassignWorkIdentity` 无损迁移（先更新 `editions` 与 `media_files` 再更新 `external_identities`，使带非空 `edition_id` 的 Peach/Jellyfin 导入记录也能通过 `trg_ext_id_edition_upd` 触发器，并通过 `PRAGMA defer_foreign_keys = ON` 与 `RemapUserdataIDs` 保留元数据、封面、关系、锁定、版本、`file_id`、同步墓碑/恢复记录与用户数据）。`UpsertWork` 对非用户来源遵守 `"code"` 字段锁。`Store.CanonicalizeCodedWorks` 合并任何 `media_id` 与 `identity.MediaIDForCode` 不一致的漂移已编目作品（含历史 `namespace = "local"` 行与跨命名空间重复），`Store.ConsolidateAllMultiPartWorks` 与 `Store.ConsolidateMultiPartEditions` 回填缺失的 `part_number` 并将兼容的同剪辑多分段版本合并为单个 `CutSegmented` 版本，`Store.MergeWorks` 提供显式无损手动合并。随后 `Store.ReconcileCatalog` 通过 O(N) 批量差异修复 `media.db` 与 `catalog.db` 漂移（将 0 个 `media_files` 的本地目录行标为删除并同步 `sync_group_id`）；`DeleteMediaFile` 在移除最后一个文件时调用 `MarkLocalCatalogDeleted`；`CleanupStaleRunningTasks` 清理残留运行态任务；`UpdateTask` 在传入 `progress_pct < 0` 时保留原进度。`Store.RevokePeer` 彻底清理被撤权节点的目录条目、游标、元数据缓存与离线缓存记录。
