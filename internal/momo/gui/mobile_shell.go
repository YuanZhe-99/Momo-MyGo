package gui

import (
	"context"
	"encoding/binary"
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"hash"
	"hash/fnv"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	adaptive "github.com/YuanZhe-99/MyGo-UI/mobile"
)

const (
	mobTabLibrary = iota
	mobTabFavorites
	mobTabNodes
	mobTabSettings
	mobTabDownloads
	mobTabOnline
	mobTabSources
	mobTabHistory
)

const (
	mobFavSubFavs = iota
	mobFavSubHistory
	mobFavSubLists
)

// mobileState holds Android-specific runtime state, Material You palette,
// MediaCodec decoder capabilities, Jetpack Window hinge posture, per-peer
// effective permissions, and mobile navigation stack state.
type mobileState struct {
	host       *mobileHost
	info       androidhost.DeviceInfo
	palette    androidhost.MaterialPalette
	decoders   []androidhost.DecoderCap
	posture    androidhost.Posture
	postureSub io.Closer

	tab                 int
	downloadSettings    bool
	settingsSection     int
	scanRequest         uint64
	returnToDownloads   bool
	favSubTab           int
	selectedLst         string
	listMembers         map[string][]identity.MediaID
	filtersOpen         bool
	detailOpen          bool
	pairOpen            bool
	pairBusy            bool
	playing             bool
	hudHidden           bool
	hudHideCancel       func()
	hudHideGen          uint64
	hudHideAfter        func(time.Duration, func()) func()
	landscape           bool
	orientLocked        bool
	lastOrient          string
	immersive           bool
	streamMode          string // "direct", "remux", "720p", "480p"
	modeOpen            bool
	lockControl         bool
	tracksOpen          bool
	tracks              []androidhost.TrackInfo
	notice              string
	nodesNotice         string
	nodesNoticeTone     string
	confirmRemovePeerID identity.NodeID
	removingPeerID      identity.NodeID
	probingPeer         map[identity.NodeID]bool
	mobSyncBusy         bool

	targetPeer         identity.NodeID
	peerPerms          map[identity.NodeID]peer.PeerSelfPermissions
	permRev            uint64
	permGen            uint64
	refreshing         *ui.Signal[bool]
	syncCancel         context.CancelFunc
	syncGen            uint64
	background         bool
	workReqSeq         uint64
	historyPending     string
	historyError       string
	userPickedEd       bool
	cacheBytes         int64
	cacheFiles         int
	exo                androidhost.ExoPlayerView
	exoSub             io.Closer
	seekSig            *ui.Signal[float64]
	playState          androidhost.PlaybackUpdate
	swipe              playerSwipe
	brightness         int
	volume             int
	loadGen            uint64
	activeCand         *resolver.Candidate
	activeURL          string
	baseStreamURL      string
	streamOffsetMs     int64
	pendingResumeMs    int64
	pendingSeekAt      time.Time // a zero position can also be an explicit target
	lastGoodPosMs      int64
	autoRetriedCurrent bool
	playErr            string
	failedNodes        map[identity.NodeID]bool
	lastSaveAt         time.Time
	lastPushAt         time.Time
	lastSavedEd        identity.EditionID
	lastSavedPos       int64
	lastSavedComp      bool
	hasSavedProg       bool
	pushDirty          bool
	wasPlaying         bool
	nowFn              func() time.Time
	pushUserdataFn     func(context.Context)
	sources            []resolver.Candidate
	workLists          map[string]bool
}

func (a *App) ensureMobile() *mobileState {
	if a.mobile != nil {
		return a.mobile
	}
	ms := &mobileState{
		tab:         mobTabLibrary,
		streamMode:  "direct",
		volume:      100,
		seekSig:     ui.NewSignal(0.0),
		refreshing:  ui.NewSignal(false),
		peerPerms:   map[identity.NodeID]peer.PeerSelfPermissions{},
		listMembers: map[string][]identity.MediaID{},
		workLists:   map[string]bool{},
		failedNodes: map[identity.NodeID]bool{},
		probingPeer: map[identity.NodeID]bool{},
	}
	a.mobile = ms
	if h, err := androidhost.NewHost(); err == nil && h != nil {
		ms.host = &mobileHost{Host: h}
		if info, err := h.Info(); err == nil {
			ms.info = info
		}
		ms.palette = h.DynamicPalette()
		// Probe MediaCodecList asynchronously so cold start never blocks the UI thread (ANR).
		a.async(func() {
			decs := h.Decoders()
			a.later(func() { ms.decoders = decs })
		})
		ms.postureSub = h.WatchPosture(func(p androidhost.Posture) {
			a.later(func() {
				ms.posture = p
			})
		})
	}
	a.mobileRefreshCacheStats()
	return ms
}

func (ms *mobileState) hasAV1Hardware() bool {
	for _, d := range ms.decoders {
		if d.Codec == "av1" && d.Hardware {
			return true
		}
	}
	return false
}

func (ms *mobileState) clientCaps() resolver.ClientCaps {
	// AndroidX Media3 supports Matroska/MKV natively alongside MP4/WebM.
	if len(ms.decoders) == 0 {
		caps := resolver.DefaultClientCaps()
		caps.SupportsMKV = true
		return caps
	}
	caps := resolver.ClientCaps{SupportsMKV: true}
	for _, d := range ms.decoders {
		switch strings.ToLower(d.Codec) {
		case "av1", "av01":
			caps.SupportsAV1 = true
		case "hevc", "h265":
			caps.SupportsHEVC = true
		case "h264", "avc1":
			caps.SupportsH264 = true
		case "vp9":
			caps.SupportsVP9 = true
		}
	}
	return caps
}

func (ms *mobileState) canRunRemoteAction(peerID identity.NodeID, libID identity.LibraryID, action string) (known bool, allowed bool) {
	sp, ok := ms.peerPerms[peerID]
	if !ok {
		return false, false
	}
	for _, lp := range sp.Libraries {
		if libID != "" && lp.LibraryID != libID {
			continue
		}
		switch action {
		case "fetch", "organize":
			if lp.CanEdit {
				return true, true
			}
		case "backup":
			if lp.CanBackup {
				return true, true
			}
		case "av1":
			if lp.CanAV1 {
				return true, true
			}
		}
	}
	return true, false
}

func (a *App) mobileRefreshCacheStats() {
	if !a.canReadPage() || a.mobile == nil {
		return
	}
	a.runRead(func() {
		if !a.node.BackgroundWorkAllowed() {
			return
		}
		u := a.node.MobileCacheUsage()
		a.later(func() {
			if a.mobile != nil {
				a.mobile.cacheBytes = u.TotalBytes
				a.mobile.cacheFiles = u.OfflineFiles
			}
		})
	})
}

// mobileRefreshPeerPerms refreshes the granted library names and actions independently per PC.
func (a *App) mobileRefreshPeerPerms() {
	if !a.canReadPage() || a.mobile == nil {
		return
	}
	ms := a.mobile
	ms.permGen++
	gen := ms.permGen
	ctx, cancel, ok := a.pageContext()
	page := a.pageCtx
	if !ok {
		cancel()
		return
	}
	a.runRead(func() {
		defer cancel()
		paired, err := a.node.Store().ListPairedPeers(ctx)
		if err != nil {
			return
		}
		a.laterQuiet(func() {
			if gen != ms.permGen || page.Err() != nil || a.locked || !a.canReadPage() {
				return
			}
			known := make(map[identity.NodeID]bool, len(paired))
			for _, p := range paired {
				known[p.NodeID] = true
				if len(p.EffectiveAddresses()) == 0 || !p.Online {
					continue
				}
				pctx, stop, allowed := a.pageContext()
				if !allowed {
					stop()
					return
				}
				a.runRead(func() {
					defer stop()
					sp, err := a.node.FetchPeerSelfPermissions(pctx, p.NodeID)
					if err != nil {
						return
					}
					a.laterQuiet(func() {
						if gen != ms.permGen || page.Err() != nil || a.locked || !a.canReadPage() || reflect.DeepEqual(ms.peerPerms[p.NodeID], sp) {
							return
						}
						ms.peerPerms[p.NodeID] = sp
						ms.permRev++
						if a.libraryNodeID == p.NodeID && a.libraryFilterID != "" {
							for _, grant := range sp.Libraries {
								if grant.LibraryID == a.libraryFilterID && grant.CanBrowse {
									a.changed()
									return
								}
							}
							a.selectMobileLibrary(p.NodeID, "", "all")
							return
						}
						a.changed()
					})
				})
			}
			for pid := range ms.peerPerms {
				if !known[pid] {
					delete(ms.peerPerms, pid)
					ms.permRev++
					a.changed()
				}
			}
		})
	})
}

// MobileView renders Momo MyGo's native Android Material 3 Expressive UI,
// adapting between compact Phone (floating overlay navigation dock) and
// unfolded Foldable / Tablet (left Navigation Rail + 2-pane split).
//
// Notes: MyGo's root element already pads the view inside Context.SafeArea()
// (status bar, display cutout, gesture bar, and IME keyboard), so views inside
// MobileView never re-apply safe.Top or safe.Bottom to root containers.
func (a *App) MobileView() {
	c := ui.Current()
	ms := a.ensureMobile()

	lastPal := ms.palette
	lastAccent := a.prefs.Accent
	applyMobileThemes(lastPal, lastAccent)
	ui.Watch(func() bool {
		a.rev.Get()
		return ms.tab == mobTabFavorites && a.onlineFavoriteSelected()
	}, func(online, _ bool) {
		if ms.tab != mobTabFavorites || a.locked {
			return
		}
		if online {
			if ms.detailOpen || ms.historyPending != "" {
				a.dismissLocalPreview()
				a.changed()
			}
		} else {
			a.refreshNow(a.visibleDomains() & (loadFavorites | loadLists | loadHistory))
		}
	})
	ui.Watch(func() uint64 {
		return a.rev.Get()
	}, func(_, _ uint64) {
		if ms.palette != lastPal || a.prefs.Accent != lastAccent {
			lastPal = ms.palette
			lastAccent = a.prefs.Accent
			applyMobileThemes(lastPal, lastAccent)
		}
	})

	c.Root().Style(
		s.Background(func() s.Color {
			a.rev.Get()
			if ms.playing {
				return mobilePlayerBg
			}
			return resolveMobileColorsForAccent(c.Theme().Dark, ms.palette, a.prefs.Accent).Surface
		}),
		s.TextColor(func() s.Color {
			a.rev.Get()
			return resolveMobileColorsForAccent(c.Theme().Dark, ms.palette, a.prefs.Accent).OnSurface
		}),
		s.FontSize(fontBody),
	)

	// Predictive Android system Back / Escape handling.
	manage := a.getManageState()
	ui.Show(func() bool {
		a.rev.Get()
		if manage.verification != nil && !manage.verification.reusing {
			return !a.locked
		}
		if ms.tab == mobTabSettings && ms.settingsSection != 0 && !ms.playing && !ms.detailOpen && !a.webPlayerActive() && !a.resourceActive() {
			return false
		}
		return !a.locked && (ms.playing || ms.detailOpen || ms.pairOpen || ms.tab != mobTabLibrary || ms.filtersOpen || a.webPlayerActive() || a.resourceActive() || a.onlineCanBack())
	}, func() {
		adaptive.BackRouter{func() bool {
			if adaptive.KeyboardVisible(c.SafeArea().Get().Bottom) && c.FocusTakesText() {
				c.Blur()
				return true
			}
			return a.back()
		}}.Bind()
	})
	ui.Shortcut(ui.Alt, ui.KeyLeft, a.mobileBack)
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if !a.locked && manage.verification == nil && ms.tab == mobTabOnline && !a.resourceActive() && !a.webPlayerActive() {
			a.openOnlineSearch()
		}
	})

	// Outer shell keys only on coarse geometry/theme/mode changes — NOT safe
	// insets, tab switches, or data refreshes — so TextInputs keep focus when
	// the keyboard animates and the floating dock animates smoothly.
	type mobShellMode struct {
		check         *verificationWindow
		locked        bool
		playing       bool
		web, resource bool
		split         bool
		dark          bool
		accent        string
		lang          string
		effLang       string
		palette       androidhost.MaterialPalette
	}
	show(a, func() mobShellMode {
		sz := c.Size().Get()
		check := manage.verification
		if check != nil && check.reusing {
			check = nil
		}
		return mobShellMode{
			check:   check,
			locked:  a.locked,
			playing: ms.playing,
			web:     a.webPlayerActive(), resource: !a.nav.resourceCovered && a.resourceActive(),
			split:   !ms.playing && isMobileSplitLayout(sz.Width, sz.Height, ms.posture),
			dark:    c.Theme().Dark,
			accent:  a.prefs.Accent,
			lang:    a.prefs.Language,
			effLang: a.effectiveLanguage(),
			palette: ms.palette,
		}
	}, func(mode mobShellMode) {
		if mode.locked {
			a.lockWall()
			return
		}
		if mode.check != nil && mode.check.mobile != nil {
			a.mobileSiteCheck(mode.check)
			return
		}
		mc := resolveMobileColorsForAccent(mode.dark, ms.palette, mode.accent)
		if mode.web || mode.resource {
			ui.Column().Key("mob-web-host").Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
				if mode.web {
					a.webPlayerPage(true)
					return
				}
				a.resourcePage(true, mode.split)
			})
			return
		}
		if mode.playing {
			a.mobilePlayerScreen(mc)
			return
		}
		if mode.split {
			a.mobileFoldableShell(mc)
			return
		}
		a.mobilePhoneShell(mc)
	})
}

// mobileBack uses the same priority as hardware Back and desktop navigation.
func (a *App) mobileBack() { a.back() }

// backMobilePage unwinds one native mobile layer after web routes have declined Back.
func (a *App) backMobilePage() {
	ms := a.ensureMobile()
	oldTab, oldDetail := ms.tab, ms.detailOpen
	switch {
	case a.locked:
		return
	case ms.playing && (ms.tracksOpen || ms.modeOpen):
		ms.tracksOpen = false
		ms.modeOpen = false
		a.scheduleMobileHUDHide()
	case ms.playing && ms.lockControl:
		ms.lockControl = false
	case ms.playing:
		a.cancelMobileHUDTimer()
		a.mobileSaveProgressNow()
		a.endMobilePlaybackLoad()
		if ms.exo != nil {
			ms.exo.Pause()
		}
		a.restoreMobileDisplay()
		ms.playing = false
		ms.modeOpen = false
		ms.tracksOpen = false
		ms.lockControl = false
		ms.hudHidden = false
		if !ms.detailOpen {
			a.nav.anchor.restore = true
		}
	case ms.historyPending != "":
		ms.historyPending = ""
		ms.workReqSeq++
		a.cancelRefresh()
	case ms.detailOpen:
		if a.resourceActive() && a.resources.coveredDetail != nil {
			v := a.resources.coveredDetail
			a.resources.coveredDetail = nil
			a.openMobileWorkEdition(v.work, v.edition)
			a.nav.resourceCovered = false
			a.getManageState().scrollScope[v.scrollKey] = string(v.work)
			a.scrollState(v.scrollKey).ScrollTo(v.x, v.y)
			return
		}
		ms.detailOpen = false
		ms.workReqSeq++
		a.nav.anchor.restore = true
		a.nav.resourceCovered = false
	case ms.tab == mobTabNodes && ms.confirmRemovePeerID != "":
		ms.confirmRemovePeerID = ""
	case ms.tab == mobTabNodes && ms.pairOpen:
		if ms.pairBusy {
			return
		}
		ms.scanRequest++
		ms.pairOpen = false
		a.pairJoinAddr.Set("")
		a.pairJoinCode.Set("")
		a.getSettingsState().target = nil
		a.pairErr = ""
	case ms.tab == mobTabSettings && ms.downloadSettings:
		if ms.returnToDownloads {
			ms.tab = mobTabDownloads
		}
		ms.downloadSettings, ms.returnToDownloads = false, false
	case ms.tab == mobTabSettings && ms.settingsSection != 0:
		ms.settingsSection = 0
		if len(a.nav.mobilePath) > 0 && a.nav.mobilePath[len(a.nav.mobilePath)-1] == mobTabNodes {
			ms.tab = mobTabNodes
			a.nav.mobilePath = a.nav.mobilePath[:len(a.nav.mobilePath)-1]
		}
	case len(a.nav.mobilePath) > 0:
		i := len(a.nav.mobilePath) - 1
		ms.tab = a.nav.mobilePath[i]
		a.nav.mobilePath = a.nav.mobilePath[:i]
	case ms.tab == mobTabNodes || ms.tab == mobTabSources:
		ms.tab = mobTabSettings
	case ms.tab != mobTabLibrary:
		a.selectMobileTab(mobTabLibrary)
		return
	case ms.filtersOpen:
		ms.filtersOpen = false
	}
	if oldTab != ms.tab || oldDetail != ms.detailOpen {
		a.cancelRefresh()
		a.Refresh()
	}
	a.changed()
}

// openMobileSection records an in-context shortcut, including Library to Devices.
func (a *App) openMobileSection(tab int) {
	ms := a.ensureMobile()
	if ms.tab == tab {
		return
	}
	a.nav.mobilePath = append(a.nav.mobilePath, ms.tab)
	ms.tab = tab
	ms.settingsSection = 0
	a.cancelRefresh()
	a.Refresh()
	if tab == mobTabNodes {
		a.mobileRefreshCacheStats()
		a.mobileRefreshPeerPerms()
	}
	a.changed()
}

