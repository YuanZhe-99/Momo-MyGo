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

| English | 简体中文 |
|---|---|
| node | 节点 |
| this PC / this Mac | 这台电脑 / 这台 Mac |
| pair (a node) | 配对 |
| global library | 全局媒体库 |
| local library | 本地媒体库 |
| index (lightweight catalog) | 轻量索引 |
| work | 作品 |
| edition | 版本 |
| media file | 媒体文件 |
| code (catalog number) | 番号 |
| namespace | 命名空间 |
| studio | 厂家 |
| publisher | 发行商 |
| performer | 人物 |
| tag | 标签 |
| series | 系列 |
| Fetch | Fetch（信息获取） |
| source (metadata provider) | 来源 |
| review (queue) | 待审核 |
| lock (a field) | 锁定 |
| organize | 整理 |
| path template | 路径模板 |
| Dry Run | 预演（Dry Run） |
| recovery area | 恢复区 |
| task center | 任务中心 |
| source (playback) | 播放来源 |
| direct play / direct stream / transcode | 直接播放 / 直接串流 / 转码 |
| backup | 备份 |
| restore drill | 恢复演练 |
| AV1 optimization | AV1 优化 |
| keep both | 保留两个版本 |
| archive original | 归档原文件 |
| app lock | 应用锁 |
| blur covers | 模糊封面 |
