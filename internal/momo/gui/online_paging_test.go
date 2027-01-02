package gui

import (
	"fmt"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestOnlinePageWindow checks the reachable range of a long list in a split
// pane, a phone and a desktop, including an empty terminal page.
func TestOnlinePageWindow(t *testing.T) {
	for _, width := range []float32{224, 390, 1024} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := New(nil, "", t.TempDir())
			defer a.Stop()
			o := a.onlineModel()
			o.channel(webmedia.MissAV, "popular", false)
			r := o.top()
			for n := 1; n <= 8; n++ {
				r.accept(onlineResponse{next: fmt.Sprint(n + 1)}, false)
			}
			w := ui.NewTester(func() {
				ui.DynamicOn(a.rev.Get, func(uint64) {
					v := onlineView{App: a, o: o, p: a.pal(), width: width, mobile: width < 500}
					v.pageBar(r)
				})
			}, width, 60)
			defer w.Close()
			w.Frame()
			for _, label := range []string{L.ActionPrevPage(), L.WebPage() + " 8", L.WebPage() + " 9", L.ActionNextPage()} {
				if control, ok := w.AccessNamed(label); !ok || control.Bounds.X < 0 || control.Bounds.X+control.Bounds.W > width || control.Disabled {
					t.Fatalf("destination %q missing or clipped: %+v", label, control)
				}
			}
			if _, ok := w.AccessNamed(L.WebPage() + " 10"); ok {
				t.Fatal("pager advertised an unknown page")
			}
			r.accept(onlineResponse{}, false)
			a.changed()
			w.Frame()
			if next, ok := w.AccessNamed(L.ActionNextPage()); !ok || !next.Disabled {
				t.Fatal("empty terminal page allowed advancing")
			}
			mustClick(t, w, L.ActionPrevPage())
			w.Frame()
			if r.pages != 8 {
				t.Fatal("previous did not restore a cached page")
			}
		})
	}
}

// TestOnlinePageReturn checks that navigating a cached list restores the card,
// local match and scroll offset even when no more network reads are possible.
func TestOnlinePageReturn(t *testing.T) {
	for _, width := range []float32{320, 390, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, node := newTestApp(t, false)
			node.SetForeground(false)
			o := a.onlineModel()
			o.channel(webmedia.Jable, "search", false)
			r := o.top()
			r.query.Text, r.focus = "fixture", false
			r.draft.Set(r.query.Text)
			var films []webmedia.Film
			for i := range 32 {
				films = append(films, sampleOnlineFilm(webmedia.Jable, i+1))
			}
			genre := webmedia.Term{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.Jable, ItemID: "sample"}, Name: "Nature"}
			films[0].Terms = []webmedia.Term{genre}
			last := films[len(films)-1]
			r.accept(onlineResponse{films: films, local: map[online.Ref]bool{last.Ref: true}, next: "second"}, false)
			w := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(width < 500, false) })
				})
			}, width, 844)
			defer w.Close()
			frame := func() { w.Frame(); w.Frame() }
			frame()
			r.scroll.ScrollTo(0, r.scroll.MaxY())
			frame()
			mustClick(t, w, last.Title)
			frame()
			if !a.onlineBack() {
				t.Fatal("detail did not return to the search page")
			}
			frame()
			position := r.scroll.Y()
			second := sampleOnlineFilm(webmedia.Jable, 33)
			r.accept(onlineResponse{films: []webmedia.Film{last, second}, next: "third"}, false)
			a.changed()
			frame()
			if !w.HasText(second.Title) || w.HasText(last.Title) || r.scroll.Y() != 0 || r.local[last.Ref] || r.selected == last.Ref || len(r.options) != 0 {
				t.Fatal("second page retained the first page's cards or reading position")
			}
			shoot(t, w, fmt.Sprint("online-pager-", width))
			mustClick(t, w, L.ActionPrevPage())
			frame()
			if position <= 0 || r.scroll.Y() != position || r.selected != last.Ref || !r.local[last.Ref] || onlineTermIndex(r.options, genre) < 0 || !w.HasText(last.Title) || w.HasText(second.Title) {
				t.Fatalf("return lost the selected card or changed scroll from %v to %v", position, r.scroll.Y())
			}
			mustClick(t, w, L.WebPage()+" 2")
			frame()
			if !w.HasText(second.Title) || r.next != "third" || r.knownPages() != 3 {
				t.Fatal("numbered navigation lost the cached continuation")
			}
		})
	}
}

