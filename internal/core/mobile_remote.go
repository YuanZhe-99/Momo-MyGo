package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/backup"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
)

// CoverOrRemoteCachePath returns the local cover asset path if present, or
// fetches and caches the cover from an online authorized paired PC node into
// <dataDir>/cache/covers/<mediaID>.img.
func (n *Node) CoverOrRemoteCachePath(ctx context.Context, mediaID identity.MediaID, localAsset string) (string, error) {
	if localAsset != "" {
		if abs, err := n.CoverAssetPath(localAsset); err == nil {
			if _, stErr := os.Stat(abs); stErr == nil {
				return abs, nil
			}
		}
	}
	if !identity.ValidID(string(mediaID)) {
		return "", errors.New("core: invalid mediaID")
	}
	cacheDir := filepath.Join(n.dir, "cache", "covers")
	cached := filepath.Join(cacheDir, string(mediaID)+".img")
	if info, err := os.Stat(cached); err == nil && info.Size() > 0 {
		return cached, nil
	}

	nodeIDs, err := n.store.ListPeerNodesForMedia(ctx, mediaID)
	if err != nil || len(nodeIDs) == 0 {
		return "", os.ErrNotExist
	}
	for _, nid := range nodeIDs {
		p, err := n.store.GetPairedPeer(ctx, nid)
		if err != nil || !p.Online || p.Address == "" {
			continue
		}
		cli := peer.NewPinnedHTTPClient(n.peerID, p.CertSHA256, 10*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+p.Address+"/peer/v1/works/"+string(mediaID)+"/cover", nil)
		if err != nil {
			continue
		}
		resp, err := cli.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil || len(data) == 0 {
			continue
		}
		if err := os.MkdirAll(cacheDir, 0o700); err != nil {
			return "", err
		}
		tmp := cached + ".tmp"
		if err := os.WriteFile(tmp, data, 0o600); err == nil {
			_ = os.Rename(tmp, cached)
			return cached, nil
		}
	}
	return "", os.ErrNotExist
}

// PushUserdataAllPeers pushes local userdata_oplog operations (favorites,
// ratings, per-edition playback progress) to every online paired PC node.
func (n *Node) PushUserdataAllPeers(ctx context.Context) (int, error) {
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, p := range peers {
		if !p.Online || p.Address == "" {
			continue
		}
		applied, err := backup.PushUserdataToPeer(ctx, n.store, n.peerID, p)
		if err != nil {
			continue
		}
		total += applied
	}
	return total, nil
}

// TriggerRemoteManage sends an authorized management action ("fetch",
// "organize", "backup", "av1") to peerNodeID over pinned mutual TLS 1.3.
func (n *Node) TriggerRemoteManage(ctx context.Context, peerNodeID identity.NodeID, req peer.ManageTriggerRequest) (peer.ManageTriggerResponse, error) {
	p, err := n.store.GetPairedPeer(ctx, peerNodeID)
	if err != nil {
		return peer.ManageTriggerResponse{}, err
	}
	if p.Address == "" {
		return peer.ManageTriggerResponse{}, errors.New("core: peer has no address")
	}
	return peer.TriggerRemoteManage(ctx, n.peerID, p, req)
}

func (n *Node) handleInboundManageTrigger(ctx context.Context, req peer.ManageTriggerRequest) (string, error) {
	switch req.Action {
	case "fetch":
		libs, _ := n.ListLibraries(ctx)
		if len(libs) == 0 {
			return "No libraries configured", nil
		}
		targetLib := req.LibraryID
		if targetLib == "" {
			targetLib = libs[0].LibraryID
		}
		res, err := n.RunFetchMissing(ctx, targetLib, "missing")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Fetch missing completed (%d updated)", res.UpdatedWorks), nil
	case "organize":
		libs, _ := n.ListLibraries(ctx)
		targetLib := req.LibraryID
		if targetLib == "" && len(libs) > 0 {
			targetLib = libs[0].LibraryID
		}
		plan, err := n.PlanLibraryOrganize(ctx, targetLib, "")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Organize Dry Run ready (%d items)", plan.ReadyCount), nil
	case "backup":
		rules, _ := n.ListBackupRules(ctx)
		if len(rules) == 0 {
			return "No backup rules configured", nil
		}
		nBacked, err := n.RunBackupRule(ctx, rules[0].RuleID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Backup verified %d files", nBacked), nil
	case "av1":
		libs, _ := n.ListLibraries(ctx)
		targetLib := req.LibraryID
		if targetLib == "" && len(libs) > 0 {
			targetLib = libs[0].LibraryID
		}
		jobs, err := n.OptimizeLibraryEligible(ctx, targetLib, 1)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("AV1 optimizer processed %d job(s)", len(jobs)), nil
	default:
		return "", fmt.Errorf("unsupported remote action %q", req.Action)
	}
}
