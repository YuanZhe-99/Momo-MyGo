package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/YuanZhe-99/Momo-MyGo/internal/backup"
	"github.com/YuanZhe-99/Momo-MyGo/internal/config"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// PeerOverview combines paired peers, per-library permissions, discovered LAN
// nodes, and this node's active peer listener address.
type PeerOverview struct {
	RemoteAccessEnabled bool                                                `json:"remoteAccessEnabled"`
	PeerListenAddr      string                                              `json:"peerListenAddr"`
	CertSHA256          string                                              `json:"certSha256"`
	Paired              []storage.PairedPeer                                `json:"paired"`
	Permissions         map[identity.NodeID][]storage.PeerLibraryPermission `json:"permissions"`
	Discovered          []peer.DiscoveredPeer                               `json:"discovered"`
}

// PeerListenAddr returns the active mTLS peer listener address (empty when
// RemoteAccessEnabled is false).
func (n *Node) PeerListenAddr() string {
	if n.peerSrv == nil {
		return ""
	}
	return n.peerSrv.Addr()
}

// ErrInvalidDisplayName is returned when a requested local device name is
// empty, contains control characters, or exceeds 64 runes.
var ErrInvalidDisplayName = errors.New("core: invalid device display name")

// SetDisplayName updates and persists this device's display name in node.json,
// immediately propagating it to the active peer server and LAN discovery.
// Inputs: ctx (unused, reserved for parity) and name.
// Returns: ErrInvalidDisplayName on invalid input, or any config persistence error.
func (n *Node) SetDisplayName(_ context.Context, name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" || utf8.RuneCountInString(clean) > 64 {
		return ErrInvalidDisplayName
	}
	for _, r := range clean {
		if unicode.IsControl(r) {
			return ErrInvalidDisplayName
		}
	}
	n.mu.Lock()
	cfg := n.cfg
	if cfg.DisplayName == clean {
		n.mu.Unlock()
		return nil
	}
	cfg.DisplayName = clean
	if err := config.Save(n.dir, cfg); err != nil {
		n.mu.Unlock()
		return err
	}
	n.cfg = cfg
	n.mu.Unlock()
	if n.peerSrv != nil {
		n.peerSrv.SetDisplayName(clean)
	}
	if n.discovery != nil {
		n.discovery.SetDisplayName(clean)
	}
	n.notify()
	return nil
}

// PeerIdentity returns this node's Ed25519 TLS identity.
func (n *Node) PeerIdentity() peer.Identity { return n.peerID }

// SetRemoteAccess enables or disables incoming mTLS peer connections and LAN
// discovery, persisting RemoteAccessEnabled and PeerListenAddr to node.json.
func (n *Node) SetRemoteAccess(ctx context.Context, enabled bool, listenAddr string) error {
	n.mu.Lock()
	cfg := n.cfg
	prevAddr := cfg.PeerListenAddr
	if strings.TrimSpace(listenAddr) != "" {
		cfg.PeerListenAddr = strings.TrimSpace(listenAddr)
	}
	if cfg.PeerListenAddr == "" {
		cfg.PeerListenAddr = config.DefaultPeerListenAddr
	}
	cfg.RemoteAccessEnabled = enabled
	if err := config.Save(n.dir, cfg); err != nil {
		n.mu.Unlock()
		return err
	}
	n.cfg = cfg
	n.mu.Unlock()

	if enabled {
		if prevAddr != cfg.PeerListenAddr && n.peerSrv.Running() {
			shutCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_ = n.peerSrv.Stop(shutCtx)
			cancel()
		}
		if err := n.peerSrv.Start(cfg.PeerListenAddr); err != nil {
			return err
		}
		_ = n.discovery.Start(ctx)
	} else {
		n.discovery.Stop()
		shutCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_ = n.peerSrv.Stop(shutCtx)
		cancel()
	}
	n.notify()
	return nil
}

// CreatePairingInvite issues a single-use 6-digit pairing code and QR URI.
func (n *Node) CreatePairingInvite(_ context.Context) (peer.PairingInvite, error) {
	return n.peerSrv.IssuePairingInvite(5 * time.Minute)
}

// PairWithPeer connects to a remote Momo MyGo node over TLS 1.3 using its
// address, 6-digit single-use code, and optional pinned SHA-256 fingerprint.
func (n *Node) PairWithPeer(ctx context.Context, addr, code, expectedCertSHA256 string) (storage.PairedPeer, error) {
	if uAddr, uFP, uCode, ok := peer.ParsePairingURI(addr); ok {
		addr, expectedCertSHA256, code = uAddr, uFP, uCode
	}
	cfg := n.Config()
	rec, err := peer.PairWithPeer(ctx, n.peerID, cfg.DisplayName, n.PeerListenAddr(), addr, code, expectedCertSHA256)
	if err != nil {
		return storage.PairedPeer{}, err
	}
	if err := n.store.UpsertPairedPeer(ctx, rec); err != nil {
		return storage.PairedPeer{}, err
	}
	n.notify()
	return rec, nil
}

// ListPeers returns paired nodes, their per-library permissions, and nearby
// discovered LAN nodes.
func (n *Node) ListPeers(ctx context.Context) (PeerOverview, error) {
	paired, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return PeerOverview{}, err
	}
	perms := make(map[identity.NodeID][]storage.PeerLibraryPermission, len(paired))
	for _, p := range paired {
		list, _ := n.store.ListPeerLibraryPermissions(ctx, p.NodeID)
		perms[p.NodeID] = list
	}
	var disc []peer.DiscoveredPeer
	if n.discovery != nil && n.Config().RemoteAccessEnabled {
		disc = n.discovery.List()
	}
	return PeerOverview{
		RemoteAccessEnabled: n.Config().RemoteAccessEnabled,
		PeerListenAddr:      n.PeerListenAddr(),
		CertSHA256:          n.peerID.CertSHA256,
		Paired:              paired,
		Permissions:         perms,
		Discovered:          disc,
	}, nil
}

