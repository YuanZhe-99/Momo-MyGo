# 本地媒体库与播放

Momo MyGo 默认就地索引本地磁盘与已挂载的 NAS 目录；除非用户显式执行整理计划，否则绝不移动、重命名或覆盖源文件。

## 两阶段增量扫描与根目录保护

`internal/scanner`（`ScanLibraryWithOptions`；旧版 `ScanLibrary` 仍以 `ComputeFullHash: true` 保持兼容）遍历媒体库的每个注册根目录，先提交 `media.db` 变更，再更新 `catalog.db` 可用性：

- **两阶段进度与任务中心（`#4`、`#7`）：** 依次执行四个阶段（`discover`、`scan`、`reconcile`、`done`），通过 `dirHasSidecar` 提示在纯视频目录跳过冗余 `os.Stat` 调用，提供节流 `ScanProgress` 回调（默认 `250 ms`）、即时 `ctx.Err()` 取消检查以及可选的快速哈希优先初扫（`ComputeFullHash: false`）。`core.Node` 将扫描封装为可取消的 `scan` `TaskRecord`，并做按库互斥去重与节流界面刷新。
- **根健康、空挂载与批量删除保护（`#21`）：** 遍历前调用 `safefs.CheckRootHealth`（O(1) `os.Stat`、`ReadDir(16)`、`.momo-root-id` 标记校验及忽略 `.DS_Store`、`Thumbs.db`、`desktop.ini`、`$RECYCLE.BIN`、`System Volume Information` 等系统垃圾的空挂载检测）。健康可写根目录经 `safefs.EnsureRootMarker` 写入 `.momo-root-id`（只读挂载干净跳过）。异常根目录发射**零条**墓碑并触发 `OnRootGuard`。遍历与重关联结束后（且 0 个跳过子目录错误），若满足 `(prior >= 10 && vanished*2 >= prior) || (prior >= 3 && vanished == prior)`，则 `safefs.ShouldTripMassDeleteGuard` 触发 `mass_delete_guard`，同样发射零条墓碑。
- **错误隔离与 `missing_streak >= 2`：** 单文件 `FastHash`/`Analyze` 与 `WalkDir` 错误会被记录（上限 200 条脱敏 `ScanError`）而不中断整次扫描；出错路径与子树绝不递增 `missing_streak` 或置 `available = 0`。健康根目录上缺失的文件仅在连续 `missing_streak >= 2` 次缺席后才发射 `sync_file_tombstone`；重新出现时清零计数、清除墓碑并递增 `content_rev`。
- **NFC/大小写对账、重关联与匹配：** 结合 NFC 与大小写折叠匹配路径（探测根目录大小写敏感性与 `os.SameFile`）。未变更快速路径在不引起序号抖动的情况下修复缺失或陈旧的 `catalog.db` 行。重关联使用 `probe.FastHash`（`fh1:` 64 KiB 首尾 + 小端字节大小；若候选已有哈希则校验全量 SHA-256）。扩展支持 `.flv`、`.rmvb`、`.vob`、`.mpg`、`.mpeg`、`.3gp`、`.iso`；番号解析支持父目录名回退（止于 `cleanRoot`）；`cacheAsset` 上限 20 MiB；会从直接父目录名补齐缺失的 `CutProfile` 与 `ReleaseTraits` 标记（将 `uncensored` + `UncensoredLeak` 版本标记为 `Uncensored Leak`），为 `edition_unknown` 待审核项写入 `LibraryID`，并在未变更快速路径及重命名文件重关联后检查无番号且未锁定 `"code"` 的作品，经 `Store.ReassignWorkIdentity` 自动无损重新归类（保留元数据、封面、锁定、用户数据、`FileID` 与 `EditionID`，且不再因存在无冲突伴随 NFO 或已 `reviewed` 状态而跳过）；通过 `CutKindForProfile` 与 `SameReencode` 统一替代编码（保持多段 `PartNumber` 槽位及 `-UC`/`-DC`/`-VR`/不同时长分离）；元数据/mtime 重扫保留 AV1 谱系（外部原位字节替换时清除）。

## 容器探测、伴随 NFO、整理与文件监听

