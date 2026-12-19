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

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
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

	// Toolbar search input left edge (inside wrap padding) and rightmost chip (AV1) right edge.
	av1Rect, ok := tt.Find(en.LibFilterAV1())
	if !ok {
		t.Fatal("AV1 filter chip missing")
	}
	libPillRect, ok := tt.Find(en.ScopeAllLibraries())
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
