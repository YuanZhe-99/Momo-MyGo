package gui

import (
	"context"
	"errors"
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/safefs"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/forms"
)

const (
	initialModeMerge          = "merge"
	initialModeBaselineLocal  = "baseline_local"
	initialModeBaselineRemote = "baseline_remote"
)

// syncViewState stores per-App transient desktop Sync and Devices sync-snapshot
// state without altering App's struct layout. Entries are reclaimed via
// runtime.AddCleanup when their owning App is garbage-collected.
type syncViewState struct {
	mu           sync.Mutex
	guards       []storage.SyncLibraryGuard
	states       []storage.SyncPeerLibraryState
	recoveries   []storage.SyncRecoveryRecord
	transfers    []peersync.TransferProgress
	rootReadable map[identity.LibraryID]bool

	remoteLibs    map[identity.NodeID][]peersync.SyncLibraryOffer
	remoteLoading map[identity.NodeID]bool
	requests      []storage.SyncLibraryRequest
	requestSelect map[string]identity.LibraryID
	requestSeen   map[string]bool
	requestInit   bool

	// Transient state for the #22/#23 initial-sync strategy modal.
	initLibID       identity.LibraryID
	initRemoteLibID identity.LibraryID
	initPlan        *peersync.InitialSyncPlan
	initLoading     bool
	initStarting    bool
	initErr         string
	initStale       bool

	// Device-local rate limit input signal (MB/s; "" or "0" means unlimited).
	rateMBInput *ui.Signal[string]
	rateLastBps int64

	// Explicit target library selection for the local library snapshot card.
	snapshotLibID identity.LibraryID

	// Inline two-step confirmation state for permanent recovery deletion.
	confirmDelRecID    string
	confirmDelAllScope string
	recBusy            bool

	// Structured notice tone and per-action busy flags for instant UI feedback.
	noticeTone        string
	noticeFromSyncErr bool
	syncNowBusy       map[string]bool
	reqBusy           map[string]bool
	guardBusy         map[identity.LibraryID]bool
	errClearBusy      map[string]bool
	snapBusy          bool
	optBusy           bool
}

var (
	syncStatesMu sync.Mutex
	syncStates   = map[weak.Pointer[App]]*syncViewState{}
)

// getSyncState returns the lazily created syncViewState for a, attaching a
// cleanup callback so the map entry is freed once a becomes unreachable.
func (a *App) getSyncState() *syncViewState {
	wp := weak.Make(a)
	syncStatesMu.Lock()
	defer syncStatesMu.Unlock()
	if st, ok := syncStates[wp]; ok {
		return st
	}
	var initBps int64
	if a.node != nil {
		initBps = a.node.Config().EffectiveSyncRateLimitBps()
	}
	st := &syncViewState{
		rootReadable:  map[identity.LibraryID]bool{},
		remoteLibs:    map[identity.NodeID][]peersync.SyncLibraryOffer{},
		remoteLoading: map[identity.NodeID]bool{},
		requestSelect: map[string]identity.LibraryID{},
		requestSeen:   map[string]bool{},
		syncNowBusy:   map[string]bool{},
		reqBusy:       map[string]bool{},
		guardBusy:     map[identity.LibraryID]bool{},
		errClearBusy:  map[string]bool{},
		rateMBInput:   ui.NewSignal(formatRateMBInput(initBps)),
		rateLastBps:   initBps,
	}
	syncStates[wp] = st
	runtime.AddCleanup(a, func(k weak.Pointer[App]) {
		syncStatesMu.Lock()
		delete(syncStates, k)
		syncStatesMu.Unlock()
	}, wp)
	return st
}

// applySyncRequests updates the durable request snapshot and emits one
// privacy-safe desktop notification for each newly observed incoming request.
// Inputs: requests loaded by Refresh. Must run on the UI thread.
func (a *App) applySyncRequests(requests []storage.SyncLibraryRequest) {
	st := a.getSyncState()
	st.mu.Lock()
	previous := st.requestSeen
	if previous == nil {
		previous = map[string]bool{}
	}
	newCount := 0
	seen := make(map[string]bool, len(requests))
	for _, req := range requests {
		if req.Direction != storage.SyncRequestDirectionIncoming || req.Status != storage.SyncRequestStatusPending {
			continue
		}
		seen[req.RequestID] = true
		if st.requestInit && !previous[req.RequestID] {
			newCount++
		}
	}
	st.requests = append([]storage.SyncLibraryRequest(nil), requests...)
	st.requestSeen = seen
	st.requestInit = true
	st.mu.Unlock()
	if newCount > 0 {
		a.sendTaskNotification("sync", "", "request", newCount)
	}
}

// pendingSyncRequestCount returns incoming requests that still require a local
// library choice and explicit acceptance.
func (a *App) pendingSyncRequestCount() int {
	st := a.getSyncState()
	st.mu.Lock()
	defer st.mu.Unlock()
	count := 0
	for _, req := range st.requests {
		if req.Direction == storage.SyncRequestDirectionIncoming && req.Status == storage.SyncRequestStatusPending {
			count++
		}
	}
	return count
}

// syncRequestSelection returns the current local-library choice for a request.
func (a *App) syncRequestSelection(requestID string) identity.LibraryID {
	st := a.getSyncState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.requestSelect[requestID]
}

// selectSyncRequestLibrary stores the recipient's current local-library choice.
func (a *App) selectSyncRequestLibrary(requestID string, libraryID identity.LibraryID) {
	st := a.getSyncState()
	st.mu.Lock()
	if libraryID == "" {
		delete(st.requestSelect, requestID)
	} else {
		st.requestSelect[requestID] = libraryID
	}
	st.mu.Unlock()
	a.changed()
}

// formatRateMBInput formats a bytes-per-second limit as a whole MB/s string for
// the device-local rate-limit input box (empty when unlimited).
func formatRateMBInput(bps int64) string {
	if bps <= 0 {
		return ""
	}
	mb := (bps + (1 << 20) - 1) >> 20
	if mb < 1 {
		mb = 1
	}
	return strconv.FormatInt(mb, 10)
}

// applySyncSnapshot updates the cached guards, peer-library states, recoveries,
// root-readability hints, and a.syncWarnings on the main thread from Refresh().
// Notes: Must be called on the UI thread; never stores raw filesystem paths in
// a.syncWarnings.
func (a *App) applySyncSnapshot(
	guards []storage.SyncLibraryGuard,
	states []storage.SyncPeerLibraryState,
	recoveries []storage.SyncRecoveryRecord,
	readable map[identity.LibraryID]bool,
) {
	st := a.getSyncState()
	st.mu.Lock()
	st.guards = append([]storage.SyncLibraryGuard(nil), guards...)
	st.states = append([]storage.SyncPeerLibraryState(nil), states...)
	st.recoveries = append([]storage.SyncRecoveryRecord(nil), recoveries...)
	st.rootReadable = readable
	if st.rootReadable == nil {
		st.rootReadable = map[identity.LibraryID]bool{}
	}
	if st.snapshotLibID != "" {
		found := false
		for _, l := range a.libraries {
			if l.LibraryID == st.snapshotLibID {
				found = true
				break
			}
		}
		if !found {
			st.snapshotLibID = ""
		}
	}
	if a.node != nil {
		bps := a.node.Config().EffectiveSyncRateLimitBps()
		if bps != st.rateLastBps {
			st.rateLastBps = bps
			if st.rateMBInput != nil {
				st.rateMBInput.Set(formatRateMBInput(bps))
			}
		}
	}
	st.mu.Unlock()

	var localNodeID identity.NodeID
	if a.node != nil {
		localNodeID = a.node.Config().NodeID
	}
	a.syncWarnings = mediagui.SyncWarnings(localNodeID, guards, states, a.libraries, a.peerOverview.Paired, mediagui.WarningText{Peer: L.ScopeAnotherDevice(), Library: L.NavLibrary(), Local: syncReasonText, Remote: L.SyncPausedByPeerBody})

	// Auto-clear stale top-level sync error banners once background or manual
	// sync recovers cleanly with zero remaining error/paused-warning states.
	st.mu.Lock()
	fromSyncErr := st.noticeFromSyncErr
	st.mu.Unlock()
	if fromSyncErr && a.backupNotice != "" && len(a.syncWarnings) == 0 {
		hasErr := false
		hasIdle := false
		for _, ps := range states {
			if ps.State == storage.SyncStateError || ps.State == storage.SyncStatePausedWarning {
				hasErr = true
				break
			}
			if ps.State == storage.SyncStateIdle {
				hasIdle = true
			}
		}
		if !hasErr && hasIdle {
			a.clearSyncNotice()
		}
	}
}

func (a *App) syncNoticeTone() string {
	st := a.getSyncState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.noticeTone != "" {
		return st.noticeTone
	}
	return "info"
}

func (a *App) setSyncNotice(tone, msg string) {
	st := a.getSyncState()
	st.mu.Lock()
	st.noticeTone = tone
	st.noticeFromSyncErr = false
	st.mu.Unlock()
	a.backupNotice = msg
}

func (a *App) setSyncErrorNotice(msg string) {
	st := a.getSyncState()
	st.mu.Lock()
	st.noticeTone = "danger"
	st.noticeFromSyncErr = true
	st.mu.Unlock()
	a.backupNotice = msg
}

func (a *App) clearSyncNotice() {
	st := a.getSyncState()
	st.mu.Lock()
	st.noticeTone = ""
	st.noticeFromSyncErr = false
	st.mu.Unlock()
	a.backupNotice = ""
}

// applySyncTransfersQuiet stores the latest live peer-sync transfer snapshot on
// the UI thread without triggering a redundant rebuild (used inside Refresh).
// Side effects: closes the initial-sync strategy modal once transfer progress
// begins for the active modal pair so the user immediately sees the progress bar.
func (a *App) applySyncTransfersQuiet(transfers []peersync.TransferProgress) {
	st := a.getSyncState()
	st.mu.Lock()
	st.transfers = append([]peersync.TransferProgress(nil), transfers...)
	if a.syncInitModalOpen && st.initStarting {
		peerID := identity.NodeID(a.syncInitPeerID)
		for _, tr := range transfers {
			if tr.LibraryID == st.initLibID && tr.PeerNodeID == peerID {
				st.initPlan = nil
				a.syncInitModalOpen = false
				break
			}
		}
	}
	st.mu.Unlock()
	a.syncKeepRunning()
}

// applySyncTransfers stores a live peer-sync transfer update pushed from
// core.Node.SubscribeSyncProgress and schedules a lightweight UI + tray refresh.
// Notes: Must run on the UI thread; performs zero SQLite queries.
func (a *App) applySyncTransfers(transfers []peersync.TransferProgress) {
	a.applySyncTransfersQuiet(transfers)
	a.changed()
	a.tray.refresh()
}

// syncTransfersSnapshot returns a copy of all currently active peer-sync
// transfers (both receiving and sending directions).
func (a *App) syncTransfersSnapshot() []peersync.TransferProgress {
	st := a.getSyncState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.transfers) == 0 {
		return nil
	}
	return append([]peersync.TransferProgress(nil), st.transfers...)
}

// aggregateSyncTransfers rolls up a slice of live transfers into aggregate
// completion percentage and byte/file totals.
func aggregateSyncTransfers(transfers []peersync.TransferProgress) (active bool, pct int, determinate bool, pendingFiles int, completedBytes, totalBytes, speedBps int64) {
	if len(transfers) == 0 {
		return false, 0, false, 0, 0, 0, 0
	}
	var totalFiles, completedFiles int
	for _, tr := range transfers {
		pendingFiles += max(0, tr.PendingFiles)
		totalFiles += max(0, tr.TotalFiles)
		completedFiles += max(0, tr.CompletedFiles)
		if tr.TotalBytes > 0 {
			totalBytes += tr.TotalBytes
			completedBytes += max(0, min(tr.CompletedBytes, tr.TotalBytes))
		} else if tr.CurrentFileTotalBytes > 0 {
			totalBytes += tr.CurrentFileTotalBytes
			completedBytes += max(0, min(tr.CurrentFileBytes, tr.CurrentFileTotalBytes))
		}
		if tr.SpeedBps > 0 {
			speedBps += tr.SpeedBps
		}
	}
	switch {
	case totalBytes > 0:
		pct = int((completedBytes * 100) / totalBytes)
		if pct == 100 && pendingFiles > 0 {
			pct = 99
		}
		pct = max(0, min(100, pct))
		determinate = true
	case totalFiles > 0:
		pct = max(0, min(100, (completedFiles*100)/totalFiles))
		determinate = true
	case len(transfers) == 1 && (transfers[0].Percent > 0 || transfers[0].CurrentFileTotalBytes > 0):
		pct = max(0, min(100, transfers[0].Percent))
		determinate = true
	}
	return true, pct, determinate, pendingFiles, completedBytes, totalBytes, speedBps
}

// syncAggregateProgress summarizes all active peer-sync transfers for Home
// overview tiles, sidebar badges, and tray menus.
// Returns: active flag, aggregate percentage, whether percentage is determinate,
// and a concise localized subtitle.
func (a *App) syncAggregateProgress() (active bool, pct int, determinate bool, summary string) {
	transfers := a.syncTransfersSnapshot()
	active, pct, determinate, pendingFiles, completedBytes, totalBytes, speedBps := aggregateSyncTransfers(transfers)
	if !active {
		return false, 0, false, ""
	}
	if len(transfers) == 1 {
		return true, pct, determinate, a.syncTransferStatusLine(transfers[0], false)
	}
	var parts []string
	if pendingFiles > 0 {
		parts = append(parts, L.SyncFilesLeft(pendingFiles))
	}
	if totalBytes > 0 {
		parts = append(parts, fmt.Sprintf("%s / %s", fmtBytes(completedBytes), fmtBytes(totalBytes)))
	}
	if speedBps > 0 {
		parts = append(parts, fmtBytes(speedBps)+"/s")
	}
	if len(parts) == 0 {
		return true, pct, determinate, L.SyncStateSyncing()
	}
	return true, pct, determinate, strings.Join(parts, " · ")
}

