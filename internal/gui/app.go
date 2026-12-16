// Package gui implements Momo MyGo's native MyGo 1.0 desktop interface.
// Every field of App is read and written on the main thread; background core
// operations marshal updates back via App.later (mygo.RunOnMain).
package gui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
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
	Theme          string `json:"theme"`    // "system", "light", "dark"
	Language       string `json:"language"` // "", "en", "zh-Hans", "zh-Hant", "ja"
	Accent         string `json:"accent"`   // "" (system) or "peach"
	NavLayout      string `json:"navLayout"`
	SidebarRail    bool   `json:"sidebarRail"`
	PlayerDetached bool   `json:"playerDetached"`
	CloseQuits     bool   `json:"closeQuits"`
	PrivacyBlur    bool   `json:"privacyBlur"`
	SkippedSetup   bool   `json:"skippedSetup"`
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

	page         page
	libraryScope string // "all", "local", "remote"
	libraryGrid  bool
	searchInput  *ui.Signal[string]

	status      core.NodeStatus
	libraries   []storage.Library
	catalogPage core.CatalogSummaryPage
	continueW   []storage.EditionProgress
	favorites   []storage.FavoriteRecord
	history     []storage.WatchHistoryEntry

	selectedWork  identity.MediaID
	workDetail    *core.WorkDetail
	selectedEd    identity.EditionID
	playerMediaID identity.MediaID
	playerEdID    identity.EditionID
	playerPopped  bool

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
		node:         node,
		apiAddr:      apiAddr,
		dir:          dir,
		ctx:          ctx,
		cancel:       cancel,
		rev:          ui.NewSignal(uint64(0)),
		prefs:        p,
		page:         pageHome,
		libraryScope: "all",
		libraryGrid:  true,
		searchInput:  ui.NewSignal(""),
		setupName:    ui.NewSignal(L.SetupLibNameDefault()),
		setupRoot:    ui.NewSignal(""),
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

// Stop unsubscribes from node events and cancels background work.
func (a *App) Stop() {
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	a.cancel()
}

// Refresh reloads status, libraries, current catalog page, favorites, history,
// and active work detail off the UI thread.
func (a *App) Refresh() {
	if a.node == nil {
		return
	}
	scope := a.libraryScope
	query := a.searchInput.Peek()
	selWork := a.selectedWork
	a.async(func() {
		ctx := a.ctx
		st, err := a.node.Status(ctx)
		if err != nil {
			return
		}
		libs, _ := a.node.ListLibraries(ctx)
		cat, _ := a.node.ListCatalogPage(ctx, storage.CatalogQuery{
			Scope:    scope,
			Query:    query,
			Page:     1,
			PageSize: 48,
		})
		cw, _ := a.node.Store().ListContinueWatching(ctx, 8)
		favs, _, _ := a.node.Store().ListFavorites(ctx, 48, 0)
		hist, _ := a.node.Store().ListWatchHistory(ctx, 50, 0)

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
			a.continueW = cw
			a.favorites = favs
			a.history = hist
			a.workDetail = detail
			if detail != nil && a.selectedEd == "" && len(detail.Editions) > 0 {
				a.selectedEd = detail.Editions[0].Edition.EditionID
			}
		})
	})
}

// Focus opens or brings the main window to the foreground (main thread).
func (a *App) Focus() {
	if a.window == nil {
		a.window = mygo.NewWindow(titleBarOptions(mygo.WindowOptions{
			Title:     L.AppTitle(),
			Width:     1240,
			Height:    800,
			MinWidth:  920,
			MinHeight: 620,
			Content:   ui.View(a.view),
		}))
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

// Quit closes all windows and exits the application.
func (a *App) Quit() {
	a.quitting = true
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
	a.page = pageWorkDetail
	a.changed()
	a.Refresh()
}

func (a *App) openPlayer(mid identity.MediaID, edID identity.EditionID) {
	a.playerMediaID = mid
	a.playerEdID = edID
	if a.prefs.PlayerDetached {
		a.popOutPlayer()
		return
	}
	a.playerPopped = false
	a.page = pagePlayer
	a.changed()
}

func (a *App) popOutPlayer() {
	a.playerPopped = true
	if a.window != nil {
		if a.playerW == nil {
			a.playerW = mygo.NewWindow(mygo.WindowOptions{
				Title:     L.PlayerTitle(),
				Width:     960,
				Height:    600,
				MinWidth:  640,
				MinHeight: 400,
				Content:   ui.View(a.detachedPlayerView),
			})
			a.playerW.OnClose(func(e *mygo.CloseEvent) {
				a.playerW = nil
				a.playerPopped = false
				a.changed()
			})
		}
		a.playerW.Show()
		a.playerW.Focus()
	}
	a.changed()
}

func (a *App) dockPlayer() {
	if a.playerW != nil {
		a.playerW.Close()
		a.playerW = nil
	}
	a.playerPopped = false
	a.page = pagePlayer
	a.changed()
}
