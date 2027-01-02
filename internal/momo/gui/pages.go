package gui

import (
	"errors"
	"fmt"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// pageFilterState stores independent search, scope, quick-filter, facet
// popover, and pagination state for Favorites and History so each page filters
// without clobbering Library's active selection.
type pageFilterState struct {
	search       *ui.Signal[string]
	scope        string // "all", "local", "remote"
	nodeID       identity.NodeID
	libraryID    identity.LibraryID
	playableOnly bool
	av1Only      bool
	filter       storage.WorkFilter
	studioLabel  string
	perfLabel    string
	seriesLabel  string
	tagLabels    map[string]string
	pageNum      int

	libPopOpen    *ui.Signal[bool]
	studioPopOpen *ui.Signal[bool]
	perfPopOpen   *ui.Signal[bool]
	seriesPopOpen *ui.Signal[bool]
	tagPopOpen    *ui.Signal[bool]

	studioSearch *ui.Signal[string]
	perfSearch   *ui.Signal[string]
	seriesSearch *ui.Signal[string]
	tagSearch    *ui.Signal[string]
}

func newPageFilterState() *pageFilterState {
	return &pageFilterState{
		search:        ui.NewSignal(""),
		scope:         "all",
		tagLabels:     map[string]string{},
		pageNum:       1,
		libPopOpen:    ui.NewSignal(false),
		studioPopOpen: ui.NewSignal(false),
		perfPopOpen:   ui.NewSignal(false),
		seriesPopOpen: ui.NewSignal(false),
		tagPopOpen:    ui.NewSignal(false),
		studioSearch:  ui.NewSignal(""),
		perfSearch:    ui.NewSignal(""),
		seriesSearch:  ui.NewSignal(""),
		tagSearch:     ui.NewSignal(""),
	}
}

func (fs *pageFilterState) popovers() []*ui.Signal[bool] {
	if fs == nil {
		return nil
	}
	return []*ui.Signal[bool]{fs.libPopOpen, fs.studioPopOpen, fs.perfPopOpen, fs.seriesPopOpen, fs.tagPopOpen}
}

func (fs *pageFilterState) clearFacets() {
	if fs == nil {
		return
	}
	fs.libraryID = ""
	fs.filter = storage.WorkFilter{}
	fs.studioLabel = ""
	fs.perfLabel = ""
	fs.seriesLabel = ""
	fs.tagLabels = map[string]string{}
}

func (fs *pageFilterState) clearAll() {
	if fs == nil {
		return
	}
	fs.search.Set("")
	fs.scope = "all"
	fs.nodeID = ""
	fs.playableOnly = false
	fs.av1Only = false
	fs.clearFacets()
	fs.pageNum = 1
}

func (fs *pageFilterState) hasFacets() bool {
	if fs == nil {
		return false
	}
	f := fs.filter
	return fs.libraryID != "" || f.StudioID != "" || f.PerformerID != "" || f.SeriesID != "" || f.TagID != "" || len(f.TagIDs) > 0
}

func (fs *pageFilterState) hasAnyFilter() bool {
	if fs == nil {
		return false
	}
	return fs.hasFacets() || fs.av1Only || fs.playableOnly || fs.scope != "all" || fs.nodeID != "" || strings.TrimSpace(fs.search.Peek()) != ""
}

func (fs *pageFilterState) scrollScope() string {
	if fs == nil {
		return ""
	}
	f := fs.filter
	return fmt.Sprintf("%d|%s|%s|%s|%v|%v|%s|%s|%s|%s|%s|%s",
		fs.pageNum, fs.scope, fs.nodeID, fs.libraryID, fs.playableOnly, fs.av1Only,
		strings.TrimSpace(fs.search.Peek()), f.StudioID, f.PerformerID, f.SeriesID, f.TagID, strings.Join(f.TagIDs, ","))
}

// pagesViewState stores lightweight per-App desktop view disclosure, Library /
// Favorites / History filter popovers and view modes, Work Detail move drawer
// state, and explicit edition-selection markers without modifying App's struct
// layout.
type pagesViewState struct {
	facetsOpen      map[string]bool
	historyBusy     bool
	historyError    string
	mu              sync.Mutex
	lastDetailWork  identity.MediaID
	userPickedWork  identity.MediaID
	fileDetailsWork identity.MediaID
	fileDetailsOpen bool

	libPopOpen    *ui.Signal[bool]
	studioPopOpen *ui.Signal[bool]
	perfPopOpen   *ui.Signal[bool]
	seriesPopOpen *ui.Signal[bool]
	tagPopOpen    *ui.Signal[bool]

	studioSearch *ui.Signal[string]
	perfSearch   *ui.Signal[string]
	seriesSearch *ui.Signal[string]
	tagSearch    *ui.Signal[string]

	facetItems  map[string][]storage.EntityItem
	facetLoaded map[string]bool
	facetSeq    map[string]uint64
	studioLabel string
	perfLabel   string
	seriesLabel string
	tagLabels   map[string]string

	favGrid          bool
	favListFilterID  string
	favFilter        *pageFilterState
	favPage          core.FavoritesPage
	favPageLoaded    bool
	favPageTab       int
	favRefreshedBase []storage.FavoriteRecord

	histGrid          bool
	histFilterState   *pageFilterState
	histPage          core.HistoryPage
	histPageLoaded    bool
	histPageStatus    string
	histRefreshedBase []storage.WatchHistoryEntry

	moveOpen      bool
	moveWork      identity.MediaID
	moveScope     string // "work", "edition", "file"
	moveEdition   identity.EditionID
	moveFileID    identity.FileID
	moveFileLabel string
	moveTargetLib identity.LibraryID
	moveBusy      bool
	moveErr       string
}

func (st *pagesViewState) closeFilterPopovers(except *ui.Signal[bool]) bool {
	closed := false
	all := []*ui.Signal[bool]{st.libPopOpen, st.studioPopOpen, st.perfPopOpen, st.seriesPopOpen, st.tagPopOpen}
	all = append(all, st.favFilter.popovers()...)
	all = append(all, st.histFilterState.popovers()...)
	for _, sig := range all {
		if sig != nil && sig != except && sig.Peek() {
			sig.Set(false)
			closed = true
		}
	}
	return closed
}

func (st *pagesViewState) clearFilterLabels() {
	st.studioLabel = ""
	st.perfLabel = ""
	st.seriesLabel = ""
	st.tagLabels = map[string]string{}
}

func (st *pagesViewState) resetMoveDrawer() {
	st.moveOpen = false
	st.moveWork = ""
	st.moveScope = "work"
	st.moveEdition = ""
	st.moveFileID = ""
	st.moveFileLabel = ""
	st.moveTargetLib = ""
	st.moveBusy = false
	st.moveErr = ""
}

var (
	pagesStatesMu sync.Mutex
	pagesStates   = map[weak.Pointer[App]]*pagesViewState{}
)

// getPagesState returns the lazily initialized pagesViewState for a and binds
// a cleanup callback so entries are reclaimed when a is garbage-collected.
func (a *App) getPagesState() *pagesViewState {
	wp := weak.Make(a)
	pagesStatesMu.Lock()
	defer pagesStatesMu.Unlock()
	if st, ok := pagesStates[wp]; ok {
		return st
	}
	st := &pagesViewState{
		libPopOpen:      ui.NewSignal(false),
		studioPopOpen:   ui.NewSignal(false),
		perfPopOpen:     ui.NewSignal(false),
		seriesPopOpen:   ui.NewSignal(false),
		tagPopOpen:      ui.NewSignal(false),
		studioSearch:    ui.NewSignal(""),
		perfSearch:      ui.NewSignal(""),
		seriesSearch:    ui.NewSignal(""),
		tagSearch:       ui.NewSignal(""),
		facetItems:      map[string][]storage.EntityItem{},
		facetLoaded:     map[string]bool{},
		facetSeq:        map[string]uint64{},
		tagLabels:       map[string]string{},
		favGrid:         true,
		favFilter:       newPageFilterState(),
		histGrid:        false,
		histFilterState: newPageFilterState(),
		moveScope:       "work",
	}
	pagesStates[wp] = st
	runtime.AddCleanup(a, func(k weak.Pointer[App]) {
		pagesStatesMu.Lock()
		delete(pagesStates, k)
		pagesStatesMu.Unlock()
	}, wp)
	return st
}

func sameFavoritesSlice(a, b []storage.FavoriteRecord) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return &a[0] == &b[0]
}

func sameHistorySlice(a, b []storage.WatchHistoryEntry) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return &a[0] == &b[0]
}

// favoriteCount returns the full active favorite count for sidebar badges,
// falling back to len(a.favorites) when tests inject a.favorites directly.
func (a *App) favoriteCount() int {
	st := a.getPagesState()
	if st.favPageLoaded && sameFavoritesSlice(a.favorites, st.favRefreshedBase) {
		return st.favPage.TotalFavored
	}
	return len(a.favorites)
}

func (a *App) buildFavoritesQuery(st *pagesViewState) core.FavoritesQuery {
	fs := st.favFilter
	pageNum := fs.pageNum
	if pageNum < 1 {
		pageNum = 1
	}
	minRating := 0
	if a.favTab == 1 {
		minRating = 5
	}
	return core.FavoritesQuery{
		Query:        strings.TrimSpace(fs.search.Peek()),
		MinRating:    minRating,
		ListID:       st.favListFilterID,
		Scope:        fs.scope,
		NodeID:       fs.nodeID,
		LibraryID:    fs.libraryID,
		StudioID:     fs.filter.StudioID,
		PerformerID:  fs.filter.PerformerID,
		SeriesID:     fs.filter.SeriesID,
		TagIDs:       append([]string(nil), fs.filter.TagIDs...),
		PlayableOnly: fs.playableOnly,
		AV1Only:      fs.av1Only,
		Page:         pageNum,
		PageSize:     24,
	}
}

func (a *App) buildHistoryQuery(st *pagesViewState) core.HistoryQuery {
	fs := st.histFilterState
	pageNum := fs.pageNum
	if pageNum < 1 {
		pageNum = 1
	}
	return core.HistoryQuery{
		Query:        strings.TrimSpace(fs.search.Peek()),
		Status:       a.histFilter,
		Scope:        fs.scope,
		NodeID:       fs.nodeID,
		LibraryID:    fs.libraryID,
		StudioID:     fs.filter.StudioID,
		PerformerID:  fs.filter.PerformerID,
		SeriesID:     fs.filter.SeriesID,
		TagIDs:       append([]string(nil), fs.filter.TagIDs...),
		PlayableOnly: fs.playableOnly,
		AV1Only:      fs.av1Only,
		Page:         pageNum,
		PageSize:     24,
	}
}

// homePage renders the desktop Home overview:
// sync-paused warnings, active scan bar, overview stat tiles, pending-review
// and offline-device notices, Continue Watching shelf, Recently Added grid,
// and the local libraries inset list.
func (a *App) homePage() {
	p := a.pal()
	sp := a.scanProgress()

	a.paneHeader(paneHead{
		lead:  func() { brandMark(18) },
		title: L.NavHome(),
		sub:   L.HomeSubtitle(a.status.GlobalWorks, a.status.LibraryCount),
		badge: func() {
			if len(a.syncWarnings) > 0 {
				statusPill(p, "warn", L.TrayStatusPausedWarning())
				return
			}
			if !sp.Active && a.lastScan != nil {
				statusPill(p, "ok", L.ScanSummary(a.lastScan.ScannedFiles, a.lastScan.AddedWorks, a.lastScan.UpdatedWorks))
			}
		},
		actions: func() {
			scanLbl := L.ScanAll()
			if sp.Active {
				scanLbl = L.ActionScanning()
			}
			btn(p, btnOpts{
				key:      "home-scan",
				icon:     icRefresh,
				label:    scanLbl,
				variant:  btnDefault,
				small:    true,
				disabled: len(a.libraries) == 0 || sp.Active,
				onClick:  func() { a.triggerScanAll() },
			})
			btn(p, btnOpts{
				key:     "home-connect",
				icon:    icPlus,
				label:   L.NodesPairDevice(),
				variant: btnPrimary,
				small:   true,
				onClick: a.openPairDialog,
			})
		},
	})

	a.beginRows("home-scroll")
	a.scrollView("home-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1080), s.Padding(8, 24, 28, 24), s.Gap(18)).Children(func() {
				// Paused-sync safety warning banner (#21).
				if len(a.syncWarnings) > 0 {
					a.renderSyncWarningBanner(p)
				}

				// Active inline scan progress bar.
				if sp.Active {
					a.renderInlineScanBar(p, "home-scanbar", sp)
				}

				// Active inline sync progress bar when background sync is transferring.
				syncActive, syncPct, syncDet, syncSummary := a.syncAggregateProgress()
				if syncActive {
					a.renderHomeSyncBar(p, syncPct, syncDet, syncSummary)
				}

				// Continue watching shelf.
				if len(a.continueW) > 0 && !a.prefs.Lock.HideHistoryHome {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(L.HomeContinueWatching()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(p.text))
							ui.Text(strconv.Itoa(len(a.continueW))).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Grow(1))
							btn(p, btnOpts{
								key:     "home-view-history",
								label:   L.HomeViewHistory(),
								variant: btnGhost,
								small:   true,
								onClick: func() { a.navigateTo(pageHistory) },
							})
						})
						ui.Box().Key("home-cw-grid").Style(
							s.Width(s.Fill),
							s.Columns(s.RepeatAutoFill(s.Fr(1).Min(220))),
							s.Gap(14), s.Align(s.Start),
						).Children(func() {
							for i, cw := range a.continueW {
								if i >= 4 {
									break
								}
								a.renderContinueCard(p, cw)
							}
						})
					})
				}

				// Compact overview links keep playback and safety notices first.
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.statTileBtn(
						"home-st-cat",
						L.StatGlobalCatalog(),
						strconv.Itoa(a.status.GlobalWorks),
						L.StatLocalWorks(a.status.LocalWorks),
						func() { a.navigateTo(pageLibrary) },
					)

					syncDot, syncVal := p.faint, L.StatusLocalOnly()
					syncSub := L.SyncLibrariesCount(syncedLibraryCount(a.libraries, a.backupRules))
					switch {
					case len(a.syncWarnings) > 0:
						syncDot, syncVal = p.warnDot, L.SyncStatePausedWarning()
					case syncActive:
						syncDot = p.accent
						if syncDet {
							syncVal = L.SyncStateSyncingPct(syncPct)
						} else {
							syncVal = L.SyncStateSyncing()
						}
						if syncSummary != "" {
							syncSub = syncSummary
						}
					case len(a.peerOverview.Paired) > 0:
						syncDot, syncVal = p.faint, L.SyncStateStreamOnly()
					devices:
						for _, pr := range a.peerOverview.Paired {
							for _, perm := range a.peerOverview.Permissions[pr.NodeID] {
								if mediagui.EffectiveSyncMode(perm) == storage.SyncModeSync {
									if pr.Online {
										syncDot, syncVal = p.successDot, L.SyncUpToDate()
									} else {
										syncDot, syncVal = p.warnDot, L.BadgeOffline()
										break devices
									}
								}
							}
						}
					}
					a.statTileDotBtn(
						"home-st-sync",
						L.NavSync(),
						syncDot,
						syncVal,
						syncSub,
						func() { a.navigateTo(pageBackup) },
					)

					peerDot := p.faint
					if a.status.OnlinePeers > 0 {
						peerDot = p.successDot
					}
					peerSub := L.DevicesNoDevices()
					if len(a.peerOverview.Paired) > 0 {
						names := make([]string, 0, min(len(a.peerOverview.Paired), 3))
						for _, pr := range a.peerOverview.Paired {
							if len(names) >= 3 {
								break
							}
							if pr.Online {
								names = append(names, pr.DisplayName)
							} else {
								names = append(names, L.LibDeviceOffline(pr.DisplayName))
							}
						}
						peerSub = strings.Join(names, " · ")
					}
					a.statTileDotBtn(
						"home-st-nodes",
						L.StatPeerNodes(),
						peerDot,
						L.DevicesOnlineCount(a.status.OnlinePeers),
						peerSub,
						func() { a.navigateTo(pageNodes) },
					)

					savedBytes, optCount := optimizerSavingsSummary(a.optJobs)
					a.statTileBtn(
						"home-st-opt",
						L.HomeSpaceSaved(),
						fmtBytes(savedBytes),
						L.HomeOptimizedCount(optCount),
						func() { a.navigateTo(pageOptimizer) },
					)
				})

				// Pending review notice
				if a.status.ReviewPending > 0 {
					ui.Row().Key("home-review-notice").Style(
						s.Width(s.Fill), s.Padding(11, 14), s.Radius(radiusCard),
						s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
						s.Align(s.Center), s.Gap(12),
					).Children(func() {
						iconTile(p, icInbox, 34, "warn")
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(L.StatReviewPending(a.status.ReviewPending)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							ui.Text(L.ReviewSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
						})
						btn(p, btnOpts{
							key:     "home-go-review",
							label:   L.NavReview(),
							variant: btnPrimary,
							small:   true,
							onClick: func() { a.navigateTo(pageReview) },
						})
					})
				}

				// First offline paired device notice.
				for _, pr := range a.peerOverview.Paired {
					if pr.Online {
						continue
					}
					peerID := pr.NodeID
					peerName := pr.DisplayName
					ui.Row().Key("home-off-peer-row").Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
						s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(12),
					).Children(func() {
						iconTile(p, icMonitor, 32, "")
						ui.Text(L.LibDeviceOffline(peerName)).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(p.text), s.Grow(1))
						btn(p, btnOpts{
							key:     "home-off-peer-" + string(peerID),
							label:   L.NavDevices(),
							variant: btnDefault,
							small:   true,
							onClick: func() { a.navigateTo(pageNodes) },
						})
					})
					break
				}

				// Empty library state.
				if len(a.catalogPage.Items) == 0 {
					if sp.Active {
						a.renderFirstScanEmpty(p, "home-first-scan", sp)
					} else {
						emptyBox(p, icFilm, L.HomeEmptyTitle(), L.HomeEmptyBody(), func() {
							if len(a.libraries) > 0 {
								btn(p, btnOpts{
									key:     "home-empty-scan",
									icon:    icRefresh,
									label:   L.ScanAll(),
									variant: btnPrimary,
									small:   true,
									onClick: func() { a.triggerScanAll() },
								})
							}
							btn(p, btnOpts{
								key:     "home-empty-add",
								icon:    icPlus,
								label:   L.NavAddLibrary(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { a.addingLibrary = true; a.setupStep = 0 }),
							})
						})
					}
					if len(a.libraries) > 0 {
						a.renderHomeLibrariesSection(p, sp)
					}
					return
				}

				// Recently added grid.
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(L.HomeRecentlyAdded()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
						btn(p, btnOpts{
							key:     "home-browse-all",
							label:   L.HomeBrowseAll(),
							variant: btnGhost,
							small:   true,
							onClick: func() { a.navigateTo(pageLibrary) },
						})
					})
					ui.Box().Key("home-recent-grid").Style(
						s.Width(s.Fill),
						s.Columns(s.RepeatAutoFill(s.Fr(1).Min(154))),
						s.Gap(14), s.Align(s.Start),
					).Children(func() {
						for i, item := range a.catalogPage.Items {
							if i >= 6 {
								break
							}
							a.workCard("home-w-"+string(item.MediaID), item, i)
						}
					})
				})

				// Libraries on this device.
				if len(a.libraries) > 0 {
					a.renderHomeLibrariesSection(p, sp)
				}
			})
		})
	})
}

func (a *App) renderSyncWarningBanner(p *palette) {
	rows := make([]func(), 0, len(a.syncWarnings))
	for i, w := range a.syncWarnings {
		warn := w
		idx := i
		libName := a.libraryNameByID(identity.LibraryID(warn.LibraryID))
		if libName == "" {
			libName = L.NavLibrary()
		}
		title := L.SyncPauseWarnTitle(libName)
		body := strings.TrimSpace(warn.Message)
		if body == "" {
			body = L.SyncPauseWarnBody()
		}
		rowKey := "home-sync-warn-go-" + strconv.Itoa(idx)
		if warn.ID != "" {
			rowKey = "home-sync-warn-go-" + warn.ID
		}
		rows = append(rows, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(11, 14), s.Gap(12), s.Align(s.Center),
				s.Background(p.warnBg),
			).Children(func() {
				iconTile(p, icShieldAlert, 34, "warn")
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
						statusPill(p, "warn", L.SyncStatePausedWarning())
					})
					ui.Text(body).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
				btn(p, btnOpts{
					key:     rowKey,
					icon:    icSync,
					label:   L.SyncManageBtn(),
					variant: btnDefault,
					small:   true,
					onClick: func() { a.navigateTo(pageBackup) },
				})
			})
		})
	}
	insetList(p, false, rows...)
}

func (a *App) renderContinueCard(p *palette, cw storage.EditionProgress) {
	mid := cw.MediaID
	edID := cw.EditionID
	lbl := a.workLabels[mid]
	code := strings.TrimSpace(lbl.Code)
	title := a.lookupTitle(mid)
	primary := code
	secondary := ""
	if primary == "" {
		primary = title
	} else if strings.TrimSpace(lbl.Title) != "" {
		secondary = a.displayTitle(lbl.Title)
	}
	tone := m3PosterTone(posterToneKey(string(mid), lbl.Title, code))
	bmp := a.coverBitmapForWork(mid, lbl.CoverAsset)
	var progFrac float32
	if cw.DurationMs > 0 {
		progFrac = min(max(float32(cw.PositionMs)/float32(cw.DurationMs), 0), 1)
	}

	key := "home-cw-" + string(edID)
	row := ui.ButtonBase().Key(key).Label(primary).Style(
		s.Width(s.Fill), s.MinWidth(0), s.Radius(radiusCard), s.Padding(0),
		s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			a.renderPosterBox(p, bmp, tone, code, 0, 240.0/148.0, 8, false, false, false, progFrac)
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2), s.Gap(2)).Children(func() {
				ui.Text(primary).Style(s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
				if secondary != "" {
					ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
				}
				meta := fmtDurationMs(cw.PositionMs)
				if cw.DurationMs > 0 {
					meta += " / " + fmtDurationMs(cw.DurationMs)
					if remMin := int((cw.DurationMs - cw.PositionMs) / 60_000); remMin > 0 {
						meta += " · " + L.MinLeft(remMin)
					}
				}
				ui.Text(meta).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
	})
	a.routeRow(row, key, func() { a.openWorkEdition(mid, edID) })
}

func (a *App) renderHomeLibrariesSection(p *palette, sp scanProgress) {
	warnLibs := map[string]bool{}
	for _, w := range a.syncWarnings {
		warnLibs[w.LibraryID] = true
	}
	syncedLibs := syncedLibraryIDSet(a.libraries, a.backupRules)
	rows := make([]func(), 0, len(a.libraries))
	for _, lib := range a.libraries {
		l := lib
		modeLbl := L.SetupModeIndex()
		tileTone := ""
		if l.Mode == storage.ModeOrganize {
			modeLbl = L.NavOrganize()
			tileTone = "accent"
		}
		var subParts []string
		if !a.prefs.PrivacyBlur && len(l.Roots) > 0 {
			subParts = append(subParts, strings.Join(l.Roots, " · "))
		}
		if syncedLibs[l.LibraryID] {
			subParts = append(subParts, L.StatusSynced())
		} else {
			subParts = append(subParts, L.SyncOnlyOnDevice(a.machineName()))
		}
		sub := strings.Join(subParts, " · ")
		hasWarn := warnLibs[string(l.LibraryID)]
		rows = append(rows, func() {
			insetRow(
				p,
				func() { iconTile(p, icFolder, 32, tileTone) },
				l.Name,
				sub,
				func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						if hasWarn {
							statusPill(p, "warn", L.SyncStatePaused())
						} else if l.AutoFetch {
							statusPill(p, "ok", L.SettingsLibsAutoFetch())
						} else {
							statusPill(p, "muted", modeLbl)
						}
						btn(p, btnOpts{
							key:      "home-lib-scan-" + string(l.LibraryID),
							icon:     icRefresh,
							label:    L.ScanButton(),
							variant:  btnDefault,
							small:    true,
							disabled: sp.Active,
							onClick:  func() { a.scanSingleLibrary(l.LibraryID) },
						})
					})
				},
			)
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.HomeYourLibraries()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(p.text))
			ui.Text(strconv.Itoa(len(a.libraries))).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Grow(1))
			btn(p, btnOpts{
				key:     "home-go-sync",
				label:   L.SyncManageBtn(),
				variant: btnGhost,
				small:   true,
				onClick: func() { a.navigateTo(pageBackup) },
			})
		})
		insetList(p, false, rows...)
	})
}

