package gui

import (
	"fmt"
	"io"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

const (
	mobTabLibrary = iota
	mobTabFavorites
	mobTabNodes
	mobTabSettings
)

// mobileState holds Android-specific runtime state, Material You palette,
// MediaCodec decoder capabilities, Jetpack Window hinge posture, and mobile
// navigation stack state.
type mobileState struct {
	host       androidhost.Host
	info       androidhost.DeviceInfo
	palette    androidhost.MaterialPalette
	decoders   []androidhost.DecoderCap
	posture    androidhost.Posture
	postureSub io.Closer

	tab         int
	nodeFilter  string // "" = all, "av1", or NodeID
	detailOpen  bool
	pairOpen    bool
	playing     bool
	streamMode  string // "direct", "720p", "480p"
	lockControl bool
	notice      string

	exo        androidhost.ExoPlayerView
	exoSub     io.Closer
	playState  androidhost.PlaybackUpdate
	activeCand *resolver.Candidate
	activeURL  string
	playErr    string
	lastSaveAt time.Time
	sources    []resolver.Candidate
}

func (a *App) ensureMobile() *mobileState {
	if a.mobile != nil {
		return a.mobile
	}
	ms := &mobileState{
		tab:        mobTabLibrary,
		streamMode: "direct",
	}
	if h, err := androidhost.NewHost(); err == nil && h != nil {
		ms.host = h
		if info, err := h.Info(); err == nil {
			ms.info = info
		}
		ms.palette = h.DynamicPalette()
		ms.decoders = h.Decoders()
		ms.postureSub = h.WatchPosture(func(p androidhost.Posture) {
			a.later(func() {
				ms.posture = p
			})
		})
	}
	a.mobile = ms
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

// MobileView renders Momo MyGo's native Android Material 3 Expressive UI,
// adapting automatically between compact Phone (floating bottom dock) and
// unfolded Foldable / Tablet (left Navigation Rail + 2-pane split).
func (a *App) MobileView() {
	c := ui.Current()
	ms := a.ensureMobile()

	c.Root().Style(
		s.Background(func() s.Color {
			return resolveMobileColors(c.Theme().Dark, ms.palette).Surface
		}),
		s.TextColor(func() s.Color {
			return resolveMobileColors(c.Theme().Dark, ms.palette).OnSurface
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

	a.region(func() any { return a.locked }, func() {
		if a.locked {
			a.lockWall()
			return
		}
		type mobShape struct {
			split     bool
			dark      bool
			tab       int
			detail    bool
			playing   bool
			lang      string
			blur      bool
			safe      ui.Insets
			workID    identity.MediaID
			hasDetail bool
			srcCount  int
			notice    string
		}
		show(a, func() mobShape {
			sz := c.Size().Get()
			return mobShape{
				split:     isMobileSplitLayout(sz.Width, sz.Height, ms.posture),
				dark:      c.Theme().Dark,
				tab:       ms.tab,
				detail:    ms.detailOpen,
				playing:   ms.playing,
				lang:      a.prefs.Language,
				blur:      a.prefs.PrivacyBlur,
				safe:      c.SafeArea().Get(),
				workID:    a.selectedWork,
				hasDetail: a.workDetail != nil,
				srcCount:  len(ms.sources),
				notice:    ms.notice,
			}
		}, func(sh mobShape) {
			mc := resolveMobileColors(sh.dark, ms.palette)
			if sh.playing {
				a.mobilePlayerScreen(mc, sh.safe)
				return
			}
			if sh.split {
				a.mobileFoldableShell(mc, sh.safe)
				return
			}
			a.mobilePhoneShell(mc, sh.safe)
		})
	})
}

func (a *App) mobileBack() {
	ms := a.ensureMobile()
	switch {
	case ms.playing:
		ms.playing = false
	case ms.pairOpen:
		ms.pairOpen = false
	case ms.detailOpen:
		ms.detailOpen = false
	case ms.tab != mobTabLibrary:
		ms.tab = mobTabLibrary
	}
	a.changed()
}

func (a *App) mobilePhoneShell(mc mobileColors, safe ui.Insets) {
	ms := a.ensureMobile()
	topPad := safe.Top
	if topPad < 12 {
		topPad = 12
	}
	botPad := safe.Bottom
	if botPad < 12 {
		botPad = 12
	}
	ui.Column().Key("mob-phone").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mc.Surface),
		s.PaddingTop(topPad),
	).Children(func() {
		if ms.detailOpen && a.selectedWork != "" {
			a.mobileDetailPane(mc, true)
			return
		}
		// Top app bar matching design/Mobile.html Phone 1 / Phone 4.
		ui.Row().Key("mob-top").Style(
			s.Width(s.Fill), s.Height(56), s.Padding(0, 16), s.Gap(10), s.Align(s.Center),
		).Children(func() {
			ui.Box().Style(s.Width(26), s.Height(26), s.Radius(8), s.Background(mc.Primary))
			title := L.NavLibrary()
			switch ms.tab {
			case mobTabFavorites:
				title = L.NavFavorites()
			case mobTabNodes:
				title = L.NavNodes()
			case mobTabSettings:
				title = L.NavSettings()
			}
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(mc.OnSurface), s.Grow(1))
			privIcon := icEye
			if a.prefs.PrivacyBlur {
				privIcon = icEyeOff
			}
			a.mobIconBtn("mob-priv", privIcon, mc, func() { a.togglePrivacy() })
			if a.prefs.Lock.Enabled {
				a.mobIconBtn("mob-lock", icShield, mc, a.act(func() { a.locked = true }))
			}
		})

		// Tab content.
		ui.Column().Key("mob-body").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			switch ms.tab {
			case mobTabFavorites:
				a.mobileFavoritesTab(mc)
			case mobTabNodes:
				a.mobileNodesTab(mc)
			case mobTabSettings:
				a.mobileSettingsTab(mc)
			default:
				a.mobileLibraryTab(mc, false)
			}
		})

		// Floating M3 Expressive bottom dock.
		ui.Row().Key("mob-dock-wrap").Style(
			s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 16, botPad, 16),
		).Children(func() {
			ui.Row().Key("mob-dock").Style(
				s.Height(mobileDockH), s.Padding(6, 10), s.Gap(6), s.Align(s.Center),
				s.Radius(mobilePillRadius), s.Background(mc.SurfaceContainerHigh),
				s.BorderWidth(1), s.BorderColor(mc.OutlineVariant),
			).Children(func() {
				a.mobDockItem("dk-lib", mobTabLibrary, icFilm, L.NavLibrary(), mc)
				a.mobDockItem("dk-fav", mobTabFavorites, icHeart, L.NavFavorites(), mc)
				a.mobDockItem("dk-nod", mobTabNodes, icServer, L.NavNodes(), mc)
				a.mobDockItem("dk-set", mobTabSettings, icGear, L.NavSettings(), mc)
			})
		})
	})
}

