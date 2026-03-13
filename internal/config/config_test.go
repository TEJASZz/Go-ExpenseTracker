package config

import (
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DB_PATH", "")
	t.Setenv("APP_CURRENCY", "")
	t.Setenv("APP_ENV", "")

	cfg := Load()

	if cfg.Port != "8080" {
		t.Fatalf("expected default port 8080, got %q", cfg.Port)
	}

	if cfg.DBPath != "data/expense-tracker.db" {
		t.Fatalf("expected default DB path, got %q", cfg.DBPath)
	}

	if cfg.AppCurrency != "USD" {
		t.Fatalf("expected default currency USD, got %q", cfg.AppCurrency)
	}

	if cfg.AppEnv != "development" {
		t.Fatalf("expected default env development, got %q", cfg.AppEnv)
	}
}

func TestLoadUsesEnvironmentOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("DB_PATH", "tmp/app.db")
	t.Setenv("APP_CURRENCY", "INR")
	t.Setenv("APP_ENV", "test")

	cfg := Load()

	if cfg.Port != "9090" || cfg.DBPath != "tmp/app.db" || cfg.AppCurrency != "INR" || cfg.AppEnv != "test" {
		t.Fatalf("expected env overrides to be used, got %+v", cfg)
	}
}
