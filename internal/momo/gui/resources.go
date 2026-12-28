package gui

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/download"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/egoist/mygo/ui"
)

// resourceState belongs to the unlocked window. Source keys, inputs and candidates never enter preferences.
type resourceState struct {
	parent           *resourceState
	coveredDetail    *visit // mobile detail beneath this particular queue
	active           bool
	version          uint64
	key, code, title string
	inputs           map[string]string
	input            *ui.Signal[string]
	list, browse     *resourceList
	review           *resourceReview
	queue            *mediagui.DownloadDraft
	highlight        download.Item
	queueScroll      *ui.ScrollState
	matches          map[string]download.Item
	last             download.Destination
	request          context.Context
	cancel           context.CancelFunc
	search           func(context.Context, webmedia.Query) (online.Page[webmedia.Resource], error)
}

// resourceList keeps search and empty-query browsing independent, including their paging and scroll anchors.
type resourceList struct {
	query, next          string
	cursors              map[string]bool
	rows                 []*resourceRow
	selected             *resourceRow
	scroll               *ui.ScrollState
	quality, size, order *ui.Signal[string]
	hide                 *ui.Signal[bool]
	err                  error
}

// resourceRow retains all source references merged by a validated engine key.
type resourceRow struct {
	webmedia.Resource
	refs               []online.Ref
	key                string
	index, rank        int
	unsupported, local bool
}

// resourceReview records one confirmation, including the immutable target of a retry.
type resourceReview struct {
	row                         *resourceRow
	replace, staged, submitting bool
	targets                     []download.Destination
	target                      download.Destination
	id                          string
	err                         error
}

// newResourceList creates a fresh result set only on explicit search or browse.
func newResourceList(query string) *resourceList {
	order := "match"
	if query == "" {
		order = "date"
	}
	return &resourceList{query: query, cursors: map[string]bool{}, scroll: ui.NewScrollState(), quality: ui.NewSignal(""), size: ui.NewSignal(""), order: ui.NewSignal(order), hide: ui.NewSignal(false)}
}

// resourceRank compares canonical works conservatively, treating known alternate cuts and parts separately.
func resourceRank(query string, r webmedia.Resource) int {
	if query == "" {
		return -1
	}
	want, got := avidentity.ParseCode(query), avidentity.ParseCode(r.Title)
	if !got.Matched {
		got = avidentity.ParseCode(r.Code)
	}
	if want.Matched && got.Matched {
		if want.Namespace != got.Namespace || want.Code != got.Code {
			return 2
		}
		if want.Part != got.Part || avidentity.ExtractCutProfile(query) != avidentity.ExtractCutProfile(r.Title) {
			return 1
		}
		return 0
	}
	if strings.EqualFold(strings.TrimSpace(r.Title), query) {
		return 0
	}
	return 2
}

// checkResource applies both the site's shape contract and the engine's tracker and topic policy.
// Detail-only listings have no reusable identity until resolved by an explicit selection.
func checkResource(v webmedia.Resource, query string) *resourceRow {
	if v.Ref.Validate(webmedia.Mag18) != nil || strings.TrimSpace(v.Title) == "" || v.SizeBytes != nil && *v.SizeBytes < 0 || v.Seeders != nil && *v.Seeders < 0 || v.Leechers != nil && *v.Leechers < 0 {
		return nil
	}
	switch strings.ToLower(v.Quality) {
	case "2160p", "4k":
		v.Quality = "4K"
	case "8k":
		v.Quality = "8K"
	case "720p", "1080p", "480p":
		v.Quality = strings.ToLower(v.Quality)
	default:
		v.Quality = ""
	}
	row := &resourceRow{Resource: v, refs: []online.Ref{v.Ref}, rank: resourceRank(query, v)}
	if v.URI.Raw() != "" {
		key, e := download.MagnetKey(v.URI.Raw())
		if e != nil || v.Validate(webmedia.Mag18) != nil {
			row.unsupported = true
			row.URI = online.Link{}
		} else {
			row.key = key
		}
	}
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(v.Title)), ".iso") {
		row.unsupported = true
	}
	return row
}

// inspectResources reads only local availability for the returned page. A matching work does not imply the same file.
func inspectResources(ctx context.Context, a *App, items []webmedia.Resource, query string) []*resourceRow {
	var rows []*resourceRow
	codes := make(map[online.Ref]string, len(items))
	for _, v := range items {
		if ctx.Err() != nil {
			break
		}
		row := checkResource(v, query)
		if row == nil {
			continue
		}
		codes[v.Ref] = cmp.Or(v.Code, v.Title)
		rows = append(rows, row)
	}
	local := localWebMatches(ctx, a.node.Store(), codes)
	for _, row := range rows {
		row.local = local[row.Ref]
	}
	return rows
}

