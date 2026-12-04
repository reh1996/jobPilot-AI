package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJoobleKeyFileRequiresOwnerOnlyPermissions(t *testing.T) {
	t.Setenv("JOOBLE_API_KEY", "")
	path := filepath.Join(t.TempDir(), "jooble-key")
	t.Setenv("JOOBLE_API_KEY_FILE", path)
	if err := os.WriteFile(path, []byte("synthetic-private-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.JoobleAPIKey != "synthetic-private-key" {
		t.Fatalf("owner-only key load failed: %v", err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("accepted a key file readable by other users")
	}
}

func TestJoobleConfigErrorsDoNotRevealKey(t *testing.T) {
	t.Setenv("JOOBLE_API_KEY_FILE", "")
	key := "synthetic/private/key"
	t.Setenv("JOOBLE_API_KEY", key)
	if _, err := Load(); err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("unsafe key validation=%v", err)
	}
	t.Setenv("JOOBLE_API_KEY_FILE", "not-read")
	if _, err := Load(); err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("unsafe conflicting settings=%v", err)
	}
}
