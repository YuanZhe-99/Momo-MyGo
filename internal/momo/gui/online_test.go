package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-UI/uitest"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sampleOnlineFilm makes a synthetic source record without a usable network address.
func sampleOnlineFilm(source string, n int) webmedia.Film {
	return webmedia.Film{Item: online.Item{Ref: online.Ref{AdapterID: source, ItemID: fmt.Sprintf("sample-%d", n)}, Title: fmt.Sprintf("Fixture %d", n), Duration: 88 * time.Minute, Released: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}}
}

// TestOnlinePaging covers cursor loops, a failed continuation and the new-arrivals prompt.
func TestOnlinePaging(t *testing.T) {
	r := newOnlineRoute(webmedia.MissAV, "released")
	one, two := sampleOnlineFilm(webmedia.MissAV, 1), sampleOnlineFilm(webmedia.MissAV, 2)
	r.accept(onlineResponse{films: []webmedia.Film{one, one}, next: "page2"}, false)
	r.accept(onlineResponse{err: webmedia.ErrNetwork}, false)
	if r.next != "page2" || len(r.films) != 1 || r.err == nil {
		t.Fatal("failed continuation dropped existing results")
	}
	r.accept(onlineResponse{films: []webmedia.Film{one, two}, next: "page2"}, false)
	if len(r.films) != 1 || r.films[0].Ref != two.Ref || r.next != "" || r.knownPages() != 2 {
		t.Fatal("duplicate page or cursor")
	}
	r.accept(onlineResponse{films: []webmedia.Film{one, two}}, true)
	if r.pending != nil || r.pages != 2 || r.films[0].Ref != two.Ref {
		t.Fatal("refresh compared the first result to the wrong page")
	}
	r.accept(onlineResponse{films: []webmedia.Film{two, one}}, true)
	if r.pending == nil || r.pages != 2 || r.films[0].Ref != two.Ref {
		t.Fatal("refresh interrupted reading")
	}
	r.applyPending()
	if r.films[0].Ref != two.Ref || len(r.films) != 2 || r.pages != 1 || r.knownPages() != 1 {
		t.Fatal("new results were not applied")
	}
}

// onlinePages serves synthetic film pages only at their specified locale paths.
type onlinePages map[string]string

