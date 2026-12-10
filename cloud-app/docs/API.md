# API Cloud

Prefix `/api/v1`. Semua respons JSON memakai `{success,message,data,errors}`; field null opsional dapat tidak disertakan. Daftar CRUD memakai `{items,next_cursor,has_more}`, `limit` 1–100 (default 25). ID database dikirim sebagai string desimal untuk menjaga presisi BIGINT. Cursor adalah ID terakhir. Error 400 validasi, 401 sesi invalid, 403 hak akses, 404 tidak ditemukan, 409 konflik versi/relasi/status, 429 batas percobaan login, 503 layanan tidak tersedia. Tidak ada konversi error menjadi daftar kosong.

Swagger tersedia di `/api/docs/` dan [JSON hasil generasi](generated/swagger.json). Jalankan `go generate .` dari `cloud-app` saat kontrak berubah. CI memeriksa hasil generasi terhadap file di repo, dan build image menghasilkan ulang spesifikasi sebelum mengemasnya.

Bagian **Livestream Programs** di Swagger memuat alur publik untuk web dan mobile. Mulai dari `GET /api/v1/media/livestream-programs`, lalu gunakan URL iklan atau HLS yang diberikan katalog. Swagger mencantumkan autentikasi per operasi media.

### Grafik audio per kamera

Ketika katalog menyertakan `audio_metrics_url`, gunakan URL relatif itu dari origin gateway dan pertahankan `run_id` pada query. Tambahkan `from_ms` dan `to_ms` sebagai waktu Unix UTC dalam milidetik. Keduanya inklusif dengan rentang paling panjang 12 detik. Respons memuat daftar kamera berurutan dan sampel `at_ms`, `peak_dbfs`, serta `rms_dbfs`. Kamera tanpa data memiliki `samples: []`. Setelah ronde berganti, URL lama untuk ronde tersebut mengembalikan 404.

Ambil waktu tayang dari timeline HLS. Untuk iOS, gunakan `AVPlayerItem.currentDate()`. Untuk Android Media3, gunakan awal live window ditambah posisi pemutaran ketika anchor tersedia. Ambil 10 detik riwayat saat mulai dan minta tambahan setiap detik dengan sedikit tumpang tindih. Tampilkan maksimal 50 titik hingga waktu yang sedang tayang. Bekukan grafik saat buffering atau pause. Ambil ulang riwayat setelah seek dan hentikan polling saat layar masuk latar belakang atau tayangan kembali ke iklan.

Sebelum merilis grafik, uji `EXT-X-PROGRAM-DATE-TIME` pada media playlist dev dan bandingkan momen suara pada dua kamera dengan momen yang terlihat di video. Target selisih maksimal 1 detik pada web, iOS, dan Android.

Query SQL bukan endpoint tersendiri. Media desktop ditambahkan melalui migrasi 011. Tidak ada resource inventory owners/engines/devices lama, signup, Google atau reset email.

## Jadwal lomba publik

`GET /api/v1/events` dapat diakses tanpa login. Daftar memuat event berstatus `SCHEDULED` dan `ACTIVE` di arena aktif, diurutkan menurut tanggal lalu ID. Setiap item memuat judul, tanggal, jam lokal arena jika tersedia, zona waktu, kategori, dan lokasi arena.

Gunakan `arena_id` untuk menyaring arena, `limit` untuk menentukan ukuran halaman, dan `cursor` dari `next_cursor` untuk memuat halaman berikutnya. Contoh permintaan `GET /api/v1/events?arena_id=2&limit=20`.

## Auth dan petugas

| Method/path | Perilaku |
|---|---|
| POST `/auth/login` | `{email,password,device_id}` menghasilkan `pre_auth_token` dan `accessible_scopes`. |
| POST `/auth/select-scope` | `{pre_auth_token,scope_id,device_id}` menghasilkan access token dan scope aktif. Refresh dikirim melalui cookie HttpOnly. |
| POST `/auth/switch-scope` | Sesi aktif memilih `scope_id` lain yang ditugaskan ke akun. |
| POST `/auth/refresh` | Cookie refresh + Origin frontend; pasangan token berotasi atomik. |
| POST `/auth/logout` | Cookie refresh + Origin; cabut sesi PostgreSQL dan hapus token Redis. Tetap dapat dipanggil saat access token kedaluwarsa. |
| GET `/auth/me` | Profil aman, role global dan `arena_roles`; tidak berisi password/hash/token. |
| POST `/auth/change-password` | `{old_password,new_password}`; semua sesi dicabut. |
| GET `/auth/sessions` | Sesi perangkat akun sendiri. |
| POST `/auth/sessions/{session}/revoke` | Cabut sesi milik sendiri; token Redis tidak dapat melampaui pencabutan PostgreSQL. |
| GET `/arenas/{arena}/staff` | ADMIN arena; daftar penugasan. |
| POST/DELETE `/arenas/{arena}/staff/{user}/{role}` | ADMIN arena; role tepat ADMIN/OPERATOR/JURI. ADMIN terakhir tidak dapat dicabut. |
| POST `/arenas/{arena}/staff/{user}/credentials` | ADMIN arena menetapkan `{password}` awal, minimal 12 karakter; akun harus punya email dan role petugas. Password yang sudah ada diganti oleh pemilik melalui change-password. |

