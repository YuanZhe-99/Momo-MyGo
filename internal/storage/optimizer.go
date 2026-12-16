package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// Optimizer quality profiles and replacement modes matching PLAN.md §10 and design/Optimizer.html.
const (
	OptProfileVisualFirst = "visual_first"
	OptProfileBalanced    = "balanced"
	OptProfileArchival    = "archival"

	OptModeReplace  = "replace"
	OptModeKeepBoth = "keep_both"
	OptModeArchive  = "archive"
)

// ErrFileOptimizationLocked reports that a media file already has an active
// AV1 optimization job in progress.
var ErrFileOptimizationLocked = errors.New("storage: media file already locked by an active optimizer job")

// OptimizerPolicy defines per-library permanent AV1 optimization settings.
// Notes: Disabled by default for every library; never triggers live playback transcoding.
type OptimizerPolicy struct {
	LibraryID          identity.LibraryID `json:"libraryId"`
	Enabled            bool               `json:"enabled"`
	Profile            string             `json:"profile"`
	ReplaceMode        string             `json:"replaceMode"`
	MinSavingsPct      int                `json:"minSavingsPct"`
	RetentionDays      int                `json:"retentionDays"`
	AllowRemoteWorkers bool               `json:"allowRemoteWorkers"`
	UpdatedAt          time.Time          `json:"updatedAt"`
}

// OptimizerJob tracks one permanent AV1 encoding task across its five verified stages.
type OptimizerJob struct {
	JobID         string             `json:"jobId"`
	LibraryID     identity.LibraryID `json:"libraryId"`
	MediaID       identity.MediaID   `json:"mediaId"`
	SrcEditionID  identity.EditionID `json:"srcEditionId"`
	SrcFileID     identity.FileID    `json:"srcFileId"`
	WorkerNodeID  identity.NodeID    `json:"workerNodeId,omitempty"`
	Encoder       string             `json:"encoder,omitempty"`
	Stage         string             `json:"stage"`
	QualityMetric string             `json:"qualityMetric,omitempty"`
	QualityScore  float64            `json:"qualityScore,omitempty"`
	EstSavingsPct float64            `json:"estSavingsPct,omitempty"`
	OrigBytes     int64              `json:"origBytes"`
	OutBytes      int64              `json:"outBytes,omitempty"`
	OutFileID     identity.FileID    `json:"outFileId,omitempty"`
	RecoveryID    string             `json:"recoveryId,omitempty"`
	Detail        string             `json:"detail,omitempty"`
	CreatedAt     time.Time          `json:"createdAt"`
	UpdatedAt     time.Time          `json:"updatedAt"`
}

// OptimizerRecovery records an original file moved into the recovery area
// before committing a verified AV1 replacement.
type OptimizerRecovery struct {
	RecoveryID       string             `json:"recoveryId"`
	JobID            string             `json:"jobId"`
	LibraryID        identity.LibraryID `json:"libraryId"`
	MediaID          identity.MediaID   `json:"mediaId"`
	OrigFileID       identity.FileID    `json:"origFileId"`
	ReplacedByFileID identity.FileID    `json:"replacedByFileId,omitempty"`
	OrigRootPath     string             `json:"origRootPath"`
	OrigRelPath      string             `json:"origRelPath"`
	RecoveryPath     string             `json:"recoveryPath"`
	OrigSHA256       string             `json:"origSha256"`
	OrigBytes        int64              `json:"origBytes"`
	OrigCodec        string             `json:"origCodec"`
	ExpiresAt        time.Time          `json:"expiresAt"`
	RestoredAt       time.Time          `json:"restoredAt,omitempty"`
	CreatedAt        time.Time          `json:"createdAt"`
}

// DefaultOptimizerPolicy returns the safe default policy (disabled, visual_first,
// replace with 14-day recovery retention, 20% minimum savings gate).
func DefaultOptimizerPolicy(libID identity.LibraryID) OptimizerPolicy {
	return OptimizerPolicy{
		LibraryID:     libID,
		Enabled:       false,
		Profile:       OptProfileVisualFirst,
		ReplaceMode:   OptModeReplace,
		MinSavingsPct: 20,
		RetentionDays: 14,
	}
}