// statTileDotBtn summarizes a destination in the home strip.
func (a *App) statTileDotBtn(key, label string, dotColor s.Color, value, sub string, onClick func()) {
	p := a.pal()
	ui.ButtonBase().Key(key).Label(label).Tooltip(sub).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(8), s.Radius(radiusCtl), s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Gap(6)).OnClick(onClick).Children(func() {
		if dotColor.IsSet() {
			ui.Box().Style(s.Size(7), s.Radius(4), s.Background(dotColor), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		ui.Text(value).Style(s.FontWeight(600), s.FontFeatures("tnum"), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
}

// statTileBtn links a home summary to its details.
func (a *App) statTileBtn(key, label, value, sub string, onClick func()) {
	a.statTileDotBtn(key, label, s.Color{}, value, sub, onClick)
}

func (a *App) statTile(label, value, sub string) {
	p := a.pal()
	ui.Column().Style(
		s.Grow(1), s.MinWidth(0), s.Padding(13, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(3),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(17), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
		ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
	})
}

func (a *App) pill(text string, fg, bg s.Color) {
	ui.Row().Style(s.Padding(3, 8), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(fg), s.NoShrink(true))
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
}

// libraryPage renders the v0.2 Library grid and list views including live inline scan
// progress, calm first-scan empty state, inline scan errors, and bulk actions.
func (a *App) libraryPage() {
	p := a.pal()
	sp := a.scanProgress()
	hasPeers := a.hasCatalogFilterPeers(a.libraryNodeID)

	headSub := L.ExploreWorksCount(a.catalogPage.Total)
	if sp.Active && a.catalogPage.Total == 0 {
		headSub = L.ActionScanning()
	} else if len(a.librarySelected) > 0 {
		headSub += " · " + L.LibBulkSelected(strconv.Itoa(len(a.librarySelected)))
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(p.muted)) },
		title: L.NavLibrary(),
		sub:   headSub,
		actions: func() {
			a.libraryOrderButtons(p)
			a.renderViewModeSeg(p)
			scanLbl := L.ScanButton()
			if sp.Active {
				scanLbl = L.ActionScanning()
			}
			btn(p, btnOpts{
				key:      "lib-scan",
				icon:     icRefresh,
				label:    scanLbl,
				variant:  btnDefault,
				small:    true,
				disabled: len(a.libraries) == 0 || sp.Active,
				onClick:  func() { a.triggerScanAll() },
			})
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MaxWidth(1080), s.MinHeight(0), s.Padding(8, 24, 16, 24), s.Gap(12)).Children(func() {
			// Toolbar: search, scope segmented control, paired peers, quick facets.
			ui.Row().Key("lib-toolbar").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.deskSearchBar("lib-search", a.searchInput, L.LibSearchPlaceholder(), func() {
					a.libraryPageNum = 1
					a.refreshResults()
				})
				setScope := func(scope string) func() {
					return func() {
						a.libraryScope = scope
						a.libraryNodeID = ""
						if scope == "remote" {
							a.libraryFilterID = ""
							a.activeFilter = storage.WorkFilter{}
							a.activeFilterLabel = ""
							pst := a.getPagesState()
							pst.clearFilterLabels()
							pst.closeFilterPopovers(nil)
						}
						a.libraryPageNum = 1
						a.changed()
						a.refreshResults()
					}
				}
				segControl(p, "lib-scope-seg", []segOpt{
					{key: "sc-all", label: L.ScopeAll(), active: a.libraryScope == "all" && a.libraryNodeID == "", onClick: setScope("all")},
					{key: "sc-loc", label: L.ScopeLocal(), active: a.libraryScope == "local" && a.libraryNodeID == "", onClick: setScope("local")},
					{key: "sc-rem", label: L.ScopeRemote(), active: a.libraryScope == "remote" && a.libraryNodeID == "", disabled: !hasPeers, onClick: setScope("remote")},
				})
				for _, pr := range a.peerOverview.Paired {
					if !showPeerInCatalogFilter(pr, a.libraryNodeID) {
						continue
					}
					peerID := pr.NodeID
					lbl := pr.DisplayName
					if pr.SyncedWorks > 0 {
						lbl = fmt.Sprintf("%s (%d)", pr.DisplayName, pr.SyncedWorks)
					}
					a.scopePill("sc-peer-"+string(peerID), "all", peerID, lbl)
				}
				a.facetChip("lib-flt-play", L.LibFilterPlayable(), a.libraryPlayableOnly, func() {
					a.libraryPlayableOnly = !a.libraryPlayableOnly
					if a.libraryPlayableOnly {
						a.libraryMissingOnly = false
					}
					a.libraryPageNum = 1
					a.changed()
					a.refreshResults()
				})
				a.facetChip("lib-flt-av1", L.LibFilterAV1(), a.libraryAV1Only, func() {
					a.libraryAV1Only = !a.libraryAV1Only
					a.libraryPageNum = 1
					a.changed()
					a.refreshResults()
				})
				if a.offlineSummary.MissingFileCount > 0 || a.libraryMissingOnly {
					a.facetChip("lib-flt-missing", L.LibFilterMissing(a.offlineSummary.MissingFileCount), a.libraryMissingOnly, func() {
						a.libraryMissingOnly = !a.libraryMissingOnly
						if a.libraryMissingOnly {
							a.libraryPlayableOnly = false
						}
						a.libraryPageNum = 1
						a.changed()
						a.refreshResults()
					})
				}
				if !a.libraryGrid {
					btn(p, btnOpts{
						key:      "lib-sel-all",
						icon:     icCheck,
						label:    L.ActionSelectPage(),
						variant:  btnDefault,
						small:    true,
						disabled: len(a.catalogPage.Items) == 0,
						onClick: a.act(func() {
							if a.librarySelected == nil {
								a.librarySelected = map[identity.MediaID]bool{}
							}
							for _, it := range a.catalogPage.Items {
								a.librarySelected[it.MediaID] = true
							}
						}),
					})
				}
			})

			// Secondary filter row: local library and metadata facet pickers.
			if a.libraryNodeID == "" && a.libraryScope != "remote" && (len(a.libraries) > 0 || a.hasActiveLibraryFacets()) {
				a.renderLibraryFilterRow(p)
			}

			// Live scan progress bar at top when scanning.
			if sp.Active {
				a.renderInlineScanBar(p, "lib-scanbar", sp)
			}

			// Inline scan error banner when the last scan failed.
			if a.scanErr != "" {
				ui.Row().Key("lib-scan-err").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
					s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					statusPill(p, "danger", L.ScanFailed())
					ui.Text(a.scanErr).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1))
				})
			}

			if a.offlineSummary.MissingFileCount > 0 && a.node != nil {
				msg := L.LibMissingBanner(a.offlineSummary.MissingFileCount)
				if a.offlineSummary.OfflineRootFileCount > 0 {
					msg += " · " + L.LibOfflineRootCount(a.offlineSummary.OfflineRootFileCount)
				}
				ui.Column().Key("lib-missing-banner").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
					s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
					s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
						statusPill(p, "danger", L.BadgeMissing())
						ui.Text(msg).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1), s.MinWidth(180))
						if !a.libraryPruneConfirm {
							btn(p, btnOpts{
								key:      "lib-prune-missing",
								icon:     icTrash,
								label:    L.LibPruneMissingBtn(),
								variant:  btnDanger,
								small:    true,
								disabled: sp.Active || a.libraryPruneBusy,
								onClick:  a.act(func() { a.libraryPruneConfirm = true }),
							})
						}
					})
					if a.libraryPruneConfirm {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(L.LibPruneMissingConfirmDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1), s.MinWidth(200))
							btn(p, btnOpts{
								key:     "lib-prune-cancel",
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { a.libraryPruneConfirm = false }),
							})
							btn(p, btnOpts{
								key:      "lib-prune-confirm",
								icon:     icTrash,
								label:    L.LibPruneMissingConfirmBtn(a.offlineSummary.MissingFileCount),
								variant:  btnDanger,
								small:    true,
								disabled: sp.Active || a.libraryPruneBusy,
								onClick:  func() { a.runPruneMissingFiles("", nil, false) },
							})
						})
					}
				})
			} else if a.offlineSummary.OfflineRootFileCount > 0 && a.node != nil {
				ui.Row().Key("lib-offline-root-banner").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
					s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10), s.Wrap(true),
				).Children(func() {
					statusPill(p, "warn", L.BadgeLibraryOffline())
					ui.Text(L.LibOfflineRootBanner(a.offlineSummary.OfflineRootFileCount)).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1), s.MinWidth(180))
				})
			}

			if a.libraryBulkNotice != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineGap)).Children(func() {
					ui.Text(a.libraryBulkNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText), s.Grow(1))
					if a.node != nil && len(a.node.ListFetchChallenges()) > 0 {
						btn(p, btnOpts{key: "lib-verify", label: L.SourcesVerifyBtn(), icon: icShieldAlert, variant: btnDefault, onClick: func() { a.showFetchVerification("") }})
					}
				})
			}

			a.beginRows("lib-scroll")
			a.scrollViewScoped("lib-scroll", a.libraryScrollScope()).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.catalogPage.Items) == 0 {
					if sp.Active {
						a.renderFirstScanEmpty(p, "lib-first-scan", sp)
						return
					}
					emptyBox(p, icFilm, L.LibraryEmpty(), "", func() {
						if a.hasActiveLibraryFacets() || a.libraryAV1Only || a.libraryPlayableOnly || a.libraryMissingOnly || a.libraryScope != "all" || a.libraryNodeID != "" || strings.TrimSpace(a.searchInput.Peek()) != "" {
							btn(p, btnOpts{
								key:     "lib-empty-reset",
								label:   L.ActionClearFilter(),
								variant: btnDefault,
								small:   true,
								onClick: func() {
									a.searchInput.Set("")
									a.libraryScope = "all"
									a.libraryNodeID = ""
									a.libraryAV1Only = false
									a.libraryPlayableOnly = false
									a.libraryMissingOnly = false
									a.clearLibraryFilter()
								},
							})
						} else if len(a.libraries) > 0 {
							btn(p, btnOpts{
								key:     "lib-empty-scan",
								icon:    icRefresh,
								label:   L.ScanButton(),
								variant: btnPrimary,
								small:   true,
								onClick: func() { a.triggerScanAll() },
							})
						}
					})
					return
				}

				if a.libraryGrid {
					ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
						ui.Box().Key("lib-grid").Style(
							s.Width(s.Fill),
							s.Columns(s.RepeatAutoFill(s.Fr(1).Min(a.prefs.Library.desktopCardWidth()))),
							s.Gap(14), s.Align(s.Start),
						).Children(func() {
							for i, it := range a.catalogPage.Items {
								a.workCard("lib-card-"+string(it.MediaID), it, i)
							}
						})
						// Source-dot legend
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(16)).Children(func() {
							renderLegendDot(p.successDot, s.Transparent, L.ScopeOnThisDevice(), p.muted)
							renderLegendDot(p.accent, s.Transparent, L.ScopeAnotherDevice(), p.muted)
							renderLegendDot(s.Transparent, p.faint, L.BadgeOffline(), p.muted)
						})
					})
					return
				}

				// List table
				ui.Column().Style(
					s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
					s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(9, 14), s.Gap(12), s.Align(s.Center),
						s.Background(p.surface2),
					).Children(func() {
						ui.Box().Style(s.Width(20), s.NoShrink(true))
						ui.Box().Style(s.Width(32), s.NoShrink(true))
						ui.Text(L.LibColTitle()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0))
						ui.Text(L.WorkStudio()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(140), s.NoShrink(true))
						ui.Text(L.LibColFormat()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(180), s.NoShrink(true))
						ui.Text(L.WorkRating()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(90), s.NoShrink(true))
						ui.Box().Style(s.Width(28), s.NoShrink(true))
					})
					for _, it := range a.catalogPage.Items {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
						a.workListRow("lib-row-"+string(it.MediaID), it)
					}
				})
			})

			// Multi-select bulk action bar
			if len(a.librarySelected) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
					ui.Row().Key("lib-bulkbar").Style(
						s.Padding(8, 12, 8, 16), s.Radius(radiusDlg),
						s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.borderStrong),
						s.Shadow(paneShadow), s.Align(s.Center), s.Gap(8), s.Wrap(true),
					).Children(func() {
						ui.Text(L.LibBulkSelected(strconv.Itoa(len(a.librarySelected)))).Style(
							s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.PaddingRight(4),
						)
						ui.Box().Style(s.Width(1), s.Height(18), s.Background(p.border))
						btn(p, btnOpts{
							key:      "lib-bulk-fetch",
							icon:     icGlobe,
							label:    L.LibBulkFetch(),
							variant:  btnPrimary,
							small:    true,
							disabled: len(a.libraries) == 0 || sp.Active || a.node == nil,
							onClick:  func() { a.runBulkFetch() },
						})
						btn(p, btnOpts{
							key:      "lib-bulk-merge",
							icon:     icMerge,
							label:    L.LibBulkMerge(),
							variant:  btnDefault,
							small:    true,
							disabled: len(a.librarySelected) < 2 || sp.Active || a.node == nil,
							onClick:  func() { a.runBulkMerge() },
						})
						btn(p, btnOpts{
							key:      "lib-bulk-sync",
							icon:     icSync,
							label:    L.LibBulkBackup(),
							variant:  btnDefault,
							small:    true,
							disabled: !hasPeers,
							onClick: a.act(func() {
								ids := make([]identity.MediaID, 0, len(a.librarySelected))
								for id := range a.librarySelected {
									ids = append(ids, id)
								}
								a.librarySelected = map[identity.MediaID]bool{}
								a.bkEditRuleID = ""
								a.bkMode = storage.BackupRuleBased
								a.bkManualIDs = ids
								a.backupFormOpen = true
								a.navigateTo(pageBackup)
							}),
						})
						clr := btn(p, btnOpts{
							key:     "lib-bulk-clear",
							icon:    icClose,
							variant: btnGhost,
							small:   true,
							onClick: a.act(func() { a.librarySelected = map[identity.MediaID]bool{} }),
						})
						clr.Label(L.ActionClearSelection()).Tooltip(L.ActionClearSelection())
					})
				})
			}

			// Pagination controls.
			if a.catalogPage.Size > 0 && a.catalogPage.Total > a.catalogPage.Size {
				totalPages := (a.catalogPage.Total + a.catalogPage.Size - 1) / a.catalogPage.Size
				cur := max(a.libraryPageNum, 1)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					btn(p, btnOpts{
						key:      "lib-prev",
						icon:     icArrowLeft,
						label:    L.ActionPrevPage(),
						variant:  btnDefault,
						small:    true,
						disabled: cur <= 1,
						onClick: func() {
							a.libraryPageNum = cur - 1
							a.changed()
							a.refreshResults()
						},
					})
					ui.Text(L.PageIndicator(cur, totalPages)).Style(s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Padding(0, 6))
					btn(p, btnOpts{
						key:       "lib-next",
						trailIcon: icArrowRight,
						label:     L.ActionNextPage(),
						variant:   btnDefault,
						small:     true,
						disabled:  cur >= totalPages,
						onClick: func() {
							a.libraryPageNum = cur + 1
							a.changed()
							a.refreshResults()
						},
					})
				})
			}
		})
	})
}

func (a *App) renderViewModeSeg(p *palette) {
	a.renderViewModeSegFor(p, "lib", a.libraryGrid, a.setLibraryGrid)
}

// renderViewModeSegFor renders the Grid / List icon segmented control shared by
// Library, Favorites, and History pane headers.
func (a *App) renderViewModeSegFor(p *palette, prefix string, isGrid bool, onToggle func(bool)) {
	ui.Row().Key(prefix+"-view-seg").Style(
		s.Padding(2), s.Gap(1), s.Radius(radiusCtl),
		s.Background(p.surface2), s.BorderWidth(1), s.BorderColor(p.border),
		s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		makeItem := func(key string, ic *ui.SVG, label string, active bool, grid bool) {
			bg, fg := s.Transparent, p.muted
			if active {
				bg, fg = p.segOn, p.text
			}
			el := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
				s.Width(28), s.Height(24), s.Radius(6), s.Background(bg),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			)
			if active {
				el.Style(s.Shadow(segOnShadow))
			} else {
				el.Style(s.Hover(s.Background(p.hover)))
			}
			el.Children(func() {
				ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(fg))
			}).OnClick(func() {
				a.touchActivity()
				onToggle(grid)
			})
		}
		makeItem(prefix+"-view-grid", icGrid, L.ViewGrid(), isGrid, true)
		makeItem(prefix+"-view-list", icList, L.ViewList(), !isGrid, false)
	})
}

// renderPagePager renders centered Previous / Page X of Y / Next controls when
// total exceeds size.
func (a *App) renderPagePager(p *palette, prefix string, curPage, total, size int, onPage func(int)) {
	if size <= 0 || total <= size {
		return
	}
	totalPages := (total + size - 1) / size
	cur := max(curPage, 1)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		btn(p, btnOpts{
			key:      prefix + "-prev",
			icon:     icArrowLeft,
			label:    L.ActionPrevPage(),
			variant:  btnDefault,
			small:    true,
			disabled: cur <= 1,
			onClick:  func() { onPage(cur - 1) },
		})
		ui.Text(L.PageIndicator(cur, totalPages)).Style(s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Padding(0, 6))
		btn(p, btnOpts{
			key:       prefix + "-next",
			trailIcon: icArrowRight,
			label:     L.ActionNextPage(),
			variant:   btnDefault,
			small:     true,
			disabled:  cur >= totalPages,
			onClick:   func() { onPage(cur + 1) },
		})
	})
}

func (a *App) renderInlineScanBar(p *palette, key string, sp scanProgress) {
	libName := a.libraryNameByID(identity.LibraryID(sp.LibraryID))
	if libName == "" {
		libName = L.NavLibrary()
	}
	title := L.ScanRunningTitle(libName)
	if strings.TrimSpace(sp.Title) != "" {
		title = sp.Title
	}
	sub := L.ScanItemsAppearHint()
	countText := ""
	if sp.ProgressPct >= 0 {
		countText = strconv.Itoa(min(sp.ProgressPct, 100)) + "%"
	}
	var onCancel func()
	if sp.TaskID != "" && a.node != nil {
		tid := sp.TaskID
		onCancel = func() { a.cancelScanTask(tid) }
	}
	scanBar(p, key, title, sub, countText, float64(sp.ProgressPct), func() {
		a.navigateTo(pageTasks)
	}, onCancel)
}

func (a *App) renderFirstScanEmpty(p *palette, key string, sp scanProgress) {
	libName := a.libraryNameByID(identity.LibraryID(sp.LibraryID))
	if libName == "" {
		libName = L.NavLibrary()
	}
	ui.Column().Key(key).Style(
		s.Width(s.Fill), s.Padding(36, 24), s.Gap(10),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(radiusCard), s.Background(p.surface),
		s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(p.borderStrong),
	).Children(func() {
		ui.Spinner().Style(s.Width(24), s.Height(24), s.TextColor(p.accent))
		ui.Text(L.ScanFirstRunTitle(libName)).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(p.text), s.TextAlign(s.Center))
		ui.Text(L.ScanFirstRunBody()).Style(s.FontSize(13), s.TextColor(p.muted), s.TextAlign(s.Center), s.MaxWidth(400))
		if sp.ProgressPct >= 0 {
			pct := max(0, min(100, sp.ProgressPct))
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.PaddingTop(4)).Children(func() {
				ui.Meter(float64(pct), 0, 100, &ui.MeterLevels{NormalColor: p.accent}).Label(L.ScanFirstRunTitle(libName)).Style(
					s.Width(220), s.Height(5), s.Radius(3), s.Background(p.tileBg),
				)
				ui.Text(strconv.Itoa(pct)+"%").Style(s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted))
			})
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.PaddingTop(6)).Children(func() {
			btn(p, btnOpts{
				key:     key + "-tasks",
				label:   L.ScanViewInTasks(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.navigateTo(pageTasks) },
			})
			if sp.TaskID != "" && a.node != nil {
				tid := sp.TaskID
				btn(p, btnOpts{
					key:     key + "-cancel",
					label:   L.ActionCancel(),
					variant: btnGhost,
					small:   true,
					onClick: func() { a.cancelScanTask(tid) },
				})
			}
		})
	})
}

func renderLegendDot(fill, ring s.Color, label string, labelCol s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
		dotStyle := []s.Attr{s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true)}
		if fill != s.Transparent {
			dotStyle = append(dotStyle, s.Background(fill))
		}
		if ring != s.Transparent {
			dotStyle = append(dotStyle, s.BorderWidth(1.5), s.BorderColor(ring))
		}
		ui.Box().Style(dotStyle...)
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(labelCol), s.NoWrap(true))
	})
}

func (a *App) scanSingleLibrary(libID identity.LibraryID) {
	if a.node == nil || a.scanning || libID == "" {
		return
	}
	a.scanning = true
	a.scanErr = ""
	a.changed()
	a.tray.refresh()
	a.async(func() {
		rep, err := a.node.ScanLibrary(a.ctx, libID)
		a.laterQuiet(func() {
			a.scanning = false
			if err != nil {
				a.scanErr = uiErr(err)
			} else {
				r := rep
				a.lastScan = &r
			}
			a.changed()
			a.Refresh()
		})
	})
}

func (a *App) cancelScanTask(taskID string) {
	if a.node == nil || taskID == "" {
		return
	}
	a.async(func() {
		_ = a.node.CancelTask(a.ctx, taskID)
	})
}

func (a *App) libraryNameByID(id identity.LibraryID) string {
	for _, l := range a.libraries {
		if l.LibraryID == id {
			return l.Name
		}
	}
	return ""
}

func syncedLibraryIDSet(libs []storage.Library, rules []storage.BackupRule) map[identity.LibraryID]bool {
	out := map[identity.LibraryID]bool{}
	for _, l := range libs {
		if strings.TrimSpace(l.SyncGroupID) != "" {
			out[l.LibraryID] = true
		}
	}
	for _, r := range rules {
		if r.Enabled && r.LibraryID != "" {
			out[r.LibraryID] = true
		}
	}
	return out
}

func syncedLibraryCount(libs []storage.Library, rules []storage.BackupRule) int {
	return len(syncedLibraryIDSet(libs, rules))
}

func optimizerSavingsSummary(jobs []storage.OptimizerJob) (savedBytes int64, count int) {
	for _, j := range jobs {
		if j.Stage != "completed" && j.Stage != "committed" {
			continue
		}
		if j.OrigBytes > 0 && j.OutBytes > 0 && j.OrigBytes > j.OutBytes {
			savedBytes += j.OrigBytes - j.OutBytes
			count++
		}
	}
	return savedBytes, count
}

func (a *App) scopePill(key, scope string, nodeID identity.NodeID, label string) {
	p := a.pal()
	active := a.libraryScope == scope && a.libraryNodeID == nodeID
	bg, fg, brd := p.surface, p.text, p.border
	if active {
		bg, fg, brd = p.tint, p.accentText, p.tintBorder
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(28), s.Padding(0, 10), s.Radius(999), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
	}).OnClick(func() {
		a.libraryScope = scope
		a.libraryNodeID = nodeID
		if nodeID != "" {
			a.libraryFilterID = ""
			a.activeFilter = storage.WorkFilter{}
			a.activeFilterLabel = ""
			pst := a.getPagesState()
			pst.clearFilterLabels()
			pst.closeFilterPopovers(nil)
		}
		a.libraryPageNum = 1
		a.changed()
		a.refreshResults()
	})
}

func (a *App) hasActiveLibraryFacets() bool {
	f := a.activeFilter
	return a.libraryFilterID != "" || a.activeFilterLabel != "" ||
		f.StudioID != "" || f.PerformerID != "" || f.SeriesID != "" || f.TagID != "" || len(f.TagIDs) > 0
}

func (a *App) libraryScrollScope() string {
	f := a.activeFilter
	return fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s|%s|%s",
		a.libraryPageNum, a.libraryScope, a.libraryNodeID, a.libraryFilterID,
		f.StudioID, f.PerformerID, f.SeriesID, f.TagID, strings.Join(f.TagIDs, ","))
}

func (a *App) activeTagIDSet() map[string]bool {
	out := map[string]bool{}
	if strings.TrimSpace(a.activeFilter.TagID) != "" {
		out[a.activeFilter.TagID] = true
	}
	for _, id := range a.activeFilter.TagIDs {
		if strings.TrimSpace(id) != "" {
			out[id] = true
		}
	}
	return out
}

func (a *App) loadFacetEntities(kind, query string) {
	if a.node == nil {
		return
	}
	st := a.getPagesState()
	st.facetSeq[kind]++
	seq := st.facetSeq[kind]
	q := strings.TrimSpace(query)
	a.async(func() {
		items, _, err := a.node.ListEntities(a.ctx, kind, q, 48, 0)
		if err != nil {
			return
		}
		a.laterQuiet(func() {
			if st.facetSeq[kind] != seq {
				return
			}
			st.facetItems[kind] = items
			st.facetLoaded[kind] = true
			a.changed()
		})
	})
}

func (a *App) filterDropdownPill(p *palette, key string, ic *ui.SVG, label string, active bool, onClick func()) ui.Element {
	bg, fg, border := p.surface, p.text, p.border
	if active {
		bg, fg, border = p.tint, p.accentText, p.tintBorder
	}
	return ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(28), s.Padding(0, 10), s.Radius(999), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.NoShrink(true),
		s.MaxWidth(210), s.Hover(s.BorderColor(p.borderStrong)),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.MinWidth(0)).Children(func() {
			if ic != nil {
				ui.Icon(ic).Style(s.Width(13), s.Height(13), s.TextColor(fg), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			ui.Icon(icChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(p.muted), s.NoShrink(true))
		})
	}).OnClick(onClick)
}

