package gui

import (
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
)

const (
	// mobileAutoSaveInterval throttles local progress writes while playing.
	mobileAutoSaveInterval = 20 * time.Second
	// mobilePeerPushInterval throttles background peer userdata pushes while playing.
	mobilePeerPushInterval = 60 * time.Second
	// defaultMobileHUDHideDelay is the idle delay before the mobile player HUD
	// auto-hides during active playback.
	defaultMobileHUDHideDelay = 3 * time.Second
)

func (a *App) cancelMobileHUDTimer() {
	if a.mobile == nil {
		return
	}
	if a.mobile.hudHideCancel != nil {
		a.mobile.hudHideCancel()
		a.mobile.hudHideCancel = nil
	}
	a.mobile.hudHideGen++
}

func (a *App) scheduleMobileHUDHide() {
	a.cancelMobileHUDTimer()
	ms := a.mobile
	if ms == nil || !ms.playing || ms.hudHidden || ms.swipe.down || !ms.playState.Playing ||
		ms.modeOpen || ms.tracksOpen || ms.playErr != "" || ms.playState.Error != "" {
		return
	}
	gen := ms.hudHideGen
	var cancelled atomic.Bool
	fire := func() {
		if cancelled.Load() || (a.ctx != nil && a.ctx.Err() != nil) {
			return
		}
		a.laterQuiet(func() {
			if cancelled.Load() {
				return
			}
			cur := a.mobile
			if cur == nil || cur.hudHideGen != gen || !cur.playing ||
				cur.modeOpen || cur.tracksOpen || !cur.playState.Playing ||
				cur.playErr != "" || cur.playState.Error != "" {
				return
			}
			cur.hudHideCancel = nil
			if !cur.hudHidden {
				cur.hudHidden = true
				a.changed()
			}
		})
	}
	afterFn := ms.hudHideAfter
	if afterFn == nil {
		afterFn = func(d time.Duration, fn func()) func() {
			t := time.AfterFunc(d, fn)
			return func() { t.Stop() }
		}
	}
	stop := afterFn(defaultMobileHUDHideDelay, fire)
	ms.hudHideCancel = func() {
		cancelled.Store(true)
		if stop != nil {
			stop()
		}
	}
}

func (a *App) hideMobilePlayerHUD() {
	a.cancelMobileHUDTimer()
	if a.mobile == nil {
		return
	}
	a.mobile.hudHidden = true
	a.mobile.modeOpen = false
	a.mobile.tracksOpen = false
}

func (a *App) bumpMobilePlayerHUD() {
	if a.mobile == nil {
		return
	}
	a.mobile.hudHidden = false
	a.scheduleMobileHUDHide()
}

func (a *App) toggleMobilePlayerHUD() {
	ms := a.ensureMobile()
	if ms.hudHidden {
		a.bumpMobilePlayerHUD()
		return
	}
	if ms.playErr == "" && ms.playState.Error == "" {
		a.hideMobilePlayerHUD()
	}
}

func (a *App) setMobileOrientation(mode string, manual bool) {
	ms := a.ensureMobile()
	if mode != "landscape" && mode != "portrait" {
		mode = "auto"
	}
	ms.landscape = mode == "landscape"
	if manual {
		ms.orientLocked = true
	}
	if ms.host != nil && ms.lastOrient != mode {
		ms.lastOrient = mode
		ms.host.SetOrientation(mode)
	}
}

func (a *App) setMobileImmersive(enabled bool) {
	ms := a.ensureMobile()
	if ms.host != nil && ms.immersive != enabled {
		ms.immersive = enabled
		ms.host.SetImmersive(enabled)
	} else {
		ms.immersive = enabled
	}
}

// restoreMobileDisplay releases playback's screen, brightness and orientation overrides.
func (a *App) restoreMobileDisplay() {
	if a.mobile == nil {
		return
	}
	a.setPlaybackAwake(false)
	a.mobile.orientLocked = false
	a.cancelPlayerSwipe()
	a.restoreWindowBrightness()
	if a.mobile.landscape || (a.mobile.lastOrient != "" && a.mobile.lastOrient != "auto") {
		a.setMobileOrientation("auto", false)
	}
	if a.mobile.immersive {
		a.setMobileImmersive(false)
	}
}

// applyMobileVideoOrientation rotates the mobile player to match the video's
// aspect ratio (landscape when width > height, portrait when height > width)
// unless the user manually toggled orientation for the current video.
func (a *App) applyMobileVideoOrientation(w, h int) {
	ms := a.mobile
	if ms == nil || !ms.playing || ms.orientLocked || w <= 0 || h <= 0 {
		return
	}
	switch {
	case w > h:
		a.setMobileOrientation("landscape", false)
	case h > w:
		a.setMobileOrientation("portrait", false)
	default:
		a.setMobileOrientation("auto", false)
	}
}

// now returns the current instant from ms.nowFn (when injected by tests) or time.Now.
func (ms *mobileState) now() time.Time {
	if ms != nil && ms.nowFn != nil {
		return ms.nowFn()
	}
	return time.Now()
}

// ensureMobileExo lazily constructs the Android Media3 view once per app session.
func (a *App) ensureMobileExo() androidhost.ExoPlayerView {
	ms := a.ensureMobile()
	if ms.exo != nil {
		return ms.exo
	}
	v, err := androidhost.NewExoPlayerView()
	if err != nil || v == nil {
		return nil
	}
	ms.exo = v
	return v
}

// watchMobilePlayback binds queued native ticks to the load that produced them.
func (a *App) watchMobilePlayback() {
	ms := a.mobile
	state := a.getPlayerState()
	state.mobileWatch++
	watch := state.mobileWatch
	if ms.exoSub != nil {
		_ = ms.exoSub.Close()
	}
	v, gen := ms.exo, ms.loadGen
	ms.exoSub = v.WatchPlayback(func(upd androidhost.PlaybackUpdate) {
		a.later(func() {
			if state.mobileWatch == watch && ms.exo == v && ms.loadGen == gen && ms.playing && a.ctx.Err() == nil {
				a.handleMobilePlaybackUpdate(upd)
			}
		})
	})
}

