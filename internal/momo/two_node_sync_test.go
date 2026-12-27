package momo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/probe"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/safefs"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

type syncTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func newSyncTestClock() *syncTestClock {
	return &syncTestClock{now: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
}

func (c *syncTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *syncTestClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func makeSyncPayload(size int, seed byte) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte((int(seed)*31 + i*17) & 0xff)
	}
	return b
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func openSyncNode(t *testing.T, dataDir string, clk *syncTestClock, startRemote bool) *Node {
	t.Helper()
	ctx := context.Background()
	n, err := Open(ctx, dataDir, clk.Now)
	if err != nil {
		t.Fatalf("Open(%s): %v", dataDir, err)
	}
	t.Cleanup(func() { _ = n.Close() })
	if startRemote {
		if err := n.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
			t.Fatalf("SetRemoteAccess: %v", err)
		}
	}
	return n
}

func pairCoreNodes(t *testing.T, a, b *Node) {
	t.Helper()
	ctx := context.Background()
	inv, err := b.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatalf("CreatePairingInvite: %v", err)
	}
	if _, err := a.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatalf("PairWithPeer: %v", err)
	}
	if a.PeerListenAddr() != "" {
		_ = b.Store().TouchPeerSeen(ctx, a.Config().NodeID, a.PeerListenAddr())
	}
}

type seedSyncFileSpec struct {
	Code              string
	Title             string
	Studio            string
	RelPath           string
	Content           []byte
	VideoCodec        string
	Container         string
	DurationMs        int64
	FileRole          string
	DerivedFromSHA256 string
	WithFullHash      bool
}

func seedSyncedFile(t *testing.T, n *Node, libID identity.LibraryID, root string, spec seedSyncFileSpec) (identity.Work, identity.MediaFile) {
	t.Helper()
	ctx := context.Background()
	abs := filepath.Join(root, filepath.FromSlash(spec.RelPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(abs, spec.Content, 0o600); err != nil {
		t.Fatalf("write %s: %v", abs, err)
	}
	if tok, present, err := safefs.EnsureRootMarker(root); err == nil {
		_ = n.Store().UpdateLibraryRootMarker(ctx, libID, root, tok, present, newSyncTestClock().Now())
	}
	if spec.VideoCodec == "" {
		spec.VideoCodec = "h264"
	}
	if spec.Container == "" {
		spec.Container = "mp4"
	}
	if spec.DurationMs == 0 {
		spec.DurationMs = 7200_000
	}
	parsed := identity.ParseCode(spec.Code)
	var mid identity.MediaID
	var err error
	if parsed.Matched {
		mid, err = identity.MediaIDForCode(parsed.Namespace, parsed.Code)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		mid = identity.NewLocalMediaID()
	}
	title := spec.Title
	if title == "" {
		title = parsed.Code
	}
	w, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID:    mid,
		Namespace:  parsed.Namespace,
		Code:       parsed.Code,
		Title:      title,
		StudioName: spec.Studio,
		Source:     storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}
	ed, err := n.Store().AddEdition(ctx, identity.Edition{
		MediaID:    w.MediaID,
		Label:      "Original",
		CutKind:    identity.CutStandard,
		DurationMs: spec.DurationMs,
	})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(abs)
	fh, _, err := probe.FastHash(ctx, abs)
	if err != nil {
		t.Fatal(err)
	}
	fullHash := ""
	if spec.WithFullHash {
		fullHash = sha256Hex(spec.Content)
	}
	role := spec.FileRole
	if role == "" {
		role = identity.FileRoleOriginal
	}
	mf, err := n.Store().AddMediaFile(ctx, identity.MediaFile{
		MediaID:     w.MediaID,
		EditionID:   ed.EditionID,
		LibraryID:   libID,
		RootPath:    filepath.Clean(root),
		RelPath:     spec.RelPath,
		SizeBytes:   int64(len(spec.Content)),
		MtimeNs:     st.ModTime().UnixNano(),
		ContentHash: fullHash,
		VideoCodec:  spec.VideoCodec,
		Container:   spec.Container,
		DurationMs:  spec.DurationMs,
		FileRole:    role,
		Available:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Store().UpdateMediaFileSyncMeta(ctx, mf.FileID, string(mf.FileID), fh, 0, n.Config().NodeID, 1, n.Config().NodeID, true); err != nil {
		t.Fatal(err)
	}
	if spec.DerivedFromSHA256 != "" {
		if err := n.Store().SetMediaFileDerivedLineage(ctx, mf.FileID, spec.DerivedFromSHA256, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := n.Store().UpsertLocalCatalogEntry(ctx, w.MediaID, libID, w.Namespace, w.Code, storage.AvailabilityAvailable, w.MetadataRevision); err != nil {
		t.Fatal(err)
	}
	return w, mf
}

func getPeerState(t *testing.T, n *Node, libID identity.LibraryID, peerID identity.NodeID) storage.SyncPeerLibraryState {
	t.Helper()
	st, _, err := n.Store().GetSyncPeerLibraryState(context.Background(), peerID, libID)
	if err != nil {
		t.Fatalf("GetSyncPeerLibraryState: %v", err)
	}
	return st
}

func TestTwoNodeSyncMutualConsentAndMobileRejection(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	m := openSyncNode(t, t.TempDir(), clk, false)
	m.PeerServer().SetDeviceKind(storage.DeviceKindMobile)
	if err := m.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}

	pairCoreNodes(t, a, b)
	pairCoreNodes(t, a, m)

	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{t.TempDir()}})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{t.TempDir()}})

	// A enables sync while B stays off -> awaiting_peer, remote /sync returns 0 offers / no sync.
	if _, err := a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false); err != nil {
		t.Fatalf("SetPeerLibrarySyncMode: %v", err)
	}
	if err := a.SyncPeerLibraryNow(ctx, libA.LibraryID, b.Config().NodeID); err != nil {
		t.Fatalf("SyncPeerLibraryNow: %v", err)
	}
	if st := getPeerState(t, a, libA.LibraryID, b.Config().NodeID); st.State != storage.SyncStateAwaitingPeer {
		t.Fatalf("expected awaiting_peer when B is off, got %q", st.State)
	}

	// Mobile peer rejects sync with ErrMobileSyncUnsupported, maps "on" -> "stream".
	if _, err := a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, m.Config().NodeID, storage.SyncModeSync, "", false); !errors.Is(err, peersync.ErrMobileSyncUnsupported) {
		t.Fatalf("expected ErrMobileSyncUnsupported for mobile peer, got %v", err)
	}
	perm, err := a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, m.Config().NodeID, "on", "", false)
	if err != nil || perm.SyncMode != storage.SyncModeStream {
		t.Fatalf("mobile 'on' -> %+v err=%v, want stream", perm, err)
	}

	// B offers libB as sync -> ListRemotePeerLibraries reflects it without leaking root_path.
	if _, err := b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false); err != nil {
		t.Fatal(err)
	}
	offers, err := a.ListRemotePeerLibraries(ctx, b.Config().NodeID)
	if err != nil || len(offers.Libraries) != 1 || offers.Libraries[0].LibraryID != libB.LibraryID {
		t.Fatalf("ListRemotePeerLibraries = %+v err=%v", offers, err)
	}
}

