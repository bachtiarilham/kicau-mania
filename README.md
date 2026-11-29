# Kicau Mania

Sistem ekosistem terpadu pengelolaan kompetisi burung berkicau, penayangan live stream multi-kamera arena, perekaman presisi, dan penjurian digital.

Ekosistem Kicau Mania terdiri dari empat komponen utama.
1. **`cloud-app`**: Backend API terpusat untuk autentikasi, manajemen turnamen, jadwal ronde, penjurian, registrasi peserta, dan sinkronisasi media (Port `8080`).
2. **`local-app`**: Edge Media Engine yang berjalan di komputer arena lokal untuk relay RTSP (MediaMTX), analisis audio, restreaming, perekaman MKV H.265/HEVC, dan upload multipart terisolasi (Port `8090`).
3. **`kicau-mania-desktop`** adalah aplikasi Windows untuk Superadmin, Operator, dan Juri. Superadmin dan Operator dapat melihat 24 gantangan serta rekaman lokal. Superadmin juga dapat mengakses Arsip Cloud dan pengaturan. Operator mengontrol ronde, sedangkan Juri memakai monitor 3×2.
4. **`kicau-mania-web`** menampilkan siaran publik dan panel Admin/Operator untuk event, ronde, peserta, serta data master.

---

## 1. Komponen Ekosistem

| Komponen | Peran & Tanggung Jawab | Port Default | Panduan |
| :--- | :--- | :--- | :--- |
| **`cloud-app`** | API PostgreSQL, sesi Cloud, pengelolaan lomba, penjurian, arsip rekaman, dan katalog siaran publik. | `8080` | [README cloud-app](cloud-app/README.md) |
| **`local-app`** | Edge Media Engine: RTSP ingest (MediaMTX), audio metering (FFmpeg PCM), stream copy H.265, storage segmen & upload worker. | `8090` | [README local-app](local-app/README.md) |
| **`kicau-mania-desktop`** | Aplikasi Windows untuk live dan rekaman, kontrol ronde, serta monitor Juri. | `9245` (Vite dev) | [README desktop](../../wails/kicau-mania-desktop/README.md) |
| **`kicau-mania-web`** | Siaran HLS publik dan pengelolaan lomba melalui Cloud API. | `5173` (Vite dev) | [README web](../../sveltekit/kicau-mania-web/README.md) |
| **`agent-ctl`** | Status layanan, pemeriksaan otomatis, dan laporan verifikasi. | — | [Perintah CLI](#3-kontrol-operasional-agent-ctl-cli) |

---

## 2. Arsitektur Bersih (Clean Architecture)

Seluruh komponen backend Go (`cloud-app`, `local-app`, dan `kicau-mania-desktop`) mengadopsi standar **Vertical Slice (Domain-First Modular Monolith)**:
```
internal/
├── <domain-a>/
│   ├── model/         # Entitas data, DTO, dan konstanta domain
│   ├── repository/    # Database store / driver persistensi lokal
│   ├── gateway/       # Adapter HTTP/WebSocket ke layanan eksternal
│   ├── usecase/       # Logika bisnis inti (independen dari transport/UI)
│   └── delivery/      # Transport handler (REST Gin / Wails RPC)
├── infra/             # Shared low-level adapters (FFmpeg, MediaMTX, Logger, S3)
└── app/               # Composition root & lifecycle wiring
```

### Domain Utama:
- **`local-app`**: `camera`, `recording`, `streaming`, `cloud` + `infra/` (`ffmpeg`, `mediamtx`, `media`, `logger`, `storage`, `runtime`, `network`).
- **`cloud-app`**: `identity`, `competition`, `asset`, `media` + `infra/` (`database`, `logger`, `storage`).
- **`kicau-mania-desktop`**: `auth`, `config`, `engine`, `player`, `recording` + `bindings/`, `container/`, `app/`.

---

## 3. Kontrol Operasional: `agent-ctl` CLI

Pengontrolan proses, pengujian otomatis, dan audit verifikasi sistem dilakukan secara terpusat melalui binary mandiri: **`bin/agent-ctl.exe`**.

```powershell
# 1. Cek status seluruh service (cloud, edge, desktop)
bin\agent-ctl.exe status

# 2. Verifikasi automated unit tests & AST rules
bin\agent-ctl.exe verify cloud --no-smoke
bin\agent-ctl.exe verify edge --no-smoke
bin\agent-ctl.exe verify desktop --no-smoke

# 3. Kontrol proses service
bin\agent-ctl.exe start edge
bin\agent-ctl.exe stop edge

# 4. Generate laporan bukti kerja terverifikasi (Evidence Report)
bin\agent-ctl.exe evidence edge --no-smoke
```

---

## 4. Rujukan Peta Fitur (Feature Maps)

Sebelum menambahkan atau memodifikasi interaksi bisnis atau UI/API, konsultasikan dokumen spesifikasi pada folder `feature-map/`:
- **Desktop** [Peta fitur](../../wails/kicau-mania-desktop/feature-map/README.md)
  - `01-auth-and-session.md`
  - `02-operator-console.md`
  - `03-juri-hud.md`
  - `04-recordings-and-whatsapp.md`
  - `05-desktop-settings.md`
- **Cloud Backend API**: `cloud-app/feature-map/`
- **Edge Media Engine**: `local-app/feature-map/`

---

## 5. Dokumentasi Terkait

- **[Indeks Dokumentasi Lengkap](docs/README.md)**: Rujukan integrasi, diagram interaksi, dan catatan arsitektur.
- **[Panduan Integrasi Local-Cloud](docs/integration.md)**: Alur pairing, binding sesi ronde, dan upload rekaman.
- **[Aturan Pengembang (GEMINI.md)](GEMINI.md)**: Aturan Clean Architecture, Zero-Comment Rule, dan protokol verifikasi agen.