// facetFilterTarget binds the shared toolbar and secondary facet filter row to
// one page's independent filter state (Library, Favorites, or History).
type facetFilterTarget struct {
	prefix        string
	scopeKeyPref  string
	search        *ui.Signal[string]
	scope         *string
	nodeID        *identity.NodeID
	libraryID     *identity.LibraryID
	playable      *bool
	av1           *bool
	filter        *storage.WorkFilter
	studioLabel   *string
	perfLabel     *string
	seriesLabel   *string
	tagLabels     *map[string]string
	pageNum       *int
	libPopOpen    *ui.Signal[bool]
	studioPopOpen *ui.Signal[bool]
	perfPopOpen   *ui.Signal[bool]
	seriesPopOpen *ui.Signal[bool]
	tagPopOpen    *ui.Signal[bool]
	studioSearch  *ui.Signal[string]
	perfSearch    *ui.Signal[string]
	seriesSearch  *ui.Signal[string]
	tagSearch     *ui.Signal[string]
	hasFacets     func() bool
	clearFacets   func()
	onFacetEdit   func()
}

func (t *facetFilterTarget) activeTagIDSet() map[string]bool {
	out := map[string]bool{}
	if strings.TrimSpace(t.filter.TagID) != "" {
		out[t.filter.TagID] = true
	}
	for _, id := range t.filter.TagIDs {
		if strings.TrimSpace(id) != "" {
			out[id] = true
		}
	}
	return out
}

func (a *App) libraryFilterTarget(st *pagesViewState) *facetFilterTarget {
	return &facetFilterTarget{
		prefix:        "lib",
		scopeKeyPref:  "sc",
		search:        a.searchInput,
		scope:         &a.libraryScope,
		nodeID:        &a.libraryNodeID,
		libraryID:     &a.libraryFilterID,
		playable:      &a.libraryPlayableOnly,
		av1:           &a.libraryAV1Only,
		filter:        &a.activeFilter,
		studioLabel:   &st.studioLabel,
		perfLabel:     &st.perfLabel,
		seriesLabel:   &st.seriesLabel,
		tagLabels:     &st.tagLabels,
		pageNum:       &a.libraryPageNum,
		libPopOpen:    st.libPopOpen,
		studioPopOpen: st.studioPopOpen,
		perfPopOpen:   st.perfPopOpen,
		seriesPopOpen: st.seriesPopOpen,
		tagPopOpen:    st.tagPopOpen,
		studioSearch:  st.studioSearch,
		perfSearch:    st.perfSearch,
		seriesSearch:  st.seriesSearch,
		tagSearch:     st.tagSearch,
		hasFacets:     a.hasActiveLibraryFacets,
		clearFacets:   a.clearLibraryFilter,
		onFacetEdit:   func() { a.activeFilterLabel = "" },
	}
}

func (a *App) pageFilterTarget(st *pagesViewState, prefix string, fs *pageFilterState, clearExtra func(), hasExtra func() bool) *facetFilterTarget {
	return &facetFilterTarget{
		prefix:        prefix,
		scopeKeyPref:  prefix + "-sc",
		search:        fs.search,
		scope:         &fs.scope,
		nodeID:        &fs.nodeID,
		libraryID:     &fs.libraryID,
		playable:      &fs.playableOnly,
		av1:           &fs.av1Only,
		filter:        &fs.filter,
		studioLabel:   &fs.studioLabel,
		perfLabel:     &fs.perfLabel,
		seriesLabel:   &fs.seriesLabel,
		tagLabels:     &fs.tagLabels,
		pageNum:       &fs.pageNum,
		libPopOpen:    fs.libPopOpen,
		studioPopOpen: fs.studioPopOpen,
		perfPopOpen:   fs.perfPopOpen,
		seriesPopOpen: fs.seriesPopOpen,
		tagPopOpen:    fs.tagPopOpen,
		studioSearch:  fs.studioSearch,
		perfSearch:    fs.perfSearch,
		seriesSearch:  fs.seriesSearch,
		tagSearch:     fs.tagSearch,
		hasFacets: func() bool {
			return fs.hasFacets() || (hasExtra != nil && hasExtra())
		},
		clearFacets: func() {
			fs.clearFacets()
			if clearExtra != nil {
				clearExtra()
			}
			st.closeFilterPopovers(nil)
			fs.pageNum = 1
			a.changed()
			a.refreshResults()
		},
	}
}

// renderWorkScopeToolbar renders the Library-style primary filter toolbar
// (search, All/Local/Remote scope, paired peer pills, Playable, and AV1).
func (a *App) renderWorkScopeToolbar(p *palette, st *pagesViewState, t *facetFilterTarget, extraTrail func()) {
	hasPeers := a.hasCatalogFilterPeers(*t.nodeID)
	ui.Row().Key(t.prefix+"-toolbar").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		a.deskSearchBar(t.prefix+"-search", t.search, L.LibSearchPlaceholder(), func() {
			*t.pageNum = 1
			a.changed()
			a.refreshResults()
		})
		setScope := func(scope string) func() {
			return func() {
				*t.scope = scope
				*t.nodeID = ""
				if scope == "remote" {
					*t.libraryID = ""
					*t.filter = storage.WorkFilter{}
					*t.studioLabel = ""
					*t.perfLabel = ""
					*t.seriesLabel = ""
					*t.tagLabels = map[string]string{}
					if t.onFacetEdit != nil {
						t.onFacetEdit()
					}
					st.closeFilterPopovers(nil)
				}
				*t.pageNum = 1
				a.changed()
				a.refreshResults()
			}
		}
		segControl(p, t.prefix+"-scope-seg", []segOpt{
			{key: t.scopeKeyPref + "-all", label: L.ScopeAll(), active: *t.scope == "all" && *t.nodeID == "", onClick: setScope("all")},
			{key: t.scopeKeyPref + "-loc", label: L.ScopeLocal(), active: *t.scope == "local" && *t.nodeID == "", onClick: setScope("local")},
			{key: t.scopeKeyPref + "-rem", label: L.ScopeRemote(), active: *t.scope == "remote" && *t.nodeID == "", disabled: !hasPeers, onClick: setScope("remote")},
		})
		for _, pr := range a.peerOverview.Paired {
			if !showPeerInCatalogFilter(pr, *t.nodeID) {
				continue
			}
			peerID := pr.NodeID
			lbl := pr.DisplayName
			if pr.SyncedWorks > 0 {
				lbl = fmt.Sprintf("%s (%d)", pr.DisplayName, pr.SyncedWorks)
			}
			active := *t.scope == "all" && *t.nodeID == peerID
			bg, fg, brd := p.surface, p.text, p.border
			if active {
				bg, fg, brd = p.tint, p.accentText, p.tintBorder
			}
			ui.ButtonBase().Key(t.scopeKeyPref+"-peer-"+string(peerID)).Label(lbl).Style(
				s.Height(28), s.Padding(0, 10), s.Radius(999), s.Background(bg),
				s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Text(lbl).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
			}).OnClick(func() {
				*t.scope = "all"
				*t.nodeID = peerID
				*t.libraryID = ""
				*t.filter = storage.WorkFilter{}
				*t.studioLabel = ""
				*t.perfLabel = ""
				*t.seriesLabel = ""
				*t.tagLabels = map[string]string{}
				if t.onFacetEdit != nil {
					t.onFacetEdit()
				}
				st.closeFilterPopovers(nil)
				*t.pageNum = 1
				a.changed()
				a.refreshResults()
			})
		}
		a.facetChip(t.prefix+"-flt-play", L.LibFilterPlayable(), *t.playable, func() {
			*t.playable = !*t.playable
			if t.prefix == "lib" && *t.playable {
				a.libraryMissingOnly = false
			}
			*t.pageNum = 1
			a.changed()
			a.refreshResults()
		})
		a.facetChip(t.prefix+"-flt-av1", L.LibFilterAV1(), *t.av1, func() {
			*t.av1 = !*t.av1
			*t.pageNum = 1
			a.changed()
			a.refreshResults()
		})
		if extraTrail != nil {
			extraTrail()
		}
	})
}

func (a *App) renderLibraryFilterRow(p *palette) {
	st := a.getPagesState()
	a.renderFacetFilterRow(p, st, a.libraryFilterTarget(st))
}

func (a *App) renderFacetFilterRow(p *palette, st *pagesViewState, t *facetFilterTarget) {
	ui.Row().Key(t.prefix+"-filters").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if st.facetsOpen == nil {
			st.facetsOpen = map[string]bool{}
		}
		open := st.facetsOpen[t.prefix]
		count := t.facetCount()
		label := L.LibFilters()
		if count > 0 {
			label += " · " + strconv.Itoa(count)
		}
		a.filterDropdownPill(p, t.prefix+"-toggle-filters", icSliders, label, open || count > 0, a.act(func() { st.closeFilterPopovers(nil); st.facetsOpen[t.prefix] = !open })).Expanded(open)
		if !open && !t.hasFacets() {
			return
		}
		if len(a.libraries) > 0 && (open || *t.libraryID != "") {
			a.renderLibraryPickerPopoverFor(p, st, t)
		}
		if a.node != nil || t.hasFacets() {
			if open || t.filter.StudioID != "" {
				a.renderEntityFilterPopoverFor(p, st, t, storage.EntityStudio, icBuilding, L.WorkStudio(), t.studioPopOpen, t.studioSearch, false)
			}
			if open || t.filter.PerformerID != "" {
				a.renderEntityFilterPopoverFor(p, st, t, storage.EntityPerformer, icUser, L.WorkPerformers(), t.perfPopOpen, t.perfSearch, false)
			}
			if open || t.filter.SeriesID != "" {
				a.renderEntityFilterPopoverFor(p, st, t, storage.EntitySeries, icLayers, L.WorkSeries(), t.seriesPopOpen, t.seriesSearch, false)
			}
			if open || len(t.activeTagIDSet()) > 0 {
				a.renderEntityFilterPopoverFor(p, st, t, storage.EntityTag, icTag, L.WorkTags(), t.tagPopOpen, t.tagSearch, true)
			}
		}
		if t.hasFacets() {
			btn(p, btnOpts{
				key:     t.prefix + "-clear-filter",
				icon:    icClose,
				label:   L.ActionClearFilter(),
				variant: btnGhost,
				small:   true,
				onClick: func() { t.clearFacets() },
			})
		}
	})
}

func (a *App) renderLibraryPickerPopoverFor(p *palette, st *pagesViewState, t *facetFilterTarget) {
	label := L.ScopeAllLibraries()
	active := *t.libraryID != ""
	if active {
		if nm := a.libraryNameByID(*t.libraryID); nm != "" {
			label = nm
		}
	}
	anchorKey := t.prefix + "-flt-lib"
	anchor := a.filterDropdownPill(p, anchorKey, icFolder, label, active, func() {
		next := !t.libPopOpen.Peek()
		st.closeFilterPopovers(t.libPopOpen)
		t.libPopOpen.Set(next)
	})
	ui.PopoverBase(anchor, t.libPopOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(248), s.Padding(6), s.Radius(radiusCard),
			s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.borderStrong),
			s.Shadow(sheetShadow),
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			makeRow := func(key, text string, selected bool, onPick func()) {
				bg := s.Transparent
				if selected {
					bg = p.tint
				}
				ui.ButtonBase().Key(key).Label(text).Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Radius(radiusCtl),
					s.Background(bg), s.Hover(s.Background(p.hover)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(text).Style(s.FontSize(12.5), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
						if selected {
							ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText), s.NoShrink(true))
						}
					})
				}).OnClick(onPick)
			}
			makeRow(anchorKey+"-all", L.ScopeAllLibraries(), *t.libraryID == "", func() {
				t.libPopOpen.Set(false)
				*t.libraryID = ""
				*t.pageNum = 1
				a.changed()
				a.refreshResults()
			})
			a.scrollView(anchorKey+"-list").Style(s.Width(s.Fill), s.MaxHeight(240)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for _, lib := range a.libraries {
						lid := lib.LibraryID
						makeRow(anchorKey+"-"+string(lid), lib.Name, *t.libraryID == lid, func() {
							t.libPopOpen.Set(false)
							*t.libraryID = lid
							*t.scope = "all"
							*t.nodeID = ""
							*t.pageNum = 1
							a.changed()
							a.refreshResults()
						})
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func (a *App) renderEntityFilterPopoverFor(p *palette, st *pagesViewState, t *facetFilterTarget, kind string, ic *ui.SVG, baseLabel string, openSig *ui.Signal[bool], searchSig *ui.Signal[string], multi bool) {
	label := baseLabel
	active := false
	tagSet := map[string]bool{}
	switch kind {
	case storage.EntityStudio:
		if t.filter.StudioID != "" {
			active = true
			if *t.studioLabel != "" {
				label = *t.studioLabel
			}
		}
	case storage.EntityPerformer:
		if t.filter.PerformerID != "" {
			active = true
			if *t.perfLabel != "" {
				label = *t.perfLabel
			}
		}
	case storage.EntitySeries:
		if t.filter.SeriesID != "" {
			active = true
			if *t.seriesLabel != "" {
				label = *t.seriesLabel
			}
		}
	case storage.EntityTag:
		tagSet = t.activeTagIDSet()
		if len(tagSet) == 1 {
			active = true
			for tid := range tagSet {
				if nm := (*t.tagLabels)[tid]; nm != "" {
					label = nm
				}
			}
		} else if len(tagSet) > 1 {
			active = true
			label = L.LibFilterTagsCount(len(tagSet))
		}
	}
	anchorKey := t.prefix + "-flt-" + kind
	anchor := a.filterDropdownPill(p, anchorKey, ic, label, active, func() {
		next := !openSig.Peek()
		st.closeFilterPopovers(openSig)
		openSig.Set(next)
		if next {
			a.loadFacetEntities(kind, searchSig.Peek())
		}
	})
	ui.PopoverBase(anchor, openSig, func(panel ui.Element) {
		panel.Style(
			s.Width(268), s.Padding(8), s.Radius(radiusCard),
			s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.borderStrong),
			s.Shadow(sheetShadow),
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.TextInput(searchSig).Placeholder(L.ExploreSearchPlaceholder()).Search().Key(anchorKey+"-search").Style(
				s.Width(s.Fill), s.Height(30), s.FontSize(12.5),
			).OnChange(func() {
				a.loadFacetEntities(kind, searchSig.Peek())
			})
			allSelected := !active
			allBg := s.Transparent
			if allSelected {
				allBg = p.tint
			}
			ui.ButtonBase().Key(anchorKey+"-all").Label(L.ScopeAll()).Style(
				s.Width(s.Fill), s.Padding(6, 8), s.Radius(radiusCtl),
				s.Background(allBg), s.Hover(s.Background(p.hover)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(L.ScopeAll()).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
					if allSelected {
						ui.Icon(icCheck).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText), s.NoShrink(true))
					}
				})
			}).OnClick(func() {
				switch kind {
				case storage.EntityStudio:
					t.filter.StudioID = ""
					*t.studioLabel = ""
				case storage.EntityPerformer:
					t.filter.PerformerID = ""
					*t.perfLabel = ""
				case storage.EntitySeries:
					t.filter.SeriesID = ""
					*t.seriesLabel = ""
				case storage.EntityTag:
					t.filter.TagID = ""
					t.filter.TagIDs = nil
					*t.tagLabels = map[string]string{}
				}
				if t.onFacetEdit != nil {
					t.onFacetEdit()
				}
				*t.pageNum = 1
				if !multi {
					openSig.Set(false)
				}
				a.changed()
				a.refreshResults()
			})
			items := st.facetItems[kind]
			a.scrollView(anchorKey+"-list").Style(s.Width(s.Fill), s.MaxHeight(240)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					if !st.facetLoaded[kind] && len(items) == 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(12), s.Justify(s.Center)).Children(func() {
							ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(p.accent))
						})
						return
					}
					if len(items) == 0 {
						ui.Text(L.ExploreEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Padding(10, 8))
						return
					}
					for _, ent := range items {
						it := ent
						selected := false
						switch kind {
						case storage.EntityStudio:
							selected = t.filter.StudioID == it.ID
						case storage.EntityPerformer:
							selected = t.filter.PerformerID == it.ID
						case storage.EntitySeries:
							selected = t.filter.SeriesID == it.ID
						case storage.EntityTag:
							selected = tagSet[it.ID]
						}
						bg := s.Transparent
						if selected {
							bg = p.tint
						}
						ui.ButtonBase().Key(anchorKey+"-"+it.ID).Label(it.Name).Style(
							s.Width(s.Fill), s.Padding(6, 8), s.Radius(radiusCtl),
							s.Background(bg), s.Hover(s.Background(p.hover)),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								if kind == storage.EntityPerformer {
									a.deskAvatarCircle(it.Name, it.AvatarAsset, 20)
								}
								ui.Text(it.Name).Style(s.FontSize(12.5), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
								ui.Text(strconv.Itoa(it.WorkCount)).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.faint), s.NoShrink(true))
								if selected {
									ui.Icon(icCheck).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText), s.NoShrink(true))
								}
							})
						}).OnClick(func() {
							switch kind {
							case storage.EntityStudio:
								if t.filter.StudioID == it.ID {
									t.filter.StudioID = ""
									*t.studioLabel = ""
								} else {
									t.filter.StudioID = it.ID
									*t.studioLabel = it.Name
								}
							case storage.EntityPerformer:
								if t.filter.PerformerID == it.ID {
									t.filter.PerformerID = ""
									*t.perfLabel = ""
								} else {
									t.filter.PerformerID = it.ID
									*t.perfLabel = it.Name
								}
							case storage.EntitySeries:
								if t.filter.SeriesID == it.ID {
									t.filter.SeriesID = ""
									*t.seriesLabel = ""
								} else {
									t.filter.SeriesID = it.ID
									*t.seriesLabel = it.Name
								}
							case storage.EntityTag:
								curSet := t.activeTagIDSet()
								if *t.tagLabels == nil {
									*t.tagLabels = map[string]string{}
								}
								if curSet[it.ID] {
									delete(curSet, it.ID)
									delete(*t.tagLabels, it.ID)
								} else {
									curSet[it.ID] = true
									(*t.tagLabels)[it.ID] = it.Name
								}
								nextIDs := make([]string, 0, len(curSet))
								for tid := range curSet {
									nextIDs = append(nextIDs, tid)
								}
								sort.Strings(nextIDs)
								t.filter.TagID = ""
								t.filter.TagIDs = nextIDs
							}
							if t.onFacetEdit != nil {
								t.onFacetEdit()
							}
							*t.scope = "all"
							*t.nodeID = ""
							*t.pageNum = 1
							if !multi {
								openSig.Set(false)
							}
							a.changed()
							a.refreshResults()
						})
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func (a *App) facetChip(key, label string, active bool, onClick func()) {
	p := a.pal()
	bg, fg, border := p.surface, p.text, p.border
	if active {
		bg, fg, border = p.tint, p.accentText, p.tintBorder
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(28), s.Padding(0, 10), s.Radius(999), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.NoShrink(true),
		s.Hover(s.BorderColor(p.borderStrong)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
	}).OnClick(onClick)
}

func catalogOfflineBadge(reason string) (string, string) {
	switch reason {
	case core.UnavailableReasonMissing:
		return L.BadgeMissing(), "danger"
	case core.UnavailableReasonLibraryOffline:
		return L.BadgeLibraryOffline(), "warn"
	default:
		return L.BadgeOffline(), "warn"
	}
}

func formatPruneMissingNotice(res core.PruneMissingFilesResult) string {
	var parts []string
	if res.RemovedCount > 0 {
		parts = append(parts, L.LibPruneMissingDone(res.RemovedCount))
	}
	if res.RestoredCount > 0 {
		parts = append(parts, L.LibPruneMissingRestored(res.RestoredCount))
	}
	if res.SkippedOfflineRootCount > 0 {
		parts = append(parts, L.LibOfflineRootCount(res.SkippedOfflineRootCount))
	}
	if len(parts) == 0 {
		return L.LibPruneMissingNone()
	}
	return strings.Join(parts, " · ")
}

func (a *App) runPruneMissingFiles(libID identity.LibraryID, fileIDs []identity.FileID, fromSettings bool) {
	if a.node == nil || a.libraryPruneBusy {
		return
	}
	a.libraryPruneBusy = true
	a.changed()
	prevMissing := a.offlineSummary.MissingFileCount
	singleRemoved := identity.FileID("")
	if len(fileIDs) == 1 {
		singleRemoved = fileIDs[0]
	}
	a.async(func() {
		res, err := a.node.PruneMissingFiles(a.ctx, libID, fileIDs)
		a.laterQuiet(func() {
			a.libraryPruneBusy = false
			a.libraryPruneConfirm = false
			st := a.getSettingsState()
			st.confirmPruneID = ""
			if err != nil {
				msg := uiErr(err)
				if fromSettings {
					st.libErr = msg
				} else {
					a.libraryBulkNotice = msg
				}
			} else {
				if res.RemovedCount > 0 || res.RestoredCount > 0 {
					a.organizePlan = nil
				}
				msg := formatPruneMissingNotice(res)
				if fromSettings {
					st.libErr = ""
					st.libNotice = msg
				} else {
					a.libraryBulkNotice = msg
				}
				if a.libraryMissingOnly && prevMissing > 0 && res.RemovedCount+res.RestoredCount >= prevMissing {
					a.libraryMissingOnly = false
				}
				if singleRemoved != "" && res.RemovedCount > 0 && a.page == pageWorkDetail && a.workDetail != nil {
					remainLocal := 0
					for _, f := range a.workDetail.Files {
						if f.FileID != singleRemoved {
							remainLocal++
						}
					}
					if remainLocal == 0 && len(a.workDetailSources) == 0 && len(a.workDetailOfflinePeers) == 0 {
						a.selectedWork = ""
						a.workDetail = nil
						a.popRoute()
						return
					}
				}
			}
			a.changed()
			a.Refresh()
		})
	})
}

