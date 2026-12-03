package config

import (
	"errors"
	"os"
)

type Config struct {
	Address     string
	DatabaseURL string
}

func Load() (Config, error) {
	cfg := Config{
		Address:     valueOrDefault("API_ADDR", "127.0.0.1:8080"),
		DatabaseURL: valueOrDefault("DATABASE_URL", "postgres://jobpilot:jobpilot@127.0.0.1:5432/jobpilot?sslmode=disable"),
	}
	if cfg.Address == "" || cfg.DatabaseURL == "" {
		return Config{}, errors.New("API_ADDR and DATABASE_URL must not be empty")
	}
	return cfg, nil
}

func valueOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
