# JobPilot AI

JobPilot AI is a local-first assistant for discovering relevant jobs, preparing
grounded application materials, and tracking application outcomes. The initial
release is being built in small phases; see
[`docs/progress.md`](docs/progress.md) for current scope and verification.

## Phase 1: local foundation

### Prerequisites

- macOS on Apple Silicon or another supported Docker host
- Docker Desktop with Docker Compose
- Go 1.24 or newer
- Node.js supported by Vite (Node 20.19+ or 22.12+)
- Python 3.12 preferred; Phase 1 is also tested with the installed Python if
  its dependencies support it
- Goose migration CLI (run via `go run`, so no global install is needed)
- Ollama app and the configured local models for AI readiness and inference

Ollama is optional for starting the services. Install the official
[macOS app](https://ollama.com/download/mac), launch it, and download the
configured models:

```sh
open -a Ollama
OLLAMA=/Applications/Ollama.app/Contents/Resources/ollama
"$OLLAMA" pull qwen3:8b
"$OLLAMA" pull nomic-embed-text
```

The app's Ollama CLI can be used as `ollama` instead if it is on your `PATH`.
No model downloads happen automatically.

### Start

From the repository root:

```sh
docker compose up -d db
cd backend
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 \
  -dir ../database/migrations postgres \
  'postgres://jobpilot:jobpilot@127.0.0.1:5432/jobpilot?sslmode=disable' up
go run ./cmd/api
```

In another terminal:

```sh
cd ai-service
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements.txt
uvicorn app.main:app --host 127.0.0.1 --port 8000
```

In another terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open <http://127.0.0.1:5173>. The dashboard queries the Go and Python services
through the Vite development proxy. PostgreSQL is bound to localhost on port
5432; the APIs use ports 8080 and 8000.

### Checks

```sh
(cd backend && go test ./... && go vet ./...)
(cd ai-service && .venv/bin/ruff check . && .venv/bin/python -m pytest)
(cd frontend && npm run lint && npm test -- --run && npm run build)
```

Database readiness:

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
curl -i http://127.0.0.1:8000/healthz
curl -i http://127.0.0.1:8000/readyz
```

`/healthz` reports whether a service is running. `/readyz` also checks its
required dependencies; Python readiness requires the configured Ollama chat
and embedding models. AI readiness reports the installed model tags; it does
not itself run inference.

Local model smoke tests:

```sh
curl http://127.0.0.1:11434/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"model":"qwen3:8b","messages":[{"role":"user","content":"Say hello."}],"stream":false}'
curl http://127.0.0.1:11434/api/embed \
  -H 'Content-Type: application/json' \
  -d '{"model":"nomic-embed-text","input":"Synthetic embedding check."}'
```

### Stop

Stop the API and frontend processes with Ctrl-C, then stop PostgreSQL:

```sh
docker compose stop db
```

The named database volume is retained. Do not remove it to troubleshoot unless
you explicitly intend to delete local database data.

## Project boundaries

The Go API owns application records and state. Python provides AI and document
workflows. The browser never connects directly to PostgreSQL. Personal data,
generated documents, and browser state must remain local by default. Application
submission requires explicit user approval; automated application submission
is not part of Phase 1.

## Phase 2: discover jobs

The dashboard supports user-triggered refreshes from public Greenhouse, Lever,
and Ashby job boards, and can save job details that the user provides for a
link from another site. Refreshing a configured board sends a request to that
provider's public API. Saving a manual link does not fetch or scrape the linked
page.

LinkedIn, Indeed, StepStone, and XING scraping/automation are not implemented.
Use user-provided links or alerts for those services. The Bundesagentur für
Arbeit API is deferred until its official access and reuse terms are verified.

Start the services as described above, then:

1. In the dashboard, select **Add company**.
2. Select **Connect public board** and provide its board identifier (not the
   full board URL).
3. Select **Refresh** on that source to fetch current listings.
4. For unsupported sources, select **Save job link** and enter the job details
   yourself.

See [`docs/api.md`](docs/api.md) for the current API endpoints and payloads.
No live provider refresh is run automatically.

See [`.github/copilot-instructions.md`](.github/copilot-instructions.md) for the
full product specification and phase acceptance criteria.
