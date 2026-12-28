package webmedia

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/online"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

// Name returns the primary domain shown before any user-initiated access.
func Name(source string) string {
	switch source {
	case MissAV:
		return "missav.live"
	case Jable:
		return "jable.tv"
	case Mag18:
		return "18mag.net"
	}
	return ""
}

// Website returns a fixed external landing page, never a caller-supplied address.
func Website(source string) string {
	if host := Name(source); host != "" {
		return "https://" + host + "/"
	}
	return ""
}

// session owns one source's in-memory cookies, cancellation and request ordering.
type session struct {
	Status
	ctx        context.Context
	cancel     context.CancelFunc
	jar        http.CookieJar
	generation uint64
	sequence   uint64
}

// nextSession prevents reuse of a previous client's cursor after a profile change.
var nextSession atomic.Uint64

// sessionKey binds page reads to the exact session that authorized the operation.
type sessionKey struct{}

// SetEnabled starts an empty session on opt-in. Revocation cancels even in-flight
// transfers. A subsequent opt-in cannot inherit cookies or pending results.
func (c *Client) SetEnabled(source string, enabled bool) {
	if Name(source) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sites[source]
	if s != nil && s.Enabled == enabled {
		return
	}
	if s != nil && s.cancel != nil {
		s.cancel()
	}
	s = &session{Status: Status{Enabled: enabled}, generation: nextSession.Add(1)}
	if enabled {
		s.ctx, s.cancel = context.WithCancel(context.Background())
		s.jar, _ = cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	}
	c.sites[source] = s
}

// Status returns a snapshot without making a probe or disclosing credentials.
func (c *Client) Status(source string) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sites[source]; s != nil {
		return s.Status
	}
	return Status{}
}

// Enabled reports the local permission for this source and profile.
func (c *Client) Enabled(source string) bool { return c.Status(source).Enabled }

// pageChallenge retains only a redacted link to the original page and its opt-in
// generation. Status and diagnostics receive just the public failure category.
type pageChallenge struct {
	reason     error
	source     string
	target     online.Link
	generation uint64
	used       bool // protected by the owning client's mutex
}

// Error excludes the requested page, which may contain a private search.
func (p *pageChallenge) Error() string { return p.reason.Error() }

// Unwrap preserves the login and human-verification categories for the host.
func (p *pageChallenge) Unwrap() error { return p.reason }

// Verification returns the interrupted page and a one-use callback for cookies
// from an isolated, visible window. Applying cookies never marks a page as read.
// The caller retries the original operation only while its view is still active.
func (c *Client) Verification(err error) (online.Link, func([]*http.Cookie) bool) {
	var p *pageChallenge
	if !errors.As(err, &p) {
		return online.Link{}, nil
	}
	u, err := url.Parse(p.target.Raw())
	if err != nil || !allowed(p.source, u, page) {
		return online.Link{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sites[p.source]
	if s == nil || !s.Enabled || s.generation != p.generation || p.used {
		return online.Link{}, nil
	}
	return p.target, func(values []*http.Cookie) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.sites[p.source] != s || p.used {
			return false
		}
		p.used = true
		var accepted []*http.Cookie
		now := c.now()
		for _, v := range values {
			if v == nil || !strings.EqualFold(strings.TrimPrefix(v.Domain, "."), u.Hostname()) || !v.Expires.IsZero() && !v.Expires.After(now) || v.Valid() != nil {
				continue
			}
			// Narrow domain cookies to the one approved page host. Keep the path
			// and expiry. Artwork, playback reads and Fetch never use this jar.
			cookie := *v
			cookie.Domain, cookie.Secure = "", true
			if cookie.Path == "" {
				cookie.Path = "/"
			}
			accepted = append(accepted, &cookie)
		}
		s.jar.SetCookies(u, accepted)
		return true
	}
}

// Special-use ranges that are nominally global unicast include documentation,
// shared, benchmarking, transition and protocol assignment addresses.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

// publicIP restricts actual dial targets, including IPv4-mapped addresses.
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && ip.As16()[0]&0xe0 != 0x20 {
		return false
	}
	for _, prefix := range special {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// safeTransport dials the checked numeric answer directly. TLS still verifies
// the original hostname. Environment proxies cannot replace the destination.
func safeTransport() *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil || port != "443" {
				return nil, ErrRestricted
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, ErrNetwork
			}
			for _, ip := range ips {
				if !publicIP(ip) {
					return nil, ErrRestricted
				}
			}
			dialer := net.Dialer{Timeout: 6 * time.Second}
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
			return nil, ErrNetwork
		},
		TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout: 30 * time.Second, MaxConnsPerHost: 6, MaxResponseHeaderBytes: 64 << 10,
	}
}

