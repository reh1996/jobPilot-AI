package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"jobpilot-ai/backend/internal/discovery"
)

type databasePinger interface {
	PingContext(context.Context) error
}

type discoveryAPI interface {
	ListCompanies(context.Context) ([]discovery.Company, error)
	CreateCompany(context.Context, discovery.CompanyInput) (discovery.Company, error)
	UpdateCompany(context.Context, string, discovery.CompanyInput) (discovery.Company, error)
	DeleteCompany(context.Context, string) error
	CreateSource(context.Context, string, discovery.SourceInput) (discovery.Source, error)
	CreateJoobleSource(context.Context, discovery.JoobleSearchInput) (discovery.Source, error)
	ListSources(context.Context) ([]discovery.Source, error)
	UpdateSourceSettings(context.Context, string, discovery.SourceSettingsInput) (discovery.Source, error)
	ListJobs(context.Context, int, int, discovery.JobFilters) (discovery.JobPage, error)
	GetJob(context.Context, string) (discovery.Job, error)
	ListSourceRuns(context.Context, string, int) ([]discovery.SourceRun, error)
	ImportJobLink(context.Context, discovery.JobLinkInput) (discovery.Job, error)
	RefreshSource(context.Context, string) (discovery.RefreshResult, error)
}

type handler struct {
	discovery discoveryAPI
}

func NewHandler(db databasePinger, discoveryService discoveryAPI) http.Handler {
	router := chi.NewRouter()
	router.Get("/healthz", health)
	router.Get("/readyz", readiness(db))
	if discoveryService != nil {
		h := handler{discovery: discoveryService}
		router.Route("/api/v1", func(router chi.Router) {
			router.Get("/companies", h.listCompanies)
			router.Post("/companies", h.createCompany)
			router.Patch("/companies/{companyID}", h.updateCompany)
			router.Delete("/companies/{companyID}", h.deleteCompany)
			router.Post("/companies/{companyID}/sources", h.createSource)
			router.Get("/sources", h.listSources)
			router.Post("/sources/jooble", h.createJoobleSource)
			router.Patch("/sources/{sourceID}", h.updateSourceSettings)
			router.Post("/sources/{sourceID}/refresh", h.refreshSource)
			router.Get("/sources/{sourceID}/runs", h.listSourceRuns)
			router.Get("/jobs", h.listJobs)
			router.Get("/jobs/{jobID}", h.getJob)
			router.Post("/jobs/import-link", h.importJobLink)
			router.Post("/alerts/preview", h.previewAlert)
		})
	}
	return router
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "api",
	})
}

func readiness(db databasePinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":  "not_ready",
				"service": "api",
				"reason":  "database unavailable",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":   "ready",
			"service":  "api",
			"database": "ready",
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h handler) listCompanies(w http.ResponseWriter, r *http.Request) {
	companies, err := h.discovery.ListCompanies(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": companies})
}

func (h handler) createCompany(w http.ResponseWriter, r *http.Request) {
	var input discovery.CompanyInput
	if !decodeBody(w, r, &input) {
		return
	}
	company, err := h.discovery.CreateCompany(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, company)
}

func (h handler) updateCompany(w http.ResponseWriter, r *http.Request) {
	var input discovery.CompanyInput
	if !decodeBody(w, r, &input) {
		return
	}
	id := chi.URLParam(r, "companyID")
	if !isUUID(id) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "companyID must be a UUID."})
		return
	}
	company, err := h.discovery.UpdateCompany(r.Context(), id, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, company)
}

func (h handler) deleteCompany(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "companyID")
	if !isUUID(id) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "companyID must be a UUID."})
		return
	}
	if err := h.discovery.DeleteCompany(r.Context(), id); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) createSource(w http.ResponseWriter, r *http.Request) {
	var input discovery.SourceInput
	if !decodeBody(w, r, &input) {
		return
	}
	companyID := chi.URLParam(r, "companyID")
	if !isUUID(companyID) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "companyID must be a UUID."})
		return
	}
	source, err := h.discovery.CreateSource(r.Context(), companyID, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, source)
}

func (h handler) listSources(w http.ResponseWriter, r *http.Request) {
	sources, err := h.discovery.ListSources(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": sources})
}

func (h handler) createJoobleSource(w http.ResponseWriter, r *http.Request) {
	var input discovery.JoobleSearchInput
	if !decodeBody(w, r, &input) {
		return
	}
	source, err := h.discovery.CreateJoobleSource(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, source)
}

func (h handler) refreshSource(w http.ResponseWriter, r *http.Request) {
	sourceID := chi.URLParam(r, "sourceID")
	if !isUUID(sourceID) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "sourceID must be a UUID."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	result, err := h.discovery.RefreshSource(ctx, sourceID)
	if err != nil {
		if result.Partial {
			status := http.StatusBadGateway
			if errors.Is(err, discovery.ErrJoobleQuota) {
				status = http.StatusTooManyRequests
			}
			pageWord := "pages"
			if result.PagesFetched == 1 {
				pageWord = "page"
			}
			writeJSON(w, status, struct {
				apiError
				PartialResult discovery.RefreshResult `json:"partial_result"`
			}{
				apiError: apiError{
					Code: "source_partial",
					Message: fmt.Sprintf("Saved %d unique listings from %d %s, but refresh is incomplete: %s",
						result.JobsFetched, result.PagesFetched, pageWord, err),
				},
				PartialResult: result,
			})
			return
		}
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h handler) listSourceRuns(w http.ResponseWriter, r *http.Request) {
	sourceID := chi.URLParam(r, "sourceID")
	if !isUUID(sourceID) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "sourceID must be a UUID."})
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_query", Message: "limit must be an integer"})
			return
		}
		limit = parsed
	}
	runs, err := h.discovery.ListSourceRuns(r.Context(), sourceID, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": runs})
}

