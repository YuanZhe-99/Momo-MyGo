// Package gui implements Momo MyGo's native MyGo 1.0 desktop interface.
// Every field of App is read and written on the main thread; background core
// operations marshal updates back via App.later (mygo.RunOnMain).
package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/privacy"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
	"github.com/YuanZhe-99/MyGo-UI/reactive"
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
	pageDuplicates
	pageSources
	pageImport
	pageBackup
	pageOptimizer
	pageNodes
	pageTasks
	pagePlayer
	pageDownloads
	pageOnline
)

const (
	navSidebar = ""
	navTabs    = "tabs"

	accentSystem = ""
	accentPeach  = "peach"
)

// Prefs stores UI-only preferences in gui.json inside the node data dir.
type Prefs struct {
	Sites                 map[string]sitePreference `json:"sites,omitempty"`
	Library               libraryPrefs              `json:"library"`
	Gestures              gesturePrefs              `json:"gestures"`
	Theme                 string                    `json:"theme"`    // "system", "light", "dark"
	Language              string                    `json:"language"` // "", "en", "zh-Hans", "zh-Hant", "ja"
	Accent                string                    `json:"accent"`   // "" (system) or "peach"
	NavLayout             string                    `json:"navLayout"`
	SidebarRail           bool                      `json:"sidebarRail"`
	PlayerDetached        bool                      `json:"playerDetached"`
	ExternalPlayerDefault bool                      `json:"externalPlayerDefault"`
	PlayerVolume          *float64                  `json:"playerVolume,omitempty"`
	PlayerMuted           bool                      `json:"playerMuted,omitempty"`
	SourcePolicy          string                    `json:"sourcePolicy"` // "", "best", "quality", "fastest"
	StartMinimized        bool                      `json:"startMinimized"`
	CloseQuits            bool                      `json:"closeQuits"`
	HideDockWhenClosed    bool                      `json:"hideDockWhenClosed"`
	NotificationsDisabled bool                      `json:"notificationsDisabled"`
	RedactedNotifications *bool                     `json:"redactedNotifications,omitempty"`
	PrivacyBlur           bool                      `json:"privacyBlur"`
	SkippedSetup          bool                      `json:"skippedSetup"`
	Autostart             bool                      `json:"autostart"`
	Lock                  privacy.LockState         `json:"lock"`
}

// defaultPrefs supplies defaults for new profiles and missing preference fields.
func defaultPrefs() Prefs {
	redacted := true
	return Prefs{
		Theme:                 "system",
		StartMinimized:        true,
		SourcePolicy:          resolver.PolicyBestOverall,
		RedactedNotifications: &redacted,
	}
}

// StartInTray keeps manual launches visible and requires a way to reopen a hidden window.
func (p Prefs) StartInTray(openedAtLogin, trayAvailable bool) bool {
	return openedAtLogin && p.StartMinimized && trayAvailable
}

// notificationsRedacted reports whether redacted notifications/logs are enabled (default true).
func (p Prefs) notificationsRedacted() bool {
	if p.RedactedNotifications == nil {
		return true
	}
	return *p.RedactedNotifications
}

