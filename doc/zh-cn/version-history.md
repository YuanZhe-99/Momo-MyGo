# 版本历史

## 0.4.6 — 2027-01-02

- 修复远程桌面看不到验证窗口的问题。窗口会在 Momo 所在的屏幕上打开。共享桌面时，对方也能看到登录页面。
- 在**来源**中登录并确认保存后，只要系统安全存储可用，重启应用就能继续使用有效的 Cookie。可随时清除单个站点或全部站点的登录状态。网站仍可让会话到期或要求重新验证。登录和验证均在 Momo 内完成。
- 手动为单部影片[获取资料](automation-and-fetch.md)时，批量查询及其验证提示会暂停。延长了同一站点的请求间隔，并改进作品匹配、日本发行日期换算、人物和标签去重。
- 网页、站点 JSON、资源搜索和图片均由浏览器内核读取。无界面节点访问网站需安装 Chromium、Chrome 或 Edge。Docker 镜像已包含 Chromium。macOS 无界面节点只使用无需弹窗授权即可访问的钥匙串条目。
- [在线浏览](webmedia.md)新增等宽分类、滚轮横向滚动和页码。回到已缓存的页面时会恢复浏览位置。打开影片可查看详情和相关推荐，点按封面即可播放。
- 在影片卡片、详情页或播放界面都能收藏或取消收藏。即使没有共享媒体库，配对设备重新连接后也会同步更改。两端都需升级才能同步在线收藏。网站登录状态和播放地址仅保留在本机。
- 升级 MyGo-MediaCore 至 `v0.7.2`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.20`、MyGo-UI `v0.3.1`、MyGo-Network `v0.4.0` 和 MyGo-Helper `v0.1.2`，版本未变。对照了 Peach `v0.65.0`（预发布）和 `master` 的 `945ae9b`，两者均使用 amane `0.30.0`。另行核对了 amane 服务 `v0.33.3` 和 `main` 的 `42d734b`。

## 0.4.5 — 2027-01-02

- [资料检索](automation-and-fetch.md)可让同站其他作品沿用已验证的会话，每部作品仍单独请求。闲置 15 分钟后会话自动清除，网站再次要求验证时会重新显示窗口。
- 手动获取遇到验证时，支持的设备会自动打开独立窗口。DMM 可跳转到官方账号页。桌面端点击**返回原页并复查**，Android 点按**复查**，即可重试原请求。也可以跳过该来源或稍后处理。窗口会标明是仅检查连接，还是有作品等待获取资料。
- 相同字段的候选值不变时不再重复送审。自动获取跳过待审核和已审核的作品，手动获取仍可补齐缺失资料。
- [在线浏览](webmedia.md)默认允许同站语言回退。在线页、来源页和通用设置都可调整网站语言。改进分类识别、翻页与动态页面加载。
- 升级 MyGo-MediaCore 至 `v0.7.1`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.20`、MyGo-UI `v0.3.1`、MyGo-Network `v0.4.0` 和 MyGo-Helper `v0.1.2`，版本未变。本次对照 Peach `v0.65.0`（预发布）及其默认分支，两者均使用 amane `0.30.0`。

## 0.4.4 — 2027-01-01

- 播放配对设备上的视频时，即使解码器没有报错，内置播放器也能发现长时间停顿。播放器会先重试当前来源，再尝试切换到同一剪辑、同一分段的其他来源续播。暂停时拖动进度条会保持暂停。
- 直接播放时更快切换无响应的网络路径。实时转码使用更短的分片以缩短起播等待。自动选源会考虑播放器实际收到的画质和来源电脑的转码能力。
- 完成站点验证后，[资料检索](automation-and-fetch.md)可在原隔离窗口内继续原任务。详情页要求二次验证时会保留会话。合并结果仍遵守字段锁和审核状态，支持按原批次撤销。改进厂商、作品和人物匹配，并从其他适用来源补齐缺失字段。
- [在线浏览](webmedia.md)会拦截意外语言切换，切换界面语言时刷新分类名称并保留所选筛选项。MissAV 新增日榜、周榜和月榜，上架与分类结果支持站点排序。卡片仅显示站点给出的名次。
- 升级 MyGo-MediaCore 至 `v0.7.0`、MyGo 至 `v1.0.0-beta.20`。已核对 Go `1.27.5`、MyGo-UI `v0.3.1`、MyGo-Network `v0.4.0` 和 MyGo-Helper `v0.1.2`，版本未变。本次对照 Peach `v0.65.0`（预发布）及其默认分支，两者均使用 amane `0.30.0`。

## 0.4.3 — 2026-12-29

- MissAV 的浏览、搜索、影片详情和播放页面跟随应用语言。列表卡片直接显示站点提供的片名，番号用大写显示，无需逐部打开详情。
- 播放 MissAV 和 Jable 影片时，可在播放器工具栏收起或展开相关影片。
- 手动启动桌面应用时直接显示窗口。启动到系统托盘或菜单栏的选项仅在登录自启时生效。
- 升级至 MyGo `v1.0.0-beta.19`。已核对 Go `1.27.5`、MyGo-UI `v0.3.1`、MyGo-Network `v0.4.0`、MyGo-MediaCore `v0.6.0` 和 MyGo-Helper `v0.1.2`，版本未变。

## 0.4.2 — 2026-12-28

- 修复 MissAV 把带数字的栏目当作影片以及无法显示封面的问题。MissAV 和 Jable 的播放页会在播放器右侧或下方用原生列表展示所选影片的相关推荐，全屏时自动收起。
- 能唯一识别播放器时，内嵌视图会放大网站原有的播放器和控件。Linux 可按需加载 WebKitGTK 6.0。Android 支持独立 WebView 配置和应用内验证，关闭或切换到后台时清理会话。详见[平台要求](platform-notes.md)与[在线播放](webmedia.md)。
- 升级至 MyGo-MediaCore `v0.6.0`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.17`、MyGo-UI `v0.3.1`、MyGo-Network `v0.4.0` 和 MyGo-Helper `v0.1.2`，版本未变。

## 0.4.1 — 2026-12-28

- 在线浏览和磁力检索可直接使用，来源开关保存在本机。MissAV 和 Jable 支持修改域名、跟随同站跳转和识别路径前缀变化。Windows 和 macOS 在可用时分别使用 WebView2 和 WKWebView 加载影片页。需要网站播放器时自动切换到影片页。
- 已核对 Go `1.27.5`、MyGo `v1.0.0-beta.17`、MyGo-UI `v0.3.1` 和 MyGo-Network `v0.4.0`，版本未变。升级至 MyGo-MediaCore `v0.5.1`，共用网页会话和播放中继。

## 0.4.0 · 2026-12-27

- 桌面、手机与折叠屏返回时恢复实际入口、版本、筛选、页码与阅读位置。从历史直接播放后，一次返回即可回到该条记录。
- 新增按站点启用的[在线浏览](webmedia.md)、保存在本机的在线收藏、支持的片源播放及独立资源复核流程。确认下载后保留结果页，可从提示条直达队列中的新任务。站点实际访问与播放受授权和站点能力限制。
- 来源页按用途与站点整理待处理事项。通过验证后按原批次及字段选择补查受影响的作品。修正 FC2 检索路由与缺失字段补查。
- Android 首次显示和回到前台时主动恢复配对目录。播放选源采用有限并发，切换兼容来源和断线恢复时保留用户指定的播放位置。
- 已检查 Go `1.27.5`、MyGo `v1.0.0-beta.17` 和 MyGo-UI `v0.3.1`，版本不变。MyGo-MediaCore 升级至 `v0.5.0`，MyGo-Network 升级至 `v0.4.0`。

## 0.3.5 · 2026-12-27

- 修复关闭设置后 Windows 最大化按钮的贴靠布局有时无法显示的问题。
- 更新 MyGo-UI 至 `v0.3.1`。核对 Go `1.27.5`、MyGo `v1.0.0-beta.17`、MyGo-Helper `v0.1.2`、MyGo-Network `v0.3.2`、MyGo-MediaCore `v0.4.0`。

## 0.3.4 · 2026-12-27

- 可按具体选项搜索播放、下载和隐私设置。点击面板外侧会保留当前页。打开设置后，快捷键仅作用于当前面板。
- 配对时区分连接设备与完成引导。调整媒体浏览、同步、任务审阅、播放控件和移动导航，优先显示当前操作。有下载任务时先显示队列，收起表单后仍在内存中保留草稿。
- 为后续在线内容检索、播放源解析和磁力链接检索预留独立接口。当前未接入在线来源，下载仍由用户发起。
- 更新 MyGo-MediaCore 至 `v0.4.0`、MyGo-UI 至 `v0.3.0`、MyGo-Network 至 `v0.3.2`。核对 Go `1.27.5`、MyGo `v1.0.0-beta.17` 和 MyGo-Helper `v0.1.2`。

## 0.3.3 · 2026-12-26

- 配对后保留已经验证的手填地址，包括 `.local` 名称。旧配对的迟到公告无法覆盖新地址。关闭远程访问时撤回公告，保留独立的本地选择。
- 自动探测优先尝试可用 IP，减少备用域名查询。地址列表满时兼顾不同网络。桌面窗口隐藏后暂停不必要的内置网络命令行轮询，保留被动监听能力。
- 对端最后一个地址撤回后，离线同步请求仍可重试或取消。跳过无变化的网络时延和偏好设置写入。
- MyGo-MediaCore 升至 `v0.3.2`，MyGo-Network 升至 `v0.3.1`，MyGo 升至 `v1.0.0-beta.17`。已核对 Go `1.27.5`、MyGo-UI `v0.2.0`、MyGo-Helper `v0.1.2`，版本未变。

## 0.3.2 · 2026-12-26

- 减少后台 DNS 查询和网络活动。设备概览隐藏时停止枚举网卡，自动保存的 `.local` 名称仅使用有效的局域网服务记录，常规检查优先尝试近期验证成功的 IP。仍支持手动输入的名称。
- 从发现列表配对时，先预览所选设备和证书，再提交配对码。修复配对写入期间反向请求可能误删新配对的问题。更换监听器或设备身份时，旧邀请立即失效。
- 多个网络使用相同地址时，连接保留所选网络。远端路由稍后就绪时只补刷相关设备。目录和子路径同时变更时，仍须经过独立的静默间隔才会触发扫描。
- MyGo-MediaCore 升至 `v0.3.1`、MyGo-Network 升至 `v0.3.0`、MyGo-UI 升至 `v0.2.0`、MyGo-Helper 升至 `v0.1.2`。已核对 Go `1.27.5` 与 MyGo `v1.0.0-beta.16`，版本未变。

## 0.3.1 · 2026-12-25

Android 统一发行包采用 16 KB 页对齐，内置 `libeasytier_ffi.so`（`EasyTier v2.7.2`）与 `libaria2c.so`，加入内置 EasyTier 的 Material 3 管理界面及后台挂起策略 `BackgroundSuspend`。节点网络改用可持久保存的系统动态 TCP 端口、共享 `_mygo._tcp.local.` 局域网 mDNS 和三通道 `NodeID` 设备发现（`MyGo-MediaCore v0.2.2`、`MyGo-Network v0.2.1`、`MyGo-UI v0.1.3`）。无需数据库架构迁移。

- **Android 统一发行包与内置 `libeasytier_ffi.so`（`EasyTier v2.7.2`）**：彻底移除 `packaging/android/{build.sh,verify.py,test_verify.py,sources.sh}`、`.github/workflows/{ci,release}.yml` 与文档中的旧版 `-store` 渠道拆分。Android 统一发布单一 16 KB 页对齐 ARM64 APK / AAB，同时内置 `libmygoapp.so`、`libaria2c.so`（`aria2 1.37.0`）与 `libeasytier_ffi.so`（`EasyTier v2.7.2`），由 `verify.py` 逐字节校验、检查全部三个原生库的 16 KB ELF `PT_LOAD` 对齐与合并后 `AndroidManifest.xml`（`MyGoIdentityProvider` + `<queries>`），并通过 `zipalign` 与 `apksigner` 验签，同步产出包含 `aria2` 与 EasyTier `v2.7.2` 源码及许可证的 `-sources.tar`。
- **Android 内置 EasyTier 与后台挂起**。Material 3 卡片新增网络配置的创建、编辑、删除、启用开关和**保留已有密钥**选项，可查看引擎就绪状态、虚拟 IP、域名、节点数及助手接管状态。Android 可见性事件接入 `Node.SetForeground`，使空闲客户端能够暂停网络观测、内置 EasyTier 与 mDNS，并释放助手绑定。
- **零固定端口占用与三通道统一 `NodeID` 发现**：采用 `MyGo-MediaCore v0.2.2` 与 `MyGo-Network v0.2.1` 的持久化系统动态 TCP 端口（默认 `0.0.0.0:0`，首次绑定后持久化写入 `node.json` 并自动迁移旧版 `:42891` 默认配置）与共享 `_mygo._tcp.local.` mDNS（`224.0.0.251:5353`，淘汰私有 `42890/udp`），通过按需 `Node.RefreshDiscovery` 统一覆盖通道 1（`EasyTier MyGo`）、通道 2（内置 EasyTier）与通道 3（局域网 mDNS）。桌面端与 Android 端均在每个 `EasyTier MyGo` 共享网络与内置 EasyTier 网络下方直接展示发现的设备（名称、`4×4` `NodeID`、**复制 ID**、**连接**），并将 `MyGo-UI` 升级至 `v0.1.3`（修复窄面板设置行文字竖排折行问题）。同步更新四语种 ARB 目录（每语种 `1,641` 条）及 `design/Mobile.html`。

已将 `MyGo-MediaCore` 升级至 `v0.2.2`、`MyGo-Network` 升级至 `v0.2.1`、`MyGo-UI` 升级至 `v0.1.3`。已核对 Go `1.27.5` 与 MyGo `v1.0.0-beta.16`，版本未变。

## 0.3.0 · 2026-12-25

引入统一的 MyGo 三通道组网体验（`EasyTier MyGo` 组网助手、桌面端按需下载核心的独立 `--no-tun` 内置 EasyTier 网络，以及始终共存的直连 / 局域网发现）、支持 Android 同系应用实时共识热更新的统一 `4×4` MyGo `NodeID`，以及 Android 双渠道合并清单自动校验（`MyGo-MediaCore v0.2.1`、`MyGo-Network v0.1.4`；零破坏增量迁移 `media.db` v22）。

- **统一 `4×4` MyGo `NodeID` 与 Android 实时共识热更新**：在 `cmd/momo/main.go` 启动流程与 `mobile_sync.go` 切回前台逻辑中接入 `androidhost.RegisterNetworkBridge`，使 Android 端启用 `MyGoIdentityProvider`（`${applicationId}.mygo.netid`）、`BridgeService` `Os.socketpair` 文件描述符与 `ConnectivityManager` 链路快照，在同系应用共识收敛后无需重启即可实时更新界面展示的 `4×4` `NodeID`（`e4a9 1c08 7b3d 2f10`）与节点状态。以 `AppID: "com.yuanzhe.momomygo"`、`AppName: "Momo MyGo"`、`ServiceName: "momo"` 及默认开启 `UseAppAssistant: true` 启动 `Node.StartNetwork`；在桌面端与 Android **设备** / **配对** / 设备卡片、`--headless` 启动输出及 `/api/v1/{status,network/status}` 中醒目展示 `4×4` `NodeID`（支持一键复制），同时 100% 完整保留既有 SQLite `identity.NodeID` 主键与 Ed25519 TLS 1.3 `CertSHA256` 证书钉扎，并在连线时自动补全已配对节点的 `4×4` `NodeID`（`media.db` 迁移 v22 同时自动清理历史残留的 Fusion 哨兵、Fake-IP、链路本地 IP 与裸 DNS 后缀缓存）。
- **桌面端与 Android Material 3 三通道组网界面**：新增**通过 EasyTier MyGo 组网助手接入**卡片（总开关、`已连接 · X 个共享网络` / `未检测到` / `已关闭` 状态徽章、与 Clash 等第三方 VPN 共存时的**非 VPN 共存模式**徽章，以及共享 EasyTier 与 Tailscale 网络列表）、**内置 EasyTier 网络**卡片（桌面端独立 `--no-tun` 网络添加 / 编辑 / 加入 / 移除、仅写入安全密钥、`easytier-core` `v2.7.2` 按需下载状态，以及由 `arbitrator` 自动触发的**已由 EasyTier MyGo 接管**徽章；Android 端展示清晰零重复覆盖网络引导）以及**直连地址与局域网发现**（与通道 1 始终共存，确保未安装 EasyTier MyGo 的独立 Tailscale / EasyTier 对端依然接收干净的 `LAN`、`.local`、`*.ts.net`、`*.et.net` 与虚拟 IP 端点；桌面与 Android 端均展示逐条路由状态与延迟，并支持 `4×4` `NodeID` 与 `http(s)://` URL 配对）。四语种 ARB 目录新增 55 条文案（每语种 `1,639` 条），并同步更新 `design/{Nodes,NodesPair,Mobile}.html`。
- **Android 双渠道合并清单校验**：扩展 `packaging/android/verify.py`、`test_verify.py` 与 `build.sh`，在 **Full** 与 **Store** 两个渠道构建产物上均通过 `aapt2 dump xmltree` 严格校验 `MyGo-MediaCore/androidhost` 的 `MyGoIdentityProvider`（`com.yuanzhe.momomygo.mygo.netid`、`exported=true`）与 `<queries>`（`com.yuanzhe.easytiermygo`、`MAIN`/`LAUNCHER`、`IDENTITY_PROVIDER`、`MYGO_NETBRIDGE`）正确合并。