func (a *App) mobileFoldableShell(mc mobileColors, safe ui.Insets) {
	ms := a.ensureMobile()
	topPad := safe.Top
	if topPad < 10 {
		topPad = 10
	}
	ui.Row().Key("mob-fold").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(mc.Surface),
		s.PaddingTop(topPad), s.PaddingBottom(safe.Bottom),
	).Children(func() {
		// Left Navigation Rail matching design/Mobile.html Foldable (860x760).
		ui.Column().Key("mob-rail").Style(
			s.Width(mobileRailW), s.Height(s.Fill), s.NoShrink(true),
			s.Padding(12, 8), s.Gap(10), s.Align(s.Center),
			s.Background(mc.SurfaceContainerLow),
		).Children(func() {
			ui.Box().Style(s.Width(30), s.Height(30), s.Radius(9), s.Background(mc.Primary))
			a.mobRailItem("rl-lib", mobTabLibrary, icFilm, L.NavLibrary(), mc)
			a.mobRailItem("rl-fav", mobTabFavorites, icHeart, L.NavFavorites(), mc)
			a.mobRailItem("rl-nod", mobTabNodes, icServer, L.NavNodes(), mc)
			a.mobRailItem("rl-set", mobTabSettings, icGear, L.NavSettings(), mc)
			ui.Box().Style(s.Grow(1))
			privIcon := icEye
			if a.prefs.PrivacyBlur {
				privIcon = icEyeOff
			}
			a.mobIconBtn("rl-priv", privIcon, mc, func() { a.togglePrivacy() })
		})

		// Primary + Secondary 2-pane split for Library/Favorites; single wide pane for Nodes/Settings.
		if ms.tab == mobTabLibrary || ms.tab == mobTabFavorites {
			ui.Column().Key("mob-fold-left").Style(
				s.Width(mobileFoldLeftW), s.Height(s.Fill), s.NoShrink(true),
			).Children(func() {
				if ms.tab == mobTabFavorites {
					a.mobileFavoritesTab(mc)
				} else {
					a.mobileLibraryTab(mc, true)
				}
			})
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(mc.OutlineVariant))
			ui.Column().Key("mob-fold-right").Style(
				s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
			).Children(func() {
				if a.selectedWork != "" {
					a.mobileDetailPane(mc, false)
				} else {
					ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Padding(24)).Children(func() {
						ui.Text(L.MobSelectWork()).Style(s.FontSize(fontBody), s.TextColor(mc.OnSurfaceVariant))
					})
				}
			})
		} else {
			ui.Column().Key("mob-wide-body").Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
				if ms.tab == mobTabNodes {
					a.mobileNodesTab(mc)
				} else {
					a.mobileSettingsTab(mc)
				}
			})
		}
	})
}