func TestTwoNodeSyncRequestRecipientSelectsLibrary(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	libA, err := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Source Movies", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Unrelated", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	libB, err := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Chosen Target", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}

	outgoing, err := a.RequestPeerLibrarySync(ctx, libA.LibraryID, b.Config().NodeID)
	if err != nil {
		t.Fatalf("RequestPeerLibrarySync: %v", err)
	}
	if outgoing.Status != storage.SyncRequestStatusPending {
		t.Fatalf("outgoing request status = %q", outgoing.Status)
	}
	incoming, err := b.ListSyncLibraryRequests(ctx, storage.SyncRequestStatusPending)
	if err != nil || len(incoming) != 1 {
		t.Fatalf("incoming requests = %+v err=%v", incoming, err)
	}
	if incoming[0].SourceLibraryName != "Source Movies" || incoming[0].LocalLibraryID != "" {
		t.Fatalf("incoming request did not wait for a local choice: %+v", incoming[0])
	}
	if _, err := b.AcceptSyncLibraryRequest(ctx, incoming[0].RequestID, libB.LibraryID); err != nil {
		t.Fatalf("AcceptSyncLibraryRequest: %v", err)
	}

	aPerm, err := a.Store().GetPeerLibraryPermission(ctx, b.Config().NodeID, libA.LibraryID)
	if err != nil || aPerm.SyncMode != storage.SyncModeSync || aPerm.RemoteLibraryID != libB.LibraryID {
		t.Fatalf("requester permission = %+v err=%v", aPerm, err)
	}
	bPerm, err := b.Store().GetPeerLibraryPermission(ctx, a.Config().NodeID, libB.LibraryID)
	if err != nil || bPerm.SyncMode != storage.SyncModeSync || bPerm.RemoteLibraryID != libA.LibraryID {
		t.Fatalf("recipient permission = %+v err=%v", bPerm, err)
	}
}

func TestTwoNodeSyncOrganizeZeroByteMoveAndUndo(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Org", Roots: []string{rootA}, Mode: storage.ModeOrganize, PathTemplate: "{Studio}/{Code}/{Code}.{Ext}"})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Org", Roots: []string{rootB}})

	payload := makeSyncPayload(8192, 0x11)
	seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{
		Code: "ORG-201", Title: "Harbor", Studio: "Kaze", RelPath: "ORG-201.mp4", Content: payload, WithFullHash: true,
	})

	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)

	// B starts empty -> initial merge pulls the file once.
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("initial sync B: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "ORG-201.mp4")); err != nil {
		t.Fatalf("expected ORG-201.mp4 on B after initial sync: %v", err)
	}
	// Settle any reverse cycle.
	_ = a.SyncPeerLibraryNow(ctx, libA.LibraryID, b.Config().NodeID)
	bytesBefore := getPeerState(t, b, libB.LibraryID, a.Config().NodeID).TransferredBytes

	// Organize on A -> B must relocate with 0 bytes transferred.
	batch, err := a.ApplyLibraryOrganize(ctx, libA.LibraryID, "{Studio}/{Code}/{Code}.{Ext}")
	if err != nil || batch.MovedCount != 1 {
		t.Fatalf("ApplyLibraryOrganize = %+v err=%v", batch, err)
	}
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("sync after organize: %v", err)
	}
	movedB := filepath.Join(rootB, "Kaze", "ORG-201", "ORG-201.mp4")
	gotBytes, err := os.ReadFile(movedB)
	if err != nil || !bytes.Equal(gotBytes, payload) {
		t.Fatalf("expected organized file on B at %s: err=%v len=%d", movedB, err, len(gotBytes))
	}
	bytesAfterMove := getPeerState(t, b, libB.LibraryID, a.Config().NodeID).TransferredBytes
	if bytesAfterMove != bytesBefore {
		t.Fatalf("expected 0 bytes downloaded on organize move, before=%d after=%d delta=%d", bytesBefore, bytesAfterMove, bytesAfterMove-bytesBefore)
	}

	// Undo organize on A -> B must restore original path with 0 bytes transferred.
	if err := a.UndoOrganizeBatch(ctx, batch.BatchID); err != nil {
		t.Fatalf("UndoOrganizeBatch: %v", err)
	}
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("sync after undo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "ORG-201.mp4")); err != nil {
		t.Fatalf("expected ORG-201.mp4 restored on B after undo: %v", err)
	}
	bytesAfterUndo := getPeerState(t, b, libB.LibraryID, a.Config().NodeID).TransferredBytes
	if bytesAfterUndo != bytesAfterMove {
		t.Fatalf("expected 0 bytes downloaded on organize undo, delta=%d", bytesAfterUndo-bytesAfterMove)
	}
}

