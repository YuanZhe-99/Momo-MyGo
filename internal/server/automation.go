package server

import (
	"encoding/json"
	"net/http"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/organize"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func (s *Server) handleLibraryPolicy(w http.ResponseWriter, r *http.Request) {
	lid := identity.LibraryID(r.PathValue("libraryID"))
	if !identity.ValidID(string(lid)) {
		writeJSONError(w, http.StatusBadRequest, "invalid libraryId")
		return
	}
	var body struct {
		Mode         string `json:"mode"`
		PathTemplate string `json:"pathTemplate"`
		AutoFetch    bool   `json:"autoFetch"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid policy payload")
		return
	}
	lib, err := s.node.UpdateLibraryPolicy(r.Context(), lid, body.Mode, body.PathTemplate, body.AutoFetch)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lib)
}

func (s *Server) handleListSources(w http.ResponseWriter, r *http.Request) {
	items, err := s.node.ListFetchProviders(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": items})
}

func (s *Server) handleUpdateSource(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("providerID")
	var body struct {
		Enabled  bool `json:"enabled"`
		Priority int  `json:"priority"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid source payload")
		return
	}
	if err := s.node.UpdateFetchProvider(r.Context(), pid, body.Enabled, body.Priority); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRunFetch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LibraryID identity.LibraryID `json:"libraryId"`
		Mode      string             `json:"mode"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body)
	res, err := s.node.RunFetchMissing(r.Context(), body.LibraryID, body.Mode)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListReview(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	items, err := s.node.ListReviewItems(r.Context(), status, 100)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleResolveReview(w http.ResponseWriter, r *http.Request) {
	rid := r.PathValue("reviewID")
	var body struct {
		Dismiss    bool              `json:"dismiss"`
		Chosen     map[string]string `json:"chosen"`
		LockChosen bool              `json:"lockChosen"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid review resolution payload")
		return
	}
	var err error
	if body.Dismiss {
		err = s.node.DismissReviewItem(r.Context(), rid)
	} else {
		err = s.node.ResolveReviewItem(r.Context(), rid, body.Chosen, body.LockChosen)
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOrganizePlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LibraryID identity.LibraryID `json:"libraryId"`
		Template  string             `json:"template"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid organize plan payload")
		return
	}
	plan, err := s.node.PlanLibraryOrganize(r.Context(), body.LibraryID, body.Template)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleOrganizeApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LibraryID identity.LibraryID `json:"libraryId"`
		Template  string             `json:"template"`
		Plan      *organize.Plan     `json:"plan,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid organize apply payload")
		return
	}
	var batch storage.OrganizeBatch
	var err error
	if body.Plan != nil {
		batch, err = s.node.ApplyLibraryOrganizePlan(r.Context(), *body.Plan)
	} else {
		batch, err = s.node.ApplyLibraryOrganize(r.Context(), body.LibraryID, body.Template)
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) handleOrganizeBatches(w http.ResponseWriter, r *http.Request) {
	lid := identity.LibraryID(r.URL.Query().Get("libraryId"))
	batches, err := s.node.ListOrganizeBatches(r.Context(), lid, 30)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": batches})
}

func (s *Server) handleOrganizeUndo(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("batchID")
	if err := s.node.UndoOrganizeBatch(r.Context(), bid); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.node.ListTasks(r.Context(), 100)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	tid := r.PathValue("taskID")
	if err := s.node.CancelTask(r.Context(), tid); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleClearTasks(w http.ResponseWriter, r *http.Request) {
	if err := s.node.ClearFinishedTasks(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	var req migrate.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid import preview payload")
		return
	}
	rep, err := s.node.PreviewMigration(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, storage.RedactLog(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleImportApply(w http.ResponseWriter, r *http.Request) {
	var req migrate.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid import apply payload")
		return
	}
	rep, batch, err := s.node.ApplyMigration(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, storage.RedactLog(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "batch": batch})
}

func (s *Server) handleImportBatches(w http.ResponseWriter, r *http.Request) {
	batches, err := s.node.ListImportBatches(r.Context(), 20)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": batches})
}