// runBulkFetch creates one task per local library so related works share an undo batch
// and can wait for the same verification request together.
func (a *App) runBulkFetch() {
	if a.node == nil || len(a.librarySelected) == 0 {
		return
	}
	ids := make([]identity.MediaID, 0, len(a.librarySelected))
	st := a.getManageState()
	for id := range a.librarySelected {
		if st.workFetchBusy[id] {
			continue
		}
		st.workFetchBusy[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return
	}
	preferred := a.libraryFilterID
	if preferred == "" {
		preferred = a.selectedLibraryID
	}
	a.librarySelected = map[identity.MediaID]bool{}
	a.libraryBulkNotice = L.LibFetchingCount(strconv.Itoa(len(ids)))
	a.changed()
	a.async(func() {
		groups := map[identity.LibraryID][]identity.MediaID{}
		var order []identity.LibraryID
		var failure error
		for _, mid := range ids {
			files, err := a.node.Store().ListMediaFiles(a.ctx, mid)
			if err != nil {
				failure = err
				break
			}
			if len(files) == 0 {
				continue
			}
			libID := files[0].LibraryID
			for _, f := range files {
				if f.LibraryID == preferred {
					libID = preferred
					break
				}
			}
			if len(groups[libID]) == 0 {
				order = append(order, libID)
			}
			groups[libID] = append(groups[libID], mid)
		}
		updated := 0
		for _, libID := range order {
			if failure != nil {
				break
			}
			rep, err := a.node.RunFetchIDsWithOptions(a.ctx, libID, groups[libID], fetch.FetchOptions{Mode: fetch.ModeFillMissing, DownloadMedia: true})
			updated += rep.UpdatedWorks
			if err != nil {
				failure = err
			}
		}
		a.later(func() {
			for _, id := range ids {
				delete(st.workFetchBusy, id)
			}
			a.libraryBulkNotice = L.LibFetchedCount(strconv.Itoa(len(ids)), strconv.Itoa(updated))
			if failure != nil {
				a.libraryBulkNotice = uiErr(failure)
			}
			a.Refresh()
		})
	})
}

func (a *App) runBulkMerge() {
	if a.node == nil || len(a.librarySelected) < 2 {
		return
	}
	ids := make([]identity.MediaID, 0, len(a.librarySelected))
	for id := range a.librarySelected {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	target := ids[0]
	for _, it := range a.catalogPage.Items {
		if !a.librarySelected[it.MediaID] {
			continue
		}
		if strings.TrimSpace(it.Code) != "" {
			target = it.MediaID
			break
		}
	}
	if a.selectedWork != "" && a.librarySelected[a.selectedWork] {
		a.selectedWork = target
	}
	count := len(ids)
	a.librarySelected = map[identity.MediaID]bool{}
	a.changed()
	a.async(func() {
		finalID, err := a.node.MergeWorks(a.ctx, target, ids)
		a.later(func() {
			if err != nil {
				a.libraryBulkNotice = uiErr(err)
			} else {
				a.libraryBulkNotice = L.LibBulkMerged(strconv.Itoa(count))
				if a.selectedWork == target {
					a.selectedWork = finalID
				}
			}
			a.Refresh()
		})
	})
}

func (a *App) displayTitle(raw string) string {
	if a.prefs.PrivacyBlur {
		return L.PrivacyHiddenTitle()
	}
	return raw
}

func (a *App) renderPosterBox(p *palette, bmp *ui.Bitmap, tone s.Color, code string, w, h, radius float32, hasAV1, favored, offline bool, progFrac float32) {
	lbl := ""
	if offline {
		lbl = L.BadgeOffline()
	}
	a.renderPosterBoxLabeled(p, bmp, tone, code, w, h, radius, hasAV1, favored, lbl, false, progFrac)
}

func (a *App) renderPosterBoxLabeled(p *palette, bmp *ui.Bitmap, tone s.Color, code string, w, h, radius float32, hasAV1, favored bool, offlineLabel string, offlineDanger bool, progFrac float32) {
	effW := w
	var boxStyle []s.Attr
	if w <= 0 {
		effW = 158
		ratio := h
		if ratio <= 0 {
			ratio = 2.0 / 3.0
		}
		boxStyle = append(boxStyle, s.Width(s.Fill), s.AspectRatio(ratio))
	} else {
		boxStyle = append(boxStyle, s.Width(w), s.Height(h), s.NoShrink(true))
	}
	boxStyle = append(boxStyle,
		s.Radius(radius), s.Overflow(s.Clip),
		s.Background(tone.Alpha(0.24)), s.Justify(s.Center), s.Align(s.Center),
		s.BorderWidth(1), s.BorderColor(p.border),
	)
	box := ui.Box().Style(boxStyle...)
	if bmp == nil && !a.prefs.PrivacyBlur {
		topCol := tone.Alpha(0.46)
		botCol := tone.Alpha(0.18)
		if offlineLabel != "" {
			topCol = p.faint.Alpha(0.32)
			botCol = p.faint.Alpha(0.14)
		}
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.FillGradient(r, ui.LinearGradient{From: topCol, To: botCol, Angle: 160}, radius)
		})
	}
	box.Children(func() {
		if bmp != nil && !a.prefs.PrivacyBlur {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		} else if a.prefs.PrivacyBlur {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.surface2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icEyeOff).Style(s.Width(min(effW*0.36, 22)), s.Height(min(effW*0.36, 22)), s.TextColor(p.muted))
			})
		} else {
			if effW >= 90 {
				ui.Box().Style(s.Position(s.Absolute), s.Top(-20), s.Right(-18), s.Width(72), s.Height(72), s.Radius(36), s.Background(s.RGBA(255, 255, 255, 0.14)))
				ui.Box().Style(s.Position(s.Absolute), s.Bottom(-22), s.Left(-16), s.Width(64), s.Height(64), s.Radius(32), s.Background(s.RGBA(255, 255, 255, 0.10)))
			}
			ui.Icon(icFilm).Style(s.Width(min(effW*0.24, 22)), s.Height(min(effW*0.24, 22)), s.TextColor(tone))
			if code != "" && effW >= 100 && !a.prefs.PrivacyBlur {
				ui.Text(code).Style(
					s.Position(s.Absolute), s.Left(9), s.Right(9), s.Bottom(8),
					s.FontSize(11.5), s.FontWeight(700), s.FontFeatures("tnum"),
					s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"),
				)
			}
		}

		if (hasAV1 || offlineLabel != "") && effW >= 90 {
			ui.Row().Style(s.Position(s.Absolute), s.Top(6), s.Right(6), s.Gap(4)).Children(func() {
				if hasAV1 {
					ui.Text("AV1").Style(
						s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")),
						s.Background(s.RGBA(22, 163, 74, 0.88)), s.Padding(1, 5), s.Radius(5),
					)
				}
				if offlineLabel != "" {
					badgeBg := s.RGBA(12, 14, 20, 0.72)
					if offlineDanger {
						badgeBg = s.RGBA(220, 38, 38, 0.88)
					}
					ui.Text(offlineLabel).Style(
						s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")),
						s.Background(badgeBg), s.Padding(1, 5), s.Radius(5),
					)
				}
			})
		}

		if favored && effW >= 90 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(6), s.Right(6),
				s.Width(20), s.Height(20), s.Radius(10),
				s.Background(s.RGBA(12, 14, 20, 0.56)), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icHeartFilled).Style(s.Width(11), s.Height(11), s.TextColor(mobileFavRed))
			})
		}

		if progFrac > 0 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Height(3.5), s.Background(s.RGBA(0, 0, 0, 0.38)),
			).Children(func() {
				if w <= 0 {
					ui.Box().Style(s.Width(s.Percent(progFrac*100)), s.Height(3.5), s.Background(p.accent))
				} else {
					ui.Box().Style(s.Width(w*progFrac), s.Height(3.5), s.Background(p.accent))
				}
			})
		}
	})
}

func (a *App) workCard(key string, it core.CatalogSummary, _ int) {
	p := a.pal()
	code := strings.TrimSpace(it.Code)
	tone := m3PosterTone(posterToneKey(string(it.MediaID), it.Title, code))
	rawCaption := displayTitle(it.Title, code, L.WorkTitle())
	primary := code
	secondary := ""
	if primary == "" {
		primary = a.displayTitle(rawCaption)
	} else {
		secondary = a.displayTitle(it.Title)
	}
	offline := !it.LocalAvailable && it.OnlinePeerCount == 0
	bmp := a.coverBitmapForWork(it.MediaID, it.CoverAsset)
	mid := it.MediaID
	fetching := a.isWorkFetching(mid)

	ui.Column().Key(key+"-wrap").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
		row := ui.ButtonBase().Key(key).Label(primary).Style(
			s.Width(s.Fill), s.Padding(0), s.Radius(10),
			s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				offLabel := ""
				offDanger := false
				if offline {
					var offTone string
					offLabel, offTone = catalogOfflineBadge(it.OfflineReason)
					offDanger = offTone == "danger"
				}
				a.renderPosterBoxLabeled(p, bmp, tone, code, 0, 158.0/232.0, 10, it.HasAV1, it.Favored, offLabel, offDanger, 0)
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2, 0, 2), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(primary).Style(
							s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"),
							s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
						)
						ui.Row().Style(s.Align(s.Center), s.Gap(3), s.NoShrink(true)).Children(func() {
							if it.LocalAvailable {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.successDot))
							}
							if it.OnlinePeerCount > 0 {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
							}
							if offline {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1.5), s.BorderColor(p.faint))
							}
						})
					})
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
			})
		})
		a.routeRow(row, key, func() { a.openWork(mid) })
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 2, 2, 2), s.Align(s.Center), s.Gap(4)).Children(func() {
			sub := L.EditionsCount(it.EditionCount)
			if it.PartCount > 1 {
				if it.EditionCount <= 1 {
					sub = L.PartsCount(it.PartCount)
				} else {
					sub = sub + " · " + L.PartsCount(it.PartCount)
				}
			}
			if it.StudioName != "" && !a.prefs.PrivacyBlur {
				sub = it.StudioName + " · " + sub
			}
			if year := libraryYear(it.ReleaseDate); year != "" && !a.prefs.PrivacyBlur {
				sub = year + " · " + sub
			}
			ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			if it.LocalAvailable && a.node != nil && len(a.libraries) > 0 {
				tip := L.WorkFetchSingle()
				if fetching {
					tip = L.WorkFetching()
				}
				fb := ui.ButtonBase().Key(key+"-fetch").Label(tip).Tooltip(tip).Disabled(fetching).Style(
					s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)),
				).Children(func() {
					if fetching {
						ui.Spinner().Style(s.Width(11), s.Height(11), s.TextColor(p.accent))
					} else {
						ui.Icon(icGlobe).Style(s.Width(12), s.Height(12), s.TextColor(p.faint))
					}
				})
				fb.OnClick(func() { a.runQuickWorkFetch(it) })
			}
		})
	})
}

func (a *App) workListRow(key string, it core.CatalogSummary) {
	p := a.pal()
	checked := a.librarySelected[it.MediaID]
	code := strings.TrimSpace(it.Code)
	rawCaption := displayTitle(it.Title, code, L.WorkTitle())
	primary := code
	secondary := ""
	if primary == "" {
		primary = a.displayTitle(rawCaption)
	} else {
		secondary = a.displayTitle(it.Title)
	}
	if year := libraryYear(it.ReleaseDate); year != "" && !a.prefs.PrivacyBlur {
		secondary = strings.TrimSpace(year + "  " + secondary)
	}
	offline := !it.LocalAvailable && it.OnlinePeerCount == 0

	bg := s.Transparent
	if checked {
		bg = p.tint
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(9, 14), s.Gap(12), s.Align(s.Center), s.Background(bg),
	).Children(func() {
		cbBg, cbFg, cbBrd := p.pane, p.muted, p.borderStrong
		if checked {
			cbBg, cbFg, cbBrd = p.accent, p.onAccent, p.accent
		}
		ui.ButtonBase().Key(key+"-chk").Label(L.ActionSelectItem(primary)).Style(
			s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
			s.Background(cbBg), s.BorderWidth(1), s.BorderColor(cbBrd),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if checked {
				ui.Icon(icCheck).Style(s.Width(12), s.Height(12), s.TextColor(cbFg))
			}
		}).OnClick(a.act(func() {
			if a.librarySelected == nil {
				a.librarySelected = map[identity.MediaID]bool{}
			}
			if a.librarySelected[it.MediaID] {
				delete(a.librarySelected, it.MediaID)
			} else {
				a.librarySelected[it.MediaID] = true
			}
		}))

		row := ui.ButtonBase().Key(key).Label(primary).Style(
			s.Grow(1), s.MinWidth(0), s.Radius(6), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				a.deskMiniThumbWithTitle(it.MediaID, code, it.Title, it.CoverAsset, 32, 46)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(primary).Style(s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
				studio := ""
				if !a.prefs.PrivacyBlur {
					studio = it.StudioName
				}
				ui.Text(studio).Style(s.FontSize(12.5), s.TextColor(p.muted), s.Width(140), s.NoShrink(true), s.SingleLine(true), s.Ellipsis("…"))
				ui.Row().Style(s.Width(180), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
					if offline {
						offLbl, offTone := catalogOfflineBadge(it.OfflineReason)
						statusPill(p, offTone, offLbl)
					} else {
						if vc := m3CodecLabel(it.VideoCodec); vc != "" {
							specChip(p, vc)
						}
						if it.EditionCount > 1 {
							specChip(p, L.EditionsCount(it.EditionCount))
						}
						if it.PartCount > 1 {
							specChip(p, L.PartsCount(it.PartCount))
						}
						if it.LocalAvailable {
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.successDot))
						}
						if it.OnlinePeerCount > 0 {
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
						}
					}
				})
				ui.Row().Style(s.Width(90), s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
					if it.Rating > 0 {
						for st := 1; st <= 5; st++ {
							ic, fg := icStar, p.borderStrong
							if st <= it.Rating {
								ic, fg = icStarFilled, mobileStarGold
							}
							ui.Icon(ic).Style(s.Width(12), s.Height(12), s.TextColor(fg))
						}
					} else {
						ui.Text(L.LibNotRated()).Style(s.FontSize(fontSmall), s.TextColor(p.faint), s.SingleLine(true))
					}
				})
			})
		})
		a.routeRow(row, key, func() { a.openWork(it.MediaID) })
		if it.LocalAvailable && a.node != nil && len(a.libraries) > 0 {
			fetching := a.isWorkFetching(it.MediaID)
			tip := L.WorkFetchSingle()
			if fetching {
				tip = L.WorkFetching()
			}
			a.iconBtn(key+"-fetch", icGlobe, tip, fetching, func() { a.runQuickWorkFetch(it) })
		} else {
			ui.Box().Style(s.Width(28), s.NoShrink(true))
		}
	})
}

func specChip(p *palette, label string) {
	if strings.TrimSpace(label) == "" {
		return
	}
	ui.Box().Style(
		s.Padding(1, 7), s.Radius(5), s.Background(p.tileBg), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(p.muted), s.NoWrap(true))
	})
}

func editionHasPlayable(edID identity.EditionID, files []identity.MediaFile, sources []resolver.Candidate) bool {
	if edID == "" {
		return false
	}
	for _, f := range files {
		if f.Available && f.EditionID == edID {
			return true
		}
	}
	for _, src := range sources {
		if src.EditionID == "" || src.EditionID == edID {
			return true
		}
	}
	return false
}

// selectDefaultWorkEdition picks the best initial edition for a WorkDetail:
// the first edition with an available local file or local playback source,
// otherwise the first edition with an available remote source, falling back
// to d.Editions[0] when no edition is currently available.
func selectDefaultWorkEdition(d *core.WorkDetail, sources []resolver.Candidate) identity.EditionID {
	if d == nil || len(d.Editions) == 0 {
		return ""
	}
	localSet := map[identity.EditionID]bool{}
	remoteSet := map[identity.EditionID]bool{}
	for _, f := range d.Files {
		if f.Available && f.EditionID != "" {
			localSet[f.EditionID] = true
		}
	}
	for _, src := range sources {
		if src.EditionID == "" {
			continue
		}
		if src.IsLocal {
			localSet[src.EditionID] = true
		} else {
			remoteSet[src.EditionID] = true
		}
	}
	for _, ed := range d.Editions {
		if localSet[ed.Edition.EditionID] {
			return ed.Edition.EditionID
		}
	}
	for _, ed := range d.Editions {
		if remoteSet[ed.Edition.EditionID] {
			return ed.Edition.EditionID
		}
	}
	return d.Editions[0].Edition.EditionID
}

func (a *App) resolveWorkDetailEdition(d *core.WorkDetail, sources []resolver.Candidate) identity.EditionID {
	if d == nil || len(d.Editions) == 0 {
		return ""
	}
	st := a.getPagesState()
	st.mu.Lock()
	if st.lastDetailWork != d.Work.MediaID {
		st.lastDetailWork = d.Work.MediaID
		st.userPickedWork = ""
	}
	userPicked := st.userPickedWork == d.Work.MediaID
	st.mu.Unlock()

	cur := a.selectedEd
	exists := false
	for _, ed := range d.Editions {
		if ed.Edition.EditionID == cur {
			exists = true
			break
		}
	}
	if !exists || cur == "" {
		return selectDefaultWorkEdition(d, sources)
	}
	if !userPicked && cur == d.Editions[0].Edition.EditionID && !editionHasPlayable(cur, d.Files, sources) {
		if best := selectDefaultWorkEdition(d, sources); best != "" {
			return best
		}
	}
	return cur
}

// workDetailPage renders the v0.2 Work Detail view with a hero card, separate edition tabs defaulting to the
// first available edition, unified sources/files list (including alternate
// encodes and multi-part files), metadata & field locks, and collapsible
// technical file details.
func (a *App) workDetailPage() {
	p := a.pal()
	d := a.workDetail
	title := L.WorkTitle()
	sub := ""
	if d != nil {
		code := strings.TrimSpace(d.Work.Code)
		if code != "" {
			title = code
			sub = a.displayTitle(d.Work.Title)
		} else {
			title = a.displayTitle(displayTitle(d.Work.Title, "", L.WorkTitle()))
		}
	}

	a.paneHeader(paneHead{
		lead: func() {
			a.iconBtn("wd-back", icArrowLeft, L.ActionBack(), false, func() { a.back() })
		},
		title: title,
		sub:   sub,
		badge: func() {
			if d != nil {
				if nsLbl := localizedNamespaceLabel(d.Work.Namespace); nsLbl != "" {
					statusPill(p, "muted", nsLbl)
				}
			}
		},
		actions: func() {
			if d != nil {
				fetching := a.isWorkFetching(d.Work.MediaID)
				refLbl := L.WorkRefreshMeta()
				if fetching {
					refLbl = L.WorkFetching()
				}
				btn(p, btnOpts{
					key:      "wd-refresh-meta",
					icon:     icRefresh,
					label:    refLbl,
					variant:  btnDefault,
					small:    true,
					disabled: fetching || a.node == nil,
					onClick: func() {
						a.runWorkFetch(d, L.WorkRefreshMeta(), fetch.FetchOptions{
							Mode:          fetch.ModeFillMissing,
							DownloadMedia: true,
						})
					},
				})
				fBg, fFg, fBrd := p.surface, p.text, p.border
				if a.workDetailFetchOpen {
					fBg, fFg, fBrd = p.tint, p.accentText, p.tintBorder
				}
				btnDis("wd-fetch-opts", icSliders, L.WorkFetchOptions(), fBg, fFg, fBrd, false, a.act(func() {
					a.workDetailFetchOpen = !a.workDetailFetchOpen
				}))
			}
		},
	})
	if d == nil {
		return
	}

	lockedSet := map[string]bool{}
	for _, f := range d.LockedFields {
		lockedSet[f] = true
	}
	titleLocked := lockedSet["title"]
	keepOriginalLocked := lockedSet["optimizer_keep_original"]

	selectedEd := a.resolveWorkDetailEdition(d, a.workDetailSources)
	var selectedEdDetail *core.EditionDetail
	for i := range d.Editions {
		if d.Editions[i].Edition.EditionID == selectedEd {
			selectedEdDetail = &d.Editions[i]
			break
		}
	}

	var edSources []resolver.Candidate
	sourceFileIDs := map[identity.FileID]bool{}
	for _, src := range a.workDetailSources {
		if selectedEd == "" || src.EditionID == "" || src.EditionID == selectedEd {
			edSources = append(edSources, src)
			if src.FileID != "" {
				sourceFileIDs[src.FileID] = true
			}
		}
	}

	var edFiles []identity.MediaFile
	playable := len(edSources) > 0
	var localPath string
	for _, f := range d.Files {
		if selectedEd != "" && f.EditionID != "" && f.EditionID != selectedEd {
			continue
		}
		edFiles = append(edFiles, f)
		if f.Available {
			playable = true
			if localPath == "" {
				localPath = filepath.Join(f.RootPath, f.RelPath)
			}
		}
	}
	sort.SliceStable(edFiles, func(i, j int) bool {
		pi, pj := edFiles[i].PartNumber, edFiles[j].PartNumber
		if pi == 0 && pj == 0 {
			return edFiles[i].FileID < edFiles[j].FileID
		}
		if pi == 0 {
			return false
		}
		if pj == 0 {
			return true
		}
		return pi < pj
	})

	edHasOfflineRoot := false
	edHasMissing := false
	for _, f := range edFiles {
		switch d.FileStatuses[f.FileID] {
		case core.UnavailableReasonLibraryOffline:
			edHasOfflineRoot = true
		case core.UnavailableReasonMissing:
			edHasMissing = true
		}
	}

	playLabel := L.ActionPlay()
	heroOffLabel := L.BadgeOffline()
	heroOffTone := "warn"
	if !playable {
		if edHasOfflineRoot {
			playLabel = L.BadgeOffline()
			heroOffLabel = L.BadgeLibraryOffline()
		} else if len(a.workDetailOfflinePeers) > 0 {
			playLabel = L.BadgeOffline()
		} else if edHasMissing {
			playLabel = L.BadgeMissing()
			heroOffLabel = L.BadgeMissing()
			heroOffTone = "danger"
		} else {
			playLabel = L.BadgeOffline()
		}
	} else if selectedEdDetail != nil {
		if selectedEdDetail.Progress.PositionMs > 0 && !selectedEdDetail.Progress.Completed {
			playLabel = L.HistResume() + " · " + fmtDurationMs(selectedEdDetail.Progress.PositionMs)
			if name := localizedEditionLabel(selectedEdDetail.Edition.Label); name != "" {
				playLabel += " · " + name
			}
		} else if selectedEdDetail.Edition.Label != "" {
			playLabel = L.ActionPlay() + " " + localizedEditionLabel(selectedEdDetail.Edition.Label)
		}
	}

	code := strings.TrimSpace(d.Work.Code)
	tone := m3PosterTone(posterToneKey(string(d.Work.MediaID), d.Work.Title, code))
	heroTitle := a.displayTitle(displayTitle(d.Work.Title, code, L.WorkTitle()))

	a.scrollViewScoped("work-detail-scroll", string(a.selectedWork)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1080), s.Padding(8, 24, 28, 24), s.Gap(18)).Children(func() {
				// Hero card
				heroBox := ui.Box().Style(
					s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
					s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				)
				heroBox.Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.FillGradient(r, ui.LinearGradient{
						From:  tone.Alpha(0.14),
						To:    s.Transparent,
						Angle: 135,
					}, radiusCard)
				})
				heroBox.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(20), s.Align(s.Start), s.Gap(22)).Children(func() {
						a.deskMiniThumbWithTitle(d.Work.MediaID, code, d.Work.Title, d.Work.CoverAsset, 156, 232)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
							// Top metadata + rating + favorite row.
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								if len(edFiles) > 0 {
									if ln := a.libraryNameByID(edFiles[0].LibraryID); ln != "" {
										specChip(p, ln)
									}
								}
								if code != "" {
									ui.Text(code).Style(s.FontSize(fontSmall), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.muted))
								}
								if edBadge := workEditionTypeBadge(selectedEdDetail, edFiles); edBadge != "" {
									specChip(p, edBadge)
								}
								if workHasChineseSub(edFiles) {
									specChip(p, L.TraitChineseSub())
								}
								if !playable {
									statusPill(p, heroOffTone, heroOffLabel)
								}
								if keepOriginalLocked {
									statusPill(p, "ok", L.WorkKeepOriginalLocked())
								}
								ui.Box().Style(s.Grow(1))

								// 1-5 interactive SVG star rating controls.
								ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
									for star := 1; star <= 5; star++ {
										val := star
										ic, fg := icStar, p.borderStrong
										if d.Favorite.Rating >= val {
											ic, fg = icStarFilled, mobileStarGold
										}
										ui.ButtonBase().Key("wd-rate-"+strconv.Itoa(val)).Label(strconv.Itoa(val)).Style(
											s.Width(24), s.Height(24), s.Radius(6),
											s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)),
										).Children(func() {
											ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(fg))
										}).OnClick(func() {
											if a.node == nil {
												return
											}
											mid := d.Work.MediaID
											favored := d.Favorite.Favored
											note := d.Favorite.Note
											a.async(func() {
												a.saveDetailFavorite(mid, favored, val, note)
											})
										})
									}
								})

								favLbl, favIcon, favBg, favFg, favBorder := L.ActionFavorite(), icHeart, p.pane, p.text, p.border
								if d.Favorite.Favored {
									favLbl, favIcon, favBg, favFg, favBorder = L.WorkFavorited(), icHeartFilled, mobileFavRed.Alpha(0.12), mobileFavRed, mobileFavRed.Alpha(0.35)
								}
								btnDis("wd-fav", favIcon, favLbl, favBg, favFg, favBorder, a.node == nil, func() {
									mid := d.Work.MediaID
									next := !d.Favorite.Favored
									a.async(func() {
										a.saveDetailFavorite(mid, next, d.Favorite.Rating, d.Favorite.Note)
									})
								})
							})

							// Title + inline lock toggle.
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(heroTitle).Style(s.FontSize(22), s.FontWeight(700), s.TextColor(p.text))
								lockIc, lockFg, lockBg, lockTip := icUnlock, p.faint, s.Transparent, L.WorkUnlocked()
								if titleLocked {
									lockIc, lockFg, lockBg, lockTip = icLock, p.accentText, p.tint, L.WorkLockedHint()
								}
								ui.ButtonBase().Key("wd-lock").Label(lockTip).Tooltip(lockTip).Disabled(a.node == nil).Style(
									s.Width(24), s.Height(24), s.Radius(6), s.Background(lockBg),
									s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)), s.NoShrink(true),
								).Children(func() {
									ui.Icon(lockIc).Style(s.Width(13), s.Height(13), s.TextColor(lockFg))
								}).OnClick(func() {
									mid := d.Work.MediaID
									next := !titleLocked
									a.async(func() { a.saveDetailLock(mid, "title", next) })
								})
							})

							// Subtitle line (translated title, date, studio, series).
							var metaParts []string
							if d.Work.TranslatedTitle != "" && d.Work.TranslatedTitle != d.Work.Title && !a.prefs.PrivacyBlur {
								metaParts = append(metaParts, d.Work.TranslatedTitle)
							}
							if d.Work.ReleaseDate != "" {
								metaParts = append(metaParts, d.Work.ReleaseDate)
							}
							if d.Relations.StudioName != "" && !a.prefs.PrivacyBlur {
								metaParts = append(metaParts, d.Relations.StudioName)
							}
							if d.Relations.SeriesName != "" && !a.prefs.PrivacyBlur {
								metaParts = append(metaParts, d.Relations.SeriesName)
							}
							if len(metaParts) > 0 {
								ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(12.5), s.TextColor(p.muted))
							}
							if aliases := displayCodeAliases(d.Work.Code, d.Work.RawCodes); len(aliases) > 0 && !a.prefs.PrivacyBlur {
								ui.Text(L.WorkAlsoKnownAs()+": "+strings.Join(aliases, ", ")).Style(s.FontSize(fontSmall), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"))
							}
							if d.Work.Synopsis != "" && !a.prefs.PrivacyBlur {
								ui.Text(d.Work.Synopsis).Style(s.FontSize(13), s.TextColor(p.muted), s.MaxWidth(680))
							}

							// Primary and secondary actions.
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.PaddingTop(4)).Children(func() {
								play := btn(p, btnOpts{
									key:      "wd-play",
									icon:     icPlayFilled,
									label:    playLabel,
									variant:  btnPrimary,
									disabled: !playable,
									onClick:  func() { a.nav.playControl = "wd-play"; a.openPlayer(d.Work.MediaID, selectedEd) },
								})
								a.detailPlayControl(play, "wd-play")
								btn(p, btnOpts{key: "wd-resources", icon: icSearch, label: L.NavFlowFindResources(), variant: btnDefault, onClick: func() {
									a.findResources("local:"+string(d.Work.MediaID), d.Work.Code, d.Work.Title)
								}})
								if localPath != "" {
									lp := localPath
									btn(p, btnOpts{
										key:     "wd-ext-play",
										icon:    icExternal,
										label:   L.PlayerExternal(),
										variant: btnDefault,
										onClick: func() { _ = mygo.Shell.OpenPath(lp) },
									})
								}
								btn(p, btnOpts{
									key:     "wd-add-list",
									icon:    icBookmark,
									label:   L.WorkAddToList(),
									variant: btnDefault,
									onClick: a.act(func() { a.workDetailListPicker = !a.workDetailListPicker }),
								})
							})
							ui.Divider()
							ui.Row().Key("work-management").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								if a.node != nil && len(a.libraries) >= 2 && workHasMovableLocalFiles(d.Files) {
									btn(p, btnOpts{
										key:     "wd-move-lib",
										icon:    icFolderInput,
										label:   L.WorkMoveToLibrary(),
										variant: btnDefault,
										onClick: a.act(func() {
											pst := a.getPagesState()
											if pst.moveOpen && pst.moveWork == d.Work.MediaID {
												pst.moveOpen = false
												return
											}
											pst.moveOpen = true
											pst.moveWork = d.Work.MediaID
											pst.moveScope = "work"
											pst.moveEdition = selectedEd
											pst.moveFileID = ""
											pst.moveFileLabel = ""
											pst.moveTargetLib = ""
											pst.moveErr = ""
										}),
									})
								}
								keepLbl, keepIc := L.WorkKeepOriginal(), icShield
								if keepOriginalLocked {
									keepLbl, keepIc = L.WorkKeepOriginalLocked(), icShieldCheck
								}
								btn(p, btnOpts{
									key:      "wd-keep-orig",
									icon:     keepIc,
									label:    keepLbl,
									variant:  btnGhost,
									disabled: a.node == nil,
									onClick: func() {
										mid := d.Work.MediaID
										next := !keepOriginalLocked
										a.async(func() { a.saveDetailLock(mid, "optimizer_keep_original", next) })
									},
								})
								wdFetching := a.isWorkFetching(d.Work.MediaID)
								wdFetchLbl := L.WorkFetchSingle()
								if wdFetching {
									wdFetchLbl = L.WorkFetching()
								}
								btn(p, btnOpts{
									key:      "wd-hero-fetch",
									icon:     icGlobe,
									label:    wdFetchLbl,
									variant:  btnDefault,
									disabled: wdFetching || a.node == nil,
									onClick: func() {
										a.runWorkFetch(d, L.WorkFetchSingle(), fetch.FetchOptions{
											Mode:          fetch.ModeFillMissing,
											DownloadMedia: true,
										})
									},
								})
								btn(p, btnOpts{
									key:     "wd-edit-toggle",
									icon:    icPencil,
									label:   L.ActionEditMetadata(),
									variant: btnGhost,
									onClick: a.act(func() {
										if !a.editingWork {
											a.populateEditForm(d)
										}
										a.editingWork = !a.editingWork
									}),
								})
								btn(p, btnOpts{
									key:      "wd-export-nfo",
									icon:     icDownload,
									label:    L.ActionExportNFO(),
									variant:  btnGhost,
									disabled: a.node == nil,
									onClick:  func() { a.triggerExportNFO(d.Work.MediaID, false) },
								})
							})
						})
					})
				})

				if a.node != nil && d.Work.MediaID != "" {
					a.verifyPanel(p, a.getManageState(), "work", a.node.ListWorkFetchChallenges(d.Work.MediaID))
				}
				if a.workDetailNotice != "" {
					ui.Text(a.workDetailNotice).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.accentText))
				}

				// Targeted metadata Fetch & single-provider retry drawer.
				if a.workDetailFetchOpen {
					a.renderWorkFetchDrawer(p, d, lockedSet)
				}

				// Custom list assignment drawer.
				if a.workDetailListPicker {
					a.renderWorkListPicker(p, d)
				}

				// Move work / edition / file to another library drawer.
				if pst := a.getPagesState(); pst.moveOpen && pst.moveWork == d.Work.MediaID && a.node != nil && len(a.libraries) >= 2 {
					a.renderWorkMoveDrawer(p, pst, d, selectedEd, selectedEdDetail, edFiles)
				}

				// NFO export notice / overwrite confirmation.
				if a.nfoNotice != "" || a.nfoConflict {
					bannerBg, bannerBorder := p.surface, p.border
					if a.nfoConflict {
						bannerBg, bannerBorder = p.warnBg, p.warnBorder
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
						s.Background(bannerBg), s.BorderWidth(1), s.BorderColor(bannerBorder),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						msg := a.nfoNotice
						if a.nfoConflict {
							msg = L.NFOExistsHint()
						}
						ui.Text(msg).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1))
						if a.nfoConflict {
							btn(p, btnOpts{
								key:     "wd-overwrite-nfo",
								label:   L.ActionOverwriteNFO(),
								variant: btnDanger,
								small:   true,
								onClick: func() { a.triggerExportNFO(d.Work.MediaID, true) },
							})
						}
					})
				}

				// Inline metadata editor.
				if a.editingWork {
					a.workEditForm(d)
				}

				// Editions tabs & unified Sources / Files list.
				a.renderWorkEditionsAndSources(p, d, selectedEd, selectedEdDetail, edSources, edFiles, sourceFileIDs)

				// Details + Cast & tags 2-column grid
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(14)).Children(func() {
					a.renderWorkDetailsCard(p, d, lockedSet)
					a.renderWorkCastAndTagsCard(p, d)
				})
			})
		})
	})
}

