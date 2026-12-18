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

func TestJellyfinPasswordAuthHeadersAndPublicFallback(t *testing.T) {
	ctx := context.Background()
	const uid = "abcdef0123456789abcdef0123456789"
	coverPNG := makePNGBytes(t, 12, 12, color.RGBA{90, 120, 220, 255})
	var authCalls atomic.Int32
	var sawMediaBrowserHdr atomic.Bool
	var sawCoverToken atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHdr := r.Header.Get("Authorization")
		if strings.HasPrefix(authHdr, `MediaBrowser Client="Momo MyGo"`) && strings.Contains(authHdr, `DeviceId="momo-mygo-import"`) {
			sawMediaBrowserHdr.Store(true)
		}
		switch r.URL.Path {
		case "/System/Info/Public":
			_ = json.NewEncoder(w).Encode(map[string]string{"ServerName": "Home JF", "Version": "10.10.0"})
		case "/Users/AuthenticateByName":
			authCalls.Add(1)
			if !strings.HasPrefix(authHdr, "MediaBrowser ") {
				http.Error(w, "missing header", http.StatusBadRequest)
				return
			}
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if body.Username == "Alex" && body.Pw == "pw-123" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"AccessToken": "sess-tok-42",
					"User":        map[string]string{"Id": uid, "Name": "Alex"},
				})
				return
			}
			if body.Username == "Guest" && body.Pw == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"AccessToken": "sess-guest",
					"User":        map[string]string{"Id": uid, "Name": "Guest"},
				})
				return
			}
			http.Error(w, "invalid", http.StatusUnauthorized)
		case "/Users", "/Users/Me":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/Users/Public":
			_ = json.NewEncoder(w).Encode([]map[string]string{{"Id": uid, "Name": "Alex"}})
		case "/Users/" + uid + "/Items":
			if !strings.Contains(authHdr, `Token="sess-tok-42"`) && !strings.Contains(authHdr, `Token="non-admin-key"`) && !strings.Contains(authHdr, `Token="sess-guest"`) {
				http.Error(w, "denied", http.StatusUnauthorized)
				return
			}
			if r.URL.Query().Get("Limit") == "0" {
				_ = json.NewEncoder(w).Encode(map[string]any{"TotalRecordCount": 1})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalRecordCount": 1,
				"Items": []map[string]any{{
					"Id":        "jf-cover-1",
					"Name":      "Password Auth Movie",
					"Path":      "/media/DEMO-303.mkv",
					"ImageTags": map[string]string{"Primary": "tag-1"},
					"UserData":  map[string]any{"IsFavorite": true},
				}},
			})
		case "/Items/jf-cover-1/Images/Primary":
			if strings.Contains(authHdr, `Token="sess-tok-42"`) && r.Header.Get("X-Emby-Token") == "sess-tok-42" {
				sawCoverToken.Store(true)
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(coverPNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Wrong password returns ErrJellyfinInvalidCredentials.
	if _, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Alex", Password: "wrong", UsePassword: true, Client: srv.Client()}); !errors.Is(err, ErrJellyfinInvalidCredentials) {
		t.Fatalf("expected ErrJellyfinInvalidCredentials, got %v", err)
	}
	// Empty password works when UsePassword=true.
	if js, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Guest", Password: "", UsePassword: true, Client: srv.Client()}); err != nil || js.UserID != uid {
		t.Fatalf("empty password sign-in = %+v err=%v", js, err)
	}
	// Valid password returns AccessToken in Go (omitted from JSON).
	js, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Alex", Password: "pw-123", UsePassword: true, Client: srv.Client()})
	if err != nil || js.AccessToken != "sess-tok-42" || js.UserID != uid {
		t.Fatalf("password TestJellyfin = %+v err=%v", js, err)
	}
	rawJSON, _ := json.Marshal(js)
	if strings.Contains(string(rawJSON), "sess-tok-42") {
		t.Fatalf("JellyfinStatus JSON leaked AccessToken: %s", rawJSON)
	}
	if !sawMediaBrowserHdr.Load() {
		t.Fatal("expected MediaBrowser Authorization header")
	}

	// Apply with JellyfinUsePassword reuses the session token for cover downloads too.
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	libDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(libDir, "DEMO-303.mkv"), []byte("synthetic"), 0o600)
	lib, _ := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "DEMO-303")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "DEMO-303", Source: storage.SourceImport})
	ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, CutKind: identity.CutStandard, Label: "Standard", DurationMs: 60 * 60_000, PartCount: 1})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: libDir, RelPath: "DEMO-303.mkv", SizeBytes: 9, Available: true})

	beforeAuth := authCalls.Load()
	rep, _, err := Apply(ctx, st, Request{
		TargetLibraryID:     lib.LibraryID,
		JellyfinURL:         srv.URL,
		JellyfinUserID:      "Alex",
		JellyfinPassword:    "pw-123",
		JellyfinUsePassword: true,
		JellyfinOptions:     &SourceImportOptions{Covers: true, Favorites: true},
	})
	if err != nil || rep.CoversCopied != 1 || !sawCoverToken.Load() {
		t.Fatalf("password Apply = %+v err=%v sawCoverToken=%v", rep, err, sawCoverToken.Load())
	}
	if authCalls.Load()-beforeAuth != 1 {
		t.Fatalf("expected 1 AuthenticateByName call during Apply, got %d", authCalls.Load()-beforeAuth)
	}

	// API key mode: /Users and /Users/Me return 403, /Users/Public resolves visible user.
	if jsPub, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv.URL, UserID: "Alex", Token: "non-admin-key", Client: srv.Client()}); err != nil || jsPub.UserID != uid {
		t.Fatalf("public fallback TestJellyfin = %+v err=%v", jsPub, err)
	}

	// API key mode: 401 on /Users and /Users/Me with no /Users/Public returns ErrJellyfinAccessDenied (not lookup denied).
	srv401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Users" || r.URL.Path == "/Users/Me" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv401.Close()
	if _, err := TestJellyfin(ctx, JellyfinOptions{ServerURL: srv401.URL, UserID: "Alex", Token: "bad-key", Client: srv401.Client()}); !errors.Is(err, ErrJellyfinAccessDenied) {
		t.Fatalf("expected ErrJellyfinAccessDenied for 401/401, got %v", err)
	}
}

