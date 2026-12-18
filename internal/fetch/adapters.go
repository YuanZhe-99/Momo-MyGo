package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
)

// NewSafeHTTPClient returns an HTTP client configured for compliant metadata
// requests: bounded timeout, at most 3 redirects, and an honest User-Agent.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("fetch: too many redirects")
			}
			return nil
		},
	}
}

// HostRateLimiter enforces a minimum interval between outbound requests to the
// same host without global contention.
type HostRateLimiter struct {
	mu       sync.Mutex
	minGap   time.Duration
	lastSeen map[string]time.Time
}

// NewHostRateLimiter returns a limiter spacing requests per host by minGap.
func NewHostRateLimiter(minGap time.Duration) *HostRateLimiter {
	if minGap <= 0 {
		minGap = 500 * time.Millisecond
	}
	return &HostRateLimiter{minGap: minGap, lastSeen: map[string]time.Time{}}
}

// SetMinGap updates the minimum per-host interval applied to subsequent requests.
// Inputs: d, minimum interval (> 0; non-positive values keep the existing gap).
func (l *HostRateLimiter) SetMinGap(d time.Duration) {
	if l == nil || d <= 0 {
		return
	}
	l.mu.Lock()
	l.minGap = d
	l.mu.Unlock()
}

// MinGap returns the current minimum per-host request interval.
func (l *HostRateLimiter) MinGap() time.Duration {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.minGap
}

// ChallengeError wraps ErrAccessBlocked with the blocked site identifier,
// target URL, HTTP status, and whether the response presented an interactive
// human-verification or CAPTCHA challenge that the user may choose to complete
// in their own browser.
type ChallengeError struct {
	SiteID      string
	URL         string
	Status      int
	IsChallenge bool
}

func (e *ChallengeError) Error() string {
	if e == nil {
		return ErrAccessBlocked.Error()
	}
	if e.IsChallenge {
		return ErrAccessBlocked.Error() + " (challenge)"
	}
	return ErrAccessBlocked.Error()
}

func (e *ChallengeError) Unwrap() error { return ErrAccessBlocked }

