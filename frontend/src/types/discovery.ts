export type Company = {
  id: string;
  name: string;
  website_url?: string;
};

export type JobSource = {
  id: string;
  company_id?: string;
  company_name?: string;
  source_type: "greenhouse" | "lever" | "ashby" | "manual_link" | "jooble";
  search_keywords?: string;
  search_location?: string;
  board_id: string;
  enabled: boolean;
  refresh_interval_hours: number;
  max_pages: number;
  next_refresh_at?: string;
  refresh_lease_until?: string;
  refresh_attempts: number;
  last_fetched_at?: string;
  last_fetch_status: "never" | "refreshed" | "failed" | "partial";
  last_fetch_error?: string;
};

export type Job = {
  import_method: "provider" | "manual" | "email_alert";
  id: string;
  company_id?: string;
  company_name?: string;
  source_id: string;
  source_type: JobSource["source_type"];
  external_id: string;
  title: string;
  description: string;
  description_kind: "full" | "snippet" | "user_provided";
  provider_source?: string;
  salary_text?: string;
  canonical_url: string;
  application_url: string;
  location?: string;
  workplace_type: "onsite" | "hybrid" | "remote" | "unknown";
  employment_type?: string;
  salary_min_minor?: number;
  salary_max_minor?: number;
  salary_currency?: string;
  salary_period?: string;
  published_at?: string;
  status: "active" | "expired";
  first_seen_at: string;
  last_seen_at: string;
};

export type JobPage = {
  items: Job[];
  total: number;
  limit: number;
  offset: number;
};

export type JobFilters = {
  title: string;
  location: string;
  source_type: JobSource["source_type"] | "";
  workplace_type: Job["workplace_type"] | "";
  description_kind: Job["description_kind"] | "";
};

export type SourceRun = {
  id: string;
  source_id: string;
  triggered_by: "manual" | "scheduled";
  started_at: string;
  finished_at?: string;
  status: "running" | "refreshed" | "partial" | "failed" | "interrupted";
  jobs_fetched?: number;
  error?: string;
};

export type AlertPreview = {
  subject?: string;
  text: string;
  links: { url: string; label: string }[];
  warnings: string[];
};
