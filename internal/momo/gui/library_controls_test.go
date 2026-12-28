package gui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// TestLibraryViewControls exercises the shared menus, actual card geometry, order and persistent preferences.
func TestLibraryViewControls(t *testing.T) {
	en := L.In("en")
	for _, mobile := range []bool{false, true} {
		t.Run(fmt.Sprintf("mobile=%t", mobile), func(t *testing.T) {
			a, _ := newTestApp(t, true)
			a.navigateTo(pageLibrary)
			var tt *ui.Tester
			sizeButton := en.LibMedium()
			if mobile {
				tt = ui.NewTester(a.MobileView, 360, 780)
				sizeButton = en.LibUpdated() + " ↓"
			} else {
				tt = ui.NewTester(a.view, 1220, 800)
			}
			tt.SetLocale("en")
			tt.Frame()
			cardWidth := func() float32 {
				t.Helper()
				r, ok := tt.Find("MOMO-104")
				if !ok {
					t.Fatal("missing card", tt.Texts())
				}
				return r.W
			}
			medium := cardWidth()
			mustClick(t, tt, sizeButton)
			mustClick(t, tt, en.LibSmall())
			if small := cardWidth(); small >= medium {
				t.Fatalf("small %v >= medium %v", small, medium)
			}
			if !mobile {
				sizeButton = en.LibSmall()
			}
			mustClick(t, tt, sizeButton)
			mustClick(t, tt, en.LibLarge())
			if big := cardWidth(); big <= medium {
				t.Fatalf("large %v <= medium %v", big, medium)
			}
			mustClick(t, tt, en.LibUpdated()+" ↓")
			mustClick(t, tt, en.LibName())
			mustClick(t, tt, en.LibName()+" ↓")
			mustClick(t, tt, en.LibAscending())
			if len(a.catalogPage.Items) != 2 || a.catalogPage.Items[0].Code != "MOMO-104" {
				t.Fatalf("bad ascending order %+v", a.catalogPage)
			}
			mustClick(t, tt, en.LibName()+" ↑")
			mustClick(t, tt, en.LibDescending())
			if a.catalogPage.Items[0].Code != "SORA-042" {
				t.Fatal("descending did not reverse works")
			}
			mustClick(t, tt, en.ViewList())
			if a.libraryGrid || !tt.HasText("Winter Observatory") {
				t.Fatal("list unavailable", tt.Texts())
			}
			shoot(t, tt, fmt.Sprintf("library-list-%t", mobile))
			pr := loadPrefs(a.dir).Library
			if !pr.List || pr.Size != "large" || pr.Sort != "name" || pr.Ascending {
				t.Fatalf("reload %+v", pr)
			}
			mustClick(t, tt, en.ViewGrid())
			if !a.libraryGrid || cardWidth() <= medium {
				t.Fatal("card size lost across view switch")
			}
			if mobile {
				mustClick(t, tt, en.LibFilters())
				mustClick(t, tt, "Synthetic Local")
				mustClick(t, tt, en.LibFilterPlayable())
				mustClick(t, tt, en.MobAV1Filter())
				if len(a.catalogPage.Items) != 1 || a.catalogPage.Items[0].Code != "MOMO-104" {
					t.Fatal("combined filters", a.catalogPage)
				}
				mustClick(t, tt, en.ActionClearFilter())
				if a.catalogPage.Total != 2 {
					t.Fatal("clear failed")
				}
			}
		})
	}
}

// TestMobileForegroundLibrary checks startup and resume without a timer, a network change or manual sync.
func TestMobileForegroundLibrary(t *testing.T) {
	ctx := t.Context()
	pc, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if err = pc.SetRemoteAccess(ctx, true, "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	mobile, err := core.Open(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mobile.Close()
	inv, err := pc.CreatePairingInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = mobile.PairWithPeer(ctx, inv.URI, "", ""); err != nil {
		t.Fatal(err)
	}
	// Both iterations start from a hidden phone. The initial pairing request
	// may already have obtained its manifest before this library existed.
	mobile.SetForeground(false)
	root := t.TempDir()
	lib, err := pc.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Shared tests", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if err = pc.SetPeerLibraryPermission(ctx, storage.PeerLibraryPermission{NodeID: mobile.Config().NodeID, LibraryID: lib.LibraryID, CanBrowse: true, CanPlay: true}); err != nil {
		t.Fatal(err)
	}
	a := New(mobile, "", t.TempDir())
	a.async = func(fn func()) { fn() }
	a.later = func(fn func()) { a.runOnMain(fn) }
	defer a.Stop()
	for i := 1; i <= 2; i++ {
		name := fmt.Sprintf("TEST-%03d.mp4", i)
		w, _, _, err := pc.RegisterWork(ctx, core.RegisterWorkInput{LibraryID: lib.LibraryID, RootPath: root, RelPath: name, RawCode: name, Title: name})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pc.EditWorkMetadata(ctx, w.MediaID, core.EditWorkInput{Title: name, StudioName: fmt.Sprintf("Studio %d", i), SeriesName: fmt.Sprintf("Set %d", i)}); err != nil {
			t.Fatal(err)
		}
		a.onMobileForeground()
		if a.catalogPage.Total != i || a.catalogPage.Items[0].OnlinePeerCount != 1 {
			t.Fatalf("foreground %d got %+v", i, a.catalogPage)
		}
		if i == 1 {
			a.onMobileBackground()
		}
	}
	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.Frame()
	mustClick(t, tt, L.In("en").LibFilters())
	mustClick(t, tt, "Shared tests")
	mustClick(t, tt, L.In("en").WorkSeries())
	search := L.In("en").ExploreSearchPlaceholder()
	mustClick(t, tt, search)
	tt.Type("Set ")
	a.catalogPage.Items[0].CoverAsset = "updated.img"
	a.changed()
	tt.Frame()
	if !tt.Focused(search) {
		t.Fatal("a cover refresh interrupted facet search")
	}
	tt.Type("2")
	tt.Frame()
	if tt.HasText("Set 1") {
		t.Fatal("query failed to narrow the facet list", tt.Texts())
	}
	mustClick(t, tt, "Set 2")
	mustClick(t, tt, L.In("en").WorkStudio())
	mustClick(t, tt, "Studio 2")
	if a.catalogPage.Total != 1 || a.catalogPage.Items[0].Code != "TEST-002" || a.libraryFilterID != lib.LibraryID {
		t.Fatal("remote facet did not retain library", a.catalogPage)
	}
}
