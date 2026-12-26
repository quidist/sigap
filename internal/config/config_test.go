package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromEnvRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("LLM_BASE_URL", "https://example.invalid")
	t.Setenv("LLM_MODEL", "model-x")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
	}
}

func TestLoadFromEnvRequiresLLMBaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/sigap")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_MODEL", "model-x")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("expected error when LLM_BASE_URL is empty")
	}
}

func TestLoadFromEnvRequiresLLMModel(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/sigap")
	t.Setenv("LLM_BASE_URL", "https://example.invalid")
	t.Setenv("LLM_MODEL", "")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("expected error when LLM_MODEL is empty")
	}
}

func TestLoadFromEnvDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/sigap")
	t.Setenv("LLM_PROVIDER", "")
	t.Setenv("LLM_MODEL", " gemini-2.5-flash-lite ")
	t.Setenv("LLM_BASE_URL", "https://example.invalid")
	t.Setenv("HTTP_ADDR", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.LLMProvider != "gemini" {
		t.Fatalf("expected default LLMProvider gemini, got %q", cfg.LLMProvider)
	}
	if cfg.LLMModel != "gemini-2.5-flash-lite" {
		t.Fatalf("expected trimmed LLMModel, got %q", cfg.LLMModel)
	}
	if cfg.LLMBaseURL != "https://example.invalid" {
		t.Fatalf("expected LLMBaseURL, got %q", cfg.LLMBaseURL)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("expected default HTTPAddr :8080, got %q", cfg.HTTPAddr)
	}
}

func TestLoadDotEnvRespectsExistingEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "# comment\nDATABASE_URL=\"postgres://fromfile:5432/sigap\"\nLLM_PROVIDER='groq'\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp .env: %v", err)
	}

	t.Setenv("DATABASE_URL", "postgres://fromenv:5432/sigap")
	t.Setenv("LLM_PROVIDER", "")
	if err := os.Unsetenv("LLM_PROVIDER"); err != nil {
		t.Fatalf("unset LLM_PROVIDER: %v", err)
	}

	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv: %v", err)
	}

	if got := os.Getenv("DATABASE_URL"); got != "postgres://fromenv:5432/sigap" {
		t.Fatalf("expected existing env to win, got %q", got)
	}
	if got := os.Getenv("LLM_PROVIDER"); got != "groq" {
		t.Fatalf("expected quotes stripped from .env value, got %q", got)
	}
}