func TestTwoNodeSyncDedupAndInitialSyncPlanMergeBaselineAndStale(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Dedup", Roots: []string{rootA}})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Dedup", Roots: []string{rootB}})

	shared := makeSyncPayload(6144, 0x22)
	seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{Code: "DUP-001", RelPath: "DUP-001.mp4", Content: shared})
	seedSyncedFile(t, b, libB.LibraryID, rootB, seedSyncFileSpec{Code: "DUP-001", RelPath: "DUP-001.mp4", Content: shared})

	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)

	// Both sides have >=1 live file -> SyncCycle pauses in awaiting_initial_plan.
	a.SyncCycle(ctx)
	if st := getPeerState(t, a, libA.LibraryID, b.Config().NodeID); st.State != storage.SyncStateAwaitingInitialPlan {
		t.Fatalf("expected awaiting_initial_plan, got %q", st.State)
	}

	plan, err := a.PlanInitialSync(ctx, libA.LibraryID, b.Config().NodeID, peersync.PlanModeMerge, storage.EncodeDiffRetainLocal, libB.LibraryID)
	if err != nil {
		t.Fatalf("PlanInitialSync: %v", err)
	}
	if plan.IdenticalCount != 1 || plan.SendCount != 0 || plan.RecvCount != 0 {
		t.Fatalf("unexpected dedup merge plan: %+v", plan)
	}

	// Surprise file on B before StartInitialSync -> ErrPlanStale.
	seedSyncedFile(t, b, libB.LibraryID, rootB, seedSyncFileSpec{Code: "NEW-002", RelPath: "NEW-002.mp4", Content: makeSyncPayload(1024, 0x33)})
	if err := a.StartInitialSync(ctx, libA.LibraryID, b.Config().NodeID, plan.PlanID); !errors.Is(err, peersync.ErrPlanStale) {
		t.Fatalf("expected ErrPlanStale after surprise file, got %v", err)
	}

	// Re-plan as merge -> identical DUP-001 (0 B) + recv NEW-002.
	plan2, err := a.PlanInitialSync(ctx, libA.LibraryID, b.Config().NodeID, peersync.PlanModeMerge, storage.EncodeDiffRetainLocal, libB.LibraryID)
	if err != nil {
		t.Fatalf("PlanInitialSync 2: %v", err)
	}
	if plan2.IdenticalCount != 1 || plan2.RecvCount != 1 {
		t.Fatalf("unexpected merge plan2: %+v", plan2)
	}
	if err := a.StartInitialSync(ctx, libA.LibraryID, b.Config().NodeID, plan2.PlanID); err != nil {
		t.Fatalf("StartInitialSync merge: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootA, "NEW-002.mp4")); err != nil {
		t.Fatalf("expected NEW-002.mp4 synced to A: %v", err)
	}
	if st := getPeerState(t, a, libA.LibraryID, b.Config().NodeID); st.TransferredBytes != 1024 {
		t.Fatalf("expected only NEW-002 (1024 B) transferred, DUP-001 deduped 0 B; got %d", st.TransferredBytes)
	}

	// Separate library pair testing baseline_local pruning extra remote file into recovery.
	rootA2 := t.TempDir()
	rootB2 := t.TempDir()
	libA2, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Base", Roots: []string{rootA2}})
	libB2, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Base", Roots: []string{rootB2}})
	seedSyncedFile(t, a, libA2.LibraryID, rootA2, seedSyncFileSpec{Code: "BAS-001", RelPath: "BAS-001.mp4", Content: shared})
	seedSyncedFile(t, b, libB2.LibraryID, rootB2, seedSyncFileSpec{Code: "BAS-001", RelPath: "BAS-001.mp4", Content: shared})
	seedSyncedFile(t, b, libB2.LibraryID, rootB2, seedSyncFileSpec{Code: "EXT-009", RelPath: "EXT-009.mp4", Content: makeSyncPayload(2048, 0x44)})
	_, _ = a.SetPeerLibrarySyncMode(ctx, libA2.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB2.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB2.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA2.LibraryID, false)

	bp, err := a.PlanInitialSync(ctx, libA2.LibraryID, b.Config().NodeID, peersync.PlanModeBaselineLocal, storage.EncodeDiffRetainLocal, libB2.LibraryID)
	if err != nil {
		t.Fatalf("PlanInitialSync baseline_local: %v", err)
	}
	if bp.RecoveryRemoteCount != 1 {
		t.Fatalf("expected RecoveryRemoteCount=1, got %+v", bp)
	}
	if err := a.StartInitialSync(ctx, libA2.LibraryID, b.Config().NodeID, bp.PlanID); err != nil {
		t.Fatalf("StartInitialSync baseline_local: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB2, "EXT-009.mp4")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected EXT-009.mp4 pruned from B live root, err=%v", err)
	}
	recs, err := b.ListSyncRecoveries(ctx, libB2.LibraryID, "committed", 10)
	if err != nil || len(recs) != 1 || recs[0].Reason != peersync.RecoveryReasonBaselinePrune {
		t.Fatalf("expected 1 baseline_prune recovery on B, got %+v err=%v", recs, err)
	}
}

