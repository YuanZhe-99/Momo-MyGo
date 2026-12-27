package gui

import (
	"errors"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"strings"
)

// pairTarget keeps the selected address, network and identity together until the input changes.
type pairTarget struct {
	input, network string
	intent         peer.PairingIntent
	verified       bool
}

// currentInvite checks use, expiry and listener changes before presentation or copy.
func (a *App) currentInvite() bool {
	return a.pairInvite != nil && a.node != nil && a.node.PeerServer().InviteActive(*a.pairInvite)
}

// clearInvite releases the old bitmap and all copyable invitation content.
func (a *App) clearInvite() {
	if a.stopInviteWatch != nil {
		a.stopInviteWatch()
		a.stopInviteWatch = nil
	}
	a.pairInvite = nil
	a.pairQRBmp = nil
	a.pairQRURI = ""
	a.pairCopied = false
}

// watchInvite withdraws the displayed bitmap as soon as its issuing server retires it.
func (a *App) watchInvite(inv *peer.PairingInvite) {
	if a.stopInviteWatch != nil {
		a.stopInviteWatch()
	}
	post, ctx := a.later, a.ctx
	a.stopInviteWatch = inv.OnInvalidated(func() {
		if ctx.Err() == nil {
			post(func() {
				if a.pairInvite == inv {
					a.clearInvite()
				}
			})
		}
	})
}

// pairTargetEdited invalidates the code and pin together on manual target changes.
func (a *App) pairTargetEdited() {
	s := a.getSettingsState()
	if s.target != nil && s.target.input != strings.TrimSpace(a.pairJoinAddr.Peek()) {
		s.target = nil
		a.pairJoinCode.Set("")
		a.pairErr = ""
		a.changed()
	}
}

// pairAction describes the next step without sending the code during preview.
func (a *App) pairAction() string {
	if sel := a.getSettingsState().target; sel != nil && !sel.verified {
		return L.PairReview()
	}
	return L.PairJoinBtn()
}

// pairEvidence shows the actual destination and full pin before the user authorizes a card.
func (a *App) pairEvidence() string {
	sel := a.getSettingsState().target
	if sel == nil {
		return ""
	}
	i := sel.intent
	summary := strings.TrimSpace(sel.network + "  " + strings.Join(i.Addresses, ", "))
	if sel.verified {
		summary += "\n" + L.PairVerify() + "\n" + string(i.NodeID) + "\n" + i.MyGoNodeID + "\nSHA-256  " + i.CertSHA256[:32] + "\n" + i.CertSHA256[32:]
	}
	return summary
}

// submitPair shares the desktop and mobile flow. A card always requires a separate confirmation.
func (a *App) submitPair(mobile bool) {
	if a.node == nil {
		return
	}
	s := a.getSettingsState()
	if a.locked || s.pairedName != "" || s.pairSubmitting || mobile && a.ensureMobile().pairBusy {
		return
	}
	addr := strings.TrimSpace(a.pairJoinAddr.Peek())
	sel := s.target
	if sel != nil && sel.input != addr {
		a.pairTargetEdited()
		return
	}
	code := strings.TrimSpace(a.pairJoinCode.Peek())
	n := a.node
	preview := sel != nil && !sel.verified
	s.pairSubmitting = true
	if mobile {
		a.ensureMobile().pairBusy = true
	}
	a.pairErr = ""
	a.changed()
	a.async(func() {
		var rec storage.PairedPeer
		var verified peer.PairingIntent
		var err error
		switch {
		case preview:
			verified, err = n.PreviewPairing(a.ctx, sel.intent)
		case sel != nil:
			rec, err = n.PairWithIntent(a.ctx, sel.intent, code)
		default:
			rec, err = n.PairWithPeer(a.ctx, addr, code, "")
		}
		a.later(func() {
			s.pairSubmitting = false
			if mobile {
				a.ensureMobile().pairBusy = false
			}
			if a.node != n || s.target != sel || strings.TrimSpace(a.pairJoinAddr.Peek()) != addr {
				return
			}
			if err != nil {
				switch {
				case errors.Is(err, peer.ErrPairIdentityMismatch), errors.Is(err, peer.ErrCertPinMismatch):
					s.target = nil
					a.pairJoinCode.Set("")
					a.pairJoinAddr.Set("")
					a.pairErr = L.PairIdentityChanged()
				case errors.Is(err, peer.ErrPeerRevoked):
					a.pairErr = L.ErrPeerRevoked()
				case preview:
					a.pairErr = L.PairReviewFailed()
				default:
					a.pairErr = L.PairFailed()
				}
				return
			}
			if preview {
				s.target = &pairTarget{input: addr, network: sel.network, intent: verified, verified: true}
				return
			}
			a.pairErr = ""
			s.target = nil
			a.pairJoinAddr.Set("")
			a.pairJoinCode.Set("")
			if mobile {
				ms := a.ensureMobile()
				ms.pairOpen = false
				ms.targetPeer = rec.NodeID
				a.mobileRefreshPeerPerms()
			} else {
				name := strings.TrimSpace(rec.DisplayName)
				if name == "" {
					name = L.ScopeAnotherDevice()
				}
				s.pairedName = name
				a.setSyncNotice("ok", L.NodesPairedSuccessNotice(name))
			}
			a.Refresh()
		})
	})
}

// closePairDialog releases the submitted destination without abandoning an in-flight request.
func (a *App) closePairDialog() {
	st := a.getSettingsState()
	if st.pairSubmitting {
		return
	}
	st.pairedName = ""
	st.target = nil
	a.pairJoinAddr.Set("")
	a.pairJoinCode.Set("")
	a.pairErr = ""
	a.pairOpen = false
	a.changed()
}
