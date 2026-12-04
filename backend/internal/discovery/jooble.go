package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrJoobleNotConfigured = errors.New("German Jooble API key is not configured")
	ErrJoobleQuota         = errors.New("Jooble daily request budget is exhausted or blocked until midnight UTC")
)

type JoobleBudget interface {
	ReserveJoobleRequest(context.Context) error
	BlockJoobleRequests(context.Context) error
}

type JoobleFetcher struct {
	key      string
	budget   JoobleBudget
	client   *http.Client
	endpoint string
}

type JoobleFetchResult struct {
	Listings     []Listing
	PagesFetched int
}

func NewJoobleFetcher(key string, budget JoobleBudget) *JoobleFetcher {
	return &JoobleFetcher{
		key: key, budget: budget, endpoint: "https://de.jooble.org",
		client: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (f *JoobleFetcher) Fetch(ctx context.Context, source Source) (JoobleFetchResult, error) {
	result := JoobleFetchResult{Listings: make([]Listing, 0)}
	if f == nil || f.key == "" {
		return result, ErrJoobleNotConfigured
	}
	if source.SearchKeywords == nil || source.SearchLocation == nil {
		return result, fmt.Errorf("%w: Jooble source is missing its search parameters", ErrInvalidInput)
	}
	if source.MaxPages < 1 || source.MaxPages > 5 {
		return result, fmt.Errorf("%w: Jooble page limit must be between 1 and 5", ErrInvalidInput)
	}
	seenIDs := make(map[string]bool)
	seenURLs := make(map[string]bool)
	rawCount := 0
	for page := 1; page <= source.MaxPages; page++ {
		listings, total, err := f.fetchPage(ctx, source, page)
		if err != nil {
			return result, fmt.Errorf("Jooble page %d: %w", page, err)
		}
		result.PagesFetched++
		previousCount := len(result.Listings)
		for _, listing := range listings {
			if seenIDs[listing.ExternalID] || seenURLs[listing.CanonicalURL] {
				continue
			}
			seenIDs[listing.ExternalID] = true
			seenURLs[listing.CanonicalURL] = true
			result.Listings = append(result.Listings, listing)
		}
		rawCount += len(listings)
		if page > 1 && len(listings) > 0 && len(result.Listings) == previousCount {
			return result, fmt.Errorf("Jooble page %d repeated previously retrieved listings; pagination stopped", page)
		}
		if len(listings) < 20 || rawCount >= total {
			break
		}
	}
	return result, nil
}

func (f *JoobleFetcher) fetchPage(ctx context.Context, source Source, page int) ([]Listing, int, error) {
	body, err := json.Marshal(struct {
		Keywords       string `json:"keywords"`
		Location       string `json:"location"`
		Page           int    `json:"page"`
		ResultsPerPage int    `json:"ResultOnPage"`
	}{*source.SearchKeywords, *source.SearchLocation, page, 20})
	if err != nil {
		return nil, 0, fmt.Errorf("encode Jooble search: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(f.endpoint, "/")+"/api/"+url.PathEscape(f.key), bytes.NewReader(body))
	if err != nil {
		return nil, 0, errors.New("cannot construct Jooble request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if err := f.budget.ReserveJoobleRequest(ctx); err != nil {
		return nil, 0, err
	}
	response, err := f.client.Do(request)
	if err != nil {
		// net/http errors include the credential-bearing URL; never return or log it.
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("Jooble request failed: network error or timeout")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := f.budget.BlockJoobleRequests(recordCtx); err != nil {
			return nil, 0, errors.Join(ErrJoobleQuota, fmt.Errorf("persist Jooble rate limit: %w", err))
		}
		return nil, 0, ErrJoobleQuota
	}
	if response.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("Jooble returned HTTP %d; check regional key and API permissions", response.StatusCode)
	}
	const maxJoobleBytes = 2 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxJoobleBytes+1))
	if err != nil {
		return nil, 0, errors.New("cannot read Jooble response")
	}
	if len(data) > maxJoobleBytes {
		return nil, 0, errors.New("Jooble response exceeds the 2 MiB limit")
	}
	var payload struct {
		TotalCount *int `json:"totalCount"`
		Jobs       []struct {
			ID       json.Number `json:"id"`
			Title    string      `json:"title"`
			Company  string      `json:"company"`
			Location string      `json:"location"`
			Snippet  string      `json:"snippet"`
			Salary   string      `json:"salary"`
			Source   string      `json:"source"`
			Type     string      `json:"type"`
			Link     string      `json:"link"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, 0, errors.New("Jooble returned invalid JSON or unsupported field types")
	}
	if payload.TotalCount == nil || *payload.TotalCount < 0 || payload.Jobs == nil || len(payload.Jobs) > 20 {
		return nil, 0, errors.New("Jooble returned an invalid or oversized search page")
	}
	listings := make([]Listing, 0, len(payload.Jobs))
	for _, job := range payload.Jobs {
		id, err := strconv.ParseInt(string(job.ID), 10, 64)
		if err != nil {
			return nil, 0, errors.New("Jooble returned a listing without a valid integer ID")
		}
		if len(strings.TrimSpace(job.Company)) > 160 {
			return nil, 0, errors.New("Jooble returned an employer name exceeding 160 characters")
		}
		listings = append(listings, Listing{
			ExternalID: strconv.FormatInt(id, 10), Title: job.Title, CompanyName: strings.TrimSpace(job.Company),
			Description: plainText(job.Snippet), DescriptionKind: "snippet",
			CanonicalURL: job.Link, ApplicationURL: job.Link,
			Location: optionalString(job.Location), WorkplaceType: "unknown",
			EmploymentType: optionalString(job.Type), ProviderSource: optionalString(job.Source),
			SalaryText: optionalString(job.Salary),
		})
		if err := validateListing(&listings[len(listings)-1]); err != nil {
			return nil, 0, fmt.Errorf("invalid Jooble listing: %v", err)
		}
	}
	return listings, *payload.TotalCount, nil
}
