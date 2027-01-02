package gui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const onlineFavoriteFile = "online-favorites.json"

// onlineFavorite retains the old display-only shape for importing saved rows.
type onlineFavorite = storage.OnlineFavorite

// favoriteRecord copies only the display fields permitted in a saved row.
func favoriteRecord(f webmedia.Film) onlineFavorite {
	return onlineFavorite{Ref: f.Ref, Code: f.Code, Title: f.Title, Duration: f.Duration, Released: f.Released, Added: f.Added}
}

// readOnlineFavorites rejects invalid records before allowing any modification.
func readOnlineFavorites(dir string) ([]onlineFavorite, error) {
	if dir == "" {
		return nil, nil
	}
	path := filepath.Join(dir, onlineFavoriteFile)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, online.ErrInvalid
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []onlineFavorite
	if err = json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	seen := map[online.Ref]bool{}
	for _, v := range rows {
		if !webmedia.ValidFilmRef(v.Ref) || strings.TrimSpace(v.Title) == "" || v.Duration < 0 || seen[v.Ref] {
			return nil, online.ErrInvalid
		}
		seen[v.Ref] = true
	}
	return rows, nil
}

// ImportOnlineFavorites imports this profile's legacy list before normal sync
// starts. The source stays read-only. A later import respects every deletion.
func ImportOnlineFavorites(ctx context.Context, n *core.Node) error {
	rows, err := readOnlineFavorites(n.DataDir())
	if err != nil || len(rows) == 0 {
		return err
	}
	return n.ImportOnlineFavorites(ctx, rows)
}

// loadOnlineFavorites reads a single committed snapshot for this unlocked view.
// A write in progress will load the latest revision after it commits.
func (a *App) loadOnlineFavorites() {
	o, n := a.online, a.node
	if a.locked || n == nil || o.reading || o.writing || o.readErr != nil {
		return
	}
	rev := n.Store().OnlineFavoritesRevision()
	if o.loaded && o.favoriteRevision == rev {
		return
	}
	o.reading = true
	post := ui.Current().Post
	a.runRead(func() {
		rows, err := n.Store().ListOnlineFavorites(a.ctx)
		post(func() {
			if a.online != o || a.node != n || a.locked || a.ctx.Err() != nil {
				return
			}
			o.reading, o.readErr = false, err
			if err == nil && !o.writing && n.Store().OnlineFavoritesRevision() == rev {
				o.loaded, o.saved, o.favoriteRevision = true, rows, rev
				o.delivery = nil
				o.filterFavorites(o.favorites.query.Source)
			}
			a.changed()
		})
	})
}

// filterFavorites anchors the nearest surviving item after a removal, even on a partial row.
func (o *onlineState) filterFavorites(source string) {
	r := o.favorites
	old := slices.IndexFunc(r.films, func(f webmedia.Film) bool { return f.Ref == r.selected })
	if source != r.query.Source {
		r.restart()
		old = -1
	}
	r.query.Source = source
	// Retain only links learned in this unlocked profile. A paired reference
	// alone never enables a site or authorizes fetching its film page.
	covers := make(map[online.Ref]online.Link)
	for _, route := range o.channels {
		for _, page := range route.visited {
			for _, film := range page.films {
				if film.Cover.Raw() != "" {
					covers[film.Ref] = film.Cover
				}
			}
		}
	}
	for _, p := range o.stack {
		if p.film.Cover.Raw() != "" {
			covers[p.film.Ref] = p.film.Cover
		}
	}
	r.films = nil
	for _, f := range o.saved {
		if source != "" && source != f.Ref.AdapterID {
			continue
		}
		film := webmedia.Film{Item: online.Item{Ref: f.Ref, Title: f.Title, Duration: f.Duration, Released: f.Released, Added: f.Added}, Code: f.Code}
		film.Cover = covers[f.Ref]
		r.films = append(r.films, film)
	}
	if len(r.films) == 0 {
		r.selected = online.Ref{}
	} else if old >= 0 && !slices.ContainsFunc(r.films, func(f webmedia.Film) bool { return f.Ref == r.selected }) {
		r.selected = r.films[min(old, len(r.films)-1)].Ref
		r.restore = true
	}
}

