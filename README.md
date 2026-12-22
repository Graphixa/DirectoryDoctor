# DirectoryDoctor

Review proposed directory changes before touching a file. This branch contains the approved Sites v9 interface and an independent read-only Go planner. The browser uses fictional data. Refreshing clears the session. There is no scan, storage, AI connection or file execution.

## Run locally

Use Node 22 and npm. From the repository root run

```sh
cd frontend
npm ci
npm run dev
```

Open the local URL printed by Vite. To inspect the static application without installing anything, open `frontend/ui/index.html` directly. The interface uses plain HTML, CSS and JavaScript. Vite is a development server.

- Run `npm test` inside frontend for the DOM regression suite.
- Run `npm run build` there to test and copy the six approved assets into `frontend/dist`. Use `npm run preview` to serve the build.
- Run `go test ./...` from the repository root with Go 1.23 or later to test the independent planner.

## Start here

1. [Approved UI and acceptance checks](docs/UX_REVIEW.md)
2. [Backend handover and model differences](docs/BACKEND_HANDOFF.md)
3. [Product requirements](docs/PRODUCT_SPEC.md) and [roadmap](docs/ROADMAP.md)
4. [Plan exchange schema](docs/plan.schema.json)

Use synthetic fixtures in this repository. Keep real directory exports and credentials private. Imported decisions cannot authorise execution.

## Licence

GPL-3.0. See [LICENSE](LICENSE).
