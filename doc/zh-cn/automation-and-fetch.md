# 自动化管理、Fetch 与安全整理

Momo MyGo 提供兼容 Peach 的元数据 Fetch、冲突待审核队列、Dry Run / 撤销文件整理、防抖文件系统稳定监听器与任务中心，同时保持 `catalog.db` 严格轻量，且凭据绝不进入 SQLite、日志、导出或同步。

## 兼容 Peach 的 Fetch 与来源矩阵

`internal/fetch` 在 `media.db`（`fetch_providers`）中注册 8 类 Peach（`945ae9b` / amane `0.30.0`）来源能力矩阵及可配置的 `custom` 自定义 JSON 目录 API（共 9 条默认行）：

1. **本地 NFO 与伴随文件（`local`）：** 离线可用的伴随 `.nfo` 补充。
2. **官方厂家目录（`official`）：** 29 家 amane 官方厂家键及 Prestige、FALENO、DAHLIA。
3. **综合元数据（`general`）：** r18.dev、DMM/FANZA、AVBase、JavBus 与 JavDB（限速）。
4. **分类专用目录（`category`）：** MGStage、1pondo 与 AVSOX（按命名空间匹配）。
5. **FC2 目录（`fc2`）：** FC2 product page、FC2CMADB、FC2PPV-DB、JAVten 与 JavArchive。
6. **可选目录（`amane_opt`）：** FC2Club、FreeJavBT 与 AIRAV（默认关闭；界面显示为 **Additional / 更多目录**）。
7. **其他地区目录（`western`）：** Vixen Media Group、StashDB 与 ThePornDB（默认关闭；需 API 密钥）。
8. **人物与身份（`people`）：** Seesaa Wiki（EUC-JP 解码）、av_neme、minnano-av、AVWikiDB、Instagram（`RequireHeader`）与 Gfriends。
9. **自定义 JSON 目录 API（`custom`）：** 用户可配置的 HTTP(S) `JSONCatalogProvider` 接口与可选 API 密钥（及用户新增的 `custom_*` 行）。

`internal/fetch` 强制执行的规则与最新加固：

- **条款、诚实错误分类与按站点独立凭据：** 不绕过 CAPTCHA 或访问控制；不下载或搜索媒体资源。网络来源默认关闭（`unverified` 或 `disabled`）。HTTP `403`/`451` 与反爬/CAPTCHA 验证页映射为 `ErrAccessBlocked`（`blocked` 状态），与 `ErrUnauthorized`（`401` 或被拒绝的 API 密钥）及 `ErrMissingCredential`（未配置的可选凭据）严格区分。在 `ChainProvider` 内，只要其他成员正常返回 `ErrNotFound`，单个受阻或未配置的成员不会污染整个分组；单次 HTTP 请求超时在调用方 `context.Context` 仍有效时不再中止其余来源。每个支持凭据的站点仅读取自身独立键（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram`、`custom*`），API 密钥与 Cookie 绝不跨站共用。`CheckProviders`（`POST /api/v1/sources/check`）以受限并发对已启用来源执行轻量连通性探测（不向已关闭分组或未配置密钥的站点发起请求），记录各站点状态与延迟并持久化聚合健康状态。`FetchWorkWithOptions` 自动跳过 `HealthStatus` 为 `paused`、`rate_limited` 或 `waiting_auth` 的已启用来源（除非经 `OnlyProviderID` 显式重试），且 `NewEngine` 启动时会清理 `v0.1.0`/`v0.1.1` 遗留在公开分组或 `western` 上的旧 `waiting_auth` 状态。
- **适配器修复：**
  - `AmaneOfficialProvider` 通过 `resolveAmanePrefix` 解析含内嵌数字的前缀（`T28` → `TOSATSU`、`MEYD2` → `TAMEIKEGORO`），将 `MEYD` 映射修正为 `TAMEIKEGORO`（`PPPD`/`PPPE` 保持 `OPPAI`），并为 `dmm` 与官方适配器补齐 5 位 CID 补零（`formatDMMCID`）。
  - `GfriendsProvider` 将 `Filetree.json` 响应体上限提升至 **32 MiB**（`doMetadataGETWithLimit`），大小写不敏感地剥离 `.jpg`/`.jpeg`/`.png`/`.webp`，并使用 `url.PathEscape` 转义路径段（保留 `?query` 且不重复转义 `%20`）。
  - `StructuredHTMLProvider` 对缺少结构化标题的 200-OK 页面返回 `ErrNotFound`（将 `ErrLayoutChanged` 留给畸形 JSON-LD/`__NEXT_DATA__`），在 `QueryPerformer` 为真时遍历全部去重人物，在 `?` 后改用 `url.QueryEscape`，并启用 `VerifyCodeMatch`（`javdb` 开启，最多校验 5 条 `/v/...` 链接与请求番号一致）。
- **按库覆盖（`#13`）：** 当媒体库设置 `FetchSourceScope = "custom"` 时，`FetchOptions.LibraryID` 叠加 `library_fetch_providers` 与 `library_fetch_field_priorities`（不修改全局 `fetch_providers` 的 `Enabled`/`Priority`），在 `Mode` 为空时采用 `lib.FetchMode`，优先读取该库文件的本地伴随文件，并为生成的 `review_items` 标记 `LibraryID`。
- **封面/头像/厂牌 Logo 落盘与字段优先级：** 开启 `DownloadMedia` 时，`DownloadImageAsset` 保存封面（跳过 `people` 头像）、人物头像（在 `UpsertWork` 之后执行，上限 10 MiB、SHA-256 文件名、原子写入），以及 JSON-LD `brand.logo` / `publisher.logo` 提供的可选厂牌 Logo（`SetStudioLogoByName`）。支持 `ModeFillMissing`、`ModeFields`、`ModeFullRefresh`、`OnlyProviderID` 与字段级优先级。
- **字段锁、冲突检测与 `UndoBatch`：** 用户锁定字段（`field_locks`）与已审核作品（`ReviewState == "reviewed"`）始终优先。`detectConflicts` 覆盖 `title` 与 `series` 并跳过锁定字段（规范化别名键）。`UndoBatch` 在 `workSnapshot` 中保存 `CoverAsset`、`TranslatedTitle` 与 `PublisherID`，并通过 `WorkMetadataUpdate.ClearFields` 在撤销时清空原本为空的未锁定字段，同时尊重 `field_locks` 与 `AppliedFields`。

