package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"jobpilot-ai/backend/internal/config"
	"jobpilot-ai/backend/internal/discovery"
	"jobpilot-ai/backend/internal/httpapi"
	"jobpilot-ai/backend/internal/repositories"
	"jobpilot-ai/backend/internal/scheduler"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load configuration", "error", err)
		os.Exit(1)
	}

	db, err := sqlx.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		slog.Error("configure database connection", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	discoveryRepository := repositories.NewDiscoveryRepository(db)
	discoveryService := discovery.NewService(discoveryRepository, discovery.NewHTTPFetcher(),
		discovery.NewJoobleFetcher(cfg.JoobleAPIKey, discoveryRepository))
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           httpapi.NewHandler(db, discoveryService),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      100 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		scheduler.RunDiscovery(ctx, discoveryService)
	}()
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("API listening", "address", cfg.Address)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("serve API", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("shut down API", "error", err)
			os.Exit(1)
		}
		stop()
		<-schedulerDone
	}
}
