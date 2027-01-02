package gui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	onlinePad         = 16
	onlineGap         = 10
	onlineSmallGap    = 6
	onlineWide        = 840
	onlineDirectoryW  = 190
	onlineChipH       = 32
	onlineTouchH      = 44
	onlineMaxW        = 1344
	onlineSheetW      = 480
	onlineSheetH      = 500
	onlineSheetBodyH  = 390
	onlinePhoneSheetH = 628
	onlinePhoneBodyH  = onlinePhoneSheetH - 2*onlinePad - onlineGap - onlineTouchH
	onlineSearchMax   = 360
	onlineSearchMin   = 120
	onlineSearchTools = 550
	onlineTileW       = 178
	onlineTileH       = 68
	onlinePosterRatio = 16.0 / 9
)

// onlineView carries the current pane's responsive geometry and colors, never elements.
type onlineView struct {
	*App
	o                        *onlineState
	p                        *palette
	mobile, split, favorites bool
	width                    float32
}

// onlinePage enters the last active source without querying other sites.
func (a *App) onlinePage(mobile, split bool) {
	o := a.onlineModel()
	if o.top() == nil || o.stack[0] == o.favorites {
		o.channel(o.source, "", false)
	}
	a.onlineBody(mobile, split, false)
}

// onlineBody shares the same page model between compact, wide and split layouts.
func (a *App) onlineBody(mobile, split, favorites bool) {
	o := a.online
	if a.locked {
		return
	}
	if a.prefs.PrivacyBlur {
		o.clearCovers()
	}
	p := *a.pal()
	c := ui.Current()
	if mobile && a.mobile != nil {
		// MobileView remounts the shell when the system appearance changes.
		dark := ui.Untrack(func() bool { return c.Theme().Dark })
		mc := resolveMobileColorsForAccent(dark, a.mobile.palette, a.prefs.Accent)
		p.text, p.muted, p.accent, p.onAccent, p.accentText = mc.OnSurface, mc.OnSurfaceVariant, mc.Primary, mc.OnPrimary, mc.Primary
		p.pane, p.surface, p.surface2, p.tint, p.border = mc.Surface, mc.SurfaceContainer, mc.SurfaceContainerHigh, mc.PrimaryContainer, mc.OutlineVariant
	}
	ui.DynamicOn(func() float32 {
		width := c.Size().Get().Width
		switch {
		case mobile && split:
			return width - mobileRailW
		case mobile:
			return width
		case a.prefs.NavLayout == navTabs:
			return width - 2*paneMargin
		case a.prefs.SidebarRail:
			return width - railWidth(titleRoom()) - paneMargin
		default:
			return width - sidebarW - paneMargin
		}
	}, func(width float32) {
		v := onlineView{App: a, o: o, p: &p, mobile: mobile, split: split, favorites: favorites, width: min(width, onlineMaxW)}
		r := o.top()
		if r == nil {
			return
		}
		if !mobile && !favorites {
			a.paneHeader(paneHead{title: L.WebTitle(), lead: func() {
				if len(o.stack) > 1 && len(a.nav.path) == 0 {
					v.icon("web-back", icArrowLeft, L.ActionBack(), func() { v.onlineBack() })
					return
				}
				ui.Icon(icGlobe).Style(s.Size(navIcon), s.TextColor(p.muted))
			}, actions: func() { v.header(r) }})
		}
		if split && r.query.Channel == "detail" && len(o.stack) > 1 && o.stack[len(o.stack)-2].query.Channel != "detail" {
			left := o.stack[len(o.stack)-2]
			v.width /= 2
			ui.Row().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Align(s.Stretch)).Children(func() {
				v.pane(left)
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.border))
				v.pane(r)
			})
		} else {
			v.pane(r)
		}
		if o.menu != "" {
			v.sheet(r)
		}
	})
}

