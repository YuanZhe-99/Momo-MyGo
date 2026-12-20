# Peach、Jellyfin 与本地统一迁移

Momo MyGo 的迁移引擎（`internal/momo/migrate`）提供严格只读、幂等的数据导入流程，在不改动任何源系统的前提下，将 **`Peach Data`** 数据目录、**Jellyfin** 用户观看状态与本地已索引的媒体文件安全合并。

## `Peach Data` 目录连接器

- **目录探测（`DiscoverPeach`）**：支持直接传入 `Peach Data` 根目录、其下的 `database/` 子目录或 `ledger.db` 文件路径（`POST /api/v1/migrate/peach/discover`），自动统计活跃视频数量、排除条目、主封面、前封面、海报、九宫格截图、人物头像、播放列表、稍后观看、目录分类、配置档、媒体库、推荐路径映射及提示警告。
- **零依赖白名单 `config.toml` 解析**：仅读取 `[directories]`（拒绝包含 `..` 或越出所选根目录的路径）、`[media.library_catalog.*]`、`[media.storage_roots.*]` 以及旧版 `[media.locations]`、`[media.mounts]`、`[media.libraries]`，用于将 Peach 记录的路径映射到当前主机。**绝不读取或记录 `[tunnel].token`**，并无条件跳过 `secrets/`、`ledger.pre-*.db*`、`config.previous.toml`、`logs/`、`tools/`、`review/`、`generated/covers/.user-cover-originals/` 及各类锁文件与临时文件。
- **WAL 安全的只读 SQLite 快照**：将 `database/ledger.db`（连同存在的 `-wal` 与 `-journal` 文件）复制为临时快照，并以严格只读模式打开（`mode=ro` + `PRAGMA query_only = ON`），读取活跃视频记录（`medium = 'video' AND disposal IS NULL AND location != 'online'`），完整兼容 Peach `0000`–`0060` 各版本表结构。
- **评分、进度与实体还原**：
  - 将 Peach 的 `0–100` 评分体系（`NULL` 为未评分；`20..100` 按 `clamp(round(min(r, 100) / 20), 1, 5)` 映射为 `1..5` 星，同时兼容 `1..5` 旧数据）精准还原。
  - 优先读取最新 `activity_event`（`ORDER BY occurred_at DESC, id DESC`），依次回退 `leave_ratio * duration` 与 `watch_ratio * duration`，并通过 `ImportEditionProgressAt` 保留原始播放时间戳。
  - 幂等导入人物（含别名）、标签、目录分类、播放列表 / 合集、收藏、备注以及稍后观看列表（`WatchLaterListName` 默认 `"Watch Later"`），已存在条目不会重复触发 `userdata_oplog` 刷写。
- **生成封面、`.img` 头像与厂家标志**：按原字节导入 `generated/covers/`、`generated/covers/front/`、`generated/cover-thumbs/` 与 `generated/posters/` 中的 JPEG、PNG、WebP、GIF 封面（自动跳过未标记去水印的 JavDB 水印图；回退至 `generated/snapshots/` 九宫格预览图时以纯 Go 裁剪中心格 `(w/3, h/3, 2w/3, 2h/3)`）；通过文件魔数识别 `generated/avatars/performer-<id>.img` 真实图像格式（回退 `.img.ct` 与 `avatar-thumbs/*.webp`，绝不误用 `160×160` 视频帧缩略图），并将 `generated/logos/` 中的厂家标志导入 `studios.logo_asset`。

## Jellyfin REST 连接器

- **连通性测试（`TestJellyfin` / `POST /api/v1/migrate/jellyfin/test`）**：检测服务器可达性（`GET /System/Info/Public`）、解析用户会话并校验只读媒体项访问权限（`Limit=0&EnableTotalRecordCount=true`），返回服务器名称、媒体总数与收藏数（或结构化认证 / 权限错误码），从不落盘保存密码，也不在响应或日志中序列化 `AccessToken`。
- **用户名密码登录与 API Key 模式**：所有请求携带标准 `Authorization: MediaBrowser Client="Momo MyGo", Device="Momo MyGo", DeviceId="momo-mygo-import", Version="..."` 头以复用单一设备记录。默认用户名 + 密码模式调用 `POST /Users/AuthenticateByName`（同时支持管理员、普通账号及隐藏账号）；API Key 模式在传入用户名而非 UUID 时依次通过 `GET /Users`、`GET /Users/Me` 与 `GET /Users/Public` 解析用户 ID，凭据仅驻留内存。
- **联合导入容错与确定性分页**：同时配置 `Peach Data` 与 Jellyfin 时，若 Jellyfin 在预览或执行阶段发生非取消类错误，`PreviewReport` 会记录 `JellyfinSkipped` 与脱敏警告并继续完成 Peach 导入。媒体项按 `SortOrder=Ascending&EnableUserData=true` 稳定分页拉取，对 `ProviderIds` 排序后解析番号（跳过纯数字 `Tmdb`/`Tvdb`/`Imdb` ID），读取 `UserData`（`IsFavorite`、`Played`、`PlayCount`、`PlaybackPositionTicks`、`LastPlayedDate`），并在开启封面导入且本地无封面时按需拉取 `Primary` 主封面（`maxWidth=1200`、上限 `10 MiB`、魔数格式校验）。

## 目标库在线匹配、预览状态码与任务中心

- **严格匹配目标库在线文件**：校验 `TargetLibraryID` 后，仅加载经 `os.Stat` 确认当前在线存在于磁盘上的目标库文件（`ListLibraryAvailableFiles`），依次通过 `external_id`、`content_hash`、最长前缀 `root_mapping`、`namespace_code` 与唯一文件名匹配，杜绝离线或已删记录混入导入结果。
- **按来源独立勾选导入项（`SourceImportOptions`）**：`PeachOptions` 与 `JellyfinOptions` 支持按来源独立开关 `Metadata`、`Covers`、`Entities`、`Favorites` 与 `Progress`（例如从 Peach 导入元数据与封面，同时仅从 Jellyfin 导入收藏状态）。
- **结构化预览与时间轴保护**：`PreviewRow` 对无番号文件保持 `Code` 为空（绝不暴露内部合成键），提供匹配依据、来源标记与本地化决策码（`merge_auto`、`hold_no_edition`、`hold_duration_mismatch`、`hold_ambiguous_editions`、`hold_unknown_duration`、`skip_no_local_file`、`skip_ambiguous_code`）。导入写入标记为 `storage.SourceImport`，确保用户锁定的字段始终胜出；版本时长不匹配的播放进度会安全转入 `review_items` 待审核队列而不会写错时间点，所有导入批次记录在 `import_batches` 中，并向任务中心实时推送可取消的阶段进度（`read_peach`、`read_jellyfin`、`index_local`、`match`、`apply`、`lists`、`done`）。
