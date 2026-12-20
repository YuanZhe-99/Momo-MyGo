# 架构

`internal/momo` 在节点打开前载入 `avidentity` 与 `providers`，通过 `domain.Install` 和 `fetchcore.InstallCatalog` 一次性绑定进程策略。`momo.NewServer` 将来源发现、连接测试、导入预览和执行置于共享 API 的同一令牌校验下。`core.Node.RunImport` 处理取消与任务进度。

Momo MyGo 将每台 PC 作为一个完整节点运行：客户端与服务端合一于单个 Go + MyGo 二进制文件（`cmd/momo`），无独立 Server 产品，也无中心协调节点。

## 单节点分层

```text
cmd/momo (desktop / Android / --headless)
  ├── internal/momo          host routes, import jobs and registration
  │   ├── avidentity         catalog keys, parts and timeline markers
  │   ├── providers          authorized adapters and site policies
  │   └── migrate            read-only connectors and previews
  ├── internal/momo/gui      branded views, MyGo-UI and MediaCore/mediagui
  └── MyGo-MediaCore/core    node lifecycle and task orchestration
      ├── server, peer       loopback bearer API and pinned mutual TLS
      ├── peersync, backup   file and private operation exchange
      └── storage            catalog.db, media.db, userdata.db and assets/
```

- **目录与同步边界：** `catalog.db` 始终保持为仅含身份与可用性的轻量索引（零片名、封面、简介或磁盘路径）。在 `Stream` 模式（含 Android 轻量客户端）下，完整元数据按需获取，视频保留在原主机。在双方开启的 `Sync` 模式下，`MyGo-MediaCore/peersync` 直接经 `/peer/v1/sync/*` 交换文件、元数据、资源与规范化整理路径，绝不写入 `catalog.db` 或暴露对端 `root_path`。

## 四层作用域模型

设置遵循四层显式作用域（`#13`）：**全局应用（App）**（`gui.json`：主题、语言、强调色、布局、播放器位置、隐私、自启动、应用锁）、**媒体库（Library）**（`media.db`：整理模板/模式、库级 Fetch 范围/覆盖、AV1 库级规则与出站工作节点列表）、**本机设备（Device）**（`node.json`——绝不同步：`NodeID`、`DisplayName`、远程访问/监听地址、`AV1MaxThreads`、`AV1OnlyOnAC`、`AV1OnlyWhenIdle`、`AV1MinFreeGB`、`SyncDeleteRecoveryDays`、`SyncPauseWhilePlaying`、`SyncRateLimitBps`，以及系统凭据库与 `library_roots`）、**媒体库 × 设备（Library × Device）**（`peer_library_permissions`：`off | stream | sync`、`remote_library_id`、`sync_group_id`、`can_av1`）。

## 无窗口一致性

向 `momo` 传入 `--headless` 会运行完全相同的 `MyGo-MediaCore/core`、`MyGo-MediaCore/storage` 与 `MyGo-MediaCore/server`，仅不创建 GUI 窗口。Linux 服务器、NAS 或 Docker 运行（`Dockerfile`）属于同一产品：`--data-dir`（或 `MOMO_DATA_DIR`）指定挂载数据目录，`--remote-access` 与 `--peer-listen` 在启动时配置双向 TLS 1.3 `/peer/v1` 监听，`MOMO_AUTOPAIR_URI` 在首次启动时自动配对，可选纯内存 `MOMO_API_TOKEN`（`>= 32` 位可打印非空白 ASCII 字符，绝不落盘或入日志）供本地脚本访问 `/api/v1/...`。

## 本地 API 边界

| 接口 | 用途 | 安全规则 |
|---|---|---|
| `GET /api/v1/status` | 节点状态、协议版本、同步警告与计数 | 需 Bearer 令牌 |
| `PUT /api/v1/device/name` | 修改本台设备名称（写入 `node.json` 并同步至对等服务端与发现） | 1–64 个可见字符；已配对节点经 mTLS ping 刷新 |
| `GET / POST /api/v1/libraries` | 列出或注册本地媒体库（含 `DELETE`/`PATCH`、根目录、Fetch 来源覆盖） | 默认 `index_only`；删库零同步墓碑 |
| `GET /api/v1/catalog` | 分页去重全局目录 | 仅加载当前请求页 |
| `GET / PATCH /api/v1/works/{mediaID}` | 作品详情（含独立版本与文件）及手动元数据/番号编辑 | 校验 32 位十六进制 `MediaID`；改番号无损迁移 `MediaID` |
| `POST /api/v1/works/{mediaID}/locks` | 锁定或解锁元数据字段 | 优先于 Fetch/导入/同步 |
| `POST /api/v1/works/{mediaID}/favorite` | 更新收藏、评分与备注 | 存入 `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | 保存单个版本的播放进度 | 按 `EditionID` 隔离；按设备合并 |
| `GET /api/v1/files/{fileID}/stream` | 本地文件 HTTP Range 串流 | 仅 `FileID`；符号链接/根目录守卫 |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | 批量导出伴随 `.nfo` 文件 | 默认不覆盖 |
| `/api/v1/sources/*` 与 `/api/v1/fetch/*` | 来源矩阵、凭据、接口、自定义增删改查、字段优先级、批量/单条 Fetch、撤销 | 凭据不入 SQLite/日志/同步；内置行不可删除 |
| `/api/v1/review/*`、`/organize/*`、`/tasks/*`、`/import/*`、`/migrate/*` | 冲突审核、Dry Run / 应用 / 撤销整理、任务暂停/继续/取消、`Peach Data` 发现与只读导入 | 默认不覆盖；日志脱敏 |
| `/api/v1/peers/*`、`/api/v1/sync/*`、`/api/v1/userdata/sync` | 远程访问开关、配对、按库 `off\|stream\|sync`、首次同步计划/启动（`409 plan_stale`）、保护恢复/解绑（`423`）、恢复区还原、撤权 | 默认关闭远程访问；固定证书双向 TLS 1.3；保护仅手动恢复 |
| `/api/v1/backup/*` | 旧版选择性备份规则、单库 `.tar.gz` 元数据归档导入导出、三库快照列出/导出/暂存恢复/删除/清理、恢复演练、副本还原 | 不覆盖；确认镜像删除移入 `.momo-trash/`；严格校验 `upgrade-backup-*` 边界 |
| `/api/v1/optimizer/*` | 本地编码器探测、在线远程工作节点、库级策略、本机设备设置、任务、恢复项、执行、还原、清理过期项 | SHA-256 校验还原与安全提交 |
| `GET /api/v1/diagnostics` 与 `GET /api/v1/events` | 脱敏诊断 JSON 包与 SSE 实时变更流 | 需 Bearer 令牌 |

当 `RemoteAccessEnabled` 为 `false`（默认）时，`MyGo-MediaCore/server` 拒绝绑定任何非回环地址，并对每条路由使用进程级 256 位 Bearer 令牌做常量时间校验。
