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
	if a.node != nil {
		a.refreshDiscoveryAsync()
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
// device cards (with localized platforms and paused-warning pills), pending or
// failed sync request cards with Retry/Cancel, and a mirrored per-device ×
// per-library Stream | Sync matrix.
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
			sst := a.getSettingsState()
			syncLbl := L.SyncNowBtn()
			if sst.nodesSyncBusy {
				syncLbl = L.ActionSyncingBusy()
			}
			btn(p, btnOpts{
				key:      "nodes-sync-now",
				icon:     icRefresh,
				label:    syncLbl,
				variant:  btnDefault,
				small:    true,
				disabled: !hasPeers,
				busy:     sst.nodesSyncBusy,
				onClick:  func() { a.runNodesSyncAll() },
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
			if a.backupNotice != "" {
				a.renderToneNoticeBanner(p, "nodes-notice", a.syncNoticeTone(), a.backupNotice, a.act(func() { a.clearSyncNotice() }))
			}

			// This device card with Allow connections switch and expandable local
			// auto/manual address panel matching design/Nodes.html.
			localIcon := icMonitor
			if runtime.GOOS == "darwin" {
				localIcon = icLaptop
			}
			localDesc := L.NodesLocalCard()
			if remoteOn {
				if len(ov.LocalEndpoints) > 0 {
					addrSummary := ov.LocalEndpoints[0].Addr
					if len(ov.LocalEndpoints) > 1 {
						addrSummary += fmt.Sprintf(" (+%d)", len(ov.LocalEndpoints)-1)
					}
					localDesc += " · " + addrSummary
				} else if ov.PeerListenAddr != "" {
					localDesc += " · " + ov.PeerListenAddr
				}
			}
			localSt := a.getSettingsState()
			ui.Column().Key("nodes-local-card").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
				s.Gap(12),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Wrap(true)).Children(func() {
					tone := ""
					if remoteOn {
						tone = "ok"
					}
					iconTile(p, localIcon, 40, tone)
					ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(4)).Children(func() {
						if localSt.editingDeviceName && a.node != nil {
							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
								ui.TextInput(localSt.editDeviceName).Placeholder(L.SettingsDeviceNameHint()).Key("nodes-dev-name-in").Style(s.Width(220))
								saveLbl := L.ActionSave()
								if localSt.deviceNameBusy {
									saveLbl = L.ActionSavingBusy()
								}
								btn(p, btnOpts{
									key:     "nodes-dev-name-save",
									label:   saveLbl,
									variant: btnPrimary,
									small:   true,
									busy:    localSt.deviceNameBusy,
									onClick: func() { a.saveDeviceName(localSt.editDeviceName.Peek()) },
								})
								btn(p, btnOpts{
									key:      "nodes-dev-name-cancel",
									label:    L.ActionCancel(),
									variant:  btnDefault,
									small:    true,
									disabled: localSt.deviceNameBusy,
									onClick: a.act(func() {
										localSt.editingDeviceName = false
										localSt.deviceNameErr = ""
									}),
								})
							})
							if localSt.deviceNameErr != "" {
								ui.Text(localSt.deviceNameErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
							}
						} else {
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								ui.Text(a.machineName()).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.text))
								scopeTag(p, L.ScopeThisDevice())
								if a.node != nil {
									a.iconBtn("nodes-dev-name-edit", icPencil, L.SettingsDeviceName(), false, a.act(func() {
										localSt.editingDeviceName = true
										localSt.deviceNameErr = ""
										localSt.deviceNameNotice = ""
										localSt.editDeviceName.Set(a.machineName())
									}))
								}
							})
						}
						a.renderNodeIDInlineBadge(p, "nodes-local")
						ui.Text(localDesc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
						if a.node != nil {
							btn(p, btnOpts{
								key:     "nodes-local-addrs-btn",
								icon:    icLink,
								label:   L.NodesLocalAddrsBtn(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() {
									localSt.localAddrOpen = !localSt.localAddrOpen
									localSt.pairAdvErr = ""
									if localSt.localAddrOpen {
										localSt.pairAdvAddrsSig.Set(strings.Join(a.peerOverview.PeerAdvertiseAddrs, ", "))
									}
								}),
							})
						}
						ui.Text(L.DevicesAllowConn()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						toggleSwitch("nodes-remote-toggle", remoteOn, localSt.remoteToggleBusy, func(next bool) {
							a.toggleRemoteAccess(next, false)
						}).Label(L.DevicesAllowConn())
					})
				})

				if localSt.localAddrOpen && a.node != nil {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
					ui.Column().Key("nodes-local-addrs-panel").Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Text(L.NetDirectTitle()).Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(p.text))
						// 1. Auto-detected endpoints (read-only, proxy TUNs already excluded).
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(L.NodesLocalAutoTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text))
							ui.Box().Style(s.Grow(1))
							if remoteOn {
								refLbl := L.NodesLocalRefreshBtn()
								if localSt.localAddrRefreshBusy {
									refLbl = L.ActionRefreshingBusy()
								}
								btn(p, btnOpts{
									key:     "nodes-local-addrs-refresh",
									icon:    icRefresh,
									label:   refLbl,
									variant: btnGhost,
									small:   true,
									busy:    localSt.localAddrRefreshBusy,
									onClick: func() { a.refreshLocalEndpoints() },
								})
							}
						})
						var autoEps []peer.AdvertisedEndpoint
						for _, ep := range ov.LocalEndpoints {
							if !ep.Manual {
								autoEps = append(autoEps, ep)
							}
						}
						if !remoteOn || len(autoEps) == 0 {
							ui.Text(L.NodesLocalAutoEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.faint))
						} else {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								for i, ep := range autoEps {
									renderLocalEndpointChip(p, fmt.Sprintf("loc-auto-%d", i), ep)
								}
							})
						}

						// 2. Host-shared manual addresses (Tier 2 on peers).
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(L.NodesLocalManualTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text))
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
								ui.TextInput(localSt.pairAdvAddrsSig).Placeholder(L.PairAdvertiseAddrsPlaceholder()).Key("local-adv-addrs-in").Style(s.Grow(1), s.MinWidth(220))
								advSaveLbl := L.ActionSave()
								if localSt.pairAdvBusy {
									advSaveLbl = L.ActionSavingBusy()
								}
								btn(p, btnOpts{
									key:     "local-adv-addrs-save",
									label:   advSaveLbl,
									variant: btnPrimary,
									small:   true,
									busy:    localSt.pairAdvBusy,
									onClick: func() { a.savePeerAdvertiseAddrs(localSt.pairAdvAddrsSig.Peek()) },
								})
							})
							ui.Text(L.NodesLocalManualHint()).Style(s.FontSize(11), s.TextColor(p.faint))
							if localSt.pairAdvErr != "" {
								ui.Text(localSt.pairAdvErr).Style(s.FontSize(11), s.TextColor(p.danger))
							}
						})
					})
				}
			})

			// Unified MyGo Networking: EasyTier MyGo App Network Assistant & Built-in EasyTier Networks.
			a.renderDesktopAssistantCard(p)
			a.renderDesktopEasyTierCard(p)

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

					sst := a.getSettingsState()
					cardW := float32(322)
					if sst.editPeerAddrID == pr.NodeID {
						cardW = 460
					}
					ui.Column().Key("peer-card-"+pid).Style(
						s.Width(cardW), s.Padding(14), s.Radius(radiusCard),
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
						if peerMyGoID := pr.MyGoNodeIDFormatted(); peerMyGoID != "" {
							ui.Row().Key("peer-mygo-id-"+pid).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(L.NetNodeIDLabel()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.faint), s.NoWrap(true))
								ui.Text(peerMyGoID).Style(s.FontSize(11.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true))
							})
						}
						if effAddrs := pr.EffectiveAddresses(); len(effAddrs) > 0 {
							addrLine := effAddrs[0]
							if len(effAddrs) > 1 {
								addrLine += fmt.Sprintf(" (+%d)", len(effAddrs)-1)
							}
							tier, kind, src := pr.EndpointInfo(effAddrs[0])
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(addrLine).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
								specChip(p, endpointKindLabel(tier, kind, src))
							})
						}

						if sst.editPeerAddrID == pr.NodeID && a.node != nil {
							ui.Column().Key("peer-addr-ed-"+pid).Style(
								s.Width(s.Fill), s.Padding(10), s.Radius(radiusCtl),
								s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
							).Children(func() {
								// Section 1: Peer-shared manual (Tier 2) & auto-detected endpoints (Tier 3).
								ui.Text(L.NodesPeerSyncedTitle()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.text))
								synced := orderedPeerRemoteEndpoints(pr)
								if len(synced) == 0 {
									ui.Text(L.NodesPeerSyncedEmpty()).Style(s.FontSize(11), s.TextColor(p.faint))
								} else {
									ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
										for i, ep := range synced {
											tier := 3
											if ep.Source == storage.EndpointSourcePeerManual {
												tier = 2
											}
											badge := endpointKindLabel(tier, ep.Kind, ep.Source)
											stLabel, stColor := peerEndpointStatusText(p, pr, ep)
											ui.Column().Key(fmt.Sprintf("peer-ep-%s-%d", pid, i)).Style(
												s.Width(s.Fill), s.Padding(5, 8), s.Radius(radiusCtl),
												s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.hairline), s.Gap(3),
											).Children(func() {
												ui.Text(ep.Addr).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
												ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
													specChip(p, badge)
													ui.Box().Style(s.Grow(1))
													if stLabel != "" {
														ui.Text(stLabel).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(stColor), s.NoWrap(true))
													}
												})
											})
										}
									})
								}

								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

								// Section 2: Tier 1 manual override addresses from this device.
								ui.Text(L.NodesPeerManualTitle()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.text))
								ui.TextInput(sst.editPeerAddrSig).Placeholder(L.NodesAddressesPlaceholder()).Key("peer-addr-in-" + pid).Style(s.Width(s.Fill))
								ui.Text(L.NodesPeerManualHint()).Style(s.FontSize(11), s.TextColor(p.faint))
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
									addrSaveLbl := L.ActionSave()
									if sst.editPeerAddrBusy {
										addrSaveLbl = L.ActionSavingBusy()
									}
									btn(p, btnOpts{
										key:     "peer-addr-save-" + pid,
										label:   addrSaveLbl,
										variant: btnPrimary,
										small:   true,
										busy:    sst.editPeerAddrBusy,
										onClick: func() { a.savePeerAddresses(pr.NodeID, sst.editPeerAddrSig.Peek()) },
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
							probing := sst.probeBusy[pr.NodeID]
							probeLabel := L.NodesTestConn()
							if !pr.Online {
								probeLabel = L.DevicesReconnect()
							}
							if probing {
								probeLabel = L.ActionTestingBusy()
							}
							btn(p, btnOpts{
								key:     "peer-probe-" + pid,
								label:   probeLabel,
								variant: btnDefault,
								small:   true,
								busy:    probing,
								onClick: func() { a.probePeerWithFeedback(pr.NodeID) },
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
										sst.editPeerAddrSig.Set(strings.Join(pr.ManualAddresses, ", "))
									}),
								})
							}
							ui.Box().Style(s.Grow(1))
							btn(p, btnOpts{
								key:     "peer-revoke-" + pid,
								label:   L.ActionRemove(),
								variant: btnDanger,
								small:   true,
								onClick: func() { a.openRemovePeerModal(pr.NodeID) },
							})
						})
					})
				}
			})

			// Pending or failed sync requests so initiating Sync from Devices gives immediate Retry/Cancel visibility.
			syncSt := a.getSyncState()
			syncSt.mu.Lock()
			pendingReqs := append([]storage.SyncLibraryRequest(nil), syncSt.requests...)
			syncSt.mu.Unlock()
			a.renderSyncRequestCards(p, pendingReqs)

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
// matrix for peerID using Stream | Sync for desktop peers and automatic
// streaming status for mobile peers. Paired devices automatically receive
// streaming, personal-data sync, downloads, and desktop AV1 assistance until
// removed.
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
		autoSummary := L.DevicesAutoAccessSummary()
		if mobile {
			autoSummary = L.DevicesPhoneAutoAccess()
		}
		rows = append(rows, func() {
			insetRow(p,
				func() { iconTile(p, icShieldCheck, 32, "ok") },
				autoSummary,
				L.NodesFileIDHint(),
				nil,
			)
		})

		if len(a.libraries) == 0 && !mobile {
			rows = append(rows, func() {
				insetRow(p,
					func() { iconTile(p, icFolder, 32, "") },
					L.ScopeNoLibraries(),
					L.DevicesNoLocalLibsHint(),
					func() {
						btn(p, btnOpts{
							key:     "nodes-add-lib",
							icon:    icPlus,
							label:   L.NavAddLibrary(),
							variant: btnDefault,
							small:   true,
							onClick: a.act(func() {
								a.addingLibrary = true
								a.setupErr = ""
							}),
						})
					},
				)
			})
		}

		for _, lib := range a.libraries {
			l := lib
			lid := string(l.LibraryID)
			perm := mediagui.FindPermission(a.peerOverview.Permissions, peerID, l.LibraryID)
			mode := mediagui.EffectiveSyncMode(perm)
			ps, hasState := mediagui.FindSyncState(states, peerID, l.LibraryID)
			isPaused := hasState && ps.State == storage.SyncStatePausedWarning

			icTone := "accent"
			rowIcon := icFolder
			if isPaused {
				icTone = "warn"
				rowIcon = icShieldAlert
			}

			desc := L.SyncStateStreamOnly()
			if mode == storage.SyncModeSync {
				desc = L.SyncTwoWay()
			} else if mobile {
				desc = L.SyncPhoneHint()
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
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.NoShrink(true)).Children(func() {
						if mobile {
							if peerRec.Online {
								statusPill(p, "ok", L.SyncStateStreamOnly())
							} else {
								statusPill(p, "muted", L.SyncStateOffline())
							}
							return
						}
						segControl(p, "pm-mode-"+lid, []segOpt{
							{
								key:    "pm-stream-" + lid,
								label:  L.SyncModeStream(),
								active: mode != storage.SyncModeSync,
								onClick: func() {
									if mode == storage.SyncModeSync {
										a.openDowngradeConfirmModal(l.LibraryID, peerID)
									}
								},
							},
							{
								key:    "pm-sync-" + lid,
								label:  L.SyncModeSync(),
								active: mode == storage.SyncModeSync,
								onClick: func() {
									if mode != storage.SyncModeSync {
										a.setPeerSyncMode(l.LibraryID, peerID, storage.SyncModeSync, perm.RemoteLibraryID, true, false)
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
			open       bool
			tab        int
			uri        string
			code       string
			copied     bool
			err        string
			discN      int
			remote     bool
			accent     string
			lang       string
			hasQR      bool
			submitting bool
			codeBusy   bool
			remoteBusy bool
			advBusy    bool
			rev        uint64
		}
		uri, code := "", ""
		if a.pairInvite != nil {
			uri = a.pairInvite.URI
			code = a.pairInvite.Code
		}
		sst := a.getSettingsState()
		return key{
			open: a.pairOpen, tab: a.pairTab, uri: uri, code: code,
			copied: a.pairCopied, err: a.pairErr, discN: len(a.peerOverview.Discovered),
			remote: a.remoteAccessEnabled(), accent: a.prefs.Accent,
			lang: a.effectiveLanguage(c), hasQR: a.pairQRBmp != nil && a.pairQRURI == uri,
			submitting: sst.pairSubmitting, codeBusy: sst.pairCodeBusy,
			remoteBusy: sst.remoteToggleBusy, advBusy: sst.pairAdvBusy,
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
	sst := a.getSettingsState()
	if !a.remoteAccessEnabled() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(12), s.Wrap(true),
		).Children(func() {
			ui.Text(L.NodesLocalCard()).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
			toggleSwitch("pair-enable-remote", false, sst.remoteToggleBusy, func(next bool) {
				if !next {
					return
				}
				a.toggleRemoteAccess(true, true)
			}).Label(L.DevicesAllowConn())
		})
		return
	}
	if a.pairInvite == nil {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(L.PairCodeHint()).Style(s.FontSize(13), s.TextColor(p.muted), s.Grow(1))
			codeLbl := L.PairNewCode()
			if sst.pairCodeBusy {
				codeLbl = L.ActionRefreshingBusy()
			}
			btn(p, btnOpts{
				key:     "pair-new-code",
				icon:    icRefresh,
				label:   codeLbl,
				variant: btnPrimary,
				small:   true,
				busy:    sst.pairCodeBusy,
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
			a.renderNodeIDInlineBadge(p, "pair-qr")
			ui.Text(codeFmt).Style(s.FontSize(28), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.accentText))
			ui.Text(L.PairExpiresIn(remStr)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
			if len(inv.PeerEndpoints) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
					for i, ep := range inv.PeerEndpoints {
						renderLocalEndpointChip(p, fmt.Sprintf("pair-ep-%d", i), ep)
					}
				})
			} else {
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
				newCodeLbl := L.PairNewCode()
				if sst.pairCodeBusy {
					newCodeLbl = L.ActionRefreshingBusy()
				}
				btn(p, btnOpts{
					key:     "pair-new-code",
					icon:    icRefresh,
					label:   newCodeLbl,
					variant: btnDefault,
					small:   true,
					busy:    sst.pairCodeBusy,
					onClick: func() {
						a.pairCopied = false
						a.issuePairingCode()
					},
				})
			})
			if a.node != nil {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.PaddingTop(4)).Children(func() {
					ui.Text(L.PairAdvertiseAddrsLabel()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.TextInput(sst.pairAdvAddrsSig).Placeholder(L.PairAdvertiseAddrsPlaceholder()).Key("pair-adv-addrs").Style(s.Grow(1), s.MinWidth(0))
						advLbl := L.ActionSave()
						if sst.pairAdvBusy {
							advLbl = L.ActionSavingBusy()
						}
						btn(p, btnOpts{
							key:     "pair-adv-save",
							label:   advLbl,
							variant: btnDefault,
							small:   true,
							busy:    sst.pairAdvBusy,
							onClick: func() { a.savePeerAdvertiseAddrs(sst.pairAdvAddrsSig.Peek()) },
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
			dk := string(dp.NodeID)
			if dk == "" {
				dk = dp.MyGoNodeID
			}
			if dk == "" {
				dk = dp.PeerAddr
			}
			var subParts []string
			if src := discoveredSourceLabel(dp); src != "" {
				subParts = append(subParts, src)
			}
			if nid := identity.FormatMyGoNodeID(dp.MyGoNodeID); nid != "" {
				subParts = append(subParts, nid)
			}
			if pl := mobPlatformLabel(dp.Platform); pl != "" {
				subParts = append(subParts, pl)
			}
			if dp.PeerAddr != "" {
				subParts = append(subParts, dp.PeerAddr)
			}
			rows = append(rows, func() {
				insetRow(p,
					func() { iconTile(p, mobPlatformIcon(dp.Platform), 30, "") },
					dp.DisplayName,
					strings.Join(subParts, " · "),
					func() {
						btn(p, btnOpts{
							key:     "disc-sel-" + dk,
							label:   L.DevicesConnectBtn(),
							variant: btnPrimary,
							small:   true,
							onClick: func() { a.pairFromDiscoveredPeer(dp, false) },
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
	sst := a.getSettingsState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.TextInput(a.pairJoinAddr).Placeholder(L.NetPairNodeIDPlaceholder()).Key("pair-addr").Disabled(sst.pairSubmitting).Style(s.Width(s.Fill))
		ui.Text(L.NetPairNodeIDHint()).Style(s.FontSize(11.5), s.TextColor(p.faint))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.pairJoinCode).Placeholder(L.PairJoinCode()).Key("pair-code").Disabled(sst.pairSubmitting).Style(s.Grow(1))
			joinLbl := L.PairJoinBtn()
			if sst.pairSubmitting {
				joinLbl = L.ActionConnectingBusy()
			}
			btn(p, btnOpts{
				key:     "pair-submit",
				label:   joinLbl,
				variant: btnPrimary,
				busy:    sst.pairSubmitting,
				onClick: func() {
					if a.node == nil || sst.pairSubmitting {
						return
					}
					addr := a.pairJoinAddr.Peek()
					code := a.pairJoinCode.Peek()
					fp := sst.pairExpectedFP
					sst.pairSubmitting = true
					a.pairErr = ""
					a.changed()
					a.async(func() {
						rec, err := a.node.PairWithPeer(a.ctx, addr, code, fp)
						if err == nil {
							_, _ = a.node.SyncPeer(a.ctx, rec.NodeID)
						}
						a.later(func() {
							sst.pairSubmitting = false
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
							name := strings.TrimSpace(rec.DisplayName)
							if name == "" {
								name = L.ScopeAnotherDevice()
							}
							a.setSyncNotice("ok", L.NodesPairedSuccessNotice(name))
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

// endpointKindLabel returns the localized short network/tier badge for a peer endpoint.
func endpointKindLabel(tier int, kind, source string) string {
	if tier == 1 || source == storage.EndpointSourceLocalManual {
		return L.AddrKindManual()
	}
	if tier == 2 || source == storage.EndpointSourcePeerManual {
		return L.AddrKindPeerManual()
	}
	if source == storage.EndpointSourceBridge {
		return L.AddrKindAssistant()
	}
	switch kind {
	case storage.EndpointKindLAN:
		return L.AddrKindLAN()
	case storage.EndpointKindMDNS:
		return L.AddrKindMDNS()
	case storage.EndpointKindTailscale:
		return L.AddrKindTailscale()
	case storage.EndpointKindEasyTier:
		return L.AddrKindEasyTier()
	case storage.EndpointKindMesh:
		return L.AddrKindMesh()
	case storage.EndpointKindWAN:
		return L.AddrKindWAN()
	default:
		return L.AddrKindManual()
	}
}

func localEndpointKindLabel(ep peer.AdvertisedEndpoint) string {
	if ep.Manual {
		return L.AddrKindManual()
	}
	return endpointKindLabel(3, ep.Kind, storage.EndpointSourcePeerAuto)
}

func renderLocalEndpointChip(p *palette, key string, ep peer.AdvertisedEndpoint) {
	ui.Row().Key(key).Style(
		s.Padding(3, 8), s.Radius(radiusCtl), s.Align(s.Center), s.Gap(6),
		s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Text(ep.Addr).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.text))
		ui.Text(localEndpointKindLabel(ep)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(p.accentText))
	})
}

func orderedPeerRemoteEndpoints(pr storage.PairedPeer) []storage.PeerEndpoint {
	var t2, t3 []storage.PeerEndpoint
	for _, ep := range pr.RemoteEndpoints {
		if ep.Source == storage.EndpointSourcePeerManual {
			t2 = append(t2, ep)
		} else {
			t3 = append(t3, ep)
		}
	}
	return append(t2, t3...)
}

func peerEndpointStatusText(p *palette, pr storage.PairedPeer, ep storage.PeerEndpoint) (string, s.Color) {
	if pr.Online && strings.EqualFold(storage.NormalizePeerAddress(pr.Address), storage.NormalizePeerAddress(ep.Addr)) {
		rtt := ep.RTTMs
		if rtt <= 0 {
			rtt = pr.LastRTTMs
		}
		if rtt > 0 {
			return fmt.Sprintf("%s · %d ms", L.AddrStatusActive(), rtt), p.success
		}
		return L.AddrStatusActive(), p.success
	}
	if ep.Reachable {
		if ep.RTTMs > 0 {
			return fmt.Sprintf("%s · %d ms", L.AddrStatusReachable(), ep.RTTMs), p.success
		}
		return L.AddrStatusReachable(), p.success
	}
	if ep.LastVerifiedAt > 0 {
		return L.AddrStatusUnreachable(), p.faint
	}
	return "", p.faint
}

// refreshLocalEndpoints invalidates the local interface/domain cache and
// re-detects valid LAN, mDNS, Tailscale, EasyTier, and WAN endpoints.
func (a *App) refreshLocalEndpoints() {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.localAddrRefreshBusy {
		return
	}
	sst.localAddrRefreshBusy = true
	a.changed()
	a.async(func() {
		eps := a.node.RefreshLocalEndpoints()
		autoCount := 0
		for _, ep := range eps {
			if !ep.Manual {
				autoCount++
			}
		}
		a.later(func() {
			sst.localAddrRefreshBusy = false
			tone := "ok"
			if autoCount == 0 {
				tone = "warn"
			}
			a.setSyncNotice(tone, L.NodesLocalRefreshedNotice(autoCount))
			a.Refresh()
		})
	})
}

// savePeerAddresses persists Tier 1 local manual override addresses for peerID
// without modifying peer-shared or auto-detected endpoints, then probes under
// Tier 1 > Tier 2 > Tier 3 precedence (shared by desktop and mobile).
func (a *App) savePeerAddresses(peerID identity.NodeID, raw string) {
	if a.node == nil || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.editPeerAddrBusy {
		return
	}
	trimmed := strings.TrimSpace(raw)
	parsed := storage.ParsePeerAddresses(trimmed)
	if trimmed != "" && len(parsed) == 0 {
		sst.editPeerAddrErr = L.NodesAddressesInvalid()
		a.changed()
		return
	}
	if trimmed == "" {
		hasRemote := false
		for _, pr := range a.peerOverview.Paired {
			if pr.NodeID == peerID && len(pr.RemoteEndpoints) > 0 {
				hasRemote = true
				break
			}
		}
		if !hasRemote {
			sst.editPeerAddrErr = L.NodesAddressesInvalid()
			a.changed()
			return
		}
	}
	peerName := a.peerNameByID(peerID)
	sst.editPeerAddrBusy = true
	sst.editPeerAddrErr = ""
	a.changed()
	a.async(func() {
		updated, err := a.node.SetPeerManualAddresses(a.ctx, peerID, parsed)
		a.later(func() {
			sst.editPeerAddrBusy = false
			if err != nil {
				sst.editPeerAddrErr = uiErr(err)
				return
			}
			sst.editPeerAddrID = ""
			sst.editPeerAddrName = ""
			sst.editPeerAddrErr = ""
			name := strings.TrimSpace(updated.DisplayName)
			if name == "" {
				name = peerName
			}
			var tone, notice string
			if updated.Online {
				tone = "ok"
				notice = L.NodesPeerAddrSavedOnline(name, updated.LastRTTMs)
			} else {
				tone = "warn"
				notice = L.NodesPeerAddrSavedOffline(name)
			}
			a.setSyncNotice(tone, notice)
			if a.mobile != nil {
				a.mobile.nodesNotice = notice
				a.mobile.nodesNoticeTone = tone
			}
			a.Refresh()
		})
	})
}

// savePeerAdvertiseAddrs saves optional host-shared manual addresses (e.g.
// DDNS, Tailscale, EasyTier) in node.json, pushes them to online paired peers,
// and refreshes the active pairing QR when the pairing dialog is open.
func (a *App) savePeerAdvertiseAddrs(raw string) {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.pairAdvBusy {
		return
	}
	trimmed := strings.TrimSpace(raw)
	parsed := storage.ParsePeerAddresses(trimmed)
	if trimmed != "" && len(parsed) == 0 {
		sst.pairAdvErr = L.NodesAddressesInvalid()
		a.changed()
		return
	}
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
			if len(saved) > 0 {
				a.setSyncNotice("ok", L.NodesLocalManualSavedNotice())
			} else {
				a.setSyncNotice("ok", L.NodesLocalManualClearedNotice())
			}
			if a.pairOpen && a.remoteAccessEnabled() {
				a.issuePairingCode()
			}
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
	sst := a.getSettingsState()
	if sst.pairCodeBusy {
		return
	}
	sst.pairCodeBusy = true
	a.changed()
	a.async(func() {
		inv, err := a.node.CreatePairingInvite(a.ctx)
		if err != nil {
			a.later(func() {
				sst.pairCodeBusy = false
				a.pairErr = uiErr(err)
			})
			return
		}
		bmp := renderQRBitmap(inv.URI, 196)
		a.later(func() {
			sst.pairCodeBusy = false
			a.pairErr = ""
			cp := inv
			a.pairInvite = &cp
			a.pairQRURI = cp.URI
			a.pairQRBmp = bmp
		})
	})
}

// toggleRemoteAccess enables or disables incoming peer connections with busy
// guarding and explicit error feedback.
func (a *App) toggleRemoteAccess(enabled, issueCodeOnSuccess bool) {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.remoteToggleBusy {
		return
	}
	sst.remoteToggleBusy = true
	a.changed()
	a.async(func() {
		err := a.node.SetRemoteAccess(a.ctx, enabled, "")
		a.later(func() {
			sst.remoteToggleBusy = false
			if err != nil {
				msg := uiErr(err)
				if issueCodeOnSuccess {
					a.pairErr = msg
				} else {
					a.setSyncNotice("danger", msg)
				}
				return
			}
			if issueCodeOnSuccess && enabled {
				a.pairErr = ""
				a.issuePairingCode()
			}
			a.Refresh()
		})
	})
}

// runNodesSyncAll triggers a full SyncAllNow pass from the Devices header
// (catalog + symmetric library sync + userdata) with busy and result feedback.
func (a *App) runNodesSyncAll() {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.nodesSyncBusy {
		return
	}
	sst.nodesSyncBusy = true
	a.changed()
	a.async(func() {
		sum, err := a.node.SyncAllNow(a.ctx)
		a.later(func() {
			sst.nodesSyncBusy = false
			a.clearMissingCovers()
			switch {
			case err != nil:
				a.setSyncErrorNotice(uiErr(err))
			case sum.SyncErr != nil:
				a.setSyncErrorNotice(uiErr(sum.SyncErr))
			case sum.PeersSynced == 0 && sum.PeersOffline > 0:
				a.setSyncNotice("warn", L.NodesSyncAllOfflineNotice())
			case sum.PeersOffline > 0:
				a.setSyncNotice("warn", L.NodesSyncPartialNotice(sum.PeersSynced, sum.PeersOffline))
			case sum.PeersSynced > 0:
				a.setSyncNotice("ok", L.NodesSyncCompleteNotice(sum.PeersSynced))
			}
			a.Refresh()
		})
	})
}

// probePeerWithFeedback runs ProbePeer for peerID with per-card busy state and
// explicit reachability/latency or error feedback.
func (a *App) probePeerWithFeedback(peerID identity.NodeID) {
	if a.node == nil || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.probeBusy[peerID] {
		return
	}
	peerName := a.peerNameByID(peerID)
	sst.probeBusy[peerID] = true
	a.changed()
	a.async(func() {
		rtt, err := a.node.ProbePeer(a.ctx, peerID)
		var addr string
		if err == nil {
			if rec, gerr := a.node.Store().GetPairedPeer(a.ctx, peerID); gerr == nil {
				addr = rec.Address
				if strings.TrimSpace(rec.DisplayName) != "" {
					peerName = rec.DisplayName
				}
			}
		}
		a.later(func() {
			delete(sst.probeBusy, peerID)
			if err != nil {
				a.setSyncNotice("danger", L.NodesProbeOfflineNotice(peerName, uiErr(err)))
			} else {
				a.setSyncNotice("ok", L.NodesProbeOnlineNotice(peerName, rtt, addr))
			}
			a.Refresh()
		})
	})
}

func (a *App) removePeerOpen() bool {
	return a.getSettingsState().removePeerID != ""
}

func (a *App) openRemovePeerModal(peerID identity.NodeID) {
	if peerID == "" {
		return
	}
	sst := a.getSettingsState()
	sst.removePeerID = peerID
	sst.removePeerConfirmed = false
	sst.removePeerBusy = false
	sst.removePeerDowngradeBusy = false
	a.changed()
}

func (a *App) closeRemovePeerModal() {
	sst := a.getSettingsState()
	if sst.removePeerBusy || sst.removePeerDowngradeBusy {
		return
	}
	sst.removePeerID = ""
	sst.removePeerConfirmed = false
	a.changed()
}

func (a *App) confirmRemovePeer(peerID identity.NodeID, peerName string) {
	if a.node == nil || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.removePeerBusy || sst.removePeerDowngradeBusy {
		return
	}
	sst.removePeerBusy = true
	a.changed()
	a.async(func() {
		err := a.node.RevokePeer(a.ctx, peerID)
		a.later(func() {
			sst.removePeerBusy = false
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
				return
			}
			sst.removePeerID = ""
			sst.removePeerConfirmed = false
			if sst.editPeerAddrID == peerID {
				sst.editPeerAddrID = ""
				sst.editPeerAddrName = ""
				sst.editPeerAddrErr = ""
			}
			a.coverBitmaps = map[string]*ui.Bitmap{}
			a.setSyncNotice("ok", L.NodesRemovedNotice(peerName))
			a.Refresh()
		})
	})
}

func (a *App) downgradePeerAllSyncToStream(peerID identity.NodeID, peerName string) {
	if a.node == nil || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.removePeerBusy || sst.removePeerDowngradeBusy {
		return
	}
	sst.removePeerDowngradeBusy = true
	a.changed()
	a.async(func() {
		cnt, err := a.node.DowngradePeerAllSyncToStream(a.ctx, peerID)
		a.later(func() {
			sst.removePeerDowngradeBusy = false
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
				return
			}
			sst.removePeerID = ""
			sst.removePeerConfirmed = false
			if cnt > 0 {
				a.setSyncNotice("ok", L.NodesRemoveDowngradeDone(cnt, peerName))
			}
			a.Refresh()
		})
	})
}

func (a *App) downgradeConfirmOpen() bool {
	sst := a.getSettingsState()
	return sst.downgradeLibID != "" && sst.downgradePeerID != ""
}

func (a *App) openDowngradeConfirmModal(libID identity.LibraryID, peerID identity.NodeID) {
	if libID == "" || peerID == "" {
		return
	}
	sst := a.getSettingsState()
	sst.downgradeLibID = libID
	sst.downgradePeerID = peerID
	sst.downgradeBusy = false
	a.changed()
}

func (a *App) closeDowngradeConfirmModal() {
	sst := a.getSettingsState()
	if sst.downgradeBusy {
		return
	}
	sst.downgradeLibID = ""
	sst.downgradePeerID = ""
	a.changed()
}

func (a *App) confirmDowngradeSyncToStream() {
	sst := a.getSettingsState()
	libID, peerID := sst.downgradeLibID, sst.downgradePeerID
	if a.node == nil || libID == "" || peerID == "" || sst.downgradeBusy {
		return
	}
	libName := a.libraryNameByID(libID)
	if libName == "" {
		libName = L.NavLibrary()
	}
	peerName := a.peerNameByID(peerID)
	sst.downgradeBusy = true
	a.changed()
	a.async(func() {
		_, err := a.node.SetPeerLibrarySyncMode(a.ctx, libID, peerID, storage.SyncModeStream, "", true)
		a.later(func() {
			sst.downgradeBusy = false
			sst.downgradeLibID = ""
			sst.downgradePeerID = ""
			if err != nil {
				a.setSyncNotice("danger", uiErr(err))
			} else {
				a.setSyncNotice("ok", L.SyncDowngradedNotice(libName, peerName))
			}
			a.Refresh()
		})
	})
}

// removePeerModalOverlay renders the tiered Remove Device confirmation modal.
// For computer peers with active two-way Sync libraries (or active transfers),
// it lists every affected library, offers a safe "Switch all to Stream only"
// alternative, and requires an explicit confirmation checkbox before unlocking
// permanent removal.
func (a *App) removePeerModalOverlay() {
	c := ui.Current()
	a.region(func() any {
		sst := a.getSettingsState()
		type key struct {
			peerID    identity.NodeID
			confirmed bool
			busy      bool
			dgBusy    bool
			accent    string
			lang      string
			rev       uint64
		}
		return key{
			peerID:    sst.removePeerID,
			confirmed: sst.removePeerConfirmed,
			busy:      sst.removePeerBusy,
			dgBusy:    sst.removePeerDowngradeBusy,
			accent:    a.prefs.Accent,
			lang:      a.effectiveLanguage(c),
			rev:       a.rev.Get(),
		}
	}, func() {
		sst := a.getSettingsState()
		if sst.removePeerID == "" {
			return
		}
		var peerRec *storage.PairedPeer
		for i := range a.peerOverview.Paired {
			if a.peerOverview.Paired[i].NodeID == sst.removePeerID {
				peerRec = &a.peerOverview.Paired[i]
				break
			}
		}
		if peerRec == nil {
			return
		}
		peerID := peerRec.NodeID
		peerName := peerRec.DisplayName

		var affectedLibs []storage.Library
		for _, lib := range a.libraries {
			perm := mediagui.FindPermission(a.peerOverview.Permissions, peerID, lib.LibraryID)
			if mediagui.EffectiveSyncMode(perm) == storage.SyncModeSync {
				affectedLibs = append(affectedLibs, lib)
			}
		}
		transfers := a.syncTransfersSnapshot()
		transferByLib := map[identity.LibraryID]bool{}
		hasActiveTransfer := false
		for _, tr := range transfers {
			if tr.PeerNodeID == peerID {
				hasActiveTransfer = true
				transferByLib[tr.LibraryID] = true
			}
		}
		hasSynced := len(affectedLibs) > 0 || hasActiveTransfer

		p := a.pal()
		iconTone := "warn"
		if hasSynced {
			iconTone = "danger"
		}
		anyBusy := sst.removePeerBusy || sst.removePeerDowngradeBusy

		ui.Box().Key("remove-peer-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
		).Children(func() {
			ui.Column().Key("remove-peer-modal").Style(
				s.Width(520), s.MaxWidth(560), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				// Header.
				ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
					iconTile(p, icShieldAlert, 34, iconTone)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(L.NodesRemoveTitle(peerName)).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(mobPlatformLabel(peerRec.Platform)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					a.iconBtn("rm-peer-close", icClose, L.WindowClose(), anyBusy, func() { a.closeRemovePeerModal() })
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))

				// Body.
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(14)).Children(func() {
					if !hasSynced {
						ui.Text(L.NodesRemoveSubtitleSimple(peerName)).Style(s.FontSize(13), s.TextColor(p.muted))
					} else {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
							s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
							s.Align(s.Start), s.Gap(10),
						).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(p.danger), s.NoShrink(true))
							ui.Text(L.NodesRemoveSubtitleSynced(peerName)).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1))
						})

						if len(affectedLibs) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.Text(L.NodesRemoveAffectedTitle(len(affectedLibs))).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
								rows := make([]func(), 0, len(affectedLibs))
								for _, lib := range affectedLibs {
									l := lib
									activeXfer := transferByLib[l.LibraryID]
									rows = append(rows, func() {
										insetRow(p,
											func() { iconTile(p, icFolder, 28, "accent") },
											l.Name,
											L.SyncTwoWay(),
											func() {
												if activeXfer {
													statusPill(p, "sync", L.NodesRemoveActiveTransferNote())
												}
											},
										)
									})
								}
								insetList(p, false, rows...)
							})
						}

						// Non-destructive alternative: switch all to Stream only.
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
							s.Align(s.Center), s.Gap(10), s.Wrap(true),
						).Children(func() {
							dgLbl := L.NodesRemoveDowngradeBtn()
							if sst.removePeerDowngradeBusy {
								dgLbl = L.NodesRemoveDowngradeBusy()
							}
							btn(p, btnOpts{
								key:      "rm-peer-downgrade",
								icon:     icSwitch,
								label:    dgLbl,
								variant:  btnDefault,
								wide:     true,
								disabled: sst.removePeerBusy,
								busy:     sst.removePeerDowngradeBusy,
								onClick:  func() { a.downgradePeerAllSyncToStream(peerID, peerName) },
							})
						})

						// Explicit acknowledgement checkbox required before permanent removal.
						chkCount := len(affectedLibs)
						if chkCount == 0 {
							chkCount = 1
						}
						chkLabel := L.NodesRemoveConfirmCheck(chkCount, peerName)
						ui.ButtonBase().Key("rm-peer-check-row").Label(chkLabel).Disabled(anyBusy).Style(
							s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
							s.Background(p.surface), s.Hover(s.Background(p.hover)),
						).OnClick(a.act(func() {
							if !anyBusy {
								sst.removePeerConfirmed = !sst.removePeerConfirmed
							}
						})).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
								renderCheckBoxGlyph(p, "rm-peer-check", chkLabel, sst.removePeerConfirmed, anyBusy, a.act(func() {
									if !anyBusy {
										sst.removePeerConfirmed = !sst.removePeerConfirmed
									}
								}))
								ui.Text(chkLabel).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
							})
						})
					}
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:      "rm-peer-cancel",
						label:    L.ActionCancel(),
						variant:  btnDefault,
						disabled: anyBusy,
						onClick:  func() { a.closeRemovePeerModal() },
					})
					confirmLbl := L.NodesRemoveConfirmBtn()
					if hasSynced {
						confirmLbl = L.NodesRemoveConfirmBtnDanger()
					}
					if sst.removePeerBusy {
						confirmLbl = L.NodesRemovingBusy()
					}
					confirmDisabled := sst.removePeerDowngradeBusy || (hasSynced && !sst.removePeerConfirmed)
					btn(p, btnOpts{
						key:      "rm-peer-confirm",
						icon:     icTrash,
						label:    confirmLbl,
						variant:  btnDanger,
						disabled: confirmDisabled,
						busy:     sst.removePeerBusy,
						onClick:  func() { a.confirmRemovePeer(peerID, peerName) },
					})
				})
			})
		})
	})
}

