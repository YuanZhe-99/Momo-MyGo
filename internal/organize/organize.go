// Package organize implements Momo MyGo's safe path template renderer, Dry Run
// planner, journaled file mover (with cross-volume copy-verify-commit), and
// one-click batch Undo.
package organize

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// DefaultTemplate is the default organization path template matching design/Organize.html.
const DefaultTemplate = "{Year}/{Studio}/{Code} - {Title}/{Code}.{Ext}"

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
	rePartSuffix    = regexp.MustCompile(`(?i)[-_ .](cd|pt|part|disc)(\d+)$`)
	reMultiSpace    = regexp.MustCompile(`\s+`)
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
	code := fallback(f.Code, "LOCAL")
	title := fallback(f.Title, code)
	edition := strings.TrimSpace(f.Edition)
	res := strings.TrimSpace(f.Resolution)
	part := strings.TrimSpace(f.Part)
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(f.Ext)), ".")
	if ext == "" {
		ext = "mp4"
	}

	repl := strings.NewReplacer(
		"{Year}", sanitizeSegment(year, 16),
		"{Studio}", sanitizeSegment(studio, 64),
		"{Series}", sanitizeSegment(series, 64),
		"{Performer}", sanitizeSegment(performer, 64),
		"{Namespace}", sanitizeSegment(ns, 24),
		"{Code}", sanitizeSegment(code, 48),
		"{Title}", sanitizeSegment(title, 80),
		"{Edition}", sanitizeSegment(edition, 32),
		"{Resolution}", sanitizeSegment(res, 16),
		"{Part}", sanitizeSegment(part, 16),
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
				seg = base + "-" + sanitizeSegment(part, 16) + e
			}
			seg = sanitizeFilename(seg, 140)
		} else {
			seg = sanitizeSegment(seg, 96)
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

// PlanLibrary computes a non-destructive Dry Run plan for lib without modifying
// any files on disk or in the database.
// Inputs: ctx, store, lib, and optional templateOverride (uses lib.PathTemplate when empty).
// Returns: Plan with ready, cross-volume, no-op, and conflict counts.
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
	primaryRoot := filepath.Clean(lib.Roots[0])
	claimedDst := map[string]bool{}
	claimedCompSrc := map[string]bool{}

	for _, root := range lib.Roots {
		cleanRoot := filepath.Clean(root)
		files, err := store.ListLibraryRootFiles(ctx, lib.LibraryID, cleanRoot)
		if err != nil {
			return plan, err
		}
		for _, mf := range files {
			if !mf.Available {
				continue
			}
			w, err := store.GetWork(ctx, mf.MediaID)
			if err != nil {
				continue
			}
			rel, _ := store.GetWorkRelations(ctx, mf.MediaID)
			eds, _ := store.ListEditions(ctx, mf.MediaID)
			edLabel := ""
			for _, ed := range eds {
				if ed.EditionID == mf.EditionID && !strings.EqualFold(ed.Label, "Original") {
					edLabel = ed.Label
					break
				}
			}
			firstPerf := ""
			if len(rel.Performers) > 0 {
				firstPerf = rel.Performers[0].Name
			}
			part := detectPart(mf.RelPath)
			res := resolutionLabel(mf.Height)
			ext := strings.TrimPrefix(filepath.Ext(mf.RelPath), ".")

			dstRel, err := RenderTemplate(tpl, TemplateFields{
				Year:       w.ReleaseDate,
				Studio:     rel.StudioName,
				Series:     rel.SeriesName,
				Performer:  firstPerf,
				Namespace:  w.Namespace,
				Code:       w.Code,
				Title:      w.Title,
				Edition:    edLabel,
				Resolution: res,
				Part:       part,
				Ext:        ext,
			})
			if err != nil {
				continue
			}

			srcRelNorm := filepath.ToSlash(filepath.Clean(mf.RelPath))
			dstRoot := cleanRoot
			if dstRoot == "" {
				dstRoot = primaryRoot
			}
			crossVol := !sameVolume(cleanRoot, dstRoot)

			item := PlanItem{
				OpID:        string(identity.NewFileID()),
				FileID:      mf.FileID,
				MediaID:     mf.MediaID,
				Code:        w.Code,
				SrcRoot:     cleanRoot,
				SrcRel:      srcRelNorm,
				DstRoot:     dstRoot,
				DstRel:      dstRel,
				CrossVolume: crossVol,
				ContentHash: mf.ContentHash,
			}

			dstKey := strings.ToLower(filepath.Clean(filepath.Join(dstRoot, filepath.FromSlash(dstRel))))
			srcAbs := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(srcRelNorm)))
			dstAbs := filepath.Clean(filepath.Join(dstRoot, filepath.FromSlash(dstRel)))

			if strings.EqualFold(srcAbs, dstAbs) {
				item.Status = "noop"
				plan.NoopCount++
				plan.Items = append(plan.Items, item)
				claimedDst[dstKey] = true
				continue
			}

			// Conflict check 1: another planned op already targets dstAbs.
			if claimedDst[dstKey] {
				item.Status = "skipped_conflict"
				item.Reason = fmt.Sprintf("%s already targeted by another file in this batch (add {Edition} or review)", filepath.Base(dstRel))
				plan.ConflictCount++
				plan.Items = append(plan.Items, item)
				continue
			}
			// Conflict check 2: a file already exists at dstAbs on disk (never overwrite).
			if _, statErr := os.Lstat(dstAbs); statErr == nil {
				item.Status = "skipped_conflict"
				item.Reason = fmt.Sprintf("%s already exists at destination (never overwritten by default)", filepath.Base(dstRel))
				plan.ConflictCount++
				plan.Items = append(plan.Items, item)
				continue
			}

			item.Companions = findCompanionMoves(cleanRoot, srcRelNorm, dstRel, claimedCompSrc)
			item.Status = "ready"
			claimedDst[dstKey] = true
			plan.ReadyCount++
			if crossVol {
				plan.CrossVolCount++
			}
			plan.Items = append(plan.Items, item)
		}
	}
	return plan, nil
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
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))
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
		} else if op.CrossVolume {
			h, herr := probe.HashFile(ctx, srcAbs)
			if herr != nil {
				failed++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "source unreadable: "+herr.Error(), nil)
				continue
			}
			srcHash = h
		}

		// Re-check destination immediately before move so we never overwrite.
		if _, statErr := os.Lstat(dstAbs); statErr == nil {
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
		usedCopy := op.CrossVolume
		if !usedCopy {
			err := safefs.LinkOrMoveNoOverwrite(srcAbs, dstAbs)
			if errors.Is(err, os.ErrExist) {
				conflicts++
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "skipped_conflict", "skipped_conflict", "destination already exists", nil)
				continue
			}
			if err != nil {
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
			cSrc := filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel))
			cDst := filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel))
			if _, statErr := os.Lstat(cSrc); statErr != nil {
				continue
			}
			if _, statErr := os.Lstat(cDst); statErr == nil {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cDst), 0o755)
			if usedCopy {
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

		// Commit DB BEFORE removing cross-volume source!
		if err := store.UpdateMediaFileLocation(ctx, op.FileID, op.DstRoot, op.DstRel); err != nil {
			failed++
			rolledBack := false
			if usedCopy {
				// Source is still intact on disk: remove verified staged copies.
				if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && strings.EqualFold(curDst, srcHash) {
					_ = os.Remove(dstAbs)
					for _, sc := range stagedComps {
						_ = os.Remove(sc.dstAbs)
					}
					pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
					rolledBack = true
				}
			} else {
				// Attempt immediate rollback of same-volume move.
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
				// Keep stage="moved"/"copied" and movedComps so UndoBatch/RecoverInterrupted can recover it!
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
// locations without ever overwriting newly created files.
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
		// Include partially moved/copied/db_committed ops even if op.Status == "failed"!
		actionable := op.Status == "done" || op.Stage == "copied" || op.Stage == "moved" || op.Stage == "db_committed"
		if !actionable {
			continue
		}
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		comps := op.CompanionsMoved
		if len(comps) == 0 && op.Status == "done" && (op.Stage == "" || op.Stage == "done") {
			// Legacy v7 fallback for rows created before companions_moved_json existed.
			comps = op.Companions
		}

		if op.Stage == "copied" {
			// Cross-volume stage where source was never removed and DB was not updated.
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

		srcOccupied := false
		if _, statErr := os.Lstat(srcAbs); statErr == nil {
			srcOccupied = true
			if op.Stage == "db_committed" && op.ContentHash != "" {
				if curSrc, herr := probe.HashFile(ctx, srcAbs); herr == nil && strings.EqualFold(curSrc, op.ContentHash) {
					if err := store.UpdateMediaFileLocation(ctx, op.FileID, op.SrcRoot, op.SrcRel); err != nil {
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
		_ = srcOccupied
		if err := os.MkdirAll(filepath.Dir(srcAbs), 0o755); err != nil {
			recordErr(err)
			continue
		}
		usedCopy := op.CrossVolume
		if !usedCopy {
			if err := safefs.LinkOrMoveNoOverwrite(dstAbs, srcAbs); err != nil {
				if errors.Is(err, os.ErrExist) {
					recordErr(fmt.Errorf("organize: cannot undo %s: original path occupied", op.SrcRel))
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
			cDst := filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel))
			cSrc := filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel))
			if _, statErr := os.Lstat(cDst); statErr != nil {
				continue
			}
			if _, statErr := os.Lstat(cSrc); statErr == nil {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cSrc), 0o755)
			if usedCopy {
				if _, cerr := safefs.StageCopyNoOverwrite(ctx, cDst, cSrc, ""); cerr == nil {
					compCopies = append(compCopies, cDst)
				}
			} else {
				_ = safefs.LinkOrMoveNoOverwrite(cDst, cSrc)
			}
		}
		if op.Stage == "done" || op.Stage == "db_committed" || op.Stage == "" {
			if err := store.UpdateMediaFileLocation(ctx, op.FileID, op.SrcRoot, op.SrcRel); err != nil {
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
			// DB already points to dstRel; clean up verified cross-volume source if present.
			if _, serr := os.Stat(srcAbs); serr == nil {
				if curDst, herr := probe.HashFile(ctx, dstAbs); herr == nil && (op.ContentHash == "" || strings.EqualFold(curDst, op.ContentHash)) {
					_ = os.Remove(srcAbs)
				}
			}
			_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "done", "done", "", op.CompanionsMoved)
			recovered++
		case "copied":
			// DB still points to srcRel; discard un-committed copy if source exists.
			if _, serr := os.Stat(srcAbs); serr == nil {
				_ = os.Remove(dstAbs)
				for _, c := range op.CompanionsMoved {
					_ = os.Remove(filepath.Join(op.DstRoot, filepath.FromSlash(c.DstRel)))
				}
				_ = store.UpdateOrganizeOpProgress(ctx, op.OpID, "failed", "failed", "rolled back after interruption", nil)
				recovered++
			}
		case "moved":
			// Same-volume move before DB commit: move back to src if vacant.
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

func findCompanionMoves(root, srcRel, dstRel string, claimedSrc map[string]bool) []storage.CompanionMove {
	srcDir := filepath.Dir(filepath.FromSlash(srcRel))
	dstDir := filepath.Dir(filepath.FromSlash(dstRel))
	srcStem := strings.TrimSuffix(filepath.Base(srcRel), filepath.Ext(srcRel))
	dstStem := strings.TrimSuffix(filepath.Base(dstRel), filepath.Ext(dstRel))

	var out []storage.CompanionMove
	addIfExists := func(srcName, dstName, kind string) {
		relSrc := filepath.ToSlash(filepath.Join(srcDir, srcName))
		relDst := filepath.ToSlash(filepath.Join(dstDir, dstName))
		if strings.EqualFold(relSrc, relDst) {
			return
		}
		claimKey := strings.ToLower(relSrc)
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
	for _, subExt := range []string{".srt", ".ass", ".ssa", ".vtt"} {
		addIfExists(srcStem+subExt, dstStem+subExt, "subtitle")
	}
	for _, coverExt := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		addIfExists(srcStem+"-poster"+coverExt, dstStem+"-poster"+coverExt, "cover")
		addIfExists("poster"+coverExt, "poster"+coverExt, "cover")
	}
	return out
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

func detectPart(relPath string) string {
	base := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
	if m := rePartSuffix.FindStringSubmatch(base); len(m) == 3 {
		return strings.ToLower(m[1]) + m[2]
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

func sanitizeSegment(s string, maxRunes int) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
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
