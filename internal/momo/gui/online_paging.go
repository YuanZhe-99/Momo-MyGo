package gui

import (
	"strconv"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// onlinePage owns one site's response and the reading position within it.
// Only the active page is mounted. Its neighbors stay in the route's memory.
type onlinePage struct {
	cursor, next                  string
	films                         []webmedia.Film
	terms, options                []webmedia.Term
	local                         map[online.Ref]bool
	selected                      online.Ref
	selectedSection               string
	scroll, horizontal, directory *ui.ScrollState
}

// newOnlinePage gives each list, category strip and directory independent offsets.
func newOnlinePage() *onlinePage {
	return &onlinePage{scroll: ui.NewScrollState(), horizontal: ui.NewScrollState(), directory: ui.NewScrollState()}
}

// knownPages counts visited pages plus at most one advertised continuation.
func (r *onlineRoute) knownPages() int {
	n := len(r.visited)
	if n > 0 && r.visited[n-1].next != "" {
		n++
	}
	return n
}

// turnPage restores a visited page immediately. For a new page the current
// results stay mounted until a valid response arrives, including on retry.
func (v onlineView) turnPage(r *onlineRoute, page int) {
	if v.locked || v.online != v.o || page == r.pages || page < 1 || page > r.knownPages() {
		return
	}
	v.o.activate(r)
	if v.o.top() != r {
		return
	}
	if page > len(r.visited) {
		v.requestOnline(r, false)
		return
	}
	r.cancelRead()
	r.err, r.refresh, r.restore = nil, false, false
	r.onlinePage, r.pages = r.visited[page-1], page
}

// pageBar keeps navigation outside the scrolling grid. A small dot marks a
// cached neighbor. The last number is a known destination, never a site total.
func (v onlineView) pageBar(r *onlineRoute) {
	known := r.knownPages()
	if known <= 1 || r.query.Channel == "favorites" || r.query.Channel == "detail" || r.query.Channel == "related" {
		return
	}
	const (
		pageDot        = 4
		pageGap        = 3
		pageSide       = 34
		pageLabelWidth = 96
	)
	side, pad := float32(pageSide), float32(onlineGap)
	if v.mobile {
		side, pad = onlineTouchH, pageGap
	}
	if known >= 1000 {
		side = onlineTouchH
	}
	// Limit the window on narrow split panes so the two arrows always fit.
	count := min(known, max(1, min(4, int((v.width-pageGap)/(side+pageGap))-2)))
	first := min(r.pages, known-count+1)
	if count > 2 {
		first = max(1, min(r.pages-1, first))
	}
	anchor := first > 1 && v.width >= onlineWide
	labels := v.width >= float32(count)*(side+pageGap)+2*pageLabelWidth+onlineGap
	busy := r.request != nil && r.request.Err() == nil
	blocked := func(n int) bool { return n < 1 || n > known || busy && n > len(r.visited) }
	step := func(key, label string, n int, prev bool) {
		ui.ButtonBase().Key(key).Label(label).Disabled(blocked(n)).Style(
			s.Direction(s.Horizontal), s.MinWidth(side), s.Height(side), s.Align(s.Center), s.Justify(s.Center),
			s.Gap(pageGap), s.Padding(0, onlineSmallGap), s.Radius(radiusCtl), s.Hover(s.Background(v.p.hover)),
		).OnClick(v.act(func() { v.turnPage(r, n) })).Children(func() {
			if prev {
				ui.Icon(icArrowLeft).Style(s.Size(fontBody), s.TextColor(v.p.muted))
			}
			if labels {
				ui.Text(label).Style(s.TextColor(v.p.muted), s.FontSize(fontBody), s.SingleLine(true))
			}
			if !prev {
				ui.Icon(icArrowRight).Style(s.Size(fontBody), s.TextColor(v.p.muted))
			}
		})
	}
	number := func(n int) {
		text := strconv.Itoa(n)
		active := n == r.pages
		bg, fg, hover := s.Transparent, v.p.muted, v.p.hover
		if active {
			bg, fg, hover = v.p.accent, v.p.onAccent, v.p.accent
		}
		ui.ButtonBase().Key("web-page-"+text).Label(L.WebPage()+" "+text).AccessSelected(active).Disabled(blocked(n)).Style(
			s.Size(side), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusCtl), s.Background(bg), s.Hover(s.Background(hover)),
		).OnClick(v.act(func() { v.turnPage(r, n) })).Children(func() {
			ui.Text(text).Style(s.FontSize(fontBody), s.TextColor(fg), s.SingleLine(true))
			if !active && n <= len(r.visited) {
				ui.Box().Style(s.Position(s.Absolute), s.Size(pageDot), s.Bottom(pageGap), s.Left((side-pageDot)/2), s.Radius(pageDot), s.Background(v.p.accent))
			}
		})
	}
	ui.Column().Key("web-pages").Style(s.Width(s.Fill), s.NoShrink(true), s.Background(v.p.pane)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(v.p.border))
		ui.Row().Style(s.Width(s.Fill), s.Padding(pad, 0), s.Gap(pageGap), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			step("web-prev", L.ActionPrevPage(), r.pages-1, true)
			if anchor {
				number(1)
				if first > 2 {
					v.note("…")
				}
			}
			for n := first; n < first+count; n++ {
				number(n)
			}
			step("web-next", L.ActionNextPage(), r.pages+1, false)
		})
	})
}
