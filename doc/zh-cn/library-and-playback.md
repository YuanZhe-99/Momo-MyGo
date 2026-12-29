# 本地媒体库与播放

Momo MyGo 默认在原位索引本地磁盘、移动硬盘与已挂载 NAS 路径中的媒体文件；除非用户显式执行整理计划，否则绝不移动、重命名或覆盖任何源文件。

## 两阶段增量扫描与根目录健康保护

`MyGo-MediaCore/scanner`（`ScanLibraryWithOptions`）遍历每个已注册的媒体库根目录，先在 `media.db` 中提交元数据与文件关联变更，再向 `catalog.db` 发布轻量可用性状态：

- **四阶段进度与任务中心集成**：按 `discover`、`scan`、`reconcile`、`done` 四阶段推进，利用目录级伴随文件提示跳过纯视频目录中的冗余 `os.Stat` 调用，以 `250 ms` 节流推送 `ScanProgress`、及时响应 `ctx.Err()` 取消请求，并支持快速指纹优先的初次扫描。`core.Node` 将每次扫描包装为可取消且按媒体库去重的 `scan` 任务。
- **根目录健康、空挂载点与批量消失熔断**：遍历前，`safefs.CheckRootHealth` 先检查目录存在性、可读性、`.momo-root-id` 根目录身份标记（可写目录自动生成，只读挂载点安全跳过）以及非空挂载状态（忽略 `.DS_Store`、`Thumbs.db`、`desktop.ini`、`$RECYCLE.BIN`、`System Volume Information` 等系统杂项文件）。异常根目录发出**零条**删除墓碑并触发 `OnRootGuard`；遍历完成后（且无子目录读取错误时），一旦满足 `(prior >= 10 && vanished*2 >= prior) || (prior >= 3 && vanished == prior)`，`safefs.ShouldTripMassDeleteGuard` 立即触发 `mass_delete_guard` 熔断保护。
- **单文件错误隔离与连续缺失计数**：单个文件的读取或探测错误会被独立收集（最多保留 200 条脱敏 `ScanError`），既不中断整库扫描，也不会将报错子树误标为缺失。健康根目录下的消失文件需连续两次扫描缺失（`missing_streak >= 2`）才生成 `sync_file_tombstone`；文件重新出现时自动清零计数、撤销墓碑并递增 `content_rev`。
- **缺失文件与媒体库离线分离**：`Store.ListUnavailableMediaFiles` 与 `Node.OfflineFilesSummary` 将不可用文件明确区分为 `missing`（在线挂载目录中文件缺失）、`library_offline`（磁盘未挂载或媒体库离线，绝不清理）与 `peer_offline`（远端设备离线）。`Node.PruneMissingFiles`（`POST /api/v1/libraries/prune-missing`）在 `libraryScanLock` 保护下逐文件复核根目录健康与实时 `os.Stat`（绝不删除磁盘文件；若文件已恢复则自动设回 `available = 1`），仅移除确认不存在的 `media_files` 记录并为同步文件补发删除墓碑，同时完整保留 `works` 元数据、字段锁与 `userdata.db`。
- **Unicode / 大小写对齐、移动重关联与身份自愈**：统一采用 NFC 归一化与实测文件系统大小写敏感度（`os.SameFile`）匹配路径。被移动或重命名的文件通过 `probe.FastHash`（首尾各 `64 KiB` + 文件大小，已有完整哈希时复核 SHA-256）自动找回关联，保留原有 `FileID` 与播放进度。支持常见与传统视频封装（`.mp4`、`.mkv`、`.mov`、`.m4v`、`.webm`、`.avi`、`.wmv`、`.ts`、`.m2ts`、`.flv`、`.rmvb`、`.vob`、`.mpg`、`.mpeg`、`.3gp`、`.iso`），支持从媒体库根目录内的父文件夹继承剪辑标记与番号，在识别出规范番号后通过 `Store.ReassignWorkIdentity` 无损升级无番号作品，自动将多分段作品合并为单一 `CutSegmented` 版本，通过 `SameReencode` 归并同剪辑异编码文件，并在重扫时保留手动指定的 `part_number` 与 AV1 衍生谱系。

## 容器探测、伴随 NFO、文件整理与监听

