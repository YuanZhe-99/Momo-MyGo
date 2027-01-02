# 架构设计

Momo MyGo 将每台电脑运行为同一个完整节点：单个 Go + MyGo 可执行文件（`cmd/momo`）同时承担客户端与服务端，不存在独立服务端产品，也没有中心协调服务器。在打开节点前，`internal/momo` 会在进程内一次性注册不可变的应用域规范（通过 `internal/momo/avidentity` 调用 `domain.Install`）与元数据来源目录（通过 `internal/momo/providers` 调用 `fetchcore.InstallCatalog`），并将宿主专属的数据迁移路由挂载在共享 `MyGo-MediaCore` 服务的同一套回环 Bearer 鉴权之下。

## 单节点分层结构

```text
cmd/momo (desktop / Android / --headless)
  ├── internal/momo          host route extensions and import task wiring
  │   ├── avidentity         domain identifiers, catalog codes, parts, and cut profiles
  │   ├── providers          authorized metadata adapters, site policies, and probes
  │   ├── webmedia           online browsing, playback resolution, and resource search
  │   └── migrate            read-only Peach Data and Jellyfin connectors
  ├── internal/momo/gui      desktop and Android views (MyGo-UI + MediaCore/mediagui)
  └── MyGo-MediaCore/core    node lifecycle, library queries, and task orchestration
      ├── server, peer       loopback bearer API and pinned Ed25519 mutual-TLS 1.3 peers
      ├── download           local HTTP(S)/aria2 queue and paired-device download outbox
      ├── peersync, backup   symmetric library sync, snapshots, and private op-log sync
      ├── scanner, organize  incremental scanning, root guards, Dry Run / Undo moves
      ├── resolver, streaming, optimizer  source ranking, Range/transcode tickets, AV1 pipeline
      └── storage            catalog.db, media.db, userdata.db, and assets/
```

- **轻量索引与对等同步边界**：`catalog.db` 始终只保存轻量的作品身份与可用性索引（不含任何标题、封面、简介、下载链接或磁盘路径）。在 `Stream` 串流模式下（含 Android 轻量客户端），完整元数据、分面筛选项与排序键均按需请求，视频原文件留在源电脑；在双方互开的 `Sync` 同步模式下，`MyGo-MediaCore/peersync` 直接通过 `/peer/v1/sync/*` 交换文件、元数据、图片资源与标准化相对整理路径，绝不污染 `catalog.db`，也绝不暴露对端 `root_path`。
- **启动互斥锁与安全升级**：桌面启动时优先获取 `mygo.App.RequestSingleInstanceLock()`（将 `momo://` 深链接转发给已运行窗口），随后图形模式与 `--headless` 模式均会在打开 SQLite 前对 `<dataDir>/momo.instance.lock` 加系统内核独占锁（`platform.LockDataDir`）。执行数据库结构迁移前必须先通过 `VACUUM INTO` 生成经完整性校验的快照，本地 `upgrade-backup-*` 更新快照自动清理并最多保留 7 份（`updater.DefaultMaxBackups`）；若更新器发生版本回退，启动时也会在打开数据库前自动恢复对应的 `upgrade-backup-<version>` 快照。
- **在线浏览与元数据补全、下载边界分离**：在线浏览（`internal/momo/webmedia` + `MyGo-MediaCore/online/web`）与元数据补全（`internal/momo/providers`）相互独立。用户显式选择已启用站点、浏览分类或提交搜索并选中条目后才执行播放解析；向资源站点发送检索词须经单独核对操作，确认下载时再次校验目标库权限后交由下载服务执行。网站会话与临时串流地址绝不进入 `catalog.db`、对等同步或诊断包。

## 四层配置作用域模型

所有配置严格划分为四个作用域，确保硬件限额、本机私有路径与共享媒体库规则互不串扰：

