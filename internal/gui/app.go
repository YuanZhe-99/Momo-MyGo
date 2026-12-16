// Package gui implements Momo MyGo's native MyGo 1.0 desktop interface.
// Every field of App is read and written on the main thread; background core
// operations marshal updates back via App.later (mygo.RunOnMain).
package gui

import (
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/optimizer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/organize"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/privacy"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/scanner"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

type page int

const (
	pageHome page = iota
	pageLibrary
	pageWorkDetail
	pageExplore
	pageFavorites
	pageHistory
	pageReview
	pageOrganize
	pageSources
	pageImport
	pageBackup
	pageOptimizer
	pageNodes
	pageTasks
	pagePlayer
)

const (
	navSidebar = ""
	navTabs    = "tabs"

	accentSystem = ""
	accentPeach  = "peach"
)

// Prefs stores UI-only preferences in gui.json inside the node data dir.
type Prefs struct {
	Theme          string            `json:"theme"`    // "system", "light", "dark"
	Language       string            `json:"language"` // "", "en", "zh-Hans", "zh-Hant", "ja"
	Accent         string            `json:"accent"`   // "" (system) or "peach"
	NavLayout      string            `json:"navLayout"`
	SidebarRail    bool              `json:"sidebarRail"`
	PlayerDetached bool              `json:"playerDetached"`
	CloseQuits     bool              `json:"closeQuits"`
	PrivacyBlur    bool              `json:"privacyBlur"`
	SkippedSetup   bool              `json:"skippedSetup"`
	Autostart      bool              `json:"autostart"`
	Lock           privacy.LockState `json:"lock"`
}

func defaultPrefs() Prefs {
	return Prefs{Theme: "system"}
}

// App owns the desktop GUI state and connects views to core.Node.
type App struct {
	node     *core.Node
	apiAddr  string
	dir      string
	ctx      context.Context
	cancel   context.CancelFunc
	unsub    func()
	later    func(func())
	async    func(func())
	window   *mygo.Window
	playerW  *mygo.Window
	tray     *Tray
	quitting bool

	rev   *ui.Signal[uint64]
	prefs Prefs

	page           page
	libraryScope   string // "all", "local", "remote"
	libraryGrid    bool
	libraryPageNum int
	searchInput    *ui.Signal[string]

	activeFilter      storage.WorkFilter
	activeFilterLabel string

	scanning bool
	lastScan *scanner.ScanReport

	exploreKind     string
	exploreSearch   *ui.Signal[string]
	exploreItems    []storage.EntityItem
	exploreTotal    int
	mergeSourceID   string
	mergeSourceName string

	editingWork    bool
	editTitle      *ui.Signal[string]
	editStudio     *ui.Signal[string]
	editSeries     *ui.Signal[string]
	editDate       *ui.Signal[string]
	editPerformers *ui.Signal[string]
	editTags       *ui.Signal[string]
	editSynopsis   *ui.Signal[string]
	editLockFields *ui.Signal[bool]
	nfoNotice      string
	nfoConflict    bool

	coverBitmaps map[string]*ui.Bitmap
	coverLoading map[string]bool

	fetchProviders  []storage.FetchProviderRecord
	reviewItems     []storage.ReviewItem
	selectedReview  string
	organizeTpl     *ui.Signal[string]
	organizePlan    *organize.Plan
	organizeBatches []storage.OrganizeBatch
	tasks           []storage.TaskRecord
	taskFilter      string // "", "running", "needs_attention", "completed"

	importPeachPath *ui.Signal[string]
	importJFURL     *ui.Signal[string]
	importJFUser    *ui.Signal[string]
	importJFToken   *ui.Signal[string]
	importMeta      *ui.Signal[bool]
	importFavs      *ui.Signal[bool]
	importProg      *ui.Signal[bool]
	importPreview   *migrate.PreviewReport
	importErr       string
	importBatches   []storage.ImportBatch

	peerOverview core.PeerOverview
	selectedPeer identity.NodeID
	pairOpen     bool
	pairInvite   *peer.PairingInvite
	pairJoinAddr *ui.Signal[string]
	pairJoinCode *ui.Signal[string]
	pairErr      string

	backupRules  []storage.BackupRule
	latestDrill  *storage.RestoreDrillRecord
	backupNotice string

	optProbe      *optimizer.ProbeReport
	optPolicy     storage.OptimizerPolicy
	optJobs       []storage.OptimizerJob
	optRecoveries []storage.OptimizerRecovery
	optNotice     string

	locked     bool
	lockPINBuf string
	lockErr    string
	diagNotice string

	mobile *mobileState

	status      core.NodeStatus
	libraries   []storage.Library
	catalogPage core.CatalogSummaryPage
	continueW   []storage.EditionProgress
	favorites   []storage.FavoriteRecord
	history     []storage.WatchHistoryEntry

	selectedWork   identity.MediaID
	workDetail     *core.WorkDetail
	selectedEd     identity.EditionID
	playerMediaID  identity.MediaID
	playerEdID     identity.EditionID
	playerFilePath string
	playerStream   string
	playerSources  []resolver.Candidate
	playerActive   *resolver.Candidate
	playerErr      string
	videoPlayer    *ui.VideoPlayer
	playerRates    []float64
	playerRateIdx  int
	playerPopped   bool

	settingsOpen bool
	settingsTab  int // 0: General, 1: Privacy & Diagnostics

	setupName     *ui.Signal[string]
	setupRoot     *ui.Signal[string]
	setupOrganize bool
	setupErr      string
}

// New creates a Momo MyGo desktop App backed by node and local API address apiAddr.
// Inputs: node, apiAddr (loopback address for Diagnostics), and dir for gui.json.
// Returns: an initialized App ready for Start and Focus.
func New(node *core.Node, apiAddr, dir string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	p := loadPrefs(dir)
	if node != nil && node.Config().PrivacyBlur {
		p.PrivacyBlur = true
	}
	a := &App{
		node:            node,
		apiAddr:         apiAddr,
		dir:             dir,
		ctx:             ctx,
		cancel:          cancel,
		rev:             ui.NewSignal(uint64(0)),
		prefs:           p,
		page:            pageHome,
		libraryScope:    "all",
		libraryGrid:     true,
		libraryPageNum:  1,
		searchInput:     ui.NewSignal(""),
		exploreKind:     storage.EntityPerformer,
		exploreSearch:   ui.NewSignal(""),
		editTitle:       ui.NewSignal(""),
		editStudio:      ui.NewSignal(""),
		editSeries:      ui.NewSignal(""),
		editDate:        ui.NewSignal(""),
		editPerformers:  ui.NewSignal(""),
		editTags:        ui.NewSignal(""),
		editSynopsis:    ui.NewSignal(""),
		editLockFields:  ui.NewSignal(true),
		coverBitmaps:    map[string]*ui.Bitmap{},
		coverLoading:    map[string]bool{},
		organizeTpl:     ui.NewSignal(organize.DefaultTemplate),
		importPeachPath: ui.NewSignal(""),
		importJFURL:     ui.NewSignal(""),
		importJFUser:    ui.NewSignal(""),
		importJFToken:   ui.NewSignal(""),
		importMeta:      ui.NewSignal(true),
		importFavs:      ui.NewSignal(true),
		importProg:      ui.NewSignal(true),
		pairJoinAddr:    ui.NewSignal(""),
		pairJoinCode:    ui.NewSignal(""),
		playerRates:     []float64{0.75, 1.0, 1.25, 1.5, 2.0},
		playerRateIdx:   1,
		setupName:       ui.NewSignal(L.SetupLibNameDefault()),
		setupRoot:       ui.NewSignal(""),
	}
	a.later = a.onMain
	a.async = func(fn func()) { go fn() }
	return a
}

// Prefs returns the current UI preferences.
func (a *App) Prefs() Prefs { return a.prefs }

// ApplyTheme configures MyGo's global window appearance from theme ("system", "light", "dark").
func ApplyTheme(theme string) {
	switch theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) pal() *palette { return palFor(a.prefs.Accent) }

func (a *App) machineName() string {
	if runtime.GOOS == "darwin" {
		return L.ThisMac()
	}
	return L.ThisPC()
}

func loadPrefs(dir string) Prefs {
	p := defaultPrefs()
	if dir == "" {
		return p
	}
	if b, err := os.ReadFile(filepath.Join(dir, "gui.json")); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

func (a *App) savePrefs(p Prefs) {
	a.prefs = p
	if a.dir != "" {
		b, _ := json.MarshalIndent(p, "", "  ")
		tmp := filepath.Join(a.dir, "gui.json.tmp")
		if os.MkdirAll(a.dir, 0o700) == nil && os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, filepath.Join(a.dir, "gui.json"))
		}
	}
	a.changed()
	a.tray.refresh()
}

