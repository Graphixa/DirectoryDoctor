# DirectoryDoctor — Product Requirements Specification

Status: **Initial specification / proposed design** · 22 December 2026  
Owner: Graphixa · Primary platform: Windows desktop · Target stack: Go + Wails v3 + React/TypeScript + SQLite

## 1. Purpose

DirectoryDoctor is a local-first, approval-led application for planning and reviewing mass filesystem reorganisations as if they were Git pull requests. It makes an immutable inventory of an existing tree, models a *virtual proposed tree*, and displays the differences as auditable operations. No changes occur until a human approves an exact version of a plan and an execution engine successfully validates it immediately before each operation.

Initial providers are local/NTFS and Windows network shares; Google Shared Drives follow. The UI and planner must be storage-provider neutral. Handling a shared drive mounted as `G:\\Shared Drives\\...` through a local filesystem API is **not equivalent** to manipulating Drive objects through the Google Drive API; provider identity and stable file IDs must be preserved.

## 2. Core principles

1. **Plan, review, then execute.** Scanning and preview never alter sources.
2. **One logical change, one approval.** Moving an entire folder changes descendant paths but is **one operation**, showing the full subtree impact count. Do not present each descendant path as a separate approval.
3. **Exceptions are explicit.** Moving a parent *except* some children is not a parent move; the planner creates an explicit set of child/subtree operations and preserves excluded objects. Show the resulting additional operations and their dependencies.
4. **Stable identity over path text.** Local file IDs should incorporate volume identity/file ID where reliable, otherwise snapshots identify entries with a fingerprint and documented caveats. Google Drive objects use the Drive file ID plus drive ID, never the display path as sole identity.
5. **A reviewed revision is immutable.** Any semantic change to destination, scope, action or dependency revokes approval and requires review again.
6. **No silent security boundary crossings.** Access changes, cross-provider moves and cross-Shared-Drive moves are visible blockers or explicit warnings depending on preflight capability. No provider is presumed equivalent to another.
7. **Never silently delete.** Soft deletion/quarantine is a distinct operation; permanent deletion always requires a second intentional confirmation. Retention policies may prevent either.
8. **Minimal disclosure.** AI inputs default to paths, metadata and optional classification summaries; names/contents may be sensitive, and privacy-preserving redaction should be available.
9. **Be clear about undo limits.** Reversibility varies by provider and mutation type. Never claim transactional rollback for cloud or cross-volume operations.

## 3. Intended user journey

1. **Create workspace:** choose local folder, UNC share or authorised Google Shared Drive; choose scan scope (selected subtree, multiple roots, or whole drive).
2. **Snapshot:** scan recursively; persist nodes, parent relationships, provider IDs, metadata, permissions summary where available, and an integrity fingerprint. Show progress and excluded/inaccessible items.
3. **Propose:** drag nodes in the *proposed* tree, manually specify operations, import a plan in JSON, or ask an AI to suggest changes. Only the virtual tree changes.
4. **Inspect:** present a Git-style change list grouped by source, destination, operation category, or risk. Each change shows from/to paths, subtree size, children, side effects and warnings.
5. **Review:** Approve & Next, Request Changes & Next, Reject & Next, Skip. Keyboard access (`A`, `R`, `J`) with appropriate input focus rules. Bulk approval only for homogeneous low-risk operations; blockers never inherit approval.
6. **Revise:** AI or user updates a proposed operation, generates a new revision, and clears the earlier approval. The UI highlights the delta between revisions.
7. **Preflight:** re-read live metadata and identities, validate permissions and destinations, detect collisions, staleness, locks, symlinks and unresolved prerequisites. Requiring review if preflight alters the planned effect.
8. **Execute:** only frozen, approved operations with passed preflight, in dependency order, with progress, pause, failure stops and exact per-operation journal records.
9. **Verify and recover:** read destination to confirm effects; offer reverse steps where possible with explicit conflict checks and an archive of previous plan revisions.

## 4. UX: scale from three changes to thirty thousand

### 4.1 Primary layout

- **Top command bar:** workspace, provider, immutable snapshot ID, scan freshness, export plan, preflight/run actions (disabled until engine exists).
- **Left change explorer:** search, filters, saved views and a nested operation tree. Example:
  ```text
  ▾ Management / HR               18 proposed changes
    ↗ #Candidates                 MOVE  •  125 nodes
    ↗ #EMPLOYEE FILES/#TERMINATED MOVE  •  316 nodes  !
    ▸ Letter Templates            SPLIT •  16 nodes
  ▾ Document Library             7 proposed changes
    ↗ Policy Register             MOVE  •  1 file
    ◇ Employment Templates/Legacy ARCHIVE • 45 nodes
  ```
