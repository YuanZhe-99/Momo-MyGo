# Momo MyGo documentation

**These docs are the authoritative description of the code.** `doc/en-us/` is the source;
`doc/zh-cn/` mirrors it file for file. Plans and open work are not documented here; while the plan
is active it lives only in the repository's `PLAN.md` and `ROADMAP.md`.

Momo MyGo is a local-first private media manager. Every PC runs the same complete node, client and
server in one Go + MyGo application; paired nodes share a lightweight index and form one global
library. The v0.1.0 release includes Windows, macOS, Linux and Android. Current platform test
evidence lives in [platform-notes.md](platform-notes.md) and remaining hardware/external acceptance
items in `ROADMAP.md`; [implementation-review.md](implementation-review.md) preserves the 0.0.13 /
0.0.14 review findings and their permanent regression coverage.

| Document | Covers |
|---|---|
| [architecture.md](architecture.md) | Single-node architecture, headless parity, and local API |
| [identity-and-storage.md](identity-and-storage.md) | Identity model, code normalization, and three-database storage |
| [library-and-playback.md](library-and-playback.md) | Local library scanning, NFO, container probing, entities, and native playback |
| [automation-and-fetch.md](automation-and-fetch.md) | Peach-compatible Fetch, Review queue, Dry Run / Undo organizer, watcher, and Task Center |
| [downloads.md](downloads.md) | Local and paired downloads, grants, recovery and Android archiving |
| [migration.md](migration.md) | Read-only Peach, Jellyfin, and local unified migration |
| [peer-network.md](peer-network.md) | PC peer networking, mutual TLS 1.3 pairing, and per-library authorization |
| [global-catalog.md](global-catalog.md) | Distributed global catalog, incremental sync, on-demand metadata, and search |
| [backup-and-sync.md](backup-and-sync.md) | Symmetric peer sync, legacy selective backup, local snapshots, restore drill, and op-log user-data sync |
| [optimizer.md](optimizer.md) | Permanent AV1 auto-optimizer, encoder probing, quality gate, and recovery area |
| [security-and-packaging.md](security-and-packaging.md) | Security, App Lock, autostart, safe updates, and packaging |
| [mobile-client.md](mobile-client.md) | Android mobile client, foldable layout, Kotlin Media3 bridge, and offline cache |
| [interface.md](interface.md) | Native MyGo 1.0 shell, tokens, privacy blur, and localization |
| [upstream.md](upstream.md) | Reference projects and what has been verified about them |
| [third-party.md](third-party.md) | Reused code and dependencies, licenses and obligations |
| [platform-notes.md](platform-notes.md) | What is implemented and verified on each platform |
| [implementation-review.md](implementation-review.md) | 0.0.13 / 0.0.14 review findings and remediation coverage |
| [development.md](development.md) | Environment, commands, the dev loop |
| [translation-guide.md](translation-guide.md) | Mirror rules and the glossary |
| [version-history.md](version-history.md) | Releases and the upstream versions they used |
| [functions/INDEX.md](functions/INDEX.md) | Per-package roles and key declarations |

## Upstream versions

Go and MyGo are not pinned: they follow their latest release. The table shows the latest release
at the last check (2026-12-18).

| Component | Policy | Latest at last check |
|---|---|---|
| Go | latest release | 1.27.5 |
| MyGo | latest tag | v1.0.0-beta.14 |
| Peach | fixed reference commit, moved by decision | `945ae9bbcc3f6fb3a98271d8ac22a6a347497041` (amane `0.30.0`) |
| SQLite driver | chosen in Workflow 01 | `modernc.org/sqlite v1.64.0` |
| Built-in player | chosen in Workflow 02 | MyGo `ui/video` (`Media Foundation` / `AVFoundation` / `GStreamer`) + `mygo.Shell.OpenPath` |
| FFmpeg, encoders | runtime detection | Local executable and encoder probes documented in [upstream.md](upstream.md) |
