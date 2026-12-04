import { useCallback, useEffect, useMemo, useState, type ChangeEvent, type FormEvent } from "react";
import {
  Alert,
  AppBar,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  Link as MuiLink,
  MenuItem,
  Select,
  Stack,
  TextField,
  Toolbar,
  Typography,
} from "@mui/material";
import { DataGrid, type GridColDef, type GridPaginationModel } from "@mui/x-data-grid";
import { apiRequest, jsonBody } from "./services/api";
import { AlertImportDialog } from "./components/AlertImportDialog";
import { SourceRunHistoryDialog } from "./components/SourceRunHistoryDialog";
import type { Company, Job, JobFilters, JobPage, JobSource } from "./types/discovery";

type EndpointState = {
  status: "checking" | "ready" | "not_ready" | "unavailable";
  detail: string;
};

type ServiceState = {
  health: EndpointState;
  readiness: EndpointState;
};

type JobLinkForm = {
  title: string;
  company_name: string;
  canonical_url: string;
  application_url: string;
  location: string;
  description: string;
};

const checking: EndpointState = { status: "checking", detail: "Checking…" };
const emptyLinkForm: JobLinkForm = {
  title: "",
  company_name: "",
  canonical_url: "",
  application_url: "",
  location: "",
  description: "",
};

const emptyJobFilters: JobFilters = {
  title: "", location: "", source_type: "", workplace_type: "", description_kind: "",
};
const jobFilterChoices = [
  { field: "source_type", label: "Source type", options: [
    { value: "", label: "All sources" }, { value: "greenhouse", label: "Greenhouse" },
    { value: "lever", label: "Lever" }, { value: "ashby", label: "Ashby" },
    { value: "jooble", label: "Jooble" }, { value: "manual_link", label: "Manual links / alerts" },
  ] },
  { field: "workplace_type", label: "Work arrangement", options: [
    { value: "", label: "All arrangements" }, { value: "remote", label: "Remote" },
    { value: "hybrid", label: "Hybrid" }, { value: "onsite", label: "Onsite" },
    { value: "unknown", label: "Unknown" },
  ] },
  { field: "description_kind", label: "Description type", options: [
    { value: "", label: "All descriptions" }, { value: "full", label: "Full text (provider)" },
    { value: "snippet", label: "Snippet only" }, { value: "user_provided", label: "User-provided details" },
  ] },
] as const;

async function requestStatus(path: string): Promise<EndpointState> {
  try {
    const response = await fetch(path);
    let payload: Record<string, unknown> = {};
    try {
      payload = (await response.json()) as Record<string, unknown>;
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
    }
    if (!response.ok) {
      return {
        status: "not_ready",
        detail: String(payload.reason ?? payload.detail ?? `HTTP ${response.status}`),
      };
    }
    return { status: "ready", detail: String(payload.status ?? "Responding") };
  } catch (error) {
    return {
      status: "unavailable",
      detail: error instanceof Error ? error.message : "Unknown network error",
    };
  }
}

function statusColor(status: EndpointState["status"]): "success" | "default" | "error" {
  if (status === "ready") return "success";
  if (status === "checking") return "default";
  return "error";
}

function formatSalary(job: Job): string {
  if (job.salary_min_minor == null && job.salary_max_minor == null) return job.salary_text || "Not listed";
  const currency = job.salary_currency ?? "Unknown currency";
  const min = job.salary_min_minor == null ? null : job.salary_min_minor / 100;
  const max = job.salary_max_minor == null ? null : job.salary_max_minor / 100;
  const amount =
    min != null && max != null
      ? `${min.toLocaleString()}–${max.toLocaleString()}`
      : (min ?? max)?.toLocaleString() ?? "";
  const period = job.salary_period ? ` / ${job.salary_period}` : "";
  return `${currency} ${amount}${period}`;
}

function sourceLabel(source: JobSource): string {
  if (source.source_type === "jooble") {
    return `Jooble: ${source.search_keywords} (${source.search_location})`;
  }
  return source.company_name ?? "User-provided links";
}

function StatusChip({ label, result }: { label: string; result: EndpointState }) {
  return (
    <Chip
      size="small"
      color={statusColor(result.status)}
      label={`${label}: ${result.status === "ready" ? result.detail : result.status.replace("_", " ")}`}
      title={result.detail}
    />
  );
}

