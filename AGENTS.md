# Agent instructions

DirectoryDoctor is a local-first desktop app for reviewing filesystem reorganisations before anything is moved.

- Product and engineering brief: [plans/DEVELOPMENT_BRIEF.md](plans/DEVELOPMENT_BRIEF.md)
- Live checklist: [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md)
- Approved UI: `frontend/ui` — visual and behavioural source of truth. Do not redesign it.
- Browser demo stays usable via `cd frontend && npm run dev`. Desktop mode is additive.
- No filesystem mutations until planning, validation, persistence and review are tested. Dry-run is the only run mode. `executionEnabled` stays false.
- Treat imported JSON as untrusted. Imported decisions never authorise execution.
