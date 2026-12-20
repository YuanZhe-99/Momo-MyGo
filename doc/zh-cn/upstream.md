# 上游与参考项目

记录 Momo MyGo 从各参考项目吸取的能力边界与核验结果。开工核验按**已实际运行验证**、**已通过源码确认**、**尚待真机或后续工作流验证**与**待用户确认问题**四类清晰区分。

## 参考项目

| 项目 | 作用 | 核验状态 |
|---|---|---|
| Peach（`peach-mitao/peach`） | 元数据与迁移参考 | 固定于 `945ae9bbcc3f6fb3a98271d8ac22a6a347497041`（amane `0.30.0` `b8cd4ff27a7a56c6c2ac88358a091d57b2f684d3`）。全部 61 份迁移（`0000`–`0060`）已在合成数据上运行通过，完整来源矩阵已确认 |
| Jellyfin（`jellyfin/jellyfin`） | 只读导入 | 已在隔离的 `12.4.0` 回环临时实例实测通过：管理员/非管理员鉴权、跨用户 `403` 拒绝、分页、`Path`/`MediaSources`、`UserData` 与幂等 ID 重查 |
| Kyokai（`YuanZhe-99/Kyokai`） | MyGo 界面、平台工程、托盘、更新、权限与移动适配 | 边界已确认（`385088d`）：采用 Go/MyGo 1.0 外壳与托盘模式（`AGPL-3.0-only`）；不引入 Rust `kyokai-core`/EasyTier FFI 与提权辅助程序 |
| MyAnime（`YuanZhe-99/MyAnime`） | 多来源匹配、元数据合并、进度合并与折叠屏断点 | 已源码确认（`1faf478`，Dart，`GPL-3.0`，仅参考行为）；不含通用本地磁盘扫描器或路径整理模板引擎 |
| MyVidComp（计划写作 `MyVideoComp`） | 转码、编码器检测、参数映射与 VMAF 流程 | 已源码审阅归档 Rust `0.5.0`（`98bfc37`）；决定采用原生 Go 净室实现（不复制任何 Rust 源码） |

## 核验结果 · 2026-12-16

### 已实际运行验证

- **SQLite（`modernc.org/sqlite v1.64.0`）：** Windows 11 ARM64、`CGO_ENABLED=0`、WAL 模式、FTS5、50,000 条合成记录插入（918 毫秒，快照 4,886,528 字节，JSON 5,488,894 字节），以及未提交删除事务期间并发 `VACUUM INTO` 快照通过 `integrity_check`。已在工作流 01 正式落地为三库隔离（`catalog.db`、`media.db`、`userdata.db`）。
- **Peach 完整数据库迁移（`0000`–`0060`）：** 全部 61 份 SQL（`0000_legacy_schema.sql` 至 `0060_asset_content_translation.sql`，共 58 张表）在开启 `foreign_keys = ON` 下执行通过且 `integrity_check = ok`。验证了默认种子档案 `('local-default', 'local', 'Default', 1)`、同番号 `SORA-042` 下不同路径与时长（7200 秒与 8040 秒）的双 `asset` 行（含 `catalog_title`、`original_title`、`name`、`play_count`、`watch_ratio`、`rating`、`field_owners`、`mutation_revision`）、按档案存储的 `asset_preference` 喜爱记录及 `activity_event`（`position_seconds`、`duration_seconds`）。
- **Jellyfin `12.4.0` 隔离临时实例：** 仅绑定 `127.0.0.1` 的 Windows ARM64 便携实例成功扫描 3 条合成视频与 NFO（`Summer Harbor Walk` 与两版 `SORA-042`）。实测确定性分页（`StartIndex=0&Limit=2` 返回 2 条、`StartIndex=2&Limit=2` 返回 1 条、`TotalRecordCount=3`）、普通用户（`IsAdministrator=false`）查询自身条目时 `Path` 与 `MediaSources[0].Path` 均可见且正确返回 `UserData`（`IsFavorite=true`、`Played=true`、`PlayCount=2`、`PlaybackPositionTicks=12500000`）、普通用户跨用户查询返回 `HTTP 403`，以及按稳定 `Id` 幂等重查。验证结束后临时进程与目录已彻底清除。
- **FFmpeg / AV1 实测：**
  - Windows 11 ARM64（`jellyfin-ffmpeg 7.1.4-3` 临时实测）：`libsvtav1`（SVT-AV1 v3.1.2，ARM64 NEON）编码 `128×128` 合成帧通过（`exit=0`）；`av1_amf` 虽列于 `-encoders` 但运行报错（`DLL amfrt32.dll failed to open`）；不含 `libvmaf`（仅有 `vmafmotion`）。
  - Debian WSL2 ARM64（`FFmpeg 7.1.6`）：`libaom-av1` 与 `libsvtav1` 合成编码通过；`av1_nvenc` 因缺少 `libcuda.so.1` 失败；不含 QSV、AMF 与 `libvmaf`。
  - macOS Apple M1 ARM64（2026-12-17，Homebrew `ffmpeg 9.1_1`）：`libsvtav1`（`4.3.0`，10-bit）通过真实多轨道编码与三点 `libvmaf`（`3.2.1`，99.09 分，体积 -78.5%）及 `ssim` 验证；VideoToolbox H.264/HEVC 硬件编解码已验证并严格限定于实时转码（`HasH264HWEncode=true`、`HasHEVCHWEncode=true`）；Apple M1 不支持 AV1 硬解与硬编（`HasAV1HWDecode=false`，无 `av1_videotoolbox`），不与 AV1 编码器混淆。
  - 结论：编码器可用性必须以实际合成编码测试为准。
