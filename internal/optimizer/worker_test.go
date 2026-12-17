package optimizer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func TestRemoteWorkerDistributedEncodeAndCleanup(t *testing.T) {
	ctx := context.Background()
	idWorker, _ := peer.LoadOrCreateIdentity(t.TempDir(), identity.NewNodeID())
	idCaller, _ := peer.LoadOrCreateIdentity(t.TempDir(), identity.NewNodeID())
	stW, _ := storage.Open(ctx, t.TempDir(), idWorker.NodeID, nil)
	defer stW.Close()
	stC, _ := storage.Open(ctx, t.TempDir(), idCaller.NodeID, nil)
	defer stC.Close()

	libW, _ := stW.CreateLibrary(ctx, storage.Library{Name: "WorkerLib", Roots: []string{t.TempDir()}})
	workDir := t.TempDir()
	outBytes := []byte("COMPRESSED-AV1")
	srvW := peer.NewServer(idWorker, "Worker", stW, nil)
	MountWorkerRoutesWithRunner(srvW, stW, workDir,
		func(context.Context) ProbeReport {
			return ProbeReport{FFmpegFound: true, Preferred: "libsvtav1"}
		},
		func(ProbeReport) Runner {
			return stubRunner{
				trial:    TrialResult{Encoder: "libsvtav1", QualityMetric: "ssim", QualityScore: 0.99, EstSavingsPct: 60},
				outBytes: outBytes,
			}
		},
	)
	if err := srvW.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srvW.Stop(ctx)

	inv, _ := srvW.IssuePairingInvite(5 * time.Minute)
	pairedW, err := peer.PairWithPeer(ctx, idCaller, "Caller", "", srvW.Addr(), inv.Code, idWorker.CertSHA256)
	if err != nil {
		t.Fatal(err)
	}
	_ = stC.UpsertPairedPeer(ctx, pairedW)

	rootC := t.TempDir()
	origBytes := bytes.Repeat([]byte("RAW-H264-FRAME-"), 20)
	libC, midC, mfC := seedOptimizerWork(t, stC, rootC, "REM-001.mp4", origBytes)
	pol := storage.DefaultOptimizerPolicy(libC.LibraryID)
	pol.Enabled = true
	pol.ReplaceMode = storage.OptModeKeepBoth

	// Without can_av1 -> fails with ErrWorkerPermissionDenied and leaves original intact.
	rrDenied := &RemoteRunner{LocalID: idCaller, Remote: pairedW, PollInterval: 20 * time.Millisecond}
	if _, err := OptimizeFileWithOptions(ctx, stC, rrDenied, pol, mfC, midC, "libsvtav1", pairedW.NodeID, nil); !errors.Is(err, ErrWorkerPermissionDenied) {
		t.Fatalf("expected ErrWorkerPermissionDenied, got %v", err)
	}

	// Grant can_av1 -> full remote encode succeeds and cleans up worker staging dir.
	_ = stW.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{
		NodeID: idCaller.NodeID, LibraryID: libW.LibraryID, CanAV1: true,
	})
	rr := &RemoteRunner{LocalID: idCaller, Remote: pairedW, PollInterval: 20 * time.Millisecond}
	job, err := OptimizeFileWithOptions(ctx, stC, rr, pol, mfC, midC, "libsvtav1", pairedW.NodeID, nil)
	if err != nil || job.Stage != "completed" || job.WorkerNodeID != pairedW.NodeID {
		t.Fatalf("remote OptimizeFileWithOptions = %+v err=%v", job, err)
	}
	got, err := os.ReadFile(job.FinalPath)
	if err != nil || !bytes.Equal(got, outBytes) {
		t.Fatalf("downloaded output mismatch: err=%v len=%d", err, len(got))
	}
	if entries, _ := os.ReadDir(workDir); len(entries) != 0 {
		t.Fatalf("expected remote worker workDir cleaned up, found %d entries", len(entries))
	}
}