func (h handler) updateSourceSettings(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "sourceID")
	if !isUUID(id) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "sourceID must be a UUID."})
		return
	}
	var input discovery.SourceSettingsInput
	if !decodeBody(w, r, &input) {
		return
	}
	source, err := h.discovery.UpdateSourceSettings(r.Context(), id, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, source)
}

func (h handler) listJobs(w http.ResponseWriter, r *http.Request) {
	limit := 25
	offset := 0
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_query", Message: "limit must be an integer"})
			return
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_query", Message: "offset must be an integer"})
			return
		}
	}
	query := r.URL.Query()
	page, err := h.discovery.ListJobs(r.Context(), limit, offset, discovery.JobFilters{
		Search: query.Get("q"), Title: query.Get("title"), Location: query.Get("location"),
		SourceType: query.Get("source_type"), WorkplaceType: query.Get("workplace_type"),
		DescriptionKind: query.Get("description_kind"),
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h handler) getJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "jobID")
	if !isUUID(jobID) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_id", Message: "jobID must be a UUID."})
		return
	}
	job, err := h.discovery.GetJob(r.Context(), jobID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h handler) importJobLink(w http.ResponseWriter, r *http.Request) {
	var input discovery.JobLinkInput
	if !decodeBody(w, r, &input) {
		return
	}
	job, err := h.discovery.ImportJobLink(r.Context(), input)
	if err != nil {
		if input.ImportMethod == "email_alert" && errors.Is(err, discovery.ErrConflict) {
			writeJSON(w, http.StatusConflict, apiError{Code: "duplicate_job", Message: "This job URL is already saved; existing details were left unchanged."})
			return
		}
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, job)
}

func (h handler) previewAlert(w http.ResponseWriter, r *http.Request) {
	format, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || (format != "text/plain" && format != "message/rfc822") {
		writeJSON(w, http.StatusUnsupportedMediaType, apiError{Code: "unsupported_alert_type", Message: "Send UTF-8 text/plain or an .eml message as message/rfc822."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, discovery.MaxAlertBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			writeJSON(w, http.StatusRequestEntityTooLarge, apiError{Code: "alert_too_large", Message: "Alert input must not exceed 1 MiB."})
		} else {
			writeJSON(w, http.StatusBadRequest, apiError{Code: "unreadable_alert", Message: "The alert body could not be read."})
		}
		return
	}
	preview, err := discovery.PreviewAlert(data, format)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, discovery.ErrJoobleNotConfigured):
		writeJSON(w, http.StatusServiceUnavailable, apiError{Code: "provider_not_configured", Message: "Configure the German Jooble API key locally before refreshing."})
	case errors.Is(err, discovery.ErrJoobleQuota):
		writeJSON(w, http.StatusTooManyRequests, apiError{Code: "provider_quota", Message: "Jooble requests are blocked until midnight UTC. Existing listings are unchanged."})
	case errors.Is(err, discovery.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_input", Message: err.Error()})
	case errors.Is(err, discovery.ErrNotFound):
		writeJSON(w, http.StatusNotFound, apiError{Code: "not_found", Message: "The requested resource was not found."})
	case errors.Is(err, discovery.ErrConflict):
		writeJSON(w, http.StatusConflict, apiError{Code: "conflict", Message: "The request conflicts with existing data."})
	case errors.Is(err, discovery.ErrSourceUnavailable):
		writeJSON(w, http.StatusBadGateway, apiError{Code: "source_unavailable", Message: "The job source could not be refreshed; existing listings were left unchanged."})
	default:
		slog.Error("discovery request failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Code: "internal_error", Message: "The request could not be completed."})
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_json", Message: "Request body must be valid JSON with supported fields."})
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_json", Message: "Request body must contain a single JSON object."})
		return false
	}
	return true
}

func isUUID(value string) bool {
	value = strings.ToLower(value)
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		switch index {
		case 8, 13, 18, 23:
			if char != '-' {
				return false
			}
		default:
			if !(char >= '0' && char <= '9') && !(char >= 'a' && char <= 'f') {
				return false
			}
		}
	}
	return true
}
