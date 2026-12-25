package gui

import (
	"fmt"
	"hash/fnv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// mobNetworkSig hashes live network status, local unified 4x4 NodeID, EasyTier
// MyGo assistant state/networks, standalone profiles, and local endpoints so
// Android Devices views refresh immediately on NodeID convergence or bridge events.
func (a *App) mobNetworkSig() uint64 {
	h := fnv.New64a()
	mobHashStr(h, a.mygoNodeIDFormatted())
	sst := a.getSettingsState()
	mobHashBool(h, sst.nodeIDCopied)
	mobHashBool(h, sst.assistantToggleBusy)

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
	for _, ep := range a.peerOverview.LocalEndpoints {
		mobHashStr(h, ep.Addr)
		mobHashStr(h, ep.Kind)
		mobHashBool(h, ep.Manual)
	}
	for _, pr := range a.networkStatus.EasyTierProfiles {
		mobHashStr(h, pr.ID)
		mobHashStr(h, pr.Name)
		mobHashStr(h, pr.State)
		mobHashBool(h, pr.Enabled)
		mobHashBool(h, pr.DelegatedToAssistant)
	}
	return h.Sum64()
}

// mobileAssistantAndOverlaySection renders the Material 3 EasyTier MyGo App
// Network Assistant card (with master switch, live status badge, Android
// non-VPN coexistence badge, and shared EasyTier & Tailscale networks), clear
// zero-duplicate Android overlay guidance, and read-only local endpoint chips.
func (a *App) mobileAssistantAndOverlaySection(mc mobileColors) {
	a.region(func() any { return a.mobNetworkSig() }, func() {
		as := a.networkStatus.Assistant
		stTone, stLabel := assistantStatusBadge(as)
		pillBg, pillFg := mc.SurfaceContainerHigh, mc.OnSurfaceVariant
		switch stTone {
		case "ok":
			pillBg, pillFg = mc.Success.Alpha(0.16), mc.Success
		case "warn":
			pillBg, pillFg = mc.Warning.Alpha(0.18), mc.Warning
		}

		// 1. EasyTier MyGo App Network Assistant card.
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
						ui.Row().Key(fmt.Sprintf("mob-ast-net-%d-%s", i, n.ID)).Style(
							s.Width(s.Fill), s.Padding(8, 12), s.Gap(10), s.Align(s.Center),
							s.Radius(14), s.Background(mc.SurfaceContainer),
						).Children(func() {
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
					}
				}
			}

			// Zero-duplicate Android overlay networking guidance.
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mc.OutlineVariant.Alpha(0.35)))
			ui.Row().Key("mob-easytier-guidance").Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
				ui.Icon(icLayers).Style(s.Width(16), s.Height(16), s.TextColor(mc.Primary), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(L.NetEasyTierTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(mc.OnSurface))
					ui.Text(L.NetEasyTierAndroidHint()).Style(s.FontSize(11.5), s.TextColor(mc.OnSurfaceVariant))
				})
			})
		})

		// 2. Direct addresses & LAN discovery chips (Channel 3 read-only view when available).
		var autoEps []peer.AdvertisedEndpoint
		for _, ep := range a.peerOverview.LocalEndpoints {
			if !ep.Manual {
				autoEps = append(autoEps, ep)
			}
		}
		if len(autoEps) > 0 {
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
