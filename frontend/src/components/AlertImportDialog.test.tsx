import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { AlertImportDialog } from "./AlertImportDialog";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

it("uploads .eml bytes with their content type without saving or following links", async () => {
  const file = new File(["Subject: Synthetic alert\r\n\r\nhttps://example.test/jobs/42"], "synthetic.eml", { type: "message/rfc822" });
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    if (String(input) !== "/api/v1/alerts/preview" || !init?.body) throw new Error("Unexpected preview request");
    return Response.json({
    subject: "Synthetic alert", text: "Synthetic job text",
    links: [{ url: "https://example.test/jobs/42", label: "Synthetic Go Engineer" }], warnings: [],
    });
  });
  vi.stubGlobal("fetch", fetchMock);
  const review = vi.fn();
  render(<AlertImportDialog open onClose={vi.fn()} onReview={review} message="" />);
  fireEvent.mouseDown(screen.getByRole("combobox", { name: "Alert input format" }));
  fireEvent.click(await screen.findByRole("option", { name: "Email file (.eml)" }));
  fireEvent.change(screen.getByLabelText("Alert email file (.eml, up to 1 MiB)"), { target: { files: [file] } });
  fireEvent.click(screen.getByRole("button", { name: "Preview alert" }));
  expect(await screen.findByLabelText("Readable alert text")).toHaveValue("Synthetic job text");
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const request = fetchMock.mock.calls[0];
  expect(request[0]).toBe("/api/v1/alerts/preview");
  const init = request[1];
  if (!init) throw new Error("Missing preview request");
  expect(new Headers(init.headers).get("Content-Type")).toBe("message/rfc822");
  expect(init.body).toBe(file);
  expect(review).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Review link" }));
  expect(review).toHaveBeenCalledWith("https://example.test/jobs/42");
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

it("shows invalid-email errors instead of presenting a successful preview", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ message: "Unsupported email text charset." }, { status: 400 })));
  render(<AlertImportDialog open onClose={vi.fn()} onReview={vi.fn()} message="" />);
  fireEvent.change(screen.getByLabelText("Alert text"), { target: { value: "Synthetic alert" } });
  fireEvent.click(screen.getByRole("button", { name: "Preview alert" }));
  expect(await screen.findByText("Unsupported email text charset.")).toBeInTheDocument();
  expect(screen.queryByLabelText("Readable alert text")).not.toBeInTheDocument();
});
