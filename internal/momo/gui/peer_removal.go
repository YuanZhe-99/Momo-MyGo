package gui

import (
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
			a.stopPeerPlayback(peerID)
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
			lang:      a.effectiveLanguage(),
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

		ui.Overlay(func() {
			ui.Box().Key("remove-peer-scrim").Modal().OverlayShortcut(0, ui.KeyEscape, a.closeRemovePeerModal).OverlayShortcut(ui.Alt, ui.KeyLeft, a.closeRemovePeerModal).Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
			).Children(func() {
				a.scrollViewScoped("remove-peer-modal", string(peerID)).Role(ui.RoleDialog).Label(L.NodesRemoveTitle(peerName)).Style(
					s.Width(s.Fill), s.MaxWidth(520), s.MaxHeight(s.Fill), s.Radius(radiusDlg),
					s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
				).Children(func() {
					// Header.
					ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
						iconTile(p, icShieldAlert, 34, iconTone)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(L.NodesRemoveTitle(peerName)).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
							ui.Text(mobPlatformLabel(peerRec.Platform)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						})
						a.iconBtn("rm-peer-close", icClose, L.ActionCancel(), anyBusy, func() { a.closeRemovePeerModal() })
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
	})
}

// downgradeConfirmModalOverlay renders a lightweight confirmation dialog before
// downgrading a two-way synced library back to Stream only so accidental clicks
// do not unexpectedly unlink both computers.
func (a *App) downgradeConfirmModalOverlay() {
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
			lang:   a.effectiveLanguage(),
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

		ui.Overlay(func() {
			ui.Box().Key("downgrade-sync-scrim").Modal().OverlayShortcut(0, ui.KeyEscape, a.closeDowngradeConfirmModal).OverlayShortcut(ui.Alt, ui.KeyLeft, a.closeDowngradeConfirmModal).Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
			).Children(func() {
				ui.Column().Key("downgrade-sync-modal").Role(ui.RoleDialog).Label(L.SyncDowngradeConfirmTitle(libName)).Style(
					s.Width(s.Fill), s.MaxWidth(460), s.Radius(radiusDlg), s.Overflow(s.Clip),
					s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(sheetShadow),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
						iconTile(p, icSwitch, 32, "warn")
						ui.Text(L.SyncDowngradeConfirmTitle(libName)).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text), s.Grow(1))
						a.iconBtn("dg-sync-close", icClose, L.ActionCancel(), sst.downgradeBusy, func() { a.closeDowngradeConfirmModal() })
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
	})
}
