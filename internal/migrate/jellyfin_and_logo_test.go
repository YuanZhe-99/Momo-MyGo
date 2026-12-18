package migrate

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func makePNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	f := filepath.Join(t.TempDir(), "img.png")
	out, err := os.Create(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, img); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestJellyfinConnectionTestAndFavoritesOnlyPerSource(t *testing.T) {
	ctx := context.Background()
	var sawFavOnly atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info/Public":
			_ = json.NewEncoder(w).Encode(map[string]string{"ServerName": "Home Jellyfin", "Version": "12.4.0"})
		case "/Users":
			if r.Header.Get("X-Emby-Token") != "valid-tok" {
				http.Error(w, "denied", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]string{{"Id": "0123456789abcdef0123456789abcdef", "Name": "Alex"}})
		case "/Users/Me":
			http.Error(w, "denied", http.StatusUnauthorized)
		case "/Users/0123456789abcdef0123456789abcdef/Items":
			if r.Header.Get("X-Emby-Token") != "valid-tok" {
				http.Error(w, "denied", http.StatusForbidden)
				return
			}
			q := r.URL.Query()
			if q.Get("Limit") == "0" {
				if q.Get("IsFavorite") == "true" {
					_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 1})
				} else {
					_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 2})
				}
				return
			}
			if q.Get("IsFavorite") == "true" {
				sawFavOnly.Store(true)
			}
			items := []map[string]any{
				{
					"Id":           "jf-1",
					"Name":         "JF Override Title",
					"Path":         "/media/DEMO-101.mkv",
					"RunTimeTicks": int64(0), // unknown duration — must NOT hold when JF progress is off
					"UserData": map[string]any{
						"IsFavorite":            true,
						"Played":                true,
						"PlayCount":             3,
						"PlaybackPositionTicks": int64(600_000_000),
					},
				},
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": len(items), "Items": items})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Invalid URL, denied token, missing user, and happy path.
	if _, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: "ftp://bad", UserID: "Alex", Token: "valid-tok"}); !errors.Is(err, ErrInvalidJellyfinURL) {
		t.Fatalf("expected ErrInvalidJellyfinURL, got %v", err)
	}
	if _, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "0123456789abcdef0123456789abcdef", Token: "wrong", Client: srv.Client()}); !errors.Is(err, ErrJellyfinAccessDenied) {
		t.Fatalf("expected ErrJellyfinAccessDenied, got %v", err)
	}
	if _, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Nobody", Token: "valid-tok", Client: srv.Client()}); !errors.Is(err, ErrJellyfinUserNotFound) {
		t.Fatalf("expected ErrJellyfinUserNotFound, got %v", err)
	}
	js, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Alex", Token: "valid-tok", Client: srv.Client()})
	if err != nil || js.ServerName != "Home Jellyfin" || js.ItemCount != 2 || js.FavoritesCount != 1 {
		t.Fatalf("TestJellyfin = %+v err=%v", js, err)
	}

	// Per-source Apply: Jellyfin imports ONLY favorites (no metadata overwrite, no progress, no hold_edition).
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	libDir := t.TempDir()
	vidPath := filepath.Join(libDir, "DEMO-101.mkv")
	if err := os.WriteFile(vidPath, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "DEMO-101")
	_, err = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "DEMO-101", Title: "", Source: storage.SourceImport})
	if err != nil {
		t.Fatal(err)
	}
	ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, CutKind: identity.CutStandard, Label: "Standard", DurationMs: 120 * 60_000, PartCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
		RootPath: libDir, RelPath: "DEMO-101.mkv", SizeBytes: 9, DurationMs: 120 * 60_000, Available: true,
	}); err != nil {
		t.Fatal(err)
	}

	rep, _, err := Apply(ctx, st, Request{
		TargetLibraryID: lib.LibraryID,
		JellyfinURL:     srv.URL,
		JellyfinUserID:  "Alex",
		JellyfinToken:   "valid-tok",
		PeachOptions:    &SourceImportOptions{Metadata: true, Covers: true, Entities: true, Favorites: true, Progress: true},
		JellyfinOptions: &SourceImportOptions{Favorites: true},
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !sawFavOnly.Load() {
		t.Fatal("expected IsFavorite=true query parameter when Jellyfin only imports favorites")
	}
	if rep.ConflictCount != 0 {
		t.Fatalf("expected 0 edition-mismatch conflicts when Jellyfin progress is disabled, got %d", rep.ConflictCount)
	}
	w, _ := st.GetWork(ctx, mid)
	if w.Title != "" && w.Title != "DEMO-101" {
		t.Fatalf("Jellyfin filled title despite Metadata=false: %q", w.Title)
	}
	fav, _ := st.GetFavorite(ctx, mid)
	if !fav.Favored {
		t.Fatal("expected favorite imported from Jellyfin")
	}
	if prog, err := st.GetEditionProgress(ctx, ed.EditionID); err == nil && (prog.PositionMs > 0 || prog.PlayCount > 0) {
		t.Fatalf("Jellyfin imported progress despite Progress=false: %+v", prog)
	}
}

func TestPeachLogoKeyAndLargestBitmapImport(t *testing.T) {
	if peachLogoKey("プレステージ") == peachLogoKey("ムーディーズ") {
		t.Fatal("Unicode studio logo keys must not collide")
	}
	if got := peachLogoKey("S1 NO.1 STYLE"); got != "S1_NO_1_STYLE" {
		t.Fatalf("peachLogoKey = %q, want S1_NO_1_STYLE", got)
	}
	if got := peachLogoKey(strings.Repeat("あ", 80)); len([]rune(got)) != 60 {
		t.Fatalf("expected 60-rune cap, got %d runes", len([]rune(got)))
	}

	ctx := context.Background()
	peachRoot := t.TempDir()
	logosDir := filepath.Join(peachRoot, "generated", "logos")
	avatarsDir := filepath.Join(peachRoot, "generated", "avatars")
	if err := os.MkdirAll(logosDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(avatarsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	small := makePNGBytes(t, 8, 8, color.RGBA{10, 10, 10, 255})
	large := makePNGBytes(t, 32, 32, color.RGBA{200, 50, 80, 255})
	fallback := makePNGBytes(t, 16, 16, color.RGBA{20, 180, 90, 255})
	_ = os.WriteFile(filepath.Join(logosDir, "Kaze_Studio.icon.img"), small, 0o600)
	_ = os.WriteFile(filepath.Join(logosDir, "Kaze_Studio.logo.img"), large, 0o600)
	_ = os.WriteFile(filepath.Join(avatarsDir, "studio-77.img"), fallback, 0o600)

	idx, err := buildPeachAssetIndex(ctx, peachRoot, filepath.Join(peachRoot, "generated"))
	if err != nil {
		t.Fatal(err)
	}
	if idx.logoCount != 1 {
		t.Fatalf("logoCount = %d, want 1", idx.logoCount)
	}

	assetsDir := t.TempDir()
	name, created, err := importPeachStudioLogo(ctx, idx, []string{"Kaze Studio"}, nil, assetsDir)
	if err != nil || !created || name == "" {
		t.Fatalf("importPeachStudioLogo = (%q, %v, %v)", name, created, err)
	}
	raw, _ := os.ReadFile(filepath.Join(assetsDir, name))
	if len(raw) != len(large) {
		t.Fatalf("expected largest 32x32 variant (%d B), got %d B", len(large), len(raw))
	}

	// Studio avatar fallback when generated/logos/ has no match.
	fbName, fbCreated, err := importPeachStudioLogo(ctx, idx, []string{"Unknown"}, []string{"77"}, assetsDir)
	if err != nil || !fbCreated || fbName == "" {
		t.Fatalf("studio avatar fallback = (%q, %v, %v)", fbName, fbCreated, err)
	}

	// Store persists logo_asset and surfaces it in GetWorkRelations and ListEntities.
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "LOGO-001")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "LOGO-001", StudioName: "Kaze Studio", Source: storage.SourceImport})
	if ok, err := st.SetStudioLogoByName(ctx, "Kaze Studio", name, false); err != nil || !ok {
		t.Fatalf("SetStudioLogoByName = (%v, %v)", ok, err)
	}
	rel, _ := st.GetWorkRelations(ctx, mid)
	if rel.StudioLogoAsset != name {
		t.Fatalf("WorkRelations.StudioLogoAsset = %q, want %q", rel.StudioLogoAsset, name)
	}
	ents, _, _ := st.ListEntities(ctx, storage.EntityStudio, "", 20, 0)
	if len(ents) != 1 || ents[0].AvatarAsset != name {
		t.Fatalf("ListEntities(studio) = %+v, want AvatarAsset=%q", ents, name)
	}
}
