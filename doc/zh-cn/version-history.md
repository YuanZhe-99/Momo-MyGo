# 版本历史

## 0.0.1 · 2026-12-16

2026-12-16 完成剩余开工核验并落地 v0.1.0 工作流 01（工程与数据基线）：新增 `internal/identity`、`internal/storage`（基于 `modernc.org/sqlite v1.64.0` 的 `catalog.db`、`media.db`、`userdata.db` 三库隔离）、`internal/config`、`internal/core`、`internal/server`（`/api/v1`）、四语言 ARB 目录（`locales/`）、原生 MyGo 1.0 桌面外壳（`internal/gui`）、统一入口 `cmd/momo`（桌面与 `--headless`）以及双语概念文档。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变；引入 `modernc.org/sqlite v1.64.0`。

2026-12-16 开工核验。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-16 初始化。仓库的工程约定（AGENTS.md）、计划（PLAN.md、ROADMAP.md，来自开发规划 Rev 4）、镜像文档、包含版本包与文档镜像检查的 Go 模块，以及 `design/` 中的界面稿。Go 1.27.5、MyGo v1.0.0-beta.13。
