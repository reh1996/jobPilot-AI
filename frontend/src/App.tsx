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
import type { Company, Job, JobPage, JobSource } from "./types/discovery";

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
  if (job.salary_min_minor == null && job.salary_max_minor == null) return "Not listed";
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
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (form: JobLinkForm) => Promise<void>;
}) {
  const [form, setForm] = useState(emptyLinkForm);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) setForm(emptyLinkForm);
  }, [open]);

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
  const [jobPage, setJobPage] = useState<JobPage>({ items: [], total: 0, limit: 25, offset: 0 });
  const [jobsLoading, setJobsLoading] = useState(true);
  const [sourcesLoading, setSourcesLoading] = useState(true);
  const [jobsError, setJobsError] = useState("");
  const [sourcesError, setSourcesError] = useState("");
  const [actionMessage, setActionMessage] = useState("");
  const [actionError, setActionError] = useState("");
  const [reloadJobs, setReloadJobs] = useState(0);
  const [jobLinkDialog, setJobLinkDialog] = useState(false);
  const [companyDialog, setCompanyDialog] = useState(false);
  const [sourceDialog, setSourceDialog] = useState(false);
  const [selectedJob, setSelectedJob] = useState<Job | null>(null);
  const [refreshingSource, setRefreshingSource] = useState("");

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
  }, [loadCompaniesAndSources]);

  useEffect(() => {
    const timeout = window.setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPaginationModel((model) => ({ ...model, page: 0 }));
    }, 250);
    return () => window.clearTimeout(timeout);
  }, [search]);

  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({
      limit: String(paginationModel.pageSize),
      offset: String(paginationModel.page * paginationModel.pageSize),
    });
    if (debouncedSearch) params.set("q", debouncedSearch);
    setJobsLoading(true);
    setJobsError("");
    void apiRequest<JobPage>(`/api/v1/jobs?${params}`, { signal: controller.signal })
      .then(setJobPage)
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setJobsError(error instanceof Error ? error.message : "Could not load jobs.");
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setJobsLoading(false);
      });
    return () => controller.abort();
  }, [paginationModel, debouncedSearch, reloadJobs]);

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
    { field: "company_name", headerName: "Company", minWidth: 160, flex: 0.9 },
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
        }),
      });
      setJobLinkDialog(false);
      setSearch("");
      setPaginationModel((model) => ({ ...model, page: 0 }));
      setReloadJobs((value) => value + 1);
      setActionMessage("Saved the user-provided job link.");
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
      const result = await apiRequest<{ jobs_fetched: number }>(`/api/v1/sources/${source.id}/refresh`, {
        method: "POST",
      });
      setActionMessage(`Refreshed ${source.company_name ?? source.board_id}: ${result.jobs_fetched} listings received.`);
      setReloadJobs((value) => value + 1);
      await loadCompaniesAndSources();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : "Could not refresh this source.");
      await loadCompaniesAndSources();
    } finally {
      setRefreshingSource("");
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
              Listings are fetched only when you refresh a connected public board. Save links from other job sites without scraping them.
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
                <Button variant="contained" onClick={() => setJobLinkDialog(true)}>Save job link</Button>
              </Stack>
              {sourcesLoading ? (
                <Typography color="text.secondary" sx={{ mt: 2 }}>Loading configured sources…</Typography>
              ) : sources.length === 0 ? (
                <Typography color="text.secondary" sx={{ mt: 2 }}>
                  No sources configured. Add a company and connect its Greenhouse, Lever, or Ashby board, or save a job URL directly.
                </Typography>
              ) : (
                <Stack direction="row" gap={1} flexWrap="wrap" sx={{ mt: 2 }}>
                  {sources.map((source) => (
                    <Card key={source.id} variant="outlined" sx={{ minWidth: 250 }}>
                      <CardContent sx={{ "&:last-child": { pb: 1.5 } }}>
                        <Typography variant="subtitle2">{source.company_name ?? "User-provided links"}</Typography>
                        <Typography variant="caption" color="text.secondary">
                          {source.source_type.replace("_", " ")} · {source.board_id}
                          {source.last_fetched_at ? ` · checked ${new Date(source.last_fetched_at).toLocaleString()}` : ""}
                        </Typography>
                        <Stack direction="row" alignItems="center" gap={1} sx={{ mt: 1 }}>
                          <Chip size="small" label={source.last_fetch_status} color={source.last_fetch_status === "failed" ? "error" : "default"} />
                          {source.source_type !== "manual_link" && (
                            <Button
                              size="small"
                              disabled={!source.enabled || refreshingSource === source.id}
                              onClick={() => void refreshSource(source)}
                            >
                              {refreshingSource === source.id ? "Refreshing…" : "Refresh"}
                            </Button>
                          )}
                        </Stack>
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
              {jobPage.total} listings · source links open the original posting
            </Typography>
          </Stack>
          <Box sx={{ width: "100%", height: 620 }}>
            <DataGrid
              rows={jobPage.items}
              columns={columns}
              rowCount={jobPage.total}
              loading={jobsLoading}
              paginationMode="server"
              paginationModel={paginationModel}
              onPaginationModelChange={setPaginationModel}
              pageSizeOptions={[25, 50, 100]}
              onRowClick={(params) => void openJob(params.row.id)}
              disableRowSelectionOnClick
              sx={{ bgcolor: "background.paper" }}
              localeText={{ noRowsLabel: jobsError ? "Unable to load jobs" : "No jobs yet. Refresh a source or save a job link." }}
            />
          </Box>
        </Stack>
      </Container>

      <CompanyDialog open={companyDialog} onClose={() => setCompanyDialog(false)} onSubmit={createCompany} />
      <SourceDialog open={sourceDialog} companies={companies} onClose={() => setSourceDialog(false)} onSubmit={createSource} />
      <JobLinkDialog open={jobLinkDialog} onClose={() => setJobLinkDialog(false)} onSubmit={importJobLink} />

      <Dialog open={selectedJob !== null} onClose={() => setSelectedJob(null)} fullWidth maxWidth="md">
        {selectedJob && (
          <>
            <DialogTitle>{selectedJob.title}</DialogTitle>
            <DialogContent>
              <Stack gap={1} sx={{ pt: 1 }}>
                <Typography variant="subtitle1">{selectedJob.company_name}</Typography>
                <Typography color="text.secondary">
                  {[selectedJob.location, selectedJob.workplace_type, selectedJob.employment_type]
                    .filter(Boolean).join(" · ")}
                </Typography>
                <Typography variant="body2">{formatSalary(selectedJob)}</Typography>
                <Stack direction="row" gap={2}>
                  <MuiLink href={selectedJob.canonical_url} target="_blank" rel="noreferrer">View original posting</MuiLink>
                  <MuiLink href={selectedJob.application_url} target="_blank" rel="noreferrer">Open application page</MuiLink>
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
