package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// RefreshMode controls how Fetch merges discovered fields into an existing work.
const (
	ModeFillMissing = "missing"
	ModeFullRefresh = "full"
)

// BatchResult summarizes one Fetch run across one or more works.
type BatchResult struct {
	BatchID        string   `json:"batchId"`
	ProcessedWorks int      `json:"processedWorks"`
	UpdatedWorks   int      `json:"updatedWorks"`
	ConflictsFound int      `json:"conflictsFound"`
	PausedSources  []string `json:"pausedSources"`
	LogLines       []string `json:"logLines"`
}

type workSnapshot struct {
	Title       string   `json:"title"`
	StudioName  string   `json:"studioName"`
	SeriesName  string   `json:"seriesName"`
	ReleaseDate string   `json:"releaseDate"`
	Synopsis    string   `json:"synopsis"`
	Performers  []string `json:"performers"`
	Tags        []string `json:"tags"`
}

// Engine orchestrates registered metadata providers with TTL caching, lock
// protection, conflict detection, and undoable provenance.
type Engine struct {
	mu          sync.RWMutex
	store       *storage.Store
	providers   map[string]Provider
	credentials map[string]string // in-memory only; never persisted to media.db, logs, or sync
	cacheTTL    time.Duration
}

// NewEngine creates a Fetch Engine backed by store, seeds the 8-category
// Peach-compatible provider matrix into media.db, and registers the real Go
// adapters for every category. Remote network providers start disabled and
// marked "unverified" (or "waiting_auth" for API-key sources) so no unsolicited
// outbound HTTP traffic runs until the user explicitly enables a source.
func NewEngine(ctx context.Context, store *storage.Store) (*Engine, error) {
	if err := store.SeedFetchProviders(ctx, DefaultProviders()); err != nil {
		return nil, err
	}
	e := &Engine{
		store:       store,
		providers:   map[string]Provider{},
		credentials: map[string]string{},
		cacheTTL:    24 * time.Hour,
	}
	cli := NewSafeHTTPClient(10 * time.Second)
	lim := NewHostRateLimiter(750 * time.Millisecond)

	e.Register(LocalSidecarProvider{})
	e.Register(&ChainProvider{
		ProviderID: "official", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceStandard: true},
		Members: []Provider{
			&StructuredHTMLProvider{ProviderID: "prestige", Ver: "1", URLTemplate: "https://www.prestige-av.com/goods/goods_detail.php?sku=%s", StudioHint: "Prestige", Confidence: 0.95, Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "faleno", Ver: "1", URLTemplate: "https://faleno.jp/top/works/%s/", StudioHint: "FALENO", Confidence: 0.95, Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "dahlia", Ver: "1", URLTemplate: "https://dahlia-av.jp/works/%s/", StudioHint: "DAHLIA", Confidence: 0.95, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "general", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceStandard: true, "amateur": true, identity.NamespaceUncensored: true},
		Members: []Provider{
			&R18DevProvider{Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "avbase", Ver: "1", URLTemplate: "https://www.avbase.net/works/%s", Confidence: 0.90, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "category", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceUncensored: true, "amateur": true, identity.NamespaceStandard: true},
		Members: []Provider{
			&OnePondoProvider{Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "mgstage", Ver: "1", URLTemplate: "https://www.mgstage.com/product/product_detail/%s/", Confidence: 0.91, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "fc2", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceFC2: true},
		Members: []Provider{
			&StructuredHTMLProvider{ProviderID: "fc2_product", Ver: "1", URLTemplate: "https://adult.contents.fc2.com/article/%s/", StudioHint: "FC2", Confidence: 0.88, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "amane_opt", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceStandard: true, identity.NamespaceFC2: true},
		Members: []Provider{
			&StructuredHTMLProvider{ProviderID: "airav", Ver: "1", URLTemplate: "https://www.airav.wiki/video/%s", Confidence: 0.80, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "western", Ver: "1",
		Namespaces: map[string]bool{"western": true, "local": true},
		Members: []Provider{
			&GraphQLProvider{ProviderID: "stashdb", Endpoint: "https://stashdb.org/graphql", APIKey: "", Client: cli},
			&ThePornDBProvider{APIKeyFn: func() string { return e.Credential("theporndb") }, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "people", Ver: "1",
		Members: []Provider{
			&GfriendsProvider{IndexURL: "https://cdn.jsdelivr.net/gh/gfriends/gfriends@master/Filetree.json", BaseURL: "https://cdn.jsdelivr.net/gh/gfriends/gfriends@master", Client: cli, Limiter: lim},
		},
	})
	return e, nil
}

// SetCredential stores an in-memory API key or cookie for providerID.
// Notes: credentials are never written to media.db, logs, exports, or peer sync.
func (e *Engine) SetCredential(providerID, secret string) {
	e.mu.Lock()
	if strings.TrimSpace(secret) == "" {
		delete(e.credentials, providerID)
	} else {
		e.credentials[providerID] = secret
	}
	e.mu.Unlock()
}

// Credential returns the in-memory credential for providerID (empty if unset).
func (e *Engine) Credential(providerID string) string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.credentials[providerID]
}

// IsRegistered reports whether a concrete adapter is registered for providerID.
func (e *Engine) IsRegistered(providerID string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.providers[providerID]
	return ok
}

// Register binds a concrete Provider adapter by its ID.
func (e *Engine) Register(p Provider) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.providers[p.ID()] = p
}

// FetchWork queries all enabled, matching providers for mediaID in priority
// order, merges non-conflicting fields while respecting field_locks, routes
// provider disagreements to review_items, and records provenance for undo.
func (e *Engine) FetchWork(ctx context.Context, mediaID identity.MediaID, mode, batchID string) (updated bool, conflict bool, logs []string, err error) {
	if batchID == "" {
		batchID = string(identity.NewFileID())
	}
	if mode == "" {
		mode = ModeFillMissing
	}
	w, err := e.store.GetWork(ctx, mediaID)
	if err != nil {
		return false, false, nil, err
	}
	rel, _ := e.store.GetWorkRelations(ctx, mediaID)
	locksList, _ := e.store.ListFieldLocks(ctx, mediaID)
	locked := map[string]bool{}
	for _, f := range locksList {
		locked[f] = true
	}
	files, _ := e.store.ListMediaFiles(ctx, mediaID)
	var filePath, rootPath string
	var primaryLibID identity.LibraryID
	for _, mf := range files {
		if primaryLibID == "" {
			primaryLibID = mf.LibraryID
		}
		if mf.Available {
			rootPath = mf.RootPath
			filePath = mf.RootPath + "/" + mf.RelPath
			primaryLibID = mf.LibraryID
			break
		}
	}

	recs, err := e.store.ListFetchProviders(ctx)
	if err != nil {
		return false, false, nil, err
	}

	q := LookupQuery{
		MediaID:   mediaID,
		Namespace: w.Namespace,
		Code:      w.Code,
		FilePath:  filePath,
		RootPath:  rootPath,
	}

	var candidates []Candidate
	for _, rec := range recs {
		if !rec.Enabled {
			continue
		}
		e.mu.RLock()
		prov, ok := e.providers[rec.ProviderID]
		e.mu.RUnlock()
		if !ok {
			continue
		}
		if !prov.SupportsNamespace(w.Namespace) {
			logs = append(logs, fmt.Sprintf("[fetch] %s %s skipped (namespace mismatch)", w.Code, rec.ProviderID))
			continue
		}

		cacheKey := fmt.Sprintf("%s:%s:%s", mediaID, prov.ID(), prov.Version())
		if mode != ModeFullRefresh {
			if cached, hit, _ := e.store.GetFetchCache(ctx, cacheKey); hit {
				if cached.Status == "ok" {
					var c Candidate
					if json.Unmarshal([]byte(cached.PayloadJSON), &c) == nil {
						candidates = append(candidates, c)
						logs = append(logs, fmt.Sprintf("[fetch] %s %s cache hit", w.Code, rec.ProviderID))
					}
				}
				continue
			}
		}

		start := time.Now()
		cand, lookupErr := prov.Lookup(ctx, q)
		latMs := int(time.Since(start).Milliseconds())

		if lookupErr != nil {
			switch {
			case errors.Is(lookupErr, ErrNamespaceSkip), errors.Is(lookupErr, ErrNotFound):
				_ = e.store.PutFetchCache(ctx, storage.FetchCacheEntry{
					CacheKey: cacheKey, MediaID: mediaID, ProviderID: prov.ID(),
					ProviderVersion: prov.Version(), Status: "missing", PayloadJSON: "{}",
				}, 6*time.Hour)
				logs = append(logs, fmt.Sprintf("[fetch] %s %s no match", w.Code, rec.ProviderID))
			case errors.Is(lookupErr, ErrUnauthorized):
				_ = e.store.UpdateFetchProvider(ctx, rec.ProviderID, rec.Enabled, rec.Priority, "waiting_auth", latMs, lookupErr.Error())
				logs = append(logs, fmt.Sprintf("[fetch] %s %s paused: authorization required", w.Code, rec.ProviderID))
			case errors.Is(lookupErr, ErrRateLimited):
				_ = e.store.UpdateFetchProvider(ctx, rec.ProviderID, rec.Enabled, rec.Priority, "rate_limited", latMs, lookupErr.Error())
				logs = append(logs, fmt.Sprintf("[fetch] %s %s rate limited; other sources continue", w.Code, rec.ProviderID))
			case errors.Is(lookupErr, ErrLayoutChanged):
				_ = e.store.UpdateFetchProvider(ctx, rec.ProviderID, rec.Enabled, rec.Priority, "paused", latMs, lookupErr.Error())
				logs = append(logs, fmt.Sprintf("[fetch] %s %s paused: unexpected structure", w.Code, rec.ProviderID))
			default:
				logs = append(logs, fmt.Sprintf("[fetch] %s %s transient error: %s", w.Code, rec.ProviderID, storage.RedactLog(lookupErr.Error())))
			}
			continue
		}

		_ = e.store.UpdateFetchProvider(ctx, rec.ProviderID, rec.Enabled, rec.Priority, "ready", latMs, "")
		rawCand, _ := json.Marshal(cand)
		_ = e.store.PutFetchCache(ctx, storage.FetchCacheEntry{
			CacheKey: cacheKey, MediaID: mediaID, ProviderID: prov.ID(),
			ProviderVersion: prov.Version(), Status: "ok", PayloadJSON: string(rawCand),
		}, e.cacheTTL)
		candidates = append(candidates, cand)
		logs = append(logs, fmt.Sprintf("[fetch] %s %s ok", w.Code, rec.ProviderID))
	}

	if len(candidates) == 0 {
		return false, false, logs, nil
	}

	// Detect field-level disagreements across enabled providers.
	conflictFields := detectConflicts(candidates)
	if len(conflictFields) > 0 {
		revCands := make([]storage.ReviewCandidate, 0, len(candidates)+1)
		revCands = append(revCands, storage.ReviewCandidate{
			Source:     "Current",
			Confidence: 1.0,
			Fields:     currentFieldMap(w, rel),
		})
		for _, c := range candidates {
			revCands = append(revCands, storage.ReviewCandidate{
				Source:     c.ProviderID,
				Confidence: c.Confidence,
				Fields:     c.FieldMap(),
			})
		}
		_, _ = e.store.UpsertReviewItem(ctx, storage.ReviewItem{
			MediaID:    mediaID,
			Kind:       "fetch_conflict",
			Summary:    fmt.Sprintf("Providers disagree on %s", strings.Join(conflictFields, ", ")),
			Candidates: revCands,
			Status:     "pending",
		})
		conflict = true
	}

	// Merge non-conflicting fields in priority order, strictly respecting locks.
	conflictSet := map[string]bool{}
	for _, f := range conflictFields {
		conflictSet[f] = true
	}

	prevSnap := snapshotWork(w, rel)
	upd := storage.WorkMetadataUpdate{
		MediaID:   mediaID,
		Namespace: w.Namespace,
		Code:      w.Code,
		Source:    storage.SourceFetch,
	}
	var applied []string
	winProvider := candidates[0].ProviderID

	pickStr := func(field, cur string, get func(Candidate) string) string {
		canon := storage.CanonicalFieldLockName(field)
		if locked[field] || locked[canon] || conflictSet[field] || conflictSet[canon] {
			return ""
		}
		if mode == ModeFillMissing && strings.TrimSpace(cur) != "" {
			return ""
		}
		for _, c := range candidates {
			if v := strings.TrimSpace(get(c)); v != "" && v != cur {
				applied = append(applied, canon)
				return v
			}
		}
		return ""
	}

	upd.Title = pickStr("title", w.Title, func(c Candidate) string { return c.Title })
	upd.StudioName = pickStr("studio", rel.StudioName, func(c Candidate) string { return c.Studio })
	upd.SeriesName = pickStr("series", rel.SeriesName, func(c Candidate) string { return c.Series })
	upd.ReleaseDate = pickStr("release_date", w.ReleaseDate, func(c Candidate) string { return c.ReleaseDate })
	upd.Synopsis = pickStr("synopsis", w.Synopsis, func(c Candidate) string { return c.Synopsis })

	if !locked["performers"] && !conflictSet["performers"] && (mode == ModeFullRefresh || len(rel.Performers) == 0) {
		for _, c := range candidates {
			if len(c.Performers) > 0 {
				upd.Performers = c.Performers
				upd.ReplacePerfs = mode == ModeFullRefresh
				applied = append(applied, "performers")
				break
			}
		}
	}
	if !locked["tags"] && !conflictSet["tags"] && (mode == ModeFullRefresh || len(rel.Tags) == 0) {
		for _, c := range candidates {
			if len(c.Tags) > 0 {
				upd.Tags = c.Tags
				upd.ReplaceTags = mode == ModeFullRefresh
				applied = append(applied, "tags")
				break
			}
		}
	}

	if len(applied) == 0 {
		return false, conflict, logs, nil
	}

	// Commit to media.db first, then sync catalog.db revision, and record undoable provenance.
	_, err = e.store.UpsertWork(ctx, upd)
	if err != nil {
		return false, conflict, logs, err
	}
	if primaryLibID != "" {
		if err := e.store.SyncLocalCatalogAvailability(ctx, mediaID, primaryLibID); err != nil {
			return false, conflict, logs, err
		}
	}
	prevBytes, _ := json.Marshal(prevSnap)
	_ = e.store.RecordFetchProvenance(ctx, storage.FetchProvenance{
		BatchID:          batchID,
		MediaID:          mediaID,
		ProviderID:       winProvider,
		PrevSnapshotJSON: string(prevBytes),
		AppliedFields:    applied,
	})
	logs = append(logs, fmt.Sprintf("[fetch] %s committed fields=%s (locked fields untouched)", w.Code, strings.Join(applied, ",")))
	return true, conflict, logs, nil
}

// UndoBatch restores the pre-fetch metadata snapshot for every work touched in
// batchID, leaving user-locked fields untouched.
func (e *Engine) UndoBatch(ctx context.Context, batchID string) error {
	rows, err := e.store.ListFetchProvenanceByBatch(ctx, batchID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if !r.UndoneAt.IsZero() {
			continue
		}
		var snap workSnapshot
		if err := json.Unmarshal([]byte(r.PrevSnapshotJSON), &snap); err != nil {
			continue
		}
		w, err := e.store.GetWork(ctx, r.MediaID)
		if err != nil {
			continue
		}
		_, err = e.store.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID:      r.MediaID,
			Namespace:    w.Namespace,
			Code:         w.Code,
			Title:        snap.Title,
			StudioName:   snap.StudioName,
			SeriesName:   snap.SeriesName,
			ReleaseDate:  snap.ReleaseDate,
			Synopsis:     snap.Synopsis,
			Performers:   snap.Performers,
			ReplacePerfs: true,
			Tags:         snap.Tags,
			ReplaceTags:  true,
			Source:       storage.SourceFetch, // still respects user field locks
		})
		if err != nil {
			return err
		}
		if fs, _ := e.store.ListMediaFiles(ctx, r.MediaID); len(fs) > 0 {
			_ = e.store.SyncLocalCatalogAvailability(ctx, r.MediaID, fs[0].LibraryID)
		}
	}
	return e.store.MarkFetchProvenanceUndone(ctx, batchID)
}

func detectConflicts(cands []Candidate) []string {
	if len(cands) < 2 {
		return nil
	}
	checks := map[string]map[string]bool{
		"release_date": {},
		"studio":       {},
		"performers":   {},
	}
	for _, c := range cands {
		if v := strings.TrimSpace(c.ReleaseDate); v != "" {
			checks["release_date"][v] = true
		}
		if v := strings.TrimSpace(c.Studio); v != "" {
			checks["studio"][strings.ToLower(v)] = true
		}
		if len(c.Performers) > 0 {
			cp := append([]string(nil), c.Performers...)
			sort.Strings(cp)
			checks["performers"][strings.ToLower(strings.Join(cp, ","))] = true
		}
	}
	var out []string
	for field, vals := range checks {
		if len(vals) > 1 {
			out = append(out, field)
		}
	}
	sort.Strings(out)
	return out
}

func snapshotWork(w identity.Work, rel storage.WorkRelations) workSnapshot {
	perfs := make([]string, 0, len(rel.Performers))
	for _, p := range rel.Performers {
		perfs = append(perfs, p.Name)
	}
	tags := make([]string, 0, len(rel.Tags))
	for _, t := range rel.Tags {
		tags = append(tags, t.Name)
	}
	return workSnapshot{
		Title:       w.Title,
		StudioName:  rel.StudioName,
		SeriesName:  rel.SeriesName,
		ReleaseDate: w.ReleaseDate,
		Synopsis:    w.Synopsis,
		Performers:  perfs,
		Tags:        tags,
	}
}

func currentFieldMap(w identity.Work, rel storage.WorkRelations) map[string]string {
	m := map[string]string{}
	if w.Title != "" {
		m["title"] = w.Title
	}
	if rel.StudioName != "" {
		m["studio"] = rel.StudioName
	}
	if rel.SeriesName != "" {
		m["series"] = rel.SeriesName
	}
	if w.ReleaseDate != "" {
		m["release_date"] = w.ReleaseDate
	}
	if w.Synopsis != "" {
		m["synopsis"] = w.Synopsis
	}
	if len(rel.Performers) > 0 {
		names := make([]string, 0, len(rel.Performers))
		for _, p := range rel.Performers {
			names = append(names, p.Name)
		}
		m["performers"] = strings.Join(names, ", ")
	}
	return m
}
