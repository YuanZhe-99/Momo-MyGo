package webmedia

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
	"golang.org/x/net/html"
)

// listing carries the parsed page and immutable request parameters to a decoder.
type listing struct {
	Query
	root   *html.Node
	base   *url.URL
	window online.BrowseQuery
}

// prepare distinguishes an explicit search from browsing and checks references
// against the current site before constructing any URL. Calendar labels on the
// page are compared at UTC midnight, independent of the viewer's time zone.
func (q *Query) prepare(day string) (online.BrowseQuery, error) {
	var window online.BrowseQuery
	cap := CapabilitiesFor(q.Source)
	if q.Text != "" || q.Channel == "search" {
		q.Text = strings.TrimSpace(q.Text)
		if q.Channel != "" && q.Channel != "search" || (online.Query{Text: q.Text}).Validate() != nil {
			return window, online.ErrInvalid
		}
		q.Channel = "search"
	} else if q.Channel == "" {
		q.Channel = cap.Channels[0]
	} else if !slices.Contains(cap.Channels, q.Channel) {
		return window, online.ErrUnsupported
	}
	channel := online.Channel{Ref: online.Ref{AdapterID: q.Source, ItemID: q.Channel}, Sorts: q.Sorts(), Categories: q.Channel == "categories"}
	switch q.Channel {
	case "released":
		channel.Date = online.ReleaseDate
	case "added", "search":
		channel.Date = online.AdditionDate
	case "latest":
		channel.Date = online.PublicationDate
	}
	window.Channel, window.Category, window.Sort = channel.Ref, q.Term.Ref, q.Sort
	if q.MinDuration < 0 || q.MaxDuration < 0 || q.MaxDuration > 0 && q.MaxDuration < q.MinDuration || len(q.Filters) > 16 {
		return window, online.ErrInvalid
	}
	for _, term := range q.Filters {
		if term.Ref.Validate(q.Source) != nil || directory(q.Source, term.Kind) == "" || !segment(term.Ref.ItemID) {
			return window, online.ErrInvalid
		}
	}
	if q.Range != "" {
		if q.Channel == "popular" && q.Source == MissAV {
			if !slices.Contains([]string{"day", "7d", "30d"}, q.Range) {
				return window, online.ErrUnsupported
			}
			return window, window.Validate(channel)
		}
		if !slices.Contains(cap.Ranges, q.Range) {
			return window, online.ErrUnsupported
		}
		if q.Range == "month" {
			start, err := time.Parse("2006-01", q.Month)
			if err != nil {
				return window, online.ErrInvalid
			}
			window.From, window.Until = start, start.AddDate(0, 1, 0)
		} else {
			anchor, err := time.Parse(time.DateOnly, day)
			if err != nil {
				return window, online.ErrInvalid
			}
			days := map[string]int{"day": 1, "7d": 7, "30d": 30}[q.Range]
			window.Until = anchor.AddDate(0, 0, 1)
			window.From = window.Until.AddDate(0, 0, -days)
		}
	}
	return window, window.Validate(channel)
}

// readPage binds continuation to the source, session, operation and all filters.
// Only a next page advertised by this response can continue the result.
func readPage[T any](ctx context.Context, c *Client, q Query, parse func(listing) ([]T, error)) (online.Page[T], error) {
	return web.Request(ctx, c.Client, q.Source, func(ctx context.Context, generation uint64) (online.Page[T], error) {
		var result online.Page[T]
		cursor := q.Cursor
		q.Cursor = ""
		// Continuing a rolling date range after midnight must keep the window
		// of the first page. A fresh request always uses today's calendar date.
		day := ""
		if q.Channel != "popular" && q.Range != "" && q.Range != "month" {
			day = c.Now().Format(time.DateOnly)
			if cursor != "" {
				day, _, _ = strings.Cut(cursor, "/")
			}
		}
		window, err := q.prepare(day)
		if err != nil {
			return result, err
		}
		data, _ := json.Marshal(q)
		key := fmt.Sprintf("%s/%d-%x-", day, generation, sha256.Sum256(append(data, day...)))
		n := 1
		if cursor != "" {
			part, ok := strings.CutPrefix(cursor, key)
			var err error
			n, err = strconv.Atoi(part)
			if !ok || err != nil || n < 2 || n > 10000 {
				return result, online.ErrInvalid
			}
		}
		u, err := route(q, n)
		if err != nil {
			return result, err
		}
		if q.Channel == "categories" && q.Term.Ref.ItemID == "" {
			ctx = web.WithReadySelector(ctx, `:is(main, [role="main"], .site-content, .list-tags, .content-without-search) a[href*="/`+directory(q.Source, q.Term.Kind)+`/"]`)
		}
		root, base, err := c.Document(ctx, q.Source, c.PageAddress(q.Source, u))
		if err != nil {
			return result, err
		}
		if q.Source != Mag18 && (catalogPath(q.Source, u.Path) != catalogPath(q.Source, base.Path) || u.Query().Get("sort") != "" && !slices.Equal(base.Query()["sort"], u.Query()["sort"]) || n > 1 && !slices.Equal(base.Query()["page"], u.Query()["page"])) {
			return result, ErrLayout
		}
		result.Items, err = parse(listing{q, root, base, window})
		if err != nil {
			return result, err
		}
		if n < 10000 && nextPage(root, base, q, n+1) {
			result.NextCursor = key + strconv.Itoa(n+1)
		}
		return result, nil
	})
}