// RoundTrip preserves the requested URL for the site policy and never opens a connection.
func (pages onlinePages) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := pages[r.URL.RequestURI()]
	if !ok {
		return nil, errors.New("unexpected fixture route")
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/html"}}, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// useFixtures confines direct transport to local UI fixtures with no DNS or sockets.
func useFixtures(c *webmedia.Client, pages onlinePages) {
	c.Transport = pages
	c.RenderPage = nil
	c.BrowserOnly = false
}

// TestOnlineBeforeWindow makes sure a client created before the first window
// fails closed and can use the renderer once the window becomes available.
func TestOnlineBeforeWindow(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	c := a.siteClient()
	transport := &blockedCatalog{}
	c.Transport = transport
	ctx := t.Context()
	cover := online.NewLink("https://cdn.jable.tv/fixture.png")
	if _, err := c.Cover(ctx, webmedia.Jable, cover); !errors.Is(err, web.ErrNoRenderer) || transport.calls != 0 {
		t.Fatal("cover fell back to direct HTTP before Show", err)
	}
	if c.RenderPage == nil {
		t.Fatal("early client cannot acquire the window renderer")
	}
	a.bindPageRenderer(func(ctx context.Context, raw string, cookies []*http.Cookie) (string, string, int, error) {
		if web.BrowserImageLimit(ctx) == 0 || len(cookies) != 0 {
			t.Fatal("unexpected artwork context")
		}
		return "", raw, 0, web.ErrVerification
	})
	if _, err := c.Cover(ctx, webmedia.Jable, cover); !errors.Is(err, web.ErrVerification) {
		t.Fatal("existing client ignored new renderer", err)
	}
	// An absent native engine must reject document requests before DNS or HTTP.
	c.RenderPage = nil
	_, browseErr := c.Browse(ctx, webmedia.Query{Source: webmedia.MissAV, Channel: "added", Locale: "en"})
	_, searchErr := c.Magnets(ctx, webmedia.Query{Source: webmedia.Mag18, Text: "TEST-001"})
	if !errors.Is(browseErr, web.ErrNoRenderer) || !errors.Is(searchErr, web.ErrNoRenderer) || transport.calls != 0 {
		t.Fatal("missing renderer allowed direct website traffic", browseErr, searchErr, transport.calls)
	}
}

// TestWebsiteLanguageControls changes a site from the visible toolbar, retries a strict failure and reopens the profile.
func TestWebsiteLanguageControls(t *testing.T) {
	for _, width := range []float32{1200, 390} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			a.prefs.SkippedSetup = true
			a.prefs.Language = "en"
			a.page = pageOnline
			view := a.view
			if width == 390 {
				a.ensureMobile().tab = mobTabOnline
				view = a.MobileView
			}
			c := a.siteClient()
			useFixtures(c, onlinePages{
				"/en/new":          `<article><a href="/en/test-521">Harbor</a></article><a href="?page=2">Next</a>`,
				"/ja/new":          `<html lang="en"><article><a href="/ja/test-521">港</a></article>`,
				"/latest-updates/": `<html lang="en"><article><a href="/videos/test-522/">Garden</a></article>`,
			})
			o := a.onlineModel()
			o.channel(webmedia.MissAV, "added", false)
			w := ui.NewTester(view, width, 844)
			defer w.Close()
			frame := func() { w.Frame(); w.Frame(); w.Frame() }
			click := func(label string) { t.Helper(); mustClick(t, w, label); frame() }
			frame()
			if !w.HasText("Harbor") {
				t.Fatalf("missing initial results %v", w.Texts())
			}
			click(L.WebLanguage())
			click(i18n.Autonym("ja"))
			shoot(t, w, fmt.Sprint("site-language-", width))
			click(L.PairDone())
			if !w.HasText("港") || w.HasText("Harbor") || o.top().knownPages() != 1 {
				t.Fatalf("language change failed %v", w.Texts())
			}
			for _, source := range filmSources {
				if source == webmedia.Jable {
					o.channel(source, "added", false)
					a.changed()
					frame()
					if !w.HasText("Garden") {
						t.Fatal("lost default fallback")
					}
				}
				click(L.WebLanguage())
				click(siteLabel(source) + " · " + L.WebLanguageStrict())
				click(L.PairDone())
				if !w.HasText(L.WebLanguageMismatch()) {
					t.Fatalf("did not recheck %s: %v", source, w.Texts())
				}
				if source == webmedia.MissAV {
					click(L.WebLanguage())
					click(siteLabel(source) + " · " + L.WebLanguageStrict())
					click(L.PairDone())
					if !w.HasText("港") {
						t.Fatal("relaxing language did not retry the failed listing")
					}
				}
			}
			a.setSiteEnabled(webmedia.MissAV, false)
			p := loadPrefs(a.dir)
			if p.Language != "en" || p.Sites[webmedia.MissAV].Language != "ja" || p.Sites[webmedia.MissAV].StrictLanguage || !p.Sites[webmedia.Jable].StrictLanguage {
				t.Fatal("site preferences crossed scopes or were lost")
			}
		})
	}
}

