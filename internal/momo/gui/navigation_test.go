package gui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestNavFlowPalette verifies the query, focused input and caller after a command result.
func TestNavFlowPalette(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	a, _ := newTestApp(t, true)
	a.navigateTo(pageHistory)
	w := ui.NewTester(a.view, 1240, 780)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	w.Key(ui.Cmd, ui.KeyK)
	w.Frame()
	w.Type("MOMO-104")
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	if len(a.paletteWorks) == 0 {
		t.Fatal("search did not match seeded work")
	}
	w.Key(0, ui.KeyEnter)
	w.Frame()
	if a.page != pageWorkDetail || a.paletteOpen {
		t.Fatal("palette did not open detail")
	}
	w.Key(ui.Alt, ui.KeyLeft)
	w.Frame()
	w.Frame()
	if !a.paletteOpen || a.paletteQuery.Peek() != "MOMO-104" || !w.Focused(L.PalettePlaceholder()) {
		t.Fatal("search lost its query or focus")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if a.paletteOpen || a.page != pageHistory {
		t.Fatal("closing search lost the underlying History")
	}
	w.Key(ui.Cmd, ui.KeyK)
	w.Frame()
	w.Key(0, ui.KeyEnter)
	w.Frame()
	a.enterLock()
	a.locked = false
	a.back()
	if a.paletteOpen || a.paletteQuery.Peek() != "" {
		t.Fatal("lock resurrected a search query")
	}
}

// TestNavFlowManagement checks settings opened on top of playback, including an orphan player.
func TestNavFlowManagement(t *testing.T) {
	a, _ := newTestApp(t, true)
	h := a.history[0]
	for _, orphan := range []bool{false, true} {
		a.navigateTo(pageHistory)
		if orphan {
			a.page = pagePlayer
		} else {
			a.openPlayer(h.MediaID, h.EditionID)
		}
		st := a.getSettingsState()
		st.managementPage, st.previousPage, st.returning = pageSources, pagePlayer, true
		a.navigateTo(pageSources)
		a.openWork(h.MediaID)
		a.back()
		if a.page != pageSources || a.settingsOpen {
			t.Fatal("detail skipped the management page")
		}
		a.back()
		if a.page != pagePlayer || !a.settingsOpen {
			t.Fatal("management did not restore Settings over the player")
		}
		a.back()
		a.back()
		if orphan && a.page != pageLibrary || !orphan && a.page != pageHistory {
			t.Fatal("wrong player fallback")
		}
	}
}

// TestNavFlowLastFavorite removes the last item of a filtered page while it is open.
func TestNavFlowLastFavorite(t *testing.T) {
	a, n := newTestApp(t, true)
	list, err := n.Store().CreateCustomList(t.Context(), "Synthetic list")
	if err != nil {
		t.Fatal(err)
	}
	for range 25 {
		mid := identity.NewLocalMediaID()
		if _, err := n.SetFavorite(t.Context(), mid, true, 5, ""); err != nil {
			t.Fatal(err)
		}
		if err := n.Store().SetCustomListItem(t.Context(), list.ListID, mid, true); err != nil {
			t.Fatal(err)
		}
	}
	a.navigateTo(pageFavorites)
	a.favTab = 1
	st := a.getPagesState()
	st.favFilter.pageNum = 2
	st.favListFilterID = list.ListID
	a.Refresh()
	if len(st.favPage.Items) != 1 {
		t.Fatalf("expected one item on second page, got %d", len(st.favPage.Items))
	}
	mid := st.favPage.Items[0].Favorite.MediaID
	a.openWork(mid)
	if _, err := n.SetFavorite(t.Context(), mid, false, 0, ""); err != nil {
		t.Fatal(err)
	}
	a.back()
	if a.page != pageFavorites || a.favTab != 1 || st.favFilter.pageNum != 1 || st.favListFilterID != list.ListID || len(st.favPage.Items) != 24 {
		t.Fatalf("lost filtered list after last row vanished: page %d total %d", st.favFilter.pageNum, st.favPage.Total)
	}
}

// TestNavFlowEntry checks real shortcut and button dispatch, including a modal above detail.
func TestNavFlowEntry(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	a, n := newTestApp(t, true)
	h := a.history[0]
	if _, err := n.SetFavorite(t.Context(), h.MediaID, true, 5, ""); err != nil {
		t.Fatal(err)
	}
	a.favTab = 1
	a.navigateTo(pageFavorites)
	a.Refresh()
	w := ui.NewTester(a.view, 1320, 850)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	shoot(t, w, "nav-desktop-favorites")
	mustClick(t, w, a.workLabels[h.MediaID].Code)
	w.Frame()
	if a.page != pageWorkDetail || !a.isNavActive(pageFavorites) || a.isNavActive(pageLibrary) {
		t.Fatal("detail lost the five-star entry")
	}
	w.Key(ui.Cmd, ui.KeyComma)
	w.Frame()
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if a.settingsOpen || a.page != pageWorkDetail {
		t.Fatal("closing settings escaped detail")
	}
	w.Key(ui.Cmd, ui.KeyComma)
	w.Frame()
	a.settingsSearch.Set("playback")
	w.Frame()
	w.Key(ui.Alt, ui.KeyLeft)
	w.Frame()
	if !a.settingsOpen || a.settingsSearch.Peek() != "" || a.page != pageWorkDetail {
		t.Fatal("Alt-Left should clear settings search before dismissing the sheet")
	}
	w.Key(ui.Alt, ui.KeyLeft)
	w.Frame()
	if a.settingsOpen || a.page != pageWorkDetail {
		t.Fatal("Alt-Left did not dismiss settings first")
	}
	mustClick(t, w, L.NavFlowFindResources())
	w.Frame()
	if !a.resourceActive() {
		t.Fatal("local detail did not open resource search")
	}
	w.Key(ui.Alt, ui.KeyLeft)
	w.Frame()
	if a.resourceActive() || a.page != pageWorkDetail {
		t.Fatal("resource Back skipped local detail")
	}
	a.openPlayer(h.MediaID, h.EditionID)
	w.Frame()
	w.Key(ui.Alt, ui.KeyLeft)
	w.Frame()
	if a.page != pageWorkDetail || a.selectedEd != h.EditionID {
		t.Fatal("playback lost edition detail")
	}
	mustClick(t, w, L.ActionBack())
	w.Frame()
	if a.page != pageFavorites || a.favTab != 1 {
		t.Fatal("Back did not restore five-star favorites")
	}
	a.openWorkEdition(h.MediaID, h.EditionID)
	a.navigateTo(pageHistory)
	if a.back() || a.page != pageHistory {
		t.Fatal("primary navigation retained a covered entry")
	}
	for _, from := range []page{pageHome, pageLibrary, pageReview, pageDuplicates, pageDownloads} {
		a.navigateTo(from)
		a.openWorkEdition(h.MediaID, h.EditionID)
		w.Frame()
		if !a.isNavActive(from) {
			t.Errorf("wrong highlighted entry %v", from)
		}
		w.Key(0, ui.KeyEscape)
		w.Frame()
		if a.page != from {
			t.Fatalf("entry %v returned to %v", from, a.page)
		}
	}
}

// TestNavFlowHistory covers two events of one work and direct versus detail playback.
func TestNavFlowHistory(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	a, n := newTestApp(t, true)
	first := a.history[0]
	lib := a.libraries[0]
	work, ed, _, err := n.RegisterWork(t.Context(), core.RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "MOMO-104.mp4", CutKind: identity.CutDirectorsCut, EditionLabel: "Alternate", DurationMs: 220000, RootPath: lib.Roots[0], RelPath: "alternate.mp4", VideoCodec: "av1", Container: "mp4"})
	if err != nil || work.MediaID != first.MediaID || ed.EditionID == first.EditionID {
		t.Fatalf("second edition: %v", err)
	}
	if _, err = n.UpdateEditionProgress(t.Context(), work.MediaID, ed.EditionID, 52000, 220000, false); err != nil {
		t.Fatal(err)
	}
	a.navigateTo(pageHistory)
	a.getPagesState().histGrid = false
	a.histFilter = "in_progress"
	a.Refresh()
	if len(a.history) < 2 {
		t.Fatal("missing repeated events")
	}
	w := ui.NewTester(a.view, 1360, 860)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	shoot(t, w, "nav-history-repeat")
	mustClick(t, w, L.HistResume())
	w.Frame()
	if a.page != pagePlayer || !a.isNavActive(pageHistory) {
		t.Fatal("direct playback did not retain History")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if a.page != pageHistory || a.histFilter != "in_progress" {
		t.Fatal("direct playback inserted a detail step")
	}
	a.openWorkEdition(work.MediaID, ed.EditionID)
	w.Frame()
	a.openPlayer(work.MediaID, ed.EditionID)
	w.Frame()
	a.popOutPlayer()
	w.Frame()
	if a.page != pageWorkDetail || a.selectedEd != ed.EditionID || !a.playerPopped {
		t.Fatal("detaching changed the selected edition")
	}
	a.dockPlayer()
	w.Frame()
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if a.page != pageWorkDetail || a.selectedEd != ed.EditionID {
		t.Fatal("docking lost the selected edition")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if a.page != pageHistory || a.histFilter != "in_progress" {
		t.Fatal("detail playback lost its history filter")
	}
}

// TestNavFlowRowPlacement exercises a scrolled return after both reorder and removal.
func TestNavFlowRowPlacement(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.page = pageHistory
	h := a.history[0]
	var rows []storage.WatchHistoryEntry
	for i := range 30 {
		h.EventID = fmt.Sprintf("event-%02d", i)
		h.PlayedAt = h.PlayedAt.Add(time.Minute)
		rows = append(rows, h)
	}
	w := ui.NewTester(func() {
		ui.Shortcut(0, ui.KeyEscape, func() { a.back() })
		show(a, func() page { return a.page }, func(pg page) {
			if pg != pageHistory {
				ui.Text("detail")
				return
			}
			a.beginRows("test-history")
			a.scrollView("test-history").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				for _, row := range rows {
					button := ui.Button(row.EventID).Style(s.Height(50), s.Width(s.Fill), s.NoShrink(true))
					a.routeRow(button, historyRowID(row), func() { a.openWorkEdition(row.MediaID, row.EditionID) })
				}
			})
		})
	}, 480, 350)
	defer w.Close()
	w.Frame()
	a.scrollState("test-history").ScrollTo(0, 371)
	w.Frame()
	for _, removed := range []bool{false, true} {
		before, ok := w.Find("event-10")
		if !ok || before.Y < 0 || before.Y > 250 {
			t.Fatalf("row not visible after scrolling %+v", before)
		}
		mustClick(t, w, "event-10")
		w.Frame()
		if a.page != pageWorkDetail {
			t.Fatal("row did not open")
		}
		want := "event-10"
		if removed {
			rows = append(rows[:15], rows[16:]...)
			want = "event-16"
		} else {
			rows[10], rows[15] = rows[15], rows[10]
		}
		w.Key(0, ui.KeyEscape)
		for range 4 {
			w.Frame()
		}
		after, ok := w.Find(want)
		if !ok || math.Abs(float64(before.Y-after.Y)) > 1 || !w.Focused(want) {
			t.Fatalf("lost event %s offset or focus after removal=%v: %v -> %v focus %v", want, removed, before.Y, after.Y, w.Focused(want))
		}
	}
}

