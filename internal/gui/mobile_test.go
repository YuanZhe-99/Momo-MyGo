package gui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestMobileAdaptiveShellPhoneFoldableTabletAndLocales(t *testing.T) {
	if isMobileSplitLayout(390, 844, androidhost.Posture{}) {
		t.Fatal("phone 390x844 must not use 2-pane split")
	}
	if !isMobileSplitLayout(860, 760, androidhost.Posture{}) {
		t.Fatal("unfolded foldable 860x760 must use 2-pane split")
	}
	if !isMobileSplitLayout(1280, 800, androidhost.Posture{}) {
		t.Fatal("tablet 1280x800 must use 2-pane split")
	}

	sizes := []struct {
		name string
		w, h float32
	}{
		{"phone", 390, 844},
		{"foldable", 860, 760},
		{"tablet", 1280, 800},
	}
	locales := []string{"en", "zh-Hans", "zh-Hant", "ja"}
	defer i18n.SetLocaleFunc(nil)

	for _, loc := range locales {
		i18n.SetLocaleFunc(func() string { return loc })
		for _, sz := range sizes {
			t.Run(loc+"/"+sz.name, func(t *testing.T) {
				a, _ := newTestApp(t, true)
				a.Refresh()
				ms := a.ensureMobile()
				tt := ui.NewTester(a.MobileView, sz.w, sz.h)
				tt.SetLocale(loc)
				tt.Frame()

				if loc == "en" && sz.name == "foldable" {
					if len(a.catalogPage.Items) > 0 {
						a.selectedWork = a.catalogPage.Items[0].MediaID
						a.Refresh()
						a.changed()
						tt.Frame()
					}
					shoot(t, tt, "m01-foldable-split-en")
				}

				// Switch to Nodes tab and verify pairing controls.
				ms.tab = mobTabNodes
				a.changed()
				tt.Frame()
				if !tt.HasText(L.In(loc).MobConnectedNodes()) {
					t.Fatalf("locale=%s size=%s: Nodes tab missing %q", loc, sz.name, L.In(loc).MobConnectedNodes())
				}
				if loc == "en" && sz.name == "phone" {
					shoot(t, tt, "m01-phone-nodes-en")
					ms.tab = mobTabSettings
					a.changed()
					tt.Frame()
					shoot(t, tt, "m03-phone-settings-en")
				}
			})
		}
	}
}

func TestMobileLibraryDetailPlayerAndRemoteActions(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.Refresh()
	ms := a.ensureMobile()
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	tt := ui.NewTester(a.MobileView, 390, 844)
	tt.SetLocale("en")
	tt.Frame()

	if len(a.catalogPage.Items) == 0 {
		t.Fatal("expected seeded catalog items")
	}
	shoot(t, tt, "m00-phone-library-en")
	// Open work detail on Phone.
	a.openMobileWork(a.catalogPage.Items[0].MediaID)
	tt.Frame()
	if !tt.HasText(L.In("en").MobPlaybackSources()) || !tt.HasText(L.In("en").MobRemoteActions()) {
		t.Fatal("Mobile detail missing Playback sources or Remote PC actions")
	}
	shoot(t, tt, "m02-phone-detail-en")

	// Launch full-screen Mobile Player (Media3 / ExoPlayer view).
	ms.playing = true
	a.changed()
	tt.Frame()
	if !tt.HasText("MEDIA3 / EXOPLAYER") || !tt.HasText(L.In("en").MobDirectPlay()) {
		t.Fatal("Mobile player missing Media3 stage or Direct Play switcher")
	}
	shoot(t, tt, "m02-phone-player-en")
}