// toggleOnlineFavorite commits just this selection. The shared operation log
// keeps it available to offline peers and merges independent incoming changes.
func (a *App) toggleOnlineFavorite(f webmedia.Film) {
	o, n := a.online, a.node
	if o == nil || n == nil || a.locked || !o.loaded || o.writing || !webmedia.ValidFilmRef(f.Ref) {
		return
	}
	favored := !slices.ContainsFunc(o.saved, func(row onlineFavorite) bool { return row.Ref == f.Ref })
	o.writing, o.writeErr = true, nil
	post := ui.Current().Post
	a.runRead(func() {
		err := n.SetOnlineFavorite(a.ctx, favoriteRecord(f), favored)
		var rows []onlineFavorite
		var readErr error
		rev := n.Store().OnlineFavoritesRevision()
		if err == nil {
			rows, readErr = n.Store().ListOnlineFavorites(a.ctx)
		}
		post(func() {
			if a.online != o || a.node != n || a.locked || a.ctx.Err() != nil {
				return
			}
			o.writing, o.writeErr = false, err
			if err == nil {
				o.readErr = readErr
				o.delivery = nil
				if readErr == nil && rev == n.Store().OnlineFavoritesRevision() {
					o.saved, o.favoriteRevision = rows, rev
					o.filterFavorites(o.favorites.query.Source)
				}
			}
			a.changed()
		})
		if err == nil {
			a.pushForeground(a.ctx, 10*time.Second)
			post(func() {
				if a.online == o && !a.locked && a.ctx.Err() == nil && o.delivery != nil {
					o.delivery = nil
					a.changed()
				}
			})
		}
	})
	a.changed()
}

// favoriteDelivery is a local view of acknowledgements for the current peer set.
// Pending includes removals, even if there are no saved films left to display.
type favoriteDelivery struct {
	pending map[identity.NodeID]bool
	failed  bool
}

