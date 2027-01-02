# 对等双向同步、备份与用户数据同步

Momo MyGo 同时提供按“媒体库 × 电脑”配置的对称双向同步（`MyGo-MediaCore/peersync`）、基于逻辑操作日志的用户数据同步（`userdata_oplog`）、经完整性校验的本地三库快照、可移植单库 `.tar.gz` 元数据归档包，以及非镜像语义的选择性备份规则（`backup_*`）。

## 对称节点同步

共享级别在 `peer_library_permissions` 中按每一对 `(媒体库, 设备)` 管理。两台设备一旦配对，所有常规本地媒体库（排除内部 `<dataDir>/cache/offline` 离线缓存）自动启用串流、委托下载、个人资料同步与桌面 AV1 算力协作，直至移除该设备：

| 模式 | 支持设备 | 行为契约 |
|---|---|---|
| `stream` *(配对默认)* | 电脑与 Android | 交换轻量可用性索引（`catalog.db`）、按需元数据 / 封面 / 分面筛选、HTTP Range 播放、委托下载、桌面 AV1 协作及个人资料同步；视频原文件不复制 |
| `sync` | 仅限电脑（手机端请求返回 `HTTP 400` 拒绝） | 需**双方电脑双向确认**（均设为 `sync`，否则处于 `awaiting_peer`）。采用拉取式传输并配合 `POST /peer/v1/sync/notify` 唤醒，同步视频文件、伴随文件、元数据、封面 / 头像 / 标志、字段锁、版本、共享待审核项、媒体库整理 / Fetch / AV1 策略及用户数据 |

### 同步请求与媒体库选择

当某个媒体库还没有远端媒体库绑定时，在其设备行选择“同步”会向已配对的对方电脑创建一条持久化同步请求。请求通过带身份验证的 mTLS 对等通道并结合 `peer.SyncClient` 多地址故障切换送达，即使任一应用重启也会保留在**同步**和**设备**页。如果首次投递失败（例如对方暂时离线或网络切换），发出的请求会记录脱敏错误信息并保持可重试状态：**设备**和**同步**页均显示明确的**重试**与**取消请求**按钮（`POST /api/v1/sync/requests/{requestID}/retry` 与 `/cancel`，以及 `/peer/v1/sync/requests/{requestID}/cancel`），对端重连或后续同步周期也会自动尝试补发。接收方会看到应用内和桌面通知，打开**同步**或**设备**页的请求卡片，从本机媒体库选择器中选出要关联的媒体库。名称相同的媒体库只会作为建议显示，接收方仍需点击**接受并同步**或**拒绝**。

接受请求会记录接收方选中的媒体库，在双方节点写入带实际 `remote_library_id` 的 `sync` 权限，并进入现有的首次同步流程。双方媒体库都含有文件时，发起方会先看到只读的合并或基准预览，之后才会传输文件或执行恢复区操作。

在接受之前，双方都不会通过同步目录暴露该媒体库，也不会复制文件。用户无需在两台设备上创建同名媒体库。名称只是显示文字，实际绑定由接收方明确选择建立。

