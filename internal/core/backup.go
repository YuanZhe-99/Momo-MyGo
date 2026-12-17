package core

import (
	"context"
	"fmt"

	"github.com/YuanZhe-99/Momo-MyGo/internal/backup"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// UpsertBackupRule creates or updates a selective per-library backup rule.
func (n *Node) UpsertBackupRule(ctx context.Context, r storage.BackupRule) (storage.BackupRule, error) {
	out, err := n.store.UpsertBackupRule(ctx, r)
	if err != nil {
		return storage.BackupRule{}, err
	}
	n.notify()
	return out, nil
}

// ListBackupRules returns all configured selective backup rules.
func (n *Node) ListBackupRules(ctx context.Context) ([]storage.BackupRule, error) {
	return n.store.ListBackupRules(ctx)
}

// RunBackupRule executes a selective backup rule with SHA-256 verification and
// logs progress to Task Center.
func (n *Node) RunBackupRule(ctx context.Context, ruleID string) (int, error) {
	rules, err := n.store.ListBackupRules(ctx)
	if err != nil {
		return 0, err
	}
	var target *storage.BackupRule
	for i := range rules {
		if rules[i].RuleID == ruleID {
			target = &rules[i]
			break
		}
	}
	if target == nil {
		return 0, fmt.Errorf("core: backup rule %q not found", ruleID)
	}
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "backup",
		Title:     "Backup · " + target.Mode,
		Detail:    "Transferring and verifying SHA-256 checksums",
		Status:    "running",
		LibraryID: string(target.LibraryID),
	})
	backed, err := backup.RunRule(ctx, n.store, n.peerID, *target, n.ResolveLocalStreamFile)
	if err != nil {
		_ = n.store.UpdateTask(ctx, task.TaskID, "failed", err.Error(), 100, err.Error())
		n.notify()
		return backed, err
	}
	_ = n.store.UpdateTask(ctx, task.TaskID, "completed", fmt.Sprintf("Verified %d backup copies", backed), 100, "")
	n.notify()
	return backed, nil
}

// RunRestoreDrill runs a non-destructive SQLite snapshot integrity check and
// live remote SHA-256 verification of backed-up copies.
func (n *Node) RunRestoreDrill(ctx context.Context) (storage.RestoreDrillRecord, error) {
	rec, err := backup.RunRestoreDrill(ctx, n.store, n.peerID)
	if err != nil {
		return storage.RestoreDrillRecord{}, err
	}
	n.notify()
	return rec, nil
}

// RestoreBackupCopy downloads a verified remote backup copy over mTLS 1.3,
// checks its SHA-256 digest, and writes it to destPath without overwriting.
func (n *Node) RestoreBackupCopy(ctx context.Context, copyID, destPath string) error {
	if err := backup.RestoreBackupCopy(ctx, n.store, n.peerID, copyID, destPath); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ListVerifiedBackupCopies returns verified backup copies (filtered by ruleID if non-empty).
func (n *Node) ListVerifiedBackupCopies(ctx context.Context, ruleID string) ([]storage.BackupCopy, error) {
	return n.store.ListVerifiedBackupCopies(ctx, ruleID)
}

// LatestRestoreDrill returns the most recent restore drill result, if any.
func (n *Node) LatestRestoreDrill(ctx context.Context) (*storage.RestoreDrillRecord, error) {
	return n.store.LatestRestoreDrill(ctx)
}

// SyncUserdataAllPeers pulls incremental userdata_oplog changes from every
// online paired peer and merges them deterministically.
func (n *Node) SyncUserdataAllPeers(ctx context.Context) (int, error) {
	peers, err := n.store.ListPairedPeers(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, p := range peers {
		if !p.Online || p.Address == "" {
			continue
		}
		applied, err := backup.SyncUserdataFromPeer(ctx, n.store, n.peerID, p)
		if err != nil {
			continue
		}
		total += applied
	}
	if total > 0 {
		n.notify()
	}
	return total, nil
}
