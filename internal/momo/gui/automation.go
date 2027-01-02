package gui

import (
	"context"
	"errors"
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-UI/forms"
	"github.com/YuanZhe-99/MyGo-UI/reactive"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/migrate"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/config"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	fetch "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"github.com/YuanZhe-99/MyGo-MediaCore/ffmpegbin"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// manageOpsState stores lightweight per-App transient state for the Review,
// Organize, Sources, Tasks, Import, and AV1 Optimizer management views without
// altering App's struct layout.
type manageOpsState struct {
	mu sync.Mutex

	// Review per-library scope, multi-select batch, and live detail state.
	reviewLibID     identity.LibraryID
	reviewScoped    bool
	reviewItems     []storage.ReviewItem
	reviewSeq       uint64
	reviewErr       string
	reviewChecked   map[string]bool
	reviewDetailID  identity.MediaID
	reviewDetail    *core.WorkDetail
	reviewDetailSeq uint64
	reviewBatchBusy bool

	// Organize state.
	orgSyncedLibID  identity.LibraryID
	orgSyncedPeers  []string
	orgPeerSeq      uint64
	orgBusy         bool
	orgAction       string // "", "preview", "apply", "undo"
	orgShowBatches  bool
	orgTplLoadedLib identity.LibraryID
	orgPreviewSig   string

	// Sources per-library override, filter, expansion, probe & feedback state.
	srcTab            string
	srcSettings       bool
	srcDisabled       bool
	srcFilter         string // "", "works", "people", "setup"
	srcOverrideLib    identity.LibraryID
	srcOverrides      []storage.LibraryFetchProvider
	srcOverrideSeq    uint64
	srcLibPrioInputs  map[string]*ui.Signal[string]
	srcOverrideFailed bool
	srcChecking       bool
	srcFetchBusy      bool
	srcFetchLibrary   identity.LibraryID
	srcExpanded       map[string]bool
	srcSiteStatuses   map[string]fetch.SiteStatus
	srcNotice         string
	srcNoticeTone     string // "ok", "warn", "danger"

	// User-assisted verification & single-work fetch transient state.
	verification      *verificationWindow
	confirmLoginClear string
	loginNotice       string
	clearingLogin     bool
	credentialBusy    bool
	verified          mediagui.VerificationSessions[*verificationWindow]
	openCheck         func(fetch.PendingChallenge, fetch.SiteSpec)
	verifyOffered     map[string]bool
	verifyPending     []fetch.PendingChallenge
	verifyManual      string
	verifyCookie      *ui.Signal[string]
	siteInputs        map[string]*ui.Signal[string]
	verifyBusy        map[string]bool
	verifyFailure     map[string]string
	openExternalFn    func(string) error
	workFetchBusy     map[identity.MediaID]bool

	// Persistent scroll offsets survive DynamicOn/region rebuilds across
	// collapsible cards, toggles, and background refreshes; scrollScope resets
	// a container to (0, 0) when its logical page/tab/work/step changes.
	scrolls     reactive.ScrollRegistry
	scrollScope map[string]string

	// Tasks detail disclosure state (absent = defaultExpanded: true for
	// needs_attention/failed so redacted diagnostics stay visible, false for
	// finished/cancelled tasks so long logs stay compact until opened).
	taskLogOpen map[string]bool

	// Import wizard state.
	importCovers          *ui.Signal[bool]
	importEntities        *ui.Signal[bool]
	importWatchLater      *ui.Signal[string]
	importJFMeta          *ui.Signal[bool]
	importJFCovers        *ui.Signal[bool]
	importJFEntities      *ui.Signal[bool]
	importJFFavs          *ui.Signal[bool]
	importJFProg          *ui.Signal[bool]
	importJellyfinOpen    bool
	importJFAuthMode      string // "" or "password" (default), "apikey"
	importJFPass          *ui.Signal[string]
	importJFSessionToken  string
	importJFSessionUserID string
	importJFTesting       bool
	importJFTestSeq       uint64
	importJFStatus        *migrate.JellyfinStatus
	importJFTestErr       string
	importJFTestedKey     string
	importJFSkipped       bool
	importWarn            string
	importMappingsOpen    bool
	importDiscovery       *migrate.PeachDiscovery
	importDiscoverDir     string
	importDiscoverBusy    bool
	importDiscoverSeq     uint64
	importDiscoverErr     string
	importProfileID       string
	importBusy            bool
	importApplying        bool
	importDoneNotice      string

	// Optimizer transient load/busy flags.
	optPolicySeq        uint64
	optProbing          bool
	optScanning         bool
	optConfirmDelRecID  string
	optRecBusy          bool
	optFFmpegInstalling bool
	optFFmpegProgress   ffmpegbin.InstallProgress
	optFFmpegCancel     context.CancelFunc
	optProbeDetailsOpen bool

	// Duplicate video cleanup scan & selection state.
	dupLibID         identity.LibraryID
	dupPref          string
	dupFilter        string
	dupReport        core.DuplicateScanReport
	dupLoaded        bool
	dupScanning      bool
	dupCleaning      bool
	dupScanSeq       uint64
	dupSelectedGroup string
	dupRemove        map[identity.FileID]bool
	dupConfirmTarget string
	dupPartEditGroup string
	dupPartOrder     []identity.FileID
	dupPartSaving    bool
	dupNotice        string
	dupNoticeTone    string // "ok", "warn", "danger"
}

var (
	manageOpsMu     sync.Mutex
	manageOpsStates = map[weak.Pointer[App]]*manageOpsState{}
)

// getManageState returns the lazily initialized manageOpsState for a and binds
// a cleanup callback so entries are reclaimed when a is garbage-collected.
func (a *App) getManageState() *manageOpsState {
	wp := weak.Make(a)
	manageOpsMu.Lock()
	defer manageOpsMu.Unlock()
	if st, ok := manageOpsStates[wp]; ok {
		return st
	}
	st := &manageOpsState{
		scrolls:         reactive.ScrollRegistry{},
		scrollScope:     map[string]string{},
		taskLogOpen:     map[string]bool{},
		reviewChecked:   map[string]bool{},
		srcExpanded:     map[string]bool{},
		srcSiteStatuses: map[string]fetch.SiteStatus{},
		verifyCookie:    ui.NewSignal(""), verifyBusy: map[string]bool{}, verifyFailure: map[string]string{},
		workFetchBusy:    map[identity.MediaID]bool{},
		dupRemove:        map[identity.FileID]bool{},
		importCovers:     ui.NewSignal(true),
		importEntities:   ui.NewSignal(true),
		importWatchLater: ui.NewSignal("Watch Later"),
		importJFMeta:     ui.NewSignal(false),
		importJFCovers:   ui.NewSignal(false),
		importJFEntities: ui.NewSignal(false),
		importJFFavs:     ui.NewSignal(true),
		importJFProg:     ui.NewSignal(true),
		importJFPass:     ui.NewSignal(""),
	}
	manageOpsStates[wp] = st
	runtime.AddCleanup(a, func(k weak.Pointer[App]) {
		manageOpsMu.Lock()
		delete(manageOpsStates, k)
		manageOpsMu.Unlock()
	}, wp)
	return st
}

// scrollState returns the persistent *ui.ScrollState for key, creating one on
// first use. Must be called on the UI thread (or under test harness control).
func (a *App) scrollState(key string) *ui.ScrollState {
	st := a.getManageState()
	ss, ok := st.scrolls[key]
	if !ok {
		ss = ui.NewScrollState()
		st.scrolls[key] = ss
	}
	return ss
}

// resetScroll discards or scrolls key back to (0, 0). Use when a live mounted
// scroll container switches to a new page/query without remounting.
func (a *App) resetScroll(key string) {
	st := a.getManageState()
	if ss, ok := st.scrolls[key]; ok {
		ss.ScrollTo(0, 0)
	}
}

// scrollView creates a keyed ui.ScrollView wired to a persistent ScrollState so
// DynamicOn/region rebuilds (e.g. expanding a collapsible card, toggling a
// switch, or background refreshes) preserve the user's scroll position.
func (a *App) scrollView(key string) ui.Element {
	return a.getManageState().scrolls.Track(ui.ScrollView().Key(key), key)
}

// scrollViewScoped behaves like scrollView, resetting the tracked offset to the
// top whenever scope changes (for example switching WorkDetail work ID,
// Settings tab, Import step, or library page).
func (a *App) scrollViewScoped(key, scope string) ui.Element {
	st := a.getManageState()
	if prev, ok := st.scrollScope[key]; ok && prev != scope {
		st.scrolls[key] = ui.NewScrollState()
	}
	st.scrollScope[key] = scope
	return a.getManageState().scrolls.Track(ui.ScrollView().Key(key), key)
}

// taskLogExpanded reports whether task tid's redacted log disclosure is open.
func (a *App) taskLogExpanded(st *manageOpsState, tid string, defaultExpanded bool) bool {
	if open, set := st.taskLogOpen[tid]; set {
		return open
	}
	return defaultExpanded
}

// renderTaskLogToggle renders the Show/Hide details button for a task's log,
// displaying the line count when the log spans multiple lines.
func (a *App) renderTaskLogToggle(p *palette, st *manageOpsState, tid, rawLog string, defaultExpanded bool) {
	trimmed := strings.TrimSpace(rawLog)
	if trimmed == "" {
		return
	}
	open := a.taskLogExpanded(st, tid, defaultExpanded)
	togLbl := L.ActionShowDetails()
	togIc := icChevronR
	if open {
		togLbl = L.ActionHideDetails()
		togIc = icChevronDown
	}
	lines := strings.Count(trimmed, "\n") + 1
	if lines > 1 {
		togLbl = fmt.Sprintf("%s (%d)", togLbl, lines)
	}
	btn(p, btnOpts{
		key:     "task-log-tog-" + tid,
		icon:    togIc,
		label:   togLbl,
		variant: btnGhost,
		small:   true,
		onClick: a.act(func() {
			next := !open
			st.taskLogOpen[tid] = next
			if !next {
				delete(st.scrolls, "task-log-scroll-"+tid)
			}
		}),
	})
}

// renderTaskLogBox renders a redacted task log inside a height-capped,
// scrollable container (maxH DIPs) so large fetch/sync logs never stretch the
// Tasks page vertically.
func (a *App) renderTaskLogBox(p *palette, tid, rawLog string, maxH float32) {
	mediagui.TaskLog(a.getManageState().scrolls, taskColors(p), tid, rawLog, maxH)
}

// sectionGroupHeader renders the compact section heading bar with optional scope tag, right hint, and action.
func sectionGroupHeader(p *palette, title, tag, right string, trail func()) {
	ui.Row().Style(
		s.MinHeight(28), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 2), s.MarginBottom(6),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
		if tag != "" {
			scopeTag(p, tag)
		}
		ui.Box().Style(s.Grow(1))
		if right != "" {
			ui.Text(right).Style(s.FontSize(11.5), s.TextColor(p.faint), s.NoWrap(true))
		}
		if trail != nil {
			trail()
		}
	})
}

// findLibrary returns a pointer to the library matching id inside a.libraries,
// or nil when absent.
func (a *App) findLibrary(id identity.LibraryID) *storage.Library {
	if id == "" {
		return nil
	}
	for i := range a.libraries {
		if a.libraries[i].LibraryID == id {
			return &a.libraries[i]
		}
	}
	return nil
}

// resolveManagedLibrary returns preferred when present, falling back to the
// shared selectedLibraryID or the first library so the active library is always
// explicitly rendered in the view's scopeBar (never hidden). Returns nil when
// no libraries exist.
func (a *App) resolveManagedLibrary(preferred identity.LibraryID) *storage.Library {
	if l := a.findLibrary(preferred); l != nil {
		return l
	}
	if l := a.findLibrary(a.selectedLibraryID); l != nil {
		return l
	}
	if len(a.libraries) > 0 {
		return &a.libraries[0]
	}
	return nil
}

// patchLocalLibrary updates a single library entry inside a.libraries on the
// main thread so toggles and edits reflect immediately before Refresh returns.
func (a *App) patchLocalLibrary(updated storage.Library) {
	for i := range a.libraries {
		if a.libraries[i].LibraryID == updated.LibraryID {
			a.libraries[i] = updated
			return
		}
	}
}

// libraryScopePicker renders the explicit library dropdown inside scopeBar.
// Inputs: includeAll adds an "All libraries" ("") option; read returns the
// currently selected LibraryID; onSelect receives the user's new pick.
func (a *App) libraryScopePicker(p *palette, key string, includeAll bool, current identity.LibraryID, read func() identity.LibraryID, onSelect func(identity.LibraryID)) {
	if len(a.libraries) == 0 && !includeAll {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(radiusCtl), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
			ui.Icon(icFolder).Style(s.Width(14), s.Height(14), s.TextColor(p.faint), s.NoShrink(true))
			ui.Text(L.ScopeNoLibraries()).Style(s.FontSize(13), s.TextColor(p.muted), s.NoWrap(true))
		})
		return
	}

	opts := make([]string, 0, len(a.libraries)+1)
	names := make(map[string]string, len(a.libraries)+1)
	if includeAll {
		opts = append(opts, "")
		names[""] = L.ScopeAllLibraries()
	}
	for _, lib := range a.libraries {
		id := string(lib.LibraryID)
		opts = append(opts, id)
		names[id] = lib.Name
	}

	curStr := string(current)
	if _, ok := names[curStr]; !ok && len(opts) > 0 {
		curStr = opts[0]
	}

	sig := syncedSignal(func() string {
		a.rev.Get()
		if read != nil {
			v := string(read())
			if _, ok := names[v]; ok {
				return v
			}
		}
		return curStr
	})

	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Icon(icFolder).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText), s.NoShrink(true))
		el := ui.SelectNamed(sig, opts, func(v string) string {
			if n, ok := names[v]; ok {
				return n
			}
			return L.ScopeSelectLibrary()
		}).Key(key).Label(L.ScopeSelectLibrary()).Style(
			s.MinWidth(190), s.Height(30), s.FontSize(13),
		)
		if onSelect != nil {
			el.OnChange(func() {
				next := identity.LibraryID(sig.Peek())
				if next != current {
					onSelect(next)
				}
			})
		}
	})
}

// reviewKindMeta maps a ReviewItem.Kind token to its semantic tone, localized
// badge label, and filter category ("conflict", "edition", or "sync").
func reviewKindMeta(kind string) (tone, label, category string) {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch {
	case k == "encode_diff":
		return "accent", L.ReviewKindSync(), "sync"
	case k == "sync_path_conflict" || strings.HasPrefix(k, "sync"):
		return "warn", L.ReviewKindSync(), "sync"
	case strings.Contains(k, "edition"):
		return "accent", L.ReviewKindEdition(), "edition"
	case strings.Contains(k, "unmatched"):
		return "warn", L.ReviewKindUnmatched(), "conflict"
	default:
		return "warn", L.ReviewKindMatch(), "conflict"
	}
}

// reviewSourceLabel converts a ReviewCandidate.Source identifier into calm
// localized copy without surfacing raw snake_case tokens.
func reviewSourceLabel(source string) string {
	raw := strings.TrimSpace(source)
	low := strings.ToLower(raw)
	switch {
	case raw == "", low == "current":
		return L.ReviewCurrent()
	case low == "local":
		return L.SourceNameLocal()
	case strings.HasPrefix(low, "imported"):
		if strings.Contains(low, "jellyfin") {
			return L.HistoryImportedFrom("Jellyfin")
		}
		if strings.Contains(low, "peach") {
			return L.HistoryImportedFrom("Peach")
		}
		return L.ImportTitle()
	case low == "peach":
		return L.HistoryImportedFrom("Peach")
	case low == "jellyfin":
		return L.HistoryImportedFrom("Jellyfin")
	case strings.HasPrefix(low, "sync"):
		return L.NavSync()
	case isBuiltinProviderID(low):
		return localizedProviderName(low, "")
	default:
		if sp, ok := fetch.SiteSpecByID(low); ok {
			return localizedSiteLabel(sp)
		}
		return raw
	}
}

// reviewFieldLabel resolves a review candidate field key to localized copy,
// returning ok=false for internal or unsupported keys.
func reviewFieldLabel(field string) (label string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "title", "studio", "series", "release_date", "performers", "tags", "synopsis", "cover":
		return workFieldLabel(field), true
	case "translated_title":
		return L.WorkTranslatedTitle(), true
	case "publisher":
		return L.WorkPublisher(), true
	default:
		return "", false
	}
}

// reviewSummaryText returns a redacted, localized summary for a review item,
// translating backend-generated English summary templates into the active locale.
func reviewSummaryText(item storage.ReviewItem) string {
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	raw := strings.TrimSpace(item.Summary)
	switch {
	case kind == "encode_diff":
		return L.SyncReasonEncodeDiff()
	case kind == "sync_path_conflict":
		return L.ReviewSummarySyncPathConflict()
	case kind == "edition_unknown":
		return L.ReviewSummaryEditionUnknown()
	case kind == "edition_mismatch":
		for _, c := range item.Candidates {
			if rc := strings.TrimSpace(c.Fields["reasonCode"]); rc != "" {
				if _, lbl := importReasonMeta(rc, ""); lbl != "" {
					return lbl
				}
			}
		}
		return L.ReviewSummaryEditionMismatch()
	case kind == "fetch_conflict" || strings.HasPrefix(strings.ToLower(raw), "providers disagree on "):
		const prefix = "providers disagree on "
		var fields []string
		if len(raw) > len(prefix) && strings.HasPrefix(strings.ToLower(raw), prefix) {
			for _, part := range strings.Split(raw[len(prefix):], ",") {
				if lbl, ok := reviewFieldLabel(part); ok {
					fields = append(fields, lbl)
				}
			}
		}
		if len(fields) == 0 {
			seen := map[string]bool{}
			vals := map[string]string{}
			for _, c := range item.Candidates {
				if strings.EqualFold(strings.TrimSpace(c.Source), "current") {
					continue
				}
				for k, v := range c.Fields {
					tv := strings.TrimSpace(v)
					if tv == "" {
						continue
					}
					if prev, ok := vals[k]; ok && !strings.EqualFold(prev, tv) && !seen[k] {
						if lbl, lok := reviewFieldLabel(k); lok {
							seen[k] = true
							fields = append(fields, lbl)
						}
					} else if !ok {
						vals[k] = tv
					}
				}
			}
		}
		if len(fields) > 0 {
			return L.ReviewSummaryProvidersDisagree(strings.Join(fields, ", "))
		}
	}
	return storage.RedactLog(raw)
}

func reviewFieldOrder() []string {
	return []string{"title", "translated_title", "studio", "publisher", "series", "release_date", "performers", "tags", "synopsis"}
}

func mergeCSVValues(a, b string) string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			t := strings.TrimSpace(part)
			if t == "" {
				continue
			}
			key := strings.ToLower(t)
			if !seen[key] {
				seen[key] = true
				out = append(out, t)
			}
		}
	}
	add(a)
	add(b)
	return strings.Join(out, ", ")
}

