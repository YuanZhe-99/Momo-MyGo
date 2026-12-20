package momo

import (
	"context"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/probe"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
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

func TestDuplicatesSuspectedPartsAndManualPartAssignment(t *testing.T) {
	ctx := context.Background()
	n, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	st := n.Store()
	libDir := t.TempDir()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "PartsCheck", Roots: []string{libDir}})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Two unnumbered timestamp files in the same folder with differing durations (55:33 vs 1:03:40).
	mDiff := mustCodeID(t, "MOMO-801")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mDiff, Namespace: identity.NamespaceStandard, Code: "MOMO-801", Source: storage.SourceUser})
	ed1, _ := st.AddEdition(ctx, identity.Edition{MediaID: mDiff, Label: "Uncensored Leak", CutKind: identity.CutUncut})
	ed2, _ := st.AddEdition(ctx, identity.Edition{MediaID: mDiff, Label: "Uncensored Leak", CutKind: identity.CutUncut})
	fLate, _ := addSynthVideoFile(t, st, libDir, "MOMO-801/20260212184837.mp4", []byte("part-two-bytes"), identity.MediaFile{
		MediaID: mDiff, EditionID: ed2.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_820_000,
	})
	fEarly, _ := addSynthVideoFile(t, st, libDir, "MOMO-801/20260212144334.mp4", []byte("part-one-bytes"), identity.MediaFile{
		MediaID: mDiff, EditionID: ed1.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_333_000,
	})

	// 2. Two equal-duration unnumbered 14-digit timestamp files with identical specs in the same folder.
	mEq := mustCodeID(t, "MOMO-802")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mEq, Namespace: identity.NamespaceStandard, Code: "MOMO-802", Source: storage.SourceUser})
	edEq, _ := st.AddEdition(ctx, identity.Edition{MediaID: mEq, Label: "Original", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, libDir, "MOMO-802/20260301100000.mp4", []byte("eq-part-1"), identity.MediaFile{
		MediaID: mEq, EditionID: edEq.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_600_000,
	})
	addSynthVideoFile(t, st, libDir, "MOMO-802/20260301110000.mp4", []byte("eq-part-2"), identity.MediaFile{
		MediaID: mEq, EditionID: edEq.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_600_000,
	})

	// 3. Mixed slot: part1 + exact copy of part1 + part2 (distinct duration).
	mMix := mustCodeID(t, "MOMO-803")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mMix, Namespace: identity.NamespaceStandard, Code: "MOMO-803", Source: storage.SourceUser})
	edMix, _ := st.AddEdition(ctx, identity.Edition{MediaID: mMix, Label: "Original", CutKind: identity.CutStandard})
	p1Body := []byte("mixed-part-one-shared")
	addSynthVideoFile(t, st, libDir, "MOMO-803/a.mp4", p1Body, identity.MediaFile{
		MediaID: mMix, EditionID: edMix.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_000_000,
	})
	addSynthVideoFile(t, st, libDir, "MOMO-803/a_copy.mp4", p1Body, identity.MediaFile{
		MediaID: mMix, EditionID: edMix.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_000_000,
	})
	addSynthVideoFile(t, st, libDir, "MOMO-803/b.mp4", []byte("mixed-part-two"), identity.MediaFile{
		MediaID: mMix, EditionID: edMix.EditionID, LibraryID: lib.LibraryID,
		Width: 1920, Height: 1080, VideoCodec: "av1", Container: "mp4", DurationMs: 3_700_000,
	})

	rep, err := n.ScanDuplicates(ctx, lib.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SuspectedPartGroups != 3 || rep.ExactGroups != 1 || rep.QualityGroups != 0 {
		t.Fatalf("counts suspected=%d exact=%d quality=%d, want 3/1/0 (groups=%+v)", rep.SuspectedPartGroups, rep.ExactGroups, rep.QualityGroups, rep.Groups)
	}

	var gDiff *DuplicateGroup
	for i := range rep.Groups {
		if rep.Groups[i].MediaID == mDiff {
			gDiff = &rep.Groups[i]
		}
		if rep.Groups[i].Kind == DupKindSuspectedParts {
			if rep.Groups[i].ReclaimableBytes != 0 {
				t.Fatalf("suspected parts group %s must have 0 reclaimable bytes, got %d", rep.Groups[i].Code, rep.Groups[i].ReclaimableBytes)
			}
			for _, f := range rep.Groups[i].Files {
				if !f.RecommendedKeep {
					t.Fatalf("suspected part %s must default to RecommendedKeep=true", f.FileName)
				}
			}
		}
	}
	if gDiff == nil {
		t.Fatal("missing MOMO-801 suspected parts group")
	}
	order := OrderDuplicateFilesForParts(gDiff.Files)
	if len(order) != 2 || order[0] != fEarly.FileID || order[1] != fLate.FileID {
		t.Fatalf("natural order = %v, want [%s %s]", order, fEarly.FileID, fLate.FileID)
	}

	// Assign #1 and #2 -> consolidates into one CutSegmented edition and leaves Duplicates.
	if err := n.SetFilePartNumbers(ctx, mDiff, map[identity.FileID]int{
		fEarly.FileID: 1,
		fLate.FileID:  2,
	}); err != nil {
		t.Fatalf("SetFilePartNumbers: %v", err)
	}
	eds, err := st.ListEditions(ctx, mDiff)
	if err != nil || len(eds) != 1 || eds[0].CutKind != identity.CutSegmented || eds[0].PartCount != 2 {
		t.Fatalf("expected 1 CutSegmented edition with PartCount=2, got %+v (err=%v)", eds, err)
	}
	after, err := n.ScanDuplicates(ctx, lib.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range after.Groups {
		if g.MediaID == mDiff {
			t.Fatalf("MOMO-801 should no longer appear in duplicates after marking as parts: %+v", g)
		}
	}

	// Slow-path rescan (force by touching mtime without changing content) must preserve manual part_number.
	earlyAbs := filepath.Join(libDir, "MOMO-801", "20260212144334.mp4")
	info, _ := os.Stat(earlyAbs)
	_ = os.Chtimes(earlyAbs, info.ModTime().Add(2*time.Second), info.ModTime().Add(2*time.Second))
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	files, _ := st.ListMediaFiles(ctx, mDiff)
	parts := map[identity.FileID]int{}
	for _, f := range files {
		parts[f.FileID] = f.PartNumber
	}
	if parts[fEarly.FileID] != 1 || parts[fLate.FileID] != 2 {
		t.Fatalf("scanner clobbered manual part numbers: %v", parts)
	}
}

func TestManualSyncRecoveryDeleteAndOrganizeExclusion(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	libDir := t.TempDir()

	n, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	st := n.Store()
	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "Main", Roots: []string{libDir}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}

	m1 := mustCodeID(t, "MOMO-850")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: m1, Namespace: identity.NamespaceStandard, Code: "MOMO-850", Title: "Sample", Source: storage.SourceUser,
	})
	ed1, _ := st.AddEdition(ctx, identity.Edition{MediaID: m1, Label: "Original", CutKind: identity.CutStandard})
	fA, _ := addSynthVideoFile(t, st, libDir, "in/MOMO-850-a.mp4", []byte("copy-a-payload"), identity.MediaFile{
		MediaID: m1, EditionID: ed1.EditionID, LibraryID: lib.LibraryID,
	})
	fB, _ := addSynthVideoFile(t, st, libDir, "in/MOMO-850-b.mp4", []byte("copy-b-payload-extra"), identity.MediaFile{
		MediaID: m1, EditionID: ed1.EditionID, LibraryID: lib.LibraryID,
	})
	fC, _ := addSynthVideoFile(t, st, libDir, "in/MOMO-850-c.mp4", []byte("copy-c-payload-more"), identity.MediaFile{
		MediaID: m1, EditionID: ed1.EditionID, LibraryID: lib.LibraryID,
	})
	_ = fA

	// Preview organize before cleaning duplicates (captures stale plan containing fB and fC).
	stalePlan, err := n.PlanLibraryOrganize(ctx, lib.LibraryID, "")
	if err != nil || stalePlan.ReadyCount != 3 {
		t.Fatalf("stale PlanLibraryOrganize = %+v err=%v", stalePlan, err)
	}

	// Clean fB and fC into .momo-recovery/sync/.
	cleanRes, err := n.CleanDuplicates(ctx, DuplicateCleanupRequest{RemoveFileIDs: []identity.FileID{fB.FileID, fC.FileID}})
	if err != nil || cleanRes.RemovedCount != 2 || len(cleanRes.Recoveries) != 2 {
		t.Fatalf("CleanDuplicates = %+v err=%v", cleanRes, err)
	}
	recB := cleanRes.Recoveries[0]
	recC := cleanRes.Recoveries[1]

	// Fresh organize plan must exclude fB and fC completely.
	freshPlan, err := n.PlanLibraryOrganize(ctx, lib.LibraryID, "")
	if err != nil || freshPlan.ReadyCount != 1 {
		t.Fatalf("fresh PlanLibraryOrganize = %+v err=%v", freshPlan, err)
	}

	// Applying the stale plan moves fA, cleanly skips fB/fC with 0 failures, and leaves both in recovery.
	batch, err := n.ApplyLibraryOrganizePlan(ctx, stalePlan)
	if err != nil || batch.MovedCount != 1 || batch.FailedCount != 0 {
		t.Fatalf("stale ApplyLibraryOrganizePlan = %+v err=%v", batch, err)
	}
	if _, err := os.Stat(recB.RecoveryPath); err != nil {
		t.Fatalf("expected recB to stay in recovery: %v", err)
	}

	// Manual single delete permanently removes recB, marks row "deleted", and preserves its tombstone.
	freed, err := n.DeleteSyncRecovery(ctx, recB.RecoveryID)
	if err != nil || freed != recB.OrigBytes {
		t.Fatalf("DeleteSyncRecovery = (%d, %v), want (%d, nil)", freed, err, recB.OrigBytes)
	}
	if _, err := os.Stat(recB.RecoveryPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected recB deleted from disk, err=%v", err)
	}
	gotB, _ := st.GetSyncRecovery(ctx, recB.RecoveryID)
	if gotB.State != "deleted" {
		t.Fatalf("recB state = %q, want deleted", gotB.State)
	}
	if recB.SyncFileID != "" {
		if _, found, _ := st.GetSyncFileTombstone(ctx, lib.LibraryID, recB.SyncFileID); !found {
			t.Fatal("expected sync_file_tombstone retained after manual recovery deletion")
		}
	}

	// Guard: path escaping .momo-recovery/ must be rejected without deleting the victim file.
	victim := filepath.Join(libDir, "keep-me.mp4")
	_ = os.WriteFile(victim, []byte("precious"), 0o600)
	escapeRec, _ := st.RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID: lib.LibraryID, Reason: peersync.RecoveryReasonDuplicateCleanup,
		OrigRootPath: libDir, OrigRelPath: "keep-me.mp4", RecoveryPath: victim,
		State: "committed", ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})
	if _, err := n.DeleteSyncRecovery(ctx, escapeRec.RecoveryID); err == nil {
		t.Fatal("expected error deleting recovery path outside .momo-recovery")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("victim file outside .momo-recovery was removed: %v", err)
	}

	// Guard: offline root returns ErrRootOffline and keeps row committed.
	missingRoot := filepath.Join(t.TempDir(), "unmounted")
	offRec, _ := st.RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID: lib.LibraryID, Reason: peersync.RecoveryReasonDuplicateCleanup,
		OrigRootPath: missingRoot, OrigRelPath: "x.mp4",
		RecoveryPath: filepath.Join(missingRoot, ".momo-recovery", "sync", "x.mp4"),
		State:        "committed", ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})
	if _, err := n.DeleteSyncRecovery(ctx, offRec.RecoveryID); !errors.Is(err, peersync.ErrRootOffline) {
		t.Fatalf("expected ErrRootOffline, got %v", err)
	}

	// Add an unrelated remote_delete recovery; DeleteAll with duplicate_cleanup must leave it intact.
	remPath := filepath.Join(libDir, ".momo-recovery", "sync", "remote-del.mp4")
	_ = os.WriteFile(remPath, []byte("remote"), 0o600)
	remRec, _ := st.RecordSyncRecovery(ctx, storage.SyncRecoveryRecord{
		LibraryID: lib.LibraryID, Reason: peersync.RecoveryReasonRemoteDelete,
		OrigRootPath: libDir, OrigRelPath: "remote-del.mp4", RecoveryPath: remPath,
		OrigBytes: 6, State: "committed", ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})

	delCnt, skipCnt, delFreed, err := n.DeleteAllSyncRecoveries(ctx, lib.LibraryID, peersync.RecoveryReasonDuplicateCleanup)
	if err != nil || delCnt != 1 || skipCnt != 2 || delFreed != recC.OrigBytes {
		t.Fatalf("DeleteAllSyncRecoveries = (%d, %d, %d, %v), want (1, 2, %d, nil)", delCnt, skipCnt, delFreed, err, recC.OrigBytes)
	}
	if _, err := os.Stat(remPath); err != nil {
		t.Fatalf("remote_delete recovery should remain intact: %v", err)
	}
	if gotRem, _ := st.GetSyncRecovery(ctx, remRec.RecoveryID); gotRem.State != "committed" {
		t.Fatalf("remote_delete state = %q, want committed", gotRem.State)
	}
	if active, err := n.ListSyncRecoveries(ctx, lib.LibraryID, "active", 100); err != nil || len(active) != 3 {
		t.Fatalf("active recoveries = %d err=%v, want 3 (remote + offline + escape)", len(active), err)
	}
}
