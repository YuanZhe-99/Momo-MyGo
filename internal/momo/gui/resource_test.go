package gui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/download"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/egoist/mygo/ui"
)

// sampleResource models an offline listing without a usable tracker or remote page.
func sampleResource(n int, title string) webmedia.Resource {
	return webmedia.Resource{Magnet: online.Magnet{Ref: online.Ref{AdapterID: webmedia.Mag18, ItemID: fmt.Sprint(n)}, Title: title, URI: online.NewLink(fmt.Sprintf("magnet:?xt=urn:btih:%040x", n))}, Quality: "1080p"}
}

// TestResourceFailureStaysInApp checks that a failed resource request can be
// retried without offering an external sign-in or opening the system browser.
func TestResourceFailureStaysInApp(t *testing.T) {
	for _, width := range []float32{1240, 390} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, _ := newTestApp(t, false)
			a.getManageState().openExternalFn = func(string) error { t.Fatal("external handoff from resource search"); return nil }
			for _, problem := range []error{webmedia.ErrVerification, webmedia.ErrRestricted, online.ErrUnauthorized} {
				tries := 0
				w := ui.NewTester(func() {
					v := resourceView{App: a, r: &resourceState{}, p: a.pal(), mobile: width == 390}
					ui.Column().Children(func() { v.failure(problem, func() { tries++ }) })
				}, width, 844)
				defer w.Close()
				w.Frame()
				for _, item := range w.AccessAll() {
					if item.Role == ui.RoleButton && item.Name != L.DlRetry() {
						t.Fatalf("unexpected resource action %q", item.Name)
					}
				}
				mustClick(t, w, L.DlRetry())
				if tries != 1 {
					t.Fatal("local retry did not run exactly once")
				}
			}
		})
	}
}

// TestResourceMerge checks repeated pages, alternate encodings, match order and unknown measurements.
func TestResourceMerge(t *testing.T) {
	const code = "MOMO-104"
	for _, tc := range []struct {
		title string
		rank  int
	}{{"MOMO-104 Synthetic title 1080p", 0}, {"MOMO-104 Synthetic sample", 1}, {"MOMO-104 uncut", 1}, {"MOMO-105 1080p", 2}} {
		if got := resourceRank(code, sampleResource(0, tc.title)); got != tc.rank {
			t.Errorf("%s match rank %d, want %d", tc.title, got, tc.rank)
		}
	}
	a, b, c, d := sampleResource(0, code), sampleResource(1, code+" uncut"), sampleResource(2, "MOMO-105"), sampleResource(3, code+" clip")
	zero, many, size := 0, 99, int64(3<<30)
	a.Seeders = &zero
	b.Seeders = &many
	c.Seeders = &many
	a.SizeBytes = &size
	l := newResourceList(code)
	l.merge([]*resourceRow{checkResource(c, code), checkResource(b, code), checkResource(d, code), checkResource(a, code)}, "", "page2")
	other := sampleResource(4, "duplicate")
	other.URI = online.NewLink("magnet:?xt=urn:btih:" + strings.Repeat("A", 32))
	l.merge([]*resourceRow{checkResource(a, code), checkResource(other, code)}, "page2", "page2")
	rows := l.visible(nil, "", "", "match", false)
	if len(rows) != 4 || l.next != "" || len(rows[0].refs) != 2 || rows[0].Ref != a.Ref || rows[1].Ref != d.Ref || rows[2].Ref != b.Ref || rows[3].Ref != c.Ref {
		t.Fatal("identity, cursor or rank mismatch")
	}
	if len(l.visible(nil, "1080p", "m", "size", false)) != 1 || len(l.visible(nil, "", "s", "size", false)) != 0 {
		t.Fatal("unknown size entered a size band")
	}
	if len(l.visible(map[string]download.Item{rows[0].key: {Task: download.Task{ID: "queued"}}}, "", "", "seeds", true)) != 3 {
		t.Fatal("queue filter")
	}
	a.Ref.AdapterID = "other"
	if checkResource(a, code) != nil {
		t.Fatal("cross-source listing accepted")
	}
	b.URI = online.NewLink("magnet:?xt=urn:btmh:bad")
	if !checkResource(b, code).unsupported {
		t.Fatal("unsupported listing selectable")
	}
}

