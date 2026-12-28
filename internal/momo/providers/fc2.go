package providers

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"
	"golang.org/x/net/html"
)

const (
	fc2DBOrigin  = "https://fc2ppv-db.com"
	javtenOrigin = "https://javten.com"
)

var (
	javtenWork = regexp.MustCompile(`^/(?:(?:tw|en|ko)/)?video/[0-9]+/id([0-9]+)/[^/]*$`)
	fc2Heading = regexp.MustCompile(`(?i)^\[?FC2-PPV-([0-9]+)\]?\s*`)
)

// mergeFC2Member fills missing fields while preserving the first credible value in source order.
func mergeFC2Member(dst *Candidate, src Candidate) bool {
	if dst.ExternalID == "" {
		dst.ExternalID = src.ExternalID
	}
	if dst.Title == "" {
		dst.Title = src.Title
		dst.Confidence = src.Confidence
	}
	if dst.ReleaseDate == "" {
		dst.ReleaseDate = src.ReleaseDate
	}
	if dst.Synopsis == "" {
		dst.Synopsis = src.Synopsis
	}
	if dst.CoverURL == "" {
		dst.CoverURL = src.CoverURL
	}
	if dst.Series == "" {
		dst.Series = src.Series
	}
	if len(dst.Tags) == 0 {
		dst.Tags = src.Tags
	}
	if len(dst.Performers) == 0 {
		dst.Performers = src.Performers
	}
	return dst.Title == "" || dst.ReleaseDate == "" || len(dst.Tags) == 0 || len(dst.Performers) == 0
}

// needsMoreMetadata keeps interrupted FC2 lookups pending only for missing, unlocked fields.
// Other namespaces retain the shared engine's first-match policy.
func needsMoreMetadata(_ FetchOptions, current map[string]string, locked map[string]bool, candidates []Candidate) bool {
	if len(candidates) == 0 {
		return true
	}
	if !slices.ContainsFunc(candidates, func(c Candidate) bool {
		return c.ProviderID == "fc2" || c.ProviderID == "general" && strings.HasPrefix(c.ExternalID, "FC2-PPV-")
	}) {
		return false
	}
	for _, field := range []string{"title", "release_date", "tags", "performers"} {
		if !locked[field] && current[field] == "" && !slices.ContainsFunc(candidates, func(c Candidate) bool { return c.FieldMap()[field] != "" }) {
			return true
		}
	}
	return false
}

// fc2Metadata handles the two catalogs requiring positive evidence of an article number.
type fc2Metadata struct {
	*StructuredHTMLProvider
}

// fc2Source builds a site-specific FC2 lookup using the engine's transport.
func fc2Source(id string, cli *http.Client, lim *HostRateLimiter, headers func() map[string]string) *fc2Metadata {
	return &fc2Metadata{&StructuredHTMLProvider{ProviderID: id, Ver: "2", Client: cli, Limiter: lim, HeaderFn: headers, Namespaces: map[string]bool{avidentity.NamespaceFC2: true}}}
}