func (a *App) mobIconBtn(key string, icon *ui.SVG, mc mobileColors, fn func()) {
	ui.ButtonBase().Key(key).Label(key).Style(
		s.Width(38), s.Height(38), s.Radius(19), s.Justify(s.Center), s.Align(s.Center),
		s.Background(mc.SurfaceContainer),
	).Children(func() {
		ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(mc.OnSurface))
	}).OnClick(fn)
}

func (a *App) mobDockItem(key string, tab int, icon *ui.SVG, label string, mc mobileColors) {
	ms := a.ensureMobile()
	active := ms.tab == tab
	bg, fg := s.Transparent, mc.OnSurfaceVariant
	if active {
		bg, fg = mc.PrimaryContainer, mc.OnPrimaryContainer
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(46), s.Padding(0, 14), s.Radius(mobilePillRadius), s.Background(bg),
		s.Justify(s.Center), s.Align(s.Center), s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(fg))
			if active {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg))
			}
		})
	}).OnClick(a.act(func() {
		ms.tab = tab
		ms.detailOpen = false
	}))
}

func (a *App) mobRailItem(key string, tab int, icon *ui.SVG, label string, mc mobileColors) {
	ms := a.ensureMobile()
	active := ms.tab == tab
	bg, fg := s.Transparent, mc.OnSurfaceVariant
	if active {
		bg, fg = mc.PrimaryContainer, mc.OnPrimaryContainer
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(58), s.Padding(6, 4), s.Radius(16), s.Background(bg),
		s.Justify(s.Center), s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(fg))
			ui.Text(label).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(fg))
		})
	}).OnClick(a.act(func() {
		ms.tab = tab
		ms.detailOpen = false
	}))
}

func (a *App) mobileLibraryTab(mc mobileColors, compact bool) {
	ms := a.ensureMobile()
	ui.ScrollView().Key("mob-lib-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14, 24, 14), s.Gap(12)).Children(func() {
			// Search field.
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.searchInput).Placeholder(L.SearchPlaceholder()).OnSubmit(func() { a.Refresh() }).Key("mob-search").Style(
					s.Grow(1), s.Padding(10, 14), s.Radius(mobilePillRadius),
					s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
				)
			})

			// Filter chips: All nodes, paired PCs, AV1.
			ui.Row().Key("mob-chips").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				a.mobChip("ch-all", L.MobAllNodes(), ms.nodeFilter == "", mc, a.act(func() { ms.nodeFilter = "" }))
				for _, p := range a.peerOverview.Paired {
					peerNode := p
					a.mobChip("ch-"+string(peerNode.NodeID), peerNode.DisplayName, ms.nodeFilter == string(peerNode.NodeID), mc, a.act(func() {
						ms.nodeFilter = string(peerNode.NodeID)
					}))
				}
				a.mobChip("ch-av1", L.MobAV1Filter(), ms.nodeFilter == "av1", mc, a.act(func() { ms.nodeFilter = "av1" }))
			})

			// 2-column poster grid.
			items := a.catalogPage.Items
			if len(items) == 0 {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(20), s.Radius(mobileCardRadius),
					s.Background(mc.SurfaceContainerLow), s.Align(s.Center), s.Gap(6),
				).Children(func() {
					ui.Text(L.LibraryEmpty()).Style(s.FontSize(fontBody), s.TextColor(mc.OnSurfaceVariant))
				})
				return
			}
			for i := 0; i < len(items); i += 2 {
				it0 := items[i]
				ui.Row().Key(fmt.Sprintf("mob-r-%d", i)).Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					a.mobPosterCardFromSummary(it0.Code, it0.Title, it0.CoverAsset, it0.MediaID, it0.LocalAvailable || it0.OnlinePeerCount > 0, mc)
					if i+1 < len(items) {
						it1 := items[i+1]
						a.mobPosterCardFromSummary(it1.Code, it1.Title, it1.CoverAsset, it1.MediaID, it1.LocalAvailable || it1.OnlinePeerCount > 0, mc)
					} else {
						ui.Box().Style(s.Grow(1))
					}
				})
			}
		})
	})
}

