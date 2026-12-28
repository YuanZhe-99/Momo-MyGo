package gui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
)

// TestLocalWebMatches checks the same local work on two sites without confusing
// unrelated titles, codeless results or cancelled reads with an available file.
func TestLocalWebMatches(t *testing.T) {
	_, n := newTestApp(t, true)
	film := online.Ref{AdapterID: webmedia.Jable, ItemID: "sample-1"}
	resource := online.Ref{AdapterID: webmedia.Mag18, ItemID: "sample-1"}
	other := online.Ref{AdapterID: webmedia.MissAV, ItemID: "sample-1"}
	unknown := online.Ref{AdapterID: webmedia.MissAV, ItemID: "sample-2"}
	rows := map[online.Ref]string{film: "MOMO-104", resource: "momo-104", other: "TEST-099", unknown: ""}
	got := localWebMatches(t.Context(), n.Store(), rows)
	if !got[film] || !got[resource] || got[other] || got[unknown] {
		t.Fatal("incorrect availability for page containing duplicate codes and source-local identifiers")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if len(localWebMatches(ctx, n.Store(), rows)) != 0 {
		t.Fatal("cancelled query returned stale availability")
	}
}

// TestNestedDownloadDetails follows two completed downloads in succession.
// Each trip to a queue must retain the edition that opened its resource search.
func TestNestedDownloadDetails(t *testing.T) {
	for _, platform := range []string{"desktop", "phone"} {
		t.Run(platform, func(t *testing.T) {
			a, _ := newTestApp(t, true)
			entries := a.catalogPage.Items
			if len(entries) != 2 {
				t.Fatal("missing local fixtures")
			}
			open := a.openWorkEdition
			if platform == "phone" {
				a.ensureMobile()
				open = a.openMobileWorkEdition
			} else {
				a.navigateTo(pageLibrary)
			}
			first, second := entries[0], entries[1]
			open(first.MediaID, "")
			a.findResources("first", first.Code, first.Title)
			open(second.MediaID, "")
			a.findResources("second", second.Code, second.Title)
			open(first.MediaID, "")
			for _, want := range []string{"second", "first"} {
				if !a.back() || !a.resourceActive() || a.nav.resourceCovered || a.resources.key != want {
					t.Fatalf("failed to return to the search opened by %s", want)
				}
				if !a.back() || a.workDetail == nil || a.resourceActive() && !a.nav.resourceCovered {
					t.Fatalf("lost the detail behind %s", want)
				}
				if want == "second" && a.workDetail.Work.MediaID != second.MediaID || want == "first" && a.workDetail.Work.MediaID != first.MediaID {
					t.Fatalf("a later selection replaced the film behind %s", want)
				}
			}
		})
	}
}

// TestReturnAfterFindingResources exercises the shared Back dispatcher across
// the online catalog, film detail and resource dialog using real input events.
func TestReturnAfterFindingResources(t *testing.T) {
	for _, size := range []struct {
		name   string
		w, h   float32
		mobile bool
	}{
		{"desktop", 1440, 900, false}, {"narrow", 1024, 768, false},
		{"phone", 390, 844, true}, {"fold", 900, 720, true},
	} {
		t.Run(size.name, func(t *testing.T) {
			a, n := newTestApp(t, false)
			a.prefs.SkippedSetup = true
			view := a.view
			if size.mobile {
				view = a.MobileView
				a.ensureMobile().tab = mobTabOnline
			} else {
				a.page = pageOnline
			}
			// Keep the transport offline. Only the currently visible results exist.
			n.SetForeground(false)
			a.siteClient().SetEnabled(webmedia.Jable, true)
			o := a.onlineModel()
			o.channel(webmedia.Jable, "added", false)
			list := o.top()
			var films []webmedia.Film
			for i := range 36 {
				f := sampleOnlineFilm(webmedia.Jable, i+1)
				f.Added = f.Released
				films = append(films, f)
			}
			list.accept(onlineResponse{films: films[:18], next: "more"}, false)
			list.accept(onlineResponse{films: films[18:]}, false)
			w := ui.NewTester(view, size.w, size.h)
			defer w.Close()
			frame := func() { w.Frame(); w.Frame() }
			back := func() {
				if size.mobile {
					w.Key(0, ui.KeyBack)
				} else {
					w.Key(0, ui.KeyEscape)
				}
				frame()
			}
			frame()
			list.scroll.ScrollTo(0, list.scroll.MaxY())
			frame()
			scroll := list.scroll.Y()
			last := films[len(films)-1]
			mustClick(t, w, last.Title)
			frame()
			mustClick(t, w, L.WebFind())
			frame()
			if q, ok := w.AccessByRole(ui.RoleTextField, L.MagQuery()); !ok || q.Value != last.Title {
				t.Fatal("search did not retain the originating film")
			}
			back()
			if !w.HasText(last.Title) || !w.HasText(L.WebFind()) || !a.siteClient().Status(webmedia.Mag18).Checked.IsZero() {
				t.Fatal("cancel did not restore details or unexpectedly contacted a second site")
			}
			back()
			if o.top() != list || list.selected != last.Ref || list.pages != 2 || scroll <= 0 || list.scroll.Y() != scroll {
				t.Fatalf("Back lost the second page or changed scroll from %v to %v", scroll, list.scroll.Y())
			}
		})
	}
}