func (a *App) renderWorkFetchDrawer(p *palette, d *core.WorkDetail, lockedSet map[string]bool) {
	fetching := a.isWorkFetching(d.Work.MediaID)
	ui.Column().Key("wd-fetch-drawer").Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Gap(10),
	).Children(func() {
		if strings.TrimSpace(d.Work.Code) == "" {
			ui.Text(L.WorkFetchNoCode()).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(L.WorkFetchOptions()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			btn(p, btnOpts{
				key:      "wd-ft-missing",
				label:    L.SourcesFetchMissing(),
				variant:  btnDefault,
				small:    true,
				disabled: fetching || a.node == nil,
				onClick: func() {
					a.runWorkFetch(d, L.SourcesFetchMissing(), fetch.FetchOptions{
						Mode:          fetch.ModeFillMissing,
						DownloadMedia: true,
					})
				},
			})
			btn(p, btnOpts{
				key:      "wd-ft-full",
				label:    L.SourcesFullRefresh(),
				variant:  btnDefault,
				small:    true,
				disabled: fetching || a.node == nil,
				onClick: func() {
					a.runWorkFetch(d, L.SourcesFullRefresh(), fetch.FetchOptions{
						Mode:          fetch.ModeFullRefresh,
						DownloadMedia: true,
					})
				},
			})
		})
		ui.Text(L.WorkFetchByField()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, field := range []string{"title", "studio", "series", "release_date", "performers", "tags", "synopsis", "cover"} {
				fName := field
				fLbl := workFieldLabel(fName)
				isLocked := lockedSet[fName]
				ic, fg := icRefresh, p.text
				if isLocked {
					ic, fg = icLock, p.muted
				}
				b := btnDis("wd-ftf-"+fName, ic, fLbl, p.pane, fg, p.border, isLocked || fetching || a.node == nil, func() {
					a.runWorkFetch(d, fLbl, fetch.FetchOptions{
						Mode:          fetch.ModeFields,
						Fields:        []string{fName},
						DownloadMedia: true,
					})
				})
				if isLocked {
					b.Tooltip(L.WorkLockedHint())
				}
			}
		})
		ui.Text(L.WorkRetryProvider()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		enabledCount := 0
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, prov := range a.fetchProviders {
				if !prov.Enabled {
					continue
				}
				enabledCount++
				pid := prov.ProviderID
				pname := localizedProviderName(prov.ProviderID, prov.Name)
				btn(p, btnOpts{
					key:      "wd-ftp-" + pid,
					label:    pname,
					variant:  btnDefault,
					small:    true,
					disabled: fetching || a.node == nil,
					onClick: func() {
						a.runWorkFetch(d, pname, fetch.FetchOptions{
							Mode:           fetch.ModeFillMissing,
							OnlyProviderID: pid,
							DownloadMedia:  true,
						})
					},
				})
			}
		})
		if enabledCount == 0 {
			ui.Text(L.WorkNoEnabledSources()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		}
	})
}

func (a *App) renderWorkListPicker(p *palette, d *core.WorkDetail) {
	ui.Column().Key("wd-list-picker").Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
	).Children(func() {
		ui.Text(L.FavTabLists()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, cl := range a.customLists {
				lid := cl.ListID
				member := a.workDetailCustomLists[lid]
				bg, fg, brd := p.pane, p.text, p.border
				if member {
					bg, fg, brd = p.tint, p.accentText, p.tintBorder
				}
				ui.ButtonBase().Key("wd-cl-"+lid).Label(cl.Name).Style(
					s.Padding(4, 10), s.Radius(999), s.Background(bg),
					s.BorderWidth(1), s.BorderColor(brd),
				).Children(func() {
					ui.Text(cl.Name).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg))
				}).OnClick(func() {
					if a.node == nil {
						return
					}
					mid := d.Work.MediaID
					next := !member
					a.async(func() {
						_ = a.node.Store().SetCustomListItem(a.ctx, lid, mid, next)
						a.pushUserdataToPeersAsync()
						a.later(func() { a.Refresh() })
					})
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.newListName).Placeholder(L.FavListPlaceholder()).Key("wd-new-list").Style(s.Grow(1))
			createBtn := btn(p, btnOpts{
				key:     "wd-create-list",
				label:   L.FavCreateList(),
				variant: btnPrimary,
				small:   true,
				onClick: func() {
					nm := strings.TrimSpace(a.newListName.Peek())
					if nm == "" || a.node == nil {
						return
					}
					mid := d.Work.MediaID
					a.newListName.Set("")
					a.changed()
					a.async(func() {
						if cl, err := a.node.Store().CreateCustomList(a.ctx, nm); err == nil {
							_ = a.node.Store().SetCustomListItem(a.ctx, cl.ListID, mid, true)
							a.pushUserdataToPeersAsync()
						}
						a.later(func() { a.Refresh() })
					})
				},
			})
			createBtn.Disabled(func() bool {
				return strings.TrimSpace(a.newListName.Get()) == "" || a.node == nil
			})
		})
	})
}

func workHasMovableLocalFiles(files []identity.MediaFile) bool {
	for _, f := range files {
		if f.Available && f.FileRole != identity.FileRoleOfflineCache {
			return true
		}
	}
	return false
}

func (a *App) renderWorkMoveDrawer(p *palette, st *pagesViewState, d *core.WorkDetail, selectedEd identity.EditionID, selectedEdDetail *core.EditionDetail, edFiles []identity.MediaFile) {
	var allMovable, edMovable []identity.MediaFile
	for _, f := range d.Files {
		if f.Available && f.FileRole != identity.FileRoleOfflineCache {
			allMovable = append(allMovable, f)
		}
	}
	for _, f := range edFiles {
		if f.Available && f.FileRole != identity.FileRoleOfflineCache {
			edMovable = append(edMovable, f)
		}
	}
	var fileMovable *identity.MediaFile
	if st.moveFileID != "" {
		for i := range allMovable {
			if allMovable[i].FileID == st.moveFileID {
				fileMovable = &allMovable[i]
				break
			}
		}
	}
	if st.moveScope == "file" && fileMovable == nil {
		st.moveScope = "work"
	}
	if st.moveScope == "edition" && len(edMovable) == 0 {
		st.moveScope = "work"
	}

	var scopeFiles []identity.MediaFile
	switch st.moveScope {
	case "file":
		if fileMovable != nil {
			scopeFiles = []identity.MediaFile{*fileMovable}
		}
	case "edition":
		scopeFiles = edMovable
	default:
		st.moveScope = "work"
		scopeFiles = allMovable
	}

	singleSrcLib := identity.LibraryID("")
	if len(scopeFiles) > 0 {
		same := true
		first := scopeFiles[0].LibraryID
		for _, f := range scopeFiles[1:] {
			if f.LibraryID != first {
				same = false
				break
			}
		}
		if same {
			singleSrcLib = first
		}
	}

	targetValid := false
	for _, lib := range a.libraries {
		if lib.LibraryID == st.moveTargetLib && lib.LibraryID != singleSrcLib {
			targetValid = true
			break
		}
	}
	if !targetValid {
		st.moveTargetLib = ""
		for _, lib := range a.libraries {
			if lib.LibraryID != singleSrcLib {
				st.moveTargetLib = lib.LibraryID
				break
			}
		}
	}

	ui.Column().Key("wd-move-drawer").Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icFolderInput).Style(s.Width(15), s.Height(15), s.TextColor(p.accentText), s.NoShrink(true))
			ui.Text(L.WorkMoveToLibrary()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			a.iconBtn("wd-move-close", icClose, L.ActionCancel(), false, a.act(func() { st.moveOpen = false }))
		})

		scopeOpts := []segOpt{
			{
				key:    "wd-ms-work",
				label:  L.WorkMoveScopeWork(len(allMovable)),
				active: st.moveScope == "work",
				onClick: a.act(func() {
					st.moveScope = "work"
					st.moveErr = ""
				}),
			},
		}
		if len(d.Editions) > 1 && len(edMovable) > 0 && selectedEdDetail != nil {
			edLbl := localizedEditionLabel(selectedEdDetail.Edition.Label)
			scopeOpts = append(scopeOpts, segOpt{
				key:    "wd-ms-ed",
				label:  L.WorkMoveScopeEdition(edLbl, len(edMovable)),
				active: st.moveScope == "edition",
				onClick: a.act(func() {
					st.moveScope = "edition"
					st.moveEdition = selectedEd
					st.moveErr = ""
				}),
			})
		}
		if fileMovable != nil {
			scopeOpts = append(scopeOpts, segOpt{
				key:    "wd-ms-file",
				label:  L.WorkMoveScopeFile(),
				active: st.moveScope == "file",
				onClick: a.act(func() {
					st.moveScope = "file"
					st.moveErr = ""
				}),
			})
		}
		if len(scopeOpts) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true)).Children(func() {
				segControl(p, "wd-move-scope", scopeOpts)
			})
		}
		if st.moveScope == "file" && strings.TrimSpace(st.moveFileLabel) != "" {
			ui.Text(st.moveFileLabel).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
		}

		ui.Text(L.WorkMoveTargetLabel()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, lib := range a.libraries {
				lid := lib.LibraryID
				isCurrent := lid == singleSrcLib
				selected := st.moveTargetLib == lid && !isCurrent
				bg, fg, brd := p.pane, p.text, p.border
				if selected {
					bg, fg, brd = p.tint, p.accentText, p.tintBorder
				} else if isCurrent {
					bg, fg = p.surface2, p.faint
				}
				lbl := lib.Name
				if isCurrent {
					lbl += " · " + L.WorkMoveCurrentBadge()
				}
				ui.ButtonBase().Key("wd-mt-"+string(lid)).Label(lbl).Disabled(isCurrent || st.moveBusy).Style(
					s.Height(28), s.Padding(0, 10), s.Radius(999), s.Background(bg),
					s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.NoShrink(true),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(icFolder).Style(s.Width(13), s.Height(13), s.TextColor(fg), s.NoShrink(true))
						ui.Text(lbl).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
					})
				}).OnClick(a.act(func() {
					st.moveTargetLib = lid
					st.moveErr = ""
				}))
			}
		})

		ui.Text(L.WorkMoveHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		if st.moveErr != "" {
			ui.Text(st.moveErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			confirmLbl := L.WorkMoveConfirm()
			if st.moveBusy {
				confirmLbl = L.WorkMoveMoving()
			}
			mid := d.Work.MediaID
			targetID := st.moveTargetLib
			targetName := a.libraryNameByID(targetID)
			scope := st.moveScope
			edID := selectedEd
			fid := st.moveFileID
			btn(p, btnOpts{
				key:      "wd-move-confirm",
				icon:     icFolderInput,
				label:    confirmLbl,
				variant:  btnPrimary,
				small:    true,
				disabled: st.moveBusy || targetID == "" || len(scopeFiles) == 0 || a.node == nil,
				onClick: func() {
					var in core.MoveWorkFilesInput
					in.MediaID = mid
					in.TargetLibraryID = targetID
					switch scope {
					case "file":
						in.FileIDs = []identity.FileID{fid}
					case "edition":
						in.EditionID = edID
					}
					a.runMoveWorkFiles(in, targetName)
				},
			})
			btn(p, btnOpts{
				key:      "wd-move-cancel",
				label:    L.ActionCancel(),
				variant:  btnDefault,
				small:    true,
				disabled: st.moveBusy,
				onClick:  a.act(func() { st.moveOpen = false }),
			})
		})
	})
}

func formatMoveWorkNotice(res core.MoveWorkFilesResult, targetName string) string {
	var parts []string
	if res.MovedCount > 0 {
		parts = append(parts, L.WorkMoveDone(res.MovedCount, targetName))
	}
	if res.SkippedConflictCount > 0 {
		parts = append(parts, L.WorkMoveSkippedConflict(res.SkippedConflictCount))
	}
	if res.SkippedSameLibraryCount > 0 && res.MovedCount == 0 {
		parts = append(parts, L.WorkMoveSkippedSame(res.SkippedSameLibraryCount))
	}
	if len(parts) == 0 {
		return L.WorkMoveNone()
	}
	return strings.Join(parts, " · ")
}

func (a *App) runMoveWorkFiles(in core.MoveWorkFilesInput, targetName string) {
	if a.node == nil {
		return
	}
	st := a.getPagesState()
	if st.moveBusy {
		return
	}
	st.moveBusy = true
	st.moveErr = ""
	a.changed()
	a.async(func() {
		res, err := a.node.MoveWorkFilesToLibrary(a.ctx, in)
		a.laterQuiet(func() {
			st.moveBusy = false
			if err != nil {
				st.moveErr = uiErr(err)
			} else {
				st.moveOpen = false
				st.moveErr = ""
				if res.MovedCount > 0 {
					a.organizePlan = nil
				}
				a.workDetailNotice = formatMoveWorkNotice(res, targetName)
			}
			a.changed()
			a.Refresh()
		})
	})
}

