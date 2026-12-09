# Database dan SQL cloud-app

Repo memuat migrasi sampai **027**. Pembacaan aplikasi memakai query ke tabel sumber. Migrasi dan seed dijalankan terpisah dari startup. Untuk setup atau tes, lihat [API Cloud](../docs/API.md), [seed mock](seeds/README.md), dan [panduan deployment](../deployment/devops_runbook.md).

## Skema yang berlaku

| Schema | Tabel |
| --- | --- |
| `iam` | `users`, `roles`, `arena_user_roles`, `user_sessions`, `user_auth_providers` |
| `asset` | `arenas`, `gantangan`, `bird_species`, `birds`, `bird_ownership_history`, `bird_award_certificate_history` |
| `competition` | `events`, `categories`, `rounds`, `registrations` |
| `judging` | `score_criteria`, `round_judges`, `round_scores` |
| `media` | Rekaman ronde, metadata aset desktop, pairing, pemetaan sesi, dan siaran publik |

Penugasan role disimpan di `iam.arena_user_roles`. Role global memiliki `arena_id = NULL`, termasuk `SUPERADMIN` dan `PEMILIK_EVENT_ORGANIZER`. Kombinasi arena, pengguna, dan role unik untuk setiap lingkup. API profil mengirim role global di `roles` dan penugasan per arena di `arena_roles`.

Pemilik burung dan pendaftar mengacu ke akun; spesies memakai master bersama. Satu tiket mewakili satu burung pada satu ronde/gantangan. Tiket memakai satu enum status dan menyimpan URL objek bukti transfer di Seaweed S3. Skor 1–10 mendukung desimal dan revisi langsung UPDATE. Ronde mandiri tidak menyimpan bracket otomatis atau pengesahan pemenang resmi.

`asset.gantangan` menyediakan slot registrasi dan pemetaan rekaman. `asset.bird_ownership_history` mencatat kepemilikan dengan tanggal dan catatan transfer. Penghargaan disimpan pada tabel sertifikat burung.

## Migrasi

| Versi | Isi dan batas |
| --- | --- |
| 001–007 | Riwayat skema lama; jangan diubah atau diulang. |
| 008 | Reset destruktif skema lama menjadi tiket tunggal; menghapus data bisnis lama. |
| 009 | Read layer baru: 22 view, dua snapshot dan privilege. |
| 010 | Version/soft delete master, snapshot BASELINE/trigger append-only, dua view history, serta penggabungan role SUPERADMIN/EO_ADMIN menjadi ADMIN. Data master dan penugasan lama dipertahankan. |

| 011 | Pairing engine, pemetaan sesi, dan penyimpanan metadata aset rekaman. |
| 012–015 | Kolom operasional lomba, ID numerik, penetapan gantangan yang dapat ditunda, dan alternatif nama spesies. |
| 016 | Menambahkan kembali role global SUPERADMIN. |
| 017 | Katalog dan integrasi siaran publik. |
| 018 | Soft delete event, ronde, dan registrasi dengan flag is_deleted. |
| 019 | Menghapus schema cloud_read beserta view dan materialized view. Query aplikasi membaca tabel sumber. |
| 020 | Menghapus `iam.user_master_history` dan `asset.bird_master_history`. Versi, soft delete, dan pencabutan sesi akun tetap berlaku. |
| 024 | Menyimpan kategori dan jam event di kolom terstruktur serta menormalkan kontak registrasi. |
| 025 | Menyimpan letak petak gantangan dari Edge untuk fokus layar penuh di web. |
| 026 | Memindahkan role global ke `iam.arena_user_roles` dengan `arena_id = NULL` dan menghapus `iam.user_roles`. |
| 027 | Menyatukan status registrasi sebagai enum PostgreSQL dan memindahkan penyimpanan bukti pembayaran ke Seaweed S3. |

Periksa versi database tujuan sebelum menerapkan migrasi. Jalankan hanya file yang belum diterapkan, berurutan, sesuai [runbook](../deployment/devops_runbook.md). Migrasi 008 adalah reset destruktif untuk skema lama. Untuk tes CRUD, gunakan database terpisah dan ikuti [panduan seed](seeds/README.md).

Migrasi 020 menghapus isi dua tabel histori secara permanen. Ambil backup sebelum menerapkannya jika histori tersebut perlu disimpan. Deploy versi aplikasi yang sudah tidak memeriksa tabel histori pada readiness sebelum menerapkan 020.

Ambil backup database sebelum rilis 024. Jalankan migrasi bersama pembaruan Cloud, web, dan desktop. Gunakan backup untuk memulihkan data kolom yang dihapus jika rilis perlu dibatalkan.

