package gui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// nodesPage renders the unified PC Nodes & Permissions view matching
// design/Nodes.html, while pairing opens a modal dialog (pairModalOverlay)
// matching design/NodesPair.html.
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
				a.pairOpen = true
				a.pairErr = ""
				a.pairCopied = false
				if remoteOn && a.pairInvite == nil {
					a.issuePairingCode()
				}
				a.changed()
			})
		},
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// Local node card with Client+Server badge, active listen address, and Allow paired peers toggle.
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.success))
					ui.Text(a.machineName()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
					a.pill(L.NodesClientServer(), p.accentText, p.tint)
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
				desc := L.NodesLocalCard()
				if remoteOn && ov.PeerListenAddr != "" {
					desc += " · " + ov.PeerListenAddr
				}
				ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})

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
						s.Width(300), s.Padding(14), s.Radius(radiusCard),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Gap(8),
					).Children(func() {
						ui.ButtonBase().Key("peer-sel-" + strconv.Itoa(i)).Label(pr.DisplayName).Style(s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Icon(icMonitor).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
								ui.Text(pr.DisplayName).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
								if pr.Online {
									a.pill(L.StatusOnline(), p.success, p.successBg)
								} else {
									a.pill(L.BadgeOffline(), p.muted, p.pane)
								}
							})
						}).OnClick(a.act(func() { a.selectedPeer = pr.NodeID }))

						meta := pr.Platform + " · " + L.ExploreWorksCount(pr.SyncedWorks)
						if pr.Online && pr.LastRTTMs > 0 {
							meta += fmt.Sprintf(" · %d ms", pr.LastRTTMs)
						} else if !pr.Online && !pr.LastSeenAt.IsZero() {
							meta += " · " + L.NodesLastSeen(relativeTimeLabel(pr.LastSeenAt))
						}
						ui.Text(meta).Style(s.FontSize(12), s.TextColor(p.muted))

						ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Button(L.NodesBrowsePeer()).Key("peer-browse-"+strconv.Itoa(i)).Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(4, 10),
							).OnClick(func() {
								a.libraryScope = "all"
								a.libraryNodeID = pr.NodeID
								a.libraryPageNum = 1
								a.navigateTo(pageLibrary)
								a.Refresh()
							})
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

			// Bottom revoke safety reminder matching design/Nodes.html.
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCtl),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Gap(10),
			).Children(func() {
				ui.Icon(icShield).Style(s.Width(16), s.Height(16), s.TextColor(p.muted), s.NoShrink(true))
				ui.Text(L.NodesRevokeWarning()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
			})
		})
	})
}

// pairModalOverlay renders the centered Pair a Device modal dialog matching
// design/NodesPair.html, featuring a scannable ISO/IEC 18004 QR code, 6-digit
// one-time code, expiry countdown, copyable pairing URI, LAN discovery list,
// and manual/EasyTier/Tailscale entry.
func (a *App) pairModalOverlay() {
	a.region(func() any {
		type key struct {
			open   bool
			tab    int
			uri    string
			code   string
			copied bool
			err    string
			discN  int
			accent string
			rev    uint64
		}
		uri, code := "", ""
		if a.pairInvite != nil {
			uri = a.pairInvite.URI
			code = a.pairInvite.Code
		}
		return key{
			open: a.pairOpen, tab: a.pairTab, uri: uri, code: code,
			copied: a.pairCopied, err: a.pairErr, discN: len(a.peerOverview.Discovered),
			accent: a.prefs.Accent, rev: a.rev.Get(),
		}
	}, func() {
		if !a.pairOpen {
			return
		}
		p := a.pal()
		ui.Box().Key("pair-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
		).Children(func() {
			ui.Column().Key("pair-modal").Style(
				s.Width(580), s.MaxWidth(640), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Modal header.
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(icQrCode).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(L.PairDialogTitle()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(L.PairDialogSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					a.iconBtn("pair-close", icClose, L.WindowClose(), false, a.act(func() { a.pairOpen = false }))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

				// 3-tab switcher matching design/NodesPair.html.
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18, 0, 18), s.Align(s.Center)).Children(func() {
					a.segButtons([]choiceOpt{
						{key: "pair-tab-qr", label: L.PairTabShowQR(), active: a.pairTab == 0, onClick: a.act(func() { a.pairTab = 0 })},
						{key: "pair-tab-lan", label: L.PairTabJoinLAN(), active: a.pairTab == 1, onClick: a.act(func() { a.pairTab = 1 })},
						{key: "pair-tab-man", label: L.PairTabManual(), active: a.pairTab == 2, onClick: a.act(func() { a.pairTab = 2 })},
					})
				})

				// Body.
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14)).Children(func() {
					switch a.pairTab {
					case 0:
						a.pairShowQRTab()
					case 1:
						a.pairJoinLANTab()
					default:
						a.pairManualTab()
					}

					if a.pairErr != "" {
						ui.Text(a.pairErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
					}

					// Keychain / Credential Manager note.
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
						s.Background(p.subtle), s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Icon(icShield).Style(s.Width(14), s.Height(14), s.TextColor(p.success), s.NoShrink(true))
						ui.Text(L.PairKeychainNote()).Style(s.FontSize(11.5), s.TextColor(p.muted), s.Grow(1))
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					ui.Button(L.PairCancel()).Key("pair-cancel").Style(
						s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 14),
					).OnClick(a.act(func() { a.pairOpen = false }))
					ui.Button(L.PairDone()).Key("pair-done").Style(
						s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
					).OnClick(a.act(func() { a.pairOpen = false }))
				})
			})
		})
	})
}

