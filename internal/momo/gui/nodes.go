package gui

import (
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/forms"
)

// openPairDialog displays the Connect a Device modal, precomputing the QR
// bitmap outside view build when an invite already exists or issuing a fresh
// pairing invite when remote access is enabled.
func (a *App) openPairDialog() {
	a.pairOpen = true
	a.pairErr = ""
	a.pairCopied = false
	sst := a.getSettingsState()
	sst.pairAdvErr = ""
	sst.pairExpectedFP = ""
	if sst.pairAdvAddrsSig != nil {
		sst.pairAdvAddrsSig.Set(strings.Join(a.peerOverview.PeerAdvertiseAddrs, ", "))
	}
	if a.pairInvite != nil {
		a.ensurePairQR()
	} else if a.remoteAccessEnabled() {
		a.issuePairingCode()
	}
	a.changed()
}

// ensurePairQR precomputes a.pairQRBmp for the current a.pairInvite outside
// any MyGo build pass so pairShowQRTab stays strictly read-only.
func (a *App) ensurePairQR() {
	if a.pairInvite == nil {
		return
	}
	if a.pairQRURI == a.pairInvite.URI && a.pairQRBmp != nil {
		return
	}
	a.pairQRURI = a.pairInvite.URI
	a.pairQRBmp = renderQRBitmap(a.pairInvite.URI, 196)
}

