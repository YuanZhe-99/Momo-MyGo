# 本地媒体库与播放

Momo MyGo 原地索引本地磁盘与挂载的 NAS 目录，绝不默认移动、重命名或覆盖源文件。

## 增量扫描与离线卷

`internal/scanner` 遍历媒体库已注册的每个根目录，先写入 `media.db`，再更新 `catalog.db` 中的可用性：

- **快速增量检测**：大小与修改时间戳（`mtime_ns`）未变化且伴随 `.nfo` 未更新的文件直接跳过，不重复计算哈希。
- **移动文件重关联**：当已索引文件在库根目录内移动时，通过流式 SHA-256 `ContentHash` 与文件大小匹配旧记录，保留 `FileID`、`EditionID` 以及 `userdata.db` 中的按版本播放进度。
- **同番号多版本拆分**：共享同一标准化番号但时长超出时间轴容差（`identity.SameTimeline`）的文件会拆分为独立 `Edition`，避免不同剪辑串用进度。
- **离线硬盘与 NAS 保留**：当整个根目录未挂载或不可达时，既有作品保留可浏览状态并标记为离线（`available = 0`），不会删除记录；重新挂载后下次扫描自动恢复可用。

## 容器探测与伴随 NFO

- `internal/probe` 使用纯 Go（`CGO_ENABLED=0`）解析 ISO BMFF（`mp4`/`mov`/`m4v`）与 Matroska/WebM（`mkv`/`webm`）容器头以提取时长、分辨率与编码，并流式计算 SHA-256；当系统存在 `ffprobe` 时可选补充规格信息。
- `internal/nfo` 解析兼容 Kodi、Jellyfin 与 Peach 的 `<movie>` XML 伴随文件（支持 UTF-8 BOM、嵌套 `<set><name>` 与扁平 `<set>`、`<genre>` 与 `<tag>` 去重合并、以及冲突番号检测），并严格在库根目录边界内发现伴随封面缓存至 `assets/`。
- 导出 NFO 通过临时文件原子写入，默认绝不静默覆盖已存在的 NFO，除非用户显式确认覆盖（`overwrite = true`）。

## 实体、搜索与播放

- `media.db` 迁移版本 `2` 在 `works_fts` 中索引作品、片商、系列、演员与标签，并通过 `entity_aliases` 记录别名。在 **探索** 页面可安全合并重复的演员、片商、系列或标签，保留原名为别名并重建受影响作品索引。
- 本地 HTTP API 提供 `POST /api/v1/scan`、`POST /api/v1/libraries/{libraryID}/scan`、`GET /api/v1/entities`、`POST /api/v1/entities/merge`、`PATCH /api/v1/works/{mediaID}`、`POST /api/v1/works/{mediaID}/nfo`、`GET /api/v1/assets/{name}`，以及 `GET /api/v1/catalog` 的实体分面筛选。
- 内置播放器采用 MyGo 原生 `ui/video` 后端（Windows Media Foundation、macOS AVFoundation、Linux GStreamer），支持主窗格与独立弹窗无缝切换，提供播放/暂停、±10 秒跳转、倍速（`0.75×`–`2.0×`）、静音、画中画、全屏、外部播放器打开（`mygo.Shell.OpenPath`）以及按版本续播与完成标记；离线版本禁用播放并显示 **离线** 标记。

## 多来源路由、远程直播放与实时串流

- `internal/resolver` 按 `PolicyBestOverall`、`PolicyFastestStart` 或 `PolicyHighestQuality` 对本地与在线授权远程来源排序，自动排除离线节点或未授予 `can_play = 1` 的节点。
- `GET /peer/v1/files/{fileID}/stream` 通过双向 TLS 1.3 严格按 `FileID`（绝不接受对端路径）提供受根目录与符号链接保护的 HTTP `200`/`206` Range 串流。
- `internal/streaming` 签发临时 128 位回环串流票据（`GET /stream/{ticketID}`），支持远程双向 TLS 直播放 Range 代理、无损 FFmpeg 换封装（`direct_stream`）以及按需临时 FFmpeg 实时转码（`live_transcode`），绝不修改原始媒体文件。
- `ResolveFailover` 仅在备用来源属于同一版本或通过 `identity.SameTimeline` 校验时才自动续播当前时间点。
