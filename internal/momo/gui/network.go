package gui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// mygoNodeIDFormatted returns this device's unified 4x4 formatted MyGo NodeID
// ("xxxx xxxx xxxx xxxx") from the freshest available snapshot or live node.
func (a *App) mygoNodeIDFormatted() string {
	for _, cand := range []string{
		a.networkStatus.MyGoNodeIDFormatted,
		identity.FormatMyGoNodeID(a.networkStatus.MyGoNodeID),
		a.peerOverview.MyGoNodeIDFormatted,
		identity.FormatMyGoNodeID(a.peerOverview.MyGoNodeID),
		a.status.MyGoNodeIDFormatted,
		identity.FormatMyGoNodeID(a.status.MyGoNodeID),
	} {
		if t := strings.TrimSpace(cand); t != "" {
			return t
		}
	}
	if a.node != nil {
		return strings.TrimSpace(a.node.MyGoNodeIDFormatted())
	}
	return ""
}

// copyMyGoNodeID copies the formatted 4x4 MyGo NodeID to the OS clipboard and
// updates inline copied state for immediate user feedback.
func (a *App) copyMyGoNodeID() {
	a.copyNetworkID(a.mygoNodeIDFormatted(), true)
}

// copyPeerNodeID copies a discovered peer's formatted 4x4 MyGo NodeID to the
// OS clipboard and tracks inline copied feedback.
func (a *App) copyPeerNodeID(formatted string) {
	a.copyNetworkID(strings.TrimSpace(formatted), false)
}

// copyNetworkID copies the displayed value and replaces any older feedback timer.
func (a *App) copyNetworkID(id string, local bool) {
	if id == "" || a.locked {
		return
	}
	c := ui.Current()
	c.WriteClipboard(id)
	sst := a.getSettingsState()
	if sst.stopCopyNotice != nil {
		sst.stopCopyNotice()
	}
	sst.nodeIDCopied = local
	sst.copiedPeerNodeID = ""
	if !local {
		sst.copiedPeerNodeID = id
	}
	sst.stopCopyNotice = c.After(2*time.Second, func() {
		sst.stopCopyNotice = nil
		sst.nodeIDCopied = false
		sst.copiedPeerNodeID = ""
		a.changed()
	})
	a.changed()
}

// refreshDiscoveryAsync triggers a coalesced, non-blocking on-demand peer
// discovery refresh across Channel 1 (EasyTier MyGo), Channel 2 (Built-in
// EasyTier), and Channel 3 (_mygo._tcp.local. LAN mDNS).
func (a *App) refreshDiscoveryAsync() {
	if !a.canReadPage() {
		return
	}
	sst := a.getSettingsState()
	if sst.discRefreshBusy {
		a.discoveryPending = true
		return
	}
	ctx, cancel, ok := a.node.BackgroundWorkContext(a.ctx)
	if !ok {
		cancel()
		return
	}
	a.discoveryCancel = cancel
	sst.discRefreshBusy = true
	a.runRead(func() {
		_, err := a.node.RefreshDiscovery(ctx)
		a.laterQuiet(func() {
			defer cancel()
			a.discoveryCancel = nil
			sst.discRefreshBusy = false
			if a.discoveryPending {
				a.discoveryPending = false
				a.refreshDiscoveryAsync()
				return
			}
			if ctx.Err() != nil || !a.canReadPage() {
				return
			}
			if err != nil {
				a.setSyncErrorNotice(uiErr(err))
			} else {
				a.refreshNow(loadPeers)
			}
			a.changed()
		})
	})
}

// discoveredSourceLabel formats a DiscoveredPeer's discovery channel and
// network name for concise UI badges across desktop and mobile.
func discoveredSourceLabel(dp peer.DiscoveredPeer) string {
	netName := strings.TrimSpace(dp.NetworkName)
	switch strings.ToLower(strings.TrimSpace(dp.Source)) {
	case "assistant":
		if netName != "" && !strings.Contains(strings.ToLower(netName), "easytier mygo") {
			return L.AddrKindAssistant() + " · " + netName
		}
		if netName != "" {
			return netName
		}
		return L.AddrKindAssistant()
	case "easytier":
		if netName != "" {
			return L.AddrKindEasyTier() + " · " + netName
		}
		return L.AddrKindEasyTier()
	case "lan":
		return L.AddrKindLAN()
	default:
		return netName
	}
}