// syncLibraryTransferSummary aggregates active transfers belonging to libID.
func syncLibraryTransferSummary(libID identity.LibraryID, transfers []peersync.TransferProgress) (active bool, pct int, determinate bool) {
	var matched []peersync.TransferProgress
	for _, tr := range transfers {
		if tr.LibraryID == libID {
			matched = append(matched, tr)
		}
	}
	active, pct, determinate, _, _, _, _ = aggregateSyncTransfers(matched)
	return active, pct, determinate
}

// findSyncTransfers returns active transfers matching (libID, peerID).
func findSyncTransfers(transfers []peersync.TransferProgress, libID identity.LibraryID, peerID identity.NodeID) []peersync.TransferProgress {
	var out []peersync.TransferProgress
	for _, tr := range transfers {
		if tr.LibraryID == libID && tr.PeerNodeID == peerID {
			out = append(out, tr)
		}
	}
	return out
}

// transferDeterminatePct returns a [0, 100] meter value and label when tr has a
// known total size/file count, or (-1, "") for an indeterminate spinner.
func transferDeterminatePct(tr peersync.TransferProgress) (float64, string) {
	if tr.TotalBytes > 0 || tr.TotalFiles > 0 || tr.CurrentFileTotalBytes > 0 || tr.Percent > 0 {
		pct := max(0, min(100, tr.Percent))
		return float64(pct), strconv.Itoa(pct) + "%"
	}
	return -1, ""
}

// syncTransferStatusLine formats a calm, localized, privacy-safe status line
// describing one live transfer's direction, phase, remaining files, byte totals,
// throughput, resume state, and optional basename.
// Notes: Omits CurrentFile whenever PrivacyBlur is active and always strips any
// directory component via filepath.Base.
func (a *App) syncTransferStatusLine(tr peersync.TransferProgress, includeFile bool) string {
	var parts []string
	if tr.Direction == peersync.TransferDirectionSend {
		parts = append(parts, L.SyncDirSending())
	} else {
		parts = append(parts, L.SyncDirReceiving())
	}
	switch tr.Phase {
	case peersync.TransferPhasePreparing:
		parts = append(parts, L.SyncStatePreparing())
	case peersync.TransferPhaseMetadata:
		parts = append(parts, L.SyncPhaseMetadata())
	case peersync.TransferPhaseVerifying:
		parts = append(parts, L.SyncPhaseVerifying())
	case peersync.TransferPhasePaused:
		parts = append(parts, L.SyncStatePaused())
	}
	if tr.PendingFiles > 0 {
		parts = append(parts, L.SyncFilesLeft(tr.PendingFiles))
	}
	switch {
	case tr.TotalBytes > 0:
		parts = append(parts, fmt.Sprintf("%s / %s", fmtBytes(tr.CompletedBytes), fmtBytes(tr.TotalBytes)))
	case tr.CurrentFileTotalBytes > 0:
		parts = append(parts, fmtBytes(tr.CurrentFileBytes)+" / "+fmtBytes(tr.CurrentFileTotalBytes))
	case tr.CompletedBytes > 0:
		parts = append(parts, fmtBytes(tr.CompletedBytes))
	}
	if tr.SpeedBps > 0 {
		parts = append(parts, fmtBytes(tr.SpeedBps)+"/s")
	}
	if tr.ResumedBytes > 0 {
		parts = append(parts, L.SyncResumedNote())
	}
	if includeFile && !a.prefs.PrivacyBlur {
		if base := strings.TrimSpace(filepath.Base(strings.TrimSpace(tr.CurrentFile))); base != "" && base != "." && base != string(filepath.Separator) {
			parts = append(parts, base)
		}
	}
	return strings.Join(parts, " · ")
}

// showPeerInCatalogFilter reports whether a paired device should appear in
// catalog browsing filters (Library, Favorites, History toolbars, mobile filter
// chips, and the desktop sidebar device shortcuts).
// Inputs: pr is the paired peer record; selected is the currently active peer
// filter (empty when no specific peer is selected).
// Returns: false for zero-work mobile peers unless currently selected; true
// for desktop peers and any peer with synced works.
// Notes: Devices and Sync pages always list every paired device regardless of
// this helper.
func showPeerInCatalogFilter(pr storage.PairedPeer, selected identity.NodeID) bool {
	if selected != "" && pr.NodeID == selected {
		return true
	}
	if mediagui.IsMobilePeer(pr) && pr.SyncedWorks <= 0 {
		return false
	}
	return true
}

// hasCatalogFilterPeers reports whether at least one paired device is visible
// in catalog filters (controls whether the Remote scope option is enabled).
func (a *App) hasCatalogFilterPeers(selected identity.NodeID) bool {
	for _, pr := range a.peerOverview.Paired {
		if showPeerInCatalogFilter(pr, selected) {
			return true
		}
	}
	return false
}

// peerHasPausedWarning reports whether peerID currently has any paused_warning
// sync state or active sync warning entry.
func (a *App) peerHasPausedWarning(peerID identity.NodeID) bool {
	pid := string(peerID)
	for _, w := range a.syncWarnings {
		if w.PeerID == pid {
			return true
		}
	}
	st := a.getSyncState()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, ps := range st.states {
		if ps.NodeID == peerID && ps.State == storage.SyncStatePausedWarning {
			return true
		}
	}
	return false
}

// peerNameByID returns the user-facing display name for a paired device, or a
// generic localized fallback when unknown (never exposing raw node IDs).
func (a *App) peerNameByID(peerID identity.NodeID) string {
	for _, pr := range a.peerOverview.Paired {
		if pr.NodeID == peerID && strings.TrimSpace(pr.DisplayName) != "" {
			return pr.DisplayName
		}
	}
	return L.ScopeAnotherDevice()
}

// syncReasonText maps a #21 guard reason code and optional detail code to a
// calm localized explanation without exposing filesystem paths.
func syncReasonText(reason, detailCode string, expected, missing int) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case storage.GuardReasonLibraryRemoved:
		return L.SyncReasonLibraryRemoved()
	case storage.GuardReasonRootMissing:
		switch strings.ToLower(strings.TrimSpace(detailCode)) {
		case safefs.DetailNotDirectory:
			return L.SyncReasonRootNotDirectory()
		case safefs.DetailNoRoots:
			return L.SyncReasonRootNoRoots()
		default:
			return L.SyncReasonRootMissing()
		}
	case storage.GuardReasonRootIOError:
		if strings.EqualFold(strings.TrimSpace(detailCode), safefs.DetailRootMarkerMismatch) {
			return L.SyncReasonRootMarkerMismatch()
		}
		return L.SyncReasonRootIOError()
	case storage.GuardReasonRootPermission:
		return L.SyncReasonRootPermission()
	case storage.GuardReasonRootEmptyMount:
		return L.SyncReasonRootEmptyMount()
	case storage.GuardReasonMassDeleteGuard:
		if expected > 0 || missing > 0 {
			return L.SyncReasonMassDeleteGuard(expected, missing)
		}
		return L.SyncPauseWarnBody()
	default:
		return L.SyncPauseWarnBody()
	}
}

// syncStateBadge maps a (mode, persisted state, online) tuple to a semantic
// statusPill tone and localized label.
func syncStateBadge(mode string, ps storage.SyncPeerLibraryState, hasState, online bool) (tone, label string) {
	if hasState {
		switch ps.State {
		case storage.SyncStatePausedWarning:
			return "warn", L.SyncStatePausedWarning()
		case storage.SyncStateAwaitingInitialPlan:
			return "accent", L.SyncStateAwaitingPlan()
		case storage.SyncStateInitialDedup:
			return "sync", L.SyncStatePreparing()
		case storage.SyncStateInitialSync, storage.SyncStateSyncing:
			return "sync", L.SyncStateSyncing()
		case storage.SyncStateAwaitingPeer:
			return "muted", L.SyncStateAwaitingPeer()
		case storage.SyncStatePaused:
			return "warn", L.SyncStatePaused()
		case storage.SyncStateConflict:
			return "warn", L.SyncStateConflict()
		case storage.SyncStateError:
			return "danger", L.SyncStateError()
		case storage.SyncStateOffline:
			return "muted", L.SyncStateOffline()
		case storage.SyncStateIdle:
			if mode == storage.SyncModeSync {
				if !online {
					return "muted", L.SyncStateOffline()
				}
				return "ok", L.SyncStateIdle()
			}
		case storage.SyncStateStreamOnly:
			if !online {
				return "muted", L.SyncStateOffline()
			}
			return "ok", L.SyncStateStreamOnly()
		}
	}
	switch mode {
	case storage.SyncModeSync:
		if !online {
			return "muted", L.SyncStateOffline()
		}
		return "muted", L.SyncStateAwaitingPeer()
	case storage.SyncModeStream:
		if !online {
			return "muted", L.SyncStateOffline()
		}
		return "ok", L.SyncStateStreamOnly()
	default:
		if online {
			return "ok", L.StatusOnline()
		}
		return "muted", L.SyncStateOffline()
	}
}

// backupPage delegates to syncPage so shell.go's existing pageBackup route
// compiles untouched.
func (a *App) backupPage() { a.syncPage() }

// syncPage renders the v0.2 symmetric peer-sync workspace matching
// design/Sync.html: paused-warning banners (#21), calm empty state with 0
// paired devices, explicit library scope bar, per-library × per-device access
// matrix, initial-sync strategy modal (#22/#23), device-local sync options,
// recovery area, and local library snapshot export/import.
func (a *App) syncPage() {
	p := a.pal()
	st := a.getSyncState()
	st.mu.Lock()
	guards := append([]storage.SyncLibraryGuard(nil), st.guards...)
	states := append([]storage.SyncPeerLibraryState(nil), st.states...)
	recoveries := append([]storage.SyncRecoveryRecord(nil), st.recoveries...)
	transfers := append([]peersync.TransferProgress(nil), st.transfers...)
	rootReadable := make(map[identity.LibraryID]bool, len(st.rootReadable))
	for k, v := range st.rootReadable {
		rootReadable[k] = v
	}
	remoteLibs := make(map[identity.NodeID][]peersync.SyncLibraryOffer, len(st.remoteLibs))
	for k, v := range st.remoteLibs {
		remoteLibs[k] = append([]peersync.SyncLibraryOffer(nil), v...)
	}
	requests := append([]storage.SyncLibraryRequest(nil), st.requests...)
	pendingRequests := 0
	for _, req := range requests {
		if req.Direction == storage.SyncRequestDirectionIncoming && req.Status == storage.SyncRequestStatusPending {
			pendingRequests++
		}
	}
	snapshotLibID := st.snapshotLibID
	rateSig := st.rateMBInput
	syncAllBusy := st.syncNowBusy[""]
	st.mu.Unlock()

	peers := a.peerOverview.Paired
	hasPeers := len(peers) > 0

	// Resolve explicitly displayed library without mutating App during build.
	var selLib *storage.Library
	if a.syncSelectedLibID != "" {
		want := identity.LibraryID(a.syncSelectedLibID)
		for i := range a.libraries {
			if a.libraries[i].LibraryID == want {
				selLib = &a.libraries[i]
				break
			}
		}
	}
	if selLib == nil && len(a.libraries) > 0 {
		selLib = &a.libraries[0]
	}

	var selLibID identity.LibraryID
	if selLib != nil {
		selLibID = selLib.LibraryID
	}

	hasActiveSyncPeer := false
	hasActiveTransfer, aggPct, aggDet, _, _, _, _ := aggregateSyncTransfers(transfers)
	isSyncing := hasActiveTransfer
	for _, pr := range peers {
		if mediagui.IsMobilePeer(pr) {
			continue
		}
		for _, lib := range a.libraries {
			if mediagui.EffectiveSyncMode(mediagui.FindPermission(a.peerOverview.Permissions, pr.NodeID, lib.LibraryID)) == storage.SyncModeSync {
				hasActiveSyncPeer = true
			}
		}
	}
	for _, ps := range states {
		if ps.State == storage.SyncStateSyncing || ps.State == storage.SyncStateInitialSync || ps.State == storage.SyncStateInitialDedup {
			isSyncing = true
			break
		}
	}
	var localNodeID identity.NodeID
	if a.node != nil {
		localNodeID = a.node.Config().NodeID
	}
	hasLocalPauseForSel := false
	for _, g := range guards {
		if g.Paused && selLibID != "" && g.LibraryID == selLibID {
			hasLocalPauseForSel = true
			break
		}
	}

	ui.Box().Key("sync-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			a.paneHeader(paneHead{
				lead:  func() { ui.Icon(icSync).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
				title: L.SyncTitle(),
				badge: func() {
					switch {
					case len(a.syncWarnings) > 0:
						statusPill(p, "warn", L.SyncStatePausedWarning())
					case pendingRequests > 0:
						statusPill(p, "warn", L.SyncRequestsPendingCount(pendingRequests))
					case !hasPeers:
						statusPill(p, "muted", L.TrayStatusLocalOnly())
					case isSyncing:
						if hasActiveTransfer && aggDet {
							statusPill(p, "sync", L.SyncStateSyncingPct(aggPct))
						} else {
							statusPill(p, "sync", L.SyncStateSyncing())
						}
					case hasActiveSyncPeer:
						statusPill(p, "ok", L.StatusSynced())
					default:
						statusPill(p, "ok", L.SyncStateStreamOnly())
					}
				},
				actions: func() {
					syncAllLbl := L.SyncNowBtn()
					if syncAllBusy {
						syncAllLbl = L.ActionSyncingBusy()
					}
					btn(p, btnOpts{
						key:      "sync-now-all",
						icon:     icRefresh,
						label:    syncAllLbl,
						variant:  btnDefault,
						small:    true,
						disabled: !hasPeers || (hasActiveSyncPeer && hasLocalPauseForSel),
						busy:     syncAllBusy,
						onClick:  func() { a.runSyncNow(selLibID, "") },
					})
					if !hasPeers {
						return
					}
					btn(p, btnOpts{
						key:     "sync-connect-device",
						icon:    icPlus,
						label:   L.SyncConnectDevice(),
						variant: btnPrimary,
						small:   true,
						onClick: func() { a.openPairDialog() },
					})
				},
			})

			a.scrollView("sync-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				forms.CenteredColumn("sync-content", 920).Style(s.Padding(20, 24), s.Gap(18)).Children(func() {
					if a.backupNotice != "" {
						a.renderToneNoticeBanner(p, "sync-notice", a.syncNoticeTone(), a.backupNotice, a.act(func() { a.clearSyncNotice() }))
					}

					a.renderSyncRequestCards(p, requests)

					// #21 Paused-warning banners (surviving library_removed guards,
					// active guards for the selected library, and remote peer pauses).
					a.renderSyncPausedBanners(p, localNodeID, selLibID, guards, states, rootReadable)

					// Live active transfer progress bars (across all libraries & directions).
					if len(transfers) > 0 {
						a.renderSyncActiveTransfersBanner(p, transfers)
					}

					// Calm empty state when 0 paired devices exist.
					if !hasPeers {
						ui.Row().Key("sync-lead-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							scopeTag(p, L.ScopeLibraryDevice())
							ui.Text(L.BackupBannerTitle()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
						})
						emptyBox(p, icSync, L.SyncEmptyTitle(), L.SyncEmptyBody(), func() {
							btn(p, btnOpts{
								key:     "sync-empty-connect",
								icon:    icQrCode,
								label:   L.SyncEmptyBtn(),
								variant: btnPrimary,
								onClick: func() { a.openPairDialog() },
							})
						})
					} else {
						// Calm scope intro line matching design/Sync.html.
						ui.Row().Key("sync-lead-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							scopeTag(p, L.ScopeLibraryDevice())
							ui.Text(L.SyncLead()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1), s.MinWidth(220))
						})

						// Explicit library scope bar (never hidden when 1 library exists).
						scopeBar(p, L.ScopeLibrary(), func() {
							if len(a.libraries) == 0 {
								ui.Text(L.ScopeNoLibraries()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
								btn(p, btnOpts{
									key:     "sync-add-lib",
									icon:    icPlus,
									label:   L.NavAddLibrary(),
									variant: btnDefault,
									small:   true,
									onClick: a.act(func() {
										a.addingLibrary = true
										a.setupErr = ""
									}),
								})
								return
							}
							a.renderLibraryPicker(p, "sync-lib", selLibID, func(id identity.LibraryID) {
								a.syncSelectedLibID = string(id)
								a.changed()
							})
						})

						// Per-library × per-device matrix for the selected library.
						if selLib != nil {
							a.renderSyncLibraryMatrix(p, *selLib, peers, states, remoteLibs, transfers, hasLocalPauseForSel)
						}
					}

					// Device-local sync options (always scoped to This device).
					if hasPeers {
						a.renderSyncDeviceOptions(p, rateSig)
					}

					// Sync recovery area (restorable deleted/pruned files).
					a.renderSyncRecoverySection(p, selLibID, recoveries)

					// Local single-library snapshot export / import (always available).
					a.renderSyncLocalSnapshotCard(p, selLibID, snapshotLibID)
				})
			})
		})

		if a.syncInitModalOpen {
			a.syncInitModal(p, st)
		}
	})
}