// nodesPage renders the unified v0.2 Devices & Library Access view matching
// design/Nodes.html, with the local device allow-connections toggle, paired
// device cards (with localized platforms and #21 paused-warning pills), and a
// mirrored per-device × per-library Off | Stream | Sync matrix.
func (a *App) nodesPage() {
	p := a.pal()
	ov := a.peerOverview
	remoteOn := a.remoteAccessEnabled()
	hasPeers := len(ov.Paired) > 0

	onlineCount := 0
	for _, pr := range ov.Paired {
		if pr.Online {
			onlineCount++
		}
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icServer).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.NavDevices(),
		sub:   L.NodesSubtitle(),
		badge: func() {
			switch {
			case onlineCount > 0:
				statusPill(p, "ok", L.DevicesOnlineCount(onlineCount))
			case remoteOn:
				statusPill(p, "sync", L.StatusRemoteOn())
			default:
				statusPill(p, "muted", L.StatusRemoteOff())
			}
		},
		actions: func() {
			btn(p, btnOpts{
				key:      "nodes-sync-now",
				icon:     icRefresh,
				label:    L.SyncNowBtn(),
				variant:  btnDefault,
				small:    true,
				disabled: !hasPeers,
				onClick: func() {
					a.async(func() {
						if a.node != nil {
							_, _ = a.node.SyncAllPeers(a.ctx)
						}
						a.later(func() { a.clearMissingCovers() })
					})
				},
			})
			btn(p, btnOpts{
				key:     "nodes-pair-open",
				icon:    icQrCode,
				label:   L.NodesPairDevice(),
				variant: btnPrimary,
				small:   true,
				onClick: func() { a.openPairDialog() },
			})
		},
	})

	a.scrollView("nodes-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("devices-content", 1040).Style(s.Padding(20, 24), s.Gap(18)).Children(func() {
			// This device card with Allow connections switch matching design/Nodes.html.
			localIcon := icMonitor
			if runtime.GOOS == "darwin" {
				localIcon = icLaptop
			}
			localDesc := L.NodesLocalCard()
			if remoteOn && ov.PeerListenAddr != "" {
				localDesc += " · " + ov.PeerListenAddr
			}
			ui.Row().Key("nodes-local-card").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Gap(14), s.Wrap(true),
			).Children(func() {
				tone := ""
				if remoteOn {
					tone = "ok"
				}
				iconTile(p, localIcon, 40, tone)
				ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(4)).Children(func() {
					st := a.getSettingsState()
					if st.editingDeviceName && a.node != nil {
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
							ui.TextInput(st.editDeviceName).Placeholder(L.SettingsDeviceNameHint()).Key("nodes-dev-name-in").Style(s.Width(220))
							btn(p, btnOpts{
								key:     "nodes-dev-name-save",
								label:   L.ActionSave(),
								variant: btnPrimary,
								small:   true,
								onClick: func() { a.saveDeviceName(st.editDeviceName.Peek()) },
							})
							btn(p, btnOpts{
								key:     "nodes-dev-name-cancel",
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() {
									st.editingDeviceName = false
									st.deviceNameErr = ""
								}),
							})
						})
						if st.deviceNameErr != "" {
							ui.Text(st.deviceNameErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
						}
					} else {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(a.machineName()).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.text))
							scopeTag(p, L.ScopeThisDevice())
							if a.node != nil {
								a.iconBtn("nodes-dev-name-edit", icPencil, L.SettingsDeviceName(), false, a.act(func() {
									st.editingDeviceName = true
									st.deviceNameErr = ""
									st.deviceNameNotice = ""
									st.editDeviceName.Set(a.machineName())
								}))
							}
						})
					}
					ui.Text(localDesc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.Text(L.DevicesAllowConn()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					toggleSwitch("nodes-remote-toggle", remoteOn, false, func(next bool) {
						if a.node == nil {
							return
						}
						a.async(func() { _ = a.node.SetRemoteAccess(a.ctx, next, "") })
					}).Label(L.DevicesAllowConn())
				})
			})

			// Connected devices heading.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(L.DevicesConnectedTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.muted))
				if hasPeers {
					ui.Textf("· %d", len(ov.Paired)).Style(s.FontSize(12.5), s.TextColor(p.faint))
				}
			})

			if !hasPeers {
				emptyBox(p, icServer, L.DevicesNoDevices(), L.NodesNoPeers(), func() {
					btn(p, btnOpts{
						key:     "nodes-empty-pair",
						icon:    icQrCode,
						label:   L.NodesPairDevice(),
						variant: btnPrimary,
						onClick: func() { a.openPairDialog() },
					})
				})
				return
			}

			// Resolve currently selected device without mutating App during build.
			selID := a.selectedDeviceID
			if selID == "" {
				selID = a.selectedPeer
			}
			selValid := false
			for _, pr := range ov.Paired {
				if pr.NodeID == selID {
					selValid = true
					break
				}
			}
			if !selValid {
				selID = ov.Paired[0].NodeID
			}

			ui.Row().Key("nodes-peer-grid").Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
				for _, peerRec := range ov.Paired {
					pr := peerRec
					pid := string(pr.NodeID)
					selected := pr.NodeID == selID
					mobile := mediagui.IsMobilePeer(pr)
					pausedWarn := a.peerHasPausedWarning(pr.NodeID)
					bg, border, bw := p.surface, p.border, float32(1)
					if selected {
						bg, border, bw = p.tint, p.accent, 1.5
					}

					syncedLibs := 0
					for _, perm := range ov.Permissions[pr.NodeID] {
						if mediagui.EffectiveSyncMode(perm) == storage.SyncModeSync {
							syncedLibs++
						}
					}

					ui.Column().Key("peer-card-"+pid).Style(
						s.Width(310), s.Padding(14), s.Radius(radiusCard),
						s.Background(bg), s.BorderWidth(bw), s.BorderColor(border), s.Gap(10),
					).Children(func() {
						ui.ButtonBase().Key("peer-sel-" + pid).Label(pr.DisplayName).Style(s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
								icTone := ""
								if pr.Online {
									icTone = "ok"
								}
								iconTile(p, mobPlatformIcon(pr.Platform), 34, icTone)
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									ui.Text(pr.DisplayName).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
									stText := L.BadgeOffline()
									stColor := p.muted
									if pr.Online {
										stText = L.StatusOnline()
										stColor = p.success
										if pr.LastRTTMs > 0 {
											stText += fmt.Sprintf(" · %d ms", pr.LastRTTMs)
										}
									} else if !pr.LastSeenAt.IsZero() {
										stText += " · " + L.NodesLastSeen(relativeTimeLabel(pr.LastSeenAt))
									}
									ui.Text(stText).Style(s.FontSize(fontSmall), s.TextColor(stColor))
								})
								if selected {
									statusPill(p, "accent", L.DevicesSelected())
								}
							})
						}).OnClick(a.act(func() {
							a.selectedDeviceID = pr.NodeID
							a.selectedPeer = pr.NodeID
						}))

						if pausedWarn {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								statusPill(p, "warn", L.SyncStatePausedWarning())
							})
						}

						summary := L.SyncLibrariesCount(syncedLibs)
						if mobile {
							summary = L.SyncPhoneHint()
						}
						ui.Text(summary).Style(s.FontSize(fontSmall), s.TextColor(p.muted))

						meta := mobPlatformLabel(pr.Platform) + " · " + L.ExploreWorksCount(pr.SyncedWorks)
						ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(p.faint))
						if effAddrs := pr.EffectiveAddresses(); len(effAddrs) > 0 {
							addrLine := effAddrs[0]
							if len(effAddrs) > 1 {
								addrLine += fmt.Sprintf(" (+%d)", len(effAddrs)-1)
							}
							ui.Text(addrLine).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
						}

						sst := a.getSettingsState()
						if sst.editPeerAddrID == pr.NodeID && a.node != nil {
							ui.Column().Key("peer-addr-ed-"+pid).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.TextInput(sst.editPeerAddrSig).Placeholder(L.NodesAddressesPlaceholder()).Key("peer-addr-in-" + pid).Style(s.Width(s.Fill))
								ui.Text(L.PairJoinAddrHint()).Style(s.FontSize(11), s.TextColor(p.faint))
								if sst.editPeerAddrErr != "" {
									ui.Text(sst.editPeerAddrErr).Style(s.FontSize(11), s.TextColor(p.danger))
								}
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.End)).Children(func() {
									btn(p, btnOpts{
										key:      "peer-addr-cancel-" + pid,
										label:    L.ActionCancel(),
										variant:  btnDefault,
										small:    true,
										disabled: sst.editPeerAddrBusy,
										onClick: a.act(func() {
											sst.editPeerAddrID = ""
											sst.editPeerAddrErr = ""
										}),
									})
									btn(p, btnOpts{
										key:      "peer-addr-save-" + pid,
										label:    L.ActionSave(),
										variant:  btnPrimary,
										small:    true,
										disabled: sst.editPeerAddrBusy,
										onClick:  func() { a.savePeerAddresses(pr.NodeID, sst.editPeerAddrSig.Peek()) },
									})
								})
							})
						}

						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							btn(p, btnOpts{
								key:     "peer-browse-" + pid,
								label:   L.NodesBrowsePeer(),
								variant: btnDefault,
								small:   true,
								onClick: func() {
									a.libraryScope = "all"
									a.libraryNodeID = pr.NodeID
									a.libraryPageNum = 1
									a.navigateTo(pageLibrary)
									a.Refresh()
								},
							})
							probeLabel := L.NodesTestConn()
							if !pr.Online {
								probeLabel = L.DevicesReconnect()
							}
							btn(p, btnOpts{
								key:     "peer-probe-" + pid,
								label:   probeLabel,
								variant: btnDefault,
								small:   true,
								onClick: func() {
									if a.node == nil {
										return
									}
									a.async(func() { _, _ = a.node.ProbePeer(a.ctx, pr.NodeID) })
								},
							})
							if a.node != nil {
								btn(p, btnOpts{
									key:     "peer-addrs-" + pid,
									icon:    icLink,
									label:   L.NodesAddressesBtn(),
									variant: btnDefault,
									small:   true,
									onClick: a.act(func() {
										if sst.editPeerAddrID == pr.NodeID {
											sst.editPeerAddrID = ""
											sst.editPeerAddrErr = ""
											return
										}
										sst.editPeerAddrID = pr.NodeID
										sst.editPeerAddrName = pr.DisplayName
										sst.editPeerAddrErr = ""
										sst.editPeerAddrSig.Set(strings.Join(pr.EffectiveAddresses(), ", "))
									}),
								})
							}
							ui.Box().Style(s.Grow(1))
							btn(p, btnOpts{
								key:     "peer-revoke-" + pid,
								label:   L.ActionRemove(),
								variant: btnDanger,
								small:   true,
								onClick: func() {
									if a.node == nil {
										return
									}
									a.async(func() {
										_ = a.node.RevokePeer(a.ctx, pr.NodeID)
										a.later(func() { a.coverBitmaps = map[string]*ui.Bitmap{} })
									})
								},
							})
						})
					})
				}
			})

			// Mirrored per-device × per-library access matrix for the selected device.
			if selID != "" {
				a.peerPermissionsTable(selID)
			}

			// Bottom remove safety reminder matching design/Nodes.html.
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Gap(10),
			).Children(func() {
				ui.Icon(icShieldCheck).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
				ui.Text(L.NodesRevokeWarning()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
			})
		})
	})
}