// mobileWantsPlayback includes a buffering Media3 player with active play intent.
func mobileWantsPlayback(u androidhost.PlaybackUpdate) bool {
	return u.Playing || u.WaitingForMedia()
}

// handleMobilePlaybackUpdate applies a live ExoPlayer state tick on the UI
// thread, handles failover on playback error, and saves progress only when
// actively playing (every mobileAutoSaveInterval), transitioning to paused, or
// newly reaching completion (>= 95%). Paused steady-state ticks are skipped.
func (a *App) handleMobilePlaybackUpdate(upd androidhost.PlaybackUpdate) {
	ms := a.ensureMobile()
	prevPlaying := ms.wasPlaying
	prev := ms.playState
	load := &a.getPlayerState().mobile
	if ms.playErr != "" || load.cancel != nil {
		return
	}
	if ms.streamOffsetMs > 0 {
		upd.PositionMs += ms.streamOffsetMs
		if upd.BufferedMs > 0 {
			upd.BufferedMs += ms.streamOffsetMs
		}
	}
	if ms.activeCand != nil && ms.activeCand.DurationMs > 0 && (upd.DurationMs <= 0 || ms.streamOffsetMs > 0) {
		upd.DurationMs = ms.activeCand.DurationMs
	}
	active := ms.playing && ms.activeCand != nil && !ms.background && !a.locked && !a.screenLocked && !a.suspended && !a.quitting && a.ctx.Err() == nil
	wanted := mobileWantsPlayback(upd)
	bytes, interrupted, denied := load.playbackProgress(a.node)
	if !active || !wanted || ms.swipe.down || ms.activeCand.IsLocal {
		load.stall = playbackStall{}
	} else if load.stall.observe(ms.now(), upd.PositionMs, bytes, upd.BufferedMs, !upd.Playing && !prevPlaying && upd.PositionMs == ms.streamOffsetMs, isPipeTranscodeCandidate(ms.activeCand, ms.baseStreamURL), interrupted) {
		upd.Error = L.PlayerLoadError()
	} else if load.stall.sustained() {
		ms.autoRetriedCurrent = false
		ms.failedNodes = nil
	}
	if denied || upd.Error != "" {
		upd.Error = L.PlayerLoadError()
	}
	// A newly subscribed view can still publish the position before the latest
	// seek. Acknowledge the target in either direction, including an explicit 0.
	if !ms.pendingSeekAt.IsZero() {
		target := ms.pendingResumeMs
		if upd.Error == "" && (upd.PositionMs < target-1000 || upd.PositionMs > target+3000) {
			if !upd.Playing || !ms.playing || ms.background || a.locked || ms.now().Sub(ms.pendingSeekAt) < 3*time.Second {
				return
			}
			// A non-seekable decoder must not silently replace the user's position.
			upd.Error = L.PlayerLoadError()
		}
		if upd.Error != "" {
			upd.PositionMs = target
		}
		ms.pendingSeekAt, ms.pendingResumeMs = time.Time{}, 0
	} else if upd.Error != "" {
		// A decoder can report the start of the remaining stream on failure.
		upd.PositionMs = max(upd.PositionMs, ms.lastGoodPosMs)
	}
	if upd.Error == "" && upd.PositionMs > 0 {
		ms.lastGoodPosMs = upd.PositionMs
		ms.playErr = ""
	}
	ms.playState = upd
	ms.wasPlaying = upd.Playing
	a.setPlaybackAwake(ms.playing && !ms.background && upd.Playing && upd.Error == "" && ms.playErr == "")
	if ms.playing && upd.VideoWidth > 0 && upd.VideoHeight > 0 {
		a.applyMobileVideoOrientation(upd.VideoWidth, upd.VideoHeight)
	}
	if upd.Error != "" {
		a.cancelMobileHUDTimer()
		ms.hudHidden = false
	} else if !prevPlaying && upd.Playing && !ms.hudHidden {
		a.scheduleMobileHUDHide()
	} else if prevPlaying && !upd.Playing {
		a.cancelMobileHUDTimer()
	}
	if ms.seekSig != nil && upd.DurationMs > 0 {
		frac := float64(upd.PositionMs) / float64(upd.DurationMs)
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		ms.seekSig.Set(frac)
	}
	if active && upd.Error != "" {
		resumeAt := max(ms.lastGoodPosMs, upd.PositionMs)
		if !denied && !ms.activeCand.IsLocal && !ms.autoRetriedCurrent {
			ms.autoRetriedCurrent = true
			a.retryMobilePlaybackAt(resumeAt)
			return
		}
		if !denied && a.tryMobileFailover(*ms.activeCand, resumeAt) {
			return
		}
		ms.playErr = L.PlayerLoadError()
		ms.playState.Playing = false
		ms.loadGen++
		load.release(a.node)
		if ms.exo != nil {
			ms.exo.Pause()
		}
		return
	}
	if a.playerMediaID == "" || a.playerEdID == "" || upd.PositionMs <= 0 {
		return
	}
	completed := upd.DurationMs > 0 && float64(upd.PositionMs)/float64(upd.DurationMs) >= 0.95
	justPaused := prevPlaying && !wanted
	justCompleted := completed && (prev.DurationMs <= 0 || float64(prev.PositionMs)/float64(prev.DurationMs) < 0.95)
	if justPaused || justCompleted {
		a.mobileSaveProgressWithPush(a.playerMediaID, a.playerEdID, upd.PositionMs, upd.DurationMs, true)
		return
	}
	if upd.Playing && (ms.lastSaveAt.IsZero() || ms.now().Sub(ms.lastSaveAt) >= mobileAutoSaveInterval) {
		a.mobileSaveProgressWithPush(a.playerMediaID, a.playerEdID, upd.PositionMs, upd.DurationMs, false)
	}
}

