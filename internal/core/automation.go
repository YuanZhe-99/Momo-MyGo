package core

import (
	"context"
	"fmt"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/fetch"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/organize"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// FetchEngine returns the node's Peach-compatible metadata Fetch engine so
// callers or tests can register provider adapters.
func (n *Node) FetchEngine() *fetch.Engine { return n.fetchEng }

// UpdateLibraryPolicy updates a library's organization mode, path template,
// and AutoFetch flag.
func (n *Node) UpdateLibraryPolicy(ctx context.Context, libraryID identity.LibraryID, mode, pathTemplate string, autoFetch bool) (storage.Library, error) {
	lib, err := n.store.UpdateLibraryPolicy(ctx, libraryID, mode, pathTemplate, autoFetch)
	if err != nil {
		return storage.Library{}, err
	}
	n.notify()
	return lib, nil
}

// ListFetchProviders returns the 8-category Peach-compatible metadata source
// matrix ordered by priority.
func (n *Node) ListFetchProviders(ctx context.Context) ([]storage.FetchProviderRecord, error) {
	return n.store.ListFetchProviders(ctx)
}

// UpdateFetchProvider enables, disables, or re-prioritizes a Fetch provider.
func (n *Node) UpdateFetchProvider(ctx context.Context, providerID string, enabled bool, priority int) error {
	provs, err := n.store.ListFetchProviders(ctx)
	if err != nil {
		return err
	}
	for _, p := range provs {
		if p.ProviderID == providerID {
			status := p.HealthStatus
			if !enabled {
				status = "disabled"
			} else if status == "disabled" {
				if p.AccessMode == "api_key" {
					status = "waiting_auth"
				} else {
					status = "ready"
				}
			}
			if priority <= 0 {
				priority = p.Priority
			}
			if err := n.store.UpdateFetchProvider(ctx, providerID, enabled, priority, status, p.LastLatencyMs, p.LastError); err != nil {
				return err
			}
			n.notify()
			return nil
		}
	}
	return fmt.Errorf("core: fetch provider %q not found", providerID)
}

// RunFetchMissing runs metadata Fetch across works in libraryID (or all local
// works if libraryID is empty) and records progress in Task Center.
func (n *Node) RunFetchMissing(ctx context.Context, libraryID identity.LibraryID, mode string) (fetch.BatchResult, error) {
	if mode == "" {
		mode = fetch.ModeFillMissing
	}
	ids, _, err := n.store.QueryWorksFiltered(ctx, storage.WorkFilter{Page: 1, PageSize: 100})
	if err != nil {
		return fetch.BatchResult{}, err
	}
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "fetch",
		Title:     "Fetch metadata",
		Detail:    fmt.Sprintf("Processing %d works", len(ids)),
		Status:    "running",
		LibraryID: string(libraryID),
	})
	n.notify()

	res := fetch.BatchResult{BatchID: string(identity.NewFileID())}
	for i, mid := range ids {
		if err := ctx.Err(); err != nil {
			_ = n.store.UpdateTask(ctx, task.TaskID, "cancelled", "Cancelled by user", (i*100)/max(len(ids), 1), "")
			n.notify()
			return res, err
		}
		upd, conf, logs, ferr := n.fetchEng.FetchWork(ctx, mid, mode, res.BatchID)
		res.ProcessedWorks++
		if upd {
			res.UpdatedWorks++
		}
		if conf {
			res.ConflictsFound++
		}
		res.LogLines = append(res.LogLines, logs...)
		if ferr != nil {
			res.LogLines = append(res.LogLines, ferr.Error())
		}
		pct := ((i + 1) * 100) / max(len(ids), 1)
		_ = n.store.UpdateTask(ctx, task.TaskID, "running", fmt.Sprintf("%d / %d works", i+1, len(ids)), pct, "")
	}

	finalStatus := "completed"
	if res.ConflictsFound > 0 {
		finalStatus = "needs_attention"
	}
	summary := fmt.Sprintf("Processed %d · Updated %d · Conflicts %d", res.ProcessedWorks, res.UpdatedWorks, res.ConflictsFound)
	_ = n.store.UpdateTask(ctx, task.TaskID, finalStatus, summary, 100, strings.Join(res.LogLines, "\n"))
	n.notify()
	return res, nil
}