- **Centre diff:** current vs proposed tree and breadcrumb destination. Semantic colouring backed by icons/labels: move blue, add green, remove red, archive amber, rename purple, merge teal, delete high-risk red; never colour alone.
- **Right details inspector** on wider windows, stacked below the diff at narrower widths: operation summary, in/out counts, expanded descendants, effective paths, excluded items, dependencies, permissions delta, warnings and review notes.
- **Bottom pinned review toolbar:** Approve & Next, Request Changes & Next, Reject, Skip, Previous; queue progress, status and no-execute indication.

### 4.2 The compact tree notation

The user's compact proposed notation is adopted as an important secondary view. Each entry should be readable without expanding it:

```text
▾ HR                                  14 proposed operations
  ↗ Letter Templates                   → Management/HR/Templates (Published)/Letters
    └ 12 files + 2 folders             WHOLE SUBTREE  •  14 nodes
  ✎ #TERMINATED                        → Former Employees
    └ 47 records                       REQUIRES CLASSIFICATION
  ◇ Employment Templates/Old          → Archive/Legacy
    └ 45 nodes                         ARCHIVE / RETAIN
```

In tree view, show a destination suffix after the source title on hover/selection, and a shortened breadcrumb as needed. Full source and destination always available in details and via tooltip. For long paths, prioritise the common prefix collapse (e.g. `…/Management/HR`) plus the differing suffix; never clip the *differing* part.

### 4.3 Review groups and approval semantics

- A **group** is a presentation grouping, never implicitly a folder operation.
- A **single parent move** includes all descendants; child paths shown as *inherited* and counted once.
- A **split move** with excluded descendants becomes multiple explicit operations; exclusions must be rendered clearly and impact totals recomputed; no implicit deletion or untracked orphan.
- **Approve group:** must display eligible/ineligible counts; blocked operations, destructive operations, unresolved collisions and unacknowledged security deltas excluded. Confirm if approving a high volume.
- **Next** follows the current review queue while preserving selection under filters; provide previous/undo decision.
- **Search** by source, destination, filename, action, affected count, provider, status, warning, note, classification.
- **Virtualised rendering** for hundreds of thousands of tree nodes; do not eagerly render complete nested trees.
- **Change islands:** group contiguous modifications and suppress unchanged ancestors by default, but allow revealing full structural context.
- **Summary heatmap:** source/destination roots with number of operations, size of impacted subtrees, conflict count and access delta.
- **Whole-tree preview:** show final virtual tree; use an operation overlay so changes can be traced to the approving review item.

### 4.4 Operation types

| Operation | Meaning | Execution considerations |
| --- | --- | --- |
| Create folder | New destination | Idempotency; parent dependency |
| Move (whole subtree) | Reparent one object; if directory, descendants inherit new path | Must prevent ancestor cycles; cross-volume/Drive transitions differ |
| Move selection | Reparent explicit selected children/subtrees | Should not include nested ancestor+descendant target IDs |
| Rename | Change object's display name | Case-only names, invalid characters, collisions |
| Archive | Move into a designated retention location | Retention metadata and access policy; **not** deletion |
| Merge folders | Reconcile contents at a destination | Per-child conflict plan, no overwrite implied |
| Copy | Duplicate selected objects | New identities, metadata, permissions, source-of-truth policy |
| Quarantine | Reversible holding area for suspected duplicates | Time-limited retention only if policy allows |
| Delete | Explicit removal | Separate high-risk approval; never batch by default |
| Edit contents | Document change | Separate content diff and approval; out of initial scope |

## 5. Detailed acceptance criteria

**A. Whole-subtree move**
- Given `HR/Letters` containing 3 folders and 100 files, moving it under `HR/Templates` produces **one** review operation reporting 104 affected nodes (including parent) and showing all descendants on demand.
- Proposed tree paths are correct; physical filesystem remains unchanged until execution.

**B. Partial subtree**
- Given a request to leave 2 descendants in place, the application must **not** move the original parent folder and pretend the exceptions remain. It produces a safe explicit move-selection plan, plus destination-folder creation if needed.

**C. Approval revisioning**
- Changing the destination after approval resets status to pending. An execution manifest cannot reference a superseded plan revision.

**D. Conflicts**
- A folder cannot move into itself or any descendant. Existing destination collisions cannot be silently overwritten. Unknown access/permission outcomes block automatic cross-boundary operations.

**E. Execution**
- All approval decisions are visible, attributable and time-stamped. An operation changed between scan and run is blocked with a visible re-scan/re-review action.