func splitReviewCandidates(item storage.ReviewItem, detail *core.WorkDetail) (current map[string]string, sources []storage.ReviewCandidate) {
	current = map[string]string{}
	for _, c := range item.Candidates {
		if strings.EqualFold(strings.TrimSpace(c.Source), "current") {
			for k, v := range c.Fields {
				if tv := strings.TrimSpace(v); tv != "" {
					current[strings.ToLower(strings.TrimSpace(k))] = tv
				}
			}
			continue
		}
		sources = append(sources, c)
	}
	if detail != nil && detail.Work.MediaID == item.MediaID {
		setIf := func(k, v string) {
			if tv := strings.TrimSpace(v); tv != "" {
				current[k] = tv
			}
		}
		setIf("title", detail.Work.Title)
		setIf("translated_title", detail.Work.TranslatedTitle)
		setIf("studio", detail.Relations.StudioName)
		setIf("series", detail.Relations.SeriesName)
		setIf("release_date", detail.Work.ReleaseDate)
		setIf("synopsis", detail.Work.Synopsis)
		if len(detail.Relations.Performers) > 0 {
			names := make([]string, 0, len(detail.Relations.Performers))
			for _, pf := range detail.Relations.Performers {
				names = append(names, pf.Name)
			}
			setIf("performers", strings.Join(names, ", "))
		}
		if len(detail.Relations.Tags) > 0 {
			names := make([]string, 0, len(detail.Relations.Tags))
			for _, tg := range detail.Relations.Tags {
				names = append(names, tg.Name)
			}
			setIf("tags", strings.Join(names, ", "))
		}
	} else if _, ok := current["title"]; !ok && strings.TrimSpace(item.WorkTitle) != "" {
		current["title"] = strings.TrimSpace(item.WorkTitle)
	}
	return current, sources
}

func bestCandidateValueForField(field, curVal string, sources []storage.ReviewCandidate) string {
	ranked := make([]storage.ReviewCandidate, len(sources))
	copy(ranked, sources)
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].Confidence > ranked[j].Confidence
	})
	firstAny := ""
	for _, c := range ranked {
		v := strings.TrimSpace(c.Fields[field])
		if v == "" {
			continue
		}
		if firstAny == "" {
			firstAny = v
		}
		if !strings.EqualFold(v, strings.TrimSpace(curVal)) {
			return v
		}
	}
	return firstAny
}

func bestCandidateFieldsForItem(item storage.ReviewItem) map[string]string {
	cur, sources := splitReviewCandidates(item, nil)
	if len(sources) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, f := range reviewFieldOrder() {
		if v := bestCandidateValueForField(f, cur[f], sources); v != "" && !strings.EqualFold(v, cur[f]) {
			out[f] = v
		}
	}
	return out
}

func renderCheckBoxGlyph(p *palette, key, label string, checked, disabled bool, onClick func()) {
	bg, fg, brd := p.pane, p.muted, p.borderStrong
	if checked {
		bg, fg, brd = p.accent, p.onAccent, p.accent
	}
	el := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).Style(
		s.Width(18), s.Height(18), s.Radius(4), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(brd),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		if checked {
			ui.Icon(icCheck).Style(s.Width(11), s.Height(11), s.TextColor(fg))
		}
	})
	if onClick != nil && !disabled {
		el.OnClick(onClick)
	}
}

// reviewPage renders the Review Queue, with
// per-library scoping, filter pills (All / Matches / Editions / Sync),
// localized field labels via workFieldLabel, and clean sync-conflict handling.
func (a *App) reviewPage() {
	p := a.pal()
	st := a.getManageState()

	// Clear stale library filter when a library is deleted.
	if st.reviewLibID != "" && a.findLibrary(st.reviewLibID) == nil {
		st.reviewLibID = ""
		st.reviewScoped = false
		st.reviewItems = nil
	}

	allItems := a.reviewItems
	if st.reviewLibID != "" {
		if st.reviewScoped {
			allItems = st.reviewItems
		} else {
			var scoped []storage.ReviewItem
			for _, it := range a.reviewItems {
				if it.LibraryID == st.reviewLibID {
					scoped = append(scoped, it)
				}
			}
			allItems = scoped
		}
	}

	var countConf, countEd, countSync int
	for _, it := range allItems {
		_, _, cat := reviewKindMeta(it.Kind)
		switch cat {
		case "edition":
			countEd++
		case "sync":
			countSync++
		default:
			countConf++
		}
	}

	var filtered []storage.ReviewItem
	for _, it := range allItems {
		_, _, cat := reviewKindMeta(it.Kind)
		if a.reviewFilter != "" && cat != a.reviewFilter {
			continue
		}
		filtered = append(filtered, it)
	}

	var active *storage.ReviewItem
	activeIdx := -1
	for i := range filtered {
		if filtered[i].ReviewID == a.selectedReview {
			active = &filtered[i]
			activeIdx = i
			break
		}
	}
	if active == nil && len(filtered) > 0 {
		active = &filtered[0]
		activeIdx = 0
	}

	canApplyPicks := active != nil && len(a.reviewPicks) > 0
	nextReviewID := ""
	if activeIdx >= 0 && activeIdx+1 < len(filtered) {
		nextReviewID = filtered[activeIdx+1].ReviewID
	} else if activeIdx > 0 {
		nextReviewID = filtered[activeIdx-1].ReviewID
	}

	// The normal data notification does not reload the review queue. Invalidate
	// the detail as well because a second decision can refer to the same work.
	finishDecision := func(rid, next string, err error) {
		if err != nil {
			st.reviewErr = uiErr(err)
			return
		}
		st.reviewErr = ""
		delete(st.reviewChecked, rid)
		if a.selectedReview == rid || a.selectedReview == "" {
			a.reviewPicks = map[string]string{}
			a.selectedReview = next
		}
		st.reviewDetailID, st.reviewDetail = "", nil
		st.reviewDetailSeq++
		if st.reviewLibID != "" {
			a.loadReviewItemsByLibrary(st.reviewLibID)
		}
		a.refreshNow(loadReview | loadStatus)
	}
	resolveActive := func(lock bool) {
		if a.node == nil || active == nil || len(a.reviewPicks) == 0 {
			return
		}
		rid := active.ReviewID
		nxt := nextReviewID
		picks := make(map[string]string, len(a.reviewPicks))
		for k, v := range a.reviewPicks {
			picks[k] = v
		}
		a.async(func() {
			err := a.node.ResolveReviewItem(a.ctx, rid, picks, lock)
			a.later(func() { finishDecision(rid, nxt, err) })
		})
	}

	dismissActive := func() {
		if a.node == nil || active == nil {
			return
		}
		rid := active.ReviewID
		nxt := nextReviewID
		a.async(func() {
			err := a.node.DismissReviewItem(a.ctx, rid)
			a.later(func() { finishDecision(rid, nxt, err) })
		})
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icInbox).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.ReviewTitle(),
		sub:   L.ReviewSubtitle(),
		badge: func() {
			if len(allItems) > 0 {
				statusPill(p, "warn", L.ReviewWaitingCount(len(allItems)))
			}
		},
		actions: func() {
			if active == nil {
				return
			}
			btn(p, btnOpts{
				key:      "rev-hdr-keep",
				label:    L.ReviewKeepCurrent(),
				variant:  btnDefault,
				small:    true,
				disabled: active == nil,
				onClick:  dismissActive,
			})
			btn(p, btnOpts{
				key:      "rev-hdr-apply-next",
				icon:     icCheck,
				label:    L.ReviewApplyNext(),
				variant:  btnPrimary,
				small:    true,
				disabled: !canApplyPicks,
				onClick:  func() { resolveActive(true) },
			})
		},
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(16, 20), s.Gap(14)).Children(func() {
		if len(allItems) > 0 || st.reviewLibID != "" {
			scopeBar(p, L.ScopeLibrary(), func() {
				a.libraryScopePicker(p, "rev-lib-sel", true, st.reviewLibID, func() identity.LibraryID {
					return st.reviewLibID
				}, func(lid identity.LibraryID) {
					st.reviewLibID = lid
					a.reviewPicks = map[string]string{}
					a.selectedReview = ""
					if lid == "" {
						st.reviewScoped = false
						st.reviewItems = nil
						a.changed()
						return
					}
					a.loadReviewItemsByLibrary(lid)
				})
				ui.Box().Style(s.Grow(1))
				if len(allItems) == 0 {
					return
				}
				segControl(p, "rev-filter", []segOpt{
					{key: "rev-f-all", label: L.ReviewFilterAll(), count: strconv.Itoa(len(allItems)), active: a.reviewFilter == "", onClick: a.act(func() { a.reviewFilter = "" })},
					{key: "rev-f-conf", label: L.ReviewFilterConflict(), count: strconv.Itoa(countConf), active: a.reviewFilter == "conflict", onClick: a.act(func() { a.reviewFilter = "conflict" })},
					{key: "rev-f-ed", label: L.ReviewFilterEdition(), count: strconv.Itoa(countEd), active: a.reviewFilter == "edition", onClick: a.act(func() { a.reviewFilter = "edition" })},
					{key: "rev-f-sync", label: L.ReviewFilterSync(), count: strconv.Itoa(countSync), active: a.reviewFilter == "sync", onClick: a.act(func() { a.reviewFilter = "sync" })},
				})
			})
		}
		if st.reviewErr != "" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl), s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder)).Children(func() {
				ui.Text(st.reviewErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
			})
		}

		if len(filtered) == 0 {
			if len(allItems) > 0 {
				emptyBox(p, icInbox, L.NoSearchResults(), "", func() { ui.Button(L.ActionClearFilter()).OnClick(a.act(func() { a.reviewFilter = "" })) })
			} else {
				emptyBox(p, icInbox, L.ReviewEmpty(), L.ReviewSubtitle(), func() { ui.Button(L.NavLibrary()).OnClick(func() { a.navigateTo(pageLibrary) }) })
			}
			return
		}

		if active != nil && active.MediaID != "" && st.reviewDetailID != active.MediaID && a.node != nil {
			a.loadReviewWorkDetail(active.MediaID)
		}

		// Count currently visible checked items and batch-mergeable items.
		if st.reviewChecked == nil {
			st.reviewChecked = map[string]bool{}
		}
		var checkedItems []storage.ReviewItem
		var checkedMergeable []storage.ReviewItem
		for _, it := range filtered {
			if st.reviewChecked[it.ReviewID] {
				checkedItems = append(checkedItems, it)
				if len(bestCandidateFieldsForItem(it)) > 0 {
					checkedMergeable = append(checkedMergeable, it)
				}
			}
		}
		checkedCount := len(checkedItems)
		allChecked := len(filtered) > 0 && checkedCount == len(filtered)

		runBatchReview := func(acceptBest bool) {
			if a.node == nil || st.reviewBatchBusy || checkedCount == 0 {
				return
			}
			targets := append([]storage.ReviewItem(nil), checkedItems...)
			st.reviewBatchBusy = true
			st.reviewErr = ""
			a.changed()
			a.async(func() {
				var firstErr error
				for _, it := range targets {
					var err error
					if acceptBest {
						picks := bestCandidateFieldsForItem(it)
						if len(picks) > 0 {
							err = a.node.ResolveReviewItem(a.ctx, it.ReviewID, picks, true)
						} else {
							continue
						}
					} else {
						err = a.node.DismissReviewItem(a.ctx, it.ReviewID)
					}
					if err != nil && firstErr == nil {
						firstErr = err
					}
				}
				a.later(func() {
					st.reviewBatchBusy = false
					if firstErr != nil {
						st.reviewErr = uiErr(firstErr)
					} else {
						st.reviewErr = ""
					}
					for _, it := range targets {
						if !acceptBest || len(bestCandidateFieldsForItem(it)) > 0 {
							delete(st.reviewChecked, it.ReviewID)
						}
					}
					a.reviewPicks = map[string]string{}
					if st.reviewLibID != "" {
						a.loadReviewItemsByLibrary(st.reviewLibID)
					}
					a.Refresh()
				})
			})
		}

		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(16)).Children(func() {
			// Left queue column with Select all / Deselect all and batch actions.
			ui.Column().Style(s.Width(296), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					btn(p, btnOpts{
						key:      "rev-list-sel-all",
						label:    L.ReviewSelectAll(),
						variant:  btnGhost,
						small:    true,
						disabled: allChecked || st.reviewBatchBusy,
						onClick: a.act(func() {
							for _, it := range filtered {
								st.reviewChecked[it.ReviewID] = true
							}
						}),
					})
					btn(p, btnOpts{
						key:      "rev-list-sel-none",
						label:    L.ReviewDeselectAll(),
						variant:  btnGhost,
						small:    true,
						disabled: checkedCount == 0 || st.reviewBatchBusy,
						onClick: a.act(func() {
							for _, it := range filtered {
								delete(st.reviewChecked, it.ReviewID)
							}
						}),
					})
					ui.Box().Style(s.Grow(1))
					if checkedCount > 0 {
						statusPill(p, "accent", L.ReviewSelectedItemsCount(checkedCount))
					}
				})
				if checkedCount > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						btn(p, btnOpts{
							key:      "rev-batch-keep",
							label:    L.ReviewBatchKeepCurrent(checkedCount),
							variant:  btnDefault,
							small:    true,
							disabled: st.reviewBatchBusy || a.node == nil,
							onClick:  func() { runBatchReview(false) },
						})
						if len(checkedMergeable) > 0 {
							btn(p, btnOpts{
								key:      "rev-batch-best",
								icon:     icCheck,
								label:    L.ReviewBatchAcceptBest(len(checkedMergeable)),
								variant:  btnPrimary,
								small:    true,
								disabled: st.reviewBatchBusy || a.node == nil,
								onClick:  func() { runBatchReview(true) },
							})
						}
					})
				}

				a.scrollView("rev-list-scroll").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					rows := make([]func(), 0, len(filtered))
					for i, item := range filtered {
						it := item
						idx := i
						rows = append(rows, func() {
							id := it.ReviewID
							bg := s.Transparent
							if id == active.ReviewID {
								bg = p.tint
							}
							primary := displayTitle(it.WorkCode, a.displayTitle(it.WorkTitle), L.WorkTitle())
							tone, kindLbl, _ := reviewKindMeta(it.Kind)
							isChecked := st.reviewChecked[id]
							ui.Row().Style(
								s.Width(s.Fill), s.Background(bg), s.Align(s.Center),
								s.Padding(0, 0, 0, 10), s.Gap(6),
							).Children(func() {
								renderCheckBoxGlyph(p, "rev-chk-"+id, L.ActionSelectItem(primary), isChecked, st.reviewBatchBusy, a.act(func() {
									if st.reviewChecked[id] {
										delete(st.reviewChecked, id)
									} else {
										st.reviewChecked[id] = true
									}
								}))
								ui.ButtonBase().Key("rev-it-"+strconv.Itoa(idx)+"-"+id).Label(primary).Style(
									s.Grow(1), s.MinWidth(0), s.Padding(11, 12, 11, 6),
									s.Background(s.Transparent), s.Hover(s.Background(p.hover)), s.Align(s.Start),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
										a.deskMiniThumbWithTitle(it.MediaID, it.WorkCode, a.displayTitle(it.WorkTitle), "", 34, 48)
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
											ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
												ui.Text(primary).Style(
													s.FontSize(13), s.FontWeight(600), s.TextColor(p.text),
													s.Grow(1), s.SingleLine(true), s.Ellipsis("…"),
												)
												statusPill(p, tone, kindLbl)
											})
											if sum := reviewSummaryText(it); sum != "" {
												ui.Text(sum).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
											}
										})
									})
								}).OnClick(a.act(func() {
									a.selectedReview = id
									a.reviewPicks = map[string]string{}
								}))
							})
						})
					}
					insetList(p, false, rows...)
				})
			})

			// Right side-by-side comparison pane
			a.scrollViewScoped("rev-detail-scroll", active.ReviewID).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
					tone, kindLbl, cat := reviewKindMeta(active.Kind)
					heading := displayTitle(active.WorkCode, a.displayTitle(active.WorkTitle), L.WorkTitle())
					if active.WorkCode != "" && strings.TrimSpace(active.WorkTitle) != "" {
						heading = active.WorkCode + " · " + a.displayTitle(active.WorkTitle)
					}

					var activeDetail *core.WorkDetail
					if st.reviewDetail != nil && st.reviewDetail.Work.MediaID == active.MediaID {
						activeDetail = st.reviewDetail
					}
					lockedSet := map[string]bool{}
					if activeDetail != nil {
						for _, lf := range activeDetail.LockedFields {
							lockedSet[strings.ToLower(strings.TrimSpace(lf))] = true
							if cf := storage.CanonicalFieldLockName(lf); cf != "" {
								lockedSet[cf] = true
							}
						}
					}
					currentFields, sources := splitReviewCandidates(*active, activeDetail)

					// Item header card.
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
						s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(12),
					).Children(func() {
						a.deskMiniThumbWithTitle(active.MediaID, active.WorkCode, a.displayTitle(active.WorkTitle), "", 42, 60)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								ui.Text(heading).Style(s.FontSize(fontSection), s.FontWeight(700), s.TextColor(p.text))
								statusPill(p, tone, kindLbl)
								if lib := a.findLibrary(active.LibraryID); lib != nil {
									scopeTag(p, lib.Name)
								}
							})
							ui.Text(L.ReviewSubtitle()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							if sum := reviewSummaryText(*active); sum != "" {
								ui.Text(sum).Style(s.FontSize(fontSmall), s.TextColor(p.text))
							}
						})
						if active.MediaID != "" {
							mid := active.MediaID
							btn(p, btnOpts{
								key:     "rev-open-work",
								label:   L.ReviewOpenWork(),
								variant: btnDefault,
								small:   true,
								onClick: func() { a.openWork(mid) },
							})
						}
					})

					// Sync-specific conflict card (encode_diff / sync_path_conflict).
					if cat == "sync" && len(sources) == 0 {
						insetList(p, false, func() {
							ic := icSwitch
							if strings.EqualFold(active.Kind, "sync_path_conflict") {
								ic = icAlertTriangle
							}
							insetRow(p, func() { iconTile(p, ic, 34, tone) }, kindLbl, reviewSummaryText(*active), func() {
								btn(p, btnOpts{
									key:     "rev-open-sync",
									icon:    icSync,
									label:   L.NavSync(),
									variant: btnDefault,
									small:   true,
									onClick: func() { a.navigateTo(pageBackup) },
								})
							})
						})
					}

					// Edition mismatch / held-progress details (read-only localized comparison).
					if strings.EqualFold(active.Kind, "edition_mismatch") && len(sources) > 0 {
						for i, src := range sources {
							dur := strings.TrimSpace(src.Fields["duration"])
							pos := strings.TrimSpace(src.Fields["position"])
							rc := strings.TrimSpace(src.Fields["reasonCode"])
							if dur == "" && pos == "" && rc == "" {
								continue
							}
							ui.Column().Key("rev-edinfo-"+strconv.Itoa(i)).Style(
								s.Width(s.Fill), s.Padding(12, 16), s.Radius(radiusCard),
								s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
							).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
									ui.Text(reviewSourceLabel(src.Source)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
									if rc != "" {
										rTone, rLbl := importReasonMeta(rc, "")
										statusPill(p, rTone, rLbl)
									}
								})
								if dur != "" {
									ui.Text(L.ReviewFieldDuration()+": "+dur).Style(s.FontSize(12.5), s.TextColor(p.muted))
								}
								if pos != "" {
									ui.Text(L.ReviewFieldPosition()+": "+pos).Style(s.FontSize(12.5), s.TextColor(p.muted))
								}
							})
						}
					}

					// Collect mergeable fields present in at least one candidate.
					var mergeableFields []string
					var selectableFields []string
					for _, f := range reviewFieldOrder() {
						hasVal := false
						for _, src := range sources {
							if strings.TrimSpace(src.Fields[f]) != "" {
								hasVal = true
								break
							}
						}
						if hasVal {
							mergeableFields = append(mergeableFields, f)
							if !lockedSet[f] {
								selectableFields = append(selectableFields, f)
							}
						}
					}

					if len(mergeableFields) > 0 {
						pickedCount := 0
						for _, f := range selectableFields {
							if _, ok := a.reviewPicks[f]; ok {
								pickedCount++
							}
						}

						// Per-field selection toolbar (Select all / Deselect all + count).
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(L.ReviewSelectedFieldsCount(pickedCount, len(selectableFields))).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
							ui.Text(L.ReviewEmptyHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
							btn(p, btnOpts{
								key:      "rev-fields-sel-all",
								label:    L.ReviewSelectAllFields(),
								variant:  btnDefault,
								small:    true,
								disabled: len(selectableFields) == 0 || pickedCount == len(selectableFields),
								onClick: a.act(func() {
									if a.reviewPicks == nil {
										a.reviewPicks = map[string]string{}
									}
									for _, f := range selectableFields {
										if v := bestCandidateValueForField(f, currentFields[f], sources); v != "" {
											a.reviewPicks[f] = v
										}
									}
								}),
							})
							btn(p, btnOpts{
								key:      "rev-fields-sel-none",
								label:    L.ReviewDeselectAllFields(),
								variant:  btnGhost,
								small:    true,
								disabled: pickedCount == 0,
								onClick: a.act(func() {
									a.reviewPicks = map[string]string{}
								}),
							})
						})

						// Side-by-side before/after comparison table.
						ui.Column().Key("rev-cmp-table").Style(
							s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
							s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
						).Children(func() {
							// Column header row.
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Gap(10),
								s.Background(p.surface2), s.Align(s.Center),
							).Children(func() {
								ui.Text(L.ReviewColField()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Width(148), s.NoShrink(true))
								ui.Text(L.ReviewColCurrent()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1), s.MinWidth(130))
								for si, src := range sources {
									idx := si
									cand := src
									srcLbl := reviewSourceLabel(cand.Source)
									ui.Column().Style(s.Grow(1), s.MinWidth(140), s.Align(s.Start), s.Gap(4)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
											ui.Text(srcLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text))
											if cand.Confidence > 0 {
												statusPill(p, "ok", fmt.Sprintf("%d%%", int(cand.Confidence*100)))
											}
										})
										btn(p, btnOpts{
											key:     "rev-use-src-" + strconv.Itoa(idx),
											label:   L.ReviewUseSource(),
											variant: btnGhost,
											small:   true,
											onClick: a.act(func() {
												if a.reviewPicks == nil {
													a.reviewPicks = map[string]string{}
												}
												for _, f := range selectableFields {
													if v := strings.TrimSpace(cand.Fields[f]); v != "" && !strings.EqualFold(v, currentFields[f]) {
														a.reviewPicks[f] = v
													}
												}
											}),
										})
									})
								}
							})

							// One row per mergeable field.
							for _, field := range mergeableFields {
								fName := field
								fieldLbl, ok := reviewFieldLabel(fName)
								if !ok {
									continue
								}
								curVal := strings.TrimSpace(currentFields[fName])
								isLocked := lockedSet[fName]
								pickedVal, isPicked := a.reviewPicks[fName]
								if isLocked {
									isPicked = false
								}
								hasDiff := false
								for _, src := range sources {
									if cv := strings.TrimSpace(src.Fields[fName]); cv != "" && !strings.EqualFold(cv, curVal) {
										hasDiff = true
										break
									}
								}
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
								ui.Row().Key("rev-frow-"+fName).Style(
									s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Stretch),
								).Children(func() {
									// Field selector + label + badge.
									ui.Column().Style(s.Width(148), s.NoShrink(true), s.Align(s.Start), s.Justify(s.Center), s.Gap(4)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
											if isLocked {
												ui.Icon(icLock).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText), s.NoShrink(true))
											} else {
												renderCheckBoxGlyph(p, "rev-fchk-"+fName, fieldLbl, isPicked, false, a.act(func() {
													if a.reviewPicks == nil {
														a.reviewPicks = map[string]string{}
													}
													if _, was := a.reviewPicks[fName]; was {
														delete(a.reviewPicks, fName)
													} else if v := bestCandidateValueForField(fName, curVal, sources); v != "" {
														a.reviewPicks[fName] = v
													}
												}))
											}
											ui.Text(fieldLbl).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
										})
										if isLocked {
											specChip(p, L.ReviewLockedBadge())
										} else if hasDiff {
											specChip(p, L.ReviewChangedBadge())
										}
									})

									// Current (before) cell.
									curSelected := !isPicked
									curBg, curBrd := p.pane, p.border
									if curSelected {
										curBg, curBrd = p.tint, p.tintBorder
									}
									curText := curVal
									curCol := p.text
									if curText == "" {
										curText = "—"
										curCol = p.faint
									}
									ui.ButtonBase().Key("rev-cur-"+fName).Label(L.ReviewColCurrent()+": "+curText).Disabled(isLocked).Style(
										s.Grow(1), s.MinWidth(130), s.Padding(8, 10), s.Radius(radiusCtl),
										s.Background(curBg), s.BorderWidth(1), s.BorderColor(curBrd),
										s.Align(s.Start), s.Hover(s.BorderColor(p.borderStrong)),
									).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
											if curSelected {
												ui.Icon(icCheck).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText), s.NoShrink(true))
											}
											ui.Text(curText).Style(s.FontSize(12.5), s.TextColor(curCol), s.Grow(1))
										})
									}).OnClick(a.act(func() {
										delete(a.reviewPicks, fName)
									}))

									// Candidate (after) cells.
									isListField := fName == "performers" || fName == "tags"
									for si, src := range sources {
										idx := si
										cVal := strings.TrimSpace(src.Fields[fName])
										if cVal == "" {
											ui.Box().Style(
												s.Grow(1), s.MinWidth(140), s.Padding(8, 10), s.Radius(radiusCtl),
												s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.hairline),
											).Children(func() {
												ui.Text("—").Style(s.FontSize(12.5), s.TextColor(p.faint))
											})
											continue
										}
										differs := !strings.EqualFold(cVal, curVal)
										selected := isPicked && pickedVal == cVal
										combinedVal := ""
										combinedSelected := false
										if isListField && curVal != "" && differs && !isLocked {
											combinedVal = mergeCSVValues(curVal, cVal)
											if combinedVal != "" && !strings.EqualFold(combinedVal, curVal) && !strings.EqualFold(combinedVal, cVal) {
												combinedSelected = isPicked && pickedVal == combinedVal
											} else {
												combinedVal = ""
											}
										}
										cBg, cBrd := p.pane, p.border
										if selected || combinedSelected {
											cBg, cBrd = p.tint, p.tintBorder
										} else if differs && !isLocked {
											cBg, cBrd = p.warnBg, p.warnBorder
										}
										ui.Column().Style(s.Grow(1), s.MinWidth(140), s.Gap(4)).Children(func() {
											ui.ButtonBase().Key(fmt.Sprintf("rev-cell-%d-%s", idx, fName)).Label(fieldLbl+": "+cVal).Disabled(isLocked).Style(
												s.Width(s.Fill), s.Grow(1), s.Padding(8, 10), s.Radius(radiusCtl),
												s.Background(cBg), s.BorderWidth(1), s.BorderColor(cBrd),
												s.Align(s.Start), s.Hover(s.BorderColor(p.borderStrong)),
											).Children(func() {
												ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
													if selected {
														ui.Icon(icCheck).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText), s.NoShrink(true))
													}
													ui.Text(cVal).Style(s.FontSize(12.5), s.TextColor(p.text), s.Grow(1))
												})
											}).OnClick(a.act(func() {
												if a.reviewPicks == nil {
													a.reviewPicks = map[string]string{}
												}
												if a.reviewPicks[fName] == cVal {
													delete(a.reviewPicks, fName)
												} else {
													a.reviewPicks[fName] = cVal
												}
											}))
											if combinedVal != "" {
												cv := combinedVal
												combVar := btnGhost
												if combinedSelected {
													combVar = btnDefault
												}
												btn(p, btnOpts{
													key:     fmt.Sprintf("rev-comb-%d-%s", idx, fName),
													icon:    icPlus,
													label:   L.ReviewCombineBoth(),
													variant: combVar,
													small:   true,
													onClick: a.act(func() {
														if a.reviewPicks == nil {
															a.reviewPicks = map[string]string{}
														}
														if a.reviewPicks[fName] == cv {
															delete(a.reviewPicks, fName)
														} else {
															a.reviewPicks[fName] = cv
														}
													}),
												})
											}
										})
									}
								})
							}
						})
					}

					// Bottom action row.
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.Wrap(true)).Children(func() {
						btn(p, btnOpts{
							key:      "rev-dismiss",
							label:    L.ReviewKeepCurrent(),
							variant:  btnDefault,
							disabled: active == nil,
							onClick:  dismissActive,
						})
						btn(p, btnOpts{
							key:      "rev-apply-sel",
							label:    L.ReviewApplySelected(),
							variant:  btnDefault,
							disabled: !canApplyPicks,
							onClick:  func() { resolveActive(false) },
						})
						btn(p, btnOpts{
							key:      "rev-lock-confirm",
							icon:     icCheck,
							label:    L.ReviewLockAndConfirm(),
							variant:  btnPrimary,
							disabled: !canApplyPicks,
							onClick:  func() { resolveActive(true) },
						})
					})
				})
			})
		})
	})
}

