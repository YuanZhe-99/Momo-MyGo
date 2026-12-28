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
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const onlineFavoriteFile = "online-favorites.json"

// onlineFavorite is the local display snapshot. Never persist links, cookies or queries.
type onlineFavorite struct {
	Ref             online.Ref
	Code, Title     string
	Duration        time.Duration
	Released, Added time.Time
}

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
		if !slices.Contains(filmSources, v.Ref.AdapterID) || webmedia.PageURL(v.Ref) == "" || strings.TrimSpace(v.Title) == "" || v.Duration < 0 || seen[v.Ref] {
			return nil, online.ErrInvalid
		}
		seen[v.Ref] = true
	}
	return rows, nil
}

// saveOnlineFavorites replaces only this profile's private list after a complete write.
func saveOnlineFavorites(dir string, rows []onlineFavorite) error {
	if dir == "" {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".online-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(rows), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, onlineFavoriteFile))
}

// loadOnlineFavorites reads once per unlocked profile. Failed reads require explicit retry.
func (a *App) loadOnlineFavorites() {
	o := a.online
	if a.locked || o.loaded || o.reading || o.readErr != nil {
		return
	}
	o.reading = true
	dir, post := a.dir, ui.Current().Post
	a.async(func() {
		rows, err := readOnlineFavorites(dir)
		post(func() {
			if a.online != o || a.locked || a.ctx.Err() != nil {
				return
			}
			o.reading, o.loaded, o.saved, o.readErr = false, err == nil, rows, err
			o.filterFavorites(o.favorites.query.Source)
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
	r.films = nil
	for _, f := range o.saved {
		if source != "" && source != f.Ref.AdapterID {
			continue
		}
		film := webmedia.Film{Item: online.Item{Ref: f.Ref, Title: f.Title, Duration: f.Duration, Released: f.Released, Added: f.Added}, Code: f.Code}
		// Reuse only a cover already received in this unlocked browsing session.
		for _, p := range o.stack {
			if p.film.Ref == f.Ref {
				film.Cover = p.film.Cover
			}
		}
		r.films = append(r.films, film)
	}
	if len(r.films) == 0 {
		r.selected = online.Ref{}
	} else if old >= 0 && !slices.ContainsFunc(r.films, func(f webmedia.Film) bool { return f.Ref == r.selected }) {
		r.selected = r.films[min(old, len(r.films)-1)].Ref
		r.restore = true
	}
}

// toggleOnlineFavorite publishes changes only after durable replacement, one writer at a time.
func (a *App) toggleOnlineFavorite(f webmedia.Film) {
	o := a.online
	if o == nil || a.locked || !o.loaded || o.writing || webmedia.PageURL(f.Ref) == "" {
		return
	}
	rows := slices.DeleteFunc(slices.Clone(o.saved), func(v onlineFavorite) bool { return v.Ref == f.Ref })
	if len(rows) == len(o.saved) {
		rows = append([]onlineFavorite{favoriteRecord(f)}, rows...)
	}
	o.writing, o.writeErr = true, nil
	dir, post := a.dir, ui.Current().Post
	work := func() {
		err := saveOnlineFavorites(dir, rows)
		post(func() {
			if a.online != o || a.locked || a.ctx.Err() != nil {
				return
			}
			o.writing, o.writeErr = false, err
			if err == nil {
				o.saved = rows
				o.filterFavorites(o.favorites.query.Source)
			}
			a.changed()
		})
	}
	if a.node != nil {
		a.node.RunNodeTask(func(context.Context) { work() })
	} else {
		a.async(work)
	}
	a.changed()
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
		o.push(o.favorites)
	}
	a.loadOnlineFavorites()
	a.onlineBody(mobile, split, true)
	return true
}
