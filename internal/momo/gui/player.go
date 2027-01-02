package gui

import (
	"context"
	"fmt"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
)

const (
	playerSaveDebounceDefault = 350 * time.Millisecond
	desktopAutoSaveInterval   = 20 * time.Second
	desktopPeerPushInterval   = 60 * time.Second
)

// playerSaveDebounce controls the delay before persisting a continuous slider
// seek position so scrubbing emits one write instead of one per pointer frame.
var playerSaveDebounce = playerSaveDebounceDefault

// playerHUDHideDelay controls how long the floating fullscreen HUD remains
// visible after the last pointer movement while video is playing.
var playerHUDHideDelay = 2500 * time.Millisecond

// playbackLoad owns one native surface's pending lookup and active loopback ticket.
// Only the UI thread changes ownership. Workers receive the individual load context.
type playbackLoad struct {
	cancel      context.CancelFunc
	ticket      string
	pendingPeer identity.NodeID
	stall       playbackStall
}

// playbackStall times a stationary playback clock separately from upstream read progress.
// The owning UI resets it on a new load, seek, pause or visibility change.
type playbackStall struct {
	since, lastRead              time.Time
	advancingSince               time.Time
	position, received, buffered int64
	starting                     bool
}

// observe shortens the grace period on a known interruption and gives a slowly filling
// buffer more time. A moving download cannot keep a frozen decoder alive indefinitely.
func (s *playbackStall) observe(now time.Time, position, received, buffered int64, starting, pipe, interrupted bool) bool {
	if s.since.IsZero() || s.position != position || s.starting != starting {
		advancing := now
		if !starting && !interrupted && !s.starting && !s.advancingSince.IsZero() && position > s.position && position-s.position <= 5000 && now.Sub(s.since) < 2*time.Second {
			advancing = s.advancingSince
		}
		*s = playbackStall{since: now, advancingSince: advancing, position: position, received: received, buffered: buffered, starting: starting}
		return false
	}
	if received > s.received || buffered > s.buffered {
		s.lastRead, s.received, s.buffered = now, received, buffered
	}
	limit := 2 * time.Second
	if starting {
		limit = 4500 * time.Millisecond
	}
	if pipe {
		limit *= 2
	}
	if interrupted {
		limit = 750 * time.Millisecond
	} else if !s.lastRead.IsZero() && now.Sub(s.lastRead) < time.Second {
		limit *= 2
	}
	return now.Sub(s.since) >= limit
}

// sustained allows another recovery only after thirty seconds of advancing playback.
// A long pause, stationary decoder or a single large seek cannot restore the retry budget.
func (s *playbackStall) sustained() bool {
	return !s.advancingSince.IsZero() && s.since.Sub(s.advancingSince) >= 30*time.Second
}

// playbackProgress returns the transport state for this player's current ticket.
func (l *playbackLoad) playbackProgress(n *core.Node) (received int64, interrupted, denied bool) {
	if l.ticket != "" && n != nil {
		return n.StreamManager().PlaybackProgress(l.ticket)
	}
	return 0, false, false
}

// begin supersedes a pending lookup while the current stream remains playable.
func (l *playbackLoad) begin(parent context.Context) context.Context {
	if l.cancel != nil {
		l.cancel()
	}
	ctx, cancel := context.WithCancel(parent)
	l.cancel = cancel
	return ctx
}

// release stops the pending lookup and withdraws only this player's ticket.
func (l *playbackLoad) release(n *core.Node) {
	l.stall = playbackStall{}
	l.pendingPeer = ""
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	if l.ticket != "" {
		n.StreamManager().Revoke(l.ticket)
		l.ticket = ""
	}
}

// playerSaveState holds per-App player HUD signals and progress-save
// deduplication state without extending App's exported struct layout.
type playerSaveState struct {
	mu                  sync.Mutex
	desktop, mobile     playbackLoad
	progress            progressQueue
	debounceTimer       *time.Timer
	autoSaveTimer       *time.Timer
	volSaveTimer        *time.Timer
	hudTimer            *time.Timer
	requestedEdID       identity.EditionID
	baseStreamURL       string
	streamOffsetMs      int64
	pendingSeekMs       int64
	pendingSeekTarget   *ui.VideoPlayer
	pendingSeekOpenedAt time.Time
	pendingSeekIssued   bool
	pendingSeekIssuedAt time.Time
	pendingSeekTries    int
	pendingSeekReadyFn  func() bool
	pendingSeekPosFn    func() time.Duration
	pendingSeekHook     func(time.Duration)
	lastGoodPosMs       int64
	sessionGen          uint64
	mobileWatch         uint64 // UI-owned subscription generation, including seeks within a load
	retriedCurrent      bool
	fullscreen          bool
	fullscreenDetached  bool
	prevWindowFS        bool
	hudVisible          *ui.Signal[bool]
	hudHover            *ui.Signal[bool]
	srcMenuOpen         *ui.Signal[bool]
	detachedSrcMenuOpen *ui.Signal[bool]
}

var (
	playerStatesMu sync.Mutex
	playerStates   = map[weak.Pointer[App]]*playerSaveState{}
)

// getPlayerState returns the lazily initialized playerSaveState associated with
// a, registering a cleanup hook so entries are reclaimed when a is collected.
func (a *App) getPlayerState() *playerSaveState {
	wp := weak.Make(a)
	playerStatesMu.Lock()
	defer playerStatesMu.Unlock()
	if st, ok := playerStates[wp]; ok {
		return st
	}
	st := &playerSaveState{
		hudVisible:          ui.NewSignal(true),
		hudHover:            ui.NewSignal(false),
		srcMenuOpen:         ui.NewSignal(false),
		detachedSrcMenuOpen: ui.NewSignal(false),
	}
	playerStates[wp] = st
	runtime.AddCleanup(a, func(k weak.Pointer[App]) {
		playerStatesMu.Lock()
		if cur, ok := playerStates[k]; ok {
			cur.mu.Lock()
			if cur.debounceTimer != nil {
				cur.debounceTimer.Stop()
				cur.debounceTimer = nil
			}
			if cur.autoSaveTimer != nil {
				cur.autoSaveTimer.Stop()
				cur.autoSaveTimer = nil
			}
			if cur.volSaveTimer != nil {
				cur.volSaveTimer.Stop()
				cur.volSaveTimer = nil
			}
			if cur.hudTimer != nil {
				cur.hudTimer.Stop()
				cur.hudTimer = nil
			}
			cur.mu.Unlock()
			delete(playerStates, k)
		}
		playerStatesMu.Unlock()
	}, wp)
	return st
}

// desktopClientCaps returns the desktop player's codec/container capabilities
// used when resolving failover candidates.
func desktopClientCaps() resolver.ClientCaps {
	return resolver.DefaultClientCaps()
}

// openPlayer resolves the best local or authorized remote playback source for
// (mid, edID), opens it in the built-in native MyGo video player (video.Open
// for local Direct Play, video.OpenURL for remote mTLS Direct Play / remux /
// live transcode), and resumes per-edition playback progress.
func (a *App) openPlayer(mid identity.MediaID, edID identity.EditionID) {
	a.openPlayerWithPreferred(mid, edID, nil)
}

// openPlayerWithSource opens the player for mid starting directly with cand as
// the preferred candidate while still loading all alternate sources for the
// quality/source menu and failover.
func (a *App) openPlayerWithSource(mid identity.MediaID, cand resolver.Candidate) {
	cp := cand
	a.openPlayerWithPreferred(mid, cand.EditionID, &cp)
}