func (a *App) onMain(fn func()) {
	mygo.RunOnMain(func() {
		fn()
		a.changed()
		a.tray.refresh()
	})
}

func (a *App) changed() { a.rev.Update(func(n uint64) uint64 { return n + 1 }) }

func (a *App) act(fn func()) func() {
	return func() {
		fn()
		a.changed()
	}
}

func (a *App) region(key func() any, fn func()) {
	ui.DynamicOn(func() any {
		a.rev.Get()
		return key()
	}, func(any) { fn() })
}

func show[K comparable](a *App, model func() K, view func(K)) {
	ui.DynamicOn(func() K {
		a.rev.Get()
		return model()
	}, view)
}

// Start subscribes to node changes and loads initial data from SQLite.
func (a *App) Start() {
	if a.node == nil {
		return
	}
	a.unsub = a.node.Subscribe(func() {
		a.Refresh()
	})
	a.Refresh()
}

// Stop unsubscribes from node events, closes any active video player, and
// cancels background work.
func (a *App) Stop() {
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	a.closeVideoPlayer()
	a.closeMobileExo()
	a.cancel()
}

// Refresh reloads status, libraries, current catalog page, entities,
// favorites, history, and active work detail off the UI thread.
func (a *App) Refresh() {
	if a.node == nil {
		return
	}
	scope := a.libraryScope
	query := strings.TrimSpace(a.searchInput.Peek())
	pageNum := a.libraryPageNum
	if pageNum < 1 {
		pageNum = 1
	}
	filter := a.activeFilter
	exploreKind := a.exploreKind
	if exploreKind == "" {
		exploreKind = storage.EntityPerformer
	}
	exploreQuery := strings.TrimSpace(a.exploreSearch.Peek())
	selWork := a.selectedWork
	a.async(func() {
		ctx := a.ctx
		st, err := a.node.Status(ctx)
		if err != nil {
			return
		}
		libs, _ := a.node.ListLibraries(ctx)
		var cat core.CatalogSummaryPage
		hasFacet := filter.StudioID != "" || filter.PerformerID != "" || filter.SeriesID != "" || filter.TagID != ""
		if hasFacet || (query != "" && scope != "remote") {
			f := filter
			f.Query = query
			f.Page = pageNum
			f.PageSize = 24
			if hasFacet || scope == "local" {
				cat, _ = a.node.SearchWorks(ctx, f)
			} else {
				cat, _ = a.node.SearchGlobalWorks(ctx, f)
			}
		} else {
			cat, _ = a.node.ListCatalogPage(ctx, storage.CatalogQuery{
				Scope:    scope,
				Query:    query,
				Page:     pageNum,
				PageSize: 24,
			})
		}
		entItems, entTotal, _ := a.node.ListEntities(ctx, exploreKind, exploreQuery, 48, 0)
		cw, _ := a.node.Store().ListContinueWatching(ctx, 8)
		favs, _, _ := a.node.Store().ListFavorites(ctx, 48, 0)
		hist, _ := a.node.Store().ListWatchHistory(ctx, 50, 0)
		provs, _ := a.node.ListFetchProviders(ctx)
		revs, _ := a.node.ListReviewItems(ctx, "pending", 50)
		batches, _ := a.node.ListOrganizeBatches(ctx, "", 20)
		tasks, _ := a.node.ListTasks(ctx, 50)
		impBatches, _ := a.node.ListImportBatches(ctx, 20)
		peerOv, _ := a.node.ListPeers(ctx)
		bRules, _ := a.node.ListBackupRules(ctx)
		bDrill, _ := a.node.LatestRestoreDrill(ctx)
		oJobs, _ := a.node.ListOptimizerJobs(ctx, 20)
		oRecs, _ := a.node.ListOptimizerRecoveries(ctx)
		var oPol storage.OptimizerPolicy
		if len(libs) > 0 {
			oPol, _ = a.node.GetOptimizerPolicy(ctx, libs[0].LibraryID)
		}

		var detail *core.WorkDetail
		if selWork != "" {
			if d, err := a.node.GetWorkDetail(ctx, selWork); err == nil {
				detail = &d
			}
		}
		a.later(func() {
			a.status = st
			a.libraries = libs
			a.catalogPage = cat
			a.exploreItems = entItems
			a.exploreTotal = entTotal
			a.continueW = cw
			a.favorites = favs
			a.history = hist
			a.fetchProviders = provs
			a.reviewItems = revs
			a.organizeBatches = batches
			a.tasks = tasks
			a.importBatches = impBatches
			a.peerOverview = peerOv
			a.backupRules = bRules
			a.latestDrill = bDrill
			a.optJobs = oJobs
			a.optRecoveries = oRecs
			if oPol.LibraryID != "" {
				a.optPolicy = oPol
			}
			if a.selectedPeer == "" && len(peerOv.Paired) > 0 {
				a.selectedPeer = peerOv.Paired[0].NodeID
			}
			if a.selectedReview == "" && len(revs) > 0 {
				a.selectedReview = revs[0].ReviewID
			}
			a.workDetail = detail
			if detail != nil && a.selectedEd == "" && len(detail.Editions) > 0 {
				a.selectedEd = detail.Editions[0].Edition.EditionID
			}
		})
	})
}

