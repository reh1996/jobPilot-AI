-- +goose Up
ALTER TABLE job_sources
    ADD COLUMN refresh_interval_hours INTEGER NOT NULL DEFAULT 6
        CHECK (refresh_interval_hours BETWEEN 0 AND 168),
    ADD COLUMN next_refresh_at TIMESTAMPTZ DEFAULT now() + interval '6 hours',
    ADD COLUMN refresh_lease_id UUID,
    ADD COLUMN refresh_lease_until TIMESTAMPTZ,
    ADD COLUMN refresh_attempts INTEGER NOT NULL DEFAULT 0 CHECK (refresh_attempts BETWEEN 0 AND 3);

UPDATE job_sources
SET refresh_interval_hours = 0, next_refresh_at = NULL
WHERE source_type = 'manual_link';

UPDATE job_sources
SET next_refresh_at = COALESCE(last_fetched_at, now()) + interval '6 hours'
WHERE source_type <> 'manual_link';

ALTER TABLE job_sources ADD CONSTRAINT manual_links_unscheduled
    CHECK (source_type <> 'manual_link' OR refresh_interval_hours = 0);

CREATE INDEX job_sources_due_idx ON job_sources (next_refresh_at)
    WHERE enabled AND refresh_interval_hours > 0;

-- +goose Down
DROP INDEX job_sources_due_idx;
ALTER TABLE job_sources
    DROP CONSTRAINT manual_links_unscheduled,
    DROP COLUMN refresh_attempts,
    DROP COLUMN refresh_lease_until,
    DROP COLUMN refresh_lease_id,
    DROP COLUMN next_refresh_at,
    DROP COLUMN refresh_interval_hours;