// effectivePlayerVolume returns the persisted desktop player volume in [0, 1],
// defaulting to 1.0 when unset while distinguishing an explicit 0% level.
func (p Prefs) effectivePlayerVolume() float64 {
	if p.PlayerVolume == nil {
		return 1.0
	}
	v := *p.PlayerVolume
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// effectiveSourcePolicy returns a valid resolver source selection policy.
func (p Prefs) effectiveSourcePolicy() string {
	switch p.SourcePolicy {
	case resolver.PolicyHighestQuality, resolver.PolicyFastestStart, resolver.PolicyBestOverall:
		return p.SourcePolicy
	default:
		return resolver.PolicyBestOverall
	}
}

// scanProgress summarizes the currently active library scan task for inline
// scan bars and first-scan empty states.
type scanProgress struct {
	Active      bool
	TaskID      string
	LibraryID   string
	Title       string
	Detail      string
	ProgressPct int
}

// App owns the desktop GUI state and connects views to core.Node.
type App struct {
	keepRunningFn    func(string) func()
	firstForeground  func()
	node             *core.Node
	apiAddr          string
	dir              string
	ctx              context.Context
	cancel           context.CancelFunc
	unsub            func()
	unsubSyncProg    func()
	later            func(func())
	async            func(func())
	skipAutoChange   bool
	window           *mygo.Window
	playerW          *mygo.Window
	tray             *Tray
	liveDesktop      bool
	demand           reactive.Demand
	started          bool
	mainVisible      bool
	playerVisible    bool
	foreground       bool
	suspended        bool
	screenLocked     bool
	idleTimer        *time.Timer
	pageCtx          context.Context
	pageCancel       context.CancelFunc
	removePower      []func()
	refreshCancel    context.CancelFunc
	refreshDomains   dataDomains
	discoveryPending bool
	discoveryCancel  context.CancelFunc
	refreshActive    dataDomains
	peerReadError    string
	quitting         bool
	keepRun          func()
	playAwake        func()
	keepAwakeFn      func(string, bool) func()
	shutdownHook     func()

	rev   *ui.Signal[uint64]
	prefs Prefs

	page                page
	nav                 navigation
	libraryScope        string // "all", "local", "remote"
	libraryNodeID       identity.NodeID
	libraryFilterID     identity.LibraryID
	libraryAV1Only      bool
	libraryPlayableOnly bool
	libraryMissingOnly  bool
	libraryPruneConfirm bool
	libraryPruneBusy    bool
	offlineSummary      core.OfflineFilesSummary
	libraryGrid         bool
	librarySeed         uint64
	libraryPageNum      int
	librarySelected     map[identity.MediaID]bool
	libraryBulkNotice   string
	searchInput         *ui.Signal[string]

	paletteOpen     bool
	paletteSearch   uint64
	paletteQuery    *ui.Signal[string]
	paletteWorks    []core.CatalogSummary
	paletteEntities []storage.EntityItem

	activeFilter      storage.WorkFilter
	activeFilterLabel string

	scanning bool
	scanErr  string
	lastScan *scanner.ScanReport

	exploreKind     string
	exploreSearch   *ui.Signal[string]
	exploreItems    []storage.EntityItem
	exploreTotal    int
	mergeSourceID   string
	mergeSourceName string

	editingWork         bool
	editCode            *ui.Signal[string]
	editTitle           *ui.Signal[string]
	editTranslatedTitle *ui.Signal[string]
	editStudio          *ui.Signal[string]
	editSeries          *ui.Signal[string]
	editDate            *ui.Signal[string]
	editPerformers      *ui.Signal[string]
	editTags            *ui.Signal[string]
	editSynopsis        *ui.Signal[string]
	editLockFields      *ui.Signal[bool]
	nfoNotice           string
	nfoConflict         bool

	coverBitmaps map[string]*ui.Bitmap
	coverLoading map[string]*coverLoad
	coverPending []*coverLoad
	coverRunning int
	coverPeers   []storage.PairedPeer

	fetchProviders      []storage.FetchProviderRecord
	fetchCatFilter      string
	fetchCredProv       string
	fetchCredKey        *ui.Signal[string]
	fetchCredNotice     string
	fetchEndpointIn     *ui.Signal[string]
	fetchEndpointPrv    string
	fetchCustomName     *ui.Signal[string]
	fetchCustomURL      *ui.Signal[string]
	fetchFieldPrios     map[string][]string
	fetchPrioInputs     map[string]*ui.Signal[string]
	reviewItems         []storage.ReviewItem
	reviewFilter        string // "", "conflict", "edition"
	reviewPicks         map[string]string
	selectedReview      string
	organizeTpl         *ui.Signal[string]
	organizeUnknownYear *ui.Signal[string]
	organizeMissingCode *ui.Signal[string]
	organizePlan        *organize.Plan
	organizeBatches     []storage.OrganizeBatch
	organizeNotice      string
	tasks               []storage.TaskRecord
	taskFilter          string // "", "running", "needs_attention", "completed"

	importPeachPath *ui.Signal[string]
	importJFURL     *ui.Signal[string]
	importJFUser    *ui.Signal[string]
	importJFToken   *ui.Signal[string]
	importMeta      *ui.Signal[bool]
	importFavs      *ui.Signal[bool]
	importProg      *ui.Signal[bool]
	importMappings  [][2]string
	importMapSrc    *ui.Signal[string]
	importMapDst    *ui.Signal[string]
	importPreview   *migrate.PreviewReport
	importErr       string
	importBatches   []storage.ImportBatch

	peerOverview        core.PeerOverview
	networkStatus       peer.NetworkStatus
	selectedPeer        identity.NodeID
	pairOpen            bool
	pairTab             int // 0: Show QR & code, 1: Join LAN, 2: Manual URI
	pairInvite          *peer.PairingInvite
	pairQRURI           string
	pairQRBmp           *ui.Bitmap
	stopInviteWatch     func() bool
	pairCopied          bool
	pairJoinAddr        *ui.Signal[string]
	pairJoinCode        *ui.Signal[string]
	pairErr             string
	downloadStartFailed bool
	downloadStarting    bool
	downloadNotice      atomic.Pointer[[2]string]
	downloadDraft       *mediagui.DownloadDraft

	backupRules        []storage.BackupRule
	backupCopies       []storage.BackupCopy
	backupFormOpen     bool
	bkEditRuleID       string
	bkLibID            identity.LibraryID
	bkPeerID           identity.NodeID
	bkMode             string
	bkStudio           *ui.Signal[string]
	bkTag              *ui.Signal[string]
	bkCategory         *ui.Signal[string]
	bkEdition          *ui.Signal[string]
	bkRateKB           *ui.Signal[string]
	bkQuotaGB          *ui.Signal[string]
	bkScheduleHours    int
	bkMirrorDelete     bool
	bkManualIDs        []identity.MediaID
	bkPassphrase       *ui.Signal[string]
	bkMirrorPreviewID  string
	bkMirrorCandidates []storage.BackupCopy
	metaSnapshots      []storage.BackupMetadataSnapshot
	latestDrill        *storage.RestoreDrillRecord
	backupNotice       string

	selectedOrgLib    identity.LibraryID
	selectedFetchLib  identity.LibraryID
	selectedOptLib    identity.LibraryID
	selectedLibraryID identity.LibraryID
	selectedDeviceID  identity.NodeID

	// Wave 2B explicit multi-step import and symmetric sync UI state.
	importStep           int
	importTargetLibID    string
	importPeachDir       string
	syncSelectedLibID    string
	syncInitModalOpen    bool
	syncInitPeerID       string
	syncInitMode         string
	syncInitEncodePolicy string
	syncWarnings         []mediagui.SyncWarning

	optProbe         *optimizer.ProbeReport
	optRemoteWorkers []core.RemoteWorkerCap
	optWorkersProbed bool
	optPolicy        storage.OptimizerPolicy
	optJobs          []storage.OptimizerJob
	optRecoveries    []storage.OptimizerRecovery
	optNotice        string

	locked           bool
	lockPINBuf       string
	lockErr          string
	lockSetupMode    string // "", "enable", "disable"
	lockSetupFirst   *ui.Signal[string]
	lockSetupConfirm *ui.Signal[string]
	lockSetupErr     string
	lastActivity     time.Time
	diagNotice       string

	mobile         *mobileState
	online         *onlineState
	resources      *resourceState
	webPlayer      *webPlayerState
	webClient      *webmedia.Client
	pageRenderer   web.PageRenderer
	activeRenderer atomic.Pointer[web.PageRenderer]
	stopRenderer   context.CancelFunc

	refreshMu               sync.Mutex
	refreshInFlight         bool
	refreshPending          bool
	refreshPendingImmediate bool
	refreshTimer            *time.Timer
	refreshTimerGen         uint64
	refreshMinInterval      time.Duration
	lastRefreshDone         time.Time
	subNotifyQueued         atomic.Bool
	pendingChangeKinds      atomic.Uint32

	refreshSeq     uint64
	status         core.NodeStatus
	libraries      []storage.Library
	catalogPage    core.CatalogSummaryPage
	continueW      []storage.EditionProgress
	favorites      []storage.FavoriteRecord
	favTab         int // 0: Favorites, 1: Rated 5★, 2: Custom lists
	favSelectedID  string
	favListMembers map[string][]identity.MediaID
	history        []storage.WatchHistoryEntry
	histFilter     string // "", "in_progress", "completed"
	customLists    []storage.CustomList
	newListName    *ui.Signal[string]
	workLabels     map[identity.MediaID]core.WorkLabel

	selectedWork           identity.MediaID
	workDetail             *core.WorkDetail
	workDetailSources      []resolver.Candidate
	workDetailOfflinePeers []storage.PairedPeer
	workDetailCustomLists  map[string]bool
	workDetailListPicker   bool
	workDetailFetchOpen    bool
	workDetailNotice       string
	selectedEd             identity.EditionID
	playerMediaID          identity.MediaID
	playerEdID             identity.EditionID
	playerFilePath         string
	playerStream           string
	playerSources          []resolver.Candidate
	playerActive           *resolver.Candidate
	playerFailedNodes      map[identity.NodeID]bool
	playerErr              string
	videoPlayer            *ui.VideoPlayer
	playerSeekSig          *ui.Signal[float64]
	playerVolSig           *ui.Signal[float64]
	playerRates            []float64
	playerRateIdx          int
	playerPopped           bool

	settingsOpen     bool
	settingsTab      int
	settingsSearch   *ui.Signal[string]
	diagBundle       *core.DiagnosticsBundle
	localSnapshots   []updater.BackupInfo
	appUpdate        *mygo.Update
	updateBusy       bool
	updateInstalling bool
	updateProgress   float64
	updateNotice     string

	setupName     *ui.Signal[string]
	setupRoot     *ui.Signal[string]
	setupOrganize bool
	setupBusy     bool
	setupErr      string
	setupStep     int // 0: Step 1 (Welcome / Add library), 1: Step 2 (SetupMore)
	addingLibrary bool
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
	if p.Lock.BlurOnStart {
		p.PrivacyBlur = true
	}
	startLocked := p.Lock.Enabled && p.Lock.PINHashHex != ""
	a := &App{
		node:                  node,
		apiAddr:               apiAddr,
		dir:                   dir,
		ctx:                   ctx,
		cancel:                cancel,
		rev:                   ui.NewSignal(uint64(0)),
		prefs:                 p,
		locked:                startLocked,
		lastActivity:          time.Now().UTC(),
		lockSetupFirst:        ui.NewSignal(""),
		lockSetupConfirm:      ui.NewSignal(""),
		settingsSearch:        ui.NewSignal(""),
		page:                  pageHome,
		libraryScope:          "all",
		libraryGrid:           !p.Library.List,
		librarySeed:           uint64(time.Now().UnixNano()),
		libraryPageNum:        1,
		librarySelected:       map[identity.MediaID]bool{},
		searchInput:           ui.NewSignal(""),
		paletteQuery:          ui.NewSignal(""),
		exploreKind:           storage.EntityPerformer,
		exploreSearch:         ui.NewSignal(""),
		editCode:              ui.NewSignal(""),
		editTitle:             ui.NewSignal(""),
		editTranslatedTitle:   ui.NewSignal(""),
		editStudio:            ui.NewSignal(""),
		editSeries:            ui.NewSignal(""),
		editDate:              ui.NewSignal(""),
		editPerformers:        ui.NewSignal(""),
		editTags:              ui.NewSignal(""),
		editSynopsis:          ui.NewSignal(""),
		editLockFields:        ui.NewSignal(true),
		coverBitmaps:          map[string]*ui.Bitmap{},
		coverLoading:          map[string]*coverLoad{},
		fetchCredKey:          ui.NewSignal(""),
		fetchEndpointIn:       ui.NewSignal(""),
		fetchCustomName:       ui.NewSignal(""),
		fetchCustomURL:        ui.NewSignal(""),
		fetchFieldPrios:       map[string][]string{},
		fetchPrioInputs:       map[string]*ui.Signal[string]{},
		reviewPicks:           map[string]string{},
		organizeTpl:           ui.NewSignal(organize.DefaultTemplate),
		organizeUnknownYear:   ui.NewSignal(""),
		organizeMissingCode:   ui.NewSignal(""),
		importPeachPath:       ui.NewSignal(""),
		importJFURL:           ui.NewSignal(""),
		importJFUser:          ui.NewSignal(""),
		importJFToken:         ui.NewSignal(""),
		importMeta:            ui.NewSignal(true),
		importFavs:            ui.NewSignal(true),
		importProg:            ui.NewSignal(true),
		importMapSrc:          ui.NewSignal(""),
		importMapDst:          ui.NewSignal(""),
		pairJoinAddr:          ui.NewSignal(""),
		pairJoinCode:          ui.NewSignal(""),
		bkMode:                storage.BackupFavorites,
		bkStudio:              ui.NewSignal(""),
		bkTag:                 ui.NewSignal(""),
		bkCategory:            ui.NewSignal(""),
		bkEdition:             ui.NewSignal(""),
		bkRateKB:              ui.NewSignal("0"),
		bkQuotaGB:             ui.NewSignal("0"),
		bkPassphrase:          ui.NewSignal(""),
		newListName:           ui.NewSignal(""),
		favListMembers:        map[string][]identity.MediaID{},
		workDetailCustomLists: map[string]bool{},
		workLabels:            map[identity.MediaID]core.WorkLabel{},
		playerSeekSig:         ui.NewSignal(0.0),
		playerVolSig:          ui.NewSignal(p.effectivePlayerVolume()),
		playerRates:           []float64{0.75, 1.0, 1.25, 1.5, 2.0},
		playerRateIdx:         1,
		setupName:             ui.NewSignal(L.SetupLibNameDefault()),
		setupRoot:             ui.NewSignal(""),
	}
	a.later = a.onMain
	a.keepRunningFn = mygo.Power.KeepRunning
	a.demand.OnChange = func(_ context.Context, on bool) {
		a.foreground = on
		a.syncForeground()
	}
	a.async = func(fn func()) { go fn() }
	if runtime.GOOS == "android" {
		a.refreshMinInterval = defaultRefreshCoalesceInterval
	}
	return a
}

// Prefs returns the current UI preferences.
func (a *App) Prefs() Prefs { return a.prefs }

// SetDesktopRuntime marks this App as attached to a live MyGo desktop runtime
// so background power assertions, update checks, and redacted notifications
// work even when started minimized to the system tray before a window opens.
func (a *App) SetDesktopRuntime(live bool) {
	a.liveDesktop = live
	a.refreshMu.Lock()
	if live || runtime.GOOS == "android" {
		a.refreshMinInterval = defaultRefreshCoalesceInterval
	} else {
		a.refreshMinInterval = 0
	}
	a.refreshMu.Unlock()
}

// uiErr formats an error for display in the interface, mapping sentinel lock,
// peer, sync, and library move errors to localized copy and scrubbing any
// filesystem paths or credentials.
func uiErr(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, privacy.ErrInvalidPINFormat):
		return L.LockPINPlaceholder()
	case errors.Is(err, privacy.ErrLockCooldown):
		return L.LockCooldown()
	case errors.Is(err, core.ErrMoveLibraryOffline):
		return L.WorkMoveErrOffline()
	case errors.Is(err, core.ErrMoveLibraryGuarded):
		return L.WorkMoveErrGuarded()
	case errors.Is(err, core.ErrMoveNothingToMove):
		return L.WorkMoveErrEmpty()
	case errors.Is(err, core.ErrInvalidMoveTarget):
		return L.WorkMoveErrInvalid()
	case errors.Is(err, core.ErrInvalidDisplayName):
		return L.SettingsDeviceNameInvalid()
	case errors.Is(err, peer.ErrPeerRevoked):
		return L.ErrPeerRevoked()
	case errors.Is(err, peer.ErrCertPinMismatch):
		return L.ErrCertPinMismatch()
	case errors.Is(err, peersync.ErrRootStillUnhealthy):
		return L.ErrSyncRootUnhealthy()
	case errors.Is(err, peersync.ErrRootOffline):
		return L.ErrSyncRootOffline()
	case errors.Is(err, peersync.ErrLibraryPaused):
		return L.ErrSyncLibraryPaused()
	case errors.Is(err, peersync.ErrMassDeleteUnconfirmed):
		return L.ErrSyncMassDeleteUnconfirmed()
	case errors.Is(err, peersync.ErrSyncForbidden):
		return L.ErrSyncForbidden()
	case errors.Is(err, peersync.ErrMobileSyncUnsupported):
		return L.ErrSyncMobileUnsupported()
	case errors.Is(err, peersync.ErrPlanStale), errors.Is(err, peersync.ErrPlanExpired):
		return L.SyncInitPlanStale()
	case errors.Is(err, peersync.ErrSyncRequestConflict):
		return L.ErrSyncRequestConflict()
	case errors.Is(err, peersync.ErrSyncRequestNotFound):
		return L.ErrSyncRequestNotFound()
	}
	return storage.RedactLog(err.Error())
}