已将 `MyGo-MediaCore` 升级至 `v0.2.1`，并引入直接依赖 `MyGo-Network v0.1.4`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.16` 与 `MyGo-UI v0.1.2`，版本未变。

## 0.2.10 · 2026-12-25

彻底修复桌面端与跨设备播放进度保存及续播定位（涵盖未开启双向媒体库同步的纯串流 `Stream` 设备），并移除多余的个人数据开关，使个人资料与播放进度始终默认自动同步与纳入备份（`MyGo-MediaCore v0.1.12`、`MyGo-UI v0.1.2`；无需数据库架构迁移）。

- **桌面端就绪后续播定位与可靠进度保存**：不再于原生播放引擎达到 `vp.Ready()` 前调用 `vp.Seek`（避免 Windows Media Foundation 在元数据未就绪时静默丢弃跳转却乐观返回目标时间），起播期间使用 `SetVolume(0)`（而非会触发 `reduceMotion` 暂停锁的 `SetMuted(true)`）静音等待就绪后跳转并在回弹至 `00:00` 时自动重试。新增桌面端每 20 秒定期自动保存播放进度（配合 60 秒对端推送节流），将切页、停靠收起、关闭窗口与退出钩子统一改为同步落盘（`savePlayerProgressSync`），在桌面端暂停 / 拖动 / 退出及收藏、自定义清单与观看历史变更（以及 Android 拖动进度）后立即异步推送对端，并在桌面端启动时自动执行一次异步 `SyncCycle`。
- **纯串流与双向同步模式全自动跨机进度同步**：更新 `MyGo-MediaCore`，使显式 `UpdateEditionProgress` 调用始终强制写入 `userdata_oplog`（即便间隔短于 `15s` / `30s`），为 `PushUserdataToPeer` 与 `SyncUserdataFromPeer` 补齐 `第一梯队 > 第二梯队 > 第三梯队` 多地址故障切换，入站 `/peer/v1/userdata/push` 写入更新后即时触发 `Node.notify()`，在 `GetWorkDetail` 与 `OpenPlaybackSession` 调用 `ResolveEditionProgress` 前自动执行有界按需拉取并从单段文件回填缺失的 `Edition.DurationMs`，`ModeDirectPlay` 正确转发 HTTP `HEAD` 字节范围探测并提供确定性容器 MIME 兜底，同时支持观看历史删除墓碑在授权节点间同步。
- **始终同步个人数据与精简快照开关**：移除**同步 → 本机快照**与 `design/Sync.html` 中的**「包含个人数据」**开关（`sync-snap-ud`），使本地快照导出与恢复始终无条件包含收藏、评分、自定义清单、观看历史与播放进度。明确**同步**页仅串流设备行的自动同步个人数据说明，存在已配对设备时头部展示**「仅串流」**状态并启用顶部**立即同步**按钮，移除 Android 个人数据徽章的条件开关判断，并避免 `paneHeader` 较短标题在长副标题旁被挤压成 `"…"`。同步更新四语言 ARB 目录（每语种 `1,584` 条）并补充双节点纯串流续播回归测试。

已将 `MyGo-UI` 升级至 `v0.1.2`，`MyGo-MediaCore` 升级至 `v0.1.12`。已核对 Go `1.27.5` 与 MyGo `v1.0.0-beta.16`，版本未变。

## 0.2.9 · 2026-12-24

新增设备移除分级保护与 `Sync → Stream` 降级确认、全页面按钮忙碌态与结果反馈、同步错误与任务中心告警的自愈与手动清除、双端对称解绑和重配对会话重置，并修复远程播放断流恢复、本地与跨机续播定位、记住音量起播生效以及顶栏窗口按钮挤压裁切问题（`MyGo-MediaCore v0.1.10`；无需数据库架构迁移）。

- **设备移除分级保护与降级确认**：取消桌面端**设备**页单击直删，改为分级确认弹窗（`removePeerModalOverlay`）。仅串流设备与手机展示简洁确认；存在活跃双向同步（`Sync`）媒体库或传输中的电脑节点会逐一列出受影响媒体库，提供非破坏性的**「仅停止双向同步（保留设备连接）」**一键降级按钮（`Node.DowngradePeerAllSyncToStream`），并要求勾选显式确认框后才解锁彻底移除。将同步库切回仅串流时弹出轻量确认框（`downgradeConfirmModalOverlay`）；Android 端**设备**页改为展开内联二次确认栏（提示将清理的离线缓存数）。双方磁盘上的本地媒体文件均始终完整保留。同时优化桌面端编辑对端地址时的卡片加宽排版，并在本机尚无本地媒体库时展示引导提示与添加入口。
- **全页面按钮交互反馈与错误本地化**：为桌面端与 Android 控件统一加入忙碌态加载指示、防连击禁用与带语义色调的可关闭通知横幅（成功 / 提示 / 警告 / 错误），并在 `uiErr` 中完整本地化 `peer` / `peersync` 常见错误。**设备 → 立即同步**现执行覆盖目录、双向同步库与个人资料的完整同步（`Node.SyncAllNow`）并反馈在线 / 离线统计；**测试连接 / 重新连接**（桌面与 Android）、**允许连接**开关、本机 / 对端地址刷新与保存、设备改名、配对**连接 / 新配对码**、**同步 → 立即同步**（无变更时反馈「已是最新（刚刚检查）」）、同步请求卡片、保护恢复、**带校验的限速保存**（拒绝非法非数字输入而不再静默重置为不限速）、恢复区清理与快照导入导出均具备明确操作反馈。
- **根治卡死的同步错误与任务中心告警**：同步页 `SyncStateError` 行新增内联**重试**与**清除错误**（`ClearSyncPeerLibraryError`）按钮，孤立本地保护卡片新增**关闭警告**（`DismissOrphanedLibraryGuard`），后台同步恢复后自动清除顶部过期错误横幅；**任务中心**新增单条**清除**（`DismissTask`）与顶部**清除全部提示**（`ClearAttentionTasks`）。底层同步引擎会在拉取周期与待审核处理时自动清理已解除的路径冲突 `sync_deferred_ops`、在恢复 / 解绑 / 移除设备时自动消解陈旧同步任务、从 `sync_library_guards` 裁剪已删设备，并对仅镜像对端状态的远端 `paused_warning` 在重连后自动对账恢复（本机磁盘保护仍严守绝不自动恢复原则）。
- **双端对称解绑与重配对会话重置**：`RevokePeer` 现通过固定指纹双向 TLS 通知在线对端（`POST /peer/v1/unpair`）实现双方同时解绑；曾离线的对端后续在证书钉扎连接上收到 `HTTP 403 {"error":"peer_revoked"}` 时自动清理失效配对并温和提示。将 `Sync` 降级回 `Stream` 会向对端推送 `GuardActionUnlinked` 实现双向对称收敛，离线对端重连拉取 `GET /peer/v1/sync/libraries` 时同样自动收敛。重新配对时双端均执行 `ResetPeerSessionOnPair`，保留第一梯队本机手动覆盖地址并重置残留同步绑定与游标回到干净的 `Stream` 状态。四语言 ARB 目录新增 71 条文案（每语种 `1,585` 条），并同步更新 `design/{Nodes,Sync,Tasks,Player}.html`。
- **远程播放断流自愈、精准恢复进度、音量起播即刻生效与顶栏防挤压修复**：回环远端串流代理现支持动态刷新对端最新端点、跨 `第一梯队 > 第二梯队 > 第三梯队` 多地址自动故障切换、通过单次读取空闲看门狗及时中断半开死连接，并支持 `?startMs=` 实时转码 `-ss` 快速起始定位；桌面与 Android 播放器在单远端源临时断流时支持原地自动重连与显式**重试**按钮，并在 ExoPlayer 落入 `STATE_IDLE` 时自动重新 `prepare()`。桌面播放器新增异步引擎就绪守卫式初始续播定位（杜绝未就绪前丢弃 `Seek` 及被 `00:00` 误覆盖进度），`Node.ResolveEditionProgress` 支持在未开启双向 `Sync` 的跨设备随机 `EditionID` 间按 `identity.SameTimeline` 自动匹配同步进度；桌面端音量与静音状态持久化写入 `gui.json` 并在每次起播时即刻应用（Android 开启记住音量 / 亮度开关时同步捕获当前值）；重构桌面 `paneHeader`、独立 / 全屏播放顶栏与 `topBar` 弹性收缩优先级，确保窄窗口或无番号长标题下右侧窗口控制按钮（`—`、`□`、`×`）永不被挤出裁切。

`MyGo-MediaCore` 升级至 `v0.1.10`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.16` 与 `MyGo-UI v0.1.1`，版本未变。

## 0.2.8 · 2026-12-24

全面升级节点地址识别、无效代理 TUN 过滤、mDNS/Tailscale/EasyTier 域名自动识别以及手动与自动三层优先同步（`MyGo-MediaCore v0.1.7`；`media.db` 增量迁移 v21）。

本机网卡采集现会直接剔除代理 TUN 网卡（`Meta`、`Mihomo`、`Clash`、`sing-box`、`Surge` 及 `/30`–`/32` 点对点代理子网）、RFC 2544 Fake-IP 网段（`198.18.0.0/15`）、组网内置 DNS 地址（`100.100.100.100` / `100.100.100.101`）与容器/虚拟机隔离网桥（`docker0`、`br-<hex>`、`veth*`、`WSL`、`Default Switch`、`VMnet*`、`bridge100`、`vmenet*`），同时保留物理局域网与有效组网网段（含 macOS `utun` 上的 Tailscale 与 EasyTier 网段）。节点现可自动识别经本机核验的 mDNS（`<hostname>.local`）、Tailscale MagicDNS（经本机 `100.100.100.100:53` PTR 及 CLI 兜底获取 `*.ts.net`）与 EasyTier MagicDNS（经本机 `100.100.100.101:53` PTR、`easytier-cli` 兜底及接收端本地 PTR 补全获取 `*.et.net` / 自定义后缀），并在双向 TLS 拨号器中内置 Fake-IP 穿透解析，确保本地代理返回 `198.18.0.0/15` 时 `.ts.net` 与 `.et.net` 仍可直接连通。

在 `media.db` 第 21 步迁移中分离手动与自动地址（升级时自动清理旧库中的 Fake-IP 与保留段，并将历史手填域名无损保留为本机手动覆盖），实现三层严格优先级且全层互为故障切换：**第一梯队**为访问方本机手动地址（`manual_addresses_json`）、**第二梯队**为对端设备自己对外分享的手动地址（`node.json` `PeerAdvertiseAddrs`，修改后通过 `POST /peer/v1/device/endpoints` 立即主动推送给在线已配对设备）、**第三梯队**为自动识别同步地址（`remote_endpoints_json`）。配对二维码 URI 严格限长 `<= 340` 字节，同时通过 `/pair`、`/ping`、`/catalog/manifest` 与 `/device/endpoints` 完整同步结构化端点、整表刷新淘汰失效旧 IP，并直接剔除本机 IP 碰撞与证书冲突的自动地址。

升级桌面端与 Android 端**设备**页：本机卡片新增内联**本机地址**面板（展示已过滤自动识别地址、刷新按钮及可编辑的本机对外分享手动地址），已连接设备卡片展示网络/层级徽章，展开**地址**改为只读**对方分享与自动识别地址**（含状态与实测延迟）+ 独立**本机访问它的手动地址**双区面板。四语言 ARB 目录新增 21 条文案（每语种 `1,514` 条），并同步更新 `design/Nodes.html`。

已将 MyGo 从 `v1.0.0-beta.15` 升级至 `v1.0.0-beta.16`，`MyGo-MediaCore` 升级至 `v0.1.7`。已核对 Go `1.27.5` 与 `MyGo-UI v0.1.1`，版本未变。

## 0.2.7 · 2026-12-24

新增桌面端一键托管安装 FFmpeg、跨平台智能路径发现、应用内缺失 FFmpeg 指引以及完整的脱敏诊断导出（`MyGo-MediaCore v0.1.6`；无需数据库迁移）。

桌面端 **AV1 优化**页现会在打开时自动检测 FFmpeg 与可用编码器。当本机未安装 FFmpeg 时，界面会清晰提示**未安装 FFmpeg**（不再误导性地将 5 个编码器全部标为不可用），并提供**一键安装 FFmpeg**（按平台下载经 SHA-256 与 PE/ELF/Mach-O 校验的固定 GPL-3.0 FFmpeg `9.1` 二进制至私有 `<dataDir>/bin`——Windows/Linux 来自 `BtbN/FFmpeg-Builds`，macOS 来自 Martin Riedl，带实时下载进度条与取消按钮）、**选择 FFmpeg 路径…**（支持绿色便携版与自定义路径并保存在 `node.json` 的 `ffmpegPath` 中，可一键恢复自动检测）、按平台一键复制安装命令以及官网下载入口。FFmpeg 就绪后，界面展示当前来源标签（**应用托管 / 自定义路径 / 系统已安装**）、支持随时移除应用托管版本（绝不影响系统安装），并提供默认折叠的**查看检测详情**以展示脱敏的 FFmpeg 版本与各编码器不可用原因。