- **`internal/probe`：** 以纯 Go（`CGO_ENABLED=0`）解析 ISO BMFF（`mp4`/`mov`/`m4v`，限制 4,096 个 box 与上下文超时）与 Matroska/WebM（`mkv`/`webm`）头信息，计算 `FastHash` 与流式 SHA-256，并在 `DefaultFFprobeTimeout`（`10 s`、`WaitDelay = 2 s`、`-analyzeduration 5000000 -probesize 5000000`）约束下按需调用 `ffprobe`。
- **`internal/nfo`：** 解析兼容 Kodi、Jellyfin 与 Peach 的 `<movie>` XML（支持 UTF-8 BOM、嵌套/扁平 `<set>`、去重 `<genre>` + `<tag>`、多 ID 确定性解析：优先显式 `<num>`，其次唯一 `<uniqueid default="true">`，否则 `""` 并保留 `ConflictingCodes`），并在库根目录内发现伴随封面（含 `.webp`）。
- **`internal/organize` 多段整理与安全（`#19`、`#24`）：** 复用 `identity.ParseCode` 与 `FormatPartTag`（`cd1`、`cd2` 等），按 `(sync_file_id, rel_path, root_path, file_id)` 确定性排序，保持文件留在原根目录，并对同 `MediaID` 碰撞做确定性消歧（连续 `-A`/`-B` 同级组，其次不同 `Edition`/`Resolution`/`VideoCodec`，再次 `-cd1`/`-cd2`），同时对无关/未追踪文件或重复无名文件落向已整理 `noop` 文件严格标为 `skipped_conflict`。当路径模板包含 `{Code}` 且作品番号为空时，`PlanLibrary` 以 `ReasonMissingCode` 标记为 `skipped_conflict`，避免在番号未知前改名或截断原文件名导致番号丢失。逐段伴随文件（含带语言后缀的 `.zh.srt`）严格绑定至对应分段；纯大小写重命名通过两步 `safefs.LinkOrMoveNoOverwrite` 执行；移除 `"LOCAL"` 回退改为脱敏 `Title`/词干/`"Untitled"`；遵守 `MoveSidecars` 与 `SanitizeFilenames`；递增 `path_rev` 与 `sync_seq`（`SaveTemplate` 通过 Lamport 时钟递增 `organize_template_rev`）。
- **`internal/watcher`：** 在执行文件系统遍历与 `onReady` 回调前释放 `w.mu`（通过代际计数避免竞态），响应 `ctx.Err()` 及时中止，暴露 `RecordKnown` 与 `Forget` 抑制同步/整理反馈环，跳过 `.`/`@`/`$RECYCLE.BIN`/`System Volume Information`，新增 `.wmv`，在报告文件消失前调用 `safefs.CheckRootHealth`（跳过出错子树），并在健康根目录连续 `quietPolls` 次缺席后触发 `onReady`。

## 实体、搜索与播放

- `media.db` 在 `works_fts` 中索引作品、厂家、系列、人物与标签，并维护 `entity_aliases`。重复实体可在**探索**页安全合并，保留旧名为别名。
- 内置播放器采用 MyGo 原生 `ui/video` 后端（Windows Media Foundation、macOS AVFoundation、Linux GStreamer），支持主窗格内嵌与独立窗口弹出，配备紧凑纯图标 HUD、统一来源/画质/版本浮层、键盘快捷键、外部播放器交接（`mygo.Shell.OpenPath`）以及按设备合并的逐版本进度续播/完播记录。

## 多来源路由、远端直接播放与实时串流

- **`internal/resolver`：** 按 `PolicyBestOverall`、`PolicyFastestStart` 或 `PolicyHighestQuality` 对本地及在线授权远端来源排序（排除离线节点与缺少 `can_play = 1` 的节点），平局时优先较高权重的 `Candidate.FileRole`。`ResolveFailoverWithCaps`（以及面向原生 Matroska 播放器的 `NativeMKVClientCaps`）仅在回退来源属于同一 `EditionID` 或通过 `identity.SameTimeline` 时自动续播。
- **`GET /peer/v1/files/{fileID}/stream`：** 严格按 `FileID` 经双向 TLS 1.3 提供受根目录与符号链接守卫的 HTTP `200`/`206` Range 串流（绝不接受远端路径）。
- **`internal/streaming`：** 签发临时 128 位回环票据（`GET /stream/{ticketID}`），用于远端双向 TLS 直接播放 Range 代理、无损 FFmpeg 换封装（`direct_stream`）与临时按需实时转码（`live_transcode`），绝不修改原文件。按节点追踪活动串流上下文，使 `RevokePeer` 可立即取消在途串流，并设置 `http.Client.Timeout = 0` 配合 `TLSHandshakeTimeout` 与 `ResponseHeaderTimeout`，防止长片中途超时中断。