// selectMobileTab starts a new path, with History sharing the Favorites data model.
func (a *App) selectMobileTab(tab int) {
	ms := a.ensureMobile()
	a.leaveWebRoutes(false)
	a.nav = navigation{}
	changed := ms.tab != tab || ms.detailOpen || ms.tab == mobTabFavorites
	if tab == mobTabHistory {
		a.localFavoriteScope()
		ms.favSubTab = mobFavSubHistory
		tab = mobTabFavorites
	} else if tab == mobTabFavorites && ms.favSubTab == mobFavSubHistory {
		ms.favSubTab = mobFavSubFavs
	}
	a.touchActivity()
	if tab != mobTabDownloads && tab != mobTabSettings {
		a.downloadDraft = nil
	}
	ms.settingsSection = 0
	ms.scanRequest++
	ms.downloadSettings, ms.returnToDownloads = false, false
	ms.tab = tab
	ms.detailOpen = false
	ms.workReqSeq++
	ms.historyPending, ms.historyError = "", ""
	ms.filtersOpen = false
	if tab != mobTabNodes {
		ms.pairOpen = false
		ms.confirmRemovePeerID = ""
	}
	if changed {
		a.cancelRefresh()
		a.Refresh()
	}
	if tab == mobTabNodes || tab == mobTabSettings {
		a.mobileRefreshCacheStats()
	}
	if tab == mobTabNodes {
		a.mobileRefreshPeerPerms()
	}
	a.changed()
}

// mobileHost binds the application key namespace to the reusable Android bridge.
type mobileHost struct{ androidhost.Host }

// MasterKey loads the original wrapped key only on demand.
func (h *mobileHost) MasterKey() string {
	return h.Host.MasterKey("momo-mygo-master", "momo-master.bin")
}

// mobileStartQRScan opens the platform scanner with the active locale's pairing prompt.
func (a *App) mobileStartQRScan() {
	ms := a.ensureMobile()
	if ms.host == nil || ms.pairBusy || a.locked {
		return
	}
	a.openMobileSection(mobTabNodes)
	ms.scanRequest++
	req := ms.scanRequest
	ms.pairOpen = true
	a.pairErr = ""
	a.changed()
	host := ms.host
	prompt := L.MobScanQRPair()
	a.async(func() {
		qr, err := host.ScanQRCode(a.ctx, prompt)
		a.later(func() {
			if req != ms.scanRequest || !ms.pairOpen || ms.pairBusy || a.locked || ms.tab != mobTabNodes {
				return
			}
			if err != nil {
				a.pairErr = uiErr(err)
				return
			}
			qr = strings.TrimSpace(qr)
			if qr == "" {
				return
			}
			a.getSettingsState().target = nil
			a.pairJoinCode.Set("")
			a.pairJoinAddr.Set(qr)
		})
	})
}

// mobilePhoneShell layers the active phone screen beneath an absolutely
// positioned floating M3 Expressive navigation dock that automatically hides
// whenever the software keyboard or work detail screen is visible.
func (a *App) mobilePhoneShell(mc mobileColors) {
	ms := a.ensureMobile()
	ui.Box().Key("mob-phone").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mc.Surface),
	).Children(func() {
		// Content layer filling the root's safe-area content box.
		ui.Column().Key("mob-body").Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			type routeKey struct {
				detail bool
				tab    int
			}
			show(a, func() routeKey {
				return routeKey{detail: ms.detailOpen && a.selectedWork != "", tab: ms.tab}
			}, func(rk routeKey) {
				if rk.detail {
					a.mobileDetailPane(mc, true)
					return
				}
				if rk.tab != mobTabOnline {
					a.mobileTopBar(mc, rk.tab)
				}
				ui.Column().Key("mob-tab-host").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					switch rk.tab {
					case mobTabOnline:
						show(a, func() uint64 { return a.rev.Get() }, func(uint64) { a.onlinePage(true, false) })
					case mobTabSources:
						show(a, func() uint64 { return a.rev.Get() }, func(uint64) { a.mobileSourcesPage(mc, false) })
					case mobTabFavorites:
						a.mobileFavoritesTab(mc, false)
					case mobTabNodes:
						a.mobileNodesTab(mc, false)
					case mobTabSettings:
						a.mobileSettingsTab(mc, false)
					case mobTabDownloads:
						a.mobileDownloads(mc, false, false)
					default:
						a.mobileLibraryTab(mc, false)
					}
				})
			})
		})

		// Overlay layer: floating stadium navigation dock.
		a.mobileFloatingDock(mc)
	})
}

func (a *App) mobileTopBar(mc mobileColors, tab int) {
	ms := a.ensureMobile()
	title := L.NavLibrary()
	switch tab {
	case mobTabFavorites:
		title = L.NavFavorites()
	case mobTabNodes:
		title = L.NavDevices()
	case mobTabSettings:
		title = L.NavFlowMe()
	case mobTabSources:
		title = L.NavSources()
	case mobTabDownloads:
		title = L.DlTitle()
	}
	ui.Row().Key("mob-top").Style(
		s.Width(s.Fill), s.Height(mobileTopBarH), s.NoShrink(true),
		s.Padding(0, 12, 0, 16), s.Gap(10), s.Align(s.Center),
		s.Background(mc.Surface),
	).Children(func() {
		if tab == mobTabNodes || tab == mobTabSources {
			m3IconBtn("mob-section-back", icArrowLeft, L.ActionBack(), mc.OnSurface, mc.SurfaceContainer).OnClick(a.mobileBack)
		} else {
			brandMark(30)
		}
		ui.Text(title).Style(
			s.FontSize(22), s.FontWeight(600), s.TextColor(mc.OnSurface),
			s.SingleLine(true), s.Grow(1), s.MinWidth(0),
		).Role(ui.RoleHeading).Level(1)
		if tab == mobTabNodes && ms.host != nil {
			m3IconBtn("mob-top-qr", icQrCode, L.MobScanQRBtn(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.mobileStartQRScan)
		}
		a.region(func() any {
			return [2]bool{a.prefs.PrivacyBlur, a.prefs.Lock.Enabled}
		}, func() {
			privIcon := icEye
			privBg := mc.SurfaceContainer
			privFg := mc.OnSurfaceVariant
			if a.prefs.PrivacyBlur {
				privIcon = icEyeOff
				privBg = mc.PrimaryContainer
				privFg = mc.OnPrimaryContainer
			}
			m3IconBtn("mob-priv", privIcon, L.MobPrivacyToggle(), privFg, privBg).OnClick(func() { a.togglePrivacy() })
			if a.prefs.Lock.Enabled {
				m3IconBtn("mob-lock", icLock, L.SettingsLockNow(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.act(func() {
					a.enterLock()
				}))
			}
		})
	})
}

type mobNavDest struct {
	tab   int
	icon  *ui.SVG
	label string
}

func mobileNavDests() []mobNavDest {
	return []mobNavDest{
		{mobTabLibrary, icFilm, L.NavLibrary()},
		{mobTabOnline, icGlobe, L.NavFlowOnline()},
		{mobTabFavorites, icHeart, L.NavFavorites()},
		{mobTabDownloads, icDownload, L.DlTitle()},
		{mobTabSettings, icGear, L.NavFlowMe()},
	}
}

// mobilePrimary maps child pages to the active dock or rail destination.
func (a *App) mobilePrimary(split bool) int {
	ms := a.mobile
	switch ms.tab {
	case mobTabNodes, mobTabSources:
		return mobTabSettings
	case mobTabFavorites:
		if split && ms.favSubTab == mobFavSubHistory && !a.onlineFavoriteSelected() {
			return mobTabHistory
		}
	}
	return ms.tab
}

// mobileFloatingDock draws Kyokai-style Material 3 Expressive floating stadium
// navigation centered 12 dp above the system gesture bar (already inset by
// MyGo's root). It hides while the software keyboard or work detail is open.
func (a *App) mobileFloatingDock(mc mobileColors) {
	c := ui.Current()
	ms := a.ensureMobile()
	animOpts := ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut}
	ui.Show(func() bool {
		a.rev.Get()
		if adaptive.KeyboardVisible(c.SafeArea().Get().Bottom) {
			return false
		}
		return !(ms.detailOpen && a.selectedWork != "") && !(a.onlineRoute() && a.onlineCanBack())
	}, func() {
		ui.Row().Key("mob-dock-wrap").Style(
			s.Position(s.Absolute), s.Left(16), s.Right(16), s.Bottom(mobileDockBottom),
			s.Justify(s.Center),
		).Children(func() {
			ui.Row().Key("mob-dock").Style(
				s.Height(mobileDockH), s.Padding(8), s.Gap(4), s.Align(s.Center),
				s.Radius(mobileDockH/2), s.Background(mc.SurfaceContainerHigh),
				s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.38)),
				s.Shadow(mobileDockShadow),
			).Role(ui.RoleTabList).Children(func() {
				for _, d := range mobileNavDests() {
					dest := d
					onFn := func() bool {
						a.rev.Get()
						return a.mobilePrimary(false) == dest.tab
					}
					// Five touch targets fit even when the active language has a long label.
					pad := ui.AnimateTo(func() float32 {
						if onFn() {
							return 13
						}
						return 11
					}, animOpts)
					tint := ui.AnimateTo(func() float32 {
						if onFn() {
							return 1
						}
						return 0
					}, animOpts)
					fgFn := func() s.Color {
						if onFn() {
							return mc.OnSecondaryContainer
						}
						return mc.OnSurfaceVariant
					}
					bgFn := func() s.Color {
						if v := tint.Get(); v > 0.01 {
							return mc.SecondaryContainer.Alpha(v)
						}
						return s.Transparent
					}
					item := ui.Row().Key("dk-"+strconv.Itoa(dest.tab)).Style(
						s.Height(mobileDockH-16), s.Gap(7), s.Radius((mobileDockH-16)/2),
						s.PaddingLeft(pad.Get), s.PaddingRight(pad.Get),
						s.Background(bgFn), s.Align(s.Center), s.Overflow(s.Clip),
					).Role(ui.RoleTab).Label(dest.label).AccessSelected(onFn).Tooltip(func() string {
						if !onFn() {
							return dest.label
						}
						return ""
					}).OnClick(func() { a.selectMobileTab(dest.tab) })
					mobile.Ink(item)
					item.Children(func() {
						ui.Icon(dest.icon).Style(s.Size(24), s.TextColor(fgFn))
						ui.Show(func() bool { return onFn() && c.Size().Get().Width >= 374 }, func() {
							ui.Text(dest.label).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(mc.OnSecondaryContainer), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(88))
						})
					})
				}
			})
		})
	})
}

// mobileFoldableShell renders the unfolded foldable/tablet layout with a left
// Navigation Rail and 2-pane master-detail split for Library and Favorites.
// Notes: reads Context.SafeArea().Get() inside s.Dynamic so bar/IME inset
// updates reflow the rail without rebuilding the shell or dropping input focus.
func (a *App) mobileFoldableShell(mc mobileColors) {
	c := ui.Current()
	ms := a.ensureMobile()
	ui.Row().Key("mob-fold").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mc.Surface),
	).Children(func() {
		// Left Navigation Rail extended under system bars to match Kyokai.
		ui.Column().Key("mob-rail").Style(
			s.Height(s.Fill), s.NoShrink(true),
			s.Gap(10), s.Align(s.Center), s.Background(mc.SurfaceContainerLow),
			s.Dynamic(func() s.Attr {
				insets := c.SafeArea().Get()
				railBot := insets.Bottom
				if adaptive.KeyboardVisible(railBot) {
					railBot = 0
				}
				return s.Of(
					s.Width(mobileRailW+insets.Left),
					s.Margin(-insets.Top, 0, -railBot, -insets.Left),
					s.Padding(16+insets.Top, 8, 16+railBot, 8+insets.Left),
				)
			}),
		).Role(ui.RoleTabList).Children(func() {
			brandMark(38)
			ui.Box().Style(s.Height(4))
			dests := slices.Insert(mobileNavDests(), 3, mobNavDest{mobTabHistory, icHistory, L.MobHistory()})
			for _, d := range dests {
				dest := d
				onFn := func() bool {
					a.rev.Get()
					return a.mobilePrimary(true) == dest.tab
				}
				fgFn := func() s.Color {
					if onFn() {
						return mc.OnSecondaryContainer
					}
					return mc.OnSurfaceVariant
				}
				tab := ui.Column().Key("rl-"+strconv.Itoa(dest.tab)).Style(
					s.Width(s.Fill), s.Height(58), s.Align(s.Center), s.Justify(s.Center),
					s.Gap(4), s.Overflow(s.Clip), m3Morph(16),
				).Role(ui.RoleTab).Label(dest.label).AccessSelected(onFn).OnClick(func() { a.selectMobileTab(dest.tab) })
				mobile.Ink(tab)
				tab.Children(func() {
					ui.Box().Style(
						s.Width(56), s.Height(32), s.Radius(16),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(func() s.Color {
							if onFn() {
								return mc.SecondaryContainer
							}
							return s.Transparent
						}),
					).Children(func() {
						ui.Icon(dest.icon).Style(s.Size(24), s.TextColor(fgFn))
					})
					ui.Text(dest.label).Style(s.FontSize(11), s.FontWeight(func() s.Weight {
						if onFn() {
							return 600
						}
						return 500
					}), s.TextColor(fgFn), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(mobileRailW-16))
				})
			}
			ui.Box().Style(s.Grow(1))
			a.region(func() any { return a.prefs.PrivacyBlur }, func() {
				privIcon, privFg, privBg := icEye, mc.OnSurfaceVariant, mc.SurfaceContainer
				if a.prefs.PrivacyBlur {
					privIcon, privFg, privBg = icEyeOff, mc.OnPrimaryContainer, mc.PrimaryContainer
				}
				m3IconBtn("rl-priv", privIcon, L.MobPrivacyToggle(), privFg, privBg).OnClick(func() { a.togglePrivacy() })
			})
		})

		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(mc.OutlineVariant.Alpha(0.35)))

		// Content host: 2-pane split for Library/Favorites; centered column for Nodes/Settings.
		type foldRoute struct {
			tab            int
			online, detail bool
		}
		show(a, func() foldRoute {
			online := ms.tab == mobTabFavorites && a.onlineFavoriteSelected()
			return foldRoute{ms.tab, online, ms.detailOpen && (online || ms.tab != mobTabLibrary && ms.tab != mobTabFavorites)}
		}, func(r foldRoute) {
			tab := r.tab
			if tab == mobTabLibrary || tab == mobTabFavorites && !r.online {
				ui.Column().Key("mob-fold-left").Style(
					s.Width(func() float32 {
						w := c.Size().Get().Width
						if w > 0 && w < 720 {
							return max(260, (w-mobileRailW)*0.48)
						}
						return mobileFoldLeftW
					}),
					s.Height(s.Fill), s.NoShrink(true), s.MinHeight(0),
				).Children(func() {
					if tab == mobTabFavorites {
						a.mobileFavoritesTab(mc, true)
					} else {
						a.mobileLibraryTab(mc, true)
					}
				})
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(mc.OutlineVariant.Alpha(0.35)))
				ui.Column().Key("mob-fold-right").Style(
					s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
				).Children(func() {
					a.region(func() any { return [2]any{a.selectedWork, ms.detailOpen} }, func() {
						if ms.detailOpen && a.selectedWork != "" {
							a.mobileDetailPane(mc, true)
						} else {
							ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
								m3EmptyState(mc, "mob-fold-empty", icFilm, "", L.MobSelectWork())
							})
						}
					})
				})
				return
			}
			ui.Column().Key("mob-wide-body").Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				if r.detail {
					a.mobileDetailPane(mc, true)
					return
				}
				if tab == mobTabNodes || tab == mobTabSources {
					a.mobileTopBar(mc, tab)
				}
				if tab == mobTabOnline {
					show(a, func() uint64 { return a.rev.Get() }, func(uint64) { a.onlinePage(true, true) })
				} else if tab == mobTabSources {
					show(a, func() uint64 { return a.rev.Get() }, func(uint64) { a.mobileSourcesPage(mc, true) })
				} else if r.online {
					a.mobileFavoritesTab(mc, true)
				} else if tab == mobTabDownloads {
					a.mobileDownloads(mc, true, false)
				} else if tab == mobTabNodes {
					a.mobileNodesTab(mc, true)
				} else {
					a.mobileSettingsTab(mc, true)
				}
			})
		})
	})
}

