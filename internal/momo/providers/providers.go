// Package providers defines Momo catalog adapters and their opt-in defaults.
package providers

import (
	"bytes"
	"context"
	"encoding/json"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"

	"fmt"
	"io"
	"net/http"
	"net/url"

	"strings"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

// AmaneOfficialMakers lists the manufacturer keys served by AmaneOfficialProvider.
var AmaneOfficialMakers = []string{
	"ATTACKERS", "BEFREE", "BI", "BIBIAN", "DAS", "EBODY", "FITCH",
	"HAJIME_KIKAKU", "HONNAKA", "HUNTER", "IDEA_POCKET", "KAWAII", "KIRAKIRA",
	"MADONNA", "MIMAN", "MKO_LABO", "MOODYZ", "MUKU", "MVG", "NANPA_JAPAN",
	"OPPAI", "OPERA", "PREMIUM_BEAUTY", "ROOKIE", "S1", "TAMEIKEGORO",
	"TOSATSU", "V", "WANZ_FACTORY",
}

// defaultProviders returns initial settings for the eight built-in source groups
// and the custom catalog described in doc/en-us/upstream.md.
// Notes: Optional amane sources and API-key-gated regional catalogs start
// disabled by default; credentials are never stored in media.db.
func defaultProviders() []storage.FetchProviderRecord {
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
	u, err := url.Parse(p.Endpoint)
	if err != nil {
		return Candidate{}, ErrLayoutChanged
	}
	release, err := p.Limiter.Acquire(ctx, u.Host)
	if err != nil {
		return Candidate{}, err
	}
	defer release()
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
		p.Limiter.Observe(u.Host, resp.StatusCode, resp.Header)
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
		ExternalID:  strings.TrimSpace(sc.ID),
		Confidence:  0.94,
		Title:       strings.TrimSpace(sc.Title),
		Studio:      strings.TrimSpace(sc.Studio.Name),
		ReleaseDate: catalogDate(sc.ReleaseDate),
		Synopsis:    strings.TrimSpace(sc.Details),
		CoverURL:    coverURL,
		Performers:  catalogNames(perfs),
		Tags:        catalogNames(tags),
	}, nil
}
