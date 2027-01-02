package webmedia

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"golang.org/x/net/html"
)

var (
	slug      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,159}$`)
	clock     = regexp.MustCompile(`^([0-9]{1,3}:)?[0-9]{1,2}:[0-5][0-9]$`)
	calendar  = regexp.MustCompile(`\b\d{4}[-/]\d{2}[-/]\d{2}`)
	termCount = regexp.MustCompile(`(?i)^\s*[(（]?[0-9][0-9,. ]*[)）]?\s*(?:videos?|items?|部|本|作品|影片)?\s*$`)
)

// init applies the same source policy to locally saved and incoming favorites
// before a desktop, mobile or headless node can accept paired changes.
func init() { storage.InstallOnlineFavoriteValidator(ValidFilmRef) }

// ValidFilmRef validates a source-scoped identifier independently of the display language.
func ValidFilmRef(ref online.Ref) bool {
	return slug.MatchString(ref.ItemID) && (ref.AdapterID == Jable ||
		ref.AdapterID == MissAV && strings.ContainsAny(ref.ItemID, "0123456789"))
}

// PageURL resolves a stable reference against the configured site and requested language.
func (c *Client) PageURL(ref online.Ref, locale string) string {
	if !ValidFilmRef(ref) {
		return ""
	}
	u, _ := url.Parse(Website(ref.AdapterID))
	if ref.AdapterID == MissAV {
		u.Path = missAVPrefix(locale) + ref.ItemID
	} else {
		u.Path = "/videos/" + ref.ItemID + "/"
	}
	return c.PageAddress(ref.AdapterID, u)
}

// filmRef checks the origin and path. MissAV also uses this path shape for channels.
func filmRef(source, origin string, u *url.URL) online.Ref {
	if !sites[source].Allows(origin, u, web.Page) {
		return online.Ref{}
	}
	id := catalogPath(source, u.Path)
	if source == Jable {
		var ok bool
		if id, ok = strings.CutPrefix(id, "videos/"); !ok {
			return online.Ref{}
		}
	}
	r := online.Ref{AdapterID: source, ItemID: id}
	if !ValidFilmRef(r) {
		return online.Ref{}
	}
	return r
}

// cardLink drops in-page placement markers from recommendations before checking the origin.
func cardLink(base *url.URL, el *html.Node) *url.URL {
	href := web.Attr(el, "href")
	if href == "" || strings.HasPrefix(href, "#") || web.Attr(el, "hreflang") != "" || strings.EqualFold(web.Attr(el, "rel"), "alternate") {
		return nil
	}
	u := web.Resolve(base, href)
	if u != nil {
		u.Fragment, u.RawFragment = "", ""
	}
	return u
}

// catalogLink ignores language switchers while accepting canonical unprefixed
// links and content labels independent of the interface language.
func catalogLink(source string, base *url.URL, el *html.Node) *url.URL {
	u := cardLink(base, el)
	if u == nil {
		return nil
	}
	first, _, _ := strings.Cut(strings.Trim(logicalPath(source, u.Path), "/"), "/")
	if languageSegment(first) == "other" && routeLanguage(source, base.Path) != "other" {
		return nil
	}
	return u
}

// termLabel separates names from counters, icon captions and visually hidden controls.
func termLabel(el *html.Node) string {
	var b strings.Builder
	var label func(*html.Node)
	label = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		if outsideCatalog(n) || class(n, "count") || class(n, "badge-count") || n.Data == "svg" || n.Data == "script" || n.Data == "style" {
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			label(child)
		}
	}
	label(el)
	name := strings.Join(strings.Fields(b.String()), " ")
	if termCount.MatchString(name) {
		return ""
	}
	if name == "" {
		name = web.Attr(el, "title")
	}
	if name == "" {
		for child := range el.Descendants() {
			if child.Data == "img" {
				name = web.Attr(child, "alt", "title")
				break
			}
		}
	}
	if termCount.MatchString(name) || len(name) > 512 {
		return ""
	}
	return name
}

// terms reads only same-site taxonomy links and preserves distinct kinds.
func terms(root *html.Node, base *url.URL, source, kind string) []Term {
	var result []Term
	seen := map[string]int{}
	if kind != "" {
		for el := range root.Descendants() {
			main := el.Data == "main" || web.Attr(el, "role") == "main"
			directoryBody := source == Jable && (class(el, "site-content") || class(el, "list-tags")) || source == MissAV && class(el, "content-without-search")
			if (main || directoryBody) && !outsideCatalog(el) {
				root = el
				break
			}
		}
	}
	kinds := CapabilitiesFor(source).Kinds
links:
	for el := range root.Descendants() {
		if el.Data != "a" || outsideCatalog(el) || class(el, "page-link") {
			continue
		}
		// This site's illustrated directory tiles share their outer class with
		// film cards. Only the tile heading names the category or performer.
		labelNode := el
		if source == Jable && kind != "" {
			for child := range el.Descendants() {
				if kind == "genre" && child.Data == "h4" && class(child.Parent, "absolute-center") || kind == "actor" && child.Data == "h6" && class(child, "title") {
					labelNode = child
					break
				}
			}
		}
		for parent := el.Parent; parent != nil && parent != root; parent = parent.Parent {
			if outsideCatalog(parent) || parent.Data == "aside" || class(parent, "pagination") {
				continue links
			}
			if kind != "" && (class(parent, "thumbnail") || class(parent, "video-card") || class(parent, "video-img-box") && labelNode == el || class(parent, "related")) {
				continue links
			}
		}
		u := catalogLink(source, base, el)
		if !sites[source].Allows(base.Host, u, web.Page) {
			continue
		}
		p := catalogPath(source, u.Path)
		dir, id, _ := strings.Cut(p, "/")
		if !segment(id) {
			continue
		}
		for _, k := range kinds {
			if kind != "" && k != kind || directory(source, k) != dir {
				continue
			}
			label := termLabel(labelNode)
			if label != "" {
				if index, ok := seen[p]; ok {
					if source == MissAV && class(el, "text-nord13") {
						result[index].Name = label
					}
					continue
				}
				seen[p] = len(result)
				result = append(result, Term{Ref: online.Ref{AdapterID: source, ItemID: id}, Kind: k, Name: label})
			}
		}
		if len(result) >= 500 {
			break
		}
	}
	return result
}

// termPage distinguishes an empty site directory from unexpected markup.
func termPage(p listing) ([]Term, error) {
	items := terms(p.root, p.base, p.Source, p.Term.Kind)
	if len(items) == 0 && !emptyPage(p.root) {
		return nil, ErrLayout
	}
	return items, nil
}

// date returns the site's displayed calendar date without shifting its timezone.
func date(raw string) time.Time {
	d, _ := time.Parse("2006-01-02", strings.ReplaceAll(calendar.FindString(raw), "/", "-"))
	return d
}

// duration parses the clock label printed alongside a video thumbnail.
func duration(raw string) time.Duration {
	if !clock.MatchString(raw) {
		return 0
	}
	var seconds int
	for _, s := range strings.Split(raw, ":") {
		n, _ := strconv.Atoi(s)
		seconds = seconds*60 + n
	}
	return time.Duration(seconds) * time.Second
}

// imageLink keeps only a URL belonging to this site's image policy.
func imageLink(source string, base *url.URL, raw string) online.Link {
	if u := web.Resolve(base, raw); sites[source].Allows(base.Host, u, web.Cover) {
		return online.NewLink(u.String())
	}
	return online.Link{}
}

// setTitle prefers the card's wording over a repeated URL slug. MissAV puts the
// slug in the alt attribute of the poster, duration and title links alike.
func (f *Film) setTitle(labels ...string) {
	f.Title = ""
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if label == "" || len(label) > 4096 || duration(label) > 0 {
			continue
		}
		if f.Ref.AdapterID == MissAV && strings.EqualFold(label, f.Ref.ItemID) {
			f.Title = strings.ToUpper(label)
			continue
		}
		f.Title = label
		break
	}
	f.Code = avidentity.ParseCode(f.Title).Code
	if f.Code == "" && f.Ref.AdapterID == MissAV {
		f.Code = avidentity.ParseCode(f.Ref.ItemID).Code
	}
	if n := len(f.Code); n > 0 && len(f.Title) >= n && strings.EqualFold(f.Title[:n], f.Code) {
		f.Title = f.Code + f.Title[n:]
	}
}

// metadata reads common HTML and Open Graph fields. Only explicit release
// labels identify release dates. Upload and publication times stay separate.
func metadata(f *Film, root *html.Node, base *url.URL, detail bool) {
	source := f.Ref.AdapterID
	var heading, linked, linkTitle, linkAlt, imageAlt string
	for el := range root.Descendants() {
		if el.Type != html.ElementNode {
			continue
		}
		switch el.Data {
		case "a":
			if filmRef(source, base.Host, catalogLink(source, base, el)) == f.Ref {
				if label := text(el); label != "" && duration(label) == 0 && (linked == "" || !strings.EqualFold(label, f.Ref.ItemID)) {
					linked = label
				}
				linkTitle = cmp.Or(web.Attr(el, "title"), linkTitle)
				linkAlt = cmp.Or(web.Attr(el, "alt"), linkAlt)
			}
		case "h1", "h2", "h3", "h4", "h5", "h6":
			if heading == "" && (!detail || el.Data == "h1" || el.Data == "h4" || class(el, "video-title")) {
				heading = text(el)
			}
		case "img":
			if !detail && imageAlt == "" {
				imageAlt = web.Attr(el, "alt", "title")
			}
			if !detail && f.Cover.Raw() == "" {
				for _, attr := range []string{"data-src", "data-original", "src"} {
					if link := imageLink(source, base, web.Attr(el, attr)); link.Raw() != "" {
						f.Cover = link
						break
					}
				}
			}
		case "video":
			if f.Cover.Raw() == "" {
				f.Cover = imageLink(source, base, web.Attr(el, "poster"))
			}
		case "meta":
			content := web.Attr(el, "content")
			switch web.Attr(el, "property", "name", "itemprop") {
			case "og:title":
				f.Title = content
			case "og:description", "description":
				f.Summary = content
			case "og:image", "thumbnailUrl":
				if link := imageLink(source, base, content); link.Raw() != "" {
					f.Cover = link
				}
			case "video:release_date", "releaseDate":
				f.Released = date(content)
			case "article:published_time", "uploadDate", "datePublished":
				f.Added = date(content)
			case "video:duration", "og:video:duration":
				if n, err := strconv.Atoi(content); err == nil && n > 0 && n < 864000 {
					f.Duration = time.Duration(n) * time.Second
				}
			}
		}
		if value := web.Attr(el, "data-release-date"); value != "" {
			f.Released = date(value)
		}
		if value := web.Attr(el, "data-added", "data-upload-date"); value != "" {
			f.Added = date(value)
		}
		if el.Data == "time" || class(el, "release-date") || class(el, "upload-date") {
			d := date(cmp.Or(web.Attr(el, "datetime"), text(el)))
			if !d.IsZero() {
				if class(el, "release-date") || web.Attr(el, "itemprop") == "releaseDate" {
					f.Released = d
				} else {
					f.Added = d
				}
			}
		}
		if el.Data == "span" || class(el, "duration") || class(el, "label") {
			if d := duration(text(el)); d > 0 {
				f.Duration = d
			}
		}
		if detail && (el.Data == "p" || el.Data == "li" || el.Data == "div" && class(el, "text-secondary")) {
			label := strings.ToLower(text(el))
			if strings.HasPrefix(label, "release date") || strings.HasPrefix(label, "released:") {
				if d := date(label); !d.IsZero() {
					f.Released = d
				}
			}
		}
	}
	f.setTitle(f.Title, heading, linked, linkTitle, imageAlt, linkAlt)
	f.Terms = terms(root, base, source, "")
}

// accepts applies local page filters without guessing missing dates or durations.
func (p listing) accepts(f Film) bool {
	if f.Duration < p.MinDuration || p.MaxDuration > 0 && (f.Duration == 0 || f.Duration > p.MaxDuration) {
		return false
	}
	for _, filter := range p.Filters {
		if !slices.ContainsFunc(f.Terms, func(t Term) bool { return t.Kind == filter.Kind && t.Ref == filter.Ref }) {
			return false
		}
	}
	if p.Channel == "released" {
		return !f.Released.IsZero() && p.window.Includes(f.Released)
	}
	return p.window.Includes(f.Added)
}

// cardRoot finds the enclosing site card without including adjacent results.
func cardRoot(anchor *html.Node) *html.Node {
	card := anchor
	search := true
	for el := range anchor.Ancestors() {
		if outsideCatalog(el) {
			return nil
		}
		if search && (el.Data == "article" || class(el, "video-img-box") || class(el, "thumbnail") || class(el, "video-card") || class(el, "group") && class(el, "relative")) {
			card, search = el, false
		} else if search && (class(el, "grid") || el.Data == "body") {
			search = false
		}
	}
	return card
}

// inactiveLink excludes hidden content without rejecting visible pagination inside navigation.
func inactiveLink(el *html.Node) bool {
	switch el.Data {
	case "template", "noscript", "style", "script":
		return true
	}
	for _, a := range el.Attr {
		if a.Key == "hidden" || a.Key == "inert" || a.Key == "aria-hidden" && a.Val == "true" {
			return true
		}
		if a.Key == "style" {
			style := strings.ReplaceAll(strings.ToLower(a.Val), " ", "")
			if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
				return true
			}
		}
	}
	return false
}

// outsideCatalog excludes navigation, inert templates and non-catalog widgets.
func outsideCatalog(el *html.Node) bool {
	return el.Data == "nav" || el.Data == "header" || el.Data == "footer" || web.Attr(el, "role") == "navigation" || inactiveLink(el) ||
		class(el, "comments") || class(el, "advertisement") || class(el, "ads") || class(el, "ad-banner") || class(el, "sr-only")
}

// filmPage extracts display metadata only. Video source URLs are resolved later.
func filmPage(p listing) ([]Film, error) {
	var items []Film
	seen := map[online.Ref]bool{}
	for el := range p.root.Descendants() {
		if el.Data != "a" || outsideCatalog(el) {
			continue
		}
		u := catalogLink(p.Source, p.base, el)
		ref := filmRef(p.Source, p.base.Host, u)
		if ref.ItemID == "" || seen[ref] {
			continue
		}
		card := cardRoot(el)
		// Numbered menu routes share the film URL namespace. Require a card
		// before marking a reference seen, even when the menu has a title.
		if card == nil || p.Source == MissAV && card == el {
			continue
		}
		u.RawQuery = ""
		u.ForceQuery = false
		f := Film{Item: online.Item{Ref: ref}, PageURL: online.NewLink(u.String())}
		if p.Sort != "duration" && p.Sort != "title" && (p.Channel == "popular" || p.Sort == "popular" || strings.HasSuffix(p.Sort, "_views") || p.Sort == "saved") {
			if rank, err := strconv.Atoi(web.Attr(card, "data-rank")); err == nil && rank > 0 && rank <= 1000000 {
				f.Rank = rank
			}
		}
		metadata(&f, card, p.base, false)
		if card == el {
			f.setTitle(web.Attr(el, "title"), f.Title, text(el))
		}
		if f.Title == "" {
			continue
		}
		seen[ref] = true
		if p.Term.Ref.ItemID != "" && !slices.ContainsFunc(f.Terms, func(t Term) bool { return t.Kind == p.Term.Kind && t.Ref == p.Term.Ref }) {
			f.Terms = append(f.Terms, p.Term)
		}
		if p.accepts(f) {
			items = append(items, f)
		}
		if len(seen) >= 120 {
			break
		}
	}
	if len(seen) == 0 && !emptyPage(p.root) {
		return nil, ErrLayout
	}
	slices.SortStableFunc(items, func(a, b Film) int {
		switch p.Sort {
		case "duration":
			return cmp.Compare(b.Duration, a.Duration)
		case "title":
			return strings.Compare(a.Title, b.Title)
		}
		return 0
	})
	return items, nil
}

// detailPage checks the final address and canonical reference before isolating
// the selected film. Only a detail read asks for the site's related cards.
func (c *Client) detailPage(ctx context.Context, ref online.Ref, raw string, related *[]Film) (*html.Node, *url.URL, error) {
	if raw == "" {
		return nil, nil, online.ErrInvalid
	}
	if related != nil && ref.AdapterID == MissAV {
		// The first render already has empty bindings and placeholder links.
		ctx = web.WithReadySelector(ctx, `.thumbnail a[href] img[data-src*=".jpg"]`)
	}
	root, base, err := c.Document(ctx, ref.AdapterID, raw)
	if err != nil {
		return nil, nil, err
	}
	if filmRef(ref.AdapterID, base.Host, base) != ref {
		return nil, nil, online.ErrNotFound
	}
	for el := range root.Descendants() {
		if el.Data == "link" && web.Attr(el, "rel") == "canonical" && filmRef(ref.AdapterID, base.Host, web.Resolve(base, web.Attr(el, "href"))) != ref {
			return nil, nil, online.ErrNotFound
		}
		if el.Data == "form" && strings.Contains(web.Attr(el, "action"), "/login") && class(el, "login-required") {
			return nil, nil, online.ErrUnauthorized
		}
	}
	// Related cards often contain their own preview players, durations and
	// taxonomies. Remove them from this transient document before extraction.
	recommendations := &html.Node{Type: html.ElementNode, Data: "section"}
	var separate func(*html.Node)
	separate = func(parent *html.Node) {
		for el := parent.FirstChild; el != nil; {
			next := el.NextSibling
			if el.Type == html.ElementNode {
				switch {
				case outsideCatalog(el), class(el, "preview"):
					parent.RemoveChild(el)
				case class(el, "related"), class(el, "related-videos"), class(el, "recommendations"),
					ref.AdapterID == Jable && class(el, "video-img-box"), ref.AdapterID == MissAV && class(el, "thumbnail"):
					parent.RemoveChild(el)
					if related != nil {
						recommendations.AppendChild(el)
					}
				default:
					separate(el)
					if el.Data == "aside" {
						parent.RemoveChild(el)
					}
				}
			}
			el = next
		}
	}
	separate(root)
	if recommendations.FirstChild != nil {
		// Only parse links already on this page. No additional requests, and no
		// recommendation player can become a source of the selected film.
		cards, _ := filmPage(listing{Query: Query{Source: ref.AdapterID}, root: recommendations, base: base})
		for _, card := range cards {
			if card.Ref != ref {
				*related = append(*related, card)
			}
			if len(*related) == 10 {
				break
			}
		}
	}
	return root, base, nil
}

// Detail reads only metadata for the selected reference and does not open video.
func (c *Client) Detail(ctx context.Context, ref online.Ref, locale string) (Film, error) {
	return web.Request(ctx, c.Client, ref.AdapterID, func(ctx context.Context, _ uint64) (Film, error) {
		raw := c.PageURL(ref, locale)
		f := Film{Item: online.Item{Ref: ref}, PageURL: online.NewLink(raw)}
		root, base, err := c.detailPage(ctx, ref, raw, &f.Related)
		if err != nil {
			return Film{}, err
		}
		metadata(&f, root, base, true)
		if f.Title == "" {
			return Film{}, ErrLayout
		}
		return f, nil
	})
}

// ResolvePlayback re-reads the selected page and accepts only public, direct
// HTML video sources. It never processes player scripts, embeds, credentials,
// keys or protected media. A website-only player is a normal outcome.
func (c *Client) ResolvePlayback(ctx context.Context, req online.PlaybackRequest) ([]online.Stream, error) {
	ref := req.Item
	return web.Request(ctx, c.Client, ref.AdapterID, func(ctx context.Context, _ uint64) ([]online.Stream, error) {
		root, base, err := c.detailPage(ctx, ref, c.PageURL(ref, req.Locale), nil)
		if err != nil {
			return nil, err
		}
		return c.DirectStreams(ref.AdapterID, root, base)
	})
}
