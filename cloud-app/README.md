# Kicau Mania Cloud

API Go/Gin untuk autentikasi, lomba, rekaman, dan katalog siaran publik. Kode dibagi ke domain `internal/identity`, `internal/asset`, `internal/competition`, dan `internal/media`. SQL bernama berada di `db/queries`. Migrasi `020` menghapus tabel histori profil dan histori master burung. Terapkan migrasi secara eksplisit sesuai [panduan database](db/README.md).

## Konfigurasi dan menjalankan

Salin `.env.example`, lalu isi koneksi dan origin:

```dotenv
DATABASE_URL=postgres://cloud_service:URL_ENCODED_PASSWORD@127.0.0.1:5432/kicau_mania?sslmode=disable
REDIS_URL=redis://127.0.0.1:6379/0
FRONTEND_PUBLIC_URL=http://localhost:5173
ALLOWED_ORIGINS=http://localhost:5173
```

Gunakan PostgreSQL role layanan yang mewarisi `kicau_cloud_app`, bukan superuser. Untuk koneksi remote gunakan TLS PostgreSQL yang terverifikasi dan `rediss://` sesuai deployment. Docker Compose contoh menyediakan Redis pada jaringan internal tanpa port publik. Tidak ada fallback token ketika Redis gagal.

```powershell
go run ./cmd/api -env .env
```

`/healthz` memeriksa proses; `/readyz` memeriksa PostgreSQL/schema/role dan Redis. Konfigurasi/koneksi belum tersedia menghasilkan 503. Refresh/logout memerlukan cookie backend dan Origin yang cocok tepat dengan `ALLOWED_ORIGINS`.

## ADMIN pertama

Jika belum ada ADMIN global, isi `BOOTSTRAP_ADMIN_NAME`, `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PHONE` dan `BOOTSTRAP_ADMIN_PASSWORD` pada environment proses, lalu jalankan:

```powershell
$env:BOOTSTRAP_ADMIN_PASSWORD = Read-Host 'Password ADMIN (minimal 12 karakter)' -MaskInput
go run ./cmd/bootstrap-admin -env .env
Remove-Item Env:BOOTSTRAP_ADMIN_PASSWORD
```

CLI membuat akun email terverifikasi dengan password Argon2id, role ADMIN, serta context history dalam transaksi. Bootstrap menolak bila ADMIN global sudah ada. ADMIN kemudian membuat arena; hak ADMIN arena diberikan otomatis kepada pembuatnya. Hak itu tidak membuka arena lain. Tidak ada akun demo atau seed otomatis.

## Alur dan kontrak

Lihat [API aktif](docs/API.md), [koleksi dan panduan Insomnia](docs/insomnia/README.md), [alur bisnis](docs/ALUR-BISNIS.md), [panduan database](db/README.md), dan [verifikasi](docs/VERIFIKASI-BACKEND.md). Swagger `/api/docs/` dibuat dari route yang benar-benar dipasang:

```powershell
go run ./cmd/openapi docs/generated/swagger.json
```

Access token opaque berlaku 15 menit; refresh berotasi atomik di Redis dan dibatasi umur sesi PostgreSQL maksimal 30 hari. SHA-256 token, TTL dan referensi sesi disimpan di Redis. Setiap autentikasi memeriksa pencabutan sesi dan status akun pada PostgreSQL. Login ulang pada perangkat yang sama mengganti pasangan token. Password awal petugas hanya dapat ditetapkan ADMIN setelah role arena ditugaskan. Akun peserta baru tidak memiliki password/login otomatis. Ganti password mencabut semua sesi.

## Pemeriksaan

```powershell
go test ./...
$env:KICAU_TEST_POSTGRES_URL='postgres://postgres@127.0.0.1:55439/postgres?sslmode=disable'
$env:KICAU_TEST_REDIS_URL='redis://127.0.0.1:56379/15'
# Opsional: uji service/Zod frontend langsung selama server tes hidup.
$env:KICAU_TEST_FRONTEND_DIR='D:/ilham/workdir/sveltekit/kicau-mania-web'
go test ./internal/app -run TestSchema010BusinessFlows -v
```

Gunakan PostgreSQL dan Redis khusus tes. Suite membuat database bernama unik `kicau_test_*`, lalu menghapusnya setelah pengujian. Untuk skenario bukti pembayaran, siapkan bucket Seaweed privat khusus tes dan isi `KICAU_TEST_S3_ENDPOINT`, `KICAU_TEST_S3_BUCKET`, `KICAU_TEST_S3_ACCESS_KEY`, serta `KICAU_TEST_S3_SECRET_KEY`. Jalankan `go test ./internal/app -run 'TestRegistration(StatusMigration|ProofSeaweed)$' -v` untuk memeriksa migrasi dan bukti secara langsung.

## Media desktop

Migrasi `011` menambah pairing engine, pemetaan sesi ke tiket, dan aset rekaman multipart. Desktop menerima akun Superadmin, Operator, dan Juri. Role Admin Cloud tetap dipakai pada web dan API sesuai kewenangannya. Superadmin global dapat membuka daftar, detail, dan unduhan Arsip Cloud. Lihat [kontrak media desktop](docs/desktop-media-contract.md).

Katalog siaran publik dilayani melalui `/api/v1/media/livestream-programs`. Video HLS dan snapshot dilayani oleh stack livestream melalui `/live/`. Lihat [panduan deployment siaran publik](deployment/livestream/README.md).
