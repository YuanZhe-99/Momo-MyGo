# 函数索引

每个 Go 包占一行，列出职责与优先阅读的声明。各声明均在文档注释中包含函数说明层（首句说明用途；非平凡声明补充输入、返回、副作用与注意事项）。

| 包 | 职责 | 入口声明 |
|---|---|---|
| `cmd/momo` | 统一 PC 节点入口（桌面图形界面与 `--headless` 无窗口模式） | `main` |
| `internal/config` | 节点数据目录与 `node.json` 原子读写 | `DefaultDataDir`, `LoadOrCreate`, `Save` |
| `internal/core` | 单节点核心、协调写入与 `FileID` 串流路径边界校验 | `Open`, `Node.Status`, `Node.CreateLibrary`, `Node.RegisterWork`, `Node.ResolveLocalStreamFile` |
| `internal/gui` | 原生 MyGo 1.0 桌面外壳、首次引导、各业务视图、设置页与托盘 | `New`, `App.Focus`, `App.Start`, `ApplyTheme`, `App.NewTray` |
| `internal/identity` | 128 位十六进制标识、番号标准化与作品/版本/文件分离类型 | `ValidID`, `ParseCode`, `MediaIDForCode`, `SameTimeline` |
| `internal/server` | 版本化回环 HTTP + SSE API（`/api/v1/...`）与会话令牌鉴权 | `New`, `Server.Start`, `Server.Shutdown`, `Server.Token` |
| `internal/storage` | 三库隔离 SQLite 存储（`catalog.db`、`media.db`、`userdata.db`）与 `VACUUM INTO` 快照 | `Open`, `Store.QueryGlobalCatalog`, `Store.UpsertWork`, `Store.RecordEditionProgress`, `Store.RevokePeer`, `Store.SnapshotAll` |
| `internal/version` | 产品版本号 | `Version`, `Older` |
| `locales` | 四语言 ARB 目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）与生成访问器 | `In`, `AppTitle` |
| `tools/checkdocs` | 文档镜像检查工具 | `main` |
