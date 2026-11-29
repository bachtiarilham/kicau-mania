# Integrasi Kicau Mania

| Komponen | Alur yang aktif |
| --- | --- |
| Cloud App dan PostgreSQL | Login dan role, data arena, event, ronde, registrasi, penilaian, serta metadata rekaman dan katalog siaran publik. |
| Local App di PC arena | Relay RTSP, status ronde untuk perangkat arena, rekaman lokal, upload multipart, dan publikasi kamera yang dipilih untuk siaran web. |
| Desktop Windows | Superadmin dan Operator melihat 24 gantangan melalui libVLC. Operator mengontrol ronde dan Juri mengikuti penugasan serta timer dari Local App melalui LAN. Superadmin dapat membuka rekaman lokal dan Arsip Cloud. |
| Web SvelteKit | Halaman publik membaca katalog dan memutar HLS. Panel Admin/Operator mengelola lomba melalui API Cloud. |

## Jalur media

- **Live di arena:** NVR mengirim RTSP ke MediaMTX di Local App. Desktop memutar relay RTSP melalui libVLC. Grid desktop memakai koneksi arena.
- **Live di web:** sesi yang mengaktifkan siaran publik mengirim kamera yang dipilih ke stack livestream. Gateway menyajikan katalog, HLS, dan snapshot untuk halaman publik.
- **Rekaman:** Local App menyimpan file MKV dan mengunggah aset yang sudah siap ke object storage privat. Cloud menyimpan metadata dan memberikan URL unduh sementara sesuai akses akun.

## Jalur akun dan ronde

Desktop login ke Cloud dengan role Superadmin, Operator, atau Juri. Panel web menerima Admin atau Operator dengan akses arena. Di desktop, Operator memilih ronde dan memeriksa peserta dari Cloud. Perangkat Juri mengikuti ronde aktif melalui Local App agar timer dan pergantian zona memakai sumber waktu yang sama.

## Panduan per komponen

- [Kontrak media dan izin arsip](../cloud-app/docs/desktop-media-contract.md)
- [API Cloud](../cloud-app/docs/API.md)
- [Siaran publik di VPS dev](../cloud-app/deployment/livestream/README.md)
- [Panduan Local App](../local-app/README.md)
- [Panduan desktop](../../../wails/kicau-mania-desktop/README.md)
- [Panduan web](../../../sveltekit/kicau-mania-web/README.md)
