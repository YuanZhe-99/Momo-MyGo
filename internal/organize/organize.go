// Package organize implements Momo MyGo's safe path template renderer, Dry Run
// planner, journaled file mover (with cross-volume copy-verify-commit), and
// one-click batch Undo.
package organize

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// DefaultTemplate is the default organization path template matching design/Organize.html.
const DefaultTemplate = "{Year}/{Studio}/{Code} - {Title}/{Code}.{Ext}"

// ReasonMissingCode identifies a skipped_conflict plan item skipped because the
// path template includes {Code} and the work currently has no catalog code.
const ReasonMissingCode = "missing_code"

// TemplateFields supplies metadata values interpolated into a path template.
type TemplateFields struct {
	Year       string
	Studio     string
	Series     string
	Performer  string
	Namespace  string
	Code       string
	Title      string
	Edition    string
	Resolution string
	Part       string
	Ext        string
}

// PlanItem describes one proposed file move or conflict skip in a Dry Run.
type PlanItem struct {
	OpID        string                  `json:"opId"`
	FileID      identity.FileID         `json:"fileId"`
	MediaID     identity.MediaID        `json:"mediaId"`
	Code        string                  `json:"code"`
	SrcRoot     string                  `json:"srcRoot"`
	SrcRel      string                  `json:"srcRel"`
	DstRoot     string                  `json:"dstRoot"`
	DstRel      string                  `json:"dstRel"`
	CrossVolume bool                    `json:"crossVolume"`
	Companions  []storage.CompanionMove `json:"companions"`
	ContentHash string                  `json:"contentHash"`
	Status      string                  `json:"status"` // "ready", "noop", "skipped_conflict"
	Reason      string                  `json:"reason"`
}

// Plan is the read-only Dry Run preview of organizing a library.
type Plan struct {
	LibraryID     identity.LibraryID `json:"libraryId"`
	LibraryName   string             `json:"libraryName"`
	Template      string             `json:"template"`
	Items         []PlanItem         `json:"items"`
	ReadyCount    int                `json:"readyCount"`
	CrossVolCount int                `json:"crossVolCount"`
	ConflictCount int                `json:"conflictCount"`
	NoopCount     int                `json:"noopCount"`
}

