package webmedia

import "github.com/YuanZhe-99/MyGo-MediaCore/online/web"

// sites holds the domain and routing rules specific to each adapter.
var sites = map[string]web.Site{
	MissAV: {Domain: "missav.live", Editable: true, Render: true, AllowRedirects: true, Media: true,
		PathKey: func(p string) string { return logicalPath(MissAV, p) },
		AllowAsset: func(origin, host string, role web.Purpose) bool {
			if role == web.Cover {
				return host == "d.surrit.com" || host == "fourhoi.com" || host == "cdn-missav.net" || host == "static."+origin
			}
			return host == "surrit.com"
		}},
	Jable: {Domain: "jable.tv", Editable: true, Render: true, AllowRedirects: true, Media: true,
		PathKey: func(p string) string { return logicalPath(Jable, p) },
		AllowAsset: func(origin, host string, role web.Purpose) bool {
			return host == "cdn."+origin || role == web.Cover && host == "assets-cdn."+origin
		}},
	Mag18: {Domain: "18mag.net"},
}

// Name returns the default domain for a known adapter.
func Name(source string) string { return sites[source].Domain }

// PlayerSelector selects the site's main control container, excluding related previews.
func PlayerSelector(source string) string {
	switch source {
	case MissAV:
		return `.plyr:has(video.player)`
	case Jable:
		return `.plyr:has(video#player)`
	}
	return ""
}

// Domain validates a film domain override separately from resource search.
func Domain(source, value string) (string, bool) {
	host, ok := sites[source].DomainName(value)
	return host, ok && host != Name(Mag18)
}

// Website returns a fixed external landing page, never a caller-supplied address.
func Website(source string) string {
	if host := Name(source); host != "" {
		return "https://" + host + "/"
	}
	return ""
}