在 `optimizer`、`streaming`、`peer` 与 `probe` 中统一接入 `MyGo-MediaCore/ffmpegbin` 路径发现：按优先级检查自定义路径、`<dataDir>/bin`、随包目录、进程 `PATH`、Windows 最新 `HKCU`/`HKLM` 注册表 `Path` 与 WinGet/Scoop/Chocolatey 目录（手动安装后无需重启应用，点击**重新检测**即可识别），以及 macOS/Linux 的 Homebrew 与常见包管理器目录，同时在 Windows 下全面隐藏子进程控制台窗口。

完善**设置 → 更新与诊断**及 `momo-diagnostics.json`（`GET /api/v1/diagnostics`）导出内容，补充严格路径脱敏的 FFmpeg/FFprobe 检测状态、来源、版本、VMAF/SSIM 支持、AV1 编码器探测结果与逐项失败原因、近期任务及近期优化任务摘要。四语言 ARB 目录新增 24 条文案（`en`、`zh-Hans`、`zh-Hant`、`ja`，每语种 1,493 条），并同步更新 `design/Optimizer.html`。

`MyGo-MediaCore` 升级至 `v0.1.6`。已核对 Go `1.27.5`、MyGo `v1.0.0-beta.15` 与 `MyGo-UI v0.1.1`，版本未变。

## 0.2.6 · 2026-12-23

简化已配对设备的默认权限以降低日常使用门槛（`media.db` 纯增量迁移 v20）。两台设备配对后，自动为所有常规本地媒体库（排除内部 `<dataDir>/cache/offline` 离线缓存）开启串流（`Stream`）、配对设备委托下载、双向个人资料同步以及桌面 AV1 算力协助，直至移除该设备。移除桌面端**设备**、**同步**与移动端**设备**中的媒体库 `关闭` 模式以及多余的**同步个人资料**、**允许下载**与**AV1 协助**开关；电脑端清爽切换 **`串流 | 同步`**，配对后的手机无需按库开关即可自动串流与下载。

修复发起同步首次失败后卡住且缺少重试的问题。发出的同步请求若投递失败，会在**同步**与**设备**页同时显示清晰的错误状态及**重试** / **取消请求**按钮（等待对方选择的请求同样提供**重新发送** / **取消请求**），并在对端重连或后续同步周期自动重试，同时在 `peer.SyncClient` 中支持全部已保存地址的多地址故障切换。

修复 Windows 平台 NVIDIA（`av1_nvenc`）与 AMD（`av1_amf`）AV1 编码器识别及编码参数：合成探测画面由 `64x64` 升级为 `256x256`，硬件 8-bit 回退统一使用 `nv12`，补全显式 `-rc vbr -cq`（`av1_nvenc`）与 `-rc cqp -qp_i -qp_p`（`av1_amf`）码率控制参数，改为并发探测并将节点探测超时放宽至 20 秒，隐藏 Windows FFmpeg 子进程控制台窗口，并保留脱敏后的双位深失败原因（已通过模拟 FFmpeg 单元测试验证；实体 NVIDIA/AMD 显卡硬件尚待实机验证）。

本地更新快照（`upgrade-backup-*`）现会在创建快照及正常启动时自动清理更早的旧快照，最多保留最近 **7** 份（`updater.DefaultMaxBackups`），并在**设置 → 更新**中展示自动保留提示。

已将 MyGo 从 `v1.0.0-beta.14` 升级至 `v1.0.0-beta.15`，`MyGo-MediaCore` 升级至 `v0.1.5`。已核对 Go `1.27.5` 与 `MyGo-UI v0.1.1`，版本未变。

## 0.2.5 · 2026-12-20

节点双向同步现已在桌面端全界面展示收发双向实时传输进度，并修复了两处断点续传问题。接收端与发送端电脑都会在**同步**页展示顶部**正在传输**进度横幅与设备行内联进度条（包含接收 / 发送方向、剩余文件数、字节进度、实时速率、断点续传标记、受隐私模糊保护的文件名，以及接收方向的**停止**按钮），在首次同步开始传输后自动收起策略弹窗，并同步联动**首页**、导航栏、**任务中心**与系统托盘。断点续传现会在快速指纹优先扫描文件的首个分块即回写发送端校验过的 SHA-256 至 `.meta`、妥善处理 `HTTP 416` 范围重置，并在拉取文件前持久化 `initial_dedup_done`，确保中断后无需重下也不会退回或锁死。

无同步作品的移动设备默认不在目录设备筛选栏（**媒体库、收藏、历史**、移动端筛选标签及桌面侧边栏设备快捷入口）中显示，仅在其拥有同步作品或处于当前选中状态时展示，而在**设备**与**同步**页面始终保持可见。同步补充四语言文案以及界面与双节点回归测试。MyGo-MediaCore 升级至 v0.1.4。已核对 Go 1.27.5、MyGo v1.0.0-beta.14 与 MyGo-UI v0.1.1，版本未变。无需迁移数据库。

## 0.2.4 · 2026-12-20

电脑之间的同步现在先建立持久化请求。发起方提供源媒体库，接收方收到应用内和桌面通知后，从本机选择目标媒体库并明确接受或拒绝。同名只会作为建议显示。接受后，双方绑定实际选择的媒体库并写入同步权限，若双方已有文件则继续进入首次同步预览。新增 `media.db` v19 请求记录、接收方媒体库选择器、请求卡片、导航计数、桌面通知、本地 API、对等 mTLS 接口、四语言文案及回归测试。MyGo-MediaCore 升级至 v0.1.3。已核对 Go 1.27.5、MyGo v1.0.0-beta.14 与 MyGo-UI v0.1.1，版本未变。

## 0.2.3 · 2026-12-20

Android 和桌面端的内置播放器在视频可见且正在播放时保持屏幕常亮。暂停、播完、播放出错或隐藏播放器后，恢复系统的自动息屏行为。已核对 Go 1.27.5、MyGo v1.0.0-beta.14、MyGo-UI v0.1.1 和 MyGo-MediaCore v0.1.2，版本均未变。

## 0.2.2 · 2026-12-20

Android 启动和回到前台时主动重连已配对的电脑。可在海报上滑动浏览、横滑设备筛选栏、在媒体库顶部下拉刷新。新增卡片与列表切换、共享媒体库选择，支持将搜索与可播放、编码、厂商、人物、系列和标签组合筛选。

桌面和 Android 都可选择三档卡片大小，按名称、年份或更新时间升序或降序排列，也可随机排序并在翻页时保持顺序。请同时更新共享媒体库的电脑，以使用远端元数据排序和筛选。

在播放画面左右滑动预览进度，松手跳转。在“设置 → 播放手势”中可开启上下滑动，左侧调亮度，右侧调播放器音量。两项记忆默认关闭，系统设置保持不变。

MyGo-MediaCore 升级至 v0.1.2。已核对 MyGo-UI v0.1.1、Go 1.27.5 和 MyGo v1.0.0-beta.14，版本未变。无需迁移数据库。

## 0.2.1 · 2026-12-20

从桌面侧栏、折叠栏、顶部导航或命令面板打开[下载中心](downloads.md)，Android 可直接从手机底栏或平板侧栏进入。在队列上方新建下载，按状态筛选任务。刷新失败时显示错误并隐藏已过期的操作。普通任务仍单独提供批量操作。

下载设置并入统一设置。查看设置再返回，正在编辑的链接和目标库仍会保留。锁定应用时清除草稿。桌面限宽页面在导航之外的可用区域居中。

MyGo-UI 和 MyGo-MediaCore 均升级至 v0.1.1。既有队列、媒体库授权、凭据和数据格式保持不变。已核对 Go 1.27.5 和 MyGo v1.0.0-beta.14，版本未变。

## 0.2.0 · 2026-12-19

新增[下载中心](downloads.md)、按设备及媒体库授权、加密离线投递和 Android full/store 分渠道打包。迁移和缓存清理保留原有标识与文件。旧版共享设置会保留独立下载授权。

Android full 渠道包含独立的 aria2 可执行文件，另附对应源码包。store 渠道不包含该可执行文件。两个渠道都支持 HTTP 直链和委派下载。升级时请选择与当前安装匹配的渠道。

已核对 Go 1.27.5 和 MyGo v1.0.0-beta.14，版本未变。应用现从模块缓存使用 MyGo-MediaCore 和 MyGo-UI v0.1.0。

## 0.1.13 · 2026-12-19

2026-12-19 发布 `v0.1.13` — 修复 macOS 浮动主窗格上下缝隙不对称问题，并为桌面端「收藏」与「观看历史」补齐媒体库同款网格、列表与多维度过滤器（`internal/version` 与 `mygo.json` 升级至 `0.1.13`；零数据库架构迁移）：
- **浮动窗格上下右对称外边距与页眉居中：** 移除 `internal/gui/{titlebar,shell,setup}.go` 中在 macOS 下将浮动窗格顶部外边距压缩至 `0–2 pt`（导致与右/底 `8 pt` 不对称）的 `paneTop` 及页眉纵向偏移 `paneHeadMetrics`。主浮动窗格与首次引导窗格现均保持上、右、下对称的 `paneMargin`（`8 pt`）外边距，并在 `paneHeaderH`（`48 pt`）内垂直居中 `pane-head`，与 `design/momo.css` 对齐；`sb-top` 与 `topbar` 保持与 macOS 交通灯中心线对齐。更新 `TestMacOSTitleBarButtonAlignment` 在 `macOS-26-27` 与 `macOS-15` 上逐像素断言上/右/下外边距对称，并在 macOS 27.2.1（`darwin/arm64`）窗口中验证通过。
- **收藏与观看历史网格、列表与媒体库同款过滤器：** 新增 `Store.FilterMediaIDs`、`Store.QueryGlobalCatalogByIDs`、`Store.ListAllFavorites`、`Store.ListAllWatchHistory`、`Store.ListEditionProgressByIDs` 以及 `Node.HydrateCatalogSummaries`、`Node.QueryFavoritesPage`、`Node.QueryHistoryPage`（同时消除原有收藏 48 条截断和观看历史仅关联前 8 条进度的问题）。为桌面端**收藏**（默认网格，可切换媒体库同款列表表格）和**观看历史**（默认列表，可切换按日期分组的海报网格）统一加入页眉**网格 / 列表**切换、顶部固定搜索 + `全部 / 本地 / 远端` + 已配对设备 + `可播放` + `AV1` 工具栏、独立可搜索维度筛选栏（**媒体库**、**厂商**、**人物**、**系列**、多选**标签**与**清除筛选**）、齐平响应式 CSS 海报网格与分页，同时保留自定义清单快捷芯片、星级评分、日期分组、已观看徽章及继续播放/重新观看/移除操作。同步更新 `design/{Favorites,History}.html` 与镜像文档 `doc/{en-us,zh-cn}/{interface,functions/INDEX,version-history}.md`，并新增 `TestQueryFavoritesAndHistoryFilteringAndPagination` 与 `TestFavoritesAndHistoryGridListFiltersAndPaneSymmetry`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-19 检查，版本不变。

## 0.1.12 · 2026-12-18

2026-12-18 发布 `v0.1.12` — 新增媒体库与多维度筛选栏、跨媒体库移动影片/版本/文件、海报网格流式左右对齐，以及多设备间双向设备名称即时同步（`internal/version` 与 `mygo.json` 升级至 `0.1.12`；零数据库架构迁移）：
- **媒体库与多维度筛选：** 在桌面端**媒体库**页新增第二行本地筛选栏（`lib-filters`），提供可搜索的 `ui.PopoverBase` 下拉选择器，支持按**媒体库**（全部或单个本地媒体库）、**厂商**、**人物**、**系列**及多选**标签**组合过滤，并附带**清除筛选**按钮（查看`远端`或指定远端设备时自动隐藏）。为 `WorkFilter` 新增多标签 `TagIDs`（AND 语义），并在 `Store.QueryWorksFiltered` 中将 `LibraryIDs`、`VideoCodec`（同时匹配 `av1` 与 `av01`）、`AvailableOnly` 与 `HasFilesOnly` 合并至同一条 `media_files` `EXISTS` 子查询。更新 `SearchGlobalWorks` 使 `LibraryIDs`/`TagIDs` 查询严格留在本地，新增 `Node.ListMissingWorksPageForLibrary`，在 `GET /api/v1/catalog` 中支持重复或逗号分隔的 `tagId`，并修复纯本地 `SearchWorks` 分页总数被截断的问题，同时保持 `scope == "all"` + `AV1` 继续包含远端独占作品（含移动端）。新增 `TestMultiTagAndMissingLibraryFilter`。
- **跨媒体库移动作品、版本与文件：** 新增 `Store.MoveMediaFileToLibrary`（复用提取的 `upsertSyncFileTombstoneTx`）、`Node.MoveWorkFilesToLibrary` 与 `POST /api/v1/works/{mediaID}/move`（`{targetLibraryId, editionId?, fileIds?}`），并在存在两个及以上媒体库时于桌面端**作品详情**页新增内联**移动到媒体库**面板（支持全部文件/当前版本/仅此文件切换）及本地文件行快捷移动按钮。同卷移动使用原子无覆盖 `safefs.LinkOrMoveNoOverwrite`；跨卷移动先经 `safefs.StageCopyNoOverwrite` 复制并校验 SHA-256，单事务原子提交 `media.db`（分配新 `FileID` 与 `sync_file_id`、保留 AV1 `derived_from_sha256` 并为迁出源库写入 `sync_file_tombstone`），同步更新 `catalog.db`，最后才删除源文件。绝不覆盖目标同名文件（`skippedConflictCount`），拒绝离线根目录与处于 `sync_library_guards` 暂停保护的库（`HTTP 409`），从已确认整理库迁往仅索引库前自动回填封面至 `<dataDir>/assets/`，经导出的 `organize.FindCompanionMoves` 迁移伴随文件（源目录仍有其他视频时复制目录级 `poster.*`），经 `organize.PruneEmptyParentDirs` 清理空目录，向已确认整理目标库写入伴随文件，唤醒对端并触发目标库 `triggerAutoOrganize`。新增 `TestMoveWorkFilesToLibraryAndEditionScope`。
- **海报网格流式左右对齐：** 将桌面端**媒体库**海报网格以及**首页**的「继续观看」「最近添加」网格从固定宽度换行行改为 MyGo 原生 CSS Grid（`s.Columns(s.RepeatAutoFill(s.Fr(1).Min(...)))`）配合流式 `s.AspectRatio` 海报，使卡片行与上方工具栏及区块标题在各窗口宽度下严格左右对齐，同时不拉伸末尾未满行。新增 `TestLibraryGridFlushAlignmentAndFilters`。
- **双向设备名称同步：** 新增共享校验 `peer.ValidateDisplayName`（1–64 个字符且不含控制字符）、`requirePeer` 中经 URL 查询转义的 UTF-8 双向请求/响应头 `X-Momo-Display-Name`（配合 `Server.SetOnPeerUpdated(n.notify)`），以及 `POST /peer/v1/device/name`（`peer.AnnounceDisplayName`，旧版对端返回 `404` 时映射为 `ErrEndpointUnsupported`），使任意设备（包括无监听端口的移动端瘦客户端）改名后立即推送至所有可达对端并在同一响应中获知对端最新名称。在 `Node.SetDisplayName` 与 `Node.Open` 接入受跟踪后台通告；通过 `CatalogManifestResponse`（`FetchCatalogManifestWithName`）与 `PingPeerInfoWithName`（`ProbePeer`、`SyncPeer`、播放故障切换）双向交换名称以覆盖离线改名收敛；在 `RefreshPeerAddresses` 中检测到匹配证书指纹的 LAN 广播名称变化时调度经双向 TLS 认证的 `ProbePeer`。新增 `TestPeerDisplayNamePropagation`。
- **本地化与图标：** 新增 `icUser` 与 `icFolderInput`，四语言目录（`en`、`zh-Hans`、`zh-Hant`、`ja`）各新增 18 个键（共 1,334 条/语言），并重新生成 `locales/catalog_gen.go`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.11 · 2026-12-18

