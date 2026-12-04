package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"jobpilot-ai/backend/internal/discovery"
)

type fakeDatabase struct {
	err error
}

func (db fakeDatabase) PingContext(context.Context) error {
	return db.err
}

type filteredJobsAPI struct {
	discoveryAPI
	filters discovery.JobFilters
	limit   int
	offset  int
}

func (a *filteredJobsAPI) ListJobs(_ context.Context, limit, offset int, filters discovery.JobFilters) (discovery.JobPage, error) {
	a.filters, a.limit, a.offset = filters, limit, offset
	return discovery.JobPage{Items: []discovery.Job{}, Total: 0, Limit: limit, Offset: offset}, nil
}

func TestListJobsForwardsIndependentFiltersAndPagination(t *testing.T) {
	api := &filteredJobsAPI{}
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/jobs?limit=1&offset=2&q=Company&title=Backend&location=Berlin&source_type=jooble&workplace_type=remote&description_kind=snippet", nil)
	response := httptest.NewRecorder()
	NewHandler(fakeDatabase{}, api).ServeHTTP(response, request)
	want := discovery.JobFilters{Search: "Company", Title: "Backend", Location: "Berlin",
		SourceType: "jooble", WorkplaceType: "remote", DescriptionKind: "snippet"}
	if response.Code != http.StatusOK || api.filters != want || api.limit != 1 || api.offset != 2 {
		t.Fatalf("response=%d, filters=%+v, limit=%d, offset=%d", response.Code, api.filters, api.limit, api.offset)
	}
	var page discovery.JobPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Items == nil || page.Limit != 1 || page.Offset != 2 {
		t.Fatalf("invalid filtered response shape: %+v, error=%v", page, err)
	}
}

type runsAPI struct {
	discoveryAPI
	sourceID string
	limit    int
}

func (a *runsAPI) ListSourceRuns(_ context.Context, sourceID string, limit int) ([]discovery.SourceRun, error) {
	a.sourceID, a.limit = sourceID, limit
	return []discovery.SourceRun{}, nil
}

func TestListSourceRunsRouteForwardsLimitAndValidatesID(t *testing.T) {
	api := &runsAPI{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sources/123e4567-e89b-12d3-a456-426614174000/runs?limit=5", nil)
	response := httptest.NewRecorder()
	NewHandler(fakeDatabase{}, api).ServeHTTP(response, request)
	if response.Code != http.StatusOK || api.sourceID != "123e4567-e89b-12d3-a456-426614174000" || api.limit != 5 {
		t.Fatalf("response=%d sourceID=%q limit=%d", response.Code, api.sourceID, api.limit)
	}
	var body struct {
		Items []discovery.SourceRun `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Items == nil {
		t.Fatalf("invalid run list shape: %s err=%v", response.Body.String(), err)
	}
	response = httptest.NewRecorder()
	NewHandler(fakeDatabase{}, api).ServeHTTP(response,
		httptest.NewRequest(http.MethodGet, "/api/v1/sources/not-a-uuid/runs", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid id response=%d", response.Code)
	}
}

func TestHealthDoesNotDependOnDatabase(t *testing.T) {
	response := httptest.NewRecorder()
	NewHandler(fakeDatabase{err: errors.New("database down")}, nil).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
	)
	if response.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestReadinessRequiresDatabase(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "ready", want: http.StatusOK},
		{name: "database unavailable", err: errors.New("connection refused"), want: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			NewHandler(fakeDatabase{err: test.err}, nil).ServeHTTP(
				response,
				httptest.NewRequest(http.MethodGet, "/readyz", nil),
			)
			if response.Code != test.want {
				t.Fatalf("readiness status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

type partialRefreshAPI struct {
	discoveryAPI
	err error
}

func (a partialRefreshAPI) RefreshSource(context.Context, string) (discovery.RefreshResult, error) {
	return discovery.RefreshResult{JobsFetched: 20, PagesFetched: 1, Partial: true}, a.err
}

func TestPartialRefreshReturnsErrorAndPersistedCounts(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{discovery.ErrJoobleQuota, http.StatusTooManyRequests},
		{discovery.ErrSourceUnavailable, http.StatusBadGateway},
	} {
		response := httptest.NewRecorder()
		NewHandler(fakeDatabase{}, partialRefreshAPI{err: test.err}).ServeHTTP(response,
			httptest.NewRequest(http.MethodPost, "/api/v1/sources/00000000-0000-0000-0000-000000000001/refresh", nil))
		var body struct {
			Code          string                  `json:"code"`
			PartialResult discovery.RefreshResult `json:"partial_result"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != test.status || body.Code != "source_partial" || !body.PartialResult.Partial ||
			body.PartialResult.JobsFetched != 20 || body.PartialResult.PagesFetched != 1 {
			t.Fatalf("partial response=%d %+v", response.Code, body)
		}
	}
}

func TestAlertPreviewAcceptsRawTextAndEnforcesInputLimits(t *testing.T) {
	for _, test := range []struct {
		format string
		body   string
		status int
	}{
		{"text/plain; charset=utf-8", "Synthetic job https://example.test/jobs/42", 200},
		{"message/rfc822", "Subject: Synthetic alert\r\n\r\nhttps://example.test/jobs/42", 200},
		{"application/json", "{}", 415},
		{"text/plain", strings.Repeat("x", discovery.MaxAlertBytes+1), 413},
		{"message/rfc822", "PRIVATE-SECRET malformed email", 400},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/alerts/preview", strings.NewReader(test.body))
		request.Header.Set("Content-Type", test.format)
		response := httptest.NewRecorder()
		NewHandler(fakeDatabase{}, partialRefreshAPI{}).ServeHTTP(response, request)
		if response.Code != test.status || strings.Contains(response.Body.String(), "PRIVATE-SECRET") {
			t.Fatalf("preview status=%d body=%s", response.Code, response.Body.String())
		}
		if test.status == 200 {
			var preview discovery.AlertPreview
			if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || len(preview.Links) != 1 || preview.Warnings == nil {
				t.Fatalf("invalid preview shape=%+v err=%v", preview, err)
			}
		}
	}
}

type duplicateAlertAPI struct{ discoveryAPI }

func (duplicateAlertAPI) ImportJobLink(context.Context, discovery.JobLinkInput) (discovery.Job, error) {
	return discovery.Job{}, discovery.ErrConflict
}

func TestReviewedAlertDuplicateHasExplicitConflictResponse(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/import-link", strings.NewReader(`{"import_method":"email_alert","title":"Synthetic","company_name":"Synthetic","canonical_url":"https://example.test/jobs/42"}`))
	response := httptest.NewRecorder()
	NewHandler(fakeDatabase{}, duplicateAlertAPI{}).ServeHTTP(response, request)
	var body apiError
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusConflict || body.Code != "duplicate_job" {
		t.Fatalf("duplicate response=%d %+v", response.Code, body)
	}
}
