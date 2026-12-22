# Development roadmap

## Landed in first feature branch

- [x] Initial product requirements and UX description
- [x] React/Vite review prototype with fictitious examples
- [x] Grouped change queue, paths, action tags, subtree visualisation, filters and reviewer notes
- [x] Approve & Next, Request Changes & Next, Reject & Next keyboard support
- [x] Read-only Go planner domain with preview and safety validation unit tests
- [x] JSON schema design and starter CI workflow

## Next (small PRs)

- [ ] Migrate frontend into Wails v3 generated React TypeScript desktop scaffold, using a current supported Go toolchain
- [ ] Go local filesystem inventory provider: symlink/junction policy, Unicode, inaccessible folders, stable identity fingerprint
- [ ] Store/read immutable snapshots and plan revisions in SQLite
- [ ] Pure virtual-tree projector (source → proposed) with destination collision and hierarchy tests
- [ ] Wire frontend to actual Go review data via generated Wails bindings
- [ ] Improve operation model: split move semantics, create-folder dependencies, collision strategies and separate delete confirmations
- [ ] Reviewer UX: prior/next, queue strategy, explicit warning acknowledgements, genuine batch summary, optimistic update guards
- [ ] Capture automated UI screenshots and accessibility tests (Playwright)
- [ ] Tests for Windows case folding, UNC paths, junction cycles and interrupted/cross-volume operations

## Later (requires separate security review)

- [ ] Guarded dry-run preflight and signed execution manifest
- [ ] Journalling execution engine with compensation/recovery
- [ ] Google Drive API provider with OAuth, Shared Drive IDs and permission delta checks
- [ ] AI-generated suggestions via schema-validated import and optional MCP/API integration

The production execution engine must never directly trust approvals from the demo JSON export.