2026-12-18 发布 `v0.1.11` — 修复并发对等同步 `sync_file_id` 分裂竞态、补齐全场景自动整理与按库询问开关及「应用变更」按钮修复，并新增手机端按视频比例自动横竖屏与播放界面侵占挖孔区（`internal/version` 与 `mygo.json` 保持 `0.1.11`；增量零清空 `media.db` **v16**；因首次 Android 打包遭遇 Maven Central 临时 `HTTP 429` 未发布 Release，故在发布前刷新标签）：
- **同步文件与恢复区还原单事务原子提交：** 提取 `upsertMediaFileTx` 与 `updateMediaFileSyncMetaTx` 并新增 `Store.AddMediaFileWithSyncMeta`，使 `commitSyncedFileRecord` 与 `RestoreSyncRecovery` 先计算 `fast_hash`，再在单次 SQLite 事务内原子写入 `media_files` 与 `sync_file_id`、版本号、节点及 `sync_seq`。并发变更流读取（`ensureFileSyncSeqs`）不再观察并广播临时的 `file_id` 派生 `sync_file_id` 或零值 `sync_seq`。
- **增量同路径字节一致匹配采用可交换 `min()` 决胜：** 更新 `downloadSyncFile` 目标路径字节完全一致分支，若目标路径已存在不同 `sync_file_id` 的已索引行，沿用与首次去重相同的 `orderedPair`（`min()`）格点决胜，避免并发对端互换 `sync_file_id` 并在后续整理移动时整文件重下（本地 ID 胜出且本地 `content_hash` 缺失/陈旧时补写并递增一次 `sync_seq`）。
- **启用 `sync` 时避免覆写同步状态：** 更新 `Engine.SetPeerLibraryMode`，在将 `peer_library_permissions` 切换为 `sync` 之前先初始化 `awaiting_peer`（保留 `paused_warning`）状态行，且在已处于 `sync` 时不再重置活跃的 `sync_peer_library_state` 行。新增回归测试 `TestAddMediaFileWithSyncMetaAtomicVisibilityAndSamePathMinTieBreak`，并补充 `TestTwoNodeSyncOrganizeZeroByteMoveAndUndo` 的差值诊断输出。
- **全场景自动整理与变化前询问开关（`media.db` v16）：** 新增增量列 `libraries.organize_confirm_changes`（默认 `false` 即自动整理；支持 `PATCH /api/v1/libraries/{libraryID}`）以及按库合并去重、经 `orgOpMu` 与手动应用/撤销串行化（`Node.Close` 等待退出）的 `Node.triggerAutoOrganize` / `triggerAutoOrganizeForMedia`。媒体库首次显式应用确认（`organize_confirmed == 1`）且未开启 `OrganizeConfirmChanges` 时，在稳定监听器发现新/改文件、`ScanLibrary` 新增或更新、Fetch（含单部 Fetch）、统一导入、`EditWorkMetadata`、`ResolveReviewItem`、保存整理规则以及将 `OrganizeConfirmChanges` 从 `true → false` 切换后均自动整理；已配置 `MissingCodeFolder` 时自动归类无番号/`local` 文件，本机元数据或规则更新后允许重排已同步文件（经 `path_rev` 由对端执行 0 字节移动）。`UndoOrganizeBatch` 绝不触发自动整理。新增 `TestAutoOrganizeTriggersOnChangesAndRespectsConfirmToggle`。
- **整理页应用按钮与未保存预览修复：** 提取 `organize.ValidateTemplate` 并新增 `Node.PlanLibraryOrganizePreview`，使预览即时纳入未保存的 `UnknownYearLabel` 与 `MissingCodeFolder`。桌面端**整理**页在尚未加载预览或输入框存在未保存改动时保持 `org-apply` 可点（单次保存改动后按 `orgPreviewSig` 决定直接应用或展示预览）；进入页面、切换媒体库、启用整理模式及等待确认状态下保存规则时自动刷新预览。新增 `org-sw-confirm-changes` 开关与更清晰的 `OrganizeMissingCodePlaceholder`（四语言各新增 3 个键，共 1,316 条/语言）。
- **手机端自动横竖屏与侵占挖孔区：** 将 `androidhost.Host.SetLandscape` 替换为 `SetOrientation(mode)`（`"landscape"`、`"portrait"`、`"auto"`）并新增 `SetImmersive(enabled)`（API 30+ 使用 `LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS`，API 28–29 使用 `SHORT_EDGES`，沉浸式隐藏系统栏并在退出时恢复，同时监听 ExoPlayer `onVideoSizeChanged` 与 `pixelWidthHeightRatio`；已重新生成 `androidhost` 原生绑定）。播放时先按候选尺寸再按实时视频尺寸自动旋转，用户点击 `mpl-rot` 后锁定当前视频方向，播放期间冻结 `mobShellMode.split`，退出播放/锁屏/处理配对 URI 时恢复系统方向与状态栏，`mob-player-bleed` 铺满含挖孔在内的整块物理屏幕同时保持顶/底控制栏按钮避让挖孔。新增 `TestMobilePlayerAutoOrientationAndCutoutBleed`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.10 · 2026-12-18

2026-12-18 发布 `v0.1.10` — 整理执行实时进度条、排除恢复区文件与陈旧预览失效、恢复区手动永久删除，以及按媒体库可选的无番号归类文件夹（`internal/version` 与 `mygo.json` 升级至 `0.1.10`；增量零清空 `media.db` **v15**）：
- **整理执行实时进度与取消：** 新增 `organize.ApplyProgress` 与 `ApplyPlanWithProgress`（`ApplyPlan` 委托调用），在每个待移动项开始前与完成后上报已完成数、总数、百分比与当前文件名（basename）。更新 `Node.applyLibraryOrganizePlan` 在创建任务后立即通知订阅者，按节流周期上报进度（移动与伴随文件同步阶段封顶 `99%`，完成后 `100%`），支持暂停/继续，并将 `context.Canceled` 记为 `cancelled`。在桌面端**整理**页新增 `activeOrganizeTask`、内联 `scanBar` 进度条（含百分比、明细、跳转任务中心与取消按钮）、统一的 `orgRunning` 按钮禁用与完成提示。
- **排除恢复区文件与陈旧预览失效：** 更新 `organize.PlanLibrary` 与 `ApplyPlanWithProgress`，跳过位于内部受管目录（`.momo-recovery`、`.momo-trash`、`.momo-archive`、`.momo-staging`）、活跃 `sync_recovery` / `optimizer_recovery` 路径的条目，以及预览后已被移入恢复区、删除或标为不可用的陈旧计划项（记为 `skipped_recovery` / `skipped_removed`，不计为失败）；同时保留文件仍在磁盘但数据库行丢失时的失败回滚语义。桌面端在重复清理、设为分集、恢复区还原与缺失记录清理后自动清空陈旧 `organizePlan`，**整理**页亦隐藏归属其他媒体库的旧预览。
- **恢复区手动永久删除：** 在 `Store.ListSyncRecoveries` 中新增 `state = "active"` 筛选（匹配 `committed` 与 `needs_attention`；桌面端刷新拉取最多 500 条活跃记录）。新增 `DeleteSyncRecovery`（`DELETE /api/v1/sync/recoveries/{recoveryID}`）与作用域批量 `DeleteAllSyncRecoveries`（`POST /api/v1/sync/recoveries/delete-all`，支持可选 `libraryId` 与 `reason`），严格限定在 `<root>/.momo-recovery/` 内，跳过离线根目录（`ErrRootOffline` / HTTP `409`），将行状态置为 `deleted` 并保留 `sync_file_tombstones`。新增 `optimizer.DeleteRecovery`（`DELETE /api/v1/optimizer/recoveries/{recoveryID}`），拒绝删除 `staging`/`orig_moved`/`restored`、离线根目录、替换文件缺失、内容被篡改的 `committed` 副本及越界路径。在**同步**与**重复清理 → 恢复区**新增二次确认的**永久删除**与作用域**全部删除**按钮（同时修复已清理的 `expired` 行仍使「清理过期项」保持可点的问题），并在 **AV1 优化**恢复区新增二次确认**永久删除**按钮。
- **按媒体库可选无番号文件夹（`media.db` v15）：** 新增增量 `media.db` **v15** 迁移（`libraries.missing_code_folder`）、`NormalizeMissingCodeFolder` / `RenderMissingCodeFolder`（支持 `0000/Unknown` 等固定路径及复用 `UnknownYearLabel` 的 `{Year}/Unknown`，自动过滤路径穿越与点号开头段）、经 `organize_template_rev` 的 `LibraryPolicyPayload` 同步、`PATCH /api/v1/libraries/{libraryID}` 支持，以及**整理**页的**无番号文件夹**设置行。配置后无番号作品将移入该目录并保留原文件名（同步移动伴随文件，支持 Dry Run 预览、撤销与对端 0 字节同步）；留空则沿用原有原地跳过（`ReasonMissingCode`）守卫。四语言目录各新增 11 条本地化文案（共 1,313 条/语言）。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.9 · 2026-12-18

2026-12-18 发布 `v0.1.9` — 区分文件缺失（已删除）与媒体库离线（文件夹未挂载/断连）、新增显式缺失记录清理，并修复 CI 中移动端播放器 HUD 自动隐藏计时器数据竞争（`internal/version` 与 `mygo.json` 升级至 `0.1.9`；零数据库架构迁移）：
- **文件缺失与媒体库离线区分及清理：** 新增 `Store.ListUnavailableMediaFiles`、`WorkFilter.HasFilesOnly`、`Node.OfflineFilesSummary`、`Node.ListMissingWorksPage`、`Node.PruneMissingFiles`、`CatalogSummary.OfflineReason`、`WorkDetail.FileStatuses` 以及本地 API `GET /api/v1/libraries/offline-summary` 与 `POST /api/v1/libraries/prune-missing`。将不可用文件区分为 `missing`（在线文件夹中文件缺失）、`library_offline`（离线/未挂载文件夹，绝不清理）与 `peer_offline`（远端设备离线）。`PruneMissingFiles` 在 `libraryScanLock` 下逐根目录复查 `library_roots.available` 与实时 `safefs.CheckRootHealth`，并逐文件执行 `os.Stat`（绝不删除磁盘文件；重新出现的文件自动恢复；离线根目录跳过），删除已确认不存在的 `media_files` 记录（将清空的本地目录项标删并软删除空 `editions`，保留 `works` 元数据、字段锁与 `userdata.db`），并为同步文件写入 `sync_file_tombstone` 使对端将副本移入恢复区而非反向重下。更新桌面端**媒体库**、**作品详情**与**设置 → 媒体库**，提供区分标签、**文件缺失 (N)** 筛选、二次确认清理以及缺失来源行单条**移除**按钮。四语言目录各新增 12 条本地化文案（共 1,302 条/语言）。
- **CI 竞态检测修复（移动端播放器 HUD 计时器）：** 修复 `v0.1.8` CI 在 `ubuntu-24.04` 与 `macos-latest` 上 `scheduleMobileHUDHide` 与 `newTestApp` 同步 `a.later` 及 MyGo 响应式调度器之间的数据竞争。为每次计时增加独立的 `atomic.Bool` 取消标记与 `a.ctx.Err()` 检查，改为经 `a.laterQuiet` 派发（仅在 `hudHidden` 实际翻转时调用 `a.changed()`），并在 `TestMobilePlayerHUDTapToggleAutoHideDeviceNameAndPeerAddrs` 中以确定性 `hudHideAfter` 钩子替代 `hudHideDelay` 与 `time.Sleep`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.8 · 2026-12-18

2026-12-18 发布 `v0.1.8` — 全平台多地址节点配对与故障切换、移动端播放器控制层点击显隐与自动隐藏、移动端设备改名（`internal/version` 与 `mygo.json` 升级至 `0.1.8`；增量零清空 `media.db` **v14**）：
- **多地址节点配对、编辑与故障切换：** 新增增量 `media.db` **v14** 迁移（`paired_peers.addresses_json`）、`NodeConfig.PeerAdvertiseAddrs` 与地址规范化/解析/合并辅助（`DefaultPeerPort`、`NormalizePeerAddress`、`ParsePeerAddresses`、`MergePeerAddresses`、`PairedPeer.EffectiveAddresses`、`SetPeerAddresses`，并在 `UpsertPairedPeer`/`TouchPeerSeen` 中保留并提升 `addresses_json`）。更新 `peer.Server`（`SetAdvertiseAddrs`、`AdvertisedAddrs` 在监听 `0.0.0.0`/`::` 时按 自定义 → RFC1918 局域网 → CGNAT `100.64.0.0/10` → 公网 排序）、配对 URI（`addrs` 查询参数、`ParsePairingURIAll`）、握手地址交换、并行 TLS 1.3 配对（`PairWithPeerAddrs`）以及并行探测故障切换（`PingPeerInfo` 返回 `MatchedAddr` 并在 `ErrPeerRevoked` 时立即中止）。接入 `Node.SetPeerAdvertiseAddrs`、`Node.PairWithPeerAddrs`、`Node.SetPeerAddresses`，在 `ProbePeer`、`SyncPeer` 与 `ResolvePlaybackSourcesWithCaps` 中自动回退并提升可达地址，并新增本地 API `PUT /api/v1/peers/{nodeID}/addresses` 与 `PUT /api/v1/peers/advertise-addrs`（`POST /api/v1/peers/pair` 同步支持可选 `addresses` 字段）。更新桌面端与移动端**设备** / 配对界面，支持在二维码中配置额外广播地址、输入或展开多个/自定义地址，以及内联编辑已配对节点的地址列表。
- **移动端播放器控制层点击显隐与自动隐藏：** 将父容器 `mob-video-stage` 上的点击处理改为常驻、位于 `mob-video-stage` 之上且在 `hudHidden` 分支之外的透明兄弟层 `mob-pl-tap`，避免控制层隐藏后 Android `NativeView`（`PlayerView`）吞掉点击事件；同时在活跃播放期间新增 3 秒空闲自动隐藏计时器（点击控件自动重置，暂停或出错时保持可见）。
- **移动端设备改名与本地化：** 在移动端**设备**与**设置**页顶部新增 `mobileDeviceNameCard`（复用 `Node.SetDisplayName` / `saveDeviceName`），四语言目录各新增 8 条本地化文案（共 1,290 条/语言）。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.7 · 2026-12-18