- **纯 Go 容器探测（`MyGo-MediaCore/probe`）**：在 `CGO_ENABLED=0` 下直接解析 ISO BMFF（`mp4`/`mov`/`m4v`，限制 box 数量与上下文超时）和 Matroska/WebM（`mkv`/`webm`）头部信息，计算 `FastHash` 与流式 SHA-256，并在本机存在 `ffprobe` 时按 `10 秒` 超时与受限探测字节数补充详细流参数。
- **伴随 NFO 与海报读写（`MyGo-MediaCore/nfo`）**：读写兼容 Kodi、Jellyfin 与 Peach 的 `<movie>` XML 伴随文件（兼容 UTF-8 BOM、嵌套与平铺 `<set>`、`<genre>` + `<tag>` 去重，以及按 `<num>` → 唯一 `<uniqueid default="true">` 的确定性番号提取并记录冲突番号），同时发现限制在媒体库根目录内的伴随海报（`.jpg`、`.png`、`.webp`）。
- **路径模板整理与伴随文件生命周期（`MyGo-MediaCore/organize`）**：按媒体库配置的 `PartFormat`（`cd`、`num`、`num2`、`part`）、`UnknownYearLabel`（默认 `"Unknown Year"`）与可选 `MissingCodeFolder`（将无番号作品保留原文件名移入指定归档目录，留空则标记 `ReasonMissingCode` 原地跳过）渲染目标路径；自动剔除为空的可选占位符（`{Edition}`、`{Resolution}`、`{Subtitle}`、`{Part}`）及其外围空括号和多余分隔符，保留 `-C` 中文字幕标记，将逐段字幕伴随文件（`.srt`、`.ass`、`.ssa`、`.vtt`、`.sub`、`.sup`、`.idx`）精准绑定到对应分段，通过两跳原子重命名支持仅大小写变更，并递增 `path_rev` + `sync_seq` 实现配对电脑 0 字节本地重命名。媒体库首次成功执行 `ApplyLibraryOrganizePlan`（`organize_confirmed = 1`）后，主视频旁会自动生成并维护 `<stem>.nfo` 与经 SHA-256 校验的 `<stem>-poster.<ext>`。
- **可恢复的重复视频清理（`Node.ScanDuplicatesWithPreference`、`Node.CleanDuplicates`）**：按 `(CutProfile, PartNumber)` 分组同作品文件以确保不同分段绝不互判为重复，按需扫描伴随字幕，并将候选组划分为 `exact`（字节完全一致副本）、`quality`（同剪辑不同分辨率 / 编码 / 字幕 / 体积，支持在 `subtitle`、`quality`、`size`、`keep_all` 预设间实时切换评分）、`suspected_parts`（时长差异显著或同目录未标号数字文件，默认全部保留并提供内联**标记为分段**排序流程）与 `different_cuts`（不同剪辑版本，默认保留）。清理操作绝不删除作品仅剩的最后一份文件，被移除副本统一移入 `<根目录>/.momo-recovery/sync/`（`RecoveryReasonDuplicateCleanup`）供过期前一键恢复。
- **跨媒体库文件迁移（`Node.MoveWorkFilesToLibrary`）**：通过 `POST /api/v1/works/{mediaID}/move` 将整部作品、指定版本或选定文件无覆盖地迁移至另一在线健康媒体库——同卷采用 `safefs.LinkOrMoveNoOverwrite` 原子移动，跨卷先经 `safefs.StageCopyNoOverwrite` 完成 SHA-256 校验复制并原子提交 `media.db` 后再清理源文件，同时迁移伴随文件、在从整理库迁回仅索引库时将封面缓存回 `<dataDir>/assets/`，并触发目标库自动整理。
- **文件系统稳定性监听器（`MyGo-MediaCore/watcher`）**：目录遍历期间不持有互斥锁，要求连续多次轮询观测到相同的 `(size, mtime_ns)` 才判定文件写入稳定（若文件退回旧特征则重置计数），令遍历期间新到达的 `RecordKnown` / `Forget` 优先于旧观测以避免整理与同步自激循环，并在上报消失文件前先校验 `safefs.CheckRootHealth`。

## 实体归并、搜索与原生播放

