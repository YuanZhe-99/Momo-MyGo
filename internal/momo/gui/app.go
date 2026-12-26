// Package gui implements Momo MyGo's native MyGo 1.0 desktop interface.
// Every field of App is read and written on the main thread; background core
// operations marshal updates back via App.later (mygo.RunOnMain).
package gui

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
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
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
	"github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/privacy"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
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
)

const (
	navSidebar = ""
	navTabs    = "tabs"

	accentSystem = ""
	accentPeach  = "peach"
)

// Prefs stores UI-only preferences in gui.json inside the node data dir.
type Prefs struct {
	Library               libraryPrefs      `json:"library"`
	Gestures              gesturePrefs      `json:"gestures"`
	Theme                 string            `json:"theme"`    // "system", "light", "dark"
	Language              string            `json:"language"` // "", "en", "zh-Hans", "zh-Hant", "ja"
	Accent                string            `json:"accent"`   // "" (system) or "peach"
	NavLayout             string            `json:"navLayout"`
	SidebarRail           bool              `json:"sidebarRail"`
	PlayerDetached        bool              `json:"playerDetached"`
	ExternalPlayerDefault bool              `json:"externalPlayerDefault"`
	PlayerVolume          *float64          `json:"playerVolume,omitempty"`
	PlayerMuted           bool              `json:"playerMuted,omitempty"`
	SourcePolicy          string            `json:"sourcePolicy"` // "", "best", "quality", "fastest"
	StartMinimized        bool              `json:"startMinimized"`
	CloseQuits            bool              `json:"closeQuits"`
	HideDockWhenClosed    bool              `json:"hideDockWhenClosed"`
	NotificationsDisabled bool              `json:"notificationsDisabled"`
	RedactedNotifications *bool             `json:"redactedNotifications,omitempty"`
	PrivacyBlur           bool              `json:"privacyBlur"`
	SkippedSetup          bool              `json:"skippedSetup"`
	Autostart             bool              `json:"autostart"`
	Lock                  privacy.LockState `json:"lock"`
}