// pane keeps the controls above a tracked list and the mobile dock clear of its tail.
func (v onlineView) pane(r *onlineRoute) {
	if slices.Contains(filmSources, r.query.Source) && r.query.Channel != "favorites" {
		pref := v.prefs.Sites[r.query.Source]
		lang := v.effectiveLanguage()
		if r.query.Source == webmedia.MissAV && slices.Contains(supportedLanguages, pref.Language) {
			lang = pref.Language
		}
		if r.query.Locale != "" && (r.query.Locale != lang || r.strictLanguage != pref.StrictLanguage) {
			// A cached list or pending delivery must never continue in another language.
			r.restart()
			r.options = nil
			r.query.Term.Name, r.scope.Name = "", ""
			r.directory = ui.NewScrollState()
			if d := r.parentDirectory; d != nil && (d.query.Locale != lang || d.strictLanguage != pref.StrictLanguage) {
				d.restart()
				d.directory = ui.NewScrollState()
				d.query.Locale = lang
				d.strictLanguage = pref.StrictLanguage
			}
			if r.query.Channel == "detail" {
				r.sections = nil
				r.film = webmedia.Film{Item: online.Item{Ref: r.film.Ref}, Code: r.film.Code}
			}
		}
		r.query.Locale = lang
		r.strictLanguage = pref.StrictLanguage
	}
	q := r.query
	if r == v.o.top() && q.Channel != "favorites" && r.pages == 0 && r.err == nil && v.o.menu == "" {
		v.requestOnline(r, false)
	}
	if d := r.parentDirectory; d != nil && r == v.o.top() && d.pages == 0 && d.err == nil && (v.o.menu == "" || v.o.menu == "directory") {
		v.requestOnline(d, false)
	}
	ui.Column().Key("web-pane-"+q.Channel).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		if (v.mobile || v.favorites) && q.Channel != "favorites" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(onlineSmallGap, onlinePad), s.Gap(onlineSmallGap), s.Align(s.Center), s.NoShrink(true)).Children(func() { v.header(r) })
		}
		if !v.favorites && q.Channel != "detail" && q.Channel != "search" {
			v.channelBar(r)
		}
		if q.Channel == "favorites" {
			v.sourceFilters(r)
		}
		if r.pending != nil {
			btn(v.p, btnOpts{key: "web-arrivals", icon: icArrowUp, label: L.WebNewItems(), variant: btnPrimary, onClick: v.act(r.applyPending)})
		}
		bottom := float32(onlinePad)
		if v.mobile && !v.split {
			bottom += mobileDockH + mobileDockBottom
		}
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(onlineMaxW), s.Grow(1), s.MinHeight(0)).Children(func() {
			if d := v.directory(r); d != nil && v.width >= onlineWide {
				ui.ScrollView().Key("web-directory").TrackScroll(d.directory).Style(s.Width(onlineDirectoryW), s.Height(s.Fill), s.Padding(onlineGap), s.Gap(onlineSmallGap), s.Background(v.p.surface)).Children(func() { v.directoryLinks(r, d) })
				v.width -= onlineDirectoryW
			}
			scroll := r.scroll
			if v.split && r != v.o.top() && r.preview != nil {
				scroll = r.preview
			}
			ui.ScrollView().Key("web-scroll-"+q.Channel).TrackScroll(scroll).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(onlinePad), s.Padding(onlinePad, onlinePad, bottom, onlinePad)).Children(func() { v.content(r) })
			})
		})
	})
}

// header exposes source selection and explicit search, and the same Back as the host.
func (v onlineView) header(r *onlineRoute) {
	q := r.query
	language := func() {
		open := v.act(func() { v.o.menu = "language" })
		if !v.mobile && v.width >= onlineWide {
			btn(v.p, btnOpts{key: "web-language", label: L.WebLanguage(), icon: icLanguage, variant: btnGhost, onClick: open})
		} else {
			v.icon("web-language", icLanguage, L.WebLanguage(), open)
		}
	}
	if (v.mobile || v.favorites) && len(v.o.stack) > 1 && r == v.o.top() {
		v.icon("web-back", icArrowLeft, L.ActionBack(), func() { v.onlineBack() })
	}
	if q.Channel == "detail" {
		ui.Text(siteLabel(q.Source)).Style(s.TextColor(v.p.muted), s.FontSize(fontSmall))
		if v.mobile || v.favorites {
			ui.Box().Style(s.Grow(1))
		}
		language()
		if webmedia.ValidFilmRef(r.film.Ref) {
			v.icon("web-open-site", icExternal, L.SourcesVerifyOpenBrowser(), func() {
				v.openExternalHTTP(v.siteClient().PageURL(r.film.Ref, r.query.Locale))
			})
		}
		return
	}
	if q.Channel != "search" || !v.mobile {
		v.sourceButton(r)
	}
	if q.Channel == "search" {
		submit := v.act(func() { v.o.activate(r); v.o.submit(r) })
		input := ui.TextInput(r.draft).Search().Placeholder(siteLabel(q.Source) + " · " + L.WebQuery()).Password(v.prefs.PrivacyBlur).MaxLength(100).OnSubmit(submit).Key("web-query-" + q.Source).Label(L.WebQuery())
		if v.mobile || v.favorites {
			input.Style(s.Grow(1), s.MinWidth(0), s.Height(onlineTouchH))
		} else {
			input.Style(s.Width(min(onlineSearchMax, max(onlineSearchMin, v.width-onlineSearchTools))), s.MinWidth(0))
		}
		if r.focus {
			input.Focus()
			r.focus = false
		}
		v.icon("web-submit", icSearch, L.WebSearch(), submit)
		v.icon("web-close-search", icXCircle, L.ActionClear(), func() { v.onlineBack() })
		return
	}
	if v.mobile || v.favorites {
		ui.Box().Style(s.Grow(1))
	}
	if r == v.o.top() {
		language()
	}
	search := func() {
		if r != v.o.top() {
			v.o.pop()
		}
		v.openOnlineSearch()
	}
	if !v.mobile && v.width >= onlineWide {
		btn(v.p, btnOpts{key: "web-search", label: L.WebQuery(), icon: icSearch, onClick: search})
	} else {
		v.icon("web-search", icSearch, L.WebSearch(), search)
	}
	if r == v.o.top() && v.siteClient().Enabled(q.Source) {
		v.icon("web-refresh", icRefresh, L.DlRefresh(), v.act(func() { v.requestOnline(r, true) }))
	}
}

