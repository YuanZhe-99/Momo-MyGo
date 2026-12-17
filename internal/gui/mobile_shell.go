package gui

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

const (
	mobTabLibrary = iota
	mobTabFavorites
	mobTabNodes
	mobTabSettings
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
	host       androidhost.Host
	info       androidhost.DeviceInfo
	palette    androidhost.MaterialPalette
	decoders   []androidhost.DecoderCap
	posture    androidhost.Posture
	postureSub io.Closer

	tab         int
	favSubTab   int
	selectedLst string
	listMembers map[string][]identity.MediaID
	nodeFilter  string // "" = all, "av1", or NodeID
	detailOpen  bool
	pairOpen    bool
	pairBusy    bool
	playing     bool
	hudHidden   bool
	landscape   bool
	streamMode  string // "direct", "720p", "480p"
	modeOpen    bool
	lockControl bool
	tracksOpen  bool
	tracks      []androidhost.TrackInfo
	notice      string

	targetPeer  identity.NodeID
	peerPerms   map[identity.NodeID]peer.PeerSelfPermissions
	permRev     uint64
	workReqSeq  uint64
	cacheBytes  int64
	cacheFiles  int
	exo         androidhost.ExoPlayerView
	exoSub      io.Closer
	seekSig     *ui.Signal[float64]
	playState   androidhost.PlaybackUpdate
	activeCand  *resolver.Candidate
	activeURL   string
	playErr     string
	lastFailErr string
	failedNodes map[identity.NodeID]bool
	lastSaveAt  time.Time
	sources     []resolver.Candidate
	workLists   map[string]bool
}