func defaultPrefs() Prefs {
	redacted := true
	return Prefs{
		Theme:                 "system",
		SourcePolicy:          resolver.PolicyBestOverall,
		RedactedNotifications: &redacted,
	}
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
	node           *core.Node
	apiAddr        string
	dir            string
	ctx            context.Context
	cancel         context.CancelFunc
	unsub          func()
	unsubSyncProg  func()
	later          func(func())
	async          func(func())
	skipAutoChange bool
	window         *mygo.Window
	playerW        *mygo.Window
	tray           *Tray
	liveDesktop    bool
	quitting       bool
	keepRun        func()
	playAwake      func()
	keepAwakeFn    func(string, bool) func()
	shutdownHook   func()

	rev   *ui.Signal[uint64]
	prefs Prefs

	page                page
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
	coverLoading map[string]bool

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
	pairCopied          bool
	pairJoinAddr        *ui.Signal[string]
	pairJoinCode        *ui.Signal[string]
	pairErr             string
	downloadStartFailed bool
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

	mobile *mobileState

	refreshMu               sync.Mutex
	refreshInFlight         bool
	refreshPending          bool
	refreshPendingImmediate bool
	refreshTimer            *time.Timer
	refreshTimerGen         uint64
	refreshMinInterval      time.Duration
	lastRefreshDone         time.Time
	subNotifyQueued         atomic.Bool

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
	settingsTab      int // 0: General, 1: Privacy & Security, 2: Libraries & Scan, 3: Playback, 4: Notifications, 5: Updates & Diagnostics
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
		coverLoading:          map[string]bool{},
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

var supportedLanguages = []string{"en", "zh-Hans", "zh-Hant", "ja"}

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

// effectiveLanguage returns the active UI catalog tag, resolving c.Locale(),
// i18n.Locale(), or mygo.App.Locale() when a.prefs.Language is "" ("follow
// system"). Pass c (may be nil outside a view) to read window locale reactively.
func (a *App) effectiveLanguage(c *ui.Context) string {
	live := i18n.Locale()
	if c != nil {
		if cl := c.Locale(); cl != "" {
			live = cl
		}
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

// Start subscribes to node changes, loads initial data from SQLite, and starts
// background idle-lock and update loops when attached to a live UI runtime.
func (a *App) Start() {
	if a.node == nil {
		return
	}
	a.unsub = a.node.Subscribe(func() {
		if a.later != nil {
			if !a.subNotifyQueued.CompareAndSwap(false, true) {
				return
			}
			a.laterQuiet(func() {
				a.subNotifyQueued.Store(false)
				a.requestSubscriberRefresh()
			})
			return
		}
		a.requestSubscriberRefresh()
	})
	a.unsubSyncProg = a.node.SubscribeSyncProgress(func(transfers []peersync.TransferProgress) {
		cp := append([]peersync.TransferProgress(nil), transfers...)
		if a.later != nil {
			a.laterQuiet(func() { a.applySyncTransfers(cp) })
			return
		}
		a.applySyncTransfers(cp)
	})
	a.node.SetTaskNotifier(func(kind, title, status string, count int) {
		a.sendTaskNotification(kind, title, status, count)
	})
	a.node.SetPeerRevokedNotifier(func(nodeID identity.NodeID, displayName string) {
		handle := func() {
			name := strings.TrimSpace(displayName)
			if name == "" {
				name = L.ScopeAnotherDevice()
			}
			msg := L.NodesPeerUnpairedNotice(name)
			a.setSyncNotice("info", msg)
			a.coverBitmaps = map[string]*ui.Bitmap{}
			sst := a.getSettingsState()
			if sst.removePeerID == nodeID {
				sst.removePeerID = ""
				sst.removePeerConfirmed = false
				sst.removePeerBusy = false
				sst.removePeerDowngradeBusy = false
			}
			if sst.downgradePeerID == nodeID {
				sst.downgradePeerID = ""
				sst.downgradeLibID = ""
				sst.downgradeBusy = false
			}
			if sst.editPeerAddrID == nodeID {
				sst.editPeerAddrID = ""
				sst.editPeerAddrName = ""
				sst.editPeerAddrErr = ""
			}
			if a.mobile != nil {
				delete(a.mobile.peerPerms, nodeID)
				if a.mobile.confirmRemovePeerID == nodeID {
					a.mobile.confirmRemovePeerID = ""
				}
				a.mobile.nodesNotice = msg
				a.mobile.nodesNoticeTone = "info"
				a.mobileRefreshCacheStats()
			}
			a.Refresh()
		}
		if a.later != nil {
			a.later(handle)
			return
		}
		handle()
	})
	a.syncKeepRunning()
	if a.hasDesktopRuntime() || runtime.GOOS == "android" {
		go a.runIdleLockLoop()
	}
	if a.hasDesktopRuntime() {
		go a.appUpdateLoop()
		a.async(func() {
			if a.ctx.Err() == nil && a.node != nil {
				a.node.SyncCycle(a.ctx)
			}
		})
	}
	a.Refresh()
	if runtime.GOOS == "android" {
		a.onMobileForeground()
	}
}

func (a *App) syncKeepRunning() {
	if a.node == nil || !a.hasDesktopRuntime() {
		return
	}
	want := a.node.Config().RemoteAccessEnabled
	if want && a.keepRun == nil {
		a.keepRun = mygo.Power.KeepRunning(L.AppTitle() + " — " + L.StatusRemoteOn())
	} else if !want && a.keepRun != nil {
		a.keepRun()
		a.keepRun = nil
	}
}

// setPlaybackAwake balances one display request across playback ticks and UI rebuilds.
// The remote-access service owns its separate KeepRunning request.
func (a *App) setPlaybackAwake(on bool) {
	on = on && !a.locked && !a.quitting && a.ctx.Err() == nil
	if on && a.playAwake == nil && a.keepAwakeFn != nil {
		a.playAwake = a.keepAwakeFn(L.PlayerTitle(), true)
	} else if !on && a.playAwake != nil {
		a.playAwake()
		a.playAwake = nil
	}
}

func (a *App) runIdleLockLoop() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-t.C:
			if a.later == nil {
				continue
			}
			ts := now.UTC()
			a.laterQuiet(func() {
				if a.checkIdleLock(ts) {
					a.changed()
					a.tray.refresh()
				}
			})
		}
	}
}

// checkIdleLock transitions the app into the locked state when the idle
// threshold has elapsed and reports whether a.locked changed.
func (a *App) checkIdleLock(now time.Time) bool {
	if !a.locked && a.prefs.Lock.Enabled && a.prefs.Lock.PINHashHex != "" && a.prefs.Lock.ShouldIdleLock(a.lastActivity, now) {
		a.setPlaybackAwake(false)
		a.locked = true
		a.lockPINBuf = ""
		a.lockErr = ""
		return true
	}
	return false
}

