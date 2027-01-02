# AGENTS.md

Operating guide for agents working on **Momo MyGo**. This file holds **only** rules about how to
work in this repository. Everything describing what the product *is* or *does* belongs in
`doc/en-us/` — see [Reading Order & Documentation Navigation](#3-reading-order--documentation-navigation).

---

## 1. Project Positioning & Working Scope

Momo MyGo is a local-first private media manager for media the user owns or is licensed to use:
libraries on local disks and mounted NAS paths, automatic metadata (Fetch), opt-in online source
browsing and playback, safe file organization, paired computers and Android devices browsing and
playing one deduplicated global library, symmetric peer sync, selective backups, local and
paired-device downloads, read-only Peach and Jellyfin migration, and verified AV1 optimization.
Every computer runs the same complete node — client and server in one Go + MyGo application
(`momo`), with no separate server product and no central node — alongside the Android client
(phone, foldable, tablet).

- **Naming boundaries**: The user-facing product name is **Momo MyGo**. Identifiers keep
  **Momo-MyGo** (repository, module path, data folders); the executable name is `momo`.
- **Execution mindset**: Treat the user's message as the change request: plan, implement, verify,
  report. Keep changes scoped and never revert or disturb unrelated work in the tree.

---

## 2. Required Workflow

1. **Treat the user's message as the modification request.**
2. **Before any edit, run both pre-flight checks — every time, not only for releases:**
   - `git fetch` every remote (`origin` and `github`) and check whether the local branch is behind
     or diverged. Resolve any divergence before starting.
   - Check upstream releases per [Upstream Dependencies & Version Management](#9-upstream-dependencies--version-management)
     (Go, MyGo, `MyGo-UI`, `MyGo-Network`, and `MyGo-MediaCore`). If Go or MyGo moved, migrate
     first before making the requested change.
   - Repeat both checks right before a release commit.
3. **Read in order** per [Reading order](#reading-order). While `PLAN.md` and `ROADMAP.md` are
   active, locate the workflow or acceptance item the change belongs to; do not start work whose
   dependencies are not done.
4. **Keep changes scoped.** Do not revert or disturb unrelated work in the tree.
5. **Update documentation in the same change set** per
   [Documentation Authoring Standards & Long-Term Maintenance Rules](#4-documentation-authoring-standards--long-term-maintenance-rules).
6. **Verify** per [Build, Test & Verification Gates](#11-build-test--verification-gates).
7. **Report briefly, in English and Chinese:** what changed, what was verified (with concrete
   evidence), what remains unverified, any deviation from the plan, the current version, and the
   configured remotes (masked per
   [Security, Privacy & Sensitive Information Handling](#10-security-privacy--sensitive-information-handling)).
8. **Ask before pushing.** The user decides when to commit, tag, and release.

---

## 3. Reading Order & Documentation Navigation

### Reading order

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

### Where to read what

| Question | Read |
|---|---|
| Active core decisions and remaining external/hardware acceptance items (while open) | `PLAN.md`, `ROADMAP.md` |
| Native screen structure, wording, and design tokens | [doc/en-us/interface.md](doc/en-us/interface.md), [doc/en-us/mobile-client.md](doc/en-us/mobile-client.md), `internal/momo/gui/style.go`, `internal/momo/gui/mobile_theme.go` |
| Documentation map and current upstream versions | [doc/en-us/README.md](doc/en-us/README.md) |
| Installation, everyday usage, headless CLI/API quick reference, updates, uninstallation, troubleshooting | [doc/en-us/user-guide.md](doc/en-us/user-guide.md) |
| Single-node architecture, four-tier scopes, headless parity, and local API | [doc/en-us/architecture.md](doc/en-us/architecture.md) |
| Package-by-package directory of roles and primary entry declarations | [doc/en-us/functions/INDEX.md](doc/en-us/functions/INDEX.md) |
| Three-tier identity, catalog code & timeline matching, and three-database storage | [doc/en-us/identity-and-storage.md](doc/en-us/identity-and-storage.md) |
| Local library scanning, root guards, container probing, NFO sidecars, duplicates, and playback | [doc/en-us/library-and-playback.md](doc/en-us/library-and-playback.md) |
| Metadata Fetch, comparison with Peach, Review queue, Dry Run / Undo organizer, watcher, and Task Center | [doc/en-us/automation-and-fetch.md](doc/en-us/automation-and-fetch.md) |
| Local and paired-device downloads, grants, managed/external `aria2`, and Android archiving | [doc/en-us/downloads.md](doc/en-us/downloads.md) |
| Online source opt-in, channel browsing, isolated website playback, verification, and resource review | [doc/en-us/webmedia.md](doc/en-us/webmedia.md) |
| Read-only `Peach Data`, Jellyfin REST, and local unified migration | [doc/en-us/migration.md](doc/en-us/migration.md) |
| PC peer networking, unified 3-channel discovery, mutual-TLS 1.3 pairing, multi-address failover, and per-library authorization | [doc/en-us/peer-network.md](doc/en-us/peer-network.md) |
| Distributed global catalog, incremental index sync, on-demand metadata/facets, and search | [doc/en-us/global-catalog.md](doc/en-us/global-catalog.md) |
| Symmetric peer sync, outage guards, initial-sync strategies, local snapshots, and `userdata_oplog` | [doc/en-us/backup-and-sync.md](doc/en-us/backup-and-sync.md) |
| Permanent AV1 auto-optimizer, live encoder probing, quality/savings gate, and recovery area | [doc/en-us/optimizer.md](doc/en-us/optimizer.md) |
| Native MyGo desktop shell, centered layouts, player HUD, tokens, and four-locale ARB catalogs | [doc/en-us/interface.md](doc/en-us/interface.md) |
| Android Material 3 Expressive client, foldable layout, Media3 bridge, gestures, and offline cache | [doc/en-us/mobile-client.md](doc/en-us/mobile-client.md) |
| Security, App Lock, Privacy Blur, autostart, signed updates, unified Android packaging, and CI/CD release verification | [doc/en-us/security-and-packaging.md](doc/en-us/security-and-packaging.md) |
| Per-platform OS integration mechanisms, verification coverage, auxiliary Darwin checks, and known limitations | [doc/en-us/platform-notes.md](doc/en-us/platform-notes.md) |
| Reference projects and upstream technical contracts (Peach, Jellyfin, Kyokai, MyGo, FFmpeg) | [doc/en-us/upstream.md](doc/en-us/upstream.md) |
| Direct dependencies, bundled engine licenses, and distribution obligations | [doc/en-us/third-party.md](doc/en-us/third-party.md) |
| Build prerequisites, verification gate, dev loop, shared modules, and unified Android packaging | [doc/en-us/development.md](doc/en-us/development.md) |
| Structural mirror rules and English→Chinese glossary | [doc/en-us/translation-guide.md](doc/en-us/translation-guide.md) |
| Release changelog and checked upstream versions | [doc/en-us/version-history.md](doc/en-us/version-history.md) |
| Shared Go modules (`MyGo-UI`, `MyGo-Network`, `MyGo-MediaCore`) | [Shared Modules & Cross-Repository Collaboration](#8-shared-modules--cross-repository-collaboration), [doc/en-us/development.md](doc/en-us/development.md), [doc/en-us/downloads.md](doc/en-us/downloads.md) |

---

## 4. Documentation Authoring Standards & Long-Term Maintenance Rules

**Docs are the primary artifact. Update them first, and never let them drift.** Put product and
architecture explanations in `doc/`, never in `AGENTS.md`. Follow all 12 mandatory rules below on
every change:

1. **Distinct document responsibilities**:
   - **Root `README.md`**: Public landing page for users and external contributors — concise
     product positioning and use cases, supported platforms table with OS version floors and
     `.github/distribution.json` package formats, user-grouped capabilities, installation & quick
     start, `momo` headless CLI and shortcut quick reference, source build prerequisites and
     commands, network/permission/storage/privacy transparency, bilingual `doc/` links,
     acknowledgements, and AGPL-3.0-only licensing. Never paste release-note banners, version
     blurbs, or single-feature tutorials into `README.md`.
   - **`doc/*/user-guide.md`**: Task-oriented end-user manual covering installation, library setup,
     Fetch/Review/Organize, online browsing, pairing & Sync, Downloads, Peach/Jellyfin migration,
     playback & AV1 optimization, headless CLI/API quick reference, local data paths, updates,
     uninstallation, privacy, and troubleshooting.
   - **Topic & architecture docs**: Authoritative, timeless specifications of **current** design,
     wire/storage contracts, and behavior (`architecture.md`, `identity-and-storage.md`,
     `library-and-playback.md`, `automation-and-fetch.md`, `downloads.md`, `webmedia.md`,
     `migration.md`, `peer-network.md`, `global-catalog.md`, `backup-and-sync.md`, `optimizer.md`,
     `interface.md`, `mobile-client.md`, `upstream.md`, `third-party.md`).
   - **Developer, packaging, CI & platform docs**: Build/verification gates, shared-module
     workflows, CI/CD & runner routing, release signing, per-platform OS mechanisms, and honest
     known limitations (`development.md`, `security-and-packaging.md`, `platform-notes.md`).
   - **`doc/*/version-history.md`**: Chronological SemVer release notes and checked upstream
     dependency versions.
2. **Audience and tone**: Write clear, natural, accurate technical prose for general users and
   external developers — never maintainer progress reports, status banners, work summaries, debug
   diaries, dated lab logs, or AI transcripts.
3. **Platform neutrality and source-verified accuracy**: Windows, macOS, Linux, headless Linux /
   NAS / Docker, and Android are all first-class supported targets. Never call one OS the "primary
   development platform" or dismiss others as "experimental backends". Document concrete OS
   mechanisms, automated vs. live verification scope, and real limitations objectively in
   `platform-notes.md`, and verify every documented flag, route, schema version, and symbol against
   current code.
4. **No patch accumulation, internal plan IDs, or inline changelogs**: Never prepend or append raw
   commit/patch summaries to the top or bottom of a file. Never cite `PLAN.md`, `ROADMAP.md`,
   item/revision IDs (`#12`, `#19`–`#24`, `§5`), or milestone/workflow numbers (`Workflow 01`)
   inside `README.md` or `doc/**`. Never narrate historical progression (`"In 0.2.1..."`,
   `"Migration 18 appends..."`) inside concept or user docs; keep chronological history solely in
   `version-history.md`.
5. **`doc/*/functions/INDEX.md` single-package-single-row rule**: Strictly **one table row per Go
   package** owned by this repository (`cmd/*`, `internal/*`, `locales`, `tools/*`), naming its
   responsibility and primary entry declarations verified against current source. Never add
   multi-package rows, external-module rows, PR-scoped rows, or narrative prose below the table.
6. **Complete bilingual structural mirroring & terminology**: Every language directory under `doc/`
   (`en-us` and `zh-cn`) must mirror the others file-for-file with identical relative paths,
   identical heading counts and heading level sequences (`#`, `##`, `###`, `####`), identical
   pipe-table row counts, and byte-identical fenced code blocks. `doc/en-us/` is authoritative;
   translate updates into natural, idiomatic Simplified Chinese in the same commit following
   `doc/en-us/translation-guide.md` and shared MyGo-series terminology, adding new recurring domain
   terms to its glossary.
7. **Link, anchor, and source-comment compatibility**: Preserve relative links and `#anchor`
   fragments referenced by `README.md`, `AGENTS.md`, `version-history.md`, `PLAN.md`, `ROADMAP.md`,
   sibling docs, or Go doc comments (or update all incoming references in the same commit). Internal
   links inside `doc/zh-cn/` must target `doc/zh-cn/` files and matching Chinese heading anchors.
8. **Mandatory same-commit documentation synchronization**: Any change to behavior, data formats,
   SQLite schemas, peer protocols, `/api/v1` endpoints, platform support, dependencies, or
   build/CI/release pipelines must update all affected docs and the `functions/INDEX.md` package row
   in the **same commit**.
9. **Mandatory navigation index synchronization**: Whenever adding, merging, or reorganizing topic
   docs, update both `doc/*/README.md` and the [Where to read what](#where-to-read-what) table in
   `AGENTS.md` in the same commit.
10. **Read full sections before editing**: Always read the target section completely and weave new
    facts seamlessly into existing logical subsections rather than bolting addenda onto the top or
    bottom of a document.
11. **Mandatory documentation verification gates**: `go run ./tools/checkdocs` and relative
    link/anchor validation must pass on every documentation edit. Never weaken, skip, or bypass
    `tools/checkdocs`.
12. **Documentation-only commits never bump versions or cut releases**: Commits touching only
    documentation never increment `internal/version/version.go` or `mygo.json`, never create Git
    tags, and never publish formal releases.

### Active planning and interface draft rules

- **`PLAN.md` and `ROADMAP.md`**: Active planning and external acceptance tracking (written in
  Chinese with the user, from development plan Rev 4 of 2026-12-14) and never copied into or cited
  from `README.md` or `doc/`. Their decisions change only when the user decides; record a needed
  deviation as a question to the user, not as an edit. Verified upstream contracts go into
  `doc/en-us/upstream.md` and `third-party.md`. When a workflow is done, its long-lived contracts
  live in `doc/` and the plan shrinks to pointers; when the plan and acceptance matrix are
  complete, delete both files.
- **Interface drafts**: Keep the native interface guides and views consistent. Compare active design
  drafts with the rendered views before retiring them.

---

## 5. Code & Comment Conventions

### Function Explanation Layer

Every function, method, and significant type carries a Go doc comment whose first sentence states
its purpose in godoc style (`"Resolve picks …"`). Non-trivial declarations add concise lines as
needed:

- `Inputs:` important parameters only
- `Returns:` what the caller receives
- `Side effects:` state, file, network, process, or UI effects
- `Notes:` assumptions, edge cases, invariants

Keep doc comments accurate in the same change as the code: they are a core layer of the reading
order, and a stale comment leads to a wrong change.

### Code guidelines (shared across MyApps projects)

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

### Tests

The product requires tests (overriding the MyApps default of writing tests only on request). Write
preferably table-driven tests protecting product contracts, security boundaries, and error-prone
logic: code normalization, identity matching, field merging, path templates, index exchange and
replay, source resolution, conflict handling, download grants, replacement, and rollback.
Time-dependent logic runs on a controllable clock; every fixed bug gets a regression test. Test
media must be synthetic or licensed samples — never real titles, covers, or personal data in
fixtures. Do not write tests for UI wording, private internal state, or one-off evidence collection.

---

## 6. Architecture Constraints & Critical Behavior Contract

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

---

## 7. UI, Interaction & Internationalization Rules

- **Reactive MyGo lifecycle**: MyGo UI code follows `.agents/skills/mygo-maintenance`: views are
  functions of state and reactive signals, `ui.Element` values are never stored, background results
  reach the UI through `Window.Update` / `c.Post`, and stateful controls receive stable keys.
- **Plain-language copy boundary**: Interface copy is written in plain language for the person using
  the app. Main views may show the user-facing `4×4` MyGo `NodeID` for device identification, while
  never surfacing internal 32-hex `MediaID`s, `FileID`s, internal `NodeID`s, hashes, revisions,
  cursors, provider error codes, or internal paths in the main interface (a collapsed details
  disclosure or Diagnostics may show them).
- **Four-locale ARB localization**: All interface strings go through the ARB catalogs (`en`,
  `zh-Hans`, `zh-Hant`, `ja`); `go tool mygo i18n check -generated` must pass.
- **Design tokens**: Layout numbers and colors use named design tokens from the native desktop and
  mobile themes (`internal/momo/gui/style.go`, `internal/momo/gui/mobile_theme.go`).

---

## 8. Shared Modules & Cross-Repository Collaboration

For online browsing or playback changes, fix reusable behavior in `MyGo-MediaCore` first
(`online/web` for domain policy, sessions, page loading and relay, `mediagui` for native browser
and website player lifecycle). Add the regression test there. Keep concrete website domains,
routes, selectors, catalog identity, preferences, navigation and localized views here. Do not
duplicate shared fixes in a host adapter. Verify integration with an external workspace, then
consume the published module.

Resolve `github.com/YuanZhe-99/MyGo-UI`, `github.com/YuanZhe-99/MyGo-Network`, and
`github.com/YuanZhe-99/MyGo-MediaCore` through `go.mod`. Read each module's
`doc/en-us/architecture.md` and `doc/en-us/functions/INDEX.md` in the directory reported by
`go list -m` before extending a feature. Import their public packages, preserve host adapters, and
keep reusable implementations upstream:

- **MyGo-UI**: Follow `internal/momo/gui/titlebar.go` for `chrome`, `mobile_theme.go` for `mobile`,
  and `style.go` for `theme` and `reactive`. Keep the color palette, ARB catalogs, navigation, and
  window state in this repository. Pass each window's scroll registry and task ID to
  `mediagui.TaskLog`.
- **MyGo-Network**: Supplies shared `4×4` `NodeID` consensus, lifecycle-aware `bridge.Manager`,
  three-channel `peerdisc` and `_mygo._tcp.local.` `landisc` discovery, persisted OS-assigned TCP
  ports, duplicate-mesh arbitration, `netaddr` filtering, and on-demand desktop `easytier-core`
  downloads.
- **MyGo-MediaCore**: Keep `internal/momo/avidentity/domain.go` and
  `internal/momo/providers/sites.go` responsible for `domain.Install` and
  `fetchcore.InstallCatalog` before `core.Open`. Preserve deployed IDs, names, protocol versions,
  and field locks. Register local host routes through `server.NewWithToken`. Use the node's download
  center with `mediagui.DownloadPanel` and supply host text and actions. Wire OS credentials and the
  platform runtime before `Downloads.Start`, and close the node cleanly on shutdown.
- **Android bridge & unified package build**: Keep `androidhost` and `download/transferhost` in
  `MyGo-MediaCore` and verify bridge synchronization with `./tools/check-androidbridge.ps1`. Use
  `packaging/android/build.sh` for the unified ARM64 build: resolve `build_android_aria2.sh` and
  `build_android_easytier.sh` via `go list`, write JNI outputs outside the read-only module cache
  (`MEDIA_JNI_LIBS`), bundle `libmygoapp.so`, `libaria2c.so`, and `libeasytier_ffi.so`
  (`EasyTier v2.7.2`) with 16 KB ELF page alignment and their corresponding source archive
  (`-sources.tar`), and verify both APK and AAB (`packaging/android/verify.py`,
  `aapt2 --check-manifest`, `zipalign`, and `apksigner`).

Run upgrades from a clean checkout at the app root: set `GOWORK=off`, clear `GOFLAGS`, run
`go get github.com/YuanZhe-99/MyGo-MediaCore@vX.Y.Z` (or `MyGo-Network@vX.Y.Z` /
`MyGo-UI@vX.Y.Z`) with the chosen published tag, then `go mod tidy`, and verify the resulting
shared module versions selected across the graph:

```bash
export GOWORK=off GOFLAGS=
go mod download
go mod verify
go list -m -f '{{.Path}} {{.Version}} {{.Dir}} {{.Replace}}' \
  github.com/YuanZhe-99/MyGo-UI \
  github.com/YuanZhe-99/MyGo-Network \
  github.com/YuanZhe-99/MyGo-MediaCore
go test -mod=readonly -count=1 ./internal/momo ./internal/momo/gui
python3 -B -m unittest discover -s packaging/android
```

Use an external `go.work` for local multi-repo integration. Never edit the Go module cache or commit
a `replace` directive. Test shared fixes in their owning library first; with release authorization,
publish any changed lower-level modules (`MyGo-UI`, `MyGo-Network`) first, then `MyGo-MediaCore`,
verifying both remotes and branch/tag CI at each step. Confirm all module replacements print `<nil>`
before recording `go.mod` and `go.sum` here, run full
[Build, Test & Verification Gates](#11-build-test--verification-gates) plus legacy three-database,
download-grant, paired transfer, and unified Android checks, and preserve MIT and AGPL-3.0-only
notices.

---

## 9. Upstream Dependencies & Version Management

**Go and MyGo are never pinned: they follow their latest release.** Every change set checks and
moves to the latest stable Go release (the `go` line in `go.mod`; `https://go.dev/dl/?mode=json`)
and the latest MyGo tag (`go list -m -versions github.com/egoist/mygo`), migrating UI code per
`.agents/skills/mygo-maintenance`, and checks published tags of
`github.com/YuanZhe-99/MyGo-UI`, `github.com/YuanZhe-99/MyGo-Network`, and
`github.com/YuanZhe-99/MyGo-MediaCore`. Players, FFmpeg, encoders, `aria2`, EasyTier, and SQLite
drivers are documented in `doc/en-us/upstream.md`. For each Peach comparison, resolve the newest
public [Peach release](https://github.com/peach-mitao/peach/releases) (include prereleases) and
the current default branch tip. Check the amane version used by each for Peach compatibility.
For amane references, independently resolve the newest public [amane service release](https://github.com/sqzw-x/amane/releases)
and default branch tip each time. Distinguish service releases from Android client tags. Use the
upstream service as the baseline for routing, parsing, aggregation, credentials, browser sessions,
rate limits, caching, foreground scheduling, review, artwork and NFO behavior. Compare released behavior
against the release and report any unreleased differences separately. Record the versions inspected
with the results and resolve them afresh next time. At release time, record all checked upstream
versions in `doc/en-us/version-history.md` (including `"checked, unchanged"`).

---

## 10. Security, Privacy & Sensitive Information Handling

- **Dynamic workspace resolution**: Determine the repository path dynamically from the runtime
  workspace; never hardcode a machine-specific absolute path in committed files.
- **Masking rule**: Always keep the private `origin` URL written literally as
  `<local_gitea_address>` in committed files and messages. Never write the underlying host or port
  anywhere in the repo. Committed files must never name private repositories, machines, libraries,
  media titles, or key storage locations.
- **Never commit**: secrets, provider credentials, signing keys or certificates, `.dev/`, `build/`,
  databases, caches, covers or media from test runs, or machine-specific state.
- **Licensing**: Momo MyGo is licensed under **AGPL-3.0-only** (`LICENSE`), matching Kyokai. Before
  reusing code or bundling binaries from any third-party project, verify license compatibility and
  record its license and distribution obligations in `doc/en-us/third-party.md` and
  `THIRD_PARTY_NOTICES.md`.

---

## 11. Build, Test & Verification Gates

For daily edits, reuse caches and start with the affected package, e.g.
`go test -p 1 ./internal/momo/gui`. Reserve `-count=1` for a deliberate fresh run.
Use test-owned directories and clean up failed writes. Check background work for unchanged
preference or database updates before tuning durability. Keep full CI and release gates intact.

```bash
export GOWORK=off
gofmt -l cmd internal tools locales
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check -generated
go run ./tools/checkdocs
python3 -B -m unittest discover -s packaging/android
python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'
```

On Windows PowerShell (or `pwsh` in CI), also verify Android bridge parity against the resolved
shared modules:

```powershell
$env:GOWORK = 'off'
./tools/check-androidbridge.ps1 `
  -NetworkRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-Network) `
  -MediaRoot (go list -m -f '{{.Dir}}' github.com/YuanZhe-99/MyGo-MediaCore)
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

---

## 12. CI, Release, Signing & Publishing Workflow

The single product version lives in `internal/version/version.go` (`Version`) and must match
`mygo.json` (enforced by `TestManifestMatches`):

- For each completed MyApps milestone or bug-fix release, increment the patch version by `0.0.1`
  (or propose a minor bump for major user-facing feature milestones); the user confirms the version
  and decides when to release.
- **Documentation-only changes** do not bump the version or create a tag.

Do not bump versions or create tags during ordinary work until the user explicitly confirms the
release version and pushing. Once confirmed:

1. Set the version in `internal/version/version.go` and `mygo.json` (updating `android.versionCode`
   as `major*10000 + minor*100 + patch`).
2. Re-check `git fetch` (`origin` and `github`), bring Go, MyGo, and shared modules current if
   needed, and re-run full [Build, Test & Verification Gates](#11-build-test--verification-gates).
3. Commit, including the new `doc/en-us/version-history.md` entry and its `doc/zh-cn/` mirror.
4. Push **the commit first** to both `origin` and `github`, and wait for the full `main` push CI
   workflow (`.github/workflows/ci.yml`) to complete and pass (required by `.github/scripts/release.py`
   preflight certification).
5. Create an annotated git tag `vX.Y.Z` on that certified commit and push the tag to both `origin`
   and `github`.

GitHub Actions release builds (`.github/workflows/release.yml`) trigger on `v*` tag pushes to
`github` (and support non-publishing `release-preview` runs via `workflow_dispatch`), staging manual
download filenames from `.github/distribution.json` while keeping signed `update-<os>-<arch>.json`
auto-update feeds compatible. Signing keys and certificates live exclusively in GitHub Secrets and
the maintainer's offline copy.

---

## 13. Git, Remotes & Commit Conventions

- **Remotes**:
  - `origin` → `<local_gitea_address>` (private Gitea; always keep masked literally as
    `<local_gitea_address>`)
  - `github` → `git@github.com:YuanZhe-99/Momo-MyGo.git` (public GitHub)
- **Push authorization**: Ask before pushing. Never commit a release, create a tag, or push to any
  remote without explicit user confirmation.
- **Agent co-author attribution**: An agent that made a real, material contribution to a commit may
  add its own accurate `Co-authored-by:` trailer. Attribution is strictly per commit: do not add an
  agent merely because it reviewed, observed, or continued another agent's work, and never copy a
  trailer automatically from an earlier commit. When multiple agents materially contributed to the
  same commit, include one accurate trailer for each. Use the agent's actual documented identity —
  never invent a provider, model, name, or email (approved examples:
  `Co-authored-by: Codex <noreply@openai.com>`, or for Claude Code
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` with the actual model name that
  performed the work).
