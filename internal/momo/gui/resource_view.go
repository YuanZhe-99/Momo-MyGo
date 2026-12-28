package gui

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/webmedia"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/download"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	magQueryLimit  = 100
	magMaxWidth    = 1080
	magDialogWidth = 540
	magWide        = 800
	magPad         = 16
	magGap         = 10
	magSmall       = 6
	magTouch       = 44
	magColumn      = 84
	magDateColumn  = 138
)

// resourceView carries current window geometry and theme for desktop, foldable and phone presentations.
type resourceView struct {
	*App
	r            *resourceState
	p            *palette
	mobile, wide bool
}

// resourcePage mounts over the current pane so closing a search restores its real caller.
func (a *App) resourcePage(mobile, split bool) bool {
	if !a.resourceActive() || a.locked {
		return false
	}
	r, c := a.resources, ui.Current()
	type mode struct {
		version       uint64
		dark, privacy bool
	}
	show(a, func() mode { return mode{r.version, c.Theme().Dark, a.prefs.PrivacyBlur} }, func(view mode) {
		if a.resources != r || !r.active || a.locked {
			return
		}
		p := *a.pal()
		if mobile && a.mobile != nil {
			mc := resolveMobileColorsForAccent(view.dark, a.mobile.palette, a.prefs.Accent)
			p.text, p.muted, p.accent, p.onAccent, p.accentText = mc.OnSurface, mc.OnSurfaceVariant, mc.Primary, mc.OnPrimary, mc.Primary
			p.pane, p.surface, p.surface2, p.tint, p.border = mc.Surface, mc.SurfaceContainer, mc.SurfaceContainerHigh, mc.PrimaryContainer, mc.OutlineVariant
		}
		ui.DynamicOn(func() bool {
			width := c.Size().Get().Width
			if !mobile && a.prefs.NavLayout != navTabs {
				if a.prefs.SidebarRail {
					width -= railW
				} else {
					width -= sidebarW
				}
			}
			return width >= magWide && (!mobile || split)
		}, func(wide bool) { v := resourceView{App: a, r: r, p: &p, mobile: mobile, wide: wide}; v.page() })
	})
	return true
}

// action confines input to this route. It cannot mutate a replacement session after lock.
func (v resourceView) action(f func()) func() {
	return v.act(func() {
		if v.resources == v.r && v.r.active && !v.locked {
			f()
			v.r.version++
		}
	})
}

// page draws the queue or resource surface, retaining a separate scroll position for each.
func (v resourceView) page() {
	r, p := v.r, v.p
	title := L.WebFind()
	if r.key == "" {
		title = L.MagSearch()
	}
	if r.queue != nil {
		title = L.DlQueue()
	}
	back := func() { v.resourceBack() }
	if v.mobile {
		ui.Row().Style(s.Width(s.Fill), s.Padding(magSmall, magPad), s.Align(s.Center), s.Gap(magGap), s.NoShrink(true)).Children(func() {
			m3IconBtn("mag-back", icArrowLeft, L.ActionBack(), p.muted, p.surface).OnClick(back)
			ui.Text(title).Style(s.FontWeight(650), s.FontSize(fontSection), s.TextColor(p.text), s.Grow(1), s.MinWidth(0))
		})
	} else {
		v.paneHeader(paneHead{title: title, lead: func() { v.iconBtn("mag-back", icArrowLeft, L.ActionBack(), false, back) }})
	}
	scroll := ui.ScrollView().Key("mag-body").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	if r.queue != nil {
		scroll.TrackScroll(r.queueScroll)
	} else if r.list != nil {
		scroll.TrackScroll(r.list.scroll)
	}
	width := float32(magMaxWidth)
	if r.list == nil {
		width = magDialogWidth
	}
	scroll.Children(func() {
		forms.CenteredColumn("mag-content", width).Style(s.Gap(magGap), s.Padding(magPad)).Children(func() {
			if r.queue != nil {
				panel := mediagui.DownloadPanel{Center: v.node.Downloads.Center, Text: downloadText, Window: v.window, Lifetime: v.ctx, Open: func(task string) { v.openDownload(task, v.mobile) }}
				panel.Queue(r.queue, r.highlight)
				return
			}
			v.query()
			if r.list != nil && v.siteClient().Enabled(webmedia.Mag18) {
				v.results(r.list)
			}
		})
	})
	if r.queue == nil && r.highlight.ID != "" {
		msg := L.MagAdded()
		if r.highlight.Pending {
			msg = L.DlQueuedForPeer()
		}
		ui.Row().Key("mag-success").Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(magGap), s.Gap(magSmall), s.Align(s.Center), s.Background(p.tint)).Children(func() {
			ui.Text(msg).Style(s.TextColor(p.accentText), s.Grow(1), s.MinWidth(0))
			ui.Button(L.MagView()).Key("mag-queue").OnClick(v.action(func() { v.openQueue(r.highlight) }))
			v.iconBtn("mag-dismiss", icClose, L.ActionDismiss(), false, v.action(func() { r.highlight = download.Item{} }))
		})
	}
	if r.review != nil {
		v.confirmation(r.review)
	}
}

