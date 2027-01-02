package gui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/streaming"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// frozenEngine holds one decoded picture indefinitely without reporting a playback failure.
type frozenEngine struct{ position time.Duration }

// SetWake ignores callbacks because a frozen engine never produces new frames.
func (*frozenEngine) SetWake(func()) {}

// Frame returns a synthetic opaque pixel.
func (*frozenEngine) Frame(time.Time) (ui.VideoPicture, bool, bool) {
	return video.PictureBGRA([]byte{0, 0, 0, 255}, 4, 1, 1), true, true
}

// Interval leaves the application clock responsible for waking the view.
func (*frozenEngine) Interval() time.Duration { return 0 }

// State simulates a backend that remains ready through a stalled response.
func (*frozenEngine) State() (ui.VideoState, error) { return ui.VideoReady, nil }

// Size reports the synthetic frame size.
func (*frozenEngine) Size() (int, int) { return 1, 1 }

// Duration supplies an end point beyond the stalled position.
func (*frozenEngine) Duration() time.Duration { return time.Minute }

// Position returns the last decoded time.
func (p *frozenEngine) Position() time.Duration { return p.position }

// Seek lands at an explicit target.
func (p *frozenEngine) Seek(d time.Duration) { p.position = d }

// Play leaves the simulated decoder stalled.
func (*frozenEngine) Play() {}

// Pause leaves the current picture available.
func (*frozenEngine) Pause() {}

// SetLoop ignores repeat requests.
func (*frozenEngine) SetLoop(bool) {}

// SetRate ignores rate changes.
func (*frozenEngine) SetRate(float64) {}

// SetVolume ignores gain for the silent fixture.
func (*frozenEngine) SetVolume(float64) {}

// SetMuted ignores mute for the silent fixture.
func (*frozenEngine) SetMuted(bool) {}

// Close releases the synthetic engine.
func (*frozenEngine) Close() error { return nil }

// TestSilentDesktopStall checks that an active remote player can recover without a decoder error or buffering flag.
func TestSilentDesktopStall(t *testing.T) {
	a, n := newTestApp(t, false)
	a.prefs.SkippedSetup = true
	a.page = pagePlayer
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	peer := seedPairedPeerForUI(t, n, "Fixture", "127.0.0.1:41321", "test", storage.DeviceKindDesktop)
	a.playerActive = &resolver.Candidate{MediaID: a.playerMediaID, EditionID: a.playerEdID, FileID: identity.NewFileID(), NodeID: peer.NodeID, Mode: resolver.ModeDirectPlay, AuthorizedPlay: true, Online: true, DurationMs: 60000}
	a.playerStream = "http://127.0.0.1:41234/stream/fixture"
	engine := &frozenEngine{position: 7 * time.Second}
	player := ui.NewEngineVideoPlayer(engine)
	a.videoPlayer = player
	var jobs []func()
	a.async = func(f func()) { jobs = append(jobs, f) }
	w := ui.NewTester(a.view, 1050, 720)
	defer w.Close()
	w.Frame()
	player.Pause()
	w.Advance(6 * time.Second)
	w.SetWindowHidden(true)
	player.Play()
	w.Advance(6 * time.Second)
	w.SetWindowHidden(false)
	w.Frame()
	if len(jobs) != 0 {
		t.Fatal("paused or hidden player tried to reconnect")
	}
	for i := range 4 {
		engine.position += time.Second
		w.Advance(time.Second)
		if len(jobs) != 0 {
			t.Fatalf("healthy player reconnected on tick %d", i)
		}
	}
	w.Advance(3 * time.Second)
	w.Frame()
	if len(jobs) != 1 {
		t.Fatalf("silent stall queued %d loads, want one", len(jobs))
	}
	w.Advance(6 * time.Second)
	if len(jobs) != 1 {
		t.Fatal("overlapping retries")
	}
	a.closeVideoPlayer()
	jobs[0]()
	if a.videoPlayer != nil || n.StreamManager().TicketCount() != 0 {
		t.Fatal("cancelled retry revived a closed player")
	}
}

