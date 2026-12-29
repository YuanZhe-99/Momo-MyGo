# User Guide

This guide walks through installing Momo MyGo, indexing local and NAS media folders, fetching metadata and organizing files safely, pairing computers and Android devices into one global library, managing downloads and migrations, playing media, and running headless nodes.

## 1. Installation

Download the package for your platform from [GitHub Releases](https://github.com/YuanZhe-99/Momo-MyGo/releases):

| Platform | Package | Installation |
|---|---|---|
| **Windows** (x64, ARM64) | `momo-mygo-<version>-windows-<arch>-setup.exe` or `.zip` | Run the setup installer for a standard per-user installation (no administrator prompt), or extract the portable `.zip` into any writable folder. |
| **macOS** (Apple silicon, Intel, 14+) | `momo-mygo-<version>-darwin-<arch>-installer.dmg` | Open the `.dmg` disk image and drag **Momo MyGo** into `/Applications`. |
| **Linux** (x64, ARM64) | `.deb` or `.tar.gz` | Run `sudo apt install ./momo-mygo_<version>_<arch>.deb`, or unpack the `.tar.gz` archive and run `./install.sh` to install under `~/.local` without root. Install `libayatana-appindicator3-1` if your desktop uses StatusNotifier tray icons. |
| **Android** (ARM64, Android 8.0+) | `Momo-MyGo-<version>-android-arm64.apk` | Open the APK on your phone, foldable, or tablet and allow installation. |
| **Headless Linux / NAS / Docker** | `momo --headless` or `Dockerfile` | Run the Linux binary with `--headless`, or deploy the container image (see [Section 7](#7-headless-deployment-and-cli-reference-momo)). |

### macOS Gatekeeper & Windows SmartScreen Notes

macOS releases are signed with an Apple Development certificate (preserving Keychain and local-network permissions across updates) rather than notarized through Apple's App Store pipeline. If Gatekeeper blocks first launch after downloading from a browser, clear the quarantine attribute once in Terminal:

```bash
xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"
```

Windows installers are not Authenticode-signed; if SmartScreen prompts on first run, click **More info → Run anyway** after verifying the file against `SHA256SUMS.txt`.

### Unified Android Package

Momo MyGo ships one unified, 16 KB page-aligned ARM64 Android package (`Momo-MyGo-<version>-android-arm64.apk` / `.aab`) bundling both `libaria2c.so` (`aria2 1.37.0`, so phones and tablets can download BitTorrent, magnet, and direct HTTP(S) links locally or delegate them to paired computers) and `libeasytier_ffi.so` (`EasyTier v2.7.2`, powering built-in in-process non-VPN EasyTier networking alongside the `EasyTier MyGo` App Network Assistant).

### Optional FFmpeg Installation

Momo MyGo scans libraries, parses MP4/MOV and MKV/WebM headers, fetches metadata, organizes files, synchronizes peers, and plays natively supported formats without external tools. Desktop installers do not bundle FFmpeg; open **AV1 Optimize** on desktop to install a private, checksum-verified FFmpeg `9.1` runtime in one click (no administrator rights required), choose an existing portable `ffmpeg` executable, or install `ffmpeg` and `ffprobe` via your OS package manager (`winget`, Homebrew, `apt`) and click **Re-check** without restarting. Having `ffmpeg` and `ffprobe` unlocks three optional capabilities on desktop and headless nodes:
- Extended container and stream probing (`ffprobe`) for uncommon formats.
- Temporary on-demand **Live Transcode** (`720p` / `480p`) and lossless **Direct Stream** remuxing for remote devices.
- Permanent **AV1 Optimize** encoding and VMAF/SSIM quality verification.

## 2. First Run and Adding Media Libraries

### Index-Only vs. Organize Mode

When you launch Momo MyGo for the first time, the setup wizard lets you pick your display language and register your first media folder (a local folder, external USB drive, or mounted SMB/NFS network share). You can manage libraries anytime under **Settings → Libraries**:

Open **Settings** with `Ctrl+,` or `⌘,`. Search for an option and select a result to jump to it. On desktop, `Alt+Left` clears the search first. With the search empty, it closes Settings and leaves the underlying page in place. Playback defaults are under **Playback**. Change sensitive notification previews under **Notifications**. Device name and network shortcuts are under **Devices & network**. On Android, select a category and use Back to return to the directory. In **History**, clearing watch history affects every record, including those hidden by filters. Confirm only if you also want the change to sync to paired devices.

| Library Mode | Modifies Disk Files? | Cover & NFO Storage | Best For |
|---|---|---|---|
| **Index-only** *(default)* | Never | Stored inside Momo MyGo's local `assets/` data folder | Read-only NAS shares, active download folders, or collections whose folder layout you manage yourself |
| **Organize** | Only when an organize plan is applied | Writes `<stem>.nfo` and `<stem>-poster.<ext>` beside each primary video after your first confirmed **Apply** | Dedicated collections you want structured consistently by studio, year, series, or catalog code |

### Browsing, Filtering, and Sorting

- **Views & card sizes**: Switch between **Grid** and **List** views in **Library**, **Favorites**, and **History**, and pick **Small**, **Medium**, or **Large** poster cards.
- **Sorting & stable shuffle**: Order items ascending or descending by **Updated**, **Name**, or **Year** (unknown years always group at the end), or choose **Random** — the shuffled order stays stable across page navigation and refreshes until the filter set changes or you click **Shuffle again**.
- **Facet filters**: Combine instant text search with scope pills (**All / Local / Remote** or a specific paired device), **Playable**, **AV1**, and searchable **Library**, **Studio**, **Performers**, **Series**, and multi-select **Tags** filters. Mobile devices with no synced works are hidden from catalog device filters and the sidebar device list by default (and remain visible under **Devices** and **Sync**).
- **Editions & multi-part works**: Files sharing a catalog code with identical cut and duration group into one **Edition** (such as multiple parts `cd1`/`cd2` or alternate resolutions/codecs), whereas distinct cuts (such as Director's Cut vs. Standard, or diverging durations) stay separate so resume positions never mix. You can reorder or assign multi-part numbers (`1..99`) directly in **Work Detail** or **Duplicates**, or relocate a work/edition/file to another library via **Move to library**.

### Finding a film online

Open **Online** and choose a source you have permission to use. Start with discovery, new releases or categories, or search by title or code. The available channels and filters depend on the source. A film added to a site today may have been released years ago. When comparing results, check which date the site supplies.

When a site moves, open **Sources → Browsing**, enter its trusted new domain and save. Clear the field and save to restore the default. Browsing and magnet search no longer ask for permission each session. Disable either in Sources. Downloads still require confirmation.

Select a film to see its details. Use the favorite action to keep it under **Favorites → Online**. This does not import a library file. Press **Play** to try native playback. When the website's player is required, its controls automatically fill the playback area. The site may require another tap to start. Choose a related film beside or below the player to open its details. Full screen hides recommendations. Back retraces the list, film and player screens. Playing directly from History returns to History in one step.

On Linux, install WebKitGTK 6.0 and restart Momo to enable embedded browsing. On Android, keep the system WebView up to date. If an isolated engine is unavailable, the website opens in your system browser. See [platform requirements](platform-notes.md).

### Offline Drives vs. Missing Files

Momo MyGo distinguishes an unmounted drive from a deleted file:
- **Library offline**: When an external drive or NAS mount is unplugged, its works remain browsable with a **Library offline** badge and are never deleted or synced as removals.
- **Missing**: If a library folder is mounted and healthy, but specific files were deleted outside Momo MyGo, they appear under the **Missing** filter. Use **Remove** in **Work Detail** or the two-step **Clean up missing files** action in **Settings → Libraries** to prune stale database records without deleting any remaining metadata or favorites.

## 3. Automatic Metadata (Fetch), Review, and File Organization

### Configuring Metadata Sources (`Sources`)

All online metadata providers start disabled so Momo MyGo never sends unsolicited network traffic:

1. Open **Sources** in the sidebar (or via `Ctrl+K` / `⌘K`).
2. Enable only the source groups you want to use, adjust their priority order, and click **Configure** on keyed sites (such as StashDB, ThePornDB, or optional cookie-authenticated sites) to save credentials in your OS keychain. You can also add custom HTTP(S) JSON catalog endpoints.
3. Click **Check sources** to verify connectivity and latency.
4. Under **This device**, toggle **Background auto-fetch** and choose a rate-limit profile (**Gentle**, **Balanced**, or **Fast**). Per-library source overrides can also be configured when a library needs different providers from the global default.
5. Open a pending verification request in **Sources**, **Tasks** or the affected work. Each site shows how many works are waiting. Where available, choose **Verify in a private window**, complete the check and close the desktop window or tap **Recheck** on Android. The app retries the original requests. External browsers keep their own sessions. You can recheck, skip the site or cancel an affected task. See [verification and credentials](automation-and-fetch.md).

You can trigger metadata updates for an entire library, click **Fetch info** on any card or **Work Detail** header, or open **Targeted fetch** in **Work Detail** to refresh specific fields from a chosen source.

### Resolving Conflicts and Locking Fields (`Review`)

- Whenever you manually edit a field (title, catalog code, studio, release date, performers, tags, synopsis) with field locking enabled, a lock icon protects that field from future Fetch runs, imports, and peer sync.
- When two sources disagree on an unlocked field, or an imported watch position does not match a local edition's duration, Momo MyGo creates an item in **Review**. Open **Review** to compare current and candidate values side by side, pick individual fields (or **Combine** performers and tags), or batch-resolve items with **Keep current** / **Accept best**. Recent Fetch batches can also be reverted via **Undo**.

### Organizing Files (`Organize`) and Cleaning Duplicates (`Duplicates`)

1. Open **Organize**, select a library, switch its mode to **Organize**, and choose or customize a path template (using `{Year}`, `{Studio}`, `{Series}`, `{Performer}`, `{Namespace}`, `{Code}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Subtitle}`, `{Part}`, `{Ext}`).
2. Optional per-library settings let you customize the **Unknown year** folder name, **Part numbering** style (`cd1`, `1`, `01`, `part1`), an **Uncoded files folder** (keeping original filenames for items without a catalog code), and **Confirm before moving** (to preview every batch manually rather than auto-organizing new changes).
3. Review the **Dry Run** preview — companion `.nfo`, poster, and subtitle sidecars move automatically with their video, and any path collision is flagged safely without overwriting.
4. Click **Apply** to execute the journaled move, or **Undo** to restore the last batch to its original paths.

Open **Duplicates** to scan across one or all libraries for byte-identical copies, same-cut quality alternatives (with **Keep subtitle**, **Best quality**, or **Smallest size** presets), and suspected unnumbered multi-part files (**Mark as parts**). Removed duplicates move into the library's `.momo-recovery/sync/` recovery tab for easy restoration before permanent deletion.

## 4. Pairing Devices, Global Library, and Sync

### Enabling Remote Access, Unified Networking, and Pairing (`Devices`)

1. On the inviting computer, turn on **Devices → Remote access**. Check **This device's addresses** for the actual TCP port. The system assigns a free port and saves it for reuse. Recheck firewall and container mappings if it changes.
2. Open **Connect device**. The QR code and six-digit code represent the same invitation. It expires after five minutes, one successful use or five incorrect attempts. Replacing the invitation or changing the listener also retires it. If it disappears, issue a new one and discard old copies.
3. On the other device, choose one method.
   - **Scan or paste** the complete invitation from the trusted computer. Android submits a scanned `momo://pair` invitation directly. It contains the code and certificate fingerprint. Keep the link private.
   - **Choose a discovered device** on the LAN, an EasyTier MyGo shared network or built-in EasyTier. Preview the selected address without sending a code. Check the network and `4×4` device ID. Compare the application ID and full SHA-256 fingerprint with `node` and `fp` in the inviting computer's link. Confirm with the six-digit code only if they match. Editing the selected target clears the preview and code. Select the card again to repeat verification.
   - **Enter a target manually** using its `4×4` ID, `host:port` or URL and the six-digit code. This path skips the card preview. Use the full invitation when you need the expected fingerprint before connecting.

If discovery is empty, check that both devices share the intended network. Refresh discovery to probe for devices. Refreshing this computer's addresses only updates its own announcement. For a paired computer, **Addresses** lets you set local overrides ahead of its shared and automatic addresses. See [peer networking](peer-network.md) for routing and certificate checks.

On Android, open **Me → Devices** to pair. The phone contacts paired computers on startup and when returning to the foreground. You can browse local and cached items while it connects. Each computer's library appears as it becomes available. Pull down in **Library** to refresh a connection that's still pending.

### Sharing Modes (`Stream` and `Sync`)

Pairing two devices automatically enables streaming, delegated downloads, personal-data sync, and desktop AV1 optimization assistance across all regular local libraries until you remove the device. Open **Sync** (or **Devices**) to optionally turn on two-way file synchronization between computers. A new computer-to-computer link uses an explicit request so the recipient can choose its own local library:

1. On the initiating computer, choose **Sync** for the local library and paired computer. If no remote library is bound yet, Momo MyGo sends a sync request (automatically trying saved fallback addresses) and shows **Waiting for choice** on both **Sync** and **Devices**. If the other computer is temporarily unreachable, the card displays **Delivery failed** with **Retry** and **Cancel request** buttons and also retries automatically once the device comes back online.
2. On the recipient computer, a desktop notification and a request card appear in **Sync** and **Devices**. Choose the local library that should be linked. A same-name library may be suggested, and you can select a different library from the picker.
3. Click **Accept and sync**. The two selected libraries are bound on both computers. Click **Decline** when the request is unexpected.
4. If both libraries already contain files, open the initial-sync preview on the initiating computer and confirm **Merge both** or a baseline strategy before transfers begin.

The library name in the request is a label to help recognition. It never creates a binding by itself, and creating a second library with the same name is unnecessary.

Each **(Library × Paired Device)** pair operates in one of two modes (removing the device revokes all access immediately):

| Mode | Supported Peers | What Travels |
|---|---|---|
| **Stream** *(default on pair)* | Computers & Android | Lightweight availability index, on-demand metadata/covers/search, remote video streaming, delegated downloads, desktop AV1 assistance, and automatic bilateral personal-data sync (favorites, ratings, lists, history, progress). Video files stay on the host computer. |
| **Sync** | Computer ↔ Computer (requires both PCs to accept **Sync**) | Full two-way synchronization of video files, companion sidecars, metadata, covers, field locks, organize templates, and user data over mutual TLS 1.3. |

### Initial Sync Strategies and Recovery Area

- **Zero-retransfer intelligence**: If both computers already hold identical video files, Momo MyGo matches them by fast fingerprint and SHA-256 and aligns organized folder moves locally with **0 bytes** re-downloaded.
- **Initial sync preview**: When linking two non-empty PC libraries in **Sync** mode for the first time, Momo MyGo pauses for you to preview and confirm **Merge** (default — keeps unique files from both sides) or **Use one side as baseline** (moves extra files on the other side into its local recovery area), plus how to handle same-cut alternate encodes (such as keeping each local encode or preferring AV1).
- **Deletion recovery & outage protection**: Remote deletions move files into `<libraryRoot>/.momo-recovery/sync/` for **14 days** by default (configurable per device: `Off / 7 / 14 / 30 days`). If a drive unplugs, mounts empty, encounters an I/O error, or trips the mass-delete threshold, sync automatically enters a **Paused warning** state emitting **zero** deletion tombstones until you check the drive and click **Resume**.
- **Live transfer progress & resumable transfers**: Both receiving and sending computers show live progress bars, remaining files, byte totals, transfer speed, and resume indicators on **Sync** (as well as **Home**, the navigation bar, **Tasks**, and the system tray). Stopping or interrupting a transfer keeps partially downloaded chunks in `<libraryRoot>/.momo-staging/` and resumes automatically when sync runs again.
- **If a request is waiting**: Keep Momo MyGo running for an immediate desktop notification, or open **Sync** after restarting the app. Requests are persisted, so a temporary offline period does not remove them. A request remains pending until the recipient chooses a local library and accepts or declines it.
- **Safely stopping sync, removing devices & clearing alerts**: Switching a library from **Sync** back to **Stream** asks for confirmation, keeps all synced video files on both computers, and notifies the other computer so both sides converge to **Stream**. Removing a paired device opens a confirmation dialog (on computers with active **Sync** libraries, it lists every affected library, offers a one-click **Switch all to Stream only (keep paired)** option, and requires an explicit checkbox before removal; on Android it expands an inline confirmation bar), notifies the other device symmetrically when online, and resets stale sync sessions cleanly if you pair again later. Transient sync errors can be retried or cleared inline via **Clear error** on **Sync**, and finished or stuck alerts in **Tasks** can be dismissed individually or cleared with **Clear alerts**.

## 5. Downloads and Importing Existing Libraries

### Local and Paired-Device Downloads (`Downloads`)

Open **Downloads** from desktop navigation, `Ctrl+K` / `⌘K` or the Android dock. Only download content you own or have permission to download.

To look for a resource, start from a film's details or a new download. Review the editable code or title and the destination site before searching. Select a result, check the device and library, then confirm. The results stay open so you can continue browsing. Use **View queue** to locate the new job. If you already have a link or torrent, follow these steps.

1. Pick a destination: a local library on **This device**, or any regular library on a paired computer (enabled automatically once paired).
2. Paste an HTTP(S) URL or `magnet:` link, or select a `.torrent` file, and submit.
3. Direct HTTP(S) transfers work out of the box everywhere. For BitTorrent/magnet downloads on desktop, open **Settings → Download settings** to install the checksum-verified managed `aria2` binary in one click, point to a local `aria2c` path, or connect an external `aria2` JSON-RPC server. On Android, the unified APK runs bundled `aria2` locally (defaulting to **Wi-Fi only**), and completed on-device downloads can be exported to any public folder via **Save a copy** after choosing an archive directory in **Download settings**.

### Importing from Peach and Jellyfin (`Import`)

Open **Import** to run a strictly read-only, repeatable migration into a chosen local library:
- **`Peach Data` folder**: Point to your `Peach Data` directory (or `ledger.db`). Momo MyGo snapshots the SQLite database safely in read-only mode (ignoring sensitive tunnel tokens and secret folders), matches online files in your target library, and imports titles, studios, performers (with aliases and `.img` avatars), studio logos, covers, tags, playlists, `0–100` → `1–5` star ratings, and watch progress.
- **Jellyfin server**: Sign in with your Jellyfin URL and username + password (or API key) to test the connection and import favorites, play counts, watch positions, and missing primary covers. You can combine Peach metadata with Jellyfin watch state in one previewed run; mismatched edition durations are held safely in **Review** instead of overwriting timestamps.

## 6. Video Playback and AV1 Optimization

### Multi-Source Playback and Mobile Gestures

- **Desktop player**: Plays inside the main pane, pops out into a separate window, or expands to edge-to-edge fullscreen (`F` / double-click / `Esc`), automatically keeping the display awake while video is playing and releasing the lock on pause, end, or close. Use the unified source popover in the player HUD to switch editions, local/remote files, or **Direct Play / Direct Stream / 720p / 480p**, or click **Open externally** to hand off multi-track audio/subtitle files to MPV, VLC, or your system player.
- **Android player**: Embeds AndroidX Media3 / ExoPlayer with automatic aspect-ratio rotation, in-app audio and subtitle track selection, and automatic screen-awake management. Drag horizontally on the video to preview and seek; in **Settings → Playback gestures**, you can also enable vertical left-side window brightness and right-side player volume swipes (with optional per-device level memory) or lock controls during viewing. Works can also be cached via **Save offline** in **Work Detail** (separate from **On-device downloads**).

### Verified AV1 Optimization (`AV1 Optimize`)

Open **AV1 Optimize** to set up FFmpeg and reclaim disk space without risking originals:
1. Opening **AV1 Optimize** automatically checks FFmpeg and encoders on your machine. If FFmpeg is not yet installed, click **Install FFmpeg** for a private checksum-verified installation under Momo MyGo's data folder, click **Choose ffmpeg…** to select an existing local binary, or copy the platform install command and click **Re-check** (clicking **Probe details** reveals redacted per-encoder check results).
2. Under **Library rules**, enable optimization for a library, choose a quality preset (**Visual first**, **Balanced**, or **Archival**), a minimum space-savings threshold (default `20%`), and how to handle originals (**Replace** via recovery area, **Keep both**, or **Archive original** locally or to a paired backup computer). You can also offload jobs to any online paired computer with AV1 encoding (enabled automatically once paired).
3. Under **This device**, configure CPU thread limits, **Only on AC power**, **Only when idle**, and minimum free disk space; background encoding pauses automatically during active video playback. Originals replaced by AV1 can be restored byte-for-byte from the recovery list at any time before retention expiry.

## 7. Headless Deployment and CLI Reference (`momo`)

The `momo` executable accepts the following startup flags and environment variables:

| Flag | Environment Variable | Purpose |
|---|---|---|
| `--headless` | — | Run the full node core, local API, downloads, and peer server without opening a GUI window. |
| `--data-dir PATH` | `MOMO_DATA_DIR` | Override the node data directory (for example `/data` in Docker or `/srv/momo` on a server). |
| `--profile NAME` | `MOMO_MYGO_PROFILE` | Run an isolated profile (`Momo-MyGo-<NAME>`) with its own databases, keychain scope, and lock. |
| `--listen ADDR` | — | Override the loopback HTTP API bind address (default `127.0.0.1:0` ephemeral port; pass e.g. `127.0.0.1:18080` for local scripting). |
| `--remote-access` | — | Enable the mutual-TLS 1.3 peer listener and `_mygo._tcp.local.` LAN mDNS discovery (`5353/udp`) on startup. |
| `--peer-listen ADDR` | — | Set the preferred peer bind address. Port `0` asks the OS to allocate a port. Check the actual address in startup output. |
| — | `MOMO_API_TOKEN` | Set an in-memory bearer token (`>= 32` printable non-whitespace ASCII characters, never written to disk) for `/api/v1/*` automation scripts. |
| — | `MOMO_AUTOPAIR_URI` | Attempt pairing with a current invitation on headless startup or first GUI foreground entry. Remove it from the launch environment after use. |

Example headless administration calls against `/api/v1` (started with `--listen 127.0.0.1:18080`):

```bash
export API="http://127.0.0.1:18080/api/v1"
export AUTH="Authorization: Bearer $MOMO_API_TOKEN"

# Check node status, libraries, and active warnings
curl -sH "$AUTH" "$API/status"

# Register a library in Index-only mode and trigger a scan
curl -sX POST -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"name":"NAS Movies","roots":["/media/movies"],"mode":"index_only"}' "$API/libraries"

# Create a 5-minute pairing invite URI for your desktop or phone
curl -sX POST -H "$AUTH" "$API/peers/invite"

# Allow or revoke delegated downloads from a paired device into a specific library
curl -sX PUT -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"allowed":true}' "$API/peers/<NODE_ID>/downloads/<LIBRARY_ID>"
```

Note: Because GUI and `--headless` runs share an OS kernel lock on `<dataDir>/momo.instance.lock`, stop the GUI app (or pass a separate `--profile` / `--data-dir`) before starting a headless instance on the same machine.

## 8. Privacy, Backups, and Troubleshooting

- **Privacy Blur & App Lock** — Press `Ctrl+Shift+B` (`⌘⇧B` on macOS) or click the eye icon in the navigation bar to blur covers and hide titles immediately. Enable **App Lock** in **Settings → Security & privacy** to protect the app with a PIN, biometric unlock where supported, and automatic locking when idle or when the screen locks. Locking clears the command palette query, its search results and any unsubmitted download link.
- **Database snapshots & library archives** — In **Settings → Diagnostics**, export an integrity-checked snapshot of all three local SQLite databases or stage a restore for the next startup. Use **Sync** to export a single library's portable `.tar.gz` archive of metadata and covers with optional passphrase encryption (`AES-256-GCM`). The app retains the seven newest local update snapshots (`upgrade-backup-*`).
- **Diagnostics export**: Open **Settings → Diagnostics → Export diagnostics** (or `GET /api/v1/diagnostics`) to save a JSON health bundle containing database sizes, FFmpeg/FFprobe detection status, AV1 encoder probe results and redacted failure reasons, recent tasks, and recent optimizer jobs — with all bearer tokens, cookies, API keys, titles, and local filesystem paths automatically redacted.