// SetShutdownHook registers a callback invoked before relaunching (for signed
// updates or staged 3-DB restores) so the HTTP API and SQLite handles close cleanly.
func (a *App) SetShutdownHook(fn func()) { a.shutdownHook = fn }

func (a *App) hasDesktopRuntime() bool {
	return runtime.GOOS != "android" && (a.window != nil || a.tray != nil || a.liveDesktop)
}

func redactedNotificationLabel(kind, status string) string {
	switch privacy.NormalizeNotificationKind(kind) {
	case "scan":
		return L.NotifScanComplete()
	case "sync", "backup":
		switch status {
		case "request":
			return L.NotifSyncRequest()
		case "needs_attention", "paused", "failed", "warning":
			return L.NotifSyncWarning()
		}
		return L.NotifTaskComplete()
	default:
		return L.NotifTaskComplete()
	}
}

func (a *App) sendTaskNotification(kind, title, status string, count int) {
	if a.prefs.NotificationsDisabled || !a.hasDesktopRuntime() || !mygo.NotificationsSupported() {
		return
	}
	k := kind
	if k == "av1" {
		k = "optimizer"
	}
	normKind := privacy.NormalizeNotificationKind(k)
	body := title
	if a.prefs.notificationsRedacted() {
		body = privacy.FormatRedactedNotificationWithLabel(redactedNotificationLabel(normKind, status), count)
	}
	_ = mygo.NewNotification(mygo.NotificationOptions{
		ID:    "momo-task-" + normKind,
		Title: L.AppTitle(),
		Body:  body,
		Group: normKind,
	}).Show()
}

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
	if name := strings.TrimSpace(a.status.DisplayName); name != "" {
		return name
	}
	if a.node != nil {
		if name := strings.TrimSpace(a.node.Config().DisplayName); name != "" {
			return name
		}
	}
	return machineNameForOS(runtime.GOOS)
}

