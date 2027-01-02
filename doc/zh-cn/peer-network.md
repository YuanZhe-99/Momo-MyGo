# PC 节点互联、配对与按库授权

每台运行 Momo MyGo 的电脑在保持“本地优先、默认单机”的前提下，均可作为双向认证与加密的对等节点，与其他电脑及 Android 客户端安全互联。

## 远程访问默认关闭

- 新安装的节点默认 `RemoteAccessEnabled = false`：此时不绑定任何 `/peer/v1` 网络监听端口，`_mygo._tcp.local.` 局域网 mDNS 发现也完全静默。
- `Node.SetRemoteAccess` 先占用 TCP 端口，再发布监听地址。端口 `0` 表示由系统分配。节点将实际端口保存到 `node.json`，重启时优先复用，若被占用则另选。绑定或保存失败时保留原有监听。若局域网发现启动失败，仍可通过地址连接新监听。`RemoteAccessError` 标明失败阶段。关闭远程访问会作废邀请、停止发现，并在限定时间内关闭监听。

### 三个发现通道与端点优先级

1. **组网助手**（`assistant`）复用 EasyTier MyGo 的 EasyTier 和 Tailscale 共享网络。服务注册实际监听端口。调用方无法直接路由时，助手可代理出站连接，并将入站连接转交给相同的 TLS 校验流程。
2. **内置 EasyTier**（`easytier`）在电脑上通过 `easytier-core`、在 Android 上通过 `libeasytier_ffi.so` 运行用户态网络。助手中已运行的同一网络可接管相应配置。仅保存配置无法判断网络是否可达。
3. **直连与局域网**使用手动地址、符合条件的网卡地址和 `_mygo._tcp.local.` DNS-SD（UDP 5353）。局域网卡片来源为 `lan`。端点过滤会排除代理 TUN、虚拟机及容器网桥、蜂窝接口、合成地址、DNS 哨兵地址与裸域后缀。主机名和广播记录仅提供候选地址。

拨号优先级与通道编号相互独立。`PeerCandidates` 依次尝试本机手动指定的地址、对端分享的手动地址、自动发现的路径。向 `PUT /api/v1/peers/{nodeID}/addresses` 传入 `manualAddresses` 只修改本机优先地址，空列表可清除。规范化地址须保留区分大小写的公共 `networkId`。不同网络中的同一地址和端口可能指向不同设备。`WithPeerEndpoint` 将代理选择、DNS 和连接复用限定在所选路径内。不能仅凭共用的 MyGo ID 合并应用身份或跨路径套用指纹。

### 被动快照与主动解析

`NetworkStatus`、发现卡片和本机地址通告读取现有观测记录，不会刷新观测时间或主动查询 DNS 来补充名称。`RefreshLocalEndpoints` 重建本机通告，`RefreshDiscovery` 在限定时间内主动探测候选设备。`ResolvePeerEndpoints(nil, …)` 仅读取快照。连接时可在所选网络内解析主机名，失败后由 `ResolveAfterFailure` 查找尚未尝试的路径。路由变化会使在途查询失效。常规发现、通告与拨号均不做 PTR 反查。只有显式诊断 `EnrichPeerEndpointsByLocalPTR` 才反查名称，并要求正向解析结果与原地址相符。

## 协议 v2、双向 TLS 1.3 与证书指纹绑定

配对码到期、已使用、被替换或监听发生变化时，配对窗口会清除旧配对码及二维码。重新打开窗口即可获取当前邀请。自动保存的 `.local` 地址需要匹配仍然有效的局域网服务记录，手填域名保留正常解析。设备更换端口后，客户端可从所选网络恢复地址，并在保存新路径前验证原配对证书。

每个安装实例在 SQLite 之外持久保存自签名 Ed25519 证书和私钥。应用实例 `nodeId`、设备共享的 `4×4` 标识 `mygoNodeId` 和 DER 证书的 SHA-256 指纹各有用途。名称和平台仅供辨认。已配对请求校验绑定的证书及操作授权。`/pair` 与 `/ping` 协商协议和设备类型。长串流限制握手和等待响应头的时间，不为整个响应体设置统一超时。

`CreatePairingInvite` 签发一次性六位码，有效期最长五分钟。二维码 URI 包含按优先级排列的地址、应用实例 ID、指纹和配对码，在 340 字节限制内可附带设备 ID `mg`。使用成功、输错五次、重新签发、过期或撤换监听都会使邀请失效。桌面端展示或复制前检查 `InviteActive`，并通过 `OnInvalidated` 清除二维码位图和可复制内容。之前复制出的文本仍须保密。

从发现卡片配对时，分两次调用需鉴权的本机回环接口 `POST /api/v1/peers/pair`。

