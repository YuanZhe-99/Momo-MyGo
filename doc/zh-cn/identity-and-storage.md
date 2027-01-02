# 身份模型与三库存储

Momo MyGo 将**作品（Work，`MediaID`）**、**版本（Edition，`EditionID`）**与**媒体文件（MediaFile，`FileID`）**三层严格分离，并将持久化状态隔离在三个独立的纯 Go SQLite 数据库（`modernc.org/sqlite`，`CGO_ENABLED=0`）与本地 `assets/` 资源目录中。进程启动时，`internal/momo/avidentity` 注册固定域前缀（`momo:work:v1:`、`momo:root:v1:`、`momo-pair-v1:`、`MOMOENC1`），保证跨版本升级与跨设备配对时的标识符及归档格式完全兼容。

## 标识符、番号标准化与重编码匹配

- **定长十六进制 ID**：所有核心标识符（`MediaID`、`EditionID`、`FileID`、`NodeID`、`LibraryID`、`SyncFileID`）均为 32 位小写十六进制字符串，并在本地 API 与节点通信入口统一校验（`identity.ValidID`）。
- **番号标准化（`avidentity.ParseCode`）**：自动折叠全角 ASCII 字符与各类 Unicode 连字符（`‐`、`‑`、`‒`、`―`、`−` → `-`），按非字母数字边界切分词元（使 `_` 能干净分隔字段），优先匹配带分隔符番号再回退紧凑番号，并支持先屏蔽括号标签再回退全串解析，最终归入规范命名空间（`std`、`fc2`、`uncensored`、`local`）：
  - 带分隔符标准番号及多段番号支持 **2–8 位数字**与最长 10 位字母前缀（覆盖 `XXX-AV-12345`、`MKBD-S123`、`H4610-KI1234`、`SKY-HD-123` → `SKYHD-123`、`HEYZO_HD_1234`、`S-CUTE-123`、`KIN8TENGOKU-1234` 等形式）；紧凑番号限制为 3–6 位数字并跳过摄影规格标记（`VR180`、`VR360`、`MKX200`）。
  - 无条件拒绝 `WWW`、`HTTP`、`HTTPS`，并自动跳过紧跟在点号后的域名后缀（`COM`、`NET`、`ORG`、`XYZ`、`TOP`、`VIP`、`INFO`、`CC`、`CN`、`JP`、`ME`、`IO`、`GG`、`LA`、`CO`，如 `site.com-01`），避免网址前缀干扰解析，同时完整保留 `ORG-101` 等合法独立厂家前缀。
  - 自动剥离紧贴数字尾部的单字母与多字母附加标记（`UC`、`CU`、`CH`、`RM`、`VR`、`FHD`、`UHD`、`SUB`、`ENG`、`JPN`、`HEVC`、`AVC`、`RAW`、`CD1..9`、`PT1..9`、`PART1..9`、`Uncensored`、`UncensoredLeak`、`Leak`、`Decensored`、`Uncut`），并从尾部提取多分段序号（`cd1`、`part2`、`(2)` 或分隔符后的 `1..99`），不会误判日期码、年份、分辨率、帧率或编码标签。当文件名仅含分段号或通用词干时，`ParseCodeFromRelPath` 会沿父目录向上回溯至媒体库根目录提取番号。
- **确定性 `MediaID` 与本地随机 `MediaID`**：识别出规范 `(namespace, normalizedCode)` 的作品派生确定性 `MediaID`（`identity.MediaIDForCode`），使各独立节点无需中心服务器即可对同一作品自动去重；未识别番号的 `local` 文件分配随机 `MediaID`（`identity.NewLocalMediaID`），并通过 `NormalizeLocalStem` 剥离括号与技术标签（过滤少于 3 个字符或 `video`、`movie`、`clip`、`sample` 等泛化名称）以支持本地同片重编码配对。
- **时间轴、剪辑特征与同剪辑异编码匹配**：
  - `TimelineToleranceMs(aMs, bMs)` 按 `clamp(min(aMs, bMs)/200, 5000, 30000)` 计算容差（取较短时长的 `0.5%`，限制在 `5–30 秒` 之间）。
  - `ExtractCutProfile` 先剥离已匹配的番号再提取 `CutProfile{Variant, Cut, Projection}`（避免 `VR-001`、`DC-001`、`SP-042` 等番号前缀误触发剪辑属性），严格区分 `uncensored`、`decensored`、`reduced_mosaic`、`directors_cut`、`vr`、`3d` 等版本差异；同时由 `ExtractReleaseTraits` 独立提取不影响时间轴等价性的附加特征（`ReleaseTraits{Special, ChineseSub}`），供界面徽标与 `{Subtitle}` 整理模板使用。
  - `SameReencode(a, b FileIdentity)` 要求双方时长大于 0 且差值在 `TimelineToleranceMs` 内、`PartNumber` 与归一化 `PartCount` 一致、`CutKind` 兼容且 `CutProfile` 严格相等、并归属同一作品（相同 `MediaID` 或非空 `NormalizeLocalStem`）。`SameTimeline(a, b Edition)` 用于跨来源播放故障切换与进度继承判定。
