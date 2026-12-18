package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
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
				if p.AccessMode == "api_key" && p.ProviderID != "western" && !n.HasFetchCredential(providerID) {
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

var (
	reProviderSlug   = regexp.MustCompile(`[^a-z0-9_]+`)
	knownSubProvKeys = []string{"stashdb", "theporndb", "dmm", "javbus", "javdb", "mgstage", "instagram"}
)

// SetFetchCredential saves or clears a provider API key or cookie in memory
// and, when an OS credential store is attached, persists it under
// "fetch:<providerID>". Credentials never enter SQLite, logs, or sync.
func (n *Node) SetFetchCredential(ctx context.Context, providerID, secret string) error {
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		return errors.New("core: provider ID is required")
	}
	clean := strings.TrimSpace(secret)
	n.fetchEng.SetCredential(pid, clean)

	n.mu.RLock()
	ss := n.secrets
	n.mu.RUnlock()
	if ss != nil {
		if clean == "" {
			_ = ss.Delete("fetch:" + pid)
		} else if err := ss.Set("fetch:"+pid, []byte(clean)); err != nil {
			return fmt.Errorf("core: store credential in OS keychain: %w", err)
		}
	}

	targetGroup := fetch.GroupForSite(pid)
	if provs, err := n.store.ListFetchProviders(ctx); err == nil {
		for _, p := range provs {
			if p.ProviderID != pid && p.ProviderID != targetGroup {
				continue
			}
			newStatus := p.HealthStatus
			if clean != "" && p.Enabled && (p.HealthStatus == "waiting_auth" || p.HealthStatus == "blocked") {
				newStatus = "unverified"
			} else if p.ProviderID == pid && clean == "" && p.Enabled && p.AccessMode == "api_key" && p.ProviderID != "western" {
				newStatus = "waiting_auth"
			}
			if newStatus != p.HealthStatus {
				_ = n.store.UpdateFetchProvider(ctx, p.ProviderID, p.Enabled, p.Priority, newStatus, p.LastLatencyMs, "")
			}
		}
	}
	n.notify()
	return nil
}

// DeleteFetchCredential removes a provider credential from memory and OS storage.
func (n *Node) DeleteFetchCredential(ctx context.Context, providerID string) error {
	return n.SetFetchCredential(ctx, providerID, "")
}

// HasFetchCredential reports whether a non-empty credential is loaded for providerID.
func (n *Node) HasFetchCredential(providerID string) bool {
	return strings.TrimSpace(n.fetchEng.Credential(strings.TrimSpace(providerID))) != ""
}

// LoadSavedFetchCredentials restores persisted provider credentials from the
// attached OS credential store into the Fetch engine's in-memory map.
func (n *Node) LoadSavedFetchCredentials(ctx context.Context) {
	n.mu.RLock()
	ss := n.secrets
	n.mu.RUnlock()
	if ss == nil {
		return
	}
	seen := map[string]bool{}
	loadKey := func(k string) {
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		if raw, err := ss.Get("fetch:" + k); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
			n.fetchEng.SetCredential(k, strings.TrimSpace(string(raw)))
		}
	}
	if provs, err := n.store.ListFetchProviders(ctx); err == nil {
		for _, p := range provs {
			loadKey(p.ProviderID)
		}
	}
	for _, k := range knownSubProvKeys {
		loadKey(k)
	}
}

func validateEndpointURL(raw string) (string, error) {
	uStr := strings.TrimSpace(raw)
	if uStr == "" {
		return "", nil
	}
	u, err := url.Parse(uStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("core: endpoint URL must be a valid http or https URL")
	}
	return uStr, nil
}

// SetFetchProviderEndpoint updates the base URL for a configurable/custom provider.
func (n *Node) SetFetchProviderEndpoint(ctx context.Context, providerID, endpointURL string) error {
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		return errors.New("core: provider ID is required")
	}
	clean, err := validateEndpointURL(endpointURL)
	if err != nil {
		return err
	}
	if err := n.store.SetFetchProviderEndpoint(ctx, pid, clean); err != nil {
		return err
	}
	n.fetchEng.SetEndpoint(pid, clean)
	_ = n.fetchEng.SyncCustomEndpoints(ctx)
	n.notify()
	return nil
}

