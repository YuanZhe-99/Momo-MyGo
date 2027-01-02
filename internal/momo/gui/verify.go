package gui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mobileWorkFetch offers local metadata lookup separately from remote actions and downloads.
func (a *App) mobileWorkFetch(mc mobileColors, d *core.WorkDetail, lib identity.LibraryID) {
	show(a, func() uint64 { return a.rev.Get() }, func(uint64) {
		m3TonalBtn(mc, "mob-work-fetch", icGlobe, L.WorkFetchSingle(), a.isWorkFetching(d.Work.MediaID)).Style(s.Width(s.Fill)).OnClick(func() {
			a.runWorkFetch(d, L.WorkFetchSingle(), fetch.FetchOptions{LibraryID: lib, Mode: fetch.ModeFillMissing, DownloadMedia: true})
		})
		if a.workDetailNotice != "" {
			ui.Text(a.workDetailNotice).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(mc.OnSurfaceVariant))
		}
		a.verifyPanel(a.pal(), a.getManageState(), "mobile-work", a.node.ListWorkFetchChallenges(d.Work.MediaID))
	})
}

// sourcePurpose separates metadata providers from local website preferences.
func (a *App) sourcePurpose(p *palette, st *manageOpsState, mobile bool) {
	ui.Row().Key("source-purpose").Style(s.Width(s.Fill), s.Gap(onlineSmallGap), s.Wrap(true)).Children(func() {
		for _, tab := range []struct{ id, label string }{{"", L.VerifyFlowMetadata()}, {"online", L.VerifyFlowOnline()}, {"resources", L.VerifyFlowDownloads()}} {
			variant := btnGhost
			if st.srcTab == tab.id {
				variant = btnPrimary
			}
			control := btn(p, btnOpts{key: "purpose-" + tab.id, label: tab.label, variant: variant, small: !mobile, onClick: a.act(func() {
				if st.srcTab != tab.id {
					st.srcTab = tab.id
					st.verifyManual = ""
					st.verifyCookie.Set("")
					a.fetchCredKey.Set("")
					a.fetchCredProv = ""
				}
			})})
			control.AccessSelected(st.srcTab == tab.id)
			if mobile {
				control.Style(s.MinHeight(onlineTouchH))
			}
		}
	})
	if st.srcTab == "" {
		return
	}
	sources, notice := filmSources, L.WebConsent()
	if st.srcTab == "resources" {
		sources = []string{webmedia.Mag18}
		notice = L.MagNotice()
	}
	ui.Text(notice).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
	for _, source := range sources {
		name := siteLabel(source)
		hostName := a.siteClient().Name(source)
		ui.Row().Key("permission-"+source).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineGap), s.MinHeight(onlineTouchH)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(s.TextColor(p.text), s.FontWeight(600))
				ui.Text(L.WebAllow()).Style(s.TextColor(p.muted), s.FontSize(fontSmall))
			})
			toggleSwitch("source-access-"+source, a.siteClient().Enabled(source), a.locked, func(enabled bool) { a.setSiteEnabled(source, enabled) }).Label(name)
		})
		if source == webmedia.Mag18 {
			continue
		}
		if st.siteInputs == nil {
			st.siteInputs = make(map[string]*ui.Signal[string])
		}
		if st.siteInputs[source] == nil {
			st.siteInputs[source] = ui.NewSignal(hostName)
		}
		input := st.siteInputs[source]
		save := func() {
			host, ok := webmedia.Domain(source, input.Peek())
			if !ok || a.locked {
				return
			}
			a.saveSite(source, host, a.siteClient().Enabled(source))
			input.Set(host)
		}
		ui.Row().Key("domain-"+source).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
			ui.TextInput(input).Placeholder(webmedia.Name(source)).OnSubmit(save).Key("domain-input-"+source).Label(L.WebDomain()+" · "+name).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(onlineTouchH))
			ui.Button(L.ActionSave()).Key("domain-save-" + source).Disabled(func() bool {
				host, ok := webmedia.Domain(source, input.Get())
				return !ok || host == hostName || a.locked
			}).OnClick(save).Style(s.MinHeight(onlineTouchH))
		})
	}
	if st.srcTab == "online" {
		ui.Text(L.WebDomainHint()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
	}
}

// sourceChoices keeps touch targets readable even when translated labels need another row.
func sourceChoices(p *palette, key string, mobile bool, opts []segOpt) {
	if !mobile {
		segControl(p, key, opts)
		return
	}
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		for _, o := range opts {
			variant := btnDefault
			if o.active {
				variant = btnPrimary
			}
			btn(p, btnOpts{key: o.key, label: o.label, variant: variant, onClick: o.onClick}).AccessSelected(o.active).Style(s.MinHeight(onlineTouchH))
		}
	})
}

