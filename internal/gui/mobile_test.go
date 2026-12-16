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
			}
		}
	}
}