// downgradeConfirmModalOverlay renders a lightweight confirmation dialog before
// downgrading a two-way synced library back to Stream only so accidental clicks
// do not unexpectedly unlink both computers.
func (a *App) downgradeConfirmModalOverlay() {
	c := ui.Current()
	a.region(func() any {
		sst := a.getSettingsState()
		type key struct {
			libID  identity.LibraryID
			peerID identity.NodeID
			busy   bool
			accent string
			lang   string
			rev    uint64
		}
		return key{
			libID:  sst.downgradeLibID,
			peerID: sst.downgradePeerID,
			busy:   sst.downgradeBusy,
			accent: a.prefs.Accent,
			lang:   a.effectiveLanguage(c),
			rev:    a.rev.Get(),
		}
	}, func() {
		sst := a.getSettingsState()
		if sst.downgradeLibID == "" || sst.downgradePeerID == "" {
			return
		}
		libName := a.libraryNameByID(sst.downgradeLibID)
		if libName == "" {
			libName = L.NavLibrary()
		}
		peerName := a.peerNameByID(sst.downgradePeerID)
		p := a.pal()

		ui.Box().Key("downgrade-sync-scrim").Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
		).Children(func() {
			ui.Column().Key("downgrade-sync-modal").Style(
				s.Width(460), s.MaxWidth(500), s.Radius(radiusDlg), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
					iconTile(p, icSwitch, 32, "warn")
					ui.Text(L.SyncDowngradeConfirmTitle(libName)).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
					a.iconBtn("dg-sync-close", icClose, L.WindowClose(), sst.downgradeBusy, func() { a.closeDowngradeConfirmModal() })
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(10)).Children(func() {
					ui.Text(L.SyncDowngradeConfirmBody(libName, peerName)).Style(s.FontSize(13), s.TextColor(p.muted))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:      "dg-sync-cancel",
						label:    L.ActionCancel(),
						variant:  btnDefault,
						disabled: sst.downgradeBusy,
						onClick:  func() { a.closeDowngradeConfirmModal() },
					})
					confirmLbl := L.SyncDowngradeConfirmBtn()
					if sst.downgradeBusy {
						confirmLbl = L.NodesRemoveDowngradeBusy()
					}
					btn(p, btnOpts{
						key:     "dg-sync-confirm",
						label:   confirmLbl,
						variant: btnPrimary,
						busy:    sst.downgradeBusy,
						onClick: func() { a.confirmDowngradeSyncToStream() },
					})
				})
			})
		})
	})
}
