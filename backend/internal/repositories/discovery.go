package repositories

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"jobpilot-ai/backend/internal/discovery"
)

type DiscoveryRepository struct {
	db *sqlx.DB
}

func NewDiscoveryRepository(db *sqlx.DB) *DiscoveryRepository {
	return &DiscoveryRepository{db: db}
}

func (r *DiscoveryRepository) ListCompanies(ctx context.Context) ([]discovery.Company, error) {
	companies := make([]discovery.Company, 0)
	err := r.db.SelectContext(ctx, &companies, `
		SELECT id, name, website_url, created_at, updated_at
		FROM companies
		ORDER BY lower(name), id
	`)
	return companies, err
}

func (r *DiscoveryRepository) CreateCompany(ctx context.Context, input discovery.CompanyInput) (discovery.Company, error) {
	var company discovery.Company
	err := r.db.GetContext(ctx, &company, `
		INSERT INTO companies (name, website_url)
		VALUES ($1, $2)
		RETURNING id, name, website_url, created_at, updated_at
	`, strings.TrimSpace(input.Name), input.WebsiteURL)
	if isUniqueViolation(err) {
		return discovery.Company{}, discovery.ErrConflict
	}
	return company, err
}

func (r *DiscoveryRepository) UpdateCompany(ctx context.Context, id string, input discovery.CompanyInput) (discovery.Company, error) {
	var company discovery.Company
	err := r.db.GetContext(ctx, &company, `
		UPDATE companies
		SET name = $2, website_url = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, name, website_url, created_at, updated_at
	`, id, strings.TrimSpace(input.Name), input.WebsiteURL)
	if errors.Is(err, sql.ErrNoRows) {
		return discovery.Company{}, discovery.ErrNotFound
	}
	if isUniqueViolation(err) {
		return discovery.Company{}, discovery.ErrConflict
	}
	return company, err
}

func (r *DiscoveryRepository) DeleteCompany(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM companies WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return discovery.ErrConflict
		}
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return discovery.ErrNotFound
	}
	return nil
}

func (r *DiscoveryRepository) CreateSource(ctx context.Context, companyID string, input discovery.SourceInput) (discovery.Source, error) {
	var source discovery.Source
	err := r.db.GetContext(ctx, &source, `
		INSERT INTO job_sources (company_id, source_type, external_company_id)
		VALUES ($1, $2, $3)
		RETURNING id, company_id, source_type, external_company_id, enabled,
			last_fetched_at, last_fetch_status, last_fetch_error, created_at
	`, companyID, input.SourceType, input.BoardID)
	if isUniqueViolation(err) {
		return discovery.Source{}, discovery.ErrConflict
	}
	if isForeignKeyViolation(err) {
		return discovery.Source{}, discovery.ErrNotFound
	}
	if err != nil {
		return discovery.Source{}, err
	}
	return r.GetSource(ctx, source.ID)
}

func (r *DiscoveryRepository) CreateJoobleSource(ctx context.Context, input discovery.JoobleSearchInput) (discovery.Source, error) {
	digest := sha256.Sum256([]byte(input.Keywords + "\x00" + input.Location))
	var id string
	err := r.db.GetContext(ctx, &id, `
		INSERT INTO job_sources (source_type, external_company_id, search_keywords,
			search_location, refresh_interval_hours, next_refresh_at, max_pages)
		VALUES ('jooble', $1, $2, $3, 0, NULL, COALESCE($4, 1))
		RETURNING id
	`, fmt.Sprintf("%x", digest), input.Keywords, input.Location, input.MaxPages)
	if isUniqueViolation(err) {
		return discovery.Source{}, discovery.ErrConflict
	}
	if err != nil {
		return discovery.Source{}, err
	}
	return r.GetSource(ctx, id)
}

