# 自动化管理、Fetch 与安全整理

Momo MyGo 提供多来源元数据引擎（`MyGo-MediaCore/fetchcore` + `internal/momo/providers`）、并排对比的冲突待审核队列、带日志保护的预演（Dry Run）/ 撤销整理器、去抖动文件系统稳定性监听器与统一任务中心——始终保持 `catalog.db` 轻量纯净，并确保各类凭据绝不进入 SQLite、日志、导出包或节点同步。

## 兼容 Peach 的 Fetch 与来源矩阵

`internal/momo/providers` 在 `media.db`（`fetch_providers`）中注册了与 Peach（`945ae9b` / amane `0.30.0`）能力矩阵对齐的八大类内置来源分组，以及用户可配置的 `custom` JSON 目录接口：

1. **本地 NFO 与伴随文件（`local`）**：离线解析伴随 `<movie>` `.nfo` 文件与本地海报。
2. **官方厂家目录（`official`）**：直接对接 29 个 amane 官方厂家站点以及 Prestige、FALENO 和 DAHLIA（含内嵌数字前缀映射与 5 位 CID 零填充）。
3. **综合元数据（`general`）**：r18.dev、DMM/FANZA、AVBase、JavBus 与 JavDB（对候选详情链接执行 `VerifyCodeMatch` 番号核验）。
4. **分类目录（`category`）**：按规范命名空间路由的 MGStage、1pondo 与 AVSOX。
5. **FC2 目录（`fc2`）**：FC2 商品页、FC2CMADB、FC2PPV-DB、JAVten 与 JavArchive。FC2PPV-DB 使用 `https://fc2ppv-db.com/ja/videos/<id>` 并核对作品页标题中的编号，不沿用旧域名的凭据。JAVten 按数字编号搜索，只接受同一 HTTPS 来源下编号相符的详情页。卖家和相关推荐链接不能作为厂牌或出演者依据。
6. **附加目录（`amane_opt`）**：FC2Club、FreeJavBT 与 AIRAV（默认关闭）。
7. **海外区域目录（`western`）**：Vixen Media Group、StashDB 与 ThePornDB（默认关闭；凭 API Key 访问）。
8. **人物与头像（`people`）**：Seesaa Wiki（EUC-JP 解码）、av_neme、minnano-av、AVWikiDB、Instagram 与 Gfriends（支持最高 32 MiB 的 `Filetree.json` 索引与路径转义查询）。
9. **自定义 JSON 目录接口（`custom`）**：用户自定义的 HTTP(S) `JSONCatalogProvider` 接口与可选 API Key（含默认 `custom` 行与用户新增的 `custom_*` 条目）。

Fetch 严格执行以下合规、稳定与隐私边界：