// favoriteSummary reads push cursors only while the online favorites list is
// visible. Opening the sheet does not send a network request.
func (v onlineView) favoriteSummary() {
	o, n := v.o, v.node
	if o.delivery == nil && n != nil && !o.syncingFavorites && !v.locked {
		delivery := new(favoriteDelivery)
		o.delivery = delivery
		var targets []identity.NodeID
		for _, peer := range v.peerOverview.Paired {
			if peer.CanSyncUserdata {
				targets = append(targets, peer.NodeID)
			}
		}
		if len(targets) > 0 {
			post := ui.Current().Post
			v.runRead(func() {
				pending := make(map[identity.NodeID]bool, len(targets))
				var err error
				for _, id := range targets {
					pending[id], err = n.Store().OnlineFavoritesPending(v.ctx, id)
					if err != nil {
						break
					}
				}
				post(func() {
					if v.online == o && !v.locked && v.ctx.Err() == nil && o.delivery == delivery {
						delivery.pending, delivery.failed = pending, err != nil
						v.changed()
					}
				})
			})
		} else {
			delivery.pending = map[identity.NodeID]bool{}
		}
	}
	label := L.StatusLocalOnly()
	switch d := o.delivery; {
	case o.syncingFavorites || o.writing:
		label = L.SyncStateSyncing()
	case v.peerReadError != "" || d != nil && d.failed:
		label = L.SyncStateError()
	case d == nil || d.pending == nil:
		label = L.WebLoading()
	case len(d.pending) > 0:
		label = L.StatusSynced()
		for _, pending := range d.pending {
			if pending {
				label = L.WebSavedPending()
				break
			}
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(onlineSmallGap)).Children(func() {
		v.heading(L.WebSaved())
		ui.Box().Style(s.Grow(1))
		btn(v.p, btnOpts{key: "web-sync-state", variant: btnGhost, label: label, icon: icRefresh, onClick: v.act(func() { o.menu = "favorite-sync"; o.delivery = nil })}).Style(s.Height(v.controlH()))
	})
}

// favoriteDevices shows only current paired-device names and verified delivery states.
func (v onlineView) favoriteDevices() {
	v.heading(L.WebSaved())
	v.note(L.WebSavedSync())
	for _, p := range v.peerOverview.Paired {
		if !p.CanSyncUserdata {
			continue
		}
		label := L.WebLoading()
		if d := v.o.delivery; d != nil && !v.o.syncingFavorites {
			if pending, ok := d.pending[p.NodeID]; ok {
				label = L.StatusSynced()
				if pending {
					label = L.WebSavedPending()
				}
			}
			if d.failed || v.peerReadError != "" {
				label = L.SyncStateError()
			}
		}
		if !p.Online {
			label += " · " + L.StatusOffline()
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(onlineGap), s.Align(s.Center)).Children(func() {
			ui.Text(v.private(p.DisplayName)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(v.p.text))
			v.note(label)
		})
	}
	if len(v.peerOverview.Paired) > 0 {
		btn(v.p, btnOpts{key: "web-sync-now", label: L.NodesSyncNow(), icon: icRefresh, busy: v.o.syncingFavorites, wide: true, onClick: v.syncSaved}).Style(s.Height(v.controlH()))
	}
}

// syncSaved exchanges personal data only. A network error leaves operations queued.
func (v onlineView) syncSaved() {
	o, n := v.o, v.node
	if n == nil || v.locked || v.online != o || o.syncingFavorites {
		return
	}
	ctx, cancel, ok := n.BackgroundWorkContext(v.ctx)
	if !ok {
		cancel()
		return
	}
	o.syncingFavorites = true
	post := ui.Current().Post
	v.runRead(func() {
		defer cancel()
		syncCtx, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		_, _ = n.SyncUserdataAllPeers(syncCtx)
		_, _ = n.PushUserdataAllPeers(syncCtx)
		post(func() {
			if v.online == o && !v.locked && v.ctx.Err() == nil {
				o.syncingFavorites = false
				o.delivery = nil
				v.changed()
			}
		})
	})
	v.changed()
}

// onlineFavoriteSelected lets the host choose the full-width favorites layout.
func (a *App) onlineFavoriteSelected() bool { return a.online != nil && a.online.selectedFavorites }

// localFavoriteScope selects the native list for an explicit History navigation.
func (a *App) localFavoriteScope() {
	if a.online != nil {
		a.online.selectedFavorites = false
		a.online.reset()
	}
}

// onlineFavorites mounts the shared scope switch above either personal library or private online rows.
func (a *App) onlineFavorites(mobile, split bool) bool {
	o := a.onlineModel()
	if !o.selectedFavorites || len(o.stack) <= 1 {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(onlineGap, onlinePad)).Children(func() {
			segControl(a.pal(), "web-fav-scope", []segOpt{
				{key: "web-library", label: L.WebLibrary(), active: !o.selectedFavorites, onClick: a.act(func() { o.reset(); o.selectedFavorites = false })},
				{key: "web-saved", label: L.WebTitle(), active: o.selectedFavorites, onClick: a.act(func() {
					if o.selectedFavorites {
						return
					}
					o.reset()
					o.selectedFavorites = true
					o.filterFavorites(o.favorites.query.Source)
					o.push(o.favorites)
				})},
			})
		})
	}
	if !o.selectedFavorites {
		return false
	}
	if o.top() == nil || o.stack[0] != o.favorites {
		o.reset()
		o.filterFavorites(o.favorites.query.Source)
		o.push(o.favorites)
	}
	a.loadOnlineFavorites()
	a.onlineBody(mobile, split, true)
	return true
}
