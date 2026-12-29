package gui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

const (
	onlineCoverPixels = 12_000_000
	onlineCoverSide   = 640
	onlineCoverCache  = 48
	onlineWideCard    = 220
	onlineSmallCard   = 164
	onlineBadgePad    = 5
)

// onlineCover is shared by visible cards only inside the current unlocked session.
type onlineCover struct {
	bitmap *ui.Signal[*ui.Bitmap]
	ctx    context.Context
	cancel context.CancelFunc
	views  int
	ready  bool
}

// clearCovers cancels pending image reads and forgets all decoded bitmaps.
func (o *onlineState) clearCovers() {
	for _, job := range o.covers {
		job.cancel()
	}
	clear(o.covers)
}

// onlineBitmap bounds pixel count before decoding and shrinks large images off the UI thread.
func onlineBitmap(data []byte) *ui.Bitmap {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > onlineCoverPixels/cfg.Height {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if side := max(cfg.Width, cfg.Height); side > onlineCoverSide {
		thumb := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*onlineCoverSide/side), max(1, cfg.Height*onlineCoverSide/side)))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = thumb
	}
	return ui.NewBitmap(img)
}

// watchCover starts a bounded request only while a card is visible. Last-view cleanup
// is deferred one frame so a same-frame remount keeps its shared download.
func (v onlineView) watchCover(f webmedia.Film) {
	src, link := f.Ref.AdapterID, f.Cover
	if link.Raw() == "" || v.prefs.PrivacyBlur || v.locked || !v.canReadPage() || !v.siteClient().Enabled(src) {
		return
	}
	o := v.o
	post := ui.Current().Post
	job := o.covers[link]
	if job == nil || !job.ready && job.ctx.Err() != nil {
		ctx, cancel, ok := v.pageContext()
		if !ok {
			cancel()
			return
		}
		job = &onlineCover{bitmap: ui.NewSignal[*ui.Bitmap](nil), ctx: ctx, cancel: cancel}
		o.covers[link] = job
		client := v.siteClient()
		v.async(func() {
			select {
			case o.coverSlots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			var bitmap *ui.Bitmap
			if data, err := client.Cover(ctx, src, link); err == nil && ctx.Err() == nil {
				bitmap = onlineBitmap(data)
			}
			post(func() {
				<-o.coverSlots
				defer cancel()
				if v.online != o || o.covers[link] != job || ctx.Err() != nil || v.locked || v.prefs.PrivacyBlur || !client.Enabled(src) || !v.canReadPage() {
					return
				}
				job.ready = true
				job.bitmap.Set(bitmap)
			})
		})
	}
	job.views++
	ui.OnCleanup(func() {
		job.views--
		if job.views == 0 {
			post(func() {
				if job.views == 0 && o.covers[link] == job && (!job.ready || len(o.covers) > onlineCoverCache) {
					job.cancel()
					delete(o.covers, link)
				}
			})
		}
	})
	ui.DynamicOn(job.bitmap.Get, func(bitmap *ui.Bitmap) {
		if bitmap != nil {
			ui.Image(bitmap).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill))
		}
	})
}