// UpsertCustomFetchProvider adds or updates a user-defined JSON catalog provider.
func (n *Node) UpsertCustomFetchProvider(ctx context.Context, id, name, endpointURL, apiKey string) (storage.FetchProviderRecord, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return storage.FetchProviderRecord{}, errors.New("core: custom provider name is required")
	}
	cleanURL, err := validateEndpointURL(endpointURL)
	if err != nil || cleanURL == "" {
		return storage.FetchProviderRecord{}, errors.New("core: custom provider endpoint URL is required (http/https)")
	}
	pid := strings.ToLower(strings.TrimSpace(id))
	if pid == "" {
		slug := strings.Trim(reProviderSlug.ReplaceAllString(strings.ToLower(name), "_"), "_")
		if slug == "" {
			slug = string(identity.NewFileID())[:8]
		}
		pid = "custom_" + slug
	} else if pid != "custom" && !strings.HasPrefix(pid, "custom_") {
		pid = "custom_" + strings.Trim(reProviderSlug.ReplaceAllString(pid, "_"), "_")
	}
	rec := storage.FetchProviderRecord{
		ProviderID:   pid,
		Category:     "custom",
		Name:         name,
		SourcesDesc:  "Custom JSON Catalog API",
		Capabilities: []string{"metadata", "cover"},
		AccessMode:   "api_key",
		EndpointURL:  cleanURL,
		Enabled:      true,
		Priority:     90,
		HealthStatus: "unverified",
	}
	if err := n.store.UpsertFetchProvider(ctx, rec); err != nil {
		return storage.FetchProviderRecord{}, err
	}
	n.fetchEng.SetEndpoint(pid, cleanURL)
	if err := n.fetchEng.SyncCustomEndpoints(ctx); err != nil {
		return storage.FetchProviderRecord{}, err
	}
	if strings.TrimSpace(apiKey) != "" {
		if err := n.SetFetchCredential(ctx, pid, apiKey); err != nil {
			return storage.FetchProviderRecord{}, err
		}
	}
	n.notify()
	return rec, nil
}