// sourceButton names the active site before the user can submit a query.
func (v onlineView) sourceButton(r *onlineRoute) {
	btn(v.p, btnOpts{key: "web-source", label: siteLabel(r.query.Source), trailIcon: icChevronDown, variant: btnGhost, onClick: v.act(func() {
		if r != v.o.top() {
			v.o.pop()
		}
		v.o.menu = "sources"
	})}).Style(s.Height(v.controlH()))
}

// controlH reserves touch targets on Android.
func (v onlineView) controlH() float32 {
	if v.mobile {
		return onlineTouchH
	}
	return onlineChipH
}

// icon supplies an accessible name to compact actions on either platform.
func (v onlineView) icon(key string, icon *ui.SVG, label string, fn func()) {
	if !v.mobile {
		v.iconBtn(key, icon, label, false, fn)
		return
	}
	ui.ButtonBase().Key(key).Label(label).Style(s.Size(onlineTouchH), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), m3Morph(mobileTileRadius), s.Pressed(s.Background(v.p.tint))).OnClick(fn).Children(func() { ui.Icon(icon).Style(s.Size(fontTitle), s.TextColor(v.p.text)) })
}

// chip renders a selectable, keyboard-accessible option without exposing opaque IDs.
func (v onlineView) chip(key, label string, active bool, action func()) {
	bg, fg := v.p.surface, v.p.muted
	if active {
		bg, fg = v.p.tint, v.p.accentText
	}
	ui.ButtonBase().Key("web-"+key).Label(label).AccessSelected(active).Style(s.Height(v.controlH()), s.MaxWidth(max(onlineSearchMin, v.width-2*onlinePad)), s.Padding(0, onlineGap), s.Radius(radiusCard), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(v.p.hover))).OnClick(v.act(action)).Children(func() {
		ui.Text(label).Style(s.FontSize(fontBody), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
}

// onlineLabel translates declared capabilities. Unknown identifiers never become interface text.
func onlineLabel(id string) string {
	switch id {
	case "discover":
		return L.WebDiscover()
	case "released":
		return L.WebReleased()
	case "added":
		return L.WebAdded()
	case "categories":
		return L.WebCategories()
	case "popular":
		return L.WebPopular()
	case "collections":
		return L.WebCollections()
	case "subtitles":
		return L.WebSubtitles()
	case "actor":
		return L.WorkPerformers()
	case "studio":
		return L.WorkStudio()
	case "series":
		return L.WorkSeries()
	case "tag":
		return L.WorkTags()
	case "genre":
		return L.WebGenre()
	case "day":
		return L.WebDay()
	case "7d":
		return L.WebWeek()
	case "30d":
		return L.WebMonth()
	case "month":
		return L.WebByMonth()
	case "default":
		return L.WebDefault()
	case "today_views":
		return L.WebDailyViews()
	case "weekly_views":
		return L.WebWeeklyViews()
	case "monthly_views":
		return L.WebMonthlyViews()
	case "saved":
		return L.WebMostSaved()
	case "published_at":
		return L.WebAdded()
	case "released_at":
		return L.WebReleased()
	case "duration":
		return L.WebLongest()
	case "title":
		return L.WebByTitle()
	}
	return ""
}

// onlineNewest returns the first verifiable date channel for this source.
func onlineNewest(source string) string {
	if slices.Contains(webmedia.CapabilitiesFor(source).Channels, "released") {
		return "released"
	}
	return "added"
}

// channelBar builds one horizontally scrollable tab per declared channel, grouping date variants.
func (v onlineView) channelBar(r *onlineRoute) {
	q := r.query
	v.scrollViewScoped("web-channels", q.Source).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(onlineTouchH), s.Padding(0, onlineGap), s.NoShrink(true), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
		for _, id := range webmedia.CapabilitiesFor(q.Source).Channels {
			name := onlineLabel(id)
			active := id == q.Channel
			if id == "added" || id == "released" {
				if id != onlineNewest(q.Source) {
					continue
				}
				name = L.WebNew()
				active = q.Channel == "added" || q.Channel == "released"
			}
			if name == "" {
				continue
			}
			v.chip("channel-"+id, name, active, func() { v.o.channel(q.Source, id, false) })
		}
	})
}

// sourceFilters separates local favorites from the optional per-site view.
func (v onlineView) sourceFilters(r *onlineRoute) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(onlineSmallGap), s.Wrap(true), s.Padding(0, onlinePad)).Children(func() {
		for _, id := range append([]string{""}, filmSources...) {
			label := siteLabel(id)
			if id == "" {
				label = L.WebAllSources()
			}
			v.chip("filter-"+id, label, r.query.Source == id, func() { v.o.reset(); v.o.push(r); v.o.filterFavorites(id) })
		}
	})
}

