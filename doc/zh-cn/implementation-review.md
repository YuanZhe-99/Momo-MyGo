# 实现审查 · 0.0.13

2026-12-16 对 `aa11d45` 的审查发现，PC 与 Android 统一交付的 v0.1.0 仍有发布阻断项。
最紧急的风险是误删或覆盖其他文件、传输备份规则以外的文件，以及对错误的媒体库执行操作。
以下记录仅描述该提交的行为，验收状态见[路线图](../../ROADMAP.md)。

## 文件安全、权限与隐私

| 证据 | 观察结果与影响 | 审查时的代码位置 |
|---|---|---|
| Windows 临时文件 | 替换模式下，合成 MP4 的输出覆盖了同名的既有 MKV。随后在两个路径分别写入无关内容，还原返回成功，却删掉了新 MKV 并覆盖了新 MP4。实验模拟编码，实际执行文件提交、数据库操作和还原。还原时仅校验恢复区文件的哈希。 | `internal/optimizer/pipeline.go:395–499` |
| Windows → WSL2 | 厂家和标签均不匹配的规则仍发出一个文件。执行两次后，同一路径在目标端登记了两个文件标识。重扫后仅一条记录保留来源标识，另一条又可参与备份。执行器对 `metadata_only` 和 `index_only` 直接返回成功，也未使用已存的限速值。 | `internal/backup/backup.go:204–268,365–476`, `internal/scanner/scanner.go:261–278`, `internal/storage/media.go:908–923` |
| 源码与本地 Fetch 实测 | Android 选第一台配对 PC 并提交作品标识。未指定库时，任一库的权限都可能满足检查。执行端忽略作品标识，默认选第一个库或第一条备份规则。本地对单库发起 Fetch 时处理了两个库的作品，查询仅取第一页，最多 100 条。 | `internal/gui/mobile_shell.go:795–807`, `internal/peer/manage.go:50–82`, `internal/core/mobile_remote.go:111–158`, `internal/core/automation.go:69–94` |
| 源码 | 用户数据拉取与推送只检查配对关系。日志包含备注、收藏、评分和进度，缺少独立用户或库授权。文件哈希校验也未检查备份权限。接收备份时用对端提供的番号构造目标路径，未验证最终位置是否在库内，冲突时的备用路径也没有排他占用。 | `internal/backup/backup.go:189–221,277–343`, `internal/storage/userdata.go:169–178`, `internal/core/mobile_remote.go:79–95` |
| 源码 | 桌面和手机的应用锁开关都设置同一个固定 PIN。即使已启用应用锁，应用仍以解锁状态启动。空闲锁定判断没有接入运行流程。首页隐藏历史的偏好可保存，但首页仍绘制“继续观看”。 | `internal/gui/settings.go:160–202`, `internal/gui/mobile_shell.go:584–598`, `internal/gui/app.go:211–259,599–611`, `internal/gui/pages.go:71–88` |
| 源码 | 整理在执行时重新计算移动清单。跨卷移动先删除源文件，再更新数据库路径。失败的操作可能已经移动文件，却不在撤销范围内，整批仍可标记为 `committed`。AV1 仅测开头两秒，替换前未复核完整输出的实际节省率。 | `internal/core/automation.go:193–218`, `internal/organize/organize.go:334–402,437–483`, `internal/optimizer/pipeline.go:92–119,279–332` |

## 媒体数据库与迁移

