# 自动化管理、Fetch 与安全整理

共享 `fetchcore` 引擎负责限流、验证暂停、字段合并及撤销，宿主提供授权适配器和各站凭据别名。文件签名回到基线时重置稳定计数。新的 `RecordKnown` 或 `Forget` 优先于遍历中的旧观察。

Momo MyGo 提供兼容 Peach 的元数据 Fetch、冲突待审核队列、Dry Run / 撤销文件整理、防抖文件系统稳定监听器与任务中心，同时保持 `catalog.db` 严格轻量，且凭据绝不进入 SQLite、日志、导出或同步。

## 兼容 Peach 的 Fetch 与来源矩阵

`internal/momo/providers` 在 `media.db`（`fetch_providers`）中注册 8 类 Peach（`945ae9b` / amane `0.30.0`）来源能力矩阵及可配置的 `custom` 自定义 JSON 目录 API（共 9 条默认行）：

1. **本地 NFO 与伴随文件（`local`）：** 离线可用的伴随 `.nfo` 补充。
2. **官方厂家目录（`official`）：** 29 家 amane 官方厂家键及 Prestige、FALENO、DAHLIA。
3. **综合元数据（`general`）：** r18.dev、DMM/FANZA、AVBase、JavBus 与 JavDB（限速）。
4. **分类专用目录（`category`）：** MGStage、1pondo 与 AVSOX（按命名空间匹配）。
5. **FC2 目录（`fc2`）：** FC2 product page、FC2CMADB、FC2PPV-DB、JAVten 与 JavArchive。
6. **可选目录（`amane_opt`）：** FC2Club、FreeJavBT 与 AIRAV（默认关闭；界面显示为 **Additional / 更多目录**）。
7. **其他地区目录（`western`）：** Vixen Media Group、StashDB 与 ThePornDB（默认关闭；需 API 密钥）。
8. **人物与身份（`people`）：** Seesaa Wiki（EUC-JP 解码）、av_neme、minnano-av、AVWikiDB、Instagram（`RequireHeader`）与 Gfriends。
9. **自定义 JSON 目录 API（`custom`）：** 用户可配置的 HTTP(S) `JSONCatalogProvider` 接口与可选 API 密钥（及用户新增的 `custom_*` 行）。

`internal/momo/providers` 强制执行的规则与最新加固：

