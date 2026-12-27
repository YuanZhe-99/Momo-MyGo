package gui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// explorePage renders the native Explore view for browsing Performers, Studios,
// Series, and Tags, filtering the Library by any entity, and safely merging
// duplicate entities while preserving aliases (matching design/Catalog.html).
func (a *App) explorePage() {
	p := a.pal()
	switchKind := func(kind string) func() {
		return func() {
			if a.exploreKind == kind {
				return
			}
			a.exploreKind = kind
			a.mergeSourceID = ""
			a.mergeSourceName = ""
			a.changed()
			a.Refresh()
		}
	}
	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icCompass).Style(s.Width(18), s.Height(18), s.TextColor(p.muted)) },
		title: L.ExploreTitle(),
		sub:   strconv.Itoa(a.exploreTotal),
		actions: func() {
			segControl(p, "exp-tabs", []segOpt{
				{key: "exp-perf", label: L.ExploreTabPerformers(), active: a.exploreKind == storage.EntityPerformer || a.exploreKind == "", onClick: switchKind(storage.EntityPerformer)},
				{key: "exp-stud", label: L.ExploreTabStudios(), active: a.exploreKind == storage.EntityStudio, onClick: switchKind(storage.EntityStudio)},
				{key: "exp-ser", label: L.ExploreTabSeries(), active: a.exploreKind == storage.EntitySeries, onClick: switchKind(storage.EntitySeries)},
				{key: "exp-tag", label: L.ExploreTabTags(), active: a.exploreKind == storage.EntityTag, onClick: switchKind(storage.EntityTag)},
			})
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MaxWidth(1080), s.MinHeight(0), s.Padding(10, 24, 20, 24), s.Gap(14)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.deskSearchBar("exp-search", a.exploreSearch, L.ExploreSearchPlaceholder(), func() {
					a.Refresh()
				})
				if a.mergeSourceID != "" {
					statusPill(p, "warn", a.mergeSourceName)
					btn(p, btnOpts{
						key:     "exp-merge-cancel",
						label:   L.ExploreMergeCancel(),
						variant: btnDefault,
						small:   true,
						onClick: a.act(func() {
							a.mergeSourceID = ""
							a.mergeSourceName = ""
						}),
					})
				}
			})

			a.scrollViewScoped("explore-scroll", a.exploreKind).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.exploreItems) == 0 {
					if strings.TrimSpace(a.exploreSearch.Peek()) != "" {
						emptyBox(p, exploreEntityIcon(a.exploreKind), L.NoSearchResults(), "", func() { ui.Button(L.ActionClear()).OnClick(func() { a.exploreSearch.Set(""); a.Refresh() }) })
					} else {
						emptyBox(p, exploreEntityIcon(a.exploreKind), L.ExploreEmpty(), "", func() {
							if len(a.libraries) == 0 {
								ui.Button(L.NavAddLibrary()).OnClick(a.act(func() { a.addingLibrary = true; a.setupErr = "" }))
								return
							}
							ui.Button(L.ActionScanNow()).Disabled(a.scanning).OnClick(a.triggerScanAll)
						})
					}
					return
				}
				canMerge := len(a.exploreItems) >= 2 && a.node != nil
				rows := make([]func(), 0, len(a.exploreItems))
				for _, it := range a.exploreItems {
					item := it
					key := "exp-item-" + item.Kind + "-" + item.ID
					rows = append(rows, func() {
						a.exploreRow(key, item, canMerge)
					})
				}
				insetList(p, false, rows...)
			})
		})
	})
}

func exploreEntityIcon(kind string) *ui.SVG {
	switch kind {
	case storage.EntityStudio:
		return icBuilding
	case storage.EntitySeries:
		return icLayers
	case storage.EntityTag:
		return icTag
	default:
		return icCompass
	}
}

func (a *App) exploreRow(key string, item storage.EntityItem, canMerge bool) {
	p := a.pal()
	isSource := a.mergeSourceID != "" && a.mergeSourceID == item.ID
	bg := s.Transparent
	if isSource {
		bg = p.warnBg
	}
	sub := ""
	if len(item.Aliases) > 0 {
		sub = strings.Join(item.Aliases, " · ")
	}
	ui.Row().Key(key).Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Gap(12), s.Align(s.Center), s.Background(bg),
	).Children(func() {
		ui.ButtonBase().Key(key+"-open").Label(item.Name).Style(
			s.Grow(1), s.MinWidth(0), s.Radius(radiusCtl), s.Padding(2, 4),
			s.Hover(s.Background(p.hover)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				if item.Kind == storage.EntityPerformer {
					a.deskAvatarCircle(item.Name, item.AvatarAsset, 34)
				} else if item.AvatarAsset != "" {
					a.deskMiniThumbWithTitle("", item.Name, item.Name, item.AvatarAsset, 34, 34)
				} else {
					iconTile(p, exploreEntityIcon(item.Kind), 34, "")
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
					if sub != "" {
						ui.Text(sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
			})
		}).OnClick(func() {
			a.filterLibraryByEntity(item.Kind, item.ID, item.Name)
		})

		ui.Text(L.ExploreWorksCount(item.WorkCount)).Style(
			s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoWrap(true), s.NoShrink(true),
		)

		switch {
		case a.mergeSourceID == "":
			btn(p, btnOpts{
				key:      key + "-merge",
				icon:     icMerge,
				label:    L.ExploreMerge(),
				variant:  btnDefault,
				small:    true,
				disabled: !canMerge,
				onClick: a.act(func() {
					a.mergeSourceID = item.ID
					a.mergeSourceName = item.Name
				}),
			})
		case isSource:
			statusPill(p, "warn", L.DevicesSelected())
		default:
			kind := item.Kind
			targetID := item.ID
			sourceID := a.mergeSourceID
			btn(p, btnOpts{
				key:      key + "-into",
				icon:     icMerge,
				label:    L.ExploreMergeInto(),
				variant:  btnPrimary,
				small:    true,
				disabled: a.node == nil,
				onClick: func() {
					a.mergeSourceID = ""
					a.mergeSourceName = ""
					a.changed()
					a.async(func() {
						_ = a.node.MergeEntities(a.ctx, kind, targetID, sourceID)
					})
				},
			})
		}
	})
}
