package filter

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// ReasonMatched indicates the message passed rule-based noise filtering.
	ReasonMatched = "matched"
	// ReasonTooShort indicates the normalized message is empty or below the minimum length.
	ReasonTooShort = "too_short"
	// ReasonShortQuestion indicates a brief question lacking deadline, submission, or revision cues.
	ReasonShortQuestion = "short_question"
	// ReasonNoTaskSignal indicates no task, deadline, submission, or revision keywords were found.
	ReasonNoTaskSignal = "no_task_signal"

	minRunes       = 10
	maxShortQRunes = 50
)

// Result holds the filter decision and the rule reason for logging or metrics.
type Result struct {
	Pass   bool
	Reason string
}

var taskKeywords = toSet([]string{
	"tugas", "tugasnya", "pr", "kuis", "quiz", "uts", "uas",
	"tubes", "tucil", "praktikum", "laporan", "laporannya",
	"makalah", "resume", "presentasi", "proyek", "project",
	"proposal", "soal", "latihan", "modul", "assignment",
	"exam", "paper", "erd", "ppt", "slide",
})

var actionKeywords = toSet([]string{
	"deadline", "deadlinenya", "dl", "tenggat", "due",
	"kumpul", "kumpulin", "dikumpul", "dikumpulin", "dikumpulkan",
	"ngumpul", "ngumpulin", "pengumpulan", "submit", "submission",
	"upload", "unggah", "diunggah",
	"diundur", "undur", "ngundur", "perpanjang", "diperpanjang", "dimajukan",
	"revisi", "direvisi",
	"maksimal", "maks", "lambat",
	"lms", "elearning", "e-learning", "classroom", "gcr", "gform", "drive",
})

// Evaluate checks whether raw chat text looks relevant enough to send to LLM extraction.
func Evaluate(text string) Result {
	normalized := normalizeSpace(text)
	runeCount := utf8.RuneCountInString(normalized)
	if runeCount < minRunes {
		return Result{Pass: false, Reason: ReasonTooShort}
	}

	tokens := tokenize(normalized)
	hasTask := containsAny(tokens, taskKeywords)
	hasAction := containsAny(tokens, actionKeywords)

	if !hasTask && !hasAction {
		return Result{Pass: false, Reason: ReasonNoTaskSignal}
	}

	// Short student questions ("ada tugas ga?") waste LLM calls when they carry no schedule/submission cues.
	if strings.HasSuffix(normalized, "?") && runeCount < maxShortQRunes && !hasAction {
		return Result{Pass: false, Reason: ReasonShortQuestion}
	}

	return Result{Pass: true, Reason: ReasonMatched}
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-'
	})
}

func containsAny(tokens []string, set map[string]struct{}) bool {
	for _, tok := range tokens {
		if _, ok := set[tok]; ok {
			return true
		}
	}
	return false
}

func toSet(words []string) map[string]struct{} {
	set := make(map[string]struct{}, len(words))
	for _, w := range words {
		set[w] = struct{}{}
	}
	return set
}