// query never initiates a cross-site read while mounting, editing or accepting session consent.
func (v resourceView) query() {
	r, p := v.r, v.p
	if r.key != "" {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Radius(radiusCtl), s.Gap(magGap), s.Padding(magGap), s.Background(p.surface)).Children(func() {
			ui.Icon(icDownload).Style(s.Size(fontTitle), s.TextColor(p.accentText))
			ui.Text(v.displayTitle(strings.TrimSpace(r.code+"  "+r.title))).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.text), s.FontWeight(600))
		})
		if r.code == "" {
			ui.Text(L.MagCheckTitle()).Style(s.TextColor(p.warn), s.FontSize(fontSmall))
		}
	}
	enabled := v.siteClient().Enabled(webmedia.Mag18)
	search := func() {
		if text := strings.TrimSpace(r.input.Peek()); text != "" && enabled {
			v.requestResources(newResourceList(text))
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(magSmall)).Children(func() {
		ui.TextInput(r.input).Password(v.prefs.PrivacyBlur).MaxLength(magQueryLimit).Placeholder(L.MagQuery()).OnSubmit(search).Key("mag-query").Label(L.MagQuery()).Style(s.Grow(1), s.MinWidth(160), s.MinHeight(magTouch))
		ui.PrimaryButton(L.WebSearch()).Key("mag-search").Disabled(func() bool { return strings.TrimSpace(r.input.Get()) == "" || !enabled }).OnClick(search).Style(s.MinHeight(magTouch))
	})
	if r.key != "" {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(magSmall)).Children(func() {
			if r.code != "" {
				ui.Button(L.MagUseCode()).Key("mag-code").OnClick(func() { r.input.Set(r.code) })
			}
			if r.title != "" {
				ui.Button(L.MagUseTitle()).Key("mag-title").OnClick(func() { r.input.Set(r.title) })
			}
		})
	}
	ui.Text(webmedia.Name(webmedia.Mag18)+" · "+L.MagNotice()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Width(s.Fill))
	if !enabled {
		ui.Text(L.WebConsent()).Style(s.Width(s.Fill), s.TextColor(p.text))
		ui.Button(L.WebAllow()).Key("mag-enable").OnClick(v.action(func() { v.setSiteEnabled(webmedia.Mag18, true) }))
	} else if r.key == "" && slices.Contains(webmedia.CapabilitiesFor(webmedia.Mag18).Channels, "latest") {
		if r.list != nil && r.list.query != "" {
			ui.Button(L.MagBrowse()).Key("mag-browse").OnClick(func() { v.resourceBack() })
		} else {
			ui.Button(L.MagLatest()).Key("mag-latest").OnClick(func() { v.requestResources(newResourceList("")) })
		}
	}
	if r.list == nil {
		ui.Button(L.ActionCancel()).Key("mag-cancel-query").OnClick(func() { v.resourceBack() })
	}
}

// openQueue preserves the normal panel's draft and filter while visiting the highlighted task.
func (v resourceView) openQueue(item download.Item) {
	v.discardReview()
	v.r.highlight = item
	v.r.queue = &mediagui.DownloadDraft{}
	v.r.queueScroll = ui.NewScrollState()
}