// renderLibraryPicker renders an explicit library selector (never hidden even
// when only one library exists) using segControl for small lists and
// ui.SelectNamed when more than 5 libraries are configured.
func (a *App) renderLibraryPicker(p *palette, keyPrefix string, activeID identity.LibraryID, onPick func(identity.LibraryID)) {
	if len(a.libraries) <= 5 {
		opts := make([]segOpt, 0, len(a.libraries))
		for _, lib := range a.libraries {
			l := lib
			opts = append(opts, segOpt{
				key:     keyPrefix + "-" + string(l.LibraryID),
				label:   l.Name,
				active:  l.LibraryID == activeID,
				onClick: func() { onPick(l.LibraryID) },
			})
		}
		segControl(p, keyPrefix+"-seg", opts)
		return
	}
	ids := make([]string, 0, len(a.libraries))
	names := make(map[string]string, len(a.libraries))
	for _, lib := range a.libraries {
		id := string(lib.LibraryID)
		ids = append(ids, id)
		names[id] = lib.Name
	}
	sig := ui.NewSignal(string(activeID))
	ui.SelectNamed(sig, ids, func(v string) string {
		if n, ok := names[v]; ok {
			return n
		}
		return L.ScopeSelectLibrary()
	}).Key(keyPrefix + "-select").Style(s.MinWidth(185)).OnChange(func() {
		if v := sig.Peek(); v != "" && v != string(activeID) {
			onPick(identity.LibraryID(v))
		}
	})
}

// renderSyncRequestCards displays incoming requests that require a recipient
// library choice, plus outgoing requests waiting for the other device.
func (a *App) renderSyncRequestCards(p *palette, requests []storage.SyncLibraryRequest) {
	var incoming []storage.SyncLibraryRequest
	var outgoing []storage.SyncLibraryRequest
	for _, req := range requests {
		if req.Status != storage.SyncRequestStatusPending {
			continue
		}
		if req.Direction == storage.SyncRequestDirectionIncoming {
			incoming = append(incoming, req)
		} else if req.Direction == storage.SyncRequestDirectionOutgoing {
			outgoing = append(outgoing, req)
		}
	}
	if len(incoming) == 0 && len(outgoing) == 0 {
		return
	}

	ui.Column().Key("sync-request-cards").Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		if len(incoming) > 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				iconTile(p, icBell, 28, "warn")
				ui.Text(L.SyncRequestSectionTitle()).Style(s.FontSize(13), s.FontWeight(700), s.TextColor(p.text))
				statusPill(p, "warn", L.SyncRequestsPendingCount(len(incoming)))
			})
		}
		for _, request := range incoming {
			req := request
			peerName := a.peerNameByID(req.PeerNodeID)
			selected := a.syncRequestSelection(req.RequestID)
			if selected == "" {
				selected = a.suggestedSyncRequestLibrary(req.SourceLibraryName)
			}
			ui.Column().Key("sync-request-in-"+req.RequestID).Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
					iconTile(p, icLayers, 34, "warn")
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(L.SyncRequestIncomingTitle(peerName)).Style(s.FontSize(13.5), s.FontWeight(700), s.TextColor(p.text))
							statusPill(p, "warn", L.SyncRequestNeedsChoice())
						})
						ui.Text(L.SyncRequestIncomingBody(peerName, req.SourceLibraryName)).Style(s.FontSize(fontSmall), s.TextColor(p.text))
						if errMsg := strings.TrimSpace(req.LastError); errMsg != "" {
							ui.Text(errMsg).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
						}
					})
				})
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl), s.Background(p.surface), s.Gap(6)).Children(func() {
					ui.Text(L.SyncRequestChooseLibrary()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(L.SyncRequestChooseLibraryDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					if len(a.libraries) == 0 {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(L.SyncRequestNoLibraries()).Style(s.FontSize(fontSmall), s.TextColor(p.danger), s.Grow(1))
							btn(p, btnOpts{
								key: "sync-request-add-library-" + req.RequestID, icon: icPlus,
								label: L.SyncRequestAddLibrary(), variant: btnDefault, small: true,
								onClick: a.act(func() { a.addingLibrary = true; a.setupErr = "" }),
							})
						})
					} else {
						a.renderLibraryPicker(p, "sync-request-lib-"+req.RequestID, selected, func(id identity.LibraryID) {
							a.selectSyncRequestLibrary(req.RequestID, id)
						})
						if suggested := a.suggestedSyncRequestLibrary(req.SourceLibraryName); suggested != "" && selected == suggested {
							ui.Text(L.SyncRequestSuggested()).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
						}
					}
				})
				reqSt := a.getSyncState()
				reqSt.mu.Lock()
				rBusy := reqSt.reqBusy[req.RequestID]
				reqSt.mu.Unlock()
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
					btn(p, btnOpts{
						key: "sync-request-decline-" + req.RequestID, label: L.SyncRequestDecline(), variant: btnGhost, small: true,
						disabled: rBusy,
						onClick:  func() { a.declineSyncLibraryRequest(req.RequestID, peerName) },
					})
					accLbl := L.SyncRequestAccept()
					if rBusy {
						accLbl = L.ActionSavingBusy()
					}
					btn(p, btnOpts{
						key: "sync-request-accept-" + req.RequestID, icon: icCheck, label: accLbl, variant: btnPrimary, small: true,
						disabled: selected == "", busy: rBusy, onClick: func() { a.acceptSyncLibraryRequest(req.RequestID, selected, peerName) },
					})
				})
			})
		}
		for _, request := range outgoing {
			req := request
			peerName := a.peerNameByID(req.PeerNodeID)
			reqSt := a.getSyncState()
			reqSt.mu.Lock()
			rBusy := reqSt.reqBusy[req.RequestID]
			reqSt.mu.Unlock()
			errMsg := strings.TrimSpace(req.LastError)
			failed := errMsg != ""
			bg, border := p.surface, p.border
			icon, iconTone := icClock, "accent"
			title := L.SyncRequestOutgoingTitle(peerName)
			pillTone, pillLabel := "accent", L.SyncRequestWaitingForChoice()
			if failed {
				bg, border = p.dangerBg, p.dangerBorder
				icon, iconTone = icAlertTriangle, "danger"
				title = L.SyncRequestDeliveryFailed(peerName)
				pillTone, pillLabel = "danger", L.SyncRequestDeliveryFailedBadge()
			}
			ui.Row().Key("sync-request-out-"+req.RequestID).Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard), s.Background(bg),
				s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Gap(10), s.Wrap(true),
			).Children(func() {
				iconTile(p, icon, 30, iconTone)
				ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
						statusPill(p, pillTone, pillLabel)
					})
					ui.Text(L.SyncRequestOutgoingBody(req.SourceLibraryName)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					if failed {
						ui.Text(errMsg).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
					if failed {
						retryLbl := L.SyncRequestRetryBtn()
						if rBusy {
							retryLbl = L.ActionSendingBusy()
						}
						btn(p, btnOpts{
							key:     "sync-request-retry-" + req.RequestID,
							icon:    icRefresh,
							label:   retryLbl,
							variant: btnPrimary,
							small:   true,
							busy:    rBusy,
							onClick: func() { a.retrySyncLibraryRequest(req.RequestID, peerName) },
						})
					} else {
						resendLbl := L.SyncRequestResendBtn()
						if rBusy {
							resendLbl = L.ActionSendingBusy()
						}
						btn(p, btnOpts{
							key:     "sync-request-resend-" + req.RequestID,
							icon:    icRefresh,
							label:   resendLbl,
							variant: btnDefault,
							small:   true,
							busy:    rBusy,
							onClick: func() { a.retrySyncLibraryRequest(req.RequestID, peerName) },
						})
					}
					btn(p, btnOpts{
						key:      "sync-request-cancel-" + req.RequestID,
						label:    L.SyncRequestCancelBtn(),
						variant:  btnGhost,
						small:    true,
						disabled: rBusy,
						onClick:  func() { a.cancelSyncLibraryRequest(req.RequestID) },
					})
				})
			})
		}
	})
}

// suggestedSyncRequestLibrary finds a case-insensitive local name match for a
// request without accepting or persisting the request.
func (a *App) suggestedSyncRequestLibrary(sourceName string) identity.LibraryID {
	want := strings.TrimSpace(sourceName)
	if want == "" {
		return ""
	}
	for _, lib := range a.libraries {
		if strings.EqualFold(strings.TrimSpace(lib.Name), want) {
			return lib.LibraryID
		}
	}
	return ""
}

// renderSyncPausedBanners displays #21 paused-warning cards for surviving
// library_removed guards, paused local guards on the selected library, remote
// paused_warning peer states, and any fallback a.syncWarnings entries.
// Notes: Never auto-resumes; every recovery path requires an explicit click.
func (a *App) renderSyncPausedBanners(
	p *palette,
	localNodeID identity.NodeID,
	selLibID identity.LibraryID,
	guards []storage.SyncLibraryGuard,
	states []storage.SyncPeerLibraryState,
	rootReadable map[identity.LibraryID]bool,
) {
	renderedGuard := map[identity.LibraryID]bool{}
	shownAny := false

	for _, guard := range guards {
		g := guard
		if !g.Paused {
			continue
		}
		if g.Reason != storage.GuardReasonLibraryRemoved && selLibID != "" && g.LibraryID != selLibID {
			continue
		}
		renderedGuard[g.LibraryID] = true
		shownAny = true
		a.renderLocalGuardCard(p, g, rootReadable[g.LibraryID])
	}

	// Mention other paused local libraries with a quick jump button.
	for _, guard := range guards {
		g := guard
		if !g.Paused || renderedGuard[g.LibraryID] {
			continue
		}
		shownAny = true
		libName := strings.TrimSpace(g.LibraryName)
		if libName == "" {
			libName = a.libraryNameByID(g.LibraryID)
		}
		if libName == "" {
			libName = L.NavLibrary()
		}
		ui.Row().Key("sync-warn-other-"+string(g.LibraryID)).Style(
			s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
			s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
			s.Align(s.Center), s.Gap(10),
		).Children(func() {
			iconTile(p, icShieldAlert, 28, "warn")
			ui.Text(L.SyncPauseWarnTitle(libName)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			btn(p, btnOpts{
				key:     "sync-warn-jump-" + string(g.LibraryID),
				label:   L.SyncManageBtn(),
				variant: btnDefault,
				small:   true,
				onClick: a.act(func() { a.syncSelectedLibID = string(g.LibraryID) }),
			})
		})
	}

	// Remote paused_warning peer states for the selected library.
	for _, state := range states {
		ps := state
		if ps.State != storage.SyncStatePausedWarning {
			continue
		}
		if selLibID != "" && ps.LibraryID != selLibID {
			continue
		}
		if renderedGuard[ps.LibraryID] && (ps.PauseOriginNodeID == "" || ps.PauseOriginNodeID == localNodeID) {
			continue
		}
		shownAny = true
		peerName := a.peerNameByID(ps.NodeID)
		libName := a.libraryNameByID(ps.LibraryID)
		if libName == "" {
			libName = L.NavLibrary()
		}
		gSt := a.getSyncState()
		gSt.mu.Lock()
		unlinking := gSt.guardBusy[ps.LibraryID]
		gSt.mu.Unlock()
		ui.Row().Key("sync-warn-peer-"+string(ps.NodeID)+"-"+string(ps.LibraryID)).Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
			s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
			s.Align(s.Center), s.Gap(12), s.Wrap(true),
		).Children(func() {
			iconTile(p, icShieldAlert, 34, "warn")
			ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.SyncPausedByPeer(peerName)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
					statusPill(p, "warn", L.SyncStatePausedWarning())
				})
				ui.Text(L.SyncPausedByPeerBody(peerName, libName)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
			btn(p, btnOpts{
				key:     "sync-unlink-peer-" + string(ps.NodeID) + "-" + string(ps.LibraryID),
				label:   L.SyncKeepUnlinkedBtn(),
				variant: btnDefault,
				small:   true,
				busy:    unlinking,
				onClick: func() { a.unlinkPeerLibrary(ps.LibraryID, ps.NodeID) },
			})
		})
	}

	// Fallback when a caller populated a.syncWarnings without Refresh() guards.
	if !shownAny && len(a.syncWarnings) > 0 {
		for _, w := range a.syncWarnings {
			warn := w
			libName := a.libraryNameByID(identity.LibraryID(warn.LibraryID))
			if libName == "" {
				libName = L.NavLibrary()
			}
			body := strings.TrimSpace(warn.Message)
			if body == "" {
				body = syncReasonText(warn.Kind, "", 0, 0)
			}
			ui.Row().Key("sync-warn-fb-"+warn.ID).Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
				s.Align(s.Center), s.Gap(12), s.Wrap(true),
			).Children(func() {
				iconTile(p, icShieldAlert, 34, "warn")
				ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(L.SyncPauseWarnTitle(libName)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
						statusPill(p, "warn", L.SyncStatePausedWarning())
					})
					ui.Text(body).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			})
		}
	}
}

