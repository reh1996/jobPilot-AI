package discovery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	source               Source
	imported             JobLinkInput
	refreshFailed        bool
	refreshComplete      bool
	listings             []Listing
	leaseErr             error
	completionErr        error
	completionContextErr error
	jobFilters           JobFilters
	jobsListed           bool
	runsLimit            int
	sourceErr            error
}

func (s *fakeStore) UpdateSourceSettings(_ context.Context, _ string, input SourceSettingsInput) (Source, error) {
	if input.Enabled != nil {
		s.source.Enabled = *input.Enabled
	}
	if input.RefreshIntervalHours != nil {
		s.source.RefreshIntervalHours = *input.RefreshIntervalHours
	}
	if input.MaxPages != nil {
		s.source.MaxPages = *input.MaxPages
	}
	return s.source, nil
}
func (s *fakeStore) ListDueSourceIDs(context.Context) ([]string, error) { return nil, nil }
func (s *fakeStore) BeginRefresh(context.Context, string, bool) (string, error) {
	return "lease-id", s.leaseErr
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
func (s *fakeStore) CreateJoobleSource(_ context.Context, input JoobleSearchInput) (Source, error) {
	s.source.MaxPages = *input.MaxPages
	return s.source, nil
}
func (s *fakeStore) ListSources(context.Context) ([]Source, error) { return nil, nil }
func (s *fakeStore) GetSource(context.Context, string) (Source, error) {
	return s.source, s.sourceErr
}
func (s *fakeStore) ListJobs(_ context.Context, _, _ int, filters JobFilters) (JobPage, error) {
	s.jobFilters = filters
	s.jobsListed = true
	return JobPage{}, nil
}
func (s *fakeStore) ListSourceRuns(_ context.Context, _ string, limit int) ([]SourceRun, error) {
	s.runsLimit = limit
	return []SourceRun{}, nil
}
func (s *fakeStore) GetJob(context.Context, string) (Job, error) { return Job{}, nil }
func (s *fakeStore) ImportJobLink(_ context.Context, input JobLinkInput) (Job, error) {
	s.imported = input
	return Job{}, nil
}
func (s *fakeStore) RecordRefreshFailure(context.Context, string, string, error) error {
	s.refreshFailed = true
	return nil
}
func (s *fakeStore) CompleteRefresh(ctx context.Context, _ Source, _ string, listings []Listing, _ time.Time, refreshErr error) error {
	s.refreshComplete = true
	s.listings = listings
	s.completionErr = refreshErr
	s.completionContextErr = ctx.Err()
	return nil
}

type fakeFetcher struct {
	listings []Listing
	err      error
}

func (f fakeFetcher) Fetch(context.Context, string, string) ([]Listing, error) {
	return f.listings, f.err
}

func TestListJobsValidatesAndNormalizesFiltersBeforeStorage(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, fakeFetcher{}, nil)
	input := JobFilters{
		Search: " Company ", Title: " Backend ", Location: " Berlin ",
		SourceType: " jooble ", WorkplaceType: " unknown ", DescriptionKind: " snippet ",
	}
	if _, err := service.ListJobs(context.Background(), 25, 0, input); err != nil {
		t.Fatal(err)
	}
	want := JobFilters{Search: "Company", Title: "Backend", Location: "Berlin",
		SourceType: "jooble", WorkplaceType: "unknown", DescriptionKind: "snippet"}
	if store.jobFilters != want {
		t.Fatalf("normalized filters=%+v, want %+v", store.jobFilters, want)
	}
	if _, err := service.ListJobs(context.Background(), 25, 0, JobFilters{Title: strings.Repeat("x", 200)}); err != nil {
		t.Fatalf("exact text limit rejected: %v", err)
	}
	for _, invalid := range []JobFilters{
		{Search: strings.Repeat("x", 201)}, {Title: strings.Repeat("x", 201)},
		{Location: strings.Repeat("x", 201)}, {Title: "Bad\x00title"}, {Location: "Bad\x00location"},
		{Title: "Bad\xfftitle"},
		{SourceType: "linkedin"}, {WorkplaceType: "anywhere"}, {DescriptionKind: "verified"},
	} {
		store.jobsListed = false
		if _, err := service.ListJobs(context.Background(), 25, 0, invalid); !errors.Is(err, ErrInvalidInput) || store.jobsListed {
			t.Fatalf("invalid filters reached storage: %+v, error=%v", invalid, err)
		}
	}
}

func TestListSourceRunsValidatesLimitAndSourceExistence(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, fakeFetcher{}, nil)
	runs, err := service.ListSourceRuns(context.Background(), "source-1", 20)
	if err != nil || runs == nil || store.runsLimit != 20 {
		t.Fatalf("valid history request failed: limit=%d runs=%v err=%v", store.runsLimit, runs, err)
	}
	for _, limit := range []int{0, -1, 51} {
		store.runsLimit = 0
		if _, err := service.ListSourceRuns(context.Background(), "source-1", limit); !errors.Is(err, ErrInvalidInput) || store.runsLimit != 0 {
			t.Fatalf("limit %d reached storage: %v", limit, err)
		}
	}
	store.sourceErr = ErrNotFound
	if _, err := service.ListSourceRuns(context.Background(), "missing", 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown source=%v", err)
	}
}