## 安全文件整理、Dry Run 与撤销

`internal/organize` 渲染跨平台路径模板（`{Year}`、`{Studio}`、`{Series}`、`{Performer}`、`{Namespace}`、`{Code}`、`{Title}`、`{Edition}`、`{Resolution}`、`{Part}`、`{Ext}`）：

- **先 Dry Run、移动前写日志：** `PlanLibrary` 在不触碰磁盘的前提下预览所有移动、逐段伴随文件与同名冲突。`ApplyPlan` 先写入 `organize_batches` 与 `organize_ops`。同卷移动使用原子防覆盖重命名（`internal/safefs`）；跨卷移动先复制到 `.momo-part`、校验 SHA-256、原子重命名、提交 `media.db`，最后再删除源文件。
- **多段、纯大小写重命名与同步传播：** 确定性多段（`#24`）消歧、逐段伴随文件与两步纯大小写重命名详见 [library-and-playback.md](library-and-playback.md)。每次应用或撤销移动都会递增 `path_rev` 与 `sync_seq`（`SaveTemplate` 递增 `organize_template_rev`），使已配对 PC 仅执行 0 字节本地移动（`#19`）。`UndoBatch` 按逆序还原视频、伴随文件与路径，不覆盖新建文件。

## 稳定监听器与任务中心

- `internal/watcher` 在文件系统遍历与 `onReady` 回调期间不持有 `w.mu`，等待 `(size, mtime_ns)` 在连续静默周期内稳定，支持 `RecordKnown`/`Forget` 忽略同步/整理写入，在连续 `quietPolls` 次缺席报告消失前校验 `safefs.CheckRootHealth`，并跳过 `.`/`@`/`$RECYCLE.BIN`/`System Volume Information`。
- `Node.ExportLibraryNFOs`（`POST /api/v1/libraries/{libraryID}/nfo/export`）批量导出伴随 `.nfo` 文件，默认不覆盖。
- `media.db` 中的 `tasks` 追踪扫描、导入、Fetch、整理、同步/备份与 AV1 任务，支持暂停/继续/取消（`UpdateTask` 在 `< 0` 时保留 `progress_pct`；`CleanupStaleRunningTasks` 在启动时清理残留任务）；`storage.RedactLog` 在落盘或展示前脱敏令牌、Cookie、API 密钥与绝对/UNC 用户路径。