- **AV1 衍生谱系追踪**：`media_files` 在 `replace`、`archive` 与 `keep_both` 模式下记录 `derived_from_sha256` 与 `derived_from_sync_file_id`（执行 `RestoreOriginal` 或外部原地替换文件字节时自动清空），使对等同步能准确识别替代原文件的 AV1 输出而绝不盲目覆盖。

## 三库物理隔离

三个数据库各自维护表结构版本。升级会保留已有记录，在修改表结构前创建并校验快照。

| 数据库 | 当前版本与核心表 | 边界契约 |
|---|---|---|
| `catalog.db` | **v3**：`catalog_entries`（含 `sync_group_id`）、`peer_cursors`、`node_seq`、`catalog_fts` | 仅存作品身份与可用性轻量索引；不含任何标题、封面、简介、下载链接或文件路径列 |
| `media.db` | **v22**：`libraries`、`library_roots`、`works`（含 `domain_meta_json`）、`work_field_revs`、`field_locks`、`editions`（含 `unit_kind`、`unit_index`）、`media_files`（含 `unit_kind`、`unit_index`、`fast_hash`、`missing_streak`、AV1 谱系及同步列）、`media_sidecars`、`studios`、`performers`、`series`、`tags`、`entity_aliases`、`review_items`、`paired_peers`、`peer_library_permissions`（配对默认开启串流、下载、AV1 与 `stream \| sync`）、`sync_requests`、`download_tasks`、`download_outbox`、`download_targets`、`download_files`、`sync_peer_library_state`、`sync_file_tombstones`、`sync_deferred_ops`、`sync_recovery`、`sync_move_journal`、`sync_library_guards`、`fetch_providers`、`library_fetch_providers`、`library_fetch_field_priorities`、`fetch_provenance`、`organize_batches`、`organize_ops`、`import_batches`、`external_identities`、`optimizer_policies`、`optimizer_jobs`、`optimizer_recovery`、`backup_*`、`restore_drills`、`tasks`、`works_fts` | 本地权威元数据、文件绑定与后台任务库。用户锁定或已审核字段始终优先于 Fetch、导入与同步；定向单库元数据导出自动剔除本机下载队列、节点授权、同步状态、恢复区日志与熔断记录 |
| `userdata.db` | **v6** · `favorites`、`online_favorites`、`edition_progress`、`watch_history`（含 `deleted`、`logical_rev`、`updated_at`）、`custom_lists`、`userdata_oplog`、`userdata_peer_cursors` | 播放进度绑定 `EditionID`，在线收藏使用来源和条目标识。取消收藏与删除观看历史均保留删除标记。 |

`online_favorites` 用 `AdapterID:ItemID` 作为 `entity_id`。不同站点即使条目标识相同，也分别记录收藏。有效条目按 `saved_us` 从新到旧排列，时间相同时按 `entity_id` 排序。来源的发行日和上架日不影响收藏顺序。取消收藏后仅保留删除标记和重放所需的排序信息。在线收藏不会创建媒体库作品、版本或目录条目。

启动时，`gui.ImportOnlineFavorites` 以只读方式读取当前配置目录中已有的 `online-favorites.json`，拒绝非常规文件、无效引用和重复条目。片名须为非空白的 UTF-8 文本，最多 1,024 字节。番号可留空。填写时须以 ASCII 字母或数字开头，仅允许 ASCII 字母、数字、`_` 和 `-`，最多 160 字节。任一记录无效，整批导入均不生效。

