package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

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

// supplement fills gaps in source order. Higher-priority evidence stays attached to the work.
func supplement(dst *Candidate, src Candidate) {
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
}

// mergeGeneralMember looks for missing identifying fields and keeps a logo with its own studio.
func mergeGeneralMember(dst *Candidate, src Candidate) bool {
	supplement(dst, src)
	if dst.Studio == "" {
		dst.Studio = src.Studio
	}
	if dst.StudioLogoURL == "" && dst.Studio != "" && strings.EqualFold(dst.Studio, src.Studio) {
		dst.StudioLogoURL = src.StudioLogoURL
	}
	return dst.Title == "" || dst.ReleaseDate == "" || dst.Studio == "" || len(dst.Performers) == 0
}

// mergeFC2Member excludes seller identities while filling gaps from specialized sites.
func mergeFC2Member(dst *Candidate, src Candidate) bool {
	supplement(dst, src)
	return dst.Title == "" || dst.ReleaseDate == "" || len(dst.Tags) == 0 || len(dst.Performers) == 0
}

// needsMoreMetadata keeps interrupted lookups pending for missing, unlocked identifying fields.
func needsMoreMetadata(opts FetchOptions, current map[string]string, locked map[string]bool, candidates []Candidate) bool {
	if len(candidates) == 0 {
		return true
	}
	fields := []string{"title", "release_date", "performers"}
	if slices.ContainsFunc(candidates, func(c Candidate) bool {
		return c.ProviderID == "fc2" || c.ProviderID == "general" && strings.HasPrefix(c.ExternalID, "FC2-PPV-")
	}) {
		fields = append(fields, "tags")
	} else {
		fields = append(fields, "studio")
	}
	for _, field := range fields {
		if !locked[field] && (current[field] == "" || opts.Mode == ModeFullRefresh) && !slices.ContainsFunc(candidates, func(c Candidate) bool {
			return (field != "performers" || c.ProviderID != "people") && c.FieldMap()[field] != ""
		}) {
			return true
		}
	}
	return false
}

// fc2Metadata handles catalogs requiring positive evidence of an article number.
type fc2Metadata struct {
	*StructuredHTMLProvider
}

// fc2Source builds a site-specific FC2 lookup using the engine's transport.
func fc2Source(id string, cli *http.Client, lim *HostRateLimiter, headers func() map[string]string) *fc2Metadata {
	return &fc2Metadata{&StructuredHTMLProvider{ProviderID: id, Ver: "2", Client: cli, Limiter: lim, HeaderFn: headers, Namespaces: map[string]bool{avidentity.NamespaceFC2: true}}}
}

// Lookup follows at most one same-origin JAVten result and verifies the work itself.
func (p *fc2Metadata) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	return p.LookupVerified(ctx, q, "")
}

// javtenDetail accepts only the requested article on a known detail route.
func javtenDetail(raw, id string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.Scheme != "" && u.Scheme != "https" || u.Host != "" && u.Host != "javten.com" {
		return ""
	}
	m := javtenWork.FindStringSubmatch(u.Path)
	if len(m) != 2 || m[1] != id || strings.HasSuffix(u.Path, "/..") || strings.HasSuffix(u.Path, "/.") {
		return ""
	}
	return javtenOrigin + u.EscapedPath()
}

