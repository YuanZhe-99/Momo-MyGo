# 分布式全局媒体库与按需元数据

工作流 06 将已配对的 Momo MyGo PC 节点汇聚为去重的统一全局媒体库，同时严格保持 `catalog.db` 轻量。

## 轻量增量索引交换

- `GET /peer/v1/catalog/changes?afterSeq={seq}&limit={n}`（双向 TLS 1.3）仅返回调用方对端拥有 `can_browse = 1` 权限的媒体库中的轻量 `CatalogEntry`（`media_id`、`node_id`、`library_id`、`namespace`、`code`、`availability`、`metadata_revision`、`seq`、`deleted`、`updated_at`）。
- 未共享的私有媒体库绝不出现在 `changes`、`summaries`、`works` 或 `search` 响应中。
- 客户端通过 `Store.ApplyPeerCatalogBatch` 幂等重放批次并推进 `peer_cursors`，乱序或重发不会回退状态；多节点共有的同一作品在 `QueryGlobalCatalog` 中按 `MediaID` 自动去重。

## 按需完整元数据、TTL 缓存与分布式搜索

- **按页加载摘要**：`ListCatalogPage` 仅对当前可见页（≤ 24 条）按 TTL 与 `metadata_revision` 命中 `peer_metadata_cache`（`media.db`），缺失条目通过 `POST /peer/v1/metadata/summaries`（单次上限 100）向在线对端批量按需获取。
- **零路径远程详情**：`GET /peer/v1/works/{mediaID}` 返回完整元数据、版本与脱敏后的远程文件规格（`FileID`、编码、容器、分辨率、时长、大小），`RootPath` 与 `RelPath` 始终为空。
- **分布式全文搜索**：`SearchGlobalWorks` 将本地 FTS5 结果与受超时限制的并发 `GET /peer/v1/search` 在线对端查询合并，按 `MediaID` 去重并执行确定性窗口合并分页（`pageNum * pageSize`），确保跨页零重复且不遗漏边界条目。

## 离线保留与撤销清理

- 对端离线时，`SetPeerOnline(ctx, peerID, false)` 保留其轻量索引以供浏览，同时标记离线且不可播放；重新上线后从 `peer_cursors.last_seq` 增量续传。
- 撤销对端授权后立即删除信任记录，并彻底清除其 `catalog_entries`、`peer_cursors`、`peer_metadata_cache` 及本地 `peer-<nodeID>-*` 封面缓存。