func (a *App) renderWorkEditionsAndSources(
	p *palette,
	d *core.WorkDetail,
	selectedEd identity.EditionID,
	selectedEdDetail *core.EditionDetail,
	edSources []resolver.Candidate,
	edFiles []identity.MediaFile,
	sourceFileIDs map[identity.FileID]bool,
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(L.WorkDetailEditions()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(p.text))
			ui.Text(L.WorkDetailEditionHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
		})

		if len(d.Editions) > 0 {
			opts := make([]segOpt, 0, len(d.Editions))
			for _, ed := range d.Editions {
				edID := ed.Edition.EditionID
				edLbl := localizedEditionLabel(ed.Edition.Label)
				var countParts []string
				if ed.Edition.DurationMs > 0 {
					countParts = append(countParts, fmtDurationMs(ed.Edition.DurationMs))
				}
				if ed.Progress.Completed {
					countParts = append(countParts, L.HistoryWatchedBadge())
				} else if ed.Progress.PositionMs > 0 {
					countParts = append(countParts, fmtDurationMs(ed.Progress.PositionMs))
				}
				opts = append(opts, segOpt{
					key:    "wd-ed-" + string(edID),
					label:  edLbl,
					count:  strings.Join(countParts, " · "),
					active: edID == selectedEd,
					onClick: func() {
						st := a.getPagesState()
						st.mu.Lock()
						st.userPickedWork = d.Work.MediaID
						st.mu.Unlock()
						a.selectedEd = edID
						a.changed()
					},
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true)).Children(func() {
				segControl(p, "wd-ed-tabs", opts)
			})
		}

		// Unified Sources & Copies rows for the selected edition, deduplicated by FileID.
		fileByID := make(map[identity.FileID]identity.MediaFile, len(edFiles))
		for _, mf := range edFiles {
			if mf.FileID != "" {
				fileByID[mf.FileID] = mf
			}
		}
		multiPart := selectedEdDetail != nil && selectedEdDetail.Edition.PartCount > 1
		if !multiPart {
			for _, f := range edFiles {
				if f.PartNumber > 0 {
					multiPart = true
					break
				}
			}
		}
		if !multiPart {
			for _, src := range edSources {
				if src.PartNumber > 0 {
					multiPart = true
					break
				}
			}
		}

		displaySources := append([]resolver.Candidate(nil), edSources...)
		if multiPart && len(displaySources) > 1 {
			partOf := func(c resolver.Candidate) int {
				if c.PartNumber > 0 {
					return c.PartNumber
				}
				if mf, ok := fileByID[c.FileID]; ok {
					return mf.PartNumber
				}
				return 0
			}
			sort.SliceStable(displaySources, func(i, j int) bool {
				pi, pj := partOf(displaySources[i]), partOf(displaySources[j])
				if pi == pj {
					return false
				}
				if pi == 0 {
					return false
				}
				if pj == 0 {
					return true
				}
				return pi < pj
			})
		}

		partSourceCount := map[int]int{}
		if multiPart {
			for _, src := range displaySources {
				pn := src.PartNumber
				if pn == 0 {
					if mf, ok := fileByID[src.FileID]; ok {
						pn = mf.PartNumber
					}
				}
				partSourceCount[pn]++
			}
		}
		partSeenBest := map[int]bool{}
		type localPartSlot struct {
			fileID identity.FileID
			part   int
		}
		var localParts []localPartSlot
		localPartPos := map[identity.FileID]int{}
		if multiPart && a.node != nil {
			for _, src := range displaySources {
				if !src.IsLocal || src.FileID == "" {
					continue
				}
				pn := src.PartNumber
				if pn == 0 {
					if mf, ok := fileByID[src.FileID]; ok {
						pn = mf.PartNumber
					}
				}
				if pn > 0 {
					localPartPos[src.FileID] = len(localParts)
					localParts = append(localParts, localPartSlot{fileID: src.FileID, part: pn})
				}
			}
		}

		var rows []func()
		for i, src := range displaySources {
			cand := src
			mf, hasLocalFile := fileByID[cand.FileID]
			partNum := cand.PartNumber
			if partNum == 0 && hasLocalFile {
				partNum = mf.PartNumber
			}
			if cand.PartNumber == 0 && partNum > 0 {
				cand.PartNumber = partNum
			}
			isBest := false
			if !multiPart {
				isBest = i == 0
			} else if partSourceCount[partNum] > 1 && !partSeenBest[partNum] {
				isBest = true
				partSeenBest[partNum] = true
			}
			sizeBytes := cand.SizeBytes
			if sizeBytes == 0 && hasLocalFile {
				sizeBytes = mf.SizeBytes
			}
			durMs := cand.DurationMs
			if durMs == 0 && hasLocalFile {
				durMs = mf.DurationMs
			}
			fileRole := cand.FileRole
			if fileRole == "" && hasLocalFile {
				fileRole = mf.FileRole
			}
			container := strings.TrimSpace(cand.Container)
			if container == "" && hasLocalFile {
				container = strings.TrimSpace(mf.Container)
			}
			rows = append(rows, func() {
				bg := s.Transparent
				tileIc, tileTone := icMonitor, ""
				if cand.IsLocal {
					tileIc, tileTone = icHardDrive, "ok"
				}
				if multiPart {
					tileIc = icFilm
				}
				if isBest {
					bg = p.tint
				}
				name := strings.TrimSpace(cand.NodeName)
				if name == "" {
					name = a.machineName()
				}
				if hasLocalFile {
					if ln := a.libraryNameByID(mf.LibraryID); ln != "" {
						name += " · " + ln
					}
				}
				if partNum > 0 {
					name += fmt.Sprintf(" · #%d", partNum)
				}
				var specs []string
				if res := formatResolutionTag(cand.Width, cand.Height); res != "" {
					specs = append(specs, res)
				}
				if vc := m3CodecLabel(cand.VideoCodec); vc != "" {
					specs = append(specs, vc)
				}
				if cand.AudioCodec != "" {
					specs = append(specs, strings.ToUpper(cand.AudioCodec))
				}
				if container != "" {
					specs = append(specs, strings.ToUpper(container))
				}
				if durMs > 0 {
					specs = append(specs, fmtDurationMs(durMs))
				}
				if sizeBytes > 0 {
					specs = append(specs, fmtBytes(sizeBytes))
				}
				if !cand.IsLocal && cand.RTTMs > 0 {
					specs = append(specs, fmt.Sprintf("%d ms", cand.RTTMs))
				}
				playKey := fmt.Sprintf("wd-src-play-%s-%s-%s", cand.SourceID, cand.NodeID, cand.FileID)
				if cand.SourceID == "" && cand.FileID == "" {
					playKey += strconv.Itoa(i)
				}
				playVar := btnDefault
				if isBest || (multiPart && i == 0 && len(displaySources) == 1) {
					playVar = btnPrimary
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(11, 16), s.Gap(12), s.Align(s.Center), s.Background(bg),
				).Children(func() {
					iconTile(p, tileIc, 32, tileTone)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							if isBest {
								statusPill(p, "ok", L.WorkRecommended())
							} else if fileRole == identity.FileRoleAV1Derivative {
								statusPill(p, "accent", L.SyncInitAltEncode())
							} else if fileRole == identity.FileRoleBackupCopy {
								statusPill(p, "muted", L.StatusSynced())
							}
						})
						if len(specs) > 0 {
							ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
								for _, sp := range specs {
									specChip(p, sp)
								}
							})
						}
					})
					if lpIdx, ok := localPartPos[cand.FileID]; ok && len(localParts) >= 2 && a.node != nil {
						mid := d.Work.MediaID
						swapParts := func(otherIdx int) {
							if otherIdx < 0 || otherIdx >= len(localParts) || otherIdx == lpIdx {
								return
							}
							curSlot := localParts[lpIdx]
							othSlot := localParts[otherIdx]
							if curSlot.part == othSlot.part {
								return
							}
							assign := map[identity.FileID]int{
								curSlot.fileID: othSlot.part,
								othSlot.fileID: curSlot.part,
							}
							a.async(func() {
								_ = a.node.SetFilePartNumbers(a.ctx, mid, assign)
								a.later(func() { a.Refresh() })
							})
						}
						btn(p, btnOpts{
							key:      "wd-part-up-" + string(cand.FileID),
							icon:     icArrowUp,
							variant:  btnGhost,
							small:    true,
							disabled: lpIdx == 0,
							onClick:  func() { swapParts(lpIdx - 1) },
						}).Label(L.DupMovePartUp()).Tooltip(L.DupMovePartUp())
						btn(p, btnOpts{
							key:      "wd-part-dn-" + string(cand.FileID),
							icon:     icArrowDown,
							variant:  btnGhost,
							small:    true,
							disabled: lpIdx >= len(localParts)-1,
							onClick:  func() { swapParts(lpIdx + 1) },
						}).Label(L.DupMovePartDown()).Tooltip(L.DupMovePartDown())
					}
					if hasLocalFile && mf.Available && mf.FileRole != identity.FileRoleOfflineCache && a.node != nil && len(a.libraries) >= 2 {
						rowFileID := mf.FileID
						rowEdID := mf.EditionID
						rowLabel := name
						btn(p, btnOpts{
							key:     "wd-file-move-" + string(rowFileID),
							icon:    icFolderInput,
							variant: btnGhost,
							small:   true,
							onClick: a.act(func() {
								pst := a.getPagesState()
								pst.moveOpen = true
								pst.moveWork = d.Work.MediaID
								pst.moveScope = "file"
								pst.moveEdition = rowEdID
								pst.moveFileID = rowFileID
								pst.moveFileLabel = rowLabel
								pst.moveTargetLib = ""
								pst.moveErr = ""
							}),
						}).Label(L.WorkMoveToLibrary()).Tooltip(L.WorkMoveToLibrary())
					}
					play := btn(p, btnOpts{
						key:     playKey,
						icon:    icPlay,
						label:   L.ActionPlay(),
						variant: playVar,
						small:   true,
						onClick: func() { a.nav.playControl = playKey; a.openPlayerWithSource(d.Work.MediaID, cand) },
					})
					a.detailPlayControl(play, playKey)
				})
			})
		}

		// Local MediaFiles for the selected edition not already represented in
		// edSources (e.g. offline files or synthetic/unhydrated previews).
		for _, mf := range edFiles {
			f := mf
			if f.Available && sourceFileIDs[f.FileID] {
				continue
			}
			rows = append(rows, func() {
				title := a.machineName()
				if ln := a.libraryNameByID(f.LibraryID); ln != "" {
					title += " · " + ln
				}
				if f.PartNumber > 0 {
					title += fmt.Sprintf(" · #%d", f.PartNumber)
				}
				var specs []string
				if res := formatResolutionTag(f.Width, f.Height); res != "" {
					specs = append(specs, res)
				}
				if vc := m3CodecLabel(f.VideoCodec); vc != "" {
					specs = append(specs, vc)
				}
				if cont := strings.ToUpper(strings.TrimSpace(f.Container)); cont != "" {
					specs = append(specs, cont)
				}
				if f.DurationMs > 0 {
					specs = append(specs, fmtDurationMs(f.DurationMs))
				}
				if f.SizeBytes > 0 {
					specs = append(specs, fmtBytes(f.SizeBytes))
				}
				tileTone := ""
				if f.Available {
					tileTone = "ok"
				}
				ui.Row().Style(s.Width(s.Fill), s.Padding(11, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconTile(p, icFilm, 32, tileTone)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							if f.FileRole == identity.FileRoleAV1Derivative {
								statusPill(p, "accent", L.SyncInitAltEncode())
							} else if f.FileRole == identity.FileRoleBackupCopy {
								statusPill(p, "muted", L.StatusSynced())
							}
							fileStatus := d.FileStatuses[f.FileID]
							if !f.Available {
								if fileStatus == core.UnavailableReasonMissing {
									statusPill(p, "danger", L.BadgeMissing())
								} else if fileStatus == core.UnavailableReasonLibraryOffline {
									statusPill(p, "warn", L.BadgeLibraryOffline())
								} else {
									statusPill(p, "warn", L.BadgeOffline())
								}
							}
						})
						if len(specs) > 0 {
							ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
								for _, sp := range specs {
									specChip(p, sp)
								}
							})
						}
					})
					if f.Available {
						full := filepath.Join(f.RootPath, f.RelPath)
						if f.FileRole != identity.FileRoleOfflineCache && a.node != nil && len(a.libraries) >= 2 {
							rowFileID := f.FileID
							rowEdID := f.EditionID
							rowLabel := title
							btn(p, btnOpts{
								key:     "wd-file-move-" + string(rowFileID),
								icon:    icFolderInput,
								variant: btnGhost,
								small:   true,
								onClick: a.act(func() {
									pst := a.getPagesState()
									pst.moveOpen = true
									pst.moveWork = d.Work.MediaID
									pst.moveScope = "file"
									pst.moveEdition = rowEdID
									pst.moveFileID = rowFileID
									pst.moveFileLabel = rowLabel
									pst.moveTargetLib = ""
									pst.moveErr = ""
								}),
							}).Label(L.WorkMoveToLibrary()).Tooltip(L.WorkMoveToLibrary())
						}
						playKey := "wd-file-play-" + string(f.FileID)
						play := btn(p, btnOpts{
							key:     playKey,
							icon:    icPlay,
							label:   L.ActionPlay(),
							variant: btnDefault,
							small:   true,
							onClick: func() {
								if a.node == nil {
									_ = mygo.Shell.OpenPath(full)
									return
								}
								a.nav.playControl = playKey
								a.openPlayerWithSource(d.Work.MediaID, resolver.Candidate{
									MediaID:        d.Work.MediaID,
									EditionID:      f.EditionID,
									FileID:         f.FileID,
									FileRole:       f.FileRole,
									PartNumber:     f.PartNumber,
									NodeID:         f.NodeID,
									NodeName:       a.machineName(),
									IsLocal:        true,
									Online:         true,
									AuthorizedPlay: true,
									Mode:           resolver.ModeDirectPlay,
									VideoCodec:     f.VideoCodec,
									AudioCodec:     f.AudioCodec,
									Container:      f.Container,
									Width:          f.Width,
									Height:         f.Height,
									DurationMs:     f.DurationMs,
									SizeBytes:      f.SizeBytes,
								})
							},
						})
						a.detailPlayControl(play, playKey)
					} else if d.FileStatuses[f.FileID] == core.UnavailableReasonMissing && a.node != nil {
						btn(p, btnOpts{
							key:      "wd-file-rm-" + string(f.FileID),
							icon:     icTrash,
							label:    L.ActionRemove(),
							variant:  btnDanger,
							small:    true,
							disabled: a.libraryPruneBusy,
							onClick:  func() { a.runPruneMissingFiles(f.LibraryID, []identity.FileID{f.FileID}, false) },
						})
					}
				})
			})
		}

		// Offline peers holding this work.
		for _, op := range a.workDetailOfflinePeers {
			offP := op
			meta := L.BadgeOffline()
			if !offP.LastSeenAt.IsZero() {
				meta += " · " + L.NodesLastSeen(relativeTimeLabel(offP.LastSeenAt))
			}
			rows = append(rows, func() {
				insetRow(
					p,
					func() { iconTile(p, icMonitor, 32, "") },
					offP.DisplayName,
					"",
					func() { statusPill(p, "muted", meta) },
				)
			})
		}

		// Verified synced copies (replacing legacy backup wording).
		for _, bc := range a.backupCopies {
			if bc.MediaID != d.Work.MediaID {
				continue
			}
			cp := bc
			sub := ""
			if cp.SizeBytes > 0 {
				sub = fmtBytes(cp.SizeBytes)
			}
			rows = append(rows, func() {
				insetRow(
					p,
					func() { iconTile(p, icSync, 32, "ok") },
					L.WorkBackupCopy(),
					sub,
					func() { statusPill(p, "ok", L.StatusSynced()) },
				)
			})
		}

		// Optimizer recovery originals.
		for _, rec := range a.optRecoveries {
			if rec.MediaID != d.Work.MediaID {
				continue
			}
			r := rec
			recID := r.RecoveryID
			sub := fmtBytes(r.OrigBytes)
			if !r.ExpiresAt.IsZero() {
				if days := max(int(time.Until(r.ExpiresAt).Hours()/24), 0); days > 0 {
					sub += " · " + L.DaysCount(days)
				}
			}
			rows = append(rows, func() {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(11, 16), s.Gap(12), s.Align(s.Center),
					s.Background(p.warnBg),
				).Children(func() {
					iconTile(p, icArchive, 32, "warn")
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(L.WorkRecoveryOriginal()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
						ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					btn(p, btnOpts{
						key:      "wd-rec-restore-" + recID,
						icon:     icUndo,
						label:    L.OptRestore(),
						variant:  btnDefault,
						small:    true,
						disabled: a.node == nil,
						onClick: func() {
							a.async(func() {
								if err := a.node.RestoreOptimizedOriginal(a.ctx, recID); err != nil {
									a.later(func() { a.workDetailNotice = uiErr(err) })
								} else {
									a.later(func() { a.workDetailNotice = L.OptRestoredNotice() })
								}
							})
						},
					})
				})
			})
		}

		if len(rows) == 0 {
			emptyBox(p, icHardDrive, L.BadgeOffline(), "", nil)
			return
		}
		secTitle := L.WorkAllSources()
		if multiPart {
			secTitle = L.WorkPartsSection()
		}
		ui.Text(secTitle).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.PaddingTop(2))
		insetList(p, false, rows...)
	})
}

func (a *App) renderWorkDetailsCard(p *palette, d *core.WorkDetail, lockedSet map[string]bool) {
	ui.Column().Style(
		s.Grow(1.2), s.MinWidth(0), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(L.WorkDetailsTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			btn(p, btnOpts{
				key:     "wd-card-edit",
				icon:    icPencil,
				label:   L.ActionEdit(),
				variant: btnGhost,
				small:   true,
				onClick: a.act(func() {
					if !a.editingWork {
						a.populateEditForm(d)
					}
					a.editingWork = !a.editingWork
				}),
			})
		})

		kvRow := func(k, v string) {
			if strings.TrimSpace(v) == "" {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(k).Style(s.FontSize(12.5), s.TextColor(p.muted), s.Width(96), s.NoShrink(true))
				ui.Text(v).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1), s.MinWidth(0))
			})
		}
		kvRow(L.WorkCode(), d.Work.Code)
		if !a.prefs.PrivacyBlur {
			if strings.TrimSpace(d.Relations.StudioName) != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text(L.WorkStudio()).Style(s.FontSize(12.5), s.TextColor(p.muted), s.Width(96), s.NoShrink(true))
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
						if d.Relations.StudioLogoAsset != "" {
							a.deskMiniThumbWithTitle("", d.Relations.StudioName, d.Relations.StudioName, d.Relations.StudioLogoAsset, 20, 20)
						}
						ui.Text(d.Relations.StudioName).Style(s.FontSize(13), s.TextColor(p.text), s.Grow(1), s.MinWidth(0))
					})
				})
			}
			kvRow(L.WorkSeries(), d.Relations.SeriesName)
		}
		kvRow(L.WorkReleaseDate(), d.Work.ReleaseDate)

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
		ui.Text(L.WorkFieldLocks()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, field := range []string{"code", "title", "studio", "series", "release_date", "performers", "tags", "synopsis", "cover"} {
				fName := field
				fLbl := workFieldLabel(fName)
				isLocked := lockedSet[fName]
				bg, fg, brd := p.pane, p.muted, p.border
				ic, tip := icUnlock, L.WorkUnlocked()
				if isLocked {
					bg, fg, brd = p.warnBg, p.warn, p.warnBorder
					ic, tip = icLock, L.WorkLockedHint()
				}
				ui.ButtonBase().Key("wd-flock-"+fName).Label(fLbl).Tooltip(tip).Disabled(a.node == nil).Style(
					s.Padding(3, 9), s.Radius(999), s.Background(bg),
					s.BorderWidth(1), s.BorderColor(brd), s.Align(s.Center), s.Gap(5),
				).Children(func() {
					ui.Icon(ic).Style(s.Width(11), s.Height(11), s.TextColor(fg), s.NoShrink(true))
					ui.Text(fLbl).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(fg))
				}).OnClick(func() {
					mid := d.Work.MediaID
					next := !isLocked
					a.async(func() { a.saveDetailLock(mid, fName, next) })
				})
			}
		})
	})
}

func (a *App) renderWorkCastAndTagsCard(p *palette, d *core.WorkDetail) {
	st := a.getPagesState()
	st.mu.Lock()
	detailsOpen := st.fileDetailsWork == d.Work.MediaID && st.fileDetailsOpen
	st.mu.Unlock()

	ui.Column().Style(
		s.Grow(1), s.MinWidth(0), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(L.WorkCastAndTags()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			btn(p, btnOpts{
				key:     "wd-go-explore",
				label:   L.NavExplore(),
				variant: btnGhost,
				small:   true,
				onClick: func() { a.followPage(pageExplore) },
			})
		})

		if len(d.Relations.Performers) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				for _, perf := range d.Relations.Performers {
					id, name, av := perf.ID, perf.Name, perf.AvatarAsset
					ui.ButtonBase().Key("wd-perf-"+id).Label(name).Style(
						s.Padding(2, 10, 2, 3), s.Radius(999), s.Background(p.tileBg),
						s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Gap(6),
					).Children(func() {
						a.deskAvatarCircle(name, av, 20)
						ui.Text(name).Style(s.FontSize(12.5), s.TextColor(p.text))
					}).OnClick(func() { a.filterLibraryByEntity(storage.EntityPerformer, id, name) })
				}
			})
		}

		if len(d.Relations.Tags) > 0 {
			if len(d.Relations.Performers) > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				for _, tg := range d.Relations.Tags {
					id, name := tg.ID, tg.Name
					ui.ButtonBase().Key("wd-tag-"+id).Label(name).Style(
						s.Padding(3, 10), s.Radius(999), s.Background(p.tileBg),
						s.Hover(s.Background(p.hover)),
					).Children(func() {
						ui.Text(name).Style(s.FontSize(12.5), s.TextColor(p.text))
					}).OnClick(func() { a.filterLibraryByEntity(storage.EntityTag, id, name) })
				}
			})
		}

		// File & technical details disclosure (paths/hashes/IDs stay strictly inside).
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
		chev := icChevronR
		if detailsOpen {
			chev = icChevronDown
		}
		ui.ButtonBase().Key("wd-file-details-toggle").Label(L.WorkFileDetails()).Style(
			s.Width(s.Fill), s.Padding(4, 2), s.Radius(6), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(chev).Style(s.Width(14), s.Height(14), s.TextColor(p.muted), s.NoShrink(true))
				ui.Text(L.WorkFileDetails()).Style(s.FontSize(fontSmall), s.FontWeight(500), s.TextColor(p.muted))
			})
		}).OnClick(func() {
			st.mu.Lock()
			if st.fileDetailsWork == d.Work.MediaID {
				st.fileDetailsOpen = !st.fileDetailsOpen
			} else {
				st.fileDetailsWork = d.Work.MediaID
				st.fileDetailsOpen = true
			}
			st.mu.Unlock()
			a.changed()
		})

		if detailsOpen {
			a.renderWorkFileDetails(p, d.Files)
		}
	})
}

func (a *App) renderWorkFileDetails(p *palette, files []identity.MediaFile) {
	ui.Column().Key("wd-file-details-body").Style(
		s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
		s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.hairline), s.Gap(8),
	).Children(func() {
		if len(files) == 0 {
			ui.Text(L.BadgeOffline()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			return
		}
		for i, f := range files {
			if i > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				if f.RelPath != "" {
					ui.Text(f.RelPath).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.text))
				}
				var specs []string
				if vc := m3CodecLabel(f.VideoCodec); vc != "" {
					specs = append(specs, vc)
				}
				if f.AudioCodec != "" {
					specs = append(specs, strings.ToUpper(f.AudioCodec))
				}
				if f.Container != "" {
					specs = append(specs, strings.ToUpper(f.Container))
				}
				if f.Width > 0 && f.Height > 0 {
					specs = append(specs, fmt.Sprintf("%d×%d", f.Width, f.Height))
				}
				if f.DurationMs > 0 {
					specs = append(specs, fmtDurationMs(f.DurationMs))
				}
				if f.SizeBytes > 0 {
					specs = append(specs, fmtBytes(f.SizeBytes))
				}
				if f.PartNumber > 0 {
					specs = append(specs, fmt.Sprintf("#%d", f.PartNumber))
				}
				if len(specs) > 0 {
					ui.Text(strings.Join(specs, " · ")).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted))
				}
				if f.ContentHash != "" {
					ui.Text(f.ContentHash).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"))
				}
				if f.FileID != "" {
					ui.Text(string(f.FileID)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
		}
	})
}

func formatResolutionTag(w, h int) string {
	switch {
	case h >= 2160 || w >= 3840:
		return "4K"
	case h >= 1440:
		return "1440p"
	case h >= 1080:
		return "1080p"
	case h >= 720:
		return "720p"
	case h >= 480:
		return "480p"
	case w > 0 && h > 0:
		return fmt.Sprintf("%d×%d", w, h)
	default:
		return ""
	}
}

func localizedProviderName(providerID, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "local":
		return L.SourceNameLocal()
	case "official":
		return L.SourceNameOfficial()
	case "general":
		return L.SourceNameGeneral()
	case "category":
		return L.SourceNameCategory()
	case "fc2":
		return L.SourceNameFC2()
	case "amane_opt":
		return L.SourceNameAdditional()
	case "western":
		return L.SourceNameWestern()
	case "people":
		return L.SourceNamePeople()
	case "custom":
		return L.SourceNameCustom()
	default:
		if strings.TrimSpace(fallback) != "" {
			return fallback
		}
		return L.SourceNameCustom()
	}
}

// workFieldLabel returns the localized display label for a canonical metadata
// field identifier used by field locks, targeted Fetch, and priority rules.
func workFieldLabel(field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "code":
		return L.WorkCode()
	case "title":
		return L.WorkTitle()
	case "studio":
		return L.WorkStudio()
	case "series":
		return L.WorkSeries()
	case "release_date":
		return L.WorkReleaseDate()
	case "performers":
		return L.WorkPerformers()
	case "tags":
		return L.WorkTags()
	case "synopsis":
		return L.WorkSynopsis()
	case "cover":
		return L.WorkCover()
	default:
		return humanizeToken(field)
	}
}

// localizedNamespaceLabel converts a non-standard catalog namespace token into
// user-facing localized copy (returning "" for std/local/unknown).
func localizedNamespaceLabel(ns string) string {
	switch strings.ToLower(strings.TrimSpace(ns)) {
	case avidentity.NamespaceUncensored:
		return L.NamespaceUncensoredLabel()
	case avidentity.NamespaceFC2:
		return L.NamespaceFC2Label()
	case avidentity.NamespaceWestern:
		return L.NamespaceWesternLabel()
	default:
		return ""
	}
}

// localizedEditionLabel converts canonical stored edition labels into localized
// UI copy while preserving custom user-defined labels unchanged.
func localizedEditionLabel(label string) string {
	raw := strings.TrimSpace(label)
	if raw == "" || strings.EqualFold(raw, "Original") {
		return L.PlayerOriginal()
	}
	suffix := ""
	if strings.HasSuffix(raw, " (Multi-part)") {
		raw = strings.TrimSpace(strings.TrimSuffix(raw, " (Multi-part)"))
		suffix = " (" + L.EditionMultiPart() + ")"
	}
	var base string
	switch strings.ToLower(raw) {
	case "uncensored":
		base = L.EditionUncensored()
	case "uncensored leak":
		base = L.EditionUncensoredLeak()
	case "decensored":
		base = L.EditionDecensored()
	case "reduced mosaic":
		base = L.EditionReducedMosaic()
	case "director's cut":
		base = L.EditionDirectorsCut()
	case "extended":
		base = L.EditionExtended()
	case "uncut":
		base = L.EditionUncut()
	case "theatrical":
		base = L.EditionTheatrical()
	case "special":
		base = L.EditionSpecial()
	case "sample":
		base = L.EditionSample()
	case "multi-part":
		base = L.EditionMultiPart()
	default:
		base = raw
	}
	return base + suffix
}

func workEditionTypeBadge(ed *core.EditionDetail, files []identity.MediaFile) string {
	if ed != nil {
		raw := strings.TrimSpace(ed.Edition.Label)
		if raw != "" && !strings.EqualFold(raw, "Original") {
			if strings.EqualFold(raw, "Uncensored") {
				for _, f := range files {
					if identity.ExtractReleaseTraits(f.RelPath).Special {
						return L.EditionUncensoredLeak()
					}
				}
			}
			return localizedEditionLabel(raw)
		}
	}
	for _, f := range files {
		prof := identity.ExtractTimelineProfile(f.RelPath)
		tr := identity.ExtractReleaseTraits(f.RelPath)
		switch {
		case prof.Variant == "uncensored" && tr.Special:
			return L.EditionUncensoredLeak()
		case prof.Variant == "uncensored":
			return L.EditionUncensored()
		case prof.Variant == "decensored":
			return L.EditionDecensored()
		case prof.Variant == "reduced_mosaic":
			return L.EditionReducedMosaic()
		case prof.Cut == "directors_cut":
			return L.EditionDirectorsCut()
		case prof.Cut == "extended":
			return L.EditionExtended()
		case prof.Cut == "uncut":
			return L.EditionUncut()
		case prof.Projection == "vr":
			return "VR"
		case prof.Projection == "3d":
			return "3D"
		}
	}
	return ""
}

func workHasChineseSub(files []identity.MediaFile) bool {
	for _, f := range files {
		if identity.ExtractReleaseTraits(f.RelPath).ChineseSub {
			return true
		}
	}
	return false
}

// isWorkFetching reports whether a single-work metadata Fetch is currently running for mid.
func (a *App) isWorkFetching(mid identity.MediaID) bool {
	if mid == "" {
		return false
	}
	return a.getManageState().workFetchBusy[mid]
}

// runQuickWorkFetch triggers a single-work fill-missing metadata Fetch directly
// from a Library grid card or list row and reports the outcome in libraryBulkNotice.
func (a *App) runQuickWorkFetch(it core.CatalogSummary) {
	if a.node == nil || it.MediaID == "" || a.isWorkFetching(it.MediaID) {
		return
	}
	mid := it.MediaID
	libID := a.selectedLibraryID
	var fallbackLibID identity.LibraryID
	if len(a.libraries) > 0 {
		fallbackLibID = a.libraries[0].LibraryID
	}
	st := a.getManageState()
	st.workFetchBusy[mid] = true
	a.libraryBulkNotice = L.WorkFetching()
	a.changed()
	a.async(func() {
		if libID == "" {
			if det, derr := a.node.GetWorkDetail(a.ctx, mid); derr == nil && len(det.Files) > 0 {
				libID = det.Files[0].LibraryID
			} else {
				libID = fallbackLibID
			}
		}
		rep, err := a.node.RunFetchWork(a.ctx, libID, mid, fetch.ModeFillMissing)
		a.later(func() {
			delete(st.workFetchBusy, mid)
			if err != nil {
				a.libraryBulkNotice = uiErr(err)
			} else {
				name := displayTitle(it.Code, a.displayTitle(it.Title), L.WorkFetchSingle())
				msg := L.WorkRefreshDone(name, strconv.Itoa(rep.UpdatedWorks), strconv.Itoa(rep.ConflictsFound))
				if len(rep.Challenges) > 0 {
					msg += " · " + L.SourcesVerifyNeededHint()
				}
				a.libraryBulkNotice = msg
			}
			a.Refresh()
		})
	})
}

