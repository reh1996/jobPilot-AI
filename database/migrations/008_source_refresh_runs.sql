-- +goose Up
CREATE TABLE source_refresh_runs (
    id UUID PRIMARY KEY,
    source_id UUID NOT NULL REFERENCES job_sources (id) ON DELETE CASCADE,
    triggered_by TEXT NOT NULL CHECK (triggered_by IN ('manual', 'scheduled')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'running'
        CHECK (status IN ('running', 'refreshed', 'partial', 'failed')),
    jobs_fetched INTEGER CHECK (jobs_fetched >= 0),
    error TEXT,
    CHECK (finished_at IS NULL OR finished_at >= started_at)
);

CREATE INDEX source_refresh_runs_source_idx
    ON source_refresh_runs (source_id, started_at DESC, id);

-- +goose Down
DROP TABLE source_refresh_runs;