func (a *App) mobChip(key, label string, active bool, mc mobileColors, fn func()) {
	bg, fg := mc.SurfaceContainer, mc.OnSurfaceVariant
	if active {
		bg, fg = mc.PrimaryContainer, mc.OnPrimaryContainer
	}
	ui.Button(label).Key(key).Style(
		s.Background(bg), s.TextColor(fg), s.Radius(mobileChipRadius), s.Padding(5, 12),
	).OnClick(fn)
}

func (a *App) mobileFavoritesTab(mc mobileColors) {
	ui.ScrollView().Key("mob-fav-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 24, 16), s.Gap(10)).Children(func() {
			if len(a.favorites) == 0 {
				ui.Text(L.FavoritesEmpty()).Style(s.FontSize(fontBody), s.TextColor(mc.OnSurfaceVariant))
				return
			}
			for _, f := range a.favorites {
				fav := f
				ui.ButtonBase().Key("mfav-"+string(fav.MediaID)).Label(string(fav.MediaID)).Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(mobileCardRadius),
					s.Background(mc.SurfaceContainerLow),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Icon(icHeart).Style(s.Width(18), s.Height(18), s.TextColor(mc.Primary))
						ui.Text(fmt.Sprintf("%d ★", fav.Rating)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
						ui.Box().Style(s.Grow(1))
						ui.Text(L.ActionPlay()).Style(s.FontSize(fontSmall), s.TextColor(mc.Primary))
					})
				}).OnClick(func() {
					a.openMobileWork(fav.MediaID)
				})
			}
		})
	})
}

