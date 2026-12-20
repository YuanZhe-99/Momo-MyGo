package momo

import (
	"context"
	"fmt"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestQueryFavoritesAndHistoryFilteringAndPagination(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Add(-20 * time.Hour)
	n, err := Open(ctx, t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	rootA := filepath.Join(t.TempDir(), "libA")
	rootB := filepath.Join(t.TempDir(), "libB")
	_ = os.MkdirAll(rootA, 0o755)
	_ = os.MkdirAll(rootB, 0o755)

	libA, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "LibAlpha", Mode: storage.ModeIndexOnly, Roots: []string{rootA}})
	if err != nil {
		t.Fatal(err)
	}
	libB, err := n.CreateLibrary(ctx, CreateLibraryInput{Name: "LibBeta", Mode: storage.ModeIndexOnly, Roots: []string{rootB}})
	if err != nil {
		t.Fatal(err)
	}

	// Register 10 works across two libraries, studios, performers, series, tags, and codecs.
	type seed struct {
		code      string
		title     string
		libID     identity.LibraryID
		root      string
		studio    string
		performer string
		series    string
		tags      []string
		codec     string
		avail     bool
		favored   bool
		rating    int
		note      string
		completed bool
		posMs     int64
		inList    bool
	}
	seeds := []seed{
		{"FAV-001", "Harbor Dawn", libA.LibraryID, rootA, "Kaze Works", "Aoi Sato", "Harbor Series", []string{"4K", "HDR"}, "av1", true, true, 5, "reference clip", false, 300_000, true},
		{"FAV-002", "Cedar Trail", libA.LibraryID, rootA, "Kaze Works", "Mina Mori", "Forest Series", []string{"4K"}, "hevc", true, true, 4, "autumn", true, 600_000, true},
		{"FAV-003", "Night Ferry", libB.LibraryID, rootB, "Sora Film", "Aoi Sato", "Harbor Series", []string{"4K", "HDR"}, "av1", true, true, 5, "night", true, 600_000, false},
		{"FAV-004", "Old Archive", libB.LibraryID, rootB, "Sora Film", "Ren Kato", "Archive Series", []string{"Classic"}, "h264", false, true, 3, "offline disk", false, 120_000, false},
	}
	for i := 5; i <= 10; i++ {
		seeds = append(seeds, seed{
			code:      fmt.Sprintf("FAV-%03d", i),
			title:     fmt.Sprintf("Sample Reel %d", i),
			libID:     libA.LibraryID,
			root:      rootA,
			studio:    "Haru Pictures",
			performer: "Yui Hayashi",
			series:    "Daily Clips",
			tags:      []string{"Daily"},
			codec:     "hevc",
			avail:     true,
			favored:   true,
			rating:    3,
			completed: i%2 == 0,
			posMs:     200_000,
		})
	}

	weekendList, err := n.Store().CreateCustomList(ctx, "Weekend")
	if err != nil {
		t.Fatal(err)
	}

	for i, sd := range seeds {
		now = now.Add(time.Hour)
		filePath := filepath.Join(sd.root, sd.code+".mp4")
		_ = os.WriteFile(filePath, []byte("vid"), 0o644)
		mid, err := identity.MediaIDForCode(identity.NamespaceStandard, sd.code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := n.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
			MediaID:      mid,
			Namespace:    identity.NamespaceStandard,
			Code:         sd.code,
			Title:        sd.title,
			StudioName:   sd.studio,
			SeriesName:   sd.series,
			Performers:   []string{sd.performer},
			ReplacePerfs: true,
			Tags:         sd.tags,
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
			MediaID: mid, EditionID: ed.EditionID, LibraryID: sd.libID, RootPath: sd.root,
			RelPath: sd.code + ".mp4", VideoCodec: sd.codec, Available: sd.avail,
		}); err != nil {
			t.Fatal(err)
		}
		availState := storage.AvailabilityAvailable
		if !sd.avail {
			availState = storage.AvailabilityUnavailable
		}
		if _, err := n.Store().UpsertLocalCatalogEntry(ctx, mid, sd.libID, identity.NamespaceStandard, sd.code, availState, 1); err != nil {
			t.Fatal(err)
		}
		if sd.favored {
			if _, err := n.Store().SetFavorite(ctx, mid, true, sd.rating, sd.note); err != nil {
				t.Fatal(err)
			}
		}
		if sd.inList {
			if err := n.Store().SetCustomListItem(ctx, weekendList.ListID, mid, true); err != nil {
				t.Fatal(err)
			}
		}
		_ = i
		if _, err := n.Store().RecordEditionProgress(ctx, mid, ed.EditionID, sd.posMs, 600_000, sd.completed); err != nil {
			t.Fatal(err)
		}
	}

	// Look up generated entity IDs.
	studios, _, err := n.ListEntities(ctx, storage.EntityStudio, "Kaze", 10, 0)
	if err != nil || len(studios) == 0 {
		t.Fatalf("ListEntities studio Kaze: %+v err=%v", studios, err)
	}
	kazeID := studios[0].ID

	perfs, _, err := n.ListEntities(ctx, storage.EntityPerformer, "Aoi", 10, 0)
	if err != nil || len(perfs) == 0 {
		t.Fatalf("ListEntities performer Aoi: %+v err=%v", perfs, err)
	}
	aoiID := perfs[0].ID

	tags4K, _, err := n.ListEntities(ctx, storage.EntityTag, "4K", 10, 0)
	if err != nil || len(tags4K) == 0 {
		t.Fatalf("ListEntities tag 4K: %+v err=%v", tags4K, err)
	}
	tagsHDR, _, err := n.ListEntities(ctx, storage.EntityTag, "HDR", 10, 0)
	if err != nil || len(tagsHDR) == 0 {
		t.Fatalf("ListEntities tag HDR: %+v err=%v", tagsHDR, err)
	}
	tag4KID, tagHDRID := tags4K[0].ID, tagsHDR[0].ID

	// 1. Favorites pagination & unfiltered totals.
	fp1, err := n.QueryFavoritesPage(ctx, FavoritesQuery{Page: 1, PageSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	if fp1.TotalFavored != 10 || fp1.FiveStarCount != 2 || fp1.Total != 10 || len(fp1.Items) != 4 {
		t.Fatalf("favorites page 1 unexpected: totalFav=%d fiveStar=%d total=%d items=%d",
			fp1.TotalFavored, fp1.FiveStarCount, fp1.Total, len(fp1.Items))
	}
	fp3, err := n.QueryFavoritesPage(ctx, FavoritesQuery{Page: 3, PageSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(fp3.Items) != 2 {
		t.Fatalf("favorites page 3 len=%d, want 2", len(fp3.Items))
	}

	// 2. Favorites combined Library + Studio + Multi-Tag AND + AV1 + Playable + Custom List + Note search.
	fpMultiTag, err := n.QueryFavoritesPage(ctx, FavoritesQuery{
		TagIDs:       []string{tag4KID, tagHDRID},
		PerformerID:  aoiID,
		AV1Only:      true,
		PlayableOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if fpMultiTag.Total != 2 || fpMultiTag.TotalFavored != 10 {
		t.Fatalf("favorites multi-tag+performer+AV1 = %d (totalFav=%d), want 2 (FAV-001, FAV-003)", fpMultiTag.Total, fpMultiTag.TotalFavored)
	}

	fpLibStudio, err := n.QueryFavoritesPage(ctx, FavoritesQuery{
		LibraryID: libA.LibraryID,
		StudioID:  kazeID,
		ListID:    weekendList.ListID,
		MinRating: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if fpLibStudio.Total != 1 || fpLibStudio.Items[0].Summary.Code != "FAV-001" || !fpLibStudio.Items[0].Summary.HasAV1 {
		t.Fatalf("favorites lib+studio+list+5star = %+v, want FAV-001", fpLibStudio.Items)
	}

	fpNote, err := n.QueryFavoritesPage(ctx, FavoritesQuery{Query: "offline disk"})
	if err != nil {
		t.Fatal(err)
	}
	if fpNote.Total != 1 || fpNote.Items[0].Summary.Code != "FAV-004" {
		t.Fatalf("favorites note search = %+v, want FAV-004", fpNote.Items)
	}

	fpPlayable, err := n.QueryFavoritesPage(ctx, FavoritesQuery{LibraryID: libB.LibraryID, PlayableOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if fpPlayable.Total != 1 || fpPlayable.Items[0].Summary.Code != "FAV-003" {
		t.Fatalf("favorites libB playable = %+v, want FAV-003 (FAV-004 is offline)", fpPlayable.Items)
	}

	// 3. History totals (across all 10 sessions, > 8 Continue Watching limit), status, facets, and pagination.
	hpAll, err := n.QueryHistoryPage(ctx, HistoryQuery{Page: 1, PageSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	// Completed seeds: FAV-002, FAV-003, FAV-006, FAV-008, FAV-010 => 5 completed, 5 in progress.
	if hpAll.TotalSessions != 10 || hpAll.InProgressCount != 5 || hpAll.Total != 10 || len(hpAll.Items) != 4 {
		t.Fatalf("history page 1 unexpected: totalSessions=%d inProg=%d total=%d items=%d",
			hpAll.TotalSessions, hpAll.InProgressCount, hpAll.Total, len(hpAll.Items))
	}

	hpDoneAV1, err := n.QueryHistoryPage(ctx, HistoryQuery{
		Status:       "completed",
		LibraryID:    libB.LibraryID,
		TagIDs:       []string{tag4KID, tagHDRID},
		AV1Only:      true,
		PlayableOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hpDoneAV1.Total != 1 || hpDoneAV1.Items[0].Summary.Code != "FAV-003" || !hpDoneAV1.Items[0].Progress.Completed {
		t.Fatalf("history completed+libB+tags+AV1 = %+v, want FAV-003 completed", hpDoneAV1.Items)
	}

	hpInProgOffline, err := n.QueryHistoryPage(ctx, HistoryQuery{
		Status:       "in_progress",
		LibraryID:    libB.LibraryID,
		PlayableOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hpInProgOffline.Total != 0 {
		t.Fatalf("history libB in_progress+playable = %d, want 0 (FAV-004 is offline)", hpInProgOffline.Total)
	}
}