func (a *App) mobileLibraryTab(mc mobileColors, split bool) {
	c := ui.Current()
	ms := a.ensureMobile()
	ui.Column().Key("mob-lib-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		a.mobileConnectionBar(mc)
		// Pinned search bar outside the reactive list so typing never loses focus.
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 16, 8, 16), s.NoShrink(true)).Children(func() {
			m3TextField(mc, "mob-search", a.searchInput, icSearch, L.SearchPlaceholder(), true, false, a.applyMobileFilters)
			a.mobileLibraryToolbar(mc)
		})

		a.scrollView("mob-lib-scroll").PullToRefresh(ms.refreshing, a.syncMobileLibrary).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(4, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(split, false) }),
			).Children(func() {
				// Keep filter text fields mounted when a cover or the visible page arrives.
				a.mobileLibrarySelectors(mc)
				type libKey struct {
					grid         bool
					size         string
					filtered     bool
					pairedSig    uint64
					count        int
					total        int
					page         int
					itemsSig     uint64
					selected     identity.MediaID
					blur         bool
					coversLen    int
					coversLoaded int
					favs         int
					cols         int
					scanActive   bool
					scanPct      int
					scanLib      string
					scanTitle    string
					scanDetail   string
					scanErr      string
					warnSig      uint64
					libsSig      uint64
				}
				show(a, func() libKey {
					cols := a.prefs.Library.mobileColumns(c.Size().Get().Width, split)
					sp := a.scanProgress()
					return libKey{
						grid: a.libraryGrid, size: a.prefs.Library.Size,
						filtered:     a.mobileHasFilters() || strings.TrimSpace(a.searchInput.Peek()) != "",
						pairedSig:    a.mobPairedSig(),
						count:        len(a.catalogPage.Items),
						total:        a.catalogPage.Total,
						page:         a.libraryPageNum,
						itemsSig:     a.mobCatalogItemsSig(),
						selected:     a.selectedWork,
						blur:         a.prefs.PrivacyBlur,
						coversLen:    len(a.coverBitmaps),
						coversLoaded: a.mobCoversLoadedCount(),
						favs:         len(a.favorites),
						cols:         cols,
						scanActive:   sp.Active,
						scanPct:      sp.ProgressPct,
						scanLib:      sp.LibraryID,
						scanTitle:    sp.Title,
						scanDetail:   sp.Detail,
						scanErr:      a.scanErr,
						warnSig:      a.mobSyncWarningsSig(),
						libsSig:      a.mobLibrariesSig(),
					}
				}, func(lk libKey) {
					// Sync pause warning banner (#21) and active scan progress bar (#7).
					a.mobSyncWarningCard(mc, "mob-lib-warn", true)
					if lk.scanActive {
						a.mobActiveScanCard(mc, "mob-scan-bar", a.scanProgress())
					}
					if lk.scanErr != "" {
						ui.Row().Key("mob-scan-err").Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center),
							s.Radius(14), s.Background(mc.ErrorContainer),
						).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(mc.OnErrorContainer), s.NoShrink(true))
							ui.Text(lk.scanErr).Style(s.FontSize(12), s.TextColor(mc.OnErrorContainer), s.Grow(1), s.MinWidth(0))
						})
					}

					items := a.catalogPage.Items
					if len(items) == 0 {
						if lk.scanActive {
							m3EmptyState(mc, "mob-lib-scanning", icRefresh, L.ScanFirstRunTitle(a.mobLibraryName(lk.scanLib)), L.ScanFirstRunBody())
						} else if len(a.peerOverview.Paired) == 0 && !lk.filtered {
							a.mobileWelcomeCard(mc)
						} else {
							m3EmptyState(mc, "mob-lib-empty", icFilm, "", L.LibraryEmpty())
						}
						return
					}

					a.beginRows("mob-lib-scroll")
					if lk.grid {
						a.mobileLibraryGrid(items, lk.cols, split, mc)
					} else {
						for _, it := range items {
							a.mobileLibraryRow(it, mc)
						}
					}

					// Pagination bar when catalog exceeds 24 items.
					if a.catalogPage.Size > 0 && a.catalogPage.Total > a.catalogPage.Size {
						totalPages := (a.catalogPage.Total + a.catalogPage.Size - 1) / a.catalogPage.Size
						cur := max(1, a.libraryPageNum)
						ui.Row().Key("mob-pager").Style(
							s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(12), s.PaddingTop(8),
						).Children(func() {
							if cur > 1 {
								m3IconBtn("mob-pg-prev", icArrowLeft, L.ActionBack(), mc.OnSurface, mc.SurfaceContainerHigh).OnClick(func() {
									a.libraryPageNum = cur - 1
									a.resetScroll("mob-lib-scroll")
									a.changed()
									a.refreshNow(loadCatalog)
								})
							}
							ui.Text(L.MobPageInfo(strconv.Itoa(cur), strconv.Itoa(totalPages))).Style(
								s.FontSize(13), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant),
							)
							if cur < totalPages {
								m3TonalBtn(mc, "mob-pg-next", icChevronR, L.MobLoadMore(), false).OnClick(func() {
									a.libraryPageNum = cur + 1
									a.resetScroll("mob-lib-scroll")
									a.changed()
									a.refreshNow(loadCatalog)
								})
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) mobileWelcomeCard(mc mobileColors) {
	ms := a.ensureMobile()
	ui.Column().Key("mob-welcome-wrap").Style(
		s.Width(s.Fill), s.Padding(18, 0, 8, 0), s.Align(s.Center),
	).Children(func() {
		m3Card(mc, "mob-lib-empty").Style(s.Padding(24, 20), s.Gap(18), s.Align(s.Center), s.MaxWidth(440)).Children(func() {
			ui.Box().Style(
				s.Width(72), s.Height(72), s.Radius(22),
				s.Background(mc.PrimaryContainer.Alpha(0.65)),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				brandMark(48)
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(L.MobWelcomeTitle()).Style(
					s.FontSize(20), s.FontWeight(700), s.TextColor(mc.OnSurface), s.TextAlign(s.Center),
				)
				ui.Text(L.MobPairWelcome()).Style(
					s.FontSize(13.5), s.TextColor(mc.OnSurfaceVariant), s.TextAlign(s.Center),
				)
			})

			ui.Column().Style(
				s.Width(s.Fill), s.Padding(14, 14), s.Gap(12),
				s.Radius(16), s.Background(mc.SurfaceContainer.Alpha(0.7)),
			).Children(func() {
				for i, text := range []string{L.MobWelcomeStep1(), L.MobWelcomeStep2(), L.MobWelcomeStep3()} {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Box().Style(
							s.Width(26), s.Height(26), s.Radius(13), s.NoShrink(true),
							s.Background(mc.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(mc.OnPrimaryContainer))
						})
						ui.Text(text).Style(s.FontSize(13), s.TextColor(mc.OnSurface), s.Grow(1), s.MinWidth(0))
					})
				}
			})

			m3FilledBtn(mc, "mob-welcome-pair", icQrCode, L.MobScanQRPair(), false).Style(s.Width(s.Fill)).OnClick(a.act(func() {
				a.openMobileSection(mobTabNodes)
				ms.pairOpen = true
			}))
		})
	})
}

// mobPosterCard renders one portrait media card in the mobile library grid.
// Notes: uncoded works display their real title (never a hardcoded "LOCAL"
// placeholder) and seed synthetic poster tones with posterToneKey so cards vary.
func (a *App) mobPosterCard(it core.CatalogSummary, posterH float32, split bool, mc mobileColors) {
	online := it.LocalAvailable || it.OnlinePeerCount > 0
	rawCode := strings.TrimSpace(it.Code)
	rawTitle := strings.TrimSpace(it.Title)
	var primary, secondary, placeholder, cardLabel string
	if a.prefs.PrivacyBlur {
		if rawCode != "" {
			primary = rawCode
			secondary = L.PrivacyHiddenTitle()
			cardLabel = rawCode
		} else {
			primary = L.PrivacyHiddenTitle()
			cardLabel = L.PrivacyHiddenTitle()
		}
	} else if rawCode != "" {
		primary = rawCode
		if rawTitle != "" && rawTitle != rawCode {
			secondary = rawTitle
		}
		placeholder = rawCode
		cardLabel = rawCode
	} else {
		shown := displayTitle(rawTitle, "", "")
		primary = shown
		secondary = strings.TrimSpace(it.StudioName)
		placeholder = shown
		cardLabel = shown
	}
	selected := split && a.mobile.detailOpen && a.selectedWork == it.MediaID
	cardBg := s.Transparent
	borderW := float32(0)
	borderCol := s.Transparent
	cardPad := float32(0)
	if split {
		// Reserve identical outer inset for every card in the 2-pane master grid
		// so selected and unselected posters share the exact same top baseline.
		borderW = 1.5
		cardPad = 5
		if selected {
			cardBg = mc.SecondaryContainer.Alpha(0.55)
			borderCol = mc.Primary.Alpha(0.75)
		}
	}
	bmp := a.coverBitmapForWork(it.MediaID, it.CoverAsset)
	card := ui.ButtonBase().Key("mpost-"+string(it.MediaID)).Label(cardLabel).Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(cardPad, cardPad, max(cardPad, 4), cardPad),
		s.Radius(14), s.Background(cardBg), s.BorderWidth(borderW), s.BorderColor(borderCol),
		s.Overflow(s.Clip),
	)
	a.routeRow(card, string(it.MediaID), func() { a.openMobileWork(it.MediaID) })
	// Ink captures both axes on tall buttons. Let the list own vertical drags.
	card.Style(s.Pressed(s.Opacity(mobilePressOpacity)))
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
			// Portrait poster surface with overlay badges.
			posterOpacity := float32(1)
			if !online {
				posterOpacity = 0.58
			}
			tone := m3PosterTone(posterToneKey(string(it.MediaID), rawTitle, rawCode))
			posterBg := tone.Alpha(0.22)
			if mc.Dark {
				posterBg = tone.Alpha(0.28)
			}
			if a.prefs.PrivacyBlur || !online {
				posterBg = mc.SurfaceContainerHigh
			}
			ui.Box().Style(
				s.Width(s.Fill), s.Height(posterH), s.Radius(15), s.Overflow(s.Clip),
				s.Background(posterBg), s.Opacity(posterOpacity),
				s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.25)),
			).Children(func() {
				if bmp != nil && !a.prefs.PrivacyBlur {
					ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					a.mobPosterPlaceholder(placeholder, it.StudioName, tone, mc)
				}
				// Top-left overlaid codec / edition / offline pills.
				ui.Row().Style(
					s.Position(s.Absolute), s.Top(8), s.Left(8), s.Gap(4), s.Wrap(true),
				).Children(func() {
					if it.HasAV1 {
						ui.Text("AV1").Style(
							s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")),
							s.Background(s.RGBA(12, 14, 20, 0.72)), s.Padding(2, 6), s.Radius(6),
						)
					}
					if it.EditionCount > 1 {
						ui.Text(L.EditionsCount(it.EditionCount)).Style(
							s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#FFFFFF")),
							s.Background(s.RGBA(12, 14, 20, 0.72)), s.Padding(2, 6), s.Radius(6),
						)
					}
					if !online {
						ui.Text(L.MobOffline()).Style(
							s.FontSize(10), s.FontWeight(600), s.TextColor(s.Hex("#FFFFFF")),
							s.Background(s.RGBA(12, 14, 20, 0.72)), s.Padding(2, 6), s.Radius(6),
						)
					}
				})
				// Top-right favorite heart badge.
				if it.Favored {
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(8), s.Right(8),
						s.Width(24), s.Height(24), s.Radius(12),
						s.Background(s.RGBA(12, 14, 20, 0.58)),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Icon(icHeartFilled).Style(s.Width(13), s.Height(13), s.TextColor(mobileFavRed))
					})
				}
			})

			// Clean metadata below poster (inset 6 dp horizontally to stay clear of card corner clip).
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 6), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(primary).Style(
						s.FontSize(12.5), s.FontWeight(700), s.TextColor(mc.OnSurface),
						s.FontFeatures("tnum"), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
					)
					ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						if year := libraryYear(it.ReleaseDate); year != "" && !a.prefs.PrivacyBlur {
							ui.Text(year).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
						}
						if it.LocalAvailable {
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(mc.Success))
						}
						if it.OnlinePeerCount > 0 {
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(mc.Primary))
						}
						if !online {
							ui.Box().Style(
								s.Width(7), s.Height(7), s.Radius(3.5),
								s.BorderWidth(1.5), s.BorderColor(mc.OnSurfaceVariant),
							)
						}
					})
				})
				if secondary != "" {
					ui.Text(secondary).Style(
						s.FontSize(13), s.Padding(2, 0, 1, 0), s.TextColor(mc.OnSurfaceVariant),
						s.SingleLine(true), s.Ellipsis("…"),
					)
				}
			})
		})
	})
}

func (a *App) mobPosterPlaceholder(code, studio string, tone s.Color, mc mobileColors) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		if !a.prefs.PrivacyBlur {
			// Soft decorative ambient circles for editorial poster balance.
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(-24), s.Right(-24),
				s.Width(96), s.Height(96), s.Radius(48),
				s.Background(tone.Alpha(0.24)),
			)
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(-28), s.Left(-20),
				s.Width(84), s.Height(84), s.Radius(42),
				s.Background(tone.Alpha(0.18)),
			)
		}
		ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(12)).Children(func() {
			if a.prefs.PrivacyBlur {
				ui.Icon(icEyeOff).Style(s.Width(26), s.Height(26), s.TextColor(mc.OnSurfaceVariant.Alpha(0.6)))
				return
			}
			ui.Icon(icFilm).Style(s.Width(24), s.Height(24), s.TextColor(tone.Alpha(0.85)))
			if label := strings.TrimSpace(code); label != "" {
				ui.Text(label).Style(
					s.FontSize(13), s.FontWeight(700), s.TextColor(mc.OnSurface.Alpha(0.85)),
					s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(s.Fill), s.TextAlign(s.Center),
				)
			}
			if studio != "" {
				ui.Text(studio).Style(
					s.FontSize(10.5), s.TextColor(mc.OnSurfaceVariant.Alpha(0.8)),
					s.SingleLine(true), s.Ellipsis("…"), s.TextAlign(s.Center),
				)
			}
		})
	})
}

func (a *App) mobMiniThumb(mid identity.MediaID, code, title, coverAsset string, mc mobileColors) {
	bmp := a.coverBitmapForWork(mid, coverAsset)
	tone := m3PosterTone(posterToneKey(string(mid), title, code))
	ui.Box().Style(
		s.Width(48), s.Height(64), s.NoShrink(true), s.Radius(10), s.Overflow(s.Clip),
		s.Background(tone.Alpha(0.22)), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		if bmp != nil && !a.prefs.PrivacyBlur {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		} else if a.prefs.PrivacyBlur {
			ui.Icon(icEyeOff).Style(s.Width(16), s.Height(16), s.TextColor(mc.OnSurfaceVariant))
		} else {
			ui.Icon(icFilm).Style(s.Width(18), s.Height(18), s.TextColor(tone))
		}
	})
}

// dismissLocalPreview invalidates an in-flight history action and any local split preview.
func (a *App) dismissLocalPreview() {
	if ms := a.mobile; ms != nil {
		ms.detailOpen = false
		ms.workReqSeq++
		ms.historyPending, ms.historyError = "", ""
		a.cancelRefresh()
	}
}

// mobileFavoritesTab keeps the local list mounted during unrelated updates.
func (a *App) mobileFavoritesTab(mc mobileColors, split bool) {
	show(a, func() uint64 {
		if a.onlineFavoriteSelected() {
			return a.rev.Get() + 1
		}
		return 0
	}, func(uint64) {
		if !a.onlineFavorites(true, split) {
			a.mobileLocalFavorites(mc, split)
		}
	})
}

