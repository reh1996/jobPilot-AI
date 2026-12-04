package discovery

import "time"

const (
	SourceGreenhouse = "greenhouse"
	SourceLever      = "lever"
	SourceAshby      = "ashby"
	SourceManualLink = "manual_link"
	SourceJooble     = "jooble"
)

type Company struct {
	ID         string    `db:"id" json:"id"`
	Name       string    `db:"name" json:"name"`
	WebsiteURL *string   `db:"website_url" json:"website_url,omitempty"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time `db:"updated_at" json:"updated_at"`
}

type Source struct {
	ID                   string     `db:"id" json:"id"`
	CompanyID            *string    `db:"company_id" json:"company_id,omitempty"`
	CompanyName          *string    `db:"company_name" json:"company_name,omitempty"`
	SourceType           string     `db:"source_type" json:"source_type"`
	ExternalCompanyID    string     `db:"external_company_id" json:"board_id"`
	Enabled              bool       `db:"enabled" json:"enabled"`
	RefreshIntervalHours int        `db:"refresh_interval_hours" json:"refresh_interval_hours"`
	NextRefreshAt        *time.Time `db:"next_refresh_at" json:"next_refresh_at,omitempty"`
	RefreshLeaseUntil    *time.Time `db:"refresh_lease_until" json:"refresh_lease_until,omitempty"`
	RefreshAttempts      int        `db:"refresh_attempts" json:"refresh_attempts"`
	LastFetchedAt        *time.Time `db:"last_fetched_at" json:"last_fetched_at,omitempty"`
	LastFetchStatus      string     `db:"last_fetch_status" json:"last_fetch_status"`
	LastFetchError       *string    `db:"last_fetch_error" json:"last_fetch_error,omitempty"`
	CreatedAt            time.Time  `db:"created_at" json:"created_at"`
	SearchKeywords       *string    `db:"search_keywords" json:"search_keywords,omitempty"`
	SearchLocation       *string    `db:"search_location" json:"search_location,omitempty"`
	MaxPages             int        `db:"max_pages" json:"max_pages"`
}

type Job struct {
	ID              string     `db:"id" json:"id"`
	CompanyID       *string    `db:"company_id" json:"company_id,omitempty"`
	CompanyName     *string    `db:"company_name" json:"company_name,omitempty"`
	SourceID        string     `db:"source_id" json:"source_id"`
	SourceType      string     `db:"source_type" json:"source_type"`
	ExternalID      string     `db:"external_id" json:"external_id"`
	Title           string     `db:"title" json:"title"`
	Description     string     `db:"description" json:"description"`
	DescriptionKind string     `db:"description_kind" json:"description_kind"`
	ProviderSource  *string    `db:"provider_source" json:"provider_source,omitempty"`
	SalaryText      *string    `db:"salary_text" json:"salary_text,omitempty"`
	ImportMethod    string     `db:"import_method" json:"import_method"`
	CanonicalURL    string     `db:"canonical_url" json:"canonical_url"`
	ApplicationURL  string     `db:"application_url" json:"application_url"`
	Location        *string    `db:"location" json:"location,omitempty"`
	WorkplaceType   string     `db:"workplace_type" json:"workplace_type"`
	EmploymentType  *string    `db:"employment_type" json:"employment_type,omitempty"`
	SalaryMinMinor  *int64     `db:"salary_min_minor" json:"salary_min_minor,omitempty"`
	SalaryMaxMinor  *int64     `db:"salary_max_minor" json:"salary_max_minor,omitempty"`
	SalaryCurrency  *string    `db:"salary_currency" json:"salary_currency,omitempty"`
	SalaryPeriod    *string    `db:"salary_period" json:"salary_period,omitempty"`
	PublishedAt     *time.Time `db:"published_at" json:"published_at,omitempty"`
	Status          string     `db:"status" json:"status"`
	FirstSeenAt     time.Time  `db:"first_seen_at" json:"first_seen_at"`
	LastSeenAt      time.Time  `db:"last_seen_at" json:"last_seen_at"`
}

type Listing struct {
	CompanyName     string
	DescriptionKind string
	ProviderSource  *string
	SalaryText      *string
	ExternalID      string
	Title           string
	Description     string
	CanonicalURL    string
	ApplicationURL  string
	Location        *string
	WorkplaceType   string
	EmploymentType  *string
	SalaryMinMinor  *int64
	SalaryMaxMinor  *int64
	SalaryCurrency  *string
	SalaryPeriod    *string
	PublishedAt     *time.Time
}

type CompanyInput struct {
	Name       string  `json:"name"`
	WebsiteURL *string `json:"website_url"`
}

type SourceInput struct {
	SourceType string `json:"source_type"`
	BoardID    string `json:"board_id"`
}

type SourceSettingsInput struct {
	Enabled              *bool `json:"enabled"`
	RefreshIntervalHours *int  `json:"refresh_interval_hours"`
	MaxPages             *int  `json:"max_pages"`
}

type JoobleSearchInput struct {
	Keywords string `json:"keywords"`
	Location string `json:"location"`
	MaxPages *int   `json:"max_pages"`
}

type JobLinkInput struct {
	ImportMethod   string  `json:"import_method"`
	Title          string  `json:"title"`
	CompanyName    string  `json:"company_name"`
	CanonicalURL   string  `json:"canonical_url"`
	ApplicationURL string  `json:"application_url"`
	Description    string  `json:"description"`
	Location       *string `json:"location"`
}

type JobPage struct {
	Items  []Job `json:"items"`
	Total  int   `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

type JobFilters struct {
	Search          string
	Title           string
	Location        string
	SourceType      string
	WorkplaceType   string
	DescriptionKind string
}

type RefreshResult struct {
	SourceID     string    `json:"source_id"`
	JobsFetched  int       `json:"jobs_fetched"`
	RefreshedAt  time.Time `json:"refreshed_at"`
	PagesFetched int       `json:"pages_fetched,omitempty"`
	Partial      bool      `json:"partial,omitempty"`
}

type SourceRun struct {
	ID          string     `db:"id" json:"id"`
	SourceID    string     `db:"source_id" json:"source_id"`
	TriggeredBy string     `db:"triggered_by" json:"triggered_by"`
	StartedAt   time.Time  `db:"started_at" json:"started_at"`
	FinishedAt  *time.Time `db:"finished_at" json:"finished_at,omitempty"`
	Status      string     `db:"status" json:"status"`
	JobsFetched *int       `db:"jobs_fetched" json:"jobs_fetched,omitempty"`
	Error       *string    `db:"error" json:"error,omitempty"`
}
