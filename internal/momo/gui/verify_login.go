package gui

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// approvedCookies narrows first-party cookies to the original HTTPS host.
func (v *verificationWindow) approvedCookies(values []mygo.Cookie) []http.Cookie {
	var records []http.Cookie
	for _, c := range values {
		records = append(records, mediagui.HTTPBrowserCookie(c))
	}
	return web.HostCookies(v.host, v.domains, records)
}

// loginStorageHint tells the user what confirmation permits on this device.
func (a *App) loginStorageHint() string {
	if a.node != nil && a.node.WebsiteLogins().Persistent() {
		return L.SiteLoginPersistent()
	}
	return L.SiteLoginTemporary()
}

// fetchLoginControls excludes API credentials and data files from interactive sign-in.
func (a *App) fetchLoginControls(p *palette, sp fetch.SiteSpec, enabled, mobile bool) {
	if sp.ID == "gfriends" || sp.AuthMode == fetch.SiteAuthAPIKey || verificationURL(sp, sp.ProbeURL) == "" {
		return
	}
	a.loginControls(p, "fetch:"+sp.ID, localizedSiteLabel(sp), sp.ProbeURL, verificationDomains(sp), enabled, mobile)
}

// loginControls presents a site action or the shared clear-all action (empty key).
func (a *App) loginControls(p *palette, site, label, target string, domains []string, enabled, mobile bool) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	key, clearLabel := "login-"+site, L.SiteLoginClear()
	if site == "" {
		ui.Text(a.loginStorageHint()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
	}
	ui.Row().Key(key).Style(s.Align(s.Center), s.Wrap(true), s.Gap(onlineSmallGap), s.Width(s.Fill)).Children(func() {
		button := func(suffix, text string, action func()) {
			b := btn(p, btnOpts{key: key + suffix, label: text, small: !mobile, disabled: a.locked || st.clearingLogin || st.credentialBusy, onClick: a.act(action)})
			if mobile {
				b.Style(s.MinHeight(onlineTouchH))
			}
		}
		if site == "" {
			clearLabel = L.SiteLoginClearAll()
		} else {
			u, err := url.Parse(target)
			if err != nil || u.Hostname() == "" {
				return
			}
			values, _ := a.node.WebsiteLogins().Load(site, u.Hostname())
			if len(values) > 0 {
				ui.Text(L.SiteLoginStored()).Style(s.TextColor(p.muted), s.FontSize(fontSmall))
			}
			if enabled {
				button("-open", L.SiteLogin(), func() {
					st.loginNotice, st.confirmLoginClear = "", ""
					if other := st.verification; other != nil {
						a.showVerificationWindow(other)
						return
					}
					if !a.openPrivateSite(label, target, domains, site, true, func(_ []mygo.Cookie, err error) {
						if err != nil {
							st.loginNotice = L.SiteLoginFailed()
						} else {
							st.loginNotice = label + " · " + L.SiteLoginStored()
						}
						a.changed()
					}) {
						st.loginNotice = L.VerifyFlowUnavailable()
					}
				})
			}
		}
		if st.confirmLoginClear == key {
			button("-confirm", L.SiteLoginConfirm()+" · "+clearLabel, func() {
				if st.confirmLoginClear == key {
					a.clearWebsiteLogin(site)
				}
			})
			button("-cancel", L.ActionCancel(), func() { st.confirmLoginClear = "" })
		} else {
			button("-clear", clearLabel, func() { st.confirmLoginClear = key })
		}
	})
	if site == "" && st.loginNotice != "" {
		ui.Text(st.loginNotice).Style(s.Width(s.Fill), s.TextColor(p.text), s.FontSize(fontSmall))
	}
}

