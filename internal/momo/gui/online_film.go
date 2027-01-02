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
	onlineBadgePad    = 6
	filmCaptionH      = 48
	filmHeartSize     = 34
	filmHeartIcon     = 18
	filmWideGap       = 18
	filmSmallGap      = 12
	filmThreeColumns  = 600
	filmFourColumns   = 960
	filmDetailColumns = 720
	filmPosterGrow    = 1.15
	filmActionsMin    = 328
	filmLongActions   = 430
	filmResumeActions = 550
	filmPlaySize      = 56
	filmTitleSize     = 28
	filmProgressH     = 4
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

// cover keeps a fixed poster ratio while artwork loads. The feature poster
// shows a play affordance and session progress only for a known timeline.
func (v onlineView) cover(f webmedia.Film, rank int, feature bool) {
	box := ui.Box().Style(s.Width(s.Fill), s.AspectRatio(onlinePosterRatio), s.Background(v.p.surface2), s.Radius(radiusCard), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
	shown := box.InView(ui.InViewOptions{})
	box.Children(func() {
		if v.prefs.PrivacyBlur {
			ui.Icon(icEyeOff).Style(s.Size(fontTitle), s.TextColor(v.p.muted))
			return
		}
		if !feature {
			ui.Icon(icFilm).Style(s.Size(fontTitle), s.TextColor(v.p.muted))
		}
		ui.Show(shown.Get, func() { v.watchCover(f) })
		if feature {
			ui.Box().Style(s.Size(filmPlaySize), s.Radius(filmPlaySize/2), s.Background(mobilePlayerBg.Alpha(.55)), s.BorderWidth(1), s.BorderColor(webPlayerText.Alpha(.55)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icPlayFilled).Style(s.Size(fontTitle), s.TextColor(webPlayerText))
			})
			if pos := v.webResume(f); pos > 0 && pos < f.Duration {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(filmProgressH), s.Width(s.Percent(100*float32(pos)/float32(f.Duration))), s.Background(v.p.accent))
			}
		}
		if f.Duration > 0 {
			ui.Text(formatClock(f.Duration)).Style(s.Position(s.Absolute), s.Right(onlineBadgePad), s.Bottom(onlineBadgePad), s.FontSize(fontSmall-1), s.FontWeight(600), s.Padding(2, onlineBadgePad), s.Radius(onlineBadgePad), s.Background(mobilePlayerBg.Alpha(.78)), s.TextColor(webPlayerText))
		}
		if rank > 0 {
			ui.Text(strconv.Itoa(rank)).Style(s.Position(s.Absolute), s.Left(onlineBadgePad), s.Top(onlineBadgePad), s.FontWeight(700), s.Padding(onlineBadgePad), s.Radius(radiusCtl), s.Background(v.p.accent), s.TextColor(v.p.onAccent))
		}
	})
}

// filmDate distinguishes a site posting from a film release, even when the
// preferred date is missing. Details show both full dates when available.
func filmDate(f webmedia.Film, releaseFirst bool) string {
	if !f.Added.IsZero() && (!releaseFirst || f.Released.IsZero()) {
		return L.WebPosted() + " " + f.Added.Format(time.DateOnly)
	}
	if !f.Released.IsZero() {
		return L.WebRelease() + " " + f.Released.Format(time.DateOnly)
	}
	return L.WebUnknown()
}

// filmColumns matches the number of posters to the pane, including a split pane.
func (v onlineView) filmColumns() int {
	switch {
	case v.width >= filmFourColumns:
		return 4
	case v.width >= filmThreeColumns:
		return 3
	default:
		return 2
	}
}

// filmGap keeps a horizontal strip aligned with the grid at the same width.
func (v onlineView) filmGap() float32 {
	if v.width < onlineWide {
		return filmSmallGap
	}
	return filmWideGap
}