// TestResourceFlow drives actual search, cancel, confirm and queue controls without any network activity.
func TestResourceFlow(t *testing.T) {
	for _, size := range []struct {
		device string
		w, h   float32
		mobile bool
	}{{"desktop", 1440, 900, false}, {"narrow", 1024, 768, false}, {"phone", 390, 844, true}, {"fold", 900, 720, true}} {
		t.Run(size.device, func(t *testing.T) {
			a, n := newTestApp(t, false)
			_, e := n.CreateLibrary(t.Context(), core.CreateLibraryInput{Name: "Synthetic target", Roots: []string{t.TempDir()}})
			if e != nil {
				t.Fatal(e)
			}
			a.Refresh()
			view := a.view
			if size.mobile {
				view = a.MobileView
			}
			w := ui.NewTester(view, size.w, size.h)
			defer w.Close()
			w.Frame()
			click := func(k string) { t.Helper(); mustClick(t, w, k); w.Frame(); w.Frame() }
			wait := func(label string) {
				t.Helper()
				for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
					w.Frame()
					if _, ok := w.Find(label); ok {
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
				t.Fatal("missing control", label, w.Texts())
			}
			const key, code, title = "film:one", "MOMO-104", "Synthetic title"
			a.findResources(key, code, title)
			w.Frame()
			if !a.siteClient().Status(webmedia.Mag18).Checked.IsZero() {
				t.Fatal("opening a draft submitted a request")
			}
			click(L.MagUseTitle())
			click(L.ActionCancel())
			a.findResources(key, code, title)
			w.Frame()
			if f, ok := w.AccessByRole(ui.RoleTextField, L.MagQuery()); !ok || f.Value != title {
				t.Fatal("cancel lost query", w.Texts())
			}
			click(L.MagUseCode())

			fixture := sampleResource(0, code+" Synthetic title 1080p")
			calls := 0
			a.resources.search = func(ctx context.Context, q webmedia.Query) (online.Page[webmedia.Resource], error) {
				calls++
				if q.Source != webmedia.Mag18 || q.Channel != "search" || q.Text != code || q.Cursor != "" || q.Term.Ref != (online.Ref{}) {
					t.Fatal("unexpected query")
				}
				items := []webmedia.Resource{fixture}
				for i := 1; i < 9; i++ {
					r := sampleResource(i, fmt.Sprintf("MOMO-104 clip %d", i))
					if i == 2 {
						r.Title = code + " uncut"
					}
					if i == 3 {
						r.Title = "MOMO-105 Synthetic title"
					}
					if i == 4 {
						r.Title = code + ".iso"
					}
					r.Seeders = new(int)
					items = append(items, r)
				}
				return online.Page[webmedia.Resource]{Items: items}, nil
			}
			fixture.Seeders = new(7)
			fixture.SizeBytes = new(int64(3 << 30))
			shoot(t, w, "resource-query-"+size.device)
			click(L.WebSearch())
			wait(fixture.Title)
			shoot(t, w, "resource-results-"+size.device)
			w.Scroll(ui.Point{X: size.w * .7, Y: size.h * .65}, 0, 70)
			w.Frame()
			before, _ := w.Find(fixture.Title)
			click(fixture.Title)
			wait(L.MagHere())
			shoot(t, w, "resource-confirm-"+size.device)
			click(L.ActionCancel())
			if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 0 || a.resources.list.selected == nil || a.downloadDraft.HasSource() {
				t.Fatal("cancel changed queue or lost selection", e)
			}
			click(fixture.Title)
			wait(L.MagHere())
			click(L.MagHere())
			wait(L.MagView())
			if !w.HasText(L.MagQueued()) || !w.HasText(fixture.Title) {
				t.Fatal("confirmation left results", w.Texts())
			}
			click(L.MagView())
			wait(L.DlQueued())
			shoot(t, w, "resource-queue-"+size.device)
			if size.mobile {
				w.Key(0, ui.KeyBack)
			} else {
				w.Key(0, ui.KeyEscape)
			}
			wait(fixture.Title)
			wait(L.MagQueued())
			if after, ok := w.Find(fixture.Title); !ok || after.Y != before.Y {
				t.Fatalf("queue Back lost scroll offset: %v, %v", before, after)
			}
			click(fixture.Title)
			wait(L.MagView())
			click(L.ActionCancel())
			if !a.back() || a.resourceActive() || calls != 1 {
				t.Fatal("unexpected query or return path")
			}
			if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 1 {
				t.Fatal("duplicate transfer", e)
			}
			if len(w.Untracked())+len(w.StaticEffects()) > 0 {
				t.Error(w.Untracked(), w.StaticEffects())
			}
		})
	}
}

// TestResourceDownloadDraft checks independent browsing, replacement approval, cancellation and lock.
func TestResourceDownloadDraft(t *testing.T) {
	a, n := newTestApp(t, true)
	w := ui.NewTester(a.view, 1200, 850)
	defer w.Close()
	w.Frame()
	click := func(k string) { t.Helper(); mustClick(t, w, k); w.Frame(); w.Frame() }
	click(L.DlTitle())
	if e := w.Focus(L.DlLink()); e != nil {
		t.Fatal(e)
	}
	w.Type("https://example.org/sample.mp4")
	click(L.MagSearch())

	sample := sampleResource(2, "Synthetic result")
	a.resources.search = func(ctx context.Context, q webmedia.Query) (online.Page[webmedia.Resource], error) {
		if q.Channel != "latest" || q.Text != "" {
			t.Fatal("browse sent keyword")
		}
		return online.Page[webmedia.Resource]{Items: []webmedia.Resource{sample}}, nil
	}
	click(L.MagLatest())
	click(sample.Title)
	click(L.MagKeep())
	if !a.downloadDraft.HasSource() {
		t.Fatal("lost original draft")
	}
	click(sample.Title)
	click(L.MagContinue())
	if !w.HasText(L.MagConfirm()) {
		t.Fatal("replacement bypassed approval")
	}
	a.enterLock()
	a.changed()
	w.Frame()
	if a.resourceActive() || a.downloadDraft.HasSource() || w.HasText(sample.Title) {
		t.Fatal("private source survived lock")
	}
	if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 0 {
		t.Fatal("created unapproved transfer", e)
	}
}

// TestResourceCancelAndRevoke keeps old callbacks from restoring a cancelled query or a revoked session.
func TestResourceCancelAndRevoke(t *testing.T) {
	a, n := newTestApp(t, true)
	w := ui.NewTester(a.view, 1200, 800)
	defer w.Close()
	w.Frame()
	a.findResources("film:external", "https://example.org/watch/MOMO-104", "Synthetic title")
	w.Frame()
	if f, ok := w.AccessByRole(ui.RoleTextField, L.MagQuery()); !ok || f.Value != "Synthetic title" {
		t.Fatal("untrusted code was forwarded")
	}

	w.Frame()
	item := sampleResource(77, "Late response")
	var deferred func()
	a.resources.search = func(ctx context.Context, q webmedia.Query) (online.Page[webmedia.Resource], error) {
		if ctx.Err() == nil {
			t.Error("cancelled operation remained active")
		}
		return online.Page[webmedia.Resource]{Items: []webmedia.Resource{item}}, nil
	}
	run := a.async
	defer func() { a.async = run }()
	a.async = func(job func()) { deferred = job }
	for _, revoke := range []bool{false, true} {
		mustClick(t, w, L.WebSearch())
		w.Frame()
		if deferred == nil {
			t.Fatal("no job captured")
		}
		if revoke {
			a.setSiteEnabled(webmedia.Mag18, false)
		} else {
			mustClick(t, w, L.ActionCancel())
		}
		deferred()
		deferred = nil
		w.Frame()
		w.Frame()
		if w.HasText(item.Title) || revoke == a.resourceActive() {
			t.Fatal("late result changed navigation")
		}
	}
	if rows, e := n.Downloads.Queue.List(t.Context(), ""); e != nil || len(rows) != 0 {
		t.Fatal("cancelled search queued a transfer", e)
	}
}
