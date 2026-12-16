package peer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// RemoteSummary is one lightweight on-demand metadata summary exchanged over
// /peer/v1/metadata/summaries and /peer/v1/search (never stored in catalog.db).
type RemoteSummary struct {
	MediaID          identity.MediaID `json:"mediaId"`
	NodeID           identity.NodeID  `json:"nodeId"`
	Namespace        string           `json:"namespace"`
	Code             string           `json:"code"`
	Title            string           `json:"title"`
	StudioName       string           `json:"studioName"`
	EditionCount     int              `json:"editionCount"`
	HasCover         bool             `json:"hasCover"`
	MetadataRevision int64            `json:"metadataRevision"`
}

// RemoteFileSpec describes one remote media file strictly by FileID and
// technical specs — never exposing raw disk paths from another node.
type RemoteFileSpec struct {
	FileID     identity.FileID    `json:"fileId"`
	NodeID     identity.NodeID    `json:"nodeId"`
	EditionID  identity.EditionID `json:"editionId"`
	DurationMs int64              `json:"durationMs"`
	VideoCodec string             `json:"videoCodec"`
	AudioCodec string             `json:"audioCodec"`
	Container  string             `json:"container"`
	Width      int                `json:"width"`
	Height     int                `json:"height"`
	SizeBytes  int64              `json:"sizeBytes"`
	Available  bool               `json:"available"`
}

// RemoteWorkDetail carries full on-demand metadata for one remote work.
type RemoteWorkDetail struct {
	NodeID    identity.NodeID       `json:"nodeId"`
	Work      identity.Work         `json:"work"`
	Relations storage.WorkRelations `json:"relations"`
	Editions  []identity.Edition    `json:"editions"`
	Files     []RemoteFileSpec      `json:"files"`
}

// CatalogChangesResponse is returned by GET /peer/v1/catalog/changes.
type CatalogChangesResponse struct {
	NodeID  identity.NodeID        `json:"nodeId"`
	MaxSeq  int64                  `json:"maxSeq"`
	Entries []storage.CatalogEntry `json:"entries"`
}

// RegisterCatalogRoutes mounts the Workflow 06 mTLS-authenticated catalog sync,
// on-demand metadata, cover, and distributed search endpoints on s.
func (s *Server) RegisterCatalogRoutes(coverPathFn func(string) (string, error)) {
	s.HandleAuthenticated("GET /peer/v1/catalog/changes", s.handleCatalogChanges)
	s.HandleAuthenticated("POST /peer/v1/metadata/summaries", s.handleMetadataSummaries)
	s.HandleAuthenticated("GET /peer/v1/works/{mediaID}", s.handleRemoteWorkDetail)
	s.HandleAuthenticated("GET /peer/v1/works/{mediaID}/cover", s.handleRemoteCover(coverPathFn))
	s.HandleAuthenticated("GET /peer/v1/search", s.handleRemoteSearch)
}

func (s *Server) handleCatalogChanges(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	afterSeq, _ := strconv.ParseInt(r.URL.Query().Get("afterSeq"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 1000 {
		limit = 500
	}

	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, "permission lookup failed", http.StatusInternalServerError)
		return
	}

	raw, err := s.store.ChangesSince(r.Context(), s.id.NodeID, afterSeq, limit)
	if err != nil {
		http.Error(w, "catalog changes failed", http.StatusInternalServerError)
		return
	}

	// Filter strictly to libraries where caller has can_browse = 1.
	// Unshared libraries NEVER leak even lightweight catalog entries.
	var maxSeq int64 = afterSeq
	filtered := make([]storage.CatalogEntry, 0, len(raw))
	for _, e := range raw {
		if e.Seq > maxSeq {
			maxSeq = e.Seq
		}
		if !allowedLibs[e.LibraryID] {
			continue
		}
		filtered = append(filtered, e)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CatalogChangesResponse{
		NodeID:  s.id.NodeID,
		MaxSeq:  maxSeq,
		Entries: filtered,
	})
}

