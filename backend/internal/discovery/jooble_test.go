package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeJoobleBudget struct {
	used    int
	blocked bool
}

func (b *fakeJoobleBudget) ReserveJoobleRequest(context.Context) error {
	if b.blocked || b.used >= 100 {
		return ErrJoobleQuota
	}
	b.used++
	return nil
}
func (b *fakeJoobleBudget) BlockJoobleRequests(context.Context) error { b.blocked = true; return nil }

func joobleTestSource() Source {
	keywords, location := "Software Engineer", "Germany"
	return Source{SourceType: SourceJooble, SearchKeywords: &keywords, SearchLocation: &location, MaxPages: 1}
}

func TestJoobleSearchSendsOneBudgetedPageAndPreservesSnippetProvenance(t *testing.T) {
	budget := &fakeJoobleBudget{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/synthetic-key" {
			t.Errorf("unexpected request method/path")
		}
		var body struct {
			Keywords string `json:"keywords"`
			Location string `json:"location"`
			Page     int    `json:"page"`
			Results  int    `json:"ResultOnPage"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Keywords != "Software Engineer" || body.Location != "Germany" || body.Page != 1 || body.Results != 20 {
			t.Errorf("unexpected search=%+v", body)
		}
		_, _ = w.Write([]byte(`{"totalCount":300,"jobs":[{"id":123,"title":"Software Engineer","company":"Synthetic Employer","location":"Berlin","snippet":"<p>Build &amp; ship</p>","salary":"60000 - 80000 EUR","source":"Example Portal","type":"Full-time","link":"https://de.jooble.org/jdp/123"}]}`))
	}))
	defer server.Close()
	fetcher := NewJoobleFetcher("synthetic-key", budget)
	fetcher.endpoint = server.URL
	result, err := fetcher.Fetch(context.Background(), joobleTestSource())
	listings := result.Listings
	if err != nil {
		t.Fatal(err)
	}
	if budget.used != 1 || len(listings) != 1 {
		t.Fatalf("used=%d listings=%d", budget.used, len(listings))
	}
	job := listings[0]
	if job.CompanyName != "Synthetic Employer" || job.DescriptionKind != "snippet" || job.Description != "Build & ship" ||
		job.SalaryText == nil || *job.SalaryText != "60000 - 80000 EUR" || job.SalaryMinMinor != nil ||
		job.ProviderSource == nil || *job.ProviderSource != "Example Portal" || job.PublishedAt != nil {
		t.Fatalf("unexpected normalization=%+v", job)
	}
}

func TestJoobleQuotaAndMissingKeyDoNotMakeHTTPRequests(t *testing.T) {
	budget := &fakeJoobleBudget{used: 100}
	fetcher := NewJoobleFetcher("", budget)
	if _, err := fetcher.Fetch(context.Background(), joobleTestSource()); !errors.Is(err, ErrJoobleNotConfigured) {
		t.Fatalf("missing key=%v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("HTTP request exceeded budget") }))
	defer server.Close()
	fetcher.key = "synthetic-key"
	fetcher.endpoint = server.URL
	if _, err := fetcher.Fetch(context.Background(), joobleTestSource()); !errors.Is(err, ErrJoobleQuota) {
		t.Fatalf("exhausted budget=%v", err)
	}
}

func TestJoobleAcceptsSignedIDsAndUnknownEmployers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"totalCount":1,"jobs":[{"id":-123,"title":"Software Engineer","company":"","snippet":"A snippet","link":"https://de.jooble.org/jdp/-123"}]}`))
	}))
	defer server.Close()
	fetcher := NewJoobleFetcher("synthetic-key", &fakeJoobleBudget{})
	fetcher.endpoint = server.URL
	result, err := fetcher.Fetch(context.Background(), joobleTestSource())
	listings := result.Listings
	if err != nil || len(listings) != 1 || listings[0].ExternalID != "-123" || listings[0].CompanyName != "" {
		t.Fatalf("signed ID or unknown employer rejected: %+v %v", listings, err)
	}
}

