# Momo MyGo 开发与架构规划

> 来源：《Momo MyGo 私有媒体管理器 完整开发与架构规划》Rev 4（整合版，2026-12-14）。
> Rev 4 的 16 个工作流及已确认修订项均已合入。已交付功能见 `doc/zh-cn/`（权威源 `doc/en-us/`），真机与外部环境验收见 [ROADMAP.md](ROADMAP.md)。

## 0. 已确定的核心决策

| 维度 | 项目决策 |
|---|---|
| PC | 单一产品、单一完整节点，同时作为 Client 和 Server；本地使用不依赖远程节点。 |
| 数据 | 轻量番号索引自动交换，完整元数据及图片按需加载；用户数据单独同步。 |
| 媒体 | 同作品合并展示；按实际版本、网络及设备能力选择最佳播放来源。 |
| 迁移 | Peach、Jellyfin 与本地文件自动对应，允许选择导入字段。 |
| Fetch | 完整覆盖参考版本的元数据来源；逐来源实现及验收，默认关闭且严格遵守授权与隐私边界。 |
| 同步与备份 | 按 2026-12-17 与 2026-12-23 确认决策：配对后自动对所有常规本地媒体库开启串流、个人资料同步、远端下载与桌面 AV1 协作（移除 `Off` 模式及对应权限开关，移除设备即撤销权限）；电脑间按「媒体库 × 电脑」在 `Stream \| Sync` 间切换，手机自动串流且拒绝 `Sync`；保留旧版选择性备份表与单库本地快照归档，本地更新快照自动清理保留最多 7 份。 |
| 伴随文件存储 | 按 2026-12-18 确认决策：索引（只读）模式及尚未真正执行应用的整理模式，封面等资料留在 `<dataDir>/assets/`；**首次实际点击「应用整理计划（Apply）」成功时**正式进入整理模式（`organize_confirmed = 1`），将 `<stem>.nfo` 与 `<stem>-poster.<ext>` 写入主视频旁，**SHA-256 校验通过且确认无其他引用后删除** `<dataDir>/assets/` 副本，此后编辑/审核合并/Fetch/导入自动写回；切回只读模式时重置标记。 |
| 发布 | `v0.1.0` 起统一交付完整 PC 产品与 Android 客户端（手机、折叠屏、平板），小版本随进度决定。 |

### 0.1 2026-12-17 修订决策（`#1–#24`）

| 编号 | 主题 | 确认决策摘要 |
|---|---|---|
| `#1`–`#3` | 引导、来源与导入界面 | 首次引导语言切换实时联动、3D 引导插图；来源页按需展示密钥设置；导入页单选 `Peach Data` 文件夹并提供结构化本地化预览。 |
| `#4`、`#7` | 扫描进度与刷新 | 扫描注册到任务中心，两阶段遍历进度、节流回调、前端实时刷新、取消与明确错误提示。 |
| `#5`、`#6`、`#10`、`#11`、`#14` | v0.2 视觉与话术 | 对齐 v0.2 设计令牌与自然用户话术（`Backup`→`Sync`、`Nodes`→`Devices`），统一双叶桃纹图标与托盘模板，消除主界面硬编码 `LOCAL`。 |
| `#8`、`#9` | 播放器与观看历史 | 紧凑通用图标 HUD、真全屏视频播放与单一来源浮层；观看历史按设备 30 分钟窗口合并，支持 3 台 PC 传递重放。 |
| `#12` | 对等双向同步 | 配对即默认串流、个人资料同步、远端下载与桌面 AV1 协作；PC 间按「媒体库 × 设备」切换 `Stream \| Sync`（显式绑定请求，支持失败重试、取消与多地址切换）；远端删除默认进入 14 天恢复区（`Off / 7 / 14 / 30` 天）；`catalog.db` 保持轻量索引；跨节点不暴露 `root_path`。 |
| `#13` | 四层作用域模型 | 拆分全局应用 / 媒体库 / 本机设备 / 媒体库 × 设备；AV1 硬件与同步恢复/限速配置存本机 `node.json`。 |
| `#15`–`#17` | 数据导入重写 | 只读读取完整 `Peach Data` 文件夹（WAL 安全快照，跳过敏感凭据）与 Jellyfin；仅匹配目标库内在线本地影片。 |
| `#18` | 诚实状态跟踪 | 严格区分「已通过单测」「已合入」「待真机/外部环境验收」。 |
| `#19`–`#20` | 零重复传输 | 整理移动/撤销按 `(path_rev, path_node)` 传播并本地 0 字节原子移动；已有相同副本经快速指纹与 SHA-256 关联（0 字节对传）。 |
| `#21` | 异常暂停保护 | 删库、根目录缺失、权限/I/O 报错、空挂载点或批量消失阈值触发时发射零墓碑，持久化 `paused_warning`，需手动恢复/解绑/重绑。 |
| `#22` | 首次同步策略 | 双方均有文件时等待显式预览策略（`merge` / `baseline_local` / `baseline_remote`），并校验 `planHash`。 |
| `#23` | 同剪辑异编码与 AV1 谱系 | 四层 1 对 1 匹配：精确 `SHA-256`、AV1 衍生谱系、`SameReencode`（`encodeDiffPolicy`）、独有文件。 |
| `#24` | 同番号多段/多文件 | 识别标准番号（2–8 位数字）与各类分段后缀，合并为同一作品并保留逐段伴随文件与独立分段槽位。 |

