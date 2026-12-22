# DirectoryDoctor

**Plan a directory reorganisation like a Git pull request.** DirectoryDoctor is an emerging local-first desktop application that proposes, previews and reviews file/folder moves, renames and archives before any changes occur.

> **Current status: early review prototype, not a file-moving utility.** The first implementation includes an interactive React preview and a pure Go planning package. Neither executes filesystem or Google Drive mutations.

## What the UI demonstrates

- Change explorer grouped by directory, with **Approve & Next**, **Request Changes & Next**, **Reject & Next** and keyboard shortcuts.
- Visual before/after paths, folder subtrees, descendant totals, warnings and blocking conflicts.
- Search/filter, review notes, eligible group approvals and illustrative JSON review export.
- Explicit distinction between a single folder operation and all descendant path effects.

The sample data is **fictitious**; none of the paths/counts represent an authoritative scan.

## Run the prototype

Prerequisites: Node.js and npm. From the repository root:

```sh
cd frontend
npm install
npm run dev
```

Open the Vite URL in the terminal. The interface is read-only; the exported JSON is a demonstration and **not** an executable authorisation.

## Run the Go planner tests

```sh
go test ./...
```

The Go core currently uses only the standard library and targets Go 1.23 or newer for isolated testing. The intended desktop host is **Wails v3**; the host and service bindings will be added after the first UX review. Wails v3 has newer Go/toolchain requirements than this isolated Go package.

## Design documentation

- [Product requirements and technical specification](docs/PRODUCT_SPEC.md)
- [Visual review behaviour](docs/UX_REVIEW.md)
- [Development roadmap](docs/ROADMAP.md)
- [Proposed plan interchange JSON schema](docs/plan.schema.json)

## Security model

The desired application is approval-led: snapshots are immutable, operation changes revoke approval, preflight must detect stale source data, and execution will be a separate audited component. No source data or sensitive organisation-specific records should be committed to this public repository.

## License

GPL-3.0 as defined by the repository's existing `LICENSE` file.