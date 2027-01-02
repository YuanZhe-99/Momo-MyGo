// Package momo binds application policies and read-only connectors to the shared node.
package momo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/providers"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/server"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// ApplyMigration applies the selected sources within the node's cancellable import job.
func ApplyMigration(n *core.Node, ctx context.Context, req migrate.Request) (rep migrate.PreviewReport, batch storage.ImportBatch, err error) {
	err = n.RunImport(ctx, req.TargetLibraryID, func(taskCtx context.Context, report func(core.ImportProgress)) (core.ImportSummary, error) {
		onProgress := req.OnProgress
		req.OnProgress = func(u migrate.ProgressUpdate) {
			report(core.ImportProgress{Phase: u.Phase, Current: u.Current, Total: u.Total, Percent: u.Percent})
			if onProgress != nil && taskCtx.Err() == nil {
				onProgress(u)
			}
		}
		var applyErr error
		rep, batch, applyErr = migrate.Apply(taskCtx, n.Store(), req)
		return core.ImportSummary{MatchedCount: rep.MatchedCount, ConflictCount: rep.ConflictCount, UnmatchedCount: rep.UnmatchedCount}, applyErr
	})
	return
}

// importRoutes attaches host-specific sources behind the server's common bearer check.
type importRoutes struct{ node *core.Node }

// NewServer mounts the historical import endpoints alongside the generic local API.
func NewServer(n *core.Node, token string) (*server.Server, error) {
	return server.NewWithToken(n, token, func(mux *http.ServeMux) {
		s := importRoutes{node: n}
		mux.HandleFunc("POST /api/v1/migrate/peach/discover", s.handleDiscoverPeach)
		mux.HandleFunc("POST /api/v1/migrate/jellyfin/test", s.handleTestJellyfin)
		mux.HandleFunc("POST /api/v1/import/preview", s.handleImportPreview)
		mux.HandleFunc("POST /api/v1/import/apply", s.handleImportApply)
	})
}

func (s importRoutes) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	var req migrate.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, "invalid import preview payload")
		return
	}
	rep, err := migrate.Preview(r.Context(), s.node.Store(), req)
	if err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, storage.RedactLog(err.Error()))
		return
	}
	server.WriteJSON(w, http.StatusOK, rep)
}

func (s importRoutes) handleImportApply(w http.ResponseWriter, r *http.Request) {
	var req migrate.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, "invalid import apply payload")
		return
	}
	rep, batch, err := ApplyMigration(s.node, r.Context(), req)
	if err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, storage.RedactLog(err.Error()))
		return
	}
	server.WriteJSON(w, http.StatusOK, map[string]any{"report": rep, "batch": batch})
}

func (s importRoutes) handleDiscoverPeach(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path      string `json:"path"`
		InputPath string `json:"inputPath"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, "invalid peach discover payload")
		return
	}
	p := strings.TrimSpace(body.Path)
	if p == "" {
		p = strings.TrimSpace(body.InputPath)
	}
	if p == "" {
		server.WriteJSONError(w, http.StatusBadRequest, "path is required")
		return
	}
	disc, err := migrate.DiscoverPeach(r.Context(), p)
	if err != nil {
		if errors.Is(err, migrate.ErrPeachDBNotFound) {
			server.WriteJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		server.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	server.WriteJSON(w, http.StatusOK, disc)
}

func (s importRoutes) handleTestJellyfin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JellyfinURL         string `json:"jellyfinUrl"`
		ServerURL           string `json:"serverUrl"`
		JellyfinUserID      string `json:"jellyfinUserId"`
		UserID              string `json:"userId"`
		Username            string `json:"username"`
		JellyfinToken       string `json:"jellyfinToken"`
		Token               string `json:"token"`
		JellyfinPassword    string `json:"jellyfinPassword"`
		Password            string `json:"password"`
		JellyfinUsePassword bool   `json:"jellyfinUsePassword"`
		UsePassword         bool   `json:"usePassword"`
		JellyfinParentID    string `json:"jellyfinParentId"`
		ParentID            string `json:"parentId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		server.WriteJSONError(w, http.StatusBadRequest, "invalid jellyfin test payload")
		return
	}
	u := strings.TrimSpace(body.JellyfinURL)
	if u == "" {
		u = strings.TrimSpace(body.ServerURL)
	}
	uid := strings.TrimSpace(body.JellyfinUserID)
	if uid == "" {
		uid = strings.TrimSpace(body.UserID)
	}
	if uid == "" {
		uid = strings.TrimSpace(body.Username)
	}
	tok := strings.TrimSpace(body.JellyfinToken)
	if tok == "" {
		tok = strings.TrimSpace(body.Token)
	}
	pw := body.JellyfinPassword
	if pw == "" {
		pw = body.Password
	}
	usePW := body.JellyfinUsePassword || body.UsePassword || (pw != "" && tok == "")
	pid := strings.TrimSpace(body.JellyfinParentID)
	if pid == "" {
		pid = strings.TrimSpace(body.ParentID)
	}
	st, err := migrate.TestJellyfin(r.Context(), migrate.JellyfinOptions{
		ServerURL:   u,
		UserID:      uid,
		Token:       tok,
		Password:    pw,
		UsePassword: usePW,
		ParentID:    pid,
	})
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, migrate.ErrJellyfinInvalidCredentials) {
			code = http.StatusUnauthorized
		} else if errors.Is(err, migrate.ErrJellyfinAccessDenied) || errors.Is(err, migrate.ErrJellyfinUserLookupDenied) {
			code = http.StatusForbidden
		}
		server.WriteJSONError(w, code, storage.RedactLog(err.Error()))
		return
	}
	server.WriteJSON(w, http.StatusOK, st)
}
