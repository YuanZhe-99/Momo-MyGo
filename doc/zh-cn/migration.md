# Peach、Jellyfin 与本地文件联合迁移

Momo MyGo 的迁移引擎（`internal/momo/migrate`）执行严格只读、幂等的导入，将单个 **`Peach Data`** 文件夹、Jellyfin 用户状态与本地已索引媒体文件合并，绝不修改任何源系统。

## 单 `Peach Data` 文件夹连接器（`#15`、`#16`）

- **自动发现（`DiscoverPeach`）：** 接受 `Peach Data` 根目录、其 `database/` 子目录或直接的 `ledger.db` 路径（保留旧版 `PeachDBPath` JSON 别名与 `PeachDataPath` 并存）。返回资产、排除项、封面、竖版前封面、海报、缩略图、头像、片单、稍后再看、目录分类、配置文件、媒体库、建议映射与警告计数。
- **白名单零依赖 `config.toml` 解析器：** 仅读取 `[directories]`（拒绝 `..` 或逃逸所选根目录的路径）、`[media.library_catalog.*]`、`[media.storage_roots.*]` 以及旧版 `[media.locations]`、`[media.mounts]` 与 `[media.libraries]`，将 Peach 内部保存的 Windows 风格路径映射至宿主机路径。**绝不读取或记录 `[tunnel].token`。** 严格忽略 `secrets/`、`ledger.pre-*.db*`、`config.previous.toml`、`logs/`、`tools/`、`review/`、`generated/covers/.user-cover-originals/` 及 `*.rule`/`*.lock`/`*.tmp*`。
- **WAL 安全临时快照与结构读取：** 将 `database/ledger.db`（及存在的 `-wal`/`-journal`）复制到临时快照并以严格只读方式打开（`mode=ro` + `PRAGMA query_only = ON`；结构化错误 `ErrPeachDBBusy` / `ErrPeachDBNotFound`）。过滤有效视频（`medium = 'video' AND disposal IS NULL AND location != 'online'`），兼容 Peach `0060` 及旧版表结构。
- **评分与播放进度保真：**
  - **评分区间（`0–100` → `1–5`）：** Peach 存储 `0–100`（`NULL` = 未评分；1★=20 … 5★=100）。大于 `5` 的值按 `clamp(round(min(r, 100) / 20), 1, 5)` 换算；`0 < r <= 5` 保留以兼容旧版 1–5 样例。
  - **进度优先级：** 优先读取 `activity_event`（最新 `ORDER BY occurred_at DESC, id DESC`），其次 `leave_ratio * duration`，再次 `watch_ratio * duration`，并通过 `ImportEditionProgressAt` 保留时间戳。
- **实体、分类与片单：** 导入人物（经 `AddEntityAliasByName` 导入别名）、标签、目录分类、合集/片单、收藏/备注与稍后再看（`WatchLaterListName`，默认 `"Watch Later"`），通过 `EnsureCustomListByName` 与 `AddCustomListItemIfAbsent` 写入（已存在时不产生 `userdata_oplog` 刷屏）。
- **完整 `generated/` 图片与 `.img` 头像：** 原样复制 `generated/covers/<key>.jpg`、`generated/covers/front/<key>.jpg`、`generated/cover-thumbs/*.webp` 与 `generated/posters/<asset_id>_4.jpg`（`_0`..`_8`）中的 JPEG/PNG/WebP/GIF。当 `<key>.scraping.json` 中的 JavDB 封面缺少 `watermarked: true` 时自动跳过。回退至 `generated/snapshots/...` 3×3 拼图时，使用纯 Go 裁切中心格 `(w/3, h/3, 2w/3, 2h/3)`（JPEG/PNG/GIF）。从 `generated/avatars/performer-<id>.img`（字面 `.img` 扩展名；按魔数检测 MIME 并回退 `.img.ct` 伴随文件，或 `avatar-thumbs/*.webp`）导入人物头像，避免与 `<asset_id>.jpg`（160×160 视频帧裁切）混淆。从 `generated/logos/`（遵循 Peach 的 Unicode `logo_key` 命名规则，在 `<key>.logo.img`、`<key>.img`、`<key>.icon.img` 或 `.png`/`.jpg`/`.webp`/`.gif` 中按最大像素面积选取位图变体，并支持 `generated/avatars/studio-<id>.img` 回退）导入厂牌 Logo 至 `studios.logo_asset`——仓库绝不内置第三方厂牌 Logo 文件。支持从 `sources/library-metadata/<code>-<source>.json` 读取次级简介回退。

## Jellyfin REST 连接器

