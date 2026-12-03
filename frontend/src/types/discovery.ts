export type Company = {
  id: string;
  name: string;
  website_url?: string;
};

export type JobSource = {
  id: string;
  company_id?: string;
  company_name?: string;
  source_type: "greenhouse" | "lever" | "ashby" | "manual_link";
  board_id: string;
  enabled: boolean;
  last_fetched_at?: string;
  last_fetch_status: "never" | "refreshed" | "failed";
  last_fetch_error?: string;
};

export type Job = {
  id: string;
  company_id: string;
  company_name: string;
  source_id: string;
  source_type: JobSource["source_type"];
  external_id: string;
  title: string;
  description: string;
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
