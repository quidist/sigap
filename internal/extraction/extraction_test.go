package extraction

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestParseAndValidate(t *testing.T) {
	t.Run("valid task with markdown code fence", func(t *testing.T) {
		raw := "```json\n" + `{
			"is_task": true,
			"title": "Membuat ERD sistem perpustakaan",
			"course": "Basis Data",
			"deadline": "2026-11-06T23:59:00+07:00",
			"type": "kelompok",
			"submission": "LMS",
			"confidence": 0.94
		}` + "\n```"

		got, err := parseAndValidate(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.IsTask || got.NeedsConfirmation {
			t.Fatalf("expected confident task without confirmation, got %+v", got)
		}
		if got.Type != TypeGroup {
			t.Fatalf("expected normalized type %q, got %q", TypeGroup, got.Type)
		}
		if got.Deadline == nil || got.Deadline.Format(time.RFC3339) != "2026-11-06T23:59:00+07:00" {
			t.Fatalf("unexpected deadline: %v", got.Deadline)
		}
	})

	t.Run("missing deadline flags needs_confirmation", func(t *testing.T) {
		raw := `{"is_task":true,"title":"Resume jurnal","course":"RPL","deadline":"","type":"individual","submission":"","confidence":0.9}`
		got, err := parseAndValidate(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.NeedsConfirmation || got.Deadline != nil {
			t.Fatalf("expected NeedsConfirmation=true and nil deadline, got %+v", got)
		}
	})

	t.Run("low confidence flags needs_confirmation", func(t *testing.T) {
		raw := `{"is_task":true,"title":"Quiz dadakan","course":"AI","deadline":"2026-11-06T10:00:00+07:00","type":"unknown","submission":"GCR","confidence":0.55}`
		got, err := parseAndValidate(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.NeedsConfirmation {
			t.Fatalf("expected NeedsConfirmation=true, got %+v", got)
		}
		if got.Type != TypeIndividual {
			t.Fatalf("expected default type %q, got %q", TypeIndividual, got.Type)
		}
	})

	t.Run("non-task message passes cleanly", func(t *testing.T) {
		raw := `{"is_task":false,"title":"","course":"","deadline":"","type":"","submission":"","confidence":0.95}`
		got, err := parseAndValidate(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.IsTask {
			t.Fatalf("expected IsTask=false, got %+v", got)
		}
	})

	t.Run("task with empty title returns error", func(t *testing.T) {
		raw := `{"is_task":true,"title":"   ","confidence":0.9}`
		if _, err := parseAndValidate(raw); err == nil {
			t.Fatal("expected error for empty task title")
		}
	})
}

func TestAIExtractorExtract(t *testing.T) {
	t.Run("gemini provider", func(t *testing.T) {
		var seenAPIKey string
		var seenPath string
		var seenPrompt string

		ext, err := NewAIExtractor(Config{
			Provider: "gemini",
			APIKey:   "test-secret-key",
			BaseURL:  "https://mock.gemini.local",
			Model:    "gemini-test-model",
			Now: func() time.Time {
				return time.Date(2026, 11, 1, 8, 0, 0, 0, wibZone)
			},
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					seenAPIKey = r.Header.Get("x-goog-api-key")
					seenPath = r.URL.Path

					var req geminiRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Fatalf("decode request: %v", err)
					}
					if req.GenerationConfig.ResponseMimeType != "application/json" {
						t.Fatalf("expected json responseMimeType, got %q", req.GenerationConfig.ResponseMimeType)
					}
					seenPrompt = req.Contents[0].Parts[0].Text

					return jsonResponse(http.StatusOK, `{
						"candidates": [{
							"content": {
								"parts": [{
									"text": "{\"is_task\":true,\"title\":\"Membuat ERD sistem perpustakaan\",\"course\":\"Basis Data\",\"deadline\":\"2026-11-06T23:59:00+07:00\",\"type\":\"individual\",\"submission\":\"LMS\",\"confidence\":0.94}"
								}]
							}
						}]
					}`), nil
				}),
			},
		})
		if err != nil {
			t.Fatalf("NewAIExtractor: %v", err)
		}

		got, err := ext.Extract(context.Background(), "Tugas Basis Data buat ERD, kumpul LMS 6 Nov 23.59")
		if err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if seenAPIKey != "test-secret-key" {
			t.Fatalf("expected x-goog-api-key header, got %q", seenAPIKey)
		}
		if seenPath != "/v1beta/models/gemini-test-model:generateContent" {
			t.Fatalf("unexpected endpoint path %q", seenPath)
		}
		if !strings.Contains(seenPrompt, "2026-11-01T08:00:00+07:00") {
			t.Fatalf("expected reference timestamp in prompt, got %q", seenPrompt)
		}
		if got.Title != "Membuat ERD sistem perpustakaan" || got.Course != "Basis Data" || got.Confidence != 0.94 {
			t.Fatalf("unexpected task result: %+v", got)
		}
	})

	t.Run("groq openai-compatible provider with bearer auth", func(t *testing.T) {
		var seenAuth string
		var seenPath string
		var seenModel string

		ext, err := NewAIExtractor(Config{
			Provider: "groq",
			APIKey:   "groq-secret",
			BaseURL:  "https://api.groq.com/openai/v1/",
			Model:    "llama-3.3-70b-versatile",
			Now: func() time.Time {
				return time.Date(2026, 11, 1, 8, 0, 0, 0, wibZone)
			},
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					seenAuth = r.Header.Get("Authorization")
					seenPath = r.URL.Path

					var req openAIChatRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Fatalf("decode request: %v", err)
					}
					seenModel = req.Model
					if req.ResponseFormat.Type != "json_object" {
						t.Fatalf("expected json_object format, got %q", req.ResponseFormat.Type)
					}

					return jsonResponse(http.StatusOK, `{
						"choices": [{
							"message": {
								"role": "assistant",
								"content": "{\"is_task\":true,\"title\":\"Presentasi PBO\",\"course\":\"PBO\",\"deadline\":\"2026-11-05T13:00:00+07:00\",\"type\":\"group\",\"submission\":\"GCR\",\"confidence\":0.91}"
							}
						}]
					}`), nil
				}),
			},
		})
		if err != nil {
			t.Fatalf("NewAIExtractor: %v", err)
		}

		got, err := ext.Extract(context.Background(), "Presentasi PBO kelompok kumpul GCR 5 Nov jam 13.00")
		if err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if seenAuth != "Bearer groq-secret" {
			t.Fatalf("expected Bearer auth header, got %q", seenAuth)
		}
		if seenPath != "/openai/v1/chat/completions" {
			t.Fatalf("unexpected path %q", seenPath)
		}
		if seenModel != "llama-3.3-70b-versatile" {
			t.Fatalf("unexpected model %q", seenModel)
		}
		if got.Title != "Presentasi PBO" || got.Type != TypeGroup {
			t.Fatalf("unexpected task result: %+v", got)
		}
	})

	t.Run("self-hosted ollama without api key omits auth header", func(t *testing.T) {
		var hasAuthHeader bool

		ext, err := NewAIExtractor(Config{
			Provider: "ollama",
			BaseURL:  "http://localhost:11434/v1",
			Model:    "qwen2.5:7b",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					_, hasAuthHeader = r.Header["Authorization"]
					return jsonResponse(http.StatusOK, `{
						"choices": [{
							"message": {
								"role": "assistant",
								"content": "{\"is_task\":false,\"title\":\"\",\"confidence\":0.9}"
							}
						}]
					}`), nil
				}),
			},
		})
		if err != nil {
			t.Fatalf("NewAIExtractor: %v", err)
		}

		got, err := ext.Extract(context.Background(), "Info jadwal kuliah")
		if err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if hasAuthHeader {
			t.Fatal("expected Authorization header to be omitted when APIKey is empty")
		}
		if got.IsTask {
			t.Fatalf("expected IsTask=false, got %+v", got)
		}
	})

	t.Run("api error propagates status without leaking key", func(t *testing.T) {
		ext, err := NewAIExtractor(Config{
			Provider: "gemini",
			APIKey:   "secret-123",
			BaseURL:  "https://mock.gemini.local",
			Model:    "gemini-test-model",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusTooManyRequests, "quota exceeded"), nil
				}),
			},
		})
		if err != nil {
			t.Fatalf("NewAIExtractor: %v", err)
		}

		_, err = ext.Extract(context.Background(), "Tugas PBO besok")
		if err == nil {
			t.Fatal("expected error on 429 response")
		}
		if strings.Contains(err.Error(), "secret-123") {
			t.Fatalf("error leaked api key: %v", err)
		}
	})
}

