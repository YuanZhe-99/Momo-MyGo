package gui

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestLibraryGridFlushAlignmentAndFilters(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, n := newTestApp(t, false)
	ctx := context.Background()

	root1 := filepath.Join(t.TempDir(), "lib1")
	root2 := filepath.Join(t.TempDir(), "lib2")
	_ = os.MkdirAll(root1, 0o755)
	_ = os.MkdirAll(root2, 0o755)

	lib1, err := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "AlphaLib", Mode: storage.ModeIndexOnly, Roots: []string{root1}})
	if err != nil {
		t.Fatal(err)
	}
	lib2, err := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "BetaLib", Mode: storage.ModeIndexOnly, Roots: []string{root2}})
	if err != nil {
		t.Fatal(err)
	}

	codes := make([]string, 0, 8)
	for i := 1; i <= 8; i++ {
		code := fmt.Sprintf("GRID-%03d", i)
		codes = append(codes, code)
		libID, root := lib1.LibraryID, root1
		if i > 6 {
			libID, root = lib2.LibraryID, root2
		}
		p := filepath.Join(root, code+".mp4")
		_ = os.WriteFile(p, []byte("x"), 0o644)
		mid, err := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: code, Title: code}); err != nil {
			t.Fatal(err)
		}
		ed, err := n.Store().AddEdition(ctx, identity.Edition{EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: libID, RootPath: root, RelPath: code + ".mp4", Available: true,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertLocalCatalogEntry(ctx, mid, libID, identity.NamespaceStandard, code, storage.AvailabilityAvailable, 1); err != nil {
			t.Fatal(err)
		}
	}

	a.libraryGrid = true
	a.navigateTo(pageLibrary)
	a.Refresh()

	tt := ui.NewTester(a.view, 1280, 800)
	tt.SetLocale("en")
	tt.Frame()
	en := L.In("en")
	if _, ok := tt.Find(en.WorkStudio()); ok {
		t.Fatal("unused filters were expanded")
	}
	mustClick(t, tt, en.LibFilters())
	tt.Frame()
	// Toolbar search input left edge (inside wrap padding) and rightmost chip (AV1) right edge.
	av1Rect, ok := tt.Find(en.LibFilterAV1())
	if !ok {
		t.Fatal("AV1 filter chip missing")
	}
	libPillRect, ok := tt.Find(en.LibFilters())
	if !ok {
		t.Fatal("All libraries filter pill missing")
	}
	for _, want := range []string{en.WorkStudio(), en.WorkPerformers(), en.WorkSeries(), en.WorkTags()} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("expected filter pill %q to be rendered", want)
		}
	}

	// Inspect first row of poster cards.
	firstRect, ok := tt.Find(codes[0])
	if !ok {
		t.Fatalf("first card %s missing", codes[0])
	}
	rowY := firstRect.Y
	minX := firstRect.X
	maxRight := firstRect.X + firstRect.W
	rowCount := 0
	for _, code := range codes {
		r, ok := tt.Find(code)
		if !ok {
			continue
		}
		if math.Abs(float64(r.Y-rowY)) <= 2 {
			rowCount++
			if r.X < minX {
				minX = r.X
			}
			if r.X+r.W > maxRight {
				maxRight = r.X + r.W
			}
			if r.H < 150 {
				t.Fatalf("card %s collapsed height: %+v", code, r)
			}
		}
	}
	if rowCount < 4 {
		t.Fatalf("expected at least 4 cards on first row at 1280px, got %d", rowCount)
	}
	t.Logf("grid rowCount=%d firstCard=(%.1f,%.1f %.1fx%.1f) minX=%.1f maxRight=%.1f libPill.X=%.1f av1Right=%.1f",
		rowCount, firstRect.X, firstRect.Y, firstRect.W, firstRect.H, minX, maxRight, libPillRect.X, av1Rect.X+av1Rect.W)
	if math.Abs(float64(minX-libPillRect.X)) > 2 {
		t.Fatalf("grid left edge %.1f does not align with filter row left edge %.1f", minX, libPillRect.X)
	}
	// Right edge of last card in first row must align flush with toolbar's rightmost chip.
	if rightDiff := math.Abs(float64(maxRight - (av1Rect.X + av1Rect.W))); rightDiff > 1.0 {
		t.Fatalf("grid right edge %.1f does not align with toolbar right edge %.1f (diff=%.1f, rowCount=%d)", maxRight, av1Rect.X+av1Rect.W, rightDiff, rowCount)
	}
	// Partial second row must keep the same column width (RepeatAutoFill, not stretched).
	for _, code := range codes {
		r, ok := tt.Find(code)
		if !ok || math.Abs(float64(r.Y-rowY)) <= 2 {
			continue
		}
		if math.Abs(float64(r.W-firstRect.W)) > 1.0 {
			t.Fatalf("partial-row card %s width %.1f differs from first-row card width %.1f", code, r.W, firstRect.W)
		}
		break
	}

	// Opening the Studio filter popover loads entities cleanly without panicking.
	tt.Click(en.WorkStudio())
	tt.Frame()
	if !a.getPagesState().studioPopOpen.Peek() {
		t.Fatal("expected studio filter popover to open")
	}
	a.getPagesState().closeFilterPopovers(nil)
	tt.Frame()

	// Library filter narrows catalog to BetaLib (2 works) and shows Clear filter button.
	a.libraryFilterID = lib2.LibraryID
	a.libraryPageNum = 1
	a.changed()
	a.Refresh()
	if len(a.catalogPage.Items) != 2 {
		t.Fatalf("expected 2 items in BetaLib, got %d", len(a.catalogPage.Items))
	}
	tt.Frame()
	if _, ok := tt.Find(en.ActionClearFilter()); !ok {
		t.Fatal("expected Clear filter button when library filter is active")
	}

	// Open WorkDetail and verify Move to library drawer opens cleanly.
	firstID := a.catalogPage.Items[0].MediaID
	a.openWork(firstID)
	tt.Frame()
	if _, ok := tt.Find(en.WorkMoveToLibrary()); !ok {
		t.Fatal("expected Move to library button on WorkDetail when >= 2 libraries exist")
	}
	tt.Click(en.WorkMoveToLibrary())
	tt.Frame()
	if !a.getPagesState().moveOpen {
		t.Fatal("expected move drawer to open after clicking Move to library")
	}
	if _, ok := tt.Find(en.WorkMoveConfirm()); !ok {
		t.Fatal("expected Move confirm button inside move drawer")
	}
}

