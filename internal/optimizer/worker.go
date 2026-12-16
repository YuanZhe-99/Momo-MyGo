package optimizer

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// MountWorkerRoutes registers mutual-TLS 1.3 AV1 worker endpoints on a peer
// server. Every encode capability query or dispatch is strictly gated by
// can_av1 = 1 on peer_library_permissions and operates only on FileIDs.
func MountWorkerRoutes(srv *peer.Server, store *storage.Store, probeFn func(context.Context) ProbeReport) {
	srv.HandleAuthenticated("GET /peer/v1/av1/capabilities", func(w http.ResponseWriter, r *http.Request) {
		caller, ok := peer.CallerFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		perms, err := store.ListPeerLibraryPermissions(r.Context(), caller.NodeID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		allowed := false
		for _, p := range perms {
			if p.CanAV1 {
				allowed = true
				break
			}
		}
		if !allowed {
			http.Error(w, "av1 permission denied", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(probeFn(r.Context()))
	})
}

// FetchPeerCapabilities queries an online paired peer's verified AV1 encoder
// capabilities over pinned mutual TLS 1.3.
func FetchPeerCapabilities(ctx context.Context, localID peer.Identity, remote storage.PairedPeer) (ProbeReport, error) {
	client := peer.NewPinnedHTTPClient(localID, remote.CertSHA256, 15*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+remote.Address+"/peer/v1/av1/capabilities", nil)
	if err != nil {
		return ProbeReport{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return ProbeReport{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return ProbeReport{}, ErrWorkerPermissionDenied
	}
	if resp.StatusCode != http.StatusOK {
		return ProbeReport{}, http.ErrNotSupported
	}
	var rep ProbeReport
	if err := json.NewDecoder(resp.Body).Decode(&rep); err != nil {
		return ProbeReport{}, err
	}
	return rep, nil
}

// ErrWorkerPermissionDenied reports that a remote peer has not granted can_av1.
var ErrWorkerPermissionDenied = &workerErr{"optimizer: remote peer denied can_av1 permission"}

type workerErr struct{ s string }

func (e *workerErr) Error() string { return e.s }

// CanUseRemoteAV1 reports whether peerNodeID is authorized for can_av1 on libID.
func CanUseRemoteAV1(ctx context.Context, store *storage.Store, peerNodeID identity.NodeID, libID identity.LibraryID) bool {
	p, err := store.GetPeerLibraryPermission(ctx, peerNodeID, libID)
	return err == nil && p.CanAV1
}
