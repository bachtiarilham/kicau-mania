# Livestream publik di VPS dev

## Siaran web dengan iklan

1. Deploy cloud-app dengan migrasi `021_livestream_program.up.sql`, image yang menyertakan `ffprobe`, dan ukuran tmpfs dari Compose terbaru. Bucket media perlu izin PutObject, GetObject, dan DeleteObject pada prefiks `livestream-ads/`.
2. Perbarui stack katalog multi-arena dan konfigurasi Nginx. Jalankan `nginx -t` sebelum reload. Pastikan `/api/v1/media/livestream-programs` mengembalikan `{"success":true,"data":[]}` ketika siaran OFF. Katalog per kamera tersedia di `/api/v1/media/livestream-cameras`.
3. Rilis web, Local App, dan desktop dari versi yang kompatibel. Setelah pairing, buka **Kelola Iklan** di sidebar Operator dan tambahkan MP4 H.264 dengan audio AAC jika ada. Maksimum 128 MiB per video dan 24 video per arena. Sakelar **Siaran web** berada di panel Operator dan kembali OFF setelah Local App restart.
4. Uji iklan, putar satu ronde, cek playlist HLS grid, lalu pastikan iklan kembali saat ronde selesai. Matikan siaran saat ronde lain masih merekam dan pastikan tayangan publik berhenti. Periksa autoplay di Chrome dan Safari, serta CPU Local App saat 24 kamera merekam dan masuk ke grid bersamaan.

## Cutover rute media v1 di dev

1. Siapkan versi cloud-app, katalog livestream, web, Local App, dan desktop yang mendukung rute media v1 yang baru. Catat image yang sedang dipakai dan simpan konfigurasi gateway serta binary desktop dan Local App sebelumnya. Jadwalkan cutover saat sesi rekaman dan publish sudah berhenti.
2. Rilis cloud-app dan katalog dari commit backend yang sama. Pasang `infra/nginx/conf.d/frontends.conf` dari bundel rilis cloud-app ke `/opt/infra/nginx/conf.d/frontends.conf`. Jalankan `docker exec global_reverse_proxy nginx -t` sebelum `docker exec global_reverse_proxy nginx -s reload`. Rilis web dan pasang binary Local App serta desktop dalam jendela yang sama.
3. Periksa `/readyz` dan `/api/docs/doc.json`, lalu panggil `GET /api/v1/media/livestream-programs` dan `GET /api/v1/media/livestream-cameras` tanpa token. Pastikan rute lama mengembalikan 404. Uji pairing, upload iklan, redirect 307, perpindahan ADS ke ROUND sampai HLS tampil, upload dan unduh rekaman, serta tautan rekaman yang dibagikan.
4. Jika pemeriksaan gagal, pulihkan image dan binary sebelumnya bersama konfigurasi Nginx sebelumnya. Ulangi tes konfigurasi sebelum reload. Pertahankan volume data dan snapshot ketika mengembalikan versi aplikasi.

## Mode multi-arena

1. Siapkan migrasi `017_public_livestream.up.sql` sesuai [runbook VPS](../devops_runbook.md). Tambahkan `LIVESTREAM_INGEST_URL=srt://ingest-dev.megaallstararena.com:8890`, `LIVESTREAM_INTERNAL_KEY` acak minimal 32 karakter, dan `LIVESTREAM_SRT_PASSPHRASE` acak 32–79 karakter ke `/opt/apps/kicau-mania/app.env`. Gunakan passphrase terpisah dari internal key; nilai heksadesimal acak 32 byte sesuai. `LIVESTREAM_SRT_LATENCY_MS` default 200 dan dapat disesuaikan setelah mengukur RTT dan loss. Buka UDP 8890 pada firewall VPS dan pastikan DNS ingest mengarah langsung ke VPS. Uji endpoint internal sebelum mengganti stack pilot. Jadwalkan penggantian cloud-app, katalog, MediaMTX dan Local App bersama saat siaran publik berhenti.

   ```bash
   docker exec kicau_mania_app sh -ec '
     test -n "$LIVESTREAM_INGEST_URL"
     test "${#LIVESTREAM_INTERNAL_KEY}" -ge 32
     test "${#LIVESTREAM_SRT_PASSPHRASE}" -ge 32
     wget -q -O /dev/null \
       --header="X-Livestream-Key: $LIVESTREAM_INTERNAL_KEY" \
       http://127.0.0.1:8091/internal/livestream/cameras
   '
   ```

2. Isi `livestream.env` dengan `LIVESTREAM_INTERNAL_KEY` yang sama dan `.env` stack dengan `LIVESTREAM_SRT_PASSPHRASE` yang sama dengan cloud-app. Lindungi kedua file dengan mode 600. MediaMTX membuka UDP 8890, menerapkan passphrase untuk publisher, dan menyajikan LL-HLS. `SRT_MIN_LATENCY` default `120ms`; sesuaikan bersama `LIVESTREAM_SRT_LATENCY_MS` hanya setelah pengukuran jaringan. RTMPS dinonaktifkan untuk stack multi-arena. Jalankan dari direktori stack setelah sesi pilot lama berhenti.

   ```bash
   docker compose -f compose.yml -f compose.multiarena.yml config --quiet
   docker compose -f compose.yml -f compose.multiarena.yml up -d --build --force-recreate
   curl -fsS https://dev.megaallstararena.com/api/v1/media/livestream-cameras
   ```

   Katalog multi-arena mengembalikan `{"success":true,"data":[]}` saat tidak ada arena yang sedang live. Entri statis seperti `gantangan01` tanpa `arena_id` menandakan stack pilot masih melayani request. HTTP 503 berarti katalog gagal membaca cloud-app atau MediaMTX. Cek `docker compose -f compose.yml -f compose.multiarena.yml logs --tail 50 catalog`.

3. Pasang Local App yang mendukung SRT dan pastikan `ffmpeg -protocols` mencantumkan `srt`. Pair satu PC operator ke arena cloud dev untuk uji awal. Pastikan kamera bisa dipratinjau di Desktop, centang **Siaran publik**, lalu mulai sesi. Tunggu sampai Desktop menampilkan minimal satu relay publik aktif. `LIVESTREAM_GRID_FPS` pada Local App default 30 dan dapat disesuaikan dengan FPS asli kamera serta kapasitas encoding setelah pengukuran. Jalankan beban overview, mosaic, focus dan perekaman secara bersamaan. Catat FPS, frame drop, CPU, durasi segmen, dan latensi kamera-ke-pemutar.
4. Baca katalog lagi. Pilih entri dengan `is_live: true` dan gunakan nilai `stream_url` dari respons.

   ```bash
   stream_url='/live/a-1-e-2-gantangan01/index.m3u8' # Ganti dengan nilai dari katalog.
   curl -fsSL "https://dev.megaallstararena.com$stream_url"
   ```

   Playlist harus diawali `#EXTM3U`; buka media playlist untuk memastikan bagian LL-HLS (`#EXT-X-PART`) dan durasi segmen. Buka beranda web dan pastikan video bergerak. Uji Chrome, Safari, dan mobile yang sudah terpasang. Setelah stop, pastikan arena hilang dari katalog. Ulangi dengan PC arena kedua untuk memeriksa pemilih arena dan perpindahan kamera.
5. Untuk rollback, pulihkan frontend pilot dan jalankan `docker compose -f compose.yml up -d --force-recreate`. Volume snapshot tetap tersedia.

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
   curl -fsS https://dev.megaallstararena.com/api/v1/media/livestream-cameras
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