// discoveredPeersForNetwork returns deduplicated discovered peers matching any
// of the supplied network keys (name or ID) in st.DiscoveredByNetwork.
func discoveredPeersForNetwork(st peer.NetworkStatus, keys ...string) []peer.DiscoveredPeer {
	if len(st.DiscoveredByNetwork) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []peer.DiscoveredPeer
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		for _, dp := range st.DiscoveredByNetwork[k] {
			dedup := strings.ToLower(strings.TrimSpace(dp.MyGoNodeID))
			if dedup == "" {
				dedup = string(dp.NodeID)
			}
			if dedup == "" {
				dedup = strings.ToLower(strings.TrimSpace(dp.PeerAddr))
			}
			if dedup == "" || seen[dedup] {
				continue
			}
			seen[dedup] = true
			out = append(out, dp)
		}
	}
	return out
}

// pairFromDiscoveredPeer prefills the pairing form/dialog with the discovered
// peer's 4x4 MyGo NodeID (or PeerAddr fallback) and opens pairing controls.
func (a *App) pairFromDiscoveredPeer(dp peer.DiscoveredPeer, mobile bool) {
	if a.locked || a.getSettingsState().pairSubmitting {
		return
	}
	a.getSettingsState().pairedName = ""
	target := identity.FormatMyGoNodeID(dp.MyGoNodeID)
	if target == "" {
		target = strings.TrimSpace(dp.PeerAddr)
	}
	a.pairJoinAddr.Set(target)
	a.pairJoinCode.Set("")
	a.getSettingsState().target = &pairTarget{input: target, intent: dp.PairingIntent(), network: dp.NetworkName}
	a.pairErr = ""
	if mobile {
		ms := a.ensureMobile()
		ms.pairOpen = true
	} else {
		a.pairOpen = true
		a.pairTab = 2
	}
	a.changed()
}

// toggleAppAssistant enables or disables EasyTier MyGo App Network Assistant
// integration with busy guarding and live UI status updates across desktop and mobile.
func (a *App) toggleAppAssistant(enabled bool) {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.assistantToggleBusy {
		return
	}
	sst.assistantToggleBusy = true
	a.changed()
	a.async(func() {
		_, err := a.node.SetUseAppAssistant(a.ctx, enabled)
		a.later(func() {
			sst.assistantToggleBusy = false
			if err != nil {
				msg := uiErr(err)
				a.setSyncNotice("danger", msg)
				if a.mobile != nil {
					a.mobile.nodesNotice = msg
					a.mobile.nodesNoticeTone = "danger"
				}
				return
			}
			msg := L.NetAssistantToggledOffNotice()
			if enabled {
				msg = L.NetAssistantToggledOnNotice()
			}
			a.setSyncNotice("ok", msg)
			if a.mobile != nil {
				a.mobile.nodesNotice = msg
				a.mobile.nodesNoticeTone = "ok"
			}
			a.refreshNow(loadPeers)
		})
	})
}

// openAddEasyTierForm opens the inline form to create a new standalone EasyTier
// network profile on desktop or mobile.
func (a *App) openAddEasyTierForm() {
	sst := a.getSettingsState()
	sst.etFormOpen = true
	sst.etEditID = ""
	sst.etEditHasSecret = false
	sst.etKeepSecret = false
	sst.etJoinEnabled = true
	sst.etFormErr = ""
	sst.etNameSig.Set("")
	sst.etSecretSig.Set("")
	sst.etPeersSig.Set("")
	a.changed()
}

// openEditEasyTierForm pre-fills the inline standalone EasyTier form for prof,
// keeping its saved secret write-only (empty input retains the saved secret
// while etKeepSecret remains enabled).
func (a *App) openEditEasyTierForm(prof peer.EasyTierProfileStatus) {
	sst := a.getSettingsState()
	sst.etFormOpen = true
	sst.etEditID = prof.ID
	sst.etEditHasSecret = prof.HasSecret
	sst.etKeepSecret = prof.HasSecret
	sst.etJoinEnabled = prof.Enabled
	sst.etFormErr = ""
	sst.etNameSig.Set(prof.Name)
	sst.etSecretSig.Set("")
	sst.etPeersSig.Set(strings.Join(prof.Peers, ", "))
	a.changed()
}

