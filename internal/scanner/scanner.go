// Package scanner walks local and mounted NAS library roots incrementally,
// extracting catalog codes, media specs, NFO metadata, and companion posters
// without moving or renaming any files.
package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/nfo"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// ScanReport summarizes the outcome of scanning one or more libraries.
type ScanReport struct {
	ScannedFiles     int `json:"scannedFiles"`
	AddedWorks       int `json:"addedWorks"`
	UpdatedWorks     int `json:"updatedWorks"`
	RelinkedFiles    int `json:"relinkedFiles"`
	OfflineRoots     int `json:"offlineRoots"`
	UnavailableFiles int `json:"unavailableFiles"`
	ReviewPending    int `json:"reviewPending"`
}

// Add merges another ScanReport into r.
func (r *ScanReport) Add(other ScanReport) {
	r.ScannedFiles += other.ScannedFiles
	r.AddedWorks += other.AddedWorks
	r.UpdatedWorks += other.UpdatedWorks
	r.RelinkedFiles += other.RelinkedFiles
	r.OfflineRoots += other.OfflineRoots
	r.UnavailableFiles += other.UnavailableFiles
	r.ReviewPending += other.ReviewPending
}

// ScanLibrary incrementally scans every root directory of lib, committing
// metadata to media.db first and then updating catalog.db availability.
// Inputs: ctx, store, and lib.
// Returns: ScanReport or an error if ctx is cancelled or DB writes fail.
// Side effects: caches companion covers in store.AssetsDir(), updates media.db
// and catalog.db; never modifies, moves, or deletes source media files.
func ScanLibrary(ctx context.Context, store *storage.Store, lib storage.Library) (ScanReport, error) {
	var report ScanReport
	for _, root := range lib.Roots {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		cleanRoot := filepath.Clean(root)
		st, err := os.Stat(cleanRoot)
		if err != nil || !st.IsDir() {
			// Offline external drive or unmounted NAS: retain all works as offline.
			if err := store.SetLibraryRootAvailable(ctx, lib.LibraryID, cleanRoot, false); err != nil {
				return report, err
			}
			report.OfflineRoots++
			continue
		}

		// Bring root online without clearing previously known files yet.
		existingFiles, err := store.ListLibraryRootFiles(ctx, lib.LibraryID, cleanRoot)
		if err != nil {
			return report, err
		}
		existingByRel := make(map[string]identity.MediaFile, len(existingFiles))
		for _, ef := range existingFiles {
			existingByRel[ef.RelPath] = ef
		}

		seenRel := map[string]bool{}
		relinkedIDs := map[identity.FileID]bool{}

		walkErr := filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if shouldSkipDir(name) && path != cleanRoot {
					return filepath.SkipDir
				}
				return nil
			}
			if !isVideoFile(name) || shouldSkipFile(name) {
				return nil
			}

			rel, err := filepath.Rel(cleanRoot, path)
			if err != nil {
				return nil
			}
			relSlash := filepath.ToSlash(filepath.Clean(rel))
			seenRel[relSlash] = true
			report.ScannedFiles++

			fi, err := d.Info()
			if err != nil {
				return nil
			}
			nfoPath := nfo.FindCompanionNFO(path, cleanRoot)
			nfoNewer := false
			if nfoPath != "" {
				if nfi, err := os.Stat(nfoPath); err == nil {
					if ef, ok := existingByRel[relSlash]; ok && nfi.ModTime().UTC().After(ef.UpdatedAt) {
						nfoNewer = true
					}
				}
			}

			// Incremental fast-path: unchanged size/mtime and already available.
			if ef, ok := existingByRel[relSlash]; ok && ef.SizeBytes == fi.Size() && ef.MtimeNs == fi.ModTime().UnixNano() && !nfoNewer {
				if !ef.Available {
					if err := store.SetMediaFileAvailable(ctx, ef.FileID, true); err != nil {
						return err
					}
				}
				return nil
			}

			// Full probe + SHA-256 content hash.
			pinfo, err := probe.Analyze(ctx, path, true)
			if err != nil {
				return err
			}

			// Parse optional companion NFO and cache companion cover.
			var nfoMeta nfo.Metadata
			hasNFO := false
			if nfoPath != "" {
				if parsedNFO, err := nfo.ReadFile(nfoPath); err == nil {
					nfoMeta = parsedNFO
					hasNFO = true
				}
			}
			coverAsset := ""
			if coverPath := nfo.FindCompanionCover(path, cleanRoot); coverPath != "" {
				if cached, err := cacheAsset(coverPath, store.AssetsDir()); err == nil {
					coverAsset = cached
				}
			}

			// Check for moved/renamed file relinking by content hash before creating a new Work.
			if _, existsAtPath := existingByRel[relSlash]; !existsAtPath && pinfo.ContentHash != "" {
				if cand, found, err := store.FindRelinkCandidate(ctx, lib.LibraryID, pinfo.ContentHash, pinfo.SizeBytes); err == nil && found {
					oldFull := filepath.Join(cand.RootPath, filepath.FromSlash(cand.RelPath))
					if _, statErr := os.Stat(oldFull); os.IsNotExist(statErr) {
						cand.RootPath = cleanRoot
						cand.RelPath = relSlash
						cand.MtimeNs = pinfo.MtimeNs
						cand.Available = true
						if _, err := store.AddMediaFile(ctx, cand); err != nil {
							return err
						}
						relinkedIDs[cand.FileID] = true
						report.RelinkedFiles++
						if err := store.SyncLocalCatalogAvailability(ctx, cand.MediaID, lib.LibraryID); err != nil {
							return err
						}
						return nil
					}
				}
			}

			// Resolve catalog code & review state.
			fileParsed := identity.ParseCode(name)
			ns, code, part := fileParsed.Namespace, fileParsed.Code, fileParsed.Part
			reviewState := ""
			if hasNFO {
				if len(nfoMeta.ConflictingCodes) > 0 {
					reviewState = "pending"
				} else if nfoMeta.Code != "" {
					if fileParsed.Matched && (fileParsed.Namespace != nfoMeta.Namespace || fileParsed.Code != nfoMeta.Code) {
						reviewState = "pending"
					}
					ns, code = nfoMeta.Namespace, nfoMeta.Code
				}
			}
			if reviewState == "pending" {
				report.ReviewPending++
			}

			var mid identity.MediaID
			if ef, ok := existingByRel[relSlash]; ok {
				mid = ef.MediaID
			} else if ns != "" && ns != identity.NamespaceLocal && code != "" {
				mid, err = identity.MediaIDForCode(ns, code)
				if err != nil {
					return err
				}
			} else {
				ns = identity.NamespaceLocal
				mid = identity.NewLocalMediaID()
			}

			_, existedBefore := store.GetWork(ctx, mid)
			title := strings.TrimSuffix(name, filepath.Ext(name))
			var performers []string
			var tags []string
			if hasNFO {
				if nfoMeta.Title != "" {
					title = nfoMeta.Title
				}
				for _, perf := range nfoMeta.Performers {
					performers = append(performers, perf.Name)
				}
				tags = nfoMeta.Tags
			}

			w, err := store.UpsertWork(ctx, storage.WorkMetadataUpdate{
				MediaID:         mid,
				Namespace:       ns,
				Code:            code,
				RawCodes:        []string{name},
				Title:           title,
				TranslatedTitle: nfoMeta.OriginalTitle,
				StudioName:      nfoMeta.Studio,
				PublisherID:     nfoMeta.Publisher,
				SeriesName:      nfoMeta.Series,
				ReleaseDate:     nfoMeta.ReleaseDate,
				Synopsis:        nfoMeta.Synopsis,
				CoverAsset:      coverAsset,
				Performers:      performers,
				Tags:            tags,
				ReviewState:     reviewState,
				Source:          storage.SourceImport,
			})
			if err != nil {
				return err
			}
			if existedBefore != nil {
				report.AddedWorks++
			} else {
				report.UpdatedWorks++
			}

			// Select or create distinct Edition based on timeline compatibility.
			var edID identity.EditionID
			if ef, ok := existingByRel[relSlash]; ok {
				edID = ef.EditionID
			} else {
				edID, err = selectOrCreateEdition(ctx, store, mid, pinfo.DurationMs, part)
				if err != nil {
					return err
				}
			}

			fileID := identity.FileID("")
			if ef, ok := existingByRel[relSlash]; ok {
				fileID = ef.FileID
			}
			if _, err := store.AddMediaFile(ctx, identity.MediaFile{
				FileID:      fileID,
				MediaID:     mid,
				EditionID:   edID,
				LibraryID:   lib.LibraryID,
				RootPath:    cleanRoot,
				RelPath:     relSlash,
				ContentHash: pinfo.ContentHash,
				SizeBytes:   pinfo.SizeBytes,
				MtimeNs:     pinfo.MtimeNs,
				DurationMs:  pinfo.DurationMs,
				VideoCodec:  pinfo.VideoCodec,
				AudioCodec:  pinfo.AudioCodec,
				Container:   pinfo.Container,
				Width:       pinfo.Width,
				Height:      pinfo.Height,
				Available:   true,
			}); err != nil {
				return err
			}

			if _, err := store.UpsertLocalCatalogEntry(ctx, mid, lib.LibraryID, w.Namespace, w.Code, storage.AvailabilityAvailable, w.MetadataRevision); err != nil {
				return err
			}
			return nil
		})
		if walkErr != nil {
			return report, walkErr
		}

		// Mark missing files under this online root unavailable without deleting works.
		for rel, ef := range existingByRel {
			if seenRel[rel] || relinkedIDs[ef.FileID] || !ef.Available {
				continue
			}
			if err := store.SetMediaFileAvailable(ctx, ef.FileID, false); err != nil {
				return report, err
			}
			report.UnavailableFiles++
		}
	}
	return report, nil
}

