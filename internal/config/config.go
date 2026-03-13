package config

import "os"

type Config struct {
	Port        string
	DBPath      string
	AppCurrency string
	AppEnv      string
}

func Load() Config {
	return Config{
		Port:        envOrDefault("PORT", "8080"),
		DBPath:      envOrDefault("DB_PATH", "data/expense-tracker.db"),
		AppCurrency: envOrDefault("APP_CURRENCY", "USD"),
		AppEnv:      envOrDefault("APP_ENV", "development"),
	}
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
