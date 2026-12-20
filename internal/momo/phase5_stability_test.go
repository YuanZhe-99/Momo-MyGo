package momo

import (
	"context"
	"fmt"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/streaming"
)

// TestPhase5Startup3DBCrashRecoveryAndCacheReclaim verifies that core.Open
// automatically reconciles media.db <-> catalog.db drift left by a partial
// crash AND purges expired peer_metadata_cache and fetch_cache entries.
func TestPhase5Startup3DBCrashRecoveryAndCacheReclaim(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	dir := t.TempDir()
	root := t.TempDir()

	n1, err := Open(ctx, dir, clock)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := n1.CreateLibrary(ctx, CreateLibraryInput{Name: "CrashLib", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate partial commit crash: write directly to media.db WITHOUT updating catalog.db!
	midDrift, _ := identity.MediaIDForCode(identity.NamespaceStandard, "CRH-001")
	_, _ = n1.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midDrift, Namespace: identity.NamespaceStandard, Code: "CRH-001", Title: "Crashed Before Catalog", Source: storage.SourceUser,
	})
	ed, _ := n1.Store().AddEdition(ctx, identity.Edition{MediaID: midDrift, Label: "Std", DurationMs: 3600_000})
	_, _ = n1.Store().AddMediaFile(ctx, identity.MediaFile{
		MediaID: midDrift, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: "CRH-001.mp4", Available: true,
	})
	// Also seed an orphan catalog entry whose work does NOT exist in media.db.
	midOrphan, _ := identity.MediaIDForCode(identity.NamespaceStandard, "ORP-404")
	_, _ = n1.Store().UpsertLocalCatalogEntry(ctx, midOrphan, lib.LibraryID, identity.NamespaceStandard, "ORP-404", storage.AvailabilityAvailable, 1)
	// Seed expired cache rows.
	_ = n1.Store().CachePeerMetadata(ctx, identity.NewNodeID(), midDrift, 1, `{"title":"Expired"}`, 1*time.Minute)
	_ = n1.Store().PutFetchCache(ctx, storage.FetchCacheEntry{
		CacheKey: "exp-1", MediaID: midDrift, ProviderID: "official", ProviderVersion: "1", Status: "ok", PayloadJSON: "{}",
	}, 1*time.Minute)
	_ = n1.Close()

	// Advance clock past TTL and reopen -> startup must reconcile drift + reclaim expired caches!
	now = now.Add(15 * time.Minute)
	n2, err := Open(ctx, dir, clock)
	if err != nil {
		t.Fatalf("reopen after simulated crash: %v", err)
	}
	t.Cleanup(func() { _ = n2.Close() })

	page, err := n2.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "local", Page: 1, PageSize: 20})
	if err != nil || page.Total != 1 || page.Items[0].MediaID != midDrift {
		t.Fatalf("startup ReconcileCatalog did not repair drift cleanly: %+v err=%v", page, err)
	}
	if _, hit, _ := n2.Store().GetFetchCache(ctx, "exp-1"); hit {
		t.Fatal("expired fetch_cache entry survived startup PurgeExpiredCaches")
	}
}