// DeleteCustomFetchProvider removes a user-added custom provider (refusing to
// remove built-in categories) and clears its saved credential.
func (n *Node) DeleteCustomFetchProvider(ctx context.Context, providerID string) error {
	pid := strings.TrimSpace(providerID)
	if pid == "" || pid == "custom" {
		return errors.New("core: cannot delete built-in provider")
	}
	provs, err := n.store.ListFetchProviders(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, p := range provs {
		if p.ProviderID == pid {
			if p.Category != "custom" {
				return errors.New("core: cannot delete built-in provider")
			}
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("core: fetch provider %q not found", pid)
	}
	_ = n.DeleteFetchCredential(ctx, pid)
	n.fetchEng.SetEndpoint(pid, "")
	if err := n.store.DeleteFetchProvider(ctx, pid); err != nil {
		return err
	}
	n.notify()
	return nil
}

// CheckFetchProviders probes every currently enabled metadata provider
// (respecting libraryID's custom source scope when set), updates stored health
// status, and notifies observers.
func (n *Node) CheckFetchProviders(ctx context.Context, libraryID identity.LibraryID) ([]fetch.ProviderCheckResult, error) {
	results, err := n.fetchEng.CheckProviders(ctx, libraryID)
	n.notify()
	return results, err
}

// ListFetchSiteSpecs returns the canonical map of provider group ID -> ordered
// individual SiteSpec entries (each with its own independent credential ID).
func (n *Node) ListFetchSiteSpecs() map[string][]fetch.SiteSpec {
	return fetch.SiteSpecsByGroup()
}

// ListFetchSiteStatuses returns the latest observed per-site reachability map.
func (n *Node) ListFetchSiteStatuses() map[string]fetch.SiteStatus {
	return n.fetchEng.SiteStatuses()
}

// ListFetchFieldPriorities returns configured per-field provider preference order.
func (n *Node) ListFetchFieldPriorities(ctx context.Context) (map[string][]string, error) {
	return n.store.ListFetchFieldPriorities(ctx)
}

// SetFetchFieldPriority updates the preferred provider order for fieldName.
func (n *Node) SetFetchFieldPriority(ctx context.Context, field string, providers []string) error {
	if err := n.store.SetFetchFieldPriority(ctx, field, providers); err != nil {
		return err
	}
	n.notify()
	return nil
}

// ListLibraryFetchProviders returns per-library metadata Fetch provider
// overrides used when the library's fetch_source_scope is "custom".
func (n *Node) ListLibraryFetchProviders(ctx context.Context, libraryID identity.LibraryID) ([]storage.LibraryFetchProvider, error) {
	return n.store.ListLibraryFetchProviders(ctx, libraryID)
}

// ReplaceLibraryFetchProviders replaces all per-library Fetch provider
// overrides for libraryID, advances policy_rev, and notifies sync peers.
func (n *Node) ReplaceLibraryFetchProviders(ctx context.Context, libraryID identity.LibraryID, providers []storage.LibraryFetchProvider) error {
	if err := n.store.ReplaceLibraryFetchProviders(ctx, libraryID, providers); err != nil {
		return err
	}
	n.bumpLibraryPolicyRev(ctx, libraryID)
	n.notifyPeersIfReady(ctx, libraryID, "policy")
	n.notify()
	return nil
}

// ListLibraryFetchFieldPriorities returns per-library per-field provider
// preference overrides for libraryID.
func (n *Node) ListLibraryFetchFieldPriorities(ctx context.Context, libraryID identity.LibraryID) (map[string][]string, error) {
	return n.store.ListLibraryFetchFieldPriorities(ctx, libraryID)
}

// SetLibraryFetchFieldPriority updates the per-library preferred provider order
// for field on libraryID, advances policy_rev, and notifies sync peers.
func (n *Node) SetLibraryFetchFieldPriority(ctx context.Context, libraryID identity.LibraryID, field string, providers []string) error {
	if err := n.store.SetLibraryFetchFieldPriority(ctx, libraryID, field, providers); err != nil {
		return err
	}
	n.bumpLibraryPolicyRev(ctx, libraryID)
	n.notifyPeersIfReady(ctx, libraryID, "policy")
	n.notify()
	return nil
}

func normalizeFetchMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case "", "missing", "fill_missing":
		return fetch.ModeFillMissing
	case fetch.ModeFields, fetch.ModeFullRefresh:
		return strings.TrimSpace(mode)
	default:
		return fetch.ModeFillMissing
	}
}

// RunFetchMissing runs metadata Fetch strictly across ALL works in libraryID
// (or all local works if libraryID is empty), with no 100-item ceiling, and
// publishes updated catalog revisions for modified works.
func (n *Node) RunFetchMissing(ctx context.Context, libraryID identity.LibraryID, mode string) (fetch.BatchResult, error) {
	ids, err := n.store.ListLibraryMediaIDs(ctx, libraryID)
	if err != nil {
		return fetch.BatchResult{}, err
	}
	return n.runFetchIDsWithOptions(ctx, libraryID, ids, fetch.FetchOptions{
		Mode:          normalizeFetchMode(mode),
		DownloadMedia: true,
	})
}

// RunFetchWork runs metadata Fetch for a single work (mediaID) and publishes
// its updated catalog revision if modified.
func (n *Node) RunFetchWork(ctx context.Context, libraryID identity.LibraryID, mediaID identity.MediaID, mode string) (fetch.BatchResult, error) {
	return n.runFetchIDsWithOptions(ctx, libraryID, []identity.MediaID{mediaID}, fetch.FetchOptions{
		Mode:          normalizeFetchMode(mode),
		DownloadMedia: true,
	})
}