func (r *DiscoveryRepository) ReserveJoobleRequest(ctx context.Context) error {
	var used int
	err := r.db.GetContext(ctx, &used, `
		INSERT INTO provider_request_budgets (provider, utc_date, requests_used)
		VALUES ('jooble_de', (now() AT TIME ZONE 'UTC')::date, 1)
		ON CONFLICT (provider, utc_date) DO UPDATE
			SET requests_used = provider_request_budgets.requests_used + 1
		WHERE provider_request_budgets.requests_used < 100 AND NOT provider_request_budgets.blocked
		RETURNING requests_used
	`)
	if errors.Is(err, sql.ErrNoRows) {
		return discovery.ErrJoobleQuota
	}
	return err
}

func (r *DiscoveryRepository) BlockJoobleRequests(ctx context.Context) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE provider_request_budgets SET blocked = true
		WHERE provider = 'jooble_de' AND utc_date = (now() AT TIME ZONE 'UTC')::date
	`)
	if err != nil {
		return err
	}
	return requireUpdated(result)
}

func (r *DiscoveryRepository) ListSources(ctx context.Context) ([]discovery.Source, error) {
	sources := make([]discovery.Source, 0)
	err := r.db.SelectContext(ctx, &sources, `
		SELECT s.id, s.company_id, c.name AS company_name, s.source_type,
			s.external_company_id, s.enabled, s.last_fetched_at,
			s.last_fetch_status, s.last_fetch_error, s.created_at,
			s.refresh_interval_hours, s.next_refresh_at, s.refresh_lease_until, s.refresh_attempts,
			s.search_keywords, s.search_location, s.max_pages
		FROM job_sources s
		LEFT JOIN companies c ON c.id = s.company_id
		ORDER BY COALESCE(c.name, 'Manual links'), s.source_type, s.external_company_id
	`)
	return sources, err
}

func (r *DiscoveryRepository) GetSource(ctx context.Context, id string) (discovery.Source, error) {
	var source discovery.Source
	err := r.db.GetContext(ctx, &source, `
		SELECT s.id, s.company_id, c.name AS company_name, s.source_type,
			s.external_company_id, s.enabled, s.last_fetched_at,
			s.last_fetch_status, s.last_fetch_error, s.created_at,
			s.refresh_interval_hours, s.next_refresh_at, s.refresh_lease_until, s.refresh_attempts,
			s.search_keywords, s.search_location, s.max_pages
		FROM job_sources s
		LEFT JOIN companies c ON c.id = s.company_id
		WHERE s.id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return discovery.Source{}, discovery.ErrNotFound
	}
	return source, err
}

