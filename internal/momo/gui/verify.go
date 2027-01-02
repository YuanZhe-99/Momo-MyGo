package gui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/providers"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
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
					st.confirmLoginClear = ""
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
	if a.node != nil {
		a.loginControls(p, "", "", "", nil, false, mobile)
	}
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
		a.loginControls(p, "online:"+source, name, a.siteClient().Website(source), nil, a.siteClient().Enabled(source), mobile)
		if source == webmedia.Mag18 {
			continue
		}
		ui.Text(L.WebLanguage()).Style(s.TextColor(p.text), s.FontWeight(600))
		a.websiteLanguageOptions(p, "sources", source, mobile)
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
		ui.Text(L.WebLanguageHint()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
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
		a.fetchLoginControls(p, sp, true, a.mobile != nil)
	})
}

// verificationWindow associates one untrusted webview with one outstanding site generation.
type verificationWindow struct {
	site        string
	host        string
	domains     []string
	revision    uint64
	signIn      bool
	request     context.Context
	readCookies func() ([]mygo.Cookie, error)
	window      *mygo.Window
	web         *mygo.WebView
	mobile      *mediagui.SiteVerification
	label       string
	status      ui.Signal[string]
	done        func([]mygo.Cookie, error)
	cancel      func()
	challenge   fetch.PendingChallenge
	recheck     func()
	checking    bool
	idle        bool
	reusing     bool
}

