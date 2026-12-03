# Decisions

## 2026-12-03: Keep the initial foundation local

PostgreSQL is the only container in Phase 1. Go, Python, React, and Ollama run
natively for local debugging. Service listeners default to loopback addresses,
and the frontend uses a Vite proxy rather than broad CORS access.

## 2026-12-03: Go owns application data

Go is the sole owner of domain records and state transitions. Python reports
structured AI results and does not connect directly to PostgreSQL in this
phase.

## 2026-12-03: Report model readiness honestly

The Python process can be healthy while AI readiness is not. `/readyz` checks
Ollama reachability and the configured chat and embedding model tags; it returns
503 with the missing dependency detail instead of treating a missing model as
ready or downloading one automatically.

## 2026-12-03: Use versioned SQL migrations

Goose is the migration tool. Migrations are kept outside the application
startup path so API startup does not silently alter the schema.

## 2026-12-03: Use the installed Python runtime for the first slice

Python 3.12 remains the preferred project runtime, but this foundation was
installed and tested in an isolated virtual environment on the available
Python 3.14.5. No system Python or Homebrew changes were made.

## 2026-12-03: Verify local inference before defining vector columns

The official Ollama macOS app is installed locally. Smoke tests confirmed
`qwen3:8b` generation and `nomic-embed-text` embeddings. The observed embedding
length is 768; future pgvector column dimensions must use this measured value.

## 2026-12-03: Prefer public ATS feeds and user-provided links

The first discovery providers are the public Greenhouse, Lever, and Ashby job
board APIs. Refreshes are user-triggered; provider pages are not scraped.
Links from LinkedIn, Indeed, StepStone, XING, or other unsupported sites can be
saved with details supplied by the user, without fetching those pages.

The Bundesagentur für Arbeit API remains deferred until its official API
documentation, access conditions, and reuse terms are verified. No paid
scraping/proxy service is part of the design.