// closeEasyTierForm closes the standalone EasyTier form and clears any unsaved
// secret from memory immediately.
func (a *App) closeEasyTierForm() {
	sst := a.getSettingsState()
	if sst.etFormBusy {
		return
	}
	sst.etFormOpen = false
	sst.etEditID = ""
	sst.etEditHasSecret = false
	sst.etKeepSecret = false
	sst.etFormErr = ""
	sst.etSecretSig.Set("")
	a.changed()
}

// parseEasyTierPeerURLs splits comma/newline/semicolon-separated EasyTier
// public or custom relay server URLs into a cleaned slice.
func parseEasyTierPeerURLs(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';'
	})
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// saveEasyTierProfile validates and persists a standalone EasyTier network
// profile through Node.UpsertEasyTierProfile, scrubbing the secret signal right away.
func (a *App) saveEasyTierProfile() {
	if a.node == nil {
		return
	}
	sst := a.getSettingsState()
	if sst.etFormBusy {
		return
	}
	name := strings.TrimSpace(sst.etNameSig.Peek())
	if name == "" {
		sst.etFormErr = L.NetEasyTierNameRequired()
		a.changed()
		return
	}
	secret := sst.etSecretSig.Peek()
	sst.etSecretSig.Set("")
	peers := parseEasyTierPeerURLs(sst.etPeersSig.Peek())
	in := core.EasyTierProfileInput{
		ID:         sst.etEditID,
		Name:       name,
		Secret:     secret,
		KeepSecret: sst.etEditID != "" && sst.etEditHasSecret && sst.etKeepSecret && secret == "",
		Peers:      peers,
		Enabled:    sst.etJoinEnabled,
	}
	sst.etFormBusy = true
	sst.etFormErr = ""
	a.changed()
	a.async(func() {
		_, err := a.node.UpsertEasyTierProfile(a.ctx, in)
		a.later(func() {
			sst.etFormBusy = false
			if err != nil {
				sst.etFormErr = uiErr(err)
				return
			}
			sst.etFormOpen = false
			sst.etEditID = ""
			sst.etEditHasSecret = false
			sst.etKeepSecret = false
			sst.etFormErr = ""
			msg := L.NetEasyTierSavedNotice(name)
			a.setSyncNotice("ok", msg)
			if a.mobile != nil {
				a.mobile.nodesNotice = msg
				a.mobile.nodesNoticeTone = "ok"
			}
			a.refreshNow(loadPeers)
		})
	})
}

// toggleEasyTierProfile joins or leaves a configured standalone EasyTier
// network profile via Node.SetEasyTierProfileEnabled.
func (a *App) toggleEasyTierProfile(profileID string, enabled bool) {
	if a.node == nil || profileID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.etToggleBusy[profileID] {
		return
	}
	sst.etToggleBusy[profileID] = true
	a.changed()
	a.async(func() {
		_, err := a.node.SetEasyTierProfileEnabled(a.ctx, profileID, enabled)
		a.later(func() {
			delete(sst.etToggleBusy, profileID)
			if err != nil {
				msg := uiErr(err)
				a.setSyncNotice("danger", msg)
				if a.mobile != nil {
					a.mobile.nodesNotice = msg
					a.mobile.nodesNoticeTone = "danger"
				}
				return
			}
			a.refreshNow(loadPeers)
		})
	})
}

// deleteEasyTierProfile removes profileID and wipes its write-only secret via
// Node.DeleteEasyTierProfile.
func (a *App) deleteEasyTierProfile(profileID, name string) {
	if a.node == nil || profileID == "" {
		return
	}
	sst := a.getSettingsState()
	if sst.etDeleteBusy[profileID] {
		return
	}
	sst.etDeleteBusy[profileID] = true
	a.changed()
	a.async(func() {
		err := a.node.DeleteEasyTierProfile(a.ctx, profileID)
		a.later(func() {
			delete(sst.etDeleteBusy, profileID)
			if err != nil {
				msg := uiErr(err)
				a.setSyncNotice("danger", msg)
				if a.mobile != nil {
					a.mobile.nodesNotice = msg
					a.mobile.nodesNoticeTone = "danger"
				}
				return
			}
			if sst.etEditID == profileID {
				sst.etFormOpen = false
				sst.etEditID = ""
				sst.etEditHasSecret = false
				sst.etKeepSecret = false
			}
			msg := L.NetEasyTierDeletedNotice(name)
			a.setSyncNotice("ok", msg)
			if a.mobile != nil {
				a.mobile.nodesNotice = msg
				a.mobile.nodesNoticeTone = "ok"
			}
			a.refreshNow(loadPeers)
		})
	})
}

