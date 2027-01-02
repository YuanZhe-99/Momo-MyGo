package gui

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/egoist/mygo/ui"
)

// TestWebsitePlaybackHandoff keeps login challenges inside the app and
// limits external playback handoff to the selected website-only item.
func TestWebsitePlaybackHandoff(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.async = func(func()) {}
	a.onlineModel()
	a.saveSite(webmedia.Jable, "video.example.com", true)
	item := sampleOnlineFilm(webmedia.Jable, 8)
	var opened []string
	a.getManageState().openExternalFn = func(raw string) error { opened = append(opened, raw); return nil }
	a.playWeb(item, "en")
	p := a.webPlayer
	ctx := p.ctx
	a.webFailure(p, webmedia.ErrWebsite)
	a.webFailure(p, webmedia.ErrWebsite)
	if a.webPlayerActive() || ctx.Err() == nil || len(opened) != 1 || opened[0] != "https://video.example.com/videos/sample-8/" {
		t.Fatal("website handoff did not restore the caller")
	}
	opened = nil
	for _, reason := range []error{webmedia.ErrVerification, online.ErrUnauthorized} {
		a.playWeb(item, "en")
		a.webFailure(a.webPlayer, reason)
		if !a.webPlayerActive() || len(opened) != 0 {
			t.Fatal("login was handed off to an unrelated browser profile")
		}
		a.closeWebPlayer()
	}
	a.playWeb(item, "en")
	p = a.webPlayer
	a.webFailure(p, webmedia.ErrRestricted)
	a.enterLock()
	a.webFailure(p, webmedia.ErrWebsite)
	if len(opened) != 0 {
		t.Fatal("restricted or stale request opened a browser")
	}
}

// TestWebPlaybackContinuity checks replacement, delayed native ticks, direction
// changes, session-only resume and cancellation without contacting a real site.
func TestWebPlaybackContinuity(t *testing.T) {
	a := New(nil, "", t.TempDir())
	defer a.Stop()
	a.onlineModel()
	var jobs []func()
	a.async = func(job func()) { jobs = append(jobs, job) }
	item := sampleOnlineFilm(webmedia.MissAV, 1)
	a.setSiteEnabled(item.Ref.AdapterID, false)
	a.playWeb(item, "en")
	if len(jobs) != 0 {
		t.Fatal("disabled source resolved")
	}
	a.setSiteEnabled(item.Ref.AdapterID, true)
	a.playWeb(item, "en")
	p := a.webPlayer
	first := p.ctx
	base := time.Unix(12, 0)
	a.observeWebPosition(p, 2*time.Minute, item.Duration, true, false, false, base)
	a.webFailure(p, online.ErrExpired)
	if first.Err() == nil || len(jobs) != 2 {
		t.Fatal("expiry left stale work or failed to refresh")
	}
	a.observeWebPosition(p, 0, item.Duration, false, true, false, base)
	a.webFailure(p, online.ErrExpired)
	if p.ctx.Err() == nil || len(jobs) != 2 {
		t.Fatal("unbounded expiry loop")
	}
	a.webPlayerBack()
	if a.webResume(item) != 2*time.Minute {
		t.Fatal("early zero erased retry position")
	}
	if a.webResume(sampleOnlineFilm(webmedia.Jable, 1)) != 0 {
		t.Fatal("resume crossed sites")
	}
	changed := item
	changed.Duration += time.Minute
	if a.webResume(changed) != 0 {
		t.Fatal("changed timeline inherited resume")
	}
	a.playWeb(item, "en")
	p = a.webPlayer
	decoder := &recoveryExoMock{}
	p.exo = decoder
	a.seekWeb(p, time.Minute)
	a.seekWeb(p, 40*time.Second)
	a.observeWebPosition(p, time.Minute, item.Duration, true, false, false, base)
	a.observeWebPosition(p, 41*time.Second, item.Duration, true, false, false, base)
	if len(decoder.seeks) != 2 || decoder.seeks[1] != 40000 {
		t.Fatal("intentional backward seek lost")
	}
	a.observeWebPosition(p, 0, item.Duration, true, false, false, p.seekAt.Add(2*time.Second))
	if len(decoder.seeks) != 3 || decoder.seeks[2] != 41000 {
		t.Fatal("decoder rewind after optimistic acknowledgement was not corrected")
	}
	a.pauseWebPlayer()
	if p.ctx.Err() == nil || decoder.pauses != 1 {
		t.Fatal("background kept a decoder or request alive")
	}
	a.webPlayerBack()
	if a.webResume(item) != 41*time.Second {
		t.Fatal("last seek did not survive")
	}
	a.setSiteEnabled(item.Ref.AdapterID, false)
	if a.webResume(item) != 0 {
		t.Fatal("revoked site retained resume")
	}
	a.setSiteEnabled(item.Ref.AdapterID, true)
	a.playWeb(item, "en")
	pending := a.webPlayer.ctx
	a.enterLock()
	if pending.Err() == nil || a.webPlayerActive() {
		t.Fatal("lock kept a request alive")
	}
	for _, job := range jobs {
		job()
	}
	if a.webPlayerActive() {
		t.Fatal("obsolete results reopened the player")
	}
}

