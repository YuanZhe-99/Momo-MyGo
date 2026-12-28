package gui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/streaming"
)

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