function JobLinkDialog({
  open,
  onClose,
  onSubmit,
  initialURL,
  error,
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (form: JobLinkForm) => Promise<void>;
  initialURL?: string;
  error: string;
}) {
  const [form, setForm] = useState(emptyLinkForm);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setForm({ ...emptyLinkForm, canonical_url: open ? initialURL ?? "" : "" });
  }, [open, initialURL]);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSaving(true);
    try {
      await onSubmit(form);
    } finally {
      setSaving(false);
    }
  };

  const update = (field: keyof JobLinkForm) => (event: ChangeEvent<HTMLInputElement>) => {
    setForm((current) => ({ ...current, [field]: event.target.value }));
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <Box component="form" onSubmit={(event) => void submit(event)}>
        <DialogTitle>Save a job link</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            Saves details you provide. JobPilot does not scrape the linked site.
          </Typography>
          {initialURL && <Alert severity="warning" sx={{ mb: 2 }}>
            Review this alert link and enter the exact job title, employer and selected requirements.
            No email text or headers are automatically saved.
          </Alert>}
          {error && <Alert severity="error" sx={{ mb: 2 }}>{error}</Alert>}
          <Stack gap={2} sx={{ pt: 1 }}>
            <TextField label="Job title" value={form.title} onChange={update("title")} required />
            <TextField label="Company" value={form.company_name} onChange={update("company_name")} required />
            <TextField
              label="Job URL"
              type="url"
              value={form.canonical_url}
              onChange={update("canonical_url")}
              required
              inputProps={{ pattern: "https://.+" }}
            />
            <TextField
              label="Application URL (optional)"
              type="url"
              value={form.application_url}
              onChange={update("application_url")}
              inputProps={{ pattern: "https://.+" }}
            />
            <TextField label="Location (optional)" value={form.location} onChange={update("location")} />
            <TextField
              label="Description (optional)"
              value={form.description}
              onChange={update("description")}
              multiline
              minRows={3}
              inputProps={{ maxLength: 100000 }}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={saving}>
            {saving ? "Saving…" : "Save job"}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}

function CompanyDialog({
  open,
  onClose,
  onSubmit,
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (name: string, websiteURL: string) => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [websiteURL, setWebsiteURL] = useState("");
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!open) {
      setName("");
      setWebsiteURL("");
    }
  }, [open]);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSaving(true);
    try {
      await onSubmit(name, websiteURL);
    } finally {
      setSaving(false);
    }
  };
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <Box component="form" onSubmit={(event) => void submit(event)}>
        <DialogTitle>Add company</DialogTitle>
        <DialogContent>
          <Stack gap={2} sx={{ pt: 1 }}>
            <TextField label="Company name" value={name} onChange={(event) => setName(event.target.value)} required />
            <TextField
              label="Company website (optional)"
              type="url"
              value={websiteURL}
              onChange={(event) => setWebsiteURL(event.target.value)}
              inputProps={{ pattern: "https://.+" }}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={saving}>
            {saving ? "Saving…" : "Add company"}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}

