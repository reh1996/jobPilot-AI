package scheduler

import (
	"context"
	"errors"
	"testing"

	"jobpilot-ai/backend/internal/discovery"
)

type fakeDiscovery struct {
	ids       []string
	refreshed []string
	err       error
}

func (f *fakeDiscovery) ListDueSourceIDs(context.Context) ([]string, error) { return f.ids, nil }
func (f *fakeDiscovery) RefreshScheduledSource(_ context.Context, id string) (discovery.RefreshResult, error) {
	f.refreshed = append(f.refreshed, id)
	if id == "first" {
		return discovery.RefreshResult{}, f.err
	}
	return discovery.RefreshResult{SourceID: id, JobsFetched: 1}, nil
}

func TestScheduledRefreshContinuesAfterFailureOrClaimConflict(t *testing.T) {
	for _, err := range []error{discovery.ErrConflict, errors.New("provider unavailable")} {
		service := &fakeDiscovery{ids: []string{"first", "second"}, err: err}
		refreshDue(context.Background(), service)
		if len(service.refreshed) != 2 || service.refreshed[1] != "second" {
			t.Fatalf("refreshes after %v: %v", err, service.refreshed)
		}
	}
}

func TestScheduledRefreshStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := &fakeDiscovery{ids: []string{"first"}}
	refreshDue(ctx, service)
	if len(service.refreshed) != 0 {
		t.Fatal("cancelled scheduler refreshed a source")
	}
}
