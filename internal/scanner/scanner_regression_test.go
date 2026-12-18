package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func TestScanProgressAndCancelPreservesExistingAvailability(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("PRG-%03d.mp4", i)
		if err := os.WriteFile(filepath.Join(root, name), syntheticMP4("avc1", 1920, 1080, 600, byte(i)), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var events []ScanProgress
	rep, err := ScanLibraryWithOptions(ctx, st, lib, ScanOptions{
		ProgressInterval: time.Nanosecond,
		ComputeFullHash:  false,
		OnProgress: func(p ScanProgress) {
			events = append(events, p)
		},
	})
	if err != nil {
		t.Fatalf("initial fast scan: %v", err)
	}
	if rep.ScannedFiles != 4 || rep.AddedWorks != 4 {
		t.Fatalf("report = %+v, want scanned=4 added=4", rep)
	}
	if len(events) < 3 {
		t.Fatalf("expected multiple progress events, got %d (%+v)", len(events), events)
	}
	if events[0].Phase != PhaseDiscover {
		t.Fatalf("first phase = %q, want %q", events[0].Phase, PhaseDiscover)
	}
	last := events[len(events)-1]
	if last.Phase != PhaseDone || last.Done != 4 || last.Total != 4 || last.Percent != 100 {
		t.Fatalf("final progress = %+v, want done 4/4 100%%", last)
	}
	sawScanTotal := false
	for _, ev := range events {
		if ev.Phase == PhaseScan && ev.Total == 4 {
			sawScanTotal = true
			break
		}
	}
	if !sawScanTotal {
		t.Fatalf("expected PhaseScan event with Total=4 immediately after discovery, got %+v", events)
	}

	// Fast-hash-first mode sets fast_hash while deferring full content_hash.
	sfiles, err := st.ListLibrarySyncFiles(ctx, lib.LibraryID)
	if err != nil || len(sfiles) != 4 {
		t.Fatalf("ListLibrarySyncFiles: %d err=%v", len(sfiles), err)
	}
	for _, sf := range sfiles {
		if sf.FastHash == "" || sf.ContentHash != "" {
			t.Fatalf("expected fast_hash set and content_hash empty for %s, got fast=%q full=%q", sf.RelPath, sf.FastHash, sf.ContentHash)
		}
	}

	// Cancel mid-scan on item 2 of 4: remaining files MUST stay available=true with 0 tombstones.
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	tick := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	_, err = ScanLibraryWithOptions(cancelCtx, st, lib, ScanOptions{
		ProgressInterval: time.Millisecond,
		Now: func() time.Time {
			tick = tick.Add(time.Second)
			return tick
		},
		OnProgress: func(p ScanProgress) {
			if p.Phase == PhaseScan && p.Done >= 2 {
				cancel()
			}
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	after, _ := st.ListLibrarySyncFiles(ctx, lib.LibraryID)
	for _, sf := range after {
		if !sf.Available || sf.MissingStreak != 0 {
			t.Fatalf("cancelled scan corrupted %s: avail=%v streak=%d", sf.RelPath, sf.Available, sf.MissingStreak)
		}
	}
	if tombs, _ := st.ListSyncFileTombstoneChanges(ctx, lib.LibraryID, 0, 50); len(tombs) != 0 {
		t.Fatalf("cancelled scan emitted tombstones: %+v", tombs)
	}

	// Calling ScanLibrary (default) backfills full SHA-256 on unhashed files.
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("default ScanLibrary: %v", err)
	}
	hashed, _ := st.ListLibrarySyncFiles(ctx, lib.LibraryID)
	for _, sf := range hashed {
		if sf.ContentHash == "" {
			t.Fatalf("default ScanLibrary did not backfill ContentHash for %s", sf.RelPath)
		}
	}
}

func TestSingleFileProbeErrorAndErroredSubdirResilience(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	goodA := filepath.Join(root, "GOOD-001.mp4")
	badFile := filepath.Join(root, "BAD-002.mp4")
	subDir := filepath.Join(root, "sub-err")
	subFile := filepath.Join(subDir, "SDIR-003.mp4")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(goodA, syntheticMP4("avc1", 1280, 720, 300, 1), 0o600)
	_ = os.WriteFile(badFile, syntheticMP4("avc1", 1280, 720, 300, 2), 0o600)
	_ = os.WriteFile(subFile, syntheticMP4("avc1", 1280, 720, 300, 3), 0o600)

	// Inject probe error for BAD-002 on initial scan -> GOOD-001 & SUB-003 still succeed!
	origAnalyze := analyzeFn
	analyzeFn = func(ctx context.Context, path string, computeHash bool) (probe.Info, error) {
		if filepath.Base(path) == "BAD-002.mp4" {
			return probe.Info{}, fs.ErrPermission
		}
		return origAnalyze(ctx, path, computeHash)
	}
	t.Cleanup(func() { analyzeFn = origAnalyze })

	rep, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("single-file error aborted scan: %v", err)
	}
	if rep.ScannedFiles != 2 || rep.AddedWorks != 2 || rep.SkippedErrors != 1 {
		t.Fatalf("report = %+v, want scanned=2 added=2 skipped=1", rep)
	}

	// Restore probe so BAD-002 is indexed, then inject a WalkDir error on sub-err.
	analyzeFn = origAnalyze
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("second scan: %v", err)
	}

	origWalk := walkDirFn
	walkDirFn = func(r string, fn fs.WalkDirFunc) error {
		return origWalk(r, func(p string, d fs.DirEntry, err error) error {
			if filepath.Clean(p) == filepath.Clean(subDir) {
				if cerr := fn(p, d, fs.ErrPermission); cerr != nil {
					return cerr
				}
				return filepath.SkipDir
			}
			return fn(p, d, err)
		})
	}
	t.Cleanup(func() { walkDirFn = origWalk })

	for i := 0; i < 3; i++ {
		if _, err := ScanLibrary(ctx, st, lib); err != nil {
			t.Fatalf("scan %d with errored subdir: %v", i, err)
		}
	}
	midSub, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SDIR-003")
	subFiles, _ := st.ListMediaFiles(ctx, midSub)
	if len(subFiles) != 1 || !subFiles[0].Available {
		t.Fatalf("file under errored subdir was marked offline: %+v", subFiles)
	}
	sf, _ := st.GetSyncMediaFile(ctx, subFiles[0].FileID)
	if sf.MissingStreak != 0 {
		t.Fatalf("file under errored subdir incremented missing_streak=%d, want 0", sf.MissingStreak)
	}
	if tombs, _ := st.ListSyncFileTombstoneChanges(ctx, lib.LibraryID, 0, 50); len(tombs) != 0 {
		t.Fatalf("errored subdir emitted tombstones: %+v", tombs)
	}
}

func TestRootGuardEmptyMountMarkerMismatchAndMassDelete(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	_ = os.WriteFile(filepath.Join(root, "keep.txt"), []byte("marker-non-video"), 0o600)
	for i := 1; i <= 10; i++ {
		name := fmt.Sprintf("GRD-%03d.mp4", i)
		if err := os.WriteFile(filepath.Join(root, name), syntheticMP4("avc1", 1280, 720, 180, byte(i)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("initial scan: %v", err)
	}

	// Verify .momo-root-id was created and persisted.
	rootsMeta, err := st.ListLibraryRoots(ctx, lib.LibraryID)
	if err != nil || len(rootsMeta) != 1 || !rootsMeta[0].MarkerPresent || rootsMeta[0].RootToken == "" {
		t.Fatalf("expected persisted root marker, got %+v err=%v", rootsMeta, err)
	}

	// 1. Replace root with an empty mountpoint (no .momo-root-id) -> 0 tombstones across 3 scans.
	backup := root + ".real"
	if err := os.Rename(root, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	var guardReasons []string
	opts := ScanOptions{
		ComputeFullHash: false,
		OnRootGuard: func(_ string, h safefs.RootHealth, expected, missing int) {
			guardReasons = append(guardReasons, h.Reason)
			if expected != 10 || missing != 10 {
				t.Errorf("empty mount guard counts = (%d,%d), want (10,10)", expected, missing)
			}
		},
	}
	for i := 0; i < 3; i++ {
		rep, err := ScanLibraryWithOptions(ctx, st, lib, opts)
		if err != nil || rep.OfflineRoots != 1 || rep.GuardedRoots != 1 || rep.TombstonesEmitted != 0 {
			t.Fatalf("empty mount scan %d = %+v err=%v", i, rep, err)
		}
	}
	for _, r := range guardReasons {
		if r != safefs.ReasonRootEmptyMount {
			t.Fatalf("guard reason = %q, want %q", r, safefs.ReasonRootEmptyMount)
		}
	}
	if tombs, _ := st.ListSyncFileTombstoneChanges(ctx, lib.LibraryID, 0, 50); len(tombs) != 0 {
		t.Fatalf("empty mount emitted tombstones: %+v", tombs)
	}

	// 2. Wrong .momo-root-id token (swapped volume) -> ReasonRootIOError / DetailRootMarkerMismatch.
	_ = os.WriteFile(filepath.Join(root, safefs.RootMarkerFilename), []byte("deadbeefdeadbeefdeadbeefdeadbeef\n"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "other.txt"), []byte("x"), 0o600)
	var mismatch safefs.RootHealth
	_, err = ScanLibraryWithOptions(ctx, st, lib, ScanOptions{
		OnRootGuard: func(_ string, h safefs.RootHealth, _, _ int) { mismatch = h },
	})
	if err != nil || mismatch.Reason != safefs.ReasonRootIOError || mismatch.DetailCode != safefs.DetailRootMarkerMismatch {
		t.Fatalf("marker mismatch guard = %+v err=%v", mismatch, err)
	}

	// Restore real root and bring all 10 files back online.
	_ = os.RemoveAll(root)
	if err := os.Rename(backup, root); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibraryWithOptions(ctx, st, lib, ScanOptions{}); err != nil {
		t.Fatalf("remount scan: %v", err)
	}

	// 3. Delete 6 of 10 videos (leaving 4 videos + keep.txt + marker) -> ReasonMassDeleteGuard, 0 tombstones.
	for i := 1; i <= 6; i++ {
		_ = os.Remove(filepath.Join(root, fmt.Sprintf("GRD-%03d.mp4", i)))
	}
	var massGuard safefs.RootHealth
	var exp, miss int
	repMass, err := ScanLibraryWithOptions(ctx, st, lib, ScanOptions{
		OnRootGuard: func(_ string, h safefs.RootHealth, expected, missing int) {
			massGuard = h
			exp, miss = expected, missing
		},
	})
	if err != nil || massGuard.Reason != safefs.ReasonMassDeleteGuard || exp != 10 || miss != 6 || repMass.TombstonesEmitted != 0 {
		t.Fatalf("mass delete guard = %+v exp=%d miss=%d rep=%+v err=%v", massGuard, exp, miss, repMass, err)
	}
	if tombs, _ := st.ListSyncFileTombstoneChanges(ctx, lib.LibraryID, 0, 50); len(tombs) != 0 {
		t.Fatalf("mass delete emitted tombstones: %+v", tombs)
	}
}

func TestMissingStreakTombstoneAndFastPathCatalogRepair(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	for i := 1; i <= 5; i++ {
		name := fmt.Sprintf("STR-%03d.mp4", i)
		_ = os.WriteFile(filepath.Join(root, name), syntheticMP4("avc1", 1280, 720, 200, byte(i)), 0o600)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}

	targetPath := filepath.Join(root, "STR-001.mp4")
	origBytes, _ := os.ReadFile(targetPath)
	mid1, _ := identity.MediaIDForCode(identity.NamespaceStandard, "STR-001")
	files1, _ := st.ListMediaFiles(ctx, mid1)
	sf1, _ := st.GetSyncMediaFile(ctx, files1[0].FileID)

	// Fast-path catalog repair: delete STR-002's catalog row without touching the file.
	mid2, _ := identity.MediaIDForCode(identity.NamespaceStandard, "STR-002")
	if _, err := st.MarkLocalCatalogDeleted(ctx, mid2, lib.LibraryID); err != nil {
		t.Fatal(err)
	}

	// Remove STR-001 (1/5 < mass-delete threshold).
	_ = os.Remove(targetPath)

	// Scan 1: streak=1, available=false, 0 tombstones, and STR-002 catalog repaired.
	rep1, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatal(err)
	}
	if rep1.TombstonesEmitted != 0 || rep1.UnavailableFiles != 1 {
		t.Fatalf("scan 1 rep = %+v, want tombs=0 unavail=1", rep1)
	}
	sf1, _ = st.GetSyncMediaFile(ctx, sf1.FileID)
	if sf1.MissingStreak != 1 || sf1.Available {
		t.Fatalf("after scan 1: streak=%d avail=%v, want 1 false", sf1.MissingStreak, sf1.Available)
	}
	if _, has, _ := st.GetSyncFileTombstone(ctx, lib.LibraryID, sf1.SyncFileID); has {
		t.Fatal("tombstone must not be emitted at missing_streak=1")
	}
	if ok, err := st.HasActivePeerCatalogEntry(ctx, st.LocalNode(), mid2); err != nil || !ok {
		t.Fatalf("fast-path scan did not repair STR-002 catalog entry: ok=%v err=%v", ok, err)
	}

	// Scan 2: streak=2 -> tombstone emitted once.
	rep2, err := ScanLibrary(ctx, st, lib)
	if err != nil || rep2.TombstonesEmitted != 1 {
		t.Fatalf("scan 2 rep = %+v err=%v, want tombs=1", rep2, err)
	}
	tomb, has, _ := st.GetSyncFileTombstone(ctx, lib.LibraryID, sf1.SyncFileID)
	if !has {
		t.Fatal("expected tombstone at missing_streak=2")
	}

	// Scan 3: still missing -> no duplicate tombstone.
	rep3, err := ScanLibrary(ctx, st, lib)
	if err != nil || rep3.TombstonesEmitted != 0 {
		t.Fatalf("scan 3 rep = %+v err=%v, want tombs=0 (no duplicate)", rep3, err)
	}

	// Restore STR-001 -> streak resets to 0, available=true, tombstone cleared, content_rev bumped.
	_ = os.WriteFile(targetPath, origBytes, 0o600)
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	sf1, _ = st.GetSyncMediaFile(ctx, sf1.FileID)
	if !sf1.Available || sf1.MissingStreak != 0 || sf1.ContentRev <= tomb.DeletedRev {
		t.Fatalf("restored file state = %+v (tomb.DeletedRev=%d)", sf1, tomb.DeletedRev)
	}
	if _, has, _ := st.GetSyncFileTombstone(ctx, lib.LibraryID, sf1.SyncFileID); has {
		t.Fatal("tombstone should be cleared upon file resurrection")
	}
}

func TestParentFolderCodeFallbackAndNFCCaseNormalization(t *testing.T) {
	ctx := context.Background()
	st, _, _, _ := openScannerTestStore(t)

	// Name root like a catalog code to confirm parent-folder fallback stops at cleanRoot.
	root := filepath.Join(t.TempDir(), "ROOT-999")
	_ = os.MkdirAll(filepath.Join(root, "MOMO-777"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "MOMO-777", "movie.mp4"), syntheticMP4("avc1", 1280, 720, 120, 1), 0o600)
	_ = os.WriteFile(filepath.Join(root, "movie.mp4"), syntheticMP4("avc1", 1280, 720, 120, 2), 0o600)
	nfcName := "NFC-101 が é.mp4"
	_ = os.WriteFile(filepath.Join(root, nfcName), syntheticMP4("avc1", 1280, 720, 120, 3), 0o600)
	_ = os.WriteFile(filepath.Join(root, "CASE-555.mp4"), syntheticMP4("avc1", 1280, 720, 120, 4), 0o600)

	// Verify extended video extensions are recognized.
	for i, ext := range []string{".flv", ".rmvb", ".vob", ".mpg", ".mpeg", ".3gp", ".iso"} {
		_ = os.WriteFile(filepath.Join(root, fmt.Sprintf("EXT-%03d%s", i+1, ext)), []byte("ext-payload"), 0o600)
	}

	// Verify >20 MiB companion cover is safely skipped without aborting scan.
	bigCover := filepath.Join(root, "CASE-555-poster.png")
	f, err := os.Create(bigCover)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(maxCoverAssetBytes + 1)
	_ = f.Close()

	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "RootCode", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	if rep.ScannedFiles != 11 {
		t.Fatalf("ScannedFiles = %d, want 11", rep.ScannedFiles)
	}

	mid777, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-777")
	if _, err := st.GetWork(ctx, mid777); err != nil {
		t.Fatalf("parent-folder fallback failed for MOMO-777: %v", err)
	}
	midRoot, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ROOT-999")
	if _, err := st.GetWork(ctx, midRoot); err == nil {
		t.Fatal("parent-folder fallback must NOT read cleanRoot's own basename")
	}
	midCase, _ := identity.MediaIDForCode(identity.NamespaceStandard, "CASE-555")
	wCase, _ := st.GetWork(ctx, midCase)
	if wCase.CoverAsset != "" {
		t.Fatalf("expected >20 MiB cover to be skipped, got %q", wCase.CoverAsset)
	}

	// Mutate stored RelPath to NFD (and lowercase on case-insensitive FS), then rescan.
	midNFC, _ := identity.MediaIDForCode(identity.NamespaceStandard, "NFC-101")
	nfcFiles, _ := st.ListMediaFiles(ctx, midNFC)
	origNFCID := nfcFiles[0].FileID
	nfdRel := "NFC-101 か\u3099 e\u0301.mp4"
	if err := st.UpdateMediaFileLocation(ctx, origNFCID, root, nfdRel); err != nil {
		t.Fatal(err)
	}

	caseFiles, _ := st.ListMediaFiles(ctx, midCase)
	origCaseID := caseFiles[0].FileID
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if err := st.UpdateMediaFileLocation(ctx, origCaseID, root, strings.ToLower(caseFiles[0].RelPath)); err != nil {
			t.Fatal(err)
		}
	}

	rep2, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("rescan after NFC/case drift: %v", err)
	}
	if rep2.UnavailableFiles != 0 {
		t.Fatalf("NFC/case mismatch marked live files offline: %+v", rep2)
	}
	nfcAfter, _ := st.ListMediaFiles(ctx, midNFC)
	if len(nfcAfter) != 1 || nfcAfter[0].FileID != origNFCID || !nfcAfter[0].Available {
		t.Fatalf("NFC/NFD mismatch broke FileID or availability: %+v", nfcAfter)
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		caseAfter, _ := st.ListMediaFiles(ctx, midCase)
		if len(caseAfter) != 1 || caseAfter[0].FileID != origCaseID || !caseAfter[0].Available {
			t.Fatalf("case mismatch broke FileID or availability: %+v", caseAfter)
		}
	}
}

func TestSameEncodeUnificationVsMultiPartAndCutSplitsAndLineage(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	// Same cut, different encodes + Chinese subtitle -> 1 Work, 1 Edition, 3 files.
	_ = os.WriteFile(filepath.Join(root, "ENC-100-h264.mp4"), syntheticMP4("avc1", 1920, 1080, 7200, 1), 0o600)
	_ = os.WriteFile(filepath.Join(root, "ENC-100-av1.mkv"), syntheticMP4("av01", 1920, 1080, 7208, 2), 0o600)
	_ = os.WriteFile(filepath.Join(root, "ENC-100-C.mp4"), syntheticMP4("hvc1", 1920, 1080, 7200, 3), 0o600)
	// Distinct cuts / durations -> 4 separate additional editions (total 5).
	_ = os.WriteFile(filepath.Join(root, "ENC-100-UC.mp4"), syntheticMP4("avc1", 1920, 1080, 7200, 4), 0o600)
	_ = os.WriteFile(filepath.Join(root, "ENC-100-DC.mp4"), syntheticMP4("avc1", 1920, 1080, 7200, 5), 0o600)
	_ = os.WriteFile(filepath.Join(root, "ENC-100-VR.mp4"), syntheticMP4("avc1", 3840, 2160, 7200, 6), 0o600)
	_ = os.WriteFile(filepath.Join(root, "ENC-100-short.mp4"), syntheticMP4("avc1", 1920, 1080, 120, 7), 0o600)

	// Multi-part XX-1234565-1 vs -2 -> distinct PartNumber slots in 1 CutSegmented edition.
	_ = os.WriteFile(filepath.Join(root, "XX-1234565-1.mp4"), syntheticMP4("avc1", 1920, 1080, 3600, 8), 0o600)
	_ = os.WriteFile(filepath.Join(root, "XX-1234565-2.mp4"), syntheticMP4("avc1", 1920, 1080, 3600, 9), 0o600)

	// Codeless local re-encode unification.
	_ = os.WriteFile(filepath.Join(root, "Summer_Vacation_2026_1080p_x264.mp4"), syntheticMP4("avc1", 1920, 1080, 1800, 10), 0o600)
	_ = os.WriteFile(filepath.Join(root, "Summer_Vacation_2026_av1.mkv"), syntheticMP4("av01", 1920, 1080, 1803, 11), 0o600)

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}

	midEnc, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ENC-100")
	eds, _ := st.ListEditions(ctx, midEnc)
	if len(eds) != 5 {
		t.Fatalf("ENC-100 editions = %d (%+v), want 5", len(eds), eds)
	}
	cutKinds := map[string]int{}
	for _, ed := range eds {
		cutKinds[ed.CutKind]++
	}
	if cutKinds[identity.CutStandard] != 2 || cutKinds[identity.CutUncut] != 1 || cutKinds[identity.CutDirectorsCut] != 1 || cutKinds[identity.CutOther] != 1 {
		t.Fatalf("ENC-100 cutKinds = %+v, want std=2 uncut=1 dc=1 other=1", cutKinds)
	}
	encFiles, _ := st.ListMediaFiles(ctx, midEnc)
	edByName := map[string]identity.EditionID{}
	for _, f := range encFiles {
		edByName[filepath.Base(f.RelPath)] = f.EditionID
	}
	if edByName["ENC-100-h264.mp4"] != edByName["ENC-100-av1.mkv"] || edByName["ENC-100-h264.mp4"] != edByName["ENC-100-C.mp4"] {
		t.Fatalf("same-cut re-encodes did not unify into one edition: %+v", edByName)
	}
	for _, other := range []string{"ENC-100-UC.mp4", "ENC-100-DC.mp4", "ENC-100-VR.mp4", "ENC-100-short.mp4"} {
		if edByName[other] == edByName["ENC-100-h264.mp4"] {
			t.Fatalf("%s falsely merged with standard edition", other)
		}
	}

	midXX, _ := identity.MediaIDForCode(identity.NamespaceStandard, "XX-1234565")
	xxFiles, _ := st.ListMediaFiles(ctx, midXX)
	if len(xxFiles) != 2 || xxFiles[0].PartNumber == xxFiles[1].PartNumber || xxFiles[0].EditionID != xxFiles[1].EditionID {
		t.Fatalf("XX-1234565 parts = %+v, want 2 distinct parts in 1 segmented edition", xxFiles)
	}
	parts := map[int]bool{xxFiles[0].PartNumber: true, xxFiles[1].PartNumber: true}
	if !parts[1] || !parts[2] {
		t.Fatalf("XX-1234565 part numbers = %+v, want {1, 2}", parts)
	}

	// Codeless local re-encodes share Work + Edition.
	allFiles, _ := st.ListLibraryRootFiles(ctx, lib.LibraryID, root)
	var locA, locB identity.MediaFile
	for _, f := range allFiles {
		if f.RelPath == "Summer_Vacation_2026_1080p_x264.mp4" {
			locA = f
		} else if f.RelPath == "Summer_Vacation_2026_av1.mkv" {
			locB = f
		}
	}
	if locA.MediaID == "" || locA.MediaID != locB.MediaID || locA.EditionID != locB.EditionID {
		t.Fatalf("codeless re-encodes did not unify: locA=%+v locB=%+v", locA, locB)
	}

	// Preserve DerivedFromSHA256 / DerivedFromSyncFileID across mtime-touch rescan;
	// clear them when bytes are replaced externally.
	var av1File identity.MediaFile
	for _, f := range encFiles {
		if f.RelPath == "ENC-100-av1.mkv" {
			av1File = f
			break
		}
	}
	wantSHA := strings.Repeat("a", 64)
	wantSyncID := "orig-sync-id-1234"
	if err := st.SetMediaFileDerivedLineage(ctx, av1File.FileID, wantSHA, wantSyncID); err != nil {
		t.Fatal(err)
	}
	av1Path := filepath.Join(root, "ENC-100-av1.mkv")
	future := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(av1Path, future, future)
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	gotSHA, gotSyncID, err := st.GetMediaFileDerivedLineage(ctx, av1File.FileID)
	if err != nil || gotSHA != wantSHA || gotSyncID != wantSyncID {
		t.Fatalf("derived lineage lost on mtime-touch rescan: (%q, %q) err=%v", gotSHA, gotSyncID, err)
	}

	// External byte replacement (same timeline 7208s, different salt) clears derived lineage.
	_ = os.WriteFile(av1Path, syntheticMP4("av01", 1920, 1080, 7208, 99), 0o600)
	future2 := future.Add(5 * time.Second)
	_ = os.Chtimes(av1Path, future2, future2)
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	gotSHA, gotSyncID, err = st.GetMediaFileDerivedLineage(ctx, av1File.FileID)
	if err != nil || gotSHA != "" || gotSyncID != "" {
		t.Fatalf("derived lineage not cleared on external byte replacement: (%q, %q) err=%v", gotSHA, gotSyncID, err)
	}
}

