# DirectoryDoctor

Review proposed directory changes before touching a file. The approved Sites v9 interface is in `frontend/ui`. Execution is disabled. Imported decisions never authorise filesystem changes.

## Browser demo

Fictional data. Refreshing clears the session. Use Node 22:

```sh
cd frontend
npm ci
npm run dev
```

Open the URL Vite prints, or open `frontend/ui/index.html` directly.

- `npm test` — DOM regression suite
- `npm run build` — tests, then copies the UI into `frontend/dist`

## Desktop (Windows)

Requires Go 1.26+ (Go 1.24 will download it via `GOTOOLCHAIN=auto`) and WebView2.

```sh
go test ./...
go run .
```

Production:

```sh
go build -o bin/DirectoryDoctor.exe .
```

Select one or more folders in Plan. Ctrl+click in the folder window to include several directories. The scan is read-only: names, sizes and timestamps only. Export the tree, import a plan, then review. Dry run records what would happen. Live execution stays locked.

Logs and preferences live in `%AppData%\DirectoryDoctor`. The LLM API key is stored in the Windows user credential store, not in plaintext `config.json`; software running as the same user can still read it from the process.

## Tests

```sh
go test ./...
cd frontend && npm test
```

Scanner tests use temporary synthetic directories.

## Start here

1. [Development brief](plans/DEVELOPMENT_BRIEF.md) and [implementation plan](docs/IMPLEMENTATION_PLAN.md)
2. [Approved UI and acceptance checks](docs/UX_REVIEW.md)
3. [Backend handover](docs/BACKEND_HANDOFF.md)
4. [Product requirements](docs/PRODUCT_SPEC.md) and [roadmap](docs/ROADMAP.md)
5. [Plan](docs/plan.schema.json) and [snapshot](docs/snapshot.schema.json) schemas

Keep real directory exports private. Do not commit customer data.

## Licence

GPL-3.0. See [LICENSE](LICENSE).

## Plan with AI

1. Open Plan and select one or more directories. Use Quick plan to send the current preferences immediately, or continue to Preferences.
2. Keep the built-in brief or add optional context, select a style and review the preview. Folder names and your goal can still identify people even with masked filenames. Exclusions limit disclosure. Moving a parent can still affect excluded descendants.
3. Copy or download Markdown, JSON or ZIP for an external assistant. Ask for the final plan as JSON and import it into the same snapshot. Consultative mode allows questions first.
4. Alternatively, save an OpenAI-compatible provider, key and model in desktop Settings. Click Generate plan to send one request immediately. Validate summarises the proposal. Open it explicitly to replace an existing review and notes. This sends selected metadata and instructions to that provider and may incur charges. Direct generation asks for a final plan in one call.
5. Review pending changes in Diff. Check the destination and contents of every affected folder before approval. The app remains a simulation.

See [planning instructions](docs/LLM_INSTRUCTIONS.md) and the [plan schema](docs/plan.v0.2.schema.json).

## Exact duplicates (desktop only)

After a scan, select **Plan → Check exact duplicates**. Alternatively use **Compare bytes locally** for a matching relative path in Merge preview. The last comparison replaces previous results. The ordinary scan remains metadata-only. This optional check reads the contents of visible same-size candidates. Sync providers may download files. Empty files, recognised placeholders, links and inaccessible or changed files are skipped. Use file visibility and exclusions to limit the check.

DirectoryDoctor verifies matching SHA-256 fingerprints by comparing bytes. The local report identifies the earlier modification time as a Recycle Bin candidate. Ties at snapshot precision require manual review. Each match is relative to the newest copy in its group. Identical contents do not imply identical retention requirements, links or permissions. No file bytes or fingerprints enter the AI package.

The Recycle Bin indication is a point-in-time preview only. It does not change the merge plan, fulfil a collision decision or delete anything. Archive remains a distinct retention move. Live recycling requires provider-specific support and a fresh comparison before any write.
