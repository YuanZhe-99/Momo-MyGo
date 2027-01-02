# Translation guide

## 1. Scope

`doc/en-us/` is the authoritative English documentation tree and `doc/zh-cn/` is its complete Simplified Chinese mirror. User-interface strings live separately in the ARB localization catalogs (`locales/*.json`: `en`, `zh-Hans`, `zh-Hant`, and `ja`).

## 2. Structural parity

Every language directory under `doc/` must contain the exact same Markdown files, with identical heading counts and heading level sequences (`#`, `##`, `###`, `####`), identical table row counts, and byte-identical fenced code blocks. `go run ./tools/checkdocs` enforces structural parity automatically in CI and local pre-commit verification.

## 3. Never translated

Source code, CLI flags and commands, file paths, JSON/TOML configuration keys, Go package and declaration identifiers, primary ID types (`MediaID`, `EditionID`, `FileID`, `NodeID`, `SyncFileID`), version numbers, product and project names (`Momo MyGo`, `MyGo`, `MyGo-MediaCore`, `MyGo-Network`, `MyGo-UI`, `EasyTier MyGo`, `EasyTier`, `Tailscale`, `Peach`, `Jellyfin`, `Kyokai`, `FFmpeg`, `aria2`), codec and format names (`AV1`, `HEVC`, `H.264`, `NFO`, `VMAF`, `SSIM`), and protocol/wire values (`HTTP Range`, `mTLS`, `index_only`, `stream`, `sync`, `paused_warning`) always remain in their original form.

## 4. Style

Write clear, natural, idiomatic prose aimed at users and external developers rather than word-for-word literal translations or internal status notes. Chinese prose uses standard full-width punctuation, adding spaces around inline Latin words or numbers where it improves readability.

## 5. Glossary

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

## 6. Review checklist

- `go run ./tools/checkdocs` passes (identical file list, heading counts, table row counts, and fenced code blocks).
- Glossary terms are applied consistently and read naturally in Chinese.
- Internal document links inside `doc/zh-cn/` resolve to their `doc/zh-cn/` counterparts.
