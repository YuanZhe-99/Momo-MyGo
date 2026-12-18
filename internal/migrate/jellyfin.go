package migrate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// JellyfinRecord holds one read-only item fetched from Jellyfin's REST API.
type JellyfinRecord struct {
	ExternalID      string
	Code            string
	Namespace       string
	Title           string
	Studio          string
	ReleaseDate     string
	Synopsis        string
	FilePath        string
	PrimaryImageTag string
	DurationMs      int64
	PositionMs      int64
	LastPlayedAt    time.Time
	Played          bool
	PlayCount       int
	Favored         bool
	Performers      []string
	Tags            []string
}

// JellyfinOptions configures a read-only Jellyfin API import or connection test.
// Notes: Token is used in-memory for HTTP headers only and never persisted.
// UserID may be either a 32-hex UUID (with or without dashes) or a display
// username resolved via GET /Users (falling back to GET /Users/Me on 401/403).
type JellyfinOptions struct {
	ServerURL     string
	UserID        string
	Token         string
	ParentID      string
	FavoritesOnly bool
	Client        *http.Client
	OnProgress    func(ProgressUpdate)
}

// JellyfinStatus summarizes a read-only Jellyfin connectivity and permission
// check returned by TestJellyfin before previewing or applying an import.
type JellyfinStatus struct {
	ServerName     string `json:"serverName,omitempty"`
	Version        string `json:"version,omitempty"`
	UserID         string `json:"userId"`
	UserName       string `json:"userName,omitempty"`
	ItemCount      int    `json:"itemCount"`
	FavoritesCount int    `json:"favoritesCount"`
}

const jellyfinPageSize = 100