- **逻辑同步身份与本地主键解耦**：本机原有的 `library_id` 与 `file_id` 保持不变；配对同步库通过 `sync_group_id` 与 `remote_library_id` 关联，同步文件通过 `media_files.sync_file_id` 关联（存为一等公民 `FileRoleOriginal` 或 `FileRoleAV1Derivative`）。新拉取入库与从恢复区还原的文件均在单个 SQLite 事务中一并提交 `media_files`、`sync_file_id`、修订号与 `sync_seq`（`AddMediaFileWithSyncMeta`）。
- **分块续传拉取与本机限流**：每台节点仅写入自身磁盘与数据库，缺失文件通过 **8 MiB 分块 `Range` 拉取**（单块超时 `60 秒`）断点续传至 `<媒体库根目录>/.momo-staging/`（`.part` + `.meta`），全量 SHA-256 校验无误后才原子发布。对于快速指纹优先扫描下初始哈希为空的文件，首个分块收到发送端校验过的 SHA-256 后即刻写回 `.meta` 确保中断重启后可无损续传（遇 `HTTP 416` 分段失效自动重置重试）；首次同步在拉取文件前持久化 `initial_dedup_done`，避免中断后退回计划预览或触发过期锁死。本机专属参数保存在 `node.json`（永不同步）：`SyncDeleteRecoveryDays`（`0`、`7`、默认 `14`、`30` 天）、`SyncPauseWhilePlaying`（默认 `true`，本地播放期间在分块间隙自动让路）与 `SyncRateLimitBps`（`0` 表示不限速）。
- **收发双向实时进度与可恢复停止**：接收（拉取）端与发送（上传）端均在内存中实时追踪文件数、字节进度、滑动速率、断点续传标记及脱敏后的纯文件名（`Node.SyncProgress` / `SubscribeSyncProgress`、`GET /api/v1/sync/progress` 与 `GET /api/v1/sync/overview` 中的 `transfers`）。接收任务同时与任务中心的 `sync` 任务记录保持同步，支持通过 `CancelPeerLibrarySync`（`POST /api/v1/sync/libraries/{libraryID}/peers/{nodeID}/cancel`）或任务中心取消按钮干净停止并保留磁盘上的 `.part` 暂存文件以便自动续传。
- **双向降级、撤销与错误自愈**：从 `sync` 切回 `stream` 会取消在途传输、清空残留错误 / 挂起请求 / 同步游标，并向对端推送 `unlinked` 保护状态变更（`POST /peer/v1/sync/guard`）使双方对称收敛回 `stream` 而不留半开 `awaiting_peer` 僵尸态（离线对端上线后在 `GET /peer/v1/sync/libraries` 对账时自动收敛），同时完整保留双方已同步落盘的本地媒体文件。撤销节点配对（`RevokePeer`）先通过 `POST /peer/v1/unpair` 通知在线对端对称解除配对（离线对端须通过独立的证书钉扎探测确认当前配对已被撤销后才清理），立即撤销全部访问权限、裁剪孤立保护并清理远端缓存，同时不触碰本机媒体文件；重新配对时双端均执行 `ResetPeerSessionOnPair`，任意一端均可直接重新发起双向同步。残留的 `SyncStateError` 行支持显式清除（`ClearSyncPeerLibraryError`），已解除的路径冲突会在拉取周期或待审核处理时自动清理对应 `sync_deferred_ops`，陈旧同步任务告警也会在恢复时自动消解或由用户手动清除（`DismissTask` / `ClearAttentionTasks`）。

## 整理零重传与已有副本去重

- **整理移动零字节传播**：同步文件按 `sync_file_id` 与内容哈希追踪而非绑定路径字符串。应用或撤销整理批次会通过 Lamport 逻辑时钟递增 `(path_rev, path_node)`（并按 `(rev, nodeID)` 确定性决胜）并通知对端，已持有该文件的配对电脑直接在本地执行 **0 字节原子重命名**（`MyGo-MediaCore/safefs`）。多文件互换环路（如 `a.mkv ↔ b.mkv`）经 `sync_move_journal` 持久化并在启动时自动自愈（`RecoverMoveJournal`）；仅大小写变更采用两跳原子改名；目标系统不支持的非法文件名或不同文件间的同名冲突绝不覆盖，而是转入本机 `review_items`（`sync_path_conflict`）待用户处理。
- **既有相同文件零字节关联**：两台电脑各自已有相同文件时，先交换 `(size, fast_hash)` 清单（`POST .../fingerprint-index`），仅对候选匹配按需批量查询完整 SHA-256（`POST .../hashes`，每批 `<= 50`）。校验一致的文件按满足交换律的 `min()` ID 规则统一身份并在本地重命名对齐，全程 **0 字节媒体重传**。

## 删库与根目录异常熔断保护

