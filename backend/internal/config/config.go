package config

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	Address      string
	DatabaseURL  string
	JoobleAPIKey string
}

func Load() (Config, error) {
	cfg := Config{
		Address:     valueOrDefault("API_ADDR", "127.0.0.1:8080"),
		DatabaseURL: valueOrDefault("DATABASE_URL", "postgres://jobpilot:jobpilot@127.0.0.1:5432/jobpilot?sslmode=disable"),
	}
	if cfg.Address == "" || cfg.DatabaseURL == "" {
		return Config{}, errors.New("API_ADDR and DATABASE_URL must not be empty")
	}
	cfg.JoobleAPIKey = strings.TrimSpace(os.Getenv("JOOBLE_API_KEY"))
	if path := os.Getenv("JOOBLE_API_KEY_FILE"); path != "" {
		if cfg.JoobleAPIKey != "" {
			return Config{}, errors.New("configure JOOBLE_API_KEY or JOOBLE_API_KEY_FILE, not both")
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 1024 {
			return Config{}, errors.New("JOOBLE_API_KEY_FILE must be a regular file of at most 1024 bytes, readable only by its owner")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, errors.New("cannot read JOOBLE_API_KEY_FILE")
		}
		cfg.JoobleAPIKey = strings.TrimSpace(string(data))
		if cfg.JoobleAPIKey == "" {
			return Config{}, errors.New("JOOBLE_API_KEY_FILE is empty")
		}
	}
	if strings.ContainsAny(cfg.JoobleAPIKey, "/?#\\ \t\r\n") || len(cfg.JoobleAPIKey) > 512 {
		return Config{}, errors.New("Jooble API key contains unsupported characters or exceeds the length limit")
	}
	return cfg, nil
}

func valueOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