// lookupLabel maps a classified response to safe copy without exposing error details.
func lookupLabel(status string) string {
	switch status {
	case "matched":
		return L.VerifyFlowMatched()
	case "no_match":
		return L.VerifyFlowNoMatch()
	case "verification_required":
		return L.SourceStatusNeedsVerify()
	case "blocked":
		return L.SourceStatusBlocked()
	case "waiting_auth":
		return L.VerifyFlowLogin()
	case "rate_limited":
		return L.SourceStatusRateLimited()
	case "layout_changed":
		return L.VerifyFlowLayout()
	case "network_error":
		return L.SourceStatusError()
	default:
		return L.SourceStatusUnverified()
	}
}

// siteLookupRow displays the last metadata operation independently of probe status.
func (a *App) siteLookupRow(p *palette, sp fetch.SiteSpec, status fetch.SiteStatus) {
	label := lookupLabel(status.LastLookup)
	if !status.LastLookupAt.IsZero() {
		label += " · " + status.LastLookupAt.Local().Format("2006-01-02 15:04")
	}
	if status.NeedsVerify {
		label = L.SourceStatusNeedsVerify()
	}
	ui.Row().Key("lookup-"+sp.ID).Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(onlineSmallGap, onlinePad), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		ui.Text(localizedSiteLabel(sp)).Style(s.FontWeight(600), s.TextColor(p.text))
		ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
	})
}

// verificationWindow associates one untrusted webview with one outstanding site generation.
type verificationWindow struct {
	window     *mygo.Window
	mobile     *mediagui.SiteVerification
	label      string
	done       func([]mygo.Cookie, error)
	cancel     func()
	generation string
	recheck    func()
	checking   bool
}

// verificationURL accepts only a built-in site's declared HTTPS origin.
func verificationURL(sp fetch.SiteSpec, raw string) string {
	base, err := url.Parse(sp.ProbeURL)
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(base.Host, u.Host) || u.Fragment != "" {
		return ""
	}
	return u.String()
}

// retryCookies uses only unexpired root cookies for this host. A batch can span several paths.
func retryCookies(cookies []mygo.Cookie, host string, now time.Time) string {
	var values []string
	for _, c := range cookies {
		if !strings.EqualFold(strings.TrimPrefix(c.Domain, "."), host) || c.Path != "" && c.Path != "/" || !c.Expires.IsZero() && !c.Expires.After(now) {
			continue
		}
		cookie := http.Cookie{Name: c.Name, Value: c.Value}
		if cookie.Valid() == nil {
			values = append(values, cookie.String())
		}
	}
	return strings.Join(values, "; ")
}

// closeVerification abandons pending browser handoff and clears unsubmitted secrets.
func (a *App) closeVerification() {
	st := a.getManageState()
	st.verifyManual = ""
	st.verifyCookie.Set("")
	if a.fetchCredKey != nil {
		a.fetchCredKey.Set("")
	}
	a.fetchCredProv = ""
	if v := st.verification; v != nil {
		st.verification = nil
		if v.cancel != nil {
			v.cancel()
		}
		if v.mobile != nil {
			v.mobile.Close()
		} else if v.window != nil {
			v.window.Destroy()
		}
	}
}

// privateSiteWindow handles MyGo's native startup failure when an isolated webview is unavailable.
func privateSiteWindow(opts mygo.WindowOptions) (w *mygo.Window) {
	defer func() {
		if failure := recover(); failure != nil {
			if msg, ok := failure.(string); !ok || !strings.HasPrefix(msg, "mygo: cannot create window:") {
				panic(failure)
			}
		}
	}()
	return mygo.NewWindow(opts)
}

