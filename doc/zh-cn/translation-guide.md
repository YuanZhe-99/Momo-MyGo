# 翻译指南

## 1. 范围

`doc/en-us/` 为权威文本。`doc/zh-cn/` 镜像它；界面字符串在 ARB 目录中（en、zh-Hans、zh-Hant、ja）。
`PLAN.md` 与 `ROADMAP.md` 以中文撰写，不做镜像。

## 2. 结构一致

两棵目录树包含相同的文件，标题、表格行与代码块数量相同；代码块逐字节一致。`go run ./tools/checkdocs`
负责检查。

## 3. 不翻译的内容

代码、命令、路径、配置键、标识符（MediaID、EditionID、FileID、NodeID）、版本号、产品与公司名称
（Momo MyGo、MyGo、Peach、Jellyfin、Kyokai、FFmpeg）、编码与格式名称（AV1、HEVC、H.264、NFO、VMAF）
及协议名称（HTTP Range、HLS、WebSocket）。

## 4. 风格

简短、平实的句子。中文使用全角标点，只在有助于阅读时在中文与拉丁字母之间加空格。

## 5. 术语表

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
