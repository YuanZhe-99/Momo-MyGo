package peer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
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
	VideoCodec       string           `json:"videoCodec,omitempty"`
	HasAV1           bool             `json:"hasAv1,omitempty"`
}

// RemoteFileSpec describes one remote media file strictly by FileID and
// technical specs — never exposing raw disk paths from another node.
type RemoteFileSpec struct {
	FileID      identity.FileID    `json:"fileId"`
	NodeID      identity.NodeID    `json:"nodeId"`
	LibraryID   identity.LibraryID `json:"libraryId,omitempty"`
	EditionID   identity.EditionID `json:"editionId"`
	DurationMs  int64              `json:"durationMs"`
	VideoCodec  string             `json:"videoCodec"`
	AudioCodec  string             `json:"audioCodec"`
	Container   string             `json:"container"`
	Width       int                `json:"width"`
	Height      int                `json:"height"`
	SizeBytes   int64              `json:"sizeBytes"`
	ContentHash string             `json:"contentHash,omitempty"`
	Available   bool               `json:"available"`
	CanPlay     bool               `json:"canPlay"`
}

// RemoteWorkDetail carries full on-demand metadata for one remote work.
type RemoteWorkDetail struct {
	NodeID       identity.NodeID       `json:"nodeId"`
	Work         identity.Work         `json:"work"`
	Relations    storage.WorkRelations `json:"relations"`
	Editions     []identity.Edition    `json:"editions"`
	Files        []RemoteFileSpec      `json:"files"`
	CanTranscode bool                  `json:"canTranscode,omitempty"`
}

// CatalogChangesResponse is returned by GET /peer/v1/catalog/changes.
type CatalogChangesResponse struct {
	NodeID           identity.NodeID        `json:"nodeId"`
	MaxSeq           int64                  `json:"maxSeq"`
	HasMore          bool                   `json:"hasMore"`
	PermVersion      int64                  `json:"permVersion"`
	AllowedLibraries []identity.LibraryID   `json:"allowedLibraries"`
	SnapshotHash     string                 `json:"snapshotHash,omitempty"`
	Entries          []storage.CatalogEntry `json:"entries"`
}

// CatalogManifestResponse summarizes the caller's authorized catalog slice so
// peers can detect permission changes, stale cursors, or snapshot drift before
// or after incremental sync without transferring titles or paths.
type CatalogManifestResponse struct {
	NodeID           identity.NodeID      `json:"nodeId"`
	ProtocolVersion  int                  `json:"protocolVersion"`
	PermVersion      int64                `json:"permVersion"`
	AllowedLibraries []identity.LibraryID `json:"allowedLibraries"`
	Count            int                  `json:"count"`
	HeadSeq          int64                `json:"headSeq"`
	SnapshotHash     string               `json:"snapshotHash"`
	CanTranscode     bool                 `json:"canTranscode"`
	ServerAddr       string               `json:"serverAddr,omitempty"`
}

// CatalogSnapshotResponse returns one deterministic page of all active
// authorized catalog entries for full-snapshot recovery or initial backfill.
type CatalogSnapshotResponse struct {
	NodeID           identity.NodeID        `json:"nodeId"`
	PermVersion      int64                  `json:"permVersion"`
	AllowedLibraries []identity.LibraryID   `json:"allowedLibraries"`
	HeadSeq          int64                  `json:"headSeq"`
	SnapshotHash     string                 `json:"snapshotHash"`
	Total            int                    `json:"total"`
	Offset           int                    `json:"offset"`
	HasMore          bool                   `json:"hasMore"`
	Entries          []storage.CatalogEntry `json:"entries"`
}

// RemoteSearchResponse holds one paginated page of remote full-text matches.
type RemoteSearchResponse struct {
	Summaries []RemoteSummary `json:"summaries"`
	Total     int             `json:"total"`
	Page      int             `json:"page"`
	Size      int             `json:"size"`
}

// RegisterCatalogRoutes mounts the Workflow 06 mTLS-authenticated catalog sync,
// on-demand metadata, cover, and distributed search endpoints on s.
func (s *Server) RegisterCatalogRoutes(coverPathFn func(string) (string, error)) {
	s.HandleAuthenticated("GET /peer/v1/catalog/manifest", s.handleCatalogManifest)
	s.HandleAuthenticated("GET /peer/v1/catalog/snapshot", s.handleCatalogSnapshot)
	s.HandleAuthenticated("GET /peer/v1/catalog/changes", s.handleCatalogChanges)
	s.HandleAuthenticated("POST /peer/v1/metadata/summaries", s.handleMetadataSummaries)
	s.HandleAuthenticated("GET /peer/v1/works/{mediaID}", s.handleRemoteWorkDetail)
	s.HandleAuthenticated("GET /peer/v1/works/{mediaID}/cover", s.handleRemoteCover(coverPathFn))
	s.HandleAuthenticated("GET /peer/v1/search", s.handleRemoteSearch)
}

