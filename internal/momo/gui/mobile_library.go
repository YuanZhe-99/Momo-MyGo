package gui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// mobileLibraryToolbar stays reachable while the poster grid or list scrolls.
func (a *App) mobileLibraryToolbar(mc mobileColors) {
	ms := a.mobile
	type controls struct {
		prefs                libraryPrefs
		grid, open, filtered bool
		count                int
	}
	show(a, func() controls {
		return controls{a.prefs.Library, a.libraryGrid, ms.filtersOpen, a.mobileHasFilters(), a.activeFilterCount()}
	}, func(st controls) {
		ui.Row().Key("mob-library-tools").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.PaddingTop(8)).Children(func() {
			label := L.LibFilters()
			if st.count > 0 {
				label += " · " + strconv.Itoa(st.count)
			}
			m3FilterChip(mc, "mob-filter", icSliders, label, st.open || st.filtered, false).Style(s.NoShrink(false), s.MinWidth(0)).OnClick(a.act(func() {
				ms.filtersOpen = !ms.filtersOpen

				if ms.filtersOpen {
					a.mobileRefreshPeerPerms()
				}
			}))
			menu := ui.PopoverMenuButtonOptions{Item: s.Height(mobileMenuRowHeight)}
			m3FilterChip(mc, "mob-sort", nil, st.prefs.libraryOrderLabel(), false, false).Style(s.NoShrink(false), s.MinWidth(0)).Tooltip(L.LibOrder()).PopoverMenuButton(func(m *ui.Menu) {
				a.libraryOrderMenu(m)
				if st.grid {
					m.Separator()
					a.librarySizeMenu(m)
				}
			}, menu)
			ui.Box().Style(s.Grow(1))
			if st.grid {

				m3IconBtn("mob-change-list", icList, L.ViewList(), mc.OnSurface, mc.SurfaceContainer).OnClick(func() { a.setLibraryGrid(false) })
			} else {
				m3IconBtn("mob-change-grid", icGrid, L.ViewGrid(), mc.OnSurface, mc.SurfaceContainer).OnClick(func() { a.setLibraryGrid(true) })
			}
		})
	})
}

// mobileLibrarySelectors keeps device filters and their popovers independent of poster loading.
func (a *App) mobileLibrarySelectors(mc mobileColors) {
	ms := a.mobile
	type selection struct {
		scope                                  string
		paired, libs, grants                   uint64
		missing                                int
		open, playable, av1, missingOnly, blur bool
	}
	show(a, func() selection {
		return selection{
			scope: a.libraryScrollScope(), paired: a.mobPairedSig(), libs: a.mobLibrariesSig(), grants: ms.permRev,
			missing: a.offlineSummary.MissingFileCount, open: ms.filtersOpen, playable: a.libraryPlayableOnly,
			av1: a.libraryAV1Only, missingOnly: a.libraryMissingOnly, blur: a.prefs.PrivacyBlur,
		}
	}, func(st selection) {
		if st.open {
			a.mobileLibraryFilters(mc)
		}
		a.scrollView("mob-chips").Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Gap(8)).Children(func() {
			m3FilterChip(mc, "ch-all", nil, L.MobAllNodes(), !a.mobileHasFilters(), false).OnClick(a.clearMobileFilters)
			for _, p := range a.peerOverview.Paired {
				if !showPeerInCatalogFilter(p, a.libraryNodeID) {
					continue
				}
				m3FilterChip(mc, "ch-"+string(p.NodeID), nil, p.DisplayName, a.libraryNodeID == p.NodeID, false).Style(s.MaxWidth(148)).OnClick(func() { a.selectMobileLibrary(p.NodeID, "", "all") })
			}
			m3FilterChip(mc, "ch-av1", icZap, L.MobAV1Filter(), st.av1, false).OnClick(func() { a.libraryAV1Only = !a.libraryAV1Only; a.applyMobileFilters() })
		})
	})
}

