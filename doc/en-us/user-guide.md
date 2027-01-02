# User Guide

This guide walks through installing Momo MyGo, indexing local and NAS media folders, fetching metadata and organizing files safely, browsing opt-in online sources, pairing computers and Android devices into one global library, managing downloads and migrations, playing and optimizing media, running headless nodes, and managing local data, updates, uninstallation, and troubleshooting.

## 1. Installation

Download the package for your platform (and verify checksums against `SHA256SUMS.txt`) from [GitHub Releases](https://github.com/YuanZhe-99/Momo-MyGo/releases):

| Platform | Package | Installation |
|---|---|---|
| **Windows** (`x64`, `arm64`, Windows 10/11) | `momo-mygo-<version>-windows-<arch>-setup.exe` or `momo-mygo-<version>-windows-<arch>-portable.zip` | Run the setup installer for a standard per-user installation (no administrator prompt), or extract the portable `.zip` into any writable folder. |
| **macOS** (`arm64`, `amd64`, macOS 14.0+) | `momo-mygo-<version>-darwin-<arch>-installer.dmg` | Open the `.dmg` disk image and drag **Momo MyGo** into `/Applications`. |
| **Linux** (`amd64`, `arm64`, GTK 4.14+) | `momo-mygo_<version>_<arch>.deb` or `momo-mygo-<version>-linux-<arch>.tar.gz` | Run `sudo apt install ./momo-mygo_<version>_<arch>.deb`, or unpack the `.tar.gz` archive and run `./install.sh` to install under `~/.local` without root. Install `libayatana-appindicator3-1` for StatusNotifier tray icons and `libwebkitgtk-6.0-4` for embedded online views. |
| **Android** (`arm64`, Android 8.0+ / API 26+) | `Momo-MyGo-<version>-android-arm64.apk` | Open the APK on your phone, foldable, or tablet and allow installation. |
| **Headless Linux / NAS / Docker** (`x64`, `ARM64`) | `momo --headless` or `Dockerfile` | Run the Linux binary with `--headless`, or deploy the container image (see [Section 7](#7-headless-deployment-and-cli-reference-momo)). |

### macOS Gatekeeper & Windows SmartScreen Notes

macOS releases are signed with an Apple Development certificate (preserving Keychain and local-network permissions across updates) rather than notarized through Apple's App Store pipeline. If Gatekeeper blocks first launch after downloading from a browser, clear the quarantine attribute once in Terminal:

```bash
xattr -dr com.apple.quarantine "/Applications/Momo MyGo.app"
```

Windows installers are not Authenticode-signed; if SmartScreen prompts on first run, click **More info → Run anyway** after verifying the file against `SHA256SUMS.txt`.

### Unified Android Package

Momo MyGo ships one unified, 16 KB page-aligned ARM64 Android package (`Momo-MyGo-<version>-android-arm64.apk` / `.aab`, accompanied by `Momo-MyGo-<version>-android-arm64-sources.tar`) bundling both `libaria2c.so` (`aria2 1.37.0`, so phones and tablets can download BitTorrent, magnet, and direct HTTP(S) links locally or delegate them to paired computers) and `libeasytier_ffi.so` (`EasyTier v2.7.2`, powering built-in in-process non-VPN EasyTier networking alongside the `EasyTier MyGo` App Network Assistant).

### Optional FFmpeg Installation

Momo MyGo can scan libraries, parse MP4/MOV and MKV/WebM headers, fetch metadata, organize files, synchronize peers and play natively supported formats without FFmpeg. Desktop installers do not bundle FFmpeg. Open **AV1 Optimize** to install a private, checksum-verified FFmpeg `9.1` runtime, choose an existing portable executable, or install `ffmpeg` and `ffprobe` via your OS package manager and click **Re-check**. These tools enable three optional capabilities on desktop and headless nodes.
- Extended container and stream probing (`ffprobe`) for uncommon formats.
- Temporary on-demand **Live Transcode** (`720p` / `480p`) and lossless **Direct Stream** remuxing for remote devices.
- Permanent **AV1 Optimize** encoding and VMAF/SSIM quality verification.

## 2. First Run, Settings, and Media Libraries

### First-Run Onboarding, Settings, and Library Modes

On first launch, the setup tour lets you switch display languages live and register your first media folder (a local disk directory, external USB drive, or mounted SMB/NFS network share). You can manage libraries anytime under **Settings → Libraries**:

- **Navigating Settings**: Press `Ctrl+,` or `⌘,` to open the searchable **Settings** modal. Type an option name and pick a result to jump directly to its editor. On desktop, `Alt+Left` clears the search query first; when the query is already empty, it closes Settings and leaves the underlying page and edits intact. On Android, tap a category in the directory and use Back to return. Playback defaults live under **Playback**, sensitive desktop notification previews under **Notifications**, and device name and network shortcuts under **Devices & network**.
- Opening Momo MyGo manually shows the main window, even if the app is already running in the background. Under **Settings → General**, enable **Open at login** to start automatically. The separate tray or menu bar setting controls whether the window stays hidden at login.
- **Library modes**: Every registered library operates in either **Index-only** or **Organize** mode:

| Library Mode | Modifies Disk Files? | Cover & NFO Storage | Best For |
|---|---|---|---|
| **Index-only** *(default)* | Never | Stored inside Momo MyGo's local `assets/` data folder | Read-only NAS shares, active seeding folders, or collections whose folder layout you manage yourself |
| **Organize** | Only when an organize plan is applied | Writes `<stem>.nfo` and `<stem>-poster.<ext>` beside each primary video after your first confirmed **Apply** | Dedicated collections you want structured consistently by studio, year, series, or catalog code |

### Browsing, Filtering, and Sorting

- **Views & card sizes**: Switch between **Grid** and **List** views in **Library**, **Favorites**, and **History**, and pick **Small**, **Medium**, or **Large** poster cards. In **History**, clearing watch history removes every record — including entries hidden by active filters — and replicates that deletion to paired devices when confirmed.
- **Sorting & stable shuffle**: Order items ascending or descending by **Updated**, **Name**, or **Year** (unknown years always group at the end), or choose **Random** — the shuffled order stays stable across page navigation and refreshes until the filter set changes or you click **Shuffle again**.
- **Facet filters**: Combine instant text search with scope pills (**All / Local / Remote** or a specific paired device), **Playable**, **AV1**, and searchable **Library**, **Studio**, **Performers**, **Series**, and multi-select **Tags** filters. Mobile devices with no synced works are hidden from catalog device filters and the sidebar device list by default (while remaining visible under **Devices** and **Sync**).
- **Editions & multi-part works**: Files sharing a catalog code with identical cut and duration group into one **Edition** (such as multi-part `cd1`/`cd2` files or alternate resolutions/codecs), whereas distinct cuts (such as Director's Cut vs. Standard, or diverging durations) stay separate so resume positions never mix. Reorder or assign multi-part numbers (`1..99`) directly in **Work Detail** or **Duplicates**, or relocate a work, edition, or file to another library via **Move to library**.

### Online Browsing and Website Playback

Open **Online** and select an enabled source you have permission to use:
- Browse discovery feeds, new releases and categories, or search by keyword or catalog code. **Popular** opens the site's own list. On MissAV, select a daily, weekly or monthly chart. Open **Filters** to choose an available site order, such as weekly views or saves. Title and duration sorts apply to one page at a time. A number on a card comes from the site. Check the date label when filtering. A film added today may have an older release date.
- Choose **Website language** in the Online toolbar or in **Settings → General**. MissAV can follow the app or use a language of your choice. Jable requests its default Chinese pages. Leave **Strict language matching** off to keep browsing when the website returns another language. The setting is separate for each site. Original titles, audio and subtitles may use other languages.
- **Domain updates & toggles**: If an authorized site moves to a new domain, open **Sources → Browsing**, save the trusted new domain, or clear the field and save to restore the default. Online browsing and magnet search switches persist locally without re-prompting each session and can be disabled individually in **Sources** (downloads always require explicit confirmation).
- Scroll the wheel over the shortcut row or related films to move sideways, or swipe on a touchscreen. Open **Categories** for a searchable grid. Use the page controls below the results to move forward or return to a page you visited. Returning restores the results and your reading position. Changing the filters starts a new list on page one.
- Select the heart to save or remove a film under **Favorites → Online**. Paired devices exchange changes when they can connect. You can still edit your favorites offline. A saved item does not enable its source on another device or transfer a website sign-in.
- Open a film to see its details. Press **Play** to try native playback. If the site requires its own player, Momo MyGo expands it inside an isolated web view. The site may require another tap to start. Use **Hide related films** or **Show related films** in the top toolbar to change how much space the video uses. Fullscreen temporarily hides the list. Back retraces the player, film details and list. Playback started from **History** returns there in one step.
- **Engine requirements**: On Linux, install WebKitGTK 6.0 (`libwebkitgtk-6.0-4`) and restart Momo MyGo to enable embedded isolated views; on Android, keep Android System WebView current. Site sign-in and verification require an isolated web view. If the view is unavailable, restore the engine before retrying (see [platform-notes.md](platform-notes.md)).

### Offline Drives vs. Missing Files

Momo MyGo distinguishes an unmounted drive from a deleted file:
- **Library offline**: When an external drive or NAS mount is unplugged, its works remain browsable with a **Library offline** badge and are never deleted or synced as removals.
- **Missing**: If a library folder is mounted and healthy, but specific files were deleted outside Momo MyGo, they appear under the **Missing** filter. Use **Remove** in **Work Detail** or the two-step **Clean up missing files** action in **Settings → Libraries** to prune stale database records without deleting remaining metadata or favorites.

## 3. Automatic Metadata (Fetch), Review, and File Organization

### Configuring Metadata Sources (`Sources`)

All online metadata providers start disabled so Momo MyGo never sends unsolicited network traffic:

1. Open **Sources** in the sidebar (or via `Ctrl+K` / `⌘K`).
2. Enable only the source groups you want to use, adjust their priority order, and click **Configure** on keyed sites (such as StashDB, ThePornDB, or optional cookie-authenticated sites) to save credentials in your OS keychain. You can also add custom HTTP(S) JSON catalog endpoints.
   On an enabled website, choose **Sign in**, complete the login in the private view and select **Save cookies**. You can also do this under **Sources → Browsing**. Momo MyGo does not read your password. **Cookies saved** confirms storage. The site can still ask you to sign in again.
3. Click **Check sources** to verify connectivity and latency.
4. Under **This device**, toggle **Background auto-fetch** and choose a rate-limit profile (**Gentle**, **Balanced**, or **Fast**). Per-library source overrides can also be configured when a library needs different providers from the global default.
5. Start **Fetch info** on a work to look up its metadata. If a private window opens, check how many works are waiting. A connection check alone has no work to resume. Complete the site's verification yourself. Even if you stay on an account page, select **Return and recheck** on desktop or **Recheck** on Android. If you prefer to continue without that site, select **Skip source and continue**. Closing the window leaves the request pending. Reopen it from **Sources → Metadata**, **Tasks** or the work. Verification takes place inside Momo MyGo. See [Fetch](automation-and-fetch.md) for details.

You can update an entire library or use **Targeted fetch** in **Work Detail** to refresh selected fields. After a successful check for one work, another manual lookup on the same site can reuse the private session. It expires after 15 idle minutes. If the site asks you to verify again, the window reopens. Locking the app or closing its main window ends the live session.

Confirmed cookies can survive a restart when secure storage is available. Otherwise they last only until you quit. In **Sources**, choose **Clear sign-in** for one source or **Clear all site sign-ins** and confirm. This also removes manually entered cookies. API keys remain available.

### Resolving Conflicts and Locking Fields (`Review`)

- Whenever you manually edit a field (title, catalog code, studio, release date, performers, tags, synopsis) with field locking enabled, a lock icon protects that field from future Fetch runs, imports, and peer sync.
- Open **Review** to compare conflicting proposals or check imported playback positions. Choose individual fields, combine performers and tags, or use **Keep current** / **Accept best**. Fetch remembers the decision for the same proposals. Background Fetch skips pending and reviewed works. To fill a remaining gap, run Fetch manually. You can also revert recent Fetch batches with **Undo**.

### Organizing Files (`Organize`) and Cleaning Duplicates (`Duplicates`)

1. Open **Organize**, select a library, switch its mode to **Organize**, and choose or customize a path template (using `{Year}`, `{Studio}`, `{Series}`, `{Performer}`, `{Namespace}`, `{Code}`, `{Title}`, `{Edition}`, `{Resolution}`, `{Subtitle}`, `{Part}`, `{Ext}`).
2. Optional per-library settings let you customize the **Unknown year** folder name, **Part numbering** style (`cd1`, `1`, `01`, `part1`), an **Uncoded files folder** (keeping original filenames for items without a catalog code), and **Confirm before moving** (to preview every batch manually rather than auto-organizing new changes).
3. Review the **Dry Run** preview — companion `.nfo`, poster, and subtitle sidecars move automatically with their video, and any path collision is flagged safely without overwriting.
4. Click **Apply** to execute the journaled move, or **Undo** to restore the last batch to its original paths.

Open **Duplicates** to scan across one or all libraries for byte-identical copies, same-cut quality alternatives (with **Keep subtitle**, **Best quality**, or **Smallest size** presets), and suspected unnumbered multi-part files (**Mark as parts**). Removed duplicates move into the library's `.momo-recovery/sync/` recovery tab for easy restoration before permanent deletion.

## 4. Pairing Devices, Global Library, and Sync

### Enabling Remote Access, Unified Networking, and Pairing (`Devices`)

1. On the inviting computer, turn on **Devices → Remote access** and check **This device's addresses** for the bound TCP port (persisted automatically for reuse; verify firewall or container port mappings if it changes).
2. Click **Connect device**. The QR code and 6-digit pairing code represent the same single-use invitation, expiring after 5 minutes, one successful pairing, 5 incorrect attempts, replacement, or a listener change. Keep invitations private and generate a fresh one if expired.
3. On the other computer or Android device (`Me → Devices`), choose one pairing method:
   - **Scan or paste the full invitation**: Android submits a scanned `momo://pair` QR code after confirmation; desktop accepts pasted `momo://pair` links containing the expected certificate fingerprint and pairing code.
   - **Select a discovered device**: Choose a card discovered via `_mygo._tcp.local.` LAN mDNS, an `EasyTier MyGo` App Network Assistant shared EasyTier/Tailscale network, or built-in EasyTier. Momo MyGo previews the target over TLS without sending a code — verify the network, unified `4×4` MyGo `NodeID`, application `nodeId`, and full SHA-256 certificate fingerprint against `node` and `fp` in the inviting computer's link before entering the 6-digit code. Editing the target clears the preview and code so verification cannot be bypassed.
   - **Enter a target manually**: Connect via `4×4` MyGo `NodeID`, `host:port`, or `http(s)://` URL plus the 6-digit code (this path skips discovery-card preview; paste the full `momo://pair` invitation when you want pre-pinned certificate verification).

Use **Refresh discovery** to actively probe for nearby or overlay devices (refreshing **This device's addresses** updates only this computer's own announcement), and use a paired peer's **Addresses** editor to set local override addresses ahead of shared and auto-detected routes (see [peer-network.md](peer-network.md)). On Android, paired computers reconnect automatically on launch and foreground resume while local and cached works remain immediately browsable; pull down in **Library** to advance a pending retry.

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

Open **Downloads** from desktop navigation, `Ctrl+K` / `⌘K`, or the Android dock (download only content you own or are authorized to download):

- **Searching download resources**: Start from **Find download resources** in a film's details or expand **New download → Magnet search**. Review or edit the pre-filled catalog code/title and destination site before clicking **Search**. Select a candidate, verify the target device and library, and confirm; the results stay open so you can continue browsing or click **View queue** to jump to the queued transfer.
- **Submitting direct links or `.torrent` files**:
  1. Pick a destination: a local library on **This device**, or any regular library on a paired computer (enabled automatically once paired).
  2. Paste an HTTP(S) URL or `magnet:` link, or click **Open torrent** to select a `.torrent` file, verify the target, and submit.
  3. Direct HTTP(S) transfers run natively everywhere. For BitTorrent/magnet downloads on desktop, open **Settings → Download settings** to install the checksum-verified managed `aria2` binary (`1.37.0-motrix.30`) in one click, point to a local `aria2c` path, or connect an external `aria2` JSON-RPC server. On Android, the unified APK runs bundled `aria2` locally (defaulting to **Wi-Fi only**), and completed on-device downloads can be exported to any public folder via **Save a copy** after selecting an archive directory in **Download settings**.

### Importing from Peach and Jellyfin (`Import`)

Open **Import** to run a strictly read-only, repeatable migration into a chosen local library:
- **`Peach Data` folder**: Point to your `Peach Data` directory (or `ledger.db`). Momo MyGo snapshots the SQLite database safely in read-only mode (ignoring sensitive tunnel tokens and secret folders), matches online files in your target library, and imports titles, studios, performers (with aliases and `.img` avatars), studio logos, covers, tags, playlists, `0–100` → `1–5` star ratings, and watch progress.
- **Jellyfin server**: Sign in with your Jellyfin URL and username + password (or API key) to test the connection and import favorites, play counts, watch positions, and missing primary covers. You can combine Peach metadata with Jellyfin watch state in one previewed run; mismatched edition durations are held safely in **Review** instead of overwriting timestamps.

## 6. Video Playback and AV1 Optimization

### Multi-Source Playback and Mobile Gestures

When playback from a paired computer stops advancing, the built-in player tries the selected source again. A switch to another source keeps your position only for the same part and cut. If the stream remains unavailable, select **Retry**. The source computer needs FFmpeg for remuxing and live transcoding. Only available modes appear in the quality menu.

- **Desktop player**: Plays inside the main pane, pops out into a separate window, or expands to edge-to-edge fullscreen (`F` / double-click / `Esc`), automatically keeping the display awake while video is playing and releasing the lock on pause, end, or close. Use the unified source popover in the player HUD to switch editions, local/remote files, or **Direct Play / Direct Stream / 720p / 480p**, or click **Open externally** to hand off multi-track audio/subtitle files to MPV, VLC, or your system player.
- **Android player**: Embeds AndroidX Media3 / ExoPlayer with automatic aspect-ratio rotation, in-app audio and subtitle track selection, and automatic screen-awake management. Drag horizontally on the video to preview and seek; in **Settings → Playback gestures**, you can also enable vertical left-side window brightness and right-side player volume swipes (with optional per-device level memory) or lock controls during viewing. Works can also be cached via **Save offline** in **Work Detail** (separate from **On-device downloads**).

### Verified AV1 Optimization (`AV1 Optimize`)

Open **AV1 Optimize** to set up FFmpeg and reclaim disk space without risking originals:
1. Opening **AV1 Optimize** automatically checks FFmpeg and encoders on your machine. If FFmpeg is not yet installed, click **Install FFmpeg** for a private checksum-verified installation under Momo MyGo's data folder, click **Choose ffmpeg…** to select an existing local binary, or copy the platform install command and click **Re-check** (clicking **Probe details** reveals redacted per-encoder check results).
2. Under **Library rules**, enable optimization for a library, choose a quality preset (**Visual first**, **Balanced**, or **Archival**), a minimum space-savings threshold (default `20%`), and how to handle originals (**Replace** via recovery area, **Keep both**, or **Archive original** locally or to a paired backup computer). You can also offload jobs to any online paired computer with AV1 encoding (enabled automatically once paired).
3. Under **This device**, configure CPU thread limits, **Only on AC power**, **Only when idle**, and minimum free disk space; background encoding pauses automatically during active video playback. Originals replaced by AV1 can be restored byte-for-byte from the recovery list at any time before retention expiry.

## 7. Headless Deployment and CLI Reference (`momo`)

For website metadata and artwork, install Chromium, Chrome or Edge in the service account's executable search path. The Docker image includes Chromium and its sandbox. The host must allow the browser sandbox to start. If it cannot start, website lookups remain unavailable. Local libraries, pairing and service APIs can still run.

The `momo` executable accepts the following startup flags and environment variables:

| Flag | Environment Variable | Purpose |
|---|---|---|
| `--headless` | — | Run the full node core, local API, downloads, and peer server without opening a GUI window. |
| `--data-dir PATH` | `MOMO_DATA_DIR` | Override the node data directory (for example `/data` in Docker or `/srv/momo` on a server). |
| `--profile NAME` | `MOMO_MYGO_PROFILE` | Run an isolated profile (`Momo-MyGo-<NAME>`) with its own databases, keychain scope, and lock. |
| `--listen ADDR` | — | Override the loopback HTTP API bind address (default `127.0.0.1:0` ephemeral port; pass e.g. `127.0.0.1:18080` for local scripting). |
| `--remote-access` | — | Enable the mutual-TLS 1.3 peer listener and `_mygo._tcp.local.` LAN mDNS discovery (`5353/udp`) on startup. |
| `--peer-listen ADDR` | — | Set the preferred peer bind address. Port `0` asks the OS to allocate a port. Check `peerAddr` in startup output. |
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

## 8. Local Data, Updates, and Uninstallation

### Local Data and Managed Folders

Momo MyGo stores node configuration, certificates, SQLite databases (`db/{catalog.db,media.db,userdata.db}`), cached artwork (`assets/`), and optional desktop managed tools (`bin/`) inside `<dataDir>` (appending `-<profile>` when `--profile` or `MOMO_MYGO_PROFILE` is set):

| Platform | Default `<dataDir>` Path | Credentials & Autostart Entry |
|---|---|---|
| **Windows** | `%AppData%\Momo-MyGo` | Windows Credential Manager; `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` |
| **macOS** | `~/Library/Application Support/Momo-MyGo` | macOS Keychain and `~/Library/LaunchAgents/io.momomygo.momo.plist`. A [headless launch](platform-notes.md#macos) cannot prompt you. If a saved sign-in needs approval, unlock the Keychain and grant access from the desktop app first. |
| **Linux** | `$XDG_CONFIG_HOME/Momo-MyGo` (`~/.config/Momo-MyGo`) | Secret Service keychain (or memory only); `~/.config/autostart/momo-mygo.desktop` |
| **Android** | `<filesDir>/Momo-MyGo` (`com.yuanzhe.momomygo`) | Android Keystore (`AES/GCM/NoPadding`) |

Inside writable library roots, Momo MyGo creates hidden managed folders only when needed: `.momo-root-id` (mount identity guard), `.momo-staging/` (resumable sync/download staging), `.momo-recovery/` (sync/duplicate/AV1 original retention), `.momo-archive/` (archived originals), and `.momo-trash/` (confirmed legacy backup deletions).

### Updating Momo MyGo

- **Desktop in-app updates**: Check and install Ed25519-signed updates under **Settings → Updates**. Before applying an update, Momo MyGo writes an integrity-checked `VACUUM INTO` snapshot of all three databases (`upgrade-backup-<version>`, keeping the 7 newest snapshots automatically) and flushes active playback progress; if a new build fails to start, the updater automatically restores the matching snapshot before opening SQLite.
- **Package & mobile upgrades**: Upgrading via `.deb`, `./install.sh`, Docker image replacement, or installing a newer signed `Momo-MyGo-<version>-android-arm64.apk` upgrades the application in place while running additive, non-destructive schema migrations (with an automatic `upgrade-backup-pre-migrate/` snapshot).

### Uninstalling Cleanly

Uninstalling Momo MyGo **never** deletes your indexed media libraries on disk:
1. If **Open at login** is enabled on desktop, turn it off in **Settings** before uninstalling (or remove the user-space autostart entry shown in the table above).
2. Remove the application:
   - **Windows**: Uninstall **Momo MyGo** from **Installed apps** (or delete the extracted portable folder).
   - **macOS**: Quit Momo MyGo from the menu bar and move `/Applications/Momo MyGo.app` to Trash.
   - **Linux**: Run `sudo apt remove momo-mygo` (for `.deb`) or remove `~/.local/bin/momo`, `~/.local/share/applications/momo-mygo.desktop`, and its icon under `~/.local/share/icons/` (for `install.sh`).
   - **Docker / Android**: Stop and remove the container (`docker rm -f momo`), or uninstall **Momo MyGo** on Android (which also clears its app sandbox and Keystore entry; exported SAF **Save a copy** files in public folders remain untouched).
3. If you also want to wipe local databases, certificates, and cached covers on desktop, delete `<dataDir>` after quitting the app and remove any saved `Momo-MyGo` provider entries from your OS credential manager.

## 9. Privacy, Backups, and Troubleshooting

- **Privacy Blur & App Lock**: Press `Ctrl+Shift+B` (`⌘⇧B` on macOS) or click the eye icon in the navigation bar to blur covers and hide titles immediately. Enable **App Lock** in **Settings → Security & privacy** to protect the app with a PIN (100,000-round salted HMAC-SHA256, 30-second cooldown after 5 failed attempts), biometric unlock where supported, and automatic locking on idle timeout or screen lock. Engaging App Lock immediately clears the Command Palette query, search results, active website sessions, and unsaved download drafts.
- **Database snapshots & library archives**: In **Settings → Diagnostics**, export an integrity-checked snapshot of all three local SQLite databases or stage a snapshot to restore on next startup. In **Sync**, export a single library's portable `.tar.gz` archive of metadata, artwork, and personal data with optional passphrase encryption (`AES-256-GCM`).
- **Common troubleshooting**:
  - **Verification window missing on a remote desktop**. In Kyokai or another remote desktop app, select the display containing Momo MyGo. Sharing just the main window may omit the separate verification window. Reopen the check from **Sources** or **Tasks**. Pause sharing before entering private information if others are watching.
  - **Device not appearing in discovery or unreachable**: Confirm **Devices → Remote access** is turned on for the host computer, verify its bound TCP port under **This device's addresses** matches any firewall or Docker `-p` publish rule, confirm both devices share the same LAN or `EasyTier MyGo` / built-in EasyTier network, and click **Refresh discovery** (or add a `Tier 1` manual override under the peer's **Addresses**).
  - **Sync paused with a warning banner**: Storage guards never auto-resume after an unplugged drive, empty mount, or mass deletion so removals cannot propagate by accident. Reconnect and verify the drive on the affected computer, then click **Resume** on the warning card in **Sync** or **Devices**.
  - **Website view unavailable**. On Linux, install `libwebkitgtk-6.0-4` and restart Momo MyGo. On Android, update Android System WebView. For headless Fetch, install Chromium, Chrome or Edge and check that the service account can run the browser with its sandbox enabled.
  - **Hardware AV1 encoder unavailable**: Open **AV1 Optimize** and expand **Probe details** to inspect the redacted synthetic-encode test result (for example outdated GPU drivers or missing hardware AV1 encode blocks; software `SVT-AV1` remains available).
  - **Redacted diagnostics export**: Open **Settings → Diagnostics → Export diagnostics** (or call `GET /api/v1/diagnostics`) to save a JSON health bundle containing database sizes, FFmpeg/FFprobe detection status, AV1 encoder probe results, recent tasks, and recent optimizer jobs — with all bearer tokens, cookies, API keys, media titles, and local filesystem paths scrubbed automatically.