// renderLocalGuardCard renders one prominent local #21 paused-warning card with
// localized reason text, optional root-readable hint, and explicit manual
// resolution buttons.
func (a *App) renderLocalGuardCard(p *palette, g storage.SyncLibraryGuard, readable bool) {
	libName := strings.TrimSpace(g.LibraryName)
	if libName == "" {
		libName = a.libraryNameByID(g.LibraryID)
	}
	if libName == "" {
		libName = L.NavLibrary()
	}
	reasonText := syncReasonText(g.Reason, g.DetailCode, g.ExpectedFiles, g.ObservedMissing)
	id := string(g.LibraryID)
	gSt := a.getSyncState()
	gSt.mu.Lock()
	gBusy := gSt.guardBusy[g.LibraryID]
	gSt.mu.Unlock()

	hasActivePeerBinding := len(g.PeerBindings) > 0
	if !hasActivePeerBinding {
		for _, pr := range a.peerOverview.Paired {
			if mediagui.EffectiveSyncMode(mediagui.FindPermission(a.peerOverview.Permissions, pr.NodeID, g.LibraryID)) == storage.SyncModeSync {
				hasActivePeerBinding = true
				break
			}
		}
	}

	ui.Column().Key("sync-guard-"+id).Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			iconTile(p, icShieldAlert, 34, "warn")
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.SyncPauseWarnTitle(libName)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
					statusPill(p, "warn", L.SyncStatePausedWarning())
				})
				ui.Text(reasonText).Style(s.FontSize(fontSmall), s.TextColor(p.text))
				if readable {
					ui.Text(L.SyncRootReadableHint()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.success))
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
			if !hasActivePeerBinding {
				btn(p, btnOpts{
					key:     "sync-guard-dismiss-" + id,
					icon:    icClose,
					label:   L.SyncGuardDismissBtn(),
					variant: btnDefault,
					small:   true,
					busy:    gBusy,
					onClick: func() { a.dismissOrphanedGuard(g.LibraryID) },
				})
			}
			switch g.Reason {
			case storage.GuardReasonLibraryRemoved:
				btn(p, btnOpts{
					key:      "sync-unlink-rem-" + id,
					label:    L.SyncKeepUnlinkedBtn(),
					variant:  btnDefault,
					small:    true,
					disabled: gBusy,
					onClick:  func() { a.resolveRemovedLibrary(g.LibraryID, g.LibraryName, false) },
				})
				btn(p, btnOpts{
					key:     "sync-rebind-" + id,
					icon:    icFolderOpen,
					label:   L.SyncRebindResumeBtn(),
					variant: btnPrimary,
					small:   true,
					busy:    gBusy,
					onClick: func() { a.resolveRemovedLibrary(g.LibraryID, g.LibraryName, true) },
				})
			case storage.GuardReasonMassDeleteGuard:
				btn(p, btnOpts{
					key:      "sync-confirm-mass-" + id,
					label:    L.SyncConfirmMassDelete(),
					variant:  btnDanger,
					small:    true,
					disabled: gBusy,
					onClick:  func() { a.resumeLibrarySync(g.LibraryID, peersync.ResumeOptions{AcceptMassDelete: true}) },
				})
				btn(p, btnOpts{
					key:     "sync-resume-" + id,
					icon:    icRefresh,
					label:   L.SyncResumeBtn(),
					variant: btnPrimary,
					small:   true,
					busy:    gBusy,
					onClick: func() { a.resumeLibrarySync(g.LibraryID, peersync.ResumeOptions{}) },
				})
			case storage.GuardReasonRootEmptyMount:
				btn(p, btnOpts{
					key:      "sync-confirm-empty-" + id,
					label:    L.SyncConfirmEmptyRoot(),
					variant:  btnDanger,
					small:    true,
					disabled: gBusy,
					onClick:  func() { a.resumeLibrarySync(g.LibraryID, peersync.ResumeOptions{AcceptEmptyRoot: true}) },
				})
				btn(p, btnOpts{
					key:     "sync-resume-" + id,
					icon:    icRefresh,
					label:   L.SyncResumeBtn(),
					variant: btnPrimary,
					small:   true,
					busy:    gBusy,
					onClick: func() { a.resumeLibrarySync(g.LibraryID, peersync.ResumeOptions{}) },
				})
			default:
				btn(p, btnOpts{
					key:      "sync-rechoose-root-" + id,
					icon:     icFolderOpen,
					label:    L.ActionChooseFolder(),
					variant:  btnDefault,
					small:    true,
					disabled: gBusy,
					onClick:  func() { a.resumeLibrarySyncWithFolder(g.LibraryID) },
				})
				btn(p, btnOpts{
					key:     "sync-resume-" + id,
					icon:    icRefresh,
					label:   L.SyncResumeBtn(),
					variant: btnPrimary,
					small:   true,
					busy:    gBusy,
					onClick: func() { a.resumeLibrarySync(g.LibraryID, peersync.ResumeOptions{}) },
				})
			}
		})
	})
}

// renderHomeSyncBar renders a compact aggregate peer-sync progress banner on
// Home with a direct shortcut button to the Sync page.
func (a *App) renderHomeSyncBar(p *palette, pct int, determinate bool, summary string) {
	pctVal := float64(-1)
	pctText := ""
	if determinate {
		pctVal = float64(pct)
		pctText = strconv.Itoa(pct) + "%"
	}
	mediagui.ProgressBar(taskColors(p), "home-syncbar", L.SyncActiveTransfersTitle(), summary, pctText, pctVal, func() {
		btn(p, btnOpts{
			key:     "home-syncbar-open",
			label:   L.NavSync(),
			variant: btnGhost,
			small:   true,
			onClick: func() { a.navigateTo(pageBackup) },
		})
	})
}

// renderSyncActiveTransfersBanner displays live progress bars for every
// currently active receiving or sending peer-sync transfer across all libraries,
// matching Momo MyGo's inline progress banner style.
func (a *App) renderSyncActiveTransfersBanner(p *palette, transfers []peersync.TransferProgress) {
	ui.Column().Key("sync-active-transfers").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.SyncActiveTransfersTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted))
			statusPill(p, "sync", strconv.Itoa(len(transfers)))
		})
		for _, transfer := range transfers {
			tr := transfer
			libName := a.libraryNameByID(tr.LibraryID)
			if libName == "" {
				libName = L.NavLibrary()
			}
			peerName := a.peerNameByID(tr.PeerNodeID)
			arrow := "←"
			if tr.Direction == peersync.TransferDirectionSend {
				arrow = "→"
			}
			title := fmt.Sprintf("%s %s %s", libName, arrow, peerName)
			sub := a.syncTransferStatusLine(tr, true)
			pctVal, pctText := transferDeterminatePct(tr)
			var onCancel func()
			if tr.Direction == peersync.TransferDirectionReceive && a.node != nil {
				libID, peerID := tr.LibraryID, tr.PeerNodeID
				onCancel = func() { a.cancelPeerLibrarySync(libID, peerID) }
			}
			barKey := "sync-xfer-" + string(tr.LibraryID) + "-" + string(tr.PeerNodeID) + "-" + tr.Direction
			scanBar(p, barKey, title, sub, pctText, pctVal, func() {
				a.navigateTo(pageTasks)
			}, onCancel)
		}
	})
}

