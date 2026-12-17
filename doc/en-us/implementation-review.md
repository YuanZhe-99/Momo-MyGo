# Implementation review · 0.0.13

On 2026-12-16, the review of `aa11d45` found release blockers for the combined PC and Android
v0.1.0 release. The highest risks are losing unrelated files, sending files outside a selected
backup rule and applying operations to the wrong library. The findings below describe that commit.
The [roadmap](../../ROADMAP.md) tracks acceptance.

## File safety, permissions and privacy

| Evidence | Observed behavior and impact | Code at review |
|---|---|---|
| Windows, temporary files | In Replace mode a synthetic MP4 displaced a pre-existing sibling MKV. After both paths were filled with unrelated bytes, Restore returned success, removed the new MKV and overwrote the new MP4. The test stubbed encoding and exercised the real commit, database and restore code. Only the recovery file's hash is checked on restore. | `internal/optimizer/pipeline.go:395–499` |
| Windows → WSL2 | A rule matching neither studio nor tag still sent one file. Running it twice registered two target file IDs for the same path. Rescanning left only one of the two rows with an origin ID, making the other eligible for backup again. The runner skips `metadata_only` and `index_only` with success and ignores the stored rate limit. | `internal/backup/backup.go:204–268,365–476`, `internal/scanner/scanner.go:261–278`, `internal/storage/media.go:908–923` |
| Source review and local Fetch run | Android picks the first paired PC and supplies a work ID. Permission checks can match any library when the library ID is absent. The handler ignores the work ID, defaults to the first library or runs the first backup rule. A local Fetch requested for one library processed both libraries' works. It queries page one only, up to 100 works. | `internal/gui/mobile_shell.go:795–807`, `internal/peer/manage.go:50–82`, `internal/core/mobile_remote.go:111–158`, `internal/core/automation.go:69–94` |
| Source review | User-data pull and push check pairing only. The log includes notes, favorites, ratings and progress without a user or library grant. File hash verification also lacks a backup grant check. The backup receiver uses peer-supplied code in a destination path without verifying containment or reserving the collision fallback exclusively. | `internal/backup/backup.go:189–221,277–343`, `internal/storage/userdata.go:169–178`, `internal/core/mobile_remote.go:79–95` |
| Source review | Both lock switches install the same fixed PIN. The app starts unlocked even with the preference enabled. The idle check has no production caller. Hiding history on Home is saved but Home still renders Continue Watching. | `internal/gui/settings.go:160–202`, `internal/gui/mobile_shell.go:584–598`, `internal/gui/app.go:211–259,599–611`, `internal/gui/pages.go:71–88` |
| Source review | Organize recomputes moves at Apply time. The cross-volume helper removes the source before the database path update. Failures can leave moved files outside the set Undo processes and the batch can still say `committed`. The AV1 gate measures the first two seconds and never checks actual full-output savings before replacement. | `internal/core/automation.go:193–218`, `internal/organize/organize.go:334–402,437–483`, `internal/optimizer/pipeline.go:92–119,279–332` |

## Media databases and migration

| Evidence | Observed behavior and impact | Code at review |
|---|---|---|
| Four simultaneous `media.db` connections | Only the first connection had foreign keys enabled and a 5,000 ms busy timeout. The other three reported 0 for both. The pool runs connection-local PRAGMAs once. Independent foreign keys also accepted one work's file with another work's edition. | `internal/storage/store.go:124–146`, `internal/storage/media.go:119–152,895–929` |
| Synthetic MP4 rescan | A 600 s file replaced in place by a 120 s file changed hash but kept the same edition, 600 s edition duration and 520 s resume point. Files with unknown durations can also be grouped without evidence of timeline compatibility. | `internal/scanner/scanner.go:192–203,246–278,305–329` |
| Locked metadata followed by `SourceImport` | The title remained locked, but the imported studio and series replaced both manual values. The editor writes `studio_id` and `series_id` while storage checks `studio` and `series`. The editor also omits performer and tag locks. | `internal/core/node.go:752–801`, `internal/storage/media.go:653–684,720–756` |
| Synthetic Jellyfin HTTP response | With two local cuts and no source duration, Apply wrote 45 s onto the first cut. After a local advance to 75 s, replay restored 45 s and produced a third history event. This also emits another operation for peers. | `internal/migrate/engine.go:177–199,396–412`, `internal/storage/userdata.go:302–325` |
| Source review | Matching indexes files by basename and works by code alone. The request's root mappings are unused. Multiple items from the same provider and code replace each other before external identity resolution. A stored edition mapping is discarded. | `internal/migrate/engine.go:260–276,309–370` |

## Catalog, playback and user data across nodes

