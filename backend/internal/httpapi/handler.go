package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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
	ListSources(context.Context) ([]discovery.Source, error)
	ListJobs(context.Context, int, int, string) (discovery.JobPage, error)
	GetJob(context.Context, string) (discovery.Job, error)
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
			router.Post("/sources/{sourceID}/refresh", h.refreshSource)
			router.Get("/jobs", h.listJobs)
			router.Get("/jobs/{jobID}", h.getJob)
			router.Post("/jobs/import-link", h.importJobLink)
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
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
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
	page, err := h.discovery.ListJobs(r.Context(), limit, offset, r.URL.Query().Get("q"))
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
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, job)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h handler) writeError(w http.ResponseWriter, err error) {
	switch {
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
