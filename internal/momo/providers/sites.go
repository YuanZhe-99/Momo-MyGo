package providers

import (
	"bytes"
	"context"
	"errors"
	"github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/fetchcore"

	"io"
	"net/http"

	"regexp"

	"strings"

	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
)

// builtinSiteSpecs returns the canonical list of individual sites inside each
// multi-site provider group. Every credential-bearing site uses its own ID so
// API keys and cookies are never shared across distinct websites.
var builtinSiteSpecs = []SiteSpec{
	{ID: "amane_official", Label: "Official studio sites (29)", GroupID: "official", AuthMode: SiteAuthNone, ProbeURL: "https://www.s1s1s1.com/"},
	{ID: "prestige", Label: "Prestige", GroupID: "official", AuthMode: SiteAuthNone, ProbeURL: "https://www.prestige-av.com/"},
	{ID: "faleno", Label: "FALENO", GroupID: "official", AuthMode: SiteAuthNone, ProbeURL: "https://faleno.jp/"},
	{ID: "dahlia", Label: "DAHLIA", GroupID: "official", AuthMode: SiteAuthNone, ProbeURL: "https://dahlia-av.jp/"},

	{ID: "r18dev", Label: "r18.dev", GroupID: "general", AuthMode: SiteAuthNone, ProbeURL: "https://r18.dev/"},
	{ID: "dmm", Label: "DMM / FANZA", GroupID: "general", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://www.dmm.co.jp/top/"},
	{ID: "avbase", Label: "AVBase", GroupID: "general", AuthMode: SiteAuthNone, ProbeURL: "https://www.avbase.net/"},
	{ID: "javbus", Label: "JavBus", GroupID: "general", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://www.javbus.com/"},
	{ID: "javdb", Label: "JavDB", GroupID: "general", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://javdb.com/"},

	{ID: "onepondo", Label: "1pondo", GroupID: "category", AuthMode: SiteAuthNone, ProbeURL: "https://www.1pondo.tv/"},
	{ID: "mgstage", Label: "MGStage", GroupID: "category", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://www.mgstage.com/"},
	{ID: "avsox", Label: "AVSOX", GroupID: "category", AuthMode: SiteAuthNone, ProbeURL: "https://avsox.click/"},

	{ID: "fc2_product", Label: "FC2", GroupID: "fc2", AuthMode: SiteAuthNone, ProbeURL: "https://adult.contents.fc2.com/"},
	{ID: "fc2cmadb", Label: "FC2CMADB", GroupID: "fc2", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://fc2cmadb.com/"},
	{ID: "fc2ppvdb", Label: "FC2PPV-DB", GroupID: "fc2", AuthMode: SiteAuthOptionalCookie, ProbeURL: fc2DBOrigin + "/"},
	{ID: "javten", Label: "JAVten", GroupID: "fc2", AuthMode: SiteAuthOptionalCookie, ProbeURL: javtenOrigin + "/"},
	{ID: "javarchive", Label: "JavArchive", GroupID: "fc2", AuthMode: SiteAuthNone, ProbeURL: "https://javarchive.com/"},

	{ID: "fc2club", Label: "FC2Club", GroupID: "amane_opt", AuthMode: SiteAuthNone, ProbeURL: "https://fc2club.top/"},
	{ID: "freejavbt", Label: "FreeJavBT", GroupID: "amane_opt", AuthMode: SiteAuthNone, ProbeURL: "https://freejavbt.com/"},
	{ID: "airav", Label: "AIRAV", GroupID: "amane_opt", AuthMode: SiteAuthNone, ProbeURL: "https://www.airav.wiki/"},

	{ID: "vixen", Label: "Vixen Media Group", GroupID: "western", AuthMode: SiteAuthNone, ProbeURL: "https://www.vixen.com/"},
	{ID: "stashdb", Label: "StashDB", GroupID: "western", AuthMode: SiteAuthAPIKey, ProbeURL: "https://stashdb.org/graphql"},
	{ID: "theporndb", Label: "ThePornDB", GroupID: "western", AuthMode: SiteAuthAPIKey, ProbeURL: "https://api.theporndb.net/scenes?per_page=1"},

	{ID: "gfriends", Label: "Gfriends", GroupID: "people", AuthMode: SiteAuthNone, ProbeURL: "https://cdn.jsdelivr.net/gh/gfriends/gfriends@master/Filetree.json"},
	{ID: "seesaa", Label: "Seesaa Wiki", GroupID: "people", AuthMode: SiteAuthNone, ProbeURL: "https://seesaawiki.jp/"},
	{ID: "av_neme", Label: "av_neme", GroupID: "people", AuthMode: SiteAuthNone, ProbeURL: "https://avneme.com/"},
	{ID: "minnano_av", Label: "minnano-av", GroupID: "people", AuthMode: SiteAuthNone, ProbeURL: "https://www.minnano-av.com/"},
	{ID: "avwikidb", Label: "AVWikiDB", GroupID: "people", AuthMode: SiteAuthNone, ProbeURL: "https://avwikidb.com/"},
	{ID: "instagram", Label: "Instagram", GroupID: "people", AuthMode: SiteAuthOptionalCookie, ProbeURL: "https://www.instagram.com/"},
}

const javDBItemPath = `/v/[A-Za-z0-9]+`

var javDBLink = regexp.MustCompile(`href=["'](` + javDBItemPath + `)["']`)
var javDBDetail = regexp.MustCompile(`^https://javdb\.com` + javDBItemPath + `$`)

// dmmConfirmation recognizes the site's localized interstitial without accepting it as item metadata.
var dmmConfirmation = regexp.MustCompile(`(?i)<title\b[^>]*>\s*(?:年齢認証|年齢確認|age verification)\s*[-|]\s*(?:fanza|dmm(?:\.com)?)\s*</title>`)

// RequiresConfirmation recognizes provider-specific gates on both the initial
// page and a browser recheck, even if the server keeps the original URL.
func RequiresConfirmation(site, page string) bool {
	return site == "dmm" && dmmConfirmation.MatchString(page)
}

// init supplies source-specific policies before opening the first node.
func init() {
	InstallCatalog(Catalog{Sites: builtinSiteSpecs, Defaults: defaultProviders, Register: register, Probe: probeSite, Normalize: normFetchNS, NeedsMore: needsMoreMetadata, PublicFallback: "western", PortraitGroup: "people", LegacyCredentialKeys: []string{"stashdb", "theporndb", "dmm", "javbus", "javdb", "mgstage", "instagram"}})
}

// register binds each authorized source to the node's shared transport and limiter.
func register(e *Engine, cli *http.Client, lim *HostRateLimiter) {
	for _, host := range []string{"javdb.com", "www.javdb.com", "jdbstatic.com"} {
		lim.SetHostMinimum(host, 3*time.Second)
	}
	// Every site reads strictly its own credential key so cookies/API keys are
	// never forwarded to a different website inside the same group.
	cookieHeader := func(siteKey string) func() map[string]string {
		return func() map[string]string {
			if v := strings.TrimSpace(e.Credential(siteKey)); v != "" {
				return map[string]string{"Cookie": v}
			}
			return nil
		}
	}

	e.Register(&ChainProvider{
		ProviderID: "official", Ver: "2",
		Namespaces: map[string]bool{identity.NamespaceStandard: true},
		OnMember:   e.RecordSiteOutcome,
		ShouldSkip: e.ShouldSkipSite,
		Members: []Provider{
			&AmaneOfficialProvider{Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "prestige", Ver: "1", URLTemplate: "https://www.prestige-av.com/goods/goods_detail.php?sku=%s", StudioHint: "Prestige", Confidence: 0.95, Client: cli, Limiter: lim, HeaderFn: cookieHeader("prestige")},
			&StructuredHTMLProvider{ProviderID: "faleno", Ver: "1", URLTemplate: "https://faleno.jp/top/works/%s/", StudioHint: "FALENO", Confidence: 0.95, Client: cli, Limiter: lim, HeaderFn: cookieHeader("faleno")},
			&StructuredHTMLProvider{ProviderID: "dahlia", Ver: "1", URLTemplate: "https://dahlia-av.jp/works/%s/", StudioHint: "DAHLIA", Confidence: 0.95, Client: cli, Limiter: lim, HeaderFn: cookieHeader("dahlia")},
		},
	})
	// FC2 may use JavDB only through the separately authorized general group.
	ordinary := map[string]bool{identity.NamespaceStandard: true, "amateur": true, avidentity.NamespaceUncensored: true}
	e.Register(&ChainProvider{
		ProviderID: "general", Ver: "2",
		MergeMember: mergeGeneralMember,
		Namespaces:  map[string]bool{identity.NamespaceStandard: true, "amateur": true, avidentity.NamespaceUncensored: true, avidentity.NamespaceFC2: true},
		OnMember:    e.RecordSiteOutcome,
		ShouldSkip:  e.ShouldSkipSite,
		Members: []Provider{
			&R18DevProvider{Client: cli, Limiter: lim, HeaderFn: cookieHeader("r18dev")},
			&StructuredHTMLProvider{ProviderID: "dmm", Namespaces: ordinary, Ver: "1", URLTemplate: "https://www.dmm.co.jp/digital/videoa/-/detail/=/cid=%s/", CodeTransform: func(s string) string { return formatDMMCID(s, "") }, Confidence: 0.93, Client: cli, Limiter: lim, HeaderFn: cookieHeader("dmm")},
			&StructuredHTMLProvider{ProviderID: "avbase", Namespaces: ordinary, Ver: "1", URLTemplate: "https://www.avbase.net/works/%s", Confidence: 0.90, Client: cli, Limiter: lim, HeaderFn: cookieHeader("avbase")},
			&StructuredHTMLProvider{ProviderID: "javbus", Namespaces: ordinary, Ver: "1", URLTemplate: "https://www.javbus.com/%s", Confidence: 0.88, Client: cli, Limiter: lim, HeaderFn: cookieHeader("javbus")},
			&StructuredHTMLProvider{ProviderID: "javdb", Ver: "1", URLTemplate: "https://javdb.com/search?q=%s&f=all", SearchLinkPattern: javDBLink, VerifyCodeMatch: true, Confidence: 0.87, Client: cli, Limiter: lim, HeaderFn: cookieHeader("javdb")},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "category", Ver: "2",
		Namespaces: map[string]bool{avidentity.NamespaceUncensored: true, "amateur": true, identity.NamespaceStandard: true},
		OnMember:   e.RecordSiteOutcome,
		ShouldSkip: e.ShouldSkipSite,
		Members: []Provider{
			&OnePondoProvider{Client: cli, Limiter: lim, HeaderFn: cookieHeader("onepondo")},
			&StructuredHTMLProvider{ProviderID: "mgstage", Ver: "1", URLTemplate: "https://www.mgstage.com/product/product_detail/%s/", Confidence: 0.91, Client: cli, Limiter: lim, HeaderFn: cookieHeader("mgstage")},
			&StructuredHTMLProvider{ProviderID: "avsox", Ver: "1", URLTemplate: "https://avsox.click/cn/search/%s", SearchLinkPattern: regexp.MustCompile(`href=["']((?:https?://[^"']+)?/[a-z]+/movie/[A-Za-z0-9]+)["']`), VerifyCodeMatch: true, Namespaces: map[string]bool{avidentity.NamespaceUncensored: true}, Confidence: 0.84, Client: cli, Limiter: lim, HeaderFn: cookieHeader("avsox")},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "fc2", Ver: "3",
		MergeMember: mergeFC2Member,
		Namespaces:  map[string]bool{avidentity.NamespaceFC2: true},
		OnMember:    e.RecordSiteOutcome,
		ShouldSkip:  e.ShouldSkipSite,
		Members: []Provider{
			&StructuredHTMLProvider{ProviderID: "fc2_product", Ver: "1", URLTemplate: "https://adult.contents.fc2.com/article/%s/", CodeTransform: FC2NumericID, Confidence: 0.88, Client: cli, Limiter: lim},
			fc2Source("fc2cmadb", cli, lim, cookieHeader("fc2cmadb")),
			fc2Source("fc2ppvdb", cli, lim, nil),
			fc2Source("javten", cli, lim, cookieHeader("javten")),
			&StructuredHTMLProvider{ProviderID: "javarchive", Ver: "1", URLTemplate: "https://javarchive.com/fc2-ppv-%s/", CodeTransform: FC2NumericID, Confidence: 0.82, Client: cli, Limiter: lim},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "amane_opt", Ver: "1",
		Namespaces: map[string]bool{identity.NamespaceStandard: true, avidentity.NamespaceFC2: true},
		OnMember:   e.RecordSiteOutcome,
		ShouldSkip: e.ShouldSkipSite,
		Members: []Provider{
			&StructuredHTMLProvider{ProviderID: "fc2club", Ver: "1", URLTemplate: "https://fc2club.top/html/FC2-%s.html", CodeTransform: FC2NumericID, Namespaces: map[string]bool{avidentity.NamespaceFC2: true}, StudioHint: "FC2", Confidence: 0.80, Client: cli, Limiter: lim, HeaderFn: cookieHeader("fc2club")},
			&StructuredHTMLProvider{ProviderID: "freejavbt", Ver: "1", URLTemplate: "https://freejavbt.com/movie/%s", Confidence: 0.78, Client: cli, Limiter: lim, HeaderFn: cookieHeader("freejavbt")},
			&StructuredHTMLProvider{ProviderID: "airav", Ver: "1", URLTemplate: "https://www.airav.wiki/video/%s", Confidence: 0.80, Client: cli, Limiter: lim, HeaderFn: cookieHeader("airav")},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "western", Ver: "1",
		Namespaces: map[string]bool{"western": true, "local": true},
		OnMember:   e.RecordSiteOutcome,
		ShouldSkip: e.ShouldSkipSite,
		Members: []Provider{
			&GraphQLProvider{
				ProviderID: "stashdb",
				Endpoint:   "https://stashdb.org/graphql",
				APIKeyFn:   func() string { return e.Credential("stashdb") },
				Client:     cli,
				Limiter:    lim,
			},
			&ThePornDBProvider{
				APIKeyFn: func() string { return e.Credential("theporndb") },
				Client:   cli,
				Limiter:  lim,
			},
			&StructuredHTMLProvider{ProviderID: "vixen", Ver: "1", URLTemplate: "https://www.vixen.com/videos/%s", StudioHint: "Vixen Media Group", Confidence: 0.88, Client: cli, Limiter: lim, HeaderFn: cookieHeader("vixen")},
		},
	})
	e.Register(&ChainProvider{
		ProviderID: "people", Ver: "2",
		OnMember:   e.RecordSiteOutcome,
		ShouldSkip: e.ShouldSkipSite,
		Members: []Provider{
			&GfriendsProvider{IndexURL: "https://cdn.jsdelivr.net/gh/gfriends/gfriends@master/Filetree.json", BaseURL: "https://cdn.jsdelivr.net/gh/gfriends/gfriends@master", Client: cli, Limiter: lim},
			&StructuredHTMLProvider{ProviderID: "seesaa", Ver: "1", URLTemplate: "https://seesaawiki.jp/w/sougouwiki/d/%s", DecodeEUCJP: true, Confidence: 0.82, Client: cli, Limiter: lim, HeaderFn: cookieHeader("seesaa")},
			&StructuredHTMLProvider{ProviderID: "av_neme", Ver: "1", URLTemplate: "https://avneme.com/?s=%s", SearchLinkPattern: regexp.MustCompile(`href=["'](https?://avneme\.com/[^"'?]+/)["']`), QueryPerformer: true, Confidence: 0.78, Client: cli, Limiter: lim, HeaderFn: cookieHeader("av_neme")},
			&StructuredHTMLProvider{ProviderID: "minnano_av", Ver: "1", URLTemplate: "https://www.minnano-av.com/search_result.php?search_scope=actress&search_word=%s", SearchLinkPattern: regexp.MustCompile(`href=["'](/actress\d+\.html)["']`), QueryPerformer: true, Confidence: 0.82, Client: cli, Limiter: lim, HeaderFn: cookieHeader("minnano_av")},
			&StructuredHTMLProvider{ProviderID: "avwikidb", Ver: "1", URLTemplate: "https://avwikidb.com/work/%s", Confidence: 0.82, Client: cli, Limiter: lim, HeaderFn: cookieHeader("avwikidb")},
			&StructuredHTMLProvider{ProviderID: "instagram", Ver: "1", URLTemplate: "https://www.instagram.com/%s/", QueryPerformer: true, RequireHeader: true, Confidence: 0.75, Client: cli, Limiter: lim, HeaderFn: cookieHeader("instagram")},
		},
	})
}

// probeSite selects the credential format and probe operation for one site.
func probeSite(e *Engine, ctx context.Context, cli *http.Client, spec SiteSpec) SiteStatus {
	var cred string
	// Only a transient, origin-bound recheck may authorize the replacement domain.
	if spec.AuthMode != SiteAuthNone && spec.ID != "fc2ppvdb" {
		cred = strings.TrimSpace(e.Credential(spec.ID))
	}
	if spec.AuthMode == SiteAuthAPIKey && cred == "" {
		return SiteStatus{SiteID: spec.ID, Status: "not_configured"}
	}
	if spec.ID == "instagram" && cred == "" && !HasMetadataLogin(ctx, spec.ProbeURL) {
		return SiteStatus{SiteID: spec.ID, Status: "not_configured"}
	}
	if strings.TrimSpace(spec.ProbeURL) == "" {
		return SiteStatus{SiteID: spec.ID, Status: "not_configured"}
	}
	if _, known := SiteSpecByID(spec.ID); known && spec.AuthMode != SiteAuthAPIKey && spec.ID != "gfriends" {
		start := time.Now()
		// The engine already holds the host's pacing slot for this probe.
		page, err := DoMetadataPage(ctx, cli, nil, spec.ProbeURL, map[string]string{"Cookie": cred})
		st := SiteStatus{SiteID: spec.ID, LatencyMs: int(time.Since(start).Milliseconds())}
		var challenge *ChallengeError
		switch {
		case errors.As(err, &challenge) && challenge.IsChallenge || err == nil && RequiresConfirmation(spec.ID, string(page)):
			e.RecordChallenge(spec.ID, spec.ProbeURL)
			st.Status, st.NeedsVerify, st.ChallengeURL = "blocked", true, spec.ProbeURL
		case errors.Is(err, ErrUnauthorized):
			st.Status = "waiting_auth"
		case errors.Is(err, ErrAccessBlocked):
			st.Status = "blocked"
		case errors.Is(err, ErrRateLimited):
			st.Status = "rate_limited"
		case err != nil:
			st.Status = "error"
		default:
			st.Status = "ready"
		}
		return st
	}

	doReq := func(method string, body []byte, contentType string) (int, http.Header, []byte, error) {
		var rdr io.Reader
		if len(body) > 0 {
			rdr = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, spec.ProbeURL, rdr)
		if err != nil {
			return 0, nil, nil, err
		}
		req.Header.Set("User-Agent", "MomoMyGo/"+version.Version)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if cred != "" {
			switch {
			case spec.ID == "stashdb":
				req.Header.Set("ApiKey", cred)
			case spec.AuthMode == SiteAuthAPIKey:
				req.Header.Set("Authorization", "Bearer "+cred)
			default:
				req.Header.Set("Cookie", cred)
			}
		}
		resp, err := cli.Do(req)
		if err != nil {
			return 0, nil, nil, err
		}
		defer resp.Body.Close()
		var peek []byte
		if method != http.MethodHead {
			peek, _ = io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		}
		return resp.StatusCode, resp.Header, peek, nil
	}

	start := time.Now()
	var (
		code int
		hdr  http.Header
		peek []byte
		err  error
	)
	switch spec.ID {
	case "stashdb":
		code, hdr, peek, err = doReq(http.MethodPost, []byte(`{"query":"{ __typename }"}`), "application/json")
	case "theporndb":
		code, hdr, peek, err = doReq(http.MethodGet, nil, "")
	default:
		// Only the data index and custom APIs use lightweight HEAD probes.
		code, hdr, peek, err = doReq(http.MethodHead, nil, "")
		if err == nil && (code == http.StatusMethodNotAllowed || code == http.StatusNotImplemented) {
			code, hdr, peek, err = doReq(http.MethodGet, nil, "")
		}
	}
	latMs := int(time.Since(start).Milliseconds())
	if err != nil {
		return SiteStatus{SiteID: spec.ID, Status: "error", LatencyMs: latMs}
	}
	checkBody := code == http.StatusForbidden || code == http.StatusServiceUnavailable || code >= 200 && code < 300
	if spec.AuthMode != SiteAuthAPIKey && (strings.EqualFold(hdr.Get("Cf-Mitigated"), "challenge") ||
		checkBody && len(peek) > 0 && (IsChallengePage(string(peek)) || RequiresConfirmation(spec.ID, string(peek)))) {
		e.RecordChallenge(spec.ID, spec.ProbeURL)
		return SiteStatus{SiteID: spec.ID, Status: "blocked", LatencyMs: latMs, NeedsVerify: true, ChallengeURL: spec.ProbeURL}
	}
	switch {
	case code == http.StatusUnauthorized:
		if spec.AuthMode == SiteAuthAPIKey || cred != "" {
			return SiteStatus{SiteID: spec.ID, Status: "waiting_auth", LatencyMs: latMs}
		}
		return SiteStatus{SiteID: spec.ID, Status: "blocked", LatencyMs: latMs}
	case code == http.StatusForbidden || code == http.StatusUnavailableForLegalReasons:
		if spec.AuthMode == SiteAuthAPIKey {
			return SiteStatus{SiteID: spec.ID, Status: "waiting_auth", LatencyMs: latMs}
		}
		return SiteStatus{SiteID: spec.ID, Status: "blocked", LatencyMs: latMs}
	case code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable:
		return SiteStatus{SiteID: spec.ID, Status: "rate_limited", LatencyMs: latMs}
	case code >= 200 && code < 400 || code == http.StatusNotFound:
		return SiteStatus{SiteID: spec.ID, Status: "ready", LatencyMs: latMs}
	default:
		return SiteStatus{SiteID: spec.ID, Status: "error", LatencyMs: latMs}
	}
}
