package gui

import (
	"maps"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// navigation belongs to the main window. A detached player never owns its path.
type navigation struct {
	path            []visit
	rows            *routeRows
	anchor          rowAnchor
	paletteKey      string
	resourceCovered bool
	playerPaused    bool
	playControl     string
	mobilePath      []int
}

// visit keeps only the route's identifiers and controls that a child can overwrite.
// Favorites, history, review and download controls already have dedicated owners.
type visit struct {
	page                               page
	work                               identity.MediaID
	edition                            identity.EditionID
	anchor                             rowAnchor
	settings, palette, resourceCovered bool
	query, paletteKey                  string
	library                            *libraryVisit
	scrollKey, scrollScope             string
	x, y                               float32
	playControl                        string
}

// libraryVisit preserves the parent query when following a cast or tag link.
type libraryVisit struct {
	scope, query, label, studio, performer, series string
	tags                                           map[string]string
	node                                           identity.NodeID
	library                                        identity.LibraryID
	filter                                         storage.WorkFilter
	av1, playable, missing, grid                   bool
	seed                                           uint64
	view                                           libraryPrefs
	page                                           int
}

// pushRoute records the actual caller before any selection or filter changes.
func (a *App) pushRoute() {
	n := &a.nav
	v := visit{page: a.page, work: a.selectedWork, edition: a.selectedEd, anchor: n.anchor, palette: a.paletteOpen, resourceCovered: n.resourceCovered}
	if v.palette {
		v.query, v.paletteKey = a.paletteQuery.Peek(), n.paletteKey
	}
	if a.resourceActive() {
		n.resourceCovered = true
	}
	switch a.page {
	case pageLibrary, pageHome:
		st := a.getPagesState()
		v.library = &libraryVisit{
			scope: a.libraryScope, query: a.searchInput.Peek(), label: a.activeFilterLabel,
			studio: st.studioLabel, performer: st.perfLabel, series: st.seriesLabel, tags: maps.Clone(st.tagLabels),
			node: a.libraryNodeID, library: a.libraryFilterID, filter: a.activeFilter,
			av1: a.libraryAV1Only, playable: a.libraryPlayableOnly, missing: a.libraryMissingOnly,
			grid: a.libraryGrid, seed: a.librarySeed, page: a.libraryPageNum, view: a.prefs.Library,
		}
		v.library.filter.TagIDs = slices.Clone(a.activeFilter.TagIDs)
		v.scrollKey = "lib-scroll"
		if a.page == pageHome {
			v.scrollKey = "home-scroll"
		}
	case pageWorkDetail:
		v.scrollKey = "work-detail-scroll"
		v.playControl = n.playControl
		n.playControl = ""
	}
	if v.scrollKey != "" {
		v.scrollScope = a.getManageState().scrollScope[v.scrollKey]
		ss := a.scrollState(v.scrollKey)
		var moving bool
		if v.x, v.y, moving = ss.Target(); !moving {
			v.x, v.y = ss.X(), ss.Y()
		}
	}
	n.path = append(n.path, v)
	n.anchor, n.rows = rowAnchor{}, nil
}

// followPage opens a secondary destination, keeping the entry point for Back.
func (a *App) followPage(target page) {
	if a.page != target {
		a.pushRoute()
	}
	a.showPage(target)
}

// popRoute restores the caller before requesting its fresh, cancellable data.
func (a *App) popRoute() {
	n := &a.nav
	if len(n.path) == 0 {
		a.navigateTo(pageLibrary)
		return
	}
	i := len(n.path) - 1
	v := n.path[i]
	n.path[i] = visit{}
	n.path = n.path[:i]
	n.anchor, n.resourceCovered = v.anchor, v.resourceCovered
	n.anchor.restore = n.anchor.key != "" && !v.palette && !v.settings
	if lib := v.library; lib != nil {
		a.libraryScope, a.libraryNodeID, a.libraryFilterID = lib.scope, lib.node, lib.library
		a.libraryAV1Only, a.libraryPlayableOnly, a.libraryMissingOnly = lib.av1, lib.playable, lib.missing
		a.libraryGrid, a.librarySeed, a.libraryPageNum = lib.grid, lib.seed, lib.page
		if a.prefs.Library != lib.view {
			prefs := a.prefs
			prefs.Library = lib.view
			a.savePrefs(prefs)
		}
		a.activeFilter, a.activeFilterLabel = lib.filter, lib.label
		a.searchInput.Set(lib.query)
		st := a.getPagesState()
		st.studioLabel, st.perfLabel, st.seriesLabel, st.tagLabels = lib.studio, lib.performer, lib.series, lib.tags
	}
	if v.page == pageWorkDetail {
		n.playControl = v.playControl
		if a.selectedWork != v.work {
			a.selectDetail(v.work, v.edition)
		} else {
			a.selectedEd = v.edition
		}
	}
	if v.scrollKey != "" {
		a.getManageState().scrollScope[v.scrollKey] = v.scrollScope
		a.scrollState(v.scrollKey).ScrollTo(v.x, v.y)
	}
	if v.settings {
		n.playerPaused = false
		a.getSettingsState().returning = false
		a.settingsOpen = true
	}
	if v.palette && !a.locked && !a.prefs.PrivacyBlur {
		a.paletteOpen = true
		a.paletteQuery.Set(v.query)
		n.paletteKey = v.paletteKey
	}
	a.showPage(v.page)
	if !a.liveDesktop || v.page == pageWorkDetail {
		a.Refresh()
	}
	if a.paletteOpen {
		a.runPaletteSearch()
	}
}

// clearSearch prevents a saved palette query from reappearing after unlock.
func (n *navigation) clearSearch() {
	n.paletteKey = ""
	n.resourceCovered = false
	n.playControl = ""
	for i := range n.path {
		v := &n.path[i]
		v.palette, v.resourceCovered = false, false
		v.query, v.paletteKey = "", ""
	}
}

// leaveWebRoutes retires nested web jobs before switching destinations or locking.
func (a *App) leaveWebRoutes(clear bool) {
	a.closeWebPlayer()
	a.leaveResources(clear)
	a.leaveOnline(clear)
}

// onlineRoute limits site-specific navigation to a currently visible online surface.
func (a *App) onlineRoute() bool {
	if ms := a.mobile; ms != nil {
		return !ms.detailOpen && !ms.playing && (ms.tab == mobTabOnline || ms.tab == mobTabFavorites && a.onlineFavoriteSelected())
	}
	return a.page == pageOnline || a.page == pageFavorites && a.onlineFavoriteSelected()
}

// back dismisses the frontmost surface before leaving its caller.
func (a *App) back() bool {
	if a.locked {
		return false
	}
	switch {
	case a.mobile != nil && a.getManageState().verification != nil && !a.getManageState().verification.reusing:
		a.closeVerification()
	case a.paletteOpen:
		a.paletteOpen = false
		a.nav.paletteKey = ""
	case a.downgradeConfirmOpen():
		a.closeDowngradeConfirmModal()
	case a.removePeerOpen():
		a.closeRemovePeerModal()
	case a.pairOpen:
		a.closePairDialog()
	case a.settingsOpen:
		if a.settingsSearch.Peek() != "" {
			a.settingsSearch.Set("")
		} else {
			a.settingsOpen = false
		}
	case a.page == pageBackup && a.syncInitModalOpen:
		a.syncInitModalOpen = false
	case a.webPlayerActive():
		return a.webPlayerBack()
	case !a.nav.resourceCovered && a.resourceActive():
		return a.resourceBack()
	case a.onlineRoute() && a.onlineBack():
		return true
	case a.mobile != nil:
		a.backMobilePage()
		return true
	case a.page == pagePlayer && a.getPlayerState().srcMenuOpen.Peek():
		a.getPlayerState().srcMenuOpen.Set(false)
	case a.isPlayerFullscreen():
		a.setPlayerFullscreen(false, false)
	case a.page == pageWorkDetail && a.workDetailListPicker:
		a.workDetailListPicker = false
	case a.page == pageWorkDetail && a.workDetailFetchOpen:
		a.workDetailFetchOpen = false
	case a.page == pageWorkDetail && a.getPagesState().moveOpen:
		a.getPagesState().resetMoveDrawer()
	case a.page == pageWorkDetail && a.editingWork:
		a.editingWork = false
	case a.getPagesState().closeFilterPopovers(nil):
	case len(a.nav.path) != 0 || a.page == pageWorkDetail || a.page == pagePlayer:
		a.popRoute()
		return true
	default:
		return false
	}
	a.changed()
	return true
}

// entryPage selects the actual navigation item while detail and playback cover it.
func (a *App) entryPage() page {
	if a.page != pageWorkDetail && a.page != pagePlayer {
		return a.page
	}
	for _, v := range slices.Backward(a.nav.path) {
		if v.page != pageWorkDetail && v.page != pagePlayer {
			return v.page
		}
	}
	return pageLibrary
}

// detailPlayControl restores keyboard focus to the selected part without moving the viewport.
func (a *App) detailPlayControl(el ui.Element, key string) {
	if a.nav.playControl != key {
		return
	}
	ui.AfterFrame(func() {
		if a.nav.playControl == key && !a.locked && !a.settingsOpen && !a.paletteOpen && !a.resourceActive() {
			a.nav.playControl = ""
			el.Focus(ui.FocusOptions{PreventScroll: true})
		}
	})
}

// rowAnchor identifies a particular row, including the event of a repeated viewing.
type rowAnchor struct {
	scroll, key string
	scope       string
	index       int
	y           float32
	restore     bool
}

// routeRows holds the current ordering and measured row offsets only for the mounted list.
type routeRows struct {
	scroll    string
	keys      []string
	positions map[string]float32
}

// beginRows scopes row measurements to one rendering of one scroll container.
func (a *App) beginRows(scroll string) {
	a.nav.rows = &routeRows{scroll: scroll, positions: make(map[string]float32)}
}

// lastRow picks the preceding neighbor when deletion empties the entire final page.
func (a *App) lastRow(count int) {
	if count == 0 {
		a.nav.anchor = rowAnchor{}
		return
	}
	if a.nav.anchor.key != "" {
		a.nav.anchor.index = count - 1
		a.nav.anchor.restore = true
	}
}

// rememberRow captures the row's offset before opening a child or starting direct playback.
func (a *App) rememberRow(key string) {
	if r := a.nav.rows; r != nil {
		if i := slices.Index(r.keys, key); i >= 0 {
			a.nav.anchor = rowAnchor{scroll: r.scroll, key: key, index: i, y: r.positions[key], scope: a.getManageState().scrollScope[r.scroll]}
		}
	}
}

// routeRow follows a moved item by ID. If removed, the next row takes its place,
// or the previous one at the end. Layout reads expire with this component.
func (a *App) routeRow(el ui.Element, key string, open func()) {
	r := a.nav.rows
	el.OnClick(func() { a.rememberRow(key); open() })
	if r == nil {
		return
	}
	i := len(r.keys)
	r.keys = append(r.keys, key)
	anchor := &a.nav.anchor
	if anchor.scroll == r.scroll && !anchor.restore && anchor.scope != a.getManageState().scrollScope[r.scroll] {
		*anchor = rowAnchor{}
	}
	if anchor.scroll == r.scroll && anchor.key == key {
		el.Style(s.Background(a.pal().tint))
	}
	ui.AfterFrame(func() {
		if r != a.nav.rows {
			return
		}
		y := el.Bounds().Y
		r.positions[key] = y
		if anchor.scroll != r.scroll || anchor.key == "" || a.settingsOpen || a.paletteOpen || a.locked {
			return
		}
		if key != anchor.key {
			if i != min(anchor.index, len(r.keys)-1) || slices.Contains(r.keys, anchor.key) {
				return
			}
			anchor.key, anchor.restore = key, true
			a.changed()
		}
		if anchor.restore || anchor.index != i {
			ss := a.scrollState(r.scroll)
			ss.ScrollTo(0, ss.Y()+y-anchor.y)
			el.Focus(ui.FocusOptions{PreventScroll: true})
			anchor.index, anchor.restore = i, false
			anchor.scope = a.getManageState().scrollScope[r.scroll]
		}
	})
}

// historyRowID also distinguishes legacy entries without an event identifier.
func historyRowID(h storage.WatchHistoryEntry) string {
	if h.EventID != "" {
		return h.EventID
	}
	return string(h.EditionID) + "-" + strconv.FormatInt(h.PlayedAt.UnixNano(), 10)
}
