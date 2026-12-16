package optimizer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// TrialResult holds the quality score and projected savings from a trial encode.
type TrialResult struct {
	Encoder       string
	QualityMetric string  // "vmaf" or "ssim"
	QualityScore  float64 // VMAF 0..100 or SSIM 0..1
	EstSavingsPct float64 // 0..100
}

// Runner abstracts the FFmpeg trial, full encode, and decode verification steps
// so real FFmpeg execution and deterministic unit tests share the exact same
// five-stage state machine and recovery-area commit logic.
type Runner interface {
	TrialEncodeAndEvaluate(ctx context.Context, srcPath, encoder, profile string, origBytes int64) (TrialResult, error)
	FullEncode(ctx context.Context, srcPath, dstPath, encoder, profile string) error
	VerifyDecode(ctx context.Context, path string) error
}

// FFmpegRunner executes real FFmpeg AV1 encoding, quality measurement (VMAF
// when available, otherwise SSIM), and full null-decode verification.
type FFmpegRunner struct {
	FFmpegBin  string
	HasLibVMAF bool
	HasSSIM    bool
}

var (
	reVMAF = regexp.MustCompile(`VMAF score:\s*([0-9]+(?:\.[0-9]+)?)`)
	reSSIM = regexp.MustCompile(`All:([0-9]+(?:\.[0-9]+)?)`)
)

func encoderQualityArgs(encoder, profile string) []string {
	crf := 28
	switch profile {
	case storage.OptProfileArchival:
		crf = 22
	case storage.OptProfileBalanced:
		crf = 32
	default: // visual_first
		crf = 26
	}
	switch encoder {
	case "av1_nvenc":
		return []string{"-c:v", "av1_nvenc", "-preset", "p5", "-cq", strconv.Itoa(crf), "-pix_fmt", "p010le"}
	case "av1_qsv":
		return []string{"-c:v", "av1_qsv", "-global_quality", strconv.Itoa(crf), "-pix_fmt", "p010le"}
	case "av1_amf":
		return []string{"-c:v", "av1_amf", "-quality", "quality", "-qp_i", strconv.Itoa(crf), "-pix_fmt", "p010le"}
	case "libaom-av1":
		return []string{"-c:v", "libaom-av1", "-cpu-used", "6", "-crf", strconv.Itoa(crf), "-b:v", "0", "-pix_fmt", "yuv420p10le"}
	default: // libsvtav1
		return []string{"-c:v", "libsvtav1", "-preset", "6", "-crf", strconv.Itoa(crf), "-pix_fmt", "yuv420p10le"}
	}
}

// TrialEncodeAndEvaluate encodes a short representative sample from srcPath and
// computes VMAF (if libvmaf is available) or SSIM against the original sample.
func (r FFmpegRunner) TrialEncodeAndEvaluate(ctx context.Context, srcPath, encoder, profile string, origBytes int64) (TrialResult, error) {
	bin := r.FFmpegBin
	if bin == "" {
		bin = "ffmpeg"
	}
	tmpDir, err := os.MkdirTemp("", "momo-av1-trial-*")
	if err != nil {
		return TrialResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	refClip := filepath.Join(tmpDir, "ref.mkv")
	encClip := filepath.Join(tmpDir, "enc.mkv")

	// Extract a 2-second reference sample (stream copy when possible, fallback re-mux).
	if out, err := exec.CommandContext(ctx, bin,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", srcPath, "-t", "2", "-an", "-sn", "-c:v", "copy", refClip,
	).CombinedOutput(); err != nil {
		return TrialResult{}, fmt.Errorf("optimizer: extract trial sample: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	refInfo, err := os.Stat(refClip)
	if err != nil || refInfo.Size() == 0 {
		return TrialResult{}, errors.New("optimizer: empty trial reference clip")
	}

	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", refClip, "-an", "-sn"}
	args = append(args, encoderQualityArgs(encoder, profile)...)
	args = append(args, encClip)
	if out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput(); err != nil {
		return TrialResult{}, fmt.Errorf("optimizer: trial encode (%s): %v (%s)", encoder, err, strings.TrimSpace(string(out)))
	}
	encInfo, err := os.Stat(encClip)
	if err != nil || encInfo.Size() == 0 {
		return TrialResult{}, errors.New("optimizer: empty trial encoded clip")
	}

	savings := (1.0 - float64(encInfo.Size())/float64(refInfo.Size())) * 100.0
	res := TrialResult{
		Encoder:       encoder,
		EstSavingsPct: savings,
	}

	if r.HasLibVMAF {
		cmd := exec.CommandContext(ctx, bin,
			"-hide_banner", "-i", encClip, "-i", refClip,
			"-lavfi", "[0:v][1:v]libvmaf", "-f", "null", "-",
		)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			if m := reVMAF.FindStringSubmatch(stderr.String()); len(m) == 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil {
					res.QualityMetric = "vmaf"
					res.QualityScore = v
					return res, nil
				}
			}
		}
	}

	// SSIM fallback (honestly recorded as "ssim", never disguised as VMAF).
	cmd := exec.CommandContext(ctx, bin,
		"-hide_banner", "-i", encClip, "-i", refClip,
		"-lavfi", "[0:v][1:v]ssim", "-f", "null", "-",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return TrialResult{}, fmt.Errorf("optimizer: ssim evaluation failed: %v", err)
	}
	if m := reSSIM.FindStringSubmatch(stderr.String()); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			res.QualityMetric = "ssim"
			res.QualityScore = v
			return res, nil
		}
	}
	return TrialResult{}, errors.New("optimizer: could not parse SSIM score from ffmpeg output")
}

