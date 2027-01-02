package providers

import (
	"context"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"

	"encoding/json"
	"errors"
	"fmt"
	"html"

	"net/http"
	"net/url"

	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

const gfriendsMetadataMaxBytes = 32 << 20

// catalogNames keeps the first spelling of each name or tag in source order.
func catalogNames(values []string) []string {
	var out []string
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		name := strings.Join(strings.Fields(value), " ")
		key := strings.ToLower(name)
		if name != "" && name != "----" && !seen[key] {
			seen[key] = true
			out = append(out, name)
		}
	}
	return out
}

// catalogDate validates the calendar day before it can displace another source's date.
func catalogDate(raw string) string {
	value := strings.TrimSpace(raw)
	if i := strings.IndexAny(value, "T "); i > 0 {
		value = value[:i]
	}
	for _, layout := range []string{"2006-1-2", "2006/1/2", "2006年1月2日"} {
		if day, err := time.Parse(layout, value); err == nil && day.Year() > 0 {
			return day.Format(time.DateOnly)
		}
	}
	return ""
}

func normFetchNS(ns string) string {
	switch strings.ToLower(strings.TrimSpace(ns)) {
	case "", "std", "standard":
		return identity.NamespaceStandard
	case "fc2":
		return avidentity.NamespaceFC2
	case "uncensored":
		return avidentity.NamespaceUncensored
	case "amateur":
		return "amateur"
	case "western":
		return "western"
	default:
		return strings.ToLower(strings.TrimSpace(ns))
	}
}

// R18DevProvider reads structured metadata from the r18.dev JSON catalog.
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
	body, err := DoMetadataPage(ctx, p.Client, p.Limiter, base+"/videos/vod/movies/detail/-/dvd_id="+url.PathEscape(strings.ToLower(code))+"/json", hdrs)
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
	if strings.TrimSpace(wire.DVDID) == "" {
		id := strings.TrimSpace(wire.ContentID)
		if id == "" {
			return Candidate{}, ErrLayoutChanged
		}
		if !strings.EqualFold(id, formatDMMCID(code, "")) && !sameCatalogCode(id, code) {
			return Candidate{}, ErrNotFound
		}
	} else if !sameCatalogCode(wire.DVDID, code) {
		return Candidate{}, ErrNotFound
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
		ReleaseDate: catalogDate(wire.ReleaseDate),
		Synopsis:    strings.TrimSpace(wire.CommentEN),
		CoverURL:    strings.TrimSpace(wire.JacketFullURL),
		Performers:  catalogNames(perfs),
		Tags:        catalogNames(tags),
	}, nil
}

// OnePondoProvider reads 1pondo movie_details JSON for uncensored codes.
type OnePondoProvider struct {
	BaseURL  string
	Client   *http.Client
	Limiter  *HostRateLimiter
	HeaderFn func() map[string]string
}