func (s *Server) handleMetadataSummaries(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var body struct {
		MediaIDs []identity.MediaID `json:"mediaIds"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		http.Error(w, "invalid summaries request", http.StatusBadRequest)
		return
	}
	if len(body.MediaIDs) > 100 {
		body.MediaIDs = body.MediaIDs[:100]
	}

	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, "permission lookup failed", http.StatusInternalServerError)
		return
	}

	out := make([]RemoteSummary, 0, len(body.MediaIDs))
	for _, mid := range body.MediaIDs {
		if !s.mediaAuthorized(r.Context(), mid, allowedLibs) {
			continue
		}
		wk, err := s.store.GetWork(r.Context(), mid)
		if err != nil {
			continue
		}
		rel, _ := s.store.GetWorkRelations(r.Context(), mid)
		eds, _ := s.store.ListEditions(r.Context(), mid)
		out = append(out, RemoteSummary{
			MediaID:          wk.MediaID,
			NodeID:           s.id.NodeID,
			Namespace:        wk.Namespace,
			Code:             wk.Code,
			Title:            wk.Title,
			StudioName:       rel.StudioName,
			EditionCount:     len(eds),
			HasCover:         wk.CoverAsset != "",
			MetadataRevision: wk.MetadataRevision,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"summaries": out})
}

func (s *Server) handleRemoteWorkDetail(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	mid := identity.MediaID(r.PathValue("mediaID"))
	if !identity.ValidID(string(mid)) {
		http.Error(w, "invalid mediaId", http.StatusBadRequest)
		return
	}
	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil || !s.mediaAuthorized(r.Context(), mid, allowedLibs) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	wk, err := s.store.GetWork(r.Context(), mid)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	rel, _ := s.store.GetWorkRelations(r.Context(), mid)
	eds, _ := s.store.ListEditions(r.Context(), mid)
	files, _ := s.store.ListMediaFiles(r.Context(), mid)

	// Sanitize remote files: ONLY FileID and specs, NEVER RootPath or RelPath!
	specs := make([]RemoteFileSpec, 0, len(files))
	for _, f := range files {
		if !allowedLibs[f.LibraryID] {
			continue
		}
		specs = append(specs, RemoteFileSpec{
			FileID:     f.FileID,
			NodeID:     s.id.NodeID,
			EditionID:  f.EditionID,
			DurationMs: f.DurationMs,
			VideoCodec: f.VideoCodec,
			AudioCodec: f.AudioCodec,
			Container:  f.Container,
			Width:      f.Width,
			Height:     f.Height,
			SizeBytes:  f.SizeBytes,
			Available:  f.Available,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(RemoteWorkDetail{
		NodeID:    s.id.NodeID,
		Work:      wk,
		Relations: rel,
		Editions:  eds,
		Files:     specs,
	})
}

func (s *Server) handleRemoteCover(coverPathFn func(string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := CallerFromContext(r.Context())
		if !ok || coverPathFn == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mid := identity.MediaID(r.PathValue("mediaID"))
		allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
		if err != nil || !s.mediaAuthorized(r.Context(), mid, allowedLibs) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		wk, err := s.store.GetWork(r.Context(), mid)
		if err != nil || wk.CoverAsset == "" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		abs, err := coverPathFn(wk.CoverAsset)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, abs)
	}
}

func (s *Server) handleRemoteSearch(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"summaries": []RemoteSummary{}})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 48 {
		limit = 24
	}
	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, "permission lookup failed", http.StatusInternalServerError)
		return
	}
	ids, _, err := s.store.QueryWorksFiltered(r.Context(), storage.WorkFilter{
		Query: q, Page: 1, PageSize: limit,
	})
	if err != nil {
		http.Error(w, "search failed", http.StatusInternalServerError)
		return
	}
	out := make([]RemoteSummary, 0, len(ids))
	for _, mid := range ids {
		if !s.mediaAuthorized(r.Context(), mid, allowedLibs) {
			continue
		}
		wk, err := s.store.GetWork(r.Context(), mid)
		if err != nil {
			continue
		}
		rel, _ := s.store.GetWorkRelations(r.Context(), mid)
		eds, _ := s.store.ListEditions(r.Context(), mid)
		out = append(out, RemoteSummary{
			MediaID:          wk.MediaID,
			NodeID:           s.id.NodeID,
			Namespace:        wk.Namespace,
			Code:             wk.Code,
			Title:            wk.Title,
			StudioName:       rel.StudioName,
			EditionCount:     len(eds),
			HasCover:         wk.CoverAsset != "",
			MetadataRevision: wk.MetadataRevision,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"summaries": out})
}

func (s *Server) mediaAuthorized(ctx context.Context, mid identity.MediaID, allowed map[identity.LibraryID]bool) bool {
	if len(allowed) == 0 {
		return false
	}
	files, err := s.store.ListMediaFiles(ctx, mid)
	if err != nil {
		return false
	}
	for _, f := range files {
		if allowed[f.LibraryID] {
			return true
		}
	}
	return false
}

// FetchCatalogChanges pulls incremental lightweight catalog entries from
// peerRec with seq > afterSeq over pinned mTLS 1.3.
func FetchCatalogChanges(ctx context.Context, localID Identity, peerRec storage.PairedPeer, afterSeq int64, limit int) (CatalogChangesResponse, error) {
	if limit <= 0 {
		limit = 500
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 10*time.Second)
	u := fmt.Sprintf("https://%s/peer/v1/catalog/changes?afterSeq=%d&limit=%d", peerRec.Address, afterSeq, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return CatalogChangesResponse{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return CatalogChangesResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return CatalogChangesResponse{}, fmt.Errorf("peer: catalog access denied (403)")
	}
	if resp.StatusCode != http.StatusOK {
		return CatalogChangesResponse{}, fmt.Errorf("peer: catalog changes HTTP %d", resp.StatusCode)
	}
	var out CatalogChangesResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return CatalogChangesResponse{}, err
	}
	return out, nil
}

// FetchMetadataSummaries requests on-demand lightweight metadata summaries for
// up to 100 mediaIDs from peerRec.
func FetchMetadataSummaries(ctx context.Context, localID Identity, peerRec storage.PairedPeer, mediaIDs []identity.MediaID) ([]RemoteSummary, error) {
	if len(mediaIDs) == 0 {
		return nil, nil
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 6*time.Second)
	payload, _ := json.Marshal(map[string]any{"mediaIds": mediaIDs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+peerRec.Address+"/peer/v1/metadata/summaries", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("peer: summaries HTTP %d", resp.StatusCode)
	}
	var wire struct {
		Summaries []RemoteSummary `json:"summaries"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&wire); err != nil {
		return nil, err
	}
	return wire.Summaries, nil
}

