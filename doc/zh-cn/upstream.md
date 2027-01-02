# 上游与参考项目契约

本文档记录 Momo MyGo 所集成或保持兼容的参考项目、外部接口协议、数据库结构以及运行时媒体引擎契约。

## 参考项目概览

| 项目 | 在 Momo MyGo 中的角色 | 契约与许可证边界 |
|---|---|---|
| **MyGo** (`egoist/mygo`) | 跨平台原生 UI 框架、窗口外壳、视频播放器、多语言生成、自动更新与打包工具链 | 直接依赖（`MIT`，跟随 `go.mod` 最新标签） |
| **MyGo-MediaCore** (`YuanZhe-99/MyGo-MediaCore`) | 共享节点核心、三库 SQLite 存储、双向 TLS 节点网络、双向同步、下载引擎、网站会话与播放中继、串流、AV1 优化器与 Android 桥接层 | 直接模块依赖（`AGPL-3.0-only`，使用 `go.mod` 已发布标签） |
| **MyGo-Network** (`YuanZhe-99/MyGo-Network`) | 共享 `4×4` `NodeID` 共识、生命周期感知 `bridge.Manager`、三通道 `peerdisc` 与 `_mygo._tcp.local.` `landisc` 发现、持久化动态 TCP 端口、防重复组网仲裁、`netaddr` 过滤与按需 `easytier-core` 下载器 | 直接模块依赖（`MIT`，使用 `go.mod` 已发布标签） |
| **MyGo-UI** (`YuanZhe-99/MyGo-UI`) | 共享无边框桌面外壳、响应式信号、居中表单、首次引导原语、托盘辅助与移动端导航组件 | 直接模块依赖（`MIT`，使用 `go.mod` 已发布标签） |
| **[Peach](https://github.com/peach-mitao/peach)** 与 **amane** | 元数据来源路由、字段取舍、人工验证续接、`<movie>` NFO 字段及只读 `Peach Data` 导入 | 每次对照最新公开发行版和默认分支最新代码。仅参考行为与数据格式，未复制源码。 |
| **Jellyfin** (`jellyfin/jellyfin`) | 只读 REST 用户观看状态与主封面导入契约 | 对照 Jellyfin `12.4.0` 实测 REST 接口；仅作协议参考，未复制源码 |
| **Kyokai** 与 **Nextcloud MyGo** (`YuanZhe-99/Kyokai`) | 桌面窗口外观、3D 首次引导投影辅助函数（`tourart.go`）、Retina 托盘模板与发布签名约定 | 同作者 `AGPL-3.0-only` Go/UI 代码与设计模式（不含 Rust 组网核心与系统特权助手） |
| **MyAnime** (`YuanZhe-99/MyAnime`) | 多来源字段合并优先级、播放进度水位合并与折叠屏双栏断点参考 | 仅作行为参考（`GPL-3.0`，Dart；未复制源码） |
| **MyVidComp** | 多片段感知画质评估与试编码门槛流程参考 | 在 `MyGo-MediaCore/optimizer` 中以纯 Go 独立实现（未复制任何 Rust 源码） |

## Peach 表结构与元数据来源矩阵

每次对比时，按发布时间从 [Peach 发行列表](https://github.com/peach-mitao/peach/releases)选取最新公开版本（含预发布版），另行核对默认分支。`tools/amane-bridge/uv.lock` 用于确认 Peach 的桥接版本。参考 [amane](https://github.com/sqzw-x/amane/releases) 时，单独查询上游最新服务发行版及默认分支。Android 客户端有独立的发行周期。记录实际核对的版本，单列尚未发布的差异。

[amane 服务](https://github.com/sqzw-x/amane/tree/main/docs)按内容类型决定查询哪些站点，再按字段优先级与排除规则取值。任务图将可独立查询的来源与需要前序结果的来源分开，缓存的站点快照可以再次参与字段取舍。Go 命令行客户端连接 Python 服务。Momo MyGo 使用自身的适配器，在本地保存规范化候选值和字段来源，无需部署 amane 服务，也不保存站点原始响应。

### `Peach Data` 存储契约（`0000`–`0060`）
- **SQLite 账本库（`database/ledger.db`）**：跨越 `0000_legacy_schema.sql` 至 `0060_asset_content_translation.sql` 共 61 个迁移（58 张表），活跃本地视频满足 `medium = 'video' AND disposal IS NULL AND location != 'online'`。同一番号的不同剪辑版本在 `asset` 表中可作为时长（`duration`）不同的独立行并存（含 `catalog_title`、`original_title`、`name`、`play_count`、`watch_ratio`、`leave_ratio`、`0–100` 制 `rating`、`field_owners`、`mutation_revision`）。配置档收藏保存在 `asset_preference`（默认配置档 `local-default`），带时间戳的播放进度事件保存在 `activity_event`（`position_seconds`、`duration_seconds`、`occurred_at`）。
- **配置文件与生成资源**：`config.toml` 在 `[directories]`、`[media.library_catalog.*]`、`[media.storage_roots.*]` 及旧版 `[media.locations]` / `[media.mounts]` / `[media.libraries]` 中声明存储根路径（而 `[tunnel].token` 与 `secrets/` 存放敏感凭据，Momo MyGo 一律跳过不读）。生成图片位于 `generated/covers/`、`generated/covers/front/`、`generated/cover-thumbs/`、`generated/posters/`、`generated/snapshots/`（3×3 九宫格截图）、`generated/avatars/performer-<id>.img`（按文件魔数识别真实位图格式）与 `generated/logos/`。

### 元数据路由矩阵

Peach 根据本机文件名、番号和厂商线索选择查询阶段。每阶段补齐所需字段后可以提前停止。站点适配器和 amane 桥接层先生成统一记录。`metadata.py` 核对返回的作品身份，统一发行日期格式，对人物名称去重并映射类别。`library_processing.py` 按作品和字段汇总候选，`metadata_auto_apply.py` 根据别名对应的实体判断取值是否一致，保护用户修改并记录决定。例如，Peach 会先核对推算的 DMM 商品编号，未命中时再搜索结构化目录，检查返回的标识并按日本时间提取发行日期。[Momo MyGo 适配器](automation-and-fetch.md)目前读取推算的商品页。仅凭连接成功无法确认作品匹配。
Peach 分别定义查询顺序和停止条件（`src/peach/metadata_routes.py`）以及字段优先级（`metadata_policy.py`）。对部分来源，`scraping_access.py` 和 `browser_transport.py` 可让浏览器在用户完成验证后继续读取文档。逐站对比时还需检查字段不全和重试时的行为。下表列出 Momo MyGo 在 `internal/momo/providers` 中实现的八类内置来源，此外还支持用户定义的 `custom` JSON 目录。候选选择和重试规则见 [Fetch](automation-and-fetch.md)。

| 路由分组 | 覆盖来源 | 契约说明 |
|---|---|---|
| **本地（`local`）** | 伴随 `<movie>` `.nfo` 与本地海报 | 离线 XML 解析及媒体库根目录边界内的海报识别 |
| **官方（`official`）** | 29 个 amane 官方厂家站点、Prestige、FALENO、DAHLIA | 番号前缀路由、内嵌数字前缀映射、5 位 CID 零填充 |
| **综合（`general`）** | r18.dev、DMM/FANZA、AVBase、JavBus、JavDB | 从 JSON、`__NEXT_DATA__`、JSON-LD 和 HTML 提取字段，核对商品 ID，JavDB 详情必须明确匹配番号 |
| **分类（`category`）** | MGStage、1pondo、AVSOX | 核对 MGStage 发行编号格式、1pondo 厂商线索与 AVSOX 详情身份 |
| **FC2（`fc2`）** | FC2 商品页、FC2CMADB、FC2PPV-DB、JAVten、JavArchive | 核对数字编号，读取 FC2CMADB `/articles/{id}` 页面资料及明确列出的出演者。FC2PPV-DB 仅提供文本元数据，无封面。 |
| **附加（`amane_opt`）** | FC2Club、FreeJavBT、AIRAV | 默认关闭 |
| **海外（`western`）** | Vixen Media Group、StashDB、ThePornDB | 默认关闭；StashDB 与 ThePornDB 需配置各站点独立 API Key |
| **人物（`people`）** | Seesaa Wiki、av_neme、minnano-av、AVWikiDB、Instagram、Gfriends | 人物别名解析（Seesaa Wiki 为 EUC-JP 编码）及 Gfriends `Filetree.json` 头像索引 |

amane 的 29 个官方厂家标识依次为：`ATTACKERS`、`BEFREE`、`BI`、`BIBIAN`、`DAS`、`EBODY`、`FITCH`、`HAJIME_KIKAKU`、`HONNAKA`、`HUNTER`、`IDEA_POCKET`、`KAWAII`、`KIRAKIRA`、`MADONNA`、`MIMAN`、`MKO_LABO`、`MOODYZ`、`MUKU`、`MVG`、`NANPA_JAPAN`、`OPPAI`、`OPERA`、`PREMIUM_BEAUTY`、`ROOKIE`、`S1`、`TAMEIKEGORO`、`TOSATSU`、`V` 与 `WANZ_FACTORY`。

## Jellyfin REST 接口契约

- **认证方式**：所有请求携带 `Authorization: MediaBrowser Client="Momo MyGo", Device="Momo MyGo", DeviceId="momo-mygo-import", Version="..."`（已认证时附带 `Token` / `X-Emby-Token`）。标准账号密码模式调用 `POST /Users/AuthenticateByName`（直接返回 `AccessToken` 与 `User.Id`，普通非管理员账号及隐藏账号均可使用）；API Key 模式依次通过 `GET /Users`、`GET /Users/Me` 与 `GET /Users/Public` 解析非 UUID 用户名。
- **确定性分页与用户状态读取**：调用 `GET /Users/{userId}/Items` 并传入 `Recursive=true`、`IncludeItemTypes=Movie,Video`、`Fields=Path,MediaSources,ProviderIds,Overview,Genres,Tags,People,Studios,ProductionYear,PremiereDate`、`EnableUserData=true`、`SortBy=SortName`、`SortOrder=Ascending`、`StartIndex` 与 `Limit`，稳定返回 `Path` / `MediaSources[].Path`、`UserData`（`IsFavorite`、`Played`、`PlayCount`、以 100 纳秒为单位的 `PlaybackPositionTicks`、`LastPlayedDate`）及 `ImageTags["Primary"]`（`GET /Items/{id}/Images/Primary`）。非管理员跨用户读取会按预期收到 `HTTP 403`。

## 媒体引擎与运行时契约

- **纯 Go SQLite（`modernc.org/sqlite v1.64.0`）**：在 `CGO_ENABLED=0` 下启用 WAL 日志、`NORMAL` 同步级别、`foreign_keys = ON`、`busy_timeout = 5000`、`_txlock = immediate` 及 FTS5 全文索引，分别承载 `catalog.db`、`media.db` 与 `userdata.db`。所有在线快照与定向单库导出均使用 `VACUUM INTO` 并紧接 `PRAGMA integrity_check`，确保并发写入期间导出的快照始终完整一致。
- **FFmpeg 与 AV1 编码器实时探测**：`MyGo-MediaCore/ffmpegbin` 统一解析自定义路径、私有托管（`<dataDir>/bin`，桌面端按用户明确请求从 Windows/Linux 的 `BtbN/FFmpeg-Builds` 与 macOS 的 Martin Riedl 下载经 SHA-256 校验的 GPL-3.0 FFmpeg `9.1`）、随包目录、`PATH` 及系统包管理器目录中的 `ffmpeg`/`ffprobe`。`ffmpeg -encoders` 静态列出的硬件编码器（`av1_nvenc`、`av1_qsv`、`av1_amf`）在缺少驱动动态库或显卡硬件单元时会在运行期失败，不同 FFmpeg 发行版对 `libvmaf`（缺失时需回退 `ssim`）及 10-bit 像素格式的支持也各不相同。因此 `MyGo-MediaCore/optimizer` 必须通过一次真实合成编码与滤镜实跑确认可用性，并将用于播放实时转码的 H.264/HEVC 硬件编码（如 macOS VideoToolbox）与永久 AV1 编码器严格隔离。
- **桌面 `ui/video` 与 Android Media3**。MyGo `ui/video`（`v1.0.0-beta.20`）提供各桌面系统的原生硬解播放（`Media Foundation`、`AVFoundation`、`GStreamer`）与窗口级防息屏联动，当前未提供桌面多音轨和字幕轨切换接口，Windows `IMFSourceReader` 对带编辑列表的 H.264 MP4 不保证能精确定位首帧。Android 端由 `MyGo-MediaCore/androidhost` 嵌入 AndroidX Media3 / ExoPlayer（`1.11.2`），提供播放与缓冲状态、应用内轨道选择、`MediaCodec` 能力探测、窗口亮度与播放器音量调节，以及 `FLAG_KEEP_SCREEN_ON` 屏幕常亮控制。
- **下载与覆盖组网引擎**。托管 `aria2` 通过带单次启动随机密钥的本地回环 JSON-RPC 控制，在隔离的 `.momo-staging/downloads` 目录中暂存数据并通过硬链接或 SHA-256 校验复制入库。Android 统一发行包同时内置 `aria2 1.37.0`（`libaria2c.so`）与 `EasyTier v2.7.2`（`libeasytier_ffi.so`，通过进程内 `dlopen` 以 `no_tun` 用户态运行，不占用 Android VPN 槽位）。桌面端支持按需安装 Motrix `1.37.0-motrix.30` `aria2`、接入外部 RPC 服务或下载 `easytier-core v2.7.2`。

## 界面家族规范

`internal/momo/gui` 遵循 Kyokai、EasyTier MyGo 与 Nextcloud MyGo 共用的 MyApps 原生界面体系。无边框窗口支持侧边栏、图标栏或顶部选项卡导航。浮动内容面板四周留出 `8 pt` 边距，`44 pt` 顶栏承载标题与操作。设置页以模态面板打开。界面以锌灰中性色搭配系统强调色或 **Momo Peach** 蜜桃色，使用 Lucide 线性图标。Android 端采用适配手机、折叠屏与平板的 Material 3 Expressive 布局。
