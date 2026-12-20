package gui

import (
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// StartDownloads binds Android services only once the application and its locale are ready.
// Side effects: opens the device queue. A failed start can be retried without closing the app.
func (a *App) StartDownloads() {
	if a.node == nil || a.node.Downloads == nil {
		return
	}
	title, body := L.AppTitle(), L.DlNotify()
	a.downloadStartFailed = a.node.Downloads.Start(a.ctx, L.DlDeviceLibrary(), func() (string, string) { return title, body }) != nil
}

// downloadsPage presents the independent desktop queue and links to device settings.
func (a *App) downloadsPage() {
	p := a.pal()
	a.paneHeader(paneHead{title: L.DlTitle(), sub: L.DlTitleHint(), lead: func() {
		ui.Icon(icDownload).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
	}, actions: func() {
		btn(p, btnOpts{key: "download-settings", label: L.DlSettings(), icon: icGear, variant: btnDefault, small: true, onClick: a.act(func() {
			a.settingsSearch.Set("")
			a.settingsTab = settingsTabDownloads
			a.settingsOpen = true
		})})
	}})
	a.scrollView("downloads-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("download-content", 880).Style(s.Padding(20)).Children(func() { a.downloadPanel(false, false) })
	})
}

// mobileDownloads keeps the transfer queue and device settings in separate scroll regions.
// Notes: Back returns to the surface that opened the preferences.
func (a *App) mobileDownloads(mc mobileColors, split, preferences bool) {
	ms := a.ensureMobile()
	key := "mob-downloads"
	if preferences {
		key = "mob-download-preferences"
	}
	a.scrollView(key).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn(key+"-body", 720).Style(s.Padding(8, 16, 0, 16), s.Gap(12),
			s.PaddingBottom(func() float32 { return mobileNavBottomPad(split, false) })).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				if preferences {
					m3IconBtn("download-back", icArrowLeft, L.ActionBack(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.mobileBack)
					ui.Text(L.DlSettings()).Style(s.FontSize(18), s.FontWeight(600), s.TextColor(mc.OnSurface), s.Grow(1))
					return
				}
				title := L.DlTitleHint()
				if split {
					title = L.DlTitle()
				}
				ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.TextColor(mc.OnSurfaceVariant))
				m3IconBtn("download-options", icGear, L.DlSettings(), mc.OnSurfaceVariant, mc.SurfaceContainer).OnClick(a.act(func() {
					ms.downloadSettings = true
					ms.returnToDownloads = true
					ms.tab = mobTabSettings
				}))
			})
			a.downloadPanel(true, preferences)
		})
	})
}

// downloadPanel mounts the requested view of the device's existing transfer service.
func (a *App) downloadPanel(mobile, preferences bool) {
	if a.node == nil || a.node.Downloads == nil {
		return
	}
	show(a, func() bool { return a.downloadStartFailed }, func(failed bool) {
		if failed {
			ui.Text(L.DlEngine())
			ui.Button(L.DlRetry()).Key("retry-download-service").OnClick(a.act(a.StartDownloads))
			return
		}
		panel := mediagui.DownloadPanel{Center: a.node.Downloads.Center, Window: a.window, Text: downloadText, Lifetime: a.ctx, Open: func(task string) { a.openDownload(task, mobile) }}
		if preferences {
			panel.Preferences()
			return
		}
		if a.downloadDraft == nil {
			a.downloadDraft = &mediagui.DownloadDraft{}
		}
		panel.Transfers(a.downloadDraft)
	})
}

// openDownload fetches the indexed edition, then enters the host's standard player and details workflow.
func (a *App) openDownload(task string, mobile bool) {
	a.touchActivity()
	a.async(func() {
		ids, e := a.node.Store().DownloadFileIDs(a.ctx, task)
		if e != nil || len(ids) == 0 {
			return
		}
		file, e := a.node.Store().GetMediaFile(a.ctx, ids[0])
		if e != nil {
			return
		}
		a.later(func() {
			if a.locked || a.ctx.Err() != nil {
				return
			}
			if mobile {
				ms := a.ensureMobile()
				if ms.tab != mobTabDownloads || ms.playing || ms.detailOpen {
					return
				}
				a.selectMobileTab(mobTabLibrary)
				a.openMobileWork(file.MediaID)
				a.selectedEd = file.EditionID
			} else if a.page == pageDownloads {
				a.openWorkEdition(file.MediaID, file.EditionID)
			}
		})
	})
}

// changeDownloadGrant persists one peer's download bit independently of stream and sync choices.
func (a *App) changeDownloadGrant(peer identity.NodeID, lib identity.LibraryID, next bool) {
	if a.node == nil {
		return
	}
	a.async(func() {
		e := a.node.SetDownloadGrant(a.ctx, peer, lib, next)
		a.later(func() {
			a.downloadGrantError = ""
			if e != nil {
				a.downloadGrantError = lib
			}
			a.Refresh()
		})
	})
}
