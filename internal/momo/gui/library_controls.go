package gui

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// libraryYear extracts the four-digit year used by the library's release-date order.
func libraryYear(date string) string {
	date = strings.TrimSpace(date)
	if len(date) >= 4 {
		if year, err := strconv.Atoi(date[:4]); err == nil && year >= 1000 {
			return date[:4]
		}
	}
	return ""
}

// libraryPrefs persists layout and order while keeping search, filters and shuffle seeds session-local.
type libraryPrefs struct {
	List      bool   `json:"list,omitempty"`
	Size      string `json:"size,omitempty"`
	Sort      string `json:"sort,omitempty"`
	Ascending bool   `json:"ascending,omitempty"`
}

// desktopCardWidth supplies the minimum column width for each responsive grid density.
func (p libraryPrefs) desktopCardWidth() float32 {
	switch p.Size {
	case "small":
		return 118
	case "large":
		return 212
	}
	return 154
}

// mobileColumns keeps the phone and foldable master pane responsive at each card size.
func (p libraryPrefs) mobileColumns(width float32, split bool) int {
	cols := 2
	if !split {
		if width >= 700 {
			cols = 4
		} else if width >= 560 {
			cols = 3
		}
	}
	switch p.Size {
	case "small":
		return cols + 1
	case "large":
		return cols - 1
	}
	return cols
}

// setLibraryGrid retains the current results while switching their presentation.
func (a *App) setLibraryGrid(grid bool) {
	p := a.prefs
	p.Library.List = !grid
	a.libraryGrid = grid
	a.resetScroll("mob-lib-scroll")
	a.resetScroll("lib-scroll")
	a.savePrefs(p)
}

// libraryOrderLabel shows the current field and direction on both device classes.
func (p libraryPrefs) libraryOrderLabel() string {
	label := L.LibUpdated()
	switch p.Sort {
	case "name":
		label = L.LibName()
	case "year":
		label = L.LibColYear()
	case "random":
		label = L.LibRandom()
	}
	if p.Ascending {
		return label + " ↑"
	}
	return label + " ↓"
}

// libraryOrderButtons places compact sort and size menus alongside the desktop view switch.
func (a *App) libraryOrderButtons(p *palette) {
	pr := a.prefs.Library
	a.filterDropdownPill(p, "lib-order", nil, pr.libraryOrderLabel(), false, nil).Tooltip(L.LibOrder()).PopoverMenuButton(a.libraryOrderMenu)
	if a.libraryGrid {
		size := L.LibMedium()
		switch pr.Size {
		case "small":
			size = L.LibSmall()
		case "large":
			size = L.LibLarge()
		}
		a.filterDropdownPill(p, "lib-size", icGrid, size, false, nil).Tooltip(L.LibCardSize()).PopoverMenuButton(a.librarySizeMenu)
	}
}

// librarySizeMenu changes the column count without requerying the catalog.
func (a *App) librarySizeMenu(m *ui.Menu) {
	for _, opt := range []struct{ value, label string }{{"small", L.LibSmall()}, {"", L.LibMedium()}, {"large", L.LibLarge()}} {
		m.Item(opt.label).Radio(a.prefs.Library.Size == opt.value).OnClick(func() {
			p := a.prefs
			p.Library.Size = opt.value
			a.resetScroll("mob-lib-scroll")
			a.resetScroll("lib-scroll")
			a.savePrefs(p)
		})
	}
}

// libraryOrderMenu shares ordering actions and an explicit reshuffle command between desktop and Android.
func (a *App) libraryOrderMenu(m *ui.Menu) {
	cur := a.prefs.Library
	apply := func(field string, ascending, shuffle bool) {
		p := a.prefs
		if field == "updated" && !ascending {
			field = ""
		}
		if field == "" && ascending {
			field = "updated"
		}
		p.Library.Sort, p.Library.Ascending = field, ascending
		if shuffle {
			a.librarySeed++
		}
		a.libraryPageNum = 1
		a.resetScroll("mob-lib-scroll")
		a.resetScroll("lib-scroll")
		a.savePrefs(p)
		a.Refresh()
	}
	for _, opt := range []struct{ field, label string }{{"updated", L.LibUpdated()}, {"name", L.LibName()}, {"year", L.LibColYear()}, {"random", L.LibRandom()}} {
		active := cur.Sort == opt.field || opt.field == "updated" && cur.Sort == ""
		m.Item(opt.label).Radio(active).OnClick(func() { apply(opt.field, cur.Ascending, opt.field == "random" && !active) })
	}
	m.Separator()
	m.Item(L.LibAscending()).Radio(cur.Ascending).OnClick(func() { apply(cur.Sort, true, false) })
	m.Item(L.LibDescending()).Radio(!cur.Ascending).OnClick(func() { apply(cur.Sort, false, false) })
	if cur.Sort == "random" {
		m.Item(L.LibShuffle()).OnClick(func() { apply(cur.Sort, cur.Ascending, true) })
	}
}