// merge folds repeated pages by reference and compatible reposts by engine identity, never by title or size.
func (l *resourceList) merge(rows []*resourceRow, cursor, next string) {
	seen := map[online.Ref]bool{}
	keys := map[string]*resourceRow{}
	for _, r := range l.rows {
		for _, ref := range r.refs {
			seen[ref] = true
		}
		if r.key != "" {
			keys[r.key] = r
		}
	}
	count := len(seen)
	for _, r := range rows {
		if seen[r.Ref] {
			continue
		}
		seen[r.Ref] = true
		if dst := keys[r.key]; dst != nil {
			dst.refs = append(dst.refs, r.refs...)
			if r.Seeders != nil && (dst.Seeders == nil || *r.Seeders > *dst.Seeders) {
				dst.Seeders = r.Seeders
			}
			if dst.SizeBytes == nil {
				dst.SizeBytes = r.SizeBytes
			}
			if dst.Quality == "" {
				dst.Quality = r.Quality
			}
			if r.Published.After(dst.Published) {
				dst.Published = r.Published
			}
			if l.selected == r {
				l.selected = dst
			}
			continue
		}
		if r.key != "" {
			keys[r.key] = r
		}
		r.index = len(l.rows)
		l.rows = append(l.rows, r)
	}
	l.cursors[cursor] = true
	if l.cursors[next] || len(rows) > 0 && count == len(seen) {
		next = ""
	}
	l.next = next
}

// descendingResource sorts a missing measurement after a known zero.
func descendingResource[T cmp.Ordered](a, b *T) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	return cmp.Compare(*b, *a)
}

// visible filters and stably sorts all loaded pages without touching the selected item or cursor.
func (l *resourceList) visible(matches map[string]download.Item, quality, size, order string, hide bool) []*resourceRow {
	rows := make([]*resourceRow, 0, len(l.rows))
	for _, r := range l.rows {
		if quality != "" && quality != r.Quality || hide && (r.local || matches[r.key].ID != "") {
			continue
		}
		if size != "" {
			if r.SizeBytes == nil {
				continue
			}
			n := *r.SizeBytes
			if size == "s" && n >= 2<<30 || size == "m" && (n < 2<<30 || n > 8<<30) || size == "l" && n <= 8<<30 {
				continue
			}
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b *resourceRow) int {
		switch order {
		case "size":
			return descendingResource(a.SizeBytes, b.SizeBytes)
		case "date":
			return b.Published.Compare(a.Published)
		case "match":
			if a.rank != b.rank {
				return cmp.Compare(a.rank, b.rank)
			}
		}
		return descendingResource(a.Seeders, b.Seeders)
	})
	return rows
}

