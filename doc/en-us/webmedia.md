# Online sources and access

Online browsing and resource search use separate, opt-in sources. Use only sites and content you are authorized to access. The local library, [metadata Fetch](automation-and-fetch.md), pairing and background scans never initiate these requests. Enabling a site permits requests during the current session. Disabling it cancels active requests and discards its cookies. Locking the app closes all site sessions.

## Available operations

The following table describes the routes the app can try. A listed operation can be unavailable because of site rules, location, a sign-in requirement, verification or a page change. Access to both film sites and native playback still require live acceptance with authorized material.

| Source | Browsing | On selection |
|---|---|---|
| `missav.live` | Discovery, release and addition lists, popular and subtitled listings, genres, performers, studios, series and text search | Read the film page and its related categories. Resolve a video only on request. |
| `jable.tv` | Discovery, additions, popular listings, categories, tags, performers and text search | Read the film page and its related categories. Resolve a video only on request. |
| `18mag.net` | Latest resources and text search | Read a selected resource page if the result has no magnet URI. Review it separately before [downloading](downloads.md). |

Film release, site addition and resource publication dates have distinct meanings. A missing date stays unknown. Each category belongs to its original site. A date range stays fixed while you page through a list, even after midnight. Date, duration and additional category filters operate on fields available on the requested page. A missing field cannot satisfy a filter. Sorting applies within a page. A filtered page may be empty even when another page is available.

On a film page you can follow the site's category links or open a related film. Back returns to the previous film and its scroll position. Only recommendations listed on that page by the same source appear here. Their previews, tags and durations stay separate from the selected film.

Use **Favorites → Online** to filter saved items by source. The profile's `online-favorites.json` stores source references and display information locally. It excludes queries, credentials, image links and temporary playback addresses. These entries remain separate from paired library favorites. Removing an entry leaves library files and downloads untouched.

## Verification and playback

The app distinguishes a verification prompt, a login requirement, denied access, rate limiting, an unrecognized layout and a genuine empty result. When available on Windows or macOS, **Verify in a private window** opens the requested page in an isolated session. Complete the site's check yourself and close the window. The app rechecks the interrupted page, playback lookup or resource review with that site's temporary cookies. A successful page read determines access. Verification cannot confirm a download.

Opening a site in an external browser leaves that browser's cookies separate. On systems without isolated sessions, retry the original operation after access changes, switch sites or leave the source disabled. Returning to another page or revoking access invalidates a pending handoff.

`internal/momo/webmedia` reads public HTML over HTTPS without executing site scripts. It keeps cookies in a separate in-memory jar for each site. Requests for artwork and playback carry no page cookies. Initial destinations and redirects must match the source's permitted hosts and purpose. The client resolves each new connection, rejects non-public network destinations and dials the checked address with TLS hostname verification. Image reads are limited to 5 MiB and 12 million pixels.

Playback resolution reads the selected film page again and checks the item identity. It accepts direct HTML video choices, checks explicit expiration and leaves ambiguous players, embedded frames and script-only players to the website. Playback clients must check each manifest child and redirect through the same source policy. Temporary URLs stay out of the catalog, peer state and diagnostics.

Desktop and Android players receive a temporary loopback address for the selected video. For MP4 and WebM the player can request byte ranges. For unencrypted HLS the app rebuilds supported playlists with local addresses and checks each variant and segment before fetching it. Encrypted streams, unknown playlist directives and unsupported containers require the website. No stream URL is sent to an external player.

Use **Quality & source** to switch between choices offered for this item. After a connection failure or an expired link the app can look up the same item again once. Retry repeats that lookup manually. Back closes the menu, exits full screen, then returns to the film. Leaving the player retires its local address and stops active reads.

Resume points belong to the site and item in the current unlocked session. A different reported duration starts a fresh timeline. Disabling a site clears its positions. App Lock and quitting clear all positions. They never enter library history, local edition progress or peer sync.

## Resource review

Only a submitted search sends text to `18mag.net`. Browsing its listings requires a separate action. A row can carry a site reference before its magnet is known. On selection the adapter checks the detail page identity and title, keeps a single recognized BitTorrent info hash and drops trackers, web seeds and other parameters. Search and review never contact a tracker or start a transfer. The download engine checks the candidate and the destination's grant again on confirmation.