func (r *DiscoveryRepository) UpdateSourceSettings(ctx context.Context, id string, input discovery.SourceSettingsInput) (discovery.Source, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE job_sources SET
			enabled = COALESCE($2, enabled),
			refresh_interval_hours = COALESCE($3, refresh_interval_hours),
			max_pages = COALESCE($4, max_pages),
			next_refresh_at = CASE
				WHEN NOT COALESCE($2, enabled) OR COALESCE($3, refresh_interval_hours) = 0 THEN NULL
				WHEN $3 IS NOT NULL OR NOT enabled OR next_refresh_at IS NULL
					THEN now() + make_interval(hours => COALESCE($3, refresh_interval_hours))
				ELSE next_refresh_at END,
			refresh_attempts = CASE WHEN $3 IS NOT NULL OR $2 = true THEN 0 ELSE refresh_attempts END
		WHERE id = $1 AND source_type <> 'manual_link'
	`, id, input.Enabled, input.RefreshIntervalHours, input.MaxPages)
	if err != nil {
		return discovery.Source{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return discovery.Source{}, err
	}
	if rows == 0 {
		return discovery.Source{}, discovery.ErrNotFound
	}
	return r.GetSource(ctx, id)
}

func (r *DiscoveryRepository) ListDueSourceIDs(ctx context.Context) ([]string, error) {
	ids := make([]string, 0)
	err := r.db.SelectContext(ctx, &ids, `
		SELECT id FROM job_sources
		WHERE enabled AND refresh_interval_hours > 0 AND source_type <> 'manual_link'
			AND next_refresh_at <= now()
			AND (refresh_lease_until IS NULL OR refresh_lease_until <= now())
		ORDER BY next_refresh_at, id LIMIT 20
	`)
	return ids, err
}

func (r *DiscoveryRepository) BeginRefresh(ctx context.Context, id string, scheduled bool) (string, error) {
	var leaseID string
	// The lease UUID doubles as the run-history ID, so lease acquisition and
	// run creation are a single atomic statement.
	err := r.db.GetContext(ctx, &leaseID, `
		WITH leased AS (
			UPDATE job_sources SET refresh_lease_id = gen_random_uuid(),
				refresh_lease_until = now() + interval '2 minutes'
			WHERE id = $1 AND enabled AND source_type <> 'manual_link'
				AND (refresh_lease_until IS NULL OR refresh_lease_until <= now())
				AND (NOT $2 OR (refresh_interval_hours > 0 AND next_refresh_at <= now()))
			RETURNING id, refresh_lease_id
		)
		INSERT INTO source_refresh_runs (id, source_id, triggered_by)
		SELECT refresh_lease_id, id, CASE WHEN $2 THEN 'scheduled' ELSE 'manual' END FROM leased
		RETURNING id
	`, id, scheduled)
	if errors.Is(err, sql.ErrNoRows) {
		return "", discovery.ErrConflict
	}
	if err != nil {
		return "", err
	}
	// Bound retained history per source; best effort, never blocks a refresh.
	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM source_refresh_runs WHERE source_id = $1 AND id NOT IN (
			SELECT id FROM source_refresh_runs WHERE source_id = $1
			ORDER BY started_at DESC, id LIMIT 100)
	`, id); err != nil {
		return leaseID, nil
	}
	return leaseID, nil
}

func (r *DiscoveryRepository) ListSourceRuns(ctx context.Context, sourceID string, limit int) ([]discovery.SourceRun, error) {
	runs := make([]discovery.SourceRun, 0)
	// A run left 'running' past the lease window was interrupted (for example,
	// the process stopped mid-refresh); report that instead of claiming it runs.
	err := r.db.SelectContext(ctx, &runs, `
		SELECT id, source_id, triggered_by, started_at, finished_at,
			CASE WHEN status = 'running' AND started_at < now() - interval '3 minutes'
				THEN 'interrupted' ELSE status END AS status,
			jobs_fetched, error
		FROM source_refresh_runs
		WHERE source_id = $1
		ORDER BY started_at DESC, id
		LIMIT $2
	`, sourceID, limit)
	return runs, err
}

func (r *DiscoveryRepository) ListJobs(ctx context.Context, limit, offset int, filters discovery.JobFilters) (discovery.JobPage, error) {
	pattern := func(value string) string {
		if value == "" {
			return ""
		}
		return "%" + escapeLike(value) + "%"
	}
	const fromWhere = `
		FROM jobs j
		LEFT JOIN companies c ON c.id = j.company_id
		JOIN job_sources s ON s.id = j.source_id
		WHERE j.status = 'active'
			AND ($1 = '' OR j.title ILIKE $1 ESCAPE '\' OR c.name ILIKE $1 ESCAPE '\'
				OR COALESCE(j.location, '') ILIKE $1 ESCAPE '\')
			AND ($2 = '' OR j.title ILIKE $2 ESCAPE '\')
			AND ($3 = '' OR COALESCE(j.location, '') ILIKE $3 ESCAPE '\')
			AND ($4 = '' OR s.source_type = $4)
			AND ($5 = '' OR j.workplace_type = $5)
			AND ($6 = '' OR j.description_kind = $6)
	`
	args := []any{pattern(filters.Search), pattern(filters.Title), pattern(filters.Location),
		filters.SourceType, filters.WorkplaceType, filters.DescriptionKind}
	var total int
	if err := r.db.GetContext(ctx, &total, `SELECT count(*) `+fromWhere, args...); err != nil {
		return discovery.JobPage{}, err
	}

	var jobs []discovery.Job
	err := r.db.SelectContext(ctx, &jobs, `
		SELECT j.id, j.company_id, c.name AS company_name, j.source_id,
			s.source_type, j.external_id, j.title, j.description,
			j.canonical_url, j.application_url, j.location, j.workplace_type,
			j.employment_type, j.salary_min_minor, j.salary_max_minor,
			j.salary_currency, j.salary_period, j.published_at, j.status,
			j.first_seen_at, j.last_seen_at, j.description_kind, j.provider_source, j.salary_text, j.import_method
	`+fromWhere+`
		ORDER BY j.last_seen_at DESC, j.id
		LIMIT $7 OFFSET $8
	`, append(args, limit, offset)...)
	if err != nil {
		return discovery.JobPage{}, err
	}
	if jobs == nil {
		jobs = []discovery.Job{}
	}
	return discovery.JobPage{Items: jobs, Total: total, Limit: limit, Offset: offset}, nil
}

