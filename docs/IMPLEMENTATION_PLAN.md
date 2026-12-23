# Implementation plan

Status: **Phase 10 recovery and audit done** · 23 December 2026  
Branch: `feat/desktop-scan`  
Approved UI: merged to `main` via [PR #2](https://github.com/Graphixa/DirectoryDoctor/pull/2) (`feat/approved-review-ui`).

## Assessment

| Area | Current state | Gap |
|---|---|---|
| Frontend | Approved Sites v9 in `frontend/ui`, DOM tests, Vite demo | Browser demo still seeds; native review is empty until import or a persisted plan; Diff uses snapshot + ProposedTree |
| Planner | `internal/planner` `PreviewPlan` / `ProposedTree` / `ReviseOperation` | Live execute stays locked |
| Desktop | None | Wails v3 app, native folder picker, logging, config |
| Scanner | None | Read-only walk, stable IDs, progress, cancel, reparse/symlink policy |
| Persistence | SQLite under `%AppData%/DirectoryDoctor/directorydoctor.db` (modernc, no CGO) | Dry-run journal in `execution_history`; live execute still off |
| Exchange | Browser `parsePlan` + native Go `planner.Import` | `.ddplan` file association later |
| CI | `go test ./...` + frontend build on Ubuntu | Keep both; add scanner tests; do not require a GUI build on Linux |

Wails v3 requires **Go 1.26+**. The repo was on Go 1.23; the local launcher is Go 1.24.4. `go.mod` is bumped and `GOTOOLCHAIN=auto` downloads a compatible toolchain.

## Decisions

1. **Keep classic scripts.** The approved UI uses globals and inline handlers. Desktop talks to Go over same-origin `/api/*` instead of ESM bindings.
2. **Embed `frontend/ui`.** Browser `npm run build` still copies to `frontend/dist`. The desktop binary serves the same six-plus-one UI files.
3. **Demo vs native.** No WebView2 → existing seed data. WebView2 → empty review until a folder is scanned and a plan is imported.
4. **No writes.** Scan uses `Lstat` / directory listing only. Execution flag is hard-coded off.
5. **Snapshot immutability.** A finished scan is replaced as a whole; nothing mutates nodes in place.
6. **Plan schema stays v0.1.** `create`, `merge`, and `choices` are additive. Old plans still validate.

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
- [x] Read-only recursive scan (local, UNC, mapped, cloud-mounted as files)
- [x] Metadata: id, parent, name, relative path, kind, size, mtime, attrs, revision, errors
- [x] Progress, cancel, depth/exclude options
- [x] Skip symlink/junction targets (no walk outside the workspace, no cycles)
- [x] Do not open file contents (avoids cloud hydration)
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

- [x] Preflight + dry-run
- [ ] Journalled execution, still disabled by default in development

### Phase 10 — Recovery and audit

- [x] Durable Activity, exportable report, honest undo limits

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