// runWorkFetch runs a single-work metadata Fetch (fill missing, full refresh,
// targeted field subset, or single-provider retry) and reports the localized
// outcome in workDetailNotice.
func (a *App) runWorkFetch(d *core.WorkDetail, label string, opts fetch.FetchOptions) {
	if a.node == nil || d == nil {
		return
	}
	mid := d.Work.MediaID
	st := a.getManageState()
	if st.workFetchBusy[mid] {
		return
	}
	libID := opts.LibraryID
	if libID == "" {
		if len(d.Files) > 0 {
			libID = d.Files[0].LibraryID
		} else if a.selectedLibraryID != "" {
			libID = a.selectedLibraryID
		} else if len(a.libraries) > 0 {
			libID = a.libraries[0].LibraryID
		}
	}
	st.workFetchBusy[mid] = true
	a.workDetailNotice = label + "…"
	a.changed()
	a.async(func() {
		rep, err := a.node.RunFetchWorkWithOptions(a.ctx, libID, mid, opts)
		a.later(func() {
			delete(st.workFetchBusy, mid)
			if a.selectedWork != mid {
				a.Refresh()
				return
			}
			if err != nil {
				a.workDetailNotice = uiErr(err)
			} else {
				msg := L.WorkRefreshDone(label, strconv.Itoa(rep.UpdatedWorks), strconv.Itoa(rep.ConflictsFound))
				if len(rep.Challenges) > 0 {
					msg += " · " + L.SourcesVerifyNeededHint()
				}
				a.workDetailNotice = msg
			}
			a.Refresh()
		})
	})
}

// deskAvatarCircle renders a circular performer avatar image (respecting
// PrivacyBlur) or a tinted initials badge
func (a *App) deskAvatarCircle(name, avatarAsset string, size float32) {
	p := a.pal()
	tone := m3PosterTone(name)
	var bmp *ui.Bitmap
	if avatarAsset != "" && !a.prefs.PrivacyBlur {
		bmp = a.coverBitmapForWork("", avatarAsset)
	}
	ui.Box().Style(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Overflow(s.Clip),
		s.Background(tone), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		if bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			return
		}
		if a.prefs.PrivacyBlur {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.surface2))
			return
		}
		init := avatarInitials(name)
		fs := max(size*0.44, 9)
		ui.Text(init).Style(s.FontSize(fs), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")), s.SingleLine(true))
	})
}

func avatarInitials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "?"
	}
	r0 := []rune(parts[0])
	if len(parts) >= 2 {
		r1 := []rune(parts[1])
		return strings.ToUpper(string(r0[0]) + string(r1[0]))
	}
	if len(r0) >= 2 && r0[0] < 128 && r0[1] < 128 {
		return strings.ToUpper(string(r0[:2]))
	}
	return strings.ToUpper(string(r0[0]))
}

func (a *App) populateEditForm(d *core.WorkDetail) {
	a.editCode.Set(d.Work.Code)
	a.editTitle.Set(d.Work.Title)
	a.editTranslatedTitle.Set(d.Work.TranslatedTitle)
	a.editStudio.Set(d.Relations.StudioName)
	a.editSeries.Set(d.Relations.SeriesName)
	a.editDate.Set(d.Work.ReleaseDate)
	a.editSynopsis.Set(d.Work.Synopsis)
	perfs := make([]string, 0, len(d.Relations.Performers))
	for _, pr := range d.Relations.Performers {
		perfs = append(perfs, pr.Name)
	}
	a.editPerformers.Set(strings.Join(perfs, ", "))
	tags := make([]string, 0, len(d.Relations.Tags))
	for _, tg := range d.Relations.Tags {
		tags = append(tags, tg.Name)
	}
	a.editTags.Set(strings.Join(tags, ", "))
}

func (a *App) workEditForm(d *core.WorkDetail) {
	p := a.pal()
	mid := d.Work.MediaID
	origCode := strings.TrimSpace(d.Work.Code)
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
	).Children(func() {
		ui.Text(L.ActionEditMetadata()).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(p.text))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.TextInput(a.editCode).Placeholder(L.WorkCodeHint()).Key("ed-code").Style(s.Width(210))
			ui.TextInput(a.editTitle).Placeholder(L.WorkTitle()).Key("ed-title").Style(s.Grow(1), s.MinWidth(200))
		})
		ui.TextInput(a.editTranslatedTitle).Placeholder(L.WorkTranslatedTitle()).Key("ed-tr-title").Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.editStudio).Placeholder(L.WorkStudio()).Key("ed-studio").Style(s.Grow(1))
			ui.TextInput(a.editSeries).Placeholder(L.WorkSeries()).Key("ed-series").Style(s.Grow(1))
			ui.TextInput(a.editDate).Placeholder(L.WorkReleaseDate()).Key("ed-date").Style(s.Width(130))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.editPerformers).Placeholder(L.WorkPerformers()).Key("ed-perfs").Style(s.Grow(1))
			ui.TextInput(a.editTags).Placeholder(L.WorkTags()).Key("ed-tags").Style(s.Grow(1))
		})
		ui.TextInput(a.editSynopsis).Placeholder(L.WorkSynopsis()).Key("ed-synopsis").Style(s.Width(s.Fill))
		ui.Checkbox(a.editLockFields, L.WorkLockEdited()).Key("ed-lock-cb")
		ui.Row().Style(s.Gap(8)).Children(func() {
			btn(p, btnOpts{
				key:      "ed-save",
				label:    L.ActionSave(),
				variant:  btnPrimary,
				small:    true,
				disabled: a.node == nil,
				onClick: func() {
					in := core.EditWorkInput{
						Title:           a.editTitle.Peek(),
						TranslatedTitle: a.editTranslatedTitle.Peek(),
						StudioName:      a.editStudio.Peek(),
						SeriesName:      a.editSeries.Peek(),
						ReleaseDate:     a.editDate.Peek(),
						Synopsis:        a.editSynopsis.Peek(),
						Performers:      splitCSV(a.editPerformers.Peek()),
						ReplacePerfs:    true,
						Tags:            splitCSV(a.editTags.Peek()),
						ReplaceTags:     true,
						LockEdited:      a.editLockFields.Peek(),
					}
					rawCode := strings.TrimSpace(a.editCode.Peek())
					if rawCode != origCode {
						if rawCode == "" {
							in.ClearCode = true
						} else {
							in.Code = rawCode
						}
					}
					a.editingWork = false
					a.workDetailNotice = ""
					a.changed()
					a.async(func() {
						det, err := a.node.EditWorkMetadata(a.ctx, mid, in)
						a.later(func() {
							if err != nil {
								a.workDetailNotice = uiErr(err)
								a.editingWork = true
								return
							}
							if det.Work.MediaID != "" && det.Work.MediaID != mid && a.selectedWork == mid {
								a.selectedWork = det.Work.MediaID
								a.selectedEd = ""
								a.workDetail = &det
							}
							a.Refresh()
						})
					})
				},
			})
			btn(p, btnOpts{
				key:     "ed-cancel",
				label:   L.ActionCancel(),
				variant: btnDefault,
				small:   true,
				onClick: a.act(func() { a.editingWork = false }),
			})
		})
	})
}

func (a *App) triggerExportNFO(mid identity.MediaID, overwrite bool) {
	if a.node == nil {
		return
	}
	a.async(func() {
		_, err := a.node.ExportWorkNFO(a.ctx, mid, overwrite)
		a.later(func() {
			if err == nil {
				a.nfoConflict = false
				a.nfoNotice = L.NFOExported()
				return
			}
			if errors.Is(err, os.ErrExist) {
				a.nfoConflict = true
				a.nfoNotice = ""
				return
			}
			a.nfoConflict = false
			a.nfoNotice = uiErr(err)
		})
	})
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// resolveFavoritesView returns the active page of hydrated favorites plus tab
// badge totals, falling back to in-memory a.favorites when unit tests inject
// fixtures directly without calling Refresh.
func (a *App) resolveFavoritesView(st *pagesViewState) (items []core.FavoriteWorkItem, total, totalFavored, fiveStarCount, pageNum, pageSize int) {
	if st.favPageLoaded && sameFavoritesSlice(a.favorites, st.favRefreshedBase) {
		fp := st.favPage
		items = fp.Items
		total = fp.Total
		if a.favTab == 1 && st.favPageTab != 1 {
			filtered := make([]core.FavoriteWorkItem, 0, len(items))
			for _, it := range items {
				if it.Favorite.Rating >= 5 {
					filtered = append(filtered, it)
				}
			}
			items = filtered
			total = len(filtered)
		}
		return items, total, fp.TotalFavored, fp.FiveStarCount, max(fp.Page, 1), max(fp.Size, 24)
	}
	totalFavored = len(a.favorites)
	var listSet map[identity.MediaID]bool
	if st.favListFilterID != "" {
		listSet = map[identity.MediaID]bool{}
		for _, mid := range a.favListMembers[st.favListFilterID] {
			listSet[mid] = true
		}
	}
	q := strings.ToLower(strings.TrimSpace(st.favFilter.search.Peek()))
	for _, f := range a.favorites {
		if f.Rating >= 5 {
			fiveStarCount++
		}
		if a.favTab == 1 && f.Rating < 5 {
			continue
		}
		if listSet != nil && !listSet[f.MediaID] {
			continue
		}
		lbl := a.workLabels[f.MediaID]
		if q != "" {
			if !strings.Contains(strings.ToLower(lbl.Code), q) &&
				!strings.Contains(strings.ToLower(lbl.Title), q) &&
				!strings.Contains(strings.ToLower(f.Note), q) {
				continue
			}
		}
		items = append(items, core.FavoriteWorkItem{
			Favorite: f,
			Summary: core.CatalogSummary{
				MediaID:        f.MediaID,
				Code:           lbl.Code,
				Title:          lbl.Title,
				CoverAsset:     lbl.CoverAsset,
				LocalAvailable: true,
				EditionCount:   1,
				Favored:        f.Favored,
				Rating:         f.Rating,
			},
		})
	}
	return items, len(items), totalFavored, fiveStarCount, 1, 24
}

// resolveHistoryView returns the active page of hydrated watch history sessions
// plus status badge totals, falling back to in-memory a.history/a.continueW
// when unit tests inject fixtures directly without calling Refresh.
func (a *App) resolveHistoryView(st *pagesViewState) (items []core.HistoryWorkItem, total, totalSessions, inProgressCount, pageNum, pageSize int) {
	if st.histPageLoaded && sameHistorySlice(a.history, st.histRefreshedBase) {
		hp := st.histPage
		items = hp.Items
		total = hp.Total
		if a.histFilter != st.histPageStatus {
			filtered := make([]core.HistoryWorkItem, 0, len(items))
			for _, it := range items {
				isCompleted := it.HasProgress && it.Progress.Completed
				if a.histFilter == "in_progress" && isCompleted {
					continue
				}
				if a.histFilter == "completed" && !isCompleted {
					continue
				}
				filtered = append(filtered, it)
			}
			items = filtered
			total = len(filtered)
		}
		return items, total, hp.TotalSessions, hp.InProgressCount, max(hp.Page, 1), max(hp.Size, 24)
	}
	cwByEd := map[identity.EditionID]storage.EditionProgress{}
	for _, c := range a.continueW {
		cwByEd[c.EditionID] = c
	}
	totalSessions = len(a.history)
	q := strings.ToLower(strings.TrimSpace(st.histFilterState.search.Peek()))
	for _, h := range a.history {
		prog, hasProg := cwByEd[h.EditionID]
		isCompleted := hasProg && prog.Completed
		if !isCompleted {
			inProgressCount++
		}
		if a.histFilter == "in_progress" && isCompleted {
			continue
		}
		if a.histFilter == "completed" && !isCompleted {
			continue
		}
		lbl := a.workLabels[h.MediaID]
		if q != "" {
			if !strings.Contains(strings.ToLower(lbl.Code), q) &&
				!strings.Contains(strings.ToLower(lbl.Title), q) {
				continue
			}
		}
		items = append(items, core.HistoryWorkItem{
			Entry:       h,
			Progress:    prog,
			HasProgress: hasProg,
			Summary: core.CatalogSummary{
				MediaID:        h.MediaID,
				Code:           lbl.Code,
				Title:          lbl.Title,
				CoverAsset:     lbl.CoverAsset,
				LocalAvailable: true,
				EditionCount:   1,
			},
		})
	}
	return items, len(items), totalSessions, inProgressCount, 1, 24
}

// favoritesPage switches between personal lists and this device's online favorites.
func (a *App) favoritesPage() {
	p := a.pal()
	if a.onlineFavoriteSelected() {
		a.paneHeader(paneHead{title: L.NavFavorites()})
		a.onlineFavorites(false, false)
		return
	}
	st := a.getPagesState()
	hasPeers := len(a.peerOverview.Paired) > 0
	hasFavSync := false
	for _, r := range a.backupRules {
		if r.Enabled && r.Mode == storage.BackupFavorites {
			hasFavSync = true
			break
		}
	}

	items, total, totalFavored, fiveStarCount, curPage, pageSize := a.resolveFavoritesView(st)
	favTarget := a.pageFilterTarget(st, "fav", st.favFilter, func() {
		st.favListFilterID = ""
	}, func() bool {
		return st.favListFilterID != ""
	})
	hasAnyFilter := st.favFilter.hasAnyFilter() || st.favListFilterID != ""

	headSub := strconv.Itoa(totalFavored)
	if a.favTab != 2 && (hasAnyFilter || a.favTab == 1) && total != totalFavored {
		headSub = fmt.Sprintf("%d / %d", total, totalFavored)
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHeart).Style(s.Width(18), s.Height(18), s.TextColor(p.muted)) },
		title: L.NavFavorites(),
		sub:   headSub,
		actions: func() {
			if a.favTab != 2 {
				a.renderViewModeSegFor(p, "fav", st.favGrid, func(grid bool) {
					st.favGrid = grid
					a.changed()
				})
			}
			btn(p, btnOpts{
				key:     "fav-header-new-list",
				icon:    icPlus,
				label:   L.FavNewList(),
				variant: btnPrimary,
				small:   true,
				onClick: a.act(func() { a.favTab = 2; a.refreshNow(loadLists) }),
			})
		},
	})

	if a.onlineFavorites(false, false) {
		return
	}
	setFavTab := func(tab int) func() {
		return func() {
			if a.favTab == tab {
				return
			}
			a.favTab = tab
			st.favFilter.pageNum = 1
			st.closeFilterPopovers(nil)
			a.changed()
			a.refreshResults()
		}
	}

	scrollScope := fmt.Sprintf("%d|%v|%s|%s", a.favTab, st.favGrid, st.favListFilterID, st.favFilter.scrollScope())

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MaxWidth(1080), s.MinHeight(0), s.Padding(8, 24, 16, 24), s.Gap(12)).Children(func() {
			ui.Row().Key("fav-tabs-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				segControl(p, "fav-tabs", []segOpt{
					{key: "fav-tab-all", label: L.FavTabAll(), count: strconv.Itoa(totalFavored), active: a.favTab == 0, onClick: setFavTab(0)},
					{key: "fav-tab-5", label: L.FavTabFiveStar(), count: strconv.Itoa(fiveStarCount), active: a.favTab == 1, onClick: setFavTab(1)},
					{key: "fav-tab-lists", label: L.FavTabLists(), count: strconv.Itoa(len(a.customLists)), active: a.favTab == 2, onClick: setFavTab(2)},
				})
				if a.favTab != 2 && len(a.customLists) > 0 {
					ui.Box().Style(s.Grow(1))
					a.facetChip("fav-list-all", L.ScopeAll(), st.favListFilterID == "", func() {
						st.favListFilterID = ""
						st.favFilter.pageNum = 1
						a.changed()
						a.refreshResults()
					})
					for _, cl := range a.customLists {
						lid := cl.ListID
						lbl := cl.Name
						if n := cl.ItemCount; n > 0 {
							lbl = fmt.Sprintf("%s (%d)", cl.Name, n)
						}
						a.facetChip("fav-list-"+lid, lbl, st.favListFilterID == lid, func() {
							if st.favListFilterID == lid {
								st.favListFilterID = ""
							} else {
								st.favListFilterID = lid
							}
							st.favFilter.pageNum = 1
							a.changed()
							a.refreshResults()
						})
					}
				}
			})

			if a.favTab != 2 && (totalFavored > 0 || hasAnyFilter || a.favTab != 0) {
				a.renderWorkScopeToolbar(p, st, favTarget, nil)
				if st.favFilter.nodeID == "" && st.favFilter.scope != "remote" && (len(a.libraries) > 0 || favTarget.hasFacets()) {
					a.renderFacetFilterRow(p, st, favTarget)
				}
			}

			if hasFavSync {
				ui.Row().Key("fav-sync-banner").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
					s.Background(p.successBg), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(icSync).Style(s.Width(15), s.Height(15), s.TextColor(p.success), s.NoShrink(true))
					ui.Text(L.FavBackupBanner()).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
					btn(p, btnOpts{
						key:      "fav-go-sync",
						label:    L.NavSync(),
						variant:  btnDefault,
						small:    true,
						disabled: !hasPeers,
						onClick:  func() { a.navigateTo(pageBackup) },
					})
				})
			}

			scrollKey := fmt.Sprintf("fav-scroll-%d-%s", a.favTab, st.favListFilterID)
			a.beginRows(scrollKey)
			a.scrollViewScoped(scrollKey, scrollScope).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if a.favTab == 2 {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.PaddingBottom(12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.newListName).Placeholder(L.FavListPlaceholder()).Key("fav-new-list-in").Style(s.Grow(1))
							createBtn := btn(p, btnOpts{
								key:     "fav-new-list-btn",
								label:   L.FavNewList(),
								variant: btnPrimary,
								small:   true,
								onClick: func() {
									nm := strings.TrimSpace(a.newListName.Peek())
									if nm == "" || a.node == nil {
										return
									}
									a.newListName.Set("")
									a.changed()
									a.async(func() {
										_, _ = a.node.Store().CreateCustomList(a.ctx, nm)
										a.pushUserdataToPeersAsync()
										a.later(func() { a.refreshResults() })
									})
								},
							})
							createBtn.Disabled(func() bool {
								return strings.TrimSpace(a.newListName.Get()) == "" || a.node == nil
							})
						})
						if len(a.customLists) == 0 {
							emptyBox(p, icBookmark, L.FavoritesEmpty(), "", nil)
							return
						}
						for _, cl := range a.customLists {
							lid := cl.ListID
							name := cl.Name
							mids := a.favListMembers[lid]
							ui.Column().Key("fav-cl-"+lid).Style(
								s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
								s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
							).Children(func() {
								ui.ButtonBase().Key("fav-cl-open-"+lid).Label(name).Style(
									s.Width(s.Fill), s.Radius(radiusCtl), s.Hover(s.Background(p.hover)),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
										iconTile(p, icBookmark, 32, "accent")
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
											ui.Text(name).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
											ui.Text(L.ExploreWorksCount(len(mids))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
										})
										ui.Icon(icChevronR).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
									})
								}).OnClick(func() {
									a.favTab = 0
									st.favListFilterID = lid
									st.favFilter.pageNum = 1
									a.changed()
									a.refreshResults()
								})
								if len(mids) > 0 {
									ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
										for _, mid := range mids {
											m := mid
											key := "fav-cl-" + lid + "-" + string(m)
											row := btn(p, btnOpts{
												key:     key,
												label:   a.lookupTitle(m),
												variant: btnDefault,
												small:   true,
											})
											a.routeRow(row, key, func() { a.openWork(m) })
										}
									})
								}
							})
						}
					})
					return
				}

				if len(items) == 0 {
					if hasAnyFilter {
						emptyBox(p, icHeart, L.LibraryEmpty(), "", func() {
							btn(p, btnOpts{
								key:     "fav-empty-reset",
								label:   L.ActionClearFilter(),
								variant: btnDefault,
								small:   true,
								onClick: func() {
									st.favFilter.clearAll()
									st.favListFilterID = ""
									st.closeFilterPopovers(nil)
									a.changed()
									a.refreshResults()
								},
							})
						})
					} else {
						emptyBox(p, icHeart, L.FavoritesEmpty(), "", nil)
					}
					return
				}

				if st.favGrid {
					ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.PaddingBottom(12)).Children(func() {
						ui.Box().Key("fav-grid").Style(
							s.Width(s.Fill),
							s.Columns(s.RepeatAutoFill(s.Fr(1).Min(154))),
							s.Gap(14), s.Align(s.Start),
						).Children(func() {
							for _, it := range items {
								a.favWorkCard("fav-card-"+string(it.Favorite.MediaID), it)
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(16)).Children(func() {
							renderLegendDot(p.successDot, s.Transparent, L.ScopeOnThisDevice(), p.muted)
							renderLegendDot(p.accent, s.Transparent, L.ScopeAnotherDevice(), p.muted)
							renderLegendDot(s.Transparent, p.faint, L.BadgeOffline(), p.muted)
						})
					})
					return
				}

				// Show ratings and notes alongside the list.
				ui.Column().Style(
					s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
					s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(9, 14), s.Gap(12), s.Align(s.Center),
						s.Background(p.surface2),
					).Children(func() {
						ui.Box().Style(s.Width(32), s.NoShrink(true))
						ui.Text(L.LibColTitle()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0))
						ui.Text(L.WorkStudio()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(140), s.NoShrink(true))
						ui.Text(L.LibColFormat()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(180), s.NoShrink(true))
						ui.Text(L.WorkRating()).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Width(90), s.NoShrink(true))
						ui.Box().Style(s.Width(28), s.NoShrink(true))
					})
					for _, it := range items {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
						a.favWorkListRow("fav-"+string(it.Favorite.MediaID), it)
					}
				})
			})

			if a.favTab != 2 {
				a.renderPagePager(p, "fav", curPage, total, pageSize, func(next int) {
					st.favFilter.pageNum = next
					a.changed()
					a.refreshResults()
				})
			}
		})
	})
}

// favWorkCard renders one fluid poster card in the Favorites Grid view,
// matching Library's workCard geometry while surfacing star ratings.
func (a *App) favWorkCard(key string, item core.FavoriteWorkItem) {
	p := a.pal()
	it := item.Summary
	mid := item.Favorite.MediaID
	rating := item.Favorite.Rating
	code := strings.TrimSpace(it.Code)
	tone := m3PosterTone(posterToneKey(string(mid), it.Title, code))
	rawCaption := displayTitle(it.Title, code, L.WorkTitle())
	primary := code
	secondary := ""
	if primary == "" {
		primary = a.displayTitle(rawCaption)
	} else {
		secondary = a.displayTitle(it.Title)
	}
	offline := !it.LocalAvailable && it.OnlinePeerCount == 0
	bmp := a.coverBitmapForWork(mid, it.CoverAsset)
	fetching := a.isWorkFetching(mid)

	ui.Column().Key(key+"-wrap").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
		row := ui.ButtonBase().Key(key).Label(primary).Style(
			s.Width(s.Fill), s.Padding(0), s.Radius(10),
			s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				offLabel := ""
				offDanger := false
				if offline {
					var offTone string
					offLabel, offTone = catalogOfflineBadge(it.OfflineReason)
					offDanger = offTone == "danger"
				}
				a.renderPosterBoxLabeled(p, bmp, tone, code, 0, 158.0/232.0, 10, it.HasAV1, true, offLabel, offDanger, 0)
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2, 0, 2), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(primary).Style(
							s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"),
							s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
						)
						ui.Row().Style(s.Align(s.Center), s.Gap(3), s.NoShrink(true)).Children(func() {
							if it.LocalAvailable {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.successDot))
							}
							if it.OnlinePeerCount > 0 {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
							}
							if offline {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1.5), s.BorderColor(p.faint))
							}
						})
					})
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
			})
		})
		a.routeRow(row, key, func() { a.openWork(mid) })
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 2, 2, 2), s.Align(s.Center), s.Gap(4)).Children(func() {
			if rating > 0 {
				ui.Row().Style(s.Align(s.Center), s.Gap(1.5), s.Grow(1), s.MinWidth(0)).Children(func() {
					for st := 1; st <= 5; st++ {
						ic, fg := icStar, p.borderStrong
						if st <= rating {
							ic, fg = icStarFilled, mobileStarGold
						}
						ui.Icon(ic).Style(s.Width(11), s.Height(11), s.TextColor(fg))
					}
				})
			} else {
				sub := L.EditionsCount(max(it.EditionCount, 1))
				if it.PartCount > 1 {
					if it.EditionCount <= 1 {
						sub = L.PartsCount(it.PartCount)
					} else {
						sub = sub + " · " + L.PartsCount(it.PartCount)
					}
				}
				if it.StudioName != "" && !a.prefs.PrivacyBlur {
					sub = it.StudioName + " · " + sub
				}
				ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			}
			if it.LocalAvailable && a.node != nil && len(a.libraries) > 0 {
				tip := L.WorkFetchSingle()
				if fetching {
					tip = L.WorkFetching()
				}
				fb := ui.ButtonBase().Key(key+"-fetch").Label(tip).Tooltip(tip).Disabled(fetching).Style(
					s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)),
				).Children(func() {
					if fetching {
						ui.Spinner().Style(s.Width(11), s.Height(11), s.TextColor(p.accent))
					} else {
						ui.Icon(icGlobe).Style(s.Width(12), s.Height(12), s.TextColor(p.faint))
					}
				})
				fb.OnClick(func() { a.runQuickWorkFetch(it) })
			}
		})
	})
}