// assistantStatusBadge maps live AssistantStatus into a semantic tone and
// localized status label ("Connected · X shared networks" / "Not detected" / "Off").
func assistantStatusBadge(as peer.AssistantStatus) (tone, label string) {
	if !as.Enabled {
		return "muted", L.NetAssistantStatusOff()
	}
	if as.Connected {
		return "ok", L.NetAssistantStatusConnected(as.SharedNetworkCount)
	}
	return "warn", L.NetAssistantStatusNotDetected()
}

// assistantNetworkKindLabel formats an assistant network engine identifier
// ("easytier" / "tailscale") for display.
func assistantNetworkKindLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "tailscale":
		return L.NetAssistantEngineTailscale()
	case "easytier":
		return L.NetAssistantEngineEasyTier()
	default:
		return humanizeToken(kind)
	}
}

// easyTierCoreBadge maps EasyTierCoreStatus to a semantic tone and concise
// localized label showing ready version, live download progress, or on-demand status.
func easyTierCoreBadge(cs peer.EasyTierCoreStatus) (tone, label string) {
	return easyTierCoreBadgeFor(cs, cs.Bundled)
}

// easyTierCoreBadgeFor maps EasyTierCoreStatus to a semantic tone and concise
// localized label, using bundled-engine wording when bundled is true.
func easyTierCoreBadgeFor(cs peer.EasyTierCoreStatus, bundled bool) (tone, label string) {
	if cs.Downloading {
		if cs.TotalBytes > 0 {
			pct := int(cs.DownloadedBytes * 100 / cs.TotalBytes)
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			return "sync", L.NetEasyTierCoreDownloadingPct(pct)
		}
		return "sync", L.NetEasyTierCoreDownloading()
	}
	if cs.Installed {
		ver := strings.TrimSpace(cs.Version)
		if ver == "" {
			ver = "v2.7.2"
		}
		if bundled {
			return "ok", L.NetEasyTierCoreBundledReady(ver)
		}
		return "ok", L.NetEasyTierCoreReady(ver)
	}
	if strings.TrimSpace(cs.LastError) != "" {
		return "danger", L.NetEasyTierStateError()
	}
	return "muted", L.NetEasyTierCoreOnDemand()
}

// easyTierProfileBadge resolves the semantic tone and label for one standalone
// EasyTier profile. Pending handoff takes priority while delegation is retained.
func easyTierProfileBadge(ps peer.EasyTierProfileStatus) (tone, label string) {
	if ps.DebouncePending {
		return "warn", L.NetEasyTierStateStandingBy()
	}
	if ps.DelegatedToAssistant || strings.EqualFold(ps.State, "delegated") {
		return "accent", L.NetEasyTierDelegatedBadge()
	}
	if !ps.Enabled || strings.EqualFold(ps.State, "disabled") {
		return "muted", L.NetEasyTierStateStopped()
	}
	switch strings.ToLower(strings.TrimSpace(ps.State)) {
	case "running", "connected":
		return "ok", L.NetEasyTierStateRunning()
	case "downloading":
		return "sync", L.NetEasyTierCoreDownloading()
	case "starting":
		return "sync", L.NetEasyTierStateStarting()
	case "error":
		return "danger", L.NetEasyTierStateError()
	default:
		return "muted", humanizeToken(ps.State)
	}
}

// renderNodeIDInlineBadge renders this device's unified 4x4 MyGo NodeID with a
// one-click Copy button on desktop Devices and Pairing views.
func (a *App) renderNodeIDInlineBadge(p *palette, keyPrefix string) {
	nodeID := a.mygoNodeIDFormatted()
	if nodeID == "" {
		return
	}
	sst := a.getSettingsState()
	copyLbl := L.NetCopyNodeID()
	if sst.nodeIDCopied {
		copyLbl = L.NetNodeIDCopied()
	}
	ui.Row().Key(keyPrefix+"-nodeid-row").Style(
		s.Align(s.Center), s.Gap(6), s.Wrap(true),
	).Children(func() {
		ui.Row().Style(
			s.Padding(3, 8), s.Radius(radiusCtl), s.Align(s.Center), s.Gap(6),
			s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
		).Children(func() {
			ui.Text(L.NetNodeIDLabel()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted), s.NoWrap(true))
			ui.Text(nodeID).Style(s.FontSize(12), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.text), s.NoWrap(true))
		})
		btn(p, btnOpts{
			key:     keyPrefix + "-copy-nodeid",
			icon:    icCopy,
			label:   copyLbl,
			variant: btnGhost,
			small:   true,
			onClick: func() { a.copyMyGoNodeID() },
		})
	})
}