function SourceDialog({
  open,
  companies,
  onClose,
  onSubmit,
}: {
  open: boolean;
  companies: Company[];
  onClose: () => void;
  onSubmit: (companyID: string, sourceType: "greenhouse" | "lever" | "ashby", boardID: string) => Promise<void>;
}) {
  const [companyID, setCompanyID] = useState("");
  const [sourceType, setSourceType] = useState<"greenhouse" | "lever" | "ashby">("greenhouse");
  const [boardID, setBoardID] = useState("");
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!open) {
      setCompanyID("");
      setBoardID("");
      setSourceType("greenhouse");
    } else if (companies.length > 0) {
      setCompanyID(companies[0].id);
    }
  }, [companies, open]);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSaving(true);
    try {
      await onSubmit(companyID, sourceType, boardID);
    } finally {
      setSaving(false);
    }
  };
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <Box component="form" onSubmit={(event) => void submit(event)}>
        <DialogTitle>Connect a public job board</DialogTitle>
        <DialogContent>
          <Stack gap={2} sx={{ pt: 1 }}>
            <FormControl required>
              <InputLabel id="source-company-label">Company</InputLabel>
              <Select
                labelId="source-company-label"
                label="Company"
                value={companyID}
                onChange={(event) => setCompanyID(event.target.value)}
                disabled={companies.length === 0}
              >
                {companies.map((company) => (
                  <MenuItem key={company.id} value={company.id}>{company.name}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl>
              <InputLabel id="source-type-label">Job board</InputLabel>
              <Select
                labelId="source-type-label"
                label="Job board"
                value={sourceType}
                onChange={(event) => {
                  const value = event.target.value;
                  if (value === "greenhouse" || value === "lever" || value === "ashby") {
                    setSourceType(value);
                  }
                }}
              >
                <MenuItem value="greenhouse">Greenhouse</MenuItem>
                <MenuItem value="lever">Lever</MenuItem>
                <MenuItem value="ashby">Ashby</MenuItem>
              </Select>
            </FormControl>
            <TextField
              label="Board identifier"
              value={boardID}
              onChange={(event) => setBoardID(event.target.value)}
              helperText="The company’s public board token or name, not a URL."
              required
              inputProps={{ pattern: "[A-Za-z0-9][A-Za-z0-9._-]{0,159}" }}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={saving || companies.length === 0}>
            {saving ? "Connecting…" : "Connect board"}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}

function JoobleDialog({ open, onClose, onSubmit, error }: {
  open: boolean;
  onClose: () => void;
  onSubmit: (keywords: string, location: string, maxPages: number) => Promise<void>;
  error: string;
}) {
  const [keywords, setKeywords] = useState("Software Engineer");
  const [location, setLocation] = useState("Germany");
  const [maxPages, setMaxPages] = useState(5);
  const [saving, setSaving] = useState(false);
  const roles = ["Software Engineer", "Backend Engineer", "Full Stack Engineer", "Frontend Engineer",
    "Golang Developer", "AI Engineer", "Forward Deployed Engineer"];
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSaving(true);
    try { await onSubmit(keywords, location, maxPages); }
    finally { setSaving(false); }
  };
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <Box component="form" onSubmit={(event) => void submit(event)}>
        <DialogTitle>Add a Jooble Germany search</DialogTitle>
        <DialogContent>
          <Stack gap={2} sx={{ pt: 1 }}>
            <Alert severity="info">
              Configure your German API key locally, never in this form. Searches start manual-only.
              Each page requests up to 20 listings and consumes one request from the shared 100-request UTC daily budget.
            </Alert>
            {error && <Alert severity="error">{error}</Alert>}
            <TextField select label="Role preset" value={roles.includes(keywords) ? keywords : ""}
              onChange={(event) => setKeywords(event.target.value)}>
              <MenuItem value="">Custom keywords</MenuItem>
              {roles.map((role) => <MenuItem key={role} value={role}>{role}</MenuItem>)}
            </TextField>
            <TextField label="Search keywords" value={keywords} onChange={(event) => setKeywords(event.target.value)} required inputProps={{ maxLength: 160 }} />
            <TextField label="Search location in Germany" value={location} onChange={(event) => setLocation(event.target.value)} required inputProps={{ maxLength: 160 }} />
            <TextField select label="Pages per refresh" value={maxPages}
              onChange={(event) => setMaxPages(Number(event.target.value))}
              helperText="Stops early at the end of results or on errors; valid earlier pages are retained.">
              {[1, 2, 3, 4, 5].map((pages) => <MenuItem key={pages} value={pages}>{pages} {pages === 1 ? "page" : "pages"} (up to {pages * 20} listings)</MenuItem>)}
            </TextField>
            <Typography variant="body2" color="text.secondary">
              Jooble returns snippets, not complete descriptions. Source coverage and employer application links must be verified separately.
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={saving}>{saving ? "Saving…" : "Save search"}</Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}

export default function App() {
  const [services, setServices] = useState<Record<string, ServiceState>>({
    api: { health: checking, readiness: checking },
    ai: { health: checking, readiness: checking },
  });
  const [companies, setCompanies] = useState<Company[]>([]);
  const [sources, setSources] = useState<JobSource[]>([]);
  const [paginationModel, setPaginationModel] = useState<GridPaginationModel>({ page: 0, pageSize: 25 });
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [jobFilters, setJobFilters] = useState(emptyJobFilters);
  const [debouncedFilters, setDebouncedFilters] = useState(emptyJobFilters);
  const [jobPage, setJobPage] = useState<JobPage>({ items: [], total: 0, limit: 25, offset: 0 });
  const [jobsLoading, setJobsLoading] = useState(true);
  const [sourcesLoading, setSourcesLoading] = useState(true);
  const [jobsError, setJobsError] = useState("");
  const [sourcesError, setSourcesError] = useState("");
  const [actionMessage, setActionMessage] = useState("");
  const [actionError, setActionError] = useState("");
  const [reloadJobs, setReloadJobs] = useState(0);
  const [jobLinkDialog, setJobLinkDialog] = useState(false);
  const [alertDialog, setAlertDialog] = useState(false);
  const [alertReviewURL, setAlertReviewURL] = useState<string>();
  const [lastSavedAlertURL, setLastSavedAlertURL] = useState<string>();
  const [companyDialog, setCompanyDialog] = useState(false);
  const [sourceDialog, setSourceDialog] = useState(false);
  const [joobleDialog, setJoobleDialog] = useState(false);
  const [selectedJob, setSelectedJob] = useState<Job | null>(null);
  const [historySource, setHistorySource] = useState<JobSource | null>(null);
  const [refreshingSource, setRefreshingSource] = useState("");
  const [updatingSource, setUpdatingSource] = useState("");

  const loadCompaniesAndSources = useCallback(async () => {
    setSourcesLoading(true);
    setSourcesError("");
    try {
      const [companyResponse, sourceResponse] = await Promise.all([
        apiRequest<{ items: Company[] }>("/api/v1/companies"),
        apiRequest<{ items: JobSource[] }>("/api/v1/sources"),
      ]);
      setCompanies(companyResponse.items);
      setSources(sourceResponse.items);
    } catch (error) {
      setSourcesError(error instanceof Error ? error.message : "Could not load companies and sources.");
    } finally {
      setSourcesLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.all([
      requestStatus("/api/healthz"),
      requestStatus("/api/readyz"),
      requestStatus("/ai/healthz"),
      requestStatus("/ai/readyz"),
    ]).then(([apiHealth, apiReady, aiHealth, aiReady]) => {
      setServices({
        api: { health: apiHealth, readiness: apiReady },
        ai: { health: aiHealth, readiness: aiReady },
      });
    });
  }, []);

  useEffect(() => {
    void loadCompaniesAndSources();
    const interval = window.setInterval(() => {
      void loadCompaniesAndSources();
      setReloadJobs((value) => value + 1);
    }, 60000);
    return () => window.clearInterval(interval);
  }, [loadCompaniesAndSources]);

  useEffect(() => {
    const timeout = window.setTimeout(() => {
      setDebouncedSearch(search.trim());
      setDebouncedFilters({ ...jobFilters, title: jobFilters.title.trim(), location: jobFilters.location.trim() });
      setPaginationModel((model) => ({ ...model, page: 0 }));
    }, 250);
    return () => window.clearTimeout(timeout);
  }, [search, jobFilters]);

  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({
      limit: String(paginationModel.pageSize),
      offset: String(paginationModel.page * paginationModel.pageSize),
    });
    if (debouncedSearch) params.set("q", debouncedSearch);
    for (const [field, value] of Object.entries(debouncedFilters)) {
      if (value) params.set(field, value);
    }
    setJobsLoading(true);
    setJobsError("");
    void apiRequest<JobPage>(`/api/v1/jobs?${params}`, { signal: controller.signal })
      .then((page) => {
        if (!controller.signal.aborted) setJobPage(page);
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setJobsError(error instanceof Error ? error.message : "Could not load jobs.");
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setJobsLoading(false);
      });
    return () => controller.abort();
  }, [paginationModel, debouncedSearch, debouncedFilters, reloadJobs]);

  const hasJobFilters = search.trim() !== "" || Object.values(jobFilters).some((value) => value !== "");

  const columns = useMemo<GridColDef<Job>[]>(() => [
    {
      field: "title",
      headerName: "Job title",
      minWidth: 240,
      flex: 1.4,
      renderCell: ({ row }) => (
        <MuiLink
          href={row.canonical_url}
          target="_blank"
          rel="noreferrer"
          onClick={(event) => event.stopPropagation()}
        >
          {row.title}
        </MuiLink>
      ),
    },
    { field: "company_name", headerName: "Company", minWidth: 160, flex: 0.9, valueGetter: (_value, row) => row.company_name ?? "Employer not provided" },
    { field: "location", headerName: "Location", minWidth: 140, flex: 0.8, valueGetter: (_value, row) => row.location ?? "Not specified" },
    {
      field: "workplace_type",
      headerName: "Workplace",
      minWidth: 115,
      valueGetter: (_value, row) => row.workplace_type === "unknown" ? "Unknown" : row.workplace_type,
    },
    { field: "salary_min_minor", headerName: "Salary", minWidth: 160, sortable: false, valueGetter: (_value, row) => formatSalary(row) },
    {
      field: "source_type",
      headerName: "Source",
      minWidth: 115,
      valueGetter: (_value, row) => row.source_type.replace("_", " "),
    },
    {
      field: "description_kind",
      headerName: "Description",
      minWidth: 120,
      sortable: false,
      renderCell: ({ row }) => (
        <Chip size="small" color={row.description_kind === "snippet" ? "warning" : "default"}
          label={row.description_kind === "snippet" ? "Snippet only" : row.description_kind === "user_provided" ? "User supplied" : "Full text"} />
      ),
    },
  ], []);

  const createCompany = async (name: string, websiteURL: string) => {
    setActionError("");
    setActionMessage("");
    try {
      await apiRequest<Company>("/api/v1/companies", {
        ...jsonBody({ name, website_url: websiteURL || null }),
      });
      setActionMessage(`Added ${name.trim()}. Connect a public board or save a job link.`);
      setCompanyDialog(false);
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not add company.");
    }
  };

  const createSource = async (
    companyID: string,
    sourceType: "greenhouse" | "lever" | "ashby",
    boardID: string,
  ) => {
    setActionError("");
    setActionMessage("");
    try {
      await apiRequest<JobSource>(`/api/v1/companies/${companyID}/sources`, {
        ...jsonBody({ source_type: sourceType, board_id: boardID }),
      });
      setSourceDialog(false);
      setActionMessage(`Connected ${sourceType} board ${boardID.trim()}. Refresh it to fetch current listings.`);
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not connect the job board.");
    }
  };

  const createJoobleSearch = async (keywords: string, location: string, maxPages: number) => {
    setActionError("");
    setActionMessage("");
    try {
      await apiRequest<JobSource>("/api/v1/sources/jooble", { ...jsonBody({ keywords, location, max_pages: maxPages }) });
      setJoobleDialog(false);
      setActionMessage(`Saved the manual-only Jooble search. Each refresh uses at most ${maxPages} API requests.`);
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not save the Jooble search.");
    }
  };

  const importJobLink = async (form: JobLinkForm) => {
    setActionError("");
    setActionMessage("");
    try {
      await apiRequest<Job>("/api/v1/jobs/import-link", {
        ...jsonBody({
          title: form.title,
          company_name: form.company_name,
          canonical_url: form.canonical_url,
          application_url: form.application_url,
          location: form.location || null,
          description: form.description,
          import_method: alertReviewURL ? "email_alert" : "manual",
        }),
      });
      setJobLinkDialog(false);
      if (alertReviewURL) {
        setLastSavedAlertURL(alertReviewURL);
        setAlertReviewURL(undefined);
        setAlertDialog(true);
      }
      setSearch("");
      setPaginationModel((model) => ({ ...model, page: 0 }));
      setReloadJobs((value) => value + 1);
      setActionMessage(alertReviewURL ? "Saved the reviewed alert listing. You can review another link." : "Saved the user-provided job link.");
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not save this job link.");
    }
  };

  const refreshSource = async (source: JobSource) => {
    setRefreshingSource(source.id);
    setActionError("");
    setActionMessage("");
    try {
      const result = await apiRequest<{ jobs_fetched: number; pages_fetched?: number }>(`/api/v1/sources/${source.id}/refresh`, {
        method: "POST",
      });
      setActionMessage(`Refreshed ${sourceLabel(source)}: ${result.jobs_fetched} listings received${result.pages_fetched ? ` from ${result.pages_fetched} ${result.pages_fetched === 1 ? "page" : "pages"}` : ""}.`);
      setReloadJobs((value) => value + 1);
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not refresh this source.");
      setReloadJobs((value) => value + 1);
      await loadCompaniesAndSources();
    } finally {
      setRefreshingSource("");
    }
  };

  const updateSource = async (source: JobSource, settings: { enabled?: boolean; refresh_interval_hours?: number; max_pages?: number }) => {
    setUpdatingSource(source.id);
    setActionError("");
    setActionMessage("");
    try {
      await apiRequest<JobSource>(`/api/v1/sources/${source.id}`, {
        method: "PATCH",
        body: JSON.stringify(settings),
      });
      await loadCompaniesAndSources();
      setActionMessage("Source settings saved.");
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not update source settings.");
    } finally {
      setUpdatingSource("");
    }
  };

  const openJob = async (jobID: string) => {
    try {
      const job = await apiRequest<Job>(`/api/v1/jobs/${jobID}`);
      setSelectedJob(job);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not load job details.");
    }
  };

  return (
    <Box minHeight="100vh">
      <AppBar position="static" color="inherit" elevation={0}>
        <Toolbar sx={{ gap: 2, flexWrap: "wrap" }}>
          <Typography variant="h6" component="div" fontWeight={700}>JobPilot AI</Typography>
          <Typography variant="body2" color="text.secondary" sx={{ flexGrow: 1 }}>
            Local job discovery
          </Typography>
          <StatusChip label="API" result={services.api.health} />
          <StatusChip label="Database" result={services.api.readiness} />
          <StatusChip label="AI" result={services.ai.readiness} />
        </Toolbar>
      </AppBar>

      <Container maxWidth="xl" sx={{ py: 4 }}>
        <Stack gap={3}>
          <Box>
            <Typography variant="h4" component="h1" gutterBottom>Discover jobs</Typography>
            <Typography color="text.secondary">
              Public boards refresh on their configured schedule or when you select Refresh. Pause a source or choose Manual only to stop automatic requests. Saved links are not scraped.
            </Typography>
          </Box>

          {services.ai.readiness.status !== "ready" && (
            <Alert severity="warning">
              Local AI is not ready ({services.ai.readiness.detail}). Job discovery and manual job-link saving remain available.
            </Alert>
          )}
          {sourcesError && <Alert severity="error" action={<Button color="inherit" onClick={() => void loadCompaniesAndSources()}>Retry</Button>}>{sourcesError}</Alert>}
          {jobsError && <Alert severity="error" action={<Button color="inherit" onClick={() => setReloadJobs((value) => value + 1)}>Retry</Button>}>{jobsError}</Alert>}
          {actionError && <Alert severity="error" onClose={() => setActionError("")}>{actionError}</Alert>}
          {actionMessage && <Alert severity="success" onClose={() => setActionMessage("")}>{actionMessage}</Alert>}

          <Card variant="outlined">
            <CardContent>
              <Stack direction={{ xs: "column", md: "row" }} gap={2} alignItems={{ md: "center" }}>
                <Box sx={{ flexGrow: 1 }}>
                  <Typography variant="h6">Configured sources</Typography>
                  <Typography variant="body2" color="text.secondary">
                    {companies.length} companies · {sources.filter((source) => source.enabled).length} enabled sources
                  </Typography>
                </Box>
                <Button variant="outlined" onClick={() => setCompanyDialog(true)}>Add company</Button>
                <Button variant="outlined" onClick={() => setSourceDialog(true)} disabled={companies.length === 0}>
                  Connect public board
                </Button>
                <Button variant="outlined" onClick={() => { setActionError(""); setJoobleDialog(true); }}>Add Jooble search</Button>
                <Button variant="outlined" onClick={() => { setActionError(""); setActionMessage(""); setAlertDialog(true); }}>Import alert</Button>
                <Button variant="contained" onClick={() => { setAlertReviewURL(undefined); setActionError(""); setJobLinkDialog(true); }}>Save job link</Button>
              </Stack>
              {sourcesLoading ? (
                <Typography color="text.secondary" sx={{ mt: 2 }}>Loading configured sources…</Typography>
              ) : sources.length === 0 ? (
                <Typography color="text.secondary" sx={{ mt: 2 }}>
                  No sources configured. Add a company board, add a Jooble Germany search, or save a job URL directly.
                </Typography>
              ) : (
                <Stack direction="row" gap={1} flexWrap="wrap" sx={{ mt: 2 }}>
                  {sources.map((source) => (
                    <Card key={source.id} variant="outlined" sx={{ minWidth: 250 }}>
                      <CardContent sx={{ "&:last-child": { pb: 1.5 } }}>
                        <Typography variant="subtitle2">{sourceLabel(source)}</Typography>
                        <Typography variant="caption" color="text.secondary">
                          {source.source_type.replace("_", " ")}{source.source_type !== "jooble" ? ` · ${source.board_id}` : ` · up to ${source.max_pages} ${source.max_pages === 1 ? "page" : "pages"} per refresh`}
                          {source.last_fetched_at ? ` · checked ${new Date(source.last_fetched_at).toLocaleString()}` : ""}
                        </Typography>
                        <Stack direction="row" alignItems="center" gap={1} sx={{ mt: 1 }}>
                          <Chip size="small" label={source.last_fetch_status} color={source.last_fetch_status === "failed" ? "error" : source.last_fetch_status === "partial" ? "warning" : "default"} />
                          {source.source_type !== "manual_link" && (
                            <Button
                              size="small"
                              disabled={!source.enabled || refreshingSource !== "" || updatingSource === source.id}
                              onClick={() => void refreshSource(source)}
                            >
                              {refreshingSource === source.id ? "Refreshing…" : "Refresh"}
                            </Button>
                          )}
                          {source.source_type !== "manual_link" && (
                            <Button
                              size="small"
                              disabled={updatingSource === source.id}
                              onClick={() => void updateSource(source, { enabled: !source.enabled })}
                            >
                              {source.enabled ? "Pause" : "Resume"}
                            </Button>
                          )}
                          {source.source_type !== "manual_link" && (
                            <Button size="small" onClick={() => setHistorySource(source)}>
                              History
                            </Button>
                          )}
                        </Stack>
                        {source.source_type !== "manual_link" && (
                          <Stack gap={1} sx={{ mt: 2 }}>
                            {source.source_type === "jooble" && (
                              <TextField select size="small" label={`Pages per refresh for ${sourceLabel(source)}`}
                                value={source.max_pages}
                                disabled={updatingSource === source.id || refreshingSource === source.id}
                                onChange={(event) => void updateSource(source, { max_pages: Number(event.target.value) })}>
                                {[1, 2, 3, 4, 5].map((pages) => <MenuItem key={pages} value={pages}>{pages} {pages === 1 ? "page" : "pages"}</MenuItem>)}
                              </TextField>
                            )}
                            <TextField
                              select
                              label={`Refresh interval for ${sourceLabel(source)}`}
                              size="small"
                              value={source.refresh_interval_hours}
                              disabled={updatingSource === source.id}
                              onChange={(event) => void updateSource(source, { refresh_interval_hours: Number(event.target.value) })}
                            >
                              {[...new Set([0, 1, 6, 12, 24, 168, source.refresh_interval_hours])].sort((a, b) => a - b).map((hours) => (
                                <MenuItem key={hours} value={hours}>{hours === 0 ? "Manual only" : `Every ${hours} hours`}</MenuItem>
                              ))}
                            </TextField>
                            <Typography variant="caption" color="text.secondary">
                              {!source.enabled ? "Paused: no new refreshes" : source.next_refresh_at
                                ? `Next refresh: ${new Date(source.next_refresh_at).toLocaleString()}`
                                : "Automatic refresh off"}
                              {source.refresh_attempts > 0 ? ` · ${source.refresh_attempts} consecutive failures` : ""}
                            </Typography>
                          </Stack>
                        )}
                        {source.last_fetch_error && (
                          <Typography variant="caption" color="error">{source.last_fetch_error}</Typography>
                        )}
                      </CardContent>
                    </Card>
                  ))}
                </Stack>
              )}
            </CardContent>
          </Card>

          <Stack direction={{ xs: "column", sm: "row" }} gap={2} alignItems={{ sm: "center" }}>
            <TextField
              label="Search jobs"
              placeholder="Title, company, or location"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              size="small"
              sx={{ width: { xs: "100%", sm: 360 } }}
            />
            <Typography variant="body2" color="text.secondary">
              {jobsError ? "Listings unavailable" : `${jobPage.total} listings`} · source links open the provider listing
            </Typography>
          </Stack>
          <Box sx={{ display: "grid", gap: 2, gridTemplateColumns: {
            xs: "1fr", sm: "repeat(2, minmax(0, 1fr))", md: "repeat(3, minmax(0, 1fr))",
          } }}>
            <TextField label="Title contains" value={jobFilters.title} size="small"
              inputProps={{ maxLength: 200 }}
              onChange={(event) => {
                const title = event.target.value;
                setJobFilters((filters) => ({ ...filters, title }));
              }} />
            <TextField label="Location contains" value={jobFilters.location} size="small"
              inputProps={{ maxLength: 200 }}
              onChange={(event) => {
                const location = event.target.value;
                setJobFilters((filters) => ({ ...filters, location }));
              }} />
            {jobFilterChoices.map(({ field, label, options }) => (
              <TextField key={field} select label={label} value={jobFilters[field]} size="small"
                SelectProps={{ displayEmpty: true }} InputLabelProps={{ shrink: true }}
                onChange={(event) => {
                  const option = options.find((option) => option.value === event.target.value);
                  if (!option) { setJobsError("Unsupported job filter option."); return; }
                  setJobFilters((filters) => ({ ...filters, [field]: option.value }));
                }}>
                {options.map(({ value, label }) => <MenuItem key={value} value={value}>{label}</MenuItem>)}
              </TextField>
            ))}
            <Button variant="outlined" disabled={!hasJobFilters}
              onClick={() => { setSearch(""); setJobFilters(emptyJobFilters); }}>Clear filters</Button>
          </Box>
          <Typography variant="body2" color="text.secondary">
            Filters combine with AND. Location is a text match, not an eligibility check.
            Full text is a provider classification, not verified requirements.
          </Typography>
          <Box sx={{ width: "100%", height: 620 }}>
            <DataGrid
              rows={jobsError ? [] : jobPage.items}
              columns={columns}
              rowCount={jobsError ? 0 : jobPage.total}
              loading={jobsLoading}
              paginationMode="server"
              paginationModel={paginationModel}
              onPaginationModelChange={setPaginationModel}
              pageSizeOptions={[25, 50, 100]}
              onRowClick={(params) => void openJob(params.row.id)}
              disableRowSelectionOnClick
              sx={{ bgcolor: "background.paper" }}
              localeText={{ noRowsLabel: jobsError ? "Unable to load jobs" : hasJobFilters
                ? "No jobs match these filters. Try adjusting or clearing them."
                : "No jobs yet. Refresh a source or save a job link." }}
            />
          </Box>
        </Stack>
      </Container>

      <CompanyDialog open={companyDialog} onClose={() => setCompanyDialog(false)} onSubmit={createCompany} />
      <SourceRunHistoryDialog
        sourceID={historySource?.id ?? null}
        sourceName={historySource ? sourceLabel(historySource) : ""}
        onClose={() => setHistorySource(null)}
      />
      <SourceDialog open={sourceDialog} companies={companies} onClose={() => setSourceDialog(false)} onSubmit={createSource} />
      <JoobleDialog open={joobleDialog} onClose={() => setJoobleDialog(false)} onSubmit={createJoobleSearch} error={actionError} />
      <AlertImportDialog open={alertDialog} onClose={() => { setAlertDialog(false); setActionMessage(""); }}
        lastSavedURL={lastSavedAlertURL} message={actionMessage}
        onReview={(url) => {
          setAlertReviewURL(url);
          setAlertDialog(false);
          setActionError("");
          setActionMessage("");
          setJobLinkDialog(true);
        }} />
      <JobLinkDialog open={jobLinkDialog} initialURL={alertReviewURL} error={actionError}
        onClose={() => {
          setJobLinkDialog(false);
          setActionError("");
          if (alertReviewURL) { setAlertReviewURL(undefined); setAlertDialog(true); }
        }} onSubmit={importJobLink} />

      <Dialog open={selectedJob !== null} onClose={() => setSelectedJob(null)} fullWidth maxWidth="md">
        {selectedJob && (
          <>
            <DialogTitle>{selectedJob.title}</DialogTitle>
            <DialogContent>
              <Stack gap={1} sx={{ pt: 1 }}>
                <Typography variant="subtitle1">{selectedJob.company_name ?? "Employer not provided"}</Typography>
                <Typography color="text.secondary">
                  {[selectedJob.location, selectedJob.workplace_type, selectedJob.employment_type]
                    .filter(Boolean).join(" · ")}
                </Typography>
                <Typography variant="body2">{formatSalary(selectedJob)}</Typography>
                {selectedJob.description_kind === "snippet" && (
                  <Alert severity="warning">
                    Incomplete description: this is a provider snippet, not the full requirements.
                    Obtain the full job description from an approved source or provide it yourself before matching or tailoring an application.
                  </Alert>
                )}
                {selectedJob.import_method === "email_alert" && (
                  <Alert severity="warning">
                    Imported from a user-reviewed email alert, not a verified full job description.
                    Confirm the complete requirements and destination before matching or tailoring an application.
                  </Alert>
                )}
                {selectedJob.provider_source && <Typography variant="body2">Provider-reported source: {selectedJob.provider_source}</Typography>}
                <Stack direction="row" gap={2}>
                  <MuiLink href={selectedJob.canonical_url} target="_blank" rel="noreferrer">
                    {selectedJob.source_type === "jooble" ? "View Jooble listing" : selectedJob.import_method === "email_alert" ? "View imported listing" : "View original posting"}
                  </MuiLink>
                  {selectedJob.source_type !== "jooble" && selectedJob.import_method !== "email_alert" && <MuiLink href={selectedJob.application_url} target="_blank" rel="noreferrer">Open application page</MuiLink>}
                </Stack>
                <Typography component="pre" sx={{ whiteSpace: "pre-wrap", fontFamily: "inherit", mt: 2 }}>
                  {selectedJob.description || "No description provided by the source."}
                </Typography>
              </Stack>
            </DialogContent>
            <DialogActions>
              <Button onClick={() => setSelectedJob(null)}>Close</Button>
            </DialogActions>
          </>
        )}
      </Dialog>
    </Box>
  );
}
