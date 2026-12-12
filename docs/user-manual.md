# Simple User Manual — Kicau Mania

Panduan penggunaan singkat untuk masing-masing peran pengguna di aplikasi **Web**, **Desktop Operator**, dan **Desktop Juri**.

---

## 0. Pasang Desktop Windows sesuai peran PC

Jalankan `KicauMania-Setup-<versi>-x64.exe`, lalu pilih **Peran PC** sesuai fungsi komputer.

| Peran PC | Pilihan installer | Saat Desktop dibuka |
| --- | --- | --- |
| Server yang menangani kamera dan rekaman arena | **Server Arena — jalankan Desktop dan Local App** | Desktop memakai Local App yang sudah berjalan atau menyalakannya di latar belakang. |
| PC juri atau PC lain yang memakai server arena | **PC Juri — sambungkan ke Server Arena** | Installer memasang Desktop saja. Desktop menyambung ke IP Server Arena yang disimpan. |

- **Server Arena baru** bisa mengosongkan **Folder Local App lama**. Setelah pemasangan, Superadmin menyiapkan NVR, CCTV, IP Server Arena, dan IP juri melalui **Pengaturan Arena**.
- **Server Arena yang sudah dipakai** memilih folder berisi `.env` dan `local-server.exe`. Executable juga bisa berada di subfolder `bin`. Gunakan akun Windows yang sama agar pengaturan, pairing, dan rekaman lama tetap dapat digunakan.
- **PC Juri** mengisi IP Server Arena. Port bawaan API **8090** dan RTSP **8554** dapat diubah saat pemasangan. Jika server sedang offline, alamat tetap tersimpan.
- Buka **Kicau Mania** dari Start Menu. Untuk mengubah koneksi, buka **Server → Ubah** pada layar masuk, pilih **Mode Local App di PC ini**, lalu klik **Simpan** dan buka ulang Desktop. Mode lokal memerlukan paket gabungan atau folder Local App lama yang lengkap.
- Local App tetap berjalan saat Desktop ditutup. Rekaman, upload, akses juri, dan siaran tetap ditangani oleh Server Arena. Jika startup gagal, lihat status koneksi dan lokasi log pada layar masuk.

---

## 1. Operator Arena (Aplikasi Desktop)

### A. Login & Pairing Arena
1. Buka aplikasi **Kicau Mania Desktop**, masuk menggunakan akun dengan role **Operator Mega Apps**.
2. Jika PC belum terhubung ke arena cloud, pilih menu pairing / pilih arena yang aktif, lalu klik **Pair**.
3. Pastikan indikator di kiri bawah menunjukkan **Engine terhubung** dan kamera gantangan (`G01`–`G24`) tampil pada **Live Streaming 24 Gantangan**.

### B. CCTV Overview & Video Siaran

1. Superadmin membuka **Pengaturan Arena → CCTV → CCTV Overview Arena**, mengisi IP dan URL RTSP kamera, menjalankan **Tes Video**, lalu menyimpan konfigurasi.
2. Operator mengaktifkan **Siaran web**. Overview menjadi tayangan utama. Grid 24 gantangan muncul di bawahnya saat ronde berjalan, termasuk ketika overview sedang offline.
3. Di **Kelola Video Siaran**, klik **Tambah video MP4** untuk mengunggah iklan, video sambutan, atau profil perusahaan. Gunakan H.264 dengan audio AAC opsional, maksimal **128 MiB** per file dan **24 video** per arena.
4. Klik **Putar** untuk menayangkan satu video sekali, atau **Putar Playlist** untuk mengulang seluruh daftar sesuai urutan. Video tampil di layar utama. Klik **Kembali ke Overview** untuk menghentikannya kapan saja.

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
1. Masuk menggunakan akun dengan role **Juri Kepala**, **Juri Lapangan**, atau **Juri Monitor**.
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
3. Layar atas menampilkan **CCTV Overview Arena** atau video yang dimulai operator. Penonton yang baru bergabung mengikuti posisi tayangan yang sedang berjalan.
4. Saat ronde aktif, layar bawah menampilkan **grid 24 gantangan**. Pilih satu gantangan untuk membuka fokus kualitas tinggi jika tersedia. Suara mengikuti layar utama sampai stream fokus siap.