// renderDesktopAssistantCard renders the EasyTier MyGo App Network Assistant
// card on desktop Devices with master toggle, live status badge, non-VPN
// coexistence badge when active, and shared EasyTier & Tailscale networks.
func (a *App) renderDesktopAssistantCard(p *palette) {
	as := a.networkStatus.Assistant
	stTone, stLabel := assistantStatusBadge(as)
	tileTone := ""
	if as.Enabled && as.Connected {
		tileTone = "ok"
	}

	ui.Column().Key("nodes-assistant-card").Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
			iconTile(p, icGlobe, 36, tileTone)
			ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.NetAssistantTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text))
					statusPill(p, stTone, stLabel)
					if as.AndroidUserspaceMode {
						statusPill(p, "sync", L.NetAssistantCoexistBadge())
					}
				})
				desc := L.NetAssistantDesc()
				if as.Enabled && !as.Connected {
					desc = L.NetAssistantNotDetectedHint()
				} else if as.AndroidUserspaceMode {
					desc = L.NetAssistantCoexistHint()
				}
				ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
			a.iconBtn("network-prefs", icGear, L.SettingsNavNodeNetwork(), false, func() { a.selectSetting(settingsTabNetwork, L.NetAssistantTitle()) })
		})

		if as.Connected && (as.ServiceRegistered || as.ActiveLease) {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				if as.ServiceRegistered {
					specChip(p, L.NetAssistantServiceRegistered())
				}
				if as.ActiveLease {
					specChip(p, L.NetAssistantActiveLease())
				}
			})
		}

		if errMsg := strings.TrimSpace(storage.RedactLog(as.LastError)); errMsg != "" && as.Enabled && !as.Connected {
			ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(p.warn))
		}

		if as.Enabled && as.Connected {
			if len(as.Networks) == 0 {
				ui.Text(L.NetAssistantSharedEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.faint))
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(L.NetAssistantSharedNetworksTitle()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
					rows := make([]func(), 0, len(as.Networks))
					for i, netRec := range as.Networks {
						n := netRec
						idx := i
						rows = append(rows, func() {
							netName := strings.TrimSpace(n.Name)
							if netName == "" {
								netName = n.ID
							}
							var parts []string
							if k := assistantNetworkKindLabel(n.Kind); k != "" {
								parts = append(parts, k)
							}
							if n.SelfIPv4 != "" {
								parts = append(parts, n.SelfIPv4)
							}
							if n.MagicDNSDomain != "" {
								parts = append(parts, n.MagicDNSDomain)
							} else if n.ScopedDomain != "" {
								parts = append(parts, n.ScopedDomain)
							}
							if n.PeerCount > 0 {
								parts = append(parts, L.NetAssistantPeersCount(n.PeerCount))
							}
							netTone := "muted"
							netStatus := L.BadgeOffline()
							if n.Connected {
								netTone = "ok"
								netStatus = L.StatusOnline()
							}
							ic := icLayers
							if strings.EqualFold(n.Kind, "tailscale") {
								ic = icGlobe
							}
							discPeers := discoveredPeersForNetwork(a.networkStatus, n.Name, n.ID)
							ui.Column().Key(fmt.Sprintf("ast-net-%d-%s", idx, n.ID)).Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Gap(8),
							).Children(func() {
								ui.Row().Style(
									s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true),
								).Children(func() {
									iconTile(p, ic, 30, "accent")
									ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
										ui.Text(netName).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
										if len(parts) > 0 {
											ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted))
										}
									})
									statusPill(p, netTone, netStatus)
								})
								if len(discPeers) > 0 {
									a.renderDesktopDiscoveredPeerRows(p, fmt.Sprintf("ast-%d", idx), discPeers)
								}
							})
						})
					}
					insetList(p, true, rows...)
				})
			}
		}
	})
}

