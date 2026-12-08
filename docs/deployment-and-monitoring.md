# Panduan Tahapan Deployment & Monitoring Implementasi

Dokumen ini merangkum pelaksanaan operasional untuk **Poin 2 (Persiapan & Tahapan Deployment)** dan **Poin 4 (Monitoring Selama Masa Implementasi)** pada sistem Kicau Mania.

---

## 1. Tahapan Deployment

### A. Metodologi Deployment
Deployment menggunakan pola **Immutable Release + Atomic Symlink + Auto-Rollback** melalui GitHub Actions:
- **Cloud-App (`.github/workflows/cloud-app.yml`):**
  1. `verify`: Validasi `swagger.json` (`go generate .`), `go build`, `go vet`, `actionlint`, `shellcheck`, `check.sh`, dan uji terisolasi `acceptance.sh` (PostgreSQL 18 + Redis 7.4 + `/readyz` + rollback).
  2. `image`: Build image multi-arsitektur (`linux/amd64`, `linux/arm64`) dan push ke GHCR berdasarkan digest SHA256.
  3. `deploy`: Kirim release bundle ke `/opt/apps/kicau-mania/incoming/<sha>`, jalankan migrasi SQL pending (`.up.sql` yang belum tercatat di `state/migrations.log`), recreate container `kicau_mania_app`, dan verifikasi `/readyz`. Jika gagal, otomatis rollback ke release sebelumnya.
- **Livestream Catalog (`.github/workflows/livestream.yml`):**
  - Build image katalog multi-arena (`cmd/livestream`), validasi Compose, lalu deploy ke `/opt/apps/kicau-livestream`.
- **Object Storage SeaweedFS (`.github/workflows/storage.yml`):**
  - Validasi Compose + `deploy.sh`, lalu deploy ke `/opt/apps/kicau-seaweedfs`.
- **Web Frontend (`kicau-mania-web`):**
  - Deploy terpisah ke `/opt/apps/kicau-mania-web` (`kicau_mania_web:3000`).

Urutan rilis perubahan yang melibatkan skema baru:
`Migrasi DB (.up.sql) → Cloud-App → Livestream & Storage → Nginx Gateway → Web Frontend → Binary Desktop & Local-App`.

---

### B. Checklist Kesiapan Infrastruktur & Aplikasi

#### 1. Server Cloud / VPS
- [ ] Seluruh container aktif & sehat (`docker ps`):
  - `kicau_mania_app` (healthy, port internal `8091`)
  - `kicau_mania_db` (PostgreSQL 18, healthy)
  - `kicau-mania-redis-1` (Redis 7.4, healthy)
  - `kicau_seaweedfs` (S3 port internal `8333`, bucket `kicau-media` tersedia)
  - `kicau_mediamtx` (RTMPS `:1936`, HLS internal `:8888`)
  - `kicau_livestream_catalog` (port internal `8092`)
  - `kicau_mania_web` (port internal `3000`)
  - `global_reverse_proxy` (Nginx `:80` / `:443`, `nginx -t` sukses)
  - Observability: `kicau_alloy`, `kicau_loki`, `kicau_prometheus`, `kicau_grafana` (`127.0.0.1:3001`)
- [ ] File konfigurasi `/opt/apps/kicau-mania/app.env` (mode `600`) lengkap: `DATABASE_URL`, `REDIS_URL`, `LIVESTREAM_INGEST_URL`, `LIVESTREAM_INTERNAL_KEY`, `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`, `MEDIA_S3_BUCKET`, `MEDIA_S3_ACCESS_KEY`, `MEDIA_S3_SECRET_KEY`.
- [ ] Sertifikat TLS aktif untuk domain web & `ingest-dev.megaallstararena.com`.
- [ ] Kapasitas disk `/opt` mencukupi untuk volume database, snapshot, dan rekaman/iklan SeaweedFS (`df -h /opt`).

#### 2. PC Arena (Operator & Juri)
- [ ] Binary terbaru `local-app` (`local-app/scripts/build-local.ps1`) dan `kicau-mania-desktop` (`scripts/build.ps1`) terpasang.
- [ ] Pairing `local-app` ke arena cloud berhasil (`POST /api/v1/media/engine-pairings/:engine_id`).
- [ ] Seluruh 24 kamera RTSP gantangan terhubung dan tampil di grid Desktop.
- [ ] Koneksi internet arena menuju `rtmps://ingest-dev.megaallstararena.com:1936` stabil.