// Wait blocks until host may be contacted again or ctx is cancelled.
func (l *HostRateLimiter) Wait(ctx context.Context, host string) error {
	if l == nil || host == "" {
		return nil
	}
	l.mu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if prev, ok := l.lastSeen[host]; ok {
		if gap := l.minGap - now.Sub(prev); gap > 0 {
			wait = gap
		}
	}
	l.lastSeen[host] = now.Add(wait)
	l.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

const (
	defaultMetadataMaxBytes  = 2 << 20
	gfriendsMetadataMaxBytes = 32 << 20
)

func doMetadataGET(ctx context.Context, cli *http.Client, lim *HostRateLimiter, rawURL string, headers map[string]string) ([]byte, error) {
	return doMetadataGETWithLimit(ctx, cli, lim, rawURL, headers, defaultMetadataMaxBytes)
}

// doMetadataGETWithLimit fetches rawURL over HTTP(S) with per-host rate limiting,
// honest error classification, and an upper cap of maxBytes on the response body.
// Inputs: ctx, optional cli and lim, rawURL, optional headers, and maxBytes (>0).
// Returns: response bytes (up to maxBytes) or a classified fetch error.
func doMetadataGETWithLimit(ctx context.Context, cli *http.Client, lim *HostRateLimiter, rawURL string, headers map[string]string, maxBytes int64) ([]byte, error) {
	if cli == nil {
		cli = NewSafeHTTPClient(10 * time.Second)
	}
	if maxBytes <= 0 {
		maxBytes = defaultMetadataMaxBytes
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, ErrNotFound
	}
	if err := lim.Wait(ctx, strings.ToLower(u.Host)); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MomoMyGo/"+version.Version)
	req.Header.Set("Accept", "application/json, text/html;q=0.9")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		peek, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		isChal := strings.EqualFold(resp.Header.Get("Cf-Mitigated"), "challenge") || isChallengePage(string(peek))
		return nil, &ChallengeError{URL: rawURL, Status: resp.StatusCode, IsChallenge: isChal}
	case http.StatusUnavailableForLegalReasons:
		return nil, &ChallengeError{URL: rawURL, Status: resp.StatusCode, IsChallenge: false}
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return nil, ErrRateLimited
	}
	if strings.EqualFold(resp.Header.Get("Cf-Mitigated"), "challenge") {
		return nil, &ChallengeError{URL: rawURL, Status: resp.StatusCode, IsChallenge: true}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch: http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func isChallengePage(body string) bool {
	low := strings.ToLower(body)
	return strings.Contains(low, "cf-browser-verification") ||
		strings.Contains(low, "challenge-platform") ||
		strings.Contains(low, "just a moment...") ||
		strings.Contains(low, "attention required! | cloudflare") ||
		strings.Contains(low, "checking your browser") ||
		strings.Contains(low, "verify you are human") ||
		strings.Contains(low, "please verify you are a human") ||
		strings.Contains(low, "cf-turnstile") ||
		strings.Contains(low, "captcha-delivery") ||
		strings.Contains(low, "g-recaptcha") ||
		strings.Contains(low, "h-captcha") ||
		strings.Contains(low, "turnstile")
}

// ChainProvider queries ordered sub-providers and returns the first valid
// Candidate without bypassing access controls or CAPTCHAs.
type ChainProvider struct {
	ProviderID string
	Ver        string
	Namespaces map[string]bool
	Members    []Provider
	OnMember   func(memberID string, latencyMs int, err error)
	ShouldSkip func(memberID string) bool
}

func (c *ChainProvider) ID() string      { return c.ProviderID }
func (c *ChainProvider) Version() string { return c.Ver }
func (c *ChainProvider) SupportsNamespace(ns string) bool {
	if len(c.Namespaces) == 0 {
		return true
	}
	return c.Namespaces[normFetchNS(ns)]
}

func (c *ChainProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if !c.SupportsNamespace(q.Namespace) {
		return Candidate{}, ErrNamespaceSkip
	}
	var (
		matchedAny     bool
		sawNotFound    bool
		missingCreds   int
		firstBlocked   error
		firstRateLimit error
		firstUnauth    error
		firstOther     error
	)
	for _, m := range c.Members {
		if ctx.Err() != nil {
			return Candidate{}, ctx.Err()
		}
		if !m.SupportsNamespace(q.Namespace) {
			continue
		}
		if c.ShouldSkip != nil && c.ShouldSkip(m.ID()) {
			continue
		}
		matchedAny = true
		start := time.Now()
		cand, err := m.Lookup(ctx, q)
		latMs := int(time.Since(start).Milliseconds())
		if err != nil {
			var ce *ChallengeError
			if errors.As(err, &ce) && ce.SiteID == "" {
				cp := *ce
				cp.SiteID = m.ID()
				err = &cp
			}
		}
		if c.OnMember != nil {
			c.OnMember(m.ID(), latMs, err)
		}
		if err == nil {
			cand.ProviderID = c.ProviderID
			return cand, nil
		}
		if ctx.Err() != nil {
			return Candidate{}, ctx.Err()
		}
		switch {
		case errors.Is(err, ErrNamespaceSkip):
			continue
		case errors.Is(err, ErrNotFound):
			sawNotFound = true
		case errors.Is(err, ErrMissingCredential):
			missingCreds++
		case errors.Is(err, ErrUnauthorized):
			if firstUnauth == nil {
				firstUnauth = err
			}
		case errors.Is(err, ErrRateLimited):
			if firstRateLimit == nil {
				firstRateLimit = err
			}
		case errors.Is(err, ErrAccessBlocked):
			if firstBlocked == nil {
				firstBlocked = err
			}
		default:
			if firstOther == nil {
				firstOther = err
			}
		}
	}
	if !matchedAny {
		return Candidate{}, ErrNamespaceSkip
	}
	// If at least one member answered cleanly with ErrNotFound, do not let an
	// unrelated geo-blocked/unconfigured sibling poison the whole group.
	if sawNotFound {
		return Candidate{}, ErrNotFound
	}
	if firstUnauth != nil {
		return Candidate{}, firstUnauth
	}
	if firstRateLimit != nil {
		return Candidate{}, firstRateLimit
	}
	if firstBlocked != nil {
		return Candidate{}, firstBlocked
	}
	if firstOther != nil {
		return Candidate{}, firstOther
	}
	if missingCreds > 0 {
		return Candidate{}, ErrMissingCredential
	}
	return Candidate{}, ErrNotFound
}

func normFetchNS(ns string) string {
	switch strings.ToLower(strings.TrimSpace(ns)) {
	case "", "std", "standard":
		return identity.NamespaceStandard
	case "fc2":
		return identity.NamespaceFC2
	case "uncensored":
		return identity.NamespaceUncensored
	case "amateur":
		return "amateur"
	case "western":
		return "western"
	default:
		return strings.ToLower(strings.TrimSpace(ns))
	}
}

// R18DevProvider parses the public structured JSON schema served by r18.dev
// (matching Peach sources/r18dev.py at commit 945ae9b).
type R18DevProvider struct {
	BaseURL  string
	Client   *http.Client
	Limiter  *HostRateLimiter
	HeaderFn func() map[string]string
}

func (p *R18DevProvider) ID() string      { return "r18dev" }
func (p *R18DevProvider) Version() string { return "1" }
func (p *R18DevProvider) SupportsNamespace(ns string) bool {
	n := normFetchNS(ns)
	return n == identity.NamespaceStandard || n == "amateur"
}

func (p *R18DevProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	code := strings.TrimSpace(q.Code)
	if code == "" {
		return Candidate{}, ErrNotFound
	}
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		base = "https://r18.dev"
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/videos/vod/movies/detail/-/dvd_id="+url.PathEscape(strings.ToLower(code))+"/json", hdrs)
	if err != nil {
		return Candidate{}, err
	}
	var wire struct {
		ContentID     string `json:"content_id"`
		DVDID         string `json:"dvd_id"`
		TitleEN       string `json:"title_en"`
		TitleJA       string `json:"title_ja"`
		CommentEN     string `json:"comment_en"`
		ReleaseDate   string `json:"release_date"`
		MakerNameEN   string `json:"maker_name_en"`
		MakerNameJA   string `json:"maker_name_ja"`
		SeriesNameEN  string `json:"series_name_en"`
		SeriesNameJA  string `json:"series_name_ja"`
		JacketFullURL string `json:"jacket_full_url"`
		Actresses     []struct {
			NameRomaji string `json:"name_romaji"`
			NameKanji  string `json:"name_kanji"`
		} `json:"actresses"`
		Categories []struct {
			NameEN string `json:"name_en"`
			NameJA string `json:"name_ja"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Candidate{}, fmt.Errorf("%w: r18dev json", ErrLayoutChanged)
	}
	title := firstNonEmpty(wire.TitleEN, wire.TitleJA)
	if title == "" {
		return Candidate{}, ErrNotFound
	}
	var perfs []string
	for _, a := range wire.Actresses {
		if n := firstNonEmpty(a.NameRomaji, a.NameKanji); n != "" {
			perfs = append(perfs, n)
		}
	}
	var tags []string
	for _, c := range wire.Categories {
		if n := firstNonEmpty(c.NameEN, c.NameJA); n != "" {
			tags = append(tags, n)
		}
	}
	return Candidate{
		ProviderID:  "general",
		ExternalID:  firstNonEmpty(wire.ContentID, wire.DVDID, code),
		Confidence:  0.94,
		Title:       title,
		Studio:      firstNonEmpty(wire.MakerNameEN, wire.MakerNameJA),
		Series:      firstNonEmpty(wire.SeriesNameEN, wire.SeriesNameJA),
		ReleaseDate: strings.TrimSpace(wire.ReleaseDate),
		Synopsis:    strings.TrimSpace(wire.CommentEN),
		CoverURL:    strings.TrimSpace(wire.JacketFullURL),
		Performers:  perfs,
		Tags:        tags,
	}, nil
}

// OnePondoProvider parses the 1pondo movie_details JSON contract (matching
// Peach sources/onepondo.py at commit 945ae9b) strictly for uncensored codes.
type OnePondoProvider struct {
	BaseURL  string
	Client   *http.Client
	Limiter  *HostRateLimiter
	HeaderFn func() map[string]string
}

var reOnePondo = regexp.MustCompile(`^\d{6}[_-]\d{3}$`)

func (p *OnePondoProvider) ID() string      { return "onepondo" }
func (p *OnePondoProvider) Version() string { return "1" }
func (p *OnePondoProvider) SupportsNamespace(ns string) bool {
	return normFetchNS(ns) == identity.NamespaceUncensored
}

func (p *OnePondoProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	code := strings.ReplaceAll(strings.TrimSpace(q.Code), "-", "_")
	if !reOnePondo.MatchString(code) {
		return Candidate{}, ErrNamespaceSkip
	}
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		base = "https://www.1pondo.tv"
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/dyn/phpauto/movie_details/movie_id/"+url.PathEscape(code)+".json", hdrs)
	if err != nil {
		return Candidate{}, err
	}
	var wire struct {
		MovieID    string   `json:"MovieID"`
		Title      string   `json:"Title"`
		TitleEN    string   `json:"TitleEn"`
		Desc       string   `json:"Desc"`
		Release    string   `json:"Release"`
		Actor      string   `json:"Actor"`
		Actresses  []string `json:"ActressesJa"`
		Series     string   `json:"Series"`
		MovieThumb string   `json:"MovieThumb"`
		UCNAME     []string `json:"UCNAME"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Candidate{}, fmt.Errorf("%w: onepondo json", ErrLayoutChanged)
	}
	title := firstNonEmpty(wire.TitleEN, wire.Title)
	if title == "" {
		return Candidate{}, ErrNotFound
	}
	perfs := wire.Actresses
	if len(perfs) == 0 && strings.TrimSpace(wire.Actor) != "" {
		for _, part := range strings.Split(wire.Actor, ",") {
			if s := strings.TrimSpace(part); s != "" {
				perfs = append(perfs, s)
			}
		}
	}
	return Candidate{
		ProviderID:  "category",
		ExternalID:  firstNonEmpty(wire.MovieID, code),
		Confidence:  0.93,
		Title:       title,
		Studio:      "1pondo",
		Series:      strings.TrimSpace(wire.Series),
		ReleaseDate: strings.TrimSpace(wire.Release),
		Synopsis:    strings.TrimSpace(wire.Desc),
		CoverURL:    strings.TrimSpace(wire.MovieThumb),
		Performers:  perfs,
		Tags:        wire.UCNAME,
	}, nil
}

// ThePornDBProvider queries the authorized ThePornDB REST API using a
// user-supplied Bearer API token (matching Peach western_tpdb.py).
type ThePornDBProvider struct {
	BaseURL  string
	APIKeyFn func() string
	Client   *http.Client
	Limiter  *HostRateLimiter
}

func (p *ThePornDBProvider) ID() string      { return "theporndb" }
func (p *ThePornDBProvider) Version() string { return "1" }
func (p *ThePornDBProvider) SupportsNamespace(ns string) bool {
	return normFetchNS(ns) == "western" || ns == "local"
}

func (p *ThePornDBProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	key := ""
	if p.APIKeyFn != nil {
		key = strings.TrimSpace(p.APIKeyFn())
	}
	if key == "" {
		return Candidate{}, ErrMissingCredential
	}
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		base = "https://api.theporndb.net"
	}
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/scenes?parse="+url.QueryEscape(q.Code), map[string]string{
		"Authorization": "Bearer " + key,
	})
	if err != nil {
		if errors.Is(err, ErrAccessBlocked) {
			return Candidate{}, ErrUnauthorized
		}
		return Candidate{}, err
	}
	var wire struct {
		Data []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Date        string `json:"date"`
			Description string `json:"description"`
			Poster      string `json:"poster"`
			Site        struct {
				Name string `json:"name"`
			} `json:"site"`
			Performers []struct {
				Name string `json:"name"`
			} `json:"performers"`
			Tags []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Candidate{}, fmt.Errorf("%w: theporndb json", ErrLayoutChanged)
	}
	if len(wire.Data) == 0 {
		return Candidate{}, ErrNotFound
	}
	sc := wire.Data[0]
	var perfs, tags []string
	for _, pr := range sc.Performers {
		if pr.Name != "" {
			perfs = append(perfs, pr.Name)
		}
	}
	for _, tg := range sc.Tags {
		if tg.Name != "" {
			tags = append(tags, tg.Name)
		}
	}
	return Candidate{
		ProviderID:  "western",
		ExternalID:  sc.ID,
		Confidence:  0.92,
		Title:       strings.TrimSpace(sc.Title),
		Studio:      strings.TrimSpace(sc.Site.Name),
		ReleaseDate: strings.TrimSpace(sc.Date),
		Synopsis:    strings.TrimSpace(sc.Description),
		CoverURL:    strings.TrimSpace(sc.Poster),
		Performers:  perfs,
		Tags:        tags,
	}, nil
}