2026-12-18 发布 `v0.1.7` — 按媒体库自定义缺少年份目录与分集编号样式、整理字幕版本（`-C`）支持、空可选占位符悬空分隔符清理、疑似分集防误删与手动设为分集（`internal/version` 与 `mygo.json` 升级至 `0.1.7`；增量零清空 `media.db` **v13**）：
- **整理模板与字幕版本优化：** 新增按媒体库 `unknown_year_label`（默认 `"Unknown Year"`）与 `part_format`（`cd` / `num` / `num2` / `part`，默认 `cd`），随 `LibraryPolicyPayload`（`organize_template_rev`）同步并在 `PATCH /api/v1/libraries/{libraryID}` 与**整理**页暴露。新增 `{Subtitle}` 占位符（未显式写入时自动保留 `-C`，与 `{Part}` 一致），将 `isSubtitleExt` 扩展至 `.sub`/`.sup`/`.idx`，自动剥离空的可选占位符（`{Edition}` 在 `Original`/`Standard`/`Default` 等普通版本时、`{Resolution}`、`{Subtitle}`、`{Part}`）连同包裹它的空括号与相邻悬空分隔符（`-`、`_`、`.`、空格），从 `{Edition}` 剥离尾部 ` (Multi-part)`，并升级**整理**页实时预览以同时展示单集与多集示例。
- **疑似分集防误删与手动设为分集：** 新增 `DupKindSuspectedParts`（`suspected_parts`，默认全部保留、`ReclaimableBytes = 0`、按自然文件名排序），保护同槽位时长差 `> max(3%, 90 s)` 的非字节一致文件，以及同目录无分集标记、具有不同 `>= 6` 位纯数字文件名且分辨率/编码/容器完全一致的组合（同时仍拆出字节完全一致的 `exact` 子组）。新增 `Store.SetMediaFilePartNumbers` 与 `Node.SetFilePartNumbers`（自动合并版本），在文件内容未变时于 `scanner` 慢路径重扫中保留手动 `part_number > 0`，在**重复清理**页新增**疑似分集** KPI/筛选与内联**设为分集**排序保存流程，并在**作品详情**页新增本地分集相邻 `↑`/`↓` 互换按钮。四语言目录各新增 17 条本地化文案（共 1,282 条/语言）。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.6 · 2026-12-18

2026-12-18 发布 `v0.1.6` — 同番号多分段合并与作品详情去重、真正全屏视频播放、可恢复重复视频清理，以及整理模式正式开启后的 NFO/封面伴随文件校验迁移与自动写回（`internal/version` 与 `mygo.json` 升级至 `0.1.6`；增量零清空 `media.db` **v12**）：
- **同番号多分段合并与作品详情去重：** 扩展 `identity` 分段解析，支持紧邻 `CD`/`DISC`/`DISK`/`PART`/`PT` 后缀、紧贴番号的括号 `(1)`/`(02)` 以及命中番号父目录下的裸数字文件名（`ParseCodeFromRelPath`）。修复 `Store.ReassignWorkIdentity`（重构至 `reassignWorkToID`），先更新 `editions` 与 `media_files` 再更新 `external_identities`，使带 `edition_id != ''` 的 Peach/Jellyfin 导入记录通过 `trg_ext_id_edition_upd` 触发器，同时迁移 `sync_file_tombstones` 与 `sync_recovery`，`UpsertWork` 遵守 `"code"` 字段锁，并按目标作品全部文件重算合并后的 `sync_group_id` 可用性。新增 `Store.CanonicalizeCodedWorks`、`Store.MergeWorks`（`Node.MergeWorks`）、`Store.ConsolidateMultiPartEditions` 与 `Store.ConsolidateAllMultiPartWorks`（在 `core.Open` 中早于 `ReconcileCatalog` 执行）。更新 `scanner` 自动修复非规范已编目 `MediaID` 与缺失的 `part_number`（重归类失败/跳过时绝不将规范番号写入非规范 ID），在拆分清空旧目录行时立即标删，并对涉及的多分段作品执行合并。新增 `CatalogSummary.PartCount`、`resolver.Candidate.{PartNumber,SizeBytes}` 与 `peer.RemoteFileSpec.PartNumber`；桌面端作品详情来源行严格按 `FileID` 合并去重（按 `#1, #2, …` 升序，单来源分段不再误标「建议」），补齐 `PartsCount` 标签、移动端 `#N · ` 前缀、播放器按最小分段起播及跨段切换进度归零，并在媒体库新增无损批量**合并**按钮。
- **真正全屏视频播放：** 升级内嵌与独立弹出桌面播放器全屏（新增 `icMinimize`，`shell-player-fs` 以 `ui.DynamicOn(a.rev.Get())` 包裹），全屏时隐藏侧边栏/窄轨/顶栏、窗格标题栏、边框与内边距，以 `#09090B` 铺底并配备自动隐藏浮动 HUD（`2500 ms`），支持 `F` / `Esc` / 双击（`ui.PointerPress`、`Clicks == 2`）切换、系统 `OnLeaveFullScreen` 回调同步，以及切页、锁屏、弹出/停靠与关闭窗口时自动退出。
- **可恢复重复视频清理：** 新增 `peersync.RecoveryReasonDuplicateCleanup` 与 `Engine.DeleteLocalFileWithReason`（复用 `<root>/.momo-recovery/sync/`、`sync_recovery` 与 `sync_file_tombstone`，默认保留 14 天；保留为 `0` 时校验后删除）。新增 `Node.ScanDuplicates`、`Node.ScanDuplicatesWithPreference`、`ApplyDuplicatePreference` 与 `Node.CleanDuplicates`：同一作品内按 `(CutProfile, PartNumber)` 分组（绝不将 `#1`/`#2` 等不同分段判为重复），仅对候选重复目录惰性扫描一次伴随字幕（`.srt`/`.ass`/`.ssa`/`.vtt`/`.sub`/`.sup`），区分为 `exact`（含跨作品字节完全一致副本，优先保留已匹配番号的作品）、`quality` 与 `different_cuts`（默认全部保留），支持内存即时切换 `subtitle`/`quality`/`size`/`keep_all` 策略预设，拒绝删除作品最后一份副本（除非其他位置存在字节完全一致的存活副本），软删除被清空的版本，且不删除伴随外挂字幕。新增桌面端**重复清理**页（`pageDuplicates`、`icCopy`，接入侧边栏、窄轨、顶栏与命令面板），提供汇总 KPI 卡片、媒体库/分类/策略筛选、左侧分组列表与右侧按番号对比面板（内嵌预览、属性标签、含最后一份保护的保留/移除切换、二次点击确认）以及可一键还原的**恢复区**标签页。
- **整理模式 NFO 与封面伴随文件迁移（校验后删除 + 自动写回）：** 新增增量 `media.db` **v12** 迁移（`libraries.organize_confirmed` 默认 `0` 与 `idx_works_cover_asset`）、`Library.SidecarsInLibrary()`、`SetLibraryOrganizeConfirmed`、`AssetNeedsLocalCache`、`ListWorkIDsByCoverAsset` 与 `Store.ResolveAssetPath`（优先读取 `<dataDir>/assets/`，缺失时回退至受根目录边界保护的伴随封面并排除 `peer-*`，供 `Node.CoverAssetPath` 与单库元数据快照导出共用）。更新 `scanner`（`hashOrCacheAsset`）在正式整理库重扫时不再将封面回写至 `<dataDir>/assets/`。仅在首次显式成功执行 `ApplyLibraryOrganizePlan`（`FailedCount == 0`）时置位 `organize_confirmed = 1`（仅切换预览不触发，切回 `index_only` 时重置为 `0`，文件监听的 `autoOrganizeHighConfidence` 受 `SidecarsInLibrary()` 门控且绝不自确认）。新增 `Node.SyncWorkSidecars` 与 `Node.SyncLibrarySidecars`，原子写入 `<stem>.nfo` 与 `<stem>-poster.<ext>`（更换扩展名时移除旧 `<stem>-poster.<otherExt>` 并调用 `watcher.RecordKnown`），对落地封面做字节大小 + SHA-256 校验，仅在所有引用作品均校验落地且不再被人物/厂牌或只读/未确认库引用时才删除 `<dataDir>/assets/` 副本；此后编辑、审核合并、Fetch 更新、导入与整理移动自动写回伴随文件。
- **本地化、文档与验证：** 四语言 ARB 新增 52 条（共 1,265 条/语言），同步更新镜像 `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,version-history}.md` 与 `functions/INDEX.md`，补充永久回归测试（`multipart_merge_test.go`、`multipart_fullscreen_test.go`、`internal/core/duplicates_test.go`、`internal/gui/duplicates_test.go`、`internal/core/sidecars_test.go`），并在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、`checkdocs`、`mygo vet`、`mygo i18n check -generated`、三平台 `CGO_ENABLED=0 go vet ./...` 与 `CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.5 · 2026-12-18

2026-12-18 发布 `v0.1.5` — 已有文件番号自动无损重识别、整理缺番号防改名守卫、手动编辑番号、本台设备改名、本机快照清理与撤权串流 CI 修复（`internal/version` 与 `mygo.json` 升级至 `0.1.5`；零数据库架构迁移）：
- **已有文件无损重识别与整理防丢番号守卫：** 新增 `Store.ReassignWorkIdentity`（事务内经 `PRAGMA defer_foreign_keys = ON` 保留原 `edition_id` 与 `file_id`，迁移/合并 `works`、`field_locks`、`work_field_revs`、关联实体、`external_identities`、`review_items`、`fetch_provenance`、`backup_copies`、`optimizer_*`，刷新 `works_fts`/`catalog.db`，并通过 `RemapUserdataIDs` 保留 `userdata.db`）以及 `code`/`num` 锁定名规范化。在 `core.Open` 中新增启动纯数据库 `Store.ReidentifyUncodedWorks`（跳过 `pending` 与已锁定 `"code"` 的作品）。修复 `scanner` 使无番号且未锁定 `"code"` 的作品不再因存在无冲突伴随 `.nfo` 或 `review_state == "reviewed"` 而跳过，在重命名文件重关联（`tryRelinkMovedFile`）后立即重识别，并通过 `identity.ParseCodeFromRelPath` 沿祖先目录向上回退；重识别时若存在剪辑/特性标记同步升级 `"Original"` 版本标签。扩展 `identity` 解析支持 Unicode 连字符（`‐`、`‑`、`‒`、`―`、`−`）、紧邻后缀（`SUBS`/`SUB`/`ENG`/`JPN`/`JP`/`HEVC`/`AVC`/`RAW`/`HQ`/`SD`/`CD1..9`/`PART1..9`/`PT1..9`）、`SKY-HD-123`（`SKYHD-123`）、`HEYZO_HD_1234` 与更长字母段 `C0930-`/`H0930-`/`H4610-`。新增 `organize.ReasonMissingCode`，当路径模板包含 `{Code}` 且作品无番号时，`PlanLibrary` 标为 `skipped_conflict` 保留原文件名，并在前端预览显示专属本地化提示。
- **手动编辑番号：** 在 `EditWorkInput` / `EditWorkMetadata` 新增 `Code`、`ClearCode` 与 `ErrInvalidCode`（HTTP `400`），经 `ParseCode` 标准化并支持未命中内置规则的自定义大写番号，勾选 `LockEdited` 时锁定 `"code"`，并无损迁移 `MediaID`。在 `workEditForm` 增加 `ed-code` 输入框（`MediaID` 变更时自动切换 `selectedWork` 并在失败时回显错误），同时在 `renderWorkDetailsCard` 补充 `番号` 行与字段锁。
- **本台设备名称可修改：** 为 `peer.Server` 与 `peer.Discovery` 增加互斥保护的 `SetDisplayName` / `DisplayName`，新增 `Store.UpdatePeerDisplayName`、`Node.SetDisplayName`（1–64 个可见字符，持久化至 `node.json`）与 `PUT /api/v1/device/name`。`ProbePeer` 改用 `PingPeerInfo`，仅经已认证的双向 TLS 1.3 刷新 `paired_peers.display_name`（不信任未认证 UDP 广播）。更新 `App.machineName()` 与 `navShape.deviceName`，并在**设置 → 通用**（可搜索）与**设备**页本机卡片提供内联改名。
- **本机快照清理：** 新增严格受限的 `updater.DeleteBackup` 与 `updater.PruneBackups`（仅限 `<dataDir>` 下单段 `upgrade-backup-*` 目录，经 `safefs.PathWithinRoot` 校验，拒绝符号链接与路径穿越）、`Node.DeleteLocalDBSnapshot` / `PruneLocalDBSnapshots`、`DELETE /api/v1/backup/snapshots/{name}`、`POST /api/v1/backup/snapshots/prune`，并在**设置 → 更新与诊断**提供二次确认的**删除**与**清理旧快照**按钮。
- **撤权串流响应头竞态修复（CI）：** 修复 `internal/streaming/streamer.go` 中 `proxyRemoteRange` 在 `cli.Do(req)` 返回 `(resp, nil)` 后未再次检查 `ctx.Err()` 的问题，避免并发撤权时仍写入 `200 OK`（`TestRevokePeerDuringHeaderWaitCancelsImmediately`）。
- **本地化、文档与验证：** 四语言 ARB 新增 15 条（共 1,213 条/语言），同步更新镜像 `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,architecture,version-history}.md`，补充永久回归测试（`TestPlanLibrarySkipsMissingCodeWhenTemplateUsesCode`、`TestReidentifyExistingFilesPreservesDataAndManualCodeEdit`、`TestSetDisplayNameAndSnapshotCleanup`、`TestCodeEditDeviceRenameOrganizeGuardAndSnapshotCleanupUI` 及扩充的 `TestParseCodeUncensoredLeakAndAttachedSuffixes`），并在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、`checkdocs`、`mygo vet`、`mygo i18n check -generated`、三平台 `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）、`internal/streaming`（`-count=5`）与 `internal/version`。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.4 · 2026-12-18

