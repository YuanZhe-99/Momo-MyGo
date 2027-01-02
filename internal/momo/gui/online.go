package gui

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo/ui"
)

var filmSources = []string{webmedia.MissAV, webmedia.Jable}

// siteLabel keeps the source identity independent of changes to its domain.
func siteLabel(source string) string {
	switch source {
	case webmedia.MissAV:
		return L.WebMissAV()
	case webmedia.Jable:
		return L.WebJable()
	}
	return webmedia.Name(source)
}

// onlineState owns one window's private browsing history. Only favorites reach disk.
type onlineState struct {
	positions                map[online.Ref]webMark
	source                   string
	channels                 map[[2]string]*onlineRoute
	paths                    map[[2]string][]*onlineRoute
	last                     map[string]string
	stack                    []*onlineRoute
	recent                   map[string][]string
	menu                     string
	selectedFavorites        bool
	favorites                *onlineRoute
	saved                    []onlineFavorite
	favoriteRevision         uint64
	delivery                 *favoriteDelivery
	syncingFavorites         bool
	reading, loaded, writing bool
	readErr, writeErr        error
	covers                   map[online.Link]*onlineCover
	coverSlots               chan struct{}
}

// onlineRoute keeps every parent list alive while a child result or player is open.
type onlineRoute struct {
	*onlinePage
	query           webmedia.Query
	film            webmedia.Film
	visited         []*onlinePage
	seen            map[online.Ref]bool
	cursors         map[string]bool
	pages           int // Active page, numbered from one after the first successful read.
	pending         *onlineResponse
	preview         *ui.ScrollState
	sections        map[string]*onlineRoute
	parentDirectory *onlineRoute
	draft           *ui.Signal[string]
	scope           webmedia.Term
	focus, restore  bool
	strictLanguage  bool
	err             error
	request         context.Context
	cancel          context.CancelFunc
	refresh         bool
}

// onlineResponse contains one source page, with no playback or transfer addresses resolved.
type onlineResponse struct {
	films []webmedia.Film
	local map[online.Ref]bool
	terms []webmedia.Term
	next  string
	err   error
}

// sitePreference persists only explicit overrides, never site sessions or queries.
type sitePreference struct {
	Domain         string `json:"domain,omitempty"`
	Disabled       bool   `json:"disabled,omitempty"`
	Language       string `json:"language,omitempty"`
	StrictLanguage bool   `json:"strictLanguage,omitempty"`
}

// siteClient restores local switches without making any network requests.
// Sources may need the client before the first window. Bind the stable renderer
// immediately so documents, resource search and covers always require a browser.
func (a *App) siteClient() *webmedia.Client {
	if a.webClient == nil {
		if a.pageRenderer == nil {
			a.bindPageRenderer(nil)
		}
		a.webClient = webmedia.New()
		a.webClient.RenderPage = a.pageRenderer
		a.webClient.BrowserOnly = true
		if a.node != nil {
			a.webClient.Logins = a.node.WebsiteLogins()
		}
		for _, id := range []string{webmedia.MissAV, webmedia.Jable, webmedia.Mag18} {
			pref := a.prefs.Sites[id]
			a.webClient.SetStrictLanguage(id, pref.StrictLanguage)
			if id != webmedia.Mag18 && !a.webClient.SetDomain(id, pref.Domain) {
				continue
			}
			a.webClient.SetEnabled(id, !pref.Disabled)
		}
	}
	return a.webClient
}

// setSiteEnabled remembers the user's switch across locks and restarts.
func (a *App) setSiteEnabled(source string, enabled bool) {
	a.saveSite(source, a.siteClient().Name(source), enabled)
}