// Close cancels calls into a private view before releasing its native profile.
func (v *verificationWindow) Close() error {
	v.idle = false
	if v.cancel != nil {
		v.cancel()
	}
	if v.mobile != nil {
		v.mobile.Close()
	} else if v.window != nil {
		v.window.Destroy()
	}
	return nil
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

// verificationDomains groups first-party sign-in and return pages for a known
// Fetch site. The initial URL, metadata and cookie handoff use the exact origin.
func verificationDomains(sp fetch.SiteSpec) []string {
	registered, ok := fetch.SiteSpecByID(sp.ID)
	if !ok || registered.ProbeURL != sp.ProbeURL || registered.AuthMode != sp.AuthMode {
		return nil
	}
	switch sp.ID {
	case "dmm":
		return []string{"dmm.co.jp", "dmm.com"}
	case "avbase", "javbus", "javdb", "mgstage", "fc2cmadb", "fc2ppvdb", "javten":
		u, err := url.Parse(sp.ProbeURL)
		if err == nil {
			return []string{strings.TrimPrefix(u.Hostname(), "www.")}
		}
	}
	return nil
}

// verificationNavigation permits HTTPS navigation inside this source's domain
// boundaries. Online playback and custom sites never inherit a Fetch group.
func verificationNavigation(origin string, domains []string, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Host != u.Hostname() && u.Port() != "443" || strings.Contains(raw, `\`) {
		return false
	}
	if strings.EqualFold(u.Hostname(), origin) {
		return true
	}
	if len(domains) == 0 {
		return false
	}
	host, valid := (web.Site{Editable: true}).DomainName(u.Hostname())
	return valid && slices.ContainsFunc(domains, func(domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) })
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
		_ = v.Close()
	}
}

// clearVerifications retires both visible and idle sessions at a privacy boundary.
func (a *App) clearVerifications() {
	st := a.getManageState()
	st.confirmLoginClear, st.loginNotice = "", ""
	st.verified.Clear()
	a.closeVerification()
}

// forgetVerification revokes the affected site's profile when access changes.
func (a *App) forgetVerification(id string) {
	st := a.getManageState()
	st.verified.Forget(id)
	for _, sp := range fetch.SiteSpecsByGroup()[id] {
		st.verified.Forget(sp.ID)
	}
	if v := st.verification; v != nil && (v.challenge.SiteID == id || v.challenge.GroupID == id || v.site == "fetch:"+id || strings.HasPrefix(v.site, "fetch:") && fetch.GroupForSite(strings.TrimPrefix(v.site, "fetch:")) == id) {
		a.closeVerification()
		a.changed()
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

// openVerification tries a previously verified site once for another work.
// A fresh challenge still requires an explicit action in the isolated view.
func (a *App) openVerification(ch fetch.PendingChallenge, sp fetch.SiteSpec) {
	if !a.canReadPage() || a.locked || ch.Rechecking || !canVerifySite(ch, sp) || a.mobile != nil && a.mobile.background {
		return
	}
	st := a.getManageState()
	if st.verifyBusy[ch.SiteID] || !slices.ContainsFunc(a.node.ListFetchChallenges(), func(p fetch.PendingChallenge) bool {
		return p.SiteID == ch.SiteID && p.Generation == ch.Generation && p.URL == ch.URL && !p.Rechecking
	}) {
		return
	}
	if v := st.verification; v != nil {
		a.showVerificationWindow(v)
		return
	}
	delete(st.verifyFailure, ch.SiteID)
	st.verifyCookie.Set("")
	st.verifyManual = ""
	ch.Label = localizedSiteLabel(sp)
	if ch.AffectedWorks > 0 {
		if v := st.verified.Take(ch.SiteID, ch.URL); v != nil {
			if _, current := a.node.WebsiteLogins().Load(v.site, v.host); v.site != "" && current != v.revision {
				_ = v.Close()
			} else {
				v.idle, v.reusing, v.challenge = false, true, ch
				st.verification = v
				v.recheck()
				return
			}
		}
	}
	if st.openCheck != nil {
		st.openCheck(ch, sp)
		return
	}
	domains := verificationDomains(sp)
	if a.openPrivateSite(ch.Label, ch.URL, domains, "fetch:"+sp.ID, false, func(cookies []mygo.Cookie, err error) {
		a.later(func() {
			if a.locked || a.ctx.Err() != nil {
				return
			}
			if err != nil || sp.AuthMode != fetch.SiteAuthOptionalCookie {
				st.verifyFailure[ch.SiteID] = L.VerifyFlowUnavailable()
				a.changed()
				return
			}
			u, _ := url.Parse(ch.URL)
			a.submitVerification(ch, retryCookies(cookies, u.Hostname(), time.Now()), false)
		})
	}) {
		v := st.verification
		v.challenge = ch
		// Capture the approved surface before scheduling reads outside the UI thread.
		surface := v.mobile
		var page *mygo.Page
		if v.web != nil {
			surface = &mediagui.SiteVerification{}
			page = v.web.Page()
		}
		if read := surface.MetadataReader(page, ch.URL); read != nil {
			reader := read
			if page != nil && len(domains) > 0 {
				// An approved sign-in page is for interaction only. Do not pass a
				// redirect's query or markup back to the adapter.
				reader = func(ctx context.Context, target string, limit int64) (string, int, error) {
					body, status, err := read(ctx, target, limit)
					if errors.Is(err, web.ErrRestricted) && verificationURL(sp, target) != "" && verificationNavigation("", domains, page.URL()) {
						return "", 0, web.ErrVerification
					}
					return body, status, err
				}
			}
			v.recheck = func() { a.recheckInWindow(v, v.challenge, reader) }
		}
		a.changed()
	} else {
		st.verifyFailure[ch.SiteID] = L.VerifyFlowUnavailable()
		a.changed()
	}
}

// canVerifySite permits a private view for a lookup or connection check on a registered website.
func canVerifySite(ch fetch.PendingChallenge, sp fetch.SiteSpec) bool {
	return ch.SiteID == sp.ID && (sp.AuthMode == fetch.SiteAuthNone || sp.AuthMode == fetch.SiteAuthOptionalCookie) && verificationURL(sp, ch.URL) != ""
}

// showFetchVerification opens the requested task directly, keeping the full queue available as a fallback.
func (a *App) showFetchVerification(task string) {
	st := a.getManageState()
	for _, ch := range a.node.ListFetchChallenges() {
		if ch.AffectedWorks == 0 || task != "" && !slices.Contains(ch.TaskIDs, task) {
			continue
		}
		sp, ok := fetch.SiteSpecByID(ch.SiteID)
		if ok && canVerifySite(ch, sp) && !ch.Rechecking && !st.verifyBusy[ch.SiteID] && (st.openCheck != nil || privateSiteAvailable()) {
			a.openVerification(ch, sp)
			if st.verification != nil || st.openCheck != nil {
				return
			}
		}
	}
	st.srcTab = ""
	a.followPage(pageSources)
}

// syncFetchVerification reacts to in-memory challenge changes independently of catalog refreshes.
// Open once per waiting site for user-started actions. Background jobs only update the queue.
func (a *App) syncFetchVerification() {
	if !a.started || a.locked || !a.canReadPage() || a.mobile != nil && a.mobile.background {
		return
	}
	st := a.getManageState()
	list := a.node.ListFetchChallenges()
	if !reflect.DeepEqual(list, st.verifyPending) {
		// A manual task can replace a suspended batch without an intervening
		// empty queue. Keep dismissals only for the same pending request.
		for _, next := range list {
			if !slices.ContainsFunc(st.verifyPending, func(old fetch.PendingChallenge) bool {
				return old.SiteID == next.SiteID && (old.Generation == next.Generation || old.DetectedAt.Equal(next.DetectedAt) && slices.Equal(old.TaskIDs, next.TaskIDs))
			}) {
				delete(st.verifyOffered, next.SiteID)
				delete(st.verifyFailure, next.SiteID)
			}
		}
		st.verifyPending = list
		for site := range st.verifyOffered {
			if !slices.ContainsFunc(list, func(ch fetch.PendingChallenge) bool { return ch.SiteID == site && ch.AffectedWorks > 0 }) {
				delete(st.verifyOffered, site)
			}
		}
		for site := range st.verifyFailure {
			if !slices.ContainsFunc(list, func(ch fetch.PendingChallenge) bool { return ch.SiteID == site }) {
				delete(st.verifyFailure, site)
			}
		}
		if v := st.verification; v != nil && v.challenge.Generation != "" && !v.checking {
			i := slices.IndexFunc(list, func(ch fetch.PendingChallenge) bool { return ch.Generation == v.challenge.Generation })
			if i < 0 {
				a.closeVerification()
			} else {
				v.challenge.AffectedWorks = list[i].AffectedWorks
			}
		}
		a.changed()
	}
	if len(list) == 0 || st.verification != nil || st.clearingLogin || st.credentialBusy || len(st.workFetchBusy) == 0 && !st.srcFetchBusy || a.webPlayerActive() || a.page == pagePlayer || a.mobile != nil && a.mobile.playing || a.hasOverlayOpen() {
		return
	}
	for _, ch := range list {
		if ch.AffectedWorks == 0 || ch.Rechecking || st.verifyOffered[ch.SiteID] || st.verifyBusy[ch.SiteID] || st.verifyFailure[ch.SiteID] != "" {
			continue
		}
		sp, ok := fetch.SiteSpecByID(ch.SiteID)
		if !ok || !canVerifySite(ch, sp) {
			continue
		}
		manual := st.srcFetchBusy && slices.ContainsFunc(a.tasks, func(task storage.TaskRecord) bool {
			return task.LibraryID == string(st.srcFetchLibrary) && slices.Contains(ch.TaskIDs, task.TaskID)
		})
		if !manual {
			for id := range st.workFetchBusy {
				if slices.ContainsFunc(a.node.ListWorkFetchChallenges(id), func(p fetch.PendingChallenge) bool { return p.Generation == ch.Generation }) {
					manual = true
					break
				}
			}
		}
		if !manual {
			continue
		}
		if st.verifyOffered == nil {
			st.verifyOffered = make(map[string]bool)
		}
		st.verifyOffered[ch.SiteID] = true
		a.openVerification(ch, sp)
		return
	}
}

// recheckInWindow keeps a single verified view alive until the pending reads finish or the user cancels.
// Matching a page and committing a field are separate operations owned by the original Fetch task.
func (a *App) recheckInWindow(v *verificationWindow, ch fetch.PendingChallenge, read func(context.Context, string, int64) (string, int, error)) {
	st := a.getManageState()
	if st.verification != v || v.challenge.Generation != ch.Generation || a.locked || a.ctx.Err() != nil || v.checking || st.verifyBusy[ch.SiteID] || a.mobile != nil && a.mobile.background {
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
		matched, missed, err := node.RecheckFetchInBrowser(ctx, ch.SiteID, ch.Generation, func(ctx context.Context, target string, limit int64) (string, int, error) {
			body, status, err := read(ctx, target, limit)
			if errors.Is(err, webmedia.ErrVerification) || err == nil && ch.AffectedWorks == 0 && providers.RequiresConfirmation(ch.SiteID, body) {
				return "", 0, &fetch.ChallengeError{SiteID: ch.SiteID, URL: target, IsChallenge: true}
			}
			return body, status, err
		})
		a.later(func() {
			delete(st.verifyBusy, ch.SiteID)
			if st.verification != v || ctx.Err() != nil || a.locked {
				cancel()
				return
			}
			if matched+missed > 0 {
				st.srcNotice, st.srcNoticeTone = L.VerifyFlowCounts(ch.Label, matched, missed), "ok"
			} else if err == nil && ch.AffectedWorks == 0 {
				st.srcNotice, st.srcNoticeTone = ch.Label+" · "+L.SourceStatusReady(), "ok"
			}
			if err != nil {
				st.srcNoticeTone = "warn"
				// Keep a failed attempt attached to the same pending request.
				// Only a completed item check can authorize later work.
				for _, next := range a.node.ListFetchChallenges() {
					if next.SiteID != ch.SiteID || next.Generation == ch.Generation || next.Rechecking || !next.DetectedAt.Equal(ch.DetectedAt) || !slices.Equal(next.TaskIDs, ch.TaskIDs) || errors.Is(err, context.Canceled) {
						continue
					}
					spec, known := fetch.SiteSpecByID(next.SiteID)
					if !known || !canVerifySite(next, spec) {
						break
					}
					cancel()
					st.verifyFailure[ch.SiteID] = L.VerifyFlowFailed()
					next.Label = ch.Label
					v.challenge, v.checking, v.cancel = next, false, nil
					v.recheck = func() { a.recheckInWindow(v, v.challenge, read) }
					hint := lookupLabel(next.LastError) + " · " + L.VerifyFlowFailed()
					if next.LastError == "verification_required" {
						hint = L.VerifyFlowAgain()
					}
					v.status.Set(hint)
					if v.reusing && !a.canReadPage() {
						a.closeVerification()
						return
					}
					if v.reusing {
						v.reusing = false
						a.showVerificationWindow(v)
					}
					a.changed()
					return
				}
			}
			// A successful item lookup can serve another work at the same site.
			// Unload the document so its scripts stop and each item starts fresh.
			if err == nil && ch.AffectedWorks > 0 && matched+missed > 0 && a.canReadPage() && v.recheck != nil {
				keep := func(saveErr error) {
					if saveErr != nil {
						st.loginNotice = L.SiteLoginFailed()
					}
					cancel()
					st.verification = nil
					delete(st.verifyOffered, ch.SiteID)
					v.idle, v.reusing, v.checking, v.cancel = true, false, false, nil
					v.challenge = fetch.PendingChallenge{SiteID: ch.SiteID, GroupID: ch.GroupID}
					var unload error
					if v.web != nil {
						v.window.Hide()
						unload = v.web.Page().LoadURL("about:blank")
					} else if v.mobile != nil {
						unload = v.mobile.View().IdleVerification()
					}
					if unload == nil {
						st.verified.Keep(ch.SiteID, ch.URL, v, a.laterQuiet)
					} else {
						_ = v.Close()
					}
					a.syncFetchVerification()
					a.Refresh()
				}
				if v.readCookies != nil {
					values, readErr := v.readCookies()
					if st.verification != v || ctx.Err() != nil || a.locked {
						return
					}
					if readErr == nil && len(values) > 0 {
						a.saveBrowserLogin(v, values, keep)
						return
					}
				}
				keep(nil)
				return
			}
			a.closeVerification()
			a.syncFetchVerification()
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

// verificationWindowOptions configures the desktop host shared by Fetch and online checks.
// The ephemeral web profile isolates site data. Keep normal window capture so
// a person using a remote desktop can see the page and its native controls.
func (a *App) verificationWindowOptions(v *verificationWindow) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: v.label + " · " + L.SourcesVerifyBannerTitle(), Parent: a.window, Hidden: true,
		Width: onlineWide, Height: verifyWindowHeight, MinWidth: onlineSheetW, MinHeight: onlineSheetBodyH,
		Content: ui.View(func() {
			applyDesktopThemes(a.prefs.Accent)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.pal().surface)).Children(func() {
				a.verificationBar(v)
				show(a, func() *mygo.WebView { return v.web }, func(view *mygo.WebView) {
					if view != nil {
						ui.WebView(view).Key("verify-webview").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
					}
				})
			})
		}),
	}
}

// verificationBounds centers a check over the main window on its current
// display, keeping the title bar and actions inside the available work area.
func verificationBounds(main, area mygo.Rectangle) mygo.Rectangle {
	w, h := min(onlineWide, area.Width), min(verifyWindowHeight, area.Height)
	return mygo.Rectangle{
		X:     max(area.X, min(main.X+(main.Width-w)/2, area.X+area.Width-w)),
		Y:     max(area.Y, min(main.Y+(main.Height-h)/2, area.Y+area.Height-h)),
		Width: w, Height: h,
	}
}

// showVerificationWindow brings an interactive desktop check back into view.
// The main window can change displays while a verified session is idle.
func (a *App) showVerificationWindow(v *verificationWindow) {
	w := v.window
	if w == nil || v.reusing || v.idle {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	if a.window != nil && !w.IsVisible() {
		main := a.window.Bounds()
		area := mygo.Screen.DisplayMatching(main).WorkArea
		if area.Width > 0 && area.Height > 0 {
			w.SetBounds(verificationBounds(main, area))
		}
	}
	w.Show()
	w.Focus()
}

// openPrivateSite opens a caller-approved HTTPS origin in an isolated, untrusted view.
// Optional source domains are for interactive navigation only. Cookie handoff
// and metadata reads remain restricted to the original target.
func (a *App) openPrivateSite(label, target string, domains []string, site string, signIn bool, done func([]mygo.Cookie, error)) bool {
	if a.locked || !privateSiteAvailable() || !a.canReadPage() {
		return false
	}
	u, err := url.Parse(target)
	if err != nil || !verificationNavigation(u.Host, nil, target) || u.Host != u.Hostname() {
		return false
	}
	st := a.getManageState()
	if st.clearingLogin || st.credentialBusy || a.node == nil {
		return false
	}
	if st.verification != nil {
		a.showVerificationWindow(st.verification)
		return false
	}
	seed, rev := a.node.WebsiteLogins().Load(site, u.Hostname())
	v := &verificationWindow{label: label, done: done, site: site, host: u.Hostname(), domains: domains, revision: rev, signIn: signIn}
	if a.mobile != nil {
		if a.mobile.background {
			return false
		}
		failed := func() {
			if v.idle {
				st.verified.Forget(v.challenge.SiteID)
				return
			}
			a.finishMobileCheck(v, webmedia.ErrNetwork)
		}
		view := new(mediagui.SiteVerification)
		if err = view.OpenWithCookies(target, domains, seed, a.laterQuiet, failed); err != nil {
			return false
		}
		v.mobile = view
		v.readCookies = view.Cookies
		st.verification = v
		a.changed()
		return true
	}
	session := mygo.NewEphemeralSession()
	// Cookie writes can pump native events. Reserve ownership before seeding
	// so that a lock, change of host or revocation can retire this attempt.
	st.verification = v
	defer func() {
		if st.verification == v && v.web == nil {
			st.verification = nil
		}
	}()
	for _, c := range seed {
		if err := session.Cookies.Set(mediagui.BrowserCookie(c)); err != nil || a.locked || !a.canReadPage() || st.verification != v || st.clearingLogin {
			return false
		}
	}
	if _, current := a.node.WebsiteLogins().Load(site, u.Hostname()); current != rev {
		return false
	}
	v.readCookies = func() ([]mygo.Cookie, error) { return session.Cookies.List(mygo.CookieFilter{}) }
	v.status.Set(L.WebLoading())
	w := privateSiteWindow(a.verificationWindowOptions(v))
	if w == nil {
		return false
	}
	view, err := w.NewWebView(mygo.WebViewOptions{URL: target, Page: mygo.PageOptions{Session: session, Untrusted: true}})
	if err != nil || st.verification != v || a.locked {
		w.Destroy()
		return false
	}
	v.window, v.web = w, view
	page := view.Page()
	status := func(msg string) {
		if st.verification == v && !v.checking {
			v.status.Set(msg)
		}
	}
	page.OnWillNavigate(func(event *mygo.NavigateEvent) {
		if v.idle {
			if event.URL != "about:blank" {
				event.PreventDefault()
			}
			return
		}
		if !verificationNavigation(u.Host, domains, event.URL) {
			event.PreventDefault()
			status(L.VerifyFlowRedirectBlocked())
		} else {
			status(L.WebLoading())
		}
	})
	page.OnDidFinishLoad(func() {
		here, _, _ := strings.Cut(page.URL(), "#")
		switch {
		case here == v.challenge.URL || v.challenge.Generation == "" && here == target:
			status(L.VerifyFlowReturned())
		case !verificationNavigation(u.Host, nil, here) && verificationNavigation(u.Host, domains, here):
			status(L.VerifyFlowAccount())
		default:
			status(L.VerifyFlowPrivateHint())
		}
	})
	page.OnDidFailLoad(func(*mygo.LoadError) {
		if v.status.Peek() == L.WebLoading() {
			status(L.VerifyFlowFailed())
		}
	})
	// Browsing hands off only the bounded cookie records. Fetch replaces this
	// action with a reader of the original document in the live view.
	v.recheck = func() {
		if st.verification != v || a.locked || a.ctx.Err() != nil || v.checking {
			return
		}
		v.checking = true
		cookies, err := v.readCookies()
		if st.verification != v || a.locked || a.ctx.Err() != nil {
			return
		}
		a.finishCookieCheck(v, cookies, err)
	}
	w.OnClose(func(*mygo.CloseEvent) {
		if st.verification == v && v.cancel != nil {
			v.cancel()
		}
	})
	w.OnClosed(func() {
		if v.idle {
			v.window = nil
			st.verified.Forget(v.challenge.SiteID)
		}
		if st.verification == v {
			if v.cancel != nil {
				v.cancel()
			}
			st.verification = nil
			a.changed()
		}
	})
	a.changed()
	a.showVerificationWindow(v)
	return true
}

// finishMobileCheck accepts one explicit recheck while the original private surface is still active.
func (a *App) finishMobileCheck(v *verificationWindow, err error) {
	st := a.getManageState()
	if st.verification != v || a.locked || a.mobile == nil || a.mobile.background || a.ctx.Err() != nil {
		return
	}
	if v.checking && v.recheck == nil {
		// A page event during a confirmed cookie save cannot submit it again.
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
	var values []mygo.Cookie
	if err == nil {
		values, err = v.mobile.Cookies()
	}
	a.finishCookieCheck(v, values, err)
}

// verificationBar keeps native controls outside the site's page and in reach
// on sign-in pages without rebuilding the browser when the status changes.
func (a *App) verificationBar(v *verificationWindow) {
	p := a.pal()
	type barState struct {
		fetch, checking bool
		works           int
	}
	show(a, func() barState { return barState{v.challenge.Generation != "", v.checking, v.challenge.AffectedWorks} }, func(state barState) {
		height, confirm, dismiss := float32(onlineChipH), L.VerifyFlowReturn(), L.ActionCancel()
		if a.mobile != nil {
			height, confirm = onlineTouchH, L.SourcesVerifyResume()
		}
		if state.fetch {
			dismiss = L.VerifyFlowDismiss()
		}
		if v.signIn {
			confirm = L.SiteLoginSave()
		}
		ui.Column().Key("verification-bar").Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(onlineGap, onlinePad), s.Gap(onlineSmallGap), s.Background(p.surface)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(onlineGap)).Children(func() {
				ui.Text(v.label).Style(s.FontWeight(600), s.TextColor(p.text))
				if state.fetch {
					purpose := L.VerifyFlowCheckOnly()
					if state.works > 0 {
						purpose = L.VerifyFlowAffected(state.works)
					}
					ui.Text(purpose).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
			})
			if state.fetch && state.works > 0 {
				ui.Text(L.VerifyFlowReuse()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
			}
			if v.signIn || !state.fetch || state.works > 0 {
				ui.Text(a.loginStorageHint()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
			}
			ui.Text(func() string {
				msg := v.status.Get()
				if state.checking {
					return L.VerifyFlowChecking()
				}
				if v.signIn && msg != L.VerifyFlowFailed() && msg != L.VerifyFlowRedirectBlocked() && msg != L.WebLoading() {
					return L.SiteLoginHint()
				}
				if msg != "" {
					return msg
				}
				return a.verificationHint()
			}).Style(s.Width(s.Fill), s.TextColor(p.text), s.FontSize(fontBody))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
				btn(p, btnOpts{key: "verify-recheck", label: confirm, variant: btnPrimary, busy: state.checking, onClick: func() {
					if a.getManageState().verification != v || a.locked || v.checking {
						return
					}
					if a.mobile != nil {
						a.finishMobileCheck(v, nil)
					} else if v.recheck != nil {
						v.recheck()
					}
				}}).Style(s.Height(height))
				if state.fetch {
					label := L.VerifyFlowSkipContinue()
					if state.works == 0 {
						label = L.SourcesVerifySkip()
					}
					btn(p, btnOpts{key: "verify-skip", label: label, disabled: state.checking, onClick: func() {
						if a.getManageState().verification == v && !v.checking {
							a.submitVerification(v.challenge, "", true)
						}
					}}).Style(s.Height(height))
				}
				btn(p, btnOpts{key: "verify-cancel", label: dismiss, variant: btnGhost, onClick: func() {
					if a.getManageState().verification == v {
						a.closeVerification()
						a.changed()
					}
				}}).Style(s.Height(height))
			})
		})
	})
}

// mobileSiteCheck keeps verification inside the current activity and above its interrupted route.
func (a *App) mobileSiteCheck(v *verificationWindow) {
	ui.Column().Key("mobile-site-check").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.verificationBar(v)
		ui.NativeView(v.mobile.View()).Key("verify-webview").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	})
}

// submitVerification retries only the original generation, outside the UI thread.
func (a *App) submitVerification(ch fetch.PendingChallenge, cookie string, skip bool) {
	st := a.getManageState()
	if a.locked || a.node == nil || st.verifyBusy[ch.SiteID] || a.ctx.Err() != nil {
		return
	}
	if skip && !slices.ContainsFunc(a.node.ListFetchChallenges(), func(current fetch.PendingChallenge) bool {
		return current.SiteID == ch.SiteID && current.Generation == ch.Generation && !current.Rechecking
	}) {
		a.syncFetchVerification()
		return
	}
	if st.verification != nil && st.verification.challenge.Generation == ch.Generation {
		a.closeVerification()
	}
	st.verified.Forget(ch.SiteID)
	st.verifyCookie.Set("")
	st.verifyManual = ""
	delete(st.verifyFailure, ch.SiteID)
	st.verifyBusy[ch.SiteID] = true
	st.srcNotice = ""
	a.changed()
	a.async(func() {
		var err error
		if skip {
			err = a.node.SkipFetchChallengeGeneration(a.ctx, ch.SiteID, ch.Generation)
		} else {
			err = a.node.RecheckFetchChallenge(a.ctx, ch.SiteID, ch.Generation, cookie)
		}
		a.later(func() {
			delete(st.verifyBusy, ch.SiteID)
			if err != nil {
				if slices.ContainsFunc(a.node.ListFetchChallenges(), func(next fetch.PendingChallenge) bool {
					return next.SiteID == ch.SiteID && next.DetectedAt.Equal(ch.DetectedAt) && slices.Equal(next.TaskIDs, ch.TaskIDs)
				}) {
					st.verifyFailure[ch.SiteID] = L.VerifyFlowFailed()
				}
				a.syncFetchVerification()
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
		private := canVerifySite(ch, sp) && (st.openCheck != nil || privateSiteAvailable())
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
			hint := L.SourcesVerifyNeededHint()
			if private {
				hint = a.verificationHint()
			} else if canVerifySite(ch, sp) {
				hint = L.VerifyFlowUnavailable()
			}
			if failure := st.verifyFailure[ch.SiteID]; failure != "" {
				hint = failure
			}
			if ch.LastError != "" {
				hint = lookupLabel(ch.LastError) + " · " + hint
			}
			if ch.AffectedWorks == 0 {
				hint = L.VerifyFlowProbe() + " " + hint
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
