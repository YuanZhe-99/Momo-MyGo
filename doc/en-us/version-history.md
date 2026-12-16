# Version history

## 0.0.1 · 2026-12-16

2026-12-16 v0.1.0 Workflow 01 (engineering and data baseline) and completed pre-work verifications.
Added `internal/identity`, `internal/storage` (`catalog.db`, `media.db`, `userdata.db` on
`modernc.org/sqlite v1.64.0`), `internal/config`, `internal/core`, `internal/server` (`/api/v1`),
four-locale ARB catalogs (`locales/`), native MyGo 1.0 desktop shell (`internal/gui`), unified
`cmd/momo` entry point (desktop + `--headless`), and mirrored concept docs. Go 1.27.5 and MyGo
v1.0.0-beta.13 checked, unchanged; `modernc.org/sqlite v1.64.0` added.

2026-12-16 upstream review. Go 1.27.5 and MyGo v1.0.0-beta.13 checked, unchanged.

2026-12-16 initialization. The repository's conventions (AGENTS.md), the plan (PLAN.md,
ROADMAP.md, from development plan Rev 4), the mirrored documentation, the Go module with the
version package and the documentation mirror check, and the interface drafts in `design/`. Go
1.27.5, MyGo v1.0.0-beta.13.