// saveSite retires activity tied to the previous host before activating a new one.
func (a *App) saveSite(source, host string, enabled bool) {
	if a.locked {
		return
	}
	c := a.siteClient()
	changed := host != c.Name(source)
	if changed && !c.SetDomain(source, host) {
		return
	}
	if v := a.getManageState().verification; (changed || !enabled) && v != nil && v.site == "online:"+source {
		a.closeVerification()
	}
	c.SetEnabled(source, enabled)
	p := a.prefs
	p.Sites = maps.Clone(p.Sites)
	if p.Sites == nil {
		p.Sites = make(map[string]sitePreference)
	}
	if host == webmedia.Name(source) {
		host = ""
	}
	pref := p.Sites[source]
	pref.Domain, pref.Disabled = host, !enabled
	p.Sites[source] = pref
	a.savePrefs(p)
	if (changed || !enabled) && a.webPlayerActive() && a.webPlayer.ref.AdapterID == source {
		a.closeWebPlayer()
	}
	if source == webmedia.Mag18 && !enabled {
		a.leaveResources(true)
	}
	if o := a.online; (changed || !enabled) && o != nil && slices.Contains(filmSources, source) {
		for k, r := range o.channels {
			if k[0] == source {
				r.stop()
				delete(o.channels, k)
			}
		}
		delete(o.recent, source)
		for ref := range o.positions {
			if ref.AdapterID == source {
				delete(o.positions, ref)
			}
		}
		delete(o.last, source)
		for key := range o.paths {
			if key[0] == source {
				delete(o.paths, key)
			}
		}
		for _, r := range o.stack {
			if r.query.Source == source {
				o.reset()
				break
			}
		}
		for i, f := range o.favorites.films {
			if f.Ref.AdapterID == source {
				o.favorites.films[i].Cover = online.Link{}
			}
		}
		o.clearCovers()
	}
	a.changed()
}

// saveWebsiteLanguage keeps language choices independent of domain edits and browsing permission.
func (a *App) saveWebsiteLanguage(source, language string, strict bool) {
	if a.locked || !slices.Contains(filmSources, source) || language != "" && (source != webmedia.MissAV || !slices.Contains(supportedLanguages, language)) {
		return
	}
	p := a.prefs
	pref := p.Sites[source]
	if pref.Language == language && pref.StrictLanguage == strict {
		return
	}
	pref.Language, pref.StrictLanguage = language, strict
	p.Sites = maps.Clone(p.Sites)
	if p.Sites == nil {
		p.Sites = make(map[string]sitePreference)
	}
	p.Sites[source] = pref
	if a.webClient != nil {
		a.webClient.SetStrictLanguage(source, strict)
	}
	if a.online != nil {
		for _, r := range a.online.stack {
			if r.query.Source == source {
				r.stop()
			}
		}
	}
	a.savePrefs(p)
}

// onlineModel creates the in-memory session without scheduling network activity.
func (a *App) onlineModel() *onlineState {
	if a.online == nil {
		a.online = &onlineState{
			source:     filmSources[0],
			channels:   make(map[[2]string]*onlineRoute),
			paths:      make(map[[2]string][]*onlineRoute),
			last:       make(map[string]string),
			recent:     make(map[string][]string),
			favorites:  newOnlineRoute("", "favorites"),
			covers:     make(map[online.Link]*onlineCover),
			coverSlots: make(chan struct{}, 4),
		}
	}
	return a.online
}

// newOnlineRoute attaches independent scroll positions to a source-scoped request.
func newOnlineRoute(source, channel string) *onlineRoute {
	r := &onlineRoute{query: webmedia.Query{Source: source, Channel: channel}, onlinePage: newOnlinePage()}
	if channel == "categories" {
		r.draft = ui.NewSignal("")
		if kinds := webmedia.CapabilitiesFor(source).Kinds; len(kinds) > 0 {
			r.query.Term.Kind = kinds[0]
		}
	}
	if channel == "search" {
		r.draft = ui.NewSignal("")
		r.focus = true
	}
	return r
}

// top returns the active destination, or nil outside online browsing.
func (o *onlineState) top() *onlineRoute {
	if len(o.stack) == 0 {
		return nil
	}
	return o.stack[len(o.stack)-1]
}

// stop invalidates deliveries even if the same route is immediately reopened.
func (r *onlineRoute) stop() {
	if r == nil {
		return
	}
	for _, section := range r.sections {
		section.stop()
	}
	r.parentDirectory.stop()
	r.cancelRead()
}

