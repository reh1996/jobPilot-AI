import { useEffect, useState } from "react";
import { Alert, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from "@mui/material";
import { apiRequest } from "../services/api";
import type { SourceRun } from "../types/discovery";

function statusColor(status: SourceRun["status"]): "success" | "warning" | "error" | "info" | "default" {
  if (status === "refreshed") return "success";
  if (status === "partial") return "warning";
  if (status === "failed" || status === "interrupted") return "error";
  if (status === "running") return "info";
  return "default";
}

function runSummary(run: SourceRun): string {
  const parts = [new Date(run.started_at).toLocaleString(), run.triggered_by];
  if (run.jobs_fetched != null) parts.push(`${run.jobs_fetched} ${run.jobs_fetched === 1 ? "listing" : "listings"}`);
  if (run.finished_at) {
    const seconds = Math.max(0, Math.round((new Date(run.finished_at).getTime() - new Date(run.started_at).getTime()) / 1000));
    parts.push(`${seconds}s`);
  }
  return parts.join(" · ");
}

export function SourceRunHistoryDialog({ sourceID, sourceName, onClose }: {
  sourceID: string | null;
  sourceName: string;
  onClose: () => void;
}) {
  const [runs, setRuns] = useState<SourceRun[] | null>(null);
  const [error, setError] = useState("");
  const [reload, setReload] = useState(0);

  useEffect(() => {
    if (!sourceID) return;
    const controller = new AbortController();
    setRuns(null);
    setError("");
    apiRequest<{ items: SourceRun[] }>(`/api/v1/sources/${sourceID}/runs?limit=20`, { signal: controller.signal })
      .then((response) => setRuns(response.items))
      .catch((requestError: unknown) => {
        if (!controller.signal.aborted) {
          setError(requestError instanceof Error ? requestError.message : "Could not load run history.");
        }
      });
    return () => controller.abort();
  }, [sourceID, reload]);

  return (
    <Dialog open={sourceID !== null} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>Refresh history: {sourceName}</DialogTitle>
      <DialogContent>
        <Stack gap={1.5} sx={{ pt: 1 }}>
          <Typography variant="body2" color="text.secondary">
            Up to the 20 most recent recorded refresh runs for this source. Runs made before
            history was added were not recorded.
          </Typography>
          {error && (
            <Alert severity="error" action={<Button color="inherit" onClick={() => setReload((value) => value + 1)}>Retry</Button>}>
              {error}
            </Alert>
          )}
          {!error && runs === null && <Typography>Loading run history…</Typography>}
          {runs?.length === 0 && <Typography>No refresh runs recorded yet.</Typography>}
          {runs?.map((run) => (
            <Stack key={run.id} gap={0.5} sx={{ borderBottom: 1, borderColor: "divider", pb: 1 }}>
              <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
                <Chip size="small" label={run.status} color={statusColor(run.status)} />
                <Typography variant="body2">{runSummary(run)}</Typography>
              </Stack>
              {run.error && <Typography variant="caption" color="error">{run.error}</Typography>}
              {run.status === "interrupted" && (
                <Typography variant="caption" color="text.secondary">
                  This run never finished; the API likely stopped while it was in progress.
                </Typography>
              )}
            </Stack>
          ))}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close history</Button>
      </DialogActions>
    </Dialog>
  );
}