节点按收藏时间从新到旧导入列表，在同一事务中以修订号 1 插入缺失条目。已有记录和删除标记均会跳过。用户主动操作从修订号 2 开始。按 `(logical_rev, device_id)` 比较，较大者生效，因此迟到的导入不会恢复已取消的收藏。升级到 v6 时会重置一次拉取游标，用于[幂等重放](backup-and-sync.md#用户数据操作日志同步)。

## 观看历史合并与多机传递重放

- `RecordEditionProgress` 在无变化且未指定 `ForceFlush` 时跳过冗余写入，将同一 `(device_id, media_id, edition_id)` 在 30 分钟（`1,800 秒`）时间窗内的播放更新合并为单条活跃 `watch_history` 记录（跳过 `imp:%` 导入历史并递增 `logical_rev`），防止同一次播放内反复拖动刷高 `rewatch_epoch` 与 `play_count`，并对 `userdata_oplog` 实施节流（仅在首次记录、完播 / 重看状态变更、新会话、`ForceFlush`、位置跳变 `>= 15 秒` 或间隔 `>= 30 秒` 时写入操作日志）。
- `DeleteWatchHistoryEntry` 与 `ClearWatchHistory` 写入软删除墓碑（`deleted = 1`）并追加 `watch_history` 操作日志。`ApplyPeerUserdataOps` 按重看纪元、`(logical_rev, device_id)` 水位与独立事件 ID 合并状态（迟到的旧会话历史只记录一次而不会倒退当前最新续播点，进度心跳也绝不会复活已删除的历史条目），并将胜出的远端操作保留原始 `device_id`、`logical_rev` 与 `created_at` 重新写入本地日志，配合 `UserdataOpsSinceExcluding` 回声抑制实现多跳拓扑（`A ↔ B ↔ C`）无环收敛。

## 默认存储路径

`config.DefaultDataDir(profile)` 基于 `os.UserConfigDir()` 解析节点数据目录（传入 `--profile` 或 `MOMO_MYGO_PROFILE` 时目录名追加 `-<profile>`，传入 `--data-dir` / `MOMO_DATA_DIR` 时直接使用指定路径）：

| 平台 | 默认 `<dataDir>/db/` 路径 |
|---|---|
| Windows | `%AppData%\Momo-MyGo\db\{catalog.db,media.db,userdata.db}` |
| macOS | `~/Library/Application Support/Momo-MyGo/db/{catalog.db,media.db,userdata.db}` |
| Linux | `$XDG_CONFIG_HOME/Momo-MyGo/db/`（默认 `~/.config/Momo-MyGo/db/`） |
| Android | `com.yuanzhe.momomygo` 应用沙盒内的 `<filesDir>/Momo-MyGo/db/` |

当媒体库处于 `index_only` 仅索引模式，或尚未完成首次显式整理应用（`organize_confirmed = 0`）时，封面、人物头像与厂家标志保存在 `<dataDir>/assets/` 下。一旦通过 `ApplyLibraryOrganizePlan` 正式确认进入整理模式（`SidecarsInLibrary()`），每部作品的主视频旁会生成 `<stem>.nfo` 与 `<stem>-poster.<ext>`，并在 SHA-256 校验通过且确认无其他实体或未整理库引用后清理 `<dataDir>/assets/` 中的副本；`Store.ResolveAssetPath` 自动透明回退解析两处资源，不在 `works.cover_asset` 中写入宿主机绝对路径。

## 快照备份、启动对齐与撤销清理

- **升级前快照保护与中断自愈**：`Store.SnapshotAll` 使用 SQLite `VACUUM INTO` 导出三库一致性快照并逐一校验 `PRAGMA integrity_check`（绝不直接裸拷运行中的 `.db`/WAL 文件）。执行任何待处理的数据库迁移前，`storage.Open` 会先在 `<dataDir>/upgrade-backup-pre-migrate/` 生成校验通过的快照并写入 `db/.schema-upgrading` 标记；若迁移失败或中途意外中断，当前或下次打开时会自动还原该快照集后再重试。
- **本地快照导出、暂存恢复与自动 7 份保留**：`Node.ExportLocalDBSnapshot` 支持手动导出三库快照；`Node.StageLocalDBRestore` 校验目标快照后将当前库备份至 `upgrade-backup-pre-restore/`，并将待恢复文件暂存至 `.pending-db-restore/` 以便下次启动打开句柄前原子替换；`updater.PrepareSafeUpgrade` 与无升级标记时的 `core.Open` 会自动清理 `<dataDir>` 下经校验的 `upgrade-backup-*` 目录，最多保留最近 **7** 份（`updater.DefaultMaxBackups`），同时保留手动 `DeleteLocalDBSnapshot` 与 `PruneLocalDBSnapshots` 操作。
- **启动身份重识别与索引对账**：节点启动时，`core.Open` 依次执行 `ReidentifyUncodedWorks`（对未锁定 `"code"` 且无待审核冲突的无番号作品按文件路径无损升级规范番号）、`CanonicalizeCodedWorks`、`ConsolidateAllMultiPartWorks`、`ReconcileCatalog`（以 `O(N)` 批量比对修复 `media.db` 与 `catalog.db` 的可用性及 `sync_group_id` 漂移）以及 `CleanupStaleRunningTasks`。
- **撤销配对清理**：`Store.RevokePeer` 立即移除被撤销设备的信任记录、按库权限、远端索引、同步游标、元数据缓存、封面缓存与离线缓存记录，同时完整保留本机媒体库中已有的视频文件。
