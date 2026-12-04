package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxResponseBytes = 32 << 20
	leverPageSize    = 100
	maxSourceJobs    = 1000
)

type Fetcher interface {
	Fetch(context.Context, string, string) ([]Listing, error)
}

type Endpoints struct {
	Greenhouse string
	Lever      string
	Ashby      string
}

type HTTPFetcher struct {
	client    *http.Client
	endpoints Endpoints
}

var htmlTag = regexp.MustCompile(`(?s)<[^>]*>`)

func NewHTTPFetcher() *HTTPFetcher {
	return NewHTTPFetcherWithEndpoints(&http.Client{Timeout: 15 * time.Second}, Endpoints{
		Greenhouse: "https://boards-api.greenhouse.io",
		Lever:      "https://api.lever.co",
		Ashby:      "https://api.ashbyhq.com",
	})
}

func NewHTTPFetcherWithEndpoints(client *http.Client, endpoints Endpoints) *HTTPFetcher {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	clientCopy := *client
	clientCopy.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) > 0 && !strings.EqualFold(request.URL.Host, via[0].URL.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &HTTPFetcher{client: &clientCopy, endpoints: endpoints}
}

func (f *HTTPFetcher) Fetch(ctx context.Context, sourceType, boardID string) ([]Listing, error) {
	switch sourceType {
	case SourceGreenhouse:
		return f.fetchGreenhouse(ctx, boardID)
	case SourceLever:
		return f.fetchLever(ctx, boardID)
	case SourceAshby:
		return f.fetchAshby(ctx, boardID)
	default:
		return nil, fmt.Errorf("unsupported discovery source %q", sourceType)
	}
}

type greenhouseResponse struct {
	Jobs []struct {
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		Content     string `json:"content"`
		AbsoluteURL string `json:"absolute_url"`
		Location    struct {
			Name string `json:"name"`
		} `json:"location"`
		PayInputRanges []struct {
			MinCents     *int64 `json:"min_cents"`
			MaxCents     *int64 `json:"max_cents"`
			CurrencyType string `json:"currency_type"`
			Title        string `json:"title"`
		} `json:"pay_input_ranges"`
	} `json:"jobs"`
}

func (f *HTTPFetcher) fetchGreenhouse(ctx context.Context, boardID string) ([]Listing, error) {
	endpoint := strings.TrimRight(f.endpoints.Greenhouse, "/") + "/v1/boards/" + url.PathEscape(boardID) + "/jobs?content=true"
	var response greenhouseResponse
	if err := f.getJSON(ctx, endpoint, &response); err != nil {
		return nil, fmt.Errorf("fetch Greenhouse board: %w", err)
	}
	if response.Jobs == nil {
		return nil, fmt.Errorf("Greenhouse response is missing its jobs array")
	}
	if len(response.Jobs) > maxSourceJobs {
		return nil, fmt.Errorf("Greenhouse board exceeded the %d-job safety limit", maxSourceJobs)
	}

	listings := make([]Listing, 0, len(response.Jobs))
	for _, job := range response.Jobs {
		location := optionalString(job.Location.Name)
		listing := Listing{
			ExternalID:     strconv.FormatInt(job.ID, 10),
			Title:          strings.TrimSpace(job.Title),
			Description:    plainText(job.Content),
			CanonicalURL:   job.AbsoluteURL,
			ApplicationURL: job.AbsoluteURL,
			Location:       location,
			WorkplaceType:  "unknown",
		}
		if len(job.PayInputRanges) > 0 {
			rate := job.PayInputRanges[0]
			listing.SalaryMinMinor = rate.MinCents
			listing.SalaryMaxMinor = rate.MaxCents
			listing.SalaryCurrency = currency(rate.CurrencyType)
			listing.SalaryPeriod = optionalString(rate.Title)
		}
		listings = append(listings, listing)
	}
	return listings, nil
}

type leverPosting struct {
	ID            string `json:"id"`
	Text          string `json:"text"`
	Description   string `json:"descriptionPlain"`
	HostedURL     string `json:"hostedUrl"`
	ApplyURL      string `json:"applyUrl"`
	CreatedAt     int64  `json:"createdAt"`
	WorkplaceType string `json:"workplaceType"`
	Categories    struct {
		Location   string `json:"location"`
		Commitment string `json:"commitment"`
	} `json:"categories"`
	SalaryRange *struct {
		Currency string   `json:"currency"`
		Interval string   `json:"interval"`
		Min      *float64 `json:"min"`
		Max      *float64 `json:"max"`
	} `json:"salaryRange"`
}

