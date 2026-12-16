package migrate

import (
	"context"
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

// PreviewRow describes the computed merge decision for one work.
type PreviewRow struct {
	Code            string           `json:"code"`
	MediaID         identity.MediaID `json:"mediaId"`
	PeachSummary    string           `json:"peachSummary"`
	JellyfinSummary string           `json:"jellyfinSummary"`
	LocalSummary    string           `json:"localSummary"`
	Decision        string           `json:"decision"` // "merge", "hold_edition", "unmapped_skip"
	Reason          string           `json:"reason"`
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

type mergedCandidate struct {
	key             string
	code            string
	namespace       string
	peach           *PeachRecord
	jellyfin        *JellyfinRecord
	localWork       *identity.Work
	localEditions   []identity.Edition
	localFiles      []identity.MediaFile
	matchedEdID     identity.EditionID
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
// media.db (respecting field_locks), records external_identities, syncs
// catalog.db, merges userdata.db favorites & timeline-verified playback
// progress, routes edition mismatches to review_items, and logs the batch.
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

	peachInstance := strings.TrimSpace(req.PeachDBPath)
	jfInstance := strings.TrimRight(strings.TrimSpace(req.JellyfinURL), "/")

	for _, c := range cands {
		if c.unmatched {
			continue
		}
		var mid identity.MediaID
		if c.localWork != nil {
			mid = c.localWork.MediaID
		} else if c.namespace != "" && c.code != "" {
			mid, _ = identity.MediaIDForCode(c.namespace, c.code)
		} else {
			continue
		}

		// 1. Metadata merge (Peach takes priority over Jellyfin; existing field_locks always win).
		if req.ImportMetadata {
			upd := storage.WorkMetadataUpdate{
				MediaID:   mid,
				Namespace: c.namespace,
				Code:      c.code,
				Source:    storage.SourceImport,
			}
			if c.peach != nil {
				upd.Title = c.peach.Title
				upd.StudioName = c.peach.Studio
				upd.SeriesName = c.peach.Series
				upd.ReleaseDate = c.peach.ReleaseDate
				upd.Synopsis = c.peach.Synopsis
				upd.Performers = c.peach.Performers
				upd.Tags = c.peach.Tags
			}
			if c.jellyfin != nil {
				if upd.Title == "" {
					upd.Title = c.jellyfin.Title
				}
				if upd.StudioName == "" {
					upd.StudioName = c.jellyfin.Studio
				}
				if upd.ReleaseDate == "" {
					upd.ReleaseDate = c.jellyfin.ReleaseDate
				}
				if upd.Synopsis == "" {
					upd.Synopsis = c.jellyfin.Synopsis
				}
				if len(upd.Performers) == 0 {
					upd.Performers = c.jellyfin.Performers
				}
				if len(upd.Tags) == 0 {
					upd.Tags = c.jellyfin.Tags
				}
			}
			w, err := store.UpsertWork(ctx, upd)
			if err != nil {
				return rep, storage.ImportBatch{}, err
			}
			if len(c.localFiles) > 0 {
				_ = store.SyncLocalCatalogAvailability(ctx, w.MediaID, c.localFiles[0].LibraryID)
			}
		}

		// 2. Record external identities for strict idempotency on repeat runs.
		if c.peach != nil && c.peach.ExternalID != "" {
			_ = store.UpsertExternalIdentity(ctx, "peach", peachInstance, c.peach.ExternalID, mid, c.matchedEdID, 0.98, `{"source":"peach"}`)
		}
		if c.jellyfin != nil && c.jellyfin.ExternalID != "" {
			_ = store.UpsertExternalIdentity(ctx, "jellyfin", jfInstance, c.jellyfin.ExternalID, mid, c.matchedEdID, 0.98, `{"source":"jellyfin"}`)
		}

		// 3. Favorites & ratings merge into userdata.db.
		if req.ImportFavorites {
			curFav, _ := store.GetFavorite(ctx, mid)
			favored := curFav.Favored
			rating := curFav.Rating
			if c.peach != nil {
				favored = favored || c.peach.Favored
				if c.peach.Rating > rating {
					rating = c.peach.Rating
				}
			}
			if c.jellyfin != nil {
				favored = favored || c.jellyfin.Favored
			}
			if favored != curFav.Favored || rating != curFav.Rating {
				_, _ = store.SetFavorite(ctx, mid, favored, rating, curFav.Note)
			}
		}

		// 4. Playback progress — ONLY when edition timeline matches; otherwise hold & queue review!
		if req.ImportProgress {
			srcPos, srcDur, srcPlayed := pickSourceProgress(c.peach, c.jellyfin)
			if srcPos > 0 || srcPlayed {
				if c.editionMismatch || c.matchedEdID == "" {
					// Deterministic reviewID per (mediaID, "edition_mismatch") so repeat Apply is idempotent!
					revID := "edmis-" + string(mid)
					_, _ = store.UpsertReviewItem(ctx, storage.ReviewItem{
						ReviewID: revID,
						MediaID:  mid,
						Kind:     "edition_mismatch",
						Summary:  fmt.Sprintf("Progress held: source duration %dm differs from local edition", srcDur/60000),
						Candidates: []storage.ReviewCandidate{
							{Source: "Imported progress", Confidence: 0.7, Fields: map[string]string{
								"duration": fmt.Sprintf("%d min", srcDur/60000),
								"position": fmt.Sprintf("%d min", srcPos/60000),
							}},
						},
						Status: "pending",
					})
				} else {
					_, _ = store.RecordEditionProgress(ctx, mid, c.matchedEdID, srcPos, srcDur, srcPlayed)
				}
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

	// Build local lookup indices (by MediaID, code, and filename).
	localByID := map[identity.MediaID]*identity.Work{}
	localByCode := map[string]*identity.Work{}
	localFilesByBase := map[string]identity.MediaFile{}
	libs, _ := store.ListLibraries(ctx)
	for _, lib := range libs {
		for _, root := range lib.Roots {
			files, _ := store.ListLibraryRootFiles(ctx, lib.LibraryID, root)
			for _, mf := range files {
				localFilesByBase[strings.ToLower(filepath.Base(mf.RelPath))] = mf
				if _, seen := localByID[mf.MediaID]; !seen {
					if w, err := store.GetWork(ctx, mf.MediaID); err == nil {
						wc := w
						localByID[w.MediaID] = &wc
						if w.Code != "" {
							localByCode[strings.ToUpper(w.Code)] = &wc
						}
					}
				}
			}
		}
	}

	// Infer root path mappings from matching basenames.
	inferMapping := func(srcPath string) {
		if srcPath == "" {
			return
		}
		norm := strings.ReplaceAll(srcPath, `\`, "/")
		base := strings.ToLower(filepath.Base(norm))
		if mf, ok := localFilesByBase[base]; ok {
			srcDir := filepath.ToSlash(filepath.Dir(norm))
			if srcDir != "." && srcDir != "" && mf.RootPath != "" {
				rep.InferredMappings[srcDir] = mf.RootPath
			}
		}
	}

	// Group Peach & Jellyfin records by canonical code (or external ID fallback).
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

	for i := range peachRecs {
		pr := &peachRecs[i]
		inferMapping(pr.FilePath)
		key := strings.ToUpper(pr.Code)
		if key == "" {
			key = "PEACH:" + pr.ExternalID
		}
		c := getOrCreate(key, pr.Namespace, pr.Code)
		c.peach = pr
	}
	for i := range jfRecs {
		jr := &jfRecs[i]
		inferMapping(jr.FilePath)
		key := strings.ToUpper(jr.Code)
		if key == "" {
			key = "JF:" + jr.ExternalID
		}
		c := getOrCreate(key, jr.Namespace, jr.Code)
		c.jellyfin = jr
	}
	sort.Strings(order)

	peachInstance := strings.TrimSpace(req.PeachDBPath)
	jfInstance := strings.TrimRight(strings.TrimSpace(req.JellyfinURL), "/")

	var cands []*mergedCandidate
	for _, k := range order {
		c := byKey[k]
		// Stage 1: Existing external identity lookup.
		if c.peach != nil {
			if mid, _, ok, _ := store.LookupExternalIdentity(ctx, "peach", peachInstance, c.peach.ExternalID); ok {
				if w, err := store.GetWork(ctx, mid); err == nil {
					wc := w
					c.localWork = &wc
				}
			}
		}
		if c.localWork == nil && c.jellyfin != nil {
			if mid, _, ok, _ := store.LookupExternalIdentity(ctx, "jellyfin", jfInstance, c.jellyfin.ExternalID); ok {
				if w, err := store.GetWork(ctx, mid); err == nil {
					wc := w
					c.localWork = &wc
				}
			}
		}
		// Stage 2: Canonical code match against local works.
		if c.localWork == nil && c.code != "" {
			if w, ok := localByCode[strings.ToUpper(c.code)]; ok {
				c.localWork = w
			}
		}
		// Stage 3: Filename / mapped path match.
		if c.localWork == nil {
			for _, sp := range []string{firstPath(c.peach, c.jellyfin)} {
				if sp == "" {
					continue
				}
				base := strings.ToLower(filepath.Base(strings.ReplaceAll(sp, `\`, "/")))
				if mf, ok := localFilesByBase[base]; ok {
					c.localWork = localByID[mf.MediaID]
				}
			}
		}

		row := PreviewRow{
			Code:            c.code,
			PeachSummary:    summarizePeach(c.peach),
			JellyfinSummary: summarizeJellyfin(c.jellyfin),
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
			c.localEditions, _ = store.ListEditions(ctx, c.localWork.MediaID)
			c.localFiles, _ = store.ListMediaFiles(ctx, c.localWork.MediaID)
			if len(c.localFiles) > 0 {
				row.LocalSummary = fmt.Sprintf("%s (%dm)", filepath.Base(c.localFiles[0].RelPath), c.localFiles[0].DurationMs/60000)
			}

			// Timeline check for imported progress.
			srcPos, srcDur, srcPlayed := pickSourceProgress(c.peach, c.jellyfin)
			if srcPos > 0 || srcPlayed {
				matched := false
				for _, ed := range c.localEditions {
					srcEd := identity.Edition{MediaID: ed.MediaID, CutKind: ed.CutKind, DurationMs: srcDur}
					if srcDur == 0 || ed.DurationMs == 0 || identity.SameTimeline(srcEd, ed) {
						c.matchedEdID = ed.EditionID
						matched = true
						break
					}
				}
				if !matched {
					c.editionMismatch = true
				}
			} else if len(c.localEditions) > 0 {
				c.matchedEdID = c.localEditions[0].EditionID
			}

			if c.editionMismatch {
				row.Decision = "hold_edition"
				row.Reason = "Hold progress · different edition duration"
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

func pickSourceProgress(p *PeachRecord, j *JellyfinRecord) (posMs, durMs int64, played bool) {
	if j != nil && (j.PositionMs > 0 || j.Played) {
		return j.PositionMs, j.DurationMs, j.Played
	}
	if p != nil && (p.PositionMs > 0 || p.PlayCount > 0) {
		return p.PositionMs, p.DurationMs, p.PlayCount > 0 && p.PositionMs == 0
	}
	return 0, 0, false
}

func firstPath(p *PeachRecord, j *JellyfinRecord) string {
	if j != nil && j.FilePath != "" {
		return j.FilePath
	}
	if p != nil {
		return p.FilePath
	}
	return ""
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