// LookupVerified reuses a checked JAVten detail only for the same numeric article ID.
func (p *fc2Metadata) LookupVerified(ctx context.Context, q LookupQuery, verified string) (Candidate, error) {
	id := FC2NumericID(q.Code)
	if id == "" {
		return Candidate{}, ErrNamespaceSkip
	}
	get := func(target string) (*html.Node, error) {
		var headers map[string]string
		if p.HeaderFn != nil {
			headers = p.HeaderFn()
		}
		var raw []byte
		var err error
		if p.ID() == "javten" {
			var final string
			raw, final, err = DoMetadataDetail(ctx, p.Client, p.Limiter, target, headers)
			if err == nil && final != "" && final != target && javtenDetail(final, id) == "" {
				return nil, &ChallengeError{SiteID: p.ID(), URL: target, IsChallenge: true}
			}
		} else {
			raw, err = DoMetadataPage(ctx, p.Client, p.Limiter, target, headers)
		}
		if err != nil {
			return nil, err
		}
		return catalogDocument(string(raw), p.ID(), target)
	}
	var doc *html.Node
	var err error
	if p.ID() == "fc2cmadb" {
		doc, err = get("https://fc2cmadb.com/articles/" + id)
		if err != nil {
			return Candidate{}, err
		}
		return articleCandidate(doc, id)
	} else if p.ID() == "javten" {
		target := javtenDetail(verified, id)
		search := target == "" || target != verified
		if search {
			target = javtenOrigin + "/search?kw=" + id
		}
		doc, err = get(target)
		if err != nil {
			return Candidate{}, err
		}
		// A single result can redirect directly to the detail page.
		if search && fc2WorkTitle(doc, true) == "" {
			target = ""
			for a := range doc.Descendants() {
				if a.Data != "a" {
					continue
				}
				if target = javtenDetail(fc2Attr(a, "href"), id); target != "" {
					break
				}
			}
			if target == "" {
				return Candidate{}, ErrLayoutChanged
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
	if title == "" {
		return Candidate{}, ErrLayoutChanged
	}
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
					c.ReleaseDate = catalogDate(value)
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
					c.ReleaseDate = catalogDate(fc2Text(sib))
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
	c.Performers = catalogNames(c.Performers)
	c.Tags = catalogNames(c.Tags)
	return c, nil
}

// articleCandidate accepts only the numbered article and its explicit cast from the returned page.
// Writer, comments, aliases and delayed data unavailable in the page cannot supply a person.
func articleCandidate(doc *html.Node, id string) (Candidate, error) {
	for n := range doc.Descendants() {
		if n.Data != "script" || fc2Attr(n, "type") != "application/json" || n.FirstChild == nil {
			continue
		}
		var page struct {
			Component string `json:"component"`
			Props     struct {
				Article struct {
					ID    json.Number `json:"video_id"`
					Title string      `json:"title"`
					Date  string      `json:"release_date"`
					Image string      `json:"image_url"`
					Tags  []struct {
						Name string `json:"name"`
					} `json:"tags"`
				} `json:"article"`
				Cast []struct {
					Name string `json:"name"`
				} `json:"actresses"`
			} `json:"props"`
		}
		if json.Unmarshal([]byte(n.FirstChild.Data), &page) != nil || page.Component != "Articles/Show" {
			continue
		}
		item := page.Props.Article
		if item.ID == "" || strings.TrimSpace(item.Title) == "" {
			return Candidate{}, ErrLayoutChanged
		}
		if item.ID.String() != id {
			return Candidate{}, ErrNotFound
		}
		c := Candidate{ProviderID: "fc2cmadb", ExternalID: id, Title: strings.TrimSpace(item.Title), Confidence: 0.85}
		c.ReleaseDate = catalogDate(item.Date)
		if u, err := url.Parse(item.Image); err == nil && u.Scheme == "https" && u.User == nil && u.Hostname() == u.Host && strings.HasSuffix(u.Host, ".fc2.com") && u.RawQuery == "" && u.Fragment == "" {
			c.CoverURL = u.String()
		}
		for _, tag := range item.Tags {
			if name := strings.TrimSpace(tag.Name); name != "" && !slices.Contains(c.Tags, name) {
				c.Tags = append(c.Tags, name)
			}
		}
		for _, person := range page.Props.Cast {
			if name := strings.TrimSpace(person.Name); name != "" && !slices.Contains(c.Performers, name) {
				c.Performers = append(c.Performers, name)
			}
		}
		c.Performers = catalogNames(c.Performers)
		c.Tags = catalogNames(c.Tags)
		return c, nil
	}
	return Candidate{}, ErrLayoutChanged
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