// triggerScanAll runs an incremental scan of all registered local libraries in
// the background and refreshes the UI on completion.
func (a *App) triggerScanAll() {
	if a.node == nil || a.scanning {
		return
	}
	a.scanning = true
	a.changed()
	a.async(func() {
		rep, err := a.node.ScanAllLibraries(a.ctx)
		a.later(func() {
			a.scanning = false
			if err == nil {
				r := rep
				a.lastScan = &r
			}
		})
		a.Refresh()
	})
}

// coverBitmapForWork returns a cached *ui.Bitmap for a local or on-demand
// remote cover asset, fetching over mTLS 1.3 and caching on disk when needed.
func (a *App) coverBitmapForWork(mediaID identity.MediaID, assetName string) *ui.Bitmap {
	if a.prefs.PrivacyBlur || a.node == nil {
		return nil
	}
	key := assetName
	if key == "" && mediaID != "" {
		key = "remote:" + string(mediaID)
	}
	if key == "" {
		return nil
	}
	if bmp, ok := a.coverBitmaps[key]; ok {
		return bmp
	}
	if a.coverLoading[key] {
		return nil
	}
	a.coverLoading[key] = true
	a.async(func() {
		abs, err := a.node.CoverOrRemoteCachePath(a.ctx, mediaID, assetName)
		if err != nil {
			a.later(func() { delete(a.coverLoading, key) })
			return
		}
		f, err := os.Open(abs)
		if err != nil {
			a.later(func() { delete(a.coverLoading, key) })
			return
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		a.later(func() {
			delete(a.coverLoading, key)
			if err == nil && img != nil {
				a.coverBitmaps[key] = ui.NewBitmap(img)
			}
		})
	})
	return nil
}

// coverBitmapFor returns a cached *ui.Bitmap for assetName, or starts an
// asynchronous decode off the UI thread and returns nil until ready.
func (a *App) coverBitmapFor(assetName string) *ui.Bitmap {
	if assetName == "" || a.prefs.PrivacyBlur || a.node == nil {
		return nil
	}
	if bmp, ok := a.coverBitmaps[assetName]; ok {
		return bmp
	}
	if a.coverLoading[assetName] {
		return nil
	}
	a.coverLoading[assetName] = true
	a.async(func() {
		abs, err := a.node.CoverAssetPath(assetName)
		if err != nil {
			a.later(func() { delete(a.coverLoading, assetName) })
			return
		}
		f, err := os.Open(abs)
		if err != nil {
			a.later(func() { delete(a.coverLoading, assetName) })
			return
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		a.later(func() {
			delete(a.coverLoading, assetName)
			if err == nil && img != nil {
				a.coverBitmaps[assetName] = ui.NewBitmap(img)
			}
		})
	})
	return nil
}

func (a *App) filterLibraryByEntity(kind, id, label string) {
	a.activeFilter = storage.WorkFilter{}
	switch kind {
	case storage.EntityStudio:
		a.activeFilter.StudioID = id
	case storage.EntityPerformer:
		a.activeFilter.PerformerID = id
	case storage.EntitySeries:
		a.activeFilter.SeriesID = id
	case storage.EntityTag:
		a.activeFilter.TagID = id
	}
	a.activeFilterLabel = label
	a.libraryPageNum = 1
	a.page = pageLibrary
	a.changed()
	a.Refresh()
}

func (a *App) clearLibraryFilter() {
	a.activeFilter = storage.WorkFilter{}
	a.activeFilterLabel = ""
	a.libraryPageNum = 1
	a.changed()
	a.Refresh()
}

// Focus opens or brings the main window to the foreground (main thread).
func (a *App) Focus() {
	if a.window == nil {
		if runtime.GOOS == "android" {
			a.window = mygo.NewWindow(mygo.WindowOptions{
				Title:   L.AppTitle(),
				Content: ui.View(a.MobileView),
			})
			a.window.OnHide(func() {
				if a.prefs.Lock.Enabled {
					a.locked = true
					a.changed()
				}
			})
		} else {
			a.window = mygo.NewWindow(titleBarOptions(mygo.WindowOptions{
				Title:     L.AppTitle(),
				Width:     1240,
				Height:    800,
				MinWidth:  920,
				MinHeight: 620,
				Content:   ui.View(a.view),
			}))
		}
		a.window.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				a.window = nil
				return
			}
			if a.tray == nil || a.prefs.CloseQuits {
				a.quitting = true
				a.window = nil
				mygo.App.Quit()
				return
			}
			a.window = nil
		})
	}
	a.window.Show()
	a.window.Focus()
}