// mobileLocalFavorites remembers each history, favorites and custom-list viewport separately.
func (a *App) mobileLocalFavorites(mc mobileColors, split bool) {
	ms := a.ensureMobile()
	ui.Column().Key("mob-fav-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 16, 10, 16), s.NoShrink(true)).Children(func() {
			m3Segmented(mc, "mob-fav-sub", func() int {
				a.rev.Get()
				return ms.favSubTab
			}, func(idx int) {
				a.touchActivity()
				a.dismissLocalPreview()
				ms.favSubTab = idx
				a.refreshNow(a.visibleDomains() & (loadLists | loadFavorites | loadHistory))
				a.changed()
			}, L.NavFavorites(), L.MobHistory(), L.MobLists())
		})

		show(a, func() string {
			if ms.favSubTab == mobFavSubLists {
				return "mob-list-" + ms.selectedLst
			}
			return "mob-fav-scroll-" + strconv.Itoa(ms.favSubTab)
		}, func(scrollKey string) {
			a.scrollView(scrollKey).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(4, 16, 0, 16), s.Gap(10),
					s.PaddingBottom(func() float32 { return mobileNavBottomPad(split, false) }),
				).Children(func() {
					type favKey struct {
						sub              int
						favsSig          uint64
						histSig          uint64
						listsSig         uint64
						selList          string
						pending, problem string
						coversLen        int
						coversLoaded     int
						blur             bool
					}
					show(a, func() favKey {
						return favKey{
							sub:      ms.favSubTab,
							favsSig:  a.mobFavoritesSig(),
							histSig:  a.mobHistorySig(),
							listsSig: a.mobListsSig(ms.selectedLst, ms.listMembers[ms.selectedLst]),
							selList:  ms.selectedLst,
							pending:  ms.historyPending, problem: ms.historyError,
							coversLen:    len(a.coverBitmaps),
							coversLoaded: a.mobCoversLoadedCount(),
							blur:         a.prefs.PrivacyBlur,
						}
					}, func(_ favKey) {
						a.beginRows(scrollKey)
						switch ms.favSubTab {
						case mobFavSubHistory:
							if len(a.history) == 0 {
								m3EmptyState(mc, "mob-hist-empty", icHistory, "", L.HistoryEmpty())
								return
							}
							if ms.historyError != "" {
								ui.Text(ms.historyError).Style(s.TextColor(mc.OnSurface))
							}
							for _, h := range a.history {
								mid := h.MediaID
								lbl := a.workLabels[mid]
								title := a.mobWorkTitle(mid)
								sub := fmtDurationMs(h.PositionMs)
								if lbl.Code != "" {
									sub = lbl.Code + " · " + sub
								}
								rowKey := "mhist-" + historyRowID(h)
								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
										a.mobWorkListRow(rowKey, mid, lbl.Code, title, sub, lbl.CoverAsset, mc, h.EditionID)
									})
									m3IconBtn(rowKey+"-play", icPlayFilled, L.HistResume(), mc.Primary, mc.SurfaceContainer).Disabled(ms.historyPending != "").OnClick(func() { a.playMobileHistory(h) })
								})
							}
						case mobFavSubLists:
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									m3TextField(mc, "mob-new-list", a.newListName, icList, L.MobNewList(), false, false, nil)
								})
								ui.DynamicOn(func() bool {
									return strings.TrimSpace(a.newListName.Get()) == ""
								}, func(empty bool) {
									m3TonalBtn(mc, "mob-create-list", icPlus, L.MobCreateList(), empty).Style(s.Height(46)).OnClick(func() {
										name := strings.TrimSpace(a.newListName.Peek())
										if a.node == nil || name == "" {
											return
										}
										a.async(func() {
											_, _ = a.node.Store().CreateCustomList(a.ctx, name)
											a.later(func() {
												a.newListName.Set("")
												a.Refresh()
											})
										})
									})
								})
							})
							if len(a.customLists) == 0 {
								m3EmptyState(mc, "mob-lists-empty", icList, "", L.MobLists())
								return
							}
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
								for _, lst := range a.customLists {
									cl := lst
									m3FilterChip(mc, "mlst-"+cl.ListID, nil, cl.Name, ms.selectedLst == cl.ListID, false).OnClick(func() {
										ms.selectedLst = cl.ListID
										ms.detailOpen = false
										a.cancelRefresh()
										a.refreshNow(loadLists)
										a.changed()
									})
								}
							})
							if ms.selectedLst != "" {
								for _, mid := range ms.listMembers[ms.selectedLst] {
									lbl := a.workLabels[mid]
									a.mobWorkListRow("mlitm-"+string(mid), mid, lbl.Code, a.mobWorkTitle(mid), lbl.Code, lbl.CoverAsset, mc)
								}
							}
						default:
							if len(a.favorites) == 0 {
								m3EmptyState(mc, "mob-fav-empty", icHeart, "", L.FavoritesEmpty())
								return
							}
							for _, f := range a.favorites {
								fav := f
								lbl := a.workLabels[fav.MediaID]
								sub := ""
								if fav.Rating > 0 {
									sub = fmt.Sprintf("%d ★", fav.Rating)
								}
								if lbl.Code != "" {
									if sub != "" {
										sub = lbl.Code + " · " + sub
									} else {
										sub = lbl.Code
									}
								}
								a.mobWorkListRow("mfav-"+string(fav.MediaID), fav.MediaID, lbl.Code, a.mobWorkTitle(fav.MediaID), sub, lbl.CoverAsset, mc)
							}
						}
					})
				})
			})
		})
	})
}

// mobWorkListRow binds an optional edition when navigating from a viewing event.
func (a *App) mobWorkListRow(key string, mid identity.MediaID, code, title, sub, coverAsset string, mc mobileColors, edition ...identity.EditionID) {
	row := ui.ButtonBase().Key(key).Label(title).Style(
		s.Width(s.Fill), s.Padding(10, 12), s.Background(mc.SurfaceContainerLow),
		s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.32)),
		s.Overflow(s.Clip), m3Morph(18),
	)
	a.routeRow(row, key, func() {
		if len(edition) > 0 {
			a.openMobileWorkEdition(mid, edition[0])
		} else {
			a.openMobileWork(mid)
		}
	})
	row.Style(s.Pressed(s.Opacity(mobilePressOpacity)))
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			a.mobMiniThumb(mid, code, title, coverAsset, mc)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
				}
			})
			ui.Icon(icChevronR).Style(s.Width(18), s.Height(18), s.TextColor(mc.OnSurfaceVariant.Alpha(0.7)), s.NoShrink(true))
		})
	})
}

