# Downloads

Open **Tasks → Downloads** on a desktop or **Settings → Downloads** on Android. Select a destination library and paste a direct HTTP(S) or magnet link, or choose a torrent file. Use only sources you have permission to download. Metadata providers never search for or supply these links.

## Download on another device

On the receiving desktop, pair the devices and turn on **Devices → Allow downloads** for the desired device and library. This is independent of playback and two-way sync. A single eligible Mac destination is selected automatically. Check the destination before submitting. If there are several equivalent destinations, select one. A library with a storage warning stays unavailable until the warning is resolved.

Previously authorized destinations remain visible when offline. An unsent request waits locally for a successful probe or trusted discovery. **Download here instead** moves it to a local library in one transaction. If the receiver may already have accepted it, use **Retry** to confirm the original request without creating another download. Revocation removes cached offers and pending requests. To stream the result, allow playback on the receiving device as well.

## Download here

Direct links work without aria2. For torrents, open **Options** and install the private, checksum-verified desktop program or supply an absolute path. The private installation is removable when idle. A configured external RPC server saves locally submitted jobs to its own storage. The OS credential store holds the secret. Clear the server address for local library imports. External servers must enforce their own network and storage policies.

The managed engine uses a private loopback port and a temporary credential. Files are staged in `.momo-staging/downloads` on the destination volume. A completed file enters the library through a hard link or a verified copy. **View in library** opens the indexed edition. If indexing fails, retry adding the existing files. Stopping seeding or clearing a finished record preserves the imported files. The original Task Center bulk buttons still apply to ordinary jobs only.

## Android

A store build can move a pending direct link to the device. A pending torrent or magnet remains queued for the paired destination when a local transfer is unavailable. A stored folder grant survives an app update unless revoked in system settings.

The full build includes `libaria2c.so`. The store build can download direct links locally and send torrent and magnet jobs to an authorized device. Wi-Fi only is initially on. A foreground notification appears during local transfer. Android may pause a long transfer. Use **Resume** to continue. Clearing offline playback cache preserves **On-device downloads**. Choose an archive folder under **Options** and then **Save a copy** on a completed task. The app verifies the copy and keeps the private original.

## Storage and APIs

Migration 18 of `media.db` sets `can_download` to zero for existing grants. The local queue and encrypted `download_outbox` stay outside the shared catalog. `downloads.json` stores device preferences. Keep the private device key with the profile. The authenticated loopback API under `/api/v1/downloads/` and paired mTLS routes under `/peer/v1/downloads/` are documented in [MediaCore](https://github.com/YuanZhe-99/MyGo-MediaCore/blob/main/doc/en-us/downloads.md). On a headless receiver, use `PUT /api/v1/peers/{nodeID}/downloads/{libraryID}` with `{"allowed":true}` to allow downloads, or set the value to `false` to revoke.