// TestSilentMobileStall checks bounded retries, explicit pauses, reverse seeks and recovery from the selected part.
func TestSilentMobileStall(t *testing.T) {
	a, n := newTestApp(t, false)
	peer := seedPairedPeerForUI(t, n, "Fixture", "127.0.0.1:41321", "test", storage.DeviceKindDesktop)
	ms := a.ensureMobile()
	now := time.Unix(100, 0)
	ms.nowFn = func() time.Time { return now }
	exo := &recoveryExoMock{}
	ms.exo = exo
	cand := resolver.Candidate{MediaID: identity.NewLocalMediaID(), EditionID: identity.NewEditionID(), FileID: identity.NewFileID(), NodeID: peer.NodeID, PartNumber: 2, Mode: resolver.ModeDirectPlay, AuthorizedPlay: true, Online: true, DurationMs: 60000}
	a.startMobilePlaybackAt(cand, 0)
	tick := func(playing bool, pos int64) {
		a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: playing, PositionMs: pos, DurationMs: 60000})
	}
	tick(true, 20000)
	tick(false, 20000)
	now = now.Add(10 * time.Second)
	tick(false, 20000)
	a.mobileSeekTo(7000)
	tick(true, 7000)
	if len(exo.loadURLs) != 1 {
		t.Fatal("retried a pause or seek")
	}
	for range 12 {
		now = now.Add(250 * time.Millisecond)
		tick(true, 7000)
	}
	if !slices.Equal(exo.loadPosMs, []int64{0, 7000}) {
		t.Fatalf("stalled player reopened at %v", exo.loadPosMs)
	}
	for range 40 {
		now = now.Add(250 * time.Millisecond)
		tick(true, 7000)
	}
	if len(exo.loadURLs) != 2 || ms.playErr == "" && ms.playState.Error == "" {
		t.Fatal("a second stall must offer Retry without looping")
	}
}

// TestRecoveryAfterSustainedPlayback allows a separate interruption after a healthy interval.
func TestRecoveryAfterSustainedPlayback(t *testing.T) {
	a, n := newTestApp(t, false)
	peer := seedPairedPeerForUI(t, n, "Source", "127.0.0.1:41321", "test", storage.DeviceKindDesktop)
	ms := a.ensureMobile()
	now := time.Unix(100, 0)
	ms.nowFn = func() time.Time { return now }
	exo := &recoveryExoMock{}
	ms.exo = exo
	cand := resolver.Candidate{MediaID: identity.NewLocalMediaID(), EditionID: identity.NewEditionID(), FileID: identity.NewFileID(), NodeID: peer.NodeID, Mode: resolver.ModeDirectPlay, Online: true, AuthorizedPlay: true, DurationMs: 120000}
	a.startMobilePlaybackAt(cand, 0)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Error: "first", PositionMs: 2000})
	for i := range 42 {
		now = now.Add(time.Second)
		a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: int64(i+2) * 1000})
	}
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Error: "later"})
	if !slices.Equal(exo.loadPosMs, []int64{0, 2000, 43000}) {
		t.Fatalf("independent interruption not recovered: %v", exo.loadPosMs)
	}
}

// TestStaleRecoveryDelivery rejects a replacement arriving after lock, suspension or unpairing.
func TestStaleRecoveryDelivery(t *testing.T) {
	for _, event := range []string{"lock", "background", "unpair"} {
		t.Run(event, func(t *testing.T) {
			a, n := newTestApp(t, false)
			peer := seedPairedPeerForUI(t, n, "Source", "127.0.0.1:41321", "test", storage.DeviceKindDesktop)
			ms := a.ensureMobile()
			exo := &recoveryExoMock{}
			ms.exo = exo
			cand := resolver.Candidate{MediaID: identity.NewLocalMediaID(), EditionID: identity.NewEditionID(), FileID: identity.NewFileID(), NodeID: peer.NodeID, Mode: resolver.ModeDirectPlay, Online: true, AuthorizedPlay: true, DurationMs: 60000}
			a.startMobilePlaybackAt(cand, 0)
			var callbacks []func()
			a.later = func(f func()) { callbacks = append(callbacks, f) }
			a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Error: "test"})
			if len(callbacks) == 0 {
				t.Fatal("expected a pending retry")
			}
			switch event {
			case "lock":
				a.enterLock()
				a.locked = false
			case "background":
				a.onMobileBackground()
				ms.background = false
			case "unpair":
				a.stopPeerPlayback(peer.NodeID)
			}
			for _, deliver := range callbacks {
				deliver()
			}
			if len(exo.loadURLs) != 1 || n.StreamManager().TicketCount() != 0 {
				t.Fatalf("late playback delivery after %s", event)
			}
		})
	}
}