func (a *App) ensureMobile() *mobileState {
	if a.mobile != nil {
		return a.mobile
	}
	ms := &mobileState{
		tab:         mobTabLibrary,
		streamMode:  "direct",
		seekSig:     ui.NewSignal(0.0),
		peerPerms:   map[identity.NodeID]peer.PeerSelfPermissions{},
		listMembers: map[string][]identity.MediaID{},
		workLists:   map[string]bool{},
		failedNodes: map[identity.NodeID]bool{},
	}
	a.mobile = ms
	if h, err := androidhost.NewHost(); err == nil && h != nil {
		ms.host = h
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
	a.mobileRefreshPeerPerms()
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
	if a.node == nil || a.mobile == nil {
		return
	}
	a.async(func() {
		u := a.node.MobileCacheUsage()
		a.later(func() {
			if a.mobile != nil {
				a.mobile.cacheBytes = u.TotalBytes
				a.mobile.cacheFiles = u.OfflineFiles
			}
		})
	})
}

func (a *App) mobileRefreshPeerPerms() {
	if a.node == nil || a.mobile == nil {
		return
	}
	a.async(func() {
		ov, err := a.node.ListPeers(a.ctx)
		if err != nil {
			return
		}
		pairedSet := make(map[identity.NodeID]bool, len(ov.Paired))
		fetched := map[identity.NodeID]peer.PeerSelfPermissions{}
		for _, p := range ov.Paired {
			pairedSet[p.NodeID] = true
			if p.Address == "" {
				continue
			}
			if sp, perr := a.node.FetchPeerSelfPermissions(a.ctx, p.NodeID); perr == nil {
				fetched[p.NodeID] = sp
			}
		}
		a.later(func() {
			if a.mobile != nil {
				for pid := range a.mobile.peerPerms {
					if !pairedSet[pid] {
						delete(a.mobile.peerPerms, pid)
					}
				}
				for k, v := range fetched {
					a.mobile.peerPerms[k] = v
				}
				a.mobile.permRev++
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
	applyMobileThemes(c, lastPal, lastAccent)
	ui.Watch(func() uint64 {
		return a.rev.Get()
	}, func(_, _ uint64) {
		if ms.palette != lastPal || a.prefs.Accent != lastAccent {
			lastPal = ms.palette
			lastAccent = a.prefs.Accent
			applyMobileThemes(c, lastPal, lastAccent)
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
	ui.Show(func() bool {
		a.rev.Get()
		return ms.playing || ms.detailOpen || ms.pairOpen || ms.tab != mobTabLibrary
	}, func() {
		ui.Shortcut(0, ui.KeyBack, a.mobileBack)
		ui.Shortcut(0, ui.KeyEscape, a.mobileBack)
	})

	// Outer shell keys only on coarse geometry/theme/mode changes — NOT safe
	// insets, tab switches, or data refreshes — so TextInputs keep focus when
	// the keyboard animates and the floating dock animates smoothly.
	type mobShellMode struct {
		locked  bool
		playing bool
		split   bool
		dark    bool
		accent  string
		lang    string
	}
	show(a, func() mobShellMode {
		sz := c.Size().Get()
		return mobShellMode{
			locked:  a.locked,
			playing: ms.playing,
			split:   isMobileSplitLayout(sz.Width, sz.Height, ms.posture),
			dark:    c.Theme().Dark,
			accent:  a.prefs.Accent,
			lang:    a.prefs.Language,
		}
	}, func(mode mobShellMode) {
		if mode.locked {
			a.lockWall()
			return
		}
		mc := resolveMobileColorsForAccent(mode.dark, ms.palette, mode.accent)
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

func (a *App) mobileBack() {
	ms := a.ensureMobile()
	switch {
	case ms.playing:
		a.mobileSaveProgressNow()
		if ms.exo != nil {
			ms.exo.Pause()
		}
		if ms.landscape && ms.host != nil {
			ms.landscape = false
			ms.host.SetLandscape(false)
		}
		ms.playing = false
		ms.tracksOpen = false
		ms.lockControl = false
		ms.hudHidden = false
	case ms.detailOpen:
		ms.detailOpen = false
	case ms.pairOpen:
		ms.pairOpen = false
	case ms.tab != mobTabLibrary:
		ms.tab = mobTabLibrary
	}
	a.changed()
}

func (a *App) selectMobileTab(tab int) {
	ms := a.ensureMobile()
	a.touchActivity()
	ms.tab = tab
	ms.detailOpen = false
	if tab == mobTabNodes || tab == mobTabSettings {
		a.mobileRefreshCacheStats()
	}
	if tab == mobTabNodes {
		a.mobileRefreshPeerPerms()
	}
	a.changed()
}

func (a *App) mobileStartQRScan() {
	ms := a.ensureMobile()
	if ms.host == nil {
		return
	}
	ms.tab = mobTabNodes
	ms.pairOpen = true
	a.pairErr = ""
	a.changed()
	host := ms.host
	a.async(func() {
		qr, err := host.ScanQRCode(a.ctx)
		a.later(func() {
			if err != nil {
				a.pairErr = err.Error()
				return
			}
			qr = strings.TrimSpace(qr)
			if qr == "" {
				return
			}
			a.pairJoinAddr.Set(qr)
			if strings.HasPrefix(strings.ToLower(qr), "momo://") {
				a.mobileSubmitPair()
			}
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
				a.mobileTopBar(mc, rk.tab)
				ui.Column().Key("mob-tab-host").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					switch rk.tab {
					case mobTabFavorites:
						a.mobileFavoritesTab(mc, false)
					case mobTabNodes:
						a.mobileNodesTab(mc, false)
					case mobTabSettings:
						a.mobileSettingsTab(mc, false)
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
		title = L.NavNodes()
	case mobTabSettings:
		title = L.NavSettings()
	}
	ui.Row().Key("mob-top").Style(
		s.Width(s.Fill), s.Height(mobileTopBarH), s.NoShrink(true),
		s.Padding(0, 12, 0, 16), s.Gap(10), s.Align(s.Center),
		s.Background(mc.Surface),
	).Children(func() {
		brandMark(30)
		ui.Text(title).Style(
			s.FontSize(22), s.FontWeight(700), s.TextColor(mc.OnSurface),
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
					a.locked = true
					a.lockPINBuf = ""
					a.lockErr = ""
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
		{mobTabFavorites, icHeart, L.NavFavorites()},
		{mobTabNodes, icServer, L.NavNodes()},
		{mobTabSettings, icGear, L.NavSettings()},
	}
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
		if c.SafeArea().Get().Bottom > mobileKeyboardThreshold {
			return false
		}
		return !(ms.detailOpen && a.selectedWork != "")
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
						return ms.tab == dest.tab
					}
					pad := ui.AnimateTo(func() float32 {
						if onFn() {
							return 18
						}
						return 14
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
					).Role(ui.RoleTab).Label(dest.label).Checked(onFn).Tooltip(func() string {
						if !onFn() {
							return dest.label
						}
						return ""
					}).OnClick(func() { a.selectMobileTab(dest.tab) })
					mobile.Ink(item)
					item.Children(func() {
						ui.Icon(dest.icon).Style(s.Width(22), s.Height(22), s.TextColor(fgFn))
						ui.Show(onFn, func() {
							ui.Text(dest.label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSecondaryContainer), s.NoWrap(true))
						})
					})
				}
			})
		})
	})
}

func (a *App) mobileFoldableShell(mc mobileColors) {
	c := ui.Current()
	ms := a.ensureMobile()
	insets := c.SafeArea().Peek()
	railBot := insets.Bottom
	if railBot > mobileKeyboardThreshold {
		railBot = 0
	}
	ui.Row().Key("mob-fold").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mc.Surface),
	).Children(func() {
		// Left Navigation Rail extended under system bars to match Kyokai.
		ui.Column().Key("mob-rail").Style(
			s.Width(mobileRailW+insets.Left), s.Height(s.Fill), s.NoShrink(true),
			s.Margin(-insets.Top, 0, -railBot, -insets.Left),
			s.Padding(16+insets.Top, 8, 16+railBot, 8+insets.Left),
			s.Gap(10), s.Align(s.Center), s.Background(mc.SurfaceContainerLow),
		).Role(ui.RoleTabList).Children(func() {
			brandMark(38)
			ui.Box().Style(s.Height(4))
			for _, d := range mobileNavDests() {
				dest := d
				onFn := func() bool {
					a.rev.Get()
					return ms.tab == dest.tab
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
				).Role(ui.RoleTab).Label(dest.label).Checked(onFn).OnClick(func() { a.selectMobileTab(dest.tab) })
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
						ui.Icon(dest.icon).Style(s.Width(20), s.Height(20), s.TextColor(fgFn))
					})
					ui.Text(dest.label).Style(s.FontSize(11), s.FontWeight(func() s.Weight {
						if onFn() {
							return 600
						}
						return 500
					}), s.TextColor(fgFn), s.NoWrap(true))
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
		show(a, func() int { return ms.tab }, func(tab int) {
			if tab == mobTabLibrary || tab == mobTabFavorites {
				ui.Column().Key("mob-fold-left").Style(
					s.Width(mobileFoldLeftW), s.Height(s.Fill), s.NoShrink(true), s.MinHeight(0),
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
					a.region(func() any { return a.selectedWork }, func() {
						if a.selectedWork != "" {
							a.mobileDetailPane(mc, false)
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
				if tab == mobTabNodes {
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
		// Pinned search bar outside the reactive list so typing never loses focus.
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 16, 8, 16), s.NoShrink(true)).Children(func() {
			m3TextField(mc, "mob-search", a.searchInput, icSearch, L.SearchPlaceholder(), true, false, func() {
				a.libraryPageNum = 1
				a.Refresh()
			})
		})

		ui.ScrollView().Key("mob-lib-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(4, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(c, split, false) }),
			).Children(func() {
				type libKey struct {
					nodeFilter  string
					pairedCount int
					count       int
					total       int
					page        int
					first       identity.MediaID
					firstTitle  string
					last        identity.MediaID
					selected    identity.MediaID
					blur        bool
					covers      int
					favs        int
					cols        int
				}
				show(a, func() libKey {
					var f, l identity.MediaID
					var ft string
					if n := len(a.catalogPage.Items); n > 0 {
						f = a.catalogPage.Items[0].MediaID
						ft = a.catalogPage.Items[0].Title
						l = a.catalogPage.Items[n-1].MediaID
					}
					cols := 2
					if !split {
						w := c.Size().Get().Width
						if w >= 700 {
							cols = 4
						} else if w >= 560 {
							cols = 3
						}
					}
					return libKey{
						nodeFilter:  ms.nodeFilter,
						pairedCount: len(a.peerOverview.Paired),
						count:       len(a.catalogPage.Items),
						total:       a.catalogPage.Total,
						page:        a.libraryPageNum,
						first:       f,
						firstTitle:  ft,
						last:        l,
						selected:    a.selectedWork,
						blur:        a.prefs.PrivacyBlur,
						covers:      len(a.coverBitmaps),
						favs:        len(a.favorites),
						cols:        cols,
					}
				}, func(lk libKey) {
					// Wrapping/horizontal filter chips.
					ui.ScrollView().Key("mob-chips").Style(
						s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Gap(8),
					).Children(func() {
						m3FilterChip(mc, "ch-all", nil, L.MobAllNodes(), ms.nodeFilter == "", false).OnClick(func() {
							ms.nodeFilter = ""
							a.libraryNodeID = ""
							a.libraryAV1Only = false
							a.libraryPageNum = 1
							a.changed()
							a.Refresh()
						})
						for _, p := range a.peerOverview.Paired {
							peerNode := p
							m3FilterChip(mc, "ch-"+string(peerNode.NodeID), nil, peerNode.DisplayName, ms.nodeFilter == string(peerNode.NodeID), false).OnClick(func() {
								ms.nodeFilter = string(peerNode.NodeID)
								a.libraryNodeID = peerNode.NodeID
								a.libraryAV1Only = false
								a.libraryPageNum = 1
								a.changed()
								a.Refresh()
							})
						}
						m3FilterChip(mc, "ch-av1", icZap, L.MobAV1Filter(), ms.nodeFilter == "av1", false).OnClick(func() {
							ms.nodeFilter = "av1"
							a.libraryNodeID = ""
							a.libraryAV1Only = true
							a.libraryPageNum = 1
							a.changed()
							a.Refresh()
						})
					})

					items := a.catalogPage.Items
					if len(items) == 0 {
						if len(a.peerOverview.Paired) == 0 && ms.nodeFilter == "" && strings.TrimSpace(a.searchInput.Peek()) == "" {
							a.mobileWelcomeCard(mc)
						} else {
							m3EmptyState(mc, "mob-lib-empty", icFilm, "", L.LibraryEmpty())
						}
						return
					}

					cols := max(2, lk.cols)
					posterH := float32(216)
					if split {
						posterH = 186
					} else if cols >= 3 {
						posterH = 172
					}
					for i := 0; i < len(items); i += cols {
						rowStart := i
						ui.Row().Key(fmt.Sprintf("mob-r-%d-%d", cols, rowStart)).Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
							for j := 0; j < cols; j++ {
								idx := rowStart + j
								if idx < len(items) {
									a.mobPosterCard(items[idx], posterH, split, mc)
								} else {
									ui.Box().Style(s.Grow(1), s.Basis(0))
								}
							}
						})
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
									a.changed()
									a.Refresh()
								})
							}
							ui.Text(L.MobPageInfo(strconv.Itoa(cur), strconv.Itoa(totalPages))).Style(
								s.FontSize(13), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant),
							)
							if cur < totalPages {
								m3TonalBtn(mc, "mob-pg-next", icChevronR, L.MobLoadMore(), false).OnClick(func() {
									a.libraryPageNum = cur + 1
									a.changed()
									a.Refresh()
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
				ms.tab = mobTabNodes
				ms.pairOpen = true
			}))
		})
	})
}

func (a *App) mobPosterCard(it core.CatalogSummary, posterH float32, split bool, mc mobileColors) {
	online := it.LocalAvailable || it.OnlinePeerCount > 0
	code := it.Code
	if code == "" {
		code = "LOCAL"
	}
	displayTitle := it.Title
	if a.prefs.PrivacyBlur {
		displayTitle = "••••••"
	} else if strings.TrimSpace(displayTitle) == "" {
		displayTitle = code
	}
	selected := split && a.selectedWork == it.MediaID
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
	card := ui.ButtonBase().Key("mpost-"+string(it.MediaID)).Label(code).Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(cardPad, cardPad, max(cardPad, 4), cardPad),
		s.Radius(14), s.Background(cardBg), s.BorderWidth(borderW), s.BorderColor(borderCol),
		s.Overflow(s.Clip),
	).OnClick(func() { a.openMobileWork(it.MediaID) })
	mobile.Ink(card)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
			// Portrait poster surface with overlay badges.
			posterOpacity := float32(1)
			if !online {
				posterOpacity = 0.58
			}
			tone := m3PosterTone(code)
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
					a.mobPosterPlaceholder(code, it.StudioName, tone, mc)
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
						ui.Text(fmt.Sprintf("%d ED", it.EditionCount)).Style(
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
					ui.Text(code).Style(
						s.FontSize(12.5), s.FontWeight(700), s.TextColor(mc.OnSurface),
						s.FontFeatures("tnum"), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
					)
					ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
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
				ui.Text(displayTitle).Style(
					s.FontSize(13), s.Padding(2, 0, 1, 0), s.TextColor(mc.OnSurfaceVariant),
					s.SingleLine(true), s.Ellipsis("…"),
				)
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
			ui.Text(code).Style(
				s.FontSize(13), s.FontWeight(700), s.TextColor(mc.OnSurface.Alpha(0.85)),
				s.SingleLine(true), s.TextAlign(s.Center),
			)
			if studio != "" {
				ui.Text(studio).Style(
					s.FontSize(10.5), s.TextColor(mc.OnSurfaceVariant.Alpha(0.8)),
					s.SingleLine(true), s.Ellipsis("…"), s.TextAlign(s.Center),
				)
			}
		})
	})
}

func (a *App) mobMiniThumb(mid identity.MediaID, code, coverAsset string, mc mobileColors) {
	bmp := a.coverBitmapForWork(mid, coverAsset)
	tone := m3PosterTone(code)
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

func (a *App) mobileFavoritesTab(mc mobileColors, split bool) {
	c := ui.Current()
	ms := a.ensureMobile()
	ui.Column().Key("mob-fav-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 16, 10, 16), s.NoShrink(true)).Children(func() {
			a.region(func() any { return ms.favSubTab }, func() {
				m3Segmented(mc, "mob-fav-sub", ms.favSubTab, func(idx int) {
					a.touchActivity()
					ms.favSubTab = idx
					a.changed()
				}, L.NavFavorites(), L.MobHistory(), L.MobLists())
			})
		})

		ui.ScrollView().Key("mob-fav-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(4, 16, 0, 16), s.Gap(10),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(c, split, false) }),
			).Children(func() {
				type favKey struct {
					sub      int
					favs     int
					hist     int
					lists    int
					selList  string
					memCount int
					labels   int
					covers   int
					blur     bool
				}
				show(a, func() favKey {
					return favKey{
						sub: ms.favSubTab, favs: len(a.favorites), hist: len(a.history),
						lists: len(a.customLists), selList: ms.selectedLst,
						memCount: len(ms.listMembers[ms.selectedLst]),
						labels:   len(a.workLabels), covers: len(a.coverBitmaps),
						blur: a.prefs.PrivacyBlur,
					}
				}, func(_ favKey) {
					switch ms.favSubTab {
					case mobFavSubHistory:
						if len(a.history) == 0 {
							m3EmptyState(mc, "mob-hist-empty", icHistory, "", L.HistoryEmpty())
							return
						}
						for i, h := range a.history {
							mid := h.MediaID
							lbl := a.workLabels[mid]
							title := a.lookupTitle(mid)
							sub := fmtDurationMs(h.PositionMs)
							if lbl.Code != "" {
								sub = lbl.Code + " · " + sub
							}
							a.mobWorkListRow(fmt.Sprintf("mhist-%d", i), mid, lbl.Code, title, sub, lbl.CoverAsset, mc)
						}
					case mobFavSubLists:
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								m3TextField(mc, "mob-new-list", a.newListName, icList, L.MobNewList(), false, false, nil)
							})
							m3TonalBtn(mc, "mob-create-list", icPlus, L.MobCreateList(), false).Style(s.Height(46)).OnClick(func() {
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
						if len(a.customLists) == 0 {
							m3EmptyState(mc, "mob-lists-empty", icList, "", L.MobLists())
							return
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							for _, lst := range a.customLists {
								cl := lst
								m3FilterChip(mc, "mlst-"+cl.ListID, nil, cl.Name, ms.selectedLst == cl.ListID, false).OnClick(func() {
									ms.selectedLst = cl.ListID
									a.changed()
									if a.node != nil {
										a.async(func() {
											ids, _ := a.node.Store().ListCustomListMediaIDs(a.ctx, cl.ListID)
											labels := a.node.ResolveWorkLabels(a.ctx, ids)
											a.later(func() {
												ms.listMembers[cl.ListID] = ids
												for k, v := range labels {
													a.workLabels[k] = v
												}
											})
										})
									}
								})
							}
						})
						if ms.selectedLst != "" {
							for _, mid := range ms.listMembers[ms.selectedLst] {
								lbl := a.workLabels[mid]
								a.mobWorkListRow("mlitm-"+string(mid), mid, lbl.Code, a.lookupTitle(mid), lbl.Code, lbl.CoverAsset, mc)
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
							a.mobWorkListRow("mfav-"+string(fav.MediaID), fav.MediaID, lbl.Code, a.lookupTitle(fav.MediaID), sub, lbl.CoverAsset, mc)
						}
					}
				})
			})
		})
	})
}

func (a *App) mobWorkListRow(key string, mid identity.MediaID, code, title, sub, coverAsset string, mc mobileColors) {
	row := ui.ButtonBase().Key(key).Label(title).Style(
		s.Width(s.Fill), s.Padding(10, 12), s.Background(mc.SurfaceContainerLow),
		s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.32)),
		s.Overflow(s.Clip), m3Morph(18),
	).OnClick(func() { a.openMobileWork(mid) })
	mobile.Ink(row)
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			a.mobMiniThumb(mid, code, coverAsset, mc)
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
	c := ui.Current()
	ms := a.ensureMobile()
	ui.ScrollView().Key("mob-nodes-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.Padding(8, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(c, split, false) }),
			).Children(func() {
				// 1. Connected PC nodes card.
				type peerListKey struct {
					paired int
					online int
					first  string
					works  int
					disc   int
					perm   uint64
					udMask uint64
				}
				show(a, func() peerListKey {
					on, works := 0, 0
					var udMask uint64
					first := ""
					for i, p := range a.peerOverview.Paired {
						if i == 0 {
							first = p.DisplayName
						}
						if p.Online {
							on++
						}
						if p.CanSyncUserdata && i < 64 {
							udMask |= 1 << uint(i)
						}
						works += p.SyncedWorks
					}
					return peerListKey{
						paired: len(a.peerOverview.Paired), online: on, first: first,
						works: works, disc: len(a.peerOverview.Discovered), perm: ms.permRev,
						udMask: udMask,
					}
				}, func(pk peerListKey) {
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
							m3TonalBtn(mc, "mob-sync-all", icRefresh, L.NodesSyncNow(), false).Style(s.Height(36), s.Padding(0, 12)).OnClick(func() {
								a.async(func() {
									if a.node != nil {
										_, _ = a.node.SyncAllPeers(a.ctx)
										_, _ = a.node.SyncUserdataAllPeers(a.ctx)
										_, _ = a.node.PushUserdataAllPeers(a.ctx)
									}
									a.later(func() {
										a.clearMissingCovers()
										a.mobileRefreshPeerPerms()
										a.Refresh()
									})
								})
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
								tileBg, tileFg := mc.SurfaceContainerHigh, mc.OnSurfaceVariant
								rowOpacity := float32(0.72)
								if peerNode.Online {
									tileBg, tileFg = mc.Success.Alpha(0.16), mc.Success
									rowOpacity = 1
								}
								meta := peerNode.Platform + " · " + L.ExploreWorksCount(peerNode.SyncedWorks)
								if peerNode.LastRTTMs > 0 {
									meta += fmt.Sprintf(" · %d ms", peerNode.LastRTTMs)
								}
								ui.Column().Key("mp-"+string(peerNode.NodeID)).Style(
									s.Width(s.Fill), s.Padding(12), s.Gap(8),
									s.Radius(16), s.Background(mc.SurfaceContainer), s.Opacity(rowOpacity),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
										ui.Box().Style(
											s.Width(40), s.Height(40), s.Radius(12), s.NoShrink(true),
											s.Background(tileBg), s.Align(s.Center), s.Justify(s.Center),
										).Children(func() {
											ui.Icon(icMonitor).Style(s.Width(20), s.Height(20), s.TextColor(tileFg))
										})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(peerNode.DisplayName).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true))
											ui.Text(meta).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
										})
										m3OutlinedBtn(mc, "mp-rev-"+string(peerNode.NodeID), nil, L.NodesRevoke(), mc.Error).Style(s.Height(32), s.Padding(0, 12)).OnClick(func() {
											a.async(func() {
												if a.node != nil {
													_ = a.node.RevokePeer(a.ctx, peerNode.NodeID)
												}
												a.later(func() {
													delete(ms.peerPerms, peerNode.NodeID)
													a.coverBitmaps = map[string]*ui.Bitmap{}
													a.mobileRefreshCacheStats()
													a.Refresh()
												})
											})
										})
									})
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
												badges = appendUniqueStr(badges, L.NodesPermBackup())
											}
											if lp.CanAV1 {
												badges = appendUniqueStr(badges, L.NodesPermAV1())
											}
										}
										if sp.CanSyncUserdata {
											badges = appendUniqueStr(badges, L.NodesPermUserdata())
										}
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
									// Explicit local opt-in for symmetric P0-1 user-data sync with this PC.
									ui.Row().Style(
										s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(4),
									).Children(func() {
										ui.Text(L.NodesPermUserdata()).Style(
											s.FontSize(12.5), s.FontWeight(500), s.TextColor(mc.OnSurface),
											s.Grow(1), s.MinWidth(0),
										)
										m3Switch("mp-ud-"+string(peerNode.NodeID), peerNode.CanSyncUserdata, L.NodesPermUserdata(), func(next bool) {
											if a.node == nil {
												return
											}
											pid := peerNode.NodeID
											a.async(func() {
												if err := a.node.SetPeerUserdataPermission(a.ctx, pid, next); err == nil && next {
													_, _ = a.node.SyncUserdataAllPeers(a.ctx)
													_, _ = a.node.PushUserdataAllPeers(a.ctx)
												}
												a.later(func() {
													ms.permRev++
													a.Refresh()
												})
											})
										})
									})
								})
							}
						}
					})
				})

				// 2. Primary Pair toggle + separate reactive form so typing stays mounted.
				m3FilledBtn(mc, "mob-pair-toggle", icQrCode, L.MobScanQRPair(), false).Style(s.Width(s.Fill), s.Height(52)).OnClick(a.act(func() {
					ms.pairOpen = !ms.pairOpen
					a.pairErr = ""
				}))

				ui.Show(func() bool {
					a.rev.Get()
					return ms.pairOpen
				}, func() {
					m3Card(mc, "mob-pair-form").Children(func() {
						if ms.host != nil {
							m3TonalBtn(mc, "mp-scan-qr", icQrCode, L.MobScanQRBtn(), false).Style(s.Width(s.Fill), s.Height(46)).OnClick(a.mobileStartQRScan)
						}
						m3TextField(mc, "mp-addr", a.pairJoinAddr, icLink, L.PairJoinAddr(), false, false, func() {
							if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.pairJoinAddr.Peek())), "momo://") && !ms.pairBusy {
								a.mobileSubmitPair()
							}
						})
						m3TextField(mc, "mp-code", a.pairJoinCode, icKey, L.PairJoinCode(), false, false, func() {
							if !ms.pairBusy {
								a.mobileSubmitPair()
							}
						})
						a.region(func() any { return [2]any{ms.pairBusy, a.pairErr} }, func() {
							if a.pairErr != "" {
								ui.Row().Style(
									s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
									s.Background(mc.ErrorContainer),
								).Children(func() {
									ui.Text(a.pairErr).Style(s.FontSize(12.5), s.TextColor(mc.OnErrorContainer))
								})
							}
							joinLbl := L.PairJoinBtn()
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

				// 3. Discovered LAN nodes.
				a.region(func() any { return len(a.peerOverview.Discovered) }, func() {
					if len(a.peerOverview.Discovered) == 0 {
						return
					}
					m3Card(mc, "mob-lan").Children(func() {
						ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
						for _, d := range a.peerOverview.Discovered {
							disc := d
							ui.Row().Key("md-"+string(disc.NodeID)).Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Align(s.Center), s.Gap(10),
								s.Radius(14), s.Background(mc.SurfaceContainer),
							).Children(func() {
								ui.Icon(icMonitor).Style(s.Width(18), s.Height(18), s.TextColor(mc.Primary))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									ui.Text(disc.DisplayName).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true))
									ui.Text(disc.PeerAddr).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
								})
								m3TonalBtn(mc, "md-use-"+string(disc.NodeID), nil, L.PairJoinBtn(), false).Style(s.Height(34), s.Padding(0, 12)).OnClick(a.act(func() {
									a.pairJoinAddr.Set(disc.PeerAddr)
									ms.pairOpen = true
								}))
							})
						}
					})
				})

				// 4. Privacy & offline cache quick card (matching design/Mobile.html Phone 4).
				a.region(func() any { return [3]any{a.prefs.Lock.Enabled, ms.cacheBytes, ms.cacheFiles} }, func() {
					m3Card(mc, "mob-nodes-priv").Children(func() {
						ui.Text(L.MobCacheTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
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
							m3Switch("mob-nd-lock", a.prefs.Lock.Enabled, L.MobBiometricLock(), func(_ bool) {
								ms.tab = mobTabSettings
								a.changed()
							})
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
						cacheStr := fmt.Sprintf("%s · %d", fmtBytes(ms.cacheBytes), ms.cacheFiles)
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(4, 0)).Children(func() {
							ui.Box().Style(
								s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
								s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Icon(icHardDrive).Style(s.Width(18), s.Height(18), s.TextColor(mc.OnSurfaceVariant))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(L.MobCacheStats()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Text(cacheStr).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
							})
							m3TonalBtn(mc, "mob-nd-clear", icTrash, L.MobTapToClear(), false).Style(s.Height(34), s.Padding(0, 12)).OnClick(func() {
								a.mobileClearCache()
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) mobileClearCache() {
	ms := a.ensureMobile()
	if a.node == nil {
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

func (a *App) mobileSettingsTab(mc mobileColors, split bool) {
	c := ui.Current()
	ms := a.ensureMobile()
	ui.ScrollView().Key("mob-set-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.Padding(8, 16, 0, 16), s.Gap(14),
				s.PaddingBottom(func() float32 { return mobileNavBottomPad(c, split, false) }),
			).Children(func() {
				// Appearance card (mobile-only: no desktop sidebar/detached-window/autostart).
				m3SectionLabel(mc, L.SettingsGeneral())
				a.region(func() any { return [3]string{a.prefs.Language, a.prefs.Theme, a.prefs.Accent} }, func() {
					m3Card(mc, "mob-set-appear").Children(func() {
						ui.Text(L.SettingsLanguage()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							for _, o := range []struct{ key, lbl, val string }{
								{"mlang-sys", L.SettingsLangSystem(), ""},
								{"mlang-en", "English", "en"},
								{"mlang-zh", "简体中文", "zh-Hans"},
								{"mlang-tw", "繁體中文", "zh-Hant"},
								{"mlang-ja", "日本語", "ja"},
							} {
								opt := o
								m3FilterChip(mc, opt.key, nil, opt.lbl, a.prefs.Language == opt.val, false).OnClick(func() {
									a.setLanguage(opt.val)
								})
							}
						})

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
						ui.Text(L.SettingsTheme()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
						themeIdx := 0
						if a.prefs.Theme == "light" {
							themeIdx = 1
						} else if a.prefs.Theme == "dark" {
							themeIdx = 2
						}
						m3Segmented(mc, "mth-seg", themeIdx, func(idx int) {
							vals := []string{"system", "light", "dark"}
							a.setTheme(vals[idx])
						}, L.SettingsThemeSystem(), L.SettingsThemeLight(), L.SettingsThemeDark())

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
						ui.Text(L.SettingsAccent()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
						accIdx := 0
						if a.prefs.Accent == accentPeach {
							accIdx = 1
						}
						m3Segmented(mc, "macc-seg", accIdx, func(idx int) {
							if idx == 1 {
								a.setAccent(accentPeach)
							} else {
								a.setAccent(accentSystem)
							}
						}, L.SettingsAccentSystem(), L.SettingsAccentPeach())
					})
				})

				// Privacy & App Lock card.
				m3SectionLabel(mc, L.SettingsPrivacy())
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
									a.locked = true
									a.lockPINBuf = ""
									a.lockErr = ""
								}))
							}
							m3Switch("mst-lock-sw", a.prefs.Lock.Enabled, L.SettingsAppLock(), func(_ bool) {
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

						a.mobSwitchRow(mc, "mst-blur", icEye, L.SettingsPrivacyBlur(), a.prefs.PrivacyBlur, func(_ bool) {
							a.togglePrivacy()
						})
						a.mobSwitchRow(mc, "mst-hide-hist", icHistory, L.SettingsHideHistory(), a.prefs.Lock.HideHistoryHome, func(v bool) {
							pr := a.prefs
							pr.Lock.HideHistoryHome = v
							a.savePrefs(pr)
						})
						a.mobSwitchRow(mc, "mst-blur-start", icEyeOff, L.LockBlurOnStart(), a.prefs.Lock.BlurOnStart, func(v bool) {
							pr := a.prefs
							pr.Lock.BlurOnStart = v
							a.savePrefs(pr)
						})

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
						ui.Text(L.LockIdleMinutes()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
						idleIdx := 0
						switch a.prefs.Lock.IdleMinutes {
						case 5:
							idleIdx = 1
						case 15:
							idleIdx = 2
						case 30:
							idleIdx = 3
						}
						m3Segmented(mc, "midle-seg", idleIdx, func(idx int) {
							mins := []int{0, 5, 15, 30}
							pr := a.prefs
							pr.Lock.IdleMinutes = mins[idx]
							a.savePrefs(pr)
						}, L.LockIdleOff(), "5m", "15m", "30m")

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(4)).Children(func() {
							ui.Icon(icShield).Style(s.Width(15), s.Height(15), s.TextColor(mc.Success))
							ui.Text(L.SettingsZeroTelemetry()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant), s.Grow(1))
						})
					})
				})

				// Offline cache card.
				m3SectionLabel(mc, L.MobCacheTitle())
				a.region(func() any { return [2]any{ms.cacheBytes, ms.cacheFiles} }, func() {
					m3Card(mc, "mob-cache-card").Children(func() {
						cacheStr := fmt.Sprintf("%s · %d", fmtBytes(ms.cacheBytes), ms.cacheFiles)
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Icon(icHardDrive).Style(s.Width(20), s.Height(20), s.TextColor(mc.OnSurfaceVariant))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(L.MobCacheStats()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Text(cacheStr).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
							})
							m3TonalBtn(mc, "mob-clear-cache", icTrash, L.MobTapToClear(), false).Style(s.Height(36), s.Padding(0, 12)).OnClick(func() {
								a.mobileClearCache()
							})
						})
					})
				})

				// Diagnostics disclosure card.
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
											a.diagNotice = err.Error()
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
			})
		})
	})
}

