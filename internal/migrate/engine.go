package migrate

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// Request configures one read-only unified migration preview or apply run.
type Request struct {
	PeachDBPath      string            `json:"peachDbPath"`
	PeachProfileID   string            `json:"peachProfileId"`
	JellyfinURL      string            `json:"jellyfinUrl"`
	JellyfinUserID   string            `json:"jellyfinUserId"`
	JellyfinToken    string            `json:"jellyfinToken"`
	JellyfinParentID string            `json:"jellyfinParentId"`
	RootMappings     map[string]string `json:"rootMappings"`
	ImportMetadata   bool              `json:"importMetadata"`
	ImportFavorites  bool              `json:"importFavorites"`
	ImportProgress   bool              `json:"importProgress"`
}

// PreviewRow describes the computed merge decision for one work or candidate.
type PreviewRow struct {
	Code            string           `json:"code"`
	MediaID         identity.MediaID `json:"mediaId"`
	PeachSummary    string           `json:"peachSummary"`
	JellyfinSummary string           `json:"jellyfinSummary"`
	LocalSummary    string           `json:"localSummary"`
	Decision        string           `json:"decision"` // "merge", "hold_edition", "unmapped_skip"
	Reason          string           `json:"reason"`
	Evidence        string           `json:"evidence,omitempty"`
}

// PreviewReport is the non-destructive Dry Run summary shown before Apply.
type PreviewReport struct {
	PeachCount       int               `json:"peachCount"`
	JellyfinCount    int               `json:"jellyfinCount"`
	MatchedCount     int               `json:"matchedCount"`
	ConflictCount    int               `json:"conflictCount"`
	UnmatchedCount   int               `json:"unmatchedCount"`
	DuplicateCount   int               `json:"duplicateCount"`
	InferredMappings map[string]string `json:"inferredMappings"`
	Rows             []PreviewRow      `json:"rows"`
}

type resolvedSourceItem struct {
	provider        string // "peach" or "jellyfin"
	instance        string
	externalID      string
	peach           *PeachRecord
	jellyfin        *JellyfinRecord
	code            string
	namespace       string
	filePath        string
	durationMs      int64
	positionMs      int64
	played          bool
	playCount       int
	favored         bool
	rating          int
	localWork       *identity.Work
	matchedEdID     identity.EditionID
	editionMismatch bool
	matchedBy       string
	mappedPath      string
	confidence      float64
	mismatchReason  string
}

type mergedCandidate struct {
	key             string
	code            string
	namespace       string
	items           []*resolvedSourceItem
	localWork       *identity.Work
	localFiles      []identity.MediaFile
	editionMismatch bool
	unmatched       bool
}

// Preview reads configured Peach and/or Jellyfin sources strictly read-only,
// infers root path mappings, and computes exact match/conflict decisions
// without modifying any database or file.
func Preview(ctx context.Context, store *storage.Store, req Request) (PreviewReport, error) {
	rep, _, err := buildPlan(ctx, store, req)
	return rep, err
}

