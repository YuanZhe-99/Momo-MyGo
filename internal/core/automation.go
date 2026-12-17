package core

import (
	"context"
	"fmt"
	"strings"
	"time"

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
				} else if p.AccessMode == "local" {
					status = "ready"
				} else {
					status = "unverified"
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

// RunFetchMissing runs metadata Fetch strictly across ALL works in libraryID
// (or all local works if libraryID is empty), with no 100-item ceiling, and
// publishes updated catalog revisions for modified works.
func (n *Node) RunFetchMissing(ctx context.Context, libraryID identity.LibraryID, mode string) (fetch.BatchResult, error) {
	if mode == "" || mode == "missing" {
		mode = fetch.ModeFillMissing
	}
	ids, err := n.store.ListLibraryMediaIDs(ctx, libraryID)
	if err != nil {
		return fetch.BatchResult{}, err
	}
	return n.runFetchIDs(ctx, libraryID, ids, mode)
}

// RunFetchWork runs metadata Fetch for a single work (mediaID) and publishes
// its updated catalog revision if modified.
func (n *Node) RunFetchWork(ctx context.Context, libraryID identity.LibraryID, mediaID identity.MediaID, mode string) (fetch.BatchResult, error) {
	if mode == "" || mode == "missing" {
		mode = fetch.ModeFillMissing
	}
	return n.runFetchIDs(ctx, libraryID, []identity.MediaID{mediaID}, mode)
}

func (n *Node) runFetchIDs(ctx context.Context, libraryID identity.LibraryID, ids []identity.MediaID, mode string) (fetch.BatchResult, error) {
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "fetch",
		Title:     "Fetch metadata",
		Detail:    fmt.Sprintf("Processing %d works", len(ids)),
		Status:    "running",
		LibraryID: string(libraryID),
	})
	n.notify()

	taskCtx, cleanup := n.registerTask(ctx, task.TaskID)
	defer cleanup()

	res := fetch.BatchResult{BatchID: string(identity.NewFileID())}
	for i, mid := range ids {
		if err := n.waitIfTaskPaused(taskCtx, task.TaskID); err != nil {
			_ = n.store.UpdateTask(context.Background(), task.TaskID, "cancelled", "Cancelled by user", (i*100)/max(len(ids), 1), "")
			n.notify()
			return res, err
		}
		upd, conf, logs, ferr := n.fetchEng.FetchWork(taskCtx, mid, mode, res.BatchID)
		res.ProcessedWorks++
		if upd {
			res.UpdatedWorks++
			_ = n.store.PublishWorkCatalogRevision(ctx, mid)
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

// ApplyLibraryOrganizePlan executes the exact previewed Dry Run plan with
// recovery journaling and logs the batch to Task Center (without silently
// recomputing moves between preview and apply).
func (n *Node) ApplyLibraryOrganizePlan(ctx context.Context, plan organize.Plan) (storage.OrganizeBatch, error) {
	lib, err := n.findLibrary(ctx, plan.LibraryID)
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
	taskCtx, cleanup := n.registerTask(ctx, task.TaskID)
	defer cleanup()
	batch, err := organize.ApplyPlan(taskCtx, n.store, plan, false)
	if err != nil {
		_ = n.store.UpdateTask(context.Background(), task.TaskID, "failed", err.Error(), 100, err.Error())
		n.notify()
		return batch, err
	}
	tStatus := "completed"
	if batch.FailedCount > 0 {
		tStatus = "needs_attention"
	}
	_ = n.store.UpdateTask(ctx, task.TaskID, tStatus,
		fmt.Sprintf("Moved %d files · %d conflicts skipped · %d failed", batch.MovedCount, batch.ConflictCount, batch.FailedCount), 100, "")
	n.notify()
	return batch, nil
}

// ApplyLibraryOrganize builds a Dry Run plan for libraryID and executes it via
// ApplyLibraryOrganizePlan. Callers with a previewed plan should call
// ApplyLibraryOrganizePlan directly.
func (n *Node) ApplyLibraryOrganize(ctx context.Context, libraryID identity.LibraryID, templateOverride string) (storage.OrganizeBatch, error) {
	plan, err := n.PlanLibraryOrganize(ctx, libraryID, templateOverride)
	if err != nil {
		return storage.OrganizeBatch{}, err
	}
	return n.ApplyLibraryOrganizePlan(ctx, plan)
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

func (n *Node) registerTask(parent context.Context, taskID string) (context.Context, func()) {
	if taskID == "" {
		return parent, func() {}
	}
	tctx, cancel := context.WithCancel(parent)
	n.taskMu.Lock()
	if n.taskCancels == nil {
		n.taskCancels = map[string]context.CancelFunc{}
	}
	n.taskCancels[taskID] = cancel
	n.taskMu.Unlock()
	return tctx, func() {
		cancel()
		n.taskMu.Lock()
		delete(n.taskCancels, taskID)
		delete(n.taskPaused, taskID)
		n.taskMu.Unlock()
	}
}

func (n *Node) waitIfTaskPaused(ctx context.Context, taskID string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n.taskMu.Lock()
		paused := n.taskPaused[taskID]
		n.taskMu.Unlock()
		if !paused {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// PauseTask pauses a running task loop until ResumeTask or CancelTask is called.
func (n *Node) PauseTask(ctx context.Context, taskID string) error {
	n.taskMu.Lock()
	if n.taskPaused == nil {
		n.taskPaused = map[string]bool{}
	}
	n.taskPaused[taskID] = true
	n.taskMu.Unlock()
	if err := n.store.UpdateTask(ctx, taskID, "paused", "Paused", 0, ""); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ResumeTask resumes a previously paused running task.
func (n *Node) ResumeTask(ctx context.Context, taskID string) error {
	n.taskMu.Lock()
	delete(n.taskPaused, taskID)
	n.taskMu.Unlock()
	if err := n.store.UpdateTask(ctx, taskID, "running", "Resumed", 0, ""); err != nil {
		return err
	}
	n.notify()
	return nil
}

// CancelTask cancels a running task's context immediately and marks it cancelled
// in Task Center.
func (n *Node) CancelTask(ctx context.Context, taskID string) error {
	n.taskMu.Lock()
	cancel := n.taskCancels[taskID]
	delete(n.taskPaused, taskID)
	n.taskMu.Unlock()
	if cancel != nil {
		cancel()
	}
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