func (a *App) mobileNodesTab(mc mobileColors, split bool) {
	ms := a.ensureMobile()
	a.scrollView("mob-nodes-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.Padding(8, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(split, false) }),
			).Children(func() {
				// 0. This device name & unified 4x4 NodeID card (editable inline, matching desktop Devices/Settings).
				a.mobileDeviceNameCard(mc, "mob-nd-dev", true)
				a.region(func() any { return a.peerReadError }, func() {
					if a.peerReadError != "" {
						ui.Text(a.peerReadError).Style(s.TextColor(mc.OnErrorContainer))
					}
				})

				// 0b. Action feedback banner (sync, probe, address save, remove, remote unpair).
				a.region(func() any { return [2]string{ms.nodesNoticeTone, ms.nodesNotice} }, func() {
					if strings.TrimSpace(ms.nodesNotice) == "" {
						return
					}
					bg, fg := mc.SecondaryContainer, mc.OnSecondaryContainer
					switch ms.nodesNoticeTone {
					case "danger", "error":
						bg, fg = mc.ErrorContainer, mc.OnErrorContainer
					case "ok", "success":
						bg, fg = mc.PrimaryContainer, mc.OnPrimaryContainer
					}
					ui.Row().Key("mob-nodes-notice").Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(14),
						s.Background(bg), s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Text(ms.nodesNotice).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
						m3IconBtn("mob-nodes-notice-close", icClose, L.WindowClose(), fg, s.Transparent).Style(s.Width(32), s.Height(32)).OnClick(a.act(func() {
							ms.nodesNotice = ""
							ms.nodesNoticeTone = ""
						}))
					})
				})

				// 1. Sync pause warning banner + connected devices card.
				type peerListKey struct {
					paired        int
					online        int
					pairedSig     uint64
					perm          uint64
					warnSig       uint64
					libsSig       uint64
					syncBusy      bool
					confirmRemove identity.NodeID
					removingPeer  identity.NodeID
					probingCount  int
					cacheFiles    int
				}
				show(a, func() peerListKey {
					on := 0
					for _, p := range a.peerOverview.Paired {
						if p.Online {
							on++
						}
					}
					return peerListKey{
						paired:        len(a.peerOverview.Paired),
						online:        on,
						pairedSig:     a.mobPairedSig(),
						perm:          ms.permRev,
						warnSig:       a.mobSyncWarningsSig(),
						libsSig:       a.mobLibrariesSig(),
						syncBusy:      ms.mobSyncBusy,
						confirmRemove: ms.confirmRemovePeerID,
						removingPeer:  ms.removingPeerID,
						probingCount:  len(ms.probingPeer),
						cacheFiles:    ms.cacheFiles,
					}
				}, func(pk peerListKey) {
					a.mobSyncWarningCard(mc, "mob-nodes-warn", false)
					m3Card(mc, "mob-nodes-card").Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(L.MobConnectedNodes()).Style(
									s.FontSize(15), s.FontWeight(700), s.TextColor(mc.OnSurface),
									s.SingleLine(true),
								)
								if pk.paired > 0 {
									ui.Row().Style(s.Align(s.Center)).Children(func() {
										ui.Text(L.NodesPeersOnline(strconv.Itoa(pk.online), strconv.Itoa(pk.paired))).Style(
											s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnPrimaryContainer),
											s.Background(mc.PrimaryContainer), s.Padding(2, 8), s.Radius(mobilePillRadius),
											s.NoWrap(true),
										)
									})
								}
							})
							mobSyncLbl := L.SyncNowBtn()
							if pk.syncBusy {
								mobSyncLbl = L.ActionSyncingBusy()
							}
							m3TonalBtn(mc, "mob-sync-all", icSync, mobSyncLbl, pk.paired == 0 || pk.syncBusy).Style(s.Height(36), s.Padding(0, 12)).OnClick(func() {
								a.syncMobileLibraryWithFeedback(true)
							})
						})

						if len(a.peerOverview.Paired) == 0 {
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(12), s.Gap(12), s.Align(s.Center),
								s.Radius(14), s.Background(mc.SurfaceContainer.Alpha(0.6)),
							).Children(func() {
								ui.Box().Style(
									s.Width(38), s.Height(38), s.Radius(12), s.NoShrink(true),
									s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
								).Children(func() {
									ui.Icon(icMonitor).Style(s.Width(19), s.Height(19), s.TextColor(mc.OnSurfaceVariant))
								})
								ui.Text(L.NodesNoPeers()).Style(s.FontSize(12.5), s.TextColor(mc.OnSurfaceVariant), s.Grow(1), s.MinWidth(0))
							})
						} else {
							for _, pr := range a.peerOverview.Paired {
								peerNode := pr
								pid := string(peerNode.NodeID)
								probing := ms.probingPeer[peerNode.NodeID]
								confirming := ms.confirmRemovePeerID == peerNode.NodeID
								removing := ms.removingPeerID == peerNode.NodeID
								tileBg, tileFg := mc.SurfaceContainerHigh, mc.OnSurfaceVariant
								rowOpacity := float32(0.72)
								if peerNode.Online || confirming {
									tileBg, tileFg = mc.Success.Alpha(0.16), mc.Success
									rowOpacity = 1
								}
								var metaParts []string
								if plat := mobPlatformLabel(peerNode.Platform); plat != "" {
									metaParts = append(metaParts, plat)
								}
								metaParts = append(metaParts, L.ExploreWorksCount(peerNode.SyncedWorks))
								if peerNode.LastRTTMs > 0 {
									metaParts = append(metaParts, fmt.Sprintf("%d ms", peerNode.LastRTTMs))
								}
								meta := strings.Join(metaParts, " · ")
								ui.Column().Key("mp-"+pid).Style(
									s.Width(s.Fill), s.Padding(12), s.Gap(8),
									s.Radius(16), s.Background(mc.SurfaceContainer), s.Opacity(rowOpacity),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
										ui.Box().Style(
											s.Width(40), s.Height(40), s.Radius(12), s.NoShrink(true),
											s.Background(tileBg), s.Align(s.Center), s.Justify(s.Center),
										).Children(func() {
											ui.Icon(mobPlatformIcon(peerNode.Platform)).Style(s.Width(20), s.Height(20), s.TextColor(tileFg))
										})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(peerNode.DisplayName).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
											ui.Text(meta).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"))
											if peerMyGoID := peerNode.MyGoNodeIDFormatted(); peerMyGoID != "" {
												ui.Row().Key("mp-mygo-"+pid).Style(s.Align(s.Center), s.Gap(5)).Children(func() {
													ui.Text(L.NetNodeIDLabel()).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(mc.OnSurfaceVariant))
													ui.Text(peerMyGoID).Style(s.FontSize(11), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(mc.Primary))
												})
											}
											if effAddrs := peerNode.EffectiveAddresses(); len(effAddrs) > 0 {
												addrLine := effAddrs[0]
												if len(effAddrs) > 1 {
													addrLine += fmt.Sprintf(" (+%d)", len(effAddrs)-1)
												}
												tier, kind, src := peerNode.EndpointInfo(effAddrs[0])
												ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
													ui.Text(addrLine).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
													ui.Text(endpointKindLabel(tier, kind, src)).Style(
														s.FontSize(10), s.FontWeight(600), s.TextColor(mc.Primary),
														s.Background(mc.SurfaceContainerHigh), s.Padding(1, 6), s.Radius(mobilePillRadius), s.NoShrink(true),
													)
												})
											}
										})
									})
									ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
										probeLbl := L.NodesTestConn()
										if !peerNode.Online {
											probeLbl = L.DevicesReconnect()
										}
										if probing {
											probeLbl = L.ActionTestingBusy()
										}
										m3OutlinedBtn(mc, "mp-probe-"+pid, icRefresh, probeLbl, mc.Primary).Disabled(probing || removing).Style(s.Height(32), s.Padding(0, 10)).OnClick(func() {
											a.mobileProbePeer(peerNode.NodeID)
										})
										m3OutlinedBtn(mc, "mp-addr-btn-"+pid, icLink, L.NodesAddressesBtn(), mc.Primary).Disabled(removing).Style(s.Height(32), s.Padding(0, 10)).OnClick(a.act(func() {
											sst := a.getSettingsState()
											if sst.editPeerAddrID == peerNode.NodeID {
												sst.editPeerAddrID = ""
												sst.editPeerAddrName = ""
												sst.editPeerAddrErr = ""
												return
											}
											sst.editPeerAddrID = peerNode.NodeID
											sst.editPeerAddrName = peerNode.DisplayName
											sst.editPeerAddrErr = ""
											sst.editPeerAddrSig.Set(strings.Join(peerNode.ManualAddresses, ", "))
										}))
										ui.Box().Style(s.Grow(1))
										m3OutlinedBtn(mc, "mp-rev-"+pid, nil, L.ActionRemove(), mc.Error).Disabled(removing).Style(s.Height(32), s.Padding(0, 12)).OnClick(a.act(func() {
											if ms.confirmRemovePeerID == peerNode.NodeID {
												ms.confirmRemovePeerID = ""
											} else {
												ms.confirmRemovePeerID = peerNode.NodeID
											}
										}))
									})
									if confirming {
										confirmBody := L.MobRemoveConfirmBody(peerNode.DisplayName)
										if pk.cacheFiles > 0 && len(a.peerOverview.Paired) == 1 {
											confirmBody = L.MobRemoveConfirmBodyWithCache(pk.cacheFiles, peerNode.DisplayName)
										}
										ui.Column().Key("mp-rev-box-"+pid).Style(
											s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
											s.Radius(12), s.Background(mc.ErrorContainer),
										).Children(func() {
											ui.Text(confirmBody).Style(s.FontSize(12), s.TextColor(mc.OnErrorContainer))
											ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
												m3OutlinedBtn(mc, "mp-rev-cancel-"+pid, nil, L.ActionCancel(), mc.OnErrorContainer).Disabled(removing).Style(s.Height(32), s.Padding(0, 12)).OnClick(a.act(func() {
													ms.confirmRemovePeerID = ""
												}))
												confirmLbl := L.MobRemoveConfirmBtn()
												if removing {
													confirmLbl = L.NodesRemovingBusy()
												}
												m3FilledBtn(mc, "mp-rev-confirm-"+pid, icTrash, confirmLbl, removing).Style(s.Height(32), s.Padding(0, 12), s.Background(mc.Error)).OnClick(func() {
													if a.node == nil || ms.removingPeerID != "" {
														return
													}
													ms.removingPeerID = peerNode.NodeID
													a.changed()
													a.async(func() {
														err := a.node.RevokePeer(a.ctx, peerNode.NodeID)
														a.later(func() {
															ms.removingPeerID = ""
															if err != nil {
																ms.nodesNotice = uiErr(err)
																ms.nodesNoticeTone = "danger"
																return
															}
															ms.confirmRemovePeerID = ""
															a.stopPeerPlayback(peerNode.NodeID)
															delete(ms.peerPerms, peerNode.NodeID)
															if sst := a.getSettingsState(); sst.editPeerAddrID == peerNode.NodeID {
																sst.editPeerAddrID = ""
																sst.editPeerAddrName = ""
																sst.editPeerAddrErr = ""
															}
															a.coverBitmaps = map[string]*ui.Bitmap{}
															ms.nodesNotice = L.NodesRemovedNotice(peerNode.DisplayName)
															ms.nodesNoticeTone = "ok"
															a.mobileRefreshCacheStats()
															a.Refresh()
														})
													})
												})
											})
										})
									}
									if sp, ok := ms.peerPerms[peerNode.NodeID]; ok {
										var badges []string
										for _, lp := range sp.Libraries {
											if lp.CanBrowse {
												badges = appendUniqueStr(badges, L.NodesPermBrowse())
											}
											if lp.CanPlay {
												badges = appendUniqueStr(badges, L.NodesPermPlay())
											}
											if lp.CanEdit {
												badges = appendUniqueStr(badges, L.NodesPermEdit())
											}
											if lp.CanBackup {
												badges = appendUniqueStr(badges, L.NavSync())
											}
											if lp.CanAV1 {
												badges = appendUniqueStr(badges, L.NodesPermAV1())
											}
										}
										badges = appendUniqueStr(badges, L.NodesPermUserdata())
										if len(badges) > 0 {
											ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true)).Children(func() {
												for _, b := range badges {
													ui.Text(b).Style(
														s.FontSize(11), s.FontWeight(500), s.TextColor(mc.OnSurfaceVariant),
														s.Background(mc.SurfaceContainerHigh), s.Padding(2, 8), s.Radius(mobilePillRadius),
													)
												}
											})
										}
									}
									ui.Text(L.DevicesPhoneAutoAccess()).Style(
										s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant),
									)
								})
							}
						}
					})
				})

				// 1b. Separate reactive peer address editor so typing stays mounted across refreshes.
				ui.Show(func() bool {
					a.rev.Get()
					return a.getSettingsState().editPeerAddrID != ""
				}, func() {
					sst := a.getSettingsState()
					m3Card(mc, "mob-peer-addr-form").Children(func() {
						title := L.NodesAddressesBtn()
						if sst.editPeerAddrName != "" {
							title = sst.editPeerAddrName + " · " + title
						}
						ui.Text(title).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))

						// Section 1: Peer-shared manual (Tier 2) & auto-detected endpoints (Tier 3).
						var activePeer *storage.PairedPeer
						for i := range a.peerOverview.Paired {
							if a.peerOverview.Paired[i].NodeID == sst.editPeerAddrID {
								activePeer = &a.peerOverview.Paired[i]
								break
							}
						}
						ui.Text(L.NodesPeerSyncedTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface))
						if activePeer == nil || len(activePeer.RemoteEndpoints) == 0 {
							ui.Text(L.NodesPeerSyncedEmpty()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
						} else {
							synced := orderedPeerRemoteEndpoints(*activePeer)
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								for i, ep := range synced {
									tier := 3
									if ep.Source == storage.EndpointSourcePeerManual {
										tier = 2
									}
									badge := endpointKindLabel(tier, ep.Kind, ep.Source)
									stLabel, stColor := mobEndpointStatusText(mc, *activePeer, ep)
									ui.Column().Key(fmt.Sprintf("mob-ep-%d", i)).Style(
										s.Width(s.Fill), s.Padding(6, 10), s.Gap(3),
										s.Radius(12), s.Background(mc.SurfaceContainer),
									).Children(func() {
										ui.Text(ep.Addr).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
										ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
											ui.Text(badge).Style(
												s.FontSize(10.5), s.FontWeight(600), s.TextColor(mc.Primary),
												s.Background(mc.SurfaceContainerHigh), s.Padding(2, 7), s.Radius(mobilePillRadius),
											)
											ui.Box().Style(s.Grow(1))
											if stLabel != "" {
												ui.Text(stLabel).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(stColor), s.NoWrap(true))
											}
										})
									})
								}
							})
						}

						// Section 2: Tier 1 manual override addresses from this device.
						ui.Text(L.NodesPeerManualTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface), s.PaddingTop(4))
						m3TextField(mc, "mp-edit-addr", sst.editPeerAddrSig, icLink, L.NodesAddressesPlaceholder(), false, false, func() {
							if !sst.editPeerAddrBusy && sst.editPeerAddrID != "" {
								a.savePeerAddresses(sst.editPeerAddrID, sst.editPeerAddrSig.Peek())
							}
						})
						ui.Text(L.NodesPeerManualHint()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
						a.region(func() any { return [2]any{sst.editPeerAddrBusy, sst.editPeerAddrErr} }, func() {
							if sst.editPeerAddrErr != "" {
								ui.Text(sst.editPeerAddrErr).Style(s.FontSize(12), s.TextColor(mc.Error))
							}
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
								m3OutlinedBtn(mc, "mp-edit-addr-cancel", nil, L.ActionCancel(), mc.OnSurfaceVariant).Style(s.Height(38), s.Padding(0, 14)).OnClick(a.act(func() {
									sst.editPeerAddrID = ""
									sst.editPeerAddrName = ""
									sst.editPeerAddrErr = ""
								}))
								m3FilledBtn(mc, "mp-edit-addr-save", icCheck, L.ActionSave(), sst.editPeerAddrBusy).Style(s.Height(38), s.Padding(0, 16)).OnClick(func() {
									if !sst.editPeerAddrBusy && sst.editPeerAddrID != "" {
										a.savePeerAddresses(sst.editPeerAddrID, sst.editPeerAddrSig.Peek())
									}
								})
							})
						})
					})
				})

				// 2. Primary Pair toggle + separate reactive form so typing stays mounted.
				m3FilledBtn(mc, "mob-pair-toggle", icQrCode, L.MobScanQRPair(), false).Style(s.Width(s.Fill), s.Height(52)).OnClick(a.act(func() {
					if ms.pairBusy {
						return
					}
					ms.scanRequest++
					ms.pairOpen = !ms.pairOpen
					a.pairErr = ""
					a.getSettingsState().target = nil
					a.pairJoinCode.Set("")
					a.pairJoinAddr.Set("")
					if ms.pairOpen {
						a.refreshDiscoveryAsync()
					}
				}))

				ui.Show(func() bool {
					a.rev.Get()
					return ms.pairOpen
				}, func() {
					m3Card(mc, "mob-pair-form").Children(func() {
						if localNodeID := a.mygoNodeIDFormatted(); localNodeID != "" {
							sst := a.getSettingsState()
							copyLbl := L.NetCopyNodeID()
							if sst.nodeIDCopied {
								copyLbl = L.NetNodeIDCopied()
							}
							ui.Row().Key("mob-pair-nodeid").Style(
								s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center),
								s.Radius(14), s.Background(mc.SurfaceContainer),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									ui.Text(L.NetNodeIDLabel()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnSurfaceVariant))
									ui.Text(localNodeID).Style(s.FontSize(13), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface))
								})
								m3TonalBtn(mc, "mob-pair-copy-id", icCopy, copyLbl, false).Style(s.Height(32), s.Padding(0, 10)).OnClick(func() {
									a.copyMyGoNodeID()
								})
							})
						}
						if ms.host != nil {
							m3TonalBtn(mc, "mp-scan-qr", icQrCode, L.MobScanQRBtn(), false).Style(s.Width(s.Fill), s.Height(46)).OnClick(a.mobileStartQRScan)
						}
						ui.Text(L.PairDialogSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
						ui.Column().Disabled(func() bool { a.rev.Get(); return ms.pairBusy }).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							m3TextField(mc, "mp-addr", a.pairJoinAddr, icLink, L.NetPairNodeIDPlaceholder(), false, false, func() {
								if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.pairJoinAddr.Peek())), "momo://") && !ms.pairBusy {
									a.mobileSubmitPair()
								}
							}, a.pairTargetEdited)
							ui.Text(L.NetPairNodeIDHint()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
							m3TextField(mc, "mp-code", a.pairJoinCode, icKey, L.PairJoinCode(), false, false, func() {
								if !ms.pairBusy {
									a.mobileSubmitPair()
								}
							})
						})
						a.region(func() any { return [3]any{ms.pairBusy, a.pairErr, a.getSettingsState().target} }, func() {
							if a.pairErr != "" {
								ui.Row().Style(
									s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
									s.Background(mc.ErrorContainer),
								).Children(func() {
									ui.Text(a.pairErr).Style(s.FontSize(12.5), s.TextColor(mc.OnErrorContainer))
								})
							}
							if msg := a.pairEvidence(); msg != "" {
								ui.Text(msg).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant), s.Width(s.Fill))
							}
							joinLbl := a.pairAction()
							if ms.pairBusy {
								joinLbl = L.MobPairingBusy()
							}
							m3FilledBtn(mc, "mp-join", icCheck, joinLbl, ms.pairBusy).Style(s.Width(s.Fill)).OnClick(func() {
								if !ms.pairBusy {
									a.mobileSubmitPair()
								}
							})
						})
					})
				})

				// 2b. EasyTier MyGo App Network Assistant, Android coexistence & overlay guidance.
				a.mobileAssistantAndOverlaySection(mc)

				// 3. Discovered LAN devices.
				a.region(func() any { return a.mobDiscoveredSig() }, func() {
					if len(a.peerOverview.Discovered) == 0 {
						return
					}
					m3Card(mc, "mob-lan").Children(func() {
						ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
						for _, d := range a.peerOverview.Discovered {
							disc := d
							dk := string(disc.NodeID)
							if dk == "" {
								dk = disc.MyGoNodeID
							}
							if dk == "" {
								dk = disc.PeerAddr
							}
							var subParts []string
							if src := discoveredSourceLabel(disc); src != "" {
								subParts = append(subParts, src)
							}
							if nid := identity.FormatMyGoNodeID(disc.MyGoNodeID); nid != "" {
								subParts = append(subParts, nid)
							}
							if disc.PeerAddr != "" {
								subParts = append(subParts, disc.PeerAddr)
							}
							ui.Row().Key("md-"+dk).Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Align(s.Center), s.Gap(10),
								s.Radius(14), s.Background(mc.SurfaceContainer),
							).Children(func() {
								ui.Icon(mobPlatformIcon(disc.Platform)).Style(s.Width(18), s.Height(18), s.TextColor(mc.Primary))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									ui.Text(disc.DisplayName).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
									if len(subParts) > 0 {
										ui.Text(strings.Join(subParts, " · ")).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"))
									}
								})
								m3TonalBtn(mc, "md-use-"+dk, nil, L.DevicesConnectBtn(), false).Style(s.Height(34), s.Padding(0, 12)).OnClick(func() {
									a.pairFromDiscoveredPeer(disc, true)
								})
							})
						}
					})
				})

				// 4. Privacy & offline downloads quick card.
				a.region(func() any { return [3]any{a.prefs.Lock.Enabled, ms.cacheBytes, ms.cacheFiles} }, func() {
					m3Card(mc, "mob-nodes-priv").Children(func() {
						ui.Text(L.MobOfflineDownloads()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(4, 0)).Children(func() {
							ui.Box().Style(
								s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
								s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Icon(icFingerprint).Style(s.Width(18), s.Height(18), s.TextColor(mc.Primary))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(L.MobBiometricLock()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Text(L.MobLockOnBg()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
							})
							m3IconBtn("mob-nd-lock", icChevronR, L.SettingsPrivacy(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.act(func() { a.openMobileSection(mobTabSettings); ms.settingsSection = mobPrivacy }))
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(4, 0)).Children(func() {
							ui.Box().Style(
								s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
								s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Icon(icHardDrive).Style(s.Width(18), s.Height(18), s.TextColor(mc.OnSurfaceVariant))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(L.MobSavedOfflineCount(fmtBytes(ms.cacheBytes))).Style(s.FontSize(13.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface))
								ui.Text(L.MobVideosOfflineCount(ms.cacheFiles)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
							})
							m3TonalBtn(mc, "mob-nd-clear", icTrash, L.MobTapToClear(), ms.cacheBytes <= 0).Style(s.Height(34), s.Padding(0, 12)).OnClick(func() {
								a.mobileClearCache()
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) mobileDeviceNameCard(mc mobileColors, keyPrefix string, showCopyRow bool) {
	st := a.getSettingsState()
	a.region(func() any {
		return [6]any{a.machineName(), st.editingDeviceName, st.deviceNameErr, st.deviceNameNotice, a.mygoNodeIDFormatted(), st.nodeIDCopied}
	}, func() {
		m3Card(mc, keyPrefix+"-card").Style(s.Padding(12, 14), s.Gap(8)).Children(func() {
			if !showCopyRow && st.editingDeviceName && a.node != nil {
				ui.Text(L.SettingsDeviceName()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
				m3TextField(mc, keyPrefix+"-in", st.editDeviceName, icSmartphone, L.SettingsDeviceNameHint(), false, false, func() {
					a.saveDeviceName(st.editDeviceName.Peek())
				})
				if st.deviceNameErr != "" {
					ui.Text(st.deviceNameErr).Style(s.FontSize(12), s.TextColor(mc.Error))
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
					m3OutlinedBtn(mc, keyPrefix+"-cancel", nil, L.ActionCancel(), mc.OnSurfaceVariant).Style(s.Height(36), s.Padding(0, 14)).OnClick(a.act(func() {
						st.editingDeviceName = false
						st.deviceNameErr = ""
					}))
					m3FilledBtn(mc, keyPrefix+"-save", icCheck, L.ActionSave(), false).Style(s.Height(36), s.Padding(0, 16)).OnClick(func() {
						a.saveDeviceName(st.editDeviceName.Peek())
					})
				})
				return
			}
			nodeID := a.mygoNodeIDFormatted()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Box().Style(
					s.Width(38), s.Height(38), s.Radius(12), s.NoShrink(true),
					s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Icon(icSmartphone).Style(s.Width(19), s.Height(19), s.TextColor(mc.Primary))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(L.SettingsDeviceName()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(mc.OnSurfaceVariant))
					ui.Text(a.machineName()).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
					if !showCopyRow && nodeID != "" {
						ui.Text(L.NetNodeIDLabel()+" · "+nodeID).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
					}
					if st.deviceNameNotice != "" {
						ui.Text(st.deviceNameNotice).Style(s.FontSize(11.5), s.TextColor(mc.Success))
					}
				})
				if a.node != nil {
					m3TonalBtn(mc, keyPrefix+"-edit", icPencil, L.ActionEdit(), false).Style(s.Height(34), s.Padding(0, 12)).OnClick(a.act(func() {
						if showCopyRow {
							ms := a.ensureMobile()
							a.openMobileSection(mobTabSettings)
							ms.settingsSection = mobGeneral
							if st.editingDeviceName {
								return
							}
						}
						st.editingDeviceName = true
						st.deviceNameErr = ""
						st.deviceNameNotice = ""
						st.editDeviceName.Set(a.machineName())
					}))
				}
			})
			if showCopyRow && nodeID != "" {
				copyLbl := L.NetCopyNodeID()
				if st.nodeIDCopied {
					copyLbl = L.NetNodeIDCopied()
				}
				ui.Row().Key(keyPrefix+"-nodeid-row").Style(
					s.Width(s.Fill), s.Padding(6, 10), s.Radius(12),
					s.Background(mc.SurfaceContainer), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Text(L.NetNodeIDLabel()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnSurfaceVariant), s.NoWrap(true))
					ui.Text(nodeID).Style(s.FontSize(12.5), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface), s.Grow(1), s.SingleLine(true))
					m3TonalBtn(mc, keyPrefix+"-copy-id", icCopy, copyLbl, false).Style(s.Height(28), s.Padding(0, 10)).OnClick(func() {
						a.copyMyGoNodeID()
					})
				})
			}
		})
	})
}

func (a *App) mobileClearCache() {
	ms := a.ensureMobile()
	if a.node == nil || ms.cacheBytes <= 0 {
		return
	}
	a.async(func() {
		_ = a.node.ClearMobileCache(a.ctx, true)
		a.later(func() {
			a.coverBitmaps = map[string]*ui.Bitmap{}
			ms.notice = L.MobTapToClear()
			a.mobileRefreshCacheStats()
			a.Refresh()
		})
	})
}

const (
	mobGeneral = iota + 1
	mobGesture
	mobPrivacy
	mobOffline
	mobDiagnostics
)

// mobileSettingsTab routes each category independently and preserves the Downloads return route.
func (a *App) mobileSettingsTab(mc mobileColors, split bool) {
	ms := a.ensureMobile()
	show(a, func() bool { return ms.downloadSettings }, func(edit bool) {
		if edit {
			a.mobileDownloads(mc, split, true)
			return
		}
		back := adaptive.BackRouter{func() bool {
			if a.locked || ms.settingsSection == 0 {
				return false
			}
			a.mobileBack()
			return true
		}}
		back.FollowStack(func() []string {
			a.rev.Get()
			if ms.settingsSection == 0 {
				return []string{"/"}
			}
			return []string{"/", "/" + strconv.Itoa(ms.settingsSection)}
		}, nil, func(route *ui.Route) {
			section, _ := strconv.Atoi(strings.TrimPrefix(route.Path(), "/"))
			if section != 0 {
				ui.Shortcut(0, ui.KeyEscape, a.mobileBack)
			}
			a.mobileSettingsList(mc, split, section)
		})
	})
}

// mobileSettingsList keeps a stable directory and separate scroll state for each section.
func (a *App) mobileSettingsList(mc mobileColors, split bool, section int) {
	ms := a.ensureMobile()
	a.scrollView("mob-set-"+strconv.Itoa(section)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.Padding(8, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(split, false) }),
			).Children(func() {
				type category struct {
					section int
					title   string
					icon    *ui.SVG
				}
				if section == 0 {
					for _, dest := range []mobNavDest{{mobTabNodes, icServer, L.NavDevices()}, {mobTabSources, icGlobe, L.NavSources()}} {
						ui.ButtonBase().Key("my-"+strconv.Itoa(dest.tab)).Label(dest.label).Style(s.Width(s.Fill), s.MinHeight(56), s.Padding(10, 16), s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainer), s.Align(s.Center), s.Gap(12)).OnClick(func() { a.openMobileSection(dest.tab) }).Children(func() {
							ui.Icon(dest.icon).Style(s.Size(22), s.TextColor(mc.Primary))
							ui.Text(dest.label).Style(s.Grow(1), s.TextColor(mc.OnSurface))
							ui.Icon(icChevronR).Style(s.Size(18), s.TextColor(mc.OnSurfaceVariant))
						})
					}
					ui.Text(L.NavSettings()).Role(ui.RoleHeading).Level(2).Style(s.TextColor(mc.OnSurfaceVariant), s.FontWeight(600))
				}
				categories := []category{{mobGeneral, L.SettingsGeneral(), prefGeneral}, {mobGesture, L.MobGestures(), icPlay}, {mobPrivacy, L.SettingsPrivacy(), icShieldCheck}}
				if a.node != nil && a.node.Downloads != nil {
					categories = append(categories, category{0, L.DlSettings(), icDownload})
				}
				categories = append(categories, category{mobOffline, L.MobOfflineDownloads(), icHardDrive}, category{mobDiagnostics, L.SettingsDiagnostics(), icLog})
				for _, entry := range categories {
					if section == 0 {
						ui.ButtonBase().Key("category-"+strconv.Itoa(entry.section)).Label(entry.title).Style(s.Width(s.Fill), s.MinHeight(56), s.Padding(10, 16), s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainer), s.Align(s.Center), s.Gap(12)).OnClick(a.act(func() {
							ms.settingsSection = entry.section
							ms.downloadSettings = entry.section == 0
							ms.returnToDownloads = false
						})).Children(func() {
							ui.Icon(entry.icon).Style(s.Size(22), s.TextColor(mc.Primary))
							ui.Text(entry.title).Style(s.Grow(1), s.MinWidth(0), s.TextColor(mc.OnSurface), s.FontWeight(600))
							ui.Icon(icChevronR).Style(s.Size(18), s.TextColor(mc.OnSurfaceVariant))
						})
					} else if section == entry.section {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							m3IconBtn("category-back", icArrowLeft, L.ActionBack(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.mobileBack)
							ui.Text(entry.title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(18), s.FontWeight(600), s.TextColor(mc.OnSurface))
						})
					}
				}
				switch section {
				case mobGeneral:
					a.region(func() any { return [3]string{a.prefs.Language, a.prefs.Theme, a.prefs.Accent} }, func() {
						m3Card(mc, "mob-set-appear").Children(func() {
							ui.Text(L.SettingsLanguage()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
							a.languagePicker("mobile-language")

							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
							ui.Text(L.SettingsTheme()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
							m3Segmented(mc, "mth-seg", func() int {
								a.rev.Get()
								if a.prefs.Theme == "light" {
									return 1
								}
								if a.prefs.Theme == "dark" {
									return 2
								}
								return 0
							}, func(idx int) {
								vals := []string{"system", "light", "dark"}
								a.setTheme(vals[idx])
							}, L.SettingsThemeSystem(), L.SettingsThemeLight(), L.SettingsThemeDark())

							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
							ui.Text(L.SettingsAccent()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
							m3Segmented(mc, "macc-seg", func() int {
								a.rev.Get()
								if a.prefs.Accent == accentPeach {
									return 1
								}
								return 0
							}, func(idx int) {
								if idx == 1 {
									a.setAccent(accentPeach)
								} else {
									a.setAccent(accentSystem)
								}
							}, L.SettingsAccentSystem(), L.SettingsAccentPeach())
						})
					})

					a.mobileDeviceNameCard(mc, "mob-set-dev", false)
					show(a, func() [2]sitePreference {
						return [2]sitePreference{a.prefs.Sites[filmSources[0]], a.prefs.Sites[filmSources[1]]}
					}, func(_ [2]sitePreference) {
						m3Card(mc, "mob-set-site-language").Children(func() {
							ui.Text(L.WebLanguage()).Style(s.FontSize(fontBody), s.FontWeight(600), s.TextColor(mc.OnSurface))
							a.websiteLanguageSettings(true)
						})
					})
				case mobGesture:
					a.mobileGestureSettings(mc)
				case mobPrivacy:
					type privKey struct {
						lockOn    bool
						lockMode  string
						lockErr   string
						blur      bool
						hideHist  bool
						blurStart bool
						idleMin   int
					}
					show(a, func() privKey {
						return privKey{
							lockOn: a.prefs.Lock.Enabled, lockMode: a.lockSetupMode, lockErr: a.lockSetupErr,
							blur: a.prefs.PrivacyBlur, hideHist: a.prefs.Lock.HideHistoryHome,
							blurStart: a.prefs.Lock.BlurOnStart, idleMin: a.prefs.Lock.IdleMinutes,
						}
					}, func(_ privKey) {
						m3Card(mc, "mob-set-priv").Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
								ui.Icon(icLock).Style(s.Width(20), s.Height(20), s.TextColor(mc.Primary))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(L.SettingsAppLock()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(mc.OnSurface))
									ui.Text(L.SettingsAppLockDesc()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
								})
								if a.prefs.Lock.Enabled {
									m3TonalBtn(mc, "mst-lock-now", icLock, L.SettingsLockNow(), false).Style(s.Height(32), s.Padding(0, 10)).OnClick(a.act(func() {
										a.enterLock()
									}))
								}
								m3Switch("mst-lock-sw", func() bool {
									a.rev.Get()
									return a.prefs.Lock.Enabled
								}, L.SettingsAppLock(), func(_ bool) {
									a.lockSetupFirst.Set("")
									a.lockSetupConfirm.Set("")
									a.lockSetupErr = ""
									if a.prefs.Lock.Enabled {
										a.lockSetupMode = "disable"
									} else {
										a.lockSetupMode = "enable"
									}
									a.changed()
								})
							})

							if a.lockSetupMode != "" {
								ui.Column().Key("mst-pin-form").Style(
									s.Width(s.Fill), s.Padding(12), s.Gap(10),
									s.Radius(16), s.Background(mc.SurfaceContainer),
								).Children(func() {
									if a.lockSetupMode == "enable" {
										m3TextField(mc, "mst-pin-1", a.lockSetupFirst, icKey, L.LockPINPlaceholder(), false, true, nil)
										m3TextField(mc, "mst-pin-2", a.lockSetupConfirm, icKey, L.LockPINConfirm(), false, true, func() { a.submitLockSetup() })
									} else {
										m3TextField(mc, "mst-pin-cur", a.lockSetupFirst, icKey, L.LockPINCurrent(), false, true, func() { a.submitLockSetup() })
									}
									if a.lockSetupErr != "" {
										ui.Text(a.lockSetupErr).Style(s.FontSize(12), s.TextColor(mc.Error))
									}
									ui.Row().Style(s.Gap(8)).Children(func() {
										m3FilledBtn(mc, "mst-pin-save", nil, L.ActionSave(), false).Style(s.Height(40), s.Grow(1)).OnClick(func() { a.submitLockSetup() })
										m3OutlinedBtn(mc, "mst-pin-cancel", nil, L.ActionCancel(), mc.OnSurface).Style(s.Height(40)).OnClick(a.act(func() {
											a.lockSetupMode = ""
											a.lockSetupFirst.Set("")
											a.lockSetupConfirm.Set("")
											a.lockSetupErr = ""
										}))
									})
								})
							}

							a.mobSwitchRow(mc, "mst-blur", icEye, L.SettingsPrivacyBlur(), func() bool {
								a.rev.Get()
								return a.prefs.PrivacyBlur
							}, func(_ bool) {
								a.togglePrivacy()
							})
							a.mobSwitchRow(mc, "mst-hide-hist", icHistory, L.SettingsHideHistory(), func() bool {
								a.rev.Get()
								return a.prefs.Lock.HideHistoryHome
							}, func(v bool) {
								pr := a.prefs
								pr.Lock.HideHistoryHome = v
								a.savePrefs(pr)
							})
							a.mobSwitchRow(mc, "mst-blur-start", icEyeOff, L.LockBlurOnStart(), func() bool {
								a.rev.Get()
								return a.prefs.Lock.BlurOnStart
							}, func(v bool) {
								pr := a.prefs
								pr.Lock.BlurOnStart = v
								a.savePrefs(pr)
							})

							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
							ui.Text(L.LockIdleMinutes()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
							m3Segmented(mc, "midle-seg", func() int {
								a.rev.Get()
								switch a.prefs.Lock.IdleMinutes {
								case 1:
									return 0
								case 5:
									return 1
								case 15, 30:
									return 2
								default:
									return 3
								}
							}, func(idx int) {
								mins := []int{1, 5, 15, 0}
								pr := a.prefs
								pr.Lock.IdleMinutes = mins[idx]
								a.savePrefs(pr)
							}, L.IdleLock1Min(), L.IdleLock5Min(), L.IdleLock15Min(), L.IdleLockNever())

							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(4)).Children(func() {
								ui.Icon(icShield).Style(s.Width(15), s.Height(15), s.TextColor(mc.Success))
								ui.Text(L.SettingsZeroTelemetry()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant), s.Grow(1))
							})
						})
					})

					// Offline cache card.
				case mobOffline:
					a.region(func() any { return [2]any{ms.cacheBytes, ms.cacheFiles} }, func() {
						m3Card(mc, "mob-cache-card").Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
								ui.Icon(icHardDrive).Style(s.Width(20), s.Height(20), s.TextColor(mc.OnSurfaceVariant))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(L.MobSavedOfflineCount(fmtBytes(ms.cacheBytes))).Style(s.FontSize(13.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface))
									ui.Text(L.MobVideosOfflineCount(ms.cacheFiles)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
								})
								m3TonalBtn(mc, "mob-clear-cache", icTrash, L.MobTapToClear(), ms.cacheBytes <= 0).Style(s.Height(36), s.Padding(0, 12)).OnClick(func() {
									a.mobileClearCache()
								})
							})
						})
					})

				case mobDiagnostics:
					a.region(func() any { return a.diagNotice }, func() {
						m3Card(mc, "mob-diag-card").Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(L.SettingsDiagnostics()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface), s.Grow(1))
								m3OutlinedBtn(mc, "mst-export-diag", icDownload, L.SettingsExportDiag(), mc.Primary).Style(s.Height(34), s.Padding(0, 12)).OnClick(func() {
									if a.node == nil {
										return
									}
									win := a.window
									a.async(func() {
										dest := filepath.Join(a.dir, "diagnostics-latest.json")
										_, err := a.node.WriteDiagnosticsJSON(a.ctx, dest)
										if err == nil && win != nil {
											if saved, serr := mygo.Dialog.SaveCopy(dest, "momo-diagnostics.json"); serr == nil && saved != "" {
												dest = saved
											}
										}
										a.later(func() {
											if err != nil {
												a.diagNotice = uiErr(err)
											} else {
												a.diagNotice = L.SettingsDiagSaved(filepath.Base(dest))
											}
										})
									})
								})
							})
							ui.Text(L.SettingsDiagVersion(version.Version, core.ProtocolVersion)).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
							if a.diagNotice != "" {
								ui.Text(a.diagNotice).Style(s.FontSize(12), s.TextColor(mc.Primary))
							}
						})
					})
				}
			})
		})
	})
}

