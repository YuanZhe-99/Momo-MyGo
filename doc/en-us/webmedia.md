# Online sources and access

Momo MyGo provides opt-in online source browsing, playback resolution, and separate download resource search. Access only sites and content you are authorized to use. Opening Online requests a page. Resource searches start when you submit a query or browse the latest resources. Library scans, metadata Fetch and pairing never initiate these requests. Source switches and film domains are local preferences. Disabling a site or changing its domain cancels its requests and discards its session. Locking closes all website sessions.

## Available operations

The following table describes the routes the app can try. Actual availability of third-party site routes and direct stream extraction depends on the configured site's current page structure, regional reachability, sign-in or verification requirements, and authorized material.

| Source | Browsing | On selection |
|---|---|---|
| MissAV (`missav.live`) | Discovery, release and addition lists, popular and subtitled listings, genres, performers, studios, series and text search | Read the film page and its related categories. Resolve a video only on request. |
| Jable (`jable.tv`) | Discovery, additions, popular listings, categories, tags, performers and text search | Read the film page and its related categories. Resolve a video only on request. |
| `18mag.net` | Latest resources and text search | Read a selected resource page if the result has no magnet URI. Review it separately before [downloading](downloads.md). |

Film release, site addition and resource publication dates have distinct meanings. A missing date stays unknown. A date range stays fixed while you page through a list, even after midnight. Discovery offers shortcuts from recent cards. Open **Categories** for the site's directory, which excludes navigation, hidden templates, advertisements and count links. Entries keep their source order and are identified by site, category type and item. Date, duration and additional category filters use the fields on the requested page. A missing field cannot satisfy a filter. A filtered page can be empty even when another page is available.

**Popular** opens a dedicated listing. On MissAV, select a daily, weekly or monthly chart. Each chart keeps its own period when you turn the page. The addition and category lists offer separate site orders by views over a period, total views, saves, publication date or release date. The app preserves the chosen order across pages, removes duplicates and displays a rank only when the source supplies it. Jable uses the site's `hot` list and preserves its order. On either site, sorting by title or duration applies within each page.

Momo MyGo requests MissAV lists, searches, categories, details and playback in the app language. Simplified Chinese uses `/cn/`, Traditional Chinese uses the root path, Japanese uses `/ja/` and English uses `/en/`. Jable uses its default Chinese routes. The app ignores alternate language links, checks the destination and declared page language, and reports a mismatch instead of following a language switch. Changing language cancels pending pages and restarts pagination. Selected categories and filters keep their identifiers while the app reloads their names. The film identifier, original title, audio and subtitles remain independent of the interface language. The system browser controls navigation after external handoff.

MissAV listings distinguish film cards from numbered channel links. Cards show the title supplied on the listing and capitalize the catalog code without fetching individual detail pages. The image loader checks lazy image attributes and poster addresses against the site's artwork policy. Permission to load artwork from a host grants no permission to play video from it.

On a film page you can follow the site's category links or open a related film. Back returns to the previous film and its scroll position. Details and playback share up to ten distinct recommendations from the same page and source. The player toolbar lets you hide or show them without interrupting playback. The app excludes inactive templates, the current film and duplicate cards. Previews, tags and durations stay separate from the selected film.

Use **Favorites → Online** to filter saved items by source. The profile's `online-favorites.json` stores source references and display information locally. It excludes queries, credentials, image links and temporary playback addresses. These entries remain separate from paired library favorites. Removing an entry leaves library files and downloads untouched.

## Verification and playback

The app distinguishes a verification prompt, a login requirement, denied access, rate limiting, an unrecognized layout and a genuine empty result. With a supported engine, **Verify in a private window** opens the requested page in an isolated session. Complete the site's check yourself, then close the desktop window or tap **Recheck** on Android. Android Back and Cancel abandon the check. The app retries the interrupted page, playback lookup or resource review with that site's temporary cookies. A successful page read determines access. Verification cannot confirm a download.

Opening a site in an external browser leaves that browser's cookies separate. On systems without isolated sessions, retry the original operation after access changes, switch sites or leave the source disabled. Returning to another page or revoking access invalidates a pending handoff.

Windows, macOS, Linux and Android load film pages in [isolated browser views](platform-notes.md) when available. The engine manages its connections, runs site scripts and may load embedded resources. Momo renders listings and details with native controls. Each page has a time and size limit. MissAV detail reads wait briefly for dynamically inserted recommendations. Playback lookup skips that wait. Direct HTML reads for magnet search and devices without an isolated engine do not run site scripts. Direct requests check DNS answers, reject non-public destinations and verify the TLS hostname. Native artwork and stream requests carry no page cookies. Image reads are limited to 5 MiB and 12 million pixels. Film pages can redirect within the configured HTTPS host. Variable path prefixes are separate from favorite identifiers. Changing hosts requires saving a new domain in Sources.

Playback resolution reads the selected film page again and checks the item identity. It accepts direct HTML video choices, checks explicit expiration and leaves ambiguous players, embedded frames and script-only players to the website. Playback clients must check each manifest child and redirect through the same source policy. Temporary URLs stay out of the catalog, peer state and diagnostics.

Desktop and Android players receive a temporary loopback address for the selected video. For MP4 and WebM the player can request byte ranges. For unencrypted HLS video on demand with MPEG-TS segments, the app rebuilds supported playlists with local addresses and checks each variant and segment before fetching it. Fragmented MP4 HLS playlists, encrypted streams, unknown playlist directives and unsupported containers require the website. No stream URL is sent to an external player.

Use **Quality & source** to switch between native choices. When playback requires a website player, Momo automatically expands the site's main player and its controls inside an isolated view. The original page remains visible if the player cannot be identified uniquely or the site needs verification. The website controls playback and may require another tap. Website progress stays separate from native playback. Closing the in-app player retires its web session. If the engine is unavailable, the system browser opens and its tabs remain under your control. After a connection failure or an expired link the app can look up the same item again once. Back closes the menu, exits full screen, then returns to the film.

Resume points belong to the site and item in the current unlocked session. A different reported duration starts a fresh timeline. Disabling a site clears its positions. App Lock and quitting clear all positions. They never enter library history, local edition progress or peer sync.

## Resource review

Only a submitted search sends text to `18mag.net`. Browsing its listings requires a separate action. A row can carry a site reference before its magnet is known. On selection the adapter checks the detail page identity and title, keeps a single recognized BitTorrent info hash and drops trackers, web seeds and other parameters. Search and review never contact a tracker or start a transfer. The download engine checks the candidate and the destination's grant again on confirmation.
