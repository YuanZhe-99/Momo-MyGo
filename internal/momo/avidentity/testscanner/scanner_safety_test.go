package testscanner

import (
	"context"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func openScannerTestStore(t *testing.T) (*storage.Store, storage.Library, string, func(time.Duration)) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root := filepath.Join(t.TempDir(), "lib")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "TestLib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	return st, lib, root, func(d time.Duration) { now = now.Add(d) }
}

func TestInPlaceReplacementDoesNotInheritProgress(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	p := filepath.Join(root, "REPL-001.mp4")
	if err := os.WriteFile(p, syntheticMP4("avc1", 1920, 1080, 600, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "REPL-001")
	files1, _ := st.ListMediaFiles(ctx, mid)
	if len(files1) != 1 {
		t.Fatalf("want 1 file, got %d", len(files1))
	}
	oldEd := files1[0].EditionID
	oldFile := files1[0].FileID
	if _, err := st.RecordEditionProgress(ctx, mid, oldEd, 520_000, 600_000, false); err != nil {
		t.Fatal(err)
	}

	// Replace the exact same path with a 120s cut (different bytes + duration).
	if err := os.WriteFile(p, syntheticMP4("avc1", 1920, 1080, 120, 9), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(p, future, future)

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	files2, _ := st.ListMediaFiles(ctx, mid)
	if len(files2) != 1 {
		t.Fatalf("want 1 active file after in-place replace, got %+v", files2)
	}
	if files2[0].FileID == oldFile {
		t.Fatal("in-place replacement with different timeline must receive a new FileID")
	}
	if files2[0].EditionID == oldEd {
		t.Fatal("in-place 600s->120s replacement must NOT stay on the old 600s edition")
	}
	newProg, _ := st.GetEditionProgress(ctx, files2[0].EditionID)
	if newProg.PositionMs != 0 {
		t.Fatalf("new 120s edition inherited stale 520s progress: %d", newProg.PositionMs)
	}
	oldProg, _ := st.GetEditionProgress(ctx, oldEd)
	if oldProg.PositionMs != 520_000 {
		t.Fatalf("old edition progress was lost: %d", oldProg.PositionMs)
	}
}

func TestUnknownDurationFilesDoNotBlindlyMerge(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	// Two unparseable/unknown-duration files sharing the same code with different bytes.
	if err := os.WriteFile(filepath.Join(root, "UNK-010-a.mkv"), []byte("unknown-payload-alpha-1111"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "UNK-010-b.mkv"), []byte("unknown-payload-beta-222222"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "UNK-010")
	eds, _ := st.ListEditions(ctx, mid)
	if len(eds) != 2 {
		t.Fatalf("two unknown-duration files with same code should stay in 2 distinct editions, got %d", len(eds))
	}
	revs, _ := st.ListReviewItems(ctx, "pending", 20)
	found := false
	for _, r := range revs {
		if r.MediaID == mid && r.Kind == "edition_unknown" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected edition_unknown review item, got %+v", revs)
	}
}

func TestDuplicateCopyBothPresentAndMultiPartSegmented(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	// Identical duplicate bytes at two live paths -> must keep both MediaFiles (no hijacking).
	payload := syntheticMP4("avc1", 1280, 720, 1800, 3)
	if err := os.WriteFile(filepath.Join(root, "DUP-005.mp4"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "copy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "copy", "DUP-005.mp4"), payload, 0o600); err != nil {
		t.Fatal(err)
	}

	// Multi-part CD1/CD2 -> single CutSegmented edition with distinct part numbers.
	if err := os.WriteFile(filepath.Join(root, "SEG-007-CD1.mp4"), syntheticMP4("avc1", 1920, 1080, 1500, 4), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "SEG-007-CD2.mp4"), syntheticMP4("avc1", 1920, 1080, 1600, 5), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	midDup, _ := identity.MediaIDForCode(identity.NamespaceStandard, "DUP-005")
	dupFiles, _ := st.ListMediaFiles(ctx, midDup)
	if len(dupFiles) != 2 || dupFiles[0].EditionID != dupFiles[1].EditionID {
		t.Fatalf("expected 2 separate MediaFiles in same edition for duplicate copies, got %+v", dupFiles)
	}

	midSeg, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SEG-007")
	segEds, _ := st.ListEditions(ctx, midSeg)
	if len(segEds) != 1 || segEds[0].CutKind != identity.CutSegmented {
		t.Fatalf("expected 1 CutSegmented edition for CD1/CD2, got %+v", segEds)
	}
	segFiles, _ := st.ListMediaFiles(ctx, midSeg)
	if len(segFiles) != 2 || segFiles[0].PartNumber == segFiles[1].PartNumber {
		t.Fatalf("expected 2 multi-part files with distinct PartNumber, got %+v", segFiles)
	}
}

func TestCoverAndNFOMtimeRefreshPreservesBackupOrigin(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)

	vid := filepath.Join(root, "ORI-008.mp4")
	if err := os.WriteFile(vid, syntheticMP4("avc1", 1920, 1080, 900, 7), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ORI-008")
	files, _ := st.ListMediaFiles(ctx, mid)
	f := files[0]
	f.OriginFileID = "remote-orig-42"
	f.OriginNodeID = identity.NewNodeID()
	f.FileRole = identity.FileRoleBackupCopy
	if _, err := st.AddMediaFile(ctx, f); err != nil {
		t.Fatal(err)
	}

	// Add a newer NFO + poster and re-scan.
	nfoPath := filepath.Join(root, "ORI-008.nfo")
	if err := os.WriteFile(nfoPath, []byte(`<movie><title>Updated Via NFO</title><uniqueid type="code">ORI-008</uniqueid></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	coverPath := filepath.Join(root, "ORI-008-poster.png")
	if err := os.WriteFile(coverPath, syntheticPNG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(10 * time.Second)
	_ = os.Chtimes(nfoPath, future, future)
	_ = os.Chtimes(coverPath, future, future)

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	w, _ := st.GetWork(ctx, mid)
	if w.Title != "Updated Via NFO" || w.CoverAsset == "" {
		t.Fatalf("expected updated NFO title & cover, got %+v", w)
	}
	after, _ := st.ListMediaFiles(ctx, mid)
	if len(after) != 1 || after[0].OriginFileID != "remote-orig-42" || after[0].FileRole != identity.FileRoleBackupCopy {
		t.Fatalf("rescan lost backup lineage: %+v", after)
	}
}

func TestRescanWithoutNFOPreservesExistingTitleAndProbeMetadata(t *testing.T) {
	ctx := context.Background()
	st, lib, root, _ := openScannerTestStore(t)
	mediaPath := filepath.Join(root, "PRV-009.mkv")
	if err := os.WriteFile(mediaPath, []byte("synthetic-unchanged-mkv-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "PRV-009")
	if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Title: "Curated Title Without NFO", Source: storage.SourceFetch,
	}); err != nil {
		t.Fatal(err)
	}
	files, _ := st.ListMediaFiles(ctx, mid)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	files[0].VideoCodec = "h264"
	files[0].AudioCodec = "aac"
	files[0].DurationMs = 95_000
	files[0].MtimeNs = 1 // force re-probe of unchanged bytes
	if _, err := st.AddMediaFile(ctx, files[0]); err != nil {
		t.Fatal(err)
	}

	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	w, _ := st.GetWork(ctx, mid)
	if w.Title != "Curated Title Without NFO" {
		t.Fatalf("rescan without NFO clobbered title: got %q", w.Title)
	}
	after, _ := st.ListMediaFiles(ctx, mid)
	if len(after) != 1 || after[0].VideoCodec != "h264" || after[0].AudioCodec != "aac" || after[0].DurationMs != 95_000 {
		t.Fatalf("rescan of unchanged file lost probe metadata: %+v", after)
	}
}