- **连接测试（`TestJellyfin` / `POST /api/v1/migrate/jellyfin/test`）：** 校验服务器连通性（尽力读取 `GET /System/Info/Public`）、解析会话/用户，并通过 `Limit=0&EnableTotalRecordCount=true` 验证只读访问权限，返回 `ServerName`、`ItemCount` 与 `FavoritesCount`（失败返回结构化 `ErrJellyfinInvalidCredentials` / `ErrJellyfinAccessDenied` / `ErrJellyfinUserLookupDenied` / `ErrJellyfinUserNotFound` / `ErrInvalidJellyfinURL`），不持久化凭据且不在 JSON 中序列化 `AccessToken`。
- **用户名密码登录与 API 密钥解析：** 所有请求均附带标准 `Authorization: MediaBrowser Client="Momo MyGo", Device="Momo MyGo", DeviceId="momo-mygo-import", Version="..."` 请求头（已鉴权时附加 `Token` 与 `X-Emby-Token`），使 Jellyfin 复用同一设备条目。界面默认（及 `UsePassword` 为真或提供 `Password` 且未提供 `Token` 时）通过 `POST /Users/AuthenticateByName` 登录，同时支持管理员与普通账号（含隐藏用户）并直接返回 `AccessToken` 与 `User.Id`。在 API 密钥模式下，若 `JellyfinOptions.UserID` 不是 32 位十六进制 UUID（忽略 `-`），依次通过 `GET /Users`、`GET /Users/Me` 与 `GET /Users/Public` 解析（`/Users` 与 `/Users/Me` 均返回 `401` 时返回 `ErrJellyfinAccessDenied`，`403` 返回 `ErrJellyfinUserLookupDenied`）。密码与令牌仅驻留内存；URL 仅允许 `http`/`https` 并在记日志前剥离 userinfo。
- **与 Peach 并行时的非阻塞降级：** 当同时配置了已成功读取的 `Peach Data` 与 Jellyfin 服务器时，`Preview` 或 `Apply` 中的非取消类 Jellyfin 错误不再阻塞 Peach：`PreviewReport` 会标记 `JellyfinSkipped`、`JellyfinErrorCode` 及脱敏 `JellyfinError`/警告并继续处理 Peach（若预览阶段已跳过 Jellyfin，导入向导在执行 `Apply` 时同样跳过 Jellyfin）。仅配置 Jellyfin 的导入仍直接返回错误。
- **确定性解析、分页与主封面：** 解析番号前对 `ProviderIds` 键排序（跳过纯数字 `Tmdb`/`Tvdb`/`Imdb` ID）；使用 `SortOrder=Ascending&EnableUserData=true` 分页并按 ID 去重；解析 RFC 3339 `UserData.LastPlayedDate` 至 `ImportEditionProgressAt`；开启 `ImportCovers` 且本地/Peach 无封面时下载 `ImageTags["Primary"]`（`maxWidth=1200`、上限 10 MiB、魔数 MIME 校验）。

## 严格在线匹配、结构化预览码与任务中心（`#3`、`#17`）

- **目标库与仅匹配磁盘在线文件：** 指定 `TargetLibraryID` 时先校验存在性（`ErrUnknownTargetLibrary`），仅加载 `store.ListLibraryAvailableFiles` 并经 `os.Stat` 确认非目录。第一阶段 `external_identities` 查询同样受该在线集合门控，离线或已从磁盘删除的条目绝不泄露进导入。匹配顺序为 `external_id`、`content_hash`、`root_mapping`、`namespace_code` 与 `unique_basename`。
- **按来源独立导入选项（`SourceImportOptions`）：** `Request.PeachOptions` 与 `Request.JellyfinOptions` 允许分别开关每个来源的 `Metadata`、`Covers`、`Entities`、`Favorites` 与 `Progress`（例如从 Peach 导入资料与封面，而从 Jellyfin 仅导入收藏）。当 Jellyfin 仅导入收藏时，分页自动附带 `IsFavorite=true` 并跳过 Jellyfin 条目的时间轴不匹配挂起。当两个按来源结构体均省略时，继续兼容旧版顶层 `Import*` 布尔字段。
- **结构化预览行与时间轴保护：** 无番号条目的 `PreviewRow.Code` 保持为空（绝不泄露内部 `UNM:...` 键），并填充 `Title`、`MatchedBy`、`PeachFlags`（`metadata`、`cover`、`performers`、`tags`、`categories`、`favorite`、`rating`、`progress`）及可供本地化的 `ReasonCode`：
  - `merge_auto`
  - `hold_no_edition`、`hold_duration_mismatch`、`hold_ambiguous_editions`、`hold_unknown_duration`
  - `skip_no_local_file`、`skip_ambiguous_code`
- **字段锁与幂等性：** 导入使用 `Source = storage.SourceImport`，用户锁定字段优先；剪辑不匹配时将播放进度暂存至 `review_items` 而非继承错误时间戳；重复执行 `Apply` 保持幂等并将批次记入 `import_batches`。
- **任务中心进度与取消：** 发射单调递增的 `ProgressUpdate{Phase, Current, Total, Percent}`（`read_peach`、`read_jellyfin`、`index_local`、`match`、`apply`、`lists`、`done`），并在每次循环、分页与文件复制处检查 `ctx.Err()`。`Apply` 不再事后重复写入任务行，由 `core.Node.ApplyMigration` 统一托管 `import` `TaskRecord`、取消注册与节流进度更新。
