package gui

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// mobNetworkSig hashes live network status, local unified 4x4 NodeID, EasyTier
// MyGo assistant state/networks, built-in EasyTier core & profiles, and local
// endpoints so Android Devices views refresh immediately on NodeID convergence,
// bridge events, or standalone profile state transitions.
func (a *App) mobNetworkSig() uint64 {
	h := fnv.New64a()
	mobHashStr(h, a.mygoNodeIDFormatted())
	sst := a.getSettingsState()
	mobHashBool(h, sst.nodeIDCopied)
	mobHashStr(h, sst.copiedPeerNodeID)
	mobHashBool(h, sst.assistantToggleBusy)
	mobHashBool(h, sst.etFormOpen)
	mobHashStr(h, sst.etEditID)
	mobHashInt(h, int64(len(sst.etToggleBusy)))
	mobHashInt(h, int64(len(sst.etDeleteBusy)))
	mobHashBool(h, a.networkStatus.Suspended)

	as := a.networkStatus.Assistant
	mobHashBool(h, as.Enabled)
	mobHashBool(h, as.Connected)
	mobHashBool(h, as.AndroidUserspaceMode)
	mobHashBool(h, as.ServiceRegistered)
	mobHashBool(h, as.ActiveLease)
	mobHashStr(h, as.Dataplane)
	mobHashStr(h, as.LastError)
	mobHashInt(h, int64(as.SharedNetworkCount))
	mobHashInt(h, int64(as.PeerCount))
	for _, n := range as.Networks {
		mobHashStr(h, n.ID)
		mobHashStr(h, n.Kind)
		mobHashStr(h, n.Name)
		mobHashBool(h, n.Connected)
		mobHashStr(h, n.SelfIPv4)
		mobHashStr(h, n.MagicDNSDomain)
		mobHashStr(h, n.ScopedDomain)
		mobHashInt(h, int64(n.PeerCount))
	}

	cs := a.networkStatus.EasyTierCore
	mobHashBool(h, cs.Supported)
	mobHashBool(h, cs.Bundled)
	mobHashBool(h, cs.Installed)
	mobHashStr(h, cs.Version)
	mobHashBool(h, cs.Downloading)
	mobHashInt(h, cs.DownloadedBytes)
	mobHashInt(h, cs.TotalBytes)
	mobHashStr(h, cs.LastError)

	for _, pr := range a.networkStatus.EasyTierProfiles {
		mobHashStr(h, pr.ID)
		mobHashStr(h, pr.Name)
		mobHashStr(h, pr.State)
		mobHashBool(h, pr.Enabled)
		mobHashBool(h, pr.HasSecret)
		mobHashBool(h, pr.DelegatedToAssistant)
		mobHashBool(h, pr.DebouncePending)
		mobHashStr(h, pr.VirtualIPv4)
		mobHashStr(h, pr.VirtualDomain)
		mobHashInt(h, int64(pr.PeerCount))
		mobHashStr(h, pr.LastError)
		for _, pURL := range pr.Peers {
			mobHashStr(h, pURL)
		}
	}

	if len(a.networkStatus.DiscoveredByNetwork) > 0 {
		netKeys := make([]string, 0, len(a.networkStatus.DiscoveredByNetwork))
		for k := range a.networkStatus.DiscoveredByNetwork {
			netKeys = append(netKeys, k)
		}
		sort.Strings(netKeys)
		for _, k := range netKeys {
			mobHashStr(h, k)
			for _, dp := range a.networkStatus.DiscoveredByNetwork[k] {
				mobHashStr(h, string(dp.NodeID))
				mobHashStr(h, dp.MyGoNodeID)
				mobHashStr(h, dp.DisplayName)
				mobHashStr(h, dp.PeerAddr)
				mobHashStr(h, dp.Source)
				mobHashStr(h, dp.NetworkName)
			}
		}
	}

	for _, ep := range a.peerOverview.LocalEndpoints {
		mobHashStr(h, ep.Addr)
		mobHashStr(h, ep.Kind)
		mobHashBool(h, ep.Manual)
	}
	return h.Sum64()
}

func mobStatusColors(mc mobileColors, tone string) (bg, fg s.Color) {
	switch tone {
	case "ok":
		return mc.Success.Alpha(0.16), mc.Success
	case "accent":
		return mc.PrimaryContainer, mc.OnPrimaryContainer
	case "sync":
		return mc.SecondaryContainer, mc.OnSecondaryContainer
	case "warn":
		return mc.Warning.Alpha(0.18), mc.Warning
	case "danger":
		return mc.ErrorContainer, mc.OnErrorContainer
	default:
		return mc.SurfaceContainerHigh, mc.OnSurfaceVariant
	}
}