var reOnePondo = regexp.MustCompile(`^\d{6}[_-]\d{2,4}$`)
var onePondoEvidence = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])1pon(?:do)?(?:[^a-z0-9]|$)|一本道`)

func (p *OnePondoProvider) ID() string      { return "onepondo" }
func (p *OnePondoProvider) Version() string { return "1" }
func (p *OnePondoProvider) SupportsNamespace(ns string) bool {
	return normFetchNS(ns) == avidentity.NamespaceUncensored
}

// SupportsQuery requires a local publisher hint because several catalogs share the same date identifiers.
func (p *OnePondoProvider) SupportsQuery(q LookupQuery) bool {
	return reOnePondo.MatchString(strings.TrimSpace(q.Code)) && onePondoEvidence.MatchString(q.FilePath)
}

// Lookup reads the matching article without sending local path hints to the site.
func (p *OnePondoProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if !p.SupportsQuery(q) {
		return Candidate{}, ErrNamespaceSkip
	}
	code := strings.ReplaceAll(strings.TrimSpace(q.Code), "-", "_")
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		base = "https://www.1pondo.tv"
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	body, err := DoMetadataPage(ctx, p.Client, p.Limiter, base+"/dyn/phpauto/movie_details/movie_id/"+url.PathEscape(code)+".json", hdrs)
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
	if strings.ReplaceAll(strings.TrimSpace(wire.MovieID), "-", "_") != code {
		return Candidate{}, ErrNotFound
	}
	title := firstNonEmpty(wire.TitleEN, wire.Title)
	if title == "" {
		return Candidate{}, ErrNotFound
	}
	perfs := catalogNames(wire.Actresses)
	if len(perfs) == 0 && strings.TrimSpace(wire.Actor) != "" {
		perfs = catalogNames(strings.Split(wire.Actor, ","))
	}
	return Candidate{
		ProviderID:  "category",
		ExternalID:  code,
		Confidence:  0.93,
		Title:       title,
		Studio:      "1pondo",
		Series:      strings.TrimSpace(wire.Series),
		ReleaseDate: catalogDate(wire.Release),
		Synopsis:    strings.TrimSpace(wire.Desc),
		CoverURL:    strings.TrimSpace(wire.MovieThumb),
		Performers:  perfs,
		Tags:        catalogNames(wire.UCNAME),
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
	body, err := DoMetadataGET(ctx, p.Client, p.Limiter, base+"/scenes?parse="+url.QueryEscape(q.Code), map[string]string{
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
		ExternalID:  strings.TrimSpace(sc.ID),
		Confidence:  0.92,
		Title:       strings.TrimSpace(sc.Title),
		Studio:      strings.TrimSpace(sc.Site.Name),
		ReleaseDate: catalogDate(sc.Date),
		Synopsis:    strings.TrimSpace(sc.Description),
		CoverURL:    strings.TrimSpace(sc.Poster),
		Performers:  catalogNames(perfs),
		Tags:        catalogNames(tags),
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
	VerifyCodeMatch   bool // require positive item identity on search-to-detail lookups
	RequireHeader     bool // require a manual cookie or an approved login for this URL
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

var makerPrefix = regexp.MustCompile(`^([A-Z]+)[-_]?\d+$`)
var mgStageCode = regexp.MustCompile(`(?i)^(?:[0-9]{3}[a-z]{2,8}|SIRO|STP|STN)[-_]?\d+$`)

// officialSite chooses at most one publisher. Known codes take precedence over directory names.
func officialSite(q LookupQuery) string {
	if _, _, domain := resolveAmanePrefix(q.Code); domain != "" {
		return "amane_official"
	}
	code := strings.ToUpper(strings.TrimSpace(q.Code))
	if m := makerPrefix.FindStringSubmatch(code); len(m) == 2 {
		switch m[1] {
		case "ABP", "ABF", "ABW", "ABS", "AKA", "DOCP", "DIC", "FIR", "FIV", "HRV", "JBS", "KBI", "LXVS", "ONEZ", "PPT", "PXH", "SGA", "TRE", "YRH", "YRZ":
			return "prestige"
		case "FSDSS", "FCDSS", "FNS", "MGOLD", "JIMMY":
			return "faleno"
		case "DLDSS":
			return "dahlia"
		}
	}
	if mgStageCode.MatchString(code) {
		return ""
	}
	var name string
	for _, word := range strings.FieldsFunc(strings.ToLower(q.FilePath), func(r rune) bool { return strings.ContainsRune(`/\-_ .[]()`, r) }) {
		if word == "プレステージ" {
			word = "prestige"
		}
		switch word {
		case "prestige", "faleno", "dahlia":
			if name != "" && word != name {
				return ""
			}
			name = word
		}
	}
	return name
}

// SupportsQuery applies a site's narrower routing rules before any lookup or verification wait.
func (p *StructuredHTMLProvider) SupportsQuery(q LookupQuery) bool {
	if p.QueryPerformer {
		return len(q.Performers) > 0
	}
	if strings.TrimSpace(q.Code) == "" {
		return false
	}
	switch p.ProviderID {
	case "prestige", "faleno", "dahlia":
		return officialSite(q) == p.ProviderID
	case "mgstage":
		return mgStageCode.MatchString(q.Code) || normFetchNS(q.Namespace) == "amateur"
	case "dmm":
		return normFetchNS(q.Namespace) == identity.NamespaceStandard && !mgStageCode.MatchString(q.Code)
	}
	return true
}

// Lookup fetches and parses structured HTML metadata for q.Code, or iterates
// every distinct performer in q.Performers when QueryPerformer is true.
// Returns: normalized Candidate or a classified fetch error.
func (p *StructuredHTMLProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	return p.LookupVerified(ctx, q, "")
}

// LookupVerified checks a user-approved detail page before navigating back to a search.
// The site, route and requested code must still agree. Other queries use the regular entry point.
func (p *StructuredHTMLProvider) LookupVerified(ctx context.Context, q LookupQuery, target string) (Candidate, error) {
	if !p.SupportsQuery(q) {
		return Candidate{}, ErrNamespaceSkip
	}
	if p.URLTemplate == "" {
		return Candidate{}, ErrNotFound
	}
	var hdrs map[string]string
	if p.HeaderFn != nil {
		hdrs = p.HeaderFn()
	}
	conf := p.Confidence
	if conf <= 0 {
		conf = 0.85
	}
	if p.QueryPerformer {
		avatars := map[string]string{}
		var matched []string
		var firstAvatar string
		var lastErr error = ErrNotFound
		for _, perf := range catalogNames(q.Performers) {
			if err := ctx.Err(); err != nil {
				return Candidate{}, err
			}
			cand, err := p.lookupSingle(ctx, perf, hdrs, true, "")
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
	if p.ProviderID != "javdb" || !p.VerifyCodeMatch || p.SearchLinkPattern == nil || !javDBDetail.MatchString(target) {
		target = ""
	}
	cand, err := p.lookupSingle(ctx, strings.TrimSpace(q.Code), hdrs, false, target)
	if err != nil {
		return Candidate{}, err
	}
	if cand.Studio == "" {
		cand.Studio = p.StudioHint
	}
	cand.ProviderID = p.ProviderID
	cand.Confidence = conf
	if normFetchNS(q.Namespace) == avidentity.NamespaceFC2 {
		// A credit alone cannot establish a canonical performer or studio.
		cand.Performers = nil
		cand.Studio = ""
		cand.StudioLogoURL = ""
	}
	if p.ProviderID == "mgstage" {
		cand.Performers = nil
	}
	return cand, nil
}

func formatTemplateURL(tmpl, value string) string {
	escaped := url.PathEscape(value)
	if ph := strings.Index(tmpl, "%s"); ph >= 0 && strings.IndexByte(tmpl[:ph], '?') >= 0 {
		escaped = url.QueryEscape(value)
	}
	return fmt.Sprintf(tmpl, escaped)
}

// catalogDocument removes unrelated controls before reading item fields and identifies explicit soft misses.
func catalogDocument(page string, site, target string) (*xhtml.Node, error) {
	if RequiresConfirmation(site, page) {
		return nil, &ChallengeError{SiteID: site, URL: target, Status: http.StatusOK, IsChallenge: true}
	}
	root, err := xhtml.Parse(strings.NewReader(page))
	if err != nil {
		return nil, ErrLayoutChanged
	}
	var remove []*xhtml.Node
	var password, hasHeading bool
	for n := range root.Descendants() {
		if n.Type != xhtml.ElementNode {
			continue
		}
		switch n.Data {
		case "nav", "template", "footer", "aside", "style", "noscript":
			remove = append(remove, n)
		case "script":
			if typ := fc2Attr(n, "type"); typ != "application/ld+json" && typ != "application/json" {
				remove = append(remove, n)
			}
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
				remove = append(remove, n)
				break
			}
		}
	}
	for _, n := range remove {
		if n.Parent != nil {
			n.Parent.RemoveChild(n)
		}
	}
	var visible strings.Builder
	for n := range root.Descendants() {
		if n.Type == xhtml.TextNode && n.Parent != nil && n.Parent.Data != "script" {
			visible.WriteString(n.Data)
			visible.WriteByte(' ')
			continue
		}
		if n.Type != xhtml.ElementNode {
			continue
		}
		switch n.Data {
		case "input":
			if strings.EqualFold(fc2Attr(n, "type"), "password") {
				password = true
			}
		case "h1", "title", "p", "h2":
			text := strings.ToLower(strings.Join(strings.Fields(fc2Text(n)), " "))
			switch strings.TrimRight(text, ".。!！") {
			case "no results found", "no results", "item no longer available", "404", "404 not found", "page not found", "找不到結果", "没有找到结果", "查無結果", "該当する作品はありません":
				return nil, ErrNotFound
			case "login", "sign in", "log in", "ログイン", "登录", "登入":
				if n.Data == "h1" || n.Data == "title" {
					return nil, ErrUnauthorized
				}
			default:
				hasHeading = hasHeading || n.Data == "h1" && text != ""
			}
		}
		if fc2Attr(n, "id") == "challenge-form" || fc2Attr(n, "id") == "cf-browser-verification" {
			return nil, &ChallengeError{SiteID: site, URL: target, Status: 200, IsChallenge: true}
		}
	}
	if password && !hasHeading {
		return nil, ErrUnauthorized
	}
	if IsChallengePage(visible.String()) {
		return nil, &ChallengeError{SiteID: site, URL: target, Status: 200, IsChallenge: true}
	}
	return root, nil
}

// catalogHTML keeps only item-bearing markup for the structured-data and search-link parsers.
func catalogHTML(page, site, target string) (string, error) {
	root, err := catalogDocument(page, site, target)
	if err != nil {
		return "", err
	}
	var cleaned strings.Builder
	if xhtml.Render(&cleaned, root) != nil {
		return "", ErrLayoutChanged
	}
	return cleaned.String(), nil
}

// lookupSingle follows a bounded list of same-origin detail links and checks the selected identity.
func (p *StructuredHTMLProvider) lookupSingle(ctx context.Context, lookupCode string, hdrs map[string]string, isPerformer bool, verified string) (Candidate, error) {
	if lookupCode == "" {
		return Candidate{}, ErrNotFound
	}
	requested := lookupCode
	if p.CodeTransform != nil {
		lookupCode = strings.TrimSpace(p.CodeTransform(lookupCode))
		if lookupCode == "" {
			return Candidate{}, ErrNamespaceSkip
		}
	}
	rawURL := formatTemplateURL(p.URLTemplate, lookupCode)
	if p.RequireHeader && strings.TrimSpace(hdrs["Cookie"]) == "" && !HasMetadataLogin(ctx, rawURL) {
		return Candidate{}, ErrMissingCredential
	}
	var directDetail bool
	read := func(target string) (string, error) {
		var body []byte
		var err error
		if p.ProviderID == "javdb" && p.VerifyCodeMatch && p.SearchLinkPattern != nil {
			var final string
			body, final, err = DoMetadataDetail(ctx, p.Client, p.Limiter, target, hdrs)
			if err == nil && final != "" && final != target {
				if !javDBDetail.MatchString(strings.TrimSuffix(final, "/")) {
					return "", &ChallengeError{SiteID: p.ProviderID, URL: target, IsChallenge: true}
				}
				directDetail = target == rawURL
			}
		} else {
			body, err = DoMetadataPage(ctx, p.Client, p.Limiter, target, hdrs)
		}
		if err != nil {
			var ce *ChallengeError
			if errors.As(err, &ce) && ce.SiteID == "" {
				cp := *ce
				cp.SiteID = p.ProviderID
				if cp.URL == "" {
					cp.URL = target
				}
				return "", &cp
			}
			return "", err
		}
		// WebView serializes the DOM as UTF-8 even when the original charset tag survives.
		if PageRenderer(ctx) != nil {
			return catalogHTML(string(body), p.ProviderID, target)
		}
		return catalogHTML(decodeHTMLBytes(body, p.DecodeEUCJP), p.ProviderID, target)
	}
	parsePage := func(doc string) (Candidate, error) {
		cand, hadParseErr := parseStructuredHTMLWithStatus(doc, p.ProviderID)
		if cand.Title == "" && (!isPerformer || cand.CoverURL == "") {
			if hadParseErr {
				return Candidate{}, fmt.Errorf("%w: malformed structured metadata", ErrLayoutChanged)
			}
			return Candidate{}, ErrLayoutChanged
		}
		if isPerformer && p.SearchLinkPattern != nil {
			if cand.Title == "" || !strings.EqualFold(strings.Join(strings.Fields(cand.Title), " "), strings.Join(strings.Fields(requested), " ")) {
				return Candidate{}, ErrNotFound
			}
			if cand.CoverURL == "" {
				return Candidate{}, ErrLayoutChanged
			}
		} else if !isPerformer {
			if p.ProviderID == "dmm" {
				for _, m := range reJSONLD.FindAllStringSubmatch(doc, 4) {
					var item struct {
						SKU     string `json:"sku"`
						Product string `json:"productID"`
					}
					if json.Unmarshal([]byte(m[1]), &item) == nil {
						for _, id := range []string{strings.TrimSpace(item.SKU), strings.TrimSpace(item.Product)} {
							if id != "" && !strings.EqualFold(id, lookupCode) && !sameCatalogCode(id, requested) {
								return Candidate{}, ErrNotFound
							}
						}
					}
				}
			}
			if p.VerifyCodeMatch || slices.Contains([]string{"dmm", "javbus", "mgstage", "avbase", "avsox", "fc2_product", "javarchive", "amane_official", "prestige", "faleno", "dahlia"}, p.ProviderID) {
				match, known := detailMatchesRequestedCode(doc, cand.Title, requested)
				if known && !match {
					return Candidate{}, ErrNotFound
				}
				if p.VerifyCodeMatch && !known {
					return Candidate{}, ErrLayoutChanged
				}
			}
		}
		cand.ExternalID = lookupCode
		return cand, nil
	}
	var lastErr error = ErrNotFound
	if verified != "" {
		page, err := read(verified)
		var cand Candidate
		if err == nil {
			cand, err = parsePage(page)
		}
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrLayoutChanged) {
			return cand, err
		}
		lastErr = err
	}
	page, err := read(rawURL)
	if err != nil {
		return Candidate{}, err
	}
	if directDetail {
		return parsePage(page)
	}
	// Multi-step search-to-detail resolution for catalogs whose entry point is
	// a search listing page (e.g. JavDB, AVSOX, minnano-av).
	if p.SearchLinkPattern != nil {
		matches := p.SearchLinkPattern.FindAllStringSubmatch(page, 20)
		if len(matches) == 0 {
			return Candidate{}, ErrLayoutChanged
		}
		maxCandidates := 1
		if p.VerifyCodeMatch || isPerformer {
			maxCandidates = 5
		}
		baseU, berr := url.Parse(rawURL)
		if berr != nil {
			return Candidate{}, ErrNotFound
		}
		seenLinks := map[string]bool{}
		tried := 0
		if verified != "" {
			seenLinks[verified] = true
			tried++
		}
		for _, m := range matches {
			if len(m) < 2 || strings.TrimSpace(m[1]) == "" {
				continue
			}
			refU, rerr := url.Parse(html.UnescapeString(strings.TrimSpace(m[1])))
			if rerr != nil {
				continue
			}
			detailU := baseU.ResolveReference(refU)
			if detailU.User != nil || detailU.Scheme != baseU.Scheme || !strings.EqualFold(detailU.Host, baseU.Host) {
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
			dPage, derr := read(target)
			if derr != nil {
				if !errors.Is(derr, ErrNotFound) {
					lastErr = derr
				}
				if errors.Is(derr, ErrUnauthorized) || errors.Is(derr, ErrAccessBlocked) || errors.Is(derr, ErrRateLimited) || ctx.Err() != nil {
					return Candidate{}, derr
				}
				continue
			}
			cand, perr := parsePage(dPage)
			if perr != nil {
				if !errors.Is(perr, ErrNotFound) {
					lastErr = perr
				}
				continue
			}
			return cand, nil
		}
		if tried == 0 {
			return Candidate{}, ErrLayoutChanged
		}
		return Candidate{}, lastErr
	}
	return parsePage(page)
}

// sameCatalogCode compares canonical codes while retaining namespace boundaries.
func sameCatalogCode(a, b string) bool {
	left, right := identity.ParseCode(a), identity.ParseCode(b)
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) || left.Matched && right.Matched && left.Namespace == right.Namespace && left.Code == right.Code
}

// detailMatchesRequestedCode distinguishes missing identity from an explicit different code.
func detailMatchesRequestedCode(page, title, requestedCode string) (bool, bool) {
	want := identity.ParseCode(strings.ReplaceAll(requestedCode, "/", " "))
	if !want.Matched {
		return false, false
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
					return got.Namespace == want.Namespace && strings.EqualFold(got.Code, want.Code), true
				}
			}
		}
		return false, false
	}
	if m, ok := checkKV(rePanelBlockKV, 48); ok {
		return m, true
	}
	if m, ok := checkKV(reTableKV, 64); ok {
		return m, true
	}
	if m, ok := checkKV(reSpanHeaderKV, 48); ok {
		return m, true
	}
	if got := identity.ParseCode(strings.ReplaceAll(title, "/", " ")); got.Matched {
		return got.Namespace == want.Namespace && strings.EqualFold(got.Code, want.Code), true
	}
	return false, false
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
	reDateISO      = regexp.MustCompile(`\b\d{4}(?:[-/]\d{1,2}[-/]\d{1,2}\b|年\d{1,2}月\d{1,2}日)`)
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
	cand, _ := parseStructuredHTMLWithStatus(page, "")
	return cand
}

// parseStructuredHTMLWithStatus reads structured fields first and fills gaps from visible metadata.
func parseStructuredHTMLWithStatus(page, site string) (Candidate, bool) {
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
				cand.ReleaseDate = catalogDate(s)
				if site == "dmm" {
					if stamp, err := time.Parse(time.RFC3339, strings.TrimSpace(s)); err == nil {
						cand.ReleaseDate = stamp.In(time.FixedZone("JST", 9*3600)).Format(time.DateOnly)
					}
				}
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
			cand.Performers = structuredNames(obj["actor"], false)
		}
		if len(cand.Tags) == 0 {
			cand.Tags = structuredNames(obj["keywords"], true)
			if len(cand.Tags) == 0 {
				cand.Tags = structuredNames(obj["genre"], true)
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
	cand.Performers = catalogNames(cand.Performers)
	cand.Tags = catalogNames(cand.Tags)
	return cand, hadParseErr
}

// structuredNames handles JSON-LD strings, named objects and arrays without splitting person names.
func structuredNames(raw any, tags bool) []string {
	items, ok := raw.([]any)
	if !ok {
		items = []any{raw}
	}
	var values []string
	for _, item := range items {
		if obj, ok := item.(map[string]any); ok {
			item = obj["name"]
		}
		if name, ok := item.(string); ok {
			name = html.UnescapeString(name)
			if tags {
				values = append(values, strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune(",，、", r) })...)
			} else {
				values = append(values, name)
			}
		}
	}
	return catalogNames(values)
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
				cand.ReleaseDate = catalogDate(reDateISO.FindString(v))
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
		cand.ReleaseDate = catalogDate(w.MinDate)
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

// AmaneOfficialProvider routes standard catalog codes to the matching studio domain.
type AmaneOfficialProvider struct {
	BaseURLOverride string
	Client          *http.Client
	Limiter         *HostRateLimiter
}

// AmanePrefixToMaker maps studio release prefixes to keys in AmaneMakerDomains.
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

	body, err := DoMetadataGETWithLimit(ctx, p.Client, p.Limiter, p.IndexURL, nil, gfriendsMetadataMaxBytes)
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
	performers := catalogNames(q.Performers)
	if len(performers) == 0 || strings.TrimSpace(p.IndexURL) == "" {
		return Candidate{}, ErrNotFound
	}
	idx, err := p.loadIndex(ctx)
	if err != nil {
		return Candidate{}, err
	}
	avatars := map[string]string{}
	var matched []string
	var firstAvatar string
	for _, trimmed := range performers {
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

// AmaneMakerDomains maps the supported amane manufacturer keys to studio catalog hosts.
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