// TestOnlineLanguageSwitch checks the system language, a saved override, and player handoff.
func TestOnlineLanguageSwitch(t *testing.T) {
	a, _ := newTestApp(t, false)
	c := a.siteClient()
	useFixtures(c, onlinePages{
		"/cn/new": `<article><a href="/cn/test-123" alt="test-123">test-123 雨后的山谷与河畔小镇</a></article>
		<article><a href="/cn/fixturehouse-123456_101">fixturehouse-123456_101 日落时分的海边小路</a></article><a href="?page=2">Next</a>`,
		"/new":         `<article><a href="/test-123" alt="test-123">test-123 雨後的山谷與河畔小鎮</a></article>`,
		"/ja/new":      `<article><a href="/ja/test-123" alt="test-123">test-123 雨上がりの谷</a></article>`,
		"/ja/test-123": `<h1>TEST-123 雨上がりの谷</h1>`,
	})
	a.onlineModel().channel(webmedia.MissAV, "added", false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(false, false) }) })
	}, 1024, 720)
	defer tt.Close()
	defer tt.SetLocale("")
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tt.SetLocale("zh-CN")
	frame()
	if !tt.HasExactText("TEST-123 雨后的山谷与河畔小镇") || !tt.HasExactText("FIXTUREHOUSE-123456_101 日落时分的海边小路") {
		t.Fatal("initial cards should show the supplied title and exactly one uppercase code")
	}
	shoot(t, tt, "online-localized-cards")
	tt.SetLocale("zh-TW")
	a.OnLocaleChanged()
	frame()
	if !tt.HasText("TEST-123 雨後的山谷與河畔小鎮") || tt.HasText("雨后的山谷") {
		t.Fatal("cached listing survived a system language change")
	}
	a.prefs.Language = "ja"
	a.changed()
	frame()
	if err := tt.Click("TEST-123 雨上がりの谷"); err != nil {
		t.Fatal(err)
	}
	frame()
	var opened string
	a.getManageState().openExternalFn = func(raw string) error { opened = raw; return nil }
	if err := tt.Click(L.ActionPlay()); err != nil {
		t.Fatal(err)
	}
	frame()
	if opened != webmedia.Website(webmedia.MissAV)+"ja/test-123" {
		t.Fatal("website player lost the selected language")
	}
}

// TestOnlineLocalizedCategory keeps the selected category and filter when their display names change.
func TestOnlineLocalizedCategory(t *testing.T) {
	a, _ := newTestApp(t, false)
	a.prefs.Language = "zh-Hans"
	c := a.siteClient()
	useFixtures(c, onlinePages{
		"/cn/genres":          `<main><a href="/cn/genres/a">旧分类</a></main>`,
		"/cn/genres/a":        `<article><a href="/cn/test-101">First</a><a href="/cn/genres/b">旧筛选</a></article>`,
		"/ja/genres":          `<main><a href="/ja/genres/a">分類甲</a><a href="/ja/genres/c">分類丙</a></main>`,
		"/ja/genres/a":        `<article><a href="/ja/test-102">Second</a><a href="/ja/genres/b">条件乙</a></article><article><a href="/ja/test-103">Excluded</a></article><a href="?page=2">Next</a>`,
		"/ja/genres/a?page=2": `<article><a href="/ja/test-104">Third</a><a href="/ja/genres/b">条件乙</a></article>`,
	})
	a.onlineModel().channel(webmedia.MissAV, "categories", false)
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(false, false) }) })
	}, 1440, 900)
	defer w.Close()
	frame := func() { w.Frame(); w.Frame(); w.Frame() }
	click := func(label string) { t.Helper(); mustClick(t, w, label); frame() }
	frame()
	click("旧分类")
	click(L.LibFilters())
	click("旧筛选")
	click(L.PairDone())
	a.prefs.Language = "ja"
	a.changed()
	frame()
	if w.HasText("旧分类") || !w.HasText("分類甲") || !w.HasText("分類丙") || !w.HasText("Second") || w.HasText("Excluded") {
		t.Errorf("wrong category or selection after changing language: %v", w.Texts())
	}
	click(L.ActionNextPage())
	if !w.HasText("Third") || w.HasText("Second") {
		t.Fatal("category continuation lost")
	}
	click(L.LibFilters())
	click("条件乙")
	click(L.PairDone())
	if !w.HasText("Excluded") {
		t.Fatal("the translated filter did not clear its previous selection")
	}
}