- **应用层 App（`gui.json`）**：主题外观、界面语言、强调色、导航布局、视图模式、卡片大小、排序方式、播放器位置、播放手势偏好、模糊封面、登录自启动与应用锁状态。保存的内容相同时跳过写入。发生变化时，先写入独立文件，关闭后再重命名替换。
- **媒体库层 Library（`media.db`）**：整理模式（`index_only` 或 `organize`）、路径模板、分段编号格式、未知年份与无番号归档目录名、移动确认开关、按库 Fetch 来源覆盖策略，以及 AV1 画质档位 / 替换模式与允许协作的远端工作节点列表。
- **本机设备层 Device（`node.json`、`downloads.json` 与系统钥匙串——永不同步）**：`NodeID`、`DisplayName`、远程访问开关及监听 / 通告地址、`library_roots` 本机挂载路径、Fetch 后台开关与限速档位、AV1 线程 / 电源 / 空闲 / 剩余磁盘限制、同步删除恢复保留天数（`SyncDeleteRecoveryDays`）、播放让路与带宽上限、本机下载偏好与 `aria2` 配置，以及保存在系统钥匙串中的站点凭据。
- **媒体库 × 设备层 Library × Device（`media.db` 中的 `peer_library_permissions`）**：按配对设备、按媒体库管理的共享模式（`stream | sync`）、`remote_library_id`、`sync_group_id` 以及配对默认开启的操作授权（`can_browse`、`can_play`、`can_av1`、`can_download`，覆盖所有常规本地媒体库直至移除设备）。

## 无窗口模式一致性

向 `momo` 传入 `--headless` 会运行完全相同的 `MyGo-MediaCore/core`、`storage`、`download`、`peer` 与 `server` 组件，仅省去图形窗口创建。Linux 服务器、NAS 或 Docker 容器（`Dockerfile`）运行的是同一款产品二进制：

- **数据目录与配置档隔离**：`--data-dir`（或 `MOMO_DATA_DIR`）指定持久化数据目录，`--profile`（或 `MOMO_MYGO_PROFILE`）隔离多套命名配置档。
- **远程访问与首选节点端口**：`--remote-access` 开启[对等节点监听](peer-network.md)，`--peer-listen` 设置首选监听地址而不覆盖持久化开关状态（可通过无界面启动输出中的 `peerAddr` 核对实际绑定端口）。
- **启动与自动配对**。`core.OpenWithForeground` 会先暂停常规任务，等待应用配置浏览器并恢复凭据。随后无界面节点进入活动状态，图形界面节点在窗口可见时进入活动状态。设置 `MOMO_AUTOPAIR_URI` 后，无界面节点在下载服务启动后尝试配对，图形界面节点在首次进入前台时尝试。配对即启动目录与个人数据交换，双向文件同步仍须另行接受。
- **可见性绑定读取与节点/网络任务租约**：`Node.BackgroundWorkContext` 使常规界面读取随窗口隐藏而取消，`Node.RunNodeTask` 跟踪包括下载调度器在内的节点级任务直至干净关闭，获准的传输则通过 `BeginNetworkTask` 独立持有网络资源而不依赖页面是否可见（详见[页面刷新与封面](interface.md)、[下载服务管理](downloads.md)与[进度提交](library-and-playback.md)）。
- **仅驻留内存的 API Bearer 令牌**：`MOMO_API_TOKEN`（不少于 32 位非空白可见 ASCII 字符，仅驻留内存，从不写入磁盘或日志）供本机运维脚本向 `/api/v1/*` 发起鉴权请求。

## 本地 API 接口边界