func TestTwoNodeSyncGuardsNoAutoResumeDeleteUnlinkRebindAndBCIsolation(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	dirA := t.TempDir()
	a := openSyncNode(t, dirA, clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	c := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)
	pairCoreNodes(t, b, c)

	rootA := filepath.Join(t.TempDir(), "mountA")
	_ = os.MkdirAll(rootA, 0o755)
	rootB := t.TempDir()
	rootC := t.TempDir()
	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Guard", Roots: []string{rootA}})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Guard", Roots: []string{rootB}})
	libC, _ := c.CreateLibrary(ctx, CreateLibraryInput{Name: "Guard", Roots: []string{rootC}})

	seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{Code: "GRD-001", RelPath: "GRD-001.mp4", Content: makeSyncPayload(2048, 0x51)})
	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	// Link B <-> C cleanly.
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, c.Config().NodeID, storage.SyncModeSync, libC.LibraryID, false)
	_, _ = c.SetPeerLibrarySyncMode(ctx, libC.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	if err := c.SyncPeerLibraryNow(ctx, libC.LibraryID, b.Config().NodeID); err != nil {
		t.Fatal(err)
	}

	// Simulate empty mountpoint on A (remove directory + recreate empty without .momo-root-id).
	backupA := filepath.Join(t.TempDir(), "mountA-bak")
	if err := os.Rename(rootA, backupA); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootA, 0o755); err != nil {
		t.Fatal(err)
	}
	// ScanLibrary triggers OnRootGuard -> TripLibraryGuard; 0 tombstones emitted.
	if _, err := a.ScanLibrary(ctx, libA.LibraryID); err != nil {
		t.Fatalf("ScanLibrary on empty mount: %v", err)
	}
	guards, _ := a.ListSyncLibraryGuards(ctx, true)
	if len(guards) != 1 || guards[0].Reason != storage.GuardReasonRootEmptyMount {
		t.Fatalf("expected root_empty_mount guard on A, got %+v", guards)
	}
	tombs, err := a.Store().ListSyncFileTombstoneChanges(ctx, libA.LibraryID, 0, 100)
	if err != nil || len(tombs) != 0 {
		t.Fatalf("expected 0 tombstones on empty mount, got %d err=%v", len(tombs), err)
	}

	// Direct mTLS call from B to A's /peer/v1/sync/libraries/{id}/files/changes returns 423 Locked.
	peerA, _ := b.Store().GetPairedPeer(ctx, a.Config().NodeID)
	cli := peer.NewSyncClient(b.PeerIdentity(), peerA)
	defer cli.CloseIdleConnections()
	var dummy map[string]any
	err = cli.GetSyncFileChanges(ctx, libA.LibraryID, 0, 10, &dummy)
	var he *peer.HTTPError
	if !errors.As(err, &he) || he.StatusCode != http.StatusLocked {
		t.Fatalf("expected HTTP 423 Locked from guarded A, got %v", err)
	}

	// B <-> A state is paused_warning; B <-> C continues syncing unaffected!
	if stBA := getPeerState(t, b, libB.LibraryID, a.Config().NodeID); stBA.State != storage.SyncStatePausedWarning {
		t.Fatalf("expected B->A paused_warning, got %q", stBA.State)
	}
	seedSyncedFile(t, b, libB.LibraryID, rootB, seedSyncFileSpec{Code: "GRD-002", RelPath: "GRD-002.mp4", Content: makeSyncPayload(1024, 0x52)})
	if err := c.SyncPeerLibraryNow(ctx, libC.LibraryID, b.Config().NodeID); err != nil {
		t.Fatalf("B<->C should remain unaffected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootC, "GRD-002.mp4")); err != nil {
		t.Fatalf("expected GRD-002.mp4 synced B->C while A paused: %v", err)
	}

	// Restore rootA mount, close & reopen A -> MUST NOT auto-resume!
	_ = os.RemoveAll(rootA)
	if err := os.Rename(backupA, rootA); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a = openSyncNode(t, dirA, clk, true)
	_ = b.Store().TouchPeerSeen(ctx, a.Config().NodeID, a.PeerListenAddr())
	a.SyncCycle(ctx)
	guards, _ = a.ListSyncLibraryGuards(ctx, true)
	if len(guards) != 1 || !guards[0].Paused {
		t.Fatalf("guard must NOT auto-resume after reopen + remount: %+v", guards)
	}

	// Manual resume succeeds now that root is healthy again.
	if err := a.ResumeLibrarySync(ctx, libA.LibraryID, peersync.ResumeOptions{}); err != nil {
		t.Fatalf("ResumeLibrarySync: %v", err)
	}
	guards, _ = a.ListSyncLibraryGuards(ctx, true)
	if len(guards) != 0 {
		t.Fatalf("expected 0 paused guards after resume, got %+v", guards)
	}

	// DeleteLibrary on A: 0 tombstones, video file kept on disk, guard created, B notified.
	guard, err := a.DeleteLibrary(ctx, libA.LibraryID, "user removed")
	if err != nil || guard == nil || guard.Reason != storage.GuardReasonLibraryRemoved {
		t.Fatalf("DeleteLibrary = (%+v, %v)", guard, err)
	}
	if _, err := os.Stat(filepath.Join(rootA, "GRD-001.mp4")); err != nil {
		t.Fatalf("DeleteLibrary must never delete video files on disk: %v", err)
	}
	if stBA := getPeerState(t, b, libB.LibraryID, a.Config().NodeID); stBA.State != storage.SyncStatePausedWarning {
		t.Fatalf("expected B->A paused_warning after DeleteLibrary, got %q", stBA.State)
	}

	// ResolveRemovedLibrary rebind recreates libA, then delete again and resolve via unlink.
	rebindRoot := t.TempDir()
	if err := a.ResolveRemovedLibrary(ctx, libA.LibraryID, peersync.ResolveRemovedOptions{Action: "rebind", RootPath: rebindRoot}); err != nil {
		t.Fatalf("ResolveRemovedLibrary rebind: %v", err)
	}
	if _, err := a.Store().GetLibrary(ctx, libA.LibraryID); err != nil {
		t.Fatalf("expected libA recreated after rebind: %v", err)
	}
	if _, err := a.DeleteLibrary(ctx, libA.LibraryID, "remove again"); err != nil {
		t.Fatal(err)
	}
	if err := a.ResolveRemovedLibrary(ctx, libA.LibraryID, peersync.ResolveRemovedOptions{Action: "unlink"}); err != nil {
		t.Fatalf("ResolveRemovedLibrary unlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "GRD-001.mp4")); err != nil {
		t.Fatalf("unlink must preserve B's synced files: %v", err)
	}
}

func TestTwoNodeSyncAlternateEncodeKeepLocalAndAV1LineageSupersede(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	// (a) Independent alternate encodes with keep_each_local -> 0 B across repeated cycles, 0 conflicts.
	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Enc", Roots: []string{rootA}})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Enc", Roots: []string{rootB}})
	seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{Code: "ALT-001", RelPath: "ALT-001-h264.mp4", Content: makeSyncPayload(4096, 0x61), VideoCodec: "h264", DurationMs: 7200_000})
	seedSyncedFile(t, b, libB.LibraryID, rootB, seedSyncFileSpec{Code: "ALT-001", RelPath: "ALT-001-av1.mkv", Content: makeSyncPayload(2048, 0x62), VideoCodec: "av1", Container: "mkv", DurationMs: 7204_000})

	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)
	plan, err := a.PlanInitialSync(ctx, libA.LibraryID, b.Config().NodeID, peersync.PlanModeMerge, storage.EncodeDiffRetainLocal, libB.LibraryID)
	if err != nil {
		t.Fatalf("PlanInitialSync: %v", err)
	}
	if plan.AlternateEncodeCount != 1 {
		t.Fatalf("expected AlternateEncodeCount=1, got %+v", plan)
	}
	if err := a.StartInitialSync(ctx, libA.LibraryID, b.Config().NodeID, plan.PlanID); err != nil {
		t.Fatalf("StartInitialSync: %v", err)
	}
	for i := 0; i < 3; i++ {
		_ = a.SyncPeerLibraryNow(ctx, libA.LibraryID, b.Config().NodeID)
		_ = b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID)
	}
	stA := getPeerState(t, a, libA.LibraryID, b.Config().NodeID)
	stB := getPeerState(t, b, libB.LibraryID, a.Config().NodeID)
	if stA.TransferredBytes != 0 || stB.TransferredBytes != 0 {
		t.Fatalf("keep_each_local must transfer 0 B, got A=%d B=%d", stA.TransferredBytes, stB.TransferredBytes)
	}
	if stA.ConflictCount != 0 || stB.ConflictCount != 0 {
		t.Fatalf("keep_each_local must be excluded from conflict_count, got A=%d B=%d", stA.ConflictCount, stB.ConflictCount)
	}

	// (b) AV1 lineage supersede -> A's AV1 replaces B's original (moved to recovery).
	rootA2 := t.TempDir()
	rootB2 := t.TempDir()
	libA2, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Lin", Roots: []string{rootA2}})
	libB2, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Lin", Roots: []string{rootB2}})
	orig := makeSyncPayload(5000, 0x71)
	av1 := makeSyncPayload(1800, 0x72)
	seedSyncedFile(t, b, libB2.LibraryID, rootB2, seedSyncFileSpec{Code: "LIN-100", RelPath: "LIN-100.mp4", Content: orig, VideoCodec: "h264", WithFullHash: true})
	seedSyncedFile(t, a, libA2.LibraryID, rootA2, seedSyncFileSpec{Code: "LIN-100", RelPath: "LIN-100-av1.mkv", Content: av1, VideoCodec: "av1", Container: "mkv", FileRole: identity.FileRoleAV1Derivative, DerivedFromSHA256: sha256Hex(orig), WithFullHash: true})

	_, _ = a.SetPeerLibrarySyncMode(ctx, libA2.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB2.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB2.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA2.LibraryID, false)
	lp, err := a.PlanInitialSync(ctx, libA2.LibraryID, b.Config().NodeID, peersync.PlanModeMerge, storage.EncodeDiffRetainLocal, libB2.LibraryID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.StartInitialSync(ctx, libA2.LibraryID, b.Config().NodeID, lp.PlanID); err != nil {
		t.Fatal(err)
	}
	_ = b.SyncPeerLibraryNow(ctx, libB2.LibraryID, a.Config().NodeID)
	if _, err := os.Stat(filepath.Join(rootB2, "LIN-100-av1.mkv")); err != nil {
		t.Fatalf("expected AV1 file synced to B: %v", err)
	}
	recs, _ := b.ListSyncRecoveries(ctx, libB2.LibraryID, "committed", 10)
	if len(recs) != 1 {
		t.Fatalf("expected superseded original in B recovery, got %+v", recs)
	}
}