// Stop unsubscribes from node events, flushes any active playback progress,
// closes video players, and cancels background work.
func (a *App) Stop() {
	a.savePlayerProgressSync()
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	if a.unsubSyncProg != nil {
		a.unsubSyncProg()
		a.unsubSyncProg = nil
	}
	a.refreshMu.Lock()
	refreshTimer := a.refreshTimer
	a.refreshTimer = nil
	a.refreshTimerGen++
	a.refreshPending = false
	a.refreshPendingImmediate = false
	a.refreshMu.Unlock()
	if refreshTimer != nil {
		refreshTimer.Stop()
	}
	if a.keepRun != nil {
		a.keepRun()
		a.keepRun = nil
	}
	a.closeVideoPlayer()
	a.closeMobileExo()
	a.cancel()
}

// BeforeQuit prepares the desktop app for an OS-initiated quit (Cmd+Q, Dock
// Quit, menu bar Quit, logout) by persisting playback progress and closing
// active players and auxiliary windows cleanly.
func (a *App) BeforeQuit() {
	a.quitting = true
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
		if a.isPlayerFullscreen() || a.isDetachedPlayerFullscreen() {
			a.setPlayerFullscreen(false, a.playerPopped)
		}
		a.restoreMobileDisplay()
		a.locked = true
		a.lockPINBuf = ""
		a.lockErr = ""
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
	if runtime.GOOS == "android" || a.mobile != nil {
		ms := a.ensureMobile()
		if ms.playing {
			a.mobileSaveProgressNow()
			if ms.exo != nil {
				ms.exo.Pause()
			}
			a.restoreMobileDisplay()
			ms.playing = false
		}
		ms.detailOpen = false
		ms.downloadSettings, ms.returnToDownloads = false, false
		a.downloadDraft = nil
		ms.tab = mobTabNodes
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

// defaultRefreshCoalesceInterval bounds trailing-edge bursts of background
// node notifications in live desktop/Android runtimes so a noisy hub or rapid
// event stream never piles up concurrent SQLite or network-endpoint refreshes.
const defaultRefreshCoalesceInterval = 80 * time.Millisecond

// Refresh reloads status, libraries, current catalog page, entities,
// favorites, history, and active work detail off the UI thread.
// Strictly single-flight: at most one background refresh worker executes at a
// time; concurrent calls collapse into at most one trailing refresh pass.
func (a *App) Refresh() {
	if a.node == nil || a.ctx.Err() != nil {
		return
	}
	a.refreshMu.Lock()
	if a.refreshInFlight {
		a.refreshPending = true
		a.refreshPendingImmediate = true
		a.refreshMu.Unlock()
		return
	}
	a.refreshInFlight = true
	a.refreshPending = false
	a.refreshPendingImmediate = false
	oldTimer := a.refreshTimer
	a.refreshTimer = nil
	a.refreshTimerGen++
	a.refreshMu.Unlock()
	if oldTimer != nil {
		oldTimer.Stop()
	}
	a.runRefresh()
}

// requestSubscriberRefresh coalesces background node.Subscribe notifications
// onto the single-flight Refresh pipeline, applying trailing-edge debouncing
// during bursts while keeping the first idle notification immediate.
func (a *App) requestSubscriberRefresh() {
	if a.node == nil || a.ctx.Err() != nil {
		return
	}
	a.refreshMu.Lock()
	if a.refreshInFlight {
		a.refreshPending = true
		a.refreshMu.Unlock()
		return
	}
	if a.refreshMinInterval > 0 && !a.lastRefreshDone.IsZero() {
		if elapsed := time.Since(a.lastRefreshDone); elapsed < a.refreshMinInterval {
			a.refreshPending = true
			if a.refreshTimer == nil {
				a.armRefreshTimerLocked(a.refreshMinInterval - elapsed)
			}
			a.refreshMu.Unlock()
			return
		}
	}
	a.refreshInFlight = true
	a.refreshPending = false
	a.refreshPendingImmediate = false
	oldTimer := a.refreshTimer
	a.refreshTimer = nil
	a.refreshTimerGen++
	a.refreshMu.Unlock()
	if oldTimer != nil {
		oldTimer.Stop()
	}
	a.runRefresh()
}

func (a *App) armRefreshTimerLocked(delay time.Duration) {
	if delay < time.Millisecond {
		delay = time.Millisecond
	}
	if a.refreshTimer != nil {
		a.refreshTimer.Stop()
	}
	a.refreshTimerGen++
	gen := a.refreshTimerGen
	later := a.later
	a.refreshTimer = time.AfterFunc(delay, func() {
		if a.ctx.Err() != nil {
			return
		}
		if later != nil {
			later(func() {
				a.skipAutoChange = true
				a.fireCoalescedRefresh(gen)
			})
			return
		}
		a.fireCoalescedRefresh(gen)
	})
}

func (a *App) fireCoalescedRefresh(gen uint64) {
	if a.node == nil || a.ctx.Err() != nil {
		return
	}
	a.refreshMu.Lock()
	if gen != a.refreshTimerGen {
		a.refreshMu.Unlock()
		return
	}
	a.refreshTimer = nil
	if a.refreshInFlight || !a.refreshPending {
		a.refreshMu.Unlock()
		return
	}
	a.refreshPending = false
	a.refreshPendingImmediate = false
	a.refreshInFlight = true
	a.refreshMu.Unlock()
	a.runRefresh()
}

func (a *App) finishRefresh(completed bool) {
	a.refreshMu.Lock()
	a.refreshInFlight = false
	if completed {
		a.lastRefreshDone = time.Now()
	}
	if !a.refreshPending || a.node == nil || a.ctx.Err() != nil {
		a.refreshPending = false
		a.refreshPendingImmediate = false
		a.refreshMu.Unlock()
		return
	}
	if a.refreshPendingImmediate || a.refreshMinInterval <= 0 {
		a.refreshPending = false
		a.refreshPendingImmediate = false
		a.refreshInFlight = true
		oldTimer := a.refreshTimer
		a.refreshTimer = nil
		a.refreshTimerGen++
		a.refreshMu.Unlock()
		if oldTimer != nil {
			oldTimer.Stop()
		}
		a.runRefresh()
		return
	}
	a.armRefreshTimerLocked(a.refreshMinInterval)
	a.refreshMu.Unlock()
}

func (a *App) runRefresh() {
	if a.node == nil || a.ctx.Err() != nil {
		a.finishRefresh(false)
		return
	}
	a.refreshSeq++
	reqSeq := a.refreshSeq
	later := a.later
	dispatch := func(fn func()) {
		if later != nil {
			later(func() {
				a.skipAutoChange = true
				fn()
			})
			return
		}
		fn()
	}
	srcPolicy := a.prefs.effectiveSourcePolicy()
	libraryQuery := core.LibraryQuery{
		Scope: a.libraryScope, NodeID: a.libraryNodeID, LibraryID: a.libraryFilterID,
		Query: strings.TrimSpace(a.searchInput.Peek()), Filter: a.activeFilter,
		AV1Only: a.libraryAV1Only, PlayableOnly: a.libraryPlayableOnly, MissingOnly: a.libraryMissingOnly,
		Sort: a.prefs.Library.Sort, Descending: !a.prefs.Library.Ascending, Seed: a.librarySeed,
		Page: max(1, a.libraryPageNum), PageSize: 24,
	}
	libraryQuery.Filter.TagIDs = append([]string(nil), a.activeFilter.TagIDs...)
	exploreKind := a.exploreKind
	if exploreKind == "" {
		exploreKind = storage.EntityPerformer
	}
	exploreQuery := strings.TrimSpace(a.exploreSearch.Peek())
	selWork := a.selectedWork
	optLib := a.selectedOptLib
	pst := a.getPagesState()
	favTabSnap := a.favTab
	favQ := a.buildFavoritesQuery(pst)
	histStatusSnap := a.histFilter
	histQ := a.buildHistoryQuery(pst)
	a.async(func() {
		ctx := a.ctx
		st, err := a.node.Status(ctx)
		if err != nil {
			dispatch(func() {
				a.finishRefresh(false)
			})
			return
		}
		libs, _ := a.node.ListLibraries(ctx)
		offSum, _ := a.node.OfflineFilesSummary(ctx)
		cat, _ := a.node.QueryLibrary(ctx, libraryQuery)
		if cat.Page > 1 && len(cat.Items) == 0 {
			libraryQuery.Page = max(1, (cat.Total+libraryQuery.PageSize-1)/libraryQuery.PageSize)
			cat, _ = a.node.QueryLibrary(ctx, libraryQuery)
		}
		// The phone must not wait for detail resolution or desktop management pages
		// before showing a newly connected computer's first catalog page.
		if runtime.GOOS == "android" {
			dispatch(func() {
				if reqSeq == a.refreshSeq && a.mobile != nil && !a.mobile.background {
					a.catalogPage = cat
					a.libraryPageNum = libraryQuery.Page
					a.changed()
				}
			})
		}
		entItems, entTotal, _ := a.node.ListEntities(ctx, exploreKind, exploreQuery, 48, 0)
		cw, _ := a.node.Store().ListContinueWatching(ctx, 8)
		favs, _, _ := a.node.Store().ListFavorites(ctx, 48, 0)
		hist, _ := a.node.Store().ListWatchHistory(ctx, 50, 0)
		favPage, _ := a.node.QueryFavoritesPage(ctx, favQ)
		histPage, _ := a.node.QueryHistoryPage(ctx, histQ)
		cLists, _ := a.node.Store().ListCustomLists(ctx)
		listMembers := make(map[string][]identity.MediaID, len(cLists))
		for _, cl := range cLists {
			if mids, err := a.node.Store().ListCustomListMediaIDs(ctx, cl.ListID); err == nil {
				listMembers[cl.ListID] = mids
			}
		}
		oJobs, _ := a.node.ListOptimizerJobs(ctx, 20)
		oRecs, _ := a.node.ListOptimizerRecoveries(ctx)
		labelIDSet := map[identity.MediaID]bool{}
		for _, f := range favs {
			labelIDSet[f.MediaID] = true
		}
		for _, h := range hist {
			labelIDSet[h.MediaID] = true
		}
		for _, c := range cw {
			labelIDSet[c.MediaID] = true
		}
		for _, mids := range listMembers {
			for _, mid := range mids {
				labelIDSet[mid] = true
			}
		}
		for _, r := range oRecs {
			labelIDSet[r.MediaID] = true
		}
		for _, j := range oJobs {
			labelIDSet[j.MediaID] = true
		}
		labelIDs := make([]identity.MediaID, 0, len(labelIDSet))
		for id := range labelIDSet {
			labelIDs = append(labelIDs, id)
		}
		labels := a.node.ResolveWorkLabels(ctx, labelIDs)
		provs, _ := a.node.ListFetchProviders(ctx)
		revs, _ := a.node.ListReviewItems(ctx, "pending", 200)
		batches, _ := a.node.ListOrganizeBatches(ctx, "", 20)
		tasks, _ := a.node.ListTasks(ctx, 50)
		impBatches, _ := a.node.ListImportBatches(ctx, 20)
		peerOv, _ := a.node.ListPeers(ctx)
		netSt := a.node.NetworkStatus()
		syncGuards, _ := a.node.ListSyncLibraryGuards(ctx, true)
		syncStates, _ := a.node.ListSyncPeerLibraryStates(ctx, "")
		syncRequests, _ := a.node.ListSyncLibraryRequests(ctx, "")
		syncRecs, _ := a.node.ListSyncRecoveries(ctx, "", "active", 500)
		syncTransfers := a.node.SyncProgress()
		syncReadable := mediagui.ReadableRoots(libs, syncGuards)
		bRules, _ := a.node.ListBackupRules(ctx)
		bCopies, _ := a.node.ListVerifiedBackupCopies(ctx, "")
		bDrill, _ := a.node.LatestRestoreDrill(ctx)
		mSnaps, _ := a.node.ListBackupMetadataSnapshots(ctx)
		lSnaps, _ := a.node.ListLocalDBSnapshots()
		fPrios, _ := a.node.ListFetchFieldPriorities(ctx)
		var oPol storage.OptimizerPolicy
		if optLib != "" {
			exists := false
			for _, l := range libs {
				if l.LibraryID == optLib {
					exists = true
					break
				}
			}
			if !exists {
				optLib = ""
			}
		}
		if optLib == "" && len(libs) > 0 {
			optLib = libs[0].LibraryID
		}
		if optLib != "" {
			oPol, _ = a.node.GetOptimizerPolicy(ctx, optLib)
		}

		var detail *core.WorkDetail
		var detailSources []resolver.Candidate
		var detailOffline []storage.PairedPeer
		detailLists := map[string]bool{}
		if selWork != "" {
			if d, err := a.node.GetWorkDetail(ctx, selWork); err == nil {
				detail = &d
				detailSources, _ = a.node.ResolvePlaybackSources(ctx, selWork, "", srcPolicy)
				onlineNodeSet := map[identity.NodeID]bool{}
				for _, sc := range detailSources {
					onlineNodeSet[sc.NodeID] = true
				}
				if peerIDs, err := a.node.Store().ListPeerNodesForMedia(ctx, selWork); err == nil {
					for _, pid := range peerIDs {
						if onlineNodeSet[pid] {
							continue
						}
						for _, pr := range peerOv.Paired {
							if pr.NodeID == pid && !pr.Online {
								detailOffline = append(detailOffline, pr)
								break
							}
						}
					}
				}
				for lid, mids := range listMembers {
					for _, m := range mids {
						if m == selWork {
							detailLists[lid] = true
							break
						}
					}
				}
			}
		}
		dispatch(func() {
			defer a.finishRefresh(true)
			// Discard stale async refresh responses so older reads cannot overwrite newer UI state.
			if reqSeq < a.refreshSeq {
				return
			}
			a.status = st
			a.libraries = libs
			libSet := make(map[identity.LibraryID]bool, len(libs))
			for _, l := range libs {
				libSet[l.LibraryID] = true
			}
			if a.selectedOrgLib != "" && !libSet[a.selectedOrgLib] {
				a.selectedOrgLib = ""
			}
			if a.selectedFetchLib != "" && !libSet[a.selectedFetchLib] {
				a.selectedFetchLib = ""
			}
			if a.selectedOptLib != "" && !libSet[a.selectedOptLib] {
				a.selectedOptLib = ""
				a.optPolicy = storage.OptimizerPolicy{}
			}
			if a.bkLibID != "" && !libSet[a.bkLibID] {
				a.bkLibID = ""
			}
			if a.selectedLibraryID != "" && !libSet[a.selectedLibraryID] {
				a.selectedLibraryID = ""
			}
			if a.libraryNodeID == "" && a.libraryFilterID != "" && !libSet[a.libraryFilterID] {
				a.libraryFilterID = ""
			}
			if pst.favFilter.libraryID != "" && !libSet[pst.favFilter.libraryID] {
				pst.favFilter.libraryID = ""
			}
			if pst.histFilterState.libraryID != "" && !libSet[pst.histFilterState.libraryID] {
				pst.histFilterState.libraryID = ""
			}
			if a.importTargetLibID != "" && !libSet[identity.LibraryID(a.importTargetLibID)] {
				a.importTargetLibID = ""
			}
			if a.syncSelectedLibID != "" && !libSet[identity.LibraryID(a.syncSelectedLibID)] {
				a.syncSelectedLibID = ""
			}
			a.catalogPage = cat
			a.libraryPageNum = libraryQuery.Page
			a.offlineSummary = offSum
			if offSum.MissingFileCount == 0 {
				a.libraryPruneConfirm = false
			}
			a.exploreItems = entItems
			a.exploreTotal = entTotal
			a.continueW = cw
			a.favorites = favs
			a.history = hist
			a.customLists = cLists
			a.favListMembers = listMembers
			pst.favPage = favPage
			pst.favPageLoaded = true
			pst.favPageTab = favTabSnap
			pst.favRefreshedBase = favs
			pst.histPage = histPage
			pst.histPageLoaded = true
			pst.histPageStatus = histStatusSnap
			pst.histRefreshedBase = hist
			if pst.favListFilterID != "" {
				foundList := false
				for _, cl := range cLists {
					if cl.ListID == pst.favListFilterID {
						foundList = true
						break
					}
				}
				if !foundList {
					pst.favListFilterID = ""
				}
			}
			if len(labels) > 0 {
				if a.workLabels == nil {
					a.workLabels = map[identity.MediaID]core.WorkLabel{}
				}
				for k, v := range labels {
					a.workLabels[k] = v
				}
			}
			a.fetchProviders = provs
			a.reviewItems = revs
			a.organizeBatches = batches
			a.tasks = tasks
			a.importBatches = impBatches
			pairedSet := make(map[identity.NodeID]bool, len(peerOv.Paired))
			for _, pr := range peerOv.Paired {
				pairedSet[pr.NodeID] = true
			}
			peerRemoved := false
			for _, prev := range a.peerOverview.Paired {
				if !pairedSet[prev.NodeID] {
					peerRemoved = true
					break
				}
			}
			if peerRemoved {
				a.coverBitmaps = map[string]*ui.Bitmap{}
				if a.mobile != nil {
					a.mobile.permGen++
					for pid := range a.mobile.peerPerms {
						if !pairedSet[pid] {
							delete(a.mobile.peerPerms, pid)
						}
					}
					if a.mobile.targetPeer != "" && !pairedSet[a.mobile.targetPeer] {
						a.mobile.targetPeer = ""
					}
					a.mobile.permRev++
				}
			}
			if a.selectedPeer != "" && !pairedSet[a.selectedPeer] {
				a.selectedPeer = ""
			}
			if a.bkPeerID != "" && !pairedSet[a.bkPeerID] {
				a.bkPeerID = ""
			}
			if a.selectedDeviceID != "" && !pairedSet[a.selectedDeviceID] {
				a.selectedDeviceID = ""
			}
			if a.syncInitPeerID != "" && !pairedSet[identity.NodeID(a.syncInitPeerID)] {
				a.syncInitPeerID = ""
			}
			if a.libraryNodeID != "" && !pairedSet[a.libraryNodeID] {
				a.libraryNodeID = ""
				a.libraryFilterID = ""
				a.activeFilter = storage.WorkFilter{}
				pst.clearFilterLabels()
			}
			if pst.favFilter.nodeID != "" && !pairedSet[pst.favFilter.nodeID] {
				pst.favFilter.nodeID = ""
			}
			if pst.histFilterState.nodeID != "" && !pairedSet[pst.histFilterState.nodeID] {
				pst.histFilterState.nodeID = ""
			}
			a.peerOverview = peerOv
			a.networkStatus = netSt
			a.applySyncRequests(syncRequests)
			a.applySyncSnapshot(syncGuards, syncStates, syncRecs, syncReadable)
			a.applySyncTransfersQuiet(syncTransfers)
			a.syncKeepRunning()
			a.backupRules = bRules
			a.backupCopies = bCopies
			a.latestDrill = bDrill
			a.metaSnapshots = mSnaps
			a.localSnapshots = lSnaps
			if fPrios != nil {
				prev := a.fetchFieldPrios
				a.fetchFieldPrios = fPrios
				for f, sig := range a.fetchPrioInputs {
					if sig != nil && strings.TrimSpace(sig.Peek()) == strings.Join(prev[f], ", ") {
						sig.Set(strings.Join(fPrios[f], ", "))
					}
				}
			}
			a.optJobs = oJobs
			a.optRecoveries = oRecs
			if a.selectedOrgLib == "" && len(libs) > 0 {
				a.selectedOrgLib = libs[0].LibraryID
				a.syncOrganizeInputs(&libs[0])
			}
			if a.selectedOptLib == "" && len(libs) > 0 {
				a.selectedOptLib = libs[0].LibraryID
			}
			if a.bkLibID == "" && len(libs) > 0 {
				a.bkLibID = libs[0].LibraryID
			}
			if a.bkPeerID == "" && len(peerOv.Paired) > 0 {
				a.bkPeerID = peerOv.Paired[0].NodeID
			}
			if oPol.LibraryID != "" && libSet[oPol.LibraryID] {
				a.optPolicy = oPol
			}
			if a.selectedPeer == "" && len(peerOv.Paired) > 0 {
				a.selectedPeer = peerOv.Paired[0].NodeID
			}
			if a.selectedReview != "" {
				foundRev := false
				for _, rv := range revs {
					if rv.ReviewID == a.selectedReview {
						foundRev = true
						break
					}
				}
				if !foundRev {
					a.selectedReview = ""
				}
			}
			if a.selectedReview == "" && len(revs) > 0 {
				a.selectedReview = revs[0].ReviewID
			}
			if selWork == a.selectedWork {
				a.workDetail = detail
				a.workDetailSources = detailSources
				a.workDetailOfflinePeers = detailOffline
				a.workDetailCustomLists = detailLists
				if detail != nil && len(detail.Editions) > 0 {
					valid := false
					for _, ed := range detail.Editions {
						if ed.Edition.EditionID == a.selectedEd {
							valid = true
							break
						}
					}
					if !valid {
						a.selectedEd = selectDefaultWorkEdition(detail, detailSources)
						if a.mobile != nil {
							a.mobileLoadSources(detail.Work.MediaID)
						}
					}
				}
			}
			a.changed()
			a.tray.refresh()
		})
	})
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

// coverBitmapForWork returns a cached *ui.Bitmap for a local or on-demand
// remote cover asset, fetching over mTLS 1.3 and caching on disk when needed.
func (a *App) coverBitmapForWork(mediaID identity.MediaID, assetName string) *ui.Bitmap {
	if a.prefs.PrivacyBlur || a.node == nil {
		return nil
	}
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
	if a.coverLoading[key] {
		return nil
	}
	a.coverLoading[key] = true
	a.async(func() {
		abs, err := a.node.CoverOrRemoteCachePath(a.ctx, mediaID, assetName)
		if err != nil {
			a.laterQuiet(func() {
				delete(a.coverLoading, key)
				a.coverBitmaps[key] = nil
			})
			return
		}
		f, err := os.Open(abs)
		if err != nil {
			a.laterQuiet(func() {
				delete(a.coverLoading, key)
				a.coverBitmaps[key] = nil
			})
			return
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		a.laterQuiet(func() {
			delete(a.coverLoading, key)
			if err == nil && img != nil {
				a.coverBitmaps[key] = ui.NewBitmap(img)
				a.changed()
			} else {
				a.coverBitmaps[key] = nil
			}
		})
	})
	return nil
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
	a.navigateTo(pageLibrary)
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
	a.Refresh()
}

// Focus opens or brings the main window to the foreground (main thread).
func (a *App) Focus() {
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	}
	if a.window == nil {
		a.keepAwakeFn = mygo.Power.KeepAwake
		if runtime.GOOS == "android" {
			a.window = mygo.NewWindow(mygo.WindowOptions{
				Title:   L.AppTitle(),
				Content: ui.View(a.MobileView),
			})
			a.window.OnHide(func() {
				a.onMobileBackground()
			})
			mygo.Power.OnSuspend(a.onMobileBackground)
			mygo.Power.OnResume(a.onMobileForeground)
			mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
				if st.Online && a.mobile != nil && !a.mobile.background {
					a.syncMobileLibrary()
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
			a.window.OnLeaveFullScreen(func() {
				a.later(func() { a.onWindowLeaveFullScreen(false) })
			})
		}
		a.window.OnClose(func(e *mygo.CloseEvent) {
			a.flushDockedPlayer()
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
	a.setPlaybackAwake(false)
	if a.node != nil {
		a.node.SetForeground(false)
	}
	if ms := a.mobile; ms != nil {
		if ms.background {
			return
		}
		ms.background = true
		ms.permGen++
		ms.syncGen++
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
		a.locked = true
		a.lockPINBuf = ""
		a.lockErr = ""
		a.changed()
	}
}

// Quit closes all windows, releases the video player, and exits the application.
func (a *App) Quit() {
	a.quitting = true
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

// navigateTo switches the active desktop page, flushing playback progress and
// releasing the inline native video player when leaving the player screen.
// Inputs: target, the destination page.
// Side effects: updates a.page, saves edition progress and closes the inline
// video player if leaving pagePlayer while docked, and triggers a view update.
func (a *App) navigateTo(target page) {
	if a.page == pageDownloads && target != pageDownloads {
		a.downloadDraft = nil
	}
	if a.page == pagePlayer && target != pagePlayer && !a.playerPopped {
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
	a.page = target
	a.changed()
	if target == pageOrganize {
		if l := a.resolveManagedLibrary(a.selectedOrgLib); l != nil {
			a.syncOrganizeInputs(l)
			if a.node != nil && l.Mode == storage.ModeOrganize && (a.organizePlan == nil || a.organizePlan.LibraryID != l.LibraryID) {
				a.runOrganizeDryRun()
			}
		}
	}
	if target == pageNodes && a.node != nil {
		a.refreshDiscoveryAsync()
	}
	if target == pageDuplicates && a.node != nil {
		if st := a.getManageState(); !st.dupLoaded && !st.dupScanning {
			a.scanDuplicates()
		}
	}
	if target == pageOptimizer && a.node != nil {
		if st := a.getManageState(); a.optProbe == nil && !st.optProbing {
			a.probeAV1Encoders()
		}
	}
}

func (a *App) openWork(mid identity.MediaID) {
	a.selectedWork = mid
	a.selectedEd = ""
	a.editingWork = false
	a.workDetailListPicker = false
	a.workDetailFetchOpen = false
	a.getPagesState().resetMoveDrawer()
	a.workDetailNotice = ""
	a.nfoNotice = ""
	a.nfoConflict = false
	a.navigateTo(pageWorkDetail)
	a.Refresh()
}

func (a *App) openWorkEdition(mid identity.MediaID, edID identity.EditionID) {
	a.selectedWork = mid
	a.selectedEd = edID
	a.editingWork = false
	a.workDetailListPicker = false
	a.workDetailFetchOpen = false
	a.getPagesState().resetMoveDrawer()
	a.workDetailNotice = ""
	a.nfoNotice = ""
	a.nfoConflict = false
	a.navigateTo(pageWorkDetail)
	a.Refresh()
}
