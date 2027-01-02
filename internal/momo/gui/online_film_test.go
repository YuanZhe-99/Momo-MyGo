package gui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-UI/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestOnlineFilmActions checks that saving a tile never opens it, a cover
// resumes the selected film, and privacy applies to both actions' labels.
func TestOnlineFilmActions(t *testing.T) {
	for _, width := range []float32{390, 1160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			a.siteClient().SetEnabled(webmedia.MissAV, true)
			o := a.onlineModel()
			r := newOnlineRoute(webmedia.MissAV, "added")
			var films []webmedia.Film
			for n := 1; n <= 9; n++ {
				f := sampleOnlineFilm(webmedia.MissAV, n)
				f.Code = fmt.Sprintf("TEST-%d", n)
				f.Added = f.Released.AddDate(0, 0, n)
				films = append(films, f)
			}
			item := films[0]
			r.accept(onlineResponse{films: films}, false)
			o.push(r)
			w := ui.NewTester(func() {
				ui.DynamicOn(a.rev.Get, func(uint64) {
					v := onlineView{App: a, p: a.pal(), o: o, mobile: width == 390, width: width}
					a.loadOnlineFavorites()
					ui.Column().Style(s.Width(s.Fill), s.Padding(onlinePad), s.Gap(onlinePad)).Children(func() {
						if o.top() == r {
							v.grid(r, r.films)
						} else {
							v.detailView(o.top())
						}
					})
				})
			}, width, 844)
			defer w.Close()
			frame := func() { w.Frame(); w.Frame() }
			frame()
			name := filmCardTitle(item)
			first, ok := w.Find(name)
			last, found := w.Find(filmCardTitle(films[len(films)-1]))
			if !ok || !found || first.W != last.W || first.X != last.X || first.H != last.H {
				t.Fatalf("partial row changed card geometry: %v vs %v", first, last)
			}
			heart := L.ActionFavorite() + " · " + name
			if _, ok := w.AccessByRole(ui.RoleButton, heart); !ok {
				t.Fatal("film has no accessible favorite action")
			}
			if err := w.Click(heart); err != nil {
				t.Fatal(err)
			}
			frame()
			if _, ok := w.Find(L.ActionUnfavorite() + " · " + name); !ok || o.top() != r {
				t.Fatal("saving did not update the selected tile in place")
			}
			shoot(t, w, fmt.Sprint("film-grid-", width))
			a.prefs.PrivacyBlur = true
			a.changed()
			frame()
			for _, node := range w.AccessAll() {
				if strings.Contains(node.Name, item.Title) || strings.Contains(node.Name, item.Code) || strings.Contains(node.Description, item.Title) {
					t.Fatal("accessible action exposed hidden metadata")
				}
			}
			a.prefs.PrivacyBlur = false
			a.changed()
			frame()
			a.async = func(func()) {}
			a.playWeb(item, "en")
			a.seekWeb(a.webPlayer, time.Minute)
			a.closeWebPlayer()
			frame()
			if err := w.Click(name); err != nil {
				t.Fatal(err)
			}
			frame()
			if _, ok := w.Find(L.ActionUnfavorite()); !ok {
				t.Fatal("detail did not share the saved state")
			}
			uitest.AssertReactive(t, w)
			if err := w.Click(L.MobResumeAt(formatClock(time.Minute)) + " · " + name); err != nil {
				t.Fatal(err)
			}
			if !a.webPlayerActive() || a.webPlayer.ref != item.Ref || a.webPlayer.position != time.Minute {
				t.Fatal("poster lost the selected film or resume position")
			}
		})
	}
}
