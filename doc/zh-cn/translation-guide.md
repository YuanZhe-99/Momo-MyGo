# 翻译指南

## 1. 适用范围

`doc/en-us/` 为权威英文文档目录，`doc/zh-cn/` 为其完整对应的简体中文镜像。图形界面多语言文案独立维护在 `locales/*.json` 的四份 ARB 目录中（`en`、`zh-Hans`、`zh-Hant`、`ja`）。

## 2. 结构一致性

`doc/` 下的每个语言目录必须包含完全相同的 Markdown 文件集合，且每个对应文件的标题数量与标题层级序列（`#`、`##`、`###`、`####`）、表格行数完全相等，围栏代码块（` ``` `）逐字节完全一致。CI 与本地提交前验证均通过 `go run ./tools/checkdocs` 自动强制检查。

## 3. 保持原样不翻译的内容

源代码、命令行参数与命令、文件路径、JSON/TOML 配置键名、Go 包名与函数 / 类型标识符、核心 ID 类型名（`MediaID`、`EditionID`、`FileID`、`NodeID`、`SyncFileID`）、版本号、产品与项目名称（`Momo MyGo`、`MyGo`、`MyGo-MediaCore`、`MyGo-Network`、`MyGo-UI`、`EasyTier MyGo`、`EasyTier`、`Tailscale`、`Peach`、`Jellyfin`、`Kyokai`、`FFmpeg`、`aria2`）、编码与格式名称（`AV1`、`HEVC`、`H.264`、`NFO`、`VMAF`、`SSIM`）以及协议枚举值（`HTTP Range`、`mTLS`、`index_only`、`stream`、`sync`、`paused_warning`）一律保留英文原样。

## 4. 行文风格

面向一般用户与外部开发者编写清晰、自然、地道的中文说明，避免生硬的逐字直译或内部工作汇报口吻。中文正文使用标准全角标点，在中文与行内拉丁字母或数字之间按有助于阅读的原则留出适当空格。

## 5. 术语对照表

| English | 简体中文 | 繁體中文 |
|---|---|---|
| user guide | 用户指南 | 使用指南 |
| pairing preview | 配对预览 | 配對預覽 |
| certificate fingerprint | 证书指纹 | 憑證指紋 |
| passive snapshot | 被动快照 | 被動快照 |
| transfer lease | 传输租约 | 傳輸租約 |
| Host application | 宿主应用 | 宿主應用程式 |
| Media unit | 媒体单元 | 媒體單元 |
| Scoped snapshot | 定向快照 | 指定範圍快照 |
| Read-only module cache | 只读模块缓存 | 唯讀模組快取 |
| Downloads | 下载中心 | 下載中心 |
| Download queue | 下载队列 | 下載佇列 |
| Download settings | 下载设置 | 下載設定 |
| New download | 新建下载 | 新增下載 |
| Allow downloads | 允许下载 | 允許下載 |
| On-device downloads | 本机下载 | 本機下載 |
| Save a copy | 归档副本 | 封存副本 |
| Playback gestures | 播放手势 | 播放手勢 |
| Keep the screen on | 保持屏幕常亮 | 保持螢幕常亮 |
| Player volume | 播放器音量 | 播放器音量 |
| Window brightness | 窗口亮度 | 視窗亮度 |
| Card size | 卡片大小 | 卡片大小 |
| Shuffle again | 重新打乱 | 重新打亂 |
| Ascending | 升序 | 遞增 |
| Descending | 降序 | 遞減 |
| node | 节点 | 節點 |
| Devices | 设备 | 裝置 |
| this PC / this Mac | 这台电脑 / 这台 Mac | 這台電腦 / 這台 Mac |
| pair (a node) | 配对 | 配對 |
| Sync | 同步 | 同步 |
| Active transfers | 正在传输 | 正在傳輸 |
| Receiving | 正在接收 | 正在接收 |
| Sending | 正在发送 | 正在傳送 |
| Resumed | 断点续传 | 斷點續傳 |
| global library | 全局媒体库 | 全域媒體庫 |
| local library | 本地媒体库 | 本機媒體庫 |
| index (lightweight catalog) | 轻量索引 | 輕量索引 |
| work | 作品 | 作品 |
| edition | 版本 | 版本 |
| media file | 媒体文件 | 媒體檔案 |
| code (catalog number) | 番号 | 番號 |
| namespace | 命名空间 | 命名空間 |
| studio | 厂家 | 廠牌 |
| publisher | 发行商 | 發行商 |
| performer | 人物 | 人物 |
| tag | 标签 | 標籤 |
| series | 系列 | 系列 |
| Fetch | Fetch（信息获取） | Fetch（資訊取得） |
| source (metadata provider) | 来源 | 來源 |
| user-assisted verification | 人工验证 | 人工驗證 |
| Clear sign-in | 清除登录状态 | 清除登入狀態 |
| Save cookies | 保存 Cookie | 儲存 Cookie |
| recheck | 复查 | 重新檢查 |
| online favorites | 在线收藏 | 線上收藏 |
| site order | 来源排序 | 來源排序 |
| popular | 热门 | 熱門 |
| release date | 发行日期 | 發行日期 |
| date added (website) | 上架日期 | 上架日期 |
| isolated WebView profile | 独立 WebView 配置 | 獨立 WebView 設定檔 |
| resource search | 资源检索 | 資源搜尋 |
| review (queue) | 待审核 | 待審核 |
| lock (a field) | 锁定 | 鎖定 |
| organize | 整理 | 整理 |
| path template | 路径模板 | 路徑範本 |
| Dry Run | 预演（Dry Run） | 預演（Dry Run） |
| Recovery area | 恢复区 | 復原區 |
| Baseline | 基准 | 基準 |
| Alternate encode | 替代编码 | 替代編碼 |
| task center | 任务中心 | 工作中心 |
| source (playback) | 播放来源 | 播放來源 |
| time to first frame | 首帧耗时 | 首幀耗時 |
| rebuffering | 再缓冲 | 重新緩衝 |
| direct play / direct stream / transcode | 直接播放 / 直接串流 / 转码 | 直接播放 / 直接串流 / 轉碼 |
| backup | 备份 | 備份 |
| restore drill | 恢复演练 | 復原演練 |
| AV1 optimization | AV1 优化 | AV1 最佳化 |
| keep both | 保留两个版本 | 保留兩個版本 |
| archive original | 归档原文件 | 封存原始檔 |
| app lock | 应用锁 | 應用程式鎖 |
| blur covers | 模糊封面 | 模糊封面 |
| Node ID | 节点 ID | 節點 ID |
| unified Node ID | 统一节点 ID | 統一節點 ID |
| App Network Assistant | App 组网助手 | App 組網助手 |
| Connect via EasyTier MyGo App Network Assistant | 通过 EasyTier MyGo 组网助手接入 | 透過 EasyTier MyGo 組網助手接入 |
| Built-in EasyTier Networks | 内置 EasyTier 网络 | 內建 EasyTier 網路 |
| Managed by EasyTier MyGo | 已由 EasyTier MyGo 接管 | 已由 EasyTier MyGo 接管 |
| Non-VPN coexistence | 非 VPN 共存模式 | 非 VPN 共存模式 |
| on-demand standby | 按需待机 | 按需待機 |
| isolated website session | 隔离网站会话 | 隔離網站工作階段 |
| embedded website player | 内嵌网站播放器 | 內嵌網站播放器 |
| navigation island | 导航岛 | 導覽島 |
| side rail | 侧边导航栏 | 側邊導覽列 |
| predictive back | 预测式返回 | 預測式返回 |
| first-run tour | 首次启动引导 | 首次啟動導覽 |
| annotated tag | 附注标签 | 附註標籤 |
| Function Explanation Layer | 函数说明层 | 函式說明層 |

## 6. 自检清单

- `go run ./tools/checkdocs` 检查通过（文件列表、标题数量、表格行数与代码块完全一致）。
- 术语对照表中的译名在全文保持一致，中文表达自然流畅。
- `doc/zh-cn/` 内部的相对文档链接均指向 `doc/zh-cn/` 下对应的中文文档。
