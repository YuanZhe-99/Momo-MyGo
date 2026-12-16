# Momo MyGo 文档

**本文档是代码的权威描述。** `doc/en-us/` 为源文本；`doc/zh-cn/` 逐文件镜像。计划与未完成的工作不写在
这里；计划进行期间，它只存在于仓库根目录的 `PLAN.md` 与 `ROADMAP.md`。

Momo MyGo 是本地优先的私有媒体管理器。每台 PC 运行同一个完整节点，Client 与 Server 合一于一个
Go + MyGo 应用；配对的节点交换轻量索引，组成一个全局媒体库。目前尚无实现：仓库中是计划、工程约定与
`design/` 中的界面稿。

| 文档 | 内容 |
|---|---|
| [upstream.md](upstream.md) | 参考项目及已核验的内容 |
| [third-party.md](third-party.md) | 复用的代码与依赖、许可证及义务 |
| [platform-notes.md](platform-notes.md) | 各平台已实现与已验证的内容 |
| [development.md](development.md) | 环境、命令与开发流程 |
| [translation-guide.md](translation-guide.md) | 镜像规则与术语表 |
| [version-history.md](version-history.md) | 各版本及其使用的上游版本 |
| [functions/INDEX.md](functions/INDEX.md) | 各包的职责与关键声明 |

## 上游版本

Go 与 MyGo 不固定版本：始终跟随最新发布。下表为上次检查（2026-12-16）时的最新版本。

| 组件 | 策略 | 上次检查时的最新版本 |
|---|---|---|
| Go | 最新发布 | 1.27.5 |
| MyGo | 最新标签 | v1.0.0-beta.13 |
| Peach | 固定参考 commit，经决定后移动 | 尚未选定 |
| SQLite 驱动、播放器、FFmpeg、编码器 | 在各自工作流中选定并记录 | 尚未选定 |
