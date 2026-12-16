package peer

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// RegisterStreamRoute mounts GET /peer/v1/files/{fileID}/stream on s, strictly
// requiring mTLS 1.3 authentication and per-library can_play = 1 authorization.
// Inputs: resolveFileFn maps a validated FileID to a root-bounded local path
// and content type (never accepting paths from remote peers).
func (s *Server) RegisterStreamRoute(resolveFileFn func(context.Context, identity.FileID) (string, string, error)) {
	s.HandleAuthenticated("GET /peer/v1/files/{fileID}/stream", s.handlePeerFileStream(resolveFileFn))
}

func (s *Server) handlePeerFileStream(resolveFileFn func(context.Context, identity.FileID) (string, string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := CallerFromContext(r.Context())
		if !ok || resolveFileFn == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		fid := identity.FileID(r.PathValue("fileID"))
		if !identity.ValidID(string(fid)) {
			http.Error(w, "invalid fileId", http.StatusBadRequest)
			return
		}
		mf, err := s.store.GetMediaFile(r.Context(), fid)
		if err != nil {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		perm, err := s.store.GetPeerLibraryPermission(r.Context(), caller.NodeID, mf.LibraryID)
		if err != nil || !perm.CanPlay {
			http.Error(w, "play permission denied", http.StatusForbidden)
			return
		}

		absPath, ct, err := resolveFileFn(r.Context(), fid)
		if err != nil {
			http.Error(w, "file unavailable", http.StatusForbidden)
			return
		}
		f, err := os.Open(absPath)
		if err != nil {
			http.Error(w, "file unavailable", http.StatusNotFound)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			http.Error(w, "file unavailable", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ct)
		http.ServeContent(w, r, filepath.Base(absPath), st.ModTime(), f)
	}
}