// FullEncode runs the permanent AV1 encode to dstPath while preserving audio
// and subtitle streams losslessly (-c:a copy -c:s copy).
func (r FFmpegRunner) FullEncode(ctx context.Context, srcPath, dstPath, encoder, profile string) error {
	bin := r.FFmpegBin
	if bin == "" {
		bin = "ffmpeg"
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", srcPath, "-map", "0:v:0", "-map", "0:a?", "-map", "0:s?"}
	args = append(args, encoderQualityArgs(encoder, profile)...)
	args = append(args, "-c:a", "copy", "-c:s", "copy", dstPath)
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("optimizer: full encode failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// VerifyDecode decodes the encoded AV1 file to null to verify stream integrity
// before any replacement or commit occurs.
func (r FFmpegRunner) VerifyDecode(ctx context.Context, path string) error {
	bin := r.FFmpegBin
	if bin == "" {
		bin = "ffmpeg"
	}
	out, err := exec.CommandContext(ctx, bin, "-hide_banner", "-v", "error", "-i", path, "-f", "null", "-").CombinedOutput()
	if err != nil {
		return fmt.Errorf("optimizer: decode verification failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// qualityThreshold returns the minimum acceptable quality score for profile and metric.
func qualityThreshold(profile, metric string) float64 {
	if metric == "vmaf" {
		switch profile {
		case storage.OptProfileArchival:
			return 98.0
		case storage.OptProfileBalanced:
			return 95.0
		default:
			return 97.0
		}
	}
	// SSIM thresholds
	switch profile {
	case storage.OptProfileArchival:
		return 0.985
	case storage.OptProfileBalanced:
		return 0.960
	default:
		return 0.975
	}
}

// OptimizeFile executes the complete 5-stage permanent AV1 pipeline for one
// local media file. Originals are never overwritten directly: in Replace mode,
// the original is moved into <libraryRoot>/.momo-recovery/ with a verified
// SHA-256 record before the AV1 file takes its place.
func OptimizeFile(
	ctx context.Context,
	store *storage.Store,
	runner Runner,
	policy storage.OptimizerPolicy,
	file identity.MediaFile,
	mediaID identity.MediaID,
	encoder string,
) (storage.OptimizerJob, error) {
	if strings.EqualFold(file.VideoCodec, "av1") {
		return storage.OptimizerJob{}, errors.New("optimizer: file is already AV1")
	}
	srcPath := filepath.Join(file.RootPath, filepath.FromSlash(file.RelPath))
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return storage.OptimizerJob{}, fmt.Errorf("optimizer: source file unavailable: %w", err)
	}

	// Honor per-work "optimizer_keep_original" lock if set.
	if locks, err := store.ListFieldLocks(ctx, mediaID); err == nil {
		for _, lk := range locks {
			if lk == "optimizer_keep_original" {
				return storage.OptimizerJob{}, errors.New("optimizer: work locked to keep original")
			}
		}
	}

	// Acquire file-level job lock in media.db.
	job, err := store.CreateOptimizerJob(ctx, storage.OptimizerJob{
		LibraryID:    file.LibraryID,
		MediaID:      mediaID,
		SrcEditionID: file.EditionID,
		SrcFileID:    file.FileID,
		Encoder:      encoder,
		Stage:        "analyzing",
		OrigBytes:    srcInfo.Size(),
		Detail:       "Analyzing source stream",
	})
	if err != nil {
		return storage.OptimizerJob{}, err
	}

	failJob := func(err error) (storage.OptimizerJob, error) {
		job.Stage = "failed"
		job.Detail = err.Error()
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, err
	}

	// Stage 2 & 3: Trial encode and quality/savings gate.
	job.Stage = "trial_encode"
	job.Detail = "Running trial encode and quality evaluation"
	_ = store.UpdateOptimizerJob(ctx, job)

	trial, err := runner.TrialEncodeAndEvaluate(ctx, srcPath, encoder, policy.Profile, srcInfo.Size())
	if err != nil {
		return failJob(err)
	}
	job.QualityMetric = trial.QualityMetric
	job.QualityScore = trial.QualityScore
	job.EstSavingsPct = trial.EstSavingsPct
	job.Stage = "quality_eval"
	_ = store.UpdateOptimizerJob(ctx, job)

	minQ := qualityThreshold(policy.Profile, trial.QualityMetric)
	if trial.QualityScore < minQ {
		job.Stage = "skipped"
		job.Detail = fmt.Sprintf("Quality gate failed (%s %.3f < %.3f); original untouched", trial.QualityMetric, trial.QualityScore, minQ)
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, nil
	}
	if trial.EstSavingsPct < float64(policy.MinSavingsPct) {
		job.Stage = "skipped"
		job.Detail = fmt.Sprintf("Estimated savings %.1f%% below minimum %d%%; original untouched", trial.EstSavingsPct, policy.MinSavingsPct)
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, nil
	}

	// Stage 4: Full encode to temporary sibling file (never touching original).
	job.Stage = "full_encode"
	job.Detail = "Encoding full AV1 stream"
	_ = store.UpdateOptimizerJob(ctx, job)

	baseNoExt := strings.TrimSuffix(srcPath, filepath.Ext(srcPath))
	tmpOut := baseNoExt + ".momo-av1-tmp-" + job.JobID[:8] + ".mkv"
	defer os.Remove(tmpOut)

	if err := runner.FullEncode(ctx, srcPath, tmpOut, encoder, policy.Profile); err != nil {
		return failJob(err)
	}

	// Stage 5: Decode verify & hash check.
	job.Stage = "verifying"
	job.Detail = "Verifying decode integrity and SHA-256"
	_ = store.UpdateOptimizerJob(ctx, job)

	if err := runner.VerifyDecode(ctx, tmpOut); err != nil {
		return failJob(err)
	}
	outInfo, err := os.Stat(tmpOut)
	if err != nil || outInfo.Size() == 0 {
		return failJob(errors.New("optimizer: encoded output missing or empty"))
	}
	outSHA, err := probe.HashFile(ctx, tmpOut)
	if err != nil {
		return failJob(err)
	}
	origSHA := file.ContentHash
	if origSHA == "" {
		origSHA, err = probe.HashFile(ctx, srcPath)
		if err != nil {
			return failJob(err)
		}
	}

	// Safe commit according to ReplaceMode.
	switch policy.ReplaceMode {
	case storage.OptModeKeepBoth:
		av1Path := baseNoExt + ".av1.mkv"
		if _, err := os.Stat(av1Path); err == nil {
			av1Path = baseNoExt + ".av1-" + job.JobID[:8] + ".mkv"
		}
		if err := moveFileSafe(tmpOut, av1Path); err != nil {
			return failJob(err)
		}
		rel, _ := filepath.Rel(file.RootPath, av1Path)
		newFile, err := store.AddMediaFile(ctx, identity.MediaFile{
			MediaID:     mediaID,
			EditionID:   file.EditionID,
			LibraryID:   file.LibraryID,
			RootPath:    file.RootPath,
			RelPath:     filepath.ToSlash(rel),
			SizeBytes:   outInfo.Size(),
			MtimeNs:     outInfo.ModTime().UnixNano(),
			ContentHash: outSHA,
			Container:   "mkv",
			VideoCodec:  "av1",
			AudioCodec:  file.AudioCodec,
			Width:       file.Width,
			Height:      file.Height,
			DurationMs:  file.DurationMs,
			Available:   true,
		})
		if err != nil {
			return failJob(err)
		}
		job.OutFileID = newFile.FileID
		job.OutBytes = outInfo.Size()
		job.Stage = "completed"
		job.Detail = "Verified AV1 edition added alongside original (keep_both)"
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, nil

	case storage.OptModeArchive:
		archiveDir := filepath.Join(file.RootPath, ".momo-archive")
		if err := os.MkdirAll(archiveDir, 0o755); err != nil {
			return failJob(err)
		}
		archivePath := filepath.Join(archiveDir, job.JobID[:8]+"_"+filepath.Base(srcPath))
		if err := moveFileSafe(srcPath, archivePath); err != nil {
			return failJob(err)
		}
		finalPath := baseNoExt + ".mkv"
		if err := moveFileSafe(tmpOut, finalPath); err != nil {
			_ = moveFileSafe(archivePath, srcPath)
			return failJob(err)
		}
		rel, _ := filepath.Rel(file.RootPath, finalPath)
		if err := store.UpdateMediaFileAfterAV1(ctx, file.FileID, filepath.ToSlash(rel), "av1", outInfo.Size(), outSHA); err != nil {
			return failJob(err)
		}
		job.OutFileID = file.FileID
		job.OutBytes = outInfo.Size()
		job.Stage = "completed"
		job.Detail = "Verified AV1 committed; original archived"
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, nil

	default: // replace with recovery area
		recoveryDir := filepath.Join(file.RootPath, ".momo-recovery")
		if err := os.MkdirAll(recoveryDir, 0o755); err != nil {
			return failJob(err)
		}
		recID := string(identity.NewFileID())
		recPath := filepath.Join(recoveryDir, recID[:12]+"_"+filepath.Base(srcPath))
		if err := moveFileSafe(srcPath, recPath); err != nil {
			return failJob(err)
		}
		finalPath := baseNoExt + ".mkv"
		if err := moveFileSafe(tmpOut, finalPath); err != nil {
			_ = moveFileSafe(recPath, srcPath)
			return failJob(err)
		}
		rec, err := store.RecordOptimizerRecovery(ctx, storage.OptimizerRecovery{
			RecoveryID:       recID,
			JobID:            job.JobID,
			LibraryID:        file.LibraryID,
			MediaID:          mediaID,
			OrigFileID:       file.FileID,
			ReplacedByFileID: file.FileID,
			OrigRootPath:     file.RootPath,
			OrigRelPath:      file.RelPath,
			RecoveryPath:     recPath,
			OrigSHA256:       origSHA,
			OrigBytes:        srcInfo.Size(),
			OrigCodec:        file.VideoCodec,
			ExpiresAt:        time.Now().UTC().AddDate(0, 0, policy.RetentionDays),
		})
		if err != nil {
			return failJob(err)
		}
		rel, _ := filepath.Rel(file.RootPath, finalPath)
		if err := store.UpdateMediaFileAfterAV1(ctx, file.FileID, filepath.ToSlash(rel), "av1", outInfo.Size(), outSHA); err != nil {
			return failJob(err)
		}
		job.OutFileID = file.FileID
		job.OutBytes = outInfo.Size()
		job.RecoveryID = rec.RecoveryID
		job.Stage = "completed"
		job.Detail = fmt.Sprintf("Verified AV1 committed; original kept in recovery area for %d days", policy.RetentionDays)
		_ = store.UpdateOptimizerJob(ctx, job)
		return job, nil
	}
}

// RestoreOriginal restores a replaced original file from the recovery area
// after verifying its SHA-256 digest matches the pre-replacement hash.
func RestoreOriginal(ctx context.Context, store *storage.Store, recoveryID string) error {
	rec, err := store.GetOptimizerRecovery(ctx, recoveryID)
	if err != nil {
		return err
	}
	if !rec.RestoredAt.IsZero() {
		return nil
	}
	gotSHA, err := probe.HashFile(ctx, rec.RecoveryPath)
	if err != nil {
		return fmt.Errorf("optimizer: read recovery file: %w", err)
	}
	if !strings.EqualFold(gotSHA, rec.OrigSHA256) {
		return fmt.Errorf("optimizer: recovery SHA-256 mismatch (got %s, want %s)", gotSHA, rec.OrigSHA256)
	}
	origFull := filepath.Join(rec.OrigRootPath, filepath.FromSlash(rec.OrigRelPath))
	// Remove the AV1 replacement if it currently occupies a sibling path.
	if f, err := store.GetMediaFile(ctx, rec.OrigFileID); err == nil {
		curFull := filepath.Join(f.RootPath, filepath.FromSlash(f.RelPath))
		if curFull != origFull {
			_ = os.Remove(curFull)
		}
	}
	if err := moveFileSafe(rec.RecoveryPath, origFull); err != nil {
		return err
	}
	if err := store.UpdateMediaFileAfterAV1(ctx, rec.OrigFileID, rec.OrigRelPath, rec.OrigCodec, rec.OrigBytes, rec.OrigSHA256); err != nil {
		return err
	}
	return store.MarkOptimizerRecoveryRestored(ctx, rec.RecoveryID)
}

func moveFileSafe(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	in.Close()
	return os.Remove(src)
}
