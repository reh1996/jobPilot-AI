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
- `POST /api/v1/companies/{company_id}/sources` — connect a public board;
  returns 201.

  ```json
  { "source_type": "greenhouse", "board_id": "example" }
  ```

  `source_type` is `greenhouse`, `lever`, or `ashby`. `board_id` is the
  provider's public board token/name, not a URL.

- `POST /api/v1/sources/{source_id}/refresh` — explicitly fetch a configured
  public board and persist normalized jobs. This is synchronous, bounded to
  90 seconds, and may make an external HTTPS request. Errors leave existing
  jobs unchanged and update source failure status.

## Jobs

- `GET /api/v1/jobs?limit=25&offset=0&q=backend` — active jobs with
  server-side pagination and optional title/company/location search. `limit`
  must be 1–100 and `offset` 0–10,000. Response:

  ```json
  { "items": [], "total": 0, "limit": 25, "offset": 0 }
  ```

- `GET /api/v1/jobs/{job_id}` — a normalized job, including source, original
  and application URLs, location/workplace, optional salary, and freshness
  timestamps.
- `POST /api/v1/jobs/import-link` — save job details entered by the user;
  returns 201. This endpoint validates HTTPS URLs but does not request them.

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

## Provider access and limitations

The refresh adapters use public listing endpoints:

- Greenhouse: `boards-api.greenhouse.io/v1/boards/{board_token}/jobs?content=true`
- Lever: `api.lever.co/v0/postings/{site}?mode=json` with paginated requests.
  The current adapter uses the global host, not Lever's regional EU host.
- Ashby: `api.ashbyhq.com/posting-api/job-board/{board_name}?includeCompensation=true`

Refreshes occur only after a user action; no scheduler or live provider smoke
test is enabled by default. The API does not scrape LinkedIn, Indeed, StepStone,
or XING, and manual link import never fetches those pages. Salary, workplace,
and publication fields remain unknown when a provider omits them. No status is
changed to expired merely because a refresh fails.