// mobileLibraryGrid reserves the same card width in complete and partial rows.
func (a *App) mobileLibraryGrid(items []core.CatalogSummary, cols int, split bool, mc mobileColors) {
	posterH := mobilePosterHeight
	if split {
		posterH = mobileFoldPosterHeight
	} else if cols >= 3 {
		posterH = mobileWidePosterHeight
	}
	switch a.prefs.Library.Size {
	case "small":
		posterH *= 0.8
	case "large":
		posterH *= 1.65
	}
	for start := 0; start < len(items); start += cols {
		ui.Row().Key(fmt.Sprintf("mob-r-%d-%d", cols, start)).Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			for j := range cols {
				if start+j < len(items) {
					a.mobPosterCard(items[start+j], posterH, split, mc)
				} else {
					ui.Box().Style(s.Grow(1), s.Basis(0))
				}
			}
		})
	}
}

// mobileHasFilters reports whether clearing the current scope would change the result set.
func (a *App) mobileHasFilters() bool {
	return a.libraryScope != "all" || a.libraryNodeID != "" || a.hasActiveLibraryFacets() || a.libraryAV1Only || a.libraryPlayableOnly || a.libraryMissingOnly
}

// applyMobileFilters starts at the first matching work, preserving the chosen layout.
func (a *App) applyMobileFilters() {
	a.libraryPageNum = 1
	a.resetScroll("mob-lib-scroll")
	a.changed()
	a.refreshNow(loadCatalog)
}

// clearMobileFilters restores the unfiltered global catalog.
func (a *App) clearMobileFilters() {
	a.searchInput.Set("")
	a.libraryAV1Only, a.libraryPlayableOnly = false, false
	a.selectMobileLibrary("", "", "all")
}

// selectMobileLibrary clears entity IDs when their owning computer or library changes.
func (a *App) selectMobileLibrary(node identity.NodeID, lib identity.LibraryID, scope string) {
	a.libraryNodeID, a.libraryFilterID, a.libraryScope = node, lib, scope
	a.libraryMissingOnly = false
	a.activeFilter = storage.WorkFilter{}
	a.activeFilterLabel = ""
	a.getPagesState().clearFilterLabels()
	a.applyMobileFilters()
}

// mobileLibraryFilters offers local and browse-granted remote libraries with node-scoped facets.
func (a *App) mobileLibraryFilters(mc mobileColors) {
	ms := a.mobile
	st := a.getPagesState()
	ui.Column().Key("mob-filter-panel").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			scope := func(key, label string) {
				m3FilterChip(mc, "mf-scope-"+key, nil, label, a.libraryScope == key && a.libraryNodeID == "" && a.libraryFilterID == "", false).OnClick(func() { a.selectMobileLibrary("", "", key) })
			}
			scope("all", L.ScopeAllLibraries())
			scope("local", L.ScopeLocal())
			if a.hasCatalogFilterPeers(a.libraryNodeID) {
				scope("remote", L.ScopeRemote())
			}
			pick := func(node identity.NodeID, lib identity.LibraryID, label string) {
				m3FilterChip(mc, "mf-lib-"+string(node)+"-"+string(lib), icFolder, label, a.libraryFilterID == lib && a.libraryNodeID == node, false).Style(s.MaxWidth(210)).OnClick(func() { a.selectMobileLibrary(node, lib, "all") })
			}
			for _, lib := range a.libraries {
				pick("", lib.LibraryID, lib.Name)
			}
			for _, p := range a.peerOverview.Paired {
				if !showPeerInCatalogFilter(p, a.libraryNodeID) {
					continue
				}
				sp := ms.peerPerms[p.NodeID]
				for _, grant := range sp.Libraries {
					if name := strings.TrimSpace(sp.LibraryNames[grant.LibraryID]); grant.CanBrowse && name != "" {
						if len(a.peerOverview.Paired) > 1 || len(a.libraries) > 0 {
							name = p.DisplayName + " · " + name
						}
						pick(p.NodeID, grant.LibraryID, name)
					}
				}
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			m3FilterChip(mc, "mf-playable", icPlay, L.LibFilterPlayable(), a.libraryPlayableOnly, false).OnClick(func() {
				a.libraryPlayableOnly = !a.libraryPlayableOnly
				a.libraryMissingOnly = false
				a.applyMobileFilters()
			})
			if a.offlineSummary.MissingFileCount > 0 && a.libraryNodeID == "" && a.libraryScope != "remote" {
				m3FilterChip(mc, "mf-missing", nil, L.LibFilterMissing(a.offlineSummary.MissingFileCount), a.libraryMissingOnly, false).OnClick(func() {
					a.libraryMissingOnly = !a.libraryMissingOnly
					a.libraryPlayableOnly = false
					a.applyMobileFilters()
				})
			}
			if a.hasCatalogFilterPeers(a.libraryNodeID) || len(a.libraries) > 0 {
				a.mobileFacetPicker(mc, storage.EntityStudio, L.WorkStudio(), st.studioLabel)
				a.mobileFacetPicker(mc, storage.EntityPerformer, L.WorkPerformers(), st.perfLabel)
				a.mobileFacetPicker(mc, storage.EntitySeries, L.WorkSeries(), st.seriesLabel)
				label := ""
				if n := len(st.tagLabels); n > 1 {
					label = L.LibFilterTagsCount(n)
				} else {
					for _, name := range st.tagLabels {
						label = name
					}
				}
				a.mobileFacetPicker(mc, storage.EntityTag, L.WorkTags(), label)
			}
			m3FilterChip(mc, "mf-clear", icClose, L.ActionClearFilter(), false, false).OnClick(a.clearMobileFilters)
		})
	})
}