// peerPermissionsTable renders the mirrored per-device × per-library sharing
// matrix for peerID using Off | Stream | Sync (desktop) or Off | On (mobile)
// plus the desktop AV1 helper toggle, calling SetPeerLibrarySyncMode.
func (a *App) peerPermissionsTable(peerID identity.NodeID) {
	p := a.pal()
	st := a.getSyncState()
	st.mu.Lock()
	states := append([]storage.SyncPeerLibraryState(nil), st.states...)
	st.mu.Unlock()

	var peerRec storage.PairedPeer
	found := false
	for _, pr := range a.peerOverview.Paired {
		if pr.NodeID == peerID {
			peerRec = pr
			found = true
			break
		}
	}
	if !found {
		return
	}
	mobile := mediagui.IsMobilePeer(peerRec)
	peerName := peerRec.DisplayName

	ui.Column().Key("nodes-perm-sec-"+string(peerID)).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(L.DevicesLibrariesFor(peerName)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
			ui.Text("· "+L.NodesPermissionsTitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			scopeTag(p, L.ScopeLibraryDevice())
			ui.Box().Style(s.Grow(1))
			btn(p, btnOpts{
				key:     "nodes-edit-in-sync",
				label:   L.SyncEditInSync(),
				variant: btnGhost,
				small:   true,
				onClick: func() { a.navigateTo(pageBackup) },
			})
		})

		rows := make([]func(), 0, len(a.libraries)+1)
		rows = append(rows, func() {
			insetRow(p,
				func() { iconTile(p, icSync, 32, "") },
				L.NodesPermUserdata(),
				L.NodesFileIDHint(),
				func() {
					toggleSwitch("pm-userdata-"+string(peerID), peerRec.CanSyncUserdata, false, func(next bool) {
						if a.node == nil {
							return
						}
						a.async(func() { _ = a.node.SetPeerUserdataPermission(a.ctx, peerID, next) })
					}).Label(L.NodesPermUserdata())
				},
			)
		})

		for _, lib := range a.libraries {
			l := lib
			lid := string(l.LibraryID)
			perm := mediagui.FindPermission(a.peerOverview.Permissions, peerID, l.LibraryID)
			mode := mediagui.EffectiveSyncMode(perm)
			ps, hasState := mediagui.FindSyncState(states, peerID, l.LibraryID)
			isPaused := hasState && ps.State == storage.SyncStatePausedWarning

			icTone := ""
			rowIcon := icFolder
			if isPaused {
				icTone = "warn"
				rowIcon = icShieldAlert
			} else if mode != storage.SyncModeOff {
				icTone = "accent"
			} else {
				rowIcon = icLock
			}

			desc := L.SyncNotShared()
			switch mode {
			case storage.SyncModeSync:
				desc = L.SyncTwoWay()
			case storage.SyncModeStream:
				if mobile {
					desc = L.SyncPhoneHint()
				} else {
					desc = L.SyncStateStreamOnly()
				}
			}

			rows = append(rows, func() {
				ui.Row().Key("pm-lib-"+lid).Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center), s.Wrap(true),
				).Children(func() {
					iconTile(p, rowIcon, 32, icTone)
					ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(l.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
							if isPaused {
								statusPill(p, "warn", L.SyncStatePausedWarning())
							}
						})
						ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(L.DlGrant()).Style(s.FontSize(fontSmall), s.TextColor(p.text))
							toggleSwitch("pm-download-"+lid, perm.CanDownload, a.node == nil, func(next bool) { a.changeDownloadGrant(peerID, l.LibraryID, next) }).Label(L.DlGrant() + " · " + l.Name)
						})
						if a.downloadGrantError == l.LibraryID {
							ui.Text(L.DlConflict()).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
						}
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.NoShrink(true)).Children(func() {
						if mobile {
							toggleSwitch("pm-mob-"+lid, mode != storage.SyncModeOff, false, func(next bool) {
								target := storage.SyncModeOff
								if next {
									target = "on"
								}
								a.setPeerSyncMode(l.LibraryID, peerID, target, "", false, false)
							}).Label(l.Name)
							return
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(L.OptHelperLabel()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
							toggleSwitch("pm-av1-"+lid, perm.CanAV1, mode == storage.SyncModeOff, func(next bool) {
								a.setPeerSyncMode(l.LibraryID, peerID, mode, perm.RemoteLibraryID, next, false)
							}).Label(L.OptHelperLabel())
						})
						segControl(p, "pm-mode-"+lid, []segOpt{
							{
								key:    "pm-off-" + lid,
								label:  L.SyncModeOff(),
								active: mode == storage.SyncModeOff,
								onClick: func() {
									if mode != storage.SyncModeOff {
										a.setPeerSyncMode(l.LibraryID, peerID, storage.SyncModeOff, "", perm.CanAV1, false)
									}
								},
							},
							{
								key:    "pm-stream-" + lid,
								label:  L.SyncModeStream(),
								active: mode == storage.SyncModeStream,
								onClick: func() {
									if mode != storage.SyncModeStream {
										a.setPeerSyncMode(l.LibraryID, peerID, storage.SyncModeStream, "", perm.CanAV1, false)
									}
								},
							},
							{
								key:    "pm-sync-" + lid,
								label:  L.SyncModeSync(),
								active: mode == storage.SyncModeSync,
								onClick: func() {
									if mode != storage.SyncModeSync {
										a.setPeerSyncMode(l.LibraryID, peerID, storage.SyncModeSync, perm.RemoteLibraryID, perm.CanAV1, false)
									}
								},
							},
						})
					})
				})
			})
		}

		insetList(p, false, rows...)
	})
}