## 浏览、检索与播放

桌面、手机及折叠屏的返回路径、来源筛选、分页和队列往返见[原生界面](doc/zh-cn/interface.md)与[移动端](doc/zh-cn/mobile-client.md)。手机前台恢复、播放恢复、按站点验证续接分别见[节点互联](doc/zh-cn/peer-network.md)、[媒体库与播放](doc/zh-cn/library-and-playback.md)与[资料检索](doc/zh-cn/automation-and-fetch.md)。站点授权和媒体链接限制见[在线来源](doc/zh-cn/webmedia.md)与[下载](doc/zh-cn/downloads.md)。Momo 面向个人使用，不接入独立用户同看，不注册相关服务或入口。

### 外部验收

- [ ] 在获授权环境逐站核对 `missav.live`、`jable.tv`、`18mag.net` 的实际栏目、查询、验证与可用性。用许可样本验证原生播放、网页回退和下载交接，区分离线测试与实网支持。
- [ ] 在一致的网络、凭据、授权样本和缓存条件下，与固定 Peach 基线对比正确匹配数、字段覆盖、误配、验证后恢复和耗时。使用真实站点分别验证桌面隔离窗口与移动端可用的授权方式。
- [ ] 在 Android 真机、实体电脑及跨网环境复核首次配对和前台恢复、折叠屏切换、系统返回、首帧与弱网拖动恢复。无损转封装的定位精度受关键帧位置限制。

## 已完成章节文档指针（§1–§12）

| 原规划章节 | 权威文档 |
|---|---|
| §1 目标与参考仓库 | [upstream.md](doc/zh-cn/upstream.md)、[third-party.md](doc/zh-cn/third-party.md) |
| §2 总体架构与技术选型 | [architecture.md](doc/zh-cn/architecture.md)、[functions/INDEX.md](doc/zh-cn/functions/INDEX.md) |
| §3 身份识别与三库存储 | [identity-and-storage.md](doc/zh-cn/identity-and-storage.md) |
| §4 索引交换、节点互联与全局查询 | [peer-network.md](doc/zh-cn/peer-network.md)、[global-catalog.md](doc/zh-cn/global-catalog.md) |
| §5–§6 媒体库、整理、伴随文件、Fetch 与重复清理 | [library-and-playback.md](doc/zh-cn/library-and-playback.md)、[automation-and-fetch.md](doc/zh-cn/automation-and-fetch.md) |
| §7 数据迁移 | [migration.md](doc/zh-cn/migration.md) |
| §8 播放与多来源路由 | [library-and-playback.md](doc/zh-cn/library-and-playback.md)、[mobile-client.md](doc/zh-cn/mobile-client.md) |
| §9 备份与对等同步 | [backup-and-sync.md](doc/zh-cn/backup-and-sync.md) |
| §10 AV1 自动优化 | [optimizer.md](doc/zh-cn/optimizer.md) |
| §11 UI 与移动端 | [interface.md](doc/zh-cn/interface.md)、[mobile-client.md](doc/zh-cn/mobile-client.md) |
| §12 安全、平台、打包与验收 | [security-and-packaging.md](doc/zh-cn/security-and-packaging.md)、[platform-notes.md](doc/zh-cn/platform-notes.md)、[ROADMAP.md](ROADMAP.md) |
