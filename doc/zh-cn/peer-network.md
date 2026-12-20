# PC 节点互联、配对与授权

每个节点和媒体库的[下载授权](downloads.md)初始关闭。已认证的节点通过 `/peer/v1/downloads/` 管理自己的请求。不会向节点公布 aria2 控制端口。

每台 Momo MyGo PC 节点都是经过认证与加密的对等端，可与其他 PC 和 Android 客户端配对，同时保持本地优先默认行为。

## 远程访问默认关闭

- 每个新节点启动时 `RemoteAccessEnabled = false`。关闭期间不监听任何网络接口，UDP 局域网发现保持静默。
- 开启远程访问后启动双向 TLS 1.3 `/peer/v1` HTTPS 服务（`MyGo-MediaCore/peer`）与可选 UDP 局域网发现（`DefaultDiscoveryPort = 42890`）。关闭后立即停止两者。

## 协议 v2、双向 TLS 1.3 与证书固定

- **Ed25519 证书固定：** 每个节点在 SQLite 外部生成持久 Ed25519 密钥对与自签名 X.509 v3 证书（`peer_key.pem` 权限 `0600` + `peer_cert.pem`），确保数据库快照绝不携带私钥。`paired_peers` 仅保存对端 SHA-256 证书指纹（`cert_sha256`）与 `device_kind`（`desktop` / `mobile`，对 `android%`/`ios%` 按 `platform` 回填）。
- **协议版本 2（`PeerProtocolVersion = 2`）：** `/pair` 与 `/ping`（`PingPeerInfo`）协商 `deviceKind` 与 `preferredAv1Encoder`。与 v1 节点通信时，`EffectiveSyncModeForProtocol` 自动将 `sync` 限制为 `stream`。`PeerSelfPermissions` 返回 `protocolVersion` 与 `libraryNames`，绝不暴露 `root_path`。
- **一次性多地址配对与故障切换：** `CreatePairingInvite` 生成 6 位一次性配对码（5 分钟 TTL）与 `momo://pair?addr=...&addrs=...&node=...&fp=...&code=...` URI，最多内嵌 6 个通告地址（优先用户经 `Node.SetPeerAdvertiseAddrs` / `PUT /api/v1/peers/advertise-addrs` 配置的 `NodeConfig.PeerAdvertiseAddrs`，其次在绑定 `0.0.0.0`/`::` 时自动识别所有已启用 IPv4 接口，覆盖 RFC 1918 局域网、EasyTier、Tailscale `100.64.0.0/10` 与公网 IP）。连续 5 次失败自动作废。`POST /peer/v1/pair` 通过 HMAC-SHA256（`clientCertDER || serverCertDER`）将配对码绑定至双方 TLS 叶子证书并交换 `peerAddrs`。`PairWithPeer` / `PairWithPeerAddrs` 与 `PingPeerInfo` 并行探测候选地址（省略端口默认补 `42891`），将连通的 `address` 与合并后的全部地址持久化至 `paired_peers.addresses_json`（`media.db` **v14**；桌面与移动端均可通过 `Node.SetPeerAddresses` / `PUT /api/v1/peers/{nodeID}/addresses` 编辑）。`TouchPeerSeen` 以合并而非覆盖的方式保留已存地址；`ProbePeer`、`SyncPeer` 与 `ResolvePlaybackSourcesWithCaps` 在主地址不可达时自动切换并提升可用的备用地址。
- **流式 HTTP 客户端超时：** `NewPinnedStreamingHTTPClient` 创建 `http.Client.Timeout = 0` 的固定证书双向 TLS 客户端（避免 `NewPinnedHTTPClient` 默认 10 秒整请求超时中断长视频播放或多 GB 下载），仅限制 `TLSHandshakeTimeout`（10 秒）与 `ResponseHeaderTimeout`（默认 30 秒）。`SyncClient.DownloadSyncFileRange` 为每个分块额外施加 60 秒 `context.WithTimeout` 并在关闭响应体时取消。
- **双向设备名称同步：** 已鉴权的 `/peer/v1` 中间件（`requirePeer`）双向读写经 URL 查询转义的 UTF-8 请求/响应头 `X-Momo-Display-Name`（由 `peer.ValidateDisplayName` 校验：1–64 个字符且不含控制字符），同时新增 `POST /peer/v1/device/name`（`peer.AnnounceDisplayName`，旧版对端返回 HTTP 404 时映射为 `ErrEndpointUnsupported`），使节点（包括不开启监听端口的移动端瘦客户端）在改名后可立即向所有可达对端推送新名称并在同一响应中获知对端当前名称。`Node.SetDisplayName` 与 `Node.Open` 会触发受跟踪的后台通告；`CatalogManifestResponse`（`FetchCatalogManifestWithName`）与 `PingPeerInfoWithName`（`ProbePeer`、`SyncPeer`、播放故障切换）均双向交换名称，确保离线期间的改名在下次连上时自动收敛；`RefreshPeerAddresses` 在匹配证书指纹的局域网发现广播显示名称变化时，会调度一次经双向 TLS 认证的 `ProbePeer`（绝不盲信未认证的原始 UDP 载荷）。
- **撤销授权：** `RevokePeer` 删除 `paired_peers` 与 `peer_library_permissions`，取消活动串流/传输，清理 `catalog_entries`、`peer_cursors`、`peer_metadata_cache`、同步游标与 `peer-<nodeID>-*` 封面缓存，并立即以 `HTTP 403` 拒绝后续握手。