// RunFetchWorkWithOptions executes metadata Fetch for one work with explicit
// options (targeted fields, full refresh, or single-provider retry).
func (n *Node) RunFetchWorkWithOptions(ctx context.Context, libraryID identity.LibraryID, mediaID identity.MediaID, opts fetch.FetchOptions) (fetch.BatchResult, error) {
	opts.Mode = normalizeFetchMode(opts.Mode)
	return n.runFetchIDsWithOptions(ctx, libraryID, []identity.MediaID{mediaID}, opts)
}

// RetryFetchProvider retries a single metadata provider for mediaID, bypassing
// cached hits/misses for that provider while leaving other sources untouched.
func (n *Node) RetryFetchProvider(ctx context.Context, libraryID identity.LibraryID, mediaID identity.MediaID, providerID string) (fetch.BatchResult, error) {
	return n.runFetchIDsWithOptions(ctx, libraryID, []identity.MediaID{mediaID}, fetch.FetchOptions{
		Mode:           fetch.ModeFillMissing,
		OnlyProviderID: strings.TrimSpace(providerID),
		DownloadMedia:  true,
	})
}

func (n *Node) runFetchIDsWithOptions(ctx context.Context, libraryID identity.LibraryID, ids []identity.MediaID, opts fetch.FetchOptions) (fetch.BatchResult, error) {
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "fetch",
		Title:     "Fetch metadata",
		Detail:    fmt.Sprintf("Processing %d works", len(ids)),
		Status:    "running",
		LibraryID: string(libraryID),
	})
	n.notify()

	taskCtx, cleanup := n.registerTaskForLibrary(ctx, task.TaskID, libraryID)
	defer cleanup()

	res := fetch.BatchResult{BatchID: string(identity.NewFileID())}
	if opts.BatchID != "" {
		res.BatchID = opts.BatchID
	}
	opts.BatchID = res.BatchID
	if opts.LibraryID == "" && libraryID != "" {
		opts.LibraryID = libraryID
	}
	var lastNotify time.Time
	for i, mid := range ids {
		if err := n.waitIfTaskPaused(taskCtx, task.TaskID); err != nil {
			_ = n.store.UpdateTask(context.Background(), task.TaskID, "cancelled", "Cancelled by user", (i*100)/max(len(ids), 1), "")
			n.notify()
			return res, err
		}
		upd, conf, logs, ferr := n.fetchEng.FetchWorkWithOptions(taskCtx, mid, opts)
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
		if now := time.Now(); i+1 == len(ids) || now.Sub(lastNotify) >= 200*time.Millisecond {
			lastNotify = now
			n.notify()
		}
	}

	if provs, perr := n.store.ListFetchProviders(ctx); perr == nil {
		for _, p := range provs {
			if !p.Enabled {
				continue
			}
			switch p.HealthStatus {
			case "paused", "rate_limited", "waiting_auth", "blocked", "error":
				res.PausedSources = append(res.PausedSources, p.ProviderID)
			}
		}
	}
	finalStatus := "completed"
	if res.ConflictsFound > 0 {
		finalStatus = "needs_attention"
	}
	summary := fmt.Sprintf("Processed %d · Updated %d · Conflicts %d", res.ProcessedWorks, res.UpdatedWorks, res.ConflictsFound)
	_ = n.store.UpdateTask(ctx, task.TaskID, finalStatus, summary, 100, strings.Join(res.LogLines, "\n"))
	n.notify()
	if res.UpdatedWorks > 0 && libraryID != "" {
		n.notifyPeersIfReady(ctx, libraryID, "metadata")
	}
	if res.UpdatedWorks > 0 || res.ConflictsFound > 0 {
		n.emitTaskNotification("fetch", task.Title, finalStatus, res.UpdatedWorks)
	}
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

