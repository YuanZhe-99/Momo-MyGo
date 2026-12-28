# Momo MyGo Roadmap

> 截至 2026-12-24，PC 工作流 01–10、Android 工作流 11–16 和 2026-12-17 修订项 `#1–#24` 均已实现并合入。`v0.2.0` 引入下载中心，`v0.2.1` 提供独立下载入口、统一下载设置和桌面宽窗居中，`v0.2.2` 提供移动端重连、媒体库视图筛选排序与播放手势，`v0.2.3` 修复 Android 和桌面播放时自动息屏，`v0.2.4` 增加带接收方媒体库选择的显式同步请求流程，`v0.2.5` 增加双向同步实时传输进度追踪与断点续传修复，`v0.2.6` 简化配对默认权限、修复同步发起失败卡住与 Windows NVENC/AMF AV1 编码器探测并自动保留最多 7 份本地更新快照，`v0.2.7` 增加桌面端一键托管安装 FFmpeg 9.1、自定义路径与跨平台自动探测、AV1 优化页缺失指引与可展开探测详情，并补全 `momo-diagnostics.json` 脱敏 FFmpeg 与编码器诊断导出，`v0.2.8` 增加无效代理 TUN 与虚拟网桥过滤、mDNS/Tailscale/EasyTier 域名自动识别与 Fake-IP 穿透、本机对外分享手动地址与访问方本地手动地址三层优先同步及设备页双区地址管理。当前发行版见 [GitHub Releases](https://github.com/YuanZhe-99/Momo-MyGo/releases/latest)。
> 已完成的迭代和上游核验见[版本历史](doc/zh-cn/version-history.md)与[上游说明](doc/zh-cn/upstream.md)。各平台实测证据见[平台记录](doc/zh-cn/platform-notes.md)，架构决策见 [PLAN.md](PLAN.md)。下表列出仍缺的功能及需要外部环境的验收项目。

## 尚未实现的功能

- Linux 暂不启用内嵌网站播放器和网页渲染。待能按需使用 WebKitGTK 且不影响未安装该组件的用户后，验证临时会话、网页播放和浏览器回退。
- Android 暂不共用默认 WebView 数据目录。待 MyGo 支持独立临时会话后，在真机验证跨站 Cookie 隔离、锁定和后台清理、系统返回与折叠屏切换。两个平台当前均直接读取影片页，必要时由系统浏览器接管播放。详见[平台说明](doc/zh-cn/platform-notes.md)。

桌面内置播放器还不能直接枚举和切换多音轨、字幕轨。已核对 MyGo `v1.0.0-beta.17` 的 `ui.VideoPlayer` 公开接口，仍缺少相应能力。桌面可交给外部播放器，Android 已通过 Media3 提供轨道选择。

## 尚未完成的验收与发布配置

| 类别 | 待验收事项 | 当前状态 |
|---|---|---|
| 实体多机网络 | 两台以上实体 PC 的局域网（mDNS/UDP）及跨网联测，覆盖对等同步 `#19`–`#23` 全场景（含 Windows↔WSL2 真实空挂载点）与 `duplicate_cleanup` 墓碑传播 | 已通过同机双进程、双向 TLS、隔离网络配对下载和 WSL2 竞态测试，仍需实体多机实测 |
| 桌面真机视觉与交互 | Windows（含 `x64` 与 >100% DPI / IME）、macOS（Apple Silicon / Intel）与 Linux `x64` 实机窗口走查：真全屏视频播放与 `OnLeaveFullScreen`、重复清理页多宽度排版、托盘/菜单栏渲染与四语言换行 | `ui.NewTester` 无头单测及 GitHub Actions CI 已通过；待对应实体桌面复核 |
| Android 实体设备 | 手机、折叠屏与平板真机运行、实体摄像头 ZXing 扫码配对、真机生物识别解锁与长期后台漫游恢复 | Android 16 模拟器端到端联测与 16 KB 正式签名 APK/AAB 已通过；待 Android 真机 |
| 独显硬编与 Windows VMAF | NVIDIA `av1_nvenc`、Intel `av1_qsv`、AMD `av1_amf` 独显硬编，以及含 `libvmaf` 的 Windows FFmpeg 构建 | `libsvtav1`（macOS M1 + `libvmaf`、Windows ARM64 + SSIM）与模拟 FFmpeg 的 Windows NVENC/AMF 探测回归测试已通过；待对应独显实体硬件验证 |
| 外部 Fetch 线上源 | 在用户授权凭据与真实网络下核验各在线元数据来源的端到端请求 | 全部适配器及确定性 `httptest` 契约测试已通过；默认关闭并标注状态，待授权实网核验 |
| 发行渠道与公证 | macOS Apple Developer ID 公证与可选 Windows Authenticode 代码签名 | GitHub Actions 自动构建与发布已就绪；待配置签名/公证凭据 |