// grid lays out cards in source order across date boundaries. Empty cells
// preserve the poster width and aspect ratio on the last row.
func (v onlineView) grid(r *onlineRoute, films []webmedia.Film) {
	cols := v.filmColumns()
	for i := 0; i < len(films); i += cols {
		ui.Row().Key(fmt.Sprint("web-row-", i)).Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(v.filmGap())).Children(func() {
			for j := range cols {
				if i+j < len(films) {
					v.card(r, r, films[i+j], i+j)
				} else {
					ui.Box().Style(s.Grow(1), s.Basis(0))
				}
			}
		})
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

// filmCaption moves a leading catalog code to the metadata line without
// stripping words that happen to begin with the same letters.
func filmCaption(f webmedia.Film) (title, code string) {
	title, code = f.Title, f.Code
	if f.Ref.AdapterID == webmedia.MissAV && strings.HasPrefix(strings.ToLower(title), strings.ToLower(f.Ref.ItemID)) {
		code = strings.ToUpper(f.Ref.ItemID)
	}
	if code != "" && len(title) >= len(code) && strings.EqualFold(title[:len(code)], code) {
		rest := title[len(code):]
		if name := strings.TrimLeft(rest, " \t·:：|"); name != "" && name != rest {
			title = name
		} else if rest == "" {
			code = ""
		}
	}
	return title, code
}

// filmHeart names each grid action with its own film and keeps the selected
// state tied to the last successfully saved list on all three surfaces.
func (v onlineView) filmHeart(f webmedia.Film, key, subject string, withText bool) ui.Element {
	saved := slices.ContainsFunc(v.o.saved, func(row onlineFavorite) bool { return row.Ref == f.Ref })
	label, caption, icon, ink := L.ActionFavorite(), L.ActionFavorite(), icHeart, v.p.muted
	if saved {
		label, caption, icon, ink = L.ActionUnfavorite(), L.WorkFavorited(), icHeartFilled, mobileFavRed
	}
	name := label
	if subject != "" {
		name += " · " + subject
	}
	return ui.ButtonBase().Key(key).Label(name).Tooltip(label).AccessSelected(saved).Disabled(!v.o.loaded || v.o.writing || v.o.reading || v.o.readErr != nil).
		Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusCtl), s.Hover(s.Background(v.p.hover))).
		OnClick(func() { v.toggleOnlineFavorite(f) }).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(onlineSmallGap)).Children(func() {
			ui.Icon(icon).Style(s.Size(filmHeartIcon), s.TextColor(ink))
			if withText {
				ui.Text(caption).Style(s.TextColor(ink), s.FontSize(fontBody-1), s.FontWeight(500))
			}
		})
	})
}

// card keeps the favorite button a sibling of the open action, so keyboard
// navigation and a tap on the heart can never activate the film underneath.
func (v onlineView) card(r, section *onlineRoute, f webmedia.Film, index int) {
	label := v.private(filmCardTitle(f))
	key := fmt.Sprint("web-card-", section.query.Channel, "-", index)
	selected := f.Ref == r.selected && (r.selectedSection == "" || r.selectedSection == section.query.Channel)
	bg := s.Transparent
	if selected {
		bg = v.p.tint
	}
	tile := ui.Column().Style(s.Position(s.Relative), s.MinWidth(0))
	if section == r {
		tile.Style(s.Grow(1), s.Basis(0))
	} else {
		tile.Style(s.Width(s.Fill))
	}
	tile.Children(func() {
		el := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(2), s.Radius(radiusCard), s.Background(bg), s.Hover(s.Background(v.p.hover))).OnClick(v.act(func() { r.selectedSection = section.query.Channel; v.o.detail(r, f) }))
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
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				v.cover(f, f.Rank, false)
				ui.Column().Style(s.Width(s.Fill), s.Height(filmCaptionH), s.Justify(s.Center), s.Gap(2)).Children(func() {
					title, code := filmCaption(f)
					ui.Text(v.private(title)).Style(s.Width(s.Fill), s.Padding(0, filmHeartSize, 0, 0), s.FontSize(fontBody), s.FontWeight(600), s.TextColor(v.p.text), s.SingleLine(true), s.Ellipsis("…"))
					if v.prefs.PrivacyBlur {
						return
					}
					var parts []string
					if section.local[f.Ref] {
						parts = append(parts, L.WebLocal())
					}
					if r.query.Channel == "favorites" {
						parts = append(parts, siteLabel(f.Ref.AdapterID))
					}
					if code != "" {
						parts = append(parts, code)
					}
					if r.query.Channel != "favorites" || code == "" {
						parts = append(parts, filmDate(f, section.query.Channel == "released"))
					}
					meta := strings.Join(parts, " · ")
					ui.Text(meta).Style(s.Width(s.Fill), s.FontSize(fontSmall-1), s.TextColor(v.p.muted), s.SingleLine(true), s.Ellipsis("…"))
				})
			})
		})
		v.filmHeart(f, key+"-favorite", label, false).Style(s.Position(s.Absolute), s.Bottom(filmCaptionH-filmHeartSize), s.Right(0), s.Size(filmHeartSize), s.Radius(filmHeartSize/2))
	})
}

