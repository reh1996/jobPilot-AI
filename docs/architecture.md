# Architecture

Phase 1 establishes the local service boundaries; it does not yet implement job
discovery or applicant workflows.

```text
React dashboard (5173)
  ├─ /api/* → Go REST API (8080) → PostgreSQL + pgvector (5432)
  └─ /ai/*  → Python FastAPI service (8000) → Ollama (11434, optional)
```

- The Go API owns application records, state transitions, and persistence. It
  uses chi for routing and sqlx with pgx for PostgreSQL.
- The Python service owns future inference, retrieval, generation, and browser
  workflows. It does not write domain records in this phase.
- The browser talks only to the API services. Vite proxies local development
  requests; PostgreSQL is never exposed to the browser.
- PostgreSQL and Ollama bind to localhost. PostgreSQL data is kept in a named
  Docker volume.
- Each service exposes `/healthz` for process health and `/readyz` for required
  dependencies. Python readiness requires Ollama and both configured model
  tags; it does not download models.

Schema changes use Goose SQL migrations under `database/migrations/`. The
initial migration enables pgvector.