- **MyGo `v1.0.0-beta.13` `ui/video`：** Windows 11 ARM64 上游 `TestPlays` 与 `TestSeek` 通过；`TestReaderFrames` 连续 4 次失败（第 0 帧返回 233.3333 毫秒处的第 4 帧）。核查 `ui/video/reader_windows.go` 确认系 Windows on Arm 的 `IMFSourceReader` 忽略 MPEG-4 编辑列表及 H.264 B 帧重排延迟所致，精确零帧读取不可单独依赖 `ui/video.NewReader`。2026-12-17 核查 MyGo `v1.0.0-beta.14` 源码确认，`ui/video` 仍未提供桌面端音轨或字幕轨切换接口。

### 已通过源码确认

对照 Peach `docs/guide/SOURCES.md`、`src/peach/sources/*.py`、`metadata_amane.py`、`gfriends.py`、`minnano_av.py`、`avwikidb.py`、`western_catalog.py`、`western_tpdb.py` 与 `library_nfo.py` 确认以下上游来源路由（当前尚未对在线来源发起实时请求或验收）：

| 路由 | 来源 | 源码位置与范围 |
|---|---|---|
| 官方厂商 | amane 29 家厂商、Prestige、FALENO、DAHLIA | `metadata_amane.py`、amane `official.py`；前缀、演员、厂牌与封面 |
| 综合元数据 | r18.dev、DMM/FANZA、AVBase、JavBus、JavDB | `sources/{r18dev,dmm,avbase,javbus,javdb}.py`；JavBus 需 Cookie，JavDB 支持可选登录 |
| 素人与别名 | MGStage、Seesaa Wiki、av_neme | `sources/seesaa.py`、`metadata_routes.py`；作品信息与别名解析分离 |
| 无码 | 1pondo、AVBase、JavBus、JavDB、AVSOX | `sources/onepondo.py`、`metadata_amane.py`；1pondo 需本地线索触发 |
| FC2 | JavDB、FC2、FC2CMADB、FC2PPV-DB、JAVten、JavArchive | `sources/{fc2,fc2cmadb,fc2ppvdb,javten,javarchive}.py`；FC2PPV-DB 无封面 |
| amane 可选来源 | FC2Club、FreeJavBT、AIRAV | 位于 amane `0.30.0`，Peach 默认来源链未启用 |
| 欧美目录 | Vixen Media Group、StashDB、ThePornDB | `western_{catalog,artwork,profiles,tpdb}.py`；后两者需 API 密钥 |
| 人物与头像 | minnano-av、AVWikiDB、Instagram、Gfriends | `minnano_av.py`、`avwikidb.py`、`gfriends.py`（`Filetree.json` 索引）；Instagram 需 Cookie |

amane 29 家官方厂商标识为 ATTACKERS、BEFREE、BI、BIBIAN、DAS、EBODY、FITCH、HAJIME_KIKAKU、HONNAKA、HUNTER、IDEA_POCKET、KAWAII、KIRAKIRA、MADONNA、MIMAN、MKO_LABO、MOODYZ、MUKU、MVG、NANPA_JAPAN、OPPAI、OPERA、PREMIUM_BEAUTY、ROOKIE、S1、TAMEIKEGORO、TOSATSU、V 与 WANZ_FACTORY。

### 尚待真机或后续工作流验证

- macOS `x64`（Intel）真机运行；macOS `arm64`（Apple M1）原生界面、AVFoundation 播放、`.app` 打包、LaunchAgent 与 FFmpeg 9.1/VideoToolbox 已于 2026-12-17 完成实测（Touch ID / Keychain 交互授权保持按需启用）。
- Windows 与 Linux `x64` 真机运行（已完成 `CGO_ENABLED=0` 交叉编译；ARM64 Windows 与 WSL2 Debian ARM64 已实测运行）。
- 多台实体 PC 的局域网/虚拟网卡跨节点互联（WSL2 与宿主机实测结果会单独标注虚拟网络差异）。
- 配备对应独显硬件时的 AV1 硬编（`av1_nvenc`、`av1_qsv`、`av1_amf`）、Windows 平台 `libvmaf` 构建（macOS Apple M1 FFmpeg 9.1 已实测 `libvmaf`，Windows ARM64 FFmpeg 8.1.3 已实测 SSIM 回退）及外部 FFmpeg 可选分发策略。
- 待上游 `mygo/ui/video` 开放轨道接口后的桌面内置音字幕轨切换（桌面内置 `ui/video`、`mygo.Shell.OpenPath` 外部播放器交接、全屏、画中画及 Android Media3 1.5.1 应用内轨道切换均已实现）。
- 用户授权凭据下的外部线上 Fetch 上游实网核验（各来源 Go 适配器与确定性 `httptest` 契约测试已在 `internal/momo/providers` 实现，默认关闭并诚实标记为 `unverified` 或 `waiting_auth`）。

### 待用户确认问题

- 当前无阻塞工作流 01–09 的待决问题：三项界面决策均已确认（见 `design/README.md`），`MyVidComp` 采用纯 Go 净室实现无需复制 Rust 源码，Peach 与 Jellyfin 的表结构及 API 疑问已通过合成实验全部核清，暂无需提供真实 `PeachData`。

## 界面家族

`design/` 与 `internal/momo/gui` 沿用 Kyokai、EasyTier MyGo 与 Nextcloud MyGo 共享的外壳规范：无系统标题栏，导航直接位于窗口材质之上（侧边栏、窄图标栏或顶部标签栏），悬浮窗格距边缘 8 点且 44 点顶栏充当标题栏，设置页以浮层显示，采用 MyGo 锌灰中性色搭配系统强调色或 Momo 桃红，以及 Lucide 线性图标。