// TestJellyfin verifies server reachability, resolves UserID (UUID or username),
// and checks read-only access to the user's movies/videos, returning item and
// favorite totals without persisting the token or mutating local state.
// Inputs: ctx for cancellation and JellyfinOptions.
// Returns: JellyfinStatus on success, or a structured/sanitized error.
func TestJellyfin(ctx context.Context, opts JellyfinOptions) (JellyfinStatus, error) {
	if err := ctx.Err(); err != nil {
		return JellyfinStatus{}, err
	}
	base, err := validateJellyfinURL(opts.ServerURL)
	if err != nil {
		return JellyfinStatus{}, err
	}
	userInput := strings.TrimSpace(opts.UserID)
	if userInput == "" {
		return JellyfinStatus{}, fmt.Errorf("migrate: jellyfin serverUrl and userId are required")
	}
	cli := opts.Client
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}

	var status JellyfinStatus
	if req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, base+"/System/Info/Public", nil); rerr == nil {
		if resp, derr := cli.Do(req); derr == nil {
			body, berr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if berr == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var info struct {
					ServerName string `json:"ServerName"`
					Version    string `json:"Version"`
				}
				if json.Unmarshal(body, &info) == nil {
					status.ServerName = strings.TrimSpace(info.ServerName)
					status.Version = strings.TrimSpace(info.Version)
				}
			}
		}
	}

	resolvedUserID, resolvedName, err := resolveJellyfinUser(ctx, cli, base, opts.Token, userInput)
	if err != nil {
		return JellyfinStatus{}, err
	}
	status.UserID = resolvedUserID
	status.UserName = resolvedName

	countItems := func(favoritesOnly bool) (int, error) {
		u, err := url.Parse(base + "/Users/" + url.PathEscape(resolvedUserID) + "/Items")
		if err != nil {
			return 0, sanitizeNetError(err)
		}
		q := u.Query()
		q.Set("Recursive", "true")
		q.Set("IncludeItemTypes", "Movie,Video")
		q.Set("Limit", "0")
		q.Set("EnableTotalRecordCount", "true")
		if opts.ParentID != "" {
			q.Set("ParentId", opts.ParentID)
		}
		if favoritesOnly {
			q.Set("IsFavorite", "true")
		}
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return 0, sanitizeNetError(err)
		}
		if opts.Token != "" {
			req.Header.Set("X-Emby-Token", opts.Token)
		}
		resp, err := cli.Do(req)
		if err != nil {
			return 0, sanitizeNetError(err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			return 0, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return 0, &Error{
				Code:    ErrJellyfinAccessDenied.Code,
				Message: ErrJellyfinAccessDenied.Message,
				Err:     fmt.Errorf("HTTP %d", resp.StatusCode),
			}
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return 0, fmt.Errorf("migrate: jellyfin HTTP %d", resp.StatusCode)
		}
		var page struct {
			TotalRecordCount int `json:"TotalRecordCount"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return 0, fmt.Errorf("migrate: decode jellyfin response: %w", err)
		}
		return page.TotalRecordCount, nil
	}

	total, err := countItems(false)
	if err != nil {
		return JellyfinStatus{}, err
	}
	status.ItemCount = total
	if favs, ferr := countItems(true); ferr == nil {
		status.FavoritesCount = favs
	}
	return status, nil
}

// ReadJellyfinItems performs deterministic read-only GET pagination against
// Jellyfin's /Users/{UserId}/Items endpoint.
// Inputs: ctx and JellyfinOptions.
// Returns: deduplicated slice of JellyfinRecord or an error.
func ReadJellyfinItems(ctx context.Context, opts JellyfinOptions) ([]JellyfinRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, err := validateJellyfinURL(opts.ServerURL)
	if err != nil {
		return nil, err
	}
	userInput := strings.TrimSpace(opts.UserID)
	if userInput == "" {
		return nil, fmt.Errorf("migrate: jellyfin serverUrl and userId are required")
	}
	cli := opts.Client
	if cli == nil {
		cli = &http.Client{Timeout: 15 * time.Second}
	}

	resolvedUserID, err := resolveJellyfinUserID(ctx, cli, base, opts.Token, userInput)
	if err != nil {
		return nil, err
	}

	startIndex := 0
	seenIDs := map[string]bool{}
	var out []JellyfinRecord

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		u, err := url.Parse(base + "/Users/" + url.PathEscape(resolvedUserID) + "/Items")
		if err != nil {
			return nil, sanitizeNetError(err)
		}
		q := u.Query()
		q.Set("Recursive", "true")
		q.Set("IncludeItemTypes", "Movie,Video")
		q.Set("Fields", "Path,ProviderIds,Studios,Genres,Tags,People,Overview,PremiereDate,MediaSources")
		q.Set("SortBy", "SortName,Id")
		q.Set("SortOrder", "Ascending")
		q.Set("EnableUserData", "true")
		q.Set("StartIndex", strconv.Itoa(startIndex))
		q.Set("Limit", strconv.Itoa(jellyfinPageSize))
		if opts.ParentID != "" {
			q.Set("ParentId", opts.ParentID)
		}
		if opts.FavoritesOnly {
			q.Set("IsFavorite", "true")
		}
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, sanitizeNetError(err)
		}
		if opts.Token != "" {
			req.Header.Set("X-Emby-Token", opts.Token)
		}
		resp, err := cli.Do(req)
		if err != nil {
			return nil, sanitizeNetError(err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &Error{
				Code:    ErrJellyfinAccessDenied.Code,
				Message: ErrJellyfinAccessDenied.Message,
				Err:     fmt.Errorf("HTTP %d", resp.StatusCode),
			}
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
				ImageTags    map[string]string `json:"ImageTags"`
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
					IsFavorite            bool   `json:"IsFavorite"`
					Played                bool   `json:"Played"`
					PlayCount             int    `json:"PlayCount"`
					PlaybackPositionTicks int64  `json:"PlaybackPositionTicks"`
					LastPlayedDate        string `json:"LastPlayedDate"`
				} `json:"UserData"`
			} `json:"Items"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("migrate: decode jellyfin response: %w", err)
		}

		addedThisPage := 0
		for _, it := range page.Items {
			if it.ID != "" {
				if seenIDs[it.ID] {
					continue
				}
				seenIDs[it.ID] = true
			}
			addedThisPage++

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
			parsed := parseJellyfinProviderCode(it.ProviderIds)
			if !parsed.Matched && filePath != "" {
				parsed = identity.ParseCode(baseNameAnySlash(filePath))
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
				ExternalID:      it.ID,
				Code:            parsed.Code,
				Namespace:       parsed.Namespace,
				Title:           strings.TrimSpace(it.Name),
				Studio:          studio,
				ReleaseDate:     relDate,
				Synopsis:        strings.TrimSpace(it.Overview),
				FilePath:        filePath,
				PrimaryImageTag: strings.TrimSpace(it.ImageTags["Primary"]),
				DurationMs:      durTicks / 10_000,
				PositionMs:      it.UserData.PlaybackPositionTicks / 10_000,
				LastPlayedAt:    parsePeachTimestamp(it.UserData.LastPlayedDate),
				Played:          it.UserData.Played,
				PlayCount:       it.UserData.PlayCount,
				Favored:         it.UserData.IsFavorite,
				Performers:      perfs,
				Tags:            tags,
			})
		}

		if opts.OnProgress != nil {
			pct := 0
			if page.TotalRecordCount > 0 {
				pct = (len(out) * 100) / page.TotalRecordCount
				if pct > 100 {
					pct = 100
				}
			}
			opts.OnProgress(ProgressUpdate{
				Phase:   "read_jellyfin",
				Current: len(out),
				Total:   page.TotalRecordCount,
				Percent: pct,
			})
		}

		startIndex += len(page.Items)
		if len(page.Items) == 0 {
			break
		}
		if page.TotalRecordCount > 0 && startIndex >= page.TotalRecordCount {
			break
		}
		if page.TotalRecordCount == 0 && (len(page.Items) < jellyfinPageSize || addedThisPage == 0) {
			break
		}
	}
	return out, nil
}