// directory maps app taxonomy kinds to this site's directory names.
func directory(source, kind string) string {
	if source == MissAV {
		return map[string]string{"genre": "genres", "actor": "actresses", "studio": "makers", "series": "series"}[kind]
	}
	if source == Jable {
		return map[string]string{"genre": "categories", "tag": "tags", "actor": "models"}[kind]
	}
	return ""
}

// segment rejects path syntax, encoded separators and invisible control characters.
func segment(s string) bool {
	return s != "" && len(s) <= 400 && utf8.ValidString(s) && s != "." && s != ".." && !strings.ContainsAny(s, "/\\%?#") && strings.IndexFunc(s, unicode.IsControl) < 0
}

// missAVPrefix maps our four catalog languages to the site's language roots.
// Traditional Chinese is the unprefixed site, including behind a routing prefix.
func missAVPrefix(locale string) string {
	switch locale {
	case "zh-Hans":
		return "/cn/"
	case "zh-Hant":
		return "/"
	case "ja":
		return "/ja/"
	default:
		return "/en/"
	}
}

// route constructs the logical site path. Neither query parameters nor cursors can
// supply the target host, arbitrary paths, authorization data or redirects.
func route(q Query, n int) (*url.URL, error) {
	if q.Text != "" {
		if !utf8.ValidString(q.Text) || utf8.RuneCountInString(q.Text) > 100 || strings.IndexFunc(q.Text, unicode.IsControl) >= 0 || q.Source != Mag18 && !segment(q.Text) {
			return nil, online.ErrInvalid
		}
	}
	u, _ := url.Parse(Website(q.Source))
	params := url.Values{}
	if q.Source == Mag18 {
		if q.Term.Kind != "" || len(q.Filters) != 0 {
			return nil, online.ErrUnsupported
		}
		switch q.Channel {
		case "latest":
			u.Path = "/listing"
		case "search":
			u.Path = "/search"
			params.Set("q", q.Text)
		default:
			return nil, online.ErrUnsupported
		}
	} else {
		if q.Source == MissAV {
			u.Path = missAVPrefix(q.Locale)
		}
		switch q.Channel {
		case "discover":
		case "search":
			u.Path += "search/" + q.Text
		case "categories":
			dir := directory(q.Source, q.Term.Kind)
			if dir == "" {
				return nil, online.ErrUnsupported
			}
			u.Path += dir
			if q.Term.Ref.ItemID != "" {
				if !segment(q.Term.Ref.ItemID) {
					return nil, online.ErrInvalid
				}
				u.Path += "/" + q.Term.Ref.ItemID
			}
		default:
			if q.Source == MissAV {
				u.Path += map[string]string{"added": "new", "released": "release", "popular": "today-hot", "subtitles": "chinese-subtitle"}[q.Channel]
			} else {
				u.Path += map[string]string{"added": "latest-updates", "popular": "hot"}[q.Channel]
			}
		}
		if q.Source == Jable && u.Path != "/" {
			u.Path += "/"
		}
		if q.Source == MissAV {
			if q.Channel == "popular" {
				switch q.Range {
				case "7d":
					u.Path = missAVPrefix(q.Locale) + "weekly-hot"
				case "30d":
					u.Path = missAVPrefix(q.Locale) + "monthly-hot"
				}
			}
			switch q.Sort {
			case "popular":
				params.Set("sort", "views")
			case "today_views", "weekly_views", "monthly_views", "saved", "published_at", "released_at":
				params.Set("sort", q.Sort)
			}
		}
	}
	if n > 1 {
		if q.Source == Jable {
			u.Path += strconv.Itoa(n) + "/"
		} else {
			params.Set("page", strconv.Itoa(n))
		}
	}
	u.RawQuery = params.Encode()
	return u, nil
}

var missAVRoutePrefix = regexp.MustCompile(`^/dm[0-9]+(/|$)`)

// languageSegment recognizes only supported site prefixes, never a search term or a path suffix.
func languageSegment(part string) string {
	switch strings.ToLower(part) {
	case "en", "ja":
		return strings.ToLower(part)
	case "cn", "zh-cn", "zh-hans":
		return "zh-Hans"
	case "tw", "zh-tw", "zh-hant":
		return "zh-Hant"
	case "zh":
		return "zh"
	case "ko", "kr", "ko-kr", "vi", "th", "id", "ms", "de", "fr", "es", "pt", "ru", "it", "fil":
		return "other"
	}
	return ""
}