// TestBackDuringPlaybackLoad checks that closing a player before delivery also
// releases the undelivered ticket without affecting another session on the node.
func TestBackDuringPlaybackLoad(t *testing.T) {
	for _, platform := range []string{"desktop", "mobile"} {
		t.Run(platform, func(t *testing.T) {
			a, n := newTestApp(t, false)
			a.unsub()
			a.unsub = nil
			root := t.TempDir()
			lib, err := n.CreateLibrary(t.Context(), core.CreateLibraryInput{Name: "Fixture", Roots: []string{root}})
			if err != nil {
				t.Fatal(err)
			}
			const filename = "TEST-777.mp4"
			if err := os.WriteFile(filepath.Join(root, filename), []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			work, ed, file, err := n.RegisterWork(t.Context(), core.RegisterWorkInput{
				RootPath: root, RelPath: filename, RawCode: filename, LibraryID: lib.LibraryID, DurationMs: 90000,
			})
			if err != nil {
				t.Fatal(err)
			}
			mgr := n.StreamManager()
			other := mgr.Issue(streaming.Ticket{IsLocal: true, FileID: file.FileID}, time.Hour)
			candidate := resolver.Candidate{MediaID: work.MediaID, EditionID: ed.EditionID, FileID: file.FileID, IsLocal: true, Mode: resolver.ModeDirectStream}
			var callbacks []func()
			a.later = func(fn func()) { callbacks = append(callbacks, fn) }
			player := &recoveryExoMock{}
			if platform == "desktop" {
				a.playerMediaID, a.playerEdID = work.MediaID, ed.EditionID
				a.startCandidateSessionAt(candidate, 0)
			} else {
				a.ensureMobile().exo = player
				a.startMobilePlaybackAt(candidate, 0)
			}
			if len(callbacks) == 0 || mgr.TicketCount() != 2 {
				t.Fatalf("expected one queued player and two tickets, got %d callbacks and %d tickets", len(callbacks), mgr.TicketCount())
			}
			a.closeVideoPlayer()
			a.closeMobileExo()
			for _, deliver := range callbacks {
				deliver()
			}
			if len(player.loadURLs) != 0 || a.videoPlayer != nil || mgr.TicketCount() != 1 {
				t.Fatalf("late player loads %d, tickets left %d", len(player.loadURLs), mgr.TicketCount())
			}
			mgr.Revoke(other)
			if mgr.TicketCount() != 0 {
				t.Fatal("closing one player revoked a different session")
			}
		})
	}
}

// TestPausedPipeSeek checks that reopening a time-offset stream preserves the user's pause.
func TestPausedPipeSeek(t *testing.T) {
	cand := &resolver.Candidate{Mode: resolver.ModeLiveTranscode, DurationMs: 60000}
	t.Run("mobile", func(t *testing.T) {
		a, _ := newTestApp(t, false)
		ms := a.ensureMobile()
		exo := &recoveryExoMock{}
		ms.exo, ms.playing, ms.activeCand = exo, true, cand
		ms.baseStreamURL = "http://127.0.0.1:41234/stream/fixture"
		a.mobileSeekTo(7000)
		if exo.pauses != 1 || !slices.Equal(exo.loadURLs, []string{ms.baseStreamURL + "?startMs=7000"}) {
			t.Fatal("seeking resumed a paused mobile stream")
		}
	})
	t.Run("desktop", func(t *testing.T) {
		a, _ := newTestApp(t, false)
		srv := httptest.NewServer(http.NotFoundHandler())
		defer srv.Close()
		vp, err := video.OpenURL(srv.URL)
		if errors.Is(err, video.ErrUnsupported) {
			t.Skip("native media framework unavailable")
		}
		if err != nil {
			t.Fatal(err)
		}
		a.playerActive, a.videoPlayer = cand, vp
		defer a.closeVideoPlayer()
		a.getPlayerState().baseStreamURL = srv.URL
		vp.Pause()
		a.seekDesktopPlayer(vp, 7*time.Second, false)
		if a.videoPlayer == vp || a.videoPlayer.Playing() || a.playerStream != srv.URL+"?startMs=7000" {
			t.Fatal("seeking resumed a paused desktop stream")
		}
	})
}

// TestMobileSeekDelivery protects the last explicit target against delayed
// positions arriving on the same Media3 subscription, including a seek to zero.
func TestMobileSeekDelivery(t *testing.T) {
	for _, tc := range []struct {
		name          string
		target, stale int64
	}{
		{"resume", 48000, 2200},
		{"backward", 17000, 80000},
		{"restart", 0, 80000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newTestApp(t, false)
			ms := a.ensureMobile()
			exo := &recoveryExoMock{}
			ms.exo, ms.playing = exo, true
			ms.playState.DurationMs = 120000
			a.mobileSeekTo(80000)
			a.mobileSeekTo(tc.target)
			a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: tc.stale, DurationMs: 120000})
			if got := ms.playState.PositionMs; got != tc.target {
				t.Errorf("late player update replaced target %d with %d", tc.target, got)
			}
			a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: tc.target + 250, DurationMs: 120000})
			if ms.playState.PositionMs != tc.target+250 || !slices.Equal(exo.seeks, []int64{80000, tc.target}) {
				t.Fatal("correct player update was ignored or the seek was repeated")
			}
		})
	}
}