// TestOnlinePageRetry uses synthetic site responses to exercise an interrupted
// continuation, a jump from a cached page and a late result after switching back.
func TestOnlinePageRetry(t *testing.T) {
	a, _ := newTestApp(t, false)
	a.prefs.Language = "en"
	pages := onlinePages{
		"/en/new": `<article><a href="/en/test-101">First</a><a href="/en/genres/a">Harbor</a></article><a href="?page=2">Next</a>`,
	}
	useFixtures(a.siteClient(), pages)
	o := a.onlineModel()
	o.channel(webmedia.MissAV, "discover", false)
	r := o.top()
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(false, false) })
		})
	}, 1280, 800)
	defer w.Close()
	frame := func() { w.Frame(); w.Frame(); w.Frame() }
	click := func(label string) { t.Helper(); mustClick(t, w, label); frame() }
	frame()
	if !w.HasText("First") || !w.HasText("Harbor") || r.knownPages() != 2 {
		t.Fatalf("first page or discovery shortcut missing %v", w.Texts())
	}
	click(L.ActionNextPage())
	if r.err == nil || r.pages != 1 || !w.HasText("First") || r.knownPages() != 2 {
		t.Fatal("failed continuation moved off the current page")
	}
	pages["/en/new?page=2"] = `<article><a href="/en/test-102">Second</a></article><a href="?page=3">Next</a>`
	click(L.ActionRetry())
	if !w.HasText("Second") || w.HasText("First") || !w.HasText("Harbor") || r.knownPages() != 3 {
		t.Fatalf("retry lost the continuation or first-page shortcuts %v", w.Texts())
	}
	pages["/en/new?page=3"] = `<article><a href="/en/test-103">Third</a></article>`
	var deliver func()
	async := a.async
	a.async = func(fn func()) { deliver = fn }
	click(L.ActionNextPage())
	a.async = async
	if deliver == nil {
		t.Fatal("no third page dispatched")
	}
	click(L.ActionPrevPage())
	deliver()
	frame()
	if !w.HasText("First") || w.HasText("Third") || r.err != nil {
		t.Fatal("a late request replaced the selected cached page")
	}
	click(L.WebPage() + " 3")
	if !w.HasText("Third") || w.HasText("First") || r.next != "" || r.pages != 3 {
		t.Fatal("jump did not use the last visited page's cursor")
	}
}

// TestOnlinePageRefresh checks both a filtered date window and a new search
// result set. An unsuccessful refresh must leave all visited pages available.
func TestOnlinePageRefresh(t *testing.T) {
	for _, channel := range []string{"added", "search"} {
		t.Run(channel, func(t *testing.T) {
			r := newOnlineRoute(webmedia.Jable, channel)
			one, two := sampleOnlineFilm(webmedia.Jable, 1), sampleOnlineFilm(webmedia.Jable, 2)
			r.accept(onlineResponse{next: "second"}, false)
			r.accept(onlineResponse{films: []webmedia.Film{one}, next: "third"}, false)
			r.accept(onlineResponse{err: webmedia.ErrNetwork}, true)
			if r.err == nil || r.pages != 2 || r.knownPages() != 3 || r.films[0].Ref != one.Ref {
				t.Fatal("refresh failure replaced the current results")
			}
			r.accept(onlineResponse{films: []webmedia.Film{two}, next: "second"}, true)
			if channel == "added" {
				if r.pending == nil || r.pages != 2 || r.films[0].Ref != one.Ref {
					t.Fatal("new matches on the empty first page interrupted reading")
				}
				r.applyPending()
			}
			if r.err != nil || r.pages != 1 || r.knownPages() != 2 || len(r.films) != 1 || r.films[0].Ref != two.Ref {
				t.Fatal("successful refresh retained stale pages")
			}
		})
	}
}

// TestOnlineDirectoryPages keeps each directory page independent, including an
// empty page between two matches and a cursor pointing back to an earlier page.
func TestOnlineDirectoryPages(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	o := a.onlineModel()
	o.channel(webmedia.MissAV, "categories", false)
	r := o.top()
	v := onlineView{App: a, o: o}
	one := webmedia.Term{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: "one"}, Name: "Harbor"}
	two := webmedia.Term{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: "two"}, Name: "River"}
	r.accept(onlineResponse{terms: []webmedia.Term{one, one}, next: "second"}, false)
	r.accept(onlineResponse{terms: []webmedia.Term{one}, next: "third"}, false)
	if len(r.terms) != 0 || r.knownPages() != 3 {
		t.Fatal("duplicate terms repeated or hid the continuation")
	}
	r.accept(onlineResponse{terms: []webmedia.Term{one, two}, next: "second"}, false)
	if len(r.terms) != 1 || r.terms[0] != two || r.next != "" || r.knownPages() != 3 {
		t.Fatal("directory cycle exposed another page")
	}
	v.turnPage(r, 1)
	if len(r.terms) != 1 || r.terms[0] != one || r.next != "second" {
		t.Fatal("directory did not restore the first page")
	}
	r.query.Term.Kind = "actor"
	r.restart()
	one.Kind = "actor"
	r.accept(onlineResponse{terms: []webmedia.Term{one}, next: "second"}, false)
	if r.pages != 1 || r.knownPages() != 2 || len(r.terms) != 1 || r.terms[0] != one {
		t.Fatal("changing directory kind retained the old cursor or identity set")
	}
}
