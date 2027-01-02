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
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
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
	onlineTabGap      = 18
	onlineTabLine     = 3
	onlineRowAction   = 30
	onlineQuickWidth  = 104
	onlineQuickPhone  = 76
	onlineQuickHeight = 38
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
	onlineTileW       = 168
	onlineTilePhoneW  = 100
	onlineTileH       = 56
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
	if top := o.top(); top != nil && (len(top.films) > 0 || top.query.Channel == "favorites" || top.query.Channel == "detail") {
		a.loadOnlineFavorites()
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
			title := L.WebTitle()
			if r.query.Channel == "detail" {
				title = L.WebFilmDetails()
			}
			a.paneHeader(paneHead{title: title, lead: func() {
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
	if d := r.parentDirectory; d != nil && r == v.o.top() && d.pages == 0 && d.err == nil && v.o.menu == "" {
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
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(onlineMaxW), s.Grow(1), s.MinHeight(0)).Children(func() {
			scroll := r.scroll
			if v.split && r != v.o.top() && r.preview != nil {
				scroll = r.preview
			}
			ui.ScrollView().Key("web-scroll-"+q.Channel).TrackScroll(scroll).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(onlinePad), s.Padding(onlinePad)).Children(func() { v.content(r) })
			})
			if q.Channel != "favorites" && q.Channel != "detail" && v.siteClient().Enabled(q.Source) {
				if r.pages > 0 && r.err != nil {
					ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(onlineSmallGap), s.Padding(onlineSmallGap, onlinePad)).Children(func() { v.pageFailure(r, r) })
				}
				v.pageBar(r)
			}
			if v.mobile && !v.split && !v.onlineCanBack() {
				ui.Box().Style(s.Height(mobileDockH+mobileDockBottom), s.NoShrink(true))
			}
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
		if v.mobile || v.favorites {
			v.heading(L.WebFilmDetails())
		} else {
			v.note(siteLabel(q.Source))
		}
		if v.mobile || v.favorites {
			ui.Box().Style(s.Grow(1))
		}
		language()
		return
	}
	if v.mobile && !v.favorites && q.Channel != "search" && len(v.o.stack) == 1 && v.width >= onlineSearchMax {
		v.heading(L.WebTitle())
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

// channelBar groups date variants and keeps favorites reachable independently of tab width.
func (v onlineView) channelBar(r *onlineRoute) {
	q := r.query
	channels := webmedia.CapabilitiesFor(q.Source).Channels
	gap := float32(onlineTabGap)
	if v.width < onlineSheetW {
		gap = onlineGap
	}
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(onlineMaxW), s.Padding(0, onlinePad), s.Height(onlineTouchH), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		row := v.scrollViewScoped("web-channels", q.Source)
		onlineWheel(row, v.scrollState("web-channels")).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.MinWidth(0), s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Gap(gap)).Children(func() {
			for _, id := range []string{"discover", "added", "popular", "collections", "subtitles", "categories"} {
				if id == "added" {
					id = onlineNewest(q.Source)
				}
				if !slices.Contains(channels, id) {
					continue
				}
				name := onlineLabel(id)
				active := id == q.Channel
				if id == "added" || id == "released" {
					name = L.WebNew()
					active = q.Channel == "added" || q.Channel == "released"
				}
				color, line, weight := v.p.muted, s.Transparent, s.Weight(500)
				if active {
					color, line, weight = v.p.accentText, v.p.accent, 650
				}
				ui.ButtonBase().Key("web-channel-"+id).Label(name).AccessSelected(active).Style(s.MinWidth(onlineTouchH), s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() {
					if id == "categories" && q.Channel == id && q.Term.Ref.ItemID != "" {
						v.openDirectory(r)
						return
					}
					v.o.channel(q.Source, id, false)
				})).Children(func() {
					ui.Text(name).Style(s.FontSize(fontBody), s.FontWeight(weight), s.TextColor(color), s.SingleLine(true))
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(onlineTabLine), s.Radius(onlineTabLine), s.Background(line))
				})
			}
		})
		if !v.mobile || v.split {
			open := func() {
				v.o.selectedFavorites = true
				if v.mobile {
					v.selectMobileTab(mobTabFavorites)
				} else {
					v.navigateTo(pageFavorites)
				}
			}
			if v.width >= onlineWide {
				btn(v.p, btnOpts{key: "web-favorites", label: L.WebSaved(), icon: icHeart, variant: btnGhost, onClick: open})
			} else {
				v.icon("web-favorites", icHeart, L.WebSaved(), open)
			}
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.MaxWidth(onlineMaxW), s.Height(1), s.NoShrink(true), s.Background(v.p.border))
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
		v.favoriteSummary()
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
		v.heading(L.WebAllCategories())
		if len(r.terms) > 6 && !v.prefs.PrivacyBlur {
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
		if r.pages == 0 || q.Channel == "detail" {
			v.pageFailure(r, r)
		}
		return
	}
	if q.Channel == "detail" || r.pages == 0 {
		return
	}
	if len(r.films) == 0 && (q.Channel != "categories" || len(r.terms) == 0) {
		v.note(L.WebNoResults())
	}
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
			a.showVerificationWindow(other)
			return
		}
		ctx, cancel, ok := a.pageContext()
		if !ok {
			cancel()
			return
		}
		post := ui.Current().Post
		if !a.openPrivateSite(siteLabel(source), target.Raw(), nil, "online:"+source, false, func(values []mygo.Cookie, err error) {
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
					cookie := mediagui.HTTPBrowserCookie(v)
					cookies = append(cookies, &cookie)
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
		a.getManageState().verification.request = ctx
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
	if v.o.reading && !v.o.loaded {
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

// discover keeps one page of recent titles and a single row of category links.
func (v onlineView) discover(r *onlineRoute) {
	if r.pages == 0 {
		return
	}
	v.quickCategories(r, r.terms)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
		v.heading(L.WebAdded())
		ui.Box().Style(s.Grow(1), s.MinWidth(0))
		v.filterButtons(r)
	})
	v.grid(r, r.films)
}

// openDirectory reuses the parent grid when possible, including its search and page.
func (v onlineView) openDirectory(r *onlineRoute) {
	v.o.activate(r)
	if r.parentDirectory != nil && len(v.o.stack) > 1 && v.o.stack[len(v.o.stack)-2] == r.parentDirectory {
		v.o.pop()
		return
	}
	// A link from a film may have no parent directory. Preserve that film's
	// route on Back and avoid restoring a previously selected child as the grid.
	v.o.channel(r.query.Source, "categories", true)
}

// rowArrows moves a strip by whole cells. Each arrow tracks the scroll bounds
// without rebuilding the cards when the user drags or wheels over the strip.
func (v onlineView) rowArrows(key string, ss *ui.ScrollState, step func() float32) {
	for _, forward := range []bool{false, true} {
		label, icon, direction := L.WebLeft(), icArrowLeft, float32(-1)
		if forward {
			label, icon, direction = L.WebRight(), icArrowRight, 1
		}
		side := float32(onlineRowAction)
		if v.mobile {
			side = onlineTouchH
		}
		atEnd := func() bool {
			if forward {
				return ss.X() >= ss.MaxX()
			}
			return ss.X() <= 0
		}
		ui.ButtonBase().Key(fmt.Sprint(key, "-", forward)).Label(label).Tooltip(label).Disabled(atEnd).Style(s.Size(side), s.Radius(side/2), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.BorderColor(v.p.border), s.BorderWidth(1), s.Hover(s.Background(v.p.hover))).OnClick(func() {
			ss.ScrollTo(min(ss.MaxX(), max(0, ss.X()+direction*step())), 0)
		}).Children(func() { ui.Icon(icon).Style(s.Size(fontSection), s.TextColor(v.p.muted)) })
	}
}

// quickCategories lets the user switch directly between equal-width shortcuts.
func (v onlineView) quickCategories(r *onlineRoute, terms []webmedia.Term) {
	compact := v.mobile || v.width < onlineWide
	w, h := float32(onlineQuickWidth), float32(onlineQuickHeight)
	if compact {
		w = onlineQuickPhone
	}
	if v.mobile {
		h = onlineTouchH
	}
	ss := r.horizontal
	ui.Row().Key("web-quick").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineSmallGap), s.Height(h), s.NoShrink(true)).Children(func() {
		row := onlineWheel(ui.ScrollView().Key("web-quick-list").TrackScroll(ss), ss).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(s.Fill), s.Grow(1), s.MinWidth(0), s.Basis(0), s.Gap(onlineSmallGap))
		viewport := row.Size()
		// Use the space left by translated controls and the vertical scrollbar.
		// Integer cell counts keep the last visible shortcut completely on screen.
		cellWidth := func() float32 {
			available := viewport.Get().Width
			if available <= 0 {
				return w
			}
			count := max(1, int((available+onlineSmallGap)/(w+onlineSmallGap)+.5))
			return (available+onlineSmallGap)/float32(count) - onlineSmallGap
		}
		row.Children(func() {
			for i := -1; i < len(terms); i++ {
				name, selected := L.ScopeAll(), r.query.Term.Ref.ItemID == ""
				var term webmedia.Term
				if i >= 0 {
					term = terms[i]
					name = v.private(term.Name)
					selected = term.Ref == r.query.Term.Ref && term.Kind == r.query.Term.Kind
				}
				bg, fg, border := v.p.surface, v.p.text, v.p.border
				if selected {
					bg, fg, border = v.p.tint, v.p.accentText, v.p.accent
				}
				ui.ButtonBase().Key("web-quick-"+strconv.Itoa(i)).Label(name).Tooltip(name).AccessSelected(selected).Style(s.Width(cellWidth), s.Height(h), s.NoShrink(true), s.Radius(radiusCtl), s.Align(s.Center), s.Justify(s.Center), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() {
					if selected {
						return
					}
					v.o.activate(r)
					if i < 0 {
						v.openDirectory(r)
						return
					}
					if r.parentDirectory != nil {
						v.o.pop()
					}
					v.o.term(r.query.Source, term)
					if r.parentDirectory != nil {
						v.o.top().horizontal = ss
					}
				})).Children(func() {
					ui.Text(name).Style(s.FontSize(fontBody), s.MaxWidth(func() float32 { return max(0, cellWidth()-2*onlineSmallGap) }), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(fg))
				})
			}
		})
		if !compact {
			v.rowArrows("web-quick", ss, func() float32 { return (cellWidth() + onlineSmallGap) * 3 })
		}
		open := v.act(func() { v.openDirectory(r) })
		if compact {
			v.icon("web-all-categories", icGrid, L.WebAllCategories(), open)
		} else {
			btn(v.p, btnOpts{key: "web-all-categories", label: L.WebAllCategories(), icon: icGrid, variant: btnGhost, onClick: open})
		}
	})
}