func (a *App) mobSwitchRow(mc mobileColors, key string, icon *ui.SVG, label string, on func() bool, onChange func(bool)) {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(2, 0)).Children(func() {
		ui.Icon(icon).Style(s.Width(19), s.Height(19), s.TextColor(mc.OnSurfaceVariant))
		ui.Text(label).Style(s.FontSize(13.5), s.TextColor(mc.OnSurface), s.Grow(1), s.MinWidth(0))
		m3Switch(key, on, label, onChange)
	})
}

func (a *App) mobileDetailPane(mc mobileColors, showBack bool) {
	ms := a.ensureMobile()
	type detKey struct {
		workID       identity.MediaID
		edID         identity.EditionID
		detailID     identity.MediaID
		code         string
		title        string
		synopsis     string
		coverAsset   string
		coverLoaded  bool
		fav          bool
		rating       int
		edSig        uint64
		fileSig      uint64
		relSig       uint64
		srcSig       uint64
		pairedSig    uint64
		targetPeer   identity.NodeID
		permRev      uint64
		workListsSig uint64
		decCount     int
		hasAV1HW     bool
		userPickedEd bool
		blur         bool
		notice       string
	}
	show(a, func() detKey {
		var detID identity.MediaID
		var code, title, synopsis, coverAsset string
		var coverLoaded, fav bool
		var rating int
		var edSig, fileSig, relSig uint64
		if det := a.workDetail; det != nil {
			detID = det.Work.MediaID
			code = det.Work.Code
			title = det.Work.Title
			synopsis = det.Work.Synopsis
			coverAsset = det.Work.CoverAsset
			coverLoaded = a.mobCoverLoaded(det.Work.MediaID, det.Work.CoverAsset)
			fav = det.Favorite.Favored
			rating = det.Favorite.Rating
			edSig = mobHashEditions(det.Editions)
			fileSig = mobHashFiles(det.Files)
			relSig = mobHashRelations(det.Relations)
		}
		return detKey{
			workID:       a.selectedWork,
			edID:         a.selectedEd,
			detailID:     detID,
			code:         code,
			title:        title,
			synopsis:     synopsis,
			coverAsset:   coverAsset,
			coverLoaded:  coverLoaded,
			fav:          fav,
			rating:       rating,
			edSig:        edSig,
			fileSig:      fileSig,
			relSig:       relSig,
			srcSig:       mobHashSources(ms.sources),
			pairedSig:    a.mobPairedSig(),
			targetPeer:   ms.targetPeer,
			permRev:      ms.permRev,
			workListsSig: a.mobWorkListsSig(ms.workLists),
			decCount:     len(ms.decoders),
			hasAV1HW:     ms.hasAV1Hardware(),
			userPickedEd: ms.userPickedEd,
			blur:         a.prefs.PrivacyBlur,
			notice:       ms.notice,
		}
	}, func(_ detKey) {
		det := a.workDetail
		if det != nil && a.selectedWork != "" && det.Work.MediaID != a.selectedWork {
			det = nil
		}
		ui.Column().Key("mob-detail-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			if showBack {
				ui.Row().Key("mob-det-top").Style(
					s.Width(s.Fill), s.Height(mobileTopBarH), s.NoShrink(true),
					s.Padding(0, 12), s.Align(s.Center), s.Gap(8),
					s.Background(mc.Surface),
				).Children(func() {
					m3IconBtn("mob-det-back", icArrowLeft, L.ActionBack(), mc.OnSurface, mc.SurfaceContainer).OnClick(a.mobileBack)
					heading := L.WorkDetailsTitle()
					if det != nil {
						if rawCode := strings.TrimSpace(det.Work.Code); rawCode != "" {
							heading = rawCode
						} else if a.prefs.PrivacyBlur {
							heading = L.PrivacyHiddenTitle()
						} else {
							heading = displayTitle(det.Work.Title, "", L.WorkDetailsTitle())
						}
					}
					ui.Text(heading).Style(
						s.FontSize(19), s.FontWeight(700), s.FontFeatures("tnum"),
						s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
					)
					if det != nil {
						a.mobFavIconBtn(det, mc)
					}
				})
			}

			a.scrollViewScoped("mob-detail-scroll", string(a.selectedWork)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(8, 16, 32, 16), s.Gap(14)).Children(func() {
					if det == nil {
						m3EmptyState(mc, "mob-det-loading", icFilm, "", L.MobSelectWork())
						return
					}

					// Active edition & resume state (prefer first edition with an available file
					// unless the user explicitly selected another edition for this work).
					localNodeID := a.mobLocalNodeID()
					activeEdID := a.selectedEd
					var activeResumeMs int64
					if len(det.Editions) > 0 {
						if !editionInDetail(det, activeEdID) || (!ms.userPickedEd && !editionHasAvailableFile(det, ms.sources, activeEdID)) {
							activeEdID = pickDefaultMobileEdition(det, ms.sources, localNodeID)
						}
						for _, ed := range det.Editions {
							if ed.Edition.EditionID == activeEdID && !ed.Progress.Completed && ed.Progress.PositionMs > 0 {
								activeResumeMs = ed.Progress.PositionMs
							}
						}
					}

					// Hero row.
					title := displayTitle(det.Work.Title, det.Work.Code, L.WorkDetailsTitle())
					if a.prefs.PrivacyBlur {
						title = L.PrivacyHiddenTitle()
					}
					bmp := a.coverBitmapForWork(det.Work.MediaID, det.Work.CoverAsset)
					tone := m3PosterTone(posterToneKey(string(det.Work.MediaID), det.Work.Title, det.Work.Code))
					placeholder := displayTitle(det.Work.Code, det.Work.Title, "")
					m3Card(mc, "mob-det-hero").Style(s.Padding(14)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
							ui.Box().Style(
								s.Width(110), s.Height(156), s.NoShrink(true),
								s.Radius(14), s.Overflow(s.Clip), s.Shadow(mobilePosterShadow),
								s.Background(tone.Alpha(0.24)),
							).Children(func() {
								if bmp != nil && !a.prefs.PrivacyBlur {
									ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
								} else {
									a.mobPosterPlaceholder(placeholder, det.Relations.StudioName, tone, mc)
								}
							})

							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(7)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
									ui.Text(title).Style(
										s.FontSize(18), s.FontWeight(700), s.TextColor(mc.OnSurface),
										s.Grow(1), s.MinWidth(0),
									)
									if !showBack {
										a.mobFavIconBtn(det, mc)
									}
								})
								var metaParts []string
								if !showBack && det.Work.Code != "" {
									metaParts = append(metaParts, det.Work.Code)
								}
								if det.Relations.StudioName != "" && !a.prefs.PrivacyBlur {
									metaParts = append(metaParts, det.Relations.StudioName)
								}
								if det.Work.ReleaseDate != "" {
									metaParts = append(metaParts, det.Work.ReleaseDate)
								}
								if det.Relations.SeriesName != "" && !a.prefs.PrivacyBlur {
									metaParts = append(metaParts, det.Relations.SeriesName)
								}
								if len(metaParts) > 0 {
									ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(12.5), s.TextColor(mc.OnSurfaceVariant))
								}

								// Interactive 1-5 SVG star rating.
								ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
									for star := 1; star <= 5; star++ {
										st := star
										icon, col := icStar, mc.OutlineVariant
										if st <= det.Favorite.Rating {
											icon, col = icStarFilled, mobileStarGold
										}
										sb := ui.ButtonBase().Key(fmt.Sprintf("mstar-%d", st)).Label(fmt.Sprintf("%d ★", st)).Style(
											s.Width(28), s.Height(28), s.Radius(14),
											s.Align(s.Center), s.Justify(s.Center),
										).OnClick(func() {
											if a.node == nil {
												return
											}
											mid := det.Work.MediaID
											fav := det.Favorite.Favored
											note := det.Favorite.Note
											a.async(func() {
												a.saveDetailFavorite(mid, fav, st, note)
											})
										})
										sb.Children(func() {
											ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(col))
										})
									}
								})

								// Separate edition pills tucked beneath stars.
								if len(det.Editions) > 0 {
									ui.Row().Key("mob-ed-pills").Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.PaddingTop(2)).Children(func() {
										for _, ed := range det.Editions {
											e := ed.Edition
											lbl := e.Label
											if e.DurationMs > 0 {
												lbl += " · " + fmtDurationMs(e.DurationMs)
											}
											if !ed.Progress.Completed && ed.Progress.PositionMs > 0 {
												lbl += " (" + fmtDurationMs(ed.Progress.PositionMs) + ")"
											}
											m3FilterChip(mc, "med-pill-"+string(e.EditionID), nil, lbl, activeEdID == e.EditionID, false).Style(s.Height(28), s.Padding(0, 10)).OnClick(func() {
												ms.userPickedEd = true
												a.selectedEd = e.EditionID
												a.mobileLoadSources(det.Work.MediaID)
												a.changed()
											})
										}
									})
								}
							})
						})
					})

					// Scope displayed sources strictly to the active edition so distinct cuts never mix.
					edSources := ms.sources
					if activeEdID != "" {
						var filtered []resolver.Candidate
						for _, cand := range ms.sources {
							if cand.EditionID == activeEdID {
								filtered = append(filtered, cand)
							}
						}
						edSources = filtered
					}

					// Full-width primary Play / Resume CTA.
					playLbl := L.ActionPlay()
					if activeResumeMs > 0 {
						playLbl = L.MobResumeAt(fmtDurationMs(activeResumeMs))
					}
					if len(edSources) > 0 {
						best := edSources[0]
						playLbl += " · " + best.NodeName
					}
					playEnabled := len(edSources) > 0
					play := m3FilledBtn(mc, "mob-play-btn", icPlayFilled, playLbl, !playEnabled).Style(s.Width(s.Fill), s.Height(52)).OnClick(func() {
						if len(edSources) > 0 {
							a.nav.playControl = "mob-play-btn"
							a.startMobilePlayback(edSources[0])
						} else {
							ms.notice = L.PlayerNoMedia()
							a.changed()
						}
					})

					a.detailPlayControl(play, "mob-play-btn")
					m3TonalBtn(mc, "mob-find-resources", icSearch, L.NavFlowFindResources(), false).Style(s.Width(s.Fill)).OnClick(func() {
						a.findResources("local:"+string(det.Work.MediaID), det.Work.Code, det.Work.Title)
					})
					if lib := libraryForPeerInDetail(det, localNodeID); lib != "" && localNodeID != "" {
						a.mobileWorkFetch(mc, det, lib)
					}
					// Synopsis.
					if det.Work.Synopsis != "" && !a.prefs.PrivacyBlur {
						m3Card(mc, "mob-det-syn").Children(func() {
							ui.Text(det.Work.Synopsis).Style(s.FontSize(13.5), s.TextColor(mc.OnSurfaceVariant))
						})
					}

					// Playback sources card (human-readable delivery modes, zero raw enums).
					m3Card(mc, "mob-det-sources").Children(func() {
						av1Badge := L.MobAV1SWFallback()
						av1Bg, av1Fg := mc.SurfaceContainerHigh, mc.OnSurfaceVariant
						if ms.hasAV1Hardware() {
							av1Badge = L.MobAV1HWReady()
							av1Bg, av1Fg = mc.Success.Alpha(0.16), mc.Success
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(L.MobPlaybackSources()).Style(
								s.FontSize(14.5), s.FontWeight(700), s.TextColor(mc.OnSurface),
								s.SingleLine(true), s.Grow(1), s.MinWidth(0),
							)
							ui.Text(av1Badge).Style(
								s.FontSize(11), s.FontWeight(600), s.TextColor(av1Fg),
								s.Background(av1Bg), s.Padding(3, 9), s.Radius(mobilePillRadius), s.NoWrap(true),
							)
						})
						if len(edSources) == 0 {
							ui.Text(L.PlayerNoMedia()).Style(s.FontSize(12.5), s.TextColor(mc.OnSurfaceVariant))
						}
						for i, cand := range edSources {
							c := cand
							codecLbl := m3CodecLabel(c.VideoCodec)
							sub := fmt.Sprintf("%d ms", c.RTTMs)
							if c.IsLocal {
								sub = L.MobCached()
							}
							if codecLbl != "" {
								sub = codecLbl + " · " + sub
							}
							modeLbl := m3DeliveryModeLabel(c.Mode)
							srcKey := "msrc-" + string(c.NodeID) + "-" + string(c.FileID)
							if c.NodeID == "" && c.FileID == "" {
								srcKey = fmt.Sprintf("msrc-%d", i)
							}
							row := ui.ButtonBase().Key(srcKey).Label(c.NodeName+" "+modeLbl).Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Background(mc.SurfaceContainer),
								s.Overflow(s.Clip), m3Morph(14),
							).OnClick(func() { a.nav.playControl = srcKey; a.startMobilePlayback(c) })
							a.detailPlayControl(row, srcKey)
							mobile.Ink(row)
							row.Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
									dotCol := mc.Success
									if !c.IsLocal && i > 0 {
										dotCol = mc.Primary
									}
									ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										srcTitle := c.NodeName + " · " + modeLbl
										if c.PartNumber > 0 {
											srcTitle = fmt.Sprintf("#%d · %s", c.PartNumber, srcTitle)
										}
										ui.Text(srcTitle).Style(
											s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface),
											s.SingleLine(true), s.Ellipsis("…"),
										)
										ui.Text(sub).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
									})
									if i == 0 {
										ui.Text(L.MobBest()).Style(
											s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnPrimaryContainer),
											s.Background(mc.PrimaryContainer), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoWrap(true),
										)
									}
									ui.Box().Style(
										s.Width(32), s.Height(32), s.Radius(16), s.NoShrink(true),
										s.Background(mc.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center),
									).Children(func() {
										ui.Icon(icPlayFilled).Style(s.Width(13), s.Height(13), s.TextColor(mc.OnPrimaryContainer))
									})
								})
							})
						}
					})

					// Performers & Tags card.
					if !a.prefs.PrivacyBlur && (len(det.Relations.Performers) > 0 || len(det.Relations.Tags) > 0) {
						m3Card(mc, "mob-det-meta").Children(func() {
							if len(det.Relations.Performers) > 0 {
								ui.Text(L.MobPerformers()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
									for i, pf := range det.Relations.Performers {
										pfKey := "mpf-" + pf.ID
										if pf.ID == "" {
											pfKey = fmt.Sprintf("mpf-%d", i)
										}
										ui.Text(pf.Name).Key(pfKey).Style(
											s.FontSize(12), s.FontWeight(500), s.TextColor(mc.OnSecondaryContainer),
											s.Background(mc.SecondaryContainer), s.Padding(4, 10), s.Radius(mobilePillRadius),
										)
									}
								})
							}
							if len(det.Relations.Tags) > 0 {
								ui.Text(L.MobTags()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
									for i, tg := range det.Relations.Tags {
										tgKey := "mtg-" + tg.ID
										if tg.ID == "" {
											tgKey = fmt.Sprintf("mtg-%d", i)
										}
										ui.Text(tg.Name).Key(tgKey).Style(
											s.FontSize(12), s.TextColor(mc.OnSurfaceVariant),
											s.Background(mc.SurfaceContainer), s.Padding(4, 10), s.Radius(mobilePillRadius),
										)
									}
								})
							}
						})
					}

					// Custom lists membership card.
					if len(a.customLists) > 0 {
						m3Card(mc, "mob-det-lists").Children(func() {
							ui.Text(L.MobLists()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								for _, lst := range a.customLists {
									cl := lst
									inList := ms.workLists[cl.ListID]
									m3FilterChip(mc, "mwl-"+cl.ListID, nil, cl.Name, inList, false).OnClick(func() {
										if a.node == nil {
											return
										}
										next := !inList
										mid := det.Work.MediaID
										a.async(func() {
											if err := a.node.Store().SetCustomListItem(a.ctx, cl.ListID, mid, next); err != nil {
												return
											}
											a.pushUserdataToPeersAsync()
											a.later(func() {
												if a.selectedWork != mid {
													return
												}
												if next {
													ms.workLists[cl.ListID] = true
												} else {
													delete(ms.workLists, cl.ListID)
												}
											})
										})
									})
								}
							})
						})
					}

					// Remote device actions card: 2-column M3 icon action tile grid.
					m3Card(mc, "mob-remote-act").Children(func() {
						ui.Text(L.MobRemoteActions()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(mc.OnSurface))
						targetPeer, targetLib := a.resolveMobileActionTarget(det)
						hasPaired := len(a.peerOverview.Paired) > 0
						hasRemoteSource := false
						for _, cand := range edSources {
							if !cand.IsLocal {
								hasRemoteSource = true
								break
							}
						}
						if hasPaired {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								for _, pr := range a.peerOverview.Paired {
									pp := pr
									m3FilterChip(mc, "mtp-"+string(pp.NodeID), nil, pp.DisplayName, targetPeer == pp.NodeID, false).Style(s.MaxWidth(220)).OnClick(a.act(func() {
										ms.targetPeer = pp.NodeID
									}))
								}
							})
						}
						type actSpec struct {
							key, lbl, action string
							icon             *ui.SVG
							tonal            bool
							fn               func()
						}
						actions := []actSpec{
							{
								key: "mact-off", lbl: L.MobSaveOffline(), icon: icDownload, tonal: true,
								fn: func() {
									if a.node == nil {
										return
									}
									mid := det.Work.MediaID
									edID := activeEdID
									a.async(func() {
										_, err := a.node.SaveEditionOffline(a.ctx, mid, edID)
										a.later(func() {
											if err != nil {
												ms.notice = uiErr(err)
											} else {
												ms.notice = L.MobSaveOffline() + " · " + L.TaskStatusCompleted()
											}
											a.mobileRefreshCacheStats()
											a.mobileLoadSources(mid)
											a.Refresh()
										})
									})
								},
							},
							{key: "mact-fetch", lbl: L.MobTriggerFetch(), action: "fetch", icon: icRefresh},
							{key: "mact-org", lbl: L.MobTriggerOrganize(), action: "organize", icon: icFolderTree},
							{key: "mact-bak", lbl: L.NavSync(), action: "backup", icon: icSync},
							{key: "mact-av1", lbl: L.MobTriggerAV1(), action: "av1", icon: icZap},
						}
						renderTile := func(spec actSpec) {
							disabled := false
							tip := ""
							if spec.action != "" {
								if !hasPaired || targetPeer == "" {
									disabled = true
									tip = L.DevicesNoDevices()
								} else {
									known, allowed := ms.canRunRemoteAction(targetPeer, targetLib, spec.action)
									disabled = !known || !allowed
									if known && !allowed {
										tip = L.MobNoPermission()
									}
								}
							} else if spec.key == "mact-off" {
								disabled = !hasPaired || !hasRemoteSource
							}
							tile := m3ActionTile(mc, spec.key, spec.icon, spec.lbl, spec.tonal, disabled)
							if tip != "" {
								tile.Tooltip(tip)
							}
							tile.OnClick(func() {
								if disabled {
									return
								}
								if spec.fn != nil {
									spec.fn()
									return
								}
								a.triggerMobileRemoteAction(targetPeer, targetLib, spec.action, det.Work.MediaID)
							})
						}
						for i := 0; i < len(actions); i += 2 {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								renderTile(actions[i])
								if i+1 < len(actions) {
									renderTile(actions[i+1])
								} else {
									ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 12))
								}
							})
						}
						if ms.notice != "" {
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(8, 12), s.Radius(12),
								s.Background(mc.SecondaryContainer),
							).Children(func() {
								ui.Text(ms.notice).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(mc.OnSecondaryContainer))
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) mobFavIconBtn(det *core.WorkDetail, mc mobileColors) {
	icon, fg, bg := icHeart, mc.OnSurfaceVariant, mc.SurfaceContainer
	if det.Favorite.Favored {
		icon, fg, bg = icHeartFilled, mobileFavRed, mobileFavRed.Alpha(0.14)
	}
	m3IconBtn("mob-fav-btn", icon, L.MobToggleFavorite(), fg, bg).OnClick(func() {
		if a.node == nil {
			return
		}
		nextFav := !det.Favorite.Favored
		mid := det.Work.MediaID
		a.async(func() {
			a.saveDetailFavorite(mid, nextFav, det.Favorite.Rating, det.Favorite.Note)
		})
	})
}

