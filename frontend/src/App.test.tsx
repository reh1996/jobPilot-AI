import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import App from "./App";

vi.mock("@mui/x-data-grid", () => ({
  DataGrid: ({ rows, onRowClick, paginationModel, onPaginationModelChange, localeText }: {
    rows: { id: string; title: string; company_name: string }[];
    onRowClick?: (params: { row: { id: string; title: string; company_name: string } }) => void;
    paginationModel: { page: number; pageSize: number };
    onPaginationModelChange: (model: { page: number; pageSize: number }) => void;
    localeText: { noRowsLabel: string };
  }) => (
    <div>
      {rows.length === 0 ? localeText.noRowsLabel : rows.map((row) =>
        <button key={row.id} onClick={() => onRowClick?.({ row })}>{row.title} {row.company_name}</button>)}
      <button onClick={() => onPaginationModelChange({ ...paginationModel, page: paginationModel.page + 1 })}>Next jobs page</button>
    </div>
  ),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("service status dashboard", () => {
  it("combines independent server filters, resets pagination, and clears without provider requests", async () => {
    const jobRequests: URLSearchParams[] = [];
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const path = String(input);
      if (path === "/api/v1/companies" || path === "/api/v1/sources") return Response.json({ items: [] });
      if (path.startsWith("/api/v1/jobs?")) {
        jobRequests.push(new URL(path, "http://localhost").searchParams);
        return Response.json({ items: [], total: 100, limit: 25, offset: 0 });
      }
      return Response.json({ status: "ready" });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: "Next jobs page" }));
    await waitFor(() => expect(jobRequests.at(-1)?.get("offset")).toBe("25"));
    fireEvent.change(screen.getByRole("textbox", { name: "Search jobs" }), { target: { value: "Fictional" } });
    fireEvent.change(screen.getByRole("textbox", { name: "Title contains" }), { target: { value: " Backend " } });
    fireEvent.change(screen.getByRole("textbox", { name: "Location contains" }), { target: { value: " Berlin " } });
    for (const [label, option] of [["Source type", "Jooble"], ["Work arrangement", "Remote"], ["Description type", "Snippet only"]]) {
      fireEvent.mouseDown(screen.getByRole("combobox", { name: label }));
      fireEvent.click(await screen.findByRole("option", { name: option }));
    }
    await waitFor(() => expect(Object.fromEntries(jobRequests.at(-1) ?? [])).toEqual({
      limit: "25", offset: "0", q: "Fictional", title: "Backend", location: "Berlin",
      source_type: "jooble", workplace_type: "remote", description_kind: "snippet",
    }));
    fireEvent.click(screen.getByRole("button", { name: "Clear filters" }));
    await waitFor(() => expect(Object.fromEntries(jobRequests.at(-1) ?? [])).toEqual({ limit: "25", offset: "0" }));
    expect(screen.getByRole("textbox", { name: "Title contains" })).toHaveValue("");
    expect(screen.getByRole("combobox", { name: "Work arrangement" })).toHaveTextContent("All arrangements");
    expect(screen.getByRole("button", { name: "Clear filters" })).toBeDisabled();
    expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/refresh"))).toBe(false);
  });

  it("hides stale results after a filter error and retries the same criteria", async () => {
    let fail = true;
    const jobRequests: URLSearchParams[] = [];
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL) => {
      const path = String(input);
      if (path === "/api/v1/companies" || path === "/api/v1/sources") return Response.json({ items: [] });
      if (path.startsWith("/api/v1/jobs?")) {
        const params = new URL(path, "http://localhost").searchParams;
        jobRequests.push(params);
        if (params.has("title")) {
          if (fail) return Response.json({ message: "Filter data unavailable." }, { status: 503 });
          return Response.json({ items: [], total: 0, limit: 25, offset: 0 });
        }
        return Response.json({ items: [{ id: "old-job", title: "Previously visible job" }], total: 1, limit: 25, offset: 0 });
      }
      return Response.json({ status: "ready" });
    }));
    render(<App />);
    expect(await screen.findByRole("button", { name: /Previously visible job/ })).toBeInTheDocument();
    fireEvent.change(screen.getByRole("textbox", { name: "Title contains" }), { target: { value: "Missing" } });
    expect(await screen.findByText("Filter data unavailable.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Previously visible job/ })).not.toBeInTheDocument();
    expect(screen.getByText(/Listings unavailable/)).toBeInTheDocument();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByText("No jobs match these filters. Try adjusting or clearing them.")).toBeInTheDocument();
    expect(jobRequests.at(-1)?.get("title")).toBe("Missing");
    expect(screen.queryByText("Filter data unavailable.")).not.toBeInTheDocument();
  });

  it("creates a Jooble search without fetching external listings", async () => {
    const source = {
      id: "jooble-source", source_type: "jooble", board_id: "query-id",
      search_keywords: "Backend Engineer", search_location: "Germany", enabled: true,
      refresh_interval_hours: 0, max_pages: 3, refresh_attempts: 0, last_fetch_status: "never",
    };
    let created = false;
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      if (path === "/api/v1/sources/jooble" && init?.method === "POST") {
        created = true;
        return Response.json(source, { status: 201 });
      }
      if (path === "/api/v1/companies") return Response.json({ items: [] });
      if (path === "/api/v1/sources") return Response.json({ items: created ? [source] : [] });
      if (path.startsWith("/api/v1/jobs")) return Response.json({ items: [], total: 0, limit: 25, offset: 0 });
      return Response.json({ status: "ready" });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: "Add Jooble search" }));
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Role preset" }));
    fireEvent.click(await screen.findByRole("option", { name: "Backend Engineer" }));
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Pages per refresh" }));
    fireEvent.click(await screen.findByRole("option", { name: "3 pages (up to 60 listings)" }));
    fireEvent.click(screen.getByRole("button", { name: "Save search" }));
    expect(await screen.findByText("Jooble: Backend Engineer (Germany)")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sources/jooble", expect.objectContaining({
      body: JSON.stringify({ keywords: "Backend Engineer", location: "Germany", max_pages: 3 }),
    }));
    expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/refresh"))).toBe(false);
  });

  it("edits a Jooble page cap without refreshing and reloads retained pages after a partial failure", async () => {
    let source = {
      id: "jooble-source", source_type: "jooble", board_id: "query-id",
      search_keywords: "Golang Developer", search_location: "Germany", enabled: true,
      refresh_interval_hours: 0, max_pages: 5, refresh_attempts: 0, last_fetch_status: "never",
    };
    let partial = false;
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      if (path === "/api/v1/sources/jooble-source" && init?.method === "PATCH") {
        source = { ...source, ...JSON.parse(String(init.body)) };
        return Response.json(source);
      }
      if (path.endsWith("/refresh")) {
        partial = true;
        source = { ...source, last_fetch_status: "partial", refresh_attempts: 1 };
        return Response.json({ code: "source_partial", message: "Saved 20 listings, but refresh is incomplete." }, { status: 429 });
      }
      if (path === "/api/v1/companies") return Response.json({ items: [] });
      if (path === "/api/v1/sources") return Response.json({ items: [source] });
      if (path.startsWith("/api/v1/jobs")) return Response.json({
        items: partial ? [{ id: "retained-job", title: "Retained prior-page listing" }] : [],
        total: partial ? 1 : 0, limit: 25, offset: 0,
      });
      return Response.json({ status: "ready" });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.mouseDown(await screen.findByRole("combobox", { name: "Pages per refresh for Jooble: Golang Developer (Germany)" }));
    fireEvent.click(await screen.findByRole("option", { name: "3 pages" }));
    await screen.findByText("Source settings saved.");
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sources/jooble-source", expect.objectContaining({
      method: "PATCH", body: JSON.stringify({ max_pages: 3 }),
    }));
    expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/refresh"))).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
    expect(await screen.findByText("Saved 20 listings, but refresh is incomplete.")).toBeInTheDocument();
    expect(await screen.findByText(/Retained prior-page listing/)).toBeInTheDocument();
    expect(screen.getByText("partial")).toBeInTheDocument();
  });

  it("warns about Jooble snippets and does not present a verified application link", async () => {
    const job = {
      id: "jooble-job", company_id: "company-1", company_name: "Synthetic GmbH",
      source_id: "jooble-source", source_type: "jooble", external_id: "123",
      title: "Synthetic Software Engineer", description: "Build services.",
      description_kind: "snippet", provider_source: "Example Portal",
      canonical_url: "https://de.jooble.org/jdp/123", application_url: "https://de.jooble.org/jdp/123",
      workplace_type: "unknown", status: "active",
      first_seen_at: "2026-12-03T00:00:00Z", last_seen_at: "2026-12-03T00:00:00Z",
    };
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL) => {
      const path = String(input);
      if (path === "/api/v1/companies" || path === "/api/v1/sources") return Response.json({ items: [] });
      if (path === "/api/v1/jobs/jooble-job") return Response.json(job);
      if (path.startsWith("/api/v1/jobs")) return Response.json({ items: [job], total: 1, limit: 25, offset: 0 });
      return Response.json({ status: "ready" });
    }));
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: /Synthetic Software Engineer/ }));
    expect(await screen.findByText(/Incomplete description: this is a provider snippet/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "View Jooble listing" })).toHaveAttribute("href", job.canonical_url);
    expect(screen.queryByRole("link", { name: "Open application page" })).not.toBeInTheDocument();
  });

  it("persists source pause and manual-only settings through the API", async () => {
    let source = {
      id: "source-1", company_id: "company-1", company_name: "Example GmbH",
      source_type: "greenhouse", board_id: "example", enabled: true,
      refresh_interval_hours: 6, refresh_attempts: 0, last_fetch_status: "never",
    };
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      if (path === "/api/v1/sources/source-1" && init?.method === "PATCH") {
        source = { ...source, ...JSON.parse(String(init.body)) };
        return Response.json(source);
      }
      if (path === "/api/v1/companies") return Response.json({ items: [{ id: "company-1", name: "Example GmbH" }] });
      if (path === "/api/v1/sources") return Response.json({ items: [source] });
      if (path.startsWith("/api/v1/jobs")) return Response.json({ items: [], total: 0, limit: 25, offset: 0 });
      return Response.json({ status: "ready" });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "Pause" }));
    expect(await screen.findByRole("button", { name: "Resume" })).toBeInTheDocument();
    expect(screen.getByText("Paused: no new refreshes")).toBeInTheDocument();
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Refresh interval for Example GmbH" }));
    fireEvent.click(await screen.findByRole("option", { name: "Manual only" }));
    await screen.findByText("Source settings saved.");
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sources/source-1", expect.objectContaining({
      method: "PATCH", body: JSON.stringify({ refresh_interval_hours: 0 }),
    }));
  });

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

  it("requires reviewed job fields before saving alert provenance without raw email content", async () => {
    const url = "https://example.test/jobs/reviewed";
    const job = {
      id: "reviewed-job", title: "Synthetic Reviewed Go Engineer", company_name: "Fictional GmbH",
      import_method: "email_alert", source_type: "manual_link", description_kind: "user_provided",
      canonical_url: url, application_url: url, description: "Reviewed requirements only.", workplace_type: "unknown",
    };
    let saved = false;
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      if (path === "/api/v1/alerts/preview") return Response.json({
        text: "PRIVATE-RECIPIENT@example.test\nSynthetic alert body",
        links: [{ url, label: "Unverified title suggestion" }], warnings: [],
      });
      if (path === "/api/v1/jobs/import-link") { saved = true; return Response.json(job, { status: 201 }); }
      if (path === "/api/v1/companies" || path === "/api/v1/sources") return Response.json({ items: [] });
      if (path === "/api/v1/jobs/reviewed-job") return Response.json(job);
      if (path.startsWith("/api/v1/jobs")) return Response.json({ items: saved ? [job] : [], total: saved ? 1 : 0, limit: 25, offset: 0 });
      if (init?.method === "POST") throw new Error("Unexpected network request");
      return Response.json({ status: "ready" });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: "Import alert" }));
    fireEvent.change(screen.getByLabelText("Alert text"), { target: { value: "Synthetic alert https://example.test/jobs/reviewed" } });
    fireEvent.click(screen.getByRole("button", { name: "Preview alert" }));
    fireEvent.click(await screen.findByRole("button", { name: "Review link" }));
    expect(await screen.findByRole("textbox", { name: /^Job URL/ })).toHaveValue(url);
    expect(screen.getByRole("textbox", { name: /^Job title/ })).toHaveValue("");
    expect(screen.getByLabelText("Description (optional)")).toHaveValue("");
    expect(saved).toBe(false);
    fireEvent.change(screen.getByRole("textbox", { name: /^Job title/ }), { target: { value: job.title } });
    fireEvent.change(screen.getByRole("textbox", { name: /^Company/ }), { target: { value: job.company_name } });
    fireEvent.change(screen.getByLabelText("Description (optional)"), { target: { value: job.description } });
    fireEvent.click(screen.getByRole("button", { name: "Save job" }));
    expect(await screen.findByRole("button", { name: "Saved" })).toBeInTheDocument();
    const saveCall = fetchMock.mock.calls.find(([input]) => String(input) === "/api/v1/jobs/import-link");
    expect(JSON.parse(String(saveCall?.[1]?.body))).toEqual({
      title: job.title, company_name: job.company_name, canonical_url: url, application_url: "",
      location: null, description: job.description, import_method: "email_alert",
    });
    expect(String(saveCall?.[1]?.body)).not.toContain("PRIVATE-RECIPIENT");
    fireEvent.click(screen.getByRole("button", { name: "Close alert preview" }));
    fireEvent.click(await screen.findByRole("button", { name: /Synthetic Reviewed Go Engineer/ }));
    expect(await screen.findByText(/Imported from a user-reviewed email alert/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Open application page" })).not.toBeInTheDocument();
  });
});