- **条款、诚实错误分类与按站点独立凭据：** 不绕过 CAPTCHA 或访问控制；不下载或搜索媒体资源。网络来源默认关闭（`unverified` 或 `disabled`）。HTTP `403`/`451` 与反爬/CAPTCHA 验证页映射为 `ErrAccessBlocked`（`blocked` 状态），与 `ErrUnauthorized`（`401` 或被拒绝的 API 密钥）及 `ErrMissingCredential`（未配置的可选凭据）严格区分。在 `ChainProvider` 内，只要其他成员正常返回 `ErrNotFound`，单个受阻或未配置的成员不会污染整个分组；单次 HTTP 请求超时在调用方 `context.Context` 仍有效时不再中止其余来源。每个支持凭据的站点仅读取自身独立键（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram`、`custom*`），API 密钥与 Cookie 绝不跨站共用。`CheckProviders`（`POST /api/v1/sources/check`）以受限并发对已启用来源执行轻量连通性探测（不向已关闭分组或未配置密钥的站点发起请求），记录各站点状态与延迟并持久化聚合健康状态。`FetchWorkWithOptions` 自动跳过 `HealthStatus` 为 `paused`、`rate_limited` 或 `waiting_auth` 的已启用来源（除非经 `OnlyProviderID` 显式重试），且 `NewEngine` 启动时会清理 `v0.1.0`/`v0.1.1` 遗留在公开分组或 `western` 上的旧 `waiting_auth` 状态。
- **适配器修复：**
  - `AmaneOfficialProvider` 通过 `resolveAmanePrefix` 解析含内嵌数字的前缀（`T28` → `TOSATSU`、`MEYD2` → `TAMEIKEGORO`），将 `MEYD` 映射修正为 `TAMEIKEGORO`（`PPPD`/`PPPE` 保持 `OPPAI`），并为 `dmm` 与官方适配器补齐 5 位 CID 补零（`formatDMMCID`）。
  - `GfriendsProvider` 将 `Filetree.json` 响应体上限提升至 **32 MiB**（`doMetadataGETWithLimit`），大小写不敏感地剥离 `.jpg`/`.jpeg`/`.png`/`.webp`，并使用 `url.PathEscape` 转义路径段（保留 `?query` 且不重复转义 `%20`）。
  - `StructuredHTMLProvider` 对缺少结构化标题的 200-OK 页面返回 `ErrNotFound`（将 `ErrLayoutChanged` 留给畸形 JSON-LD/`__NEXT_DATA__`），在 `QueryPerformer` 为真时遍历全部去重人物，在 `?` 后改用 `url.QueryEscape`，并启用 `VerifyCodeMatch`（`javdb` 开启，最多校验 5 条 `/v/...` 链接与请求番号一致）。
- **按库覆盖（`#13`）：** 当媒体库设置 `FetchSourceScope = "custom"` 时，`FetchOptions.LibraryID` 叠加 `library_fetch_providers` 与 `library_fetch_field_priorities`（不修改全局 `fetch_providers` 的 `Enabled`/`Priority`），在 `Mode` 为空时采用 `lib.FetchMode`，优先读取该库文件的本地伴随文件，并为生成的 `review_items` 标记 `LibraryID`。
- **封面/头像/厂牌 Logo 落盘与字段优先级：** 开启 `DownloadMedia` 时，`DownloadImageAsset` 保存封面（跳过 `people` 头像）、人物头像（在 `UpsertWork` 之后执行，上限 10 MiB、SHA-256 文件名、原子写入），以及 JSON-LD `brand.logo` / `publisher.logo` 提供的可选厂牌 Logo（`SetStudioLogoByName`）。支持 `ModeFillMissing`、`ModeFields`、`ModeFullRefresh`、`OnlyProviderID` 与字段级优先级。
- **后台自动 Fetch 与速度级别：** 保存在 `node.json` 的本机设置（`FetchBackgroundEnabled`，默认 `true`；`FetchSpeed`，规范化为 `gentle` / `balanced` / `fast`，默认 `balanced`）通过 `Node.UpdateDeviceFetchSettings` 与 `GET`/`PUT /api/v1/sources/device-settings` 管理。`FetchSpeedSpec` 将 `gentle` 映射为每主机 `1500 ms`（并发 `1`）、`balanced` 为 `750 ms`（并发 `2`）、`fast` 为 `350 ms`（并发 `4`），立即更新共享 `HostRateLimiter` 并控制 `runFetchIDsWithOptions` 中的有界工作池。对于开启 `AutoFetch` 的非离线缓存媒体库，后台获取会在定期循环（`runBackgroundFetchLoop`，启动延迟 5 秒后每 15 分钟检查一次，单库冷却 10 分钟）、`ScanLibrary` 新增作品后、`watcher` 检测到新文件时以及 `AutoFetch` 从 `false → true` 切换时触发。每批仅查询 `Store.ListLibraryMissingMetadataMediaIDs`（上限 100 项）并经 `Engine.FilterUncachedMediaIDs` 过滤，跳过无可用在线来源或已有运行中 Fetch 任务的媒体库，避免产生空任务或未经请求的流量。
- **用户协助人机验证（绝不绕过）：** `doMetadataGETWithLimit`、`StructuredHTMLProvider` 与 `probeSite` 将 `Cf-Mitigated: challenge` 与交互式 CAPTCHA/人机验证页分类为 `*ChallengeError`（包装 `ErrAccessBlocked`，带 `IsChallenge: true` 与目标 URL），按站点在内存中记录 `PendingChallenge` 并在 `ChainProvider` 中通过 `ShouldSkipSite` 跳过等待验证的站点，使同组其他健康站点继续工作。当批次遇到新验证且没有其他已启用在线来源可推进时，任务以 `verification_required` 详情自动暂停。用户可在自身浏览器中打开经校验的 `http(s)` 链接（`mygo.Shell.OpenExternal`）亲自完成验证，按需粘贴仅保存在系统钥匙串（`fetch:<siteID>`，启动时为全部内置站点加载）的会话 Cookie，并通过界面或 `GET /api/v1/sources/challenges`、`POST /api/v1/sources/challenges/{siteID}/resolve`、`POST /api/v1/sources/challenges/{siteID}/skip` 调用 `Node.ResolveFetchChallenge`（或 `Node.SkipFetchChallenge`）。未配置凭据的可选 Cookie 或公开站点返回 HTTP `401` 时映射为 `blocked` 而非 `waiting_auth`。
- **字段锁、冲突检测与 `UndoBatch`：** 用户锁定字段（`field_locks`）与已审核作品（`ReviewState == "reviewed"`）始终优先。`detectConflicts` 覆盖 `title` 与 `series` 并跳过锁定字段（规范化别名键）；`currentFieldMap` 除核心字段外还包含 `translated_title` 与 `tags`，且 `Node.ResolveReviewItem` 同步应用 `translated_title`。`UndoBatch` 在 `workSnapshot` 中保存 `CoverAsset`、`TranslatedTitle` 与 `PublisherID`，并通过 `WorkMetadataUpdate.ClearFields` 在撤销时清空原本为空的未锁定字段，同时尊重 `field_locks` 与 `AppliedFields`。

## 安全文件整理、Dry Run 与撤销