// cancelRead retires just this page's request or verification, leaving the parent directory alone.
func (r *onlineRoute) cancelRead() {
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
		r.request = nil
	}
}

// reset dismisses transient children and menus while preserving channel history.
func (o *onlineState) reset() {
	for _, r := range o.stack {
		r.stop()
	}
	o.stack = nil
	o.menu = ""
	o.delivery = nil
}

// push opens a nested page and suspends its parent until Back.
func (o *onlineState) push(r *onlineRoute) {
	o.top().stop()
	o.menu = ""
	o.stack = append(o.stack, r)
}

// channel switches the current site tab or pushes a full section from Discover.
func (o *onlineState) channel(source, name string, push bool) {
	if name == "" {
		name = o.last[source]
		if name == "" {
			name = "discover"
		}
	}
	if !push {
		// Remember directly selected taxonomy pages independently of each site's tabs.
		if len(o.stack) > 0 && o.stack[0] != o.favorites {
			root := o.stack[0]
			depth := 1
			for depth < len(o.stack) && o.stack[depth].query.Channel == "categories" && o.stack[depth].query.Term.Ref.ItemID != "" {
				depth++
			}
			o.paths[[2]string{root.query.Source, root.query.Channel}] = slices.Clone(o.stack[:depth])
		}
		o.reset()
		o.source = source
		o.last[source] = name
	}
	k := [2]string{source, name}
	if !push && len(o.paths[k]) > 0 {
		o.stack = slices.Clone(o.paths[k])
		delete(o.paths, k)
		return
	}
	r := o.channels[k]
	if r == nil {
		r = newOnlineRoute(source, name)
		o.channels[k] = r
	}
	o.push(r)
}

// detail changes only the preview when selecting another card in a split pane.
func (o *onlineState) detail(parent *onlineRoute, film webmedia.Film) {
	if o.top() != parent {
		o.pop()
	}
	parent.selected = film.Ref
	parent.preview = ui.NewScrollState()
	parent.restore = true
	r := newOnlineRoute(film.Ref.AdapterID, "detail")
	r.query.Locale = parent.query.Locale
	r.strictLanguage = parent.strictLanguage
	r.film = film
	r.local = parent.local
	if section := parent.sections[parent.selectedSection]; section != nil {
		r.local = section.local
	}
	o.push(r)
}

// term preserves the originating category, search or film on the return stack.
func (o *onlineState) term(source string, term webmedia.Term) {
	r := newOnlineRoute(source, "categories")
	r.query.Term = term
	if parent := o.top(); parent != nil && parent.query.Source == source {
		r.query.Locale = parent.query.Locale
		r.strictLanguage = parent.strictLanguage
		if parent.query.Channel == "categories" && parent.query.Term.Ref.ItemID == "" && parent.query.Term.Kind == term.Kind {
			r.parentDirectory = parent
		}
	}
	o.push(r)
}

// pop restores the original list and its focused card after leaving a film.
func (o *onlineState) pop() {
	r := o.top()
	r.stop()
	o.stack = slices.Delete(o.stack, len(o.stack)-1, len(o.stack))
	if p := o.top(); p != nil && r.query.Channel == "detail" {
		p.restore = true
		p.preview = nil
	}
}

// activate closes a split preview before a left-pane control changes the list.
func (o *onlineState) activate(r *onlineRoute) {
	if o.top() != r && len(o.stack) > 1 && o.stack[len(o.stack)-2] == r {
		o.pop()
	}
}

// onlineCanBack exposes menus and nested routes to the common Back dispatcher.
func (a *App) onlineCanBack() bool {
	return a.online != nil && (a.online.menu != "" || len(a.online.stack) > 1)
}

// onlineBack dismisses one sheet or route without touching local navigation.
func (a *App) onlineBack() bool {
	if !a.onlineCanBack() {
		return false
	}
	if a.online.menu != "" {
		a.online.menu = ""
	} else {
		a.online.pop()
	}
	a.changed()
	return true
}

