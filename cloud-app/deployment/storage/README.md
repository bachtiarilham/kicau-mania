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