// StructuredHTMLProvider extracts standard JSON-LD (application/ld+json),
// Next.js __NEXT_DATA__, and OpenGraph metadata from public catalog product
// pages. Bot-challenge or CAPTCHA responses return ErrAccessBlocked immediately
// without bypassing.
type StructuredHTMLProvider struct {
	ProviderID        string
	Ver               string
	URLTemplate       string // contains %s placeholder for escaped code
	CodeTransform     func(string) string
	SearchLinkPattern *regexp.Regexp // optional submatch[1] to follow from a search results page to a detail page
	DecodeEUCJP       bool
	QueryPerformer    bool // when true, iterate all q.Performers instead of q.Code
	VerifyCodeMatch   bool // when true, reject search-to-detail hits whose parseable code mismatches q.Code
	RequireHeader     bool // when true, return ErrUnauthorized unless HeaderFn supplies credentials
	Namespaces        map[string]bool
	StudioHint        string
	Confidence        float64
	Client            *http.Client
	Limiter           *HostRateLimiter
	HeaderFn          func() map[string]string
}

// FC2NumericID extracts the pure numeric FC2 article ID from canonical codes
// such as "FC2-PPV-1234567" or "1234567".
// Inputs: raw or canonical code string.
// Returns: digits-only FC2 article ID, or empty string if not a valid FC2 ID.
func FC2NumericID(code string) string {
	s := strings.ToUpper(strings.TrimSpace(code))
	s = strings.TrimPrefix(s, "FC2-PPV-")
	s = strings.TrimPrefix(s, "FC2PPV-")
	s = strings.TrimPrefix(s, "FC2-")
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

func (p *StructuredHTMLProvider) ID() string      { return p.ProviderID }
func (p *StructuredHTMLProvider) Version() string { return p.Ver }
func (p *StructuredHTMLProvider) SupportsNamespace(ns string) bool {
	if len(p.Namespaces) == 0 {
		return true
	}
	return p.Namespaces[normFetchNS(ns)]
}

// Lookup fetches and parses structured HTML metadata for q.Code, or iterates
// every distinct performer in q.Performers when QueryPerformer is true.
// Returns: normalized Candidate or a classified fetch error.
func (p *StructuredHTMLProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if p.URLTemplate == "" {
		return Candidate{}, ErrNotFound
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	if p.RequireHeader && len(hdrs) == 0 {
		return Candidate{}, ErrMissingCredential
	}
	conf := p.Confidence
	if conf <= 0 {
		conf = 0.85
	}
	if p.QueryPerformer {
		seen := map[string]bool{}
		avatars := map[string]string{}
		var matched []string
		var firstAvatar string
		var lastErr error = ErrNotFound
		for _, rawPerf := range q.Performers {
			if err := ctx.Err(); err != nil {
				return Candidate{}, err
			}
			perf := strings.TrimSpace(rawPerf)
			if perf == "" {
				continue
			}
			key := strings.ToLower(perf)
			if seen[key] {
				continue
			}
			seen[key] = true
			cand, err := p.lookupSingle(ctx, perf, hdrs, true)
			if err != nil {
				if ctx.Err() != nil {
					return Candidate{}, ctx.Err()
				}
				if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrAccessBlocked) || errors.Is(err, ErrRateLimited) {
					if len(matched) == 0 {
						return Candidate{}, err
					}
					break
				}
				if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrNamespaceSkip) {
					lastErr = err
				}
				continue
			}
			matched = append(matched, perf)
			if cand.CoverURL != "" {
				avatars[perf] = cand.CoverURL
				if firstAvatar == "" {
					firstAvatar = cand.CoverURL
				}
			}
		}
		if len(matched) == 0 {
			return Candidate{}, lastErr
		}
		return Candidate{
			ProviderID:       p.ProviderID,
			ExternalID:       matched[0],
			Confidence:       conf,
			CoverURL:         firstAvatar,
			Performers:       matched,
			PerformerAvatars: avatars,
		}, nil
	}
	cand, err := p.lookupSingle(ctx, strings.TrimSpace(q.Code), hdrs, false)
	if err != nil {
		return Candidate{}, err
	}
	if cand.Studio == "" {
		cand.Studio = p.StudioHint
	}
	cand.ProviderID = p.ProviderID
	cand.Confidence = conf
	return cand, nil
}

