package discovery

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	source          Source
	imported        JobLinkInput
	refreshFailed   bool
	refreshComplete bool
	listings        []Listing
}

func (s *fakeStore) ListCompanies(context.Context) ([]Company, error) { return nil, nil }
func (s *fakeStore) CreateCompany(context.Context, CompanyInput) (Company, error) {
	return Company{}, nil
}
func (s *fakeStore) UpdateCompany(context.Context, string, CompanyInput) (Company, error) {
	return Company{}, nil
}
func (s *fakeStore) DeleteCompany(context.Context, string) error { return nil }
func (s *fakeStore) CreateSource(context.Context, string, SourceInput) (Source, error) {
	return Source{}, nil
}
func (s *fakeStore) ListSources(context.Context) ([]Source, error) { return nil, nil }
func (s *fakeStore) GetSource(context.Context, string) (Source, error) {
	return s.source, nil
}
func (s *fakeStore) ListJobs(context.Context, int, int, string) (JobPage, error) {
	return JobPage{}, nil
}
func (s *fakeStore) GetJob(context.Context, string) (Job, error) { return Job{}, nil }
func (s *fakeStore) ImportJobLink(_ context.Context, input JobLinkInput) (Job, error) {
	s.imported = input
	return Job{}, nil
}
func (s *fakeStore) RecordRefreshFailure(context.Context, string, error) error {
	s.refreshFailed = true
	return nil
}
func (s *fakeStore) CompleteRefresh(_ context.Context, _ Source, listings []Listing, _ time.Time) error {
	s.refreshComplete = true
	s.listings = listings
	return nil
}

type fakeFetcher struct {
	listings []Listing
	err      error
}

func (f fakeFetcher) Fetch(context.Context, string, string) ([]Listing, error) {
	return f.listings, f.err
}

func TestRefreshSourceRecordsFailureWithoutCompletingRefresh(t *testing.T) {
	store := &fakeStore{source: Source{ID: "source-id", SourceType: SourceLever, Enabled: true}}
	service := NewService(store, fakeFetcher{err: errors.New("HTTP 503")})

	_, err := service.RefreshSource(context.Background(), store.source.ID)
	if !errors.Is(err, ErrSourceUnavailable) {
		t.Fatalf("refresh error = %v, want source unavailable", err)
	}
	if !store.refreshFailed || store.refreshComplete {
		t.Fatalf("failure=%v completion=%v, want only failure recorded", store.refreshFailed, store.refreshComplete)
	}
}

func TestRefreshSourceNormalizesBeforePersisting(t *testing.T) {
	companyID := "company-id"
	store := &fakeStore{source: Source{
		ID: "source-id", CompanyID: &companyID, SourceType: SourceGreenhouse, Enabled: true,
	}}
	service := NewService(store, fakeFetcher{listings: []Listing{{
		ExternalID: "42", Title: " Engineer ",
		CanonicalURL:  "https://BOARDS.GREENHOUSE.IO/acme/jobs/42#apply",
		WorkplaceType: "",
	}}})

	result, err := service.RefreshSource(context.Background(), store.source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.JobsFetched != 1 || !store.refreshComplete {
		t.Fatalf("result=%+v complete=%v", result, store.refreshComplete)
	}
	got := store.listings[0]
	if got.Title != "Engineer" || got.CanonicalURL != "https://boards.greenhouse.io/acme/jobs/42" ||
		got.ApplicationURL != got.CanonicalURL || got.WorkplaceType != "unknown" {
		t.Fatalf("listing was not normalized: %+v", got)
	}
}

func TestImportJobLinkOnlyAcceptsHTTPSAndStoresUserProvidedSource(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, fakeFetcher{})

	_, err := service.ImportJobLink(context.Background(), JobLinkInput{
		Title: "Backend Engineer", CompanyName: "Example", CanonicalURL: "https://linkedin.com/jobs/view/42#details",
	})
	if err != nil {
		t.Fatal(err)
	}
	if store.imported.CanonicalURL != "https://linkedin.com/jobs/view/42" ||
		store.imported.ApplicationURL != store.imported.CanonicalURL {
		t.Fatalf("unexpected stored user link: %+v", store.imported)
	}

	_, err = service.ImportJobLink(context.Background(), JobLinkInput{
		Title: "Bad URL", CompanyName: "Example", CanonicalURL: "javascript:alert(1)",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("error = %v, want invalid input", err)
	}
}

func TestCreateSourceRejectsUnsupportedTypesAndBoardIDs(t *testing.T) {
	service := NewService(&fakeStore{}, fakeFetcher{})
	for _, input := range []SourceInput{
		{SourceType: "linkedin", BoardID: "example"},
		{SourceType: SourceAshby, BoardID: "example/path"},
	} {
		if _, err := service.CreateSource(context.Background(), "company-id", input); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("CreateSource(%+v) error = %v, want invalid input", input, err)
		}
	}
}