// favWorkListRow renders one table row in the Favorites List view, matching
// Library's workListRow columns while preserving favorite notes and ratings.
func (a *App) favWorkListRow(key string, item core.FavoriteWorkItem) {
	p := a.pal()
	it := item.Summary
	mid := item.Favorite.MediaID
	rating := item.Favorite.Rating
	note := strings.TrimSpace(item.Favorite.Note)
	code := strings.TrimSpace(it.Code)
	rawCaption := displayTitle(it.Title, code, L.WorkTitle())
	primary := code
	var subParts []string
	if primary == "" {
		primary = a.displayTitle(rawCaption)
	} else if t := a.displayTitle(it.Title); t != "" {
		subParts = append(subParts, t)
	}
	if note != "" && !a.prefs.PrivacyBlur {
		subParts = append(subParts, note)
	}
	secondary := strings.Join(subParts, " · ")
	offline := !it.LocalAvailable && it.OnlinePeerCount == 0

	ui.Row().Style(
		s.Width(s.Fill), s.Padding(9, 14), s.Gap(12), s.Align(s.Center),
	).Children(func() {
		row := ui.ButtonBase().Key(key).Label(primary).Style(
			s.Grow(1), s.MinWidth(0), s.Radius(6), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				a.deskMiniThumbWithTitle(mid, code, it.Title, it.CoverAsset, 32, 46)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(primary).Style(s.FontSize(13), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
				studio := ""
				if !a.prefs.PrivacyBlur {
					studio = it.StudioName
				}
				ui.Text(studio).Style(s.FontSize(12.5), s.TextColor(p.muted), s.Width(140), s.NoShrink(true), s.SingleLine(true), s.Ellipsis("…"))
				ui.Row().Style(s.Width(180), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
					if offline {
						offLbl, offTone := catalogOfflineBadge(it.OfflineReason)
						statusPill(p, offTone, offLbl)
					} else {
						if vc := m3CodecLabel(it.VideoCodec); vc != "" {
							specChip(p, vc)
						}
						if it.EditionCount > 1 {
							specChip(p, L.EditionsCount(it.EditionCount))
						}
						if it.PartCount > 1 {
							specChip(p, L.PartsCount(it.PartCount))
						}
						if it.LocalAvailable {
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.successDot))
						}
						if it.OnlinePeerCount > 0 {
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
						}
					}
				})
				ui.Row().Style(s.Width(90), s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
					if rating > 0 {
						for st := 1; st <= 5; st++ {
							ic, fg := icStar, p.borderStrong
							if st <= rating {
								ic, fg = icStarFilled, mobileStarGold
							}
							ui.Icon(ic).Style(s.Width(12), s.Height(12), s.TextColor(fg))
						}
					} else {
						ui.Text(L.LibNotRated()).Style(s.FontSize(fontSmall), s.TextColor(p.faint), s.SingleLine(true))
					}
				})
			})
		})
		a.routeRow(row, key, func() { a.openWork(mid) })
		if it.LocalAvailable && a.node != nil && len(a.libraries) > 0 {
			fetching := a.isWorkFetching(mid)
			tip := L.WorkFetchSingle()
			if fetching {
				tip = L.WorkFetching()
			}
			a.iconBtn(key+"-fetch", icGlobe, tip, fetching, func() { a.runQuickWorkFetch(it) })
		} else {
			ui.Box().Style(s.Width(28), s.NoShrink(true))
		}
	})
}

// historyPage renders the v0.2 watch history view with Grid and List layouts,
// Library-style search/scope/facet filters, day group headers, watched badges,
// progress meters, resume/watch-again actions, and delete controls.
func (a *App) historyPage() {
	p := a.pal()
	st := a.getPagesState()
	items, total, totalSessions, inProgressCount, curPage, pageSize := a.resolveHistoryView(st)
	histTarget := a.pageFilterTarget(st, "hist", st.histFilterState, nil, nil)
	hasAnyFilter := st.histFilterState.hasAnyFilter()

	headSub := L.HistorySessionCount(totalSessions)
	if (hasAnyFilter || a.histFilter != "") && total != totalSessions {
		headSub = fmt.Sprintf("%d / %s", total, headSub)
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icHistory).Style(s.Width(18), s.Height(18), s.TextColor(p.muted)) },
		title: L.NavHistory(),
		sub:   headSub,
		actions: func() {
			a.renderViewModeSegFor(p, "hist", st.histGrid, func(grid bool) {
				st.histGrid = grid
				a.changed()
			})
			btn(p, btnOpts{
				key:     "hist-priv",
				icon:    icEyeOff,
				label:   L.HistoryPrivacyBtn(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.selectSetting(settingsTabPrivacy, L.SettingsHideHistory()) },
			})
		},
	})

	setHistStatus := func(status string) func() {
		return func() {
			if a.histFilter == status {
				return
			}
			a.histFilter = status
			st.histFilterState.pageNum = 1
			a.changed()
			a.refreshResults()
		}
	}

	scrollScope := fmt.Sprintf("%s|%v|%s", a.histFilter, st.histGrid, st.histFilterState.scrollScope())

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MaxWidth(1080), s.MinHeight(0), s.Padding(8, 24, 16, 24), s.Gap(12)).Children(func() {
			if totalSessions > 0 || hasAnyFilter || a.histFilter != "" {
				ui.Row().Key("hist-tabs-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					segControl(p, "hist-filter-seg", []segOpt{
						{key: "hist-f-all", label: L.HistFilterAll(), active: a.histFilter == "", onClick: setHistStatus("")},
						{key: "hist-f-prog", label: L.HistFilterInProgress(), count: strconv.Itoa(inProgressCount), active: a.histFilter == "in_progress", onClick: setHistStatus("in_progress")},
						{key: "hist-f-done", label: L.HistFilterCompleted(), active: a.histFilter == "completed", onClick: setHistStatus("completed")},
					})
					ui.Box().Style(s.Grow(1))
					if totalSessions > 0 && a.node != nil {
						a.historyClearAction(st, totalSessions)
					}
				})
				if st.historyError != "" {
					ui.Text(st.historyError).Style(s.TextColor(p.danger))
				}

				a.renderWorkScopeToolbar(p, st, histTarget, nil)
				if st.histFilterState.nodeID == "" && st.histFilterState.scope != "remote" && (len(a.libraries) > 0 || histTarget.hasFacets()) {
					a.renderFacetFilterRow(p, st, histTarget)
				}
			}
			scrollKey := "hist-scroll-" + a.histFilter
			a.beginRows(scrollKey)
			a.scrollViewScoped(scrollKey, scrollScope).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				type histGroup struct {
					label string
					items []core.HistoryWorkItem
				}
				now := time.Now().Local()
				var groups []histGroup
				groupIdx := map[string]int{}
				for _, item := range items {
					bucket := historyDayBucket(item.Entry.PlayedAt.Local(), now)
					idx, ok := groupIdx[bucket]
					if !ok {
						idx = len(groups)
						groupIdx[bucket] = idx
						groups = append(groups, histGroup{label: bucket})
					}
					groups[idx].items = append(groups[idx].items, item)
				}

				if len(groups) == 0 {
					if hasAnyFilter {
						emptyBox(p, icHistory, L.LibraryEmpty(), "", func() {
							btn(p, btnOpts{
								key:     "hist-empty-reset",
								label:   L.ActionClearFilter(),
								variant: btnDefault,
								small:   true,
								onClick: func() {
									st.histFilterState.clearAll()
									st.closeFilterPopovers(nil)
									a.changed()
									a.refreshResults()
								},
							})
						})
					} else {
						emptyBox(p, icHistory, L.HistoryEmpty(), "", nil)
					}
					return
				}

				firstResume := true
				ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.PaddingBottom(12)).Children(func() {
					for gi, g := range groups {
						ui.Text(g.label).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.muted), s.Padding(2, 4, 0, 4))
						if st.histGrid {
							ui.Box().Key("hist-grid-"+strconv.Itoa(gi)).Style(
								s.Width(s.Fill),
								s.Columns(s.RepeatAutoFill(s.Fr(1).Min(154))),
								s.Gap(14), s.Align(s.Start),
							).Children(func() {
								for _, entry := range g.items {
									it := entry
									isCompleted := it.HasProgress && it.Progress.Completed
									isPrimaryBtn := !isCompleted && firstResume
									if isPrimaryBtn {
										firstResume = false
									}
									rowKey := historyRowID(it.Entry)
									a.histWorkCard("hist-card-"+rowKey, it, rowKey, now, isPrimaryBtn)
								}
							})
							continue
						}

						rows := make([]func(), 0, len(g.items))
						for _, entry := range g.items {
							it := entry
							h := it.Entry
							sum := it.Summary
							prog, hasProg := it.Progress, it.HasProgress
							isCompleted := hasProg && prog.Completed
							evID, mid, edID, posMs := h.EventID, h.MediaID, h.EditionID, h.PositionMs
							code := strings.TrimSpace(sum.Code)
							rawCaption := displayTitle(sum.Title, code, a.lookupTitle(mid))
							primary := code
							secondary := ""
							if primary == "" {
								primary = a.displayTitle(rawCaption)
							} else if strings.TrimSpace(sum.Title) != "" && sum.Title != code {
								secondary = a.displayTitle(sum.Title)
							}
							isPrimaryBtn := !isCompleted && firstResume
							if isPrimaryBtn {
								firstResume = false
							}
							var frac float32
							if hasProg && prog.DurationMs > 0 {
								frac = min(max(float32(posMs)/float32(prog.DurationMs), 0), 1)
							}
							tone := m3PosterTone(posterToneKey(string(mid), sum.Title, code))
							bmp := a.coverBitmapForWork(mid, sum.CoverAsset)
							metaLine := formatHistoryTimestamp(h.PlayedAt.Local(), now)
							if srcCap := a.historySourceCaption(h); srcCap != "" {
								metaLine += " · " + srcCap
							}
							if sum.StudioName != "" && !a.prefs.PrivacyBlur {
								metaLine += " · " + sum.StudioName
							}
							offline := !sum.LocalAvailable && sum.OnlinePeerCount == 0
							rowKey := historyRowID(h)
							rows = append(rows, func() {
								ui.Row().Style(s.Width(s.Fill), s.Padding(11, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
									row := ui.ButtonBase().Key("hist-"+rowKey).Label(primary).Style(
										s.Grow(1), s.MinWidth(0), s.Radius(8), s.Hover(s.Background(p.hover)),
									).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
											offLabel := ""
											offDanger := false
											if offline {
												var offTone string
												offLabel, offTone = catalogOfflineBadge(sum.OfflineReason)
												offDanger = offTone == "danger"
											}
											a.renderPosterBoxLabeled(p, bmp, tone, "", 92, 56, 7, sum.HasAV1, false, offLabel, offDanger, frac)
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
												ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
													ui.Text(primary).Style(s.FontSize(13.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.NoWrap(true), s.NoShrink(true))
													if secondary != "" {
														ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
													} else {
														ui.Box().Style(s.Grow(1))
													}
													if isCompleted {
														statusPill(p, "ok", L.HistoryWatchedBadge())
													}
												})
												if !isCompleted && hasProg && prog.DurationMs > 0 {
													ui.Row().Style(s.Width(s.Fill), s.MaxWidth(320), s.Align(s.Center), s.Gap(10)).Children(func() {
														ui.Meter(float64(frac*100), 0, 100, &ui.MeterLevels{NormalColor: p.accent}).Label(primary).Style(
															s.Grow(1), s.Height(4), s.Radius(2), s.Background(p.tileBg),
														)
														ui.Text(fmtDurationMs(posMs)+" / "+fmtDurationMs(prog.DurationMs)).Style(
															s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoWrap(true), s.NoShrink(true),
														)
													})
												} else if !isCompleted && posMs > 0 {
													ui.Text(fmtDurationMs(posMs)).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted))
												}
												ui.Text(metaLine).Style(s.FontSize(11.5), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"))
											})
										})
									})
									a.routeRow(row, rowKey, func() { a.openWorkEdition(mid, edID) })

									actIc, actLbl, actVar := icPlay, L.HistResume(), btnDefault
									if isCompleted {
										actIc, actLbl = icRotateCw, L.HistWatchAgain()
									} else if isPrimaryBtn {
										actVar = btnPrimary
									}
									btn(p, btnOpts{
										key:     "hist-play-" + rowKey,
										icon:    actIc,
										label:   actLbl,
										variant: actVar,
										small:   true,
										onClick: func() { a.rememberRow(rowKey); a.openPlayer(mid, edID) },
									})
									if a.node != nil && evID != "" {
										a.iconBtn("hist-rm-"+rowKey, icClose, L.ActionRemove(), false, func() {
											a.async(func() {
												_ = a.node.Store().DeleteWatchHistoryEntry(a.ctx, evID)
												a.pushUserdataToPeersAsync()
												a.later(func() { a.refreshResults() })
											})
										})
									}
								})
							})
						}
						insetList(p, false, rows...)
					}
					if st.histGrid {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(16)).Children(func() {
							renderLegendDot(p.successDot, s.Transparent, L.ScopeOnThisDevice(), p.muted)
							renderLegendDot(p.accent, s.Transparent, L.ScopeAnotherDevice(), p.muted)
							renderLegendDot(s.Transparent, p.faint, L.BadgeOffline(), p.muted)
						})
					}
				})
			})

			a.renderPagePager(p, "hist", curPage, total, pageSize, func(next int) {
				st.histFilterState.pageNum = next
				a.changed()
				a.refreshResults()
			})
		})
	})
}

// histWorkCard renders one fluid poster card in the History Grid view with
// embedded progress bar, watched badge, timestamp metadata, Resume/Watch again,
// and single-entry delete action.
func (a *App) histWorkCard(key string, item core.HistoryWorkItem, rowKey string, now time.Time, isPrimaryBtn bool) {
	p := a.pal()
	h := item.Entry
	sum := item.Summary
	prog, hasProg := item.Progress, item.HasProgress
	isCompleted := hasProg && prog.Completed
	evID, mid, edID, posMs := h.EventID, h.MediaID, h.EditionID, h.PositionMs

	code := strings.TrimSpace(sum.Code)
	rawCaption := displayTitle(sum.Title, code, a.lookupTitle(mid))
	primary := code
	secondary := ""
	if primary == "" {
		primary = a.displayTitle(rawCaption)
	} else if strings.TrimSpace(sum.Title) != "" && sum.Title != code {
		secondary = a.displayTitle(sum.Title)
	}
	var frac float32
	if isCompleted {
		frac = 1
	} else if hasProg && prog.DurationMs > 0 {
		frac = min(max(float32(posMs)/float32(prog.DurationMs), 0), 1)
	}
	offline := !sum.LocalAvailable && sum.OnlinePeerCount == 0
	tone := m3PosterTone(posterToneKey(string(mid), sum.Title, code))
	bmp := a.coverBitmapForWork(mid, sum.CoverAsset)

	metaLine := formatHistoryTimestamp(h.PlayedAt.Local(), now)
	if !isCompleted && hasProg && prog.DurationMs > 0 {
		metaLine = fmtDurationMs(posMs) + " / " + fmtDurationMs(prog.DurationMs)
	} else if srcCap := a.historySourceCaption(h); srcCap != "" {
		metaLine += " · " + srcCap
	}

	ui.Column().Key(key+"-wrap").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
		row := ui.ButtonBase().Key(key).Label(primary).Style(
			s.Width(s.Fill), s.Padding(0), s.Radius(10),
			s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				offLabel := ""
				offDanger := false
				if offline {
					var offTone string
					offLabel, offTone = catalogOfflineBadge(sum.OfflineReason)
					offDanger = offTone == "danger"
				}
				a.renderPosterBoxLabeled(p, bmp, tone, code, 0, 158.0/232.0, 10, sum.HasAV1, sum.Favored, offLabel, offDanger, frac)
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2, 0, 2), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(primary).Style(
							s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"),
							s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
						)
						ui.Row().Style(s.Align(s.Center), s.Gap(3), s.NoShrink(true)).Children(func() {
							if sum.LocalAvailable {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.successDot))
							}
							if sum.OnlinePeerCount > 0 {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
							}
							if offline {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1.5), s.BorderColor(p.faint))
							}
						})
					})
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
					ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Align(s.Center), s.Gap(6)).Children(func() {
						if isCompleted {
							statusPill(p, "ok", L.HistoryWatchedBadge())
						}
						ui.Text(metaLine).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.faint), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
					})
				})
			})
		})
		a.routeRow(row, rowKey, func() { a.openWorkEdition(mid, edID) })
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 2, 2, 2), s.Align(s.Center), s.Gap(4)).Children(func() {
			actIc, actLbl, actVar := icPlay, L.HistResume(), btnDefault
			if isCompleted {
				actIc, actLbl = icRotateCw, L.HistWatchAgain()
			} else if isPrimaryBtn {
				actVar = btnPrimary
			}
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				btn(p, btnOpts{
					key:     "hist-play-" + rowKey,
					icon:    actIc,
					label:   actLbl,
					variant: actVar,
					small:   true,
					wide:    true,
					onClick: func() { a.rememberRow(rowKey); a.openPlayer(mid, edID) },
				})
			})
			if a.node != nil && evID != "" {
				a.iconBtn("hist-rm-"+rowKey, icClose, L.ActionRemove(), false, func() {
					a.async(func() {
						_ = a.node.Store().DeleteWatchHistoryEntry(a.ctx, evID)
						a.pushUserdataToPeersAsync()
						a.later(func() { a.refreshResults() })
					})
				})
			}
		})
	})
}

func historyDayBucket(played, now time.Time) string {
	py, pm, pd := played.Date()
	ty, tm, td := now.Date()
	if py == ty && pm == tm && pd == td {
		return L.HistToday()
	}
	yy, ym, yd := now.AddDate(0, 0, -1).Date()
	if py == yy && pm == ym && pd == yd {
		return L.HistYesterday()
	}
	if !played.IsZero() && now.Sub(played) < 7*24*time.Hour {
		return L.HistoryEarlierThisWeek()
	}
	return L.HistEarlier()
}

func formatHistoryTimestamp(played, now time.Time) string {
	if played.IsZero() {
		return ""
	}
	py, pm, pd := played.Date()
	ty, tm, td := now.Date()
	if py == ty && pm == tm && pd == td {
		return played.Format("15:04")
	}
	yy, ym, yd := now.AddDate(0, 0, -1).Date()
	if py == yy && pm == ym && pd == yd {
		return played.Format("15:04")
	}
	if py == ty {
		return played.Format("01-02 15:04")
	}
	return played.Format("2006-01-02")
}

func (a *App) historySourceCaption(h storage.WatchHistoryEntry) string {
	if strings.HasPrefix(h.EventID, "imp:jellyfin:") {
		return L.HistoryImportedFrom("Jellyfin")
	}
	if strings.HasPrefix(h.EventID, "imp:peach:") {
		return L.HistoryImportedFrom("Peach")
	}
	if a.status.NodeID != "" && h.DeviceID == a.status.NodeID {
		return a.machineName()
	}
	if a.node != nil && h.DeviceID == a.node.Config().NodeID {
		return a.machineName()
	}
	for _, pr := range a.peerOverview.Paired {
		if pr.NodeID == h.DeviceID && strings.TrimSpace(pr.DisplayName) != "" {
			return pr.DisplayName
		}
	}
	return ""
}

func (a *App) deskMiniThumb(mid identity.MediaID, code, coverAsset string, w, h float32) {
	a.deskMiniThumbWithTitle(mid, code, "", coverAsset, w, h)
}

func (a *App) deskMiniThumbWithTitle(mid identity.MediaID, code, title, coverAsset string, w, h float32) {
	p := a.pal()
	bmp := a.coverBitmapForWork(mid, coverAsset)
	tone := m3PosterTone(posterToneKey(string(mid), title, code))
	radius := float32(6)
	if w >= 100 {
		radius = 10
	}
	a.renderPosterBox(p, bmp, tone, strings.TrimSpace(code), w, h, radius, false, false, false, 0)
}

func (a *App) lookupTitle(mid identity.MediaID) string {
	if lbl, ok := a.workLabels[mid]; ok {
		if strings.TrimSpace(lbl.Title) != "" {
			return a.displayTitle(lbl.Title)
		}
		if strings.TrimSpace(lbl.Code) != "" {
			return strings.TrimSpace(lbl.Code)
		}
	}
	for _, it := range a.catalogPage.Items {
		if it.MediaID == mid {
			if strings.TrimSpace(it.Title) != "" {
				return a.displayTitle(it.Title)
			}
			if strings.TrimSpace(it.Code) != "" {
				return strings.TrimSpace(it.Code)
			}
		}
	}
	return L.WorkTitle()
}

// displayCodeAliases returns human-readable alternate catalog codes for a work,
// excluding exact duplicates of the canonical code and raw video filenames.
// Inputs: canonical code and rawCodes persisted from scanners or providers.
// Returns: deduplicated alternate code strings suitable for Work Detail display.
func displayCodeAliases(canonical string, rawCodes []string) []string {
	canon := strings.ToUpper(strings.TrimSpace(canonical))
	seen := map[string]bool{}
	var out []string
	for _, raw := range rawCodes {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		if strings.HasSuffix(low, ".mp4") || strings.HasSuffix(low, ".mkv") ||
			strings.HasSuffix(low, ".avi") || strings.HasSuffix(low, ".mov") ||
			strings.HasSuffix(low, ".m4v") || strings.HasSuffix(low, ".wmv") ||
			strings.HasSuffix(low, ".webm") || strings.HasSuffix(low, ".ts") ||
			strings.HasSuffix(low, ".flv") || strings.HasSuffix(low, ".iso") {
			continue
		}
		up := strings.ToUpper(c)
		if up == canon || seen[up] {
			continue
		}
		seen[up] = true
		out = append(out, c)
	}
	return out
}

// facetCount counts distinct selected values, including each selected tag once.
func (t *facetFilterTarget) facetCount() int {
	n := len(t.activeTagIDSet())
	for _, on := range []bool{*t.libraryID != "", t.filter.StudioID != "", t.filter.SeriesID != "", t.filter.PerformerID != ""} {
		if on {
			n++
		}
	}
	return n
}

// historyClearAction makes the unfiltered scope and propagation explicit before deletion.
func (a *App) historyClearAction(st *pagesViewState, total int) {
	confirm := ui.NewSignal(false)
	ui.Button(L.HistClearAll()).Key("hist-clear-all").Disabled(st.historyBusy).OnClick(func() { confirm.Set(true) })
	ui.Show(confirm, func() {
		ui.Overlay(func() {
			cancel := func() { confirm.Set(false) }
			ui.Box().Key("clear-history").Modal().OverlayShortcut(0, ui.KeyEscape, cancel).OverlayShortcut(ui.Alt, ui.KeyLeft, cancel).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(a.pal().scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
				ui.Column().Role(ui.RoleDialog).Label(L.HistClearAll()).Style(s.Width(s.Fill), s.MaxWidth(460), s.Padding(20), s.Background(a.pal().pane), s.Gap(14), s.Radius(radiusDlg)).Children(func() {
					ui.Text(L.HistClearAll()).Style(s.FontSize(fontSection), s.FontWeight(600))
					if total < 2000 {
						ui.Text(L.HistorySessionCount(total))
					}
					ui.Text(L.HistoryClearRisk())
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Button(L.ActionCancel()).AutoFocus().OnClick(cancel)
						btn(a.pal(), btnOpts{key: "history-confirm", label: L.HistoryClearConfirm(), variant: btnDanger, onClick: func() {
							if a.locked || st.historyBusy || !confirm.Peek() {
								return
							}
							cancel()
							st.historyBusy = true
							st.historyError = ""
							a.changed()
							a.async(func() {
								err := a.node.Store().ClearWatchHistory(a.ctx)
								if err == nil {
									a.pushUserdataToPeersAsync()
								}
								a.later(func() {
									st.historyBusy = false
									if err != nil {
										st.historyError = uiErr(err)
										return
									}
									a.refreshResults()
								})
							})
						}})
					})
				})
			})
		})
	})
}