// machineNameForOS returns the localized display caption for this computer on
// goos ("darwin" -> This Mac, "linux" -> This Linux PC, otherwise This PC).
func machineNameForOS(goos string) string {
	switch goos {
	case "darwin":
		return L.ThisMac()
	case "linux":
		return L.ThisLinux()
	default:
		return L.ThisPC()
	}
}

var supportedLanguages = preferenceLanguages()

// resolveAppLanguage maps an explicit saved preference or live locale tag to a
// supported catalog language ("en", "zh-Hans", "zh-Hant", or "ja").
func resolveAppLanguage(pref, live string) string {
	for _, raw := range []string{pref, live} {
		tag := i18n.Normalize(raw)
		if tag == "" {
			continue
		}
		if matched := i18n.Match([]string{tag}, supportedLanguages); matched != "" {
			return matched
		}
	}
	return "en"
}

// effectiveLanguage follows the current window's locale when no preference overrides it.
func (a *App) effectiveLanguage() string {
	live := ui.Current().Locale()
	if live == "" {
		live = i18n.Locale()
	}
	if live == "" {
		live = mygo.App.Locale()
	}
	return resolveAppLanguage(a.prefs.Language, live)
}

// syncDefaultSetupName updates a.setupName to the localized default for lang
// (or the current locale when lang == "") only when it is still empty or equal
// to an unedited built-in default from any supported locale.
func (a *App) syncDefaultSetupName(lang string) {
	if a.setupName == nil {
		return
	}
	cur := strings.TrimSpace(a.setupName.Peek())
	isDefault := cur == ""
	if !isDefault {
		for _, code := range supportedLanguages {
			if cur == strings.TrimSpace(L.In(code).SetupLibNameDefault()) {
				isDefault = true
				break
			}
		}
	}
	if !isDefault {
		return
	}
	next := L.SetupLibNameDefault()
	if lang != "" {
		next = L.In(lang).SetupLibNameDefault()
	}
	if a.setupName.Peek() != next {
		a.setupName.Set(next)
	}
}

