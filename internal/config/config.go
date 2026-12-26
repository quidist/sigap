package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config holds runtime settings loaded from the environment.
type Config struct {
	DatabaseURL   string
	LLMProvider   string
	LLMModel      string
	LLMBaseURL    string
	LLMAPIKey     string
	FonnteToken   string
	TelegramToken string
	HTTPAddr      string
}

// Load reads .env if present (without overriding process env vars) and validates settings.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	return LoadFromEnv()
}

// LoadFromEnv reads and validates configuration from process environment variables.
func LoadFromEnv() (Config, error) {
	cfg := Config{
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		LLMProvider:   strings.TrimSpace(os.Getenv("LLM_PROVIDER")),
		LLMModel:      strings.TrimSpace(os.Getenv("LLM_MODEL")),
		LLMBaseURL:    strings.TrimSpace(os.Getenv("LLM_BASE_URL")),
		LLMAPIKey:     strings.TrimSpace(os.Getenv("LLM_API_KEY")),
		FonnteToken:   strings.TrimSpace(os.Getenv("FONNTE_TOKEN")),
		TelegramToken: strings.TrimSpace(os.Getenv("TELEGRAM_TOKEN")),
		HTTPAddr:      strings.TrimSpace(os.Getenv("HTTP_ADDR")),
	}

	if cfg.LLMProvider == "" {
		cfg.LLMProvider = "gemini"
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.LLMBaseURL == "" {
		return Config{}, errors.New("LLM_BASE_URL is required")
	}
	if cfg.LLMModel == "" {
		return Config{}, errors.New("LLM_MODEL is required")
	}
	return cfg, nil
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		val = trimMatchingQuotes(strings.TrimSpace(val))
		if err := os.Setenv(key, val); err != nil {
			return fmt.Errorf("setenv %s: %w", key, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", path, err)
	}
	return nil
}

func trimMatchingQuotes(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}