// resourceQuery bounds prefilled text to the same length and single line the site accepts.
func resourceQuery(raw string) string {
	if strings.Contains(raw, "://") || strings.Contains(strings.ToLower(raw), "magnet:") || strings.Contains(raw, `\`) {
		return ""
	}
	text := []rune(strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, raw)))
	return string(text[:min(len(text), magQueryLimit)])
}

// findResources opens a private editable draft. A blank origin denotes the Downloads entry point.
func (a *App) findResources(key, code, title string) {
	if a.locked || a.node == nil || a.node.Downloads == nil {
		return
	}
	if a.resources == nil {
		a.resources = &resourceState{inputs: map[string]string{}, search: a.siteClient().Magnets}
	}
	r := a.resources
	if r.active {
		if !a.nav.resourceCovered {
			return
		}
		r = &resourceState{parent: r, inputs: r.inputs, last: r.last, search: r.search}
		a.resources = r
		a.nav.resourceCovered = false
	}
	parsed := avidentity.ParseCode(resourceQuery(code))
	r.active, r.key, r.code, r.title = true, key, parsed.Code, resourceQuery(title)
	text, ok := r.inputs[key]
	if !ok {
		text = cmp.Or(r.code, r.title)
	}
	r.input = ui.NewSignal(text)
	r.version++
	a.changed()
}

// resourceActive reports whether Back belongs to a resource route.
func (a *App) resourceActive() bool { return a.resources != nil && a.resources.active }

// stop discards pending work before a navigation change or a new request.
func (r *resourceState) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.request = nil
	r.cancel = nil
}

// discardReview clears only the staged source and leaves the surrounding list intact.
func (a *App) discardReview() {
	r := a.resources
	if v := r.review; v != nil && v.staged {
		a.downloadDraft.ClearPrefill(v.row.URI.Raw())
	}
	r.review = nil
}

// leaveResources purges links, tasks, targets and pending work. Lock also forgets edited queries.
func (a *App) leaveResources(clear bool) {
	r := a.resources
	if r == nil {
		return
	}
	r.stop()
	a.discardReview()
	if clear {
		a.resources = nil
		return
	}
	if r.active {
		if len(r.inputs) >= 32 {
			r.inputs = map[string]string{}
		}
		r.inputs[r.key] = r.input.Peek()
	}
	a.resources = &resourceState{inputs: r.inputs, last: r.last, search: r.search}
}

// resourceBack unwinds one layer and returns to the original route without switching tabs.
func (a *App) resourceBack() bool {
	if !a.resourceActive() {
		return false
	}
	r := a.resources
	if r.review != nil && r.review.submitting {
		return true
	}
	r.stop()
	switch {
	case r.queue != nil:
		r.queue = nil
		r.queueScroll = nil
		a.refreshResourceMatches()
	case r.review != nil:
		a.discardReview()
	case r.key == "" && r.list != nil && r.list.query != "":
		r.list = r.browse
		r.highlight = download.Item{}
	default:
		a.leaveResources(false)
		if r.parent != nil {
			r.parent.inputs = a.resources.inputs
			a.resources = r.parent
			a.nav.resourceCovered = true
		}
	}
	r.version++
	a.changed()
	return true
}

// resourceJob publishes only to the unlocked route which originated the request.
// Cancellable reads follow page visibility. Approved work uses the application's lifetime.
func (a *App) resourceJob(submit bool, work func(context.Context) func()) {
	r := a.resources
	if !a.resourceActive() || a.locked || !a.canReadPage() {
		return
	}
	r.stop()
	var ctx context.Context
	var cancel context.CancelFunc
	if submit {
		ctx, cancel = context.WithCancel(a.ctx)
	} else {
		var ok bool
		ctx, cancel, ok = a.pageContext()
		if !ok {
			cancel()
			return
		}
	}
	r.request, r.cancel = ctx, cancel
	r.version++
	a.changed()
	post := ui.Current().Post
	a.runRead(func() {
		apply := work(ctx)
		post(func() {
			defer cancel()
			if a.resources != r || !r.active || r.request != ctx || a.locked {
				return
			}
			r.request, r.cancel = nil, nil
			if ctx.Err() == nil && a.siteClient().Enabled(webmedia.Mag18) {
				apply()
			} else if r.review == nil && r.list != nil && len(r.list.rows) == 0 {
				r.list.err = webmedia.ErrNetwork
			}
			r.version++
			a.changed()
		})
	})
}

// requestResources asks for exactly one page. No other site, user identifier or movie reference is forwarded.
func (a *App) requestResources(list *resourceList) {
	r, c := a.resources, a.siteClient()
	if !c.Enabled(webmedia.Mag18) || r.review != nil {
		return
	}
	r.list = list
	list.err = nil
	r.highlight = download.Item{}
	if list.query == "" {
		r.browse = list
	}
	q := webmedia.Query{Source: webmedia.Mag18, Channel: "search", Text: list.query, Cursor: list.next}
	if q.Text == "" {
		q.Channel = "latest"
	}
	a.resourceJob(false, func(ctx context.Context) func() {
		page, err := r.search(ctx, q)
		rows := inspectResources(ctx, a, page.Items, q.Text)
		var matches map[string]download.Item
		if err == nil && slices.ContainsFunc(rows, func(row *resourceRow) bool { return row.key != "" }) {
			_, matches, _ = a.node.Downloads.ReviewMagnets(ctx)
		}
		return func() {
			list.err = err
			if err == nil {
				list.merge(rows, q.Cursor, page.NextCursor)
				if matches != nil {
					r.matches = matches
				}
			}
		}
	})
}

// refreshResourceMatches reconciles cancellations, completion and delivery after returning from the queue.
func (a *App) refreshResourceMatches() {
	r := a.resources
	r.matches = nil
	r.highlight = download.Item{}
	a.resourceJob(false, func(ctx context.Context) func() {
		_, matches, _ := a.node.Downloads.ReviewMagnets(ctx)
		return func() { r.matches = matches }
	})
}

// reviewResource resolves only the explicitly selected listing. No download is created here.
func (a *App) reviewResource(row *resourceRow) {
	r, c := a.resources, a.siteClient()
	if row.unsupported || r.request != nil || !c.Enabled(webmedia.Mag18) {
		return
	}
	r.list.selected = row
	review := &resourceReview{row: row, id: download.NewID()}
	r.review = review
	item, query := row.Resource, r.list.query
	a.resourceJob(false, func(ctx context.Context) func() {
		var err error
		if item.URI.Raw() == "" {
			item, err = c.Resource(ctx, item)
		}
		checked := checkResource(item, query)
		if err == nil && (checked == nil || checked.unsupported || checked.key == "" || item.Ref != row.Ref) {
			err = online.ErrUnsupported
		}
		if err != nil {
			return func() {
				review.err = err
				if errors.Is(err, online.ErrUnsupported) {
					row.unsupported = true
				}
			}
		}
		snap, matches, e := a.node.Downloads.ReviewMagnets(ctx)
		return func() {
			if e != nil {
				review.err = download.ErrStorage
				return
			}
			r.matches = matches
			if row.key == "" {
				row.Resource, row.key = checked.Resource, checked.key
				rows := r.list.rows
				r.list.rows = nil
				r.list.merge(rows, "", r.list.next)
				review.row = r.list.selected
			}
			if matches[review.row.key].ID != "" {
				return
			}
			review.targets = snap.Targets
			var available []download.Destination
			for _, d := range snap.Targets {
				if !d.Guarded && !(d.Peer == "" && a.node.Downloads.Engine.Mobile && a.node.Downloads.Engine.NativeBinary == nil) {
					available = append(available, d)
					if d.Peer == r.last.Peer && d.LibraryID == r.last.LibraryID {
						review.target = d
					}
				}
			}
			if len(available) == 1 && r.last.LibraryID == "" {
				review.target = available[0]
			}
			review.replace = a.downloadDraft.HasSource()
			if !review.replace {
				a.stageResource(false)
			}
		}
	})
}

// stageResource hands off the pending source only after any replacement has been approved.
func (a *App) stageResource(replace bool) {
	review := a.resources.review
	if a.downloadDraft == nil {
		a.downloadDraft = &mediagui.DownloadDraft{}
	}
	review.err = a.downloadDraft.Prefill(review.row.URI.Raw(), replace)
	review.staged = review.err == nil
	review.replace = false
}

// submitResource captures the approved target and enters normal, idempotent queue admission once.
func (a *App) submitResource() {
	r := a.resources
	v := r.review
	if v == nil || !v.staged || v.submitting || v.target.Guarded || v.target.LibraryID == "" || !a.siteClient().Enabled(webmedia.Mag18) || a.locked || !a.canReadPage() {
		return
	}
	v.submitting = true
	v.err = nil
	dest := v.target
	req := download.Request{RequestID: v.id, LibraryID: dest.LibraryID, URI: v.row.URI.Raw()}
	a.resourceJob(true, func(ctx context.Context) func() {
		item, e := a.node.Downloads.ConfirmMagnet(ctx, dest.Peer, req)
		return func() {
			v.submitting = false
			if e != nil && (!errors.Is(e, download.ErrConflict) || item.ID == "") {
				v.err = e
				if errors.Is(e, download.ErrForbidden) || errors.Is(e, download.ErrGuarded) {
					v.targets = nil
					v.target = download.Destination{}
				}
				return
			}
			r.highlight = item
			r.matches[v.row.key] = item
			if e == nil {
				r.last = dest
			}
			a.discardReview()
		}
	})
}

// resourceFailure maps public errors without exposing links, request IDs or transport details.
func resourceFailure(err error) string {
	switch {
	case errors.Is(err, download.ErrForbidden):
		return L.DlDenied()
	case errors.Is(err, download.ErrGuarded):
		return L.DlGuarded()
	case errors.Is(err, download.ErrEngine):
		return L.DlEngine()
	case errors.Is(err, download.ErrStorage):
		return L.DlStorage()
	case errors.Is(err, download.ErrConflict):
		return L.DlConflict()
	case errors.Is(err, download.ErrInvalid):
		return L.DlInvalid()
	case errors.Is(err, download.ErrOffline):
		return L.DlOffline()
	case errors.Is(err, online.ErrUnsupported):
		return L.MagUnsupported()
	default:
		return onlineError(err)
	}
}
