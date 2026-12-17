package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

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

func doMetadataGET(ctx context.Context, cli *http.Client, lim *HostRateLimiter, rawURL string, headers map[string]string) ([]byte, error) {
	if cli == nil {
		cli = NewSafeHTTPClient(10 * time.Second)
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
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return nil, ErrUnauthorized
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return nil, ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch: http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func isChallengePage(body string) bool {
	low := strings.ToLower(body)
	return strings.Contains(low, "cf-browser-verification") ||
		strings.Contains(low, "challenge-platform") ||
		strings.Contains(low, "just a moment...") ||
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
	var lastErr error = ErrNotFound
	for _, m := range c.Members {
		if ctx.Err() != nil {
			return Candidate{}, ctx.Err()
		}
		if !m.SupportsNamespace(q.Namespace) {
			continue
		}
		cand, err := m.Lookup(ctx, q)
		if err == nil {
			cand.ProviderID = c.ProviderID
			return cand, nil
		}
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrNamespaceSkip) {
			lastErr = err
		}
	}
	return Candidate{}, lastErr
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
	BaseURL string
	Client  *http.Client
	Limiter *HostRateLimiter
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
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/videos/vod/movies/detail/-/dvd_id="+url.PathEscape(strings.ToLower(code))+"/json", nil)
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
	BaseURL string
	Client  *http.Client
	Limiter *HostRateLimiter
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
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/dyn/phpauto/movie_details/movie_id/"+url.PathEscape(code)+".json", nil)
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
		return Candidate{}, ErrUnauthorized
	}
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		base = "https://api.theporndb.net"
	}
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, base+"/scenes?parse="+url.QueryEscape(q.Code), map[string]string{
		"Authorization": "Bearer " + key,
	})
	if err != nil {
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
// pages. Bot-challenge or CAPTCHA responses return ErrUnauthorized immediately
// without bypassing.
type StructuredHTMLProvider struct {
	ProviderID    string
	Ver           string
	URLTemplate   string // contains %s placeholder for escaped code
	CodeTransform func(string) string
	Namespaces    map[string]bool
	StudioHint    string
	Confidence    float64
	Client        *http.Client
	Limiter       *HostRateLimiter
	HeaderFn      func() map[string]string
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

func (p *StructuredHTMLProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if p.URLTemplate == "" || strings.TrimSpace(q.Code) == "" {
		return Candidate{}, ErrNotFound
	}
	lookupCode := strings.TrimSpace(q.Code)
	if p.CodeTransform != nil {
		lookupCode = strings.TrimSpace(p.CodeTransform(lookupCode))
		if lookupCode == "" {
			return Candidate{}, ErrNamespaceSkip
		}
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	rawURL := fmt.Sprintf(p.URLTemplate, url.PathEscape(lookupCode))
	body, err := doMetadataGET(ctx, p.Client, p.Limiter, rawURL, hdrs)
	if err != nil {
		return Candidate{}, err
	}
	page := string(body)
	if isChallengePage(page) {
		return Candidate{}, ErrUnauthorized
	}
	cand := parseStructuredHTML(page)
	if cand.Title == "" {
		return Candidate{}, fmt.Errorf("%w: no structured title", ErrLayoutChanged)
	}
	if cand.Studio == "" {
		cand.Studio = p.StudioHint
	}
	cand.ProviderID = p.ProviderID
	cand.ExternalID = lookupCode
	cand.Confidence = p.Confidence
	if cand.Confidence <= 0 {
		cand.Confidence = 0.85
	}
	return cand, nil
}

var (
	reJSONLD   = regexp.MustCompile(`(?is)<script[^>]+type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	reNextData = regexp.MustCompile(`(?is)<script[^>]+id=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)
	reMetaOG   = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["'](og:title|og:description|og:image|description)["'][^>]+content=["']([^"']*)["'][^>]*>`)
)

func parseStructuredHTML(page string) Candidate {
	var cand Candidate
	for _, m := range reJSONLD.FindAllStringSubmatch(page, 4) {
		var obj map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(m[1])), &obj) != nil {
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
		if cand.Studio == "" {
			if b, ok := obj["brand"].(map[string]any); ok {
				if s, ok := b["name"].(string); ok {
					cand.Studio = strings.TrimSpace(s)
				}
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
		mergeNextDataCandidate(&cand, strings.TrimSpace(m[1]))
	}
	for _, m := range reMetaOG.FindAllStringSubmatch(page, 16) {
		key := strings.ToLower(m[1])
		val := strings.TrimSpace(html.UnescapeString(m[2]))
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
	return cand
}

// mergeNextDataCandidate extracts work fields from Next.js __NEXT_DATA__
// payloads (matching Peach sources/avbase.py pageProps.work structure).
func mergeNextDataCandidate(cand *Candidate, rawJSON string) {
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
	if json.Unmarshal([]byte(rawJSON), &root) != nil || root.Props.PageProps.Work == nil {
		return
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
	"HMN": "HONNAKA", "HND": "HONNAKA", "HNDS": "HONNAKA",
	"IPX": "IDEA_POCKET", "IPZZ": "IDEA_POCKET", "IPZ": "IDEA_POCKET",
	"CAWD": "KAWAII", "KAVR": "KAWAII", "BLK": "KIRAKIRA",
	"JUL": "MADONNA", "JUQ": "MADONNA", "JUX": "MADONNA", "JUR": "MADONNA",
	"MMND": "MIMAN", "MKON": "MKO_LABO",
	"MIDV": "MOODYZ", "MIDE": "MOODYZ", "MIRD": "MOODYZ", "MIAB": "MOODYZ", "MIMK": "MOODYZ",
	"MUDR": "MUKU", "MUKD": "MUKU", "MVSD": "MVG", "MVBD": "MVG",
	"NHDTB": "NANPA_JAPAN", "MEYD": "OPPAI", "PPPD": "OPPAI", "PPPE": "OPPAI",
	"PRED": "PREMIUM_BEAUTY", "PRTD": "PREMIUM_BEAUTY",
	"RKI": "ROOKIE", "SSIS": "S1", "SSNI": "S1", "SNIS": "S1", "SONE": "S1",
	"MEYD2": "TAMEIKEGORO", "T28": "TOSATSU", "VEC": "V", "WAAA": "WANZ_FACTORY", "WANZ": "WANZ_FACTORY",
}

func (p *AmaneOfficialProvider) ID() string      { return "amane_official" }
func (p *AmaneOfficialProvider) Version() string { return "1" }
func (p *AmaneOfficialProvider) SupportsNamespace(ns string) bool {
	return normFetchNS(ns) == identity.NamespaceStandard
}

// ResolveMaker returns the verified amane manufacturer key and official domain
// for code, or ("", "") if code's prefix does not map to a known amane maker.
func (p *AmaneOfficialProvider) ResolveMaker(code string) (makerKey, domain string) {
	prefix := strings.ToUpper(strings.TrimSpace(code))
	if idx := strings.IndexAny(prefix, "-_ 0123456789"); idx > 0 {
		prefix = prefix[:idx]
	}
	key, ok := AmanePrefixToMaker[prefix]
	if !ok {
		return "", ""
	}
	return key, AmaneMakerDomains[key]
}

func (p *AmaneOfficialProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	makerKey, domain := p.ResolveMaker(q.Code)
	if domain == "" {
		return Candidate{}, ErrNamespaceSkip
	}
	cid := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(q.Code), "-", ""))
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

	body, err := doMetadataGET(ctx, p.Client, p.Limiter, p.IndexURL, nil)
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
			key := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(name, ".jpg")))
			if key != "" {
				idx[key] = "/Content/" + url.PathEscape(folder) + "/" + file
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
	for _, perf := range q.Performers {
		want := strings.ToLower(strings.TrimSpace(perf))
		if rel, ok := idx[want]; ok {
			avatar := strings.TrimRight(p.BaseURL, "/") + rel
			return Candidate{
				ProviderID: "people",
				ExternalID: perf,
				Confidence: 0.90,
				CoverURL:   avatar,
				Performers: []string{perf},
			}, nil
		}
	}
	return Candidate{}, ErrNotFound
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

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