func TestNewExtractor(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "missing provider",
			cfg:     Config{BaseURL: "https://mock.local", Model: "m"},
			wantErr: true,
		},
		{
			name:    "gemini missing api key",
			cfg:     Config{Provider: "gemini", BaseURL: "https://mock.local", Model: "m"},
			wantErr: true,
		},
		{
			name:    "missing base url",
			cfg:     Config{Provider: "gemini", APIKey: "k", Model: "m"},
			wantErr: true,
		},
		{
			name:    "missing model",
			cfg:     Config{Provider: "gemini", APIKey: "k", BaseURL: "https://mock.local"},
			wantErr: true,
		},
		{
			name:    "groq missing api key",
			cfg:     Config{Provider: "groq", BaseURL: "https://api.groq.com/openai/v1", Model: "llama"},
			wantErr: true,
		},
		{
			name:    "openai missing api key",
			cfg:     Config{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini"},
			wantErr: true,
		},
		{
			name: "valid gemini",
			cfg:  Config{Provider: "gemini", APIKey: "k", BaseURL: "https://mock.local", Model: "m"},
		},
		{
			name: "valid groq",
			cfg:  Config{Provider: "groq", APIKey: "k", BaseURL: "https://api.groq.com/openai/v1", Model: "llama"},
		},
		{
			name: "valid ollama without key",
			cfg:  Config{Provider: "ollama", BaseURL: "http://localhost:11434/v1", Model: "qwen2.5:7b"},
		},
		{
			name: "valid custom self-hosted provider",
			cfg:  Config{Provider: "openrouter", APIKey: "k", BaseURL: "https://openrouter.ai/api/v1", Model: "model-x"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ext, err := NewExtractor(tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %+v", tc.cfg)
				}
				return
			}
			if err != nil || ext == nil {
				t.Fatalf("expected valid extractor, got ext=%v err=%v", ext, err)
			}
		})
	}
}
