import { useEffect, useRef, useState } from "react";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Stack, TextField, Typography } from "@mui/material";
import { apiRequest } from "../services/api";
import type { AlertPreview } from "../types/discovery";

export function AlertImportDialog({ open, onClose, onReview, lastSavedURL, message }: {
  open: boolean;
  onClose: () => void;
  onReview: (url: string) => void;
  lastSavedURL?: string;
  message: string;
}) {
  const [mode, setMode] = useState<"text" | "eml">("text");
  const [text, setText] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<AlertPreview | null>(null);
  const [savedURLs, setSavedURLs] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (lastSavedURL) setSavedURLs((current) => [...new Set([...current, lastSavedURL])]);
  }, [lastSavedURL]);

  const clear = () => {
    setText("");
    setFile(null);
    setPreview(null);
    setSavedURLs([]);
    setError("");
    if (fileInput.current) fileInput.current.value = "";
  };
  const close = () => {
    clear();
    onClose();
  };
  const parse = async () => {
    setError("");
    const body = mode === "eml" ? file : text;
    if (!body || new Blob([body]).size > 1048576) {
      setError("Choose a nonempty alert of at most 1 MiB.");
      return;
    }
    setLoading(true);
    try {
      const result = await apiRequest<AlertPreview>("/api/v1/alerts/preview", {
        method: "POST",
        headers: { "Content-Type": mode === "eml" ? "message/rfc822" : "text/plain; charset=utf-8" },
        body,
      });
      setPreview(result);
      setSavedURLs([]);
      setText("");
      setFile(null);
      if (fileInput.current) fileInput.current.value = "";
    } catch (error) {
      setError(error instanceof Error ? error.message : "Could not preview the alert.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onClose={loading ? undefined : close} fullWidth maxWidth="md">
      <DialogTitle>Import a job alert</DialogTitle>
      <DialogContent>
        <Stack gap={2} sx={{ pt: 1 }}>
          <Alert severity="info">
            Local preview only: no mailbox access, link fetching, or AI calls. Raw emails and headers are not stored.
            Only the individual job details you review and save are persisted.
          </Alert>
          {error && <Alert severity="error">{error}</Alert>}
          {message && <Alert severity="success">{message}</Alert>}
          {!preview ? (
            <>
              <TextField select label="Alert input format" value={mode} disabled={loading}
                onChange={(event) => {
                  const value = event.target.value;
                  if (value === "text" || value === "eml") { setMode(value); setError(""); }
                  else setError("Unsupported alert format.");
                }}>
                <MenuItem value="text">Pasted text</MenuItem>
                <MenuItem value="eml">Email file (.eml)</MenuItem>
              </TextField>
              {mode === "text" ? (
                <TextField label="Alert text" multiline minRows={5} value={text}
                  onChange={(event) => setText(event.target.value)} disabled={loading}
                  inputProps={{ maxLength: 1048576 }} />
              ) : (
                <Stack gap={1}>
                  <Typography component="label" htmlFor="alert-eml-file">Alert email file (.eml, up to 1 MiB)</Typography>
                  <input id="alert-eml-file" ref={fileInput} type="file" accept=".eml" disabled={loading}
                    onChange={(event) => {
                      const selected = event.target.files?.[0] ?? null;
                      if (selected && (!selected.name.toLowerCase().endsWith(".eml") || selected.size > 1048576)) {
                        setError("Choose an .eml file of at most 1 MiB.");
                        setFile(null);
                        event.target.value = "";
                      } else { setFile(selected); setError(""); }
                    }} />
                </Stack>
              )}
              <Button variant="contained" onClick={() => void parse()}
                disabled={loading || (mode === "text" ? !text.trim() : !file)}>
                {loading ? "Previewing..." : "Preview alert"}
              </Button>
            </>
          ) : (
            <>
              {preview.subject && <Typography variant="subtitle1">{preview.subject}</Typography>}
              <Alert severity="warning">
                These are unverified links, not automatically identified vacancies. Tracking redirects are not resolved.
                Verify the destination, title and employer, and paste only that job's requirements before saving.
              </Alert>
              {preview.warnings.map((warning, index) => <Alert severity="warning" key={index}>{warning}</Alert>)}
              <TextField label="Readable alert text" value={preview.text} multiline minRows={4}
                InputProps={{ readOnly: true }} />
              <Typography variant="subtitle2">{preview.links.length} HTTPS link candidates</Typography>
              {preview.links.map((link) => (
                <Stack key={link.url} gap={1} sx={{ border: 1, borderColor: "divider", borderRadius: 1, p: 2 }}>
                  <Typography>{link.label || "Unlabeled link"}</Typography>
                  <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>{link.url}</Typography>
                  <Button variant="outlined" disabled={savedURLs.includes(link.url)} onClick={() => onReview(link.url)}>
                    {savedURLs.includes(link.url) ? "Saved" : "Review link"}
                  </Button>
                </Stack>
              ))}
              <Button onClick={clear}>Preview another alert</Button>
            </>
          )}
        </Stack>
      </DialogContent>
      <DialogActions><Button onClick={close} disabled={loading}>Close alert preview</Button></DialogActions>
    </Dialog>
  );
}
