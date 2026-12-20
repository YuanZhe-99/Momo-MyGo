package gui

import (
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

// lifecyclePlayer counts native bridge requests without requiring Android in a desktop test.
type lifecyclePlayer struct {
	androidhost.ExoPlayerView
	pauses int
	closes int
}

// Pause records each request sent to the native player.
func (p *lifecyclePlayer) Pause() { p.pauses++ }

// Close records release of the native view.
func (p *lifecyclePlayer) Close() error {
	p.closes++
	return nil
}

// TestMobileBackgroundAndBackFlushOnce checks progress persistence and native playback transitions.
func TestMobileBackgroundAndBackFlushOnce(t *testing.T) {
	a, node := newTestApp(t, false)
	ms := a.ensureMobile()
	player := &lifecyclePlayer{}
	ms.exo, ms.playing = player, true
	a.playerMediaID, a.playerEdID = identity.NewLocalMediaID(), identity.NewEditionID()
	ms.playState = androidhost.PlaybackUpdate{Playing: true, PositionMs: 32000, DurationMs: 96000}
	a.onMobileBackground()
	progress, err := node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || progress.PositionMs != 32000 || player.pauses != 1 || !ms.playing {
		t.Fatalf("background progress %+v, pauses %d, screen open %t: %v", progress, player.pauses, ms.playing, err)
	}
	ms.playState.PositionMs = 51000
	a.mobileBack()
	progress, err = node.Store().GetEditionProgress(t.Context(), a.playerEdID)
	if err != nil || progress.PositionMs != 51000 || player.pauses != 2 || ms.playing {
		t.Fatalf("exit progress %+v, pauses %d, screen open %t: %v", progress, player.pauses, ms.playing, err)
	}
	a.closeMobileExo()
	a.closeMobileExo()
	if player.closes != 1 {
		t.Fatalf("released the native view %d times", player.closes)
	}
}
