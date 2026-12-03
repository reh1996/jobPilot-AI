import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import App from "./App";

vi.mock("@mui/x-data-grid", () => ({
  DataGrid: ({ rows }: { rows: { id: string; title: string; company_name: string }[] }) => (
    <div>{rows.map((row) => <div key={row.id}>{row.title} {row.company_name}</div>)}</div>
  ),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("service status dashboard", () => {
  it("shows dependency errors from the real readiness endpoints", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = String(input);
        if (path === "/api/v1/companies" || path === "/api/v1/sources") {
          return Response.json({ items: [] });
        }
        if (path.startsWith("/api/v1/jobs")) {
          return Response.json({ items: [], total: 0, limit: 25, offset: 0 });
        }
        const ready = path.endsWith("/readyz");
        const ai = path.startsWith("/ai");
        const unavailable = ready && ai;
        return new Response(
          JSON.stringify(
            unavailable
              ? { status: "not_ready", reason: "Ollama API unavailable: connection refused" }
              : { status: ready ? "ready" : "ok" },
          ),
          { status: unavailable ? 503 : 200 },
        );
      }),
    );

    render(<App />);

    expect(await screen.findByText(/Ollama API unavailable: connection refused/)).toBeInTheDocument();
    expect(screen.getByText("AI: not ready")).toBeInTheDocument();
  });

  it("renders persisted jobs returned by the discovery API", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = String(input);
        if (path === "/api/v1/companies" || path === "/api/v1/sources") {
          return Response.json({ items: [] });
        }
        if (path.startsWith("/api/v1/jobs")) {
          return Response.json({
            items: [{
              id: "job-1",
              company_id: "company-1",
              company_name: "Example GmbH",
              source_id: "source-1",
              source_type: "greenhouse",
              external_id: "42",
              title: "Backend Engineer",
              description: "Build reliable services.",
              canonical_url: "https://boards.greenhouse.io/example/jobs/42",
              application_url: "https://boards.greenhouse.io/example/jobs/42",
              workplace_type: "remote",
              status: "active",
              first_seen_at: "2026-12-03T00:00:00Z",
              last_seen_at: "2026-12-03T00:00:00Z",
            }],
            total: 1,
            limit: 25,
            offset: 0,
          });
        }
        return Response.json({ status: "ok" });
      }),
    );

    render(<App />);

    expect(await screen.findByText(/Backend Engineer/)).toBeInTheDocument();
    expect(screen.getByText(/Example GmbH/)).toBeInTheDocument();
  });
});