func formatTemplateURL(tmpl, value string) string {
	escaped := url.PathEscape(value)
	if ph := strings.Index(tmpl, "%s"); ph >= 0 && strings.IndexByte(tmpl[:ph], '?') >= 0 {
		escaped = url.QueryEscape(value)
	}
	return fmt.Sprintf(tmpl, escaped)
}

func (p *StructuredHTMLProvider) lookupSingle(ctx context.Context, lookupCode string, hdrs map[string]string, isPerformer bool) (Candidate, error) {
	if lookupCode == "" {
		return Candidate{}, ErrNotFound
	}
	if p.CodeTransform != nil {
		lookupCode = strings.TrimSpace(p.CodeTransform(lookupCode))
		if lookupCode == "" {
			return Candidate{}, ErrNamespaceSkip
		}
	}
	rawURL := formatTemplateURL(p.URLTemplate, lookupCode)
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, rawURL, hdrs)
	if err != nil {
		var ce *ChallengeError
		if errors.As(err, &ce) && ce.SiteID == "" {
			cp := *ce
			cp.SiteID = p.ProviderID
			if cp.URL == "" {
				cp.URL = rawURL
			}
			return Candidate{}, &cp
		}
		return Candidate{}, err
	}
	page := decodeHTMLBytes(body, p.DecodeEUCJP)
	if isChallengePage(page) {
		return Candidate{}, &ChallengeError{SiteID: p.ProviderID, URL: rawURL, Status: http.StatusOK, IsChallenge: true}
	}
	parsePage := func(doc string) (Candidate, error) {
		cand, hadParseErr := parseStructuredHTMLWithStatus(doc)
		if !isPerformer && cand.Title == "" {
			if hadParseErr {
				return Candidate{}, fmt.Errorf("%w: malformed structured metadata", ErrLayoutChanged)
			}
			return Candidate{}, ErrNotFound
		}
		if isPerformer && cand.Title == "" && cand.CoverURL == "" {
			if hadParseErr {
				return Candidate{}, fmt.Errorf("%w: malformed structured metadata", ErrLayoutChanged)
			}
			return Candidate{}, ErrNotFound
		}
		cand.ExternalID = lookupCode
		return cand, nil
	}
	// Multi-step search-to-detail resolution for catalogs whose entry point is
	// a search listing page (e.g. JavDB, AVSOX, minnano-av).
	if p.SearchLinkPattern != nil {
		matches := p.SearchLinkPattern.FindAllStringSubmatch(page, 20)
		if len(matches) == 0 {
			return Candidate{}, ErrNotFound
		}
		maxCandidates := 1
		if p.VerifyCodeMatch && !isPerformer {
			maxCandidates = 5
		}
		baseU, berr := url.Parse(rawURL)
		if berr != nil {
			return Candidate{}, ErrNotFound
		}
		seenLinks := map[string]bool{}
		var lastErr error = ErrNotFound
		tried := 0
		for _, m := range matches {
			if len(m) < 2 || strings.TrimSpace(m[1]) == "" {
				continue
			}
			refU, rerr := url.Parse(html.UnescapeString(strings.TrimSpace(m[1])))
			if rerr != nil {
				continue
			}
			detailU := baseU.ResolveReference(refU)
			if (detailU.Scheme != "http" && detailU.Scheme != "https") || !strings.EqualFold(detailU.Host, baseU.Host) {
				continue
			}
			target := detailU.String()
			if seenLinks[target] {
				continue
			}
			seenLinks[target] = true
			tried++
			if tried > maxCandidates {
				break
			}
			dBody, derr := doMetadataGET(ctx, p.Client, p.Limiter, target, hdrs)
			if derr != nil {
				var ce *ChallengeError
				if errors.As(derr, &ce) && ce.SiteID == "" {
					cp := *ce
					cp.SiteID = p.ProviderID
					if cp.URL == "" {
						cp.URL = target
					}
					derr = &cp
				}
				if !errors.Is(derr, ErrNotFound) {
					lastErr = derr
				}
				if errors.Is(derr, ErrUnauthorized) || errors.Is(derr, ErrAccessBlocked) || errors.Is(derr, ErrRateLimited) || ctx.Err() != nil {
					return Candidate{}, derr
				}
				continue
			}
			dPage := decodeHTMLBytes(dBody, p.DecodeEUCJP)
			if isChallengePage(dPage) {
				return Candidate{}, &ChallengeError{SiteID: p.ProviderID, URL: target, Status: http.StatusOK, IsChallenge: true}
			}
			cand, perr := parsePage(dPage)
			if perr != nil {
				if !errors.Is(perr, ErrNotFound) {
					lastErr = perr
				}
				continue
			}
			if p.VerifyCodeMatch && !isPerformer && !detailMatchesRequestedCode(dPage, cand.Title, lookupCode) {
				continue
			}
			return cand, nil
		}
		return Candidate{}, lastErr
	}
	return parsePage(page)
}

