# 自动化管理、Fetch 与安全整理

Momo MyGo 提供多来源元数据引擎（`MyGo-MediaCore/fetchcore` + `internal/momo/providers`）、并排对比的冲突待审核队列、带日志保护的预演（Dry Run）/ 撤销整理器、去抖动文件系统稳定性监听器与统一任务中心——始终保持 `catalog.db` 轻量纯净，并确保各类凭据绝不进入 SQLite、日志、导出包或节点同步。

## Fetch 来源与 Peach 对照

`internal/momo/providers` 在 `media.db`（`fetch_providers`）中注册八类内置来源和可配置的 JSON 接口。[与 Peach 对照](upstream.md)时，需要核对实际查询了哪些站点、何时停止、采信哪些字段，以及受阻的查询如何继续。即使两款应用列出的站点相同，结果也可能不同。

1. **本地 NFO 与伴随文件（`local`）**：离线解析伴随 `<movie>` `.nfo` 文件与本地海报。
2. **官方厂家目录（`official`）**：直接对接 29 个 amane 官方厂家站点以及 Prestige、FALENO 和 DAHLIA（含内嵌数字前缀映射与 5 位 CID 零填充）。
3. **综合元数据（`general`）**：r18.dev、DMM/FANZA、AVBase、JavBus 与 JavDB（对候选详情链接执行 `VerifyCodeMatch` 番号核验）。
4. **分类目录（`category`）**：按规范命名空间路由的 MGStage、1pondo 与 AVSOX。
5. **FC2 目录（`fc2`）**：FC2 商品页、FC2CMADB、FC2PPV-DB、JAVten 与 JavArchive。FC2PPV-DB 使用 `https://fc2ppv-db.com/ja/videos/<id>` 并核对作品页标题中的编号，不沿用旧域名的凭据。JAVten 按数字编号搜索，只接受同一 HTTPS 来源下编号相符的详情页。卖家和相关推荐链接不能作为厂牌或出演者依据。
6. **附加目录（`amane_opt`）**：FC2Club、FreeJavBT 与 AIRAV（默认关闭）。
7. **海外区域目录（`western`）**：Vixen Media Group、StashDB 与 ThePornDB（默认关闭；凭 API Key 访问）。
8. **人物与头像（`people`）**：Seesaa Wiki（EUC-JP 解码）、av_neme、minnano-av、AVWikiDB、Instagram 与 Gfriends（支持最高 32 MiB 的 `Filetree.json` 索引与路径转义查询）。
9. **自定义 JSON 目录接口（`custom`）**：用户自定义的 HTTP(S) `JSONCatalogProvider` 接口与可选 API Key（含默认 `custom` 行与用户新增的 `custom_*` 条目）。

综合分组会从后续适用站点补齐缺少的标题、发行日期、厂商或人物字段。FC2 分组检查标签而非厂商，并核对 FC2CMADB 文章的数字编号。JavDB 仍需单独启用综合分组。JavDB 和 AVSOX 的搜索结果须在详情页核实番号。人物搜索须核对姓名后才能采用头像。仅凭 MGStage 的演出名义无法认定人物身份。同一分组优先保留较早取得的值。跨分组时，Fetch 依照用户的字段优先级取值，并将冲突送交审核。

官方分组根据已识别的番号前缀或唯一的本地厂商线索选择一家厂商。日期形式的番号无法单独确定发行方，因此查询 1pondo 还需本地路径中有对应线索。路径只在本机用于判断。DMM 根据推算的 CID 读取商品页，并核对页面返回的商品标识。年龄确认须由用户亲自完成，确认页不提供影片资料。需要另行检索目录才能确定 CID 的条目仍可能漏掉。

合并前，适配器会规范空白字符，对演员和标签去重并保留首次出现的写法，同时核对日历日期。DMM 时间戳按日本当地日期处理。若某字段的日期无效，仍可采用其他字段中的有效日期。

Fetch 严格执行以下合规、稳定与隐私边界：