- **多维分面筛选与 FTS5 搜索**：`media.db` 在 `works_fts` 中索引标题、番号、厂家、系列、人物与标签，并在 `entity_aliases` 中保留探索页合并重复实体后的别名。`Node.QueryLibrary`（以及 `QueryFavoritesPage`、`QueryHistoryPage`）统一先组合设备 / 媒体库范围、全文检索、可用性（`AvailableOnly`、`HasFilesOnly`）、视频编码（`av1` / `av01`）、`StudioID`、`PerformerID`、`SeriesID` 与多选 `TagIDs`（AND 语义），再按更新时间、名称、年份（未知年份排末尾）或稳定随机种子排序分页。
- **桌面原生播放与屏幕常亮管理**：内置播放器基于 MyGo 原生 `ui/video` 后端（Windows 为 `Media Foundation`，macOS 为 `AVFoundation`，Linux 为 `GStreamer`），支持主面板内嵌、独立弹出窗口及隐藏导航栏的无黑边真全屏播放，配备自动隐藏的纯图标 HUD、版本 / 来源 / 画质合一浮层、跨重启持久化的播放器音量与静音记忆（保存在 `gui.json`，起播瞬间即刻生效）、首帧就绪（`Ready()`）后执行并带稳定核验的初始续播定位（避免异步引擎在元数据加载前丢弃 `SetCurrentTime` 或因乐观 `seekSince` 误判已定位，遇到起播回落 `00:00` 自动补跳，并防止未就绪 `00:00` 误覆盖历史进度）、定期保存播放进度并异步向配对设备推送、单源与多源断流自动重连及原地**重试**按钮，以及一键外部播放器移交（`mygo.Shell.OpenPath`）。当可见的桌面或 Android 播放器处于活跃播放状态时，系统会自动维持屏幕常亮请求（桌面端 `App.watchPlaybackDisplay`、Android 端 `FLAG_KEEP_SCREEN_ON`），并在暂停、播完、出错、触发应用锁、隐藏或关闭播放器时立即释放。
- **串行进度写入与有界退出落盘（`progressWriter`、`App.Stop`、`App.relaunch`）**：桌面端与 Android 播放器将进度快照统一提交给单线程串行写入器，同一版本的新位置可取代尚未落盘的旧快照，仅在本机 SQLite 提交成功后才推进已保存修订号，对端异步推送则只确认实际发出的修订号。正常退出（`App.Stop`）或安装更新重启（`App.relaunch`）时，应用将最终播放位置入队并在取消应用上下文或触发关闭钩子前最多等待 2 秒完成本地提交（失败版本在该时限内重试一次），且不因等待远端回执而阻塞退出。

## 多来源路由、远端直接播放与实时转码串流

- **有限并发选源探测与增量续播查询**：选源时最多并发查询 4 台已配对电脑的文件详情（共用 3 秒截止时间），按目录顺序汇总后再应用排序策略；增量续播进度更新使用独立的 1.2 秒时间窗并优先查询当前选中电脑，迟到的对端同步不会打断或跳动正在播放的画面。自动故障恢复会先核对分段号再复用已知播放位置（省去重复读取书签）；无损重封装从前一个关键帧起播，实时转码支持在两个关键帧之间精确定位。
- **播放来源路由器与跨设备同时间轴进度（`MyGo-MediaCore/resolver`、`Node.ResolveEditionProgress`）**：按 `PolicyBestOverall`、`PolicyFastestStart` 或 `PolicyHighestQuality` 综合可用性、客户端解码能力、实测 RTT 延迟、分辨率、码率与 `FileRole`，对本机文件及已授予 `can_play = 1` 的在线配对节点文件排序。播放失败自动切换时（`ResolveFailoverWithCaps`），仅当备选源属于同一 `EditionID` 或通过 `identity.SameTimeline` 时间轴校验时才继承当前播放时间点。当未开启双向 `Sync` 的多台配对设备各自独立扫描同一作品并生成不同随机 `EditionID` 时，`Node.ResolveEditionProgress` 会在经核验的同时间轴（`SameTimeline`）版本间自动匹配经 `userdata_oplog` 同步的观看进度，同时绝不跨不同剪辑版本串用进度。
- **仅凭 `FileID` 的双向 TLS Range 串流（`GET /peer/v1/files/{fileID}/stream`）**：在固定指纹双向 TLS 1.3 上严格按 `FileID` 提供受根目录边界和符号链接检查保护的 HTTP `200` / `206` 字节范围流，绝不接受或暴露磁盘路径。
- **临时串流票据、预检与实时转码（`MyGo-MediaCore/streaming`、`peer.ServeLiveStreamAt`）**：签发 128 位单会话本地回环票据（`GET` / `HEAD /stream/{ticketID}`），统一承载远端 mTLS 直接播放 Range 代理（带容器 MIME 兜底与零消息体 `HEAD` 字节范围预检转发）、无损 FFmpeg 重封装（`direct_stream`）以及按需临时 FFmpeg 实时转码（`live_transcode`，`720p` 或 `480p`，支持 `?startMs=` 快速 `-ss` 输入定位以实现续播、拖拽跳转与断流重连）。关闭内置播放器或切换来源仅撤销当前会话的票据并中止其关联请求（不影响其他播放器窗口，移交给外部播放器的票据保留至过期或撤权）；重封装与转码票据的 `HEAD` 请求仅核对访问授权、源文件存在性与 FFmpeg 可执行文件而不启动子进程，传输中断时干净结束响应以防跨版本拼接字节。远端回环代理会动态刷新对端端点列表、跨 `第一梯队 > 第二梯队 > 第三梯队` 地址自动故障切换，并通过单次读取空闲看门狗及时中断半开卡死连接。实时转码绝不改动原文件；一旦客户端断开或响应写入失败，`peer.ServeLiveStreamAt` 会立即取消编码上下文、关闭输出管道并回收 FFmpeg 子进程，`RevokePeer` 也会即时中止被撤销节点的所有在途串流。
