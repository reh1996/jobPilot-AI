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

### Bounded pagination and additional role searches

- User approved editable five-page caps, four manual-only Germany searches
  (Backend Engineer, Full Stack Engineer, Frontend Engineer, Golang Developer),
  and one live Golang refresh with at most five provider requests.
- Migration 006 is applied locally. Existing Software Engineer search remains
  at one page; the four new searches use five pages and remain manual-only.
- Added sequential per-page budgeting, early termination, within-refresh
  ID/URL deduplication, and repeated-page detection. Whole pages are validated
  before acceptance. Valid earlier pages survive later-page errors in a
  lease-checked transaction marked `partial`, with an error HTTP response and
  refreshed dashboard data, not a successful full-refresh fallback.
- Added editable page caps and role presets to the real dashboard. Browser
  verified the existing one-page cap, four five-page caps, manual-only controls,
  the new-search five-page default, role options, and 1,030 displayed listings.
- The single authorized Golang refresh returned HTTP 200, five pages, and
  100 unique listings within the refresh. Eight already existed from the
  Software Engineer query, so 92 new records were added without duplicates.
  PostgreSQL now contains 1,030 jobs total, including 112 unique Jooble jobs
  all labeled snippets. The request budget advanced exactly from 3 to 8.
- Among the 92 new records, Jooble reported 26 StepStone origins
  (`stepstone.de`: 14; `stepstone.de.lowpaidjobs`: 12), 47 `experteer.it`
  origins, and other providers. These are Jooble-reported provenance values,
  not verified upstream permissions or complete portal coverage. No portal
  links were automatically fetched.
- Backend, Full Stack, and Frontend searches were saved but not refreshed.
  No additional provider requests or application submissions were made.
- `go test ./...` with `TEST_DATABASE_URL` and `go vet ./...` passed.
  New mock/integration cases cover page caps, overlap, early stop, quota
  exhaustion, malformed/invalid/repeated later pages, cancellation, durable
  partial status, and recovery. Frontend lint, six tests, and build passed;
  the existing bundle-size warning remains.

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
- Provider unit tests use mocked responses.
- With user approval, fetched Stripe's public Greenhouse board twice on
  2026-12-03. Each refresh returned 758 jobs; PostgreSQL retained 758 rows with
  758 unique external IDs and canonical URLs. Job IDs and first-seen timestamps
  remained unchanged; last-seen timestamps advanced on the second refresh.
- The live response exposed entity-escaped HTML in Greenhouse descriptions.
  Fixed plain-text normalization and added a regression test; the second
  refresh updated existing descriptions without leaving HTML markup.
- Go `go test ./...` and `go vet ./...` passed after the normalization fix.
- The dashboard displayed the persisted listings with API, database, and AI
  readiness indicators ready. Real Stripe listings remain in the local database;
  this is a global company board, not a Germany-only or eligibility-filtered feed.
- Browser validation confirmed that searching for Berlin returned 7 listings
  and opening job details displayed plain-text requirements and original links.

### Scheduled discovery increment (2026-12-03)

- User approved six-hour automatic refreshes for enabled public sources and
  importing up to three additional public boards.
- Applied migration 003 for persisted intervals, next-run timestamps,
  token-bound leases, and failure counters. Added dashboard pause/resume,
  manual-only/interval controls, next-run display, and one-minute data polling.
- Added a Go scheduler with atomic refresh claims, 90-second work deadlines,
  two-minute crash-recovery leases, and bounded retry backoff. Manual refreshes
  use the same leases. Missing jobs expire only after a successful complete
  snapshot; malformed provider responses are rejected.
- Added real N26 (27 jobs), Contentful (48 jobs), and n8n (85 jobs) boards.
  Each was refreshed twice without additional rows or duplicate identities.
  Together with Stripe, 918 real jobs are stored. These are global company
  listings, not an eligibility-filtered set.
- Verified a real scheduled N26 refresh by making that source due once; the
  worker fetched it and persisted its next run six hours later.