ADMIN global bootstrap dapat membuat arena dan mengelola master bersama, tetapi data lomba tetap membutuhkan penugasan arena. OPERATOR tidak dapat memberi role, mengaktifkan password atau mengubah akun berprivilege. Pengubahan akun petugas lintas arena dibatasi agar ADMIN satu arena tidak mengambil alih akun arena lain. JURI harus mempunyai role arena dan roster ronde. PESERTA membaca data miliknya sendiri.

## Master

GET/POST collection, GET/PATCH/PUT/DELETE `/{id}` untuk `/users`, `/birds`, `/bird-species`, `/arenas`; serta `/arenas/{arena}/events`, `/categories`, `/gantangan`, `/criteria`, `/rounds`. PATCH dianjurkan untuk perubahan parsial. DELETE event, ronde, dan registrasi memakai flag boolean `is_deleted`. Daftar operasional menyembunyikan data yang dihapus beserta turunan event atau ronde yang dihapus. Relasi dan riwayat tetap tersimpan. DELETE users/birds adalah soft delete dan memerlukan query `expected_version`; mutasi master users/birds memerlukan `expected_version` pada body. Burung menggunakan `owner_id`, `bird_species_id`, dan kode burung buatan sistem. Owner tidak diubah melalui PATCH biasa.

| Resource | Field mutasi |
|---|---|
| users | name, phone, email opsional, is_eo, is_active, expected_version pada edit |
| birds | name, owner_id saat baru, bird_species_id, expected_version pada edit |
| bird-species | name |
| arenas | name, address, timezone, is_active |
| events | owner_id, title, event_date, status, category_id, event_time_start, event_time_end, grand_prize, min_participants, max_participants |
| categories | code, name |
| gantangan | number, description, baris, kolom |
| criteria | criteria_name; terkunci setelah ronde pertama dimulai |
| rounds | event_id, category_id opsional, bird_species_id, round_number, title; status melalui tindakan |

Kategori event mengikuti arena. Kirim jam lokal sebagai pasangan `HH:mm`. Kirim kedua jam sebagai `null` untuk mengosongkannya. Respons event membaca alamat dari arena dan penyelenggara dari akun EO. Respons registrasi memakai `registrant_name` dan `registrant_phone` dari akun peserta serta `owner_name` dan `owner_phone` dari akun pemilik burung saat ini.

Nama/telepon peserta wajib saat akun dibuat. Akun disimpan dahulu sebelum tiket. `GET /users?q=...` mencari nama/telepon/email, filter `is_eo` dan `role`; `GET /birds?q=...` mencari nama/kode/pemilik/spesies, filter `owner_id`. Lookup arena mengikuti penugasan/peserta, kategori/gantangan/event mengikuti arena. Jenis burung tidak dapat diubah setelah burung digunakan pada tiket.

Edit master akun dan burung tetap memakai `expected_version` untuk menolak perubahan dari form yang sudah usang. Saat akun dihapus, sesi aktif dicabut dalam transaksi yang sama.

`POST /birds/{id}/transfer` memakai `{owner_id,notes,expected_version}`; no-op tidak menambah history kepemilikan. `GET /birds/{id}/ownership` untuk history kepemilikan. `/birds/{id}/awards`: GET daftar, POST baru, GET/PATCH/DELETE `/{award}`. Field: registration_id opsional, award_name, event_name/organizer_name eksternal, rank, awarded_at, certificate_url. Penghargaan internal memerlukan tiket burung yang confirmed/verified/ACTIVE dan akses arena, lewat query `arena_id`. Hubungan tiket tidak dapat dipindah saat edit. URL sertifikat tidak disertakan pada daftar; GET `/{award}/certificate` mengembalikan URL setelah otorisasi. Penyimpanan URL eksternal bukan penyimpanan objek privat; izin unduh objek juga perlu diterapkan oleh penyedia berkas.

## Tiket dan pembayaran

GET/POST `/registrations`; GET/PUT/DELETE `/registrations/{id}`; query `arena_id` untuk baca/aksi. Body tiket: user_id, arena_id, round_id, bird_id, gantangan_id, entry_fee sebagai desimal, payment_method CASH/TRANSFER. Satu tiket untuk satu burung/ronde/gantangan; duplikat menghasilkan 409. Burung harus sesuai spesies ronde; akun/pemilik aktif dan belum dihapus; gantangan/event/kategori harus sesuai arena.

