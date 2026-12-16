# Peach、Jellyfin 与本地文件联合迁移

工作流 04 新增只读、幂等的联合迁移引擎（`internal/migrate`），在不修改任何源系统的前提下将 Peach 元数据、Jellyfin 用户状态与本地已索引媒体文件合并到 Momo MyGo。

## 只读连接器

- **Peach SQLite（`ReadPeachSQLite`）**：以严格只读方式（`mode=ro` + `PRAGMA query_only = ON`）打开源数据库，并通过 `PRAGMA table_info(asset)` 自适应 Peach `0060`（`catalog_title`/`original_title`/`name`、`maker`/`studio`、`duration`、`rating`、`play_count`、`watch_ratio`）与旧版 `asset` 表结构，同时关联 `asset_preference`（喜爱）与 `activity_event`（播放位置），绝不修改源库字节。
- **Jellyfin REST API（`ReadJellyfinItems`）**：仅使用只读 `GET` 请求对 `/Users/{UserId}/Items` 进行确定性分页（`StartIndex`/`Limit=100`、`SortBy=SortName,Id`），`X-Emby-Token` 仅在内存中使用，绝不落盘至 `media.db`、`catalog.db` 或 `gui.json`。

## 身份匹配、时间轴保护与幂等性

- **四阶段匹配**：优先复用已记录的 `external_identities` -> 标准化番号匹配 -> 映射文件路径/文件名匹配（自动推断根路径映射） -> 未匹配跳过。
- **字段锁定保护**：导入使用 `Source = storage.SourceImport`，用户已锁定的字段永不被覆盖。
- **时间轴保护（`identity.SameTimeline`）**：仅当来源时长与本地 `Edition` 时长匹配时才应用播放进度；当剪辑时长不一致（如剧场版与导演剪辑版）时，暂缓进度并写入 `review_items`（`edition_mismatch`）等待人工确认，绝不盲目串用时间轴。
- **严格幂等**：通过 `external_identities` 与确定性审核键，重复执行 `Apply` 不会产生重复作品、重复版本或重复审核项，并在 `import_batches`（`media.db` 迁移 `4`）记录导入批次。
