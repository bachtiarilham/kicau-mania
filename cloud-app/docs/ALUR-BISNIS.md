# Alur bisnis dan peta kode Cloud

1. Bootstrap ADMIN pertama melalui CLI, login, lalu buat arena. Pembuat arena mendapat ADMIN hanya di arena itu.
2. ADMIN membuat akun operator/juri, menugaskan role arena, lalu menetapkan password awal. Petugas mengganti password melalui profil.
3. Petugas membuat atau mencari peserta, spesies dan burung. Peserta biasa tidak otomatis mendapat login. Master bersama dapat diedit petugas; setiap edit/arsip memakai expected_version dan context actor. Trigger menulis snapshot berbeda saja; history tidak dapat diubah melalui API.
4. Buat EO (akun is_eo), event, kategori tiket, gantangan dan konfigurasi ronde.
5. Daftarkan akun dan burung ke ronde. Nomor gantangan dapat diisi saat tersedia.
6. Verifikasi pembayaran tunai atau unggah bukti transfer. Tiket confirmed/verified menjadi peserta ronde. Pembatalan adalah perubahan status. Aksi hapus menyembunyikan registrasi, ronde, atau event dari daftar operasional dan mempertahankan riwayat.
7. Tetapkan kriteria dan roster juri. Mulai ronde mengunci kriteria arena. Juri yang masih mempunyai ronde berjalan tidak dapat dicabut/dinonaktifkan.
8. Mulai penjurian. JURI hanya mengirim nilai untuk peserta eligible pada ronde tugasnya; seluruh kriteria disimpan atomik. Revisi mendukung desimal.
9. Diskualifikasi membutuhkan alasan dan hanya memengaruhi tiket pada ronde itu. Pemulihan tersedia sebelum CLOSED/CANCELLED. Pembayaran tetap utuh.
10. Tutup ronde setelah rekap langsung menyatakan semua nilai lengkap. Penutupan dan submit memakai round lock yang sama. Tidak ada pemenang atau bracket disimpan.
11. Transfer burung melalui tindakan khusus dan expected_version; catat history kepemilikan dan master. Penghargaan internal mengacu tiket yang sah, eksternal menyimpan nama event/penyelenggara.

## Lapisan aktif

| Lokasi | Tanggung jawab |
|---|---|
| internal/app | Wiring domain PostgreSQL/Redis dan readiness. Migrasi dijalankan terpisah. |
| internal/identity | Login, pilihan scope, profil, sesi, refresh, dan logout. |
| internal/asset | Arena, spesies, burung, dan gantangan. |
| internal/competition | Event, ronde, registrasi, penjurian, dan aturan mutasi lomba. |
| internal/media | Pairing engine, upload, arsip, dan integrasi siaran publik. |
| db/queries | SQL bernama yang dibaca aplikasi. Query bisnis juga berada di repository domain terkait. |
| cmd/openapi | Menghasilkan Swagger dari route aktif. |

Urutan mutasi lomba: arena → ronde terurut bila lebih dari satu → registrasi → burung. Paket skor memakai ronde → registrasi; tidak mengambil lock arena setelah round lock. Lock arena menserialisasi perubahan kriteria/roster/status. Mutasi master memakai lock versi. Konflik deadlock/constraint/version dipetakan ke 409; input form tidak dibuang. Tidak ada worker materialized-view pada jalur keputusan resmi.

Superadmin global dapat membuka daftar, detail, dan unduhan arsip. Lihat [kontrak API](API.md), [kontrak media](desktop-media-contract.md), dan [hasil verifikasi](VERIFIKASI-BACKEND.md).
