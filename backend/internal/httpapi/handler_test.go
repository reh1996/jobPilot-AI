package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDatabase struct {
	err error
}

func (db fakeDatabase) PingContext(context.Context) error {
	return db.err
}

func TestHealthDoesNotDependOnDatabase(t *testing.T) {
	response := httptest.NewRecorder()
	NewHandler(fakeDatabase{err: errors.New("database down")}, nil).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
	)
	if response.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestReadinessRequiresDatabase(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "ready", want: http.StatusOK},
		{name: "database unavailable", err: errors.New("connection refused"), want: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			NewHandler(fakeDatabase{err: test.err}, nil).ServeHTTP(
				response,
				httptest.NewRequest(http.MethodGet, "/readyz", nil),
			)
			if response.Code != test.want {
				t.Fatalf("readiness status = %d, want %d", response.Code, test.want)
			}
		})
	}
}