- Verified pause/resume through the live API: paused refresh returned 400;
  resume restored the six-hour schedule. Browser displayed all four sources,
  schedules, and persisted jobs with API/database/AI ready.
- Go tests and vet passed, including isolated PostgreSQL tests for pause,
  manual-only mode, overlap protection, one/five-minute retry timing, bounded
  failures, stale-token rejection, expired-lease recovery, deduplication,
  safe expiration, and reactivation. Synthetic schemas were removed by tests.
- Frontend lint, three tests, and production build passed. The existing large
  bundle warning remains.

### Aggregator evaluation (2026-12-03)

Goal: broaden Germany-wide discovery, rather than relying solely on individually
configured company boards. At evaluation time, no aggregator integration or
authenticated API call had been implemented or tested.

- Jooble's official [connection guide](https://help.jooble.org/en/support/solutions/articles/60000922689-how-to-connect-to-the-jooble-rest-api)
  confirms country-specific keys. A key from the US domain does not grant
  Germany access; German registration is at
  <https://de.jooble.org/api/about>.
- Jooble's official [REST API documentation](https://help.jooble.org/en/support/solutions/articles/60001448238)
  states a free limit of 100 requests per day per country-specific key,
  resetting at midnight UTC. It documents pagination, keyword/location queries,
  a source field, Jooble job links, and brief description snippets. The earlier
  screenshot's approximately 500-request claim is not supported by these docs.
- German Jooble registration returned HTTP 403 to the documentation fetch tool.
  The API Terms of Use and exact regional account setup remain unverified;
  do not bypass this restriction or assume permission for storage, automated
  enrichment, or republication.
- Adzuna's [official OpenAPI schema](https://developer.adzuna.com/swagger/spec/test2.json)
  includes Germany (`de`) and keyword/location/pagination search parameters.
  It requires an application ID and key.
- Adzuna's [API terms](https://developer.adzuna.com/docs/terms_of_service)
  list personal job search as a permitted use and describe free keys as an
  evaluation tier. Account plans determine quotas; no fixed quota or indefinite
  zero-cost operation has been verified. Commercial/organizational use has
  additional trial/licensing conditions, and published data has attribution
  obligations. The terms also restrict contacting third-party content providers;
  do not automatically follow listing links to obtain full text without clarifying
  the applicable permission.
- Adzuna's [search documentation](https://developer.adzuna.com/docs/search)
  explicitly says only a description snippet is supplied. Neither provider
  guarantees the requested StepStone/Indeed/LinkedIn/XING/Glassdoor coverage
  in the documentation inspected; actual source coverage needs an authorized
  Germany search test.
- Recommended candidate for the next proof of concept: Jooble Germany, subject
  to review of its API terms and obtaining a German key. Keep secrets local and
  out of chat/version control. All search pages and retries must count toward
  a persistent daily request budget. Imported snippets must be labeled incomplete;
  full descriptions from approved sources or user input are needed before
  relying on them for eligibility checks or tailored applications.

During this evaluation, no account was registered or credentials transmitted,
and no paid service was enabled. This was documentation research only, so no code
tests were run for this evaluation.

### Jooble Germany implementation and live proof of concept

- User obtained a German key, confirmed the API terms permit local job-search
  use, and authorized a live search plus one further verification request after
  a normalization failure. The key was saved by the user in an owner-only,
  gitignored file; the assistant did not read or display its contents.
- Added migrations 004/005 for search parameters, snippet/provenance metadata,
  provider-wide Jooble IDs, explicitly unknown employers, and a persisted UTC
  daily request budget. Both migrations are applied locally.
- Added a German Jooble POST adapter, sanitized network/status errors, bounded
  responses, redirect rejection, and a 100-request daily budget shared across
  all local searches/processes. Failed calls count; provider 429 responses block
  subsequent calls until midnight UTC.
- Added local environment/key-file configuration, a dashboard search dialog,
  manual-only defaults, snippet badges/warnings, and provider-origin display.
  No credential is entered in dashboard forms or returned by an API.