// withStreamStartMs appends or clears ?startMs= on a loopback live-stream URL.
func withStreamStartMs(rawURL string, startMs int64) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	if startMs > 0 {
		q.Set("startMs", strconv.FormatInt(startMs, 10))
	} else {
		q.Del("startMs")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func isPipeTranscodeCandidate(cand *resolver.Candidate, streamURL string) bool {
	return streamURL != "" && cand != nil &&
		(cand.Mode == resolver.ModeLiveTranscode || cand.Mode == resolver.ModeDirectStream)
}

// applyDesktopPlayerVolume synchronizes a newly opened or newly ready native
// VideoPlayer with the user's remembered volume signal and mute preference.
func (a *App) applyDesktopPlayerVolume(vp *ui.VideoPlayer) {
	if vp == nil {
		return
	}
	vol := 1.0
	if a.playerVolSig != nil {
		vol = min(max(a.playerVolSig.Peek(), 0), 1)
	}
	vp.SetVolume(vol)
	if vp.Muted() != a.prefs.PlayerMuted {
		vp.SetMuted(a.prefs.PlayerMuted)
	}
}

// persistDesktopPlayerVolume updates in-memory preferences immediately and
// writes gui.json (debounced during slider drags unless immediate is true).
func (a *App) persistDesktopPlayerVolume(vol float64, muted bool, immediate bool) {
	v := min(max(vol, 0), 1)
	a.prefs.PlayerVolume = &v
	a.prefs.PlayerMuted = muted
	st := a.getPlayerState()
	if immediate || playerSaveDebounce <= 0 {
		st.mu.Lock()
		if st.volSaveTimer != nil {
			st.volSaveTimer.Stop()
			st.volSaveTimer = nil
		}
		st.mu.Unlock()
		a.savePrefs(a.prefs)
		return
	}
	st.mu.Lock()
	if st.volSaveTimer != nil {
		st.volSaveTimer.Stop()
	}
	st.volSaveTimer = time.AfterFunc(250*time.Millisecond, func() {
		if a.ctx != nil && a.ctx.Err() != nil {
			return
		}
		a.laterQuiet(func() {
			a.savePrefs(a.prefs)
		})
	})
	st.mu.Unlock()
}

func (a *App) openPlayerWithPreferred(mid identity.MediaID, edID identity.EditionID, preferred *resolver.Candidate) {
	a.savePlayerProgressSync()
	a.closeVideoPlayer()

	a.playerMediaID = mid
	a.playerEdID = edID
	a.playerFilePath = ""
	a.playerStream = ""
	a.playerSources = nil
	a.playerActive = nil
	a.playerFailedNodes = map[identity.NodeID]bool{}
	a.playerErr = ""
	a.playerRateIdx = 1

	st := a.getPlayerState()
	st.mu.Lock()
	st.requestedEdID = edID
	st.baseStreamURL = ""
	st.streamOffsetMs = 0
	st.pendingSeekMs = 0
	st.pendingSeekTarget = nil
	st.pendingSeekOpenedAt = time.Time{}
	st.pendingSeekIssued = false
	st.pendingSeekIssuedAt = time.Time{}
	st.pendingSeekTries = 0
	st.lastGoodPosMs = 0
	st.sessionGen++
	openGen := st.sessionGen
	st.retriedCurrent = false
	st.mu.Unlock()
	st.srcMenuOpen.Set(false)
	st.detachedSrcMenuOpen.Set(false)

	if a.prefs.PlayerDetached {
		a.popOutPlayer()
	} else {
		if a.page != pagePlayer {
			a.pushRoute()
			a.cancelRefresh()
		}
		a.playerPopped = false
		a.page = pagePlayer
		a.changed()
	}

	if a.node == nil || mid == "" {
		return
	}
	policy := a.prefs.effectiveSourcePolicy()
	ctx := st.desktop.begin(a.ctx)
	a.async(func() {
		sources, err := a.node.ResolvePlaybackSources(ctx, mid, edID, policy)
		a.later(func() {
			st.mu.Lock()
			current := st.sessionGen == openGen
			st.mu.Unlock()
			if !current || a.playerMediaID != mid || ctx.Err() != nil || a.locked {
				return
			}
			if err != nil || len(sources) == 0 {
				if preferred == nil {
					a.playerErr = L.PlayerNoMedia()
					return
				}
				sources = []resolver.Candidate{*preferred}
			}
			a.playerSources = sources
			chosen := sources[0]
			for _, src := range sources {
				if src.PartNumber > 0 && (chosen.PartNumber == 0 || src.PartNumber < chosen.PartNumber) {
					chosen = src
				}
			}
			if preferred != nil {
				chosen = *preferred
			}
			a.startCandidateSession(chosen)
		})
	})
}

// startCandidateSession opens the selected edition at its saved position.
func (a *App) startCandidateSession(cand resolver.Candidate) {
	a.startCandidateSessionAt(cand, -1)
}

// openPlaybackSession refreshes bookmarks only when no explicit or pending position exists.
func (a *App) openPlaybackSession(ctx context.Context, cand resolver.Candidate, resumeMs int64) (core.PlaybackSession, error) {
	if resumeMs >= 0 {
		return a.node.ReopenPlaybackSession(ctx, cand, a.apiAddr)
	}
	return a.node.OpenPlaybackSession(ctx, cand, a.apiAddr)
}

// startCandidateSessionAt replaces the desktop player only after this load succeeds.
func (a *App) startCandidateSessionAt(cand resolver.Candidate, overrideResumeMs int64) {
	st := a.getPlayerState()
	ctx := st.desktop.begin(a.ctx)
	st.desktop.pendingPeer = cand.NodeID
	st.mu.Lock()
	st.sessionGen++
	gen := st.sessionGen
	reqEdID := st.requestedEdID
	st.mu.Unlock()

	a.async(func() {
		resumeMs := st.progress.resume(cand, overrideResumeMs)
		sess, err := a.openPlaybackSession(ctx, cand, resumeMs)
		if err != nil {
			a.later(func() {
				cur := a.getPlayerState()
				cur.mu.Lock()
				stale := cur.sessionGen != gen
				cur.mu.Unlock()
				if stale || ctx.Err() != nil || a.locked {
					return
				}
				cur.desktop.cancel()
				cur.desktop.cancel = nil
				cur.desktop.pendingPeer = ""
				if !a.tryDesktopFailover(cand, resumeMs) {
					a.playerErr = L.PlayerLoadError()
				}
			})
			return
		}
		if resumeMs < 0 {
			resumeMs = 0
			targetEd := identity.Edition{
				EditionID:  cand.EditionID,
				MediaID:    cand.MediaID,
				Label:      cand.EditionLabel,
				CutKind:    cand.CutKind,
				DurationMs: cand.DurationMs,
			}
			if prog, err := a.node.ResolveEditionProgress(ctx, cand.MediaID, targetEd, reqEdID); err == nil && !prog.Completed && prog.PositionMs > 0 {
				resumeMs = prog.PositionMs
			}
		}
		a.later(func() {
			cur := a.getPlayerState()
			cur.mu.Lock()
			stale := cur.sessionGen != gen
			cur.mu.Unlock()
			if stale || ctx.Err() != nil || a.locked {
				if sess.TicketID != "" {
					a.node.StreamManager().Revoke(sess.TicketID)
				}
				return
			}

			a.releaseDesktopPlayer()
			cur.desktop.ticket = sess.TicketID
			cp := cand
			a.playerActive = &cp
			a.playerEdID = cand.EditionID
			a.playerFilePath = sess.LocalPath
			pipeMode := isPipeTranscodeCandidate(&cp, sess.StreamURL)
			openURL := sess.StreamURL
			if pipeMode && resumeMs > 0 {
				openURL = withStreamStartMs(sess.StreamURL, resumeMs)
			}
			a.playerStream = openURL
			a.playerErr = ""

			if a.prefs.ExternalPlayerDefault {
				if sess.LocalPath != "" && !pipeMode {
					_ = mygo.Shell.OpenPath(sess.LocalPath)
					return
				}
				if openURL != "" {
					a.handoffStream(openURL)
					return
				}
			}

			var vp *ui.VideoPlayer
			var openErr error
			if openURL != "" {
				vp, openErr = video.OpenURL(openURL)
			} else {
				vp, openErr = video.Open(sess.LocalPath)
			}
			if openErr != nil {
				cur.desktop.release(a.node)
				if !a.tryDesktopFailover(cand, resumeMs) {
					a.playerErr = L.PlayerLoadError()
				}
				return
			}
			a.videoPlayer = vp
			needDeferredSeek := !pipeMode && resumeMs > 0
			if needDeferredSeek {
				// Hold audio at 0 until Ready() applies the resume seek so frames
				// at 00:00 never blip sound; avoid SetMuted(true) here because
				// MyGo holds muted videos paused under OS reduce-motion settings.
				vp.SetVolume(0)
				if vp.Muted() != a.prefs.PlayerMuted {
					vp.SetMuted(a.prefs.PlayerMuted)
				}
			} else {
				a.applyDesktopPlayerVolume(vp)
			}
			if len(a.playerRates) > 0 {
				rate := a.playerRates[a.playerRateIdx%len(a.playerRates)]
				if rate > 0 && rate != 1 {
					vp.SetRate(rate)
				}
			}

			openedAt := time.Now()
			cur.mu.Lock()
			cur.baseStreamURL = sess.StreamURL
			cur.pendingSeekOpenedAt = openedAt
			cur.pendingSeekIssued = false
			cur.pendingSeekIssuedAt = time.Time{}
			cur.pendingSeekTries = 0
			if pipeMode {
				cur.streamOffsetMs = max(resumeMs, 0)
				cur.pendingSeekMs = 0
				cur.pendingSeekTarget = nil
				cur.lastGoodPosMs = max(resumeMs, 0)
			} else {
				cur.streamOffsetMs = 0
				cur.pendingSeekMs = max(resumeMs, 0)
				if resumeMs > 0 {
					cur.pendingSeekTarget = vp
				} else {
					cur.pendingSeekTarget = nil
				}
				cur.lastGoodPosMs = max(resumeMs, 0)
			}
			cur.mu.Unlock()

			// Never call vp.Seek before vp.Ready(): on Windows IMFMediaEngine,
			// SetCurrentTime before HAVE_METADATA is dropped without firing
			// eventSeeked, leaving mfEngine.seekSince non-zero so Position()
			// reports the fake seek target while video plays from 00:00.
			if !a.nav.playerPaused {
				vp.Play()
			}
			if needDeferredSeek {
				if !a.tryApplyDesktopPendingSeek(vp) {
					a.scheduleDesktopInitialSeekCheck(vp, gen, openedAt)
				}
			}
			a.scheduleDesktopAutoSave(vp, gen)
			if a.node != nil {
				a.node.SetPlaybackActive(true)
			}
		})
	})
}

func (a *App) scheduleDesktopAutoSave(vp *ui.VideoPlayer, gen uint64) {
	if vp == nil {
		return
	}
	st := a.getPlayerState()
	st.mu.Lock()
	if st.autoSaveTimer != nil {
		st.autoSaveTimer.Stop()
	}
	st.autoSaveTimer = time.AfterFunc(desktopAutoSaveInterval, func() {
		if a.ctx != nil && a.ctx.Err() != nil {
			return
		}
		a.laterQuiet(func() {
			if a.videoPlayer != vp {
				return
			}
			cur := a.getPlayerState()
			cur.mu.Lock()
			sameGen := cur.sessionGen == gen
			stillPendingSeek := cur.pendingSeekTarget == vp && cur.pendingSeekMs > 0
			cur.mu.Unlock()
			if !sameGen {
				return
			}
			if vp.Err() == nil && vp.Ready() && vp.IsPlaying() && !stillPendingSeek {
				posMs := a.desktopEffectivePosition(vp).Milliseconds()
				if posMs > 0 {
					a.savePlayerProgressPeriodic(posMs)
				}
			}
			a.scheduleDesktopAutoSave(vp, gen)
		})
	})
	st.mu.Unlock()
}

// scheduleDesktopInitialSeekCheck polls vp briefly after open so asynchronous
// native media engines (such as Windows Media Foundation IMFMediaEngine and
// macOS AVURLAsset over HTTP loopback) receive the initial resume seek and
// volume once HAVE_METADATA / Ready() is reached instead of silently dropping
// pre-metadata SetCurrentTime calls.
func (a *App) scheduleDesktopInitialSeekCheck(vp *ui.VideoPlayer, gen uint64, startedAt time.Time) {
	if vp == nil {
		return
	}
	time.AfterFunc(45*time.Millisecond, func() {
		if a.ctx != nil && a.ctx.Err() != nil {
			return
		}
		a.laterQuiet(func() {
			if a.videoPlayer != vp {
				return
			}
			st := a.getPlayerState()
			st.mu.Lock()
			sameGen := st.sessionGen == gen
			stillPending := st.pendingSeekTarget == vp && st.pendingSeekMs > 0
			st.mu.Unlock()
			if !sameGen || !stillPending || vp.Err() != nil {
				return
			}
			if a.tryApplyDesktopPendingSeek(vp) {
				a.changed()
				return
			}
			if time.Since(startedAt) < 15*time.Second {
				a.scheduleDesktopInitialSeekCheck(vp, gen, startedAt)
			} else {
				st.mu.Lock()
				if st.pendingSeekTarget == vp {
					st.pendingSeekMs = 0
					st.pendingSeekTarget = nil
				}
				st.mu.Unlock()
			}
		})
	})
}

// tryApplyDesktopPendingSeek waits until vp has decoded its first picture
// (Ready()) — avoiding pre-metadata SetCurrentTime drops and fake optimistic
// seekSince positions on Windows Media Foundation and macOS AVFoundation —
// issues the resume seek, restores player volume, and verifies after settle
// delay that playback did not reset back to 00:00.
func (a *App) tryApplyDesktopPendingSeek(vp *ui.VideoPlayer) bool {
	if vp == nil || a.videoPlayer != vp {
		return true
	}
	st := a.getPlayerState()
	st.mu.Lock()
	if st.pendingSeekTarget != vp || st.pendingSeekMs <= 0 {
		st.mu.Unlock()
		a.applyDesktopPlayerVolume(vp)
		return true
	}
	targetMs := st.pendingSeekMs
	openedAt := st.pendingSeekOpenedAt
	issued := st.pendingSeekIssued
	issuedAt := st.pendingSeekIssuedAt
	tries := st.pendingSeekTries
	readyFn := st.pendingSeekReadyFn
	posFn := st.pendingSeekPosFn
	seekHook := st.pendingSeekHook
	st.mu.Unlock()

	ready := vp.Ready()
	if readyFn != nil {
		ready = readyFn()
	}
	dur := vp.Duration()
	// Wait strictly for Ready() (first frame decoded & attached), falling back
	// to Duration() > 0 after 800ms only for audio-only media without video frames.
	canSeek := ready || (dur > 0 && !openedAt.IsZero() && time.Since(openedAt) >= 800*time.Millisecond)
	if !canSeek {
		return false
	}

	targetDur := time.Duration(targetMs) * time.Millisecond
	if dur > 0 && targetDur >= dur {
		targetDur = max(dur-time.Second, 0)
		targetMs = targetDur.Milliseconds()
	}
	issueSeek := func() {
		if seekHook != nil {
			seekHook(targetDur)
		}
		vp.Seek(targetDur)
		a.applyDesktopPlayerVolume(vp)
	}

	if !issued {
		issueSeek()
		now := time.Now()
		st.mu.Lock()
		if st.pendingSeekTarget == vp {
			st.pendingSeekIssued = true
			st.pendingSeekIssuedAt = now
			st.pendingSeekTries = 1
		}
		st.mu.Unlock()
		return false
	}

	a.applyDesktopPlayerVolume(vp)
	elapsed := time.Since(issuedAt)
	// Allow async HTTP Range / IMFMediaEngine eventSeeked to settle before
	// trusting Position() (mfEngine returns seekTo optimistically while seeking).
	if elapsed < 220*time.Millisecond {
		return false
	}

	curPos := vp.Position()
	if posFn != nil {
		curPos = posFn()
	}
	curMs := curPos.Milliseconds()
	diff := curMs - targetMs
	if diff < 0 {
		diff = -diff
	}
	onTarget := diff <= 3000 || (targetMs >= 3000 && curMs >= min(targetMs-1500, targetMs*3/4))
	if !onTarget {
		if tries < 8 {
			issueSeek()
			now := time.Now()
			st.mu.Lock()
			if st.pendingSeekTarget == vp {
				st.pendingSeekIssuedAt = now
				st.pendingSeekTries = tries + 1
			}
			st.mu.Unlock()
			return false
		}
		st.mu.Lock()
		if st.pendingSeekTarget == vp {
			st.pendingSeekMs = 0
			st.pendingSeekTarget = nil
			st.pendingSeekIssued = false
		}
		st.mu.Unlock()
		return true
	}

	if elapsed < 360*time.Millisecond && vp.IsPlaying() && posFn == nil {
		return false
	}
	st.mu.Lock()
	if st.pendingSeekTarget == vp {
		st.pendingSeekMs = 0
		st.pendingSeekTarget = nil
		st.pendingSeekIssued = false
		if curMs > 0 {
			st.lastGoodPosMs = curMs
		}
	}
	st.mu.Unlock()
	return true
}

func (a *App) desktopEffectiveDuration(vp *ui.VideoPlayer) time.Duration {
	if vp == nil {
		return 0
	}
	st := a.getPlayerState()
	st.mu.Lock()
	baseURL := st.baseStreamURL
	st.mu.Unlock()
	if isPipeTranscodeCandidate(a.playerActive, baseURL) && a.playerActive != nil && a.playerActive.DurationMs > 0 {
		return time.Duration(a.playerActive.DurationMs) * time.Millisecond
	}
	if d := vp.Duration(); d > 0 {
		return d
	}
	if a.playerActive != nil && a.playerActive.DurationMs > 0 {
		return time.Duration(a.playerActive.DurationMs) * time.Millisecond
	}
	return 0
}

func (a *App) desktopEffectivePosition(vp *ui.VideoPlayer) time.Duration {
	if vp == nil {
		return 0
	}
	st := a.getPlayerState()
	st.mu.Lock()
	if st.pendingSeekTarget == vp && st.pendingSeekMs > 0 {
		ms := st.pendingSeekMs
		st.mu.Unlock()
		return time.Duration(ms) * time.Millisecond
	}
	offsetMs := st.streamOffsetMs
	st.mu.Unlock()

	pos := vp.Position() + time.Duration(offsetMs)*time.Millisecond
	if vp.Err() != nil {
		pos = time.Duration(a.desktopRecoveryResumeMs()) * time.Millisecond
	}
	if dur := a.desktopEffectiveDuration(vp); dur > 0 && pos > dur {
		pos = dur
	}
	if pos > 0 && vp.Err() == nil {
		st.mu.Lock()
		st.lastGoodPosMs = pos.Milliseconds()
		st.mu.Unlock()
	}
	return max(pos, 0)
}

func (a *App) desktopRecoveryResumeMs() int64 {
	st := a.getPlayerState()
	st.mu.Lock()
	if st.pendingSeekTarget != nil {
		target := st.pendingSeekMs
		st.mu.Unlock()
		return target
	}
	best := st.lastGoodPosMs
	offset := st.streamOffsetMs
	st.mu.Unlock()
	if a.videoPlayer != nil {
		if cur := a.videoPlayer.Position().Milliseconds() + offset; cur > best {
			best = cur
		}
	}
	return max(best, 0)
}

func (a *App) seekDesktopPlayer(vp *ui.VideoPlayer, target time.Duration, forceSave bool) {
	if vp == nil {
		return
	}
	if target < 0 {
		target = 0
	}
	if dur := a.desktopEffectiveDuration(vp); dur > 0 && target > dur {
		target = dur
	}
	targetMs := target.Milliseconds()
	st := a.getPlayerState()
	st.desktop.stall = playbackStall{}
	st.mu.Lock()
	baseURL := st.baseStreamURL
	if st.pendingSeekTarget == vp {
		st.pendingSeekMs = 0
		st.pendingSeekTarget = nil
		st.pendingSeekIssued = false
	}
	st.lastGoodPosMs = targetMs
	st.mu.Unlock()
	a.applyDesktopPlayerVolume(vp)

	if isPipeTranscodeCandidate(a.playerActive, baseURL) && a.playerActive != nil {
		// Pipe-transcoded fragmented MP4 streams cannot byte-range seek; reopen
		// the loopback pipe at ?startMs=<targetMs> so FFmpeg seeks fast with -ss.
		openURL := withStreamStartMs(baseURL, targetMs)
		newVP, openErr := video.OpenURL(openURL)
		if openErr == nil {
			playing := vp.Playing()
			vp.Close()
			a.videoPlayer = newVP
			a.playerStream = openURL
			st.mu.Lock()
			st.streamOffsetMs = targetMs
			gen := st.sessionGen
			st.mu.Unlock()
			a.applyDesktopPlayerVolume(newVP)
			if len(a.playerRates) > 0 {
				rate := a.playerRates[a.playerRateIdx%len(a.playerRates)]
				if rate > 0 && rate != 1 {
					newVP.SetRate(rate)
				}
			}
			if playing {
				newVP.Play()
			} else {
				newVP.Pause()
			}
			a.scheduleDesktopAutoSave(newVP, gen)
			if a.node != nil {
				a.node.SetPlaybackActive(playing)
			}
			a.savePlayerProgressAt(targetMs, forceSave)
			a.changed()
			return
		}
	}
	vp.Seek(target)
	a.savePlayerProgressAt(targetMs, forceSave)
}

// retryDesktopPlayback reopens the selected source without a separate network probe.
func (a *App) retryDesktopPlayback() {
	if a.node == nil || a.playerMediaID == "" {
		return
	}
	resumeAt := a.desktopRecoveryResumeMs()
	a.playerFailedNodes = map[identity.NodeID]bool{}
	a.playerErr = ""
	if a.playerActive == nil {
		st := a.getPlayerState()
		st.mu.Lock()
		edID := st.requestedEdID
		st.mu.Unlock()
		if edID == "" {
			edID = a.playerEdID
		}
		a.openPlayer(a.playerMediaID, edID)
		return
	}
	cand := *a.playerActive
	a.closeVideoPlayer()
	a.getPlayerState().retriedCurrent = true
	a.startCandidateSessionAt(cand, resumeAt)
	a.changed()
}

// recoverDesktopPlayback retires the stalled decoder before opening a replacement.
// A new ticket can use a healthier path to the selected file without changing quality.
func (a *App) recoverDesktopPlayback(denied bool) {
	st := a.getPlayerState()
	cand, pos := *a.playerActive, a.desktopRecoveryResumeMs()
	st.mu.Lock()
	st.lastGoodPosMs = pos
	st.mu.Unlock()
	a.closeVideoPlayer()
	a.playerStream = ""
	if !denied && !cand.IsLocal && !st.retriedCurrent {
		st.retriedCurrent = true
		a.startCandidateSessionAt(cand, pos)
	} else if denied || !a.tryDesktopFailover(cand, pos) {
		a.playerErr = L.PlayerLoadError()
	}
	a.changed()
}

// canContinuePlayback compares both the segment and the cut. An edition may
// have multiple files with independent, zero-based timelines.
func canContinuePlayback(from, to resolver.Candidate) bool {
	if from.PartNumber != to.PartNumber || from.MediaID != to.MediaID {
		return false
	}
	return identity.SameTimeline(
		identity.Edition{MediaID: from.MediaID, EditionID: from.EditionID, CutKind: from.CutKind, DurationMs: from.DurationMs, Label: from.EditionLabel},
		identity.Edition{MediaID: to.MediaID, EditionID: to.EditionID, CutKind: to.CutKind, DurationMs: to.DurationMs, Label: to.EditionLabel},
	)
}

// tryDesktopFailover switches automatically only when the same segment can continue.
func (a *App) tryDesktopFailover(failed resolver.Candidate, posMs int64) bool {
	if a.playerFailedNodes == nil {
		a.playerFailedNodes = map[identity.NodeID]bool{}
	}
	if a.playerFailedNodes[failed.NodeID] {
		return false
	}
	a.playerFailedNodes[failed.NodeID] = true
	var remaining []resolver.Candidate
	for _, c := range a.playerSources {
		if !a.playerFailedNodes[c.NodeID] && canContinuePlayback(failed, c) {
			remaining = append(remaining, c)
		}
	}
	ranked := resolver.ResolveCandidatesWithCaps(remaining, a.prefs.effectiveSourcePolicy(), false, desktopClientCaps())
	if len(ranked) == 0 {
		return false
	}
	a.getPlayerState().retriedCurrent = false
	a.startCandidateSessionAt(ranked[0], posMs)
	return true
}

// suspendPlayerLoads prevents even a quick unlock or foreground return from accepting a queued load.
func (a *App) suspendPlayerLoads() {
	st := a.getPlayerState()
	st.desktop.stall, st.mobile.stall = playbackStall{}, playbackStall{}
	if st.desktop.cancel != nil {
		a.closeVideoPlayer()
		a.playerErr = L.PlayerLoadError()
	}
	if ms := a.mobile; ms != nil && st.mobile.cancel != nil {
		ms.loadGen++
		st.mobile.release(a.node)
		ms.playErr = L.PlayerLoadError()
		ms.hudHidden = false
	}
}

// stopPeerPlayback invalidates pending loads and buffered playback on either side of an unpairing.
func (a *App) stopPeerPlayback(id identity.NodeID) {
	if id == "" {
		return
	}
	st := a.getPlayerState()
	removed := func(c resolver.Candidate) bool { return !c.IsLocal && c.NodeID == id }
	a.playerSources = slices.DeleteFunc(a.playerSources, removed)
	if st.desktop.pendingPeer == id || a.playerActive != nil && removed(*a.playerActive) {
		a.savePlayerProgressSync()
		a.closeVideoPlayer()
		a.playerActive, a.playerStream, a.playerErr = nil, "", L.PlayerLoadError()
	}
	if ms := a.mobile; ms != nil {
		ms.sources = slices.DeleteFunc(ms.sources, removed)
		if ms.playing && (st.mobile.pendingPeer == id || ms.activeCand != nil && removed(*ms.activeCand)) {
			a.closeMobileExo()
			ms.activeCand = nil
			a.setPlaybackAwake(false)
		}
	}
}

// closeVideoPlayer rejects queued retries and releases the desktop player on exit.
func (a *App) closeVideoPlayer() {
	st := a.getPlayerState()
	st.mu.Lock()
	st.sessionGen++
	st.mu.Unlock()
	a.releaseDesktopPlayer()
}

// handoffStream gives an external player the normal ticket lifetime after launch.
func (a *App) handoffStream(streamURL string) {
	if streamURL == a.playerStream && mygo.Shell.OpenExternal(streamURL) == nil {
		a.getPlayerState().desktop.ticket = ""
	}
}

// releaseDesktopPlayer retires the previous decoder without invalidating its replacement.
func (a *App) releaseDesktopPlayer() {
	a.setPlaybackAwake(false)
	st := a.getPlayerState()
	st.desktop.release(a.node)
	st.mu.Lock()
	if st.debounceTimer != nil {
		st.debounceTimer.Stop()
		st.debounceTimer = nil
	}
	if st.autoSaveTimer != nil {
		st.autoSaveTimer.Stop()
		st.autoSaveTimer = nil
	}
	if st.hudTimer != nil {
		st.hudTimer.Stop()
		st.hudTimer = nil
	}
	st.mu.Unlock()
	if st.srcMenuOpen != nil {
		st.srcMenuOpen.Set(false)
	}
	if st.detachedSrcMenuOpen != nil {
		st.detachedSrcMenuOpen.Set(false)
	}
	if a.videoPlayer != nil {
		st.mu.Lock()
		if st.pendingSeekTarget == a.videoPlayer {
			st.pendingSeekTarget = nil
			st.pendingSeekIssued = false
		}
		st.mu.Unlock()
		a.videoPlayer.Close()
		a.videoPlayer = nil
	}
	if a.node != nil {
		a.node.SetPlaybackActive(false)
	}
}

// progressSnapshot identifies one UI observation, including the load that produced it.
type progressSnapshot struct {
	mid             identity.MediaID
	ed              identity.EditionID
	gen             uint64
	pos, duration   int64
	completed, push bool
	at              time.Time
}

// progressQueue serializes local commits. Each edition keeps only its latest
// pending observation, even when the user deliberately seeks backwards.
type progressQueue struct {
	mu               sync.Mutex
	gen              uint64
	pending          []progressSnapshot
	uncommitted      map[identity.EditionID]progressSnapshot
	done             chan struct{}
	saved            progressSnapshot
	revision, pushed uint64
	pushing, again   bool
	lastAttempt      time.Time
}

// progressWriter keeps callbacks out of the weakly keyed player state.
type progressWriter struct {
	q     *progressQueue
	async func(func())
	write func(progressSnapshot) error
	push  func() bool
}

// resume gives a rapid reopen the latest same-edition seek while SQLite is busy.
// A negative result requests normal timeline resolution from storage.
func (q *progressQueue) resume(cand resolver.Candidate, override int64) int64 {
	if override >= 0 {
		return override
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	p, ok := q.uncommitted[cand.EditionID]
	if !ok || p.mid != cand.MediaID {
		return -1
	}
	if p.completed {
		return 0
	}
	return p.pos
}

// playerWriter captures the UI-owned hooks before dispatching any work.
func (a *App) playerWriter() progressWriter {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var hook func(context.Context)
	if a.mobile != nil {
		hook = a.mobile.pushUserdataFn
	}
	return progressWriter{q: &a.getPlayerState().progress, async: a.runRead, write: func(p progressSnapshot) error {
		wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := a.node.UpdateEditionProgress(wctx, p.mid, p.ed, p.pos, p.duration, p.completed)
		return err
	}, push: func() bool {
		if hook != nil {
			hook(ctx)
			return ctx.Err() == nil
		}
		return a.pushForeground(ctx, 10*time.Second)
	}}
}

// pushDue throttles periodic attempts even offline. Explicit flushes can retry
// immediately because only a successful push advances pushed.
func (q *progressQueue) pushDue(now time.Time, interval time.Duration) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.lastAttempt.IsZero() || now.Sub(q.lastAttempt) >= interval
}

// submit admits observations in UI order and starts at most one local writer.
func (w progressWriter) submit(p progressSnapshot) {
	q := w.q
	q.mu.Lock()
	if p.gen < q.gen {
		q.mu.Unlock()
		return
	}
	q.gen = p.gen
	if q.uncommitted == nil {
		q.uncommitted = make(map[identity.EditionID]progressSnapshot)
	}
	q.uncommitted[p.ed] = p
	q.pending = slices.DeleteFunc(q.pending, func(old progressSnapshot) bool { return old.ed == p.ed })
	q.pending = append(q.pending, p)
	start := q.done == nil
	if start {
		q.done = make(chan struct{})
	}
	q.mu.Unlock()
	if start {
		w.async(w.drain)
	}
}

// drain acknowledges only committed snapshots. A failure stays retryable unless
// another observation for the same edition already superseded it.
func (w progressWriter) drain() {
	q := w.q
	q.mu.Lock()
	for len(q.pending) > 0 {
		p := q.pending[0]
		q.pending = q.pending[1:]
		s := q.saved
		if s.gen != p.gen || s.mid != p.mid || s.ed != p.ed || s.pos != p.pos || s.completed != p.completed {
			q.mu.Unlock()
			err := w.write(p)
			q.mu.Lock()
			if err != nil {
				continue
			}
			q.saved = p
			q.revision++
		}
		if q.uncommitted[p.ed] == p {
			delete(q.uncommitted, p.ed)
		}
		if p.push && q.pushed < q.revision {
			if q.pushing {
				q.again = true
				continue
			}
			q.pushing = true
			q.mu.Unlock()
			w.async(func() { w.pushPending(p.at) })
			q.mu.Lock()
		}
	}
	close(q.done)
	q.done = nil
	q.mu.Unlock()
}

// pushPending never acknowledges commits made while a peer request was in flight.
func (w progressWriter) pushPending(at time.Time) {
	q := w.q
	q.mu.Lock()
	defer q.mu.Unlock()
	for {
		rev := q.revision
		q.lastAttempt = at
		q.again = false
		q.mu.Unlock()
		ok := w.push()
		q.mu.Lock()
		if ok {
			q.pushed = rev
		}
		if !q.again || q.pushed == q.revision {
			q.pushing = false
			return
		}
		at = q.saved.at
	}
}

// flush waits for outstanding local commits and retries failed editions once
// within the same deadline. No UI callbacks or network receipts are required.
func (w progressWriter) flush(timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	q := w.q
	retried := false
	for {
		q.mu.Lock()
		if q.done == nil {
			if len(q.uncommitted) == 0 || retried {
				ok := len(q.uncommitted) == 0
				q.mu.Unlock()
				return ok
			}
			retried = true
			for _, p := range q.uncommitted {
				q.pending = append(q.pending, p)
			}
			q.done = make(chan struct{})
			go w.async(w.drain)
		}
		done := q.done
		q.mu.Unlock()
		select {
		case <-timer.C:
			return false
		case <-done:
		}
	}
}

// flushPlayerProgress runs after both players have queued their final snapshots
// and before Stop cancels the application context.
func (a *App) flushPlayerProgress(timeout time.Duration) bool { return a.playerWriter().flush(timeout) }

// pushForeground reports aggregate peer activity. A zero count can include
// offline or failed peers. Per-peer delivery remains owned by the durable outbox.
func (a *App) pushForeground(parent context.Context, timeout time.Duration) bool {
	ctx, release, ok := a.node.BackgroundWorkContext(parent)
	defer release()
	if !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	applied, err := a.node.PushUserdataAllPeers(ctx)
	return err == nil && ctx.Err() == nil && applied > 0
}

// pushUserdataToPeersAsync pushes pending local userdata_oplog operations to
// all online paired peers in the background without blocking UI rendering.
func (a *App) pushUserdataToPeersAsync() {
	if a.node == nil || (a.ctx != nil && a.ctx.Err() != nil) {
		return
	}
	a.runRead(func() { a.pushForeground(a.ctx, 10*time.Second) })
}

// savePlayerProgress persists the active edition's current playback position
// immediately, delegating to savePlayerProgressAt for deduplication.
func (a *App) savePlayerProgress() {
	if a.videoPlayer == nil {
		return
	}
	a.savePlayerProgressAt(a.desktopEffectivePosition(a.videoPlayer).Milliseconds(), true)
}

// savePlayerProgressSync snapshots the native player synchronously before teardown.
// Only Stop waits for persistence, via flushPlayerProgress.
func (a *App) savePlayerProgressSync() {
	a.savePlayerProgress()
}

// savePlayerProgressPeriodic requests a throttled peer push after local commit.
func (a *App) savePlayerProgressPeriodic(posMs int64) {
	a.savePlayerProgressInternal(posMs, true, false)
}

// savePlayerProgressAt persists posMs for the active (playerMediaID, playerEdID)
// to userdata.db, marking the edition completed at >= 95%.
// Inputs: posMs target timestamp in milliseconds (clamped to duration when known);
// force=true writes immediately and cancels any pending debounce, while
// force=false debounces continuous slider drags.
// Side effects: calls node.UpdateEditionProgress asynchronously when the
// (editionID, posMs, completed) tuple differs from the last saved tuple and
// pushes userdata to online paired peers.
// Notes: omits a redundant App.Refresh because UpdateEditionProgress already
// notifies node subscribers.
func (a *App) savePlayerProgressAt(posMs int64, force bool) {
	a.savePlayerProgressInternal(posMs, force, true)
}

// savePlayerProgressInternal captures an immutable position on the UI thread.
func (a *App) savePlayerProgressInternal(posMs int64, force, pushPeers bool) {
	if a.node == nil || a.playerMediaID == "" || a.playerEdID == "" || posMs <= 0 {
		return
	}
	var durMs int64
	if a.videoPlayer != nil {
		durMs = a.desktopEffectiveDuration(a.videoPlayer).Milliseconds()
	}
	if durMs <= 0 && a.playerActive != nil {
		durMs = a.playerActive.DurationMs
	}
	if durMs > 0 && posMs > durMs {
		posMs = durMs
	}
	mid := a.playerMediaID
	edID := a.playerEdID
	if !force {
		a.schedulePlayerProgressSave(mid, edID, posMs)
		return
	}

	completed := durMs > 0 && float64(posMs)/float64(durMs) >= 0.95
	st := a.getPlayerState()
	st.mu.Lock()
	if st.debounceTimer != nil {
		st.debounceTimer.Stop()
		st.debounceTimer = nil
	}
	gen := st.sessionGen
	st.mu.Unlock()
	now := time.Now()
	push := pushPeers || completed || st.progress.pushDue(now, desktopPeerPushInterval)
	a.playerWriter().submit(progressSnapshot{mid: mid, ed: edID, pos: posMs, duration: durMs, completed: completed, gen: gen, push: push, at: now})
}

// schedulePlayerProgressSave rejects already-posted callbacks after a newer seek or session.
func (a *App) schedulePlayerProgressSave(mid identity.MediaID, edID identity.EditionID, posMs int64) {
	st := a.getPlayerState()
	delay := playerSaveDebounce
	if delay <= 0 {
		a.savePlayerProgressAt(posMs, true)
		return
	}
	st.mu.Lock()
	if st.debounceTimer != nil {
		st.debounceTimer.Stop()
	}
	gen := st.sessionGen
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		if a.ctx != nil && a.ctx.Err() != nil {
			return
		}
		a.laterQuiet(func() {
			st.mu.Lock()
			current := st.sessionGen == gen && st.debounceTimer == timer
			st.mu.Unlock()
			if !current || a.playerMediaID != mid || a.playerEdID != edID {
				return
			}
			a.savePlayerProgressAt(posMs, true)
		})
	})
	st.debounceTimer = timer
	st.mu.Unlock()
}

