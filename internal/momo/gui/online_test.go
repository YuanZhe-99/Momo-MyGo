package gui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-UI/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sampleOnlineFilm makes a synthetic source record without a usable network address.
func sampleOnlineFilm(source string, n int) webmedia.Film {
	return webmedia.Film{Item: online.Item{Ref: online.Ref{AdapterID: source, ItemID: fmt.Sprintf("sample-%d", n)}, Title: fmt.Sprintf("Fixture %d", n), Duration: 88 * time.Minute, Released: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}}
}

// TestOnlinePaging covers cursor loops, a failed append, and the new-arrivals prompt.
func TestOnlinePaging(t *testing.T) {
	r := newOnlineRoute(webmedia.MissAV, "released")
	one, two := sampleOnlineFilm(webmedia.MissAV, 1), sampleOnlineFilm(webmedia.MissAV, 2)
	r.accept(onlineResponse{films: []webmedia.Film{one, one}, next: "page2"}, false)
	r.accept(onlineResponse{err: webmedia.ErrNetwork}, false)
	if r.next != "page2" || len(r.films) != 1 || r.err == nil {
		t.Fatal("failed append dropped existing results")
	}
	r.accept(onlineResponse{films: []webmedia.Film{one, two}, next: "page2"}, false)
	if len(r.films) != 2 || r.next != "" {
		t.Fatal("duplicate page or cursor")
	}
	r.accept(onlineResponse{films: []webmedia.Film{two, one}}, true)
	if r.pending == nil || r.films[0].Ref != one.Ref {
		t.Fatal("refresh interrupted reading")
	}
	r.applyPending()
	if r.films[0].Ref != two.Ref || len(r.films) != 2 {
		t.Fatal("new results were not applied")
	}
}

// TestOnlineRevocation queues a real read, revokes before dispatch, and rejects the late result.
func TestOnlineRevocation(t *testing.T) {
	a, _ := newTestApp(t, false)
	var pending []func()
	a.async = func(fn func()) { pending = append(pending, fn) }
	o := a.onlineModel()
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(false, false) }) })
	}, 1024, 768)
	defer w.Close()
	w.Frame()
	w.Frame()
	if len(pending) != 0 {
		t.Fatal("request before permission")
	}
	if err := w.Click(L.WebAllow()); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	if len(pending) != 1 {
		t.Fatalf("expected one guarded request, got %d", len(pending))
	}
	old := o.top()
	ctx := old.request
	a.setSiteEnabled(webmedia.MissAV, false)
	w.Frame()
	if ctx == nil || ctx.Err() == nil {
		t.Fatal("revocation did not stop the current read")
	}
	pending[0]()
	w.Frame()
	w.Frame()
	if old.err != nil || old.pages != 0 || o.top() == old || !w.HasText(L.WebAllow()) {
		t.Fatal("revoked result changed the new page")
	}
}

// TestOnlineCoverLimits bounds thumbnail memory and handles non-image response bodies.
func TestOnlineCoverLimits(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1024, 48))); err != nil {
		t.Fatal(err)
	}
	if onlineBitmap(b.Bytes()) == nil || onlineBitmap([]byte("not an image")) != nil {
		t.Fatal("unexpected thumbnail decode")
	}
}

// TestOnlineFavoriteFile checks profile isolation, redaction and safe failure on corrupt data.
func TestOnlineFavoriteFile(t *testing.T) {
	dir := t.TempDir()
	one, two := sampleOnlineFilm(webmedia.MissAV, 1), sampleOnlineFilm(webmedia.Jable, 1)
	one.PageURL, one.Cover = online.NewLink("secret-address"), online.NewLink("secret-image")
	one.Summary = "secret-summary"
	rows := []onlineFavorite{favoriteRecord(one), favoriteRecord(two)}
	if err := saveOnlineFavorites(dir, rows); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, onlineFavoriteFile)
	b, err := os.ReadFile(path)
	if err != nil || bytes.Contains(b, []byte("secret")) {
		t.Fatal("ephemeral data written")
	}
	read, err := readOnlineFavorites(dir)
	if err != nil || len(read) != 2 || read[0].Ref == read[1].Ref {
		t.Fatal("source identity lost")
	}
	if other, err := readOnlineFavorites(t.TempDir()); err != nil || len(other) > 0 {
		t.Fatal("favorites crossed profiles")
	}
	if err := os.WriteFile(path, []byte("malformed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOnlineFavorites(dir); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatal("broken file treated as empty")
	}
}