// pairModalOverlay renders the centered Connect a Device modal dialog matching
// design/NodesPair.html, featuring a precomputed ISO/IEC 18004 QR code, 6-digit
// one-time code, expiry countdown, copyable pairing URI, LAN discovery list,
// and manual address entry.
func (a *App) pairModalOverlay() {
	c := ui.Current()
	a.region(func() any {
		type key struct {
			open   bool
			tab    int
			uri    string
			code   string
			copied bool
			err    string
			discN  int
			remote bool
			accent string
			lang   string
			hasQR  bool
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
			remote: a.remoteAccessEnabled(), accent: a.prefs.Accent,
			lang: a.effectiveLanguage(c), hasQR: a.pairQRBmp != nil && a.pairQRURI == uri,
			rev: a.rev.Get(),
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
				s.Width(600), s.MaxWidth(640), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Modal header.
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12),
				).Children(func() {
					iconTile(p, icQrCode, 34, "accent")
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(L.PairDialogTitle()).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(L.PairDialogSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					a.iconBtn("pair-close", icClose, L.WindowClose(), false, a.act(func() { a.pairOpen = false }))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

				// 3-tab switcher matching design/NodesPair.html.
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18, 0, 18), s.Align(s.Center)).Children(func() {
					segControl(p, "pair-tabs", []segOpt{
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
						s.Background(p.surface), s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Icon(icShieldCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.success), s.NoShrink(true))
						ui.Text(L.PairKeychainNote()).Style(s.FontSize(11.5), s.TextColor(p.muted), s.Grow(1))
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:     "pair-cancel",
						label:   L.PairCancel(),
						variant: btnDefault,
						onClick: a.act(func() { a.pairOpen = false }),
					})
					btn(p, btnOpts{
						key:     "pair-done",
						label:   L.PairDone(),
						variant: btnPrimary,
						onClick: a.act(func() { a.pairOpen = false }),
					})
				})
			})
		})
	})
}

