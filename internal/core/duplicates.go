package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peersync"
	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// Duplicate group classifications returned by ScanDuplicatesWithPreference.
const (
	DupKindExact         = "exact"
	DupKindQuality       = "quality"
	DupKindDifferentCuts = "different_cuts"
)

// Duplicate recommendation presets controlling which copy is marked RecommendedKeep.
const (
	DupPrefSubtitle = "subtitle"
	DupPrefQuality  = "quality"
	DupPrefSize     = "size"
	DupPrefKeepAll  = "keep_all"
)

// Duplicate recommendation reason token codes rendered via localized labels in UI.
const (
	DupReasonExternalSub  = "external_sub"
	DupReasonChineseSub   = "chinese_sub"
	DupReasonHigherRes    = "higher_res"
	DupReasonBetterCodec  = "better_codec"
	DupReasonWatched      = "watched"
	DupReasonLargerFile   = "larger_file"
	DupReasonCodedWork    = "coded_work"
	DupReasonDifferentCut = "different_cut"
)

// DuplicateFile describes one concrete local video copy participating in a DuplicateGroup.
type DuplicateFile struct {
	File             identity.MediaFile  `json:"file"`
	WorkCode         string              `json:"workCode,omitempty"`
	WorkTitle        string              `json:"workTitle,omitempty"`
	EditionID        identity.EditionID  `json:"editionId"`
	EditionLabel     string              `json:"editionLabel"`
	LibraryName      string              `json:"libraryName"`
	FileName         string              `json:"fileName"`
	ParentDir        string              `json:"parentDir,omitempty"`
	CutProfile       identity.CutProfile `json:"cutProfile"`
	CutLabel         string              `json:"cutLabel,omitempty"`
	ChineseSub       bool                `json:"chineseSub"`
	ExternalSubs     []string            `json:"externalSubs,omitempty"`
	HasProgress      bool                `json:"hasProgress"`
	PositionMs       int64               `json:"positionMs,omitempty"`
	Completed        bool                `json:"completed,omitempty"`
	RecommendedKeep  bool                `json:"recommendedKeep"`
	RecommendReasons []string            `json:"recommendReasons,omitempty"`
	Score            int64               `json:"score"`
	exactKey         string
	hasCode          bool
}

// DuplicateGroup represents one actionable duplicate bucket (exact or quality/subtitle)
// or one informational different-cuts comparison bucket (default keep all).
type DuplicateGroup struct {
	GroupID          string           `json:"groupId"`
	Kind             string           `json:"kind"`
	MediaID          identity.MediaID `json:"mediaId"`
	Code             string           `json:"code"`
	Title            string           `json:"title"`
	CoverAsset       string           `json:"coverAsset,omitempty"`
	PartNumber       int              `json:"partNumber,omitempty"`
	CutLabel         string           `json:"cutLabel,omitempty"`
	Files            []DuplicateFile  `json:"files"`
	ReclaimableBytes int64            `json:"reclaimableBytes"`
	TotalBytes       int64            `json:"totalBytes"`
}

// DuplicateScanReport summarizes all detected duplicate video groups across one
// library or all user libraries on this node.
type DuplicateScanReport struct {
	LibraryID          identity.LibraryID `json:"libraryId,omitempty"`
	Preference         string             `json:"preference"`
	Groups             []DuplicateGroup   `json:"groups"`
	TotalGroups        int                `json:"totalGroups"`
	ExactGroups        int                `json:"exactGroups"`
	QualityGroups      int                `json:"qualityGroups"`
	DifferentCutGroups int                `json:"differentCutGroups"`
	ExtraFiles         int                `json:"extraFiles"`
	ReclaimableBytes   int64              `json:"reclaimableBytes"`
	ScannedFiles       int                `json:"scannedFiles"`
	RecoveryDays       int                `json:"recoveryDays"`
}

// DuplicateCleanupRequest lists the specific FileIDs the user explicitly chose
// to remove (moved to the recovery area when retention > 0).
type DuplicateCleanupRequest struct {
	RemoveFileIDs []identity.FileID `json:"removeFileIds"`
}