// results keeps previous pages usable on an error and offers only valid continuation cursors.
func (v resourceView) results(l *resourceList) {
	r, p := v.r, v.p
	if len(l.rows) > 0 {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(magSmall), s.Align(s.Center)).Children(func() {
			qualities := []string{""}
			for _, row := range l.rows {
				if row.Quality != "" && !slices.Contains(qualities, row.Quality) {
					qualities = append(qualities, row.Quality)
				}
			}
			ui.SelectNamed(l.quality, qualities, func(k string) string { return cmp.Or(k, L.MagQuality()) }).Key("mag-quality").Label(L.MagQuality())
			sizes := map[string]string{"": L.MagSize(), "s": L.MagSmall(), "m": L.MagMedium(), "l": L.MagLarge()}
			ui.SelectNamed(l.size, []string{"", "s", "m", "l"}, func(k string) string { return sizes[k] }).Key("mag-size").Label(L.MagSize())
			sorts := map[string]string{"match": L.MagMatch(), "size": L.MagBytes(), "seeds": L.MagSeeders(), "date": L.MagDate()}
			fields := []string{"match", "seeds", "date", "size"}
			if l.query == "" {
				fields = fields[1:]
			}
			ui.SelectNamed(l.order, fields, func(k string) string { return sorts[k] }).Key("mag-order").Label(L.MagMatch())
			ui.Checkbox(l.hide, L.MagHide()).Key("mag-hide")
		})
		ui.Dynamic(func() {
			q, size, order, hide := l.quality.Get(), l.size.Get(), l.order.Get(), l.hide.Get()
			rows := l.visible(r.matches, q, size, order, hide)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(magGap)).Children(func() {
				text := L.MagResults() + " · " + strconv.Itoa(len(rows))
				if l.query != "" {
					text += " · " + v.displayTitle(l.query)
				}
				ui.Text(text).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				if q != "" || size != "" || hide {
					ui.Button(L.ActionClearFilter()).Key("mag-clear").OnClick(func() { l.quality.Set(""); l.size.Set(""); l.hide.Set(false) })
				}
			})
			if len(rows) == 0 {
				ui.Text(L.MagEmpty()).Style(s.TextColor(p.muted))
				return
			}
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				if v.wide {
					ui.Row().Style(s.Width(s.Fill), s.Padding(magSmall, magGap), s.Gap(magSmall), s.Align(s.Center)).Children(func() {
						ui.Text(L.MagResults()).Style(s.Grow(1), s.MinWidth(0), s.FontSize(fontSmall), s.TextColor(p.muted))
						v.columns([]string{L.PlayerQuality(), L.MagBytes(), L.MagDate(), L.MagSeeders(), L.PlayerSource()})
					})
				}
				for _, row := range rows {
					v.resultRow(l, row)
				}
			})
		})
	}
	switch {
	case r.request != nil:
		if r.review == nil {
			ui.Row().Style(s.Gap(magGap), s.Align(s.Center)).Children(func() {
				ui.Spinner()
				ui.Text(L.WebLoading())
				ui.Button(L.ActionCancel()).Key("mag-stop").OnClick(v.action(func() {
					r.stop()
					if len(l.rows) == 0 {
						r.list = nil
					}
				}))
			})
		}
	case l.err != nil:
		v.failure(l.err, func() { v.requestResources(l) })
	case len(l.rows) == 0:
		ui.Text(L.MagEmpty()).Style(s.TextColor(p.muted))
	}
	if r.request == nil && l.err == nil && l.next != "" {
		ui.Button(L.MobLoadMore()).Key("mag-more").OnClick(func() { v.requestResources(l) })
	}
}

// failure offers a recheck of the interrupted list or review, never a submission.
func (v resourceView) failure(err error, retry func()) {
	ui.Text(resourceFailure(err)).Style(s.Width(s.Fill), s.TextColor(v.p.danger))
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(magSmall)).Children(func() {
		v.siteVerification(webmedia.Mag18, err, &v.r.cancel, retry)
		if retry != nil {
			ui.Button(L.DlRetry()).Key("mag-retry").OnClick(retry)
		}
		if errors.Is(err, webmedia.ErrVerification) || errors.Is(err, webmedia.ErrRestricted) || errors.Is(err, online.ErrUnauthorized) {
			ui.Button(L.MagWebsite()).Key("mag-open").OnClick(func() { v.openExternalHTTP(webmedia.Website(webmedia.Mag18)) })
		}
	})
}

// resourceValues formats absent measurements distinctly from zero, including undated resource posts.
func resourceValues(row *resourceRow) []string {
	unknown := L.MagUnknown()
	values := []string{cmp.Or(row.Quality, unknown), unknown, unknown, unknown, webmedia.Name(row.Ref.AdapterID)}
	if row.SizeBytes != nil {
		values[1] = fmtBytes(*row.SizeBytes)
	}
	if !row.Published.IsZero() {
		values[2] = row.Published.Format("2006-01-02")
	}
	if row.Seeders != nil {
		values[3] = strconv.Itoa(*row.Seeders)
	}
	return values
}