// leaveOnline cancels obsolete work and erases all sensitive state on lock or shutdown.
func (a *App) leaveOnline(clear bool) {
	if o := a.online; o != nil {
		o.reset()
		o.clearCovers()
	}
	if clear {
		if c := a.webClient; c != nil {
			for _, id := range []string{webmedia.MissAV, webmedia.Jable, webmedia.Mag18} {
				c.SetEnabled(id, false)
			}
		}
		a.online = nil
		a.webClient = nil
	}
}

// openOnlineSearch focuses an explicit search without sending a request while typing.
func (a *App) openOnlineSearch() bool {
	if a.locked || a.online == nil || a.online.top() == nil {
		return false
	}
	o := a.online
	r := o.top()
	if r.query.Channel == "favorites" {
		return false
	}
	if r.query.Channel != "search" {
		q := newOnlineRoute(r.query.Source, "search")
		q.query.Locale = r.query.Locale
		q.strictLanguage = r.strictLanguage
		if r.query.Term.Ref.ItemID != "" {
			q.scope = r.query.Term
			q.scope.Name = r.termName(q.scope)
			q.query.Filters = []webmedia.Term{q.scope}
		}
		o.push(q)
	} else {
		r.focus = true
		o.menu = ""
	}
	a.changed()
	return true
}

// submit sends just the user-confirmed text and the optional category restriction.
func (o *onlineState) submit(r *onlineRoute) {
	text := strings.TrimSpace(r.draft.Peek())
	if text == "" {
		return
	}
	r.query.Text = text
	r.focus = false
	recent := slices.DeleteFunc(o.recent[r.query.Source], func(s string) bool { return text == s })
	o.recent[r.query.Source] = append([]string{text}, recent[:min(5, len(recent))]...)
	r.restart()
}

// restart invalidates cursors when the user changes the request.
func (r *onlineRoute) restart() {
	r.cancelRead()
	// Preserve the open filter sheet until the replacement page arrives.
	options := r.options
	r.onlinePage = newOnlinePage()
	r.options = options
	r.visited = nil
	r.seen = nil
	r.cursors = nil
	r.pending = nil
	r.err = nil
	r.pages = 0
	r.refresh = false
	r.preview = nil
	r.restore = false
}

// onlineTermIndex identifies a filter independently of its localized label.
func onlineTermIndex(terms []webmedia.Term, term webmedia.Term) int {
	return slices.IndexFunc(terms, func(t webmedia.Term) bool { return t.Kind == term.Kind && t.Ref == term.Ref })
}

// termName recovers a translated label without mutating the query bound to a page cursor.
func (r *onlineRoute) termName(term webmedia.Term) string {
	if term.Name != "" {
		return term.Name
	}
	if d := r.parentDirectory; d != nil && d.query.Locale == r.query.Locale {
		if i := onlineTermIndex(d.terms, term); i >= 0 {
			return d.terms[i].Name
		}
	}
	for _, film := range r.films {
		if i := onlineTermIndex(film.Terms, term); i >= 0 && film.Terms[i].Name != "" {
			return film.Terms[i].Name
		}
	}
	return ""
}

// appendOnlineTerms deduplicates taxonomy entries by kind and opaque identifier.
func appendOnlineTerms(dst []webmedia.Term, input ...webmedia.Term) []webmedia.Term {
	for _, term := range input {
		if term.Ref.ItemID != "" && term.Name != "" && onlineTermIndex(dst, term) < 0 {
			dst = append(dst, term)
		}
	}
	return dst
}

// applyPending replaces the current list only after the user accepts the new arrivals.
func (r *onlineRoute) applyPending() {
	if r.pending == nil {
		return
	}
	data := *r.pending
	r.restart()
	r.accept(data, false)
}

