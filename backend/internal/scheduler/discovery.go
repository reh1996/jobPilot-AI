package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"jobpilot-ai/backend/internal/discovery"
)

type DiscoveryService interface {
	ListDueSourceIDs(context.Context) ([]string, error)
	RefreshScheduledSource(context.Context, string) (discovery.RefreshResult, error)
}

func RunDiscovery(ctx context.Context, service DiscoveryService) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		refreshDue(ctx, service)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func refreshDue(ctx context.Context, service DiscoveryService) {
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	ids, err := service.ListDueSourceIDs(queryCtx)
	cancel()
	if err != nil {
		slog.Error("list scheduled discovery sources", "error", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		result, err := service.RefreshScheduledSource(ctx, id)
		if err != nil {
			if errors.Is(err, discovery.ErrConflict) {
				continue
			}
			slog.Error("scheduled discovery refresh failed", "source_id", id, "error", err)
			continue
		}
		slog.Info("scheduled discovery refresh completed", "source_id", id, "jobs_fetched", result.JobsFetched)
	}
}