// mobileFacetPicker searches eligible devices. Selecting a result scopes subsequent IDs to its owner.
func (a *App) mobileFacetPicker(mc mobileColors, kind, label, current string) {
	lib := a.libraryFilterID
	if current != "" && !a.prefs.PrivacyBlur {
		label = current
	}
	open := ui.NewSignal(false)
	query := ui.NewSignal("")
	type source struct {
		id     identity.NodeID
		name   string
		items  []storage.EntitySummary
		failed bool
	}
	var sources []source
	if a.libraryNodeID == "" && a.libraryScope != "remote" && len(a.libraries) > 0 {
		sources = append(sources, source{name: L.ScopeLocal()})
	}
	if a.libraryScope != "local" && !a.libraryMissingOnly && (a.libraryNodeID != "" || !a.hasActiveLibraryFacets()) {
		for _, p := range a.peerOverview.Paired {
			if !showPeerInCatalogFilter(p, a.libraryNodeID) {
				continue
			}
			if a.libraryNodeID == p.NodeID || a.libraryNodeID == "" && p.Online {
				sources = append(sources, source{id: p.NodeID, name: p.DisplayName})
			}
		}
	}
	// The result count can stay the same when the query changes. Give each
	// publication its own revision, including synchronous local results.
	choices := ui.NewSignal[uint64](0)
	notify := func() { choices.Update(func(v uint64) uint64 { return v + 1 }) }
	pending := 0
	var cancel context.CancelFunc
	load := func() {
		if cancel != nil {
			cancel()
		}
		ctx, stop := context.WithCancel(a.ctx)
		cancel = stop
		text := query.Peek()
		pending = len(sources)
		for i := range sources {
			sources[i].items = nil
			sources[i].failed = false
		}
		notify()
		for i, src := range sources {
			a.async(func() {
				items, err := a.node.LibraryFacets(ctx, src.id, lib, kind, text)
				a.laterQuiet(func() {
					if ctx.Err() != nil {
						return
					}
					sources[i].items, sources[i].failed = items, err != nil
					pending--
					notify()
				})
			})
		}
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	anchor := m3FilterChip(mc, "mf-"+kind, icChevronDown, label, current != "", a.node == nil || len(sources) == 0).Style(s.MaxWidth(202)).OnClick(func() { load(); open.Set(true) })
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(s.Width(254), s.Padding(10), s.Radius(mobileChipRadius), s.Background(mc.SurfaceContainerHigh), s.Shadow(mobileDockShadow))
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.TextInput(query).Search().Key("mf-query-"+kind).Label(L.ExploreSearchPlaceholder()).Placeholder(L.ExploreSearchPlaceholder()).Style(s.Width(s.Fill), s.Height(40)).OnChange(load)
			ui.DynamicOn(choices.Get, func(_ uint64) {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(228)).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						row := func(node identity.NodeID, item storage.EntitySummary) {
							selected := item.ID != "" && item.Name == current
							if kind == storage.EntityTag {
								selected = slices.Contains(a.activeFilter.TagIDs, item.ID)
							}
							ui.ButtonBase().Key("mf-pick-"+kind+"-"+string(node)+"-"+item.ID).Label(item.Name).Style(s.Width(s.Fill), s.Height(44), s.Padding(0, 10), s.Pressed(s.Opacity(mobilePressOpacity))).OnClick(func() {
								open.Set(false)
								a.pickMobileFacet(node, kind, item)
							}).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
									ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(mc.OnSurface))
									if selected {
										ui.Icon(icCheck).Style(s.Width(16), s.Height(16), s.TextColor(mc.Primary))
									}
								})
							})
						}
						row("", storage.EntitySummary{Name: L.ScopeAll()})
						found, failed := false, false
						for _, src := range sources {
							failed = failed || src.failed
							if len(src.items) == 0 {
								continue
							}
							found = true
							if len(sources) > 1 {
								m3SectionLabel(mc, src.name)
							}
							for _, item := range src.items {
								row(src.id, item)
							}
						}
						if pending > 0 {
							ui.Spinner()
						} else if failed {
							ui.Text(L.LibBrowseUnavailable()).Style(s.TextColor(mc.Error))
						} else if !found {
							ui.Text(L.ExploreEmpty()).Style(s.TextColor(mc.OnSurfaceVariant))
						}
					})
				})
			})
		})
	})
}