- **存储故障零墓碑**：删除已同步媒体库，或遇到根目录缺失、权限 / I/O 报错、`.momo-root-id` 根目录标记不匹配、空挂载点、以及批量消失保护阈值（无子目录读取错误时 `(prior >= 10 && vanished*2 >= prior) || (prior >= 3 && vanished == prior)`），均发出**零条** `sync_file_tombstones`，且绝不删除磁盘上的视频文件。
- **持久化 `paused_warning` 与 `HTTP 423 Locked`**：保护记录独立持久化在 `sync_library_guards` 中（不依赖 `libraries` 外键级联删除，确保离线节点重连时仍能收到 `library_removed` 通知），立即暂停该库收发同步、通过 `POST /peer/v1/sync/guard` 通知关联节点并返回 `HTTP 423 Locked`；其他健康节点间的同步链路（如 `B ↔ C`）不受影响。
- **仅允许显式手动恢复与远端镜像对账**：本机触发的存储保护在进程重启、网络重连或重新插盘时**绝不自动解除**。用户需显式执行 `ResumeLibrarySync`（重新核验 `CheckRootHealth`，支持指定新路径或显式确认空目录 / 批量删除）、`ResolveRemovedLibrary`（选择 `unlink` 解绑或 `rebind` 重新绑定，均保留已有文件）、`DismissOrphanedLibraryGuard`（清理已无任何绑定同步节点的孤立保护）或 `UnlinkPeerLibrary`。对于仅镜像对端状态的远端 `paused_warning`（`PauseOriginNodeID == peerID`），`SyncCycle` 与 `SyncPeerLibrary` 在重连后会向来源节点查询 `GET /peer/v1/sync/libraries` 对账，使离线漏收对端恢复或解绑通知的设备自动清除过期警告。

## 首次同步策略与同剪辑异编码处理

- **显式预览的首次同步计划**：当新建（或重绑）的 `sync` 同步对在双方电脑上均已有文件时（`initial_dedup_done == 0`），同步保持在 `awaiting_initial_plan` 等待确认（若任一侧为空库则自动以 `merge` 启动）。`PlanInitialSync` 生成只读预览（30 分钟有效，与实际执行共用同一套一对一匹配器）：
  - `merge` *(默认)*：相同文件 0 字节关联，路径差异按胜出的 `(path_rev, path_node)` 对齐，双方互补传输缺失文件，合并元数据与用户数据，不删除任何独有文件。
  - `baseline_local` / `baseline_remote`：以选定一侧为基准对齐路径、模板、策略及共有作品元数据，将非基准侧的多余文件移入其本机 `.momo-recovery/sync/`（`reason = 'baseline_prune'`），用户数据仍通过 `userdata_oplog` 合并。
  - `StartInitialSync` 在双方复核 `planHash`，若预览后任一侧清单发生变动则返回 `HTTP 409 plan_stale` 要求重新预览。
- **四层文件匹配与 AV1 衍生谱系**：
  1. **精确 SHA-256 匹配**：0 字节直接关联。
  2. **已知 AV1 衍生谱系**：当一侧已用校验通过的 AV1 替换原文件时，按 `derived_from_sha256` 或 `derived_from_sync_file_id` 识别谱系，将对端被替代的旧原片安全移入 `.momo-recovery/sync/`（`superseded_by_encode`）。
  3. **独立同剪辑异编码**：对通过 `identity.SameReencode` 的未匹配文件归入同一 `Work` + `Edition`，按选定的 `encodeDiffPolicy` 处理：`keep_each_local`（`merge` 默认策略，记入 `sync_deferred_ops` 且 0 字节传输）、`prefer_av1`、`prefer_local`、`prefer_remote`（将落选编码移入恢复区）或 `keep_both`。
  4. **独有未匹配文件**：按所选首次同步模式双向补齐或移入基准恢复区。
- **恢复区保留期与手动清理**：远端删除与被替代副本统一移入 `<媒体库根目录>/.momo-recovery/sync/`（`sync_recovery`，按本机 `SyncDeleteRecoveryDays` 保留 `关闭 / 7 / 14 / 30 天`），可随时通过 `RestoreSyncRecovery` 一键复活。过期清理仅在根目录正常挂载时执行；用户也可经两步确认提前永久删除恢复区文件（`DELETE /api/v1/sync/recoveries/{recoveryID}` 或按库 / 原因过滤的 `POST .../delete-all`），同时保留 `sync_file_tombstones` 防止已删文件被重新拉回。