// content renders saved rows offline and gates all web activity behind site-specific permission.
func (v onlineView) content(r *onlineRoute) {
	q := r.query
	if q.Channel == "favorites" {
		v.note(L.WebSaved())
		if v.favoriteStatus() {
			return
		}
		if len(r.films) == 0 {
			v.note(L.FavoritesEmpty())
		} else {
			v.grid(r, r.films)
		}
		return
	}
	if q.Channel == "detail" && r.film.Title != "" {
		v.detailView(r)
	}
	if v.mobile && q.Channel == "search" {
		v.sourceButton(r)
	}
	if !v.siteClient().Enabled(q.Source) {
		ui.Column().Style(s.Width(s.Fill), s.Padding(onlinePad), s.Gap(onlineGap), s.Radius(radiusCard), s.Background(v.p.surface)).Children(func() {
			v.heading(siteLabel(q.Source))
			v.note(L.WebConsent())
			btn(v.p, btnOpts{key: "web-enable", label: L.WebAllow(), variant: btnPrimary, onClick: func() { v.setSiteEnabled(q.Source, true) }}).Style(s.Height(v.controlH()))
		})
		return
	}
	if q.Channel == "search" && q.Text == "" {
		v.suggestions(r)
		return
	}
	if q.Channel != "detail" && q.Channel != "discover" {
		v.tools(r)
	}
	if q.Channel == "categories" && q.Term.Ref.ItemID == "" {
		if len(r.terms) > 6 && !v.prefs.PrivacyBlur {
			ui.TextInput(r.draft).Search().Placeholder(L.WebSearch()+" · "+onlineLabel(q.Term.Kind)).Key("web-category-find").Label(L.WebDirectory()).Style(s.Width(s.Fill), s.MaxWidth(onlineSheetW), s.Height(v.controlH()))
			ui.DynamicOn(r.draft.Get, func(text string) {
				filter := strings.ToLower(strings.TrimSpace(text))
				terms := slices.DeleteFunc(slices.Clone(r.terms), func(t webmedia.Term) bool { return !strings.Contains(strings.ToLower(t.Name), filter) })
				if len(terms) == 0 {
					v.note(L.NoSearchResults())
				}
				v.termTiles(r, terms)
			})
		} else {
			v.termTiles(r, r.terms)
		}
	} else if q.Channel == "discover" {
		v.discover(r)
	} else if q.Channel != "detail" {
		v.grid(r, r.films)
	}
	if r.request != nil && r.request.Err() == nil {
		v.note(L.WebLoading())
		return
	}
	if r.err != nil {
		v.pageFailure(r, r)
		return
	}
	if q.Channel == "detail" || q.Channel == "discover" || r.pages == 0 {
		return
	}
	if len(r.films) == 0 && len(r.terms) == 0 {
		v.note(L.WebNoResults())
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(onlineGap), s.Align(s.Center), s.Justify(s.Center), s.Wrap(true)).Children(func() {
		if r.next != "" {
			btn(v.p, btnOpts{key: "web-next", label: L.MobLoadMore(), onClick: v.act(func() { v.o.activate(r); v.requestOnline(r, false) })}).Style(s.Height(v.controlH()))
		} else {
			v.note(L.WebEnd())
		}
		v.note(L.WebPage() + " " + strconv.Itoa(r.pages))
	})
}

// pageFailure rechecks only the failed list or visible section. Previously
// loaded rows, the continuation and the user's reading position stay mounted.
func (v onlineView) pageFailure(parent, r *onlineRoute) {
	v.note(onlineError(r.err))
	retry := v.act(func() { v.o.activate(parent); v.requestOnline(r, r.refresh) })
	ui.Row().Key("web-error-"+r.query.Channel).Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineGap)).Children(func() {
		if errors.Is(r.err, webmedia.ErrLanguage) {
			btn(v.p, btnOpts{key: "web-change-language", label: L.WebLanguage(), icon: icLanguage, onClick: v.act(func() { v.o.menu = "language" })}).Style(s.Height(v.controlH()))
		}
		if v.o.top() == parent {
			v.siteVerification(r.query.Source, r.err, &r.cancel, retry)
		}
		btn(v.p, btnOpts{key: "web-retry", label: L.ActionRetry(), icon: icRefresh, onClick: retry}).Style(s.Height(v.controlH()))
		btn(v.p, btnOpts{key: "web-website", label: L.SourcesVerifyOpenBrowser(), icon: icExternal, onClick: func() {
			client := v.siteClient()
			target, accept := client.Verification(r.err)
			if accept != nil && strings.HasPrefix(target.Raw(), client.Website(r.query.Source)) {
				v.openExternalHTTP(target.Raw())
				return
			}
			v.openExternalHTTP(client.Website(r.query.Source))
		}}).Style(s.Height(v.controlH()))
	})
}

