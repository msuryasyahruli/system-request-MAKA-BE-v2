# maka-system-api-v2

Backend Maka Logistic untuk Go 1.22 atau lebih baru. Server menggunakan `net/http` dan terhubung ke PostgreSQL Supabase melalui `database/sql` dan `lib/pq`.

Lihat [kontrak REST dan contoh payload](API.md) untuk permintaan pelanggan, dokumen, katalog, transaksi, dashboard, dan laporan.

## Mencoba v2 di Windows tanpa Supabase

Dari folder backend jalankan perintah berikut di PowerShell.

```powershell
.\scripts\local.ps1
```

Skrip membuat PostgreSQL sementara di loopback dengan TLS, menjalankan migrasi, mengisi katalog contoh, dan menjalankan API di `http://127.0.0.1:8080`. Skrip memakai PostgreSQL 18 dan OpenSSL bawaan Git for Windows. Jika lokasinya berbeda, gunakan parameter `-PostgresBin` dan `-OpenSSL`. Tekan Ctrl+C untuk berhenti. **Database demo dihapus saat skrip berakhir.** Jangan gunakan mode ini untuk menyimpan data kerja.

Buka terminal lain di folder frontend `makalogistic`, jalankan `npm run dev:v2`, lalu buka `http://localhost:5173/request` atau `http://localhost:5173/system-request/dashboard`. Gunakan port 5173 atau sesuaikan `CORS_ORIGINS` di backend.

**Akses internal saja.** API belum memiliki autentikasi atau izin berdasarkan peran. Pengguna yang dapat mengakses API bisa melihat dokumen dan mengubah data. Server hanya mendengarkan di `127.0.0.1` secara default. `HOST` dan `PORT` mengatur alamat server. `CORS_ORIGINS` berupa daftar origin browser yang dipisahkan koma. CORS tidak mengautentikasi pemanggil. Lindungi akses dan batasi hak database sebelum menempatkan layanan di jaringan bersama.

## Menghubungkan Supabase

1. Jika belum ada `.env`, jalankan `Copy-Item .env.example .env` di direktori yang berisi `go.mod`.
2. Di dashboard proyek Supabase, buka **Connect**, pilih **Session pooler** dan salin URI PostgreSQL. Gunakan host dan nama pengguna persis seperti yang ditampilkan.
3. Isi `SUPABASE_DB_URL` di `.env`. Ganti `[YOUR-PASSWORD]` dengan kata sandi database. Encode karakter khusus pada bagian kata sandi saja, misalnya `@` menjadi `%40` dan `#` menjadi `%23`.
4. Jalankan ulang API setelah mengubah `.env`. Variabel lingkungan yang sudah ada di proses lebih diutamakan.

Contoh format dengan nilai fiktif

```dotenv
SUPABASE_DB_URL=postgresql://postgres.PROJECT_REF:PASSWORD@aws-0-REGION.pooler.supabase.com:5432/postgres
```

Simpan URI hanya di backend. Jangan masukkan kredensial ke Git, frontend, atau variabel `VITE_*`. Untuk deployment, gunakan penyimpanan rahasia dari penyedia hosting.

Secara default, koneksi memakai TLS dengan verifikasi sertifikat dan nama host (`verify-full`). Untuk session pooler di `*.pooler.supabase.com`, CA Supabase Root 2021 disertakan di binary Go sehingga deployment serverless tidak memerlukan berkas sertifikat terpisah. Jika host memerlukan CA lain, unduh sertifikat CA dari pengaturan database Supabase lalu tambahkan parameter `sslrootcert` pada URI, misalnya `?sslrootcert=C:/certs/supabase-ca.crt`.

Jalankan `go run ./cmd/migrate -check` dari direktori backend untuk memeriksa TLS dan izin tanpa menjalankan migrasi. Jika muncul `x509.UnknownAuthorityError` dan proyek memakai Supabase Root 2021 CA, isi `PGSSLROOTCERT=supabase-prod-ca.crt` di `.env`. File [CA publik Supabase](https://supabase-downloads.s3-ap-southeast-1.amazonaws.com/prod/ssl/prod-ca-2021.crt) disertakan di direktori backend. Gunakan sertifikat dari dashboard proyek jika penerbitnya berbeda. Biarkan verifikasi TLS aktif.

## Menjalankan server

Untuk penyimpanan persisten, pastikan URI mengarah ke proyek yang dituju. Dari direktori yang berisi `go.mod`, terapkan migrasi lalu jalankan server.

```powershell
go run ./cmd/migrate
go run ./cmd/api
```

Perintah migrasi memerlukan hak membuat skema, tabel, sequence, dan view. Migrasi bernomor di `internal/database/migrations` tercatat di `maka.schema_migrations`. Perintah bisa diulang dan tidak memuat contoh secara default. Gunakan skema `maka` khusus untuk aplikasi ini dan jangan tambahkan ke skema yang diekspos Supabase Data API. Buat supplier dan barang pertama melalui menu Katalog Sparepart atau [API katalog](API.md#katalog-awal). Data dari API v1 dan browser tidak diimpor otomatis.

Server menggunakan port `8080` secara default. Untuk menggantinya, atur variabel lingkungan `PORT` sebelum menjalankan server, misalnya `$env:PORT = "9090"` di PowerShell.

## Memeriksa server

Buka terminal PowerShell kedua dan jalankan perintah berikut.

```powershell
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod http://localhost:8080/health/db
```

| Endpoint | Hasil |
| --- | --- |
| `GET /health` | HTTP 200 dengan `{"status":"ok"}` saat server aktif. |
| `GET /health/db` | HTTP 200 dengan `{"status":"ok"}` jika PostgreSQL merespons. HTTP 503 dengan `{"status":"unavailable"}` jika koneksi belum diatur atau gagal. |

Saat `SUPABASE_DB_URL` kosong, server tetap berjalan tanpa database. Jika format URI tidak valid, server berhenti saat startup. Jika koneksi terputus, panggil kembali `/health/db` untuk mengecek pemulihan tanpa menjalankan ulang server.

## Struktur

- `internal/config` memuat `.env`. `cmd/api` mengecek koneksi awal dan menjalankan server HTTP.
- `internal/warehouse` menangani validasi, status dan transaksi stok.
- `internal/database/supabase.go` mengatur TLS dan membatasi pool hingga lima koneksi per proses.
- `internal/httpapi/router.go` mendaftarkan rute.
- `internal/httpapi/health.go` memeriksa status server dan koneksi database.

## Verifikasi

Tes berikut bisa dijalankan tanpa kredensial Supabase.

```powershell
go test ./...
go vet ./...
go build ./...
.\scripts\local.ps1 -Test
```

Perintah terakhir menjalankan tes HTTP memakai PostgreSQL sekali pakai dengan katalog demo. Tanpa `MAKA_TEST_DATABASE_URL`, `go test` melewatkan tes integrasi. Jangan arahkan variabel tes ke database kerja.