// loadReviewItemsByLibrary fetches pending review items for libraryID off the
// UI thread and updates manageOpsState, discarding stale responses.
func (a *App) loadReviewItemsByLibrary(libraryID identity.LibraryID) {
	if a.node == nil || libraryID == "" {
		return
	}
	st := a.getManageState()
	st.reviewSeq++
	seq := st.reviewSeq
	a.async(func() {
		items, err := a.node.ListReviewItemsByLibrary(a.ctx, libraryID, "pending", 200)
		a.later(func() {
			if st.reviewSeq != seq || st.reviewLibID != libraryID {
				return
			}
			if err != nil {
				st.reviewErr = uiErr(err)
				return
			}
			st.reviewErr = ""
			st.reviewScoped = true
			st.reviewItems = items
		})
	})
}

// loadReviewWorkDetail loads the live WorkDetail (current field values and lock
// flags) for mediaID off the UI thread so the Review comparison table displays
// up-to-date before values and honours locked fields.
func (a *App) loadReviewWorkDetail(mediaID identity.MediaID) {
	if a.node == nil || mediaID == "" {
		return
	}
	st := a.getManageState()
	st.reviewDetailID = mediaID
	st.reviewDetailSeq++
	seq := st.reviewDetailSeq
	a.async(func() {
		det, err := a.node.GetWorkDetail(a.ctx, mediaID)
		if err != nil {
			return
		}
		a.laterQuiet(func() {
			if st.reviewDetailSeq != seq || st.reviewDetailID != mediaID {
				return
			}
			cp := det
			st.reviewDetail = &cp
			a.changed()
		})
	})
}

// activeOrganizeTask returns the first currently running organize TaskRecord,
// preferring libID when non-empty and falling back to any running organize task.
func (a *App) activeOrganizeTask(libID identity.LibraryID) *storage.TaskRecord {
	var fallback *storage.TaskRecord
	for i := range a.tasks {
		if !strings.EqualFold(a.tasks[i].Kind, "organize") || !strings.EqualFold(a.tasks[i].Status, "running") {
			continue
		}
		if libID != "" && a.tasks[i].LibraryID == string(libID) {
			return &a.tasks[i]
		}
		if fallback == nil {
			fallback = &a.tasks[i]
		}
	}
	return fallback
}