func TestScannerUncensoredLeakParentFolderAndReidentify(t *testing.T) {
	ctx := context.Background()
	now := func() time.Time { return time.Unix(1700000000, 0).UTC() }
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := t.TempDir()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{root}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Parent folder carries code + Uncensored Leak while basename is generic.
	subDir := filepath.Join(root, "MOMO-321-Uncensored Leak")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "video.mp4"), syntheticMP4("avc1", 1920, 1080, 600, 1), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Previously-unmatched local work for a file whose code is now recognized (MKBD-S123.mp4).
	mkbdPath := filepath.Join(root, "MKBD-S123.mp4")
	if err := os.WriteFile(mkbdPath, syntheticMP4("avc1", 1920, 1080, 600, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(mkbdPath)
	oldLocalID := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: oldLocalID, Namespace: identity.NamespaceLocal, Title: "MKBD-S123", Source: storage.SourceImport})
	oldEd, _ := st.AddEdition(ctx, identity.Edition{MediaID: oldLocalID, Label: "Original", CutKind: identity.CutStandard})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: oldLocalID, EditionID: oldEd.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "MKBD-S123.mp4", SizeBytes: fi.Size(), MtimeNs: fi.ModTime().UnixNano(), Available: true,
	})
	_, _ = st.UpsertLocalCatalogEntry(ctx, oldLocalID, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1)

	if _, err := ScanLibraryWithOptions(ctx, st, lib, ScanOptions{ComputeFullHash: false}); err != nil {
		t.Fatalf("ScanLibraryWithOptions: %v", err)
	}

	momoID, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-321")
	eds, err := st.ListEditions(ctx, momoID)
	if err != nil || len(eds) != 1 || eds[0].Label != "Uncensored Leak" || eds[0].CutKind != identity.CutUncut {
		t.Fatalf("MOMO-321 editions = %+v err=%v, want 1 Uncensored Leak/uncut edition", eds, err)
	}

	mkbdID, _ := identity.MediaIDForCode(identity.NamespaceUncensored, "MKBD-S123")
	mkbdFiles, err := st.ListMediaFiles(ctx, mkbdID)
	if err != nil || len(mkbdFiles) != 1 || !mkbdFiles[0].Available {
		t.Fatalf("expected MKBD-S123 re-identified under deterministic MediaID, got files=%+v err=%v", mkbdFiles, err)
	}
	if oldFiles, _ := st.ListMediaFiles(ctx, oldLocalID); len(oldFiles) != 0 {
		t.Fatalf("expected old local MediaID files retired, got %+v", oldFiles)
	}
}
