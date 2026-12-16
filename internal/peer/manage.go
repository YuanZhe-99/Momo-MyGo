package peer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// ErrManageForbidden reports that the calling peer lacks the per-library
// permission required to trigger a remote management task.
var ErrManageForbidden = errors.New("peer: remote management action forbidden by library permissions")

// ManageTriggerRequest asks a paired PC node to execute an authorized
// management action ("fetch", "organize", "backup", "av1") on a library/work.
type ManageTriggerRequest struct {
	Action    string             `json:"action"` // "fetch", "organize", "backup", "av1"
	LibraryID identity.LibraryID `json:"libraryId,omitempty"`
	MediaID   identity.MediaID   `json:"mediaId,omitempty"`
}

// ManageTriggerResponse reports the accepted task summary from the target PC.
type ManageTriggerResponse struct {
	Accepted bool   `json:"accepted"`
	Action   string `json:"action"`
	Summary  string `json:"summary"`
}

// RegisterManageRoute mounts POST /peer/v1/manage/trigger on srv, enforcing
// per-library permissions (can_edit for fetch/organize, can_backup for backup,
// can_av1 for av1) before invoking handler.
func (s *Server) RegisterManageRoute(handler func(ctx context.Context, req ManageTriggerRequest) (string, error)) {
	s.HandleAuthenticated("POST /peer/v1/manage/trigger", func(w http.ResponseWriter, r *http.Request) {
		caller, ok := CallerFromContext(r.Context())
		if !ok || handler == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var req ManageTriggerRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		perms, err := s.store.ListPeerLibraryPermissions(r.Context(), caller.NodeID)
		if err != nil {
			http.Error(w, "permission lookup failed", http.StatusInternalServerError)
			return
		}
		allowed := false
		for _, p := range perms {
			if req.LibraryID != "" && p.LibraryID != req.LibraryID {
				continue
			}
			switch req.Action {
			case "fetch", "organize":
				if p.CanEdit {
					allowed = true
				}
			case "backup":
				if p.CanBackup {
					allowed = true
				}
			case "av1":
				if p.CanAV1 {
					allowed = true
				}
			}
			if allowed {
				break
			}
		}
		if !allowed {
			http.Error(w, "forbidden: missing library permission for "+req.Action, http.StatusForbidden)
			return
		}
		summary, err := handler(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ManageTriggerResponse{
			Accepted: true,
			Action:   req.Action,
			Summary:  summary,
		})
	})
}

// TriggerRemoteManage sends an mTLS-authenticated management trigger to a paired PC.
func TriggerRemoteManage(ctx context.Context, localID Identity, remote storage.PairedPeer, req ManageTriggerRequest) (ManageTriggerResponse, error) {
	cli := NewPinnedHTTPClient(localID, remote.CertSHA256, 20*time.Second)
	raw, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+remote.Address+"/peer/v1/manage/trigger", bytes.NewReader(raw))
	if err != nil {
		return ManageTriggerResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(httpReq)
	if err != nil {
		return ManageTriggerResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return ManageTriggerResponse{}, ErrManageForbidden
	}
	if resp.StatusCode != http.StatusOK {
		return ManageTriggerResponse{}, fmt.Errorf("peer: remote trigger status %d", resp.StatusCode)
	}
	var out ManageTriggerResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return ManageTriggerResponse{}, err
	}
	return out, nil
}
