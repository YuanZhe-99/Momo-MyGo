// Package core implements Momo MyGo's unified single-node business engine.
// Both the native desktop UI and the local/peer HTTP API call Node directly.
package core

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/config"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
)

// ProtocolVersion is the version of Momo MyGo's local and peer HTTP API.
const ProtocolVersion = 1

// ErrAccessDenied reports a boundary violation such as a path escape or
// symlink traversal outside a registered library root.
var ErrAccessDenied = errors.New("core: access denied")

// Node is one complete Momo MyGo node (local management, API server backing,
// and peer catalog owner).
type Node struct {
	mu     sync.RWMutex
	dir    string
	cfg    config.NodeConfig
	store  *storage.Store
	clock  func() time.Time
	subSeq uint64
	subs   map[uint64]func()
}

// NodeStatus summarizes node health and library counts for the UI and API.
type NodeStatus struct {
	ProtocolVersion     int             `json:"protocolVersion"`
	ProductVersion      string          `json:"productVersion"`
	NodeID              identity.NodeID `json:"nodeId"`
	DisplayName         string          `json:"displayName"`
	RemoteAccessEnabled bool            `json:"remoteAccessEnabled"`
	PrivacyBlur         bool            `json:"privacyBlur"`
	LibraryCount        int             `json:"libraryCount"`
	GlobalWorks         int             `json:"globalWorks"`
	LocalWorks          int             `json:"localWorks"`
	TotalPeers          int             `json:"totalPeers"`
	OnlinePeers         int             `json:"onlinePeers"`
	ReviewPending       int             `json:"reviewPending"`
}

// CreateLibraryInput specifies a new local library to register.
type CreateLibraryInput struct {
	Name         string   `json:"name"`
	Roots        []string `json:"roots"`
	Mode         string   `json:"mode"`
	PathTemplate string   `json:"pathTemplate"`
}

// RegisterWorkInput creates or updates a local work, edition, and optional file
// in coordinated media.db -> catalog.db order.
type RegisterWorkInput struct {
	LibraryID    identity.LibraryID
	RawCode      string
	Title        string
	Synopsis     string
	EditionLabel string
	CutKind      string
	DurationMs   int64
	RootPath     string
	RelPath      string
	VideoCodec   string
	AudioCodec   string
	Container    string
	Width        int
	Height       int
	SizeBytes    int64
	Source       string
}

// CatalogSummary combines a deduplicated catalog entry with local metadata and
// user favorite state for one page of the library view.
type CatalogSummary struct {
	MediaID          identity.MediaID `json:"mediaId"`
	Namespace        string           `json:"namespace"`
	Code             string           `json:"code"`
	Title            string           `json:"title"`
	LocalAvailable   bool             `json:"localAvailable"`
	OnlinePeerCount  int              `json:"onlinePeerCount"`
	OfflinePeerCount int              `json:"offlinePeerCount"`
	EditionCount     int              `json:"editionCount"`
	Favored          bool             `json:"favored"`
	Rating           int              `json:"rating"`
	MetadataRevision int64            `json:"metadataRevision"`
	UpdatedAt        time.Time        `json:"updatedAt"`
}