// rail aligns the recommendations with the list grid at each pane width.
func (v onlineView) rail(r, section *onlineRoute) {
	if len(section.films) == 0 || section.err != nil {
		return
	}
	const captionHeight, limit = 64, 10
	cols, gap := float32(v.filmColumns()), v.filmGap()
	w := max(onlineQuickPhone, (v.width-2*onlinePad-(cols-1)*gap)/cols)
	ss := section.horizontal
	ui.Row().Style(s.Width(s.Fill), s.Gap(onlineSmallGap), s.Align(s.Center)).Children(func() {
		v.heading(L.WebRelated())
		ui.Box().Style(s.Grow(1))
		if len(section.films) > int(cols) {
			v.rowArrows("web-related", ss, func() float32 { return (w + gap) * max(1, cols-1) })
		}
	})
	onlineWheel(ui.ScrollView().Key("web-featured-"+section.query.Channel).TrackScroll(ss), ss).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(w/onlinePosterRatio+captionHeight), s.Gap(gap)).Children(func() {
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

// termTiles shares column tracks across the whole directory. Labels never
// affect tile widths, including in the final partially populated row.
func (v onlineView) termTiles(r *onlineRoute, terms []webmedia.Term) {
	minW := float32(onlineTileW)
	compact := v.width < onlineWide
	if compact {
		minW = onlineTilePhoneW
	}
	ui.Box().Key("web-terms").Style(s.Width(s.Fill), s.Columns(s.RepeatAutoFill(s.Fr(1).Min(minW))), s.Gap(onlineGap)).Children(func() {
		for i, t := range terms {
			label := v.private(t.Name)
			ui.ButtonBase().Key("web-tile-"+strconv.Itoa(i)).Label(label).Tooltip(label).Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.MinWidth(0), s.Height(onlineTileH), s.Padding(0, onlineGap), s.Align(s.Center), s.Justify(s.Center), s.Gap(onlineSmallGap), s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(v.p.border), s.Background(v.p.surface), s.Hover(s.Of(s.Background(v.p.tint), s.BorderColor(v.p.accent)))).OnClick(v.act(func() {
				v.o.activate(r)
				v.o.term(r.query.Source, t)
			})).Children(func() {
				ui.Text(label).Style(s.MinWidth(0), s.Shrink(1), s.FontSize(fontBody), s.FontWeight(500), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(v.p.text))
				if !compact {
					ui.Box().Style(s.Grow(1))
					ui.Icon(icChevronR).Style(s.Size(fontBody), s.NoShrink(true), s.TextColor(v.p.muted))
				}
			})
		}
	})
}

// tools shows only date and taxonomy controls supported by this source.
func (v onlineView) tools(r *onlineRoute) {
	q := &r.query
	cap := webmedia.CapabilitiesFor(q.Source)
	if q.Term.Ref.ItemID != "" {
		if d := r.parentDirectory; d != nil && len(d.terms) > 0 {
			v.quickCategories(r, d.terms)
		}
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
			if len(r.terms) > 6 && !v.prefs.PrivacyBlur {
				if v.width >= onlineWide {
					ui.Box().Style(s.Grow(1))
				}
				ui.TextInput(r.draft).Search().Placeholder(L.WebSearch()+" · "+onlineLabel(q.Term.Kind)).Key("web-category-find").Label(L.WebDirectory()).Style(s.Width(s.Fill), s.MaxWidth(onlineSearchMax), s.Height(v.controlH()))
			}
			return
		}
		if q.Channel == "categories" && r.parentDirectory == nil {
			v.icon("web-directory", icGrid, L.WebAllCategories(), v.act(func() { v.openDirectory(r) }))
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
		ui.Box().Style(s.Grow(1), s.MinWidth(0))
		v.filterButtons(r)
	})
}