- **默认关闭与站点级独立凭据**：所有在线来源初始均为关闭状态（`unverified` 或 `disabled`），绝不搜索或下载视频资源，且各站点凭据严格隔离在独立的系统钥匙串键名下（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram` 与 `custom*` 互不共用 API Key 或 Cookie）。`CheckProviders`（`POST /api/v1/sources/check`）仅并发探测已启用且已配置凭据的来源，记录单站点延迟与分组健康度。在 `ChainProvider` 链式查询中，单个站点因地区限制（HTTP `403`/`451` → `ErrAccessBlocked`）、未配可选凭据（`ErrMissingCredential`）或单次请求超时失败时，只要调用方 `context.Context` 仍有效，其余健康来源仍会继续执行。
- **三用途隔离的来源页**：**来源**页将元数据补全、在线浏览与下载资源检索严格分开。在线浏览与资源检索开关保存在本机，切换开关不会触发搜索；元数据页顶部按站点分组置顶显示待处理验证请求与受影响作品数，将最近一次检索结果与连接探测状态分开展示，并将按库覆盖、速率档位、字段优先级与自定义 JSON 接口收纳在可展开配置区。
- **人工辅助验证（零自动绕过）**：当站点返回人机验证挑战时，该请求保持挂起而其余健康来源继续执行。用户可在**来源**、**任务中心**或**作品详情**中亲自完成验证——具备[隔离网页内核](platform-notes.md)时，支持 Cookie 授权的站点可在独立隔离窗口中打开，完成后关闭桌面窗口或在 Android 上点击**复查**，系统即仅携带该站点作用域内允许用于重试的临时 Cookie 重新发起原请求。Momo MyGo 绝不读取系统浏览器配置档，也绝不自动解题绕过；外部浏览器会话保持独立，仅访问网页不会自动视为通过，复查失败后仍可继续重试、跳过站点或取消任务；无界面节点可调用 `POST /api/v1/sources/challenges/{siteID}/resolve` 或 `.../skip`。
- **后台自动获取与限速档位**：本机 `node.json` 保存设备级开关与速率设置（`FetchBackgroundEnabled` 默认 `true`；`FetchSpeed` 支持 `gentle` `1500 ms`/主机 × 1 并发、`balanced` `750 ms`/主机 × 2 并发、`fast` `350 ms`/主机 × 4 并发，可通过 `GET`/`PUT /api/v1/sources/device-settings` 实时更新共享限速器与工作池）。开启 `AutoFetch` 的在线媒体库会在启动后、扫描或监听器发现新作品及开启开关时自动对缺失元数据的未缓存作品执行有界批次获取（每批最多 100 部，15 分钟巡检周期与 10 分钟单库冷却时间）；若无已启用的健康在线来源，则不会创建空任务或发出请求。
- **按库覆盖、图片持久化与可撤销合并**：将 `FetchSourceScope` 设为 `"custom"` 的媒体库可在不改动全局来源开关的前提下叠加 `library_fetch_providers` 与 `library_fetch_field_priorities`。Fetch 支持 `ModeFillMissing`、`ModeFields`、`ModeFullRefresh` 与 `OnlyProviderID`，以 SHA-256 内容哈希文件名原子保存封面、人物头像与 JSON-LD 厂家标志（上限 `10 MiB`），无条件尊重 `field_locks` 与已审核（`reviewed`）作品，将未锁定字段的多源分歧（标题、译名、系列、厂家、发行日、人物、标签）送入 `review_items`，并在 `fetch_provenance` 中保存更新前快照以支持 `UndoBatch` 一键回退（包括通过 `ClearFields` 清空原本为空的未锁定字段）。

## 安全文件整理、预演（Dry Run）与撤销

`MyGo-MediaCore/organize` 负责跨平台渲染路径模板（`{Year}`、`{Studio}`、`{Series}`、`{Performer}`、`{Namespace}`、`{Code}`、`{Title}`、`{Edition}`、`{Resolution}`、`{Subtitle}`、`{Part}`、`{Ext}`），自动清理为空的可选占位符及其外围空括号和相邻多余分隔符，并支持按库配置 `UnknownYearLabel`、`PartFormat` 与 `MissingCodeFolder`：

- **预演（Dry Run）、内部目录排除与日志化提交**：`PlanLibrary`（以及支持未保存表单草稿实时预览的 `PlanLibraryOrganizePreview`）在不改动磁盘的前提下完整预览每个视频与逐段伴随文件的目标路径及同名冲突，自动排除内部受管目录（`.momo-recovery`、`.momo-trash`、`.momo-archive`、`.momo-staging`）及活跃恢复区条目。`ApplyPlanWithProgress` 先写入 `organize_batches` 与 `organize_ops` 持久化日志，对预览后已移入恢复区或被移除的文件安全记为跳过（`skipped_recovery` / `skipped_removed`）而不计入失败；同卷移动采用系统级零覆盖原子重命名（`safefs.LinkOrMoveNoOverwrite`），跨卷移动先复制至 `.momo-part` 并完成全量 SHA-256 校验、原子改名及 `media.db` 提交后才删除源文件，同时推送 `0–100%` 实时进度并支持暂停与取消。
- **自动整理与手动确认开关**：媒体库首次显式执行 `ApplyLibraryOrganizePlan` 确认进入整理模式（`organize_confirmed = 1`）后，`Node.triggerAutoOrganize`（按库合并、通过 `orgOpMu` 与手动应用 / 撤销串行互斥）会在稳定性监听器就绪、媒体库扫描新增或更新、Fetch 完成、导入合并、手动编辑元数据、处理完待审核项及保存模板规则后自动整理相关文件；若开启按库 `OrganizeConfirmChanges` 开关（`libraries.organize_confirm_changes`），则会抑制自动移动并等待用户在界面中预览确认后再应用。
- **零字节跨机传播与一键撤销**：每次应用或撤销整理均会递增 `path_rev` 与 `sync_seq`（修改模板递增 `organize_template_rev`），使开启 `Sync` 的配对电脑直接通过 0 字节本地原子移动对齐目录。`UndoBatch` 按逆序恢复视频与伴随文件且绝不覆盖新产生的文件，也不会重新触发自动整理。

## 稳定性监听器与任务中心

- **文件系统稳定性监听器（`MyGo-MediaCore/watcher`）**：在不跨目录遍历持锁的前提下轮询媒体库根目录，等待连续多个周期观测到一致的 `(size, mtime_ns)` 后再触发处理（若文件退回旧特征则重置稳定计数），令并发写入的 `RecordKnown` 与 `Forget` 优先于进行中的遍历以避免内部写操作反复触发，并在上报文件消失前复核 `safefs.CheckRootHealth`。
- **伴随 NFO 批量导出**：`Node.ExportLibraryNFOs`（`POST /api/v1/libraries/{libraryID}/nfo/export`）支持按库批量导出 `<movie>` `.nfo` 文件，默认绝不覆盖已有文件。
- **任务中心**：`media.db` 中的 `tasks` 统一追踪扫描、导入、Fetch、整理、同步 / 备份与 AV1 优化任务并支持暂停、继续与取消（与独立的**下载中心**队列互不干扰）；启动时 `CleanupStaleRunningTasks` 自动清理异常遗留的运行态记录，`storage.RedactLog` 在落盘与展示前自动脱敏所有 Bearer 令牌、认证请求头、Cookie、API 密钥以及本机绝对路径与 UNC 路径。