// renderDesktopEasyTierCard renders the Desktop standalone no_tun Built-in
// EasyTier Networks card with on-demand core download status, add/edit/join/remove
// profile management, and automatic "Managed by EasyTier MyGo" delegation badges.
func (a *App) renderDesktopEasyTierCard(p *palette) {
	cs := a.networkStatus.EasyTierCore
	profs := a.networkStatus.EasyTierProfiles
	sst := a.getSettingsState()

	anyActive := false
	for _, pr := range profs {
		if pr.Enabled {
			anyActive = true
			break
		}
	}
	tileTone := ""
	if anyActive {
		tileTone = "accent"
	}
	coreTone, coreLbl := easyTierCoreBadge(cs)

	ui.Column().Key("nodes-easytier-card").Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
			iconTile(p, icLayers, 36, tileTone)
			ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(L.NetEasyTierTitle()).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(p.text))
					statusPill(p, coreTone, coreLbl)
				})
				ui.Text(L.NetEasyTierDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
			if a.node != nil {
				btn(p, btnOpts{
					key:     "et-add-btn",
					icon:    icPlus,
					label:   L.NetEasyTierAddBtn(),
					variant: btnDefault,
					small:   true,
					onClick: func() {
						if sst.etFormOpen && sst.etEditID == "" {
							a.closeEasyTierForm()
						} else {
							a.openAddEasyTierForm()
						}
					},
				})
			}
		})

		if errMsg := strings.TrimSpace(storage.RedactLog(cs.LastError)); errMsg != "" {
			ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(p.danger))
		}

		// Inline Add / Edit EasyTier profile form.
		if sst.etFormOpen && a.node != nil {
			formTitle := L.NetEasyTierFormAddTitle()
			secretPH := L.NetEasyTierSecretPlaceholder()
			if sst.etEditID != "" {
				formTitle = L.NetEasyTierFormEditTitle()
				if sst.etEditHasSecret {
					secretPH = L.NetEasyTierSecretKeepPlaceholder()
				}
			}
			ui.Column().Key("et-profile-form").Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCtl),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
				s.Gap(10),
			).Children(func() {
				ui.Text(formTitle).Style(s.FontSize(13), s.FontWeight(700), s.TextColor(p.text))

				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(L.NetEasyTierNameLabel()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted))
					ui.TextInput(sst.etNameSig).Placeholder(L.NetEasyTierNamePlaceholder()).Key("et-prof-name").Disabled(sst.etFormBusy).Style(s.Width(s.Fill))
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(L.NetEasyTierSecretLabel()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted))
					ui.TextInput(sst.etSecretSig).Placeholder(secretPH).Password(true).Key("et-prof-secret").Disabled(sst.etFormBusy).Style(s.Width(s.Fill))
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(L.NetEasyTierPeersLabel()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted))
					ui.TextInput(sst.etPeersSig).Placeholder(L.NetEasyTierPeersPlaceholder()).Key("et-prof-peers").Disabled(sst.etFormBusy).Style(s.Width(s.Fill))
					ui.Text(L.NetEasyTierPeersHint()).Style(s.FontSize(11), s.TextColor(p.faint))
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(L.NetEasyTierJoinToggle()).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
					toggleSwitch("et-prof-join-sw", sst.etJoinEnabled, sst.etFormBusy, func(next bool) {
						sst.etJoinEnabled = next
						a.changed()
					}).Label(L.NetEasyTierJoinToggle())
				})

				if sst.etFormErr != "" {
					ui.Text(sst.etFormErr).Style(s.FontSize(11.5), s.TextColor(p.danger))
				}

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
					btn(p, btnOpts{
						key:      "et-form-cancel",
						label:    L.ActionCancel(),
						variant:  btnDefault,
						small:    true,
						disabled: sst.etFormBusy,
						onClick:  func() { a.closeEasyTierForm() },
					})
					saveLbl := L.ActionSave()
					if sst.etFormBusy {
						saveLbl = L.ActionSavingBusy()
					}
					btn(p, btnOpts{
						key:     "et-form-save",
						label:   saveLbl,
						variant: btnPrimary,
						small:   true,
						busy:    sst.etFormBusy,
						onClick: func() { a.saveEasyTierProfile() },
					})
				})
			})
		}

		if len(profs) == 0 {
			ui.Text(L.NetEasyTierEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.faint))
			return
		}

		rows := make([]func(), 0, len(profs))
		for _, profRec := range profs {
			pr := profRec
			pid := pr.ID
			pTone, pLabel := easyTierProfileBadge(pr)
			rowTone := ""
			if pr.DebouncePending {
				rowTone = pTone
			} else if pr.DelegatedToAssistant {
				rowTone = "accent"
			} else if strings.EqualFold(pr.State, "running") || strings.EqualFold(pr.State, "connected") {
				rowTone = "ok"
			} else if strings.EqualFold(pr.State, "error") {
				rowTone = "danger"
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

			discPeers := discoveredPeersForNetwork(a.networkStatus, pr.Name, pr.ID)
			rows = append(rows, func() {
				tBusy := sst.etToggleBusy[pid]
				dBusy := sst.etDeleteBusy[pid]
				ui.Column().Key("et-prof-row-"+pid).Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Gap(10),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true),
					).Children(func() {
						iconTile(p, icGlobe, 32, rowTone)
						ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								ui.Text(pr.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
								statusPill(p, pTone, pLabel)
							})
							if metaLine != "" {
								ui.Text(metaLine).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted))
							}
							if errLine != "" && !pr.DelegatedToAssistant {
								ui.Text(errLine).Style(s.FontSize(11.5), s.TextColor(p.danger))
							}
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
							toggleSwitch("et-prof-toggle-"+pid, pr.Enabled, tBusy || dBusy || a.node == nil, func(next bool) {
								a.toggleEasyTierProfile(pid, next)
							}).Label(pr.Name)
							if a.node != nil {
								btn(p, btnOpts{
									key:      "et-prof-edit-" + pid,
									icon:     icPencil,
									label:    L.ActionEdit(),
									variant:  btnDefault,
									small:    true,
									disabled: dBusy,
									onClick:  func() { a.openEditEasyTierForm(pr) },
								})
								btn(p, btnOpts{
									key:     "et-prof-del-" + pid,
									icon:    icTrash,
									label:   L.ActionRemove(),
									variant: btnDanger,
									small:   true,
									busy:    dBusy,
									onClick: func() { a.deleteEasyTierProfile(pid, pr.Name) },
								})
							}
						})
					})
					if !pr.DelegatedToAssistant && len(discPeers) > 0 {
						a.renderDesktopDiscoveredPeerRows(p, "et-"+pid, discPeers)
					}
				})
			})
		}
		insetList(p, true, rows...)
	})
}

