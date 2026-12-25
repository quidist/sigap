# Sigap

**Asisten AI yang mengekstrak tugas kuliah dari chat grup kelas secara otomatis.**

Sigap memantau grup WhatsApp dan Telegram kelas kamu, mengekstrak info tugas dari pesan, memberi skor prioritas, mengirim pengingat sebelum deadline, dan menyinkronkan tugas ke Google Tasks/Calendar — tanpa kamu perlu mencatat manual.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/status-dalam%20pengembangan-orange)]()
[![Go](https://img.shields.io/badge/go-1.27+-00ADD8?logo=go)](https://golang.org)

---

## Cara Kerja

```
Grup WA (Fonnte) / Telegram
        │
        ▼
  IncomingMessage ──► Filter noise ──► Ekstraksi LLM ──► Dedup/merge ──► PostgreSQL (Source of Truth)
                                                                                │
                                                       ┌────────────────────────┼────────────────────────┐
                                                       ▼                        ▼                        ▼
                                                Skor Prioritas         Pengingat (River)      Sync Eksternal (Opsional)
                                                                       DM WA / Telegram       Google Tasks / Calendar
```

1. **Ingestion** — Adapter kanal menerima pesan dari grup WhatsApp (webhook Fonnte) maupun grup Telegram, lalu menormalkannya menjadi satu format `IncomingMessage`.
2. **Filter noise** — Filter berbasis aturan membuang obrolan biasa sebelum menyentuh LLM untuk menghemat biaya.
3. **Ekstraksi** — LLM mengubah teks natural menjadi data tugas terstruktur (judul, mata kuliah, deadline, tipe, link pengumpulan).
4. **Dedup & merge** — Pengumuman revisi seperti *"Deadline diundur ke Senin"* memperbarui tugas yang sudah ada, bukan membuat tugas baru.
5. **Scoring** — Setiap tugas mendapat skor prioritas deterministik (urgensi + bobot + estimasi effort + penalti tipe).
6. **Notifikasi & Sync** — Pengingat berjenjang dikirim lewat River queue ke DM WhatsApp (Fonnte) atau Telegram, serta opsional disinkronkan ke Google Tasks / Google Calendar.

---

## Tech Stack

| Layer | Teknologi |
|---|---|
| Backend | Go (modular monolith, 1 binary) |
| Database | PostgreSQL (Source of Truth) |
| Queue / Scheduler | [River](https://riverqueue.com/) (berbasis Postgres) |
| WhatsApp | Webhook & API [Fonnte](https://fonnte.com/) |
| Telegram | Telegram Bot API |
| Task Sync (Opsional) | Google Tasks API / Google Calendar API |
| Frontend | Next.js, Tailwind CSS, shadcn/ui |
| LLM | Interface provider-agnostic — default Groq/Gemini Flash, bisa diganti Ollama |
| Deployment | Docker Compose |

---

## Struktur Proyek

```
sigap/
├── cmd/
│   └── sigap/          # Entrypoint utama (ingestion, worker River, HTTP API)
├── internal/
│   ├── config/         # Konfigurasi & environment loader
│   ├── ingestion/      # Adapter kanal masuk (Fonnte WA webhook, Telegram bot)
│   ├── filter/         # Filter noise berbasis aturan
│   ├── extraction/     # Interface LLM provider + implementasi
│   ├── tasks/          # Model tugas, penyimpanan Postgres, logika dedup/merge
│   ├── scoring/        # Skor prioritas deterministik
│   ├── notification/   # Penjadwalan River & pengiriman pengingat (WA/Telegram)
│   └── sync/           # Sinkronisasi opsional ke Google Tasks / Google Calendar
├── migrations/         # Migrasi skema PostgreSQL & tabel River
├── web/                # Frontend Next.js (dashboard)
├── docker-compose.yaml
├── .env-example
├── go.mod
└── README.md
```

---

## Interface & Integrasi

Sigap mengabstraksi provider di balik interface tipis agar mudah diperluas:

```go
type Extractor interface {
    Extract(ctx context.Context, message string) (*Task, error)
}
```

Implementasi LLM bawaan (direncanakan):
- `GroqExtractor` — default untuk demo yang di-host
- `GeminiExtractor`
- `OllamaExtractor` — untuk yang self-host

> **Catatan integrasi Google Tasks:** PostgreSQL tetap menjadi *source of truth* karena field `due` pada Google Tasks API hanya menyimpan tanggal (bagian jam dibuang). Jam deadline tetap ditulis ke deskripsi/judul atau disinkronkan via Google Calendar API bila butuh alarm presisi.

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

Ekstraksi dengan confidence rendah ditandai `needs_confirmation` agar dikonfirmasi pengguna sebelum masuk daftar utama.

---

## Skor Prioritas

Scoring bersifat deterministik — LLM hanya memberi sinyal input, bukan skor akhir:

```
skor = urgensi(sisa_waktu) + bobot_tugas + estimasi_effort + penalti_tipe(kelompok)
```

Scoring dihitung secara dinamis terhadap waktu saat ini agar prioritas selalu akurat dan mudah ditelusuri.

---

## Timeline Pengerjaan

Estimasi 5 fase pengerjaan secara *vertical slice* (pipeline inti berjalan lebih dulu sebelum dashboard):

| Fase | Target | Fokus | Output Utama |
|---|---|---|---|
| **Fase 1** | Minggu 1 | Fondasi & Pipeline Inti | `docker-compose.yaml`, `migrations/`, `config`, `filter` noise, dan `extraction` (1 provider LLM) teruji dengan sample chat WA/Telegram |
| **Fase 2** | Minggu 2 | Ingestion & Storage | Adapter `IncomingMessage` (Telegram + Webhook Fonnte WA), masking PII pengirim, simpan tugas ke PostgreSQL, hapus pesan mentah |
| **Fase 3** | Minggu 3 | Pengingat & Konfirmasi | Worker River queue di `cmd/sigap`, pengingat berjenjang ke DM WA/Telegram, dan alur konfirmasi untuk tugas `needs_confirmation` |
| **Fase 4** | Minggu 4 | Dedup, Scoring & Google Sync | Dedup/merge revisi deadline + reschedule job River, `scoring` deterministik, dan sync opsional ke Google Tasks / Google Calendar |
| **Fase 5** | Minggu 5 | API, Dashboard & Uji Coba | HTTP API Go, dashboard Next.js di `web/`, uji coba di grup kelas nyata, dan paket deploy Docker Compose |

Checklist progres:
- [ ] **Fase 1** — Fondasi repo, skema DB, `filter` noise, dan `extraction` LLM teruji unit test
- [ ] **Fase 2** — Adapter Telegram + webhook Fonnte WA + simpan PostgreSQL tanpa menyimpan chat mentah
- [ ] **Fase 3** — Pengingat berjenjang via River queue + konfirmasi `needs_confirmation`
- [ ] **Fase 4** — Dedup/merge revisi deadline + `scoring` + sync opsional Google Tasks / Google Calendar
- [ ] **Fase 5** — HTTP API + dashboard web (`web/`) + uji coba grup kelas

---

## Menjalankan Secara Lokal

> Prasyarat: Go 1.27+, Docker, token Fonnte / bot Telegram, dan API key LLM (atau Ollama berjalan secara lokal).

```bash
git clone https://github.com/quidist/sigap.git
cd sigap
cp .env-example .env
# isi variabel TELEGRAM_TOKEN / FONNTE_TOKEN, DATABASE_URL, dan LLM_*
docker compose up -d
go run ./cmd/sigap
```

---

## Kontribusi

Proyek masih tahap awal. Semua kontribusi disambut — dari perbaikan typo sampai implementasi modul penuh.

**Issue yang cocok untuk pemula:**
- Aturan filter noise (daftar keyword, heuristik panjang pesan chat WA/Telegram)
- Implementasi `OllamaExtractor`
- Desain skema migrasi tugas
- Skeleton dashboard frontend

**Sebelum membuka PR:**
1. Buka issue dulu untuk perubahan yang tidak trivial.
2. Satu PR untuk satu concern.
3. Jangan tambah dependency baru tanpa diskusi.

---

## Privasi

Sigap memproses pesan grup yang berisi pesan dan identitas orang lain. Privasi adalah prinsip utama:

- Nomor telepon dan nama pengirim (terutama dari grup WhatsApp) disamarkan sebelum teks dikirim ke LLM.
- Yang disimpan hanya data hasil ekstraksi tugas, bukan riwayat pesan mentah.
- Pesan mentah dihapus setelah diproses.
- Pengguna diberi tahu data apa yang dikirim ke provider LLM.
- Tidak ada kredensial atau API key yang masuk ke repositori.

---

## Lisensi

[MIT](LICENSE) © 2026 quidist