// mobileAssistantAndOverlaySection renders the unified 3-way Material 3
// networking section on Android Devices:
//  1. EasyTier MyGo App Network Assistant card (master switch, live status,
//     non-VPN coexistence badge, shared EasyTier & Tailscale networks).
//  2. Built-in EasyTier Networks card (bundled libeasytier_ffi.so status,
//     full Add/Edit/Toggle/Delete CRUD, "Managed by EasyTier MyGo" badge)
//     with a sibling IME-safe ui.Show form so Android focus never drops.
//  3. Direct addresses & LAN discovery chips (Channel 3 coexistence).
func (a *App) mobileAssistantAndOverlaySection(mc mobileColors) {
	// 1. EasyTier MyGo App Network Assistant + Built-in EasyTier status & profile list.
	a.region(func() any { return a.mobNetworkSig() }, func() {
		a.mobileAssistantCard(mc)
		a.mobileBuiltInEasyTierCard(mc)
	})

	// 2. Separate IME-safe Add/Edit EasyTier profile form outside mobNetworkSig
	// so live background refreshes never unmount active Android text fields.
	a.mobileEasyTierProfileForm(mc)

	// 3. Direct addresses & LAN discovery chips (Channel 3 read-only view when available).
	a.region(func() any { return a.mobNetworkSig() }, func() {
		a.mobileDirectAddrsCard(mc)
	})
}

func (a *App) mobileAssistantCard(mc mobileColors) {
	as := a.networkStatus.Assistant
	stTone, stLabel := assistantStatusBadge(as)
	pillBg, pillFg := mobStatusColors(mc, stTone)

	m3Card(mc, "mob-assistant-card").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(
				s.Width(38), s.Height(38), s.Radius(12), s.NoShrink(true),
				s.Background(pillBg), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icGlobe).Style(s.Width(19), s.Height(19), s.TextColor(pillFg))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(L.NetAssistantTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(stLabel).Style(
						s.FontSize(11), s.FontWeight(600), s.TextColor(pillFg),
						s.Background(pillBg), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoWrap(true),
					)
					if as.AndroidUserspaceMode {
						ui.Text(L.NetAssistantCoexistBadge()).Key("mob-coexist-badge").Style(
							s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnPrimaryContainer),
							s.Background(mc.PrimaryContainer), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoWrap(true),
						)
					}
				})
			})
			m3Switch("mob-assistant-sw", func() bool {
				a.rev.Get()
				return a.networkStatus.Assistant.Enabled
			}, L.NetAssistantTitle(), func(next bool) {
				a.toggleAppAssistant(next)
			})
		})

		desc := L.NetAssistantDesc()
		if as.AndroidUserspaceMode {
			desc = L.NetAssistantCoexistHint()
		} else if as.Enabled && !as.Connected {
			desc = L.NetAssistantNotDetectedHint()
		}
		ui.Text(desc).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))

		if errMsg := strings.TrimSpace(storage.RedactLog(as.LastError)); errMsg != "" && as.Enabled && !as.Connected {
			ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(mc.Warning))
		}

		if as.Enabled && as.Connected {
			if len(as.Networks) == 0 {
				ui.Text(L.NetAssistantSharedEmpty()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
			} else {
				ui.Text(L.NetAssistantSharedNetworksTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface))
				for i, netRec := range as.Networks {
					n := netRec
					netName := strings.TrimSpace(n.Name)
					if netName == "" {
						netName = n.ID
					}
					var subParts []string
					if n.SelfIPv4 != "" {
						subParts = append(subParts, n.SelfIPv4)
					}
					if n.MagicDNSDomain != "" {
						subParts = append(subParts, n.MagicDNSDomain)
					} else if n.ScopedDomain != "" {
						subParts = append(subParts, n.ScopedDomain)
					}
					if n.PeerCount > 0 {
						subParts = append(subParts, L.NetAssistantPeersCount(n.PeerCount))
					}
					dotCol := mc.Outline
					if n.Connected {
						dotCol = mc.Success
					}
					discPeers := discoveredPeersForNetwork(a.networkStatus, n.Name, n.ID)
					ui.Column().Key(fmt.Sprintf("mob-ast-net-%d-%s", i, n.ID)).Style(
						s.Width(s.Fill), s.Padding(8, 12), s.Gap(8),
						s.Radius(14), s.Background(mc.SurfaceContainer),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(netName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
								if len(subParts) > 0 {
									ui.Text(strings.Join(subParts, " · ")).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"))
								}
							})
							ui.Text(assistantNetworkKindLabel(n.Kind)).Style(
								s.FontSize(10.5), s.FontWeight(600), s.TextColor(mc.OnSecondaryContainer),
								s.Background(mc.SecondaryContainer), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoShrink(true),
							)
						})
						if len(discPeers) > 0 {
							a.renderMobileDiscoveredPeerRows(mc, fmt.Sprintf("mob-ast-%d", i), discPeers)
						}
					})
				}
			}
		}
	})
}