// DuplicateCleanupResult reports the outcome of CleanDuplicates.
type DuplicateCleanupResult struct {
	RemovedCount int                          `json:"removedCount"`
	SkippedCount int                          `json:"skippedCount"`
	FreedBytes   int64                        `json:"freedBytes"`
	Recoveries   []storage.SyncRecoveryRecord `json:"recoveries,omitempty"`
	Errors       []string                     `json:"errors,omitempty"`
}

// NormalizeDuplicatePreference maps empty or unknown preference tokens to DupPrefSubtitle.
func NormalizeDuplicatePreference(pref string) string {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case DupPrefQuality:
		return DupPrefQuality
	case DupPrefSize:
		return DupPrefSize
	case DupPrefKeepAll:
		return DupPrefKeepAll
	default:
		return DupPrefSubtitle
	}
}

// ScanDuplicates scans one library (or all user libraries when libraryID is empty)
// using the default subtitle-first recommendation preset.
func (n *Node) ScanDuplicates(ctx context.Context, libraryID identity.LibraryID) (DuplicateScanReport, error) {
	return n.ScanDuplicatesWithPreference(ctx, libraryID, DupPrefSubtitle)
}

// ScanDuplicatesWithPreference detects byte-identical copies, same-work/same-cut/
// same-part alternate quality or subtitle copies, and same-work different cuts
// (kept by default). Multi-part files with distinct PartNumber slots are never
// flagged as duplicates of each other.
// Inputs: ctx, optional libraryID (empty scans all user libraries, excluding the
// managed offline cache library), and preference (subtitle|quality|size|keep_all).
// Returns: DuplicateScanReport sorted with highest-impact actionable groups first.
// Side effects: read-only SQLite queries plus lazy single-pass os.ReadDir checks
// strictly inside directories of candidate duplicate files to detect companion subtitles.
func (n *Node) ScanDuplicatesWithPreference(ctx context.Context, libraryID identity.LibraryID, preference string) (DuplicateScanReport, error) {
	pref := NormalizeDuplicatePreference(preference)
	rep := DuplicateScanReport{
		LibraryID:    libraryID,
		Preference:   pref,
		RecoveryDays: n.Config().EffectiveSyncDeleteRecoveryDays(),
	}
	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return rep, err
	}
	libNames := make(map[identity.LibraryID]string, len(libs))
	type rawEntry struct {
		mf       storage.SyncMediaFile
		exactKey string
	}
	var all []rawEntry
	for _, lib := range libs {
		if n.isOfflineCacheLibrary(lib) {
			continue
		}
		if libraryID != "" && lib.LibraryID != libraryID {
			continue
		}
		libNames[lib.LibraryID] = lib.Name
		files, err := n.store.ListLibrarySyncFiles(ctx, lib.LibraryID)
		if err != nil {
			return rep, err
		}
		for _, mf := range files {
			if err := ctx.Err(); err != nil {
				return rep, err
			}
			if !mf.Available || mf.FileRole == identity.FileRoleOfflineCache {
				continue
			}
			all = append(all, rawEntry{
				mf:       mf,
				exactKey: duplicateExactKey(mf),
			})
		}
	}
	rep.ScannedFiles = len(all)
	if len(all) < 2 {
		return rep, nil
	}

	byMedia := map[identity.MediaID][]rawEntry{}
	byExact := map[string][]rawEntry{}
	for _, e := range all {
		byMedia[e.mf.MediaID] = append(byMedia[e.mf.MediaID], e)
		if e.exactKey != "" {
			byExact[e.exactKey] = append(byExact[e.exactKey], e)
		}
	}

	// Only load metadata and scan companion subtitle files for MediaIDs or exact
	// hash buckets that actually have >= 2 candidate files.
	candMediaSet := map[identity.MediaID]bool{}
	for mid, list := range byMedia {
		if len(list) >= 2 {
			candMediaSet[mid] = true
		}
	}
	for _, list := range byExact {
		if len(list) >= 2 {
			for _, e := range list {
				candMediaSet[e.mf.MediaID] = true
			}
		}
	}
	if len(candMediaSet) == 0 {
		return rep, nil
	}
	candIDs := make([]identity.MediaID, 0, len(candMediaSet))
	for mid := range candMediaSet {
		candIDs = append(candIDs, mid)
	}
	works, err := n.store.ListWorksByIDs(ctx, candIDs)
	if err != nil {
		return rep, err
	}
	edByID := map[identity.EditionID]identity.Edition{}
	for _, mid := range candIDs {
		if eds, eerr := n.store.ListEditions(ctx, mid); eerr == nil {
			for _, ed := range eds {
				edByID[ed.EditionID] = ed
			}
		}
	}
	progByEd := map[identity.EditionID]storage.EditionProgress{}
	for edID := range edByID {
		if pr, perr := n.store.GetEditionProgress(ctx, edID); perr == nil {
			progByEd[edID] = pr
		}
	}

	dirCache := map[string][]string{}
	listDirNames := func(dir string) []string {
		clean := filepath.Clean(dir)
		if names, ok := dirCache[clean]; ok {
			return names
		}
		entries, derr := os.ReadDir(clean)
		if derr != nil {
			dirCache[clean] = nil
			return nil
		}
		names := make([]string, 0, len(entries))
		for _, ent := range entries {
			if !ent.IsDir() {
				names = append(names, ent.Name())
			}
		}
		dirCache[clean] = names
		return names
	}

	buildDupFile := func(e rawEntry) DuplicateFile {
		mf := e.mf
		w := works[mf.MediaID]
		ed := edByID[mf.EditionID]
		pr := progByEd[mf.EditionID]
		relSlash := filepath.ToSlash(filepath.Clean(mf.RelPath))
		fileName := filepath.Base(relSlash)
		parentDir := ""
		if d := filepath.ToSlash(filepath.Dir(relSlash)); d != "." && d != "/" && d != "" {
			parentDir = filepath.Base(d)
		}
		cp, tr := duplicateCutAndTraits(relSlash, ed.Label)
		var extSubs []string
		if mf.RootPath != "" && relSlash != "" {
			if abs, perr := safefs.PathWithinRoot(mf.RootPath, filepath.Join(mf.RootPath, filepath.FromSlash(relSlash))); perr == nil {
				extSubs = findCompanionSubtitles(abs, listDirNames(filepath.Dir(abs)))
			}
		}
		return DuplicateFile{
			File:         mf.MediaFile,
			WorkCode:     strings.TrimSpace(w.Code),
			WorkTitle:    strings.TrimSpace(w.Title),
			EditionID:    mf.EditionID,
			EditionLabel: ed.Label,
			LibraryName:  libNames[mf.LibraryID],
			FileName:     fileName,
			ParentDir:    parentDir,
			CutProfile:   cp,
			CutLabel:     duplicateCutLabel(cp, tr),
			ChineseSub:   tr.ChineseSub,
			ExternalSubs: extSubs,
			HasProgress:  pr.PositionMs > 0 || pr.Completed,
			PositionMs:   pr.PositionMs,
			Completed:    pr.Completed,
			exactKey:     e.exactKey,
			hasCode:      strings.TrimSpace(w.Code) != "",
		}
	}

	type slotKey struct {
		cut  identity.CutProfile
		part int
	}
	inActionableGroup := map[identity.FileID]bool{}
	var groups []DuplicateGroup

	// 1. Same-work grouping by (CutProfile, PartNumber), plus different-cuts overview.
	for _, mid := range candIDs {
		list := byMedia[mid]
		if len(list) < 2 {
			continue
		}
		w := works[mid]
		slots := map[slotKey][]DuplicateFile{}
		var slotOrder []slotKey
		for _, e := range list {
			df := buildDupFile(e)
			sk := slotKey{cut: df.CutProfile, part: df.File.PartNumber}
			if _, ok := slots[sk]; !ok {
				slotOrder = append(slotOrder, sk)
			}
			slots[sk] = append(slots[sk], df)
		}

		for _, sk := range slotOrder {
			sfiles := slots[sk]
			if len(sfiles) < 2 {
				continue
			}
			allExact := sfiles[0].exactKey != ""
			for _, f := range sfiles[1:] {
				if f.exactKey == "" || f.exactKey != sfiles[0].exactKey {
					allExact = false
					break
				}
			}
			kind := DupKindQuality
			if allExact {
				kind = DupKindExact
			}
			for _, f := range sfiles {
				inActionableGroup[f.File.FileID] = true
			}
			gid := fmt.Sprintf("work:%s:%s:%s:%s:%d", mid, sk.cut.Censor, sk.cut.Cut, sk.cut.Projection, sk.part)
			groups = append(groups, DuplicateGroup{
				GroupID:    gid,
				Kind:       kind,
				MediaID:    mid,
				Code:       strings.TrimSpace(w.Code),
				Title:      strings.TrimSpace(w.Title),
				CoverAsset: w.CoverAsset,
				PartNumber: sk.part,
				CutLabel:   sfiles[0].CutLabel,
				Files:      sfiles,
			})
		}

		// Detect distinct cuts (e.g. standard vs uncensored leak or director's cut)
		// without mixing multi-part slots (#1 vs #2 are never duplicates).
		type cutPartKind struct {
			cut     identity.CutProfile
			hasPart bool
		}
		cutBuckets := map[cutPartKind][]DuplicateFile{}
		var cutOrder []cutPartKind
		for _, sk := range slotOrder {
			cpk := cutPartKind{cut: sk.cut, hasPart: sk.part > 0}
			if _, ok := cutBuckets[cpk]; !ok {
				cutOrder = append(cutOrder, cpk)
			}
			cutBuckets[cpk] = append(cutBuckets[cpk], slots[sk]...)
		}
		if len(cutOrder) >= 2 {
			// Pick the best representative per (CutProfile, hasPart) when a bucket
			// only differs by quality/exact copies, or include part #1 when segmented.
			var reps []DuplicateFile
			for _, cpk := range cutOrder {
				b := append([]DuplicateFile(nil), cutBuckets[cpk]...)
				sortDuplicateFiles(b, pref)
				if cpk.hasPart {
					// Include the lowest part file of that cut so users see the cut without listing every segment as removable.
					best := b[0]
					for _, f := range b[1:] {
						if f.File.PartNumber > 0 && (best.File.PartNumber == 0 || f.File.PartNumber < best.File.PartNumber) {
							best = f
						}
					}
					reps = append(reps, best)
				} else {
					reps = append(reps, b[0])
				}
			}
			if len(reps) >= 2 {
				groups = append(groups, DuplicateGroup{
					GroupID:    fmt.Sprintf("cuts:%s", mid),
					Kind:       DupKindDifferentCuts,
					MediaID:    mid,
					Code:       strings.TrimSpace(w.Code),
					Title:      strings.TrimSpace(w.Title),
					CoverAsset: w.CoverAsset,
					Files:      reps,
				})
			}
		}
	}

	// 2. Cross-work byte-identical copies (e.g. an uncoded copy matching a coded work).
	exactKeys := make([]string, 0, len(byExact))
	for k, list := range byExact {
		if len(list) >= 2 {
			exactKeys = append(exactKeys, k)
		}
	}
	sort.Strings(exactKeys)
	for _, k := range exactKeys {
		list := byExact[k]
		var remaining []rawEntry
		distinctMedia := map[identity.MediaID]bool{}
		for _, e := range list {
			distinctMedia[e.mf.MediaID] = true
			if !inActionableGroup[e.mf.FileID] {
				remaining = append(remaining, e)
			}
		}
		if len(distinctMedia) < 2 || len(remaining) < 2 {
			continue
		}
		dfiles := make([]DuplicateFile, 0, len(remaining))
		for _, e := range remaining {
			dfiles = append(dfiles, buildDupFile(e))
		}
		// Pick primary work header preferring a coded work.
		primary := dfiles[0]
		for _, f := range dfiles[1:] {
			if f.hasCode && !primary.hasCode {
				primary = f
			} else if f.hasCode == primary.hasCode && f.File.MediaID < primary.File.MediaID {
				primary = f
			}
		}
		pw := works[primary.File.MediaID]
		groups = append(groups, DuplicateGroup{
			GroupID:    "exact:" + k,
			Kind:       DupKindExact,
			MediaID:    primary.File.MediaID,
			Code:       strings.TrimSpace(pw.Code),
			Title:      strings.TrimSpace(pw.Title),
			CoverAsset: pw.CoverAsset,
			Files:      dfiles,
		})
	}

	rep.Groups = groups
	ApplyDuplicatePreference(&rep, pref)
	return rep, nil
}

