# 分布式全局媒体库与按需元数据

已配对的 Momo MyGo PC 节点组成统一的去重全局媒体库，同时严格保持 `catalog.db` 轻量——即便两台 PC 对某个媒体库开启了完整对称 `Sync` 模式（`MyGo-MediaCore/peersync` 直接经 `/peer/v1/sync/*` 传输文件、完整元数据、资源与规范化相对路径，绝不经过 `catalog.db`）。

## 轻量增量索引交换

- `GET /peer/v1/catalog/changes?afterSeq={seq}&limit={n}`（双向 TLS 1.3）仅返回调用方拥有 `can_browse = 1`（`stream` 或 `sync`）的媒体库的轻量 `CatalogEntry` 行（`media_id`、`node_id`、`library_id`、`sync_group_id`、`namespace`、`code`、`availability`、`metadata_revision`、`seq`、`deleted`、`updated_at`）。
- 未共享的私有媒体库（`off`）绝不出现在 `changes`、`summaries`、`works` 或 `search` 中。
- 客户端通过 `Store.ApplyPeerCatalogBatch` 幂等应用批次并推进 `peer_cursors`，重复或重放批次不会回退状态。多节点持有的同一作品在 `QueryGlobalCatalog` 中按 `MediaID` 去重。
- 使用 `DeleteLibraryWithGuard` 删库（`#21`）仅将删除方自身的 `catalog_entries` 标为删除；对端保留自身文件与 `catalog_entries`。

## 按需完整元数据、TTL 缓存与分布式搜索

`Node.QueryLibrary` 先按设备、媒体库、搜索词、可用性、编码和实体筛选，再对结果分页。经认证的 `POST /peer/v1/metadata/browse` 按需分批返回匹配的标识和指定的名称或年份，每批最多 1,000 条，也可按搜索词返回最多 100 个实体选项。每次请求都检查当前浏览授权。只有当前页需要完整摘要。排序字段仅保留在内存中，可用性索引和目录同步格式不变。远端筛选和元数据排序需要共享电脑升级到 v0.2.2 或更新版本。缺少排序字段时按编号或未知年份处理。

- **分页按需水合：** `ListCatalogPage` 仅水合当前可见页（`<= 24` 条），按 TTL 与 `metadata_revision` 检查 `peer_metadata_cache`（`media.db`），再经 `POST /peer/v1/metadata/summaries`（每次上限 100 个 ID）向在线对端批量补全未命中项。
- **无磁盘路径的远端详情：** `GET /peer/v1/works/{mediaID}` 返回完整元数据、版本与脱敏远端文件规格（`FileID`、编码、封装、分辨率、时长、体积），`RootPath` 与 `RelPath` 始终为空。
- **分布式全文搜索：** `SearchGlobalWorks` 结合本地 FTS5 结果与对在线授权对端的受限并发 `GET /peer/v1/search` 扇出，按 `MediaID` 去重并按 `pageNum * pageSize` 确定性分页切片，避免跨页重复或丢失边界条目。

## 离线保留与撤权清理

- 对端离线时，`SetPeerOnline(ctx, peerID, false)` 保留其缓存目录条目以便继续浏览，并标注离线与不可播放。重连后从 `peer_cursors.last_seq` 增量续传。
- 撤销对端授权时移除信任记录并立即清理其全部 `catalog_entries`、`peer_cursors`、`peer_metadata_cache` 与 `peer-<nodeID>-*` 封面缓存（此前通过 `Sync` 已同步到本地库的视频文件保持不变）。
