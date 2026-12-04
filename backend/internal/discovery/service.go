package discovery

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Store interface {
	ListCompanies(context.Context) ([]Company, error)
	CreateCompany(context.Context, CompanyInput) (Company, error)
	UpdateCompany(context.Context, string, CompanyInput) (Company, error)
	DeleteCompany(context.Context, string) error
	CreateSource(context.Context, string, SourceInput) (Source, error)
	CreateJoobleSource(context.Context, JoobleSearchInput) (Source, error)
	ListSources(context.Context) ([]Source, error)
	GetSource(context.Context, string) (Source, error)
	UpdateSourceSettings(context.Context, string, SourceSettingsInput) (Source, error)
	ListDueSourceIDs(context.Context) ([]string, error)
	BeginRefresh(context.Context, string, bool) (string, error)
	ListJobs(context.Context, int, int, JobFilters) (JobPage, error)
	GetJob(context.Context, string) (Job, error)
	ListSourceRuns(context.Context, string, int) ([]SourceRun, error)
	ImportJobLink(context.Context, JobLinkInput) (Job, error)
	RecordRefreshFailure(context.Context, string, string, error) error
	CompleteRefresh(context.Context, Source, string, []Listing, time.Time, error) error
}

type Service struct {
	store   Store
	fetcher Fetcher
	jooble  *JoobleFetcher
	now     func() time.Time
}

var boardIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)

func NewService(store Store, fetcher Fetcher, jooble *JoobleFetcher) *Service {
	return &Service{store: store, fetcher: fetcher, jooble: jooble, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) CreateJoobleSource(ctx context.Context, input JoobleSearchInput) (Source, error) {
	input.Keywords = strings.TrimSpace(input.Keywords)
	input.Location = strings.TrimSpace(input.Location)
	if input.Keywords == "" || len(input.Keywords) > 160 || input.Location == "" || len(input.Location) > 160 ||
		strings.ContainsAny(input.Keywords+input.Location, "\x00\r\n") {
		return Source{}, fmt.Errorf("%w: Jooble keywords and location must each contain 1–160 characters", ErrInvalidInput)
	}
	maxPages := 1
	if input.MaxPages != nil {
		maxPages = *input.MaxPages
	}
	if maxPages < 1 || maxPages > 5 {
		return Source{}, fmt.Errorf("%w: Jooble page limit must be between 1 and 5", ErrInvalidInput)
	}
	input.MaxPages = &maxPages
	return s.store.CreateJoobleSource(ctx, input)
}

func (s *Service) ListCompanies(ctx context.Context) ([]Company, error) {
	return s.store.ListCompanies(ctx)
}

func (s *Service) CreateCompany(ctx context.Context, input CompanyInput) (Company, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 160 {
		return Company{}, fmt.Errorf("%w: company name must be between 1 and 160 characters", ErrInvalidInput)
	}
	if err := ValidateWebsiteURL(input.WebsiteURL); err != nil {
		return Company{}, err
	}
	return s.store.CreateCompany(ctx, input)
}

func (s *Service) UpdateCompany(ctx context.Context, id string, input CompanyInput) (Company, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 160 {
		return Company{}, fmt.Errorf("%w: company name must be between 1 and 160 characters", ErrInvalidInput)
	}
	if err := ValidateWebsiteURL(input.WebsiteURL); err != nil {
		return Company{}, err
	}
	return s.store.UpdateCompany(ctx, id, input)
}

func (s *Service) DeleteCompany(ctx context.Context, id string) error {
	return s.store.DeleteCompany(ctx, id)
}

func (s *Service) CreateSource(ctx context.Context, companyID string, input SourceInput) (Source, error) {
	input.SourceType = strings.ToLower(strings.TrimSpace(input.SourceType))
	input.BoardID = strings.TrimSpace(input.BoardID)
	switch input.SourceType {
	case SourceGreenhouse, SourceLever, SourceAshby:
	default:
		return Source{}, fmt.Errorf("%w: source_type must be greenhouse, lever, or ashby", ErrInvalidInput)
	}
	if !boardIDPattern.MatchString(input.BoardID) {
		return Source{}, fmt.Errorf("%w: board_id contains unsupported characters", ErrInvalidInput)
	}
	return s.store.CreateSource(ctx, companyID, input)
}

func (s *Service) ListSources(ctx context.Context) ([]Source, error) {
	return s.store.ListSources(ctx)
}

func (s *Service) UpdateSourceSettings(ctx context.Context, id string, input SourceSettingsInput) (Source, error) {
	if input.Enabled == nil && input.RefreshIntervalHours == nil && input.MaxPages == nil {
		return Source{}, fmt.Errorf("%w: provide enabled, refresh_interval_hours, or max_pages", ErrInvalidInput)
	}
	if input.RefreshIntervalHours != nil && (*input.RefreshIntervalHours < 0 || *input.RefreshIntervalHours > 168) {
		return Source{}, fmt.Errorf("%w: refresh interval must be 0 (manual only) or 1–168 hours", ErrInvalidInput)
	}
	source, err := s.store.GetSource(ctx, id)
	if err != nil {
		return Source{}, err
	}
	if source.SourceType == SourceManualLink {
		return Source{}, fmt.Errorf("%w: manual links cannot be scheduled or paused", ErrInvalidInput)
	}
	if input.MaxPages != nil && (source.SourceType != SourceJooble || *input.MaxPages < 1 || *input.MaxPages > 5) {
		return Source{}, fmt.Errorf("%w: max_pages is only supported for Jooble and must be between 1 and 5", ErrInvalidInput)
	}
	return s.store.UpdateSourceSettings(ctx, id, input)
}

func (s *Service) ListDueSourceIDs(ctx context.Context) ([]string, error) {
	return s.store.ListDueSourceIDs(ctx)
}

func (s *Service) RefreshScheduledSource(ctx context.Context, id string) (RefreshResult, error) {
	return s.refreshSource(ctx, id, true)
}

func (s *Service) ListJobs(ctx context.Context, limit, offset int, filters JobFilters) (JobPage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return JobPage{}, fmt.Errorf("%w: pagination is outside the supported range", ErrInvalidInput)
	}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"q", &filters.Search}, {"title", &filters.Title}, {"location", &filters.Location},
		{"source_type", &filters.SourceType}, {"workplace_type", &filters.WorkplaceType},
		{"description_kind", &filters.DescriptionKind},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if len(*field.value) > 200 || !utf8.ValidString(*field.value) || strings.ContainsRune(*field.value, '\x00') {
			return JobPage{}, fmt.Errorf("%w: %s must be valid UTF-8, at most 200 bytes, without NUL characters", ErrInvalidInput, field.name)
		}
	}
	switch filters.SourceType {
	case "", SourceGreenhouse, SourceLever, SourceAshby, SourceManualLink, SourceJooble:
	default:
		return JobPage{}, fmt.Errorf("%w: unsupported source_type filter", ErrInvalidInput)
	}
	switch filters.WorkplaceType {
	case "", "remote", "hybrid", "onsite", "unknown":
	default:
		return JobPage{}, fmt.Errorf("%w: unsupported workplace_type filter", ErrInvalidInput)
	}
	switch filters.DescriptionKind {
	case "", "full", "snippet", "user_provided":
	default:
		return JobPage{}, fmt.Errorf("%w: unsupported description_kind filter", ErrInvalidInput)
	}
	return s.store.ListJobs(ctx, limit, offset, filters)
}

