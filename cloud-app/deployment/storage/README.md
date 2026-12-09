# Object Storage (SeaweedFS S3) di VPS dev

1. Buat direktori `/opt/apps/kicau-seaweedfs` (mode `700`). Salin `s3.json.example` menjadi `/opt/apps/kicau-seaweedfs/s3.json` (mode `644` agar dapat dibaca user container) dan isi `accessKey` serta `secretKey` acak.
2. Setelah container `kicau_seaweedfs` berjalan, buat bucket `kicau-media`:
   ```bash
   printf "s3.bucket.create -name kicau-media\nexit\n" | docker exec -i kicau_seaweedfs weed shell
   ```
3. Pastikan `/opt/infra/nginx/conf.d/frontends.conf` meneruskan `location ^~ /kicau-media/` ke `kicau_seaweedfs:8333` tanpa mengubah URI atau header `Host`.
4. Isi variabel berikut di `/opt/apps/kicau-mania/app.env` (mode `600`) dan restart `kicau_mania_app`:
   - `MEDIA_S3_ENDPOINT=https://dev.megaallstararena.com`
   - `MEDIA_S3_REGION=us-east-1`
   - `MEDIA_S3_BUCKET=kicau-media`
   - `MEDIA_S3_ACCESS_KEY=<accessKey dari s3.json>`
   - `MEDIA_S3_SECRET_KEY=<secretKey dari s3.json>`

Bukti bayar disimpan pada prefix privat `registration-proofs/`. Kredensial Cloud harus memiliki izin baca, tulis, dan hapus pada prefix ini. PostgreSQL menyimpan URL `s3://`, sedangkan klien membaca gambar melalui endpoint Cloud yang memeriksa hak akses arena.


## Retensi rekaman lomba

1. Terapkan migrasi `028_recording_retention` dan rilis cloud serta web dalam jendela rilis yang sama agar tautan WhatsApp lama beralih ke portal peserta. Batas akses berjalan 120 jam sejak upload meskipun penghapusan fisik belum diaktifkan.
2. Pada database target, periksa jumlah unggahan lama yang sudah kedaluwarsa sebelum mengaktifkan penghapusan.

   ```sql
   SELECT count(*) AS pending_purge
   FROM media.recording_assets
   WHERE state = 'UPLOADED' AND expires_at <= now() AND purged_at IS NULL;
   ```

3. Pastikan bucket rekaman privat dengan versioning nonaktif, lalu set `MEDIA_RECORDING_PURGE_ENABLED=true` di lingkungan cloud yang sudah diperiksa dan restart aplikasi. Worker memeriksa aset kedaluwarsa saat mulai dan setiap menit. Pantau log `recordings still pending purge` dan ulangi kueri sampai antrean bersih.
4. Di staging, uji satu aset kedaluwarsa yang memiliki file asli dan versi MP4. Pastikan kedua objek sudah hilang, `purged_at` terisi, dan contoh bukti pembayaran masih bisa dibuka melalui API.

Konversi rekaman MKV menggunakan direktori temporer kontainer dan menulis MP4 ke `recording-previews/`. Retensi rekaman berlaku untuk file yang tercatat pada `media.recording_assets`.