// Lookup follows at most one same-origin JAVten result and verifies the work itself.
func (p *fc2Metadata) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	id := FC2NumericID(q.Code)
	if id == "" {
		return Candidate{}, ErrNamespaceSkip
	}
	get := func(target string) (*html.Node, error) {
		var headers map[string]string
		if p.HeaderFn != nil {
			headers = p.HeaderFn()
		}
		raw, err := DoMetadataGET(ctx, p.Client, p.Limiter, target, headers)
		if err != nil {
			return nil, err
		}
		body := string(raw)
		if IsChallengePage(body) {
			return nil, &ChallengeError{SiteID: p.ID(), URL: target, Status: http.StatusOK, IsChallenge: true}
		}
		return html.Parse(strings.NewReader(body))
	}
	var doc *html.Node
	var err error
	if p.ID() == "javten" {
		doc, err = get(javtenOrigin + "/search?kw=" + id)
		if err != nil {
			return Candidate{}, err
		}
		// A single result can redirect directly to the detail page.
		if fc2WorkTitle(doc, true) == "" {
			var target string
			for a := range doc.Descendants() {
				if a.Data != "a" {
					continue
				}
				u, e := url.Parse(fc2Attr(a, "href"))
				if e != nil || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.Scheme != "" && u.Scheme != "https" || u.Host != "" && u.Host != "javten.com" {
					continue
				}
				m := javtenWork.FindStringSubmatch(u.Path)
				if len(m) == 2 && m[1] == id && !strings.HasSuffix(u.Path, "/..") && !strings.HasSuffix(u.Path, "/.") {
					target = javtenOrigin + u.EscapedPath()
					break
				}
			}
			if target == "" {
				return Candidate{}, ErrNotFound
			}
			doc, err = get(target)
		}
	} else {
		doc, err = get(fc2DBOrigin + "/ja/videos/" + id)
	}
	if err != nil {
		return Candidate{}, err
	}
	title := fc2WorkTitle(doc, p.ID() == "javten")
	m := fc2Heading.FindStringSubmatch(title)
	if len(m) != 2 || m[1] != id {
		return Candidate{}, ErrNotFound
	}
	c := Candidate{ExternalID: id, ProviderID: p.ID(), Confidence: 0.84, Title: strings.TrimSpace(title[len(m[0]):])}
	if c.Title == "" {
		return Candidate{}, ErrLayoutChanged
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if p.ID() == "javten" {
			switch n.Data {
			case "h1":
				if slices.Contains(strings.Fields(fc2Attr(n, "class")), "fc2-id") {
					num := fc2Heading.FindStringSubmatch(fc2Text(n))
					if len(num) != 2 || num[1] != id {
						return Candidate{}, ErrNotFound
					}
				}
			case "meta":
				value := fc2Attr(n, "content")
				switch fc2Attr(n, "property") {
				case "videos:published_time":
					if len(value) >= 10 {
						if d, e := time.Parse(time.DateOnly, value[:10]); e == nil {
							c.ReleaseDate = d.Format(time.DateOnly)
						}
					}
				case "og:image":
					if strings.HasPrefix(value, "https://") {
						c.CoverURL = value
					}
				}
			case "a":
				if slices.Contains(strings.Fields(fc2Attr(n, "class")), "badge") && strings.Contains(fc2Attr(n, "href"), "/tag/") {
					if tag := fc2Text(n); tag != "" && !slices.Contains(c.Tags, tag) {
						c.Tags = append(c.Tags, tag)
					}
				}
			}
			continue
		}
		if n.Data != "p" && n.Data != "span" {
			continue
		}
		switch label := fc2Text(n); label {
		case "販売日":
			for sib := n.NextSibling; sib != nil; sib = sib.NextSibling {
				if sib.Type != html.ElementNode {
					continue
				}
				if sib.Data == "p" {
					if d, e := time.Parse("2006年1月2日", fc2Text(sib)); e == nil {
						c.ReleaseDate = d.Format(time.DateOnly)
					}
				}
				break
			}
		case "出演女優", "タグ":
			if n.Parent == nil || n.Parent.Parent == nil || n.Parent.Parent.Data != "div" {
				continue
			}
			for link := range n.Parent.Parent.Descendants() {
				if link.Data != "a" {
					continue
				}
				value := fc2Text(link)
				if label == "タグ" {
					if value != "" && !slices.Contains(c.Tags, value) {
						c.Tags = append(c.Tags, value)
					}
					continue
				}
				if !strings.Contains(fc2Attr(link, "href"), "/actresses/") {
					continue
				}
				for img := range link.Descendants() {
					if img.Data == "img" && fc2Attr(img, "alt") != "" {
						value = fc2Attr(img, "alt")
						break
					}
				}
				if value != "" && value != "情報なし" && !slices.Contains(c.Performers, value) {
					c.Performers = append(c.Performers, value)
				}
			}
		}
	}
	return c, nil
}

// fc2WorkTitle reads only a site-owned work heading, never a related card.
func fc2WorkTitle(doc *html.Node, javten bool) string {
	for n := range doc.Descendants() {
		if javten && n.Data == "meta" && fc2Attr(n, "property") == "og:title" {
			if t := fc2Attr(n, "content"); fc2Heading.MatchString(t) {
				return t
			}
		}
		if !javten && n.Type == html.ElementNode && n.Data == "h1" {
			return fc2Text(n)
		}
	}
	return ""
}

// fc2Attr returns a trimmed attribute from a parsed catalog element.
func fc2Attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

// fc2Text joins a field's text across inline elements.
func fc2Text(n *html.Node) string {
	var text strings.Builder
	for part := range n.Descendants() {
		if part.Type == html.TextNode {
			text.WriteString(part.Data)
		}
	}
	return strings.TrimSpace(text.String())
}