## 本地快照归档与旧版选择性备份

- **单媒体库 `.tar.gz` 元数据归档与流式加密（`MOMOENC1`）**：`ExportMetadataBundle` 与 `ImportMetadataBundle`（`/api/v1/backup/metadata/{export,import}`）通过 `VACUUM INTO` 及外键与完整性校验生成单个媒体库的定向快照，将宿主机根目录替换为可移植的 `root://N` 槽位，打包引用的封面、人物头像、厂家标志以及该库作用域内的个人数据（收藏、评分、自定义列表与观看进度——在**同步**页本地快照界面中始终自动一并导出与恢复，无需额外开关；同时严格剔除未选媒体库、节点凭据与本机下载队列）。导入恢复尊重本地 `field_locks` 与已审核的非空元数据且默认绝不覆盖已有文件；设置密码后采用分块流式 AES-256-GCM 加密（`MOMOENC1`，16 字节盐、210,000 轮 PBKDF2-HMAC-SHA256、1 MiB 分帧）。
- **选择性备份规则（`backup_*`）**：支持向授予 `can_backup` 权限的节点执行 `index_only`、`metadata_only`、`favorites`、`full` 与 `rule` 五种备份，具备 SHA-256 接收校验、防环路来源标记、非镜像删除保护（仅在显式开启并确认 `mirror_delete` 时才将目标副本移入可恢复的 `.momo-trash/`）、AV1 原片远端归档（`ArchiveFileToPeer`）以及无损恢复演练（`RunRestoreDrill`）。

## 用户数据操作日志同步

私有用户状态（`userdata.db`）通过增量逻辑操作日志（`userdata_oplog`）与按节点游标（`userdata_peer_cursors`）在电脑与 Android 设备间同步：

- **授权范围**。配对后，串流与同步模式均启用 `can_sync_userdata`。收发两端都会检查该授权并逐条校验操作。媒体库收藏、播放进度、观看历史和列表条目所对应的作品须属于已共享的非缓存媒体库，或正由对端在目录中通告。自定义列表也要求存在共享范围。若非空列表中的作品均未获授权，发送方会略过该列表。
- **在线收藏**。`online_favorite` 按来源和条目标识影片，因此即使手机没有媒体库，配对后也能同步在线收藏。收藏或取消收藏时，[个人数据库](identity-and-storage.md#三库物理隔离)中的记录和操作日志会同时更新。离线期间的变更可在下次成功连接并同步时传递。移除设备后，双方停止交换数据，各自已保存的收藏仍会保留。`favorites` 备份规则仍只适用于媒体库中的文件。
- **传递变更**。暂停、跳转、离开播放页或关闭窗口时，显式保存的进度写入 `userdata_oplog`。推送和拉取按优先级依次尝试对端地址。收到变更后，节点通知订阅方。打开作品或起播时，还会从通告该作品的在线设备获取最新进度。
- **刷新收藏**。收到数据变更通知或返回视图时，应用会检查 `Store.OnlineFavoritesRevision()`。本地或对端变更实际写入在线收藏后，内存中的计数器才会递增。其他数据变更不影响已缓存的收藏列表。
- **待同步的收藏**。`Store.OnlineFavoritesPending` 检查已授权设备的推送游标（`last_push_seq`）之后是否有新增或取消收藏的操作，并排除源自该设备的操作。拉取使用独立的游标（`last_seq`），因此即使仍待推送，对端也可能已主动拉取该变更。[推送响应](peer-network.md)统计的是整批操作。本机缓存计数器和最近同步时间均无法确认某条收藏已送达。
- **多设备传递收敛**：`ApplyPeerUserdataOps` 按 `(logical_rev, device_id)` 与重看纪元合并续播进度与观看历史（独立事件 ID 让迟到的旧观看记录只入库一次而不倒退当前续播位置，且进度更新绝不复活已删除历史墓碑），并将胜出的远端操作保留原始来源写入本地日志以支持 `A ↔ B ↔ C` 传递同步，同时由 `UserdataOpsSinceExcluding` 在分页发送时抑制回声。