Registrasi memiliki satu `status` dengan nilai PENDING_PAYMENT, PAYMENT_REJECTED, CONFIRMED, DISQUALIFIED, dan CANCELLED. Edit data tiket hanya tersedia selama pembayaran menunggu verifikasi atau ditolak. Tiket terkonfirmasi dengan gantangan kosong masih dapat diberi nomor gantangan. `verified_at` mencatat waktu pembayaran terverifikasi, termasuk setelah pembatalan atau diskualifikasi.

Saat membuat atau mengubah pendaftaran, `bird_id` harus menunjuk burung milik peserta yang dipilih lewat `user_id`. Spesies burung harus sama dengan spesies ronde. Jika salah satu syarat ini gagal, API mengembalikan HTTP 400.

POST `/{id}/verify`, `/reject`, `/cancel`, `/disqualify`, dan `/requalify` menerima JSON `{reason}`. Verifikasi mengubah status menjadi CONFIRMED. Transfer wajib memiliki bukti. Diskualifikasi hanya berlaku untuk tiket terkonfirmasi dan membutuhkan alasan. Pemulihan mengembalikan tiket ke CONFIRMED. Transisi yang tidak berlaku mengembalikan HTTP 409.

POST `/{id}/proof` menerima multipart `file` berisi JPEG atau PNG hingga 5 MiB. Cloud memeriksa signature dan struktur gambar sebelum menyimpannya sebagai objek privat di Seaweed S3. GET pada path yang sama mengirim konten dengan MIME dari metadata S3 setelah otorisasi arena. Representasi registrasi hanya menyediakan `has_payment_proof`. Reverse proxy dan SvelteKit perlu mengizinkan body multipart 6 MiB. JSON tetap dibatasi 2 MiB di Go.

## Ronde dan nilai

GET `/arenas/{arena}/judges` adalah lookup juri aktif pada arena. GET `/rounds/{id}/judges`, POST/DELETE `/judges/{judge}` mengelola roster hanya PREPARED. GET `/participants` menampilkan tiket confirmed/verified termasuk status peserta, dan GET `/recap` membaca rekap langsung. Semua path ronde memakai prefix `/arenas/{arena}`.

POST `/rounds/{id}/start`: PREPARED → RUNNING, memerlukan arena aktif, peserta eligible, roster juri aktif dan kriteria. `/begin-judging`: RUNNING → JUDGING. `/close`: JUDGING → CLOSED hanya setelah nilai lengkap. `/cancel`: sebelum CLOSED. Body `{expected_status}` mencegah perubahan dari tampilan stale. Tidak ada field bracket atau pemenang tersimpan.

GET `/judge/rounds` hanya tugas akun sendiri. GET/PUT `/arenas/{arena}/rounds/{id}/scores/{registration}` hanya juri roster pada arena tersebut. PUT `{scores:[{criteria_id,score_value:"9.25"},...]}` wajib mencakup setiap kriteria tepat sekali dalam satu transaksi. Nilai 1–10, desimal maksimal 32 karakter; revisi langsung. Round lock yang sama dipakai submit dan penutupan, sehingga penutupan tidak melihat paket nilai separuh. Rekap tidak memakai materialized view.

## Media desktop (schema 011)

Pairing dan pemetaan sesi memakai autentikasi pengguna arena. `/engine/media/uploads` memakai credential engine khusus. Aset disimpan pada bucket privat. Superadmin global dapat melihat daftar, membuka detail, dan mengunduh arsip. Admin dan Operator tetap mengikuti kewenangan API. Peserta hanya mengakses rekaman miliknya. Lihat [kontrak media desktop](desktop-media-contract.md).

`DELETE /api/v1/media/engine-pairing` menerima token engine dan mencabut akses token tersebut. Local App memakai endpoint ini saat superadmin melepas hubungan arena.

Migrasi 011 bersifat additif dan wajib diterapkan secara eksplisit sebelum menjalankan release baru; `/readyz` memeriksa tabel ingestion. Konfigurasi `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`, `MEDIA_S3_BUCKET`, `MEDIA_S3_ACCESS_KEY`, `MEDIA_S3_SECRET_KEY` hanya di server cloud. Tanpa konfigurasi storage, CRUD lama tetap berjalan tetapi operasi upload/download media menghasilkan 503. Mode desktop tidak memerlukan endpoint command/heartbeat/WHEP cloud lama.

## Siaran publik

`GET /public/livestreams` menyajikan katalog arena dan kamera untuk halaman publik web. Gateway menyajikan HLS dan snapshot melalui `/live/`. Lihat [deployment livestream](../deployment/livestream/README.md).