func (s *Service) GetJob(ctx context.Context, id string) (Job, error) {
	return s.store.GetJob(ctx, id)
}

func (s *Service) ListSourceRuns(ctx context.Context, sourceID string, limit int) ([]SourceRun, error) {
	if limit < 1 || limit > 50 {
		return nil, fmt.Errorf("%w: run history limit must be between 1 and 50", ErrInvalidInput)
	}
	// Distinguish an unknown source (404) from a source without recorded runs.
	if _, err := s.store.GetSource(ctx, sourceID); err != nil {
		return nil, err
	}
	return s.store.ListSourceRuns(ctx, sourceID, limit)
}

func (s *Service) ImportJobLink(ctx context.Context, input JobLinkInput) (Job, error) {
	if input.ImportMethod == "" {
		input.ImportMethod = "manual"
	}
	if input.ImportMethod != "manual" && input.ImportMethod != "email_alert" {
		return Job{}, fmt.Errorf("%w: import_method must be manual or email_alert", ErrInvalidInput)
	}
	if strings.ContainsRune(input.Title+input.CompanyName+input.Description+input.CanonicalURL+input.ApplicationURL, '\x00') ||
		(input.Location != nil && strings.ContainsRune(*input.Location, '\x00')) {
		return Job{}, fmt.Errorf("%w: job details must not contain NUL bytes", ErrInvalidInput)
	}
	input.Title = strings.TrimSpace(input.Title)
	input.CompanyName = strings.TrimSpace(input.CompanyName)
	input.Description = strings.TrimSpace(input.Description)
	if input.Title == "" || len(input.Title) > 500 {
		return Job{}, fmt.Errorf("%w: title must be between 1 and 500 characters", ErrInvalidInput)
	}
	if input.CompanyName == "" || len(input.CompanyName) > 160 {
		return Job{}, fmt.Errorf("%w: company_name must be between 1 and 160 characters", ErrInvalidInput)
	}
	if len(input.Description) > 100_000 {
		return Job{}, fmt.Errorf("%w: description exceeds 100000 characters", ErrInvalidInput)
	}
	canonicalURL, err := NormalizeHTTPSURL(input.CanonicalURL)
	if err != nil {
		return Job{}, fmt.Errorf("%w: canonical_url must be a valid HTTPS URL", ErrInvalidInput)
	}
	input.CanonicalURL = canonicalURL
	if strings.TrimSpace(input.ApplicationURL) == "" {
		input.ApplicationURL = canonicalURL
	} else {
		input.ApplicationURL, err = NormalizeHTTPSURL(input.ApplicationURL)
		if err != nil {
			return Job{}, fmt.Errorf("%w: application_url must be a valid HTTPS URL", ErrInvalidInput)
		}
	}
	if input.Location != nil {
		value := strings.TrimSpace(*input.Location)
		if value == "" {
			input.Location = nil
		} else {
			input.Location = &value
		}
	}
	if input.ImportMethod == "email_alert" && (len(input.CanonicalURL) > 2048 || len(input.ApplicationURL) > 2048) {
		return Job{}, fmt.Errorf("%w: normalized reviewed alert URLs must not exceed 2048 bytes", ErrInvalidInput)
	}
	return s.store.ImportJobLink(ctx, input)
}