// Apply executes the unified idempotent migration: commits metadata to
// media.db (respecting field_locks), records external_identities with matching
// evidence and edition bindings, publishes catalog.db revisions, merges
// userdata.db favorites & timeline-verified playback progress without regressing
// newer local state or duplicating watch history, routes edition mismatches to
// review_items, and logs the batch.
func Apply(ctx context.Context, store *storage.Store, req Request) (PreviewReport, storage.ImportBatch, error) {
	if !req.ImportMetadata && !req.ImportFavorites && !req.ImportProgress {
		req.ImportMetadata = true
		req.ImportFavorites = true
		req.ImportProgress = true
	}
	rep, cands, err := buildPlan(ctx, store, req)
	if err != nil {
		return rep, storage.ImportBatch{}, err
	}

	for _, c := range cands {
		if c.unmatched || c.localWork == nil {
			continue
		}
		mid := c.localWork.MediaID

		// 1. Metadata merge (Peach takes priority over Jellyfin; existing field_locks always win).
		if req.ImportMetadata {
			upd := storage.WorkMetadataUpdate{
				MediaID:   mid,
				Namespace: c.localWork.Namespace,
				Code:      c.localWork.Code,
				Source:    storage.SourceImport,
			}
			for _, it := range c.items {
				if it.peach == nil {
					continue
				}
				if upd.Title == "" {
					upd.Title = it.peach.Title
				}
				if upd.StudioName == "" {
					upd.StudioName = it.peach.Studio
				}
				if upd.SeriesName == "" {
					upd.SeriesName = it.peach.Series
				}
				if upd.ReleaseDate == "" {
					upd.ReleaseDate = it.peach.ReleaseDate
				}
				if upd.Synopsis == "" {
					upd.Synopsis = it.peach.Synopsis
				}
				if len(upd.Performers) == 0 {
					upd.Performers = it.peach.Performers
				}
				if len(upd.Tags) == 0 {
					upd.Tags = it.peach.Tags
				}
			}
			for _, it := range c.items {
				if it.jellyfin == nil {
					continue
				}
				if upd.Title == "" {
					upd.Title = it.jellyfin.Title
				}
				if upd.StudioName == "" {
					upd.StudioName = it.jellyfin.Studio
				}
				if upd.ReleaseDate == "" {
					upd.ReleaseDate = it.jellyfin.ReleaseDate
				}
				if upd.Synopsis == "" {
					upd.Synopsis = it.jellyfin.Synopsis
				}
				if len(upd.Performers) == 0 {
					upd.Performers = it.jellyfin.Performers
				}
				if len(upd.Tags) == 0 {
					upd.Tags = it.jellyfin.Tags
				}
			}
			w, err := store.UpsertWork(ctx, upd)
			if err != nil {
				return rep, storage.ImportBatch{}, err
			}
			_ = store.PublishWorkCatalogRevision(ctx, w.MediaID)
		}

		// 2. Record external identities per individual source record (never overwriting siblings!).
		for _, it := range c.items {
			if it.externalID == "" {
				continue
			}
			evBytes, _ := json.Marshal(map[string]any{
				"source":     it.provider,
				"matchedBy":  it.matchedBy,
				"mappedPath": it.mappedPath,
				"durationMs": it.durationMs,
			})
			_ = store.UpsertExternalIdentity(ctx, it.provider, it.instance, it.externalID, mid, it.matchedEdID, it.confidence, string(evBytes))
		}

		// 3. Favorites & ratings merge into userdata.db (monotonic union, no spurious writes).
		if req.ImportFavorites {
			curFav, _ := store.GetFavorite(ctx, mid)
			favored := curFav.Favored
			rating := curFav.Rating
			for _, it := range c.items {
				if it.favored {
					favored = true
				}
				if it.rating > rating {
					rating = it.rating
				}
			}
			if favored != curFav.Favored || rating != curFav.Rating {
				_, _ = store.SetFavorite(ctx, mid, favored, rating, curFav.Note)
			}
		}

		// 4. Playback progress — ONLY when edition timeline is verified (or exact file/external identity)!
		//    Uses ImportEditionProgress so repeat imports never regress newer local progress or duplicate history.
		if req.ImportProgress {
			// Process Jellyfin before Peach per matched edition so richer playback ticks lead,
			// while each distinct (provider, externalID) tracks its own watermark.
			ordered := make([]*resolvedSourceItem, len(c.items))
			copy(ordered, c.items)
			sort.SliceStable(ordered, func(i, j int) bool {
				if ordered[i].provider != ordered[j].provider {
					return ordered[i].provider == "jellyfin"
				}
				return ordered[i].externalID < ordered[j].externalID
			})
			for _, it := range ordered {
				if it.positionMs <= 0 && !it.played {
					continue
				}
				if it.editionMismatch || it.matchedEdID == "" {
					revID := "edmis-" + string(mid)
					if len(ordered) > 1 && it.durationMs > 0 {
						// Only split review IDs if distinct durations mismatch on the same work;
						// matching durations collapse to one deterministic review item per work.
						revID = fmt.Sprintf("edmis-%s-%d", string(mid), it.durationMs/1000)
					}
					summary := it.mismatchReason
					if summary == "" {
						summary = fmt.Sprintf("Progress held: source duration %dm differs from local edition", it.durationMs/60000)
					}
					_, _ = store.UpsertReviewItem(ctx, storage.ReviewItem{
						ReviewID: revID,
						MediaID:  mid,
						Kind:     "edition_mismatch",
						Summary:  summary,
						Candidates: []storage.ReviewCandidate{
							{Source: "Imported progress (" + it.provider + ")", Confidence: 0.7, Fields: map[string]string{
								"duration": fmt.Sprintf("%d min", it.durationMs/60000),
								"position": fmt.Sprintf("%d min", it.positionMs/60000),
							}},
						},
						Status: "pending",
					})
					continue
				}
				_, _ = store.ImportEditionProgress(ctx, it.provider, it.instance, it.externalID, mid, it.matchedEdID, it.positionMs, it.durationMs, it.played, it.playCount)
			}
		}
	}

	var srcParts []string
	if rep.PeachCount > 0 {
		srcParts = append(srcParts, fmt.Sprintf("Peach (%d)", rep.PeachCount))
	}
	if rep.JellyfinCount > 0 {
		srcParts = append(srcParts, fmt.Sprintf("Jellyfin (%d)", rep.JellyfinCount))
	}
	batch, err := store.RecordImportBatch(ctx, storage.ImportBatch{
		SourcesSummary: strings.Join(srcParts, " + "),
		MatchedCount:   rep.MatchedCount,
		ConflictCount:  rep.ConflictCount,
		UnmatchedCount: rep.UnmatchedCount,
	})
	if err != nil {
		return rep, storage.ImportBatch{}, err
	}
	_, _ = store.CreateTask(ctx, storage.TaskRecord{
		Kind:        "import",
		Title:       "Import · " + batch.SourcesSummary,
		Detail:      fmt.Sprintf("Matched %d · Conflicts %d · Unmatched %d", rep.MatchedCount, rep.ConflictCount, rep.UnmatchedCount),
		Status:      "completed",
		ProgressPct: 100,
	})
	return rep, batch, nil
}

