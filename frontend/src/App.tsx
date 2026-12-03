import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  AppBar,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Stack,
  Toolbar,
  Typography,
} from "@mui/material";

type EndpointState = {
  status: "checking" | "ready" | "not_ready" | "unavailable";
  detail: string;
};

type ServiceState = {
  health: EndpointState;
  readiness: EndpointState;
};

type ServicesState = {
  api: ServiceState;
  ai: ServiceState;
};

const checking: EndpointState = { status: "checking", detail: "Checking service…" };

const initialState: ServicesState = {
  api: { health: checking, readiness: checking },
  ai: { health: checking, readiness: checking },
};

async function requestStatus(path: string): Promise<EndpointState> {
  try {
    const response = await fetch(path);
    let payload: Record<string, unknown> = {};
    try {
      payload = (await response.json()) as Record<string, unknown>;
    } catch (error) {
      if (!(error instanceof SyntaxError)) {
        throw error;
      }
    }

    if (!response.ok) {
      const reason = payload.reason ?? payload.detail ?? `HTTP ${response.status}`;
      return { status: "not_ready", detail: String(reason) };
    }
    return { status: "ready", detail: String(payload.status ?? "Responding") };
  } catch (error) {
    const detail = error instanceof Error ? error.message : "Unknown network error";
    return { status: "unavailable", detail };
  }
}

function StatusLine({ label, result }: { label: string; result: EndpointState }) {
  const color =
    result.status === "ready"
      ? "success"
      : result.status === "checking"
        ? "default"
        : "error";
  return (
    <Stack direction="row" alignItems="center" justifyContent="space-between" gap={2}>
      <Typography variant="body2">{label}</Typography>
      <Stack direction="row" alignItems="center" gap={1}>
        <Typography variant="caption" color="text.secondary">
          {result.detail}
        </Typography>
        <Chip size="small" color={color} label={result.status.replace("_", " ")} />
      </Stack>
    </Stack>
  );
}

function ServiceCard({
  title,
  description,
  state,
}: {
  title: string;
  description: string;
  state: ServiceState;
}) {
  return (
    <Card variant="outlined">
      <CardContent>
        <Typography variant="h6" component="h2" gutterBottom>
          {title}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          {description}
        </Typography>
        <Stack gap={1.5}>
          <StatusLine label="Process health" result={state.health} />
          <StatusLine label="Dependency readiness" result={state.readiness} />
        </Stack>
      </CardContent>
    </Card>
  );
}

export default function App() {
  const [services, setServices] = useState(initialState);
  const [isRefreshing, setIsRefreshing] = useState(false);

  const refresh = useCallback(async () => {
    setIsRefreshing(true);
    const paths = [
      "/api/healthz",
      "/api/readyz",
      "/ai/healthz",
      "/ai/readyz",
    ] as const;
    const results = await Promise.all(paths.map(requestStatus));
    setServices({
      api: { health: results[0], readiness: results[1] },
      ai: { health: results[2], readiness: results[3] },
    });
    setIsRefreshing(false);
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return (
    <Box minHeight="100vh">
      <AppBar position="static" color="inherit" elevation={0}>
        <Toolbar>
          <Typography variant="h6" component="div" fontWeight={700}>
            JobPilot AI
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ ml: 2 }}>
            Local job-search assistant
          </Typography>
        </Toolbar>
      </AppBar>
      <Container maxWidth="md" sx={{ py: 5 }}>
        <Stack gap={3}>
          <Box>
            <Typography variant="h4" component="h1" gutterBottom>
              Phase 1 · Foundation
            </Typography>
            <Typography color="text.secondary">
              Service status from this local environment. No sample job data is
              shown.
            </Typography>
          </Box>
          <Alert severity="info">
            Ollama and its models are optional for startup. AI readiness remains
            unavailable until the configured chat and embedding models are
            installed.
          </Alert>
          <Stack gap={2}>
            <ServiceCard
              title="Go API"
              description="Owns application data and checks PostgreSQL readiness."
              state={services.api}
            />
            <ServiceCard
              title="Python AI service"
              description="Reports Ollama connectivity and configured model availability."
              state={services.ai}
            />
          </Stack>
          <Box>
            <Button onClick={() => void refresh()} disabled={isRefreshing} variant="contained">
              {isRefreshing ? "Refreshing…" : "Refresh status"}
            </Button>
          </Box>
        </Stack>
      </Container>
    </Box>
  );
}