func (a *App) mobileBuiltInEasyTierCard(mc mobileColors) {
	cs := a.networkStatus.EasyTierCore
	profs := a.networkStatus.EasyTierProfiles
	sst := a.getSettingsState()

	coreTone, coreLbl := easyTierCoreBadgeFor(cs, cs.Bundled || cs.Installed)
	coreBg, coreFg := mobStatusColors(mc, coreTone)

	m3Card(mc, "mob-easytier-card").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(
				s.Width(38), s.Height(38), s.Radius(12), s.NoShrink(true),
				s.Background(coreBg), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icLayers).Style(s.Width(19), s.Height(19), s.TextColor(coreFg))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(L.NetEasyTierTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text(coreLbl).Key("mob-et-core-badge").Style(
						s.FontSize(11), s.FontWeight(600), s.TextColor(coreFg),
						s.Background(coreBg), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoWrap(true),
					)
				})
			})
			if a.node != nil {
				m3TonalBtn(mc, "mob-et-add-btn", icPlus, L.NetEasyTierAddBtn(), false).Style(s.Height(34), s.Padding(0, 12)).OnClick(func() {
					if sst.etFormOpen && sst.etEditID == "" {
						a.closeEasyTierForm()
					} else {
						a.openAddEasyTierForm()
					}
				})
			}
		})

		ui.Text(L.NetEasyTierAndroidDesc()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))

		if errMsg := strings.TrimSpace(storage.RedactLog(cs.LastError)); errMsg != "" {
			ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(mc.Error))
		}

		if len(profs) == 0 {
			ui.Text(L.NetEasyTierEmpty()).Style(s.FontSize(12), s.TextColor(mc.OnSurfaceVariant))
			return
		}

		for _, profRec := range profs {
			pr := profRec
			pid := pr.ID
			pTone, pLabel := easyTierProfileBadge(pr)
			pBg, pFg := mobStatusColors(mc, pTone)
			dotCol := mc.Outline
			switch pTone {
			case "ok":
				dotCol = mc.Success
			case "accent":
				dotCol = mc.Primary
			case "sync", "warn":
				dotCol = mc.Warning
			case "danger":
				dotCol = mc.Error
			}

			var metaParts []string
			if pr.DelegatedToAssistant {
				if !pr.DebouncePending {
					metaParts = append(metaParts, L.NetEasyTierDelegatedHint())
				}
			} else {
				if pr.VirtualIPv4 != "" {
					metaParts = append(metaParts, pr.VirtualIPv4)
				}
				if pr.VirtualDomain != "" {
					metaParts = append(metaParts, pr.VirtualDomain)
				}
				if pr.PeerCount > 0 {
					metaParts = append(metaParts, L.NetAssistantPeersCount(pr.PeerCount))
				}
				if len(pr.Peers) > 0 {
					metaParts = append(metaParts, pr.Peers[0])
				}
				if pr.HasSecret {
					metaParts = append(metaParts, L.NetEasyTierSecretSaved())
				}
			}
			metaLine := strings.Join(metaParts, " · ")
			errLine := strings.TrimSpace(storage.RedactLog(pr.LastError))
			dBusy := sst.etDeleteBusy[pid]

			ui.Column().Key("mob-et-prof-"+pid).Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
				s.Radius(16), s.Background(mc.SurfaceContainer),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(pr.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
							ui.Text(pLabel).Style(
								s.FontSize(10.5), s.FontWeight(600), s.TextColor(pFg),
								s.Background(pBg), s.Padding(2, 8), s.Radius(mobilePillRadius), s.NoWrap(true),
							)
						})
					})
					m3Switch("mob-et-sw-"+pid, func() bool {
						a.rev.Get()
						for _, cur := range a.networkStatus.EasyTierProfiles {
							if cur.ID == pid {
								return cur.Enabled
							}
						}
						return pr.Enabled
					}, pr.Name, func(next bool) {
						a.toggleEasyTierProfile(pid, next)
					})
				})

				if metaLine != "" {
					ui.Text(metaLine).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant))
				}
				if errLine != "" && !pr.DelegatedToAssistant {
					ui.Text(errLine).Style(s.FontSize(11.5), s.TextColor(mc.Error))
				}

				if a.node != nil {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
						m3TonalBtn(mc, "mob-et-edit-"+pid, icPencil, L.ActionEdit(), dBusy).Style(s.Height(32), s.Padding(0, 12)).OnClick(func() {
							a.openEditEasyTierForm(pr)
						})
						m3OutlinedBtn(mc, "mob-et-del-"+pid, icTrash, L.ActionRemove(), mc.Error).Disabled(dBusy).Style(s.Height(32), s.Padding(0, 12)).OnClick(func() {
							a.deleteEasyTierProfile(pid, pr.Name)
						})
					})
				}
				if !pr.DelegatedToAssistant {
					if discPeers := discoveredPeersForNetwork(a.networkStatus, pr.Name, pr.ID); len(discPeers) > 0 {
						a.renderMobileDiscoveredPeerRows(mc, "mob-et-"+pid, discPeers)
					}
				}
			})
		}
	})
}