// renderSyncLibraryMatrix renders the per-library × per-device sharing card for
// lib matching design/Sync.html. Remote root_path values are never shown.
func (a *App) renderSyncLibraryMatrix(
	p *palette,
	lib storage.Library,
	peers []storage.PairedPeer,
	states []storage.SyncPeerLibraryState,
	remoteLibs map[identity.NodeID][]peersync.SyncLibraryOffer,
	transfers []peersync.TransferProgress,
	hasLocalPause bool,
) {
	syncedAny := false
	for _, pr := range peers {
		if mediagui.EffectiveSyncMode(mediagui.FindPermission(a.peerOverview.Permissions, pr.NodeID, lib.LibraryID)) == storage.SyncModeSync {
			syncedAny = true
			break
		}
	}
	libTransferActive, libTransferPct, libTransferDet := syncLibraryTransferSummary(lib.LibraryID, transfers)
	libStateSyncing := false
	for _, ps := range states {
		if ps.LibraryID == lib.LibraryID && (ps.State == storage.SyncStateSyncing || ps.State == storage.SyncStateInitialSync || ps.State == storage.SyncStateInitialDedup) {
			libStateSyncing = true
			break
		}
	}
	tileTone := "accent"
	headerIc := icFolder
	if hasLocalPause {
		tileTone = "warn"
		headerIc = icShieldAlert
	}

	ui.Column().Key("sync-lib-card-"+string(lib.LibraryID)).Style(
		s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Gap(12), s.Align(s.Center), s.Wrap(true),
		).Children(func() {
			iconTile(p, headerIc, 34, tileTone)
			ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(lib.Name).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
					switch {
					case hasLocalPause:
						statusPill(p, "warn", L.SyncStatePausedWarning())
					case libTransferActive && libTransferDet:
						statusPill(p, "sync", L.SyncStateSyncingPct(libTransferPct))
					case libTransferActive || libStateSyncing:
						statusPill(p, "sync", L.SyncStateSyncing())
					case syncedAny:
						statusPill(p, "ok", L.StatusSynced())
					default:
						statusPill(p, "ok", L.SyncStateStreamOnly())
					}
				})
				sub := L.SyncNotSharedAny()
				if len(lib.Roots) > 0 {
					sub = strings.Join(lib.Roots, " · ")
				}
				ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
			})
			btn(p, btnOpts{
				key:     "sync-org-rules-" + string(lib.LibraryID),
				label:   L.SyncOrganizeRules(),
				variant: btnGhost,
				small:   true,
				onClick: func() {
					a.selectedOrgLib = lib.LibraryID
					a.navigateTo(pageOrganize)
				},
			})
		})

		rows := make([]func(), 0, len(peers))
		for _, peerRec := range peers {
			pr := peerRec
			perm := mediagui.FindPermission(a.peerOverview.Permissions, pr.NodeID, lib.LibraryID)
			mode := mediagui.EffectiveSyncMode(perm)
			ps, hasState := mediagui.FindSyncState(states, pr.NodeID, lib.LibraryID)
			mobile := mediagui.IsMobilePeer(pr)
			rowKey := string(lib.LibraryID) + "-" + string(pr.NodeID)
			offers := remoteLibs[pr.NodeID]

			rows = append(rows, func() {
				if mobile {
					sub := mobPlatformLabel(pr.Platform) + " · " + L.SyncPhoneHint()
					insetRow(p,
						func() { iconTile(p, mobPlatformIcon(pr.Platform), 32, "") },
						pr.DisplayName,
						sub,
						func() {
							if pr.Online {
								statusPill(p, "ok", L.SyncStateStreamOnly())
							} else {
								statusPill(p, "muted", L.SyncStateOffline())
							}
						},
					)
					return
				}

				pairTransfers := findSyncTransfers(transfers, lib.LibraryID, pr.NodeID)
				hasRecvTransfer := false
				for _, tr := range pairTransfers {
					if tr.Direction == peersync.TransferDirectionReceive {
						hasRecvTransfer = true
						break
					}
				}
				stateTone, stateLabel := syncStateBadge(mode, ps, hasState, pr.Online)
				if len(pairTransfers) > 0 && ps.State != storage.SyncStatePausedWarning {
					_, pairPct, pairDet, _, _, _, _ := aggregateSyncTransfers(pairTransfers)
					stateTone = "sync"
					if pairDet {
						stateLabel = L.SyncStateSyncingPct(pairPct)
					} else {
						stateLabel = L.SyncStateSyncing()
					}
				}
				remoteLibID := perm.RemoteLibraryID
				if remoteLibID == "" {
					remoteLibID = ps.RemoteLibraryID
				}
				remoteLibName := ""
				for _, of := range offers {
					if of.LibraryID == remoteLibID {
						remoteLibName = of.Name
						break
					}
				}

				var parts []string
				parts = append(parts, mobPlatformLabel(pr.Platform))
				if mode == storage.SyncModeSync {
					if remoteLibName != "" {
						parts = append(parts, remoteLibName)
					}
					if len(pairTransfers) == 0 {
						switch {
						case hasState && ps.PendingFiles > 0:
							parts = append(parts, L.SyncFilesLeft(ps.PendingFiles))
							if ps.PendingBytes > 0 {
								parts = append(parts, fmtBytes(ps.PendingBytes))
							}
						case !pr.Online:
							parts = append(parts, L.SyncOfflineResumeHint())
						case hasState && !ps.LastSyncAt.IsZero():
							parts = append(parts, L.SyncUpToDateAgo(relativeTimeLabel(ps.LastSyncAt)))
						case hasState && ps.State == storage.SyncStateIdle:
							parts = append(parts, L.SyncUpToDate())
						}
					}
				} else {
					parts = append(parts, L.SyncDesktopStreamHint())
				}

				rowSt := a.getSyncState()
				rowSt.mu.Lock()
				pairSyncBusy := rowSt.syncNowBusy[rowKey] || rowSt.syncNowBusy[""]
				errClearing := rowSt.errClearBusy[rowKey]
				rowSt.mu.Unlock()

				ui.Row().Key("sync-row-"+rowKey).Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center), s.Wrap(true),
				).Children(func() {
					iconTile(p, mobPlatformIcon(pr.Platform), 32, "")
					ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(pr.DisplayName).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							statusPill(p, stateTone, stateLabel)
						})
						ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						if hasState && ps.State == storage.SyncStateError {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.PaddingTop(2)).Children(func() {
								if strings.TrimSpace(ps.LastError) != "" {
									ui.Text(strings.TrimSpace(ps.LastError)).Style(s.FontSize(fontSmall), s.TextColor(p.danger), s.Grow(1))
								}
								btn(p, btnOpts{
									key:      "sync-err-retry-" + rowKey,
									icon:     icRefresh,
									label:    L.ActionRetry(),
									variant:  btnDefault,
									small:    true,
									disabled: !pr.Online || hasLocalPause || errClearing,
									busy:     pairSyncBusy,
									onClick:  func() { a.runSyncNow(lib.LibraryID, pr.NodeID) },
								})
								clearErrLbl := L.SyncErrorClearBtn()
								if errClearing {
									clearErrLbl = L.ActionClearingBusy()
								}
								btn(p, btnOpts{
									key:      "sync-err-clear-" + rowKey,
									icon:     icClose,
									label:    clearErrLbl,
									variant:  btnGhost,
									small:    true,
									disabled: pairSyncBusy,
									busy:     errClearing,
									onClick:  func() { a.clearPeerLibraryError(lib.LibraryID, pr.NodeID) },
								})
							})
						}
						for _, transfer := range pairTransfers {
							tr := transfer
							pctVal, pctText := transferDeterminatePct(tr)
							ui.Column().Key("sync-prog-"+rowKey+"-"+tr.Direction).Style(s.Width(s.Fill), s.Gap(4), s.PaddingTop(4)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									if pctVal >= 0 {
										ui.Meter(pctVal, 0, 100, &ui.MeterLevels{NormalColor: p.accent}).Label(pr.DisplayName).Style(
											s.Grow(1), s.MinWidth(120), s.MaxWidth(260), s.Height(5), s.Radius(3), s.Background(taskColors(p).Track),
										)
										ui.Text(pctText).Style(s.FontSize(11), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.accentText), s.NoWrap(true))
									} else {
										ui.Spinner().Style(s.Width(13), s.Height(13), s.TextColor(p.accent))
									}
								})
								ui.Text(a.syncTransferStatusLine(tr, true)).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
							})
						}
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true), s.NoShrink(true)).Children(func() {
						if mode == storage.SyncModeSync && len(offers) > 0 {
							a.renderRemoteLibrarySelect(p, rowKey, lib.LibraryID, pr.NodeID, remoteLibID, perm.CanAV1, offers)
						}
						if hasRecvTransfer {
							btn(p, btnOpts{
								key:     "sync-pair-stop-" + rowKey,
								icon:    icClose,
								label:   L.SyncStopBtn(),
								variant: btnDefault,
								small:   true,
								onClick: func() { a.cancelPeerLibrarySync(lib.LibraryID, pr.NodeID) },
							})
						} else if mode == storage.SyncModeSync && (!hasState || !ps.InitialDedupDone || ps.State == storage.SyncStateAwaitingInitialPlan) && ps.State != storage.SyncStatePausedWarning {
							btn(p, btnOpts{
								key:     "sync-plan-" + rowKey,
								icon:    icLayers,
								label:   L.SyncInitReviewPlanBtn(),
								variant: btnDefault,
								small:   true,
								onClick: func() { a.openSyncInitModal(lib.LibraryID, pr.NodeID, remoteLibID) },
							})
						} else if mode == storage.SyncModeSync && ps.State != storage.SyncStatePausedWarning {
							pairSyncLbl := L.SyncNowBtn()
							if pairSyncBusy {
								pairSyncLbl = L.ActionSyncingBusy()
							}
							btn(p, btnOpts{
								key:      "sync-pair-now-" + rowKey,
								icon:     icRefresh,
								label:    pairSyncLbl,
								variant:  btnDefault,
								small:    true,
								disabled: !pr.Online || hasLocalPause,
								busy:     pairSyncBusy,
								onClick:  func() { a.runSyncNow(lib.LibraryID, pr.NodeID) },
							})
						}
						segControl(p, "sync-mode-"+rowKey, []segOpt{
							{
								key:    "sync-stream-" + rowKey,
								label:  L.SyncModeStream(),
								active: mode != storage.SyncModeSync,
								onClick: func() {
									if mode == storage.SyncModeSync {
										a.openDowngradeConfirmModal(lib.LibraryID, pr.NodeID)
									}
								},
							},
							{
								key:    "sync-on-" + rowKey,
								label:  L.SyncModeSync(),
								active: mode == storage.SyncModeSync,
								onClick: func() {
									if mode != storage.SyncModeSync {
										a.setPeerSyncMode(lib.LibraryID, pr.NodeID, storage.SyncModeSync, remoteLibID, true, true)
									} else if !hasState || !ps.InitialDedupDone || ps.State == storage.SyncStateAwaitingInitialPlan {
										a.openSyncInitModal(lib.LibraryID, pr.NodeID, remoteLibID)
									}
								},
							},
						})
					})
				})
			})
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
		insetList(p, true, rows...)
	})
}

// renderRemoteLibrarySelect renders a compact dropdown of remote peer library
// names (strictly omitting any root_path).
func (a *App) renderRemoteLibrarySelect(
	p *palette,
	rowKey string,
	libID identity.LibraryID,
	peerID identity.NodeID,
	currentRemoteID identity.LibraryID,
	canAV1 bool,
	offers []peersync.SyncLibraryOffer,
) {
	var ids []string
	names := map[string]string{}
	for _, of := range offers {
		if of.SyncMode != storage.SyncModeSync && of.LibraryID != currentRemoteID {
			continue
		}
		id := string(of.LibraryID)
		ids = append(ids, id)
		names[id] = of.Name
	}
	if len(ids) <= 1 {
		return
	}
	sig := ui.NewSignal(string(currentRemoteID))
	ui.SelectNamed(sig, ids, func(v string) string {
		if n, ok := names[v]; ok {
			return n
		}
		return L.ScopeSelectLibrary()
	}).Key("sync-rlib-" + rowKey).Style(s.MinWidth(140)).OnChange(func() {
		next := identity.LibraryID(sig.Peek())
		if next != "" && next != currentRemoteID {
			a.setPeerSyncMode(libID, peerID, storage.SyncModeSync, next, canAV1, false)
		}
	})
	_ = p
}

// syncInitModal renders the #22/#23 initial-sync strategy modal overlay,
// allowing the user to compare merge vs baseline_local vs baseline_remote,
// pick the alternate-encode policy in merge mode, inspect exact preview counts
// and byte sizes, and confirm Start sync.
func (a *App) syncInitModal(p *palette, st *syncViewState) {
	st.mu.Lock()
	libID := st.initLibID
	remoteLibID := st.initRemoteLibID
	var plan *peersync.InitialSyncPlan
	if st.initPlan != nil {
		cp := *st.initPlan
		plan = &cp
	}
	loading := st.initLoading
	starting := st.initStarting
	errMsg := st.initErr
	stale := st.initStale
	st.mu.Unlock()

	if libID == "" && a.syncSelectedLibID != "" {
		libID = identity.LibraryID(a.syncSelectedLibID)
	}
	peerID := identity.NodeID(a.syncInitPeerID)
	mode := a.syncInitMode
	if mode == "" {
		mode = initialModeMerge
	}
	encPolicy := a.syncInitEncodePolicy
	if encPolicy == "" {
		encPolicy = storage.EncodeDiffRetainLocal
	}

	localName := a.machineName()
	peerName := a.peerNameByID(peerID)
	libName := a.libraryNameByID(libID)
	if libName == "" {
		libName = L.NavLibrary()
	}

	dismiss := a.act(func() {
		if !starting {
			a.syncInitModalOpen = false
		}
	})
	ui.Overlay(func() {
		ui.Box().Key("sync-init-scrim").Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(24),
		).Children(func() {
			ui.Column().Key("sync-init-modal").Role(ui.RoleDialog).Label(L.SyncInitTitle()).Style(
				s.Width(s.Fill), s.MaxWidth(640), s.MaxHeight(s.Fill), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Header.
				ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
					iconTile(p, icLayers, 34, "accent")
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(L.SyncInitTitle()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(L.SyncInitSubtitle(peerName, libName)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					if !starting {
						a.iconBtn("sync-init-close", icClose, L.ActionCancel(), false, dismiss)
					}
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

				// Scrollable body.
				a.scrollViewScoped("sync-init-scroll", a.syncInitPeerID).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14)).Children(func() {
						// Three initial-sync strategy cards (#22).
						ui.Column().Key("sync-init-modes").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							modeOptionCard(p, "sync-init-mode-merge", mode == initialModeMerge, starting,
								L.SyncInitMergeTitle(), L.SyncInitMergeDesc(),
								func() { a.selectSyncInitMode(initialModeMerge, remoteLibID) },
							)
							modeOptionCard(p, "sync-init-mode-local", mode == initialModeBaselineLocal, starting,
								L.SyncInitBaselineLocalTitle(localName), L.SyncInitBaselineLocalDesc(localName, peerName),
								func() { a.selectSyncInitMode(initialModeBaselineLocal, remoteLibID) },
							)
							modeOptionCard(p, "sync-init-mode-remote", mode == initialModeBaselineRemote, starting,
								L.SyncInitBaselineRemoteTitle(peerName), L.SyncInitBaselineRemoteDesc(localName, peerName),
								func() { a.selectSyncInitMode(initialModeBaselineRemote, remoteLibID) },
							)
						})

						// #23 alternate-encode policy picker (merge mode only).
						if mode == initialModeMerge {
							ui.Column().Key("sync-init-encode").Style(
								s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
								s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
							).Children(func() {
								ui.Text(L.SyncEncodePolicyLabel()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
								policies := []struct {
									val   string
									label string
								}{
									{storage.EncodeDiffRetainLocal, L.SyncEncodeKeepEach()},
									{storage.EncodeDiffPreferAV1, L.SyncEncodePreferAV1()},
									{storage.EncodeDiffPreferLocal, L.SyncEncodePreferLocal()},
									{storage.EncodeDiffPreferRemote, L.SyncEncodePreferRemote()},
									{storage.EncodeDiffKeepBoth, L.SyncEncodeKeepBoth()},
								}
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
									for _, pol := range policies {
										pv := pol.val
										v := btnDefault
										if encPolicy == pv {
											v = btnPrimary
										}
										btn(p, btnOpts{
											key:      "sync-enc-" + pv,
											label:    pol.label,
											variant:  v,
											small:    true,
											disabled: starting,
											onClick:  func() { a.selectSyncInitEncodePolicy(pv, remoteLibID) },
										})
									}
								})
							})
						}

						// Preview panel.
						ui.Text(L.SyncInitPreviewTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted))
						if loading {
							ui.Row().Key("sync-init-loading").Style(
								s.Width(s.Fill), s.Padding(14), s.Radius(radiusCard),
								s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
								s.Align(s.Center), s.Gap(10),
							).Children(func() {
								ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(p.accent))
								ui.Text(L.SyncStatePreparing()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							})
						}
						if stale {
							ui.Row().Key("sync-init-stale").Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
								s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
								s.Align(s.Center), s.Gap(10),
							).Children(func() {
								ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(p.warn), s.NoShrink(true))
								ui.Text(L.SyncInitPlanStale()).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1))
								btn(p, btnOpts{
									key:      "sync-init-stale-refresh",
									icon:     icRefresh,
									label:    L.SyncInitRefreshPlanBtn(),
									variant:  btnDefault,
									small:    true,
									disabled: loading || starting,
									onClick:  func() { a.requestInitialSyncPlan() },
								})
							})
						} else if errMsg != "" {
							ui.Row().Key("sync-init-err").Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
								s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
								s.Align(s.Center), s.Gap(8),
							).Children(func() {
								ui.Text(errMsg).Style(s.FontSize(fontSmall), s.TextColor(p.danger), s.Grow(1))
							})
						}

						if plan != nil {
							previewRow := func(label, value string, tone s.Color) func() {
								return func() {
									ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Align(s.Center), s.Gap(10)).Children(func() {
										ui.Text(label).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
										ui.Text(value).Style(s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(tone), s.NoWrap(true))
									})
								}
							}
							insetList(p, false,
								previewRow(L.SyncInitIdentical(), L.SyncInitCountSize(plan.IdenticalCount, fmtBytes(0)), p.success),
								previewRow(L.SyncInitLocalRenames(), L.SyncInitCountOnly(plan.LocalRenameCount), p.muted),
								previewRow(L.SyncInitRemoteRenames(peerName), L.SyncInitCountOnly(plan.RemoteRenameCount), p.muted),
								previewRow(L.SyncInitSend(peerName), L.SyncInitCountSize(plan.SendCount, fmtBytes(plan.SendBytes)), p.accentText),
								previewRow(L.SyncInitRecv(peerName), L.SyncInitCountSize(plan.RecvCount, fmtBytes(plan.RecvBytes)), p.accentText),
								previewRow(L.SyncInitAltEncode(), L.SyncInitCountOnly(plan.AlternateEncodeCount), p.text),
								previewRow(L.SyncInitRecoveryLocal(), L.SyncInitCountSize(plan.RecoveryLocalCount, fmtBytes(plan.RecoveryLocalBytes)), p.warn),
								previewRow(L.SyncInitRecoveryRemote(peerName), L.SyncInitCountSize(plan.RecoveryRemoteCount, fmtBytes(plan.RecoveryRemoteBytes)), p.warn),
								previewRow(L.SyncInitConflicts(), L.SyncInitCountOnly(plan.ConflictCount), p.warn),
							)

							retDays := plan.RecoveryLocalRetentionDays
							if mode == initialModeBaselineLocal && plan.RecoveryRemoteCount > 0 {
								retDays = plan.RecoveryRemoteRetentionDays
							} else if retDays == 0 && plan.RecoveryRemoteRetentionDays > 0 && plan.RecoveryLocalCount == 0 {
								retDays = plan.RecoveryRemoteRetentionDays
							}
							note := L.SyncInitRecoveryNoteOff()
							if retDays > 0 {
								note = L.SyncInitRecoveryNote(retDays)
							}
							ui.Text(note).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						}
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:      "sync-init-cancel",
						label:    L.ActionCancel(),
						variant:  btnDefault,
						disabled: starting,
						onClick:  a.act(func() { a.syncInitModalOpen = false }),
					})
					btn(p, btnOpts{
						key:      "sync-init-refresh",
						icon:     icRefresh,
						label:    L.SyncInitRefreshPlanBtn(),
						variant:  btnDefault,
						disabled: loading || starting || libID == "" || peerID == "",
						onClick:  func() { a.requestInitialSyncPlan() },
					})
					canStart := plan != nil && plan.PlanID != "" && !loading && !starting && !stale
					planID := ""
					if plan != nil {
						planID = plan.PlanID
					}
					btn(p, btnOpts{
						key:      "sync-init-start",
						icon:     icCheck,
						label:    L.SyncInitStartBtn(),
						variant:  btnPrimary,
						disabled: !canStart,
						onClick:  func() { a.startInitialSync(libID, peerID, planID) },
					})
				})
			})
		})
	})
}