// TestOnlineChartSelection follows the selected chart and invalidates the previous page on a language change.
func TestOnlineChartSelection(t *testing.T) {
	for _, width := range []float32{390, 1100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			a.prefs.Language = "zh-Hans"
			c := a.siteClient()
			useFixtures(c, onlinePages{
				"/cn/today-hot":         `<article><a href="/cn/test-101">Daily</a></article><a href="?page=2">Next</a>`,
				"/cn/weekly-hot":        `<article data-rank="27"><a href="/cn/test-102">Weekly</a></article><a href="?page=2">Next</a>`,
				"/cn/weekly-hot?page=2": `<article><a href="/cn/test-102">Repeated</a></article><article><a href="/cn/test-103">Third</a></article>`,
				"/ja/weekly-hot":        `<article><a href="/ja/test-104">Japanese</a></article>`,
			})
			o := a.onlineModel()
			o.channel(webmedia.MissAV, "popular", false)
			tt := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlinePage(width < 500, false) }) })
			}, width, 844)
			defer tt.Close()
			frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
			frame()
			mustClick(t, tt, L.WebWeeklyRank())
			frame()
			if !tt.HasExactText("27") || tt.HasText("TEST-101") || !tt.HasText("TEST-102") {
				t.Fatal("selected chart or original rank missing", tt.Texts())
			}
			mustClick(t, tt, L.ActionNextPage())
			frame()
			if tt.HasText("Repeated") || tt.HasText("TEST-102") || !tt.HasText("Third") {
				t.Fatal("bad second chart page")
			}
			shoot(t, tt, fmt.Sprint("online-chart-", width))
			a.prefs.Language = "ja"
			a.changed()
			frame()
			if !tt.HasText("TEST-104") || tt.HasText("TEST-102") || tt.HasText("TEST-103") {
				t.Fatal("stale chart survived language switch", tt.Texts())
			}
		})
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

// saveOnlineFavorites builds the prior local-only format for migration tests.
func saveOnlineFavorites(dir string, rows []onlineFavorite) error {
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, onlineFavoriteFile), data, 0600)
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
			a, n := newTestApp(t, false)
			dir := n.DataDir()
			a.setSiteEnabled(webmedia.MissAV, false)
			first, other, last := sampleOnlineFilm(webmedia.MissAV, 1), sampleOnlineFilm(webmedia.Jable, 2), sampleOnlineFilm(webmedia.MissAV, 3)
			if err := saveOnlineFavorites(dir, []onlineFavorite{favoriteRecord(first), favoriteRecord(other), favoriteRecord(last)}); err != nil {
				t.Fatal(err)
			}
			if err := ImportOnlineFavorites(t.Context(), n); err != nil {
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
			click(siteLabel(webmedia.MissAV))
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
			if err := ImportOnlineFavorites(t.Context(), n); err != nil {
				t.Fatal(err)
			}
			rows, err := n.Store().ListOnlineFavorites(t.Context())
			if err != nil || len(rows) != 2 || rows[0].Ref != other.Ref {
				t.Fatal("another import changed the order or revived a deleted favorite")
			}
		})
	}
}