// cover draws a neutral placeholder, real site image and a verified duration when known.
func (v onlineView) cover(f webmedia.Film, rank int) {
	box := ui.Box().Style(s.Width(s.Fill), s.AspectRatio(onlinePosterRatio), s.Background(v.p.surface2), s.Radius(radiusCard), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
	shown := box.InView(ui.InViewOptions{})
	box.Children(func() {
		if v.prefs.PrivacyBlur {
			ui.Icon(icEyeOff).Style(s.Size(fontTitle), s.TextColor(v.p.muted))
			return
		}
		ui.Icon(icFilm).Style(s.Size(fontTitle), s.TextColor(v.p.muted))
		ui.Show(shown.Get, func() { v.watchCover(f) })
		if f.Duration > 0 {
			ui.Text(formatClock(f.Duration)).Style(s.Position(s.Absolute), s.Right(onlineBadgePad), s.Bottom(onlineBadgePad), s.FontSize(fontSmall), s.FontWeight(600), s.Padding(2, onlineBadgePad), s.Radius(radiusCtl), s.Background(v.p.pane), s.TextColor(v.p.text))
		}
		if rank > 0 {
			ui.Text(strconv.Itoa(rank)).Style(s.Position(s.Absolute), s.Left(onlineBadgePad), s.Top(onlineBadgePad), s.FontWeight(700), s.Padding(onlineBadgePad), s.Radius(radiusCtl), s.Background(v.p.accent), s.TextColor(v.p.onAccent))
		}
	})
}

// filmDate always labels dates by meaning and preserves the original year for older uploads.
func filmDate(f webmedia.Film, added bool) string {
	if added && !f.Added.IsZero() {
		s := L.WebPosted() + " " + f.Added.Format(time.DateOnly)
		if f.Released.IsZero() {
			return s + " · " + L.WebUnknown()
		}
		if f.Added.Sub(f.Released) > 60*24*time.Hour {
			s += " · " + L.WebRelease() + " " + f.Released.Format("2006")
		}
		return s
	}
	if !f.Released.IsZero() {
		return L.WebRelease() + " " + f.Released.Format(time.DateOnly)
	}
	if !f.Added.IsZero() {
		return L.WebPosted() + " " + f.Added.Format(time.DateOnly)
	}
	return L.WebUnknown()
}

// grid keeps partial rows aligned and groups dated film pages by day in source order.
func (v onlineView) grid(r *onlineRoute, films []webmedia.Film) {
	cols := max(2, int(v.width/onlineWideCard))
	if v.width < onlineWide {
		cols = max(2, int(v.width/onlineSmallCard))
	}
	channel := r.query.Channel
	day := func(f webmedia.Film) string {
		d := f.Released
		if channel == "added" {
			d = f.Added
		}
		if d.IsZero() {
			return ""
		}
		return d.Format(time.DateOnly)
	}
	for start := 0; start < len(films); {
		end := len(films)
		if channel == "released" || channel == "added" {
			date := day(films[start])
			end = start + 1
			for end < len(films) && day(films[end]) == date {
				end++
			}
			if date != "" {
				v.heading(date + " · " + strconv.Itoa(end-start))
			}
		}
		for i := start; i < end; i += cols {
			ui.Row().Key(fmt.Sprint("web-row-", i)).Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(onlineGap)).Children(func() {
				for j := range cols {
					if i+j < end {
						v.card(r, r, films[i+j], i+j)
					} else {
						ui.Box().Style(s.Grow(1), s.Basis(0))
					}
				}
			})
		}
		start = end
	}
}

// filmCardTitle keeps the site's displayed code even when its spelling differs
// from the normalized library key, for example a date with an underscore.
func filmCardTitle(f webmedia.Film) string {
	if id := f.Ref.ItemID; f.Ref.AdapterID == webmedia.MissAV && len(f.Title) >= len(id) && strings.EqualFold(f.Title[:len(id)], id) {
		return strings.ToUpper(id) + f.Title[len(id):]
	}
	if f.Code != "" && !strings.Contains(strings.ToUpper(f.Title), strings.ToUpper(f.Code)) {
		return f.Code + " · " + f.Title
	}
	return f.Title
}

// card restores the stable selected film after returning or changing posture.
func (v onlineView) card(r, section *onlineRoute, f webmedia.Film, index int) {
	label := v.private(filmCardTitle(f))
	selected := f.Ref == r.selected && (r.selectedSection == "" || r.selectedSection == section.query.Channel)
	bg := s.Transparent
	if selected {
		bg = v.p.tint
	}
	el := ui.ButtonBase().Key(fmt.Sprint("web-card-", section.query.Channel, "-", index)).Label(label).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(2), s.Radius(radiusCard), s.Background(bg), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() { r.selectedSection = section.query.Channel; v.o.detail(r, f) }))
	if selected {
		el.Style(s.BorderColor(v.p.accent), s.BorderWidth(2), s.Padding(0))
	}
	if selected && r.restore {
		if v.o.top() == r {
			el.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
		el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		r.restore = false
	}
	el.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(onlineSmallGap)).Children(func() {
			rank := 0
			if section.query.Channel == "popular" && index >= 0 && (section.query.Sort == "" || section.query.Sort == "default") {
				rank = index + 1
			}
			v.cover(f, rank)
			ui.Text(label).Style(s.Width(s.Fill), s.FontSize(fontBody), s.FontWeight(600), s.TextColor(v.p.text), s.MaxLines(2), s.Ellipsis("…"))
			meta := filmDate(f, section.query.Channel == "added" || section.query.Channel == "discover")
			if section.local[f.Ref] && !v.prefs.PrivacyBlur {
				meta = L.WebLocal() + " · " + meta
			}
			if r.query.Channel == "favorites" {
				v.note(siteLabel(f.Ref.AdapterID))
			}
			ui.Text(meta).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(v.p.muted), s.SingleLine(true), s.Ellipsis("…"))
		})
	})
}