**F. Privacy**
- No file contents uploaded to an AI unless the user explicitly selects those files and grants permission. The public repository must not contain real clinic records, candidate names or access tokens.

## 6. Technical architecture

```text
Wails v3 / React + TypeScript
   |-- Change explorer / tree diff / review toolbar
   |-- Plan editor & virtual-tree projector
   +-- Generated Go service bindings
          |
          +-- Planner engine (pure, testable Go)
          |     |-- snapshot validator
          |     |-- operation normaliser & dependency graph
          |     |-- virtual tree projector
          |     |-- conflict/preflight analyzer
          |     +-- approval state machine
          |
          +-- Provider abstraction
          |     |-- Local / NTFS / UNC
          |     +-- Google Drive API (later)
          |
          +-- SQLite repository (later)
          |     |-- workspaces, scans, snapshots, operations
          |     |-- revisions, decisions, findings
          |     +-- execution journal
          |
          +-- Executor (future, locked by approvals)
          |     |-- preflight and dependency scheduler
          |     |-- dry-run + journal
          |     +-- verification & compensating actions
          |
          +-- AI (opt-in, planning only)
                |-- structured plan proposals
                +-- no unreviewed execution tools
```

### 6.1 Provider interface (target contract)

A provider adapter should offer scoped inventory, `Stat`, `ListChildren`, stable object key, revision token, capability discovery, rights and risk summary, `Preflight`, and then a narrow set of supported mutations. A provider must explicitly advertise capabilities; a Google Drive file ID is not a path, and a change of parent or Shared Drive may change its access semantics.

### 6.2 Planning representation

See `docs/plan.schema.json` for the planned interchange schema. Operations identify targets by stable object IDs, carry a snapshot ID and expected revision tokens, and store decision + operation revision. Display paths are derived from snapshot nodes for inspection, never trusted as operation identity. The first Go package under `internal/planner` currently supports validating and previewing `move`, `move_selection`, `rename` and `archive`. This is **not yet** a full virtual-tree projector or executor.

### 6.3 Approval and execution signatures

Target final design: deterministic canonical serialisation of `operation ID + revision + target IDs + destination ID + action + dependencies + expected source revisions + provider identity`; store this fingerprint with decision identity, timestamp and workspace. Execution rejects plans if the fingerprint or live revision differs. Never accept `approved: true` from arbitrary imported JSON as sufficient authorisation to execute.

### 6.4 Failure safety

- **Same-volume rename/move:** possible single OS rename, but check open handles, case sensitivity, junctions and reparse points.
- **Cross-volume or cloud move:** often copy+verify+remove; file permissions, metadata, ownership and object IDs can change. Show as high-risk multi-step process.
- **Google Drive:** use native file IDs and API parent operations, not mounted-drive filesystem assumptions. Permissions and cross-drive capability checks are mandatory.
- **Archive:** retain source history and record archival destination; never use `Trash` as archive.
- **Rollback:** offer only when checked and verified; keep per-step journal, handle partial failures and prevent reverse overwrites.

## 7. Initial and deferred scope

### Initial prototype committed in this PR
- Static React/Vite **interactive review experience** using fictitious data: grouped changes, search, filters, folder visual diff, descendant list, conflict badge, bulk eligible approvals, keyboard next, per-operation review notes and JSON export.
- Pure Go planning domain types and validation/preview tests. No external dependencies for core planner tests.
- Detailed UX/architecture/specification and example schema.

### Explicitly not implemented yet
- Wails v3 desktop app bootstrap/service bindings; React UI is currently browser-runnable via Vite.
- Actual local directory scan, SQLite storage, virtual-tree projection, permissions discovery, cross-provider moves.
- Google Drive OAuth/API integration, AI integration, MCP server, verified reversibility.
- Executing file operations of any kind (intentionally absent).

## 8. Delivery milestones

1. **M1 – Review prototype:** approve basic layout, keyboard flow, operation badges and tree descriptions.
2. **M2 – Scanner and virtual filesystem:** read-only native Go provider, stable identities, persisted snapshots, projected destinations, path collision test cases.
3. **M3 – Wails v3 integration:** desktop bootstrap, generated bindings, real local scan shown in UI, SQLite review persistence.
4. **M4 – Safe execution:** preflight, revision-bound approvals, dry run, journal, guarded local moves/renames, interruption recovery.
5. **M5 – Google Drive:** OAuth, Shared Drives, stable IDs, permissions-aware moves, revision checking.
6. **M6 – AI proposal:** optional structured plan import/API, privacy controls and revision/approval enforcement.

All M4+ destructive or access-changing actions require explicit execution approval and real-world integration testing before enablement.