// Package fetch implements Momo MyGo's Peach-compatible metadata Fetch engine,
// 8-category source capability matrix, TTL caching, field-priority merger with
// lock protection, conflict routing to Review Queue, and undoable provenance.
package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/nfo"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// Provider error classifications matching PLAN.md §6.2.
var (
	ErrNotFound          = errors.New("fetch: not found")
	ErrUnauthorized      = errors.New("fetch: authorization required or rejected")
	ErrMissingCredential = fmt.Errorf("%w: credential not configured", ErrUnauthorized)
	ErrAccessBlocked     = errors.New("fetch: access blocked or verification required")
	ErrRateLimited       = errors.New("fetch: rate limited")
	ErrLayoutChanged     = errors.New("fetch: unexpected upstream structure")
	ErrNamespaceSkip     = errors.New("fetch: namespace not handled by provider")
)

// AmaneOfficialMakers lists the 29 official manufacturer keys verified in
// Peach commit 945ae9b (amane 0.30.0).
var AmaneOfficialMakers = []string{
	"ATTACKERS", "BEFREE", "BI", "BIBIAN", "DAS", "EBODY", "FITCH",
	"HAJIME_KIKAKU", "HONNAKA", "HUNTER", "IDEA_POCKET", "KAWAII", "KIRAKIRA",
	"MADONNA", "MIMAN", "MKO_LABO", "MOODYZ", "MUKU", "MVG", "NANPA_JAPAN",
	"OPPAI", "OPERA", "PREMIUM_BEAUTY", "ROOKIE", "S1", "TAMEIKEGORO",
	"TOSATSU", "V", "WANZ_FACTORY",
}

// LookupQuery describes a single work or performer metadata lookup.
type LookupQuery struct {
	MediaID    identity.MediaID
	Namespace  string
	Code       string
	FilePath   string
	RootPath   string
	Performers []string
}

// Candidate holds normalized metadata fields returned by one Provider.
type Candidate struct {
	ProviderID       string            `json:"providerId"`
	ExternalID       string            `json:"externalId"`
	Confidence       float64           `json:"confidence"`
	Title            string            `json:"title"`
	Studio           string            `json:"studio"`
	Series           string            `json:"series"`
	ReleaseDate      string            `json:"releaseDate"`
	Synopsis         string            `json:"synopsis"`
	CoverURL         string            `json:"coverUrl"`
	StudioLogoURL    string            `json:"studioLogoUrl,omitempty"`
	Performers       []string          `json:"performers"`
	PerformerAvatars map[string]string `json:"performerAvatars,omitempty"`
	Tags             []string          `json:"tags"`
}

// FieldMap converts non-empty candidate fields into a flat map for Review UI comparison.
func (c Candidate) FieldMap() map[string]string {
	m := map[string]string{}
	if c.Title != "" {
		m["title"] = c.Title
	}
	if c.Studio != "" {
		m["studio"] = c.Studio
	}
	if c.Series != "" {
		m["series"] = c.Series
	}
	if c.ReleaseDate != "" {
		m["release_date"] = c.ReleaseDate
	}
	if c.Synopsis != "" {
		m["synopsis"] = c.Synopsis
	}
	if len(c.Performers) > 0 {
		m["performers"] = strings.Join(c.Performers, ", ")
	}
	if len(c.Tags) > 0 {
		m["tags"] = strings.Join(c.Tags, ", ")
	}
	return m
}

// Provider is the plural boundary for metadata source adapters.
type Provider interface {
	ID() string
	Version() string
	SupportsNamespace(ns string) bool
	Lookup(ctx context.Context, q LookupQuery) (Candidate, error)
}