// organizePage renders the File Organizer:
// explicit library scopeBar, Index-only vs Organize mode cards, calm index-only
// placeholder, live synthetic multi-part-aware template preview, switches for
// MoveSidecars and SanitizeFilenames, preview table, and undoable batches.
func (a *App) organizePage() {
	p := a.pal()
	st := a.getManageState()
	curOrgLib := a.resolveManagedLibrary(a.selectedOrgLib)
	var curLibID identity.LibraryID
	if curOrgLib != nil {
		curLibID = curOrgLib.LibraryID
	}
	isOrganize := curOrgLib != nil && curOrgLib.Mode == storage.ModeOrganize
	activeOrg := a.activeOrganizeTask(curLibID)
	orgRunning := st.orgBusy || activeOrg != nil
	activePlan := a.organizePlan
	if activePlan != nil && activePlan.LibraryID != "" && curLibID != "" && activePlan.LibraryID != curLibID {
		activePlan = nil
	}

	// Fetch active synced peer badges once per library selection (template input
	// updates happen strictly inside the picker OnChange handler, never in build).
	if curOrgLib != nil && st.orgTplLoadedLib != curOrgLib.LibraryID {
		st.orgTplLoadedLib = curOrgLib.LibraryID
		if len(a.peerOverview.Paired) > 0 {
			a.loadOrganizeSyncedPeers(curOrgLib.LibraryID)
		}
	}

	var latestUndoBatchID string
	for _, b := range a.organizeBatches {
		if b.Status != "undone" {
			latestUndoBatchID = b.BatchID
			break
		}
	}

	readyCount := 0
	if activePlan != nil {
		readyCount = activePlan.ReadyCount
	}
	applyLbl := L.OrganizeApplyBtn()
	if readyCount > 0 {
		applyLbl = L.OrgApplyCount(strconv.Itoa(readyCount))
	}

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icFolderTree).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.OrganizeTitle(),
		sub:   L.OrganizeSubtitle(),
		actions: func() {
			if latestUndoBatchID != "" {
				btn(p, btnOpts{
					key:      "org-undo-latest",
					icon:     icUndo,
					label:    L.OrganizeUndoBtn(),
					variant:  btnDefault,
					small:    true,
					disabled: latestUndoBatchID == "" || orgRunning,
					onClick: func() {
						if a.node == nil || latestUndoBatchID == "" {
							return
						}
						bid := latestUndoBatchID
						a.undoOrganizeBatch(bid)
					},
				})
			}
			btn(p, btnOpts{
				key:      "org-export-nfos",
				label:    L.OrgExportNFOAll(),
				variant:  btnDefault,
				small:    true,
				disabled: curOrgLib == nil || orgRunning,
				onClick:  func() { a.exportAllLibraryNFOs() },
			})
			if !isOrganize {
				return
			}
			btn(p, btnOpts{
				key:      "org-dryrun",
				label:    L.OrganizePreviewBtn(),
				variant:  btnDefault,
				small:    true,
				disabled: curOrgLib == nil || !isOrganize || orgRunning,
				onClick:  func() { a.runOrganizeDryRun() },
			})
			if activePlan == nil || readyCount == 0 {
				return
			}
			ui.DynamicOn(func() bool {
				a.rev.Get()
				return a.organizePreviewCurrent(curOrgLib, true)
			}, func(valid bool) {
				btn(p, btnOpts{
					key:      "org-apply",
					icon:     icCheck,
					label:    applyLbl,
					variant:  btnPrimary,
					small:    true,
					disabled: !valid || orgRunning,
					onClick:  func() { a.applyOrRunOrganize() },
				})
			})
		},
	})

	a.scrollView("org-scroll").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("organize-content", 880).Style(s.Padding(20), s.Gap(18)).Children(func() {
			// Prominent library scope bar (always visible, never silently defaulting).
			scopeBar(p, L.ScopeLibrary(), func() {
				var curID identity.LibraryID
				if curOrgLib != nil {
					curID = curOrgLib.LibraryID
				}
				a.libraryScopePicker(p, "org-lib-sel", false, curID, func() identity.LibraryID {
					if l := a.resolveManagedLibrary(a.selectedOrgLib); l != nil {
						return l.LibraryID
					}
					return ""
				}, func(lid identity.LibraryID) {
					a.selectedOrgLib = lid
					a.selectedLibraryID = lid
					a.organizePlan = nil
					a.organizeNotice = ""
					st.orgTplLoadedLib = lid
					nextLib := a.findLibrary(lid)
					a.syncOrganizeInputs(nextLib)
					if a.node != nil && nextLib != nil && nextLib.Mode == storage.ModeOrganize {
						a.runOrganizeDryRun()
					}
					if len(a.peerOverview.Paired) > 0 {
						a.loadOrganizeSyncedPeers(lid)
					} else {
						st.orgSyncedLibID = lid
						st.orgSyncedPeers = nil
					}
					a.changed()
				})
				ui.Box().Style(s.Grow(1))
				if curOrgLib != nil && st.orgSyncedLibID == curOrgLib.LibraryID && len(st.orgSyncedPeers) > 0 {
					statusPill(p, "accent", L.OrganizeSyncsToPeer(strings.Join(st.orgSyncedPeers, ", ")))
				}
			})

			// Live progress bar while applying, previewing, or undoing an organize batch.
			if orgRunning {
				title := L.OrganizeApplyingTitle()
				detail := L.OrganizeApplyingHint()
				pct := float64(-1)
				countText := ""
				var viewFn func()
				var cancelFn func()
				switch st.orgAction {
				case "preview":
					title = L.OrganizePreviewBtn()
					detail = L.OrganizeSubtitle()
				case "undo":
					title = L.OrganizeUndoBtn()
					detail = L.OrganizeSubtitle()
				default:
					viewFn = func() { a.navigateTo(pageTasks) }
				}
				if activeOrg != nil {
					if activeOrg.Title != "" {
						title = activeOrg.Title
					}
					if activeOrg.Detail != "" {
						detail = storage.RedactLog(activeOrg.Detail)
					}
					if activeOrg.ProgressPct >= 0 {
						pct = float64(activeOrg.ProgressPct)
						countText = fmt.Sprintf("%d%%", activeOrg.ProgressPct)
					}
					viewFn = func() { a.navigateTo(pageTasks) }
					tid := activeOrg.TaskID
					if a.node != nil && tid != "" {
						cancelFn = func() {
							a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
						}
					}
				}
				scanBar(p, "org-scan-bar", title, detail, countText, pct, viewFn, cancelFn)
			}

			if a.organizeNotice != "" {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.tintBorder),
				).Children(func() {
					ui.Text(a.organizeNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
				})
			}

			if curOrgLib == nil {
				emptyBox(p, icFolderTree, L.ScopeNoLibraries(), L.OrganizeSubtitle(), nil)
				return
			}

			lib := *curOrgLib

			// Step 1: 2-option library mode selector.
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				sectionGroupHeader(p, L.OrganizeModeHeading(lib.Name), "", "", nil)
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
					modeOptionCard(p, "org-mode-idx", !isOrganize, orgRunning,
						L.OrganizeModeIndexTitle(), L.OrganizeModeIndexDesc(),
						func() {
							if !isOrganize {
								return
							}
							next := lib
							next.Mode = storage.ModeIndexOnly
							a.saveLibrarySettings(next, func() { a.organizePlan = nil })
						},
					)
					modeOptionCard(p, "org-mode-org", isOrganize, orgRunning,
						L.OrganizeModeOrganizeTitle(), L.OrganizeModeOrganizeDesc(),
						func() {
							if isOrganize {
								return
							}
							next := lib
							next.Mode = storage.ModeOrganize
							a.saveLibrarySettings(next, func() {
								a.organizePlan = nil
								a.runOrganizeDryRun()
							})
						},
					)
				})
			})

			// Index-only calm placeholder (hides template editor).
			if !isOrganize {
				emptyBox(p, icFolder, L.OrganizeIndexPlaceholder(lib.Name), L.OrganizeIndexPlaceholderDesc(), nil)
			} else {
				// Folder & filename template editor + live rendered synthetic example.
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.OrganizeTemplateLabel(), "", "", nil)
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(16), s.Radius(radiusCard),
						s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.organizeTpl).Key("org-tpl").Style(s.Grow(1), s.MinWidth(0))
							btn(p, btnOpts{
								key:      "org-save-pol",
								label:    L.ActionSave(),
								variant:  btnDefault,
								disabled: orgRunning,
								onClick:  func() { a.saveOrganizeTemplate(lib.LibraryID) },
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							tokens := []string{"{Year}", "{Studio}", "{Code}", "{Title}", "{Series}", "{Edition}", "{Resolution}", "{Subtitle}", "{Part}", "{Ext}"}
							for i, tok := range tokens {
								t := tok
								ui.ButtonBase().Key("org-tok-"+strconv.Itoa(i)).Label(t).Style(
									s.Padding(3, 9), s.Radius(6), s.Background(p.tint),
									s.Hover(s.Background(p.surface2)),
								).Children(func() {
									ui.Text(t).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.accentText), s.NoWrap(true))
								}).OnClick(func() {
									a.organizeTpl.Set(a.organizeTpl.Peek() + t)
								})
							}
						})
						// Live rendered examples using strictly synthetic fields, reflecting
						// PartFormat, UnknownYearLabel, and automatic omission of empty optional tags.
						partFmt := organize.NormalizePartFormat(lib.PartFormat)
						ui.DynamicOn(func() string {
							a.rev.Get()
							unk := ""
							if a.organizeUnknownYear != nil {
								unk = a.organizeUnknownYear.Get()
							}
							return a.organizeTpl.Get() + "\x00" + unk + "\x00" + partFmt
						}, func(_ string) {
							tpl := a.organizeTpl.Peek()
							unk := lib.UnknownYearLabel
							if a.organizeUnknownYear != nil {
								unk = a.organizeUnknownYear.Peek()
							}
							base := organize.TemplateFields{
								Year:             "2026",
								UnknownYearLabel: unk,
								Studio:           "Kaze Pictures",
								Series:           "Harbor Walk",
								Code:             "MOMO-104",
								Title:            "Summer Harbor Walk",
								Resolution:       "1080p",
								Ext:              "mkv",
							}
							singleEx, err := organize.RenderTemplate(tpl, base)
							multiFields := base
							multiFields.Part = organize.FormatPart(1, partFmt)
							if strings.Contains(tpl, "{Edition}") {
								multiFields.Edition = "Uncensored"
							}
							if strings.Contains(tpl, "{Subtitle}") {
								multiFields.Subtitle = "C"
							}
							multiEx, mErr := organize.RenderTemplate(tpl, multiFields)
							if err == nil {
								err = mErr
							}
							ui.Column().Key("org-example").Style(
								s.Width(s.Fill), s.Padding(8, 12), s.Radius(radiusCtl),
								s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.hairline),
								s.Gap(4),
							).Children(func() {
								if err != nil {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
										ui.Text(L.OrganizeExampleLabel()).Style(s.FontSize(12), s.TextColor(p.faint), s.NoShrink(true))
										ui.Icon(icArrowRight).Style(s.Width(13), s.Height(13), s.TextColor(p.faint), s.NoShrink(true))
										ui.Text(uiErr(err)).Style(s.FontSize(12), s.TextColor(p.warn), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
									})
									return
								}
								if singleEx == multiEx {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
										ui.Text(L.OrganizeExampleLabel()).Style(s.FontSize(12), s.TextColor(p.faint), s.NoShrink(true))
										ui.Icon(icArrowRight).Style(s.Width(13), s.Height(13), s.TextColor(p.faint), s.NoShrink(true))
										ui.Text(multiEx).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
									})
									return
								}
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Text(L.OrganizeExampleLabel()).Style(s.FontSize(12), s.TextColor(p.faint), s.NoShrink(true))
									ui.Icon(icArrowRight).Style(s.Width(13), s.Height(13), s.TextColor(p.faint), s.NoShrink(true))
									specChip(p, L.OrganizeExampleSingle())
									ui.Text(singleEx).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
								})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									specChip(p, L.OrganizeExampleMulti())
									ui.Text(multiEx).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
								})
							})
						})
					})
				})

				// Library organize options (PartFormat, UnknownYearLabel, MoveSidecars, SanitizeFilenames).
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					curPartFmt := organize.NormalizePartFormat(lib.PartFormat)
					setPartFmt := func(fmtVal string) {
						next := lib
						next.PartFormat = fmtVal
						a.saveLibrarySettings(next, func() {
							a.organizePlan = nil
							a.organizeNotice = L.OrganizeSavedNotice()
						})
					}
					insetList(p, false,
						func() {
							insetRow(p, nil, L.OrganizePartFormat(), L.OrganizePartFormatDesc(), func() {
								segControl(p, "org-part-fmt", []segOpt{
									{key: "org-pf-num", label: "1, 2", active: curPartFmt == organize.PartFormatNum, disabled: orgRunning, onClick: func() { setPartFmt(organize.PartFormatNum) }},
									{key: "org-pf-num2", label: "01, 02", active: curPartFmt == organize.PartFormatNum2, disabled: orgRunning, onClick: func() { setPartFmt(organize.PartFormatNum2) }},
									{key: "org-pf-cd", label: "cd1, cd2", active: curPartFmt == organize.PartFormatCD, disabled: orgRunning, onClick: func() { setPartFmt(organize.PartFormatCD) }},
									{key: "org-pf-part", label: "part1, part2", active: curPartFmt == organize.PartFormatPart, disabled: orgRunning, onClick: func() { setPartFmt(organize.PartFormatPart) }},
								})
							})
						},
						func() {
							insetRow(p, nil, L.OrganizeUnknownYear(), L.OrganizeUnknownYearDesc(), func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.TextInput(a.organizeUnknownYear).
										Placeholder(organize.DefaultUnknownYearLabel).
										Key("org-unk-year").
										Style(s.Width(160))
									btn(p, btnOpts{
										key:      "org-unk-year-save",
										label:    L.ActionSave(),
										variant:  btnDefault,
										small:    true,
										disabled: orgRunning,
										onClick: func() {
											a.saveOrganizeUnknownYear(lib)
										},
									})
								})
							})
						},
						func() {
							insetRow(p, nil, L.OrganizeMissingCodeFolder(), L.OrganizeMissingCodeFolderDesc("{Year}"), func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.TextInput(a.organizeMissingCode).
										Placeholder(L.OrganizeMissingCodePlaceholder()).
										Key("org-missing-code").
										Style(s.Width(220))
									btn(p, btnOpts{
										key:      "org-missing-code-save",
										label:    L.ActionSave(),
										variant:  btnDefault,
										small:    true,
										disabled: orgRunning,
										onClick: func() {
											a.saveOrganizeMissingCodeFolder(lib)
										},
									})
								})
							})
						},
						func() {
							insetRow(p, nil, L.OrganizeMoveSidecars(), L.OrganizeMoveSidecarsDesc(), func() {
								toggleSwitch("org-sw-sidecars", lib.MoveSidecars, orgRunning, func(nextVal bool) {
									next := lib
									next.MoveSidecars = nextVal
									a.saveLibrarySettings(next, nil)
								}).Label(L.OrganizeMoveSidecars())
							})
						},
						func() {
							insetRow(p, nil, L.OrganizeSanitizeNames(), L.OrganizeSanitizeNamesDesc(), func() {
								toggleSwitch("org-sw-sanitize", lib.SanitizeFilenames, orgRunning, func(nextVal bool) {
									next := lib
									next.SanitizeFilenames = nextVal
									a.saveLibrarySettings(next, nil)
								}).Label(L.OrganizeSanitizeNames())
							})
						},
						func() {
							insetRow(p, nil, L.OrganizeConfirmChangesTitle(), L.OrganizeConfirmChangesDesc(), func() {
								toggleSwitch("org-sw-confirm-changes", lib.OrganizeConfirmChanges, orgRunning, func(nextVal bool) {
									next := lib
									next.OrganizeConfirmChanges = nextVal
									a.saveLibrarySettings(next, func() {
										if nextVal && next.Mode == storage.ModeOrganize && a.organizePlan == nil {
											a.runOrganizeDryRun()
										}
									})
								}).Label(L.OrganizeConfirmChangesTitle())
							})
						},
					)
					ui.Text(L.OrganizeConflictProtected()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Padding(0, 4))
				})
			}

			// Preview summary & file move list (never shows raw "SHA-256").
			if pl := activePlan; pl != nil && isOrganize {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(L.OrganizePreviewTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.TextColor(p.text))
						statusPill(p, "ok", L.OrganizeToMoveCount(pl.ReadyCount))
						if pl.ConflictCount > 0 {
							statusPill(p, "warn", L.OrganizeSkippedCount(pl.ConflictCount))
						}
						ui.Text(L.OrganizeAlreadyMatchCount(pl.NoopCount)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						a.statTile(L.OrganizeReadyCount(), strconv.Itoa(pl.ReadyCount), pl.LibraryName)
						a.statTile(L.OrganizeCrossVolCount(), strconv.Itoa(pl.CrossVolCount), L.OrgCrossVolume())
						a.statTile(L.OrganizeConflictCount(), strconv.Itoa(pl.ConflictCount), L.OrganizeNoFilesYet())
					})

					if pl.ConflictCount > 0 {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
							s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder),
							s.Align(s.Center), s.Gap(10),
						).Children(func() {
							iconTile(p, icAlertTriangle, 30, "warn")
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(L.OrganizeSkippedExistsTitle(pl.ConflictCount)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
								ui.Text(L.OrganizeConflictProtected()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
							})
						})
					}

					var rows []func()
					for _, it := range pl.Items {
						if it.Status == "noop" {
							continue
						}
						item := it
						rows = append(rows, func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(10),
							).Children(func() {
								ui.Text(item.SrcRel).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								if item.Status == "skipped_conflict" {
									skipLbl := L.OrganizeSkippedExists()
									if item.Reason == organize.ReasonMissingCode {
										skipLbl = L.OrganizeSkippedMissingCode()
									}
									ui.Icon(icAlertTriangle).Style(s.Width(14), s.Height(14), s.TextColor(p.warn), s.NoShrink(true))
									ui.Text(skipLbl).Style(s.FontSize(12), s.TextColor(p.warn), s.Grow(1), s.MinWidth(0))
								} else {
									ui.Icon(icArrowRight).Style(s.Width(14), s.Height(14), s.TextColor(p.faint), s.NoShrink(true))
									ui.Text(item.DstRel).Style(s.FontSize(12), s.TextColor(p.text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								}
								if len(item.Companions) > 0 {
									scopeTag(p, L.OrgCompanionsCount(strconv.Itoa(len(item.Companions))))
								}
								if item.CrossVolume {
									statusPill(p, "accent", L.OrgCrossVolume())
								}
							})
						})
					}
					if len(rows) > 0 {
						allRows := make([]func(), 0, len(rows)+1)
						allRows = append(allRows, func() {
							ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Background(p.surface2), s.Align(s.Center), s.Gap(10)).Children(func() {
								ui.Text(L.OrganizeColCurrent()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1))
								ui.Box().Style(s.Width(14), s.NoShrink(true))
								ui.Text(L.OrganizeColNew()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1))
							})
						})
						allRows = append(allRows, rows...)
						insetList(p, false, allRows...)
					}
				})
			}

			// Recent batches with one-click Undo.
			if len(a.organizeBatches) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.OrganizeRecentBatches(), "", "", nil)
					rows := make([]func(), 0, len(a.organizeBatches))
					for i, b := range a.organizeBatches {
						batch := b
						idx := i
						rows = append(rows, func() {
							title := L.OrgBatchSummary(batch.LibraryName, strconv.Itoa(batch.MovedCount), strconv.Itoa(batch.ConflictCount))
							insetRow(p, nil, title, batch.Template, func() {
								if batch.Status == "undone" {
									statusPill(p, "muted", L.OrganizeBatchUndone())
									return
								}
								btn(p, btnOpts{
									key:      "org-undo-" + strconv.Itoa(idx) + "-" + batch.BatchID,
									icon:     icUndo,
									label:    L.OrganizeUndoBtn(),
									variant:  btnDefault,
									small:    true,
									disabled: orgRunning,
									onClick:  func() { a.undoOrganizeBatch(batch.BatchID) },
								})
							})
						})
					}
					insetList(p, false, rows...)
				})
			}
		})
	})
}

// loadOrganizeSyncedPeers loads the display names of paired devices actively
// syncing libraryID so Organize can show the peer-sync badge in scopeBar.
func (a *App) loadOrganizeSyncedPeers(libraryID identity.LibraryID) {
	if a.node == nil || libraryID == "" {
		return
	}
	st := a.getManageState()
	st.orgSyncedLibID = libraryID
	st.orgPeerSeq++
	seq := st.orgPeerSeq
	peerNames := make(map[identity.NodeID]string, len(a.peerOverview.Paired))
	for _, pr := range a.peerOverview.Paired {
		peerNames[pr.NodeID] = pr.DisplayName
	}
	a.async(func() {
		states, err := a.node.ListSyncPeerLibraryStates(a.ctx, libraryID)
		if err != nil {
			return
		}
		var names []string
		for _, ps := range states {
			if ps.State == "idle" || ps.State == "syncing" || ps.State == "preparing" {
				if n := peerNames[ps.NodeID]; n != "" {
					names = append(names, n)
				}
			}
		}
		sort.Strings(names)
		a.laterQuiet(func() {
			if st.orgPeerSeq != seq || st.orgSyncedLibID != libraryID {
				return
			}
			if strings.Join(st.orgSyncedPeers, "\x00") != strings.Join(names, "\x00") {
				st.orgSyncedPeers = names
				a.changed()
			}
		})
	})
}

// saveLibrarySettings persists updated library settings via UpdateLibrarySettings
// and patches the local library slice on completion.
func (a *App) saveLibrarySettings(lib storage.Library, onDone func()) {
	if a.node == nil || lib.LibraryID == "" {
		return
	}
	a.async(func() {
		out, err := a.node.UpdateLibrarySettings(a.ctx, lib)
		a.later(func() {
			if err != nil {
				a.organizeNotice = uiErr(err)
				return
			}
			a.organizeNotice = ""
			a.patchLocalLibrary(out)
			if onDone != nil {
				onDone()
			}
		})
	})
}

// syncOrganizeInputs populates the Organize template and unknown-year input
// signals from lib. Must be called from event/navigation/refresh handlers only,
// never during a UI build pass.
func (a *App) syncOrganizeInputs(lib *storage.Library) {
	if a.organizeTpl != nil {
		if lib != nil && lib.PathTemplate != "" {
			a.organizeTpl.Set(lib.PathTemplate)
		} else {
			a.organizeTpl.Set(organize.DefaultTemplate)
		}
	}
	if a.organizeUnknownYear != nil {
		if lib != nil {
			a.organizeUnknownYear.Set(lib.UnknownYearLabel)
		} else {
			a.organizeUnknownYear.Set("")
		}
	}
	if a.organizeMissingCode != nil {
		if lib != nil {
			a.organizeMissingCode.Set(lib.MissingCodeFolder)
		} else {
			a.organizeMissingCode.Set("")
		}
	}
}

// organizeInputsDirtyPeek checks whether the preview includes unsaved organization settings.
func (a *App) organizeInputsDirtyPeek(lib *storage.Library) bool {
	if lib == nil {
		return false
	}
	savedTpl := lib.PathTemplate
	if savedTpl == "" {
		savedTpl = organize.DefaultTemplate
	}
	curTpl := savedTpl
	if a.organizeTpl != nil {
		curTpl = strings.TrimSpace(a.organizeTpl.Peek())
	}
	curUnk := lib.UnknownYearLabel
	if a.organizeUnknownYear != nil {
		curUnk = organize.NormalizeStoredUnknownYearLabel(a.organizeUnknownYear.Peek())
	}
	curMiss := lib.MissingCodeFolder
	if a.organizeMissingCode != nil {
		curMiss = organize.NormalizeMissingCodeFolder(a.organizeMissingCode.Peek())
	}
	return curTpl != strings.TrimSpace(savedTpl) || curUnk != lib.UnknownYearLabel || curMiss != lib.MissingCodeFolder
}

// saveOrganizeMissingCodeFolder sanitizes and saves lib's optional
// MissingCodeFolder (clearing stale Dry Run preview and bumping
// organize_template_rev for peers).
func (a *App) saveOrganizeMissingCodeFolder(lib storage.Library) {
	raw := ""
	if a.organizeMissingCode != nil {
		raw = a.organizeMissingCode.Peek()
	}
	next := lib
	next.MissingCodeFolder = organize.NormalizeMissingCodeFolder(raw)
	a.saveLibrarySettings(next, func() {
		a.organizePlan = nil
		a.organizeNotice = L.OrganizeSavedNotice()
		if a.organizeMissingCode != nil {
			a.organizeMissingCode.Set(next.MissingCodeFolder)
		}
		if cur := a.findLibrary(next.LibraryID); cur != nil && cur.Mode == storage.ModeOrganize && (!cur.OrganizeConfirmed || cur.OrganizeConfirmChanges) {
			a.runOrganizeDryRun()
		}
	})
}