// accept advances only after a successful read. Date lists check the first page
// for new arrivals without moving the reader or invalidating visited pages.
func (r *onlineRoute) accept(data onlineResponse, refresh bool) {
	r.err = data.err
	if data.err != nil {
		return
	}
	if refresh && len(r.visited) > 0 {
		switch r.query.Channel {
		case "discover", "released", "added":
			first := r.visited[0].films
			// Local filters can leave page one empty while later pages have matches.
			r.pending = nil
			if len(first) > 0 || len(r.visited) > 1 {
				if len(data.films) > 0 && (len(first) == 0 || data.films[0].Ref != first[0].Ref) {
					r.pending = &data
				}
				return
			}
		}
	}
	if refresh {
		r.restart()
	}
	priorOptions := r.options
	if len(r.visited) == 0 {
		r.options = nil
		r.cursors = make(map[string]bool)
		r.seen = make(map[online.Ref]bool)
	} else {
		cursor := r.visited[len(r.visited)-1].next
		if cursor == "" {
			return
		}
		r.onlinePage = newOnlinePage()
		r.cursor = cursor
		r.restore = false
	}
	r.cursors[r.cursor] = true
	r.local = make(map[online.Ref]bool)
	for _, f := range data.films {
		if f.Ref.Validate(r.query.Source) != nil || r.seen[f.Ref] || r.query.Channel == "released" && f.Released.IsZero() {
			continue
		}
		r.seen[f.Ref] = true
		r.films = append(r.films, f)
		r.local[f.Ref] = data.local[f.Ref]
		if r.query.Channel == "detail" && r.film.Ref == f.Ref {
			r.film = f
			r.sections = nil
			if len(f.Related) > 0 {
				section := newOnlineRoute(f.Ref.AdapterID, "related")
				section.accept(onlineResponse{films: f.Related, local: data.local}, false)
				r.sections = map[string]*onlineRoute{"related": section}
			}
		}
		for _, t := range f.Terms {
			if t.Kind == "tag" || t.Kind == "genre" {
				r.options = appendOnlineTerms(r.options, t)
			}
		}
	}
	// Keep selected filters removable even when a later page has no matches.
	for _, filter := range r.query.Filters {
		if idx := onlineTermIndex(priorOptions, filter); idx >= 0 {
			r.options = appendOnlineTerms(r.options, priorOptions[idx])
		}
	}
	switch r.query.Channel {
	case "discover":
		if len(r.visited) == 0 {
			r.terms = appendOnlineTerms(nil, data.terms...)
		} else {
			r.terms = r.visited[0].terms
		}
	case "categories":
		// A directory query has one kind. Switching kind restarts its cursor chain.
		for _, term := range data.terms {
			if term.Ref.Validate(r.query.Source) == nil && term.Kind == r.query.Term.Kind && term.Name != "" && !r.seen[term.Ref] {
				r.seen[term.Ref] = true
				r.terms = append(r.terms, term)
			}
		}
	}
	if !r.cursors[data.next] {
		r.next = data.next
	}
	r.visited = append(r.visited, r.onlinePage)
	r.pages = len(r.visited)
}

// owns accepts the active list, its category directory and its visible sections.
func (o *onlineState) owns(r *onlineRoute) bool {
	parent := o.top()
	return parent != nil && r != nil && (parent == r || parent.parentDirectory == r || parent.sections[r.query.Channel] == r)
}

// localWebMatches checks one result page in a single read of the local media
// database. A code match is a work-level hint only, never an edition or file claim.
func localWebMatches(ctx context.Context, store *storage.Store, codes map[online.Ref]string) map[online.Ref]bool {
	ids := make([]identity.MediaID, 0, len(codes))
	byRef := make(map[online.Ref]identity.MediaID, len(codes))
	for ref, text := range codes {
		code := avidentity.ParseCode(text)
		if !code.Matched {
			continue
		}
		if mid, err := identity.MediaIDForCode(code.Namespace, code.Code); err == nil {
			ids = append(ids, mid)
			byRef[ref] = mid
		}
	}
	if len(ids) == 0 || ctx.Err() != nil {
		return nil
	}
	found, err := store.FilterMediaIDs(ctx, ids, storage.WorkFilter{AvailableOnly: true, HasFilesOnly: true})
	if err != nil || len(found) == 0 {
		return nil
	}
	local := make(map[online.Ref]bool, len(found))
	for ref, mid := range byRef {
		if found[mid] {
			local[ref] = true
		}
	}
	return local
}