// DefaultProviders returns the 8-category Peach-compatible capability matrix
// matching design/Fetch.html and doc/en-us/upstream.md.
// Notes: Optional amane sources and API-key-gated regional catalogs start
// disabled by default; credentials are never stored in media.db.
func DefaultProviders() []storage.FetchProviderRecord {
	return []storage.FetchProviderRecord{
		{
			ProviderID:   "official",
			Category:     "official",
			Name:         "Official studio catalogs",
			SourcesDesc:  "amane 29 studio adapters · Prestige · FALENO · DAHLIA",
			Capabilities: []string{"Work", "Cover", "Studio", "Series"},
			AccessMode:   "public",
			Enabled:      false,
			Priority:     10,
			HealthStatus: "unverified",
		},
		{
			ProviderID:   "general",
			Category:     "general",
			Name:         "General metadata",
			SourcesDesc:  "r18.dev · DMM / FANZA · AVBase · JavBus · JavDB",
			Capabilities: []string{"Work", "Cover", "Tags", "Cast"},
			AccessMode:   "rate_capped",
			Enabled:      false,
			Priority:     20,
			HealthStatus: "unverified",
		},
		{
			ProviderID:   "category",
			Category:     "category",
			Name:         "Category-specific catalogs",
			SourcesDesc:  "MGStage · 1pondo · AVSOX",
			Capabilities: []string{"Work", "Cover", "Tags"},
			AccessMode:   "namespace",
			Enabled:      false,
			Priority:     30,
			HealthStatus: "unverified",
		},
		{
			ProviderID:   "fc2",
			Category:     "fc2",
			Name:         "FC2 catalogs",
			SourcesDesc:  "FC2 product page · FC2CMADB · FC2PPV-DB · JAVten · JavArchive",
			Capabilities: []string{"Work", "Cover", "Creator"},
			AccessMode:   "namespace",
			Enabled:      false,
			Priority:     40,
			HealthStatus: "unverified",
		},
		{
			ProviderID:   "amane_opt",
			Category:     "amane_opt",
			Name:         "Optional amane sources",
			SourcesDesc:  "FC2Club · FreeJavBT · AIRAV (off by default, matching Peach)",
			Capabilities: []string{"Work", "Aliases"},
			AccessMode:   "opt_in",
			Enabled:      false,
			Priority:     50,
			HealthStatus: "disabled",
		},
		{
			ProviderID:   "western",
			Category:     "western",
			Name:         "Regional catalogs",
			SourcesDesc:  "Vixen Media Group · StashDB · ThePornDB",
			Capabilities: []string{"Work", "Performer", "Cover"},
			AccessMode:   "api_key",
			Enabled:      false,
			Priority:     60,
			HealthStatus: "disabled",
		},
		{
			ProviderID:   "people",
			Category:     "people",
			Name:         "Performers & identities",
			SourcesDesc:  "Seesaa Wiki · av_neme · minnano-av · AVWikiDB · Instagram · Gfriends",
			Capabilities: []string{"Performer", "Aliases", "Avatar"},
			AccessMode:   "public",
			Enabled:      false,
			Priority:     70,
			HealthStatus: "unverified",
		},
		{
			ProviderID:   "custom",
			Category:     "custom",
			Name:         "Custom metadata API",
			SourcesDesc:  "User-authorized JSON catalog endpoint (<base>/<code>.json)",
			Capabilities: []string{"Work", "Cover", "Cast", "Tags"},
			AccessMode:   "api_key",
			Enabled:      false,
			Priority:     80,
			HealthStatus: "disabled",
		},
		{
			ProviderID:   "local",
			Category:     "local",
			Name:         "Local NFO & sidecar",
			SourcesDesc:  "Companion Kodi / Jellyfin / Peach .nfo files",
			Capabilities: []string{"Work", "Cast", "Tags"},
			AccessMode:   "local",
			Enabled:      true,
			Priority:     5,
			HealthStatus: "ready",
		},
	}
}

// LocalSidecarProvider enriches metadata from companion .nfo files beside local media.
type LocalSidecarProvider struct{}

func (LocalSidecarProvider) ID() string                    { return "local" }
func (LocalSidecarProvider) Version() string               { return "1" }
func (LocalSidecarProvider) SupportsNamespace(string) bool { return true }
func (LocalSidecarProvider) Lookup(_ context.Context, q LookupQuery) (Candidate, error) {
	if q.FilePath == "" || q.RootPath == "" {
		return Candidate{}, ErrNotFound
	}
	nfoPath := nfo.FindCompanionNFO(q.FilePath, q.RootPath)
	if nfoPath == "" {
		return Candidate{}, ErrNotFound
	}
	raw, err := os.ReadFile(nfoPath)
	if err != nil {
		return Candidate{}, ErrNotFound
	}
	meta, err := nfo.Parse(bytes.NewReader(raw))
	if err != nil {
		return Candidate{}, fmt.Errorf("%w: %v", ErrLayoutChanged, err)
	}
	perfs := make([]string, 0, len(meta.Performers))
	for _, p := range meta.Performers {
		perfs = append(perfs, p.Name)
	}
	return Candidate{
		ProviderID:  "local",
		ExternalID:  meta.Code,
		Confidence:  0.95,
		Title:       meta.Title,
		Studio:      meta.Studio,
		Series:      meta.Series,
		ReleaseDate: meta.ReleaseDate,
		Synopsis:    meta.Synopsis,
		Performers:  perfs,
		Tags:        meta.Tags,
	}, nil
}