`MyGo-MediaCore/organize` 渲染跨平台路径模板（`{Year}`、`{Studio}`、`{Series}`、`{Performer}`、`{Namespace}`、`{Code}`、`{Title}`、`{Edition}`、`{Resolution}`、`{Subtitle}`、`{Part}`、`{Ext}`），自动省略空的可选占位符（`{Edition}` 在 `Original`/`Standard`/`Default` 等普通版本时、`{Resolution}`、`{Subtitle}`、`{Part}`）连同包裹它的空括号与相邻悬空分隔符（`-`、`_`、`.`、空格），并支持按媒体库配置 `UnknownYearLabel`（默认 `"Unknown Year"`）与 `PartFormat`（`cd`、`num`、`num2`、`part`）：

- **先 Dry Run、排除恢复区、写日志与实时进度：** `PlanLibrary` 在不触碰磁盘的前提下预览所有移动、逐段伴随文件与同名冲突，并排除位于内部受管目录（`.momo-recovery`、`.momo-trash`、`.momo-archive`、`.momo-staging`）中的文件以及指向已被移入活跃 `sync_recovery` / `optimizer_recovery` 且磁盘缺失文件的陈旧记录。`ApplyPlan`（委托给 `ApplyPlanWithProgress`）先写入 `organize_batches` 与 `organize_ops`，并在执行前复核内部/恢复区路径，安全跳过预览后已被移入恢复区、删除或标为不可用的文件（`skipped_recovery` / `skipped_removed`）而不计为失败。同卷移动使用原子防覆盖重命名（`MyGo-MediaCore/safefs`）；跨卷移动先复制到 `.momo-part`、校验 SHA-256、原子重命名、提交 `media.db`，最后再删除源文件。`ApplyLibraryOrganizePlan` 在创建任务时立即通知订阅者，按节流周期上报 `ApplyProgress`（移动与伴随文件同步阶段 `0–99%`，完成后 `100%`），支持暂停/取消（`context.Canceled` 记为 `cancelled`），桌面端**整理**页展示实时 `scanBar` 进度条，并在重复清理、分集重排、恢复区还原或缺失记录清理后自动清空陈旧预览计划。
- **自动整理与变化前询问开关：** 媒体库首次显式成功点击应用正式进入整理模式（`organize_confirmed == 1`）后，`Node.triggerAutoOrganize`（按库合并去重，并通过 `orgOpMu` 与手动应用/撤销串行化）会在稳定监听器检测到新增/变更文件、`ScanLibrary` 新增或更新文件、Fetch/导入/手动编辑更新作品资料、待审核项解决以及保存整理模板/目录规则后自动执行——若已配置 `MissingCodeFolder`，也会自动归类无番号/`local` 文件（留空仍跳过）；本机元数据或规则变更后允许重排已同步文件，由对端经 `path_rev` 执行 0 字节移动。开启按库开关 `OrganizeConfirmChanges`（`libraries.organize_confirm_changes`，默认 `false`，支持 `PATCH /api/v1/libraries/{libraryID}`）可关闭自动移动，改为等待用户显式点击应用。在桌面端**整理**页，打开页面、切换媒体库、启用整理模式或在等待确认状态下保存规则时，会自动调用 `Node.PlanLibraryOrganizePreview` 刷新预览（即时纳入未保存的 `UnknownYearLabel` 与 `MissingCodeFolder` 输入）；只要尚未加载预览或输入框存在未保存改动，`org-apply` 按钮均保持可点（点击时先保存改动，未确认或开启询问时展示预览，否则直接应用）。`UndoOrganizeBatch` 绝不触发自动整理。
- **多段、纯大小写重命名与同步传播：** 确定性多段（`#24`）消歧、逐段伴随文件与两步纯大小写重命名详见 [library-and-playback.md](library-and-playback.md)。每次应用或撤销移动都会递增 `path_rev` 与 `sync_seq`（`SaveTemplate` 递增 `organize_template_rev`），使已配对 PC 仅执行 0 字节本地移动（`#19`）。`UndoBatch` 按逆序还原视频、伴随文件与路径，不覆盖新建文件。

## 稳定监听器与任务中心

- `MyGo-MediaCore/watcher` 在文件系统遍历与 `onReady` 回调期间不持有 `w.mu`，等待 `(size, mtime_ns)` 在连续静默周期内稳定，支持 `RecordKnown`/`Forget` 忽略同步/整理写入，在连续 `quietPolls` 次缺席报告消失前校验 `safefs.CheckRootHealth`，并跳过 `.`/`@`/`$RECYCLE.BIN`/`System Volume Information`。
- `Node.ExportLibraryNFOs`（`POST /api/v1/libraries/{libraryID}/nfo/export`）批量导出伴随 `.nfo` 文件，默认不覆盖。
- `media.db` 中的 `tasks` 追踪扫描、导入、Fetch、整理、同步/备份与 AV1 任务，支持暂停/继续/取消（`UpdateTask` 在 `< 0` 时保留 `progress_pct`；`CleanupStaleRunningTasks` 在启动时清理残留任务）；`storage.RedactLog` 在落盘或展示前脱敏令牌、Cookie、API 密钥与绝对/UNC 用户路径。