// TestMobileFailoverAtStart keeps an explicit restart separate from a request
// to look up stored progress when the active source disappears.
func TestMobileFailoverAtStart(t *testing.T) {
	a, n := newTestApp(t, false)
	ctx := t.Context()
	root := t.TempDir()
	lib, err := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Fixture", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	const name = "TEST-992.mp4"
	if err := os.WriteFile(filepath.Join(root, name), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	work, ed, file, err := n.RegisterWork(ctx, core.RegisterWorkInput{LibraryID: lib.LibraryID, RootPath: root, RelPath: name, RawCode: name, DurationMs: 120000, VideoCodec: "h264", Container: "mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.UpdateEditionProgress(ctx, work.MediaID, ed.EditionID, 60000, 120000, false); err != nil {
		t.Fatal(err)
	}
	ms := a.ensureMobile()
	exo := &recoveryExoMock{}
	ms.exo = exo
	local := resolver.Candidate{MediaID: work.MediaID, EditionID: ed.EditionID, FileID: file.FileID, IsLocal: true, AuthorizedPlay: true, Online: true, DurationMs: 120000, Mode: resolver.ModeDirectPlay, VideoCodec: "h264", Container: "mp4"}
	failed := local
	failed.IsLocal, failed.NodeID = false, identity.NewNodeID()
	ms.sources = []resolver.Candidate{local}
	if !a.tryMobileFailover(failed, 0) || !slices.Equal(exo.loadPosMs, []int64{0}) {
		t.Fatalf("restart inherited old progress from another load: %v", exo.loadPosMs)
	}
}

// TestMobileBackAfterStreamError protects the last confirmed position when a
// disconnected transcode reports zero and the duration of only its remaining tail.
func TestMobileBackAfterStreamError(t *testing.T) {
	a, n := newTestApp(t, false)
	ms := a.ensureMobile()
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	ms.activeCand = &resolver.Candidate{MediaID: a.playerMediaID, EditionID: a.playerEdID, DurationMs: 120000, Mode: resolver.ModeLiveTranscode}
	ms.playing, ms.autoRetriedCurrent = true, true
	ms.streamOffsetMs = 60000
	ms.lastSaveAt = ms.now()
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, PositionMs: 15000, DurationMs: 60000})
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Error: "interrupted", DurationMs: 60000})
	a.mobileBack()
	a.closeMobileExo()
	progress, err := n.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || progress.PositionMs != 75000 || progress.DurationMs != 120000 || progress.Completed {
		t.Fatalf("stream error changed the saved position: %+v, %v", progress, err)
	}
}

// TestPlayerFallbackStaysOnSegment prevents a disconnect from changing the
// episode, segment or cut underneath an existing playback position.
func TestPlayerFallbackStaysOnSegment(t *testing.T) {
	active := resolver.Candidate{MediaID: identity.NewLocalMediaID(), EditionID: identity.NewEditionID(), NodeID: identity.NewNodeID(), PartNumber: 2, CutKind: identity.CutStandard, DurationMs: 60000, Online: true, AuthorizedPlay: true, Mode: resolver.ModeDirectPlay}
	for _, tc := range []struct {
		name string
		part int
		cut  string
		want bool
	}{
		{"alternate", 2, identity.CutStandard, true},
		{"earlier part", 1, identity.CutStandard, false},
		{"later part", 3, identity.CutStandard, false},
		{"other cut", 2, identity.CutDirectorsCut, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newTestApp(t, false)
			a.async = func(func()) {}
			next := active
			next.PartNumber, next.NodeID = tc.part, identity.NewNodeID()
			if tc.cut != active.CutKind {
				next.CutKind, next.EditionID = tc.cut, identity.NewEditionID()
			}
			a.playerSources = []resolver.Candidate{active, next}
			a.ensureMobile().sources = a.playerSources
			if got := a.tryDesktopFailover(active, 40000); got != tc.want {
				t.Errorf("desktop selected alternative = %v, want %v", got, tc.want)
			}
			if got := a.tryMobileFailover(active, 40000); got != tc.want {
				t.Errorf("mobile selected alternative = %v, want %v", got, tc.want)
			}
		})
	}
}