func (a *App) renderMobileDiscoveredPeerRows(mc mobileColors, keyPrefix string, peers []peer.DiscoveredPeer) {
	sst := a.getSettingsState()
	ui.Column().Key(keyPrefix+"-disc-list").Style(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(12),
		s.Background(mc.SurfaceContainerLowest), s.Gap(6),
	).Children(func() {
		ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(mc.OnSurfaceVariant))
		for i, dpRec := range peers {
			dp := dpRec
			fmtID := identity.FormatMyGoNodeID(dp.MyGoNodeID)
			name := strings.TrimSpace(dp.DisplayName)
			if name == "" {
				name = fmtID
			}
			if name == "" {
				name = dp.PeerAddr
			}
			copyLbl := L.NetCopyNodeID()
			if fmtID != "" && sst.copiedPeerNodeID == fmtID {
				copyLbl = L.NetNodeIDCopied()
			}
			ui.Column().Key(fmt.Sprintf("%s-dp-%d", keyPrefix, i)).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(mobPlatformIcon(dp.Platform)).Style(s.Width(16), s.Height(16), s.TextColor(mc.Primary), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(mc.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
						if fmtID != "" {
							ui.Text(fmtID).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true))
						} else if dp.PeerAddr != "" {
							ui.Text(dp.PeerAddr).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mc.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"))
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.End)).Children(func() {
					if fmtID != "" {
						m3OutlinedBtn(mc, fmt.Sprintf("%s-dp-copy-%d", keyPrefix, i), icCopy, copyLbl, mc.OnSurfaceVariant).Style(s.Height(30), s.Padding(0, 10)).OnClick(func() {
							a.copyPeerNodeID(fmtID)
						})
					}
					m3TonalBtn(mc, fmt.Sprintf("%s-dp-conn-%d", keyPrefix, i), nil, L.DevicesConnectBtn(), false).Style(s.Height(30), s.Padding(0, 12)).OnClick(func() {
						a.pairFromDiscoveredPeer(dp, true)
					})
				})
			})
		}
	})
}