func TestScanTaskCenterProgressPreservationMigrationAndDeviceSettings(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	dir := t.TempDir()
	n, err := Open(ctx, dir, clk.Now)
	if err != nil {
		t.Fatal(err)
	}

	// Create a zombie running task and a legacy optimizer policy, then reopen -> cleaned + backfilled.
	zombie, _ := n.Store().CreateTask(ctx, storage.TaskRecord{Kind: "scan", Title: "Old", Status: "running", ProgressPct: 42})
	root := t.TempDir()
	lib, _ := n.CreateLibrary(ctx, CreateLibraryInput{Name: "Tasks", Roots: []string{root}})
	_, _ = n.Store().UpsertOptimizerPolicy(ctx, storage.OptimizerPolicy{
		LibraryID: lib.LibraryID, MaxThreads: 6, OnlyOnAC: true, OnlyWhenIdle: true, MinFreeGB: 12,
	})
	cfg := n.Config()
	cfg.AV1DeviceMigrated = false
	cfg.AV1MaxThreads = 0
	cfg.AV1OnlyOnAC = false
	cfg.AV1OnlyWhenIdle = false
	cfg.AV1MinFreeGB = 2
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	_ = n.Close()

	n = openSyncNode(t, dir, clk, false)
	tasks, _ := n.ListTasks(ctx, 20)
	foundZombie := false
	for _, tk := range tasks {
		if tk.TaskID == zombie.TaskID {
			foundZombie = true
			if tk.Status != "failed" || tk.ProgressPct != 42 {
				t.Fatalf("zombie task = (%s, %d), want (failed, 42)", tk.Status, tk.ProgressPct)
			}
		}
	}
	if !foundZombie {
		t.Fatal("zombie task missing after reopen")
	}
	reopenedCfg := n.Config()
	if !reopenedCfg.AV1DeviceMigrated || reopenedCfg.AV1MaxThreads != 6 || !reopenedCfg.AV1OnlyOnAC || !reopenedCfg.AV1OnlyWhenIdle || reopenedCfg.AV1MinFreeGB != 12 {
		t.Fatalf("AV1 backfill mismatch: %+v", reopenedCfg)
	}

	// PauseTask / ResumeTask / CancelTask must preserve progress_pct (-1).
	pt, _ := n.Store().CreateTask(ctx, storage.TaskRecord{Kind: "scan", Title: "Progress", Status: "running", ProgressPct: 65})
	_ = n.PauseTask(ctx, pt.TaskID)
	_ = n.ResumeTask(ctx, pt.TaskID)
	_ = n.CancelTask(ctx, pt.TaskID)
	tasks, _ = n.ListTasks(ctx, 20)
	for _, tk := range tasks {
		if tk.TaskID == pt.TaskID && (tk.ProgressPct != 65 || tk.Status != "cancelled") {
			t.Fatalf("Pause/Resume/Cancel clobbered progress: %+v", tk)
		}
	}

	// ScanLibrary creates TaskRecord{Kind:"scan"} and uses fast-hash-first (ContentHash == "").
	_ = os.WriteFile(filepath.Join(root, "SCN-001.mp4"), makeSyncPayload(2048, 0x81), 0o600)
	// Also seed an offline_cache library -> ScanAllLibraries must skip it.
	offDir := filepath.Join(dir, "cache", "offline")
	_ = os.MkdirAll(offDir, 0o700)
	_ = os.WriteFile(filepath.Join(offDir, "OFF-999.mp4"), makeSyncPayload(512, 0x82), 0o600)
	if _, err := n.EnsureOfflineLibrary(ctx, offDir); err != nil {
		t.Fatal(err)
	}
	rep, err := n.ScanAllLibraries(ctx)
	if err != nil || rep.ScannedFiles != 1 {
		t.Fatalf("ScanAllLibraries = %+v err=%v, want 1 scanned (offline cache skipped)", rep, err)
	}
	files, _ := n.Store().ListLibrarySyncFiles(ctx, lib.LibraryID)
	if len(files) != 1 || files[0].FastHash == "" || files[0].ContentHash != "" {
		t.Fatalf("expected fast-hash-first (FastHash set, ContentHash empty): %+v", files)
	}
	tasks, _ = n.ListTasks(ctx, 20)
	hasScanTask := false
	for _, tk := range tasks {
		if tk.Kind == "scan" && tk.LibraryID == string(lib.LibraryID) && tk.Status == "completed" {
			hasScanTask = true
		}
	}
	if !hasScanTask {
		t.Fatalf("expected completed scan task in Task Center: %+v", tasks)
	}

	// Cancel ScanLibrary before execution via cancelled context.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := n.ScanLibrary(cctx, lib.LibraryID); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on pre-cancelled ScanLibrary, got %v", err)
	}

	// ApplyMigration creates TaskRecord{Kind:"import"} (both failed & completed).
	if _, _, err := ApplyMigration(n, ctx, migrate.Request{PeachDataPath: filepath.Join(t.TempDir(), "missing.db"), TargetLibraryID: lib.LibraryID}); err == nil {
		t.Fatal("expected error for missing Peach DB")
	}
	peachDir := filepath.Join(t.TempDir(), "Peach Data", "database")
	_ = os.MkdirAll(peachDir, 0o755)
	peachDB := filepath.Join(peachDir, "ledger.db")
	db, err := sql.Open("sqlite", peachDB)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE asset (
			id TEXT PRIMARY KEY, code TEXT, catalog_title TEXT, maker TEXT, series TEXT,
			release_date TEXT, description TEXT, path TEXT, duration REAL, rating REAL,
			play_count INTEGER, watch_ratio REAL
		);
		CREATE TABLE asset_preference (profile_id TEXT, asset_id TEXT, liked INTEGER);
		CREATE TABLE activity_event (profile_id TEXT, asset_id TEXT, position_seconds REAL, duration_seconds REAL);
		INSERT INTO asset VALUES ('a1', 'SCN-001', 'Imported Title', 'Studio X', '', '2026-01-01', 'Desc', '/v/SCN-001.mp4', 0, 5, 0, 0);
	`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	disc, err := migrate.DiscoverPeach(ctx, filepath.Dir(peachDir))
	if err != nil || disc.AssetCount != 1 {
		t.Fatalf("DiscoverPeach = %+v err=%v", disc, err)
	}
	var progressSeen bool
	if _, _, err := ApplyMigration(n, ctx, migrate.Request{
		PeachDataPath:   filepath.Dir(peachDir),
		TargetLibraryID: lib.LibraryID,
		OnProgress:      func(migrate.ProgressUpdate) { progressSeen = true },
	}); err != nil {
		t.Fatalf("ApplyMigration: %v", err)
	}
	if !progressSeen {
		t.Fatal("expected ApplyMigration OnProgress callback invoked")
	}
	tasks, _ = n.ListTasks(ctx, 20)
	var impCompleted, impFailed bool
	for _, tk := range tasks {
		if tk.Kind == "import" && tk.Status == "completed" {
			impCompleted = true
		}
		if tk.Kind == "import" && tk.Status == "failed" {
			impFailed = true
		}
	}
	if !impCompleted || !impFailed {
		t.Fatalf("expected both completed and failed import tasks, got %+v", tasks)
	}

	// ResolvePlaybackSources populates FileRole; ResolveFailoverWithCaps returns fallback.
	cands, err := n.ResolvePlaybackSources(ctx, files[0].MediaID, "", resolver.PolicyBestOverall)
	if err != nil || len(cands) != 1 || cands[0].FileRole == "" {
		t.Fatalf("expected local candidate with FileRole populated, got %+v err=%v", cands, err)
	}
	dec, err := n.ResolveFailoverWithCaps(ctx, files[0].MediaID, identity.NewNodeID(), identity.Edition{EditionID: files[0].EditionID}, resolver.PolicyBestOverall, resolver.NativeMKVClientCaps())
	if err != nil || dec.Candidate == nil {
		t.Fatalf("ResolveFailoverWithCaps = %+v err=%v", dec, err)
	}

	// Library CRUD: Rename, AddRoot, RemoveRoot, SaveLibraryTemplate, UpdateDeviceSyncSettings/AV1Settings.
	renamed, err := n.RenameLibrary(ctx, lib.LibraryID, "TasksRenamed")
	if err != nil || renamed.Name != "TasksRenamed" {
		t.Fatalf("RenameLibrary = %+v err=%v", renamed, err)
	}
	root2 := t.TempDir()
	withRoot2, err := n.AddLibraryRoot(ctx, lib.LibraryID, root2)
	if err != nil || len(withRoot2.Roots) != 2 {
		t.Fatalf("AddLibraryRoot = %+v err=%v", withRoot2.Roots, err)
	}
	if err := n.RemoveLibraryRoot(ctx, lib.LibraryID, root2); err != nil {
		t.Fatalf("RemoveLibraryRoot: %v", err)
	}
	tplLib, err := n.SaveLibraryTemplate(ctx, lib.LibraryID, "{Code}/{Code}.{Ext}")
	if err != nil || tplLib.OrganizeTemplateRev <= renamed.OrganizeTemplateRev {
		t.Fatalf("SaveLibraryTemplate = %+v err=%v", tplLib, err)
	}
	days := 7
	pause := false
	bps := int64(1 << 20)
	scfg, err := n.UpdateDeviceSyncSettings(DeviceSyncSettings{DeleteRecoveryDays: &days, PauseWhilePlaying: &pause, RateLimitBps: &bps})
	if err != nil || scfg.EffectiveSyncDeleteRecoveryDays() != 7 || scfg.EffectiveSyncPauseWhilePlaying() || scfg.EffectiveSyncRateLimitBps() != bps {
		t.Fatalf("UpdateDeviceSyncSettings = %+v err=%v", scfg, err)
	}
	thr := 4
	acfg, err := n.UpdateDeviceAV1Settings(DeviceAV1Settings{MaxThreads: &thr})
	if err != nil || acfg.EffectiveAV1MaxThreads() != 4 {
		t.Fatalf("UpdateDeviceAV1Settings = %+v err=%v", acfg, err)
	}

	// Catalog code fallback when catalog_entries.code drifts empty.
	_, _ = n.Store().UpsertLocalCatalogEntry(ctx, files[0].MediaID, lib.LibraryID, identity.NamespaceStandard, "", storage.AvailabilityAvailable, 99)
	page, err := n.ListCatalogPage(ctx, storage.CatalogQuery{Scope: "local"})
	if err != nil || len(page.Items) != 1 || page.Items[0].Code != "SCN-001" {
		t.Fatalf("expected ListCatalogPage fallback to w.Code SCN-001, got %+v err=%v", page.Items, err)
	}
}

func TestAddMediaFileWithSyncMetaAtomicVisibilityAndSamePathMinTieBreak(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, _ := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Sync", Roots: []string{rootA}, Mode: storage.ModeOrganize, PathTemplate: "{Studio}/{Code}/{Code}.{Ext}"})
	libB, _ := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Sync", Roots: []string{rootB}})

	// 1. Concurrent change-feed reader must never observe a transient file_id-derived
	// sync_file_id or zero sync_seq when AddMediaFileWithSyncMeta commits a row.
	const wantSyncID = "000000000000000000000000000000aa"
	const twinSmallID = "000000000000000000000000000000a1"
	const twinLargeID = "000000000000000000000000000000b1"
	midA, err := identity.MediaIDForCode(identity.NamespaceStandard, "ATM-101")
	if err != nil {
		t.Fatal(err)
	}
	wA, err := a.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: midA, Namespace: identity.NamespaceStandard, Code: "ATM-101", Title: "Atom", StudioName: "Kaze", Source: storage.SourceUser,
	})
	if err != nil {
		t.Fatal(err)
	}
	edA, err := a.Store().AddEdition(ctx, identity.Edition{MediaID: wA.MediaID, Label: "Original", CutKind: identity.CutStandard, DurationMs: 600_000})
	if err != nil {
		t.Fatal(err)
	}
	payload := makeSyncPayload(4096, 0x33)
	absA := filepath.Join(rootA, "ATM-101.mp4")
	if err := os.WriteFile(absA, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if tok, present, err := safefs.EnsureRootMarker(rootA); err == nil {
		_ = a.Store().UpdateLibraryRootMarker(ctx, libA.LibraryID, rootA, tok, present, clk.Now().UTC())
	}
	fh, _, err := probe.FastHash(ctx, absA)
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	errCh := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				rows, rerr := a.Store().ListMediaFileSyncChanges(ctx, libA.LibraryID, -1, 10)
				if rerr != nil {
					continue
				}
				for _, r := range rows {
					if r.SyncFileID != wantSyncID || r.SyncSeq == 0 {
						select {
						case errCh <- errors.New("observed transient sync metadata: id=" + r.SyncFileID):
						default:
						}
						return
					}
				}
			}
		}
	}()
	savedA, seqA, err := a.Store().AddMediaFileWithSyncMeta(ctx, identity.MediaFile{
		MediaID: wA.MediaID, EditionID: edA.EditionID, LibraryID: libA.LibraryID,
		RootPath: rootA, RelPath: "ATM-101.mp4", ContentHash: sha256Hex(payload),
		SizeBytes: int64(len(payload)), VideoCodec: "h264", Container: "mp4", DurationMs: 600_000, Available: true,
	}, wantSyncID, fh, 0, a.Config().NodeID, 1, a.Config().NodeID, true)
	close(stop)
	wg.Wait()
	select {
	case rerr := <-errCh:
		t.Fatal(rerr)
	default:
	}
	if err != nil || seqA == 0 {
		t.Fatalf("AddMediaFileWithSyncMeta = %+v seq=%d err=%v", savedA, seqA, err)
	}
	if _, err := a.Store().UpsertLocalCatalogEntry(ctx, wA.MediaID, libA.LibraryID, wA.Namespace, wA.Code, storage.AvailabilityAvailable, wA.MetadataRevision); err != nil {
		t.Fatal(err)
	}

	// 2. Establish sync link first (B empty -> auto merge), then insert a second
	// byte-identical file at the same path on both nodes with distinct sync_file_id
	// values. Both directions must converge on the lexicographically smaller ID
	// instead of swapping IDs, keeping a subsequent organize move at 0 bytes.
	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("initial sync B: %v", err)
	}
	if err := a.SyncPeerLibraryNow(ctx, libA.LibraryID, b.Config().NodeID); err != nil {
		t.Fatalf("initial sync A: %v", err)
	}

	samePayload := makeSyncPayload(8192, 0x44)
	_, mfA2 := seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{
		Code: "ATM-102", Title: "Twin", Studio: "Kaze", RelPath: "ATM-102.mp4", Content: samePayload, WithFullHash: true,
	})
	_, mfB2 := seedSyncedFile(t, b, libB.LibraryID, rootB, seedSyncFileSpec{
		Code: "ATM-102", Title: "Twin", Studio: "Kaze", RelPath: "ATM-102.mp4", Content: samePayload, WithFullHash: true,
	})
	if _, err := a.Store().UpdateMediaFileSyncMeta(ctx, mfA2.FileID, twinSmallID, "", 0, a.Config().NodeID, 1, a.Config().NodeID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store().UpdateMediaFileSyncMeta(ctx, mfB2.FileID, twinLargeID, "", 0, b.Config().NodeID, 1, b.Config().NodeID, true); err != nil {
		t.Fatal(err)
	}

	// Pull in both directions (A sees larger twinLargeID first and must keep twinSmallID).
	if err := a.SyncPeerLibraryNow(ctx, libA.LibraryID, b.Config().NodeID); err != nil {
		t.Fatalf("sync A<-B: %v", err)
	}
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("sync B<-A: %v", err)
	}
	gotA2, err := a.Store().GetSyncMediaFile(ctx, mfA2.FileID)
	if err != nil || gotA2.SyncFileID != twinSmallID {
		t.Fatalf("A sync_file_id = %q err=%v, want %q", gotA2.SyncFileID, err, twinSmallID)
	}
	gotB2, err := b.Store().GetSyncMediaFile(ctx, mfB2.FileID)
	if err != nil || gotB2.SyncFileID != twinSmallID {
		t.Fatalf("B sync_file_id = %q err=%v, want %q", gotB2.SyncFileID, err, twinSmallID)
	}
	bytesBefore := getPeerState(t, b, libB.LibraryID, a.Config().NodeID).TransferredBytes
	if _, err := a.ApplyLibraryOrganize(ctx, libA.LibraryID, "{Studio}/{Code}/{Code}.{Ext}"); err != nil {
		t.Fatalf("ApplyLibraryOrganize: %v", err)
	}
	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("sync after organize: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "Kaze", "ATM-102", "ATM-102.mp4")); err != nil {
		t.Fatalf("expected organized ATM-102.mp4 on B: %v", err)
	}
	if bytesAfter := getPeerState(t, b, libB.LibraryID, a.Config().NodeID).TransferredBytes; bytesAfter != bytesBefore {
		t.Fatalf("expected 0 bytes downloaded after tie-break organize, delta=%d", bytesAfter-bytesBefore)
	}
}

func TestTwoNodeSyncLiveProgressAndFastHashResume(t *testing.T) {
	ctx := context.Background()
	clk := newSyncTestClock()
	a := openSyncNode(t, t.TempDir(), clk, true)
	b := openSyncNode(t, t.TempDir(), clk, true)
	pairCoreNodes(t, a, b)

	rootA := t.TempDir()
	rootB := t.TempDir()
	libA, err := a.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{rootA}})
	if err != nil {
		t.Fatal(err)
	}
	libB, err := b.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{rootB}})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Seed a file with empty ContentHash (fast-hash-first scanner output)
	// and verify both nodes emit live TransferProgress (receiving on B, sending
	// on A) and B registers a completed Task Center "sync" job.
	payload1 := makeSyncPayload(192<<10, 0x51)
	seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{
		Code: "PRG-001", Title: "Progress One", Studio: "Kaze",
		RelPath: "Kaze/PRG-001/PRG-001.mp4", Content: payload1, WithFullHash: false,
	})

	_, _ = a.SetPeerLibrarySyncMode(ctx, libA.LibraryID, b.Config().NodeID, storage.SyncModeSync, libB.LibraryID, false)
	_, _ = b.SetPeerLibrarySyncMode(ctx, libB.LibraryID, a.Config().NodeID, storage.SyncModeSync, libA.LibraryID, false)

	var (
		mu        sync.Mutex
		recvSnaps []peersync.TransferProgress
		sendSnaps []peersync.TransferProgress
	)
	unsubB := b.SubscribeSyncProgress(func(snaps []peersync.TransferProgress) {
		mu.Lock()
		recvSnaps = append(recvSnaps, snaps...)
		mu.Unlock()
	})
	defer unsubB()
	unsubA := a.SubscribeSyncProgress(func(snaps []peersync.TransferProgress) {
		mu.Lock()
		sendSnaps = append(sendSnaps, snaps...)
		mu.Unlock()
	})
	defer unsubA()

	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("first SyncPeerLibraryNow: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(rootB, "Kaze", "PRG-001", "PRG-001.mp4")); err != nil || !bytes.Equal(got, payload1) {
		t.Fatalf("synced file 1 mismatch: err=%v len=%d", err, len(got))
	}

	mu.Lock()
	var sawRecvFile, sawSendFile bool
	for _, s := range recvSnaps {
		if s.Direction == peersync.TransferDirectionReceive && s.CurrentFile == "PRG-001.mp4" && s.TotalBytes >= int64(len(payload1)) {
			sawRecvFile = true
		}
		if s.CurrentFile != "" && filepath.Base(s.CurrentFile) != s.CurrentFile {
			mu.Unlock()
			t.Fatalf("receiving progress leaked path %q", s.CurrentFile)
		}
	}
	for _, s := range sendSnaps {
		if s.Direction == peersync.TransferDirectionSend && s.CurrentFile == "PRG-001.mp4" && s.CompletedBytes > 0 {
			sawSendFile = true
		}
		if s.CurrentFile != "" && filepath.Base(s.CurrentFile) != s.CurrentFile {
			mu.Unlock()
			t.Fatalf("sending progress leaked path %q", s.CurrentFile)
		}
	}
	mu.Unlock()
	if !sawRecvFile {
		t.Fatalf("expected receiving TransferProgress for PRG-001.mp4 on B; snaps=%+v", recvSnaps)
	}
	if !sawSendFile {
		t.Fatalf("expected sending TransferProgress for PRG-001.mp4 on A; snaps=%+v", sendSnaps)
	}

	tasks, err := b.ListTasks(ctx, 20)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	foundSyncTask := false
	for _, tk := range tasks {
		if tk.Kind == "sync" && tk.Status == "completed" && tk.ProgressPct == 100 {
			foundSyncTask = true
			break
		}
	}
	if !foundSyncTask {
		t.Fatalf("expected completed Task Center sync record on B, got %+v", tasks)
	}

	// 2. Seed a second fast-hash-first file (empty ContentHash), throttle B
	// so we can deterministically cancel mid-transfer via CancelPeerLibrarySync,
	// verify staged .part/.meta survives with non-empty hash, then resume and
	// verify ResumedBytes > 0 and final SHA-256 integrity.
	payload2 := makeSyncPayload(384<<10, 0x77)
	_, mf2 := seedSyncedFile(t, a, libA.LibraryID, rootA, seedSyncFileSpec{
		Code: "PRG-002", Title: "Resume Two", Studio: "Kaze",
		RelPath: "Kaze/PRG-002/PRG-002.mp4", Content: payload2, WithFullHash: false,
	})
	limit := int64(256 << 10) // 256 KiB/s (~1.5s for 384 KiB)
	if _, err := b.UpdateDeviceSyncSettings(DeviceSyncSettings{RateLimitBps: &limit}); err != nil {
		t.Fatalf("UpdateDeviceSyncSettings limit: %v", err)
	}

	var cancelOnce sync.Once
	peerID := a.Config().NodeID
	unsubCancel := b.SubscribeSyncProgress(func(snaps []peersync.TransferProgress) {
		for _, s := range snaps {
			if s.Direction == peersync.TransferDirectionReceive && s.CurrentFile == "PRG-002.mp4" &&
				s.CurrentFileBytes > 0 && s.CurrentFileBytes < int64(len(payload2)) {
				// Progress subscribers run outside the engine locks. Cancel at
				// this partial read, before the next read can finish the file.
				cancelOnce.Do(func() {
					b.CancelPeerLibrarySync(libB.LibraryID, peerID)
				})
			}
		}
	})
	err = b.SyncPeerLibraryNow(ctx, libB.LibraryID, peerID)
	unsubCancel()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from mid-transfer CancelPeerLibrarySync, got %v", err)
	}

	// Verify .part exists on disk with partial bytes before resuming.
	partPath := filepath.Join(rootB, ".momo-staging", string(mf2.FileID)+".part")
	partInfo, statErr := os.Stat(partPath)
	if statErr != nil || partInfo.Size() <= 0 || partInfo.Size() >= int64(len(payload2)) {
		t.Fatalf("expected partial .part file after mid-transfer cancel, stat=%v err=%v", partInfo, statErr)
	}

	// Lift rate limit and resume; verify ResumedBytes > 0 and exact final bytes.
	zeroLimit := int64(0)
	if _, err := b.UpdateDeviceSyncSettings(DeviceSyncSettings{RateLimitBps: &zeroLimit}); err != nil {
		t.Fatalf("UpdateDeviceSyncSettings unlimited: %v", err)
	}
	var (
		resMu       sync.Mutex
		maxResumed  int64
		sawResumed2 bool
	)
	unsubResume := b.SubscribeSyncProgress(func(snaps []peersync.TransferProgress) {
		resMu.Lock()
		for _, s := range snaps {
			if s.Direction == peersync.TransferDirectionReceive && s.CurrentFile == "PRG-002.mp4" && s.ResumedBytes > 0 {
				sawResumed2 = true
				if s.ResumedBytes > maxResumed {
					maxResumed = s.ResumedBytes
				}
			}
		}
		resMu.Unlock()
	})
	defer unsubResume()

	if err := b.SyncPeerLibraryNow(ctx, libB.LibraryID, a.Config().NodeID); err != nil {
		t.Fatalf("resumed SyncPeerLibraryNow: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(rootB, "Kaze", "PRG-002", "PRG-002.mp4")); err != nil || !bytes.Equal(got, payload2) {
		t.Fatalf("resumed file 2 mismatch: err=%v len=%d", err, len(got))
	}
	resMu.Lock()
	resumedOK, resumedBytes := sawResumed2, maxResumed
	resMu.Unlock()
	if !resumedOK || resumedBytes <= 0 {
		t.Fatalf("expected ResumedBytes > 0 on resumed transfer, got ok=%v bytes=%d", resumedOK, resumedBytes)
	}
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("expected .part file cleaned up after commit, err=%v", err)
	}
}
