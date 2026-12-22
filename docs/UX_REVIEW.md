# Review interface design decisions

## Why operations and directory nodes are separate concepts

A node is part of a snapshot. An operation changes *one or several nodes*. A change group is an optional review presentation. These must never be conflated. Otherwise, moving one folder containing 10,000 files would create 10,000 approvals, or worse, approving a visual group would accidentally approve an unrelated destructive operation.

## Compact row format

```text
▾ HR                                                12 changes  •  2 warnings
  ↗ Letter Templates     → Management/HR/Templates/Letters      MOVE  •  54 nodes
      └ 3 folders / 50 files move with parent [Inspect contents]
  ✎ #TERMINATED           → People/Former Employees              RENAME + MOVE  •  316 nodes
      └ !! Classification blocker [Request changes]
  ◇ 2024 Contract Archive → Employment Templates/Archive        ARCHIVE •  71 nodes
```

An operation with two semantic steps (e.g. rename + move) can be one atomic review group, but execution must model each dependency and journal them separately. If one step fails, show the partial state.

## Mass-move review model

- **Review queue mode:** `Approve & Next` is primary. Current index/total, progress by *logical operation*, a minimap for warnings and shortcuts appear at all times.
- **Tree mode:** explore final proposed directory hierarchy; show badges on changed nodes and parent badges with accumulated affected operations.
- **List mode:** sortable tabular changes (action, source, destination, nodes, warning, decision), with multi-select restricted by risk.
- **Conflict mode:** collisions, stale items, permissions, classification blockers and unsupported provider operations, sorted by severity.
- **Impact detail:** show a folder's entire before/after ancestry, total descendant count, names and any exclusions. Large lists are paginated/virtualised.
- **Path comparison:** emphasise only the changing segments (`…/HR/Letters` → `…/HR/Templates/Letters`); long paths use middle truncation, never obscure destination suffix.

## Approval rules

1. Approve acts on a fingerprinted **operation revision**; group approval is only a batch of individual approvals.
2. Pending review is distinct from skipped. Skipping does not imply approval or rejection.
3. Blockers cannot be approved. Warnings require explicit acknowledgement once execution is available.
4. Changing selected descendants of a parent move replaces the whole-subtree move with explicit selected moves; ask to confirm this semantic change.
5. Confirm batch approvals with counts by risk/action before applying.
6. Revisions should show what changed since the last review: destination, scope, dependencies, warning level and operation type.
7. Any approval recorded by the demo UI is **illustrative**; no persisted server-side authority exists yet.

## Accessibility and high-volume performance

- Do not rely on colour alone; include icons and operation verbs.
- Follow keyboard patterns familiar to code-review tools, but allow custom bindings and support screen-reader announcements.
- Use row virtualization for large trees and tables; maintain stable IDs through filtering and resorting.
- Show exact counts only after recursive scan completes. While scanning, use `≥` or `estimating`, never pretend a partial count is final.
- Persist expanded nodes, review queue position, filter and notes in workspace state once SQLite is available.

## Execution preview

Before any future `Execute approved` action, a modal must show the exact target count, dependencies, provider boundaries, overwrite/permission effects, disk-space requirements, unreviewed changes, preflight age and recovery limitations. Button text must name the consequence; do not use an ambiguous `Apply`.