// openVerification launches a visible site page with no IPC, popups, downloads or cross-origin navigation.
// Closing it submits the original request again. The browser cannot mark a lookup successful.
func (a *App) openVerification(ch fetch.PendingChallenge, sp fetch.SiteSpec) {
	if a.locked || sp.ID != ch.SiteID || sp.AuthMode != fetch.SiteAuthOptionalCookie || verificationURL(sp, ch.URL) == "" {
		return
	}
	st := a.getManageState()
	if v := st.verification; v != nil && v.generation == ch.Generation {
		if v.window != nil {
			v.window.Focus()
		}
		return
	}
	post := ui.Current().Post
	if a.openPrivateSite(localizedSiteLabel(sp), ch.URL, func(cookies []mygo.Cookie, err error) {
		post(func() {
			if a.locked || a.ctx.Err() != nil {
				return
			}
			if err != nil {
				st.verifyFailure[ch.SiteID] = L.VerifyFlowFallback()
				a.changed()
				return
			}
			u, _ := url.Parse(ch.URL)
			a.submitVerification(ch, retryCookies(cookies, u.Hostname(), time.Now()), false)
		})
	}) {
		v := st.verification
		v.generation = ch.Generation
		// Capture the approved surface before scheduling reads outside the UI thread.
		surface := v.mobile
		var page *mygo.Page
		if v.window != nil {
			surface = &mediagui.SiteVerification{}
			page = v.window.Page()
		}
		if read := surface.MetadataReader(page, ch.URL); read != nil {
			v.recheck = func() { a.recheckInWindow(v, ch, read) }
		}
	} else {
		st.verifyFailure[ch.SiteID] = L.VerifyFlowFallback()
		a.changed()
	}
}

// recheckInWindow keeps a single verified view alive until the pending reads finish or the user cancels.
// Matching a page and committing a field are separate operations owned by the original Fetch task.
func (a *App) recheckInWindow(v *verificationWindow, ch fetch.PendingChallenge, read func(context.Context, string, int64) (string, int, error)) {
	st := a.getManageState()
	if st.verification != v || a.locked || a.ctx.Err() != nil || v.checking || st.verifyBusy[ch.SiteID] || a.mobile != nil && a.mobile.background {
		return
	}
	node := a.node
	ctx, cancel := context.WithCancel(a.ctx)
	v.cancel, v.checking = cancel, true
	st.verifyBusy[ch.SiteID] = true
	st.srcNotice = ""
	delete(st.verifyFailure, ch.SiteID)
	a.changed()
	a.async(func() {
		matched, missed, err := node.RecheckFetchInBrowser(ctx, ch.SiteID, ch.Generation, read)
		a.later(func() {
			delete(st.verifyBusy, ch.SiteID)
			if st.verification != v || ctx.Err() != nil || a.locked {
				cancel()
				return
			}
			if matched+missed > 0 {
				st.srcNotice, st.srcNoticeTone = L.VerifyFlowCounts(ch.Label, matched, missed), "ok"
			}
			if err != nil {
				st.verifyFailure[ch.SiteID] = L.VerifyFlowFailed()
				st.srcNoticeTone = "warn"
				// A second gate may depend on the first page's private session. Give it back
				// to the user only for the same site, and never submit another check automatically.
				if errors.Is(err, fetch.ErrAccessBlocked) || errors.Is(err, fetch.ErrUnauthorized) {
					for _, next := range a.node.ListFetchChallenges() {
						if next.SiteID != ch.SiteID || next.Generation == ch.Generation || next.Rechecking || next.AffectedWorks == 0 || next.LastError != "verification_required" && next.LastError != "waiting_auth" {
							continue
						}
						spec, known := fetch.SiteSpecByID(next.SiteID)
						if !known || verificationURL(spec, next.URL) == "" {
							break
						}
						cancel()
						v.generation, v.checking, v.cancel = next.Generation, false, nil
						v.recheck = func() { a.recheckInWindow(v, next, read) }
						if v.window != nil {
							v.window.Show()
							v.window.Focus()
						}
						a.changed()
						return
					}
				}
			}
			a.closeVerification()
			a.Refresh()
		})
	})
}

