package momo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/nfo"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestSidecarMigrationOnFirstApplyAndAutoWriteback(t *testing.T) {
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
		Name:         "Main",
		Roots:        []string{libDir},
		Mode:         storage.ModeIndexOnly,
		PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}

	jpgBytes := []byte("\xff\xd8\xff\xe0synthetic-jpeg-cover-bytes-v1")
	coverName := "cover-momo-501.jpg"
	cacheCover := filepath.Join(st.AssetsDir(), coverName)
	if err := os.WriteFile(cacheCover, jpgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	mid := mustCodeID(t, "MOMO-501")
	if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceStandard, Code: "MOMO-501",
		Title: "Initial Title", CoverAsset: coverName, Source: storage.SourceUser,
	}); err != nil {
		t.Fatal(err)
	}
	ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
	if err != nil {
		t.Fatal(err)
	}
	addSynthVideoFile(t, st, libDir, "MOMO-501.mp4", []byte("video-payload-501"), identity.MediaFile{
		MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
	})

	// 1. Toggling to ModeOrganize, previewing, and editing BEFORE clicking Apply
	// must NOT confirm organize mode, write sidecars, or remove assets/ copy.
	lib, err = n.UpdateLibraryPolicy(ctx, lib.LibraryID, storage.ModeOrganize, "{Code}/{Code}.{Ext}", false)
	if err != nil {
		t.Fatal(err)
	}
	if lib.OrganizeConfirmed || lib.SidecarsInLibrary() {
		t.Fatalf("expected OrganizeConfirmed=false before explicit Apply, got %+v", lib)
	}
	plan, err := n.PlanLibraryOrganize(ctx, lib.LibraryID, "")
	if err != nil || plan.ReadyCount != 1 {
		t.Fatalf("PlanLibraryOrganize = %+v err=%v", plan, err)
	}
	if _, err := n.EditWorkMetadata(ctx, mid, EditWorkInput{Title: "Preview Edit"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(libDir, "MOMO-501.nfo")); !os.IsNotExist(err) {
		t.Fatalf("NFO must not be written before Apply; err=%v", err)
	}
	if _, err := os.Stat(cacheCover); err != nil {
		t.Fatalf("assets/ cover must remain before Apply; err=%v", err)
	}

	// 2. First explicit Apply moves the video, sets OrganizeConfirmed=true,
	// writes verified NFO + poster, and deletes <dataDir>/assets/ copy.
	batch, err := n.ApplyLibraryOrganizePlan(ctx, plan)
	if err != nil || batch.MovedCount != 1 || batch.FailedCount != 0 {
		t.Fatalf("ApplyLibraryOrganizePlan = %+v err=%v", batch, err)
	}
	lib, err = st.GetLibrary(ctx, lib.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	if !lib.SidecarsInLibrary() {
		t.Fatalf("expected SidecarsInLibrary()=true after first successful Apply")
	}

	dstDir := filepath.Join(libDir, "MOMO-501")
	dstNFO := filepath.Join(dstDir, "MOMO-501.nfo")
	dstCover := filepath.Join(dstDir, "MOMO-501-poster.jpg")
	meta, err := nfo.ReadFile(dstNFO)
	if err != nil {
		t.Fatalf("expected migrated NFO at %s: %v", dstNFO, err)
	}
	if meta.Title != "Preview Edit" || meta.Code != "MOMO-501" {
		t.Fatalf("unexpected NFO metadata: %+v", meta)
	}
	gotCover, err := os.ReadFile(dstCover)
	if err != nil || !bytes.Equal(gotCover, jpgBytes) {
		t.Fatalf("expected migrated cover matching bytes at %s: err=%v", dstCover, err)
	}
	if _, err := os.Stat(cacheCover); !os.IsNotExist(err) {
		t.Fatalf("expected assets/ cover deleted after verified migration; err=%v", err)
	}

	// 3. CoverAssetPath resolves the moved cover seamlessly; peer-* never falls back.
	resolved, err := n.CoverAssetPath(coverName)
	if err != nil {
		t.Fatalf("CoverAssetPath(%q): %v", coverName, err)
	}
	if !samePath(resolved, dstCover) {
		t.Fatalf("CoverAssetPath = %q, want %q", resolved, dstCover)
	}
	if _, err := n.CoverAssetPath("peer-abc-def.img"); err == nil {
		t.Fatal("expected peer-* asset name not to resolve into library roots")
	}

	// 4. Single-library metadata snapshot export still includes the migrated cover.
	bundlePath := filepath.Join(t.TempDir(), "snap.tar.gz")
	if _, err := n.ExportMetadataBundle(ctx, lib.LibraryID, bundlePath, false, "", true); err != nil {
		t.Fatalf("ExportMetadataBundle: %v", err)
	}
	if !tarContainsFile(t, bundlePath, "assets/"+coverName, jpgBytes) {
		t.Fatalf("expected exported bundle to contain assets/%s", coverName)
	}

	// 5. Rescanning the organized library must NOT copy the poster back into assets/.
	if _, err := n.ScanLibrary(ctx, lib.LibraryID); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(st.AssetsDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected assets/ to stay empty after rescan of organized library, got %d entries", len(entries))
	}

	// 6. Auto-writeback on EditWorkMetadata updates NFO on disk.
	if _, err := n.EditWorkMetadata(ctx, mid, EditWorkInput{Title: "Updated After Apply"}); err != nil {
		t.Fatal(err)
	}
	meta2, err := nfo.ReadFile(dstNFO)
	if err != nil || meta2.Title != "Updated After Apply" {
		t.Fatalf("expected auto-updated NFO title, got %+v err=%v", meta2, err)
	}

	// 7. Replacing cover with a new .png replaces stale -poster.jpg and prunes assets/.
	pngBytes := []byte("\x89PNG\r\n\x1a\nsynthetic-png-cover-v2")
	pngName := "cover-momo-501.png"
	pngCache := filepath.Join(st.AssetsDir(), pngName)
	if err := os.WriteFile(pngCache, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, CoverAsset: pngName, Source: storage.SourceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if ok, err := n.SyncWorkSidecars(ctx, mid); err != nil || !ok {
		t.Fatalf("SyncWorkSidecars png = (%v, %v)", ok, err)
	}
	dstPNG := filepath.Join(dstDir, "MOMO-501-poster.png")
	if got, err := os.ReadFile(dstPNG); err != nil || !bytes.Equal(got, pngBytes) {
		t.Fatalf("expected new png poster at %s: err=%v", dstPNG, err)
	}
	if _, err := os.Stat(dstCover); !os.IsNotExist(err) {
		t.Fatalf("expected stale -poster.jpg removed; err=%v", err)
	}
	if _, err := os.Stat(pngCache); !os.IsNotExist(err) {
		t.Fatalf("expected new png removed from assets/ after verification; err=%v", err)
	}
	if gotPath, err := n.CoverAssetPath(pngName); err != nil || !samePath(gotPath, dstPNG) {
		t.Fatalf("CoverAssetPath(png) = (%q, %v), want %q", gotPath, err, dstPNG)
	}

	// 8. Switching back to index_only clears OrganizeConfirmed, pauses writeback,
	// and keeps the already-migrated cover readable via CoverAssetPath.
	lib, err = n.UpdateLibraryPolicy(ctx, lib.LibraryID, storage.ModeIndexOnly, "{Code}/{Code}.{Ext}", false)
	if err != nil {
		t.Fatal(err)
	}
	if lib.OrganizeConfirmed {
		t.Fatal("expected OrganizeConfirmed cleared when switching back to index_only")
	}
	if _, err := n.EditWorkMetadata(ctx, mid, EditWorkInput{Title: "Index Only Edit"}); err != nil {
		t.Fatal(err)
	}
	meta3, err := nfo.ReadFile(dstNFO)
	if err != nil || meta3.Title != "Updated After Apply" {
		t.Fatalf("expected NFO untouched in index_only mode, got %+v err=%v", meta3, err)
	}
	if gotPath, err := n.CoverAssetPath(pngName); err != nil || !samePath(gotPath, dstPNG) {
		t.Fatalf("expected CoverAssetPath still works after switching to index_only: (%q, %v)", gotPath, err)
	}
}

func TestSidecarPruneGuardsSharedAndFailedWrites(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	orgDir := t.TempDir()
	idxDir := t.TempDir()

	n, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	st := n.Store()

	orgLib, _ := st.CreateLibrary(ctx, storage.Library{Name: "Org", Roots: []string{orgDir}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}"})
	idxLib, _ := st.CreateLibrary(ctx, storage.Library{Name: "Idx", Roots: []string{idxDir}, Mode: storage.ModeIndexOnly, PathTemplate: "{Code}/{Code}.{Ext}"})

	// Shared cover referenced by a work in orgLib AND a work in idxLib: must stay in assets/.
	sharedName := "shared-cover.jpg"
	sharedBytes := []byte("\xff\xd8\xffshared-bytes")
	sharedCache := filepath.Join(st.AssetsDir(), sharedName)
	if err := os.WriteFile(sharedCache, sharedBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	mOrg := mustCodeID(t, "MOMO-601")
	mIdx := mustCodeID(t, "MOMO-602")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mOrg, Namespace: identity.NamespaceStandard, Code: "MOMO-601", CoverAsset: sharedName, Source: storage.SourceUser})
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mIdx, Namespace: identity.NamespaceStandard, Code: "MOMO-602", CoverAsset: sharedName, Source: storage.SourceUser})
	edO, _ := st.AddEdition(ctx, identity.Edition{MediaID: mOrg, Label: "Original", CutKind: identity.CutStandard})
	edI, _ := st.AddEdition(ctx, identity.Edition{MediaID: mIdx, Label: "Original", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, orgDir, "MOMO-601.mp4", []byte("vid-601"), identity.MediaFile{MediaID: mOrg, EditionID: edO.EditionID, LibraryID: orgLib.LibraryID})
	addSynthVideoFile(t, st, idxDir, "MOMO-602.mp4", []byte("vid-602"), identity.MediaFile{MediaID: mIdx, EditionID: edI.EditionID, LibraryID: idxLib.LibraryID})

	// Two works in the same orgLib sharing a second cover: both written before prune.
	sameName := "same-lib-shared.jpg"
	sameBytes := []byte("\xff\xd8\xffsame-lib-bytes")
	sameCache := filepath.Join(st.AssetsDir(), sameName)
	if err := os.WriteFile(sameCache, sameBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	mS1 := mustCodeID(t, "MOMO-603")
	mS2 := mustCodeID(t, "MOMO-604")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mS1, Namespace: identity.NamespaceStandard, Code: "MOMO-603", CoverAsset: sameName, Source: storage.SourceUser})
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mS2, Namespace: identity.NamespaceStandard, Code: "MOMO-604", CoverAsset: sameName, Source: storage.SourceUser})
	edS1, _ := st.AddEdition(ctx, identity.Edition{MediaID: mS1, Label: "Original", CutKind: identity.CutStandard})
	edS2, _ := st.AddEdition(ctx, identity.Edition{MediaID: mS2, Label: "Original", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, orgDir, "MOMO-603.mp4", []byte("vid-603"), identity.MediaFile{MediaID: mS1, EditionID: edS1.EditionID, LibraryID: orgLib.LibraryID})
	addSynthVideoFile(t, st, orgDir, "MOMO-604.mp4", []byte("vid-604"), identity.MediaFile{MediaID: mS2, EditionID: edS2.EditionID, LibraryID: orgLib.LibraryID})

	// Failed cover write: occupy destination poster path with a directory -> assets/ copy preserved.
	failName := "fail-cover.jpg"
	failCache := filepath.Join(st.AssetsDir(), failName)
	if err := os.WriteFile(failCache, []byte("\xff\xd8\xfffail-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	mFail := mustCodeID(t, "MOMO-605")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mFail, Namespace: identity.NamespaceStandard, Code: "MOMO-605", CoverAsset: failName, Source: storage.SourceUser})
	edF, _ := st.AddEdition(ctx, identity.Edition{MediaID: mFail, Label: "Original", CutKind: identity.CutStandard})
	addSynthVideoFile(t, st, orgDir, "MOMO-605/MOMO-605.mp4", []byte("vid-605"), identity.MediaFile{MediaID: mFail, EditionID: edF.EditionID, LibraryID: orgLib.LibraryID})
	if err := os.MkdirAll(filepath.Join(orgDir, "MOMO-605", "MOMO-605-poster.jpg"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := n.ApplyLibraryOrganize(ctx, orgLib.LibraryID, ""); err != nil {
		t.Fatal(err)
	}

	// Shared cover copied to orgLib, but cache kept because idxLib still references it.
	if _, err := os.Stat(filepath.Join(orgDir, "MOMO-601", "MOMO-601-poster.jpg")); err != nil {
		t.Fatalf("expected shared cover copied to orgLib: %v", err)
	}
	if _, err := os.Stat(sharedCache); err != nil {
		t.Fatalf("shared cover cache must stay while idxLib references it: %v", err)
	}

	// Same-lib shared cover copied to BOTH works, then cache removed.
	for _, code := range []string{"MOMO-603", "MOMO-604"} {
		if _, err := os.Stat(filepath.Join(orgDir, code, code+"-poster.jpg")); err != nil {
			t.Fatalf("expected same-lib shared cover for %s: %v", code, err)
		}
	}
	if _, err := os.Stat(sameCache); !os.IsNotExist(err) {
		t.Fatalf("expected same-lib shared cover pruned after both works verified: err=%v", err)
	}

	// Failed write preserved cache copy.
	if _, err := os.Stat(failCache); err != nil {
		t.Fatalf("expected fail-cover kept in assets/ when destination is blocked: %v", err)
	}

	// Once idxLib also formally enters organize mode and applies, sharedCache is pruned.
	if _, err := n.UpdateLibraryPolicy(ctx, idxLib.LibraryID, storage.ModeOrganize, "{Code}/{Code}.{Ext}", false); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ApplyLibraryOrganize(ctx, idxLib.LibraryID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(idxDir, "MOMO-602", "MOMO-602-poster.jpg")); err != nil {
		t.Fatalf("expected shared cover copied to idxLib: %v", err)
	}
	if _, err := os.Stat(sharedCache); !os.IsNotExist(err) {
		t.Fatalf("expected shared cover pruned once all referencing libraries are confirmed: err=%v", err)
	}
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 == nil && err2 == nil {
		return ra == rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func tarContainsFile(t *testing.T, archivePath, target string, want []byte) bool {
	t.Helper()
	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Name == target {
			data, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return bytes.Equal(data, want)
		}
	}
}