- **默认关闭与站点级独立凭据**：所有在线来源初始均为关闭状态（`unverified` 或 `disabled`），绝不搜索或下载视频资源，且各站点凭据严格隔离在独立的系统钥匙串键名下（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram` 与 `custom*` 互不共用 API Key 或 Cookie）。`CheckProviders`（`POST /api/v1/sources/check`）仅并发探测已启用且已配置凭据的来源，记录单站点延迟与分组健康度。在 `ChainProvider` 链式查询中，单个站点因地区限制（HTTP `403`/`451` → `ErrAccessBlocked`）、未配可选凭据（`ErrMissingCredential`）或单次请求超时失败时，只要调用方 `context.Context` 仍有效，其余健康来源仍会继续执行。
- **三用途隔离的来源页**：**来源**页将元数据补全、在线浏览与下载资源检索严格分开。在线浏览与资源检索开关保存在本机，切换开关不会触发搜索；元数据页顶部按站点分组置顶显示待处理验证请求与受影响作品数，将最近一次检索结果与连接探测状态分开展示，并将按库覆盖、速率档位、字段优先级与自定义 JSON 接口收纳在可展开配置区。
- **网站请求**。站点连接检查、搜索和详情页均由隔离浏览器读取，包括 r18.dev 和 1pondo 的 JSON 文档。浏览器在不携带凭据的独立视图中加载位图，并重新编码为静态图片。Fetch 每张图片上限为 10 MiB，[在线浏览](webmedia.md)为 5 MiB。两者均限制在 1,200 万像素以内，任一边不得超过 8,192 像素。Gfriends 索引、密钥认证服务和自定义 JSON 接口使用各自的专用客户端。若没有受支持的浏览器，网站查询会提示不可用。详见[平台要求](platform-notes.md)。
- **手动查询优先**。手动查询的单部作品依次优先处理。批量任务保留已有候选和待验证请求，验证计时暂停，直到手动队列处理完毕。跳过操作只针对当前提示，迟到的响应无法关闭新的验证请求。触发限流的主机仍须等待。
- **人工验证**。一个站点要求验证时，其他站点可以继续查询。引擎在内存中保留原始查询、任务、批次、指定字段和已有候选。手动获取时，应用在前台一次最多打开一个[独立窗口](platform-notes.md)。后台任务显示提示。可从**来源**、**任务中心**或**作品详情**重新打开。窗口会显示等待处理的作品数，或注明本次仅检查连接。
- **连接检查**。Fetch 优先在已打开的独立窗口中复查原页面。若站点支持可选 Cookie，也可以在隔离浏览器中使用经确认的临时 Cookie。单独检查连接只测试能否访问站点，不保存登录状态，也不更新作品资料。除非正在复查，首次查询作品时会取代尚未处理的连接检查。
- **从账号页返回**。验证窗口允许在来源已登记的登录域名之间通过 HTTPS 跳转。DMM 的范围包括 `dmm.co.jp`、`dmm.com` 及其子域名。请亲自完成网站验证，再在桌面端选择**返回原页并复查**，或在 Android 上点按**复查**。应用会在同一临时会话中重试原请求，只从原 HTTPS 主机上请求的页面读取资料。作品复查成功后，若浏览器允许读取 Cookie，应用可以保存符合条件的 Cookie。选择**跳过此来源继续**可解除作品对该站点的等待。关闭窗口、选择**稍后处理**、锁定应用或将 Android 应用切到后台都会结束临时会话，不会发起新的复查。
- **同站其他作品**。在独立窗口中匹配成功或明确未命中后，Fetch 会卸载网页，保留隔离会话，闲置 15 分钟后清除。手动获取另一部作品时，若同一站点的同一 HTTPS 主机要求验证，Fetch 会先在该会话中重试一次新作品的请求，仍需验证时才再次提示。每部作品单独核对身份、字段锁和审核决定。跳过站点、在来源页更改凭据或停用来源会清除对应会话。锁定应用、系统挂起、关闭主窗口或将 Android 应用切到后台会清除所有会话。已保存的 Cookie 与当前视图分开管理。新视图可在同一站点、同一用途下复用，直到 Cookie 过期、网站注销登录或用户[主动清除](user-guide.md)。保存网站登录状态会替换该来源手动填写的 Cookie。
- **复查结果**。匹配成功或来源明确报告查无结果，都会结束这次查询的等待。遇到登录表单、页面结构变化或再次要求验证时，原查询继续等待。若详情页要求二次验证，请在原隔离窗口内完成并再次确认。支持浏览器内读取时，JavDB 和 JAVten 会在离开该页前核对作品身份。即使站点已匹配，也可能还需要人工审核，锁定的字段会保持原值。最终结果请查看任务和作品。Momo MyGo 不读取外部浏览器配置，也不会自动解题。无界面节点可调用 `POST /api/v1/sources/challenges/{siteID}/resolve` 或 `.../skip`。
- **请求间隔**。本机的 `FetchSpeed` 决定同一主机的最短请求间隔和总并发数。`gentle` 间隔 4 秒、并发 1，`balanced` 间隔 2 秒、并发 1，`fast` 间隔 1 秒、并发 2。同一主机每次只处理一个请求。JavDB 的最短间隔为 3 秒。服务器要求等待时，优先遵守其冷却时间。连接检查、验证复查和图片读取也使用同一个 `HostRateLimiter`。
- **后台自动获取**。通过 `GET` 和 `PUT /api/v1/sources/device-settings` 可读取和更新本机 `node.json` 中的 `FetchSpeed` 和 `FetchBackgroundEnabled`（默认开启）。启用 `AutoFetch` 的媒体库会在启动后、扫描或监听发现新作品时、开启开关时及每隔 15 分钟检查一次，每批最多处理 100 部未缓存且资料不全的作品。每个媒体库的冷却时间为 10 分钟。未启用任何在线来源时，检查不会创建任务。
- **审核决定**。自动获取跳过待审核和已审核的作品。手动获取仍可补齐缺失资料。只有本次可以修改、未锁定的标题、系列、厂家、发行日或人物分歧会进入 `review_items`。同一字段的候选值不变时保留原审核记录和决定。可修改字段出现新候选值时仍可送审。同一作品已有多份完全相同的 Fetch 待审核记录时，处理一份即可一并关闭其余副本。
- **按库覆盖、图片持久化与撤销**。将 `FetchSourceScope` 设为 `"custom"` 的媒体库可在不改动全局来源开关的前提下叠加 `library_fetch_providers` 与 `library_fetch_field_priorities`。Fetch 支持 `ModeFillMissing`、`ModeFields`、`ModeFullRefresh` 与 `OnlyProviderID`，以 SHA-256 内容哈希文件名原子保存封面、人物头像与 JSON-LD 厂家标志（上限 `10 MiB`），保护 `field_locks` 与已审核作品的非空字段，并在 `fetch_provenance` 中保存更新前快照以支持 `UndoBatch` 一键回退（包括通过 `ClearFields` 清空原本为空的未锁定字段）。

## 安全文件整理、预演（Dry Run）与撤销

`MyGo-MediaCore/organize` 负责跨平台渲染路径模板（`{Year}`、`{Studio}`、`{Series}`、`{Performer}`、`{Namespace}`、`{Code}`、`{Title}`、`{Edition}`、`{Resolution}`、`{Subtitle}`、`{Part}`、`{Ext}`），自动清理为空的可选占位符及其外围空括号和相邻多余分隔符，并支持按库配置 `UnknownYearLabel`、`PartFormat` 与 `MissingCodeFolder`：

- **预演（Dry Run）、内部目录排除与日志化提交**：`PlanLibrary`（以及支持未保存表单草稿实时预览的 `PlanLibraryOrganizePreview`）在不改动磁盘的前提下完整预览每个视频与逐段伴随文件的目标路径及同名冲突，自动排除内部受管目录（`.momo-recovery`、`.momo-trash`、`.momo-archive`、`.momo-staging`）及活跃恢复区条目。`ApplyPlanWithProgress` 先写入 `organize_batches` 与 `organize_ops` 持久化日志，对预览后已移入恢复区或被移除的文件安全记为跳过（`skipped_recovery` / `skipped_removed`）而不计入失败；同卷移动采用系统级零覆盖原子重命名（`safefs.LinkOrMoveNoOverwrite`），跨卷移动先复制至 `.momo-part` 并完成全量 SHA-256 校验、原子改名及 `media.db` 提交后才删除源文件，同时推送 `0–100%` 实时进度并支持暂停与取消。
- **自动整理与手动确认开关**：媒体库首次显式执行 `ApplyLibraryOrganizePlan` 确认进入整理模式（`organize_confirmed = 1`）后，`Node.triggerAutoOrganize`（按库合并、通过 `orgOpMu` 与手动应用 / 撤销串行互斥）会在稳定性监听器就绪、媒体库扫描新增或更新、Fetch 完成、导入合并、手动编辑元数据、处理完待审核项及保存模板规则后自动整理相关文件；若开启按库 `OrganizeConfirmChanges` 开关（`libraries.organize_confirm_changes`），则会抑制自动移动并等待用户在界面中预览确认后再应用。
- **零字节跨机传播与一键撤销**：每次应用或撤销整理均会递增 `path_rev` 与 `sync_seq`（修改模板递增 `organize_template_rev`），使开启 `Sync` 的配对电脑直接通过 0 字节本地原子移动对齐目录。`UndoBatch` 按逆序恢复视频与伴随文件且绝不覆盖新产生的文件，也不会重新触发自动整理。

## 稳定性监听器与任务中心

- **文件系统稳定性监听器（`MyGo-MediaCore/watcher`）**：在不跨目录遍历持锁的前提下轮询媒体库根目录，等待连续多个周期观测到一致的 `(size, mtime_ns)` 后再触发处理（若文件退回旧特征则重置稳定计数），令并发写入的 `RecordKnown` 与 `Forget` 优先于进行中的遍历以避免内部写操作反复触发，并在上报文件消失前复核 `safefs.CheckRootHealth`。
- **伴随 NFO 批量导出**：`Node.ExportLibraryNFOs`（`POST /api/v1/libraries/{libraryID}/nfo/export`）支持按库批量导出 `<movie>` `.nfo` 文件，默认绝不覆盖已有文件。
- **任务中心**：`media.db` 中的 `tasks` 统一追踪扫描、导入、Fetch、整理、同步 / 备份与 AV1 优化任务并支持暂停、继续与取消（与独立的**下载中心**队列互不干扰）；启动时 `CleanupStaleRunningTasks` 自动清理异常遗留的运行态记录，`storage.RedactLog` 在落盘与展示前自动脱敏所有 Bearer 令牌、认证请求头、Cookie、API 密钥以及本机绝对路径与 UNC 路径。