func detailMatchesRequestedCode(page, title, requestedCode string) bool {
	want := identity.ParseCode(strings.ReplaceAll(requestedCode, "/", " "))
	if !want.Matched {
		return true
	}
	checkKV := func(re *regexp.Regexp, limit int) (matched bool, ok bool) {
		for _, m := range re.FindAllStringSubmatch(page, limit) {
			if len(m) < 3 {
				continue
			}
			k := strings.ToLower(strings.TrimRight(stripHTMLText(m[1]), ":： "))
			switch {
			case k == "id", k == "code", k == "dvd id",
				strings.Contains(k, "番號"), strings.Contains(k, "番号"),
				strings.Contains(k, "識別碼"), strings.Contains(k, "识别码"),
				strings.Contains(k, "品番"):
				v := stripHTMLText(m[2])
				got := identity.ParseCode(strings.ReplaceAll(v, "/", " "))
				if got.Matched {
					return strings.EqualFold(got.Code, want.Code), true
				}
			}
		}
		return false, false
	}
	if m, ok := checkKV(rePanelBlockKV, 48); ok {
		return m
	}
	if m, ok := checkKV(reTableKV, 64); ok {
		return m
	}
	if m, ok := checkKV(reSpanHeaderKV, 48); ok {
		return m
	}
	if got := identity.ParseCode(strings.ReplaceAll(title, "/", " ")); got.Matched {
		return strings.EqualFold(got.Code, want.Code)
	}
	return true
}

func decodeHTMLBytes(raw []byte, forceEUCJP bool) string {
	useEUC := forceEUCJP
	if !useEUC {
		head := strings.ToLower(string(raw[:min(len(raw), 2048)]))
		if strings.Contains(head, "charset=euc-jp") || strings.Contains(head, `charset="euc-jp"`) || strings.Contains(head, "x-euc-jp") {
			useEUC = true
		}
	}
	if useEUC {
		if dec, _, err := transform.Bytes(japanese.EUCJP.NewDecoder(), raw); err == nil {
			return string(dec)
		}
	}
	return string(raw)
}

var (
	reJSONLD       = regexp.MustCompile(`(?is)<script[^>]+type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	reNextData     = regexp.MustCompile(`(?is)<script[^>]+id=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)
	reMetaOG       = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["'](og:title|og:description|og:image|description)["'][^>]+content=["']([^"']*)["'][^>]*>`)
	reMetaOGRev    = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+(?:property|name)=["'](og:title|og:description|og:image|description)["'][^>]*>`)
	reH1           = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	reTableKV      = regexp.MustCompile(`(?is)<tr[^>]*>\s*<t[hd][^>]*>(.*?)</t[hd]>\s*<td[^>]*>(.*?)</td>`)
	rePanelBlockKV = regexp.MustCompile(`(?is)<strong[^>]*>(.*?)</strong>\s*<span[^>]*class=["'][^"']*value[^"']*["'][^>]*>(.*?)</span>`)
	reSpanHeaderKV = regexp.MustCompile(`(?is)<span[^>]*class=["'][^"']*header[^"']*["'][^>]*>(.*?)</span>(.*?)</p>`)
	reAnchorText   = regexp.MustCompile(`(?is)<a[^>]*>(.*?)</a>`)
	reHTMLTags     = regexp.MustCompile(`(?is)<[^>]+>`)
	reDateISO      = regexp.MustCompile(`\b(\d{4})[-/](\d{1,2})[-/](\d{1,2})\b`)
)

func extractJSONLDLogoURL(raw any) string {
	switch v := raw.(type) {
	case string:
		u := strings.TrimSpace(v)
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			return u
		}
	case map[string]any:
		if s, ok := v["url"].(string); ok {
			return extractJSONLDLogoURL(s)
		}
		if s, ok := v["contentUrl"].(string); ok {
			return extractJSONLDLogoURL(s)
		}
	}
	return ""
}

func parseStructuredHTML(page string) Candidate {
	cand, _ := parseStructuredHTMLWithStatus(page)
	return cand
}

func parseStructuredHTMLWithStatus(page string) (Candidate, bool) {
	var cand Candidate
	hadParseErr := false
	for _, m := range reJSONLD.FindAllStringSubmatch(page, 4) {
		var obj map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(m[1])), &obj) != nil {
			hadParseErr = true
			continue
		}
		if cand.Title == "" {
			if s, ok := obj["name"].(string); ok {
				cand.Title = strings.TrimSpace(html.UnescapeString(s))
			}
		}
		if cand.Synopsis == "" {
			if s, ok := obj["description"].(string); ok {
				cand.Synopsis = strings.TrimSpace(html.UnescapeString(s))
			}
		}
		if cand.ReleaseDate == "" {
			if s, ok := obj["datePublished"].(string); ok {
				cand.ReleaseDate = strings.TrimSpace(s)
			}
		}
		if cand.CoverURL == "" {
			if s, ok := obj["image"].(string); ok {
				cand.CoverURL = strings.TrimSpace(s)
			}
		}
		if b, ok := obj["brand"].(map[string]any); ok {
			if cand.Studio == "" {
				if s, ok := b["name"].(string); ok {
					cand.Studio = strings.TrimSpace(s)
				}
			}
			if cand.StudioLogoURL == "" {
				cand.StudioLogoURL = extractJSONLDLogoURL(b["logo"])
			}
		}
		if cand.StudioLogoURL == "" {
			if pub, ok := obj["publisher"].(map[string]any); ok {
				cand.StudioLogoURL = extractJSONLDLogoURL(pub["logo"])
			}
		}
		if len(cand.Performers) == 0 {
			if actors, ok := obj["actor"].([]any); ok {
				for _, a := range actors {
					if am, ok := a.(map[string]any); ok {
						if nm, ok := am["name"].(string); ok && strings.TrimSpace(nm) != "" {
							cand.Performers = append(cand.Performers, strings.TrimSpace(html.UnescapeString(nm)))
						}
					} else if nm, ok := a.(string); ok && strings.TrimSpace(nm) != "" {
						cand.Performers = append(cand.Performers, strings.TrimSpace(html.UnescapeString(nm)))
					}
				}
			}
		}
		if len(cand.Tags) == 0 {
			if kw, ok := obj["keywords"].(string); ok && strings.TrimSpace(kw) != "" {
				for _, part := range strings.Split(kw, ",") {
					if t := strings.TrimSpace(html.UnescapeString(part)); t != "" {
						cand.Tags = append(cand.Tags, t)
					}
				}
			}
		}
	}
	if m := reNextData.FindStringSubmatch(page); len(m) == 2 {
		if !mergeNextDataCandidate(&cand, strings.TrimSpace(m[1])) {
			hadParseErr = true
		}
	}
	applyMeta := func(key, val string) {
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(html.UnescapeString(val))
		switch key {
		case "og:title":
			if cand.Title == "" {
				cand.Title = val
			}
		case "og:description", "description":
			if cand.Synopsis == "" {
				cand.Synopsis = val
			}
		case "og:image":
			if cand.CoverURL == "" {
				cand.CoverURL = val
			}
		}
	}
	for _, m := range reMetaOG.FindAllStringSubmatch(page, 16) {
		applyMeta(m[1], m[2])
	}
	for _, m := range reMetaOGRev.FindAllStringSubmatch(page, 16) {
		applyMeta(m[2], m[1])
	}
	parseSiteDOMMetadata(&cand, page)
	return cand, hadParseErr
}