func TestPurgeExpiredRecoveriesAndRemoteArchiveHook(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	st, _ := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	defer st.Close()

	root := t.TempDir()
	origBytes := []byte("ORIGINAL-VIDEO-BYTES-FOR-PURGE-TEST")
	lib, mid, mf := seedOptimizerWork(t, st, root, "PRG-001.mp4", origBytes)
	repPath := filepath.Join(root, "PRG-001.mkv")
	_ = os.WriteFile(repPath, []byte("AV1-SMALL"), 0o600)
	recDir := filepath.Join(root, ".momo-recovery")
	_ = os.MkdirAll(recDir, 0o755)
	recExpired := filepath.Join(recDir, "exp_PRG-001.mp4")
	_ = os.WriteFile(recExpired, origBytes, 0o600)
	origSHA, _ := probe.HashFile(ctx, recExpired)

	job, _ := st.CreateOptimizerJob(ctx, storage.OptimizerJob{
		LibraryID: lib.LibraryID, MediaID: mid, SrcEditionID: mf.EditionID, SrcFileID: mf.FileID,
		Stage: "completed", OrigBytes: int64(len(origBytes)),
	})
	_, _ = st.RecordOptimizerRecovery(ctx, storage.OptimizerRecovery{
		JobID: job.JobID, LibraryID: lib.LibraryID, MediaID: mid, OrigFileID: mf.FileID,
		OrigRootPath: root, OrigRelPath: "PRG-001.mp4", RecoveryPath: recExpired,
		OrigSHA256: origSHA, OrigBytes: int64(len(origBytes)),
		ReplacedRelPath: "PRG-001.mkv", State: "committed",
		ExpiresAt: now.Add(-time.Hour),
	})
	// needs_attention entry past deadline must NEVER be purged.
	recAttn := filepath.Join(recDir, "attn_PRG-001.mp4")
	_ = os.WriteFile(recAttn, origBytes, 0o600)
	_, _ = st.RecordOptimizerRecovery(ctx, storage.OptimizerRecovery{
		JobID: job.JobID, LibraryID: lib.LibraryID, MediaID: mid, OrigFileID: mf.FileID,
		OrigRootPath: root, OrigRelPath: "PRG-001.mp4", RecoveryPath: recAttn,
		OrigSHA256: origSHA, OrigBytes: int64(len(origBytes)),
		ReplacedRelPath: "PRG-001.mkv", State: "needs_attention",
		ExpiresAt: now.Add(-24 * time.Hour),
	})

	cnt, freed, err := PurgeExpiredRecoveries(ctx, st)
	if err != nil || cnt != 1 || freed != int64(len(origBytes)) {
		t.Fatalf("PurgeExpiredRecoveries = (%d, %d, %v), want (1, %d, nil)", cnt, freed, err, len(origBytes))
	}
	if _, err := os.Stat(recExpired); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expired recovery file should have been deleted")
	}
	if _, err := os.Stat(recAttn); err != nil {
		t.Fatal("needs_attention recovery file must NOT be deleted")
	}

	// FreeDiskBytes returns > 0 on valid temp dir.
	if free, err := FreeDiskBytes(root); err != nil || free == 0 {
		t.Fatalf("FreeDiskBytes = (%d, %v), want > 0", free, err)
	}

	// OptModeArchive with failing archiveFn leaves original completely untouched.
	root2 := t.TempDir()
	orig2 := bytes.Repeat([]byte("ARCHIVE-ME-"), 30)
	lib2, mid2, mf2 := seedOptimizerWork(t, st, root2, "ARC-101.mp4", orig2)
	pol2 := storage.DefaultOptimizerPolicy(lib2.LibraryID)
	pol2.Enabled = true
	pol2.ReplaceMode = storage.OptModeArchive
	runner := stubRunner{
		trial:    TrialResult{Encoder: "libsvtav1", QualityMetric: "ssim", QualityScore: 0.99, EstSavingsPct: 70},
		outBytes: []byte("TINY-AV1"),
	}
	if _, err := OptimizeFileWithOptions(ctx, st, runner, pol2, mf2, mid2, "libsvtav1", "", func(context.Context, identity.MediaFile, string) error {
		return errors.New("remote archive offline")
	}); err == nil {
		t.Fatal("expected error when archiveFn fails")
	}
	if _, err := os.Stat(filepath.Join(root2, "ARC-101.mp4")); err != nil {
		t.Fatal("original file must remain untouched when archiveFn fails")
	}

	// Succeeding archiveFn commits AV1 and removes temporary local .momo-archive copy.
	archiveCalled := false
	job2, err := OptimizeFileWithOptions(ctx, st, runner, pol2, mf2, mid2, "libsvtav1", "", func(context.Context, identity.MediaFile, string) error {
		archiveCalled = true
		return nil
	})
	if err != nil || !archiveCalled || job2.Stage != "completed" {
		t.Fatalf("archiveFn success = %+v called=%v err=%v", job2, archiveCalled, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root2, ".momo-archive")); len(entries) != 0 {
		t.Fatalf("expected temporary local archive cleaned after remote archive commit, got %d files", len(entries))
	}
}