---

### C. Prosedur Uji Coba Lapangan (UAT / Dry Run)
1. **Smoke Test API & Gateway:**
   - Cek `GET /healthz` dan `GET /readyz` mengembalikan HTTP `200`.
   - Cek `GET /api/v1/media/livestream-programs` dan `GET /api/v1/media/livestream-cameras` mengembalikan JSON `{"success":true,"data":[...]}`.
2. **Uji Siaran Mode `ADS`:**
   - Di Desktop Operator, buka **Kelola Iklan** dan unggah video MP4 (H.264 + AAC, maks 128 MiB).
   - Aktifkan sakelar **Siaran web**, pastikan halaman web/mobile memutar iklan (`307` redirect ke `/kicau-media/...`).
3. **Uji Ronde & Rotasi Juri (`ROUND`):**
   - Pastikan sebelum ronde dimulai, layar Juri menampilkan **steady state 24 gantangan**.
   - Mulai ronde dari Operator → pastikan transisi ke mode `ROUND` di web (HLS `/live/.../index.m3u8` bergerak).
   - Pastikan layar Juri masuk ke grid **3×2** sesuai zona dan berbunyi **warning suara 10 detik** sebelum berpindah zona.
4. **Uji Rekaman & Upload Data:**
   - Hentikan ronde → cek daftar rekaman di **Rekaman & Arsip**, lakukan upload multipart ke cloud, dan uji tautan unduhan / WhatsApp.

---

## 2. Monitoring Selama Masa Implementasi

### A. Akses Grafana
Grafana berjalan di loopback VPS (`127.0.0.1:3001`). Buka melalui SSH tunnel dari PC operasional:
```powershell
ssh -N -L 3001:127.0.0.1:3001 -i ~/.ssh/kicau_mania root@187.124.138.204
```
Lalu buka **`http://localhost:3001`** di browser.

### B. Follow Up Jika Ada Error atau Bug
- **Log Aplikasi (Grafana → Explore → Loki):**
  - Cek seluruh response 5xx pada `cloud-app`:
    ```logql
    {container="kicau_mania_app"} | json | status >= 500
    ```
  - Cari pesan error/panic:
    ```logql
    {container="kicau_mania_app"} |~ "(?i)error|panic|fatal"
    ```
  - Gunakan nilai `requestId` dari log JSON untuk menelusuri kronologi request.
- **Tindak Lanjut Cepat:**
  - Cek juga `docker logs --tail 200 kicau_mania_app` atau `docker logs --tail 200 kicau_livestream_catalog` jika perlu pemeriksaan langsung.
  - Jika error berasal dari rilis baru yang mengganggu operasional arena, lakukan rollback ke release sebelumnya di `/opt/apps/kicau-mania/state/`.

### C. Monitoring Latency
- **API Latency (Grafana → Explore → Prometheus):**
  - Pantau metrik HTTP dari endpoint `/metrics` `cloud-app` (request duration p95/p99 dan error rate 4xx/5xx), khususnya pada endpoint `/api/v1/media/*` dan `/readyz`.
- **Resource & Network:**
  - Pantau penggunaan CPU/RAM container di VPS (`docker stats --no-stream`) serta bandwidth keluar saat penonton aktif (patokan: ~3 Mbps per penonton HLS).
  - Pantau penggunaan CPU `local-app` di PC Operator saat 24 kamera merekam dan melakukan restreaming grid secara bersamaan.

### D. Monitoring Upload Data
- **Di Desktop (Operator):** Pantau progres upload per part di menu **Rekaman & Arsip**.
- **Di Cloud / Loki:** Pantau request multipart upload:
  ```logql
  {container="kicau_mania_app"} |= "/api/v1/media/recording-uploads"
  ```
- **Di Database PostgreSQL:** Cek status aset rekaman yang masih tertunda (`UPLOADING`) vs selesai (`UPLOADED`):
  ```sql
  SELECT state, count(*), coalesce(sum(size_bytes), 0) AS total_bytes
  FROM media.recording_assets
  GROUP BY state;
  ```
- **Kapasitas Storage SeaweedFS:** Pantau sisa ruang disk (`/opt`) secara berkala (`df -h /opt`).