// renderSyncDeviceOptions renders the device-local sync settings section
// (delete recovery retention, pause while playing, transfer rate limit).
func (a *App) renderSyncDeviceOptions(p *palette, rateSig *ui.Signal[string]) {
	recDays := config.DefaultSyncDeleteRecoveryDays
	pausePlay := true
	var rateBps int64
	if a.node != nil {
		cfg := a.node.Config()
		recDays = cfg.EffectiveSyncDeleteRecoveryDays()
		pausePlay = cfg.EffectiveSyncPauseWhilePlaying()
		rateBps = cfg.EffectiveSyncRateLimitBps()
	}

	ui.Column().Key("sync-device-opts").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.SyncOptionsTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted))
			scopeTag(p, L.ScopeThisDevice())
		})
		insetList(p, false,
			func() {
				insetRow(p, nil, L.SyncRecoveryDays(), L.SyncRecoveryDaysDesc(), func() {
					dayOpts := []struct {
						days  int
						label string
					}{
						{0, L.SyncRecoveryOff()},
						{7, L.SyncRecovery7d()},
						{14, L.SyncRecovery14d()},
						{30, L.SyncRecovery30d()},
					}
					opts := make([]segOpt, 0, len(dayOpts))
					for _, d := range dayOpts {
						dv := d.days
						opts = append(opts, segOpt{
							key:    "sync-rec-days-" + strconv.Itoa(dv),
							label:  d.label,
							active: recDays == dv,
							onClick: func() {
								if recDays != dv {
									val := dv
									a.updateDeviceSyncSettings(core.DeviceSyncSettings{DeleteRecoveryDays: &val})
								}
							},
						})
					}
					segControl(p, "sync-rec-days-seg", opts)
				})
			},
			func() {
				insetRow(p, nil, L.SyncPauseWhilePlaying(), L.SyncPauseWhilePlayingDesc(), func() {
					toggleSwitch("sync-pause-play", pausePlay, false, func(next bool) {
						val := next
						a.updateDeviceSyncSettings(core.DeviceSyncSettings{PauseWhilePlaying: &val})
					}).Label(L.SyncPauseWhilePlaying())
				})
			},
			func() {
				insetRow(p, nil, L.SyncRateLimit(), L.SyncRateLimitDesc(a.machineName()), func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						v := btnDefault
						if rateBps <= 0 {
							v = btnPrimary
						}
						btn(p, btnOpts{
							key:     "sync-rate-unlimited",
							label:   L.SyncRateUnlimited(),
							variant: v,
							small:   true,
							onClick: func() {
								if rateSig != nil {
									rateSig.Set("")
								}
								var zero int64
								a.updateDeviceSyncSettings(core.DeviceSyncSettings{RateLimitBps: &zero})
							},
						})
						if rateSig != nil {
							optSt := a.getSyncState()
							optSt.mu.Lock()
							optBusy := optSt.optBusy
							optSt.mu.Unlock()
							ui.TextInput(rateSig).Placeholder("MB/s").Key("sync-rate-input").Style(s.Width(84))
							rateSaveLbl := L.ActionSave()
							if optBusy {
								rateSaveLbl = L.ActionSavingBusy()
							}
							btn(p, btnOpts{
								key:     "sync-rate-save",
								label:   rateSaveLbl,
								variant: btnDefault,
								small:   true,
								busy:    optBusy,
								onClick: func() {
									raw := strings.TrimSpace(rateSig.Peek())
									var bps int64
									if raw != "" {
										mb, err := strconv.ParseInt(raw, 10, 64)
										if err != nil || mb < 0 {
											a.setSyncNotice("warn", L.SyncRateInvalidNotice())
											a.changed()
											return
										}
										if mb > 0 {
											bps = mb << 20
										}
									}
									a.updateDeviceSyncSettings(core.DeviceSyncSettings{RateLimitBps: &bps})
								},
							})
						}
					})
				})
			},
		)
	})
}

// syncRecoveryReasonLabel maps a sync_recovery.reason token to a user-facing label.
func syncRecoveryReasonLabel(reason string) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "encode_diff_prune", "superseded_by_encode":
		return L.SyncReasonEncodeDiff()
	case peersync.RecoveryReasonDuplicateCleanup:
		return L.DupRecoveryReason()
	default:
		return humanizeToken(reason)
	}
}

// renderSyncRecoverySection displays files currently retained in the sync
// recovery area with Restore, manual Delete, Delete all, and Clean expired controls.
func (a *App) renderSyncRecoverySection(p *palette, selLibID identity.LibraryID, recoveries []storage.SyncRecoveryRecord) {
	a.renderSyncRecoverySectionWithReason(p, selLibID, "", recoveries)
}

func (a *App) renderSyncRecoverySectionWithReason(p *palette, selLibID identity.LibraryID, reasonFilter string, recoveries []storage.SyncRecoveryRecord) {
	now := time.Now().UTC()
	expiredCount := 0
	var active []storage.SyncRecoveryRecord
	for _, r := range recoveries {
		if selLibID != "" && r.LibraryID != selLibID {
			continue
		}
		if reasonFilter != "" && r.Reason != reasonFilter {
			continue
		}
		if r.State == "committed" && !r.ExpiresAt.IsZero() && !r.ExpiresAt.After(now) {
			expiredCount++
		}
		if r.State == "committed" || r.State == "needs_attention" {
			active = append(active, r)
		}
	}
	scopeKey := string(selLibID) + "\x00" + reasonFilter
	sst := a.getSyncState()
	sst.mu.Lock()
	confirmID := sst.confirmDelRecID
	confirmAllScope := sst.confirmDelAllScope
	recBusy := sst.recBusy
	sst.mu.Unlock()

	ui.Column().Key("sync-recovery-sec").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.SyncRecoveryTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1))
			btn(p, btnOpts{
				key:      "sync-rec-purge",
				icon:     icTrash,
				label:    L.SyncRecoveryClearExpired(),
				variant:  btnDefault,
				small:    true,
				disabled: expiredCount == 0 || recBusy,
				onClick:  func() { a.purgeExpiredSyncRecoveries() },
			})
			if len(active) > 0 {
				if confirmAllScope == scopeKey {
					btn(p, btnOpts{
						key:      "sync-rec-del-all-cancel",
						label:    L.ActionCancel(),
						variant:  btnGhost,
						small:    true,
						disabled: recBusy,
						onClick: func() {
							sst.mu.Lock()
							sst.confirmDelAllScope = ""
							sst.mu.Unlock()
							a.changed()
						},
					})
					btn(p, btnOpts{
						key:      "sync-rec-del-all-ok",
						icon:     icTrash,
						label:    L.RecoveryConfirmDeleteAll(strconv.Itoa(len(active))),
						variant:  btnDanger,
						small:    true,
						disabled: recBusy,
						onClick:  func() { a.deleteAllSyncRecoveries(selLibID, reasonFilter) },
					})
				} else {
					btn(p, btnOpts{
						key:      "sync-rec-del-all",
						icon:     icTrash,
						label:    L.RecoveryDeleteAll(),
						variant:  btnDefault,
						small:    true,
						disabled: recBusy,
						onClick: func() {
							sst.mu.Lock()
							sst.confirmDelAllScope = scopeKey
							sst.confirmDelRecID = ""
							sst.mu.Unlock()
							a.changed()
						},
					})
				}
			}
		})
		if len(active) == 0 {
			insetList(p, false, func() {
				insetRow(p, nil, L.SyncRecoveryEmpty(), "", nil)
			})
			return
		}
		rows := make([]func(), 0, len(active))
		for _, rec := range active {
			r := rec
			name := filepath.Base(r.OrigRelPath)
			if name == "." || name == "/" || name == "" {
				name = a.lookupTitle(r.MediaID)
			}
			var meta []string
			if lbl := syncRecoveryReasonLabel(r.Reason); lbl != "" {
				meta = append(meta, lbl)
			}
			if r.OrigBytes > 0 {
				meta = append(meta, fmtBytes(r.OrigBytes))
			}
			if !r.ExpiresAt.IsZero() {
				meta = append(meta, r.ExpiresAt.Format("2006-01-02"))
			}
			rows = append(rows, func() {
				insetRow(p,
					func() { iconTile(p, icClock, 30, "") },
					name,
					strings.Join(meta, " · "),
					func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							if confirmID == r.RecoveryID {
								btn(p, btnOpts{
									key:      "sync-rec-del-cancel-" + r.RecoveryID,
									label:    L.ActionCancel(),
									variant:  btnGhost,
									small:    true,
									disabled: recBusy,
									onClick: func() {
										sst.mu.Lock()
										sst.confirmDelRecID = ""
										sst.mu.Unlock()
										a.changed()
									},
								})
								btn(p, btnOpts{
									key:      "sync-rec-del-ok-" + r.RecoveryID,
									icon:     icTrash,
									label:    L.RecoveryConfirmDelete(),
									variant:  btnDanger,
									small:    true,
									disabled: recBusy,
									onClick:  func() { a.deleteSyncRecovery(r.RecoveryID) },
								})
								return
							}
							btn(p, btnOpts{
								key:      "sync-rec-rst-" + r.RecoveryID,
								icon:     icUndo,
								label:    L.SyncRecoveryRestore(),
								variant:  btnDefault,
								small:    true,
								disabled: recBusy,
								onClick:  func() { a.restoreSyncRecovery(r.RecoveryID) },
							})
							btn(p, btnOpts{
								key:      "sync-rec-del-" + r.RecoveryID,
								icon:     icTrash,
								label:    L.DupActionDelete(),
								variant:  btnGhost,
								small:    true,
								disabled: recBusy,
								onClick: func() {
									sst.mu.Lock()
									sst.confirmDelRecID = r.RecoveryID
									sst.confirmDelAllScope = ""
									sst.mu.Unlock()
									a.changed()
								},
							})
						})
					},
				)
			})
		}
		insetList(p, false, rows...)
	})
}

// renderSyncLocalSnapshotCard renders the offline single-library metadata
// snapshot export/import card matching design/Sync.html.
func (a *App) renderSyncLocalSnapshotCard(p *palette, selLibID, snapshotLibID identity.LibraryID) {
	targetID := snapshotLibID
	if targetID == "" {
		targetID = selLibID
	}
	if targetID == "" && len(a.libraries) > 0 {
		targetID = a.libraries[0].LibraryID
	}

	ui.Column().Key("sync-local-snapshot").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.SyncLocalSnapshotTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted))
			scopeTag(p, L.ScopeLibrary())
		})
		insetList(p, false,
			func() {
				insetRow(p, nil, L.ScopeLibrary(), L.SyncLocalSnapshotDesc(), func() {
					if len(a.libraries) == 0 {
						ui.Text(L.ScopeNoLibraries()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						return
					}
					a.renderLibraryPicker(p, "sync-snap-lib", targetID, func(id identity.LibraryID) {
						st := a.getSyncState()
						st.mu.Lock()
						st.snapshotLibID = id
						st.mu.Unlock()
						a.bkLibID = id
						a.changed()
					})
				})
			},
			func() {
				insetRow(p, nil, L.SyncLocalSnapshotPassword(), L.SyncLocalSnapshotPasswordDesc(), func() {
					ui.TextInput(a.bkPassphrase).Placeholder(L.SyncLocalSnapshotPasswordHint()).Password(true).Key("sync-snap-pass").Style(s.Width(220))
				})
			},
			func() {
				snapSt := a.getSyncState()
				snapSt.mu.Lock()
				sBusy := snapSt.snapBusy
				snapSt.mu.Unlock()
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:     "sync-snap-import",
						icon:    icUpload,
						label:   L.SyncLocalSnapshotImport(),
						variant: btnDefault,
						small:   true,
						busy:    sBusy,
						onClick: func() { a.importMetadataArchive() },
					})
					btn(p, btnOpts{
						key:      "sync-snap-export",
						icon:     icDownload,
						label:    L.SyncLocalSnapshotExport(),
						variant:  btnPrimary,
						small:    true,
						disabled: len(a.libraries) == 0 || targetID == "",
						busy:     sBusy,
						onClick:  func() { a.exportMetadataArchive(targetID) },
					})
				})
			},
		)
	})
}