// purpose distinguishes HTML from credential-free image and playback requests.
type purpose int

const (
	page purpose = iota
	cover
	stream
)

// allowed checks both initial URLs and redirect hops against role-specific hosts.
func allowed(source string, u *url.URL, role purpose) bool {
	if u == nil || Name(source) == "" || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.Host == "" || u.Host != u.Hostname() || len(u.String()) > 8192 || strings.ContainsAny(u.Path, "\\\r\n\x00") {
		return false
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == ".." || part == "." {
			return false
		}
	}
	host := u.Host
	if role == page {
		return host == Name(source)
	}
	if source != MissAV && source != Jable {
		return false
	}
	if role == cover {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg", ".png", ".webp":
		default:
			return false
		}
		return host == Name(source) || source == MissAV && (host == "fourhoi.com" || host == "cdn-missav.net" || host == "static.missav.live") || source == Jable && (host == "assets-cdn.jable.tv" || host == "cdn.jable.tv")
	}
	if host != Name(source) && !(source == MissAV && host == "surrit.com") && !(source == Jable && host == "cdn.jable.tv") {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".mp4", ".webm", ".m3u8", ".ts", ".m4s":
		return true
	}
	return false
}

// AllowedStream validates the syntax and origin of one playback or segment URL.
// Call OpenStream for every actual connection, including manifest children.
func AllowedStream(source, raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && allowed(source, u, stream)
}

// responseBody ends the revocation subscription when the caller closes a stream.
type responseBody struct {
	io.ReadCloser
	done func()
}

// Close releases the underlying body and cancels its request context.
func (b responseBody) Close() error { b.done(); return b.ReadCloser.Close() }

var singleRange = regexp.MustCompile(`^bytes=([0-9]{1,19}-[0-9]{0,19}|-[0-9]{1,19})$`)

// OpenStream opens an explicitly selected stream or its range for playback.
// The caller closes Body and must never pass remote manifests directly to a decoder.
func (c *Client) OpenStream(ctx context.Context, source, raw, byteRange string) (*http.Response, error) {
	if byteRange != "" && !singleRange.MatchString(byteRange) {
		return nil, online.ErrInvalid
	}
	return c.get(ctx, source, raw, stream, byteRange)
}