// clearWebsiteLogin revokes visible, idle and persisted credentials for one
// source or all sources. API keys and other websites' sessions stay intact.
func (a *App) clearWebsiteLogin(site string) {
	st, n := a.getManageState(), a.node
	if n == nil || a.locked || st.clearingLogin || st.credentialBusy {
		return
	}
	st.confirmLoginClear, st.loginNotice, st.clearingLogin = "", "", true
	if site == "" {
		a.clearVerifications()
	} else if id, ok := strings.CutPrefix(site, "fetch:"); ok {
		a.forgetVerification(id)
	} else if v := st.verification; v != nil && v.site == site {
		a.closeVerification()
	}
	st.verifyCookie.Set("")
	st.verifyManual = ""
	if site == "" || site == "fetch:"+a.fetchCredProv {
		a.fetchCredKey.Set("")
		a.fetchCredProv = ""
	}
	var sources []string
	for _, id := range []string{webmedia.MissAV, webmedia.Jable, webmedia.Mag18} {
		if site != "" && site != "online:"+id {
			continue
		}
		if a.webPlayerActive() && a.webPlayer.ref.AdapterID == id {
			a.closeWebPlayer()
		}
		if a.webClient != nil && a.webClient.Enabled(id) {
			sources = append(sources, id)
			a.webClient.SetEnabled(id, false)
		}
	}
	client := a.webClient
	a.async(func() {
		var err error
		if site == "" {
			err = n.WebsiteLogins().ClearAll(a.ctx)
		} else {
			err = n.WebsiteLogins().Clear(a.ctx, site)
		}
		for _, specs := range fetch.SiteSpecsByGroup() {
			for _, sp := range specs {
				if sp.AuthMode == fetch.SiteAuthOptionalCookie && (site == "" || site == "fetch:"+sp.ID) && n.HasFetchCredential(sp.ID) {
					if e := n.DeleteFetchCredential(a.ctx, sp.ID); e != nil {
						err = e
					}
				}
			}
		}
		a.later(func() {
			st.clearingLogin = false
			if a.node != n {
				return
			}
			if client == a.webClient {
				for _, id := range sources {
					client.SetEnabled(id, !a.prefs.Sites[id].Disabled)
				}
			}
			if !a.locked {
				st.loginNotice = L.SiteLoginCleared()
				if err != nil {
					st.loginNotice = L.SiteLoginFailed()
				}
			}
			a.changed()
		})
	})
}

// saveBrowserLogin writes only cookies from an explicitly approved private
// view. Closing the view cancels the write, and a clear invalidates its revision.
func (a *App) saveBrowserLogin(v *verificationWindow, values []mygo.Cookie, done func(error)) {
	st, n := a.getManageState(), a.node
	if st.verification != v || a.locked || n == nil {
		return
	}
	records := v.approvedCookies(values)
	if len(records) == 0 {
		done(web.ErrVerification)
		return
	}
	parent := a.ctx
	if v.request != nil {
		parent = v.request
	}
	ctx, cancel := context.WithCancel(parent)
	prev := v.cancel
	v.cancel = func() {
		cancel()
		if prev != nil {
			prev()
		}
	}
	v.checking = true
	site, host, revision := v.site, v.host, v.revision
	a.changed()
	a.async(func() {
		err := n.WebsiteLogins().Save(ctx, site, host, records, revision)
		if id, ok := strings.CutPrefix(site, "fetch:"); ok && err == nil && ctx.Err() == nil {
			n.FetchEngine().ClearSkippedSite(id)
			if n.HasFetchCredential(id) {
				err = n.DeleteFetchCredential(ctx, id)
			}
		}
		a.later(func() {
			defer cancel()
			if st.verification != v || a.locked || a.node != n {
				return
			}
			if ctx.Err() != nil {
				a.closeVerification()
				a.changed()
				return
			}
			v.cancel = prev
			if err == nil {
				v.revision++
			}
			done(err)
		})
	})
}

// finishCookieCheck hands a confirmed private session to the requesting source.
func (a *App) finishCookieCheck(v *verificationWindow, values []mygo.Cookie, err error) {
	st := a.getManageState()
	if st.verification != v || a.locked || a.ctx.Err() != nil {
		return
	}
	finish := func(saveErr error) {
		st.verification = nil
		v.cancel = nil // The requesting route still owns its retry context.
		_ = v.Close()
		if v.signIn {
			if id, ok := strings.CutPrefix(v.site, "fetch:"); ok {
				st.verified.Forget(id)
			}
			if id, ok := strings.CutPrefix(v.site, "online:"); ok && a.webClient != nil && a.webClient.Enabled(id) && saveErr == nil {
				a.webClient.SetEnabled(id, false)
				a.webClient.SetEnabled(id, true)
			}
			err = saveErr
		}
		if !v.signIn && saveErr != nil && len(values) > 0 {
			st.loginNotice = L.SiteLoginFailed()
		}
		var approved []mygo.Cookie
		if !v.signIn && err == nil {
			for _, record := range v.approvedCookies(values) {
				approved = append(approved, mediagui.BrowserCookie(record))
			}
		}
		v.done(approved, err)
		a.changed()
	}
	if err != nil || !v.signIn && !strings.HasPrefix(v.site, "online:") {
		finish(err)
		return
	}
	a.saveBrowserLogin(v, values, finish)
}