func (r *DiscoveryRepository) GetJob(ctx context.Context, id string) (discovery.Job, error) {
	var job discovery.Job
	err := r.db.GetContext(ctx, &job, `
		SELECT j.id, j.company_id, c.name AS company_name, j.source_id,
			s.source_type, j.external_id, j.title, j.description,
			j.canonical_url, j.application_url, j.location, j.workplace_type,
			j.employment_type, j.salary_min_minor, j.salary_max_minor,
			j.salary_currency, j.salary_period, j.published_at, j.status,
			j.first_seen_at, j.last_seen_at, j.description_kind, j.provider_source, j.salary_text, j.import_method
		FROM jobs j
		LEFT JOIN companies c ON c.id = j.company_id
		JOIN job_sources s ON s.id = j.source_id
		WHERE j.id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return discovery.Job{}, discovery.ErrNotFound
	}
	return job, err
}

func (r *DiscoveryRepository) ImportJobLink(ctx context.Context, input discovery.JobLinkInput) (discovery.Job, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return discovery.Job{}, err
	}
	defer tx.Rollback()
	if input.ImportMethod == "email_alert" {
		var exists bool
		if err := tx.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM jobs WHERE canonical_url = $1)`, input.CanonicalURL); err != nil {
			return discovery.Job{}, err
		}
		if exists {
			return discovery.Job{}, discovery.ErrConflict
		}
	}

	var companyID string
	if err := tx.GetContext(ctx, &companyID, `
		INSERT INTO companies (name)
		VALUES ($1)
		ON CONFLICT (lower(name)) DO UPDATE SET name = companies.name
		RETURNING id
	`, strings.TrimSpace(input.CompanyName)); err != nil {
		return discovery.Job{}, err
	}

	var sourceID string
	if err := tx.GetContext(ctx, &sourceID, `
		INSERT INTO job_sources (source_type, external_company_id, refresh_interval_hours, next_refresh_at)
		VALUES ($1, 'user-submitted', 0, NULL)
		ON CONFLICT (source_type, external_company_id) DO UPDATE
			SET source_type = EXCLUDED.source_type
		RETURNING id
	`, discovery.SourceManualLink); err != nil {
		return discovery.Job{}, err
	}

	applicationURL := strings.TrimSpace(input.ApplicationURL)
	if applicationURL == "" {
		applicationURL = input.CanonicalURL
	}
	conflictAction := `DO UPDATE SET
		company_id = EXCLUDED.company_id,
		title = EXCLUDED.title,
		description = EXCLUDED.description,
		canonical_url = EXCLUDED.canonical_url,
		application_url = EXCLUDED.application_url,
		location = EXCLUDED.location,
		status = 'active',
		last_seen_at = now()`
	if input.ImportMethod == "email_alert" {
		conflictAction = "DO NOTHING"
	}
	var jobID string
	err = tx.GetContext(ctx, &jobID, fmt.Sprintf(`
		INSERT INTO jobs (company_id, source_id, external_id, title, description,
			canonical_url, application_url, location, workplace_type, description_kind, import_method)
		VALUES ($1, $2, $3, $4, $5, $3, $6, $7, 'unknown', 'user_provided', $8)
		ON CONFLICT (source_id, external_id) %s
		RETURNING id
	`, conflictAction), companyID, sourceID, input.CanonicalURL, strings.TrimSpace(input.Title),
		strings.TrimSpace(input.Description), applicationURL, input.Location, input.ImportMethod)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isUniqueViolation(err) {
			return discovery.Job{}, discovery.ErrConflict
		}
		return discovery.Job{}, err
	}
	if err := tx.Commit(); err != nil {
		return discovery.Job{}, err
	}
	return r.GetJob(ctx, jobID)
}

