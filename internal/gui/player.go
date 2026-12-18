package gui

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

const playerSaveDebounceDefault = 350 * time.Millisecond

// playerSaveDebounce controls the delay before persisting a continuous slider
// seek position so scrubbing emits one write instead of one per pointer frame.
var playerSaveDebounce = playerSaveDebounceDefault

// playerSaveState holds per-App player HUD signals and progress-save
// deduplication state without extending App's exported struct layout.
type playerSaveState struct {
	mu                  sync.Mutex
	hasSaved            bool
	lastEdID            identity.EditionID
	lastPosMs           int64
	lastCompleted       bool
	debounceTimer       *time.Timer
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

func (a *App) openPlayerWithPreferred(mid identity.MediaID, edID identity.EditionID, preferred *resolver.Candidate) {
	a.savePlayerProgress()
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
	st.srcMenuOpen.Set(false)
	st.detachedSrcMenuOpen.Set(false)

	if a.prefs.PlayerDetached {
		a.popOutPlayer()
	} else {
		a.playerPopped = false
		a.page = pagePlayer
		a.changed()
	}

	if a.node == nil || mid == "" {
		return
	}
	policy := a.prefs.effectiveSourcePolicy()
	a.async(func() {
		sources, err := a.node.ResolvePlaybackSources(a.ctx, mid, edID, policy)
		if preferred != nil {
			if err != nil || len(sources) == 0 {
				sources = []resolver.Candidate{*preferred}
			}
			a.later(func() { a.playerSources = sources })
			a.startCandidateSession(*preferred)
			return
		}
		if err != nil || len(sources) == 0 {
			a.later(func() { a.playerErr = L.PlayerNoMedia() })
			return
		}
		a.later(func() { a.playerSources = sources })
		a.startCandidateSession(sources[0])
	})
}

func (a *App) startCandidateSession(cand resolver.Candidate) {
	a.startCandidateSessionAt(cand, -1)
}

func (a *App) startCandidateSessionAt(cand resolver.Candidate, overrideResumeMs int64) {
	a.async(func() {
		sess, err := a.node.OpenPlaybackSession(a.ctx, cand, a.apiAddr)
		if err != nil {
			a.later(func() {
				if !a.tryDesktopFailover(cand, 0) {
					a.playerErr = L.PlayerLoadError()
				}
			})
			return
		}
		resumeMs := overrideResumeMs
		if resumeMs < 0 {
			resumeMs = 0
			if prog, err := a.node.Store().GetEditionProgress(a.ctx, cand.EditionID); err == nil && !prog.Completed && prog.PositionMs > 0 {
				resumeMs = prog.PositionMs
			}
		}
		a.later(func() {
			a.closeVideoPlayer()
			cp := cand
			a.playerActive = &cp
			a.playerEdID = cand.EditionID
			a.playerFilePath = sess.LocalPath
			a.playerStream = sess.StreamURL
			a.playerErr = ""

			if a.prefs.ExternalPlayerDefault {
				if sess.LocalPath != "" {
					_ = mygo.Shell.OpenPath(sess.LocalPath)
					return
				}
				if sess.StreamURL != "" {
					_ = mygo.Shell.OpenExternal(sess.StreamURL)
					return
				}
			}

			var vp *ui.VideoPlayer
			var openErr error
			if sess.StreamURL != "" {
				vp, openErr = video.OpenURL(sess.StreamURL)
			} else {
				vp, openErr = video.Open(sess.LocalPath)
			}
			if openErr != nil {
				if !a.tryDesktopFailover(cand, resumeMs) {
					a.playerErr = L.PlayerLoadError()
				}
				return
			}
			a.videoPlayer = vp
			if resumeMs > 0 {
				vp.Seek(time.Duration(resumeMs) * time.Millisecond)
			}
			vp.Play()
			if a.node != nil {
				a.node.SetPlaybackActive(true)
			}
		})
	})
}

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
		if !a.playerFailedNodes[c.NodeID] {
			remaining = append(remaining, c)
		}
	}
	activeEd := identity.Edition{
		MediaID:    failed.MediaID,
		EditionID:  failed.EditionID,
		CutKind:    failed.CutKind,
		DurationMs: failed.DurationMs,
	}
	dec := resolver.ResolveFailoverWithCaps(
		remaining,
		failed.NodeID,
		activeEd,
		a.prefs.effectiveSourcePolicy(),
		false,
		desktopClientCaps(),
	)
	if dec.Candidate == nil {
		return false
	}
	nextResume := int64(-1)
	if dec.ResumeAllowed && posMs > 0 {
		nextResume = posMs
	}
	a.startCandidateSessionAt(*dec.Candidate, nextResume)
	return true
}