// siteVerification shares the isolated window with metadata checks but returns
// its cookies only to the requesting website. The route cancels this handoff in
// the same slot as its reads, including when it is hidden and later reopened.
func (a *App) siteVerification(source string, problem error, slot *context.CancelFunc, retry func()) {
	if retry == nil || !privateSiteAvailable() {
		return
	}
	client := a.siteClient()
	target, accept := client.Verification(problem)
	if accept == nil || !strings.HasPrefix(target.Raw(), client.Website(source)) {
		return
	}
	failed := ui.NewSignal(false)
	ui.Button(L.VerifyFlowPrivate()).Key("site-check").Tooltip(a.verificationHint()).OnClick(func() {
		if a.locked || !a.canReadPage() || a.webClient != client || !client.Enabled(source) {
			return
		}
		if other := a.getManageState().verification; other != nil {
			if other.window != nil && !other.reusing {
				other.window.Focus()
			}
			return
		}
		ctx, cancel, ok := a.pageContext()
		if !ok {
			cancel()
			return
		}
		post := ui.Current().Post
		if !a.openPrivateSite(siteLabel(source), target.Raw(), nil, func(values []mygo.Cookie, err error) {
			// Confirmation runs in the private window. Retry in the original UI context.
			post(func() {
				defer cancel()
				if ctx.Err() != nil || a.locked || !a.canReadPage() || a.webClient != client {
					return
				}
				*slot = nil
				if err != nil {
					failed.Set(true)
					return
				}
				cookies := make([]*http.Cookie, 0, len(values))
				for _, v := range values {
					cookies = append(cookies, &http.Cookie{Name: v.Name, Value: v.Value, Domain: v.Domain, Path: v.Path, Expires: v.Expires, Secure: v.Secure, HttpOnly: v.HTTPOnly})
				}
				if accept(cookies) {
					retry()
				}
			})
		}) {
			cancel()
			failed.Set(true)
			return
		}
		if *slot != nil {
			(*slot)()
		}
		*slot = cancel
		a.getManageState().verification.cancel = cancel
	})
	ui.Show(failed.Get, func() { ui.Text(L.VerifyFlowFailed()).Style(s.Width(s.Fill)) })
}

// favoriteStatus presents local persistence failures without leaking paths or contents.
func (v onlineView) favoriteStatus() bool {
	if v.o.readErr != nil {
		v.note(L.WebReadError())
		btn(v.p, btnOpts{key: "web-read-again", label: L.ActionRetry(), onClick: v.act(func() { v.o.readErr = nil })})
		return true
	}
	if v.o.writeErr != nil {
		v.note(L.WebSaveError())
	}
	if v.o.reading {
		v.note(L.WebLoading())
		return true
	}
	return false
}

// heading draws a section name within the available width.
func (v onlineView) heading(label string) {
	ui.Text(label).Style(s.FontSize(fontSection), s.FontWeight(650), s.TextColor(v.p.text), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
}

// note draws a wrapping explanatory line.
func (v onlineView) note(label string) {
	ui.Text(label).Style(s.FontSize(fontSmall), s.TextColor(v.p.muted), s.MinWidth(0))
}

// private hides titles, terms, codes and summaries in both visual and accessible labels.
func (v onlineView) private(label string) string {
	if v.prefs.PrivacyBlur {
		return L.PrivacyHiddenTitle()
	}
	return label
}

// discover keeps a date channel and category entry within the first screen.
func (v onlineView) discover(r *onlineRoute) {
	src := r.query.Source
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
		v.heading(L.WebNew())
		v.note(L.WebAdded())
		ui.Box().Style(s.Grow(1))
		btn(v.p, btnOpts{key: "web-see-all", label: L.WebSeeAll(), trailIcon: icChevronR, variant: btnGhost, onClick: v.act(func() { v.openSection(r, "added") })})
	})
	v.rail(r, r)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		v.heading(L.WebCategories())
		ui.Box().Style(s.Grow(1))
		btn(v.p, btnOpts{key: "web-all-categories", label: L.WebDirectory(), trailIcon: icChevronR, variant: btnGhost, onClick: v.act(func() { v.openSection(r, "categories") })})
	})
	limit := 12
	if v.width < onlineWide {
		limit = 6
	}
	v.termTiles(r, r.terms[:min(limit, len(r.terms))])
	if r.pages == 0 || r.err != nil {
		return
	}
	for _, ch := range webmedia.CapabilitiesFor(src).Channels {
		section := r.sections[ch]
		if section == nil {
			continue
		}
		head := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
			v.heading(onlineLabel(ch))
			ui.Box().Style(s.Grow(1))
			btn(v.p, btnOpts{key: "web-see-" + ch, label: L.HomeBrowseAll(), trailIcon: icChevronR, variant: btnGhost, onClick: v.act(func() { v.openSection(r, ch) })})
		})
		if section.pages == 0 && section.err == nil && v.o.top() == r && v.o.menu == "" {
			visible := head.InView(ui.InViewOptions{})
			ui.Effect(func() {
				if visible.Get() {
					v.requestOnline(section, false)
				}
			})
		}
		v.rail(r, section)
		if section.err != nil {
			v.pageFailure(r, section)
		}
	}
}

// openSection leaves the split preview, preserving the original discovery list.
func (v onlineView) openSection(r *onlineRoute, ch string) {
	if v.o.top() != r {
		v.o.pop()
	}
	v.o.channel(r.query.Source, ch, true)
}

