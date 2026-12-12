# Simple Technical Documentation — Kicau Mania

Dokumen ini merupakan referensi teknis ringkas sistem Kicau Mania (Cloud API, Edge Engine, Web, Desktop, dan Infrastruktur VPS).

---

## 1. Arsitektur Ringkas

```text
[PC Arena]
  24 gantangan + 1 overview ──► local-app ──► RTMPS :1936 ──► MediaMTX (VPS)
                          ▲                                           │
                          │ Local HTTP/WS                             ▼ HLS :8888
                 kicau-mania-desktop                         global_reverse_proxy (Nginx :443)
                 (Desktop Server Arena)                              │
                          │                                           ├──► /api/v1/*      ──► kicau_mania_app (:8091)
                          │ HTTPS                                     ├──► /kicau-media/* ──► kicau_seaweedfs (:8333)
                          └──────────────────► Nginx :443 ────────────├──► /live/*        ──► MediaMTX / Catalog (:8092)
                                                                      └──► /              ──► kicau_mania_web (:3000)

[PC Juri / Desktop klien]
  kicau-mania-desktop ──► API LAN Server Arena :8090 + RTSP :8554

[Data & Observability di VPS]
  kicau_mania_app ──► PostgreSQL 18 (kicau_mania_db)
                  ──► Redis 7.4 (kicau-mania-redis-1)
                  ──► SeaweedFS S3 (kicau_seaweedfs)
  kicau_alloy ──► Loki (Log) & Prometheus (Metrics) ──► Grafana (127.0.0.1:3001)
```

---

### Startup Local App di Windows

- `engine_mode=local` mengaktifkan startup pada Server Arena. Desktop memeriksa `GET /api/v1/local/status`, memakai Local App yang sudah merespons, atau menyalakan satu proses di latar belakang. Launcher mengunci startup per port API, memeriksa benturan port API dan RTSP, lalu menunggu respons startup hingga sekitar 25 detik.
- `engine_mode=connect` memakai alamat API dan RTSP yang tersimpan. Konfigurasi lama dengan mode kosong juga memakai perilaku ini, termasuk jika alamatnya localhost. Local App tetap berjalan setelah Desktop ditutup.
- Pengaturan Desktop disimpan per akun Windows di `%LOCALAPPDATA%\KicauManiaCCTV\desktop.json`. Instalasi baru mode lokal memakai binary paket dan direktori kerja `%LOCALAPPDATA%\KicauManiaCCTV\LocalApp`. Jika pengguna memilih folder lama, Desktop menjalankan binary dan `.env` dari folder tersebut. Gunakan akun Windows pemilik kredensial DPAPI.
- Local App memakai `ENGINE_ACCESS_MODE=lan`. Port `HTTP_ADDR` dan `RTSP_ADDR` harus cocok dengan alamat Desktop. Setup baru memulai keduanya di loopback. Konfigurasi IP arena dan daftar IP juri mengatur akses LAN. Log startup ada di `logs/desktop-startup.log` di direktori kerja Local App.

### Jalur media publik

- Kanal `arena-overview` memiliki publisher RTMPS sendiri selama **Siaran web** aktif. Video operator mengambil alih layar atas melalui metadata tayangan, sementara publisher overview terus berjalan.
- Local App menyusun satu stream mosaic dari maksimal 24 gantangan selama ronde. Web mengambil potongan dari mosaic dan meminta stream kualitas tinggi saat penonton membuka satu gantangan.

---

## 2. Daftar Layanan & Direktori di VPS (`187.124.138.204`)

| Komponen | Container | Port / Jaringan | Direktori Konfigurasi |
| :--- | :--- | :--- | :--- |
| **Cloud Backend API** | `kicau_mania_app` | `8091` (`internal_net`, `web_gateway`) | `/opt/apps/kicau-mania/` |
| **Database** | `kicau_mania_db` | `127.0.0.1:5432` (`internal_net`) | `/opt/apps/kicau-mania/data/postgres18` |
| **Cache / Readiness** | `kicau-mania-redis-1` | `6379` (`internal_net`) | `/opt/apps/kicau-mania/data/redis` |
| **Object Storage (S3)** | `kicau_seaweedfs` | `8333` (`web_gateway`) | `/opt/apps/kicau-seaweedfs/` |
| **Media Ingest & HLS** | `kicau_mediamtx` | `1936` (RTMPS), `8888` (HLS internal) | `/opt/apps/kicau-livestream/` |
| **Livestream Catalog** | `kicau_livestream_catalog` | `8092` (`web_gateway`) | `/opt/apps/kicau-livestream/` |
| **Web Frontend** | `kicau_mania_web` | `3000` (`web_gateway`) | `/opt/apps/kicau-mania-web/` |
| **Reverse Proxy & TLS** | `global_reverse_proxy` | `80`, `443` | `/opt/infra/nginx/conf.d/frontends.conf` |
| **Observability** | `kicau_grafana`, `kicau_loki`, `kicau_prometheus`, `kicau_alloy` | Grafana `127.0.0.1:3001` | `/opt/apps/kicau-mania/` |

