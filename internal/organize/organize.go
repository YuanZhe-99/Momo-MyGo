// Package organize implements Momo MyGo's safe path template renderer, Dry Run
// planner, journaled file mover (with cross-volume copy-verify-commit), and
// one-click batch Undo.
package organize

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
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

			item.Companions = findCompanionMoves(cleanRoot, srcRelNorm, dstRel)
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
		Status:        "planned",
		ConflictCount: plan.ConflictCount,
	}, ops)
	if err != nil {
		return storage.OrganizeBatch{}, err
	}

	moved := 0
	conflicts := plan.ConflictCount
	for _, op := range ops {
		if op.Status == "skipped_conflict" {
			continue
		}
		if err := ctx.Err(); err != nil {
			_ = store.UpdateOrganizeBatchStatus(ctx, batch.BatchID, "failed", moved, conflicts)
			return batch, err
		}
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))

		// Re-check destination immediately before move so we never overwrite.
		if _, statErr := os.Lstat(dstAbs); statErr == nil {
			conflicts++
			_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "skipped_conflict", "destination appeared before move")
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "failed", err.Error())
			continue
		}

		if err := moveFileSafe(ctx, srcAbs, dstAbs, op.CrossVolume, op.ContentHash); err != nil {
			_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "failed", err.Error())
			continue
		}

		// Move companion sidecars (NFO, cover, subtitles) without overwriting.
		for _, comp := range op.Companions {
			cSrc := filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel))
			cDst := filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel))
			if _, statErr := os.Lstat(cDst); statErr == nil {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cDst), 0o755)
			_ = moveFileSafe(ctx, cSrc, cDst, op.CrossVolume, "")
		}

		if err := store.UpdateMediaFileLocation(ctx, op.FileID, op.DstRoot, op.DstRel); err != nil {
			_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "failed", err.Error())
			continue
		}
		_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "done", "")
		pruneEmptyParentDirs(filepath.Dir(srcAbs), op.SrcRoot)
		moved++
	}

	batch.Status = "committed"
	batch.MovedCount = moved
	batch.ConflictCount = conflicts
	if err := store.UpdateOrganizeBatchStatus(ctx, batch.BatchID, "committed", moved, conflicts); err != nil {
		return batch, err
	}
	return batch, nil
}

// UndoBatch reverses every completed operation in batchID, restoring media
// files, companion sidecars, and media.db locations without ever overwriting
// newly created files.
func UndoBatch(ctx context.Context, store *storage.Store, batchID string) error {
	ops, err := store.ListOrganizeOps(ctx, batchID)
	if err != nil {
		return err
	}
	restored := 0
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op.Status != "done" {
			continue
		}
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		if _, statErr := os.Lstat(srcAbs); statErr == nil {
			return fmt.Errorf("organize: cannot undo %s because original path is now occupied", op.SrcRel)
		}
		if err := os.MkdirAll(filepath.Dir(srcAbs), 0o755); err != nil {
			return err
		}
		if err := moveFileSafe(ctx, dstAbs, srcAbs, op.CrossVolume, op.ContentHash); err != nil {
			return err
		}
		for _, comp := range op.Companions {
			cDst := filepath.Join(op.DstRoot, filepath.FromSlash(comp.DstRel))
			cSrc := filepath.Join(op.SrcRoot, filepath.FromSlash(comp.SrcRel))
			if _, statErr := os.Lstat(cDst); statErr != nil {
				continue
			}
			if _, statErr := os.Lstat(cSrc); statErr == nil {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(cSrc), 0o755)
			_ = moveFileSafe(ctx, cDst, cSrc, op.CrossVolume, "")
		}
		if err := store.UpdateMediaFileLocation(ctx, op.FileID, op.SrcRoot, op.SrcRel); err != nil {
			return err
		}
		_ = store.UpdateOrganizeOpStatus(ctx, op.OpID, "undone", "")
		pruneEmptyParentDirs(filepath.Dir(dstAbs), op.DstRoot)
		restored++
	}
	return store.UpdateOrganizeBatchStatus(ctx, batchID, "undone", restored, 0)
}

func moveFileSafe(ctx context.Context, srcAbs, dstAbs string, crossVolume bool, expectedHash string) error {
	if !crossVolume {
		if err := os.Rename(srcAbs, dstAbs); err == nil {
			return nil
		}
		// Fall through to cross-volume copy-verify-commit if rename failed across mount points.
	}
	srcHash := expectedHash
	if srcHash == "" {
		h, err := probe.HashFile(ctx, srcAbs)
		if err != nil {
			return err
		}
		srcHash = h
	}
	partPath := dstAbs + ".momo-part"
	in, err := os.Open(srcAbs)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		_ = in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	syncErr := out.Sync()
	closeOutErr := out.Close()
	_ = in.Close()
	if copyErr != nil || syncErr != nil || closeOutErr != nil {
		_ = os.Remove(partPath)
		return errors.Join(copyErr, syncErr, closeOutErr)
	}
	dstHash, err := probe.HashFile(ctx, partPath)
	if err != nil || dstHash != srcHash {
		_ = os.Remove(partPath)
		return fmt.Errorf("organize: hash verification mismatch after cross-volume copy")
	}
	if _, statErr := os.Lstat(dstAbs); statErr == nil {
		_ = os.Remove(partPath)
		return os.ErrExist
	}
	if err := os.Rename(partPath, dstAbs); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	return os.Remove(srcAbs)
}

func findCompanionMoves(root, srcRel, dstRel string) []storage.CompanionMove {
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
		if st, err := os.Lstat(filepath.Join(root, filepath.FromSlash(relSrc))); err == nil && !st.IsDir() {
			out = append(out, storage.CompanionMove{SrcRel: relSrc, DstRel: relDst, Kind: kind})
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
