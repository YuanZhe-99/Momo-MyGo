package gui

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// nodesPage renders the unified PC Nodes & Permissions view matching
// design/Nodes.html and design/NodesPair.html.
func (a *App) nodesPage() {
	p := a.pal()
	ov := a.peerOverview
	remoteOn := ov.RemoteAccessEnabled

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icServer).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavNodes(),
		sub:   L.NodesSubtitle(),
		badge: func() {
			if remoteOn {
				a.pill(L.StatusRemoteOn(), p.success, p.successBg)
			} else {
				a.pill(L.StatusRemoteOff(), p.muted, p.subtle)
			}
		},
		actions: func() {
			ui.Button(L.NodesSyncNow()).Key("nodes-sync-now").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(5, 10),
			).OnClick(func() {
				a.async(func() {
					_, _ = a.node.SyncAllPeers(a.ctx)
					a.later(func() { a.clearMissingCovers() })
				})
			})
			ui.Button(L.NodesPairDevice()).Key("nodes-pair-open").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
			).OnClick(func() {
				a.pairOpen = !a.pairOpen
				a.pairErr = ""
				if a.pairOpen && remoteOn && a.pairInvite == nil {
					a.issuePairingCode()
				}
				a.changed()
			})
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// Local node card with Allow paired peers toggle.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.success))
					ui.Text(a.machineName()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
					if remoteOn {
						a.pill(L.StatusRemoteOn(), p.success, p.successBg)
					} else {
						a.pill(L.StatusRemoteOff(), p.muted, p.pane)
					}
					ui.Box().Style(s.Grow(1))
					togLbl := L.SourcesDisabled()
					togBg, togFg := p.pane, p.text
					if remoteOn {
						togLbl = L.NodesAllowPeers()
						togBg, togFg = p.tint, p.accentText
					}
					ui.Button(togLbl).Key("nodes-remote-toggle").Style(
						s.Background(togBg), s.TextColor(togFg), s.Radius(radiusCtl), s.Padding(5, 12),
					).OnClick(func() {
						next := !remoteOn
						a.async(func() { _ = a.node.SetRemoteAccess(a.ctx, next, "") })
					})
				})
				ui.Text(L.NodesLocalCard()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

			// Inline Pair a Device sheet when open.
			if a.pairOpen {
				a.pairDeviceCard()
			}

			// Paired devices list.
			ui.Text(L.NodesPairedDevices()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
			if len(ov.Paired) == 0 {
				ui.Text(L.NodesNoPeers()).Style(s.FontSize(fontBody), s.TextColor(p.muted))
				return
			}

			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
				for i, peerRec := range ov.Paired {
					pr := peerRec
					selected := pr.NodeID == a.selectedPeer
					bg, border := p.subtle, p.border
					if selected {
						bg, border = p.tint, p.tintBorder
					}
					ui.Column().Style(
						s.Width(280), s.Padding(14), s.Radius(radiusCard),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Gap(8),
					).Children(func() {
						ui.ButtonBase().Key("peer-sel-" + strconv.Itoa(i)).Label(pr.DisplayName).Style(s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(pr.DisplayName).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
								if pr.Online {
									a.pill(L.StatusOnline(), p.success, p.successBg)
								} else {
									a.pill(L.BadgeOffline(), p.muted, p.pane)
								}
							})
						}).OnClick(a.act(func() { a.selectedPeer = pr.NodeID }))

						meta := fmt.Sprintf("%s · %d works", pr.Platform, pr.SyncedWorks)
						if pr.LastRTTMs > 0 {
							meta += fmt.Sprintf(" · %d ms", pr.LastRTTMs)
						}
						ui.Text(meta).Style(s.FontSize(12), s.TextColor(p.muted))

						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Button(L.NodesTestConn()).Key("peer-probe-"+strconv.Itoa(i)).Style(
								s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10), s.Grow(1),
							).OnClick(func() {
								a.async(func() { _, _ = a.node.ProbePeer(a.ctx, pr.NodeID) })
							})
							ui.Button(L.NodesRevoke()).Key("peer-revoke-"+strconv.Itoa(i)).Style(
								s.Background(p.warnBg), s.TextColor(p.warn), s.Radius(radiusCtl), s.Padding(4, 10),
							).OnClick(func() {
								a.async(func() {
									_ = a.node.RevokePeer(a.ctx, pr.NodeID)
									a.later(func() { a.coverBitmaps = map[string]*ui.Bitmap{} })
								})
							})
						})
					})
				}
			})

			// Per-library permissions matrix for selected peer.
			if a.selectedPeer != "" && len(a.libraries) > 0 {
				a.peerPermissionsTable(a.selectedPeer)
			}
		})
	})
}