| Evidence | Observed behavior and impact | Code at review |
|---|---|---|
| Windows ← WSL2 | Place 500 hidden rows between two shared works. The later work stays missing on retry. The server limits rows before filtering, the client stops on a short filtered page, and storage advances only to the last visible row. | `internal/peer/sync.go:87–117`, `internal/core/global.go:30–51`, `internal/storage/catalog.go:246–263` |
| Two Windows nodes with only two entries | Granting access to the earlier entry yielded zero changes. Withdrawing access to the later one left its cached title and index visible. Unpairing removed the index but left a downloaded cover in `cache/covers`. Cleanup searches `assets` under a different naming scheme. | `internal/storage/peers.go:161–177`, `internal/core/peers.go:124–129,152–165`, `internal/core/mobile_remote.go:32–40` |
| Windows and WSL2, repeated on Windows | After a manual title edit, the list kept the old title while live detail had the new one. The edit updates `media.db` without publishing a catalog revision. Replaying an older code also changed FTS5 search results even though the base row kept the newer code. | `internal/core/node.go:752–801`, `internal/storage/catalog.go:221–245` |
| Windows ← WSL2 | A browse-only request for a specific edition returned both cuts as playable. The file endpoint correctly denied a Range request with 403 and returned 206 after Play was granted. The resolver marks all remote candidates authorized, assigns 10 ms and skips the remote edition filter. `ResolveFailover` has no production caller. | `internal/core/playback.go:38–44,85–113`, `internal/peer/stream.go:37–60`, `internal/resolver/resolver.go:102` |
| Windows → WSL2 | Operation 501 set a favorite. Two pushes applied 500 then 0 operations, leaving the receiver at sequence 500 with the favorite off. Push always starts at zero. Pull reads one page per call. The merge ignores `playCount` and inserts 1 on first progress. | `internal/backup/backup.go:336–343,607–632`, `internal/storage/backup.go:324–363` |
| Windows and WSL2 | Restore drills reported `passed` with 0 remote checks on an empty database and with a verified copy on an offline peer. Snapshot integrity was checked locally. The drill never reconstructed the remote media. | `internal/backup/backup.go:540–602` |
| Source review | The default peer listener uses a wildcard address and ephemeral port. Pairing stores the advertised listening address directly. No regular background sync or address refresh was found. Remote search requests page one on every client page and filters libraries after limiting results. | `internal/config/config.go:90–103`, `internal/core/peers.go:80–92`, `internal/peer/transport.go:202–209`, `internal/peer/sync.go:269–284`, `internal/core/global.go:182–239`, `cmd/momo/main.go:63–103` |

## Android and desktop screens

Of the 25 supplied PNGs, 23 came from `ui.NewTester` and two showed the Android emulator with
an empty library. `internal/gui/mobile_test.go:91–98` sets the playing flag and checks for preview
text. The desktop player screenshot shows no selection. The backup and optimizer views use seeded
counts and jobs in `internal/gui/gui_test.go:508–591`. These images establish what the views drew.

| Evidence | Observed behavior and impact | Code at review |
|---|---|---|
| Android 16 emulator and MyGo input tests | Tapping Pair changed state but the form appeared only after switching tabs. The paired PC could still appear absent after success. A catalog notification added an item while the empty view stayed on screen. The `ui.DynamicOn` key omits pairing state, catalog content, player readiness, errors and time. | `internal/gui/mobile_shell.go:116–163,519–548`, `internal/gui/app.go:334–339,435–467` |
| Android 16 emulator | Remote H.264 playback stayed on `MEDIA3 / EXOPLAYER`. Media3 logged `Cleartext HTTP traffic to 127.0.0.1 not permitted`. Resizing revealed `Source error`. The local player ticket uses HTTP, while the PC connection uses mTLS. The downloaded sample decoded after disconnection, with stale controls until another layout change. | `internal/core/playback.go:149–158`, `internal/gui/mobile_player.go:60–92,137–162`, `mygo.json` |
| Source review and Windows → WSL2 | The 480p and 720p controls request the same mode. The streaming handler needs a local FFmpeg executable and local input, and fixes height at 720. The remote test returned 503 without FFmpeg. Even with FFmpeg, the remote input branch returns 400. | `internal/gui/mobile_player.go:225–247`, `internal/streaming/streamer.go:125–154` |
| Emulator and MyGo input tests | The AV1 chip left an H.264 work visible. Filter state never reaches the query. The library fetches 24 items without mobile paging. The last action ended at 436 on a 390-wide layout. The detail pane advertises authorized actions even on a browse/play-only connection. | `internal/gui/mobile_shell.go:385–421,759–786`, `internal/gui/app.go:390–413` |
| Emulator, MyGo input tests and source review | After switching works in the tester, the old edition selection yielded zero local sources. Favorites show stars and Play without a title. Android inherits desktop navigation, separate-window and login settings. Pairing accepts pasted URIs, with no camera scan control. The mobile detail lacks the resume context and performer/tag display in `design/Mobile.html`. | `internal/gui/mobile_shell.go:434–459,518–548,633–722,842–849,893–898`, `internal/gui/mobile_player.go:285–298` |
| Windows ← WSL2 | Clearing offline files left zero files on disk but one locally available work, ranked first for playback. Download computes its own hash without comparing it with a source digest. It always names the result MP4. | `internal/core/offline.go:90–145,174–181`, `internal/core/playback.go:31–65` |
| Screens and source review | Desktop Nodes shows remote access enabled alongside hard-coded local-only labels. Sources displays ready categories although the production engine registers only local NFO and skips absent adapters. The stability watcher has no production caller. The login switch saves only a preference. | `internal/gui/shell.go:238,263`, `internal/fetch/fetch.go:54–64,123–132`, `internal/watcher/watcher.go:46–78`, `internal/gui/settings.go:205–218` |

## Verification limits

The normal and CGO-disabled suites, Go vet, MyGo vet, formatting and generated checks for 319 messages
passed on Windows 11 ARM64. Temporary Go test overlays exercised the cases above outside the committed
suite. Two separate ARM64 processes on Windows and Debian WSL2 used the application’s real SQLite and
mTLS implementations. The Android 16 ARM64 emulator ran the debug APK built from `aa11d45`, connected
to a Windows node via ADB reverse, synced two synthetic clips and sent a favorite operation. The first
cold launch timed out on input focus. A retry rendered the UI. The emulator launcher also reported a
timeout, so attribution remains open. Tests used 1080×2400 and 2208×1840 viewports. Physical phones,
hinges, hardware AV1, a physical LAN and macOS remain unverified in this review.
