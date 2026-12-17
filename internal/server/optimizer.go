package server

import (
	"encoding/json"
	"net/http"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func (s *Server) handleOptimizerEncoders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.node.ProbeAV1Encoders(r.Context()))
}

func (s *Server) handleOptimizerWorkers(w http.ResponseWriter, r *http.Request) {
	workers, err := s.node.ListRemoteAV1Workers(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workers": workers})
}

func (s *Server) handleOptimizerPolicy(w http.ResponseWriter, r *http.Request) {
	libID := identity.LibraryID(r.PathValue("libraryID"))
	if r.Method == http.MethodGet {
		pol, err := s.node.GetOptimizerPolicy(r.Context(), libID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, pol)
		return
	}
	var pol storage.OptimizerPolicy
	if err := json.NewDecoder(r.Body).Decode(&pol); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	pol.LibraryID = libID
	out, err := s.node.UpsertOptimizerPolicy(r.Context(), pol)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleOptimizerJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.node.ListOptimizerJobs(r.Context(), 50)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": jobs})
}

func (s *Server) handleOptimizerRecoveries(w http.ResponseWriter, r *http.Request) {
	recs, err := s.node.ListOptimizerRecoveries(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": recs})
}

func (s *Server) handleOptimizerRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LibraryID identity.LibraryID `json:"libraryId"`
		MaxFiles  int                `json:"maxFiles"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	jobs, err := s.node.OptimizeLibraryEligible(r.Context(), body.LibraryID, body.MaxFiles)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleOptimizerRestore(w http.ResponseWriter, r *http.Request) {
	recID := r.PathValue("recoveryID")
	if err := s.node.RestoreOptimizedOriginal(r.Context(), recID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": true})
}

func (s *Server) handleOptimizerPurgeExpired(w http.ResponseWriter, r *http.Request) {
	cnt, freed, err := s.node.PurgeExpiredOptimizerRecoveries(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"purged": cnt, "freedBytes": freed})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	b, err := s.node.ExportDiagnosticsBundle(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}