// mobileSaveProgressNow queues the final mobile position before pause or teardown.
func (a *App) mobileSaveProgressNow() {
	if a.mobile == nil || a.playerMediaID == "" || a.playerEdID == "" {
		return
	}
	st := a.mobile.playState
	posMs := st.PositionMs
	if !a.mobile.pendingSeekAt.IsZero() {
		posMs = a.mobile.pendingResumeMs
	}
	if posMs <= 0 {
		return
	}
	durMs := st.DurationMs
	if durMs <= 0 && a.mobile.activeCand != nil {
		durMs = a.mobile.activeCand.DurationMs
	}
	a.mobileSaveProgressWithPush(a.playerMediaID, a.playerEdID, posMs, durMs, true)
}

// mobileSaveProgress persists edition progress via Node.UpdateEditionProgress
// with throttled peer pushes (at most every mobilePeerPushInterval).
func (a *App) mobileSaveProgress(mid identity.MediaID, edID identity.EditionID, posMs, durMs int64) {
	a.mobileSaveProgressWithPush(mid, edID, posMs, durMs, false)
}

// mobileSaveProgressWithPush throttles sampling on the UI thread. Only the
// writer records successful commits and peer acknowledgments.
func (a *App) mobileSaveProgressWithPush(mid identity.MediaID, edID identity.EditionID, posMs, durMs int64, forcePush bool) {
	if a.node == nil || mid == "" || edID == "" || posMs <= 0 {
		return
	}
	ms := a.ensureMobile()
	now := ms.now()
	completed := durMs > 0 && float64(posMs)/float64(durMs) >= 0.95
	w := a.playerWriter()
	push := !ms.background && (forcePush || (now.Sub(ms.lastPushAt) >= mobilePeerPushInterval && w.q.pushDue(now, mobilePeerPushInterval)))
	ms.lastSaveAt = now
	w.submit(progressSnapshot{mid: mid, ed: edID, pos: posMs, duration: durMs, completed: completed, gen: ms.loadGen, push: push, at: now})
}

// endMobilePlaybackLoad withdraws only this player's ticket after saving progress.
func (a *App) endMobilePlaybackLoad() {
	if ms := a.mobile; ms != nil {
		ms.loadGen++
		ms.activeURL, ms.baseStreamURL = "", ""
		ms.playState = androidhost.PlaybackUpdate{}
		ms.pendingSeekAt, ms.pendingResumeMs = time.Time{}, 0
		a.getPlayerState().mobile.release(a.node)
	}
}

// closeMobileExo commits the last position and releases Media3 resources at shutdown.
func (a *App) closeMobileExo() {
	if a.mobile == nil {
		return
	}
	a.cancelMobileHUDTimer()
	a.mobile.playing = false
	a.mobileSaveProgressNow()
	a.endMobilePlaybackLoad()
	a.restoreMobileDisplay()
	if a.mobile.exoSub != nil {
		_ = a.mobile.exoSub.Close()
		a.mobile.exoSub = nil
	}
	if a.mobile.exo != nil {
		_ = a.mobile.exo.Close()
		a.mobile.exo = nil
	}
}

func (a *App) startMobilePlayback(cand resolver.Candidate) {
	ms := a.ensureMobile()
	a.beginPlaybackLevels()
	ms.failedNodes = map[identity.NodeID]bool{}
	ms.autoRetriedCurrent = false
	ms.lastGoodPosMs = 0
	ms.pendingSeekAt, ms.pendingResumeMs = time.Time{}, 0
	ms.streamOffsetMs = 0
	ms.baseStreamURL = ""
	ms.tracksOpen = false
	ms.modeOpen = false
	ms.hudHidden = false
	ms.tracks = nil
	ms.orientLocked = false
	ms.playState = androidhost.PlaybackUpdate{}
	a.startMobilePlaybackAt(cand, -1)
}

func (a *App) startMobilePlaybackAt(cand resolver.Candidate, overrideResumeMs int64) {
	a.startMobilePlaybackInternal(cand, overrideResumeMs, false)
}

func (a *App) retryMobilePlayback() {
	ms := a.ensureMobile()
	resumeAt := max(ms.lastGoodPosMs, max(ms.pendingResumeMs, ms.playState.PositionMs))
	ms.failedNodes = map[identity.NodeID]bool{}
	ms.autoRetriedCurrent = true
	a.retryMobilePlaybackAt(resumeAt)
}

func (a *App) retryMobilePlaybackAt(resumeMs int64) {
	ms := a.ensureMobile()
	if ms.activeCand == nil {
		return
	}
	a.startMobilePlaybackInternal(*ms.activeCand, max(resumeMs, 0), true)
}

func (a *App) mobileSeekTo(targetMs int64) {
	ms := a.ensureMobile()
	// Until Load runs the reused native view still belongs to the previous media.
	if ms.exoSub != nil && ms.activeURL == "" {
		return
	}
	if targetMs < 0 {
		targetMs = 0
	}
	dur := ms.playState.DurationMs
	if dur <= 0 && ms.activeCand != nil {
		dur = ms.activeCand.DurationMs
	}
	if dur > 0 && targetMs > dur {
		targetMs = dur
	}
	ms.pendingSeekAt, ms.pendingResumeMs = time.Time{}, 0
	a.getPlayerState().mobile.stall = playbackStall{}
	ms.lastGoodPosMs = targetMs
	if ms.exo == nil {
		return
	}
	ms.playState.PositionMs = targetMs
	if ms.exoSub != nil {
		defer a.watchMobilePlayback()
	}
	if isPipeTranscodeCandidate(ms.activeCand, ms.baseStreamURL) {
		paused := !mobileWantsPlayback(ms.playState)
		ms.streamOffsetMs = targetMs
		ms.playErr = ""
		loadURL := withStreamStartMs(ms.baseStreamURL, targetMs)
		ms.activeURL = loadURL
		ms.exo.SetVolume(ms.volume)
		ms.exo.Load(loadURL, 0)
		if paused {
			ms.exo.Pause()
		}
		if a.playerMediaID != "" && a.playerEdID != "" && targetMs > 0 {
			a.mobileSaveProgressWithPush(a.playerMediaID, a.playerEdID, targetMs, dur, true)
		}
		return
	}
	ms.pendingSeekAt, ms.pendingResumeMs = ms.now(), targetMs
	ms.exo.SeekTo(targetMs)
	if a.playerMediaID != "" && a.playerEdID != "" && targetMs > 0 {
		a.mobileSaveProgressWithPush(a.playerMediaID, a.playerEdID, targetMs, dur, true)
	}
}

