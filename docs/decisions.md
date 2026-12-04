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
board APIs. Provider pages are not scraped.
Links from LinkedIn, Indeed, StepStone, XING, or other unsupported sites can be
saved with details supplied by the user, without fetching those pages.

The Bundesagentur für Arbeit API remains deferred until its official API
documentation, access conditions, and reuse terms are verified. No paid
scraping/proxy service is part of the design.

## 2026-12-03: Schedule discovery using source records in PostgreSQL

The user approved automatic listing refreshes every six hours for enabled public
sources. This default lives in the migration and can be changed per source in
the dashboard; zero means manual-only. Pausing prevents new refreshes but does
not cancel an already-running request or remove stored jobs.

Source records act as a small durable discovery work queue, without Redis or an
additional service. Go polls due records once per minute while the API is running.
An atomic, token-bound two-minute lease protects both manual and scheduled
refreshes; each refresh is limited to 90 seconds. Expired leases are reclaimable,
and stale workers cannot commit results or overwrite a newer lease's status.
Schedules persist across restarts; overdue work resumes when the API starts.

Failures retain existing jobs. The first two consecutive failures schedule
retries after one and five minutes; after the third failure, attempts return to
the configured interval until a success resets the counter. Successful complete
board snapshots expire missing jobs and reactivate reappearing ones with their
original IDs. Missing/null provider arrays are errors, not empty snapshots.
Full run history and the broader application work queue remain later work.

## 2026-12-03: Use German Jooble access for an opt-in search proof of concept

The applicant confirmed review of the German API terms and authorized live
tests. The Go API reads credentials from the environment or an owner-only,
gitignored local file; credentials never pass through dashboard forms or REST
responses. Requests use the German endpoint and reject redirects. Errors are
sanitized because net/http can include a key-bearing URL in transport errors.

New searches start manual-only, unlike the previously approved six-hour
company-board defaults. A refresh fetches one page of at most 20 results, with
an atomic PostgreSQL budget of 100 requests per UTC day shared across all local
searches/processes. Reservations happen before HTTP and are not refunded on
failures. Provider 429 responses block further calls until midnight UTC.
External uses of the key cannot be measured by JobPilot.

Jooble identifiers are signed integers, not necessarily positive. Jobs are
deduplicated by their Jooble identifier across saved queries; the original
discovery source is retained. Jooble snippets are explicitly incomplete,
provider-reported origins are retained without claiming verified portal
coverage, and raw salary text is not interpreted as a verified annual salary.
Missing employer names remain null, not invented company records. Ranked
search pages cannot establish expiration, so absent results are not expired.
No automatic retrieval of full descriptions or application submission is
enabled by this integration.

## 2026-12-03: Bound Jooble pagination and retain explicitly partial results

The user selected five-page caps and four additional manual-only Germany
searches: Backend Engineer, Full Stack Engineer, Frontend Engineer, and Golang
Developer. The dashboard form defaults to five pages, with editable caps from
one to five. Existing sources and API creations that omit the cap retain the
original one-page behavior.

Pages are fetched sequentially, with a separate durable budget reservation per
request. Stop on a short/empty page, the reported total, the configured cap, or
an error. Normalize and validate an entire page before accepting it, deduplicate
IDs/canonical URLs across pages, and reject fully repeated nonempty pages.
The official [Jooble API documentation](https://help.jooble.org/en/support/solutions/articles/60001448238)
defines `page` and `ResultOnPage` request parameters and `totalCount`.

A later-page error must not discard valid earlier pages or claim full success.
The Go service commits the validated prefix and a `partial` source status in
one lease-checked transaction. The REST response remains an error with explicit
saved counts; the dashboard reloads retained data and shows failure details.
Use a bounded cancellation-independent save context when the fetch deadline
has expired. Partial results never establish job expiration.

Existing bounded retry rules apply to partial failures; quota failures wait
until midnight UTC. Retries restart from page 1 rather than resuming a failed
page. Full run history/resume and exhaustive pagination are deferred.

## 2026-12-04: Import local alerts with preview and individual review

The user approved `.eml` or pasted-text import, preview-first link selection,
manual review of title/employer/requirements, no automatic raw-email/header/
attachment storage, and duplicate rejection without replacing reviewed details.
Mailbox access and another API provider require separate increments.

Go owns a deterministic, bounded MIME/text parser and the preview endpoint.
Use pinned `golang.org/x/net v0.47.0` HTML tokenization and charset decoding
rather than regex HTML parsing or an LLM. Preview does not access the database,
follow links, load images, or invoke AI. The UI renders escaped text and keeps
preview content transient, retaining it during individual reviews and clearing
it on explicit close.

Migration 007 distinguishes provider/manual/email-alert provenance without
changing the existing manual-link source model. Alert requirements and
destinations remain unverified; do not present a claimed verified application
page or treat alert content as authoritative input for matching/tailoring.

Alert saves check exact normalized canonical URLs across existing sources and
use conflict-safe insertion for repeated manual-source alert saves. Preserve
ordinary manual-update behavior. The canonical lookup index is nonunique:
different tracking URLs, concurrent other-provider writes, and future
cross-source discoveries are not universally deduplicated. Do not introduce
global URL uniqueness or destructively merge existing records in this increment.

## 2026-12-04: Filter persisted discovery records before adding more sources

The user selected local-only discovery filtering as the next increment.
Preserve the existing broad `q` search and add independent title/location
substring filters plus source type, work arrangement, and description type.
Combine filters with AND, validate them in Go, and reuse one parameterized SQL
predicate for result rows and total counts. No schema change is needed.

Do not infer German eligibility from a location string or equate provider
`full` descriptions with verified requirements. Unknown arrangements remain
visible by default and explicitly selectable. Empty filters preserve the
existing active-listing behavior; paused sources retain their existing jobs.

The dashboard debounces criteria changes and resets server pagination to the
first page while retaining page size. Criteria are transient UI state, not
applicant preferences. Hide stale rows after a failed filtered request, provide
retry with unchanged criteria, and ignore responses from aborted requests.
Filtering neither fetches provider data nor changes job state.

## 2026-12-04: Record refresh run history with the lease as run identity

The user selected persistent run history as the next increment. Each refresh
already acquires a single-use lease UUID, so that UUID doubles as the run ID:
lease acquisition and run creation are one atomic SQL statement, and the
failure/partial/success paths finalize exactly the run they own. A stale lease
cannot finalize a newer run; its abandoned row stays unfinished and is
reported as `interrupted` once the lease window passes. `interrupted` is
computed at read time, never stored, so history does not claim outcomes that
were not observed.

Runs record the trigger (manual/scheduled), timestamps, persisted listing
count, and the stored failure message. History is bounded to the most recent
100 runs per source, pruned best effort at lease time. Reading history makes
no provider requests, and runs before the feature existed are explicitly not
backfilled or invented. Mid-run resume and cross-source aggregate dashboards
remain future work.