// filterButtons keeps order and filtering reachable even in narrow split panes.
func (v onlineView) filterButtons(r *onlineRoute) {
	q := r.query
	open := func(menu string) func() { return v.act(func() { v.o.activate(r); v.o.menu = menu }) }
	order := onlineLabel(q.Sort)
	if q.Sort == "popular" {
		order = L.WebTotalViews()
	}
	if order == "" {
		order = L.WebDefault()
	}
	if v.width < onlineSheetW || q.Channel == "popular" || q.Channel == "added" || q.Channel == "released" {
		v.icon("web-order", icLayers, L.LibOrder(), open("sort"))
	} else {
		btn(v.p, btnOpts{key: "web-order", label: order, trailIcon: icChevronDown, onClick: open("sort")}).Style(s.Height(v.controlH()))
	}
	variant := btnDefault
	if len(q.Filters) > 0 || q.MinDuration > 0 || q.MaxDuration > 0 {
		variant = btnPrimary
	}
	btn(v.p, btnOpts{key: "web-filters", label: L.LibFilters(), icon: icSliders, variant: variant, onClick: open("filters")}).Style(s.Height(v.controlH()))
}

// sheet opens a keyboard-dismissible source picker or mobile filter sheet.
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
					case "favorite-sync":
						v.favoriteDevices()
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
					case "sort":
						v.sortOptions(r)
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

// sortOptions uses the underlying addition channel's available site orders on Discover.
func (v onlineView) sortOptions(r *onlineRoute) {
	q := &r.query
	query := *q
	if query.Channel == "discover" {
		query.Channel = "added"
	}
	v.heading(L.LibOrder())
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		for _, order := range query.Sorts() {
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
				v.o.menu = ""
			})
		}
	})
}

// filterOptions defers new requests until the user closes the sheet.
func (v onlineView) filterOptions(r *onlineRoute) {
	q := &r.query
	if len(q.Filters) > 0 || q.MinDuration > 0 || q.MaxDuration > 0 {
		v.chip("clear-filters", L.ActionClearFilter(), false, func() { q.Filters = nil; q.MinDuration = 0; q.MaxDuration = 0; r.restart() })
	}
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