// startMobilePlaybackInternal checks the current grant on every load, including a bounded retry.
func (a *App) startMobilePlaybackInternal(cand resolver.Candidate, overrideResumeMs int64, retry bool) {
	ms := a.ensureMobile()
	if a.node == nil {
		return
	}
	reqEdID := a.selectedEd
	state := a.getPlayerState()
	ctx := state.mobile.begin(a.ctx)
	state.mobile.pendingPeer = cand.NodeID
	a.playerMediaID = cand.MediaID
	a.cancelPlayerSwipe()
	ms.loadGen++
	gen := ms.loadGen
	ms.activeURL = ""
	a.playerEdID = cand.EditionID
	cp := cand
	ms.activeCand = &cp
	ms.playing = true
	ms.playErr = ""
	ms.autoRetriedCurrent = retry
	ms.streamMode = "direct"
	switch cand.Mode {
	case resolver.ModeLiveTranscode:
		ms.streamMode = "720p"
		if cand.MaxHeight > 0 && cand.MaxHeight <= 480 {
			ms.streamMode = "480p"
		}
	case resolver.ModeDirectStream:
		ms.streamMode = "remux"
	}
	ms.hudHidden = false
	ms.wasPlaying = false
	a.cancelMobileHUDTimer()
	ms.playState = androidhost.PlaybackUpdate{PositionMs: max(overrideResumeMs, 0), DurationMs: cand.DurationMs}
	ms.pendingSeekAt, ms.pendingResumeMs = time.Time{}, 0
	ms.lastGoodPosMs = ms.playState.PositionMs
	now := ms.now()
	ms.lastSaveAt = now
	ms.lastPushAt = now
	a.setMobileImmersive(true)
	a.applyMobileVideoOrientation(cand.Width, cand.Height)
	a.changed()

	a.async(func() {
		resumeMs := state.progress.resume(cand, overrideResumeMs)
		sess, err := a.openPlaybackSession(ctx, cand, resumeMs)
		if resumeMs < 0 {
			resumeMs = 0
			targetEd := identity.Edition{
				EditionID:  cand.EditionID,
				MediaID:    cand.MediaID,
				Label:      cand.EditionLabel,
				CutKind:    cand.CutKind,
				DurationMs: cand.DurationMs,
			}
			if prog, pErr := a.node.ResolveEditionProgress(ctx, cand.MediaID, targetEd, reqEdID); pErr == nil && !prog.Completed && prog.PositionMs > 0 {
				resumeMs = prog.PositionMs
			}
		}
		a.later(func() {
			if !ms.playing || ms.loadGen != gen || ctx.Err() != nil || a.locked {
				if sess.TicketID != "" {
					a.node.StreamManager().Revoke(sess.TicketID)
				}
				return
			}
			state.mobile.release(a.node)
			if err != nil {
				a.setPlaybackAwake(false)
				if !a.tryMobileFailover(cand, resumeMs) {
					ms.playErr = uiErr(err)
				}
				return
			}
			baseURL := sess.StreamURL
			u := baseURL
			if u == "" && sess.LocalPath != "" {
				u = "file://" + sess.LocalPath
			}
			pipeMode := isPipeTranscodeCandidate(&cp, baseURL)
			loadStartMs := resumeMs
			ms.baseStreamURL = baseURL
			ms.lastGoodPosMs = max(resumeMs, 0)
			ms.playState.PositionMs = ms.lastGoodPosMs
			if pipeMode {
				ms.streamOffsetMs = max(resumeMs, 0)
				ms.pendingResumeMs = 0
				if resumeMs > 0 {
					u = withStreamStartMs(baseURL, resumeMs)
				}
				loadStartMs = 0
			} else {
				ms.streamOffsetMs = 0
				ms.pendingResumeMs = max(resumeMs, 0)
				if resumeMs > 0 {
					ms.pendingSeekAt = ms.now()
				}
			}
			ms.activeURL = u
			watch := ms.exo == nil || ms.exoSub != nil
			if u == "" {
				if sess.TicketID != "" {
					a.node.StreamManager().Revoke(sess.TicketID)
				}
				ms.playErr = L.PlayerLoadError()
				return
			}
			state.mobile.ticket = sess.TicketID
			if exo := a.ensureMobileExo(); exo != nil {
				exo.SetVolume(ms.volume)
				exo.Load(u, loadStartMs)
				if watch {
					a.watchMobilePlayback()
				}
				exo.SetVolume(ms.volume)
				if ms.background || a.locked {
					exo.Pause()
				}
			} else {
				state.mobile.release(a.node)
				ms.playErr = L.PlayerLoadError()
			}
		})
	})
}

// tryMobileFailover keeps reconnections within the current segment's timeline.
func (a *App) tryMobileFailover(failed resolver.Candidate, posMs int64) bool {
	ms := a.ensureMobile()
	if ms.failedNodes == nil {
		ms.failedNodes = map[identity.NodeID]bool{}
	}
	if ms.failedNodes[failed.NodeID] {
		return false
	}
	ms.failedNodes[failed.NodeID] = true
	var remaining []resolver.Candidate
	for _, c := range ms.sources {
		if !ms.failedNodes[c.NodeID] && canContinuePlayback(failed, c) {
			remaining = append(remaining, c)
		}
	}
	if len(remaining) == 0 {
		return false
	}
	ranked := resolver.ResolveCandidatesWithCaps(remaining, a.prefs.effectiveSourcePolicy(), false, ms.clientCaps())
	if len(ranked) == 0 {
		return false
	}
	a.startMobilePlaybackAt(ranked[0], posMs)
	return true
}