// setPeerSyncMode updates a per-(library, peer) sharing/sync mode off the UI
// thread and optionally opens the #22 initial-sync modal when switching a
// desktop peer into Sync mode with awaiting_initial_plan.
func (a *App) setPeerSyncMode(
	libID identity.LibraryID,
	peerID identity.NodeID,
	mode string,
	remoteLibID identity.LibraryID,
	canAV1 bool,
	openPlanIfNeeded bool,
) {
	if a.node == nil || libID == "" || peerID == "" {
		return
	}
	if mode == storage.SyncModeSync && remoteLibID == "" {
		a.requestPeerLibrarySync(libID, peerID)
		return
	}
	a.async(func() {
		_, err := a.node.SetPeerLibrarySyncMode(a.ctx, libID, peerID, mode, remoteLibID, canAV1)
		if err != nil {
			a.later(func() {
				a.backupNotice = uiErr(err)
			})
			return
		}
		var shouldOpen bool
		if openPlanIfNeeded && mode == storage.SyncModeSync {
			if states, serr := a.node.ListSyncPeerLibraryStates(a.ctx, libID); serr == nil {
				for _, ps := range states {
					if ps.NodeID == peerID && ps.State == storage.SyncStateAwaitingInitialPlan {
						shouldOpen = true
						break
					}
				}
			}
			a.fetchRemotePeerLibraries(peerID)
		}
		a.later(func() {
			a.backupNotice = ""
			a.Refresh()
			if shouldOpen {
				a.openSyncInitModal(libID, peerID, remoteLibID)
			}
		})
	})
}

// requestPeerLibrarySync creates the explicit recipient-choice request used
// when no remote library has been bound yet.
func (a *App) requestPeerLibrarySync(libID identity.LibraryID, peerID identity.NodeID) {
	if a.node == nil || libID == "" || peerID == "" {
		return
	}
	peerName := a.peerNameByID(peerID)
	a.async(func() {
		req, err := a.node.RequestPeerLibrarySync(a.ctx, libID, peerID)
		a.later(func() {
			switch {
			case err != nil && req.RequestID == "":
				a.setSyncErrorNotice(uiErr(err))
			case err != nil:
				a.setSyncNotice("warn", L.SyncRequestQueuedOfflineNotice(peerName))
			default:
				a.setSyncNotice("ok", L.SyncRequestSentNotice(peerName))
			}
			a.Refresh()
		})
	})
}

// acceptSyncLibraryRequest applies the recipient's explicit local-library
// choice and refreshes both the request card and library permission matrix.
func (a *App) acceptSyncLibraryRequest(requestID string, localLibraryID identity.LibraryID, peerName string) {
	if a.node == nil || strings.TrimSpace(requestID) == "" || localLibraryID == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.reqBusy[requestID] {
		st.mu.Unlock()
		return
	}
	st.reqBusy[requestID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		_, err := a.node.AcceptSyncLibraryRequest(a.ctx, requestID, localLibraryID)
		a.later(func() {
			st.mu.Lock()
			delete(st.reqBusy, requestID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncRequestAcceptedNotice(peerName))
			}
			a.Refresh()
		})
	})
}

// declineSyncLibraryRequest rejects an incoming request and removes it from
// the active choice queue after the peer has been informed.
func (a *App) declineSyncLibraryRequest(requestID, peerName string) {
	if a.node == nil || strings.TrimSpace(requestID) == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.reqBusy[requestID] {
		st.mu.Unlock()
		return
	}
	st.reqBusy[requestID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		_, err := a.node.DeclineSyncLibraryRequest(a.ctx, requestID)
		a.later(func() {
			st.mu.Lock()
			delete(st.reqBusy, requestID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncRequestDeclinedNotice(peerName))
			}
			a.Refresh()
		})
	})
}

// retrySyncLibraryRequest re-sends a pending outgoing library sync request
// using the same idempotent request ID and multi-address failover.
func (a *App) retrySyncLibraryRequest(requestID, peerName string) {
	if a.node == nil || strings.TrimSpace(requestID) == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.reqBusy[requestID] {
		st.mu.Unlock()
		return
	}
	st.reqBusy[requestID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		req, err := a.node.RetrySyncLibraryRequest(a.ctx, requestID)
		a.later(func() {
			st.mu.Lock()
			delete(st.reqBusy, requestID)
			st.mu.Unlock()
			switch {
			case err != nil && req.RequestID == "":
				a.setSyncErrorNotice(uiErr(err))
			case err != nil:
				a.setSyncNotice("warn", L.SyncRequestQueuedOfflineNotice(peerName))
			default:
				a.setSyncNotice("ok", L.SyncRequestSentNotice(peerName))
			}
			a.Refresh()
		})
	})
}

// cancelSyncLibraryRequest withdraws a pending outgoing library sync request
// locally and notifies the recipient if reachable.
func (a *App) cancelSyncLibraryRequest(requestID string) {
	if a.node == nil || strings.TrimSpace(requestID) == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.reqBusy[requestID] {
		st.mu.Unlock()
		return
	}
	st.reqBusy[requestID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		_, err := a.node.CancelSyncLibraryRequest(a.ctx, requestID)
		a.later(func() {
			st.mu.Lock()
			delete(st.reqBusy, requestID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncRequestCancelledNotice())
			}
			a.Refresh()
		})
	})
}

// fetchRemotePeerLibraries queries ListRemotePeerLibraries off the UI thread
// for an online desktop peer and caches the offered library names (never paths).
func (a *App) fetchRemotePeerLibraries(peerID identity.NodeID) {
	if a.node == nil || peerID == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.remoteLoading[peerID] {
		st.mu.Unlock()
		return
	}
	st.remoteLoading[peerID] = true
	st.mu.Unlock()

	a.async(func() {
		resp, err := a.node.ListRemotePeerLibraries(a.ctx, peerID)
		st.mu.Lock()
		st.remoteLoading[peerID] = false
		if err == nil {
			st.remoteLibs[peerID] = append([]peersync.SyncLibraryOffer(nil), resp.Libraries...)
		}
		st.mu.Unlock()
		if err == nil {
			a.later(func() {})
		}
	})
}

// openSyncInitModal opens the #22/#23 initial-sync strategy modal for
// (libID, peerID) and triggers an asynchronous read-only PlanInitialSync.
func (a *App) openSyncInitModal(libID identity.LibraryID, peerID identity.NodeID, remoteLibID identity.LibraryID) {
	st := a.getSyncState()
	st.mu.Lock()
	st.initLibID = libID
	st.initRemoteLibID = remoteLibID
	st.initPlan = nil
	st.initErr = ""
	st.initStale = false
	st.initStarting = false
	st.mu.Unlock()

	a.syncSelectedLibID = string(libID)
	a.syncInitPeerID = string(peerID)
	if a.syncInitMode == "" {
		a.syncInitMode = initialModeMerge
	}
	if a.syncInitEncodePolicy == "" {
		a.syncInitEncodePolicy = storage.EncodeDiffRetainLocal
	}
	a.syncInitModalOpen = true
	a.changed()
	a.fetchRemotePeerLibraries(peerID)
	a.requestInitialSyncPlan()
}

// selectSyncInitMode switches the #22 initial-sync mode inside the open modal
// and recomputes the preview plan.
func (a *App) selectSyncInitMode(mode string, remoteLibID identity.LibraryID) {
	if a.syncInitMode == mode {
		return
	}
	a.syncInitMode = mode
	st := a.getSyncState()
	st.mu.Lock()
	st.initRemoteLibID = remoteLibID
	st.initStale = false
	st.mu.Unlock()
	a.changed()
	a.requestInitialSyncPlan()
}

// selectSyncInitEncodePolicy switches the #23 alternate-encode policy inside
// the open modal (merge mode) and recomputes the preview plan.
func (a *App) selectSyncInitEncodePolicy(policy string, remoteLibID identity.LibraryID) {
	if a.syncInitEncodePolicy == policy {
		return
	}
	a.syncInitEncodePolicy = policy
	st := a.getSyncState()
	st.mu.Lock()
	st.initRemoteLibID = remoteLibID
	st.initStale = false
	st.mu.Unlock()
	a.changed()
	a.requestInitialSyncPlan()
}

// requestInitialSyncPlan runs PlanInitialSync off the UI thread for the current
// modal selection and updates syncViewState with the preview counts or error.
func (a *App) requestInitialSyncPlan() {
	if a.node == nil {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	libID := st.initLibID
	remoteLibID := st.initRemoteLibID
	st.initLoading = true
	st.initErr = ""
	st.initStale = false
	st.mu.Unlock()

	if libID == "" && a.syncSelectedLibID != "" {
		libID = identity.LibraryID(a.syncSelectedLibID)
	}
	peerID := identity.NodeID(a.syncInitPeerID)
	mode := a.syncInitMode
	if mode == "" {
		mode = initialModeMerge
	}
	encPolicy := a.syncInitEncodePolicy
	if encPolicy == "" {
		encPolicy = storage.EncodeDiffRetainLocal
	}
	if libID == "" || peerID == "" {
		st.mu.Lock()
		st.initLoading = false
		st.mu.Unlock()
		return
	}
	a.changed()
	a.async(func() {
		plan, err := a.node.PlanInitialSync(a.ctx, libID, peerID, mode, encPolicy, remoteLibID)
		a.later(func() {
			st.mu.Lock()
			st.initLoading = false
			if err != nil {
				st.initPlan = nil
				if errors.Is(err, peersync.ErrPlanStale) || errors.Is(err, peersync.ErrPlanExpired) {
					st.initStale = true
					st.initErr = L.SyncInitPlanStale()
				} else {
					st.initErr = uiErr(err)
				}
			} else {
				cp := plan
				st.initPlan = &cp
				st.initErr = ""
				st.initStale = false
			}
			st.mu.Unlock()
		})
	})
}

// startInitialSync confirms and executes the previewed initial-sync plan.
// On ErrPlanStale or ErrPlanExpired, keeps the modal open with a refresh hint.
func (a *App) startInitialSync(libID identity.LibraryID, peerID identity.NodeID, planID string) {
	if a.node == nil || libID == "" || peerID == "" || planID == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	st.initStarting = true
	st.initErr = ""
	st.initStale = false
	st.mu.Unlock()
	a.changed()

	a.async(func() {
		err := a.node.StartInitialSync(a.ctx, libID, peerID, planID)
		a.later(func() {
			st.mu.Lock()
			st.initStarting = false
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.syncInitModalOpen = false
				} else if errors.Is(err, peersync.ErrPlanStale) || errors.Is(err, peersync.ErrPlanExpired) {
					st.initStale = true
					st.initErr = L.SyncInitPlanStale()
				} else if a.syncInitModalOpen {
					st.initErr = uiErr(err)
				} else {
					a.backupNotice = uiErr(err)
				}
			} else {
				st.initPlan = nil
				a.syncInitModalOpen = false
			}
			st.mu.Unlock()
			a.Refresh()
		})
	})
}

// runSyncNow triggers SyncPeerLibraryNow off the UI thread with busy state and
// explicit feedback even when both computers are already up to date.
func (a *App) runSyncNow(libID identity.LibraryID, peerID identity.NodeID) {
	if a.node == nil {
		return
	}
	busyKey := ""
	if libID != "" && peerID != "" {
		busyKey = string(libID) + "-" + string(peerID)
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.syncNowBusy[busyKey] {
		st.mu.Unlock()
		return
	}
	ctx, cancel, ok := a.node.BackgroundWorkContext(a.ctx)
	if !ok {
		cancel()
		st.mu.Unlock()
		return
	}
	st.syncNowBusy[busyKey] = true
	st.mu.Unlock()
	a.changed()
	a.runRead(func() {
		var err error
		if peerID == "" {
			sum, serr := a.node.SyncAllNow(ctx)
			err = serr
			if err == nil && sum.SyncErr != nil {
				err = sum.SyncErr
			}
			if err == nil && libID != "" {
				err = a.node.SyncPeerLibraryNow(ctx, libID, "")
			}
		} else {
			err = a.node.SyncPeerLibraryNow(ctx, libID, peerID)
		}
		a.later(func() {
			st.mu.Lock()
			delete(st.syncNowBusy, busyKey)
			st.mu.Unlock()
			defer cancel()
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				a.setSyncErrorNotice(uiErr(err))
			} else if len(a.syncTransfersSnapshot()) == 0 {
				a.setSyncNotice("ok", L.SyncUpToDateCheckedNotice())
			} else {
				a.clearSyncNotice()
			}
			a.Refresh()
		})
	})
}

// clearPeerLibraryError resets a stuck SyncStateError for (libID, peerID),
// reconciles resolved conflict records, and clears stale sync tasks.
func (a *App) clearPeerLibraryError(libID identity.LibraryID, peerID identity.NodeID) {
	if a.node == nil || libID == "" || peerID == "" {
		return
	}
	rowKey := string(libID) + "-" + string(peerID)
	peerName := a.peerNameByID(peerID)
	st := a.getSyncState()
	st.mu.Lock()
	if st.errClearBusy[rowKey] {
		st.mu.Unlock()
		return
	}
	st.errClearBusy[rowKey] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		err := a.node.ClearSyncPeerLibraryError(a.ctx, libID, peerID)
		a.later(func() {
			st.mu.Lock()
			delete(st.errClearBusy, rowKey)
			st.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncErrorClearedNotice(peerName))
			}
			a.Refresh()
		})
	})
}

