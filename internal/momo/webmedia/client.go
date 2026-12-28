// Package webmedia adapts explicitly requested, public website pages for Momo.
// Each client owns its source permissions and ephemeral sessions. Nothing is
// registered with Fetch and constructing a client never contacts a site.
package webmedia

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/online"
)

// Source identifiers are stable within the local online profile.
const (
	MissAV = "missav"
	Jable  = "jable"
	Mag18  = "18mag"
)

// Errors identify recoverable states without retaining URLs or site responses.
var (
	ErrDisabled     = errors.New("webmedia: source disabled")
	ErrVerification = errors.New("webmedia: verification required")
	ErrRestricted   = errors.New("webmedia: restricted access")
	ErrWebsite      = errors.New("webmedia: website playback only")
	ErrLayout       = errors.New("webmedia: page format changed")
	ErrNetwork      = errors.New("webmedia: connection failed")
)

// Term retains the owning source when a category is reused as a filter.
type Term = online.Category

// Film keeps film release and website publication dates distinct. Zero is unknown.
type Film struct {
	online.Item
	Code           string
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
// Month uses YYYY-MM. Duration limits are inclusive and zero means unrestricted.
type Query struct {
	Source, Channel, Text, Cursor, Sort, Range, Month string
	Term                                              Term
	Filters                                           []Term
	MinDuration, MaxDuration                          time.Duration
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
			Sorts:    []string{"default", "duration", "title"}, Ranges: []string{"day", "7d", "30d", "month"},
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

// Status records only a completed page request and its sanitized result.
type Status struct {
	Enabled bool
	Checked time.Time
	Err     error
}

// Client synchronizes per-source opt-in and session replacement across UI workers.
type Client struct {
	mu        sync.Mutex
	sites     map[string]*session
	transport http.RoundTripper
	now       func() time.Time
}

// New creates a disabled, network-idle client for one local profile.
func New() *Client {
	return &Client{sites: make(map[string]*session), transport: safeTransport(), now: time.Now}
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

// Categories lists the requested taxonomy kind (Term.Kind) for one site.
func (c *Client) Categories(ctx context.Context, q Query) (online.Page[Term], error) {
	if directory(q.Source, q.Term.Kind) == "" {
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