func (a *App) mobileNodesTab(mc mobileColors) {
	ms := a.ensureMobile()
	ui.ScrollView().Key("mob-nodes-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 24, 16), s.Gap(14)).Children(func() {
			// Connected PC nodes card.
			ui.Column().Key("mob-nodes-card").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(10),
				s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(L.MobConnectedNodes()).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(mc.OnSurface), s.Grow(1))
					ui.Button(L.NodesSyncNow()).Key("mob-sync-all").Style(
						s.Background(mc.PrimaryContainer), s.TextColor(mc.OnPrimaryContainer),
						s.Radius(mobilePillRadius), s.Padding(5, 12),
					).OnClick(func() {
						a.async(func() {
							if a.node != nil {
								_, _ = a.node.SyncAllPeers(a.ctx)
								_, _ = a.node.SyncUserdataAllPeers(a.ctx)
							}
						})
					})
				})

				if len(a.peerOverview.Paired) == 0 {
					ui.Text(L.NodesNoPeers()).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
				} else {
					for _, pr := range a.peerOverview.Paired {
						peerNode := pr
						dotCol := mc.OnSurfaceVariant
						if peerNode.Online {
							dotCol = mc.Success
						}
						ui.Row().Key("mp-"+string(peerNode.NodeID)).Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center),
							s.Radius(14), s.Background(mc.SurfaceContainer),
						).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol))
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text(peerNode.DisplayName).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(mc.OnSurface))
								ui.Text(fmt.Sprintf("%s · %d works", peerNode.Platform, peerNode.SyncedWorks)).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
							})
							ui.Button(L.NodesRevoke()).Key("mp-rev-"+string(peerNode.NodeID)).Style(
								s.Background(mc.Surface), s.TextColor(mc.Error),
								s.Radius(mobileChipRadius), s.Padding(4, 10),
							).OnClick(func() {
								a.async(func() {
									if a.node != nil {
										_ = a.node.RevokePeer(a.ctx, peerNode.NodeID)
									}
								})
							})
						})
					}
				}
			})

			// Pair another PC button + inline form (QR URI or manual host:port + 6-digit code).
			ui.Button(L.MobScanQRPair()).Key("mob-pair-toggle").Style(
				s.Width(s.Fill), s.Padding(12, 16), s.Radius(mobileCardRadius),
				s.Background(mc.Primary), s.TextColor(mc.OnPrimary),
			).OnClick(a.act(func() {
				ms.pairOpen = !ms.pairOpen
				a.pairErr = ""
			}))

			if ms.pairOpen {
				ui.Column().Key("mob-pair-form").Style(
					s.Width(s.Fill), s.Padding(16), s.Gap(10),
					s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
				).Children(func() {
					ui.TextInput(a.pairJoinAddr).Placeholder(L.PairJoinAddr()).Key("mp-addr").Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
						s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
					)
					ui.TextInput(a.pairJoinCode).Placeholder(L.PairJoinCode()).Key("mp-code").Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
						s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
					)
					if a.pairErr != "" {
						ui.Text(a.pairErr).Style(s.FontSize(fontSmall), s.TextColor(mc.Error))
					}
					ui.Button(L.PairJoinBtn()).Key("mp-join").Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(mobilePillRadius),
						s.Background(mc.Primary), s.TextColor(mc.OnPrimary),
					).OnClick(func() { a.mobileSubmitPair() })
				})
			}

			// Discovered LAN nodes.
			if len(a.peerOverview.Discovered) > 0 {
				ui.Column().Key("mob-lan").Style(
					s.Width(s.Fill), s.Padding(16), s.Gap(8),
					s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
				).Children(func() {
					ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
					for _, d := range a.peerOverview.Discovered {
						disc := d
						ui.Row().Key("md-"+string(disc.NodeID)).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(disc.DisplayName+" ("+disc.PeerAddr+")").Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurface), s.Grow(1))
							ui.Button(L.PairJoinBtn()).Key("md-use-"+string(disc.NodeID)).Style(
								s.Background(mc.SecondaryContainer), s.TextColor(mc.OnSecondaryContainer),
								s.Radius(mobileChipRadius), s.Padding(4, 10),
							).OnClick(a.act(func() {
								a.pairJoinAddr.Set(disc.PeerAddr)
								ms.pairOpen = true
							}))
						})
					}
				})
			}

			// Privacy & offline cache card.
			ui.Column().Key("mob-cache-card").Style(
				s.Width(s.Fill), s.Padding(16), s.Gap(10),
				s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
			).Children(func() {
				ui.Text(L.MobCacheTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(L.MobBiometricLock()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
						ui.Text(L.MobLockOnBg()).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
					})
					lbl := L.SourcesDisabled()
					if a.prefs.Lock.Enabled {
						lbl = L.SourcesEnabled()
					}
					ui.Button(lbl).Key("mob-bio-tog").Style(
						s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
						s.Radius(mobileChipRadius), s.Padding(5, 12),
					).OnClick(func() {
						pr := a.prefs
						if pr.Lock.Enabled {
							pr.Lock.ClearPIN()
						} else {
							_ = pr.Lock.SetPIN("000000")
						}
						a.savePrefs(pr)
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					var cacheStr string
					if a.node != nil {
						u := a.node.MobileCacheUsage()
						cacheStr = fmt.Sprintf("%.1f MB (%d offline)", float64(u.TotalBytes)/(1024*1024), u.OfflineFiles)
					}
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(L.MobCacheStats()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
						ui.Text(cacheStr).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
					})
					ui.Button(L.MobTapToClear()).Key("mob-clear-cache").Style(
						s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
						s.Radius(mobileChipRadius), s.Padding(5, 12),
					).OnClick(func() {
						if a.node == nil {
							return
						}
						a.async(func() {
							_ = a.node.ClearMobileCache(a.ctx, true)
							a.later(func() {
								a.coverBitmaps = map[string]*ui.Bitmap{}
								ms.notice = L.MobTapToClear()
								a.Refresh()
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) mobileSettingsTab(mc mobileColors) {
	ui.ScrollView().Key("mob-set-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16, 24, 16), s.Gap(14)).Children(func() {
			a.settingsGeneralBody()
			a.settingsPrivacyBody()
		})
	})
}

func (a *App) mobileDetailPane(mc mobileColors, showBack bool) {
	ms := a.ensureMobile()
	ui.ScrollView().Key("mob-detail-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 28, 16), s.Gap(14)).Children(func() {
			det := a.workDetail
			if showBack {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Button("<-").Key("mob-det-back").Style(
						s.Background(mc.SurfaceContainer), s.TextColor(mc.OnSurface),
						s.Radius(mobilePillRadius), s.Padding(6, 12),
					).OnClick(a.mobileBack)
					code := ""
					if det != nil {
						code = det.Work.Code
					}
					ui.Text(code).Style(s.FontSize(18), s.FontWeight(700), s.TextColor(mc.OnSurface), s.Grow(1))
				})
			}
			if det == nil {
				ui.Text(L.MobSelectWork()).Style(s.FontSize(fontBody), s.TextColor(mc.OnSurfaceVariant))
				return
			}
			title := det.Work.Title
			if a.prefs.PrivacyBlur {
				title = "••••••"
			}
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(mc.OnSurface))
			if det.Work.Synopsis != "" && !a.prefs.PrivacyBlur {
				ui.Text(det.Work.Synopsis).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
			}

			// Resume / Play primary FAB + Favorite toggle (with immediate PC push).
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				playEnabled := len(ms.sources) > 0 || len(det.Files) > 0
				playBg := mc.Primary
				if !playEnabled {
					playBg = mc.SurfaceContainerHigh
				}
				ui.Button(L.ActionPlay()).Key("mob-play-btn").Style(
					s.Grow(1), s.Padding(12, 16), s.Radius(mobilePillRadius),
					s.Background(playBg), s.TextColor(mc.OnPrimary),
				).OnClick(func() {
					if len(ms.sources) > 0 {
						a.startMobilePlayback(ms.sources[0])
					} else {
						ms.playing = true
						a.changed()
					}
				})
				favLbl := "♡"
				if det.Favorite.Favored {
					favLbl = "♥"
				}
				ui.Button(favLbl).Key("mob-fav-btn").Style(
					s.Padding(10, 14), s.Radius(mobilePillRadius),
					s.Background(mc.PrimaryContainer), s.TextColor(mc.OnPrimaryContainer),
				).OnClick(func() {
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
			})

			// Separate edition pills (progress is never shared blindly across cuts).
			if len(det.Editions) > 0 {
				ui.Row().Key("mob-ed-pills").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, ed := range det.Editions {
						e := ed.Edition
						active := a.selectedEd == e.EditionID || (a.selectedEd == "" && e.EditionID == det.Editions[0].Edition.EditionID)
						a.mobChip("med-pill-"+string(e.EditionID), e.Label, active, mc, func() {
							a.selectedEd = e.EditionID
							a.mobileLoadSources(det.Work.MediaID)
							a.changed()
						})
					}
				})
			}

			// Playback sources card with AV1 hardware decode indicator & Best source badge.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(14), s.Gap(8),
				s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
			).Children(func() {
				av1Badge := L.MobAV1SWFallback()
				if ms.hasAV1Hardware() {
					av1Badge = L.MobAV1HWReady()
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(L.MobPlaybackSources()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface), s.Grow(1))
					ui.Text(av1Badge).Style(s.FontSize(fontSmall), s.TextColor(mc.Primary))
				})
				for i, cand := range ms.sources {
					c := cand
					ui.Row().Key(fmt.Sprintf("msrc-%d", i)).Style(
						s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), s.Align(s.Center),
						s.Radius(12), s.Background(mc.SurfaceContainer),
					).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(mc.Success))
						ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
							ui.Text(c.NodeName+" · "+c.Mode).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface))
							ui.Text(fmt.Sprintf("%s · %dms", c.VideoCodec, c.RTTMs)).Style(s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
						})
						ui.Button(L.ActionPlay()).Key(fmt.Sprintf("msrc-pl-%d", i)).Style(
							s.Background(mc.PrimaryContainer), s.TextColor(mc.OnPrimaryContainer),
							s.Radius(mobilePillRadius), s.Padding(4, 10),
						).OnClick(func() { a.startMobilePlayback(c) })
					})
				}
			})

			// Remote PC actions (authorized) matching Phone 2 in design/Mobile.html.
			ui.Column().Key("mob-remote-act").Style(
				s.Width(s.Fill), s.Padding(14), s.Gap(8),
				s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
			).Children(func() {
				ui.Text(L.MobRemoteActions()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					a.mobChip("mact-off", L.MobSaveOffline(), false, mc, func() {
						if a.node == nil {
							return
						}
						mid := det.Work.MediaID
						a.async(func() {
							_, err := a.node.SaveWorkOffline(a.ctx, mid)
							a.later(func() {
								if err != nil {
									ms.notice = err.Error()
								} else {
									ms.notice = L.MobSaveOffline()
								}
								a.Refresh()
							})
						})
					})
					a.mobChip("mact-fetch", L.MobTriggerFetch(), false, mc, func() { a.triggerMobileRemoteAction("fetch", det.Work.MediaID) })
					a.mobChip("mact-bak", L.MobTriggerBackup(), false, mc, func() { a.triggerMobileRemoteAction("backup", det.Work.MediaID) })
					a.mobChip("mact-av1", L.MobTriggerAV1(), false, mc, func() { a.triggerMobileRemoteAction("av1", det.Work.MediaID) })
				})
				if ms.notice != "" {
					ui.Text(ms.notice).Style(s.FontSize(fontSmall), s.TextColor(mc.Primary))
				}
			})
		})
	})
}

