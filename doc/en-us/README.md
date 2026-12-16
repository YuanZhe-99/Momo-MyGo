# Momo MyGo documentation

**These docs are the authoritative description of the code.** `doc/en-us/` is the source;
`doc/zh-cn/` mirrors it file for file. Plans and open work are not documented here; while the plan
is active it lives only in the repository's `PLAN.md` and `ROADMAP.md`.

Momo MyGo is a local-first private media manager. Every PC runs the same complete node, client and
server in one Go + MyGo application; paired nodes share a lightweight index and form one global
library. Workflow 01 (engineering and data baseline) is implemented: unified node core, identity
and three-database SQLite isolation, loopback local API, four-locale ARB catalogs, and the native
MyGo 1.0 desktop shell.

| Document | Covers |
|---|---|
| [architecture.md](architecture.md) | Single-node architecture, headless parity, and local API |
| [identity-and-storage.md](identity-and-storage.md) | Identity model, code normalization, and three-database storage |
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
| Players, FFmpeg, encoders | chosen in their workflows, recorded | pending Workflows 02, 07, 09 |