- First assistant live request received job data but normalization rejected
  its ID/employer assumptions; the original offending record was not retained.
  Removed the invalid positive-ID assumption and added tests; unknown employers
  are also supported without fabricating records.
- The next authorized assistant live search returned HTTP 200 and stored
  20 unique Jooble jobs, all marked as snippets. Eight IDs were negative.
  Provider-reported origins were `xing.com` (18), `xing.de.InstantApply` (1),
  and `jobspreader.de` (1); this is a first-page sample, not a claim about
  complete portal coverage. No employer was missing in that sample.
- PostgreSQL showed 938 jobs total and a local Jooble budget counter of 3
  at verification (the counter includes all local requests, not just assistant
  tests). The Jooble search remains manual-only, with no active lease.
- Go tests and vet passed, including isolated PostgreSQL tests for the daily
  cap, previous-day separation, provider blocking, cross-query deduplication,
  non-expiration of ranked search omissions, and unknown employers.
- Frontend lint, five tests, and production build passed. Existing bundle-size
  warning remains. Browser displayed the real Jooble results with snippet badges,
  manual-only source controls, and a detail warning to obtain full requirements
  before matching/tailoring. Jooble details expose only the discovery link,
  not a claimed verified employer application URL.

### Local alert import (2026-12-04)

- Implemented the approved hybrid-discovery increment: pasted-text or `.eml`
  preview, unverified HTTPS candidates, explicit individual review, and saving
  only user-entered title/employer/requirements with email-alert provenance.
- Added a bounded deterministic Go MIME/HTML/charset parser and raw-body preview
  API. No mailbox access, linked-page requests, AI calls, or automatic storage
  of raw emails, sender/recipient headers, or attachments.
- Applied migration 007 locally and restarted the Go API. Added duplicate-safe
  alert persistence, exact canonical-URL lookup across existing sources, and
  explicit 409 `duplicate_job` responses without replacing reviewed details.
  Existing ordinary manual updates are preserved; universal cross-provider/
  tracking-link deduplication is not claimed.
- Executed `TEST_DATABASE_URL=... go test ./...` and `go vet ./...` successfully,
  including isolated PostgreSQL regression tests, MIME/encoding/attachment
  cases, exact input/link limits, URL/NUL validation, and duplicate preservation.
- Executed frontend alert/App tests (nine passed), `npm run lint`, and
  `npm run build` successfully. The existing approximately 942 kB JavaScript
  bundle-size warning remains.
- Actual browser/local API smoke checks used fictional content only: pasted
  preview left active-job counts unchanged; synthetic `.eml` bytes arrived as
  `message/rfc822`; review fields were initially blank except the selected URL.
  Explicit save returned 201 with `email_alert` provenance and only reviewed
  fields. Raw recipient/sender/footer content was absent from the saved payload.
- Live duplicate save returned 409, preserved the original title/description,
  and created no duplicate employer. Actual details displayed the unverified
  alert warning and no claimed verified application-page link.
- Removed the exact synthetic job and its newly created, unused company/source.
  Restored 1,038 retained jobs (1,028 active), 89 companies, and nine sources.
  Existing approved ATS schedules remained active; no Jooble refresh was made.
  The persisted Jooble budget remained eight requests for 2026-12-03, with no
  new budget row. Go readiness passed.
- Mailbox integration, another verified API source, approved full-description
  acquisition, and matching/tailoring remain separate future work.

### Discovery filters (2026-12-04)

- User selected local-only discovery filtering. Added independently validated
  title/location text, source type, workplace, and description-type API filters;
  preserved the existing broad search and unfiltered active-listing behavior.
- Rows and totals share the same parameterized SQL predicates. Text matching
  is case-insensitive and literal, including `%`, `_`, and backslashes. Unknown
  locations/arrangements are not silently interpreted as eligible/ineligible.