// requestOnline reads exactly one page for the active route and rejects late deliveries.
func (a *App) requestOnline(r *onlineRoute, refresh bool) {
	o := a.online
	if o == nil || !o.owns(r) || a.locked || !a.canReadPage() || r.request != nil && r.request.Err() == nil {
		return
	}
	c := a.siteClient()
	q := r.query
	// A category directory uses its parent page's language.
	q.Locale = o.top().query.Locale
	r.query.Locale = q.Locale
	discovery := q.Channel == "discover"
	if discovery {
		q.Channel = "added"
	}
	if !c.Enabled(q.Source) || q.Channel == "search" && q.Text == "" {
		return
	}
	if !refresh && len(r.visited) > 0 {
		q.Cursor = r.visited[len(r.visited)-1].next
		if q.Cursor == "" {
			return
		}
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	r.cancelRead()
	r.request, r.cancel, r.refresh, r.err = ctx, cancel, refresh, nil
	ref := r.film.Ref
	post := ui.Current().Post
	store := a.node.Store()
	a.runRead(func() {
		data := onlineResponse{}
		switch {
		case q.Channel == "detail":
			film, err := c.Detail(ctx, ref, q.Locale)
			data.err = err
			if err == nil {
				if film.Ref != ref {
					data.err = online.ErrInvalid
				} else {
					data.films = []webmedia.Film{film}
				}
			}
		case q.Channel == "categories" && q.Term.Ref.ItemID == "":
			page, err := c.Categories(ctx, q)
			data.terms, data.next, data.err = page.Items, page.NextCursor, err
		default:
			page, err := c.Browse(ctx, q)
			data.films, data.next, data.err = page.Items, page.NextCursor, err
			if discovery && err == nil && q.Cursor == "" {
				for _, film := range page.Items {
					data.terms = appendOnlineTerms(data.terms, film.Terms...)
				}
				if kinds := webmedia.CapabilitiesFor(q.Source).Kinds; len(data.terms) == 0 && len(kinds) > 0 {
					terms, _ := c.Categories(ctx, webmedia.Query{Source: q.Source, Locale: q.Locale, Term: webmedia.Term{Kind: kinds[0]}})
					data.terms = terms.Items
				}
			}
		}
		codes := make(map[online.Ref]string, len(data.films))
		for _, f := range data.films {
			codes[f.Ref] = f.Code
			for _, related := range f.Related {
				codes[related.Ref] = related.Code
			}
		}
		data.local = localWebMatches(ctx, store, codes)
		post(func() {
			defer cancel()
			if a.online != o || !o.owns(r) || r.request != ctx || ctx.Err() != nil || a.locked || !c.Enabled(q.Source) || !a.canReadPage() || o.top().query.Locale != q.Locale {
				return
			}
			r.request, r.cancel = nil, nil
			r.accept(data, refresh)
			a.changed()
		})
	})
}

// onlineError exposes only actionable, translated status categories.
func onlineError(err error) string {
	switch {
	case errors.Is(err, web.ErrNoRenderer):
		return L.VerifyFlowUnavailable()
	case errors.Is(err, webmedia.ErrLanguage):
		return L.WebLanguageMismatch()
	case errors.Is(err, webmedia.ErrVerification):
		return L.WebVerify()
	case errors.Is(err, webmedia.ErrRestricted):
		return L.WebBlocked()
	case errors.Is(err, online.ErrUnauthorized):
		return L.WebLogin()
	case errors.Is(err, online.ErrRateLimited):
		return L.WebLimited()
	case errors.Is(err, online.ErrNotFound):
		return L.WebMissing()
	case errors.Is(err, online.ErrUnsupported):
		return L.WebUnsupported()
	case errors.Is(err, webmedia.ErrLayout), errors.Is(err, online.ErrInvalid):
		return L.WebChanged()
	default:
		return L.WebUnavailable()
	}
}

// onlineMonth returns a month relative to the first day, avoiding end-of-month overflow.
func onlineMonth(now time.Time, offset int) string {
	return now.AddDate(0, 0, 1-now.Day()).AddDate(0, offset, 0).Format("2006-01")
}
