package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFetchGreenhouseNormalizesListing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/boards/acme/jobs" || r.URL.Query().Get("content") != "true" {
			t.Fatalf("unexpected Greenhouse request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"jobs":[{"id":42,"title":" Backend Engineer ","content":"<p>Build &amp; ship</p>","absolute_url":"https://boards.greenhouse.io/acme/jobs/42","location":{"name":"Berlin"}}]}`))
	}))
	defer server.Close()

	fetcher := NewHTTPFetcherWithEndpoints(server.Client(), Endpoints{Greenhouse: server.URL})
	listings, err := fetcher.Fetch(context.Background(), SourceGreenhouse, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 {
		t.Fatalf("got %d listings, want 1", len(listings))
	}
	got := listings[0]
	if got.ExternalID != "42" || got.Title != "Backend Engineer" || got.Description != "Build & ship" {
		t.Fatalf("unexpected normalized listing: %+v", got)
	}
	if got.Location == nil || *got.Location != "Berlin" || got.WorkplaceType != "unknown" {
		t.Fatalf("unexpected location/workplace: %+v", got)
	}
}

func TestFetchGreenhouseDecodesEscapedHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jobs":[{"id":42,"title":"Backend Engineer","content":"&lt;p&gt;Build &amp;amp; ship &amp;lt;Go&amp;gt;&lt;/p&gt;","absolute_url":"https://boards.greenhouse.io/acme/jobs/42"}]}`))
	}))
	defer server.Close()

	fetcher := NewHTTPFetcherWithEndpoints(server.Client(), Endpoints{Greenhouse: server.URL})
	listings, err := fetcher.Fetch(context.Background(), SourceGreenhouse, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 || listings[0].Description != "Build & ship <Go>" {
		t.Fatalf("unexpected decoded listings: %+v", listings)
	}
}

func TestFetchLeverFollowsPagesAndNormalizesSalary(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/v0/postings/example" || r.URL.Query().Get("mode") != "json" {
			t.Fatalf("unexpected Lever request: %s", r.URL.String())
		}
		skip := r.URL.Query().Get("skip")
		if skip == "0" {
			_, _ = w.Write([]byte(leverPage(0, leverPageSize)))
			return
		}
		if skip == "100" {
			_, _ = w.Write([]byte(leverPage(100, 1)))
			return
		}
		t.Fatalf("unexpected page offset %q", skip)
	}))
	defer server.Close()

	fetcher := NewHTTPFetcherWithEndpoints(server.Client(), Endpoints{Lever: server.URL})
	listings, err := fetcher.Fetch(context.Background(), SourceLever, "example")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || len(listings) != 101 {
		t.Fatalf("requests=%d listings=%d, want 2 and 101", requests, len(listings))
	}
	last := listings[len(listings)-1]
	if last.ExternalID != "job-100" || last.SalaryMinMinor == nil || *last.SalaryMinMinor != 6000000 {
		t.Fatalf("unexpected last listing: %+v", last)
	}
	if last.WorkplaceType != "remote" || last.Location == nil || *last.Location != "Berlin" {
		t.Fatalf("unexpected workplace/location: %+v", last)
	}
}

func leverPage(start, count int) string {
	items := make([]map[string]any, 0, count)
	for index := start; index < start+count; index++ {
		items = append(items, map[string]any{
			"id":               fmt.Sprintf("job-%d", index),
			"text":             fmt.Sprintf("Role %d", index),
			"descriptionPlain": "Go services",
			"hostedUrl":        fmt.Sprintf("https://jobs.lever.co/example/job-%d", index),
			"applyUrl":         fmt.Sprintf("https://jobs.lever.co/example/job-%d/apply", index),
			"workplaceType":    "remote",
			"categories":       map[string]string{"location": "Berlin", "commitment": "Full-time"},
			"salaryRange":      map[string]any{"currency": "EUR", "interval": "yearly", "min": 60000.0, "max": 80000.0},
		})
	}
	body, _ := json.Marshal(items)
	return string(body)
}

func TestFetchAshbyNormalizesSalaryAndPublishedAt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/posting-api/job-board/Acme" || r.URL.Query().Get("includeCompensation") != "true" {
			t.Fatalf("unexpected Ashby request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"jobs":[{"id":"job-1","title":"AI Engineer","location":"Germany (Remote)","workplaceType":"Remote","employmentType":"FullTime","descriptionPlain":"Build models","publishedAt":"2026-01-02T03:04:05Z","jobUrl":"https://jobs.ashbyhq.com/Acme/job-1","applyUrl":"https://jobs.ashbyhq.com/Acme/job-1/application","compensation":{"summaryComponents":[{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"EUR","minValue":60000,"maxValue":90000}]}}]}`))
	}))
	defer server.Close()

	fetcher := NewHTTPFetcherWithEndpoints(server.Client(), Endpoints{Ashby: server.URL})
	listings, err := fetcher.Fetch(context.Background(), SourceAshby, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 {
		t.Fatalf("got %d listings, want 1", len(listings))
	}
	got := listings[0]
	if got.WorkplaceType != "remote" || got.SalaryCurrency == nil || *got.SalaryCurrency != "EUR" {
		t.Fatalf("unexpected normalized fields: %+v", got)
	}
	if got.SalaryMinMinor == nil || *got.SalaryMinMinor != 6000000 || got.PublishedAt == nil {
		t.Fatalf("unexpected compensation or publication time: %+v", got)
	}
}

func TestFetcherRejectsUnsupportedSourceAndCrossHostRedirect(t *testing.T) {
	fetcher := NewHTTPFetcher()
	if _, err := fetcher.Fetch(context.Background(), SourceManualLink, "user-submitted"); err == nil {
		t.Fatal("manual links must not be fetched")
	}

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("cross-host redirect target must not be contacted")
	}))
	defer target.Close()
	targetURL, err := url.Parse(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirect.Close()

	redirectFetcher := NewHTTPFetcherWithEndpoints(redirect.Client(), Endpoints{Greenhouse: redirect.URL})
	_, err = redirectFetcher.Fetch(context.Background(), SourceGreenhouse, "acme")
	if err == nil {
		t.Fatal("expected cross-host redirect to be rejected")
	}
	if !strings.HasPrefix(targetURL.Host, "127.0.0.1:") {
		t.Fatalf("unexpected test host: %s", targetURL.Host)
	}
}

func TestFetcherRejectsMissingArraysInsteadOfReportingAnEmptyBoard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`null`))
	}))
	defer server.Close()
	fetcher := NewHTTPFetcherWithEndpoints(server.Client(), Endpoints{Greenhouse: server.URL, Lever: server.URL, Ashby: server.URL})
	for _, sourceType := range []string{SourceGreenhouse, SourceLever, SourceAshby} {
		if _, err := fetcher.Fetch(context.Background(), sourceType, "example"); err == nil {
			t.Errorf("%s accepted a missing array", sourceType)
		}
	}
}
