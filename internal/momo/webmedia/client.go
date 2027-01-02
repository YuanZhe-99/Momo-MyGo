// Package webmedia adapts explicitly requested, public website pages for Momo.
// Each client owns its source permissions and ephemeral sessions. Nothing is
// registered with Fetch and constructing a client never contacts a site.
package webmedia

import (
	"context"
	"errors"
	"net/url"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	"github.com/YuanZhe-99/MyGo-MediaCore/online/web"
)

// Source identifiers are stable within the local online profile.
const (
	MissAV = "missav"
	Jable  = "jable"
	Mag18  = "18mag"
)

// Errors mirror the shared client categories for host presentation.
var (
	ErrDisabled     = web.ErrDisabled
	ErrVerification = web.ErrVerification
	ErrRestricted   = web.ErrRestricted
	ErrWebsite      = web.ErrWebsite
	ErrLayout       = web.ErrLayout
	ErrNetwork      = web.ErrNetwork
	ErrLanguage     = errors.New("webmedia: different page language")
)

// Term retains the owning source when a category is reused as a filter.
type Term = online.Category

// Film keeps film release and website publication dates distinct. Zero is unknown.
type Film struct {
	online.Item
	Code           string
	Rank           int // positive only when explicitly shown by the source
	Cover, PageURL online.Link
	Terms          []Term
	Related        []Film // one level of same-source cards included on the detail page
}

// Resource describes a candidate for review. Published refers to the resource.
type Resource struct {
	online.Magnet
	Quality, Code string
}

// Query selects a single channel page. Cursors belong to one session and query.
// Locale is the preferred site language, independent of category and film identifiers.
// Month uses YYYY-MM. Duration limits are inclusive and zero means unrestricted.
type Query struct {
	Source, Channel, Locale, Text, Cursor, Sort, Range, Month string
	Term                                                      Term
	Filters                                                   []Term
	MinDuration, MaxDuration                                  time.Duration
}

// Capabilities lists website routes and local filters offered for one source.
type Capabilities struct {
	Channels, Kinds, Sorts, Ranges []string
}

// CapabilitiesFor reports potential features independently of access or prior success.
func CapabilitiesFor(source string) Capabilities {
	switch source {
	case MissAV:
		return Capabilities{
			Channels: []string{"discover", "released", "added", "categories", "popular", "subtitles"},
			Kinds:    []string{"genre", "actor", "studio", "series"},
			Sorts:    []string{"default", "today_views", "weekly_views", "monthly_views", "popular", "saved", "published_at", "released_at", "duration", "title"}, Ranges: []string{"day", "7d", "30d", "month"},
		}
	case Jable:
		return Capabilities{
			Channels: []string{"discover", "added", "categories", "popular"},
			Kinds:    []string{"genre", "tag", "actor"},
			Sorts:    []string{"default", "duration", "title"}, Ranges: []string{"day", "7d", "30d", "month"},
		}
	case Mag18:
		return Capabilities{Channels: []string{"latest"}, Sorts: []string{"default", "size", "seeders", "published"}}
	}
	return Capabilities{}
}

// Sorts returns only the orders supported by the current channel. Local sorts apply per page.
func (q Query) Sorts() []string {
	if q.Source == MissAV {
		switch q.Channel {
		case "added":
		case "categories":
			if q.Term.Ref.ItemID == "" {
				return []string{"default"}
			}
		default:
			return []string{"default", "duration", "title"}
		}
	}
	return CapabilitiesFor(q.Source).Sorts
}

// Client adds the host's catalog and resource decoders to a shared web session.
type Client struct {
	*web.Client
	strict map[string]*atomic.Bool
}

// New creates a disabled, network-idle client for one local profile.
func New() *Client {
	c := &Client{Client: web.New(sites), strict: map[string]*atomic.Bool{MissAV: {}, Jable: {}}}
	c.SetPageGuard(func(source string, from, to *url.URL, language string) error {
		if strict := c.strict[source]; strict != nil && strict.Load() {
			return checkLanguage(source, from, to, language)
		}
		return nil
	})
	c.UserAgent = "Momo-MyGo/" + version.Version + " (" + runtime.GOOS + ")"
	return c
}

// SetStrictLanguage controls only locale checks. The shared client always checks the origin.
func (c *Client) SetStrictLanguage(source string, enabled bool) {
	if strict := c.strict[source]; strict != nil {
		strict.Store(enabled)
	}
}

// Browse reads one film page. Search requires a nonempty Text.
func (c *Client) Browse(ctx context.Context, q Query) (online.Page[Film], error) {
	if q.Source != MissAV && q.Source != Jable {
		return online.Page[Film]{}, online.ErrUnsupported
	}
	if q.Channel == "categories" && q.Term.Ref.ItemID == "" {
		return online.Page[Film]{}, online.ErrInvalid
	}
	return readPage(ctx, c, q, filmPage)
}

// HasDirectory distinguishes standalone directories from links found only on an item.
func HasDirectory(source, kind string) bool {
	return directory(source, kind) != "" && !(source == MissAV && kind == "series")
}

// Categories lists the requested taxonomy kind (Term.Kind) for one site.
func (c *Client) Categories(ctx context.Context, q Query) (online.Page[Term], error) {
	if !HasDirectory(q.Source, q.Term.Kind) {
		return online.Page[Term]{}, online.ErrUnsupported
	}
	if q.Text != "" || q.Term.Ref != (online.Ref{}) {
		return online.Page[Term]{}, online.ErrInvalid
	}
	q.Channel = "categories"
	return readPage(ctx, c, q, termPage)
}

// Magnets lists explicit resource candidates without contacting trackers.
func (c *Client) Magnets(ctx context.Context, q Query) (online.Page[Resource], error) {
	if q.Source != Mag18 {
		return online.Page[Resource]{}, online.ErrUnsupported
	}
	return readPage(ctx, c, q, resourcePage)
}
