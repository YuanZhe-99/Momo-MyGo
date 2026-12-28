# AGENTS.md

Operating guide for agents working on **Momo MyGo**. This file holds **only** rules about how to
work in this repository. Everything describing what the product *is* or *does* belongs in
`doc/en-us/` — see [Where to read what](#where-to-read-what).

Momo MyGo is a local-first private media manager for media the user owns or is licensed to use:
libraries on local disks and mounted NAS paths, automatic metadata (Fetch), safe file organization,
paired computers and Android devices browsing and playing one deduplicated global library,
symmetric peer sync, selective backups, local and paired-device downloads, and verified AV1
optimization. Every computer runs the same complete node — client and server in one Go + MyGo
application (`momo`), with no separate server product and no central node — alongside the Android
client (phone, foldable, tablet). Treat the user's message as the change request: plan, implement,
verify, report.

## Required workflow

1. **Treat the user's message as the modification request.**
2. **Before any edit, run both pre-flight checks — every time, not only for releases:**
   - `git fetch` every remote (`origin` and `github`) and check whether the local branch is behind
     or diverged. Resolve any divergence before starting.
   - Check upstream releases per [Upstream versions](#upstream-versions) (Go, MyGo, `MyGo-UI`, and
     `MyGo-MediaCore`). If Go or MyGo moved, migrate first before making the requested change.
   - Repeat both checks right before a release commit.
3. **Read in order** per [Reading order](#reading-order). While `PLAN.md` and `ROADMAP.md` are
   active, locate the workflow or acceptance item the change belongs to; do not start work whose
   dependencies are not done.
4. **Keep changes scoped.** Do not revert or disturb unrelated work in the tree.
5. **Update documentation in the same change set** per
   [Documentation standards and maintenance](#documentation-standards-and-maintenance).
6. **Verify** per [Verification](#verification).
7. **Report briefly, in English and Chinese:** what changed, what was verified (with concrete
   evidence), what remains unverified, any deviation from the plan, the current version, and the
   configured remotes (masked per
   [Remotes, secrets, and licensing](#remotes-secrets-and-licensing)).
8. **Ask before pushing.** The user decides when to commit, tag, and release.

## Reading order

When you need to understand code, read in this order and stop as soon as you have what you need:

1. **`doc/en-us/`** — start here, always: `architecture.md` for node layers and scopes,
   `functions/INDEX.md` to locate the right package, and the concept docs for behavior.
2. **`PLAN.md`** and **`ROADMAP.md`** — while they are active, for user architectural decisions and
   open external/hardware acceptance items.
3. **Interface references** — consult active mockups and the native desktop and mobile guides.
4. **Comments in the source** — the Function Explanation Layer on each declaration.
5. **The implementation** — only when the docs and comments are insufficient, or when you must
   confirm actual behavior before changing it.

Do not jump straight to reading function bodies. Where docs and code disagree on something you are
about to change, verify against the code, then fix the docs in the same commit.

## Where to read what

| Question | Read |
|---|---|
| Active core decisions and remaining external/hardware acceptance items (while open) | `PLAN.md`, `ROADMAP.md` |
| Native screen structure, wording and design tokens | `doc/en-us/interface.md`, `doc/en-us/mobile-client.md`, `internal/momo/gui/style.go`, `internal/momo/gui/mobile_theme.go` |
| Documentation map and current upstream versions | `doc/en-us/README.md` |
| Installation, everyday usage, headless CLI/API quick reference, troubleshooting | `doc/en-us/user-guide.md` |
| Single-node architecture, four-tier scopes, headless parity, and local API | `doc/en-us/architecture.md` |
| Package-by-package directory of roles and primary entry declarations | `doc/en-us/functions/INDEX.md` |
| Three-tier identity, catalog code & timeline matching, and three-database storage | `doc/en-us/identity-and-storage.md` |
| Local library scanning, root guards, container probing, NFO sidecars, duplicates, and playback | `doc/en-us/library-and-playback.md` |
| Peach-compatible Fetch, Review queue, Dry Run / Undo organizer, watcher, and Task Center | `doc/en-us/automation-and-fetch.md` |
| Local and paired-device downloads, grants, managed/external `aria2`, and Android archiving | `doc/en-us/downloads.md` |
| Online source opt-in, channel browsing, playback resolution and resource review | `doc/en-us/webmedia.md` |
| Read-only `Peach Data`, Jellyfin REST, and local unified migration | `doc/en-us/migration.md` |
| PC peer networking, mutual-TLS 1.3 pairing, multi-address failover, and per-library authorization | `doc/en-us/peer-network.md` |
| Distributed global catalog, incremental index sync, on-demand metadata/facets, and search | `doc/en-us/global-catalog.md` |
| Symmetric peer sync, outage guards, initial-sync strategies, local snapshots, and `userdata_oplog` | `doc/en-us/backup-and-sync.md` |
| Permanent AV1 auto-optimizer, live encoder probing, quality/savings gate, and recovery area | `doc/en-us/optimizer.md` |
| Native MyGo desktop shell, centered layouts, player HUD, tokens, and four-locale ARB catalogs | `doc/en-us/interface.md` |
| Android Material 3 Expressive client, foldable layout, Media3 bridge, gestures, and offline cache | `doc/en-us/mobile-client.md` |
| Security, App Lock, Privacy Blur, autostart, signed updates, Android channels, and CI signing | `doc/en-us/security-and-packaging.md` |
| Per-platform OS integration mechanisms, verification coverage, and known limitations | `doc/en-us/platform-notes.md` |
| Reference projects and upstream technical contracts (Peach, Jellyfin, Kyokai, MyGo, FFmpeg) | `doc/en-us/upstream.md` |
| Direct dependencies, bundled engine licenses, and distribution obligations | `doc/en-us/third-party.md` |
| Build prerequisites, verification gate, dev loop, and Android channel packaging | `doc/en-us/development.md` |
| Structural mirror rules and English→Chinese glossary | `doc/en-us/translation-guide.md` |
| Release changelog and checked upstream versions | `doc/en-us/version-history.md` |
| Shared UI and media modules (`MyGo-UI`, `MyGo-MediaCore`) | [Working with shared Go modules](#working-with-shared-go-modules), `doc/en-us/development.md`, `doc/en-us/downloads.md` |

New concept docs are added alongside the code they describe; add their rows to this table and to
`doc/*/README.md` in the same commit.

## Documentation standards and maintenance

**Docs are the primary artifact. Update them first, and never let them drift.** Put product and
architecture explanations in `doc/`, never in `AGENTS.md`.

### Audience, tone, and platform neutrality

- **Write for general users and external developers — never as progress reports to the
  maintainer.** Do not write status-report banners, debugging diaries, QA transcripts, or dated
  experiment logs in `README.md` or `doc/`.
- **All supported platforms are first-class.** Windows, macOS, Linux, headless Linux / NAS / Docker,
  and Android are supported targets. Never describe one OS as the "primary development platform" or
  call other operating systems "experimental backends". Document each platform's concrete OS
  mechanisms and real limitations objectively in `platform-notes.md`.

### Document roles and hygiene

- **Root `README.md`**: Public landing page for users and contributors — clear product summary,
  supported platforms table, grouped capabilities, installation & quick start, concise `momo` CLI /
  headless overview, source build instructions, network/privacy transparency, and links into `doc/`.
  Do not paste release-note banners, version blurbs, or long single-feature tutorials into
  `README.md`.
- **`doc/*/user-guide.md`**: Task-oriented end-user documentation (installation, library setup,
  Fetch/Review/Organize, pairing & Sync, Downloads, Peach/Jellyfin migration, playback & AV1
  optimization, headless CLI/API quick reference, privacy & troubleshooting). Update it whenever
  user-facing workflows or CLI flags change.
- **Concept, architecture, and developer docs**: Authoritative, timeless specifications of
  **current** design and behavior.
  - **Integrate edits into their proper sections.** Never prepend or append raw commit or patch
    summaries to the top or bottom of a file.
  - **No inline changelog accumulation.** Do not narrate version history or schema migration steps
    as release notes inside concept docs (avoid `"In 0.2.1..."`, `"Migration 18 appends..."`);
    historical progression belongs solely in `version-history.md`.
  - **No internal plan IDs.** Never cite `PLAN.md` item numbers, revision IDs, or workflow numbers
    (such as `#12`, `#19`–`#24`, `§5`, or `Workflow 01`) inside `README.md` or `doc/`.
  - **`platform-notes.md`** summarizes per-platform OS integration, automated/live verification
    coverage, and current known limitations — never dated lab-notebook or terminal logs.
- **`doc/*/functions/INDEX.md`**: Strictly **one row per Go package** in this repository (`cmd/*`,
  `internal/*`, `locales`, `tools/*`), naming the package's responsibility and primary entry
  declarations. Never add multi-package rows, PR/commit-scoped rows, or narrative prose sections
  below the table; merge new symbols into their owning package's row.
- **`PLAN.md` and `ROADMAP.md`**: Active planning and external acceptance tracking (written in
  Chinese with the user, from development plan Rev 4 of 2026-12-14) and never copied into `doc/`.
  Their decisions change only when the user decides; record a needed deviation as a question to the
  user, not as an edit. Verified upstream contracts go into `doc/en-us/upstream.md` and
  `third-party.md`. When a workflow is done, its long-lived contracts live in `doc/` and the plan
  shrinks to pointers; when the plan and acceptance matrix are complete, delete both files.
- Keep the native interface guides and views consistent. Compare active design drafts with the
  rendered views before retiring them.
- **`doc/*/version-history.md`**: Add an entry for each release. Documentation-only commits do not
  bump versions or create tags.

### Synchronization, anchors, and bilingual parity

- Any change to behavior, a data format, a database schema, the peer protocol, the local API, or a
  user-visible feature updates the affected docs and the `functions/INDEX.md` package row in the
  **same commit**.
- Preserve section heading anchors referenced by Go doc comments, `README.md`, `version-history.md`,
  `PLAN.md`, `ROADMAP.md`, or sibling docs (or update all incoming links in the same commit).
- Every language directory under `doc/` (currently `en-us` and `zh-cn`) mirrors the others
  file-for-file: identical file names, heading counts, table row counts, and byte-identical fenced
  code blocks. `doc/en-us/` is authoritative; translate updates into natural, idiomatic prose in
  every language directory in the same commit per `doc/en-us/translation-guide.md`, adding new
  domain terms to its glossary. `go run ./tools/checkdocs` must pass.

## Code and UI authoring rules

**Function Explanation Layer.** Every function, method, and significant type carries a Go doc
comment whose first sentence states its purpose in godoc style (`"Resolve picks …"`). Non-trivial
declarations add concise lines as needed:

- `Inputs:` important parameters only
- `Returns:` what the caller receives
- `Side effects:` state, file, network, process, or UI effects
- `Notes:` assumptions, edge cases, invariants

Keep doc comments accurate in the same change as the code: they are a core layer of the reading
order, and a stale comment leads to a wrong change.

**Code guidelines** (shared across MyApps projects):

- **Do not over-scope**: Make only the changes requested or clearly necessary; no speculative
  features, flags, or configurability, and no empty packages or directories waiting for later work.
- **Do not over-abstract**: No interface with a single implementation, no builders for simple
  objects, and no helpers for one-time operations; fewer cohesive files beat many thin wrappers;
  keep implementation details private. Provider adapters and encoders are genuine plural boundaries;
  elsewhere start concrete.
- **Do not over-defend**: Validate at true boundaries — the peer protocol, the local API, files,
  NFOs, and databases read from disk, provider responses, imported Peach and Jellyfin data, and
  `ffprobe` output — and trust internal callers.
- **Use the latest Go idiomatically**: Generics where they remove duplication, and `context` for
  every network, process, and file operation that can be cancelled.
- **Name concisely**: Reuse existing helpers and conventions; when removing code, remove it
  completely.
- **Size for read/write ratio**: List views load and hydrate only the page they display.

**Tests.** The product requires tests (overriding the MyApps default of writing tests only on
request). Write preferably table-driven tests protecting product contracts, security boundaries, and
error-prone logic: code normalization, identity matching, field merging, path templates, index
exchange and replay, source resolution, conflict handling, download grants, replacement, and
rollback. Time-dependent logic runs on a controllable clock; every fixed bug gets a regression test.
Test media must be synthetic or licensed samples — never real titles, covers, or personal data in
fixtures. Do not write tests for UI wording, private internal state, or one-off evidence collection.

**UI, localization, tokens, and naming:**

- MyGo UI code follows `.agents/skills/mygo-maintenance`: views are functions of state and reactive
  signals, `ui.Element` values are never stored, background results reach the UI through
  `Window.Update` / `c.Post`, and stateful controls receive stable keys.
- Interface copy is written in plain language for the person using the app. Never surface
  `MediaID`s, `FileID`s, `NodeID`s, hashes, revisions, cursors, provider error codes, or internal
  paths in the main interface (a collapsed details disclosure or Diagnostics may show them).
- All interface strings go through the ARB catalogs (`en`, `zh-Hans`, `zh-Hant`, `ja`);
  `go tool mygo i18n check -generated` must pass.
- Layout numbers and colors use named design tokens from the native desktop and mobile themes.
- The user-facing product name is **Momo MyGo**. Identifiers keep **Momo-MyGo** (repository, module
  path, data folders); the executable name is `momo`.

## Working with shared Go modules

For online browsing or playback changes, fix reusable behavior in MyGo-MediaCore
first (`online/web` for domain policy, sessions, page loading and relay, `mediagui`
for native browser and website player lifecycle). Add the regression test there.
Keep concrete website domains, routes, selectors, catalog identity, preferences,
navigation and localized views here. Do not duplicate shared fixes in a host adapter.
Verify integration with an external workspace, then consume the published module.

Resolve `github.com/YuanZhe-99/MyGo-UI` and `github.com/YuanZhe-99/MyGo-MediaCore` through `go.mod`.
Read each module's `doc/en-us/architecture.md` and `doc/en-us/functions/INDEX.md` in the directory
reported by `go list -m` before extending a feature. Import their public packages, preserve host
adapters, and keep reusable implementations upstream:

- **MyGo-UI**: Follow `internal/momo/gui/titlebar.go` for `chrome`, `mobile_theme.go` for `mobile`,
  and `style.go` for `theme` and `reactive`. Keep the color palette, ARB catalogs, navigation, and
  window state in this repository. Pass each window's scroll registry and task ID to
  `mediagui.TaskLog`.
- **MyGo-MediaCore**: Keep `internal/momo/avidentity/domain.go` and
  `internal/momo/providers/sites.go` responsible for `domain.Install` and
  `fetchcore.InstallCatalog` before `core.Open`. Preserve deployed IDs, names, protocol versions,
  and field locks. Register local host routes through `server.NewWithToken`. Use the node's download
  center with `mediagui.DownloadPanel` and supply host text and actions. Wire OS credentials and the
  platform runtime before `Downloads.Start`, and close the node cleanly on shutdown.
- **Android bridge & unified package build**: Keep `androidhost` and `download/transferhost` in
  `MyGo-MediaCore`. Use `packaging/android/build.sh` for the unified ARM64 build: resolve
  `build_android_aria2.sh` and `build_android_easytier.sh` via `go list`, write JNI outputs outside
  the read-only module cache (`MEDIA_JNI_LIBS`), bundle `libmygoapp.so`, `libaria2c.so`, and
  `libeasytier_ffi.so` (`EasyTier v2.7.2`) with 16 KB ELF page alignment and their corresponding
  source archive (`-sources.tar`), and verify both APK and AAB (`packaging/android/verify.py`,
  `aapt2 --check-manifest`, `zipalign`, and `apksigner`).

Run upgrades from a clean checkout at the app root: set `GOWORK=off`, clear `GOFLAGS`, run
`go get github.com/YuanZhe-99/MyGo-MediaCore@vX.Y.Z` (or `MyGo-UI@vX.Y.Z`) with the chosen published
tag, then `go mod tidy`, and verify the resulting `MyGo-UI` version selected across both modules:

```bash
export GOWORK=off GOFLAGS=
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' github.com/YuanZhe-99/MyGo-UI github.com/YuanZhe-99/MyGo-MediaCore
go test -mod=readonly -count=1 ./internal/momo ./internal/momo/gui
python3 -B -m unittest discover -s packaging/android
```

Use an external `go.work` for local multi-repo integration. Never edit the Go module cache or commit
a `replace` directive. Test shared fixes in their owning library first; with release authorization,
publish any changed `MyGo-UI` first, then `MyGo-MediaCore`, verifying both remotes and branch/tag CI
at each step. Confirm both module replacements print `<nil>` before recording `go.mod` and `go.sum`
here, run full [Verification](#verification) plus legacy three-database, download-grant, paired
transfer, and Android channel checks, and preserve MIT and AGPL-3.0-only notices.

## Behavior contract

Do not change any of these invariants without an explicit decision from the user (`PLAN.md` records
the full architectural decisions):

- **One complete node.** Every PC runs the same core as client and server; local use never depends
  on another node; there is no central node and no separate server product. A headless Linux, NAS,
  or Docker run is the exact same product.
- **Remote access is off until turned on.** Nodes trust each other only through pairing (QR code or
  single-use 6-digit code); every request is authenticated, encrypted, and authorized per node,
  library, and operation; revoking a node removes its trust record, protected caches, pending
  download offers, and catalog index.
- **The index is a catalog, not a mirror.** `catalog.db` exchanges only identity and availability
  (`MediaID`, namespace, code, node, library, sync group, availability, revision) — never titles,
  covers, synopses, download links, or paths. In `Stream` mode, full metadata is fetched on demand
  and video files stay on their host. In mutually enabled `Sync` mode (per-library × per-computer),
  files, metadata, assets, and normalized relative organize paths are exchanged directly over pinned
  mutual TLS 1.3 via `/peer/v1/sync/*` without exposing peer `root_path` or polluting `catalog.db`;
  user data syncs separately via `userdata_oplog`.
- **Work, edition, and file are separate.** The same catalog code never implies the same timeline;
  playback progress is never inherited across editions blindly.
- **Files are never lost.** No default overwrite of an existing file; cross-volume moves copy,
  verify SHA-256, commit, and only then clean up; organizing offers a Dry Run, journaled undo, and a
  recovery log; imports read their source systems strictly read-only and are idempotent.
- **What the user locked or reviewed wins** over Fetch, imports, and sync.
- **Fetch stays within its sources' terms.** Only legal, authorized metadata sources; zero bypassing
  of access controls or CAPTCHAs; zero media/resource downloads or torrent searches; credentials and
  raw responses never enter SQLite, sync, logs, or exports. An empty or untested provider never
  counts as supported.
- **Live transcoding never touches originals.** Permanent AV1 output replaces nothing until its
  perceptual quality, space savings, and full decode integrity are verified; the original moves to a
  recovery area first; an unrelated file is never overwritten.
- **Pairing grants everyday access; symmetric sync is explicit and recoverable; legacy backup is not
  mirroring.** Once two devices pair, streaming (browse and play), delegated downloads (`can_download`),
  personal-data sync (`can_sync_userdata`), and desktop AV1 worker assistance (`can_av1`) are
  automatically enabled across all regular local libraries (excluding internal `<dataDir>/cache/offline`
  caches) without per-library `Off` or opt-in switches; removing/revoking a device revokes all access
  immediately. Sharing between computers switches between `Stream | Sync` (phones automatically
  stream and reject `Sync`). In `Sync` mode, both PCs must opt in via an explicit library-link
  request; remote deletions move files into a local recovery area by default (14 days; configurable
  `Off / 7 / 14 / 30d`), organizing and pre-existing identical copies deduplicate and rename locally
  with zero re-transfer, same-cut alternate encodes and AV1 lineage unify cleanly without blind
  overwrites, and new links with files on both sides wait for an explicit previewed initial-sync
  strategy (`merge` / `baseline_local` / `baseline_remote`). Deleting a library or hitting a missing
  root, I/O or permission error, root-marker mismatch, empty mountpoint, or mass-delete threshold
  emits zero tombstones, persists `paused_warning`, and requires manual resume. Legacy selective
  backup rules (`backup_*`) retain non-mirror semantics (a source deletion never deletes a backup
  unless explicitly confirmed into `.momo-trash/`, and an unverified copy never counts as backed up).
  Delegated peer downloads never expose an `aria2` control port to peers.
- **Remote files only by FileID.** Never accept or expose a filesystem path from another node; no
  path traversal, symlink escape, or command execution through the API.
- **Privacy by default.** Zero telemetry; logs, headers, notifications, UI notices, and diagnostics
  redacted; tokens and credentials never stored in plaintext; App Lock, Privacy Blur, and hidden
  titles/history remain available.
- **Never show stale data as current, and never claim more than was verified.**

## Upstream versions

**Go and MyGo are never pinned: they follow their latest release.** Every change set checks and
moves to the latest stable Go release (the `go` line in `go.mod`; `https://go.dev/dl/?mode=json`)
and the latest MyGo tag (`go list -m -versions github.com/egoist/mygo`), migrating UI code per
`.agents/skills/mygo-maintenance`, and checks published tags of `github.com/YuanZhe-99/MyGo-UI` and
`github.com/YuanZhe-99/MyGo-MediaCore`. Players, FFmpeg, encoders, `aria2`, and SQLite drivers are
documented in `doc/en-us/upstream.md`. Peach is compared against a fixed reference commit recorded
there, which moves only by user decision. At release time, record all checked upstream versions in
`doc/en-us/version-history.md` (including `"checked, unchanged"`).

## Verification

For daily edits, reuse caches and start with the affected package, e.g.
`go test -p 1 ./internal/momo/gui`. Reserve `-count=1` for a deliberate fresh run.
Use test-owned directories and clean up failed writes. Check background work for unchanged
preference or database updates before tuning durability. Keep full CI and release gates intact.

```bash
gofmt -l cmd internal tools locales
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs
python3 -B -m unittest discover -s packaging/android
```

- `"no tests executed"` is never reported as a pass.
- Run two real nodes when a change touches the peer protocol, sync, backup, downloads, or remote
  playback. Run real FFmpeg and encoders (including `MyGo-MediaCore`'s `TestRealFFmpeg*` suites)
  when a change touches streaming or the optimizer, per architecture.
- Inspect native screenshots when a change touches layout and compare them with the interface guides
  and any active design drafts.
- **Never claim "verified" without executing the check;** state concretely what ran, on which OS and
  architecture, and update `doc/en-us/platform-notes.md` whenever platform integration or known
  limitations change.

## Release, versioning, and git policy

### Version bumps and release sequence

The single product version lives in `internal/version/version.go` (`Version`) and must match
`mygo.json` (enforced by `TestManifestMatches`):

- For each completed MyApps milestone or bug-fix release, increment the patch version by `0.0.1`
  (or propose a minor bump for major user-facing feature milestones); the user confirms the version
  and decides when to release.
- **Documentation-only changes** do not bump the version or create a tag.

Do not bump versions or create tags during ordinary work until the user explicitly confirms the
release version and pushing. Once confirmed:

1. Set the version in `internal/version/version.go` and `mygo.json`.
2. Re-check `git fetch` (`origin` and `github`), bring Go, MyGo, and shared modules current if
   needed, and re-run full [Verification](#verification).
3. Commit, including the new `doc/en-us/version-history.md` entry and its `doc/zh-cn/` mirror.
4. Create an annotated git tag `vX.Y.Z`.
5. Push **the commit first**, then the tag, to both `origin` and `github`.

GitHub Actions release builds trigger on `v*` tag pushes to `github`. Signing keys and certificates
live exclusively in GitHub Secrets and the maintainer's offline copy.

### Agent co-author attribution

An agent that made a real, material contribution to a commit may add its own accurate
`Co-authored-by:` trailer. Attribution is strictly per commit: do not add an agent merely because
it reviewed, observed, or continued another agent's work, and never copy a trailer automatically
from an earlier commit. When multiple agents materially contributed to the same commit, include one
accurate trailer for each. Use the agent's actual documented identity — never invent a provider,
model, name, or email (approved examples: `Co-authored-by: Codex <noreply@openai.com>`, or for
Claude Code `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` with the actual model name
that performed the work).

### Remotes, secrets, and licensing

- `origin` → `<local_gitea_address>` (private Gitea)
- `github` → `git@github.com:YuanZhe-99/Momo-MyGo.git` (public)

Determine the repository path dynamically from the runtime workspace; never hardcode a
machine-specific absolute path in committed files.

- **Masking rule:** Always keep the `origin` URL written literally as `<local_gitea_address>` in
  committed files and messages. Never write the underlying host or port anywhere in the repo.
  Committed files must never name private repositories, machines, libraries, media titles, or key
  storage locations.
- **Never commit:** secrets, provider credentials, signing keys or certificates, `.dev/`, `build/`,
  databases, caches, covers or media from test runs, or machine-specific state.
- **Licensing:** Momo MyGo is licensed under **AGPL-3.0-only** (`LICENSE`), matching Kyokai. Before
  reusing code or bundling binaries from any third-party project, verify license compatibility and
  record its license and distribution obligations in `doc/en-us/third-party.md` and
  `THIRD_PARTY_NOTICES.md`.