func (a *App) mobilePlayerScreen(mc mobileColors) {
	ms := a.ensureMobile()
	if ms.seekSig == nil {
		ms.seekSig = ui.NewSignal(0.0)
	}
	white := s.Hex("#FFFFFF")
	frost := s.RGBA(255, 255, 255, 0.14)
	scrimTop := s.RGBA(9, 10, 15, 0.72)
	scrimBot := s.RGBA(9, 10, 15, 0.84)

	// Full-bleed dark player stack: bleed past MyGo's root SafeArea() padding so
	// video, tap catcher, and translucent scrims extend across the entire
	// physical screen including the display cutout and hidden system bars.
	rootCtx := ui.Current()
	if ms.brightness > 0 && ms.host != nil && !ms.background {
		ms.host.SetWindowBrightness(ms.brightness)
	}
	ui.OnCleanup(func() { a.cancelPlayerSwipe(); a.restoreWindowBrightness() })
	ui.Box().Key("mob-player").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative), s.Background(mobilePlayerBg),
	).Children(func() {
		ui.Box().Key("mob-player-bleed").Style(
			s.Position(s.Absolute), s.Background(mobilePlayerBg),
			s.Dynamic(func() s.Attr {
				insets := rootCtx.SafeArea().Get()
				return s.Of(
					s.Top(-insets.Top), s.Right(-insets.Right),
					s.Bottom(-insets.Bottom), s.Left(-insets.Left),
				)
			}),
		).Children(func() {
			// Layer 1: Media3 ExoPlayer native surface. Once ms.exo is attached, the
			// key locks to {hasExo: true} so the native surface is never torn down on
			// ticks or metadata changes; while nil, the placeholder reacts to updates.
			type stageKey struct {
				hasExo   bool
				hasAV1HW bool
				nodeName string
				codec    string
				code     string
				title    string
				blur     bool
				lang     string
			}
			ui.Box().Key("mob-video-stage").Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Justify(s.Center), s.Align(s.Center), s.Background(mobilePlayerBg),
			).Children(func() {
				show(a, func() stageKey {
					if ms.exo != nil {
						return stageKey{hasExo: true}
					}
					var nodeName, codec, code, title string
					if ms.activeCand != nil {
						nodeName = ms.activeCand.NodeName
						codec = ms.activeCand.VideoCodec
					}
					if a.workDetail != nil {
						code = a.workDetail.Work.Code
						title = a.workDetail.Work.Title
					}
					return stageKey{
						hasExo:   false,
						hasAV1HW: ms.hasAV1Hardware(),
						nodeName: nodeName,
						codec:    codec,
						code:     code,
						title:    title,
						blur:     a.prefs.PrivacyBlur,
						lang:     a.effectiveLanguage(),
					}
				}, func(sk stageKey) {
					if sk.hasExo && ms.exo != nil {
						ui.NativeView(ms.exo).Key("mob-exo-native").Style(s.Width(s.Fill), s.Height(s.Fill))
						return
					}
					// Subtle dark theatrical stage before the native video attaches or in headless tests.
					ui.Column().Style(
						s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
						s.MarginTop(110), s.Padding(12, 20), s.Radius(14),
						s.Background(s.RGBA(255, 255, 255, 0.05)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
					).Children(func() {
						info := L.MobAV1SWFallback()
						if sk.hasAV1HW {
							info = L.MobAV1HWReady()
						}
						if sk.nodeName != "" {
							parts := []string{sk.nodeName}
							if cl := m3CodecLabel(sk.codec); cl != "" {
								parts = append(parts, cl)
							}
							parts = append(parts, info)
							info = strings.Join(parts, " · ")
						}
						ui.Text(info).Style(s.FontSize(11.5), s.TextColor(s.RGBA(255, 255, 255, 0.56)), s.TextAlign(s.Center))
					})
				})
			})

			// Layer 1b: Always-mounted transparent tap catcher sibling painted above
			// mob-video-stage so MyGo's Android SurfaceWindow includes the full stage
			// in NativeView `covers` even when the HUD is hidden (otherwise ExoPlayer's
			// PlayerView swallows taps and the HUD can never be shown again).
			ui.Box().Key("mob-pl-tap").Label(L.MobPlayerToggleControls()).Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			).OnPointer(func(ev ui.PointerEvent) {
				sz := rootCtx.Size().Peek()
				a.mobilePlayerPointer(ev, sz.Width, sz.Height)
			}).OnClick(a.act(func() {
				if !ms.swipe.moved {
					a.toggleMobilePlayerHUD()
				}
			}))

			// Layer 2: Reactive translucent HUD overlays.
			type hudKey struct {
				hidden      bool
				playing     bool
				posSec      int64
				durSec      int64
				err         string
				streamMode  string
				modeOpen    bool
				locked      bool
				tracksOpen  bool
				trackCount  int
				landscape   bool
				rateIdx     int
				blur        bool
				detailID    identity.MediaID
				detailCode  string
				detailTitle string
				candNode    identity.NodeID
				candFile    identity.FileID
				candCodec   string
				candHeight  int
				srcCount    int
				hasAV1HW    bool
				lang        string
				hasExo      bool
			}

			show(a, func() hudKey {
				errMsg := ms.playErr
				if errMsg == "" {
					errMsg = ms.playState.Error
				}
				var detID identity.MediaID
				var detCode, detTitle string
				if a.workDetail != nil {
					detID = a.workDetail.Work.MediaID
					detCode = a.workDetail.Work.Code
					detTitle = a.workDetail.Work.Title
				}
				var candNode identity.NodeID
				var candFile identity.FileID
				var candCodec string
				var candHeight int
				if ms.activeCand != nil {
					candNode = ms.activeCand.NodeID
					candFile = ms.activeCand.FileID
					candCodec = ms.activeCand.VideoCodec
					candHeight = ms.activeCand.Height
				}
				return hudKey{
					hidden:      ms.hudHidden,
					playing:     mobileWantsPlayback(ms.playState),
					posSec:      ms.playState.PositionMs / 500,
					durSec:      ms.playState.DurationMs / 1000,
					err:         errMsg,
					streamMode:  ms.streamMode,
					modeOpen:    ms.modeOpen,
					locked:      ms.lockControl,
					tracksOpen:  ms.tracksOpen,
					trackCount:  len(ms.tracks),
					landscape:   ms.landscape,
					rateIdx:     a.playerRateIdx,
					blur:        a.prefs.PrivacyBlur,
					detailID:    detID,
					detailCode:  detCode,
					detailTitle: detTitle,
					candNode:    candNode,
					candFile:    candFile,
					candCodec:   candCodec,
					candHeight:  candHeight,
					srcCount:    len(ms.sources),
					hasAV1HW:    ms.hasAV1Hardware(),
					lang:        a.effectiveLanguage(),
					hasExo:      ms.exo != nil,
				}
			}, func(hk hudKey) {
				if ms.hudHidden && ms.playErr == "" && ms.playState.Error == "" {
					return
				}

				// Top bar: back button, work title/edition, and live delivery badge.
				if !ms.lockControl {
					ui.Row().Key("mob-pl-top").Style(
						s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
						s.Align(s.Center), s.Gap(10), s.Background(scrimTop),
						s.Dynamic(func() s.Attr {
							insets := rootCtx.SafeArea().Get()
							return s.Padding(12+insets.Top, 16+insets.Right, 12, 16+insets.Left)
						}),
					).OnClick(a.act(func() {
						a.bumpMobilePlayerHUD()
					})).Children(func() {
						m3IconBtn("mob-pl-back", icArrowLeft, L.ActionBack(), white, frost).OnClick(a.mobileBack)
						heading := L.PlayerTitle()
						sub := ""
						if a.workDetail != nil {
							rawCode := strings.TrimSpace(a.workDetail.Work.Code)
							rawTitle := strings.TrimSpace(a.workDetail.Work.Title)
							if rawCode != "" {
								heading = rawCode
								if !a.prefs.PrivacyBlur && rawTitle != "" && rawTitle != rawCode {
									sub = rawTitle
								}
							} else if a.prefs.PrivacyBlur {
								heading = L.PrivacyHiddenTitle()
							} else {
								heading = displayTitle(rawTitle, "", L.PlayerTitle())
							}
						}
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(heading).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(white), s.SingleLine(true), s.Ellipsis("…"))
							if sub != "" {
								ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.SingleLine(true), s.Ellipsis("…"))
							}
						})
						badge := L.MobDirectPlay()
						dotCol := s.Hex("#4ADE80")
						switch ms.streamMode {
						case "remux":
							badge = L.MobDirectStream()
						case "720p":
							badge = L.MobLive720p()
							dotCol = s.Hex("#FBBF24")
						case "480p":
							badge = L.MobCellular480p()
							dotCol = s.Hex("#FBBF24")
						default:
							if cl := m3CodecLabel(hk.candCodec); cl != "" {
								badge += " · " + cl
							}
						}
						badgeBtn := ui.ButtonBase().Key("mpl-badge").Label(badge).Tooltip(L.PlayerQualityAndSource()).Style(
							s.Height(28), s.Padding(0, 10), s.Align(s.Center), s.Justify(s.Center),
							s.Radius(mobilePillRadius), s.Background(s.RGBA(255, 255, 255, 0.14)),
							s.Overflow(s.Clip), s.NoShrink(true),
						).OnClick(a.act(func() {
							ms.modeOpen = !ms.modeOpen
							if ms.modeOpen {
								ms.tracksOpen = false
							}
							a.bumpMobilePlayerHUD()
						}))
						mobile.Ink(badgeBtn)
						badgeBtn.Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(dotCol))
								ui.Text(badge).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(white), s.NoWrap(true))
							})
						})
					})

					// Center transport controls (-10s, Play/Pause, +10s), positioned between
					// top and bottom HUD bars so neither overlay's hit-testing is shadowed.
					centerBot := float32(124)
					if ms.modeOpen || ms.tracksOpen {
						centerBot = 224
					}
					ui.Row().Key("mob-pl-center").Style(
						s.Position(s.Absolute), s.Top(68), s.Right(0), s.Bottom(centerBot), s.Left(0),
						s.Justify(s.Center), s.Align(s.Center), s.Gap(28),
					).Children(func() {
						rew := ui.ButtonBase().Key("mpl-rew").Label(L.PlayerRewind10()).Tooltip(L.PlayerRewind10()).Style(
							s.Width(50), s.Height(50), s.Background(s.RGBA(9, 10, 15, 0.56)),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
							s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), m3Morph(25),
						).OnClick(func() {
							a.bumpMobilePlayerHUD()
							a.mobileSeekTo(ms.playState.PositionMs - 10_000)
						})
						mobile.Ink(rew)
						rew.Children(func() {
							ui.Icon(icRewind10).Style(s.Width(24), s.Height(24), s.TextColor(white))
						})

						ppIcon := icPlayFilled
						ppLbl := L.PlayerPlay()
						if mobileWantsPlayback(ms.playState) {
							ppIcon = icPause
							ppLbl = L.PlayerPause()
						}
						pp := ui.ButtonBase().Key("mpl-pp").Label(ppLbl).Tooltip(ppLbl).Style(
							s.Width(68), s.Height(68), s.Background(mc.Primary),
							s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
							s.Shadow(mobileDockShadow), m3Morph(34),
						).OnClick(func() {
							a.bumpMobilePlayerHUD()
							if ms.playErr != "" || ms.playState.Error != "" {
								a.retryMobilePlayback()
								return
							}
							if ms.exo != nil {
								if mobileWantsPlayback(ms.playState) {
									ms.exo.Pause()
									a.mobileSaveProgressNow()
								} else {
									ms.exo.Play()
								}
							}
						})
						mobile.Ink(pp)
						pp.Children(func() {
							ui.Icon(ppIcon).Style(s.Width(28), s.Height(28), s.TextColor(mc.OnPrimary))
						})

						fwd := ui.ButtonBase().Key("mpl-fwd").Label(L.PlayerForward10()).Tooltip(L.PlayerForward10()).Style(
							s.Width(50), s.Height(50), s.Background(s.RGBA(9, 10, 15, 0.56)),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
							s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), m3Morph(25),
						).OnClick(func() {
							a.bumpMobilePlayerHUD()
							a.mobileSeekTo(ms.playState.PositionMs + 10_000)
						})
						mobile.Ink(fwd)
						fwd.Children(func() {
							ui.Icon(icForward10).Style(s.Width(24), s.Height(24), s.TextColor(white))
						})
					})
				}

				// Bottom HUD overlay: compact drawers, interactive seek slider, timecodes, and utility icon bar.
				ui.Column().Key("mob-pl-bot").Style(
					s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
					s.Gap(10), s.Background(scrimBot),
					s.Dynamic(func() s.Attr {
						insets := rootCtx.SafeArea().Get()
						return s.Padding(12, 16+insets.Right, 14+insets.Bottom, 16+insets.Left)
					}),
				).OnClick(a.act(func() {
					a.bumpMobilePlayerHUD()
				})).Children(func() {
					if errMsg := ms.playErr; errMsg != "" || ms.playState.Error != "" {
						if errMsg == "" {
							errMsg = ms.playState.Error
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(8, 12), s.Radius(12),
							s.Align(s.Center), s.Gap(10),
							s.Background(s.RGBA(220, 38, 38, 0.28)),
							s.BorderWidth(1), s.BorderColor(s.RGBA(248, 113, 113, 0.45)),
						).Children(func() {
							ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(s.Hex("#FECACA")), s.Grow(1), s.MinWidth(0))
							playerPill("mpl-retry", L.ActionRetry(), true, mc, func() {
								a.bumpMobilePlayerHUD()
								a.retryMobilePlayback()
							})
						})
					}

					if !ms.lockControl {
						// Audio/Subtitle track picker drawer.
						if ms.tracksOpen {
							ui.Column().Key("mpl-tracks").Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
								s.Radius(16), s.Background(s.RGBA(255, 255, 255, 0.12)),
							).Children(func() {
								ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
									playerPill("mtrk-sub-off", L.PlayerSubtitles()+": "+L.MobTrackOff(), false, mc, func() {
										if ms.exo != nil {
											ms.exo.SelectTrack("subtitle", -1)
										}
										ms.tracksOpen = false
										a.bumpMobilePlayerHUD()
										a.changed()
									})
									for i, tr := range ms.tracks {
										t := tr
										prefix := L.MobAudioTrack()
										if t.Kind == "subtitle" {
											prefix = L.PlayerSubtitles()
										}
										playerPill(fmt.Sprintf("mtrk-%d", i), prefix+": "+t.Label, t.Selected, mc, func() {
											if ms.exo != nil {
												ms.exo.SelectTrack(t.Kind, t.Index)
											}
											ms.tracksOpen = false
											a.changed()
										})
									}
								})
							})
						}

						// Compact quality & source menu toggled via the top pill or sliders button.
						if ms.modeOpen {
							ui.Column().Key("mpl-modes").Style(
								s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
								s.Radius(16), s.Background(s.RGBA(255, 255, 255, 0.12)),
							).Children(func() {
								ui.Text(L.PlayerQuality()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, 0.78)))
								ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
									for _, m := range []struct {
										id, lbl, mode string
										height        int
									}{
										{"direct", L.MobDirectPlay(), resolver.ModeDirectPlay, 0},
										{"remux", L.MobDirectStream(), resolver.ModeDirectStream, 0},
										{"720p", L.MobLive720p(), resolver.ModeLiveTranscode, 720},
										{"480p", L.MobCellular480p(), resolver.ModeLiveTranscode, 480},
									} {
										opt := m
										if opt.mode != resolver.ModeDirectPlay && (ms.activeCand == nil || !ms.activeCand.SourceCanTranscode) {
											continue
										}
										playerPill("msm-"+opt.id, opt.lbl, ms.streamMode == opt.id, mc, func() {
											ms.streamMode = opt.id
											ms.modeOpen = false
											if ms.activeCand != nil {
												cand := *ms.activeCand
												cand.Mode = opt.mode
												cand.MaxHeight = opt.height
												cand.MaxBitrateKbps = 0
												a.startMobilePlaybackAt(cand, ms.playState.PositionMs)
											} else {
												a.changed()
											}
										})
									}
								})
								var edSources []resolver.Candidate
								for _, cand := range ms.sources {
									if a.playerEdID == "" || cand.EditionID == a.playerEdID {
										edSources = append(edSources, cand)
									}
								}
								if len(edSources) > 1 {
									ui.Text(L.PlayerSource()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, 0.78)))
									ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
										for i, cand := range edSources {
											sc := cand
											active := ms.activeCand != nil && ms.activeCand.NodeID == sc.NodeID && ms.activeCand.FileID == sc.FileID
											key := "mpsrc-" + string(sc.NodeID) + "-" + string(sc.FileID)
											if sc.NodeID == "" && sc.FileID == "" {
												key = fmt.Sprintf("mpsrc-%d", i)
											}
											playerPill(key, sc.NodeName, active, mc, func() {
												ms.modeOpen = false
												pos := ms.playState.PositionMs
												if ms.activeCand != nil && sc.PartNumber != ms.activeCand.PartNumber {
													pos = 0
												} else if ms.activeCand == nil || !canContinuePlayback(*ms.activeCand, sc) {
													pos = -1
												}
												a.startMobilePlaybackAt(sc, pos)
											})
										}
									})
								}
							})
						}

						// Interactive seek slider.
						ui.Slider(ms.seekSig, 0, 1).Key("mpl-seek").Label(L.PlayerTitle()).Style(
							s.Width(s.Fill),
						).OnChange(func() {
							a.bumpMobilePlayerHUD()
							if ms.playState.DurationMs > 0 {
								a.mobileSeekTo(int64(ms.seekSig.Peek() * float64(ms.playState.DurationMs)))
							}
						})
					}

					// Timecodes & utility icon bar (speed, subtitles, quality/source, rotate, lock).
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(fmtDurationMs(ms.playState.PositionMs)).Style(
							s.FontSize(12), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.RGBA(255, 255, 255, 0.85)),
						)
						ui.Box().Style(s.Grow(1))
						if !ms.lockControl {
							rate := 1.0
							if len(a.playerRates) > 0 {
								idx := a.playerRateIdx
								if idx < 0 || idx >= len(a.playerRates) {
									idx = 0
								}
								rate = a.playerRates[idx]
							}
							playerPill("mpl-spd", fmt.Sprintf("%.2g×", rate), false, mc, a.act(func() {
								a.bumpMobilePlayerHUD()
								if len(a.playerRates) == 0 {
									return
								}
								a.playerRateIdx = (a.playerRateIdx + 1) % len(a.playerRates)
								if ms.exo != nil {
									ms.exo.SetSpeed(a.playerRates[a.playerRateIdx])
								}
							})).Tooltip(L.PlayerSpeed())
							if ms.exo != nil {
								playerIconBtn("mpl-trk", icSubtitles, L.PlayerSubtitles(), ms.tracksOpen, mc, func() {
									exo := ms.exo
									ms.tracksOpen = !ms.tracksOpen
									if ms.tracksOpen {
										ms.modeOpen = false
									}
									a.bumpMobilePlayerHUD()
									a.changed()
									if ms.tracksOpen && exo != nil {
										a.async(func() {
											ts := exo.Tracks()
											a.later(func() { ms.tracks = ts })
										})
									}
								})
							}
							playerIconBtn("mpl-mode", icSliders, L.PlayerQualityAndSource(), ms.modeOpen, mc, a.act(func() {
								ms.modeOpen = !ms.modeOpen
								if ms.modeOpen {
									ms.tracksOpen = false
								}
								a.bumpMobilePlayerHUD()
							}))
							if ms.host != nil {
								playerIconBtn("mpl-rot", icRotateCw, L.MobRotate(), ms.landscape, mc, a.act(func() {
									a.bumpMobilePlayerHUD()
									if ms.landscape {
										a.setMobileOrientation("portrait", true)
									} else {
										a.setMobileOrientation("landscape", true)
									}
								}))
							}
						}
						lockIcon, lockLbl := icLock, L.MobLockControls()
						if ms.lockControl {
							lockIcon, lockLbl = icUnlock, L.MobUnlockControls()
						}
						playerIconBtn("mpl-lock", lockIcon, lockLbl, ms.lockControl, mc, a.act(func() {
							ms.lockControl = !ms.lockControl
							if ms.lockControl {
								ms.modeOpen = false
								ms.tracksOpen = false
							}
							a.bumpMobilePlayerHUD()
						}))
						ui.Box().Style(s.Grow(1))
						ui.Text(fmtDurationMs(ms.playState.DurationMs)).Style(
							s.FontSize(12), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.RGBA(255, 255, 255, 0.85)),
						)
					})
				})
			})
			a.mobileSwipeFeedback(white, scrimBot)
		})
	})
}