// columns aligns desktop headings with size, quality, publication, seeder and source values.
func (v resourceView) columns(values []string) {
	for i, x := range values {
		width := float32(magColumn)
		if i == 2 {
			width = magDateColumn
		}
		ui.Text(x).Style(s.Width(width), s.FontSize(fontSmall), s.TextColor(v.p.muted), s.NoShrink(true), s.FontFeatures("tnum"))
	}
}

// metadata lays out the same measurements under the title on narrow displays and in dialogs.
func (v resourceView) metadata(values []string) {
	if values[0] == L.MagUnknown() {
		values[0] = L.PlayerQuality() + " " + values[0]
	}
	if values[1] == L.MagUnknown() {
		values[1] = L.MagBytes() + " " + values[1]
	}
	ui.Text(strings.Join([]string{values[0], values[1], L.MagSeeders() + " " + values[3], L.MagDate() + " " + values[2], values[4]}, "   ·   ")).Style(s.Width(s.Fill), s.TextColor(v.p.muted), s.FontSize(fontSmall))
}

// resultRow uses an ordinal key so no magnet, source ID or query enters the accessibility identifier.
func (v resourceView) resultRow(l *resourceList, row *resourceRow) {
	p := v.p
	title := v.displayTitle(row.Title)
	values := resourceValues(row)
	bg := s.Transparent
	if l.selected == row {
		bg = p.tint
	}
	ui.Divider()
	ui.ButtonBase().Key("mag-row-"+strconv.Itoa(row.index)).Label(title).Disabled(row.unsupported || v.r.request != nil).Style(s.Width(s.Fill), s.Gap(magSmall), s.Align(s.Center), s.Padding(magGap), s.Background(bg), s.Hover(s.Background(p.hover))).OnClick(func() { v.reviewResource(row) }).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(magSmall)).Children(func() {
			ui.Text(title).Style(s.Width(s.Fill), s.FontSize(fontBody), s.TextColor(p.text), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"))
			if !v.wide {
				v.metadata(values)
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(magSmall), s.Align(s.Center)).Children(func() {
				switch row.rank {
				case 0:
					v.pill(L.MagExact(), p.success, p.successBg)
				case 1:
					v.pill(L.MagVersion(), p.accentText, p.tint)
				case 2:
					v.pill(L.MagSimilar(), p.warn, p.warnBg)
				}
				if len(row.refs) > 1 {
					v.pill(L.MagMerged()+" · "+strconv.Itoa(len(row.refs)), p.muted, p.surface2)
				}
				if row.unsupported {
					v.pill(L.MagUnsupported(), p.danger, p.dangerBg)
				} else if v.r.matches[row.key].ID != "" {
					v.pill(L.MagQueued(), p.accentText, p.tint)
				}
				if row.local {
					v.pill(L.WebLocal(), p.success, p.successBg)
				}
			})
		})
		if v.wide {
			v.columns(values)
		}
	})
}