// ListReviewItemsByLibrary returns review items scoped to libraryID (or all
// libraries when libraryID is empty).
func (n *Node) ListReviewItemsByLibrary(ctx context.Context, libraryID identity.LibraryID, status string, limit int) ([]storage.ReviewItem, error) {
	if libraryID == "" {
		return n.store.ListReviewItems(ctx, status, limit)
	}
	return n.store.ListReviewItemsByLibrary(ctx, libraryID, status, limit)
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
	taskCtx, cleanup := n.registerTaskForLibrary(ctx, task.TaskID, lib.LibraryID)
	defer cleanup()
	batch, err := organize.ApplyPlan(taskCtx, n.store, plan, false)
	if err != nil {
		_ = n.store.UpdateTask(context.Background(), task.TaskID, "failed", storage.RedactLog(err.Error()), -1, err.Error())
		n.notify()
		n.emitTaskNotification("organize", task.Title, "failed", batch.MovedCount)
		return batch, err
	}
	if batch.MovedCount > 0 {
		n.recordOrganizeOpsWithWatcher(ctx, batch.BatchID, false)
		n.notifyPeersIfReady(ctx, lib.LibraryID, "files")
	}
	tStatus := "completed"
	if batch.FailedCount > 0 {
		tStatus = "needs_attention"
	}
	_ = n.store.UpdateTask(ctx, task.TaskID, tStatus,
		fmt.Sprintf("Moved %d files · %d conflicts skipped · %d failed", batch.MovedCount, batch.ConflictCount, batch.FailedCount), 100, "")
	n.notify()
	if batch.MovedCount > 0 || batch.FailedCount > 0 {
		n.emitTaskNotification("organize", task.Title, tStatus, batch.MovedCount)
	}
	return batch, nil
}