// CatalogSummaryPage holds one paginated slice of CatalogSummary items.
type CatalogSummaryPage struct {
	Items []CatalogSummary `json:"items"`
	Total int              `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
}

// EditionDetail pairs an Edition with its own isolated playback progress.
type EditionDetail struct {
	Edition  identity.Edition        `json:"edition"`
	Progress storage.EditionProgress `json:"progress"`
}

// WorkDetail is the complete view of one Work with separate Editions, Files,
// field locks, and user state.
type WorkDetail struct {
	Work         identity.Work          `json:"work"`
	Editions     []EditionDetail        `json:"editions"`
	Files        []identity.MediaFile   `json:"files"`
	LockedFields []string               `json:"lockedFields"`
	Favorite     storage.FavoriteRecord `json:"favorite"`
}

// Open initializes a Node from data directory dir, loading or creating node.json
// and opening the three isolated SQLite databases.
// Inputs: ctx, data directory dir, optional controllable clock.
// Returns: an initialized Node or an error.
func Open(ctx context.Context, dir string, clock func() time.Time) (*Node, error) {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	cfg, err := config.LoadOrCreate(dir)
	if err != nil {
		return nil, err
	}
	st, err := storage.Open(ctx, dir, cfg.NodeID, clock)
	if err != nil {
		return nil, err
	}
	return &Node{
		dir:   dir,
		cfg:   cfg,
		store: st,
		clock: clock,
		subs:  map[uint64]func(){},
	}, nil
}

// Close closes the node's databases.
func (n *Node) Close() error { return n.store.Close() }

// Config returns a copy of the current node configuration.
func (n *Node) Config() config.NodeConfig {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cfg
}

// Store returns the underlying triple-database store.
func (n *Node) Store() *storage.Store { return n.store }

// Subscribe registers fn to be invoked asynchronously whenever node state changes.
// Returns: an unsubscribe function.
func (n *Node) Subscribe(fn func()) func() {
	n.mu.Lock()
	n.subSeq++
	id := n.subSeq
	n.subs[id] = fn
	n.mu.Unlock()
	return func() {
		n.mu.Lock()
		delete(n.subs, id)
		n.mu.Unlock()
	}
}

func (n *Node) notify() {
	n.mu.RLock()
	list := make([]func(), 0, len(n.subs))
	for _, fn := range n.subs {
		list = append(list, fn)
	}
	n.mu.RUnlock()
	for _, fn := range list {
		fn()
	}
}

// Status gathers live node metadata and database counts.
func (n *Node) Status(ctx context.Context) (NodeStatus, error) {
	cfg := n.Config()
	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return NodeStatus{}, err
	}
	globalWorks, localWorks, err := n.store.CatalogCounts(ctx)
	if err != nil {
		return NodeStatus{}, err
	}
	peers, err := n.store.PeerStats(ctx)
	if err != nil {
		return NodeStatus{}, err
	}
	pending, err := n.store.CountReviewPending(ctx)
	if err != nil {
		return NodeStatus{}, err
	}
	return NodeStatus{
		ProtocolVersion:     ProtocolVersion,
		ProductVersion:      version.Version,
		NodeID:              cfg.NodeID,
		DisplayName:         cfg.DisplayName,
		RemoteAccessEnabled: cfg.RemoteAccessEnabled,
		PrivacyBlur:         cfg.PrivacyBlur,
		LibraryCount:        len(libs),
		GlobalWorks:         globalWorks,
		LocalWorks:          localWorks,
		TotalPeers:          peers.TotalPeers,
		OnlinePeers:         peers.OnlinePeers,
		ReviewPending:       pending,
	}, nil
}

// CreateLibrary validates root directories and registers a new local library.
// Notes: Mode defaults to storage.ModeIndexOnly when omitted.
func (n *Node) CreateLibrary(ctx context.Context, in CreateLibraryInput) (storage.Library, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return storage.Library{}, errors.New("core: library name is required")
	}
	if len(in.Roots) == 0 {
		return storage.Library{}, errors.New("core: at least one root folder is required")
	}
	cleanRoots := make([]string, 0, len(in.Roots))
	for _, r := range in.Roots {
		abs, err := filepath.Abs(strings.TrimSpace(r))
		if err != nil {
			return storage.Library{}, err
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return storage.Library{}, fmt.Errorf("core: library root %q is not an accessible directory", r)
		}
		cleanRoots = append(cleanRoots, filepath.Clean(abs))
	}
	mode := in.Mode
	if mode != storage.ModeOrganize {
		mode = storage.ModeIndexOnly
	}
	lib, err := n.store.CreateLibrary(ctx, storage.Library{
		Name:         name,
		Roots:        cleanRoots,
		Mode:         mode,
		PathTemplate: in.PathTemplate,
	})
	if err != nil {
		return storage.Library{}, err
	}
	n.notify()
	return lib, nil
}

// ListLibraries returns all configured local libraries.
func (n *Node) ListLibraries(ctx context.Context) ([]storage.Library, error) {
	return n.store.ListLibraries(ctx)
}

// RegisterWork commits a work, edition, and optional local media file to
// media.db first, then updates the lightweight catalog.db entry with the new
// metadata revision.
func (n *Node) RegisterWork(ctx context.Context, in RegisterWorkInput) (identity.Work, identity.Edition, identity.MediaFile, error) {
	parsed := identity.ParseCode(in.RawCode)
	var mid identity.MediaID
	var err error
	if parsed.Matched {
		mid, err = identity.MediaIDForCode(parsed.Namespace, parsed.Code)
		if err != nil {
			return identity.Work{}, identity.Edition{}, identity.MediaFile{}, err
		}
	} else {
		mid = identity.NewLocalMediaID()
	}

	rawCodes := []string{}
	if strings.TrimSpace(in.RawCode) != "" {
		rawCodes = []string{strings.TrimSpace(in.RawCode)}
	}
	src := in.Source
	if src == "" {
		src = storage.SourceUser
	}
	w, err := n.store.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID:   mid,
		Namespace: parsed.Namespace,
		Code:      parsed.Code,
		RawCodes:  rawCodes,
		Title:     in.Title,
		Synopsis:  in.Synopsis,
		Source:    src,
	})
	if err != nil {
		return identity.Work{}, identity.Edition{}, identity.MediaFile{}, err
	}

	label := strings.TrimSpace(in.EditionLabel)
	if label == "" {
		label = "Original"
	}
	ed, err := n.store.AddEdition(ctx, identity.Edition{
		MediaID:    w.MediaID,
		Label:      label,
		CutKind:    in.CutKind,
		DurationMs: in.DurationMs,
	})
	if err != nil {
		return identity.Work{}, identity.Edition{}, identity.MediaFile{}, err
	}

	var mf identity.MediaFile
	if in.RelPath != "" && in.LibraryID != "" {
		mf, err = n.store.AddMediaFile(ctx, identity.MediaFile{
			MediaID:    w.MediaID,
			EditionID:  ed.EditionID,
			LibraryID:  in.LibraryID,
			RootPath:   in.RootPath,
			RelPath:    in.RelPath,
			SizeBytes:  in.SizeBytes,
			DurationMs: in.DurationMs,
			VideoCodec: in.VideoCodec,
			AudioCodec: in.AudioCodec,
			Container:  in.Container,
			Width:      in.Width,
			Height:     in.Height,
			Available:  true,
		})
		if err != nil {
			return identity.Work{}, identity.Edition{}, identity.MediaFile{}, err
		}
	}

	if _, err := n.store.UpsertLocalCatalogEntry(ctx, w.MediaID, in.LibraryID, w.Namespace, w.Code, storage.AvailabilityAvailable, w.MetadataRevision); err != nil {
		return identity.Work{}, identity.Edition{}, identity.MediaFile{}, err
	}
	n.notify()
	return w, ed, mf, nil
}

// ListCatalogPage queries one paginated slice of deduplicated global works and
// hydrates only that page with local metadata and user favorite status.
func (n *Node) ListCatalogPage(ctx context.Context, q storage.CatalogQuery) (CatalogSummaryPage, error) {
	page, err := n.store.QueryGlobalCatalog(ctx, q)
	if err != nil {
		return CatalogSummaryPage{}, err
	}
	ids := make([]identity.MediaID, len(page.Items))
	for i, it := range page.Items {
		ids[i] = it.MediaID
	}
	works, err := n.store.ListWorksByIDs(ctx, ids)
	if err != nil {
		return CatalogSummaryPage{}, err
	}

	out := make([]CatalogSummary, 0, len(page.Items))
	for _, it := range page.Items {
		w := works[it.MediaID]
		eds, _ := n.store.ListEditions(ctx, it.MediaID)
		fav, _ := n.store.GetFavorite(ctx, it.MediaID)
		title := w.Title
		if title == "" {
			title = it.Code
		}
		out = append(out, CatalogSummary{
			MediaID:          it.MediaID,
			Namespace:        it.Namespace,
			Code:             it.Code,
			Title:            title,
			LocalAvailable:   it.LocalAvailable,
			OnlinePeerCount:  it.OnlinePeerCount,
			OfflinePeerCount: it.OfflinePeerCount,
			EditionCount:     len(eds),
			Favored:          fav.Favored,
			Rating:           fav.Rating,
			MetadataRevision: it.MetadataRevision,
			UpdatedAt:        it.UpdatedAt,
		})
	}
	return CatalogSummaryPage{
		Items: out,
		Total: page.Total,
		Page:  page.Page,
		Size:  page.Size,
	}, nil
}

// GetWorkDetail loads a work's metadata, separate editions with independent
// progress, local media files, locked fields, and favorite state.
func (n *Node) GetWorkDetail(ctx context.Context, mediaID identity.MediaID) (WorkDetail, error) {
	w, err := n.store.GetWork(ctx, mediaID)
	if err != nil {
		return WorkDetail{}, err
	}
	eds, err := n.store.ListEditions(ctx, mediaID)
	if err != nil {
		return WorkDetail{}, err
	}
	edDetails := make([]EditionDetail, 0, len(eds))
	for _, ed := range eds {
		prog, err := n.store.GetEditionProgress(ctx, ed.EditionID)
		if err != nil {
			return WorkDetail{}, err
		}
		edDetails = append(edDetails, EditionDetail{Edition: ed, Progress: prog})
	}
	files, err := n.store.ListMediaFiles(ctx, mediaID)
	if err != nil {
		return WorkDetail{}, err
	}
	locks, err := n.store.ListFieldLocks(ctx, mediaID)
	if err != nil {
		return WorkDetail{}, err
	}
	fav, err := n.store.GetFavorite(ctx, mediaID)
	if err != nil {
		return WorkDetail{}, err
	}
	return WorkDetail{
		Work:         w,
		Editions:     edDetails,
		Files:        files,
		LockedFields: locks,
		Favorite:     fav,
	}, nil
}

// SetFieldLock locks or unlocks one metadata field on mediaID.
func (n *Node) SetFieldLock(ctx context.Context, mediaID identity.MediaID, field string, locked bool) error {
	if err := n.store.SetFieldLock(ctx, mediaID, field, locked); err != nil {
		return err
	}
	n.notify()
	return nil
}

// SetFavorite updates favorite, rating, and note for mediaID in userdata.db.
func (n *Node) SetFavorite(ctx context.Context, mediaID identity.MediaID, favored bool, rating int, note string) (storage.FavoriteRecord, error) {
	rec, err := n.store.SetFavorite(ctx, mediaID, favored, rating, note)
	if err != nil {
		return storage.FavoriteRecord{}, err
	}
	n.notify()
	return rec, nil
}

// UpdateEditionProgress saves playback position strictly for one EditionID.
func (n *Node) UpdateEditionProgress(ctx context.Context, mediaID identity.MediaID, editionID identity.EditionID, positionMs, durationMs int64, completed bool) (storage.EditionProgress, error) {
	p, err := n.store.RecordEditionProgress(ctx, mediaID, editionID, positionMs, durationMs, completed)
	if err != nil {
		return storage.EditionProgress{}, err
	}
	n.notify()
	return p, nil
}

// SetPrivacyBlur persists the node's privacy blur setting.
func (n *Node) SetPrivacyBlur(enabled bool) error {
	n.mu.Lock()
	cfg := n.cfg
	cfg.PrivacyBlur = enabled
	if err := config.Save(n.dir, cfg); err != nil {
		n.mu.Unlock()
		return err
	}
	n.cfg = cfg
	n.mu.Unlock()
	n.notify()
	return nil
}

// ResolveLocalStreamFile validates fileID, confirms the resolved file lies
// strictly inside its registered library root (after symlink evaluation), and
// returns the safe absolute path and MIME type for streaming.
// Inputs: ctx and untrusted FileID.
// Returns: absolute file path, MIME content type, or ErrAccessDenied / error.
// Notes: prevents path traversal and symlink escapes out of registered roots.
func (n *Node) ResolveLocalStreamFile(ctx context.Context, fileID identity.FileID) (string, string, error) {
	if !identity.ValidID(string(fileID)) {
		return "", "", fmt.Errorf("%w: invalid FileID", ErrAccessDenied)
	}
	mf, err := n.store.GetMediaFile(ctx, fileID)
	if err != nil {
		return "", "", err
	}
	if !mf.Available {
		return "", "", fmt.Errorf("%w: file unavailable", ErrAccessDenied)
	}

	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return "", "", err
	}
	var allowedRoot string
	for _, lib := range libs {
		if lib.LibraryID != mf.LibraryID {
			continue
		}
		for _, r := range lib.Roots {
			if filepath.Clean(r) == filepath.Clean(mf.RootPath) {
				allowedRoot = r
				break
			}
		}
	}
	if allowedRoot == "" {
		return "", "", fmt.Errorf("%w: root not registered", ErrAccessDenied)
	}

	realRoot, err := filepath.EvalSymlinks(allowedRoot)
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve root: %v", ErrAccessDenied, err)
	}
	candidate := filepath.Join(realRoot, filepath.FromSlash(mf.RelPath))
	realFile, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(realRoot, realFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("%w: symlink or path escape blocked", ErrAccessDenied)
	}
	info, err := os.Stat(realFile)
	if err != nil || info.IsDir() {
		return "", "", fmt.Errorf("%w: not a regular file", ErrAccessDenied)
	}

	ct := mime.TypeByExtension(filepath.Ext(realFile))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return realFile, ct, nil
}