// playerPill renders a compact translucent pill button for the mobile player HUD.
func playerPill(key, label string, active bool, mc mobileColors, fn func()) ui.Element {
	bg, fg := s.RGBA(255, 255, 255, 0.14), s.Hex("#FFFFFF")
	if active {
		bg, fg = mc.Primary, mc.OnPrimary
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(30), s.Padding(0, 12), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		m3Morph(15),
	).OnClick(fn)
	mobile.Ink(b)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
	return b
}

func playerIconBtn(key string, icon *ui.SVG, label string, active bool, mc mobileColors, fn func()) {
	bg, fg := s.RGBA(255, 255, 255, 0.14), s.Hex("#FFFFFF")
	if active {
		bg, fg = mc.Primary, mc.OnPrimary
	}
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		s.Width(36), s.Height(36), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		m3Morph(18),
	).OnClick(fn)
	mobile.Ink(b)
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(fg))
	})
}

func fmtDurationMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := ms / 1000
	h := sec / 3600
	m := (sec % 3600) / 60
	secRem := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, secRem)
	}
	return fmt.Sprintf("%02d:%02d", m, secRem)
}

// mobileLoadSources resolves playback candidates for mid using the device's
// MediaCodec capabilities. When the user has not explicitly picked an edition
// and the current edition has no available file, it picks the first available
// edition (querying across all editions if needed to discover remote sources).
func (a *App) mobileLoadSources(mid identity.MediaID) {
	ms := a.ensureMobile()
	if a.node == nil || mid == "" {
		return
	}
	caps := ms.clientCaps()
	localNodeID := a.mobLocalNodeID()
	queryEd := a.selectedEd
	if !ms.userPickedEd && a.workDetail != nil && a.workDetail.Work.MediaID == mid {
		if !editionInDetail(a.workDetail, queryEd) || !editionHasAvailableFile(a.workDetail, ms.sources, queryEd) {
			if pref := pickDefaultMobileEdition(a.workDetail, ms.sources, localNodeID); pref != "" {
				a.selectedEd = pref
				queryEd = pref
			}
			if !editionHasAvailableFile(a.workDetail, ms.sources, queryEd) {
				queryEd = ""
			}
		}
	}
	ctx, cancel, ok := a.pageContext()
	if !ok {
		cancel()
		return
	}
	seq := ms.workReqSeq
	a.runRead(func() {
		cands, err := a.node.ResolvePlaybackSourcesWithCaps(ctx, mid, queryEd, "best", caps)
		a.later(func() {
			defer cancel()
			if err != nil || ctx.Err() != nil || seq != ms.workReqSeq || a.selectedWork != mid {
				return
			}
			if queryEd != "" && queryEd != a.selectedEd {
				return
			}
			ms.sources = cands
			if !ms.userPickedEd && a.workDetail != nil && a.workDetail.Work.MediaID == mid {
				if !editionInDetail(a.workDetail, a.selectedEd) || !editionHasAvailableFile(a.workDetail, cands, a.selectedEd) {
					if pref := pickDefaultMobileEdition(a.workDetail, cands, localNodeID); pref != "" {
						a.selectedEd = pref
					}
				}
			}
		})
	})
}

// Keep io import used cleanly on all build tags.
var _ io.Closer
