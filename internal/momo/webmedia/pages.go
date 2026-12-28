package webmedia

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"golang.org/x/net/html"
)

// request scopes a page read and result to one opt-in and one caller context.
// An older completion cannot replace the status of a newer operation.
func request[T any](ctx context.Context, c *Client, source string, load func(context.Context, uint64) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if Name(source) == "" {
		return zero, online.ErrUnsupported
	}
	c.mu.Lock()
	s := c.sites[source]
	if s == nil || !s.Enabled {
		c.mu.Unlock()
		return zero, ErrDisabled
	}
	s.sequence++
	seq := s.sequence
	c.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	value, err := load(context.WithValue(ctx, sessionKey{}, s), s.generation)
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if c.sites[source] != s {
		return zero, context.Canceled
	}
	if seq == s.sequence && err != online.ErrInvalid && err != online.ErrUnsupported {
		s.Checked = c.now()
		s.Err = err
		if challenge, ok := err.(*pageChallenge); ok {
			s.Err = challenge.reason
		}
	}
	if err != nil {
		return zero, err
	}
	return value, nil
}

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
	channel := online.Channel{Ref: online.Ref{AdapterID: q.Source, ItemID: q.Channel}, Sorts: cap.Sorts, Categories: q.Channel == "categories"}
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
	return request(ctx, c, q.Source, func(ctx context.Context, generation uint64) (online.Page[T], error) {
		var result online.Page[T]
		cursor := q.Cursor
		q.Cursor = ""
		// Continuing a rolling date range after midnight must keep the window
		// of the first page. A fresh request always uses today's calendar date.
		day := ""
		if q.Range != "" && q.Range != "month" {
			day = c.now().Format(time.DateOnly)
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
		root, base, err := c.document(ctx, q.Source, u.String())
		if err != nil {
			return result, err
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

// route constructs a fixed site path. Neither query parameters nor cursors can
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
			u.Path = "/en/"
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

// nextPage accepts only an adjacent canonical page, never a raw next URL.
func nextPage(root *html.Node, base *url.URL, q Query, n int) bool {
	expected, err := route(q, n)
	if err != nil {
		return false
	}
	for node := range root.Descendants() {
		if node.Data != "a" && node.Data != "link" {
			continue
		}
		u := resolve(base, attr(node, "href"))
		if allowed(q.Source, u, page) && strings.TrimRight(u.Path, "/") == strings.TrimRight(expected.Path, "/") && u.Query().Encode() == expected.RawQuery {
			return true
		}
	}
	return false
}

// resolve joins a site-relative link without trusting its result.
func resolve(base *url.URL, raw string) *url.URL {
	if raw == "" || len(raw) > 8192 {
		return nil
	}
	u, err := base.Parse(raw)
	if err != nil {
		return nil
	}
	return u
}

// attr returns the first nonempty attribute in preference order.
func attr(node *html.Node, keys ...string) string {
	for _, key := range keys {
		for _, a := range node.Attr {
			if a.Key == key && a.Val != "" {
				return strings.TrimSpace(a.Val)
			}
		}
	}
	return ""
}

// class checks a full class token to avoid unrelated styling matches.
func class(node *html.Node, key string) bool {
	return slices.Contains(strings.Fields(attr(node, "class")), key)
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