func (a *App) pairShowQRTab() {
	p := a.pal()
	if !a.remoteAccessEnabled() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(12), s.Wrap(true),
		).Children(func() {
			ui.Text(L.NodesLocalCard()).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
			toggleSwitch("pair-enable-remote", false, false, func(next bool) {
				if !next || a.node == nil {
					return
				}
				a.async(func() {
					if err := a.node.SetRemoteAccess(a.ctx, true, ""); err == nil {
						a.later(func() { a.issuePairingCode() })
					}
				})
			}).Label(L.DevicesAllowConn())
		})
		return
	}
	if a.pairInvite == nil {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(L.PairCodeHint()).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
			btn(p, btnOpts{
				key:     "pair-new-code",
				icon:    icRefresh,
				label:   L.PairNewCode(),
				variant: btnPrimary,
				small:   true,
				onClick: func() { a.issuePairingCode() },
			})
		})
		return
	}

	inv := a.pairInvite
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
		// Scannable QR image on crisp light card (strictly read-only during build;
		// precomputed in issuePairingCode / ensurePairQR).
		ui.Box().Key("pair-qr-box").Style(
			s.Width(176), s.Height(176), s.Radius(12), s.NoShrink(true),
			s.Background(s.Hex("#FFFFFF")), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Justify(s.Center), s.Padding(6),
		).Children(func() {
			if a.pairQRBmp != nil && a.pairQRURI == inv.URI {
				ui.Image(a.pairQRBmp).Fit(ui.Contain).Style(s.Width(162), s.Height(162))
			} else {
				ui.Icon(icQrCode).Style(s.Width(48), s.Height(48), s.TextColor(p.faint))
			}
		})

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
			ui.Text(L.DevicesScanHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			ui.Text(codeFmt).Style(s.FontSize(28), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.accentText))
			ui.Text(L.PairExpiresIn(remStr)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
			advList := inv.PeerAddrs
			if len(advList) == 0 && inv.PeerAddr != "" {
				advList = []string{inv.PeerAddr}
			}
			if len(advList) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
					for _, ep := range advList {
						specChip(p, ep)
					}
				})
			}
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				copyLbl := L.PairCopyURI()
				if a.pairCopied {
					copyLbl = L.PairCopied()
				}
				btn(p, btnOpts{
					key:     "pair-copy-uri",
					label:   copyLbl,
					variant: btnDefault,
					small:   true,
					onClick: a.act(func() {
						mygo.Clipboard.WriteText(inv.URI)
						a.pairCopied = true
					}),
				})
				btn(p, btnOpts{
					key:     "pair-new-code",
					icon:    icRefresh,
					label:   L.PairNewCode(),
					variant: btnDefault,
					small:   true,
					onClick: func() {
						a.pairCopied = false
						a.issuePairingCode()
					},
				})
			})
			if a.node != nil {
				sst := a.getSettingsState()
				ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.PaddingTop(4)).Children(func() {
					ui.Text(L.PairAdvertiseAddrsLabel()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.TextInput(sst.pairAdvAddrsSig).Placeholder(L.PairAdvertiseAddrsPlaceholder()).Key("pair-adv-addrs").Style(s.Grow(1), s.MinWidth(0))
						btn(p, btnOpts{
							key:      "pair-adv-save",
							label:    L.ActionSave(),
							variant:  btnDefault,
							small:    true,
							disabled: sst.pairAdvBusy,
							onClick:  func() { a.savePeerAdvertiseAddrs(sst.pairAdvAddrsSig.Peek()) },
						})
					})
					ui.Text(L.PairAdvertiseAddrsHint()).Style(s.FontSize(11), s.TextColor(p.faint))
					if sst.pairAdvErr != "" {
						ui.Text(sst.pairAdvErr).Style(s.FontSize(11), s.TextColor(p.danger))
					}
				})
			}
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
		rows := make([]func(), 0, len(a.peerOverview.Discovered))
		for _, disc := range a.peerOverview.Discovered {
			dp := disc
			addr := dp.PeerAddr
			dk := string(dp.NodeID)
			if dk == "" {
				dk = addr
			}
			rows = append(rows, func() {
				insetRow(p,
					func() { iconTile(p, mobPlatformIcon(dp.Platform), 30, "") },
					dp.DisplayName,
					mobPlatformLabel(dp.Platform)+" · "+addr,
					func() {
						btn(p, btnOpts{
							key:     "disc-sel-" + dk,
							label:   L.DevicesConnectBtn(),
							variant: btnPrimary,
							small:   true,
							onClick: a.act(func() {
								a.pairJoinAddr.Set(addr)
								a.getSettingsState().pairExpectedFP = ""
								a.pairTab = 2
							}),
						})
					},
				)
			})
		}
		insetList(p, false, rows...)
	})
}