// ApplyDuplicatePreference re-scores every group in rep according to pref,
// updates RecommendedKeep and RecommendReasons, recomputes reclaimable totals,
// and sorts groups deterministically without re-reading disk or SQLite.
func ApplyDuplicatePreference(rep *DuplicateScanReport, preference string) {
	if rep == nil {
		return
	}
	pref := NormalizeDuplicatePreference(preference)
	rep.Preference = pref
	rep.TotalGroups = len(rep.Groups)
	rep.ExactGroups = 0
	rep.QualityGroups = 0
	rep.DifferentCutGroups = 0
	rep.ExtraFiles = 0
	rep.ReclaimableBytes = 0

	for i := range rep.Groups {
		g := &rep.Groups[i]
		g.TotalBytes = 0
		g.ReclaimableBytes = 0
		for j := range g.Files {
			g.TotalBytes += g.Files[j].File.SizeBytes
			g.Files[j].RecommendedKeep = false
			g.Files[j].RecommendReasons = nil
		}
		if g.Kind == DupKindDifferentCuts {
			sortDuplicateFiles(g.Files, pref)
			for j := range g.Files {
				g.Files[j].RecommendedKeep = true
				g.Files[j].RecommendReasons = []string{DupReasonDifferentCut}
			}
			rep.DifferentCutGroups++
			continue
		}
		sortDuplicateFiles(g.Files, pref)
		if pref == DupPrefKeepAll {
			for j := range g.Files {
				g.Files[j].RecommendedKeep = true
			}
		} else if len(g.Files) > 0 {
			g.Files[0].RecommendedKeep = true
			g.Files[0].RecommendReasons = computeRecommendReasons(g.Files[0], g.Files[1:])
			for j := 1; j < len(g.Files); j++ {
				g.ReclaimableBytes += g.Files[j].File.SizeBytes
				rep.ExtraFiles++
			}
			rep.ReclaimableBytes += g.ReclaimableBytes
		}
		if g.Kind == DupKindExact {
			rep.ExactGroups++
		} else {
			rep.QualityGroups++
		}
	}

	kindRank := func(k string) int {
		switch k {
		case DupKindExact:
			return 0
		case DupKindQuality:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(rep.Groups, func(i, j int) bool {
		gi, gj := rep.Groups[i], rep.Groups[j]
		if ki, kj := kindRank(gi.Kind), kindRank(gj.Kind); ki != kj {
			return ki < kj
		}
		if gi.ReclaimableBytes != gj.ReclaimableBytes {
			return gi.ReclaimableBytes > gj.ReclaimableBytes
		}
		ci, cj := strings.ToUpper(gi.Code), strings.ToUpper(gj.Code)
		if ci != cj {
			if ci == "" {
				return false
			}
			if cj == "" {
				return true
			}
			return ci < cj
		}
		if gi.TotalBytes != gj.TotalBytes {
			return gi.TotalBytes > gj.TotalBytes
		}
		return gi.GroupID < gj.GroupID
	})
}

// CleanDuplicates relocates each explicitly selected local file into the
// library's recovery area (via peersync.DeleteLocalFileWithReason using
// RecoveryReasonDuplicateCleanup, or deletes after size+fast_hash verification
// when SyncDeleteRecoveryDays is 0), refusing to remove the last remaining copy
// of a work unless a surviving byte-identical copy exists elsewhere.
// Inputs: ctx and req carrying RemoveFileIDs.
// Returns: DuplicateCleanupResult summarizing removed/skipped files and bytes freed.
// Side effects: moves removed files to .momo-recovery/sync/, records sync_recovery
// and sync_file_tombstone rows, soft-deletes emptied editions, updates catalog.db,
// and notifies sync peers and UI subscribers. Never removes unrequested sidecars.
func (n *Node) CleanDuplicates(ctx context.Context, req DuplicateCleanupRequest) (DuplicateCleanupResult, error) {
	var res DuplicateCleanupResult
	if len(req.RemoveFileIDs) == 0 {
		return res, nil
	}

	removeSet := map[identity.FileID]bool{}
	var targets []storage.SyncMediaFile
	for _, rawID := range req.RemoveFileIDs {
		if !identity.ValidID(string(rawID)) {
			res.SkippedCount++
			res.Errors = append(res.Errors, "invalid file identifier")
			continue
		}
		if removeSet[rawID] {
			continue
		}
		mf, err := n.store.GetSyncMediaFile(ctx, rawID)
		if err != nil {
			res.SkippedCount++
			res.Errors = append(res.Errors, storage.RedactLog(err.Error()))
			continue
		}
		if !mf.Available || mf.FileRole == identity.FileRoleOfflineCache {
			res.SkippedCount++
			res.Errors = append(res.Errors, "file is unavailable or managed offline cache")
			continue
		}
		removeSet[rawID] = true
		targets = append(targets, mf)
	}
	if len(targets) == 0 {
		return res, nil
	}

	// Build exact-copy lookup across all available non-cache files so a cross-work
	// byte-identical duplicate may be safely removed when another copy survives.
	survivingExact := map[string]bool{}
	if libs, err := n.store.ListLibraries(ctx); err == nil {
		for _, lib := range libs {
			if n.isOfflineCacheLibrary(lib) {
				continue
			}
			if files, ferr := n.store.ListLibrarySyncFiles(ctx, lib.LibraryID); ferr == nil {
				for _, f := range files {
					if !f.Available || f.FileRole == identity.FileRoleOfflineCache || removeSet[f.FileID] {
						continue
					}
					if ek := duplicateExactKey(f); ek != "" {
						survivingExact[ek] = true
					}
				}
			}
		}
	}

	// Guard against removing the last remaining available file of any work (unless
	// an identical surviving copy exists on another work).
	blockedMedia := map[identity.MediaID]bool{}
	byMedia := map[identity.MediaID][]storage.SyncMediaFile{}
	for _, mf := range targets {
		byMedia[mf.MediaID] = append(byMedia[mf.MediaID], mf)
	}
	for mid, mtargets := range byMedia {
		files, err := n.store.ListMediaFiles(ctx, mid)
		if err != nil {
			blockedMedia[mid] = true
			continue
		}
		surviving := 0
		for _, f := range files {
			if f.Available && f.FileRole != identity.FileRoleOfflineCache && !removeSet[f.FileID] {
				surviving++
			}
		}
		if surviving > 0 {
			continue
		}
		allHaveExactElsewhere := true
		for _, mt := range mtargets {
			if ek := duplicateExactKey(mt); ek == "" || !survivingExact[ek] {
				allHaveExactElsewhere = false
				break
			}
		}
		if !allHaveExactElsewhere {
			blockedMedia[mid] = true
		}
	}

	touchedEditions := map[identity.EditionID]bool{}
	for _, mf := range targets {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if blockedMedia[mf.MediaID] {
			res.SkippedCount++
			res.Errors = append(res.Errors, "refused to remove the last remaining file of a work")
			continue
		}
		rec, err := n.peersync.DeleteLocalFileWithReason(ctx, mf.FileID, peersync.RecoveryReasonDuplicateCleanup)
		if err != nil {
			res.SkippedCount++
			res.Errors = append(res.Errors, storage.RedactLog(err.Error()))
			continue
		}
		res.RemovedCount++
		res.FreedBytes += mf.SizeBytes
		if rec != nil {
			res.Recoveries = append(res.Recoveries, *rec)
		}
		if mf.EditionID != "" {
			touchedEditions[mf.EditionID] = true
		}
	}

	// Soft-delete any edition that now holds zero media files so Work Detail does
	// not keep stale empty edition tabs after duplicate cleanup.
	for edID := range touchedEditions {
		for mid := range byMedia {
			files, err := n.store.ListMediaFiles(ctx, mid)
			if err != nil {
				continue
			}
			remain := 0
			for _, f := range files {
				if f.EditionID == edID {
					remain++
				}
			}
			if remain == 0 {
				eds, _ := n.store.ListEditions(ctx, mid)
				for _, ed := range eds {
					if ed.EditionID == edID {
						_ = n.store.SoftDeleteEdition(ctx, edID)
						break
					}
				}
			}
		}
	}

	if res.RemovedCount > 0 {
		n.notify()
	}
	return res, nil
}

func duplicateExactKey(mf storage.SyncMediaFile) string {
	if h := strings.ToLower(strings.TrimSpace(mf.ContentHash)); h != "" {
		return "sha:" + h
	}
	if mf.SizeBytes > 0 {
		if fh := strings.TrimSpace(mf.FastHash); fh != "" {
			return fmt.Sprintf("fh:%d:%s", mf.SizeBytes, fh)
		}
	}
	return ""
}

func duplicateCutAndTraits(relSlash, editionLabel string) (identity.CutProfile, identity.ReleaseTraits) {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relSlash), `\`, "/"), "/")
	parts := strings.Split(norm, "/")
	base := ""
	if len(parts) > 0 {
		base = parts[len(parts)-1]
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	cp := identity.ExtractCutProfile(stem)
	tr := identity.ExtractReleaseTraits(stem)
	merge := func(src string) {
		if strings.TrimSpace(src) == "" {
			return
		}
		pp := identity.ExtractCutProfile(src)
		if cp.Censor == "" {
			cp.Censor = pp.Censor
		}
		if cp.Cut == "" {
			cp.Cut = pp.Cut
		}
		if cp.Projection == "" {
			cp.Projection = pp.Projection
		}
		pt := identity.ExtractReleaseTraits(src)
		tr.UncensoredLeak = tr.UncensoredLeak || pt.UncensoredLeak
		tr.ChineseSub = tr.ChineseSub || pt.ChineseSub
	}
	if len(parts) >= 2 {
		merge(parts[len(parts)-2])
	}
	if strings.TrimSpace(editionLabel) != "" && !strings.EqualFold(strings.TrimSpace(editionLabel), "Original") {
		merge(editionLabel)
	}
	return cp, tr
}

func duplicateCutLabel(p identity.CutProfile, tr identity.ReleaseTraits) string {
	switch {
	case p.Cut == "directors_cut":
		return "Director's Cut"
	case p.Censor == "uncensored" && tr.UncensoredLeak:
		return "Uncensored Leak"
	case p.Censor == "uncensored":
		return "Uncensored"
	case p.Censor == "decensored":
		return "Decensored"
	case p.Censor == "reduced_mosaic":
		return "Reduced Mosaic"
	case p.Cut == "extended":
		return "Extended"
	case p.Cut == "uncut":
		return "Uncut"
	case p.Cut == "theatrical":
		return "Theatrical"
	case p.Cut == "special":
		return "Special"
	case p.Cut == "sample":
		return "Sample"
	case p.Projection == "vr":
		return "VR"
	case p.Projection == "3d":
		return "3D"
	default:
		return ""
	}
}

func findCompanionSubtitles(videoAbs string, dirNames []string) []string {
	if len(dirNames) == 0 {
		return nil
	}
	base := filepath.Base(videoAbs)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return nil
	}
	lowStem := strings.ToLower(stem)
	otherVideoStems := map[string]bool{}
	for _, name := range dirNames {
		if strings.EqualFold(name, base) {
			continue
		}
		if isDupVideoExt(strings.ToLower(filepath.Ext(name))) {
			otherVideoStems[strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))] = true
		}
	}
	var subs []string
	for _, name := range dirNames {
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".srt", ".ass", ".ssa", ".vtt", ".sub", ".sup":
		default:
			continue
		}
		if len(name) <= len(stem) || name[len(stem)] != '.' || !strings.EqualFold(name[:len(stem)], stem) {
			continue
		}
		entryStem := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if entryStem != lowStem && otherVideoStems[entryStem] {
			continue
		}
		subs = append(subs, name)
	}
	sort.Strings(subs)
	return subs
}

func isDupVideoExt(ext string) bool {
	switch ext {
	case ".mp4", ".mkv", ".mov", ".avi", ".wmv", ".webm", ".m4v", ".ts", ".m2ts",
		".flv", ".rmvb", ".vob", ".mpg", ".mpeg", ".3gp", ".iso":
		return true
	default:
		return false
	}
}

func dupResolutionScore(w, h int) int64 {
	eff := h
	if alt := (w * 9) / 16; alt > eff {
		eff = alt
	}
	if eff > 8640 {
		eff = 8640
	}
	if eff < 0 {
		return 0
	}
	return int64(eff)
}

func dupCodecScore(codec string) int64 {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "av1", "av01":
		return 4
	case "hevc", "h265", "h.265", "x265":
		return 3
	case "vp9":
		return 2
	case "h264", "avc", "x264":
		return 1
	default:
		return 0
	}
}

func dupSubtitleScore(f DuplicateFile) int64 {
	if len(f.ExternalSubs) > 0 && f.ChineseSub {
		return 3
	}
	if len(f.ExternalSubs) > 0 {
		return 2
	}
	if f.ChineseSub {
		return 1
	}
	return 0
}

func dupProgressScore(f DuplicateFile) int64 {
	if f.Completed {
		return 2
	}
	if f.HasProgress && f.PositionMs > 0 {
		return 1
	}
	return 0
}

func dupRoleScore(role string) int64 {
	switch role {
	case identity.FileRoleAV1Derivative:
		return 2
	case identity.FileRoleOriginal, "":
		return 1
	default:
		return 0
	}
}

func scoreDuplicateFile(f DuplicateFile, pref string) int64 {
	coded := int64(0)
	if f.hasCode {
		coded = 1
	}
	sub := dupSubtitleScore(f)
	res := dupResolutionScore(f.File.Width, f.File.Height)
	codec := dupCodecScore(f.File.VideoCodec)
	prog := dupProgressScore(f)
	sizeMB := f.File.SizeBytes / (1 << 20)
	if sizeMB < 0 {
		sizeMB = 0
	}
	if sizeMB > 9_999_999 {
		sizeMB = 9_999_999
	}
	role := dupRoleScore(f.File.FileRole)

	// Pack ranked tiers deterministically into int64 (always prefer coded work on cross-work exact matches).
	const codedWeight int64 = 1_000_000_000_000_000
	switch pref {
	case DupPrefQuality:
		return coded*codedWeight + res*10_000_000_000 + codec*1_000_000_000 + sub*100_000_000 + prog*10_000_000 + sizeMB + role
	case DupPrefSize:
		return coded*codedWeight + sizeMB*10_000_000 + res*1_000 + sub*100 + codec*10 + prog*3 + role
	default: // DupPrefSubtitle (and ordering for DupPrefKeepAll)
		sizeTier := min(sizeMB/10, 99_990)
		return coded*codedWeight + sub*100_000_000_000 + res*10_000_000 + codec*1_000_000 + prog*100_000 + sizeTier + role
	}
}

func sortDuplicateFiles(files []DuplicateFile, pref string) {
	for i := range files {
		files[i].Score = scoreDuplicateFile(files[i], pref)
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].Score != files[j].Score {
			return files[i].Score > files[j].Score
		}
		if files[i].File.SizeBytes != files[j].File.SizeBytes {
			return files[i].File.SizeBytes > files[j].File.SizeBytes
		}
		return files[i].File.FileID < files[j].File.FileID
	})
}

func computeRecommendReasons(best DuplicateFile, others []DuplicateFile) []string {
	if len(others) == 0 {
		return nil
	}
	var reasons []string
	beatsCoded, beatsExtSub, beatsZHSub, beatsRes, beatsCodec, beatsProg, beatsSize := false, false, false, false, false, false, false
	bestRes := dupResolutionScore(best.File.Width, best.File.Height)
	bestCodec := dupCodecScore(best.File.VideoCodec)
	bestProg := dupProgressScore(best)
	for _, o := range others {
		if best.hasCode && !o.hasCode {
			beatsCoded = true
		}
		if len(best.ExternalSubs) > 0 && len(o.ExternalSubs) == 0 {
			beatsExtSub = true
		}
		if best.ChineseSub && !o.ChineseSub {
			beatsZHSub = true
		}
		if bestRes > dupResolutionScore(o.File.Width, o.File.Height) {
			beatsRes = true
		}
		if bestCodec > dupCodecScore(o.File.VideoCodec) {
			beatsCodec = true
		}
		if bestProg > dupProgressScore(o) {
			beatsProg = true
		}
		if best.File.SizeBytes > o.File.SizeBytes {
			beatsSize = true
		}
	}
	if beatsCoded {
		reasons = append(reasons, DupReasonCodedWork)
	}
	if beatsExtSub {
		reasons = append(reasons, DupReasonExternalSub)
	}
	if beatsZHSub {
		reasons = append(reasons, DupReasonChineseSub)
	}
	if beatsRes {
		reasons = append(reasons, DupReasonHigherRes)
	}
	if beatsCodec {
		reasons = append(reasons, DupReasonBetterCodec)
	}
	if beatsProg {
		reasons = append(reasons, DupReasonWatched)
	}
	if len(reasons) == 0 && beatsSize {
		reasons = append(reasons, DupReasonLargerFile)
	}
	return reasons
}
