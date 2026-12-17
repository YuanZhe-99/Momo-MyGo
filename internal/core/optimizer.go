package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/backup"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// RemoteWorkerCap pairs an online peer node with its probed AV1 capabilities.
type RemoteWorkerCap struct {
	Peer   storage.PairedPeer    `json:"peer"`
	Report optimizer.ProbeReport `json:"report"`
}

func isHardwareAV1Encoder(enc string) bool {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "av1_nvenc", "av1_qsv", "av1_amf":
		return true
	default:
		return false
	}
}

// ProbeAV1Encoders probes real synthetic AV1 encoding capabilities and VMAF/SSIM
// filter support on the local machine.
func (n *Node) ProbeAV1Encoders(ctx context.Context) optimizer.ProbeReport {
	return optimizer.ProbeEncoders(ctx, "")
}

// GetOptimizerPolicy returns the permanent AV1 optimization policy for libID.
func (n *Node) GetOptimizerPolicy(ctx context.Context, libID identity.LibraryID) (storage.OptimizerPolicy, error) {
	return n.store.GetOptimizerPolicy(ctx, libID)
}

// UpsertOptimizerPolicy updates per-library AV1 optimization policy settings.
func (n *Node) UpsertOptimizerPolicy(ctx context.Context, p storage.OptimizerPolicy) (storage.OptimizerPolicy, error) {
	out, err := n.store.UpsertOptimizerPolicy(ctx, p)
	if err != nil {
		return storage.OptimizerPolicy{}, err
	}
	n.notify()
	return out, nil
}

// ListOptimizerJobs returns recent permanent AV1 optimization jobs.
func (n *Node) ListOptimizerJobs(ctx context.Context, limit int) ([]storage.OptimizerJob, error) {
	return n.store.ListOptimizerJobs(ctx, limit)
}

// ListOptimizerRecoveries returns all un-restored original files currently held
// in library recovery areas.
func (n *Node) ListOptimizerRecoveries(ctx context.Context) ([]storage.OptimizerRecovery, error) {
	return n.store.ListActiveOptimizerRecoveries(ctx)
}

// ListRemoteAV1Workers queries online paired peers that have granted can_av1
// for their probed AV1 encoder capabilities.
func (n *Node) ListRemoteAV1Workers(ctx context.Context) ([]RemoteWorkerCap, error) {
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return nil, err
	}
	var out []RemoteWorkerCap
	for _, p := range peers {
		if !p.Online || p.Address == "" {
			continue
		}
		pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rep, err := optimizer.FetchPeerCapabilities(pctx, n.peerID, p)
		cancel()
		if err != nil || rep.Preferred == "" {
			continue
		}
		out = append(out, RemoteWorkerCap{Peer: p, Report: rep})
	}
	return out, nil
}

// PurgeExpiredOptimizerRecoveries deletes committed recovery-area originals past
// their retention deadline while preserving offline roots and conflicts.
func (n *Node) PurgeExpiredOptimizerRecoveries(ctx context.Context) (int, int64, error) {
	cnt, freed, err := optimizer.PurgeExpiredRecoveries(ctx, n.store)
	if cnt > 0 {
		n.notify()
	}
	return cnt, freed, err
}

func (n *Node) triggerAutoOptimize(libID identity.LibraryID) {
	n.optAutoMu.Lock()
	if n.optAutoRunning == nil {
		n.optAutoRunning = map[identity.LibraryID]bool{}
	}
	if n.optAutoRunning[libID] {
		n.optAutoMu.Unlock()
		return
	}
	n.optAutoRunning[libID] = true
	n.optAutoMu.Unlock()

	bg := n.bgCtx
	if bg == nil {
		bg = context.Background()
	}
	go func() {
		defer func() {
			n.optAutoMu.Lock()
			delete(n.optAutoRunning, libID)
			n.optAutoMu.Unlock()
		}()
		_, _ = n.OptimizeLibraryEligibleAuto(bg, libID)
	}()
}

// OptimizeLibraryEligibleAuto runs permanent AV1 optimization in background
// mode, honoring OnlyOnAC, OnlyWhenIdle (>= 5 min), and active playback deferral.
func (n *Node) OptimizeLibraryEligibleAuto(ctx context.Context, libID identity.LibraryID) ([]storage.OptimizerJob, error) {
	return n.optimizeEligible(ctx, libID, "", 0, true)
}