// rail keeps each site's preview short and leaves pagination to its full channel.
func (v onlineView) rail(r, section *onlineRoute) {
	if section.err != nil {
		return
	}
	if section.pages > 0 && len(section.films) == 0 {
		v.note(L.WebNoResults())
		return
	}
	const desktopCard, compactCard, captionHeight, limit = 232, 168, 76, 10
	w := float32(desktopCard)
	if v.width < onlineWide {
		w = compactCard
	}
	ui.ScrollView().Key("web-featured-"+section.query.Channel).TrackScroll(section.horizontal).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(w/onlinePosterRatio+captionHeight), s.Gap(onlineGap)).Children(func() {
		if section.pages == 0 {
			v.note(L.WebLoading())
			return
		}
		for i, f := range section.films[:min(limit, len(section.films))] {
			ui.Column().Style(s.Width(w), s.NoShrink(true)).Children(func() { v.card(r, section, f, i) })
		}
	})
}

// suggestions uses only this site's local, in-memory recent searches and displayed titles.
func (v onlineView) suggestions(r *onlineRoute) {
	if v.prefs.PrivacyBlur {
		return
	}
	src := r.query.Source
	ui.DynamicOn(r.draft.Get, func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			if len(v.o.recent[src]) > 0 {
				v.heading(L.WebRecent())
				for i, q := range v.o.recent[src] {
					v.chip(fmt.Sprint("recent-", i), q, false, func() { r.draft.Set(q); v.o.submit(r) })
				}
				v.chip("clear-recent", L.ActionClear(), false, func() { delete(v.o.recent, src) })
			}
			return
		}
		if len(v.o.stack) < 2 {
			return
		}
		parent := v.o.stack[len(v.o.stack)-2]
		if parent.query.Locale != r.query.Locale {
			return
		}
		n := 0
		for i, f := range parent.films {
			if f.Ref.AdapterID == src && strings.Contains(strings.ToLower(f.Code+" "+f.Title), strings.ToLower(text)) {
				if n == 0 {
					v.heading(L.WebMatches())
				}
				v.chip(fmt.Sprint("suggest-", i), f.Title, false, func() { v.o.detail(r, f) })
				n++
				if n == 5 {
					return
				}
			}
		}
	})
}

// directory returns the parent directory only for a directly selected taxonomy entry.
func (v onlineView) directory(r *onlineRoute) *onlineRoute {
	if r.query.Channel != "categories" {
		return nil
	}
	if r.query.Term.Ref.ItemID == "" {
		return r
	}
	return r.parentDirectory
}

// directoryLinks keeps category selection next to results on wide windows.
func (v onlineView) directoryLinks(r, d *onlineRoute) {
	v.heading(L.WebDirectory())
	for i, t := range d.terms {
		label := v.private(t.Name)
		bg := s.Transparent
		selected := r.query.Term.Ref == t.Ref && r.query.Term.Kind == t.Kind
		if selected {
			bg = v.p.tint
		}
		ui.ButtonBase().Key(fmt.Sprint("web-dir-", i)).Label(label).AccessSelected(selected).Style(s.Width(s.Fill), s.Height(v.controlH()), s.Padding(0, onlineSmallGap), s.Background(bg), s.Justify(s.Center), s.Radius(radiusCtl), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() {
			for v.o.top() != d {
				v.o.pop()
			}
			v.o.term(d.query.Source, t)
		})).Children(func() {
			ui.Text(label).Style(s.FontSize(fontBody), s.TextColor(v.p.text), s.SingleLine(true), s.Ellipsis("…"))
		})
	}
}

// termTiles lays out searchable source-owned terms in even rows.
func (v onlineView) termTiles(r *onlineRoute, terms []webmedia.Term) {
	cols := max(2, int(v.width/onlineTileW))
	for start := 0; start < len(terms); start += cols {
		ui.Row().Style(s.Width(s.Fill), s.Gap(onlineGap)).Children(func() {
			for j := range cols {
				i := start + j
				if i >= len(terms) {
					ui.Box().Style(s.Grow(1), s.Basis(0))
					continue
				}
				t := terms[i]
				label := v.private(t.Name)
				ui.ButtonBase().Key(fmt.Sprint("web-tile-", i)).Label(label).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(onlineTileH), s.Radius(radiusCard), s.Background(v.p.tint), s.Padding(onlineGap), s.Justify(s.Center), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() {
					if v.o.top() != r {
						v.o.pop()
					}
					v.o.term(r.query.Source, t)
				})).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(onlineSmallGap)).Children(func() { v.note(onlineLabel(t.Kind)); v.heading(label) })
				})
			}
		})
	}
}

