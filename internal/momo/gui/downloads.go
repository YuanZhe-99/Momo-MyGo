package gui

import (
	"context"
	"runtime"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// StartDownloads captures localized copy on the UI thread and submits one setup job.
// Mobile setup waits for visibility. Published transfers retain their node lifetime.
func (a *App) StartDownloads() {
	if a.node == nil || a.node.Downloads == nil || a.downloadStarting || a.quitting || a.ctx.Err() != nil {
		return
	}
	a.downloadStarting = true
	a.downloadStartFailed = false
	ctx := a.ctx
	var cancel context.CancelFunc = func() {}
	if runtime.GOOS == "android" {
		var ok bool
		ctx, cancel, ok = a.node.BackgroundWorkContext(a.ctx)
		if !ok {
			cancel()
			previous := a.firstForeground
			a.OnFirstForeground(func() {
				if previous != nil {
					previous()
				}
				a.downloadStarting = false
				a.StartDownloads()
			})
			return
		}
	}
	name := L.DlDeviceLibrary()
	copyText := &a.downloadNotice
	copyText.Store(&[2]string{L.AppTitle(), L.DlNotify()})
	service := a.node.Downloads
	// Start tracks its own worker. Keep synchronous main-thread dispatch outside
	// that worker so closing the node can never wait for a UI callback.
	a.async(func() {
		err := service.Start(ctx, name, func() (string, string) { words := copyText.Load(); return words[0], words[1] })
		interrupted := ctx.Err() != nil
		cancel()
		a.laterQuiet(func() {
			if a.quitting || a.ctx.Err() != nil {
				return
			}
			a.downloadStarting = false
			if err != nil && interrupted && runtime.GOOS == "android" {
				a.StartDownloads()
			} else {
				a.downloadStartFailed = err != nil
			}
			a.changed()
		})
	})
}

// downloadsPage presents the independent desktop queue and links to device settings.
func (a *App) downloadsPage() {
	p := a.pal()
	a.paneHeader(paneHead{title: L.DlTitle(), sub: L.DlTitleHint(), lead: func() {
		ui.Icon(icDownload).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
	}, actions: func() {
		btn(p, btnOpts{key: "download-settings", label: L.DlSettings(), icon: icGear, variant: btnDefault, small: true, onClick: a.act(func() {
			a.selectSetting(settingsTabDownloads, "")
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
	show(a, func() [2]bool { return [2]bool{a.downloadStarting, a.downloadStartFailed} }, func(state [2]bool) {
		if state[0] {
			ui.Text(L.DlTitleHint())
			return
		}
		if state[1] {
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
		panel.TransfersWithSearch(a.downloadDraft, L.MagSearch(), a.act(func() { a.findResources("", "", "") }))
	})
}

// openDownload fetches the indexed edition, then enters the host's standard player and details workflow.
func (a *App) openDownload(task string, mobile bool) {
	a.touchActivity()
	var queue *mediagui.DownloadDraft
	if a.resourceActive() {
		queue = a.resources.queue
	}
	draft := a.downloadDraft
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	// The shorter read context ends when the worker posts its result. The page
	// can still be closed and reopened before that result reaches the UI.
	pageLifetime, post := a.pageCtx, ui.Current().Post
	a.runRead(func() {
		defer cancel()
		ids, e := a.node.Store().DownloadFileIDs(ctx, task)
		if e != nil || len(ids) == 0 {
			return
		}
		file, e := a.node.Store().GetMediaFile(ctx, ids[0])
		if e != nil || ctx.Err() != nil {
			return
		}
		post(func() {
			if pageLifetime.Err() != nil || a.locked || !a.canReadPage() || a.downloadDraft != draft || a.nav.resourceCovered {
				return
			}
			if a.resourceActive() != (queue != nil) || queue != nil && a.resources.queue != queue {
				return
			}
			if mobile {
				ms := a.ensureMobile()
				if ms.playing || queue == nil && (ms.tab != mobTabDownloads || ms.detailOpen) {
					return
				}
				a.openMobileWorkEdition(file.MediaID, file.EditionID)
			} else if queue != nil || a.page == pageDownloads {
				a.openWorkEdition(file.MediaID, file.EditionID)
			}
		})
	})
}