// isPlayerFullscreen reports whether the docked desktop player is currently in
// edge-to-edge video fullscreen mode (hiding navigation chrome and header).
func (a *App) isPlayerFullscreen() bool {
	if a.page != pagePlayer || a.playerPopped || a.playerMediaID == "" {
		return false
	}
	st := a.getPlayerState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.fullscreen && !st.fullscreenDetached
}

// isDetachedPlayerFullscreen reports whether the popped-out player window is in
// edge-to-edge video fullscreen mode.
func (a *App) isDetachedPlayerFullscreen() bool {
	if !a.playerPopped || a.playerMediaID == "" {
		return false
	}
	st := a.getPlayerState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.fullscreen && st.fullscreenDetached
}

func (a *App) stopPlayerHUDTimer() {
	st := a.getPlayerState()
	st.mu.Lock()
	if st.hudTimer != nil {
		st.hudTimer.Stop()
		st.hudTimer = nil
	}
	st.mu.Unlock()
}

func (a *App) revealPlayerHUD() {
	st := a.getPlayerState()
	if st.hudVisible != nil && !st.hudVisible.Peek() {
		st.hudVisible.Set(true)
	}
	st.mu.Lock()
	fs := st.fullscreen
	if st.hudTimer != nil {
		st.hudTimer.Stop()
		st.hudTimer = nil
	}
	if fs && playerHUDHideDelay > 0 && a.videoPlayer != nil && a.videoPlayer.IsPlaying() {
		st.hudTimer = time.AfterFunc(playerHUDHideDelay, func() {
			if a.ctx != nil && a.ctx.Err() != nil {
				return
			}
			a.laterQuiet(func() {
				cur := a.getPlayerState()
				cur.mu.Lock()
				stillFS := cur.fullscreen
				cur.hudTimer = nil
				cur.mu.Unlock()
				if !stillFS || a.videoPlayer == nil || !a.videoPlayer.IsPlaying() {
					return
				}
				if (cur.hudHover != nil && cur.hudHover.Peek()) ||
					(cur.srcMenuOpen != nil && cur.srcMenuOpen.Peek()) ||
					(cur.detachedSrcMenuOpen != nil && cur.detachedSrcMenuOpen.Peek()) {
					return
				}
				if cur.hudVisible != nil {
					cur.hudVisible.Set(false)
				}
			})
		})
	}
	st.mu.Unlock()
}

