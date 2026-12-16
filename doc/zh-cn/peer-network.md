# PC 节点互联、配对与细粒度授权

工作流 05 使每台 Momo MyGo PC 节点在保持本地优先默认行为的同时，具备相互认证、加密的对等互联能力。

## 默认关闭远程访问

- 每个新节点启动时 `RemoteAccessEnabled = false`。关闭状态下不监听对等网络端口，且局域网 UDP 发现完全静默。
- 开启远程访问后启动节点的双向 TLS 1.3 `/peer/v1` HTTPS 服务（`internal/peer`）及可选 UDP 局域网发现（默认端口 `42890`）；关闭时立即停止两者。

## 双向 TLS 1.3 与 Ed25519 证书指纹固定

- 每个节点在 SQLite 数据库之外生成持久化的 Ed25519 密钥对与自签名 X.509 v3 证书（`0600` 权限的 `peer_key.pem` 与 `peer_cert.pem`），确保数据库快照永不携带私钥。
- **零明文对等令牌**：`paired_peers`（`media.db` 迁移 `5`）仅保存对端证书的公开 SHA-256 指纹（`cert_sha256`）。
- **一次性配对**：`CreatePairingInvite` 生成 5 分钟有效的一次性 6 位配对码与 `momo://pair?addr=...&node=...&fp=...&code=...` 链接，连续 5 次输错自动作废。`POST /peer/v1/pair` 通过基于双方 TLS 证书 DER 的 HMAC-SHA256 绑定配对码，拒绝中间人指纹不匹配。
- **立即撤销**：`RevokePeer` 删除 `paired_peers` 与 `peer_library_permissions`，清除其全部 `catalog_entries`、`peer_cursors`、`peer_metadata_cache` 及本地 `peer-<nodeID>-*` 封面缓存，并使后续双向 TLS 请求立即返回 `HTTP 403`。

## 按库、按操作授权

- `peer_library_permissions` 对每个 `(node_id, library_id)` 默认拒绝全部权限，按六项能力独立授权：`浏览`、`播放`、`编辑`、`备份`、`AV1`、`文件`。
- 未共享的私有媒体库绝不向任何对端暴露索引、元数据或 `FileID` 串流。