// GetOptimizerPolicy returns the configured policy for libID, or defaults if unset.
func (s *Store) GetOptimizerPolicy(ctx context.Context, libID identity.LibraryID) (OptimizerPolicy, error) {
	p := DefaultOptimizerPolicy(libID)
	var enabled, allowRemote int
	var updated int64
	err := s.mediaDB.QueryRowContext(ctx, `
		SELECT enabled, profile, replace_mode, min_savings_pct, retention_days, allow_remote_workers, updated_at
		FROM optimizer_policies WHERE library_id = ?`, string(libID),
	).Scan(&enabled, &p.Profile, &p.ReplaceMode, &p.MinSavingsPct, &p.RetentionDays, &allowRemote, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return OptimizerPolicy{}, err
	}
	p.Enabled = enabled != 0
	p.AllowRemoteWorkers = allowRemote != 0
	if updated > 0 {
		p.UpdatedAt = time.Unix(updated, 0).UTC()
	}
	return p, nil
}

// UpsertOptimizerPolicy saves per-library AV1 optimization settings.
func (s *Store) UpsertOptimizerPolicy(ctx context.Context, p OptimizerPolicy) (OptimizerPolicy, error) {
	if p.Profile == "" {
		p.Profile = OptProfileVisualFirst
	}
	if p.ReplaceMode == "" {
		p.ReplaceMode = OptModeReplace
	}
	if p.MinSavingsPct <= 0 {
		p.MinSavingsPct = 20
	}
	if p.RetentionDays <= 0 {
		p.RetentionDays = 14
	}
	now := s.nowUnix()
	p.UpdatedAt = time.Unix(now, 0).UTC()
	_, err := s.mediaDB.ExecContext(ctx, `
		INSERT INTO optimizer_policies
			(library_id, enabled, profile, replace_mode, min_savings_pct, retention_days, allow_remote_workers, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(library_id) DO UPDATE SET
			enabled = excluded.enabled,
			profile = excluded.profile,
			replace_mode = excluded.replace_mode,
			min_savings_pct = excluded.min_savings_pct,
			retention_days = excluded.retention_days,
			allow_remote_workers = excluded.allow_remote_workers,
			updated_at = excluded.updated_at`,
		string(p.LibraryID), boolInt(p.Enabled), p.Profile, p.ReplaceMode,
		p.MinSavingsPct, p.RetentionDays, boolInt(p.AllowRemoteWorkers), now,
	)
	if err != nil {
		return OptimizerPolicy{}, err
	}
	_, _ = s.mediaDB.ExecContext(ctx, `UPDATE libraries SET av1_enabled = ?, updated_at = ? WHERE library_id = ?`,
		boolInt(p.Enabled), now, string(p.LibraryID))
	return p, nil
}

