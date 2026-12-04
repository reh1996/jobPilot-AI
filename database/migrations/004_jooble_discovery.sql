-- +goose Up
ALTER TABLE job_sources DROP CONSTRAINT job_sources_source_type_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_source_type_check
    CHECK (source_type IN ('greenhouse', 'lever', 'ashby', 'manual_link', 'jooble'));
ALTER TABLE job_sources
    ADD COLUMN search_keywords TEXT,
    ADD COLUMN search_location TEXT,
    ADD CONSTRAINT jooble_search_required CHECK (
        source_type <> 'jooble' OR (
            company_id IS NULL AND search_keywords IS NOT NULL AND search_location IS NOT NULL
            AND char_length(btrim(search_keywords)) BETWEEN 1 AND 160
            AND char_length(btrim(search_location)) BETWEEN 1 AND 160
        )
    );

ALTER TABLE jobs
    ADD COLUMN description_kind TEXT NOT NULL DEFAULT 'full'
        CHECK (description_kind IN ('full', 'snippet', 'user_provided')),
    ADD COLUMN provider_source TEXT,
    ADD COLUMN salary_text TEXT,
    ADD COLUMN jooble_external_id TEXT UNIQUE;

UPDATE jobs j SET description_kind = 'user_provided'
FROM job_sources s WHERE s.id = j.source_id AND s.source_type = 'manual_link';

CREATE TABLE provider_request_budgets (
    provider TEXT NOT NULL CHECK (provider = 'jooble_de'),
    utc_date DATE NOT NULL,
    requests_used INTEGER NOT NULL CHECK (requests_used BETWEEN 1 AND 100),
    blocked BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (provider, utc_date)
);

-- +goose Down
DROP TABLE provider_request_budgets;
ALTER TABLE jobs DROP COLUMN jooble_external_id, DROP COLUMN salary_text, DROP COLUMN provider_source, DROP COLUMN description_kind;
ALTER TABLE job_sources
    DROP CONSTRAINT jooble_search_required, DROP COLUMN search_location, DROP COLUMN search_keywords;
-- Existing Jooble sources must be removed explicitly before reverting provider support.
ALTER TABLE job_sources DROP CONSTRAINT job_sources_source_type_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_source_type_check
    CHECK (source_type IN ('greenhouse', 'lever', 'ashby', 'manual_link'));