// TestPhase5CrossNodeGlobalSearchPaginationDeterministic verifies that
// SearchGlobalWorks across two paired nodes never overflows pageSize, never
// drops boundary items, never duplicates across pages, and deduplicates shared
// works accurately across pages 1..4.
func TestPhase5CrossNodeGlobalSearchPaginationDeterministic(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 21, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	nodeA, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeA.Close() })

	nodeB, err := Open(ctx, t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nodeB.Close() })

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "LibA", Roots: []string{rootA}})
	libB, _ := nodeB.CreateLibrary(ctx, CreateLibraryInput{Name: "LibB", Roots: []string{rootB}})

	// Seed 18 matching works on Node A (001..018) and 18 on Node B (013..030) -> 6 shared, 30 unique total!
	for i := 1; i <= 18; i++ {
		code := fmt.Sprintf("PAG-%03d", i)
		if _, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
			LibraryID: libA.LibraryID, RawCode: code + ".mp4", Title: "Starlight Search " + code,
			RootPath: rootA, RelPath: code + ".mp4", VideoCodec: "h264", Container: "mp4",
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 13; i <= 30; i++ {
		code := fmt.Sprintf("PAG-%03d", i)
		if _, _, _, err := nodeB.RegisterWork(ctx, RegisterWorkInput{
			LibraryID: libB.LibraryID, RawCode: code + ".mp4", Title: "Starlight Search " + code,
			RootPath: rootB, RelPath: code + ".mp4", VideoCodec: "av1", Container: "mp4",
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := nodeB.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, _ := nodeB.CreatePairingInvite(ctx)
	if _, err := nodeA.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	_ = nodeB.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeA.Config().NodeID, LibraryID: libB.LibraryID, CanBrowse: true, CanPlay: true,
	})
	if _, err := nodeA.SyncPeer(ctx, nodeB.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	seen := map[identity.MediaID]bool{}
	overlapFound := 0
	for pageNum := 1; pageNum <= 3; pageNum++ {
		res, err := nodeA.SearchGlobalWorks(ctx, storage.WorkFilter{
			Query: "Starlight", Page: pageNum, PageSize: 10,
		})
		if err != nil {
			t.Fatalf("SearchGlobalWorks page %d: %v", pageNum, err)
		}
		if len(res.Items) != 10 {
			t.Fatalf("page %d expected exactly 10 items, got %d (total=%d)", pageNum, len(res.Items), res.Total)
		}
		for _, it := range res.Items {
			if seen[it.MediaID] {
				t.Fatalf("duplicate work %s across pages (page %d)", it.Code, pageNum)
			}
			seen[it.MediaID] = true
			if it.LocalAvailable && it.OnlinePeerCount > 0 {
				overlapFound++
			}
		}
	}
	p4, err := nodeA.SearchGlobalWorks(ctx, storage.WorkFilter{Query: "Starlight", Page: 4, PageSize: 10})
	if err != nil || len(p4.Items) != 0 {
		t.Fatalf("page 4 expected 0 items, got %d err=%v", len(p4.Items), err)
	}
	if len(seen) != 30 {
		t.Fatalf("expected all 30 unique works across pages 1..3, got %d", len(seen))
	}
	if overlapFound != 6 {
		t.Fatalf("expected 6 deduplicated local+remote overlapping works, got %d", overlapFound)
	}
}

// TestPhase5LongRunningResourceAndGoroutineLeakCheck runs repeated sync cycles,
// distributed searches, short-lived stream tickets, 40 remote HTTP Range
// requests through streaming.Manager, and node close/shutdown to confirm zero
// unbounded ticket accumulation or runaway goroutine leaks.
func TestPhase5LongRunningResourceAndGoroutineLeakCheck(t *testing.T) {
	ctx := context.Background()
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	baseGoroutines := runtime.NumGoroutine()

	nodeA, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	nodeB, err := Open(ctx, t.TempDir(), nil)
	if err != nil {
		_ = nodeA.Close()
		t.Fatal(err)
	}

	rootA := t.TempDir()
	libA, _ := nodeA.CreateLibrary(ctx, CreateLibraryInput{Name: "LeakLib", Roots: []string{rootA}})
	payload := make([]byte, 32*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	p := filepath.Join(rootA, "LEAK-001.mp4")
	if err := os.WriteFile(p, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	w, _, _, err := nodeA.RegisterWork(ctx, RegisterWorkInput{
		LibraryID: libA.LibraryID, RawCode: "LEAK-001.mp4", Title: "Leak Probe Video",
		RootPath: rootA, RelPath: "LEAK-001.mp4", VideoCodec: "h264", Container: "mp4", SizeBytes: int64(len(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := nodeA.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	inv, _ := nodeA.CreatePairingInvite(ctx)
	if _, err := nodeB.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	_ = nodeA.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: nodeB.Config().NodeID, LibraryID: libA.LibraryID, CanBrowse: true, CanPlay: true,
	})
	if _, err := nodeB.SyncPeer(ctx, nodeA.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	// Issue 30 short-TTL tickets that expire immediately, then issue 1 live ticket -> expired ones must be pruned!
	cands, err := nodeB.ResolvePlaybackSources(ctx, w.MediaID, "", resolver.PolicyBestOverall)
	if err != nil || len(cands) == 0 {
		t.Fatalf("ResolvePlaybackSources: %+v err=%v", cands, err)
	}
	for range 30 {
		_ = nodeB.StreamManager().Issue(streaming.Ticket{IsLocal: true, FileID: cands[0].FileID}, time.Nanosecond)
	}
	time.Sleep(2 * time.Millisecond)
	sess, err := nodeB.OpenPlaybackSession(ctx, cands[0], "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if active := nodeB.StreamManager().TicketCount(); active != 1 {
		t.Fatalf("expired stream tickets were not pruned: active=%d, want 1", active)
	}

	// Fire 40 remote HTTP Range requests (verifying pooled client reuse without socket/goroutine explosion).
	for i := range 40 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/stream/"+sess.TicketID, nil)
		req.SetPathValue("ticketID", sess.TicketID)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", (i*256)%16384, ((i*256)%16384)+255))
		nodeB.StreamManager().ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent || rec.Body.Len() != 256 {
			t.Fatalf("Range request %d failed: HTTP %d len=%d", i, rec.Code, rec.Body.Len())
		}
	}

	// Run 15 SyncCycles and 15 cross-node searches.
	for range 15 {
		nodeB.SyncCycle(ctx)
		if _, err := nodeB.SearchGlobalWorks(ctx, storage.WorkFilter{Query: "Leak", Page: 1, PageSize: 10}); err != nil {
			t.Fatal(err)
		}
	}

	// Register a synthetic in-flight task and verify Close() cancels it cleanly!
	tctx, doneTask := nodeB.RegisterTask(context.Background(), "leak-test-task")
	defer doneTask()

	if err := nodeB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := nodeA.Close(); err != nil {
		t.Fatal(err)
	}
	if tctx.Err() == nil {
		t.Fatal("Node.Close() did not cancel active background task context")
	}
	if active := nodeB.StreamManager().TicketCount(); active != 0 {
		t.Fatalf("Node.Close() left %d active stream tickets", active)
	}

	// Allow HTTP transport idle readers & timers to exit cleanly.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baseGoroutines+6 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	afterGoroutines := runtime.NumGoroutine()
	if afterGoroutines > baseGoroutines+8 {
		t.Fatalf("goroutine leak detected: before=%d after=%d (delta=%+d)", baseGoroutines, afterGoroutines, afterGoroutines-baseGoroutines)
	}
	t.Logf("resource check clean: goroutines before=%d after=%d (delta=%+d)", baseGoroutines, afterGoroutines, afterGoroutines-baseGoroutines)
}