func (f *HTTPFetcher) fetchLever(ctx context.Context, boardID string) ([]Listing, error) {
	listings := make([]Listing, 0)
	base := strings.TrimRight(f.endpoints.Lever, "/") + "/v0/postings/" + url.PathEscape(boardID)
	for skip := 0; skip <= maxSourceJobs; skip += leverPageSize {
		query := url.Values{
			"mode":  {"json"},
			"limit": {strconv.Itoa(leverPageSize)},
			"skip":  {strconv.Itoa(skip)},
		}
		var page []leverPosting
		if err := f.getJSON(ctx, base+"?"+query.Encode(), &page); err != nil {
			return nil, fmt.Errorf("fetch Lever postings: %w", err)
		}
		if page == nil {
			return nil, fmt.Errorf("Lever response is missing its postings array")
		}
		if skip == maxSourceJobs {
			if len(page) > 0 {
				return nil, fmt.Errorf("Lever board exceeded the %d-job safety limit", maxSourceJobs)
			}
			break
		}

		for _, posting := range page {
			location := optionalString(posting.Categories.Location)
			createdAt := time.Time{}
			if posting.CreatedAt > 0 {
				createdAt = time.UnixMilli(posting.CreatedAt).UTC()
			}
			listing := Listing{
				ExternalID:     posting.ID,
				Title:          strings.TrimSpace(posting.Text),
				Description:    strings.TrimSpace(posting.Description),
				CanonicalURL:   posting.HostedURL,
				ApplicationURL: posting.ApplyURL,
				Location:       location,
				WorkplaceType:  normalizeWorkplace(posting.WorkplaceType),
				EmploymentType: optionalString(posting.Categories.Commitment),
			}
			if !createdAt.IsZero() {
				listing.PublishedAt = &createdAt
			}
			if posting.SalaryRange != nil {
				listing.SalaryMinMinor = toMinor(posting.SalaryRange.Min)
				listing.SalaryMaxMinor = toMinor(posting.SalaryRange.Max)
				listing.SalaryCurrency = currency(posting.SalaryRange.Currency)
				listing.SalaryPeriod = optionalString(posting.SalaryRange.Interval)
			}
			listings = append(listings, listing)
		}
		if len(page) < leverPageSize {
			break
		}
	}
	return listings, nil
}

type ashbyResponse struct {
	Jobs []struct {
		ID              string `json:"id"`
		Title           string `json:"title"`
		Location        string `json:"location"`
		WorkplaceType   string `json:"workplaceType"`
		EmploymentType  string `json:"employmentType"`
		Description     string `json:"descriptionPlain"`
		DescriptionHTML string `json:"descriptionHtml"`
		PublishedAt     string `json:"publishedAt"`
		JobURL          string `json:"jobUrl"`
		ApplyURL        string `json:"applyUrl"`
		Compensation    *struct {
			SummaryComponents []struct {
				Type     string   `json:"compensationType"`
				Interval string   `json:"interval"`
				Currency string   `json:"currencyCode"`
				Min      *float64 `json:"minValue"`
				Max      *float64 `json:"maxValue"`
			} `json:"summaryComponents"`
		} `json:"compensation"`
	} `json:"jobs"`
}

func (f *HTTPFetcher) fetchAshby(ctx context.Context, boardID string) ([]Listing, error) {
	endpoint := strings.TrimRight(f.endpoints.Ashby, "/") + "/posting-api/job-board/" + url.PathEscape(boardID) + "?includeCompensation=true"
	var response ashbyResponse
	if err := f.getJSON(ctx, endpoint, &response); err != nil {
		return nil, fmt.Errorf("fetch Ashby job board: %w", err)
	}
	if response.Jobs == nil {
		return nil, fmt.Errorf("Ashby response is missing its jobs array")
	}
	if len(response.Jobs) > maxSourceJobs {
		return nil, fmt.Errorf("Ashby board exceeded the %d-job safety limit", maxSourceJobs)
	}

	listings := make([]Listing, 0, len(response.Jobs))
	for _, job := range response.Jobs {
		description := strings.TrimSpace(job.Description)
		if description == "" {
			description = plainText(job.DescriptionHTML)
		}
		externalID := strings.TrimSpace(job.ID)
		if externalID == "" {
			externalID = strings.TrimSpace(job.JobURL)
		}
		publishedAt, _ := time.Parse(time.RFC3339Nano, job.PublishedAt)
		listing := Listing{
			ExternalID:     externalID,
			Title:          strings.TrimSpace(job.Title),
			Description:    description,
			CanonicalURL:   job.JobURL,
			ApplicationURL: job.ApplyURL,
			Location:       optionalString(job.Location),
			WorkplaceType:  normalizeWorkplace(job.WorkplaceType),
			EmploymentType: optionalString(job.EmploymentType),
		}
		if !publishedAt.IsZero() {
			listing.PublishedAt = &publishedAt
		}
		if job.Compensation != nil {
			for _, component := range job.Compensation.SummaryComponents {
				if !strings.EqualFold(component.Type, "salary") {
					continue
				}
				listing.SalaryMinMinor = toMinor(component.Min)
				listing.SalaryMaxMinor = toMinor(component.Max)
				listing.SalaryCurrency = currency(component.Currency)
				listing.SalaryPeriod = optionalString(component.Interval)
				break
			}
		}
		listings = append(listings, listing)
	}
	return listings, nil
}

func (f *HTTPFetcher) getJSON(ctx context.Context, endpoint string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create source request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "JobPilotAI/0.1 (public job listing reader)")

	response, err := f.client.Do(request)
	if err != nil {
		return fmt.Errorf("request source: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("source returned HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read source response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("source response exceeded %d bytes", maxResponseBytes)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode source response: %w", err)
	}
	return nil
}

func plainText(value string) string {
	if !htmlTag.MatchString(value) {
		value = html.UnescapeString(value)
	}
	return strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(value, " "))), " ")
}

func optionalString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func currency(value string) *string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 3 {
		return nil
	}
	return &value
}

func toMinor(value *float64) *int64 {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
		return nil
	}
	minor := int64(math.Round(*value * 100))
	return &minor
}

func normalizeWorkplace(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "remote":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "on-site", "onsite", "on_site":
		return "onsite"
	default:
		return "unknown"
	}
}
