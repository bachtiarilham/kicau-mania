# Simple User Manual — Kicau Mania

Panduan penggunaan singkat untuk masing-masing peran pengguna di aplikasi **Web**, **Desktop Operator**, dan **Desktop Juri**.

---

## 1. Operator Arena (Aplikasi Desktop)

### A. Login & Pairing Arena
1. Buka aplikasi **Kicau Mania Desktop**, masuk menggunakan akun dengan role **Operator Mega Apps**.
2. Jika PC belum terhubung ke arena cloud, pilih menu pairing / pilih arena yang aktif, lalu klik **Pair**.
3. Pastikan indikator di kiri bawah menunjukkan **Engine terhubung** dan kamera gantangan (`G01`–`G24`) tampil pada **Live Streaming 24 Gantangan**.

### B. Kelola Iklan & Siaran Web
1. Buka menu **Kelola Iklan** di sidebar kiri.
2. Klik **Tambah Video** dan pilih file MP4 (format video H.264, audio AAC jika ada, ukuran maksimal **128 MiB**, maksimal **24 video** per arena).
3. Atur urutan tayangan atau hapus video bila diperlukan.
4. Untuk menayangkan ke web/mobile publik, aktifkan sakelar **Siaran web** di panel Operator:
   - Saat belum ada ronde berjalan, siaran web otomatis menayangkan daftar iklan (**Mode ADS**).
   - Saat ronde dimulai, siaran web otomatis beralih ke grid kamera arena (**Mode ROUND**), dan kembali ke iklan setelah ronde berakhir.

### C. Menjalankan Ronde & Checklist
1. Buka menu **Checklist & Kontrol Ronde**.
2. Pilih **Event** dan **Ronde**, pastikan daftar juri dan peserta sudah sesuai.
3. Centang kesiapan gantangan/kamera, lalu klik **Mulai Ronde**. Timer ronde dan rotasi zona juri akan berjalan otomatis.
4. Setelah ronde selesai (atau jika perlu dihentikan lebih awal), klik **Hentikan Ronde**.

### D. Rekaman & Pengiriman WhatsApp
1. Buka menu **Rekaman & Arsip**.
2. Pilih sesi/ronde yang sudah selesai merekam, lalu jalankan upload rekaman ke cloud hingga status selesai.
3. Gunakan tombol kirim/salin tautan WhatsApp untuk membagikan hasil rekaman kepada peserta.

---

## 2. Dewan Juri (Aplikasi Desktop)

### A. Login & Tampilan Steady State
1. Masuk menggunakan akun dengan role **Juri Kepala**, **Juri Lapangan**, atau **Juri Apps**.
2. **Sebelum ronde dimulai oleh Operator (Steady State):**
   - Layar menampilkan seluruh **24 gantangan** beserta status kamera, kontrol audio, zoom, dan fokus layar penuh per gantangan.
   - Panel kiri (*Info Juri*) menampilkan nama juri dan status menunggu ronde dari operator.

### B. Saat Ronde Berjalan
1. Begitu Operator memulai ronde, layar otomatis beralih ke **Grid 3×2 (6 kamera)** sesuai **Zona** yang menjadi tugas juri saat itu (`Zona A`, `B`, `C`, atau `D`).
2. Panel kiri menampilkan **Sisa Zona** (hitung mundur) dan jadwal rotasi zona berikutnya.
3. **10 detik sebelum pindah zona**, aplikasi akan memunculkan banner peringatan (*"Bersiap pindah ke Zona ... · X detik lagi"*) disertai **peringatan suara (chime)** agar juri bersiap sebelum grid berpindah ke zona berikutnya.
4. Ketika ronde selesai, notifikasi **"Ronde selesai"** muncul di layar.

---

## 3. Administrator & Panitia (Aplikasi Web)

1. Buka alamat web (`https://dev.megaallstararena.com/admin`) dan masuk menggunakan akun **Administrator Mega Apps** (atau **Operator Mega Apps** untuk akses per arena).
2. **Kelola Data Personal & Role (`/admin/users`):**
   - Tambah/ubah akun peserta, pemilik burung, juri, koordinator, operator, atau pemilik EO.
   - Centang satu atau beberapa **Role** sesuai tugas akun (misal: `Juri Lapangan`, `Pemilik Event Organizer`, dll).
3. **Kelola Arena, Burung, Event, & Ronde:**
   - Daftarkan **Arena**, **Spesies Burung**, **Burung** (terhubung ke Pemilik Burung), serta **Event** (pilih akun dengan role `Pemilik Event Organizer`).
   - Buat **Ronde** per event dan atur penugasan juri/staf arena.
4. **Registrasi & Verifikasi Pembayaran:**
   - Catat pendaftaran tiket peserta ke ronde + nomor gantangan, unggah/periksa bukti bayar, lalu lakukan verifikasi pembayaran.

---

## 4. Penonton Publik (Web / Mobile)

1. Buka beranda web (`https://dev.megaallstararena.com`).
2. Jika lebih dari satu arena sedang siaran, pilih **Arena** yang ingin ditonton.
3. Pemutar akan otomatis menayangkan **Iklan** saat jeda antar-ronde atau **Live Grid** saat ronde berlangsung. Gunakan kontrol volume atau pilih kamera gantangan tertentu bila tersedia.
