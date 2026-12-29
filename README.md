# RawatKebun Backend (REST API)

Backend REST API untuk aplikasi mobile **RawatKebun** menggunakan **Go (Gin + GORM + MySQL + JWT)**, dilengkapi fitur rekomendasi perawatan per tumbuhan, sinkronisasi Google Calendar event ID, dan Asisten Kebun AI.

Dibuat untuk memenuhi **Tugas Besar Mata Kuliah Pemrograman IV (Pemrograman Mobile)** — D4 Teknik Informatika, Universitas Logistik dan Bisnis Internasional (ULBI).

## Tim Pengembang

| Nama | NPM | Peran |
| :--- | :--- | :--- |
| Zahra Nur'azijah Lutfiani | 714240052 | Repo & DevOps, Auth/JWT, Deploy Railway |
| Keyla Sun | 714240048 | CRUD Plants, Rekomendasi Perawatan, Seed Data & API Docs |

## Teknologi

- Go 1.26 + Gin Web Framework
- GORM + MySQL (AutoMigrate + Auto-Seed Akun Demo)
- JWT Authentication (`golang-jwt/jwt/v5`) + `bcrypt`
- Zona waktu `Asia/Jakarta` (WIB)
- Opsional: Google Gemini REST API (`GEMINI_API_KEY`) dengan fallback *Smart Botanical Engine*

## Endpoint API

| Method | Endpoint | Auth | Deskripsi |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Publik | Cek status server & koneksi MySQL |
| `POST` | `/api/auth/register` | Publik | Registrasi akun baru |
| `POST` | `/api/auth/login` | Publik | Login dan mendapatkan JWT token |
| `GET` | `/api/recommendations/catalog` | Publik | Katalog preset tanaman populer & interval siram |
| `GET` | `/api/plants` | Bearer JWT | Daftar tanaman user (`?q=&jenis=&kondisi=`) |
| `GET` | `/api/plants/:id` | Bearer JWT | Detail tanaman + rekomendasi perawatan |
| `GET` | `/api/plants/:id/recommendations` | Bearer JWT | Rekomendasi perawatan terstruktur tiap tanaman |
| `POST` | `/api/plants` | Bearer JWT | Tambah tanaman baru (termasuk `foto_url`) |
| `PUT` | `/api/plants/:id` | Bearer JWT | Ubah data tanaman |
| `PATCH` | `/api/plants/:id/water` | Bearer JWT | Tandai sudah disiram hari ini (WIB) |
| `PATCH` | `/api/plants/:id/calendar` | Bearer JWT | Simpan/update `google_calendar_event_id` |
| `DELETE` | `/api/plants/:id` | Bearer JWT | Hapus tanaman |
| `POST` | `/api/ai/care-assistant` | Bearer JWT | Tanya Asisten Kebun AI berbasis konteks kebun user |

## Akun Demo (Auto-Seed)

- **Username / Email:** `demo` / `demo@rawatkebun.id`
- **Password:** `demo123`

## Menjalankan Secara Lokal

1. Salin `.env.example` menjadi `.env` dan isi kredensial MySQL serta `JWT_SECRET`.
2. Jalankan server:
   ```bash
   go run .
   ```
3. Jalankan unit test:
   ```bash
   go test -v ./...
   ```

## Pengujian API via Postman

Koleksi endpoint siap pakai tersedia di [`postman/RawatKebun.postman_collection.json`](postman/RawatKebun.postman_collection.json):
1. Import file JSON koleksi ke Postman.
2. Sesuaikan variable `base_url` (lokal `http://localhost:8080` atau URL deploy).
3. Jalankan request **Auth - Login (Demo)** untuk mengisi variable `token` secara otomatis.

## Deploy ke Railway / Aiven MySQL

1. Tambahkan service **MySQL** (Railway MySQL atau Aiven MySQL dengan `ssl-mode=REQUIRED`).
2. Deploy repo backend ini menggunakan `Dockerfile` & `railway.toml` yang sudah tersedia.
3. Set environment variables:
   - `DATABASE_URL` atau `MYSQL_URL` *(otomatis mendukung parameter `?ssl-mode=REQUIRED` untuk Aiven)*, atau set `DB_SSL_MODE=REQUIRED` jika memakai `DB_HOST`
   - `JWT_SECRET` (string acak yang kuat)
   - `JWT_EXPIRES_HOURS=168`
   - `TZ=Asia/Jakarta`
   - `GEMINI_API_KEY` *(opsional)*