// TestWebPlayerRecommendations exercises resizing, privacy and the return path from a related film.
func TestWebPlayerRecommendations(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		t.Run(fmt.Sprint(mobile), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			w, h := float32(1180), float32(720)
			if mobile {
				w, h = 390, 844
				a.ensureMobile()
			}
			o := a.onlineModel()
			item := sampleOnlineFilm(webmedia.MissAV, 1)
			for i := 2; i <= 11; i++ {
				item.Related = append(item.Related, sampleOnlineFilm(webmedia.MissAV, i))
			}
			parent := newOnlineRoute(webmedia.MissAV, "detail")
			parent.film = item
			parent.accept(onlineResponse{films: []webmedia.Film{item}}, false)
			o.push(parent)
			async := a.async
			a.async = func(func()) {}
			a.playWeb(item, "en")
			a.async = async
			p := a.webPlayer
			vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: item.Duration})
			if err != nil {
				t.Fatal(err)
			}
			p.vp = vp
			vp.Play()
			tt := ui.NewTester(func() { a.webPlayerPage(mobile) }, w, h)
			defer tt.Close()
			frame := func() { tt.Frame(); tt.Frame() }
			frame()
			next := item.Related[0]
			if _, ok := tt.Find(next.Title); !ok {
				t.Fatal("related film missing from player")
			}
			shoot(t, tt, fmt.Sprint("web-recommendations-", w))
			before, ok := tt.Find(L.PlayerFullscreen())
			if !ok || !vp.Playing() {
				t.Fatal("expected active playback with visible controls")
			}
			lookup := p.ctx
			if err := tt.Click(L.ActionFavorite()); err != nil {
				t.Fatal(err)
			}
			frame()
			if _, ok := tt.Find(L.ActionUnfavorite()); !ok || !vp.Playing() || lookup.Err() != nil || a.webPlayer != p {
				t.Fatal("saving the current film failed or interrupted playback")
			}
			if err := tt.Click(L.WebHideRelated()); err != nil {
				t.Fatal(err)
			}
			frame()
			after, ok := tt.Find(L.PlayerFullscreen())
			if !ok || !vp.Playing() || tt.HasText(next.Title) || mobile && after.Y <= before.Y || !mobile && after.X <= before.X {
				t.Fatalf("collapsing did not enlarge the player: %v -> %v", before, after)
			}
			shoot(t, tt, fmt.Sprint("web-collapsed-", w))
			a.webFullscreen(p, true)
			frame()
			if _, ok := tt.Find(L.WebShowRelated()); ok || !a.webPlayerBack() {
				t.Fatal("fullscreen retained the recommendation control or lost Back")
			}
			frame()
			if tt.HasText(next.Title) {
				t.Fatal("leaving fullscreen forgot the collapsed state")
			}
			if err := tt.Click(L.WebShowRelated()); err != nil {
				t.Fatal(err)
			}
			frame()
			if !tt.HasText(next.Title) || !vp.Playing() || lookup.Err() != nil || a.webPlayer != p || p.ctx != lookup {
				t.Fatal("restoring recommendations lost the list or restarted playback")
			}
			a.webFullscreen(p, true)
			frame()
			if tt.HasText(next.Title) || !a.webPlayerBack() || a.webPlayer != p {
				t.Fatal("fullscreen did not isolate and restore the original player")
			}
			a.prefs.PrivacyBlur = true
			a.changed()
			frame()
			if _, ok := tt.Find(L.WebHideRelated()); ok || tt.HasText(next.Title) {
				t.Fatal("private recommendation was exposed")
			}
			a.prefs.PrivacyBlur = false
			a.changed()
			tt.Resize(h, w)
			frame()
			if err := tt.Click(next.Title); err != nil {
				t.Fatal(err)
			}
			frame()
			if a.webPlayerActive() || p.ctx.Err() == nil || o.top().film.Ref != next.Ref || parent.selected != next.Ref {
				t.Fatal("recommendation did not retire playback and push its own detail")
			}
			o.pop()
			if o.top() != parent || !parent.restore || parent.selectedSection != "related" {
				t.Fatal("lost the original film or selection")
			}
		})
	}
}