2026-12-18 发布 `v0.1.4` — 重做待审核前后并排对比与全选/全不选，新增后台自动 Fetch、速度级别、人工放行验证码与单作品 Fetch，并增强番号与类型识别（`internal/version` 与 `mygo.json` 升级至 `0.1.4`；零数据库架构迁移）：
- **待审核模块重做：** 完整本地化审核摘要（`fetch_conflict`、`edition_mismatch`、`edition_unknown`、`sync_path_conflict`、`encode_diff`）、子站点来源名与只读 `edition_mismatch` 时长/进度提示卡片；`ListReviewItems` 加载上限由 `50` 提升至 `200`。以并排前后对比表（`rev-cmp-table`）取代平铺视图，提供贴合文字宽度的状态徽章、纵向堆叠候选列头（含 `全部使用`）、锁定字段挂锁保护、可点击的当前/候选单元格、单字段勾选框、`performers`/`tags` 字段 `合并两者` 以及 `ResolveReviewItem` 对 `translated_title` 的写入。同时提供队列级（`全选` / `全不选`、批量 `保留当前` / `采纳最佳`）与字段级（`全选字段` / `取消全选` 与已选计数）批量操作。
- **后台自动 Fetch、速度级别与人工放行验证：** 在 `node.json` 新增本机设置 `fetch_background_enabled` 与 `fetch_speed`（`gentle` 1500 ms / 并发 1、`balanced` 750 ms / 并发 2、`fast` 350 ms / 并发 4），在来源页新增**本机设置**卡片并暴露 `GET/PUT /api/v1/sources/device-settings`。新增 `Store.ListLibraryMissingMetadataMediaIDs` 与后台自动 Fetch 循环（启动延迟 5 s、周期 15 m、单库冷却 10 m），由文件监听、扫描新增作品及开启单库 `AutoFetch` 触发，并接入有界并发工作池。新增严格人工放行验证码流程（零自动绕过）：通过 `ChallengeError` 检测 `Cf-Mitigated: challenge` 与质询 `403` 页面，在无可用在线来源时自动暂停任务（`verification_required`），并在来源页、任务页与作品详情页提供**在浏览器中打开**（经 `http`/`https` 校验后调用 `mygo.Shell.OpenExternal`）、可选按站点存入系统钥匙串的会话 Cookie、**继续**与**跳过**（`GET /api/v1/sources/challenges`、`POST .../resolve`、`POST .../skip`）。将可选 Cookie/公开站点未配置凭据时的 `401` 映射为 `blocked` 而非 `waiting_auth`。在作品详情主操作栏、媒体库列表行与网格卡片补充快捷单作品 Fetch 入口。
- **番号与类型识别增强：** 支持 `Uncensored Leak`、`UncensoredLeak`、`UC`、`CU`、`CH`、`RM`、`VR`、`FHD`、`UHD`、`Decensored`、`Uncut` 等多字母紧邻/分隔后缀，新增 `XXX-AV-`、`MKBD-S`/`CWPBD-S`/`LAFBD-S`/`SMBD-S`/`MCBD-S`/`DRGBD-S`/`CW3D2BD-S`/`S2MBD-S`、`H4610`/`H0930`/`C0930`、`S-CUTE-` 与 `KIN8TENGOKU-` 显式匹配，并扩展 `isMediaExt`（`.flv`、`.rmvb`、`.vob`、`.mpg`、`.mpeg`、`.3gp`）。新增 `ReleaseTraits{UncensoredLeak, ChineseSub}` 与 `ExtractReleaseTraits`（不改变 `CutProfile` 时间轴等价性）；扩展 `ExtractCutProfile` 支持 `無碼`、`流出`、`無修`、`破壞`、日文新字体 `破壊`、`去碼`、`歩兵` 等标记；扫描器继承直接父目录缺失的版本/特性标记，为 `edition_unknown` 待审核项写入 `LibraryID`，并通过 O(1) 快速路径绕过重新识别旧 `local` 作品。`WWW`/`HTTP`/`HTTPS` 无条件拒绝，常见域名后缀（`COM`、`NET`、`ORG`、`XYZ`、`TOP`、`VIP`、`INFO`、`CC`、`CN`、`JP`、`ME`、`IO`、`GG`、`LA`、`CO`）改为仅在紧跟 `.` 时跳过，保留 `ORG-101` 等独立厂牌前缀。作品详情页与桌面播放器展示本地化版本标签（`无码流出`）与中文字幕徽章。
- **本地化、文档与验证：** 四语言 ARB 新增 60 条（共 1,198 条/语言），同步更新镜像 `doc/{en-us,zh-cn}/{identity-and-storage,library-and-playback,automation-and-fetch,interface,version-history}.md` 与 `functions/INDEX.md`，补充永久回归测试（`TestParseCodeUncensoredLeakAndAttachedSuffixes`、`TestScannerUncensoredLeakParentFolderAndReidentify`、`TestFetchSpeedProfilesAndChallengeLifecycle`、`TestBackgroundAutoFetchSpeedAndChallengePauseResume`、`TestReviewSideBySideSelectAllLocalizationAndCombine`、`TestSourcesDeviceSettingsVerifyBannerAndSingleWorkFetch`），并在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、三平台 `CGO_ENABLED=0 go vet`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）与无头 `ui.NewTester` 截图复核。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.3 · 2026-12-18

2026-12-18 发布 `v0.1.3` — 修复 macOS 标题栏按钮错位、新增 Jellyfin 用户名密码登录与不阻塞 Peach 的降级导入、全 App 持久滚动位置以及任务日志默认收起与限高滚动（`internal/version` 与 `mygo.json` 升级至 `0.1.3`）：
- **macOS 标题栏与导航对齐：** 当 `titleRoom().Bottom > 0` 时移除 `sidebar` 多余的 `8 pt` 顶部内边距，并在 `sb-top`、`pane-head`（额外扣除浮动窗格 `1 pt` 顶边框）与 `topbar` 上应用 `titleBarMetrics` / `paneHeadMetrics` 返回的 `topPad`/`bottomPad` 与 `tb.Left + 8` 左侧留白，拖动占位块改为 `s.Height(s.Fill)` 并补充 `.DragWindow()`，与 Kyokai 及 Nextcloud MyGo 对齐；同步将折叠窄栏（`rail`）顶部留白收紧至 `tb.Bottom + 6`。
- **Jellyfin 用户名密码登录与 API 密钥解析修复：** 所有 Jellyfin 请求均附带标准 `Authorization: MediaBrowser` 请求头（固定 `DeviceId="momo-mygo-import"`，已鉴权时附加 `Token` 与 `X-Emby-Token`）。导入页默认提供**用户名密码**登录（`POST /Users/AuthenticateByName`，支持管理员、普通用户、隐藏用户与无密码账号；新增 `ErrJellyfinInvalidCredentials`），并保留**API 密钥**分段切换。密码与会话令牌仅驻留内存（`JellyfinStatus.AccessToken` 标记 `json:"-"`），在输入指纹未变时跨 `Preview`/`Apply` 复用。在 API 密钥模式下，`/Users` 返回 `401`/`403` 时依次回退 `/Users/Me` 与 `/Users/Public`，`/Users` 与 `/Users/Me` 均返回 `401` 时返回 `ErrJellyfinAccessDenied`（不再误报无法查询用户名）。
- **Jellyfin 失败时不阻塞 Peach 导入：** 当同时配置了已成功读取的 `Peach Data` 与 Jellyfin 时，`Preview` 或 `Apply` 中的非取消类 Jellyfin 错误会写入 `PreviewReport.JellyfinSkipped`、`JellyfinErrorCode` 及脱敏 `JellyfinError`/警告并继续处理 Peach（仅配置 Jellyfin 时仍直接返回错误）。向导仍可进入第 2 步并显示警告横幅，若预览阶段已跳过 Jellyfin 则应用阶段同步跳过；点击**清除**时同时清理旧错误与警告状态。
- **全 App 持久滚动位置：** 将全部 27 处桌面端与移动端 `ui.ScrollView()`（含此前 6 处无 `.Key` 的容器）及任务日志滚动框统一改为 `App.scrollView` / `App.scrollViewScoped`（通过 `TrackScroll(*ui.ScrollState)`），使 `DynamicOn` 重建（展开/收起折叠卡、切换开关或后台 `navShape` 刷新）保持滚动偏移，仅在逻辑作用域变化（作品 ID、设置标签页、导入步骤、媒体库页码、筛选标签）时重置回 `(0, 0)`。
- **任务日志默认收起与限高滚动：** 已完成与已取消任务的日志默认收起，行尾展示带行数的展开/收起按钮（如 `Show details (120)`）；需关注/失败任务保持默认展开；两者均放入带边框的限高可滚动容器（`MaxHeight(240)` / `MaxHeight(220)`）并保持滚动状态。
- **本地化、文档与验证：** 四语言 ARB 新增 11 条（共 1,138 条/语言），同步更新镜像 `doc/{en-us,zh-cn}/{migration,interface,version-history}.md`，补充永久回归测试（`TestJellyfinPasswordAuthHeadersAndPublicFallback`、`TestJellyfinFailureDoesNotBlockPeachImport`、`TestMacOSTitleBarButtonAlignment`、`TestScrollPositionPreservedAcrossCollapsibleCardsAndRebuilds`、`TestTasksFinishedLogCollapsedByDefaultAndScrollable`），并在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、三平台 `go vet`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）与无头 `ui.NewTester` 截图复核。
Go 1.27.5（最新稳定版，已于 2026-12-18 稍早检查）与 MyGo v1.0.0-beta.14（最新标签，已于 2026-12-18 检查），版本不变。

## 0.1.2 · 2026-12-18

2026-12-18 发布 `v0.1.2` — 修复导入（Jellyfin 连接测试/收起/按来源独立开关）、来源（诚实状态/真实探测/按站点独立凭据）与零内置厂牌 Logo 支持（`internal/version` 与 `mygo.json` 升级至 `0.1.2`）：
- **导入与 Jellyfin 交互：** 新增只读 `TestJellyfin`（`POST /api/v1/migrate/jellyfin/test`），补齐**测试连接**、**清除**、**完成**按钮、内联状态提示、折叠后状态徽章及基于 SHA-256 指纹的过期失效；修复填写 Jellyfin URL（或添加文件夹映射）后无法收起的缺陷。新增按来源独立的 `SourceImportOptions`（`Request.PeachOptions` / `Request.JellyfinOptions`，兼容旧版顶层 `Import*` 字段）；Jellyfin 默认仅开启收藏与观看进度，仅开启收藏时自动附带 `IsFavorite=true` 且不触发时长不匹配挂起。
- **来源与 Fetch 修复：** 将 `ErrAccessBlocked`（HTTP `403`/`451` 与反爬/CAPTCHA 页 → `blocked`）与 `ErrUnauthorized`（`401` 或被拒绝的 API 密钥）及 `ErrMissingCredential` 分离，并将 `SourceStatusWaitingAuth` 改为「需要凭据」。修复 `ChainProvider` 中单个受阻/未配置成员污染整组及单次 HTTP 超时中止其余来源的问题；启动时自动清理 `v0.1.0`/`v0.1.1` 遗留在公开分组与 `western` 上的旧 `waiting_auth`。移除跨库共享密钥提示与 `western` 统一密钥输入框；所有多站点分组支持展开查看各站点状态并按站点独立配置密钥/Cookie（`stashdb`、`theporndb`、`dmm`、`javbus`、`javdb`、`mgstage`、`instagram`、`custom*`）。以受限并发 `CheckProviders`（`POST /api/v1/sources/check`）替换「检查连接」空实现，为「补齐缺失」补齐实时进度条、运行中禁用、结果/异常提示条与行内本地化原因说明。
- **厂牌 Logo（零内置资源）：** 新增增量零清空 `media.db` v11 迁移（`studios.logo_asset`），接入 `GetWorkRelations`、`ListEntities(studio)`、作品详情页及单库元数据快照导出/导入（修复 SQLite `ON CONFLICT` 前缺少 `WHERE true` 的语法问题）。支持从 `Peach Data/generated/logos/`（Unicode `logo_key`、选取最大像素面积位图）与 `generated/avatars/studio-<id>.img` 导入，并在 Fetch 时下载 JSON-LD `brand.logo` / `publisher.logo`。
- **本地化、设计稿、文档与验证：** 四语言 ARB 更新至 1,127 条，同步更新 `design/Fetch.html`、`design/Import.html` 与镜像 `doc/{en-us,zh-cn}/` 文档；已在 Windows 11 ARM64 通过 `gofmt`、`git diff --check`、三平台 `go vet`（`windows`/`darwin`/`linux`）、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、`CGO_ENABLED=0 go test -count=1 ./...`（24/24 含测试包）、无头 `ui.NewTester` 截图复核与隐私审计。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.1 · 2026-12-18

2026-12-18 发布 `v0.1.1` — `v0.1.0` 发布后全面重构与重设计（基于 `v0.1.0` 共 19 个提交；`internal/version` 与 `mygo.json` 升级至 `0.1.1`）：
- **已合入基础与引擎提交（`6fe7c50`..`19eb6e0`，已在 Windows 11 ARM64 通过 `go1.27.5` `CGO_ENABLED=0` 单元测试）：** v0.2 静态界面设计稿（`design/`）、对齐 Kyokai 的 3D 首次引导插图（`internal/gui/tourart.go`）、统一双叶弧形桃纹应用图标与 Retina 单色托盘模板（`IconIsTemplate: true`）、平台/隐私/更新/路由/串流加固（Windows `CREATE_NO_WINDOW`、`SecretStore.IsAvailable()`、持久化 `LockState` 锁定计数、`RollbackUpgrade` `PRAGMA integrity_check`、`ResolveFailoverWithCaps`、`Candidate.FileRole`、`RevokePeer` 活动串流取消、`ResponseHeaderTimeout`）、1,092 条四语言 ARB 消息、基础原语（`config` 本机 `AV1*`/`Sync*`、`probe.FastHash`、`safefs` 根目录保护与两步纯大小写重命名、`identity` `SameReencode` 与多段 `ParseCode`）、增量零清空存储迁移（`catalog.db` v3、`media.db` v10、`userdata.db` v5、修复 `backupExistingBeforeMigrate` `VACUUM INTO`、30 分钟观看历史合并、3-PC 传递重放）、`fetch`/`optimizer`/`backup` 修复、`scanner`/`organize`/`watcher` 加固、重写级单 `Peach Data` 文件夹与 Jellyfin 只读导入器、`internal/peer` 协议 v2 + `internal/peersync` 对称同步引擎（13 条 `/peer/v1/sync/*` 路由）、桌面 v0.2 外壳/媒体页/纯图标播放器 HUD 以及 Android Material 3 Expressive 界面打磨。
- **文档与 `design/Sync.html`：** 同步更新 `AGENTS.md` 与全部镜像 `doc/{en-us,zh-cn}/` 文档（含 `third-party.md` `tourart.go` 归属与 `golang.org/x/image v0.46.0` 直接依赖提升）；按零 `root_path` 规则移除 `design/Sync.html` 中的远端主机示例路径并新增暂停/首次同步预览标签。
- **已合入核心/服务端集成与桌面管理页（`5e519b2`、`fc16ac7`、`09a8a16` 及合并后验证打磨）：** 将 `internal/peersync` 完整接入 `internal/core` 与 `internal/server`（`/api/v1/sync/*`、媒体库增删改查、任务中心扫描/导入进度与僵尸任务清理、`NodeStatus.SyncWarnings`、本机 AV1/同步设置、按库 Fetch 来源覆盖、SSE 心跳、错误响应脱敏及回环双向 TLS 多节点集成测试）。以 `internal/gui/sync.go` 替代 `internal/gui/backup.go`（按库 × 按设备 `Off | Stream | Sync` 矩阵、暂停警告横幅、首次同步策略弹窗、恢复区、本机同步选项与本地快照导入导出）；更新 `Devices`（`nodes.go`）与 `Settings`（`settings.go`，修复实时搜索键冲突、新增媒体库 CRUD、空闲锁 `1/5/15/Never` 与默认折叠诊断面板）；将 `Review`、`Organize`、`Sources`、`Tasks`、`Import`（两步向导）与 `AV1 Optimize`（库规则/本机设置双栏与友好编码器名称）对齐 v0.2 设计稿。同步修复 `internal/gui/remaining_ui_test.go:104` 合并后断言（`"av1_nvenc"` → `"NVENC AV1"`）。
- **已验证与仍待验证：** 已在 Windows 11 ARM64（`go1.27.5`，宿主默认 `CGO_ENABLED=0`）通过全部 24/24 含测试包（默认与显式 `CGO_ENABLED=0`）、全 6 目标 `CGO_ENABLED=0` `cmd/momo` 桌面交叉编译、`gofmt`、`git diff --check`、`go vet`、`mygo vet`、`mygo i18n check -generated`（1,092 条消息）、`checkdocs`、脱敏/隐私审计与无头 `ui.NewTester` 截图复核，并在 WSL2 Debian ARM64 通过 `internal/peersync`、`internal/safefs`、`internal/streaming` 的 `-race` 检测（0 竞争）。Windows/macOS/Linux 原生实时 GUI 与托盘、macOS/Linux/`x64` 真机与其余包 `-race`、双实体 PC / 跨 OS Windows↔WSL2 实时同步、新版 Android APK/真机测试、真实 `ffmpeg`/独显硬编、外部线上 Fetch 与新一轮 CI 仍待验证，详见 [platform-notes.md](platform-notes.md)。
Go 1.27.5（最新稳定版）与 MyGo v1.0.0-beta.14（最新标签）已于 2026-12-18 检查，版本不变。