// validateJellyfinURL validates that raw uses http or https with a non-empty
// host and strips any embedded URL userinfo and trailing slashes.
func validateJellyfinURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidJellyfinURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", &Error{Code: ErrInvalidJellyfinURL.Code, Message: ErrInvalidJellyfinURL.Message}
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return "", ErrInvalidJellyfinURL
	}
	u.Scheme = scheme
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func sanitizeNetError(err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue != nil {
		cleanURL := ue.URL
		if parsed, perr := url.Parse(ue.URL); perr == nil {
			parsed.User = nil
			parsed.RawQuery = ""
			cleanURL = parsed.String()
		}
		return fmt.Errorf("%s %q: %w", ue.Op, cleanURL, ue.Err)
	}
	return err
}

func isJellyfinUUID(s string) bool {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), "-", "")
	if len(cleaned) != 32 {
		return false
	}
	for i := 0; i < len(cleaned); i++ {
		c := cleaned[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func resolveJellyfinUserID(ctx context.Context, cli *http.Client, base, token, input string) (string, error) {
	id, _, err := resolveJellyfinUser(ctx, cli, base, token, input)
	return id, err
}

func resolveJellyfinUser(ctx context.Context, cli *http.Client, base, token, input string) (string, string, error) {
	if isJellyfinUUID(input) {
		return input, "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/Users", nil)
	if err != nil {
		return "", "", sanitizeNetError(err)
	}
	if token != "" {
		req.Header.Set("X-Emby-Token", token)
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", "", sanitizeNetError(err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if readErr != nil {
		return "", "", readErr
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return resolveJellyfinUserMe(ctx, cli, base, token, input)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("migrate: jellyfin user lookup HTTP %d", resp.StatusCode)
	}

	var users []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	}
	if err := json.Unmarshal(body, &users); err != nil {
		return "", "", fmt.Errorf("migrate: decode jellyfin users: %w", err)
	}
	for _, u := range users {
		if u.ID != "" && (strings.EqualFold(strings.TrimSpace(u.Name), input) || strings.EqualFold(strings.TrimSpace(u.ID), input)) {
			return u.ID, strings.TrimSpace(u.Name), nil
		}
	}
	return "", "", ErrJellyfinUserNotFound
}

func resolveJellyfinUserMe(ctx context.Context, cli *http.Client, base, token, input string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/Users/Me", nil)
	if err != nil {
		return "", "", sanitizeNetError(err)
	}
	if token != "" {
		req.Header.Set("X-Emby-Token", token)
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", "", sanitizeNetError(err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if readErr != nil {
		return "", "", readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", ErrJellyfinUserLookupDenied
	}
	var me struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	}
	if err := json.Unmarshal(body, &me); err != nil || strings.TrimSpace(me.ID) == "" {
		return "", "", ErrJellyfinUserLookupDenied
	}
	if strings.EqualFold(strings.TrimSpace(me.Name), input) || strings.EqualFold(strings.TrimSpace(me.ID), input) {
		return strings.TrimSpace(me.ID), strings.TrimSpace(me.Name), nil
	}
	return "", "", ErrJellyfinUserLookupDenied
}

// parseJellyfinProviderCode iterates ProviderIds in deterministic sorted-key
// order and skips pure-numeric Tmdb/Tvdb/Imdb IDs (and IMDb tt-prefixed IDs)
// so unrelated database integers are never misparsed as catalog codes.
func parseJellyfinProviderCode(providerIDs map[string]string) identity.ParsedCode {
	if len(providerIDs) == 0 {
		return identity.ParsedCode{}
	}
	keys := make([]string, 0, len(providerIDs))
	for k := range providerIDs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		val := strings.TrimSpace(providerIDs[k])
		if val == "" {
			continue
		}
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "tmdb" || lk == "tvdb" || lk == "imdb" || lk == "themoviedb" || lk == "thetvdb" {
			if isAllDigits(val) {
				continue
			}
			if lk == "imdb" && len(val) > 2 && strings.EqualFold(val[:2], "tt") && isAllDigits(val[2:]) {
				continue
			}
		}
		if p := identity.ParseCode(val); p.Matched {
			return p
		}
	}
	return identity.ParsedCode{}
}
