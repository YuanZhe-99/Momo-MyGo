package gui

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// dataDomains describes independent reads. A notification alone never requests a page.
type dataDomains uint32

const (
	loadStatus dataDomains = 1 << iota
	loadLibraries
	loadPeers
	loadTasks
	loadCatalog
	loadContinue
	loadExplore
	loadFavorites
	loadHistory
	loadLists
	loadDetail
	loadSync
	loadBackup
	loadOptimizer
	loadReview
	loadFetch
	loadOrganize
	loadImport
	loadSnapshots
	loadChanges
	loadNetwork
	loadAll = loadChanges - 1
)

// requestNodeChange keeps a network-only notice out of SQLite and out of unrelated pages.
func (a *App) requestNodeChange(kind core.ChangeKind) {
	var d dataDomains
	if ms := a.mobile; ms != nil && !ms.background && !a.locked && a.canReadPage() {
		if kind&core.RecoveryChanged != 0 && ms.tab == mobTabLibrary {
			a.changed()
		}
		if kind&core.PeerCatalogChanged != 0 {
			a.clearMissingCovers()
			d |= a.visibleDomains() & (loadStatus | loadPeers | loadCatalog | loadDetail | loadSync)
			if ms.tab == mobTabNodes || ms.tab == mobTabLibrary {
				a.mobileRefreshPeerPerms()
			}
		}
	}
	if kind&core.DataChanged != 0 {
		// A paired favorite can change while the user is on a film or playing.
		// Unrelated task updates must not cause a new database read.
		if o := a.online; o != nil && !a.locked && o.loaded && !o.writing && !o.reading && a.onlineRoute() && a.node != nil && o.favoriteRevision != a.node.Store().OnlineFavoritesRevision() {
			a.changed()
		}
		a.syncFetchVerification()
		if st := a.getManageState(); st.srcFetchBusy && len(st.verifyPending) > 0 {
			d |= loadTasks
		}
		d |= loadChanges
	}
	if kind&core.NetworkChanged != 0 && (a.page == pageNodes || a.pairOpen || a.mobile != nil && (a.mobile.tab == mobTabNodes || a.mobile.pairOpen)) {
		d |= loadNetwork
	}
	if d != 0 {
		a.requestDomains(d)
	}
}

// visibleDomains maps the current desktop route or mobile pane to its data dependencies.
func (a *App) visibleDomains() dataDomains {
	d := loadStatus | loadLibraries | loadTasks | loadPeers
	if a.settingsOpen {
		d |= loadSnapshots | loadFetch | loadSync
	}
	if ms := a.mobile; ms != nil {
		if ms.detailOpen {
			return d | loadDetail | loadLists
		}
		switch ms.tab {
		case mobTabLibrary:
			d |= loadCatalog | loadFavorites
		case mobTabFavorites:
			if a.onlineFavoriteSelected() {
				return d
			}
			switch ms.favSubTab {
			case mobFavSubLists:
				d |= loadLists
			case mobFavSubHistory:
				d |= loadHistory
			default:
				d |= loadFavorites
			}
		case mobTabNodes:
			d |= loadSync
		case mobTabSources:
			d |= loadFetch
		}
		return d
	}
	switch a.page {
	case pageHome:
		d |= loadCatalog | loadContinue | loadFavorites | loadSync
	case pageLibrary:
		d |= loadCatalog
	case pageExplore:
		d |= loadExplore
	case pageFavorites:
		d |= loadFavorites | loadLists
	case pageHistory:
		d |= loadHistory | loadContinue
	case pageWorkDetail:
		d |= loadDetail | loadLists | loadFetch
	case pageBackup:
		d |= loadBackup | loadSync | loadSnapshots
	case pageNodes:
		d |= loadSync
	case pageSources:
		d |= loadFetch
	case pageReview:
		d |= loadReview | loadFetch
	case pageImport:
		d |= loadImport
	case pageOrganize:
		d |= loadOrganize | loadReview | loadFetch
	case pageOptimizer:
		d |= loadOptimizer
	}
	return d
}