// closeVideoPlayer releases the active native VideoPlayer on the main thread
// and cancels any pending debounced progress-save timer.
func (a *App) closeVideoPlayer() {
	st := a.getPlayerState()
	st.mu.Lock()
	if st.debounceTimer != nil {
		st.debounceTimer.Stop()
		st.debounceTimer = nil
	}
	st.mu.Unlock()
	if st.srcMenuOpen != nil {
		st.srcMenuOpen.Set(false)
	}
	if st.detachedSrcMenuOpen != nil {
		st.detachedSrcMenuOpen.Set(false)
	}
	if a.videoPlayer != nil {
		a.videoPlayer.Close()
		a.videoPlayer = nil
	}
	if a.node != nil {
		a.node.SetPlaybackActive(false)
	}
}

// savePlayerProgress persists the active edition's current playback position
// immediately, delegating to savePlayerProgressAt for deduplication.
func (a *App) savePlayerProgress() {
	if a.videoPlayer == nil {
		return
	}
	a.savePlayerProgressAt(a.videoPlayer.Position().Milliseconds(), true)
}

// savePlayerProgressAt persists posMs for the active (playerMediaID, playerEdID)
// to userdata.db, marking the edition completed at >= 95%.
// Inputs: posMs target timestamp in milliseconds (clamped to duration when known);
// force=true writes immediately and cancels any pending debounce, while
// force=false debounces continuous slider drags.
// Side effects: calls node.UpdateEditionProgress asynchronously when the
// (editionID, posMs, completed) tuple differs from the last saved tuple.
// Notes: omits a redundant App.Refresh because UpdateEditionProgress already
// notifies node subscribers.
func (a *App) savePlayerProgressAt(posMs int64, force bool) {
	if a.node == nil || a.playerMediaID == "" || a.playerEdID == "" || posMs <= 0 {
		return
	}
	var durMs int64
	if a.videoPlayer != nil {
		durMs = a.videoPlayer.Duration().Milliseconds()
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
	if st.hasSaved && st.lastEdID == edID && st.lastPosMs == posMs && st.lastCompleted == completed {
		st.mu.Unlock()
		return
	}
	st.hasSaved = true
	st.lastEdID = edID
	st.lastPosMs = posMs
	st.lastCompleted = completed
	st.mu.Unlock()

	node := a.node
	ctx := a.ctx
	a.async(func() {
		if _, err := node.UpdateEditionProgress(ctx, mid, edID, posMs, durMs, completed); err != nil {
			st.mu.Lock()
			if st.lastEdID == edID && st.lastPosMs == posMs && st.lastCompleted == completed {
				st.hasSaved = false
			}
			st.mu.Unlock()
		}
	})
}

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
	st.debounceTimer = time.AfterFunc(delay, func() {
		if a.ctx != nil && a.ctx.Err() != nil {
			return
		}
		a.laterQuiet(func() {
			if a.playerMediaID != mid || a.playerEdID != edID {
				return
			}
			a.savePlayerProgressAt(posMs, true)
		})
	})
	st.mu.Unlock()
}