func (a *App) handleClose() {
	if a.window == nil {
		return
	}
	if a.quitting || a.tray == nil || a.prefs.CloseQuits {
		a.window.Close()
		mygo.App.Quit()
		return
	}
	a.window.Hide()
}

// Quit closes all windows, releases the video player, and exits the application.
func (a *App) Quit() {
	a.quitting = true
	a.closeVideoPlayer()
	if a.playerW != nil {
		a.playerW.Close()
		a.playerW = nil
	}
	if a.window != nil {
		a.window.Close()
		a.window = nil
	}
	mygo.App.Quit()
}

func (a *App) togglePrivacy() {
	p := a.prefs
	p.PrivacyBlur = !p.PrivacyBlur
	a.savePrefs(p)
	if a.node != nil {
		blur := p.PrivacyBlur
		a.async(func() { _ = a.node.SetPrivacyBlur(blur) })
	}
}

func (a *App) toggleTheme() {
	p := a.prefs
	if p.Theme == "dark" {
		p.Theme = "light"
	} else {
		p.Theme = "dark"
	}
	ApplyTheme(p.Theme)
	a.savePrefs(p)
}

func (a *App) openWork(mid identity.MediaID) {
	a.selectedWork = mid
	a.selectedEd = ""
	a.editingWork = false
	a.nfoNotice = ""
	a.nfoConflict = false
	a.page = pageWorkDetail
	a.changed()
	a.Refresh()
}

func (a *App) openWorkEdition(mid identity.MediaID, edID identity.EditionID) {
	a.selectedWork = mid
	a.selectedEd = edID
	a.editingWork = false
	a.nfoNotice = ""
	a.nfoConflict = false
	a.page = pageWorkDetail
	a.changed()
	a.Refresh()
}