// saveOrganizeUnknownYear sanitizes and saves lib's custom UnknownYearLabel
// (clearing stale Dry Run preview and bumping organize_template_rev for peers).
func (a *App) saveOrganizeUnknownYear(lib storage.Library) {
	raw := ""
	if a.organizeUnknownYear != nil {
		raw = a.organizeUnknownYear.Peek()
	}
	next := lib
	next.UnknownYearLabel = organize.NormalizeStoredUnknownYearLabel(raw)
	a.saveLibrarySettings(next, func() {
		a.organizePlan = nil
		a.organizeNotice = L.OrganizeSavedNotice()
		if a.organizeUnknownYear != nil {
			a.organizeUnknownYear.Set(next.UnknownYearLabel)
		}
		if cur := a.findLibrary(next.LibraryID); cur != nil && cur.Mode == storage.ModeOrganize && (!cur.OrganizeConfirmed || cur.OrganizeConfirmChanges) {
			a.runOrganizeDryRun()
		}
	})
}

// saveOrganizeTemplate validates and saves the library's organize path template
// together with UnknownYearLabel and MissingCodeFolder in a single update so
// auto-organize triggers at most once with all edited values.
func (a *App) saveOrganizeTemplate(libID identity.LibraryID) {
	if a.node == nil || libID == "" {
		return
	}
	rawTpl := a.organizeTpl.Peek()
	hasUnk := a.organizeUnknownYear != nil
	rawUnk := ""
	if hasUnk {
		rawUnk = organize.NormalizeStoredUnknownYearLabel(a.organizeUnknownYear.Peek())
	}
	hasMiss := a.organizeMissingCode != nil
	rawMiss := ""
	if hasMiss {
		rawMiss = organize.NormalizeMissingCodeFolder(a.organizeMissingCode.Peek())
	}
	a.async(func() {
		tpl, err := organize.ValidateTemplate(rawTpl)
		var out storage.Library
		if err == nil {
			var cur storage.Library
			cur, err = a.node.Store().GetLibrary(a.ctx, libID)
			if err == nil {
				cur.PathTemplate = tpl
				if hasUnk {
					cur.UnknownYearLabel = rawUnk
				}
				if hasMiss {
					cur.MissingCodeFolder = rawMiss
				}
				out, err = a.node.UpdateLibrarySettings(a.ctx, cur)
			}
		}
		a.later(func() {
			if err != nil {
				a.organizeNotice = uiErr(err)
				return
			}
			a.organizeNotice = L.OrganizeSavedNotice()
			a.patchLocalLibrary(out)
			if a.organizeTpl != nil {
				a.organizeTpl.Set(out.PathTemplate)
			}
			if a.organizeUnknownYear != nil {
				a.organizeUnknownYear.Set(out.UnknownYearLabel)
			}
			if a.organizeMissingCode != nil {
				a.organizeMissingCode.Set(out.MissingCodeFolder)
			}
			a.organizePlan = nil
			if out.Mode == storage.ModeOrganize && (!out.OrganizeConfirmed || out.OrganizeConfirmChanges) {
				a.runOrganizeDryRun()
			}
		})
	})
}

// undoOrganizeBatch reverts a committed organize batch asynchronously.
func (a *App) undoOrganizeBatch(batchID string) {
	if a.node == nil || batchID == "" {
		return
	}
	st := a.getManageState()
	if st.orgBusy {
		return
	}
	st.orgBusy = true
	st.orgAction = "undo"
	a.changed()
	a.async(func() {
		err := a.node.UndoOrganizeBatch(a.ctx, batchID)
		a.later(func() {
			st.orgBusy = false
			st.orgAction = ""
			if err != nil {
				a.organizeNotice = uiErr(err)
			}
			a.Refresh()
		})
	})
}

// runOrganizeDryRun computes a non-destructive organize preview plan for the
// selected library (including unsaved unknown-year and missing-code folder
// inputs) and stores it in a.organizePlan.
func (a *App) runOrganizeDryRun() {
	if a.node == nil {
		return
	}
	lib := a.resolveManagedLibrary(a.selectedOrgLib)
	if lib == nil {
		return
	}
	lid := lib.LibraryID
	tpl := lib.PathTemplate
	if a.organizeTpl != nil {
		tpl = a.organizeTpl.Peek()
	}
	unk := lib.UnknownYearLabel
	if a.organizeUnknownYear != nil {
		unk = a.organizeUnknownYear.Peek()
	}
	miss := lib.MissingCodeFolder
	if a.organizeMissingCode != nil {
		miss = a.organizeMissingCode.Peek()
	}
	st := a.getManageState()
	if st.orgBusy {
		return
	}
	st.orgBusy = true
	st.orgAction = "preview"
	a.changed()
	a.async(func() {
		pl, err := a.node.PlanLibraryOrganizePreview(a.ctx, lid, tpl, unk, miss)
		a.later(func() {
			st.orgBusy = false
			st.orgAction = ""
			if current := a.resolveManagedLibrary(a.selectedOrgLib); current == nil || current.LibraryID != lid {
				return
			}
			a.organizePlan = nil
			st.orgPreviewSig = ""
			if err != nil {
				a.organizeNotice = uiErr(err)
				return
			}
			a.organizeNotice = ""
			st.orgPreviewSig = organizeInputsSig(tpl, unk, miss)
			p := pl
			a.organizePlan = &p
		})
	})
}

// organizePreviewCurrent compares the form with the values that generated the displayed preview.
func (a *App) organizePreviewCurrent(lib *storage.Library, track bool) bool {
	if lib == nil || lib.Mode != storage.ModeOrganize || a.organizePlan == nil || a.organizePlan.LibraryID != lib.LibraryID || a.organizePlan.ReadyCount < 1 {
		return false
	}
	value := func(sig *ui.Signal[string], fallback string) string {
		if sig == nil {
			return fallback
		}
		if track {
			return sig.Get()
		}
		return sig.Peek()
	}
	sig := organizeInputsSig(value(a.organizeTpl, lib.PathTemplate), value(a.organizeUnknownYear, lib.UnknownYearLabel), value(a.organizeMissingCode, lib.MissingCodeFolder))
	preview := a.getManageState().orgPreviewSig
	if preview == "" {
		return !a.organizeInputsDirtyPeek(lib)
	}
	return sig == preview
}

// applyOrRunOrganize executes only a reviewed preview for the current library and inputs.
// Pending template edits are saved before applying the matching plan.
func (a *App) applyOrRunOrganize() {
	if a.node == nil {
		return
	}
	lib := a.resolveManagedLibrary(a.selectedOrgLib)
	if !a.organizePreviewCurrent(lib, false) {
		return
	}
	dirty := a.organizeInputsDirtyPeek(lib)
	plan := *a.organizePlan
	st := a.getManageState()
	if st.orgBusy {
		return
	}
	lid := lib.LibraryID
	rawTpl := lib.PathTemplate
	if a.organizeTpl != nil {
		rawTpl = a.organizeTpl.Peek()
	}
	rawUnk := lib.UnknownYearLabel
	if a.organizeUnknownYear != nil {
		rawUnk = organize.NormalizeStoredUnknownYearLabel(a.organizeUnknownYear.Peek())
	}
	rawMiss := lib.MissingCodeFolder
	if a.organizeMissingCode != nil {
		rawMiss = organize.NormalizeMissingCodeFolder(a.organizeMissingCode.Peek())
	}
	st.orgBusy = true
	st.orgAction = "apply"
	a.organizeNotice = ""
	a.changed()
	a.async(func() {
		cur, err := a.node.Store().GetLibrary(a.ctx, lid)
		savedLib := false
		modeChanged := err == nil && cur.Mode != storage.ModeOrganize
		if !modeChanged && err == nil && dirty {
			var tpl string
			tpl, err = organize.ValidateTemplate(rawTpl)
			if err == nil {
				cur.PathTemplate = tpl
				cur.UnknownYearLabel = rawUnk
				cur.MissingCodeFolder = rawMiss
				cur, err = a.node.UpdateLibrarySettings(a.ctx, cur)
				savedLib = err == nil
			}
		}
		var batch storage.OrganizeBatch
		if !modeChanged && err == nil {
			batch, err = a.node.ApplyLibraryOrganizePlan(a.ctx, plan)
		}
		a.later(func() {
			st.orgBusy = false
			st.orgAction = ""
			if modeChanged {
				a.organizePlan = nil
				st.orgPreviewSig = ""
				a.organizeNotice = L.OrganizeModeChanged()
				a.Refresh()
				return
			}
			if savedLib {
				a.patchLocalLibrary(cur)
				if current := a.resolveManagedLibrary(a.selectedOrgLib); current != nil && current.LibraryID == lid {
					a.syncOrganizeInputs(&cur)
				}
			}
			if err != nil {
				a.organizeNotice = uiErr(err)
				a.Refresh()
				return
			}
			a.organizeNotice = L.OrganizeDoneNotice(strconv.Itoa(batch.MovedCount), strconv.Itoa(batch.ConflictCount))
			a.organizePlan = nil
			st.orgPreviewSig = ""
			a.Refresh()
		})
	})
}

// organizeInputsSig binds a preview to the normalized organization controls.
func organizeInputsSig(tpl, unk, miss string) string {
	return strings.TrimSpace(tpl) + "\x00" + organize.NormalizeStoredUnknownYearLabel(unk) + "\x00" + organize.NormalizeMissingCodeFolder(miss)
}

// exportAllLibraryNFOs exports companion .nfo sidecar files for the selected
// library without overwriting existing files.
func (a *App) exportAllLibraryNFOs() {
	if a.node == nil {
		return
	}
	lib := a.resolveManagedLibrary(a.selectedOrgLib)
	if lib == nil {
		return
	}
	lid := lib.LibraryID
	a.async(func() {
		exp, skip, _, err := a.node.ExportLibraryNFOs(a.ctx, lid, false)
		a.later(func() {
			if err != nil {
				a.organizeNotice = uiErr(err)
			} else {
				a.organizeNotice = L.OrgExportNFONotice(strconv.Itoa(exp), strconv.Itoa(skip))
			}
		})
	})
}

// isBuiltinProviderID reports whether providerID is one of the 9 built-in
// metadata source categories that have dedicated localized labels.
func isBuiltinProviderID(providerID string) bool {
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "local", "official", "general", "category", "fc2", "amane_opt", "western", "people", "custom":
		return true
	default:
		return false
	}
}

// localizedSourceDesc returns the localized description for a provider record
// without ever printing raw backend SourcesDesc strings.
func localizedSourceDesc(pr storage.FetchProviderRecord) string {
	switch strings.ToLower(strings.TrimSpace(pr.ProviderID)) {
	case "local":
		return L.SourceDescLocal()
	case "official":
		return L.SourceDescOfficial()
	case "general":
		return L.SourceDescGeneral()
	case "category":
		return L.SourceDescCategory()
	case "fc2":
		return L.SourceDescFC2()
	case "amane_opt":
		return L.SourceDescAdditional()
	case "western":
		return L.SourceDescWestern()
	case "people":
		return L.SourceDescPeople()
	default:
		return L.SourceDescCustom()
	}
}

// localizedSourceCaps joins localized capability labels for a provider,
// omitting unknown internal tokens.
func localizedSourceCaps(caps []string) string {
	out := make([]string, 0, len(caps))
	seen := make(map[string]bool, len(caps))
	add := func(lbl string) {
		if lbl != "" && !seen[lbl] {
			seen[lbl] = true
			out = append(out, lbl)
		}
	}
	for _, raw := range caps {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "work", "info":
			add(L.SourceCapInfo())
		case "cover":
			add(L.SourceCapCover())
		case "studio":
			add(L.SourceCapStudio())
		case "series":
			add(L.SourceCapSeries())
		case "cast":
			add(L.SourceCapCast())
		case "tags":
			add(L.SourceCapTags())
		case "creator":
			add(L.SourceCapCreator())
		case "performer":
			add(L.SourceCapPerformer())
		case "aliases":
			add(L.SourceCapAliases())
		case "avatar", "photo":
			add(L.SourceCapPhoto())
		}
	}
	return strings.Join(out, " · ")
}

// sourceStatusMeta maps a provider's enabled flag, HealthStatus token, and
// optional per-site probe snapshot to its semantic statusPill tone and
// localized label (never exposing raw LastError strings).
func sourceStatusMeta(pr storage.FetchProviderRecord, sites []fetch.SiteSpec, statuses map[string]fetch.SiteStatus) (tone, label string) {
	hs := strings.ToLower(strings.TrimSpace(pr.HealthStatus))
	if !pr.Enabled || hs == "disabled" || hs == "off" {
		return "muted", L.SourceStatusOff()
	}
	switch hs {
	case "ready":
		if len(sites) > 0 && len(statuses) > 0 {
			unreach := 0
			for _, sp := range sites {
				if st, ok := statuses[sp.ID]; ok {
					switch st.Status {
					case "blocked", "error", "rate_limited":
						unreach++
					}
				}
			}
			if unreach > 0 && unreach < len(sites) {
				return "warn", L.SourcesUnreachableCount(unreach)
			}
		}
		return "ok", L.SourceStatusReady()
	case "blocked":
		return "warn", L.SourceStatusBlocked()
	case "paused":
		return "warn", L.SourceStatusPaused()
	case "rate_limited":
		return "warn", L.SourceStatusRateLimited()
	case "waiting_auth":
		return "warn", L.SourceStatusWaitingAuth()
	case "error":
		return "danger", L.SourceStatusError()
	default:
		return "muted", L.SourceStatusUnverified()
	}
}

// sourceStatusHint returns a calm localized explanation shown beneath a
// provider's description when it is enabled and needs user attention.
func sourceStatusHint(pr storage.FetchProviderRecord) (tone, hint string) {
	if !pr.Enabled {
		return "", ""
	}
	switch strings.ToLower(strings.TrimSpace(pr.HealthStatus)) {
	case "blocked":
		return "warn", L.SourceHintBlocked()
	case "waiting_auth":
		return "warn", L.SourceHintWaitingAuth()
	case "rate_limited":
		return "warn", L.SourceHintRateLimited()
	case "error":
		return "danger", L.SourceHintError()
	default:
		return "", ""
	}
}

// localizedSiteLabel returns the user-facing display label for an individual
// site inside a multi-site provider group (never exposing "amane").
func localizedSiteLabel(sp fetch.SiteSpec) string {
	if sp.ID == "amane_official" {
		return L.SourceSiteOfficialStudios()
	}
	return sp.Label
}

// siteStatusMeta maps one individual site's observed status to a statusPill
// tone and localized label.
func siteStatusMeta(st fetch.SiteStatus, hasStatus bool, authMode string, hasKey bool) (tone, label string) {
	if !hasStatus || st.Status == "" {
		if authMode == fetch.SiteAuthAPIKey && !hasKey {
			return "muted", L.SourceStatusNotConfigured()
		}
		return "muted", L.SourceStatusUnverified()
	}
	if st.NeedsVerify {
		return "warn", L.SourceStatusNeedsVerify()
	}
	switch st.Status {
	case "ready":
		if st.LatencyMs > 0 {
			return "ok", fmt.Sprintf("%s · %d ms", L.SourceStatusReady(), st.LatencyMs)
		}
		return "ok", L.SourceStatusReady()
	case "blocked":
		return "warn", L.SourceStatusBlocked()
	case "waiting_auth":
		return "warn", L.SourceStatusWaitingAuth()
	case "rate_limited":
		return "warn", L.SourceStatusRateLimited()
	case "not_configured":
		return "muted", L.SourceStatusNotConfigured()
	case "error":
		return "danger", L.SourceStatusError()
	default:
		return "muted", L.SourceStatusUnverified()
	}
}

// activeFetchTask returns the first currently running fetch TaskRecord, if any.
func (a *App) activeFetchTask() *storage.TaskRecord {
	for i := range a.tasks {
		if strings.EqualFold(a.tasks[i].Kind, "fetch") && strings.EqualFold(a.tasks[i].Status, "running") {
			return &a.tasks[i]
		}
	}
	return nil
}

// sourceGroupFor assigns a provider record to one of the four UI groups:
// "local", "online", "people", or "custom".
func sourceGroupFor(pr storage.FetchProviderRecord) string {
	id := strings.ToLower(strings.TrimSpace(pr.ProviderID))
	cat := strings.ToLower(strings.TrimSpace(pr.Category))
	switch {
	case id == "local" || cat == "local":
		return "local"
	case id == "people" || cat == "people":
		return "people"
	case id == "custom" || cat == "custom":
		return "custom"
	default:
		return "online"
	}
}

// sourcesPage mounts metadata and permission settings in the desktop shell.
func (a *App) sourcesPage() { a.sourceContent(a.pal(), false, false) }

// mobileSourcesPage shares the same access decisions and pending requests on phones and tablets.
func (a *App) mobileSourcesPage(mc mobileColors, split bool) {
	p := *a.pal()
	p.text, p.muted, p.accent, p.onAccent, p.accentText = mc.OnSurface, mc.OnSurfaceVariant, mc.Primary, mc.OnPrimary, mc.Primary
	p.pane, p.surface, p.surface2, p.tint, p.border = mc.Surface, mc.SurfaceContainer, mc.SurfaceContainerHigh, mc.PrimaryContainer, mc.OutlineVariant
	a.sourceContent(&p, true, split)
}