// OptimizeLibraryEligible scans libID for non-AV1 eligible media files and runs
// the 5-stage verified AV1 pipeline using the best local or remote worker.
// Notes: maxFiles <= 0 processes all eligible files.
func (n *Node) OptimizeLibraryEligible(ctx context.Context, libID identity.LibraryID, maxFiles int) ([]storage.OptimizerJob, error) {
	return n.optimizeEligible(ctx, libID, "", maxFiles, false)
}

// OptimizeWorkEligible runs the 5-stage verified AV1 pipeline strictly for
// non-AV1 files belonging to mediaID inside libID.
func (n *Node) OptimizeWorkEligible(ctx context.Context, libID identity.LibraryID, mediaID identity.MediaID, maxFiles int) ([]storage.OptimizerJob, error) {
	return n.optimizeEligible(ctx, libID, mediaID, maxFiles, false)
}

func (n *Node) shouldDeferBackgroundOpt(pol storage.OptimizerPolicy) bool {
	if n.IsPlaybackActive() {
		return true
	}
	if !pol.OnlyOnAC && !pol.OnlyWhenIdle {
		return false
	}
	snap := n.resourceSnapshot()
	if pol.OnlyOnAC && snap.OnBattery {
		return true
	}
	if pol.OnlyWhenIdle && snap.IdleTime < 5*time.Minute {
		return true
	}
	return false
}