// pickMobileFacet combines independent entity filters, with intersection semantics for tags.
func (a *App) pickMobileFacet(node identity.NodeID, kind string, item storage.EntitySummary) {
	st := a.getPagesState()
	if item.ID == "" {
		item.Name = ""
	} else if node != "" {
		a.libraryNodeID = node
		a.libraryScope = "all"
	} else if a.libraryFilterID == "" {
		a.libraryScope = "local"
	}
	f := &a.activeFilter
	switch kind {
	case storage.EntityStudio:
		f.StudioID, st.studioLabel = item.ID, item.Name
	case storage.EntitySeries:
		f.SeriesID, st.seriesLabel = item.ID, item.Name
	case storage.EntityPerformer:
		f.PerformerID, st.perfLabel = item.ID, item.Name
	case storage.EntityTag:
		if item.ID == "" {
			f.TagIDs = nil
			st.tagLabels = map[string]string{}
		} else if i := slices.Index(f.TagIDs, item.ID); i >= 0 {
			f.TagIDs = slices.Delete(f.TagIDs, i, i+1)
			delete(st.tagLabels, item.ID)
		} else {
			f.TagIDs = append(f.TagIDs, item.ID)
			st.tagLabels[item.ID] = item.Name
		}
	}
	a.applyMobileFilters()
}

// mobileLibraryRow keeps title masking and availability visible in the compact list.
func (a *App) mobileLibraryRow(it core.CatalogSummary, mc mobileColors) {
	title := displayTitle(it.Title, it.Code, L.WorkDetailsTitle())
	var fields []string
	if it.Code != "" && it.Code != title {
		fields = append(fields, it.Code)
	}
	if a.prefs.PrivacyBlur {
		title = L.PrivacyHiddenTitle()
	} else {
		if year := libraryYear(it.ReleaseDate); year != "" {
			fields = append(fields, year)
		}
		if it.StudioName != "" {
			fields = append(fields, it.StudioName)
		}
	}
	if it.LocalAvailable {
		fields = append(fields, L.ScopeLocal())
	} else if it.OnlinePeerCount > 0 {
		fields = append(fields, L.ScopeRemote())
	} else {
		fields = append(fields, L.MobOffline())
	}
	if codec := m3CodecLabel(it.VideoCodec); codec != "" {
		fields = append(fields, codec)
	}
	a.mobWorkListRow("mob-work-"+string(it.MediaID), it.MediaID, it.Code, title, strings.Join(fields, " · "), it.CoverAsset, mc)
}

// activeFilterCount includes scope and availability even with the full filter panel closed.
func (a *App) activeFilterCount() int {
	n := a.libraryFilterTarget(a.getPagesState()).facetCount()
	for _, on := range []bool{a.libraryNodeID != "" || a.libraryScope != "all", a.libraryAV1Only, a.libraryPlayableOnly, a.libraryMissingOnly} {
		if on {
			n++
		}
	}
	return n
}
