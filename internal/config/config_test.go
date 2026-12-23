package config

import "testing"

func TestLoadPortAndProductionSecret(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://localhost/example")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("PORT", "9167")
	t.Setenv("HTTP_PORT", "8080")
	t.Setenv("ENABLE_DOCS", "true")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(true); err == nil {
		t.Fatal("production API accepted missing signing secret")
	}
	t.Setenv("JWT_SECRET", "example-signing-secret-for-unit-test")
	cfg, err := Load(true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9167 || cfg.Docs {
		t.Fatalf("incorrect platform port or docs setting: %d %t", cfg.Port, cfg.Docs)
	}
}
