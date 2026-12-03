package discovery

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Store interface {
	ListCompanies(context.Context) ([]Company, error)
	CreateCompany(context.Context, CompanyInput) (Company, error)
	UpdateCompany(context.Context, string, CompanyInput) (Company, error)
	DeleteCompany(context.Context, string) error
	CreateSource(context.Context, string, SourceInput) (Source, error)
	ListSources(context.Context) ([]Source, error)
	GetSource(context.Context, string) (Source, error)
	ListJobs(context.Context, int, int, string) (JobPage, error)
	GetJob(context.Context, string) (Job, error)
	ImportJobLink(context.Context, JobLinkInput) (Job, error)
	RecordRefreshFailure(context.Context, string, error) error
	CompleteRefresh(context.Context, Source, []Listing, time.Time) error
}

type Service struct {
	store   Store
	fetcher Fetcher
	now     func() time.Time
}

var boardIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)

func NewService(store Store, fetcher Fetcher) *Service {
	return &Service{store: store, fetcher: fetcher, now: func() time.Time { return time.Now().UTC() }}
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

func (s *Service) ListJobs(ctx context.Context, limit, offset int, search string) (JobPage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return JobPage{}, fmt.Errorf("%w: pagination is outside the supported range", ErrInvalidInput)
	}
	search = strings.TrimSpace(search)
	if len(search) > 200 {
		return JobPage{}, fmt.Errorf("%w: search query exceeds 200 characters", ErrInvalidInput)
	}
	return s.store.ListJobs(ctx, limit, offset, search)
}

func (s *Service) GetJob(ctx context.Context, id string) (Job, error) {
	return s.store.GetJob(ctx, id)
}

func (s *Service) ImportJobLink(ctx context.Context, input JobLinkInput) (Job, error) {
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
	return s.store.ImportJobLink(ctx, input)
}

func (s *Service) RefreshSource(ctx context.Context, sourceID string) (RefreshResult, error) {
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

	listings, err := s.fetcher.Fetch(ctx, source.SourceType, source.ExternalCompanyID)
	if err != nil {
		sourceErr := fmt.Errorf("%w: %v", ErrSourceUnavailable, err)
		recordErr := s.store.RecordRefreshFailure(ctx, source.ID, sourceErr)
		if recordErr != nil {
			return RefreshResult{}, errors.Join(sourceErr, fmt.Errorf("record refresh failure: %w", recordErr))
		}
		return RefreshResult{}, sourceErr
	}
	for index := range listings {
		if err := validateListing(&listings[index]); err != nil {
			sourceErr := fmt.Errorf("%w: invalid source data: %v", ErrSourceUnavailable, err)
			recordErr := s.store.RecordRefreshFailure(ctx, source.ID, sourceErr)
			if recordErr != nil {
				return RefreshResult{}, errors.Join(sourceErr, fmt.Errorf("record refresh failure: %w", recordErr))
			}
			return RefreshResult{}, sourceErr
		}
	}

	refreshedAt := s.now()
	if err := s.store.CompleteRefresh(ctx, source, listings, refreshedAt); err != nil {
		return RefreshResult{}, fmt.Errorf("save refreshed jobs: %w", err)
	}
	return RefreshResult{SourceID: source.ID, JobsFetched: len(listings), RefreshedAt: refreshedAt}, nil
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
