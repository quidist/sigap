# Sigap

**Asisten AI yang mengekstrak tugas kuliah dari chat grup kelas secara otomatis.**

Sigap memantau grup Telegram kelas kamu, mengekstrak info tugas dari pesan, memberi skor prioritas, dan mengirim pengingat sebelum deadline — tanpa kamu perlu melakukan apa pun.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/status-dalam%20pengembangan-orange)]()
[![Go](https://img.shields.io/badge/go-1.23+-00ADD8?logo=go)](https://golang.org)

---

## Cara Kerja

```
Pesan grup → Filter noise → Ekstraksi LLM → Dedup/merge → Skor prioritas → Pengingat
```

1. **Ingestion** — Bot Telegram menerima pesan dari grup kelas.
2. **Filter noise** — Filter berbasis aturan membuang obrolan biasa sebelum menyentuh LLM (hemat biaya).
3. **Ekstraksi** — LLM mengubah teks natural menjadi data tugas terstruktur (judul, mata kuliah, deadline, tipe, link pengumpulan).
4. **Dedup & merge** — "Deadline diundur ke Senin" memperbarui tugas yang sudah ada, bukan membuat tugas baru.
5. **Scoring** — Setiap tugas mendapat skor prioritas deterministik (urgensi + bobot + estimasi effort).
6. **Notifikasi** — Pengingat berjenjang dikirim via Telegram sebelum deadline.

---

## Tech Stack

| Layer | Teknologi |
|---|---|
| Backend | Go |
| Database | PostgreSQL |
| Queue / Scheduler | [River](https://riverqueue.com/) (berbasis Postgres) |
| Bot | Telegram Bot API |
| Frontend | Next.js, Tailwind CSS, shadcn/ui |
| LLM | Interface provider-agnostic — default Groq/Gemini Flash, bisa diganti Ollama |
| Deployment | Docker Compose |

---

## Struktur Proyek

```
sigap/
├── internal/
│   ├── ingestion/      # Bot Telegram, penerima pesan
│   ├── filter/         # Filter noise berbasis aturan
│   ├── extraction/     # Interface LLM provider + implementasi
│   ├── tasks/          # Model tugas, penyimpanan, logika dedup
│   ├── scoring/        # Skor prioritas (deterministik)
│   └── notification/   # Penjadwalan dan pengiriman pengingat
├── web/                # Frontend Next.js (dashboard)
├── cmd/
│   └── sigap/          # Entrypoint utama
├── docker-compose.yml
├── .env.example
└── README.md
```

---

## Interface LLM Provider

Sigap mengabstraksi LLM di balik satu interface. Kontributor bisa menambahkan provider baru dengan mengimplementasikannya:

```go
type Extractor interface {
    Extract(ctx context.Context, message string) (*Task, error)
}
```

Implementasi bawaan (direncanakan):
- `GroqExtractor` — default untuk demo yang di-host
- `GeminiExtractor`
- `OllamaExtractor` — untuk yang self-host

---

## Bentuk Data Tugas

```json
{
  "title": "Membuat ERD sistem perpustakaan",
  "course": "Basis Data",
  "deadline": "2026-11-06T23:59:00+07:00",
  "type": "individual",
  "submission": "LMS",
  "confidence": 0.94
}
```

Ekstraksi dengan confidence rendah ditandai `needs_confirmation` sebelum masuk daftar utama.

---

## Skor Prioritas

Scoring bersifat deterministik — LLM hanya memberi sinyal input, bukan skor akhir:

```
skor = urgensi(sisa_waktu) + bobot_tugas + estimasi_effort + penalti_tipe(kelompok)
```

Ini membuat scoring mudah ditelusuri dan konsisten.

---

## Roadmap

- [ ] **Fase 1** — Bot Telegram + filter noise + ekstraksi LLM + penyimpanan Postgres
- [ ] **Fase 2** — Sistem pengingat via River queue
- [ ] **Fase 3** — Dashboard web (Next.js)
- [ ] **Fase 4** — Dedup/merge, confidence flagging, riwayat perubahan
- [ ] **Fase 5** — Jalur WhatsApp (forward pesan / import ekspor chat)

---

## Menjalankan Secara Lokal

> Prasyarat: Go 1.23+, Docker, token bot Telegram, dan API key LLM (atau Ollama berjalan secara lokal).

```bash
git clone https://github.com/quidist/sigap.git
cd sigap
cp .env.example .env
# isi TELEGRAM_TOKEN dan variabel LLM_*
docker compose up -d
go run ./cmd/sigap
```

---

## Kontribusi

Proyek masih tahap awal. Semua kontribusi disambut — dari perbaikan typo sampai implementasi modul penuh.

**Issue yang cocok untuk pemula:**
- Aturan filter noise (daftar keyword, heuristik panjang pesan)
- Implementasi `OllamaExtractor`
- Desain schema tugas
- Skeleton dashboard frontend

**Sebelum membuka PR:**
1. Buka issue dulu untuk perubahan yang tidak trivial.
2. Satu PR untuk satu concern.
3. Jangan tambah dependency baru tanpa diskusi.

---

## Privasi

Sigap memproses pesan grup yang berisi pesan orang lain. Privasi adalah prinsip utama:

- Yang disimpan hanya data hasil ekstraksi tugas, bukan riwayat pesan mentah.
- Pesan mentah dihapus setelah diproses.
- Pengguna diberi tahu data apa yang dikirim ke provider LLM.
- Tidak ada kredensial atau API key yang masuk ke repositori.

---

## Lisensi

[MIT](LICENSE) © 2026 quidist