| 证据 | 观察结果与影响 | 审查时的代码位置 |
|---|---|---|
| 同时持有四个 `media.db` 连接 | 仅首个连接启用外键，繁忙超时为 5,000 毫秒。其余三个连接的两项值均为 0。连接池仅执行了一次连接级 PRAGMA。分开的外键还允许一个作品的文件关联到另一个作品的版本。 | `internal/storage/store.go:124–146`, `internal/storage/media.go:119–152,895–929` |
| 合成 MP4 重扫 | 将时长 600 秒的文件原位换成 120 秒的文件后，哈希已改变，但版本标识、600 秒的版本时长和 520 秒续播点均沿用旧值。两个时长都未知的文件也可能在缺乏时间轴证据时被合并。 | `internal/scanner/scanner.go:192–203,246–278,305–329` |
| 锁定字段后执行 `SourceImport` | 标题受保护，但手填的厂家和系列都被覆盖。编辑器写入 `studio_id` 和 `series_id`，存储层却检查 `studio` 和 `series`。编辑器也漏掉了人物和标签的锁定。 | `internal/core/node.go:752–801`, `internal/storage/media.go:653–684,720–756` |
| 合成 Jellyfin HTTP 响应 | 两个本地剪辑、源时长未知时，导入把 45 秒进度写给第一个版本。本地续播到 75 秒后再次导入，进度退回 45 秒，并产生第三条历史事件，还会向对端发送新的操作。 | `internal/migrate/engine.go:177–199,396–412`, `internal/storage/userdata.go:302–325` |
| 源码 | 匹配只按文件名索引文件、按番号索引作品，未使用请求中的根路径映射。同一来源的多个同番号条目在查找外部身份前便相互覆盖，先前记录的版本映射也被丢弃。 | `internal/migrate/engine.go:260–276,309–370` |

## 跨节点目录、播放与用户数据

| 证据 | 观察结果与影响 | 审查时的代码位置 |
|---|---|---|
| Windows ← WSL2 | 两个共享作品之间放入 500 条未共享记录，重试仍然看不到后一个作品。服务端先限量再过滤，客户端收到过滤后的短页就停止，存储层只将游标推进到最后一条可见记录。 | `internal/peer/sync.go:87–117`, `internal/core/global.go:30–51`, `internal/storage/catalog.go:246–263` |
| Windows 双节点，仅两条记录 | 补授权较早的条目时收到零条变更。取消较晚条目的授权后，其缓存标题和索引仍然可见。解除配对清除了索引，但已下载的封面仍在 `cache/covers`，清理逻辑却在 `assets` 中查找另一种命名的文件。 | `internal/storage/peers.go:161–177`, `internal/core/peers.go:124–129,152–165`, `internal/core/mobile_remote.go:32–40` |
| Windows 与 WSL2，Windows 上另行复测 | 手改标题后，列表保留旧标题，实时详情已是新值。编辑只更新 `media.db`，没有发布目录修订。重放旧番号时主表保留新值，FTS5 检索结果却回退了。 | `internal/core/node.go:752–801`, `internal/storage/catalog.go:221–245` |
| Windows ← WSL2 | 只有浏览权限且指定单个版本时，两个剪辑都被列为可播放。实际文件接口正确拒绝 Range 请求，返回 403，授予播放权限后返回 206。来源解析将所有远端候选标为已授权，时延固定为 10 毫秒，漏掉远端版本筛选。`ResolveFailover` 未接入实际播放流程。 | `internal/core/playback.go:38–44,85–113`, `internal/peer/stream.go:37–60`, `internal/resolver/resolver.go:102` |
| Windows → WSL2 | 第 501 条操作为收藏。两次推送分别应用 500 和 0 条，接收端停在序号 500，仍为未收藏。推送始终从零开始，拉取每次只读一页。合并进度还忽略 `playCount`，首次插入固定为 1。 | `internal/backup/backup.go:336–343,607–632`, `internal/storage/backup.go:324–363` |
| Windows 与 WSL2 | 空库和已有副本但目标离线时，恢复演练都检查了 0 份远端文件并报告 `passed`。实际检查了本地快照完整性，未从远端还原媒体。 | `internal/backup/backup.go:540–602` |
| 源码 | 对端监听默认使用通配地址和临时端口，配对直接保存通告的监听地址。未发现定时后台同步或地址刷新。远端搜索在客户端每页都会请求第一页，先限量再按库过滤。 | `internal/config/config.go:90–103`, `internal/core/peers.go:80–92`, `internal/peer/transport.go:202–209`, `internal/peer/sync.go:269–284`, `internal/core/global.go:182–239`, `cmd/momo/main.go:63–103` |

## Android 与桌面界面

提供的 25 张 PNG 中，23 张来自 `ui.NewTester`，两张显示 Android 模拟器上的空库。
`internal/gui/mobile_test.go:91–98` 直接设置播放标志并断言预览文字。桌面播放器截图未选中媒体。
备份和优化界面的计数与任务由 `internal/gui/gui_test.go:508–591` 预置。这些图能证明相应界面绘制了哪些内容。

