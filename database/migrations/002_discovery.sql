-- +goose Up
CREATE TABLE companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 160),
    website_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX companies_name_lower_uidx ON companies (lower(name));

CREATE TABLE job_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID REFERENCES companies (id) ON DELETE RESTRICT,
    source_type TEXT NOT NULL CHECK (source_type IN ('greenhouse', 'lever', 'ashby', 'manual_link')),
    external_company_id TEXT NOT NULL CHECK (char_length(btrim(external_company_id)) BETWEEN 1 AND 160),
    enabled BOOLEAN NOT NULL DEFAULT true,
    last_fetched_at TIMESTAMPTZ,
    last_fetch_status TEXT NOT NULL DEFAULT 'never'
        CHECK (last_fetch_status IN ('never', 'refreshed', 'failed')),
    last_fetch_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source_type, external_company_id)
);

CREATE INDEX job_sources_company_idx ON job_sources (company_id);

CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    source_id UUID NOT NULL REFERENCES job_sources (id) ON DELETE RESTRICT,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 500),
    description TEXT NOT NULL DEFAULT '',
    canonical_url TEXT NOT NULL,
    application_url TEXT NOT NULL,
    location TEXT,
    workplace_type TEXT NOT NULL DEFAULT 'unknown'
        CHECK (workplace_type IN ('onsite', 'hybrid', 'remote', 'unknown')),
    employment_type TEXT,
    salary_min_minor BIGINT,
    salary_max_minor BIGINT,
    salary_currency CHAR(3),
    salary_period TEXT,
    published_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired')),
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (salary_min_minor IS NULL OR salary_min_minor >= 0),
    CHECK (salary_max_minor IS NULL OR salary_max_minor >= 0),
    CHECK (salary_min_minor IS NULL OR salary_max_minor IS NULL OR salary_min_minor <= salary_max_minor),
    UNIQUE (source_id, external_id),
    UNIQUE (source_id, canonical_url)
);

CREATE INDEX jobs_last_seen_idx ON jobs (last_seen_at DESC, id);
CREATE INDEX jobs_company_idx ON jobs (company_id);
CREATE INDEX jobs_title_lower_idx ON jobs (lower(title));

-- +goose Down
DROP TABLE jobs;
DROP TABLE job_sources;
DROP TABLE companies;