func (a *App) pairManualTab() {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.TextInput(a.pairJoinAddr).Placeholder(L.PairJoinAddr()).Key("pair-addr").Style(s.Width(s.Fill))
		ui.Text(L.PairJoinAddrHint()).Style(s.FontSize(11.5), s.TextColor(p.faint))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.pairJoinCode).Placeholder(L.PairJoinCode()).Key("pair-code").Style(s.Grow(1))
			btn(p, btnOpts{
				key:     "pair-submit",
				label:   L.PairJoinBtn(),
				variant: btnPrimary,
				onClick: func() {
					if a.node == nil {
						return
					}
					addr := a.pairJoinAddr.Peek()
					code := a.pairJoinCode.Peek()
					sst := a.getSettingsState()
					fp := sst.pairExpectedFP
					a.async(func() {
						rec, err := a.node.PairWithPeer(a.ctx, addr, code, fp)
						if err == nil {
							_, _ = a.node.SyncPeer(a.ctx, rec.NodeID)
						}
						a.later(func() {
							if err != nil {
								a.pairErr = uiErr(err)
								if uAddrs, uFP, uCode, ok := peer.ParsePairingURIAll(addr); ok {
									a.pairJoinAddr.Set(strings.Join(uAddrs, ", "))
									if uCode != "" {
										a.pairJoinCode.Set(uCode)
									}
									sst.pairExpectedFP = uFP
								}
								return
							}
							a.pairErr = ""
							sst.pairExpectedFP = ""
							a.pairOpen = false
							a.Refresh()
						})
					})
				},
			})
		})
	})
}

