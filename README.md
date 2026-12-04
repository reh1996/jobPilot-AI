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

The dashboard supports scheduled and user-triggered refreshes from public Greenhouse, Lever,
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
Enabled public company boards default to automatic refresh every six hours while the
Go API is running. Each source card lets you change the interval, select
**Manual only**, or **Pause**/**Resume**. Pausing stops new requests but does
not cancel an in-flight refresh or delete jobs. The dashboard reloads source
and job data once per minute.

Schedules and short-lived worker leases are stored in PostgreSQL, so overdue
refreshes recover after API restarts. Failed fetches do not expire jobs; only a
successful complete board snapshot can mark missing jobs expired.

### Refresh run history

Each refresh attempt is recorded when its lease is acquired and finalized with
its outcome. Select **History** on a source card to see up to the 20 most
recent runs: start time, manual or scheduled trigger, status (`running`,
`refreshed`, `partial`, `failed`), listings persisted, duration, and the error
message for failures. A run still marked running after its lease window is
reported as **interrupted** — the API most likely stopped mid-run. Only the
most recent 100 runs per source are retained. Runs made before this feature
existed were not recorded, and viewing history never contacts providers.

Optional database tests use a temporary isolated schema and synthetic records:

```sh
cd backend
TEST_DATABASE_URL='postgres://jobpilot:jobpilot@127.0.0.1:5432/jobpilot?sslmode=disable' \
  go test ./internal/repositories
```

This command does not contact public job providers. Without `TEST_DATABASE_URL`,
the PostgreSQL integration test is skipped.

### Filter saved listings

The dashboard provides **Title contains**, **Location contains**, **Source
type**, **Work arrangement**, and **Description type** controls alongside the
existing title/company/location search. Filters combine with AND and run on the
Go API, with matching server-side totals and pagination. Changes reset to the
first page; **Clear filters** restores all active listings.

Text filters are case-insensitive literal substring matches, not wildcard or
semantic searches. Location searches only the stored text: `Germany` does not
automatically include `Deutschland`, missing locations, or every Europe-wide
remote vacancy. This is not a country/eligibility determination. Unknown work
arrangements remain available under **Unknown** and are included by default.
**Full text (provider)** describes source metadata, not verified requirements.
Filters read existing records only; they do not refresh sources or consume
provider requests. Filters are session-local and reset on page reload.

### Jooble Germany searches

Obtain a Germany-specific API key from <https://de.jooble.org/api/about> and
review its API terms before enabling requests. Keep the key out of chat, Git,
and shell command arguments. The recommended local credential file is
`private-data/jooble-api-key` (gitignored). Save only the key in that file using
your editor, then restrict its permissions:

```sh
chmod 600 private-data/jooble-api-key
cd backend
JOOBLE_API_KEY_FILE=../private-data/jooble-api-key go run ./cmd/api
```

The API reads the file at startup. Restart it after replacing the key.
`JOOBLE_API_KEY` is also supported as an environment variable, but do not
configure both options. Environment examples are not loaded automatically.

In the dashboard, choose **Add Jooble search**, select a role preset or enter
custom keywords, edit location and **Pages per refresh**, and save.
New searches are **manual-only**; saving does not contact Jooble.
The form defaults to five pages as approved by the user; existing searches and
API creations that omit `max_pages` retain one-page limits. Source cards let you
edit the cap from one to five pages without making provider requests.

**Refresh** requests pages sequentially, starting at page 1, with at most
20 listings per page. It stops at the cap, a short/empty last page, the reported
total, or an error. Duplicate IDs/URLs are removed within a refresh; repeating
an entire page stops pagination with an explicit error. This bounded prefix is
not exhaustive discovery or guaranteed coverage of all German portals.

The local PostgreSQL budget permits at most 100 Jooble requests per UTC day
across all searches and API processes. Failed requests count too. A provider
429 blocks further calls until midnight UTC. Requests made outside JobPilot
are not visible to this local counter.

If a later page fails, valid earlier pages are saved atomically with a
**partial** source status and error details. The API returns an error (429 for
quota failures, otherwise 502), not a successful full refresh. The dashboard
reloads retained listings and shows the error. Scheduled retries, if explicitly
enabled, restart at page 1 and count toward the same budget; mid-refresh resume
is not implemented.

Jooble results are marked **Snippet only**. Provider-reported origins and raw
salary text are preserved; unknown employers stay unknown. Full descriptions,
language/eligibility checks, and employer application URLs must be verified
before matching, tailoring, or application submission. Jooble search pages do
not expire jobs merely because they disappear from a ranked result page.

### Local job-alert import

Choose **Import alert**, paste alert text or select an `.eml` file (up to
1 MiB), then choose **Preview alert**. Preview runs locally in the Go API:
no mailbox access, AI calls, image loading, or requests to extracted links.
MIME encodings and readable HTML/plain-text parts are supported; attachments
are ignored. Raw emails, sender/recipient headers, and attachments are not
automatically stored.

The preview shows readable text and unverified HTTPS candidates, not certified
vacancies. Tracking redirects are not resolved, and account/unsubscribe links
are omitted where recognizable. Choose **Review link**, verify its destination,
and enter the title, employer, and only that listing's requirements yourself.
No email text is automatically copied into the job form. Only explicitly saved
individual details are persisted, with `import_method: "email_alert"`.

An existing exact normalized URL returns a duplicate error without overwriting
reviewed details. Different tracking URLs may still refer to the same vacancy;
this is not universal cross-provider deduplication. Alert imports remain
incomplete/unverified until full requirements and the destination are confirmed.
Closing the preview clears its temporary content. Mailbox integration and
another API provider are separate future increments.

See [`.github/copilot-instructions.md`](.github/copilot-instructions.md) for the
full product specification and phase acceptance criteria.