// logicalPath removes routing prefixes before a site's own language or item
// namespace. The prefix can vary from link to link within one response.
func logicalPath(source, raw string) string {
	if source != MissAV {
		return strings.TrimRight(raw, "/")
	}
	raw = missAVRoutePrefix.ReplaceAllString(raw, "/")
	parts := strings.Split(strings.Trim(raw, "/"), "/")
	for i, part := range parts {
		if languageSegment(part) != "" || part == "search" || part == "genres" || part == "actresses" || part == "makers" || part == "series" {
			return "/" + strings.Join(parts[i:], "/")
		}
	}
	return strings.TrimRight(raw, "/")
}

// routeLanguage reads only routing segments, so a search term or item slug cannot switch languages.
func routeLanguage(source, raw string) string {
	first, _, _ := strings.Cut(strings.Trim(logicalPath(source, raw), "/"), "/")
	if lang := languageSegment(first); lang != "" {
		return lang
	}
	if source == MissAV {
		return "zh-Hant"
	}
	return "zh"
}

// checkLanguage rejects a change in route language or an incompatible document declaration.
// Both Chinese scripts can use a generic zh declaration. The second site uses its default Chinese root.
func checkLanguage(source string, requested, actual *url.URL, language string) error {
	if source != MissAV && source != Jable {
		return nil
	}
	want := routeLanguage(source, requested.Path)
	if want == "other" || routeLanguage(source, actual.Path) != want {
		return ErrLanguage
	}
	for _, tag := range []string{language, actual.Query().Get("lang"), actual.Query().Get("language"), actual.Query().Get("locale")} {
		tag = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
		if tag == "" {
			continue
		}
		primary, _, _ := strings.Cut(tag, "-")
		if primary == "cn" || primary == "tw" {
			primary = "zh"
		}
		if primary != strings.ToLower(strings.SplitN(want, "-", 2)[0]) {
			return ErrLanguage
		}
		if want == "zh-Hans" && (strings.HasPrefix(tag, "zh-hant") || tag == "zh-tw" || tag == "zh-hk" || tag == "tw") || want == "zh-Hant" && (strings.HasPrefix(tag, "zh-hans") || tag == "zh-cn" || tag == "cn") {
			return ErrLanguage
		}
	}
	return nil
}

// catalogPath compares content identity across localized routes. The route cache
// keeps each language separate, so a redirect cannot change future requests.
func catalogPath(source, raw string) string {
	p := strings.Trim(logicalPath(source, raw), "/")
	if source == MissAV || source == Jable {
		lang, rest, _ := strings.Cut(p, "/")
		if languageSegment(lang) != "" {
			return rest
		}
	}
	return p
}

// nextPage accepts only an adjacent canonical page, never a raw next URL.
func nextPage(root *html.Node, base *url.URL, q Query, n int) bool {
	expected, err := route(q, n)
	if err != nil {
		return false
	}
links:
	for node := range root.Descendants() {
		if node.Data != "a" && node.Data != "link" || web.Attr(node, "hreflang") != "" || strings.EqualFold(web.Attr(node, "rel"), "alternate") || node.Data == "link" && !strings.EqualFold(web.Attr(node, "rel"), "next") {
			continue
		}
		for parent := node; parent != nil; parent = parent.Parent {
			if inactiveLink(parent) {
				continue links
			}
		}
		u := web.Resolve(base, web.Attr(node, "href"))
		if !sites[q.Source].Allows(base.Host, u, web.Page) || catalogPath(q.Source, u.Path) != catalogPath(q.Source, expected.Path) {
			continue
		}
		values, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			continue
		}
		if q.Source == MissAV && q.Channel == "popular" && expected.Query().Get("sort") == "" && len(values["sort"]) == 1 {
			chart := map[string]string{"": "today_views", "day": "today_views", "7d": "weekly_views", "30d": "monthly_views"}[q.Range]
			if values.Get("sort") == chart {
				values.Del("sort")
			}
		}
		if values.Encode() == expected.RawQuery {
			return true
		}
	}
	return false
}

// class checks a full class token to avoid unrelated styling matches.
func class(node *html.Node, key string) bool {
	return slices.Contains(strings.Fields(web.Attr(node, "class")), key)
}

// text collects displayable content and never evaluates page scripts or styles.
func text(node *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if b.Len() > 4096 {
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		if n.Data == "script" || n.Data == "style" || n.Data == "template" || n.Data == "noscript" {
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return strings.Join(strings.Fields(b.String()), " ")
}

// emptyPage distinguishes a site's explicit empty state from changed markup.
func emptyPage(root *html.Node) bool {
	for node := range root.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		if class(node, "no-results") || class(node, "empty-content") || class(node, "no-data") {
			return true
		}
		if node.Data == "p" || node.Data == "td" || node.Data == "h3" {
			label := strings.ToLower(text(node))
			for _, s := range []string{"no results", "no videos found", "no matching", "nothing found", "未能找到", "没有找到", "没有搜到", "未找到", "没有相关", "找不到", "沒有找到", "暂无数据"} {
				if strings.Contains(label, s) {
					return true
				}
			}
		}
	}
	return false
}