// detailView presents only the selected source's metadata and explicit player and resource actions.
func (v onlineView) detailView(r *onlineRoute) {
	v.loadOnlineFavorites()
	f := r.film
	// Two columns fit before there is enough room for a directory and a grid.
	const detailColumnsMin = 720
	wide := v.width >= detailColumnsMin
	poster := func() { v.cover(f, 0) }
	body := func() {
		if f.Code != "" && !v.prefs.PrivacyBlur {
			v.note(f.Code)
		}
		ui.Text(v.private(f.Title)).Style(s.Width(s.Fill), s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(v.p.text))
		meta := filmDate(f, false)
		if !f.Released.IsZero() && !f.Added.IsZero() {
			meta += " · " + L.WebPosted() + " " + f.Added.Format(time.DateOnly)
		}
		v.note(meta)
		if r.local[f.Ref] && !v.prefs.PrivacyBlur {
			statusPill(v.p, "success", L.WebLocal())
		}
		v.favoriteStatus()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap), s.Align(s.Center)).Children(func() {
			play := L.ActionPlay()
			if pos := v.webResume(f); pos > 0 && !v.prefs.PrivacyBlur {
				play = L.MobResumeAt(formatClock(pos))
			}
			btn(v.p, btnOpts{key: "web-play", icon: icPlayFilled, label: play, variant: btnPrimary, disabled: !v.siteClient().Enabled(f.Ref.AdapterID), onClick: func() { r.stop(); v.playWeb(f, r.query.Locale) }}).Style(s.Height(v.controlH()))
			btn(v.p, btnOpts{key: "web-resources", icon: icDownload, label: L.WebFind(), onClick: func() { r.stop(); v.findResources("web:"+f.Ref.AdapterID+":"+f.Ref.ItemID, f.Code, f.Title) }}).Style(s.Height(v.controlH()))
			fav, icon := L.ActionFavorite(), icStar
			if slices.ContainsFunc(v.o.saved, func(v onlineFavorite) bool { return v.Ref == f.Ref }) {
				fav, icon = L.ActionUnfavorite(), icStarFilled
			}
			btn(v.p, btnOpts{key: "web-favorite", icon: icon, variant: btnGhost, disabled: !v.o.loaded, busy: v.o.writing, onClick: func() { v.toggleOnlineFavorite(f) }}).Label(fav).Tooltip(fav).Style(s.Size(v.controlH()))
		})
		for _, kind := range webmedia.CapabilitiesFor(f.Ref.AdapterID).Kinds {
			if !slices.ContainsFunc(f.Terms, func(t webmedia.Term) bool { return t.Kind == kind }) {
				continue
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap), s.Align(s.Center)).Children(func() {
				v.note(onlineLabel(kind))
				for i, t := range f.Terms {
					if t.Kind == kind {
						v.chip(fmt.Sprint("term-", i), v.private(t.Name), false, func() { v.o.term(f.Ref.AdapterID, t) })
					}
				}
			})
		}
		if f.Summary != "" && !v.prefs.PrivacyBlur {
			v.note(f.Summary)
		}
	}
	if wide {
		ui.Row().Style(s.Width(s.Fill), s.Gap(onlinePad), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(poster)
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(onlineGap)).Children(body)
		})
	} else {
		poster()
		body()
	}
	if section := r.sections["related"]; section != nil && len(section.films) != 0 {
		v.heading(L.WebRelated())
		v.rail(r, section)
	}
}