func TestRefreshSourceRecordsFailureWithoutCompletingRefresh(t *testing.T) {
	store := &fakeStore{source: Source{ID: "source-id", SourceType: SourceLever, Enabled: true}}
	service := NewService(store, fakeFetcher{err: errors.New("HTTP 503")}, nil)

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
	}}}, nil)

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
	service := NewService(store, fakeFetcher{}, nil)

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
	service := NewService(&fakeStore{}, fakeFetcher{}, nil)
	for _, input := range []SourceInput{
		{SourceType: "linkedin", BoardID: "example"},
		{SourceType: SourceAshby, BoardID: "example/path"},
	} {
		if _, err := service.CreateSource(context.Background(), "company-id", input); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("CreateSource(%+v) error = %v, want invalid input", input, err)
		}

	}
}

func TestRefreshCannotCompleteWithoutLease(t *testing.T) {
	store := &fakeStore{
		source:   Source{ID: "source-id", SourceType: SourceLever, Enabled: true},
		leaseErr: ErrConflict,
	}
	service := NewService(store, fakeFetcher{}, nil)
	_, err := service.RefreshSource(context.Background(), "source-id")
	if !errors.Is(err, ErrConflict) || store.refreshComplete || store.refreshFailed {
		t.Fatalf("err=%v complete=%v failed=%v", err, store.refreshComplete, store.refreshFailed)
	}
}

func TestSourceSettingsValidateAndPreserveManualMode(t *testing.T) {
	store := &fakeStore{source: Source{SourceType: SourceGreenhouse, Enabled: true, RefreshIntervalHours: 6}}
	service := NewService(store, fakeFetcher{}, nil)
	interval := 0
	source, err := service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{RefreshIntervalHours: &interval})
	if err != nil || !source.Enabled || source.RefreshIntervalHours != 0 {
		t.Fatalf("manual-only setting: source=%+v err=%v", source, err)
	}
	for _, invalid := range []int{-1, 169} {
		_, err := service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{RefreshIntervalHours: &invalid})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("interval %d: %v", invalid, err)
		}
	}
	store.source.SourceType = SourceManualLink
	if _, err := service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{RefreshIntervalHours: &interval}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("manual link settings error=%v", err)
	}
}

func TestJooblePageSettingsAreEditableAndValidated(t *testing.T) {
	store := &fakeStore{source: Source{SourceType: SourceJooble}}
	service := NewService(store, fakeFetcher{}, nil)
	source, err := service.CreateJoobleSource(context.Background(), JoobleSearchInput{Keywords: "Go", Location: "Germany"})
	if err != nil || source.MaxPages != 1 {
		t.Fatalf("omitted page cap did not preserve one-page behavior: %+v %v", source, err)
	}
	pages := 5
	source, err = service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{MaxPages: &pages})
	if err != nil || source.MaxPages != 5 {
		t.Fatalf("page-only edit failed: %+v %v", source, err)
	}
	for _, invalid := range []int{0, 6} {
		if _, err := service.CreateJoobleSource(context.Background(), JoobleSearchInput{Keywords: "Go", Location: "Germany", MaxPages: &invalid}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid creation cap %d: %v", invalid, err)
		}
		if _, err := service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{MaxPages: &invalid}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid update cap %d: %v", invalid, err)
		}
	}
	store.source.SourceType = SourceGreenhouse
	if _, err := service.UpdateSourceSettings(context.Background(), "source-id", SourceSettingsInput{MaxPages: &pages}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("company board accepted Jooble settings: %v", err)
	}
}

func TestJooblePartialRefreshPersistsPagesEvenAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		if requests == 1 {
			writeJooblePage(t, w, 1, 20, 500)
		} else {
			cancel()
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	fetcher := NewJoobleFetcher("synthetic-key", &fakeJoobleBudget{})
	fetcher.endpoint = server.URL
	source := joobleTestSource()
	source.ID, source.Enabled, source.MaxPages = "source-id", true, 5
	store := &fakeStore{source: source}
	service := NewService(store, fakeFetcher{}, fetcher)
	result, err := service.RefreshSource(ctx, source.ID)
	if !errors.Is(err, ErrSourceUnavailable) || !result.Partial || result.PagesFetched != 1 || result.JobsFetched != 20 ||
		!store.refreshComplete || store.refreshFailed || store.completionErr == nil || store.completionContextErr != nil {
		t.Fatalf("partial result=%+v err=%v stored=%+v", result, err, store)
	}
}