// chooseLanguage switches the UI language, keeps an unedited default setup
// library name synchronized, applies the locale to MyGo, and persists prefs.
func (a *App) chooseLanguage(lang string) {
	pr := a.prefs
	pr.Language = lang
	mygo.App.SetLocale(lang)
	a.syncDefaultSetupName(lang)
	a.savePrefs(pr)
}

// OnLocaleChanged updates locale-dependent defaults, triggers a UI redraw, and
// rebuilds the tray menu after a startup or OS-level locale change.
// Side effects: mutates a.setupName if unedited, bumps a.rev, refreshes tray.
func (a *App) OnLocaleChanged() {
	a.downloadNotice.Store(&[2]string{L.AppTitle(), L.DlNotify()})
	if a.playerW != nil {
		a.playerW.SetTitle(L.PlayerTitle())
	}
	a.syncDefaultSetupName("")
	a.changed()
	a.tray.refresh()
}

// activeScanTask returns a copy of the currently running "scan" task from
// a.tasks, or nil when no scan task is active.
func (a *App) activeScanTask() *storage.TaskRecord {
	for i := range a.tasks {
		if a.tasks[i].Kind == "scan" && a.tasks[i].Status == "running" {
			cp := a.tasks[i]
			return &cp
		}
	}
	return nil
}

// scanProgress returns the live scan summary derived from a.tasks and
// a.scanning for display in inline scan bars and first-scan empty states.
func (a *App) scanProgress() scanProgress {
	if tk := a.activeScanTask(); tk != nil {
		return scanProgress{
			Active:      true,
			TaskID:      tk.TaskID,
			LibraryID:   tk.LibraryID,
			Title:       tk.Title,
			Detail:      tk.Detail,
			ProgressPct: tk.ProgressPct,
		}
	}
	if a.scanning {
		return scanProgress{Active: true, ProgressPct: -1}
	}
	return scanProgress{ProgressPct: -1}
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
	a.armIdleLock()
	if a.dir != "" {
		if b, err := json.MarshalIndent(p, "", "  "); err == nil {
			_ = persistPrefs(a.dir, b)
		}
	}
	a.changed()
	a.tray.refresh()
}

