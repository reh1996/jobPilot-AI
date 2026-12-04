-- +goose Up
ALTER TABLE job_sources ADD COLUMN max_pages INTEGER NOT NULL DEFAULT 1
    CHECK (max_pages BETWEEN 1 AND 5 AND (source_type = 'jooble' OR max_pages = 1));
ALTER TABLE job_sources DROP CONSTRAINT job_sources_last_fetch_status_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_last_fetch_status_check
    CHECK (last_fetch_status IN ('never', 'refreshed', 'failed', 'partial'));

-- +goose Down
-- Resolve partial statuses explicitly before downgrading.
ALTER TABLE job_sources DROP CONSTRAINT job_sources_last_fetch_status_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_last_fetch_status_check
    CHECK (last_fetch_status IN ('never', 'refreshed', 'failed'));
ALTER TABLE job_sources DROP COLUMN max_pages;