// setPlayerFullscreen enters or exits true edge-to-edge video fullscreen for
// either the docked player or the detached player window, toggling OS window
// fullscreen only when the window was not already fullscreen prior to entry.
func (a *App) setPlayerFullscreen(on bool, detached bool) {
	st := a.getPlayerState()
	st.mu.Lock()
	wasFS := st.fullscreen
	wasDetached := st.fullscreenDetached
	prevWinFS := st.prevWindowFS
	if on {
		if a.playerMediaID == "" {
			st.mu.Unlock()
			return
		}
		st.fullscreen = true
		st.fullscreenDetached = detached
	} else {
		st.fullscreen = false
		st.fullscreenDetached = false
		st.prevWindowFS = false
		if st.hudTimer != nil {
			st.hudTimer.Stop()
			st.hudTimer = nil
		}
	}
	st.mu.Unlock()

	if st.hudVisible != nil {
		st.hudVisible.Set(true)
	}
	if !on && st.hudHover != nil {
		st.hudHover.Set(false)
	}

	targetDetached := detached
	if !on {
		targetDetached = wasDetached
	}
	w := a.window
	if targetDetached && a.playerW != nil {
		w = a.playerW
	}
	if w != nil {
		if on {
			if !wasFS {
				already := w.IsFullScreen()
				st.mu.Lock()
				st.prevWindowFS = already
				st.mu.Unlock()
				if !already {
					w.SetFullScreen(true)
				}
			}
		} else if wasFS && !prevWinFS && w.IsFullScreen() {
			w.SetFullScreen(false)
		}
	}
	if on {
		a.revealPlayerHUD()
	}
	a.changed()
}