// sourceContent keeps the current library scope intact while switching source purposes.
func (a *App) sourceContent(p *palette, mobile, split bool) {
	st := a.getManageState()
	curLib := a.resolveManagedLibrary(a.selectedFetchLib)
	isCustomScope := curLib != nil && curLib.FetchSourceScope == fetch.FetchSourceScopeCustom

	if curLib != nil && isCustomScope && st.srcOverrideLib != curLib.LibraryID {
		a.loadLibraryFetchProviders(curLib.LibraryID)
	}

	var fetchLibID identity.LibraryID
	fetchMode := fetch.ModeFillMissing
	if curLib != nil {
		fetchLibID = curLib.LibraryID
		if curLib.FetchMode == fetch.ModeFullRefresh {
			fetchMode = fetch.ModeFullRefresh
		}
	}

	activeFetch := a.activeFetchTask()
	fetchBusy := st.srcFetchBusy || activeFetch != nil

	sitesByGroup := fetch.SiteSpecsByGroup()
	siteStatuses := st.srcSiteStatuses
	if a.node != nil {
		if live := a.node.ListFetchSiteStatuses(); len(live) > 0 {
			siteStatuses = live
			st.srcSiteStatuses = live
		}
	}

	actions := func() {
		btn(p, btnOpts{
			key:      "src-check-conn",
			icon:     icActivity,
			label:    L.SourcesCheckConn(),
			variant:  btnDefault,
			small:    true,
			disabled: st.srcChecking || fetchBusy || a.node == nil,
			onClick: func() {
				a.runCheckSources(fetchLibID, curLib != nil && isCustomScope)
			},
		})
		btn(p, btnOpts{
			key:      "src-fetch-missing",
			icon:     icRefresh,
			label:    L.SourcesFetchMissing(),
			variant:  btnPrimary,
			small:    true,
			disabled: len(a.libraries) == 0 || a.node == nil || fetchBusy || st.srcChecking,
			onClick: func() {
				a.runSourcesFetch(fetchLibID, fetchMode)
			}})
	}
	if !mobile {
		head := paneHead{lead: func() { ui.Icon(icGlobe).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) }, title: L.SourcesTitle()}
		if st.srcTab == "" {
			head.actions = actions
		}
		a.paneHeader(head)
	}
	// Build effective provider list with optional per-library overrides overlaid.
	effective := make([]storage.FetchProviderRecord, len(a.fetchProviders))
	copy(effective, a.fetchProviders)
	if isCustomScope && curLib != nil && st.srcOverrideLib == curLib.LibraryID && len(st.srcOverrides) > 0 {
		ovMap := make(map[string]storage.LibraryFetchProvider, len(st.srcOverrides))
		for _, ov := range st.srcOverrides {
			ovMap[ov.ProviderID] = ov
		}
		for i := range effective {
			if ov, ok := ovMap[effective[i].ProviderID]; ok {
				effective[i].Enabled = ov.Enabled
				effective[i].Priority = ov.Priority
			}
		}
		sort.SliceStable(effective, func(i, j int) bool {
			return effective[i].Priority < effective[j].Priority
		})
	}

	saveCustomOverrides := func(list []storage.FetchProviderRecord) {
		if a.node == nil || curLib == nil {
			return
		}
		lid := curLib.LibraryID
		rows := make([]storage.LibraryFetchProvider, 0, len(list))
		seq := st.srcOverrideSeq
		for _, pr := range list {
			rows = append(rows, storage.LibraryFetchProvider{
				LibraryID:  lid,
				ProviderID: pr.ProviderID,
				Enabled:    pr.Enabled,
				Priority:   pr.Priority,
			})
		}
		a.async(func() {
			err := a.node.ReplaceLibraryFetchProviders(a.ctx, lid, rows)
			a.later(func() {
				if seq != st.srcOverrideSeq || st.srcOverrideLib != lid {
					return
				}
				if err != nil {
					a.fetchCredNotice = ""
					st.srcNotice = uiErr(err)
					st.srcNoticeTone = "warn"
					return
				}
				st.srcOverrideLib = lid
				st.srcOverrides = rows
			})
		})
	}

	matchesFilter := func(pr storage.FetchProviderRecord) bool {
		grp := sourceGroupFor(pr)
		switch st.srcFilter {
		case "works":
			return grp == "local" || grp == "online" || grp == "custom"
		case "people":
			return grp == "people"
		case "setup":
			sites := sitesByGroup[pr.ProviderID]
			if len(sites) > 0 {
				for _, sp := range sites {
					if sp.AuthMode == fetch.SiteAuthAPIKey && (a.node == nil || !a.node.HasFetchCredential(sp.ID)) {
						return true
					}
				}
			} else if pr.AccessMode == "api_key" && (a.node == nil || !a.node.HasFetchCredential(pr.ProviderID)) {
				return true
			}
			return pr.HealthStatus == "waiting_auth" || pr.HealthStatus == "blocked" || pr.HealthStatus == "error" || pr.HealthStatus == "rate_limited"
		default:
			return true
		}
	}

	var localProvs, onlineProvs, peopleProvs, customProvs []storage.FetchProviderRecord
	for _, pr := range effective {
		if !matchesFilter(pr) {
			continue
		}
		switch sourceGroupFor(pr) {
		case "local":
			localProvs = append(localProvs, pr)
		case "people":
			peopleProvs = append(peopleProvs, pr)
		case "custom":
			customProvs = append(customProvs, pr)
		default:
			onlineProvs = append(onlineProvs, pr)
		}
	}

	bottom := float32(onlinePad)
	if mobile {
		bottom = ui.Untrack(func() float32 { return mobileNavBottomPad(split, false) })
	}
	a.scrollViewScoped("src-scroll", st.srcTab).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("sources-content", 880).Style(s.Padding(onlinePad, onlinePad, bottom, onlinePad), s.Gap(onlinePad)).Children(func() {
			a.sourcePurpose(p, st, mobile)
			if st.srcTab != "" {
				return
			}
			if a.node != nil {
				a.verifyPanel(p, st, "src", a.node.ListFetchChallenges())
			}
			if mobile {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(onlineSmallGap)).Children(actions)
			}
			if curLib != nil {
				ui.Text(L.ScopeLibrary()+" · "+curLib.Name).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			}
			btn(p, btnOpts{key: "src-settings", label: L.VerifyFlowSettings(), icon: icChevronDown, variant: btnDefault, onClick: a.act(func() { st.srcSettings = !st.srcSettings })})
			if st.srcSettings {
				setting := func(title, desc string, controls func()) {
					if !mobile {
						insetRow(p, nil, title, desc, controls)
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Padding(onlineGap), s.Gap(onlineSmallGap)).Children(func() {
						ui.Text(title).Style(s.TextColor(p.text), s.FontWeight(600))
						ui.Text(desc).Style(s.Width(s.Fill), s.FontSize(fontSmall), s.TextColor(p.muted))
						controls()
					})
				}
				// Library scope bar + Auto-fetch toggle.
				scopeBar(p, L.ScopeLibrary(), func() {
					var curID identity.LibraryID
					if curLib != nil {
						curID = curLib.LibraryID
					}
					a.libraryScopePicker(p, "src-lib-sel", false, curID, func() identity.LibraryID {
						if l := a.resolveManagedLibrary(a.selectedFetchLib); l != nil {
							return l.LibraryID
						}
						return ""
					}, func(lid identity.LibraryID) {
						a.selectedFetchLib = lid
						a.selectedLibraryID = lid
						if l := a.findLibrary(lid); l != nil && l.FetchSourceScope == fetch.FetchSourceScopeCustom {
							a.loadLibraryFetchProviders(lid)
						} else {
							st.srcOverrideLib = ""
							st.srcOverrides = nil
						}
						a.changed()
					})
					ui.Box().Style(s.Grow(1))
					autoOn := curLib != nil && curLib.AutoFetch
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(L.SourcesAutoFetchNew()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
						toggleSwitch("src-autofetch-tog", autoOn, curLib == nil, func(nextVal bool) {
							if curLib == nil {
								return
							}
							next := *curLib
							next.AutoFetch = nextVal
							a.saveSourcesLibrarySettings(next, nil)
						}).Label(L.SourcesAutoFetchNew())
					})
				})

				// Per-library source scope & fetch mode inset group.
				if curLib != nil {
					lib := *curLib
					insetList(p, false,
						func() {
							setting(L.SourcesListLabel(), L.SourcesListDesc(lib.Name), func() {
								sourceChoices(p, "src-scope-seg", mobile, []segOpt{
									{
										key: "src-scope-def", label: L.SourcesScopeDefault(), active: !isCustomScope,
										onClick: func() {
											if !isCustomScope {
												return
											}
											next := lib
											next.FetchSourceScope = fetch.FetchSourceScopeDefault
											a.saveSourcesLibrarySettings(next, func() {
												st.srcOverrideLib = ""
												st.srcOverrides = nil
											})
										},
									},
									{
										key: "src-scope-cust", label: L.SourcesScopeCustom(), active: isCustomScope,
										onClick: func() {
											if isCustomScope {
												return
											}
											next := lib
											next.FetchSourceScope = fetch.FetchSourceScopeCustom
											a.saveSourcesLibrarySettings(next, func() {
												a.loadLibraryFetchProviders(lib.LibraryID)
											})
										},
									},
								})
							})
						},
						func() {
							setting(L.SourcesWhenFetching(), L.SourcesWhenFetchingDesc(), func() {
								sourceChoices(p, "src-mode-seg", mobile, []segOpt{
									{
										key: "src-mode-miss", label: L.SourcesModeMissing(), active: lib.FetchMode != fetch.ModeFullRefresh,
										onClick: func() {
											if lib.FetchMode == fetch.ModeFillMissing {
												return
											}
											next := lib
											next.FetchMode = fetch.ModeFillMissing
											a.saveSourcesLibrarySettings(next, nil)
										},
									},
									{
										key: "src-mode-all", label: L.SourcesModeAll(), active: lib.FetchMode == fetch.ModeFullRefresh,
										onClick: func() {
											if lib.FetchMode == fetch.ModeFullRefresh {
												return
											}
											next := lib
											next.FetchMode = fetch.ModeFullRefresh
											a.saveSourcesLibrarySettings(next, nil)
										},
									},
								})
							})
						},
					)
				}

				// Device-local Fetch settings (background auto-fetch + speed level).
				if a.node != nil {
					cfg := a.node.Config()
					bgOn := cfg.EffectiveFetchBackgroundEnabled()
					curSpeed := cfg.EffectiveFetchSpeed()
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						sectionGroupHeader(p, L.SourcesDeviceTitle(), L.ScopeThisDevice(), "", nil)
						insetList(p, false,
							func() {
								insetRow(p, nil, L.SourcesBgFetchTitle(), L.SourcesBgFetchDesc(), func() {
									toggleSwitch("src-bg-fetch-tog", bgOn, false, func(nextVal bool) {
										v := nextVal
										a.updateDeviceFetchSettings(core.DeviceFetchSettings{BackgroundEnabled: &v})
									}).Label(L.SourcesBgFetchTitle())
								})
							},
							func() {
								setting(L.SourcesSpeedTitle(), L.SourcesSpeedDesc(), func() {
									setSpeed := func(sp string) func() {
										return func() {
											if curSpeed == sp {
												return
											}
											v := sp
											a.updateDeviceFetchSettings(core.DeviceFetchSettings{Speed: &v})
										}
									}
									sourceChoices(p, "src-speed-seg", mobile, []segOpt{
										{key: "src-spd-gentle", label: L.SourcesSpeedGentle(), active: curSpeed == config.FetchSpeedGentle, onClick: setSpeed(config.FetchSpeedGentle)},
										{key: "src-spd-balanced", label: L.SourcesSpeedBalanced(), active: curSpeed == config.FetchSpeedBalanced, onClick: setSpeed(config.FetchSpeedBalanced)},
										{key: "src-spd-fast", label: L.SourcesSpeedFast(), active: curSpeed == config.FetchSpeedFast, onClick: setSpeed(config.FetchSpeedFast)},
									})
								})
							},
						)
					})
				}

				// Filter bar.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					sourceChoices(p, "src-filter-seg", mobile, []segOpt{
						{key: "src-f-all", label: L.SourcesFilterAll(), active: st.srcFilter == "", onClick: a.act(func() { st.srcFilter = "" })},
						{key: "src-f-works", label: L.SourcesFilterWorks(), active: st.srcFilter == "works", onClick: a.act(func() { st.srcFilter = "works" })},
						{key: "src-f-people", label: L.SourcesFilterPeople(), active: st.srcFilter == "people", onClick: a.act(func() { st.srcFilter = "people" })},
						{key: "src-f-setup", label: L.SourcesFilterNeedsSetup(), active: st.srcFilter == "setup", onClick: a.act(func() { st.srcFilter = "setup" })},
					})
					ui.Box().Style(s.Grow(1))
					ui.Text(L.SourcesOrderHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})

			}
			// Live fetch progress bar or connection-check spinner.
			if fetchBusy {
				detail := L.SourcesSubtitle()
				pct := float64(-1)
				countText := ""
				var cancelFn func()
				if activeFetch != nil {
					if activeFetch.Detail != "" {
						detail = storage.RedactLog(activeFetch.Detail)
					}
					pct = float64(activeFetch.ProgressPct)
					countText = fmt.Sprintf("%d%%", activeFetch.ProgressPct)
					tid := activeFetch.TaskID
					if a.node != nil && tid != "" {
						cancelFn = func() {
							a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
						}
					}
				}
				var viewTasks func()
				if !mobile {
					viewTasks = func() { a.followPage(pageTasks) }
				}
				scanBar(p, "src-scan-bar", L.SourcesFetchBarTitle(), detail, countText, pct, viewTasks, cancelFn)
			} else if st.srcChecking {
				ui.Row().Key("src-checking-bar").Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCtl),
					s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
					s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
					ui.Text(L.SourcesChecking()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			}

			noticeText := st.srcNotice
			noticeTone := st.srcNoticeTone
			if noticeText == "" && a.fetchCredNotice != "" {
				noticeText = a.fetchCredNotice
				noticeTone = "ok"
			}
			if noticeText != "" {
				bg, fg, brd, ic := p.successBg, p.success, s.Transparent, icCircleCheck
				if noticeTone == "warn" || noticeTone == "danger" {
					bg, fg, brd, ic = p.warnBg, p.warn, p.warnBorder, icAlertTriangle
				}
				ui.Row().Key("src-notice").Style(
					s.Width(s.Fill), s.Padding(9, 12), s.Radius(radiusCtl),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(brd),
					s.Align(s.Center), s.Gap(8),
				).Children(func() {
					ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
					ui.Text(noticeText).Style(s.FontSize(fontSmall), s.TextColor(fg), s.Grow(1))
					if !mobile && (noticeTone == "warn" || noticeTone == "danger") {
						btn(p, btnOpts{
							key:     "src-notice-tasks",
							label:   L.NavTasks(),
							variant: btnGhost,
							small:   true,
							onClick: func() { a.navigateTo(pageTasks) },
						})
					}
					a.iconBtn("src-notice-close", icClose, L.ActionCancel(), false, a.act(func() {
						st.srcNotice = ""
						st.srcNoticeTone = ""
						a.fetchCredNotice = ""
					}))
				})
			}

			if isCustomScope && st.srcLibPrioInputs == nil {
				if st.srcOverrideFailed {
					btn(p, btnOpts{key: "src-retry-library", label: L.ActionRetry(), onClick: func() { a.loadLibraryFetchProviders(fetchLibID); a.changed() }})
				} else {
					ui.Spinner()
				}
				return
			}

			// Helper to render one provider row inside an insetList.
			renderProviderRow := func(pr storage.FetchProviderRecord, groupList []storage.FetchProviderRecord, pos int, reorderable bool, leadIcon *ui.SVG, leadTone string, isLocal bool) func() {
				return func() {
					name := localizedProviderName(pr.ProviderID, pr.Name)
					desc := localizedSourceDesc(pr)
					caps := localizedSourceCaps(pr.Capabilities)
					sites := sitesByGroup[pr.ProviderID]
					stTone, stLbl := sourceStatusMeta(pr, sites, siteStatuses)
					hintTone, hintText := sourceStatusHint(pr)
					expanded := st.srcExpanded[pr.ProviderID]

					hasGroupKey := a.node != nil && a.node.HasFetchCredential(pr.ProviderID)
					hasAnySiteKey := hasGroupKey
					hasRequiredSiteKey := false
					for _, sp := range sites {
						if sp.ID != "fc2ppvdb" && a.node != nil && a.node.HasFetchCredential(sp.ID) {
							hasAnySiteKey = true
						}
						if sp.AuthMode == fetch.SiteAuthAPIKey {
							hasRequiredSiteKey = true
						}
					}

					ui.Column().Key("src-row-" + pr.ProviderID).Style(s.Width(s.Fill)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(12, 16), s.Gap(12), s.Align(s.Center)).Children(func() {

							if reorderable && st.srcSettings {
								ui.Icon(icGrip).Style(s.Width(14), s.Height(14), s.TextColor(p.faint), s.NoShrink(true))
							} else if leadIcon != nil {
								iconTile(p, leadIcon, 30, leadTone)
							}
							ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {

								ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
									ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
									if isLocal {
										statusPill(p, "ok", L.SourcesAlwaysFirst())
									} else if caps != "" {
										ui.Box().Style(s.Padding(2, 7), s.Radius(999), s.Background(p.tileBg)).Children(func() {
											ui.Text(caps).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(p.muted), s.NoWrap(true))
										})
									}
									if hasAnySiteKey {
										statusPill(p, "ok", L.FetchKeyBadge())
									}
								})
								if expanded || isLocal || len(sites) == 0 {
									ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
								}
								if hintText != "" {
									hCol := p.warn
									if hintTone == "danger" {
										hCol = p.danger
									}
									ui.Text(hintText).Style(s.FontSize(11.5), s.TextColor(hCol))
								}
							})

							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.MaxWidth(s.Fill)).Children(func() {
								statusPill(p, stTone, stLbl)
								if reorderable && st.srcSettings {
									elUp := btn(p, btnOpts{
										key:      "src-up-" + pr.ProviderID,
										icon:     icArrowUp,
										variant:  btnGhost,
										small:    true,
										disabled: pos == 0,
										onClick: func() {
											if pos <= 0 {
												return
											}
											prev := groupList[pos-1]
											if isCustomScope {
												next := make([]storage.FetchProviderRecord, len(effective))
												copy(next, effective)
												for i := range next {
													if next[i].ProviderID == pr.ProviderID {
														next[i].Priority = prev.Priority
													} else if next[i].ProviderID == prev.ProviderID {
														next[i].Priority = pr.Priority
													}
												}
												saveCustomOverrides(next)
											} else if a.node != nil {
												a.async(func() {
													_ = a.node.UpdateFetchProvider(a.ctx, pr.ProviderID, pr.Enabled, prev.Priority)
													_ = a.node.UpdateFetchProvider(a.ctx, prev.ProviderID, prev.Enabled, pr.Priority)
												})
											}
										},
									})
									elUp.Label(L.FetchMoveUp()).Tooltip(L.FetchMoveUp())
									elDn := btn(p, btnOpts{
										key:      "src-dn-" + pr.ProviderID,
										icon:     icArrowDown,
										variant:  btnGhost,
										small:    true,
										disabled: pos+1 >= len(groupList),
										onClick: func() {
											if pos+1 >= len(groupList) {
												return
											}
											nxt := groupList[pos+1]
											if isCustomScope {
												next := make([]storage.FetchProviderRecord, len(effective))
												copy(next, effective)
												for i := range next {
													if next[i].ProviderID == pr.ProviderID {
														next[i].Priority = nxt.Priority
													} else if next[i].ProviderID == nxt.ProviderID {
														next[i].Priority = pr.Priority
													}
												}
												saveCustomOverrides(next)
											} else if a.node != nil {
												a.async(func() {
													_ = a.node.UpdateFetchProvider(a.ctx, pr.ProviderID, pr.Enabled, nxt.Priority)
													_ = a.node.UpdateFetchProvider(a.ctx, nxt.ProviderID, nxt.Enabled, pr.Priority)
												})
											}
										},
									})
									elDn.Label(L.FetchMoveDown()).Tooltip(L.FetchMoveDown())
								}
								// Multi-site groups never use a single shared API key; clicking
								// expands the drawer so each site gets its own independent key.
								if len(sites) > 0 && hasRequiredSiteKey && !expanded {
									pid := pr.ProviderID
									btn(p, btnOpts{
										key:     "src-key-grp-" + pid,
										icon:    icKey,
										label:   L.SourcesSetApiKey(),
										variant: btnDefault,
										small:   true,
										onClick: a.act(func() {
											st.srcExpanded[pid] = !expanded
										}),
									})
								}
								if len(sites) == 0 && pr.AccessMode == "api_key" {
									pid := pr.ProviderID
									btn(p, btnOpts{
										key:     "src-key-" + pid,
										icon:    icKey,
										label:   L.SourcesSetApiKey(),
										variant: btnDefault,
										small:   true,
										onClick: a.act(func() {
											if a.fetchCredProv == pid {
												a.fetchCredProv = ""
											} else {
												a.fetchCredProv = pid
												a.fetchEndpointPrv = ""
												a.fetchCredKey.Set("")
											}
										}),
									})
								}
								if sourceGroupFor(pr) == "custom" {
									pid := pr.ProviderID
									btn(p, btnOpts{
										key:     "src-ep-" + pid,
										label:   L.FetchCustomEndpoint(),
										variant: btnDefault,
										small:   true,
										onClick: a.act(func() {
											if a.fetchEndpointPrv == pid {
												a.fetchEndpointPrv = ""
											} else {
												a.fetchEndpointPrv = pid
												a.fetchCredProv = ""
												a.fetchEndpointIn.Set(pr.EndpointURL)
											}
										}),
									})
									if pid != "custom" {
										btn(p, btnOpts{
											key:     "src-del-" + pid,
											icon:    icTrash,
											label:   L.ActionRemove(),
											variant: btnDanger,
											small:   true,
											onClick: func() {
												if a.node == nil {
													return
												}
												a.async(func() {
													if err := a.node.DeleteCustomFetchProvider(a.ctx, pid); err != nil {
														a.later(func() {
															st.srcNotice = uiErr(err)
															st.srcNoticeTone = "warn"
														})
													}
												})
											},
										})
									}
								}
								if len(sites) > 0 {
									pid := pr.ProviderID
									chev := icChevronR
									if expanded {
										chev = icChevronDown
									}
									expBtn := btn(p, btnOpts{
										key:     "src-exp-" + pid,
										icon:    chev,
										variant: btnGhost,
										small:   true,
										onClick: a.act(func() {
											st.srcExpanded[pid] = !expanded
										}),
									})
									expBtn.Label(L.SourcesChooseSites()).Tooltip(L.SourcesChooseSites())
								}
								toggleSwitch("src-tog-"+pr.ProviderID, pr.Enabled, false, func(nextVal bool) {
									if !nextVal {
										a.forgetVerification(pr.ProviderID)
									}
									if isCustomScope {
										next := make([]storage.FetchProviderRecord, len(effective))
										copy(next, effective)
										for i := range next {
											if next[i].ProviderID == pr.ProviderID {
												next[i].Enabled = nextVal
												break
											}
										}
										saveCustomOverrides(next)
									} else if a.node != nil {
										pid := pr.ProviderID
										prio := pr.Priority
										a.async(func() {
											if err := a.node.UpdateFetchProvider(a.ctx, pid, nextVal, prio); err != nil {
												a.later(func() {
													st.srcNotice = uiErr(err)
													st.srcNoticeTone = "warn"
												})
											}
										})
									}
								}).Label(name)
							})
						})

						// Expandable per-site breakdown with independent status & credentials.
						if len(sites) > 0 && !expanded && pr.Enabled {
							for _, sp := range sites {
								a.siteLookupRow(p, sp, siteStatuses[sp.ID])
							}
						}
						if len(sites) > 0 && expanded {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
							ui.Column().Key("src-sites-"+pr.ProviderID).Style(
								s.Width(s.Fill), s.Background(p.pane),
							).Children(func() {
								for si, spec := range sites {
									sp := spec
									sLabel := localizedSiteLabel(sp)
									sHasKey := sp.ID != "fc2ppvdb" && a.node != nil && a.node.HasFetchCredential(sp.ID)
									sStat, sHasStat := siteStatuses[sp.ID]
									sTone, sStatLbl := siteStatusMeta(sStat, sHasStat, sp.AuthMode, sHasKey)
									authLbl := L.SourceAuthNone()
									btnLbl := L.SourcesSetApiKey()
									switch sp.AuthMode {
									case fetch.SiteAuthAPIKey:
										authLbl = L.SourceAuthAPIKey()
										btnLbl = L.SourcesSetApiKey()
									case fetch.SiteAuthOptionalCookie:
										authLbl = L.SourceAuthOptionalCookie()
										btnLbl = L.SourceSetCookie()
									}
									if si > 0 {
										ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
									}
									ui.Row().Key("src-site-"+sp.ID).Style(
										s.Width(s.Fill), s.Padding(9, 16), s.Gap(10), s.Align(s.Center), s.Wrap(true),
									).Children(func() {
										ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
											ui.Text(sLabel).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
											if sHasKey {
												statusPill(p, "ok", L.FetchKeyBadge())
											} else {
												ui.Box().Style(s.Padding(2, 7), s.Radius(999), s.Background(p.tileBg)).Children(func() {
													ui.Text(authLbl).Style(s.FontSize(10.5), s.TextColor(p.muted), s.NoWrap(true))
												})
											}
										})
										statusPill(p, sTone, sStatLbl)
										if sp.AuthMode != fetch.SiteAuthNone && sp.ID != "fc2ppvdb" {
											sid := sp.ID
											btn(p, btnOpts{
												key:     "src-key-" + sid,
												icon:    icKey,
												label:   btnLbl,
												variant: btnDefault,
												small:   true,
												onClick: a.act(func() {
													if a.fetchCredProv == sid {
														a.fetchCredProv = ""
													} else {
														a.fetchCredProv = sid
														a.fetchEndpointPrv = ""
														a.fetchCredKey.Set("")
													}
												}),
											})
										}
									})
									a.fetchLoginControls(p, sp, pr.Enabled, mobile)
									if a.fetchCredProv == sp.ID {
										a.renderCredentialEditor(p, st, sp.ID, sLabel)
									}
								}
							})
						}

						if len(sites) == 0 && a.fetchCredProv == pr.ProviderID {
							a.renderCredentialEditor(p, st, pr.ProviderID, name)
						}
						if a.fetchEndpointPrv == pr.ProviderID {
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Align(s.Center),
								s.Background(p.pane),
							).Children(func() {
								ui.TextInput(a.fetchEndpointIn).Placeholder(L.FetchCustomEndpointPlaceholder()).Key("src-ep-in").Style(s.Grow(1))
								btn(p, btnOpts{
									key:     "src-ep-save",
									label:   L.ActionSave(),
									variant: btnPrimary,
									small:   true,
									onClick: func() {
										if a.node == nil {
											return
										}
										ep := strings.TrimSpace(a.fetchEndpointIn.Peek())
										pid := pr.ProviderID
										a.fetchEndpointPrv = ""
										a.async(func() {
											if err := a.node.SetFetchProviderEndpoint(a.ctx, pid, ep); err != nil {
												a.later(func() {
													st.srcNotice = uiErr(err)
													st.srcNoticeTone = "warn"
												})
											}
										})
									},
								})
							})
						}
					})
				}
			}

			if !st.srcSettings {
				for _, enabled := range []bool{true, false} {
					var rows []func()
					for _, pr := range effective {
						if pr.Enabled == enabled {
							rows = append(rows, renderProviderRow(pr, nil, 0, false, icGlobe, "accent", pr.ProviderID == "local"))
						}
					}
					if len(rows) == 0 {
						continue
					}
					if enabled {
						sectionGroupHeader(p, L.SourcesEnabled(), "", strconv.Itoa(len(rows)), nil)
					} else {
						btn(p, btnOpts{key: "src-disabled", label: L.SourcesDisabled() + " · " + strconv.Itoa(len(rows)), icon: icChevronDown, variant: btnGhost, onClick: a.act(func() { st.srcDisabled = !st.srcDisabled })})
						if !st.srcDisabled {
							continue
						}
					}
					insetList(p, false, rows...)
				}
				return
			}
			// Group 1: Local files.
			if len(localProvs) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.SourcesGroupLocal(), "", "", nil)
					rows := make([]func(), 0, len(localProvs))
					for i, pr := range localProvs {
						rows = append(rows, renderProviderRow(pr, localProvs, i, false, icFileText, "ok", true))
					}
					insetList(p, false, rows...)
				})
			}

			// Group 2: Online catalogs (no shared-key claim; every site has its own credential).
			if len(onlineProvs) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.SourcesGroupOnline(), "", "", nil)
					rows := make([]func(), 0, len(onlineProvs))
					for i, pr := range onlineProvs {
						rows = append(rows, renderProviderRow(pr, onlineProvs, i, true, nil, "", false))
					}
					insetList(p, false, rows...)
				})
			}

			// Group 3: People & profiles.
			if len(peopleProvs) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.SourcesGroupPeople(), "", "", nil)
					rows := make([]func(), 0, len(peopleProvs))
					for i, pr := range peopleProvs {
						rows = append(rows, renderProviderRow(pr, peopleProvs, i, false, icCompass, "accent", false))
					}
					insetList(p, false, rows...)
				})
			}

			// Group 4: Custom sources.
			if st.srcFilter == "" || st.srcFilter == "works" || len(customProvs) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.SourcesGroupCustom(), "", "", nil)
					if len(customProvs) == 0 {
						insetList(p, false, func() {
							insetRow(p, nil, L.SourcesEmptyCustom(), "", nil)
						})
					} else {
						rows := make([]func(), 0, len(customProvs))
						for i, pr := range customProvs {
							rows = append(rows, renderProviderRow(pr, customProvs, i, false, icLink, "", false))
						}
						insetList(p, false, rows...)
					}
				})
			}

			// Add custom source card.
			ui.Column().Key("src-custom-add").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
			).Children(func() {
				ui.Text(L.FetchCustomAddTitle()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.TextInput(a.fetchCustomName).Placeholder(L.FetchCustomNamePlaceholder()).Key("src-cn").Style(s.Width(180))
					ui.TextInput(a.fetchCustomURL).Placeholder(L.FetchCustomEndpointPlaceholder()).Key("src-cu").Style(s.Grow(1), s.MinWidth(220))
					btn(p, btnOpts{
						key:     "src-ca",
						icon:    icPlus,
						label:   L.FetchCustomAdd(),
						variant: btnPrimary,
						small:   true,
						onClick: func() {
							if a.node == nil {
								return
							}
							name := strings.TrimSpace(a.fetchCustomName.Peek())
							ep := strings.TrimSpace(a.fetchCustomURL.Peek())
							if name == "" || ep == "" {
								return
							}
							a.async(func() {
								if _, err := a.node.UpsertCustomFetchProvider(a.ctx, "", name, ep, ""); err != nil {
									a.later(func() { a.fetchCredNotice = uiErr(err) })
									return
								}
								a.later(func() {
									a.fetchCustomName.Set("")
									a.fetchCustomURL.Set("")
								})
							})
						},
					})
				})
			})

			// Per-field source priority overrides.
			ui.Column().Key("src-field-prios").Style(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
				s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8),
			).Children(func() {
				ui.Text(L.FetchFieldPriority()).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
				ui.Text(L.FetchFieldPriorityHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				for _, field := range []string{"title", "cover", "performers", "tags", "synopsis"} {
					f := field
					if a.fetchPrioInputs == nil {
						a.fetchPrioInputs = map[string]*ui.Signal[string]{}
					}
					sig := a.fetchPrioInputs[f]
					if isCustomScope {
						sig = st.srcLibPrioInputs[f]
						if sig == nil {
							sig = ui.NewSignal("")
							st.srcLibPrioInputs[f] = sig
						}
					} else if sig == nil {
						sig = ui.NewSignal(strings.Join(a.fetchFieldPrios[f], ", "))
						a.fetchPrioInputs[f] = sig
					}
					fLbl := workFieldLabel(f)
					ui.Row().Key("src-fp-"+f).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(fLbl).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.Width(100))
						ui.TextInput(sig).Key("src-fpi-" + f).Style(s.Grow(1))
						btn(p, btnOpts{
							key:     "src-fps-" + f,
							label:   L.ActionSave(),
							variant: btnDefault,
							small:   true,
							onClick: func() {
								if a.node == nil {
									return
								}
								raw := strings.TrimSpace(sig.Peek())
								var list []string
								if raw != "" {
									for _, part := range strings.Split(raw, ",") {
										if item := strings.TrimSpace(part); item != "" {
											list = append(list, item)
										}
									}
								}
								a.async(func() {
									var err error
									if isCustomScope && curLib != nil {
										err = a.node.SetLibraryFetchFieldPriority(a.ctx, curLib.LibraryID, f, list)
									} else {
										err = a.node.SetFetchFieldPriority(a.ctx, f, list)
									}
									a.later(func() {
										if err != nil {
											a.fetchCredNotice = uiErr(err)
											return
										}
										a.fetchCredNotice = L.FetchFieldPrioritySaved(fLbl)
									})
								})
							},
						})
					})
				}
			})
		})
	})
}

