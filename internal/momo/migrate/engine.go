package migrate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// Structured preview reason codes (used by localized UIs instead of raw text).
const (
	ReasonMergeAuto             = "merge_auto"
	ReasonHoldNoEdition         = "hold_no_edition"
	ReasonHoldDurationMismatch  = "hold_duration_mismatch"
	ReasonHoldAmbiguousEditions = "hold_ambiguous_editions"
	ReasonHoldUnknownDuration   = "hold_unknown_duration"
	ReasonSkipNoLocalFile       = "skip_no_local_file"
	ReasonSkipAmbiguousCode     = "skip_ambiguous_code"
)

// ProgressUpdate reports incremental phase progress during Preview or Apply.
type ProgressUpdate struct {
	Phase   string `json:"phase"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Percent int    `json:"percent"`
}

// SourceImportOptions controls which data categories are imported from one
// source (Peach or Jellyfin).
type SourceImportOptions struct {
	Metadata  bool `json:"metadata"`
	Covers    bool `json:"covers"`
	Entities  bool `json:"entities"`
	Favorites bool `json:"favorites"`
	Progress  bool `json:"progress"`
}

func (o SourceImportOptions) any() bool {
	return o.Metadata || o.Covers || o.Entities || o.Favorites || o.Progress
}

// Request configures one read-only unified migration preview or apply run.
// Notes: PeachDataPath accepts a Peach Data root folder, its database/ folder,
// or a direct ledger.db file; PeachDBPath is kept as a backward-compatible
// JSON and Go field alias. When PeachOptions or JellyfinOptions is non-nil, it
// controls that source independently; otherwise the legacy top-level Import*
// toggles apply to both sources (defaulting to all true only when both
// per-source structs are nil and all five top-level toggles are false).
// OnProgress is ignored by JSON serialization.
type Request struct {
	TargetLibraryID     identity.LibraryID   `json:"targetLibraryId,omitempty"`
	PeachDataPath       string               `json:"peachDataPath,omitempty"`
	PeachDBPath         string               `json:"peachDbPath,omitempty"`
	PeachProfileID      string               `json:"peachProfileId,omitempty"`
	PeachLibraryIDs     []string             `json:"peachLibraryIds,omitempty"`
	WatchLaterListName  string               `json:"watchLaterListName,omitempty"`
	PreferredLanguage   string               `json:"preferredLanguage,omitempty"`
	JellyfinURL         string               `json:"jellyfinUrl,omitempty"`
	JellyfinUserID      string               `json:"jellyfinUserId,omitempty"`
	JellyfinToken       string               `json:"jellyfinToken,omitempty"`
	JellyfinPassword    string               `json:"jellyfinPassword,omitempty"`
	JellyfinUsePassword bool                 `json:"jellyfinUsePassword,omitempty"`
	JellyfinParentID    string               `json:"jellyfinParentId,omitempty"`
	RootMappings        map[string]string    `json:"rootMappings,omitempty"`
	ImportMetadata      bool                 `json:"importMetadata"`
	ImportCovers        bool                 `json:"importCovers"`
	ImportEntities      bool                 `json:"importEntities"`
	ImportFavorites     bool                 `json:"importFavorites"`
	ImportProgress      bool                 `json:"importProgress"`
	PeachOptions        *SourceImportOptions `json:"peachOptions,omitempty"`
	JellyfinOptions     *SourceImportOptions `json:"jellyfinOptions,omitempty"`
	OverwriteCovers     bool                 `json:"overwriteCovers,omitempty"`
	OnProgress          func(ProgressUpdate) `json:"-"`
}

func (r Request) effectivePeachPath() string {
	if p := strings.TrimSpace(r.PeachDataPath); p != "" {
		return p
	}
	return strings.TrimSpace(r.PeachDBPath)
}

func (r Request) legacyOptions() SourceImportOptions {
	return SourceImportOptions{
		Metadata:  r.ImportMetadata,
		Covers:    r.ImportCovers,
		Entities:  r.ImportEntities,
		Favorites: r.ImportFavorites,
		Progress:  r.ImportProgress,
	}
}

func (r Request) effectivePeachOptions() SourceImportOptions {
	if r.PeachOptions != nil {
		return *r.PeachOptions
	}
	return r.legacyOptions()
}

func (r Request) effectiveJellyfinOptions() SourceImportOptions {
	if r.JellyfinOptions != nil {
		return *r.JellyfinOptions
	}
	return r.legacyOptions()
}

func (r Request) optionsForProvider(provider string) SourceImportOptions {
	if provider == "jellyfin" {
		return r.effectiveJellyfinOptions()
	}
	return r.effectivePeachOptions()
}

func (r *Request) applyDefaultToggles() {
	if r.PeachOptions != nil || r.JellyfinOptions != nil {
		return
	}
	if !r.ImportMetadata && !r.ImportCovers && !r.ImportEntities && !r.ImportFavorites && !r.ImportProgress {
		r.ImportMetadata = true
		r.ImportCovers = true
		r.ImportEntities = true
		r.ImportFavorites = true
		r.ImportProgress = true
	}
}

func (r Request) emitProgress(phase string, current, total, pct int) {
	if r.OnProgress == nil {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	r.OnProgress(ProgressUpdate{Phase: phase, Current: current, Total: total, Percent: pct})
}

func phasePercent(startPct, endPct, current, total int) int {
	if total <= 0 {
		return startPct
	}
	if current >= total {
		return endPct
	}
	return startPct + ((endPct - startPct) * current / total)
}

// PreviewRow describes the computed merge decision for one work or candidate.
// Notes: Code is empty (never a synthetic "UNM:..." key) for codeless items;
// callers should display Title when Code is empty and localize ReasonCode.
type PreviewRow struct {
	Code               string           `json:"code"`
	Title              string           `json:"title,omitempty"`
	MediaID            identity.MediaID `json:"mediaId,omitempty"`
	PeachSummary       string           `json:"peachSummary"`
	PeachFlags         []string         `json:"peachFlags,omitempty"`
	JellyfinSummary    string           `json:"jellyfinSummary"`
	JellyfinFlags      []string         `json:"jellyfinFlags,omitempty"`
	JellyfinPct        int              `json:"jellyfinPct,omitempty"`
	JellyfinPlayed     bool             `json:"jellyfinPlayed,omitempty"`
	JellyfinFavored    bool             `json:"jellyfinFavored,omitempty"`
	JellyfinDurationMs int64            `json:"jellyfinDurationMs,omitempty"`
	LocalSummary       string           `json:"localSummary"`
	LocalFileName      string           `json:"localFileName,omitempty"`
	LocalDurationMs    int64            `json:"localDurationMs,omitempty"`
	SourceDurationMs   int64            `json:"sourceDurationMs,omitempty"`
	MatchedBy          string           `json:"matchedBy,omitempty"`
	Decision           string           `json:"decision"` // "merge", "hold_edition", "unmapped_skip"
	ReasonCode         string           `json:"reasonCode"`
	Reason             string           `json:"reason"`
	Evidence           string           `json:"evidence,omitempty"`
}

// PreviewReport is the non-destructive Dry Run summary shown before Apply (and
// updated with copied-asset / synced-list counters when returned by Apply).
type PreviewReport struct {
	PeachCount        int               `json:"peachCount"`
	JellyfinCount     int               `json:"jellyfinCount"`
	MatchedCount      int               `json:"matchedCount"`
	ConflictCount     int               `json:"conflictCount"`
	UnmatchedCount    int               `json:"unmatchedCount"`
	DuplicateCount    int               `json:"duplicateCount"`
	CoversCopied      int               `json:"coversCopied,omitempty"`
	AvatarsCopied     int               `json:"avatarsCopied,omitempty"`
	LogosCopied       int               `json:"logosCopied,omitempty"`
	ListsSynced       int               `json:"listsSynced,omitempty"`
	InferredMappings  map[string]string `json:"inferredMappings"`
	SuggestedMappings map[string]string `json:"suggestedMappings,omitempty"`
	Warnings          []string          `json:"warnings,omitempty"`
	JellyfinSkipped   bool              `json:"jellyfinSkipped,omitempty"`
	JellyfinErrorCode string            `json:"jellyfinErrorCode,omitempty"`
	JellyfinError     string            `json:"jellyfinError,omitempty"`
	Rows              []PreviewRow      `json:"rows"`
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
	normalizedPath  string
	contentHash     string
	durationMs      int64
	positionMs      int64
	lastPlayedAt    time.Time
	played          bool
	playCount       int
	favored         bool
	rating          int
	localWork       *identity.Work
	matchedEdID     identity.EditionID
	editionMismatch bool
	ambiguousCode   bool
	matchedBy       string
	mappedPath      string
	confidence      float64
	holdReasonCode  string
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

type planContext struct {
	peach     *peachDataset
	assetIdx  *peachAssetIndex
	jfClient  *http.Client
	jfBaseURL string
	jfToken   string
}

// Preview reads configured Peach and/or Jellyfin sources strictly read-only,
// infers root path mappings, and computes exact match/conflict decisions
// without modifying any database or file.
// Inputs: ctx for cancellation, store, and Request.
// Returns: PreviewReport or an error.
func Preview(ctx context.Context, store *storage.Store, req Request) (PreviewReport, error) {
	req.applyDefaultToggles()
	rep, _, _, err := buildPlan(ctx, store, req, false)
	if err == nil {
		req.emitProgress("done", len(rep.Rows), len(rep.Rows), 100)
	}
	return rep, err
}

// Apply executes the unified idempotent migration strictly against existing,
// available on-disk local files: commits metadata and entities to media.db
// (respecting field_locks and reviewed state), copies covers and performer
// avatars into Momo's asset store, imports entity aliases, syncs Peach
// playlists/watch-later/folder categories into custom lists without creating
// empty lists or duplicating oplog rows, records external_identities with
// edition bindings, merges favorites/ratings/notes and timeline-verified
// playback progress via ImportEditionProgressAt, routes edition mismatches to
// review_items, and logs the batch.
// Inputs: ctx for cancellation, store, and Request.
// Returns: PreviewReport (including CoversCopied, AvatarsCopied, ListsSynced),
// recorded ImportBatch, or an error.
// Notes: Task Center registration and status updates are owned by the caller
// (core.Node.ApplyMigration); Apply does not create a duplicate TaskRecord.
func Apply(ctx context.Context, store *storage.Store, req Request) (PreviewReport, storage.ImportBatch, error) {
	if err := ctx.Err(); err != nil {
		return PreviewReport{}, storage.ImportBatch{}, err
	}
	req.applyDefaultToggles()

	rep, cands, pctx, err := buildPlan(ctx, store, req, true)
	if err != nil {
		return rep, storage.ImportBatch{}, err
	}

	peachOpts := req.effectivePeachOptions()
	jfOpts := req.effectiveJellyfinOptions()

	assetsDir := store.AssetsDir()
	matchedMediaByPeachAsset := map[string]identity.MediaID{}
	importedAvatarNames := map[string]bool{}
	importedStudioLogos := map[string]bool{}
	importedAliasKeys := map[string]bool{}

	for i, c := range cands {
		if err := ctx.Err(); err != nil {
			return rep, storage.ImportBatch{}, err
		}
		if len(cands) <= 50 || i == 0 || i+1 == len(cands) || (i+1)%10 == 0 {
			req.emitProgress("apply", i+1, len(cands), phasePercent(45, 90, i+1, len(cands)))
		}
		if c.unmatched || c.localWork == nil {
			continue
		}
		mid := c.localWork.MediaID
		for _, it := range c.items {
			if it.provider == "peach" && it.externalID != "" {
				matchedMediaByPeachAsset[it.externalID] = mid
			}
		}

		// 1. Metadata, entities, and cover merge (Peach leads; field_locks & reviewed state always win).
		upd := storage.WorkMetadataUpdate{
			MediaID:   mid,
			Namespace: c.localWork.Namespace,
			Code:      c.localWork.Code,
			Source:    storage.SourceImport,
		}
		hasWorkUpdate := false

		if peachOpts.Metadata || jfOpts.Metadata {
			if peachOpts.Metadata {
				for _, it := range c.items {
					if it.peach == nil {
						continue
					}
					if upd.Title == "" && it.peach.Title != "" {
						upd.Title = it.peach.Title
					}
					if upd.TranslatedTitle == "" && it.peach.TranslatedTitle != "" {
						upd.TranslatedTitle = it.peach.TranslatedTitle
					}
					if upd.StudioName == "" && it.peach.Studio != "" {
						upd.StudioName = it.peach.Studio
					}
					if upd.PublisherID == "" && it.peach.Publisher != "" {
						upd.PublisherID = it.peach.Publisher
					}
					if upd.SeriesName == "" && it.peach.Series != "" {
						upd.SeriesName = it.peach.Series
					}
					if upd.ReleaseDate == "" && it.peach.ReleaseDate != "" {
						upd.ReleaseDate = it.peach.ReleaseDate
					}
					if upd.Synopsis == "" && it.peach.Synopsis != "" {
						upd.Synopsis = it.peach.Synopsis
					}
				}
			}
			if jfOpts.Metadata {
				for _, it := range c.items {
					if it.jellyfin == nil {
						continue
					}
					if upd.Title == "" && it.jellyfin.Title != "" {
						upd.Title = it.jellyfin.Title
					}
					if upd.StudioName == "" && it.jellyfin.Studio != "" {
						upd.StudioName = it.jellyfin.Studio
					}
					if upd.ReleaseDate == "" && it.jellyfin.ReleaseDate != "" {
						upd.ReleaseDate = it.jellyfin.ReleaseDate
					}
					if upd.Synopsis == "" && it.jellyfin.Synopsis != "" {
						upd.Synopsis = it.jellyfin.Synopsis
					}
				}
			}
			if upd.Title != "" || upd.TranslatedTitle != "" || upd.StudioName != "" ||
				upd.PublisherID != "" || upd.SeriesName != "" || upd.ReleaseDate != "" || upd.Synopsis != "" {
				hasWorkUpdate = true
			}
		}

		if peachOpts.Entities || jfOpts.Entities {
			var perfs, tags []string
			seenP, seenT := map[string]bool{}, map[string]bool{}
			if peachOpts.Entities {
				for _, it := range c.items {
					if it.peach == nil {
						continue
					}
					perfs = appendUniqueFold(perfs, seenP, it.peach.Performers)
					tags = appendUniqueFold(tags, seenT, it.peach.Tags)
				}
			}
			if jfOpts.Entities {
				if len(perfs) == 0 {
					for _, it := range c.items {
						if it.jellyfin != nil {
							perfs = appendUniqueFold(perfs, seenP, it.jellyfin.Performers)
						}
					}
				}
				if len(tags) == 0 {
					for _, it := range c.items {
						if it.jellyfin != nil {
							tags = appendUniqueFold(tags, seenT, it.jellyfin.Tags)
						}
					}
				}
			}
			if len(perfs) > 0 {
				upd.Performers = perfs
				hasWorkUpdate = true
			}
			if len(tags) > 0 {
				upd.Tags = tags
				hasWorkUpdate = true
			}
		}

		if (peachOpts.Covers || jfOpts.Covers) && assetsDir != "" {
			coverLocked := isFieldLocked(ctx, store, mid, "cover")
			hasValidCover := c.localWork.CoverAsset != "" &&
				!strings.ContainsAny(c.localWork.CoverAsset, `/\`) &&
				fileExistsNonDir(filepath.Join(assetsDir, c.localWork.CoverAsset))
			if !coverLocked && (!hasValidCover || req.OverwriteCovers) {
				var chosenAsset string
				var copiedNew bool
				if peachOpts.Covers && pctx.assetIdx != nil {
					for _, it := range c.items {
						if it.peach == nil {
							continue
						}
						if err := ctx.Err(); err != nil {
							return rep, storage.ImportBatch{}, err
						}
						name, created, cerr := importPeachCover(ctx, pctx.assetIdx, it.peach, assetsDir)
						if cerr == nil && name != "" {
							chosenAsset = name
							copiedNew = created
							break
						}
					}
				}
				if chosenAsset == "" && jfOpts.Covers && pctx.jfBaseURL != "" && pctx.jfClient != nil {
					for _, it := range c.items {
						if it.jellyfin == nil || it.jellyfin.PrimaryImageTag == "" {
							continue
						}
						if err := ctx.Err(); err != nil {
							return rep, storage.ImportBatch{}, err
						}
						name, created, cerr := importJellyfinCover(ctx, pctx.jfClient, pctx.jfBaseURL, pctx.jfToken, it.jellyfin, assetsDir)
						if cerr == nil && name != "" {
							chosenAsset = name
							copiedNew = created
							break
						}
					}
				}
				if chosenAsset != "" {
					upd.CoverAsset = chosenAsset
					hasWorkUpdate = true
					if copiedNew {
						rep.CoversCopied++
					}
				}
			}
		}

		if hasWorkUpdate {
			w, err := store.UpsertWork(ctx, upd)
			if err != nil {
				return rep, storage.ImportBatch{}, err
			}
			if w.MetadataRevision != c.localWork.MetadataRevision {
				_ = store.PublishWorkCatalogRevision(ctx, w.MediaID)
			}
		}

		// 1b. Import performer/studio/series/tag aliases idempotently for matched works.
		if peachOpts.Entities {
			for _, it := range c.items {
				if it.peach == nil {
					continue
				}
				for _, ref := range it.peach.PerformerIDs {
					recordEntityAliases(ctx, store, storage.EntityPerformer, ref.Name, ref.Aliases, importedAliasKeys)
				}
				for _, ref := range it.peach.EntityAliases {
					if sk := storageEntityKind(ref.Kind); sk != "" {
						recordEntityAliases(ctx, store, sk, ref.Name, ref.Aliases, importedAliasKeys)
					}
				}
			}
		}

		// 1c. Copy performer/creator avatars for matched works only.
		if peachOpts.Covers && pctx.assetIdx != nil && assetsDir != "" {
			for _, it := range c.items {
				if it.peach == nil {
					continue
				}
				for _, ref := range it.peach.PerformerIDs {
					if err := ctx.Err(); err != nil {
						return rep, storage.ImportBatch{}, err
					}
					key := strings.ToLower(strings.TrimSpace(ref.Name))
					if key == "" || importedAvatarNames[key] {
						continue
					}
					importedAvatarNames[key] = true
					meta, exists, merr := store.GetPerformerAvatarMeta(ctx, ref.Name)
					if merr != nil || !exists {
						continue
					}
					hasValidAvatar := meta.AvatarAsset != "" &&
						!strings.ContainsAny(meta.AvatarAsset, `/\`) &&
						fileExistsNonDir(filepath.Join(assetsDir, meta.AvatarAsset))
					if hasValidAvatar && !req.OverwriteCovers {
						continue
					}
					avatarName, created, aerr := importPeachAvatar(ctx, pctx.assetIdx, ref, assetsDir)
					if aerr != nil || avatarName == "" {
						continue
					}
					overwrite := req.OverwriteCovers || (meta.AvatarAsset != "" && !hasValidAvatar)
					if updated, uerr := store.SetPerformerAvatarByName(ctx, ref.Name, avatarName, overwrite); uerr == nil && updated && created {
						rep.AvatarsCopied++
					}
				}
			}
		}

		// 1d. Copy studio logos from Peach Data's generated/logos/ (or studio-<id>.img)
		//     for matched works only (never bundled into the app repository).
		if peachOpts.Covers && pctx.assetIdx != nil && (len(pctx.assetIdx.logos) > 0 || len(pctx.assetIdx.studioAvatars) > 0) && assetsDir != "" {
			for _, it := range c.items {
				if it.peach == nil {
					continue
				}
				studioName := strings.TrimSpace(it.peach.Studio)
				if studioName == "" {
					studioName = strings.TrimSpace(upd.StudioName)
				}
				if studioName == "" {
					continue
				}
				key := strings.ToLower(studioName)
				if importedStudioLogos[key] {
					continue
				}
				importedStudioLogos[key] = true
				if err := ctx.Err(); err != nil {
					return rep, storage.ImportBatch{}, err
				}
				existing, exists, serr := store.GetStudioLogoAsset(ctx, studioName)
				if serr != nil || !exists {
					continue
				}
				hasValidLogo := existing != "" &&
					!strings.ContainsAny(existing, `/\`) &&
					fileExistsNonDir(filepath.Join(assetsDir, existing))
				if hasValidLogo && !req.OverwriteCovers {
					continue
				}
				names := []string{studioName}
				var studioIDs []string
				for _, ref := range it.peach.EntityAliases {
					if strings.EqualFold(strings.TrimSpace(ref.Kind), "studio") && strings.EqualFold(strings.TrimSpace(ref.Name), studioName) {
						if ref.ID != "" {
							studioIDs = append(studioIDs, ref.ID)
						}
						names = append(names, ref.Aliases...)
					}
				}
				logoName, created, lerr := importPeachStudioLogo(ctx, pctx.assetIdx, names, studioIDs, assetsDir)
				if lerr != nil || logoName == "" {
					continue
				}
				overwrite := req.OverwriteCovers || (existing != "" && !hasValidLogo)
				if updated, uerr := store.SetStudioLogoByName(ctx, studioName, logoName, overwrite); uerr == nil && updated && created {
					rep.LogosCopied++
				}
			}
		}

		// 2. Record external identities per individual source record (never overwriting siblings).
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

		// 3. Favorites, ratings, and note merge into userdata.db (monotonic union, no spurious writes).
		if peachOpts.Favorites || jfOpts.Favorites {
			curFav, _ := store.GetFavorite(ctx, mid)
			favored := curFav.Favored
			rating := curFav.Rating
			note := curFav.Note
			for _, it := range c.items {
				if !req.optionsForProvider(it.provider).Favorites {
					continue
				}
				if it.favored {
					favored = true
				}
				if it.rating > rating {
					rating = it.rating
				}
				if strings.TrimSpace(note) == "" && it.peach != nil && strings.TrimSpace(it.peach.FavoriteNote) != "" {
					note = strings.TrimSpace(it.peach.FavoriteNote)
				}
			}
			if favored != curFav.Favored || rating != curFav.Rating || note != curFav.Note {
				_, _ = store.SetFavorite(ctx, mid, favored, rating, note)
			}
		}

		// 4. Playback progress — ONLY when edition timeline is verified (or exact file/external identity).
		if peachOpts.Progress || jfOpts.Progress {
			ordered := make([]*resolvedSourceItem, len(c.items))
			copy(ordered, c.items)
			sort.SliceStable(ordered, func(i, j int) bool {
				if ordered[i].provider != ordered[j].provider {
					return ordered[i].provider == "jellyfin"
				}
				return ordered[i].externalID < ordered[j].externalID
			})
			reviewLibID := req.TargetLibraryID
			if reviewLibID == "" && len(c.localFiles) > 0 {
				reviewLibID = c.localFiles[0].LibraryID
			}
			for _, it := range ordered {
				if !req.optionsForProvider(it.provider).Progress {
					continue
				}
				if it.positionMs <= 0 && !it.played {
					continue
				}
				if it.editionMismatch || it.matchedEdID == "" {
					revID := "edmis-" + string(mid)
					if len(ordered) > 1 && it.durationMs > 0 {
						revID = fmt.Sprintf("edmis-%s-%d", string(mid), it.durationMs/1000)
					}
					summary := it.mismatchReason
					if summary == "" {
						summary = fmt.Sprintf("Progress held: source duration %dm differs from local edition", it.durationMs/60000)
					}
					_, _ = store.UpsertReviewItem(ctx, storage.ReviewItem{
						ReviewID:  revID,
						MediaID:   mid,
						LibraryID: reviewLibID,
						Kind:      "edition_mismatch",
						Summary:   summary,
						Candidates: []storage.ReviewCandidate{
							{Source: "Imported progress (" + it.provider + ")", Confidence: 0.7, Fields: map[string]string{
								"duration":   fmt.Sprintf("%d min", it.durationMs/60000),
								"position":   fmt.Sprintf("%d min", it.positionMs/60000),
								"reasonCode": it.holdReasonCode,
							}},
						},
						Status: "pending",
					})
					continue
				}
				_, _ = store.ImportEditionProgressAt(ctx, it.provider, it.instance, it.externalID, mid, it.matchedEdID, it.positionMs, it.durationMs, it.played, it.playCount, it.lastPlayedAt)
			}
		}
	}

	// 5. Sync Peach playlists, watch_queue, and folder-rule categories into custom lists.
	//    Never create an empty custom list when 0 members match available local files.
	if peachOpts.Entities && pctx.peach != nil && len(pctx.peach.collections) > 0 {
		totalCols := len(pctx.peach.collections)
		for i, col := range pctx.peach.collections {
			if err := ctx.Err(); err != nil {
				return rep, storage.ImportBatch{}, err
			}
			req.emitProgress("lists", i+1, totalCols, phasePercent(90, 99, i+1, totalCols))
			name := strings.TrimSpace(col.Name)
			if name == "" {
				continue
			}
			var memberIDs []identity.MediaID
			seen := map[identity.MediaID]bool{}
			for _, aid := range col.AssetIDs {
				if mid, ok := matchedMediaByPeachAsset[aid]; ok && !seen[mid] {
					seen[mid] = true
					memberIDs = append(memberIDs, mid)
				}
			}
			if len(memberIDs) == 0 {
				continue
			}
			list, created, err := store.EnsureCustomListByName(ctx, name)
			if err != nil {
				return rep, storage.ImportBatch{}, err
			}
			touched := created
			for _, mid := range memberIDs {
				if err := ctx.Err(); err != nil {
					return rep, storage.ImportBatch{}, err
				}
				added, err := store.AddCustomListItemIfAbsent(ctx, list.ListID, mid)
				if err != nil {
					return rep, storage.ImportBatch{}, err
				}
				if added {
					touched = true
				}
			}
			if touched {
				rep.ListsSynced++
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
	req.emitProgress("done", len(cands), len(cands), 100)
	return rep, batch, nil
}

func isFieldLocked(ctx context.Context, store *storage.Store, mid identity.MediaID, field string) bool {
	locks, err := store.ListFieldLocks(ctx, mid)
	if err != nil {
		return false
	}
	want := storage.CanonicalFieldLockName(field)
	for _, f := range locks {
		if storage.CanonicalFieldLockName(f) == want {
			return true
		}
	}
	return false
}

func storageEntityKind(peachKind string) string {
	switch strings.ToLower(strings.TrimSpace(peachKind)) {
	case "performer", "creator":
		return storage.EntityPerformer
	case "studio":
		return storage.EntityStudio
	case "series":
		return storage.EntitySeries
	case "tag":
		return storage.EntityTag
	default:
		return ""
	}
}

func recordEntityAliases(ctx context.Context, store *storage.Store, kind, name string, aliases []string, seen map[string]bool) {
	name = strings.TrimSpace(name)
	if name == "" || len(aliases) == 0 {
		return
	}
	lowName := strings.ToLower(name)
	for _, al := range aliases {
		al = strings.TrimSpace(al)
		if al == "" || strings.EqualFold(al, name) {
			continue
		}
		k := kind + ":" + lowName + ":" + strings.ToLower(al)
		if seen[k] {
			continue
		}
		seen[k] = true
		_ = store.AddEntityAliasByName(ctx, kind, name, al)
	}
}

func appendUniqueFold(dst []string, seen map[string]bool, items []string) []string {
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if !seen[low] {
			seen[low] = true
			dst = append(dst, t)
		}
	}
	return dst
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

func buildPlan(ctx context.Context, store *storage.Store, req Request, isApply bool) (PreviewReport, []*mergedCandidate, planContext, error) {
	rep := PreviewReport{
		InferredMappings: map[string]string{},
	}
	var pctx planContext
	if err := ctx.Err(); err != nil {
		return rep, nil, pctx, err
	}

	// Phase percentage ranges stay monotonically non-decreasing across Preview and Apply.
	pPeachS, pPeachE := 0, 25
	pJFS, pJFE := 25, 50
	pIdxS, pIdxE := 50, 75
	pMatchS, pMatchE := 75, 99
	if isApply {
		pPeachS, pPeachE = 0, 10
		pJFS, pJFE = 10, 20
		pIdxS, pIdxE = 20, 30
		pMatchS, pMatchE = 30, 45
	}

	// Validate TargetLibraryID upfront if provided.
	var availFiles []identity.MediaFile
	if req.TargetLibraryID != "" {
		if _, err := store.GetLibrary(ctx, req.TargetLibraryID); err != nil {
			return rep, nil, pctx, &Error{Code: ErrUnknownTargetLibrary.Code, Message: ErrUnknownTargetLibrary.Message, Err: err}
		}
	}

	peachOpts := req.effectivePeachOptions()
	jfOpts := req.effectiveJellyfinOptions()

	var peachInstance string
	var suggestedMappings map[string]string
	if peachInput := req.effectivePeachPath(); peachInput != "" && peachOpts.any() {
		req.emitProgress("read_peach", 0, 0, pPeachS)
		layout, err := resolvePeachLayout(peachInput)
		if err != nil {
			return rep, nil, pctx, err
		}
		peachInstance = filepath.Clean(layout.dbPath)
		if len(layout.warnings) > 0 {
			rep.Warnings = append(rep.Warnings, layout.warnings...)
		}
		if len(layout.config.suggestedMappings) > 0 {
			suggestedMappings = cloneStringMap(layout.config.suggestedMappings)
			rep.SuggestedMappings = cloneStringMap(layout.config.suggestedMappings)
		}

		db, cleanup, err := openPeachSnapshot(ctx, layout.dbPath)
		if err != nil {
			return rep, nil, pctx, err
		}
		ds, readErr := readPeachDataset(ctx, db, &layout, peachReadOptions{
			profileID:          req.PeachProfileID,
			libraryIDs:         req.PeachLibraryIDs,
			watchLaterListName: req.WatchLaterListName,
			preferredLanguage:  req.PreferredLanguage,
			onProgress: func(cur, tot int) {
				req.emitProgress("read_peach", cur, tot, phasePercent(pPeachS, pPeachE, cur, tot))
			},
		})
		cleanup()
		if readErr != nil {
			return rep, nil, pctx, readErr
		}
		pctx.peach = ds
		rep.PeachCount = len(ds.records)

		if layout.generatedDir != "" {
			if idx, idxErr := buildPeachAssetIndex(ctx, layout.rootPath, layout.generatedDir); idxErr == nil {
				pctx.assetIdx = idx
			} else if ctx.Err() != nil {
				return rep, nil, pctx, ctx.Err()
			}
		}
		req.emitProgress("read_peach", rep.PeachCount, rep.PeachCount, pPeachE)
	}

	var jfRecs []JellyfinRecord
	var jfInstance string
	peachReady := pctx.peach != nil
	if strings.TrimSpace(req.JellyfinURL) != "" && jfOpts.any() {
		req.emitProgress("read_jellyfin", 0, 0, pJFS)
		recordJellyfinFailure := func(jerr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !peachReady {
				return jerr
			}
			// Peach already loaded cleanly: keep Peach importable and surface a
			// structured warning instead of blocking the entire migration on an
			// optional/unreachable Jellyfin server.
			rep.JellyfinSkipped = true
			var me *Error
			if errors.As(jerr, &me) && me != nil && me.Code != "" {
				rep.JellyfinErrorCode = me.Code
			} else {
				rep.JellyfinErrorCode = "jellyfin_unavailable"
			}
			rep.JellyfinError = storage.RedactLog(jerr.Error())
			rep.Warnings = append(rep.Warnings, "Jellyfin skipped: "+rep.JellyfinError)
			pctx.jfClient = nil
			pctx.jfBaseURL = ""
			pctx.jfToken = ""
			jfInstance = ""
			jfRecs = nil
			return nil
		}
		cleanBase, err := validateJellyfinURL(req.JellyfinURL)
		if err != nil {
			if rerr := recordJellyfinFailure(err); rerr != nil {
				return rep, nil, pctx, rerr
			}
		} else {
			jfClient := &http.Client{Timeout: 15 * time.Second}
			recs, tok, rerr := readJellyfinItemsWithSession(ctx, jfClient, cleanBase, JellyfinOptions{
				ServerURL:     req.JellyfinURL,
				UserID:        req.JellyfinUserID,
				Token:         req.JellyfinToken,
				Password:      req.JellyfinPassword,
				UsePassword:   req.JellyfinUsePassword,
				ParentID:      req.JellyfinParentID,
				FavoritesOnly: jfOpts.Favorites && !jfOpts.Metadata && !jfOpts.Covers && !jfOpts.Entities && !jfOpts.Progress,
				Client:        jfClient,
				OnProgress: func(u ProgressUpdate) {
					req.emitProgress("read_jellyfin", u.Current, u.Total, phasePercent(pJFS, pJFE, u.Current, u.Total))
				},
			})
			if rerr != nil {
				if ferr := recordJellyfinFailure(rerr); ferr != nil {
					return rep, nil, pctx, ferr
				}
			} else {
				jfInstance = cleanBase
				pctx.jfClient = jfClient
				pctx.jfBaseURL = cleanBase
				pctx.jfToken = tok
				jfRecs = recs
			}
		}
		rep.JellyfinCount = len(jfRecs)
		req.emitProgress("read_jellyfin", rep.JellyfinCount, rep.JellyfinCount, pJFE)
	}

	// Load candidate local files strictly with available = 1 and verified on disk.
	if req.TargetLibraryID != "" {
		files, err := store.ListLibraryAvailableFiles(ctx, req.TargetLibraryID)
		if err != nil {
			return rep, nil, pctx, err
		}
		availFiles = files
	} else {
		libs, err := store.ListLibraries(ctx)
		if err != nil {
			return rep, nil, pctx, err
		}
		for _, lib := range libs {
			if err := ctx.Err(); err != nil {
				return rep, nil, pctx, err
			}
			files, err := store.ListLibraryAvailableFiles(ctx, lib.LibraryID)
			if err != nil {
				return rep, nil, pctx, err
			}
			availFiles = append(availFiles, files...)
		}
	}

	localByID := map[identity.MediaID]*identity.Work{}
	localByNSCode := map[string][]*identity.Work{}
	localFilesByMedia := map[identity.MediaID][]identity.MediaFile{}
	localFilesByEdition := map[identity.EditionID][]identity.MediaFile{}
	localAvailEditions := map[identity.MediaID]map[identity.EditionID]bool{}
	localFilesByFull := map[string]identity.MediaFile{}
	localFilesByBase := map[string][]identity.MediaFile{}
	localFilesByHash := map[string][]identity.MediaFile{}

	for i, mf := range availFiles {
		if err := ctx.Err(); err != nil {
			return rep, nil, pctx, err
		}
		if len(availFiles) <= 50 || i == 0 || i+1 == len(availFiles) || (i+1)%25 == 0 {
			req.emitProgress("index_local", i+1, len(availFiles), phasePercent(pIdxS, pIdxE, i+1, len(availFiles)))
		}
		if !mf.Available || mf.FileRole == identity.FileRoleOfflineCache {
			continue
		}
		if strings.TrimSpace(mf.RootPath) == "" || strings.TrimSpace(mf.RelPath) == "" {
			continue
		}
		fullPath := filepath.Join(mf.RootPath, filepath.FromSlash(mf.RelPath))
		st, err := os.Stat(fullPath)
		if err != nil || st.IsDir() {
			continue
		}

		if _, seen := localByID[mf.MediaID]; !seen {
			w, err := store.GetWork(ctx, mf.MediaID)
			if err != nil {
				continue
			}
			wc := w
			localByID[w.MediaID] = &wc
			if strings.TrimSpace(w.Code) != "" {
				k := normNamespace(w.Namespace) + ":" + strings.ToUpper(strings.TrimSpace(w.Code))
				localByNSCode[k] = append(localByNSCode[k], &wc)
			}
		}

		localFilesByMedia[mf.MediaID] = append(localFilesByMedia[mf.MediaID], mf)
		if mf.EditionID != "" {
			localFilesByEdition[mf.EditionID] = append(localFilesByEdition[mf.EditionID], mf)
			edSet := localAvailEditions[mf.MediaID]
			if edSet == nil {
				edSet = map[identity.EditionID]bool{}
				localAvailEditions[mf.MediaID] = edSet
			}
			edSet[mf.EditionID] = true
		}
		fullKey := normSlashPath(fullPath)
		if _, exists := localFilesByFull[fullKey]; !exists {
			localFilesByFull[fullKey] = mf
		}
		base := strings.ToLower(baseNameAnySlash(mf.RelPath))
		if base != "" {
			localFilesByBase[base] = append(localFilesByBase[base], mf)
		}
		if h := strings.ToLower(strings.TrimSpace(mf.ContentHash)); isHex64(h) {
			localFilesByHash[h] = append(localFilesByHash[h], mf)
		}
	}
	req.emitProgress("index_local", len(availFiles), len(availFiles), pIdxE)

	// Merge explicit RootMappings (higher priority) with config.toml SuggestedMappings (lower priority).
	type rootMap struct {
		srcPrefix string
		dstRoot   string
		explicit  bool
	}
	var mappings []rootMap
	addMappings := func(m map[string]string, explicit bool) {
		for src, dst := range m {
			ns := normSlashPath(src)
			nd := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(dst), `\`, "/"), "/")
			if ns != "" && nd != "" {
				mappings = append(mappings, rootMap{srcPrefix: ns, dstRoot: nd, explicit: explicit})
			}
		}
	}
	addMappings(req.RootMappings, true)
	addMappings(suggestedMappings, false)
	sort.Slice(mappings, func(i, j int) bool {
		if mappings[i].explicit != mappings[j].explicit {
			return mappings[i].explicit
		}
		if len(mappings[i].srcPrefix) != len(mappings[j].srcPrefix) {
			return len(mappings[i].srcPrefix) > len(mappings[j].srcPrefix)
		}
		return mappings[i].srcPrefix < mappings[j].srcPrefix
	})

	applyRootMapping := func(srcPath, normalizedPath string) (identity.MediaFile, string, bool) {
		if srcPath != "" && len(mappings) > 0 {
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
		}
		if normalizedPath != "" && !strings.EqualFold(normSlashPath(normalizedPath), normSlashPath(srcPath)) {
			if mf, ok := localFilesByFull[normSlashPath(normalizedPath)]; ok {
				return mf, normalizedPath, true
			}
		}
		return identity.MediaFile{}, "", false
	}

	inferMapping := func(srcPath string) {
		if srcPath == "" {
			return
		}
		norm := strings.ReplaceAll(srcPath, `\`, "/")
		base := strings.ToLower(baseNameAnySlash(norm))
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
			if prefix != "" && mf.RootPath != "" && !strings.EqualFold(normSlashPath(prefix), normSlashPath(mf.RootPath)) {
				rep.InferredMappings[prefix] = mf.RootPath
			}
		}
	}

	var allItems []*resolvedSourceItem
	if pctx.peach != nil {
		for i := range pctx.peach.records {
			pr := &pctx.peach.records[i]
			inferMapping(pr.FilePath)
			allItems = append(allItems, &resolvedSourceItem{
				provider:       "peach",
				instance:       peachInstance,
				externalID:     pr.ExternalID,
				peach:          pr,
				code:           strings.ToUpper(strings.TrimSpace(pr.Code)),
				namespace:      normNamespace(pr.Namespace),
				filePath:       pr.FilePath,
				normalizedPath: pr.NormalizedPath,
				contentHash:    pr.ContentHash,
				durationMs:     pr.DurationMs,
				positionMs:     pr.PositionMs,
				lastPlayedAt:   pr.LastPlayedAt,
				played:         pr.Completed,
				playCount:      pr.PlayCount,
				favored:        pr.Favored,
				rating:         pr.Rating,
			})
		}
	}
	for i := range jfRecs {
		jr := &jfRecs[i]
		inferMapping(jr.FilePath)
		allItems = append(allItems, &resolvedSourceItem{
			provider:     "jellyfin",
			instance:     jfInstance,
			externalID:   jr.ExternalID,
			jellyfin:     jr,
			code:         strings.ToUpper(strings.TrimSpace(jr.Code)),
			namespace:    normNamespace(jr.Namespace),
			filePath:     jr.FilePath,
			durationMs:   jr.DurationMs,
			positionMs:   jr.PositionMs,
			lastPlayedAt: jr.LastPlayedAt,
			played:       jr.Played,
			playCount:    jr.PlayCount,
			favored:      jr.Favored,
		})
	}

	// Resolve each source item independently BEFORE grouping so multiple items
	// from the same provider sharing a code never overwrite one another.
	edCache := map[identity.MediaID][]identity.Edition{}
	getAvailableEditions := func(mid identity.MediaID) []identity.Edition {
		if eds, ok := edCache[mid]; ok {
			return eds
		}
		allEds, _ := store.ListEditions(ctx, mid)
		availSet := localAvailEditions[mid]
		var filtered []identity.Edition
		for _, ed := range allEds {
			if availSet[ed.EditionID] {
				filtered = append(filtered, ed)
			}
		}
		edCache[mid] = filtered
		return filtered
	}

	for i, it := range allItems {
		if err := ctx.Err(); err != nil {
			return rep, nil, pctx, err
		}
		if len(allItems) <= 50 || i == 0 || i+1 == len(allItems) || (i+1)%25 == 0 {
			req.emitProgress("match", i+1, len(allItems), phasePercent(pMatchS, pMatchE, i+1, len(allItems)))
		}
		var exactEdID identity.EditionID

		// Stage 1: Existing external identity — strictly restricted to works
		// currently present and on disk in localByID (fixes Stage 1 leak).
		if it.externalID != "" {
			if mid, storedEd, ok, _ := store.LookupExternalIdentity(ctx, it.provider, it.instance, it.externalID); ok {
				if w, exists := localByID[mid]; exists {
					it.localWork = w
					if storedEd != "" && localAvailEditions[mid][storedEd] {
						exactEdID = storedEd
					}
					it.matchedBy = "external_id"
					it.confidence = 1.0
				}
			}
		}

		// Stage 2: Exact SHA-256 content hash match (when unique to one work).
		if it.contentHash != "" {
			if matches := localFilesByHash[it.contentHash]; len(matches) > 0 {
				sameWork := true
				firstMID := matches[0].MediaID
				sameEd := true
				firstEd := matches[0].EditionID
				for _, mf := range matches[1:] {
					if mf.MediaID != firstMID {
						sameWork = false
						break
					}
					if mf.EditionID != firstEd {
						sameEd = false
					}
				}
				if sameWork {
					if w, exists := localByID[firstMID]; exists {
						if it.localWork == nil || it.localWork.MediaID == w.MediaID {
							it.localWork = w
							if exactEdID == "" && sameEd {
								exactEdID = firstEd
							}
							if it.matchedBy == "" {
								it.matchedBy = "content_hash"
								it.confidence = 1.0
							}
						}
					}
				}
			}
		}

		// Stage 3: Explicit RootMappings (and lower-priority config.toml SuggestedMappings).
		if mf, mapped, ok := applyRootMapping(it.filePath, it.normalizedPath); ok {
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

		// Stage 4: Unique canonical (namespace, code) match.
		if it.localWork == nil && it.code != "" {
			k := it.namespace + ":" + it.code
			matches := localByNSCode[k]
			if len(matches) == 1 {
				it.localWork = matches[0]
				it.matchedBy = "namespace_code"
				it.confidence = 0.95
			} else if len(matches) > 1 {
				it.ambiguousCode = true
			}
		}

		// Stage 5: Unique basename fallback (only when exactly 1 available local file shares it).
		if it.localWork == nil && it.filePath != "" {
			base := strings.ToLower(baseNameAnySlash(it.filePath))
			if base != "" {
				if matches := localFilesByBase[base]; len(matches) == 1 {
					if w, ok := localByID[matches[0].MediaID]; ok {
						it.localWork = w
						it.matchedBy = "unique_basename"
						it.confidence = 0.85
						it.ambiguousCode = false
					}
				}
			}
		}

		if it.localWork == nil {
			continue
		}
		eds := getAvailableEditions(it.localWork.MediaID)
		resolveItemEdition(it, eds, localFilesByEdition, exactEdID, req.optionsForProvider(it.provider).Progress)
	}

	// Group resolved items by target MediaID (or unmatched key) without dropping any item.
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
		if err := ctx.Err(); err != nil {
			return rep, nil, pctx, err
		}
		c := byKey[k]
		row := buildPreviewRow(c, req, pctx.assetIdx, localFilesByMedia, localFilesByEdition)
		if c.localWork == nil {
			c.unmatched = true
			rep.UnmatchedCount++
		} else {
			c.localFiles = localFilesByMedia[c.localWork.MediaID]
			if c.editionMismatch {
				rep.ConflictCount++
			}
			rep.MatchedCount++
		}
		rep.Rows = append(rep.Rows, row)
		cands = append(cands, c)
	}
	req.emitProgress("match", len(allItems), len(allItems), pMatchE)
	return rep, cands, pctx, nil
}

func buildPreviewRow(
	c *mergedCandidate,
	req Request,
	assetIdx *peachAssetIndex,
	localFilesByMedia map[identity.MediaID][]identity.MediaFile,
	localFilesByEdition map[identity.EditionID][]identity.MediaFile,
) PreviewRow {
	var peachSum, jfSum, ev []string
	var primaryMatchedBy string
	var holdReasonCode string
	var ambiguousCode bool
	var srcDurMs int64
	var title string
	var matchedEdID identity.EditionID

	peachOpts := req.effectivePeachOptions()
	jfOpts := req.effectiveJellyfinOptions()
	flagSeen := map[string]bool{}
	var hasPeachMeta, hasPeachCover, hasPeachPerf, hasPeachTags, hasPeachCats, hasPeachFav, hasPeachRating, hasPeachProg bool
	var hasJFMeta, hasJFCover, hasJFPerf, hasJFTags bool

	var jfPct int
	var jfPlayed, jfFavored bool
	var jfDurMs int64

	if c.localWork != nil && strings.TrimSpace(c.localWork.Title) != "" {
		title = strings.TrimSpace(c.localWork.Title)
	}

	for _, it := range c.items {
		if it.peach != nil {
			peachSum = append(peachSum, summarizePeach(it.peach))
			if title == "" {
				if t := strings.TrimSpace(it.peach.TranslatedTitle); t != "" {
					title = t
				} else if t := strings.TrimSpace(it.peach.Title); t != "" {
					title = t
				}
			}
			if peachHasMetadata(it.peach) {
				hasPeachMeta = true
			}
			if assetIdx != nil && assetIdx.hasCoverFor(it.peach) {
				hasPeachCover = true
			}
			if len(it.peach.Performers) > 0 {
				hasPeachPerf = true
			}
			if len(it.peach.Tags) > 0 {
				hasPeachTags = true
			}
			if len(it.peach.Categories) > 0 {
				hasPeachCats = true
			}
			if it.peach.Favored {
				hasPeachFav = true
			}
			if it.peach.Rating > 0 {
				hasPeachRating = true
			}
			if it.peach.PositionMs > 0 || it.peach.Completed || it.peach.PlayCount > 0 {
				hasPeachProg = true
			}
		}
		if it.jellyfin != nil {
			jfSum = append(jfSum, summarizeJellyfin(it.jellyfin))
			if title == "" && strings.TrimSpace(it.jellyfin.Title) != "" {
				title = strings.TrimSpace(it.jellyfin.Title)
			}
			if it.jellyfin.Played && jfOpts.Progress {
				jfPlayed = true
			}
			if it.jellyfin.Favored && jfOpts.Favorites {
				jfFavored = true
			}
			if it.jellyfin.Title != "" || it.jellyfin.Studio != "" || it.jellyfin.ReleaseDate != "" || it.jellyfin.Synopsis != "" {
				hasJFMeta = true
			}
			if it.jellyfin.PrimaryImageTag != "" {
				hasJFCover = true
			}
			if len(it.jellyfin.Performers) > 0 {
				hasJFPerf = true
			}
			if len(it.jellyfin.Tags) > 0 {
				hasJFTags = true
			}
			if jfOpts.Progress && it.jellyfin.DurationMs > 0 {
				if jfDurMs == 0 || it.editionMismatch {
					jfDurMs = it.jellyfin.DurationMs
				}
				if it.jellyfin.PositionMs > 0 {
					pct := int((it.jellyfin.PositionMs * 100) / it.jellyfin.DurationMs)
					if pct > 100 {
						pct = 100
					}
					if pct > jfPct {
						jfPct = pct
					}
				}
			}
		}
		if it.matchedBy != "" {
			if primaryMatchedBy == "" {
				primaryMatchedBy = it.matchedBy
			}
			ev = append(ev, it.provider+":"+it.matchedBy)
		}
		if it.matchedEdID != "" && matchedEdID == "" {
			matchedEdID = it.matchedEdID
		}
		if it.editionMismatch && holdReasonCode == "" && it.holdReasonCode != "" {
			holdReasonCode = it.holdReasonCode
		}
		if it.ambiguousCode {
			ambiguousCode = true
		}
		if it.durationMs > 0 && (srcDurMs == 0 || it.editionMismatch || it.provider == "jellyfin") {
			srcDurMs = it.durationMs
		}
	}
	if title == "" {
		for _, it := range c.items {
			if b := baseNameAnySlash(it.filePath); b != "" {
				title = strings.TrimSuffix(b, filepath.Ext(b))
				break
			}
		}
	}

	var peachFlags []string
	addFlag := func(enabled, cond bool, name string) {
		if enabled && cond && !flagSeen[name] {
			flagSeen[name] = true
			peachFlags = append(peachFlags, name)
		}
	}
	addFlag(peachOpts.Metadata, hasPeachMeta, "metadata")
	addFlag(peachOpts.Covers, hasPeachCover, "cover")
	addFlag(peachOpts.Entities, hasPeachPerf, "performers")
	addFlag(peachOpts.Entities, hasPeachTags, "tags")
	addFlag(peachOpts.Entities, hasPeachCats, "categories")
	addFlag(peachOpts.Favorites, hasPeachFav, "favorite")
	addFlag(peachOpts.Favorites, hasPeachRating, "rating")
	addFlag(peachOpts.Progress, hasPeachProg, "progress")

	var jfFlags []string
	jfSeen := map[string]bool{}
	addJFFlag := func(enabled, cond bool, name string) {
		if enabled && cond && !jfSeen[name] {
			jfSeen[name] = true
			jfFlags = append(jfFlags, name)
		}
	}
	addJFFlag(jfOpts.Metadata, hasJFMeta, "metadata")
	addJFFlag(jfOpts.Covers, hasJFCover, "cover")
	addJFFlag(jfOpts.Entities, hasJFPerf, "performers")
	addJFFlag(jfOpts.Entities, hasJFTags, "tags")

	code := c.code
	if code == "" && c.localWork != nil {
		code = strings.TrimSpace(c.localWork.Code)
	}

	row := PreviewRow{
		Code:               code, // Never leak synthetic UNM:... keys here.
		Title:              title,
		PeachSummary:       joinOrDash(peachSum),
		PeachFlags:         peachFlags,
		JellyfinSummary:    joinOrDash(jfSum),
		JellyfinFlags:      jfFlags,
		JellyfinPct:        jfPct,
		JellyfinPlayed:     jfPlayed,
		JellyfinFavored:    jfFavored,
		JellyfinDurationMs: jfDurMs,
		SourceDurationMs:   srcDurMs,
		MatchedBy:          primaryMatchedBy,
		Evidence:           strings.Join(ev, ", "),
	}

	if c.localWork == nil {
		row.LocalSummary = "Root not mapped yet"
		row.Decision = "unmapped_skip"
		if ambiguousCode {
			row.ReasonCode = ReasonSkipAmbiguousCode
			row.Reason = "Multiple local works share this code"
		} else {
			row.ReasonCode = ReasonSkipNoLocalFile
			row.Reason = "No matching local media file found"
		}
		return row
	}

	row.MediaID = c.localWork.MediaID
	var displayFiles []identity.MediaFile
	if matchedEdID != "" {
		displayFiles = localFilesByEdition[matchedEdID]
	}
	if len(displayFiles) == 0 {
		displayFiles = localFilesByMedia[c.localWork.MediaID]
	}
	if len(displayFiles) > 0 {
		mf := displayFiles[0]
		row.LocalFileName = baseNameAnySlash(mf.RelPath)
		row.LocalDurationMs = mf.DurationMs
		row.LocalSummary = fmt.Sprintf("%s (%dm)", row.LocalFileName, mf.DurationMs/60000)
	}

	if c.editionMismatch {
		row.Decision = "hold_edition"
		if holdReasonCode == "" {
			holdReasonCode = ReasonHoldDurationMismatch
		}
		row.ReasonCode = holdReasonCode
		row.Reason = "Hold progress · unverified or mismatched edition duration"
	} else {
		row.Decision = "merge"
		row.ReasonCode = ReasonMergeAuto
		row.Reason = "Merge automatically"
	}
	return row
}

func peachHasMetadata(p *PeachRecord) bool {
	if p == nil {
		return false
	}
	return p.Title != "" || p.TranslatedTitle != "" || p.Studio != "" ||
		p.Publisher != "" || p.Series != "" || p.ReleaseDate != "" || p.Synopsis != ""
}

// resolveItemEdition verifies whether a matched source item's playback progress
// can be bound safely to exactly one available local edition using
// identity.TimelineToleranceMs and identity.SameReencode.
func resolveItemEdition(
	it *resolvedSourceItem,
	eds []identity.Edition,
	localFilesByEdition map[identity.EditionID][]identity.MediaFile,
	exactEdID identity.EditionID,
	importProgress bool,
) {
	needsProgress := importProgress && (it.positionMs > 0 || it.played)
	if len(eds) == 0 {
		if needsProgress {
			it.editionMismatch = true
			it.holdReasonCode = ReasonHoldNoEdition
			it.mismatchReason = "Progress held: no local edition exists"
		}
		return
	}

	// If matched via stored ExternalIdentity, exact SHA-256, or RootMappings file
	// path, verify the edition is still available and agrees on duration within
	// identity.TimelineToleranceMs when both durations are known.
	if exactEdID != "" {
		for _, ed := range eds {
			if ed.EditionID == exactEdID {
				localDur := ed.DurationMs
				if localDur <= 0 {
					for _, mf := range localFilesByEdition[ed.EditionID] {
						if mf.DurationMs > 0 {
							localDur = mf.DurationMs
							break
						}
					}
				}
				if it.durationMs > 0 && localDur > 0 {
					if absInt64(it.durationMs-localDur) > identity.TimelineToleranceMs(it.durationMs, localDur) {
						it.editionMismatch = true
						it.holdReasonCode = ReasonHoldDurationMismatch
						it.mismatchReason = fmt.Sprintf("Progress held: source duration %dm differs from matched edition %dm", it.durationMs/60000, localDur/60000)
						return
					}
				}
				it.matchedEdID = ed.EditionID
				return
			}
		}
	}

	if it.durationMs > 0 {
		srcName := baseNameAnySlash(it.filePath)
		var compat []identity.Edition
		for _, ed := range eds {
			if editionMatchesSource(it, ed, localFilesByEdition[ed.EditionID], srcName) {
				compat = append(compat, ed)
			}
		}
		if len(compat) == 1 {
			it.matchedEdID = compat[0].EditionID
			return
		}
		if len(compat) > 1 {
			if needsProgress {
				it.editionMismatch = true
				it.holdReasonCode = ReasonHoldAmbiguousEditions
				it.mismatchReason = "Progress held: multiple local editions match source duration"
			}
			return
		}
		if needsProgress {
			it.editionMismatch = true
			it.holdReasonCode = ReasonHoldDurationMismatch
			it.mismatchReason = fmt.Sprintf("Progress held: source duration %dm differs from local edition", it.durationMs/60000)
		}
		return
	}

	// Unknown source duration without exact ExternalIdentity/hash/RootMappings match:
	// never blindly assign progress to a cut.
	if needsProgress {
		it.editionMismatch = true
		it.holdReasonCode = ReasonHoldUnknownDuration
		it.mismatchReason = "Progress held: source duration is unknown and cannot be matched safely to an edition"
	}
}

func editionMatchesSource(it *resolvedSourceItem, ed identity.Edition, edFiles []identity.MediaFile, srcName string) bool {
	if srcName != "" && len(edFiles) > 0 {
		srcParsed := identity.ParseCode(srcName)
		srcProf := identity.ExtractTimelineProfile(srcName)
		srcCutKind := ""
		if srcProf != (identity.TimelineProfile{}) {
			srcCutKind = identity.CutKindForProfile(srcProf)
		}
		ns := normNamespace(it.localWork.Namespace)
		srcFI := identity.FileIdentity{
			MediaID:    it.localWork.MediaID,
			Namespace:  ns,
			Code:       it.localWork.Code,
			FileName:   srcName,
			CutKind:    srcCutKind,
			PartNumber: srcParsed.Part,
			PartCount:  1,
			DurationMs: it.durationMs,
		}
		if srcFI.PartNumber > 0 && ed.PartCount > 1 {
			srcFI.PartCount = ed.PartCount
		}
		for _, mf := range edFiles {
			localName := baseNameAnySlash(mf.RelPath)
			localDur := mf.DurationMs
			if localDur <= 0 {
				localDur = ed.DurationMs
			}
			localPart := mf.PartNumber
			if localPart == 0 && srcParsed.Part > 0 {
				localPart = identity.ParseCode(localName).Part
			}
			localFI := identity.FileIdentity{
				MediaID:    mf.MediaID,
				Namespace:  ns,
				Code:       it.localWork.Code,
				FileName:   localName,
				CutKind:    ed.CutKind,
				PartNumber: localPart,
				PartCount:  ed.PartCount,
				DurationMs: localDur,
			}
			if identity.SameReencode(srcFI, localFI) {
				return true
			}
			// Codeless generic stems (e.g. "video.mkv") cannot use NormalizeLocalStem
			// in SameReencode; allow only when matched to the identical basename with
			// matching cut profile, part number, and duration within tolerance.
			if ns == identity.NamespaceLocal &&
				strings.EqualFold(srcName, localName) &&
				identity.NormalizeLocalStem(srcName) == "" &&
				srcProf == identity.ExtractTimelineProfile(localName) &&
				srcParsed.Part == localPart &&
				localDur > 0 &&
				absInt64(it.durationMs-localDur) <= identity.TimelineToleranceMs(it.durationMs, localDur) {
				return true
			}
		}
		return false
	}

	edCopy := ed
	if edCopy.CutKind == "" {
		edCopy.CutKind = identity.CutStandard
	}
	srcEd := identity.Edition{
		MediaID:    edCopy.MediaID,
		CutKind:    edCopy.CutKind,
		DurationMs: it.durationMs,
		PartCount:  edCopy.PartCount,
	}
	return identity.SameTimeline(srcEd, edCopy)
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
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
	if len(p.Performers) > 0 {
		parts = append(parts, "Performers")
	}
	if len(p.Tags) > 0 {
		parts = append(parts, "Tags")
	}
	if len(p.Categories) > 0 {
		parts = append(parts, "Categories")
	}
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
