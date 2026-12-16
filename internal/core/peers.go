package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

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

// PeerIdentity returns this node's Ed25519 TLS identity.
func (n *Node) PeerIdentity() peer.Identity { return n.peerID }

// SetRemoteAccess enables or disables incoming mTLS peer connections and LAN
// discovery, persisting RemoteAccessEnabled and PeerListenAddr to node.json.
func (n *Node) SetRemoteAccess(ctx context.Context, enabled bool, listenAddr string) error {
	n.mu.Lock()
	cfg := n.cfg
	if strings.TrimSpace(listenAddr) != "" {
		cfg.PeerListenAddr = strings.TrimSpace(listenAddr)
	}
	if cfg.PeerListenAddr == "" {
		cfg.PeerListenAddr = "0.0.0.0:0"
	}
	cfg.RemoteAccessEnabled = enabled
	if err := config.Save(n.dir, cfg); err != nil {
		n.mu.Unlock()
		return err
	}
	n.cfg = cfg
	n.mu.Unlock()

	if enabled {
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

// ProbePeer tests live mTLS connectivity to peerNodeID and updates its online state.
func (n *Node) ProbePeer(ctx context.Context, peerNodeID identity.NodeID) (int, error) {
	rec, err := n.store.GetPairedPeer(ctx, peerNodeID)
	if err != nil {
		return 0, err
	}
	rttMs, err := peer.PingPeer(ctx, n.peerID, rec)
	if err != nil {
		_ = n.store.SetPeerOnline(ctx, peerNodeID, false)
		n.notify()
		return 0, err
	}
	_ = n.store.TouchPeerSeen(ctx, peerNodeID, "")
	_ = n.store.SetPeerOnline(ctx, peerNodeID, true)
	n.notify()
	return rttMs, nil
}

// RevokePeer removes trust for peerNodeID, purges all of its catalog entries,
// cursors, cached remote metadata, and cached peer cover assets.
func (n *Node) RevokePeer(ctx context.Context, peerNodeID identity.NodeID) error {
	if err := n.store.RemovePairedPeer(ctx, peerNodeID); err != nil {
		return err
	}
	// Purge any cached peer cover assets on disk.
	prefix := "peer-" + string(peerNodeID) + "-"
	if entries, err := os.ReadDir(n.store.AssetsDir()); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), prefix) {
				_ = os.Remove(filepath.Join(n.store.AssetsDir(), e.Name()))
			}
		}
	}
	n.notify()
	return nil
}