// TestOnlineScopeCancelsHistory verifies the mobile shell invalidates local work
// even when a delayed playback result arrives after switching straight back.
func TestOnlineScopeCancelsHistory(t *testing.T) {
	a, _ := newTestApp(t, true)
	ms := a.ensureMobile()
	ms.tab, ms.favSubTab = mobTabFavorites, mobFavSubHistory
	a.refreshNow(loadHistory)
	if len(a.history) == 0 {
		t.Fatal("missing synthetic viewing event")
	}
	w := ui.NewTester(a.MobileView, 900, 720)
	defer w.Close()
	w.Frame()
	mustClick(t, w, a.mobWorkTitle(a.history[0].MediaID))
	w.Frame()
	if !ms.detailOpen {
		t.Fatal("history did not open the split preview")
	}
	var held []func()
	async := a.async
	a.async = func(fn func()) { held = append(held, fn) }
	a.playMobileHistory(a.history[0])
	a.async = async
	w.Frame()
	if len(held) != 1 {
		t.Fatalf("expected one delayed playback request, got %d", len(held))
	}
	scope, ok := w.AccessByRole(ui.RoleButton, L.WebTitle())
	if !ok {
		t.Fatal("online favorites switch missing")
	}
	w.ClickAt(scope.Bounds.Center())
	w.Frame()
	if ms.detailOpen || !a.onlineFavoriteSelected() {
		t.Fatal("local preview remained open")
	}
	mustClick(t, w, L.WebLibrary())
	w.Frame()
	held[0]()
	w.Frame()
	if ms.playing || ms.detailOpen || ms.historyPending != "" || ms.historyError != "" {
		t.Fatal("obsolete playback reached the restored local list")
	}
}

// TestOnlineFavoriteRemoval exercises the offline, source-specific list and adjacent return anchor.
func TestOnlineFavoriteRemoval(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		t.Run(fmt.Sprint(mobile), func(t *testing.T) {
			dir := t.TempDir()
			a := New(nil, "", dir)
			defer a.Stop()
			a.async = func(fn func()) { fn() }
			first, other, last := sampleOnlineFilm(webmedia.MissAV, 1), sampleOnlineFilm(webmedia.Jable, 2), sampleOnlineFilm(webmedia.MissAV, 3)
			if err := saveOnlineFavorites(dir, []onlineFavorite{favoriteRecord(first), favoriteRecord(other), favoriteRecord(last)}); err != nil {
				t.Fatal(err)
			}
			width := float32(1024)
			if mobile {
				width = 390
			}
			w := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlineFavorites(mobile, false) }) })
			}, width, 844)
			defer w.Close()
			w.Frame()
			click := func(label string) {
				t.Helper()
				if err := w.Click(label); err != nil {
					t.Fatal(err)
				}
				w.Frame()
				w.Frame()
			}
			click(L.WebTitle())
			click(webmedia.Name(webmedia.MissAV))
			if w.HasText(other.Title) || !w.HasText(first.Title) {
				t.Fatal("source filter leaked rows")
			}
			click(first.Title)
			click(L.ActionUnfavorite())
			click(L.ActionBack())
			if w.HasText(first.Title) || !w.HasText(last.Title) || a.online.favorites.selected != last.Ref {
				t.Fatal("removed row did not select the next film")
			}
			shoot(t, w, fmt.Sprint("online-favorites-", width))
			if a.siteClient().Enabled(webmedia.MissAV) {
				t.Fatal("viewing favorites granted access")
			}
			a.prefs.PrivacyBlur = true
			a.changed()
			w.Frame()
			if w.HasText(last.Title) {
				t.Fatal("hidden title visible")
			}
			rows, err := readOnlineFavorites(dir)
			if err != nil || len(rows) != 2 || rows[0].Ref != other.Ref {
				t.Fatal("unexpected saved list")
			}
		})
	}
}

