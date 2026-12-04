# Discovery API

The Go API owns discovery records. The local development server listens on
`127.0.0.1:8080`; the Vite development server proxies API requests. This MVP
does not expose the database to the browser or enable remote access/authentication.

All request bodies are JSON. Errors use:

```json
{
  "code": "invalid_input",
  "message": "A concise error description."
}
```

## Health

- `GET /healthz` — process health.
- `GET /readyz` — readiness; returns 503 when PostgreSQL is unavailable.

## Companies and sources

- `GET /api/v1/companies` — `{ "items": [...] }`.
- `POST /api/v1/companies` — create a company; returns 201.

  ```json
  { "name": "Example GmbH", "website_url": "https://example.com" }
  ```

- `PATCH /api/v1/companies/{company_id}` — replace the name and optional
  website URL.
- `DELETE /api/v1/companies/{company_id}` — delete an unused company; returns
  204. A company with job sources or jobs cannot be deleted.
- `GET /api/v1/sources` — `{ "items": [...] }`, including last refresh status.
- `POST /api/v1/sources/jooble` — create a Germany-keyed search, without
  making a provider request; returns 201. New searches start manual-only:

  ```json
  { "keywords": "Golang Developer", "location": "Germany", "max_pages": 5 }
  ```

  Both fields are required and limited to 160 characters. Responses include
  `search_keywords`, `search_location`, and `max_pages`. The optional page cap
  must be 1–5; omission retains the original one-page default. Identical saved
  searches return 409, regardless of cap.
  Refresh via `POST /api/v1/sources/{source_id}/refresh` after configuring the
  key locally. Each refresh starts at page 1 and fetches at most `max_pages`
  pages of 20 listings, reserving budget separately before each request.
  Missing credentials return 503 (`provider_not_configured`); exhausted/blocked
  daily budgets return 429 (`provider_quota`). No API returns the credential.
- `PATCH /api/v1/sources/{source_id}` — update an enabled public source's
  policy (also permits resuming a paused source):

  ```json
  { "enabled": true, "refresh_interval_hours": 6 }
  ```

  Fields may be omitted, but at least one setting is required. Jooble sources
  additionally support `{"max_pages": 3}` independently of schedule settings.
  Page caps must be 1–5 and are rejected for other source types. Changes apply
  to subsequent refreshes, not an already-running fetch.
  Hours must be 0–168; 0 disables automatic
  requests but leaves manual refresh available. Pausing disables new automatic
  and manual refreshes, not an already-running request. These settings cannot
  be applied to manual-link sources. Responses include `next_refresh_at`,
  `refresh_lease_until`, and `refresh_attempts` when applicable.
- `POST /api/v1/companies/{company_id}/sources` — connect a public board;
  returns 201.

  ```json
  { "source_type": "greenhouse", "board_id": "example" }
  ```

  `source_type` is `greenhouse`, `lever`, or `ashby`. `board_id` is the
  provider's public board token/name, not a URL.

- `POST /api/v1/sources/{source_id}/refresh` — explicitly fetch a configured
  board or Jooble search and persist normalized jobs. This is synchronous,
  bounded to 90 seconds, and may make external HTTPS requests. Company-board
  errors leave existing jobs unchanged. Jooble errors after a valid page save
  the validated prefix with `last_fetch_status: "partial"` and an error.
  Other errors update source failure status. Overlapping refreshes return
  409. A successful full company-board snapshot expires absent jobs; reappearing
  jobs retain their IDs. Jooble ranked search pages never expire absent jobs.

  Successful Jooble responses include `pages_fetched`; `jobs_fetched` counts
  unique listings within that refresh, including updates to existing jobs, not
  just new inserts. Pagination stops on short/empty pages or the reported total;
  a fully repeated nonempty page is an error. Partial refreshes return 429
  (quota) or 502 (other provider failures):

  ```json
  {
    "code": "source_partial",
    "message": "Saved 20 unique listings from 1 page, but refresh is incomplete: ...",
    "partial_result": {
      "source_id": "source UUID",
      "jobs_fetched": 20,
      "pages_fetched": 1,
      "refreshed_at": "UTC timestamp",
      "partial": true
    }
  }
  ```

  No partial data is reported as saved if the database transaction fails.

