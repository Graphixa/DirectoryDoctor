# Implementation plan

Status: **brief coverage complete except the intentional live-execute lock** · 23 December 2026  
Branch: `feat/desktop-scan`  
Approved UI: merged to `main` via [PR #2](https://github.com/Graphixa/DirectoryDoctor/pull/2) (`feat/approved-review-ui`).

Phases 1–10 of [plans/DEVELOPMENT_BRIEF.md](../plans/DEVELOPMENT_BRIEF.md) are implemented for planning, review, JSON exchange, dry-run and Activity. Live filesystem writes stay locked (`executor.Enabled = false`, AGENTS.md). Do not treat that lock as unfinished feature work.

## Assessment

| Area | Current state | Gap |
|---|---|---|
| Frontend | Approved Sites v9 in `frontend/ui`, DOM tests, Vite demo (`cd frontend && npm run dev`) | Native review empty until import or a persisted plan; Diff renders the full aligned tree |
| Planner | `internal/planner` PreviewPlan / ProposedTree / Import / merge choices | — |
| Desktop | Wails v3, `/api` bridge, native folder picker, JSON logs, config | Live execute locked |
| Scanner | Read-only walk, stable IDs, progress, cancel, reparse/symlink policy | — |
| Persistence | SQLite under `%AppData%/DirectoryDoctor/directorydoctor.db` (modernc, no CGO) | Dry-run journal in `execution_history`; live-write journal unused |
| Exchange | Browser `parsePlan` + native Go `planner.Import`; export preview + `.ddplan` accept | Windows `.ddplan` file association later |
| CI | `go test ./...` + frontend build on Ubuntu | No GUI build on Linux (`main.go` is `//go:build windows`) |

Wails v3 requires **Go 1.26+**. `go.mod` is bumped and `GOTOOLCHAIN=auto` downloads a compatible toolchain.

## Decisions

1. **Keep classic scripts.** The approved UI uses globals and inline handlers. Desktop talks to Go over same-origin `/api/*` instead of ESM bindings.
2. **Embed `frontend/ui`.** Browser `npm run build` still copies to `frontend/dist`. The desktop binary serves the same UI files including planning.js.
3. **Demo vs native.** No WebView2 → existing seed data. WebView2 → empty review until a folder is scanned and a plan is imported.
4. **No writes.** Scan uses `Lstat` / directory listing only. Execution flag is hard-coded off.
5. **Snapshot immutability.** A finished scan is replaced as a whole; nothing mutates nodes in place.
6. **Plans use v0.2.** Keep v0.1 imports. Support reasons, risk and dependencies on earlier folder creation operations.
7. **In-app LLM is extra.** The brief’s AI path is export → any LLM → untrusted import. `POST /api/plan/generate` is the same import pipeline and stays pending.

## Phase checklist

### Phase 1 — Application foundation

- [x] Wails v3 shell serving the approved UI
- [x] `/api` bridge (no ESM rewrite)
- [x] Config dir JSON (`%AppData%/DirectoryDoctor/config.json`)
- [x] JSON file logging under the same config dir
- [x] Browser demo preserved (`frontend` Vite + `index.html`)
- [x] `go run .` / `go build` commands
- [x] Native window verified on this machine (empty review until a folder is scanned)

### Phase 2 — Directory scanning and snapshots

- [x] Native folder picker
- [x] Scan more than one directory as sibling roots so plans can move items between them
- [x] Read-only recursive scan (local, UNC, mapped, cloud-mounted as files)
- [x] Metadata: id, parent, name, relative path, kind, size, mtime, attrs, revision, errors
- [x] Progress, cancel, depth/exclude options
- [x] Skip symlink/junction targets (no walk outside the workspace, no cycles)
- [x] Ordinary scans do not open file contents (avoids cloud hydration)
- [x] Immutable in-memory snapshot
- [x] UI hydrates nodes + export; review queue stays empty until import

### Phase 3 — SQLite persistence

- [x] Workspaces, snapshots, nodes, plans, operations, revisions, decisions, notes, conflicts, execution journal, preferences
- [x] Migrations from the first schema
- [x] Resume the last review session after restart

### Phase 4 — Planning operations

- [x] Move, rename, move+rename, archive, new folder, merge, move selection, exclude
- [x] Virtual proposed tree; dependency order; one folder = one decision

### Phase 5 — Review integration

- [x] Replace remaining demo assumptions in path checks and merge fixtures
- [x] Approve & Next, request changes, exclude, progress, activity, revision invalidation
- [x] Persist decisions (depends on Phase 3)

### Phase 6 — Folder tree and Diff

- [x] Feed stable IDs into the existing aligned Diff
- [x] Keep the current renderer (`ponytail:` virtualise around ~200k nodes)

### Phase 7 — Folder merging

- [x] Recursive merge preview; keep both / rename / leave / skip; never overwrite

### Phase 8 — JSON exchange

- [x] `docs/snapshot.schema.json` (v0.1)
- [x] `docs/LLM_INSTRUCTIONS.md` and `docs/examples/*`
- [x] Go-side import validation; `.ddplan` later (accept list only)
- [x] Optional in-app LLM: provider/model in `config.json`; API key in Windows Credential Manager (current user); `GET /api/settings/models` lists models; `POST /api/plan/generate` imports via untrusted `Import()` and stays pending

### Phase 9 — Execution

- [x] Preflight + dry-run (Lstat / dest open only; no live writes)
- [ ] Live journalled execution — **BLOCKED**. `executor.Enabled` is `false` in `internal/executor/run.go`. AGENTS.md: dry-run is the only run mode. Do not add a write path, Settings switch, or `/api` that turns execution on.

### Phase 10 — Recovery and audit

- [x] Durable Activity, exportable report, honest undo limits (dry-run is not recoverable; live recovery waits on the execute lock)

## Remaining (next for subagents)

Only brief items. Do not redesign `frontend/ui`. Do not enable live execute. Treat imported and generated decisions as untrusted.

### Implementable now

- [x] **Case-only rename test** (brief §9). `TestCaseOnlyRename` in `internal/planner/model_test.go`. Self case-only rename keeps the same ID with the new name and does not emit `name_collision`; renaming onto a different sibling whose name differs only by case emits `name_collision`.

### Blocked / intentional (not a “go build this” queue)

- **Live execute** (brief Phase 9 Execution and success criterion 12). Locked until AGENTS.md / product owner lift `executionEnabled`. When lifted: dependency-ordered writes, durable journal, no silent overwrite, copy+verify+remove on cross-volume, halt unrelated ops on failure, keep dry-run available. Do not implement in this lock.
- **Compensating undo for real moves** (brief Phase 10). Activity already states dry-run cannot be rolled back. Real recovery is only meaningful after live execute exists.
- **Preflight free-space check** (brief Phase 9 “Check available storage where relevant”). Only relevant when writes exist. Dry-run does not consume space. `internal/executor/run.go` notes GetDiskFreeSpaceEx as the upgrade.
- **Windows `.ddplan` file association** (brief Phase 8 “Design for a future”). Import already accepts `.json,.ddplan`. Association/installer wiring is future, not this release.

### Not remaining (verified against the brief)

Manual compose-without-import is not in the approved UI (native starts empty until JSON import or LLM generate, then path edit). Diff virtualisation is “where required”; current renderer is the approved implementation. Empty Settings categories (Appearance, etc.) wait on underlying features. In-app LLM generate is extra on top of export/import and is already done.

## Architecture (this milestone)

```text
main.go                 Wails window, dialogs, log file, /api multiplexer
internal/config         JSON preferences + SQLite path; LLM key in Windows Credential Manager
internal/scanner        Read-only walk + immutable snapshot
internal/app            HTTP API, scan lifecycle, session resume, activity/report, optional LLM generate
internal/storage        SQLite (modernc): migrate, snapshot, plan, resume
internal/planner        Preview, revise, exclude, virtual proposed tree (no executor)
internal/executor       Preflight + dry-run journal (Lstat only; no live writes)
frontend/ui             Approved UI + desktop.js adapter
```

Provider interface is deferred until a second backend exists. Local disk is the only scanner.

## Safety

- Scanning, planning and review do not mutate the filesystem.
- Execution enabled = false. Dry-run is the only run mode the app exposes.
- Imported `decision` values are ignored (existing `parsePlan`). LLM output is the same untrusted import; generated ops stay pending.
- The LLM API key is stored in the Windows user credential store, not plaintext `config.json`. Same-user malware can still steal it from the process. It is never logged or returned by `/api`.
- Real names/notes go through `esc()` before HTML interpolation. Full DOM-node rendering stays a later pass.
- Tests use synthetic temp directories only.

### Direct planning
- [x] Plan → Generate shares the export brief, style, optional context and visibility filters. Generate plan sends one request to the displayed saved model with inline progress and errors. Export format, conversation mode, dates and sizes affect exports only.
- [x] Show the Validate step before opening pending items. Preserve existing reviews until explicit replacement. Retain a proposal in memory across Settings redraws for the same snapshot.

- [x] For duplicate AI targets, let the reviewer select one change per item or skip it. Revalidate the remaining proposal locally before opening it. Duplicate create IDs require manual JSON correction because dependent destinations may be ambiguous.

### Plan wizard

- [x] Default Plan navigation, scan history, Quick plan, planning defaults and portable profiles.
- [x] Connected AI, external assistant and JSON import feed local validation. Preserve review state across navigation. Keep writes disabled.
- [x] Test preview state, planning rules, profiles and Quick plan with synthetic data. Native Windows testing remains outstanding.

### Planning method and live brief
- [x] Use the same background method in connected AI and exported packages. Test the browser copy against PLANNING_SKILL.md.
- [x] Render the exact goal for the current style, rules, context and visibility. Custom requires an explicit strategy for AI planning. Manual import remains available.

### Local duplicate review
- [x] Keep ordinary scans metadata-only. Allow an explicit local content check limited to selected snapshot IDs. Compare matching sizes by SHA-256 and byte streams. Show dry-run Recycle Bin recommendations separately from merge decisions. Keep execution disabled.
- [x] Include mixed policy, procedure, checklist, form and register guidance in the common planning method.
- [ ] Before live recycling, verify capabilities, protected locations, retention, file identities and bytes again. Require a separate approval and recovery journal. Never fall back to permanent deletion.

### Diff navigation and visual hierarchy

- [x] Aligned rows with neutral descendants, action colours, folder counts, pink merges and separate name and badge actions.
- [x] Group split destinations under one source folder in Diff. Link endpoints across rows and count each move once in navigation.
- [x] Pin a single path pair by click, clear with Escape, jump through operations with Previous, Next and overview markers, and expand collapsed branches on demand.
- [x] Toggle inherited styling, connectors and changes-only filtering. Keep the Recycle Bin preview separate until real removal operations exist.