func (a *App) togglePlayerFullscreen(detached bool) {
	st := a.getPlayerState()
	st.mu.Lock()
	cur := st.fullscreen
	st.mu.Unlock()
	a.setPlayerFullscreen(!cur, detached)
}

func (a *App) onWindowLeaveFullScreen(detached bool) {
	if !detached && a.webPlayerFullscreen() {
		a.webPlayer.fullscreen = false
		a.changed()
		return
	}
	st := a.getPlayerState()
	st.mu.Lock()
	if !st.fullscreen || st.fullscreenDetached != detached {
		st.mu.Unlock()
		return
	}
	st.fullscreen = false
	st.fullscreenDetached = false
	st.prevWindowFS = false
	if st.hudTimer != nil {
		st.hudTimer.Stop()
		st.hudTimer = nil
	}
	st.mu.Unlock()
	if st.hudVisible != nil {
		st.hudVisible.Set(true)
	}
	if st.hudHover != nil {
		st.hudHover.Set(false)
	}
	a.changed()
}

// popOutPlayer opens or focuses the detached secondary player window.
func (a *App) popOutPlayer() {
	if a.playerMediaID == "" {
		return
	}
	if a.isPlayerFullscreen() {
		a.setPlayerFullscreen(false, false)
	}
	a.playerPopped = true
	if a.page == pagePlayer {
		a.popRoute()
	}
	if a.window != nil {
		if a.playerW == nil {
			a.playerW = mygo.NewWindow(mygo.WindowOptions{
				Title:     L.PlayerTitle(),
				Width:     960,
				Height:    600,
				MinWidth:  640,
				MinHeight: 400,
				Content:   ui.View(a.detachedPlayerView),
			})
			a.observeWindow(a.playerW, false)
			a.playerW.OnLeaveFullScreen(func() {
				a.later(func() { a.onWindowLeaveFullScreen(true) })
			})
			w := a.playerW
			a.playerW.OnClose(func(e *mygo.CloseEvent) {
				if a.playerW != w {
					return
				}
				st := a.getPlayerState()
				st.mu.Lock()
				if st.fullscreenDetached {
					st.fullscreen = false
					st.fullscreenDetached = false
					st.prevWindowFS = false
				}
				st.mu.Unlock()
				a.savePlayerProgressSync()
				a.closeVideoPlayer()
				a.playerW = nil
				a.playerPopped = false
				a.changed()
			})
		}
		a.playerW.Show()
		a.playerW.Focus()
	}
	a.changed()
}

// dockPlayer closes the detached player window and returns playback to the main pane.
func (a *App) dockPlayer() {
	if a.isDetachedPlayerFullscreen() {
		a.setPlayerFullscreen(false, true)
	}
	if a.playerW != nil {
		w := a.playerW
		a.playerW = nil
		w.Close()
	}
	if a.page != pagePlayer {
		a.pushRoute()
		a.cancelRefresh()
	}
	a.playerPopped = false
	a.page = pagePlayer
	a.changed()
}

func (a *App) playerHeaderMeta() (title, sub, edition string) {
	title = L.PlayerTitle()
	sub = L.PlayerSubtitle()
	if a.workDetail != nil && a.workDetail.Work.MediaID == a.playerMediaID {
		w := a.workDetail.Work
		code := strings.TrimSpace(w.Code)
		if code != "" {
			title = code
			if !a.prefs.PrivacyBlur && strings.TrimSpace(w.Title) != "" {
				sub = strings.TrimSpace(w.Title)
			} else {
				sub = ""
			}
		} else {
			title = a.displayTitle(displayTitle(w.Title, "", L.PlayerTitle()))
			sub = ""
		}
		for _, ed := range a.workDetail.Editions {
			if ed.Edition.EditionID == a.playerEdID {
				edition = localizedEditionLabel(ed.Edition.Label)
				break
			}
		}
		if a.playerActive != nil && a.playerActive.PartNumber > 0 {
			if edition != "" {
				edition += fmt.Sprintf(" · #%d", a.playerActive.PartNumber)
			} else {
				edition = fmt.Sprintf("#%d", a.playerActive.PartNumber)
			}
		}
		return title, sub, edition
	}
	if lbl, ok := a.workLabels[a.playerMediaID]; ok {
		code := strings.TrimSpace(lbl.Code)
		if code != "" {
			title = code
			if !a.prefs.PrivacyBlur && strings.TrimSpace(lbl.Title) != "" {
				sub = strings.TrimSpace(lbl.Title)
			} else {
				sub = ""
			}
		} else if strings.TrimSpace(lbl.Title) != "" {
			title = a.displayTitle(lbl.Title)
			sub = ""
		}
	}
	return title, sub, edition
}