func selectOrCreateEdition(ctx context.Context, store *storage.Store, mid identity.MediaID, durationMs int64, part int) (identity.EditionID, error) {
	existing, err := store.ListEditions(ctx, mid)
	if err != nil {
		return "", err
	}
	cutKind := identity.CutStandard
	partCount := 1
	if part > 0 {
		cutKind = identity.CutSegmented
		partCount = part
	}
	probeEd := identity.Edition{
		MediaID:    mid,
		CutKind:    cutKind,
		DurationMs: durationMs,
		PartCount:  partCount,
	}
	for _, ed := range existing {
		if durationMs == 0 && ed.DurationMs == 0 && ed.CutKind == cutKind {
			return ed.EditionID, nil
		}
		if identity.SameTimeline(ed, probeEd) {
			return ed.EditionID, nil
		}
	}
	label := "Original"
	if len(existing) > 0 {
		label = fmt.Sprintf("Edition %d", len(existing)+1)
		if durationMs > 0 {
			label = fmt.Sprintf("Edition %d (%ds)", len(existing)+1, durationMs/1000)
		}
	}
	ed, err := store.AddEdition(ctx, identity.Edition{
		MediaID:    mid,
		Label:      label,
		CutKind:    cutKind,
		DurationMs: durationMs,
		PartCount:  partCount,
	})
	if err != nil {
		return "", err
	}
	return ed.EditionID, nil
}

func cacheAsset(srcPath, assetsDir string) (string, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" {
		ext = ".img"
	}
	name := hex.EncodeToString(sum[:16]) + ext
	dest := filepath.Join(assetsDir, name)
	if _, err := os.Stat(dest); err == nil {
		return name, nil
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return name, nil
}

func isVideoFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mkv", ".mov", ".avi", ".wmv", ".webm", ".m4v", ".ts", ".m2ts":
		return true
	default:
		return false
	}
}

func shouldSkipDir(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") {
		return true
	}
	switch strings.ToUpper(name) {
	case "$RECYCLE.BIN", "SYSTEM VOLUME INFORMATION":
		return true
	default:
		return false
	}
}

func shouldSkipFile(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	low := strings.ToLower(name)
	return strings.HasSuffix(low, ".tmp") || strings.HasSuffix(low, ".part") || strings.HasSuffix(low, ".crdownload")
}
