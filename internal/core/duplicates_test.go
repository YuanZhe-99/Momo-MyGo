package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peersync"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func mustCodeID(t *testing.T, code string) identity.MediaID {
	t.Helper()
	id, err := identity.MediaIDForCode(identity.NamespaceStandard, code)
	if err != nil {
		t.Fatalf("MediaIDForCode(%q): %v", code, err)
	}
	return id
}

func addSynthVideoFile(t *testing.T, st *storage.Store, root, rel string, body []byte, mf identity.MediaFile) (identity.MediaFile, string) {
	t.Helper()
	ctx := context.Background()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, body, 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		t.Fatal(err)
	}
	fh, sz, err := probe.FastHash(ctx, abs)
	if err != nil {
		t.Fatal(err)
	}
	mf.RootPath = root
	mf.RelPath = rel
	if mf.SizeBytes == 0 {
		mf.SizeBytes = sz
	}
	mf.MtimeNs = fi.ModTime().UnixNano()
	mf.Available = true
	got, err := st.AddMediaFile(ctx, mf)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateMediaFileFastHash(ctx, got.FileID, fh); err != nil {
		t.Fatal(err)
	}
	return got, abs
}

func TestScanDuplicatesClassificationAndPresets(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	libDir := t.TempDir()
	lib2Dir := t.TempDir()

	n, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	st := n.Store()

	lib1, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	lib2, err := st.CreateLibrary(ctx, storage.Library{Name: "Archive", Roots: []string{lib2Dir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	// Managed offline cache library must be excluded from scans.
	offlineDir := filepath.Join(dataDir, "cache", "offline")
	if err := os.MkdirAll(offlineDir, 0o755); err != nil {
		t.Fatal(err)
	}
	offlineLib, err := st.CreateLibrary(ctx, storage.Library{Name: "Offline", Roots: []string{offlineDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Quality / subtitle work (MOMO-101): 4K no-sub vs 1080p with external .srt vs 1080p -C.
	mQual := mustCodeID(t, "MOMO-101")
	if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mQual, Namespace: identity.NamespaceStandard, Code: "MOMO-101", Title: "Quality Sample", Source: storage.SourceUser,
	}); err != nil {
		t.Fatal(err)
	}
	edQual, err := st.AddEdition(ctx, identity.Edition{MediaID: mQual, Label: "Original", CutKind: identity.CutStandard})
	if err != nil {
		t.Fatal(err)
	}
	f4k, _ := addSynthVideoFile(t, st, libDir, "MOMO-101/MOMO-101-4k.mp4", []byte("4k-stream-payload-largest-variant-00001"), identity.MediaFile{
		MediaID: mQual, EditionID: edQual.EditionID, LibraryID: lib1.LibraryID,
		Container: "mp4", VideoCodec: "hevc", Width: 3840, Height: 2160, SizeBytes: 4 << 30,
	})
	fExt, _ := addSynthVideoFile(t, st, libDir, "MOMO-101/MOMO-101-sub.mp4", []byte("1080p-ext-sub-payload"), identity.MediaFile{
		MediaID: mQual, EditionID: edQual.EditionID, LibraryID: lib1.LibraryID,
		Container: "mp4", VideoCodec: "h264", Width: 1920, Height: 1080, SizeBytes: 2 << 30,
	})
	if err := os.WriteFile(filepath.Join(libDir, "MOMO-101", "MOMO-101-sub.zh.srt"), []byte("1\n00:00:00,000 --> 00:00:01,000\nhi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fC, _ := addSynthVideoFile(t, st, libDir, "MOMO-101/MOMO-101-C.mp4", []byte("1080p-chinese-sub"), identity.MediaFile{
		MediaID: mQual, EditionID: edQual.EditionID, LibraryID: lib1.LibraryID,
		Container: "mp4", VideoCodec: "h264", Width: 1920, Height: 1080, SizeBytes: 6 << 30,
	})

	// 2. Multi-part work (MOMO-202): #1 has 2 exact copies; #2 is unique and must not be flagged.
	mPart := mustCodeID(t, "MOMO-202")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mPart, Namespace: identity.NamespaceStandard, Code: "MOMO-202", Title: "Multipart Sample", Source: storage.SourceUser,
	})
	edPart, _ := st.AddEdition(ctx, identity.Edition{MediaID: mPart, Label: "Multi-part", CutKind: identity.CutSegmented, PartCount: 2})
	part1Bytes := []byte("identical-part-one-content-xyz")
	fP1a, _ := addSynthVideoFile(t, st, libDir, "MOMO-202-1.mp4", part1Bytes, identity.MediaFile{
		MediaID: mPart, EditionID: edPart.EditionID, LibraryID: lib1.LibraryID, PartNumber: 1,
	})
	fP1b, _ := addSynthVideoFile(t, st, libDir, "dup/MOMO-202-1.mp4", part1Bytes, identity.MediaFile{
		MediaID: mPart, EditionID: edPart.EditionID, LibraryID: lib1.LibraryID, PartNumber: 1,
	})
	fP2, _ := addSynthVideoFile(t, st, libDir, "MOMO-202-2.mp4", []byte("distinct-part-two-content"), identity.MediaFile{
		MediaID: mPart, EditionID: edPart.EditionID, LibraryID: lib1.LibraryID, PartNumber: 2,
	})
	addSynthVideoFile(t, st, offlineDir, "MOMO-202-1.mp4", part1Bytes, identity.MediaFile{
		MediaID: mPart, EditionID: edPart.EditionID, LibraryID: offlineLib.LibraryID, PartNumber: 1,
	})

	// 3. Pure multi-part work (MOMO-203) with only #1 and #2: zero duplicate groups.
	mPurePart := mustCodeID(t, "MOMO-203")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mPurePart, Namespace: identity.NamespaceStandard, Code: "MOMO-203", Title: "Pure Two Part", Source: storage.SourceUser,
	})
	edPure, _ := st.AddEdition(ctx, identity.Edition{MediaID: mPurePart, Label: "Multi-part", CutKind: identity.CutSegmented, PartCount: 2})
	addSynthVideoFile(t, st, libDir, "MOMO-203-1.mp4", []byte("pure-part-a"), identity.MediaFile{
		MediaID: mPurePart, EditionID: edPure.EditionID, LibraryID: lib1.LibraryID, PartNumber: 1,
	})
	addSynthVideoFile(t, st, libDir, "MOMO-203-2.mp4", []byte("pure-part-b-longer"), identity.MediaFile{
		MediaID: mPurePart, EditionID: edPure.EditionID, LibraryID: lib1.LibraryID, PartNumber: 2,
	})

	// 4. Different cuts work (MOMO-303): standard vs Uncensored Leak -> kept by default.
	mCut := mustCodeID(t, "MOMO-303")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mCut, Namespace: identity.NamespaceStandard, Code: "MOMO-303", Title: "Cuts Sample", Source: storage.SourceUser,
	})
	edStd, _ := st.AddEdition(ctx, identity.Edition{MediaID: mCut, Label: "Original", CutKind: identity.CutStandard})
	edUC, _ := st.AddEdition(ctx, identity.Edition{MediaID: mCut, Label: "Uncensored Leak", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, libDir, "MOMO-303.mp4", []byte("standard-cut-bytes"), identity.MediaFile{
		MediaID: mCut, EditionID: edStd.EditionID, LibraryID: lib1.LibraryID,
	})
	addSynthVideoFile(t, st, libDir, "MOMO-303-Uncensored Leak.mp4", []byte("uncensored-leak-cut-bytes"), identity.MediaFile{
		MediaID: mCut, EditionID: edUC.EditionID, LibraryID: lib1.LibraryID,
	})

	// 5. Cross-work byte-identical copy: coded work in lib1 vs uncoded local work in lib2.
	mCoded := mustCodeID(t, "MOMO-404")
	mUncoded := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mCoded, Namespace: identity.NamespaceStandard, Code: "MOMO-404", Title: "Coded Sample", Source: storage.SourceUser,
	})
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mUncoded, Namespace: identity.NamespaceLocal, Title: "Random Name", Source: storage.SourceUser,
	})
	edCoded, _ := st.AddEdition(ctx, identity.Edition{MediaID: mCoded, Label: "Original", CutKind: identity.CutStandard})
	edUncoded, _ := st.AddEdition(ctx, identity.Edition{MediaID: mUncoded, Label: "Original", CutKind: identity.CutStandard})
	crossBytes := []byte("cross-work-identical-bytes-99999")
	fCoded, _ := addSynthVideoFile(t, st, libDir, "MOMO-404.mp4", crossBytes, identity.MediaFile{
		MediaID: mCoded, EditionID: edCoded.EditionID, LibraryID: lib1.LibraryID,
	})
	fUncoded, _ := addSynthVideoFile(t, st, lib2Dir, "mystery.mp4", crossBytes, identity.MediaFile{
		MediaID: mUncoded, EditionID: edUncoded.EditionID, LibraryID: lib2.LibraryID,
	})

	rep, err := n.ScanDuplicates(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Preference != DupPrefSubtitle {
		t.Fatalf("default preference = %q, want %q", rep.Preference, DupPrefSubtitle)
	}
	// Offline cache file must not be counted in scanned files (3+3+2+2+2 = 12).
	if rep.ScannedFiles != 12 {
		t.Fatalf("ScannedFiles = %d, want 12 (excluding offline cache)", rep.ScannedFiles)
	}
	if rep.ExactGroups != 2 || rep.QualityGroups != 1 || rep.DifferentCutGroups != 1 {
		t.Fatalf("counts exact=%d quality=%d cuts=%d, want 2/1/1", rep.ExactGroups, rep.QualityGroups, rep.DifferentCutGroups)
	}

	byCode := map[string]DuplicateGroup{}
	for _, g := range rep.Groups {
		byCode[g.Code] = g
	}
	if _, found := byCode["MOMO-203"]; found {
		t.Fatal("MOMO-203 (#1 and #2 only) must never be flagged as duplicate")
	}

	// Verify MOMO-202 exact #1 group excludes #2 and excludes offline cache.
	gPart := byCode["MOMO-202"]
	if gPart.Kind != DupKindExact || gPart.PartNumber != 1 || len(gPart.Files) != 2 {
		t.Fatalf("MOMO-202 group = %+v, want exact part 1 with 2 files", gPart)
	}
	for _, f := range gPart.Files {
		if f.File.FileID == fP2.FileID {
			t.Fatal("part #2 was erroneously included in part #1 duplicate group")
		}
		if f.File.FileID != fP1a.FileID && f.File.FileID != fP1b.FileID {
			t.Fatalf("unexpected file %s (offline cache leaked?)", f.File.FileID)
		}
	}

	// Verify MOMO-303 different cuts are all RecommendedKeep with 0 reclaimable bytes.
	gCut := byCode["MOMO-303"]
	if gCut.Kind != DupKindDifferentCuts || gCut.ReclaimableBytes != 0 || len(gCut.Files) != 2 {
		t.Fatalf("MOMO-303 group = %+v, want different_cuts with 0 reclaimable", gCut)
	}
	for _, f := range gCut.Files {
		if !f.RecommendedKeep {
			t.Fatalf("different cut file %s should be RecommendedKeep", f.FileName)
		}
	}

	// Verify cross-work exact match MOMO-404 prefers coded work over uncoded copy.
	gCross := byCode["MOMO-404"]
	if gCross.Kind != DupKindExact || len(gCross.Files) != 2 {
		t.Fatalf("MOMO-404 group = %+v, want exact with 2 files", gCross)
	}
	if !gCross.Files[0].RecommendedKeep || gCross.Files[0].File.FileID != fCoded.FileID {
		t.Fatalf("expected coded copy %s recommended over uncoded %s; got %+v", fCoded.FileID, fUncoded.FileID, gCross.Files)
	}

	// Verify MOMO-101 preset switching without rescanning.
	findKeep := func(r DuplicateScanReport) []identity.FileID {
		for _, g := range r.Groups {
			if g.Code == "MOMO-101" {
				var out []identity.FileID
				for _, f := range g.Files {
					if f.RecommendedKeep {
						out = append(out, f.File.FileID)
					}
				}
				return out
			}
		}
		return nil
	}
	if got := findKeep(rep); len(got) != 1 || got[0] != fExt.FileID {
		t.Fatalf("subtitle preset kept %v, want external-sub file %s", got, fExt.FileID)
	}
	for _, f := range byCode["MOMO-101"].Files {
		if f.File.FileID == fExt.FileID && len(f.ExternalSubs) != 1 {
			t.Fatalf("expected 1 external subtitle on fExt, got %v", f.ExternalSubs)
		}
		if f.File.FileID == fC.FileID && !f.ChineseSub {
			t.Fatalf("expected ChineseSub=true on -C copy")
		}
		if f.File.FileID == f4k.FileID && (len(f.ExternalSubs) > 0 || f.ChineseSub) {
			t.Fatalf("unexpected subtitle flag on 4K copy")
		}
	}

	ApplyDuplicatePreference(&rep, DupPrefQuality)
	if got := findKeep(rep); len(got) != 1 || got[0] != f4k.FileID {
		t.Fatalf("quality preset kept %v, want 4K file %s", got, f4k.FileID)
	}
	ApplyDuplicatePreference(&rep, DupPrefSize)
	if got := findKeep(rep); len(got) != 1 || got[0] != fC.FileID {
		t.Fatalf("size preset kept %v, want largest file %s", got, fC.FileID)
	}
	ApplyDuplicatePreference(&rep, DupPrefKeepAll)
	if got := findKeep(rep); len(got) != 3 {
		t.Fatalf("keep_all preset kept %d files, want 3", len(got))
	}
	if rep.ReclaimableBytes != 0 || rep.ExtraFiles != 0 {
		t.Fatalf("keep_all reclaimable=%d extra=%d, want 0/0", rep.ReclaimableBytes, rep.ExtraFiles)
	}

	// Verify library-scoped scan sees only lib1 (so cross-work MOMO-404 with lib2 disappears).
	lib1Rep, err := n.ScanDuplicates(ctx, lib1.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	if lib1Rep.ScannedFiles != 11 || lib1Rep.ExactGroups != 1 {
		t.Fatalf("lib1-scoped scanned=%d exact=%d, want 11/1", lib1Rep.ScannedFiles, lib1Rep.ExactGroups)
	}
}

func TestCleanDuplicatesRecoveryRestoreAndLastCopyGuard(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	libDir := t.TempDir()

	n, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	st := n.Store()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// Work 1: two copies on separate editions so removing copy B empties edB.
	m1 := mustCodeID(t, "MOMO-701")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: m1, Namespace: identity.NamespaceStandard, Code: "MOMO-701", Title: "Cleanup Sample", Source: storage.SourceUser,
	})
	edA, _ := st.AddEdition(ctx, identity.Edition{MediaID: m1, Label: "Original", CutKind: identity.CutStandard})
	edB, _ := st.AddEdition(ctx, identity.Edition{MediaID: m1, Label: "Original", CutKind: identity.CutStandard})
	fA, absA := addSynthVideoFile(t, st, libDir, "MOMO-701-a.mp4", []byte("copy-a-payload-bytes"), identity.MediaFile{
		MediaID: m1, EditionID: edA.EditionID, LibraryID: lib.LibraryID,
	})
	fB, absB := addSynthVideoFile(t, st, libDir, "MOMO-701-b.mp4", []byte("copy-b-payload-bytes"), identity.MediaFile{
		MediaID: m1, EditionID: edB.EditionID, LibraryID: lib.LibraryID,
	})
	subB := filepath.Join(libDir, "MOMO-701-b.srt")
	if err := os.WriteFile(subB, []byte("1\n00:00:00,000 --> 00:00:01,000\nkeep\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Refuses to remove BOTH files of MOMO-701 (no surviving byte-identical copy elsewhere).
	blocked, err := n.CleanDuplicates(ctx, DuplicateCleanupRequest{RemoveFileIDs: []identity.FileID{fA.FileID, fB.FileID}})
	if err != nil {
		t.Fatal(err)
	}
	if blocked.RemovedCount != 0 || blocked.SkippedCount != 2 {
		t.Fatalf("expected both blocked, got removed=%d skipped=%d", blocked.RemovedCount, blocked.SkippedCount)
	}
	if _, err := os.Stat(absA); err != nil {
		t.Fatalf("copy A should still exist: %v", err)
	}
	if _, err := os.Stat(absB); err != nil {
		t.Fatalf("copy B should still exist: %v", err)
	}

	// Removing only copy B succeeds, moves to recovery with duplicate_cleanup reason, leaves sidecar untouched, and soft-deletes edB.
	res, err := n.CleanDuplicates(ctx, DuplicateCleanupRequest{RemoveFileIDs: []identity.FileID{fB.FileID}})
	if err != nil {
		t.Fatal(err)
	}
	if res.RemovedCount != 1 || res.FreedBytes != fB.SizeBytes || len(res.Recoveries) != 1 {
		t.Fatalf("unexpected cleanup result: %+v", res)
	}
	rec := res.Recoveries[0]
	if rec.Reason != peersync.RecoveryReasonDuplicateCleanup {
		t.Fatalf("recovery reason = %q, want %q", rec.Reason, peersync.RecoveryReasonDuplicateCleanup)
	}
	if _, err := os.Stat(absB); !os.IsNotExist(err) {
		t.Fatalf("copy B should have been moved out of library, stat err=%v", err)
	}
	if _, err := os.Stat(subB); err != nil {
		t.Fatalf("companion subtitle must remain untouched: %v", err)
	}
	eds, err := st.ListEditions(ctx, m1)
	if err != nil {
		t.Fatal(err)
	}
	for _, ed := range eds {
		if ed.EditionID == edB.EditionID {
			t.Fatalf("expected emptied edition %s to be omitted after soft-delete", edB.EditionID)
		}
	}

	// Restore copy B from recovery.
	if _, err := n.RestoreSyncRecovery(ctx, rec.RecoveryID); err != nil {
		t.Fatalf("RestoreSyncRecovery: %v", err)
	}
	if _, err := os.Stat(absB); err != nil {
		t.Fatalf("copy B should be back after restore: %v", err)
	}

	// Cross-work exact duplicate: deleting the sole file of uncoded work succeeds because coded work has an identical surviving copy.
	same := []byte("exact-shared-bytes-777")
	mCoded := mustCodeID(t, "MOMO-702")
	mUnc := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mCoded, Namespace: identity.NamespaceStandard, Code: "MOMO-702", Source: storage.SourceUser})
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mUnc, Namespace: identity.NamespaceLocal, Source: storage.SourceUser})
	edC, _ := st.AddEdition(ctx, identity.Edition{MediaID: mCoded, Label: "Original", CutKind: identity.CutStandard})
	edU, _ := st.AddEdition(ctx, identity.Edition{MediaID: mUnc, Label: "Original", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, libDir, "MOMO-702.mp4", same, identity.MediaFile{
		MediaID: mCoded, EditionID: edC.EditionID, LibraryID: lib.LibraryID,
	})
	fUnc, absUnc := addSynthVideoFile(t, st, libDir, "orphan.mp4", same, identity.MediaFile{
		MediaID: mUnc, EditionID: edU.EditionID, LibraryID: lib.LibraryID,
	})
	crossRes, err := n.CleanDuplicates(ctx, DuplicateCleanupRequest{RemoveFileIDs: []identity.FileID{fUnc.FileID}})
	if err != nil {
		t.Fatal(err)
	}
	if crossRes.RemovedCount != 1 {
		t.Fatalf("expected cross-work exact duplicate removed, got %+v", crossRes)
	}
	if _, err := os.Stat(absUnc); !os.IsNotExist(err) {
		t.Fatalf("orphan.mp4 should be moved to recovery, stat err=%v", err)
	}
}
