# AGENTS.md

Operating guide for agents working on **Momo MyGo**. This file holds **only** rules about how to
work here. Everything describing what the code *is* or *does* lives in `doc/en-us/` — see
[Where to read what](#where-to-read-what).

Momo MyGo is a local-first private media manager for media the user owns or is licensed to use:
libraries on local disks and mounted NAS paths, automatic metadata (Fetch), file organization,
several PCs that browse and play each other's libraries as one deduplicated global library,
selective backup between them, and optional AV1 optimization. Every PC runs the same complete node — client and server in one Go + MyGo application, with no
separate server product and no central node. Per the user's 2026-12-16 decision, `v0.1.0` delivers
both the complete PC product (Windows, macOS, Linux) and the Android client (phone, foldable,
tablet), cancelling a separate `v0.2.0` release. Treat the user's message as the change request:
plan, implement, verify, report.

## Reading order

When you need to understand code, read in this order and stop as soon as you have what you need:

1. **`doc/en-us/`** — start here, always. `functions/INDEX.md` to find the right package; the
   concept docs for behavior.
2. **`PLAN.md`** and **`ROADMAP.md`** — while they are active, for anything not yet implemented:
   architecture, identity model, protocols, workflows and acceptance.
3. **`design/`** — the interface screens, wording and tokens the MyGo views follow.
4. **Comments in the source** — the Function Explanation Layer on each declaration.
5. **The implementation** — only when the docs and comments are insufficient, or when you must
   confirm actual behavior before changing it.

Do not jump straight to reading source bodies. Where docs and code disagree on something you are
about to change, verify against the code, then fix the docs in the same commit.

## Where to read what

| Question | Read |
|---|---|
| Requirements, architecture, identity and data model, protocols, Fetch, migration, playback, backup, AV1 (while the plan is active) | `PLAN.md` |
| PC and Android workflows for v0.1.0, exit criteria, the acceptance matrix, what must be verified before work starts | `ROADMAP.md` |
| Interface screens, wording and design tokens (reference for the MyGo UI) | `design/` |
| Reference projects and their verified contracts (Peach, Jellyfin, Kyokai, MyAnime, MyVideoComp, MyGo, FFmpeg) | `doc/en-us/upstream.md` |
| Reused third-party code, licenses and obligations | `doc/en-us/third-party.md` |
| What is implemented and verified per platform | `doc/en-us/platform-notes.md` |
| Reproduced failures and source findings for 0.0.13 | `doc/en-us/implementation-review.md` |
| Environment, commands, dev loop | `doc/en-us/development.md` |
| English→Chinese terminology | `doc/en-us/translation-guide.md` |
| Past releases and upstream versions | `doc/en-us/version-history.md` |
| Per-package roles | `doc/en-us/functions/INDEX.md` |
| Single-node architecture and local API | `doc/en-us/architecture.md` |
| Identity model, code normalization, and three-database storage | `doc/en-us/identity-and-storage.md` |
| Local library scanning, NFO, container probing, entities, and native playback | `doc/en-us/library-and-playback.md` |
| Peach-compatible Fetch, Review queue, Dry Run / Undo organizer, stability watcher, and Task Center | `doc/en-us/automation-and-fetch.md` |
| Download destinations, device grants, mobile archiving and aria2 channels | `doc/en-us/downloads.md` |
| Read-only Peach, Jellyfin, and local unified migration | `doc/en-us/migration.md` |
| PC peer networking, mutual TLS 1.3 pairing, LAN discovery, and per-library authorization | `doc/en-us/peer-network.md` |
| Distributed global catalog, incremental index sync, on-demand metadata cache, and search | `doc/en-us/global-catalog.md` |
| Symmetric peer sync, legacy selective backup, local snapshots, restore drill, and op-log user-data sync | `doc/en-us/backup-and-sync.md` |
| Permanent AV1 auto-optimizer, encoder probing, quality gate, and recovery area | `doc/en-us/optimizer.md` |
| Security, App Lock, autostart, safe updates, and packaging | `doc/en-us/security-and-packaging.md` |
| Android mobile client, foldable layout, Kotlin Media3 bridge, and offline cache | `doc/en-us/mobile-client.md` |
| Native MyGo interface, tokens, and localization | `doc/en-us/interface.md` |
| Shared UI and media packages | [Working with shared Go modules](#working-with-shared-go-modules), `doc/en-us/development.md`, `doc/en-us/downloads.md` |

New concept docs (architecture, identity and databases, the peer protocol, Fetch and its source
matrix, organizing, migration, playback and the source resolver, backup and sync, the optimizer,
security, the interface, packaging, CI) are added with the code they describe; add their rows here
in the same commit.

## Working with shared Go modules

Read the resolved `github.com/YuanZhe-99/MyGo-UI` and `github.com/YuanZhe-99/MyGo-MediaCore`
modules' `doc/en-us/architecture.md` and `doc/en-us/functions/INDEX.md` before extending a feature.
Import their public packages. Preserve the host adapters and keep reusable implementations upstream.

- **MyGo-UI**. Follow `internal/momo/gui/titlebar.go` for `chrome`, `mobile_theme.go` for `mobile`,
  and `style.go` for `theme` and `reactive`. Keep the palette, catalogs, navigation and window state
  here. Pass each window's scroll registry and task ID to `mediagui.TaskLog`.
- **MyGo-MediaCore**. Keep `internal/momo/avidentity/domain.go` and `internal/momo/providers/sites.go`
  responsible for `domain.Install` and `InstallCatalog` before `core.Open`. Preserve deployed IDs,
  names, protocol and field locks. Register local routes through `server.NewWithToken`. Use the
  node's download center with `mediagui.DownloadPanel` and supply host text and actions. Wire
  credentials and the platform runtime before `Downloads.Start`. Close the node on shutdown.
- Keep `androidhost` and `download/transferhost` in MediaCore. Use `packaging/android/build.sh`
  for both `full` and `store`. Resolve the builder with `go list`, write outputs outside the module
  cache, and check both APK and AAB. Only full includes the verified engine and its source bundle.

Run from the app root. To upgrade, set `GOWORK=off`, clear `GOFLAGS`, run
`go get github.com/YuanZhe-99/MyGo-MediaCore@vX.Y.Z` or the equivalent for `MyGo-UI` using the
chosen published tag, then `go mod tidy`. Check the resulting UI version selected by both modules.

```bash
export GOWORK=off GOFLAGS=
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' github.com/YuanZhe-99/MyGo-UI github.com/YuanZhe-99/MyGo-MediaCore
go test -mod=readonly -count=1 ./internal/momo ./internal/momo/gui
python3 -B -m unittest discover -s packaging/android
```

Use an external `go.work` for local integration. Never edit the module cache or commit a replacement.
Test shared fixes in their library. With release authorization, publish any changed UI first, then
MediaCore, verifying both remotes and branch and tag CI at each step. Require `<nil>` replacements
before recording `go.mod` and `go.sum` here. Run [Verification](#verification), legacy three-database
and grant checks, and the relevant paired transfer or native channel tests. Preserve MIT and AGPL notices.

## Required workflow

1. Treat the user's message as the modification request.
2. Before editing, fetch the remote(s) and check whether the local branch is behind. Resolve any
   divergence before starting.
3. Check the upstreams per [Upstream versions](#upstream-versions).
4. Read per [Reading order](#reading-order). Find the workflow (`ROADMAP.md`) the change belongs
   to; do not start work whose dependencies are not done.
5. Keep changes scoped. Do not revert unrelated work in the tree.
6. Update documentation in the same change set — see
   [Documentation maintenance](#documentation-maintenance).
7. Verify — see [Verification](#verification).
8. Report briefly, in English and Chinese: what changed, what was verified (with evidence), what
   is still unverified, any deviation from the plan, the current version and the configured
   remotes.
9. Ask before pushing. The user decides when to release.

## Documentation maintenance

**Docs are the primary artifact. Update them first, and never let them drift.**

Any change to a behavior, a data format, a database schema, the peer protocol, the local API or a
user-visible feature updates, in the same commit, the affected concept docs and the
`functions/INDEX.md` row.

Every language directory under `doc/` (currently `en-us` and `zh-cn`) mirrors the others exactly —
same files, headings, tables, and code blocks. `doc/en-us/` is authoritative: any documentation
change updates **all** language directories in the same commit, translated per
`translation-guide.md`; new terms go into its glossary. `go run ./tools/checkdocs` must pass.

**Put explanation in the docs, not here.** This file is for agent instructions only.

**`PLAN.md` and `ROADMAP.md` are the active plan** (written in Chinese with the user, from the
development plan Rev 4 of 2026-12-14) and are never copied into `doc/`. Their decisions change
only when the user decides; record a deviation you need as a question to the user, not as an
edit. Results of the verifications the plan asks for (reference repositories, licenses, Peach
sources and data formats, Jellyfin API, MyGo video rendering, MyVideoComp and FFmpeg per
architecture) go into `doc/en-us/upstream.md` and `third-party.md`, and the plan points to them.
When a workflow is done, its long-lived contracts move into the concept docs and the plan's
sections for it shrink to a pointer. When the plan is complete, delete both files.

**`design/` is the interface reference.** A change to a screen's structure or wording changes the
design file and the view together, or records why the view differs.

Add a `doc/en-us/version-history.md` entry for each release. Documentation-only commits do not
bump versions or create tags.

## Authoring rules

**Function Explanation Layer.** Every function, method and significant type carries a Go doc
comment whose first sentence states its purpose ("Resolve picks …"). Non-trivial declarations add
short lines as needed:

- `Inputs:` important parameters only
- `Returns:` what the caller receives
- `Side effects:` state, file, network, process or UI effects
- `Notes:` assumptions, edge cases, invariants

Keep comments accurate in the same change as the code: they are a layer of the reading order, and
a stale comment leads to a wrong change.

**Code guidelines** (shared by the MyApps projects):

- Do not over-scope: make only the changes that are requested or clearly necessary; no speculative
  features, flags or configurability, and no empty packages or directories waiting for later work
  (the plan's suggested layout is created package by package, with the code that fills it).
- Do not over-abstract: no interface with a single implementation, no builders for simple objects,
  no helpers for one-time operations; fewer cohesive files beat many thin wrappers; keep
  implementation details private. Provider adapters and encoders are the plan's real plural
  boundaries; elsewhere start concrete.
- Do not over-defend: validate at true boundaries — the peer protocol, the local API, files,
  NFOs and databases read from disk, provider responses, imported Peach and Jellyfin data, FFprobe
  output — and trust internal callers.
- Use the latest Go idiomatically: generics where they remove duplication, `context` for every
  network, process and file operation that can be cancelled.
- Name concisely; reuse existing helpers and conventions; when removing code, remove it completely.
- Choose data structures for their read/write ratio; list views load only the page they show.

**Tests.** The product requires tests (the acceptance matrix in `ROADMAP.md`), which overrides the
MyApps default of writing tests only on request. Tests protect product contracts and error-prone
logic, preferably table-driven: code normalization, identity matching, field merging, path
templates, index exchange and replay, source resolution, conflict handling, replacement and
rollback. Time-dependent logic runs on a controllable clock; every fixed bug gets a regression
test. Test media are synthetic or licensed samples; no real titles, covers or personal data in
fixtures. No tests for wording, internal state details or evidence collection.

Other conventions:

- MyGo UI code follows `.agents/skills/mygo-maintenance`: views are functions of state, elements
  are never stored, background results reach the view through `Window.Update`, controls get stable
  keys where state applies.
- Interface copy is written for the person using the app. Never surface MediaIDs, FileIDs, node
  IDs, hashes, revisions, cursors, provider error codes or internal paths in the main interface;
  a details disclosure or Diagnostics may show them.
- Interface strings go through the ARB catalogs (en, zh-Hans, zh-Hant, ja);
  `go tool mygo i18n check` must pass.
- Layout numbers and colors are named tokens (from `design/`), not literals scattered through
  views.
- The name people see is **Momo MyGo**. Identifiers keep **Momo-MyGo** (repository, module path,
  data folders); the executable is `momo`.

## Behavior contract

Do not change these without the user explicitly deciding to. `PLAN.md` holds the full
requirements; these bind every change.

- **One complete node.** Every PC runs the same core as client and server; local use never depends
  on another node; there is no central node and no separate server product. A headless Linux or
  Docker run is the same product.
- **Remote access is off until turned on.** Nodes trust each other only through pairing (QR code
  or one-time code); every request is authenticated, encrypted and authorized per node, library
  and operation; revoking a node removes its protected caches and index.
- **The index is a catalog, not a mirror.** `catalog.db` exchanges only identity and availability
  (MediaID, namespace, code, node, library, sync group, availability, revision); never titles,
  covers, synopses or paths. In `Stream` mode, full metadata is fetched on demand and video files
  stay where they are. In mutually enabled `Sync` mode (per-library × per-computer, decided
  2026-12-17), files, metadata, assets and normalized organize paths are exchanged directly over
  pinned mTLS 1.3 via `/peer/v1/sync/*` without exposing peer `root_path` or polluting `catalog.db`;
  user data syncs separately via `userdata_oplog`.
- **Work, edition and file are separate.** The same code never implies the same timeline;
  progress is never inherited across editions blindly.
- **Files are never lost.** No default overwrite of a same-named file; cross-volume moves copy,
  verify, commit, then clean up; organizing offers a Dry Run, undo and a recovery log; imports
  read their source systems only and are idempotent.
- **What the user locked or reviewed wins** over Fetch, imports and sync.
- **Fetch stays within its sources' terms.** Only legal, authorized metadata sources; no bypassing
  access controls; no resource downloads or searches; credentials and raw responses never enter
  sync, logs or exports. An empty or untested provider never counts as supported.
- **Live transcoding never touches originals.** Permanent AV1 output replaces nothing until its
  quality and integrity are verified; the original goes to a recovery area first; an unknown file
  is never overwritten.
- **Symmetric sync is explicit and recoverable; legacy backup is not mirroring.** Per the user's
  confirmed 2026-12-17 decision (`#12`, `#19`–`#24`), sharing is configured per-library ×
  per-computer as `Off | Stream | Sync` (and `Off | On` for thin phones, where `On` maps to
  `Stream` and `Sync` is rejected). In `Sync` mode, both PCs must opt in; remote deletions move
  files into a local recovery area by default (14 days; configurable `Off / 7 / 14 / 30d`),
  organizing and pre-existing identical copies deduplicate and rename with zero re-transfer (`#19`,
  `#20`), same-cut alternate encodes and AV1 lineage unify cleanly without blind overwrites
  (`#23`), and new links with files on both sides wait for an explicit previewed initial-sync
  strategy (`merge` / `baseline_local` / `baseline_remote`, `#22`). Deleting a library or hitting
  a missing root, I/O/permission error, empty mountpoint, or mass-delete threshold emits zero
  tombstones, persists `paused_warning`, and requires manual resume (`#21`). Legacy selective
  backup rules (`backup_*`) retain non-mirror semantics: a source deletion never deletes a backup
  unless explicitly confirmed, and an unverified copy never counts as backed up.
- **Remote files only by FileID.** Never a path from another node; no path traversal, symlink
  escape or command execution through the API.
- **Privacy by default.** No telemetry; logs and notifications redacted; tokens never stored in
  plaintext; app lock, blurred covers and hidden titles and history are available.
- **Never show stale data as current, and never claim more than was verified.**

## Upstream versions

**Go and MyGo are never pinned: they follow their latest release.** Every change set checks and
moves to the latest Go release (the `go` line in `go.mod`; `https://go.dev/dl/?mode=json`) and
the latest MyGo tag (`go list -m -versions github.com/egoist/mygo`), migrating the UI code per
`.agents/skills/mygo-maintenance`. Players, FFmpeg, encoders and SQLite drivers are chosen and
recorded when their workflow starts (`doc/en-us/upstream.md`). Peach is compared against a fixed
reference commit, recorded there, which moves only by decision. Add a `version-history.md` line
naming the versions; record "checked, unchanged" too.

## Verification

```bash
gofmt -l cmd internal tools
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs
```

- Commands that do not apply yet (no `cmd/`, no locales) join as their code lands; "no tests
  executed" is never reported as a pass.
- Run two real nodes when a change touches the peer protocol, sync, backup or remote playback.
  Run real FFmpeg and encoders when a change touches the optimizer, per architecture.
- Inspect the native app (screenshots) when a change touches layout, and compare with `design/`.
- **Never claim "verified" without an actual run;** record what was verified where, on which
  machine and architecture (`doc/en-us/platform-notes.md`).

## Release, version, commit, tag, push

The version lives in `internal/version` (`Version`); `mygo.json` must match (a test enforces it).

For ordinary work, do not bump versions or tag until the user confirms the release version and
confirms pushing. When the user confirms:

1. Set the version in `internal/version/version.go` and `mygo.json`.
2. Bring Go and MyGo to their latest releases and re-run verification.
3. Commit, including the `doc/en-us/version-history.md` entry (and its mirror).
4. Create an annotated tag `vX.Y.Z`.
5. Push **the commit first**, then the tag, to `origin` (and `github` once it exists).

Signing keys and certificates live only in GitHub secrets and the maintainer's offline copy.

## Agent co-author attribution

An agent that made a real, material contribution to a commit may add its own accurate
`Co-authored-by:` trailer. Attribution is per commit: do not add an agent merely because it
reviewed, observed, or continued another agent's work, and never copy a trailer automatically from
an earlier commit. When multiple agents materially contributed, include one accurate trailer each.
Use the agent's actual documented identity; never invent a provider, model, name, or email.
Approved examples are `Co-authored-by: Codex <noreply@openai.com>` and, for Claude Code,
`Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` with the model name replaced by the actual
model that did the work.

## Remotes and secrets

- `origin` → `<local_gitea_address>` (private Gitea)
- `github` → `git@github.com:YuanZhe-99/Momo-MyGo.git` (public)

Determine the repository path from the runtime workspace; do not hardcode a machine-specific
absolute path here.

**Masking rule:** keep the `origin` URL written as `<local_gitea_address>` in every committed file.
Never write the underlying host or port anywhere in the repo. Committed files never name private
repositories, machines, libraries, media titles or where keys are kept.

**Never commit:** secrets, provider credentials, signing keys or certificates, `.dev/`, `build/`,
databases, caches, covers or media from test runs, or machine-specific state.

## MyApps milestone releases

For each completed milestone, increment the patch version by 0.0.1; the user decides when to
release. Documentation-only changes do not bump the version. v0.1.0 includes the complete PC product
and Android client (`ROADMAP.md`).

License: AGPL-3.0-only (`LICENSE`), matching Kyokai, whose platform and UI code this project
reuses. Before reusing code from any other reference project, record its license and obligations
in `doc/en-us/third-party.md`.