// FetchRemoteWorkDetail fetches full metadata and FileID specs (zero remote
// disk paths) for mediaID from peerRec.
func FetchRemoteWorkDetail(ctx context.Context, localID Identity, peerRec storage.PairedPeer, mediaID identity.MediaID) (RemoteWorkDetail, error) {
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 8*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+peerRec.Address+"/peer/v1/works/"+string(mediaID), nil)
	if err != nil {
		return RemoteWorkDetail{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return RemoteWorkDetail{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RemoteWorkDetail{}, fmt.Errorf("peer: work detail HTTP %d", resp.StatusCode)
	}
	var out RemoteWorkDetail
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return RemoteWorkDetail{}, err
	}
	return out, nil
}

// SearchRemotePeer runs a distributed full-text query against peerRec.
func SearchRemotePeer(ctx context.Context, localID Identity, peerRec storage.PairedPeer, query string, limit int) ([]RemoteSummary, error) {
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 3*time.Second)
	u := fmt.Sprintf("https://%s/peer/v1/search?q=%s&limit=%d", peerRec.Address, url.QueryEscape(query), limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("peer: search HTTP %d", resp.StatusCode)
	}
	var wire struct {
		Summaries []RemoteSummary `json:"summaries"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&wire); err != nil {
		return nil, err
	}
	return wire.Summaries, nil
}