// renderDesktopDiscoveredPeerRows renders compact per-network discovered peer
// entries (DisplayName, 4x4 NodeID, Copy ID, Connect) beneath a shared or
// built-in EasyTier network on Desktop Devices.
func (a *App) renderDesktopDiscoveredPeerRows(p *palette, keyPrefix string, peers []peer.DiscoveredPeer) {
	sst := a.getSettingsState()
	ui.Column().Key(keyPrefix+"-disc-list").Style(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
		s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
		s.Gap(6),
	).Children(func() {
		ui.Text(L.PairDiscoveredTitle()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.muted))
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
			var sub []string
			if fmtID != "" {
				sub = append(sub, fmtID)
			}
			if dp.PeerAddr != "" {
				sub = append(sub, dp.PeerAddr)
			}
			copyLbl := L.NetCopyNodeID()
			if fmtID != "" && sst.copiedPeerNodeID == fmtID {
				copyLbl = L.NetNodeIDCopied()
			}
			ui.Row().Key(fmt.Sprintf("%s-dp-%d", keyPrefix, i)).Style(
				s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true),
			).Children(func() {
				ui.Icon(mobPlatformIcon(dp.Platform)).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(160), s.Gap(1)).Children(func() {
					ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
					if len(sub) > 0 {
						ui.Text(strings.Join(sub, " · ")).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted))
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					if fmtID != "" {
						btn(p, btnOpts{
							key:     fmt.Sprintf("%s-dp-copy-%d", keyPrefix, i),
							icon:    icCopy,
							label:   copyLbl,
							variant: btnGhost,
							small:   true,
							onClick: func() { a.copyPeerNodeID(fmtID) },
						})
					}
					btn(p, btnOpts{
						key:     fmt.Sprintf("%s-dp-conn-%d", keyPrefix, i),
						label:   L.DevicesConnectBtn(),
						variant: btnDefault,
						small:   true,
						onClick: func() { a.pairFromDiscoveredPeer(dp, false) },
					})
				})
			})
		}
	})
}
