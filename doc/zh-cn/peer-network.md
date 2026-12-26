# PC 节点互联、配对与按库授权

每台运行 Momo MyGo 的电脑在保持“本地优先、默认单机”的前提下，均可作为双向认证与加密的对等节点，与其他电脑及 Android 客户端安全互联。

## 远程访问默认关闭

- 新安装的节点默认 `RemoteAccessEnabled = false`：此时不绑定任何 `/peer/v1` 网络监听端口，`_mygo._tcp.local.` 局域网 mDNS 发现也完全静默。
- 手动开启**远程访问**后，节点才会绑定持久化系统动态分配的双向 TLS 1.3 `/peer/v1` TCP 端口（`MyGo-MediaCore/peer`，默认 `0.0.0.0:0`，首次分配后持久化至 `node.json` 并在端口冲突时自动重新分配，淘汰旧版固定 `:42891`）及标准共享 `_mygo._tcp.local.` mDNS（`224.0.0.251:5353`，淘汰私有 `42890/udp`）；关闭开关时发送 `TTL=0` mDNS 告别包并立即关闭两项监听。

## 协议 v2、双向 TLS 1.3 与证书指纹绑定

- **Ed25519 证书指纹绑定与统一 `4×4` MyGo `NodeID`**：每个节点在 SQLite 数据库之外独立生成持久化的 Ed25519 私钥（`peer_key.pem`，权限 `0600`）与自签名 X.509 v3 终端证书（`peer_cert.pem`），确保数据库快照绝不包含私钥。既有 32 位十六进制 `identity.NodeID` 数据库主键与 `paired_peers.cert_sha256` 证书指纹在升级后保持完全不变。在此基础上，节点通过 `MyGo-Network/nodeid` 对外提供统一的 64 位 `4×4` MyGo `NodeID`（如 `e4a9 1c08 7b3d 2f10`，在 Android 上支持经签名校验的同系应用双向共识与运行时热更新），通过 `X-MyGo-Node-ID`、`/pair`、`/ping` 与 `/catalog/manifest` 交换，并在建立连接时自动回填 `paired_peers.mygo_node_id`，无需重新配对。
- **三通道协同组网（`EasyTier MyGo` 组网助手、内置 EasyTier 与直连/局域网）**：
  - **通道 1 —— `EasyTier MyGo` 应用组网助手（默认 `UseAppAssistant = true`）**：以 `AppID: "com.yuanzhe.momomygo"`、`AppName: "Momo MyGo"`、`ServiceName: "momo"` 配置 `MyGo-MediaCore` 零轮询 `bridge.Manager`，向助手注册实际绑定的动态 mTLS 监听端口与非敏感发现元数据，按 `4×4` `NodeID` 在共享 **EasyTier** 与 **Tailscale** 网络中发现并解析对端（`peerdisc.Engine` + `GET /api/v1/peer/discover` + `EndpointSourceBridge`）；在用户态或 Android 非 VPN 共存 / 单应用绕过 VPN（`!CallerRouted`）模式下自动经助手 SOCKS5 拨号并在需要时接收入站流转发至 `peer.Server`，仅在活跃同步、下载或远端串流期间申请按需保活租约，Android 退入后台空闲 15 秒自动解绑进入 `BackgroundSuspend`（0% 后台耗电）。
  - **通道 2 —— 桌面端与 Android 内置无 TUN EasyTier（`MyGo-Network/etcores` + `peer/etffi_android` + `arbitrator`）**：桌面端、无界面主机与 Android 均支持添加、编辑、加入与移除独立 EasyTier 网络配置（仅写入密钥保存在系统钥匙串或 `0600` 回退文件中）。桌面端加入时按需下载校验 `easytier-core`（`v2.7.2`），Android 端直接通过进程内 `dlopen` 加载内置 16 KB 页对齐 `libeasytier_ffi.so`（`EasyTier v2.7.2`，`no_tun = true`，本地回环 SOCKS5 与入站 mTLS 白名单，零 `VpnService` 槽位冲突）。双端均通过 `peerdisc.FormatMeshHostname`（`momo-<16hex>-<4hexport>`）编码动态端口并自动发现组网内设备。当 `arbitrator` 检测到相同 `PublicNetID` 已在 `EasyTier MyGo` 中活跃时，自动暂停内置实例（`DelegatedToAssistant = true`，界面标记为**已由 EasyTier MyGo 接管**），助手断开 3 秒防抖后自动恢复。
  - **通道 3 —— 直连地址与 `_mygo._tcp.local.` 局域网 mDNS（与通道 1 / 2 始终共存）**：即使本机已连接 `EasyTier MyGo`，通道 3 仍始终广播干净的局域网 IP、`.local` mDNS 主机名、`_mygo._tcp.local.` 共享 mDNS 记录（`MyGo-Network/landisc`）以及通用 Tailscale / EasyTier 虚拟 IP 与完整域名（`100.x.y.z`、`10.x.y.z`、`<host>.<tailnet>.ts.net`、`<host>.et.net`，且排序高于 `*.mygo.internal`），确保运行独立 Tailscale、独立 EasyTier 或纯局域网的对端仍可通过鉴权双向 TLS 直接连通。