func normNamespace(ns string) string {
	s := strings.ToLower(strings.TrimSpace(ns))
	if s == "" || s == "standard" {
		return identity.NamespaceStandard
	}
	return s
}

func normSlashPath(p string) string {
	return strings.ToLower(strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"), "/"))
}

func buildPlan(ctx context.Context, store *storage.Store, req Request) (PreviewReport, []*mergedCandidate, error) {
	rep := PreviewReport{
		InferredMappings: map[string]string{},
	}
	var peachRecs []PeachRecord
	var jfRecs []JellyfinRecord
	var err error

	if strings.TrimSpace(req.PeachDBPath) != "" {
		peachRecs, err = ReadPeachSQLite(ctx, req.PeachDBPath, req.PeachProfileID)
		if err != nil {
			return rep, nil, err
		}
		rep.PeachCount = len(peachRecs)
	}
	if strings.TrimSpace(req.JellyfinURL) != "" {
		jfRecs, err = ReadJellyfinItems(ctx, JellyfinOptions{
			ServerURL: req.JellyfinURL,
			UserID:    req.JellyfinUserID,
			Token:     req.JellyfinToken,
			ParentID:  req.JellyfinParentID,
		})
		if err != nil {
			return rep, nil, err
		}
		rep.JellyfinCount = len(jfRecs)
	}

	// Build local lookup indices by MediaID, (namespace, code), full normalized path, and basename slice.
	localByID := map[identity.MediaID]*identity.Work{}
	localByNSCode := map[string][]*identity.Work{}
	localFilesByFull := map[string]identity.MediaFile{}
	localFilesByBase := map[string][]identity.MediaFile{}
	libs, _ := store.ListLibraries(ctx)
	for _, lib := range libs {
		for _, root := range lib.Roots {
			files, _ := store.ListLibraryRootFiles(ctx, lib.LibraryID, root)
			for _, mf := range files {
				fullKey := normSlashPath(filepath.Join(mf.RootPath, filepath.FromSlash(mf.RelPath)))
				localFilesByFull[fullKey] = mf
				base := strings.ToLower(filepath.Base(mf.RelPath))
				localFilesByBase[base] = append(localFilesByBase[base], mf)
				if _, seen := localByID[mf.MediaID]; !seen {
					if w, err := store.GetWork(ctx, mf.MediaID); err == nil {
						wc := w
						localByID[w.MediaID] = &wc
						if w.Code != "" {
							k := normNamespace(w.Namespace) + ":" + strings.ToUpper(w.Code)
							localByNSCode[k] = append(localByNSCode[k], &wc)
						}
					}
				}
			}
		}
	}

	// Sort explicit RootMappings longest-prefix-first for deterministic matching.
	type rootMap struct {
		srcPrefix string
		dstRoot   string
	}
	var mappings []rootMap
	for src, dst := range req.RootMappings {
		ns := normSlashPath(src)
		nd := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(dst), `\`, "/"), "/")
		if ns != "" && nd != "" {
			mappings = append(mappings, rootMap{ns, nd})
		}
	}
	sort.Slice(mappings, func(i, j int) bool { return len(mappings[i].srcPrefix) > len(mappings[j].srcPrefix) })

	applyRootMapping := func(srcPath string) (identity.MediaFile, string, bool) {
		if srcPath == "" || len(mappings) == 0 {
			return identity.MediaFile{}, "", false
		}
		normSrc := normSlashPath(srcPath)
		for _, m := range mappings {
			if normSrc == m.srcPrefix || strings.HasPrefix(normSrc, m.srcPrefix+"/") {
				rel := strings.TrimPrefix(normSrc, m.srcPrefix)
				rel = strings.TrimPrefix(rel, "/")
				cand := normSlashPath(m.dstRoot + "/" + rel)
				if mf, ok := localFilesByFull[cand]; ok {
					return mf, m.dstRoot + "/" + rel, true
				}
			}
		}
		return identity.MediaFile{}, "", false
	}

	inferMapping := func(srcPath string) {
		if srcPath == "" {
			return
		}
		norm := strings.ReplaceAll(srcPath, `\`, "/")
		base := strings.ToLower(filepath.Base(norm))
		matches := localFilesByBase[base]
		if len(matches) != 1 {
			return
		}
		mf := matches[0]
		relSlash := filepath.ToSlash(filepath.Clean(mf.RelPath))
		lowNorm := strings.ToLower(norm)
		lowRel := "/" + strings.ToLower(relSlash)
		if strings.HasSuffix(lowNorm, lowRel) {
			prefix := norm[:len(norm)-len(lowRel)]
			if prefix != "" && mf.RootPath != "" {
				rep.InferredMappings[prefix] = mf.RootPath
			}
		}
	}

	peachInstance := strings.TrimSpace(req.PeachDBPath)
	jfInstance := strings.TrimRight(strings.TrimSpace(req.JellyfinURL), "/")

	var allItems []*resolvedSourceItem
	for i := range peachRecs {
		pr := &peachRecs[i]
		inferMapping(pr.FilePath)
		allItems = append(allItems, &resolvedSourceItem{
			provider:   "peach",
			instance:   peachInstance,
			externalID: pr.ExternalID,
			peach:      pr,
			code:       strings.ToUpper(strings.TrimSpace(pr.Code)),
			namespace:  normNamespace(pr.Namespace),
			filePath:   pr.FilePath,
			durationMs: pr.DurationMs,
			positionMs: pr.PositionMs,
			played:     pr.PlayCount > 0 && pr.PositionMs == 0,
			playCount:  pr.PlayCount,
			favored:    pr.Favored,
			rating:     pr.Rating,
		})
	}
	for i := range jfRecs {
		jr := &jfRecs[i]
		inferMapping(jr.FilePath)
		allItems = append(allItems, &resolvedSourceItem{
			provider:   "jellyfin",
			instance:   jfInstance,
			externalID: jr.ExternalID,
			jellyfin:   jr,
			code:       strings.ToUpper(strings.TrimSpace(jr.Code)),
			namespace:  normNamespace(jr.Namespace),
			filePath:   jr.FilePath,
			durationMs: jr.DurationMs,
			positionMs: jr.PositionMs,
			played:     jr.Played,
			playCount:  jr.PlayCount,
			favored:    jr.Favored,
		})
	}

	// Resolve each source item independently BEFORE grouping so multiple items
	// from the same provider sharing a code never overwrite one another.
	edCache := map[identity.MediaID][]identity.Edition{}
	getEditions := func(mid identity.MediaID) []identity.Edition {
		if eds, ok := edCache[mid]; ok {
			return eds
		}
		eds, _ := store.ListEditions(ctx, mid)
		edCache[mid] = eds
		return eds
	}

	for _, it := range allItems {
		var exactEdID identity.EditionID
		// Stage 1: Existing external identity (preserving stored edition_id!).
		if it.externalID != "" {
			if mid, storedEd, ok, _ := store.LookupExternalIdentity(ctx, it.provider, it.instance, it.externalID); ok {
				if w, err := store.GetWork(ctx, mid); err == nil {
					wc := w
					it.localWork = &wc
					exactEdID = storedEd
					it.matchedBy = "external_id"
					it.confidence = 1.0
				}
			}
		}
		// Stage 2: Explicit RootMappings exact file path match.
		if mf, mapped, ok := applyRootMapping(it.filePath); ok {
			if w, exists := localByID[mf.MediaID]; exists {
				if it.localWork == nil || it.localWork.MediaID == w.MediaID {
					it.localWork = w
					if exactEdID == "" {
						exactEdID = mf.EditionID
					}
					if it.matchedBy == "" {
						it.matchedBy = "root_mapping"
						it.confidence = 0.99
					}
					it.mappedPath = mapped
				}
			}
		}
		// Stage 3: Canonical (namespace, code) match.
		if it.localWork == nil && it.code != "" {
			k := it.namespace + ":" + it.code
			if matches := localByNSCode[k]; len(matches) == 1 {
				it.localWork = matches[0]
				it.matchedBy = "namespace_code"
				it.confidence = 0.95
			}
		}
		// Stage 4: Unique basename fallback (only when exactly 1 local file shares that name).
		if it.localWork == nil && it.filePath != "" {
			base := strings.ToLower(filepath.Base(strings.ReplaceAll(it.filePath, `\`, "/")))
			if matches := localFilesByBase[base]; len(matches) == 1 {
				if w, ok := localByID[matches[0].MediaID]; ok {
					it.localWork = w
					it.matchedBy = "unique_basename"
					it.confidence = 0.85
				}
			}
		}

		if it.localWork == nil {
			continue
		}
		eds := getEditions(it.localWork.MediaID)
		resolveItemEdition(it, eds, exactEdID)
	}

	// Group resolved items by target MediaID (or unmatched code/externalID) without dropping any item.
	byKey := map[string]*mergedCandidate{}
	var order []string
	getOrCreate := func(key, ns, code string) *mergedCandidate {
		if c, ok := byKey[key]; ok {
			return c
		}
		c := &mergedCandidate{key: key, namespace: ns, code: code}
		byKey[key] = c
		order = append(order, key)
		return c
	}
	for _, it := range allItems {
		var key string
		if it.localWork != nil {
			key = "MID:" + string(it.localWork.MediaID)
		} else if it.code != "" {
			key = "UNM:" + it.namespace + ":" + it.code
		} else {
			key = "UNM:" + it.provider + ":" + it.externalID
		}
		c := getOrCreate(key, it.namespace, it.code)
		if c.localWork == nil && it.localWork != nil {
			c.localWork = it.localWork
		}
		c.items = append(c.items, it)
		if it.editionMismatch {
			c.editionMismatch = true
		}
	}
	sort.Strings(order)

	var cands []*mergedCandidate
	for _, k := range order {
		c := byKey[k]
		var peachSum, jfSum, ev []string
		for _, it := range c.items {
			if it.peach != nil {
				peachSum = append(peachSum, summarizePeach(it.peach))
			}
			if it.jellyfin != nil {
				jfSum = append(jfSum, summarizeJellyfin(it.jellyfin))
			}
			if it.matchedBy != "" {
				ev = append(ev, it.provider+":"+it.matchedBy)
			}
		}
		row := PreviewRow{
			Code:            c.code,
			PeachSummary:    joinOrDash(peachSum),
			JellyfinSummary: joinOrDash(jfSum),
			Evidence:        strings.Join(ev, ", "),
		}
		if row.Code == "" {
			row.Code = c.key
		}
		if c.localWork == nil {
			c.unmatched = true
			row.LocalSummary = "Root not mapped yet"
			row.Decision = "unmapped_skip"
			row.Reason = "No matching local media file found"
			rep.UnmatchedCount++
		} else {
			row.MediaID = c.localWork.MediaID
			c.localFiles, _ = store.ListMediaFiles(ctx, c.localWork.MediaID)
			if len(c.localFiles) > 0 {
				row.LocalSummary = fmt.Sprintf("%s (%dm)", filepath.Base(c.localFiles[0].RelPath), c.localFiles[0].DurationMs/60000)
			}
			if c.editionMismatch {
				row.Decision = "hold_edition"
				row.Reason = "Hold progress · unverified or mismatched edition duration"
				rep.ConflictCount++
				rep.MatchedCount++
			} else {
				row.Decision = "merge"
				row.Reason = "Merge automatically"
				rep.MatchedCount++
			}
		}
		rep.Rows = append(rep.Rows, row)
		cands = append(cands, c)
	}
	return rep, cands, nil
}

func resolveItemEdition(it *resolvedSourceItem, eds []identity.Edition, exactEdID identity.EditionID) {
	if len(eds) == 0 {
		if it.positionMs > 0 || it.played {
			it.editionMismatch = true
			it.mismatchReason = "Progress held: no local edition exists"
		}
		return
	}
	// If matched via stored ExternalIdentity or exact RootMappings file path, verify edition still exists
	// and does not contradict a known source duration.
	if exactEdID != "" {
		for _, ed := range eds {
			if ed.EditionID == exactEdID {
				if it.durationMs > 0 && ed.DurationMs > 0 {
					srcEd := identity.Edition{MediaID: ed.MediaID, CutKind: ed.CutKind, DurationMs: it.durationMs, PartCount: ed.PartCount}
					if !identity.SameTimeline(srcEd, ed) {
						it.editionMismatch = true
						it.mismatchReason = fmt.Sprintf("Progress held: source duration %dm differs from matched edition %dm", it.durationMs/60000, ed.DurationMs/60000)
						return
					}
				}
				it.matchedEdID = ed.EditionID
				return
			}
		}
	}

	needsProgress := it.positionMs > 0 || it.played
	if it.durationMs > 0 {
		var compat []identity.Edition
		for _, ed := range eds {
			srcEd := identity.Edition{MediaID: ed.MediaID, CutKind: ed.CutKind, DurationMs: it.durationMs, PartCount: ed.PartCount}
			if identity.SameTimeline(srcEd, ed) {
				compat = append(compat, ed)
			}
		}
		if len(compat) == 1 {
			it.matchedEdID = compat[0].EditionID
			return
		}
		if len(compat) > 1 {
			// Ambiguous multiple cuts with matching duration (no exact file path match).
			if needsProgress {
				it.editionMismatch = true
				it.mismatchReason = "Progress held: multiple local editions match source duration"
			}
			return
		}
		if needsProgress {
			it.editionMismatch = true
			it.mismatchReason = fmt.Sprintf("Progress held: source duration %dm differs from local edition", it.durationMs/60000)
		}
		return
	}

	// Unknown source duration (durationMs == 0) without exact ExternalIdentity or RootMappings match:
	// NEVER blindly assign progress to the first cut!
	if needsProgress {
		it.editionMismatch = true
		it.mismatchReason = "Progress held: source duration is unknown and cannot be matched safely to an edition"
	}
}

func joinOrDash(parts []string) string {
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, "; ")
}

func summarizePeach(p *PeachRecord) string {
	if p == nil {
		return "—"
	}
	parts := []string{"Metadata"}
	if p.Favored {
		parts = append(parts, "Favorite")
	}
	return strings.Join(parts, " + ")
}

func summarizeJellyfin(j *JellyfinRecord) string {
	if j == nil {
		return "—"
	}
	if j.DurationMs > 0 && j.PositionMs > 0 {
		pct := (j.PositionMs * 100) / j.DurationMs
		return fmt.Sprintf("Watched %d%% · %dm", pct, j.DurationMs/60000)
	}
	if j.Favored {
		return "Favorited"
	}
	if j.Played {
		return "Played"
	}
	return "Indexed"
}