// tools shows only date and taxonomy controls supported by this source.
func (v onlineView) tools(r *onlineRoute) {
	q := &r.query
	cap := webmedia.CapabilitiesFor(q.Source)
	if q.Term.Ref.ItemID != "" {
		label := onlineLabel(q.Term.Kind)
		if name := r.termName(q.Term); name != "" {
			label += " · " + v.private(name)
		}
		v.heading(label)
	}
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap), s.Align(s.Center)).Children(func() {
		if q.Channel == "categories" && q.Term.Ref.ItemID == "" {
			for _, kind := range cap.Kinds {
				if !webmedia.HasDirectory(q.Source, kind) {
					continue
				}
				v.chip("kind-"+kind, onlineLabel(kind), q.Term.Kind == kind, func() { q.Term.Kind = kind; r.draft.Set(""); r.restart(); r.directory = ui.NewScrollState() })
			}
			return
		}
		if d := v.directory(r); d != nil && v.width < onlineWide {
			v.chip("open-directory", L.WebDirectory(), false, func() { v.o.activate(r); v.o.menu = "directory" })
		}
		if q.Channel == "popular" && q.Source == webmedia.MissAV {
			for _, period := range []struct{ key, label string }{{"day", L.WebDailyRank()}, {"7d", L.WebWeeklyRank()}, {"30d", L.WebMonthlyRank()}} {
				selected := q.Range == period.key || q.Range == "" && period.key == "day"
				v.chip("chart-"+period.key, period.label, selected, func() {
					if !selected {
						v.o.activate(r)
						q.Range = period.key
						q.Sort = ""
						r.restart()
					}
				})
			}
		}
		if q.Channel == "released" || q.Channel == "added" {
			for _, ch := range cap.Channels {
				if ch == "released" || ch == "added" {
					v.chip("date-"+ch, onlineLabel(ch), q.Channel == ch, func() {
						if ch == q.Channel {
							return
						}
						v.o.activate(r)
						push := len(v.o.stack) > 1
						if push {
							v.o.pop()
						}
						v.o.channel(q.Source, ch, push)
					})
				}
			}
			for _, rg := range cap.Ranges {
				label := onlineLabel(rg)
				if rg == "month" && q.Month != "" {
					label = q.Month
				}
				v.chip("range-"+rg, label, q.Range == rg, func() {
					v.o.activate(r)
					if rg == "month" {
						v.o.menu = "month"
						return
					}
					q.Month = ""
					if q.Range == rg {
						q.Range = ""
					} else {
						q.Range = rg
					}
					r.restart()
				})
			}
		}
		if r.scope.Ref.ItemID != "" {
			scoped := onlineTermIndex(q.Filters, r.scope) >= 0
			name := r.termName(r.scope)
			if name == "" {
				name = onlineLabel(r.scope.Kind)
			}
			v.chip("whole-site", L.WebSite(), !scoped, func() { v.o.activate(r); q.Filters = nil; r.restart() })
			v.chip("scope", L.WebOnly()+" · "+v.private(name), scoped, func() {
				v.o.activate(r)
				if scoped {
					q.Filters = nil
				} else {
					q.Filters = []webmedia.Term{r.scope}
				}
				r.restart()
			})
		}
		if q.Channel == "search" {
			v.note(v.private(q.Text))
		}
		active := len(q.Filters) > 0 || q.MinDuration > 0 || q.MaxDuration > 0 || q.Sort != "" && q.Sort != "default"
		v.chip("filters", L.LibFilters()+" · "+L.LibOrder(), active, func() {
			if v.o.top() != r {
				v.o.pop()
			}
			v.o.menu = "filters"
		})
		if active {
			v.chip("clear-filters", L.ActionClearFilter(), false, func() {
				v.o.activate(r)
				q.Filters = nil
				q.MinDuration = 0
				q.MaxDuration = 0
				q.Sort = ""
				r.restart()
			})
		}
	})
}

// sheet opens a keyboard-dismissible source picker, directory or mobile filter sheet.
func (v onlineView) sheet(r *onlineRoute) {
	closeSheet := func() { v.onlineBack() }
	maxH, bodyH := float32(onlineSheetH), float32(onlineSheetBodyH)
	if v.mobile && v.o.menu == "filters" {
		maxH, bodyH = onlinePhoneSheetH, onlinePhoneBodyH
	}
	ui.Overlay(func() {
		panel := ui.Box().Key("web-sheet").Modal().OverlayShortcut(0, ui.KeyEscape, closeSheet).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Background(v.p.scrim), s.Padding(onlinePad), s.Align(s.Center), s.Justify(s.Center))
		if v.mobile {
			panel.Style(s.Justify(s.End))
		}
		panel.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(onlineSheetW), s.MaxHeight(maxH), s.MinHeight(0), s.Background(v.p.pane), s.Padding(onlinePad), s.Radius(radiusDlg), s.Gap(onlineGap)).Children(func() {
				v.scrollViewScoped("web-sheet-scroll", v.o.menu).Style(s.Width(s.Fill), s.MinHeight(0), s.MaxHeight(bodyH), s.Gap(onlineGap)).Children(func() {
					switch v.o.menu {
					case "language":
						v.heading(L.WebLanguage() + " · " + siteLabel(r.query.Source))
						v.websiteLanguageOptions(v.p, "online", r.query.Source, v.mobile)
						v.note(L.WebLanguageHint())
					case "sources":
						for _, id := range filmSources {
							v.chip("site-"+id, siteLabel(id), id == r.query.Source, func() {
								v.o.menu = ""
								if id == r.query.Source {
									return
								}
								if r.query.Channel == "search" {
									draft := r.draft.Peek()
									v.o.pop()
									next := newOnlineRoute(id, "search")
									next.draft.Set(draft)
									v.o.push(next)
								} else {
									v.o.channel(id, "", false)
								}
							})
							if st := v.siteClient().Status(id); st.Err != nil && !st.Checked.IsZero() {
								v.note(onlineError(st.Err))
							}
						}
						btn(v.p, btnOpts{key: "web-site-language", label: L.WebLanguage() + " · " + siteLabel(r.query.Source), icon: icLanguage, onClick: v.act(func() { v.o.menu = "language" })}).Style(s.Height(v.controlH()))
					case "directory":
						if d := v.directory(r); d != nil {
							v.directoryLinks(r, d)
						}
					case "month":
						v.chip("any-month", L.WebAllDates(), r.query.Range == "", func() { r.query.Month = ""; r.query.Range = ""; r.restart(); v.o.menu = "" })
						now := time.Now()
						for i := range 24 {
							month := onlineMonth(now, -i)
							v.chip("month-"+month, month, r.query.Month == month, func() { r.query.Month = month; r.query.Range = "month"; r.restart(); v.o.menu = "" })
						}
					case "filters":
						v.filterOptions(r)
					}
				})
				btn(v.p, btnOpts{key: "web-done", label: L.PairDone(), variant: btnPrimary, wide: true, onClick: closeSheet}).Style(s.Height(v.controlH()), s.NoShrink(true))
			})
		})
	})
}