// playerPage renders the inline desktop player view inside the main window pane,
// preserving the default in-pane experience with a pop-out button anytime.
func (a *App) playerPage() {
	p := a.pal()
	st := a.getPlayerState()
	title, sub, edLabel := a.playerHeaderMeta()
	hasMedia := a.playerMediaID != ""
	a.paneHeader(paneHead{
		lead: func() {
			if hasMedia {
				a.iconBtn("pl-back-detail", icArrowLeft, L.ActionBack(), false, func() {
					a.back()
				})
				return
			}
			ui.Icon(icPlay).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText))
		},
		title: title,
		sub:   sub,
		badge: func() {
			if edLabel != "" {
				statusPill(p, "accent", edLabel)
			}
		},
		actions: func() {
			a.playerQualityChip("pl-src-menu-btn", st.srcMenuOpen, false)
			popBtn := btn(p, btnOpts{
				key:      "pl-popout",
				icon:     icWindow,
				variant:  btnGhost,
				small:    true,
				disabled: !hasMedia || a.playerPopped,
				onClick:  func() { a.popOutPlayer() },
			})
			popBtn.Label(L.PlayerPopOut()).Tooltip(L.PlayerPopOut())

			a.playerExternalHeaderBtn(p, "pl-ext")
		},
	})
	a.playerSurface(false)
}

// detachedPlayerView renders the reactive secondary player window content,
// subscribing to a.rev and accent changes so video state, errors, sources,
// locale, and theme updates propagate cleanly.
func (a *App) detachedPlayerView() {
	a.watchPlaybackDisplay(true)
	ui.Watch(func() string {
		a.rev.Get()
		return a.prefs.Accent
	}, func(acc, _ string) {
		applyDesktopThemes(acc)
	})
	type detachedKey struct {
		rev  uint64
		lang string
		fs   bool
	}
	show(a, func() detachedKey {
		return detachedKey{
			rev:  a.rev.Get(),
			lang: a.effectiveLanguage(),
			fs:   a.isDetachedPlayerFullscreen(),
		}
	}, func(k detachedKey) {
		if a.locked {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Button(L.SettingsAppLock()).OnClick(a.Focus) })
			return
		}
		p := a.pal()
		st := a.getPlayerState()
		title, sub, edLabel := a.playerHeaderMeta()
		rootBg := p.pane
		if k.fs {
			rootBg = s.Hex("#09090B")
		}
		ui.Column().Key("pl-detached-root").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(rootBg)).Children(func() {
			if !k.fs {
				ui.Row().Style(
					s.Width(s.Fill), s.Height(46), s.Padding(0, 12), s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Text(title).Style(
						s.FontSize(14), s.FontWeight(600), s.TextColor(p.text),
						s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1),
					)
					if sub != "" {
						ui.Text(sub).Style(
							s.FontSize(fontSmall), s.TextColor(p.muted),
							s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(4),
						)
					}
					ui.Box().Style(s.Grow(1), s.MinWidth(4), s.Shrink(1))
					if edLabel != "" {
						ui.Box().Style(s.MinWidth(0), s.Shrink(2), s.Overflow(s.Clip)).Children(func() {
							statusPill(p, "accent", edLabel)
						})
					}
					a.playerQualityChip("pl-det-src-menu-btn", st.detachedSrcMenuOpen, true)
					a.playerExternalHeaderBtn(p, "pl-det-ext")
					dockBtn := btn(p, btnOpts{
						key:     "pl-dock",
						icon:    icDock,
						label:   L.ActionDockPlayer(),
						variant: btnDefault,
						small:   true,
						onClick: func() { a.dockPlayer() },
					})
					dockBtn.Tooltip(L.ActionDockPlayer())
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
			}
			a.playerSurface(true)
		})
	})
}

func (a *App) playerExternalHeaderBtn(p *palette, key string) {
	path := a.playerFilePath
	streamURL := a.playerStream
	extBtn := btn(p, btnOpts{
		key:      key,
		icon:     icExternal,
		variant:  btnGhost,
		small:    true,
		disabled: path == "" && streamURL == "",
		onClick: func() {
			a.savePlayerProgress()
			if path != "" {
				_ = mygo.Shell.OpenPath(path)
			} else if streamURL != "" {
				a.handoffStream(streamURL)
			}
		},
	})
	extBtn.Label(L.PlayerExternal()).Tooltip(L.PlayerExternal())
}

func (a *App) playerHasMenuOptions() bool {
	if a.playerMediaID == "" {
		return false
	}
	if len(a.playerSources) > 0 || a.playerActive != nil {
		return true
	}
	return a.workDetail != nil && a.workDetail.Work.MediaID == a.playerMediaID && len(a.workDetail.Editions) > 1
}

func (a *App) playerShortQuality() (label string, dotTone string) {
	dotTone = "muted"
	if a.playerActive == nil {
		return L.PlayerQualityAndSource(), dotTone
	}
	if a.playerActive.IsLocal {
		dotTone = "ok"
	} else {
		dotTone = "sync"
	}
	var parts []string
	codec := a.playerActive.VideoCodec
	if a.playerActive.Mode == resolver.ModeLiveTranscode {
		height := a.playerActive.MaxHeight
		if height <= 0 {
			height = 720
		}
		if a.playerActive.Height > 0 {
			height = min(height, a.playerActive.Height)
		}
		parts = append(parts, fmt.Sprintf("%dp", height))
		codec = "h264"
	} else if res := formatResolutionTag(a.playerActive.Width, a.playerActive.Height); res != "" {
		parts = append(parts, res)
	}
	if vc := m3CodecLabel(codec); vc != "" {
		parts = append(parts, vc)
	}
	if len(parts) == 0 {
		return L.PlayerOriginal(), dotTone
	}
	return strings.Join(parts, " · "), dotTone
}

func (a *App) playerQualityChip(key string, openSig *ui.Signal[bool], detached bool) {
	if !a.playerHasMenuOptions() || openSig == nil {
		return
	}
	p := a.pal()
	label, tone := a.playerShortQuality()
	dotCol, _, _ := toneColors(p, tone)
	anchor := ui.ButtonBase().Key(key).Label(L.PlayerQualityAndSource()).Tooltip(L.PlayerQualityAndSource()).Style(
		s.Height(28), s.Padding(0, 10), s.Radius(999), s.NoShrink(true),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
		s.Hover(s.Of(s.Background(p.surface2), s.BorderColor(p.borderStrong))),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol), s.NoShrink(true))
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.NoWrap(true))
			ui.Icon(icChevronDown).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.NoShrink(true))
		})
	}).OnClick(func() {
		openSig.Set(!openSig.Peek())
	})

	prefix := "pm"
	if detached {
		prefix = "pmd"
	}
	ui.PopoverBase(anchor, openSig, func(panel ui.Element) {
		panel.Style(
			s.Width(296), s.Padding(6), s.Radius(radiusCard),
			s.Background(s.RGBA(24, 24, 27, 0.96)),
			s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
			s.Shadow(sheetShadow),
		)
		a.playerQualityMenu(prefix, openSig)
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

func (a *App) playerQualityMenu(prefix string, openSig *ui.Signal[bool]) {
	fg := s.Hex("#F4F4F5")
	muted := s.Hex("#A1A1AA")
	okDot := s.Hex("#22C55E")
	syncDot := s.Hex("#3B82F6")
	okCheck := s.Hex("#6EE7A0")
	rowHover := s.RGBA(255, 255, 255, 0.09)
	rowOn := s.RGBA(255, 255, 255, 0.14)
	sepCol := s.RGBA(255, 255, 255, 0.10)

	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Text(L.PlayerQualityAndSource()).Style(
			s.FontSize(11.5), s.FontWeight(600), s.TextColor(muted), s.Padding(6, 10, 4, 10),
		)
		for i, src := range a.playerSources {
			cand := src
			active := a.playerActive != nil && a.playerActive.SourceID == cand.SourceID &&
				(cand.Mode != resolver.ModeLiveTranscode || a.playerActive.MaxHeight == cand.MaxHeight)
			dot := syncDot
			if cand.IsLocal {
				dot = okDot
			}
			title := strings.TrimSpace(cand.NodeName)
			if title == "" {
				title = a.machineName()
			}
			if cand.IsLocal && cand.Mode == resolver.ModeDirectPlay {
				title = L.PlayerOriginalQuality()
			}
			if cand.PartNumber > 0 {
				title = fmt.Sprintf("#%d · %s", cand.PartNumber, title)
			}
			var subParts []string
			if cand.IsLocal {
				subParts = append(subParts, a.machineName())
			}
			if res := formatResolutionTag(cand.Width, cand.Height); res != "" {
				subParts = append(subParts, res)
			}
			if vc := m3CodecLabel(cand.VideoCodec); vc != "" {
				subParts = append(subParts, vc)
			}
			if !cand.IsLocal && cand.RTTMs > 0 {
				subParts = append(subParts, fmt.Sprintf("%d ms", cand.RTTMs))
			}
			rowBg := s.Transparent
			if active {
				rowBg = rowOn
			}
			itemKey := fmt.Sprintf("%s-src-%s-%d", prefix, cand.SourceID, i)
			ui.ButtonBase().Key(itemKey).Label(title).Style(
				s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
				s.Background(rowBg), s.Hover(s.Background(rowHover)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dot), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"))
						if len(subParts) > 0 {
							ui.Text(strings.Join(subParts, " · ")).Style(s.FontSize(11.5), s.TextColor(muted), s.SingleLine(true), s.Ellipsis("…"))
						}
					})
					if active {
						ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(okCheck), s.NoShrink(true))
					}
				})
			}).OnClick(func() {
				openSig.Set(false)
				a.getPlayerState().retriedCurrent = false
				a.playerFailedNodes = nil
				a.savePlayerProgress()
				if active := a.playerActive; active != nil {
					if cand.PartNumber != active.PartNumber {
						a.startCandidateSessionAt(cand, 0)
						return
					}
					if canContinuePlayback(*active, cand) {
						a.startCandidateSessionAt(cand, a.desktopRecoveryResumeMs())
						return
					}
				}
				a.startCandidateSession(cand)
			})
		}

		if a.playerActive != nil {
			type modeOpt struct {
				key    string
				label  string
				mode   string
				height int
			}
			opts := []modeOpt{
				{key: "dp", label: L.PlayerOriginal(), mode: resolver.ModeDirectPlay, height: 0},
				{key: "ds", label: L.MobDirectStream(), mode: resolver.ModeDirectStream, height: 0},
				{key: "720", label: L.PlayerLive720p(), mode: resolver.ModeLiveTranscode, height: 720},
				{key: "480", label: L.PlayerLive480p(), mode: resolver.ModeLiveTranscode, height: 480},
			}
			if len(a.playerSources) > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(sepCol), s.Margin(4, 6))
			}
			ui.Text(L.PlayerQuality()).Style(
				s.FontSize(11.5), s.FontWeight(600), s.TextColor(muted), s.Padding(4, 10, 4, 10),
			)
			for _, mo := range opts {
				opt := mo
				if opt.mode != resolver.ModeDirectPlay && !a.playerActive.SourceCanTranscode {
					continue
				}
				isCur := a.playerActive.Mode == opt.mode && (opt.height == 0 || a.playerActive.MaxHeight == opt.height)
				rowBg := s.Transparent
				if isCur {
					rowBg = rowOn
				}
				ui.ButtonBase().Key(prefix+"-mode-"+opt.key).Label(opt.label).Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Radius(radiusCtl),
					s.Background(rowBg), s.Hover(s.Background(rowHover)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(muted), s.NoShrink(true))
						ui.Text(opt.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.Grow(1))
						if isCur {
							ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(okCheck), s.NoShrink(true))
						}
					})
				}).OnClick(func() {
					openSig.Set(false)
					var curPos int64
					if a.videoPlayer != nil {
						curPos = a.desktopEffectivePosition(a.videoPlayer).Milliseconds()
					}
					a.savePlayerProgressAt(curPos, true)
					next := *a.playerActive
					next.Mode = opt.mode
					next.MaxHeight = opt.height
					next.MaxBitrateKbps = 0
					a.getPlayerState().retriedCurrent = false
					a.playerFailedNodes = nil
					a.startCandidateSessionAt(next, curPos)
				})
			}
		}

		if a.workDetail != nil && a.workDetail.Work.MediaID == a.playerMediaID && len(a.workDetail.Editions) > 1 {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(sepCol), s.Margin(4, 6))
			ui.Text(L.PlayerOtherEditions()).Style(
				s.FontSize(11.5), s.FontWeight(600), s.TextColor(muted), s.Padding(4, 10, 4, 10),
			)
			for _, ed := range a.workDetail.Editions {
				edID := ed.Edition.EditionID
				active := edID == a.playerEdID
				rowBg := s.Transparent
				if active {
					rowBg = rowOn
				}
				edLbl := localizedEditionLabel(ed.Edition.Label)
				ui.ButtonBase().Key(prefix+"-ed-"+string(edID)).Label(edLbl).Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Radius(radiusCtl),
					s.Background(rowBg), s.Hover(s.Background(rowHover)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Icon(icLayers).Style(s.Width(15), s.Height(15), s.TextColor(muted), s.NoShrink(true))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(edLbl).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"))
							if ed.Edition.DurationMs > 0 {
								ui.Text(fmtDurationMs(ed.Edition.DurationMs)).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(muted))
							}
						})
						if active {
							ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(okCheck), s.NoShrink(true))
						}
					})
				}).OnClick(func() {
					openSig.Set(false)
					if !active {
						a.openPlayer(a.playerMediaID, edID)
					}
				})
			}
			ui.Text(L.PlayerSeparateTimeline()).Style(
				s.FontSize(11), s.TextColor(muted), s.Padding(4, 10, 4, 10),
			)
		}
	})
}