// renderCredentialEditor renders an inline password input bound strictly to
// credID (a single site ID or custom provider ID) with Save and Clear actions.
func (a *App) renderCredentialEditor(p *palette, st *manageOpsState, credID, displayName string) {
	busy := func() bool {
		return a.node == nil || a.locked || st.credentialBusy || st.clearingLogin || st.verification != nil && st.verification.site == "fetch:"+credID && st.verification.checking
	}
	// Serialize keychain writes with browser replacement and clear-all. A
	// delayed pasted credential must never reappear after a confirmed clear.
	update := func(remove bool) {
		if busy() || a.fetchCredProv != credID {
			return
		}
		secret := strings.TrimSpace(a.fetchCredKey.Peek())
		if remove {
			secret = ""
		} else if secret == "" {
			return
		}
		node := a.node
		st.credentialBusy = true
		a.forgetVerification(credID)
		a.fetchCredKey.Set("")
		a.fetchCredProv = ""
		a.changed()
		a.async(func() {
			err := node.SetFetchCredential(a.ctx, credID, secret)
			a.later(func() {
				st.credentialBusy = false
				if a.locked || a.node != node {
					return
				}
				if err != nil {
					st.srcNotice, st.srcNoticeTone = uiErr(err), "warn"
				} else if !remove {
					msg := L.FetchKeySaved()
					if node.SecretsBackedByOS() {
						msg = L.FetchKeySavedOS()
					}
					a.fetchCredNotice = ""
					st.srcNotice, st.srcNoticeTone = displayName+" · "+msg, "ok"
				}
				a.syncFetchVerification()
				a.changed()
			})
		})
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
	ui.Row().Key("src-cred-row-"+credID).Style(
		s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Align(s.Center), s.Wrap(true),
		s.Background(p.pane),
	).Children(func() {
		ui.Text(displayName).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.NoWrap(true))
		ui.TextInput(a.fetchCredKey).Placeholder(L.FetchCredPlaceholder()).Password(true).Key("src-cred-in-"+credID).Style(s.Grow(1), s.MinWidth(160))
		btn(p, btnOpts{
			key:      "src-cred-save-" + credID,
			label:    L.ActionSave(),
			variant:  btnPrimary,
			small:    true,
			disabled: busy(), onClick: func() { update(false) },
		})
		btn(p, btnOpts{
			key:      "src-cred-clear-" + credID,
			label:    L.FetchClearKey(),
			variant:  btnDefault,
			small:    true,
			disabled: busy(), onClick: func() { update(true) },
		})
	})
}

// runCheckSources probes every currently enabled metadata provider for libID
// off the UI thread, updates per-site statuses, and posts a localized summary.
func (a *App) runCheckSources(libID identity.LibraryID, customScope bool) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.srcChecking = true
	st.srcNotice = ""
	st.srcNoticeTone = ""
	a.fetchCredNotice = ""
	a.changed()
	a.async(func() {
		results, err := a.node.CheckFetchProviders(a.ctx, libID)
		statuses := a.node.ListFetchSiteStatuses()
		a.later(func() {
			st.srcChecking = false
			st.srcSiteStatuses = statuses
			if err != nil {
				st.srcNotice = uiErr(err)
				st.srcNoticeTone = "warn"
				a.Refresh()
				return
			}
			total, ready := 0, 0
			for _, r := range results {
				if !r.Enabled || r.ProviderID == "local" {
					continue
				}
				total++
				if r.Status == "ready" {
					ready++
				}
			}
			if total == 0 {
				st.srcNotice = L.SourcesCheckNoneEnabled()
				st.srcNoticeTone = "warn"
			} else {
				st.srcNotice = L.SourcesCheckSummary(ready, total)
				if ready == total {
					st.srcNoticeTone = "ok"
				} else {
					st.srcNoticeTone = "warn"
				}
			}
			a.Refresh()
			if libID != "" && customScope {
				a.loadLibraryFetchProviders(libID)
			}
		})
	})
}

// runSourcesFetch executes RunFetchMissing for libID off the UI thread while
// tracking progress via activeFetchTask and reporting a localized result banner.
func (a *App) runSourcesFetch(libID identity.LibraryID, mode string) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	st.srcFetchBusy = true
	st.srcFetchLibrary = libID
	st.srcNotice = ""
	st.srcNoticeTone = ""
	a.fetchCredNotice = ""
	a.changed()
	a.async(func() {
		res, err := a.node.RunFetchMissing(a.ctx, libID, mode)
		statuses := a.node.ListFetchSiteStatuses()
		a.later(func() {
			st.srcFetchBusy = false
			st.srcSiteStatuses = statuses
			switch {
			case err != nil && !errors.Is(err, context.Canceled):
				st.srcNotice = uiErr(err)
				st.srcNoticeTone = "warn"
			case err != nil:
				st.srcNotice = ""
				st.srcNoticeTone = ""
			case res.ProcessedWorks == 0:
				st.srcNotice = L.SourcesFetchEmpty()
				st.srcNoticeTone = "warn"
			default:
				msg := L.SourcesFetchSummary(res.ProcessedWorks, res.UpdatedWorks, res.ConflictsFound)
				if len(res.PausedSources) > 0 {
					msg += " · " + L.SourcesFetchIssueHint(len(res.PausedSources))
				}
				if len(res.Challenges) > 0 {
					msg += " · " + L.SourcesVerifyNeededHint()
				}
				st.srcNotice = msg
				if res.UpdatedWorks > 0 && len(res.PausedSources) == 0 && len(res.Challenges) == 0 && res.ConflictsFound == 0 {
					st.srcNoticeTone = "ok"
				} else {
					st.srcNoticeTone = "warn"
				}
			}
			a.Refresh()
		})
	})
}