// TestNavFlowMobile resizes a phone layout to tablet width on an open event.
func TestNavFlowMobile(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	a, _ := newTestApp(t, true)
	w := ui.NewTester(a.MobileView, 390, 844)
	defer w.Close()
	w.SetLocale("en")
	w.Frame()
	mustClick(t, w, L.NavFlowMe())
	w.Frame()
	shoot(t, w, "nav-phone-my")
	mustClick(t, w, L.NavDevices())
	w.Frame()
	w.Key(0, ui.KeyBack)
	w.Frame()
	if a.mobile.tab != mobTabSettings {
		t.Fatal("devices returned outside Me")
	}
	mustClick(t, w, L.NavSources())
	w.Frame()
	w.Key(0, ui.KeyBack)
	w.Frame()
	if a.mobile.tab != mobTabSettings {
		t.Fatal("sources returned outside Me")
	}
	mustClick(t, w, L.NavFavorites())
	w.Frame()
	mustClick(t, w, L.MobHistory())
	w.Frame()
	h := a.history[0]
	mustClick(t, w, a.mobWorkTitle(h.MediaID))
	w.Frame()
	w.Resize(900, 720)
	w.Frame()
	shoot(t, w, "nav-tablet-history")
	if !a.mobile.detailOpen || a.selectedEd != h.EditionID || a.mobilePrimary(true) != mobTabHistory {
		t.Fatal("unfold lost event or edition")
	}
	w.Resize(390, 844)
	w.Frame()
	w.Key(0, ui.KeyBack)
	w.Frame()
	if a.mobile.detailOpen || a.mobile.favSubTab != mobFavSubHistory || a.mobile.tab != mobTabFavorites {
		t.Fatal("rotation duplicated detail")
	}
	mustClick(t, w, L.HistResume())
	w.Frame()
	if !a.mobile.playing || a.mobile.detailOpen {
		t.Fatal("direct play did not start on its own layer")
	}
	w.Key(0, ui.KeyBack)
	w.Frame()
	if a.mobile.playing || a.mobile.detailOpen || a.mobile.favSubTab != mobFavSubHistory {
		t.Fatal("direct play did not return to history")
	}
	w.Resize(900, 720)
	w.Frame()
	mustClick(t, w, a.mobWorkTitle(h.MediaID))
	w.Frame()
	scope, ok := w.AccessByRole(ui.RoleButton, L.WebTitle())
	if !ok {
		t.Fatal("missing online scope switch")
	}
	w.ClickAt(scope.Bounds.Center())
	w.Frame()
	if a.mobile.detailOpen || !a.onlineFavoriteSelected() {
		t.Fatal("online favorites retained a hidden native preview")
	}
	mustClick(t, w, L.MobHistory())
	w.Frame()
	if a.mobile.detailOpen || a.onlineFavoriteSelected() || a.mobile.favSubTab != mobFavSubHistory {
		t.Fatal("History rail did not return to local history")
	}
}