func (a *App) pairShowQRTab() {
	p := a.pal()
	if !a.peerOverview.RemoteAccessEnabled {
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(16), s.Radius(radiusCtl),
			s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
		).Children(func() {
			ui.Text(L.NodesLocalCard()).Style(s.FontSize(13), s.TextColor(p.muted))
			ui.Button(L.NodesAllowPeers()).Key("pair-enable-remote").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(func() {
				a.async(func() {
					if err := a.node.SetRemoteAccess(a.ctx, true, ""); err == nil {
						a.later(func() { a.issuePairingCode() })
					}
				})
			})
		})
		return
	}
	if a.pairInvite == nil {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(L.PairCodeHint()).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
			ui.Button(L.PairNewCode()).Key("pair-new-code").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(6, 14),
			).OnClick(func() { a.issuePairingCode() })
		})
		return
	}

	inv := a.pairInvite
	if a.pairQRURI != inv.URI || a.pairQRBmp == nil {
		a.pairQRURI = inv.URI
		a.pairQRBmp = renderQRBitmap(inv.URI, 196)
	}
	codeFmt := inv.Code
	if len(codeFmt) == 6 {
		codeFmt = codeFmt[:3] + " " + codeFmt[3:]
	}
	rem := time.Until(inv.ExpiresAt).Truncate(time.Second)
	if rem < 0 {
		rem = 0
	}
	remStr := fmt.Sprintf("%d:%02d", int(rem.Minutes()), int(rem.Seconds())%60)

	ui.Row().Style(s.Width(s.Fill), s.Gap(18), s.Align(s.Center)).Children(func() {
		// Scannable QR image on crisp light card.
		ui.Box().Key("pair-qr-box").Style(
			s.Width(196), s.Height(196), s.Radius(12), s.NoShrink(true),
			s.Background(s.Hex("#FFFFFF")), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Justify(s.Center), s.Padding(6),
		).Children(func() {
			if a.pairQRBmp != nil {
				ui.Image(a.pairQRBmp).Fit(ui.Contain).Style(s.Width(182), s.Height(182))
			}
		})

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
			ui.Text(codeFmt).Style(s.FontSize(28), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.accentText))
			ui.Text(L.PairExpiresIn(remStr)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
			ui.Text(L.PairCodeHint()).Style(s.FontSize(12), s.TextColor(p.muted))
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				copyLbl := L.PairCopyURI()
				if a.pairCopied {
					copyLbl = L.PairCopied()
				}
				ui.Button(copyLbl).Key("pair-copy-uri").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
					s.BorderWidth(1), s.BorderColor(p.border),
				).OnClick(a.act(func() {
					mygo.Clipboard.WriteText(inv.URI)
					a.pairCopied = true
				}))
				ui.Button(L.PairNewCode()).Key("pair-new-code").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(6, 12),
					s.BorderWidth(1), s.BorderColor(p.border),
				).OnClick(func() {
					a.pairCopied = false
					a.issuePairingCode()
				})
			})
		})
	})
}

func (a *App) pairJoinLANTab() {
	p := a.pal()
	if len(a.peerOverview.Discovered) == 0 {
		ui.Text(L.NodesNoPeers()).Style(s.FontSize(13), s.TextColor(p.muted))
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
		for i, dp := range a.peerOverview.Discovered {
			addr := dp.PeerAddr
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
				s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Gap(10),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(dp.DisplayName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
					ui.Text(dp.Platform+" · "+dp.PeerAddr).Style(s.FontSize(11.5), s.TextColor(p.muted))
				})
				ui.Button(L.PairJoinBtn()).Key("disc-sel-"+strconv.Itoa(i)).Style(
					s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(5, 12),
				).OnClick(a.act(func() {
					a.pairJoinAddr.Set(addr)
					a.pairTab = 2
				}))
			})
		}
	})
}

func (a *App) pairManualTab() {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.TextInput(a.pairJoinAddr).Placeholder(L.PairJoinAddr()).Key("pair-addr").Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.pairJoinCode).Placeholder(L.PairJoinCode()).Key("pair-code").Style(s.Grow(1))
			ui.Button(L.PairJoinBtn()).Key("pair-submit").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(7, 16),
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
	})
}

func relativeTimeLabel(t time.Time) string {
	d := time.Since(t)
	if d < time.Minute {
		return L.TimeJustNow()
	}
	if d < time.Hour {
		return L.TimeMinutesAgo(strconv.Itoa(int(d.Minutes())))
	}
	if d < 24*time.Hour {
		return L.TimeHoursAgo(strconv.Itoa(int(d.Hours())))
	}
	return L.TimeDaysAgo(strconv.Itoa(int(d.Hours() / 24)))
}

func (a *App) peerPermissionsTable(peerID identity.NodeID) {
	p := a.pal()
	permByLib := map[identity.LibraryID]storage.PeerLibraryPermission{}
	for _, pr := range a.peerOverview.Permissions[peerID] {
		permByLib[pr.LibraryID] = pr
	}

	peerName := ""
	var canUD bool
	for _, pr := range a.peerOverview.Paired {
		if pr.NodeID == peerID {
			peerName = pr.DisplayName
			canUD = pr.CanSyncUserdata
			break
		}
	}
	permHeading := L.NodesPermissionsTitle()
	if peerName != "" {
		permHeading += " · " + peerName
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
		s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(permHeading).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
			ui.Text(L.NodesFileIDHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})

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
