import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import App from "./App";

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

    expect(await screen.findByText("Ollama API unavailable: connection refused")).toBeInTheDocument();
    expect(screen.getByText("not ready", { selector: ".MuiChip-label" })).toBeInTheDocument();
  });
});