// mobileEasyTierProfileForm renders the Material 3 Add/Edit EasyTier profile
// form in an isolated ui.Show block so text inputs stay mounted while typing.
func (a *App) mobileEasyTierProfileForm(mc mobileColors) {
	ui.Show(func() bool {
		a.rev.Get()
		return a.getSettingsState().etFormOpen && a.node != nil
	}, func() {
		sst := a.getSettingsState()
		m3Card(mc, "mob-et-form").Children(func() {
			a.region(func() any { return sst.etEditID }, func() {
				title := L.NetEasyTierFormAddTitle()
				if sst.etEditID != "" {
					title = L.NetEasyTierFormEditTitle()
				}
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(mc.OnSurface))
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(L.NetEasyTierNameLabel()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface))
				m3TextField(mc, "mob-et-name", sst.etNameSig, icGlobe, L.NetEasyTierNamePlaceholder(), false, false, nil)
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(L.NetEasyTierSecretLabel()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface))
				m3TextField(mc, "mob-et-secret", sst.etSecretSig, icKey, L.NetEasyTierSecretPlaceholder(), false, true, nil)
				a.region(func() any { return [3]any{sst.etEditID, sst.etEditHasSecret, sst.etKeepSecret} }, func() {
					if sst.etEditID != "" && sst.etEditHasSecret {
						ui.Text(L.NetEasyTierSecretKeepPlaceholder()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
						ui.Row().Key("mob-et-keep-secret-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(2, 0)).Children(func() {
							ui.Text(L.NetEasyTierKeepSecretToggle()).Style(s.FontSize(13), s.TextColor(mc.OnSurface), s.Grow(1), s.MinWidth(0))
							m3Switch("mob-et-keep-secret", func() bool {
								a.rev.Get()
								return sst.etKeepSecret
							}, L.NetEasyTierKeepSecretToggle(), func(next bool) {
								sst.etKeepSecret = next
								a.changed()
							})
						})
					}
				})
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(L.NetEasyTierPeersLabel()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnSurface))
				m3TextField(mc, "mob-et-peers", sst.etPeersSig, icLink, L.NetEasyTierPeersPlaceholder(), false, false, func() {
					if !sst.etFormBusy {
						a.saveEasyTierProfile()
					}
				})
				ui.Text(L.NetEasyTierPeersHint()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(2, 0)).Children(func() {
				ui.Text(L.NetEasyTierJoinToggle()).Style(s.FontSize(13.5), s.TextColor(mc.OnSurface), s.Grow(1), s.MinWidth(0))
				m3Switch("mob-et-join-sw", func() bool {
					a.rev.Get()
					return sst.etJoinEnabled
				}, L.NetEasyTierJoinToggle(), func(next bool) {
					sst.etJoinEnabled = next
					a.changed()
				})
			})

			a.region(func() any { return [2]any{sst.etFormBusy, sst.etFormErr} }, func() {
				if sst.etFormErr != "" {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(8, 12), s.Radius(12),
						s.Background(mc.ErrorContainer),
					).Children(func() {
						ui.Text(sst.etFormErr).Style(s.FontSize(12), s.TextColor(mc.OnErrorContainer))
					})
				}
				saveLbl := L.ActionSave()
				if sst.etFormBusy {
					saveLbl = L.ActionSavingBusy()
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
					m3OutlinedBtn(mc, "mob-et-cancel", nil, L.ActionCancel(), mc.OnSurfaceVariant).Disabled(sst.etFormBusy).Style(s.Height(38), s.Padding(0, 14)).OnClick(func() {
						a.closeEasyTierForm()
					})
					m3FilledBtn(mc, "mob-et-save", icCheck, saveLbl, sst.etFormBusy).Style(s.Height(38), s.Padding(0, 16)).OnClick(func() {
						if !sst.etFormBusy {
							a.saveEasyTierProfile()
						}
					})
				})
			})
		})
	})
}

func (a *App) mobileDirectAddrsCard(mc mobileColors) {
	var autoEps []peer.AdvertisedEndpoint
	for _, ep := range a.peerOverview.LocalEndpoints {
		if !ep.Manual {
			autoEps = append(autoEps, ep)
		}
	}
	if len(autoEps) == 0 {
		return
	}
	m3Card(mc, "mob-local-addrs-card").Children(func() {
		ui.Text(L.NetDirectTitle()).Style(s.FontSize(13.5), s.FontWeight(700), s.TextColor(mc.OnSurface))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for i, ep := range autoEps {
				ui.Row().Key(fmt.Sprintf("mob-loc-ep-%d", i)).Style(
					s.Padding(4, 9), s.Radius(mobilePillRadius), s.Align(s.Center), s.Gap(6),
					s.Background(mc.SurfaceContainer),
				).Children(func() {
					ui.Text(ep.Addr).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mc.OnSurface))
					ui.Text(localEndpointKindLabel(ep)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(mc.Primary))
				})
			}
		})
	})
}

// mobEndpointStatusText returns localized live reachability and latency copy
// plus semantic Material 3 text color for one peer endpoint row.
func mobEndpointStatusText(mc mobileColors, pr storage.PairedPeer, ep storage.PeerEndpoint) (string, s.Color) {
	if pr.Online && strings.EqualFold(storage.NormalizePeerAddress(pr.Address), storage.NormalizePeerAddress(ep.Addr)) {
		rtt := ep.RTTMs
		if rtt <= 0 {
			rtt = pr.LastRTTMs
		}
		if rtt > 0 {
			return fmt.Sprintf("%s · %d ms", L.AddrStatusActive(), rtt), mc.Success
		}
		return L.AddrStatusActive(), mc.Success
	}
	if ep.Reachable {
		if ep.RTTMs > 0 {
			return fmt.Sprintf("%s · %d ms", L.AddrStatusReachable(), ep.RTTMs), mc.Success
		}
		return L.AddrStatusReachable(), mc.Success
	}
	if ep.LastVerifiedAt > 0 {
		return L.AddrStatusUnreachable(), mc.OnSurfaceVariant
	}
	return "", mc.OnSurfaceVariant
}
