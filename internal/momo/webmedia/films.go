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
	"golang.org/x/net/html"
)

var (
	slug     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,159}$`)
	clock    = regexp.MustCompile(`^([0-9]{1,3}:)?[0-9]{1,2}:[0-5][0-9]$`)
	calendar = regexp.MustCompile(`\b\d{4}[-/]\d{2}[-/]\d{2}`)
)

// PageURL builds the public fallback from a site-scoped reference, without
// preserving redirect URLs, session tokens or playback query strings.
func PageURL(ref online.Ref) string {
	if !slug.MatchString(ref.ItemID) {
		return ""
	}
	switch ref.AdapterID {
	case MissAV:
		if !strings.ContainsAny(ref.ItemID, "0123456789") {
			return ""
		}
		return Website(MissAV) + "en/" + ref.ItemID
	case Jable:
		return Website(Jable) + "videos/" + ref.ItemID + "/"
	}
	return ""
}

// filmRef accepts only an actual card path on the selected domain.
func filmRef(source string, u *url.URL) online.Ref {
	if !allowed(source, u, page) {
		return online.Ref{}
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || source == MissAV && parts[0] != "en" || source == Jable && parts[0] != "videos" {
		return online.Ref{}
	}
	r := online.Ref{AdapterID: source, ItemID: parts[1]}
	if PageURL(r) == "" {
		return online.Ref{}
	}
	return r
}

// terms reads only same-site taxonomy links and preserves distinct kinds.
func terms(root *html.Node, base *url.URL, source, kind string) []Term {
	var result []Term
	seen := map[string]bool{}
	kinds := CapabilitiesFor(source).Kinds
	for el := range root.Descendants() {
		if el.Data != "a" {
			continue
		}
		u := resolve(base, attr(el, "href"))
		if !allowed(source, u, page) {
			continue
		}
		p := strings.Trim(u.Path, "/")
		if source == MissAV {
			p = strings.TrimPrefix(p, "en/")
		}
		dir, id, _ := strings.Cut(p, "/")
		if !segment(id) || seen[p] {
			continue
		}
		for _, k := range kinds {
			if kind != "" && k != kind || directory(source, k) != dir {
				continue
			}
			label := cmp.Or(attr(el, "title"), text(el))
			if label == "" {
				for child := range el.Descendants() {
					if child.Data == "img" {
						label = attr(child, "alt", "title")
						break
					}
				}
			}
			if label != "" && len(label) <= 512 {
				result = append(result, Term{Ref: online.Ref{AdapterID: source, ItemID: id}, Kind: k, Name: label})
				seen[p] = true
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
	if u := resolve(base, raw); allowed(source, u, cover) {
		return online.NewLink(u.String())
	}
	return online.Link{}
}

// metadata reads common HTML and Open Graph fields. Only explicit release
// labels identify release dates. Upload and publication times stay separate.
func metadata(f *Film, root *html.Node, base *url.URL, detail bool) {
	source := f.Ref.AdapterID
	var heading, alt, linked string
	for el := range root.Descendants() {
		if el.Type != html.ElementNode {
			continue
		}
		switch el.Data {
		case "a":
			if filmRef(source, resolve(base, attr(el, "href"))) == f.Ref {
				label := cmp.Or(attr(el, "title"), text(el))
				if label != "" && duration(label) == 0 {
					linked = label
				}
			}
		case "h1", "h2", "h3", "h4", "h5", "h6":
			if heading == "" && (!detail || el.Data == "h1" || el.Data == "h4" || class(el, "video-title")) {
				heading = text(el)
			}
		case "img":
			if !detail && f.Cover.Raw() == "" {
				f.Cover = imageLink(source, base, attr(el, "data-src", "data-original", "src"))
				alt = attr(el, "alt")
			}
		case "video":
			if f.Cover.Raw() == "" {
				f.Cover = imageLink(source, base, attr(el, "poster"))
			}
		case "meta":
			content := attr(el, "content")
			switch attr(el, "property", "name", "itemprop") {
			case "og:title":
				f.Title = content
			case "og:description", "description":
				f.Summary = content
			case "og:image", "thumbnailUrl":
				f.Cover = imageLink(source, base, content)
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
		if value := attr(el, "data-release-date"); value != "" {
			f.Released = date(value)
		}
		if value := attr(el, "data-added", "data-upload-date"); value != "" {
			f.Added = date(value)
		}
		if el.Data == "time" || class(el, "release-date") || class(el, "upload-date") {
			d := date(cmp.Or(attr(el, "datetime"), text(el)))
			if !d.IsZero() {
				if class(el, "release-date") || attr(el, "itemprop") == "releaseDate" {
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
	f.Title = cmp.Or(f.Title, heading, linked, alt)
	f.Code = avidentity.ParseCode(f.Title).Code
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
	for el, depth := anchor.Parent, 0; el != nil && depth < 6; el, depth = el.Parent, depth+1 {
		if el.Data == "article" || class(el, "video-img-box") || class(el, "thumbnail") || class(el, "video-card") || class(el, "group") && class(el, "relative") {
			return el
		}
		if class(el, "grid") || el.Data == "body" {
			break
		}
	}
	return anchor
}

// filmPage extracts display metadata only. Video source URLs are resolved later.
func filmPage(p listing) ([]Film, error) {
	var items []Film
	seen := map[online.Ref]bool{}
	for el := range p.root.Descendants() {
		if el.Data != "a" {
			continue
		}
		ref := filmRef(p.Source, resolve(p.base, attr(el, "href")))
		if ref.ItemID == "" || seen[ref] {
			continue
		}
		f := Film{Item: online.Item{Ref: ref}, PageURL: online.NewLink(PageURL(ref))}
		card := cardRoot(el)
		metadata(&f, card, p.base, false)
		if card == el {
			f.Title = cmp.Or(attr(el, "title"), f.Title, text(el))
			f.Code = avidentity.ParseCode(f.Title).Code
		}
		if f.Title == "" || len(f.Title) > 4096 || duration(f.Title) > 0 {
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
func (c *Client) detailPage(ctx context.Context, ref online.Ref, related *[]Film) (*html.Node, *url.URL, error) {
	raw := PageURL(ref)
	if raw == "" {
		return nil, nil, online.ErrInvalid
	}
	root, base, err := c.document(ctx, ref.AdapterID, raw)
	if err != nil {
		return nil, nil, err
	}
	if filmRef(ref.AdapterID, base) != ref {
		return nil, nil, online.ErrNotFound
	}
	for el := range root.Descendants() {
		if el.Data == "link" && attr(el, "rel") == "canonical" && filmRef(ref.AdapterID, resolve(base, attr(el, "href"))) != ref {
			return nil, nil, online.ErrNotFound
		}
		if el.Data == "form" && strings.Contains(attr(el, "action"), "/login") && class(el, "login-required") {
			return nil, nil, online.ErrUnauthorized
		}
	}
	// Related cards often contain their own preview players, durations and
	// taxonomies. Remove them from this transient document before extraction.
	var unrelated []*html.Node
	var recommendations *html.Node
	for el := range root.Descendants() {
		if el.Type != html.ElementNode {
			continue
		}
		isRelated := class(el, "related") || class(el, "related-videos") || class(el, "recommendations")
		if isRelated && related != nil && recommendations == nil {
			recommendations = el
		}
		if el.Data == "nav" || el.Data == "aside" || el.Data == "footer" || el.Data == "template" || isRelated || class(el, "preview") || class(el, "video-img-box") || class(el, "thumbnail") || class(el, "comments") || class(el, "advertisement") {
			unrelated = append(unrelated, el)
		}
	}
	if recommendations != nil {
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
	for _, node := range unrelated {
		node.Parent.RemoveChild(node)
	}
	return root, base, nil
}

// Detail reads only metadata for the selected reference and does not open video.
func (c *Client) Detail(ctx context.Context, ref online.Ref) (Film, error) {
	return request(ctx, c, ref.AdapterID, func(ctx context.Context, _ uint64) (Film, error) {
		f := Film{Item: online.Item{Ref: ref}, PageURL: online.NewLink(PageURL(ref))}
		root, base, err := c.detailPage(ctx, ref, &f.Related)
		if err != nil {
			return Film{}, err
		}
		metadata(&f, root, base, true)
		if f.Title == "" || len(f.Title) > 4096 {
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
	return request(ctx, c, ref.AdapterID, func(ctx context.Context, _ uint64) ([]online.Stream, error) {
		root, base, err := c.detailPage(ctx, ref, nil)
		if err != nil {
			return nil, err
		}
		var streams []online.Stream
		seen := map[string]bool{}
		expired := false
		var player *html.Node
		for el := range root.Descendants() {
			if el.Data != "video" && !(el.Data == "source" && el.Parent != nil && el.Parent.Data == "video") {
				continue
			}
			video := el
			if el.Data == "source" {
				video = el.Parent
			}
			if player != nil && player != video {
				return nil, ErrWebsite
			}
			player = video
			if attr(el, "data-drm") != "" || attr(video, "data-drm") != "" || strings.HasPrefix(attr(el, "type"), "audio/") {
				continue
			}
			u := resolve(base, attr(el, "src"))
			if !allowed(ref.AdapterID, u, stream) || seen[u.String()] {
				continue
			}
			choice := online.Stream{Format: online.Progressive, URL: online.NewLink(u.String())}
			if strings.HasSuffix(u.Path, ".m3u8") {
				choice.Format = online.HLS
			} else if !strings.HasSuffix(u.Path, ".mp4") && !strings.HasSuffix(u.Path, ".webm") {
				continue
			}
			if label := resolution.FindString(attr(el, "label", "data-quality")); label != "" {
				choice.Label = label
			}
			if epoch, err := strconv.ParseInt(cmp.Or(u.Query().Get("expires"), u.Query().Get("exp")), 10, 64); err == nil {
				choice.ExpiresAt = time.Unix(epoch, 0)
			}
			if err := choice.Validate(c.now()); err != nil {
				expired = expired || err == online.ErrExpired
				continue
			}
			streams = append(streams, choice)
			seen[u.String()] = true
			if len(streams) >= 12 {
				break
			}
		}
		if len(streams) == 0 {
			if expired {
				return nil, online.ErrExpired
			}
			return nil, ErrWebsite
		}
		return streams, nil
	})
}