// persistPrefs compares the actual file so a missing or failed save is retried.
func persistPrefs(dir string, data []byte) error {
	path := filepath.Join(dir, "gui.json")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() == int64(len(data)) &&
		(runtime.GOOS == "windows" || info.Mode().Perm() == 0o600) {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".gui-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (a *App) onMain(fn func()) {
	mygo.RunOnMain(func() {
		a.runOnMain(fn)
	})
}

func (a *App) runOnMain(fn func()) {
	prev := a.skipAutoChange
	a.skipAutoChange = false
	defer func() { a.skipAutoChange = prev }()
	fn()
	if !a.skipAutoChange {
		a.changed()
		a.tray.refresh()
	}
}

// laterQuiet marshals fn to the main thread without triggering an automatic
// a.changed() or tray refresh; callers invoke a.changed() only when state
// actually mutated. Keeps test overrides of a.later working without blocking.
func (a *App) laterQuiet(fn func()) {
	if a.later == nil {
		return
	}
	a.later(func() {
		a.skipAutoChange = true
		fn()
	})
}

func (a *App) changed() { a.rev.Update(func(n uint64) uint64 { return n + 1 }) }

func (a *App) touchActivity() {
	a.lastActivity = time.Now().UTC()
	a.armIdleLock()
}

func (a *App) act(fn func()) func() {
	return func() {
		a.touchActivity()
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

// BeforeQuit prepares the desktop app for an OS-initiated quit (Cmd+Q, Dock
// Quit, menu bar Quit, logout) by persisting playback progress and closing
// active players and auxiliary windows cleanly.
func (a *App) BeforeQuit() {
	a.quitting = true
	a.clearVerifications()
	a.leaveWebRoutes(true)
	a.savePlayerProgressSync()
	a.closeVideoPlayer()
	if a.playerW != nil {
		a.playerW.Close()
		a.playerW = nil
	}
}

// LockNow activates the App Lock overlay immediately if App Lock is configured.
func (a *App) LockNow() {
	a.setPlaybackAwake(false)
	if a.prefs.Lock.Enabled && a.prefs.Lock.PINHashHex != "" {
		a.cancelRefresh()
		if a.isPlayerFullscreen() || a.isDetachedPlayerFullscreen() {
			a.setPlayerFullscreen(false, a.playerPopped)
		}
		a.restoreMobileDisplay()
		a.enterLock()
		a.changed()
	}
}

// RefreshTray rebuilds the system tray / macOS menu bar status menu after a
// locale or preference change.
func (a *App) RefreshTray() {
	a.tray.refresh()
}

// OpenDeepLink handles incoming momo:// deep links (such as momo://pair?...)
// by bringing the window forward and pre-filling the Pair Device flow on both
// desktop and Android.
func (a *App) OpenDeepLink(uri string) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return
	}
	a.Focus()
	a.routeDeepLink(uri)
}

func (a *App) routeDeepLink(uri string) {
	uri = strings.TrimSpace(uri)
	if !strings.HasPrefix(strings.ToLower(uri), "momo://pair") {
		return
	}
	st := a.getSettingsState()
	if a.locked || st.pairSubmitting || a.removePeerOpen() || a.downgradeConfirmOpen() || a.settingsOpen {
		return
	}
	a.paletteOpen = false
	st.pairedName = ""
	st.target = nil
	a.pairJoinCode.Set("")
	if runtime.GOOS == "android" || a.mobile != nil {
		ms := a.ensureMobile()
		if ms.playing {
			a.mobileSaveProgressNow()
			a.endMobilePlaybackLoad()
			if ms.exo != nil {
				ms.exo.Pause()
			}
			a.restoreMobileDisplay()
			ms.playing = false
		}
		a.selectMobileTab(mobTabNodes)
		ms.pairOpen = true
		a.pairErr = ""
		a.pairJoinAddr.Set(uri)
		a.changed()
		return
	}
	a.navigateTo(pageNodes)
	a.pairOpen = true
	a.pairTab = 2
	a.pairErr = ""
	a.pairJoinAddr.Set(uri)
	a.changed()
}

// triggerScanAll runs an incremental scan of all registered local libraries in
// the background and refreshes the UI (including tasks) on completion.
func (a *App) triggerScanAll() {
	if a.node == nil || a.scanning {
		return
	}
	a.scanning = true
	a.scanErr = ""
	a.changed()
	a.tray.refresh()
	a.async(func() {
		rep, err := a.node.ScanAllLibraries(a.ctx)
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

// coverLoad represents demand for one bitmap in one page and cache lifetime.
type coverLoad struct {
	ctx        context.Context
	cancel     context.CancelFunc
	key, asset string
	media      identity.MediaID
	cache      map[string]*ui.Bitmap
	views      int
}

// observe keeps shared requests alive across same-frame row replacements.
func (job *coverLoad) observe() {
	c := ui.Current()
	job.views++
	ui.OnCleanup(func() {
		job.views--
		if job.views == 0 {
			c.Post(func() {
				if job.views == 0 {
					job.cancel()
				}
			})
		}
	})
}

// syncCoverPeers retires in-flight and decoded covers when a pairing is replaced.
// Peer snapshots are immutable, so compare their contents only on replacement.
func (a *App) syncCoverPeers() {
	next := a.peerOverview.Paired
	if len(next) == len(a.coverPeers) && (len(next) == 0 || &next[0] == &a.coverPeers[0]) {
		return
	}
	// Online status and display names can reorder an otherwise identical list.
	changed := len(next) != len(a.coverPeers)
	if !changed {
		previous := make(map[identity.NodeID]*storage.PairedPeer, len(a.coverPeers))
		for i := range a.coverPeers {
			p := &a.coverPeers[i]
			previous[p.NodeID] = p
		}
		for _, p := range next {
			old := previous[p.NodeID]
			if old == nil || p.CertSHA256 != old.CertSHA256 || !p.PairedAt.Equal(old.PairedAt) || p.GrantedPermVersion != old.GrantedPermVersion {
				changed = true
				break
			}
		}
	}
	if changed {
		for _, job := range a.coverLoading {
			job.cancel()
		}
		clear(a.coverLoading)
		a.coverPending = nil
		a.coverBitmaps = map[string]*ui.Bitmap{}
	}
	a.coverPeers = next
}

// coverBitmapForWork returns a decoded hit or enqueues one visible page request.
func (a *App) coverBitmapForWork(mediaID identity.MediaID, assetName string) *ui.Bitmap {
	if a.prefs.PrivacyBlur || !a.canReadPage() {
		return nil
	}
	a.syncCoverPeers()
	key := assetName
	if key == "" {
		if mediaID == "" || len(a.peerOverview.Paired) == 0 {
			return nil
		}
		key = "remote:" + string(mediaID)
	}
	if bmp, ok := a.coverBitmaps[key]; ok {
		return bmp
	}
	live := a.window != nil && (a.liveDesktop || runtime.GOOS == "android")
	if job := a.coverLoading[key]; job != nil && job.ctx.Err() == nil {
		if live {
			job.observe()
		}
		return nil
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return nil
	}
	job := &coverLoad{ctx: ctx, cancel: cancel, key: key, asset: assetName, media: mediaID, cache: a.coverBitmaps}
	if live {
		job.observe()
	}
	a.coverLoading[key] = job
	a.coverPending = append(a.coverPending, job)
	a.startCoverLoads()
	return nil
}

// startCoverLoads limits both workers and decoded images waiting on the UI thread.
func (a *App) startCoverLoads() {
	for a.coverRunning < 4 && len(a.coverPending) > 0 {
		job := a.coverPending[0]
		a.coverPending[0] = nil
		a.coverPending = a.coverPending[1:]
		if job.ctx.Err() != nil || !a.canReadPage() || a.prefs.PrivacyBlur {
			job.cancel()
			if a.coverLoading[job.key] == job {
				delete(a.coverLoading, job.key)
			}
			continue
		}
		a.coverRunning++
		node := a.node
		post := a.laterQuiet
		if a.liveDesktop || runtime.GOOS == "android" {
			// RunOnMain waits for dispatch. Never make node shutdown wait for it.
			post = func(fn func()) { go a.laterQuiet(fn) }
		}
		a.runRead(func() {
			bmp, err := job.decode(node)
			post(func() {
				a.coverRunning--
				defer job.cancel()
				defer a.startCoverLoads()
				a.syncCoverPeers()
				if a.coverLoading[job.key] != job {
					return
				}
				delete(a.coverLoading, job.key)
				if job.ctx.Err() != nil || errors.Is(err, context.Canceled) || !a.canReadPage() || a.prefs.PrivacyBlur {
					return
				}
				// A revocation may already have replaced the destination map.
				job.cache[job.key] = bmp
				if bmp != nil {
					a.changed()
				}
			})
		})
	}
}

// decode performs the file lookup, decode and pixel conversion off the UI thread.
func (job *coverLoad) decode(node *core.Node) (*ui.Bitmap, error) {
	abs, err := node.CoverOrRemoteCachePath(job.ctx, job.media, job.asset)
	if err != nil {
		return nil, err
	}
	if err := job.ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	if err := job.ctx.Err(); err != nil {
		return nil, err
	}
	return ui.NewBitmap(img), nil
}

// clearMissingCovers drops negative-cached cover lookup entries so covers
// fetched after a peer sync or rescan can be retried.
func (a *App) clearMissingCovers() {
	for k, v := range a.coverBitmaps {
		if v == nil {
			delete(a.coverBitmaps, k)
		}
	}
}

func (a *App) filterLibraryByEntity(kind, id, label string) {
	a.pushRoute()
	a.activeFilter = storage.WorkFilter{}
	a.libraryFilterID = ""
	a.libraryScope = "all"
	a.libraryNodeID = ""
	st := a.getPagesState()
	st.clearFilterLabels()
	switch kind {
	case storage.EntityStudio:
		a.activeFilter.StudioID = id
		st.studioLabel = label
	case storage.EntityPerformer:
		a.activeFilter.PerformerID = id
		st.perfLabel = label
	case storage.EntitySeries:
		a.activeFilter.SeriesID = id
		st.seriesLabel = label
	case storage.EntityTag:
		a.activeFilter.TagIDs = []string{id}
		st.tagLabels[id] = label
	}
	a.activeFilterLabel = label
	a.libraryPageNum = 1
	a.showPage(pageLibrary)
	a.Refresh()
}

func (a *App) clearLibraryFilter() {
	a.activeFilter = storage.WorkFilter{}
	a.activeFilterLabel = ""
	a.libraryFilterID = ""
	st := a.getPagesState()
	st.clearFilterLabels()
	st.closeFilterPopovers(nil)
	a.libraryPageNum = 1
	a.changed()
	a.refreshNow(loadCatalog)
}

// UnavailablePage prevents a graphical node from silently issuing direct
// website requests while its browser is locked or has no native host.
func UnavailablePage(context.Context, string, []*http.Cookie) (string, string, int, error) {
	return "", "", 0, web.ErrNoRenderer
}

// bindPageRenderer publishes a single renderer to both web browsing and Fetch.
// Retiring a browser lifetime also cancels reads held by older tasks.
func (a *App) bindPageRenderer(render web.PageRenderer) {
	a.activeRenderer.Store(nil)
	if a.stopRenderer != nil {
		a.stopRenderer()
		a.stopRenderer = nil
	}
	if a.pageRenderer == nil {
		a.pageRenderer = func(ctx context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
			if current := a.activeRenderer.Load(); current != nil {
				return (*current)(ctx, raw, cookies)
			}
			return UnavailablePage(ctx, raw, cookies)
		}
		if a.node != nil {
			a.node.FetchEngine().SetPageRenderer(a.pageRenderer)
		}
	}
	if render != nil {
		lifetime, stop := context.WithCancel(a.ctx)
		a.stopRenderer = stop
		var current web.PageRenderer = func(ctx context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
			if err := lifetime.Err(); err != nil {
				return "", "", 0, err
			}
			read, cancel := context.WithCancel(ctx)
			defer cancel()
			detach := context.AfterFunc(lifetime, cancel)
			defer detach()
			body, landed, status, err := render(read, raw, cookies)
			if lifetime.Err() != nil {
				return "", "", 0, context.Canceled
			}
			return body, landed, status, err
		}
		a.activeRenderer.Store(&current)
	}
}

// resumeBrowser attaches a new browser lifetime after unlock or foregrounding.
func (a *App) resumeBrowser() {
	if a.window == nil || a.locked || a.quitting || a.screenLocked || a.suspended || a.stopRenderer != nil || a.mobile != nil && a.mobile.background {
		return
	}
	a.bindPageRenderer(mediagui.NewPageRenderer(a.window))
}

// Focus opens or brings the main window to the foreground (main thread).
func (a *App) Focus() {
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	}
	if a.window == nil {
		a.keepAwakeFn = mygo.Power.KeepAwake
		if a.pageRenderer == nil {
			a.bindPageRenderer(nil)
		}
		if runtime.GOOS == "android" {
			a.window = mygo.NewWindow(mygo.WindowOptions{
				Title:   L.AppTitle(),
				Content: ui.View(a.MobileView),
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
			a.window.OnLeaveFullScreen(func() {
				a.later(func() { a.onWindowLeaveFullScreen(false) })
			})
		}
		a.resumeBrowser()
		a.observeWindow(a.window, true)
		a.window.OnClose(func(e *mygo.CloseEvent) {
			a.clearVerifications()
			a.flushDockedPlayer()
			if a.quitting {
				a.bindPageRenderer(nil)
				a.window = nil
				return
			}
			if a.tray == nil || a.prefs.CloseQuits {
				a.quitting = true
				a.bindPageRenderer(nil)
				a.window = nil
				mygo.App.Quit()
				return
			}
			if e != nil {
				e.PreventDefault()
			}
			if a.window != nil {
				a.window.Hide()
			}
			if runtime.GOOS == "darwin" && a.prefs.HideDockWhenClosed {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
		})
	}
	a.window.Show()
	a.window.Focus()
}

func (a *App) handleClose() {
	if a.window == nil {
		return
	}
	a.clearVerifications()
	a.flushDockedPlayer()
	if a.quitting || a.tray == nil || a.prefs.CloseQuits {
		a.window.Close()
		mygo.App.Quit()
		return
	}
	a.window.Hide()
	if runtime.GOOS == "darwin" && a.prefs.HideDockWhenClosed {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}
}

func (a *App) flushDockedPlayer() {
	if a.page == pagePlayer && !a.playerPopped {
		if a.isPlayerFullscreen() {
			a.setPlayerFullscreen(false, false)
		}
		a.savePlayerProgressSync()
		a.closeVideoPlayer()
	}
}

// onMobileBackground stops foreground-only requests, notifies the network
// manager to enter Android BackgroundSuspend idle policy, and saves playback.
func (a *App) onMobileBackground() {
	if a.stopRenderer != nil {
		a.bindPageRenderer(nil)
	}
	a.getManageState().verified.Clear()
	if a.getManageState().verification != nil {
		a.closeVerification()
		a.changed()
	}
	a.pauseWebPlayer()
	a.setPlaybackAwake(false)
	if a.node != nil {
		a.node.SetForeground(false)
	}
	if ms := a.mobile; ms != nil {
		if ms.background {
			return
		}
		ms.background = true
		a.suspendPlayerLoads()
		ms.permGen++
		ms.syncGen++
		ms.mobSyncBusy = false
		if ms.syncCancel != nil {
			ms.syncCancel()
			ms.syncCancel = nil
		}
		if ms.refreshing != nil {
			ms.refreshing.Set(false)
		}
	}
	if a.mobile != nil && a.mobile.playing {
		a.cancelPlayerSwipe()
		a.restoreWindowBrightness()
		a.mobileSaveProgressNow()
		if a.mobile.exo != nil {
			a.mobile.exo.Pause()
		}
	}
	if a.prefs.Lock.Enabled && a.prefs.Lock.PINHashHex != "" {
		a.enterLock()
		a.changed()
	}
}

// Quit closes all windows, releases the video player, and exits the application.
func (a *App) Quit() {
	a.quitting = true
	a.leaveWebRoutes(true)
	a.savePlayerProgressSync()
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
	if p.PrivacyBlur {
		a.paletteSearch++
		a.paletteWorks = nil
		a.paletteEntities = nil
	}
	a.savePrefs(p)
	if a.node != nil {
		blur := p.PrivacyBlur
		a.async(func() { _ = a.node.SetPrivacyBlur(blur) })
	}
}

// navigateTo switches the active desktop page, flushing playback progress and
// releasing the inline native video player when leaving the player screen.
// Inputs: target, the destination page.
// Side effects: updates a.page, saves edition progress and closes the inline
// video player if leaving pagePlayer while docked, and triggers a view update.
func (a *App) navigateTo(target page) {
	st := a.getSettingsState()
	if st.returning && target == st.managementPage && a.page == st.previousPage {
		a.pushRoute()
		a.nav.path[len(a.nav.path)-1].settings = true
		if a.page == pagePlayer && !a.playerPopped {
			a.nav.playerPaused = true
			if a.videoPlayer != nil {
				a.videoPlayer.Pause()
			}
		}
	} else {
		if a.nav.playerPaused {
			a.savePlayerProgressSync()
			a.closeVideoPlayer()
		}
		a.leaveWebRoutes(false)
		if target != pageDownloads {
			a.downloadDraft = nil
		}
		a.nav = navigation{}
		st.returning = false
	}
	a.showPage(target)
}

// showPage changes desktop content without changing the return path.
func (a *App) showPage(target page) {
	if a.page == pagePlayer && target != pagePlayer && !a.playerPopped && !a.nav.playerPaused {
		if a.isPlayerFullscreen() {
			a.setPlayerFullscreen(false, false)
		}
		a.savePlayerProgressSync()
		a.closeVideoPlayer()
	}
	if (a.page == pageLibrary || a.page == pageFavorites || a.page == pageHistory) && target != a.page {
		a.getPagesState().closeFilterPopovers(nil)
	}
	if target != a.page {
		if st := a.getSyncState(); st != nil {
			st.mu.Lock()
			tone := st.noticeTone
			st.mu.Unlock()
			if tone == "ok" || tone == "info" {
				a.clearSyncNotice()
			}
		}
		if sst := a.getSettingsState(); sst != nil && (sst.tasksNoticeTone == "ok" || sst.tasksNoticeTone == "info") {
			sst.tasksNotice = ""
			sst.tasksNoticeTone = ""
		}
	}
	changedPage := target != a.page
	if changedPage {
		a.cancelRefresh()
	}
	a.page = target
	if changedPage && a.liveDesktop && target != pageWorkDetail {
		a.Refresh()
	}
	a.changed()
	if target == pageOrganize {
		if l := a.resolveManagedLibrary(a.selectedOrgLib); l != nil {
			a.syncOrganizeInputs(l)
			if a.node != nil && l.Mode == storage.ModeOrganize && (a.organizePlan == nil || a.organizePlan.LibraryID != l.LibraryID) {
				a.runOrganizeDryRun()
			}
		}
	}
	if target == pageOptimizer && a.node != nil {
		if st := a.getManageState(); a.optProbe == nil && !st.optProbing {
			a.probeAV1Encoders()
		}
	}
}

// openWork lets the source resolver pick the initial edition.
func (a *App) openWork(mid identity.MediaID) { a.openWorkEdition(mid, "") }

// openWorkEdition clears data belonging to another work before requesting detail.
func (a *App) openWorkEdition(mid identity.MediaID, edID identity.EditionID) {
	if a.page != pagePlayer && (a.page != pageWorkDetail || a.selectedWork != mid || a.paletteOpen || a.resourceActive()) {
		a.pushRoute()
	}
	a.paletteOpen = false
	a.selectDetail(mid, edID)
	a.showPage(pageWorkDetail)
	a.Refresh()
}

// selectDetail invalidates the previous work and honors an explicit edition even when offline.
func (a *App) selectDetail(mid identity.MediaID, edID identity.EditionID) {
	if a.selectedWork != mid {
		a.workDetail = nil
		a.workDetailSources = nil
		a.workDetailOfflinePeers = nil
		a.workDetailCustomLists = map[string]bool{}
	}
	a.selectedWork = mid
	a.selectedEd = edID
	a.editingWork = false
	a.workDetailListPicker = false
	a.workDetailFetchOpen = false
	st := a.getPagesState()
	st.resetMoveDrawer()
	st.lastDetailWork, st.userPickedWork = mid, ""
	if edID != "" {
		st.userPickedWork = mid
	}
	a.workDetailNotice = ""
	a.nfoNotice = ""
	a.nfoConflict = false
}
