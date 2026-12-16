package migrate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// JellyfinRecord holds one read-only item fetched from Jellyfin's REST API.
type JellyfinRecord struct {
	ExternalID  string
	Code        string
	Namespace   string
	Title       string
	Studio      string
	ReleaseDate string
	Synopsis    string
	FilePath    string
	DurationMs  int64
	PositionMs  int64
	Played      bool
	PlayCount   int
	Favored     bool
	Performers  []string
	Tags        []string
}

// JellyfinOptions configures a read-only Jellyfin API import.
// Notes: Token is used in-memory for HTTP headers only and never persisted.
type JellyfinOptions struct {
	ServerURL string
	UserID    string
	Token     string
	ParentID  string
	Client    *http.Client
}

// ReadJellyfinItems performs deterministic read-only GET pagination against
// Jellyfin's /Users/{UserId}/Items endpoint.
// Inputs: ctx and JellyfinOptions.
// Returns: slice of JellyfinRecord or an error.
func ReadJellyfinItems(ctx context.Context, opts JellyfinOptions) ([]JellyfinRecord, error) {
	base := strings.TrimRight(strings.TrimSpace(opts.ServerURL), "/")
	if base == "" || strings.TrimSpace(opts.UserID) == "" {
		return nil, fmt.Errorf("migrate: jellyfin serverUrl and userId are required")
	}
	cli := opts.Client
	if cli == nil {
		cli = &http.Client{Timeout: 15 * time.Second}
	}

	const pageSize = 100
	startIndex := 0
	var out []JellyfinRecord

	for {
		u, err := url.Parse(base + "/Users/" + url.PathEscape(opts.UserID) + "/Items")
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("Recursive", "true")
		q.Set("IncludeItemTypes", "Movie,Video")
		q.Set("Fields", "Path,ProviderIds,Studios,Genres,Tags,People,Overview,PremiereDate,MediaSources")
		q.Set("SortBy", "SortName,Id")
		q.Set("StartIndex", strconv.Itoa(startIndex))
		q.Set("Limit", strconv.Itoa(pageSize))
		if opts.ParentID != "" {
			q.Set("ParentId", opts.ParentID)
		}
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		if opts.Token != "" {
			req.Header.Set("X-Emby-Token", opts.Token)
		}
		resp, err := cli.Do(req)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("migrate: jellyfin denied access (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("migrate: jellyfin HTTP %d", resp.StatusCode)
		}

		var page struct {
			TotalRecordCount int `json:"TotalRecordCount"`
			Items            []struct {
				ID           string            `json:"Id"`
				Name         string            `json:"Name"`
				Path         string            `json:"Path"`
				Overview     string            `json:"Overview"`
				PremiereDate string            `json:"PremiereDate"`
				RunTimeTicks int64             `json:"RunTimeTicks"`
				ProviderIds  map[string]string `json:"ProviderIds"`
				Studios      []struct {
					Name string `json:"Name"`
				} `json:"Studios"`
				People []struct {
					Name string `json:"Name"`
				} `json:"People"`
				Genres       []string `json:"Genres"`
				Tags         []string `json:"Tags"`
				MediaSources []struct {
					Path         string `json:"Path"`
					RunTimeTicks int64  `json:"RunTimeTicks"`
				} `json:"MediaSources"`
				UserData struct {
					IsFavorite            bool  `json:"IsFavorite"`
					Played                bool  `json:"Played"`
					PlayCount             int   `json:"PlayCount"`
					PlaybackPositionTicks int64 `json:"PlaybackPositionTicks"`
				} `json:"UserData"`
			} `json:"Items"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("migrate: decode jellyfin response: %w", err)
		}

		for _, it := range page.Items {
			filePath := strings.TrimSpace(it.Path)
			durTicks := it.RunTimeTicks
			if len(it.MediaSources) > 0 {
				if filePath == "" {
					filePath = strings.TrimSpace(it.MediaSources[0].Path)
				}
				if durTicks == 0 {
					durTicks = it.MediaSources[0].RunTimeTicks
				}
			}
			var parsed identity.ParsedCode
			for _, v := range it.ProviderIds {
				if p := identity.ParseCode(v); p.Matched {
					parsed = p
					break
				}
			}
			if !parsed.Matched && filePath != "" {
				parsed = identity.ParseCode(filepath.Base(strings.ReplaceAll(filePath, `\`, "/")))
			}
			if !parsed.Matched {
				parsed = identity.ParseCode(it.Name)
			}

			studio := ""
			if len(it.Studios) > 0 {
				studio = strings.TrimSpace(it.Studios[0].Name)
			}
			relDate := strings.TrimSpace(it.PremiereDate)
			if len(relDate) >= 10 {
				relDate = relDate[:10]
			}
			perfs := make([]string, 0, len(it.People))
			for _, p := range it.People {
				if v := strings.TrimSpace(p.Name); v != "" {
					perfs = append(perfs, v)
				}
			}
			tagSeen := map[string]bool{}
			var tags []string
			for _, t := range append(append([]string(nil), it.Genres...), it.Tags...) {
				v := strings.TrimSpace(t)
				if v != "" && !tagSeen[strings.ToLower(v)] {
					tagSeen[strings.ToLower(v)] = true
					tags = append(tags, v)
				}
			}

			out = append(out, JellyfinRecord{
				ExternalID:  it.ID,
				Code:        parsed.Code,
				Namespace:   parsed.Namespace,
				Title:       strings.TrimSpace(it.Name),
				Studio:      studio,
				ReleaseDate: relDate,
				Synopsis:    strings.TrimSpace(it.Overview),
				FilePath:    filePath,
				DurationMs:  durTicks / 10_000,
				PositionMs:  it.UserData.PlaybackPositionTicks / 10_000,
				Played:      it.UserData.Played,
				PlayCount:   it.UserData.PlayCount,
				Favored:     it.UserData.IsFavorite,
				Performers:  perfs,
				Tags:        tags,
			})
		}

		startIndex += len(page.Items)
		if len(page.Items) == 0 || startIndex >= page.TotalRecordCount {
			break
		}
	}
	return out, nil
}