// privateSiteAvailable checks desktop runtime availability. Android checks profile support when opening.
func privateSiteAvailable() bool {
	return runtime.GOOS == "android" || mygo.App.IsReady() && (runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux") && mygo.WebViewAvailable()
}

// verificationHint describes the action that submits a private check on the current platform.
func (a *App) verificationHint() string {
	if a.mobile != nil {
		return L.VerifyFlowMobileHint()
	}
	return L.VerifyFlowPrivateHint()
}

// openPrivateSite opens a caller-approved HTTPS origin in a visible, isolated, untrusted view.
// A metadata reader can keep this view open. Cookie handoff is restricted to the original target.
func (a *App) openPrivateSite(label, target string, done func([]mygo.Cookie, error)) bool {
	if a.locked || !privateSiteAvailable() || a.ctx.Err() != nil {
		return false
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return false
	}
	st := a.getManageState()
	if st.verification != nil {
		if st.verification.window != nil {
			st.verification.window.Focus()
		}
		return false
	}
	if a.mobile != nil {
		if a.mobile.background {
			return false
		}
		v := &verificationWindow{label: label, done: done}
		view, err := mediagui.NewSiteVerification(target, a.laterQuiet, func() { a.finishMobileCheck(v, webmedia.ErrNetwork) })
		if err != nil {
			return false
		}
		v.mobile = view
		st.verification = v
		a.changed()
		return true
	}
	session := mygo.NewEphemeralSession()
	w := privateSiteWindow(mygo.WindowOptions{Title: label + " · " + L.SourcesVerifyBannerTitle(), Width: 720, Height: 680, URL: target, ContentProtection: true, Page: mygo.PageOptions{Session: session, Untrusted: true}})
	if w == nil {
		return false
	}
	v := &verificationWindow{window: w}
	st.verification = v
	w.Page().OnWillNavigate(func(event *mygo.NavigateEvent) {
		to, err := url.Parse(event.URL)
		if err != nil || to.Scheme != "https" || to.User != nil || !strings.EqualFold(to.Host, u.Host) {
			event.PreventDefault()
		}
	})
	w.Page().OnPageTitleUpdated(func(event *mygo.TitleEvent) { event.PreventDefault() })
	w.OnClose(func(e *mygo.CloseEvent) {
		if st.verification != v || a.locked || e.Quitting || a.ctx.Err() != nil {
			return
		}
		if v.recheck != nil {
			e.PreventDefault()
			w.Hide()
			v.recheck()
			return
		}
		// Read before the last page closes, which destroys the in-memory store.
		cookies, err := session.Cookies.List(mygo.CookieFilter{URL: target})
		if st.verification != v || a.locked || a.ctx.Err() != nil {
			return
		}
		st.verification = nil
		done(cookies, err)
	})
	w.OnClosed(func() {
		if st.verification == v {
			if v.cancel != nil {
				v.cancel()
			}
			st.verification = nil
		}
	})
	return true
}

// finishMobileCheck accepts one explicit recheck while the original private surface is still active.
func (a *App) finishMobileCheck(v *verificationWindow, err error) {
	st := a.getManageState()
	if st.verification != v || a.locked || a.mobile == nil || a.mobile.background || a.ctx.Err() != nil {
		return
	}
	if v.recheck != nil {
		if err == nil {
			v.recheck()
		} else {
			a.closeVerification()
			a.changed()
			v.done(nil, err)
		}
		return
	}
	st.verification = nil
	var values []mygo.Cookie
	if err == nil {
		values, err = v.mobile.Cookies()
	}
	v.mobile.Close()
	a.changed()
	v.done(values, err)
}

// mobileSiteCheck keeps verification inside the current activity and above its interrupted route.
func (a *App) mobileSiteCheck(v *verificationWindow) {
	ui.Column().Key("mobile-site-check").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(onlineGap), s.Gap(onlineSmallGap), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			btn(a.pal(), btnOpts{key: "verify-cancel", label: L.ActionCancel(), onClick: a.mobileBack}).Style(s.Height(onlineTouchH))
			ui.Text(v.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			show(a, func() bool { return v.checking }, func(checking bool) {
				if checking {
					ui.Spinner().Style(s.Size(onlineChipH))
					return
				}
				btn(a.pal(), btnOpts{key: "verify-recheck", label: L.SourcesVerifyResume(), variant: btnPrimary, onClick: func() { a.finishMobileCheck(v, nil) }}).Style(s.Height(onlineTouchH))
			})
		})
		ui.NativeView(v.mobile.View()).Key("verify-webview").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	})
}

// submitVerification retries only the original generation, outside the UI thread.
func (a *App) submitVerification(ch fetch.PendingChallenge, cookie string, skip bool) {
	st := a.getManageState()
	if a.locked || a.node == nil || st.verifyBusy[ch.SiteID] {
		return
	}
	if st.verification != nil && st.verification.generation == ch.Generation {
		a.closeVerification()
	}
	st.verifyCookie.Set("")
	st.verifyManual = ""
	delete(st.verifyFailure, ch.SiteID)
	st.verifyBusy[ch.SiteID] = true
	st.srcNotice = ""
	a.changed()
	a.async(func() {
		var err error
		if skip {
			err = a.node.SkipFetchChallenge(a.ctx, ch.SiteID)
		} else {
			err = a.node.RecheckFetchChallenge(a.ctx, ch.SiteID, ch.Generation, cookie)
		}
		a.later(func() {
			delete(st.verifyBusy, ch.SiteID)
			if err != nil {
				st.verifyFailure[ch.SiteID] = L.VerifyFlowFailed()
			} else if skip {
				st.srcNotice, st.srcNoticeTone = L.SourcesVerifySkipped(ch.Label), "warn"
			} else {
				st.srcNotice, st.srcNoticeTone = L.SourcesVerifyResumed(ch.Label), "ok"
				if result := a.node.ListFetchSiteStatuses()[ch.SiteID].LastLookup; result == "matched" || result == "no_match" {
					st.srcNotice += " · " + lookupLabel(result)
				}
			}
			a.Refresh()
		})
	})
}