- `GET /api/v1/sources/{source_id}/runs?limit=20` — recorded refresh runs for
  one source, newest first. `limit` must be 1–50 (default 20); an unknown
  source returns 404. Viewing history performs no provider requests. Response:

  ```json
  {
    "items": [{
      "id": "run UUID",
      "source_id": "source UUID",
      "triggered_by": "manual",
      "started_at": "timestamp",
      "finished_at": "timestamp",
      "status": "refreshed",
      "jobs_fetched": 48,
      "error": "present for failed and partial runs"
    }]
  }
  ```

  `triggered_by` is `manual` or `scheduled`. Stored statuses are `running`,
  `refreshed`, `partial`, and `failed`; `finished_at`, `jobs_fetched`, and
  `error` are absent while a run is in progress. A run still stored as
  `running` after its lease window is reported as `interrupted` (computed, not
  stored) — typically the API stopped mid-run. `jobs_fetched` counts listings
  persisted by that run (0 for failures). A run abandoned to a newer lease
  keeps its unfinished row and later reports `interrupted`. Each refresh
  records exactly one run when its lease is acquired; only the most recent 100
  runs per source are retained, and runs before this feature existed were not
  recorded.

## Jobs

- `GET /api/v1/jobs?limit=25&offset=0&q=backend` — active jobs with
  server-side pagination and optional filters. `limit` must be 1–100 and
  `offset` 0–10,000. Each filter takes one value; omitted/empty values impose
  no restriction:

  | Parameter | Behavior |
  | --- | --- |
  | `q` | Literal substring in title, company, or location |
  | `title` | Literal substring in title only |
  | `location` | Literal substring in stored location text only |
  | `source_type` | `greenhouse`, `lever`, `ashby`, `jooble`, `manual_link` |
  | `workplace_type` | `remote`, `hybrid`, `onsite`, `unknown` |
  | `description_kind` | `full`, `snippet`, `user_provided` |

  Filters combine with AND. Text matching is case-insensitive; `%`, `_`, and
  backslashes are literal, not SQL wildcards. Values are trimmed and must be
  valid UTF-8, at most 200 bytes, without NUL characters. Unsupported choices
  or invalid values return 400 `invalid_input`. Location filtering does not
  infer country aliases or eligibility; missing locations are included unless
  a nonempty location filter excludes them. Unknown workplace values are
  included by default and can be selected explicitly.

  Example:
  `GET /api/v1/jobs?title=Engineer&location=Germany&source_type=ashby&workplace_type=remote&description_kind=full`

  `total` counts all matching active records, not just the current page.
  Filters never trigger provider requests or modify records. Response:

  ```json
  { "items": [], "total": 0, "limit": 25, "offset": 0 }
  ```

- `GET /api/v1/jobs/{job_id}` — a normalized job, including source, original
  and application URLs, location/workplace, optional salary, and freshness
  timestamps. `description_kind` is `full`, `snippet`, or `user_provided`.
  `import_method` is `provider`, `manual`, or `email_alert`; this records
  import provenance, not verification of requirements or destination.
  Jooble jobs may include `provider_source` and `salary_text`; `company_id`
  and `company_name` are omitted if the provider supplies no employer.
  Jooble's link is a discovery link, not a verified employer application URL.
