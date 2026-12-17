# 架构设计

Momo MyGo 在每台 PC 上运行同一个完整节点：单个 Go + MyGo 可执行文件（`cmd/momo`）同时包含客户端与服务端，没有独立服务端产品，也不设中心节点。

## 单节点分层

```text
cmd/momo (desktop GUI or --headless)
  ├── internal/gui       Native MyGo 1.0 interface and tray
  ├── internal/server    Versioned HTTP + SSE API (/api/v1/...)
  └── internal/core      Single-node business logic and FileID stream guard
        ├── internal/config    Node identity and local-only settings (node.json)
        ├── internal/identity  128-bit hex IDs, code normalization, timeline rules
        └── internal/storage   catalog.db, media.db, userdata.db + assets/
```

## 无窗口运行一致性

向 `momo` 传入 `--headless` 会运行完全相同的 `internal/core`、`internal/storage` 与 `internal/server`，仅不创建图形窗口。Linux 服务器、NAS 或 Docker 容器运行（根目录 `Dockerfile`）与桌面端是同一产品：`--data-dir`（或 `MOMO_DATA_DIR`）可指定挂载的数据目录，`--remote-access` 与 `--peer-listen` 可在启动时开启并指定双向 TLS 1.3 `/peer/v1` 监听地址，`MOMO_AUTOPAIR_URI` 支持首次启动自动配对，可选的内存环境变量 `MOMO_API_TOKEN`（至少 32 个非空白可打印 ASCII 字符，绝不落盘或写入日志）允许本机运维脚本安全调用 `/api/v1/...`。

## 本地 API 边界

| 接口 | 用途 | 安全约束 |
|---|---|---|
| `GET /api/v1/status` | 节点状态、协议版本与计数 | 必须携带会话令牌 |
| `GET / POST /api/v1/libraries` | 查询或创建本地媒体库 | 默认 `index_only` 模式 |
| `GET /api/v1/catalog` | 分页去重全局目录 | 仅加载当前请求页 |
| `GET /api/v1/works/{mediaID}` | 作品详情（版本与文件分离） | 校验 32 位十六进制 `MediaID` |
| `POST /api/v1/works/{mediaID}/locks` | 锁定或解锁元数据字段 | 阻止 Fetch/导入覆盖 |
| `POST /api/v1/works/{mediaID}/favorite` | 更新收藏、评分与备注 | 写入 `userdata.db` |
| `POST /api/v1/editions/{editionID}/progress` | 按版本保存播放进度 | 严格绑定 `EditionID` |
| `GET /api/v1/files/{fileID}/stream` | 按 HTTP Range 串流本地文件 | 仅接受 `FileID` 并校验符号链接边界 |
| `POST /api/v1/libraries/{libraryID}/nfo/export` | 批量导出伴随 `.nfo` 文件 | 默认不覆盖已有文件 |
| `/api/v1/sources/*` 与 `/api/v1/fetch/*` | 来源矩阵、凭据、接口地址、自定义来源增删（`POST /sources/custom`、`DELETE /sources/{providerID}`）、字段优先级（`/fetch/field-priorities[/{field}]`）与批量/单作品 Fetch（`/fetch/work`） | 凭据不入库、不入日志、不同步；禁止删除内置来源 |
| `/api/v1/review/*`、`/organize/*`、`/tasks/*`、`/import/*` | 冲突待审核、Dry Run / 应用 / 撤销整理、任务暂停/继续/取消与只读 Peach/Jellyfin 导入 | 默认不覆盖；日志自动脱敏 |
| `/api/v1/peers/*` 与 `/api/v1/userdata/sync` | 远程访问开关、配对邀请/加入、按库与用户数据权限、同步、探测与撤销 | 默认关闭远程访问；证书固定双向 TLS 1.3 |
| `/api/v1/backup/*` | 规则增删改、执行、镜像删除预览/应用、远端元数据快照、本地归档导入导出、三库快照列表/导出/暂存恢复、恢复演练与副本恢复 | 默认不覆盖；镜像删除仅移入 `.momo-trash/` |
| `/api/v1/optimizer/*` | 本地编码器探测、在线远程工作节点、库级策略、任务、恢复区、运行、还原与清理过期恢复 | 双向 SHA-256 校验还原与安全提交 |
| `GET /api/v1/diagnostics` 与 `GET /api/v1/events` | 脱敏诊断 JSON 包与 SSE 实时变更事件流 | 必须携带会话令牌 |

当 `RemoteAccessEnabled` 为 `false`（默认）时，`internal/server` 拒绝绑定任何非回环地址，并对所有路由使用进程内 256 位随机令牌进行常量时间校验。
