# Momo MyGo documentation

**These docs are the authoritative description of the code.** `doc/en-us/` is the source;
`doc/zh-cn/` mirrors it file for file. Plans and open work are not documented here; while the plan
is active it lives only in the repository's `PLAN.md` and `ROADMAP.md`.

Momo MyGo is a local-first private media manager. Every PC runs the same complete node, client and
server in one Go + MyGo application; paired nodes share a lightweight index and form one global
library. Nothing is implemented yet: the repository holds the plan, the conventions and the
interface drafts in `design/`.

| Document | Covers |
|---|---|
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
| Peach | fixed reference commit, moved by decision | not chosen yet |
| SQLite driver, players, FFmpeg, encoders | chosen in their workflow, recorded | not chosen yet |