// saveSourcesLibrarySettings persists per-library fetch settings and stores any
// error in st.srcNotice.
func (a *App) saveSourcesLibrarySettings(lib storage.Library, onDone func()) {
	if a.node == nil || lib.LibraryID == "" {
		return
	}
	st := a.getManageState()
	a.async(func() {
		out, err := a.node.UpdateLibrarySettings(a.ctx, lib)
		a.later(func() {
			if err != nil {
				a.fetchCredNotice = ""
				st.srcNotice = uiErr(err)
				st.srcNoticeTone = "warn"
				return
			}
			a.fetchCredNotice = ""
			a.patchLocalLibrary(out)
			if onDone != nil {
				onDone()
			}
		})
	})
}

// loadLibraryFetchProviders fetches custom per-library fetch provider overrides
// for libraryID asynchronously and caches them in manageOpsState.
func (a *App) loadLibraryFetchProviders(libraryID identity.LibraryID) {
	if a.node == nil || libraryID == "" {
		return
	}
	st := a.getManageState()
	st.srcOverrideLib = libraryID
	st.srcOverrides = nil
	st.srcLibPrioInputs = nil
	st.srcOverrideFailed = false
	st.srcOverrideSeq++
	seq := st.srcOverrideSeq
	a.async(func() {
		ov, err := a.node.ListLibraryFetchProviders(a.ctx, libraryID)
		var priorities map[string][]string
		if err == nil {
			priorities, err = a.node.ListLibraryFetchFieldPriorities(a.ctx, libraryID)
		}
		a.laterQuiet(func() {
			if st.srcOverrideSeq != seq || st.srcOverrideLib != libraryID {
				return
			}
			if err != nil {
				st.srcNotice, st.srcNoticeTone = uiErr(err), "warn"
				st.srcOverrideFailed = true
				a.changed()
				return
			}
			st.srcLibPrioInputs = map[string]*ui.Signal[string]{}
			for field, ids := range priorities {
				st.srcLibPrioInputs[field] = ui.NewSignal(strings.Join(ids, ", "))
			}
			st.srcOverrides = ov
			a.changed()
		})
	})
}

// updateDeviceFetchSettings persists device-local Fetch speed and background
// auto-fetch toggles via core.Node.UpdateDeviceFetchSettings.
func (a *App) updateDeviceFetchSettings(in core.DeviceFetchSettings) {
	if a.node == nil {
		return
	}
	st := a.getManageState()
	if _, err := a.node.UpdateDeviceFetchSettings(in); err != nil {
		a.fetchCredNotice = ""
		st.srcNotice = uiErr(err)
		st.srcNoticeTone = "warn"
	}
	a.changed()
}

func (a *App) openExternalHTTP(rawURL string) {
	trimmed := strings.TrimSpace(rawURL)
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return
	}
	st := a.getManageState()
	fn := st.openExternalFn
	if fn == nil {
		fn = mygo.Shell.OpenExternal
	}
	_ = fn(trimmed)
}

// taskStatusMeta maps a TaskRecord.Status token to its semantic statusPill tone
// and localized label without calling humanizeToken.
func taskStatusMeta(status string) (tone, label string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running":
		return "sync", L.TaskStatusRunning()
	case "paused":
		return "warn", L.TaskStatusPaused()
	case "completed", "done":
		return "ok", L.TaskStatusCompleted()
	case "failed", "error":
		return "danger", L.TaskStatusFailed()
	case "cancelled", "canceled", "interrupted":
		return "muted", L.TaskStatusCancelled()
	case "needs_attention", "warning":
		return "warn", L.TaskStatusNeedsAttention()
	default:
		return "muted", L.TaskStatusCompleted()
	}
}

// taskKindIcon returns the vector icon matching a TaskRecord.Kind.
func taskKindIcon(kind string) (*ui.SVG, string) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "scan":
		return icRefresh, "accent"
	case "import":
		return icDownload, "accent"
	case "fetch":
		return icGlobe, "accent"
	case "organize":
		return icFolderTree, "accent"
	case "sync", "backup":
		return icSwitch, "ok"
	case "optimize", "av1", "optimizer":
		return icZap, "accent"
	default:
		return icActivity, ""
	}
}

// tasksPage renders the Task Center with
// grouped running/paused/attention/finished sections, scanBar progress meters,
// Pause/Resume/Cancel controls, per-card Dismiss & Clear alerts for stuck
// attention/failed items, localized status labels, and emptyBox.
func (a *App) tasksPage() {
	p := a.pal()
	st := a.getManageState()
	sst := a.getSettingsState()

	groups := mediagui.GroupTasks(a.tasks)
	running, paused, attention, finished := groups.Running, groups.Paused, groups.Attention, groups.Finished
	activeCount := len(running) + len(paused)

	a.paneHeader(paneHead{
		lead:  func() { ui.Icon(icActivity).Style(s.Width(18), s.Height(18), s.TextColor(p.accentText)) },
		title: L.TasksTitle(),
		sub:   L.TasksSubtitle(),
		badge: func() {
			if len(running) > 0 {
				statusPill(p, "sync", L.TasksRunningCount(len(running)))
			}
		},
		actions: func() {
			if len(a.tasks) == 0 {
				return
			}
			if len(attention) > 0 {
				clearAttLbl := L.TasksClearAttentionBtn()
				if sst.tasksBusy {
					clearAttLbl = L.ActionClearingBusy()
				}
				btn(p, btnOpts{
					key:      "tasks-clear-attention",
					icon:     icCheck,
					label:    clearAttLbl,
					variant:  btnDefault,
					small:    true,
					disabled: a.node == nil,
					busy:     sst.tasksBusy,
					onClick: func() {
						if a.node == nil || sst.tasksBusy {
							return
						}
						attCount := len(attention)
						sst.tasksBusy = true
						a.changed()
						a.async(func() {
							err := a.node.ClearAttentionTasks(a.ctx)
							a.later(func() {
								sst.tasksBusy = false
								if err != nil {
									sst.tasksNotice = uiErr(err)
									sst.tasksNoticeTone = "danger"
								} else {
									sst.tasksNotice = L.TasksClearedAttentionNotice(attCount)
									sst.tasksNoticeTone = "ok"
								}
								a.Refresh()
							})
						})
					},
				})
			}
			btn(p, btnOpts{
				key:      "tasks-pause-all",
				icon:     icPause,
				label:    L.TasksPauseAll(),
				variant:  btnDefault,
				small:    true,
				disabled: len(running) == 0 || a.node == nil || sst.tasksBusy,
				onClick: func() {
					if a.node == nil || sst.tasksBusy {
						return
					}
					ids := make([]string, 0, len(running))
					for _, t := range running {
						ids = append(ids, t.TaskID)
					}
					sst.tasksBusy = true
					a.changed()
					a.async(func() {
						for _, id := range ids {
							_ = a.node.PauseTask(a.ctx, id)
						}
						a.later(func() {
							sst.tasksBusy = false
							sst.tasksNotice = L.TasksPausedAllNotice()
							sst.tasksNoticeTone = "ok"
							a.Refresh()
						})
					})
				},
			})
			btn(p, btnOpts{
				key:      "tasks-clear",
				icon:     icTrash,
				label:    L.TasksClearFinished(),
				variant:  btnDefault,
				small:    true,
				disabled: len(finished) == 0 || a.node == nil || sst.tasksBusy,
				onClick: func() {
					if a.node == nil || sst.tasksBusy {
						return
					}
					sst.tasksBusy = true
					a.changed()
					a.async(func() {
						err := a.node.ClearFinishedTasks(a.ctx)
						a.later(func() {
							sst.tasksBusy = false
							if err != nil {
								sst.tasksNotice = uiErr(err)
								sst.tasksNoticeTone = "danger"
							} else {
								sst.tasksNotice = L.TasksClearedFinishedNotice()
								sst.tasksNoticeTone = "ok"
							}
							a.Refresh()
						})
					})
				},
			})
		},
	})

	showRunning := a.taskFilter == "" || a.taskFilter == "running"
	showAttention := a.taskFilter == "" || a.taskFilter == "needs_attention"
	showFinished := a.taskFilter == "" || a.taskFilter == "completed"

	visibleCount := 0
	if showRunning {
		visibleCount += activeCount
	}
	if showAttention {
		visibleCount += len(attention)
	}
	if showFinished {
		visibleCount += len(finished)
	}

	a.scrollViewScoped("tasks-scroll", a.taskFilter).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		forms.CenteredColumn("tasks-content", 880).Style(s.Padding(20), s.Gap(18)).Children(func() {
			if sst.tasksNotice != "" {
				a.renderToneNoticeBanner(p, "tasks-notice", sst.tasksNoticeTone, sst.tasksNotice, a.act(func() {
					sst.tasksNotice = ""
					sst.tasksNoticeTone = ""
				}))
			}

			if len(a.tasks) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					segControl(p, "task-filter-seg", []segOpt{
						{key: "tf-all", label: L.TasksFilterAll(), count: strconv.Itoa(len(a.tasks)), active: a.taskFilter == "", onClick: a.act(func() { a.taskFilter = "" })},
						{key: "tf-run", label: L.TasksFilterRunning(), count: strconv.Itoa(activeCount), active: a.taskFilter == "running", onClick: a.act(func() { a.taskFilter = "running" })},
						{key: "tf-att", label: L.TasksFilterAttention(), count: strconv.Itoa(len(attention)), active: a.taskFilter == "needs_attention", onClick: a.act(func() { a.taskFilter = "needs_attention" })},
						{key: "tf-done", label: L.TasksFilterDone(), count: strconv.Itoa(len(finished)), active: a.taskFilter == "completed", onClick: a.act(func() { a.taskFilter = "completed" })},
					})
					ui.Box().Style(s.Grow(1))
					ui.Text(L.TasksRedactedHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				})
			}
			if a.node != nil {
				a.verifyPanel(p, st, "tasks", a.node.ListFetchChallenges())
			}

			if visibleCount == 0 {
				if len(a.tasks) == 0 {
					emptyBox(p, icActivity, L.TasksEmpty(), L.TasksRedactedHint(), nil)
				} else {
					emptyBox(p, icActivity, L.NoSearchResults(), "", func() { ui.Button(L.ActionClearFilter()).OnClick(a.act(func() { a.taskFilter = "" })) })
				}
				return
			}

			// Needs attention / failed tasks (including #21 sync warning tasks).
			if showAttention && len(attention) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					sectionGroupHeader(p, L.TaskNeedsAttention(), "", strconv.Itoa(len(attention)), nil)
					for _, task := range attention {
						t := task
						tid := t.TaskID
						tone, stLbl := taskStatusMeta(t.Status)
						ic := icAlertTriangle
						if strings.EqualFold(t.Kind, "sync") {
							ic = icShieldAlert
						}
						borderCol := p.warnBorder
						if tone == "danger" {
							borderCol = p.dangerBorder
						}
						dismissing := sst.taskDismissBusy[tid]
						ui.Column().Key("task-att-"+tid).Style(
							s.Width(s.Fill), s.Padding(14, 16), s.Radius(radiusCard),
							s.Background(p.surface), s.BorderWidth(1), s.BorderColor(borderCol), s.Gap(8),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
								iconTile(p, ic, 34, tone)
								ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
									ui.Text(t.Title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
									if d := storage.RedactLog(t.Detail); d != "" {
										switch d {
										case "verification_expired":
											d = L.VerifyFlowExpired()
										case "verification_interrupted":
											d = L.VerifyFlowInterrupted()
										}
										ui.Text(d).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
									}
								})
								statusPill(p, tone, stLbl)
								if strings.EqualFold(t.Kind, "sync") {
									btn(p, btnOpts{
										key:     "task-open-sync-" + tid,
										label:   L.NavSync(),
										variant: btnDefault,
										small:   true,
										onClick: func() { a.navigateTo(pageBackup) },
									})
								} else if strings.EqualFold(t.Kind, "fetch") {
									btn(p, btnOpts{
										key:     "task-open-src-" + tid,
										label:   L.NavSources(),
										variant: btnDefault,
										small:   true,
										onClick: func() { a.navigateTo(pageSources) },
									})
								}
								dismissLbl := L.ActionDismiss()
								if dismissing {
									dismissLbl = L.ActionClearingBusy()
								}
								btn(p, btnOpts{
									key:      "task-dismiss-" + tid,
									icon:     icClose,
									label:    dismissLbl,
									variant:  btnGhost,
									small:    true,
									disabled: a.node == nil || sst.tasksBusy,
									busy:     dismissing,
									onClick: func() {
										if a.node == nil || sst.taskDismissBusy[tid] {
											return
										}
										sst.taskDismissBusy[tid] = true
										a.changed()
										a.async(func() {
											err := a.node.DismissTask(a.ctx, tid)
											a.later(func() {
												delete(sst.taskDismissBusy, tid)
												if err != nil {
													sst.tasksNotice = uiErr(err)
													sst.tasksNoticeTone = "danger"
												} else {
													sst.tasksNotice = L.TasksDismissedNotice()
													sst.tasksNoticeTone = "ok"
												}
												a.Refresh()
											})
										})
									},
								})
							})
							if strings.TrimSpace(t.RedactedLog) != "" {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
									a.renderTaskLogToggle(p, st, tid, t.RedactedLog, false)
								})
								if a.taskLogExpanded(st, tid, false) {
									a.renderTaskLogBox(p, tid, t.RedactedLog, 220)
								}
							}
						})
					}
				})
			}
			// Running & paused tasks.
			if showRunning && activeCount > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					sectionGroupHeader(p, L.TaskRunningNow(), "", strconv.Itoa(activeCount), nil)
					for _, task := range running {
						t := task
						tid := t.TaskID
						detail := storage.RedactLog(t.Detail)
						ui.Row().Key("task-run-"+tid).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								scanBar(p, "task-bar-"+tid, t.Title, detail, taskPercent(t.ProgressPct), float64(t.ProgressPct), nil, func() {
									if a.node == nil {
										return
									}
									a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
								})
							})
							if t.Kind != "sync" {
								el := btn(p, btnOpts{
									key:      "task-pause-" + tid,
									icon:     icPause,
									label:    L.TaskPause(),
									variant:  btnDefault,
									small:    true,
									disabled: a.node == nil,
									onClick: func() {
										a.async(func() { _ = a.node.PauseTask(a.ctx, tid) })
									},
								})
								el.Tooltip(L.TaskPause())
							}
						})
					}
					if len(paused) > 0 {
						rows := make([]func(), 0, len(paused))
						for _, task := range paused {
							t := task
							tid := t.TaskID
							rows = append(rows, func() {
								ic, _ := taskKindIcon(t.Kind)
								tone, stLbl := taskStatusMeta(t.Status)
								ui.Column().Key("task-paused-"+tid).Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
										iconTile(p, ic, 32, "warn")
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(t.Title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
											if d := storage.RedactLog(t.Detail); d != "" {
												if strings.EqualFold(strings.TrimSpace(t.Detail), "verification_required") {
													d = L.TaskDetailVerifyRequired()
												} else if t.Detail == "waiting_for_manual_fetch" {
													d = L.TaskWaitManualFetch()
												}
												ui.Text(d).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
											}
										})
										ui.Textf("%d%%", t.ProgressPct).Style(s.FontSize(fontSmall), s.FontFeatures("tnum"), s.TextColor(p.muted))
										statusPill(p, tone, stLbl)
										if t.Kind == "fetch" && t.Detail == "verification_required" {
											btn(p, btnOpts{key: "task-verify-" + tid, label: L.SourcesVerifyBtn(), variant: btnPrimary, small: true, onClick: func() { a.showFetchVerification(tid) }})
										} else if t.Detail != "waiting_for_manual_fetch" {
											btn(p, btnOpts{
												key:      "task-resume-" + tid,
												icon:     icPlayFilled,
												label:    L.TaskResume(),
												variant:  btnPrimary,
												small:    true,
												disabled: a.node == nil,
												onClick: func() {
													a.async(func() { _ = a.node.ResumeTask(a.ctx, tid) })
												},
											})
										}
										btn(p, btnOpts{
											key:      "task-cancel-" + tid,
											icon:     icClose,
											label:    L.ActionCancel(),
											variant:  btnDefault,
											small:    true,
											disabled: a.node == nil,
											onClick: func() {
												a.async(func() { _ = a.node.CancelTask(a.ctx, tid) })
											},
										})
									})
									clamped := max(0, min(100, float64(t.ProgressPct)))
									ui.Meter(clamped, 0, 100, &ui.MeterLevels{NormalColor: p.warn}).Label(t.Title).Style(
										s.Width(s.Fill), s.Height(5), s.Radius(3), s.Background(p.border),
									)
								})
							})
						}
						insetList(p, false, rows...)
					}
				})
			}

			// Finished tasks.
			if showFinished && len(finished) > 0 {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					sectionGroupHeader(p, L.TaskRecentHistory(), "", strconv.Itoa(len(finished)), nil)
					rows := make([]func(), 0, len(finished))
					for _, task := range finished {
						t := task
						tid := t.TaskID
						rows = append(rows, func() {
							tone, stLbl := taskStatusMeta(t.Status)
							ic := icCircleCheck
							if tone != "ok" {
								ic, _ = taskKindIcon(t.Kind)
							}
							sub := storage.RedactLog(t.Detail)
							durText := ""
							if !t.CreatedAt.IsZero() && !t.UpdatedAt.IsZero() && t.UpdatedAt.After(t.CreatedAt) {
								durText = t.UpdatedAt.Sub(t.CreatedAt).Truncate(100 * time.Millisecond).String()
							}
							hasLog := strings.TrimSpace(t.RedactedLog) != ""
							ui.Column().Key("task-fin-" + tid).Style(s.Width(s.Fill)).Children(func() {
								insetRow(p, func() { iconTile(p, ic, 32, tone) }, t.Title, sub, func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										if hasLog {
											a.renderTaskLogToggle(p, st, tid, t.RedactedLog, false)
										}
										if durText != "" {
											ui.Text(durText).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.muted), s.NoWrap(true))
										}
										statusPill(p, tone, stLbl)
									})
								})
								if hasLog && a.taskLogExpanded(st, tid, false) {
									ui.Box().Style(s.Width(s.Fill), s.Padding(0, 16, 10, 16)).Children(func() {
										a.renderTaskLogBox(p, tid, t.RedactedLog, 240)
									})
								}
							})
						})
					}
					insetList(p, false, rows...)
				})
			}
		})
	})
}

// taskPercent leaves unknown progress indeterminate.
func taskPercent(pct int) string {
	if pct < 0 {
		return ""
	}
	return strconv.Itoa(min(100, pct)) + "%"
}