func TestFavoritesAndHistoryGridListFiltersAndPaneSymmetry(t *testing.T) {
	prevOwn := ownWindowButtons
	ownWindowButtons = false
	t.Cleanup(func() { ownWindowButtons = prevOwn })

	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, n := newTestApp(t, false)
	ctx := context.Background()

	root1 := filepath.Join(t.TempDir(), "favlib1")
	root2 := filepath.Join(t.TempDir(), "favlib2")
	_ = os.MkdirAll(root1, 0o755)
	_ = os.MkdirAll(root2, 0o755)

	lib1, err := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "MainVault", Mode: storage.ModeIndexOnly, Roots: []string{root1}})
	if err != nil {
		t.Fatal(err)
	}
	lib2, err := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "ArchiveVault", Mode: storage.ModeIndexOnly, Roots: []string{root2}})
	if err != nil {
		t.Fatal(err)
	}

	refList, err := n.Store().CreateCustomList(ctx, "Reference 4K")
	if err != nil {
		t.Fatal(err)
	}

	codes := make([]string, 0, 7)
	for i := 1; i <= 7; i++ {
		code := fmt.Sprintf("MOMO-%03d", i)
		codes = append(codes, code)
		libID, root, codec, studio := lib1.LibraryID, root1, "hevc", "Kaze Studio"
		if i > 5 {
			libID, root, codec, studio = lib2.LibraryID, root2, "av1", "Sora Studio"
		}
		_ = os.WriteFile(filepath.Join(root, code+".mp4"), []byte("x"), 0o644)
		mid, err := identity.MediaIDForCode(identity.NamespaceStandard, code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID:      mid,
			Namespace:    identity.NamespaceStandard,
			Code:         code,
			Title:        fmt.Sprintf("Harbor Study %d", i),
			StudioName:   studio,
			SeriesName:   "Coastal Series",
			Performers:   []string{"Aoi Sato"},
			ReplacePerfs: true,
			Tags:         []string{"4K"},
			ReplaceTags:  true,
		}); err != nil {
			t.Fatal(err)
		}
		ed, err := n.Store().AddEdition(ctx, identity.Edition{
			EditionID: identity.NewEditionID(), MediaID: mid, Label: "Original", DurationMs: 600_000,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().AddMediaFile(ctx, identity.MediaFile{
			MediaID: mid, EditionID: ed.EditionID, LibraryID: libID, RootPath: root,
			RelPath: code + ".mp4", VideoCodec: codec, Available: true,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertLocalCatalogEntry(ctx, mid, libID, identity.NamespaceStandard, code, storage.AvailabilityAvailable, 1); err != nil {
			t.Fatal(err)
		}
		rating := 4
		if i > 5 {
			rating = 5
		}
		if _, err := n.Store().SetFavorite(ctx, mid, true, rating, ""); err != nil {
			t.Fatal(err)
		}
		if i <= 2 {
			if err := n.Store().SetCustomListItem(ctx, refList.ListID, mid, true); err != nil {
				t.Fatal(err)
			}
		}
		completed := i == 7
		posMs := int64(240_000)
		if completed {
			posMs = 600_000
		}
		if _, err := n.Store().RecordEditionProgress(ctx, mid, ed.EditionID, posMs, 600_000, completed); err != nil {
			t.Fatal(err)
		}
	}

	en := L.In("en")
	tt := ui.NewTester(a.view, 1280, 800)
	tt.SetLocale("en")
	tt.SetTitleBar(ui.TitleBar{Height: 67, Left: 80, Bottom: 33})

	// 1. Favorites: default Grid view aligns flush with Library-style toolbar & filter row.
	a.navigateTo(pageFavorites)
	a.Refresh()
	tt.Frame()
	mustClick(t, tt, en.LibFilters())
	tt.Frame()
	for _, want := range []string{en.ScopeAllLibraries(), en.WorkStudio(), en.WorkPerformers(), en.WorkSeries(), en.WorkTags(), en.LibFilterPlayable(), en.LibFilterAV1(), en.ViewGrid(), en.ViewList()} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("Favorites missing expected control %q", want)
		}
	}
	av1Rect, _ := tt.Find(en.LibFilterAV1())
	libPillRect, _ := tt.Find(en.LibFilters())
	firstRect, ok := tt.Find(codes[0])
	if !ok {
		t.Fatalf("Favorites grid missing card %s", codes[0])
	}
	rowY := firstRect.Y
	minX := firstRect.X
	maxRight := firstRect.X + firstRect.W
	for _, code := range codes {
		r, ok := tt.Find(code)
		if !ok || math.Abs(float64(r.Y-rowY)) > 2 {
			continue
		}
		if r.X < minX {
			minX = r.X
		}
		if r.X+r.W > maxRight {
			maxRight = r.X + r.W
		}
	}
	if math.Abs(float64(minX-libPillRect.X)) > 2 {
		t.Fatalf("Favorites grid left %.1f != filter row left %.1f", minX, libPillRect.X)
	}
	if math.Abs(float64(maxRight-(av1Rect.X+av1Rect.W))) > 1.5 {
		t.Fatalf("Favorites grid right %.1f != toolbar AV1 right %.1f", maxRight, av1Rect.X+av1Rect.W)
	}
	shoot(t, tt, "favorites-grid-macos")

	// Toggle Favorites to List view.
	if err := tt.Click(en.ViewList()); err != nil {
		t.Fatalf("Click Favorites ViewList: %v", err)
	}
	tt.Frame()
	if a.getPagesState().favGrid {
		t.Fatal("expected Favorites to switch to List view")
	}
	if !tt.HasText(en.LibColFormat()) || !tt.HasText(en.WorkRating()) {
		t.Fatalf("Favorites List view missing table columns: %v", tt.Texts())
	}
	shoot(t, tt, "favorites-list-macos")

	// Filter Favorites by AV1 (independent of Library's libraryAV1Only).
	if err := tt.Click(en.LibFilterAV1()); err != nil {
		t.Fatalf("Click Favorites AV1 chip: %v", err)
	}
	tt.Frame()
	if a.libraryAV1Only {
		t.Fatal("Favorites AV1 filter mutated Library's libraryAV1Only")
	}
	if got := a.getPagesState().favPage.Total; got != 2 {
		t.Fatalf("Favorites AV1 filtered total = %d, want 2", got)
	}
	// Open Studio popover on Favorites without panicking.
	if err := tt.Click(en.WorkStudio()); err != nil {
		t.Fatalf("Click Favorites Studio filter: %v", err)
	}
	tt.Frame()
	if !a.getPagesState().favFilter.studioPopOpen.Peek() {
		t.Fatal("expected Favorites Studio popover to open")
	}
	a.getPagesState().closeFilterPopovers(nil)
	tt.Frame()

	// 2. History: default List view has Grid/List toggle and Library-style filters.
	a.navigateTo(pageHistory)
	a.Refresh()
	tt.Frame()
	mustClick(t, tt, en.LibFilters())
	tt.Frame()
	for _, want := range []string{en.ScopeAllLibraries(), en.WorkStudio(), en.WorkPerformers(), en.WorkSeries(), en.WorkTags(), en.LibFilterPlayable(), en.LibFilterAV1(), en.ViewGrid(), en.ViewList()} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("History missing expected control %q", want)
		}
	}
	hasDayBucket := func() bool {
		return tt.HasText(en.HistToday()) || tt.HasText(en.HistYesterday()) || tt.HasText(en.HistoryEarlierThisWeek()) || tt.HasText(en.HistEarlier())
	}
	if !hasDayBucket() || !tt.HasText(en.HistoryWatchedBadge()) {
		t.Fatalf("History List view missing day header or Watched badge: %v", tt.Texts())
	}
	shoot(t, tt, "history-list-macos")

	// Toggle History to Grid view and verify flush alignment + Watched badge + Resume/Watch again.
	if err := tt.Click(en.ViewGrid()); err != nil {
		t.Fatalf("Click History ViewGrid: %v", err)
	}
	tt.Frame()
	if !a.getPagesState().histGrid {
		t.Fatal("expected History to switch to Grid view")
	}
	if !hasDayBucket() || !tt.HasText(en.HistoryWatchedBadge()) {
		t.Fatalf("History Grid view missing day header or Watched badge: %v", tt.Texts())
	}
	histAV1Rect, _ := tt.Find(en.LibFilterAV1())
	histLibRect, _ := tt.Find(en.LibFilters())
	hRowY := float32(1e9)
	for _, code := range codes {
		if r, ok := tt.Find(code); ok && r.Y < hRowY {
			hRowY = r.Y
		}
	}
	if hRowY >= 1e8 {
		t.Fatal("History Grid rendered zero expected cards")
	}
	hMinX := float32(1e9)
	hMaxRight := float32(0)
	for _, code := range codes {
		r, ok := tt.Find(code)
		if !ok || math.Abs(float64(r.Y-hRowY)) > 2 {
			continue
		}
		if r.X < hMinX {
			hMinX = r.X
		}
		if r.X+r.W > hMaxRight {
			hMaxRight = r.X + r.W
		}
	}
	if math.Abs(float64(hMinX-histLibRect.X)) > 2 {
		t.Fatalf("History grid left %.1f != filter row left %.1f", hMinX, histLibRect.X)
	}
	if math.Abs(float64(hMaxRight-(histAV1Rect.X+histAV1Rect.W))) > 1.5 {
		t.Fatalf("History grid right %.1f != toolbar AV1 right %.1f", hMaxRight, histAV1Rect.X+histAV1Rect.W)
	}
	shoot(t, tt, "history-grid-macos")

	// Filter History by Library (ArchiveVault => 2 sessions) and verify Clear filter works.
	a.getPagesState().histFilterState.libraryID = lib2.LibraryID
	a.changed()
	a.Refresh()
	tt.Frame()
	if got := a.getPagesState().histPage.Total; got != 2 {
		t.Fatalf("History ArchiveVault filtered total = %d, want 2", got)
	}
	if _, ok := tt.Find(en.ActionClearFilter()); !ok {
		t.Fatal("expected Clear filter button on History when library filter is active")
	}
	if err := tt.Click(en.ActionClearFilter()); err != nil {
		t.Fatalf("Click History Clear filter: %v", err)
	}
	tt.Frame()
	if got := a.getPagesState().histPage.Total; got != 7 {
		t.Fatalf("History total after Clear filter = %d, want 7", got)
	}
}
