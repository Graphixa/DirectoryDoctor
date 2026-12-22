# Connecting the approved frontend to Go

## First integration

Build with `cd frontend && npm ci && npm run build`. Serve the contents of `frontend/dist` at the Wails asset root. Use the WebView to verify relative asset paths, downloads and focus. No framework conversion is required. The current scripts share classic browser globals and inline handlers. Preserve load order until those handlers are migrated.

| Source | Current responsibilities | Integration point |
|---|---|---|
| index.html | Layout, base styles, script loading and final draw() | Initialise a session before the first render |
| app.js | seed, data, draw, paint, check, savePath, decide, mergePlan, summaryPlan | Replace fixture state with a view model and submit typed intents |
| schema.js | Browser copy of the v0.1 plan schema | Keep synchronised with docs/plan.schema.json |
| exchange.js | nodes, byPath, packet, parsePlan, openPlan | Supply a snapshot and validate imports in Go |
| diff.js and diff.css | actionNames, currentFolders, alignedTree and shared rows | Project stable IDs and actual folder existence into the same layout |

Start by feeding a synthetic Go snapshot through [PreviewPlan](../internal/planner/model.go). Bind a read-only load operation returning the snapshot, plan, previews and findings. Replace the demo's array index with a stable operation ID for writes. Preserve target IDs when a move_selection expands into multiple visual rows. Submit edits with the operation ID and expected revision, call ReviseOperation, recompute the preview, then replace the displayed state. Reject stale responses. Leave simulation isolated from any filesystem writer.

## Translation checklist

| Browser | Go or proposed handling |
|---|---|
| Pending, Approved, Excluded, Revision | pending, approved, rejected, changes_requested |
| from, to and files | Derive from node parent links, names and relative descendants. Go counts the root in AffectedNodes. The UI file count excludes folders. |
| Move + Rename | One move with destinationParentId and newName. PreviewPlan currently returns the destination parent for moves. Join the intended leaf name once. |
| New | A missing ancestor needs an explicit creation dependency. Demo exports synthesise destination parents, so node presence in the demo packet alone cannot establish existence. |
| Merge | Currently a Checklists fixture. Go and the v0.1 schema lack merge and create-folder actions. Keep these blocked for live data pending model support. |
| block and note | Map planner errors by operation ID, surface global errors separately and persist notes independently of decision enums. |

## Before using real paths

- Remove demo assumptions including G drive prefixes, seed lookups, fixed snapshot ID, destination placeholders and hard-coded collision inventory. Root entries in the packet use drive and path, while Go nodes need name, provider, revision and folder/file kind. Read identity from the provider.
- Treat imported JSON as a proposal. Validate schemaVersion before decoding into Go Plan, which lacks this field. Recheck IDs, conflicts, ancestry and live revisions. The demo rejects expectedRevisions and has stricter overlap rules than the schema. Never trust decisions supplied by an external model.
- Replace HTML string interpolation for untrusted names and notes with DOM text nodes and bound listeners before connecting any real scanner. Restrict native bindings to narrow operations. Do not expose arbitrary file or shell execution.
- Keep approval and execution separate. Require fresh preflight, durable decisions and an audit trail before adding real writes. The current summary simply marks a simulation complete.