// verifyPanel presents the same site queue on Sources, Tasks and affected works.
func (a *App) verifyPanel(p *palette, st *manageOpsState, key string, list []fetch.PendingChallenge) {
	if len(list) == 0 {
		return
	}
	sectionGroupHeader(p, L.SourcesVerifyBannerTitle(), "", "", nil)
	for _, ch := range list {
		sp, known := fetch.SiteSpecByID(ch.SiteID)
		if known {
			ch.Label = localizedSiteLabel(sp)
		} else {
			ch.Label = localizedProviderName(ch.GroupID, L.SourcesGroupCustom())
		}
		target := verificationURL(sp, ch.URL)
		manual := target != "" && sp.AuthMode == fetch.SiteAuthOptionalCookie && ch.AffectedWorks > 0
		private := manual && privateSiteAvailable()
		busy := ch.Rechecking || st.verifyBusy[ch.SiteID]
		prefix := key + "-verify-" + ch.SiteID
		ui.Column().Key(prefix).Style(s.Width(s.Fill), s.Padding(onlineGap), s.Radius(radiusCard), s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder), s.Gap(onlineSmallGap)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineGap), s.Wrap(true)).Children(func() {
				iconTile(p, icShieldAlert, onlineChipH, "warn")
				ui.Text(ch.Label).Style(s.FontWeight(600), s.TextColor(p.text))
				if ch.AffectedWorks > 0 {
					ui.Text(L.VerifyFlowAffected(ch.AffectedWorks)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
			})
			hint := L.VerifyFlowFallback()
			if target == "" {
				hint = L.SourcesVerifyNeededHint()
			} else if private {
				hint = a.verificationHint()
			}
			if failure := st.verifyFailure[ch.SiteID]; failure != "" {
				hint = failure
			}
			if ch.LastError != "" {
				hint = lookupLabel(ch.LastError) + " · " + hint
			}
			if ch.AffectedWorks == 0 {
				hint = L.SourceStatusNeedsVerify()
			}
			if busy {
				hint = L.VerifyFlowChecking()
			}
			ui.Text(hint).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.text))
			if manual && st.verifyManual == ch.Generation {
				ui.TextInput(st.verifyCookie).Password(true).Placeholder(L.SourcesVerifyCookiePlaceholder()).Key(prefix + "-manual-input").Style(s.Width(s.Fill))
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap), s.Wrap(true)).Children(func() {
				if private {
					btn(p, btnOpts{key: prefix + "-private", label: L.VerifyFlowPrivate(), variant: btnPrimary, disabled: busy, onClick: func() { a.openVerification(ch, sp) }})
				}
				if target != "" {
					btn(p, btnOpts{key: prefix + "-browser", label: L.SourcesVerifyOpenBrowser(), icon: icExternal, disabled: busy, onClick: func() { a.openExternalHTTP(target); st.verifyFailure[ch.SiteID] = L.VerifyFlowFallback(); a.changed() }})
				}
				if ch.AffectedWorks > 0 {
					btn(p, btnOpts{key: prefix + "-resume", label: L.SourcesVerifyResume(), variant: btnDefault, disabled: busy, onClick: func() {
						var ck string
						if manual && st.verifyManual == ch.Generation {
							ck = strings.TrimSpace(st.verifyCookie.Peek())
						}
						a.submitVerification(ch, ck, false)
					}})
				}
				if manual {
					btn(p, btnOpts{key: prefix + "-manual", label: L.VerifyFlowManual(), variant: btnGhost, disabled: busy, onClick: a.act(func() {
						st.verifyCookie.Set("")
						if st.verifyManual == ch.Generation {
							st.verifyManual = ""
						} else {
							st.verifyManual = ch.Generation
						}
					})})
				}
				btn(p, btnOpts{key: prefix + "-skip", label: L.SourcesVerifySkip(), variant: btnGhost, disabled: busy, onClick: func() { a.submitVerification(ch, "", true) }})
				if len(ch.TaskIDs) == 1 {
					btn(p, btnOpts{key: prefix + "-cancel", label: L.VerifyFlowCancel(), variant: btnGhost, onClick: func() {
						a.closeVerification()
						a.async(func() { _ = a.node.CancelTask(a.ctx, ch.TaskIDs[0]); a.later(a.Refresh) })
					}})
				}
			})
		})
	}
}
