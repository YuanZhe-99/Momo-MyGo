# 自动化管理、Fetch 与安全整理

工作流 03 新增兼容 Peach 的元数据获取（Fetch）、冲突待审核队列、带 Dry Run 与一键撤销的文件整理引擎、防抖文件稳定监听器以及任务中心，均由 `media.db` 迁移版本 `3` 持久化，同时保持 `catalog.db` 严格轻量。

## 兼容 Peach 的 Fetch 与来源矩阵

`internal/fetch` 在 `media.db`（`fetch_providers`）中注册了与 Peach（`945ae9b` / amane `0.30.0`）一致的 8 类来源能力矩阵，外加可配置的 `custom` 自定义 JSON 目录 API（共 9 条默认行）：

1. **本地 NFO 与伴随文件（`local`）**：离线可用的伴随 `.nfo` 补全。
2. **官方厂牌目录（`official`）**：amane 29 家官方厂牌键以及 Prestige、FALENO 与 DAHLIA。
3. **通用元数据（`general`）**：r18.dev、DMM/FANZA、AVBase、JavBus 与 JavDB（带限流预算）。
4. **分类专用目录（`category`）**：MGStage、1pondo 与 AVSOX（按命名空间匹配）。
5. **FC2 目录（`fc2`）**：FC2 商品页、FC2CMADB、FC2PPV-DB、JAVten 与 JavArchive。
6. **可选 amane 来源（`amane_opt`）**：FC2Club、FreeJavBT 与 AIRAV（默认关闭，与 Peach 一致）。
7. **区域目录（`western`）**：Vixen Media Group、StashDB 与 ThePornDB（默认关闭，需用户 API Key）。
8. **人物与身份（`people`）**：Seesaa Wiki（支持 EUC-JP 解码）、av_neme、minnano-av、AVWikiDB、Instagram（严格要求用户自备 Header/Cookie，`RequireHeader`）与 Gfriends。
9. **自定义 JSON 目录 API（`custom`）**：用户可配置的 HTTP(S) `JSONCatalogProvider` 接口与可选 API Key（并支持新增 `custom_*` 自定义来源）。

`internal/fetch` 强制执行的规则：

- **条款与诚实状态**：不绕过验证码或访问控制，不提供资源搜索或下载。返回 HTTP `401`/`403`、`429` 或页面/JSON 结构变化的来源会干净暂停，不影响其他来源继续工作。网络来源默认关闭（`unverified` 或 `waiting_auth`），统一按主机限速，支持 FC2 纯数字 ID 抽取（`FC2NumericID`）、Next.js `__NEXT_DATA__`/JSON-LD/OpenGraph 解析、amane 29 家官方厂商域路由（`AmaneOfficialProvider`）、`western` API 密钥向 StashDB 与 ThePornDB 回退传递、Gfriends `Filetree.json` 内存 TTL 缓存以及作品演员向 `people` 适配器传播。29 家 amane 官方厂牌均已具备番号前缀映射（`AmanePrefixToMaker`）与域名（`AmaneMakerDomains`）。`StructuredHTMLProvider` 还支持同源搜索跳转详情（`SearchLinkPattern`，用于 JavDB、AVSOX、`minnano_av`、`av_neme`）、站点 DOM 表格/面板解析与 EUC-JP 解码。
- **封面与演员头像落盘、定向刷新与字段优先级**：启用 `DownloadMedia` 时，`FetchWorkWithOptions` 通过 `DownloadImageAsset`（仅 `http`/`https`、上限 10 MiB、内容类型校验、SHA-256 文件名、原子写入）下载封面（`CoverAsset`，跳过 `people` 头像）与演员头像（`PerformerAvatars` → `SetPerformerAvatarByName`，在 `UpsertWork` 后执行以便新入库演员立即获得头像）。支持 `ModeFillMissing`、`ModeFields`（定向字段刷新）、`ModeFullRefresh`、`OnlyProviderID` 单来源重试（绕过缓存）以及字段级来源优先级覆盖（`fetch_field_priorities`）。
- **字段锁定、手工审核优先与待审核队列**：用户锁定字段（`field_locks`）与手工已审核作品（`ReviewState == "reviewed"`）永远优先于自动 Fetch/导入更新（已审核作品仅允许补全空缺的未锁字段）。当多个已启用来源在发行日期、片商或演员等字段存在冲突时，自动进入 `review_items` 待用户确认而非盲目猜测。
- **可撤销溯源**：每次自动 Fetch 更新都会在 `fetch_provenance` 记录更新前快照（`UndoBatch` 并通过 `PublishWorkCatalogRevision` 同步多库目录修订），并在 `fetch_cache` 按 TTL 缓存查询结果。

## 安全文件整理、Dry Run 与一键撤销

`internal/organize` 渲染跨平台路径模板（`{Year}`、`{Studio}`、`{Series}`、`{Performer}`、`{Namespace}`、`{Code}`、`{Title}`、`{Edition}`、`{Resolution}`、`{Part}`、`{Ext}`），严格清洗非法字符、尾部句点、Windows 保留设备名与路径长度：

- **先 Dry Run 预览**：`PlanLibrary` 在不修改磁盘的前提下预览全部移动、伴随文件（`.nfo`、封面、字幕）与同名冲突；默认**绝不**覆盖目标位置已有文件。
- **先写恢复日志再移动**：`ApplyPlan` 在移动任何字节前先写入 `organize_batches` 与 `organize_ops`。同卷执行原子重命名；跨卷先复制到 `.momo-part`、流式校验 SHA-256、原子重命名、提交 `media.db`，最后才删除源文件。
- **一键撤销**：`UndoBatch` 逆序恢复视频、伴随文件与 `media.db` 路径，且绝不覆盖原位置新出现的文件。

## 文件稳定监听器与任务中心

- `internal/watcher` 轮询已注册库根目录，等待文件 `(size, mtime_ns)` 在连续静默周期内不再变化后才触发扫描，避免 NAS 拷贝或写入中途触发误扫；在线根目录下中途消失的未稳定文件会从 `pending` 清理，离线根目录保持状态不受影响。扫描完成后，`core.Node` 按配置依次触发 `AutoFetch`、高置信度自动整理（`mode == organize` 时运行 `autoOrganizeHighConfidence`，跳过 `local`、`pending` 审核作品与全部冲突），以及去重的后台 AV1 优化。
- `Node.ExportLibraryNFOs`（`POST /api/v1/libraries/{libraryID}/nfo/export`）支持批量导出伴随 `.nfo`，默认不覆盖已有文件。
- `media.db` 中的 `tasks` 表记录扫描、Fetch、整理、备份与 AV1 任务，支持暂停/继续/取消；`storage.RedactLog` 在落盘与界面展示前自动脱敏令牌、Cookie、API Key 与私有用户路径。