| 接口路由 | 用途 | 安全规则 |
|---|---|---|
| `GET /api/v1/status` | 节点状态、协议版本、当前同步警告与统计计数 | 必须携带 Bearer 令牌 |
| `PUT /api/v1/device/name` | 修改本机 `DisplayName` 并向可达配对节点推送更新 | 1–64 个可见字符；仅经双向 TLS 校验后生效 |
| `GET / POST / PATCH / DELETE /api/v1/libraries/*` | 管理本地媒体库、根目录、Fetch 覆盖规则、离线统计与缺失记录清理 | 默认 `index_only`；删库不发出任何同步删除墓碑 |
| `GET /api/v1/catalog` | 支持设备、媒体库、编码、全文、分面筛选与排序的分页去重全局目录 | 仅对当前请求页加载完整摘要 |
| `GET / PATCH /api/v1/works/{mediaID}` 与 `/move` | 获取作品详情（版本 / 文件分离）、手动编辑元数据或番号及跨库迁移文件 | 校验 32 位十六进制 `MediaID`；零覆盖原子移动或校验复制 |
| `POST /api/v1/works/{mediaID}/locks` | 锁定或解锁指定元数据字段 | 锁定字段优先于 Fetch、导入与同步 |
| `POST /api/v1/works/{mediaID}/favorite` | 更新收藏状态、星级评分与个人备注 | 独立存储于 `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | 保存指定版本的播放进度与完播状态 | 严格绑定 `EditionID`；按设备时间窗合并 |
| `GET /api/v1/files/{fileID}/stream` | 按字节范围（HTTP Range）串流本地媒体文件 | 仅接受 `FileID`；严格校验根目录边界与符号链接 |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | 批量导出伴随 `<movie>` `.nfo` 文件 | 默认绝不覆盖已有文件 |
| `/api/v1/sources/*` 与 `/api/v1/fetch/*` | 来源健康检查、凭据配置、自定义 JSON API、限速档位、人机验证处理、执行 Fetch 与撤销 | 凭据仅存系统钥匙串或内存，不落库不入日志 |
| `/api/v1/downloads/*` | 本机 HTTP(S) / 种子 / 磁力队列、跨设备委托下载、下载设置与引擎状态 | 必须携带 Bearer 令牌；下载链接不进入 `catalog.db` |
| `/api/v1/review/*`、`/organize/*`、`/tasks/*`、`/import/*`、`/migrate/*` | 冲突待审核、整理预演 / 应用 / 撤销、任务中心控制及只读 Peach / Jellyfin 导入 | 默认禁止覆盖；任务日志落盘前自动脱敏 |
| `/api/v1/peers/*`、`/api/v1/network/*`、`/api/v1/sync/*`、`/api/v1/userdata/sync` | 远程访问开关、配对（二维码 / 6 位码 / `4×4` 节点 ID / URL）、EasyTier MyGo App 组网助手状态与开关、桌面端内置 EasyTier 网络（仅写入密钥）、显式同步请求（含重试与取消）、接收方媒体库选择、`stream\|sync` 矩阵、首次同步计划、异常熔断与恢复区管理 | 远程访问默认关闭；固定指纹双向 TLS 1.3；EasyTier 密钥仅写入绝不回显或进入诊断；配对即默认串流、下载、个人资料同步与 AV1 协助；双向 `sync` 必须由接收方接受；熔断需手动恢复 |
| `/api/v1/backup/*` | 选择性备份规则、`.tar.gz` 加密单库元数据归档、三库快照导出与恢复、恢复演练 | 默认不覆盖；严格限制 `upgrade-backup-*` 目录边界 |
| `/api/v1/optimizer/*` | 编码器实时探测、远端工作节点、媒体库规则、本机资源限制、任务与原文件 SHA-256 校验恢复 | 必须通过完整解码与画质 / 空间门槛后才提交 |
| `GET /api/v1/diagnostics` 与 `GET /api/v1/events` | 脱敏 JSON 诊断包导出与 SSE 实时事件流 | 必须携带 Bearer 令牌；自动剥离令牌、路径与标题 |

本地 HTTP 服务默认严格绑定回环地址（默认 `127.0.0.1:0`，可通过 `--listen` 指定回环端口），并使用常量时间比较校验每个 `/api/v1/*` 请求的进程级 256 位随机 Bearer 令牌。