---

## 3. Skema Role & Autentikasi
- **Login 2-Langkah:** `POST /api/v1/auth/login` → `POST /api/v1/auth/select-scope` → menerbitkan opaque access token (Bearer, 15 menit) dan refresh cookie HttpOnly (maks 30 hari).
- **Engine Auth (`local-app`):** `POST /api/v1/media/engine-pairings/:engine_id` menerbitkan token khusus engine (`EngineAuth`).
- **Role di `iam.roles`:**
  - `PEMILIK_BURUNG`, `PESERTA_LOMBA`, `JURI_KEPALA`, `JURI_LAPANGAN`, `JURI_MONITOR`, `KOORDINATOR`, `OPERATOR_MEGA_APPS`, `ADMINISTRATOR_MEGA_APPS`, `PEMILIK_EVENT_ORGANIZER`, `SUPERADMIN`.

---

## 4. Referensi Endpoint Utama

- **Health & Dokumentasi API:**
  - `GET /healthz`, `GET /readyz`
  - `GET /api/docs/` (Swagger UI) & `GET /api/docs/doc.json`
- **Livestream Publik (Web/Mobile, tanpa token):**
  - `GET /api/v1/media/livestream-programs` — Katalog per arena. `primary.overview_url` berisi playlist HLS bila overview siap. Web membuka URL pada jalur `/live/a-<arena>-e-<engine>-web-overview-<instance>/index.m3u8` melalui gateway HLS yang sama. `primary` juga memuat jadwal video dan `server_time_ms` membantu menyelaraskan posisi tayangan. `stream_url` tingkat program adalah HLS mosaic selama `ROUND`, dengan `audio_metrics_url` bila tersedia.
  - `GET /api/v1/media/livestream-programs/:arena/ads/:id` — Redirect `307` ke presigned URL MP4 di SeaweedFS (`/kicau-media/...`).
  - `GET /api/v1/media/livestream-cameras` — Katalog kamera gantangan (`stream_url` HLS & `snapshot_url` JPEG).
- **Operasional Engine (`EngineAuth`):**
  - `PUT /api/v1/media/livestream-programs/current` — Heartbeat program dan pembaruan grant RTMPS untuk overview, mosaic, dan fokus.
  - `PUT /api/v1/media/livestream-programs/current/primary` — Ubah tayangan utama ke `OVERVIEW`, `VIDEO`, atau `PLAYLIST`. Desktop mengirim perintah lewat `POST /api/v1/desktop/livestream/primary` ke Local App. Kedua endpoint mengendalikan tayangan.
  - `POST /api/v1/media/livestream-programs/current/ads` & `GET/PUT .../ad-playlist` — Unggah & atur playlist iklan.
  - `POST /api/v1/media/livestream-sessions` — Buat grant publish RTMPS (`media.live_grants`).
  - `POST /api/v1/media/recording-uploads`, `POST .../parts`, `PUT .../completion` — Upload multipart rekaman ke S3.

---

## 5. Operasional & Troubleshooting Cepat
- **Cek status & log service di VPS:**
  ```bash
  docker ps
  docker logs --tail 100 kicau_mania_app
  docker logs --tail 100 kicau_livestream_catalog
  ```
- **Validasi & reload Nginx:**
  ```bash
  docker exec global_reverse_proxy nginx -t && docker exec global_reverse_proxy nginx -s reload
  ```
- **Migrasi database manual:**
  ```bash
  docker stop kicau_mania_app
  bash /opt/scripts/db/migrate.sh /path/to/022_migration.up.sql
  ```
- **Jika upload/playback iklan mengembalikan `503`:**
  - Pastikan container `kicau_seaweedfs` berjalan, bucket `kicau-media` ada, dan variabel `MEDIA_S3_*` terisi di `/opt/apps/kicau-mania/app.env`.