var (
	reMultiSpace    = regexp.MustCompile(`\s+`)
	reSiblingLetter = regexp.MustCompile(`(?i)[-_ .]([A-Z])$`)
	winReservedName = map[string]bool{
		"CON": true, "PRN": true, "AUX": true, "NUL": true,
		"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
		"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	}
)

// RenderTemplate renders tpl using f, sanitizing every path segment for
// cross-platform safety (Windows + macOS + Linux) and rejecting path traversal.
// Inputs: template string tpl and TemplateFields f.
// Returns: normalized forward-slash relative path inside the library root.
func RenderTemplate(tpl string, f TemplateFields) (string, error) {
	return renderTemplate(tpl, f, true)
}

func renderTemplate(tpl string, f TemplateFields, sanitize bool) (string, error) {
	tpl = strings.TrimSpace(tpl)
	if tpl == "" {
		tpl = DefaultTemplate
	}
	year := strings.TrimSpace(f.Year)
	if len(year) >= 4 {
		year = year[:4]
	}
	if year == "" {
		year = "Unknown Year"
	}
	studio := fallback(f.Studio, "Unknown Studio")
	series := fallback(f.Series, "Standalone")
	performer := fallback(f.Performer, "Unknown Performer")
	ns := fallback(f.Namespace, "local")
	code := strings.TrimSpace(f.Code)
	if code == "" {
		code = fallback(f.Title, "Untitled")
	}
	title := fallback(f.Title, code)
	edition := strings.TrimSpace(f.Edition)
	res := strings.TrimSpace(f.Resolution)
	part := strings.TrimSpace(f.Part)
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(f.Ext)), ".")
	if ext == "" {
		ext = "mp4"
	}

	cleanSeg := func(s string, maxRunes int) string {
		if sanitize {
			return sanitizeSegment(s, maxRunes)
		}
		return sanitizeMinimal(s)
	}

	repl := strings.NewReplacer(
		"{Year}", cleanSeg(year, 16),
		"{Studio}", cleanSeg(studio, 64),
		"{Series}", cleanSeg(series, 64),
		"{Performer}", cleanSeg(performer, 64),
		"{Namespace}", cleanSeg(ns, 24),
		"{Code}", cleanSeg(code, 48),
		"{Title}", cleanSeg(title, 80),
		"{Edition}", cleanSeg(edition, 32),
		"{Resolution}", cleanSeg(res, 16),
		"{Part}", cleanSeg(part, 16),
		"{Ext}", sanitizeSegment(ext, 12),
	)

	raw := strings.ReplaceAll(repl.Replace(tpl), `\`, "/")
	rawParts := strings.Split(raw, "/")
	var cleanParts []string
	for i, seg := range rawParts {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		isFile := i == len(rawParts)-1
		if isFile {
			// Preserve multi-part suffix before extension if {Part} wasn't in template.
			if part != "" && !strings.Contains(tpl, "{Part}") {
				e := filepath.Ext(seg)
				base := strings.TrimSuffix(seg, e)
				seg = base + "-" + cleanSeg(part, 16) + e
			}
			if sanitize {
				seg = sanitizeFilename(seg, 140)
			} else {
				seg = sanitizeMinimal(seg)
				if seg == "" {
					seg = "file." + ext
				}
			}
		} else {
			seg = cleanSeg(seg, 96)
		}
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		cleanParts = append(cleanParts, seg)
	}
	if len(cleanParts) == 0 {
		return "", errors.New("organize: template produced empty path")
	}
	return strings.Join(cleanParts, "/"), nil
}

// SaveTemplate validates and persists a library's organization path template,
// advancing organize_template_rev and organize_template_node so synced peers
// converge on the updated layout via LWW revision rules.
// Inputs: ctx, store, libraryID, and template (must be non-empty and render cleanly).
// Returns: the updated storage.Library record or an error.
func SaveTemplate(ctx context.Context, store *storage.Store, libraryID identity.LibraryID, template string) (storage.Library, error) {
	tpl := strings.TrimSpace(template)
	if tpl == "" {
		return storage.Library{}, errors.New("organize: template cannot be empty")
	}
	if _, err := RenderTemplate(tpl, TemplateFields{
		Year:       "2026",
		Studio:     "Studio",
		Series:     "Series",
		Performer:  "Performer",
		Namespace:  identity.NamespaceStandard,
		Code:       "SAMPLE-001",
		Title:      "Title",
		Edition:    "Edition",
		Resolution: "1080p",
		Part:       "cd1",
		Ext:        "mp4",
	}); err != nil {
		return storage.Library{}, err
	}
	lib, err := store.GetLibrary(ctx, libraryID)
	if err != nil {
		return storage.Library{}, err
	}
	newRev, err := store.NextLamport(ctx, lib.OrganizeTemplateRev)
	if err != nil {
		return storage.Library{}, err
	}
	lib.PathTemplate = tpl
	lib.OrganizeTemplateRev = newRev
	lib.OrganizeTemplateNode = store.LocalNode()
	return store.UpdateLibrarySettings(ctx, lib)
}

type planCandidate struct {
	mf         storage.SyncMediaFile
	code       string
	srcRoot    string
	srcRel     string
	srcAbs     string
	dstRoot    string
	dstRel     string
	dstAbs     string
	dstKey     string
	crossVol   bool
	editionTag string
	resolution string
	videoCodec string
	siblingLtr string
	isNoop     bool
}

func (c *planCandidate) setDstRel(dstRel string) {
	c.dstRel = dstRel
	c.dstAbs = filepath.Clean(filepath.Join(c.dstRoot, filepath.FromSlash(dstRel)))
	c.dstKey = strings.ToLower(c.dstAbs)
}

// PlanLibrary computes a non-destructive Dry Run plan for lib without modifying
// any files on disk or in the database.
// Inputs: ctx, store, lib, and optional templateOverride (uses lib.PathTemplate when empty).
// Returns: Plan with ready, cross-volume, no-op, and conflict counts.
// Notes: files are sorted deterministically by (sync_file_id, rel_path, file_id)
// so independent peers compute identical destinations. Distinct moving files
// sharing a MediaID that collide on dstRel are disambiguated deterministically
// (sibling -A/-B set, then edition/resolution/codec tags, then -cd1/-cd2), while
// unrelated or pre-existing unknown files on disk are always skipped_conflict.
func PlanLibrary(ctx context.Context, store *storage.Store, lib storage.Library, templateOverride string) (Plan, error) {
	tpl := strings.TrimSpace(templateOverride)
	if tpl == "" {
		tpl = strings.TrimSpace(lib.PathTemplate)
	}
	if tpl == "" {
		tpl = DefaultTemplate
	}
	plan := Plan{
		LibraryID:   lib.LibraryID,
		LibraryName: lib.Name,
		Template:    tpl,
	}
	if len(lib.Roots) == 0 {
		return plan, nil
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}

	syncFiles, err := store.ListLibrarySyncFiles(ctx, lib.LibraryID)
	if err != nil {
		return plan, err
	}

	cleanRoots := make([]string, 0, len(lib.Roots))
	for _, r := range lib.Roots {
		if strings.TrimSpace(r) != "" {
			cleanRoots = append(cleanRoots, filepath.Clean(r))
		}
	}
	if len(cleanRoots) == 0 {
		return plan, nil
	}
	fallbackRoot := pickHealthyRoot(cleanRoots)

	// Filter to available files belonging to one of lib's configured roots and
	// sort deterministically before planning.
	var available []storage.SyncMediaFile
	for _, mf := range syncFiles {
		if !mf.Available {
			continue
		}
		if !matchesAnyRoot(mf.RootPath, cleanRoots) {
			continue
		}
		available = append(available, mf)
	}
	sort.Slice(available, func(i, j int) bool {
		ai, aj := available[i], available[j]
		if ai.SyncFileID != "" && aj.SyncFileID != "" && ai.SyncFileID != aj.SyncFileID {
			return ai.SyncFileID < aj.SyncFileID
		}
		if (ai.SyncFileID != "") != (aj.SyncFileID != "") {
			return ai.SyncFileID != ""
		}
		ri := filepath.ToSlash(filepath.Clean(ai.RelPath))
		rj := filepath.ToSlash(filepath.Clean(aj.RelPath))
		if ri != rj {
			return ri < rj
		}
		if ai.RootPath != aj.RootPath {
			return ai.RootPath < aj.RootPath
		}
		return ai.FileID < aj.FileID
	})

	// Step 1: build base rendered destinations for every candidate.
	candidates := make([]*planCandidate, 0, len(available))
	for _, mf := range available {
		if err := ctx.Err(); err != nil {
			return plan, err
		}
		w, err := store.GetWork(ctx, mf.MediaID)
		if err != nil {
			continue
		}
		rel, _ := store.GetWorkRelations(ctx, mf.MediaID)
		eds, _ := store.ListEditions(ctx, mf.MediaID)
		rawEdLabel := ""
		for _, ed := range eds {
			if ed.EditionID == mf.EditionID && !strings.EqualFold(ed.Label, "Original") {
				rawEdLabel = ed.Label
				break
			}
		}
		edTag := rawEdLabel
		if isGenericEditionLabel(edTag) {
			edTag = ""
		}
		firstPerf := ""
		if len(rel.Performers) > 0 {
			firstPerf = rel.Performers[0].Name
		}

		srcRelNorm := filepath.ToSlash(filepath.Clean(mf.RelPath))
		srcStem := strings.TrimSuffix(filepath.Base(srcRelNorm), filepath.Ext(srcRelNorm))
		part := detectPart(srcRelNorm, mf.PartNumber)
		res := resolutionLabel(mf.Height)
		ext := strings.TrimPrefix(filepath.Ext(srcRelNorm), ".")

		codeField := strings.TrimSpace(w.Code)
		if strings.Contains(tpl, "{Code}") && codeField == "" {
			cleanRoot := filepath.Clean(mf.RootPath)
			plan.ConflictCount++
			plan.Items = append(plan.Items, PlanItem{
				OpID:        string(identity.NewFileID()),
				FileID:      mf.FileID,
				MediaID:     mf.MediaID,
				SrcRoot:     cleanRoot,
				SrcRel:      srcRelNorm,
				DstRoot:     cleanRoot,
				DstRel:      srcRelNorm,
				ContentHash: mf.ContentHash,
				Status:      "skipped_conflict",
				Reason:      ReasonMissingCode,
			})
			continue
		}
		titleField := strings.TrimSpace(w.Title)
		if codeField == "" {
			codeField = fallback(titleField, srcStem)
		}
		if titleField == "" {
			titleField = codeField
		}

		dstRel, err := renderTemplate(tpl, TemplateFields{
			Year:       w.ReleaseDate,
			Studio:     rel.StudioName,
			Series:     rel.SeriesName,
			Performer:  firstPerf,
			Namespace:  w.Namespace,
			Code:       codeField,
			Title:      titleField,
			Edition:    edTag,
			Resolution: res,
			Part:       part,
			Ext:        ext,
		}, lib.SanitizeFilenames)
		if err != nil {
			continue
		}

		cleanRoot := filepath.Clean(mf.RootPath)
		dstRoot := cleanRoot
		if dstRoot == "" {
			dstRoot = fallbackRoot
		}
		srcAbs := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(srcRelNorm)))
		c := &planCandidate{
			mf:         mf,
			code:       w.Code,
			srcRoot:    cleanRoot,
			srcRel:     srcRelNorm,
			srcAbs:     srcAbs,
			dstRoot:    dstRoot,
			crossVol:   !sameVolume(cleanRoot, dstRoot),
			editionTag: edTag,
			resolution: res,
			videoCodec: strings.ToLower(strings.TrimSpace(mf.VideoCodec)),
			siblingLtr: extractSiblingLetter(srcStem),
		}
		c.setDstRel(dstRel)
		c.isNoop = c.srcAbs == c.dstAbs
		candidates = append(candidates, c)
	}

	// Step 2: reserve exact-match noop destinations so movers cannot claim them.
	claimedDst := map[string]bool{}
	noopByDst := map[string]*planCandidate{}
	moverGroups := map[string][]*planCandidate{}
	var groupOrder []string
	for _, c := range candidates {
		if c.isNoop {
			claimedDst[c.dstKey] = true
			if _, exists := noopByDst[c.dstKey]; !exists {
				noopByDst[c.dstKey] = c
			}
			continue
		}
		if _, exists := moverGroups[c.dstKey]; !exists {
			groupOrder = append(groupOrder, c.dstKey)
		}
		moverGroups[c.dstKey] = append(moverGroups[c.dstKey], c)
	}

	// Step 3: deterministically disambiguate same-MediaID collisions.
	for _, dstKey := range groupOrder {
		grp := moverGroups[dstKey]
		noopHolder := noopByDst[dstKey]

		// Partition by MediaID while preserving deterministic order.
		byMedia := map[identity.MediaID][]*planCandidate{}
		var mediaOrder []identity.MediaID
		for _, c := range grp {
			if _, ok := byMedia[c.mf.MediaID]; !ok {
				mediaOrder = append(mediaOrder, c.mf.MediaID)
			}
			byMedia[c.mf.MediaID] = append(byMedia[c.mf.MediaID], c)
		}

		for _, mid := range mediaOrder {
			sub := byMedia[mid]
			if len(sub) == 1 {
				// Single mover targeting a path already occupied by a noop file of the
				// same MediaID: disambiguate only if it carries an explicit, distinct
				// non-generic tag (edition/resolution/codec); otherwise keep the base
				// path so it is reported as skipped_conflict (never silently renamed).
				if noopHolder != nil && noopHolder.mf.MediaID == mid {
					if tag := distinctTagAgainst(sub[0], noopHolder); tag != "" {
						sub[0].setDstRel(appendFilenameSuffix(sub[0].dstRel, tag, lib.SanitizeFilenames))
					}
				}
				continue
			}
			disambiguateSameMediaGroup(sub, lib.SanitizeFilenames)
		}
	}

	// Step 4: emit PlanItems with strict conflict checks and per-part sidecars.
	claimedCompSrc := map[string]bool{}
	dirCache := map[string][]os.DirEntry{}
	for _, c := range candidates {
		item := PlanItem{
			OpID:        string(identity.NewFileID()),
			FileID:      c.mf.FileID,
			MediaID:     c.mf.MediaID,
			Code:        c.code,
			SrcRoot:     c.srcRoot,
			SrcRel:      c.srcRel,
			DstRoot:     c.dstRoot,
			DstRel:      c.dstRel,
			CrossVolume: c.crossVol,
			ContentHash: c.mf.ContentHash,
		}

		if c.srcAbs == c.dstAbs {
			item.Status = "noop"
			plan.NoopCount++
			plan.Items = append(plan.Items, item)
			claimedDst[c.dstKey] = true
			continue
		}

		// Conflict check 1: another planned op already targets dstAbs.
		if claimedDst[c.dstKey] {
			item.Status = "skipped_conflict"
			item.Reason = fmt.Sprintf("%s already targeted by another file in this batch (add {Edition} or review)", filepath.Base(c.dstRel))
			plan.ConflictCount++
			plan.Items = append(plan.Items, item)
			continue
		}

		// Conflict check 2: a file already exists at dstAbs on disk (never overwrite),
		// allowing strictly same-file case-only renames (e.g. momo-104.mkv -> MOMO-104.mkv).
		if _, statErr := os.Lstat(c.dstAbs); statErr == nil {
			if !(isCaseOnlyRename(c.srcAbs, c.dstAbs) && sameFileOnDisk(c.srcAbs, c.dstAbs)) {
				item.Status = "skipped_conflict"
				item.Reason = fmt.Sprintf("%s already exists at destination (never overwritten by default)", filepath.Base(c.dstRel))
				plan.ConflictCount++
				plan.Items = append(plan.Items, item)
				continue
			}
		}

		if lib.MoveSidecars {
			item.Companions = findCompanionMoves(c.srcRoot, c.srcRel, c.dstRel, claimedCompSrc, dirCache)
		}
		item.Status = "ready"
		claimedDst[c.dstKey] = true
		plan.ReadyCount++
		if c.crossVol {
			plan.CrossVolCount++
		}
		plan.Items = append(plan.Items, item)
	}
	return plan, nil
}

func disambiguateSameMediaGroup(group []*planCandidate, sanitize bool) {
	if len(group) < 2 {
		return
	}
	// (a) Contiguous distinct sibling letter suffixes (e.g. -A/-B, -A/-B/-C).
	if letters, ok := contiguousSiblingLetters(group); ok {
		for i, c := range group {
			c.setDstRel(appendFilenameSuffix(c.dstRel, letters[i], sanitize))
		}
		return
	}
	// (b) Minimal combination of distinct Edition / Resolution / VideoCodec tags.
	if tags, ok := distinctAttributeTags(group); ok {
		for i, c := range group {
			if tags[i] != "" {
				c.setDstRel(appendFilenameSuffix(c.dstRel, tags[i], sanitize))
			}
		}
		return
	}
	// (c) Deterministic canonical part tags (-cd1, -cd2, ...) following the
	// pre-sorted (sync_file_id, rel_path, file_id) order.
	for i, c := range group {
		c.setDstRel(appendFilenameSuffix(c.dstRel, identity.FormatPartTag(i+1), sanitize))
	}
}

func contiguousSiblingLetters(group []*planCandidate) ([]string, bool) {
	letters := make([]string, len(group))
	seen := make(map[byte]bool, len(group))
	var minCh, maxCh byte = 'Z', 'A'
	for i, c := range group {
		if len(c.siblingLtr) != 1 {
			return nil, false
		}
		ch := c.siblingLtr[0]
		if ch < 'A' || ch > 'Z' || seen[ch] {
			return nil, false
		}
		seen[ch] = true
		if ch < minCh {
			minCh = ch
		}
		if ch > maxCh {
			maxCh = ch
		}
		letters[i] = c.siblingLtr
	}
	if int(maxCh-minCh)+1 != len(group) {
		return nil, false
	}
	return letters, true
}

func distinctAttributeTags(group []*planCandidate) ([]string, bool) {
	edDiff := hasDifferingValues(group, func(c *planCandidate) string { return strings.ToLower(c.editionTag) })
	resDiff := hasDifferingValues(group, func(c *planCandidate) string { return strings.ToLower(c.resolution) })
	codecDiff := hasDifferingValues(group, func(c *planCandidate) string { return strings.ToLower(c.videoCodec) })
	if !edDiff && !resDiff && !codecDiff {
		return nil, false
	}

	tags := make([]string, len(group))
	seen := make(map[string]bool, len(group))
	for i, c := range group {
		var parts []string
		if edDiff && c.editionTag != "" {
			parts = append(parts, c.editionTag)
		}
		if resDiff && c.resolution != "" {
			parts = append(parts, c.resolution)
		}
		if codecDiff && c.videoCodec != "" {
			parts = append(parts, c.videoCodec)
		}
		tag := strings.Join(parts, "-")
		key := strings.ToLower(tag)
		if seen[key] {
			return nil, false
		}
		seen[key] = true
		tags[i] = tag
	}
	return tags, true
}

func distinctTagAgainst(mover, holder *planCandidate) string {
	var parts []string
	if mover.editionTag != "" && !strings.EqualFold(mover.editionTag, holder.editionTag) {
		parts = append(parts, mover.editionTag)
	}
	if mover.resolution != "" && !strings.EqualFold(mover.resolution, holder.resolution) {
		parts = append(parts, mover.resolution)
	}
	if mover.videoCodec != "" && !strings.EqualFold(mover.videoCodec, holder.videoCodec) {
		parts = append(parts, mover.videoCodec)
	}
	return strings.Join(parts, "-")
}

func hasDifferingValues(group []*planCandidate, get func(*planCandidate) string) bool {
	if len(group) < 2 {
		return false
	}
	first := get(group[0])
	for _, c := range group[1:] {
		if get(c) != first {
			return true
		}
	}
	return false
}

func appendFilenameSuffix(dstRel, suffix string, sanitize bool) string {
	if strings.TrimSpace(suffix) == "" {
		return dstRel
	}
	cleanSuffix := sanitizeMinimal(suffix)
	if sanitize {
		cleanSuffix = sanitizeSegment(suffix, 32)
	}
	if cleanSuffix == "" {
		return dstRel
	}
	dir := path.Dir(dstRel)
	base := path.Base(dstRel)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	newBase := stem + "-" + cleanSuffix + ext
	if sanitize {
		newBase = sanitizeFilename(newBase, 140)
	}
	if dir == "." || dir == "" {
		return newBase
	}
	return dir + "/" + newBase
}

func extractSiblingLetter(stem string) string {
	m := reSiblingLetter.FindStringSubmatch(stem)
	if len(m) != 2 {
		return ""
	}
	return strings.ToUpper(m[1])
}

func isGenericEditionLabel(label string) bool {
	low := strings.ToLower(strings.TrimSpace(label))
	if low == "" || low == "original" {
		return true
	}
	if strings.HasPrefix(low, "multi-part") || strings.Contains(low, "unknown duration") {
		return true
	}
	return false
}

func pickHealthyRoot(roots []string) string {
	for _, r := range roots {
		if safefs.CheckRootHealth(r, "", 0).Healthy {
			return r
		}
	}
	return roots[0]
}

func matchesAnyRoot(rootPath string, cleanRoots []string) bool {
	if strings.TrimSpace(rootPath) == "" {
		return false
	}
	cand := norm.NFC.String(filepath.ToSlash(filepath.Clean(rootPath)))
	for _, r := range cleanRoots {
		rn := norm.NFC.String(filepath.ToSlash(r))
		if cand == rn || safefs.SamePath(rootPath, r) {
			return true
		}
	}
	return false
}

func isCaseOnlyRename(srcAbs, dstAbs string) bool {
	return srcAbs != dstAbs && strings.EqualFold(srcAbs, dstAbs)
}

func sameFileOnDisk(a, b string) bool {
	sa, ea := os.Lstat(a)
	if ea != nil {
		return false
	}
	sb, eb := os.Lstat(b)
	if eb != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

// commitFileMove persists the file's updated location while bumping path_rev
// and per-library sync_seq so peers replay the move locally without downloading.
func commitFileMove(ctx context.Context, store *storage.Store, fileID identity.FileID, rootPath, relPath string) error {
	sf, err := store.GetSyncMediaFile(ctx, fileID)
	if err != nil {
		return err
	}
	newRev, err := store.NextLamport(ctx, sf.PathRev)
	if err != nil {
		return err
	}
	_, err = store.ApplySyncFileMove(ctx, fileID, rootPath, relPath, newRev, store.LocalNode(), true)
	return err
}

// ApplyPlan writes the recovery journal to media.db before moving any bytes,
// executes all ready operations (same-volume atomic rename or cross-volume
// copy -> SHA-256 verify -> commit -> cleanup), and skips all conflicts safely.
// Inputs: ctx, store, plan, and forceCrossVolume (true to test copy-verify-commit on single disk).
// Returns: committed OrganizeBatch record or an error.
func ApplyPlan(ctx context.Context, store *storage.Store, plan Plan, forceCrossVolume bool) (storage.OrganizeBatch, error) {
	var ops []storage.OrganizeOp
	for _, it := range plan.Items {
		if it.Status == "noop" {
			continue
		}
		opStatus := "pending"
		if it.Status == "skipped_conflict" {
			opStatus = "skipped_conflict"
		}
		ops = append(ops, storage.OrganizeOp{
			OpID:        it.OpID,
			FileID:      it.FileID,
			SrcRoot:     it.SrcRoot,
			SrcRel:      it.SrcRel,
			DstRoot:     it.DstRoot,
			DstRel:      it.DstRel,
			CrossVolume: it.CrossVolume || forceCrossVolume,
			Companions:  it.Companions,
			ContentHash: it.ContentHash,
			Status:      opStatus,
			Reason:      it.Reason,
		})
	}
	if len(ops) == 0 {
		return storage.OrganizeBatch{}, errors.New("organize: no pending operations to apply")
	}

	// Write recovery journal BEFORE touching any files on disk.
	batch, err := store.CreateOrganizeBatch(ctx, storage.OrganizeBatch{
		LibraryID:     string(plan.LibraryID),
		LibraryName:   plan.LibraryName,
		Template:      plan.Template,
		Status:        "running",
		ConflictCount: plan.ConflictCount,
	}, ops)
	if err != nil {
		return storage.OrganizeBatch{}, err
	}

	moved := 0
	conflicts := plan.ConflictCount
	failed := 0
	for _, op := range ops {
		if op.Status == "skipped_conflict" {
			continue
		}
		if err := ctx.Err(); err != nil {
			status := "failed"
			if moved > 0 {
				status = "partial_failure"
			}
			_ = store.UpdateOrganizeBatchCounts(context.Background(), batch.BatchID, status, moved, conflicts, failed+1)
			batch.Status = status
			batch.MovedCount = moved
			batch.ConflictCount = conflicts
			batch.FailedCount = failed + 1
			return batch, err
		}
		srcAbs := filepath.Clean(filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel)))
		dstAbs := filepath.Clean(filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel)))
		if _, err := safefs.PathWithinRoot(op.SrcRoot, srcAbs); err != nil {
			failed++
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", err.Error(), nil)
			continue
		}
		if _, err := safefs.PathWithinRoot(op.DstRoot, dstAbs); err != nil {
			failed++
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", err.Error(), nil)
			continue
		}

		caseOnly := isCaseOnlyRename(srcAbs, dstAbs) && sameFileOnDisk(srcAbs, dstAbs)

		// Verify source identity has not changed since planning (when hashed).
		srcHash := op.ContentHash
		if srcHash != "" {
			curHash, herr := probe.HashFile(ctx, srcAbs)
			if herr != nil {
				failed++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "source unreadable: "+herr.Error(), nil)
				continue
			}
			if !strings.EqualFold(curHash, srcHash) {
				failed++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "source file changed since plan", nil)
				continue
			}
		} else if op.CrossVolume && !caseOnly {
			h, herr := probe.HashFile(ctx, srcAbs)
			if herr != nil {
				failed++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "source unreadable: "+herr.Error(), nil)
				continue
			}
			srcHash = h
		}

		// Re-check destination immediately before move so we never overwrite,
		// permitting same-file case-only renames through safefs's two-hop helper.
		if _, statErr := os.Lstat(dstAbs); statErr == nil && !caseOnly {
			conflicts++
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "skipped_conflict", "skipped_conflict", "destination appeared before move", nil)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			failed++
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", err.Error(), nil)
			continue
		}

		// Stage primary file. Cross-volume keeps srcAbs intact until AFTER DB commit!
		usedCopy := op.CrossVolume && !caseOnly
		if !usedCopy {
			err := safefs.LinkOrMoveNoOverwrite(srcAbs, dstAbs)
			if errors.Is(err, os.ErrExist) {
				conflicts++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "skipped_conflict", "skipped_conflict", "destination already exists", nil)
				continue
			}
			if err != nil {
				if caseOnly {
					failed++
					_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", err.Error(), nil)
					continue
				}
				usedCopy = true
			}
		}
		if usedCopy {
			h, err := safefs.StageCopyNoOverwrite(ctx, srcAbs, dstAbs, srcHash)
			if errors.Is(err, os.ErrExist) {
				conflicts++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "skipped_conflict", "skipped_conflict", "destination already exists", nil)
				continue
			}
			if err != nil {
				failed++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", err.Error(), nil)
				continue
			}
			srcHash = h
		}
		stage := "moved"
		if usedCopy {
			stage = "copied"
		}
		_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "running", stage, "", nil)

		// Stage/move companion sidecars (NFO, cover, subtitles) without overwriting,
		// recording each one that actually moved so Undo only reverses those.
		type stagedComp struct {
			move     storage.CompanionMove
			srcAbs   string
			dstAbs   string
			usedCopy bool
			hash     string
		}
		var movedComps []storage.CompanionMove
		var stagedComps []stagedComp
		for _, comp := range op.Companions {
			cSrc := filepath.Clean(filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel)))
			cDst := filepath.Clean(filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel)))
			if _, statErr := os.Lstat(cSrc); statErr != nil {
				continue
			}
			compCaseOnly := isCaseOnlyRename(cSrc, cDst) && sameFileOnDisk(cSrc, cDst)
			if _, statErr := os.Lstat(cDst); statErr == nil && !compCaseOnly {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cDst), 0o755)
			if usedCopy && !compCaseOnly {
				ch, cerr := safefs.StageCopyNoOverwrite(ctx, cSrc, cDst, "")
				if cerr == nil {
					movedComps = append(movedComps, comp)
					stagedComps = append(stagedComps, stagedComp{comp, cSrc, cDst, true, ch})
				}
			} else {
				if cerr := safefs.LinkOrMoveNoOverwrite(cSrc, cDst); cerr == nil {
					movedComps = append(movedComps, comp)
					stagedComps = append(stagedComps, stagedComp{comp, cSrc, cDst, false, ""})
				}
			}
		}
		_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "running", stage, "", movedComps)

		// Commit DB (with bumped path_rev + sync_seq) BEFORE removing cross-volume source!
		if err := commitFileMove(ctx, store, op.FileID, op.DstRoot, op.DstRel); err != nil {
			failed++
			rolledBack := false
			if usedCopy {
				if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && strings.EqualFold(curDst, srcHash) {
					_ = os.Remove(dstAbs)
					for _, sc := range stagedComps {
						_ = os.Remove(sc.dstAbs)
					}
					pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
					rolledBack = true
				}
			} else {
				if rerr := safefs.LinkOrMoveNoOverwrite(dstAbs, srcAbs); rerr == nil {
					for i := len(stagedComps) - 1; i >= 0; i-- {
						_ = safefs.LinkOrMoveNoOverwrite(stagedComps[i].dstAbs, stagedComps[i].srcAbs)
					}
					pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
					rolledBack = true
				}
			}
			if rolledBack {
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "db commit failed (rolled back): "+err.Error(), nil)
			} else {
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", stage, "db commit failed: "+err.Error(), movedComps)
			}
			continue
		}
		_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "done", "db_committed", "", movedComps)

		// Cleanup source ONLY AFTER DB commit succeeds and destination is verified.
		if usedCopy {
			if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && strings.EqualFold(curDst, srcHash) {
				_ = os.Remove(srcAbs)
			}
			for _, sc := range stagedComps {
				if !sc.usedCopy {
					continue
				}
				if curC, herr := probe.HashFile(ctx, sc.dstAbs); herr == nil && strings.EqualFold(curC, sc.hash) {
					_ = os.Remove(sc.srcAbs)
				}
			}
		}
		_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "done", "done", "", movedComps)
		pruneEmptyParentDirs(filepath.Dir(srcAbs), op.SrcRoot)
		moved++
	}

	status := "committed"
	if failed > 0 && moved > 0 {
		status = "partial_failure"
	} else if failed > 0 && moved == 0 {
		status = "failed"
	}
	batch.Status = status
	batch.MovedCount = moved
	batch.ConflictCount = conflicts
	batch.FailedCount = failed
	if err := store.UpdateOrganizeBatchCounts(ctx, batch.BatchID, status, moved, conflicts, failed); err != nil {
		return batch, err
	}
	return batch, nil
}

// UndoBatch reverses every completed or partially moved operation in batchID,
// restoring media files, actually-moved companion sidecars, and media.db
// locations (bumping path_rev + sync_seq) without ever overwriting newly
// created files.
func UndoBatch(ctx context.Context, store *storage.Store, batchID string) error {
	ops, err := store.ListOrganizeOps(ctx, batchID)
	if err != nil {
		return err
	}
	restored := 0
	undoFailed := 0
	var firstErr error
	recordErr := func(err error) {
		undoFailed++
		if firstErr == nil {
			firstErr = err
		}
	}
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op.Status == "undone" || op.Status == "skipped_conflict" || op.Status == "pending" {
			continue
		}
		actionable := op.Status == "done" || op.Stage == "copied" || op.Stage == "moved" || op.Stage == "db_committed"
		if !actionable {
			continue
		}
		dstAbs := filepath.Clean(filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel)))
		srcAbs := filepath.Clean(filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel)))
		comps := op.CompanionsMoved
		if len(comps) == 0 && op.Status == "done" && (op.Stage == "" || op.Stage == "done") {
			comps = op.Companions
		}

		if op.Stage == "copied" {
			if _, serr := os.Stat(srcAbs); serr == nil {
				if op.ContentHash == "" {
					_ = os.Remove(dstAbs)
				} else if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && strings.EqualFold(curDst, op.ContentHash) {
					_ = os.Remove(dstAbs)
				}
				for _, comp := range comps {
					_ = os.Remove(filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel)))
				}
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "undone", "undone", "", nil)
				pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
				restored++
				continue
			}
		}

		// Verify destination content hasn't been replaced by an unrelated file.
		if op.ContentHash != "" {
			if curDst, herr := probe.HashFile(ctx, dstAbs); herr != nil {
				recordErr(fmt.Errorf("organize: cannot undo %s: destination missing or unreadable: %w", op.DstRel, herr))
				continue
			} else if !strings.EqualFold(curDst, op.ContentHash) {
				recordErr(fmt.Errorf("organize: cannot undo %s: destination content changed since move", op.DstRel))
				continue
			}
		}

		caseOnly := isCaseOnlyRename(dstAbs, srcAbs) && sameFileOnDisk(dstAbs, srcAbs)
		if _, statErr := os.Lstat(srcAbs); statErr == nil && !caseOnly {
			if op.Stage == "db_committed" && op.ContentHash != "" {
				if curSrc, herr := probe.HashFile(ctx, srcAbs); herr == nil && strings.EqualFold(curSrc, op.ContentHash) {
					if err := commitFileMove(ctx, store, op.FileID, op.SrcRoot, op.SrcRel); err != nil {
						recordErr(err)
						continue
					}
					_ = os.Remove(dstAbs)
					_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "undone", "undone", "", nil)
					pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
					restored++
					continue
				}
			}
			recordErr(fmt.Errorf("organize: cannot undo %s because original path is now occupied", op.SrcRel))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(srcAbs), 0o755); err != nil {
			recordErr(err)
			continue
		}
		usedCopy := op.CrossVolume && !caseOnly
		if !usedCopy {
			if err := safefs.LinkOrMoveNoOverwrite(dstAbs, srcAbs); err != nil {
				if errors.Is(err, os.ErrExist) {
					recordErr(fmt.Errorf("organize: cannot undo %s: original path occupied", op.SrcRel))
					continue
				}
				if caseOnly {
					recordErr(err)
					continue
				}
				usedCopy = true
			}
		}
		var verifiedHash string
		if usedCopy {
			h, err := safefs.StageCopyNoOverwrite(ctx, dstAbs, srcAbs, op.ContentHash)
			if err != nil {
				recordErr(err)
				continue
			}
			verifiedHash = h
		}
		var compCopies []string
		for _, comp := range comps {
			cDst := filepath.Clean(filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel)))
			cSrc := filepath.Clean(filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel)))
			if _, statErr := os.Lstat(cDst); statErr != nil {
				continue
			}
			compCaseOnly := isCaseOnlyRename(cDst, cSrc) && sameFileOnDisk(cDst, cSrc)
			if _, statErr := os.Lstat(cSrc); statErr == nil && !compCaseOnly {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cSrc), 0o755)
			if usedCopy && !compCaseOnly {
				if _, cerr := safefs.StageCopyNoOverwrite(ctx, cDst, cSrc, ""); cerr == nil {
					compCopies = append(compCopies, cDst)
				}
			} else {
				_ = safefs.LinkOrMoveNoOverwrite(cDst, cSrc)
			}
		}
		if op.Stage == "done" || op.Stage == "db_committed" || op.Stage == "" {
			if err := commitFileMove(ctx, store, op.FileID, op.SrcRoot, op.SrcRel); err != nil {
				recordErr(err)
				continue
			}
		}
		if usedCopy {
			if curSrc, herr := probe.HashFile(ctx, srcAbs); herr == nil && strings.EqualFold(curSrc, verifiedHash) {
				_ = os.Remove(dstAbs)
			}
			for _, cDst := range compCopies {
				_ = os.Remove(cDst)
			}
		}
		_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "undone", "undone", "", nil)
		pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
		restored++
	}
	batchStatus := "undone"
	if undoFailed > 0 {
		batchStatus = "undo_partial"
	}
	if err := store.UpdateOrganizeBatchCounts(ctx, batchID, batchStatus, restored, 0, undoFailed); err != nil {
		return err
	}
	return firstErr
}

// RecoverInterrupted reconciles any organize_ops left in an intermediate journal
// stage ("copied", "moved", "db_committed") after a crash or power loss.
func RecoverInterrupted(ctx context.Context, store *storage.Store) int {
	ops, err := store.ListIncompleteOrganizeOps(ctx)
	if err != nil {
		return 0
	}
	recovered := 0
	for _, op := range ops {
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))
		switch op.Stage {
		case "db_committed":
			if _, serr := os.Stat(srcAbs); serr == nil {
				if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && (op.ContentHash == "" || strings.EqualFold(curDst, op.ContentHash)) {
					_ = os.Remove(srcAbs)
				}
			}
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "done", "done", "", op.CompanionsMoved)
			recovered++
		case "copied":
			if _, serr := os.Stat(srcAbs); serr == nil {
				_ = os.Remove(dstAbs)
				for _, c := range op.CompanionsMoved {
					_ = os.Remove(filepath.Join(op.DstRoot, filepath.FromSlash(c.DstRel)))
				}
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "rolled back after interruption", nil)
				recovered++
			}
		case "moved":
			if _, serr := os.Lstat(srcAbs); errors.Is(serr, os.ErrNotExist) {
				if err := safefs.LinkOrMoveNoOverwrite(dstAbs, srcAbs); err == nil {
					for i := len(op.CompanionsMoved) - 1; i >= 0; i-- {
						c := op.CompanionsMoved[i]
						_ = safefs.LinkOrMoveNoOverwrite(filepath.Join(op.DstRoot, filepath.FromSlash(c.DstRel)), filepath.Join(op.SrcRoot, filepath.FromSlash(c.SrcRel)))
					}
					_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "rolled back after interruption", nil)
					recovered++
				}
			}
		}
	}
	return recovered
}

func findCompanionMoves(root, srcRel, dstRel string, claimedSrc map[string]bool, dirCache map[string][]os.DirEntry) []storage.CompanionMove {
	srcDir := filepath.Dir(filepath.FromSlash(srcRel))
	dstDir := filepath.Dir(filepath.FromSlash(dstRel))
	srcStem := strings.TrimSuffix(filepath.Base(srcRel), filepath.Ext(srcRel))
	dstStem := strings.TrimSuffix(filepath.Base(dstRel), filepath.Ext(dstRel))
	srcDirAbs := filepath.Clean(filepath.Join(root, srcDir))

	entries, ok := dirCache[srcDirAbs]
	if !ok {
		entries, _ = os.ReadDir(srcDirAbs)
		dirCache[srcDirAbs] = entries
	}

	otherVideoStems := map[string]bool{}
	lowSrcStem := strings.ToLower(srcStem)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if isVideoExt(filepath.Ext(e.Name())) {
			st := strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
			if st != lowSrcStem {
				otherVideoStems[st] = true
			}
		}
	}

	var out []storage.CompanionMove
	addIfExists := func(srcName, dstName, kind string) {
		relSrc := filepath.ToSlash(filepath.Join(srcDir, srcName))
		relDst := filepath.ToSlash(filepath.Join(dstDir, dstName))
		if relSrc == relDst {
			return
		}
		claimKey := strings.ToLower(filepath.Clean(filepath.Join(root, filepath.FromSlash(relSrc))))
		if claimedSrc != nil && claimedSrc[claimKey] {
			return
		}
		if st, err := os.Lstat(filepath.Join(root, filepath.FromSlash(relSrc))); err == nil && !st.IsDir() {
			out = append(out, storage.CompanionMove{SrcRel: relSrc, DstRel: relDst, Kind: kind})
			if claimedSrc != nil {
				claimedSrc[claimKey] = true
			}
		}
	}

	addIfExists(srcStem+".nfo", dstStem+".nfo", "nfo")

	// Match exact and language-tagged subtitles (e.g. -1.srt, -1.zh.srt) while
	// refusing to steal a sidecar whose stem belongs to a sibling video file.
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !isSubtitleExt(ext) {
			continue
		}
		if len(name) <= len(srcStem) || name[len(srcStem)] != '.' || !strings.EqualFold(name[:len(srcStem)], srcStem) {
			continue
		}
		entryStem := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if entryStem != lowSrcStem && otherVideoStems[entryStem] {
			continue
		}
		suffix := name[len(srcStem):]
		addIfExists(name, dstStem+suffix, "subtitle")
	}

	for _, coverExt := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		addIfExists(srcStem+"-poster"+coverExt, dstStem+"-poster"+coverExt, "cover")
		addIfExists("poster"+coverExt, "poster"+coverExt, "cover")
	}
	return out
}

func isSubtitleExt(ext string) bool {
	switch ext {
	case ".srt", ".ass", ".ssa", ".vtt":
		return true
	default:
		return false
	}
}

func isVideoExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".mkv", ".mov", ".avi", ".wmv", ".webm", ".m4v", ".ts", ".m2ts",
		".flv", ".rmvb", ".vob", ".mpg", ".mpeg", ".3gp", ".iso":
		return true
	default:
		return false
	}
}

func pruneEmptyParentDirs(dir, stopRoot string) {
	stop := filepath.Clean(stopRoot)
	cur := filepath.Clean(dir)
	for cur != stop && strings.HasPrefix(strings.ToLower(cur), strings.ToLower(stop)+string(filepath.Separator)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		if err := os.Remove(cur); err != nil {
			break
		}
		cur = filepath.Dir(cur)
	}
}

func sameVolume(a, b string) bool {
	va := strings.ToUpper(filepath.VolumeName(filepath.Clean(a)))
	vb := strings.ToUpper(filepath.VolumeName(filepath.Clean(b)))
	return va == vb
}

// detectPart returns the canonical lowercase part tag (e.g. "cd1", "cd2") using
// a persisted positive partNum first, falling back to identity.ParseCode on the
// filename stem (supporting -1, _1, __2, -_3, -01, -1_C, cd1, part2, etc.).
func detectPart(relPath string, partNum int) string {
	if partNum > 0 {
		return identity.FormatPartTag(partNum)
	}
	base := filepath.Base(relPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if parsed := identity.ParseCode(stem); parsed.Part > 0 {
		return identity.FormatPartTag(parsed.Part)
	}
	return ""
}

func resolutionLabel(height int) string {
	switch {
	case height >= 2160:
		return "4K"
	case height >= 1080:
		return "1080p"
	case height >= 720:
		return "720p"
	default:
		return ""
	}
}

func fallback(v, def string) string {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return def
}

func sanitizeMinimal(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(reMultiSpace.ReplaceAllString(b.String(), " "))
}

func sanitizeSegment(s string, maxRunes int) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(reMultiSpace.ReplaceAllString(b.String(), " "))
	out = strings.TrimRight(out, ". ")
	out = trimRunes(out, maxRunes)
	out = strings.TrimRight(out, ". ")
	if winReservedName[strings.ToUpper(out)] {
		out = "_" + out
	}
	return out
}

func sanitizeFilename(name string, maxRunes int) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	base = sanitizeSegment(base, maxRunes-len(ext))
	if base == "" {
		base = "file"
	}
	return base + ext
}

func trimRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= max {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