- `POST /api/v1/jobs/import-link` — save job details entered by the user;
  returns 201. This endpoint validates HTTPS URLs but does not request them.
  Optional `import_method` defaults to `manual`; only `manual` and
  `email_alert` are accepted for user imports.

  ```json
  {
    "title": "Backend Engineer",
    "company_name": "Example GmbH",
    "canonical_url": "https://jobs.example.com/backend-engineer",
    "application_url": "https://jobs.example.com/backend-engineer/apply",
    "location": "Berlin",
    "description": "User-provided job details."
  }
  ```

  With `email_alert`, a normalized URL already present in any source returns
  409 `duplicate_job` without overwriting existing details or creating a new
  employer. Repeated alert saves are also protected by manual-source uniqueness.
  Ordinary manual imports retain their existing same-source update behavior.
  Alert URLs are limited to 2,048 bytes after HTTPS normalization. Normalization
  removes fragments and lowercases hosts, but retains query/tracking parameters
  and does not follow redirects. Cross-provider writes are not protected by a
  global URL uniqueness constraint.

## Local alert preview

`POST /api/v1/alerts/preview` accepts a raw request body, not JSON or multipart:

- `Content-Type: text/plain; charset=utf-8` for pasted UTF-8 text.
- `Content-Type: message/rfc822` for `.eml` bytes.

The body limit is 1 MiB. A successful 200 response has this shape:

```json
{
  "subject": "Synthetic alert",
  "text": "Readable alert content",
  "links": [{"url": "https://example.test/jobs/42", "label": "Example listing"}],
  "warnings": []
}
```

`subject` is optional; `links` and `warnings` are always arrays. Preview performs
no persistence, mailbox access, external AI calls, or link/image fetching.
Sender/recipient headers are excluded; attachments, named inline files, and
non-text parts are ignored. Supported MIME transfer/charset encodings are
decoded, and HTML is returned as readable text rather than executable markup.
Candidates are unverified HTTPS links; tracking destinations are not resolved.

Limits: 100 accepted links, 2,048 bytes per normalized URL, 50 MIME parts, and
eight nesting levels. Exceeding link/MIME limits returns 400 `invalid_input`.
Readable preview text is capped at 100,000 bytes and subject/link labels at
500 bytes with explicit truncation warnings; extraction uses complete readable
content. Invalid/account/unsubscribe links are omitted with warnings.

Errors include 415 `unsupported_alert_type`, 413 `alert_too_large`,
400 `unreadable_alert`, and 400 `invalid_input` for invalid content/encodings.
Save each selected listing separately through `jobs/import-link` with
`import_method: "email_alert"` and explicitly reviewed fields. Do not copy the
whole alert or its headers into a job description.

## Provider access and limitations

The refresh adapters use public listing endpoints:

- Greenhouse: `boards-api.greenhouse.io/v1/boards/{board_token}/jobs?content=true`
- Lever: `api.lever.co/v0/postings/{site}?mode=json` with paginated requests.
  The current adapter uses the global host, not Lever's regional EU host.
- Ashby: `api.ashbyhq.com/posting-api/job-board/{board_name}?includeCompensation=true`
- Jooble Germany: `POST https://de.jooble.org/api/{key}`. Keys are read from
  an environment variable or an owner-only local file; credential-bearing
  URLs and response error bodies are never logged/returned. Redirects are not
  followed. An atomic PostgreSQL counter limits all local Jooble searches
  together to 100 requests per UTC day, including failed calls. A provider
  429 persists a block until the next UTC day.

Enabled public company boards default to automatic refresh every six hours, as approved
by the user. The API polls due sources once per minute while running. Timing and
pause/resume are editable in the dashboard; no application submission is
performed. New Jooble searches start manual-only and can be scheduled explicitly
through the same source controls. Failures (including partial refreshes) retry
after one and five minutes, then at the configured interval. Quota failures
wait until the next UTC day. Each retry starts at page 1; resume is not
implemented. Live provider tests are not part of the automated test suite.
MyGreenhouse's signed-in job-search portal
(`my.greenhouse.io/jobs/search`) is not a company board and is not supported by
the public-board adapter. The API does not scrape LinkedIn, Indeed, StepStone,
or XING, and manual link import never fetches those pages. Salary, workplace,
and publication fields remain unknown when a provider omits them. No status is
changed to expired merely because a refresh fails.
