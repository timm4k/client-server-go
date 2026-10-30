package config

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", "private@password:with/symbols")
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	t.Setenv("PORT", "8080")
	t.Setenv("DB_PORT", "5434")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_SSLMODE", "disable")
	t.Setenv("JWT_TTL", "24h")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := dsn.User.Password()
	if password != "private@password:with/symbols" || cfg.JWTTTL != 24*time.Hour || cfg.Address != "127.0.0.1:8080" {
		t.Fatal("Configuration was not preserved")
	}
	if dsn.Query().Get("connect_timeout") != "5" {
		t.Fatal("Database connection timeout was not configured")
	}
	for _, tc := range []struct{ key, value string }{{"PORT", "0"}, {"DB_PORT", "invalid"}, {"JWT_SECRET", "short"}, {"JWT_TTL", "0s"}, {"DB_SSLMODE", "unknown"}, {"POSTGRES_PASSWORD", ""}} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("Invalid configuration was accepted")
			}
		})
	}
	t.Run("database placeholder", func(t *testing.T) {
		t.Setenv("POSTGRES_PASSWORD", "replace-with-your-local-database-password")
		if _, err := Load(); err == nil {
			t.Fatal("Database password placeholder was accepted")
		}
	})
}
