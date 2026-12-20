package testscanner

import (
	"context"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/nfo"
	"github.com/YuanZhe-99/MyGo-MediaCore/safefs"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestMacOSFilesystemUnicodeSpacesSymlinksAndOfflineRemount verifies APFS/macOS
// filesystem edge cases using isolated synthetic files:
//   - Unicode NFC / NFD filenames (Japanese dakuten and Latin accents)
//   - Chinese, Japanese, spaces, brackets, and special path characters
//   - Symlink escape protection for companion NFO and covers
//   - Finder/external sidecar edit detection on rescan
//   - Offline volume retention and remount identity + progress recovery
//   - Case-insensitive vs case-sensitive filesystem behavior probe
func TestMacOSFilesystemUnicodeSpacesSymlinksAndOfflineRemount(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	// 1. Chinese, Japanese, spaces, brackets, and special characters + folder NFO fallback.
	subDir := filepath.Join(root, "合成 媒体库", "MOMO-301 [特別版 & テスト]")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	vidCJK := filepath.Join(subDir, "MOMO-301 清晨的海岸 (星屑の記憶).mp4")
	if err := os.WriteFile(vidCJK, syntheticMP4("avc1", 1920, 1080, 180, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	nfoCJK := filepath.Join(subDir, "MOMO-301 [特別版 & テスト].nfo")
	if err := os.WriteFile(nfoCJK, []byte(`<?xml version="1.0" encoding="utf-8"?>
<movie>
  <title>清晨的海岸 · 星屑の記憶</title>
  <originaltitle>Coastal Morning</originaltitle>
  <studio>合成工房</studio>
</movie>`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Unicode NFC vs NFD (Japanese が U+304C vs か + U+3099; é U+00E9 vs e + U+0301).
	nfdDir := filepath.Join(root, "NFD-102")
	if err := os.MkdirAll(nfdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nfdName := "NFD-102 か\u3099 e\u0301.mp4" // decomposed NFD
	nfcNFO := "NFD-102 が é.nfo"              // composed NFC
	if err := os.WriteFile(filepath.Join(nfdDir, nfdName), syntheticMP4("hvc1", 1920, 1080, 240, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nfdDir, nfcNFO), []byte(`<?xml version="1.0" encoding="utf-8"?>
<movie><title>NFC-NFD Match</title></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Symlink escape protection: companion NFO pointing outside libraryRoot must be rejected.
	outsideDir := t.TempDir()
	outsideSecret := filepath.Join(outsideDir, "outside.nfo")
	if err := os.WriteFile(outsideSecret, []byte(`<?xml version="1.0"?><movie><title>ESCAPED SECRET</title></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	symDir := filepath.Join(root, "SYM-404")
	if err := os.MkdirAll(symDir, 0o755); err != nil {
		t.Fatal(err)
	}
	symVid := filepath.Join(symDir, "SYM-404.mp4")
	if err := os.WriteFile(symVid, syntheticMP4("avc1", 1280, 720, 90, 3), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideSecret, filepath.Join(symDir, "SYM-404.nfo")); err != nil && runtime.GOOS != "windows" {
		t.Fatalf("symlink: %v", err)
	}
	if got := nfo.FindCompanionNFO(symVid, root); got != "" {
		t.Fatalf("symlinked companion NFO escaped library root: got %q, want empty", got)
	}
	if _, err := safefs.PathWithinRoot(root, filepath.Join(symDir, "SYM-404.nfo")); err == nil {
		t.Fatal("safefs.PathWithinRoot allowed symlink pointing outside library root")
	}

	// Scan initial library.
	rep, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("initial ScanLibrary: %v", err)
	}
	if rep.ScannedFiles != 3 {
		t.Fatalf("ScannedFiles = %d, want 3", rep.ScannedFiles)
	}

	midCJK, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-301")
	wCJK, err := st.GetWork(ctx, midCJK)
	if err != nil {
		t.Fatalf("GetWork MOMO-301: %v", err)
	}
	if wCJK.Title != "清晨的海岸 · 星屑の記憶" || wCJK.TranslatedTitle != "Coastal Morning" {
		t.Fatalf("folder-level NFO fallback failed on CJK/spaces path: got %+v", wCJK)
	}

	midSym, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SYM-404")
	wSym, err := st.GetWork(ctx, midSym)
	if err != nil {
		t.Fatalf("GetWork SYM-404: %v", err)
	}
	if strings.Contains(wSym.Title, "ESCAPED SECRET") {
		t.Fatalf("symlinked outside NFO content leaked into Work title: %q", wSym.Title)
	}

	// Record playback progress and lock title before external sidecar edit & offline/remount test.
	filesCJK, _ := st.ListMediaFiles(ctx, midCJK)
	if len(filesCJK) != 1 {
		t.Fatalf("expected 1 file for MOMO-301, got %d", len(filesCJK))
	}
	origFileID := filesCJK[0].FileID
	origEdID := filesCJK[0].EditionID
	if _, err := st.RecordEditionProgress(ctx, midCJK, origEdID, 42_000, 180_000, false); err != nil {
		t.Fatal(err)
	}

	// 4. Finder/external NFO modification triggers rescan update while preserving FileID & EditionID.
	if err := os.WriteFile(nfoCJK, []byte(`<?xml version="1.0" encoding="utf-8"?>
<movie>
  <title>清晨的海岸 · 更新版</title>
  <studio>合成工房</studio>
</movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(nfoCJK, future, future)

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("rescan after NFO edit: %v", err)
	}
	wCJK2, _ := st.GetWork(ctx, midCJK)
	if wCJK2.Title != "清晨的海岸 · 更新版" {
		t.Fatalf("rescan did not pick up edited NFO title: got %q", wCJK2.Title)
	}
	filesCJK2, _ := st.ListMediaFiles(ctx, midCJK)
	if len(filesCJK2) != 1 || filesCJK2[0].FileID != origFileID || filesCJK2[0].EditionID != origEdID {
		t.Fatalf("rescan after NFO edit broke FileID/EditionID stability: got %+v", filesCJK2)
	}

	// 5. Simulated external/mounted volume going offline and remounting:
	// Move the entire root directory aside (simulating /Volumes/ExtMedia unmount).
	unmountedPath := root + ".unmounted"
	if err := os.Rename(root, unmountedPath); err != nil {
		t.Fatalf("simulate volume unmount: %v", err)
	}
	repOff, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("ScanLibrary while volume offline: %v", err)
	}
	if repOff.OfflineRoots != 1 {
		t.Fatalf("expected 1 offline root reported, got %d", repOff.OfflineRoots)
	}
	// Verify Work, Edition, File, and Progress are retained while offline (NOT deleted).
	if _, err := st.GetWork(ctx, midCJK); err != nil {
		t.Fatalf("Work deleted when volume went offline: %v", err)
	}
	if prog, err := st.GetEditionProgress(ctx, origEdID); err != nil || prog.PositionMs != 42_000 {
		t.Fatalf("progress lost while volume offline: %+v err=%v", prog, err)
	}

	// Remount the volume back to its original path and rescan.
	if err := os.Rename(unmountedPath, root); err != nil {
		t.Fatalf("simulate volume remount: %v", err)
	}
	repBack, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("ScanLibrary after remount: %v", err)
	}
	if repBack.OfflineRoots != 0 {
		t.Fatalf("remounted volume still marked offline: %d", repBack.OfflineRoots)
	}
	filesBack, _ := st.ListMediaFiles(ctx, midCJK)
	if len(filesBack) != 1 || filesBack[0].FileID != origFileID || filesBack[0].EditionID != origEdID || !filesBack[0].Available {
		t.Fatalf("remount did not recover original identity and availability: %+v", filesBack)
	}
	if prog, err := st.GetEditionProgress(ctx, origEdID); err != nil || prog.PositionMs != 42_000 {
		t.Fatalf("progress not preserved after remount: %+v err=%v", prog, err)
	}

	// 6. Case-insensitivity probe (APFS default is case-insensitive on macOS):
	// Verify re-scanning a case-only sibling probe never creates duplicate catalog works.
	caseDir := filepath.Join(root, "case-probe")
	if err := os.MkdirAll(caseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	upper := filepath.Join(caseDir, "CASE-777.mp4")
	lower := filepath.Join(caseDir, "case-777.mp4")
	if err := os.WriteFile(upper, syntheticMP4("avc1", 1280, 720, 60, 4), 0o600); err != nil {
		t.Fatal(err)
	}
	_, lowerStatErr := os.Stat(lower)
	caseInsensitive := lowerStatErr == nil
	if !caseInsensitive {
		// On case-sensitive filesystems, create a distinct-case file with different bytes too.
		if err := os.WriteFile(lower, syntheticMP4("avc1", 1280, 720, 75, 5), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatalf("ScanLibrary case probe: %v", err)
	}
	midCase, _ := identity.MediaIDForCode(identity.NamespaceStandard, "CASE-777")
	caseFiles, _ := st.ListMediaFiles(ctx, midCase)
	if caseInsensitive && len(caseFiles) != 1 {
		t.Fatalf("case-insensitive FS should index 1 file for CASE-777, got %d", len(caseFiles))
	}
	if !caseInsensitive && len(caseFiles) != 2 {
		t.Fatalf("case-sensitive FS should index 2 distinct files under CASE-777, got %d", len(caseFiles))
	}

	// Verify NFC/NFD work indexed cleanly with no duplicate entries.
	midNFD, _ := identity.MediaIDForCode(identity.NamespaceStandard, "NFD-102")
	nfdFiles, _ := st.ListMediaFiles(ctx, midNFD)
	if len(nfdFiles) != 1 {
		t.Fatalf("expected 1 file for NFD-102, got %d", len(nfdFiles))
	}
	// On APFS/HFS+ (macOS), NFC and NFD paths resolve to the same file, so companion NFO matched!
	if runtime.GOOS == "darwin" {
		wNFD, err := st.GetWork(ctx, midNFD)
		if err != nil {
			t.Fatalf("GetWork NFD-102: %v", err)
		}
		if wNFD.Title != "NFC-NFD Match" {
			t.Fatalf("on macOS APFS, NFC companion NFO should match NFD video filename; got title %q", wNFD.Title)
		}
	}
}

// TestMacOSOfflineRootDoesNotMarkOtherRootsUnavailable verifies that one
// unmounted external root in a multi-root library does not corrupt files on
// online roots.
func TestMacOSOfflineRootDoesNotMarkOtherRootsUnavailable(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 16, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rootA := filepath.Join(t.TempDir(), "internal-ssd")
	rootB := filepath.Join(t.TempDir(), "external-usb")
	_ = os.MkdirAll(rootA, 0o755)
	_ = os.MkdirAll(rootB, 0o755)

	_ = os.WriteFile(filepath.Join(rootA, "LOC-001.mp4"), syntheticMP4("avc1", 1920, 1080, 120, 1), 0o600)
	_ = os.WriteFile(filepath.Join(rootB, "EXT-002.mp4"), syntheticMP4("avc1", 1920, 1080, 120, 2), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "MultiRoot", Roots: []string{rootA, rootB}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}

	// Unmount external-usb only.
	if err := os.RemoveAll(rootB); err != nil {
		t.Fatal(err)
	}
	rep, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OfflineRoots != 1 {
		t.Fatalf("expected 1 offline root (%q), got %d", rootB, rep.OfflineRoots)
	}

	midA, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LOC-001")
	midB, _ := identity.MediaIDForCode(identity.NamespaceStandard, "EXT-002")
	fA, _ := st.ListMediaFiles(ctx, midA)
	fB, _ := st.ListMediaFiles(ctx, midB)
	if len(fA) != 1 || !fA[0].Available {
		t.Fatalf("online root file should remain available: %+v", fA)
	}
	if len(fB) != 1 || fB[0].Available {
		t.Fatalf("offline root file should remain indexed and marked unavailable: %+v", fB)
	}
}
