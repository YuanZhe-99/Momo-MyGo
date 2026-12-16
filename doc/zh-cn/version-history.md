# 版本历史

## 0.0.3 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 03（自动化管理）：新增 `media.db` 迁移 v3（`fetch_providers`、`fetch_cache`、`fetch_provenance`、`review_items`、`organize_batches`、`organize_ops` 与带 `RedactLog` 脱敏的 `tasks`）、`internal/organize`（跨平台安全路径模板清洗、Dry Run 预览、同名冲突保护、日志化同卷/跨卷 SHA-256 校验移动与一键撤销）、`internal/fetch`（兼容 Peach `945ae9b`/amane `0.30.0` 的 8 类来源矩阵、尊重字段锁定的合并器、冲突进入待审核队列、鉴权/限流/结构变化自动暂停与可撤销溯源）、`internal/watcher`（防抖文件稳定监听器）、工作流 03 `/api/v1/*` 接口、200 条四语言 ARB 目录，以及原生 MyGo 1.0 待审核、文件整理、元数据来源与任务中心视图。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.2 · 2026-12-16

2026-12-16 完成 v0.1.0 工作流 02（本地媒体库）：新增 `internal/nfo`（兼容 Kodi/Jellyfin/Peach 的 `<movie>` 解析、防静默覆盖原子写入与伴随封面发现）、`internal/probe`（纯 Go MP4/MKV 容器头解析、流式 SHA-256 与可选 `ffprobe`）、`internal/scanner`（增量扫描、移动文件重关联保留 `FileID`/`EditionID`/进度、同番号多版本拆分与离线卷保留）、`media.db` 迁移 v2（`works_fts` 与实体别名/安全合并）、工作流 02 `/api/v1/*` 接口、165 条四语言 ARB 目录，以及原生 MyGo 1.0 媒体库封面渲染、探索与重复实体合并、详情内联编辑/评分/NFO 导出、离线禁止播放、全局 `Ctrl+K`/`Cmd+K` 搜索快捷键及内置 `ui/video` 与外部播放器。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.1 · 2026-12-16

2026-12-16 完成剩余开工核验并落地 v0.1.0 工作流 01（工程与数据基线）：新增 `internal/identity`、`internal/storage`（基于 `modernc.org/sqlite v1.64.0` 的 `catalog.db`、`media.db`、`userdata.db` 三库隔离）、`internal/config`、`internal/core`、`internal/server`（`/api/v1`）、四语言 ARB 目录（`locales/`）、原生 MyGo 1.0 桌面外壳（`internal/gui`）、统一入口 `cmd/momo`（桌面与 `--headless`）以及双语概念文档。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变；引入 `modernc.org/sqlite v1.64.0`。

2026-12-16 开工核验。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-16 初始化。仓库的工程约定（AGENTS.md）、计划（PLAN.md、ROADMAP.md，来自开发规划 Rev 4）、镜像文档、包含版本包与文档镜像检查的 Go 模块，以及 `design/` 中的界面稿。Go 1.27.5、MyGo v1.0.0-beta.13。
