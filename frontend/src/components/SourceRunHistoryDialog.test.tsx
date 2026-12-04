import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { SourceRunHistoryDialog } from "./SourceRunHistoryDialog";
import type { SourceRun } from "../types/discovery";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const runs: SourceRun[] = [
  {
    id: "run-newest", source_id: "source-1", triggered_by: "manual",
    started_at: "2026-12-04T10:00:00Z", finished_at: "2026-12-04T10:00:12Z",
    status: "partial", jobs_fetched: 40, error: "Saved 40 listings, but page 3 failed.",
  },
  {
    id: "run-interrupted", source_id: "source-1", triggered_by: "scheduled",
    started_at: "2026-12-04T09:00:00Z", status: "interrupted",
  },
  {
    id: "run-oldest", source_id: "source-1", triggered_by: "scheduled",
    started_at: "2026-12-04T08:00:00Z", finished_at: "2026-12-04T08:00:03Z",
    status: "refreshed", jobs_fetched: 27,
  },
];

describe("source run history dialog", () => {
  it("requests recorded runs once and shows status, counts, errors, and interruptions", async () => {
    const fetchMock = vi.fn(async () => Response.json({ items: runs }));
    vi.stubGlobal("fetch", fetchMock);
    render(<SourceRunHistoryDialog sourceID="source-1" sourceName="Example Board" onClose={() => {}} />);
    expect(await screen.findByText("partial")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/sources/source-1/runs?limit=20", expect.anything());
    expect(screen.getByText(/manual · 40 listings · 12s/)).toBeInTheDocument();
    expect(screen.getByText("Saved 40 listings, but page 3 failed.")).toBeInTheDocument();
    expect(screen.getByText(/never finished; the API likely stopped/)).toBeInTheDocument();
    expect(screen.getByText(/scheduled · 27 listings · 3s/)).toBeInTheDocument();
    expect(screen.getByText(/Runs made before\s+history was added were not recorded/)).toBeInTheDocument();
  });

  it("shows the empty state without inventing runs", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ items: [] })));
    render(<SourceRunHistoryDialog sourceID="source-1" sourceName="Example Board" onClose={() => {}} />);
    expect(await screen.findByText("No refresh runs recorded yet.")).toBeInTheDocument();
    expect(screen.queryByText("refreshed")).not.toBeInTheDocument();
  });

  it("shows load failures and retries the same source", async () => {
    let fail = true;
    const fetchMock = vi.fn(async () => {
      if (fail) return Response.json({ message: "Run history unavailable." }, { status: 503 });
      return Response.json({ items: [runs[2]] });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<SourceRunHistoryDialog sourceID="source-1" sourceName="Example Board" onClose={() => {}} />);
    expect(await screen.findByText("Run history unavailable.")).toBeInTheDocument();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByText("refreshed")).toBeInTheDocument();
    expect(screen.queryByText("Run history unavailable.")).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock).toHaveBeenLastCalledWith("/api/v1/sources/source-1/runs?limit=20", expect.anything());
  });
});
