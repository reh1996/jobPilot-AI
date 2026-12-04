-- +goose Up
ALTER TABLE jobs ADD COLUMN import_method TEXT NOT NULL DEFAULT 'provider'
    CHECK (import_method IN ('provider', 'manual', 'email_alert'));
UPDATE jobs j SET import_method = 'manual'
FROM job_sources s WHERE s.id = j.source_id AND s.source_type = 'manual_link';
CREATE INDEX jobs_canonical_url_idx ON jobs (canonical_url);

-- +goose Down
DROP INDEX jobs_canonical_url_idx;
ALTER TABLE jobs DROP COLUMN import_method;
