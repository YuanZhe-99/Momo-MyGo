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

向 `momo` 传入 `--headless` 会运行完全相同的 `internal/core`、`internal/storage` 与 `internal/server`，仅不创建图形窗口。Linux 或 NAS 无窗口部署与桌面端是同一产品。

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
| `GET /api/v1/events` | SSE 实时变更事件流 | 必须携带会话令牌 |

当 `RemoteAccessEnabled` 为 `false`（默认）时，`internal/server` 拒绝绑定任何非回环地址，并对所有路由使用进程内 256 位随机令牌进行常量时间校验。