func (a *App) resolveMobileActionTarget(det *core.WorkDetail) (identity.NodeID, identity.LibraryID) {
	ms := a.ensureMobile()
	if ms.targetPeer != "" {
		for _, p := range a.peerOverview.Paired {
			if p.NodeID == ms.targetPeer {
				return ms.targetPeer, libraryForPeerInDetail(det, ms.targetPeer)
			}
		}
	}
	if det != nil {
		for _, f := range det.Files {
			if f.NodeID != "" && (a.node == nil || f.NodeID != a.node.Config().NodeID) {
				return f.NodeID, f.LibraryID
			}
		}
	}
	for _, c := range ms.sources {
		if !c.IsLocal && c.NodeID != "" {
			return c.NodeID, libraryForPeerInDetail(det, c.NodeID)
		}
	}
	if len(a.peerOverview.Paired) == 1 {
		pid := a.peerOverview.Paired[0].NodeID
		return pid, libraryForPeerInDetail(det, pid)
	}
	return "", ""
}

func libraryForPeerInDetail(det *core.WorkDetail, peerID identity.NodeID) identity.LibraryID {
	if det == nil {
		return ""
	}
	for _, f := range det.Files {
		if f.NodeID == peerID && f.LibraryID != "" {
			return f.LibraryID
		}
	}
	return ""
}

func (a *App) triggerMobileRemoteAction(targetPeer identity.NodeID, targetLib identity.LibraryID, action string, mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.node == nil || targetPeer == "" {
		ms.notice = L.NodesNoPeers()
		a.changed()
		return
	}
	a.async(func() {
		resp, err := a.node.TriggerRemoteManage(a.ctx, targetPeer, peer.ManageTriggerRequest{
			Action:    action,
			LibraryID: targetLib,
			MediaID:   mid,
		})
		a.later(func() {
			if err != nil {
				ms.notice = uiErr(err)
			} else {
				ms.notice = mobRemoteActionNotice(action, resp)
			}
		})
	})
}

func (a *App) mobileSubmitPair() { a.submitPair(true) }

func (a *App) openMobileWork(mid identity.MediaID) {
	a.openMobileWorkEdition(mid, "")
}