// websiteLanguageSettings exposes both sites in General without starting a browsing session.
func (a *App) websiteLanguageSettings(mobile bool) {
	p := a.pal()
	ui.Column().Key("site-language-settings").Style(s.Width(s.Fill), s.Gap(onlineGap), s.Padding(onlineGap)).Children(func() {
		ui.Text(L.WebLanguageHint()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
		for i, source := range filmSources {
			if i > 0 {
				ui.Divider()
			}
			ui.Text(siteLabel(source)).Style(s.TextColor(p.text), s.FontWeight(600))
			a.websiteLanguageOptions(p, "settings", source, mobile)
		}
	})
}

// websiteLanguageOptions shares the same per-site choices across both shells and source settings.
func (a *App) websiteLanguageOptions(p *palette, key, source string, mobile bool) {
	pref := a.prefs.Sites[source]
	key += "-" + source
	if source == webmedia.MissAV {
		ui.Row().Key(key+"-locales").Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
			for _, tag := range append([]string{""}, supportedLanguages...) {
				label := L.WebLanguageFollow()
				if tag != "" {
					label = i18n.Autonym(tag)
				}
				selected := pref.Language == tag
				variant := btnDefault
				if selected {
					variant = btnPrimary
				}
				button := btn(p, btnOpts{key: key + "-lang-" + tag, label: label, variant: variant, small: !mobile, onClick: func() { a.saveWebsiteLanguage(source, tag, a.prefs.Sites[source].StrictLanguage) }}).AccessSelected(selected)
				if mobile {
					button.Style(s.MinHeight(onlineTouchH))
				}
			}
		})
	} else {
		ui.Text(L.WebDefaultChinese()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
	}
	ui.Row().Key(key+"-strict-row").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap), s.MinHeight(onlineTouchH)).Children(func() {
		ui.Text(L.WebLanguageStrict()).Style(s.Grow(1), s.MinWidth(0), s.TextColor(p.text))
		toggleSwitch(key+"-strict", pref.StrictLanguage, a.locked, func(on bool) { a.saveWebsiteLanguage(source, a.prefs.Sites[source].Language, on) }).Label(siteLabel(source) + " · " + L.WebLanguageStrict())
	})
}

// filterOptions combines duration, tags and sort without issuing requests until the sheet closes.
func (v onlineView) filterOptions(r *onlineRoute) {
	q := &r.query
	v.heading(L.LibOrder())
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		for _, order := range q.Sorts() {
			label := onlineLabel(order)
			if order == "popular" {
				label = L.WebTotalViews()
			}
			selected := order == q.Sort || order == "default" && q.Sort == ""
			v.chip("sort-"+order, label, selected, func() {
				if !selected {
					q.Sort = order
					r.restart()
				}
			})
		}
	})
	v.heading(L.ReviewFieldDuration())
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		for i, d := range []struct {
			label  string
			lo, hi time.Duration
		}{{L.ScopeAll(), 0, 0}, {L.WebShort(), 0, time.Hour - time.Nanosecond}, {L.WebMedium(), time.Hour, 2 * time.Hour}, {L.WebLong(), 2*time.Hour + time.Nanosecond, 0}} {
			v.chip(fmt.Sprint("duration-", i), d.label, q.MinDuration == d.lo && q.MaxDuration == d.hi, func() { q.MinDuration, q.MaxDuration = d.lo, d.hi; r.restart() })
		}
	})
	if len(r.options) > 0 {
		v.heading(L.WebTags())
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
			for i, t := range r.options {
				if t.Ref == q.Term.Ref && t.Kind == q.Term.Kind {
					continue
				}
				idx := onlineTermIndex(q.Filters, t)
				v.chip(fmt.Sprint("tag-", i), v.private(t.Name), idx >= 0, func() {
					if idx >= 0 {
						q.Filters = slices.Delete(slices.Clone(q.Filters), idx, idx+1)
					} else if len(q.Filters) < 16 {
						q.Filters = append(slices.Clone(q.Filters), t)
					}
					r.restart()
				})
			}
		})
	}
}