- **单次多地址配对、无效 TUN / 哨兵过滤、组网/mDNS 域名识别与三层优先选路**：`CreatePairingInvite` 生成 5 分钟有效、最多允许 5 次失败尝试的单次 6 位配对码，以及受二维码字节上限保护（`<= 340` 字节）的 `momo://pair?addr=...&addrs=...&node=...&fp=...&code=...` 配对链接（`PairWithPeer` 同时直接支持 `4×4` `NodeID` 与 `http(s)://`/`tcp://` URL，输入 `4×4` `NodeID` 时跨通道 1 / 2 / 3 触发 `ResolveNodeID` + `Refresh: true` 按需发现）；`POST /peer/v1/pair`、`GET /peer/v1/ping`、`GET /peer/v1/catalog/manifest` 与 `POST /peer/v1/device/endpoints` 持续同步完整的结构化 `AdvertisedEndpoints`。本机网卡采集委托给 `MyGo-Network/netaddr`（`v0.2.1`），直接剔除本地代理 TUN、`198.18.0.0/15` Fake-IP 段、Fusion 与组网 DNS 哨兵地址（`100.100.100.1`、`100.100.100.2`、`100.100.100.53`、`100.100.100.100`、`100.100.100.101`、`127.0.0.153`、`169.254.53.53`、`fd4d:7947:6f00::/48`）、Android 蜂窝网络 CGNAT（`rmnet`/`ccmni`）、本地化 Windows Hyper-V / 虚拟机 / 伪网卡（如 `vEthernet (默认交换机)`、`vSwitch`、`isatap`、`teredo`、`wan miniport`）以及裸 DNS 后缀（`et.net`、`<tailnet>.ts.net`、`mygo.internal`），并在升级旧库时自动清除历史残留的无效缓存地址；同时自动识别经本机核验的 mDNS（`<hostname>.local`）、Tailscale MagicDNS（`*.ts.net`）及 EasyTier MagicDNS（`*.et.net` / `*.mygo.internal`）。双向 TLS 拨号器会自动拒绝 Fake-IP 解析结果，并透明回退直查本机覆盖网络 DNS。对端地址同时启用手动与自动并严格按三层优先级裁决——**第一梯队**为访问方本地手动指定地址（`paired_peers.manual_addresses_json`，可通过 `PUT /api/v1/peers/{nodeID}/addresses` 的 `manualAddresses` 字段编辑）、**第二梯队**为对端设备自己分享的手动地址（`node.json` `PeerAdvertiseAddrs`，以 `peer_manual` 主动推送同步）、**第三梯队**为组网助手（`bridge`）、内置 EasyTier 及自动识别同步地址（`remote_endpoints_json`）——跨梯队无缝故障切换，并直接剔除本机 IP 碰撞或证书指纹不匹配的自动地址。
- **协议版本协商与长流超时控制**：`/pair` 与 `/ping` 协商 `PeerProtocolVersion = 2`、`deviceKind` 与首选 AV1 编码器（遇到旧版 v1 节点时自动将同步模式上限收敛为 `stream`）。媒体串流与分块文件拉取统一使用 `NewPinnedStreamingHTTPClient`（`http.Client.Timeout = 0`，仅限制 `TLSHandshakeTimeout` 与 `ResponseHeaderTimeout`，并对分块下载叠加单块上下文超时），避免长视频播放或大文件传输中途断流。
- **设备显示名称双向同步**：已鉴权的 `/peer/v1` 请求通过 `X-Momo-Display-Name` 请求头、`/ping`、目录清单以及 `POST /peer/v1/device/name` 双向同步经校验的 UTF-8 设备名称（1–64 个字符、无控制字符，使无监听端口的 Android 客户端也能在改名后即时推送给配对电脑）。未鉴权的局域网 UDP 广播包绝不会直接覆盖本地存储的设备名，仅在检测到名称变化时触发一次经双向 TLS 认证的 `ProbePeer` 复核。
- **对称解绑、撤销配对与重配对会话重置**：`RevokePeer` 先通过固定指纹双向 TLS 向在线对端发送尽力而为的 `POST /peer/v1/unpair` 通知以实现双端对称解绑，随后删除本机信任与按库授权、立即中断在途串流与传输、彻底清空该节点的远端索引、元数据缓存、封面缓存、待发送下载目标与离线缓存文件、裁剪孤立的 `sync_library_guards` 并消解陈旧同步任务，同时完整保留本机媒体库文件。已撤销节点的后续请求会收到结构化 `HTTP 403 {"error":"peer_revoked"}`；曾离线的对端在通过证书指纹钉扎校验的连接上收到 `peer_revoked` 后会自动清理失效配对并温和提示用户。重新配对（`POST /peer/v1/pair`）在双端均执行 `ResetPeerSessionOnPair`，强制重置残留同步权限与目录 / 同步 / 用户数据游标，确保双方对称回到干净的 `stream` 状态，同时保留本机手动覆盖地址。