func (a *App) pairDeviceCard() {
	p := a.pal()
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(L.PairDialogTitle()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
				ui.Text(L.PairDialogSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
			ui.Button(L.PairNewCode()).Key("pair-new-code").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() { a.issuePairingCode() })
		})

		if inv := a.pairInvite; inv != nil {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCtl),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Gap(14),
			).Children(func() {
				codeFmt := inv.Code
				if len(codeFmt) == 6 {
					codeFmt = codeFmt[:3] + " " + codeFmt[3:]
				}
				ui.Text(codeFmt).Style(s.FontSize(22), s.FontWeight(700), s.TextColor(p.accentText))
				ui.Text(L.PairCodeHint()).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1))
			})
		}

		// Join via manual / EasyTier / Tailscale address or momo://pair URI.
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.pairJoinAddr).Placeholder(L.PairJoinAddr()).Key("pair-addr").Style(s.Grow(1))
			ui.TextInput(a.pairJoinCode).Placeholder(L.PairJoinCode()).Key("pair-code").Style(s.Width(160))
			ui.Button(L.PairJoinBtn()).Key("pair-submit").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(func() {
				addr := a.pairJoinAddr.Peek()
				code := a.pairJoinCode.Peek()
				a.async(func() {
					rec, err := a.node.PairWithPeer(a.ctx, addr, code, "")
					if err == nil {
						_, _ = a.node.SyncPeer(a.ctx, rec.NodeID)
					}
					a.later(func() {
						if err != nil {
							a.pairErr = err.Error()
							return
						}
						a.pairErr = ""
						a.pairOpen = false
						a.Refresh()
					})
				})
			})
		})

		if len(a.peerOverview.Discovered) > 0 {
			ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
			for i, dp := range a.peerOverview.Discovered {
				addr := dp.PeerAddr
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
					s.Background(p.pane), s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Text(dp.DisplayName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
					ui.Text(dp.Platform).Style(s.FontSize(11), s.TextColor(p.muted))
					ui.Button(L.PairJoinBtn()).Key("disc-sel-"+strconv.Itoa(i)).Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(3, 8),
					).OnClick(func() { a.pairJoinAddr.Set(addr) })
				})
			}
		}

		if a.pairErr != "" {
			ui.Text(a.pairErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
		}
	})
}

func (a *App) peerPermissionsTable(peerID identity.NodeID) {
	p := a.pal()
	permByLib := map[identity.LibraryID]storage.PeerLibraryPermission{}
	for _, pr := range a.peerOverview.Permissions[peerID] {
		permByLib[pr.LibraryID] = pr
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(L.NodesPermissionsTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			ui.Text(L.NodesFileIDHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})

		var canUD bool
		for _, pr := range a.peerOverview.Paired {
			if pr.NodeID == peerID {
				canUD = pr.CanSyncUserdata
				break
			}
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
			s.Background(p.pane), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			ui.Text(L.NodesPermUserdata()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			udLbl := L.SourcesDisabled()
			if canUD {
				udLbl = L.SourcesEnabled()
			}
			a.permToggle("pm-userdata", udLbl, canUD, func() {
				next := !canUD
				a.async(func() { _ = a.node.SetPeerUserdataPermission(a.ctx, peerID, next) })
			})
		})

		for i, lib := range a.libraries {
			cur := permByLib[lib.LibraryID]
			cur.NodeID = peerID
			cur.LibraryID = lib.LibraryID
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
				s.Background(p.pane), s.Align(s.Center), s.Gap(8), s.Wrap(true),
			).Children(func() {
				ui.Text(lib.Name).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
				a.permToggle("pm-br-"+strconv.Itoa(i), L.NodesPermBrowse(), cur.CanBrowse, func() {
					next := cur
					next.CanBrowse = !next.CanBrowse
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
				a.permToggle("pm-pl-"+strconv.Itoa(i), L.NodesPermPlay(), cur.CanPlay, func() {
					next := cur
					next.CanPlay = !next.CanPlay
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
				a.permToggle("pm-ed-"+strconv.Itoa(i), L.NodesPermEdit(), cur.CanEdit, func() {
					next := cur
					next.CanEdit = !next.CanEdit
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
				a.permToggle("pm-bk-"+strconv.Itoa(i), L.NodesPermBackup(), cur.CanBackup, func() {
					next := cur
					next.CanBackup = !next.CanBackup
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
				a.permToggle("pm-av-"+strconv.Itoa(i), L.NodesPermAV1(), cur.CanAV1, func() {
					next := cur
					next.CanAV1 = !next.CanAV1
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
				a.permToggle("pm-fl-"+strconv.Itoa(i), L.NodesPermFiles(), cur.CanFiles, func() {
					next := cur
					next.CanFiles = !next.CanFiles
					a.async(func() { _ = a.node.SetPeerLibraryPermission(a.ctx, next) })
				})
			})
		}
	})
}

func (a *App) permToggle(key, label string, active bool, onClick func()) {
	p := a.pal()
	bg, fg := p.subtle, p.muted
	if active {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(3, 9), s.Radius(999), s.Background(bg),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg))
	}).OnClick(onClick)
}

func (a *App) issuePairingCode() {
	if a.node == nil {
		return
	}
	a.async(func() {
		inv, err := a.node.CreatePairingInvite(a.ctx)
		a.later(func() {
			if err != nil {
				a.pairErr = err.Error()
				return
			}
			a.pairErr = ""
			cp := inv
			a.pairInvite = &cp
		})
	})
}