// relativeTimeLabel formats t as a localized relative duration string
// (just now, minutes/hours/days ago).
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

// savePeerAddresses persists a comma/semicolon/newline-separated address list
// for peerID and triggers a reachability probe (shared by desktop and mobile).
func (a *App) savePeerAddresses(peerID identity.NodeID, raw string) {
	if a.node == nil || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	parsed := storage.ParsePeerAddresses(raw)
	if len(parsed) == 0 {
		sst.editPeerAddrErr = L.NodesAddressesInvalid()
		a.changed()
		return
	}
	sst.editPeerAddrBusy = true
	sst.editPeerAddrErr = ""
	a.changed()
	a.async(func() {
		_, err := a.node.SetPeerAddresses(a.ctx, peerID, parsed)
		a.later(func() {
			sst.editPeerAddrBusy = false
			if err != nil {
				sst.editPeerAddrErr = uiErr(err)
				return
			}
			sst.editPeerAddrID = ""
			sst.editPeerAddrName = ""
			sst.editPeerAddrErr = ""
			a.Refresh()
		})
	})
}

// savePeerAdvertiseAddrs saves optional custom advertised addresses (e.g.
// Tailscale/EasyTier/DDNS) in node.json and refreshes the active pairing QR.
func (a *App) savePeerAdvertiseAddrs(raw string) {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	parsed := storage.ParsePeerAddresses(raw)
	sst.pairAdvBusy = true
	sst.pairAdvErr = ""
	a.changed()
	a.async(func() {
		saved, err := a.node.SetPeerAdvertiseAddrs(a.ctx, parsed)
		a.later(func() {
			sst.pairAdvBusy = false
			if err != nil {
				sst.pairAdvErr = uiErr(err)
				return
			}
			sst.pairAdvErr = ""
			sst.pairAdvAddrsSig.Set(strings.Join(saved, ", "))
			a.pairCopied = false
			a.issuePairingCode()
			a.Refresh()
		})
	})
}

// issuePairingCode requests a new 6-digit pairing invite and precomputes its
// QR bitmap off the UI thread before publishing both on the main thread.
func (a *App) issuePairingCode() {
	if a.node == nil {
		return
	}
	a.async(func() {
		inv, err := a.node.CreatePairingInvite(a.ctx)
		if err != nil {
			a.later(func() {
				a.pairErr = uiErr(err)
			})
			return
		}
		bmp := renderQRBitmap(inv.URI, 196)
		a.later(func() {
			a.pairErr = ""
			cp := inv
			a.pairInvite = &cp
			a.pairQRURI = cp.URI
			a.pairQRBmp = bmp
		})
	})
}