## 按库权限隔离与 `/peer/v1` 路由

- **配对默认授权与显式双向同步**：设备配对后即自动对所有常规本地媒体库（排除内部 `<dataDir>/cache/offline` 离线缓存）开放串流（`stream`）、委托下载（`can_download`）、个人资料同步（`can_sync_userdata`）与桌面 AV1 算力协作（`can_av1`），直至移除设备（`RevokePeer`）。电脑节点在 `stream | sync` 间切换 `peer_library_permissions.sync_mode`（手机节点保持 `stream` 并拒绝 `sync`）；委托下载通过 `/peer/v1/downloads/*` 通信，从不向对端暴露任何 `aria2` 控制端口。
- **零 `root_path` 暴露**：任何 `/peer/v1` 接口均不返回宿主机的 `root_path`。`Stream` 串流类接口（`catalog/changes`、`metadata/browse`、`metadata/summaries`、`works/{mediaID}`、`search`、`files/{fileID}/stream`）既不返回 `root_path` 也不返回 `rel_path`；`Sync` 同步类接口仅传递相对于绑定媒体库根目录的 NFC 正斜杠相对路径 `relPath`，且文件字节始终仅凭 `FileID` 或 `SidecarPathHash` 传输。
- **熔断暂停状态返回**：当某个同步媒体库处于异常或删库保护暂停状态时，所有 `/peer/v1/sync/*` 路由对已授权或曾绑定节点返回携带脱敏 `GuardPayload` 的 `HTTP 423 Locked`（对未授权调用方仍返回 `HTTP 403`）。
- **对称同步路由表（`peersync.Engine.RegisterPeerRoutes`）**：

| 路由 | 权限要求 | 用途 |
|---|---|---|
| `POST /peer/v1/unpair` | 已配对 | 通知在线对端对称解除配对并清理缓存，同时完整保留双方本地媒体文件 |
| `GET /peer/v1/sync/libraries` | 已配对 | 列出当前节点已获授权的媒体库、`deleteRecoveryDays` 及关联的 `library_removed` 保护状态 |
| `POST /peer/v1/sync/libraries/{libraryID}/bind` | `sync` | 绑定 `sync_group_id` 与 `remoteLibraryId`（支持空库一侧自动进入合并） |
| `GET /peer/v1/sync/libraries/{libraryID}/policy` | `sync` | 获取剔除凭据后的按库 Fetch 覆盖规则、整理模板设置与媒体库级 AV1 策略 |
| `POST /peer/v1/sync/libraries/{libraryID}/fingerprint-index` | `sync` | 分页交换 `(size, fast_hash)` 与 AV1 衍生谱系清单（每页 `<= 1000`）及 `manifestHash` |
| `POST /peer/v1/sync/libraries/{libraryID}/hashes` | `sync` | 对候选匹配文件按需批量查询完整 SHA-256（每批 `<= 50`） |
| `GET /peer/v1/sync/libraries/{libraryID}/files/changes` | `sync` | 增量拉取文件、删除墓碑与伴随文件变更流（每页 `<= 500`，NFC 正斜杠 `relPath`） |
| `GET /peer/v1/sync/files/{fileID}/download` | `sync` | 支持断点续传的 `Range` 文件下载（附带 `X-Momo-SHA256`、`X-Momo-Size`、`X-Momo-Sync-File-ID`） |
| `GET /peer/v1/sync/libraries/{libraryID}/sidecars/{sidecarHash}` | `sync` | 按 `SidecarPathHash` 下载受根目录边界保护的伴随文件 |
| `GET /peer/v1/sync/libraries/{libraryID}/metadata/changes` | `sync` | 增量拉取作品（`<= 200`）、实体与别名、字段修订号、字段锁、版本及共享待审核项 |
| `GET /peer/v1/sync/assets/{assetName}?libraryId={lid}` | `stream` 或 `sync` | 下载指定媒体库引用的封面、人物头像与厂家标志（拒绝 `peer-*` 二次缓存文件） |
| `POST /peer/v1/sync/notify` | 已配对 | 发送轻量唤醒通知以触发对端执行一次增量拉取 |
| `POST /peer/v1/sync/guard` | 已配对 | 主动推送媒体库的 `paused`、`resumed` 或 `unlinked` 保护状态变更 |
| `POST /peer/v1/sync/requests` 与 `/requests/{requestID}/{accept,decline,cancel}` | 已配对 | 电脑间持久化媒体库绑定请求握手、接收方媒体库选择、可重试投递与取消请求 |
| `POST /peer/v1/sync/libraries/{libraryID}/initial-sync/apply` | `sync` | 校验 `planHash`（漂移返回 `409 plan_stale`，熔断中返回 `423`）并应用选定的首次同步策略 |