## 0.1.0 · 2026-12-17

2026-12-17 首个统一交付 PC 与 Android 的里程碑版本 `v0.1.0`（在 `v0.0.15` 基础上发布 `ba1ffd8`、`8f15b53`、`1fd011e` 与 `71557a6`；遵循 2026-12-16 取消单独 `v0.2.0` 的决策）。已配置公开 GitHub 远端（`YuanZhe-99/Momo-MyGo`）及全部 7 项仓库签名 Secret（`MYGO_UPDATER_PRIVATE_KEY`、macOS Apple Development `.p12` 与 Android PKCS12 keystore），通过 GitHub Actions CI 运行 `50192729125` 全部 8/8 任务（`Checks`、`Android arm64-v8a`、`windows-latest`、`windows-11-arm`、`ubuntu-24.04` 含 `-race` 与 FFmpeg、`ubuntu-24.04-arm`、`macos-latest` 含 `-race` 与 FFmpeg），并修复首次 CI 暴露的三项跨平台 GUI 问题（`71557a6`）：
- 仅在挂载实时 UI 运行时（`hasDesktopRuntime() || runtime.GOOS == "android"`）启动 `App.runIdleLockLoop`，并在 `TestMobileAdaptiveShellPhoneFoldableTabletAndLocales` 中按 `t.Run` 及时回收每个测试实例，消除 `-race` 下无头测试对 MyGo 单 UI 线程响应式状态的数据竞争。
- 为 `m3FilterChip` 增加单行省略支持并将移动端节点筛选芯片上限设为 `148` dp，避免长主机名在 390 dp 手机宽度下将 `AV1` 芯片挤出视口（已在 `TestMobileRealInteractivePairSyncFilterPagingAndSettings` 补充固定长主机名回归测试）。
- 在 `TestQRCodeEncoderAndMacOSVisionDecode` 中由 Swift 将 CoreImage 解码结果写入临时文件再做精确比对，避免虚拟化 macOS VM 的 `IOServiceMatchingfailed` 诊断日志污染输出；同步在 `.github/workflows/release.yml` 补充 `security find-identity` 与 `apksigner verify`。
- 剩余实体硬件、Apple 公证、Windows Authenticode 与实网授权 Fetch 核验继续记录于 [platform-notes.md](platform-notes.md)。
Go 1.27.5 与 MyGo v1.0.0-beta.14 已检查，版本不变。

2026-12-17 计划终审排查、自启动/无头与容器部署/CI 补齐及文档与 README 重写（基于 `8f15b53`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **桌面生命周期与跨模式互斥锁：** 将 `platform.BuildAutostartSpec` 从 `--headless` 更新为 `--mygo-opened-at-login`，使登录自启动静默驻留系统托盘/菜单栏并持有桌面单实例锁；新增跨 GUI 与 `--headless` 模式的内核托管 `<dataDir>/momo.instance.lock` 排他锁（`platform.LockDataDir`，基于 `LockFileEx` / `flock`）；补齐 Windows/Linux 首次及第二实例 `momo://` 深链接参数转发；修复 `StartMinimized` 下 macOS 点击程序坞图标恢复窗口；并保持最小化至托盘启动时的常驻/更新/通知能力（`SetDesktopRuntime`）。
- **无头 / Docker / CI 与安全细节加固：** 新增 `--data-dir`（`MOMO_DATA_DIR`）、`--remote-access`、`--peer-listen`、无头模式 `MOMO_AUTOPAIR_URI`、`PeerListenAddr` 实时重绑与可选的 `>= 32` 字符纯内存 `MOMO_API_TOKEN`（`server.NewWithToken`，绝不落盘或入日志）；在 Peach 迁移与元数据归档校验中统一采用 RFC 3986 只读 SQLite URI 转义（`storage.ReadOnlySQLiteDSN`）；将界面错误提示统一接入 `uiErr` 路径/令牌脱敏；新增 `.github/workflows/ci.yml`、多阶段 `Dockerfile` 与 `.dockerignore`；整理同步双语文档并重写根目录 `README.md`。
Go 1.27.5 与 MyGo v1.0.0-beta.14 已检查，版本不变。

2026-12-17 MyGo 升级与界面/文档细化（基于 `ba1ffd8`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **MyGo `v1.0.0-beta.14` 升级：** 将 `github.com/egoist/mygo` 从 `v1.0.0-beta.13` 升级至 `v1.0.0-beta.14` 并执行 `go tool mygo migrate-ui -write .`（迁移 6 个文件、0 处 TODO，`mygo vet` 通过）。源码核查确认 `mygo/ui/video` 仍未提供桌面端音轨或字幕轨切换接口。
- **桌面界面细化与缺陷修复：** 为桌面端 `WorkDetail` 新增可折叠的**定向获取**面板（补全缺失、全量刷新、含 `cover` 在内的单字段未锁定刷新与跳过缓存的单来源重试），在字段锁列表中加入 `cover`，严格按当前选中版本过滤桌面端可播状态与播放来源列表，在 `WorkDetail` 与 `Explore` 渲染圆形演员头像或首字母徽章，使用等宽 `fmtDurationMs` 格式化版本时长，在 `WorkDetail` 下保持侧边栏/窄栏/顶栏「媒体库」高亮，将 `RestoreOptimizedOriginal` 错误提示至 `workDetailNotice`，并在切换作品时重置临时面板与提示状态（`openWork`/`openWorkEdition`）。在备份页本地归档卡片内直接提供源媒体库选择与「包含已授权用户数据」开关，为窄宽度的备份规则行与 `settingsRow` 补齐换行布局，编辑规则时显示编辑标题；来源页展示「已存凭据」徽章与自定义接口地址，字段优先级标签全面本地化并增加保存反馈与不覆盖未保存输入的刷新同步；AV1 优化页在探测后展示在线远程 AV1 工作节点；移除设置 › 更新标签页重复副标题并将快照关键词纳入设置搜索；本地化 `relativeTimeLabel`；`relaunch()` 在关闭 SQLite 前于 UI 线程同步落盘播放进度；四语言 ARB 目录由 631 条扩展至 **645** 条（新增 `TestWorkDetailTargetedFetchEditionScopingAndReset` 并扩充 `TestRemainingViewsAndHonestCredentialStatus`）。
- **文档同步：** 同步更新镜像双语文档 `README.md`、`development.md`、`third-party.md`、`upstream.md`、`interface.md`、`architecture.md`（补全 `/api/v1` 路由分组，含 `DELETE /api/v1/sources/{providerID}` 与 `/api/v1/fetch/field-priorities[/{field}]`）以及 `platform-notes.md`。
Go 1.27.5 已检查，版本不变；MyGo 已从 v1.0.0-beta.13 升级至 v1.0.0-beta.14。

2026-12-17 完成 `0.0.15` 审查后全部可通过代码解决的剩余事项（提交 `ba1ffd8`，版本号保持 `0.0.15`，待用户确认发布与打标）：
- **存储与启动安全：** 新增 `media.db` 迁移 v9（`performers.avatar_asset`、`fetch_providers.endpoint_url`、`backup_rules.{schedule_hours,mirror_delete,manual_media_ids_json}`、`optimizer_policies.{archive_node_id,max_threads,only_on_ac,only_when_idle,min_free_gb}`、`fetch_field_priorities`）、迁移前自动三库快照（`upgrade-backup-pre-migrate/`）、`storage.ValidateSnapshotDir`、`Node.ExportLocalDBSnapshot` 与规避活动 WAL 文件锁的暂存恢复（`StageLocalDBRestore` + 在 `storage.Open` 前执行 `ApplyPendingDBRestore`）。将 GUI `RequestSingleInstanceLock()` 提前至 `core.Open` 之前，接入 `mygo.Updater.RolledBack()` 自动回滚、`ConfirmStart()`、`internal/gui/update.go`（每日检查 + 升级前快照 + `Install` + `Relaunch`）、托盘常驻 `OnClose` `PreventDefault()` + `Hide()`、按 profile 隔离的 `platform.SecretStore` 注入（设置页如实区分「已加密」与「仅内存」）、脱敏桌面通知（`mygo.NewNotification`）以及桌面/Android 诊断报告原子落盘保存（`WriteDiagnosticsJSON`）。
- **备份与本地数据库导入导出：** 新增 `internal/backup/bundle.go`，实现分块流式 AES-256-GCM 加密（`MOMOENC1`、PBKDF2-HMAC-SHA256 210,000 次迭代）、独立 `ExportMetadataBundle` / `ImportMetadataBundle`（默认不覆盖、包含演员头像、兼容旧版 v8 结构）、定时备份（`RunScheduledBackups`）、规则编辑/删除、手动选择作品（`ManualMediaIDs` + 媒体库批量「加入备份」）、可选镜像删除预览与可恢复 `.momo-trash/` 接口（`POST /peer/v1/backup/trash/{fileID}`）以及跨节点 AV1 归档 `ArchiveFileToPeer`。
- **Fetch 与自动化：** 新增第 9 个默认来源 `custom` 与用户自定义 `custom_*` 增删改查和接口编辑，补齐全部 29/29 家 `AmanePrefixToMaker` 前缀映射，新增同源 `SearchLinkPattern` 搜索跳详情、EUC-JP 解码（`seesaa`）、站点 DOM 解析、`RequireHeader`（`instagram`）、封面与新建演员头像下载落盘（`DownloadImageAsset`，探索页直接展示）、`ModeFields`、`OnlyProviderID` 单来源重试、字段级来源优先级、批量 `ExportLibraryNFOs` 与监听回调触发的高置信度自动整理（`autoOrganizeHighConfidence`）。
- **AV1 优化器与桌面界面：** 实现分布式双向 TLS 1.3 AV1 工作节点接口（`MountWorkerRoutesWithRunner`）与 `RemoteRunner`（支持去重、租约回收、SHA-256 校验与清理）；接入跨节点 `OptModeArchive`（仅在数据库提交后清理本地临时归档副本）、资源保护（`MaxThreads`、`OnlyOnAC`、`OnlyWhenIdle`、`MinFreeGB` 与播放期延后）、`maxFiles <= 0` 全量批处理、备份与 AV1 任务中心暂停/继续/取消以及 `PurgeExpiredRecoveries`。新增桌面播放器快捷键（`Space`、方向键、`M`、`F`、`[`/`]`）、修复五阶段步进器阶段名映射、四语言 ARB 目录由 553 条扩展至 631 条（消除硬编码英文界面文案），并在 `backup`、`fetch`、`optimizer`、`core`、`server`、`storage` 与 `gui` 中补充永久回归测试。
Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.15 · 2026-12-17

2026-12-17 发布里程碑版本 `0.0.15`（保留指向 `6964f1b` 的 `v0.0.14` 标签不变；`v0.1.0` 仍待最终验收）。汇总发布下方两项 2026-12-17 macOS、Windows 与 Android 端修复、复验与发布签名更新（`e9e7d7b` 与 `001248c`），并包含使用正式签名密钥构建的 Android ARM64 `0.0.14` APK（`24.71 MB`）与 AAB（`12.85 MB`）验证（通过 `zipalign -c -P 16 4` 与 `apksigner verify --print-certs`；私密签名材料严格保存在仓库外部）。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-17 在 `e9e7d7b` 基础上完成 Windows 11 ARM64、WSL2 Linux ARM64 `-race` 与 Android 16 ARM64 模拟器复验及跨平台缺陷修复：修复 `peer.Server` 启停期间对 `s.srv` 的数据竞争（`internal/peer/transport.go`，同步在 `internal/server/server.go` 局部捕获 `srv` 并补充 `TestServerImmediateStartStopNoRace`）；为对称双向用户数据同步在 Android 节点卡片补齐按节点「同步用户数据」显式开关；修复移动端作品详情多版本来源混排问题，严格按当前选中版本过滤；完善 Android 与桌面端（直达手动/URI 标签）`momo://pair` 深链接路由、手机横屏 3–4 列网格、`fmtBytes` 缓存体积展示、失效 `peerPerms` 清理、Android 切后台（`OnHide`）进度落盘与暂停、命令面板 Windows/Linux `Ctrl+` 快捷键提示、设置遮罩（无位移无重影）与应用锁界面的 Windows 无边框窗口按钮，以及托盘/设置跳转与关窗时的内嵌播放器进度落盘释放。已通过 Windows 11 ARM64 全部 23 个含测试包（含新增 NTFS `MoveFileExW` 与隔离注册表测试）、借助临时便携 `jellyfin-ffmpeg 8.1.3-2` 的全部 5 项真实 FFmpeg 与双独立 OS 进程双向 TLS 1.3 测试、原生 `momo.exe` 实时窗口（`1240×800`、96 DPI）、WSL2 Debian ARM64 上 10 个核心/后端包的 `-race` 检测，以及基于 16 KB 页对齐 `momo-mygo-0.0.14.apk`/`.aab` 的 Android 16 ARM64 模拟器联测（含 PC↔Android 双向用户数据同步与隐藏库零泄露、Media3 直连与 480p 实时 FFmpeg 转码、`.mkv` 离线保存、折叠屏双栏、横屏网格与撤销授权全量清理）。同步参照 Kyokai 补齐发布签名配置（`mygo.json` 写入 `updates.publicKey`、新增 `.github/workflows/release.yml` 及双语 `security-and-packaging.md` 签名说明，私钥仅保存在仓库外部）。随 `0.0.15` 发布。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-17 完成二次审查三项关键修复（双向用户数据推送对称鉴权与 `userdata.db` v4 游标、单库白名单 `metadata_only` 导出/恢复、基于哈希校验的 AV1 崩溃恢复与跨平台 `RENAME_EXCL`/`RENAME_NOREPLACE`/`MoveFileExW` 原子防覆盖移动），对齐全部 26 份桌面设计稿（`⌘K` 命令面板、纯 Go ISO/IEC 18004 二维码配对弹窗、设置页实时搜索、切页自动落盘并释放原生播放器、清理内部标签与原始 FFmpeg 错误输出、553 条四语言 ARB 消息），并在 Apple silicon（`macOS 27.2.1` `arm64`）上完成原生界面与 AVPlayer 实播、`Momo MyGo.app` 打包与 `codesign --strict`、APFS/NFC-NFD/离线卷、LaunchAgent `plutil -lint`、真实 FFmpeg 9.1（VideoToolbox H.264/HEVC、`libsvtav1`、`libvmaf` 99.09、480p/720p 实时转码）、双独立 OS 进程双向 TLS 1.3 联测、稳定性修复（批量 O(N) `ReconcileCatalog`、`PurgeExpiredCaches`、`streaming.Manager` 复用固定证书连接池实现 `delta=+0` goroutines、`ReviewState == "reviewed"` 优先保护、确定性跨节点分页搜索）、参考 Peach 的 Fetch 适配器加固（amane 29 厂商域路由、FC2 纯数字 ID、AVBase `__NEXT_DATA__`、StashDB/ThePornDB 凭据回退、Gfriends 内存缓存与演员传播）及 6 目标桌面交叉编译。完成 Windows 与 Android 端复验后随 `0.0.15` 发布。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.14 · 2026-12-16

