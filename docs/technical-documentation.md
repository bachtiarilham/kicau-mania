# Simple Technical Documentation — Kicau Mania

Dokumen ini merupakan referensi teknis ringkas sistem Kicau Mania (Cloud API, Edge Engine, Web, Desktop, dan Infrastruktur VPS).

---

## 1. Arsitektur Ringkas

```text
[PC Arena]
  24 Kamera RTSP ──► local-app (Edge Engine) ──► RTMPS :1936 ──► MediaMTX (VPS)
                          ▲                                           │
                          │ Local HTTP/WS                             ▼ HLS :8888
                 kicau-mania-desktop                         global_reverse_proxy (Nginx :443)
                 (Operator & Juri HUD)                                │
                          │                                           ├──► /api/v1/*      ──► kicau_mania_app (:8091)
                          │ HTTPS                                     ├──► /kicau-media/* ──► kicau_seaweedfs (:8333)
                          └──────────────────► Nginx :443 ────────────├──► /live/*        ──► MediaMTX / Catalog (:8092)
                                                                      └──► /              ──► kicau_mania_web (:3000)

[Data & Observability di VPS]
  kicau_mania_app ──► PostgreSQL 18 (kicau_mania_db)
                  ──► Redis 7.4 (kicau-mania-redis-1)
                  ──► SeaweedFS S3 (kicau_seaweedfs)
  kicau_alloy ──► Loki (Log) & Prometheus (Metrics) ──► Grafana (127.0.0.1:3001)
```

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
  - `PEMILIK_BURUNG`, `PESERTA_LOMBA`, `JURI_KEPALA`, `JURI_LAPANGAN`, `JURI_APPS`, `KOORDINATOR`, `OPERATOR_MEGA_APPS`, `ADMINISTRATOR_MEGA_APPS`, `PEMILIK_EVENT_ORGANIZER`, `SUPERADMIN`.

---

## 4. Referensi Endpoint Utama

- **Health & Dokumentasi API:**
  - `GET /healthz`, `GET /readyz`
  - `GET /api/docs/` (Swagger UI) & `GET /api/docs/doc.json`
- **Livestream Publik (Web/Mobile, tanpa token):**
  - `GET /api/v1/media/livestream-programs` — Status siaran per arena (`mode: "ADS"` dengan daftar `ads[].url`, atau `mode: "ROUND"` dengan `stream_url` HLS dan `audio_metrics_url`).
  - `GET /api/v1/media/livestream-programs/:arena/ads/:id` — Redirect `307` ke presigned URL MP4 di SeaweedFS (`/kicau-media/...`).
  - `GET /api/v1/media/livestream-cameras` — Katalog kamera gantangan (`stream_url` HLS & `snapshot_url` JPEG).
- **Operasional Engine (`EngineAuth`):**
  - `PUT /api/v1/media/livestream-programs/current` — Heartbeat status `ADS`/`ROUND` ke `media.live_programs`.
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