func (a *App) playerSurface(detached bool) {
	p := a.pal()
	if a.playerMediaID == "" {
		ui.Column().Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(24),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.MaxWidth(520)).Children(func() {
				emptyBox(p, icPlayFilled, L.PlayerSubtitle(), L.PlayerNoMedia(), func() { ui.Button(L.LibraryReturn()).OnClick(func() { a.Focus(); a.navigateTo(pageLibrary) }) })
			})
		})
		return
	}

	st := a.getPlayerState()
	fs := (detached && a.isDetachedPlayerFullscreen()) || (!detached && a.isPlayerFullscreen())
	cinemaBg := s.Hex("#09090B")
	hudFg := s.RGBA(255, 255, 255, 0.92)
	hudMuted := s.RGBA(255, 255, 255, 0.62)
	hudHover := s.RGBA(255, 255, 255, 0.16)
	hudChip := s.RGBA(255, 255, 255, 0.14)
	outerPad := float32(12)
	frameRad := float32(radiusCard)
	outerGap := float32(8)
	if detached || fs {
		outerPad = 0
		frameRad = 0
		outerGap = 0
	}

	renderStage := func() {
		stage := ui.Box().Key("pl-stage").Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(cinemaBg),
		)
		stage.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				a.togglePlayerFullscreen(detached)
			} else if fs && ev.Kind == ui.PointerPress {
				a.revealPlayerHUD()
			}
		})
		stage.Children(func() {
			type stageKey struct {
				player *ui.VideoPlayer
				hasErr bool
				errMsg string
			}
			ui.DynamicOn(func() stageKey {
				a.rev.Get()
				hasVP := a.videoPlayer != nil
				hasErr := hasVP && a.videoPlayer.Err() != nil
				return stageKey{player: a.videoPlayer, hasErr: hasErr, errMsg: a.playerErr}
			}, func(k stageKey) {
				if k.player != nil && !k.hasErr {
					ui.Video(k.player).Fit(ui.Contain).Style(
						s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(cinemaBg),
					)
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(cinemaBg),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24),
				).Children(func() {
					if k.player == nil && k.errMsg == "" {
						ui.Spinner().Style(s.Width(24), s.Height(24), s.TextColor(p.accent))
						return
					}
					msg := k.errMsg
					if msg == "" {
						msg = L.PlayerLoadError()
					}
					ui.Icon(icAlertTriangle).Style(s.Width(32), s.Height(32), s.TextColor(p.warnDot))
					ui.Text(msg).Style(s.FontSize(fontBody), s.TextColor(hudFg), s.TextAlign(s.Center), s.MaxWidth(420))
					if a.node != nil && a.playerMediaID != "" {
						ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.PaddingTop(4)).Children(func() {
							btn(p, btnOpts{
								key:     "pl-retry",
								icon:    icRefresh,
								label:   L.ActionRetry(),
								variant: btnPrimary,
								small:   true,
								onClick: func() { a.retryDesktopPlayback() },
							})
							if a.playerFilePath != "" || a.playerStream != "" {
								path := a.playerFilePath
								streamURL := a.playerStream
								btn(p, btnOpts{
									key:     "pl-err-ext",
									icon:    icExternal,
									label:   L.PlayerExternal(),
									variant: btnDefault,
									small:   true,
									onClick: func() {
										a.savePlayerProgress()
										if path != "" {
											_ = mygo.Shell.OpenPath(path)
										} else if streamURL != "" {
											a.handoffStream(streamURL)
										}
									},
								})
							}
						})
					}
				})
			})
		})
	}

	renderBottomHUD := func() {
		hudBg := s.RGBA(12, 14, 20, 0.94)
		if fs {
			hudBg = s.RGBA(9, 9, 11, 0.78)
		}
		if !fs {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.RGBA(255, 255, 255, 0.08)))
		}
		hud := ui.Column().Style(
			s.Width(s.Fill), s.Padding(10, 18, 14, 18), s.Gap(8),
			s.Background(hudBg),
		)
		if fs {
			hud.OnHover(func(in bool) {
				if st.hudHover != nil {
					st.hudHover.Set(in)
				}
				a.revealPlayerHUD()
			})
		}
		hud.Children(func() {
			if a.videoPlayer != nil {
				vp := a.videoPlayer
				ui.Watch(func() bool {
					return vp.Ready()
				}, func(ready, _ bool) {
					if ready {
						a.tryApplyDesktopPendingSeek(vp)
					}
				})
				ui.Watch(func() float64 {
					dur := a.desktopEffectiveDuration(vp)
					if dur <= 0 {
						return 0
					}
					frac := float64(a.desktopEffectivePosition(vp)) / float64(dur)
					if frac < 0 {
						return 0
					}
					if frac > 1 {
						return 1
					}
					return frac
				}, func(next, _ float64) {
					if a.playerSeekSig.Peek() != next {
						a.playerSeekSig.Set(next)
					}
				})
				ui.Slider(a.playerSeekSig, 0, 1).Key("pl-seek").Label(L.PlayerTitle()).Style(
					s.Width(s.Fill),
				).OnChange(func() {
					if dur := a.desktopEffectiveDuration(vp); dur > 0 {
						target := time.Duration(a.playerSeekSig.Peek() * float64(dur))
						a.seekDesktopPlayer(vp, target, false)
					}
				})
			}

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				if a.videoPlayer != nil {
					vp := a.videoPlayer
					playerHudIconBtn("pl-back10", icRewind10, L.PlayerRewind10(), 20, hudFg, hudHover, func() {
						next := max(a.desktopEffectivePosition(vp)-10*time.Second, 0)
						a.seekDesktopPlayer(vp, next, true)
						a.changed()
					})

					playBtn := ui.ButtonBase().Key("pl-toggle").Label(func() string {
						if vp.IsPlaying() {
							return L.PlayerPause()
						}
						return L.PlayerPlay()
					}).Tooltip(func() string {
						if vp.IsPlaying() {
							return L.PlayerPause()
						}
						return L.PlayerPlay()
					}).Style(
						s.Width(42), s.Height(42), s.Radius(21), s.NoShrink(true),
						s.Background(hudChip), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Icon(func() *ui.SVG {
							if vp.IsPlaying() {
								return icPause
							}
							return icPlayFilled
						}).Style(s.Width(20), s.Height(20), s.TextColor(s.Hex("#FFFFFF")))
					})
					playBtn.OnClick(func() {
						if vp.Err() != nil {
							a.retryDesktopPlayback()
							return
						}
						if vp.IsPlaying() {
							vp.Pause()
							a.savePlayerProgress()
							if a.node != nil {
								a.node.SetPlaybackActive(false)
							}
						} else {
							vp.Play()
							if a.node != nil {
								a.node.SetPlaybackActive(true)
							}
						}
						a.changed()
					})

					playerHudIconBtn("pl-fwd10", icForward10, L.PlayerForward10(), 20, hudFg, hudHover, func() {
						next := a.desktopEffectivePosition(vp) + 10*time.Second
						if dur := a.desktopEffectiveDuration(vp); dur > 0 && next > dur {
							next = dur
						}
						a.seekDesktopPlayer(vp, next, true)
						a.changed()
					})

					muteIc, muteLbl := icVolume, L.PlayerMute()
					if vp.Muted() {
						muteIc, muteLbl = icVolumeX, L.PlayerUnmute()
					}
					playerHudIconBtn("pl-mute", muteIc, muteLbl, 18, hudFg, hudHover, func() {
						nextMuted := !vp.Muted()
						vp.SetMuted(nextMuted)
						a.persistDesktopPlayerVolume(a.playerVolSig.Peek(), nextMuted, true)
						a.changed()
					})

					ui.Slider(a.playerVolSig, 0, 1).Key("pl-vol").Label(L.PlayerVolume()).Style(
						s.Width(84), s.NoShrink(true),
					).OnChange(func() {
						v := a.playerVolSig.Peek()
						vp.SetVolume(v)
						nextMuted := vp.Muted()
						if v > 0 && nextMuted {
							nextMuted = false
							vp.SetMuted(false)
							a.changed()
						}
						a.persistDesktopPlayerVolume(v, nextMuted, false)
					})

					ui.Text(func() string {
						return formatClock(a.desktopEffectivePosition(vp)) + " / " + formatClock(a.desktopEffectiveDuration(vp))
					}).Style(
						s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(hudMuted),
						s.PaddingLeft(10), s.NoWrap(true), s.NoShrink(true),
					)
				}

				ui.Box().Style(s.Grow(1))

				if a.videoPlayer != nil {
					vp := a.videoPlayer
					rate := a.playerRates[a.playerRateIdx%len(a.playerRates)]
					ui.ButtonBase().Key("pl-speed").Label(L.PlayerSpeed()).Tooltip(L.PlayerSpeed()).Style(
						s.Height(28), s.Padding(0, 10), s.Radius(999), s.NoShrink(true),
						s.Background(hudChip), s.Hover(s.Background(hudHover)),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Textf("%.2g×", rate).Style(
							s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(hudFg), s.NoWrap(true),
						)
					}).OnClick(func() {
						a.playerRateIdx = (a.playerRateIdx + 1) % len(a.playerRates)
						vp.SetRate(a.playerRates[a.playerRateIdx])
						a.changed()
					})

					subBtn := ui.ButtonBase().Key("pl-sub").Label(L.PlayerSubtitles()).Tooltip(L.PlayerExternalTracksHint()).Disabled(true).Style(
						s.Width(34), s.Height(34), s.Radius(17), s.NoShrink(true),
						s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Icon(icSubtitles).Style(s.Width(18), s.Height(18), s.TextColor(hudMuted))
					})
					_ = subBtn

					playerHudIconBtn("pl-pip", icPip, L.PlayerPip(), 18, hudFg, hudHover, func() {
						vp.TogglePictureInPicture()
					})
				}

				fsIc, fsLbl := icMaximize, L.PlayerFullscreen()
				if fs {
					fsIc, fsLbl = icMinimize, L.PlayerExitFullscreen()
				}
				playerHudIconBtn("pl-fs", fsIc, fsLbl, 18, hudFg, hudHover, func() {
					a.togglePlayerFullscreen(detached)
				})
			})
		})
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(outerPad), s.Gap(outerGap)).Children(func() {
		if !a.locked && (detached || !a.hasOverlayOpen()) {
			ui.Shortcut(0, ui.KeyF, func() {
				a.togglePlayerFullscreen(detached)
			})
			if fs && detached {
				ui.Shortcut(0, ui.KeyEscape, func() {
					if a.getPlayerState().detachedSrcMenuOpen.Peek() {
						a.getPlayerState().detachedSrcMenuOpen.Set(false)
						return
					}
					a.setPlayerFullscreen(false, true)
				})
			}
			if a.videoPlayer != nil {
				a.bindPlayerShortcuts(a.videoPlayer, detached)
			}
		}

		if fs {
			fsBox := ui.Box().Key("pl-fs-frame").Style(
				s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				s.Background(cinemaBg), s.Overflow(s.Clip),
			)
			fsBox.OnPointerMove(func(_, _ float32) {
				a.revealPlayerHUD()
			})
			menuSig := st.srcMenuOpen
			if detached {
				menuSig = st.detachedSrcMenuOpen
			}
			showHUD := func() bool {
				if st.hudVisible != nil && st.hudVisible.Get() {
					return true
				}
				if st.hudHover != nil && st.hudHover.Get() {
					return true
				}
				if menuSig != nil && menuSig.Get() {
					return true
				}
				return a.videoPlayer != nil && !a.videoPlayer.IsPlaying()
			}
			fsBox.Children(func() {
				renderStage()
				ui.Show(showHUD, func() {
					title, sub, edLabel := a.playerHeaderMeta()
					topBar := ui.Row().Key("pl-fs-top").Style(
						s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
						s.Padding(14, 18), s.Align(s.Center), s.Gap(10),
						s.Background(s.RGBA(9, 9, 11, 0.72)),
					)
					topBar.OnHover(func(in bool) {
						if st.hudHover != nil {
							st.hudHover.Set(in)
						}
						a.revealPlayerHUD()
					})
					topBar.Children(func() {
						ui.Text(title).Style(
							s.FontSize(14), s.FontWeight(600), s.TextColor(hudFg),
							s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1),
						)
						if sub != "" {
							ui.Text(sub).Style(
								s.FontSize(fontSmall), s.TextColor(hudMuted),
								s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(4),
							)
						}
						ui.Box().Style(s.Grow(1), s.MinWidth(4), s.Shrink(1))
						if edLabel != "" {
							ui.Box().Style(s.MinWidth(0), s.Shrink(2), s.Overflow(s.Clip)).Children(func() {
								statusPill(p, "accent", edLabel)
							})
						}
						a.playerQualityChip("pl-fs-src-menu-btn", menuSig, detached)
						playerHudIconBtn("pl-fs-exit-top", icMinimize, L.PlayerExitFullscreen(), 18, hudFg, hudHover, func() {
							a.setPlayerFullscreen(false, detached)
						})
					})
					ui.Box().Key("pl-fs-bottom").Style(
						s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0),
					).Children(renderBottomHUD)
				})
			})
			return
		}

		// Unified dark cinema frame holding the video stage and icon-only HUD.
		ui.Column().Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(cinemaBg), s.Radius(frameRad), s.Overflow(s.Clip),
		).Children(func() {
			renderStage()
			renderBottomHUD()
		})

		if !detached {
			ui.Text(L.PlayerShortcutsHint()).Style(s.FontSize(11), s.TextColor(p.faint), s.Padding(0, 4))
		}
	})
}