// get allows no referrers, client-supplied headers or cross-role redirects.
func (c *Client) get(ctx context.Context, source, raw string, role purpose, byteRange string) (*http.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	u, err := url.Parse(raw)
	if err != nil || !allowed(source, u, role) {
		return nil, ErrRestricted
	}
	c.mu.Lock()
	s := c.sites[source]
	c.mu.Unlock()
	if expected, ok := ctx.Value(sessionKey{}).(*session); ok && s != expected {
		return nil, context.Canceled
	}
	if s == nil || !s.Enabled {
		return nil, ErrDisabled
	}
	client := http.Client{Transport: c.transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || !allowed(source, req.URL, role) {
			return ErrRestricted
		}
		req.Header.Del("Referer")
		if role == page && (strings.HasPrefix(req.URL.Path, "/login") || strings.HasPrefix(req.URL.Path, "/signin")) {
			return online.ErrUnauthorized
		}
		if role == page && (strings.TrimRight(req.URL.Path, "/") != strings.TrimRight(u.Path, "/") || req.URL.Query().Encode() != u.Query().Encode()) {
			return ErrRestricted
		}
		return nil
	}}
	if role == page {
		client.Jar = s.jar
	}
	if role != stream {
		client.Timeout = 18 * time.Second
	}
	requestCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	done := func() { stop(); cancel() }
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, raw, nil)
	if err != nil {
		done()
		return nil, online.ErrInvalid
	}
	req.Header.Set("User-Agent", "Momo-MyGo")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	resp, err := client.Do(req)
	if err != nil {
		done()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if s.ctx.Err() != nil {
			return nil, context.Canceled
		}
		if errors.Is(err, ErrRestricted) {
			return nil, ErrRestricted
		}
		if errors.Is(err, online.ErrUnauthorized) {
			return nil, online.ErrUnauthorized
		}
		return nil, ErrNetwork
	}
	resp.Body = responseBody{resp.Body, done}
	switch {
	case strings.EqualFold(resp.Header.Get("Cf-Mitigated"), "challenge"):
		err = ErrVerification
	case resp.StatusCode == http.StatusUnauthorized:
		err = online.ErrUnauthorized
	case resp.StatusCode == http.StatusTooManyRequests:
		err = online.ErrRateLimited
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		err = online.ErrNotFound
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnavailableForLegalReasons:
		err = ErrRestricted
	case resp.StatusCode == http.StatusOK || role == stream && resp.StatusCode == http.StatusPartialContent:
		return resp, nil
	default:
		err = ErrNetwork
	}
	if role == page && (resp.StatusCode == 403 || resp.StatusCode == 503) {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if verification(b) {
			err = ErrVerification
		}
	}
	resp.Body.Close()
	return nil, err
}

// verification recognizes challenge pages without invoking any scripts.
func verification(b []byte) bool {
	text := strings.ToLower(string(b))
	for _, marker := range []string{"_cf_chl_opt", "cf-chl-", "<title>just a moment", "<title>attention required", "verify you are human", "<title>captcha", "<title>security verification"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// read bounds decoded bytes and strips errors from the remote connection.
func (c *Client) read(ctx context.Context, source, raw string, role purpose, limit int64) ([]byte, *url.URL, error) {
	r, err := c.get(ctx, source, raw, role, "")
	if err != nil {
		return nil, nil, err
	}
	defer r.Body.Close()
	if r.ContentLength > limit {
		return nil, nil, ErrLayout
	}
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/") || strings.Contains(contentType, "bittorrent") {
		return nil, nil, ErrRestricted
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if err != nil {
		return nil, nil, ErrNetwork
	}
	if int64(len(b)) > limit {
		return nil, nil, ErrLayout
	}
	return b, r.Request.URL, nil
}

// Cover returns bounded image data after validating the actual format and dimensions.
func (c *Client) Cover(ctx context.Context, link online.Link) ([]byte, error) {
	u, err := url.Parse(link.Raw())
	if err != nil {
		return nil, ErrRestricted
	}
	for _, source := range []string{MissAV, Jable} {
		if !allowed(source, u, cover) {
			continue
		}
		b, _, err := c.read(ctx, source, link.Raw(), cover, 5<<20)
		if err != nil {
			return nil, err
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || format != "jpeg" && format != "png" && format != "webp" || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 12_000_000 {
			return nil, ErrLayout
		}
		return b, nil
	}
	return nil, ErrRestricted
}

// document parses just one HTML response and never follows embedded resources.
func (c *Client) document(ctx context.Context, source, raw string) (*html.Node, *url.URL, error) {
	b, u, err := c.read(ctx, source, raw, page, 4<<20)
	if err == nil && verification(b) {
		err = ErrVerification
	}
	if err == ErrVerification || err == online.ErrUnauthorized {
		s := ctx.Value(sessionKey{}).(*session)
		return nil, nil, &pageChallenge{reason: err, source: source, target: online.NewLink(raw), generation: s.generation}
	}
	if err != nil {
		return nil, nil, err
	}
	root, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, nil, ErrLayout
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	return root, u, nil
}