// dismissOrphanedGuard deletes a local sync guard that no longer has any
// paired sync peers bound to it.
func (a *App) dismissOrphanedGuard(libID identity.LibraryID) {
	if a.node == nil || libID == "" {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.guardBusy[libID] {
		st.mu.Unlock()
		return
	}
	st.guardBusy[libID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		err := a.node.DismissOrphanedLibraryGuard(a.ctx, libID)
		a.later(func() {
			st.mu.Lock()
			delete(st.guardBusy, libID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncGuardDismissedNotice())
			}
			a.Refresh()
		})
	})
}

// cancelPeerLibrarySync cancels an in-flight receiving sync pass for
// (libID, peerID) while preserving staged .part files for later resume.
func (a *App) cancelPeerLibrarySync(libID identity.LibraryID, peerID identity.NodeID) {
	if a.node == nil || libID == "" || peerID == "" {
		return
	}
	a.async(func() {
		a.node.CancelPeerLibrarySync(libID, peerID)
		a.later(func() {
			a.Refresh()
		})
	})
}

// resumeLibrarySync calls ResumeLibrarySync with explicit manual options (#21).
func (a *App) resumeLibrarySync(libID identity.LibraryID, opts peersync.ResumeOptions) {
	if a.node == nil || libID == "" {
		return
	}
	libName := a.libraryNameByID(libID)
	if libName == "" {
		libName = L.NavLibrary()
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.guardBusy[libID] {
		st.mu.Unlock()
		return
	}
	st.guardBusy[libID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		err := a.node.ResumeLibrarySync(a.ctx, libID, opts)
		a.later(func() {
			st.mu.Lock()
			delete(st.guardBusy, libID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncResumedNotice(libName))
			}
			a.Refresh()
		})
	})
}

// resumeLibrarySyncWithFolder prompts the user to select a replacement folder
// and calls ResumeLibrarySync with NewRootPath set. Aborts cleanly on cancel.
func (a *App) resumeLibrarySyncWithFolder(libID identity.LibraryID) {
	if a.node == nil || libID == "" || a.window == nil {
		return
	}
	libName := a.libraryNameByID(libID)
	if libName == "" {
		libName = L.NavLibrary()
	}
	win := a.window
	a.async(func() {
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     L.ActionChooseFolder(),
			Directory: true,
		})
		if err != nil || len(roots) == 0 || strings.TrimSpace(roots[0]) == "" {
			return
		}
		err = a.node.ResumeLibrarySync(a.ctx, libID, peersync.ResumeOptions{NewRootPath: roots[0]})
		a.later(func() {
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncResumedNotice(libName))
			}
			a.Refresh()
		})
	})
}

// resolveRemovedLibrary resolves a library_removed guard (#21) either by
// unlinking snapshotted peers or by rebinding to a user-selected folder.
func (a *App) resolveRemovedLibrary(libID identity.LibraryID, name string, rebind bool) {
	if a.node == nil || libID == "" {
		return
	}
	libName := strings.TrimSpace(name)
	if libName == "" {
		libName = L.NavLibrary()
	}
	if !rebind {
		st := a.getSyncState()
		st.mu.Lock()
		if st.guardBusy[libID] {
			st.mu.Unlock()
			return
		}
		st.guardBusy[libID] = true
		st.mu.Unlock()
		a.changed()
		a.async(func() {
			err := a.node.ResolveRemovedLibrary(a.ctx, libID, peersync.ResolveRemovedOptions{Action: "unlink"})
			a.later(func() {
				st.mu.Lock()
				delete(st.guardBusy, libID)
				st.mu.Unlock()
				if err != nil {
					a.setSyncErrorNotice(uiErr(err))
				} else {
					a.setSyncNotice("ok", L.SyncGuardDismissedNotice())
				}
				a.Refresh()
			})
		})
		return
	}
	if a.window == nil {
		return
	}
	win := a.window
	a.async(func() {
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     L.SyncRebindResumeBtn(),
			Directory: true,
		})
		if err != nil || len(roots) == 0 || strings.TrimSpace(roots[0]) == "" {
			return
		}
		err = a.node.ResolveRemovedLibrary(a.ctx, libID, peersync.ResolveRemovedOptions{
			Action:   "rebind",
			RootPath: roots[0],
			Name:     name,
		})
		a.later(func() {
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncResumedNotice(libName))
			}
			a.Refresh()
		})
	})
}

// unlinkPeerLibrary unilaterally disconnects (libID, peerID) sync without
// deleting local video files.
func (a *App) unlinkPeerLibrary(libID identity.LibraryID, peerID identity.NodeID) {
	if a.node == nil || libID == "" || peerID == "" {
		return
	}
	libName := a.libraryNameByID(libID)
	if libName == "" {
		libName = L.NavLibrary()
	}
	peerName := a.peerNameByID(peerID)
	st := a.getSyncState()
	st.mu.Lock()
	if st.guardBusy[libID] {
		st.mu.Unlock()
		return
	}
	st.guardBusy[libID] = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		err := a.node.UnlinkPeerLibrary(a.ctx, libID, peerID)
		a.later(func() {
			st.mu.Lock()
			delete(st.guardBusy, libID)
			st.mu.Unlock()
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncUnlinkedNotice(libName, peerName))
			}
			a.Refresh()
		})
	})
}

// updateDeviceSyncSettings persists device-local sync options via core.Node.
func (a *App) updateDeviceSyncSettings(in core.DeviceSyncSettings) {
	if a.node == nil {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	st.optBusy = true
	st.mu.Unlock()
	a.changed()
	a.async(func() {
		cfg, err := a.node.UpdateDeviceSyncSettings(in)
		a.later(func() {
			st.mu.Lock()
			st.optBusy = false
			st.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
				return
			}
			st.mu.Lock()
			st.rateLastBps = cfg.EffectiveSyncRateLimitBps()
			if st.rateMBInput != nil {
				st.rateMBInput.Set(formatRateMBInput(st.rateLastBps))
			}
			st.mu.Unlock()
			a.setSyncNotice("ok", L.SyncOptionsSavedNotice())
			a.Refresh()
		})
	})
}

// restoreSyncRecovery restores a single file from the sync recovery area.
func (a *App) restoreSyncRecovery(recoveryID string) {
	if a.node == nil || recoveryID == "" {
		return
	}
	sst := a.getSyncState()
	sst.mu.Lock()
	sst.confirmDelRecID = ""
	sst.confirmDelAllScope = ""
	sst.mu.Unlock()
	a.async(func() {
		mf, err := a.node.RestoreSyncRecovery(a.ctx, recoveryID)
		a.later(func() {
			if err != nil {
				a.backupNotice = uiErr(err)
			} else {
				a.organizePlan = nil
				a.backupNotice = L.SyncRecoveryRestore() + ": " + filepath.Base(mf.RelPath)
			}
			a.Refresh()
			if a.page == pageDuplicates {
				mst := a.getManageState()
				mst.dupNotice = a.backupNotice
				if err != nil {
					mst.dupNoticeTone = "danger"
				} else {
					mst.dupNoticeTone = "ok"
				}
				if mst.dupLoaded {
					a.scanDuplicatesWithOpts(false)
				}
			}
		})
	})
}

// deleteSyncRecovery permanently deletes a single file from the sync recovery area.
func (a *App) deleteSyncRecovery(recoveryID string) {
	if a.node == nil || recoveryID == "" {
		return
	}
	sst := a.getSyncState()
	sst.mu.Lock()
	if sst.recBusy {
		sst.mu.Unlock()
		return
	}
	sst.recBusy = true
	sst.confirmDelRecID = ""
	sst.confirmDelAllScope = ""
	sst.mu.Unlock()
	a.changed()
	a.async(func() {
		freed, err := a.node.DeleteSyncRecovery(a.ctx, recoveryID)
		a.later(func() {
			sst.mu.Lock()
			sst.recBusy = false
			sst.mu.Unlock()
			tone := "ok"
			if err != nil {
				a.backupNotice = uiErr(err)
				tone = "danger"
			} else {
				a.backupNotice = L.RecoveryDeletedNotice(fmtBytes(freed))
			}
			if a.page == pageDuplicates {
				mst := a.getManageState()
				mst.dupNotice = a.backupNotice
				mst.dupNoticeTone = tone
			}
			a.Refresh()
		})
	})
}

// deleteAllSyncRecoveries permanently deletes all active sync recovery entries
// matching optional libID and reasonFilter.
func (a *App) deleteAllSyncRecoveries(libID identity.LibraryID, reasonFilter string) {
	if a.node == nil {
		return
	}
	sst := a.getSyncState()
	sst.mu.Lock()
	if sst.recBusy {
		sst.mu.Unlock()
		return
	}
	sst.recBusy = true
	sst.confirmDelRecID = ""
	sst.confirmDelAllScope = ""
	sst.mu.Unlock()
	a.changed()
	a.async(func() {
		deleted, skipped, freed, err := a.node.DeleteAllSyncRecoveries(a.ctx, libID, reasonFilter)
		a.later(func() {
			sst.mu.Lock()
			sst.recBusy = false
			sst.mu.Unlock()
			tone := "ok"
			if err != nil {
				a.backupNotice = uiErr(err)
				tone = "danger"
			} else if deleted > 0 {
				a.backupNotice = L.RecoveryDeletedAllNotice(strconv.Itoa(deleted), fmtBytes(freed))
				if skipped > 0 {
					a.backupNotice += " · " + L.RecoveryDeletedSkippedSuffix(strconv.Itoa(skipped))
					tone = "warn"
				}
			} else if skipped > 0 {
				a.backupNotice = L.RecoveryDeletedSkippedSuffix(strconv.Itoa(skipped))
				tone = "warn"
			}
			if a.page == pageDuplicates && (err != nil || deleted > 0 || skipped > 0) {
				mst := a.getManageState()
				mst.dupNotice = a.backupNotice
				mst.dupNoticeTone = tone
			}
			a.Refresh()
		})
	})
}

// purgeExpiredSyncRecoveries deletes expired committed sync recovery entries.
func (a *App) purgeExpiredSyncRecoveries() {
	if a.node == nil {
		return
	}
	sst := a.getSyncState()
	sst.mu.Lock()
	if sst.recBusy {
		sst.mu.Unlock()
		return
	}
	sst.recBusy = true
	sst.mu.Unlock()
	a.changed()
	a.async(func() {
		purged, _, err := a.node.PurgeExpiredSyncRecoveries(a.ctx)
		a.later(func() {
			sst.mu.Lock()
			sst.recBusy = false
			sst.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else if purged > 0 {
				a.setSyncNotice("ok", fmt.Sprintf("%s (%d)", L.SyncRecoveryClearExpired(), purged))
			} else {
				a.setSyncNotice("info", L.SyncRecoveryNoExpiredNotice())
			}
			a.Refresh()
			if a.page == pageDuplicates && (err != nil || purged > 0) {
				mst := a.getManageState()
				mst.dupNotice = a.backupNotice
				if err != nil {
					mst.dupNoticeTone = "danger"
				} else {
					mst.dupNoticeTone = "ok"
				}
			}
		})
	})
}

// exportMetadataArchive saves a single-library snapshot archive chosen via OS
// save dialog using the default filename momo-library-snapshot.tar.gz (or
// momo-library-snapshot.momo-enc when a password is provided).
func (a *App) exportMetadataArchive(libID identity.LibraryID) {
	if a.node == nil || libID == "" || a.window == nil {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.snapBusy {
		st.mu.Unlock()
		return
	}
	st.snapBusy = true
	st.mu.Unlock()
	a.changed()
	pass := strings.TrimSpace(a.bkPassphrase.Peek())
	defName := "momo-library-snapshot.tar.gz"
	if pass != "" {
		defName = "momo-library-snapshot.momo-enc"
	}
	win := a.window
	a.async(func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       L.SyncLocalSnapshotExport(),
			DefaultPath: defName,
		})
		if err != nil || strings.TrimSpace(dest) == "" {
			a.later(func() {
				st.mu.Lock()
				st.snapBusy = false
				st.mu.Unlock()
			})
			return
		}
		rep, err := a.node.ExportMetadataBundle(a.ctx, libID, dest, true, pass, false)
		a.later(func() {
			st.mu.Lock()
			st.snapBusy = false
			st.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else {
				a.setSyncNotice("ok", L.BackupExportedNotice(filepath.Base(rep.Path)))
			}
		})
	})
}

// importMetadataArchive opens a snapshot file and a target folder on this
// device, aborting cleanly if either dialog is cancelled.
func (a *App) importMetadataArchive() {
	if a.node == nil || a.window == nil {
		return
	}
	st := a.getSyncState()
	st.mu.Lock()
	if st.snapBusy {
		st.mu.Unlock()
		return
	}
	st.snapBusy = true
	st.mu.Unlock()
	a.changed()
	pass := strings.TrimSpace(a.bkPassphrase.Peek())
	win := a.window
	a.async(func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  L.SyncLocalSnapshotImport(),
		})
		if err != nil || len(files) == 0 || strings.TrimSpace(files[0]) == "" {
			a.later(func() {
				st.mu.Lock()
				st.snapBusy = false
				st.mu.Unlock()
			})
			return
		}
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.ImportLocalRoot(),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(roots) == 0 || strings.TrimSpace(roots[0]) == "" {
			a.later(func() {
				st.mu.Lock()
				st.snapBusy = false
				st.mu.Unlock()
			})
			return
		}
		rep, err := a.node.ImportMetadataBundle(a.ctx, files[0], roots[0], true, pass)
		a.later(func() {
			st.mu.Lock()
			st.snapBusy = false
			st.mu.Unlock()
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else {
				a.setSyncNotice("ok", L.BackupImportedNotice(strconv.Itoa(rep.WorksRestored), strconv.Itoa(rep.AssetsRestored)))
			}
			a.Refresh()
		})
	})
}