func (r *DiscoveryRepository) RecordRefreshFailure(ctx context.Context, sourceID, leaseID string, refreshErr error) error {
	return recordRefreshFailure(ctx, r.db, sourceID, leaseID, refreshErr, "failed", nil, 0)
}

func recordRefreshFailure(ctx context.Context, executor sqlx.ExecerContext, sourceID, leaseID string, refreshErr error, status string, fetchedAt *time.Time, jobsFetched int) error {
	message := refreshErr.Error()
	if len(message) > 500 {
		message = message[:500]
	}
	result, err := executor.ExecContext(ctx, `
		UPDATE job_sources
		SET last_fetch_status = $6, last_fetch_error = $3,
			last_fetched_at = COALESCE($5, last_fetched_at),
			refresh_lease_id = NULL, refresh_lease_until = NULL,
			refresh_attempts = LEAST(refresh_attempts + 1, 3),
			next_refresh_at = CASE WHEN NOT enabled OR refresh_interval_hours = 0 THEN NULL
				WHEN $4 THEN (date_trunc('day', now() AT TIME ZONE 'UTC') + interval '1 day') AT TIME ZONE 'UTC'
				WHEN refresh_attempts >= 2 THEN now() + make_interval(hours => refresh_interval_hours)
				ELSE now() + make_interval(mins => CASE WHEN refresh_attempts = 0 THEN 1 ELSE 5 END) END
		WHERE id = $1 AND refresh_lease_id = $2
	`, sourceID, leaseID, message, errors.Is(refreshErr, discovery.ErrJoobleQuota), fetchedAt, status)
	if err != nil {
		return err
	}
	if err := requireUpdated(result); err != nil {
		return err
	}
	// A stale lease returned above, so only the owning run is ever finalized.
	_, err = executor.ExecContext(ctx, `
		UPDATE source_refresh_runs
		SET finished_at = now(), status = $2, error = $3, jobs_fetched = $4
		WHERE id = $1 AND status = 'running'
	`, leaseID, status, message, jobsFetched)
	return err
}