// SetPeerLibraryPermission updates per-library, per-operation authorization for
// a paired peer node.
func (n *Node) SetPeerLibraryPermission(ctx context.Context, perm storage.PeerLibraryPermission) error {
	if err := n.store.SetPeerLibraryPermission(ctx, perm); err != nil {
		return err
	}
	n.notify()
	return nil
}

// SetPeerUserdataPermission toggles the independent user-data sync grant for
// peerNodeID (deny-by-default).
func (n *Node) SetPeerUserdataPermission(ctx context.Context, peerNodeID identity.NodeID, allowed bool) error {
	if err := n.store.SetPeerUserdataPermission(ctx, peerNodeID, allowed); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ProbePeer tests live mTLS connectivity to peerNodeID and updates its online state and RTT.
func (n *Node) ProbePeer(ctx context.Context, peerNodeID identity.NodeID) (int, error) {
	rec, err := n.store.GetPairedPeer(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}
	info, err := peer.PingPeerInfo(ctx, n.peerID, rec)
	if err != nil {
		_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
		n.notify()
		return 0, err
	}
	_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
	if dn := strings.TrimSpace(info.DisplayName); dn != "" && dn != rec.DisplayName {
		_ = n.store.UpdatePeerDisplayName(ctx, peerNodeID, dn)
	}
	_ = n.store.SetPeerRTT(ctx, peerNodeID, info.RTTMs)
	n.setPeerRTTTime(peerNodeID, n.clock().UTC())
	_ = n.store.SetPeerOnline(ctx, peerNodeID, true)
	n.notify()
	return info.RTTMs, nil
}

// RevokePeer removes trust for peerNodeID, purges all of its catalog entries,
// cursors, cached remote metadata, active stream tickets, cached peer cover
// assets (both in assets/ and cache/covers/), offline cache files originating
// from peerNodeID, and orphaned peer-originated user data.
func (n *Node) RevokePeer(ctx context.Context, peerNodeID identity.NodeID) error {
	if n.peersync != nil {
		n.peersync.OnPeerRevoked(ctx, peerNodeID)
	}
	if cachedFiles, err := n.store.DeleteOfflineCacheFilesForOrigin(ctx, peerNodeID); err == nil {
		for _, pair := range cachedFiles {
			parts := strings.SplitN(pair, "\x00", 2)
			if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				_ = os.Remove(filepath.Join(parts[0], filepath.FromSlash(parts[1])))
			}
		}
	}
	if err := n.store.RemovePairedPeer(ctx, peerNodeID); err != nil {
		return err
	}
	if n.streams != nil {
		n.streams.RevokePeer(peerNodeID)
	}
	n.purgePeerCoverCache(peerNodeID, nil)
	n.notify()
	return nil
}

// RefreshPeerAddresses updates stored addresses of paired peers whose NodeID
// and pinned TLS certificate fingerprint match a freshly discovered LAN node
// with a new host:port (for example after a DHCP change or port restart).
func (n *Node) RefreshPeerAddresses(ctx context.Context) int {
	if n.discovery == nil {
		return 0
	}
	disc := n.discovery.List()
	if len(disc) == 0 {
		return 0
	}
	paired, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return 0
	}
	byID := make(map[identity.NodeID]storage.PairedPeer, len(paired))
	for _, p := range paired {
		byID[p.NodeID] = p
	}
	updated := 0
	for _, d := range disc {
		p, ok := byID[d.NodeID]
		if !ok || d.PeerAddr == "" || p.Address == d.PeerAddr {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(d.CertSHA256), strings.TrimSpace(p.CertSHA256)) {
			continue
		}
		if err := n.store.TouchPeerSeen(ctx, d.NodeID, d.PeerAddr); err == nil {
			updated++
		}
	}
	return updated
}

// SyncCycle runs one maintenance round: purges expired caches and recovery
// entries, refreshes discovered LAN addresses, reconciles paired peer catalogs,
// runs the symmetric peer sync engine (never auto-resuming paused_warning),
// runs bidirectional user-data sync for online peers with CanSyncUserdata
// enabled, and triggers any elapsed scheduled backup rules.
func (n *Node) SyncCycle(ctx context.Context) {
	_, _ = n.store.PurgeExpiredCaches(ctx)
	_, _, _ = n.PurgeExpiredOptimizerRecoveries(ctx)
	if n.peersync != nil {
		_, _, _ = n.peersync.PurgeExpiredRecoveries(ctx)
	}
	n.RefreshPeerAddresses(ctx)
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil || len(peers) == 0 {
		return
	}
	_, _ = n.SyncAllPeers(ctx)
	_ = n.runPeerSyncCycle(ctx)
	for _, p := range peers {
		if !p.CanSyncUserdata || p.Address == "" {
			continue
		}
		fresh, err := n.store.GetPairedPeer(ctx, p.NodeID)
		if err != nil || !fresh.Online || fresh.Address == "" {
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_, _ = backup.SyncUserdataFromPeer(sctx, n.store, n.peerID, fresh)
		_, _ = backup.PushUserdataToPeer(sctx, n.store, n.peerID, fresh)
		cancel()
	}
	n.RunScheduledBackups(ctx)
}

func (n *Node) runBackgroundSyncLoop(ctx context.Context) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.SyncCycle(ctx)
		}
	}
}
