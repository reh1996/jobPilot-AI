-- +goose Up
ALTER TABLE jobs ALTER COLUMN company_id DROP NOT NULL;
ALTER TABLE jobs ADD CONSTRAINT unknown_employer_only_for_jooble
    CHECK (company_id IS NOT NULL OR jooble_external_id IS NOT NULL);

-- +goose Down
ALTER TABLE jobs DROP CONSTRAINT unknown_employer_only_for_jooble;
-- Reversion fails explicitly if unknown employers still exist.
ALTER TABLE jobs ALTER COLUMN company_id SET NOT NULL;