// TestOnlineFavoriteDelivery verifies live updates, offline changes and acknowledgement
// visibility with no website requests, polling or reliance on a last-sync timestamp.
func TestOnlineFavoriteDelivery(t *testing.T) {
	a, n := newTestApp(t, false)
	ctx := t.Context()
	peer := seedPairedPeerForUI(t, n, "Sample phone", "127.0.0.1:19911", "android", storage.DeviceKindMobile)
	peer.CanSyncUserdata, peer.Online = true, false
	if err := n.Store().UpsertPairedPeer(ctx, peer); err != nil {
		t.Fatal(err)
	}
	a.page = pageFavorites
	a.peerOverview.Paired = []storage.PairedPeer{peer}
	a.onlineModel().selectedFavorites = true
	a.setSiteEnabled(webmedia.Jable, false)
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DynamicOn(a.rev.Get, func(uint64) { a.onlineFavorites(true, false) }) })
	}, 390, 844)
	defer w.Close()
	frame := func() {
		for range 4 {
			w.Frame()
		}
	}
	frame()
	f := sampleOnlineFilm(webmedia.Jable, 8)
	if err := n.SetOnlineFavorite(ctx, favoriteRecord(f), true); err != nil {
		t.Fatal(err)
	}
	frame()
	if !w.HasText(f.Title) || !w.HasText(L.WebSavedPending()) {
		t.Fatalf("unacknowledged selection missing: %v", w.Texts())
	}
	mustClick(t, w, L.WebSavedPending())
	frame()
	if !w.HasText(peer.DisplayName) {
		t.Fatal("delivery detail missing")
	}
	shoot(t, w, "online-favorites-pending")
	log, err := n.Store().UserdataOpsSince(ctx, 0, 10)
	if err != nil || len(log) != 1 || log[0].EntityKind != "online_favorite" {
		t.Fatal("unexpected operations", err)
	}
	if err := n.Store().SetUserdataPushCursor(ctx, peer.NodeID, log[0].Seq); err != nil {
		t.Fatal(err)
	}
	mustClick(t, w, L.PairDone())
	frame()
	a.Refresh()
	frame()
	if !w.HasText(L.StatusSynced()) || w.HasText(L.WebSavedPending()) {
		t.Fatal("acknowledged change still pending", w.Texts())
	}
	if err := n.SetOnlineFavorite(ctx, favoriteRecord(f), false); err != nil {
		t.Fatal(err)
	}
	frame()
	if w.HasText(f.Title) || !w.HasText(L.WebSavedPending()) || a.siteClient().Enabled(webmedia.Jable) {
		t.Fatal("stale favorites or deletion lost", w.Texts())
	}
}

// TestOnlinePaneWidth checks one directory grid across window resizing. Short,
// long and trailing entries retain the same bounds and independent hit targets.
func TestOnlinePaneWidth(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.prefs.NavLayout = navSidebar
	a.prefs.SidebarRail = false
	a.siteClient().SetEnabled(webmedia.MissAV, true)
	a.onlineModel().channel(webmedia.MissAV, "categories", false)
	r := a.online.top()
	var terms []webmedia.Term
	for i := range 17 {
		terms = append(terms, webmedia.Term{Kind: "genre", Ref: online.Ref{AdapterID: webmedia.MissAV, ItemID: fmt.Sprint("test-", i)}, Name: fmt.Sprint(i, strings.Repeat("abc", i%5))})
	}
	r.accept(onlineResponse{terms: terms}, false)
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.onlinePage(false, false) })
	}, 1024, 768)
	defer w.Close()
	for _, width := range []float32{1024, 1440, 920} {
		w.Resize(width, 820)
		w.Frame()
		w.Frame()
		first, ok := w.AccessByRole(ui.RoleButton, terms[0].Name)
		if !ok || first.Bounds.W <= 0 {
			t.Fatal("missing directory entry")
		}
		for _, term := range terms {
			b, found := w.AccessByRole(ui.RoleButton, term.Name)
			if !found || b.Bounds.W < first.Bounds.W-1 || b.Bounds.W > first.Bounds.W+1 || b.Bounds.H != first.Bounds.H || b.Bounds.X+b.Bounds.W > width {
				t.Fatalf("window %v category %s has bounds %v, first %v", width, term.Name, b.Bounds, first.Bounds)
			}
		}
		if !w.HasText(L.WebAllCategories()) {
			t.Fatal("directory has no searchable grid heading")
		}
		shoot(t, w, fmt.Sprint("online-directory-", width))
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
			click(L.WebNew())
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
			if !a.back() || o.top() != newest || newest.pages != 2 || len(newest.films) != len(rows) || newest.selected != last.Ref {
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
			click(L.LibFilters())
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
			click(siteLabel(webmedia.MissAV))
			click(siteLabel(webmedia.Jable))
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
			click(siteLabel(webmedia.Jable))
			click(siteLabel(webmedia.MissAV))
			if o.top() != term || len(o.top().query.Filters) != 1 || len(o.top().films) != 1 {
				t.Fatal("site switch dropped the previous category results")
			}
			oldClient := a.siteClient()
			a.leaveOnline(true)
			if a.onlineCanBack() || oldClient.Enabled(webmedia.Jable) || !a.siteClient().Enabled(webmedia.Jable) {
				t.Fatal("lock retained private state")
			}
		})
	}
}
