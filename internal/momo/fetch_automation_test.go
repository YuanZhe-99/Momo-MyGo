package momo

import (
	"context"
	. "github.com/YuanZhe-99/MyGo-MediaCore/core"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

type stubFetchProvider struct {
	id    string
	calls atomic.Int32
	fn    func(ctx context.Context, q fetch.LookupQuery) (fetch.Candidate, error)
}

func (p *stubFetchProvider) ID() string                    { return p.id }
func (p *stubFetchProvider) Version() string               { return "1" }
func (p *stubFetchProvider) SupportsNamespace(string) bool { return true }
func (p *stubFetchProvider) Lookup(ctx context.Context, q fetch.LookupQuery) (fetch.Candidate, error) {
	p.calls.Add(1)
	return p.fn(ctx, q)
}

func TestBackgroundAutoFetchSpeedAndChallengePauseResume(t *testing.T) {
	ctx := context.Background()
	var clockMu sync.Mutex
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	dir := t.TempDir()
	node, err := Open(ctx, dir, clock)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })

	// 1. Device fetch settings persist and update FetchEngine speed profile.
	fast := config.FetchSpeedFast
	bgOff := false
	cfg, err := node.UpdateDeviceFetchSettings(DeviceFetchSettings{Speed: &fast, BackgroundEnabled: &bgOff})
	if err != nil {
		t.Fatalf("UpdateDeviceFetchSettings: %v", err)
	}
	if cfg.EffectiveFetchSpeed() != config.FetchSpeedFast || cfg.EffectiveFetchBackgroundEnabled() {
		t.Fatalf("unexpected saved cfg: %+v", cfg)
	}
	if node.FetchEngine().SpeedProfile() != fetch.SpeedFast || node.FetchEngine().Concurrency() != 2 {
		t.Fatalf("engine speed not updated: profile=%q con=%d", node.FetchEngine().SpeedProfile(), node.FetchEngine().Concurrency())
	}

	lib, err := node.CreateLibrary(ctx, CreateLibraryInput{Name: "Main", Roots: []string{t.TempDir()}, Mode: storage.ModeIndexOnly})
	if err != nil {
		t.Fatal(err)
	}
	// Register one incomplete work and one complete work.
	wMiss, _, _, err := node.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "MOMO-101.mp4", RelPath: "MOMO-101.mp4", RootPath: lib.Roots[0], Title: "MOMO-101"})
	if err != nil {
		t.Fatal(err)
	}
	wDone, _, _, err := node.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "MOMO-102.mp4", RelPath: "MOMO-102.mp4", RootPath: lib.Roots[0], Title: "Complete"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = node.Store().UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: wDone.MediaID, Namespace: wDone.Namespace, Code: wDone.Code,
		Title: "Complete", StudioName: "Kaze", ReleaseDate: "2026-01-01", CoverAsset: "cov.jpg",
		Performers: []string{"Hana"}, Source: storage.SourceUser,
	})

	prov := &stubFetchProvider{
		id: "custom",
		fn: func(_ context.Context, q fetch.LookupQuery) (fetch.Candidate, error) {
			return fetch.Candidate{ProviderID: "custom", Title: "Fetched " + q.Code, Studio: "Kaze", ReleaseDate: "2026-02-02", Performers: []string{"Hana"}}, nil
		},
	}
	node.FetchEngine().Register(prov)
	_ = node.Store().UpdateFetchProvider(ctx, "custom", true, 10, "ready", 5, "")
	lib.AutoFetch = true
	if _, err := node.UpdateLibrarySettings(ctx, lib); err != nil {
		t.Fatal(err)
	}

	// Background disabled -> cycle must not fire.
	node.RunBackgroundFetchCycle(ctx)
	time.Sleep(50 * time.Millisecond)
	if prov.calls.Load() != 0 {
		t.Fatalf("expected 0 background calls when BackgroundEnabled=false, got %d", prov.calls.Load())
	}

	// Enable background fetch -> only the incomplete work is fetched.
	bgOn := true
	if _, err := node.UpdateDeviceFetchSettings(DeviceFetchSettings{BackgroundEnabled: &bgOn}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if prov.calls.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if prov.calls.Load() != 1 {
		t.Fatalf("expected 1 background fetch call for incomplete work, got %d", prov.calls.Load())
	}
	det, _ := node.GetWorkDetail(ctx, wMiss.MediaID)
	if det.Work.StudioID == "" {
		// Wait briefly for UpsertWork commit.
		time.Sleep(80 * time.Millisecond)
		det, _ = node.GetWorkDetail(ctx, wMiss.MediaID)
	}
	if det.Relations.StudioName != "Kaze" {
		t.Fatalf("expected fetched studio Kaze, got %+v", det.Relations)
	}

	// 2. Auto-pause when the only enabled online provider returns a challenge, then resume via ResolveFetchChallenge.
	w3, _, _, _ := node.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "MOMO-103.mp4", RelPath: "MOMO-103.mp4", RootPath: lib.Roots[0], Title: "MOMO-103"})
	w4, _, _, _ := node.RegisterWork(ctx, RegisterWorkInput{LibraryID: lib.LibraryID, RawCode: "MOMO-104.mp4", RelPath: "MOMO-104.mp4", RootPath: lib.Roots[0], Title: "MOMO-104"})
	gentle := config.FetchSpeedGentle
	_, _ = node.UpdateDeviceFetchSettings(DeviceFetchSettings{Speed: &gentle})
	var blockedOnce atomic.Bool
	chalProv := &stubFetchProvider{
		id: "custom",
		fn: func(_ context.Context, q fetch.LookupQuery) (fetch.Candidate, error) {
			if q.Code == "MOMO-103" && !blockedOnce.Swap(true) {
				return fetch.Candidate{}, &fetch.ChallengeError{SiteID: "custom", URL: "https://example.invalid/verify", Status: 403, IsChallenge: true}
			}
			return fetch.Candidate{ProviderID: "custom", Studio: "Kaze"}, nil
		},
	}
	node.FetchEngine().Register(chalProv)
	_ = node.Store().UpdateFetchProvider(ctx, "custom", true, 10, "ready", 5, "")

	doneCh := make(chan error, 1)
	go func() {
		_, err := node.RunFetchIDsWithOptions(ctx, lib.LibraryID, []identity.MediaID{w3.MediaID, w4.MediaID}, fetch.FetchOptions{Mode: fetch.ModeFillMissing})
		doneCh <- err
	}()

	// Wait for pending challenge and verify-paused task.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(node.ListFetchChallenges()) == 1 {
			tasks, err := node.ListTasks(ctx, 100)
			if err != nil {
				t.Fatal(err)
			}
			vp := 0
			for _, task := range tasks {
				if task.Kind == "fetch" && task.Status == "paused" {
					vp++
				}
			}
			if vp == 1 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(node.ListFetchChallenges()) != 1 {
		t.Fatalf("expected 1 pending challenge, got %+v", node.ListFetchChallenges())
	}
	if err := node.ResolveFetchChallenge(ctx, "custom", ""); err != nil {
		t.Fatalf("ResolveFetchChallenge: %v", err)
	}
	if node.HasFetchCredential("custom") {
		t.Fatal("retry must not install a cookie on a JSON endpoint")
	}
	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("resumed fetch err: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for verify-paused fetch task to resume")
	}
	for _, mid := range []identity.MediaID{w3.MediaID, w4.MediaID} {
		detail, err := node.GetWorkDetail(ctx, mid)
		if err != nil || detail.Relations.StudioName != "Kaze" {
			t.Fatalf("incomplete resumed batch, studio=%q err=%v", detail.Relations.StudioName, err)
		}
	}

	// 3. ResolveReviewItem applies translated_title.
	rv, err := node.Store().UpsertReviewItem(ctx, storage.ReviewItem{
		MediaID: wDone.MediaID, LibraryID: lib.LibraryID, Kind: "fetch_conflict", Summary: "Providers disagree on translated_title",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := node.ResolveReviewItem(ctx, rv.ReviewID, map[string]string{"translated_title": "Translated Demo"}, false); err != nil {
		t.Fatalf("ResolveReviewItem: %v", err)
	}
	after, _ := node.GetWorkDetail(ctx, wDone.MediaID)
	if after.Work.TranslatedTitle != "Translated Demo" {
		t.Fatalf("TranslatedTitle = %q, want Translated Demo", after.Work.TranslatedTitle)
	}
}