func (s *Service) RefreshSource(ctx context.Context, sourceID string) (RefreshResult, error) {
	return s.refreshSource(ctx, sourceID, false)
}

func (s *Service) refreshSource(ctx context.Context, sourceID string, scheduled bool) (RefreshResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	source, err := s.store.GetSource(ctx, sourceID)
	if err != nil {
		return RefreshResult{}, err
	}
	if !source.Enabled {
		return RefreshResult{}, fmt.Errorf("%w: source is disabled", ErrInvalidInput)
	}
	if source.SourceType == SourceManualLink {
		return RefreshResult{}, fmt.Errorf("%w: manual links are not fetched from external sites", ErrInvalidInput)
	}

	leaseID, err := s.store.BeginRefresh(ctx, sourceID, scheduled)
	if err != nil {
		return RefreshResult{}, err
	}
	recordFailure := func(refreshErr error) error {
		// Persist failures even when the fetch deadline or request has been cancelled.
		recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer recordCancel()
		if err := s.store.RecordRefreshFailure(recordCtx, source.ID, leaseID, refreshErr); err != nil {
			return errors.Join(refreshErr, fmt.Errorf("record refresh failure: %w", err))
		}
		return refreshErr
	}
	var listings []Listing
	pagesFetched := 0
	if source.SourceType == SourceJooble {
		var fetched JoobleFetchResult
		fetched, err = s.jooble.Fetch(ctx, source)
		listings, pagesFetched = fetched.Listings, fetched.PagesFetched
	} else {
		listings, err = s.fetcher.Fetch(ctx, source.SourceType, source.ExternalCompanyID)
	}
	var fetchErr error
	if err != nil {
		sourceErr := fmt.Errorf("%w: %w", ErrSourceUnavailable, err)
		if pagesFetched == 0 {
			return RefreshResult{}, recordFailure(sourceErr)
		}
		fetchErr = sourceErr
	}
	for index := range listings {
		if err := validateListing(&listings[index]); err != nil {
			sourceErr := fmt.Errorf("%w: invalid source data: %v", ErrSourceUnavailable, err)
			return RefreshResult{}, recordFailure(sourceErr)
		}
	}

	refreshedAt := s.now()
	saveCtx := ctx
	if fetchErr != nil {
		var saveCancel context.CancelFunc
		saveCtx, saveCancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer saveCancel()
	}
	if err := s.store.CompleteRefresh(saveCtx, source, leaseID, listings, refreshedAt, fetchErr); err != nil {
		return RefreshResult{}, recordFailure(fmt.Errorf("save refreshed jobs: %w", err))
	}
	return RefreshResult{
		SourceID: source.ID, JobsFetched: len(listings), RefreshedAt: refreshedAt,
		PagesFetched: pagesFetched, Partial: fetchErr != nil,
	}, fetchErr
}

func ValidateWebsiteURL(value *string) error {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	normalized, err := NormalizeHTTPSURL(*value)
	if err != nil {
		return fmt.Errorf("%w: website_url must be a valid HTTPS URL", ErrInvalidInput)
	}
	*value = normalized
	return nil
}

func NormalizeHTTPSURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid HTTPS URL")
	}
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), nil
}

func validateListing(listing *Listing) error {
	listing.ExternalID = strings.TrimSpace(listing.ExternalID)
	listing.Title = strings.TrimSpace(listing.Title)
	listing.Description = strings.TrimSpace(listing.Description)
	if listing.ExternalID == "" || len(listing.ExternalID) > 500 {
		return fmt.Errorf("%w: source returned a job without a valid id", ErrInvalidInput)
	}
	if listing.Title == "" || len(listing.Title) > 500 {
		return fmt.Errorf("%w: source returned a job without a valid title", ErrInvalidInput)
	}
	canonicalURL, err := NormalizeHTTPSURL(listing.CanonicalURL)
	if err != nil {
		return fmt.Errorf("%w: source returned an invalid job URL", ErrInvalidInput)
	}
	listing.CanonicalURL = canonicalURL
	if strings.TrimSpace(listing.ApplicationURL) == "" {
		listing.ApplicationURL = canonicalURL
	} else {
		listing.ApplicationURL, err = NormalizeHTTPSURL(listing.ApplicationURL)
		if err != nil {
			return fmt.Errorf("%w: source returned an invalid application URL", ErrInvalidInput)
		}
	}
	if listing.WorkplaceType == "" {
		listing.WorkplaceType = "unknown"
	}
	if listing.Location != nil {
		listing.Location = optionalString(*listing.Location)
	}
	if listing.EmploymentType != nil {
		listing.EmploymentType = optionalString(*listing.EmploymentType)
	}
	return nil
}
