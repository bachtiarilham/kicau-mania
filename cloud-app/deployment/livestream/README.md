# Livestream publik di VPS dev

## Mode multi-arena

1. Deploy cloud-app beserta migrasi 017. Tambahkan `LIVESTREAM_INGEST_URL=rtmps://ingest-dev.megaallstararena.com:1936` dan `LIVESTREAM_INTERNAL_KEY` acak minimal 32 karakter ke konfigurasi environment cloud-app. Deploy ulang atau recreate service cloud-app agar environment dimuat.
2. Isi `livestream.env` dengan `LIVESTREAM_INTERNAL_KEY` yang sama. Simpan file ini di direktori stack livestream. Pertahankan konfigurasi dan file data pilot lama untuk rollback. Jalankan setelah sesi pilot lama berhenti.

   ```bash
   docker compose -f compose.yml -f compose.multiarena.yml config --quiet
   docker compose -f compose.yml -f compose.multiarena.yml up -d --build --force-recreate
   curl -fsS https://dev.megaallstararena.com/api/v1/public/livestreams
   ```

3. Pasang Local App dan desktop yang baru pada dua PC arena. Pair masing-masing PC ke arena cloud yang benar, lalu mulai sesi dengan **Siaran publik** dicentang. Kamera yang disertakan sesi muncul setelah MediaMTX menerima video. Tidak perlu menambah entri arena atau akun publisher di VPS.
4. Deploy frontend dan verifikasi pemilih arena, perpindahan kamera, status offline setelah stop, dan pemutusan publisher setelah pairing dicabut. Untuk rollback, pulihkan frontend pilot dan jalankan `docker compose -f compose.yml up -d --force-recreate`. Volume snapshot tetap tersedia.

## Mode pilot dengan katalog statis

MediaMTX menerima RTMPS dari arena di port TCP 1936. Nginx menyajikan HLS melalui HTTPS. Sidecar Go membaca status MediaMTX dan menjalankan FFmpeg untuk mengambil snapshot. Service ini memiliki deployment terpisah dari cloud-app dan SvelteKit.

## Siapkan gateway dan ingest

1. Arahkan DNS-only `ingest-dev.megaallstararena.com` ke VPS dan buka TCP 1936. Simpan salinan konfigurasi gateway, lalu pasang perubahan `nginx.conf` dan `frontends.conf` dari repo, lalu jalankan `docker exec global_reverse_proxy nginx -t` dan reload Nginx.
2. Terbitkan sertifikat untuk ingest dari direktori `/opt/infra`. Isi email operasional jika Certbot memintanya.

   ```bash
   docker compose --profile tools run --rm certbot-tool certonly --webroot \
     -w /var/www/acme -d ingest-dev.megaallstararena.com
   ```

3. Tempatkan source cloud-app pada VPS. Dari `cloud-app/deployment/livestream`, salin `cameras.json.example` ke `cameras.json` dan `mediamtx.yml.example` ke `mediamtx.yml`. Pada Compose `.env`, set `INGEST_HOST=ingest-dev.megaallstararena.com`. Isi kredensial publisher acak yang berbeda untuk setiap channel. Pertahankan urutan kamera yang diinginkan pada `cameras.json`. Volume Docker `snapshots` menyimpan JPEG terakhir.
4. Jalankan Compose dan cek katalog sebelum merilis frontend.

   ```bash
   docker compose config --quiet
   docker compose up -d --build
   docker compose logs --tail 50
   curl -fsS https://dev.megaallstararena.com/api/v1/public/livestreams
   ```

Port HLS dan Control API MediaMTX hanya di jaringan Docker. Untuk sertifikat ingest yang diperbarui, restart service `mediamtx` di luar jam siaran agar memakai sertifikat baru.

## Sambungkan local-app

Simpan target di konfigurasi arena, dengan ID channel dan password yang sesuai. Contoh bentuk nilai `RESTREAM_TARGETS_JSON`:

```json
{
  "public-gantangan01": "rtmps://ingest-dev.megaallstararena.com:1936/gantangan01?user=publisher_gantangan01&pass=PASSWORD"
}
```

Gunakan password acak yang aman untuk URL atau lakukan URL encoding. Restart local-app setelah mengganti konfigurasi. Feed lokal memakai HEVC. Alias `public-<id-kamera>` mengirim H.264 melalui RTMPS, memakai AAC bila ada audio, dan membuat keyframe sekitar dua detik.

Kirim payload berikut ke `POST /api/v1/media/sessions` melalui akses kontrol lokal yang sudah tersedia, atau sebagai payload perintah cloud `media.session.start`. Sesuaikan ID channel sumber dengan konfigurasi local-app.

```json
{
  "id": "pilot-01",
  "channels": ["gantangan01"],
  "restreams": [{"channel_id": "gantangan01", "target": "public-gantangan01"}]
}
```

Untuk pilot lewat API, mulai sesi dengan payload tersebut. Desktop mengisi `restreams` untuk kamera yang memiliki alias `public-<id-kamera>` saat opsi **Siaran publik** aktif. Tambah kamera kedua dengan path MediaMTX, kredensial, entri katalog, dan alias target tersendiri.

## Verifikasi dan rollback

- Dari jaringan seluler, cek putar otomatis tanpa suara di Safari dan Chrome. Pilih kamera kedua dan pastikan permintaan playlist serta segmen kamera lama berhenti. Kamera lain hanya memuat JPEG. Hentikan lalu mulai kembali sesi dan cek bahwa pilihan kamera tetap, foto bertahan ketika offline, dan video pulih.
- Uji kredensial salah pada pilot. Periksa snapshot lagi setelah restart katalog. Saat uji beban, catat bandwidth keluar, CPU, RAM, serta latensi API. Sebagai patokan, 100 penonton pada 3 Mbps memakai sekitar 300 Mbps atau 135 GB per jam sebelum overhead.
- Untuk rollback, pulihkan frontend dan konfigurasi gateway sebelumnya, jalankan tes konfigurasi dan reload Nginx, lalu jalankan `docker compose down` dari direktori livestream untuk menghentikan stack. Pertahankan volume snapshot.
