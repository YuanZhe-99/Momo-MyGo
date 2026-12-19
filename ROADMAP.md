# Momo MyGo Roadmap

> 状态：PC（工作流 01–10）与 Android（工作流 11–16）及 2026-12-17 修订项（`#1–#24`）均已实现并合入，最新已发布标签为 `v0.1.7`（含同番号多分段合并、作品详情去重、真全屏视频播放、可恢复重复视频清理、整理模式正式开启后的 NFO/封面伴随文件迁入与自动写回）。
> 已完成的迭代历史与开工核验详见 [version-history.md](doc/zh-cn/version-history.md) 与 [upstream.md](doc/zh-cn/upstream.md)；各平台实测证据见 [platform-notes.md](doc/zh-cn/platform-notes.md)；架构决策与文档索引见 [PLAN.md](PLAN.md)。本文件仅保留**尚未完成的外部环境/真机验收项**。

## 剩余待验收项（受实体设备、外部环境或上游 API 限制）

| 类别 | 待验收事项 | 当前状态 |
|---|---|---|
| 实体多机网络 | 两台以上实体 PC 的局域网（mDNS/UDP）及跨网联测，覆盖对等同步 `#19`–`#23` 全场景（含 Windows↔WSL2 真实空挂载点）与 `duplicate_cleanup` 墓碑传播 | 回环双向 TLS 集成测试与 WSL2 `peersync` `-race` 已通过；待实体多机实测 |
| 桌面真机视觉与交互 | Windows（含 `x64` 与 >100% DPI / IME）、macOS（Apple Silicon / Intel）与 Linux `x64` 实机窗口走查：真全屏视频播放与 `OnLeaveFullScreen`、重复清理页多宽度排版、托盘/菜单栏渲染与四语言换行 | `ui.NewTester` 无头单测及 GitHub Actions CI 已通过；待对应实体桌面复核 |
| Android 实体设备 | 手机、折叠屏与平板真机运行、实体摄像头 ZXing 扫码配对、真机生物识别解锁与长期后台漫游恢复 | Android 16 模拟器端到端联测与 16 KB 正式签名 APK/AAB 已通过；待 Android 真机 |
| 独显硬编与 Windows VMAF | NVIDIA `av1_nvenc`、Intel `av1_qsv`、AMD `av1_amf` 独显硬编，以及含 `libvmaf` 的 Windows FFmpeg 构建 | `libsvtav1`（macOS M1 + `libvmaf`、Windows ARM64 + SSIM）已通过；待对应独显硬件 |
| 外部 Fetch 线上源 | 在用户授权凭据与真实网络下核验各在线元数据来源的端到端请求 | 全部适配器及确定性 `httptest` 契约测试已通过；默认关闭并标注状态，待授权实网核验 |
| 发行渠道与公证 | macOS Apple Developer ID 公证与可选 Windows Authenticode 代码签名 | GitHub Actions 自动构建与发布已就绪；待配置签名/公证凭据 |
| 上游播放器轨道 API | 桌面内置播放器应用内多音轨/字幕轨切换菜单 | 待上游 `mygo/ui/video` 开放桌面轨道枚举/切换接口（Android Media3 已支持；桌面端暂经外部播放器交接） |
