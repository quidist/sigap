package extraction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// ConfidenceThreshold is the minimum extraction confidence before flagging a task for user confirmation.
	ConfidenceThreshold = 0.75

	TypeIndividual = "individual"
	TypeGroup      = "group"
)

// Fixed +07:00 zone avoids dependence on host tzdata in minimal containers.
var wibZone = time.FixedZone("WIB", 7*60*60)

// Extractor converts a raw class group message into structured task data.
type Extractor interface {
	Extract(ctx context.Context, message string) (*Task, error)
}

// Task holds the structured assignment metadata extracted from a chat message.
type Task struct {
	IsTask            bool       `json:"is_task"`
	Title             string     `json:"title"`
	Course            string     `json:"course"`
	Deadline          *time.Time `json:"deadline,omitempty"`
	Type              string     `json:"type"`
	Submission        string     `json:"submission"`
	Confidence        float64    `json:"confidence"`
	NeedsConfirmation bool       `json:"needs_confirmation"`
}

// Config configures the dynamic AI extractor from environment settings.
// Provider, BaseURL, and Model are required; HTTPClient and Now default safely when nil.
type Config struct {
	Provider   string
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
	Now        func() time.Time
}

// NewExtractor constructs an Extractor configured from Config.
func NewExtractor(cfg Config) (Extractor, error) {
	return NewAIExtractor(cfg)
}

type rawExtraction struct {
	IsTask     bool    `json:"is_task"`
	Title      string  `json:"title"`
	Course     string  `json:"course"`
	Deadline   string  `json:"deadline"`
	Type       string  `json:"type"`
	Submission string  `json:"submission"`
	Confidence float64 `json:"confidence"`
}

func buildPrompt(now time.Time, message string) string {
	ref := now.In(wibZone).Format(time.RFC3339)
	return fmt.Sprintf(`Kamu adalah asisten yang mengekstrak informasi tugas kuliah dari chat grup kelas bahasa Indonesia.
Waktu referensi saat ini (WIB): %s

Kembalikan HANYA objek JSON valid tanpa markdown dengan skema berikut:
{
  "is_task": boolean,
  "title": string,
  "course": string,
  "deadline": string (RFC3339 dengan offset +07:00, atau "" jika tidak jelas),
  "type": "individual" | "group",
  "submission": string (misal "LMS", "GCR", "Email", atau ""),
  "confidence": number (0.0 sampai 1.0)
}

Aturan:
- Jika pesan bukan pengumuman/revisi tugas kuliah, isi "is_task": false dan "title": "".
- Jangan mengarang deadline; jika waktu tidak disebutkan, kosongkan "deadline" dan turunkan "confidence".
- Jika ada jam tanpa tanggal atau tanggal relatif ("besok", "Senin"), hitung dari waktu referensi WIB.

Pesan:
%s`, ref, message)
}

func parseAndValidate(rawJSON string) (*Task, error) {
	cleaned := stripCodeFence(rawJSON)
	var raw rawExtraction
	if err := json.Unmarshal([]byte(cleaned), &raw); err != nil {
		return nil, fmt.Errorf("decode extraction json: %w", err)
	}

	task := &Task{
		IsTask:     raw.IsTask,
		Title:      strings.TrimSpace(raw.Title),
		Course:     strings.TrimSpace(raw.Course),
		Type:       normalizeType(raw.Type),
		Submission: strings.TrimSpace(raw.Submission),
		Confidence: clampConfidence(raw.Confidence),
	}

	if !task.IsTask {
		return task, nil
	}
	if task.Title == "" {
		return nil, errors.New("extracted task has empty title")
	}

	if dl, ok := parseDeadline(raw.Deadline); ok {
		task.Deadline = dl
	}
	task.NeedsConfirmation = task.Confidence < ConfidenceThreshold || task.Deadline == nil
	return task, nil
}

func stripCodeFence(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	if idx := strings.IndexByte(trimmed, '\n'); idx != -1 {
		trimmed = trimmed[idx+1:]
	} else {
		trimmed = strings.TrimPrefix(trimmed, "```")
	}
	trimmed = strings.TrimSuffix(strings.TrimSpace(trimmed), "```")
	return strings.TrimSpace(trimmed)
}

func normalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TypeGroup, "kelompok":
		return TypeGroup
	default:
		return TypeIndividual
	}
}

func clampConfidence(c float64) float64 {
	if c < 0 {
		return 0
	}
	if c > 1 {
		return 1
	}
	return c
}

func parseDeadline(raw string) (*time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "null") {
		return nil, false
	}

	if t, err := time.Parse(time.RFC3339, s); err == nil {
		inWIB := t.In(wibZone)
		return &inWIB, true
	}

	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, wibZone); err == nil {
			return &t, true
		}
	}

	if t, err := time.ParseInLocation("2006-01-02", s, wibZone); err == nil {
		eod := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 0, 0, wibZone)
		return &eod, true
	}

	return nil, false
}