func (s *Server) handleCatalogManifest(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, "permission lookup failed", http.StatusInternalServerError)
		return
	}
	allowedSlice := sortedLibraryIDs(storage.AllowedLibraryIDSlice(allowedLibs))
	hash, count, headSeq, err := s.store.CatalogManifestHash(r.Context(), s.id.NodeID, allowedSlice)
	if err != nil {
		http.Error(w, "manifest failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CatalogManifestResponse{
		NodeID:           s.id.NodeID,
		ProtocolVersion:  PeerProtocolVersion,
		PermVersion:      caller.GrantedPermVersion,
		AllowedLibraries: allowedSlice,
		Count:            count,
		HeadSeq:          headSeq,
		SnapshotHash:     hash,
		CanTranscode:     s.CanTranscode(),
		ServerAddr:       s.AdvertisedAddr(),
	})
}

func (s *Server) handleCatalogSnapshot(w http.ResponseWriter, r *http.Request) {
	caller, ok := CallerFromContext(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 2000 {
		limit = 1000
	}
	allowedLibs, err := s.store.AllowedBrowseLibraryIDs(r.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, "permission lookup failed", http.StatusInternalServerError)
		return
	}
	allowedSlice := sortedLibraryIDs(storage.AllowedLibraryIDSlice(allowedLibs))
	all, headSeq, err := s.store.ActiveCatalogSnapshot(r.Context(), s.id.NodeID, allowedSlice)
	if err != nil {
		http.Error(w, "snapshot failed", http.StatusInternalServerError)
		return
	}
	hash, _, _, err := s.store.CatalogManifestHash(r.Context(), s.id.NodeID, allowedSlice)
	if err != nil {
		http.Error(w, "snapshot hash failed", http.StatusInternalServerError)
		return
	}
	total := len(all)
	end := offset + limit
	if offset > total {
		offset = total
	}
	if end > total {
		end = total
	}
	page := make([]storage.CatalogEntry, end-offset)
	copy(page, all[offset:end])
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CatalogSnapshotResponse{
		NodeID:           s.id.NodeID,
		PermVersion:      caller.GrantedPermVersion,
		AllowedLibraries: allowedSlice,
		HeadSeq:          headSeq,
		SnapshotHash:     hash,
		Total:            total,
		Offset:           offset,
		HasMore:          end < total,
		Entries:          page,
	})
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
	allowedSlice := sortedLibraryIDs(storage.AllowedLibraryIDSlice(allowedLibs))

	// Filter strictly to libraries where caller has can_browse = 1 IN SQL before
	// applying LIMIT so unshared entries between shared works never stall sync.
	filtered, nextSeq, hasMore, err := s.store.ChangesSinceForLibraries(r.Context(), s.id.NodeID, afterSeq, limit, allowedSlice)
	if err != nil {
		http.Error(w, "catalog changes failed", http.StatusInternalServerError)
		return
	}
	resp := CatalogChangesResponse{
		NodeID:           s.id.NodeID,
		MaxSeq:           nextSeq,
		HasMore:          hasMore,
		PermVersion:      caller.GrantedPermVersion,
		AllowedLibraries: allowedSlice,
		Entries:          filtered,
	}
	if !hasMore && r.URL.Query().Get("includeHash") == "1" {
		if hash, _, _, herr := s.store.CatalogManifestHash(r.Context(), s.id.NodeID, allowedSlice); herr == nil {
			resp.SnapshotHash = hash
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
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
		files, _ := s.store.ListMediaFiles(r.Context(), mid)
		codec, hasAV1 := summarizeAllowedCodecs(files, allowedLibs)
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
			VideoCodec:       codec,
			HasAV1:           hasAV1,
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
	playLibs, _ := s.store.AllowedPlayLibraryIDs(r.Context(), caller.NodeID)

	// Sanitize remote files: ONLY FileID and specs, NEVER RootPath or RelPath!
	specs := make([]RemoteFileSpec, 0, len(files))
	allowedEds := map[identity.EditionID]bool{}
	for _, f := range files {
		if !allowedLibs[f.LibraryID] {
			continue
		}
		allowedEds[f.EditionID] = true
		specs = append(specs, RemoteFileSpec{
			FileID:      f.FileID,
			NodeID:      s.id.NodeID,
			LibraryID:   f.LibraryID,
			EditionID:   f.EditionID,
			DurationMs:  f.DurationMs,
			VideoCodec:  f.VideoCodec,
			AudioCodec:  f.AudioCodec,
			Container:   f.Container,
			Width:       f.Width,
			Height:      f.Height,
			SizeBytes:   f.SizeBytes,
			ContentHash: f.ContentHash,
			Available:   f.Available,
			CanPlay:     playLibs[f.LibraryID],
		})
	}
	visibleEds := make([]identity.Edition, 0, len(allowedEds))
	for _, ed := range eds {
		if allowedEds[ed.EditionID] {
			visibleEds = append(visibleEds, ed)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(RemoteWorkDetail{
		NodeID:       s.id.NodeID,
		Work:         wk,
		Relations:    rel,
		Editions:     visibleEds,
		Files:        specs,
		CanTranscode: s.CanTranscode(),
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
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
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
	allowedSlice := sortedLibraryIDs(storage.AllowedLibraryIDSlice(allowedLibs))
	if len(allowedSlice) == 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(RemoteSearchResponse{Summaries: []RemoteSummary{}, Total: 0, Page: page, Size: limit})
		return
	}
	ids, total, err := s.store.QueryWorksFiltered(r.Context(), storage.WorkFilter{
		Query: q, LibraryIDs: allowedSlice, Page: page, PageSize: limit,
	})
	if err != nil {
		http.Error(w, "search failed", http.StatusInternalServerError)
		return
	}
	out := make([]RemoteSummary, 0, len(ids))
	for _, mid := range ids {
		wk, err := s.store.GetWork(r.Context(), mid)
		if err != nil {
			continue
		}
		rel, _ := s.store.GetWorkRelations(r.Context(), mid)
		eds, _ := s.store.ListEditions(r.Context(), mid)
		files, _ := s.store.ListMediaFiles(r.Context(), mid)
		codec, hasAV1 := summarizeAllowedCodecs(files, allowedLibs)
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
			VideoCodec:       codec,
			HasAV1:           hasAV1,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(RemoteSearchResponse{
		Summaries: out,
		Total:     total,
		Page:      page,
		Size:      limit,
	})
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

func sortedLibraryIDs(in []identity.LibraryID) []identity.LibraryID {
	out := make([]identity.LibraryID, len(in))
	copy(out, in)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func summarizeAllowedCodecs(files []identity.MediaFile, allowed map[identity.LibraryID]bool) (string, bool) {
	var primary string
	var hasAV1 bool
	for _, f := range files {
		if !allowed[f.LibraryID] || !f.Available {
			continue
		}
		c := strings.ToLower(strings.TrimSpace(f.VideoCodec))
		if primary == "" && c != "" {
			primary = c
		}
		if c == "av1" || c == "av01" {
			hasAV1 = true
			primary = "av1"
		}
	}
	return primary, hasAV1
}

// FetchCatalogManifest fetches the caller's authorized catalog manifest from
// peerRec over pinned mTLS 1.3.
func FetchCatalogManifest(ctx context.Context, localID Identity, peerRec storage.PairedPeer) (CatalogManifestResponse, error) {
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 10*time.Second)
	defer cli.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+peerRec.Address+"/peer/v1/catalog/manifest", nil)
	if err != nil {
		return CatalogManifestResponse{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return CatalogManifestResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return CatalogManifestResponse{}, fmt.Errorf("peer: catalog manifest denied (403)")
	}
	if resp.StatusCode != http.StatusOK {
		return CatalogManifestResponse{}, fmt.Errorf("peer: catalog manifest HTTP %d", resp.StatusCode)
	}
	var out CatalogManifestResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return CatalogManifestResponse{}, err
	}
	return out, nil
}

// FetchCatalogSnapshot fetches one deterministic page of the caller's active
// authorized catalog snapshot from peerRec.
func FetchCatalogSnapshot(ctx context.Context, localID Identity, peerRec storage.PairedPeer, offset, limit int) (CatalogSnapshotResponse, error) {
	if limit <= 0 {
		limit = 1000
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 20*time.Second)
	defer cli.CloseIdleConnections()
	u := fmt.Sprintf("https://%s/peer/v1/catalog/snapshot?offset=%d&limit=%d", peerRec.Address, offset, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return CatalogSnapshotResponse{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return CatalogSnapshotResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return CatalogSnapshotResponse{}, fmt.Errorf("peer: catalog snapshot denied (403)")
	}
	if resp.StatusCode != http.StatusOK {
		return CatalogSnapshotResponse{}, fmt.Errorf("peer: catalog snapshot HTTP %d", resp.StatusCode)
	}
	var out CatalogSnapshotResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return CatalogSnapshotResponse{}, err
	}
	return out, nil
}

// FetchCatalogChanges pulls incremental lightweight catalog entries from
// peerRec with seq > afterSeq over pinned mTLS 1.3.
func FetchCatalogChanges(ctx context.Context, localID Identity, peerRec storage.PairedPeer, afterSeq int64, limit int) (CatalogChangesResponse, error) {
	if limit <= 0 {
		limit = 500
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 10*time.Second)
	defer cli.CloseIdleConnections()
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
	defer cli.CloseIdleConnections()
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
	defer cli.CloseIdleConnections()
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

// SearchRemotePeer runs a paginated distributed full-text query against peerRec.
func SearchRemotePeer(ctx context.Context, localID Identity, peerRec storage.PairedPeer, query string, page, limit int) (RemoteSearchResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 24
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 3*time.Second)
	defer cli.CloseIdleConnections()
	u := fmt.Sprintf("https://%s/peer/v1/search?q=%s&page=%d&limit=%d", peerRec.Address, url.QueryEscape(query), page, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return RemoteSearchResponse{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return RemoteSearchResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RemoteSearchResponse{}, fmt.Errorf("peer: search HTTP %d", resp.StatusCode)
	}
	var wire RemoteSearchResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&wire); err != nil {
		return RemoteSearchResponse{}, err
	}
	return wire, nil
}