// TestWebPlayerView drives actual controls, including Back priority, privacy,
// retry and canonical website handoff on phone and desktop-sized surfaces.
func TestWebPlayerView(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		t.Run(fmt.Sprint(mobile), func(t *testing.T) {
			a := New(nil, "", t.TempDir())
			defer a.Stop()
			width, height := float32(1024), float32(680)
			if mobile {
				width, height = 390, 844
				a.ensureMobile()
			}
			item := sampleOnlineFilm(webmedia.Jable, 3)
			a.setSiteEnabled(item.Ref.AdapterID, true)
			n := 0
			a.async = func(func()) { n++ }
			a.playWeb(item, "en")
			p := a.webPlayer
			vp, err := ui.NewVideoPlayer(&stubVideoDecoder{dur: item.Duration})
			if err != nil {
				t.Fatal(err)
			}
			p.vp = vp
			p.choices = []online.Stream{{Label: "720p"}, {Label: "480p"}}
			tt := ui.NewTester(func() { a.webPlayerPage(mobile) }, width, height)
			defer tt.Close()
			frame := func() { tt.Frame(); tt.Frame() }
			frame()
			if _, ok := tt.Find(L.WebHideRelated()); ok {
				t.Fatal("player offered an empty list of recommendations")
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				frame()
			}
			click(L.PlayerPause())
			if vp.Playing() {
				t.Fatal("pause ignored")
			}
			click(L.PlayerSpeed())
			if vp.Rate() != 1.25 || vp.Playing() {
				t.Fatal("changing playback speed failed or resumed a paused film")
			}
			if !mobile {
				before := p.position
				click(L.PlayerForward10())
				if p.position != before+10*time.Second {
					t.Fatalf("forward control did not seek by ten seconds: %v -> %v", before, p.position)
				}
				click(L.PlayerRewind10())
				if p.position != before {
					t.Fatalf("rewind control lost the prior position: %v -> %v", before, p.position)
				}
			}
			click(L.PlayerFullscreen())
			click(L.PlayerQualityAndSource())
			shoot(t, tt, fmt.Sprint("web-player-", width))
			click(L.ActionBack())
			if !a.webPlayerFullscreen() {
				t.Fatal("menu Back closed fullscreen")
			}
			click(L.ActionBack())
			if a.webPlayerFullscreen() || !a.webPlayerActive() {
				t.Fatal("fullscreen Back closed video")
			}
			click(L.PlayerQualityAndSource())
			old := p.ctx
			click(L.WebPlayChoice() + " 2 · 480p")
			if old.Err() == nil || n != 2 {
				t.Fatal("choice did not supersede previous load")
			}
			var opened string
			a.getManageState().openExternalFn = func(raw string) error { opened = raw; return errors.New("browser unavailable") }
			a.webFailure(p, webmedia.ErrWebsite)
			if opened != webmedia.Website(webmedia.Jable)+"videos/sample-3/" {
				t.Fatal("automatic handoff missing")
			}
			a.prefs.PrivacyBlur = true
			a.changed()
			frame()
			if tt.HasText(item.Title) {
				t.Fatal("hidden film was exposed")
			}
			shoot(t, tt, fmt.Sprint("web-fallback-", width))
			opened = ""
			a.getManageState().openExternalFn = func(raw string) error { opened = raw; return nil }
			click(L.WebPlaySite())
			if opened != webmedia.Website(webmedia.Jable)+"videos/sample-3/" {
				t.Fatal("handoff must use a canonical item page")
			}
			click(L.ActionRetry())
			if n != 3 {
				t.Fatal("expected a fresh lookup")
			}
			pending := p.ctx
			click(L.ActionBack())
			if pending.Err() == nil || a.webPlayerActive() {
				t.Fatal("exit kept playing")
			}
		})
	}
}