// playMobileHistory resolves the selected viewing event without adding a detail screen.
func (a *App) playMobileHistory(h storage.WatchHistoryEntry) {
	ms := a.ensureMobile()
	if a.locked || !a.canReadPage() || ms.historyPending != "" {
		return
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	ms.workReqSeq++
	seq := ms.workReqSeq
	ms.historyPending, ms.historyError = historyRowID(h), ""
	a.rememberRow("mhist-" + ms.historyPending)
	caps, policy := ms.clientCaps(), a.prefs.effectiveSourcePolicy()
	a.changed()
	a.runRead(func() {
		choices, err := a.node.ResolvePlaybackSourcesWithCaps(ctx, h.MediaID, h.EditionID, policy, caps)
		a.later(func() {
			defer cancel()
			if ms.workReqSeq != seq {
				return
			}
			ms.historyPending = ""
			if a.locked || ctx.Err() != nil || ms.tab != mobTabFavorites || ms.favSubTab != mobFavSubHistory || a.onlineFavoriteSelected() {
				return
			}
			if err != nil || len(choices) == 0 {
				ms.historyError = L.PlayerNoMedia()
				return
			}
			ms.detailOpen = false
			a.selectedWork, a.selectedEd = h.MediaID, h.EditionID
			ms.sources = choices
			a.startMobilePlayback(choices[0])
		})
	})
}

// openMobileWorkEdition replaces the right pane in place when the screen unfolds.
func (a *App) openMobileWorkEdition(mid identity.MediaID, edID identity.EditionID) {
	ms := a.ensureMobile()
	if ms.detailOpen && !a.nav.resourceCovered && a.resourceActive() {
		ss := a.scrollState("mob-detail-scroll")
		a.resources.coveredDetail = &visit{work: a.selectedWork, edition: a.selectedEd, scrollKey: "mob-detail-scroll", x: ss.X(), y: ss.Y()}
	}
	a.nav.resourceCovered = a.resourceActive()
	ms.historyPending, ms.historyError = "", ""
	if a.selectedWork != mid {
		a.selectedEd = ""
		a.workDetail = nil
		a.workDetailNotice = ""
		ms.userPickedEd = false
		ms.sources = nil
		ms.workLists = map[string]bool{}
		ms.targetPeer = ""
		ms.notice = ""
	}
	a.selectedWork = mid
	if edID != "" || !ms.detailOpen {
		a.selectedEd, ms.userPickedEd = edID, edID != ""
	}
	ms.detailOpen = true
	ms.workReqSeq++
	a.cancelRefresh()
	a.changed()
	a.Refresh()
}

func appendUniqueStr(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

// mobLocalNodeID returns the local node's NodeID, or empty when no node is bound.
func (a *App) mobLocalNodeID() identity.NodeID {
	if a.node == nil {
		return ""
	}
	return a.node.Config().NodeID
}

// mobLibraryName resolves a library display name by ID, falling back to the
// sole configured library name or the generic localized Library label.
func (a *App) mobLibraryName(id string) string {
	for _, lib := range a.libraries {
		if string(lib.LibraryID) == id && strings.TrimSpace(lib.Name) != "" {
			return lib.Name
		}
	}
	if id == "" && len(a.libraries) == 1 && strings.TrimSpace(a.libraries[0].Name) != "" {
		return a.libraries[0].Name
	}
	return L.NavLibrary()
}

// mobWorkTitle resolves a user-facing title for mid from workLabels or the
// active catalog page, honoring PrivacyBlur and avoiding the NavLibrary fallback.
func (a *App) mobWorkTitle(mid identity.MediaID) string {
	if lbl, ok := a.workLabels[mid]; ok {
		if t := strings.TrimSpace(lbl.Title); t != "" {
			if a.prefs.PrivacyBlur {
				return L.PrivacyHiddenTitle()
			}
			return t
		}
		if c := strings.TrimSpace(lbl.Code); c != "" {
			return c
		}
	}
	for _, it := range a.catalogPage.Items {
		if it.MediaID == mid {
			if t := strings.TrimSpace(it.Title); t != "" {
				if a.prefs.PrivacyBlur {
					return L.PrivacyHiddenTitle()
				}
				return t
			}
			if c := strings.TrimSpace(it.Code); c != "" {
				return c
			}
		}
	}
	if a.prefs.PrivacyBlur {
		return L.PrivacyHiddenTitle()
	}
	return L.WorkDetailsTitle()
}

// mobPlatformLabel maps a Go/peer platform string (e.g. "windows/arm64") to its
// localized user-facing OS label.
func mobPlatformLabel(platform string) string {
	base := strings.ToLower(strings.TrimSpace(platform))
	if i := strings.IndexByte(base, '/'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "windows":
		return L.PlatformWindows()
	case "darwin", "macos":
		return L.PlatformMacOS()
	case "linux":
		return L.PlatformLinux()
	case "android":
		return L.PlatformAndroid()
	default:
		return humanizeToken(base)
	}
}

// mobPlatformIcon returns a representative device icon for a peer platform.
func mobPlatformIcon(platform string) *ui.SVG {
	base := strings.ToLower(strings.TrimSpace(platform))
	if i := strings.IndexByte(base, '/'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "darwin", "macos":
		return icLaptop
	case "android":
		return icSmartphone
	default:
		return icMonitor
	}
}

// mobRemoteActionNotice converts a remote management trigger response into a
// localized, redacted user notice instead of surfacing raw English resp.Summary.
func mobRemoteActionNotice(action string, resp peer.ManageTriggerResponse) string {
	act := strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		act = strings.ToLower(strings.TrimSpace(resp.Action))
	}
	if act == "backup" && strings.Contains(strings.ToLower(resp.Summary), "no enabled backup rules") {
		return L.BackupNoRules()
	}
	var label string
	switch act {
	case "fetch":
		label = L.MobTriggerFetch()
	case "organize":
		label = L.MobTriggerOrganize()
	case "backup":
		label = L.NavSync()
	case "av1":
		label = L.MobTriggerAV1()
	default:
		label = L.MobRemoteActions()
	}
	if resp.Accepted {
		return label + " · " + L.TaskStatusCompleted()
	}
	return label + " · " + L.TaskStatusFailed()
}

// mobSyncWarningText returns a localized explanation for a paused sync warning,
// falling back to a redacted message or the generic sync pause warning body.
func mobSyncWarningText(w mediagui.SyncWarning) string {
	switch strings.ToLower(strings.TrimSpace(w.Kind)) {
	case "library_removed":
		return L.SyncReasonLibraryRemoved()
	case "root_missing":
		return L.SyncReasonRootMissing()
	case "root_not_directory":
		return L.SyncReasonRootNotDirectory()
	case "root_no_roots":
		return L.SyncReasonRootNoRoots()
	case "root_io_error":
		return L.SyncReasonRootIOError()
	case "root_marker_mismatch":
		return L.SyncReasonRootMarkerMismatch()
	case "root_permission":
		return L.SyncReasonRootPermission()
	case "root_empty_mount":
		return L.SyncReasonRootEmptyMount()
	case "mass_delete_guard":
		return L.SyncPauseWarnBody()
	}
	if msg := strings.TrimSpace(storage.RedactLog(w.Message)); msg != "" {
		return msg
	}
	return L.SyncPauseWarnBody()
}

// mobSyncWarningCard renders the #21 paused-sync warning banner when one or
// more sync warnings are active.
func (a *App) mobSyncWarningCard(mc mobileColors, key string, showDevicesAction bool) {
	if len(a.syncWarnings) == 0 {
		return
	}
	first := a.syncWarnings[0]
	title := L.SyncStatePausedWarning()
	if len(a.syncWarnings) == 1 && first.LibraryID != "" {
		title = L.SyncPauseWarnTitle(a.mobLibraryName(first.LibraryID))
	}
	body := mobSyncWarningText(first)
	if len(a.syncWarnings) > 1 {
		body = fmt.Sprintf("%s (+%d)", body, len(a.syncWarnings)-1)
	}
	var actionLbl string
	var onAction func()
	if showDevicesAction {
		actionLbl = L.NavDevices()
		onAction = func() { a.openMobileSection(mobTabNodes) }
	}
	m3SyncWarningBanner(mc, key, title, body, actionLbl, onAction)
}

// mobActiveScanCard renders the active scan progress banner inside the mobile
// library tab using Material 3 tokens and localized copy.
func (a *App) mobActiveScanCard(mc mobileColors, key string, sp scanProgress) {
	title := L.ScanFindingFiles()
	if sp.LibraryID != "" {
		title = L.ScanRunningTitle(a.mobLibraryName(sp.LibraryID))
	} else if len(a.libraries) == 1 && strings.TrimSpace(a.libraries[0].Name) != "" {
		title = L.ScanRunningTitle(a.libraries[0].Name)
	}
	sub := strings.TrimSpace(storage.RedactLog(sp.Detail))
	if sub == "" && sp.ProgressPct > 0 {
		sub = L.ScanReadingInfo()
	}
	m3ScanBar(mc, key, title, sub, sp.ProgressPct)
}

// editionInDetail reports whether edID is non-empty and belongs to det.
func editionInDetail(det *core.WorkDetail, edID identity.EditionID) bool {
	if det == nil || edID == "" {
		return false
	}
	for _, ed := range det.Editions {
		if ed.Edition.EditionID == edID {
			return true
		}
	}
	return false
}

// editionHasAvailableFile reports whether edID currently has at least one
// available local/remote MediaFile in det or an online playback candidate in sources.
func editionHasAvailableFile(det *core.WorkDetail, sources []resolver.Candidate, edID identity.EditionID) bool {
	if edID == "" {
		return false
	}
	if det != nil {
		for _, f := range det.Files {
			if f.EditionID == edID && f.Available {
				return true
			}
		}
	}
	for _, c := range sources {
		if c.EditionID == edID && (c.IsLocal || c.Online) {
			return true
		}
	}
	return false
}

// pickDefaultMobileEdition selects the initial edition for a Work Detail view,
// preferring the first edition with an available local file, then the first
// edition with an available remote file or online candidate, and falling back
// to det.Editions[0] when no edition has an available file yet.
func pickDefaultMobileEdition(det *core.WorkDetail, sources []resolver.Candidate, localNodeID identity.NodeID) identity.EditionID {
	if det == nil || len(det.Editions) == 0 {
		return ""
	}
	localAvail := map[identity.EditionID]bool{}
	remoteAvail := map[identity.EditionID]bool{}
	for _, f := range det.Files {
		if !f.Available {
			continue
		}
		if localNodeID == "" || f.NodeID == "" || f.NodeID == localNodeID {
			localAvail[f.EditionID] = true
		} else {
			remoteAvail[f.EditionID] = true
		}
	}
	for _, c := range sources {
		if c.IsLocal {
			localAvail[c.EditionID] = true
		} else if c.Online {
			remoteAvail[c.EditionID] = true
		}
	}
	for _, ed := range det.Editions {
		if localAvail[ed.Edition.EditionID] {
			return ed.Edition.EditionID
		}
	}
	for _, ed := range det.Editions {
		if remoteAvail[ed.Edition.EditionID] {
			return ed.Edition.EditionID
		}
	}
	return det.Editions[0].Edition.EditionID
}

// mobCoverLoaded reports whether a non-nil decoded bitmap is already cached for
// mediaID/assetName, so nil-to-bitmap swaps trigger reactive rebuilds even when
// len(a.coverBitmaps) stays unchanged.
func (a *App) mobCoverLoaded(mediaID identity.MediaID, assetName string) bool {
	key := assetName
	if key == "" {
		if mediaID == "" {
			return false
		}
		key = "remote:" + string(mediaID)
	}
	return a.coverBitmaps[key] != nil
}

// mobCoversLoadedCount returns the number of non-nil decoded cover bitmaps.
func (a *App) mobCoversLoadedCount() int {
	n := 0
	for _, bmp := range a.coverBitmaps {
		if bmp != nil {
			n++
		}
	}
	return n
}

func mobHashStr(h hash.Hash64, v string) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(len(v)))
	_, _ = h.Write(buf[:])
	_, _ = h.Write([]byte(v))
}

func mobHashInt(h hash.Hash64, v int64) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(v))
	_, _ = h.Write(buf[:])
}

func mobHashBool(h hash.Hash64, v bool) {
	if v {
		_, _ = h.Write([]byte{1})
	} else {
		_, _ = h.Write([]byte{0})
	}
}

func (a *App) mobHashWorkLabel(h hash.Hash64, mid identity.MediaID) {
	lbl, ok := a.workLabels[mid]
	mobHashBool(h, ok)
	if ok {
		mobHashStr(h, lbl.Code)
		mobHashStr(h, lbl.Title)
		mobHashStr(h, lbl.CoverAsset)
	}
	mobHashBool(h, a.mobCoverLoaded(mid, lbl.CoverAsset))
}

func (a *App) mobPairedSig() uint64 {
	h := fnv.New64a()
	for _, p := range a.peerOverview.Paired {
		mobHashStr(h, string(p.NodeID))
		mobHashStr(h, p.MyGoNodeID)
		mobHashStr(h, p.DisplayName)
		mobHashStr(h, p.Address)
		for _, a := range p.Addresses {
			mobHashStr(h, a)
		}
		for _, m := range p.ManualAddresses {
			mobHashStr(h, m)
		}
		for _, ep := range p.RemoteEndpoints {
			mobHashStr(h, ep.Addr)
			mobHashStr(h, ep.Kind)
			mobHashStr(h, ep.Source)
			mobHashBool(h, ep.Reachable)
			mobHashInt(h, int64(ep.RTTMs))
		}
		mobHashStr(h, p.DeviceKind)
		mobHashStr(h, p.Platform)
		mobHashBool(h, p.Online)
		mobHashInt(h, int64(p.SyncedWorks))
		mobHashInt(h, int64(p.LastRTTMs))
		mobHashBool(h, p.CanSyncUserdata)
	}
	return h.Sum64()
}

func (a *App) mobDiscoveredSig() uint64 {
	h := fnv.New64a()
	for _, d := range a.peerOverview.Discovered {
		mobHashStr(h, string(d.NodeID))
		mobHashStr(h, d.MyGoNodeID)
		mobHashStr(h, d.DisplayName)
		mobHashStr(h, d.PeerAddr)
		mobHashStr(h, d.Platform)
		mobHashStr(h, d.Source)
		mobHashStr(h, d.NetworkName)
	}
	return h.Sum64()
}

func (a *App) mobLibrariesSig() uint64 {
	h := fnv.New64a()
	for _, lib := range a.libraries {
		mobHashStr(h, string(lib.LibraryID))
		mobHashStr(h, lib.Name)
	}
	return h.Sum64()
}

func (a *App) mobSyncWarningsSig() uint64 {
	h := fnv.New64a()
	for _, w := range a.syncWarnings {
		mobHashStr(h, w.ID)
		mobHashStr(h, w.LibraryID)
		mobHashStr(h, w.PeerID)
		mobHashStr(h, w.Kind)
		mobHashStr(h, w.Message)
	}
	return h.Sum64()
}

func (a *App) mobCatalogItemsSig() uint64 {
	h := fnv.New64a()
	for _, it := range a.catalogPage.Items {
		mobHashStr(h, string(it.MediaID))
		mobHashStr(h, it.Code)
		mobHashStr(h, it.Title)
		mobHashStr(h, it.StudioName)
		mobHashStr(h, it.ReleaseDate)
		mobHashStr(h, it.VideoCodec)
		mobHashStr(h, it.CoverAsset)
		mobHashBool(h, it.LocalAvailable)
		mobHashInt(h, int64(it.OnlinePeerCount))
		mobHashInt(h, int64(it.EditionCount))
		mobHashBool(h, it.HasAV1)
		mobHashBool(h, it.Favored)
		mobHashInt(h, int64(it.Rating))
		mobHashBool(h, a.mobCoverLoaded(it.MediaID, it.CoverAsset))
	}
	return h.Sum64()
}

func (a *App) mobFavoritesSig() uint64 {
	h := fnv.New64a()
	for _, f := range a.favorites {
		mobHashStr(h, string(f.MediaID))
		mobHashInt(h, int64(f.Rating))
		a.mobHashWorkLabel(h, f.MediaID)
	}
	return h.Sum64()
}

func (a *App) mobHistorySig() uint64 {
	h := fnv.New64a()
	for _, entry := range a.history {
		mobHashStr(h, entry.EventID)
		mobHashStr(h, string(entry.MediaID))
		mobHashStr(h, string(entry.EditionID))
		mobHashInt(h, entry.PositionMs)
		mobHashInt(h, entry.PlayedAt.Unix())
		a.mobHashWorkLabel(h, entry.MediaID)
	}
	return h.Sum64()
}

func (a *App) mobListsSig(selected string, members []identity.MediaID) uint64 {
	h := fnv.New64a()
	for _, lst := range a.customLists {
		mobHashStr(h, lst.ListID)
		mobHashStr(h, lst.Name)
	}
	mobHashStr(h, selected)
	for _, mid := range members {
		mobHashStr(h, string(mid))
		a.mobHashWorkLabel(h, mid)
	}
	return h.Sum64()
}

func (a *App) mobWorkListsSig(workLists map[string]bool) uint64 {
	h := fnv.New64a()
	for _, lst := range a.customLists {
		mobHashStr(h, lst.ListID)
		mobHashStr(h, lst.Name)
		mobHashBool(h, workLists[lst.ListID])
	}
	return h.Sum64()
}

func mobHashEditions(eds []core.EditionDetail) uint64 {
	h := fnv.New64a()
	for _, ed := range eds {
		mobHashStr(h, string(ed.Edition.EditionID))
		mobHashStr(h, ed.Edition.Label)
		mobHashInt(h, ed.Edition.DurationMs)
		mobHashInt(h, ed.Progress.PositionMs)
		mobHashBool(h, ed.Progress.Completed)
	}
	return h.Sum64()
}

func mobHashFiles(files []identity.MediaFile) uint64 {
	h := fnv.New64a()
	for _, f := range files {
		mobHashStr(h, string(f.FileID))
		mobHashStr(h, string(f.EditionID))
		mobHashStr(h, string(f.NodeID))
		mobHashStr(h, string(f.LibraryID))
		mobHashBool(h, f.Available)
		mobHashStr(h, f.VideoCodec)
		mobHashInt(h, int64(f.PartNumber))
	}
	return h.Sum64()
}

func mobHashRelations(rel storage.WorkRelations) uint64 {
	h := fnv.New64a()
	mobHashStr(h, rel.StudioName)
	mobHashStr(h, rel.SeriesName)
	for _, pf := range rel.Performers {
		mobHashStr(h, pf.ID)
		mobHashStr(h, pf.Name)
	}
	for _, tg := range rel.Tags {
		mobHashStr(h, tg.ID)
		mobHashStr(h, tg.Name)
	}
	return h.Sum64()
}

func mobHashSources(sources []resolver.Candidate) uint64 {
	h := fnv.New64a()
	for _, c := range sources {
		mobHashStr(h, string(c.NodeID))
		mobHashStr(h, c.NodeName)
		mobHashStr(h, string(c.EditionID))
		mobHashStr(h, string(c.FileID))
		mobHashStr(h, c.Mode)
		mobHashBool(h, c.IsLocal)
		mobHashBool(h, c.Online)
		mobHashStr(h, c.VideoCodec)
		mobHashInt(h, int64(c.RTTMs))
	}
	return h.Sum64()
}
