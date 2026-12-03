# Progress

## Phase 1 — Foundation

Status: foundation implemented and verified, including local model generation
and embeddings.

### Environment inspected

- Apple Silicon Mac (M4 Pro), ARM64, 24 GiB RAM; 60 GiB free disk before
  installing Ollama and downloading models.
- Go 1.24.1, Node 26.0.0, npm 11.12.1, Python 3.14.5, Docker 27.4.0, Compose
  2.31.0.
- Docker daemon is running. The VS Code `code` CLI is absent.
- Homebrew is present but its installation is incomplete; it was not used or
  modified.

### Implemented

- Added the supplied project specification at
  `.github/copilot-instructions.md`.
- Added local PostgreSQL 17 with pgvector 0.8.0, a healthcheck, localhost-only
  port binding, and persistent named volume.
- Added the Goose migration that enables the vector extension.
- Added a Go chi/sqlx API with structured startup logging, bounded HTTP
  timeouts, graceful shutdown, and database-aware health/readiness endpoints.
- Added a Python FastAPI service with Ollama and configured-model readiness
  reporting.
- Added a strict TypeScript React/MUI dashboard that displays live API and AI
  service health through the Vite proxy.
- Installed the signed official Ollama macOS app (0.40.19) and downloaded
  `qwen3:8b` (Q4_K_M, 5.2 GB) and `nomic-embed-text:latest` (274 MB).
- Added environment examples, ignore rules, setup instructions, and architecture
  decisions. No real applicant data or secrets were added.

### Verification

- PostgreSQL container reached healthy state.
- Goose migration applied; `SELECT 1` succeeded and pgvector reported version
  0.8.0.
- Go: `go test ./...` and `go vet ./...` passed.
- Python 3.14.5: `ruff check .` and `python -m pytest` passed (4 tests).
- Frontend: `npm run lint`, `npm test -- --run`, and `npm run build` passed.
- Frontend `npm audit` reported zero vulnerabilities.
- Live Go `/healthz` and `/readyz` returned 200; Python `/healthz` and `/readyz`
  returned 200 with both configured Ollama model tags available.
- Local `qwen3:8b` generation returned the expected smoke-test response.
- Local `nomic-embed-text` produced a 768-dimensional embedding; pgvector is
  enabled, but production vector columns should use the verified dimension.
- Opened the dashboard against the live services and confirmed it shows the
  database, Go API, and AI service ready without fabricated job data.

### Not verified / next

- The `code` command is not available in PATH; it is not needed to build or run
  the dashboard.

## Phase 2 — Discovery MVP

Status: implementation in progress; the full acceptance gate is not yet met.

### Implemented

- Added Goose migration `002_discovery.sql` for companies, public job-board
  sources, and normalized job listings, with uniqueness and validation
  constraints.
- Added Greenhouse, Lever, and Ashby public-board adapters with normalized
  fields, bounded requests, pagination limits, and same-host-only redirects.
- Added company/source/job REST routes, manual source refresh, and safe
  user-provided job-link import. Importing a link stores the supplied details;
  it does not fetch the linked site.
- Added a server-paginated discovery dashboard with source setup, refresh
  controls, manual links, search, job details, loading/error states, and live
  service readiness indicators.
- Added API contract documentation in `docs/api.md`.

### Verification

- Applied migration 002 to the local PostgreSQL database; the companies,
  job_sources, and jobs tables are present.
- Go: `gofmt`, `go test ./...`, and `go vet ./...` passed.
- Frontend: `npm run lint`, `npm test -- --run` (2 tests), `npm run build`, and
  `npm audit --registry=https://registry.npmjs.org` passed; audit reported zero
  vulnerabilities. Vite reports a large JavaScript chunk because the dashboard
  includes MUI X DataGrid.
- Live local smoke tests passed for API health/readiness and the companies,
  sources, jobs, company creation, source creation, and manual-link import/list
  routes. Synthetic records were removed afterward; the three discovery
  tables are empty.
- Provider tests use mocked responses. No live job-board request was made.

### Not verified / next

- A live refresh against a user-approved public test board has not been run;
  therefore end-to-end live provider behavior and repeat-refresh deduplication
  remain unverified.
- Lever currently uses its global API host; regional host selection has not
  been implemented.
- Refresh is synchronous, not scheduled. Source enable/disable management and
  broader discovery features remain future work.