// UndoFetchBatch restores unlocked metadata fields changed by batchID.
func (n *Node) UndoFetchBatch(ctx context.Context, batchID string) error {
	if err := n.fetchEng.UndoBatch(ctx, batchID); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ListReviewItems returns pending (or all) items waiting for user confirmation.
func (n *Node) ListReviewItems(ctx context.Context, status string, limit int) ([]storage.ReviewItem, error) {
	return n.store.ListReviewItems(ctx, status, limit)
}

// ResolveReviewItem applies the user's chosen field values to the work,
// optionally locks each chosen field, and marks the review item resolved.
func (n *Node) ResolveReviewItem(ctx context.Context, reviewID string, chosen map[string]string, lockChosen bool) error {
	mid, err := n.store.ResolveReviewItem(ctx, reviewID, "resolved")
	if err != nil {
		return err
	}
	if len(chosen) > 0 {
		in := EditWorkInput{
			Title:       chosen["title"],
			StudioName:  chosen["studio"],
			SeriesName:  chosen["series"],
			ReleaseDate: chosen["release_date"],
			Synopsis:    chosen["synopsis"],
			LockEdited:  lockChosen,
		}
		if v := strings.TrimSpace(chosen["performers"]); v != "" {
			for _, p := range strings.Split(v, ",") {
				if s := strings.TrimSpace(p); s != "" {
					in.Performers = append(in.Performers, s)
				}
			}
			in.ReplacePerfs = true
		}
		if v := strings.TrimSpace(chosen["tags"]); v != "" {
			for _, t := range strings.Split(v, ",") {
				if s := strings.TrimSpace(t); s != "" {
					in.Tags = append(in.Tags, s)
				}
			}
			in.ReplaceTags = true
		}
		if _, err := n.EditWorkMetadata(ctx, mid, in); err != nil {
			return err
		}
	}
	n.notify()
	return nil
}

// DismissReviewItem dismisses a pending review item without changing metadata.
func (n *Node) DismissReviewItem(ctx context.Context, reviewID string) error {
	if _, err := n.store.ResolveReviewItem(ctx, reviewID, "dismissed"); err != nil {
		return err
	}
	n.notify()
	return nil
}

// PlanLibraryOrganize runs a non-destructive Dry Run plan for libraryID.
func (n *Node) PlanLibraryOrganize(ctx context.Context, libraryID identity.LibraryID, templateOverride string) (organize.Plan, error) {
	lib, err := n.findLibrary(ctx, libraryID)
	if err != nil {
		return organize.Plan{}, err
	}
	return organize.PlanLibrary(ctx, n.store, lib, templateOverride)
}

// ApplyLibraryOrganize executes a Dry Run plan with recovery journaling and
// logs the batch to Task Center.
func (n *Node) ApplyLibraryOrganize(ctx context.Context, libraryID identity.LibraryID, templateOverride string) (storage.OrganizeBatch, error) {
	lib, err := n.findLibrary(ctx, libraryID)
	if err != nil {
		return storage.OrganizeBatch{}, err
	}
	plan, err := organize.PlanLibrary(ctx, n.store, lib, templateOverride)
	if err != nil {
		return storage.OrganizeBatch{}, err
	}
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "organize",
		Title:     "Organize · " + lib.Name,
		Detail:    fmt.Sprintf("Applying %d moves (%d conflicts skipped)", plan.ReadyCount, plan.ConflictCount),
		Status:    "running",
		LibraryID: string(lib.LibraryID),
	})
	batch, err := organize.ApplyPlan(ctx, n.store, plan, false)
	if err != nil {
		_ = n.store.UpdateTask(ctx, task.TaskID, "failed", err.Error(), 100, err.Error())
		n.notify()
		return storage.OrganizeBatch{}, err
	}
	_ = n.store.UpdateTask(ctx, task.TaskID, "completed",
		fmt.Sprintf("Moved %d files · %d conflicts skipped", batch.MovedCount, batch.ConflictCount), 100, "")
	n.notify()
	return batch, nil
}

// ListOrganizeBatches returns recent undoable organize batches.
func (n *Node) ListOrganizeBatches(ctx context.Context, libraryID identity.LibraryID, limit int) ([]storage.OrganizeBatch, error) {
	return n.store.ListOrganizeBatches(ctx, string(libraryID), limit)
}

// UndoOrganizeBatch reverses a committed organize batch using its recovery journal.
func (n *Node) UndoOrganizeBatch(ctx context.Context, batchID string) error {
	if err := organize.UndoBatch(ctx, n.store, batchID); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ListTasks returns recent Task Center jobs.
func (n *Node) ListTasks(ctx context.Context, limit int) ([]storage.TaskRecord, error) {
	return n.store.ListTasks(ctx, limit)
}

// CancelTask marks a queued or running task cancelled in Task Center.
func (n *Node) CancelTask(ctx context.Context, taskID string) error {
	if err := n.store.UpdateTask(ctx, taskID, "cancelled", "Cancelled", 0, ""); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ClearFinishedTasks removes completed and cancelled jobs from Task Center.
func (n *Node) ClearFinishedTasks(ctx context.Context) error {
	if err := n.store.ClearFinishedTasks(ctx); err != nil {
		return err
	}
	n.notify()
	return nil
}

// PreviewMigration computes a read-only unified Peach + Jellyfin + Local
// migration preview without modifying any database or source system.
func (n *Node) PreviewMigration(ctx context.Context, req migrate.Request) (migrate.PreviewReport, error) {
	return migrate.Preview(ctx, n.store, req)
}

// ApplyMigration runs the idempotent unified migration and notifies subscribers.
func (n *Node) ApplyMigration(ctx context.Context, req migrate.Request) (migrate.PreviewReport, storage.ImportBatch, error) {
	rep, batch, err := migrate.Apply(ctx, n.store, req)
	if err != nil {
		return rep, batch, err
	}
	n.notify()
	return rep, batch, nil
}

// ListImportBatches returns recent completed migration batches.
func (n *Node) ListImportBatches(ctx context.Context, limit int) ([]storage.ImportBatch, error) {
	return n.store.ListImportBatches(ctx, limit)
}

func (n *Node) findLibrary(ctx context.Context, libraryID identity.LibraryID) (storage.Library, error) {
	libs, err := n.store.ListLibraries(ctx)
	if err != nil {
		return storage.Library{}, err
	}
	for _, l := range libs {
		if l.LibraryID == libraryID {
			return l, nil
		}
	}
	return storage.Library{}, fmt.Errorf("core: library %q not found", libraryID)
}
