package gui

import (
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestWebsiteLoginClear checks that an approved browser handoff replaces a
// pasted cookie, and that clearing a disabled site needs explicit confirmation.
func TestWebsiteLoginClear(t *testing.T) {
	a, n := newTestApp(t, true)
	store := n.WebsiteLogins()
	st := a.getManageState()
	if err := n.SetFetchCredential(t.Context(), "javdb", "session=old"); err != nil {
		t.Fatal(err)
	}
	if err := n.SetFetchCredential(t.Context(), "stashdb", "api-key"); err != nil {
		t.Fatal(err)
	}
	save := func(site, host string) {
		_, rev := store.Load(site, host)
		v := &verificationWindow{site: site, host: host, revision: rev, signIn: true, done: func(_ []mygo.Cookie, err error) {
			if err != nil {
				t.Fatal(err)
			}
		}}
		st.verification = v
		a.finishCookieCheck(v, []mygo.Cookie{{Name: "account", Value: "synthetic", Domain: host, HTTPOnly: true}, {Name: "third", Value: "rejected", Domain: "elsewhere.invalid"}}, nil)
		if got, _ := store.Load(site, host); len(got) != 1 || got[0].Name != "account" {
			t.Fatal("cookie handoff crossed host boundary")
		}
	}
	save("fetch:javdb", "javdb.com")
	if n.HasFetchCredential("javdb") {
		t.Fatal("pasted cookie still overrides sign-in")
	}
	client := a.siteClient()
	id := webmedia.Mag18
	host := client.Name(id)
	save("online:"+id, host)
	if len(client.PageCookies(id, client.Website(id))) != 1 {
		t.Fatal("online client did not adopt login")
	}
	a.setSiteEnabled(id, false)
	a.page = pageSources
	st.srcTab = "resources"
	w := ui.NewTester(a.view, 1240, 900)
	defer w.Close()
	w.Frame()
	click := func(text string) { t.Helper(); mustClick(t, w, text); w.Frame(); w.Frame() }
	click(L.SiteLoginClear())
	if got, _ := store.Load("online:"+id, host); len(got) == 0 {
		t.Fatal("unconfirmed deletion")
	}
	click(L.SiteLoginConfirm() + " · " + L.SiteLoginClear())
	if got, _ := store.Load("online:"+id, host); len(got) != 0 || client.Enabled(id) {
		t.Fatal("clear restored a disabled site")
	}
	if got, _ := store.Load("fetch:javdb", "javdb.com"); len(got) != 1 {
		t.Fatal("unrelated sign-in lost")
	}
	if err := n.SetFetchCredential(t.Context(), "dmm", "session=pasted"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	shoot(t, w, "after-clear")
	click(L.SiteLoginClearAll())
	click(L.SiteLoginConfirm() + " · " + L.SiteLoginClearAll())
	if got, _ := store.Load("fetch:javdb", "javdb.com"); len(got) != 0 || n.HasFetchCredential("dmm") || !n.HasFetchCredential("stashdb") {
		t.Fatal("clear all did not preserve API key isolation")
	}
}

// TestLoginCredentialOrdering exercises blank saves and a delayed OS keychain write.
func TestLoginCredentialOrdering(t *testing.T) {
	a, n := newTestApp(t, false)
	if err := n.SetFetchCredential(t.Context(), "javdb", "session=first"); err != nil {
		t.Fatal(err)
	}
	st := a.getManageState()
	a.fetchCredProv = "javdb"
	w := ui.NewTester(func() { a.renderCredentialEditor(a.pal(), st, "javdb", "Synthetic") }, 800, 160)
	defer w.Close()
	w.Frame()
	mustClick(t, w, L.ActionSave())
	if !n.HasFetchCredential("javdb") {
		t.Fatal("blank save erased a credential")
	}
	a.fetchCredKey.Set("session=second")
	w.Frame()
	async := a.async
	var pending []func()
	a.async = func(fn func()) { pending = append(pending, fn) }
	mustClick(t, w, L.ActionSave())
	a.clearWebsiteLogin("")
	if len(pending) != 1 {
		t.Fatal("conflicting clear overlapped pending keychain write")
	}
	a.async = async
	pending[0]()
	if n.FetchEngine().Credential("javdb") != "session=second" {
		t.Fatal("credential did not update")
	}
	a.clearWebsiteLogin("")
	if n.HasFetchCredential("javdb") {
		t.Fatal("clear left a pasted cookie")
	}
}

// TestOnlineLoginHandoff keeps unrelated records out of the route callback.
func TestOnlineLoginHandoff(t *testing.T) {
	a, n := newTestApp(t, false)
	id := webmedia.Jable
	host := a.siteClient().Name(id)
	var got []mygo.Cookie
	v := &verificationWindow{site: "online:" + id, host: host, done: func(values []mygo.Cookie, err error) {
		if err != nil {
			t.Fatal(err)
		}
		got = values
	}}
	a.getManageState().verification = v
	a.finishCookieCheck(v, []mygo.Cookie{{Name: "test", Value: "synthetic", Domain: host, HTTPOnly: true}, {Name: "third", Value: "ignored", Domain: "other.invalid"}}, nil)
	if saved, _ := n.WebsiteLogins().Load(v.site, host); len(saved) != 1 || len(got) != 1 || got[0].Domain != host || !got[0].HTTPOnly {
		t.Fatal("online cookie scope changed during handoff")
	}
}

// TestLateWebsiteLogin rejects a queued write after locking, clearing or revoking a site.
func TestLateWebsiteLogin(t *testing.T) {
	for _, action := range []string{"lock", "clear", "clear-all", "disable"} {
		t.Run(action, func(t *testing.T) {
			a, n := newTestApp(t, false)
			id := webmedia.Jable
			host := a.siteClient().Name(id)
			v := &verificationWindow{site: "online:" + id, host: host, signIn: true, done: func([]mygo.Cookie, error) { t.Fatal("retired callback ran") }}
			a.getManageState().verification = v
			var pending func()
			async := a.async
			a.async = func(fn func()) { pending = fn }
			a.finishCookieCheck(v, []mygo.Cookie{{Name: "test", Value: "synthetic", Domain: host}}, nil)
			a.async = async
			if pending == nil {
				t.Fatal("expected pending save")
			}
			switch action {
			case "lock":
				a.enterLock()
			case "clear":
				a.clearWebsiteLogin(v.site)
			case "clear-all":
				a.clearWebsiteLogin("")
			case "disable":
				a.setSiteEnabled(id, false)
			}
			pending()
			if got, _ := n.WebsiteLogins().Load(v.site, host); len(got) != 0 {
				t.Fatal("late save restored credentials")
			}
		})
	}
}

// TestManualFetchQueueActions keeps cancellation available while the scheduler owns resumption.
func TestManualFetchQueueActions(t *testing.T) {
	a, _ := newTestApp(t, true)
	a.page = pageTasks
	a.tasks = []storage.TaskRecord{{TaskID: "batch", Kind: "fetch", Status: "paused", Detail: "waiting_for_manual_fetch", Title: "Synthetic batch"}}
	w := ui.NewTester(a.view, 1240, 900)
	defer w.Close()
	w.Frame()
	if w.HasText(L.TaskResume()) || !w.HasText(L.ActionCancel()) || !w.HasText(L.TaskWaitManualFetch()) {
		t.Fatal("invalid suspended task controls")
	}
}