2026-12-16 围绕 0.0.13 实现审查完成全面修复，并完成 Android 与桌面端界面视觉与交互打磨（同步计划、界面设计稿与平台矩阵，v0.1.0 统一交付 PC 与 Android；`v0.1.0` 仍待最终验收）。加固文件安全（`internal/safefs`、零覆盖原子移动、同目录同名保护、持久化恢复日志、AV1 完整输出画质与节省率门槛、双向 SHA-256 校验 `RestoreOriginal`、跨卷整理先提交数据库再删源文件及部分失败回滚，以及 `RollbackUpgrade` 数据库路径修复）；落实严格的节点/库/作品/规则级授权、`can_sync_userdata`、500 条分页用户数据同步、SQL 过滤的增量目录同步与补发/漂移恢复及 FTS 重放保护、60 秒 `SyncCycle`、撤销授权后清理串流票据与远端封面（含桌面端内存封面缓存），以及移除明文默认 PIN 的用户自定义应用锁；补齐五种备份模式、严格 AND 规则筛选、限速、SHA-256 去重、防循环备份、`RestoreBackupCopy` 与准确的 `RunRestoreDrill` 状态；通过 SQLite URI 参数（`foreign_keys`、`busy_timeout`、`WAL`、`NORMAL`、`_txlock=immediate`）加固连接池，升级 `media.db` v8 复合外键 `(edition_id, media_id)`、`catalog.db` v2 与 `userdata.db` v3 `ImportEditionProgress` 水位；修复扫描器同路径替换时间轴隔离、无 NFO 重扫保留标题与探测元数据、迁移幂等与最长前缀 `RootMappings`、8 类显式启用 Fetch 适配器、真实用户态登录自启、受 `can_play` 与版本约束的多来源播放（实测 RTT、`ResolveFailover` 与源节点 FFmpeg 实时转码路由）。新增面向 Media3 1.5.1 的 Android `cleartextLocalhost` 回环策略、ZXing 扫码（`CAMERA`，硬件可选）、横屏与轨道切换及保留原封装的 SHA-256 校验离线下载；基于 Material 3 Expressive（`ui/mobile`）重构 Android 端界面并修复键盘弹出时悬浮底栏上浮问题（回归测试 `TestMobileDockHidesOnKeyboardAndStaysAtBottom`）；打磨全部 19 个桌面端视图（`paneHeader` 单行对齐、窄栏图标补全、详情页封面头图与 SVG 星级、状态与体积人性化文案、统一隐私切换按钮、锁屏居中排版、`coverBitmapForWork` 负缓存消除响应式循环，以及 373 条四语言 ARB 目录）。已通过 `gofmt`、`go vet`、`CGO_ENABLED=0 go test -count=1 ./...`、`mygo vet`、`mygo i18n check -generated`、`checkdocs`、Windows 11 ARM64 <-> WSL2 Debian ARM64 双节点双向 TLS 联测、Android 16 ARM64 模拟器联测（含远端 H.264 Media3 实播与 `.mkv` 离线保存）、6 目标 `CGO_ENABLED=0` 桌面交叉编译及 Android ARM64 调试 APK/AAB 构建。受设备或环境限制的待验项（macOS 真机、第二台实体 PC、真实 `ffmpeg`/`ffprobe`、实体相机扫码及外部 Fetch 站点实网验证）继续记录于 [platform-notes.md](platform-notes.md)。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.13 · 2026-12-16

2026-12-16 完成 Android 系统集成与 Android 16 ARM64 模拟器端到端验收：新增带 SHA-256 校验的可选离线媒体下载（`Node.SaveWorkOffline`）与一键封面/离线缓存清理（`Node.MobileCacheUsage`、`Node.ClearMobileCache`）、`lockWall` 生物识别/系统凭据解锁（`Host.AuthenticateDevice`）与切后台自动锁屏（`OnHide`）、双语 `mobile-client.md`，并在 Android 16 ARM64 模拟器完成验证：安装 16 KB 页对齐 `momo-mygo-0.0.13.apk`（25.7 MB），冷启动零 `AndroidRuntime`/`Go` 错误，实测确认 Material You 动态取色、边到边安全区以及手机竖屏（`1080x2400`）向折叠屏展开双栏（`2208x1840`）实时切换并完成实机截图核验，随后完整卸载并关闭模拟器。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.12 · 2026-12-16

2026-12-16 完成移动全局媒体库、Media3/ExoPlayer 播放与授权远程 PC 管理：新增按需双向 TLS 1.3 封面拉取缓存（`Node.CoverOrRemoteCachePath`）、双向 `POST /peer/v1/userdata/push`（`PushUserdataToPeer`，手机端收藏/评分/分版本播放进度即时回推至已配对 PC）、严格受 `can_edit`/`can_backup`/`can_av1` 按库权限门控的 `POST /peer/v1/manage/trigger`（`internal/peer/manage.go`）、嵌入式 Media3/ExoPlayer 移动端播放器（`internal/gui/mobile_player.go`，通过回环双向 TLS Range/转码票据播放，支持直连/720p 实时转码/480p 蜂窝省流切换与 AV1 硬解状态展示），以及带分版本切换与授权远程操作按钮的移动端作品详情页。已通过双节点双向 TLS 测试、界面截图检查、`CGO_ENABLED=0` 全量测试与 `mygo vet`。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.11 · 2026-12-16

2026-12-16 完成 Android MyGo 外壳、Kotlin 原生桥接、折叠屏/平板自适应分栏与多节点配对（统一 PC 与 Android 交付范围至 `v0.1.0`）：新增 `internal/androidhost` Kotlin 原生模块（Material You 动态色、`MediaCodecList` AV1/HEVC/H.264 硬解探测、Jetpack Window 折叠铰链姿态、Android Keystore AES-256-GCM 主密钥、`BiometricPrompt` 与嵌入式 AndroidX Media3 ExoPlayer `native.View`）、`internal/gui/{mobile_theme.go,mobile_shell.go}`（手机端 Material 3 Expressive 悬浮底栏、折叠屏/平板满足 `width >= 600 && height >= 480 && width/height >= 0.82` 时自动切换左侧导航栏 + 双栏视图、预测性返回与多节点扫码/手动/局域网配对）、319 条四语言 ARB 目录、Android 自适应图标（`packaging/android/foreground.png`），并通过 `mygo build -debug -platform android/arm64` 实测构建出 16 KB 页对齐的 `momo-mygo-0.0.11.apk`（25.5 MB）与 `.aab`（13.2 MB）。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.10 · 2026-12-16

2026-12-16 完成 PC 产品化：新增 `internal/privacy`（100,000 轮加盐 HMAC-SHA256 PIN 应用锁、恒定时间比对、5 次失败冷却、空闲锁定与脱敏通知）、`internal/platform`（Windows/Linux/macOS 用户态登录自启动）、`internal/updater`（Ed25519 发布清单验签、安装包 SHA-256 校验与升级前 `VACUUM INTO` 三库备份及 `RollbackUpgrade` 自动回滚）、脱敏诊断接口 `GET /api/v1/diagnostics`（`internal/core/diagnostics.go`）、原生 MyGo 1.0 `lockWall()` 锁屏层（`internal/gui/lock.go`）、`Ctrl+Shift+B`/`Cmd+Shift+B` 一键隐私模糊快捷键、升级版隐私与安全设置页、安全边界审计测试（`internal/server/security_test.go`）、5 万条 `catalog.db` 规模与快照基准测试（`internal/storage/benchmark_test.go`）、295 条四语言 ARB 目录及双语 `security-and-packaging.md`。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.9 · 2026-12-16

2026-12-16 完成 AV1 自动优化：新增 `media.db` 迁移 v7（`optimizer_policies`、`optimizer_jobs`、`optimizer_recovery`）、纯 Go 净室实现的 `internal/optimizer`（覆盖 NVENC/QSV/AMF/SVT-AV1/libaom 的真实合成试编探测、带 VMAF/SSIM 画质门槛与 >=20% 节省率门槛的五阶段校验流水线、文件级活动任务锁、带 SHA-256 校验一键还原的 `replace` 恢复区、`keep_both` 与 `archive` 模式，以及受 `can_av1 = 1` 门控的双向 TLS 1.3 工作节点能力路由）、`/api/v1/optimizer/*`、283 条四语言 ARB 目录及原生 MyGo 1.0「AV1 自动优化」界面（`internal/gui/optimizer.go`）。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.8 · 2026-12-16

2026-12-16 完成备份及用户数据同步：新增 `media.db` 迁移 v6（`backup_rules`、`backup_copies`、`restore_drills`）与 `userdata.db` 迁移 v2（`userdata_peer_cursors`）、`internal/backup`（按库选择性备份模式、受 `can_backup = 1` 保护的双向 TLS 1.3 可续传 `HEAD`/`PUT` 暂存与强制 SHA-256 `POST /commit` 校验、非镜像删除保护、`VACUUM INTO` 一致性快照与远端实时 SHA-256 恢复演练，以及支持取消收藏墓碑与重看纪元保护的双向 `userdata_oplog` 确定性同步）、`/api/v1/backup/*` 与 `/api/v1/userdata/sync`、260 条四语言 ARB 目录及原生 MyGo 1.0「备份与同步」界面（`internal/gui/backup.go`）。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.7 · 2026-12-16

2026-12-16 完成播放及多来源路由：新增受按库 `can_play = 1` 与根目录边界保护的双向 TLS 1.3 `GET /peer/v1/files/{fileID}/stream`（`internal/peer/stream.go`）、`internal/resolver`（按 `best`/`fastest`/`quality` 策略的本地与远程多来源排序及基于 `identity.SameTimeline` 的时间轴安全故障切换 `ResolveFailover`）、`internal/streaming`（临时 128 位回环串流票据，支持远程双向 TLS HTTP `206` Range 直播放代理及不触碰原文件的临时 FFmpeg 换封装/实时转码）、`/api/v1/works/{mediaID}/sources`、`/api/v1/playback/sessions`、`/stream/{ticketID}` 与原生播放器多来源切换。已在 Windows 11 ARM64 与 WSL2 Debian ARM64 实测通过并完成 6 目标 `CGO_ENABLED=0` 交叉编译。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.6 · 2026-12-16

2026-12-16 完成分布式全局媒体库：在 `internal/peer/sync.go` 新增受按库 `can_browse = 1` 权限保护的双向 TLS 1.3 `/peer/v1/catalog/changes`、`/peer/v1/metadata/summaries`、`/peer/v1/works/{mediaID}`（仅返回 `FileID` 与技术规格，零远程路径）、`/peer/v1/works/{mediaID}/cover` 与 `/peer/v1/search`；在 `internal/core/global.go` 实现 `SyncPeer`/`SyncAllPeers`、按页按需元数据摘要与 `peer_metadata_cache` TTL 缓存、远程 `GetWorkDetail` 合并及并发分布式搜索 `SearchGlobalWorks`；接入 `POST /api/v1/peers/sync` 与原生界面「立即同步索引」。在 Windows 11 ARM64 与 WSL2 Debian ARM64 上完成跨节点去重、私有库隔离、离线保留、增量 `afterSeq` 追赶及撤销清理验证。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.5 · 2026-12-16

2026-12-16 完成 PC 节点互联：新增 `media.db` 迁移 v5（`paired_peers`、`peer_library_permissions`）、`internal/peer`（独立于 SQLite 的 Ed25519 TLS 1.3 节点身份、5 次输错自动作废且带证书绑定 HMAC 证明的一次性 6 位配对码与 QR URI、证书指纹固定的双向 TLS 1.3 服务端/客户端、仅在开启远程访问时激活的局域网 UDP 发现、撤销后立即返回 `403` 并清理缓存）、`/api/v1/peers/*` 接口、242 条四语言 ARB 目录、原生 MyGo 1.0 节点管理/配对/按库权限矩阵界面，并完成 Windows 11 ARM64 <-> WSL2 Debian ARM64 双节点双向 TLS 实测。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.4 · 2026-12-16

2026-12-16 完成联合数据迁移：新增 `media.db` 迁移 v4（`import_batches` 与 `external_identities` 读写）、`internal/migrate`（自适应 `0060` 与旧结构的严格只读 Peach SQLite 读取器、只读分页 Jellyfin REST 客户端、根路径自动映射、四阶段身份匹配、`identity.SameTimeline` 进度时间轴保护与错版转入待审核、字段锁定保护及 100% 幂等重跑）、`/api/v1/import/*` 接口、218 条四语言 ARB 目录，以及原生 MyGo 1.0 数据迁移与导入视图。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.3 · 2026-12-16

2026-12-16 完成自动化管理：新增 `media.db` 迁移 v3（`fetch_providers`、`fetch_cache`、`fetch_provenance`、`review_items`、`organize_batches`、`organize_ops` 与带 `RedactLog` 脱敏的 `tasks`）、`internal/organize`（跨平台安全路径模板清洗、Dry Run 预览、同名冲突保护、日志化同卷/跨卷 SHA-256 校验移动与一键撤销）、`internal/fetch`（兼容 Peach `945ae9b`/amane `0.30.0` 的 8 类来源矩阵、尊重字段锁定的合并器、冲突进入待审核队列、鉴权/限流/结构变化自动暂停与可撤销溯源）、`internal/watcher`（防抖文件稳定监听器）、自动化管理 `/api/v1/*` 接口、200 条四语言 ARB 目录，以及原生 MyGo 1.0 待审核、文件整理、元数据来源与任务中心视图。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.2 · 2026-12-16

2026-12-16 完成本地媒体库：新增 `internal/nfo`（兼容 Kodi/Jellyfin/Peach 的 `<movie>` 解析、防静默覆盖原子写入与伴随封面发现）、`internal/probe`（纯 Go MP4/MKV 容器头解析、流式 SHA-256 与可选 `ffprobe`）、`internal/scanner`（增量扫描、移动文件重关联保留 `FileID`/`EditionID`/进度、同番号多版本拆分与离线卷保留）、`media.db` 迁移 v2（`works_fts` 与实体别名/安全合并）、本地媒体库 `/api/v1/*` 接口、165 条四语言 ARB 目录，以及原生 MyGo 1.0 媒体库封面渲染、探索与重复实体合并、详情内联编辑/评分/NFO 导出、离线禁止播放、全局 `Ctrl+K`/`Cmd+K` 搜索快捷键及内置 `ui/video` 与外部播放器。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

## 0.0.1 · 2026-12-16

2026-12-16 完成工程与数据基线：新增 `internal/identity`、`internal/storage`（基于 `modernc.org/sqlite v1.64.0` 的 `catalog.db`、`media.db`、`userdata.db` 三库隔离）、`internal/config`、`internal/core`、`internal/server`（`/api/v1`）、四语言 ARB 目录（`locales/`）、原生 MyGo 1.0 桌面外壳（`internal/gui`）、统一入口 `cmd/momo`（桌面与 `--headless`）以及双语概念文档。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变；引入 `modernc.org/sqlite v1.64.0`。

2026-12-16 开工核验。Go 1.27.5 与 MyGo v1.0.0-beta.13 已检查，版本不变。

2026-12-16 初始化。建立仓库工程约定（`AGENTS.md`）、双语镜像文档、包含版本包与文档镜像检查的 Go 模块，以及 `design/` 中的界面稿。Go 1.27.5、MyGo v1.0.0-beta.13。