// watchPlaybackDisplay follows the desktop player from its window root, independent
// of HUD visibility. Only the window currently hosting playback controls the request.
func (a *App) watchPlaybackDisplay(detached bool) {
	c := ui.Current()
	hidden := c.WindowHidden()
	// Bind the clock to the owning window and player, independently of HUD rebuilds.
	ui.DynamicOn(func() *ui.VideoPlayer {
		a.rev.Get()
		vp := a.videoPlayer
		if vp == nil || a.playerActive == nil || a.playerPopped != detached || hidden.Get() || a.locked || a.nav.playerPaused || !detached && (a.page != pagePlayer || a.showSetup() || a.webPlayerActive()) {
			return nil
		}
		if vp.Err() == nil && (!vp.IsPlaying() || vp.Ended() || a.playerActive.IsLocal || vp.Muted() && c.Preferences().ReduceMotion) {
			return nil
		}
		return vp
	}, func(vp *ui.VideoPlayer) {
		if vp == nil {
			return
		}
		load := &a.getPlayerState().desktop
		load.stall = playbackStall{}
		var cancel func()
		var tick func()
		tick = func() {
			if a.videoPlayer != vp || a.playerActive == nil || a.playerPopped != detached || a.quitting || a.ctx.Err() != nil {
				return
			}
			if a.locked || a.screenLocked || a.suspended || hidden.Get() || a.nav.playerPaused || load.cancel != nil || vp.Err() == nil && !vp.IsPlaying() {
				load.stall = playbackStall{}
			} else {
				bytes, interrupted, denied := load.playbackProgress(a.node)
				pos := a.desktopEffectivePosition(vp).Milliseconds()
				if denied || vp.Err() != nil || load.stall.observe(c.Now(), pos, bytes, 0, !vp.Ready(), isPipeTranscodeCandidate(a.playerActive, a.playerStream), interrupted) {
					a.recoverDesktopPlayback(denied)
					return
				}
				if load.stall.sustained() {
					a.getPlayerState().retriedCurrent = false
					a.playerFailedNodes = nil
				}
			}
			cancel = c.After(250*time.Millisecond, tick)
		}
		cancel = c.After(250*time.Millisecond, tick)
		ui.OnCleanup(func() { cancel() })
	})
	ui.Effect(func() {
		a.rev.Get()
		if a.playerPopped != detached || !detached && a.webPlayerActive() {
			return
		}
		vp := a.videoPlayer
		visible := detached || (a.page == pagePlayer && !a.showSetup())
		a.setPlaybackAwake(visible && !hidden.Get() && vp != nil && vp.Ready() && vp.IsPlaying() && vp.Err() == nil)
	})
	ui.OnCleanup(func() {
		if a.playerPopped == detached {
			a.setPlaybackAwake(false)
		}
	})
}

func (a *App) bindPlayerShortcuts(vp *ui.VideoPlayer, detached bool) {
	ui.Shortcut(0, ui.KeySpace, func() {
		if vp.IsPlaying() {
			vp.Pause()
			a.savePlayerProgress()
			if a.node != nil {
				a.node.SetPlaybackActive(false)
			}
		} else {
			vp.Play()
			if a.node != nil {
				a.node.SetPlaybackActive(true)
			}
		}
		a.changed()
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		next := max(a.desktopEffectivePosition(vp)-10*time.Second, 0)
		a.seekDesktopPlayer(vp, next, true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		next := a.desktopEffectivePosition(vp) + 10*time.Second
		if dur := a.desktopEffectiveDuration(vp); dur > 0 && next > dur {
			next = dur
		}
		a.seekDesktopPlayer(vp, next, true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		v := min(a.playerVolSig.Peek()+0.1, 1)
		a.playerVolSig.Set(v)
		vp.SetVolume(v)
		nextMuted := vp.Muted()
		if v > 0 && nextMuted {
			nextMuted = false
			vp.SetMuted(false)
		}
		a.persistDesktopPlayerVolume(v, nextMuted, true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		v := max(a.playerVolSig.Peek()-0.1, 0)
		a.playerVolSig.Set(v)
		vp.SetVolume(v)
		a.persistDesktopPlayerVolume(v, vp.Muted(), true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyM, func() {
		nextMuted := !vp.Muted()
		vp.SetMuted(nextMuted)
		a.persistDesktopPlayerVolume(a.playerVolSig.Peek(), nextMuted, true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyBracketLeft, func() {
		if a.playerRateIdx > 0 {
			a.playerRateIdx--
			vp.SetRate(a.playerRates[a.playerRateIdx])
			a.changed()
		}
	})
	ui.Shortcut(0, ui.KeyBracketRight, func() {
		if a.playerRateIdx+1 < len(a.playerRates) {
			a.playerRateIdx++
			vp.SetRate(a.playerRates[a.playerRateIdx])
			a.changed()
		}
	})
}

func playerHudIconBtn(key string, ic *ui.SVG, label string, iconSize float32, fg, hoverBg s.Color, onClick func()) ui.Element {
	el := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		s.Width(34), s.Height(34), s.Radius(17), s.NoShrink(true),
		s.Background(s.Transparent), s.Hover(s.Background(hoverBg)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Icon(ic).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(fg))
	})
	if onClick != nil {
		el.OnClick(onClick)
	}
	return el
}

// formatSourceCandidateLabel builds a concise localized display caption for a
// playback candidate combining its device name, delivery mode, and video codec.
func formatSourceCandidateLabel(cand resolver.Candidate) string {
	var mode string
	switch cand.Mode {
	case resolver.ModeDirectPlay:
		mode = L.MobDirectPlay()
	case resolver.ModeDirectStream:
		mode = L.MobDirectStream()
	case resolver.ModeLiveTranscode:
		mode = L.MobLiveTranscode()
	default:
		mode = string(cand.Mode)
	}
	parts := make([]string, 0, 3)
	if n := strings.TrimSpace(cand.NodeName); n != "" {
		parts = append(parts, n)
	}
	if mode != "" {
		parts = append(parts, mode)
	}
	if vc := m3CodecLabel(cand.VideoCodec); vc != "" {
		parts = append(parts, vc)
	}
	return strings.Join(parts, " · ")
}

// formatClock formats d as H:MM:SS when >= 1 hour or MM:SS otherwise.
func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}