Rilis 026 membutuhkan satu jendela pemeliharaan untuk migrasi dan pembaruan Cloud app. Migrasi turun memulihkan penugasan global dengan ID baris baru. Ikuti prosedur rilis dan rollback 026 di [runbook deployment](../deployment/devops_runbook.md).

## Context mutasi dan optimistic concurrency

Master akun dan burung mempunyai `version` positif dan `deleted_at`. Baris baru dimulai pada versi 1.

Sebelum mutasi master, UseCase memulai transaksi, memverifikasi hak aktor, lalu repository menjalankan `SetMutationContext(actor_id, arena_id nullable)`. Context memakai `set_config(..., true)` dan habis ketika transaksi selesai. Aktor diambil dari auth/context yang telah diverifikasi; bukan dipercaya dari body browser. Context ini untuk audit, bukan mekanisme authorization database.

Trigger membandingkan field yang dipakai untuk versioning. Isi identik mempertahankan versi dan waktu perubahan. Query update/delete tetap menyertakan `expected_version`. Versi usang menghasilkan konflik. ID, kode burung, dan versi dikelola sistem.

Soft delete akun menonaktifkan akun dan mencabut sesi PostgreSQL dalam satu transaksi. Tiket, skor, rekaman, dan histori kepemilikan tetap tersimpan. Transfer pemilik memperbarui master burung dan menulis histori kepemilikan dalam transaksi yang sama.

## Query baca dan riwayat

Daftar dan detail membaca tabel sumber melalui query repository dan SQL bernama dari [db/queries](queries/README.md). Daftar operasional menyaring master yang dihapus dan data lomba yang dihapus, termasuk ronde dan peserta di bawah event yang dihapus. Tabel sumber dan riwayat tetap menyimpan data tersebut.

Rekap ronde dihitung dari penilaian pada tiket yang memenuhi syarat. Snapshot materialized view di schema cloud_read sudah dihapus oleh migrasi 019.

## Hak akses dan aturan UseCase

Role layanan Cloud memakai hak database untuk tabel bisnis. Database membatasi mutasi histori kepemilikan.

Database memeriksa FK/arena/roster, keunikan tiket/gantangan, bukti/MIME, status diskualifikasi, kecocokan burung penghargaan, skor 1–10 dan fee finite/nonnegatif. Kode burung memakai sequence yang aman untuk pembuatan bersamaan, dapat memiliki celah setelah rollback, dan tetap sama ketika nama/owner berubah.

**UseCase tetap wajib** mengatur role SUPERADMIN/ADMIN/OPERATOR/JURI/PESERTA, scope arena, flag EO, kriteria/roster terkunci, kelayakan peserta, fase ronde, hak transfer/diskualifikasi, penghargaan untuk peserta aktif, validasi upload, batas tiga sesi dan verifikasi password/token. Trigger history tidak mengimplementasikan aturan bisnis tersebut. Query sesi mengikuti ERD: UUID sesi bukan credential; format access/refresh token harus dipilih serta diverifikasi service sebelum menggunakan query validasi sesi. Verifikasi/reset email memerlukan Redis TTL/consume-once pada adaptasi aplikasi berikutnya.

## Catatan verifikasi migrasi 010, 15 November 2026

- PostgreSQL 18.6 sementara: restore baseline dan migrasi 001–010; master lama menjadi BASELINE dan dua role admin lama bergabung tanpa kehilangan penugasan.
- Semua query berparameter diprepare oleh PostgreSQL dengan role aplikasi; utility REFRESH dieksekusi dalam skenario.
- [Skenario bisnis SQL 010](verification/010_business_flows.sql) adalah catatan pengujian skema lama.
- Skenario mencakup create/no-op/update/A→B→A, konflik versi, transfer/no-op transfer, tiket/pembayaran, skor/revisi desimal, diskualifikasi, media, soft delete/pencabutan sesi, privilege history dan pembatalan master ketika history gagal.
- Dua koneksi editor bersamaan: satu update berhasil, satu tidak mendapatkan row karena versi usang; tepat satu history baru ditulis.
- Target lokal menerima 010 tanpa reset data. Tidak ada akun contoh/superadmin yang dibuat, tidak ada build/deploy VPS atau instalasi Redis. Suite tes Go tidak dijalankan.

## Verifikasi migrasi 020

Jalankan [pemeriksaan versi, sesi, dan tabel yang dipertahankan](verification/020_remove_master_history.sql) pada database pengujian yang telah menerima 020:

```powershell
python cloud-app/db/verification/run_business_flows.py --database NAMA_DATABASE_PENGUJIAN
```

Runner memakai koneksi dari `.env` dan mewajibkan nama database pengujian terpisah. Fixture dibuat dalam transaksi yang di-rollback setelah pemeriksaan.