- Added accessible responsive dashboard controls, displayed all-option defaults,
  debounced criteria changes, page-zero reset, clear filters, and filtered empty/
  error/retry states. Failed requests hide stale rows; aborted responses cannot
  replace current results. No database migration or dependency change.
- Executed targeted discovery/HTTP/PostgreSQL tests, `go vet ./...`, and final
  `TEST_DATABASE_URL=... go test ./...` successfully. Tests cover combined
  predicates, matching totals across pages, literal metacharacters, unknowns,
  empty arrays, UTF-8/NUL/200-byte validation, and existing persistence behavior.
- Frontend tests (11 passed), lint, and production build passed. Existing bundle
  warning remains (approximately 945 kB JavaScript).
- Actual browser verified 112 stored Jooble listings, a second page with offset
  25, then combined Engineer/Germany/Ashby/remote/full filters returning nine
  listings with offset zero. Every returned row satisfied the selected filters.
  An unmatched title produced the filtered empty state; clearing restored 1,028
  active listings and displayed all-option defaults. Invalid source filtering
  returned HTTP 400 explicitly.
- No live provider refresh or application action was performed. Location text
  and description type remain discovery aids, not authoritative match scores
  or verified requirements. Persistent run history and the remaining Phase 2
  acceptance work are still open.

### Refresh run history (2026-12-04)

- Added migration 008 `source_refresh_runs` (applied locally) and recorded one
  run per refresh: the lease UUID is the run ID, created atomically with the
  lease and finalized by the success, partial, and failure paths. Stale leases
  cannot finalize newer runs; abandoned runs are reported as `interrupted` at
  read time once the lease window passes, without storing invented outcomes.
- Added `GET /api/v1/sources/{id}/runs` (limit 1–50, newest first, 404 for
  unknown sources) and a per-source **History** dialog showing trigger, status,
  listings persisted, duration, errors, loading/empty/error/retry states, and
  an explicit note that pre-feature runs were not recorded. Retention keeps the
  most recent 100 runs per source.
- Executed `TEST_DATABASE_URL=... go test ./...` and `go vet ./...` successfully,
  including a PostgreSQL lifecycle test covering running/refreshed/failed/
  scheduled/partial runs, stale-lease isolation, interrupted detection without
  stored mutation, newest-first limits, and retention pruning.
- Frontend tests (14 passed), lint, and production build passed. Existing
  bundle-size warning remains (approximately 947 kB JavaScript).
- Real browser verification: one manual Contentful Greenhouse refresh (an
  already-approved public board) fetched 48 listings with no new duplicates;
  its History dialog showed the matching recorded run (`refreshed · manual ·
  48 listings`). A never-refreshed Jooble search showed the empty history state
  without any provider request. Totals remained 1,038 jobs (1,028 active) and
  the Jooble budget stayed at 8 requests for 2026-12-03. Unknown sources
  returned 404 and out-of-range limits returned 400 against the live API.
- The scheduled trigger path is verified by the PostgreSQL lifecycle test; the
  next 6-hourly automatic refresh will appear in history as `scheduled`.

### Not verified / next

- Greenhouse live refresh and repeat-refresh deduplication are verified for
  Stripe, N26, and Contentful; Ashby is verified for n8n. Lever live refresh
  remains unverified (the candidate Adjust board returned 404 and was not imported).
- Lever currently uses its global API host; regional host selection has not
  been implemented.
- Manual refresh is still synchronous. Advanced filtering and large-scale
  company management remain future work. Run history is per-source; a
  cross-source agents overview page remains future work.
- Jooble fetches only a bounded prefix (at most five pages); exhaustive
  pagination and resume are not implemented. Broader portal coverage and
  approved full-description acquisition remain future work.
- Keyword queries return broad matches, including SAP/C# and other roles in
  the Golang sample. Discovery results are not verified applicant matches.
  Full requirements and verified applicant facts are needed before
  authoritative filtering/scoring or tailored applications.
- Complete the remaining Phase 2 acceptance work before beginning Phase 3;
  verification of one provider does not close the full Phase 2 gate.