func (r *DiscoveryRepository) CompleteRefresh(ctx context.Context, source discovery.Source, leaseID string, listings []discovery.Listing, refreshedAt time.Time, refreshErr error) error {
	if refreshErr != nil && source.SourceType != discovery.SourceJooble {
		return errors.New("partial refreshes are only supported for Jooble searches")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var lockedID string
	if err := tx.GetContext(ctx, &lockedID, `
		SELECT id FROM job_sources WHERE id = $1 AND refresh_lease_id = $2
			AND refresh_lease_until > now() FOR UPDATE
	`, source.ID, leaseID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.ErrConflict
		}
		return err
	}
	if source.CompanyID == nil && source.SourceType != discovery.SourceJooble {
		return fmt.Errorf("source %s has no company", source.ID)
	}
	externalIDs := make([]string, 0, len(listings))
	for _, listing := range listings {
		externalIDs = append(externalIDs, listing.ExternalID)
		var companyID *string
		if source.SourceType == discovery.SourceJooble {
			if listing.CompanyName != "" {
				var id string
				if err := tx.GetContext(ctx, &id, `
					INSERT INTO companies (name) VALUES ($1)
					ON CONFLICT (lower(name)) DO UPDATE SET name = companies.name
					RETURNING id
				`, listing.CompanyName); err != nil {
					return err
				}
				companyID = &id
			}
		} else {
			companyID = source.CompanyID
		}
		descriptionKind := listing.DescriptionKind
		if descriptionKind == "" {
			descriptionKind = "full"
		}
		conflictTarget := "(source_id, external_id)"
		var joobleID *string
		if source.SourceType == discovery.SourceJooble {
			conflictTarget = "(jooble_external_id)"
			joobleID = &listing.ExternalID
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO jobs (
				company_id, source_id, external_id, title, description,
				canonical_url, application_url, location, workplace_type,
				employment_type, salary_min_minor, salary_max_minor,
				salary_currency, salary_period, published_at, last_seen_at,
				description_kind, provider_source, salary_text, jooble_external_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
			ON CONFLICT %s DO UPDATE SET
				company_id = EXCLUDED.company_id,
				title = EXCLUDED.title,
				description = EXCLUDED.description,
				canonical_url = EXCLUDED.canonical_url,
				application_url = EXCLUDED.application_url,
				location = EXCLUDED.location,
				workplace_type = EXCLUDED.workplace_type,
				employment_type = EXCLUDED.employment_type,
				salary_min_minor = EXCLUDED.salary_min_minor,
				salary_max_minor = EXCLUDED.salary_max_minor,
				salary_currency = EXCLUDED.salary_currency,
				salary_period = EXCLUDED.salary_period,
				published_at = EXCLUDED.published_at,
				description_kind = EXCLUDED.description_kind,
				provider_source = EXCLUDED.provider_source,
				salary_text = EXCLUDED.salary_text,
				status = 'active',
				last_seen_at = EXCLUDED.last_seen_at
		`, conflictTarget), companyID, source.ID, listing.ExternalID, listing.Title,
			listing.Description, listing.CanonicalURL, listing.ApplicationURL,
			listing.Location, listing.WorkplaceType, listing.EmploymentType,
			listing.SalaryMinMinor, listing.SalaryMaxMinor, listing.SalaryCurrency,
			listing.SalaryPeriod, listing.PublishedAt, refreshedAt, descriptionKind,
			listing.ProviderSource, listing.SalaryText, joobleID)
		if err != nil {
			if isUniqueViolation(err) {
				return discovery.ErrConflict
			}
			return fmt.Errorf("save job %q: %w", listing.ExternalID, err)
		}
	}

	// Ranked search pages are not complete board snapshots.
	if source.SourceType != discovery.SourceJooble {
		if _, err := tx.ExecContext(ctx, `
			UPDATE jobs SET status = 'expired'
			WHERE source_id = $1 AND NOT (external_id = ANY($2::text[]))
		`, source.ID, externalIDs); err != nil {
			return err
		}
	}
	if refreshErr != nil {
		if err := recordRefreshFailure(ctx, tx, source.ID, leaseID, refreshErr, "partial", &refreshedAt, len(listings)); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, `
		UPDATE job_sources
		SET last_fetched_at = $2, last_fetch_status = 'refreshed', last_fetch_error = NULL,
			refresh_lease_id = NULL, refresh_lease_until = NULL, refresh_attempts = 0,
			next_refresh_at = CASE WHEN enabled AND refresh_interval_hours > 0
				THEN $2::timestamptz + make_interval(hours => refresh_interval_hours) ELSE NULL END
		WHERE id = $1
	`, source.ID, refreshedAt); err != nil {
		return err
	}
	if refreshErr == nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE source_refresh_runs
			SET finished_at = now(), status = 'refreshed', jobs_fetched = $2
			WHERE id = $1 AND status = 'running'
		`, leaseID, len(listings)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func requireUpdated(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return discovery.ErrConflict
	}
	return nil
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