// CreateOptimizerJob inserts a new AV1 optimization job if srcFileID does not
// already have an active (non-terminal) job.
func (s *Store) CreateOptimizerJob(ctx context.Context, j OptimizerJob) (OptimizerJob, error) {
	if j.JobID == "" {
		j.JobID = string(identity.NewFileID())
	}
	if j.Stage == "" {
		j.Stage = "queued"
	}
	now := s.nowUnix()
	j.CreatedAt = time.Unix(now, 0).UTC()
	j.UpdatedAt = j.CreatedAt

	tx, err := s.mediaDB.BeginTx(ctx, nil)
	if err != nil {
		return OptimizerJob{}, err
	}
	defer tx.Rollback()

	var active int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM optimizer_jobs
		WHERE src_file_id = ? AND stage NOT IN ('completed', 'skipped', 'failed', 'restored')`,
		string(j.SrcFileID),
	).Scan(&active); err != nil {
		return OptimizerJob{}, err
	}
	if active > 0 {
		return OptimizerJob{}, ErrFileOptimizationLocked
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO optimizer_jobs
			(job_id, library_id, media_id, src_edition_id, src_file_id, worker_node_id, encoder, stage,
			 quality_metric, quality_score, est_savings_pct, orig_bytes, out_bytes, out_file_id, recovery_id, detail, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.JobID, string(j.LibraryID), string(j.MediaID), string(j.SrcEditionID), string(j.SrcFileID),
		string(j.WorkerNodeID), j.Encoder, j.Stage, j.QualityMetric, j.QualityScore, j.EstSavingsPct,
		j.OrigBytes, j.OutBytes, string(j.OutFileID), j.RecoveryID, RedactLog(j.Detail), now, now,
	)
	if err != nil {
		return OptimizerJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return OptimizerJob{}, err
	}
	return j, nil
}

// UpdateOptimizerJob updates stage, quality metrics, savings, and outputs for a job.
func (s *Store) UpdateOptimizerJob(ctx context.Context, j OptimizerJob) error {
	now := s.nowUnix()
	_, err := s.mediaDB.ExecContext(ctx, `
		UPDATE optimizer_jobs SET
			worker_node_id = ?, encoder = ?, stage = ?, quality_metric = ?, quality_score = ?,
			est_savings_pct = ?, orig_bytes = ?, out_bytes = ?, out_file_id = ?, recovery_id = ?,
			detail = ?, updated_at = ?
		WHERE job_id = ?`,
		string(j.WorkerNodeID), j.Encoder, j.Stage, j.QualityMetric, j.QualityScore,
		j.EstSavingsPct, j.OrigBytes, j.OutBytes, string(j.OutFileID), j.RecoveryID,
		RedactLog(j.Detail), now, j.JobID,
	)
	return err
}

// ListOptimizerJobs returns recent AV1 optimization jobs ordered by updated_at desc.
func (s *Store) ListOptimizerJobs(ctx context.Context, limit int) ([]OptimizerJob, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.mediaDB.QueryContext(ctx, `
		SELECT job_id, library_id, media_id, src_edition_id, src_file_id, worker_node_id, encoder, stage,
		       quality_metric, quality_score, est_savings_pct, orig_bytes, out_bytes, out_file_id, recovery_id, detail, created_at, updated_at
		FROM optimizer_jobs ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OptimizerJob
	for rows.Next() {
		var j OptimizerJob
		var libID, medID, edID, srcID, workerID, outID string
		var created, updated int64
		if err := rows.Scan(&j.JobID, &libID, &medID, &edID, &srcID, &workerID, &j.Encoder, &j.Stage,
			&j.QualityMetric, &j.QualityScore, &j.EstSavingsPct, &j.OrigBytes, &j.OutBytes, &outID, &j.RecoveryID, &j.Detail, &created, &updated); err != nil {
			return nil, err
		}
		j.LibraryID = identity.LibraryID(libID)
		j.MediaID = identity.MediaID(medID)
		j.SrcEditionID = identity.EditionID(edID)
		j.SrcFileID = identity.FileID(srcID)
		j.WorkerNodeID = identity.NodeID(workerID)
		j.OutFileID = identity.FileID(outID)
		j.CreatedAt = time.Unix(created, 0).UTC()
		j.UpdatedAt = time.Unix(updated, 0).UTC()
		out = append(out, j)
	}
	return out, rows.Err()
}

