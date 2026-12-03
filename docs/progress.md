# Progress

## Phase 1 — Foundation

Status: foundation implemented and verified. AI generation and embeddings are
pending local Ollama installation/model availability; no model download was
started.

### Environment inspected

- Apple Silicon Mac, ARM64, 24 GiB RAM; 64 GiB free disk at inspection.
- Go 1.24.1, Node 26.0.0, npm 11.12.1, Python 3.14.5, Docker 27.4.0, Compose
  2.31.0.
- Docker daemon is running. Ollama and the VS Code `code` CLI are absent.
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
- Live Go `/healthz` and `/readyz` returned 200. Python `/healthz` returned 200;
  `/readyz` returned 503 because Ollama is not installed, as expected.
- Opened the dashboard against the live services and confirmed it shows the
  database ready and Ollama unavailable without fabricated job data.

### Not verified / next

- Ollama installation, model downloads, generation, and embedding dimensions
  remain unverified and require explicit approval.
- The `code` command is not available in PATH; it is not needed to build or run
  the dashboard.
- Phase 2 discovery has not started. Proceed only after reviewing the Phase 1
  acceptance gate.