// confirmation traps input until the user backs out, replaces a draft or approves a destination.
func (v resourceView) confirmation(review *resourceReview) {
	p, r := v.p, v.r
	title := L.MagConfirm()
	cancel := L.ActionCancel()
	existing := r.matches[review.row.key]
	if review.replace {
		title = L.MagReplace()
		cancel = L.MagKeep()
	} else if existing.ID != "" {
		title = L.MagQueued()
	}
	dismiss := func() { v.resourceBack() }
	ui.Overlay(func() {
		scrim := ui.Box().Key("mag-scrim").Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(p.scrim), s.Align(s.Center), s.Justify(s.Center), s.Padding(magPad))
		if v.mobile && !v.wide {
			scrim.Style(s.Justify(s.End), s.Padding(magGap, 0, 0, 0))
		}
		scrim.Children(func() {
			ui.Column().Key("mag-confirm").Role(ui.RoleDialog).Label(title).Style(s.Width(s.Fill), s.MaxWidth(magDialogWidth), s.MaxHeight(s.Fill), s.Radius(radiusDlg), s.Overflow(s.Clip), s.Background(p.pane), s.Shadow(sheetShadow)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(magPad), s.Align(s.Center), s.Gap(magSmall)).Children(func() {
					ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.TextColor(p.text), s.FontWeight(650), s.FontSize(fontSection))
					v.iconBtn("mag-close", icClose, L.ActionBack(), false, dismiss)
				})
				ui.ScrollView().Key("mag-review-scroll").Style(s.Width(s.Fill), s.MinHeight(0), s.Padding(magPad), s.Gap(magGap)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(magGap), s.Gap(magSmall), s.Background(p.surface), s.Radius(radiusCard)).Children(func() {
						ui.Text(v.displayTitle(review.row.Title)).Style(s.Width(s.Fill), s.TextColor(p.text), s.FontWeight(600))
						v.metadata(resourceValues(review.row))
					})
					switch {
					case review.replace:
						ui.Text(L.MagReplaceHint()).Style(s.TextColor(p.warn), s.Width(s.Fill))
					case r.request != nil:
						ui.Text(L.DlWorking()).Style(s.TextColor(p.muted))
					case review.err != nil:
						var retry func()
						if !review.row.unsupported {
							retry = func() { v.discardReview(); v.reviewResource(review.row) }
						}
						v.failure(review.err, retry)
					case existing.ID != "":
						ui.Text(downloadText(existing.State)).Style(s.TextColor(p.accentText))
					case review.staged:
						v.destinations(review)
					default:
						ui.Button(L.DlRetry()).Key("mag-review-retry").OnClick(func() { v.reviewResource(review.row) })
					}
				})
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Padding(magPad), s.Wrap(true), s.Align(s.Center), s.Justify(s.End), s.Gap(magGap), s.NoShrink(true)).Children(func() {
					ui.Button(cancel).Key("mag-cancel").Disabled(review.submitting).OnClick(dismiss)
					switch {
					case r.request != nil || review.err != nil:
						return
					case review.replace:
						ui.PrimaryButton(L.MagContinue()).Key("mag-replace").OnClick(v.action(func() { v.stageResource(true) }))
					case existing.ID != "":
						ui.PrimaryButton(L.MagView()).Key("mag-existing").OnClick(v.action(func() { v.openQueue(existing) }))
					case review.staged:
						d := review.target
						label := L.MagHere()
						if d.Offline {
							label = L.MagOffline()
						} else if d.Peer != "" {
							label = L.MagRemote()
						}
						ui.PrimaryButton(label).Key("mag-submit").Disabled(d.LibraryID == "" || d.Guarded || review.submitting).OnClick(v.submitResource)
					}
				})
			})
		})
	})
}

// destinations shows only currently granted libraries, with explicit offline queueing and root holds.
func (v resourceView) destinations(review *resourceReview) {
	p := v.p
	if review.row.rank == 2 {
		ui.Text(L.MagCheck()).Style(s.Width(s.Fill), s.TextColor(p.warn))
	}
	ui.Text(L.DlChoose()).Style(s.TextColor(p.muted), s.FontSize(fontSmall))
	if len(review.targets) == 0 {
		ui.Text(L.DlNoTarget()).Style(s.Width(s.Fill), s.TextColor(p.muted))
	}
	for i, d := range review.targets {
		local := d.Peer == ""
		name := d.Device
		if local {
			name = L.DlLocalDevice()
		}
		label := name + " · " + d.Name
		if d.Offline {
			label += " · " + L.DlOffline()
		}
		direct := local && v.node.Downloads.Engine.Mobile && v.node.Downloads.Engine.NativeBinary == nil
		active := review.target.Peer == d.Peer && review.target.LibraryID == d.LibraryID
		bg, border := p.surface, p.border
		if active {
			bg, border = p.tint, p.accent
		}
		ui.ButtonBase().Key("mag-target-"+strconv.Itoa(i)).Label(label).Checked(active).Disabled(d.Guarded || direct).Style(s.Width(s.Fill), s.MinHeight(magTouch), s.Padding(magGap), s.Align(s.Center), s.Gap(magGap), s.Radius(radiusCard), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Hover(s.BorderColor(p.accent))).OnClick(v.action(func() { review.target = d })).Children(func() {
			ui.Icon(icFolder).Style(s.Size(fontSection), s.TextColor(p.accentText))
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.TextColor(p.text), s.FontWeight(600))
			if active {
				ui.Icon(icCheck).Style(s.Size(fontSection), s.TextColor(p.accentText))
			}
		})
		if d.Guarded {
			ui.Text(L.DlGuarded()).Style(s.Width(s.Fill), s.TextColor(p.warn))
		} else if direct {
			ui.Text(L.DlDirectOnly()).Style(s.Width(s.Fill), s.TextColor(p.warn))
		}
	}
	if review.target.Offline {
		ui.Text(L.MagWaiting()).Style(s.Width(s.Fill), s.TextColor(p.warn))
	}
	if review.target.LibraryID != "" && review.target.Peer == "" && v.node.Downloads.Settings().ExternalRPC != "" {
		ui.Text(L.DlRemoteHint()).Style(s.Width(s.Fill), s.TextColor(p.warn))
	}
	ui.Text(L.MagRights()).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
}