func TestJoobleRejectsMalformedResponsesAndBlocksAfter429(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		body   string
		quota  bool
	}{
		{"missing jobs", 200, `{"totalCount":10}`, false},
		{"invalid listing", 200, `{"totalCount":1,"jobs":[{"id":1,"title":"","link":"https://de.jooble.org/jdp/1"}]}`, false},
		{"permission denied", 403, `{"error":"synthetic-key"}`, false},
		{"rate limited", 429, `{"error":"synthetic-key"}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests++
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			budget := &fakeJoobleBudget{}
			fetcher := NewJoobleFetcher("synthetic-key", budget)
			fetcher.endpoint = server.URL
			_, err := fetcher.Fetch(context.Background(), joobleTestSource())
			if err == nil || strings.Contains(err.Error(), "synthetic-key") || budget.used != 1 {
				t.Fatalf("unsafe error or accounting: err=%v used=%d", err, budget.used)
			}
			if test.name == "invalid listing" && errors.Is(err, ErrInvalidInput) {
				t.Fatal("invalid provider data was classified as invalid client input")
			}
			if test.quota {
				if !errors.Is(err, ErrJoobleQuota) || !budget.blocked {
					t.Fatalf("rate limit=%v blocked=%v", err, budget.blocked)
				}
				_, _ = fetcher.Fetch(context.Background(), joobleTestSource())
				if requests != 1 {
					t.Fatal("made another HTTP request after provider blocked key")
				}
			}
		})
	}
}

type joobleFailingTransport struct{}

func (joobleFailingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("transport failure containing synthetic-key")
}

func TestJoobleNetworkErrorsNeverExposeCredential(t *testing.T) {
	fetcher := NewJoobleFetcher("synthetic-key", &fakeJoobleBudget{})
	fetcher.client.Transport = joobleFailingTransport{}
	_, err := fetcher.Fetch(context.Background(), joobleTestSource())
	if err == nil || strings.Contains(err.Error(), "synthetic-key") || strings.Contains(err.Error(), "/api/") {
		t.Fatalf("credential-bearing network error=%v", err)
	}
}

func TestJoobleNeverFollowsRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("redirect target was contacted") }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	fetcher := NewJoobleFetcher("synthetic-key", &fakeJoobleBudget{})
	fetcher.endpoint = server.URL
	if _, err := fetcher.Fetch(context.Background(), joobleTestSource()); err == nil {
		t.Fatal("redirect accepted")
	}
}

func writeJooblePage(t *testing.T, w http.ResponseWriter, start, count, total int) {
	t.Helper()
	jobs := make([]map[string]any, 0, count)
	for id := start; id < start+count; id++ {
		jobs = append(jobs, map[string]any{
			"id": id, "title": fmt.Sprintf("Synthetic Engineer %d", id),
			"company": "Synthetic Employer", "snippet": "Build services.",
			"link": fmt.Sprintf("https://de.jooble.org/jdp/%d", id),
		})
	}
	if err := json.NewEncoder(w).Encode(map[string]any{"totalCount": total, "jobs": jobs}); err != nil {
		t.Error(err)
	}
}

func TestJooblePaginationCapsDeduplicatesAndStopsAtEnd(t *testing.T) {
	for _, test := range []struct {
		name       string
		maxPages   int
		secondSize int
		total      int
		wantPages  int
		wantJobs   int
	}{
		{"five-page cap", 5, 20, 500, 5, 100},
		{"overlap and short last page", 5, 10, 500, 2, 25},
		{"reported total reached", 5, 20, 20, 1, 20},
		{"empty last page", 5, 0, 500, 2, 20},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct{ Page int }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				requests++
				if body.Page != requests {
					t.Errorf("page=%d request=%d", body.Page, requests)
				}
				start, count := (body.Page-1)*20+1, 20
				if body.Page == 2 && test.secondSize != 20 {
					start, count = 16, test.secondSize
				}
				writeJooblePage(t, w, start, count, test.total)
			}))
			defer server.Close()
			budget := &fakeJoobleBudget{}
			fetcher := NewJoobleFetcher("synthetic-key", budget)
			fetcher.endpoint = server.URL
			source := joobleTestSource()
			source.MaxPages = test.maxPages
			result, err := fetcher.Fetch(context.Background(), source)
			if err != nil || result.PagesFetched != test.wantPages || len(result.Listings) != test.wantJobs ||
				budget.used != test.wantPages || requests != test.wantPages {
				t.Fatalf("result=%+v err=%v budget=%d requests=%d", result, err, budget.used, requests)
			}
		})
	}
}

func TestJooblePreservesOnlyValidEarlierPagesOnFailure(t *testing.T) {
	for _, failure := range []string{"local quota", "provider quota", "malformed page", "invalid listing", "repeated page"} {
		t.Run(failure, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests++
				if requests == 1 || failure == "repeated page" {
					writeJooblePage(t, w, 1, 20, 500)
					return
				}
				switch failure {
				case "provider quota":
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte("synthetic-key"))
				case "malformed page":
					_, _ = w.Write([]byte(`{"totalCount":500}`))
				case "invalid listing":
					_, _ = w.Write([]byte(`{"totalCount":500,"jobs":[{"id":21,"title":"","link":"https://de.jooble.org/jdp/21"}]}`))
				default:
					t.Error("unexpected outbound request after local quota exhaustion")
				}
			}))
			defer server.Close()
			budget := &fakeJoobleBudget{}
			if failure == "local quota" {
				budget.used = 99
			}
			fetcher := NewJoobleFetcher("synthetic-key", budget)
			fetcher.endpoint = server.URL
			source := joobleTestSource()
			source.MaxPages = 5
			result, err := fetcher.Fetch(context.Background(), source)
			if err == nil || len(result.Listings) != 20 || strings.Contains(err.Error(), "synthetic-key") {
				t.Fatalf("unsafe partial result=%+v error=%v", result, err)
			}
			wantRequests, wantPages := 2, 1
			if failure == "local quota" {
				wantRequests = 1
			}
			if failure == "repeated page" {
				wantPages = 2
			}
			if requests != wantRequests || result.PagesFetched != wantPages {
				t.Fatalf("requests=%d pages=%d", requests, result.PagesFetched)
			}
			if (failure == "local quota" || failure == "provider quota") && !errors.Is(err, ErrJoobleQuota) {
				t.Fatalf("quota type was lost: %v", err)
			}
		})
	}
}