## 按库授权与 `/peer/v1/sync/*` 路由

- `peer_library_permissions` 按 `(node_id, library_id)` 实施默认拒绝授权，覆盖 `Browse`、`Play`、`Edit`、`Backup`、`AV1`、`Files` 以及 `sync_mode`（`off | stream | sync`）、`remote_library_id`、`sync_group_id` 与 `can_sync`。`media.db` v10 迁移仅在 `can_browse = 1 OR can_play = 1` 时回填 `stream`，绝不自动开启 `sync`。
- **零 `root_path` 暴露：** 任何 `/peer/v1` 路由均不返回对端 `root_path`。`Stream` 接口既不暴露 `root_path` 也不暴露 `rel_path`；`Sync` 接口仅携带相对于绑定库根目录的规范化 NFC 正斜杠 `relPath`，文件字节始终按 `FileID` 或 `SidecarPathHash` 传输。
- **`423 Locked` 暂停保护：** 当媒体库存在活动的 `sync_library_guards` 暂停标记（`#21`）时，所有 `/peer/v1/sync/*` 库与下载路由对已授权或快照内对端返回带 `GuardPayload` 的 `HTTP 423 Locked`（陌生节点返回 `403`）。
- **`peersync.Engine.RegisterPeerRoutes` 挂载 13 条双向 TLS 路由：**

| 路由 | 鉴权门槛 | 用途 |
|---|---|---|
| `GET /peer/v1/sync/libraries` | 已配对 | 列出已授权媒体库、`deleteRecoveryDays`，以及面向 `peer_bindings_json` 调用方的 `library_removed` 保护项 |
| `POST /peer/v1/sync/libraries/{libraryID}/bind` | `sync` | 绑定 `sync_group_id` / `remoteLibraryId`（接收 `callerEmpty` 以支持空库自动合并） |
| `GET /peer/v1/sync/libraries/{libraryID}/policy` | `sync` | 无凭据的库级 Fetch 覆盖与纯库级优化器策略 |
| `POST /peer/v1/sync/libraries/{libraryID}/fingerprint-index` | `sync` | 分页 `(size, fast_hash)` + AV1 谱系清单（`<= 1000`）与 `manifestHash` |
| `POST /peer/v1/sync/libraries/{libraryID}/hashes` | `sync` | 批量懒计算全量 SHA-256 查询（`<= 50`） |
| `GET /peer/v1/sync/libraries/{libraryID}/files/changes` | `sync` | 合并的文件、墓碑与伴随文件变更（`<= 500`，NFC 正斜杠 `relPath`） |
| `GET /peer/v1/sync/files/{fileID}/download` | `sync` | `Range` / `http.ServeContent`，附带 `X-Momo-SHA256`、`X-Momo-Size`、`X-Momo-Sync-File-ID` |
| `GET /peer/v1/sync/libraries/{libraryID}/sidecars/{sidecarHash}` | `sync` | 按 `SidecarPathHash` 下载伴随文件并经 `PathWithinRoot` 校验 |
| `GET /peer/v1/sync/libraries/{libraryID}/metadata/changes` | `sync` | 作品（`<= 200`）、按名称与别名表示的实体、`fieldRevs`、`fieldLocks`、`editions` 与 `reviewItems`（排除 `sync_path_conflict`） |
| `GET /peer/v1/sync/assets/{assetName}?libraryId={lid}` | `stream` 或 `sync` | 封面/头像下载（拒绝 `peer-*`，要求在 `libraryId` 中被引用） |
| `POST /peer/v1/sync/notify` | 已配对 | 触发拉取周期的唤醒通知 |
| `POST /peer/v1/sync/guard` | 已配对 | 推送 `paused` / `resumed` / `unlinked` 保护状态（`#21`） |
| `POST /peer/v1/sync/libraries/{libraryID}/initial-sync/apply` | `sync` | 应用规范化 `{initialMode, baselineNodeId, encodeDiffPolicy, encodeWinnerNodeId}` 计划（漂移返回 `409 plan_stale`，暂停返回 `423`） |