// TestOnlinePaneWidth checks when the category directory fits beside the grid.
func TestOnlinePaneWidth(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.prefs.NavLayout = navSidebar
	a.prefs.SidebarRail = false
	a.siteClient().SetEnabled(webmedia.MissAV, true)
	a.onlineModel().channel(webmedia.MissAV, "categories", false)
	width := sidebarW + paneMargin + onlineWide
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.onlinePage(false, false) })
	}, width-1, 768)
	defer w.Close()
	w.Frame()
	if w.HasText(L.WebDirectory()) {
		t.Fatal("directory opened without enough pane width")
	}
	w.Resize(width, 768)
	w.Frame()
	if !w.HasText(L.WebDirectory()) {
		t.Fatal("roomy pane missing category directory")
	}
}

// TestOnlineNestedViews walks discovery, term and search paths without a network.
func TestOnlineNestedViews(t *testing.T) {
	for _, size := range []struct {
		w, h          float32
		mobile, split bool
	}{{1440, 900, false, false}, {1024, 768, false, false}, {390, 844, true, false}, {900, 720, true, true}} {
		t.Run(fmt.Sprint(size.w), func(t *testing.T) {
			a, node := newTestApp(t, false)
			a.prefs.SkippedSetup = true
			a.page = pageOnline
			view := a.view
			if size.mobile {
				a.ensureMobile().tab = mobTabOnline
				view = a.MobileView
			}
			node.SetForeground(false)
			o := a.onlineModel()
			a.siteClient().SetEnabled(webmedia.MissAV, true)
			a.siteClient().SetEnabled(webmedia.Jable, true)
			film := sampleOnlineFilm(webmedia.MissAV, 1)
			genre := webmedia.Term{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: "genre-one"}, Name: "Fixture genre"}
			series := webmedia.Term{Kind: "series", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: "series-one"}, Name: "Fixture series"}
			film.Terms = []webmedia.Term{genre, series}
			o.channel(webmedia.MissAV, "discover", false)
			o.top().accept(onlineResponse{films: []webmedia.Film{film}, terms: []webmedia.Term{genre}}, false)
			for _, rail := range o.top().sections {
				rail.accept(onlineResponse{films: []webmedia.Film{sampleOnlineFilm(webmedia.MissAV, 8), sampleOnlineFilm(webmedia.MissAV, 9)}}, false)
			}
			w := ui.NewTester(view, size.w, size.h)
			defer w.Close()
			w.Frame()
			shoot(t, w, fmt.Sprint("online-discovery-", size.w))
			if size.mobile {
				w.SetDark(true)
				w.Frame()
				uitest.AssertReactive(t, w)
				w.SetDark(false)
				w.Frame()
			}
			click := func(label string) {
				t.Helper()
				if err := w.Click(label); err != nil {
					t.Fatal(err)
				}
				w.Frame()
			}
			// Hold the resolver at its dispatch boundary. No media leaves this test.
			playAndReturn := func() {
				t.Helper()
				parent := o.top()
				async := a.async
				queued := false
				a.async = func(func()) { queued = true }
				click(L.ActionPlay())
				a.async = async
				if !queued || !a.webPlayerActive() || !a.back() {
					t.Fatal("selected film did not start a cancellable player route")
				}
				w.Frame()
				if o.top() != parent || a.webPlayerActive() || !w.HasText(parent.film.Title) {
					t.Fatal("player returned to a different route")
				}
			}
			click(L.WebSeeAll())
			click(L.WebWeek())
			newest := o.top()
			if newest.query.Range != "7d" || newest.query.Text != "" {
				t.Fatal("new channel sent a search")
			}
			newest.accept(onlineResponse{films: []webmedia.Film{film}, next: "2"}, false)
			var rows []webmedia.Film
			for i := 2; i <= 30; i++ {
				rows = append(rows, sampleOnlineFilm(webmedia.MissAV, i))
			}
			newest.accept(onlineResponse{films: rows}, false)
			a.changed()
			w.Frame()
			newest.scroll.ScrollTo(0, newest.scroll.MaxY())
			w.Frame()
			before := newest.scroll.Y()
			last := rows[len(rows)-1]
			click(last.Title)
			playAndReturn()
			if !a.back() || o.top() != newest || len(newest.films) != 30 || newest.selected != last.Ref {
				t.Fatal("newest page or anchor lost")
			}
			w.Frame()
			w.Frame()
			if before <= 0 || newest.scroll.Y() != before {
				t.Fatalf("list scroll changed from %v to %v", before, newest.scroll.Y())
			}
			o.channel(webmedia.MissAV, "categories", false)
			o.top().accept(onlineResponse{terms: []webmedia.Term{genre}}, false)
			a.changed()
			w.Frame()
			click(genre.Name)
			term := o.top()
			term.options = []webmedia.Term{{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: "synthetic"}, Name: "Synthetic"}}
			click(L.LibFilters() + " · " + L.LibOrder())
			click(L.WebMedium())
			click("Synthetic")
			shoot(t, w, fmt.Sprint("online-filters-", size.w))
			click(L.PairDone())
			term.accept(onlineResponse{films: []webmedia.Film{film}}, false)
			a.changed()
			w.Frame()
			click(film.Title)
			parent := o.top()
			related := sampleOnlineFilm(webmedia.MissAV, 44)
			film.Related = []webmedia.Film{related}
			parent.accept(onlineResponse{films: []webmedia.Film{film}}, false)
			a.changed()
			w.Frame()
			shoot(t, w, fmt.Sprint("online-detail-", size.w))
			parent.scroll.ScrollTo(0, parent.scroll.MaxY())
			w.Frame()
			position := parent.scroll.Y()
			click(related.Title)
			if o.top().film.Ref != related.Ref || !a.back() || o.top() != parent {
				t.Fatal("opening a related film replaced the original detail")
			}
			w.Frame()
			if parent.scroll.Y() != position || parent.selected != related.Ref {
				t.Fatal("related film lost its selection or parent scroll position")
			}
			click(series.Name)
			other := sampleOnlineFilm(webmedia.MissAV, 2)
			o.top().accept(onlineResponse{films: []webmedia.Film{other}}, false)
			a.changed()
			w.Frame()
			click(other.Title)
			for range 3 {
				if !a.onlineBack() {
					t.Fatal("term path truncated")
				}
				w.Frame()
			}
			if o.top() != term || len(term.query.Filters) != 1 || term.query.MaxDuration == 0 || term.query.Text != "" {
				t.Fatal("filters lost")
			}
			click(webmedia.Name(webmedia.MissAV))
			click(webmedia.Name(webmedia.Jable))
			source := o.top()
			if !a.openOnlineSearch() {
				t.Fatal("search not opened")
			}
			w.Frame()
			search := o.top()
			w.Type("Synthetic query")
			click(L.WebSearch())
			jf := sampleOnlineFilm(webmedia.Jable, 3)
			search.accept(onlineResponse{films: []webmedia.Film{jf}}, false)
			a.changed()
			w.Frame()
			click(jf.Title)
			playAndReturn()
			if !a.onlineBack() || o.top() != search || search.query.Text != "Synthetic query" || !a.onlineBack() || o.top() != source {
				t.Fatal("search did not restore source")
			}
			w.Frame()
			click(webmedia.Name(webmedia.Jable))
			click(webmedia.Name(webmedia.MissAV))
			if o.top() != term || len(o.top().query.Filters) != 1 || len(o.top().films) != 1 {
				t.Fatal("site switch dropped the previous category results")
			}
			a.leaveOnline(true)
			if a.onlineCanBack() || a.siteClient().Enabled(webmedia.Jable) {
				t.Fatal("lock retained private state")
			}
		})
	}
}
