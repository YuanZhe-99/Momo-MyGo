package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestMissingVsLibraryOfflineClassificationAndPrune(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	node, err := Open(ctx, dataDir, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer node.Close()
	st := node.Store()

	onlineRoot := filepath.Join(t.TempDir(), "online-lib")
	offlineRoot := filepath.Join(t.TempDir(), "offline-lib")
	if err := os.MkdirAll(onlineRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(offlineRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	libOn, err := st.CreateLibrary(ctx, storage.Library{Name: "Online", Roots: []string{onlineRoot}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	libOff, err := st.CreateLibrary(ctx, storage.Library{Name: "OfflineDrive", Roots: []string{offlineRoot}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}

	// Online library: 1 surviving file, 1 deleted file, 1 file that was marked unavailable then reappears on disk.
	bodyA := []byte("synthetic-video-a-0001")
	bodyB := []byte("synthetic-video-b-0002")
	bodyC := []byte("synthetic-video-c-0003")
	bodyD := []byte("synthetic-video-d-0004")

	register := func(lib storage.Library, root, rel, code, title string, body []byte) (identity.MediaID, identity.EditionID, identity.MediaFile) {
		t.Helper()
		mid := mustCodeID(t, code)
		if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: title, Source: storage.SourceUser,
		}); err != nil {
			t.Fatal(err)
		}
		ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
		if err != nil {
			t.Fatal(err)
		}
		mf, _ := addSynthVideoFile(t, st, root, rel, body, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, Available: true,
		})
		if _, err := st.UpsertLocalCatalogEntry(ctx, mid, lib.LibraryID, identity.NamespaceStandard, code, storage.AvailabilityAvailable, 1); err != nil {
			t.Fatal(err)
		}
		return mid, ed.EditionID, mf
	}

	mKeep, _, _ := register(libOn, onlineRoot, "MOMO-401.mp4", "MOMO-401", "Keep Harbor", bodyA)
	mDel, edDel, fDel := register(libOn, onlineRoot, "MOMO-402.mp4", "MOMO-402", "Removed Harbor", bodyB)
	mBack, _, fBack := register(libOn, onlineRoot, "MOMO-403.mp4", "MOMO-403", "Returned Harbor", bodyC)
	mOff, _, fOff := register(libOff, offlineRoot, "MOMO-404.mp4", "MOMO-404", "Unplugged Harbor", bodyD)

	// Record a favorite on mDel to verify prune preserves userdata.db records.
	if _, err := node.SetFavorite(ctx, mDel, true, 5, "keep-note"); err != nil {
		t.Fatal(err)
	}

	// Simulate: mDel deleted on disk & scanned missing (with a sync_file_id so tombstone emission is verified); mBack marked missing while still on disk; libOff unplugged.
	if _, err := st.UpdateMediaFileSyncMeta(ctx, fDel.FileID, "sf-del-402", "", 1, st.LocalNode(), 1, st.LocalNode(), true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(onlineRoot, "MOMO-402.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateMediaFileMissingState(ctx, fDel.FileID, 1, "missing_on_scan"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMediaFileAvailable(ctx, fDel.FileID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateMediaFileMissingState(ctx, fBack.FileID, 1, "missing_on_scan"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMediaFileAvailable(ctx, fBack.FileID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.SetLibraryRootAvailable(ctx, libOff.LibraryID, offlineRoot, false); err != nil {
		t.Fatal(err)
	}

	// 1. Summary & catalog classification separate missing files from offline roots.
	sum, err := node.OfflineFilesSummary(ctx)
	if err != nil {
		t.Fatalf("OfflineFilesSummary: %v", err)
	}
	if sum.MissingFileCount != 2 || sum.OfflineRootFileCount != 1 {
		t.Fatalf("summary = %+v, want missing=2 offlineRoot=1", sum)
	}
	if sum.MissingByLibrary[libOn.LibraryID] != 2 || sum.OfflineRootByLibrary[libOff.LibraryID] != 1 {
		t.Fatalf("per-library summary mismatch: %+v", sum)
	}

	page, err := node.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "all", Page: 1, PageSize: 24})
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[identity.MediaID]string{}
	for _, it := range page.Items {
		reasons[it.MediaID] = it.OfflineReason
	}
	if reasons[mKeep] != UnavailableReasonNone {
		t.Fatalf("mKeep reason = %q, want empty", reasons[mKeep])
	}
	if reasons[mDel] != UnavailableReasonMissing {
		t.Fatalf("mDel reason = %q, want %q", reasons[mDel], UnavailableReasonMissing)
	}
	if reasons[mOff] != UnavailableReasonLibraryOffline {
		t.Fatalf("mOff reason = %q, want %q", reasons[mOff], UnavailableReasonLibraryOffline)
	}

	missPage, err := node.ListMissingWorksPage(ctx, 1, 24)
	if err != nil || missPage.Total != 2 {
		t.Fatalf("ListMissingWorksPage = (%d, %v), want total 2", missPage.Total, err)
	}

	// WorkDetail exposes per-file unavailable status.
	detDel, err := node.GetWorkDetail(ctx, mDel)
	if err != nil || detDel.FileStatuses[fDel.FileID] != UnavailableReasonMissing {
		t.Fatalf("detDel.FileStatuses = %+v, err=%v", detDel.FileStatuses, err)
	}
	detOff, err := node.GetWorkDetail(ctx, mOff)
	if err != nil || detOff.FileStatuses[fOff.FileID] != UnavailableReasonLibraryOffline {
		t.Fatalf("detOff.FileStatuses = %+v, err=%v", detOff.FileStatuses, err)
	}

	// 2. PruneMissingFiles removes mDel, restores mBack (still on disk!), and skips mOff (offline root).
	res, err := node.PruneMissingFiles(ctx, "", nil)
	if err != nil {
		t.Fatalf("PruneMissingFiles: %v", err)
	}
	if res.RemovedCount != 1 || res.RestoredCount != 1 || res.SkippedOfflineRootCount != 1 || res.SkippedOtherCount != 0 {
		t.Fatalf("prune result = %+v, want removed=1 restored=1 skippedOffline=1 skippedOther=0", res)
	}

	// mDel is removed from media_files, catalog, and HasFilesOnly search; edition is soft-deleted; favorite preserved.
	if remFiles, _ := st.ListMediaFiles(ctx, mDel); len(remFiles) != 0 {
		t.Fatalf("expected 0 remaining files for mDel, got %d", len(remFiles))
	}
	if eds, _ := st.ListEditions(ctx, mDel); len(eds) != 0 {
		t.Fatalf("expected emptied edition %s soft-deleted, got %+v", edDel, eds)
	}
	if fav, err := st.GetFavorite(ctx, mDel); err != nil || !fav.Favored || fav.Rating != 5 {
		t.Fatalf("expected favorite preserved after prune, got %+v err=%v", fav, err)
	}
	if sr, err := node.SearchWorks(ctx, storage.WorkFilter{Query: "Removed Harbor", HasFilesOnly: true, Page: 1, PageSize: 10}); err != nil || sr.Total != 0 {
		t.Fatalf("expected pruned work hidden from HasFilesOnly search, got total=%d err=%v", sr.Total, err)
	}

	// Sync tombstone emitted for synced mDel file when sync_file_id was assigned.
	if tomb, ok, err := st.GetSyncFileTombstone(ctx, libOn.LibraryID, "sf-del-402"); err != nil || !ok || tomb.DeletedRev <= 1 {
		t.Fatalf("expected sync_file_tombstone for pruned synced file, got ok=%v tomb=%+v err=%v", ok, tomb, err)
	}
	// mBack is restored to available=1 and its file on disk is untouched.
	if _, err := os.Stat(filepath.Join(onlineRoot, "MOMO-403.mp4")); err != nil {
		t.Fatalf("mBack disk file must never be touched: %v", err)
	}
	if backFiles, _ := st.ListMediaFiles(ctx, mBack); len(backFiles) != 1 || !backFiles[0].Available {
		t.Fatalf("expected mBack restored available=1, got %+v", backFiles)
	}

	// mOff (offline library root) remains intact in media_files.
	if offFiles, _ := st.ListMediaFiles(ctx, mOff); len(offFiles) != 1 || offFiles[0].Available {
		t.Fatalf("expected mOff retained as unavailable while root offline, got %+v", offFiles)
	}
	sumAfter, _ := node.OfflineFilesSummary(ctx)
	if sumAfter.MissingFileCount != 0 || sumAfter.OfflineRootFileCount != 1 {
		t.Fatalf("post-prune summary = %+v, want missing=0 offlineRoot=1", sumAfter)
	}

	// 3. Even if library_roots.available is stale=1, deleting the entire root directory causes live CheckRootHealth to skip pruning.
	liveOffRoot := filepath.Join(t.TempDir(), "stale-online-dir")
	if err := os.MkdirAll(liveOffRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	libStale, err := st.CreateLibrary(ctx, storage.Library{Name: "StaleOnline", Roots: []string{liveOffRoot}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	mStale, _, fStale := register(libStale, liveOffRoot, "MOMO-405.mp4", "MOMO-405", "Stale Harbor", bodyA)
	_ = st.SetMediaFileAvailable(ctx, fStale.FileID, false)
	if err := os.RemoveAll(liveOffRoot); err != nil {
		t.Fatal(err)
	}
	resStale, err := node.PruneMissingFiles(ctx, libStale.LibraryID, nil)
	if err != nil {
		t.Fatalf("PruneMissingFiles(stale): %v", err)
	}
	if resStale.RemovedCount != 0 || resStale.SkippedOfflineRootCount != 1 {
		t.Fatalf("stale root must be skipped by live CheckRootHealth, got %+v", resStale)
	}
	if sf, _ := st.ListMediaFiles(ctx, mStale); len(sf) != 1 {
		t.Fatalf("expected mStale retained when root dir is missing, got %d", len(sf))
	}
}
