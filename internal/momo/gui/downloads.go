package gui

import (
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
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

// downloadsPage keeps transfers accessible from the task center without mixing their bulk controls.
func (a *App) downloadsPage() {
	p := a.pal()
	a.paneHeader(paneHead{title: L.TasksTitle(), sub: L.DlTitleHint(), actions: func() {
		btn(p, btnOpts{key: "return-tasks", label: L.NavTasks(), icon: icActivity, variant: btnDefault, small: true, onClick: func() { a.navigateTo(pageTasks) }})
	}})
	a.scrollView("downloads-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880), s.Padding(20)).Children(func() { a.downloadPanel(false) })
	})
}

// downloadPanel presents the current device and authorized destinations in the active window.
func (a *App) downloadPanel(mobile bool) {
	if a.node == nil || a.node.Downloads == nil {
		return
	}
	show(a, func() bool { return a.downloadStartFailed }, func(failed bool) {
		if failed {
			ui.Text(L.DlEngine())
			ui.Button(L.DlRetry()).Key("retry-download-service").OnClick(a.act(a.StartDownloads))
			return
		}
		mediagui.DownloadPanel{Center: a.node.Downloads.Center, Window: a.window, Text: downloadText, Lifetime: a.ctx, Open: func(task string) { a.openDownload(task, mobile) }}.View()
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
				if ms.tab != mobTabSettings || ms.playing || ms.detailOpen {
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
