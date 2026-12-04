package repositories

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"jobpilot-ai/backend/internal/discovery"
)

func discoveryTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated PostgreSQL tests")
	}
	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	schema := "discovery_test_" + hex.EncodeToString(random)
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Error(err)
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(`SET search_path TO ` + schema + `, public`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"002_discovery.sql", "003_discovery_schedule.sql", "004_jooble_discovery.sql", "005_unknown_jooble_employers.sql", "006_jooble_pagination.sql", "007_alert_imports.sql", "008_source_refresh_runs.sql"} {
		data, err := os.ReadFile("../../../database/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(data), "-- +goose Down")[0]
		if _, err := db.Exec(up); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestJobFiltersUseLiteralTextAndConsistentPagination(t *testing.T) {
	db := discoveryTestDB(t)
	ctx := context.Background()
	repo := NewDiscoveryRepository(db)
	company, err := repo.CreateCompany(ctx, discovery.CompanyInput{Name: "Fictional Berlin Labs"})
	if err != nil {
		t.Fatal(err)
	}
	board, err := repo.CreateSource(ctx, company.ID, discovery.SourceInput{SourceType: discovery.SourceGreenhouse, BoardID: "fictional"})
	if err != nil {
		t.Fatal(err)
	}
	maxPages := 1
	search, err := repo.CreateJoobleSource(ctx, discovery.JoobleSearchInput{Keywords: "Synthetic", Location: "Germany", MaxPages: &maxPages})
	if err != nil {
		t.Fatal(err)
	}
	berlin, munich, literal := "Berlin, Germany", "Munich", `100%_Location\Berlin`
	fixtures := []struct {
		title, source, workplace, kind, status string
		location                               *string
	}{
		{"Backend Engineer", board.ID, "remote", "full", "active", &berlin},
		{"Backend Engineer II", board.ID, "remote", "full", "active", &berlin},
		{"Backend Engineer", search.ID, "remote", "snippet", "active", &berlin},
		{"Backend Engineer", board.ID, "unknown", "full", "active", nil},
		{"Frontend Engineer", board.ID, "hybrid", "full", "active", &berlin},
		{"Backend Engineer", board.ID, "onsite", "user_provided", "active", &munich},
		{"Backend Engineer", board.ID, "remote", "full", "expired", &berlin},
		{`100% Go_Engineer\Special`, board.ID, "remote", "full", "active", &literal},
	}
	for index, fixture := range fixtures {
		url := fmt.Sprintf("https://example.test/filter-fixture/%d", index)
		if _, err := db.Exec(`
			INSERT INTO jobs (company_id, source_id, external_id, title, canonical_url,
				application_url, location, workplace_type, description_kind, status)
			VALUES ($1, $2, $3, $4, $3, $3, $5, $6, $7, $8)
		`, company.ID, fixture.source, url, fixture.title, fixture.location, fixture.workplace, fixture.kind, fixture.status); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name    string
		filters discovery.JobFilters
		total   int
	}{
		{"empty filters preserve active jobs", discovery.JobFilters{}, 7},
		{"title only", discovery.JobFilters{Title: "backend"}, 5},
		{"location excludes unknown", discovery.JobFilters{Location: "berlin"}, 5},
		{"source", discovery.JobFilters{SourceType: "jooble"}, 1},
		{"unknown workplace remains selectable", discovery.JobFilters{WorkplaceType: "unknown"}, 1},
		{"hybrid", discovery.JobFilters{WorkplaceType: "hybrid"}, 1},
		{"description", discovery.JobFilters{DescriptionKind: "user_provided"}, 1},
		{"global company search", discovery.JobFilters{Search: "Fictional"}, 7},
		{"title does not search company", discovery.JobFilters{Title: "Fictional"}, 0},
		{"percent is literal", discovery.JobFilters{Title: "%"}, 1},
		{"underscore is literal", discovery.JobFilters{Title: "_"}, 1},
		{"backslash is literal", discovery.JobFilters{Title: `\`}, 1},
		{"location metacharacters are literal", discovery.JobFilters{Location: `%_Location\`}, 1},
		{"SQL text is not executable", discovery.JobFilters{Title: "%' OR 1=1 --"}, 0},
		{"empty result shape", discovery.JobFilters{SourceType: "lever"}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			page, err := repo.ListJobs(ctx, 25, 0, test.filters)
			if err != nil || page.Total != test.total || len(page.Items) != test.total || page.Items == nil {
				t.Fatalf("page=%+v, want total=%d, error=%v", page, test.total, err)
			}
		})
	}
	combined := discovery.JobFilters{Title: "backend", Location: "Berlin", SourceType: "greenhouse",
		WorkplaceType: "remote", DescriptionKind: "full"}
	first, err := repo.ListJobs(ctx, 1, 0, combined)
	if err != nil || first.Total != 2 || len(first.Items) != 1 {
		t.Fatalf("first filtered page=%+v, error=%v", first, err)
	}
	second, err := repo.ListJobs(ctx, 1, 1, combined)
	if err != nil || second.Total != 2 || len(second.Items) != 1 || second.Items[0].ID == first.Items[0].ID {
		t.Fatalf("second filtered page=%+v, error=%v", second, err)
	}
	end, err := repo.ListJobs(ctx, 1, 2, combined)
	if err != nil || end.Total != 2 || len(end.Items) != 0 || end.Items == nil {
		t.Fatalf("last filtered page=%+v, error=%v", end, err)
	}
}

func TestSourceRunHistoryLifecycle(t *testing.T) {
	db := discoveryTestDB(t)
	ctx := context.Background()
	repo := NewDiscoveryRepository(db)
	company, err := repo.CreateCompany(ctx, discovery.CompanyInput{Name: "Run History GmbH"})
	if err != nil {
		t.Fatal(err)
	}
	source, err := repo.CreateSource(ctx, company.ID, discovery.SourceInput{SourceType: discovery.SourceGreenhouse, BoardID: "runhistory"})
	if err != nil {
		t.Fatal(err)
	}
	listings := []discovery.Listing{{
		ExternalID: "run-1", Title: "Synthetic Run Engineer",
		CanonicalURL: "https://example.com/jobs/run-1", ApplicationURL: "https://example.com/jobs/run-1",
		WorkplaceType: "unknown",
	}}

	lease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].ID != lease || runs[0].Status != "running" ||
		runs[0].TriggeredBy != "manual" || runs[0].FinishedAt != nil {
		t.Fatalf("running run=%+v err=%v", runs, err)
	}
	if err := repo.CompleteRefresh(ctx, source, lease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	runs, err = repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != "refreshed" || runs[0].FinishedAt == nil ||
		runs[0].JobsFetched == nil || *runs[0].JobsFetched != 1 || runs[0].Error != nil {
		t.Fatalf("completed run=%+v err=%v", runs, err)
	}

	failedLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRefreshFailure(ctx, source.ID, failedLease, errors.New("synthetic HTTP 503")); err != nil {
		t.Fatal(err)
	}
	runs, err = repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil || len(runs) != 2 || runs[0].ID != failedLease || runs[0].Status != "failed" ||
		runs[0].Error == nil || !strings.Contains(*runs[0].Error, "synthetic HTTP 503") ||
		runs[0].JobsFetched == nil || *runs[0].JobsFetched != 0 {
		t.Fatalf("failed run ordering=%+v err=%v", runs, err)
	}

	if _, err := db.Exec(`UPDATE job_sources SET next_refresh_at = now() - interval '1 second' WHERE id = $1`, source.ID); err != nil {
		t.Fatal(err)
	}
	scheduledLease, err := repo.BeginRefresh(ctx, source.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteRefresh(ctx, source, scheduledLease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	runs, err = repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil || len(runs) != 3 || runs[0].TriggeredBy != "scheduled" || runs[0].Status != "refreshed" {
		t.Fatalf("scheduled run=%+v err=%v", runs, err)
	}

	// A lease superseded after expiry must not finalize its abandoned run.
	staleLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE job_sources SET refresh_lease_until = now() - interval '1 second' WHERE id = $1`, source.ID); err != nil {
		t.Fatal(err)
	}
	currentLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRefreshFailure(ctx, source.ID, staleLease, errors.New("stale")); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("stale failure=%v", err)
	}
	if err := repo.CompleteRefresh(ctx, source, currentLease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	runs, err = repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil || len(runs) != 5 {
		t.Fatalf("run count=%+v err=%v", runs, err)
	}
	abandoned := 0
	for _, run := range runs {
		if run.ID == staleLease {
			abandoned++
			if run.Status != "running" || run.Error != nil {
				t.Fatalf("stale lease finalized abandoned run=%+v", run)
			}
		}
	}
	if abandoned != 1 {
		t.Fatalf("abandoned run missing: %+v", runs)
	}

	// Runs stuck past the lease window report interrupted without stored mutation.
	if _, err := db.Exec(`
		INSERT INTO source_refresh_runs (id, source_id, triggered_by, started_at)
		VALUES (gen_random_uuid(), $1, 'manual', now() - interval '10 minutes')
	`, source.ID); err != nil {
		t.Fatal(err)
	}
	runs, err = repo.ListSourceRuns(ctx, source.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	interrupted := 0
	for _, run := range runs {
		if run.Status == "interrupted" {
			interrupted++
		}
	}
	if interrupted != 1 {
		t.Fatalf("interrupted detection=%+v", runs)
	}
	var stored string
	if err := db.Get(&stored, `SELECT status FROM source_refresh_runs WHERE source_id = $1 AND started_at < now() - interval '5 minutes'`, source.ID); err != nil || stored != "running" {
		t.Fatalf("interrupted status was persisted: %q err=%v", stored, err)
	}

	limited, err := repo.ListSourceRuns(ctx, source.ID, 1)
	if err != nil || len(limited) != 1 || limited[0].ID != currentLease {
		t.Fatalf("limit/newest-first=%+v err=%v", limited, err)
	}

	// Jooble partial refreshes record saved listings and the error.
	maxPages := 2
	search, err := repo.CreateJoobleSource(ctx, discovery.JoobleSearchInput{Keywords: "Synthetic Runs", Location: "Germany", MaxPages: &maxPages})
	if err != nil {
		t.Fatal(err)
	}
	joobleLease, err := repo.BeginRefresh(ctx, search.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	joobleSource, err := repo.GetSource(ctx, search.ID)
	if err != nil {
		t.Fatal(err)
	}
	joobleListings := []discovery.Listing{{
		ExternalID: "900001", Title: "Synthetic Partial Role", DescriptionKind: "snippet",
		CanonicalURL: "https://de.jooble.org/jdp/900001", ApplicationURL: "https://de.jooble.org/jdp/900001",
		WorkplaceType: "unknown",
	}}
	if err := repo.CompleteRefresh(ctx, joobleSource, joobleLease, joobleListings, time.Now().UTC(), errors.New("synthetic page 2 failure")); err != nil {
		t.Fatal(err)
	}
	joobleRuns, err := repo.ListSourceRuns(ctx, search.ID, 10)
	if err != nil || len(joobleRuns) != 1 || joobleRuns[0].Status != "partial" ||
		joobleRuns[0].JobsFetched == nil || *joobleRuns[0].JobsFetched != 1 ||
		joobleRuns[0].Error == nil || !strings.Contains(*joobleRuns[0].Error, "synthetic page 2 failure") {
		t.Fatalf("partial run=%+v err=%v", joobleRuns, err)
	}
	if len(joobleRuns) > 0 && joobleRuns[0].SourceID != search.ID {
		t.Fatalf("run scoped to wrong source: %+v", joobleRuns[0])
	}

	// Retention keeps a bounded number of runs per source.
	if _, err := db.Exec(`
		INSERT INTO source_refresh_runs (id, source_id, triggered_by, started_at, finished_at, status, jobs_fetched)
		SELECT gen_random_uuid(), $1, 'manual', now() - make_interval(hours => g + 1),
			now() - make_interval(hours => g + 1), 'refreshed', 0
		FROM generate_series(1, 120) g
	`, search.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE job_sources SET refresh_lease_until = NULL WHERE id = $1`, search.ID); err != nil {
		t.Fatal(err)
	}
	pruneLease, err := repo.BeginRefresh(ctx, search.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRefreshFailure(ctx, search.ID, pruneLease, errors.New("synthetic prune run")); err != nil {
		t.Fatal(err)
	}
	var retained int
	if err := db.Get(&retained, `SELECT count(*) FROM source_refresh_runs WHERE source_id = $1`, search.ID); err != nil || retained > 100 {
		t.Fatalf("retention=%d err=%v", retained, err)
	}
	var newestRetained string
	if err := db.Get(&newestRetained, `SELECT id FROM source_refresh_runs WHERE source_id = $1 ORDER BY started_at DESC, id LIMIT 1`, search.ID); err != nil || newestRetained != pruneLease {
		t.Fatalf("newest run pruned: %q err=%v", newestRetained, err)
	}
}

func TestDiscoverySchedulingPersistence(t *testing.T) {
	db := discoveryTestDB(t)
	ctx := context.Background()
	repo := NewDiscoveryRepository(db)
	company, err := repo.CreateCompany(ctx, discovery.CompanyInput{Name: "Synthetic Company"})
	if err != nil {
		t.Fatal(err)
	}
	source, err := repo.CreateSource(ctx, company.ID, discovery.SourceInput{SourceType: discovery.SourceGreenhouse, BoardID: "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	assertNext := func(hours int) {
		t.Helper()
		current, err := repo.GetSource(ctx, source.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.NextRefreshAt == nil || time.Until(*current.NextRefreshAt) < time.Duration(hours)*time.Hour-time.Minute ||
			time.Until(*current.NextRefreshAt) > time.Duration(hours)*time.Hour+time.Minute {
			t.Fatalf("next refresh=%v, want about %d hours", current.NextRefreshAt, hours)
		}
	}
	if source.RefreshIntervalHours != 6 {
		t.Fatalf("interval=%d", source.RefreshIntervalHours)
	}
	assertNext(6)
	paused := false
	source, err = repo.UpdateSourceSettings(ctx, source.ID, discovery.SourceSettingsInput{Enabled: &paused})
	if err != nil || source.Enabled || source.NextRefreshAt != nil {
		t.Fatalf("paused source=%+v err=%v", source, err)
	}
	if _, err := repo.BeginRefresh(ctx, source.ID, false); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("paused claim=%v", err)
	}
	resumed := true
	source, err = repo.UpdateSourceSettings(ctx, source.ID, discovery.SourceSettingsInput{Enabled: &resumed})
	if err != nil {
		t.Fatal(err)
	}
	assertNext(6)
	if _, err := db.Exec(`UPDATE job_sources SET next_refresh_at = now() - interval '1 minute' WHERE id = $1`, source.ID); err != nil {
		t.Fatal(err)
	}
	ids, err := repo.ListDueSourceIDs(ctx)
	if err != nil || len(ids) != 1 || ids[0] != source.ID {
		t.Fatalf("due ids=%v err=%v", ids, err)
	}
	lease, err := repo.BeginRefresh(ctx, source.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.BeginRefresh(ctx, source.ID, false); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("overlapping claim=%v", err)
	}
	listings := []discovery.Listing{{
		ExternalID: "synthetic-1", Title: "Synthetic Engineer",
		CanonicalURL: "https://example.com/jobs/1", ApplicationURL: "https://example.com/jobs/1",
		WorkplaceType: "unknown",
	}}
	if err := repo.CompleteRefresh(ctx, source, lease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	assertNext(6)
	if _, err := repo.BeginRefresh(ctx, source.ID, true); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("not-due claim=%v", err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		lease, err := repo.BeginRefresh(ctx, source.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.RecordRefreshFailure(ctx, source.ID, lease, errors.New("synthetic HTTP 429")); err != nil {
			t.Fatal(err)
		}
		current, err := repo.GetSource(ctx, source.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.RefreshAttempts != attempt || current.RefreshLeaseUntil != nil {
			t.Fatalf("failed source=%+v", current)
		}
		if attempt < 3 {
			want := time.Minute
			if attempt == 2 {
				want = 5 * time.Minute
			}
			if current.NextRefreshAt == nil || time.Until(*current.NextRefreshAt) < want-5*time.Second ||
				time.Until(*current.NextRefreshAt) > want+5*time.Second {
				t.Fatalf("retry time=%v, want %v", current.NextRefreshAt, want)
			}
		} else {
			assertNext(6)
		}
	}
	page, err := repo.ListJobs(ctx, 25, 0, discovery.JobFilters{})
	if err != nil || page.Total != 1 {
		t.Fatalf("jobs after failure=%+v err=%v", page, err)
	}
	oldLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE job_sources SET refresh_lease_until = now() - interval '1 second' WHERE id = $1`, source.ID); err != nil {
		t.Fatal(err)
	}
	newLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteRefresh(ctx, source, oldLease, listings, time.Now().UTC(), nil); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("stale completion=%v", err)
	}
	if err := repo.RecordRefreshFailure(ctx, source.ID, oldLease, errors.New("stale")); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("stale failure=%v", err)
	}
	if err := repo.CompleteRefresh(ctx, source, newLease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{})
	if err != nil || page.Total != 1 {
		t.Fatalf("repeat refresh=%+v err=%v", page, err)
	}
	jobID := page.Items[0].ID
	emptyLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteRefresh(ctx, source, emptyLease, []discovery.Listing{}, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{})
	if err != nil || page.Total != 0 {
		t.Fatalf("empty successful board=%+v err=%v", page, err)
	}
	expired, err := repo.GetJob(ctx, jobID)
	if err != nil || expired.Status != "expired" {
		t.Fatalf("expired job=%+v err=%v", expired, err)
	}
	reviveLease, err := repo.BeginRefresh(ctx, source.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteRefresh(ctx, source, reviveLease, listings, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}
	revived, err := repo.GetJob(ctx, jobID)
	if err != nil || revived.Status != "active" {
		t.Fatalf("revived job=%+v err=%v", revived, err)
	}
	manual := 0
	source, err = repo.UpdateSourceSettings(ctx, source.ID, discovery.SourceSettingsInput{RefreshIntervalHours: &manual})
	if err != nil || !source.Enabled || source.NextRefreshAt != nil {
		t.Fatalf("manual only=%+v err=%v", source, err)
	}
	if _, err := repo.BeginRefresh(ctx, source.ID, true); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("manual-only scheduled claim=%v", err)
	}
	if _, err := repo.ImportJobLink(ctx, discovery.JobLinkInput{Title: "Synthetic Link", CompanyName: company.Name, CanonicalURL: "https://example.com/manual", ImportMethod: "manual"}); err != nil {
		t.Fatal(err)
	}

	jooble, err := repo.CreateJoobleSource(ctx, discovery.JoobleSearchInput{Keywords: "Software Engineer", Location: "Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if jooble.RefreshIntervalHours != 0 || jooble.NextRefreshAt != nil || jooble.CompanyID != nil || jooble.MaxPages != 1 {
		t.Fatalf("Jooble defaults=%+v", jooble)
	}
	joobleListings := []discovery.Listing{{
		ExternalID: "123", Title: "Synthetic Software Engineer", CompanyName: "Synthetic Employer",
		Description: "A snippet", DescriptionKind: "snippet", WorkplaceType: "unknown",
		CanonicalURL: "https://de.jooble.org/jdp/123", ApplicationURL: "https://de.jooble.org/jdp/123",
	}}
	saveJooble := func(source discovery.Source, listings []discovery.Listing) {
		t.Helper()
		lease, err := repo.BeginRefresh(ctx, source.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.CompleteRefresh(ctx, source, lease, listings, time.Now().UTC(), nil); err != nil {
			t.Fatal(err)
		}
	}
	saveJooble(jooble, joobleListings)
	secondSearch, err := repo.CreateJoobleSource(ctx, discovery.JoobleSearchInput{Keywords: "Backend Engineer", Location: "Germany"})
	if err != nil {
		t.Fatal(err)
	}
	saveJooble(secondSearch, joobleListings)
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{Search: "Synthetic Software"})
	if err != nil || page.Total != 1 || page.Items[0].DescriptionKind != "snippet" || page.Items[0].CompanyName == nil || *page.Items[0].CompanyName != "Synthetic Employer" {
		t.Fatalf("Jooble cross-search persistence=%+v err=%v", page, err)
	}
	saveJooble(jooble, []discovery.Listing{})
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{Search: "Synthetic Software"})
	if err != nil || page.Total != 1 {
		t.Fatalf("empty search expired a job: %+v %v", page, err)
	}
	saveJooble(jooble, []discovery.Listing{{
		ExternalID: "-124", Title: "Unknown Employer Engineer", DescriptionKind: "snippet",
		CanonicalURL: "https://de.jooble.org/jdp/-124", ApplicationURL: "https://de.jooble.org/jdp/-124", WorkplaceType: "unknown",
	}})
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{Search: "Unknown Employer"})
	if err != nil || page.Total != 1 || page.Items[0].CompanyID != nil || page.Items[0].CompanyName != nil {
		t.Fatalf("unknown employer not preserved: %+v %v", page, err)
	}

	pages, interval := 5, 6
	secondSearch, err = repo.UpdateSourceSettings(ctx, secondSearch.ID, discovery.SourceSettingsInput{MaxPages: &pages, RefreshIntervalHours: &interval})
	if err != nil || secondSearch.MaxPages != 5 {
		t.Fatalf("persisted cap=%+v err=%v", secondSearch, err)
	}
	lease, err = repo.BeginRefresh(ctx, secondSearch.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	partialListings := []discovery.Listing{{
		ExternalID: "-125", Title: "Partial Page Engineer", DescriptionKind: "snippet",
		CanonicalURL: "https://de.jooble.org/jdp/-125", ApplicationURL: "https://de.jooble.org/jdp/-125", WorkplaceType: "unknown",
	}}
	if err := repo.CompleteRefresh(ctx, secondSearch, lease, partialListings, time.Now().UTC(), discovery.ErrJoobleQuota); err != nil {
		t.Fatal(err)
	}
	partial, err := repo.GetSource(ctx, secondSearch.ID)
	if err != nil || partial.LastFetchStatus != "partial" || partial.LastFetchError == nil ||
		partial.RefreshLeaseUntil != nil || partial.RefreshAttempts != 1 || partial.NextRefreshAt == nil ||
		!partial.NextRefreshAt.Equal(time.Now().UTC().Truncate(24*time.Hour).Add(24*time.Hour)) {
		t.Fatalf("partial quota status=%+v err=%v", partial, err)
	}
	page, err = repo.ListJobs(ctx, 25, 0, discovery.JobFilters{Search: "Partial Page"})
	if err != nil || page.Total != 1 {
		t.Fatalf("partial pages were lost: %+v %v", page, err)
	}
	saveJooble(secondSearch, partialListings)
	partial, err = repo.GetSource(ctx, secondSearch.ID)
	if err != nil || partial.LastFetchStatus != "refreshed" || partial.LastFetchError != nil || partial.RefreshAttempts != 0 {
		t.Fatalf("successful recovery=%+v err=%v", partial, err)
	}

	if _, err := db.Exec(`INSERT INTO provider_request_budgets VALUES ('jooble_de', (now() AT TIME ZONE 'UTC')::date - 1, 100, true)`); err != nil {
		t.Fatal(err)
	}
	for count := 0; count < 100; count++ {
		if err := repo.ReserveJoobleRequest(ctx); err != nil {
			t.Fatalf("reserve %d: %v", count+1, err)
		}
	}
	if err := repo.ReserveJoobleRequest(ctx); !errors.Is(err, discovery.ErrJoobleQuota) {
		t.Fatalf("101st request=%v", err)
	}
	if _, err := db.Exec(`UPDATE provider_request_budgets SET requests_used=1 WHERE utc_date=(now() AT TIME ZONE 'UTC')::date`); err != nil {
		t.Fatal(err)
	}
	if err := repo.BlockJoobleRequests(ctx); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReserveJoobleRequest(ctx); !errors.Is(err, discovery.ErrJoobleQuota) {
		t.Fatalf("blocked request=%v", err)
	}

	alert := discovery.JobLinkInput{
		Title: "Synthetic Alert Engineer", CompanyName: "Synthetic Alert Employer",
		CanonicalURL: "https://example.test/jobs/alert", Description: "Reviewed requirements only.", ImportMethod: "email_alert",
	}
	imported, err := repo.ImportJobLink(ctx, alert)
	if err != nil || imported.ImportMethod != "email_alert" || imported.DescriptionKind != "user_provided" {
		t.Fatalf("reviewed alert provenance=%+v err=%v", imported, err)
	}
	alert.Title, alert.Description, alert.CompanyName = "Overwrite attempt", "Discarded replacement", "Discarded Employer"
	if _, err := repo.ImportJobLink(ctx, alert); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("duplicate alert did not fail safely: %v", err)
	}
	unchanged, err := repo.GetJob(ctx, imported.ID)
	if err != nil || unchanged.Title != imported.Title || unchanged.Description != imported.Description {
		t.Fatalf("duplicate overwrote reviewed details=%+v err=%v", unchanged, err)
	}
	var discarded int
	if err := db.Get(&discarded, `SELECT count(*) FROM companies WHERE name='Discarded Employer'`); err != nil || discarded != 0 {
		t.Fatalf("failed import left unrelated records: count=%d err=%v", discarded, err)
	}
	alert.CanonicalURL = joobleListings[0].CanonicalURL
	if _, err := repo.ImportJobLink(ctx, alert); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("cross-source duplicate was not reported: %v", err)
	}
	manualInput := discovery.JobLinkInput{Title: "Updated Synthetic Link", CompanyName: company.Name, CanonicalURL: "https://example.com/manual", ImportMethod: "manual"}
	manualJob, err := repo.ImportJobLink(ctx, manualInput)
	if err != nil || manualJob.Title != manualInput.Title || manualJob.ImportMethod != "manual" {
		t.Fatalf("manual update behavior changed: %+v %v", manualJob, err)
	}
}
