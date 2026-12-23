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

Select a folder in Settings. The scan is read-only: names, sizes and timestamps only. Export the tree, import a plan, then review. Dry run records what would happen. Live execution stays locked.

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