func (a *App) mobSwitchRow(mc mobileColors, key string, icon *ui.SVG, label string, on bool, onChange func(bool)) {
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
		workID     identity.MediaID
		edID       identity.EditionID
		hasDetail  bool
		title      string
		fav        bool
		rating     int
		eds        int
		srcCount   int
		firstMode  string
		firstFile  identity.FileID
		targetPeer identity.NodeID
		permRev    uint64
		listRev    int
		customLen  int
		decCount   int
		covers     int
		blur       bool
		notice     string
	}
	show(a, func() detKey {
		var title, firstMode string
		var fav bool
		var rating, eds int
		if a.workDetail != nil {
			title = a.workDetail.Work.Title
			fav = a.workDetail.Favorite.Favored
			rating = a.workDetail.Favorite.Rating
			eds = len(a.workDetail.Editions)
		}
		var firstFile identity.FileID
		if len(ms.sources) > 0 {
			firstMode = ms.sources[0].Mode
			firstFile = ms.sources[0].FileID
		}
		return detKey{
			workID: a.selectedWork, edID: a.selectedEd, hasDetail: a.workDetail != nil,
			title: title, fav: fav, rating: rating, eds: eds,
			srcCount: len(ms.sources), firstMode: firstMode, firstFile: firstFile,
			targetPeer: ms.targetPeer, permRev: ms.permRev,
			listRev: len(ms.workLists), customLen: len(a.customLists),
			decCount: len(ms.decoders), covers: len(a.coverBitmaps),
			blur: a.prefs.PrivacyBlur, notice: ms.notice,
		}
	}, func(_ detKey) {
		det := a.workDetail
		ui.Column().Key("mob-detail-root").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			if showBack {
				ui.Row().Key("mob-det-top").Style(
					s.Width(s.Fill), s.Height(mobileTopBarH), s.NoShrink(true),
					s.Padding(0, 12), s.Align(s.Center), s.Gap(8),
					s.Background(mc.Surface),
				).Children(func() {
					m3IconBtn("mob-det-back", icArrowLeft, L.ActionBack(), mc.OnSurface, mc.SurfaceContainer).OnClick(a.mobileBack)
					code := ""
					if det != nil {
						code = det.Work.Code
					}
					ui.Text(code).Style(
						s.FontSize(19), s.FontWeight(700), s.FontFeatures("tnum"),
						s.TextColor(mc.OnSurface), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
					)
					if det != nil {
						a.mobFavIconBtn(det, mc)
					}
				})
			}

			ui.ScrollView().Key("mob-detail-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(8, 16, 32, 16), s.Gap(14)).Children(func() {
					if det == nil {
						m3EmptyState(mc, "mob-det-loading", icFilm, "", L.MobSelectWork())
						return
					}

					// Active edition & resume state.
					activeEdID := a.selectedEd
					var activeResumeMs int64
					if len(det.Editions) > 0 {
						if activeEdID == "" {
							activeEdID = det.Editions[0].Edition.EditionID
						}
						for _, ed := range det.Editions {
							if ed.Edition.EditionID == activeEdID && !ed.Progress.Completed && ed.Progress.PositionMs > 0 {
								activeResumeMs = ed.Progress.PositionMs
							}
						}
					}

					// Hero row matching design/Mobile.html Phone 2.
					title := det.Work.Title
					if a.prefs.PrivacyBlur {
						title = "••••••"
					} else if strings.TrimSpace(title) == "" {
						title = det.Work.Code
					}
					bmp := a.coverBitmapForWork(det.Work.MediaID, det.Work.CoverAsset)
					tone := m3PosterTone(det.Work.Code)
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
									a.mobPosterPlaceholder(det.Work.Code, det.Relations.StudioName, tone, mc)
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
												_, _ = a.node.Store().SetFavorite(a.ctx, mid, fav, st, note)
												_, _ = a.node.PushUserdataAllPeers(a.ctx)
												a.later(func() { a.Refresh() })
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
					m3FilledBtn(mc, "mob-play-btn", icPlayFilled, playLbl, !playEnabled).Style(s.Width(s.Fill), s.Height(52)).OnClick(func() {
						if len(edSources) > 0 {
							a.startMobilePlayback(edSources[0])
						} else {
							ms.notice = L.PlayerNoMedia()
							a.changed()
						}
					})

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
							row := ui.ButtonBase().Key(fmt.Sprintf("msrc-%d", i)).Label(c.NodeName+" "+modeLbl).Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Background(mc.SurfaceContainer),
								s.Overflow(s.Clip), m3Morph(14),
							).OnClick(func() { a.startMobilePlayback(c) })
							mobile.Ink(row)
							row.Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
									dotCol := mc.Success
									if !c.IsLocal && i > 0 {
										dotCol = mc.Primary
									}
									ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(c.NodeName+" · "+modeLbl).Style(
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
										ui.Text(pf.Name).Key(fmt.Sprintf("mpf-%d", i)).Style(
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
										ui.Text(tg.Name).Key(fmt.Sprintf("mtg-%d", i)).Style(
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
											_ = a.node.Store().SetCustomListItem(a.ctx, cl.ListID, mid, next)
											_, _ = a.node.PushUserdataAllPeers(a.ctx)
											a.later(func() {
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

					// Remote PC actions card: 2-column M3 icon action tile grid.
					m3Card(mc, "mob-remote-act").Children(func() {
						ui.Text(L.MobRemoteActions()).Style(s.FontSize(14.5), s.FontWeight(700), s.TextColor(mc.OnSurface))
						targetPeer, targetLib := a.resolveMobileActionTarget(det)
						if len(a.peerOverview.Paired) > 1 {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								for _, pr := range a.peerOverview.Paired {
									pp := pr
									m3FilterChip(mc, "mtp-"+string(pp.NodeID), nil, pp.DisplayName, targetPeer == pp.NodeID, false).OnClick(a.act(func() {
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
												ms.notice = err.Error()
											} else {
												ms.notice = L.MobSaveOffline()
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
							{key: "mact-bak", lbl: L.MobTriggerBackup(), action: "backup", icon: icArchive},
							{key: "mact-av1", lbl: L.MobTriggerAV1(), action: "av1", icon: icZap},
						}
						renderTile := func(spec actSpec) {
							disabled := false
							if spec.action != "" {
								known, allowed := ms.canRunRemoteAction(targetPeer, targetLib, spec.action)
								disabled = known && !allowed
							}
							m3ActionTile(mc, spec.key, spec.icon, spec.lbl, spec.tonal, disabled).OnClick(func() {
								if spec.fn != nil {
									spec.fn()
									return
								}
								if disabled {
									ms.notice = L.MobNoPermission()
									a.changed()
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
			_, _ = a.node.Store().SetFavorite(a.ctx, mid, nextFav, det.Favorite.Rating, det.Favorite.Note)
			_, _ = a.node.PushUserdataAllPeers(a.ctx)
			a.later(func() { a.Refresh() })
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
				ms.notice = err.Error()
			} else {
				ms.notice = resp.Summary
			}
		})
	})
}

func (a *App) mobileSubmitPair() {
	if a.node == nil {
		return
	}
	ms := a.ensureMobile()
	addr := strings.TrimSpace(a.pairJoinAddr.Peek())
	code := strings.TrimSpace(a.pairJoinCode.Peek())
	ms.pairBusy = true
	a.pairErr = ""
	a.changed()
	a.async(func() {
		rec, err := a.node.PairWithPeer(a.ctx, addr, code, "")
		if err == nil {
			_, _ = a.node.SyncPeer(a.ctx, rec.NodeID)
			_, _ = a.node.SyncUserdataAllPeers(a.ctx)
		}
		a.later(func() {
			ms.pairBusy = false
			if err != nil {
				a.pairErr = err.Error()
				return
			}
			a.pairErr = ""
			a.pairJoinAddr.Set("")
			a.pairJoinCode.Set("")
			ms.pairOpen = false
			ms.targetPeer = rec.NodeID
			a.mobileRefreshPeerPerms()
			a.Refresh()
		})
	})
}

func (a *App) openMobileWork(mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.selectedWork != mid {
		a.selectedEd = ""
		a.workDetail = nil
		ms.sources = nil
		ms.workLists = map[string]bool{}
		ms.targetPeer = ""
		ms.notice = ""
	}
	a.selectedWork = mid
	ms.detailOpen = true
	ms.workReqSeq++
	reqSeq := ms.workReqSeq
	a.mobileLoadSources(mid)
	if a.node != nil {
		a.async(func() {
			lists, _ := a.node.Store().ListCustomLists(a.ctx)
			mem := map[string]bool{}
			for _, cl := range lists {
				if ids, err := a.node.Store().ListCustomListMediaIDs(a.ctx, cl.ListID); err == nil {
					for _, id := range ids {
						if id == mid {
							mem[cl.ListID] = true
							break
						}
					}
				}
			}
			a.later(func() {
				if ms.workReqSeq == reqSeq {
					ms.workLists = mem
				}
			})
		})
	}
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
