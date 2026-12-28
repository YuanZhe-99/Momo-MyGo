package webmedia

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
)

var (
	resourceID = regexp.MustCompile(`^![A-Za-z0-9_-]{1,48}$`)
	fileSize   = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*([kmgtp]?)i?b$`)
	resolution = regexp.MustCompile(`(?i)\b(2160p|1080p|720p|480p|4k|8k)\b`)
	btih       = regexp.MustCompile(`(?i)^urn:btih:(?:[a-f0-9]{40}|[a-z2-7]{32})$`)
)

// sizeBytes preserves an absent size separately from a measured zero.
func sizeBytes(label string) *int64 {
	m := fileSize.FindStringSubmatch(strings.TrimSpace(label))
	if m == nil {
		return nil
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	if m[2] != "" {
		n *= float64(int64(1) << (10 * (1 + strings.Index("kmgtp", strings.ToLower(m[2])))))
	}
	if n >= 1<<63 {
		return nil
	}
	v := int64(n)
	return &v
}

// count parses only nonnegative, explicit integer measurements.
func count(label string) *int {
	n, err := strconv.Atoi(label)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

// candidateURI retains the public swarm identity alone. A website cannot add
// private trackers, alternate data sources, web seeds or client commands.
func candidateURI(raw string) online.Link {
	if len(raw) > 8192 {
		return online.Link{}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "magnet" || u.Host != "" || u.User != nil || u.Path != "" || u.Opaque != "" || u.Fragment != "" {
		return online.Link{}
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(params["xt"]) != 1 || !btih.MatchString(params.Get("xt")) {
		return online.Link{}
	}
	return online.NewLink("magnet:?xt=" + params.Get("xt"))
}

// resourcePage reads only the requested HTML table. Detail-only rows stay
// unresolved until the person selects one. No tracker requests are made.
func resourcePage(p listing) ([]Resource, error) {
	var items []Resource
	seen := map[string]bool{}
	for table := range p.root.Descendants() {
		if table.Data != "table" || !class(table, "file-list") {
			continue
		}
		for row := range table.Descendants() {
			if row.Data != "tr" {
				continue
			}
			r := Resource{Magnet: online.Magnet{Ref: online.Ref{AdapterID: Mag18}}}
			for el := range row.Descendants() {
				switch {
				case el.Data == "a":
					href := web.Attr(el, "href")
					if strings.HasPrefix(href, "magnet:") {
						r.URI = candidateURI(href)
						continue
					}
					u := web.Resolve(p.base, href)
					if !sites[Mag18].Allows(Name(Mag18), u, web.Page) {
						continue
					}
					id := strings.Trim(u.Path, "/")
					if resourceID.MatchString(id) && r.Ref.ItemID == "" {
						r.Ref.ItemID = id
						r.Title = text(el)
					}
				case class(el, "td-size"):
					r.SizeBytes = sizeBytes(text(el))
				case class(el, "seeders"):
					r.Seeders = count(text(el))
				case class(el, "leechers"):
					r.Leechers = count(text(el))
				case el.Data == "time":
					r.Published = date(web.Attr(el, "datetime"))
				}
			}
			if r.Title == "" || seen[r.Ref.ItemID] {
				continue
			}
			seen[r.Ref.ItemID] = true
			r.Code = avidentity.ParseCode(r.Title).Code
			r.Quality = resolution.FindString(r.Title)
			items = append(items, r)
			if len(items) >= 100 {
				break
			}
		}
		break
	}
	if len(items) == 0 && !emptyPage(p.root) {
		return nil, ErrLayout
	}
	slices.SortStableFunc(items, func(a, b Resource) int {
		switch p.Sort {
		case "size":
			return descending(a.SizeBytes, b.SizeBytes)
		case "seeders":
			return descending(a.Seeders, b.Seeders)
		case "published":
			return b.Published.Compare(a.Published)
		}
		return 0
	})
	return items, nil
}

// descending sorts known counts before unknown values.
func descending[T cmp.Ordered](a, b *T) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	return cmp.Compare(*b, *a)
}

// Resource resolves a single reviewed result via its public detail page. It
// rejects a changed identity or title instead of substituting a different file.
func (c *Client) Resource(ctx context.Context, r Resource) (Resource, error) {
	if r.Ref.Validate(Mag18) != nil || !resourceID.MatchString(r.Ref.ItemID) || r.Title == "" {
		return Resource{}, online.ErrInvalid
	}
	return web.Request(ctx, c.Client, Mag18, func(ctx context.Context, _ uint64) (Resource, error) {
		root, u, err := c.Document(ctx, Mag18, Website(Mag18)+r.Ref.ItemID)
		if err != nil {
			return Resource{}, err
		}
		if strings.Trim(u.Path, "/") != r.Ref.ItemID {
			return Resource{}, online.ErrNotFound
		}
		var title string
		r.URI = online.Link{}
		for el := range root.Descendants() {
			if class(el, "magnet-title") {
				title = text(el)
			}
			if !class(el, "magnet-box") {
				continue
			}
			for child := range el.Descendants() {
				raw := web.Attr(child, "value", "href")
				if !strings.HasPrefix(raw, "magnet:") {
					continue
				}
				link := candidateURI(raw)
				if link.Raw() == "" || r.URI.Raw() != "" && r.URI != link {
					return Resource{}, online.ErrUnsupported
				}
				r.URI = link
			}
		}
		if title == "" || r.URI.Raw() == "" {
			return Resource{}, ErrLayout
		}
		if title != r.Title {
			return Resource{}, online.ErrNotFound
		}
		if err := r.Validate(Mag18); err != nil {
			return Resource{}, err
		}
		return r, nil
	})
}