func TestJellyfinFailureDoesNotBlockPeachImport(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	libDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(libDir, "MOMO-104.mkv"), []byte("synthetic"), 0o600)
	lib, _ := st.CreateLibrary(ctx, storage.Library{Name: "Main", Roots: []string{libDir}, Mode: storage.ModeIndexOnly})
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-104")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "MOMO-104", Source: storage.SourceImport})
	ed, _ := st.AddEdition(ctx, identity.Edition{MediaID: mid, CutKind: identity.CutStandard, Label: "Standard", DurationMs: 7080_000, PartCount: 1})
	_, _ = st.AddMediaFile(ctx, identity.MediaFile{MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID, RootPath: libDir, RelPath: "MOMO-104.mkv", SizeBytes: 9, DurationMs: 7080_000, Available: true})

	peachDB := buildSyntheticPeachDB(t, t.TempDir())
	srvFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer srvFail.Close()

	req := Request{
		TargetLibraryID:     lib.LibraryID,
		PeachDataPath:       peachDB,
		JellyfinURL:         srvFail.URL,
		JellyfinUserID:      "Alex",
		JellyfinPassword:    "wrong",
		JellyfinUsePassword: true,
		PeachOptions:        &SourceImportOptions{Metadata: true, Favorites: true},
		JellyfinOptions:     &SourceImportOptions{Favorites: true},
	}

	prev, err := Preview(ctx, st, req)
	if err != nil {
		t.Fatalf("Preview with failing Jellyfin must not fail Peach: %v", err)
	}
	if !prev.JellyfinSkipped || prev.JellyfinErrorCode != ErrJellyfinInvalidCredentials.Code || prev.PeachCount == 0 || prev.MatchedCount != 1 {
		t.Fatalf("unexpected preview report: %+v", prev)
	}

	rep, _, err := Apply(ctx, st, req)
	if err != nil || !rep.JellyfinSkipped {
		t.Fatalf("Apply with failing Jellyfin = %+v err=%v", rep, err)
	}
	w, _ := st.GetWork(ctx, mid)
	if w.Title != "Summer Harbor Walk" {
		t.Fatalf("expected Peach title imported despite Jellyfin failure, got %q", w.Title)
	}

	// Jellyfin-only Preview must still return the error.
	req.PeachDataPath = ""
	if _, err := Preview(ctx, st, req); err == nil {
		t.Fatal("expected Jellyfin-only Preview to return error")
	}
}