1. 传入 `preview=true` 和 `intent`，不带配对码。从同一条观测记录复制 `source`、`nodeId`、`mygoNodeId`、`certSha256` 和 `networkId`，`addresses` 只放该记录的 `peerAddr`。局域网省略网络 ID，助手和内置网络必须提供。`PreviewPairing` 允许指纹缺失或仅有 16 位十六进制前缀，并通过 TLS 获取实际身份和完整指纹。
2. 与可信邀请核对后，关闭预览并提交返回的 `intent` 和 `code`。不要在 `intent` 外同时传旧格式的地址或指纹。对发现的目标，`PairWithIntent` 要求应用实例 ID 和完整的 64 位十六进制指纹。只有只读探测可以并发，配对码仅在选中的 TLS 连接上提交一次，双方证明均绑定两端证书。解析、探测和提交共用 18 秒时限。身份不符须重新选择，提交结果不明时先查看已配对列表再决定是否重试。

`PairWithPeer` 单独处理完整邀请 URI、手动地址、URL 与 MyGo ID。保留完整邀请才能保留其中的身份约束。单独输入地址无法预先指定证书。

Android 应用首次显示、回到前台、完成配对或发现可用路径时，会主动连接已配对的电脑。若已关闭入站访问和局域网广播，主动连接不会将其打开。手机最多同时向四台电脑请求目录。连接期间，媒体库先显示本机内容和缓存条目，每收到一台电脑的授权目录就刷新一次。状态条会显示正在连接、正在更新或暂时连不上。下拉刷新可加入正在进行的请求，或提前重试。手机遵守电脑返回的 `Retry-After`，短暂重试最多两次后恢复常规维护。应用退到后台时会取消例行重连，正在传输的任务保留独立的网络租约。

`RevokePeer` 尝试通过已鉴权的 `/peer/v1/unpair` 通知对端，移除信任并清理受保护缓存与待处理下载委托，保留本地媒体库文件。间接收到 `403 peer_revoked` 时会另行发起证书钉扎探测，只有明确确认当前配对已撤销才会移除。重新配对会将同步状态重置为 `stream`，即使证书相同，旧会话迟到的结果也会失效。

- **设备显示名称双向同步**：已鉴权的 `/peer/v1` 请求通过 `X-Momo-Display-Name` 请求头、`/ping`、目录清单以及 `POST /peer/v1/device/name` 双向同步经校验的 UTF-8 设备名称（1–64 个字符、无控制字符，使无监听端口的 Android 客户端也能在改名后即时推送给配对电脑）。未鉴权的局域网 UDP 广播包绝不会直接覆盖本地存储的设备名，仅在检测到名称变化时触发一次经双向 TLS 认证的 `ProbePeer` 复核。

## 按库权限隔离与 `/peer/v1` 路由

- **配对默认授权与显式双向同步**：设备配对后即自动对所有常规本地媒体库（排除内部 `<dataDir>/cache/offline` 离线缓存）开放串流（`stream`）、委托下载（`can_download`）、个人资料同步（`can_sync_userdata`）与桌面 AV1 算力协作（`can_av1`），直至移除设备（`RevokePeer`）。电脑节点在 `stream | sync` 间切换 `peer_library_permissions.sync_mode`（手机节点保持 `stream` 并拒绝 `sync`）；委托下载通过 `/peer/v1/downloads/*` 通信，从不向对端暴露任何 `aria2` 控制端口。
- **零 `root_path` 暴露**：任何 `/peer/v1` 接口均不返回宿主机的 `root_path`。`Stream` 串流类接口（`catalog/changes`、`metadata/browse`、`metadata/summaries`、`works/{mediaID}`、`search`、`files/{fileID}/stream`）既不返回 `root_path` 也不返回 `rel_path`；`Sync` 同步类接口仅传递相对于绑定媒体库根目录的 NFC 正斜杠相对路径 `relPath`，且文件字节始终仅凭 `FileID` 或 `SidecarPathHash` 传输。
- **熔断暂停状态返回**：当某个同步媒体库处于异常或删库保护暂停状态时，所有 `/peer/v1/sync/*` 路由对已授权或曾绑定节点返回携带脱敏 `GuardPayload` 的 `HTTP 423 Locked`（对未授权调用方仍返回 `HTTP 403`）。
- **个人数据**。`backup.RegisterPeerRoutesWithNotify` 在固定证书指纹的双向 TLS 监听器上注册[个人数据接口](backup-and-sync.md#用户数据操作日志同步)。两个接口都要求当前配对有效且具有 `can_sync_userdata` 授权，缺少授权时返回 HTTP 403。配对被撤销或替换后，旧响应无法提交重放结果或推进该配对的游标。在线收藏无需绑定媒体库即可同步。
- **兼容性**。推送响应中的 `onlineFavorites: true` 表示接收方支持 `online_favorite`。旧版设备仍可处理其他操作。若响应中没有该标记，即使对端确认收到整页，发送方也会保留首条在线收藏操作以便重试。

| 路由 | 权限要求 | 用途 |
|---|---|---|
| `POST /peer/v1/unpair` | 已配对 | 通知在线对端对称解除配对并清理缓存，同时完整保留双方本地媒体文件 |
| `GET /peer/v1/userdata/ops` | `can_sync_userdata` | 按 `afterSeq`、`permVersion` 和 `limit` 分页拉取已授权操作，每页默认 500 条，最多 1,000 条 |
| `POST /peer/v1/userdata/push` | `can_sync_userdata` | 应用已授权操作，返回 `applied`、`rejected` 和 `onlineFavorites` |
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
