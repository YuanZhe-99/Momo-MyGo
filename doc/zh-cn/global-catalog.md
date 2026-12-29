# 分布式全局媒体库与按需元数据

已配对的 Momo MyGo 节点将所有获授权的媒体库合并呈现为一个去重的全局媒体库，同时始终保持 `catalog.db` 轻量纯粹——即便两台电脑为某个媒体库开启了完整的双向 `Sync` 同步（`MyGo-MediaCore/peersync` 也会直接通过 `/peer/v1/sync/*` 传输文件、完整元数据、图片与相对路径，绝不写入 `catalog.db`）。

## 轻量增量索引交换

- `GET /peer/v1/catalog/changes?afterSeq={seq}&limit={n}`（基于固定指纹双向 TLS 1.3）仅返回调用方拥有浏览权限（`stream` 或 `sync`）的轻量 `CatalogEntry` 行（`media_id`、`node_id`、`library_id`、`sync_group_id`、`namespace`、`code`、`availability`、`metadata_revision`、`seq`、`deleted`、`updated_at`）。
- 未授予浏览权限的媒体库（`can_browse = 0`，如内部 `<dataDir>/cache/offline` 离线缓存或未授权行）在 SQL 层直接过滤，绝不会出现在 `changes`、`browse`、`summaries`、`works` 或 `search` 任何响应中。
- 接收端通过 `Store.ApplyPeerCatalogBatch` 幂等应用变更批次并推进 `peer_cursors.last_seq`，重复接收不会导致状态回退；多台设备共有的同一作品在 `QueryGlobalCatalog` 中按 `MediaID` 自动去重合并。
- 删除本地媒体库仅将本节点自身的 `catalog_entries` 标为已删除；配对节点各自拥有的文件与索引记录保持原样。

## 按需完整元数据、TTL 缓存与分布式搜索

- **多维筛选、分面查询与全局排序（`Node.QueryLibrary`）**：统一在分页切片前应用设备、媒体库、搜索词、可用性、视频编码、厂家、人物、系列及多选标签筛选，并按更新时间、名称、发行年份（未知年份排末尾）或稳定随机种子完成去重结果集排序。需要远端排序字段或分面候选列表时，通过经鉴权的 `POST /peer/v1/metadata/browse` 分批获取（单批最多返回 `1,000` 个匹配 ID 及所请求排序键，或最多 `100` 个实体筛选项），每次请求均实时校验当前浏览授权，且排序键仅保留在内存中而不写入 `catalog.db`；无缓存元数据的离线条目自动回退至番号与未知年份排序。
- **仅对可见页水合摘要**：`ListCatalogPage` 仅对当前可见页加载卡片摘要——先按 TTL 与 `metadata_revision` 查询 `media.db` 中的 `peer_metadata_cache`，仅对未命中或已更新的条目向在线节点批量调用 `POST /peer/v1/metadata/summaries`（单次上限 `100` 个 ID）。
- **零路径泄露的远端作品详情**：`GET /peer/v1/works/{mediaID}` 返回完整元数据、版本列表及脱敏后的 `RemoteFileSpec`（`FileID`、分段号、编码、封装格式、分辨率、时长与字节大小），`RootPath` 与 `RelPath` 均为空。
- **分布式全文搜索**：`SearchGlobalWorks` 将本地 SQLite FTS5 检索结果与面向在线已授权节点的有界并发 `GET /peer/v1/search` 查询合并，按 `MediaID` 去重后执行确定性窗口分页，杜绝跨页重复或边界漏项。

## 离线保留与撤销清理

- 当配对电脑离线时，`SetPeerOnline(ctx, peerID, false)` 保留已缓存的 `catalog_entries` 供用户继续在全局媒体库中查看馆藏（明确标记为离线且不纳入可播放候选），待对方重新上线后从 `peer_cursors.last_seq` 增量续传。
- `RevokePeer` 先删除信任记录，再清理 `catalog_entries`、`peer_cursors`、`peer_metadata_cache` 和缓存的对端封面。设备仍未配对时可重试未完成的清理。旧配对的迟到结果不能写入新会话。[已解码封面](interface.md)由界面单独管理。此前通过 `Sync` 同步到本地媒体库的文件完整保留。
