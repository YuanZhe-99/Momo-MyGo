package gui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// explorePage renders the native Explore view for browsing Performers, Studios,
// Series, and Tags, filtering the Library by any entity, and safely merging
// duplicate entities while preserving aliases.
func (a *App) explorePage() {
	p := a.pal()
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icCompass).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.ExploreTitle(),
		sub:   strconv.Itoa(a.exploreTotal),
		actions: func() {
			a.exploreTabBtn("exp-perf", storage.EntityPerformer, L.ExploreTabPerformers())
			a.exploreTabBtn("exp-stud", storage.EntityStudio, L.ExploreTabStudios())
			a.exploreTabBtn("exp-ser", storage.EntitySeries, L.ExploreTabSeries())
			a.exploreTabBtn("exp-tag", storage.EntityTag, L.ExploreTabTags())
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.deskSearchBar("exp-search", a.exploreSearch, L.ExploreTitle()+"…", func() {
				a.Refresh()
			})
			if a.mergeSourceID != "" {
				a.pill(a.mergeSourceName, p.warn, p.warnBg)
				ui.Button(L.ExploreMergeCancel()).Key("exp-merge-cancel").Style(
					s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
				).OnClick(a.act(func() {
					a.mergeSourceID = ""
					a.mergeSourceName = ""
				}))
			}
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			if len(a.exploreItems) == 0 {
				ui.Text(L.ExploreEmpty()).Style(s.FontSize(fontBody), s.TextColor(p.muted), s.Padding(12))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for i, item := range a.exploreItems {
					a.exploreRow("exp-item-"+strconv.Itoa(i), item)
				}
			})
		})
	})
}

func (a *App) exploreTabBtn(key, kind, label string) {
	p := a.pal()
	bg, fg := p.subtle, p.text
	if a.exploreKind == kind {
		bg, fg = p.tint, p.accentText
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Padding(4, 10), s.Radius(999), s.Background(bg), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg))
	}).OnClick(func() {
		a.exploreKind = kind
		a.mergeSourceID = ""
		a.mergeSourceName = ""
		a.changed()
		a.Refresh()
	})
}

func (a *App) exploreRow(key string, item storage.EntityItem) {
	p := a.pal()
	isSource := a.mergeSourceID != "" && a.mergeSourceID == item.ID
	bg, border := p.subtle, p.border
	if isSource {
		bg, border = p.warnBg, p.warn
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Gap(12),
	).Children(func() {
		if item.Kind == storage.EntityPerformer {
			a.deskAvatarCircle(item.Name, item.AvatarAsset, 36)
		} else if item.AvatarAsset != "" {
			a.deskMiniThumb("", item.Name, item.AvatarAsset, 36, 36)
		}
		ui.ButtonBase().Key(key + "-open").Label(item.Name).Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(item.Name).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
				if len(item.Aliases) > 0 {
					ui.Text(strings.Join(item.Aliases, " · ")).Style(s.FontSize(11), s.TextColor(p.muted))
				}
			})
		}).OnClick(func() {
			a.filterLibraryByEntity(item.Kind, item.ID, item.Name)
		})

		ui.Text(L.ExploreWorksCount(item.WorkCount)).Style(s.FontSize(12), s.TextColor(p.muted))

		if a.mergeSourceID == "" {
			ui.Button(L.ExploreMerge()).Key(key+"-merge").Style(
				s.Background(p.pane), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(a.act(func() {
				a.mergeSourceID = item.ID
				a.mergeSourceName = item.Name
			}))
		} else if !isSource {
			kind := item.Kind
			targetID := item.ID
			sourceID := a.mergeSourceID
			ui.Button(L.ExploreMergeInto()).Key(key+"-into").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(4, 10),
			).OnClick(func() {
				a.mergeSourceID = ""
				a.mergeSourceName = ""
				a.changed()
				a.async(func() {
					_ = a.node.MergeEntities(a.ctx, kind, targetID, sourceID)
				})
			})
		}
	})
}