// autoOrganizeHighConfidence organizes only unambiguous, non-local,
// non-pending-review files with status "ready" after a watcher scan of an
// organize-mode library. Conflicts and unverified items stay untouched.
func (n *Node) autoOrganizeHighConfidence(ctx context.Context, libraryID identity.LibraryID) (storage.OrganizeBatch, error) {
	plan, err := n.PlanLibraryOrganize(ctx, libraryID, "")
	if err != nil {
		return storage.OrganizeBatch{}, err
	}
	filtered := organize.Plan{
		LibraryID:   plan.LibraryID,
		LibraryName: plan.LibraryName,
		Template:    plan.Template,
	}
	hasSyncPeer := false
	if perms, perr := n.store.ListLibraryPeerPermissions(ctx, libraryID); perr == nil {
		for _, p := range perms {
			if p.SyncMode == storage.SyncModeSync {
				hasSyncPeer = true
				break
			}
		}
	}
	for _, it := range plan.Items {
		if it.Status != "ready" {
			continue
		}
		if hasSyncPeer {
			if smf, serr := n.store.GetSyncMediaFile(ctx, it.FileID); serr == nil && smf.PathRev > 0 {
				continue
			}
		}
		w, werr := n.store.GetWork(ctx, it.MediaID)
		if werr != nil || w.Namespace == "local" || strings.TrimSpace(w.Code) == "" || w.ReviewState == "pending" {
			continue
		}
		filtered.Items = append(filtered.Items, it)
		filtered.ReadyCount++
		if it.CrossVolume {
			filtered.CrossVolCount++
		}
	}
	if filtered.ReadyCount == 0 {
		return storage.OrganizeBatch{}, nil
	}
	return n.ApplyLibraryOrganizePlan(ctx, filtered)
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

// UndoOrganizeBatch reverses a committed organize batch using its recovery journal,
// suppresses watcher feedback on moved paths, and notifies sync peers.
func (n *Node) UndoOrganizeBatch(ctx context.Context, batchID string) error {
	var libID identity.LibraryID
	if batches, err := n.store.ListOrganizeBatches(ctx, "", 200); err == nil {
		for _, b := range batches {
			if b.BatchID == batchID {
				libID = identity.LibraryID(b.LibraryID)
				break
			}
		}
	}
	if err := organize.UndoBatch(ctx, n.store, batchID); err != nil {
		return err
	}
	n.recordOrganizeOpsWithWatcher(ctx, batchID, true)
	if libID != "" {
		n.notifyPeersIfReady(ctx, libID, "files")
	}
	n.notify()
	return nil
}

func (n *Node) recordOrganizeOpsWithWatcher(ctx context.Context, batchID string, undone bool) {
	if batchID == "" {
		return
	}
	n.mu.RLock()
	w := n.watcher
	n.mu.RUnlock()
	if w == nil {
		return
	}
	ops, err := n.store.ListOrganizeOps(ctx, batchID)
	if err != nil {
		return
	}
	for _, op := range ops {
		srcAbs := filepath.Join(op.SrcRoot, filepath.FromSlash(op.SrcRel))
		dstAbs := filepath.Join(op.DstRoot, filepath.FromSlash(op.DstRel))
		if !undone {
			if op.Stage != "done" && op.Stage != "db_committed" && op.Status != "moved" {
				continue
			}
			w.Forget(srcAbs)
			w.RecordKnown(dstAbs)
			for _, c := range op.CompanionsMoved {
				w.Forget(filepath.Join(op.SrcRoot, filepath.FromSlash(c.SrcRel)))
				w.RecordKnown(filepath.Join(op.DstRoot, filepath.FromSlash(c.DstRel)))
			}
		} else {
			if op.Stage != "undone" && op.Status != "undone" {
				continue
			}
			w.Forget(dstAbs)
			w.RecordKnown(srcAbs)
			comps := op.CompanionsMoved
			if len(comps) == 0 {
				comps = op.Companions
			}
			for _, c := range comps {
				w.Forget(filepath.Join(op.DstRoot, filepath.FromSlash(c.DstRel)))
				w.RecordKnown(filepath.Join(op.SrcRoot, filepath.FromSlash(c.SrcRel)))
			}
		}
	}
}

// ListTasks returns recent Task Center jobs.
func (n *Node) ListTasks(ctx context.Context, limit int) ([]storage.TaskRecord, error) {
	return n.store.ListTasks(ctx, limit)
}

func (n *Node) registerTask(parent context.Context, taskID string) (context.Context, func()) {
	return n.registerTaskForLibrary(parent, taskID, "")
}

func (n *Node) registerTaskForLibrary(parent context.Context, taskID string, libraryID identity.LibraryID) (context.Context, func()) {
	if taskID == "" {
		return parent, func() {}
	}
	tctx, cancel := context.WithCancel(parent)
	n.taskMu.Lock()
	if n.taskCancels == nil {
		n.taskCancels = map[string]context.CancelFunc{}
	}
	if n.taskLibs == nil {
		n.taskLibs = map[string]identity.LibraryID{}
	}
	n.taskCancels[taskID] = cancel
	if libraryID != "" {
		n.taskLibs[taskID] = libraryID
	}
	n.taskMu.Unlock()
	return tctx, func() {
		cancel()
		n.taskMu.Lock()
		delete(n.taskCancels, taskID)
		delete(n.taskPaused, taskID)
		delete(n.taskLibs, taskID)
		n.taskMu.Unlock()
	}
}

func (n *Node) cancelLibraryTasks(libraryID identity.LibraryID) {
	if libraryID == "" {
		return
	}
	n.taskMu.Lock()
	var cancels []context.CancelFunc
	for tid, lid := range n.taskLibs {
		if lid == libraryID {
			if fn := n.taskCancels[tid]; fn != nil {
				cancels = append(cancels, fn)
			}
			delete(n.taskPaused, tid)
		}
	}
	n.taskMu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

func (n *Node) isTaskPaused(taskID string) bool {
	if taskID == "" {
		return false
	}
	n.taskMu.Lock()
	defer n.taskMu.Unlock()
	return n.taskPaused[taskID]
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
	if err := n.store.UpdateTask(ctx, taskID, "paused", "Paused", -1, ""); err != nil {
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
	if err := n.store.UpdateTask(ctx, taskID, "running", "Resumed", -1, ""); err != nil {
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
	if err := n.store.UpdateTask(ctx, taskID, "cancelled", "Cancelled", -1, ""); err != nil {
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

// DiscoverPeach inspects a Peach Data directory, database folder, or ledger.db
// file read-only and returns discovered profiles, libraries, counts, and hints.
// Inputs: ctx and inputPath.
// Returns: PeachDiscovery summary or a migrate error.
func (n *Node) DiscoverPeach(ctx context.Context, inputPath string) (migrate.PeachDiscovery, error) {
	return migrate.DiscoverPeach(ctx, inputPath)
}

// TestJellyfin performs a read-only Jellyfin connectivity and authorization
// check without persisting credentials or modifying local state.
func (n *Node) TestJellyfin(ctx context.Context, opts migrate.JellyfinOptions) (migrate.JellyfinStatus, error) {
	return migrate.TestJellyfin(ctx, opts)
}

// PreviewMigration computes a read-only unified Peach + Jellyfin + Local
// migration preview without modifying any database or source system.
func (n *Node) PreviewMigration(ctx context.Context, req migrate.Request) (migrate.PreviewReport, error) {
	return migrate.Preview(ctx, n.store, req)
}

// ApplyMigration runs the idempotent unified migration tracked as a Task Center
// job with throttled progress updates, cancellation support, and completion
// notification.
func (n *Node) ApplyMigration(ctx context.Context, req migrate.Request) (migrate.PreviewReport, storage.ImportBatch, error) {
	task, _ := n.store.CreateTask(ctx, storage.TaskRecord{
		Kind:      "import",
		Title:     "Import",
		Detail:    "Starting import",
		Status:    "running",
		LibraryID: string(req.TargetLibraryID),
	})
	n.notify()

	taskCtx, cleanup := n.registerTaskForLibrary(ctx, task.TaskID, req.TargetLibraryID)
	defer cleanup()

	userOnProgress := req.OnProgress
	var progMu sync.Mutex
	lastPhase := ""
	lastCurrent := 0
	var lastUpdate time.Time

	req.OnProgress = func(u migrate.ProgressUpdate) {
		if task.TaskID != "" {
			if n.isTaskPaused(task.TaskID) {
				_ = n.waitIfTaskPaused(taskCtx, task.TaskID)
				if taskCtx.Err() != nil {
					return
				}
			}
			now := time.Now()
			progMu.Lock()
			delta := u.Current - lastCurrent
			if delta < 0 {
				delta = -delta
			}
			shouldEmit := u.Phase != lastPhase || u.Phase == "done" || u.Percent >= 100 ||
				delta >= 25 || now.Sub(lastUpdate) >= 250*time.Millisecond
			if shouldEmit {
				lastPhase = u.Phase
				lastCurrent = u.Current
				lastUpdate = now
			}
			progMu.Unlock()
			if shouldEmit && !n.isTaskPaused(task.TaskID) {
				detail := fmt.Sprintf("%s · %d / %d", u.Phase, u.Current, u.Total)
				_ = n.store.UpdateTask(context.Background(), task.TaskID, "running", detail, u.Percent, "")
				n.notify()
			}
		}
		if userOnProgress != nil {
			userOnProgress(u)
		}
	}

	rep, batch, err := migrate.Apply(taskCtx, n.store, req)
	if err != nil {
		status := "failed"
		if errors.Is(err, context.Canceled) || errors.Is(taskCtx.Err(), context.Canceled) {
			status = "cancelled"
		}
		if task.TaskID != "" {
			_ = n.store.UpdateTask(context.Background(), task.TaskID, status, storage.RedactLog(err.Error()), -1, err.Error())
		}
		n.notify()
		return rep, batch, err
	}
	if task.TaskID != "" {
		detail := fmt.Sprintf("Matched %d · Conflicts %d · Unmatched %d", rep.MatchedCount, rep.ConflictCount, rep.UnmatchedCount)
		_ = n.store.UpdateTask(context.Background(), task.TaskID, "completed", detail, 100, "")
	}
	if req.TargetLibraryID != "" && rep.MatchedCount > 0 {
		n.notifyPeersIfReady(ctx, req.TargetLibraryID, "metadata")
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