// popOutPlayer opens or focuses the detached secondary player window.
func (a *App) popOutPlayer() {
	if a.playerMediaID == "" {
		return
	}
	a.playerPopped = true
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
			a.playerW.OnClose(func(e *mygo.CloseEvent) {
				a.savePlayerProgress()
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
	if a.playerW != nil {
		a.playerW.Close()
		a.playerW = nil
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
				edition = ed.Edition.Label
				break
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
					a.openWork(a.playerMediaID)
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
	c := ui.Current()
	ui.Watch(func() string {
		a.rev.Get()
		return a.prefs.Accent
	}, func(acc, _ string) {
		applyDesktopThemes(c, acc)
	})
	type detachedKey struct {
		rev  uint64
		lang string
	}
	show(a, func() detachedKey {
		return detachedKey{
			rev:  a.rev.Get(),
			lang: a.effectiveLanguage(c),
		}
	}, func(detachedKey) {
		p := a.pal()
		st := a.getPlayerState()
		title, sub, edLabel := a.playerHeaderMeta()
		ui.Column().Key("pl-detached-root").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(46), s.Padding(0, 12), s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text), s.NoWrap(true), s.NoShrink(true))
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
				} else {
					ui.Box().Style(s.Grow(1))
				}
				if edLabel != "" {
					statusPill(p, "accent", edLabel)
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
				_ = mygo.Shell.OpenExternal(streamURL)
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
	if a.playerActive.Mode == resolver.ModeLiveTranscode && a.playerActive.MaxHeight > 0 {
		parts = append(parts, fmt.Sprintf("%dp", a.playerActive.MaxHeight))
	} else if res := formatResolutionTag(a.playerActive.Width, a.playerActive.Height); res != "" {
		parts = append(parts, res)
	}
	if vc := m3CodecLabel(a.playerActive.VideoCodec); vc != "" {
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
				a.savePlayerProgress()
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
						curPos = a.videoPlayer.Position().Milliseconds()
					}
					a.savePlayerProgressAt(curPos, true)
					next := *a.playerActive
					next.Mode = opt.mode
					next.MaxHeight = opt.height
					next.MaxBitrateKbps = 0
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
				edLbl := ed.Edition.Label
				if edLbl == "" {
					edLbl = L.PlayerOriginal()
				}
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
				emptyBox(p, icPlayFilled, L.PlayerSubtitle(), L.PlayerNoMedia(), nil)
			})
		})
		return
	}

	cinemaBg := s.Hex("#09090B")
	hudFg := s.RGBA(255, 255, 255, 0.92)
	hudMuted := s.RGBA(255, 255, 255, 0.62)
	hudHover := s.RGBA(255, 255, 255, 0.16)
	hudChip := s.RGBA(255, 255, 255, 0.14)
	outerPad := float32(12)
	frameRad := float32(radiusCard)
	if detached {
		outerPad = 0
		frameRad = 0
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(outerPad), s.Gap(8)).Children(func() {
		if a.videoPlayer != nil && (detached || (!a.settingsOpen && !a.paletteOpen && !a.locked)) {
			vp := a.videoPlayer
			a.bindPlayerShortcuts(vp, detached)
		}

		// Unified dark cinema frame holding the video stage and icon-only HUD.
		ui.Column().Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(cinemaBg), s.Radius(frameRad), s.Overflow(s.Clip),
		).Children(func() {
			type stageKey struct {
				hasVP  bool
				hasErr bool
				errMsg string
			}
			ui.DynamicOn(func() stageKey {
				a.rev.Get()
				hasVP := a.videoPlayer != nil
				hasErr := hasVP && a.videoPlayer.Err() != nil
				return stageKey{hasVP: hasVP, hasErr: hasErr, errMsg: a.playerErr}
			}, func(k stageKey) {
				if k.hasVP && !k.hasErr && a.videoPlayer != nil {
					ui.Video(a.videoPlayer).Fit(ui.Contain).Style(
						s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(cinemaBg),
					)
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(cinemaBg),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24),
				).Children(func() {
					if !k.hasVP && k.errMsg == "" {
						ui.Spinner().Style(s.Width(24), s.Height(24), s.TextColor(p.accent))
						return
					}
					msg := k.errMsg
					if msg == "" {
						msg = L.PlayerLoadError()
					}
					ui.Icon(icAlertTriangle).Style(s.Width(32), s.Height(32), s.TextColor(p.warnDot))
					ui.Text(msg).Style(s.FontSize(fontBody), s.TextColor(hudFg), s.TextAlign(s.Center), s.MaxWidth(420))
				})
			})

			// Sleek bottom HUD: timeline slider + universal icon-only transport controls.
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.RGBA(255, 255, 255, 0.08)))
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(10, 18, 14, 18), s.Gap(8),
				s.Background(s.RGBA(12, 14, 20, 0.94)),
			).Children(func() {
				if a.videoPlayer != nil {
					vp := a.videoPlayer
					ui.Watch(func() float64 {
						dur := vp.Duration()
						if dur <= 0 {
							return 0
						}
						frac := float64(vp.Position()) / float64(dur)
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
						if dur := vp.Duration(); dur > 0 {
							target := time.Duration(a.playerSeekSig.Peek() * float64(dur))
							vp.Seek(target)
							a.savePlayerProgressAt(target.Milliseconds(), false)
						}
					})
				}

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					if a.videoPlayer != nil {
						vp := a.videoPlayer
						playerHudIconBtn("pl-back10", icRewind10, L.PlayerRewind10(), 20, hudFg, hudHover, func() {
							next := max(vp.Position()-10*time.Second, 0)
							vp.Seek(next)
							a.savePlayerProgressAt(next.Milliseconds(), true)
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
							next := vp.Position() + 10*time.Second
							if dur := vp.Duration(); dur > 0 && next > dur {
								next = dur
							}
							vp.Seek(next)
							a.savePlayerProgressAt(next.Milliseconds(), true)
							a.changed()
						})

						muteIc, muteLbl := icVolume, L.PlayerMute()
						if vp.Muted() {
							muteIc, muteLbl = icVolumeX, L.PlayerUnmute()
						}
						playerHudIconBtn("pl-mute", muteIc, muteLbl, 18, hudFg, hudHover, func() {
							vp.SetMuted(!vp.Muted())
							a.changed()
						})

						ui.Slider(a.playerVolSig, 0, 1).Key("pl-vol").Label(L.PlayerVolume()).Style(
							s.Width(84), s.NoShrink(true),
						).OnChange(func() {
							v := a.playerVolSig.Peek()
							vp.SetVolume(v)
							if v > 0 && vp.Muted() {
								vp.SetMuted(false)
								a.changed()
							}
						})

						ui.Text(func() string {
							return formatClock(vp.Position()) + " / " + formatClock(vp.Duration())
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
							ui.Text(fmt.Sprintf("%.2g×", rate)).Style(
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

					playerHudIconBtn("pl-fs", icMaximize, L.PlayerFullscreen(), 18, hudFg, hudHover, func() {
						w := a.window
						if detached && a.playerW != nil {
							w = a.playerW
						}
						if w != nil {
							w.ToggleFullScreen()
						}
					})
				})
			})
		})

		if !detached {
			ui.Text(L.PlayerShortcutsHint()).Style(s.FontSize(11), s.TextColor(p.faint), s.Padding(0, 4))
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
		next := max(vp.Position()-10*time.Second, 0)
		vp.Seek(next)
		a.savePlayerProgressAt(next.Milliseconds(), true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		next := vp.Position() + 10*time.Second
		if dur := vp.Duration(); dur > 0 && next > dur {
			next = dur
		}
		vp.Seek(next)
		a.savePlayerProgressAt(next.Milliseconds(), true)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		v := min(a.playerVolSig.Peek()+0.1, 1)
		a.playerVolSig.Set(v)
		vp.SetVolume(v)
		if v > 0 && vp.Muted() {
			vp.SetMuted(false)
		}
		a.changed()
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		v := max(a.playerVolSig.Peek()-0.1, 0)
		a.playerVolSig.Set(v)
		vp.SetVolume(v)
		a.changed()
	})
	ui.Shortcut(0, ui.KeyM, func() {
		vp.SetMuted(!vp.Muted())
		a.changed()
	})
	ui.Shortcut(0, ui.KeyF, func() {
		w := a.window
		if detached && a.playerW != nil {
			w = a.playerW
		}
		if w != nil {
			w.ToggleFullScreen()
		}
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
