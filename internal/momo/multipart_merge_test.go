package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestReassignAndConsolidateMultiPartWithExternalIdentityTrigger(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	libDir := t.TempDir()
	p1Path := filepath.Join(libDir, "MOMO-555-1.mp4")
	p2Path := filepath.Join(libDir, "MOMO-555-2.mp4")
	p3Path := filepath.Join(libDir, "MOMO-555-3.mp4")
	if err := os.WriteFile(p1Path, []byte("part-one-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2Path, []byte("part-two-bytes-longer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p3Path, []byte("part-three-bytes-extra"), 0o600); err != nil {
		t.Fatal(err)
	}
	fi1, _ := os.Stat(p1Path)
	fi2, _ := os.Stat(p2Path)
	fi3, _ := os.Stat(p3Path)

	// Bootstrap config + store directly to simulate a pre-fix DB where three
	// parts of the same code were left on separate random local MediaIDs:
	//  - part 1: uncoded, with Peach external_identity carrying edition_id != ''
	//            (used to trip trg_ext_id_edition_upd!) and saved progress 45:51.
	//  - part 2: drifted non-canonical random ID already stamped with code "MOMO-555".
	//  - part 3: uncoded with part_number = 0.
	n0, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := n0.Store()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "TestLib", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	m1 := identity.NewLocalMediaID()
	m2 := identity.NewLocalMediaID()
	m3 := identity.NewLocalMediaID()

	_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: m1, Namespace: identity.NamespaceLocal, Title: "Harbor Part One", Source: storage.SourceImport,
	})
	if err != nil {
		t.Fatal(err)
	}
	ed1, err := st.AddEdition(ctx, identity.Edition{
		MediaID: m1, Label: "Original", CutKind: identity.CutStandard, DurationMs: 3_599_000, PartCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: m1, EditionID: ed1.EditionID, LibraryID: lib.LibraryID,
		RootPath: libDir, RelPath: "MOMO-555-1.mp4", SizeBytes: fi1.Size(), MtimeNs: fi1.ModTime().UnixNano(),
		PartNumber: 1, Available: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertExternalIdentity(ctx, "peach", "default", "peach-momo-555", m1, ed1.EditionID, 1.0, `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordEditionProgress(ctx, m1, ed1.EditionID, 2_751_000, 3_599_000, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLocalCatalogEntry(ctx, m1, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1); err != nil {
		t.Fatal(err)
	}

	_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: m2, Namespace: identity.NamespaceStandard, Code: "MOMO-555", Title: "Harbor Part Two", Synopsis: "Saved synopsis", Source: storage.SourceImport,
	})
	if err != nil {
		t.Fatal(err)
	}
	ed2, err := st.AddEdition(ctx, identity.Edition{
		MediaID: m2, Label: "Original", CutKind: identity.CutStandard, DurationMs: 3_400_000, PartCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: m2, EditionID: ed2.EditionID, LibraryID: lib.LibraryID,
		RootPath: libDir, RelPath: "MOMO-555-2.mp4", SizeBytes: fi2.Size(), MtimeNs: fi2.ModTime().UnixNano(),
		PartNumber: 2, Available: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLocalCatalogEntry(ctx, m2, lib.LibraryID, identity.NamespaceStandard, "MOMO-555", storage.AvailabilityAvailable, 1); err != nil {
		t.Fatal(err)
	}

	_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: m3, Namespace: identity.NamespaceLocal, Title: "", Source: storage.SourceImport,
	})
	if err != nil {
		t.Fatal(err)
	}
	ed3, err := st.AddEdition(ctx, identity.Edition{
		MediaID: m3, Label: "Original", CutKind: identity.CutStandard, DurationMs: 3_100_000, PartCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: m3, EditionID: ed3.EditionID, LibraryID: lib.LibraryID,
		RootPath: libDir, RelPath: "MOMO-555-3.mp4", SizeBytes: fi3.Size(), MtimeNs: fi3.ModTime().UnixNano(),
		PartNumber: 0, Available: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLocalCatalogEntry(ctx, m3, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1); err != nil {
		t.Fatal(err)
	}

	// Reopen node: startup must re-identify, canonicalize, and consolidate into 1 work & 1 segmented edition.
	if err := n0.Close(); err != nil {
		t.Fatal(err)
	}
	n1, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n1.Close()

	wantMID, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-555")
	page, err := n1.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "local", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].MediaID != wantMID {
		t.Fatalf("expected 1 canonical work %s after reopen, got total=%d items=%+v", wantMID, page.Total, page.Items)
	}
	if page.Items[0].PartCount != 3 {
		t.Fatalf("expected PartCount=3 on CatalogSummary, got %d", page.Items[0].PartCount)
	}

	det, err := n1.GetWorkDetail(ctx, wantMID)
	if err != nil {
		t.Fatal(err)
	}
	if det.Work.Synopsis != "Saved synopsis" {
		t.Fatalf("expected merged synopsis preserved, got %q", det.Work.Synopsis)
	}
	if len(det.Editions) != 1 {
		t.Fatalf("expected 1 consolidated segmented edition, got %d: %+v", len(det.Editions), det.Editions)
	}
	if det.Editions[0].Edition.CutKind != identity.CutSegmented || det.Editions[0].Edition.PartCount != 3 {
		t.Fatalf("expected CutSegmented PartCount=3, got %+v", det.Editions[0].Edition)
	}
	if det.Editions[0].Progress.PositionMs != 2_751_000 {
		t.Fatalf("expected preserved progress 2751000ms, got %+v", det.Editions[0].Progress)
	}
	if len(det.Files) != 3 {
		t.Fatalf("expected 3 media files preserved, got %d", len(det.Files))
	}
	seenParts := map[int]bool{}
	for _, f := range det.Files {
		if f.EditionID != det.Editions[0].Edition.EditionID {
			t.Fatalf("file %s still on stale edition %s", f.RelPath, f.EditionID)
		}
		seenParts[f.PartNumber] = true
	}
	if !seenParts[1] || !seenParts[2] || !seenParts[3] {
		t.Fatalf("expected parts 1,2,3; got %+v", seenParts)
	}

	// Playback candidates must carry PartNumber and SizeBytes.
	cands, err := n1.ResolvePlaybackSources(ctx, wantMID, det.Editions[0].Edition.EditionID, resolver.PolicyBestOverall)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 3 {
		t.Fatalf("expected 3 playback candidates, got %d", len(cands))
	}
	candParts := map[int]bool{}
	for _, c := range cands {
		if c.SizeBytes <= 0 {
			t.Fatalf("expected positive SizeBytes on candidate %+v", c)
		}
		candParts[c.PartNumber] = true
	}
	if !candParts[1] || !candParts[2] || !candParts[3] {
		t.Fatalf("expected candidate parts 1,2,3; got %+v", candParts)
	}
}

func TestScannerLockedCodeNeverStampsNonCanonicalIDAndMergeWorks(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	libDir := t.TempDir()
	fLocked := filepath.Join(libDir, "SORA-777.mp4")
	fLoc1 := filepath.Join(libDir, "custom-clip-alpha.mp4")
	fLoc2 := filepath.Join(libDir, "custom-clip-beta.mp4")
	for p, body := range map[string]string{
		fLocked: "locked-content",
		fLoc1:   "alpha-content",
		fLoc2:   "beta-content",
	} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	n, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	st := n.Store()
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "TestLib", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// Seed a local work whose "code" field is locked empty, then trigger slow-path scan via mtime mismatch.
	lockedMID := identity.NewLocalMediaID()
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: lockedMID, Namespace: identity.NamespaceLocal, Title: "Keep Uncoded", Source: storage.SourceUser})
	_ = st.SetFieldLock(ctx, lockedMID, "code", true)
	ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: lockedMID, Label: "Original", CutKind: identity.CutStandard})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: lockedMID, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
		RootPath: libDir, RelPath: "SORA-777.mp4", SizeBytes: int64(len("locked-content")),
		MtimeNs: time.Now().Add(-time.Hour).UnixNano(), Available: true,
	})
	_, _ = st.UpsertLocalCatalogEntry(ctx, lockedMID, lib.LibraryID, identity.NamespaceLocal, "", storage.AvailabilityAvailable, 1)

	if _, err := n.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	w, err := st.GetWork(ctx, lockedMID)
	if err != nil {
		t.Fatalf("locked work unexpectedly removed: %v", err)
	}
	if w.Code != "" {
		t.Fatalf("scanner stamped code %q onto locked non-canonical MediaID", w.Code)
	}

	// Merge the two local works into one without deleting disk files.
	page, err := n.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "local", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	var locIDs []identity.MediaID
	for _, it := range page.Items {
		if it.MediaID != lockedMID {
			locIDs = append(locIDs, it.MediaID)
		}
	}
	if len(locIDs) != 2 {
		t.Fatalf("expected 2 uncoded local works, got %d", len(locIDs))
	}
	mergedID, err := n.MergeWorks(ctx, locIDs[0], locIDs)
	if err != nil {
		t.Fatal(err)
	}
	files, err := st.ListMediaFiles(ctx, mergedID)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 files after MergeWorks, got %d err=%v", len(files), err)
	}
	if _, err := os.Stat(fLoc1); err != nil {
		t.Fatalf("MergeWorks deleted %s", fLoc1)
	}
	if _, err := os.Stat(fLoc2); err != nil {
		t.Fatalf("MergeWorks deleted %s", fLoc2)
	}
}