// detailView presents only the selected source's metadata and explicit player and resource actions.
func (v onlineView) detailView(r *onlineRoute) {
	v.loadOnlineFavorites()
	f := r.film
	// Keep Play beside the cover on small landscape windows where a stacked
	// 16:9 poster would push the actions below the initial viewport.
	wide := v.width >= filmDetailColumns
	infoWidth := v.width - 2*onlinePad
	if wide {
		infoWidth = (infoWidth - 2*onlinePad) / (1 + filmPosterGrow)
	}
	play := L.ActionPlay()
	if pos := v.webResume(f); pos > 0 && !v.prefs.PrivacyBlur {
		play = L.MobResumeAt(formatClock(pos))
	}
	start := func() { r.stop(); v.playWeb(f, r.query.Locale) }
	disabled := !v.siteClient().Enabled(f.Ref.AdapterID)
	poster := func() {
		ui.ButtonBase().Key("web-play-cover").Label(play+" · "+v.private(filmCardTitle(f))).Disabled(disabled).Style(s.Width(s.Fill), s.Radius(radiusCard)).OnClick(start).Children(func() {
			v.cover(f, 0, true)
		})
	}
	source := func() {
		ui.Text(siteLabel(f.Ref.AdapterID)).Style(s.NoShrink(true), s.Background(v.p.tint), s.TextColor(v.p.accentText), s.FontWeight(650), s.FontSize(fontSmall), s.Radius(radiusCtl), s.Padding(onlineSmallGap, onlineGap))
	}
	body := func() {
		title, code := filmCaption(f)
		if wide {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(onlineGap)).Children(func() {
				source()
				if f.Duration > 0 && !v.prefs.PrivacyBlur {
					v.note(formatClock(f.Duration))
				}
			})
			ui.Text(v.private(title)).Style(s.Width(s.Fill), s.FontSize(filmTitleSize), s.FontWeight(700), s.TextColor(v.p.text))
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(onlineGap)).Children(func() {
				ui.Text(v.private(title)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(v.p.text))
				source()
			})
		}
		if !v.prefs.PrivacyBlur {
			meta := filmDate(f, false)
			if !f.Released.IsZero() && !f.Added.IsZero() {
				meta += " · " + filmDate(f, true)
			}
			if code != "" {
				meta = code + " · " + meta
			}
			v.note(meta)
			if r.local[f.Ref] {
				statusPill(v.p, "success", L.WebLocal())
			}
		}
		v.favoriteStatus()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(onlineSmallGap, 0), s.Gap(onlineSmallGap), s.Align(s.Center)).Children(func() {
			primary := btn(v.p, btnOpts{key: "web-play", icon: icPlayFilled, label: play, variant: btnPrimary, disabled: disabled, onClick: start}).Style(s.Height(onlineTouchH), s.MinWidth(onlineSearchMin))
			if !wide {
				primary.Style(s.Grow(1))
			}
			compact := infoWidth < filmActionsMin || infoWidth < filmResumeActions && play != L.ActionPlay()
			v.filmHeart(f, "web-favorite", "", !compact).Style(s.MinWidth(onlineTouchH), s.Height(onlineTouchH), s.Padding(0, onlineGap), s.BorderWidth(1), s.BorderColor(v.p.border))
			find := L.WebFind()
			if compact || infoWidth < filmLongActions && len([]rune(find)) > 10 {
				find = ""
			}
			btn(v.p, btnOpts{key: "web-resources", icon: icDownload, label: find, onClick: func() { r.stop(); v.findResources("web:"+f.Ref.AdapterID+":"+f.Ref.ItemID, f.Code, f.Title) }}).Label(L.WebFind()).Tooltip(L.WebFind()).Style(s.Height(onlineTouchH), s.MinWidth(onlineTouchH), s.Padding(0, onlineGap), s.Background(v.p.pane))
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
	}
	if wide {
		ui.Row().Style(s.Width(s.Fill), s.Gap(2*onlinePad), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(filmPosterGrow), s.Basis(0), s.MinWidth(0)).Children(poster)
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(onlineGap)).Children(body)
		})
	} else {
		poster()
		ui.Column().Style(s.Width(s.Fill), s.Gap(onlineGap)).Children(body)
	}
	if f.Summary != "" && !v.prefs.PrivacyBlur {
		ui.Column().Style(s.Width(s.Fill), s.Gap(onlineSmallGap)).Children(func() {
			v.heading(L.WorkSynopsis())
			ui.Text(f.Summary).Style(s.Width(s.Fill), s.TextColor(v.p.muted), s.FontSize(fontBody))
		})
	}
	if section := r.sections["related"]; section != nil && len(section.films) != 0 {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(v.p.border))
		v.rail(r, section)
	}
}