// RecordOptimizerRecovery persists a recovery-area entry for a replaced original file.
func (s *Store) RecordOptimizerRecovery(ctx context.Context, r OptimizerRecovery) (OptimizerRecovery, error) {
	if r.RecoveryID == "" {
		r.RecoveryID = string(identity.NewFileID())
	}
	now := s.nowUnix()
	r.CreatedAt = time.Unix(now, 0).UTC()
	var exp int64
	if !r.ExpiresAt.IsZero() {
		exp = r.ExpiresAt.Unix()
	}
	_, err := s.mediaDB.ExecContext(ctx, `
		INSERT INTO optimizer_recovery
			(recovery_id, job_id, library_id, media_id, orig_file_id, replaced_by_file_id, orig_root_path, orig_rel_path,
			 recovery_path, orig_sha256, orig_bytes, orig_codec, expires_at, restored_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		r.RecoveryID, r.JobID, string(r.LibraryID), string(r.MediaID), string(r.OrigFileID), string(r.ReplacedByFileID),
		r.OrigRootPath, r.OrigRelPath, r.RecoveryPath, r.OrigSHA256, r.OrigBytes, r.OrigCodec, exp, now,
	)
	if err != nil {
		return OptimizerRecovery{}, err
	}
	return r, nil
}

// GetOptimizerRecovery returns one recovery record by ID.
func (s *Store) GetOptimizerRecovery(ctx context.Context, recoveryID string) (OptimizerRecovery, error) {
	var r OptimizerRecovery
	var libID, medID, origID, repID string
	var exp, rest, created int64
	err := s.mediaDB.QueryRowContext(ctx, `
		SELECT recovery_id, job_id, library_id, media_id, orig_file_id, replaced_by_file_id, orig_root_path, orig_rel_path,
		       recovery_path, orig_sha256, orig_bytes, orig_codec, expires_at, restored_at, created_at
		FROM optimizer_recovery WHERE recovery_id = ?`, recoveryID,
	).Scan(&r.RecoveryID, &r.JobID, &libID, &medID, &origID, &repID, &r.OrigRootPath, &r.OrigRelPath,
		&r.RecoveryPath, &r.OrigSHA256, &r.OrigBytes, &r.OrigCodec, &exp, &rest, &created)
	if err != nil {
		return OptimizerRecovery{}, err
	}
	r.LibraryID = identity.LibraryID(libID)
	r.MediaID = identity.MediaID(medID)
	r.OrigFileID = identity.FileID(origID)
	r.ReplacedByFileID = identity.FileID(repID)
	if exp > 0 {
		r.ExpiresAt = time.Unix(exp, 0).UTC()
	}
	if rest > 0 {
		r.RestoredAt = time.Unix(rest, 0).UTC()
	}
	r.CreatedAt = time.Unix(created, 0).UTC()
	return r, nil
}

// ListActiveOptimizerRecoveries returns all un-restored recovery entries.
func (s *Store) ListActiveOptimizerRecoveries(ctx context.Context) ([]OptimizerRecovery, error) {
	rows, err := s.mediaDB.QueryContext(ctx, `
		SELECT recovery_id, job_id, library_id, media_id, orig_file_id, replaced_by_file_id, orig_root_path, orig_rel_path,
		       recovery_path, orig_sha256, orig_bytes, orig_codec, expires_at, restored_at, created_at
		FROM optimizer_recovery WHERE restored_at = 0 ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OptimizerRecovery
	for rows.Next() {
		var r OptimizerRecovery
		var libID, medID, origID, repID string
		var exp, rest, created int64
		if err := rows.Scan(&r.RecoveryID, &r.JobID, &libID, &medID, &origID, &repID, &r.OrigRootPath, &r.OrigRelPath,
			&r.RecoveryPath, &r.OrigSHA256, &r.OrigBytes, &r.OrigCodec, &exp, &rest, &created); err != nil {
			return nil, err
		}
		r.LibraryID = identity.LibraryID(libID)
		r.MediaID = identity.MediaID(medID)
		r.OrigFileID = identity.FileID(origID)
		r.ReplacedByFileID = identity.FileID(repID)
		if exp > 0 {
			r.ExpiresAt = time.Unix(exp, 0).UTC()
		}
		if rest > 0 {
			r.RestoredAt = time.Unix(rest, 0).UTC()
		}
		r.CreatedAt = time.Unix(created, 0).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkOptimizerRecoveryRestored marks a recovery entry and its job as restored.
func (s *Store) MarkOptimizerRecoveryRestored(ctx context.Context, recoveryID string) error {
	now := s.nowUnix()
	res, err := s.mediaDB.ExecContext(ctx, `UPDATE optimizer_recovery SET restored_at = ? WHERE recovery_id = ?`, now, recoveryID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("storage: recovery %q not found", recoveryID)
	}
	_, _ = s.mediaDB.ExecContext(ctx, `UPDATE optimizer_jobs SET stage = 'restored', updated_at = ? WHERE recovery_id = ?`, now, recoveryID)
	return nil
}

// UpdateMediaFileAfterAV1 updates the media_file row's rel_path, codec, size,
// and SHA-256 content hash after a verified AV1 replacement or restore.
func (s *Store) UpdateMediaFileAfterAV1(ctx context.Context, fileID identity.FileID, relPath, codec string, sizeBytes int64, sha256Hex string) error {
	now := s.nowUnix()
	_, err := s.mediaDB.ExecContext(ctx, `
		UPDATE media_files
		SET rel_path = ?, video_codec = ?, size_bytes = ?, content_hash = ?, mtime_ns = ?
		WHERE file_id = ?`,
		relPath, codec, sizeBytes, sha256Hex, now*int64(time.Second), string(fileID),
	)
	return err
}
