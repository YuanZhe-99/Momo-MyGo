# Translation guide

## 1. Scope

`doc/en-us/` is authoritative. `doc/zh-cn/` mirrors it; interface strings live in the ARB
catalogs (en, zh-Hans, zh-Hant, ja). `PLAN.md` and `ROADMAP.md` are written in Chinese and are not
mirrored.

## 2. Structural parity

Both trees contain the same files with the same number of headings, table rows and code blocks;
code blocks are byte-identical. `go run ./tools/checkdocs` enforces this.

## 3. Never translated

Code, commands, paths, config keys, identifiers (MediaID, EditionID, FileID, NodeID), version
numbers, product and company names (Momo MyGo, MyGo, Peach, Jellyfin, Kyokai, FFmpeg), codec and
format names (AV1, HEVC, H.264, NFO, VMAF) and protocol names (HTTP Range, HLS, WebSocket).

## 4. Style

Plain, short sentences. Chinese text uses full-width punctuation, with a space between Chinese
and Latin words only where it helps readability.

## 5. Glossary

| English | 简体中文 | 繁體中文 |
|---|---|---|
| Host application | 宿主应用 | 宿主應用程式 |
| Media unit | 媒体单元 | 媒體單元 |
| Scoped snapshot | 定向快照 | 指定範圍快照 |
| Read-only module cache | 只读模块缓存 | 唯讀模組快取 |
| Downloads | 下载中心 | 下載中心 |
| Playback gestures | 播放手势 | 播放手勢 |
| Keep the screen on | 保持屏幕常亮 | 保持螢幕常亮 |
| Card size | 卡片大小 | 卡片大小 |
| Shuffle again | 重新打乱 | 重新打亂 |
| Ascending | 升序 | 遞增 |
| Descending | 降序 | 遞減 |
| Player volume | 播放器音量 | 播放器音量 |
| Window brightness | 窗口亮度 | 視窗亮度 |
| Allow downloads | 允许下载 | 允許下載 |
| On-device downloads | 本机下载 | 本機下載 |
| Save a copy | 归档副本 | 封存副本 |
| node | 节点 | 節點 |
| Devices | 设备 | 裝置 |
| this PC / this Mac | 这台电脑 / 这台 Mac | 這台電腦 / 這台 Mac |
| pair (a node) | 配对 | 配對 |
| Sync | 同步 | 同步 |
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
| direct play / direct stream / transcode | 直接播放 / 直接串流 / 转码 | 直接播放 / 直接串流 / 轉碼 |
| backup | 备份 | 備份 |
| restore drill | 恢复演练 | 復原演練 |
| AV1 optimization | AV1 优化 | AV1 最佳化 |
| keep both | 保留两个版本 | 保留兩個版本 |
| archive original | 归档原文件 | 封存原始檔 |
| app lock | 应用锁 | 應用程式鎖 |
| blur covers | 模糊封面 | 模糊封面 |
| Download queue | 下载队列 | 下載佇列 |
| Download settings | 下载设置 | 下載設定 |
| New download | 新建下载 | 新增下載 |
