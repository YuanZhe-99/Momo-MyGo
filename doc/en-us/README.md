# Momo MyGo documentation

**These docs are the authoritative description of the code.** `doc/en-us/` is the source;
`doc/zh-cn/` mirrors it file for file. Plans and open work are not documented here; while the plan
is active it lives only in the repository's `PLAN.md` and `ROADMAP.md`.

Momo MyGo is a local-first private media manager. Every PC runs the same complete node, client and
server in one Go + MyGo application; paired nodes share a lightweight index and form one global
library. Workflows 01–06 (engineering baseline, local media library, automated management,
unified Peach/Jellyfin/local migration, PC peer networking, and distributed global catalog) are
implemented: unified node core, identity and three-database SQLite isolation, incremental scanner,
pure-Go container probing, NFO import/export, entity exploration and merging, Peach-compatible
Fetch matrix with conflict review and undoable provenance, Dry Run / Undo file organizer, stability
watcher, Task Center, read-only idempotent Peach + Jellyfin migration with timeline protection,
mutual TLS 1.3 Ed25519 peer pairing with per-library authorization and LAN discovery, incremental
lightweight catalog sync with on-demand metadata caching and distributed search, loopback local
API, four-locale ARB catalogs, native MyGo 1.0 desktop shell, and built-in `ui/video` + external
playback.

| Document | Covers |
|---|---|
| [architecture.md](architecture.md) | Single-node architecture, headless parity, and local API |
| [identity-and-storage.md](identity-and-storage.md) | Identity model, code normalization, and three-database storage |
| [library-and-playback.md](library-and-playback.md) | Local library scanning, NFO, container probing, entities, and native playback |
| [automation-and-fetch.md](automation-and-fetch.md) | Peach-compatible Fetch, Review queue, Dry Run / Undo organizer, watcher, and Task Center |
| [migration.md](migration.md) | Read-only Peach, Jellyfin, and local unified migration |
| [peer-network.md](peer-network.md) | PC peer networking, mutual TLS 1.3 pairing, and per-library authorization |
| [global-catalog.md](global-catalog.md) | Distributed global catalog, incremental sync, on-demand metadata, and search |
| [backup-and-sync.md](backup-and-sync.md) | Selective multi-node backup, restore drill, and op-log user-data sync |
| [optimizer.md](optimizer.md) | Permanent AV1 auto-optimizer, encoder probing, quality gate, and recovery area |
| [security-and-packaging.md](security-and-packaging.md) | Security, App Lock, autostart, safe updates, and packaging |
| [mobile-client.md](mobile-client.md) | Android mobile client, foldable layout, Kotlin Media3 bridge, and offline cache |
| [interface.md](interface.md) | Native MyGo 1.0 shell, tokens, privacy blur, and localization |
| [upstream.md](upstream.md) | Reference projects and what has been verified about them |
| [third-party.md](third-party.md) | Reused code and dependencies, licenses and obligations |
| [platform-notes.md](platform-notes.md) | What is implemented and verified on each platform |
| [development.md](development.md) | Environment, commands, the dev loop |
| [translation-guide.md](translation-guide.md) | Mirror rules and the glossary |
| [version-history.md](version-history.md) | Releases and the upstream versions they used |
| [functions/INDEX.md](functions/INDEX.md) | Per-package roles and key declarations |

## Upstream versions

Go and MyGo are not pinned: they follow their latest release. The table shows the latest release
at the last check (2026-12-16).

| Component | Policy | Latest at last check |
|---|---|---|
| Go | latest release | 1.27.5 |
| MyGo | latest tag | v1.0.0-beta.13 |
| Peach | fixed reference commit, moved by decision | `945ae9bbcc3f6fb3a98271d8ac22a6a347497041` (amane `0.30.0`) |
| SQLite driver | chosen in Workflow 01 | `modernc.org/sqlite v1.64.0` |
| Built-in player | chosen in Workflow 02 | MyGo `ui/video` (`Media Foundation` / `AVFoundation` / `GStreamer`) + `mygo.Shell.OpenPath` |
| FFmpeg, encoders | chosen in their workflows, recorded | pending Workflows 07, 09 |
