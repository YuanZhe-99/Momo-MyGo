# Downloads

**Downloads** is a primary destination in the desktop sidebar, compact rail, top tabs, Command Palette, and Android dock or tablet rail. Users submit direct HTTP(S) links, `magnet:` URIs, or `.torrent` files into either a local library or an authorized library on a paired computer. Use only sources you own or are licensed to download; metadata providers never search for or supply download links.

The queue filters transfers across **All**, **Active**, **Needs attention** (paused or failed jobs), and **Finished** items, keeping its controls independent from the general **Tasks** center. Opening **Download settings** from the queue navigates to the unified settings page while preserving any unfinished link and destination draft; locking the application clears unsaved drafts immediately. Open **New download** to show or hide the form. It opens automatically for an empty queue. When collapsed, the summary shows the selected device and library.

## Find download resources

Expand **New download** and open **Magnet search**, or select **Find download resources** on a local or online title. Enable `18mag.net` for the session and review the editable code or title. Only pressing **Search** sends the query. Playback addresses, source identifiers, sessions and history stay separate. Use **Latest resources** to browse without a query. For listings without an inline link, selecting a row loads its details before duplicate detection. Searching and reviewing results never launch the transfer engine or contact trackers.

Results combine compatible listings of the same resource. The default order favors exact matches, then other versions and similar titles, with higher known seeder counts first in each group. Filter by quality or size, hide queued and locally available works, or sort by size, seeders or **Resource published**. The publication date belongs to the resource. Unknown values are shown separately from zero. A matching work in the library may be a different edition.

Select a candidate, review any prompt to replace an unfinished draft, and choose a device and library. The app checks access again when you confirm. Cancelling keeps the selection. After submission the results stay open. **View queue** highlights the request and **Back** restores the results before returning to your starting point. App Lock clears searches, results and drafts. Access to the source depends on site availability and authorization. To use your own torrent file, choose **Open torrent**, check the target, then press **Download · .torrent**. Selecting the file alone keeps a draft in memory.

## Download on another device

- **Automatic paired-device download access**: Pairing two devices automatically authorizes delegated downloads (`peer_library_permissions.can_download = 1`) into all regular local libraries on the paired computer (excluding internal offline caches) without an extra per-library toggle. Removing the paired device revokes download access immediately.
- **Destination selection & offline queuing**: When exactly one eligible destination exists, it is preselected automatically; when multiple destinations exist, the user chooses one explicitly. Libraries holding an active storage/sync warning remain unavailable until the warning is resolved. Previously authorized paired destinations remain selectable while offline: unsent requests wait in the encrypted local outbox (`download_outbox`) until a peer probe or authenticated discovery succeeds.
- **Recovery actions & revocation**: While a delegated request is pending delivery, **Download here instead** reassigns it atomically to a local library on the current device. If a network drop left acceptance uncertain, **Retry** confirms the original request idempotently without creating a duplicate transfer. Revoking a peer immediately removes cached destination offers and pending requests.

## Download here

`App.StartDownloads` starts one setup job at a time off the UI thread. Android waits for the foreground and retries interrupted setup on return. Use **Retry** if startup fails. The queue belongs to the node, so leaving the panel does not cancel transfers. Inspecting the queue takes no transfer lease. Download and dispatch jobs release their lease when they finish or are cancelled. On shutdown the node waits for tracked work before closing storage.

- **Direct HTTP(S) & BitTorrent engines**: Direct HTTP(S) downloads run natively without external binaries. For BitTorrent and `magnet:` transfers on desktop, **Settings → Download settings** can install a private, checksum-verified `aria2` executable (`1.37.0-motrix.28`, removable whenever idle), use a user-supplied absolute `aria2c` path, or connect to an external `aria2` JSON-RPC server (whose secret is kept in the OS credential store). When an external RPC server is configured, submitted jobs write to that server's own storage; clear the external server address to use local managed imports.
- **Isolated staging & atomic library import**: The managed engine listens on a private loopback port with a fresh per-launch RPC secret and never exposes an `aria2` port to peers. Incoming bytes stage inside `<libraryRoot>/.momo-staging/downloads` with verified ownership records (`download_files`) and enter the target library via hard link or SHA-256-verified copy. Clicking **View in library** opens the indexed edition; stopping seeding or clearing a finished transfer record never deletes imported library files.

## Android

- **Unified Android build**: Every Android APK/AAB bundles the 16 KB page-aligned `libaria2c.so` (`aria2 1.37.0`) so HTTP(S), `.torrent`, and `magnet:` jobs can run directly on the device into its dedicated **On-device downloads** library or be delegated to any paired computer (and pending delegated jobs can be pulled back locally via **Download here instead**).
- **Mobile policies & SAF archiving**: On-device transfers default to **Wi-Fi only** and display an active foreground notification while running; if Android pauses a long background transfer, **Resume** continues from staged state. Clearing the mobile offline playback cache never removes **On-device downloads**. Choosing an archive folder in **Settings → Download settings** (persisted via Android Storage Access Framework grants across app updates) unlocks **Save a copy** on completed tasks, writing a SHA-256-verified copy to the selected public folder while retaining the private library file.

## Storage and APIs

Concurrent `DownloadService.Start` callers share one setup attempt. The first caller controls setup cancellation. The worker closes any platform binding acquired before a failed or cancelled start. After success it runs the scheduler under the node context and closes the binding when the scheduler exits.

- **Database & key isolation**: `media.db` stores `peer_library_permissions.can_download` along with device-local `download_tasks`, `download_outbox`, `download_targets`, and `download_files`. Sensitive source URLs and magnet links are encrypted at rest with the profile's local device key, never enter `catalog.db`, and are excluded from scoped library metadata exports. Device-level preferences live in `<dataDir>/downloads.json`.
- **Authenticated endpoints**: Local clients manage transfers and preferences through `/api/v1/downloads/*`, and paired devices exchange delegated requests over pinned mutual TLS 1.3 under `/peer/v1/downloads/*`. `PUT /api/v1/peers/{nodeID}/downloads/{libraryID}` remains supported for backward compatibility and keeps paired grants active until the device is revoked.