func (a *App) triggerMobileRemoteAction(action string, mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.node == nil || len(a.peerOverview.Paired) == 0 {
		ms.notice = L.NodesNoPeers()
		a.changed()
		return
	}
	targetPeer := a.peerOverview.Paired[0].NodeID
	a.async(func() {
		resp, err := a.node.TriggerRemoteManage(a.ctx, targetPeer, peer.ManageTriggerRequest{
			Action:  action,
			MediaID: mid,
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
	addr := strings.TrimSpace(a.pairJoinAddr.Peek())
	code := strings.TrimSpace(a.pairJoinCode.Peek())
	a.async(func() {
		_, err := a.node.PairWithPeer(a.ctx, addr, code, "")
		a.later(func() {
			if err != nil {
				a.pairErr = err.Error()
				return
			}
			a.pairErr = ""
			a.pairJoinAddr.Set("")
			a.pairJoinCode.Set("")
			if a.mobile != nil {
				a.mobile.pairOpen = false
			}
			a.Refresh()
		})
	})
}

func (a *App) openMobileWork(mid identity.MediaID) {
	ms := a.ensureMobile()
	a.selectedWork = mid
	ms.detailOpen = true
	a.mobileLoadSources(mid)
	a.changed()
	a.Refresh()
}

func (a *App) mobPosterCardFromSummary(code, title, coverAsset string, mid identity.MediaID, online bool, mc mobileColors) {
	ms := a.ensureMobile()
	displayTitle := title
	if a.prefs.PrivacyBlur {
		displayTitle = "••••••"
	}
	if strings.TrimSpace(displayTitle) == "" {
		displayTitle = code
	}
	bg := mc.SurfaceContainerLow
	if a.selectedWork == mid {
		bg = mc.SecondaryContainer
	}
	bmp := a.coverBitmapForWork(mid, coverAsset)
	ui.ButtonBase().Key("mpost-"+string(mid)).Label(code).Style(
		s.Grow(1), s.Padding(10), s.Radius(mobileCardRadius), s.Background(bg),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			posterBg := mc.SurfaceContainerHigh
			if !online {
				posterBg = mc.SurfaceContainer
			}
			ui.Column().Style(
				s.Width(s.Fill), s.Height(110), s.Radius(12), s.Background(posterBg),
				s.Justify(s.Center), s.Align(s.Center),
			).Children(func() {
				if bmp != nil {
					ui.Image(bmp).Style(s.Width(s.Fill), s.Height(110), s.Radius(12))
				} else {
					ui.Text(code).Style(s.FontSize(13), s.FontWeight(700), s.TextColor(mc.Primary))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				dotCol := mc.Success
				if !online {
					dotCol = mc.OnSurfaceVariant
				}
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol))
				ui.Text(code).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(mc.OnSurface))
			})
			ui.Text(displayTitle).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
		})
	}).OnClick(func() {
		a.selectedWork = mid
		ms.detailOpen = true
		a.mobileLoadSources(mid)
		a.changed()
		a.Refresh()
	})
}
