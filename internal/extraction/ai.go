package extraction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout = 15 * time.Second
	maxErrorBodyBytes  = 4096
)

// AIExtractor extracts tasks using either Gemini or any OpenAI-compatible provider (Groq, OpenAI, Ollama, custom).
type AIExtractor struct {
	provider   string
	baseURL    string
	model      string
	apiKey     string
	httpClient *http.Client
	now        func() time.Time
}

// NewAIExtractor validates provider settings from Config and returns an immutable AIExtractor.
func NewAIExtractor(cfg Config) (*AIExtractor, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		return nil, errors.New("llm provider is required")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%s base url is required", provider)
	}

	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, fmt.Errorf("%s model is required", provider)
	}

	key := strings.TrimSpace(cfg.APIKey)
	if requiresAPIKey(provider) && key == "" {
		return nil, fmt.Errorf("%s api key is required", provider)
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &AIExtractor{
		provider:   provider,
		baseURL:    baseURL,
		model:      model,
		apiKey:     key,
		httpClient: client,
		now:        nowFn,
	}, nil
}

func requiresAPIKey(provider string) bool {
	switch provider {
	case "gemini", "groq", "openai":
		return true
	default:
		return false
	}
}

// Extract sends the group message to the configured AI provider and validates the extracted JSON.
func (e *AIExtractor) Extract(ctx context.Context, message string) (*Task, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return nil, errors.New("message is empty")
	}

	prompt := buildPrompt(e.now(), msg)

	var (
		rawText string
		err     error
	)
	if e.provider == "gemini" {
		rawText, err = e.extractGemini(ctx, prompt)
	} else {
		rawText, err = e.extractOpenAICompat(ctx, prompt)
	}
	if err != nil {
		return nil, err
	}

	return parseAndValidate(rawText)
}

type geminiRequest struct {
	Contents         []geminiContent        `json:"contents"`
	GenerationConfig geminiGenerationConfig `json:"generationConfig"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenerationConfig struct {
	Temperature      float64 `json:"temperature"`
	ResponseMimeType string  `json:"responseMimeType"`
}

type geminiResponse struct {
	Candidates []struct {
		Content geminiContent `json:"content"`
	} `json:"candidates"`
}

func (e *AIExtractor) extractGemini(ctx context.Context, prompt string) (string, error) {
	reqBody := geminiRequest{
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: prompt}}},
		},
		GenerationConfig: geminiGenerationConfig{
			Temperature:      0.1,
			ResponseMimeType: "application/json",
		},
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", e.baseURL, e.model)
	headers := map[string]string{"x-goog-api-key": e.apiKey}

	decoded, err := postJSON[geminiRequest, geminiResponse](ctx, e.httpClient, endpoint, headers, reqBody, e.provider)
	if err != nil {
		return "", err
	}
	if len(decoded.Candidates) == 0 || len(decoded.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("gemini response contained no candidate text")
	}
	return decoded.Candidates[0].Content.Parts[0].Text, nil
}

type openAIChatRequest struct {
	Model          string              `json:"model"`
	Temperature    float64             `json:"temperature"`
	ResponseFormat openAIRespFormat    `json:"response_format"`
	Messages       []openAIChatMessage `json:"messages"`
}

type openAIRespFormat struct {
	Type string `json:"type"`
}

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message openAIChatMessage `json:"message"`
	} `json:"choices"`
}

func (e *AIExtractor) extractOpenAICompat(ctx context.Context, prompt string) (string, error) {
	reqBody := openAIChatRequest{
		Model:          e.model,
		Temperature:    0.1,
		ResponseFormat: openAIRespFormat{Type: "json_object"},
		Messages: []openAIChatMessage{
			{Role: "user", Content: prompt},
		},
	}

	endpoint := e.baseURL + "/chat/completions"
	var headers map[string]string
	if e.apiKey != "" {
		headers = map[string]string{"Authorization": "Bearer " + e.apiKey}
	}

	decoded, err := postJSON[openAIChatRequest, openAIChatResponse](ctx, e.httpClient, endpoint, headers, reqBody, e.provider)
	if err != nil {
		return "", err
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("%s response contained no choice content", e.provider)
	}
	return decoded.Choices[0].Message.Content, nil
}

func postJSON[Req, Resp any](
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers map[string]string,
	body Req,
	provider string,
) (Resp, error) {
	var zero Resp

	payload, err := json.Marshal(body)
	if err != nil {
		return zero, fmt.Errorf("marshal %s request: %w", provider, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return zero, fmt.Errorf("create %s request: %w", provider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return zero, fmt.Errorf("call %s api: %w", provider, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return zero, fmt.Errorf("%s api status %d: %s", provider, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var decoded Resp
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return zero, fmt.Errorf("decode %s response: %w", provider, err)
	}
	return decoded, nil
}
