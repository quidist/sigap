package filter

import "testing"

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantPass   bool
		wantReason string
	}{
		{
			name:       "standard Indonesian assignment with LMS deadline",
			input:      "Tugas Basis Data buat ERD sistem perpustakaan, kumpul di LMS 6 Nov 23.59",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "deadline revision announcement",
			input:      "Revisi, deadline ERD Basis Data diundur ke Senin",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "short reply updating schedule",
			input:      "Diundur ke hari Senin jam 23.59 ya",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "homework with colloquial Indonesian suffix",
			input:      "PR kalkulus no 1-5 dikumpulin jumat",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "group task with presentation and Drive",
			input:      "Tugas kelompok PBO: buat slide PPT & upload ke Drive sebelum Jumat",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "question that still contains submission cue",
			input:      "Tugas Basdat kumpul di LMS ya?",
			wantPass:   true,
			wantReason: ReasonMatched,
		},
		{
			name:       "empty message",
			input:      "   \n\t ",
			wantPass:   false,
			wantReason: ReasonTooShort,
		},
		{
			name:       "short acknowledgement",
			input:      "ok siap",
			wantPass:   false,
			wantReason: ReasonTooShort,
		},
		{
			name:       "casual lunch chatter with time",
			input:      "Besok makan bareng di kantin yuk jam 12",
			wantPass:   false,
			wantReason: ReasonNoTaskSignal,
		},
		{
			name:       "promo word must not match pr substring",
			input:      "Guys promo april gajian nih buruan cek",
			wantPass:   false,
			wantReason: ReasonNoTaskSignal,
		},
		{
			name:       "attendance reminder without task signal",
			input:      "Jangan lupa presensi hari ini di siakad",
			wantPass:   false,
			wantReason: ReasonNoTaskSignal,
		},
		{
			name:       "short student question asking if there is homework",
			input:      "ada tugas ga?",
			wantPass:   false,
			wantReason: ReasonShortQuestion,
		},
		{
			name:       "short student question asking about quiz",
			input:      "besok ada kuis?",
			wantPass:   false,
			wantReason: ReasonShortQuestion,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.input)
			if got.Pass != tc.wantPass || got.Reason != tc.wantReason {
				t.Fatalf("Evaluate(%q) = %+v, want Pass=%v Reason=%q", tc.input, got, tc.wantPass, tc.wantReason)
			}
		})
	}
}
