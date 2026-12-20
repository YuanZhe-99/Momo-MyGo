package gui

import (
	"testing"
	"time"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// TestDownloadGrantSwitch verifies that the device editor changes only the selected device and library.
func TestDownloadGrantSwitch(t *testing.T) {
	a, n := newTestApp(t, false)
	ctx := t.Context()
	lib, e := n.CreateLibrary(ctx, core.CreateLibraryInput{Name: "Video", Roots: []string{t.TempDir()}})
	if e != nil {
		t.Fatal(e)
	}
	phone, other := identity.NewNodeID(), identity.NewNodeID()
	for _, id := range []identity.NodeID{phone, other} {
		if e = n.Store().UpsertPairedPeer(ctx, storage.PairedPeer{NodeID: id, DisplayName: "Phone", CertSHA256: string(id), Platform: "android/arm64"}); e != nil {
			t.Fatal(e)
		}
	}
	a.Refresh()
	for _, want := range []bool{true, false} {
		w := ui.NewTester(func() { a.peerPermissionsTable(phone) }, 900, 650)
		w.Frame()
		mustClick(t, w, L.DlGrant()+" · Video")
		w.Frame()
		w.Close()
		for _, id := range []identity.NodeID{phone, other} {
			p, err := n.Store().GetPeerLibraryPermission(ctx, id, lib.LibraryID)
			if err != nil || p.CanDownload != (id == phone && want) || p.CanPlay || p.CanSync || p.CanBrowse {
				t.Fatal("incorrect grant", p, err)
			}
		}
	}
}

// TestDownloadEntrypoints checks actual navigation, actionable errors and edits across a host refresh.
func TestDownloadEntrypoints(t *testing.T) {
	defer i18n.SetLocaleFunc(nil)
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		i18n.SetLocaleFunc(func() string { return lang })
		for _, device := range []string{"desktop", "phone", "tablet"} {
			t.Run(device+"/"+lang, func(t *testing.T) {
				a, n := newTestApp(t, false)
				if _, e := n.CreateLibrary(t.Context(), core.CreateLibraryInput{Name: "Video", Roots: []string{t.TempDir()}}); e != nil {
					t.Fatal(e)
				}
				a.Refresh()
				var w *ui.Tester
				if device == "desktop" {
					a.page = pageTasks
					w = ui.NewTester(a.view, 1200, 800)
				} else {
					a.ensureMobile().tab = mobTabSettings
					n.Downloads.Engine.Mobile = true
					width, height := float32(390), float32(844)
					if device == "tablet" {
						width, height = 1000, 780
					}
					w = ui.NewTester(a.MobileView, width, height)
				}
				defer w.Close()
				w.SetLocale(lang)
				w.Frame()
				mustClick(t, w, L.DlTitle())
				w.Frame()
				wait := func(label string) {
					t.Helper()
					for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
						w.Frame()
						if _, ok := w.Find(label); ok {
							return
						}
						time.Sleep(4 * time.Millisecond)
					}
					t.Fatal("missing control", label, w.Texts())
				}
				wait(L.DlLocalDevice() + " · Video")
				if e := w.Focus(L.DlLink()); e != nil {
					t.Fatal(e)
				}
				w.Type("file:///clip.mp4")
				a.Refresh()
				a.changed()
				w.Frame()
				mustClick(t, w, L.DlAdd())
				wait(L.DlInvalid())
				shoot(t, w, "download-"+device+"-"+lang)
				if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 0 {
					t.Fatal("invalid source queued", rows, e)
				}
				mustClick(t, w, L.DlSettings())
				wait(L.DlConcurrency())
				shoot(t, w, "options-"+device+"-"+lang)
				if len(w.Untracked()) > 0 || len(w.StaticEffects()) > 0 {
					t.Error(w.Untracked(), w.StaticEffects())
				}
			})
		}
	}
}