| 证据 | 观察结果与影响 | 审查时的代码位置 |
|---|---|---|
| Android 16 模拟器与 MyGo 点击测试 | 点击配对后状态已改变，切换标签页后才出现表单。配对成功后仍可能显示无设备。目录收到新条目通知时，屏幕仍显示空库。`ui.DynamicOn` 的键缺少配对状态、目录内容、播放器就绪状态、错误与时间。 | `internal/gui/mobile_shell.go:116–163,519–548`, `internal/gui/app.go:334–339,435–467` |
| Android 16 模拟器 | 远程播放 H.264 时停留在 `MEDIA3 / EXOPLAYER`，Media3 记录 `Cleartext HTTP traffic to 127.0.0.1 not permitted`。改变尺寸后才显示 `Source error`。播放器的本机票据使用 HTTP，连接 PC 使用双向 TLS。断开连接后已下载样片可解码，控件仍要等布局变化才更新。 | `internal/core/playback.go:149–158`, `internal/gui/mobile_player.go:60–92,137–162`, `mygo.json` |
| 源码与 Windows → WSL2 | 480p 与 720p 请求同一模式。串流实现要求本机 FFmpeg 和本地输入，输出固定高 720。远端测试在缺少 FFmpeg 时返回 503。即使安装 FFmpeg，远端输入分支仍会返回 400。 | `internal/gui/mobile_player.go:225–247`, `internal/streaming/streamer.go:125–154` |
| 模拟器与 MyGo 点击测试 | 选中 AV1 仍显示 H.264 作品，筛选条件没有传入查询。媒体库请求 24 条，移动端没有翻页入口。宽 390 时最后一个操作按钮右缘达到 436。仅授予浏览和播放权限时，详情仍将远程操作标为已授权。 | `internal/gui/mobile_shell.go:385–421,759–786`, `internal/gui/app.go:390–413` |
| 模拟器、MyGo 点击测试与源码 | 测试中切换作品后沿用旧版选择，导致第二个作品的本地来源数为零。收藏列表只显示星级和播放，缺少标题。手机设置沿用桌面导航、独立窗口和登录自启选项。配对可粘贴 URI，缺少相机扫码入口。详情缺少 `design/Mobile.html` 中的续播信息、人物和标签。 | `internal/gui/mobile_shell.go:434–459,518–548,633–722,842–849,893–898`, `internal/gui/mobile_player.go:285–298` |
| Windows ← WSL2 | 清理离线文件后，磁盘文件数归零，但目录仍有一项本地可用的作品，且被优先选中播放。下载只计算自身哈希，未与源端摘要比较，输出统一命名为 MP4。 | `internal/core/offline.go:90–145,174–181`, `internal/core/playback.go:31–65` |
| 截图与源码 | 桌面节点页开启远程访问时，侧栏仍写死“仅本地”。来源页显示多类来源就绪，运行时却只注册本地 NFO，缺少适配器时直接跳过。文件稳定监听器没有接入运行流程。登录自启开关只保存偏好。 | `internal/gui/shell.go:238,263`, `internal/fetch/fetch.go:54–64,123–132`, `internal/watcher/watcher.go:46–78`, `internal/gui/settings.go:205–218` |

## 验证范围

Windows 11 ARM64 上普通与关闭 CGO 的测试、Go vet、MyGo vet、格式检查和 319 条文案的生成一致性检查通过。
以上额外场景通过临时 Go 测试覆盖文件执行，独立于仓库已有测试。Windows 与 Debian WSL2 的两个独立 ARM64
进程运行了实际应用的 SQLite 和双向 TLS 实现。Android 16 ARM64 模拟器运行从 `aa11d45` 构建的调试 APK，
通过 ADB 反向端口转发连接 Windows 节点，同步了两条合成样片并回传一次收藏操作。第一次冷启动发生输入焦点响应超时，
重试后显示界面。模拟器桌面进程也报告过超时，原因尚未归定。测试尺寸为 1080×2400 与 2208×1840。
本轮未验证手机真机、实体铰链、硬件 AV1、实体局域网和 macOS。
