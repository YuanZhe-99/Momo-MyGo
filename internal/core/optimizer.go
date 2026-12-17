package core

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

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

// OptimizeLibraryEligible scans libID for non-AV1 eligible media files and runs
// the 5-stage verified AV1 pipeline using the best probed local encoder.
func (n *Node) OptimizeLibraryEligible(ctx context.Context, libID identity.LibraryID, maxFiles int) ([]storage.OptimizerJob, error) {
	return n.optimizeEligible(ctx, libID, "", maxFiles)
}

// OptimizeWorkEligible runs the 5-stage verified AV1 pipeline strictly for
// non-AV1 files belonging to mediaID inside libID.
func (n *Node) OptimizeWorkEligible(ctx context.Context, libID identity.LibraryID, mediaID identity.MediaID, maxFiles int) ([]storage.OptimizerJob, error) {
	return n.optimizeEligible(ctx, libID, mediaID, maxFiles)
}

func (n *Node) optimizeEligible(ctx context.Context, libID identity.LibraryID, onlyMedia identity.MediaID, maxFiles int) ([]storage.OptimizerJob, error) {
	pol, err := n.store.GetOptimizerPolicy(ctx, libID)
	if err != nil {
		return nil, err
	}
	if !pol.Enabled {
		return nil, errors.New("core: AV1 auto-optimizer is disabled for this library")
	}
	rep := optimizer.ProbeEncoders(ctx, "")
	if !rep.FFmpegFound || rep.Preferred == "" {
		return nil, errors.New("core: no working AV1 encoder available on this machine")
	}
	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return nil, err
	}
	var lib storage.Library
	for _, l := range libs {
		if l.LibraryID == libID {
			lib = l
			break
		}
	}
	if lib.LibraryID == "" {
		return nil, fmt.Errorf("core: library %q not found", libID)
	}
	if maxFiles <= 0 {
		maxFiles = 5
	}
	runner := optimizer.FFmpegRunner{
		FFmpegBin:  rep.FFmpegPath,
		HasLibVMAF: rep.HasLibVMAF,
		HasSSIM:    rep.HasSSIM,
	}
	var jobs []storage.OptimizerJob
	for _, root := range lib.Roots {
		files, _ := n.store.ListLibraryRootFiles(ctx, lib.LibraryID, root)
		for _, mf := range files {
			if len(jobs) >= maxFiles {
				break
			}
			if !mf.Available || strings.EqualFold(mf.VideoCodec, "av1") {
				continue
			}
			if onlyMedia != "" && mf.MediaID != onlyMedia {
				continue
			}
			job, err := optimizer.OptimizeFile(ctx, n.store, runner, pol, mf, mf.MediaID, rep.Preferred)
			if err != nil && job.JobID == "" {
				continue
			}
			jobs = append(jobs, job)
		}
	}
	n.notify()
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