// runRefresh snapshots inputs on the main thread, then publishes local reads
// before potentially slow, cancellable remote library and detail resolution.
func (a *App) runRefresh() {
	a.refreshMu.Lock()
	d := a.refreshDomains
	a.refreshDomains = 0
	a.refreshMu.Unlock()
	if !a.canReadPage() {
		a.finishRefresh(false)
		return
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		a.finishRefresh(false)
		return
	}
	a.refreshCancel = cancel
	a.refreshActive = d
	a.refreshSeq++
	seq := a.refreshSeq
	visible := a.visibleDomains()
	pst := a.getPagesState()
	query := core.LibraryQuery{
		Scope: a.libraryScope, NodeID: a.libraryNodeID, LibraryID: a.libraryFilterID,
		Query: strings.TrimSpace(a.searchInput.Peek()), Filter: a.activeFilter,
		AV1Only: a.libraryAV1Only, PlayableOnly: a.libraryPlayableOnly, MissingOnly: a.libraryMissingOnly,
		Sort: a.prefs.Library.Sort, Descending: !a.prefs.Library.Ascending, Seed: a.librarySeed,
		Page: max(1, a.libraryPageNum), PageSize: 24,
	}
	query.Filter.TagIDs = append([]string(nil), a.activeFilter.TagIDs...)
	kind, search := a.exploreKind, strings.TrimSpace(a.exploreSearch.Peek())
	if kind == "" {
		kind = storage.EntityPerformer
	}
	mid, policy, opt := a.selectedWork, a.prefs.effectiveSourcePolicy(), a.selectedOptLib
	favTab, histFilter := a.favTab, a.histFilter
	fq, hq := a.buildFavoritesQuery(pst), a.buildHistoryQuery(pst)
	mobile := a.mobile != nil
	var mobileList string
	if mobile && a.mobile.tab == mobTabFavorites && a.mobile.favSubTab == mobFavSubLists && !a.mobile.detailOpen {
		mobileList = a.mobile.selectedLst
	}
	caps := resolver.DefaultClientCaps()
	if mobile && d&loadDetail != 0 {
		caps = a.mobile.clientCaps()
		policy = "best"
	}
	peers, libs := a.peerOverview, a.libraries
	prevStatus := a.status
	taskPage := a.scanning || a.page == pageTasks
	networkPage := a.page == pageNodes || a.pairOpen || mobile && (a.mobile.tab == mobTabNodes || a.mobile.pairOpen)
	fullPeers := networkPage || a.page == pageBackup || a.settingsOpen || !a.liveDesktop && a.window == nil
	post := func(fn func()) {
		if a.later != nil {
			a.laterQuiet(fn)
		} else {
			fn()
		}
	}
	a.runRead(func() {
		var edits []func()
		add := func(fn func()) { edits = append(edits, fn) }
		flush := func(done bool) {
			batch := edits
			edits = nil
			if len(batch) == 0 && !done {
				return
			}
			post(func() {
				valid := ctx.Err() == nil && seq == a.refreshSeq && a.canReadPage()
				if done {
					defer a.finishRefresh(valid)
					defer cancel()
					a.refreshCancel = nil
				}
				if !valid || len(batch) == 0 {
					return
				}
				for _, apply := range batch {
					apply()
				}
				a.changed()
				a.tray.refresh()
			})
		}
		defer flush(true)
		if ctx.Err() != nil {
			return
		}
		if d&loadChanges != 0 && d&loadPeers == 0 {
			d |= a.changedDomains(ctx, visible, peers, prevStatus)
			if taskPage {
				d |= loadTasks
			}
		}
		if d&(loadNetwork|loadChanges) != 0 && networkPage && d&loadPeers == 0 && ctx.Err() == nil {
			if status := a.node.NetworkStatus(); !reflect.DeepEqual(status, peers.Network) {
				ov := networkDisplay(peers, status, prevStatus.NodeID)
				add(func() { a.peerOverview = ov; a.networkStatus = ov.Network })
			}
		}
		if d&loadAll == 0 {
			return
		}
		if d&loadPeers != 0 {
			ov, err := a.readPeers(ctx, fullPeers)
			if err == nil {
				peers = ov
			}
			add(func() { a.applyPeerOverview(ov, err) })
		}
		if d&loadStatus != 0 {
			if st, err := a.node.Status(ctx); err == nil {
				add(func() { a.status = st })
			}
		}
		if d&loadLibraries != 0 {
			if fresh, err := a.node.ListLibraries(ctx); err == nil {
				libs = fresh
				add(func() { a.applyLibraries(fresh) })
			} else {
				d &^= loadOptimizer | loadSync
			}
		}
		if d&loadTasks != 0 {
			if v, err := a.node.ListTasks(ctx, 50); err == nil {
				add(func() {
					a.tasks = v
					if a.getManageState().srcFetchBusy {
						a.syncFetchVerification()
					}
				})
			}
		}
		if d&loadSync != 0 && ctx.Err() == nil {
			a.readSync(ctx, libs, add)
		}
		if ctx.Err() != nil {
			return
		}
		if d&loadExplore != 0 {
			if v, total, err := a.node.ListEntities(ctx, kind, search, 48, 0); err == nil {
				add(func() { a.exploreItems, a.exploreTotal = v, total })
			}
		}
		a.readAutomation(ctx, d, add)
		a.readBackups(ctx, d, add)
		if ctx.Err() != nil {
			return
		}
		ids := map[identity.MediaID]bool{}
		a.readOptimizer(ctx, d, libs, opt, ids, add)
		a.readUserLists(ctx, d, ids, add)
		var membership map[string]bool
		if d&loadLists != 0 {
			membership = a.readLists(ctx, mid, d&loadDetail != 0, !mobile && favTab == 2, ids, add)
			if mobileList != "" {
				if members, err := a.node.Store().ListCustomListMediaIDs(ctx, mobileList); err == nil {
					for _, id := range members {
						ids[id] = true
					}
					add(func() { a.mobile.listMembers[mobileList] = members })
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		if d&(loadCatalog|loadDetail|loadFavorites|loadHistory) != 0 || len(ids) > 0 {
			flush(false)
		}
		var preview func(core.CatalogSummaryPage)
		if mobile {
			preview = func(page core.CatalogSummaryPage) {
				add(func() { a.catalogPage = page })
				flush(false)
			}
		}
		a.readCatalog(ctx, d, query, add, preview)
		if mobile && d&loadCatalog != 0 {
			flush(false)
		}
		if ctx.Err() != nil {
			return
		}
		if d&loadFavorites != 0 && !mobile && favTab != 2 {
			requestedPage := fq.Page
			v, err := a.node.QueryFavoritesPage(ctx, fq)
			if err == nil && fq.Page > 1 && len(v.Items) == 0 {
				fq.Page = max(1, (v.Total+fq.PageSize-1)/fq.PageSize)
				v, err = a.node.QueryFavoritesPage(ctx, fq)
			}
			if err == nil {
				add(func() {
					if v.Page < requestedPage && a.page == pageFavorites {
						a.lastRow(len(v.Items))
					}
					pst.favFilter.pageNum = v.Page
					pst.favPage = v
					pst.favPageLoaded = true
					pst.favPageTab = favTab
					pst.favRefreshedBase = a.favorites
				})
			}
		}
		if d&loadHistory != 0 && !mobile {
			requestedPage := hq.Page
			v, err := a.node.QueryHistoryPage(ctx, hq)
			if err == nil && hq.Page > 1 && len(v.Items) == 0 {
				hq.Page = max(1, (v.Total+hq.PageSize-1)/hq.PageSize)
				v, err = a.node.QueryHistoryPage(ctx, hq)
			}
			if err == nil {
				add(func() {
					if v.Page < requestedPage && a.page == pageHistory {
						a.lastRow(len(v.Items))
					}
					pst.histFilterState.pageNum = v.Page
					pst.histPage = v
					pst.histPageLoaded = true
					pst.histPageStatus = histFilter
					pst.histRefreshedBase = a.history
				})
			}
		}
		if len(ids) > 0 && ctx.Err() == nil {
			list := make([]identity.MediaID, 0, len(ids))
			for id := range ids {
				list = append(list, id)
			}
			labels := a.node.ResolveWorkLabels(ctx, list)
			add(func() {
				for k, v := range labels {
					a.workLabels[k] = v
				}
			})
		}
		a.readDetail(ctx, d, mid, policy, peers, membership, caps, add)

	})
}

// readPeers avoids endpoint enumeration and per-library grant queries when
// the visible pane only needs the paired computer list. Never transfer grants
// across a change of session, even when the application ID was reused.
func (a *App) readPeers(ctx context.Context, full bool) (core.PeerOverview, error) {
	if full {
		return a.node.ListPeers(ctx)
	}
	paired, err := a.node.Store().ListPairedPeers(ctx)
	if err != nil {
		return core.PeerOverview{}, err
	}
	cfg := a.node.Config()
	ov := core.PeerOverview{Paired: paired, PeerListenAddr: a.node.PeerListenAddr(), MyGoNodeID: cfg.MyGoNodeID, MyGoNodeIDFormatted: identity.FormatMyGoNodeID(cfg.MyGoNodeID), PeerAdvertiseAddrs: slices.Clone(cfg.PeerAdvertiseAddrs)}
	ov.RemoteAccessEnabled = ov.PeerListenAddr != ""
	return ov, nil
}

// readSync keeps file-system guards and sync state out of unrelated notifications.
func (a *App) readSync(ctx context.Context, libs []storage.Library, add func(func())) {
	if v, err := a.node.ListSyncLibraryRequests(ctx, ""); err == nil {
		add(func() { a.applySyncRequests(v) })
	}
	guards, err := a.node.ListSyncLibraryGuards(ctx, true)
	if err != nil {
		return
	}
	states, err := a.node.ListSyncPeerLibraryStates(ctx, "")
	if err != nil {
		return
	}
	recs, err := a.node.ListSyncRecoveries(ctx, "", "active", 500)
	if err != nil {
		return
	}
	readable := mediagui.ReadableRoots(libs, guards)
	add(func() { a.applySyncSnapshot(guards, states, recs, readable) })
}

// readLists loads members only for the expanded lists page. Detail membership
// uses a single lookup except for ambiguous duplicate list names.
func (a *App) readLists(ctx context.Context, mid identity.MediaID, detail, expanded bool, ids map[identity.MediaID]bool, add func(func())) map[string]bool {
	lists, err := a.node.Store().ListCustomLists(ctx)
	if err != nil {
		return nil
	}
	add(func() {
		a.customLists = lists
		st := a.getPagesState()
		for _, l := range lists {
			if l.ListID == st.favListFilterID {
				return
			}
		}
		st.favListFilterID = ""
	})
	if !expanded && !detail {
		return nil
	}
	names := map[string]bool{}
	counts := map[string]int{}
	if detail && mid != "" {
		matched, err := a.node.Store().GetWorkCustomListNames(ctx, mid)
		if err != nil {
			return nil
		}
		for _, name := range matched {
			names[name] = true
		}
		for _, l := range lists {
			counts[l.Name]++
		}
	}
	members := map[string][]identity.MediaID{}
	selected := map[string]bool{}
	for _, l := range lists {
		if !expanded && (!names[l.Name] || counts[l.Name] == 1) {
			if names[l.Name] {
				selected[l.ListID] = true
			}
			continue
		}
		mids, err := a.node.Store().ListCustomListMediaIDs(ctx, l.ListID)
		if err != nil {
			return nil
		}
		members[l.ListID] = mids
		for _, id := range mids {
			if expanded {
				ids[id] = true
			}
			if id == mid {
				selected[l.ListID] = true
			}
		}
	}
	if expanded {
		add(func() { a.favListMembers = members })
	}
	return selected
}

// changedDomains checks cursor changes without scanning the media catalog.
func (a *App) changedDomains(ctx context.Context, visible dataDomains, prev core.PeerOverview, st core.NodeStatus) dataDomains {
	var d dataDomains
	if stats, err := a.node.Store().PeerStats(ctx); err == nil && (stats.TotalPeers != st.TotalPeers || stats.OnlinePeers != st.OnlinePeers) {
		d |= loadStatus | loadPeers
		if stats.TotalPeers != st.TotalPeers {
			d |= loadCatalog
		}
	}
	if visible&loadCatalog == 0 {
		return d & visible
	}
	for _, p := range prev.Paired {
		if ctx.Err() != nil {
			break
		}
		if seq, err := a.node.Store().PeerCursor(ctx, p.NodeID); err == nil && seq != p.LastSeq {
			d |= loadPeers | loadStatus | loadCatalog
			break
		}
	}
	return d & visible
}

// networkDisplay derives both overlay views from one passive manager snapshot.
// LAN observations come from the last authoritative overview, never from a probe.
func networkDisplay(prev core.PeerOverview, status peer.NetworkStatus, local identity.NodeID) core.PeerOverview {
	var lan []peer.DiscoveredPeer
	for _, p := range prev.Discovered {
		if p.Source == peer.DiscoverySourceLAN {
			lan = append(lan, p)
		}
	}
	groups := [][]peer.DiscoveredPeer{lan}
	for _, key := range slices.Sorted(maps.Keys(status.DiscoveredByNetwork)) {
		groups = append(groups, status.DiscoveredByNetwork[key])
	}
	prev.Discovered = peer.MergeDiscoveredPeers(local, status.MyGoNodeID, groups...)
	prev.Network = status
	prev.MyGoNodeID = status.MyGoNodeID
	prev.MyGoNodeIDFormatted = status.MyGoNodeIDFormatted
	return prev
}

// readAutomation loads only the selected management panels.
func (a *App) readAutomation(ctx context.Context, d dataDomains, add func(func())) {
	if d&loadReview != 0 {
		if v, err := a.node.ListReviewItems(ctx, "pending", 200); err == nil {
			add(func() { a.applyReview(v) })
		}
	}
	if d&loadOrganize != 0 {
		if v, err := a.node.ListOrganizeBatches(ctx, "", 20); err == nil {
			add(func() { a.organizeBatches = v })
		}
	}
	if d&loadImport != 0 {
		if v, err := a.node.ListImportBatches(ctx, 20); err == nil {
			add(func() { a.importBatches = v })
		}
	}
	if d&loadFetch != 0 {
		if v, err := a.node.ListFetchProviders(ctx); err == nil {
			add(func() { a.fetchProviders = v })
		}
		if v, err := a.node.ListFetchFieldPriorities(ctx); err == nil {
			add(func() { a.applyPriorities(v) })
		}
	}

}

// readBackups keeps recovery files and backup records out of normal navigation.
func (a *App) readBackups(ctx context.Context, d dataDomains, add func(func())) {
	if d&loadBackup != 0 {
		if v, err := a.node.ListBackupRules(ctx); err == nil {
			add(func() { a.backupRules = v })
		}
		if v, err := a.node.ListVerifiedBackupCopies(ctx, ""); err == nil {
			add(func() { a.backupCopies = v })
		}
		if v, err := a.node.LatestRestoreDrill(ctx); err == nil {
			add(func() { a.latestDrill = v })
		}
		if v, err := a.node.ListBackupMetadataSnapshots(ctx); err == nil {
			add(func() { a.metaSnapshots = v })
		}
	}
	if d&loadSnapshots != 0 && ctx.Err() == nil {
		if v, err := a.node.ListLocalDBSnapshots(); err == nil {
			add(func() { a.localSnapshots = v })
		}
	}

}

// readOptimizer collects labels for the current optimizer policy and job list.
func (a *App) readOptimizer(ctx context.Context, d dataDomains, libs []storage.Library, opt identity.LibraryID, ids map[identity.MediaID]bool, add func(func())) {
	if d&loadOptimizer != 0 {
		if v, err := a.node.ListOptimizerJobs(ctx, 20); err == nil {
			for _, j := range v {
				ids[j.MediaID] = true
			}
			add(func() { a.optJobs = v })
		}
		if v, err := a.node.ListOptimizerRecoveries(ctx); err == nil {
			for _, r := range v {
				ids[r.MediaID] = true
			}
			add(func() { a.optRecoveries = v })
		}
		if len(libs) > 0 {
			chosen := libs[0].LibraryID
			for _, l := range libs {
				if l.LibraryID == opt {
					chosen = opt
					break
				}
			}
			if v, err := a.node.GetOptimizerPolicy(ctx, chosen); err == nil {
				add(func() {
					if a.selectedOptLib == chosen {
						a.optPolicy = v
					}
				})
			}
		}
	}

}

// readUserLists loads bounded history and favorites for visible panes.
func (a *App) readUserLists(ctx context.Context, d dataDomains, ids map[identity.MediaID]bool, add func(func())) {
	if d&loadContinue != 0 {
		if v, err := a.node.Store().ListContinueWatching(ctx, 8); err == nil {
			for _, r := range v {
				ids[r.MediaID] = true
			}
			add(func() { a.continueW = v })
		}
	}
	if d&loadFavorites != 0 {
		if v, _, err := a.node.Store().ListFavorites(ctx, 48, 0); err == nil {
			for _, r := range v {
				ids[r.MediaID] = true
			}
			add(func() { a.favorites = v })
		}
	}
	if d&loadHistory != 0 {
		if v, err := a.node.Store().ListWatchHistory(ctx, 50, 0); err == nil {
			for _, r := range v {
				ids[r.MediaID] = true
			}
			add(func() { a.history = v })
		}
	}

}

// readCatalog corrects an empty last page without reloading unrelated domains.
func (a *App) readCatalog(ctx context.Context, d dataDomains, query core.LibraryQuery, add func(func()), preview func(core.CatalogSummaryPage)) {
	if d&loadCatalog != 0 {
		requestedPage := query.Page
		cat, err := a.node.QueryLibraryPreview(ctx, query, preview)
		if err == nil && cat.Page > 1 && len(cat.Items) == 0 {
			query.Page = max(1, (cat.Total+query.PageSize-1)/query.PageSize)
			cat, err = a.node.QueryLibrary(ctx, query)
		}
		if err == nil {
			add(func() {
				if cat.Page < requestedPage && (a.mobile == nil && a.page == pageLibrary || a.mobile != nil && a.mobile.tab == mobTabLibrary) {
					a.lastRow(len(cat.Items))
				}
				a.catalogPage = cat
				a.libraryPageNum = cat.Page
			})
		}
		if v, err := a.node.OfflineFilesSummary(ctx); err == nil {
			add(func() {
				a.offlineSummary = v
				if v.MissingFileCount == 0 {
					a.libraryPruneConfirm = false
				}
			})
		}
	}

}

// readDetail resolves only the selected work using the actual device capabilities.
func (a *App) readDetail(ctx context.Context, d dataDomains, mid identity.MediaID, policy string, peers core.PeerOverview, membership map[string]bool, caps resolver.ClientCaps, add func(func())) {
	if d&loadDetail != 0 && mid != "" && ctx.Err() == nil {
		detail, err := a.node.GetWorkDetail(ctx, mid)
		if err != nil {
			return
		}
		sources, err := a.node.ResolvePlaybackSourcesWithCaps(ctx, mid, "", policy, caps)
		if err != nil {
			return
		}
		var offline []storage.PairedPeer
		online := map[identity.NodeID]bool{}
		for _, c := range sources {
			online[c.NodeID] = true
		}
		if nodes, err := a.node.Store().ListPeerNodesForMedia(ctx, mid); err == nil {
			for _, id := range nodes {
				if online[id] {
					continue
				}
				for _, p := range peers.Paired {
					if p.NodeID == id && !p.Online {
						offline = append(offline, p)
						break
					}
				}
			}
		}
		add(func() {
			if a.visibleDomains()&loadDetail != 0 {
				a.applyDetail(mid, &detail, sources, offline, membership)
			}
		})
	}
}