func stripHTMLText(raw string) string {
	s := reHTMLTags.ReplaceAllString(raw, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func extractLinkList(rawHTML string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range reAnchorText.FindAllStringSubmatch(rawHTML, 40) {
		v := stripHTMLText(m[1])
		if v == "" || v == "----" || seen[strings.ToLower(v)] {
			continue
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	return out
}

func parseSiteDOMMetadata(cand *Candidate, page string) {
	if cand.Title == "" {
		if m := reH1.FindStringSubmatch(page); len(m) == 2 {
			cand.Title = stripHTMLText(m[1])
		}
	}
	applyKV := func(rawKey, rawVal string) {
		k := strings.ToLower(strings.TrimRight(stripHTMLText(rawKey), ":： "))
		v := stripHTMLText(rawVal)
		if k == "" || v == "" || v == "----" {
			return
		}
		switch {
		case strings.Contains(k, "発売日") || strings.Contains(k, "配信開始日") || strings.Contains(k, "發行日期") || strings.Contains(k, "日期") || k == "date" || k == "release date":
			if cand.ReleaseDate == "" {
				if dm := reDateISO.FindStringSubmatch(v); len(dm) == 4 {
					if len(dm[2]) == 1 {
						dm[2] = "0" + dm[2]
					}
					if len(dm[3]) == 1 {
						dm[3] = "0" + dm[3]
					}
					cand.ReleaseDate = dm[1] + "-" + dm[2] + "-" + dm[3]
				}
			}
		case strings.Contains(k, "メーカー") || strings.Contains(k, "製作商") || strings.Contains(k, "發行商") || strings.Contains(k, "片商") || k == "maker" || k == "studio":
			if cand.Studio == "" {
				cand.Studio = v
			}
		case strings.Contains(k, "シリーズ") || strings.Contains(k, "系列") || k == "series":
			if cand.Series == "" {
				cand.Series = v
			}
		case strings.Contains(k, "出演者") || strings.Contains(k, "演員") || strings.Contains(k, "女優") || k == "actor" || k == "actors" || k == "cast":
			if len(cand.Performers) == 0 {
				if links := extractLinkList(rawVal); len(links) > 0 {
					cand.Performers = links
				} else {
					cand.Performers = []string{v}
				}
			}
		case strings.Contains(k, "ジャンル") || strings.Contains(k, "類別") || strings.Contains(k, "標籤") || k == "tags" || k == "genre":
			if len(cand.Tags) == 0 {
				if links := extractLinkList(rawVal); len(links) > 0 {
					cand.Tags = links
				}
			}
		}
	}
	for _, m := range reTableKV.FindAllStringSubmatch(page, 64) {
		applyKV(m[1], m[2])
	}
	for _, m := range rePanelBlockKV.FindAllStringSubmatch(page, 48) {
		applyKV(m[1], m[2])
	}
	for _, m := range reSpanHeaderKV.FindAllStringSubmatch(page, 48) {
		applyKV(m[1], m[2])
	}
}

// mergeNextDataCandidate extracts work fields from Next.js __NEXT_DATA__
// payloads (matching Peach sources/avbase.py pageProps.work structure).
// Returns: false when rawJSON is not valid JSON.
func mergeNextDataCandidate(cand *Candidate, rawJSON string) bool {
	var root struct {
		Props struct {
			PageProps struct {
				Work *struct {
					Title   string `json:"title"`
					MinDate string `json:"min_date"`
					Note    string `json:"note"`
					Maker   struct {
						Name string `json:"name"`
					} `json:"maker"`
					Series struct {
						Name string `json:"name"`
					} `json:"series"`
					Products []struct {
						ImageURL string `json:"image_url"`
					} `json:"products"`
					Casts []struct {
						Actor struct {
							Name string `json:"name"`
						} `json:"actor"`
					} `json:"casts"`
					Genres []struct {
						Name string `json:"name"`
					} `json:"genres"`
				} `json:"work"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal([]byte(rawJSON), &root) != nil {
		return false
	}
	if root.Props.PageProps.Work == nil {
		return true
	}
	w := root.Props.PageProps.Work
	if cand.Title == "" {
		cand.Title = strings.TrimSpace(w.Title)
	}
	if cand.ReleaseDate == "" {
		cand.ReleaseDate = strings.TrimSpace(w.MinDate)
	}
	if cand.Synopsis == "" {
		cand.Synopsis = strings.TrimSpace(w.Note)
	}
	if cand.Studio == "" {
		cand.Studio = strings.TrimSpace(w.Maker.Name)
	}
	if cand.Series == "" {
		cand.Series = strings.TrimSpace(w.Series.Name)
	}
	if cand.CoverURL == "" && len(w.Products) > 0 {
		cand.CoverURL = strings.TrimSpace(w.Products[0].ImageURL)
	}
	if len(cand.Performers) == 0 {
		for _, c := range w.Casts {
			if nm := strings.TrimSpace(c.Actor.Name); nm != "" {
				cand.Performers = append(cand.Performers, nm)
			}
		}
	}
	if len(cand.Tags) == 0 {
		for _, g := range w.Genres {
			if nm := strings.TrimSpace(g.Name); nm != "" {
				cand.Tags = append(cand.Tags, nm)
			}
		}
	}
	return true
}

// AmaneOfficialProvider routes standard catalog codes to their matching
// official studio catalog domain from the 29 verified amane 0.30.0 makers.
type AmaneOfficialProvider struct {
	BaseURLOverride string
	Client          *http.Client
	Limiter         *HostRateLimiter
}

// AmanePrefixToMaker maps common studio release prefixes to their verified
// amane 0.30.0 manufacturer key in AmaneMakerDomains.
var AmanePrefixToMaker = map[string]string{
	"ATID": "ATTACKERS", "RBD": "ATTACKERS", "SHKD": "ATTACKERS", "SSPD": "ATTACKERS",
	"BF": "BEFREE", "CJOD": "BI", "BBAN": "BIBIAN", "DASD": "DAS", "DASS": "DAS",
	"EBOD": "EBODY", "EBWH": "EBODY", "JUFE": "FITCH", "JUFD": "FITCH",
	"HJMO": "HAJIME_KIKAKU", "HOKS": "HAJIME_KIKAKU", "HMN": "HONNAKA", "HND": "HONNAKA", "HNDS": "HONNAKA",
	"HUNTA": "HUNTER", "HUNTB": "HUNTER", "HUNTC": "HUNTER",
	"IPX": "IDEA_POCKET", "IPZZ": "IDEA_POCKET", "IPZ": "IDEA_POCKET",
	"CAWD": "KAWAII", "KAVR": "KAWAII", "BLK": "KIRAKIRA",
	"JUL": "MADONNA", "JUQ": "MADONNA", "JUX": "MADONNA", "JUR": "MADONNA",
	"MMND": "MIMAN", "MKON": "MKO_LABO",
	"MIDV": "MOODYZ", "MIDE": "MOODYZ", "MIRD": "MOODYZ", "MIAB": "MOODYZ", "MIMK": "MOODYZ",
	"MUDR": "MUKU", "MUKD": "MUKU", "MVSD": "MVG", "MVBD": "MVG",
	"NHDTB": "NANPA_JAPAN", "PPPD": "OPPAI", "PPPE": "OPPAI",
	"OPUD": "OPERA", "OPBD": "OPERA",
	"PRED": "PREMIUM_BEAUTY", "PRTD": "PREMIUM_BEAUTY",
	"RKI": "ROOKIE", "SSIS": "S1", "SSNI": "S1", "SNIS": "S1", "SONE": "S1",
	"MEYD": "TAMEIKEGORO", "MEYD2": "TAMEIKEGORO", "T28": "TOSATSU", "VEC": "V", "WAAA": "WANZ_FACTORY", "WANZ": "WANZ_FACTORY",
}

func (p *AmaneOfficialProvider) ID() string      { return "amane_official" }
func (p *AmaneOfficialProvider) Version() string { return "1" }
func (p *AmaneOfficialProvider) SupportsNamespace(ns string) bool {
	return normFetchNS(ns) == identity.NamespaceStandard
}

// resolveAmanePrefix matches code against AmanePrefixToMaker without stripping
// digits embedded inside known studio prefixes (e.g. T28, MEYD2).
// Inputs: raw or canonical catalog code.
// Returns: matched prefix key, amane manufacturer key, and domain (or empty strings).
func resolveAmanePrefix(code string) (prefix, makerKey, domain string) {
	upper := strings.ToUpper(strings.TrimSpace(code))
	if upper == "" {
		return "", "", ""
	}
	if idx := strings.IndexAny(upper, "-_ "); idx > 0 {
		cand := upper[:idx]
		if key, ok := AmanePrefixToMaker[cand]; ok {
			return cand, key, AmaneMakerDomains[key]
		}
		return "", "", ""
	}
	bestPrefix := ""
	bestKey := ""
	for k, key := range AmanePrefixToMaker {
		if !strings.HasPrefix(upper, k) {
			continue
		}
		if len(upper) > len(k) && (upper[len(k)] < '0' || upper[len(k)] > '9') {
			continue
		}
		if len(k) > len(bestPrefix) || (len(k) == len(bestPrefix) && k < bestPrefix) {
			bestPrefix = k
			bestKey = key
		}
	}
	if bestKey == "" {
		return "", "", ""
	}
	return bestPrefix, bestKey, AmaneMakerDomains[bestKey]
}

// formatDMMCID formats a catalog code into DMM/amane lowercase CID form with
// the numeric sequence zero-padded to at least 5 digits (e.g. SSIS-001 -> ssis00001).
// Inputs: code and optional knownPrefix (preserving digits inside prefixes like T28).
// Returns: lowercase CID string, or empty string if code is blank.
func formatDMMCID(code, knownPrefix string) string {
	s := strings.ToLower(strings.TrimSpace(code))
	if s == "" {
		return ""
	}
	padDigits := func(prefix, rest string) (string, bool) {
		rest = strings.TrimLeft(rest, "-_ ")
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 {
			return "", false
		}
		digits := rest[:n]
		if len(digits) < 5 {
			digits = strings.Repeat("0", 5-len(digits)) + digits
		}
		tail := strings.NewReplacer("-", "", "_", "", " ", "").Replace(rest[n:])
		return prefix + digits + tail, true
	}
	kp := strings.ToLower(strings.TrimSpace(knownPrefix))
	if kp != "" && strings.HasPrefix(s, kp) {
		if out, ok := padDigits(kp, s[len(kp):]); ok {
			return out
		}
	}
	if idx := strings.IndexAny(s, "-_ "); idx > 0 {
		if out, ok := padDigits(s[:idx], s[idx+1:]); ok {
			return out
		}
	}
	if idx := strings.LastIndexAny(s, "-_ "); idx > 0 {
		p := strings.NewReplacer("-", "", "_", "", " ", "").Replace(s[:idx])
		if out, ok := padDigits(p, s[idx+1:]); ok {
			return out
		}
	}
	if kp == "" {
		if ap, _, _ := resolveAmanePrefix(s); ap != "" {
			apLow := strings.ToLower(ap)
			if out, ok := padDigits(apLow, s[len(apLow):]); ok {
				return out
			}
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' && i > 0 {
			if out, ok := padDigits(s[:i], s[i:]); ok {
				return out
			}
			break
		}
	}
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(s)
}

// ResolveMaker returns the verified amane manufacturer key and official domain
// for code, or ("", "") if code's prefix does not map to a known amane maker.
func (p *AmaneOfficialProvider) ResolveMaker(code string) (makerKey, domain string) {
	_, makerKey, domain = resolveAmanePrefix(code)
	return makerKey, domain
}

func (p *AmaneOfficialProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	prefix, makerKey, domain := resolveAmanePrefix(q.Code)
	if domain == "" {
		return Candidate{}, ErrNamespaceSkip
	}
	cid := formatDMMCID(q.Code, prefix)
	if cid == "" {
		return Candidate{}, ErrNotFound
	}
	base := "https://" + domain
	if strings.TrimSpace(p.BaseURLOverride) != "" {
		base = strings.TrimRight(p.BaseURLOverride, "/")
	}
	sub := &StructuredHTMLProvider{
		ProviderID:  "amane_official",
		Ver:         "1",
		URLTemplate: base + "/works/detail/%s/",
		StudioHint:  makerKey,
		Confidence:  0.95,
		Client:      p.Client,
		Limiter:     p.Limiter,
	}
	return sub.Lookup(ctx, LookupQuery{Namespace: q.Namespace, Code: cid})
}

// GfriendsProvider reads the Gfriends Filetree.json index (matching Peach
// gfriends.py) to resolve performer avatar URLs when performers are provided.
// The parsed index is cached in memory for CacheTTL (default 6h) so batch
// fetches do not re-download Filetree.json for every work.
type GfriendsProvider struct {
	IndexURL string
	BaseURL  string
	Client   *http.Client
	Limiter  *HostRateLimiter
	CacheTTL time.Duration

	mu       sync.Mutex
	cachedAt time.Time
	index    map[string]string // lowercase performer name -> relative path
}

func (p *GfriendsProvider) ID() string                    { return "gfriends" }
func (p *GfriendsProvider) Version() string               { return "1" }
func (p *GfriendsProvider) SupportsNamespace(string) bool { return true }

func (p *GfriendsProvider) loadIndex(ctx context.Context) (map[string]string, error) {
	ttl := p.CacheTTL
	if ttl <= 0 {
		ttl = 6 * time.Hour
	}
	p.mu.Lock()
	if p.index != nil && time.Since(p.cachedAt) < ttl {
		idx := p.index
		p.mu.Unlock()
		return idx, nil
	}
	p.mu.Unlock()

	body, err := doMetadataGETWithLimit(ctx, p.Client, p.Limiter, p.IndexURL, nil, gfriendsMetadataMaxBytes)
	if err != nil {
		return nil, err
	}
	var tree struct {
		Content map[string]map[string]string `json:"Content"`
	}
	if err := json.Unmarshal(body, &tree); err != nil {
		return nil, fmt.Errorf("%w: gfriends filetree", ErrLayoutChanged)
	}
	idx := make(map[string]string, 1024)
	for folder, entries := range tree.Content {
		for name, file := range entries {
			key := strings.ToLower(strings.TrimSpace(stripImageExt(strings.TrimSpace(name))))
			if key != "" {
				idx[key] = "/Content/" + url.PathEscape(folder) + "/" + escapeGfriendsFile(file)
			}
		}
	}
	p.mu.Lock()
	p.index = idx
	p.cachedAt = time.Now()
	p.mu.Unlock()
	return idx, nil
}

func (p *GfriendsProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if len(q.Performers) == 0 || strings.TrimSpace(p.IndexURL) == "" {
		return Candidate{}, ErrNotFound
	}
	idx, err := p.loadIndex(ctx)
	if err != nil {
		return Candidate{}, err
	}
	avatars := map[string]string{}
	var matched []string
	var firstAvatar string
	for _, perf := range q.Performers {
		trimmed := strings.TrimSpace(perf)
		want := strings.ToLower(trimmed)
		if rel, ok := idx[want]; ok {
			avatar := strings.TrimRight(p.BaseURL, "/") + rel
			avatars[trimmed] = avatar
			matched = append(matched, trimmed)
			if firstAvatar == "" {
				firstAvatar = avatar
			}
		}
	}
	if len(avatars) == 0 {
		return Candidate{}, ErrNotFound
	}
	return Candidate{
		ProviderID:       "people",
		ExternalID:       matched[0],
		Confidence:       0.90,
		CoverURL:         firstAvatar,
		Performers:       matched,
		PerformerAvatars: avatars,
	}, nil
}

// DownloadImageAsset downloads an http/https image (max 10 MiB, verified by
// http.DetectContentType) into assetsDir under a deterministic SHA-256-based
// filename (<prefix>-<hash16>.<ext>) without overwriting distinct existing files.
// Returns the safe basename (no directory separators) or an error.
func DownloadImageAsset(ctx context.Context, cli *http.Client, lim *HostRateLimiter, assetsDir, rawURL, prefix string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || assetsDir == "" {
		return "", errors.New("fetch: empty image URL or assets dir")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("fetch: unsupported image URL scheme")
	}
	if cli == nil {
		cli = NewSafeHTTPClient(10 * time.Second)
	}
	if lim != nil {
		if err := lim.Wait(ctx, strings.ToLower(u.Host)); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "MomoMyGo/"+version.Version)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/*;q=0.8")
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch: image http %d", resp.StatusCode)
	}
	const maxImageBytes = 10 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", errors.New("fetch: image empty or exceeds 10 MiB limit")
	}
	ct := http.DetectContentType(data)
	var ext string
	switch ct {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		return "", fmt.Errorf("fetch: rejected non-image content type %s", ct)
	}
	sum := sha256.Sum256(data)
	cleanPrefix := strings.TrimSpace(prefix)
	if cleanPrefix == "" {
		cleanPrefix = "cover"
	}
	name := cleanPrefix + "-" + hex.EncodeToString(sum[:8]) + ext
	if err := os.MkdirAll(assetsDir, 0o700); err != nil {
		return "", err
	}
	dst := filepath.Join(assetsDir, name)
	if st, err := os.Stat(dst); err == nil && !st.IsDir() {
		return name, nil
	}
	tmp, err := os.CreateTemp(assetsDir, ".momo-img-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		if st, serr := os.Stat(dst); serr == nil && !st.IsDir() {
			return name, nil
		}
		return "", err
	}
	return name, nil
}

// AmaneMakerDomains maps the 29 verified amane 0.30.0 official manufacturer
// keys plus Prestige/FALENO/DAHLIA to their canonical studio catalog labels.
var AmaneMakerDomains = map[string]string{
	"ATTACKERS":      "attackers.net",
	"BEFREE":         "befreebe.com",
	"BI":             "bi-av.com",
	"BIBIAN":         "bibian-av.com",
	"DAS":            "dasdas.jp",
	"EBODY":          "av-e-body.com",
	"FITCH":          "fitch-av.com",
	"HAJIME_KIKAKU":  "hajimekikaku.com",
	"HONNAKA":        "honnaka.jp",
	"HUNTER":         "hunter-av.com",
	"IDEA_POCKET":    "ideapocket.com",
	"KAWAII":         "kawaiikawaii.jp",
	"KIRAKIRA":       "kirakira-av.com",
	"MADONNA":        "madonna-av.com",
	"MIMAN":          "miman.jp",
	"MKO_LABO":       "mko-labo.com",
	"MOODYZ":         "moodyz.com",
	"MUKU":           "muku.tv",
	"MVG":            "mvg.jp",
	"NANPA_JAPAN":    "nanpa-japan.jp",
	"OPPAI":          "oppai-av.com",
	"OPERA":          "opera-av.com",
	"PREMIUM_BEAUTY": "premium-beauty.com",
	"ROOKIE":         "rookie-av.jp",
	"S1":             "s1s1s1.com",
	"TAMEIKEGORO":    "tameikegoro.jp",
	"TOSATSU":        "tosatsu.jp",
	"V":              "v-av.com",
	"WANZ_FACTORY":   "wanz-factory.com",
}

func stripImageExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return name[:len(name)-len(filepath.Ext(name))]
	default:
		return name
	}
}

func escapeGfriendsFile(file string) string {
	filePath, rawQuery, hasQuery := strings.Cut(file, "?")
	segs := strings.Split(filePath, "/")
	for i, seg := range segs {
		if unesc, err := url.PathUnescape(seg); err == nil {
			seg = unesc
		}
		segs[i] = url.PathEscape(seg)
	}
	out := strings.Join(segs, "/")
	if hasQuery {
		out += "?" + rawQuery
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