func (n *Node) optimizeEligible(ctx context.Context, libID identity.LibraryID, onlyMedia identity.MediaID, maxFiles int, background bool) ([]storage.OptimizerJob, error) {
	pol, err := n.store.GetOptimizerPolicy(ctx, libID)
	if err != nil {
		return nil, err
	}
	if !pol.Enabled {
		return nil, errors.New("core: AV1 auto-optimizer is disabled for this library")
	}
	if background && n.shouldDeferBackgroundOpt(pol) {
		return nil, nil
	}
	rep := optimizer.ProbeEncoders(ctx, "")
	chosenEncoder := ""
	var localVerify optimizer.Runner
	if rep.FFmpegFound && rep.Preferred != "" {
		chosenEncoder = rep.Preferred
		localVerify = optimizer.FFmpegRunner{
			FFmpegBin:  rep.FFmpegPath,
			HasLibVMAF: rep.HasLibVMAF,
			HasSSIM:    rep.HasSSIM,
			MaxThreads: pol.MaxThreads,
		}
	}
	var remotePeer *storage.PairedPeer
	var workerNodeID identity.NodeID
	if pol.AllowRemoteWorkers && (chosenEncoder == "" || !isHardwareAV1Encoder(chosenEncoder)) {
		workers, _ := n.ListRemoteAV1Workers(ctx)
		for i := range workers {
			w := workers[i]
			if chosenEncoder == "" || (isHardwareAV1Encoder(w.Report.Preferred) && !isHardwareAV1Encoder(chosenEncoder)) {
				p := w.Peer
				remotePeer = &p
				chosenEncoder = w.Report.Preferred
				workerNodeID = p.NodeID
				if isHardwareAV1Encoder(chosenEncoder) {
					break
				}
			}
		}
	}
	if chosenEncoder == "" {
		return nil, errors.New("core: no working AV1 encoder available locally or on authorized peers")
	}
	lib, err := n.findLibrary(ctx, libID)
	if err != nil {
		return nil, err
	}
	var eligible []identity.MediaFile
	minFreeBytes := uint64(0)
	if pol.MinFreeGB > 0 {
		minFreeBytes = uint64(pol.MinFreeGB) << 30
	}
	for _, root := range lib.Roots {
		if minFreeBytes > 0 {
			if free, ferr := optimizer.FreeDiskBytes(root); ferr == nil && free < minFreeBytes {
				continue
			}
		}
		files, _ := n.store.ListLibraryRootFiles(ctx, lib.LibraryID, root)
		for _, mf := range files {
			if !mf.Available || strings.EqualFold(mf.VideoCodec, "av1") {
				continue
			}
			if onlyMedia != "" && mf.MediaID != onlyMedia {
				continue
			}
			eligible = append(eligible, mf)
		}
	}
	if maxFiles > 0 && len(eligible) > maxFiles {
		eligible = eligible[:maxFiles]
	}
	if len(eligible) == 0 {
		return nil, nil
	}

	var archiveFn optimizer.ArchiveFunc
	if pol.ReplaceMode == storage.OptModeArchive && pol.ArchiveNodeID != "" {
		targetPeer, perr := n.store.GetPairedPeer(ctx, pol.ArchiveNodeID)
		if perr != nil {
			return nil, fmt.Errorf("core: archive target peer unavailable: %w", perr)
		}
		archiveFn = func(actx context.Context, mf identity.MediaFile, absPath string) error {
			_, _, aerr := backup.ArchiveFileToPeer(actx, n.store, n.peerID, targetPeer, mf, absPath)
			return aerr
		}
	}

	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "av1",
		Title:     "AV1 Optimize · " + lib.Name,
		Detail:    fmt.Sprintf("0 / %d files (%s)", len(eligible), chosenEncoder),
		Status:    "running",
		LibraryID: string(lib.LibraryID),
	})
	n.notify()
	taskCtx, cleanup := n.registerTask(ctx, task.TaskID)
	defer cleanup()

	var jobs []storage.OptimizerJob
	completed := 0
	failed := 0
	deferred := false
	for i, mf := range eligible {
		if err := n.waitIfTaskPaused(taskCtx, task.TaskID); err != nil {
			_ = n.store.UpdateTask(context.Background(), task.TaskID, "cancelled", "Cancelled by user", (i*100)/len(eligible), "")
			n.notify()
			return jobs, err
		}
		if background && n.shouldDeferBackgroundOpt(pol) {
			deferred = true
			break
		}
		if minFreeBytes > 0 {
			if free, ferr := optimizer.FreeDiskBytes(mf.RootPath); ferr == nil && free < minFreeBytes {
				deferred = true
				break
			}
		}
		var runner optimizer.Runner
		if remotePeer != nil {
			runner = &optimizer.RemoteRunner{
				LocalID:     n.peerID,
				Remote:      *remotePeer,
				LocalVerify: localVerify,
			}
		} else {
			runner = localVerify
		}
		job, jerr := optimizer.OptimizeFileWithOptions(taskCtx, n.store, runner, pol, mf, mf.MediaID, chosenEncoder, workerNodeID, archiveFn)
		if jerr != nil && errors.Is(taskCtx.Err(), context.Canceled) {
			_ = n.store.UpdateTask(context.Background(), task.TaskID, "cancelled", "Cancelled by user", (i*100)/len(eligible), "")
			n.notify()
			return jobs, taskCtx.Err()
		}
		if jerr != nil && job.JobID == "" {
			continue
		}
		if job.Stage == "completed" {
			completed++
		} else if job.Stage == "failed" {
			failed++
		}
		jobs = append(jobs, job)
		pct := ((i + 1) * 100) / len(eligible)
		_ = n.store.UpdateTask(ctx, task.TaskID, "running", fmt.Sprintf("%d / %d files · %d completed", i+1, len(eligible), completed), pct, "")
	}

	finalStatus := "completed"
	if failed > 0 {
		finalStatus = "needs_attention"
	}
	detail := fmt.Sprintf("Processed %d · Completed %d · Failed %d", len(jobs), completed, failed)
	if deferred {
		detail += " · deferred (resources/playback)"
	}
	_ = n.store.UpdateTask(ctx, task.TaskID, finalStatus, detail, 100, "")
	n.notify()
	if completed > 0 || failed > 0 {
		n.emitTaskNotification("av1", task.Title, finalStatus, completed)
	}
	return jobs, nil
}

// RestoreOptimizedOriginal verifies the recovery-area SHA-256 checksum and
// restores the original media file byte-for-byte.
func (n *Node) RestoreOptimizedOriginal(ctx context.Context, recoveryID string) error {
	if err := optimizer.RestoreOriginal(ctx, n.store, recoveryID); err != nil {
		return err
	}
	n.notify()
	return nil
}