// JSONCatalogProvider queries a structured JSON catalog endpoint (compatible
// with r18.dev / official studio JSON responses and contract test fixtures).
type JSONCatalogProvider struct {
	ProviderID string
	Ver        string
	BaseURL    string
	BaseURLFn  func() string
	Namespaces map[string]bool
	APIKey     string
	APIKeyFn   func() string
	Client     *http.Client
	Limiter    *HostRateLimiter
}

func (p *JSONCatalogProvider) ID() string      { return p.ProviderID }
func (p *JSONCatalogProvider) Version() string { return p.Ver }
func (p *JSONCatalogProvider) SupportsNamespace(ns string) bool {
	if len(p.Namespaces) == 0 {
		return true
	}
	return p.Namespaces[ns]
}

// Lookup fetches JSON metadata for q.Code, classifying HTTP 401/403, 404, 429,
// and malformed payloads cleanly without bypassing access controls.
func (p *JSONCatalogProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	if !p.SupportsNamespace(q.Namespace) {
		return Candidate{}, ErrNamespaceSkip
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if p.BaseURLFn != nil {
		if dynamic := strings.TrimSpace(p.BaseURLFn()); dynamic != "" {
			baseURL = dynamic
		}
	}
	if baseURL == "" || strings.TrimSpace(q.Code) == "" {
		return Candidate{}, ErrNotFound
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || (parsedBase.Scheme != "http" && parsedBase.Scheme != "https") {
		return Candidate{}, fmt.Errorf("%w: invalid endpoint URL", ErrLayoutChanged)
	}
	if p.Limiter != nil {
		if err := p.Limiter.Wait(ctx, strings.ToLower(parsedBase.Host)); err != nil {
			return Candidate{}, err
		}
	}
	cli := p.Client
	if cli == nil {
		cli = NewSafeHTTPClient(10 * time.Second)
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(q.Code) + ".json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Candidate{}, err
	}
	apiKey := strings.TrimSpace(p.APIKey)
	if p.APIKeyFn != nil {
		if k := strings.TrimSpace(p.APIKeyFn()); k != "" {
			apiKey = k
		}
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := cli.Do(req)
	if err != nil {
		return Candidate{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return Candidate{}, ErrUnauthorized
	case http.StatusNotFound:
		return Candidate{}, ErrNotFound
	case http.StatusTooManyRequests:
		return Candidate{}, ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Candidate{}, fmt.Errorf("fetch: http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return Candidate{}, err
	}
	var wire struct {
		ID          string   `json:"id"`
		Title       string   `json:"title"`
		Studio      string   `json:"studio"`
		Series      string   `json:"series"`
		ReleaseDate string   `json:"release_date"`
		Synopsis    string   `json:"synopsis"`
		CoverURL    string   `json:"cover_url"`
		Performers  []string `json:"performers"`
		Tags        []string `json:"tags"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Candidate{}, fmt.Errorf("%w: invalid json", ErrLayoutChanged)
	}
	if wire.Title == "" && wire.Studio == "" && wire.ReleaseDate == "" && len(wire.Performers) == 0 {
		return Candidate{}, fmt.Errorf("%w: empty metadata payload", ErrLayoutChanged)
	}
	return Candidate{
		ProviderID:  p.ProviderID,
		ExternalID:  wire.ID,
		Confidence:  0.96,
		Title:       strings.TrimSpace(wire.Title),
		Studio:      strings.TrimSpace(wire.Studio),
		Series:      strings.TrimSpace(wire.Series),
		ReleaseDate: strings.TrimSpace(wire.ReleaseDate),
		Synopsis:    strings.TrimSpace(wire.Synopsis),
		CoverURL:    strings.TrimSpace(wire.CoverURL),
		Performers:  wire.Performers,
		Tags:        wire.Tags,
	}, nil
}

// GraphQLProvider queries an API-key-gated GraphQL catalog (such as StashDB)
// only when the user has explicitly supplied an API key.
type GraphQLProvider struct {
	ProviderID string
	Endpoint   string
	APIKey     string
	APIKeyFn   func() string
	Client     *http.Client
	Limiter    *HostRateLimiter
}

func (p *GraphQLProvider) ID() string      { return p.ProviderID }
func (p *GraphQLProvider) Version() string { return "1" }
func (p *GraphQLProvider) SupportsNamespace(ns string) bool {
	return ns == "western" || ns == "local" || ns == ""
}

func (p *GraphQLProvider) resolveAPIKey() string {
	if p.APIKeyFn != nil {
		if k := strings.TrimSpace(p.APIKeyFn()); k != "" {
			return k
		}
	}
	return strings.TrimSpace(p.APIKey)
}

func (p *GraphQLProvider) Lookup(ctx context.Context, q LookupQuery) (Candidate, error) {
	apiKey := p.resolveAPIKey()
	if apiKey == "" {
		return Candidate{}, ErrMissingCredential
	}
	if p.Endpoint == "" || q.Code == "" {
		return Candidate{}, ErrNotFound
	}
	if u, err := url.Parse(p.Endpoint); err == nil {
		if err := p.Limiter.Wait(ctx, strings.ToLower(u.Host)); err != nil {
			return Candidate{}, err
		}
	}
	cli := p.Client
	if cli == nil {
		cli = NewSafeHTTPClient(10 * time.Second)
	}
	payload, _ := json.Marshal(map[string]any{
		"query":     `query($code:String!){ findScene(code:$code){ id title details release_date images{url} studio{name} performers{ name performer{name} } tags{name} } }`,
		"variables": map[string]string{"code": q.Code},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return Candidate{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("ApiKey", apiKey)
	resp, err := cli.Do(req)
	if err != nil {
		return Candidate{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Candidate{}, ErrUnauthorized
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return Candidate{}, ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Candidate{}, fmt.Errorf("fetch: graphql http %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			FindScene *struct {
				ID          string `json:"id"`
				Title       string `json:"title"`
				Details     string `json:"details"`
				ReleaseDate string `json:"release_date"`
				Images      []struct {
					URL string `json:"url"`
				} `json:"images"`
				Studio struct {
					Name string `json:"name"`
				} `json:"studio"`
				Performers []struct {
					Name      string `json:"name"`
					Performer struct {
						Name string `json:"name"`
					} `json:"performer"`
				} `json:"performers"`
				Tags []struct {
					Name string `json:"name"`
				} `json:"tags"`
			} `json:"findScene"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
		return Candidate{}, fmt.Errorf("%w: %v", ErrLayoutChanged, err)
	}
	if out.Data.FindScene == nil {
		return Candidate{}, ErrNotFound
	}
	sc := out.Data.FindScene
	perfs := make([]string, 0, len(sc.Performers))
	for _, pr := range sc.Performers {
		if n := firstNonEmpty(pr.Performer.Name, pr.Name); n != "" {
			perfs = append(perfs, n)
		}
	}
	tags := make([]string, 0, len(sc.Tags))
	for _, tg := range sc.Tags {
		if n := strings.TrimSpace(tg.Name); n != "" {
			tags = append(tags, n)
		}
	}
	coverURL := ""
	if len(sc.Images) > 0 {
		coverURL = strings.TrimSpace(sc.Images[0].URL)
	}
	return Candidate{
		ProviderID:  p.ProviderID,
		ExternalID:  sc.ID,
		Confidence:  0.94,
		Title:       strings.TrimSpace(sc.Title),
		Studio:      strings.TrimSpace(sc.Studio.Name),
		ReleaseDate: strings.TrimSpace(sc.ReleaseDate),
		Synopsis:    strings.TrimSpace(sc.Details),
		CoverURL:    coverURL,
		Performers:  perfs,
		Tags:        tags,
	}, nil
}
