package repositories

import (
	"context"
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

func (r *DiscoveryRepository) ListSources(ctx context.Context) ([]discovery.Source, error) {
	sources := make([]discovery.Source, 0)
	err := r.db.SelectContext(ctx, &sources, `
		SELECT s.id, s.company_id, c.name AS company_name, s.source_type,
			s.external_company_id, s.enabled, s.last_fetched_at,
			s.last_fetch_status, s.last_fetch_error, s.created_at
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
			s.last_fetch_status, s.last_fetch_error, s.created_at
		FROM job_sources s
		LEFT JOIN companies c ON c.id = s.company_id
		WHERE s.id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return discovery.Source{}, discovery.ErrNotFound
	}
	return source, err
}

func (r *DiscoveryRepository) ListJobs(ctx context.Context, limit, offset int, search string) (discovery.JobPage, error) {
	pattern := ""
	if search != "" {
		pattern = "%" + escapeLike(search) + "%"
	}

	var total int
	if err := r.db.GetContext(ctx, &total, `
		SELECT count(*)
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
		WHERE j.status = 'active'
			AND ($1 = '' OR j.title ILIKE $1 ESCAPE '\' OR c.name ILIKE $1 ESCAPE '\'
				OR COALESCE(j.location, '') ILIKE $1 ESCAPE '\')
	`, pattern); err != nil {
		return discovery.JobPage{}, err
	}

	var jobs []discovery.Job
	err := r.db.SelectContext(ctx, &jobs, `
		SELECT j.id, j.company_id, c.name AS company_name, j.source_id,
			s.source_type, j.external_id, j.title, j.description,
			j.canonical_url, j.application_url, j.location, j.workplace_type,
			j.employment_type, j.salary_min_minor, j.salary_max_minor,
			j.salary_currency, j.salary_period, j.published_at, j.status,
			j.first_seen_at, j.last_seen_at
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
		JOIN job_sources s ON s.id = j.source_id
		WHERE j.status = 'active'
			AND ($3 = '' OR j.title ILIKE $3 ESCAPE '\' OR c.name ILIKE $3 ESCAPE '\'
				OR COALESCE(j.location, '') ILIKE $3 ESCAPE '\')
		ORDER BY j.last_seen_at DESC, j.id
		LIMIT $1 OFFSET $2
	`, limit, offset, pattern)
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
			j.first_seen_at, j.last_seen_at
		FROM jobs j
		JOIN companies c ON c.id = j.company_id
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
		INSERT INTO job_sources (source_type, external_company_id)
		VALUES ($1, 'user-submitted')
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
	var jobID string
	err = tx.GetContext(ctx, &jobID, `
		INSERT INTO jobs (company_id, source_id, external_id, title, description,
			canonical_url, application_url, location, workplace_type)
		VALUES ($1, $2, $3, $4, $5, $3, $6, $7, 'unknown')
		ON CONFLICT (source_id, external_id) DO UPDATE SET
			company_id = EXCLUDED.company_id,
			title = EXCLUDED.title,
			description = EXCLUDED.description,
			canonical_url = EXCLUDED.canonical_url,
			application_url = EXCLUDED.application_url,
			location = EXCLUDED.location,
			status = 'active',
			last_seen_at = now()
		RETURNING id
	`, companyID, sourceID, input.CanonicalURL, strings.TrimSpace(input.Title),
		strings.TrimSpace(input.Description), applicationURL, input.Location)
	if err != nil {
		return discovery.Job{}, err
	}
	if err := tx.Commit(); err != nil {
		return discovery.Job{}, err
	}
	return r.GetJob(ctx, jobID)
}

func (r *DiscoveryRepository) RecordRefreshFailure(ctx context.Context, sourceID string, refreshErr error) error {
	message := refreshErr.Error()
	if len(message) > 500 {
		message = message[:500]
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE job_sources
		SET last_fetch_status = 'failed', last_fetch_error = $2
		WHERE id = $1
	`, sourceID, message)
	return err
}

func (r *DiscoveryRepository) CompleteRefresh(ctx context.Context, source discovery.Source, listings []discovery.Listing, refreshedAt time.Time) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if source.CompanyID == nil {
		return fmt.Errorf("source %s has no company", source.ID)
	}
	for _, listing := range listings {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO jobs (
				company_id, source_id, external_id, title, description,
				canonical_url, application_url, location, workplace_type,
				employment_type, salary_min_minor, salary_max_minor,
				salary_currency, salary_period, published_at, last_seen_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			ON CONFLICT (source_id, external_id) DO UPDATE SET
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
				status = 'active',
				last_seen_at = EXCLUDED.last_seen_at
		`, *source.CompanyID, source.ID, listing.ExternalID, listing.Title,
			listing.Description, listing.CanonicalURL, listing.ApplicationURL,
			listing.Location, listing.WorkplaceType, listing.EmploymentType,
			listing.SalaryMinMinor, listing.SalaryMaxMinor, listing.SalaryCurrency,
			listing.SalaryPeriod, listing.PublishedAt, refreshedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return discovery.ErrConflict
			}
			return fmt.Errorf("save job %q: %w", listing.ExternalID, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE job_sources
		SET last_fetched_at = $2, last_fetch_status = 'refreshed', last_fetch_error = NULL
		WHERE id = $1
	`, source.ID, refreshedAt); err != nil {
		return err
	}
	return tx.Commit()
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
