# Indeks Dokumentasi Kicau Mania

Dokumen ini merupakan panduan navigasi dan peta dokumentasi teknis untuk ekosistem Kicau Mania.

---

## 1. Panduan Arsitektur & Spesifikasi Fitur

### A. Panduan Utama & Aturan Repositori
- **[README Proyek Utama](../README.md)**: Gambaran menyeluruh ekosistem (`cloud-app`, `local-app`, `desktop`, `agent-ctl`).
- **[Aturan Pengembang & AI Agent (GEMINI.md)](../GEMINI.md)**: Aturan wajib Clean Architecture, Zero-Comment, eliminasi workaround, dan protokol `agent-ctl`.
- [Alur integrasi](integration.md) menjelaskan jalur video arena dan web, rekaman, serta pembagian akses desktop dan web.

### B. Spesifikasi Peta Fitur (Feature Maps)
- **Cloud Backend API**: [cloud-app/feature-map/](../cloud-app/feature-map/)
- **Edge Media Engine**: [local-app/feature-map/](../local-app/feature-map/)
- [Peta fitur desktop](../../../wails/kicau-mania-desktop/feature-map/README.md) mencakup role, grid 24 gantangan, monitor Juri, arsip, dan pengaturan.
- [Peta fitur web](../../../sveltekit/kicau-mania-web/feature-map/README.md) mencakup siaran publik, Timeline Event, ronde, dan peserta.

---

## 2. Dokumentasi Komponen Individual

| Komponen | Dokumentasi Teknis | Topik Pembahasan |
| :--- | :--- | :--- |
| **`local-app`** | [local-app/docs/README.md](../local-app/docs/README.md) | Domain `camera`, `recording`, `streaming`, `cloud`, driver FFmpeg/MediaMTX. |
| **`cloud-app`** | [API Cloud](../cloud-app/docs/API.md) | REST API, OpenAPI, autentikasi berscope, media, dan siaran publik. |
| **Database** | [cloud-app/db/README.md](../cloud-app/db/README.md) | Skema PostgreSQL, migrasi goose, dan [ERD](../cloud-app/db/ERD.md). |
| **Deployment** | [cloud-app/deployment/devops_runbook.md](../cloud-app/deployment/devops_runbook.md) | Runbook Docker Compose, VPS Ubuntu, Nginx reverse proxy, dan SSL. |
| **Observability** | [docs/observability-grafana.md](observability-grafana.md) | Cara akses Grafana, Prometheus, Alloy via SSH tunnel, dan query log Loki. |
| **Desktop** | [README desktop](../../../wails/kicau-mania-desktop/README.md) | Role, setup Wails v3, dan libVLC. |
| **Web** | [Panduan admin web](../../../sveltekit/kicau-mania-web/docs/admin.md) | Timeline Event dan alur CRUD dari panel admin. |
| **CLI Tool** | [README proyek](../README.md) | Perintah `agent-ctl.exe` untuk status dan verifikasi. |

---

## 3. Catatan Historis & Referensi

Catatan awal dan laporan arsip disimpan sebagai dokumentasi historis:
- **[Progres Ringkas](reports/progress-report.md)** & **[Progres Lengkap](reports/progress-report-full.md)** (Snapshot arsip).
- **[Brief Awal Local-App](notes/local-app-brief.md)** & **[Brief Awal Cloud-App](notes/cloud-app-brief.md)**.
